package configui

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pjlsergeant/byre/internal/config"
)

// editorLeg simulates the $EDITOR half of the overlay's ^e: the temp file ^e
// wrote is replaced with what the user saved, then the editor closes.
func editorLeg(t *testing.T, m model, saved string) model {
	t.Helper()
	if m.prosePath == "" {
		t.Fatal("^e must hand a temp file to $EDITOR")
	}
	if err := os.WriteFile(m.prosePath, []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	mm, _ := m.Update(editorClosedMsg{})
	return mm.(model)
}

// ^e on a Dockerfile fragment round-trips the buffer through $EDITOR back
// into the overlay -- unaccepted until ^s, then stored as written -- past
// the 99 lines typing stops at.
func TestDockerfileOverlayEditorRoundTrip(t *testing.T) {
	m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{DockerfilePre: []string{"RUN old"}}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m = m.openText(fDockerfilePre)
	mm, cmd := m.updateText(key("ctrl+e"))
	m = mm.(model)
	if cmd == nil {
		t.Fatal("^e must open $EDITOR")
	}
	got, err := os.ReadFile(m.prosePath)
	if err != nil || string(got) != "RUN old\n" {
		t.Fatalf("$EDITOR must get the buffer: %q, %v", got, err)
	}
	path := m.prosePath

	lines := []string{"RUN foo \\", "    && bar", "", "RUN baz"}
	for i := 0; i < 150; i++ {
		lines = append(lines, "RUN step")
	}
	m = editorLeg(t, m, strings.Join(lines, "\n")+"\n")
	if m.mode != modeText || m.prosePath != "" {
		t.Fatalf("closing $EDITOR must return to the overlay: mode=%v prosePath=%q", m.mode, m.prosePath)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file must be removed: %v", err)
	}
	if m.assemble().DockerfilePre[0] != "RUN old" {
		t.Fatal("the editor's text must wait for ^s, not apply on return")
	}
	if m.ta.Value() != strings.Join(lines, "\n") {
		t.Fatal("the overlay must hold the editor's text as written, final newline aside")
	}
	mm, _ = m.updateText(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = mm.(model)
	if got := m.assemble().DockerfilePre; !reflect.DeepEqual(got, lines) {
		t.Fatalf("accepted text stored %d lines, want %d as written", len(got), len(lines))
	}
}

// A failed editor run stays on the overlay with the buffer as it was and the
// failure on screen.
func TestDockerfileOverlayEditorFailureKeepsTheBuffer(t *testing.T) {
	m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m = m.openText(fDockerfilePost)
	m.ta.SetValue("RUN typed")
	mm, _ := m.updateText(key("ctrl+e"))
	m = mm.(model)
	cp := m.prosePath
	t.Cleanup(func() { os.Remove(cp) })
	mm, _ = m.Update(editorClosedMsg{err: errors.New("exit status 1")})
	m = mm.(model)
	if m.mode != modeText || m.ta.Value() != "RUN typed" {
		t.Fatalf("mode=%v buffer=%q", m.mode, m.ta.Value())
	}
	if !strings.Contains(m.viewText(), "exit status 1") {
		t.Fatalf("the failure must show on the overlay:\n%s", m.viewText())
	}
}

// The Dockerfile overlays name ^e; run_args, one flag per line, has none.
func TestTextOverlayEditorCallout(t *testing.T) {
	m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	for _, f := range []fieldID{fDockerfilePre, fDockerfilePost} {
		if v := m.openText(f).viewText(); !strings.Contains(v, "^e") || !strings.Contains(v, "$EDITOR") {
			t.Fatalf("%s overlay must call out ^e:\n%s", fieldLabel(f), v)
		}
	}
	mr := m.openText(fRunArgs)
	if strings.Contains(mr.viewText(), "^e") {
		t.Fatalf("run_args offers no ^e:\n%s", mr.viewText())
	}
	mr.ta.SetValue("--privileged")
	mr.ta.CursorStart()
	mm, _ := mr.updateText(key("ctrl+e"))
	if mm.(model).prosePath != "" {
		t.Fatal("^e on run_args must not open $EDITOR")
	}
	mm, _ = mm.(model).updateText(key("x"))
	if got := mm.(model).ta.Value(); got != "--privilegedx" {
		t.Fatalf("^e on run_args must stay the textarea's end-of-line: %q", got)
	}
}

// An edited Dockerfile block is stored as written: a heredoc body's
// indentation and blank lines are the file the image gets. Only blank lines
// around the block go. run_args, one flag per line, is still trimmed.
func TestEditedDockerfileBlockKeepsItsShape(t *testing.T) {
	m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	body := []string{
		"RUN cat > /etc/app.yaml <<'EOF'",
		"server:",
		"  port: 8080",
		"",
		"  host: 0.0.0.0",
		"EOF",
	}
	m = m.openText(fDockerfilePost)
	m.ta.SetValue("\n\n" + strings.Join(body, "\n") + "\n  \n")
	mm, _ := m.updateText(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = mm.(model)
	if got := m.assemble().DockerfilePost; !reflect.DeepEqual(got, body) {
		t.Fatalf("dockerfile_post = %q, want %q", got, body)
	}
	if m.errMsg != "" || !m.uiWrote {
		t.Fatalf("save failed: %q", m.errMsg)
	}
	disk, err := config.ParseFile(m.filePath, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(disk.DockerfilePost, body) {
		t.Fatalf("on disk dockerfile_post = %q, want %q", disk.DockerfilePost, body)
	}

	m = m.openText(fRunArgs)
	m.ta.SetValue("  --cap-add=NET_ADMIN\n\n--privileged  ")
	mm, _ = m.updateText(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = mm.(model)
	if got, want := m.assemble().RunArgs, []string{"--cap-add=NET_ADMIN", "--privileged"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("run_args = %q, want %q", got, want)
	}
}

// Every screen where ^e opens the user's editor names it the same way in its
// help line: the whole-file form, [[context]] inline prose, an [env] value,
// and the Dockerfile overlays.
func TestEditorKeyIsNamedAlikeEverywhere(t *testing.T) {
	m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m.width, m.height = 120, 40
	const want = "$EDITOR"
	mc := m
	mc.listField = fContext
	mc = mc.startItem(-1)
	me := m
	me.listField = fEnv
	me = me.startItem(-1)
	keyFocused := me.viewItem()
	me.focusItem(2) // the Value field: the only place ^e acts on this screen
	screens := map[string]string{
		"form":              m.View(),
		"context prose":     mc.viewItem(),
		"env value":         me.viewItem(),
		"dockerfile before": m.openText(fDockerfilePre).viewText(),
		"dockerfile after":  m.openText(fDockerfilePost).viewText(),
	}
	for name, v := range screens {
		last := ""
		for _, l := range strings.Split(strings.TrimRight(v, "\n"), "\n") {
			if strings.Contains(l, "^e") {
				last = l
			}
		}
		if !strings.Contains(last, "^e") || !strings.Contains(last, want) {
			t.Errorf("%s: no \"^e %s\" in its help:\n%s", name, want, v)
		}
	}
	// With the Key field focused ^e does nothing, so the help line must not
	// offer it.
	if strings.Contains(keyFocused, want) {
		t.Errorf("env key field: help offers ^e where it does nothing:\n%s", keyFocused)
	}
}

// The textarea rewrites tabs as spaces; a Makefile heredoc's recipe tabs
// must survive both an untouched ^s and a round-trip through $EDITOR, and
// the screen says why typing would lose them.
func TestDockerfileTabsSurviveTheTextarea(t *testing.T) {
	body := []string{"RUN cat > Makefile <<'EOF'", "all:", "\tgo build ./...", "EOF"}
	m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{DockerfilePost: body}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m = m.openText(fDockerfilePost)
	if !strings.Contains(m.viewText(), "^e edits them intact") {
		t.Fatalf("the screen must say the tabs survive only untouched or via ^e:\n%s", m.viewText())
	}
	mm, _ := m.updateText(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = mm.(model)
	if got := m.assemble().DockerfilePost; !reflect.DeepEqual(got, body) {
		t.Fatalf("untouched ^s rewrote the tabs: %q", got)
	}

	m = m.openText(fDockerfilePost)
	mm, _ = m.updateText(key("ctrl+e"))
	m = mm.(model)
	sent, err := os.ReadFile(m.prosePath)
	if err != nil || !strings.Contains(string(sent), "\tgo build") {
		t.Fatalf("$EDITOR must get the tabs: %q, %v", sent, err)
	}
	edited := append(append([]string{}, body[:3]...), "\tgo test ./...", "EOF")
	m = editorLeg(t, m, strings.Join(edited, "\n")+"\n")
	mm, _ = m.updateText(tea.KeyMsg{Type: tea.KeyCtrlS})
	m = mm.(model)
	if got := m.assemble().DockerfilePost; !reflect.DeepEqual(got, edited) {
		t.Fatalf("the editor's tabs were rewritten: %q", got)
	}
}

// Typing hands on the widget's copy for good: a buffer typed back to what was
// shown does not bring the hidden tabs back, and the screen says they went.
func TestTypingReplacesTabsForGood(t *testing.T) {
	body := []string{"all:", "\tgo build"}
	m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{DockerfilePost: body}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m = m.openText(fDockerfilePost)
	shown := m.ta.Value()
	mm, _ := m.updateText(key("x"))
	mm, _ = mm.(model).updateText(tea.KeyMsg{Type: tea.KeyBackspace})
	m = mm.(model)
	if m.ta.Value() != shown {
		t.Fatalf("setup: buffer %q, want it typed back to %q", m.ta.Value(), shown)
	}
	if !strings.Contains(m.viewText(), "Esc discards") {
		t.Fatalf("the screen must say typing replaced the tabs:\n%s", m.viewText())
	}
	mm, _ = m.updateText(tea.KeyMsg{Type: tea.KeyCtrlS})
	if got := mm.(model).assemble().DockerfilePost; reflect.DeepEqual(got, body) {
		t.Fatal("a typed buffer must save what the screen shows, not the hidden original")
	}
}

// A block longer than the textarea holds is never saved as the widget's
// prefix: typing is refused (naming ^e), and an untouched ^s keeps it all.
func TestOverlongBlockIsNotTruncatedByTyping(t *testing.T) {
	body := make([]string, 10050)
	for i := range body {
		body[i] = "RUN step"
	}
	m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{DockerfilePre: body}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m = m.openText(fDockerfilePre)
	if !m.textClipped() {
		t.Skip("the textarea now holds this many lines; the guard is moot")
	}
	if v := m.viewText(); !strings.Contains(v, "longer than this screen") || strings.Contains(v, "tabs or control") {
		t.Fatalf("the screen must say the block is clipped, before any key:\n%s", v)
	}
	mm, _ := m.updateText(key("x"))
	m = mm.(model)
	if !strings.Contains(m.textErr, "^e") {
		t.Fatalf("typing into a clipped block must be refused naming ^e: %q", m.textErr)
	}
	mm, _ = m.updateText(tea.KeyMsg{Type: tea.KeyCtrlS})
	if got := mm.(model).assemble().DockerfilePre; len(got) != len(body) {
		t.Fatalf("saved %d lines, want all %d", len(got), len(body))
	}
}
