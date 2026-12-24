package commands

// SSH unlock keys: a config file's credentials passphrase produced by an SSH
// agent instead of typed. The file keeps ONE lock, its passphrase; what is
// new is a way to obtain it -- the agent signs a fixed request with the key
// the file's unlock_key names, and the signature becomes the passphrase
// (internal/credentials owns that derivation). unlock_key is a note, not a
// lock: the passphrase it yields either opens the identity or does not.
//
// This file holds the agent session every surface shares (launch, the
// unlock-key verbs, rekey), the note edit that rides the identity write, and
// the `byre credentials unlock-key` verbs.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/pjlsergeant/byre/internal/builtins"
	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/hostopen"
	"github.com/pjlsergeant/byre/internal/packages"
	"github.com/pjlsergeant/byre/internal/project"
	"github.com/pjlsergeant/byre/internal/tomldoc"
)

// The agent bounds. Vars only for the test seam: a suite that waits out a
// silent agent shortens them rather than paying a minute per case.
var (
	// agentConnectBound is one deadline shared by the dial and the key
	// list: a forwarded socket gone stale looks like an agent that never
	// answers, and a launch must not hang on it.
	agentConnectBound = 2 * time.Second
	// agentSignBound bounds one signature at the verbs, and the whole agent
	// pass at launch: long enough for a human to approve in a password
	// manager, short enough that a forgotten prompt does not hold a launch.
	agentSignBound = 60 * time.Second
	// agentDial is the connection seam; tests serve an in-process agent.
	agentDial = credentials.DialAgent
)

// agentSocketEnv names the agent's socket. The path is the user's own
// environment, and reaching it is a dial (a net call), not a filesystem
// read: nothing here opens it as a file.
const agentSocketEnv = "SSH_AUTH_SOCK"

// outsideText renders text byre did not write -- the key comment whoever
// added the key to the agent chose, a socket path from the environment --
// bounded and terminal-escaped.
func outsideText(s string) string {
	return packages.EscapeTerminal(credentials.Echo(s))
}

// errNoAgent is an unset SSH_AUTH_SOCK: no agent to ask.
var errNoAgent = errors.New("no SSH agent reachable")

// agentSession is one connection to the user's SSH agent and the keys it
// listed, for as long as one operation needs it. Closed when it ends; after
// a timeout it is closed early, so a late answer is never read.
type agentSession struct {
	conn credentials.AgentConn
	keys []*agent.Key
}

// openAgentSession connects and lists keys within agentConnectBound. The
// error is the one line a surface prints (launch) or returns (the verbs).
func openAgentSession() (*agentSession, error) {
	return openAgentSessionBy(time.Now().Add(agentConnectBound))
}

// openAgentSessionBy is openAgentSession with the connect deadline clamped
// to by: an operation with a total budget spends its connect time out of
// that budget, not on top of it.
func openAgentSessionBy(by time.Time) (*agentSession, error) {
	socket := os.Getenv(agentSocketEnv)
	if socket == "" {
		return nil, errNoAgent
	}
	deadline := time.Now().Add(agentConnectBound)
	if by.Before(deadline) {
		deadline = by
	}
	conn, err := agentDial(socket, deadline)
	if err != nil {
		return nil, agentSilent(socket)
	}
	keys, err := conn.List()
	if err != nil {
		conn.Close()
		return nil, agentSilent(socket)
	}
	return &agentSession{conn: conn, keys: keys}, nil
}

func agentSilent(socket string) error {
	return fmt.Errorf("the SSH agent at %s did not answer", outsideText(socket))
}

func (a *agentSession) close() {
	if a != nil && a.conn != nil {
		a.conn.Close()
		a.conn = nil
	}
}

// holds reports whether the agent listed key, with the agent's comment.
func (a *agentSession) holds(key credentials.UnlockKey) (comment string, ok bool) {
	k, ok := credentials.AgentHolds(a.keys, key)
	if !ok {
		return "", false
	}
	return k.Comment, true
}

// agentOutcome is what one signature request came to.
type agentOutcome int

const (
	agentSigned       agentOutcome = iota
	agentRefused                   // the agent said no, or failed
	agentTimedOut                  // the deadline passed; the session is closed
	agentBadSignature              // signed, and the signature does not verify
)

// sign asks for one signature by deadline. The x/crypto client folds a
// deadline's timeout into a plain error, so a timeout is judged by the
// clock; the session is closed then, because a half-read reply leaves the
// connection unusable and a late answer must not be taken.
func (a *agentSession) sign(key credentials.UnlockKey, deadline time.Time) (*ssh.Signature, agentOutcome, error) {
	if a.conn == nil {
		return nil, agentTimedOut, errors.New("the SSH agent connection is closed")
	}
	if err := a.conn.SetDeadline(deadline); err != nil {
		return nil, agentRefused, err
	}
	sig, err := credentials.SignUnlockRequest(a.conn, key)
	if err != nil {
		if !time.Now().Before(deadline) {
			a.close()
			return nil, agentTimedOut, err
		}
		return nil, agentRefused, err
	}
	return sig, agentSigned, nil
}

// passphrase asks for one signature and derives the passphrase from it.
func (a *agentSession) passphrase(key credentials.UnlockKey, deadline time.Time) (string, agentOutcome, error) {
	sig, out, err := a.sign(key, deadline)
	if err != nil {
		return "", out, err
	}
	pw, err := credentials.PassphraseFromSignature(key, sig)
	if err != nil {
		return "", agentBadSignature, err
	}
	return pw, agentSigned, nil
}

// keyWords names a key with the agent's comment when there is one, as the
// lines that have just asked the agent print it.
func keyWords(key credentials.UnlockKey, comment string) string {
	if comment == "" {
		return key.Fingerprint()
	}
	return key.Fingerprint() + " " + outsideText(comment)
}

// unlockNoteEdit is what an identity write does to the file's unlock_key:
// leave it byte-for-byte alone, set it, or remove it. It rides the same
// mutation as the identity, so the passphrase and the note naming where it
// comes from never land in different writes.
type unlockNoteEdit struct {
	op  unlockNoteOp
	key credentials.UnlockKey
}

type unlockNoteOp int

const (
	unlockNoteKeep unlockNoteOp = iota
	unlockNoteSet
	unlockNoteRemove
)

func (e unlockNoteEdit) apply(doc *tomldoc.Doc) error {
	switch e.op {
	case unlockNoteSet:
		return doc.SetKey(credentialsTable, config.UnlockKeyField, strconv.Quote(e.key.String()))
	case unlockNoteRemove:
		return doc.RemoveKey(credentialsTable, config.UnlockKeyField)
	}
	return nil
}

// unlockKeyRepair is the repair a malformed or stale note names, spelled
// for the file it sits in.
func unlockKeyRepair(file string) string {
	if config.CredentialRepair(file, "") == config.TemplateCredentialRepair {
		return config.TemplateCredentialRepair
	}
	return fmt.Sprintf("%s, or %s", config.CredentialRepair(file, "unlock-key unset"), config.CredentialRepair(file, "unlock-key set '<public key>'"))
}

// unlockKeyDiagnosticLine is a malformed note's carried diagnostic with its
// repair.
func unlockKeyDiagnosticLine(file, diag string) string {
	return diag + " — repair: " + unlockKeyRepair(file)
}

// unlockKeyWholeFileDisclosure is unlock-key set's warning for a layer or
// the global config: the value-write disclosures speak of changing a value,
// and this changes how every credential in the file opens.
func unlockKeyWholeFileDisclosure(t credTarget) string {
	switch {
	case t.file == "default":
		return fmt.Sprintf("%s global config (%s) unlocks — every project on this machine takes its credentials", UnlockKeyWholeFile, t.path)
	case t.file != "project":
		return fmt.Sprintf("%s %s (%s) unlocks, for every project extending it", UnlockKeyWholeFile, t.label, t.path)
	}
	return ""
}

// UnlockKeyWholeFile is the stable fragment of that warning.
const UnlockKeyWholeFile = "this changes how the whole"

// checkUnlockKey is the check every write that locks a file to a key makes
// first: the agent holds it, it signs the same way twice, and the signature
// verifies. Returns the derived passphrase. Two approvals on an agent that
// prompts per request; the help says so.
func checkUnlockKey(s Streams, sess *agentSession, key credentials.UnlockKey) (string, error) {
	comment, ok := sess.holds(key)
	if !ok {
		return "", fmt.Errorf("SSH unlock key %s is not in your agent — add it (ssh-add, or your password manager's SSH agent) and run this again; nothing was written", key.Fingerprint())
	}
	dataf(s.Err, "byre: asking your SSH agent to sign twice with key %s, to check it signs the same way each time (Ctrl-C stops; nothing is written until both are in).\n", escaped(keyWords(key, comment)))
	deadline := time.Now().Add(agentSignBound)
	first, out, err := sess.sign(key, deadline)
	if err != nil {
		return "", agentVerbFailure(key, out, err)
	}
	deadline = time.Now().Add(agentSignBound)
	second, out, err := sess.sign(key, deadline)
	if err != nil {
		return "", agentVerbFailure(key, out, err)
	}
	if string(first.Blob) != string(second.Blob) || first.Format != second.Format {
		return "", fmt.Errorf("SSH key %s signed the same request two different ways — %s; nothing was written", key.Fingerprint(), UnlockKeyNotRepeatable)
	}
	pw, err := credentials.PassphraseFromSignature(key, first)
	if err != nil {
		return "", agentVerbFailure(key, agentBadSignature, err)
	}
	return pw, nil
}

// UnlockKeyNotRepeatable is the stable fragment of the refusal of a key
// whose signatures differ: such a key cannot produce a passphrase.
const UnlockKeyNotRepeatable = "a key that does not sign the same way every time cannot produce a passphrase"

// agentFailure names a failed signature request.
func agentFailure(key credentials.UnlockKey, out agentOutcome, err error) error {
	switch out {
	case agentTimedOut:
		return fmt.Errorf("the SSH agent did not answer for key %s within %s", key.Fingerprint(), agentSignBound)
	case agentBadSignature:
		return fmt.Errorf("the SSH agent returned a signature for key %s that does not verify — the agent is at fault", key.Fingerprint())
	}
	return fmt.Errorf("the SSH agent refused to sign with key %s (%v)", key.Fingerprint(), err)
}

// agentVerbFailure is a failed signature at a writing verb: nothing is
// written.
func agentVerbFailure(key credentials.UnlockKey, out agentOutcome, err error) error {
	return fmt.Errorf("%w — nothing was written", agentFailure(key, out, err))
}

// CredentialsUnlockKeySet implements `byre credentials unlock-key set <public
// key>`: make the file's passphrase the one the key produces, and record the
// key in the file so byre knows which to ask. The identity does not change,
// so every value row stays byte-identical.
func CredentialsUnlockKeySet(s Streams, projectDir string, keyArgs []string, global bool, layer string) error {
	key, err := credentials.ParsePastedUnlockKey(keyArgs)
	if err != nil {
		return err
	}
	t, err := credentialTarget(projectDir, global, layer)
	if err != nil {
		return err
	}
	f, err := readCredTarget(t)
	if err != nil {
		return err
	}
	if !f.hasBlock {
		return fmt.Errorf("%s (%s) has no [credentials] block yet — set its first credential locked to the key instead: %s", t.label, t.path,
			config.CredentialRepair(t.file, "set KEY --unlock-key '<public key>'"))
	}
	fmt.Fprintf(s.Err, "byre: %s\n", credentials.DedicatedKeySentence)
	if d := unlockKeyWholeFileDisclosure(t); d != "" {
		dataf(s.Err, "byre: %s\n", d)
	}
	sess, err := openAgentSession()
	if err != nil {
		return fmt.Errorf("%v — nothing was written", err)
	}
	defer sess.close()
	p, err := planUnlockKeySet(s, sess, t, f, key, func(format string, args ...any) {
		dataf(s.Err, "byre: "+format+"\n", args...)
	})
	if err != nil {
		return err
	}
	if p.inForce {
		dataf(s.Err, "byre: the %s (%s) already unlocks with SSH key %s — nothing to write.\n", t.label, t.path, key.Fingerprint())
		return nil
	}
	if p.id == nil {
		if !s.TTY {
			return fmt.Errorf("%s (%s) needs its current passphrase, and there is no terminal to prompt on — nothing was written", t.label, t.path)
		}
		cur, err := readPassphrase(s.Err, "current passphrase for "+t.label+": ")
		if err != nil {
			return err
		}
		if err := p.openWith(t, cur); err != nil {
			return err
		}
	}
	if _, err := writeUnlockKeySet(s, t, p); err != nil {
		return err
	}
	dataf(s.Err, "byre: the %s (%s) now unlocks with SSH key %s. The identity is unchanged, so every value row is untouched.\n", t.label, t.path, key.Fingerprint())
	fmt.Fprintf(s.Err, "byre: %s\n", credentials.SaveUnlockPassphraseInstruction(config.CredentialRepair(t.file, "unlock-key show")))
	if r := p.Replaced(); r != "" {
		dataf(s.Err, "byre: %s\n", credentials.UnlockKeyReplacedWarning(r))
	}
	return nil
}

// checkedUnlockKey is a key the agent has just signed with twice, the same
// way, and the passphrase that signature produced. It is the editor's
// configui.CheckedUnlockKey: the editor holds it between the agent's answer
// and the write and can read only the key's name, so the passphrase reaches
// no field the editor renders.
type checkedUnlockKey struct {
	key        credentials.UnlockKey
	comment    string
	passphrase string
}

func (c *checkedUnlockKey) Fingerprint() string { return c.key.Fingerprint() }

// Comment is the agent's comment for the key, bounded and terminal-escaped:
// whoever added the key to the agent wrote it.
func (c *checkedUnlockKey) Comment() string { return outsideText(c.comment) }

// mint is a new identity under the passphrase the key produces: the
// first-credential path with an SSH unlock key.
func (c *checkedUnlockKey) mint() ([]byte, string, error) {
	return credentials.NewIdentity(c.passphrase)
}

// checkUnlockKeyFor is checkUnlockKey keeping what a later write needs: the
// key, the agent's comment and the derived passphrase.
func checkUnlockKeyFor(s Streams, sess *agentSession, key credentials.UnlockKey) (*checkedUnlockKey, error) {
	pw, err := checkUnlockKey(s, sess, key)
	if err != nil {
		return nil, err
	}
	comment, _ := sess.holds(key)
	return &checkedUnlockKey{key: key, comment: comment, passphrase: pw}, nil
}

// unlockKeySetPlan is unlock-key set's work up to the write: the key
// checked, and the file's identity opened when byre could open it without
// asking. It is the editor's configui.UnlockKeyPlan as well, so the editor
// and the command make the same decisions in the same order.
type unlockKeySetPlan struct {
	checkedUnlockKey
	f credFile // the file the plan was made against; the write is held to it
	// id is the file's identity, opened; nil means the write needs the
	// file's current passphrase typed.
	id *credentials.Identity
	// lockedToKey: the derived passphrase already opens the file, so the
	// identity bytes stay exactly as they are and only the note is written.
	lockedToKey bool
	// inForce: locked to the key AND naming it -- nothing to write.
	inForce bool
	notes   []string
}

func (p *unlockKeySetPlan) InForce() bool      { return p.inForce }
func (p *unlockKeySetPlan) NeedsCurrent() bool { return !p.inForce && p.id == nil }
func (p *unlockKeySetPlan) Notes() []string    { return p.notes }

// Replaced is the fingerprint of a DIFFERENT key the file names now, which
// this write replaces; "" when there is none.
func (p *unlockKeySetPlan) Replaced() string {
	if p.f.block.HasUnlockKey && !p.f.block.UnlockKey.Equal(p.key) {
		return p.f.block.UnlockKey.Fingerprint()
	}
	return ""
}

// planUnlockKeySet checks key (held, signs the same way twice, verifies)
// and then finds the file's CURRENT passphrase, first that opens it: the one
// just derived (the file may already be locked to it with the note missing
// or wrong -- the way back after unset), then the one the key the file names
// now produces, if the agent holds it. A prompt is the caller's: the
// command reads a terminal, the editor a masked field. A wrong derived
// passphrase is not an error -- it is the stale note this repairs -- so say
// reports it and the plan carries on. A corrupt identity is fatal.
func planUnlockKeySet(s Streams, sess *agentSession, t credTarget, f credFile, key credentials.UnlockKey, say func(format string, args ...any)) (*unlockKeySetPlan, error) {
	c, err := checkUnlockKeyFor(s, sess, key)
	if err != nil {
		return nil, err
	}
	p := &unlockKeySetPlan{checkedUnlockKey: *c, f: f}
	note := func(format string, args ...any) {
		p.notes = append(p.notes, fmt.Sprintf(format, dataArgs(args)...))
		say(format, args...)
	}
	id, err := credentials.UnwrapIdentity(f.block.Identity, c.passphrase)
	if err != nil && !errors.Is(err, credentials.ErrBadPassphrase) {
		return nil, fmt.Errorf("%s (%s): %w — nothing was written", t.label, t.path, err)
	}
	if err == nil {
		p.id, p.lockedToKey = id, true
		p.inForce = f.block.HasUnlockKey && f.block.UnlockKey.Equal(key) && f.block.UnlockKeyRaw == key.String()
		return p, nil
	}
	if f.block.HasUnlockKey && !f.block.UnlockKey.Equal(key) {
		old := f.block.UnlockKey
		if comment, ok := sess.holds(old); ok {
			say("asking your SSH agent for the current passphrase (key %s, named by this file; Ctrl-C stops).", escaped(keyWords(old, comment)))
			pw, out, err := sess.passphrase(old, time.Now().Add(agentSignBound))
			if out == agentTimedOut {
				// An approval prompt may still be showing: the flow ends
				// here rather than moving on to a prompt of its own.
				return nil, agentVerbFailure(old, out, err)
			}
			if err == nil {
				id, uerr := credentials.UnwrapIdentity(f.block.Identity, pw)
				if uerr == nil {
					p.id = id
					return p, nil
				}
				if !errors.Is(uerr, credentials.ErrBadPassphrase) {
					return nil, fmt.Errorf("%s (%s): %w — nothing was written", t.label, t.path, uerr)
				}
				note("the passphrase SSH key %s produces does not open this file — the note naming it is stale.", old.Fingerprint())
			} else {
				note("%v", agentFailure(old, out, err))
			}
		} else {
			note("SSH key %s, which this file names, is not in your agent.", old.Fingerprint())
		}
	}
	if f.block.HasUnlockKey && f.block.UnlockKey.Equal(key) {
		note("the passphrase SSH key %s produces does not open this file, though the file names it — its passphrase was changed another way; this repairs the note.", key.Fingerprint())
	}
	if f.block.UnlockKeyDiagnostic != "" {
		note("%s", f.block.UnlockKeyDiagnostic)
	}
	return p, nil
}

// openWith opens the plan's identity with the file's typed current
// passphrase.
func (p *unlockKeySetPlan) openWith(t credTarget, current string) error {
	id, err := credentials.UnwrapIdentity(p.f.block.Identity, current)
	if err != nil {
		if errors.Is(err, credentials.ErrBadPassphrase) {
			return fmt.Errorf("%s (%s): wrong passphrase — nothing was written", t.label, t.path)
		}
		return fmt.Errorf("%s (%s): %w — nothing was written", t.label, t.path, err)
	}
	p.id = id
	return nil
}

// writeUnlockKeySet is unlock-key set's one compare-and-swap, held to the
// file the plan was made against: re-wrap the identity under the derived
// passphrase (unless it is already wrapped under it) and write unlock_key,
// together. All agent and scrypt work is done before the lock is taken.
func writeUnlockKeySet(s Streams, t credTarget, p *unlockKeySetPlan) ([]byte, error) {
	if p.id == nil {
		return nil, fmt.Errorf("%s (%s): the current passphrase is needed before the SSH unlock key can be set — nothing was written", t.label, t.path)
	}
	var wrapped []byte
	if !p.lockedToKey {
		var err error
		if wrapped, err = p.id.Rewrap(p.passphrase); err != nil {
			return nil, err
		}
	}
	return writeRekeyedBlock(s, t, p.f, p.id.Recipient(), wrapped, unlockNoteEdit{op: unlockNoteSet, key: p.key})
}

// CredentialsUnlockKeyUnset implements `byre credentials unlock-key unset`:
// remove the note. The passphrase is unchanged; byre just stops asking the
// agent for it. Also the repair for a malformed unlock_key.
func CredentialsUnlockKeyUnset(s Streams, projectDir string, global bool, layer string) error {
	t, err := credentialTarget(projectDir, global, layer)
	if err != nil {
		return err
	}
	f, err := readCredTarget(t)
	if err != nil {
		return err
	}
	if !f.hasBlock {
		dataf(s.Err, "byre: the %s (%s) has no [credentials] block — nothing to unset.\n", t.label, t.path)
		return nil
	}
	if !f.block.UnlockKeyPresent {
		dataf(s.Err, "byre: the %s (%s) names no SSH unlock key — nothing to unset.\n", t.label, t.path)
		return nil
	}
	if _, err := writeUnlockKeyUnset(s, t, f); err != nil {
		return err
	}
	dataf(s.Err, "byre: removed the SSH unlock key from the %s (%s). Its passphrase is unchanged and still opens the file when pasted at the prompt; %s with the same key brings the note back, and %s changes the passphrase.\n",
		t.label, t.path, escaped(config.CredentialRepair(t.file, "unlock-key set '<public key>'")), escaped(config.CredentialRepair(t.file, "rekey")))
	return nil
}

// writeUnlockKeyUnset is unlock-key unset's one write: the note goes, the
// identity and every row stay byte-for-byte.
func writeUnlockKeyUnset(s Streams, t credTarget, f credFile) ([]byte, error) {
	return writeCredTarget(s, t, f, unlockNoteEdit{op: unlockNoteRemove}.apply)
}

// UnlockKeyShowSecretWarning is said beside every passphrase show prints.
const UnlockKeyShowSecretWarning = "this is the passphrase of every file locked to this SSH key, and it opens them on any machine — do not run this where output is logged or recorded"

// CredentialsUnlockKeyShow implements `byre credentials unlock-key show`:
// print the file's passphrase, for saving where no agent will be (a phone).
// It checks the passphrase opens this file before printing anything; any
// other outcome prints nothing on stdout.
func CredentialsUnlockKeyShow(s Streams, projectDir string, global bool, layer string) error {
	t, err := credentialTarget(projectDir, global, layer)
	if err != nil {
		return err
	}
	f, err := readCredTarget(t)
	if err != nil {
		return err
	}
	switch {
	case !f.hasBlock:
		return fmt.Errorf("%s (%s) has no [credentials] block — there is no passphrase to show", t.label, t.path)
	case !f.block.UnlockKeyPresent:
		return fmt.Errorf("%s (%s) names no SSH unlock key — its passphrase is a typed one, which byre cannot show", t.label, t.path)
	case !f.block.HasUnlockKey:
		return errors.New(unlockKeyDiagnosticLine(t.file, f.block.UnlockKeyDiagnostic))
	}
	key := f.block.UnlockKey
	sess, err := openAgentSession()
	if err != nil {
		return err
	}
	defer sess.close()
	comment, ok := sess.holds(key)
	if !ok {
		return fmt.Errorf("SSH unlock key %s (named by the %s) is not in your agent", key.Fingerprint(), t.label)
	}
	dataf(s.Err, "byre: asking your SSH agent for the passphrase (key %s; Ctrl-C stops).\n", escaped(keyWords(key, comment)))
	pw, out, err := sess.passphrase(key, time.Now().Add(agentSignBound))
	if err != nil {
		return agentFailure(key, out, err)
	}
	if _, err := credentials.UnwrapIdentity(f.block.Identity, pw); err != nil {
		if errors.Is(err, credentials.ErrBadPassphrase) {
			return fmt.Errorf("the passphrase SSH key %s produces does not open the %s (%s) — its note is stale, so nothing is shown; %s", key.Fingerprint(), t.label, t.path, unlockKeyRepair(t.file))
		}
		return fmt.Errorf("%s (%s): %w", t.label, t.path, err)
	}
	fmt.Fprintf(s.Err, "byre: %s.\n", UnlockKeyShowSecretWarning)
	line := pw + "\n"
	n, werr := io.WriteString(s.Out, line)
	if werr == nil && n != len(line) {
		werr = io.ErrShortWrite
	}
	if werr != nil {
		// A caller that saves the output (a pipe into a password manager)
		// must not take a partial line for the passphrase. The writer's
		// own error text is never shown: it can echo any piece of what it
		// was given.
		return errors.New(UnlockKeyShowWriteFailed)
	}
	return nil
}

// UnlockKeyShowWriteFailed is show's whole message for a failed write.
const UnlockKeyShowWriteFailed = "writing the passphrase to stdout failed — what was written is not the passphrase and nothing was saved; run this again"

// unlockKeyHolder is one config file `unlock-key where` inspected.
type unlockKeyHolder struct {
	label, path string
	raw         []byte
	readErr     error
	// problem is a catalog problem with a file that was still read: it is
	// said beside whatever the block names.
	problem string
}

// CredentialsUnlockKeyWhere implements `byre credentials unlock-key where
// [<public key>]`: every config file on this machine that names a key -- the
// global file, every layer, every stored project, and templates carrying a
// block. Read only; it asks the agent nothing. A file byre could not read is
// listed as such, never skipped: after a leak a file byre cannot read is one
// the user must look at.
func CredentialsUnlockKeyWhere(s Streams, keyArgs []string) error {
	var filter *credentials.UnlockKey
	if len(keyArgs) > 0 {
		k, err := credentials.ParsePastedUnlockKey(keyArgs)
		if err != nil {
			return err
		}
		filter = &k
	}
	home, err := project.Home()
	if err != nil {
		return err
	}
	listed := 0
	for _, h := range unlockKeyHolders(home) {
		if h.readErr != nil {
			dataf(s.Out, "%s\t%s\tcould not inspect: %v\n", h.label, h.path, h.readErr)
			listed++
			continue
		}
		also := ""
		if h.problem != "" {
			also = "; " + h.problem
		}
		b, has, err := config.ParseCredentialsBlock(h.raw)
		switch {
		case err != nil:
			dataf(s.Out, "%s\t%s\tcannot read its [credentials] block: %v%s\n", h.label, h.path, err, also)
			listed++
		case !has || !b.UnlockKeyPresent:
			if h.problem != "" && filter == nil {
				dataf(s.Out, "%s\t%s\tnames no SSH unlock key%s\n", h.label, h.path, also)
				listed++
			}
		case !b.HasUnlockKey:
			dataf(s.Out, "%s\t%s\t%s%s\n", h.label, h.path, b.UnlockKeyDiagnostic, also)
			listed++
		case filter == nil || filter.Equal(b.UnlockKey):
			dataf(s.Out, "%s\t%s\t%s%s\n", h.label, h.path, b.UnlockKey.Fingerprint(), also)
			listed++
		}
	}
	if listed == 0 {
		if filter != nil {
			dataf(s.Out, "no config file on this machine names SSH key %s.\n", filter.Fingerprint())
		} else {
			fmt.Fprintln(s.Out, "no config file on this machine names an SSH unlock key.")
		}
	}
	return nil
}

// unlockKeyHolders is every config file a launch on this machine could
// load: the global file, every layer directory (a symlinked one included,
// since loading a layer follows the link where ListLayers does not), every
// stored project, and the catalog's templates.
func unlockKeyHolders(home string) []unlockKeyHolder {
	var out []unlockKeyHolder
	read := func(label, path string, follow bool) {
		raw, err := hostopen.ReadFileBounded(path, follow, config.MaxConfigBytes)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		out = append(out, unlockKeyHolder{label: label, path: path, raw: raw, readErr: err})
	}
	read("global config", filepath.Join(home, "default.config"), true)

	layersDir := config.LayersDir(home)
	if entries, err := hostopen.PlainReadDir(layersDir, hostopen.StoreOwned); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			out = append(out, unlockKeyHolder{label: "layers", path: layersDir, readErr: err})
		}
	} else {
		for _, e := range entries {
			name := e.Name()
			path := filepath.Join(layersDir, name, config.LayerConfigName)
			switch {
			case e.IsDir():
				read("layer "+name, path, true)
			case e.Type()&fs.ModeSymlink != 0:
				// A layer a launch follows the link to. One whose target
				// cannot be read is listed, since a launch could still try it.
				raw, err := hostopen.ReadFileBounded(path, true, config.MaxConfigBytes)
				out = append(out, unlockKeyHolder{label: "layer " + name, path: path, raw: raw, readErr: err})
			}
		}
	}

	if ids, err := knownProjectIDs(home); err != nil {
		out = append(out, unlockKeyHolder{label: "projects", path: filepath.Join(home, "projects"), readErr: err})
	} else {
		for _, id := range ids {
			// follow=false: the store project dir is what --self-edit mounts.
			read("project "+id, filepath.Join(home, "projects", id, config.ProjectConfigName), false)
		}
	}

	// Every template row, the ones the catalog marks invalid or in conflict
	// included: such a file still sits on this machine with whatever block
	// it carries, and after a leak it is one more file to look at. A catalog
	// that will not load at all is an entry of its own, not a silent
	// absence of templates.
	cat, err := whereCatalog(home)
	switch {
	case err != nil:
		out = append(out, unlockKeyHolder{label: "templates", path: filepath.Join(home, packages.StoreSubdir(packages.KindTemplate)), readErr: fmt.Errorf("the package catalog did not load: %w", err)})
	case cat != nil:
		for _, ent := range cat.List(packages.KindTemplate) {
			path := "(bundled)"
			if ent.Dir != "" {
				path = filepath.Join(ent.Dir, ent.Primary)
			}
			raw, err := ent.ReadPrimary()
			switch ent.Provenance {
			case packages.ProvInvalid, packages.ProvConflict:
				// What its block names is still worth knowing; the catalog's
				// problem rides beside it, or stands alone when the primary
				// cannot be read.
				problem := fmt.Sprintf("the catalog cannot load it (%s): %s", ent.Provenance, ent.Reason)
				if err != nil {
					out = append(out, unlockKeyHolder{label: "template " + ent.ID, path: path, readErr: errors.New(problem)})
				} else {
					out = append(out, unlockKeyHolder{label: "template " + ent.ID, path: path, raw: raw, problem: problem})
				}
				continue
			}
			out = append(out, unlockKeyHolder{label: "template " + ent.ID, path: path, raw: raw, readErr: err})
		}
	}
	return out
}

// whereCatalog is the catalog `where` walks; a var so a test can make it
// fail.
var whereCatalog = builtins.LoadCatalogRaw

// credentialUnlockNote is what one cascade file's block says today about how
// it unlocks: by a typed passphrase, by naming an SSH key, or a diagnostic.
// It is what the file SAYS -- the note is not checked until an unlock.
type credentialUnlockNote struct {
	File string // cascade label
	// Unlock is "passphrase" or "ssh-key"; empty with Error set.
	Unlock string
	Key    string // the fingerprint, for "ssh-key"
	Error  string // a block that does not parse, or a malformed note
}

const (
	unlockByPassphrase = "passphrase"
	unlockBySSHKey     = "ssh-key"
)

// credentialUnlockNotes walks every cascade file that carries a block,
// contributing a row or not. EncryptedRows cannot answer this: it skips a
// file with no winning row and fails the whole cascade on one bad block.
func credentialUnlockNotes(files []config.CascadeFile) []credentialUnlockNote {
	var out []credentialUnlockNote
	for _, f := range files {
		b, has, err := config.ParseCredentialsBlock(f.Raw)
		switch {
		case err != nil:
			out = append(out, credentialUnlockNote{File: f.Label, Error: "cannot read its [credentials] block: " + err.Error()})
		case !has:
		case b.HasUnlockKey:
			out = append(out, credentialUnlockNote{File: f.Label, Unlock: unlockBySSHKey, Key: b.UnlockKey.Fingerprint()})
		case b.UnlockKeyDiagnostic != "":
			out = append(out, credentialUnlockNote{File: f.Label, Error: unlockKeyDiagnosticLine(f.Label, b.UnlockKeyDiagnostic)})
		default:
			out = append(out, credentialUnlockNote{File: f.Label, Unlock: unlockByPassphrase})
		}
	}
	return out
}

// words renders the note the way `credentials list` and status speak it.
func (n credentialUnlockNote) words() string {
	switch {
	case n.Error != "":
		return n.Error
	case n.Unlock == unlockBySSHKey:
		return "names SSH key " + n.Key
	}
	return "passphrase"
}

// unlockKeyAbove is the key a new identity in t is offered: the nearest
// file ABOVE t that names one. "Above" is the files that apply before it --
// for a project config the global file and the layers and template it uses,
// for a layer the global file. None of those can be written from inside a
// box, whereas a project config can be under --self-edit, so a key named
// only in the file itself is never offered and a box cannot plant one.
func unlockKeyAbove(t credTarget) (credentials.UnlockKey, string, bool) {
	if t.above == nil {
		return credentials.UnlockKey{}, "", false
	}
	files := t.above()
	for i := len(files) - 1; i >= 0; i-- {
		if files[i].Path == t.path {
			// The file being written is not above itself, wherever the
			// walk puts it.
			continue
		}
		b, has, err := config.ParseCredentialsBlock(files[i].Raw)
		if err != nil || !has || !b.HasUnlockKey {
			continue
		}
		name := credentialFileName(files[i].Label)
		if files[i].Path != "" {
			name += " (" + files[i].Path + ")"
		}
		return b.UnlockKey, name, true
	}
	return credentials.UnlockKey{}, "", false
}

// mintUnlockKeyIdentity is the first-credential path with an SSH unlock key:
// the identity is minted under the passphrase the key produces, after the
// same check unlock-key set makes. Returns the wrapped identity and its
// recipient.
func mintUnlockKeyIdentity(s Streams, t credTarget, key credentials.UnlockKey) ([]byte, string, error) {
	fmt.Fprintf(s.Err, "byre: %s\n", credentials.DedicatedKeySentence)
	// The value disclosure already printed speaks of one value; a key
	// chosen here decides how every credential this file will hold opens.
	if d := unlockKeyWholeFileDisclosure(t); d != "" {
		dataf(s.Err, "byre: %s\n", d)
	}
	sess, err := openAgentSession()
	if err != nil {
		return nil, "", fmt.Errorf("%v — nothing was written", err)
	}
	defer sess.close()
	c, err := checkUnlockKeyFor(s, sess, key)
	if err != nil {
		return nil, "", err
	}
	return c.mint()
}

// unlockByAgent is the launch's agent pass: before any prompt, ask the SSH
// agent for the passphrase of each distinct key named by a file that is
// still locked, in cascade order, and try it on the files naming that key.
//
// One connection, closed when the pass ends; the pass ends as soon as
// nothing is locked or agentSignBound has passed in total. Agent trouble
// never fails it -- each case is one line and the files stay locked for the
// prompt (or, in ssh-agent mode, for the caller's refusal). A damaged
// identity is different: tryPassphrase's real error stops the launch, as it
// does for a typed passphrase.
//
// A key's passphrase is tried only on the files that name that key: the
// passphrase is per key, so trying it elsewhere could only open a file by
// accident, and byre would then say a file opened by a key it does not name.
func unlockByAgent(s Streams, groups []config.CredentialFile, open unlockedFiles) error {
	type namedKey struct {
		key credentials.UnlockKey
		by  config.CredentialFile // the root-most file naming it
	}
	var keys []namedKey
	for _, g := range groups {
		if open[g.Label] != nil || !g.Block.HasUnlockKey {
			continue
		}
		if !slices.ContainsFunc(keys, func(n namedKey) bool { return n.key.Equal(g.Block.UnlockKey) }) {
			keys = append(keys, namedKey{key: g.Block.UnlockKey, by: g})
		}
	}
	if len(keys) == 0 {
		return nil
	}
	// One budget for the whole pass, set before the connection: the dial
	// and the key list spend from it, and so does everything after.
	end := time.Now().Add(agentSignBound)
	sess, err := openAgentSessionBy(end)
	if err != nil {
		dataf(s.Err, "byre: %v\n", err)
		return nil
	}
	defer sess.close()
	for _, n := range keys {
		var naming []config.CredentialFile
		for _, g := range groups {
			if open[g.Label] == nil && g.Block.HasUnlockKey && g.Block.UnlockKey.Equal(n.key) {
				naming = append(naming, g)
			}
		}
		if len(naming) == 0 {
			continue
		}
		if !time.Now().Before(end) {
			dataf(s.Err, "byre: the SSH agent pass ran out of time (%s) — ending it.\n", agentSignBound)
			return nil
		}
		comment, held := sess.holds(n.key)
		if !held {
			dataf(s.Err, "byre: SSH unlock key %s (named by %s) is not in your agent.\n", n.key.Fingerprint(), credentialFileName(n.by.Label))
			continue
		}
		dataf(s.Err, "byre: asking your SSH agent for the passphrase (key %s, named by %s; Ctrl-C stops the launch, %s= skips this)\n",
			escaped(keyWords(n.key, comment)), credentialFileName(n.by.Label), agentSocketEnv)
		pw, out, err := sess.passphrase(n.key, end)
		switch {
		case out == agentTimedOut:
			dataf(s.Err, "byre: the SSH agent did not answer within %s — ending the agent pass (an approval prompt may still be showing; its answer is discarded).\n", agentSignBound)
			return nil
		case out == agentBadSignature:
			dataf(s.Err, "byre: the SSH agent returned a signature for key %s that does not verify — the agent is at fault.\n", n.key.Fingerprint())
			continue
		case err != nil:
			dataf(s.Err, "byre: the SSH agent refused to sign with key %s (%v).\n", n.key.Fingerprint(), err)
			continue
		}
		// Each file is a key derivation, so the budget is checked before
		// each one: a spent budget ends the pass rather than running it on
		// file by file. One derivation in flight can overrun it.
		for _, g := range naming {
			if !time.Now().Before(end) {
				dataf(s.Err, "byre: the SSH agent pass ran out of time (%s) — ending it.\n", agentSignBound)
				return nil
			}
			if err := tryPassphrase(pw, []config.CredentialFile{g}, open); err != nil {
				return err
			}
		}
		openedAny := false
		var still []config.CredentialFile
		for _, g := range naming {
			u := open[g.Label]
			if u == nil {
				still = append(still, g)
				continue
			}
			openedAny = true
			u.method, u.key = unlockBySSHKey, n.key.Fingerprint()
			by := n.key.Fingerprint()
			if comment != "" {
				by += " (" + outsideText(comment) + ")"
			}
			dataf(s.Err, "byre: %s credentials unlocked by SSH key %s\n", credentialFileName(g.Label), escaped(by))
		}
		for _, g := range still {
			if openedAny {
				// The key's passphrase opened a sibling, so this file's note
				// is what is wrong: its passphrase was changed another way.
				dataf(s.Err, "byre: %s names SSH key %s, but that key's passphrase does not open it (its passphrase was changed another way) — %s\n",
					credentialFileName(g.Label), n.key.Fingerprint(), escaped(unlockKeyStaleRepair(g.Label)))
				continue
			}
			saved := "the passphrase you saved"
			if show := config.CredentialRepair(g.Label, "unlock-key show"); show != config.TemplateCredentialRepair {
				saved = "the passphrase saved from `" + show + "`"
			}
			dataf(s.Err, "byre: the passphrase SSH key %s produces opened nothing that names it (%s): either the notes are wrong, or the agent no longer signs the same way twice — %s is the way in.\n",
				n.key.Fingerprint(), credentialFileName(g.Label), saved)
			break
		}
	}
	return nil
}

// unlockKeyStaleRepair is the repair a stale note names: drop the note, or
// make it true again.
func unlockKeyStaleRepair(file string) string {
	if config.CredentialRepair(file, "") == config.TemplateCredentialRepair {
		return config.TemplateCredentialRepair
	}
	return fmt.Sprintf("%s drops the note, or %s with the key makes it true again", config.CredentialRepair(file, "unlock-key unset"), config.CredentialRepair(file, "unlock-key set '<public key>'"))
}

// lockedFiles names the files still locked, attributed.
func lockedFiles(groups []config.CredentialFile, open unlockedFiles) []string {
	var out []string
	for _, g := range groups {
		if open[g.Label] == nil {
			out = append(out, credentialAttribution(g))
		}
	}
	return out
}

// credentialFileList names every contributing file.
func credentialFileList(groups []config.CredentialFile) string {
	names := make([]string, 0, len(groups))
	for _, g := range groups {
		names = append(names, credentialAttribution(g))
	}
	return strings.Join(names, ", ")
}
