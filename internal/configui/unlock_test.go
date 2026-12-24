package configui

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/crypto/ssh"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
)

// fakeUnlock is the SSH unlock key half of fakeCredAdmin. The agent is
// simulated: a key "produces" the passphrase derivedFor names, so a test can
// open the identity the way a launch would and prove which passphrase the
// write wrapped it under. The real agent, its two signatures and their
// bounds are tested commands-side.
type fakeUnlock struct {
	key   *credentials.UnlockKey // the key the file names
	diag  string                 // a malformed note's diagnostic
	above *offeredUnlockKey      // what UnlockKeyAbove offers
	// agentErr is ProbeAgent's answer, and what a check fails with when set.
	agentErr error
	// wait, when set, is what a check or plan does before answering: a
	// test parks the agent here to press esc while it is "asking".
	wait   func(ctx context.Context)
	setErr error // SetUnlockKey's refusal
	// rekeyErr is RekeyCurrent's ending error (a timeout, a damaged
	// identity).
	rekeyErr error
	// comment is the agent's comment for the key; "" means "me@laptop".
	comment  string
	checks   int
	plans    int
	sets     int
	unsets   int
	setBases []CredentialBase
}

func derivedFor(k credentials.UnlockKey) string { return "derived:" + k.Fingerprint() }

type fakeChecked struct {
	key        credentials.UnlockKey
	passphrase string
	comment    string
}

func (c *fakeChecked) Fingerprint() string { return c.key.Fingerprint() }
func (c *fakeChecked) Comment() string {
	if c.comment == "" {
		return "me@laptop"
	}
	return c.comment
}

type fakePlan struct {
	fakeChecked
	inForce, needsCurrent bool
	notes                 []string
	replaced              string
}

func (p *fakePlan) InForce() bool      { return p.inForce }
func (p *fakePlan) NeedsCurrent() bool { return p.needsCurrent }
func (p *fakePlan) Notes() []string    { return p.notes }
func (p *fakePlan) Replaced() string   { return p.replaced }

func (f *fakeCredAdmin) Unlock() (UnlockState, error) {
	if f.probeErr != nil {
		return UnlockState{}, f.probeErr
	}
	st := UnlockState{Block: f.identity != nil, Diagnostic: f.u.diag}
	if f.u.key != nil {
		st.Key, st.HasKey = *f.u.key, true
	}
	return st, nil
}

func (f *fakeCredAdmin) UnlockDisclosure() string {
	if f.disclosure == "" {
		return ""
	}
	return "this changes how the whole file unlocks"
}

func (f *fakeCredAdmin) UnlockKeyAbove() (credentials.UnlockKey, string, bool) {
	if f.u.above == nil {
		return credentials.UnlockKey{}, "", false
	}
	return f.u.above.key, f.u.above.from, true
}

func (f *fakeCredAdmin) ProbeAgent() error { return f.u.agentErr }

func (f *fakeCredAdmin) CheckUnlockKey(ctx context.Context, key credentials.UnlockKey) (CheckedUnlockKey, error) {
	f.u.checks++
	if f.u.wait != nil {
		f.u.wait(ctx)
	}
	if f.u.agentErr != nil {
		return nil, f.u.agentErr
	}
	return &fakeChecked{key: key, passphrase: derivedFor(key), comment: f.u.comment}, nil
}

func (f *fakeCredAdmin) PlanUnlockKey(ctx context.Context, key credentials.UnlockKey, base CredentialBase) (UnlockKeyPlan, error) {
	f.u.plans++
	if f.u.wait != nil {
		f.u.wait(ctx)
	}
	if f.u.agentErr != nil {
		return nil, f.u.agentErr
	}
	p := &fakePlan{fakeChecked: fakeChecked{key: key, passphrase: derivedFor(key), comment: f.u.comment}}
	if f.u.key != nil && !f.u.key.Equal(key) {
		p.replaced = f.u.key.Fingerprint()
		p.notes = []string{"SSH key " + f.u.key.Fingerprint() + ", which this file names, is not in your agent."}
	}
	if _, err := credentials.UnwrapIdentity(f.identity, p.passphrase); err == nil {
		p.inForce = f.u.key != nil && f.u.key.Equal(key)
	} else {
		p.needsCurrent = true
	}
	return p, nil
}

func (f *fakeCredAdmin) SetUnlockKey(plan UnlockKeyPlan, current string, base CredentialBase) (CredentialResult, error) {
	f.u.setBases = append(f.u.setBases, base)
	if f.u.setErr != nil {
		return CredentialResult{}, f.u.setErr
	}
	p, ok := plan.(*fakePlan)
	if !ok {
		return CredentialResult{}, errors.New("a plan this fake did not make")
	}
	open := p.passphrase
	if p.needsCurrent {
		open = current
	}
	id, err := credentials.UnwrapIdentity(f.identity, open)
	if err != nil {
		return CredentialResult{}, err
	}
	wrapped, err := id.Rewrap(p.passphrase)
	if err != nil {
		return CredentialResult{}, err
	}
	k := p.key
	f.identity, f.passphrase, f.u.key, f.u.diag = wrapped, p.passphrase, &k, ""
	after, err := f.applyRekeyToFile()
	if err != nil {
		return CredentialResult{}, err
	}
	f.u.sets++
	return CredentialResult{File: after}, nil
}

func (f *fakeCredAdmin) RekeyCurrent(ctx context.Context, base CredentialBase) (CheckedUnlockKey, []string, error) {
	if f.u.key == nil {
		return nil, nil, nil
	}
	f.u.checks++
	if f.u.wait != nil {
		f.u.wait(ctx)
	}
	if ctx.Err() != nil {
		return nil, nil, errors.New(UnlockCancelledNote)
	}
	if f.u.rekeyErr != nil {
		return nil, nil, f.u.rekeyErr
	}
	if f.u.agentErr != nil {
		return nil, []string{f.u.agentErr.Error() + " — type the current passphrase instead."}, nil
	}
	pw := derivedFor(*f.u.key)
	if _, err := credentials.UnwrapIdentity(f.identity, pw); err != nil {
		return nil, []string{"the passphrase SSH key " + f.u.key.Fingerprint() + " produces does not open this file"}, nil
	}
	return &fakeChecked{key: *f.u.key, passphrase: pw, comment: f.u.comment}, nil, nil
}

func (f *fakeCredAdmin) RekeyWithKey(current CheckedUnlockKey, newPw string, base CredentialBase) (CredentialResult, error) {
	c, ok := current.(*fakeChecked)
	if !ok {
		return CredentialResult{}, errors.New("a current passphrase this fake did not supply")
	}
	return f.Rekey(c.passphrase, newPw, base)
}

func (f *fakeCredAdmin) UnsetUnlockKey(base CredentialBase) (CredentialResult, error) {
	if f.u.key == nil && f.u.diag == "" {
		return CredentialResult{}, errors.New("names no SSH unlock key — nothing to remove")
	}
	f.u.key, f.u.diag = nil, ""
	after, err := f.applyRekeyToFile()
	if err != nil {
		return CredentialResult{}, err
	}
	f.u.unsets++
	return CredentialResult{File: after}, nil
}

// testUnlockKey is a fixed Ed25519 key, n picking which.
func testUnlockKey(t *testing.T, n byte) credentials.UnlockKey {
	t.Helper()
	seed := bytes.Repeat([]byte{n}, ed25519.SeedSize)
	pub, err := ssh.NewPublicKey(ed25519.NewKeyFromSeed(seed).Public())
	if err != nil {
		t.Fatal(err)
	}
	k, err := credentials.UnlockKeyFrom(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// unlockAdmin is a fake whose file already has an identity under pw.
func unlockAdmin(t *testing.T, pw string) *fakeCredAdmin {
	t.Helper()
	admin := newFakeCredAdmin()
	admin.identity, admin.recipient = mintFor(t, pw)
	return admin
}

// unlockModel is the Env list over admin's file, with the [credentials]
// block written into it so the drift baseline and the disk agree.
func unlockModel(t *testing.T, admin *fakeCredAdmin) model {
	t.Helper()
	m := credModel(t, admin, nil)
	after, err := admin.applyRekeyToFile()
	if err != nil {
		t.Fatal(err)
	}
	m.saveBase, m.saveBaseErr = after, nil
	m.savedSig = m.sig()
	m.probeCredentialIdentity()
	m.mode = modeList
	return m
}

// flat is a rendered screen with its wrapping undone, so a sentence is
// found whatever width broke it.
// mustMode is m's mode, failing unless it is want.
func mustMode(t *testing.T, m model, want uiMode) uiMode {
	t.Helper()
	if m.mode != want {
		t.Fatalf("mode = %v, want %v", m.mode, want)
	}
	return m.mode
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// shows reports whether the rendered screen v carries want, wrapping aside.
func shows(v, want string) bool { return strings.Contains(flat(v), flat(want)) }

func press(t *testing.T, m model, keys ...tea.KeyMsg) (model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var next tea.Model
		next, cmd = m.Update(k)
		m = next.(model)
	}
	return m, cmd
}

var (
	keyEnter = tea.KeyMsg{Type: tea.KeyEnter}
	keyEsc   = tea.KeyMsg{Type: tea.KeyEsc}
	keyTab   = tea.KeyMsg{Type: tea.KeyTab}
	keyDown  = tea.KeyMsg{Type: tea.KeyDown}
	keyUp    = tea.KeyMsg{Type: tea.KeyUp}
	keyLeft  = tea.KeyMsg{Type: tea.KeyLeft}
	keyRight = tea.KeyMsg{Type: tea.KeyRight}
	keyR     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}}
)

// deliver runs a command off the update loop and hands its answer back, as
// bubbletea would.
func deliver(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	if cmd == nil {
		t.Fatal("no command was sent")
	}
	next, _ := m.Update(cmd())
	return next.(model)
}

// openUnlockPage presses enter on the standing row, which leads the list.
func openUnlockPage(t *testing.T, m model) model {
	t.Helper()
	m.listCur = 0
	got, cmd := press(t, m, keyEnter)
	if got.mode != modeCredUnlock {
		t.Fatalf("enter on the unlock row opened mode %v, want the unlock page", got.mode)
	}
	return deliver(t, got, cmd) // the agent probe
}

func onDisk(t *testing.T, admin *fakeCredAdmin) []byte {
	t.Helper()
	b, err := os.ReadFile(admin.path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The standing row leads the Env list whenever the file has a block, and
// says what the file says, in each of its three states. No block, no row.
func TestUnlockRowShowsHowTheFileUnlocks(t *testing.T) {
	bare := credModel(t, newFakeCredAdmin(), nil)
	for _, r := range bare.fieldRows(fEnv) {
		if r.kind == rowUnlock {
			t.Fatalf("a file with no [credentials] block has an unlock row: %q", r.text)
		}
	}

	key := testUnlockKey(t, 1)
	for name, tc := range map[string]struct {
		set  func(*fakeCredAdmin)
		want string
	}{
		"passphrase": {func(*fakeCredAdmin) {}, UnlockRowPassphrase},
		"key":        {func(a *fakeCredAdmin) { a.u.key = &key }, UnlockRowKeyPrefix + key.Fingerprint()},
		"diagnostic": {func(a *fakeCredAdmin) { a.u.diag = `credentials: unlock_key "ssh-rsa AAAA" is not an SSH unlock key` }, UnlockRowPrefix + `credentials: unlock_key "ssh-rsa AAAA"`},
	} {
		t.Run(name, func(t *testing.T) {
			admin := unlockAdmin(t, "pw")
			tc.set(admin)
			m := unlockModel(t, admin)
			rows := m.fieldRows(fEnv)
			if len(rows) == 0 || rows[0].kind != rowUnlock {
				t.Fatalf("the unlock row does not lead the Env list: %+v", rows)
			}
			if !strings.HasPrefix(rows[0].text, tc.want) {
				t.Fatalf("row = %q, want it to start %q", rows[0].text, tc.want)
			}
			if v := m.viewList(); !shows(v, tc.want) {
				t.Fatalf("the list does not paint the row:\n%s", v)
			}
		})
	}
}

// The row is a door, not a count: the tallies skip it.
func TestUnlockRowIsNotCountedAsAVar(t *testing.T) {
	without := credModel(t, newFakeCredAdmin(), nil)
	with := unlockModel(t, unlockAdmin(t, "pw"))
	e1, i1, s1 := without.envCounts()
	e2, i2, s2 := with.envCounts()
	if e1 != e2 || i1 != i2 || s1 != s2 {
		t.Fatalf("counts moved with the unlock row: %d/%d/%d vs %d/%d/%d", e1, i1, s1, e2, i2, s2)
	}
}

// enter on the row and r on the list open the same page, which carries the
// dedicated-key sentence and, for a file that reaches other projects, the
// whole-file disclosure; and names the command that shows the passphrase.
func TestUnlockPageOpensFromTheRowAndFromR(t *testing.T) {
	admin := unlockAdmin(t, "pw")
	admin.disclosure = "writes to layer acme"
	admin.file = "layer:acme"
	m := unlockModel(t, admin)
	page := openUnlockPage(t, m)
	v := page.viewCredUnlock()
	for _, want := range []string{
		credentials.DedicatedKeySentence,
		"this changes how the whole file unlocks",
		UnlockShowNote(config.CredentialRepair("layer:acme", "unlock-key show")),
		"Lock to SSH public key",
		"Change the passphrase",
	} {
		if !shows(v, want) {
			t.Fatalf("the page does not show %q:\n%s", want, v)
		}
	}
	if shows(v, "Remove the SSH unlock key") {
		t.Fatalf("a file naming no key offers to remove one:\n%s", v)
	}

	m.listCur = 3
	viaR, _ := press(t, m, keyR)
	if viaR.mode != modeCredUnlock {
		t.Fatalf("r opened mode %v, want the unlock page", viaR.mode)
	}
}

// Setting a key: paste, enter, the agent answers off the loop, the write
// lands and becomes the baseline, and the page says to save the passphrase
// -- which it never shows.
func TestUnlockPageSetsAKeyAndRebaselines(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := unlockAdmin(t, derivedFor(key)) // already locked to it, note missing
	m := unlockModel(t, admin)
	openBase := slices.Clone(m.saveBase)
	page := openUnlockPage(t, m)
	page.unlock.keyInput.SetValue(key.String() + " me@laptop")
	waiting, cmd := press(t, page, keyEnter)
	if waiting.agent == nil {
		t.Fatal("enter on the pasted key did not start an agent request")
	}
	if v := waiting.viewCredUnlock(); !shows(v, "waiting for your SSH agent to approve") {
		t.Fatalf("the page does not say it is waiting:\n%s", v)
	}
	if admin.u.plans != 0 {
		t.Fatal("the agent was asked on the update loop, not by the command")
	}
	done := deliver(t, waiting, cmd)
	if admin.u.sets != 1 {
		t.Fatalf("sets = %d, want the one write", admin.u.sets)
	}
	if done.unlock.stage != unlockDone {
		t.Fatalf("stage = %v, want done (err %q)", done.unlock.stage, done.unlock.err)
	}
	if bytes.Equal(done.saveBase, openBase) || !bytes.Equal(done.saveBase, onDisk(t, admin)) {
		t.Fatal("the editor did not take the write's bytes as its baseline")
	}
	if done.dirty() {
		t.Fatal("a clean buffer looks unsaved after the key was set")
	}
	v := done.viewCredUnlock()
	if !shows(v, credentials.SaveUnlockPassphraseInstruction(config.CredentialRepair("project", "unlock-key show"))) {
		t.Fatalf("the done page does not say to save the passphrase:\n%s", v)
	}
	if shows(v, derivedFor(key)) {
		t.Fatalf("the page shows the passphrase:\n%s", v)
	}
	if !strings.Contains(string(onDisk(t, admin)), key.String()) {
		t.Fatal("unlock_key is not in the file")
	}
	back, _ := press(t, done, keyEnter)
	if back.mode != modeList {
		t.Fatalf("mode = %v after the done page, want the list", back.mode)
	}
	if r := back.fieldRows(fEnv)[0]; r.text != UnlockRowKeyPrefix+key.Fingerprint() {
		t.Fatalf("the row did not follow the write: %q", r.text)
	}
	if saved := back.save(); saved.confirmOverwrite || saved.errMsg != "" {
		t.Fatalf("^s over the editor's own write prompted: overwrite=%v err=%q", saved.confirmOverwrite, saved.errMsg)
	}
}

// Where neither the key nor the one the file names opens it, the page asks
// for the current passphrase, masked; a wrong one is re-askable without
// asking the agent again, and the right one writes.
func TestUnlockPageAsksForTheCurrentPassphraseWhenTheKeyCannotOpenTheFile(t *testing.T) {
	key, old := testUnlockKey(t, 1), testUnlockKey(t, 2)
	admin := unlockAdmin(t, "pw")
	admin.u.key = &old
	page := openUnlockPage(t, unlockModel(t, admin))
	page.unlock.keyInput.SetValue(key.String())
	waiting, cmd := press(t, page, keyEnter)
	asking := deliver(t, waiting, cmd)
	if asking.unlock.stage != unlockNeedCurrent {
		t.Fatalf("stage = %v, want the current-passphrase ask", asking.unlock.stage)
	}
	v := asking.viewCredUnlock()
	if !shows(v, "Current passphrase") || !shows(v, "is not in your agent") {
		t.Fatalf("the ask does not say why it is asking:\n%s", v)
	}
	asking.unlock.curInput.SetValue("nope")
	wrong, _ := press(t, asking, keyEnter)
	if wrong.unlock.stage != unlockNeedCurrent || wrong.unlock.err != credentials.ErrBadPassphrase.Error() {
		t.Fatalf("a wrong passphrase: stage=%v err=%q", wrong.unlock.stage, wrong.unlock.err)
	}
	if wrong.unlock.curInput.Value() != "" {
		t.Fatal("a refused passphrase stayed in its input")
	}
	wrong.unlock.curInput.SetValue("pw")
	done, _ := press(t, wrong, keyEnter)
	if done.unlock.stage != unlockDone || admin.u.sets != 1 || admin.u.plans != 1 {
		t.Fatalf("stage=%v sets=%d plans=%d, want one write after one agent pass", done.unlock.stage, admin.u.sets, admin.u.plans)
	}
	if v := done.viewCredUnlock(); !shows(v, credentials.UnlockKeyReplacedWarning(old.Fingerprint())) {
		t.Fatalf("replacing a key does not say what that does not do:\n%s", v)
	}
	if _, err := credentials.UnwrapIdentity(admin.identity, derivedFor(key)); err != nil {
		t.Fatalf("the identity is not wrapped under the key's passphrase: %v", err)
	}
}

// esc while the agent is asked cancels the request, closes nothing on the
// file, and leaves the baseline alone.
func TestEscDuringTheAgentWaitWritesNothing(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := unlockAdmin(t, derivedFor(key))
	admin.u.wait = func(ctx context.Context) { <-ctx.Done() }
	page := openUnlockPage(t, unlockModel(t, admin))
	before, base := onDisk(t, admin), slices.Clone(page.saveBase)
	page.unlock.keyInput.SetValue(key.String())
	waiting, cmd := press(t, page, keyEnter)
	cancelled, _ := press(t, waiting, keyEsc)
	if cancelled.mode != modeCredUnlock || cancelled.agent != nil {
		t.Fatalf("esc during the wait: mode=%v agent=%v, want the page with no request", cancelled.mode, cancelled.agent)
	}
	if !shows(cancelled.viewCredUnlock(), UnlockCancelledNote) {
		t.Fatal("the page does not say the wait was cancelled")
	}
	after := deliver(t, cancelled, cmd) // the request returns once cancelled
	if admin.u.sets != 0 || !bytes.Equal(before, onDisk(t, admin)) || !bytes.Equal(base, after.saveBase) {
		t.Fatalf("a cancelled wait wrote: sets=%d", admin.u.sets)
	}
}

// An answer that arrives after the wait was cancelled -- an agent that
// ignores the closed connection, or a request superseded -- is discarded.
func TestALateAgentAnswerIsDiscarded(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := unlockAdmin(t, derivedFor(key))
	page := openUnlockPage(t, unlockModel(t, admin))
	page.unlock.keyInput.SetValue(key.String())
	waiting, cmd := press(t, page, keyEnter)
	answer := cmd() // the agent answered, a valid plan in hand
	cancelled, _ := press(t, waiting, keyEsc)
	next, _ := cancelled.Update(answer)
	got := next.(model)
	if admin.u.sets != 0 || got.unlock.stage != unlockChoose {
		t.Fatalf("a late answer was acted on: sets=%d stage=%v", admin.u.sets, got.unlock.stage)
	}

	// A superseded request's answer is late too, though nothing cancelled
	// it from the page's side.
	again, cmd2 := press(t, got, keyEnter)
	stale, _ := again.Update(answer)
	if admin.u.sets != 0 || stale.(model).agent == nil {
		t.Fatal("an answer from an earlier request was taken for the current one")
	}
	if fresh := deliver(t, stale.(model), cmd2); admin.u.sets != 1 || fresh.unlock.stage != unlockDone {
		t.Fatalf("the current request's answer: sets=%d stage=%v", admin.u.sets, fresh.unlock.stage)
	}
}

// A write the seam refuses leaves the baseline as it was and says why.
func TestARefusedUnlockWriteLeavesTheBaseline(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := unlockAdmin(t, derivedFor(key))
	admin.u.setErr = errors.New("the config file changed since this editor read it — nothing was written")
	page := openUnlockPage(t, unlockModel(t, admin))
	base := slices.Clone(page.saveBase)
	page.unlock.keyInput.SetValue(key.String())
	waiting, cmd := press(t, page, keyEnter)
	got := deliver(t, waiting, cmd)
	if !bytes.Equal(got.saveBase, base) {
		t.Fatal("a refused write moved the baseline")
	}
	if !strings.Contains(got.unlock.err, "changed since this editor read it") || got.unlock.stage != unlockChoose {
		t.Fatalf("err=%q stage=%v, want the refusal on the page", got.unlock.err, got.unlock.stage)
	}
}

// A key the agent cannot derive from is refused at the paste, naming the
// rule, and the agent is never asked.
func TestUnlockPageRefusesANonEd25519KeyNamingTheRule(t *testing.T) {
	admin := unlockAdmin(t, "pw")
	page := openUnlockPage(t, unlockModel(t, admin))
	page.unlock.keyInput.SetValue("ssh-rsa AAAAB3NzaC1yc2E me@laptop")
	got, _ := press(t, page, keyEnter)
	if !strings.Contains(got.unlock.err, credentials.UnlockKeyTypeRule) || !strings.Contains(got.unlock.err, "ssh-rsa") {
		t.Fatalf("err = %q, want the type rule naming ssh-rsa", got.unlock.err)
	}
	if got.agent != nil || admin.u.plans != 0 {
		t.Fatal("a refused key was sent to the agent")
	}
}

// No agent: the page says so, and the actions that need none still work.
func TestUnlockPageSaysWhenNoAgentIsReachable(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := unlockAdmin(t, "pw")
	admin.u.key = &key
	admin.u.agentErr = errors.New("no SSH agent reachable")
	page := openUnlockPage(t, unlockModel(t, admin))
	v := page.viewCredUnlock()
	if !shows(v, "no SSH agent reachable") || !shows(v, "still work") {
		t.Fatalf("the page does not say no agent answered:\n%s", v)
	}
	// Remove is the second action, rekey the third; both are reachable.
	removed, _ := press(t, page, keyDown, keyEnter)
	if admin.u.unsets != 1 || removed.fieldRows(fEnv)[0].text != UnlockRowPassphrase {
		t.Fatalf("remove: unsets=%d row=%q", admin.u.unsets, removed.fieldRows(fEnv)[0].text)
	}
	if !bytes.Equal(removed.saveBase, onDisk(t, admin)) {
		t.Fatal("remove did not re-baseline")
	}
	if !strings.Contains(removed.unlock.info, "passphrase is unchanged") {
		t.Fatalf("info = %q, want what remove leaves", removed.unlock.info)
	}
	// The remove row is gone with the note; focus sits on what replaced it,
	// the passphrase change.
	if removed.unlockAt() != unlockRekey {
		t.Fatalf("focus after remove is on %v, want the passphrase change", removed.unlockAt())
	}
	rekey, _ := press(t, removed, keyEnter)
	if rekey.mode != modeCredRekey {
		t.Fatalf("the passphrase action opened mode %v, want the rekey modal", rekey.mode)
	}
}

// openRekeyWaiting opens the rekey modal from the unlock page on a
// key-locked file, leaving the agent request in flight.
func openRekeyWaiting(t *testing.T, m model) (model, tea.Cmd) {
	t.Helper()
	page := openUnlockPage(t, m)
	page.unlock.focus = len(page.unlockActions()) - 1
	got, cmd := press(t, page, keyEnter)
	if got.mode != modeCredRekey || got.agent == nil || cmd == nil {
		t.Fatalf("mode=%v agent=%v, want the rekey modal asking the agent", got.mode, got.agent)
	}
	if v := got.viewCredRekey(); !shows(v, "waiting for your SSH agent to approve") {
		t.Fatalf("the modal does not say it is waiting:\n%s", v)
	}
	return got, cmd
}

// On a file locked to a key the rekey modal asks the agent for the current
// passphrase, as `credentials rekey` does; the user types only the new
// one, and the write removes the note.
func TestRekeyOnAKeyLockedFileTakesTheCurrentPassphraseFromTheAgent(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := unlockAdmin(t, derivedFor(key))
	admin.u.key = &key
	waiting, cmd := openRekeyWaiting(t, unlockModel(t, admin))
	m := deliver(t, waiting, cmd)
	if m.credRekeyCurrent == nil || m.credRekeyFocus != 1 {
		t.Fatalf("current=%v focus=%d, want the agent's passphrase and focus on the new one", m.credRekeyCurrent, m.credRekeyFocus)
	}
	v := m.viewCredRekey()
	if !shows(v, "Current passphrase: from SSH key "+key.Fingerprint()) || shows(v, derivedFor(key)) {
		t.Fatalf("the modal does not name where the current passphrase came from, or shows it:\n%s", v)
	}
	m.credRekeyInputs[1].SetValue("typed")
	m.credRekeyInputs[2].SetValue("typed")
	m.credRekeyFocus = 2
	done, _ := press(t, m, keyEnter)
	if done.mode != modeList || admin.rekeys != 1 {
		t.Fatalf("mode=%v rekeys=%d err=%q", done.mode, admin.rekeys, done.credRekeyErr)
	}
	if _, err := credentials.UnwrapIdentity(admin.identity, "typed"); err != nil {
		t.Fatalf("the identity is not under the new passphrase: %v", err)
	}
	if r := done.fieldRows(fEnv)[0]; r.text != UnlockRowPassphrase {
		t.Fatalf("row after a typed rekey = %q", r.text)
	}
	if !strings.Contains(done.status, "SSH unlock key is removed") {
		t.Fatalf("status = %q, want the removal said", done.status)
	}
}

// When the agent cannot give the passphrase -- not held, refused, a stale
// note -- the typed field is the way, with the reason and the command that
// prints the passphrase.
func TestRekeyOnAKeyLockedFileFallsBackToTheTypedField(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := unlockAdmin(t, derivedFor(key))
	admin.u.key = &key
	admin.u.agentErr = errors.New("SSH unlock key " + key.Fingerprint() + " (named by this file) is not in your agent")
	waiting, cmd := openRekeyWaiting(t, unlockModel(t, admin))
	m := deliver(t, waiting, cmd)
	if m.credRekeyCurrent != nil || m.credRekeyFocus != 0 {
		t.Fatalf("current=%v focus=%d, want the typed field", m.credRekeyCurrent, m.credRekeyFocus)
	}
	if v := m.viewCredRekey(); !shows(v, "is not in your agent") || !shows(v, "`byre credentials unlock-key show` prints it") {
		t.Fatalf("the fallback does not say why, or where the passphrase is:\n%s", v)
	}
	done := typeCredRekey(t, m, derivedFor(key), "typed", "typed")
	if done.mode != modeList || admin.rekeys != 1 {
		t.Fatalf("the typed fallback did not rekey: %q", done.credRekeyErr)
	}
}

// A timeout (or a damaged identity) ends the rekey with nothing written;
// so does esc during the wait, and a late answer is discarded.
func TestRekeyAgentWaitEndsWithoutWriting(t *testing.T) {
	key := testUnlockKey(t, 1)

	t.Run("timeout", func(t *testing.T) {
		admin := unlockAdmin(t, derivedFor(key))
		admin.u.key = &key
		admin.u.rekeyErr = errors.New("the SSH agent did not answer for key " + key.Fingerprint() + " within 1m0s — nothing was written")
		waiting, cmd := openRekeyWaiting(t, unlockModel(t, admin))
		before := onDisk(t, admin)
		got := deliver(t, waiting, cmd)
		if got.mode != modeList || !strings.Contains(got.status, "did not answer") || admin.rekeys != 0 || !bytes.Equal(before, onDisk(t, admin)) {
			t.Fatalf("mode=%v status=%q rekeys=%d, want the rekey ended with nothing written", got.mode, got.status, admin.rekeys)
		}
	})

	t.Run("esc", func(t *testing.T) {
		admin := unlockAdmin(t, derivedFor(key))
		admin.u.key = &key
		waiting, cmd := openRekeyWaiting(t, unlockModel(t, admin))
		answer := cmd() // the agent answered with a usable passphrase...
		cancelled, _ := press(t, waiting, keyEsc)
		if cancelled.mode != modeList || !strings.Contains(cancelled.status, UnlockCancelledNote) {
			t.Fatalf("esc during the wait: mode=%v status=%q", cancelled.mode, cancelled.status)
		}
		next, _ := cancelled.Update(answer) // ...too late
		if got := next.(model); got.credRekeyCurrent != nil || got.mode != modeList || admin.rekeys != 0 {
			t.Fatal("a late answer was taken after esc")
		}
	})
}

// ---- the first-credential choice -------------------------------------------------

// With no key above, the modal opens on the passphrase as it always has;
// the choice row switches it to an SSH key, whose check runs off the loop
// and whose write mints the identity under the key's passphrase -- carried
// in its own field, never in Passphrase.
func TestFirstCredentialCanBeLockedToAPastedKey(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := newFakeCredAdmin()
	m := credModel(t, admin, nil)
	m = addCredential(m, credKindEnv, "STRIPE_KEY", "sk-live-1").commitItem()
	m.mode = mustMode(t, m, modeCredPass)
	if m.mode != modeCredPass || m.credPassUseKey || m.credPassOnChoice {
		t.Fatalf("mode=%v useKey=%v onChoice=%v, want the passphrase with focus in its box", m.mode, m.credPassUseKey, m.credPassOnChoice)
	}
	if v := m.viewCredPass(); !shows(v, "Unlock with") || !shows(v, "an SSH key") {
		t.Fatalf("the modal does not offer the choice:\n%s", v)
	}
	m, _ = press(t, m, keyUp, keyRight)
	if !m.credPassUseKey || !m.credPassOnChoice {
		t.Fatalf("up, right: useKey=%v onChoice=%v", m.credPassUseKey, m.credPassOnChoice)
	}
	if v := m.viewCredPass(); !shows(v, credentials.DedicatedKeySentence) {
		t.Fatalf("the SSH-key choice does not carry the dedicated-key sentence:\n%s", v)
	}
	m, _ = press(t, m, keyTab)
	m.credPassKeyInput.SetValue(key.String() + " me@laptop")
	waiting, cmd := press(t, m, keyEnter)
	if admin.sets != 0 || waiting.agent == nil {
		t.Fatalf("sets=%d agent=%v, want a request and no write yet", admin.sets, waiting.agent)
	}
	if v := waiting.viewCredPass(); !shows(v, "waiting for your SSH agent to approve") {
		t.Fatalf("the modal does not say it is waiting:\n%s", v)
	}
	done := deliver(t, waiting, cmd)
	w := admin.lastWrite()
	if w.UnlockKey == nil || w.Passphrase != "" {
		t.Fatalf("write carried UnlockKey=%v Passphrase=%q, want the key in its own field", w.UnlockKey, w.Passphrase)
	}
	if got := admin.open(t, "STRIPE_KEY", derivedFor(key)); string(got) != "sk-live-1" {
		t.Fatalf("round trip under the key's passphrase: %q", got)
	}
	if done.mode != modeCredPass || done.credPassDone == "" {
		t.Fatalf("mode=%v done=%q, want the save instruction in the modal", done.mode, done.credPassDone)
	}
	v := done.viewCredPass()
	if !shows(v, credentials.SaveUnlockPassphraseInstruction(config.CredentialRepair("project", "unlock-key show"))) {
		t.Fatalf("the modal does not say to save the passphrase:\n%s", v)
	}
	if shows(v, derivedFor(key)) {
		t.Fatalf("the modal shows the passphrase:\n%s", v)
	}
	back, _ := press(t, done, keyEnter)
	if back.mode != modeList || back.fieldRows(fEnv)[0].text != UnlockRowKeyPrefix+key.Fingerprint() {
		t.Fatalf("mode=%v row=%q after the instruction", back.mode, back.fieldRows(fEnv)[0].text)
	}
}

// A key named by a file above is pre-selected, with its fingerprint and the
// file it came from; Enter accepts it.
func TestFirstCredentialOffersTheKeyAbove(t *testing.T) {
	key := testUnlockKey(t, 3)
	admin := newFakeCredAdmin()
	admin.u.above = &offeredUnlockKey{key: key, from: "global config (/home/me/.byre/default.config)"}
	m := credModel(t, admin, nil)
	m = addCredential(m, credKindEnv, "STRIPE_KEY", "sk-live-1").commitItem()
	m.mode = mustMode(t, m, modeCredPass)
	if !m.credPassUseKey || !m.credPassOnChoice {
		t.Fatalf("useKey=%v onChoice=%v, want the offered key pre-selected", m.credPassUseKey, m.credPassOnChoice)
	}
	v := m.viewCredPass()
	if !shows(v, key.Fingerprint()) || !shows(v, "global config (/home/me/.byre/default.config)") {
		t.Fatalf("the offer does not name the key and its file:\n%s", v)
	}
	waiting, cmd := press(t, m, keyEnter)
	deliver(t, waiting, cmd)
	if admin.u.key == nil || !admin.u.key.Equal(key) {
		t.Fatal("Enter did not lock the file to the offered key")
	}
}

// The offer is an offer: the user can still type a passphrase.
func TestFirstCredentialOfferCanBeDeclinedForAPassphrase(t *testing.T) {
	key := testUnlockKey(t, 3)
	admin := newFakeCredAdmin()
	admin.u.above = &offeredUnlockKey{key: key, from: "global config"}
	m := credModel(t, admin, nil)
	m = addCredential(m, credKindEnv, "STRIPE_KEY", "sk-live-1").commitItem()
	m.mode = mustMode(t, m, modeCredPass)
	m, _ = press(t, m, keyLeft)
	if m.credPassUseKey {
		t.Fatal("left on the choice row did not switch to the passphrase")
	}
	m, _ = press(t, m, keyEnter) // into the first box
	got := typeCredPass(t, m, "hunter2", "hunter2")
	if got.mode != modeList || admin.mintedUnder() != "hunter2" || admin.lastWrite().UnlockKey != nil {
		t.Fatalf("mode=%v minted under %q unlockKey=%v", got.mode, admin.mintedUnder(), admin.lastWrite().UnlockKey)
	}
	if admin.u.checks != 0 {
		t.Fatal("a typed passphrase asked the agent")
	}
}

// esc while the key is checked writes nothing and keeps the modal: a typed
// passphrase is still a way forward. A refusal from the agent stays there
// too.
func TestEscDuringTheFirstCredentialKeyCheckWritesNothing(t *testing.T) {
	key := testUnlockKey(t, 3)
	admin := newFakeCredAdmin()
	admin.u.above = &offeredUnlockKey{key: key, from: "global config"}
	admin.u.wait = func(ctx context.Context) { <-ctx.Done() }
	m := credModel(t, admin, nil)
	m = addCredential(m, credKindEnv, "STRIPE_KEY", "sk-live-1").commitItem()
	m.mode = mustMode(t, m, modeCredPass)
	before := onDisk(t, admin)
	waiting, cmd := press(t, m, keyEnter)
	cancelled, _ := press(t, waiting, keyEsc)
	if cancelled.mode != modeCredPass || cancelled.credPassErr != UnlockCancelledNote || cancelled.credPending == nil {
		t.Fatalf("mode=%v err=%q pending=%v, want the modal with the value still pending", cancelled.mode, cancelled.credPassErr, cancelled.credPending != nil)
	}
	deliver(t, cancelled, cmd)
	if admin.sets != 0 || admin.mints != 0 || !bytes.Equal(before, onDisk(t, admin)) {
		t.Fatalf("a cancelled check wrote: sets=%d mints=%d", admin.sets, admin.mints)
	}

	admin.u.wait = nil
	admin.u.agentErr = errors.New("SSH unlock key " + key.Fingerprint() + " is not in your agent")
	again, cmd := press(t, cancelled, keyEnter)
	refused := deliver(t, again, cmd)
	if refused.mode != modeCredPass || !strings.Contains(refused.credPassErr, "is not in your agent") || admin.sets != 0 {
		t.Fatalf("mode=%v err=%q sets=%d, want the refusal in the modal", refused.mode, refused.credPassErr, admin.sets)
	}
}

// The SSH-key choice on a file that reaches other projects carries the
// whole-file disclosure; the passphrase choice does not need it.
func TestFirstCredentialKeyChoiceDisclosesTheWholeFile(t *testing.T) {
	admin := newFakeCredAdmin()
	admin.disclosure = "writes to layer acme"
	m := credModel(t, admin, nil)
	m = addCredential(m, credKindEnv, "STRIPE_KEY", "sk-live-1").commitItem()
	if v := m.viewCredPass(); shows(v, "this changes how the whole file unlocks") {
		t.Fatalf("the passphrase choice shows the key's disclosure:\n%s", v)
	}
	m, _ = press(t, m, keyUp, keyRight)
	if v := m.viewCredPass(); !shows(v, "this changes how the whole file unlocks") {
		t.Fatalf("the SSH-key choice does not disclose the whole file:\n%s", v)
	}
}

// A probe answer from an earlier opening of the page is dropped: the page
// reopened since says what ITS probe found, not the old one.
func TestUnlockPageDropsAStaleProbeAnswer(t *testing.T) {
	key := testUnlockKey(t, 1)
	admin := unlockAdmin(t, derivedFor(key))
	admin.u.key = &key
	admin.u.agentErr = errors.New("no SSH agent (SSH_AUTH_SOCK is not set)")
	m := unlockModel(t, admin)
	m.listCur = 0
	first, staleCmd := press(t, m, keyEnter)
	stale := staleCmd() // the first opening's probe: no agent
	left, _ := press(t, first, keyEsc)
	admin.u.agentErr = nil
	left.listCur = 0
	reopened, cmd := press(t, left, keyEnter)
	reopened = deliver(t, reopened, cmd) // this opening's probe: an agent
	next, _ := reopened.Update(stale)
	got := next.(model)
	if got.unlock.agentErr != "" || !got.unlock.agentKnown {
		t.Fatalf("the stale probe answer was taken: agentErr=%q", got.unlock.agentErr)
	}
}

// The agent's comment is text from outside byre: neither the unlock page
// nor the rekey modal sends its escape bytes to the terminal.
func TestAgentCommentIsEscapedOnTheUnlockPageAndRekeyModal(t *testing.T) {
	const evil = "a\x1b[31mb\x1b]0;x\x07c"
	clean := func(name, v string) {
		t.Helper()
		if strings.ContainsAny(v, "\x1b\x07") {
			t.Fatalf("%s sent the comment's escape bytes raw:\n%q", name, v)
		}
	}
	key, old := testUnlockKey(t, 1), testUnlockKey(t, 2)

	// The current-passphrase ask names the checked key with its comment.
	admin := unlockAdmin(t, "pw")
	admin.u.key, admin.u.comment = &old, evil
	page := openUnlockPage(t, unlockModel(t, admin))
	page.unlock.keyInput.SetValue(key.String())
	waiting, cmd := press(t, page, keyEnter)
	asking := deliver(t, waiting, cmd)
	if asking.unlock.stage != unlockNeedCurrent {
		t.Fatalf("stage = %v, want the current-passphrase ask", asking.unlock.stage)
	}
	clean("the current-passphrase ask", asking.viewCredUnlock())

	// The done page, after a key that opens the file.
	admin = unlockAdmin(t, derivedFor(key))
	admin.u.comment = evil
	page = openUnlockPage(t, unlockModel(t, admin))
	page.unlock.keyInput.SetValue(key.String())
	waiting, cmd = press(t, page, keyEnter)
	done := deliver(t, waiting, cmd)
	if done.unlock.stage != unlockDone {
		t.Fatalf("stage = %v, want done", done.unlock.stage)
	}
	clean("the done page", done.viewCredUnlock())

	// The rekey modal's "from SSH key" field.
	admin = unlockAdmin(t, derivedFor(key))
	admin.u.key, admin.u.comment = &key, evil
	rekeyWaiting, cmd := openRekeyWaiting(t, unlockModel(t, admin))
	rekey := deliver(t, rekeyWaiting, cmd)
	if rekey.credRekeyCurrent == nil {
		t.Fatal("the agent did not supply the current passphrase")
	}
	clean("the rekey modal", rekey.viewCredRekey())
}
