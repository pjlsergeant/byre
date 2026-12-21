package configui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pjlsergeant/byre/internal/config"
)

// envItemModel opens the Env screen's add editor on an [env] literal with key
// FOO and value, focus on the value field.
func envItemModel(t *testing.T, value string) model {
	t.Helper()
	m := newModel("t", filepath.Join(t.TempDir(), "byre.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m.listField = fEnv
	m = m.startItem(-1)
	m.inputs[0].SetValue("FOO")
	m.inputs[1].SetValue(value)
	m.focusItem(2)
	if m.itemInputIndex() != 1 || m.itemMode != schemeValue {
		t.Fatalf("setup: focus %d scheme %d", m.itemInputIndex(), m.itemMode)
	}
	return m
}

func openEnvEdit(t *testing.T, m model) model {
	t.Helper()
	mm, cmd := m.updateItem(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd == nil || m.envEditPath == "" {
		t.Fatalf("ctrl+e on a literal value must open $EDITOR: err=%q", m.itemErr)
	}
	return m
}

func closeEnvEdit(t *testing.T, m model, saved *string, editorErr error) model {
	t.Helper()
	if saved != nil {
		if err := os.WriteFile(m.envEditPath, []byte(*saved), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mm, _ := m.Update(editorClosedMsg{err: editorErr})
	return mm.(model)
}

// A literal round-trips through $EDITOR into the field, unaccepted; an empty
// value and text that looks like a scheme come back as themselves, and the
// scheme-looking text stays a literal.
func TestEnvValueEditorRoundTrip(t *testing.T) {
	cases := []struct{ start, saved, want string }{
		{"old", "new value\n", "new value"},
		{"", "\n", ""},
		{"x", "env:HOME\n", "env:HOME"},
		{"x", "no newline", "no newline"},
	}
	for _, c := range cases {
		m := envItemModel(t, c.start)
		m = openEnvEdit(t, m)
		cp := m.envEditPath
		if got, _ := fileBytes(t, cp); got != c.start+"\n" {
			t.Fatalf("$EDITOR got %q, want the value plus one newline", got)
		}
		if !strings.HasPrefix(filepath.Base(cp), "byre-env-") {
			t.Fatalf("temp name %q", cp)
		}
		m = closeEnvEdit(t, m, ptr(c.saved), nil)
		if m.inputs[1].Value() != c.want || m.itemErr != "" {
			t.Fatalf("%q: field=%q err=%q", c.saved, m.inputs[1].Value(), m.itemErr)
		}
		if exists(cp) || len(m.kept) != 0 || m.envEditPath != "" {
			t.Fatalf("an accepted value's temp file is removed: exists=%v kept=%v", exists(cp), m.kept)
		}
		if m.mode != modeItem || len(m.env) != 0 {
			t.Fatalf("the value waits for enter/^s: mode=%v env=%v", m.mode, m.env)
		}
		if m.itemMode != schemeValue {
			t.Fatalf("scheme moved to %d", m.itemMode)
		}
	}
	m := envItemModel(t, "x")
	m = openEnvEdit(t, m)
	m = closeEnvEdit(t, m, ptr("env:HOME\n"), nil)
	m = m.commitItem()
	if len(m.env) != 1 || m.env[0].Value != "env:HOME" || len(m.hostEnv) != 0 {
		t.Fatalf("scheme-looking text must commit as a literal: env=%v hostEnv=%v", m.env, m.hostEnv)
	}
}

// What the single-line field cannot hold exactly is rejected: the field is
// put back, the temp file kept and named. So are an $EDITOR error and an
// unreadable or over-size file.
func TestEnvValueEditorRejections(t *testing.T) {
	rejected := map[string]string{
		"line break":   "a\nb\n",
		"two newlines": "a\n\n",
		"tab":          "a\tb\n",
		"control":      "a\x01b\n",
		"U+FFFD":       "a\uFFFDb\n",
		"invalid utf8": "a\xffb\n",
	}
	for name, saved := range rejected {
		t.Run(name, func(t *testing.T) {
			m := envItemModel(t, "orig")
			m = openEnvEdit(t, m)
			cp := m.envEditPath
			t.Cleanup(func() { os.Remove(cp) })
			m = closeEnvEdit(t, m, ptr(saved), nil)
			if m.inputs[1].Value() != "orig" {
				t.Fatalf("field = %q, want it restored", m.inputs[1].Value())
			}
			if !strings.Contains(m.itemErr, envEditCannotKeep) || !strings.Contains(m.itemErr, envEditKeptNote+cp) {
				t.Fatalf("itemErr = %q", m.itemErr)
			}
			if got, _ := fileBytes(t, cp); got != saved || !slices.Contains(m.kept, cp) {
				t.Fatalf("temp file must be kept intact and listed: %q %v", got, m.kept)
			}
		})
	}
	others := map[string]struct {
		spoil     func(t *testing.T, p string)
		editorErr error
		want      string
	}{
		"editor error": {spoil: func(t *testing.T, p string) {
			if err := os.WriteFile(p, []byte("new\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, editorErr: errors.New("exit status 2"), want: "exit status 2"},
		"unreadable": {spoil: func(t *testing.T, p string) {
			os.Remove(p)
			if err := os.Mkdir(p, 0o700); err != nil {
				t.Fatal(err)
			}
		}, want: "regular"},
		"oversize": {spoil: func(t *testing.T, p string) {
			if err := os.WriteFile(p, []byte(strings.Repeat("x", config.MaxConfigBytes+1)), 0o600); err != nil {
				t.Fatal(err)
			}
		}, want: "limit"},
	}
	for name, c := range others {
		t.Run(name, func(t *testing.T) {
			m := envItemModel(t, "orig")
			m = openEnvEdit(t, m)
			cp := m.envEditPath
			t.Cleanup(func() { os.RemoveAll(cp) })
			c.spoil(t, cp)
			m = closeEnvEdit(t, m, nil, c.editorErr)
			if m.inputs[1].Value() != "orig" {
				t.Fatalf("field = %q", m.inputs[1].Value())
			}
			if !strings.Contains(m.itemErr, c.want) || !strings.Contains(m.itemErr, envEditKeptNote+cp) {
				t.Fatalf("itemErr = %q", m.itemErr)
			}
			if !exists(cp) || !slices.Contains(m.kept, cp) {
				t.Fatalf("temp file kept and listed: %v", m.kept)
			}
		})
	}
}

// ctrl+e opens $EDITOR only on the literal value: a credential row keeps the
// built-in box, host rows and the key field do nothing.
func TestEnvValueEditorOnlyOnTheLiteralValue(t *testing.T) {
	m := credModel(t, newFakeCredAdmin(), nil)
	m = m.startItem(-1)
	m.itemMode = schemeCredential
	m = m.syncHostEnvLabel()
	m.focusItem(2)
	mm, _ := m.updateItem(tea.KeyMsg{Type: tea.KeyCtrlE})
	if got := mm.(model); got.mode != modeCredText || got.envEditPath != "" {
		t.Fatalf("a credential row must open the built-in box: mode=%v path=%q", got.mode, got.envEditPath)
	}
	for _, scheme := range []int{schemeGit, schemeEnv, schemeTZ, schemeCWD, schemeDisabled} {
		h := envItemModel(t, "x")
		h.itemMode = scheme
		h = h.syncHostEnvLabel()
		h.focusItem(2)
		mm, _ := h.updateItem(tea.KeyMsg{Type: tea.KeyCtrlE})
		if got := mm.(model); got.envEditPath != "" || len(got.kept) != 0 {
			t.Fatalf("scheme %d must not open $EDITOR", scheme)
		}
	}
	k := envItemModel(t, "x")
	k.focusItem(1) // the key field
	mm, _ = k.updateItem(tea.KeyMsg{Type: tea.KeyCtrlE})
	if mm.(model).envEditPath != "" {
		t.Fatal("ctrl+e on the key field must not open $EDITOR")
	}
}

// After the return the value is unaccepted, as for typing: enter accepts,
// ^s accepts and saves, esc discards.
func TestEnvValueEditorThenEnterSaveEsc(t *testing.T) {
	back := func(t *testing.T) model {
		m := envItemModel(t, "old")
		m = openEnvEdit(t, m)
		return closeEnvEdit(t, m, ptr("new\n"), nil)
	}
	m := back(t)
	mm, _ := m.updateItem(key("enter"))
	if got := mm.(model); len(got.env) != 1 || got.env[0].Value != "new" {
		t.Fatalf("enter: env=%v", got.env)
	}
	m = back(t)
	mm, _ = m.updateItem(tea.KeyMsg{Type: tea.KeyCtrlS})
	if raw, _ := fileBytes(t, m.filePath); !strings.Contains(raw, `FOO = "new"`) {
		t.Fatalf("^s must save the value: %q (%q)", raw, mm.(model).errMsg)
	}
	m = back(t)
	mm, _ = m.updateItem(key("esc"))
	if got := mm.(model); len(got.env) != 0 || got.mode != modeList {
		t.Fatalf("esc: env=%v mode=%v", got.env, got.mode)
	}
}

// The four $EDITOR handoffs each route their close message to their own
// handler: the whole file, an env value, [[context]] prose, a Dockerfile
// block.
func TestEditorCloseRoutesToItsOwnHandoff(t *testing.T) {
	// env value
	m := envItemModel(t, "old")
	m = openEnvEdit(t, m)
	m = closeEnvEdit(t, m, ptr("new\n"), nil)
	if m.inputs[1].Value() != "new" || m.mode != modeItem {
		t.Fatalf("env close: %q mode=%v", m.inputs[1].Value(), m.mode)
	}
	// whole file
	f, path := fileEditModel(t, fileOrig, false)
	f = openFileEdit(t, f)
	f = closeFileEdit(t, f, ptr(fileEdited), nil)
	if got, _ := fileBytes(t, path); got != fileEdited {
		t.Fatalf("whole-file close: %q", got)
	}
	// [[context]] prose
	c := newModel("t", filepath.Join(t.TempDir(), "byre.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	c.listField = fContext
	c = c.startItem(-1)
	mm, _ := c.updateItem(tea.KeyMsg{Type: tea.KeyCtrlE})
	c = mm.(model)
	if c.prosePath == "" || c.envEditPath != "" || c.fileEditOpen {
		t.Fatal("context ^e must use the prose handoff alone")
	}
	if err := os.WriteFile(c.prosePath, []byte("Be kind.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mm, _ = c.Update(editorClosedMsg{})
	if got := mm.(model); got.itemProse != "Be kind.\n" {
		t.Fatalf("context close: %q", got.itemProse)
	}
	// Dockerfile block
	d := newModel("t", filepath.Join(t.TempDir(), "byre.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	d = d.openText(fDockerfilePre)
	mm, _ = d.updateText(tea.KeyMsg{Type: tea.KeyCtrlE})
	d = mm.(model)
	if d.prosePath == "" || d.envEditPath != "" || d.fileEditOpen {
		t.Fatal("Dockerfile ^e must use the prose handoff alone")
	}
	if err := os.WriteFile(d.prosePath, []byte("RUN x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mm, _ = d.Update(editorClosedMsg{})
	if got := mm.(model); got.mode != modeText || got.textBuffer() != "RUN x" {
		t.Fatalf("Dockerfile close: mode=%v %q", got.mode, got.textBuffer())
	}
}

// A temp file that vanished while $EDITOR had it is never named as kept,
// even when $EDITOR also exited with an error; the error still shows.
func TestEnvValueEditorDeletedFileAndEditorError(t *testing.T) {
	m := envItemModel(t, "orig")
	m = openEnvEdit(t, m)
	cp := m.envEditPath
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	m = closeEnvEdit(t, m, nil, errors.New("exit status 4"))
	if slices.Contains(m.kept, cp) || strings.Contains(m.itemErr, envEditKeptNote) {
		t.Fatalf("a missing file must not be named as kept: kept=%v err=%q", m.kept, m.itemErr)
	}
	if !strings.Contains(m.itemErr, "exit status 4") || !strings.Contains(m.itemErr, envEditGone) {
		t.Fatalf("itemErr = %q", m.itemErr)
	}
	if m.inputs[1].Value() != "orig" {
		t.Fatalf("field = %q", m.inputs[1].Value())
	}
}

// An $EDITOR error and an unreadable or over-size file are both reported, and
// the file is kept and named.
func TestEnvValueEditorErrorAndReadFailureBothShow(t *testing.T) {
	m := envItemModel(t, "orig")
	m = openEnvEdit(t, m)
	cp := m.envEditPath
	t.Cleanup(func() { os.Remove(cp) })
	if err := os.WriteFile(cp, []byte(strings.Repeat("x", config.MaxConfigBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	m = closeEnvEdit(t, m, nil, errors.New("exit status 5"))
	if !strings.Contains(m.itemErr, "exit status 5") || !strings.Contains(m.itemErr, "limit") || !strings.Contains(m.itemErr, envEditKeptNote+cp) {
		t.Fatalf("itemErr = %q", m.itemErr)
	}
	if !slices.Contains(m.kept, cp) || m.inputs[1].Value() != "orig" {
		t.Fatalf("kept=%v field=%q", m.kept, m.inputs[1].Value())
	}
}

// A temp file $EDITOR replaced with a symlink to a missing target is still on
// disk: it is kept and named, never reported as deleted.
func TestEnvValueEditorDanglingSymlinkIsKept(t *testing.T) {
	m := envItemModel(t, "orig")
	m = openEnvEdit(t, m)
	cp := m.envEditPath
	t.Cleanup(func() { os.Remove(cp) })
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), cp); err != nil {
		t.Fatal(err)
	}
	m = closeEnvEdit(t, m, nil, nil)
	if !strings.Contains(m.itemErr, envEditKeptNote+cp) || strings.Contains(m.itemErr, envEditGone) {
		t.Fatalf("itemErr = %q", m.itemErr)
	}
	if !exists(cp) || !slices.Contains(m.kept, cp) {
		t.Fatalf("the link must stay on disk and be listed: %v", m.kept)
	}
	if m.inputs[1].Value() != "orig" {
		t.Fatalf("field = %q", m.inputs[1].Value())
	}
}
