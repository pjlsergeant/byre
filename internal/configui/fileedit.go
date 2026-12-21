// fileedit.go owns the whole-file ctrl+e handoff: $EDITOR edits a private
// copy of the config file, and byre publishes the copy's bytes under the
// lock that owns the file. The real file is never handed to $EDITOR, so a
// byre write that lands while the text editor is open (a `byre credentials
// set --global` from another terminal, a second editor's save) is either
// kept or refused, never overwritten by the text editor's save.
package configui

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/hostopen"
)

// fileCopy is one whole-file handoff: the copy's path and the snapshot it
// was taken from. The snapshot is the editor's baseline at the moment of the
// handoff and is never refreshed, so an apply compares the real file with
// what the copy started as, not with what the form knows now.
type fileCopy struct {
	path    string
	snap    []byte
	snapErr error
}

// Fragments the return rows print. Each names a rule a test asserts.
const (
	// fileEditKeptNote precedes the copy's path wherever a copy is kept.
	fileEditKeptNote = "your edit is kept at "
	// fileEditReopenNote is the remedy on a row that leaves the copy pending.
	fileEditReopenNote = "ctrl+e reopens the edit"
	// fileEditNoChange is the status when the copy came back as it went out.
	fileEditNoChange = "No changes"
	// fileEditReloaded is the status after byre published the copy.
	fileEditReloaded = "Reloaded from file"
	// fileEditNothingWritten says the real file was left alone.
	fileEditNothingWritten = "nothing was written"
	// fileEditHeldGone fronts the refusal to reopen a held edit whose file
	// has disappeared.
	fileEditHeldGone = "the held edit at"
	// fileEditFreshCopy is promised only when the next ctrl+e can keep it.
	fileEditFreshCopy = "ctrl+e again starts a fresh copy of the file"
	// fileEditLockReported fronts an error the lock itself reported.
	fileEditLockReported = "the lock reported: "
	// fileEditReopenEditor is the handoff refusal's remedy: the file moved
	// under the form, and no copy can start from a baseline that is stale.
	fileEditReopenEditor = "quit and reopen the editor to load the change"
)

// keep adds path to the recovery list Run hands its caller.
func (m *model) keep(path string) {
	if !slices.Contains(m.kept, path) {
		m.kept = append(m.kept, path)
	}
}

// unkeep removes path from the recovery list once byre has removed the file.
func (m *model) unkeep(path string) {
	m.kept = slices.DeleteFunc(m.kept, func(p string) bool { return p == path })
}

// removeCopy deletes a temp file byre made. One that will not go is still on
// disk, so it stays on (or joins) the recovery list and the caller names it.
func (m *model) removeCopy(path string) {
	if err := hostopen.PlainRemove(path, hostopen.ProcessTemp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		m.keep(path)
		return
	}
	m.unkeep(path)
}

// goneNoFollow reports whether readErr, from a read of path that follows
// links, means path itself is gone. A symlink at path whose target is missing
// reads as not-exist while the link is still on disk, so existence is judged
// without following links; a path whose existence cannot be told is not gone.
func goneNoFollow(path string, readErr error) bool {
	if !errors.Is(readErr, fs.ErrNotExist) {
		return false
	}
	there, err := hostopen.ExistsNoFollow(path)
	return !there && err == nil
}

// startFileEdit is ctrl+e on the form. The form must be clean and the file
// must still be what the baseline says, so the copy always starts from the
// baseline. A pending edit is reopened rather than replaced.
func (m model) startFileEdit() (model, tea.Cmd) {
	if m.dirty() {
		m.errMsg = "save (ctrl+s) or discard changes before editing the file in $EDITOR"
		return m, nil
	}
	m.status = ""
	// dirty() compares form signatures only; the disk is checked here.
	raw, rerr := hostopen.ReadFileBounded(m.filePath, m.followFile, config.MaxConfigBytes)
	moved := !sameFileState(raw, rerr, m.saveBase, m.saveBaseErr)
	driftNote := fmt.Sprintf("%v -- %s", ErrDrift, fileEditReopenEditor)
	// The held copy is judged before the drift refusal, so a vanished one is
	// dropped even when the handoff is refused.
	if m.fileEdit != nil {
		// A held edit that has gone must not be reopened: most editors
		// create a missing path empty on save, and an empty copy parses, so
		// byre would publish an empty config over the real one.
		path := m.fileEdit.path
		f, _, err := hostopen.OpenRegular(path, true)
		switch {
		case goneNoFollow(path, err):
			m.fileEdit = nil
			m.unkeep(path)
			gone := fmt.Sprintf("%s %s is gone", fileEditHeldGone, path)
			if moved {
				m.errMsg = driftNote + "; " + gone
				return m, nil
			}
			m.errMsg = gone + "; nothing was opened -- " + fileEditFreshCopy
			return m, nil
		case err != nil:
			// Still on disk, so still the user's edit: held and listed.
			m.errMsg = fmt.Sprintf("%s %s could not be opened (%v); nothing was opened", fileEditHeldGone, path, err)
			if moved {
				m.errMsg += "; " + driftNote
			}
			return m, nil
		}
		f.Close()
	}
	if moved {
		m.errMsg = driftNote
		return m, nil
	}
	m.errMsg = ""
	if m.fileEdit != nil {
		m.fileEditOpen = true
		return m, openEditor(m.fileEdit.path, m.editorRoots)
	}
	f, err := hostopen.PlainCreateTemp("", "byre-config-*.toml", hostopen.ProcessTemp)
	if err != nil {
		m.errMsg = err.Error()
		return m, nil
	}
	// A file that does not exist yet gives an empty copy.
	if _, err := f.Write(m.saveBase); err != nil {
		f.Close()
		m.removeCopy(f.Name())
		m.errMsg = err.Error()
		return m, nil
	}
	if err := f.Close(); err != nil {
		m.removeCopy(f.Name())
		m.errMsg = err.Error()
		return m, nil
	}
	m.fileEdit = &fileCopy{path: f.Name(), snap: bytes.Clone(m.saveBase), snapErr: m.saveBaseErr}
	m.fileEditOpen = true
	return m, openEditor(m.fileEdit.path, m.editorRoots)
}

// onFileEditorClosed is the return from $EDITOR. Every branch leaves the form
// and its baseline as a matched pair, and only a publish loads the copy into
// the form.
func (m model) onFileEditorClosed(editorErr error) model {
	m.mode = modeForm
	m.fileEditOpen = false
	fc := m.fileEdit
	m.fileEdit = nil // set back below on the rows that leave the copy pending
	m.status = ""
	editorNote := ""
	if editorErr != nil {
		editorNote = "editor: " + editorErr.Error()
	}

	b, rerr := hostopen.ReadFileBounded(fc.path, true, config.MaxConfigBytes)
	switch {
	case goneNoFollow(fc.path, rerr):
		m.unkeep(fc.path)
		m.errMsg = joinNotes(editorNote, "the copy given to $EDITOR was deleted; "+fileEditNothingWritten)
		return m
	case rerr != nil:
		m.keep(fc.path)
		m.errMsg = joinNotes(editorNote, fmt.Sprintf("cannot read the edited copy (%v); %s; %s%s", rerr, fileEditNothingWritten, fileEditKeptNote, fc.path))
		return m
	}
	if bytes.Equal(b, fc.snap) {
		m.removeCopy(fc.path)
		m.errMsg = editorNote
		m.status = fileEditNoChange
		return m
	}
	pending := func(why string) model {
		m.fileEdit = fc
		m.keep(fc.path)
		m.errMsg = fmt.Sprintf("%s; %s; %s (%s%s)", why, fileEditNothingWritten, fileEditReopenNote, fileEditKeptNote, fc.path)
		return m
	}
	if editorErr != nil {
		return pending(editorNote)
	}
	cfg, perr := config.Parse(b)
	if perr != nil {
		return pending("the edited file has an error: " + perr.Error())
	}
	// Setup runs on every apply attempt and before the lock: on a project
	// byre has never enrolled, the lock's directory exists only after it.
	var ok bool
	if m, ok = m.runPrepare(); !ok {
		return pending(m.errMsg)
	}

	var moved, published bool
	var readErr, publishErr, ownErr error
	apply := func() error {
		raw, err := hostopen.ReadFileBounded(m.filePath, m.followFile, config.MaxConfigBytes)
		if !sameFileState(raw, err, fc.snap, fc.snapErr) {
			moved = true
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				readErr = err
			}
			return ErrDrift
		}
		if err := config.AtomicWrite(m.filePath, string(b)); err != nil {
			publishErr = err
			return err
		}
		published = true
		return nil
	}
	ran := false
	do := func() error {
		ran = true
		ownErr = apply()
		return ownErr
	}
	var gerr error
	if m.guard == nil {
		gerr = do()
	} else {
		gerr = m.guard(do)
	}
	// The flags, not gerr, pick the row. A guard returns its callback's error
	// joined with its unlock error, so the lock's own part is what remains
	// once the callback's error is taken out.
	lockErr := gerr
	if ran {
		lockErr = guardOnlyError(gerr, ownErr)
	}
	lockNote := ""
	if lockErr != nil {
		lockNote = "; " + fileEditLockReported + lockErr.Error()
	}
	switch {
	case published:
		m.removeCopy(fc.path)
		// One source for form and baseline: the bytes byre just published.
		m = m.loadConfig(cfg)
		m.saveBase, m.saveBaseErr = b, nil
		m.confirmOverwrite, m.forceSave = false, false
		m.errMsg = ""
		if lockErr != nil {
			m.errMsg = "warning: the edit was written, but releasing the lock failed: " + lockErr.Error()
		}
		m.status = fileEditReloaded
		return m
	case moved:
		m.keep(fc.path)
		err := fmt.Errorf("%w -- %s; %s%s", ErrDrift, fileEditNothingWritten, fileEditKeptNote, fc.path)
		if readErr != nil {
			err = fmt.Errorf("%w (reading it: %v)", err, readErr)
		}
		m.errMsg = err.Error() + lockNote
		return m
	case publishErr != nil:
		// The publish may have landed its rename before reporting the error,
		// so the form is not reloaded and the copy stops being pending: the
		// next save or ctrl+e meets the moved-file check if it did land.
		m.keep(fc.path)
		m.errMsg = fmt.Sprintf("writing the edit failed: %v; %s%s%s", publishErr, fileEditKeptNote, fc.path, lockNote)
		return m
	default:
		// The callback never ran: the lock could not be taken. Nothing
		// touched the file, so the copy stays pending for a retry.
		return pending("cannot take the config file's lock: " + errString(gerr))
	}
}

// guardOnlyError is the part of a guard's error that is not its callback's
// own error: the guard returns errors.Join(callback, unlock), so the members
// of a joined error that are not the callback's error (by identity) are the
// lock's. nil when the lock reported nothing.
func guardOnlyError(guardErr, own error) error {
	if guardErr == nil || guardErr == own {
		return nil
	}
	joined, ok := guardErr.(interface{ Unwrap() []error })
	if !ok {
		return guardErr
	}
	var rest []error
	for _, e := range joined.Unwrap() {
		if e != own {
			rest = append(rest, e)
		}
	}
	return errors.Join(rest...)
}

func joinNotes(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "; " + b
}

func errString(err error) string {
	if err == nil {
		return "unknown error"
	}
	return err.Error()
}
