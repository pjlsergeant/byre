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

// textHandoff drives one of the two text handoffs that share prosePath: the
// [[context]] prose box and the Dockerfile overlay.
type textHandoff struct {
	// open returns the model with $EDITOR started on a draft of "orig".
	open func(t *testing.T) model
	// draft is what the handoff would lose: the prose draft or the overlay.
	draft func(m model) string
	// msg is where the handoff reports.
	msg func(m model) string
}

var textHandoffs = map[string]textHandoff{
	"context prose": {
		open: func(t *testing.T) model {
			m := newModel("t", filepath.Join(t.TempDir(), "byre.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
			m.listField = fContext
			m = m.startItem(-1)
			m.itemProse = "orig"
			mm, cmd := m.updateItem(tea.KeyMsg{Type: tea.KeyCtrlE})
			m = mm.(model)
			if cmd == nil || m.prosePath == "" {
				t.Fatalf("ctrl+e on context prose must open $EDITOR: err=%q", m.itemErr)
			}
			return m
		},
		draft: func(m model) string { return m.itemProse },
		msg:   func(m model) string { return m.itemErr },
	},
	"dockerfile": {
		open: func(t *testing.T) model {
			m := newModel("t", filepath.Join(t.TempDir(), "x.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
			m = m.openText(fDockerfilePre)
			m.ta.SetValue("orig")
			mm, cmd := m.updateText(key("ctrl+e"))
			m = mm.(model)
			if cmd == nil || m.prosePath == "" {
				t.Fatalf("ctrl+e on a Dockerfile overlay must open $EDITOR: err=%q", m.textErr)
			}
			return m
		},
		draft: func(m model) string { return m.ta.Value() },
		msg:   func(m model) string { return m.textErr },
	},
}

func closeTextEdit(m model, editorErr error) model {
	mm, _ := m.Update(editorClosedMsg{err: editorErr})
	return mm.(model)
}

// An editor that saved and then failed: the text is not loaded, and the file
// is kept and named rather than deleted.
func TestTextEditorErrorKeepsTheFile(t *testing.T) {
	for name, h := range textHandoffs {
		t.Run(name, func(t *testing.T) {
			m := h.open(t)
			cp := m.prosePath
			t.Cleanup(func() { os.Remove(cp) })
			if err := os.WriteFile(cp, []byte("written\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			m = closeTextEdit(m, errors.New("exit status 1"))
			if got := h.draft(m); got != "orig" {
				t.Fatalf("draft = %q, want it unchanged", got)
			}
			if msg := h.msg(m); !strings.Contains(msg, "exit status 1") || !strings.Contains(msg, textEditKeptNote+cp) {
				t.Fatalf("message = %q", msg)
			}
			if got, _ := fileBytes(t, cp); got != "written\n" || !slices.Contains(m.kept, cp) {
				t.Fatalf("temp file must be kept intact and listed: %q %v", got, m.kept)
			}
		})
	}
}

// A temp file that cannot be read is kept and named.
func TestTextEditorReadFailureKeepsTheFile(t *testing.T) {
	for name, h := range textHandoffs {
		t.Run(name, func(t *testing.T) {
			m := h.open(t)
			cp := m.prosePath
			t.Cleanup(func() { os.RemoveAll(cp) })
			os.Remove(cp)
			if err := os.Mkdir(cp, 0o700); err != nil {
				t.Fatal(err)
			}
			m = closeTextEdit(m, nil)
			if got := h.draft(m); got != "orig" {
				t.Fatalf("draft = %q, want it unchanged", got)
			}
			if msg := h.msg(m); !strings.Contains(msg, "regular") || !strings.Contains(msg, textEditKeptNote+cp) {
				t.Fatalf("message = %q", msg)
			}
			if !exists(cp) || !slices.Contains(m.kept, cp) {
				t.Fatalf("temp file kept and listed: %v", m.kept)
			}
		})
	}
}

// A temp file deleted while $EDITOR had it is never named as kept.
func TestTextEditorDeletedFile(t *testing.T) {
	for name, h := range textHandoffs {
		t.Run(name, func(t *testing.T) {
			m := h.open(t)
			cp := m.prosePath
			if err := os.Remove(cp); err != nil {
				t.Fatal(err)
			}
			m = closeTextEdit(m, errors.New("exit status 4"))
			if got := h.draft(m); got != "orig" {
				t.Fatalf("draft = %q, want it unchanged", got)
			}
			msg := h.msg(m)
			if !strings.Contains(msg, "exit status 4") || !strings.Contains(msg, textEditGone) || strings.Contains(msg, textEditKeptNote) {
				t.Fatalf("message = %q", msg)
			}
			if slices.Contains(m.kept, cp) {
				t.Fatalf("a missing file must not be listed as kept: %v", m.kept)
			}
		})
	}
}

// A clean round trip loads the text and removes the file.
func TestTextEditorSuccessRemovesTheFile(t *testing.T) {
	want := map[string]string{"context prose": "new\n", "dockerfile": "new"}
	for name, h := range textHandoffs {
		t.Run(name, func(t *testing.T) {
			m := h.open(t)
			cp := m.prosePath
			if err := os.WriteFile(cp, []byte("new\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			m = closeTextEdit(m, nil)
			if got := h.draft(m); got != want[name] {
				t.Fatalf("draft = %q, want %q", got, want[name])
			}
			if msg := h.msg(m); msg != "" {
				t.Fatalf("message = %q", msg)
			}
			if exists(cp) || slices.Contains(m.kept, cp) {
				t.Fatalf("temp file must be removed and not listed: %v", m.kept)
			}
		})
	}
}

// A temp file $EDITOR replaced with a symlink to a missing target is still on
// disk: it is kept and named, never reported as deleted.
func TestTextEditorDanglingSymlinkIsKept(t *testing.T) {
	for name, h := range textHandoffs {
		t.Run(name, func(t *testing.T) {
			m := h.open(t)
			cp := m.prosePath
			t.Cleanup(func() { os.Remove(cp) })
			if err := os.Remove(cp); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), cp); err != nil {
				t.Fatal(err)
			}
			m = closeTextEdit(m, nil)
			if got := h.draft(m); got != "orig" {
				t.Fatalf("draft = %q, want it unchanged", got)
			}
			msg := h.msg(m)
			if !strings.Contains(msg, textEditKeptNote+cp) || strings.Contains(msg, textEditGone) {
				t.Fatalf("message = %q", msg)
			}
			if !exists(cp) || !slices.Contains(m.kept, cp) {
				t.Fatalf("the link must stay on disk and be listed: %v", m.kept)
			}
		})
	}
}

// Context prose larger than a config file's own limit still loads: the read
// bound is a memory ceiling, not a prose budget.
func TestTextEditorProseOverConfigLimitLoads(t *testing.T) {
	h := textHandoffs["context prose"]
	m := h.open(t)
	cp := m.prosePath
	t.Cleanup(func() { os.Remove(cp) })
	big := strings.Repeat("x", config.MaxConfigBytes+1)
	if err := os.WriteFile(cp, []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	m = closeTextEdit(m, nil)
	if got := h.draft(m); got != big {
		t.Fatalf("draft has %d bytes, want %d", len(got), len(big))
	}
	if msg := h.msg(m); msg != "" {
		t.Fatalf("message = %q", msg)
	}
	if exists(cp) || slices.Contains(m.kept, cp) {
		t.Fatalf("temp file must be removed and not listed: %v", m.kept)
	}
}
