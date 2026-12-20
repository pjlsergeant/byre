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
	// The pane wraps long lines; the file name alone is the assertion.
	if final := s.CaptureNow(); !strings.Contains(final, "did not apply") || !strings.Contains(final, filepath.Base(copyPath)) {
		t.Fatalf("exit line must name the kept copy %s:\n%s", copyPath, final)
	}
	if kept, err := os.ReadFile(copyPath); err != nil || !strings.Contains(string(kept), "debian:13") {
		t.Fatalf("kept copy = %q, %v", kept, err)
	}
}
