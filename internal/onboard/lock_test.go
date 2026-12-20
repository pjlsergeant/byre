package onboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unlocked is the guard for tests that exercise what a save writes, not how
// it is serialized.
func unlocked(fn func() error) error { return fn() }

// concurrentWriterGuard stands in for the default lock: it lands another
// writer's edit to default.config at the moment the lock is won, then runs
// the guarded save. A save whose read happened BEFORE the guard would write
// its stale view back and drop that edit; one that reads under the guard
// keeps it. It also records that home existed when the guard ran, since the
// lock file is created in home.
func concurrentWriterGuard(t *testing.T, home string, called *bool) func(func() error) error {
	return func(fn func() error) error {
		*called = true
		if fi, err := os.Stat(home); err != nil || !fi.IsDir() {
			t.Errorf("the guard ran before home existed (stat err = %v)", err)
		}
		if err := os.WriteFile(filepath.Join(home, "default.config"), []byte("worktree_base = \"~/wt\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return fn()
	}
}

func TestSaveDefaultReadsAndWritesUnderTheGuard(t *testing.T) {
	home := filepath.Join(t.TempDir(), "fresh-home")
	var called bool
	if err := SaveDefault(home, "go", "claude", concurrentWriterGuard(t, home, &called)); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("SaveDefault wrote default.config without taking the guard")
	}
	got := readDefault(t, home)
	if !strings.Contains(got, "worktree_base") || !strings.Contains(got, `template = "go"`) {
		t.Fatalf("the save must read the file under the guard, keeping the other writer's edit:\n%s", got)
	}
}

func TestSaveSharedAuthDefaultPickReadsAndWritesUnderTheGuard(t *testing.T) {
	home := filepath.Join(t.TempDir(), "fresh-home")
	var called bool
	if err := SaveSharedAuthDefaultPick(home, "claude", "claude-shared-auth", true, concurrentWriterGuard(t, home, &called)); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("SaveSharedAuthDefaultPick wrote default.config without taking the guard")
	}
	got := readDefault(t, home)
	if !strings.Contains(got, "worktree_base") || parsedDefault(t, home).StoredSharedAuth().CompanionPick("claude") != "claude-shared-auth" {
		t.Fatalf("the save must read the file under the guard, keeping the other writer's edit:\n%s", got)
	}
}
