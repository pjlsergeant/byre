package commands

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/hostopen"
	"github.com/pjlsergeant/byre/internal/tomldoc"
)

// silentFor makes the agent hang on one key until the signature bound
// passes, and sign normally with every other.
func silentFor(t *testing.T, ag *testAgent, fingerprint string) {
	t.Helper()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	ag.signFn = func(k ssh.PublicKey, data []byte) (*ssh.Signature, error) {
		if ssh.FingerprintSHA256(k) == fingerprint {
			<-release // no answer; the client's deadline ends the wait
			return nil, errors.New("released")
		}
		return ag.Agent.Sign(k, data)
	}
}

func agentAddedKey(priv ed25519.PrivateKey) agent.AddedKey { return agent.AddedKey{PrivateKey: priv} }

// keyLockedProject is a project whose one credential is locked to key n.
func keyLockedProject(t *testing.T, n byte) (proj, path string, ag *testAgent) {
	t.Helper()
	_, proj = testPaths(t)
	path = projectConfigPath(t, proj)
	priv, key := unlockTestKey(t, n)
	ag = newTestAgent(t, "", priv)
	agentSeam(t, ag)
	passphraseSeam(t, "v")
	if err := CredentialsSetWithUnlockKey(ttyStreams(&bytes.Buffer{}), proj, "K", false, false, "", key.String()); err != nil {
		t.Fatal(err)
	}
	return proj, path, ag
}

// corruptIdentity replaces the file's identity with bytes that are no
// wrapped identity at all, leaving the note and recipient as they are.
func corruptIdentity(t *testing.T, path string) {
	t.Helper()
	doc, err := tomldoc.Load(mustRead(t, path))
	if err != nil {
		t.Fatal(err)
	}
	bad := base64.StdEncoding.EncodeToString([]byte("age-encryption.org/v1\n-> X25519 garbage\n"))
	if err := doc.SetKey(credentialsTable, "identity", strconv.Quote(bad)); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(path, string(doc.Bytes())); err != nil {
		t.Fatal(err)
	}
}

// The identifying fragment of a damaged identity: UnwrapIdentity's own
// wrap of every error that is not a wrong passphrase.
const corruptIdentityFragment = "credentials identity:"

// A timeout on the key the file names ends rekey: no fall-through to the
// prompt (an approval may still be showing), nothing written.
func TestRekeyEndsOnAnAgentTimeout(t *testing.T) {
	proj, path, ag := keyLockedProject(t, 1)
	shortAgentBounds(t)
	_, key := unlockTestKey(t, 1)
	silentFor(t, ag, key.Fingerprint())
	noPrompt(t)
	before := mustRead(t, path)
	err := CredentialsRekey(ttyStreams(&bytes.Buffer{}), proj, false, "")
	if err == nil || !strings.Contains(err.Error(), "did not answer") || !strings.Contains(err.Error(), key.Fingerprint()) {
		t.Fatalf("want the timeout naming the key, got %v", err)
	}
	if !bytes.Equal(before, mustRead(t, path)) {
		t.Fatal("a timed-out rekey wrote")
	}
}

// A timeout on the key the file names ends unlock-key set's search for the
// current passphrase the same way.
func TestUnlockKeySetEndsOnATimeoutOnTheNamedKey(t *testing.T) {
	proj, path, ag := keyLockedProject(t, 1)
	shortAgentBounds(t)
	_, old := unlockTestKey(t, 1)
	newPriv, newKey := unlockTestKey(t, 2)
	if err := ag.Agent.Add(agentAddedKey(newPriv)); err != nil {
		t.Fatal(err)
	}
	silentFor(t, ag, old.Fingerprint())
	noPrompt(t)
	before := mustRead(t, path)
	err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{newKey.String()}, false, "")
	if err == nil || !strings.Contains(err.Error(), "did not answer") || !strings.Contains(err.Error(), old.Fingerprint()) {
		t.Fatalf("want the timeout naming the old key, got %v", err)
	}
	if !bytes.Equal(before, mustRead(t, path)) {
		t.Fatal("a timed-out set wrote")
	}
}

// The editor's paths end the same way: the page's plan and the rekey
// modal's current passphrase both return the timeout.
func TestEditorAgentPathsEndOnATimeout(t *testing.T) {
	proj, _, ag := keyLockedProject(t, 1)
	shortAgentBounds(t)
	_, old := unlockTestKey(t, 1)
	newPriv, newKey := unlockTestKey(t, 2)
	if err := ag.Agent.Add(agentAddedKey(newPriv)); err != nil {
		t.Fatal(err)
	}
	silentFor(t, ag, old.Fingerprint())
	a := &credentialAdmin{s: ttyStreams(&bytes.Buffer{}), t: projectCredTarget(testPathsFor(t, proj))}
	if _, err := a.PlanUnlockKey(context.Background(), newKey, diskBase(t, a)); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("plan: want the timeout, got %v", err)
	}
	if c, _, err := a.RekeyCurrent(context.Background(), diskBase(t, a)); c != nil || err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("rekey current: want the timeout, got %v %v", c, err)
	}
}

// A damaged identity behind a valid note is fatal at once wherever the
// agent's passphrase is tried: rekey, unlock-key set, and the editor --
// the corruption named, no prompt reached, nothing written.
func TestADamagedIdentityBehindANoteIsFatal(t *testing.T) {
	proj, path, ag := keyLockedProject(t, 1)
	corruptIdentity(t, path)
	noPrompt(t)
	before := mustRead(t, path)

	err := CredentialsRekey(ttyStreams(&bytes.Buffer{}), proj, false, "")
	if err == nil || !strings.Contains(err.Error(), corruptIdentityFragment) || !strings.Contains(err.Error(), path) {
		t.Fatalf("rekey: want the corruption naming the file, got %v", err)
	}

	newPriv, newKey := unlockTestKey(t, 2)
	if err := ag.Agent.Add(agentAddedKey(newPriv)); err != nil {
		t.Fatal(err)
	}
	err = CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{newKey.String()}, false, "")
	if err == nil || !strings.Contains(err.Error(), corruptIdentityFragment) || !strings.Contains(err.Error(), path) {
		t.Fatalf("unlock-key set: want the corruption naming the file, got %v", err)
	}

	a := &credentialAdmin{s: ttyStreams(&bytes.Buffer{}), t: projectCredTarget(testPathsFor(t, proj))}
	if _, _, err := a.RekeyCurrent(context.Background(), diskBase(t, a)); err == nil || !strings.Contains(err.Error(), corruptIdentityFragment) {
		t.Fatalf("editor rekey: want the corruption, got %v", err)
	}
	if _, err := a.PlanUnlockKey(context.Background(), newKey, diskBase(t, a)); err == nil || !strings.Contains(err.Error(), corruptIdentityFragment) {
		t.Fatalf("editor plan: want the corruption, got %v", err)
	}
	if !bytes.Equal(before, mustRead(t, path)) {
		t.Fatal("a damaged identity was written over")
	}
}

// slowListAgent takes its time listing keys.
type slowListAgent struct {
	*testAgent
	delay time.Duration
}

func (a slowListAgent) List() ([]*agent.Key, error) {
	time.Sleep(a.delay)
	return a.testAgent.List()
}

// The launch pass has ONE budget, started before the connection: a slow
// key list and a slow signature that each fit their own bound but not the
// budget together end the pass, and the prompt takes over.
func TestDevelopAgentPassBudgetCoversTheConnection(t *testing.T) {
	shortAgentBounds(t) // connect 200ms, budget 300ms
	p, _ := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	rv := credResolved(keyGroup(t, "project", priv, key, map[string]string{"A": "1"}))
	ag := newTestAgent(t, "", priv)
	ag.signFn = func(k ssh.PublicKey, data []byte) (*ssh.Signature, error) {
		time.Sleep(200 * time.Millisecond)
		return ag.Agent.Sign(k, data)
	}
	agentSeam(t, slowListAgent{testAgent: ag, delay: 150 * time.Millisecond})
	passphraseSeam(t, derivedFor(t, priv, key))
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
		t.Fatalf("%v\n%s", err, errBuf.String())
	}
	out := errBuf.String()
	if strings.Contains(out, "unlocked by SSH key") || !strings.Contains(out, "did not answer within") {
		t.Fatalf("150ms of listing and 200ms of signing must not fit a 300ms pass:\n%s", out)
	}
}

// The launch-time facts render whether or not today's cascade still has
// credential rows -- the box holds what it was handed then -- and take the
// section label when they come first.
func TestStatusLaunchCredentialFactsWithoutCurrentRows(t *testing.T) {
	_, key := unlockTestKey(t, 1)
	for name, tc := range map[string]struct {
		rec  launchRecord
		want string
	}{
		"new record": {launchRecord{CredentialUnlock: launchCredentialUnlocked, CredentialMethods: []launchCredentialMethod{{File: "project", Method: unlockBySSHKey, Key: key.Fingerprint()}}},
			"unlocked at launch by: project config (SSH key " + key.Fingerprint() + ")"},
		"old record": {launchRecord{CredentialUnlock: launchCredentialUnlocked}, "how each file was unlocked is not recorded"},
	} {
		t.Run(name, func(t *testing.T) {
			var info statusInfo
			applyCredentialRecord(&info, &tc.rec)
			var b bytes.Buffer
			renderStatusTest(&b, info)
			rows := statusRows(b.String())["Credentials"]
			if len(rows) == 0 || !strings.HasPrefix(rows[0], "this box launched: unlocked") {
				t.Fatalf("the launch line does not open the Credentials section:\n%s", b.String())
			}
			if page := strings.Join(rows, "\n"); !strings.Contains(page, tc.want) {
				t.Fatalf("status missing %q:\n%s", tc.want, b.String())
			}
		})
	}
}

// Locking a layer's or the global file's FIRST credential to a key says it
// decides how the whole file opens, beside the value disclosure.
func TestFirstCredentialLockedToAKeyDisclosesTheWholeFile(t *testing.T) {
	_, proj := testPaths(t)
	home := mustHome(t)
	if err := hostopen.PlainMkdirAll(filepath.Dir(config.LayerPath(home, "acme")), 0o755, hostopen.TestHarness); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(config.LayerPath(home, "acme"), "# acme\n"); err != nil {
		t.Fatal(err)
	}
	priv, key := unlockTestKey(t, 1)
	agentSeam(t, newTestAgent(t, "", priv))
	for name, tc := range map[string]struct {
		global bool
		layer  string
		want   []string
	}{
		"global": {true, "", []string{GlobalWriteEveryProject, UnlockKeyWholeFile + " global config"}},
		"layer":  {false, "acme", []string{"writes to layer acme", UnlockKeyWholeFile + " layer acme"}},
	} {
		t.Run(name, func(t *testing.T) {
			passphraseSeam(t, "v")
			var errBuf bytes.Buffer
			if err := CredentialsSetWithUnlockKey(ttyStreams(&errBuf), proj, "K", false, tc.global, tc.layer, key.String()); err != nil {
				t.Fatalf("%v\n%s", err, errBuf.String())
			}
			for _, w := range tc.want {
				if !strings.Contains(errBuf.String(), w) {
					t.Errorf("output missing %q:\n%s", w, errBuf.String())
				}
			}
		})
	}
}

// deadlineDeaf is a connection that ignores deadlines, so a signature can
// arrive after the pass's budget is spent rather than timing out.
type deadlineDeaf struct{ net.Conn }

func (deadlineDeaf) SetDeadline(time.Time) error { return nil }

// A signature that arrives after the budget is spent: the budget is checked
// before each file's key derivation, so none of the files naming the key is
// tried by the agent pass, and the prompt takes them all.
func TestDevelopAgentPassChecksTheBudgetBeforeEachFile(t *testing.T) {
	shortAgentBounds(t) // budget 300ms
	p, _ := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	rv := credResolved(
		keyGroup(t, "default", priv, key, map[string]string{"A": "1"}),
		keyGroup(t, "layer:acme", priv, key, map[string]string{"B": "2"}),
		keyGroup(t, "project", priv, key, map[string]string{"C": "3"}),
	)
	ag := newTestAgent(t, "", priv)
	ag.signFn = func(k ssh.PublicKey, data []byte) (*ssh.Signature, error) {
		time.Sleep(350 * time.Millisecond)
		return ag.Agent.Sign(k, data)
	}
	agentSeam(t, ag)
	agentDial = func(socket string, deadline time.Time) (credentials.AgentConn, error) {
		c, srv := net.Pipe()
		go func() { _ = agent.ServeAgent(ag, srv); srv.Close() }()
		t.Cleanup(func() { c.Close(); srv.Close() })
		return credentials.NewAgentConn(deadlineDeaf{c}), nil
	}
	calls, _ := passphraseSeam(t, derivedFor(t, priv, key))
	var errBuf bytes.Buffer
	if err := develop(launchFake(p), ttyStreams(&errBuf), p, rv, false, CredentialAsk); err != nil {
		t.Fatalf("%v\n%s", err, errBuf.String())
	}
	out := errBuf.String()
	if !strings.Contains(out, "pass ran out of time") || strings.Contains(out, "unlocked by SSH key") || *calls != 1 {
		t.Fatalf("a spent budget must stop the pass before any file is tried (prompts %d):\n%s", *calls, out)
	}
}

// A template the catalog marks invalid still has its block read: `where`
// lists the key it names beside the catalog's problem, and finds it when
// asked for that key.
func TestUnlockKeyWhereReadsAnInvalidTemplatesBlock(t *testing.T) {
	testPaths(t)
	home := mustHome(t)
	_, key := unlockTestKey(t, 1)
	bad := filepath.Join(home, "templates", "broken", "template.config")
	if err := hostopen.PlainMkdirAll(filepath.Dir(bad), 0o755, hostopen.TestHarness); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(bad, "[package]\nversion = 3\n\n"+credBlockWithNote(credIdentityA, credRecipientA, key.String())); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{"all": nil, "filtered": {key.String()}} {
		var out bytes.Buffer
		if err := CredentialsUnlockKeyWhere(Streams{Out: &out, Err: &bytes.Buffer{}}, args); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); !strings.Contains(got, "template broken\t"+bad+"\t"+key.Fingerprint()) || !strings.Contains(got, "the catalog cannot load it") {
			t.Fatalf("%s: the invalid template's key is not listed:\n%s", name, got)
		}
	}
}

// The file being written is never "above" itself: a project config that
// names a key, with nothing above naming one, is offered nothing -- by set
// or by the editor.
func TestTheFileBeingWrittenIsNotOfferedItsOwnKey(t *testing.T) {
	proj, _, _ := keyLockedProject(t, 1)
	tgt := projectCredTarget(testPathsFor(t, proj))
	if k, from, ok := unlockKeyAbove(tgt); ok {
		t.Fatalf("the project was offered its own key %s from %s", k.Fingerprint(), from)
	}
	a := &credentialAdmin{s: ttyStreams(&bytes.Buffer{}), t: tgt}
	if _, _, ok := a.UnlockKeyAbove(); ok {
		t.Fatal("the editor would pre-select the project's own key")
	}
	passphraseSeam(t, "v2")
	var errBuf bytes.Buffer
	if err := CredentialsSetWithUnlockKey(ttyStreams(&errBuf), proj, "K2", false, false, "", ""); err != nil {
		t.Fatalf("%v\n%s", err, errBuf.String())
	}
	if strings.Contains(errBuf.String(), "use SSH unlock key") {
		t.Fatalf("set offered a key:\n%s", errBuf.String())
	}
}
