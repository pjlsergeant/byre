package commands

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/hostopen"
	"github.com/pjlsergeant/byre/internal/packages"
	"github.com/pjlsergeant/byre/internal/tomldoc"
)

// unlockTestKey is a deterministic Ed25519 key: seed bytes all n.
func unlockTestKey(t *testing.T, n byte) (ed25519.PrivateKey, credentials.UnlockKey) {
	t.Helper()
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{n}, ed25519.SeedSize))
	pub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		t.Fatal(err)
	}
	k, err := credentials.UnlockKeyFrom(pub)
	if err != nil {
		t.Fatal(err)
	}
	return priv, k
}

// derivedFor is the passphrase key produces, computed without byre's agent
// session: what every surface must agree with.
func derivedFor(t *testing.T, priv ed25519.PrivateKey, key credentials.UnlockKey) string {
	t.Helper()
	kr := agent.NewKeyring()
	if err := kr.Add(agent.AddedKey{PrivateKey: priv}); err != nil {
		t.Fatal(err)
	}
	sig, err := credentials.SignUnlockRequest(kr, key)
	if err != nil {
		t.Fatal(err)
	}
	pw, err := credentials.PassphraseFromSignature(key, sig)
	if err != nil {
		t.Fatal(err)
	}
	return pw
}

// testAgent is an in-process SSH agent: a keyring, with signing overridable
// and every signature request counted per key.
type testAgent struct {
	agent.Agent
	mu    sync.Mutex
	signs map[string]int
	// signFn replaces signing when set (refuse, hang, vary).
	signFn func(key ssh.PublicKey, data []byte) (*ssh.Signature, error)
}

func newTestAgent(t *testing.T, comment string, privs ...ed25519.PrivateKey) *testAgent {
	t.Helper()
	kr := agent.NewKeyring()
	for _, p := range privs {
		if err := kr.Add(agent.AddedKey{PrivateKey: p, Comment: comment}); err != nil {
			t.Fatal(err)
		}
	}
	return &testAgent{Agent: kr, signs: map[string]int{}}
}

func (a *testAgent) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
	a.mu.Lock()
	a.signs[ssh.FingerprintSHA256(key)]++
	fn := a.signFn
	a.mu.Unlock()
	if fn != nil {
		return fn(key, data)
	}
	return a.Agent.Sign(key, data)
}

func (a *testAgent) signCount(k credentials.UnlockKey) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.signs[k.Fingerprint()]
}

func (a *testAgent) totalSigns() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, v := range a.signs {
		n += v
	}
	return n
}

// agentSeam points byre's agent dial at a. Returns the dial count.
func agentSeam(t *testing.T, a agent.Agent) *int {
	t.Helper()
	t.Setenv(agentSocketEnv, "/fake/agent.sock")
	old := agentDial
	t.Cleanup(func() { agentDial = old })
	dials := 0
	agentDial = func(socket string, deadline time.Time) (credentials.AgentConn, error) {
		dials++
		c, srv := net.Pipe()
		go func() { _ = agent.ServeAgent(a, srv); srv.Close() }()
		t.Cleanup(func() { c.Close(); srv.Close() })
		if err := c.SetDeadline(deadline); err != nil {
			return nil, err
		}
		return credentials.NewAgentConn(c), nil
	}
	return &dials
}

// shortAgentBounds shortens the agent waits so a silent agent costs
// milliseconds.
func shortAgentBounds(t *testing.T) {
	t.Helper()
	oc, os_ := agentConnectBound, agentSignBound
	t.Cleanup(func() { agentConnectBound, agentSignBound = oc, os_ })
	agentConnectBound, agentSignBound = 200*time.Millisecond, 300*time.Millisecond
}

// mustRead reads a test file.
func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mustBlock(t *testing.T, raw []byte) config.CredentialsBlock {
	t.Helper()
	b, ok, err := config.ParseCredentialsBlock(raw)
	if err != nil || !ok {
		t.Fatalf("no usable block: ok=%v err=%v\n%s", ok, err, raw)
	}
	return b
}

// envFromHostSection is the [env_from_host] table's text: the value rows an
// identity rewrap must leave byte-identical.
func envFromHostSection(t *testing.T, raw []byte) string {
	t.Helper()
	s := string(raw)
	i := strings.Index(s, "[env_from_host]")
	if i < 0 {
		t.Fatalf("no [env_from_host]:\n%s", s)
	}
	rest := s[i:]
	if j := strings.Index(rest[1:], "\n["); j >= 0 {
		rest = rest[:j+1]
	}
	return rest
}

// projectWithCredential is a project config holding one credential under
// passphrase pw.
func projectWithCredential(t *testing.T, pw string) (proj, path string) {
	t.Helper()
	_, proj = testPaths(t)
	passphraseSeam(t, pw, pw, "sk-live-1")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "STRIPE_KEY", false, false, ""); err != nil {
		t.Fatalf("set: %v", err)
	}
	return proj, projectConfigPath(t, proj)
}

// writeNote puts unlock_key into a file's [credentials] table by hand, as a
// hand edit or another writer would.
func writeNote(t *testing.T, path, note string) {
	t.Helper()
	doc, err := tomldoc.Load(mustRead(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.SetKey(credentialsTable, config.UnlockKeyField, strconv.Quote(note)); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(path, string(doc.Bytes())); err != nil {
		t.Fatal(err)
	}
}

// noPrompt fails the test if anything asks for a passphrase.
func noPrompt(t *testing.T) {
	t.Helper()
	passphraseSeam(t)
}

func TestUnlockKeySetLocksAPassphraseFileToTheKey(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	priv, key := unlockTestKey(t, 1)
	ag := newTestAgent(t, "unlock@test", priv)
	agentSeam(t, ag)
	before := mustRead(t, path)
	passphraseSeam(t, "typed-pw") // the current passphrase, asked once
	var errBuf bytes.Buffer
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{key.String() + " me@laptop"}, false, ""); err != nil {
		t.Fatalf("unlock-key set: %v\n%s", err, errBuf.String())
	}
	after := mustRead(t, path)
	if envFromHostSection(t, after) != envFromHostSection(t, before) {
		t.Fatalf("value rows must stay byte-identical:\n%s\n---\n%s", before, after)
	}
	b := mustBlock(t, after)
	if !b.HasUnlockKey || b.UnlockKeyRaw != key.String() {
		t.Fatalf("unlock_key not written in its two-field form: %+v", b)
	}
	if b.Recipient != mustBlock(t, before).Recipient {
		t.Fatal("the identity must not change")
	}
	derived := derivedFor(t, priv, key)
	if v, _ := openCredRow(t, path, derived, "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatalf("the derived passphrase must open the row: %q", v)
	}
	if _, err := credentials.UnwrapIdentity(b.Identity, "typed-pw"); !errors.Is(err, credentials.ErrBadPassphrase) {
		t.Fatalf("the old passphrase must no longer open it: %v", err)
	}
	if ag.signCount(key) != 2 {
		t.Fatalf("set asks for two signatures to check repeatability, asked %d", ag.signCount(key))
	}
	out := errBuf.String()
	for _, want := range []string{credentials.DedicatedKeySentence, "unlock-key show", "unlock@test", key.Fingerprint()} {
		if !strings.Contains(out, want) {
			t.Errorf("set output missing %q:\n%s", want, out)
		}
	}
}

func TestUnlockKeySetWithTheKeyInForceWritesNothing(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	priv, key := unlockTestKey(t, 1)
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "typed-pw")
	var errBuf bytes.Buffer
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatal(err)
	}
	locked := mustRead(t, path)
	noPrompt(t)
	errBuf.Reset()
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(mustRead(t, path), locked) {
		t.Fatal("set with the key already in force must write nothing")
	}
	if !strings.Contains(errBuf.String(), "already unlocks with SSH key") {
		t.Fatalf("must say so: %s", errBuf.String())
	}
}

// After unset, set with the same key finds the file already locked to the
// key's passphrase and needs no prompt -- the way back.
func TestUnlockKeyUnsetThenSetNeedsNoPrompt(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	priv, key := unlockTestKey(t, 1)
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "typed-pw")
	var errBuf bytes.Buffer
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatal(err)
	}
	locked := mustBlock(t, mustRead(t, path))
	if err := CredentialsUnlockKeyUnset(ttyStreams(&errBuf), proj, false, ""); err != nil {
		t.Fatal(err)
	}
	unset := mustBlock(t, mustRead(t, path))
	if unset.UnlockKeyPresent {
		t.Fatal("unset must remove unlock_key")
	}
	// The passphrase is unchanged: the identity bytes are the same.
	if !bytes.Equal(unset.Identity, locked.Identity) {
		t.Fatal("unset must leave the passphrase (the wrapped identity) alone")
	}
	if !strings.Contains(errBuf.String(), "still opens the file when pasted") {
		t.Fatalf("unset must say the passphrase still works: %s", errBuf.String())
	}
	noPrompt(t)
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatalf("set after unset: %v", err)
	}
	again := mustBlock(t, mustRead(t, path))
	if !again.HasUnlockKey || !bytes.Equal(again.Identity, locked.Identity) {
		t.Fatalf("set after unset must write only the note: %+v", again)
	}
}

func TestUnlockKeyUnsetWithNothingToUnsetWritesNothing(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	before := mustRead(t, path)
	var errBuf bytes.Buffer
	if err := CredentialsUnlockKeyUnset(ttyStreams(&errBuf), proj, false, ""); err != nil {
		t.Fatalf("unset with no note must exit 0: %v", err)
	}
	if !bytes.Equal(mustRead(t, path), before) || !strings.Contains(errBuf.String(), "names no SSH unlock key") {
		t.Fatalf("must write nothing and say so: %s", errBuf.String())
	}
}

// Replacing a key takes the current passphrase from the OLD key, and warns
// that a leaked copy still opens with the old passphrase.
func TestUnlockKeySetReplacingAKeyTakesTheCurrentPassphraseFromTheOldKey(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	oldPriv, oldKey := unlockTestKey(t, 1)
	newPriv, newKey := unlockTestKey(t, 2)
	agentSeam(t, newTestAgent(t, "", oldPriv, newPriv))
	passphraseSeam(t, "typed-pw")
	var errBuf bytes.Buffer
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{oldKey.String()}, false, ""); err != nil {
		t.Fatal(err)
	}
	noPrompt(t)
	errBuf.Reset()
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{newKey.String()}, false, ""); err != nil {
		t.Fatalf("replace: %v\n%s", err, errBuf.String())
	}
	if v, _ := openCredRow(t, path, derivedFor(t, newPriv, newKey), "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatal("the new key's passphrase must open the file")
	}
	if !strings.Contains(errBuf.String(), "this replaced SSH key "+oldKey.Fingerprint()) || !strings.Contains(errBuf.String(), "changing the key is not enough") {
		t.Fatalf("the replaced-key leak note is missing: %s", errBuf.String())
	}
}

// A note whose key no longer opens the file (the passphrase changed by hand)
// is the stale note set repairs: it says so, prompts, and writes.
func TestUnlockKeySetRepairsAStaleNote(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	priv, key := unlockTestKey(t, 1)
	writeNote(t, path, key.String())
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "typed-pw")
	var errBuf bytes.Buffer
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatalf("repair: %v\n%s", err, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "this repairs the note") {
		t.Fatalf("stale note not named before the prompt: %s", errBuf.String())
	}
	if v, _ := openCredRow(t, path, derivedFor(t, priv, key), "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatal("after the repair the key's passphrase must open the file")
	}
}

func TestUnlockKeySetRefusals(t *testing.T) {
	priv, key := unlockTestKey(t, 1)
	t.Run("no block", func(t *testing.T) {
		_, proj := testPaths(t)
		agentSeam(t, newTestAgent(t, "", priv))
		err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, "")
		if err == nil || !strings.Contains(err.Error(), "no [credentials] block") || !strings.Contains(err.Error(), "byre credentials set KEY --unlock-key") {
			t.Fatalf("want the no-block rule naming set --unlock-key, got %v", err)
		}
	})
	t.Run("not in the agent", func(t *testing.T) {
		proj, path := projectWithCredential(t, "pw")
		before := mustRead(t, path)
		agentSeam(t, newTestAgent(t, ""))
		err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, "")
		if err == nil || !strings.Contains(err.Error(), "is not in your agent") || !strings.Contains(err.Error(), key.Fingerprint()) {
			t.Fatalf("want the not-in-agent rule, got %v", err)
		}
		if !bytes.Equal(mustRead(t, path), before) {
			t.Fatal("nothing may be written")
		}
	})
	t.Run("signatures differ", func(t *testing.T) {
		proj, path := projectWithCredential(t, "pw")
		before := mustRead(t, path)
		ag := newTestAgent(t, "", priv)
		n := 0
		ag.signFn = func(k ssh.PublicKey, data []byte) (*ssh.Signature, error) {
			sig, err := ag.Agent.Sign(k, data)
			n++
			if err == nil && n == 2 {
				sig.Blob[0] ^= 1
			}
			return sig, err
		}
		agentSeam(t, ag)
		err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, "")
		if err == nil || !strings.Contains(err.Error(), UnlockKeyNotRepeatable) {
			t.Fatalf("want the repeatability rule, got %v", err)
		}
		if !bytes.Equal(mustRead(t, path), before) {
			t.Fatal("nothing may be written")
		}
	})
	t.Run("agent refuses", func(t *testing.T) {
		proj, _ := projectWithCredential(t, "pw")
		ag := newTestAgent(t, "", priv)
		ag.signFn = func(ssh.PublicKey, []byte) (*ssh.Signature, error) { return nil, errors.New("denied") }
		agentSeam(t, ag)
		err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, "")
		if err == nil || !strings.Contains(err.Error(), "refused to sign") {
			t.Fatalf("want the refusal named, got %v", err)
		}
	})
	t.Run("agent never answers", func(t *testing.T) {
		shortAgentBounds(t)
		proj, path := projectWithCredential(t, "pw")
		before := mustRead(t, path)
		ag := newTestAgent(t, "", priv)
		ag.signFn = func(ssh.PublicKey, []byte) (*ssh.Signature, error) { select {} }
		agentSeam(t, ag)
		start := time.Now()
		err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, "")
		if err == nil || !strings.Contains(err.Error(), "did not answer") {
			t.Fatalf("want the timeout named, got %v", err)
		}
		if time.Since(start) > 5*time.Second {
			t.Fatal("the signature wait was not bounded")
		}
		if !bytes.Equal(mustRead(t, path), before) {
			t.Fatal("a timeout writes nothing")
		}
	})
	t.Run("no agent", func(t *testing.T) {
		proj, _ := projectWithCredential(t, "pw")
		t.Setenv(agentSocketEnv, "")
		err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, "")
		if err == nil || !strings.Contains(err.Error(), "no SSH agent reachable") {
			t.Fatalf("want no-agent, got %v", err)
		}
	})
	t.Run("rsa key", func(t *testing.T) {
		proj, _ := projectWithCredential(t, "pw")
		err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{"ssh-rsa", "AAAAB3NzaC1yc2E="}, false, "")
		if err == nil || !strings.Contains(err.Error(), credentials.UnlockKeyTypeRule) {
			t.Fatalf("want the key-type rule, got %v", err)
		}
	})
}

// `set KEY --unlock-key` on a file's first credential: the identity is
// minted under the key's passphrase, with the note in the same write. It
// keeps what minting says today.
func TestCredentialsSetWithUnlockKeyMintsUnderTheKey(t *testing.T) {
	_, proj := testPaths(t)
	path := projectConfigPath(t, proj)
	// An orphan row, so the orphan warning is due.
	if err := config.AtomicWrite(path, "[env_from_host]\nOLD = \"encrypted:AAAA\"\n"); err != nil {
		t.Fatal(err)
	}
	priv, key := unlockTestKey(t, 3)
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "value-1") // only the value; no passphrase is typed
	var errBuf bytes.Buffer
	if err := CredentialsSetWithUnlockKey(ttyStreams(&errBuf), proj, "NEW_KEY", false, false, "", key.String()+" comment"); err != nil {
		t.Fatalf("set --unlock-key: %v\n%s", err, errBuf.String())
	}
	b := mustBlock(t, mustRead(t, path))
	if !b.HasUnlockKey || b.UnlockKeyRaw != key.String() {
		t.Fatalf("the note must land with the minted identity: %+v", b)
	}
	if v, _ := openCredRow(t, path, derivedFor(t, priv, key), "NEW_KEY"); string(v) != "value-1" {
		t.Fatal("the key's passphrase must open the new row")
	}
	out := errBuf.String()
	for _, want := range []string{"credential row whose identity is missing", "has no credentials identity yet", "unlock-key show", credentials.DedicatedKeySentence} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestCredentialsSetUnlockKeyRefusedOnAFileWithABlock(t *testing.T) {
	proj, _ := projectWithCredential(t, "pw")
	_, key := unlockTestKey(t, 3)
	err := CredentialsSetWithUnlockKey(ttyStreams(&bytes.Buffer{}), proj, "X", false, false, "", key.String())
	if err == nil || !strings.Contains(err.Error(), "already has a [credentials] block") || !strings.Contains(err.Error(), "byre credentials unlock-key set") {
		t.Fatalf("want the first-credential rule naming unlock-key set, got %v", err)
	}
}

// The offer: a key named in a file ABOVE is offered at a first credential;
// the nearest wins; a key named only below is never offered.
func TestCredentialsSetOffersAKeyNamedAbove(t *testing.T) {
	_, proj := testPaths(t)
	home := mustHome(t)
	gPriv, gKey := unlockTestKey(t, 4)
	lPriv, lKey := unlockTestKey(t, 5)
	agentSeam(t, newTestAgent(t, "", gPriv, lPriv))
	// The global file names gKey, the layer lKey; the project extends the layer.
	passphraseSeam(t, "v")
	if err := CredentialsSetWithUnlockKey(ttyStreams(&bytes.Buffer{}), proj, "G", false, true, "", gKey.String()); err != nil {
		t.Fatal(err)
	}
	layerPath := config.LayerPath(home, "acme")
	if err := hostopen.PlainMkdirAll(filepath.Dir(layerPath), 0o755, hostopen.TestHarness); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(layerPath, "[env]\nA = \"b\"\n"); err != nil {
		t.Fatal(err)
	}
	// The layer's first credential is offered the global key: decline it, and
	// name lKey with the flag instead.
	var errBuf bytes.Buffer
	passphraseSeam(t, "v")
	if err := CredentialsSetWithUnlockKey(ttyStreams(&errBuf), proj, "L", false, false, "acme", lKey.String()); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(projectConfigPath(t, proj), "extends = \"acme\"\n"); err != nil {
		t.Fatal(err)
	}
	// The project's first credential: Enter accepts the nearest key, the
	// layer's.
	errBuf.Reset()
	passphraseSeam(t, "v")
	s := ttyStreams(&errBuf)
	s.In = strings.NewReader("\n")
	if err := CredentialsSet(s, proj, "P", false, false, ""); err != nil {
		t.Fatalf("set with the offer: %v\n%s", err, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "use SSH unlock key "+lKey.Fingerprint()+" from layer acme") {
		t.Fatalf("the nearest key above must be offered: %s", errBuf.String())
	}
	b := mustBlock(t, mustRead(t, projectConfigPath(t, proj)))
	if !b.HasUnlockKey || !b.UnlockKey.Equal(lKey) {
		t.Fatalf("accepting the offer must lock the file to that key: %+v", b)
	}

	// A layer whose only key-naming file is BELOW it (a project) is offered
	// nothing: the global file here names no key.
	t.Setenv("BYRE_HOME", t.TempDir())
	_, proj2 := testPaths(t)
	home2 := mustHome(t)
	lp := config.LayerPath(home2, "solo")
	if err := hostopen.PlainMkdirAll(filepath.Dir(lp), 0o755, hostopen.TestHarness); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(lp, "[env]\nA = \"b\"\n"); err != nil {
		t.Fatal(err)
	}
	passphraseSeam(t, "v")
	if err := CredentialsSetWithUnlockKey(ttyStreams(&bytes.Buffer{}), proj2, "P", false, false, "", gKey.String()); err != nil {
		t.Fatal(err)
	}
	errBuf.Reset()
	passphraseSeam(t, "pw", "pw", "v")
	if err := CredentialsSet(ttyStreams(&errBuf), proj2, "L", false, false, "solo"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(errBuf.String(), "use SSH unlock key") {
		t.Fatalf("a key named only below must never be offered: %s", errBuf.String())
	}
}

// rekey on a file that names a key takes the current passphrase from the
// agent, and a typed new passphrase removes the note in the same write.
func TestCredentialsRekeyFromTheAgentRemovesTheNote(t *testing.T) {
	_, proj := testPaths(t)
	path := projectConfigPath(t, proj)
	priv, key := unlockTestKey(t, 6)
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "v")
	if err := CredentialsSetWithUnlockKey(ttyStreams(&bytes.Buffer{}), proj, "K", false, false, "", key.String()); err != nil {
		t.Fatal(err)
	}
	before := mustRead(t, path)
	_, prompts := passphraseSeam(t, "typed-new", "typed-new") // new + confirm only
	var errBuf bytes.Buffer
	if err := CredentialsRekey(ttyStreams(&errBuf), proj, false, ""); err != nil {
		t.Fatalf("rekey: %v\n%s", err, errBuf.String())
	}
	for _, p := range *prompts {
		if strings.Contains(p, "current passphrase") {
			t.Fatalf("the agent opened the file; nothing should ask for the current passphrase: %v", *prompts)
		}
	}
	after := mustRead(t, path)
	if mustBlock(t, after).UnlockKeyPresent {
		t.Fatal("a typed rekey must remove unlock_key")
	}
	if envFromHostSection(t, after) != envFromHostSection(t, before) {
		t.Fatal("value rows must stay byte-identical")
	}
	if v, _ := openCredRow(t, path, "typed-new", "K"); string(v) != "v" {
		t.Fatal("the typed passphrase must open the file")
	}
	if !strings.Contains(errBuf.String(), "removed this file's SSH unlock key") {
		t.Fatalf("rekey must say the note went: %s", errBuf.String())
	}
}

// The editor's rekey is the same mutation: a typed new passphrase removes
// the note.
func TestEditorRekeyRemovesTheNote(t *testing.T) {
	p, proj := testPaths(t)
	path := projectConfigPath(t, proj)
	priv, key := unlockTestKey(t, 6)
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "v")
	if err := CredentialsSetWithUnlockKey(ttyStreams(&bytes.Buffer{}), proj, "K", false, false, "", key.String()); err != nil {
		t.Fatal(err)
	}
	var errBuf bytes.Buffer
	a := &credentialAdmin{s: ttyStreams(&errBuf), t: projectCredTarget(p)}
	if _, err := a.Rekey(derivedFor(t, priv, key), "typed", diskBase(t, a)); err != nil {
		t.Fatal(err)
	}
	if mustBlock(t, mustRead(t, path)).UnlockKeyPresent {
		t.Fatal("the editor's typed rekey must remove unlock_key")
	}
}

func TestUnlockKeyShow(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	priv, key := unlockTestKey(t, 7)
	ag := newTestAgent(t, "", priv)
	agentSeam(t, ag)
	passphraseSeam(t, "typed-pw")
	if err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	s := Streams{Out: &out, Err: &errBuf, In: strings.NewReader(""), TTY: false}
	if err := CredentialsUnlockKeyShow(s, proj, false, ""); err != nil {
		t.Fatalf("show: %v", err)
	}
	if got, want := out.String(), derivedFor(t, priv, key)+"\n"; got != want {
		t.Fatalf("show printed %q, want exactly the passphrase and a newline %q", got, want)
	}
	if !strings.Contains(errBuf.String(), UnlockKeyShowSecretWarning) {
		t.Fatalf("show must warn on stderr: %s", errBuf.String())
	}

	// Every failure prints nothing on stdout.
	fail := func(name, wantFrag string) {
		t.Helper()
		out.Reset()
		err := CredentialsUnlockKeyShow(s, proj, false, "")
		if err == nil || !strings.Contains(err.Error(), wantFrag) {
			t.Errorf("%s: want an error naming %q, got %v", name, wantFrag, err)
		}
		if out.Len() != 0 {
			t.Errorf("%s: printed on stdout: %q", name, out.String())
		}
	}
	ag.signFn = func(ssh.PublicKey, []byte) (*ssh.Signature, error) { return nil, errors.New("denied") }
	fail("refusal", "refused to sign")
	ag.signFn = nil

	locked := mustRead(t, path)
	// A stale note: the passphrase it yields no longer opens the file.
	_, other := unlockTestKey(t, 8)
	if err := config.AtomicWrite(path, strings.Replace(string(locked), key.String(), other.String(), 1)); err != nil {
		t.Fatal(err)
	}
	otherPriv, _ := unlockTestKey(t, 8)
	if err := ag.Agent.Add(agent.AddedKey{PrivateKey: otherPriv}); err != nil {
		t.Fatal(err)
	}
	fail("stale note", "does not open")
	if err := config.AtomicWrite(path, strings.Replace(string(locked), key.String(), "ssh-rsa AAAA", 1)); err != nil {
		t.Fatal(err)
	}
	fail("malformed note", "is not an SSH unlock key")
	if err := config.AtomicWrite(path, strings.Replace(string(locked), "unlock_key = \""+key.String()+"\"\n", "", 1)); err != nil {
		t.Fatal(err)
	}
	fail("no note", "names no SSH unlock key")
	if err := config.AtomicWrite(path, "[env]\nA = \"b\"\n"); err != nil {
		t.Fatal(err)
	}
	fail("no block", "no [credentials] block")
}

// where lists every file naming a key: the global file, layers (a
// symlinked layer directory included), stored projects -- and a file it
// cannot read, never skipped. Filtered by key.
func TestUnlockKeyWhere(t *testing.T) {
	_, proj := testPaths(t)
	home := mustHome(t)
	priv1, key1 := unlockTestKey(t, 1)
	priv2, key2 := unlockTestKey(t, 2)
	agentSeam(t, newTestAgent(t, "", priv1, priv2))
	set := func(global bool, layer, key string) {
		t.Helper()
		passphraseSeam(t, "v")
		if err := CredentialsSetWithUnlockKey(ttyStreams(&bytes.Buffer{}), proj, "K", false, global, layer, key); err != nil {
			t.Fatal(err)
		}
	}
	set(true, "", key1.String())
	set(false, "", key2.String())
	mkLayer := func(dir string) string {
		t.Helper()
		p := filepath.Join(dir, config.LayerConfigName)
		if err := hostopen.PlainMkdirAll(dir, 0o755, hostopen.TestHarness); err != nil {
			t.Fatal(err)
		}
		if err := config.AtomicWrite(p, "[env]\nA = \"b\"\n"); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mkLayer(filepath.Join(config.LayersDir(home), "plain"))
	set(false, "plain", key1.String())
	// A symlinked layer directory, pointing outside the layers dir.
	target := t.TempDir()
	mkLayer(target)
	if err := hostopen.PlainSymlink(target, filepath.Join(config.LayersDir(home), "linked"), hostopen.TestHarness); err != nil {
		t.Fatal(err)
	}
	set(false, "linked", key2.String())
	// A second stored project whose config does not parse.
	bad := filepath.Join(home, "projects", "bad0000", config.ProjectConfigName)
	if err := hostopen.PlainMkdirAll(filepath.Dir(bad), 0o755, hostopen.TestHarness); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(bad, "[credentials\nnot toml"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := CredentialsUnlockKeyWhere(Streams{Out: &out, Err: &bytes.Buffer{}}, nil); err != nil {
		t.Fatal(err)
	}
	all := out.String()
	for _, want := range []string{
		"global config\t", key1.Fingerprint(),
		"layer plain\t", "layer linked\t", key2.Fingerprint(),
		"project bad0000\t", "cannot read its [credentials] block",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("where missing %q:\n%s", want, all)
		}
	}
	if n := strings.Count(all, "\n"); n != 5 {
		t.Errorf("want 5 lines (global, two layers, two projects), got %d:\n%s", n, all)
	}

	out.Reset()
	if err := CredentialsUnlockKeyWhere(Streams{Out: &out, Err: &bytes.Buffer{}}, []string{key1.String()}); err != nil {
		t.Fatal(err)
	}
	filtered := out.String()
	if strings.Contains(filtered, key2.Fingerprint()) || !strings.Contains(filtered, "layer plain") || !strings.Contains(filtered, "global config") {
		t.Fatalf("filtered by key1:\n%s", filtered)
	}
	if !strings.Contains(filtered, "project bad0000") {
		t.Fatalf("an unreadable file is listed even when filtered:\n%s", filtered)
	}
}

// list adds one stderr line per cascade file with a block, saying how it
// unlocks by what the file says today.
func TestCredentialsListUnlockLines(t *testing.T) {
	_, proj := testPaths(t)
	priv, key := unlockTestKey(t, 1)
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "v")
	if err := CredentialsSetWithUnlockKey(ttyStreams(&bytes.Buffer{}), proj, "K", false, false, "", key.String()); err != nil {
		t.Fatal(err)
	}
	passphraseSeam(t, "pw", "pw", "g")
	if err := CredentialsSet(ttyStreams(&bytes.Buffer{}), proj, "G", false, true, ""); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	if err := CredentialsList(Streams{Out: &out, Err: &errBuf}, proj); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"global config: unlock: passphrase", "project config: unlock: names SSH key " + key.Fingerprint()} {
		if !strings.Contains(errBuf.String(), want) {
			t.Errorf("list stderr missing %q:\n%s", want, errBuf.String())
		}
	}
	if strings.Contains(out.String(), "unlock:") {
		t.Fatalf("the rows on stdout are unchanged: %s", out.String())
	}

	// A malformed note is the diagnostic, with its repair, and list goes on.
	path := projectConfigPath(t, proj)
	raw := strings.Replace(string(mustRead(t, path)), key.String(), "ssh-rsa AAAA", 1)
	if err := config.AtomicWrite(path, raw); err != nil {
		t.Fatal(err)
	}
	errBuf.Reset()
	out.Reset()
	if err := CredentialsList(Streams{Out: &out, Err: &errBuf}, proj); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errBuf.String(), "is not an SSH unlock key") || !strings.Contains(errBuf.String(), "unlock-key unset") {
		t.Fatalf("malformed note line: %s", errBuf.String())
	}
	if !strings.Contains(out.String(), "K\tenv\tproject") {
		t.Fatalf("a malformed note must not hide the rows: %s", out.String())
	}
}

// Text from outside byre -- the agent's key comment, the socket path -- is
// bounded and escaped on every printer.
func TestUnlockKeyOutsideTextIsEscaped(t *testing.T) {
	proj, _ := projectWithCredential(t, "typed-pw")
	priv, key := unlockTestKey(t, 1)
	agentSeam(t, newTestAgent(t, "evil\x1b[31mcomment\x1b]0;title\x07", priv))
	passphraseSeam(t, "typed-pw")
	var errBuf bytes.Buffer
	if err := CredentialsUnlockKeySet(ttyStreams(&errBuf), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(errBuf.String(), "\x1b\x07") || !strings.Contains(errBuf.String(), "evilcomment") {
		t.Fatalf("the key comment reached the terminal raw: %q", errBuf.String())
	}

	// The socket path, on the did-not-answer line.
	old := agentDial
	t.Cleanup(func() { agentDial = old })
	agentDial = credentials.DialAgent
	t.Setenv(agentSocketEnv, "/nonexistent/\x1b[2Jsock")
	_, err := openAgentSession()
	if err == nil || strings.Contains(err.Error(), "\x1b") || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("socket path must be escaped on the did-not-answer line: %q", err)
	}
}

// The connect is bounded on its own: a dial that never completes by itself
// is handed a deadline within the connect bound, and that deadline is what
// ends the wait.
func TestAgentSessionBoundsABlockedDial(t *testing.T) {
	shortAgentBounds(t)
	old := agentDial
	t.Cleanup(func() { agentDial = old })
	var given time.Time
	agentDial = func(socket string, deadline time.Time) (credentials.AgentConn, error) {
		given = deadline
		time.Sleep(time.Until(deadline)) // blocks until, and only until, the deadline
		return nil, errors.New("dial: deadline exceeded")
	}
	t.Setenv(agentSocketEnv, "/run/agent.sock")
	start := time.Now()
	if _, err := openAgentSession(); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("want did-not-answer, got %v", err)
	}
	if bound := given.Sub(start); bound <= 0 || bound > agentConnectBound+50*time.Millisecond {
		t.Fatalf("the dial's deadline is %v after the start, want the %v connect bound", bound, agentConnectBound)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("the connect wait was not bounded")
	}
}

// A socket that connects and then says nothing: the listener accepts
// nothing, the connect itself completes into its backlog, and the key list
// is what waits -- bounded by the deadline the dial set on the connection.
func TestAgentSessionBoundsASilentSocket(t *testing.T) {
	shortAgentBounds(t)
	sock := filepath.Join(t.TempDir(), "agent.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	t.Setenv(agentSocketEnv, sock)
	start := time.Now()
	if _, err := openAgentSession(); err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("want did-not-answer, got %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("the list wait was not bounded")
	}
}

// A non-Ed25519 key in an agent is never usable, whatever the agent holds.
func TestUnlockKeySetRefusesAnECDSAKeyByType(t *testing.T) {
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := ssh.NewPublicKey(&ec.PublicKey)
	proj, _ := projectWithCredential(t, "pw")
	err = CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{string(ssh.MarshalAuthorizedKey(pub))}, false, "")
	if err == nil || !strings.Contains(err.Error(), credentials.UnlockKeyTypeRule) || !strings.Contains(err.Error(), "ecdsa-sha2-nistp256") {
		t.Fatalf("want the type rule naming the type, got %v", err)
	}
}

func credBlockWithNote(identity, recipient, note string) string {
	return fmt.Sprintf("[credentials]\nidentity = %q\nrecipient = %q\nunlock_key = %q\n\n", identity, recipient, note)
}

// unlock_key appearing, changing or vanishing is a credential review line,
// on a block with no rows too, compared by the value each file holds.
func TestCredentialReviewNamesTheUnlockKey(t *testing.T) {
	_, k1 := unlockTestKey(t, 1)
	_, k2 := unlockTestKey(t, 2)
	plain := []byte("agent = \"none\"\n" + credBlock(credIdentityA, credRecipientA))
	with := func(note string) []byte {
		return []byte("agent = \"none\"\n" + credBlockWithNote(credIdentityA, credRecipientA, note))
	}
	cases := []struct {
		name          string
		before, after []byte
		want          []string
	}{
		{"appearing", plain, with(k1.String()), []string{"makes the file's credentials unlock with SSH key " + k1.Fingerprint(), "reject"}},
		{"changing", with(k1.String()), with(k2.String()), []string{"changes the SSH key", k1.Fingerprint() + " -> " + k2.Fingerprint()}},
		{"vanishing", with(k1.String()), plain, []string{"removes the file's SSH unlock key (was " + k1.Fingerprint()}},
		{"to malformed", with(k1.String()), with("ssh-rsa AAAA"), []string{k1.Fingerprint() + " -> a malformed unlock_key"}},
	}
	for _, c := range cases {
		lines := credentialReviewLines(presetSubject, c.before, c.after)
		got := grantTexts(lines)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: review missing %q: %q", c.name, w, got)
			}
		}
		for _, l := range lines {
			if !l.Credential {
				t.Errorf("%s: %q does not carry the credential weight", c.name, l.Text)
			}
		}
		if strings.Contains(got, "identity") {
			t.Errorf("%s: the identity is unchanged, yet named: %q", c.name, got)
		}
	}
	// The same malformed note on both sides is not a change.
	if lines := credentialReviewLines(presetSubject, with("junk"), with("junk")); len(lines) != 0 {
		t.Fatalf("an unchanged malformed note drew lines: %v", lines)
	}
	// A whole block copied from another file shows the identity replacement.
	copied := []byte("agent = \"none\"\n" + credBlockWithNote(credIdentityB, credRecipientB, k2.String()))
	got := grantTexts(credentialReviewLines(presetSubject, with(k1.String()), copied))
	if !strings.Contains(got, "replaces the file's credentials identity") {
		t.Fatalf("a copied block must show the identity replacement: %q", got)
	}
}

// The unlock_key line trips the `apply --yes` refusal, on a block with no
// rows.
func TestPresetApplyYesRefusesAnUnlockKeyChange(t *testing.T) {
	_, k1 := unlockTestKey(t, 1)
	store := "agent = \"none\"\n" + credBlock(credIdentityA, credRecipientA)
	preset := "agent = \"none\"\n" + credBlockWithNote(credIdentityA, credRecipientA, k1.String())
	assertPresetApplyYesCredentialRefusal(t, presetCredentialRefusalCase{
		"unlock key appearing", preset, store, "makes the file's credentials unlock with SSH key",
	})
}

// Templates the catalog cannot load are still files on this machine: each
// is an entry, and so is a catalog that does not load at all.
func TestUnlockKeyWhereListsTemplatesTheCatalogCannotLoad(t *testing.T) {
	testPaths(t)
	home := mustHome(t)
	bad := filepath.Join(home, "templates", "broken", "template.config")
	if err := hostopen.PlainMkdirAll(filepath.Dir(bad), 0o755, hostopen.TestHarness); err != nil {
		t.Fatal(err)
	}
	if err := config.AtomicWrite(bad, "[credentials\nnot toml"); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := CredentialsUnlockKeyWhere(Streams{Out: &out, Err: &bytes.Buffer{}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "template broken\t"+bad) || !strings.Contains(got, "the catalog cannot load it") {
		t.Fatalf("an unloadable template is not listed:\n%s", got)
	}

	old := whereCatalog
	t.Cleanup(func() { whereCatalog = old })
	whereCatalog = func(string) (*packages.Catalog, error) { return nil, errors.New("index unreadable") }
	out.Reset()
	if err := CredentialsUnlockKeyWhere(Streams{Out: &out, Err: &bytes.Buffer{}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "templates\t") || !strings.Contains(got, "the package catalog did not load") || !strings.Contains(got, "index unreadable") {
		t.Fatalf("a catalog failure is not an entry:\n%s", got)
	}
}

// failingWriter accepts limit bytes and then fails, or (short) reports a
// short write with no error, the way a broken writer can.
// echoingWriter fails with an error that embeds the first 10 bytes it was
// given, as a writer's error text can.
type echoingWriter struct{}

func (echoingWriter) Write(p []byte) (int, error) {
	return 0, fmt.Errorf("write failed near %q", p[:min(len(p), 10)])
}

type failingWriter struct {
	limit int
	short bool
	got   bytes.Buffer
}

func (w *failingWriter) Write(p []byte) (int, error) {
	n := min(len(p), w.limit)
	w.got.Write(p[:n])
	w.limit -= n
	if n < len(p) && !w.short {
		return n, errors.New("broken pipe")
	}
	return n, nil
}

// A stdout that fails, or takes only part of the line, is an error: a saved
// partial passphrase is worse than none. The error never carries it.
func TestUnlockKeyShowReportsAFailedWrite(t *testing.T) {
	proj, _ := projectWithCredential(t, "typed-pw")
	priv, key := unlockTestKey(t, 7)
	agentSeam(t, newTestAgent(t, "", priv))
	passphraseSeam(t, "typed-pw")
	if err := CredentialsUnlockKeySet(ttyStreams(&bytes.Buffer{}), proj, []string{key.String()}, false, ""); err != nil {
		t.Fatal(err)
	}
	pw := derivedFor(t, priv, key)
	for name, w := range map[string]io.Writer{
		"error":  &failingWriter{limit: 0},
		"short":  &failingWriter{limit: 10, short: true},
		"echoes": echoingWriter{},
	} {
		t.Run(name, func(t *testing.T) {
			err := CredentialsUnlockKeyShow(Streams{Out: w, Err: &bytes.Buffer{}, In: strings.NewReader("")}, proj, false, "")
			if err == nil || err.Error() != UnlockKeyShowWriteFailed {
				t.Fatalf("a failed write: %v", err)
			}
			for i := 0; i+8 <= len(pw); i++ {
				if strings.Contains(err.Error(), pw[i:i+8]) {
					t.Fatalf("the error carries a piece of the passphrase: %q", err)
				}
			}
		})
	}
}
