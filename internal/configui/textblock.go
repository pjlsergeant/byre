// textblock.go owns the raw text-block overlay (modeText): the multi-line
// editor for run_args, dockerfile_pre, and dockerfile_post.
package configui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pjlsergeant/byre/internal/hostopen"
)

// openText opens the multi-line editor for a raw text field (run_args /
// dockerfile_pre|post, one item per line).
func (m model) openText(f fieldID) model {
	m.textField = f
	m.loadText(m.textValue(f))
	m.ta.Focus() // else the textarea ignores typing
	m.mode = modeText
	m.status = ""
	// Same rule as the other screen entries: a stale form error must not ride
	// in (the overlay doesn't render errMsg, so it would lurk invisibly and
	// reappear on cancel).
	m.errMsg = ""
	m.textErr = ""
	return m
}

// textHasEditor says which overlays offer ^e: the Dockerfile fragments,
// which are code and want a real editor. run_args is one flag per line.
func textHasEditor(f fieldID) bool {
	return f == fDockerfilePre || f == fDockerfilePost
}

// loadText puts v in the textarea, remembering it exactly (see textRaw).
func (m *model) loadText(v string) {
	m.ta.SetValue(v)
	m.ta.CursorEnd()
	m.textRaw, m.textShown = v, m.ta.Value()
	m.textEdited = false
}

// textClipped reports whether the textarea dropped lines when the text was
// loaded (it holds at most 10,000).
func (m model) textClipped() bool {
	return strings.Count(m.textShown, "\n") < strings.Count(m.textRaw, "\n")
}

// clippedNote says why a clipped block cannot be typed into, and where it can
// be edited whole.
func (m model) clippedNote() string {
	if textHasEditor(m.textField) {
		return "This text is longer than this screen can hold, so typing here is off. ^e edits it in $EDITOR; esc goes back."
	}
	return "This text is longer than this screen can hold, so typing here is off; edit it in the config file (^e on the form). esc goes back."
}

// typed reports whether the buffer is no longer the loaded text: changed by a
// keystroke since loading (sticky, so typing it back does not revive the
// hidden original), or differing from it however it got there.
func (m model) typed() bool {
	return m.textEdited || m.ta.Value() != m.textShown
}

// textBuffer is the overlay's text: the exact original until typed, else what
// the textarea holds.
func (m model) textBuffer() string {
	if m.typed() {
		return m.ta.Value()
	}
	return m.textRaw
}

func (m model) textValue(f fieldID) string {
	switch f {
	case fRunArgs:
		return m.runArgs
	case fDockerfilePre:
		return m.dfPre
	case fDockerfilePost:
		return m.dfPost
	}
	return ""
}

func (m *model) setText(f fieldID, v string) {
	switch f {
	case fRunArgs:
		m.runArgs = v
	case fDockerfilePre:
		m.dfPre = v
	case fDockerfilePost:
		m.dfPost = v
	}
}

// updateText routes keys to the text-block overlay: ctrl+s accepts the buffer
// into the working field and saves the file (^s means SAVE on every screen;
// enter is a newline here, so there's no separate accept-only key — staging a
// text edit without writing goes esc + re-open), esc/ctrl+c/ctrl+q cancel and
// discard. As with the item editor, ctrl+c here only backs out of this edit —
// it never quits the whole editor.
func (m model) updateText(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+s":
		m.setText(m.textField, m.textBuffer())
		m.mode = modeForm
		m.ta.Blur()
		return m.save(), nil
	case "esc", "ctrl+c", "ctrl+q":
		m.mode = modeForm
		m.ta.Blur()
		return m, nil
	case "ctrl+e":
		// The buffer goes to $EDITOR as a temp file and comes back into the
		// overlay, still unaccepted: ^s saves it and esc discards it, as for
		// typing. The .Dockerfile suffix is what editors key syntax on.
		if !textHasEditor(m.textField) {
			break // the textarea's own ^e: end of line
		}
		f, err := hostopen.PlainCreateTemp("", "byre-*.Dockerfile", hostopen.ProcessTemp)
		if err != nil {
			m.textErr = err.Error()
			return m, nil
		}
		if _, err := f.WriteString(m.textBuffer() + "\n"); err != nil {
			f.Close()
			m.removeCopy(f.Name())
			m.textErr = err.Error()
			return m, nil
		}
		if err := f.Close(); err != nil {
			m.removeCopy(f.Name())
			m.textErr = err.Error()
			return m, nil
		}
		m.textErr = ""
		m.prosePath = f.Name()
		return m, openEditor(m.prosePath, m.editorRoots)
	}
	if m.textClipped() {
		// The widget holds only the first lines; typing would save that
		// prefix and drop the rest.
		m.textErr = m.clippedNote()
		return m, nil
	}
	before := m.ta.Value()
	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(msg)
	if m.ta.Value() != before {
		m.textEdited = true
	}
	return m, cmd
}

// Fragments the prose and Dockerfile returns print. Each names a rule a test
// asserts.
const (
	// textEditKeptNote precedes the temp file's path wherever it is kept.
	textEditKeptNote = "the edited text is kept at "
	// textEditGone reports a temp file that disappeared while $EDITOR had it.
	textEditGone = "the temp file given to $EDITOR was deleted; nothing was loaded"
)

// textEditReadCeiling bounds the read of a text handoff's temp file so a
// runaway file cannot exhaust memory. It is the same figure as the context
// file read's ceiling, not a prose budget: prose size is disclosed, never
// capped below it.
const textEditReadCeiling = 16 << 20

// readEditedText reads a text handoff's temp file back. ok means the caller
// loads b and then removes the file. Otherwise note is the message to show
// and the file, if it is still there, is kept and named: a failed $EDITOR's
// output is not trusted to be what the user meant, so it is not loaded, and
// it is not deleted either.
func (m *model) readEditedText(path string, editorErr error) (b []byte, note string, ok bool) {
	editorNote := ""
	if editorErr != nil {
		editorNote = "$EDITOR: " + editorErr.Error()
	}
	kept := func(why string) ([]byte, string, bool) {
		m.keep(path)
		return nil, fmt.Sprintf("%s; nothing was loaded; %s%s", why, textEditKeptNote, path), false
	}
	// Read before judging the $EDITOR error: a file that is gone is never
	// named as kept.
	b, rerr := hostopen.ReadFileBounded(path, true, textEditReadCeiling)
	if goneNoFollow(path, rerr) {
		m.unkeep(path)
		return nil, joinNotes(editorNote, textEditGone), false
	}
	if rerr != nil {
		return kept(joinNotes(editorNote, rerr.Error()))
	}
	if editorErr != nil {
		return kept(editorNote)
	}
	return b, "", true
}

// onTextEditorClosed loads the $EDITOR copy back into the overlay. One
// trailing newline is the file's line terminator, not content (written on
// the way out, and what editors add); everything else, blank lines and
// indentation included, comes back as it was written.
func (m model) onTextEditorClosed(err error) model {
	path := m.prosePath
	m.prosePath = ""
	b, note, ok := m.readEditedText(path, err)
	if !ok {
		m.textErr = note
		return m
	}
	v := strings.TrimSuffix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	m.loadText(v)
	m.ta.Focus()
	m.textErr = ""
	m.removeCopy(path)
	return m
}

func (m model) viewText() string {
	title := focusStyle.Render(fieldLabel(m.textField))
	if key := rawFieldKey(m.textField); key != "" {
		title += dimStyle.Render("  (" + key + ")") // keep the TOML key discoverable
	}
	title += dimStyle.Render("  ·  " + m.title) // crumb, hand-built around the key hint
	// ^e is named in the help line, worded as on every screen where it opens
	// the user's editor.
	help := helpLine("^s", "accept + save", "esc", "cancel")
	if textHasEditor(m.textField) {
		help = helpLine("^e", "$EDITOR", "^s", "accept + save", "esc", "cancel")
	}
	errLine := ""
	if m.textErr != "" {
		errLine = m.errLine(m.textErr) + "\n\n"
	} else if m.textClipped() {
		errLine = warnStyle.Render(strings.Join(wrapLine(m.clippedNote(), max(m.width, 40)), "\n")) + "\n\n"
	} else if m.textRaw != m.textShown {
		// The screen cannot hold what the text has; say where it survives,
		// or, once typing has replaced it, how to get it back.
		note := "This text has tabs or control characters the screen shows as spaces or drops. They are kept until you type here"
		if textHasEditor(m.textField) {
			note += "; ^e edits them intact"
		}
		note += "."
		if m.typed() {
			note = "Typing here replaced this text's tabs and control characters with what the screen shows. Esc discards your changes and keeps them."
		}
		errLine = warnStyle.Render(strings.Join(wrapLine(note, max(m.width, 40)), "\n")) + "\n\n"
	}
	return fmt.Sprintf("%s\n%s\n\n%s\n\n%s%s\n",
		title,
		dimStyle.Render("(one per line)"),
		m.ta.View(),
		errLine,
		help)
}

// nonEmptyLines splits a textarea value into trimmed, non-blank lines -- the
// item form of a multi-line field. NOT a structural line split: blank lines and
// leading whitespace are dropped, so it must never be used on content whose
// shape matters (a diff, a file body).
func nonEmptyLines(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			out = append(out, t)
		}
	}
	return out
}
