package commands

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/configui"
	"github.com/pjlsergeant/byre/internal/credentials"
	"github.com/pjlsergeant/byre/internal/project"
)

// A first credential locked to a checked key: the identity is minted under
// the key's passphrase and the note lands in the same write. The key travels
// in its own field; a write carrying a passphrase too is refused.
func TestEditorAdminMintsAFirstCredentialUnderACheckedKey(t *testing.T) {
	credentials.SetWorkFactorForTesting(10)
	p, proj := testPaths(t)
	path := projectConfigPath(t, proj)
	priv, key := unlockTestKey(t, 1)
	ag := newTestAgent(t, "me@laptop", priv)
	agentSeam(t, ag)
	a := &credentialAdmin{s: ttyStreams(&bytes.Buffer{}), t: projectCredTarget(p)}

	c, err := a.CheckUnlockKey(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	if ag.signCount(key) != 2 {
		t.Fatalf("the check asked for %d signatures, want two", ag.signCount(key))
	}
	if c.Fingerprint() != key.Fingerprint() || c.Comment() != "me@laptop" {
		t.Fatalf("checked key names %q %q", c.Fingerprint(), c.Comment())
	}

	both := configui.CredentialWrite{Base: diskBase(t, a), Key: "K", Kind: credentials.KindEnv, Value: []byte("v"), Passphrase: "pw", UnlockKey: c}
	if _, err := a.Set(both); err == nil || !strings.Contains(err.Error(), "carried both") {
		t.Fatalf("a write with a passphrase AND a key: %v", err)
	}

	res, err := a.Set(configui.CredentialWrite{Base: diskBase(t, a), Key: "K", Kind: credentials.KindEnv, Value: []byte("v"), UnlockKey: c})
	if err != nil {
		t.Fatal(err)
	}
	raw := mustRead(t, path)
	if !bytes.Equal(res.File, raw) {
		t.Fatal("the result is not the bytes written")
	}
	if b := mustBlock(t, raw); !b.HasUnlockKey || !b.UnlockKey.Equal(key) {
		t.Fatalf("unlock_key not written with the minted identity: %+v", b)
	}
	if v, _ := openCredRow(t, path, derivedFor(t, priv, key), "K"); string(v) != "v" {
		t.Fatalf("the key's passphrase must open the row: %q", v)
	}
}

// The page's set rides unlock-key set's own plan and write: rows
// byte-identical, the note written, the identity re-wrapped; a plan that
// needs the current passphrase takes it typed; a file moved since the plan
// was made is refused.
func TestEditorAdminSetsAndUnsetsTheUnlockKey(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	p := testPathsFor(t, proj)
	priv, key := unlockTestKey(t, 2)
	agentSeam(t, newTestAgent(t, "", priv))
	a := &credentialAdmin{s: ttyStreams(&bytes.Buffer{}), t: projectCredTarget(p)}
	before := mustRead(t, path)

	plan, err := a.PlanUnlockKey(context.Background(), key, diskBase(t, a))
	if err != nil {
		t.Fatal(err)
	}
	if !plan.NeedsCurrent() || plan.InForce() {
		t.Fatalf("a passphrase file: needsCurrent=%v inForce=%v", plan.NeedsCurrent(), plan.InForce())
	}
	if _, err := a.SetUnlockKey(plan, "nope", diskBase(t, a)); err == nil || !strings.Contains(err.Error(), "wrong passphrase") {
		t.Fatalf("a wrong current passphrase: %v", err)
	}
	if !bytes.Equal(before, mustRead(t, path)) {
		t.Fatal("a refused set wrote")
	}
	res, err := a.SetUnlockKey(plan, "typed-pw", diskBase(t, a))
	if err != nil {
		t.Fatal(err)
	}
	after := mustRead(t, path)
	if !bytes.Equal(res.File, after) || envFromHostSection(t, after) != envFromHostSection(t, before) {
		t.Fatal("the set must return its bytes and leave every row byte-identical")
	}
	if b := mustBlock(t, after); !b.HasUnlockKey || !b.UnlockKey.Equal(key) {
		t.Fatalf("no note: %+v", b)
	}
	if v, _ := openCredRow(t, path, derivedFor(t, priv, key), "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatalf("the key's passphrase must open the row: %q", v)
	}

	// Now in force: the plan says so and needs nothing.
	again, err := a.PlanUnlockKey(context.Background(), key, diskBase(t, a))
	if err != nil || !again.InForce() {
		t.Fatalf("plan over a file locked to the key: inForce=%v err=%v", again != nil && again.InForce(), err)
	}

	// Unset: the note goes, the passphrase stays.
	if _, err := a.UnsetUnlockKey(diskBase(t, a)); err != nil {
		t.Fatal(err)
	}
	if mustBlock(t, mustRead(t, path)).UnlockKeyPresent {
		t.Fatal("unset left the note")
	}
	if v, _ := openCredRow(t, path, derivedFor(t, priv, key), "STRIPE_KEY"); string(v) != "sk-live-1" {
		t.Fatal("unset changed the passphrase")
	}
	if _, err := a.UnsetUnlockKey(diskBase(t, a)); err == nil || !strings.Contains(err.Error(), "names no SSH unlock key") {
		t.Fatalf("unset with nothing to unset: %v", err)
	}

	// After unset the derived passphrase opens the file: no current needed.
	back, err := a.PlanUnlockKey(context.Background(), key, diskBase(t, a))
	if err != nil || back.NeedsCurrent() || back.InForce() {
		t.Fatalf("plan after unset: %v", err)
	}
	stale := diskBase(t, a)
	writeNote(t, path, "garbage") // another writer moves the file
	if _, err := a.SetUnlockKey(back, "", stale); !errors.Is(err, configui.ErrDrift) {
		t.Fatalf("a set over a moved file: %v", err)
	}
}

// ctx ending closes the agent connection: a check waiting on an approval
// returns cancelled, at once, and writes nothing.
func TestEditorAdminAgentWaitEndsWithItsContext(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	p := testPathsFor(t, proj)
	priv, key := unlockTestKey(t, 3)
	ag := newTestAgent(t, "", priv)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	ag.signFn = func(ssh.PublicKey, []byte) (*ssh.Signature, error) {
		<-release
		return nil, errors.New("released")
	}
	agentSeam(t, ag)
	a := &credentialAdmin{s: ttyStreams(&bytes.Buffer{}), t: projectCredTarget(p)}
	before := mustRead(t, path)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := a.PlanUnlockKey(ctx, key, diskBase(t, a))
		done <- err
	}()
	for ag.signCount(key) == 0 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, errUnlockCancelled) {
			t.Fatalf("a cancelled wait returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelling did not end the agent wait")
	}
	if !bytes.Equal(before, mustRead(t, path)) {
		t.Fatal("a cancelled wait wrote")
	}
}

// The editor's reads: how the file unlocks, the whole-file disclosure, the
// offer from above, and whether an agent answers.
func TestEditorAdminUnlockReads(t *testing.T) {
	proj, path := projectWithCredential(t, "typed-pw")
	p := testPathsFor(t, proj)
	a := &credentialAdmin{s: ttyStreams(&bytes.Buffer{}), t: projectCredTarget(p)}
	st, err := a.Unlock()
	if err != nil || !st.Block || st.HasKey || st.Diagnostic != "" {
		t.Fatalf("a passphrase file: %+v %v", st, err)
	}
	writeNote(t, path, "ssh-rsa AAAA")
	st, err = a.Unlock()
	if err != nil || !strings.Contains(st.Diagnostic, config.UnlockKeyField) || !strings.Contains(st.Diagnostic, "unlock-key unset") {
		t.Fatalf("a malformed note: %+v %v", st, err)
	}
	if a.UnlockDisclosure() != "" {
		t.Fatal("a project config carries the whole-file disclosure")
	}
	t.Setenv(agentSocketEnv, "")
	if err := a.ProbeAgent(); !errors.Is(err, errNoAgent) {
		t.Fatalf("probe with no agent: %v", err)
	}
}

// testPathsFor resolves an already-set-up project's paths.
func testPathsFor(t *testing.T, proj string) project.Paths {
	t.Helper()
	p, err := project.Resolve(proj)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
