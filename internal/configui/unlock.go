package configui

// How a file's credentials unlock, on the Env screen: the standing row at
// the top of the list, the unlock page behind it (modeCredUnlock), and the
// SSH agent requests both the page and the first-credential modal make.
//
// Agent work never runs on the update loop. A signature can wait a minute
// for a human to approve it in a password manager, and a handler blocked
// that long would leave esc unread. So each request is a tea.Cmd whose
// answer comes back as a message, with a context the screen owns: esc
// cancels it, the commands side closes the agent connection, and nothing is
// written. Once the signatures are in, the write runs on the update loop
// and is not cancellable -- the same place every other credential write
// runs.
//
// The passphrase a key produces is never on this screen. The seam hands it
// back inside a value whose passphrase nothing here can read, and the page
// names `byre credentials unlock-key show` for the deliberate way to see it.

import (
	"context"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/packages"
)

// The standing row's words: UnlockRowPassphrase and UnlockRowKeyPrefix for
// the two healthy states, and UnlockRowPrefix before the file's own
// diagnostic in the third.
const (
	UnlockRowPrefix     = "Unlock: "
	UnlockRowPassphrase = UnlockRowPrefix + "passphrase"
	UnlockRowKeyPrefix  = UnlockRowPrefix + "names SSH key "
)

// unlockRow is the Env list's standing row, present whenever the file has
// a [credentials] block (or byre could not tell whether it has one: that
// is worth the top of the screen too). It says what the file says --
// "names", because the note is not checked until an unlock.
func (m model) unlockRow() (listRow, bool) {
	if !m.canWriteCredentials() {
		return listRow{}, false
	}
	var text string
	switch st := m.credUnlock; {
	case m.credProbeErr != "":
		text = UnlockRowPrefix + "cannot read this file's [credentials] block: " + m.credProbeErr
	case !st.Block:
		return listRow{}, false
	case st.HasKey:
		text = UnlockRowKeyPrefix + st.Key.Fingerprint()
	case st.Diagnostic != "":
		text = UnlockRowPrefix + st.Diagnostic
	default:
		text = UnlockRowPassphrase
	}
	return listRow{kind: rowUnlock, text: text, idx: -1}, true
}

// ---- agent requests ----------------------------------------------------------

// agentPurpose is which screen an agent request answers.
type agentPurpose int

const (
	agentForMint  agentPurpose = iota // the first-credential modal's key check
	agentForPage                      // the unlock page's set/replace
	agentForRekey                     // the rekey modal's current passphrase
)

// agentWait is the request in flight.
type agentWait struct {
	gen     int
	cancel  context.CancelFunc
	purpose agentPurpose
	key     string // the fingerprint, for the waiting line
}

// agentDoneMsg is a request's answer. gen ties it to the request that asked:
// an answer to any other generation is late, and is discarded.
type agentDoneMsg struct {
	gen     int
	checked CheckedUnlockKey
	plan    UnlockKeyPlan
	notes   []string
	err     error
}

// agentProbeMsg is ProbeAgent's answer for the unlock page.
// gen is the page opening it answers; a probe from a page since closed and
// reopened is dropped, as a stale agentDoneMsg is.
type agentProbeMsg struct {
	gen int
	err error
}

// agentWaitingLine is what a screen shows while the agent is asked.
func agentWaitingLine(fingerprint string) string {
	return "waiting for your SSH agent to approve (key " + fingerprint + ") — esc cancels; nothing is written until both signatures are in"
}

// UnlockCancelledNote is what a cancelled agent wait leaves on screen.
const UnlockCancelledNote = "cancelled — nothing was written"

// startAgent sends one request off the update loop. The context's cancel is
// the screen's; the command calls it too when the answer is in, so the
// context never outlives its request.
func (m model) startAgent(purpose agentPurpose, key credentials.UnlockKey) (model, tea.Cmd) {
	m.cancelAgent()
	m.agentGen++
	gen := m.agentGen
	ctx, cancel := context.WithCancel(context.Background())
	m.agent = &agentWait{gen: gen, cancel: cancel, purpose: purpose, key: key.Fingerprint()}
	creds, base := m.creds, m.credentialBase()
	return m, func() tea.Msg {
		defer cancel()
		switch purpose {
		case agentForMint:
			c, err := creds.CheckUnlockKey(ctx, key)
			return agentDoneMsg{gen: gen, checked: c, err: err}
		case agentForRekey:
			c, notes, err := creds.RekeyCurrent(ctx, base)
			return agentDoneMsg{gen: gen, checked: c, notes: notes, err: err}
		}
		p, err := creds.PlanUnlockKey(ctx, key, base)
		return agentDoneMsg{gen: gen, plan: p, err: err}
	}
}

// cancelAgent ends the request in flight, if any. Its answer may still
// arrive; onAgentDone discards it.
func (m *model) cancelAgent() {
	if m.agent != nil {
		m.agent.cancel()
		m.agent = nil
	}
}

func (m model) onAgentDone(msg agentDoneMsg) model {
	if m.agent == nil || msg.gen != m.agent.gen {
		// A late answer: the request was cancelled, or superseded. Whatever
		// it carries -- a checked key included -- is dropped unread.
		return m
	}
	purpose := m.agent.purpose
	m.agent = nil
	switch purpose {
	case agentForMint:
		return m.onMintKeyChecked(msg)
	case agentForRekey:
		return m.onRekeyCurrent(msg)
	}
	return m.onUnlockPlan(msg)
}

func (m model) onAgentProbe(msg agentProbeMsg) model {
	if m.mode != modeCredUnlock || msg.gen != m.unlock.probeGen {
		return m
	}
	m.unlock.agentKnown = true
	m.unlock.agentErr = ""
	if msg.err != nil {
		m.unlock.agentErr = msg.err.Error()
	}
	return m
}

// adoptCredentialWrite takes the bytes a credential write produced as the
// editor's new baseline, the way writeRekey does: the write was this
// editor's own, so the next ^s must not see it as drift, and a buffer that
// was clean stays clean (the [credentials] block is not part of its rows).
func (m model) adoptCredentialWrite(file []byte) model {
	clean := !m.dirty()
	m.saveBase, m.saveBaseErr = file, nil
	if clean {
		m.savedSig = m.sig()
	}
	return m
}

// showCommand is `byre credentials unlock-key show`, spelled for this file.
func (m model) showCommand() string {
	return config.CredentialRepair(m.credentialFile(), "unlock-key show")
}

// keyNamed is a checked key named the way the lines that have just asked
// the agent name it: the fingerprint, and the agent's comment if any. The
// comment is the agent's text, so it is escaped here, where it reaches the
// screen, whatever the admin behind the seam did to it.
func keyNamed(c CheckedUnlockKey) string {
	if c.Comment() == "" {
		return c.Fingerprint()
	}
	return c.Fingerprint() + " " + packages.EscapeTerminal(c.Comment())
}

// ---- the unlock page (modeCredUnlock) ------------------------------------------

type unlockStage int

const (
	unlockChoose      unlockStage = iota // the actions
	unlockNeedCurrent                    // a checked key, waiting on the file's current passphrase
	unlockDone                           // the write landed; the save instruction is up
)

// unlockAction is one row of the page.
type unlockAction int

const (
	unlockSetKey unlockAction = iota // the paste field: set or replace the key
	unlockRemove                     // remove the note
	unlockRekey                      // the rekey modal
)

type unlockPage struct {
	stage    unlockStage
	focus    int // index into unlockActions
	keyInput textinput.Model
	curInput textinput.Model
	plan     UnlockKeyPlan
	err      string
	info     string
	notes    []string
	done     []string
	// agentErr is ProbeAgent's refusal, "" when an agent answered or the
	// probe has not come back yet (agentKnown).
	agentErr   string
	agentKnown bool
	// probeGen is the generation of this opening's agent probe.
	probeGen int
}

func (m model) unlockActions() []unlockAction {
	acts := []unlockAction{unlockSetKey}
	if m.credUnlock.HasKey || m.credUnlock.Diagnostic != "" {
		acts = append(acts, unlockRemove)
	}
	return append(acts, unlockRekey)
}

// openCredUnlock opens the page, and asks in the background whether an
// agent answers -- the page says so when none does.
func (m model) openCredUnlock() (tea.Model, tea.Cmd) {
	m.probeCredentialIdentity()
	if m.credProbeErr != "" {
		m.status = "cannot inspect this file's credentials identity: " + m.credProbeErr
		return m, nil
	}
	if !m.credUnlock.Block {
		return m, nil
	}
	key := textinput.New()
	key.Prompt = ""
	key.Placeholder = "ssh-ed25519 AAAA… (paste what `ssh-add -L` prints)"
	key.CharLimit = 8192
	key.Width = keyInputWidth(m.width, "Replace with SSH public key: ")
	key.Focus()
	cur := textinput.New()
	cur.Prompt = ""
	cur.EchoMode = textinput.EchoPassword
	cur.EchoCharacter = '•'
	m.agentGen++
	gen := m.agentGen
	m.unlock = unlockPage{keyInput: key, curInput: cur, probeGen: gen}
	m.mode = modeCredUnlock
	m.status, m.errMsg = "", ""
	creds := m.creds
	return m, func() tea.Msg { return agentProbeMsg{gen: gen, err: creds.ProbeAgent()} }
}

// unlockFocused is the page's live input, nil when focus is on an action.
func (m *model) unlockFocused() *textinput.Model {
	switch {
	case m.unlock.stage == unlockNeedCurrent:
		return &m.unlock.curInput
	case m.unlock.stage == unlockChoose && m.unlockAt() == unlockSetKey:
		return &m.unlock.keyInput
	}
	return nil
}

func (m model) unlockAt() unlockAction {
	acts := m.unlockActions()
	if m.unlock.focus >= len(acts) {
		return acts[len(acts)-1]
	}
	return acts[m.unlock.focus]
}

func (m model) leaveCredUnlock() model {
	m.cancelAgent()
	m.unlock.keyInput.SetValue("")
	m.unlock.curInput.SetValue("")
	m.unlock.plan = nil
	m.mode = modeList
	return m
}

func (m model) updateCredUnlock(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.agent != nil {
		// The one thing a wait answers to is its cancel.
		switch k {
		case "esc", "ctrl+c", "ctrl+q":
			m.cancelAgent()
			m.unlock.err, m.unlock.info = "", UnlockCancelledNote
		}
		return m, nil
	}
	switch m.unlock.stage {
	case unlockDone:
		switch k {
		case "enter", "esc", "ctrl+c", "ctrl+q":
			m = m.leaveCredUnlock()
			m.status = "SSH unlock key set in " + packages.DisplayPath(m.filePath)
		}
		return m, nil
	case unlockNeedCurrent:
		switch k {
		case "esc", "ctrl+c", "ctrl+q":
			m.unlock.curInput.SetValue("")
			m.unlock.plan = nil
			m.unlock.stage = unlockChoose
			m.unlock.err, m.unlock.info = "", "nothing was written — the file still unlocks as it did"
			m.unlock.keyInput.Focus()
			return m, nil
		case "ctrl+s":
			m.unlock.err = "finish here, or esc to cancel — ^s saves the rest of the screen after that"
			return m, nil
		case "enter":
			cur := m.unlock.curInput.Value()
			m.unlock.curInput.SetValue("")
			return m.writeUnlockKey(m.unlock.plan, cur), nil
		}
		var cmd tea.Cmd
		m.unlock.curInput, cmd = m.unlock.curInput.Update(msg)
		return m, cmd
	}
	acts := m.unlockActions()
	if cur, ok := cursorMove(k, m.unlock.focus, len(acts)); ok {
		m.unlock.focus = cur
		if m.unlockAt() == unlockSetKey {
			m.unlock.keyInput.Focus()
		} else {
			m.unlock.keyInput.Blur()
		}
		return m, nil
	}
	switch k {
	case "esc", "ctrl+c", "ctrl+q":
		return m.leaveCredUnlock(), nil
	case "ctrl+s":
		m.unlock.err = "finish here, or esc back to the list — ^s saves from there"
		return m, nil
	case "enter":
		m.unlock.err, m.unlock.info, m.unlock.notes = "", "", nil
		switch m.unlockAt() {
		case unlockSetKey:
			key, err := credentials.ParsePastedUnlockKey([]string{m.unlock.keyInput.Value()})
			if err != nil {
				m.unlock.err = err.Error()
				return m, nil
			}
			return m.startAgent(agentForPage, key)
		case unlockRemove:
			return m.removeUnlockKey(), nil
		case unlockRekey:
			m = m.leaveCredUnlock()
			return m.startCredRekey()
		}
		return m, nil
	}
	if m.unlockAt() == unlockSetKey {
		var cmd tea.Cmd
		m.unlock.keyInput, cmd = m.unlock.keyInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

// onUnlockPlan is the page's agent answer: a refusal to show, a key
// already in force, a plan that needs the file's current passphrase, or a
// plan ready to write -- which it then is, not cancellable.
func (m model) onUnlockPlan(msg agentDoneMsg) model {
	if msg.err != nil {
		m.unlock.err = msg.err.Error()
		return m
	}
	p := msg.plan
	m.unlock.notes = p.Notes()
	switch {
	case p.InForce():
		m.unlock.info = "this file already unlocks with SSH key " + keyNamed(p) + " — nothing to write"
		return m
	case p.NeedsCurrent():
		m.unlock.plan = p
		m.unlock.stage = unlockNeedCurrent
		m.unlock.keyInput.Blur()
		m.unlock.curInput.SetValue("")
		m.unlock.curInput.Focus()
		return m
	}
	return m.writeUnlockKey(p, "")
}

// writeUnlockKey is the page's one write. A refusal leaves the baseline as
// it was; a wrong current passphrase keeps the plan, so a retry asks the
// agent nothing.
func (m model) writeUnlockKey(p UnlockKeyPlan, current string) model {
	if p == nil {
		m.unlock.stage = unlockChoose
		m.unlock.err = "no checked SSH unlock key is waiting to be written"
		return m
	}
	res, err := m.creds.SetUnlockKey(p, current, m.credentialBase())
	if err != nil {
		m.unlock.err = err.Error()
		return m
	}
	m = m.adoptCredentialWrite(res.File)
	m.probeCredentialIdentity()
	m.unlock.plan = nil
	m.unlock.keyInput.SetValue("")
	m.unlock.stage = unlockDone
	m.unlock.err, m.unlock.info = "", ""
	m.unlock.done = []string{
		"This file now unlocks with SSH key " + keyNamed(p) + ". The identity is unchanged, so every value row is untouched.",
		credentials.SaveUnlockPassphraseInstruction(m.showCommand()),
	}
	if r := p.Replaced(); r != "" {
		m.unlock.done = append(m.unlock.done, credentials.UnlockKeyReplacedWarning(r))
	}
	return m
}

// removeUnlockKey removes the note: no agent, no passphrase, and the
// passphrase it named still opens the file.
func (m model) removeUnlockKey() model {
	res, err := m.creds.UnsetUnlockKey(m.credentialBase())
	if err != nil {
		m.unlock.err = err.Error()
		return m
	}
	m = m.adoptCredentialWrite(res.File)
	m.probeCredentialIdentity()
	if acts := m.unlockActions(); m.unlock.focus >= len(acts) {
		m.unlock.focus = len(acts) - 1
	}
	m.unlock.info = "removed the SSH unlock key — the passphrase is unchanged and still opens this file when typed at the prompt; set the same key here to bring the note back"
	return m
}

// UnlockShowNote is the page's standing line about the passphrase it never
// shows. show is the command spelled for this file.
func UnlockShowNote(show string) string {
	return "The passphrase is never shown here — `" + show + "` prints it, for saving in a password manager."
}

func (m model) viewCredUnlock() string {
	var b strings.Builder
	b.WriteString(m.crumb("How this file's credentials unlock") + "\n\n")
	warn := func(s string) {
		for _, l := range wrapTo(s, m.width) {
			b.WriteString(warnStyle.Render(l) + "\n")
		}
	}
	plain := func(s string) {
		for _, l := range wrapTo(s, m.width) {
			b.WriteString(l + "\n")
		}
	}
	if r, ok := m.unlockRow(); ok {
		for _, l := range wrapTo(packages.EscapeTerminal(r.text), m.width) {
			b.WriteString(l + "\n")
		}
		b.WriteString("\n")
	}

	if m.unlock.stage == unlockDone {
		for _, l := range m.unlock.done {
			plain(packages.EscapeTerminal(l))
			b.WriteString("\n")
		}
		b.WriteString(helpLine("enter", "back to the list"))
		return b.String()
	}

	warn("⚠ " + credentials.DedicatedKeySentence)
	if d := m.creds.UnlockDisclosure(); d != "" {
		warn("⚠ " + packages.EscapeTerminal(d))
	}
	b.WriteString("\n")

	if m.unlock.stage == unlockNeedCurrent {
		for _, n := range m.unlock.notes {
			plain(packages.EscapeTerminal(n))
		}
		plain("SSH key " + keyNamed(m.unlock.plan) + " checked. byre could not open this file with it, so it needs this file's current passphrase to re-wrap the identity under the key.")
		b.WriteString("\n" + cursorStyle.Render("▸ ") + "Current passphrase: " + m.unlock.curInput.View() + "\n")
		if m.unlock.err != "" {
			b.WriteString("\n" + m.errLine(m.unlock.err) + "\n")
		}
		b.WriteString("\n" + helpLine("enter", "set the key", "esc", "cancel (nothing written)"))
		return b.String()
	}

	for i, a := range m.unlockActions() {
		var line string
		switch a {
		case unlockSetKey:
			label := "Lock to SSH public key: "
			if m.credUnlock.HasKey {
				label = "Replace with SSH public key: "
			}
			line = label + m.unlock.keyInput.View()
		case unlockRemove:
			line = "Remove the SSH unlock key (the passphrase stays as it is)"
		case unlockRekey:
			line = "Change the passphrase (typed)…"
		}
		b.WriteString(cursorLine(i == m.unlock.focus, line) + "\n")
	}
	b.WriteString("\n")
	switch {
	case m.agent != nil:
		warn(agentWaitingLine(m.agent.key))
	case m.unlock.agentKnown && m.unlock.agentErr != "":
		warn("⚠ " + packages.EscapeTerminal(m.unlock.agentErr) + " — locking to a key needs your SSH agent; removing the key and changing the passphrase still work")
	}
	for _, n := range m.unlock.notes {
		plain(packages.EscapeTerminal(n))
	}
	if m.unlock.info != "" {
		plain(packages.EscapeTerminal(m.unlock.info))
	}
	if m.unlock.err != "" {
		b.WriteString(m.errLine(m.unlock.err) + "\n")
	}
	for _, l := range wrapTo(UnlockShowNote(m.showCommand()), m.width) {
		b.WriteString(dimStyle.Render(l) + "\n")
	}
	b.WriteString("\n" + helpLine("↑/↓", "move", "enter", "apply", "esc", "back"))
	return b.String()
}

// wrapTo is wrapLine for a frame whose width is not known yet: before the
// first WindowSizeMsg the width is zero, and a line is better whole than
// one cell wide.
func wrapTo(s string, w int) []string {
	if w <= 0 {
		return []string{s}
	}
	return wrapLine(s, w)
}

// keyInputWidth is the cells a pasted key line gets beside its label: the
// line is wider than most terminals, and the input scrolls to its cursor
// only when it knows its width. Zero (unbounded) before the first resize.
func keyInputWidth(termWidth int, label string) int {
	if w := termWidth - 3 - len(label); w > 8 {
		return w
	}
	return 0
}

// ---- the first-credential modal's SSH-key choice -------------------------------

// offeredUnlockKey is the key a file above this one names.
type offeredUnlockKey struct {
	key  credentials.UnlockKey
	from string
}

// credPassFocused is the modal's live input, nil on the choice row.
func (m *model) credPassFocused() *textinput.Model {
	switch {
	case m.credPassDone != "" || m.credPassOnChoice:
		return nil
	case m.credPassUseKey:
		return &m.credPassKeyInput
	}
	return &m.credPassInputs[m.credPassFocus]
}

// credPassStops is the modal's focus order: the choice row, then the inputs
// the choice shows.
func (m model) credPassStops() int {
	if m.credPassUseKey {
		return 2
	}
	return 3
}

// credPassStop is where focus is in credPassStops' order.
func (m model) credPassStop() int {
	switch {
	case m.credPassOnChoice:
		return 0
	case m.credPassUseKey:
		return 1
	}
	return 1 + m.credPassFocus
}

// focusCredPassStop moves focus to stop i of credPassStops' order.
func (m model) focusCredPassStop(i int) model {
	if in := m.credPassFocused(); in != nil {
		in.Blur()
	}
	m.credPassOnChoice = i == 0
	if i > 0 && !m.credPassUseKey {
		m.credPassFocus = i - 1
	}
	if in := m.credPassFocused(); in != nil {
		in.Focus()
	}
	return m
}

// submitCredPassKey starts the key check behind the modal's SSH-key choice.
func (m model) submitCredPassKey() (tea.Model, tea.Cmd) {
	key, err := credentials.ParsePastedUnlockKey([]string{m.credPassKeyInput.Value()})
	if err != nil {
		m.credPassErr = err.Error()
		return m, nil
	}
	if m.credPending == nil {
		m.mode = modeItem
		m.itemErr = "no credential value is waiting to be written"
		return m, nil
	}
	m.credPassErr = ""
	return m.startAgent(agentForMint, key)
}

// onMintKeyChecked is the modal's agent answer: a refusal stays in the
// modal (a typed passphrase still works), a checked key is written --
// minted under the passphrase it produced -- and then the modal says to
// save that passphrase.
func (m model) onMintKeyChecked(msg agentDoneMsg) model {
	if msg.err != nil {
		m.credPassErr = msg.err.Error()
		return m
	}
	if m.credPending == nil {
		m.mode = modeItem
		m.itemErr = "no credential value is waiting to be written"
		return m
	}
	p := *m.credPending
	m.credPassKeyInput.SetValue("")
	next := m.writeCredentialWith(p, "", msg.checked)
	if next.mode != modeList {
		return next // refused: writeCredential put the form back with the reason
	}
	next.mode = modeCredPass
	next.credPassDone = credentials.SaveUnlockPassphraseInstruction(next.showCommand())
	next.status = p.key + " — credential set in " + packages.DisplayPath(next.filePath) + ", locked to SSH key " + keyNamed(msg.checked) + "; applies at the next develop"
	return next
}
