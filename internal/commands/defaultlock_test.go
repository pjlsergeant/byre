package commands

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/configui"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/hostexec"
	"github.com/pjlsergeant/byre/internal/lock"
)

// assertWaitsOnDefaultLock holds the global config's lock as another byre
// command would, runs a writer, and proves the writer waited for it: it
// announced the wait, had not landed while the lock was held, and landed
// once the lock freed.
func assertWaitsOnDefaultLock(t *testing.T, home string, run func(Streams) error, landed func() bool) {
	t.Helper()
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	holder, err := lock.Acquire(config.DefaultLockPath(home))
	if err != nil {
		t.Fatal(err)
	}
	var out safeBuffer
	var wg sync.WaitGroup
	var done atomic.Bool
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := run(Streams{Out: io.Discard, Err: &out, In: strings.NewReader(""), TTY: true}); err != nil {
			t.Errorf("contended write: %v", err)
		}
		done.Store(true)
	}()
	for i := 0; i < 200 && !strings.Contains(out.String(), defaultWaitNote); i++ {
		sleepMs(10)
	}
	if !strings.Contains(out.String(), defaultWaitNote) {
		holder.Release()
		wg.Wait()
		t.Fatalf("the writer never waited on the default lock; output:\n%s", out.String())
	}
	if done.Load() || landed() {
		t.Fatal("the write landed while another command held the default lock")
	}
	if err := holder.Release(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if !landed() {
		t.Fatal("the write must land once the default lock frees")
	}
}

func defaultConfigHas(home, fragment string) func() bool {
	return func() bool {
		b, err := os.ReadFile(filepath.Join(home, "default.config"))
		return err == nil && strings.Contains(string(b), fragment)
	}
}

// The guard handed to the --global editor is the default lock. configui runs
// both of its writes inside that one guard -- the ctrl+s save and the ctrl+e
// copy's publish (TestFileEditPublishes pins the apply entering it once) --
// so this pins the lock for both.
func TestGlobalEditorSaveTakesTheDefaultLock(t *testing.T) {
	home := t.TempDir()
	t.Setenv("BYRE_HOME", home)
	var wrote atomic.Bool
	old := runConfigEditor
	t.Cleanup(func() { runConfigEditor = old })
	runConfigEditor = func(_, _ string, _ config.Config, _, _, _ []string, _ map[string]string, _ configui.Inherited, _ configui.VolumeAdmin, _ configui.CredentialAdmin, _ configui.Target, prepare func() error, guard func(func() error) error, _ hostexec.Roots, _ string) (configui.Result, error) {
		if guard == nil {
			t.Error("the --global editor was handed no save guard")
			return configui.Result{}, nil
		}
		if err := prepare(); err != nil {
			return configui.Result{}, err
		}
		return configui.Result{Saved: true}, guard(func() error { wrote.Store(true); return nil })
	}
	assertWaitsOnDefaultLock(t, home, func(s Streams) error {
		return Config(s, t.TempDir(), true, "")
	}, wrote.Load)
}

func TestOnboardingSavesTakeTheDefaultLock(t *testing.T) {
	p, proj := onboardPaths(t)
	// Template: none, Agent: claude, shared auth: y, save-as-default: y.
	assertWaitsOnDefaultLock(t, p.Home, func(s Streams) error {
		s.In = strings.NewReader("\nclaude\ny\ny\n")
		_, err := onboardIfNeeded(s, proj, p, "", "", nil)
		return err
	}, defaultConfigHas(p.Home, "claude"))
}

func TestGlobalDeclVerbsTakeTheDefaultLock(t *testing.T) {
	home := t.TempDir()
	t.Setenv("BYRE_HOME", home)
	assertWaitsOnDefaultLock(t, home, func(s Streams) error {
		return MCPAdd(s, t.TempDir(), true, "srv", []string{"https://example.com/mcp"}, nil, nil, nil, "")
	}, defaultConfigHas(home, "srv"))
	gone := func() bool { return !defaultConfigHas(home, "srv")() }
	assertWaitsOnDefaultLock(t, home, func(s Streams) error {
		return MCPRemove(s, t.TempDir(), true, "srv")
	}, gone)
}

// The --global editor gets the global credential write path: the same target,
// disclosure and lock as `byre credentials set --global`. Its credential write
// runs outside the save guard (both take the default lock, which is not
// re-entrant), so a set followed by a save both land.
func TestGlobalEditorGetsTheGlobalCredentialWritePath(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	home := t.TempDir()
	t.Setenv("BYRE_HOME", home)
	old := runConfigEditor
	t.Cleanup(func() { runConfigEditor = old })
	runConfigEditor = func(_, path string, _ config.Config, _, _, _ []string, _ map[string]string, _ configui.Inherited, _ configui.VolumeAdmin, creds configui.CredentialAdmin, _ configui.Target, prepare func() error, guard func(func() error) error, _ hostexec.Roots, _ string) (configui.Result, error) {
		if creds == nil {
			t.Fatal("the --global editor was handed no credential write path")
		}
		if creds.File() != "default" || !strings.Contains(creds.Disclosure(), GlobalWriteEveryProject) {
			t.Fatalf("credential admin aims at %q with disclosure %q", creds.File(), creds.Disclosure())
		}
		if err := prepare(); err != nil {
			return configui.Result{}, err
		}
		res, err := creds.Set(configui.CredentialWrite{Key: "K", Kind: credentials.KindEnv, Value: []byte("v"), Passphrase: "pw", Base: configui.CredentialBase{Err: fs.ErrNotExist}})
		if err != nil {
			t.Fatalf("editor credential set: %v", err)
		}
		return configui.Result{Saved: true}, guard(func() error {
			return configui.Save(path, true, config.Config{EnvFromHost: map[string]string{"K": res.Row}, Apt: []string{"jq"}}, res.File, nil, false)
		})
	}
	s, _, _ := testStreams("", true)
	if err := Config(s, t.TempDir(), true, ""); err != nil {
		t.Fatal(err)
	}
	if v, _ := openCredRow(t, filepath.Join(home, "default.config"), "pw", "K"); string(v) != "v" {
		t.Fatalf("global row: %q", v)
	}
}
