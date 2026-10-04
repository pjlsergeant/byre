package commands

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/configui"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/hostopen"
	"github.com/pjlsergeant/byre/internal/lock"
	"github.com/pjlsergeant/byre/internal/project"
)

// openCredRow reads one config file's credential row back the way a launch
// does: parse the file's own block, unwrap it, decrypt the row.
func openCredRow(t *testing.T, path, passphrase, key string) ([]byte, credentials.Kind) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	block, ok, err := config.ParseCredentialsBlock(raw)
	if err != nil || !ok {
		t.Fatalf("%s carries no usable [credentials] block: ok=%v err=%v", path, ok, err)
	}
	cfg, err := config.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	row, isCred, err := config.ParseEncryptedRow(key, cfg.EnvFromHost[key])
	if err != nil || !isCred {
		t.Fatalf("%s has no credential row %s: %v", path, key, err)
	}
	id, err := credentials.UnwrapIdentity(block.Identity, passphrase)
	if err != nil {
		t.Fatalf("unwrap %s: %v", path, err)
	}
	value, outcome, err := id.DecryptValue(row.Key, row.Kind, row.Blob)
	if err != nil {
		t.Fatalf("decrypt %s: %s %v", key, outcome, err)
	}
	return value, row.Kind
}

func projectConfigPath(t *testing.T, proj string) string {
	t.Helper()
	p, err := project.Resolve(proj)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(p.Dir, config.ProjectConfigName)
}

// `byre credentials set` is the onramp `credentials list` advertises, and it
// is reached on projects byre has never developed: nothing has created the
// store directory yet. The store enrollment therefore has to precede the SETUP
// LOCK, whose file is only O_CREATEd inside that directory — under the lock it
// would never run, and the acquisition would die on a raw ENOENT. Every other
// test here pre-bootstraps through testPaths, which is why this one resolves
// the project itself.
func TestCredentialsSetEnrollsAProjectThatWasNeverDeveloped(t *testing.T) {
	t.Setenv("BYRE_HOME", t.TempDir())
	proj := t.TempDir()
	passphraseSeam(t, "pw", "pw", "sk-live-fresh") // new passphrase, confirm, value
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "STRIPE_KEY", false, ""); err != nil {
		t.Fatalf("set on an un-bootstrapped project: %v", err)
	}
	value, _ := openCredRow(t, projectConfigPath(t, proj), "pw", "STRIPE_KEY")
	if string(value) != "sk-live-fresh" {
		t.Fatalf("round trip: %q", value)
	}
	// Bootstrap, not a bare MkdirAll: the store dir and its path record are
	// created together, so the project is enrolled and not half-enrolled.
	p, err := project.Resolve(proj)
	if err != nil {
		t.Fatal(err)
	}
	if recorded, rerr := p.Recorded(); rerr != nil || !recorded {
		t.Fatalf("the write must leave the project enrolled: recorded=%v err=%v", recorded, rerr)
	}
}

// The first set mints the file's identity and writes both the block and the
// row; the value round-trips through the config file alone — there is no
// second store.
func TestCredentialsSetMintsTheIdentityAndWritesTheRow(t *testing.T) {
	_, proj := testPaths(t)
	passphraseSeam(t, "pw", "pw", "sk-live-9") // new passphrase, confirm, value
	var errBuf bytes.Buffer
	s := ttyStreams(&errBuf)
	if err := CredentialsSet(s, proj, "STRIPE_KEY", false, ""); err != nil {
		t.Fatalf("set: %v", err)
	}
	if !strings.Contains(errBuf.String(), "minted this file's credentials identity") {
		t.Fatalf("identity notice: %s", errBuf.String())
	}
	path := projectConfigPath(t, proj)
	value, kind := openCredRow(t, path, "pw", "STRIPE_KEY")
	if string(value) != "sk-live-9" || kind != credentials.KindEnv {
		t.Fatalf("round trip: %q %s", value, kind)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "[env_from_host]") || !strings.Contains(string(raw), config.EncryptedScheme) {
		t.Fatalf("the row must live in env_from_host under the scheme:\n%s", raw)
	}
	if strings.Contains(string(raw), "sk-live-9") {
		t.Fatal("the config must never carry the plaintext")
	}

	// A second set on the same file encrypts to the cleartext recipient,
	// so nothing asks for the passphrase again.
	passphraseSeam(t, "tok")
	if err := CredentialsSet(s, proj, "GH_TOKEN", false, ""); err != nil {
		t.Fatalf("second set: %v", err)
	}
	if v, _ := openCredRow(t, path, "pw", "GH_TOKEN"); string(v) != "tok" {
		t.Fatalf("second row: %q", v)
	}
}

// --file writes the encrypted-file: scheme, and the kind is stamped into the
// payload so it cannot be delivered as the other one.
func TestCredentialsSetFileKind(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	passphraseSeam(t, "pw", "pw")
	fileValue := "-----END CERT-----\n\xff\x00\ufffd\r\n"
	piped := Streams{Out: io.Discard, Err: &errBuf, In: strings.NewReader(fileValue), TTY: false}
	tty := ttyStreams(&errBuf)
	// The documented binary-input bootstrap: mint with a temporary text
	// value, then replace that SAME key through piped stdin. Include bytes
	// that the terminal input decoder cannot preserve, as well as final LF.
	passphraseSeam(t, "pw", "pw", "seed")
	if err := CredentialsSet(tty, proj, "TLS_CERT", true, ""); err != nil {
		t.Fatal(err)
	}
	if err := CredentialsSet(piped, proj, "TLS_CERT", true, ""); err != nil {
		t.Fatalf("file set: %v", err)
	}
	path := projectConfigPath(t, proj)
	// A file value is arbitrary bytes: the env newline courtesy must not
	// mutate a PEM's final newline.
	value, kind := openCredRow(t, path, "pw", "TLS_CERT")
	if string(value) != fileValue || kind != credentials.KindFile {
		t.Fatalf("file-kind bytes: %q %s", value, kind)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), config.EncryptedFileScheme) {
		t.Fatalf("file rows carry the file scheme:\n%s", raw)
	}
}

// Piped stdin is the `op read ... | byre credentials set KEY` shape, with one
// trailing newline stripped for an env value.
func TestCredentialsSetPipedStdinStripsOneNewline(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	passphraseSeam(t, "pw", "pw", "seed")
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "SEED", false, ""); err != nil {
		t.Fatal(err)
	}
	piped := Streams{Out: io.Discard, Err: &errBuf, In: strings.NewReader("tok-from-pipe\n"), TTY: false}
	if err := CredentialsSet(piped, proj, "GH_TOKEN", false, ""); err != nil {
		t.Fatalf("piped set: %v", err)
	}
	if v, _ := openCredRow(t, projectConfigPath(t, proj), "pw", "GH_TOKEN"); string(v) != "tok-from-pipe" {
		t.Fatalf("piped value: %q", v)
	}
}

func TestCredentialsSetRefusals(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	s := ttyStreams(&errBuf)
	// The key is held to the env_from_host rules BEFORE anything is prompted.
	if err := CredentialsSet(s, proj, "not a var", false, ""); err == nil ||
		!strings.Contains(err.Error(), "not a valid environment variable name") || !strings.Contains(err.Error(), "not a var") {
		t.Fatalf("bad key: %v", err)
	}
	if err := CredentialsSet(s, proj, "BYRE_EGRESS", false, ""); err == nil ||
		!strings.Contains(err.Error(), "BYRE_ namespace") {
		t.Fatalf("reserved key: %v", err)
	}
	// The delivery stream's own reserved item name: a legal env var name, so
	// only this rule keeps a credential off it. Refused before any prompt.
	if err := CredentialsSet(s, proj, config.ReservedCredentialItem, false, ""); err == nil ||
		!strings.Contains(err.Error(), "reserved") ||
		!strings.Contains(err.Error(), config.ReservedCredentialItem) {
		t.Fatalf("reserved manifest key: %v", err)
	}
	// A name bash itself owns: the box's launcher would refuse the delivery,
	// so the key is refused here first, with the reason, before any prompt.
	if err := CredentialsSet(s, proj, "SECONDS", false, ""); err == nil ||
		!strings.Contains(err.Error(), "bash owns this name") || !strings.Contains(err.Error(), "SECONDS") {
		t.Fatalf("bash-owned key: %v", err)
	}
	// Minting an identity needs a terminal — a passphrase never rides a pipe.
	nonTTY := Streams{Out: io.Discard, Err: &errBuf, In: strings.NewReader("v\n"), TTY: false}
	if err := CredentialsSet(nonTTY, proj, "A", false, ""); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("non-TTY mint: %v", err)
	}
	// Mismatched confirmation and an empty passphrase abort with nothing
	// written.
	passphraseSeam(t, "pw", "other")
	if err := CredentialsSet(s, proj, "A", false, ""); err == nil || !strings.Contains(err.Error(), "do not match") {
		t.Fatalf("mismatch: %v", err)
	}
	passphraseSeam(t, "")
	if err := CredentialsSet(s, proj, "A", false, ""); err == nil || !strings.Contains(err.Error(), "empty passphrase") {
		t.Fatalf("empty passphrase: %v", err)
	}
	// An empty VALUE is refused too — unset is how a row goes away.
	passphraseSeam(t, "pw", "pw", "")
	if err := CredentialsSet(s, proj, "A", false, ""); err == nil || !strings.Contains(err.Error(), "empty value") {
		t.Fatalf("empty value: %v", err)
	}
	if _, err := os.Stat(projectConfigPath(t, proj)); err == nil {
		raw, _ := os.ReadFile(projectConfigPath(t, proj))
		if strings.Contains(string(raw), "[credentials]") {
			t.Fatalf("an aborted set must write nothing:\n%s", raw)
		}
	}
}

// An env value must survive the launcher's export byte-exactly, so NUL bytes
// and the 64 KiB env cap are refused at set, where re-entry is cheap.
func TestCredentialsSetHoldsEnvValuesToTheirKind(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	passphraseSeam(t, "pw", "pw", "seed")
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "SEED", false, ""); err != nil {
		t.Fatal(err)
	}
	nul := Streams{Out: io.Discard, Err: &errBuf, In: strings.NewReader("a\x00b"), TTY: false}
	if err := CredentialsSet(nul, proj, "A", false, ""); err == nil || !strings.Contains(err.Error(), "NUL") {
		t.Fatalf("NUL in an env value: %v", err)
	}
	big := Streams{Out: io.Discard, Err: &errBuf, In: strings.NewReader(strings.Repeat("x", credentials.MaxEnvValue+1)), TTY: false}
	if err := CredentialsSet(big, proj, "A", false, ""); err == nil || !strings.Contains(err.Error(), "cap") {
		t.Fatalf("oversize env value: %v", err)
	}
	// The same bytes are legal as a FILE value, up to the larger ceiling.
	nul2 := Streams{Out: io.Discard, Err: &errBuf, In: strings.NewReader("a\x00b"), TTY: false}
	if err := CredentialsSet(nul2, proj, "BLOB", true, ""); err != nil {
		t.Fatalf("NUL in a file value must be fine: %v", err)
	}
}

func TestCredentialsUnsetRemovesTheRowAndItsCiphertext(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	s := ttyStreams(&errBuf)
	passphraseSeam(t, "pw", "pw", "v")
	if err := CredentialsSet(s, proj, "STRIPE_KEY", false, ""); err != nil {
		t.Fatal(err)
	}
	if err := CredentialsUnset(s, proj, "STRIPE_KEY", ""); err != nil {
		t.Fatalf("unset: %v", err)
	}
	raw, _ := os.ReadFile(projectConfigPath(t, proj))
	if strings.Contains(string(raw), "STRIPE_KEY") {
		t.Fatalf("the row must be gone:\n%s", raw)
	}
	// The identity stays: other rows in the file need it.
	if !strings.Contains(string(raw), "[credentials]") {
		t.Fatalf("the file's identity must survive an unset:\n%s", raw)
	}
	if !strings.Contains(errBuf.String(), "ciphertext went with the row") {
		t.Fatalf("the discard must be said out loud: %s", errBuf.String())
	}
	if err := CredentialsUnset(s, proj, "STRIPE_KEY", ""); err == nil || !strings.Contains(err.Error(), "no STRIPE_KEY row") {
		t.Fatalf("second unset: %v", err)
	}
}

// unset is a credential verb: an ordinary env_from_host source is not its to
// remove.
func TestCredentialsUnsetRefusesAPlainSource(t *testing.T) {
	_, proj := testPaths(t)
	path := projectConfigPath(t, proj)
	p, _ := project.Resolve(proj)
	if err := p.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(path, "[env_from_host]\nTERM = \"env:TERM\"\n"); err != nil {
		t.Fatal(err)
	}
	var errBuf bytes.Buffer
	err := CredentialsUnset(ttyStreams(&errBuf), proj, "TERM", "")
	if err == nil || !strings.Contains(err.Error(), "not a credential") || !strings.Contains(err.Error(), "env:TERM") {
		t.Fatalf("want a refusal naming the rule and the value: %v", err)
	}
}

// rekey rotates the PASSPHRASE only: the identity is the same, so every value
// row is byte-identical afterwards — which is what lets drift compare
// credential rows as plain bytes.
func TestCredentialsRekeyLeavesValueRowsByteIdentical(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	s := ttyStreams(&errBuf)
	passphraseSeam(t, "pw", "pw", "v1")
	if err := CredentialsSet(s, proj, "A", false, ""); err != nil {
		t.Fatal(err)
	}
	path := projectConfigPath(t, proj)
	before, _ := config.ParseFile(path, false)

	passphraseSeam(t, "pw", "new", "new")
	if err := CredentialsRekey(s, proj, ""); err != nil {
		t.Fatalf("rekey: %v", err)
	}
	after, _ := config.ParseFile(path, false)
	if before.EnvFromHost["A"] != after.EnvFromHost["A"] {
		t.Fatal("a rekey must leave value rows byte-identical")
	}
	if v, _ := openCredRow(t, path, "new", "A"); string(v) != "v1" {
		t.Fatalf("value after rekey: %q", v)
	}
	raw, _ := os.ReadFile(path)
	block, _, _ := config.ParseCredentialsBlock(raw)
	if _, err := credentials.UnwrapIdentity(block.Identity, "pw"); !errors.Is(err, credentials.ErrBadPassphrase) {
		t.Fatalf("the old passphrase must stop working: %v", err)
	}
}

func TestCredentialsRekeyRefusals(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	// No identity in the file: nothing to rekey.
	if err := CredentialsRekey(ttyStreams(&errBuf), proj, ""); err == nil ||
		!strings.Contains(err.Error(), "no credentials identity") {
		t.Fatalf("rekey without an identity: %v", err)
	}
	// A passphrase never rides a pipe.
	nonTTY := Streams{Out: io.Discard, Err: &errBuf, In: strings.NewReader("pw\n"), TTY: false}
	if err := CredentialsRekey(nonTTY, proj, ""); err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("non-TTY rekey: %v", err)
	}
}

// The compare-and-swap: a write planned against one state of the file must
// not land on another. The race it closes is a `set` encrypting to recipient
// R while a concurrent identity replacement lands R2 — both writes
// "succeed", and the row is permanently undecryptable.
func TestCredentialWritesCompareAndSwap(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	s := ttyStreams(&errBuf)
	passphraseSeam(t, "pw", "pw", "v1")
	if err := CredentialsSet(s, proj, "A", false, ""); err != nil {
		t.Fatal(err)
	}
	path := projectConfigPath(t, proj)
	beforeRaw, _ := os.ReadFile(path)

	// The second writer lands while the first is still at its value prompt —
	// after the first read the file and captured its recipient.
	old := readPassphrase
	t.Cleanup(func() { readPassphrase = old })
	landed := false
	readPassphrase = func(w io.Writer, prompt string) (string, error) {
		if !landed {
			landed = true
			// A whole new identity, exactly the state that makes the first
			// writer's blob undecryptable if its write is allowed to land.
			wrapped, recipient, err := credentials.NewIdentity("other")
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := os.ReadFile(path)
			cfg, _ := config.Parse(raw)
			_ = cfg
			replaced := strings.Replace(string(raw), string(mustBlockIdentity(t, raw)), b64Of(wrapped), 1)
			replaced = strings.Replace(replaced, mustBlockRecipient(t, raw), recipient, 1)
			if err := config.AtomicWrite(path, replaced); err != nil {
				t.Fatal(err)
			}
		}
		return "v2", nil
	}
	err := CredentialsSet(s, proj, "B", false, "")
	if !errors.Is(err, ErrCredentialFileChanged) {
		t.Fatalf("a write over a changed file must be refused: %v", err)
	}
	afterRaw, _ := os.ReadFile(path)
	if strings.Contains(string(afterRaw), "\nB = ") {
		t.Fatal("the refused write must leave nothing behind")
	}
	if bytes.Equal(beforeRaw, afterRaw) {
		t.Fatal("this test needs the second writer to have actually changed the file")
	}
}

func mustBlockIdentity(t *testing.T, raw []byte) []byte {
	t.Helper()
	b, ok, err := config.ParseCredentialsBlock(raw)
	if err != nil || !ok {
		t.Fatalf("block: %v", err)
	}
	return []byte(b64Of(b.Identity))
}

func mustBlockRecipient(t *testing.T, raw []byte) string {
	t.Helper()
	b, _, err := config.ParseCredentialsBlock(raw)
	if err != nil {
		t.Fatal(err)
	}
	return b.Recipient
}

// --layer writes to the named layer's file, and says what that means BEFORE
// the value is accepted: layer changes propagate live to every project
// extending it.
func TestCredentialsSetLayerDisclosesTheWriteTarget(t *testing.T) {
	_, proj := testPaths(t)
	home, err := project.Home()
	if err != nil {
		t.Fatal(err)
	}
	layerPath := config.LayerPath(home, "acme")
	if err := hostopen.PlainMkdirAll(filepath.Dir(layerPath), 0o755, hostopen.StoreOwned); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(layerPath, "[env]\nA = \"b\"\n"); err != nil {
		t.Fatal(err)
	}
	// One project extending it, so the count is a real one.
	if err := config.AtomicWrite(projectConfigPath(t, proj), "extends = \"acme\"\n"); err != nil {
		t.Fatal(err)
	}
	var errBuf bytes.Buffer
	passphraseSeam(t, "pw", "pw", "layer-value")
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "SHARED", false, "acme"); err != nil {
		t.Fatalf("layer set: %v", err)
	}
	out := errBuf.String()
	if !strings.Contains(out, "writes to layer acme") || !strings.Contains(out, "used by 1 project") ||
		!strings.Contains(out, "every project extending it") {
		t.Fatalf("write-target disclosure: %s", out)
	}
	if v, _ := openCredRow(t, layerPath, "pw", "SHARED"); string(v) != "layer-value" {
		t.Fatalf("layer row: %q", v)
	}
	// The project's own config is untouched — a layer write goes to the layer.
	raw, _ := os.ReadFile(projectConfigPath(t, proj))
	if strings.Contains(string(raw), "SHARED") {
		t.Fatalf("the project config must be untouched:\n%s", raw)
	}
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "X", false, "nosuch"); err == nil ||
		!strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("unknown layer: %v", err)
	}
}

// list reads the cascade and decrypts nothing: key, kind, source file.
func TestCredentialsList(t *testing.T) {
	_, proj := testPaths(t)
	var out, errBuf bytes.Buffer
	s := Streams{Out: &out, Err: &errBuf, In: strings.NewReader(""), TTY: true}
	if err := CredentialsList(s, proj); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "no credentials set for this project") {
		t.Fatalf("empty list: %s", out.String())
	}

	passphraseSeam(t, "pw", "pw", "v")
	if err := CredentialsSet(s, proj, "STRIPE_KEY", false, ""); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := CredentialsList(s, proj); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "STRIPE_KEY\tenv\tproject") {
		t.Fatalf("list: %s", out.String())
	}
	if strings.Contains(out.String(), "\"v\"") {
		t.Fatal("list must decrypt nothing")
	}

	// A declared row the cascade does not deliver: the list still shows the
	// row and says what is beating it — the remedy is the winning row, not
	// re-entering a value whose ciphertext already sits in the file.
	raw, _ := os.ReadFile(projectConfigPath(t, proj))
	if err := config.AtomicWrite(projectConfigPath(t, proj), string(raw)+"\n[env]\nSTRIPE_KEY = \"literal\"\n"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := CredentialsList(s, proj); err != nil {
		t.Fatal(err)
	}
	line := out.String()
	if !strings.Contains(line, "STRIPE_KEY\tenv\tproject — not delivered:") ||
		!strings.Contains(line, "[env] literal in project") {
		t.Fatalf("overridden row must render, and name what takes it: %s", line)
	}
}

// The other two ways a declared credential fails to arrive, each named.
func TestCredentialsListNamesWhatTakesTheRow(t *testing.T) {
	for _, tc := range []struct{ name, tail, want string }{
		{"disabled", "\n[env_from_host]\nSTRIPE_KEY = \"\"\n", `disabled by "" in project`},
		{"replaced", "\n[env_from_host]\nSTRIPE_KEY = \"env:STRIPE_KEY\"\n", "replaced by env:STRIPE_KEY in project"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, proj := testPaths(t)
			var out, errBuf bytes.Buffer
			s := Streams{Out: &out, Err: &errBuf, In: strings.NewReader(""), TTY: true}
			passphraseSeam(t, "pw", "pw", "v")
			// The row is set in a LAYER, so a nearer file can beat it while
			// the ciphertext stays where it was written.
			layerPath := config.LayerPath(mustHome(t), "acme")
			if err := hostopen.PlainMkdirAll(filepath.Dir(layerPath), 0o755, hostopen.StoreOwned); err != nil {
				t.Fatal(err)
			}
			if err := config.AtomicWrite(layerPath, ""); err != nil {
				t.Fatal(err)
			}
			if err := CredentialsSet(s, proj, "STRIPE_KEY", false, "acme"); err != nil {
				t.Fatal(err)
			}
			if err := config.AtomicWrite(projectConfigPath(t, proj), "extends = \"acme\"\n"+tc.tail); err != nil {
				t.Fatal(err)
			}
			out.Reset()
			if err := CredentialsList(s, proj); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "layer acme — not delivered: "+tc.want) {
				t.Fatalf("want the losing row in the layer and the reason %q: %s", tc.want, out.String())
			}
		})
	}
}

// One unreadable row takes the WHOLE resolution down (EncryptedRows returns
// no groups at all), and the not-delivered classification is computed from
// that empty set — so every healthy row in the cascade was told it had been
// "replaced by encrypted:[…]" in its own file, by itself. The rows still
// render; the page says delivery is unknown instead of guessing it wrong.
func TestCredentialsListDoesNotSlanderHealthyRowsWhenOneIsBroken(t *testing.T) {
	_, proj := testPaths(t)
	var out, errBuf bytes.Buffer
	s := Streams{Out: &out, Err: &errBuf, In: strings.NewReader(""), TTY: true}
	passphraseSeam(t, "pw", "pw", "v")
	if err := CredentialsSet(s, proj, "STRIPE_KEY", false, ""); err != nil {
		t.Fatal(err)
	}
	// The broken row rides a LAYER, so the project's healthy row is untouched
	// by the edit that breaks the read: a credential on the one env key the
	// delivery stream reserves.
	layerPath := config.LayerPath(mustHome(t), "acme")
	if err := hostopen.PlainMkdirAll(filepath.Dir(layerPath), 0o755, hostopen.StoreOwned); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(layerPath, "[env_from_host]\n"+config.ReservedCredentialItem+" = \"encrypted:AAAA\"\n"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(projectConfigPath(t, proj))
	if err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(projectConfigPath(t, proj), "extends = \"acme\"\n"+string(raw)); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := CredentialsList(s, proj); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errBuf.String(), config.ReservedCredentialItem+"\" is reserved") {
		t.Fatalf("the broken row must still be named on stderr: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), credentialListUnresolved) {
		t.Fatalf("the page must carry the qualifier: %s", out.String())
	}
	if !strings.Contains(out.String(), "STRIPE_KEY\tenv\tproject") {
		t.Fatalf("the healthy row must still render: %s", out.String())
	}
	// The offending row is a row a file declares, and this listing exists
	// because of it — omitting it would show a page whose own qualifier
	// points at a row that isn't there.
	if !strings.Contains(out.String(), config.ReservedCredentialItem+"\tenv\tlayer acme") {
		t.Fatalf("the broken row must render among what the files declare: %s", out.String())
	}
	if strings.Contains(out.String(), "not delivered") {
		t.Fatalf("a healthy row must not be told it was replaced by itself: %s", out.String())
	}
}

// When two files carry the same key, the listing attributes it to the NEAREST
// file — the row the merge would pick. Root-most attribution would show the
// shadowed loser and let the winning row's file hide.
func TestCredentialsListUnresolvedAttributesTheNearestRow(t *testing.T) {
	_, proj := testPaths(t)
	var out, errBuf bytes.Buffer
	s := Streams{Out: &out, Err: &errBuf, In: strings.NewReader(""), TTY: true}
	// A healthy GH_TOKEN in a layer, shadowed by the project's own row for
	// the SAME key; the project's reserved-key row takes resolution down, so
	// the fallback listing is what renders.
	layerPath := config.LayerPath(mustHome(t), "acme")
	if err := hostopen.PlainMkdirAll(filepath.Dir(layerPath), 0o755, hostopen.StoreOwned); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(layerPath, ""); err != nil {
		t.Fatal(err)
	}
	passphraseSeam(t, "pw", "pw", "v")
	if err := CredentialsSet(s, proj, "GH_TOKEN", false, "acme"); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(projectConfigPath(t, proj),
		"extends = \"acme\"\n[env_from_host]\nGH_TOKEN = \"encrypted:AAAA\"\n"+
			config.ReservedCredentialItem+" = \"encrypted:AAAA\"\n"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := CredentialsList(s, proj); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), credentialListUnresolved) {
		t.Fatalf("the page must carry the qualifier: %s", out.String())
	}
	if !strings.Contains(out.String(), "GH_TOKEN\tenv\tproject") {
		t.Fatalf("the key must attribute to the nearest (broken, winning) row: %s", out.String())
	}
	if strings.Contains(out.String(), "GH_TOKEN\tenv\tlayer acme") {
		t.Fatalf("the shadowed layer row must not stand in for the offender: %s", out.String())
	}
}

func mustHome(t *testing.T) string {
	t.Helper()
	home, err := project.Home()
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func b64Of(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// The one seam the CLI tests and the launch tests do not meet at: resolve()
// putting the cascade's credential rows on the view develop reads. Set a
// credential the ordinary way, then take the ordinary resolution and open the
// row with the passphrase — which is the whole loop, end to end.
func TestResolveCarriesTheCascadeCredentialRows(t *testing.T) {
	paths, proj := testPaths(t)
	var errBuf bytes.Buffer
	passphraseSeam(t, "pw", "pw", "sk-live")
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "STRIPE_KEY", false, ""); err != nil {
		t.Fatal(err)
	}
	rv, err := resolve(paths, proj, io.Discard)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if rv.credErr != nil {
		t.Fatalf("credErr: %v", rv.credErr)
	}
	if len(rv.credFiles) != 1 || len(rv.credFiles[0].Rows) != 1 || rv.credFiles[0].Label != "project" {
		t.Fatalf("credFiles = %+v", rv.credFiles)
	}
	unlocked, err := unlockCredentials(ttyStreamsWith(&errBuf, "pw"), CredentialStdin, rv.credFiles)
	if err != nil {
		t.Fatalf("unlock: %v", err)
	}
	p, err := decryptCredentialsLocked(rv.credFiles, unlocked, false)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if string(p.values["STRIPE_KEY"]) != "sk-live" || p.manifest != "STRIPE_KEY env\n" {
		t.Fatalf("payload = %q / %q", p.values["STRIPE_KEY"], p.manifest)
	}
}

// ttyStreamsWith is ttyStreams with a stdin the stdin-mode unlock can read.
// A layer file is reachable from every project extending it, so the lock a
// credential write takes belongs to the FILE, not to the caller: two projects
// writing one layer take the same lock, and neither takes its own.
func TestLayerCredentialWritesTakeTheLayerLock(t *testing.T) {
	pA, projA := testPaths(t)
	projB := t.TempDir()
	pB, err := project.Resolve(projB)
	if err != nil {
		t.Fatal(err)
	}
	if err := pB.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	layerPath := config.LayerPath(pA.Home, "acme")
	if err := hostopen.PlainMkdirAll(filepath.Dir(layerPath), 0o755, hostopen.StoreOwned); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(layerPath, "[env]\nA = \"b\"\n"); err != nil {
		t.Fatal(err)
	}

	tA, err := credentialTarget(projA, "acme")
	if err != nil {
		t.Fatal(err)
	}
	tB, err := credentialTarget(projB, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if tA.lockFile != tB.lockFile || tA.lockFile != config.LayerLockPath(pA.Home, "acme") {
		t.Fatalf("two projects writing one layer must share the layer's own lock: %q vs %q", tA.lockFile, tB.lockFile)
	}
	if tA.lockFile == pA.LockFile || tB.lockFile == pB.LockFile {
		t.Fatal("a project setup lock cannot serialize two projects writing one layer")
	}
	// A project target keeps the project lock — sibling worktree sessions
	// share one store, and that is the contender there.
	own, err := credentialTarget(projA, "")
	if err != nil {
		t.Fatal(err)
	}
	if own.lockFile != pA.LockFile {
		t.Fatalf("project target lock = %q, want the project setup lock", own.lockFile)
	}

	// And it is a real mutex, not a path: held as the other project would
	// hold it, this project's write waits instead of racing the compare.
	holder, err := lock.Acquire(tB.lockFile)
	if err != nil {
		t.Fatal(err)
	}
	passphraseSeam(t, "pw", "pw", "layer-value")
	var out safeBuffer
	var wg sync.WaitGroup
	var done atomic.Bool
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := CredentialsSet(Streams{Out: io.Discard, Err: &out, In: strings.NewReader(""), TTY: true}, projA, "SHARED", false, "acme"); err != nil {
			t.Errorf("contended layer set: %v", err)
		}
		done.Store(true)
	}()
	for i := 0; i < 200 && !strings.Contains(out.String(), "waiting"); i++ {
		sleepMs(10)
	}
	if done.Load() {
		t.Fatal("the write landed while another project held the layer lock")
	}
	if err := holder.Release(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if v, _ := openCredRow(t, layerPath, "pw", "SHARED"); string(v) != "layer-value" {
		t.Fatalf("value after the lock freed: %q", v)
	}
}

// `byre dockerrun` prints what develop would run — and for a project with
// declared credentials, what develop runs is a box ARMED to fail closed
// without them. A printed command that omitted the arming would hand the
// user a silent credential-less launch, so the gate rides the argv and the
// stderr note explains it, exactly as the firewall's does.
func TestDockerRunCarriesTheCredentialGate(t *testing.T) {
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	passphraseSeam(t, "pw", "pw", "sk-live-9")
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "STRIPE_KEY", false, ""); err != nil {
		t.Fatal(err)
	}
	s, out, runErr := testStreams("", false)
	if err := DockerRun(s, proj); err != nil {
		t.Fatal(err)
	}
	cmd := out.String()
	for _, want := range []string{"-e BYRE_CRED_EXPECT=1", credTmpfsTarget} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("the printed command must carry %q so the box fails closed:\n%s", want, cmd)
		}
	}
	if strings.Contains(cmd, "credential gate") {
		t.Error("the note must not pollute stdout")
	}
	if !strings.Contains(runErr.String(), "credential gate") || !strings.Contains(runErr.String(), "byre develop") {
		t.Fatalf("dockerrun must say the box stops at its credential gate: %q", runErr.String())
	}
}

// A credential row byre cannot READ arms no gate — and the rows are still
// declared, so a command printed anyway would launch a box that declares
// credentials and waits for none. dockerrun refuses instead, the way develop
// does, rather than handing over a runnable ungated line with a warning
// beside it.
func TestDockerRunRefusesUnreadableCredentialRows(t *testing.T) {
	// The two shapes that reach this gate. A DAMAGED payload is not among
	// them: env_from_host's own scheme validation refuses it at config load,
	// so the command never resolves at all — also fail-closed, one stage
	// earlier.
	for _, tc := range []struct {
		name, body, frag string
	}{
		{"reserved key", "[env_from_host]\nmanifest = \"encrypted:AAAA\"\n", "reserved"},
		{"unreadable identity", "[env_from_host]\nA = \"encrypted:AAAA\"\n\n[credentials]\nidentity = \"!!\"\nrecipient = \"age1x\"\n", "identity is not valid base64"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, proj := testPaths(t)
			if err := config.AtomicWrite(filepath.Join(p.Dir, config.ProjectConfigName), tc.body); err != nil {
				t.Fatal(err)
			}
			s, out, errBuf := testStreams("", false)
			err := DockerRun(s, proj)
			if err == nil {
				t.Fatal("a config whose credential rows byre cannot read must refuse, not print an ungated command")
			}
			if !strings.Contains(err.Error(), tc.frag) || !strings.Contains(err.Error(), "byre credentials unset") {
				t.Fatalf("the refusal must name the broken row and the remedy: %v", err)
			}
			if out.String() != "" || strings.Contains(errBuf.String(), "docker run") {
				t.Fatalf("no runnable command may escape the refusal:\nout=%q\nerr=%q", out.String(), errBuf.String())
			}
		})
	}
}

// No declared credentials, no gate and no note.
func TestDockerRunWithoutCredentialsStaysQuiet(t *testing.T) {
	_, proj := testPaths(t)
	s, out, errBuf := testStreams("", false)
	if err := DockerRun(s, proj); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "BYRE_CRED_EXPECT") || strings.Contains(errBuf.String(), "credential gate") {
		t.Fatalf("unarmed project got a credential gate:\n%s\n%s", out.String(), errBuf.String())
	}
}

func ttyStreamsWith(errBuf *bytes.Buffer, stdin string) Streams {
	return Streams{Out: io.Discard, Err: errBuf, In: strings.NewReader(stdin + "\n"), TTY: false}
}

// ---- the editor's write path (configui.CredentialAdmin) --------------------

// The editor sets credentials through the SAME path the verb does: one file,
// one identity minted on the first value, every later value encrypted to the
// recipient that identity left in the clear (which is why the editor's second
// credential never asks for a passphrase again).
func TestEditorAdminMintsOnceAndWritesDecryptableRows(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	var errBuf bytes.Buffer
	a := &credentialAdmin{s: ttyStreams(&errBuf), t: projectCredTarget(p)}

	if has, err := a.HasIdentity(); err != nil || has {
		t.Fatalf("a fresh project config already claims an identity: %v %v", has, err)
	}
	res, err := a.Set(configui.CredentialWrite{Key: "STRIPE_KEY", Kind: credentials.KindEnv, Value: []byte("sk-live-1"), Passphrase: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(p.Dir, config.ProjectConfigName)
	value, kind := openCredRow(t, path, "pw", "STRIPE_KEY")
	if string(value) != "sk-live-1" || kind != credentials.KindEnv {
		t.Fatalf("round trip: %q %s", value, kind)
	}
	// The row handed back is the row in the file: the editor puts it in its
	// working state, and a later whole-file save must write the same bytes.
	cfg, err := config.ParseFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EnvFromHost["STRIPE_KEY"] != res.Row {
		t.Fatalf("returned row %q, file has %q", res.Row, cfg.EnvFromHost["STRIPE_KEY"])
	}
	// And the bytes come back with it: the editor's save baseline is what this
	// write produced, not a re-read taken after the lock let go.
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(res.File, onDisk) {
		t.Fatalf("Set returned %d bytes, the file holds %d", len(res.File), len(onDisk))
	}

	// The second value needs no passphrase, and does not re-mint: the identity
	// (and therefore every row already written under it) is untouched.
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if has, err := a.HasIdentity(); err != nil || !has {
		t.Fatalf("HasIdentity after the mint = %v %v", has, err)
	}
	if _, err := a.Set(configui.CredentialWrite{Key: "TLS_CERT", Kind: credentials.KindFile, Value: []byte("-----BEGIN-----\n")}); err != nil {
		t.Fatalf("second set: %v", err)
	}
	if v, k := openCredRow(t, path, "pw", "TLS_CERT"); string(v) != "-----BEGIN-----\n" || k != credentials.KindFile {
		t.Fatalf("second round trip: %q %s", v, k)
	}
	if v, _ := openCredRow(t, path, "pw", "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatalf("the first value moved: %q", v)
	}
	beforeBlock, _, err := config.ParseCredentialsBlock(before)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	afterBlock, _, err := config.ParseCredentialsBlock(after)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforeBlock.Identity, afterBlock.Identity) || beforeBlock.Recipient != afterBlock.Recipient {
		t.Fatal("the second value re-minted the file's identity")
	}
}

// A write arriving with no passphrase for a file with no identity is ONE
// situation: the editor asked HasIdentity at accept, was told yes, and the
// block went away before the write. The refusal names that, because nobody
// chose an empty passphrase here and "an empty passphrase is worthless" would
// describe a decision the user never made.
func TestEditorAdminRefusesWhenTheIdentityVanishedUnderTheForm(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	var errBuf bytes.Buffer
	a := &credentialAdmin{s: ttyStreams(&errBuf), t: projectCredTarget(p)}
	_, err := a.Set(configui.CredentialWrite{Key: "STRIPE_KEY", Kind: credentials.KindEnv, Value: []byte("sk-live-1")})
	if err == nil || !strings.Contains(err.Error(), "had a credentials identity when this value was accepted") {
		t.Fatalf("err = %v, want the identity-changed rule", err)
	}
	if strings.Contains(err.Error(), credentials.EmptyPassphraseWorthless) {
		t.Fatalf("err = %v — the empty-passphrase refusal describes a decision nobody made here", err)
	}
	if strings.Contains(err.Error(), "gained a credentials identity") {
		t.Fatalf("err = %v — that is the other direction's message", err)
	}
	if _, serr := os.Stat(filepath.Join(p.Dir, config.ProjectConfigName)); serr == nil {
		t.Fatal("a refused write still wrote the config file")
	}
}

// The other direction of the same race: accept said the file had NO identity,
// the modal took a new passphrase, and a block appeared before the write.
// Encrypting to the block that is there would succeed — and leave the user
// holding a passphrase that opens nothing, since the value would answer to the
// file's own. Refused, and named as what happened.
func TestEditorAdminRefusesWhenAnIdentityAppearedUnderTheForm(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	var errBuf bytes.Buffer
	a := &credentialAdmin{s: ttyStreams(&errBuf), t: projectCredTarget(p)}
	// The identity the OTHER session landed while the modal was up.
	if _, err := a.Set(configui.CredentialWrite{Key: "FIRST", Kind: credentials.KindEnv, Value: []byte("one"), Passphrase: "theirs"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(p.Dir, config.ProjectConfigName)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	_, err = a.Set(configui.CredentialWrite{Key: "STRIPE_KEY", Kind: credentials.KindEnv, Value: []byte("sk-live-1"), Passphrase: "mine"})
	if err == nil || !strings.Contains(err.Error(), "gained a credentials identity while the form was open") {
		t.Fatalf("err = %v, want the identity-appeared rule", err)
	}
	if strings.Contains(err.Error(), "had a credentials identity when this value was accepted") {
		t.Fatalf("err = %v — that is the other direction's message", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a refused write still changed the file")
	}
}

// The reserved key is refused by the editor's path too — the manifest travels
// to the box under that name, and a credential cannot.
func TestEditorAdminRefusesTheReservedKey(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	var errBuf bytes.Buffer
	a := &credentialAdmin{s: ttyStreams(&errBuf), t: projectCredTarget(p)}
	if _, err := a.Set(configui.CredentialWrite{Key: config.ReservedCredentialItem, Kind: credentials.KindEnv, Value: []byte("x"), Passphrase: "pw"}); err == nil ||
		!strings.Contains(err.Error(), "reserved") {
		t.Fatalf("err = %v, want the reserved-key rule", err)
	}
}

// A layer edit writes a file every project extending it reads, so the editor's
// admin carries the same disclosure the CLI prints — and takes the LAYER's
// lock, not the caller's, so an editor save and any other writer of that file
// serialize instead of racing the compare-and-swap.
func TestEditorAdminOnALayerDisclosesAndTakesTheLayerLock(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	layerPath := config.LayerPath(p.Home, "acme")
	if err := hostopen.PlainMkdirAll(filepath.Dir(layerPath), 0o755, hostopen.StoreOwned); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(layerPath, "[env]\nA = \"b\"\n"); err != nil {
		t.Fatal(err)
	}
	target := layerCredTarget(p.Home, "acme")
	var out safeBuffer // written by the waiting set, read here
	a := &credentialAdmin{s: Streams{Out: io.Discard, Err: &out, In: strings.NewReader(""), TTY: true}, t: target}

	d := a.Disclosure()
	if !strings.Contains(d, "layer acme") || !strings.Contains(d, "every project extending it") {
		t.Fatalf("disclosure = %q", d)
	}
	if target.lockFile != config.LayerLockPath(p.Home, "acme") || target.lockFile == p.LockFile {
		t.Fatalf("layer write takes %q, want the layer's own lock", target.lockFile)
	}

	// Held as another writer of that file would hold it: the editor's set
	// waits its turn rather than racing.
	holder, err := lock.Acquire(target.lockFile)
	if err != nil {
		t.Fatal(err)
	}
	var done atomic.Bool
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, serr := a.Set(configui.CredentialWrite{Key: "SHARED", Kind: credentials.KindEnv, Value: []byte("layer-value"), Passphrase: "pw"}); serr != nil {
			t.Errorf("contended layer set: %v", serr)
		}
		done.Store(true)
	}()
	for i := 0; i < 200 && !strings.Contains(out.String(), "waiting"); i++ {
		sleepMs(10)
	}
	if done.Load() {
		t.Fatal("the editor's layer write did not wait for the layer lock")
	}
	if err := holder.Release(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if v, _ := openCredRow(t, layerPath, "pw", "SHARED"); string(v) != "layer-value" {
		t.Fatalf("round trip: %q", v)
	}
}

// An accept that converts an [env] literal writes the encrypted row and removes
// the literal in ONE compare-and-swap. Split across two writes, the literal sat
// on disk until ^s — and an [env] literal takes the key out of env_from_host
// entirely (ADR 0026), so a quit in between delivered the old plaintext to the
// box while the editor's status said the credential was set.
func TestEditorAdminConvertsAnEnvLiteralInTheSameWrite(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	path := filepath.Join(p.Dir, config.ProjectConfigName)
	if err := config.AtomicWrite(path, "[env]\nSTRIPE_KEY = \"plaintext-key\"\nKEEP = \"other\"\n"); err != nil {
		t.Fatal(err)
	}
	var errBuf bytes.Buffer
	a := &credentialAdmin{s: ttyStreams(&errBuf), t: projectCredTarget(p)}

	res, err := a.Set(configui.CredentialWrite{
		Key: "STRIPE_KEY", Kind: credentials.KindEnv, Value: []byte("sk-live-1"),
		Passphrase: "pw", RemoveEnv: "STRIPE_KEY",
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.ParseFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if v, still := cfg.Env["STRIPE_KEY"]; still {
		t.Fatalf("[env] still holds %q — the literal outlived the write that replaced it", v)
	}
	if cfg.Env["KEEP"] != "other" {
		t.Fatalf("[env] KEEP = %q — the write took a row it was never given", cfg.Env["KEEP"])
	}
	if cfg.EnvFromHost["STRIPE_KEY"] != res.Row {
		t.Fatalf("env_from_host holds %q, the write returned %q", cfg.EnvFromHost["STRIPE_KEY"], res.Row)
	}
	// And the launch side takes it: the row is the winning one, and its file
	// carries the identity that opens it.
	groups, gerr := config.EncryptedRows([]config.CascadeFile{{Label: "project", Path: path, Raw: res.File, Cfg: cfg}})
	if gerr != nil {
		t.Fatal(gerr)
	}
	if len(groups) != 1 || len(groups[0].Rows) != 1 || groups[0].Rows[0].Key != "STRIPE_KEY" || !groups[0].HasBlock {
		t.Fatalf("the launch side does not deliver the converted row: %+v", groups)
	}
	if v, _ := openCredRow(t, path, "pw", "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatalf("round trip: %q", v)
	}
}

// The sibling: an ordinary env_from_host row re-authored as a credential under
// a NEW key. The old row is removed by the same write that adds the new one, or
// it outlives the edit that replaced it and keeps delivering.
func TestEditorAdminRemovesTheRowAKeyChangeReplaces(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	path := filepath.Join(p.Dir, config.ProjectConfigName)
	if err := config.AtomicWrite(path, "[env_from_host]\nOLD_KEY = \"env:HOST_TOKEN\"\nKEEP = \"env:KEEP\"\n"); err != nil {
		t.Fatal(err)
	}
	var errBuf bytes.Buffer
	a := &credentialAdmin{s: ttyStreams(&errBuf), t: projectCredTarget(p)}

	if _, err := a.Set(configui.CredentialWrite{
		Key: "NEW_KEY", Kind: credentials.KindEnv, Value: []byte("sk-live-1"),
		Passphrase: "pw", RemoveEnvFromHost: "OLD_KEY",
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.ParseFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if v, still := cfg.EnvFromHost["OLD_KEY"]; still {
		t.Fatalf("env_from_host still holds OLD_KEY = %q", v)
	}
	if cfg.EnvFromHost["KEEP"] != "env:KEEP" {
		t.Fatalf("KEEP = %q — the write took a row it was never given", cfg.EnvFromHost["KEEP"])
	}
	if v, _ := openCredRow(t, path, "pw", "NEW_KEY"); string(v) != "sk-live-1" {
		t.Fatalf("round trip: %q", v)
	}
}

// The editor's Rekey rides the same unwrap-and-CAS as the verb: the new
// passphrase opens the same rows, the old one is ErrBadPassphrase, and
// every value row stays byte-identical.
func TestEditorAdminRekeyRoundTripsAndLeavesValueRowsUntouched(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	var errBuf bytes.Buffer
	a := &credentialAdmin{s: ttyStreams(&errBuf), t: projectCredTarget(p)}
	if _, err := a.Set(configui.CredentialWrite{Key: "STRIPE_KEY", Kind: credentials.KindEnv, Value: []byte("sk-live-1"), Passphrase: "pw"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(p.Dir, config.ProjectConfigName)
	before, err := config.ParseFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	beforeRow := before.EnvFromHost["STRIPE_KEY"]

	res, err := a.Rekey("pw", "new")
	if err != nil {
		t.Fatalf("Rekey: %v", err)
	}
	after, err := config.ParseFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if after.EnvFromHost["STRIPE_KEY"] != beforeRow {
		t.Fatal("a rekey must leave value rows byte-identical")
	}
	if v, _ := openCredRow(t, path, "new", "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatalf("value after rekey under the new passphrase: %q", v)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(res.File, raw) {
		t.Fatalf("Rekey returned %d bytes, the file holds %d", len(res.File), len(raw))
	}
	block, _, err := config.ParseCredentialsBlock(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := credentials.UnwrapIdentity(block.Identity, "pw"); !errors.Is(err, credentials.ErrBadPassphrase) {
		t.Fatalf("the old passphrase must stop working: %v", err)
	}
}

// A file with credential rows and no [credentials] block: minting proceeds (the
// rows are already undecryptable, a launch already stops on them, and refusing
// would send the user on an unset-first errand that buys no safety), but the
// prompt says what is true — the new passphrase does not open them.
func TestCredentialsSetWarnsAboutRowsWhoseIdentityIsMissing(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, proj := testPaths(t)
	path := filepath.Join(p.Dir, config.ProjectConfigName)
	if err := config.AtomicWrite(path, "[env_from_host]\nORPHAN = \"encrypted:AAAA\"\n"); err != nil {
		t.Fatal(err)
	}
	passphraseSeam(t, "pw", "pw", "sk-live-1")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "STRIPE_KEY", false, ""); err != nil {
		t.Fatalf("set: %v", err)
	}
	if !strings.Contains(errBuf.String(), credentials.OrphanRowsWarning(1)) {
		t.Fatalf("the mint said nothing about the orphaned row:\n%s", errBuf.String())
	}
	if v, _ := openCredRow(t, path, "pw", "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatalf("the set was blocked instead of warned: %q", v)
	}
	// And a file with an identity says nothing: the warning is about orphans,
	// not about credentials.
	errBuf.Reset()
	passphraseSeam(t, "tok")
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "GH_TOKEN", false, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(errBuf.String(), "whose identity is missing") {
		t.Fatalf("a file WITH an identity got the orphan warning:\n%s", errBuf.String())
	}
}

// The documented recovery for a forgotten passphrase: unset every row, delete
// the [credentials] block from the file by hand, then set again. The next set
// finds no block, so it mints a FRESH identity under a new passphrase -- the
// forgotten one is never asked for, and it opens nothing afterwards.
func TestForgottenPassphraseRecoveryMintsAFreshIdentity(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	_, proj := testPaths(t)
	var errBuf bytes.Buffer
	s := ttyStreams(&errBuf)
	passphraseSeam(t, "forgotten", "forgotten", "v1")
	if err := CredentialsSet(s, proj, "A", false, ""); err != nil {
		t.Fatal(err)
	}
	passphraseSeam(t, "v2")
	if err := CredentialsSet(s, proj, "B", false, ""); err != nil {
		t.Fatal(err)
	}
	path := projectConfigPath(t, proj)
	raw, _ := os.ReadFile(path)
	oldBlock, _, _ := config.ParseCredentialsBlock(raw)

	// Step 1: unset each row. The identity stays behind.
	for _, k := range []string{"A", "B"} {
		if err := CredentialsUnset(s, proj, k, ""); err != nil {
			t.Fatalf("unset %s: %v", k, err)
		}
	}
	// Step 2: delete the [credentials] section by hand.
	raw, _ = os.ReadFile(path)
	var kept []string
	inBlock := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			inBlock = trimmed == "[credentials]"
		}
		if !inBlock {
			kept = append(kept, line)
		}
	}
	if err := config.AtomicWrite(path, strings.Join(kept, "\n")); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(path); strings.Contains(string(after), "[credentials]") {
		t.Fatalf("hand edit left the block behind:\n%s", after)
	}

	// Step 3: set again. Only the new passphrase (twice) and the value are
	// asked for -- never the forgotten one.
	calls, _ := passphraseSeam(t, "fresh", "fresh", "v3")
	errBuf.Reset()
	if err := CredentialsSet(s, proj, "A", false, ""); err != nil {
		t.Fatalf("set after recovery: %v", err)
	}
	if *calls != 3 {
		t.Fatalf("recovery set asked %d prompts, want 3 (new, confirm, value)", *calls)
	}
	if !strings.Contains(errBuf.String(), "minted this file's credentials identity") {
		t.Fatalf("recovery set did not mint a fresh identity:\n%s", errBuf.String())
	}
	if v, _ := openCredRow(t, path, "fresh", "A"); string(v) != "v3" {
		t.Fatalf("new passphrase must open the new row: %q", v)
	}
	raw, _ = os.ReadFile(path)
	newBlock, _, _ := config.ParseCredentialsBlock(raw)
	if newBlock.Recipient == oldBlock.Recipient {
		t.Fatal("recovery reused the old identity; it must mint a new one")
	}
	if _, err := credentials.UnwrapIdentity(newBlock.Identity, "forgotten"); !errors.Is(err, credentials.ErrBadPassphrase) {
		t.Fatalf("the forgotten passphrase must open nothing after recovery: %v", err)
	}
}
