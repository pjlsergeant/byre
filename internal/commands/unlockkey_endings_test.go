package commands

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"

	"github.com/pjlsergeant/byre/internal/config"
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
