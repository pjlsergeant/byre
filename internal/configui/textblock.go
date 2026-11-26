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
	m.ta.SetValue(m.textValue(f))
	m.ta.CursorEnd()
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
		m.setText(m.textField, m.ta.Value())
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
			return m, nil
		}
		f, err := hostopen.PlainCreateTemp("", "byre-*.Dockerfile", hostopen.ProcessTemp)
		if err != nil {
			m.textErr = err.Error()
			return m, nil
		}
		if _, err := f.WriteString(m.ta.Value() + "\n"); err != nil {
			f.Close()
			hostopen.PlainRemove(f.Name(), hostopen.ByreCreated)
			m.textErr = err.Error()
			return m, nil
		}
		if err := f.Close(); err != nil {
			hostopen.PlainRemove(f.Name(), hostopen.ByreCreated)
			m.textErr = err.Error()
			return m, nil
		}
		m.textErr = ""
		m.prosePath = f.Name()
		return m, openEditor(m.prosePath, m.editorRoots)
	}
	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(msg)
	return m, cmd
}

// onTextEditorClosed loads the $EDITOR copy back into the overlay. One
// trailing newline is the file's line terminator, not content (written on
// the way out, and what editors add); everything else, blank lines and
// indentation included, comes back as it was written.
func (m model) onTextEditorClosed(err error) model {
	path := m.prosePath
	m.prosePath = ""
	defer hostopen.PlainRemove(path, hostopen.ByreCreated)
	if err != nil {
		m.textErr = "$EDITOR: " + err.Error()
		return m
	}
	b, rerr := hostopen.PlainReadFile(path, hostopen.ByreCreated)
	if rerr != nil {
		m.textErr = rerr.Error()
		return m
	}
	v := strings.TrimSuffix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	m.ta.SetValue(v)
	m.ta.CursorEnd()
	m.ta.Focus()
	m.textErr = ""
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
