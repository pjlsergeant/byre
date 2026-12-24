package commands

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/configui"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/hostopen"
	"github.com/pjlsergeant/byre/internal/project"
)

// editorTargets is every file an editor can write credentials to.
func editorTargets(t *testing.T, p project.Paths) map[string]credTarget {
	t.Helper()
	layerPath := config.LayerPath(p.Home, "acme")
	if err := hostopen.PlainMkdirAll(filepath.Dir(layerPath), 0o755, hostopen.StoreOwned); err != nil {
		t.Fatal(err)
	}
	return map[string]credTarget{
		"project": projectCredTarget(p),
		"layer":   layerCredTarget(p.Home, "acme"),
		"global":  globalCredTarget(p.Home),
	}
}

// assertEditorDrift is the moved-file refusal's rule: the editor's drift
// wording, and the one remedy it offers.
func assertEditorDrift(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, configui.ErrDrift) || !strings.Contains(err.Error(), "quit and reopen") {
		t.Fatalf("want the editor drift refusal, got: %v", err)
	}
}

func foreignEdit(t *testing.T, path string) []byte {
	t.Helper()
	raw, _ := os.ReadFile(path)
	moved := append(append([]byte{}, raw...), []byte("\n[env]\nFROM_OTHER = \"1\"\n")...)
	if err := config.AtomicWrite(path, string(moved)); err != nil {
		t.Fatal(err)
	}
	return moved
}

// An editor credential set is held to the editor's own baseline: a file
// another writer changed since then is refused, and that writer's change is
// left exactly as it landed.
func TestEditorCredentialSetRefusesAFileThatMovedSinceTheBaseline(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	for name, target := range editorTargets(t, p) {
		t.Run(name, func(t *testing.T) {
			if err := config.AtomicWrite(target.path, "[env]\nA = \"b\"\n"); err != nil {
				t.Fatal(err)
			}
			var errBuf bytes.Buffer
			a := &credentialAdmin{s: ttyStreams(&errBuf), t: target}
			base := diskBase(t, a)
			moved := foreignEdit(t, target.path)
			_, err := a.Set(configui.CredentialWrite{Key: "K", Kind: credentials.KindEnv, Value: []byte("v"), Passphrase: "pw", Base: base})
			assertEditorDrift(t, err)
			if after, _ := os.ReadFile(target.path); !bytes.Equal(after, moved) {
				t.Fatalf("the refused write changed the file:\n%s", after)
			}
		})
	}
}

func TestEditorCredentialRekeyRefusesAFileThatMovedSinceTheBaseline(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	for name, target := range editorTargets(t, p) {
		t.Run(name, func(t *testing.T) {
			var errBuf bytes.Buffer
			a := &credentialAdmin{s: ttyStreams(&errBuf), t: target}
			res, err := a.Set(configui.CredentialWrite{Key: "K", Kind: credentials.KindEnv, Value: []byte("v"), Passphrase: "pw", Base: diskBase(t, a)})
			if err != nil {
				t.Fatal(err)
			}
			moved := foreignEdit(t, target.path)
			_, err = a.Rekey("pw", "new", configui.CredentialBase{Raw: res.File})
			assertEditorDrift(t, err)
			if after, _ := os.ReadFile(target.path); !bytes.Equal(after, moved) {
				t.Fatalf("the refused rekey changed the file:\n%s", after)
			}
			if v, _ := openCredRow(t, target.path, "pw", "K"); string(v) != "v" {
				t.Fatalf("the old passphrase must still open the row: %q", v)
			}
		})
	}
}

// What must still work: the first credential in a file that does not exist
// (an absent baseline matches an absent file), then a second set and a
// rekey based on the bytes the editor's own earlier writes returned.
func TestEditorCredentialWritesOverTheirOwnBaselineSucceed(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, _ := testPaths(t)
	for name, target := range editorTargets(t, p) {
		t.Run(name, func(t *testing.T) {
			var errBuf bytes.Buffer
			a := &credentialAdmin{s: ttyStreams(&errBuf), t: target}
			absent := configui.CredentialBase{Err: fs.ErrNotExist}
			first, err := a.Set(configui.CredentialWrite{Key: "A", Kind: credentials.KindEnv, Value: []byte("1"), Passphrase: "pw", Base: absent})
			if err != nil {
				t.Fatalf("first credential in an absent file: %v", err)
			}
			second, err := a.Set(configui.CredentialWrite{Key: "B", Kind: credentials.KindEnv, Value: []byte("2"), Base: configui.CredentialBase{Raw: first.File}})
			if err != nil {
				t.Fatalf("a set over the editor's own earlier write: %v", err)
			}
			if _, err := a.Rekey("pw", "new", configui.CredentialBase{Raw: second.File}); err != nil {
				t.Fatalf("a rekey over the editor's own earlier write: %v", err)
			}
			for k, want := range map[string]string{"A": "1", "B": "2"} {
				if v, _ := openCredRow(t, target.path, "new", k); string(v) != want {
					t.Fatalf("%s = %q", k, v)
				}
			}
		})
	}
}

// The CLI verbs have no stale view: they still base on a fresh read, so an
// earlier foreign change to the file is simply part of what they write over.
func TestCLICredentialSetStillBasesOnAFreshRead(t *testing.T) {
	_, proj := testPaths(t)
	path := projectConfigPath(t, proj)
	foreignEdit(t, path)
	passphraseSeam(t, "pw", "pw", "v")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "K", false, false, "", ""); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.ParseFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env["FROM_OTHER"] != "1" || !config.IsCredentialSource(cfg.EnvFromHost["K"]) {
		t.Fatalf("the CLI set must keep the earlier change and add its row: %+v", cfg)
	}
}
