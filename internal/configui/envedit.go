// envedit.go owns ctrl+e on an ordinary [env] value: the value goes to
// $EDITOR as a temp file and comes back into the single-line field,
// unaccepted, exactly as if it had been typed. Credential rows never come
// here (credentialItemKey opens byre's own box, so a secret never reaches a
// temp file), nor do host rows: the picker's scheme decides, never the text.
package configui

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/hostopen"
)

// Fragments the env-value return prints. Each names a rule a test asserts.
const (
	// envEditCannotKeep is the rejection: the field would not hold the bytes
	// $EDITOR returned (a line break, a tab or another control character,
	// U+FFFD, bytes that are not valid UTF-8).
	envEditCannotKeep = "the value holds characters this field cannot keep"
	// envEditKeptNote precedes the temp file's path wherever it is kept.
	envEditKeptNote = "the edited value is kept at "
	// envEditGone reports a temp file that disappeared while $EDITOR had it.
	envEditGone = "the temp file given to $EDITOR was deleted; the field is unchanged"
)

// envValueEditable reports whether ctrl+e opens $EDITOR on the item editor's
// value: the Env screen, the literal source, the value field focused.
func (m model) envValueEditable() bool {
	return m.listField == fEnv && m.itemMode == schemeValue && m.itemInputIndex() == 1
}

// startEnvEdit writes the value plus one newline (the file's line terminator,
// which editors add anyway) to a private temp file and opens $EDITOR on it.
func (m model) startEnvEdit() (model, tea.Cmd) {
	f, err := hostopen.PlainCreateTemp("", "byre-env-*.txt", hostopen.ProcessTemp)
	if err != nil {
		m.itemErr = err.Error()
		return m, nil
	}
	if _, err := f.WriteString(m.inputs[1].Value() + "\n"); err != nil {
		f.Close()
		m.removeCopy(f.Name())
		m.itemErr = err.Error()
		return m, nil
	}
	if err := f.Close(); err != nil {
		m.removeCopy(f.Name())
		m.itemErr = err.Error()
		return m, nil
	}
	m.itemErr = ""
	m.envEditPath = f.Name()
	return m, openEditor(m.envEditPath, m.editorRoots)
}

// onEnvEditorClosed reads the temp file back into the value field with
// exactly one trailing newline dropped. The value is accepted only if the
// field, once set, holds exactly those bytes: the single-line widget
// rewrites or drops what it cannot show, and a value that changed on the way
// in would be saved as something the user never wrote. Anything else leaves
// the field as it was and keeps the temp file, named, for recovery.
func (m model) onEnvEditorClosed(editorErr error) model {
	path := m.envEditPath
	m.envEditPath = ""
	kept := func(why string) model {
		m.keep(path)
		m.itemErr = fmt.Sprintf("%s; the field is unchanged; %s%s", why, envEditKeptNote, path)
		return m
	}
	editorNote := ""
	if editorErr != nil {
		editorNote = "$EDITOR: " + editorErr.Error()
	}
	// Read before judging the $EDITOR error: a file that is gone is never
	// named as kept.
	b, rerr := hostopen.ReadFileBounded(path, true, config.MaxConfigBytes)
	if errors.Is(rerr, fs.ErrNotExist) {
		m.unkeep(path)
		m.itemErr = joinNotes(editorNote, envEditGone)
		return m
	}
	if rerr != nil {
		return kept(joinNotes(editorNote, rerr.Error()))
	}
	if editorErr != nil {
		return kept(editorNote)
	}
	v := strings.TrimSuffix(string(b), "\n")
	prev := m.inputs[1].Value()
	m.inputs[1].SetValue(v)
	if m.inputs[1].Value() != v {
		m.inputs[1].SetValue(prev)
		return kept(envEditCannotKeep)
	}
	m.itemErr = ""
	m.removeCopy(path)
	return m
}
