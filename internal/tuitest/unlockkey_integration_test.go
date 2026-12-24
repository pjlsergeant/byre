package tuitest

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/configui"
	"github.com/pjlsergeant/byre/internal/credentials"
)

// The Env screen's standing unlock row, the unlock page behind it, and the
// first-credential modal's SSH-key choice, on the shipped binary. Each test
// writes the [credentials] block itself (a real identity, minted at a low
// work factor -- the factor rides the wrapped blob, so the binary opens it
// at that factor too).

// unlockKey is a fixed Ed25519 key and its private half.
func unlockKey(t *testing.T, n byte) (ed25519.PrivateKey, credentials.UnlockKey) {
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

// credentialsBlock is a [credentials] table under passphrase pw, naming
// note as its unlock_key when note is non-empty.
func credentialsBlock(t *testing.T, pw, note string) string {
	t.Helper()
	credentials.SetWorkFactorForTesting(10)
	wrapped, recipient, err := credentials.NewIdentity(pw)
	if err != nil {
		t.Fatal(err)
	}
	out := "[credentials]\nidentity = " + strconv.Quote(base64.StdEncoding.EncodeToString(wrapped)) +
		"\nrecipient = " + strconv.Quote(recipient) + "\n"
	if note != "" {
		out += config.UnlockKeyField + " = " + strconv.Quote(note) + "\n"
	}
	return out
}

func writeGlobal(t *testing.T, store, body string) string {
	t.Helper()
	path := filepath.Join(store, "default.config")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// openGlobalEnv opens the --global editor's Env list with no SSH agent in
// reach (an inherited SSH_AUTH_SOCK would make the page's agent line depend
// on the runner).
func openGlobalEnv(t *testing.T, env map[string]string) *Session {
	t.Helper()
	s := Start(t, Opts{Env: env, Unset: []string{"SSH_AUTH_SOCK"}}, Binary(t), "config", "--global")
	s.WaitFor("GRANTS")
	// Env vars is three below the first GRANTS field (Mounts, Ports, Egress).
	e := s.Keys("Down", "Down", "Down", "Enter")
	s.WaitForAfter(e, "a add")
	return s
}

// The standing row, in each of its three states, leads the Env list.
func TestIntegrationTUIEnvUnlockRow(t *testing.T) {
	Require(t)
	_, key := unlockKey(t, 1)
	for name, tc := range map[string]struct{ note, want string }{
		"passphrase": {"", configui.UnlockRowPassphrase},
		"key":        {key.String(), configui.UnlockRowKeyPrefix + key.Fingerprint()},
		"diagnostic": {"ssh-rsa AAAA", configui.UnlockRowPrefix + "credentials: unlock_key"},
	} {
		t.Run(name, func(t *testing.T) {
			store, env := storeEnv(t)
			writeGlobal(t, store, credentialsBlock(t, "pw", tc.note))
			s := openGlobalEnv(t, env)
			list := s.WaitFor(tc.want)
			// The row leads: the cursor starts on it.
			if !strings.Contains(list, "▸ "+tc.want) {
				t.Fatalf("the unlock row is not the first row under the cursor:\n%s", list)
			}
			if !strings.Contains(list, "unlock / rekey") {
				t.Fatalf("the list help does not name r:\n%s", list)
			}
		})
	}
}

// The page: the dedicated-key sentence and the global disclosure above the
// paste field, the passphrase never shown, a missing agent said, and remove
// working without one.
func TestIntegrationTUIUnlockPage(t *testing.T) {
	Require(t)
	store, env := storeEnv(t)
	_, key := unlockKey(t, 1)
	path := writeGlobal(t, store, credentialsBlock(t, "pw", key.String()))
	s := openGlobalEnv(t, env)
	s.WaitFor(configui.UnlockRowKeyPrefix + key.Fingerprint())

	e := s.Keys("Enter")
	s.WaitForAfter(e, "How this file's credentials unlock")
	s.WaitFor("no SSH agent reachable")
	page := unwrapped(s.CaptureNow())
	for _, want := range []string{
		"Use an SSH key made only for this",
		"whole global config",
		"Replace with SSH public key",
		"Remove the SSH unlock key",
		"Change the passphrase",
		"`" + config.CredentialRepair("default", "unlock-key show") + "`",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("the unlock page does not show %q:\n%s", want, s.CaptureNow())
		}
	}

	// Remove needs no agent.
	e = s.Keys("Down", "Enter")
	s.WaitForAfter(e, "removed the SSH unlock key")
	raw, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(raw), config.UnlockKeyField) {
		t.Fatalf("unlock_key is still in the file (%v):\n%s", err, raw)
	}
	s.WaitFor(configui.UnlockRowPassphrase)

	e = s.Keys("Escape")
	s.WaitForAfter(e, "a add")
	// r opens the same page.
	e = s.Keys("r")
	s.WaitForAfter(e, "How this file's credentials unlock")
	e = s.Keys("Escape")
	s.WaitForAfter(e, "a add")
}

// startAgent runs a real ssh-agent holding priv, for the tests that sign.
// Skips where the runner has no OpenSSH client tools.
func startAgent(t *testing.T, priv ed25519.PrivateKey) string {
	t.Helper()
	for _, tool := range []string{"ssh-agent", "ssh-add"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed on this runner: %v", tool, err)
		}
	}
	// A short directory: a unix socket path is capped near 108 bytes.
	dir, err := os.MkdirTemp("", "byre-agent")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "agent.sock")
	agentCmd := exec.Command("ssh-agent", "-D", "-a", sock)
	if err := agentCmd.Start(); err != nil {
		t.Fatalf("ssh-agent: %v", err)
	}
	t.Cleanup(func() { _ = agentCmd.Process.Kill(); _ = agentCmd.Wait() })
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ssh-agent never created its socket")
		}
		time.Sleep(50 * time.Millisecond)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(dir, "id")
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	add := exec.Command("ssh-add", keyFile)
	add.Env = append(os.Environ(), "SSH_AUTH_SOCK="+sock)
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("ssh-add: %v\n%s", err, out)
	}
	return sock
}

// Locking a passphrase file to a key through the page, with a real agent:
// the key is checked, the current passphrase asked (masked), and the page
// ends on the save instruction.
func TestIntegrationTUIUnlockPageSetsAKey(t *testing.T) {
	Require(t)
	priv, key := unlockKey(t, 2)
	sock := startAgent(t, priv)
	store, env := storeEnv(t)
	path := writeGlobal(t, store, credentialsBlock(t, "typed-pw", ""))
	env["SSH_AUTH_SOCK"] = sock
	s := Start(t, Opts{Env: env}, Binary(t), "config", "--global")
	s.WaitFor("GRANTS")
	e := s.Keys("Down", "Down", "Down", "Enter")
	s.WaitForAfter(e, configui.UnlockRowPassphrase)
	e = s.Keys("Enter")
	s.WaitForAfter(e, "Lock to SSH public key")

	e = s.Type(key.String() + " me@laptop")
	s.WaitForAfter(e, "me@laptop")
	e = s.Keys("Enter")
	s.WaitForAfter(e, "Current passphrase")
	e = s.Type("typed-pw")
	s.WaitForAfter(e, "•")
	if strings.Contains(s.CaptureNow(), "typed-pw") {
		t.Fatal("the current passphrase was echoed")
	}
	e = s.Keys("Enter")
	s.WaitForAfter(e, "now unlocks with SSH key")
	s.WaitFor("unlock-key show --global")
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), key.String()) {
		t.Fatalf("unlock_key is not in the file (%v):\n%s", err, raw)
	}
	// Back on the list: its footer is what only the list paints (the page
	// header shows the row's words too), and the row follows the write.
	e = s.Keys("Enter")
	list := s.WaitForAfter(e, "a add")
	if !strings.Contains(list, configui.UnlockRowKeyPrefix+key.Fingerprint()) {
		t.Fatalf("the row did not follow the write:\n%s", list)
	}
}

// A layer's first credential, with the global file naming a key: the modal
// opens with the SSH-key choice pre-selected, naming the key and where it
// came from; left switches to a typed passphrase; esc writes nothing.
func TestIntegrationTUIFirstCredentialOffersTheKeyAbove(t *testing.T) {
	Require(t)
	store, env := storeEnv(t)
	_, key := unlockKey(t, 3)
	writeGlobal(t, store, credentialsBlock(t, "pw", key.String()))
	layer := config.LayerPath(store, "acme")
	if err := os.MkdirAll(filepath.Dir(layer), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layer, []byte("# acme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Start(t, Opts{Env: env, Unset: []string{"SSH_AUTH_SOCK"}}, Binary(t), "config", "--layer", "acme")
	s.WaitFor("GRANTS")
	e := s.Keys("Down", "Down", "Down", "Enter")
	s.WaitForAfter(e, "a add")
	e = s.Keys("a")
	s.WaitForAfter(e, "Add Env var")
	s.Type("QA_SECRET")
	// Up to the Source picker, across to credential, then down past Key
	// to the masked Value.
	e = s.Keys(append([]string{"Up"}, picks(t, "value", "credential")...)...)
	s.WaitForAfter(e, "Delivered as")
	s.Keys("Down", "Down")
	e = s.Type("not-a-secret")
	s.WaitForAfter(e, "•")
	e = s.Keys("C-s")
	s.WaitForAfter(e, "Unlock with")
	modal := unwrapped(s.CaptureNow())
	for _, want := range []string{"[an SSH key]", key.Fingerprint(), "global config", "Use an SSH key made only for this"} {
		if !strings.Contains(modal, want) {
			t.Fatalf("the offer does not show %q:\n%s", want, s.CaptureNow())
		}
	}
	e = s.Keys("Left")
	s.WaitForAfter(e, "New passphrase")
	e = s.Keys("Escape")
	s.WaitForAfter(e, "nothing was written")
	raw, err := os.ReadFile(layer)
	if err != nil || strings.Contains(string(raw), "[credentials]") {
		t.Fatalf("esc wrote the layer (%v):\n%s", err, raw)
	}
}
