package configui

// The Env screen's credential workflow: the seam onto byre's ONE credential
// write path, the per-file passphrase modal (modeCredPass), the rekey modal
// (modeCredRekey), and the commit that turns a masked Value into an
// encrypted row.
//
// Two things about this screen are unlike every other field here.
//
// The form's ^s encrypts and writes through the same path as `credentials set`:
// compare-and-swap, the file's own lock, and (on a file's first credential)
// the identity landing in the same generation as the row it opens. Accepting
// the multiline editor's draft does NOT invoke that path.
//
// The single-line VALUE is masked. The explicit in-memory multiline editor
// shows only the replacement draft, after a visibility warning. No value is
// shown in the row (the ciphertext elides), a status line or an error. An existing row
// opens with an empty Value field meaning "unchanged": the stored value is not
// readable from here at all -- this file's identity is passphrase-wrapped, and
// the editor holds no passphrase.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/packages"
)

// CredentialAdmin is the editor's route to the credential write path: the same
// target resolution, write-target disclosure and compare-and-swap that `byre
// credentials set` and `byre credentials rekey` use, over the very file this
// editor has open.
//
// Every production editor has one. nil means the model cannot write
// credentials (see canWriteCredentials), and the Source picker then omits the
// credential kinds rather than offering an option that could only refuse.
type CredentialAdmin interface {
	// Disclosure is the cross-project warning the form shows BEFORE a value is
	// accepted, empty for a file that reaches one project only. Layer changes
	// propagate live (ADR 0035), so a user typing a production key into a
	// shared layer has to know that while they can still stop.
	Disclosure() string
	// File is the cascade label of the file this admin writes ("project",
	// "layer:acme", "default") -- what a repair message passes to
	// config.CredentialRepair so the verb it names targets this file.
	File() string
	// HasIdentity reports whether the file already carries a [credentials]
	// block. False means the next Set MINTS one and needs a passphrase, and
	// that Rekey has nothing to wrap — the Env screen hides the rekey
	// surface rather than offering one that can only refuse.
	HasIdentity() (bool, error)
	// Set applies one accept to the file: encrypt the value, write its row,
	// remove the rows the accept replaces, and (on a file's first credential)
	// mint the identity that opens them -- all in ONE compare-and-swap
	// mutation, held to the write's Base: a file that no longer matches it
	// is refused, never written.
	Set(CredentialWrite) (CredentialResult, error)
	// Rekey re-wraps this file's identity under a new passphrase. The
	// identity itself does not rotate, so every value row stays
	// byte-identical. Held to base exactly as Set is. The returned File is
	// the bytes as written, under the lock — the editor's new save
	// baseline, for the same reason Set returns them.
	Rekey(current, newPw string, base CredentialBase) (CredentialResult, error)

	// Unlock reads how this file unlocks today: whether it carries a
	// [credentials] block, the SSH unlock key it names, or why its
	// unlock_key is not a usable key. What the file SAYS -- the note is not
	// checked until an unlock.
	Unlock() (UnlockState, error)
	// UnlockDisclosure is the warning a layer or the global file carries
	// when how it unlocks changes: every credential in it, for every
	// project it reaches. Empty for a project config.
	UnlockDisclosure() string
	// UnlockKeyAbove is the SSH unlock key a new identity here is offered:
	// the nearest file ABOVE this one that names one, and that file's name.
	// A key named only in this file is never offered.
	UnlockKeyAbove() (key credentials.UnlockKey, from string, ok bool)
	// ProbeAgent connects to the SSH agent and lists its keys, within the
	// connect bound: nil means an agent answered. Called off the update
	// loop.
	ProbeAgent() error
	// CheckUnlockKey asks the agent to sign twice with key and checks the
	// two match and verify. Called off the update loop; ctx ending closes
	// the agent connection, so an in-flight request returns at once and
	// its answer is never read. Writes nothing.
	CheckUnlockKey(ctx context.Context, key credentials.UnlockKey) (CheckedUnlockKey, error)
	// PlanUnlockKey is the check plus the search for this file's current
	// passphrase that `unlock-key set` makes, against the editor's
	// baseline. Off the update loop and cancelled through ctx, as
	// CheckUnlockKey is. Writes nothing.
	PlanUnlockKey(ctx context.Context, key credentials.UnlockKey, base CredentialBase) (UnlockKeyPlan, error)
	// SetUnlockKey is the plan's write: the identity re-wrapped under the
	// key's passphrase and unlock_key written, in one compare-and-swap held
	// to base. current is the typed passphrase a plan that NeedsCurrent
	// asks for, "" otherwise.
	SetUnlockKey(plan UnlockKeyPlan, current string, base CredentialBase) (CredentialResult, error)
	// UnsetUnlockKey removes unlock_key, held to base. The passphrase is
	// unchanged.
	UnsetUnlockKey(base CredentialBase) (CredentialResult, error)
	// RekeyCurrent asks the agent for this file's current passphrase, from
	// the SSH unlock key the file names, checked to open the file. Off the
	// update loop and cancelled through ctx. nil with no error means the
	// agent could not give one (the key is not held, it refused, the note
	// is stale) and the typed field is the way; notes say why. An error --
	// a timeout, a cancel, a damaged identity -- ends the rekey.
	RekeyCurrent(ctx context.Context, base CredentialBase) (current CheckedUnlockKey, notes []string, err error)
	// RekeyWithKey is Rekey with the current passphrase RekeyCurrent found.
	RekeyWithKey(current CheckedUnlockKey, newPw string, base CredentialBase) (CredentialResult, error)
}

// UnlockState is how one file unlocks, as the file says it.
type UnlockState struct {
	Block  bool                  // the file carries a [credentials] block
	Key    credentials.UnlockKey // the SSH unlock key it names, when HasKey
	HasKey bool
	// Diagnostic is a present unlock_key that is not a usable key, with its
	// repair; "" otherwise.
	Diagnostic string
}

// CheckedUnlockKey is an SSH unlock key the agent has just signed with,
// twice and the same way. It carries the passphrase that signature
// produced, which nothing here can read: a write hands it back to the seam
// that made it, so the passphrase reaches no field the editor renders.
type CheckedUnlockKey interface {
	Fingerprint() string
	// Comment is the agent's comment for the key, already bounded and
	// terminal-escaped; "" when there is none.
	Comment() string
}

// UnlockKeyPlan is a checked key plus what `unlock-key set` found about
// the file's current passphrase.
type UnlockKeyPlan interface {
	CheckedUnlockKey
	// InForce: the file already unlocks with this key and names it.
	InForce() bool
	// NeedsCurrent: byre could not open the file without asking, so the
	// write needs its current passphrase typed.
	NeedsCurrent() bool
	// Notes are what the search found on the way (a stale note, a key the
	// agent does not hold), already escaped.
	Notes() []string
	// Replaced is the fingerprint of a different key this write replaces.
	Replaced() string
}

// CredentialBase is the file as the editor last knew it: its drift baseline
// (saveBase/saveBaseErr). A credential write compares the file against THIS,
// not against a fresh read. The editor adopts the bytes a credential write
// returns as its new baseline without loading them into its working rows, so
// a write based on a fresh read would make any change another writer landed
// since part of the baseline, and the next ordinary ^s would pass the drift
// check and remove that change.
type CredentialBase struct {
	Raw []byte
	Err error // the baseline read's error; fs.ErrNotExist = the file did not exist
}

// CredentialWrite is one accept's WHOLE change to the file: the value to
// encrypt, and the rows that leave with it.
//
// They travel together because they have to land together. The editor's buffer
// applies the accept's other row surgery immediately -- an [env] literal being
// converted disappears from the screen, a renamed row is replaced -- and that
// surgery only reaches disk at ^s. Splitting them put a quit-without-^s between
// the two: the file kept BOTH rows, and the [env] literal still won the cascade
// (ADR 0026), so the next develop delivered the old plaintext while the status
// said the credential was set.
type CredentialWrite struct {
	Key   string
	Kind  credentials.Kind
	Value []byte
	// Passphrase wraps the identity this write mints on a file's FIRST
	// credential, and is unused on every later one (values encrypt to the
	// file's cleartext recipient).
	Passphrase string
	// UnlockKey is the other choice on a file's first credential: the
	// identity is minted under the passphrase this checked key produced,
	// and the file names the key. Its own field and never Passphrase: a
	// non-empty Passphrase is how the write path knows one was chosen.
	UnlockKey CheckedUnlockKey
	// RemoveEnv is the [env] literal this row converts FROM, empty when the
	// accept converts nothing. The literal must go in the same write: while it
	// is there it takes the key out of env_from_host entirely.
	RemoveEnv string
	// RemoveEnvFromHost is the env_from_host row this write REPLACES under a
	// different key -- an ordinary source re-authored as a credential and
	// renamed in one edit. Empty when the key is unchanged (a row that is
	// ALREADY a credential cannot be renamed at all: the payload is stamped
	// with its key).
	RemoveEnvFromHost string
	// Base is the editor's drift baseline the write is held to.
	Base CredentialBase
}

// CredentialResult is what one write left behind.
type CredentialResult struct {
	// Row is the row source that landed, for the editor's working state.
	Row string
	// File is the file's bytes AS WRITTEN, captured under the lock that wrote
	// them. It is the editor's new save baseline: re-reading the file after
	// the lock releases would take whatever a concurrent writer landed in the
	// window as this session's baseline, and the next ^s would then see no
	// drift and reconcile over a change it never held.
	File []byte
}

// pendingCredential is a value the form has accepted and not yet written: the
// passphrase modal sits between the two on a file's first credential. The
// plaintext stays in memory (also in the form's retry draft), never in a field
// the view renders once the modal is up, a status line, or an error.
type pendingCredential struct {
	key   string
	kind  credentials.Kind
	value []byte
	// idx is the env_from_host row this replaces (-1 = a new row), and envIdx
	// the [env] literal the row is converting FROM (-1 = none). Both are
	// applied only after the write lands, so a refused write leaves the
	// working state exactly as the user left it.
	idx    int
	envIdx int
}

const credentialInputNote = "Use bracketed paste. Enter never saves."

// canWriteCredentials reports whether this editor has a credential write path.
// Every production editor (project, layer, --global) is handed one; models
// built without a CredentialAdmin -- test fixtures for screens unrelated to
// credentials -- offer no credential kinds and refuse credential rows rather
// than reach a nil admin.
func (m model) canWriteCredentials() bool { return m.creds != nil }

// credentialBase is the drift baseline every credential write is held to.
func (m model) credentialBase() CredentialBase {
	return CredentialBase{Raw: m.saveBase, Err: m.saveBaseErr}
}

// credentialFile is the cascade label of the file this editor writes
// credentials to, "" when it has no credential write path.
func (m model) credentialFile() string {
	if m.creds == nil {
		return ""
	}
	return m.creds.File()
}

// credentialDisclosure is the write path's disclosure, or nothing when this
// editor has none.
func (m model) credentialDisclosure() string {
	if m.creds == nil {
		return ""
	}
	return m.creds.Disclosure()
}

// credentialNoAdminNote is the refusal a model without a CredentialAdmin
// gives a credential row (see canWriteCredentials).
const credentialNoAdminNote = "this editor has no credential write path"

// validateCredentialKey holds key to the credential-key rules, with the
// remedy that fits whether this file already has a credential row under it.
func (m model) validateCredentialKey(key string) error {
	return config.ValidateCredentialSetKey(m.credentialFile(), key, slices.ContainsFunc(m.hostEnv, func(it kvItem) bool {
		return it.Key == key && config.IsCredentialSource(it.Value)
	}))
}

// commitCredentialRow is the credential arm of commitEnvRow: hold the key to
// the same rules a save would, decide what an empty Value means for this row,
// and either write it or open the passphrase modal that must precede the first
// write to this file. orig is the pre-commit model every refusal returns.
func (m model) commitCredentialRow(orig model, key string, moving bool) model {
	// Every caller offers this arm only to an editor with a write path, but
	// the write below goes through m.creds, so the seam itself refuses
	// rather than trusting each caller to have checked.
	if !m.canWriteCredentials() {
		orig.itemErr = key + " is a credential — " + credentialNoAdminNote
		return orig
	}
	// The key rules ValidateLayer would apply, applied BEFORE the write rather
	// than after it: the credential path writes on accept, so a save-time
	// check would find the row already on disk. The reserved-key rule is the
	// extra one a credential carries (config.ValidateCredentialKey).
	if err := config.ValidateEnvFromHostKey(key); err != nil {
		orig.itemErr = err.Error()
		return orig
	}
	if err := m.validateCredentialKey(key); err != nil {
		orig.itemErr = err.Error()
		return orig
	}

	// The row being edited, when it is a credential this file already holds.
	var was string
	if m.itemHostEnv && m.editIndex >= 0 {
		was = m.hostEnv[m.editIndex].Value
	}
	if config.IsCredentialSource(was) {
		if key != m.hostEnv[m.editIndex].Key {
			// The payload is stamped with the key it was set for, so a renamed
			// row would decrypt to a mismatch refusal at the next develop.
			// Re-encrypting under the new name is a set; there is no rename.
			orig.itemErr = "a credential's value is bound to its key — delete this row and add the value under the new key"
			return orig
		}
	}

	value := []byte(m.inputs[1].Value())
	if m.credMultiline {
		value = []byte(m.credDraft)
	}
	if len(value) == 0 {
		return m.commitCredentialUnchanged(orig, was)
	}

	p := pendingCredential{key: key, kind: credentialKind(m.itemMode2), value: value, idx: -1, envIdx: -1}
	switch {
	case moving:
		// Converting an [env] literal: the literal leaves the buffer, the
		// credential row joins env_from_host. Applied after the write.
		p.envIdx = m.editIndex
	case m.itemHostEnv && m.editIndex >= 0:
		p.idx = m.editIndex
	}

	has, err := m.creds.HasIdentity()
	if err != nil {
		orig.itemErr = err.Error()
		return orig
	}
	if !has {
		// A file's FIRST credential mints its identity, and the passphrase
		// that wraps it is a decision, not a form field: the modal explains
		// what it opens and what forgetting it costs.
		m.credPending = &p
		return m.openCredPass()
	}
	return m.writeCredential(p, "")
}

// commitCredentialUnchanged answers an empty Value box. On the row that
// already holds a credential that means "keep it" -- the stored value is not
// readable here, so requiring it to be retyped would be asking for a secret
// the editor could not have shown. Anywhere else an empty value is nothing to
// encrypt.
func (m model) commitCredentialUnchanged(orig model, was string) model {
	if !config.IsCredentialSource(was) {
		orig.itemErr = "a credential needs a value — type it (input hidden), or pick another source"
		return orig
	}
	if credKindSel(was) != m.itemMode2 {
		// env->file (or back) re-encrypts: the payload is stamped with the
		// kind it was set for, and this editor cannot read the old value to
		// re-stamp it.
		orig.itemErr = "changing a credential's kind re-encrypts its value — type the value again"
		return orig
	}
	orig.itemErr = ""
	orig.mode = modeList
	orig.status = orig.hostEnv[orig.editIndex].Key + " — value unchanged (nothing was written)"
	return orig
}

// writeCredential runs the write and folds the result into the working state.
// The accept's WHOLE change is on disk when this returns -- the row, and the
// rows it replaces -- so the working state takes the ciphertext too (a later ^s
// writes the same value back, unchanged, instead of reconciling it away) and
// the buffer surgery below only mirrors what the file already says.
func (m model) writeCredential(p pendingCredential, passphrase string) model {
	return m.writeCredentialWith(p, passphrase, nil)
}

// writeCredentialWith is writeCredential with the first-credential modal's
// other choice: unlock, when non-nil, is the checked SSH unlock key the
// identity this write mints is locked to.
func (m model) writeCredentialWith(p pendingCredential, passphrase string, unlock CheckedUnlockKey) model {
	w := CredentialWrite{Key: p.key, Kind: p.kind, Value: p.value, Passphrase: passphrase, UnlockKey: unlock, Base: m.credentialBase()}
	if p.envIdx >= 0 {
		w.RemoveEnv = m.env[p.envIdx].Key
	}
	if p.idx >= 0 && m.hostEnv[p.idx].Key != p.key {
		// The row being re-authored moved key: on disk that is a removal plus
		// an add, or the old row outlives the edit that replaced it.
		w.RemoveEnvFromHost = m.hostEnv[p.idx].Key
	}
	res, err := m.creds.Set(w)
	if err != nil {
		// The refusal is the write path's own -- a value over its kind's cap,
		// a NUL in an env value, a file that moved since this editor's
		// baseline. saveBase is left as it was, so after a moved-file refusal
		// an ordinary ^s still sees the drift.
		// It names the rule and the offending size; it never carries the value.
		// The pending value dies with the attempt: the form is where a retry
		// re-reads it, and this field is meant to hold a plaintext only while a
		// modal is the reason the editor is elsewhere.
		m.credPending = nil
		m.itemErr = err.Error()
		m.mode = modeItem
		return m
	}
	clean := !m.dirty()
	if p.envIdx >= 0 {
		m.env = append(append([]kvItem{}, m.env[:p.envIdx]...), m.env[p.envIdx+1:]...)
	}
	m.hostEnv = putAt(m.hostEnv, p.idx, kvItem{Key: p.key, Value: res.Row})
	// The file just changed, by this editor's own hand: re-baseline, or the
	// next ^s sees another session's write where its own is (drift, and the
	// overwrite prompt with it). The bytes come from the write itself, taken
	// under its lock -- a read from here would happen after the lock released,
	// and a concurrent writer's bytes would become this session's baseline
	// without ever being in its buffer.
	m.saveBase, m.saveBaseErr = res.File, nil
	// A successful Set always leaves the file with an identity (minted or
	// already there), so the Env list's rekey surface can appear without
	// another probe.
	m.credHasIdentity = true
	// The standing row follows the write: a first credential locked to a
	// key names it from here on.
	if st, err := m.creds.Unlock(); err == nil {
		m.credUnlock = st
	} else {
		m.credUnlock = UnlockState{Block: true}
	}
	if clean {
		// A buffer that was clean stays clean: the one change it just took is
		// already on disk, WHOLE (the row and the rows it replaced), and a
		// dirty-quit confirm over it would be a lie. A buffer that was already
		// dirty stays dirty -- its OTHER edits are still unsaved.
		m.savedSig = m.sig()
	}
	// The plaintext leaves the model with the form: the value input is not
	// re-rendered after this, and holding it would keep a secret alive in a
	// screen the user has left.
	m.inputs[1].SetValue("")
	m.clearCredentialDraft()
	m.credPending = nil
	m.itemErr = ""
	m.errMsg = ""
	m.mode = modeList
	m.status = p.key + " — credential set in " + packages.DisplayPath(m.filePath) + "; applies at the next develop"
	return m
}

// credentialEndNoBreakNote is the form's end-line warning, one of the notes
// the item view paints in rainbow rather than dim (rainbowNote).
const credentialEndNoBreakNote = "⚠ " + credentialEndNoBreak + " Open ^e and press Enter at the end."

// credentialCRFormRemedy completes the form's CR warning, the other rainbow
// note. Its count varies, so rainbowNote matches the shared text after it.
const credentialCRFormRemedy = " Open ^e and press ^t."

// rainbowNote reports whether an item note is one of the loud ones whose
// failure would otherwise stay silent until the value is used.
func rainbowNote(note string) bool {
	return note == credentialEndNoBreakNote || strings.HasSuffix(note, credentialCRsNeedLF+credentialCRFormRemedy)
}

// envItemNotes is the Env item editor's guidance. The ordinary schemes explain
// themselves through the picker and the placeholder (hostEnvArgHint); a
// credential carries consequences a placeholder cannot hold — where the write
// lands, that ^s writes it now, what an empty box means, and the caps its
// kind enforces — so the form states them BEFORE a value is typed, the way the
// CLI prints them before it prompts.
func (m model) envItemNotes() []string {
	editingCredential := m.itemHostEnv && m.editIndex >= 0 &&
		m.editIndex < len(m.hostEnv) && config.IsCredentialSource(m.hostEnv[m.editIndex].Value)
	if !isCredentialScheme(m.itemMode) {
		if editingCredential {
			return []string{"⚠ " + credentialUnsetNote}
		}
		return nil
	}
	var notes []string
	// The CR and end-line warnings lead because the clip takes notes from
	// the bottom: at the editor's minimum size (60x17), after a disclosure
	// they would fall off screen, and no screen after this form repeats them
	// before ^s saves.
	if m.credMultiline && strings.ContainsRune(m.credDraft, '\r') {
		notes = append(notes, credentialCRWarning(m.credDraft)+credentialCRFormRemedy)
	}
	if m.credMultiline && endsInBareEndLine(m.credDraft) {
		notes = append(notes, credentialEndNoBreakNote)
	}
	if d := m.credentialDisclosure(); d != "" {
		notes = append(notes, "⚠ "+d)
	}
	if !m.credMultiline && m.credInputWarning == "" {
		notes = append(notes, credentialInputNote)
	}
	switch {
	case m.credProbeErr != "":
		notes = append(notes, "⚠ "+m.credProbeErr)
	case !m.credHasIdentity && m.orphanCredentialRows() > 0:
		// Same falsehood the modal refuses to tell, one screen earlier: rows
		// are listed and the file has no identity for them.
		notes = append(notes, "⚠ this file's credential rows have no identity — ^s asks for a new passphrase, which will not open them")
	case !m.credHasIdentity:
		notes = append(notes, "this file has no credentials yet — ^s asks for a new passphrase")
	}
	if editingCredential {
		notes = append(notes, "Stored value stays hidden — empty keeps it, new text replaces it.")
	}
	return append(notes, credentialKindNote(m.itemMode2))
}

// credentialKindNote is what a kind delivers and the cap it carries — the
// rules the write path enforces (credentials.ValidateValue), stated where the
// value is typed instead of first in a refusal.
func credentialKindNote(sel int) string {
	if sel == credKindFile {
		return fmt.Sprintf("Delivered as a tmpfs file path; up to %d KiB.", credentials.MaxValue>>10)
	}
	return fmt.Sprintf("Up to %d KiB; no NUL bytes.", credentials.MaxEnvValue>>10)
}

// canRekey reports whether the Env list should offer the rekey surface: a
// write path AND a file that already carries an identity. Absent either, the
// binding and its help are gone rather than present-and-refusing — a file
// with no identity has nothing to wrap, and --global has no write path.
func (m model) canRekey() bool {
	return m.listField == fEnv && m.canWriteCredentials() && m.credHasIdentity
}

// probeCredentialIdentity asks, once per opening of the Env list or item
// editor, whether this file already has an identity — the answer the notes
// and the rekey surface need. Once per OPEN and not per frame: the honest
// answer costs a file read and a parse, and the decision that matters (does
// this write mint an identity) is taken again, freshly, at accept.
func (m *model) probeCredentialIdentity() {
	m.credHasIdentity, m.credProbeErr, m.credUnlock = false, "", UnlockState{}
	if !m.canWriteCredentials() {
		return
	}
	st, err := m.creds.Unlock()
	if err != nil {
		m.credProbeErr = err.Error()
		return
	}
	m.credHasIdentity, m.credUnlock = st.Block, st
}

// orphanCredentialRows counts the credential rows this file carries that
// NOTHING here can open: asked only where the file has no [credentials] block,
// which makes every such row an orphan (its identity was deleted, or the row
// was copied out of the file that owned it). The count comes from the buffer
// because the buffer is what the screen shows — a modal claiming "no
// credentials yet" over a list of them is the falsehood this closes.
func (m model) orphanCredentialRows() int {
	n := 0
	for _, kv := range m.hostEnv {
		if config.IsCredentialSource(kv.Value) {
			n++
		}
	}
	return n
}

// credentialUnsetNote is what leaving a credential kind does, said at the
// moment it is chosen: the row's ciphertext is the only copy of that value.
const credentialUnsetNote = "this replaces the credential — the ciphertext goes with the row, and no copy is kept"

// ---- the passphrase modal (modeCredPass) -----------------------------------

// openCredPass arms the modal with two fresh masked inputs.
func (m model) openCredPass() model {
	for i := range m.credPassInputs {
		in := textinput.New()
		in.EchoMode = textinput.EchoPassword
		in.EchoCharacter = '•'
		in.Prompt = ""
		m.credPassInputs[i] = in
	}
	m.credPassFocus = 0
	m.credPassErr = ""
	m.credPassDone = ""
	key := textinput.New()
	key.Prompt = ""
	key.Placeholder = "ssh-ed25519 AAAA… (paste what `ssh-add -L` prints)"
	key.CharLimit = 8192
	key.Width = keyInputWidth(m.width, "SSH public key: ")
	m.credPassKeyInput = key
	// The offer: a key a file ABOVE this one names is pre-selected, so
	// Enter on the choice row accepts it. Without one the modal opens on
	// the passphrase, with focus where typing goes, as it always has.
	m.credPassAbove, m.credPassUseKey, m.credPassOnChoice = nil, false, false
	if k, from, ok := m.creds.UnlockKeyAbove(); ok {
		m.credPassAbove = &offeredUnlockKey{key: k, from: from}
		m.credPassUseKey, m.credPassOnChoice = true, true
		m.credPassKeyInput.SetValue(k.String())
	} else {
		m.credPassInputs[0].Focus()
	}
	m.mode = modeCredPass
	m.status = ""
	m.errMsg = ""
	return m
}

// clearCredPass empties every input the modal holds a secret or a key in.
func (m *model) clearCredPass() {
	m.credPassInputs[0].SetValue("")
	m.credPassInputs[1].SetValue("")
	m.credPassKeyInput.SetValue("")
}

func (m model) updateCredPass(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.credPassDone != "" {
		// The write has landed; the instruction stays until a key says it
		// was read.
		m.credPassDone = ""
		m.mode = modeList
		return m, nil
	}
	if m.agent != nil {
		// The one thing a wait answers to is its cancel. The modal stays:
		// a typed passphrase is still a way forward.
		switch msg.String() {
		case "esc", "ctrl+q", "ctrl+c":
			m.cancelAgent()
			m.credPassErr = UnlockCancelledNote
		}
		return m, nil
	}
	switch msg.String() {
	case "esc", "ctrl+q", "ctrl+c":
		// Back to the form with the value still in its (masked) input and
		// nothing written: no identity, no row, no file touched.
		m.credPending = nil
		m.clearCredPass()
		m.mode = modeItem
		m.itemErr = "nothing was written — a credential needs this file's passphrase"
		return m, nil
	case "tab", "down":
		return m.focusCredPassStop((m.credPassStop() + 1) % m.credPassStops()), nil
	case "shift+tab", "up":
		return m.focusCredPassStop((m.credPassStop() + m.credPassStops() - 1) % m.credPassStops()), nil
	case "left", "right", " ":
		if m.credPassOnChoice {
			m.credPassUseKey = !m.credPassUseKey
			m.credPassErr = ""
			return m, nil
		}
	case "ctrl+s":
		// ^s saves everywhere else in this editor; here it would write the
		// file underneath an open decision. Say that instead of swallowing
		// the keystroke.
		m.credPassErr = "finish this passphrase, or esc to cancel it — ^s saves the rest of the screen after that"
		return m, nil
	case "enter":
		if m.credPassUseKey {
			return m.submitCredPassKey()
		}
		if m.credPassOnChoice {
			return m.focusCredPassStop(1), nil
		}
		if m.credPassFocus == 0 {
			return m.focusCredPass(1), nil
		}
		pw := m.credPassInputs[0].Value()
		if pw == "" {
			m.credPassErr = credentials.EmptyPassphraseWorthless
			return m, nil
		}
		if pw != m.credPassInputs[1].Value() {
			m.credPassErr = "passphrases do not match"
			return m, nil
		}
		if m.credPending == nil {
			// Nothing to write; the modal is only ever opened with a value in
			// hand, so this is a shape, not a path a user reaches.
			m.mode = modeItem
			m.itemErr = "no credential value is waiting to be written"
			return m, nil
		}
		p := *m.credPending
		m.clearCredPass()
		return m.writeCredential(p, pw), nil
	}
	in := m.credPassFocused()
	if in == nil {
		return m, nil
	}
	var cmd tea.Cmd
	*in, cmd = in.Update(msg)
	return m, cmd
}

func (m model) focusCredPass(i int) model {
	m.credPassInputs[m.credPassFocus].Blur()
	m.credPassFocus = i
	m.credPassInputs[i].Focus()
	return m
}

func (m model) viewCredPass() string {
	if m.credPassDone != "" {
		return m.viewCredPassDone()
	}
	var b strings.Builder
	b.WriteString(focusStyle.Render("Choose this file's credentials passphrase") + "\n\n")
	if n := m.orphanCredentialRows(); n > 0 {
		// NOT "holds no credentials yet": the screen behind this modal lists
		// those rows. They are orphans — the identity that opened them is gone
		// — and the passphrase being chosen here does not bring them back.
		for _, l := range wrapLine("⚠ "+credentials.OrphanRowsWarning(n, config.CredentialRepair(m.credentialFile(), "unset KEY")), m.width) {
			b.WriteString(warnStyle.Render(l) + "\n")
		}
		b.WriteString("\n")
	} else {
		b.WriteString("This file holds no credentials yet.\n\n")
	}
	b.WriteString("The passphrase you choose here wraps the key that opens every\n" +
		"credential in THIS file, and byre asks for it when a box that needs\n" +
		"one launches.\n\n" +
		"There is no recovery: a forgotten passphrase means unsetting each row\n" +
		"and setting its value again.\n\n")
	if d := m.credentialDisclosure(); d != "" {
		b.WriteString(warnStyle.Render("⚠ "+d) + "\n\n")
	}
	b.WriteString(m.viewCredPassChoice())
	if m.credPassUseKey {
		for _, l := range wrapTo("⚠ "+credentials.DedicatedKeySentence, m.width) {
			b.WriteString(warnStyle.Render(l) + "\n")
		}
		if d := m.creds.UnlockDisclosure(); d != "" {
			for _, l := range wrapTo("⚠ "+packages.EscapeTerminal(d), m.width) {
				b.WriteString(warnStyle.Render(l) + "\n")
			}
		}
		if a := m.credPassAbove; a != nil {
			for _, l := range wrapTo("  offered: SSH key "+a.key.Fingerprint()+" from "+packages.EscapeTerminal(a.from), m.width) {
				b.WriteString(dimStyle.Render(l) + "\n")
			}
		}
		cursor := "  "
		if !m.credPassOnChoice {
			cursor = cursorStyle.Render("▸ ")
		}
		b.WriteString(cursor + "SSH public key: " + m.credPassKeyInput.View() + "\n")
	} else {
		labels := [2]string{"New passphrase", "Confirm"}
		for i, in := range m.credPassInputs {
			cursor := "  "
			if !m.credPassOnChoice && m.credPassFocus == i {
				cursor = cursorStyle.Render("▸ ")
			}
			b.WriteString(cursor + labels[i] + ": " + in.View() + "\n")
		}
	}
	if m.agent != nil {
		b.WriteString("\n")
		for _, l := range wrapTo(agentWaitingLine(m.agent.key), m.width) {
			b.WriteString(warnStyle.Render(l) + "\n")
		}
	}
	if m.credPassErr != "" {
		b.WriteString("\n" + m.errLine(m.credPassErr) + "\n")
	}
	if m.credPassUseKey {
		b.WriteString("\n" + helpLine("←/→", "choose", "tab", "next", "enter", "check key + write", "esc", "cancel (nothing written)"))
	} else {
		b.WriteString("\n" + helpLine("←/→", "choose", "tab", "next", "enter", "create + write", "esc", "cancel (nothing written)"))
	}
	return b.String()
}

// viewCredPassChoice is the modal's choice row: a typed passphrase, or an
// SSH unlock key.
func (m model) viewCredPassChoice() string {
	opt := func(on bool, s string) string {
		if on {
			return focusStyle.Render("[" + s + "]")
		}
		return dimStyle.Render(" " + s + " ")
	}
	line := "Unlock with: " + opt(!m.credPassUseKey, "a passphrase") + " " + opt(m.credPassUseKey, "an SSH key")
	return cursorLine(m.credPassOnChoice, line) + "\n\n"
}

// viewCredPassDone is what the modal shows after a write that locked the
// file to a key: the one thing to do next.
func (m model) viewCredPassDone() string {
	var b strings.Builder
	b.WriteString(focusStyle.Render("Credential set") + "\n\n")
	if m.status != "" {
		for _, l := range wrapTo(packages.EscapeTerminal(m.status), m.width) {
			b.WriteString(l + "\n")
		}
		b.WriteString("\n")
	}
	for _, l := range wrapTo(m.credPassDone, m.width) {
		b.WriteString(warnStyle.Render(l) + "\n")
	}
	b.WriteString("\n" + helpLine("enter", "back to the list"))
	return b.String()
}

// ---- the rekey modal (modeCredRekey) ---------------------------------------

// openCredRekey arms the modal with three fresh masked inputs: current
// passphrase, new, confirm. Separate from the mint modal — different
// inputs, different stakes.
func (m model) openCredRekey() model {
	for i := range m.credRekeyInputs {
		in := textinput.New()
		in.EchoMode = textinput.EchoPassword
		in.EchoCharacter = '•'
		in.Prompt = ""
		m.credRekeyInputs[i] = in
	}
	m.credRekeyInputs[0].Focus()
	m.credRekeyFocus = 0
	m.credRekeyErr = ""
	m.credRekeyCurrent, m.credRekeyNotes = nil, nil
	m.mode = modeCredRekey
	m.status = ""
	m.errMsg = ""
	return m
}

// startCredRekey opens the modal and, on a file that names an SSH unlock
// key, asks the agent for the current passphrase first, as `credentials
// rekey` does: the user of a key-locked file does not know a passphrase to
// type. Off the update loop, with esc as its cancel; the typed field is
// the fallback when the agent cannot give one.
func (m model) startCredRekey() (tea.Model, tea.Cmd) {
	m = m.openCredRekey()
	if m.creds == nil || !m.credUnlock.HasKey {
		return m, nil
	}
	m.credRekeyInputs[0].Blur()
	return m.startAgent(agentForRekey, m.credUnlock.Key)
}

// onRekeyCurrent is the agent's answer to the rekey modal: a current
// passphrase that opens the file, the reasons it has none (the typed field
// then), or an error that ends the rekey with nothing written.
func (m model) onRekeyCurrent(msg agentDoneMsg) model {
	if msg.err != nil {
		m.clearCredRekeyInputs()
		m.mode = modeList
		m.status = msg.err.Error()
		return m
	}
	m.credRekeyNotes = msg.notes
	if msg.checked != nil {
		m.credRekeyCurrent = msg.checked
		return m.focusCredRekey(1)
	}
	return m.focusCredRekey(0)
}

// credRekeyFirst is the first field the user fills: the new passphrase
// when the agent supplied the current one.
func (m model) credRekeyFirst() int {
	if m.credRekeyCurrent != nil {
		return 1
	}
	return 0
}

func (m model) updateCredRekey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.agent != nil {
		// The one thing a wait answers to is its cancel, and a cancel ends
		// the rekey: nothing written, and no answer taken later.
		switch msg.String() {
		case "esc", "ctrl+q", "ctrl+c":
			m.cancelAgent()
			m.clearCredRekeyInputs()
			m.mode = modeList
			m.status = UnlockCancelledNote + " — the passphrase is unchanged"
		}
		return m, nil
	}
	first := m.credRekeyFirst()
	n := 3 - first
	switch msg.String() {
	case "esc", "ctrl+q", "ctrl+c":
		// Back to the list with nothing written and no passphrase retained.
		m.clearCredRekeyInputs()
		m.credRekeyCurrent = nil
		m.mode = modeList
		m.status = "nothing was written — the passphrase is unchanged"
		return m, nil
	case "tab", "down":
		return m.focusCredRekey(first + (m.credRekeyFocus-first+1)%n), nil
	case "shift+tab", "up":
		return m.focusCredRekey(first + (m.credRekeyFocus-first+n-1)%n), nil
	case "ctrl+s":
		// ^s saves everywhere else in this editor; here it would write the
		// file underneath an open decision. Say that instead of swallowing
		// the keystroke.
		m.credRekeyErr = "finish this passphrase, or esc to cancel it — ^s saves the rest of the screen after that"
		return m, nil
	case "enter":
		if m.credRekeyFocus < 2 {
			return m.focusCredRekey(m.credRekeyFocus + 1), nil
		}
		current := m.credRekeyInputs[0].Value()
		newPw := m.credRekeyInputs[1].Value()
		if newPw == "" {
			m.credRekeyErr = credentials.EmptyPassphraseWorthless
			return m, nil
		}
		if newPw != m.credRekeyInputs[2].Value() {
			m.credRekeyErr = "passphrases do not match"
			return m, nil
		}
		return m.writeRekey(current, newPw), nil
	}
	var cmd tea.Cmd
	m.credRekeyInputs[m.credRekeyFocus], cmd = m.credRekeyInputs[m.credRekeyFocus].Update(msg)
	return m, cmd
}

func (m model) focusCredRekey(i int) model {
	m.credRekeyInputs[m.credRekeyFocus].Blur()
	m.credRekeyFocus = i
	m.credRekeyInputs[i].Focus()
	return m
}

func (m *model) clearCredRekeyInputs() {
	for i := range m.credRekeyInputs {
		m.credRekeyInputs[i].SetValue("")
	}
}

// writeRekey runs the rekey and folds the result into the working state. A
// refused write (wrong passphrase, a file that moved) leaves the list
// untouched; a successful one re-baselines saveBase from the bytes the
// write itself produced.
func (m model) writeRekey(current, newPw string) model {
	// The passphrases leave the inputs with the attempt: success or
	// refusal, they are not held in a field the view can render.
	m.clearCredRekeyInputs()
	hadKey := m.credUnlock.HasKey
	var res CredentialResult
	var err error
	if m.credRekeyCurrent != nil {
		res, err = m.creds.RekeyWithKey(m.credRekeyCurrent, newPw, m.credentialBase())
	} else {
		res, err = m.creds.Rekey(current, newPw, m.credentialBase())
	}
	if err != nil {
		// The retry starts over — with the inputs cleared, focus anywhere
		// but the first field would have the user typing a fresh current
		// passphrase into Confirm.
		m.credRekeyErr = err.Error()
		return m.focusCredRekey(m.credRekeyFirst())
	}
	m.credRekeyCurrent, m.credRekeyNotes = nil, nil
	clean := !m.dirty()
	// The file just changed, by this editor's own hand: re-baseline, or
	// the next ^s sees this write as another session's drift. The bytes
	// come from the write itself, taken under its lock.
	m.saveBase, m.saveBaseErr = res.File, nil
	if clean {
		// A buffer that was clean stays clean: the [credentials] block is
		// not part of the buffer's rows, so the sig is unaffected, but the
		// baseline still has to move or the next ^s sees this write as
		// drift.
		m.savedSig = m.sig()
	}
	// A typed new passphrase removed the SSH unlock key in the same write;
	// the standing row says so.
	m.probeCredentialIdentity()
	m.credRekeyErr = ""
	m.errMsg = ""
	m.mode = modeList
	m.status = "passphrase rotated in " + packages.DisplayPath(m.filePath) + "; the old one no longer works"
	if hadKey {
		m.status += ", and byre no longer asks your SSH agent for it (the SSH unlock key is removed)"
	}
	return m
}

func (m model) viewCredRekey() string {
	var b strings.Builder
	b.WriteString(focusStyle.Render("Change this file's credentials passphrase") + "\n\n")
	b.WriteString("This changes the passphrase only. Every credential value row stays\n" +
		"byte-identical — that is what keeps drift honest. The old passphrase\n" +
		"stops working.\n\n" +
		"There is no recovery: a forgotten passphrase means unsetting each row\n" +
		"and setting its value again.\n\n")
	if d := m.credentialDisclosure(); d != "" {
		b.WriteString(warnStyle.Render("⚠ "+d) + "\n\n")
	}
	if m.credUnlock.HasKey {
		for _, l := range wrapTo("This file unlocks with SSH key "+m.credUnlock.Key.Fingerprint()+": byre asks your SSH agent for its current passphrase. A typed new passphrase removes the SSH unlock key.", m.width) {
			b.WriteString(l + "\n")
		}
		for _, n := range m.credRekeyNotes {
			for _, l := range wrapTo(packages.EscapeTerminal(n), m.width) {
				b.WriteString(l + "\n")
			}
		}
		if m.agent == nil && m.credRekeyCurrent == nil {
			// The agent gave nothing; the passphrase it would have
			// produced is what the show command prints.
			for _, l := range wrapTo("Type the current passphrase: `"+m.showCommand()+"` prints it.", m.width) {
				b.WriteString(l + "\n")
			}
		}
		b.WriteString("\n")
	}
	labels := [3]string{"Current passphrase", "New passphrase", "Confirm"}
	for i, in := range m.credRekeyInputs {
		cursor := "  "
		if m.agent == nil && m.credRekeyFocus == i {
			cursor = cursorStyle.Render("▸ ")
		}
		field := in.View()
		if i == 0 {
			switch {
			case m.agent != nil:
				field = dimStyle.Render("asking your SSH agent…")
			case m.credRekeyCurrent != nil:
				field = "from SSH key " + keyNamed(m.credRekeyCurrent)
			}
		}
		for j, l := range wrapTo(labels[i]+": "+field, m.width-2) {
			if j == 0 {
				b.WriteString(cursor + l + "\n")
			} else {
				b.WriteString("    " + l + "\n")
			}
		}
	}
	if m.agent != nil {
		b.WriteString("\n")
		for _, l := range wrapTo(agentWaitingLine(m.agent.key), m.width) {
			b.WriteString(warnStyle.Render(l) + "\n")
		}
	}
	if m.credRekeyErr != "" {
		b.WriteString("\n" + m.errLine(m.credRekeyErr) + "\n")
	}
	b.WriteString("\n" + helpLine("tab", "next", "enter", "rekey", "esc", "cancel (nothing written)"))
	return b.String()
}
