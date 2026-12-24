package commands

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	toml "github.com/pelletier/go-toml/v2"
	"golang.org/x/crypto/ssh"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/project"
)

// keyGroup is a contributing file locked to the passphrase key produces, and
// naming key in its block.
func keyGroup(t *testing.T, label string, priv ed25519.PrivateKey, key credentials.UnlockKey, rows map[string]string) config.CredentialFile {
	t.Helper()
	g := credGroup(t, label, derivedFor(t, priv, key), rows)
	return withNote(g, key)
}

// withNote makes g name key, whatever its passphrase is.
func withNote(g config.CredentialFile, key credentials.UnlockKey) config.CredentialFile {
	g.Block.UnlockKey, g.Block.HasUnlockKey = key, true
	g.Block.UnlockKeyRaw, g.Block.UnlockKeyPresent = key.String(), true
	return g
}

func noTTYStreams(errBuf *bytes.Buffer) Streams {
	s := ttyStreams(errBuf)
	s.TTY = false
	return s
}

func launchFake(p project.Paths) *fakeRunner {
	return &fakeRunner{liveSecond: map[string][]string{workdirLabel(p): {"cid"}}}
}

func readOnlyLaunchRecord(t *testing.T, p project.Paths) (launchRecord, string) {
	t.Helper()
	recs, err := filepath.Glob(filepath.Join(p.Dir, "launches", "*.toml"))
	if err != nil || len(recs) != 1 {
		t.Fatalf("launch records: %v %v", recs, err)
	}
	raw, err := os.ReadFile(recs[0])
	if err != nil {
		t.Fatal(err)
	}
	var rec launchRecord
	if err := toml.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("the record must round-trip: %v\n%s", err, raw)
	}
	return rec, string(raw)
}

// `--credentials=ssh-agent` with no terminal: every file opens from the
// agent, nothing is prompted or read from stdin, and the record says which
// key opened which file.
func TestDevelopSSHAgentModeLaunchesWithNoTerminal(t *testing.T) {
	p, _ := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	rv := credResolved(keyGroup(t, "project", priv, key, map[string]string{"STRIPE_KEY": "sk-1"}))
	agentSeam(t, newTestAgent(t, "unlock@test", priv))
	noPrompt(t)
	var errBuf bytes.Buffer
	s := noTTYStreams(&errBuf)
	s.In = errReader{}
	if err := develop(launchFake(p), s, p, rv, false, CredentialSSHAgent); err != nil {
		t.Fatalf("ssh-agent launch: %v\n%s", err, errBuf.String())
	}
	out := errBuf.String()
	for _, want := range []string{"unlocking credentials: project (1, SSH key)", "asking your SSH agent for the passphrase", "project config credentials unlocked by SSH key " + key.Fingerprint() + " (unlock@test)"} {
		if !strings.Contains(out, want) {
			t.Errorf("launch output missing %q:\n%s", want, out)
		}
	}
	rec, raw := readOnlyLaunchRecord(t, p)
	if len(rec.CredentialMethods) != 1 || rec.CredentialMethods[0] != (launchCredentialMethod{File: "project", Method: unlockBySSHKey, Key: key.Fingerprint()}) {
		t.Fatalf("record methods: %+v\n%s", rec.CredentialMethods, raw)
	}
	if rec.Image.Tag == "" || rec.CredentialUnlock != launchCredentialUnlocked {
		t.Fatalf("credential_methods must sit before the first table, leaving the rest intact: %+v\n%s", rec, raw)
	}
}

// The test's errReader (selfedit_test.go) fails any read: a mode that must
// read nothing from stdin would fail on it.

// The default mode with a terminal: the agent pass first, then prompts for
// what is left; the record carries both methods in cascade order.
func TestDevelopAskModeTriesTheAgentThenPrompts(t *testing.T) {
	p, _ := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	rv := credResolved(
		credGroup(t, "default", "typed", map[string]string{"A": "1"}),
		keyGroup(t, "project", priv, key, map[string]string{"B": "2"}),
	)
	agentSeam(t, newTestAgent(t, "", priv))
	calls, prompts := passphraseSeam(t, "typed")
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
		t.Fatalf("%v\n%s", err, errBuf.String())
	}
	if *calls != 1 || !strings.Contains((*prompts)[0], "default") {
		t.Fatalf("only the passphrase file is prompted for: %v", *prompts)
	}
	rec, _ := readOnlyLaunchRecord(t, p)
	want := []launchCredentialMethod{{File: "default", Method: unlockByPassphrase}, {File: "project", Method: unlockBySSHKey, Key: key.Fingerprint()}}
	if len(rec.CredentialMethods) != 2 || rec.CredentialMethods[0] != want[0] || rec.CredentialMethods[1] != want[1] {
		t.Fatalf("record methods: %+v", rec.CredentialMethods)
	}
}

// `ask` with no terminal stops before any agent contact, and names the mode
// that would take the agent.
func TestDevelopAskWithNoTerminalNeverContactsTheAgent(t *testing.T) {
	p, _ := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	rv := credResolved(keyGroup(t, "project", priv, key, map[string]string{"A": "1"}))
	dials := agentSeam(t, newTestAgent(t, "", priv))
	var errBuf bytes.Buffer
	err := develop(launchFake(p), noTTYStreams(&errBuf), p, rv, false, CredentialAsk)
	if err == nil || !strings.Contains(err.Error(), "no terminal to prompt on") || !strings.Contains(err.Error(), "--credentials=ssh-agent") {
		t.Fatalf("want the no-terminal stop naming ssh-agent, got %v", err)
	}
	if *dials != 0 {
		t.Fatalf("ask with no terminal must not contact the agent (%d dials)", *dials)
	}
}

func TestDevelopSSHAgentModeStops(t *testing.T) {
	priv, key := unlockTestKey(t, 1)
	t.Run("a file still locked", func(t *testing.T) {
		p, _ := testPaths(t)
		rv := credResolved(
			keyGroup(t, "project", priv, key, map[string]string{"A": "1"}),
			credGroup(t, "layer:acme", "typed", map[string]string{"B": "2"}),
		)
		agentSeam(t, newTestAgent(t, "", priv))
		var errBuf bytes.Buffer
		f := launchFake(p)
		err := develop(f, noTTYStreams(&errBuf), p, rv, false, CredentialSSHAgent)
		if err == nil || !strings.Contains(err.Error(), "--credentials=ssh-agent left 1 file(s) locked") || !strings.Contains(err.Error(), "layer acme") {
			t.Fatalf("want the still-locked stop naming the file, got %v", err)
		}
		if len(f.creates) != 0 {
			t.Fatal("nothing may be created")
		}
	})
	t.Run("no file names a key", func(t *testing.T) {
		p, _ := testPaths(t)
		rv := credResolved(credGroup(t, "project", "typed", map[string]string{"A": "1"}))
		dials := agentSeam(t, newTestAgent(t, "", priv))
		var errBuf bytes.Buffer
		err := develop(launchFake(p), noTTYStreams(&errBuf), p, rv, false, CredentialSSHAgent)
		if err == nil || !strings.Contains(err.Error(), "no contributing file names an SSH unlock key") {
			t.Fatalf("want the no-key stop, got %v", err)
		}
		if *dials != 0 {
			t.Fatal("no agent contact when no file names a key")
		}
	})
}

// stdin and skip never contact the agent.
func TestDevelopStdinAndSkipNeverContactTheAgent(t *testing.T) {
	priv, key := unlockTestKey(t, 1)
	for _, mode := range []CredentialMode{CredentialStdin, CredentialSkip} {
		p, _ := testPaths(t)
		rv := credResolved(keyGroup(t, "project", priv, key, map[string]string{"A": "1"}))
		dials := agentSeam(t, newTestAgent(t, "", priv))
		var errBuf bytes.Buffer
		s := noTTYStreams(&errBuf)
		s.In = strings.NewReader(derivedFor(t, priv, key) + "\n")
		if err := develop(launchFake(p), s, p, rv, false, mode); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if *dials != 0 {
			t.Fatalf("%s must not contact the agent", mode)
		}
	}
}

// One signature per distinct key per launch: two files naming k1 and a
// third naming k2 ask k1 once and k2 once; a refused key is not asked again;
// a key no locked file names is never asked; a key's passphrase is not tried
// on a file naming another key or none.
func TestDevelopAsksEachKeyOnce(t *testing.T) {
	p, _ := testPaths(t)
	p1, k1 := unlockTestKey(t, 1)
	p2, k2 := unlockTestKey(t, 2)
	p3, k3 := unlockTestKey(t, 3)
	k1pw := derivedFor(t, p1, k1)
	rv := credResolved(
		keyGroup(t, "default", p1, k1, map[string]string{"A": "1"}),
		keyGroup(t, "layer:acme", p1, k1, map[string]string{"B": "2"}),
		keyGroup(t, "layer:beta", p2, k2, map[string]string{"C": "3"}),
		// Locked to k1's passphrase and naming none: the agent pass must
		// leave it to the prompt.
		credGroup(t, "project", k1pw, map[string]string{"D": "4"}),
	)
	ag := newTestAgent(t, "", p1, p2, p3)
	agentSeam(t, ag)
	_, prompts := passphraseSeam(t, k1pw)
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
		t.Fatalf("%v\n%s", err, errBuf.String())
	}
	if ag.signCount(k1) != 1 || ag.signCount(k2) != 1 || ag.signCount(k3) != 0 {
		t.Fatalf("signatures per key: k1=%d k2=%d k3=%d", ag.signCount(k1), ag.signCount(k2), ag.signCount(k3))
	}
	if len(*prompts) != 1 || !strings.Contains((*prompts)[0], "project") {
		t.Fatalf("the file naming no key must be prompted for, not opened by k1: %v", *prompts)
	}
	if strings.Contains(errBuf.String(), "project config credentials unlocked by SSH key") {
		t.Fatalf("a file naming no key was reported opened by a key:\n%s", errBuf.String())
	}

	// A refused key is not asked again, though two files name it.
	p, _ = testPaths(t)
	rv = credResolved(
		keyGroup(t, "default", p1, k1, map[string]string{"A": "1"}),
		keyGroup(t, "project", p1, k1, map[string]string{"B": "2"}),
	)
	ag = newTestAgent(t, "", p1)
	ag.signFn = func(ssh.PublicKey, []byte) (*ssh.Signature, error) { return nil, errors.New("denied") }
	agentSeam(t, ag)
	passphraseSeam(t, k1pw)
	errBuf.Reset()
	if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
		t.Fatalf("%v\n%s", err, errBuf.String())
	}
	if ag.totalSigns() != 1 || !strings.Contains(errBuf.String(), "refused to sign") {
		t.Fatalf("a refused key must be asked once (asked %d):\n%s", ag.totalSigns(), errBuf.String())
	}
}

// An agent that never answers: the pass stops at its total bound, the next
// key is never asked, and the prompt takes over.
func TestDevelopAgentPassIsBounded(t *testing.T) {
	shortAgentBounds(t)
	p, _ := testPaths(t)
	p1, k1 := unlockTestKey(t, 1)
	p2, k2 := unlockTestKey(t, 2)
	rv := credResolved(
		keyGroup(t, "default", p1, k1, map[string]string{"A": "1"}),
		keyGroup(t, "project", p2, k2, map[string]string{"B": "2"}),
	)
	ag := newTestAgent(t, "", p1, p2)
	ag.signFn = func(ssh.PublicKey, []byte) (*ssh.Signature, error) { select {} }
	agentSeam(t, ag)
	passphraseSeam(t, derivedFor(t, p1, k1), derivedFor(t, p2, k2))
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
		t.Fatalf("%v\n%s", err, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "ending the agent pass") || ag.signCount(k2) != 0 {
		t.Fatalf("a timeout must end the pass before the next key (k2 asked %d):\n%s", ag.signCount(k2), errBuf.String())
	}
}

// No agent at all, or one that does not answer the dial: one line, and the
// prompt.
func TestDevelopAgentUnreachableFallsBackToThePrompt(t *testing.T) {
	p, _ := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	rv := credResolved(keyGroup(t, "project", priv, key, map[string]string{"A": "1"}))
	t.Setenv(agentSocketEnv, "")
	passphraseSeam(t, derivedFor(t, priv, key))
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errBuf.String(), "no SSH agent reachable") {
		t.Fatalf("want the no-agent line: %s", errBuf.String())
	}
}

// Step 7: a key's passphrase opened a sibling but not this file -- its note
// is wrong, and the warning names this file's repair. When it opened
// nothing, both causes are named with the saved-passphrase way in.
func TestDevelopStaleNoteWarns(t *testing.T) {
	priv, key := unlockTestKey(t, 1)
	t.Run("sibling opened", func(t *testing.T) {
		p, _ := testPaths(t)
		rv := credResolved(
			keyGroup(t, "layer:acme", priv, key, map[string]string{"A": "1"}),
			withNote(credGroup(t, "default", "typed", map[string]string{"B": "2"}), key),
		)
		agentSeam(t, newTestAgent(t, "", priv))
		passphraseSeam(t, "typed")
		var errBuf bytes.Buffer
		if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
			t.Fatalf("%v\n%s", err, errBuf.String())
		}
		if !strings.Contains(errBuf.String(), "global config names SSH key") || !strings.Contains(errBuf.String(), "byre credentials unlock-key unset --global") {
			t.Fatalf("want the stale-note warning with the global repair:\n%s", errBuf.String())
		}
	})
	t.Run("opened none", func(t *testing.T) {
		p, _ := testPaths(t)
		rv := credResolved(withNote(credGroup(t, "project", "typed", map[string]string{"B": "2"}), key))
		agentSeam(t, newTestAgent(t, "", priv))
		passphraseSeam(t, "typed")
		var errBuf bytes.Buffer
		if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
			t.Fatalf("%v\n%s", err, errBuf.String())
		}
		if !strings.Contains(errBuf.String(), "no longer signs the same way twice") || !strings.Contains(errBuf.String(), "byre credentials unlock-key show") {
			t.Fatalf("want both causes and the saved-passphrase way in:\n%s", errBuf.String())
		}
	})
	t.Run("template", func(t *testing.T) {
		p, _ := testPaths(t)
		rv := credResolved(
			keyGroup(t, "default", priv, key, map[string]string{"A": "1"}),
			withNote(credGroup(t, "template:go", "typed", map[string]string{"B": "2"}), key),
		)
		agentSeam(t, newTestAgent(t, "", priv))
		passphraseSeam(t, "typed")
		var errBuf bytes.Buffer
		if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
			t.Fatalf("%v\n%s", err, errBuf.String())
		}
		if !strings.Contains(errBuf.String(), config.TemplateCredentialRepair) || strings.Contains(errBuf.String(), "unlock-key unset") {
			t.Fatalf("a template's repair is the template's:\n%s", errBuf.String())
		}
	})
}

// A template file naming a key launches from the agent like any other.
func TestDevelopTemplateNamingAKeyLaunches(t *testing.T) {
	p, _ := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	rv := credResolved(keyGroup(t, "template:go", priv, key, map[string]string{"A": "1"}))
	agentSeam(t, newTestAgent(t, "", priv))
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), noTTYStreams(&errBuf), p, rv, false, CredentialSSHAgent); err != nil {
		t.Fatalf("%v\n%s", err, errBuf.String())
	}
}

// A corrupt identity stops the launch with its own message, in ask and
// ssh-agent modes alike.
func TestDevelopCorruptIdentityStopsInAgentModes(t *testing.T) {
	priv, key := unlockTestKey(t, 1)
	for _, mode := range []CredentialMode{CredentialAsk, CredentialSSHAgent} {
		p, _ := testPaths(t)
		g := keyGroup(t, "project", priv, key, map[string]string{"A": "1"})
		g.Block.Identity = []byte("age-encryption.org/v1\n-> X25519 garbage\n")
		rv := credResolved(g)
		agentSeam(t, newTestAgent(t, "", priv))
		noPrompt(t) // the stop comes from the agent's passphrase, before any prompt
		var errBuf bytes.Buffer
		err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, mode)
		if err == nil || !strings.Contains(err.Error(), corruptIdentityFragment) || !strings.Contains(err.Error(), credentialAttribution(g)) || errors.Is(err, credentials.ErrBadPassphrase) {
			t.Fatalf("%s: want the corrupt-identity stop naming the file, got %v", mode, err)
		}
	}
}

// A malformed note names no key: its diagnostic is printed once, and the
// file launches by prompt.
func TestDevelopMalformedNoteLaunchesByPrompt(t *testing.T) {
	p, _ := testPaths(t)
	g := credGroup(t, "project", "typed", map[string]string{"A": "1"})
	g.Block.UnlockKeyRaw, g.Block.UnlockKeyPresent = "ssh-rsa AAAA", true
	g.Block.UnlockKeyDiagnostic = config.UnlockKeyDiagnostic("ssh-rsa AAAA", errors.New("x"))
	rv := credResolved(g)
	dials := agentSeam(t, newTestAgent(t, ""))
	passphraseSeam(t, "typed")
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
		t.Fatal(err)
	}
	if strings.Count(errBuf.String(), "is not an SSH unlock key") != 1 || !strings.Contains(errBuf.String(), "unlock-key unset") {
		t.Fatalf("the diagnostic must print once with its repair:\n%s", errBuf.String())
	}
	if *dials != 0 {
		t.Fatal("a malformed note names no key, so nothing asks the agent")
	}
}

// The out-of-attempts refusal names unlock-key show for a file naming a key.
func TestRefuseAfterAttemptsNamesUnlockKeyShow(t *testing.T) {
	_, key := unlockTestKey(t, 1)
	g := withNote(credGroup(t, "layer:acme", "x", map[string]string{"A": "1"}), key)
	if err := refuseAfterAttempts(g); !strings.Contains(err.Error(), "byre credentials unlock-key show --layer acme") {
		t.Fatalf("want the show command for the layer: %v", err)
	}
	g.Label = "template:go"
	if err := refuseAfterAttempts(g); strings.Contains(err.Error(), "unlock-key show") {
		t.Fatalf("a template cannot be shown: %v", err)
	}
}

// A key comment carrying escape sequences never reaches the terminal raw on
// the launch lines.
func TestDevelopEscapesTheKeyComment(t *testing.T) {
	p, _ := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	rv := credResolved(keyGroup(t, "project", priv, key, map[string]string{"A": "1"}))
	agentSeam(t, newTestAgent(t, "a\x1b[31mb\x1b]0;x\x07c", priv))
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), noTTYStreams(&errBuf), p, rv, false, CredentialSSHAgent); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(errBuf.String(), "\x1b\x07") {
		t.Fatalf("the comment reached the terminal raw: %q", errBuf.String())
	}
}

// unlock-key set, then a launch: the passphrase the verb locked the file to
// is the one the launch derives, and show prints that same passphrase.
func TestUnlockKeySetThenLaunch(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	priv, key := unlockTestKey(t, 1)
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "typed-pw")
	if err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatal(err)
	}
	raw := mustRead(t, path)
	b := mustBlock(t, raw)
	cfg, err := config.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	row, _, err := config.ParseEncryptedRow("project", "STRIPE_KEY", cfg.EnvFromHost["STRIPE_KEY"])
	if err != nil {
		t.Fatal(err)
	}
	g := config.CredentialFile{Label: "project", Path: path, Block: b, HasBlock: true, Rows: []config.EncryptedRow{row}}
	p, err := project.Resolve(proj)
	if err != nil {
		t.Fatal(err)
	}
	noPrompt(t)
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), noTTYStreams(&errBuf), p, credResolved(g), false, CredentialSSHAgent); err != nil {
		t.Fatalf("launch after set: %v\n%s", err, errBuf.String())
	}
	var out bytes.Buffer
	if err := CredentialsUnlockKeyShow(Streams{Out: &out, Err: &bytes.Buffer{}}, proj, false, ""); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSuffix(out.String(), "\n") != derivedFor(t, priv, key) {
		t.Fatal("show must print the passphrase the launch derives")
	}
}

// Status renders the running box's launch-time unlock on ONE line -- with
// or without today's credential rows, since the box holds what it was
// handed then -- beside what each file says today; --data carries both.
func TestStatusCredentialMethodsAndNotes(t *testing.T) {
	_, key := unlockTestKey(t, 1)
	methods := []launchCredentialMethod{{File: "project", Method: unlockBySSHKey, Key: key.Fingerprint()}}
	info := statusInfo{
		Credentials: []config.CredentialFile{{Label: "project", Rows: []config.EncryptedRow{{Key: "A", Kind: credentials.KindEnv}}}},
		CredentialUnlockNotes: []credentialUnlockNote{
			{File: "default", Unlock: unlockByPassphrase},
			{File: "project", Unlock: unlockBySSHKey, Key: key.Fingerprint()},
		},
		CredentialUnlock:  launchCredentialUnlocked,
		CredentialMethods: methods,
	}
	var b bytes.Buffer
	renderStatusTest(&b, info)
	page := strings.Join(statusRows(b.String())["Credentials"], "\n")
	for _, want := range []string{"this box launched: unlocked by project config (SSH key " + key.Fingerprint() + ")", "global config unlock (today): passphrase", "project config unlock (today): names SSH key " + key.Fingerprint()} {
		if !strings.Contains(page, want) {
			t.Errorf("status missing %q:\n%s", want, page)
		}
	}

	var data bytes.Buffer
	if err := writeStatusData(&data, info); err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal(data.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	if d["version"] != float64(5) {
		t.Fatalf("status --data version = %v, want 5", d["version"])
	}
	ms, _ := d["credential_methods"].([]any)
	notes, _ := d["credential_unlock_notes"].([]any)
	if len(ms) != 1 || len(notes) != 2 {
		t.Fatalf("data: methods %v notes %v", d["credential_methods"], d["credential_unlock_notes"])
	}

	for name, tc := range map[string]struct {
		methods []launchCredentialMethod
		want    string
	}{
		"new record": {methods, "this box launched: unlocked by project config"},
		"old record": {nil, "this box launched: unlocked (how each file was unlocked is not recorded"},
	} {
		b.Reset()
		renderStatusTest(&b, statusInfo{CredentialUnlock: launchCredentialUnlocked, CredentialMethods: tc.methods})
		rows := statusRows(b.String())["Credentials"]
		if len(rows) != 1 || !strings.HasPrefix(rows[0], tc.want) {
			t.Errorf("%s, no current rows: want one line %q, got %q", name, tc.want, rows)
		}
	}
}
