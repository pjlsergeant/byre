package config

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pjlsergeant/byre/internal/credentials"
)

// mintIdentity makes a credentials identity for a test file: the wrapped
// blob its block would carry, and the recipient its rows encrypt to.
func mintIdentity(t *testing.T, passphrase string) (wrapped []byte, recipient string) {
	t.Helper()
	// Production's work factor is a deliberate unlock cost; a suite that mints
	// several identities would pay seconds for no coverage.
	credentials.SetWorkFactorForTesting(10)
	wrapped, recipient, err := credentials.NewIdentity(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	return wrapped, recipient
}

// blockTOML renders the [credentials] block a file carrying this identity
// would hold.
func blockTOML(wrapped []byte, recipient string) string {
	return fmt.Sprintf("[credentials]\nidentity = %q\nrecipient = %q\n",
		base64.StdEncoding.EncodeToString(wrapped), recipient)
}

// encRow renders one encrypted env row value for a key.
func encRow(t *testing.T, recipient, key string, kind credentials.Kind, value string) string {
	t.Helper()
	blob, err := credentials.EncryptValue(recipient, key, kind, []byte(value))
	if err != nil {
		t.Fatal(err)
	}
	v, err := FormatEncryptedRow(kind, blob)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestParseEncryptedRowSchemes(t *testing.T) {
	_, recipient := mintIdentity(t, "pw")
	env := encRow(t, recipient, "STRIPE_KEY", credentials.KindEnv, "sk-live")
	file := encRow(t, recipient, "TLS_CERT", credentials.KindFile, "cert")

	row, ok, err := ParseEncryptedRow("project", "STRIPE_KEY", env)
	if err != nil || !ok || row.Kind != credentials.KindEnv || row.Key != "STRIPE_KEY" {
		t.Fatalf("env scheme: row=%+v ok=%v err=%v", row, ok, err)
	}
	if row, ok, err := ParseEncryptedRow("project", "TLS_CERT", file); err != nil || !ok || row.Kind != credentials.KindFile {
		t.Fatalf("file scheme: row=%+v ok=%v err=%v", row, ok, err)
	}
	// An ordinary literal is still a literal — including "", the disable.
	for _, plain := range []string{"", "sk-live-plaintext", "encrypted", "not-encrypted:x"} {
		if _, ok, err := ParseEncryptedRow("project", "K", plain); ok || err != nil {
			t.Fatalf("literal %q: ok=%v err=%v", plain, ok, err)
		}
	}
}

func TestParseEncryptedRowRejections(t *testing.T) {
	// A row that NAMES the scheme and carries an unusable payload is a stop,
	// and the refusal names the rule that fired plus the offending value.
	_, _, err := ParseEncryptedRow("project", "STRIPE_KEY", "encrypted:not base64!!")
	if err == nil || !strings.Contains(err.Error(), "not valid base64") ||
		!strings.Contains(err.Error(), "STRIPE_KEY") || !strings.Contains(err.Error(), "not base64") {
		t.Fatalf("bad base64: %v", err)
	}
	if _, _, err := ParseEncryptedRow("project", "STRIPE_KEY", "encrypted:"); err == nil ||
		!strings.Contains(err.Error(), "no ciphertext") || !strings.Contains(err.Error(), EncryptedScheme) {
		t.Fatalf("empty payload: %v", err)
	}
	if _, _, err := ParseEncryptedRow("project", "TLS_CERT", "encrypted-file:"); err == nil ||
		!strings.Contains(err.Error(), "no ciphertext") || !strings.Contains(err.Error(), EncryptedFileScheme) {
		t.Fatalf("empty file payload: %v", err)
	}
	// The echo is bounded: a pasted wall of ciphertext cannot become the
	// message.
	long := strings.Repeat("!", 500)
	err = mustRowErr(t, "K", "encrypted:"+long)
	if len(err.Error()) > 200 {
		t.Fatalf("refusal echoes the whole value: %d chars", len(err.Error()))
	}
	// And it is quoted: the payload is file content, so control bytes must
	// not reach the terminal this refusal prints to raw.
	err = mustRowErr(t, "K", "encrypted:\x1b[2Jnope")
	if strings.Contains(err.Error(), "\x1b") {
		t.Fatalf("refusal echoes control bytes raw: %q", err.Error())
	}
}

// "manifest" is a legal environment variable name and the delivery stream's
// own reserved item name. A credential keyed it is refused at the one gate
// every reader of a row passes, so neither a `set` nor a hand-written file
// can put one in front of the receiver.
func TestParseEncryptedRowRefusesTheReservedManifestKey(t *testing.T) {
	_, recipient := mintIdentity(t, "pw")
	row := encRow(t, recipient, ReservedCredentialItem, credentials.KindEnv, "sk-live")
	_, ok, err := ParseEncryptedRow("project", ReservedCredentialItem, row)
	if ok || err == nil || !strings.Contains(err.Error(), "reserved") ||
		!strings.Contains(err.Error(), ReservedCredentialItem) {
		t.Fatalf("want a refusal naming the reservation and the key: ok=%v err=%v", ok, err)
	}
	// The reservation is a CREDENTIAL rule: an ordinary passthrough may still
	// be keyed manifest.
	if _, ok, err := ParseEncryptedRow("project", ReservedCredentialItem, "env:MANIFEST"); ok || err != nil {
		t.Fatalf("a non-credential row keyed manifest must pass: ok=%v err=%v", ok, err)
	}
	if err := ValidateCredentialKey("project", "MANIFEST"); err != nil {
		t.Fatalf("the reservation is exact, not case-folded: %v", err)
	}
}

func mustRowErr(t *testing.T, key, value string) error {
	t.Helper()
	_, _, err := ParseEncryptedRow("project", key, value)
	if err == nil {
		t.Fatalf("ParseEncryptedRow(%q) should have failed", value)
	}
	return err
}

func TestFormatEncryptedRowRoundTrip(t *testing.T) {
	_, recipient := mintIdentity(t, "pw")
	blob, err := credentials.EncryptValue(recipient, "K", credentials.KindFile, []byte("v"))
	if err != nil {
		t.Fatal(err)
	}
	value, err := FormatEncryptedRow(credentials.KindFile, blob)
	if err != nil {
		t.Fatal(err)
	}
	row, ok, err := ParseEncryptedRow("project", "K", value)
	if err != nil || !ok || row.Kind != credentials.KindFile || string(row.Blob) != string(blob) {
		t.Fatalf("round trip: ok=%v err=%v kind=%s", ok, err, row.Kind)
	}
	if _, err := FormatEncryptedRow(credentials.Kind("secret"), blob); err == nil ||
		!strings.Contains(err.Error(), `kind "secret" invalid`) {
		t.Fatalf("unknown kind must be refused naming the rule and the value: %v", err)
	}
}

func TestParseCredentialsBlock(t *testing.T) {
	wrapped, recipient := mintIdentity(t, "pw")
	raw := "[env]\nA = \"b\"\n\n" + blockTOML(wrapped, recipient)
	b, ok, err := ParseCredentialsBlock([]byte(raw))
	if err != nil || !ok {
		t.Fatalf("block: ok=%v err=%v", ok, err)
	}
	if b.Recipient != recipient || string(b.Identity) != string(wrapped) {
		t.Fatalf("block round trip: %+v", b)
	}
	// A file with no block says so, without an error.
	if _, ok, err := ParseCredentialsBlock([]byte("[env]\nA = \"b\"\n")); ok || err != nil {
		t.Fatalf("no block: ok=%v err=%v", ok, err)
	}
}

func TestParseCredentialsBlockRejections(t *testing.T) {
	wrapped, recipient := mintIdentity(t, "pw")
	id64 := base64.StdEncoding.EncodeToString(wrapped)
	cases := map[string]struct{ raw, want string }{
		"unknown key": {
			fmt.Sprintf("[credentials]\nidentity = %q\nrecipient = %q\npassphrase = \"hunter2\"\n", id64, recipient),
			`unknown key "passphrase"`,
		},
		"no recipient": {
			fmt.Sprintf("[credentials]\nidentity = %q\n", id64),
			"needs both identity",
		},
		"no identity": {
			fmt.Sprintf("[credentials]\nrecipient = %q\n", recipient),
			"needs both identity",
		},
		"identity not base64": {
			fmt.Sprintf("[credentials]\nidentity = \"not base64!!\"\nrecipient = %q\n", recipient),
			"identity is not valid base64",
		},
		"recipient not a key": {
			fmt.Sprintf("[credentials]\nidentity = %q\nrecipient = \"age1nope\"\n", id64),
			"age public key",
		},
		"not a string": {
			fmt.Sprintf("[credentials]\nidentity = %q\nrecipient = 3\n", id64),
			"recipient must be a string",
		},
		"array of tables": {
			"[[credentials]]\nname = \"stripe\"\n",
			"must be a [credentials] table",
		},
	}
	for name, c := range cases {
		_, ok, err := ParseCredentialsBlock([]byte(c.raw))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want a refusal naming %q, got ok=%v err=%v", name, c.want, ok, err)
		}
	}
}

// A [credentials] key is file-sourced text, and the type check used to run
// BEFORE the unknown-key check — so an arbitrary key with a non-string value
// reached a refusal that echoed it raw and unbounded onto the terminal a
// develop refusal prints to. Unknown keys are refused first now, which leaves
// only the two known names for that message.
func TestParseCredentialsBlockBoundsAnUnknownKeyEcho(t *testing.T) {
	key := strings.Repeat("x", 100) + "\x1b[31m"
	_, _, err := ParseCredentialsBlock([]byte(fmt.Sprintf("[credentials]\n%q = 1\n", key)))
	if err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("want the unknown-key rule to fire, got: %v", err)
	}
	if !strings.Contains(err.Error(), `"`+strings.Repeat("x", 64)+"…\"") {
		t.Fatalf("the key must be echoed quoted and bounded: %v", err)
	}
	if strings.Contains(err.Error(), "must be a string") || strings.Contains(err.Error(), "\x1b") {
		t.Fatalf("the type refusal must not carry an unknown key, raw: %q", err.Error())
	}
}

// credentialCascade builds a two-file cascade in memory: a layer and the
// project, each with its OWN identity and one encrypted row.
type credentialCascade struct {
	files []CascadeFile
	// pass is each file's own identity passphrase, by label.
	pass map[string]string
}

func buildCredentialCascade(t *testing.T) credentialCascade {
	t.Helper()
	layerWrapped, layerRcp := mintIdentity(t, "layer-pw")
	projWrapped, projRcp := mintIdentity(t, "proj-pw")
	layer := CascadeFile{
		Label: "layer:acme",
		Path:  "/home/u/.byre/layers/acme/layer.config",
		Raw:   []byte(blockTOML(layerWrapped, layerRcp)),
		Cfg: Config{EnvFromHost: map[string]string{
			"ACME_TOKEN": encRow(t, layerRcp, "ACME_TOKEN", credentials.KindEnv, "acme-secret"),
			"PLAIN":      "env:PLAIN",
		}},
	}
	proj := CascadeFile{
		Label: "project",
		Path:  "/home/u/.byre/projects/p/byre.config",
		Raw:   []byte(blockTOML(projWrapped, projRcp)),
		Cfg: Config{EnvFromHost: map[string]string{
			"STRIPE_KEY": encRow(t, projRcp, "STRIPE_KEY", credentials.KindEnv, "sk-live"),
		}},
	}
	return credentialCascade{
		files: []CascadeFile{layer, proj},
		pass:  map[string]string{"layer:acme": "layer-pw", "project": "proj-pw"},
	}
}

// The load-bearing semantic: a [credentials] block belongs to the file that
// carries it. Two files, two identities, and each winning row resolves
// against its OWN file's block — the project's identity is never reached for
// to open the layer's row.
func TestEncryptedRowsAreFileLocal(t *testing.T) {
	c := buildCredentialCascade(t)
	groups, err := EncryptedRows(c.files)
	if err != nil {
		t.Fatalf("EncryptedRows: %v", err)
	}
	if len(groups) != 2 {
		t.Fatalf("want one group per contributing file, got %d: %+v", len(groups), groups)
	}
	if groups[0].Label != "layer:acme" || groups[1].Label != "project" {
		t.Fatalf("groups must come root-most first: %s, %s", groups[0].Label, groups[1].Label)
	}
	want := map[string]string{"layer:acme": "acme-secret", "project": "sk-live"}
	for _, g := range groups {
		if !g.HasBlock {
			t.Fatalf("%s: block missing", g.Label)
		}
		if len(g.Rows) != 1 {
			t.Fatalf("%s: rows = %+v", g.Label, g.Rows)
		}
		id, err := credentials.UnwrapIdentity(g.Block.Identity, c.pass[g.Label])
		if err != nil {
			t.Fatalf("%s: unwrap under its own passphrase: %v", g.Label, err)
		}
		got, oc, derr := id.DecryptValue(g.Rows[0].Key, g.Rows[0].Kind, g.Rows[0].Blob)
		if oc != "" || derr != nil || string(got) != want[g.Label] {
			t.Fatalf("%s: decrypt under its own identity: outcome=%s err=%v value=%q", g.Label, oc, derr, got)
		}
	}

	// The other direction, stated as the refusal it is: the project's
	// identity cannot open the layer's row.
	projID, err := credentials.UnwrapIdentity(groups[1].Block.Identity, c.pass["project"])
	if err != nil {
		t.Fatal(err)
	}
	layerRow := groups[0].Rows[0]
	if _, oc, derr := projID.DecryptValue(layerRow.Key, layerRow.Kind, layerRow.Blob); derr == nil {
		t.Fatalf("a project identity must not open a layer's row: outcome=%s", oc)
	}
}

func TestEncryptedRowsFollowTheOrdinaryMerge(t *testing.T) {
	c := buildCredentialCascade(t)
	_, projRcp := mintIdentity(t, "proj-pw")
	// The project overrides the layer's credential: with another source (the
	// row stops being a credential at all), and adds its own second credential
	// over a key the layer set encrypted.
	c.files[1].Cfg.EnvFromHost["ACME_TOKEN"] = "env:ACME_TOKEN"
	c.files[0].Cfg.EnvFromHost["SHARED"] = encRow(t, projRcp, "SHARED", credentials.KindEnv, "layer-value")
	c.files[1].Cfg.EnvFromHost["SHARED"] = encRow(t, projRcp, "SHARED", credentials.KindEnv, "project-value")

	groups, err := EncryptedRows(c.files)
	if err != nil {
		t.Fatalf("EncryptedRows: %v", err)
	}
	// The layer contributes nothing now: one row was overridden by a literal,
	// the other by a nearer encrypted row.
	if len(groups) != 1 || groups[0].Label != "project" {
		t.Fatalf("overridden rows must not survive: %+v", groups)
	}
	var keys []string
	for _, r := range groups[0].Rows {
		keys = append(keys, r.Key)
	}
	if strings.Join(keys, ",") != "SHARED,STRIPE_KEY" {
		t.Fatalf("project rows = %v", keys)
	}
	// Emptying the row is the idiomatic disable, and leaves no credential.
	c.files[1].Cfg.EnvFromHost["SHARED"] = ""
	c.files[1].Cfg.EnvFromHost["STRIPE_KEY"] = ""
	groups, err = EncryptedRows(c.files)
	if err != nil {
		t.Fatalf("EncryptedRows: %v", err)
	}
	if len(groups) != 0 {
		t.Fatalf("emptied rows must leave nothing to unlock: %+v", groups)
	}
}

// env_from_host's standing precedence reaches credential rows too: an
// explicit [env] key wins, so the row is neither delivered nor prompted for.
func TestEncryptedRowsLoseToAnExplicitEnvLiteral(t *testing.T) {
	c := buildCredentialCascade(t)
	c.files[1].Cfg.Env = map[string]string{"ACME_TOKEN": "literal-wins"}
	groups, err := EncryptedRows(c.files)
	if err != nil {
		t.Fatalf("EncryptedRows: %v", err)
	}
	if len(groups) != 1 || groups[0].Label != "project" {
		t.Fatalf("an [env] literal must take the layer's row out: %+v", groups)
	}
}

// [env] is NOT a credential table: a literal there beginning "encrypted:" is
// an ordinary value, unrestricted as it has always been.
func TestEnvLiteralsAreNeverCredentialRows(t *testing.T) {
	c := buildCredentialCascade(t)
	c.files[1].Cfg.Env = map[string]string{"LOOKALIKE": "encrypted:not base64!!"}
	if _, err := EncryptedRows(c.files); err != nil {
		t.Fatalf("an [env] literal must not be parsed as a credential row: %v", err)
	}
	if err := (Config{Env: map[string]string{"LOOKALIKE": "encrypted:not base64!!"}}).ValidateLayer(); err != nil {
		t.Fatalf("an [env] literal must not be held to the scheme rules: %v", err)
	}
}

func TestEncryptedRowsWithoutABlock(t *testing.T) {
	// A row copied into a file whose block did not come with it. It is
	// reported as blockless — never opened with a neighbour's identity.
	c := buildCredentialCascade(t)
	c.files[1].Raw = []byte("[env]\nA = \"b\"\n")
	groups, err := EncryptedRows(c.files)
	if err != nil {
		t.Fatalf("EncryptedRows: %v", err)
	}
	if len(groups) != 2 || groups[1].HasBlock || groups[1].Block.Recipient != "" {
		t.Fatalf("a blockless file must report as such: %+v", groups[1])
	}
}

func TestEncryptedRowsRefusalsNameTheFile(t *testing.T) {
	c := buildCredentialCascade(t)
	c.files[0].Cfg.EnvFromHost["ACME_TOKEN"] = "encrypted:not base64!!"
	_, err := EncryptedRows(c.files)
	if err == nil || !strings.Contains(err.Error(), "not valid base64") ||
		!strings.Contains(err.Error(), "layer:acme") || !strings.Contains(err.Error(), "ACME_TOKEN") {
		t.Fatalf("a broken row must name the file and the key: %v", err)
	}

	c = buildCredentialCascade(t)
	c.files[0].Raw = []byte("[credentials]\nidentity = \"aGk=\"\n")
	_, err = EncryptedRows(c.files)
	if err == nil || !strings.Contains(err.Error(), "needs both identity") ||
		!strings.Contains(err.Error(), "layer:acme") {
		t.Fatalf("a broken block must name the file: %v", err)
	}
}

// The cascade walk itself: labels, merge order, and per-file grouping against
// files on disk — plus the honest report that no file here carries an
// identity, which is what a row copied without its block looks like.
func TestEncryptedRowsOverTheRealCascade(t *testing.T) {
	home := t.TempDir()
	t.Setenv("BYRE_HOME", home)
	proj := t.TempDir()
	_, rcp := mintIdentity(t, "pw")

	writeFile(t, filepath.Join(home, "default.config"),
		"[env_from_host]\nDEFAULT_TOKEN = \""+encRow(t, rcp, "DEFAULT_TOKEN", credentials.KindEnv, "d")+"\"\n")
	writeLayer(t, home, "acme",
		"[env_from_host]\nACME_TOKEN = \""+encRow(t, rcp, "ACME_TOKEN", credentials.KindFile, "a")+"\"\nPLAIN = \"env:PLAIN\"\n")
	writeProjectCfg(t, proj, "extends = \"acme\"\n[env_from_host]\nDEFAULT_TOKEN = \"\"\n")

	files, err := CascadeFiles(proj)
	if err != nil {
		t.Fatalf("CascadeFiles: %v", err)
	}
	var labels []string
	for _, f := range files {
		labels = append(labels, f.Label)
	}
	if strings.Join(labels, ",") != "default,layer:acme,project" {
		t.Fatalf("cascade files = %v", labels)
	}
	groups, err := EncryptedRows(files)
	if err != nil {
		t.Fatalf("EncryptedRows: %v", err)
	}
	// default's row was disabled by the project; only the layer contributes.
	if len(groups) != 1 || groups[0].Label != "layer:acme" || len(groups[0].Rows) != 1 {
		t.Fatalf("groups = %+v", groups)
	}
	if groups[0].Rows[0].Key != "ACME_TOKEN" || groups[0].Rows[0].Kind != credentials.KindFile {
		t.Fatalf("row = %+v", groups[0].Rows[0])
	}
	if groups[0].Path != LayerPath(home, "acme") {
		t.Fatalf("row provenance path = %q", groups[0].Path)
	}
	if groups[0].HasBlock {
		t.Fatal("no file in this cascade carries an identity")
	}
}

// The cascade view every credential surface reads from is the same walk the
// [[context]] attribution view uses, so a layer that fails to load degrades
// (fewer labels) while a broken PROJECT layer stops the caller.
func TestCascadeFilesDegradation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("BYRE_HOME", home)
	proj := t.TempDir()
	writeFile(t, filepath.Join(home, "default.config"), "base = \"debian\"\n")
	writeProjectCfg(t, proj, "[env]\nA = \"b\"\n")

	files, err := CascadeFiles(proj)
	if err != nil {
		t.Fatalf("CascadeFiles: %v", err)
	}
	if len(files) != 2 || files[0].Label != "default" || files[1].Label != "project" {
		t.Fatalf("files = %+v", files)
	}
	if len(files[1].Raw) == 0 || files[1].Cfg.Env["A"] != "b" {
		t.Fatalf("project file carries both its bytes and its parsed layer: %+v", files[1])
	}
	// A broken project layer is the caller's problem, loudly.
	writeProjectCfg(t, proj, "nonsense = true\n")
	if _, err := CascadeFiles(proj); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("broken project layer: %v", err)
	}
	// A broken DEFAULT layer just drops out.
	writeProjectCfg(t, proj, "[env]\nA = \"b\"\n")
	if err := os.WriteFile(filepath.Join(home, "default.config"), []byte("nonsense = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err = CascadeFiles(proj)
	if err != nil {
		t.Fatalf("CascadeFiles with a broken default: %v", err)
	}
	if len(files) != 1 || files[0].Label != "project" {
		t.Fatalf("files = %+v", files)
	}
}

// A credential travels to the box as an export from the launcher's own bash,
// and a name bash itself owns cannot carry it faithfully (the taxonomy is on
// bashOwnedCredentialNames). The launcher refuses the delivery; the host
// refuses the key first, with the reason, at the same gate the manifest
// reservation uses -- so `set`, the editor, and a hand-written row all meet it
// before a passphrase is asked for. Membership is BashOwnsName's, pinned
// against the launcher's own spelling in internal/gen; these are the exact and
// prefix shapes plus one name of each export failure mode.
func TestValidateCredentialKeyRefusesBashOwnedNames(t *testing.T) {
	for _, k := range []string{"SECONDS", "UID", "LINENO", "_", "GROUPS", "BASH_REMATCH", "COMP_LINE", "SHLVL", "PS1", "PROMPT_COMMAND"} {
		err := ValidateCredentialKey("project", k)
		if err == nil || !strings.Contains(err.Error(), "bash owns this name") ||
			!strings.Contains(err.Error(), k) {
			t.Errorf("ValidateCredentialKey(%q) = %v, want the bash-owned refusal naming the key", k, err)
		}
		// The two remedies: an existing row is unset; a new key just
		// takes another name, since there is nothing to unset.
		if err != nil && !strings.Contains(err.Error(), CredentialUnsetRemedy("project", k)) {
			t.Errorf("ValidateCredentialKey(%q) = %v, want the unset remedy for an existing row", k, err)
		}
		nerr := ValidateCredentialSetKey("project", k, false)
		if nerr == nil || !strings.Contains(nerr.Error(), "bash owns this name") ||
			!strings.Contains(nerr.Error(), NewCredentialKeyRemedy) || strings.Contains(nerr.Error(), "credentials unset") {
			t.Errorf("ValidateCredentialSetKey(%q, false) = %v, want the bash-owned refusal with the new-key remedy", k, nerr)
		}
	}
	// The names bash merely reads stay the user's to use (P1), and the list
	// is exact, not a substring or case-folded match.
	for _, k := range []string{"IFS", "PATH", "HOME", "STRIPE_KEY", "MY_SECONDS", "seconds", "UIDX", "COMP",
		"BASHFUL_KEY", "BASHX", "BASHPIDX"} {
		if err := ValidateCredentialKey("project", k); err != nil {
			t.Errorf("ValidateCredentialKey(%q) = %v, want accepted", k, err)
		}
	}
	// It is a CREDENTIAL rule: a passthrough row keyed like this rides
	// docker's -e, not the launcher's export loop.
	if err := ValidateEnvFromHostKey("SECONDS"); err != nil {
		t.Fatalf("env_from_host passthrough keyed SECONDS must still validate: %v", err)
	}
	_, recipient := mintIdentity(t, "pw")
	row := encRow(t, recipient, "UID", credentials.KindEnv, "sk-live")
	if _, ok, err := ParseEncryptedRow("project", "UID", row); ok || err == nil || !strings.Contains(err.Error(), "bash owns this name") {
		t.Fatalf("a hand-written credential row keyed UID must be refused at the row gate: ok=%v err=%v", ok, err)
	}
}

// A launch reading a reserved-key row names the unset for the file that
// carries it: an unqualified unset would act on the project config.
func TestEncryptedRowsReservedKeyRemedyNamesTheFile(t *testing.T) {
	row, err := FormatEncryptedRow(credentials.KindEnv, []byte("ciphertext"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ label, want string }{
		{"default", "byre credentials unset SECONDS --global"},
		{"layer:acme", "byre credentials unset SECONDS --layer acme"},
		{"project", "byre credentials unset SECONDS,"},
		{"template:go", TemplateCredentialRepair},
	} {
		f := CascadeFile{Label: tc.label, Path: "/x/" + tc.label, Cfg: Config{EnvFromHost: map[string]string{"SECONDS": row}}}
		_, err := EncryptedRows([]CascadeFile{f})
		if err == nil || !strings.Contains(err.Error(), "bash owns this name") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: reserved-key refusal = %v, want the remedy %q", tc.label, err, tc.want)
		}
		if strings.HasPrefix(tc.label, "template:") && (err == nil || strings.Contains(err.Error(), "byre credentials unset") || !strings.Contains(err.Error(), f.Path)) {
			t.Errorf("%s: a template row's remedy must name its file and no credentials verb: %v", tc.label, err)
		}
	}
}

// testUnlockKey is a fixed Ed25519 public key in its stored two-field form.
const testUnlockKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAOhB7/zzhC+HXDdGOdLwJln5NYwm6UNXx3chmQSVTG4"

func TestParseCredentialsBlockCarriesTheUnlockKey(t *testing.T) {
	wrapped, recipient := mintIdentity(t, "pw")
	raw := blockTOML(wrapped, recipient) + fmt.Sprintf("%s = %q\n", UnlockKeyField, testUnlockKey)
	b, ok, err := ParseCredentialsBlock([]byte(raw))
	if err != nil || !ok {
		t.Fatalf("block: ok=%v err=%v", ok, err)
	}
	if !b.HasUnlockKey || b.UnlockKey.String() != testUnlockKey || b.UnlockKeyRaw != testUnlockKey || b.UnlockKeyDiagnostic != "" {
		t.Fatalf("unlock key not carried: %+v", b)
	}
	// No note: nothing carried, nothing diagnosed.
	b, _, _ = ParseCredentialsBlock([]byte(blockTOML(wrapped, recipient)))
	if b.HasUnlockKey || b.UnlockKeyPresent || b.UnlockKeyDiagnostic != "" {
		t.Fatalf("absent note read as present: %+v", b)
	}
}

// A malformed unlock_key STRING is a carried diagnostic, never a parse
// error: the block still opens with its passphrase, and the verbs that
// repair the note must be able to read the file.
// craftedAlgorithmBlob is a base64 SSH key blob that is only an algorithm
// name, in the wire format's length-prefixed string.
func craftedAlgorithmBlob(algo string) string {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(algo)))
	return base64.StdEncoding.EncodeToString(append(b, algo...))
}

func TestParseCredentialsBlockMalformedUnlockKeyIsADiagnostic(t *testing.T) {
	wrapped, recipient := mintIdentity(t, "pw")
	for name, note := range map[string]string{
		"rsa":          "ssh-rsa AAAAB3NzaC1yc2E=",
		"comment":      testUnlockKey + " me@laptop",
		"empty":        "",
		"escape":       "\x1b[31mred",
		"not base64":   "ssh-ed25519 !!!",
		"options":      `no-pty ` + testUnlockKey,
		"one field":    "ssh-ed25519",
		"wall of text": strings.Repeat("y", 500),
		// A blob whose algorithm name is 5000 bytes: the parse error names it.
		"crafted blob": "ssh-ed25519 " + craftedAlgorithmBlob(strings.Repeat("z", 5000)+"\x1b[2J"),
	} {
		raw := blockTOML(wrapped, recipient) + fmt.Sprintf("%s = %q\n", UnlockKeyField, note)
		b, ok, err := ParseCredentialsBlock([]byte(raw))
		if err != nil || !ok {
			t.Errorf("%s: a malformed note made the block unreadable: ok=%v err=%v", name, ok, err)
			continue
		}
		if string(b.Identity) != string(wrapped) || b.Recipient != recipient {
			t.Errorf("%s: identity/recipient lost beside a malformed note", name)
		}
		if b.HasUnlockKey || !b.UnlockKeyPresent || b.UnlockKeyRaw != note {
			t.Errorf("%s: note state wrong: %+v", name, b)
		}
		if !strings.Contains(b.UnlockKeyDiagnostic, "is not an SSH unlock key") {
			t.Errorf("%s: diagnostic does not name the rule: %q", name, b.UnlockKeyDiagnostic)
		}
		if strings.Contains(b.UnlockKeyDiagnostic, "\x1b") || len(b.UnlockKeyDiagnostic) > 400 {
			t.Errorf("%s: diagnostic repeats file text raw or unbounded: %q", name, b.UnlockKeyDiagnostic)
		}
	}
}

// A non-string unlock_key stays a parse error, as any mistyped key is.
func TestParseCredentialsBlockNonStringUnlockKeyIsAParseError(t *testing.T) {
	wrapped, recipient := mintIdentity(t, "pw")
	for _, v := range []string{"3", "[\"a\"]", "{ a = 1 }"} {
		raw := blockTOML(wrapped, recipient) + UnlockKeyField + " = " + v + "\n"
		if _, _, err := ParseCredentialsBlock([]byte(raw)); err == nil || !strings.Contains(err.Error(), UnlockKeyField+" must be a string") {
			t.Errorf("%s: want the string rule, got %v", v, err)
		}
	}
}
