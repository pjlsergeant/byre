package configui

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/hostexec"
)

const (
	fileOrig   = "base = \"debian\"\n"
	fileEdited = "base = \"ubuntu\"\n"
	fileOther  = "base = \"debian\"\napt = [\"jq\"]\n"
)

// fileEditModel opens a project editor on a config holding content ("" with
// absent = true leaves the file missing).
func fileEditModel(t *testing.T, content string, absent bool) (model, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "byre.config")
	if !absent {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.ParseFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	return newModel("t", path, cfg, nil, nil, nil, nil, Inherited{}, nil, TargetProject), path
}

// openFileEdit presses ctrl+e on the form and returns the model with $EDITOR
// "open" on the copy.
func openFileEdit(t *testing.T, m model) model {
	t.Helper()
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd == nil || m.fileEdit == nil || !m.fileEditOpen {
		t.Fatalf("ctrl+e must open $EDITOR on a copy: cmd=%v edit=%v err=%q", cmd != nil, m.fileEdit, m.errMsg)
	}
	return m
}

// closeFileEdit is the $EDITOR half: write saved into the copy (nil leaves it
// as it is) and deliver the close message.
func closeFileEdit(t *testing.T, m model, saved *string, editorErr error) model {
	t.Helper()
	if saved != nil {
		if err := os.WriteFile(m.fileEdit.path, []byte(*saved), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mm, _ := m.Update(editorClosedMsg{err: editorErr})
	return mm.(model)
}

func ptr(s string) *string { return &s }

func fileBytes(t *testing.T, path string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// assertUntouched: the real file, the form and its baseline are all still
// the open-time state.
func assertUntouched(t *testing.T, m model, path, want string) {
	t.Helper()
	if got, _ := fileBytes(t, path); got != want {
		t.Errorf("real file changed: %q, want %q", got, want)
	}
	if string(m.saveBase) != want {
		t.Errorf("baseline moved: %q, want %q", m.saveBase, want)
	}
	if m.ti.Value() != "debian" {
		t.Errorf("form reloaded: base = %q", m.ti.Value())
	}
}

// The copy is what $EDITOR gets: the real file is never handed over.
func TestFileEditHandsEditorACopyOfTheBaseline(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	if m.fileEdit.path == path {
		t.Fatal("$EDITOR was handed the real file")
	}
	if got, _ := fileBytes(t, m.fileEdit.path); got != fileOrig {
		t.Fatalf("copy = %q, want the baseline bytes", got)
	}
	if !strings.HasPrefix(filepath.Base(m.fileEdit.path), "byre-config-") || !strings.HasSuffix(m.fileEdit.path, ".toml") {
		t.Fatalf("copy name %q", m.fileEdit.path)
	}
}

// Published row: the real file holds the copy's bytes, the form and the
// baseline come from those same bytes, the guard was entered once, and
// setup ran before the guard.
func TestFileEditPublishes(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	var order []string
	m.prepare = func() error { order = append(order, "prepare"); return nil }
	m.guard = func(f func() error) error { order = append(order, "guard"); return f() }
	m = openFileEdit(t, m)
	if len(order) != 0 {
		t.Fatalf("setup or lock ran before $EDITOR returned: %v", order)
	}
	cp := m.fileEdit.path
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if got, _ := fileBytes(t, path); got != fileEdited {
		t.Fatalf("real file = %q", got)
	}
	if string(m.saveBase) != fileEdited || m.saveBaseErr != nil {
		t.Fatalf("baseline = %q, %v", m.saveBase, m.saveBaseErr)
	}
	if m.ti.Value() != "ubuntu" {
		t.Fatalf("form base = %q", m.ti.Value())
	}
	if !slices.Equal(order, []string{"prepare", "guard"}) {
		t.Fatalf("order = %v, want prepare then one guard", order)
	}
	if exists(cp) || len(m.kept) != 0 || m.fileEdit != nil {
		t.Fatalf("published copy must be removed: exists=%v kept=%v", exists(cp), m.kept)
	}
	if m.status != fileEditReloaded || m.errMsg != "" || !m.reportSaved() {
		t.Fatalf("status=%q err=%q reportSaved=%v", m.status, m.errMsg, m.reportSaved())
	}
	if m.dirty() {
		t.Fatal("a published copy must leave the form clean")
	}
}

// Copy deleted row.
func TestFileEditCopyDeleted(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	m = closeFileEdit(t, m, nil, nil)
	assertUntouched(t, m, path, fileOrig)
	if !strings.Contains(m.errMsg, "deleted") || !strings.Contains(m.errMsg, fileEditNothingWritten) {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
	if m.fileEdit != nil || len(m.kept) != 0 {
		t.Fatalf("a deleted copy is neither pending nor kept: %v %v", m.fileEdit, m.kept)
	}
}

// Unreadable and over-size rows: kept on disk, named, not pending.
func TestFileEditUnreadableAndOversizeCopiesAreKept(t *testing.T) {
	for name, spoil := range map[string]func(t *testing.T, p string){
		"unreadable": func(t *testing.T, p string) {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(p, 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"oversize": func(t *testing.T, p string) {
			big := fileOrig + "# " + strings.Repeat("x", config.MaxConfigBytes) + "\n"
			if err := os.WriteFile(p, []byte(big), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, path := fileEditModel(t, fileOrig, false)
			m = openFileEdit(t, m)
			cp := m.fileEdit.path
			t.Cleanup(func() { os.RemoveAll(cp) })
			spoil(t, cp)
			m = closeFileEdit(t, m, nil, nil)
			assertUntouched(t, m, path, fileOrig)
			if !exists(cp) || !slices.Contains(m.kept, cp) || m.fileEdit != nil {
				t.Fatalf("copy must be kept, listed, not pending: exists=%v kept=%v pending=%v", exists(cp), m.kept, m.fileEdit)
			}
			if !strings.Contains(m.errMsg, fileEditKeptNote+cp) {
				t.Fatalf("errMsg must name the copy: %q", m.errMsg)
			}
		})
	}
}

// No-change row, with and without an $EDITOR error.
func TestFileEditNoChange(t *testing.T) {
	for name, editorErr := range map[string]error{"clean": nil, "editor error": errors.New("exit status 1")} {
		t.Run(name, func(t *testing.T) {
			m, path := fileEditModel(t, fileOrig, false)
			ran := false
			m.prepare = func() error { ran = true; return nil }
			m.guard = func(f func() error) error { ran = true; return f() }
			m = openFileEdit(t, m)
			cp := m.fileEdit.path
			m = closeFileEdit(t, m, nil, editorErr)
			assertUntouched(t, m, path, fileOrig)
			if exists(cp) || len(m.kept) != 0 || m.fileEdit != nil {
				t.Fatalf("an unchanged copy is removed: exists=%v kept=%v", exists(cp), m.kept)
			}
			if m.status != fileEditNoChange || ran {
				t.Fatalf("status=%q setup-or-lock ran=%v", m.status, ran)
			}
			if editorErr != nil && !strings.Contains(m.errMsg, "exit status 1") {
				t.Fatalf("the $EDITOR error must still show: %q", m.errMsg)
			}
		})
	}
}

// Rows that leave the copy pending: an $EDITOR error after a change, a
// parse error, a failed setup step, a lock that cannot be taken.
func TestFileEditPendingRows(t *testing.T) {
	cases := []struct {
		name      string
		saved     string
		editorErr error
		prepare   func() error
		guard     func(func() error) error
		want      string
	}{
		{name: "editor error", saved: fileEdited, editorErr: errors.New("exit status 3"), want: "exit status 3"},
		{name: "parse error", saved: "base = \n", want: "the edited file has an error"},
		{name: "prepare fails", saved: fileEdited, prepare: func() error { return errors.New("cannot enroll") }, want: "cannot enroll"},
		{name: "lock fails", saved: fileEdited, guard: func(func() error) error { return errors.New("lock busy") }, want: "lock busy"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, path := fileEditModel(t, fileOrig, false)
			m.prepare, m.guard = c.prepare, c.guard
			m = openFileEdit(t, m)
			cp := m.fileEdit.path
			t.Cleanup(func() { os.Remove(cp) })
			m = closeFileEdit(t, m, ptr(c.saved), c.editorErr)
			assertUntouched(t, m, path, fileOrig)
			if m.fileEdit == nil || m.fileEdit.path != cp || !exists(cp) || !slices.Contains(m.kept, cp) {
				t.Fatalf("copy must stay pending and listed: pending=%v kept=%v", m.fileEdit, m.kept)
			}
			if !strings.Contains(m.errMsg, c.want) || !strings.Contains(m.errMsg, fileEditReopenNote) {
				t.Fatalf("errMsg = %q, want %q and the reopen remedy", m.errMsg, c.want)
			}
			if got, _ := fileBytes(t, cp); got != c.saved {
				t.Fatalf("copy content = %q", got)
			}
		})
	}
}

// Moved-file row: another writer changed the real file while $EDITOR had the
// copy. Refused under the lock, nothing written, copy kept and named; the
// next structured save meets the overwrite prompt instead of replacing the
// other writer's bytes.
func TestFileEditRefusesAMovedFileAndTheNextSavePrompts(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.Remove(cp) })
	if err := os.WriteFile(path, []byte(fileOther), 0o600); err != nil {
		t.Fatal(err)
	}
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if got, _ := fileBytes(t, path); got != fileOther {
		t.Fatalf("the other writer's bytes were replaced: %q", got)
	}
	if string(m.saveBase) != fileOrig || m.ti.Value() != "debian" {
		t.Fatalf("form/baseline must stay the old pair: %q %q", m.saveBase, m.ti.Value())
	}
	if !strings.Contains(m.errMsg, ErrDrift.Error()) || !strings.Contains(m.errMsg, fileEditNothingWritten) || !strings.Contains(m.errMsg, fileEditKeptNote+cp) {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
	if m.fileEdit != nil || !exists(cp) || !slices.Contains(m.kept, cp) {
		t.Fatalf("copy kept, not pending: pending=%v kept=%v", m.fileEdit, m.kept)
	}
	// Nothing to retry: the next ctrl+e is refused at the handoff.
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	if cmd != nil || !strings.Contains(mm.(model).errMsg, fileEditReopenEditor) {
		t.Fatalf("ctrl+e after a moved file must refuse: %q", mm.(model).errMsg)
	}
	// A structured save meets the existing overwrite prompt.
	m.ti.SetValue("alpine")
	m = m.save()
	if !m.confirmOverwrite {
		t.Fatalf("the next save must prompt to overwrite: err=%q", m.errMsg)
	}
	if got, _ := fileBytes(t, path); got != fileOther {
		t.Fatalf("an unanswered prompt wrote: %q", got)
	}
}

// The moved-file row also covers a file another writer created or deleted
// during the handoff, and the comparison is bytes plus existence.
func TestFileEditMovedByCreateOrDelete(t *testing.T) {
	t.Run("created", func(t *testing.T) {
		m, path := fileEditModel(t, "", true)
		m = openFileEdit(t, m)
		cp := m.fileEdit.path
		t.Cleanup(func() { os.Remove(cp) })
		if err := os.WriteFile(path, []byte(fileOther), 0o600); err != nil {
			t.Fatal(err)
		}
		m = closeFileEdit(t, m, ptr(fileEdited), nil)
		if got, _ := fileBytes(t, path); got != fileOther {
			t.Fatalf("real file = %q", got)
		}
		if !errors.Is(m.saveBaseErr, os.ErrNotExist) || !strings.Contains(m.errMsg, ErrDrift.Error()) {
			t.Fatalf("baseline err=%v errMsg=%q", m.saveBaseErr, m.errMsg)
		}
	})
	t.Run("deleted", func(t *testing.T) {
		m, path := fileEditModel(t, fileOrig, false)
		m = openFileEdit(t, m)
		cp := m.fileEdit.path
		t.Cleanup(func() { os.Remove(cp) })
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		m = closeFileEdit(t, m, ptr(fileEdited), nil)
		if exists(path) {
			t.Fatal("a refused apply recreated the file")
		}
		if string(m.saveBase) != fileOrig || !strings.Contains(m.errMsg, ErrDrift.Error()) {
			t.Fatalf("baseline=%q errMsg=%q", m.saveBase, m.errMsg)
		}
	})
}

// A missing real file gives an empty copy; an empty real file gives the same
// empty copy. Writing into either publishes; leaving either empty is no change.
func TestFileEditMissingAndEmptyFile(t *testing.T) {
	for name, absent := range map[string]bool{"missing": true, "empty": false} {
		t.Run(name, func(t *testing.T) {
			m, path := fileEditModel(t, "", absent)
			m = openFileEdit(t, m)
			if got, _ := fileBytes(t, m.fileEdit.path); got != "" {
				t.Fatalf("copy = %q, want empty", got)
			}
			m = closeFileEdit(t, m, nil, nil)
			if m.status != fileEditNoChange || exists(path) == absent {
				t.Fatalf("status=%q exists=%v", m.status, exists(path))
			}
			m = openFileEdit(t, m)
			m = closeFileEdit(t, m, ptr(fileEdited), nil)
			if got, _ := fileBytes(t, path); got != fileEdited {
				t.Fatalf("real file = %q", got)
			}
		})
	}
}

// A refused handoff: the file moved before ctrl+e, so no copy is made.
func TestFileEditHandoffRefusedWhenTheFileMoved(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	if err := os.WriteFile(path, []byte(fileOther), 0o600); err != nil {
		t.Fatal(err)
	}
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd != nil || m.fileEdit != nil {
		t.Fatal("ctrl+e on a moved file must open nothing")
	}
	if !strings.Contains(m.errMsg, ErrDrift.Error()) || !strings.Contains(m.errMsg, fileEditReopenEditor) {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
}

// Parse failure, then ctrl+e reopens the same copy, the fix publishes.
func TestFileEditParseFailureReopensTheSameCopy(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	if m.fileEdit == nil {
		t.Fatalf("a parse failure leaves the copy pending: %q", m.errMsg)
	}
	m = openFileEdit(t, m)
	if m.fileEdit.path != cp {
		t.Fatalf("ctrl+e opened %q, want the pending copy %q", m.fileEdit.path, cp)
	}
	if got, _ := fileBytes(t, cp); got != "base = \n" {
		t.Fatalf("the reopened copy lost the hand edit: %q", got)
	}
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if got, _ := fileBytes(t, path); got != fileEdited || m.status != fileEditReloaded {
		t.Fatalf("real=%q status=%q err=%q", got, m.status, m.errMsg)
	}
	if exists(cp) || len(m.kept) != 0 {
		t.Fatalf("published copy must be gone: %v", m.kept)
	}
}

// A pending edit, then a structured save that changes the file's bytes, then
// the pending edit is applied: refused, copy kept, path named.
func TestFileEditPendingThenStructuredSaveThenApplyIsRefused(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.Remove(cp) })
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	if m.fileEdit == nil {
		t.Fatal("setup: copy must be pending")
	}
	// A pending edit does not make the form dirty; a structured save works.
	if m.dirty() {
		t.Fatal("a pending edit must not dirty the form")
	}
	m.ti.SetValue("alpine")
	m = m.save()
	if m.status != savedStatus {
		t.Fatalf("structured save: %q", m.errMsg)
	}
	saved, _ := fileBytes(t, path)
	if saved == fileOrig {
		t.Fatal("setup: the save must change the file's bytes")
	}
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if got, _ := fileBytes(t, path); got != saved {
		t.Fatalf("the structured save was overwritten: %q", got)
	}
	if !strings.Contains(m.errMsg, ErrDrift.Error()) || !strings.Contains(m.errMsg, fileEditKeptNote+cp) || m.fileEdit != nil {
		t.Fatalf("errMsg=%q pending=%v", m.errMsg, m.fileEdit)
	}
	if m.ti.Value() != "alpine" {
		t.Fatalf("form = %q", m.ti.Value())
	}
}

// A pending edit plus unsaved form changes: ctrl+e refuses, the changes stay.
func TestFileEditPendingWithUnsavedChangesRefuses(t *testing.T) {
	m, _ := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.Remove(cp) })
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	m.ti.SetValue("alpine")
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd != nil || !strings.Contains(m.errMsg, "save (ctrl+s) or discard") {
		t.Fatalf("ctrl+e with unsaved changes must refuse: %q", m.errMsg)
	}
	if m.ti.Value() != "alpine" || m.fileEditOpen {
		t.Fatalf("form changes lost or editor opened: %q", m.ti.Value())
	}
}

// Publish returns an error: the real file's state is unknown, the form is
// not reloaded, the copy is kept and named but no longer pending. The parent
// directory is missing (and prepare does not make it), so the write fails.
func TestFileEditPublishErrorKeepsTheCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gone", "byre.config")
	m := newModel("t", path, config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.Remove(cp) })
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if !strings.Contains(m.errMsg, "writing the edit failed") || !strings.Contains(m.errMsg, fileEditKeptNote+cp) {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
	if m.ti.Value() != "" || m.saveBaseErr == nil || m.fileEdit != nil || !slices.Contains(m.kept, cp) {
		t.Fatalf("form must not reload, copy kept not pending: base=%q pending=%v kept=%v", m.ti.Value(), m.fileEdit, m.kept)
	}
}

// Published, then the lock's release reports an error: the publish row
// applies and the release error is shown as a warning.
func TestFileEditPublishedThenUnlockError(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m.guard = func(f func() error) error { return errors.Join(f(), errors.New("unlock failed")) }
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if got, _ := fileBytes(t, path); got != fileEdited {
		t.Fatalf("real = %q", got)
	}
	if m.ti.Value() != "ubuntu" || string(m.saveBase) != fileEdited || m.status != fileEditReloaded {
		t.Fatalf("form=%q base=%q status=%q", m.ti.Value(), m.saveBase, m.status)
	}
	if !strings.Contains(m.errMsg, "warning") || !strings.Contains(m.errMsg, "unlock failed") {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
	if exists(cp) || len(m.kept) != 0 {
		t.Fatal("published copy must be removed")
	}
}

// Another writer changes the file right after the guard releases: the next
// save meets the moved-file check, because the baseline is the published
// bytes and not a later read.
func TestFileEditBaselineIsThePublishedBytes(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m.guard = func(f func() error) error {
		err := f()
		if werr := os.WriteFile(path, []byte(fileOther), 0o600); werr != nil {
			t.Fatal(werr)
		}
		return err
	}
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if string(m.saveBase) != fileEdited {
		t.Fatalf("baseline = %q, want the published bytes", m.saveBase)
	}
	m.guard = nil
	m.ti.SetValue("alpine")
	m = m.save()
	if !m.confirmOverwrite {
		t.Fatal("the next save must meet the moved-file check")
	}
}

// Never-enrolled project (or missing global directory): a look-and-quit, a
// no-change return and a parse failure create nothing; a changed apply
// prepares before it locks.
func TestFileEditCreatesNothingUntilItApplies(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	path := filepath.Join(store, "byre.config")
	m := newModel("t", path, config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	var order []string
	m.prepare = func() error { order = append(order, "prepare"); return os.MkdirAll(store, 0o755) }
	m.guard = func(f func() error) error {
		if !exists(store) {
			t.Error("the lock was taken before setup made its directory")
		}
		order = append(order, "guard")
		return f()
	}
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, nil, nil)
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	if exists(store) || len(order) != 0 {
		t.Fatalf("no-change and parse failure must create nothing: store=%v order=%v", exists(store), order)
	}
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if got, _ := fileBytes(t, path); got != fileEdited {
		t.Fatalf("real = %q err=%q", got, m.errMsg)
	}
	if !slices.Equal(order, []string{"prepare", "guard"}) {
		t.Fatalf("order = %v", order)
	}
}

// A prepare failure no longer stops $EDITOR opening: it stops the apply, and
// the copy stays pending.
func TestFileEditPrepareFailureStopsTheApplyNotTheEditor(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store")
	path := filepath.Join(store, "byre.config")
	m := newModel("t", path, config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
	m.prepare = func() error { return errors.New("cannot enroll") }
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.Remove(cp) })
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if exists(store) || !strings.Contains(m.errMsg, "cannot enroll") || m.fileEdit == nil {
		t.Fatalf("store=%v err=%q pending=%v", exists(store), m.errMsg, m.fileEdit)
	}
}

// reportSaved after a published copy that changed the file, after an edit
// then a revert (net no-op), and after a prior ctrl+s.
func TestFileEditReportSaved(t *testing.T) {
	m, _ := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if !m.reportSaved() {
		t.Fatal("a lasting published edit must report written")
	}
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, ptr(fileOrig), nil)
	if m.status != fileEditReloaded {
		t.Fatalf("setup: revert must publish: %q", m.errMsg)
	}
	if m.reportSaved() {
		t.Fatal("an edit then a revert ends as it began: unchanged")
	}

	s, _ := fileEditModel(t, fileOrig, false)
	s.ti.SetValue("alpine")
	s = s.save()
	s = openFileEdit(t, s)
	s = closeFileEdit(t, s, ptr(fileOrig), nil)
	if !s.reportSaved() {
		t.Fatal("a session with a ctrl+s save always reports written")
	}
}

// A published copy is byre's own write, so the next ctrl+s does not ask to
// overwrite it.
func TestFileEditPublishIsNotDrift(t *testing.T) {
	m, _ := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, ptr(fileOther), nil)
	m.ti.SetValue("alpine")
	m = m.save()
	if m.confirmOverwrite || m.errMsg != "" {
		t.Fatalf("save after a published copy: confirm=%v err=%q", m.confirmOverwrite, m.errMsg)
	}
}

// The copy is parsed, not validated: a layer file with `template` publishes
// (the layer rule fires on the next structured save, as before).
func TestFileEditParsesButDoesNotValidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layer.config")
	m := newModel("t", path, config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetLayer)
	m = openFileEdit(t, m)
	m = closeFileEdit(t, m, ptr("template = \"go\"\n"), nil)
	if got, _ := fileBytes(t, path); got != "template = \"go\"\n" {
		t.Fatalf("real = %q err=%q", got, m.errMsg)
	}
	m = m.save()
	if !strings.Contains(m.errMsg, "template is not allowed in a layer") {
		t.Fatalf("the structured save must still refuse: %q", m.errMsg)
	}
}

// Run hands every kept copy to its caller, on the error return too.
func TestRunHandsKeptCopiesToTheCaller(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "byre.config")
	if err := os.WriteFile(path, []byte(fileOrig), 0o600); err != nil {
		t.Fatal(err)
	}
	var want []string
	old := runProgram
	t.Cleanup(func() { runProgram = old })
	runProgram = func(tm tea.Model) (tea.Model, error) {
		m := tm.(model)
		// Two moved-file refusals, each leaving a copy on disk.
		for i, other := range []string{fileOther, fileOther + "egress = [\"x.example\"]\n"} {
			m = openFileEdit(t, m)
			want = append(want, m.fileEdit.path)
			if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
				t.Fatal(err)
			}
			m = closeFileEdit(t, m, ptr(fileEdited), nil)
			// Adopt the other writer's bytes so the next handoff is allowed.
			m.saveBase, m.saveBaseErr = []byte(other), nil
			if len(m.kept) != i+1 {
				t.Fatalf("kept = %v", m.kept)
			}
		}
		return m, errors.New("terminal went away")
	}
	t.Cleanup(func() {
		for _, p := range want {
			os.Remove(p)
		}
	})
	res, err := Run("t", path, config.Config{}, nil, nil, nil, nil, Inherited{}, nil, nil, TargetProject, nil, nil, hostexec.Roots{}, "")
	if err == nil || !slices.Equal(res.Kept, want) || len(want) != 2 {
		t.Fatalf("Run = %+v, %v; want kept %v and the error", res, err, want)
	}
	for _, p := range want {
		if b, _ := os.ReadFile(p); !bytes.Equal(b, []byte(fileEdited)) {
			t.Fatalf("kept copy %s lost the edit: %q", p, b)
		}
	}
}

// A held edit whose copy has vanished is not reopened: an editor would
// create the path empty on save, and byre would publish that empty file.
// ctrl+e drops the held edit and opens nothing.
func TestFileEditVanishedPendingCopyIsNotReopened(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	if m.fileEdit == nil {
		t.Fatal("setup: the parse failure must leave the copy pending")
	}
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd != nil || m.fileEditOpen {
		t.Fatal("a vanished held edit must not be handed to $EDITOR")
	}
	if m.fileEdit != nil || slices.Contains(m.kept, cp) {
		t.Fatalf("the held edit must be dropped: pending=%v kept=%v", m.fileEdit, m.kept)
	}
	if !strings.Contains(m.errMsg, fileEditHeldGone+" "+cp) || !strings.Contains(m.errMsg, fileEditFreshCopy) {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
	assertUntouched(t, m, path, fileOrig)
	// The next ctrl+e starts a fresh copy of the file.
	m = openFileEdit(t, m)
	if m.fileEdit.path == cp {
		t.Fatal("the next ctrl+e must start a fresh copy")
	}
	if got, _ := fileBytes(t, m.fileEdit.path); got != fileOrig {
		t.Fatalf("fresh copy = %q", got)
	}
	os.Remove(m.fileEdit.path)
}

// The moved-file row carries the guard's own error too: an unlock failure
// joined to the drift is shown, not dropped.
func TestFileEditMovedRowShowsTheUnlockError(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m.guard = func(f func() error) error { return errors.Join(f(), errors.New("unlock failed")) }
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.Remove(cp) })
	if err := os.WriteFile(path, []byte(fileOther), 0o600); err != nil {
		t.Fatal(err)
	}
	m = closeFileEdit(t, m, ptr(fileEdited), nil)
	if !strings.Contains(m.errMsg, fileEditLockReported+"unlock failed") || strings.Count(m.errMsg, ErrDrift.Error()) != 1 {
		t.Fatalf("errMsg must carry the unlock error and the drift once: %q", m.errMsg)
	}
}

// productionGuard has the shape of the real guards: the callback's error
// joined with a release that reported nothing.
func productionGuard(f func() error) error { return errors.Join(f(), nil) }

// With a guard shaped like production and a clean release, no row repeats
// the callback's own error as the lock's.
func TestFileEditProductionGuardAddsNoLockClause(t *testing.T) {
	t.Run("moved", func(t *testing.T) {
		m, path := fileEditModel(t, fileOrig, false)
		m.guard = productionGuard
		m = openFileEdit(t, m)
		cp := m.fileEdit.path
		t.Cleanup(func() { os.Remove(cp) })
		if err := os.WriteFile(path, []byte(fileOther), 0o600); err != nil {
			t.Fatal(err)
		}
		m = closeFileEdit(t, m, ptr(fileEdited), nil)
		if strings.Contains(m.errMsg, fileEditLockReported) || strings.Count(m.errMsg, ErrDrift.Error()) != 1 {
			t.Fatalf("errMsg = %q", m.errMsg)
		}
	})
	t.Run("published", func(t *testing.T) {
		m, _ := fileEditModel(t, fileOrig, false)
		m.guard = productionGuard
		m = openFileEdit(t, m)
		m = closeFileEdit(t, m, ptr(fileEdited), nil)
		if m.errMsg != "" || m.status != fileEditReloaded {
			t.Fatalf("errMsg=%q status=%q", m.errMsg, m.status)
		}
	})
	t.Run("publish error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "gone", "byre.config")
		m := newModel("t", path, config.Config{}, nil, nil, nil, nil, Inherited{}, nil, TargetProject)
		m.guard = productionGuard
		m = openFileEdit(t, m)
		cp := m.fileEdit.path
		t.Cleanup(func() { os.Remove(cp) })
		m = closeFileEdit(t, m, ptr(fileEdited), nil)
		if !strings.Contains(m.errMsg, "writing the edit failed") || strings.Contains(m.errMsg, fileEditLockReported) {
			t.Fatalf("errMsg = %q", m.errMsg)
		}
	})
}

// A held copy that is still on disk but cannot be opened stays held and
// listed; nothing is launched.
func TestFileEditUnopenableHeldCopyStaysHeld(t *testing.T) {
	m, _ := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.RemoveAll(cp) })
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(cp, 0o700); err != nil {
		t.Fatal(err)
	}
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd != nil || m.fileEditOpen {
		t.Fatal("an unopenable held copy must not be handed to $EDITOR")
	}
	if m.fileEdit == nil || m.fileEdit.path != cp || !slices.Contains(m.kept, cp) {
		t.Fatalf("still held and listed: pending=%v kept=%v", m.fileEdit, m.kept)
	}
	if !strings.Contains(m.errMsg, "could not be opened") || strings.Contains(m.errMsg, "is gone") {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
}

// A vanished held copy is dropped even when the real file has also moved
// and the handoff itself is refused.
func TestFileEditVanishedHeldCopyDroppedWhenTheFileMoved(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(fileOther), 0o600); err != nil {
		t.Fatal(err)
	}
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd != nil || m.fileEdit != nil || slices.Contains(m.kept, cp) {
		t.Fatalf("a dead path must not stay held or listed: cmd=%v pending=%v kept=%v", cmd != nil, m.fileEdit, m.kept)
	}
	// The drift refusal fires, the held edit is named as gone, and no fresh
	// copy is promised: the next ctrl+e would be refused too.
	if !strings.Contains(m.errMsg, ErrDrift.Error()) || !strings.Contains(m.errMsg, fileEditReopenEditor) ||
		!strings.Contains(m.errMsg, fileEditHeldGone+" "+cp) || strings.Contains(m.errMsg, fileEditFreshCopy) {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
}

// An unopenable held copy while the real file has also moved: the copy stays
// held and listed, and the message carries the moved-file rule too.
func TestFileEditUnopenableHeldCopyAndMovedFile(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.RemoveAll(cp) })
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(cp, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(fileOther), 0o600); err != nil {
		t.Fatal(err)
	}
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd != nil || m.fileEdit == nil || !slices.Contains(m.kept, cp) {
		t.Fatalf("held and listed, nothing launched: cmd=%v pending=%v kept=%v", cmd != nil, m.fileEdit, m.kept)
	}
	if !strings.Contains(m.errMsg, "could not be opened") || !strings.Contains(m.errMsg, ErrDrift.Error()) {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
}

// Run never names a kept path that is gone by the time the editor exits,
// whichever path removed it; one still on disk is named.
func TestRunLeavesOutKeptPathsThatAreGone(t *testing.T) {
	dir := t.TempDir()
	there := filepath.Join(dir, "byre-config-there.toml")
	gone := filepath.Join(dir, "byre-config-gone.toml")
	for _, p := range []string{there, gone} {
		if err := os.WriteFile(p, []byte(fileEdited), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := runProgram
	t.Cleanup(func() { runProgram = old })
	for name, runErr := range map[string]error{"quit": nil, "error": errors.New("terminal went away")} {
		t.Run(name, func(t *testing.T) {
			runProgram = func(tm tea.Model) (tea.Model, error) {
				m := tm.(model)
				m.keep(there)
				m.keep(gone)
				if err := os.Remove(gone); err != nil && !errors.Is(err, os.ErrNotExist) {
					t.Fatal(err)
				}
				return m, runErr
			}
			res, _ := Run("t", filepath.Join(dir, "byre.config"), config.Config{}, nil, nil, nil, nil, Inherited{}, nil, nil, TargetProject, nil, nil, hostexec.Roots{}, "")
			if !slices.Equal(res.Kept, []string{there}) {
				t.Fatalf("Kept = %v, want only %s", res.Kept, there)
			}
		})
	}
}

// A copy byre cannot remove is still on disk, so it goes on the recovery
// list instead of vanishing from the report. The temp directory is made
// read-only after the copy is created, so the removal fails.
func TestFileEditUnremovableCopyIsKept(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	m, _ := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	if filepath.Dir(cp) != tmp {
		t.Fatalf("setup: copy made in %s, not TMPDIR", cp)
	}
	if err := os.Chmod(tmp, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(tmp, 0o700) })
	m = closeFileEdit(t, m, nil, nil) // no change: byre removes the copy
	if m.status != fileEditNoChange {
		t.Fatalf("setup: status %q", m.status)
	}
	if !exists(cp) || !slices.Contains(m.kept, cp) {
		t.Fatalf("an unremovable copy must stay listed: exists=%v kept=%v", exists(cp), m.kept)
	}
}

// A copy $EDITOR replaced with a symlink to a missing target is still on
// disk: it is kept and named, never reported as deleted.
func TestFileEditDanglingSymlinkCopyIsKept(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.Remove(cp) })
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), cp); err != nil {
		t.Fatal(err)
	}
	m = closeFileEdit(t, m, nil, nil)
	assertUntouched(t, m, path, fileOrig)
	if !strings.Contains(m.errMsg, fileEditKeptNote+cp) || strings.Contains(m.errMsg, "deleted") {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
	if !exists(cp) || !slices.Contains(m.kept, cp) {
		t.Fatalf("the link must stay on disk and be listed: %v", m.kept)
	}
}

// A held copy replaced with a symlink to a missing target is still on disk:
// it stays held and listed, and is not reported as gone.
func TestFileEditDanglingSymlinkHeldCopyStaysHeld(t *testing.T) {
	m, path := fileEditModel(t, fileOrig, false)
	m = openFileEdit(t, m)
	cp := m.fileEdit.path
	t.Cleanup(func() { os.Remove(cp) })
	m = closeFileEdit(t, m, ptr("base = \n"), nil)
	if err := os.Remove(cp); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), cp); err != nil {
		t.Fatal(err)
	}
	mm, cmd := m.updateForm(tea.KeyMsg{Type: tea.KeyCtrlE})
	m = mm.(model)
	if cmd != nil || m.fileEditOpen {
		t.Fatal("a held copy that cannot be opened must not be handed to $EDITOR")
	}
	if m.fileEdit == nil || m.fileEdit.path != cp || !exists(cp) || !slices.Contains(m.kept, cp) {
		t.Fatalf("still held, on disk and listed: pending=%v kept=%v", m.fileEdit, m.kept)
	}
	if !strings.Contains(m.errMsg, "could not be opened") || strings.Contains(m.errMsg, "is gone") {
		t.Fatalf("errMsg = %q", m.errMsg)
	}
	assertUntouched(t, m, path, fileOrig)
}
