package commands

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/project"
)

func globalConfigPath(t *testing.T) string {
	t.Helper()
	home, err := project.Home()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(home, "default.config")
}

// --global mints the global config's own identity and writes the row there;
// the project's config is not touched.
func TestCredentialsSetGlobalMintsTheIdentityAndWritesTheRow(t *testing.T) {
	_, proj := testPaths(t)
	projPath := projectConfigPath(t, proj)
	mustWriteFile(t, projPath, []byte("[env]\nA = \"b\"\n"), 0o644)
	before, _ := os.ReadFile(projPath)
	passphraseSeam(t, "pw", "pw", "or-key-1")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "OPENROUTER_KEY", false, true, "", ""); err != nil {
		t.Fatalf("global set: %v", err)
	}
	if v, _ := openCredRow(t, globalConfigPath(t), "pw", "OPENROUTER_KEY"); string(v) != "or-key-1" {
		t.Fatalf("global row: %q", v)
	}
	after, _ := os.ReadFile(projPath)
	if !bytes.Equal(before, after) {
		t.Fatalf("the project config must be byte-identical:\n%s", after)
	}
}

// --global belongs to no project: from a directory byre has never seen, on a
// machine with no byre home yet, it creates the home and the global config
// and enrolls no project store for the directory it ran in.
func TestCredentialsSetGlobalEnrollsNoProject(t *testing.T) {
	home := filepath.Join(t.TempDir(), "fresh-byre-home")
	t.Setenv("BYRE_HOME", home)
	proj := t.TempDir()
	passphraseSeam(t, "pw", "pw", "v")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "K", false, true, "", ""); err != nil {
		t.Fatalf("global set on a fresh machine: %v", err)
	}
	if v, _ := openCredRow(t, filepath.Join(home, "default.config"), "pw", "K"); string(v) != "v" {
		t.Fatalf("global row: %q", v)
	}
	if _, err := os.Stat(filepath.Join(home, "projects")); !os.IsNotExist(err) {
		t.Fatalf("a --global write must enroll no project (projects dir stat err = %v)", err)
	}
}

func TestGlobalWriteDisclosureNamesEveryProject(t *testing.T) {
	testPaths(t)
	path := globalConfigPath(t)
	passphraseSeam(t, "pw", "pw", "v")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), t.TempDir(), "K", false, true, "", ""); err != nil {
		t.Fatal(err)
	}
	out := errBuf.String()
	if !strings.Contains(out, GlobalWriteEveryProject) || !strings.Contains(out, path) {
		t.Fatalf("the global write must disclose its reach and name the file: %s", out)
	}
	// Before the value is accepted, not after the write.
	if i, j := strings.Index(out, GlobalWriteEveryProject), strings.Index(out, "credential K set"); i < 0 || j < 0 || i > j {
		t.Fatalf("the disclosure must precede the write: %s", out)
	}
}

func TestGlobalCredentialWritesTakeTheDefaultLock(t *testing.T) {
	p, proj := testPaths(t)
	target, err := credentialTarget(proj, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if target.lockFile != config.DefaultLockPath(p.Home) {
		t.Fatalf("global target lock = %q, want the default lock", target.lockFile)
	}
	passphraseSeam(t, "pw", "pw", "global-value")
	path := globalConfigPath(t)
	assertWaitsOnDefaultLock(t, p.Home, func(s Streams) error {
		return CredentialsSet(s, proj, "SHARED", false, true, "", "")
	}, func() bool {
		raw, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(raw), "SHARED")
	})
	if v, _ := openCredRow(t, path, "pw", "SHARED"); string(v) != "global-value" {
		t.Fatalf("value after the lock freed: %q", v)
	}
}

// A change to the global config between the verb's read and its write is
// refused, leaving the file as the other writer left it.
func TestGlobalCredentialWritesCompareAndSwap(t *testing.T) {
	_, proj := testPaths(t)
	passphraseSeam(t, "pw", "pw", "v1")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "A", false, true, "", ""); err != nil {
		t.Fatal(err)
	}
	path := globalConfigPath(t)
	old := readPassphrase
	t.Cleanup(func() { readPassphrase = old })
	var moved []byte
	readPassphrase = func(w io.Writer, prompt string) (string, error) {
		if moved == nil {
			raw, _ := os.ReadFile(path)
			moved = append(raw, []byte("\n# another writer was here\n")...)
			if err := config.AtomicWrite(path, string(moved)); err != nil {
				t.Fatal(err)
			}
		}
		return "v2", nil
	}
	err := CredentialsSet(ttyStreams(&errBuf), proj, "B", false, true, "", "")
	if !errors.Is(err, ErrCredentialFileChanged) {
		t.Fatalf("a write over a changed global config must be refused: %v", err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(after, moved) {
		t.Fatalf("the refused write must leave the other writer's file as it was:\n%s", after)
	}
}

func TestCredentialsUnsetAndRekeyGlobal(t *testing.T) {
	_, proj := testPaths(t)
	path := globalConfigPath(t)
	passphraseSeam(t, "pw", "pw", "v", "pw", "pw2", "pw2")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "A", false, true, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := CredentialsRekey(ttyStreams(&errBuf), proj, true, ""); err != nil {
		t.Fatalf("global rekey: %v", err)
	}
	if v, _ := openCredRow(t, path, "pw2", "A"); string(v) != "v" {
		t.Fatalf("after rekey the new passphrase must open the row: %q", v)
	}
	if err := CredentialsUnset(ttyStreams(&errBuf), proj, "A", true, ""); err != nil {
		t.Fatalf("global unset: %v", err)
	}
	cfg, err := config.ParseFile(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.EnvFromHost["A"]; ok {
		t.Fatal("unset --global must remove the global row")
	}
}

// Every repair message that names a credentials verb names the flag for the
// file that carries the row: an unqualified verb acts on the project config.
func TestCredentialRepairMessagesNameTheContributingFile(t *testing.T) {
	cases := []struct{ label, flag string }{
		{"default", " --global"},
		{"layer:acme", " --layer acme"},
		{"project", ""},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			g := credGroup(t, tc.label, "pw", map[string]string{"STRIPE_KEY": "v"})

			lost := refuseAfterAttempts(g).Error()
			if !strings.Contains(lost, "(byre credentials unset STRIPE_KEY"+tc.flag+")") {
				t.Fatalf("lost-passphrase refusal must name the file's unset: %s", lost)
			}

			g.HasBlock, g.Block = false, config.CredentialsBlock{}
			var errBuf bytes.Buffer
			_, err := unlockCredentials(ttyStreams(&errBuf), CredentialAsk, []config.CredentialFile{g})
			if err == nil || !strings.Contains(err.Error(), "(byre credentials set STRIPE_KEY"+tc.flag+")") {
				t.Fatalf("missing-identity refusal must name the file's set: %v", err)
			}
		})
	}
}

// No credentials verb writes a template, so a template row's repair names no
// verb: it names the template's file (in the attribution) and says why.
func TestCredentialRepairMessagesForATemplateRowNameNoVerb(t *testing.T) {
	g := credGroup(t, "template:go", "pw", map[string]string{"STRIPE_KEY": "v"})
	lost := refuseAfterAttempts(g).Error()
	g.HasBlock, g.Block = false, config.CredentialsBlock{}
	var errBuf bytes.Buffer
	_, err := unlockCredentials(ttyStreams(&errBuf), CredentialAsk, []config.CredentialFile{g})
	if err == nil {
		t.Fatal("a row with no block must stop")
	}
	for name, msg := range map[string]string{"lost passphrase": lost, "missing identity": err.Error()} {
		if !strings.Contains(msg, g.Path) || !strings.Contains(msg, config.TemplateCredentialRepair) {
			t.Errorf("%s: must name the template file and the hand-edit repair: %s", name, msg)
		}
		if strings.Contains(msg, "byre credentials set") || strings.Contains(msg, "byre credentials unset") {
			t.Errorf("%s: names a credentials verb for a template row: %s", name, msg)
		}
	}
}

// A planted credential row on a bash-owned key in the global config: the set
// refusal's unset remedy targets the global config.
func TestCredentialsSetGlobalBashOwnedKeyNamesGlobalUnset(t *testing.T) {
	_, proj := testPaths(t)
	row, err := config.FormatEncryptedRow(credentials.KindEnv, []byte("ciphertext"))
	if err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, globalConfigPath(t), []byte("[env_from_host]\nSECONDS = \""+row+"\"\n"), 0o644)
	var errBuf bytes.Buffer
	err = CredentialsSet(ttyStreams(&errBuf), proj, "SECONDS", false, true, "", "")
	if err == nil || !strings.Contains(err.Error(), "byre credentials unset SECONDS --global") {
		t.Fatalf("planted bash-owned global row: %v", err)
	}
}

// Minting the global identity over orphaned rows: the warning's unset
// targets the global config.
func TestCredentialsSetGlobalOrphanWarningNamesGlobalUnset(t *testing.T) {
	_, proj := testPaths(t)
	row, err := config.FormatEncryptedRow(credentials.KindEnv, []byte("ciphertext"))
	if err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, globalConfigPath(t), []byte("[env_from_host]\nOLD = \""+row+"\"\n"), 0o644)
	passphraseSeam(t, "pw", "pw", "v")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "NEW", false, true, "", ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errBuf.String(), credentials.OrphanRowsWarning(1, "byre credentials unset KEY --global")) {
		t.Fatalf("the orphan warning must name the global unset: %s", errBuf.String())
	}
}

// --global with --layer names two files; the seam refuses rather than
// picking one, and nothing is created for either.
func TestCredentialTargetRefusesGlobalWithLayer(t *testing.T) {
	_, proj := testPaths(t)
	_, err := credentialTarget(proj, true, "acme")
	if err == nil || !strings.Contains(err.Error(), "--global and --layer acme are different files") {
		t.Fatalf("credentialTarget(global, layer) = %v, want the both-set refusal", err)
	}
	if _, err := os.Stat(globalConfigPath(t)); err == nil {
		t.Fatal("a refused target must not create the global config")
	}
}
