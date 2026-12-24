package commands

// The launch side of project credentials: resolve the cascade's encrypted
// env_from_host rows, unlock each contributing file's identity before the
// setup lock, decrypt the winning rows under it, and inject the values onto
// the session tmpfs after start.
//
// Credentials are BLOCKING. Every failure — an unparseable file, a row whose
// file carries no [credentials] block, a wrong passphrase after its attempts,
// a blob that does not open or is stamped for another row — stops the launch
// naming the file, the key, and the remedy. There is no host-side fail-open
// path: a box that silently launches without a credential the config declares
// is a box whose agent fails in a way nobody can read.

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	xterm "github.com/charmbracelet/x/term"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/gen"
	"github.com/pjlsergeant/byre/internal/runner"
)

const (
	// credTmpfsTarget is the session tmpfs the receiver writes and the
	// launcher reads — an ADR 0052 managed path.
	credTmpfsTarget = "/run/byre"
	// credPassphraseAttempts bounds the wrong-passphrase re-prompt per file:
	// enough for typos, bounded against an endless prompt loop.
	credPassphraseAttempts = 3
	// credInjectRunningWait bounds the poll for the container to be RUNNING.
	// It does not race the launcher: the launcher's own wait clock only
	// starts once the box starts, which is exactly when this poll ends.
	credInjectRunningWait = 60 * time.Second
	// credInjectDeadline bounds the exec itself, and THIS one is pinned
	// under the launcher's wait (BYRE_CRED_WAIT, default 20s in
	// launcher.sh): both clocks start at box start, so an exec that
	// completes inside this deadline lands before the launcher's wait
	// expires — "delivered" then honestly means the exports happen. The
	// margin absorbs the launcher's pre-wait lines; a stream is a few MiB
	// at most, so a full deadline spent is a wedged daemon. A test pins
	// deadline + margin <= the launcher default so the two cannot drift
	// apart silently (the handoff's wait >= deadline + skew pin).
	credInjectDeadline = 15 * time.Second
	// credLateThreshold decides which delivery line is honest. The inject
	// goroutine's start precedes StartAttach, so elapsed-since-entry always
	// OVERESTIMATES elapsed-since-box-start — an inject that completes
	// inside this threshold is therefore PROVABLY inside the launcher's
	// wait (default 20s), and only then does byre say a plain "delivered".
	// Anything slower gets the hedge: the values are on the tmpfs, but the
	// box's own wait may already have expired and failed it closed.
	// Measurement, not clock-epoch assumptions — a slow engine cannot make
	// byre lie.
	credLateThreshold = 18 * time.Second
)

// CredentialMode is the --credentials answer: how (or whether) this launch
// gets its passphrases. Blocking is the rule in every mode — skip is the one
// deliberate way to launch without the values, and it says so in the record.
type CredentialMode string

const (
	// CredentialAsk prompts on the terminal, per contributing file.
	CredentialAsk CredentialMode = "ask"
	// CredentialSkip launches deliberately without credentials.
	CredentialSkip CredentialMode = "skip"
	// CredentialStdin reads passphrase lines from stdin, each tried against
	// every still-locked identity in file order.
	CredentialStdin CredentialMode = "stdin"
	// CredentialSSHAgent takes passphrases only from the SSH agent, for the
	// files that name an SSH unlock key -- terminal or not -- and stops if
	// anything stays locked. Not "agent": that word means the AI agent
	// everywhere else in byre.
	CredentialSSHAgent CredentialMode = "ssh-agent"
)

// CredentialModeList is the --credentials values, as every help line and the
// parse refusal spell them.
const CredentialModeList = "ask|skip|stdin|ssh-agent"

// ParseCredentialMode maps the --credentials flag value; "" is the default.
func ParseCredentialMode(v string) (CredentialMode, error) {
	switch CredentialMode(v) {
	case "", CredentialAsk:
		return CredentialAsk, nil
	case CredentialSkip:
		return CredentialSkip, nil
	case CredentialStdin:
		return CredentialStdin, nil
	case CredentialSSHAgent:
		return CredentialSSHAgent, nil
	}
	return "", fmt.Errorf("--credentials %q: want %s", credentials.Echo(v), CredentialModeList)
}

// readPassphrase is the masked passphrase read, a seam so tests can answer
// without a terminal. The real read is byte-masked on stdin (the prompt is
// TTY-gated by the caller); the trailing newline echo keeps the next line
// clean.
var readPassphrase = func(w io.Writer, prompt string) (string, error) {
	fmt.Fprint(w, prompt)
	defer fmt.Fprintln(w)
	b, err := xterm.ReadPassword(os.Stdin.Fd())
	return string(b), err
}

// unlockedFile is one contributing file's unlock: the identity that opens its
// rows, and the row set that file carried when its passphrase was asked for.
//
// The row set is the CONSENTED set — literally the keys the plan line counted
// before the prompt — and the decrypt under the lock delivers nothing outside
// it. Keys, not kinds: a row whose kind changed under the lock is refused
// anyway by the payload's own key/kind stamp, naming both, so a second check
// here would only restate it.
type unlockedFile struct {
	id   *credentials.Identity
	rows map[string]bool
	// method is how the passphrase was obtained (unlockByPassphrase or
	// unlockBySSHKey); key is the fingerprint of the key that produced it,
	// for an SSH unlock key only.
	method, key string
}

// unlockedFiles maps a cascade file's LABEL to its unlock. The label is unique
// within one cascade, and it is also what every message names, so nothing here
// has to carry a second key.
type unlockedFiles map[string]*unlockedFile

// credentialDisplay renders a cascade label the way the plan line and the
// prompts speak it: "layer:acme" is a config-internal spelling, "layer acme"
// is a sentence.
func credentialDisplay(label string) string {
	return strings.Replace(label, ":", " ", 1)
}

// credentialFileName names a cascade file the way a person reads it -- the
// same names a credentials verb's target carries ("global config",
// "project config", "layer acme") -- for the SSH unlock key lines, which
// name files in sentences rather than in the plan line's list.
func credentialFileName(label string) string {
	switch {
	case label == "default":
		return "global config"
	case label == "project":
		return "project config"
	}
	return credentialDisplay(label)
}

// credentialPlanLine names every contributing file and how many rows it
// carries, printed BEFORE the first prompt so a user knows how many
// passphrases they are about to be asked for and why.
func credentialPlanLine(groups []config.CredentialFile) string {
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		if g.Block.HasUnlockKey {
			parts = append(parts, fmt.Sprintf("%s (%d, SSH key)", credentialDisplay(g.Label), len(g.Rows)))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s (%d)", credentialDisplay(g.Label), len(g.Rows)))
	}
	return "byre: unlocking credentials: " + strings.Join(parts, ", ")
}

// unlockCredentials is the pre-lock unlock: for each contributing file,
// root-most first, obtain the identity that opens its rows. The expensive
// scrypt unwrap happens HERE, before any lock — holding the setup lock across
// it would stall sibling worktrees for an authentication cost.
//
// Each entered passphrase is tried on every STILL-LOCKED identity before the
// next prompt: people reuse passphrases across their own files, and asking
// three times for the same one is the kind of friction that makes a person
// turn the feature off.
//
// Returns an error on anything that cannot be unlocked. Blocking is the whole
// contract, so this is the first of the two places a launch stops.
func unlockCredentials(s Streams, mode CredentialMode, groups []config.CredentialFile) (unlockedFiles, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	if mode == CredentialSkip {
		fmt.Fprintf(s.Err, "byre: credentials: %s — launching without the %d declared row(s).\n",
			credentials.OutcomeSkippedDeclined, countRows(groups))
		return nil, nil
	}
	// A row whose file carries no identity can never be opened, and no
	// neighbour's block may stand in for it. Say so before spending a single
	// passphrase prompt.
	for _, g := range groups {
		if !g.HasBlock {
			return nil, fmt.Errorf("credentials: %s carries %d encrypted row(s) (%s) but no [credentials] block — the rows were copied without the identity that opens them. Set one of them here to mint an identity (%s), or remove the rows",
				credentialAttribution(g), len(g.Rows), rowKeys(g), config.CredentialRepair(g.Label, "set "+g.Rows[0].Key))
		}
	}
	fmt.Fprintln(s.Err, credentialPlanLine(groups))
	// A malformed note names no key: said once, and the file is prompted
	// for like any other.
	for _, g := range groups {
		if g.Block.UnlockKeyDiagnostic != "" {
			dataf(s.Err, "byre: %s: %s\n", credentialFileName(g.Label), unlockKeyDiagnosticLine(g.Label, g.Block.UnlockKeyDiagnostic))
		}
	}
	open := unlockedFiles{}
	if mode == CredentialStdin {
		// No agent pass: the caller chose the channel, and the box inherits
		// byre's stdin, so passphrase lines byre had no reason to read would
		// be read by the AI agent in the box.
		return open, unlockFromStdin(s, groups, open)
	}
	namesKey := slices.ContainsFunc(groups, func(g config.CredentialFile) bool { return g.Block.HasUnlockKey })
	if mode == CredentialSSHAgent {
		if !namesKey {
			return nil, fmt.Errorf("credentials: --credentials=ssh-agent, and no contributing file names an SSH unlock key (%s) — nothing was launched. Use --credentials=ask, stdin or skip", credentialFileList(groups))
		}
		if err := unlockByAgent(s, groups, open); err != nil {
			return nil, err
		}
		if locked := lockedFiles(groups, open); len(locked) > 0 {
			return nil, fmt.Errorf("credentials: --credentials=ssh-agent left %d file(s) locked (%s) — nothing was launched. Load their SSH unlock keys into your agent, or launch with --credentials=ask (prompt), stdin (one passphrase per line) or skip", len(locked), strings.Join(locked, ", "))
		}
		return open, nil
	}
	if !s.TTY {
		// No agent contact: a launch with no terminal takes the agent only
		// when asked to with the mode.
		hint := ""
		if namesKey {
			hint = ", or take them from your SSH agent with --credentials=ssh-agent"
		}
		return nil, fmt.Errorf("credentials: %d row(s) need a passphrase and there is no terminal to prompt on. Pipe the passphrases in with --credentials=stdin%s, or launch deliberately without them with --credentials=skip", countRows(groups), hint)
	}
	if err := unlockByAgent(s, groups, open); err != nil {
		return nil, err
	}
	for _, g := range groups {
		if open[g.Label] != nil {
			continue // a passphrase entered for an earlier file already opened it
		}
		if err := unlockOneByPrompt(s, g, groups, open); err != nil {
			return nil, err
		}
	}
	return open, nil
}

// unlockOneByPrompt asks for g's passphrase, bounded, trying each answer
// against every still-locked file so a reused passphrase is entered once.
func unlockOneByPrompt(s Streams, g config.CredentialFile, groups []config.CredentialFile, open unlockedFiles) error {
	for attempt := 1; attempt <= credPassphraseAttempts; attempt++ {
		pw, err := readPassphrase(s.Err, fmt.Sprintf("byre: passphrase for %s credentials: ", credentialDisplay(g.Label)))
		if err != nil {
			return fmt.Errorf("credentials: could not read the passphrase for %s: %w", credentialAttribution(g), err)
		}
		if pw == "" {
			fmt.Fprintf(s.Err, "byre: credentials: %s.\n", credentials.EmptyPassphraseWorthless)
			continue
		}
		if err := tryPassphrase(pw, groups, open); err != nil {
			return err
		}
		if open[g.Label] != nil {
			return nil
		}
		if attempt < credPassphraseAttempts {
			fmt.Fprintln(s.Err, "byre: credentials: wrong passphrase — try again.")
		}
	}
	return refuseAfterAttempts(g)
}

// refuseAfterAttempts is the one owner of the out-of-attempts refusal, spoken
// by both modes: the bound is the same bound, so the words are the same words.
//
// NOT "rotate it with rekey": rekey opens with a prompt for the CURRENT
// passphrase, which is the thing this user has just failed three times. A lost
// passphrase makes these values unrecoverable, and the only real remedy is to
// replace the identity — which means taking out the rows and the block that no
// longer opens them, then setting them again (the same "re-set the values under
// a new identity" the rekey notice speaks of).
//
// A file that names an SSH unlock key, and that `unlock-key show` can
// target, also gets that command: with the key in an agent it prints the
// passphrase.
func refuseAfterAttempts(g config.CredentialFile) error {
	show := ""
	if g.Block.HasUnlockKey && config.CredentialRepair(g.Label, "") != config.TemplateCredentialRepair {
		show = fmt.Sprintf(" This file names SSH unlock key %s: with that key in your agent, %s prints its passphrase.",
			g.Block.UnlockKey.Fingerprint(), config.CredentialRepair(g.Label, "unlock-key show"))
	}
	return fmt.Errorf("credentials: wrong passphrase for %s after %d attempts — nothing was launched. `byre credentials rekey` cannot help here: it asks for this same passphrase first. If it is lost these values cannot be recovered — take the rows out (%s), delete that file's [credentials] block, and set them again under a new identity.%s To launch without these rows: --credentials=skip",
		credentialAttribution(g), credPassphraseAttempts, config.CredentialRepair(g.Label, "unset "+g.Rows[0].Key), show)
}

// unlockFromStdin is the non-interactive mode: passphrase lines, each tried
// against every still-locked identity in file order. EOF with anything still
// locked stops the launch — the values were declared and cannot be delivered.
//
// The three-attempt bound is the interactive one, accounted the same way: a
// line is an ATTEMPT against the root-most file still locked when it was read —
// the file the prompt would have been asking for — and it still tries every
// other still-locked identity too, so passphrase reuse is unchanged. Without
// this a piped stream scrypt-tests lines until EOF, which is an unbounded
// offline guessing loop byre runs on its own user's behalf.
func unlockFromStdin(s Streams, groups []config.CredentialFile, open unlockedFiles) error {
	sc := bufio.NewScanner(s.In)
	// A passphrase is a line; the cap keeps a pathological stream from
	// growing the buffer without bound.
	sc.Buffer(make([]byte, 0, 4<<10), 64<<10)
	attempts := map[string]int{}
	for sc.Scan() {
		pw := sc.Text()
		if pw == "" {
			fmt.Fprintf(s.Err, "byre: credentials: %s — skipping an empty line.\n", credentials.EmptyPassphraseWorthless)
			continue
		}
		target, ok := firstLocked(groups, open)
		if !ok {
			return nil // everything is open; the line has nothing to attempt
		}
		if err := tryPassphrase(pw, groups, open); err != nil {
			return err
		}
		if len(open) == len(groups) {
			return nil
		}
		if open[target.Label] == nil {
			attempts[target.Label]++
			if attempts[target.Label] >= credPassphraseAttempts {
				return refuseAfterAttempts(target)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("credentials: reading passphrases from stdin: %w", err)
	}
	var locked []string
	for _, g := range groups {
		if open[g.Label] == nil {
			locked = append(locked, credentialAttribution(g))
		}
	}
	return fmt.Errorf("credentials: stdin ended with %d file(s) still locked (%s) — nothing was launched. Supply their passphrases one per line, or launch without them with --credentials=skip",
		len(locked), strings.Join(locked, ", "))
}

// firstLocked is the file the next passphrase is FOR: root-most still locked,
// which is the order the interactive prompt walks.
func firstLocked(groups []config.CredentialFile, open unlockedFiles) (config.CredentialFile, bool) {
	for _, g := range groups {
		if open[g.Label] == nil {
			return g, true
		}
	}
	return config.CredentialFile{}, false
}

// tryPassphrase attempts pw against every still-locked file. A wrong
// passphrase is silent (the caller re-asks); anything else — a corrupt or
// oversize identity blob — stops the launch, because re-asking cannot fix it.
func tryPassphrase(pw string, groups []config.CredentialFile, open unlockedFiles) error {
	for _, g := range groups {
		if open[g.Label] != nil {
			continue
		}
		id, err := credentials.UnwrapIdentity(g.Block.Identity, pw)
		if err == nil {
			// The consented set is recorded HERE, where the identity is, and
			// from the same pre-lock group the plan line counted.
			open[g.Label] = &unlockedFile{id: id, rows: rowKeySet(g), method: unlockByPassphrase}
			continue
		}
		if !errors.Is(err, credentials.ErrBadPassphrase) {
			return fmt.Errorf("credentials: %s: %w — nothing was launched", credentialAttribution(g), err)
		}
	}
	return nil
}

// credentialAttribution names a contributing file the way a refusal should:
// the label a user recognizes, and the path to edit when there is one.
func credentialAttribution(g config.CredentialFile) string {
	if g.Path == "" {
		return credentialDisplay(g.Label)
	}
	return credentialDisplay(g.Label) + " (" + g.Path + ")"
}

// rowKeySet is one file's row keys as a set — what the unlock consented to.
func rowKeySet(g config.CredentialFile) map[string]bool {
	keys := make(map[string]bool, len(g.Rows))
	for _, r := range g.Rows {
		keys[r.Key] = true
	}
	return keys
}

func rowKeys(g config.CredentialFile) string {
	keys := make([]string, 0, len(g.Rows))
	for _, r := range g.Rows {
		keys = append(keys, r.Key)
	}
	return strings.Join(keys, ", ")
}

func countRows(groups []config.CredentialFile) int {
	n := 0
	for _, g := range groups {
		n += len(g.Rows)
	}
	return n
}

// credPayload is the under-lock decrypt's product: what the inject streams,
// what the launch record notes, and what the chassis env/tmpfs need.
type credPayload struct {
	values   map[string][]byte // config key -> plaintext; retained while the attached develop command lives
	manifest string            // the launcher's export map: "KEY kind" lines
	record   []launchCredential
	unlock   string // the record's unlock word
	// methods is how each file's passphrase was obtained, in cascade order:
	// what the pre-lock unlock did.
	methods []launchCredentialMethod
}

// The record's unlock vocabulary. "unlocked" is a record-only word; a
// deliberate skip records the outcome that names itself.
const launchCredentialUnlocked = "unlocked"

// launchCredentialScheduled is the record's word for a value that decrypted
// and was scheduled for delivery. Deliberately not "delivered": the record
// is written (content-addressed, immutable) before the container starts,
// and the design does not probe in-box state afterwards — the inject's own
// delivered/not-delivered outcome is reported on stderr as it happens.
const launchCredentialScheduled = "scheduled"

// decryptCredentialsLocked runs under the setup lock against the
// AUTHORITATIVE cascade read: with each identity already unwrapped, only the
// cheap per-row decrypts hold the lock. This is the second place a launch
// stops — a row that appeared while develop waited for the lock has no
// unlocked identity, and delivering some of a declared set is exactly the
// half-configured box the blocking rule exists to prevent.
func decryptCredentialsLocked(groups []config.CredentialFile, open unlockedFiles, skipped bool) (credPayload, error) {
	p := credPayload{values: map[string][]byte{}}
	if len(groups) == 0 {
		return p, nil
	}
	if skipped {
		p.unlock = string(credentials.OutcomeSkippedDeclined)
		return p, nil
	}
	p.unlock = launchCredentialUnlocked
	var manifest strings.Builder
	for _, g := range groups {
		u := open[g.Label]
		if u == nil {
			return credPayload{}, fmt.Errorf("credentials: %s appeared while develop waited for the setup lock, so its passphrase was never asked for — nothing was launched; re-run byre develop", credentialAttribution(g))
		}
		if !g.HasBlock {
			return credPayload{}, fmt.Errorf("credentials: %s lost its [credentials] block while develop waited for the setup lock — nothing was launched", credentialAttribution(g))
		}
		p.methods = append(p.methods, launchCredentialMethod{File: g.Label, Method: u.method, Key: u.key})
		for _, row := range g.Rows {
			// A file whose passphrase was entered opens every row in it,
			// including one that landed after the plan line was printed. The
			// consent that was given was for the rows shown, so a row outside
			// that set stops the launch exactly as a whole new file does.
			if !u.rows[row.Key] {
				return credPayload{}, fmt.Errorf("credentials: %s: %s appeared while develop waited for the setup lock, so it was never in the set this launch was asked to unlock — nothing was launched; re-run byre develop and the plan line will count it",
					credentialAttribution(g), row.Key)
			}
			value, outcome, err := u.id.DecryptValue(row.Key, row.Kind, row.Blob)
			if err != nil {
				return credPayload{}, fmt.Errorf("credentials: %s: %s: %w — nothing was launched", credentialAttribution(g), outcome, err)
			}
			if verr := credentials.ValidateValue(value, row.Kind); verr != nil {
				return credPayload{}, fmt.Errorf("credentials: %s: %s: %v — nothing was launched", credentialAttribution(g), credentials.OutcomeUnsupportedFormat, verr)
			}
			if _, dup := p.values[row.Key]; dup {
				// Unreachable through EncryptedRows (one winner per key), and
				// stated anyway: two files delivering one key would export
				// whichever the map iteration happened to hand the receiver.
				return credPayload{}, fmt.Errorf("credentials: %s: %s is delivered twice — nothing was launched", credentialAttribution(g), row.Key)
			}
			p.values[row.Key] = value
			fmt.Fprintf(&manifest, "%s %s\n", row.Key, row.Kind)
			p.record = append(p.record, launchCredential{Key: row.Key, Kind: string(row.Kind), Source: g.Label, Outcome: launchCredentialScheduled})
		}
	}
	p.manifest = manifest.String()
	return p, nil
}

// refuseCredentialViewMismatch cross-checks develop's TWO independent reads of
// one cascade — the merged config (resolveHostEnv's hostEnvEncrypted rows) and
// the per-file credential view the unlock and decrypt ran on — at the last
// point before a container is created.
//
// They are read separately (config.Load, then config.CascadeFiles, whose
// contract lets an unreadable sublayer drop out), so a layer written between
// them can leave a key in the first and not the second. Nothing downstream
// would say so: an encrypted row never joins the `-e` export, so no prompt is
// missed loudly, no manifest entry appears, and if it was the only row the
// launcher is never even armed to wait — the agent would run without the value
// and byre would print nothing about it. That silent class is what this
// closes; the mismatch is transient by construction, so the remedy is to run
// again.
//
// The check is SYMMETRIC: what was consented to is what is delivered, nothing
// more and nothing less. Merged-has/file-lacks is the silent class above. The
// opposite direction — a key the file view decrypted that the merged config
// removed, disabled with "", replaced with another source, or shadowed with an
// [env] literal — delivers a value the authoritative config no longer
// declares, and in the shadowed case briefly inverts ADR 0026's precedence
// inside the box. A kind that differs between the two reads is the same
// disagreement in a third shape: the box would get a file where the config
// says variable, or the reverse.
func refuseCredentialViewMismatch(hostEnv []hostEnvResult, p credPayload) error {
	declared := map[string]credentials.Kind{}
	var declaredKeys []string
	for _, r := range hostEnv {
		if r.State != hostEnvEncrypted {
			continue
		}
		// hostEnvEncrypted IS a credential source, so the kind always reads;
		// a source that somehow does not name a scheme is left to the
		// delivered-side sweep below rather than assigned a kind it lacks.
		kind, ok := config.CredentialKindOf(r.Source)
		if !ok {
			continue
		}
		declared[r.Key] = kind
		declaredKeys = append(declaredKeys, r.Key)
	}
	delivered := map[string]credentials.Kind{}
	var deliveredKeys []string
	for _, rec := range p.record {
		delivered[rec.Key] = credentials.Kind(rec.Kind)
		deliveredKeys = append(deliveredKeys, rec.Key)
	}
	slices.Sort(declaredKeys)
	slices.Sort(deliveredKeys)
	var disagreements []string
	for _, k := range declaredKeys {
		switch dk, ok := delivered[k]; {
		case !ok:
			disagreements = append(disagreements, k+": declared as an encrypted row by the config cascade, and absent from the credential file view this launch unlocked and decrypted")
		case dk != declared[k]:
			disagreements = append(disagreements, fmt.Sprintf("%s: kind %s in the config cascade, kind %s in the credential file view this launch unlocked and decrypted", k, declared[k], dk))
		}
	}
	for _, k := range deliveredKeys {
		if _, ok := declared[k]; !ok {
			disagreements = append(disagreements, k+": decrypted from the credential file view, and no longer declared as an encrypted row by the config cascade")
		}
	}
	if len(disagreements) == 0 {
		return nil
	}
	return fmt.Errorf("credentials: %s — the two reads of the cascade disagree, so a config layer changed between them; nothing was launched, re-run byre develop",
		strings.Join(disagreements, "; "))
}

// credStream frames the deliverable set for the receiver: a version line,
// the manifest first, values in key order, "done" last. Payloads ride
// single-line base64 so the receiver parses line-oriented and binary-safe.
func credStream(p credPayload) []byte {
	var b bytes.Buffer
	b.WriteString("byre-credentials 1\n")
	frame := func(name string, payload []byte) {
		b.WriteString("item " + name + "\n")
		b.WriteString(base64.StdEncoding.EncodeToString(payload))
		b.WriteByte('\n')
	}
	frame("manifest", []byte(p.manifest))
	keys := make([]string, 0, len(p.values))
	for k := range p.values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		frame(k, p.values[k])
	}
	b.WriteString("done\n")
	return b.Bytes()
}

// credExpectFlag is what BYRE_CRED_EXPECT carries. The launcher reads it as a
// flag, not a count ("wait bounded for .done, then export from the
// manifest"), and every renderer of the run argv — develop's create and the
// `byre dockerrun` ejection — must spell it the same way, or the ejected
// command is not the command develop runs.
const credExpectFlag = "1"

// credTmpfs sizes the session tmpfs for the deliverable set: the payload
// plus fixed headroom, so an fs-metadata surprise never truncates a value.
func credTmpfs(p credPayload, ident runner.Identity, eng runner.Engine) runner.TmpfsMount {
	var total int64
	for _, v := range p.values {
		total += int64(len(v))
	}
	total += int64(len(p.manifest))
	return credTmpfsFor(total, ident, eng)
}

// credTmpfsDeclared sizes the same mount from the DECLARED rows, for the
// ejection render — which holds no passphrase and so has no plaintext to
// measure. An age ciphertext is never shorter than its plaintext, so the blob
// lengths bound the delivery from above.
func credTmpfsDeclared(groups []config.CredentialFile, ident runner.Identity, eng runner.Engine) runner.TmpfsMount {
	var total int64
	for _, g := range groups {
		for _, r := range g.Rows {
			total += int64(len(r.Blob))
		}
	}
	return credTmpfsFor(total, ident, eng)
}

func credTmpfsFor(total int64, ident runner.Identity, eng runner.Engine) runner.TmpfsMount {
	return runner.TmpfsMount{
		Target: credTmpfsTarget,
		Size:   total + (1 << 20),
		Mode:   "0700",
		UID:    ident.UID,
		GID:    ident.GID,
		// Selects the podman rendering (--mount + U=true; docker's --tmpfs
		// uid= form is rejected there — see TmpfsMount).
		Podman: eng == runner.Podman,
	}
}

// credentialUnlockLine renders the record's unlock word for the status
// Credentials row: launch-time facts, never live-state claims (byre does
// not probe the box).
func credentialUnlockLine(unlock string) string {
	if unlock == launchCredentialUnlocked {
		return "unlocked (credentials were decrypted and handed to delivery)"
	}
	return unlock + " (launched without credentials)"
}

// runCredentialInject is delivery's host side, run concurrently with the
// attached session (the netns-hook pattern): wait for the box to be RUNNING
// (exec needs a live container), then pipe the framed stream to the baked
// receiver as the dev identity, bounded.
//
// A failure here is a LAUNCH failure, not a degraded launch: the box's own
// launcher fails closed on a delivery that never lands, so leaving the
// container running would leave a box that is about to exit anyway, and the
// error the user reads must be the real one. The returned error is the
// caller's to report; stopping the container is its job too (this goroutine
// does not own the session).
func runCredentialInject(r sessionRunner, warn io.Writer, label, containerID string, ident runner.Identity, stream []byte, epoch time.Time, done <-chan struct{}) error {
	// epoch was captured by develop SYNCHRONOUSLY before this goroutine was
	// spawned (and so before StartAttach could run): elapsed-since-epoch
	// bounds elapsed-since-box-start from above by construction, which is
	// what makes the delivered/late line honest (see credLateThreshold).
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	deadline := epoch.Add(credInjectRunningWait)
	for {
		if ids, err := r.RunningContainersByLabel(label); err == nil && len(ids) > 0 {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("credentials: the box never reached running within the wait, so nothing could be delivered")
		}
		select {
		case <-done:
			// The session ending does not prove the box never ran: attach
			// can return inside the poll gap (a failed attach, an instant
			// detach) with the container already running — and a running
			// box with EXPECT set is blocked on this delivery. One more
			// look settles it; only a box that never ran is
			// nothing-to-deliver-to. A running box falls through to the
			// top-of-loop probe, which breaks to the exec below.
			if ids, err := r.RunningContainersByLabel(label); err != nil || len(ids) == 0 {
				return nil // session over before the box ran; nothing to deliver to
			}
		case <-tick.C:
		}
	}
	if _, err := r.ExecInputBounded(credInjectDeadline, containerID, ident.UID, ident.GID, bytes.NewReader(stream), gen.ReceiverPath); err != nil {
		return fmt.Errorf("credentials: delivery failed (%w) — the box's launcher fails closed without them", err)
	}
	fmt.Fprintln(warn, credDeliveredLine(time.Since(epoch)))
	return nil
}

// credDeliveredLine is the one owner of the delivery-honesty rule: a plain
// "delivered" only when the inject provably landed inside the launcher's
// wait; past the threshold byre cannot know whether the box's own wait
// already expired and failed it closed, and says so.
func credDeliveredLine(elapsed time.Duration) string {
	if elapsed <= credLateThreshold {
		return "byre: credentials: delivered."
	}
	return "byre: credentials: delivered late — the box's own bounded wait may already have expired and failed the launch closed (re-run byre develop)."
}

// stopCredentialsClosed ends a session whose credentials never landed. The
// box's own launcher fails closed on the missing sentinel, so this is not
// what makes the launch safe — it is what makes it PROMPT and legible: the
// user sees byre's cause instead of watching an attached box exit on a
// timeout of its own.
func stopCredentialsClosed(r sessionRunner, warn io.Writer, container string) {
	fmt.Fprintln(warn, "byre: stopping the box — declared credentials could not be delivered, and its launcher will not start the agent without them (failing closed).")
	if err := r.Stop(container); err != nil {
		fmt.Fprintf(warn, "byre: stopping the box failed: %v — its own bounded wait ends the launch instead.\n", err)
	}
}

// credentialMethodsLine renders the record's per-file unlock methods for the
// status Credentials row: launch-time facts, in cascade order.
func credentialMethodsLine(ms []launchCredentialMethod) string {
	parts := make([]string, 0, len(ms))
	for _, m := range ms {
		switch m.Method {
		case unlockBySSHKey:
			parts = append(parts, fmt.Sprintf("%s (SSH key %s)", credentialFileName(m.File), m.Key))
		default:
			parts = append(parts, fmt.Sprintf("%s (%s)", credentialFileName(m.File), m.Method))
		}
	}
	return strings.Join(parts, ", ")
}
