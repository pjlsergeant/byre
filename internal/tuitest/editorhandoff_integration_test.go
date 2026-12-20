package tuitest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// editorScript writes an $EDITOR stand-in: it records the path it was handed
// and runs body with that path as $1.
func editorScript(t *testing.T, body string) (editor, log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "handed.log")
	editor = filepath.Join(dir, "editor.sh")
	script := "#!/bin/sh\nprintf '%s\\n' \"$1\" > '" + log + "'\n" + body + "\n"
	if err := os.WriteFile(editor, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return editor, log
}

// unwrapped is a capture with its line breaks removed, so a check for a
// path or a sentence does not depend on where the terminal wrapped it.
func unwrapped(capture string) string { return strings.ReplaceAll(capture, "\n", "") }

func handedPath(t *testing.T, log string) string {
	t.Helper()
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("$EDITOR never ran: %v", err)
	}
	return strings.TrimSpace(string(b))
}

// Whole-file ^e on the shipped binary: $EDITOR is handed a copy, never the
// real file, and byre publishes the copy's bytes on return.
func TestIntegrationTUIWholeFileEditorEditsACopy(t *testing.T) {
	Require(t)
	store, env := storeEnv(t)
	editor, log := editorScript(t, `printf 'base = "debian:13"\n' > "$1"`)
	env["EDITOR"] = editor
	s := Start(t, Opts{Env: env}, Binary(t), "config", "--global")

	s.WaitFor("GRANTS")
	e := s.Keys("C-e")
	s.WaitForAfter(e, "Reloaded from file")

	real := filepath.Join(store, "default.config")
	if handed := handedPath(t, log); handed == real || !strings.Contains(filepath.Base(handed), "byre-config-") {
		t.Fatalf("$EDITOR was handed %q, want a byre-config-* copy", handed)
	}
	b, err := os.ReadFile(real)
	if err != nil || !strings.Contains(string(b), `base = "debian:13"`) {
		t.Fatalf("default.config = %q, %v", b, err)
	}
	s.Keys("Escape")
	if st := s.WaitForExit(); st != 0 {
		t.Fatalf("exit = %d\n%s", st, s.CaptureNow())
	}
	if final := s.CaptureNow(); !strings.Contains(final, "byre: wrote") {
		t.Fatalf("no write confirmation on exit:\n%s", final)
	}
}

// Another writer changes the real file while $EDITOR has the copy: byre
// refuses to publish, leaves the other writer's bytes, and the exit line
// names the kept copy.
func TestIntegrationTUIWholeFileEditorRefusesAMovedFile(t *testing.T) {
	Require(t)
	store, env := storeEnv(t)
	real := filepath.Join(store, "default.config")
	editor, log := editorScript(t, `printf 'apt = ["jq"]\n' > '`+real+`'
printf 'base = "debian:13"\n' > "$1"`)
	env["EDITOR"] = editor
	s := Start(t, Opts{Env: env}, Binary(t), "config", "--global")

	s.WaitFor("GRANTS")
	e := s.Keys("C-e")
	s.WaitForAfter(e, "changed on disk")
	b, err := os.ReadFile(real)
	if err != nil || string(b) != "apt = [\"jq\"]\n" {
		t.Fatalf("the other writer's bytes were replaced: %q, %v", b, err)
	}
	s.Keys("Escape")
	if st := s.WaitForExit(); st != 0 {
		t.Fatalf("exit = %d\n%s", st, s.CaptureNow())
	}
	copyPath := handedPath(t, log)
	t.Cleanup(func() { os.Remove(copyPath) })
	// The terminal wraps the exit note wherever its width falls, splitting
	// words and the path alike, so the capture is read with line breaks out.
	if final := unwrapped(s.CaptureNow()); !strings.Contains(final, "did not apply or could not remove") || !strings.Contains(final, filepath.Base(copyPath)) {
		t.Fatalf("exit line must name the kept copy %s:\n%s", copyPath, final)
	}
	if kept, err := os.ReadFile(copyPath); err != nil || !strings.Contains(string(kept), "debian:13") {
		t.Fatalf("kept copy = %q, %v", kept, err)
	}
}

// openEnvAdd walks the --global editor to the Env screen's add editor, types
// key, and moves focus to the value field.
func openEnvAdd(t *testing.T, s *Session, key string) {
	t.Helper()
	s.WaitFor("GRANTS")
	// Env vars is three below the first GRANTS field (Mounts, Ports, Egress).
	e := s.Keys("Down", "Down", "Down", "Enter")
	s.WaitForAfter(e, "a add")
	e = s.Keys("a")
	s.WaitForAfter(e, "Add Env var")
	e = s.Type(key)
	s.WaitForAfter(e, key)
	s.Keys("Down")
}

// ^e on an [env] value on the shipped binary: $EDITOR's text comes back into
// the field, enter accepts it, ^s writes it.
func TestIntegrationTUIEnvValueEditorRoundTrip(t *testing.T) {
	Require(t)
	store, env := storeEnv(t)
	editor, log := editorScript(t, `printf 'from the editor\n' > "$1"`)
	env["EDITOR"] = editor
	s := Start(t, Opts{Env: env}, Binary(t), "config", "--global")

	openEnvAdd(t, s, "QA_EDITED")
	e := s.Keys("C-e")
	s.WaitForAfter(e, "from the editor")
	if handed := handedPath(t, log); !strings.HasPrefix(filepath.Base(handed), "byre-env-") {
		t.Fatalf("$EDITOR was handed %q, want a byre-env-* temp file", handed)
	}
	e = s.Keys("Enter")
	s.WaitForAfter(e, "a add")
	e = s.Keys("C-s")
	s.WaitForAfter(e, "Saved ✓")
	b, err := os.ReadFile(filepath.Join(store, "default.config"))
	if err != nil || !strings.Contains(string(b), `QA_EDITED = "from the editor"`) {
		t.Fatalf("default.config = %q, %v", b, err)
	}
}

// A value the single-line field cannot hold exactly (here a tab) is refused,
// the field keeps what it had, and the temp file is named at exit.
func TestIntegrationTUIEnvValueEditorRejectsATab(t *testing.T) {
	Require(t)
	_, env := storeEnv(t)
	editor, log := editorScript(t, `printf 'a\tb\n' > "$1"`)
	env["EDITOR"] = editor
	s := Start(t, Opts{Env: env}, Binary(t), "config", "--global")

	openEnvAdd(t, s, "QA_TAB")
	e := s.Keys("C-e")
	s.WaitForAfter(e, "cannot keep")
	kept := handedPath(t, log)
	t.Cleanup(func() { os.Remove(kept) })
	if b, err := os.ReadFile(kept); err != nil || string(b) != "a\tb\n" {
		t.Fatalf("temp file = %q, %v", b, err)
	}
	// Item editor -> list -> form -> quit, with nothing to save.
	e = s.Keys("Escape")
	s.WaitForAfter(e, "a add")
	e = s.Keys("Escape")
	s.WaitForAfter(e, "Saves to:")
	s.Keys("Escape")
	if st := s.WaitForExit(); st != 0 {
		t.Fatalf("exit = %d\n%s", st, s.CaptureNow())
	}
	if final := unwrapped(s.CaptureNow()); !strings.Contains(final, filepath.Base(kept)) {
		t.Fatalf("exit line must name the kept temp file %s:\n%s", kept, final)
	}
}

// An $EDITOR that saved the context prose and then exited non-zero: the
// draft is not loaded, the temp file is kept and named on screen, and the
// exit line names it again.
func TestIntegrationTUIContextProseEditorFailureKeepsTheFile(t *testing.T) {
	Require(t)
	_, env := storeEnv(t)
	editor, log := editorScript(t, `printf 'Never force-push.\n' > "$1"
exit 1`)
	env["EDITOR"] = editor
	s := Start(t, Opts{Env: env}, Binary(t), "config", "--global")

	s.WaitFor("GRANTS")
	// Instructions is the last BUILD row of the global editor: fifteen
	// below the first GRANTS field (Ports, Egress, Env vars; Template,
	// Agent, Base image, Engine, Seed prefs, Packages, Skills, Skill files,
	// Package sources, MCP servers, Claude Skills, Instructions).
	downs := make([]string, 15)
	for i := range downs {
		downs[i] = "Down"
	}
	s.Keys(downs...)
	e := s.Keys("Enter")
	s.WaitForAfter(e, "a add")
	e = s.Keys("a")
	s.WaitForAfter(e, "Add Standing instructions")
	e = s.Keys("C-e")
	s.WaitForAfter(e, "kept at")
	kept := handedPath(t, log)
	t.Cleanup(func() { os.Remove(kept) })
	if !strings.HasPrefix(filepath.Base(kept), "byre-context-") {
		t.Fatalf("$EDITOR was handed %q, want a byre-context-* temp file", kept)
	}
	if screen := unwrapped(s.CaptureNow()); !strings.Contains(screen, "exit status 1") || !strings.Contains(screen, filepath.Base(kept)) {
		t.Fatalf("the editor must show the $EDITOR failure and name %s:\n%s", kept, screen)
	}
	if b, err := os.ReadFile(kept); err != nil || string(b) != "Never force-push.\n" {
		t.Fatalf("temp file = %q, %v", b, err)
	}
	// Item editor -> list -> form -> quit, with nothing to save.
	e = s.Keys("Escape")
	s.WaitForAfter(e, "a add")
	e = s.Keys("Escape")
	s.WaitForAfter(e, "Saves to:")
	s.Keys("Escape")
	if st := s.WaitForExit(); st != 0 {
		t.Fatalf("exit = %d\n%s", st, s.CaptureNow())
	}
	if final := unwrapped(s.CaptureNow()); !strings.Contains(final, "did not apply or could not remove") || !strings.Contains(final, filepath.Base(kept)) {
		t.Fatalf("exit line must name the kept temp file %s:\n%s", kept, final)
	}
}
