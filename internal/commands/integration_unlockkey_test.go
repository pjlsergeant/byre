package commands

// Gated (BYRE_DOCKER_TESTS=1): a credential locked to an SSH unlock key
// reaches a real box with no terminal, under --credentials=ssh-agent, the
// passphrase coming from a real OpenSSH ssh-agent. The unit suite proves the
// agent pass over an in-process agent; this is the half only real tools can
// vouch for -- OpenSSH's agent signing what byre asks, and the value it
// unlocks arriving in the box.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/pem"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/pjlsergeant/byre/internal/builtins"
	"github.com/pjlsergeant/byre/internal/hostopen"
	"github.com/pjlsergeant/byre/internal/runner"
)

// startSSHAgent runs OpenSSH's ssh-agent in the foreground on a fresh socket
// holding priv, and points SSH_AUTH_SOCK at it for the test.
func startSSHAgent(t *testing.T, priv ed25519.PrivateKey) {
	t.Helper()
	for _, tool := range []string{"ssh-agent", "ssh-add"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed on this runner: %v", tool, err)
		}
	}
	// A short directory: a unix socket path is capped near 108 bytes, and
	// t.TempDir's names can pass that.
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
	add.Env = append(os.Environ(), agentSocketEnv+"="+sock)
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("ssh-add: %v\n%s", err, out)
	}
	t.Setenv(agentSocketEnv, sock)
}

func TestIntegrationSSHAgentCredentialReachesTheBox(t *testing.T) {
	r := requireEngineRunner(t)
	p, proj := testPaths(t)
	if err := builtins.EnsureStoreOut(p.Home, nil); err != nil {
		t.Fatal(err)
	}
	writeStoreConfig(t, proj, "")
	priv, key := unlockTestKey(t, 9)
	startSSHAgent(t, priv)

	// The value lands through the real verb, locked to the key: only the
	// value is typed.
	passphraseSeam(t, "sk-from-agent")
	var errBuf bytes.Buffer
	if err := CredentialsSetWithUnlockKey(ttyStreams(&errBuf), proj, "AGENT_KEY", false, false, "", key.String()); err != nil {
		t.Fatalf("set --unlock-key: %v\n%s", err, errBuf.String())
	}

	rv, err := resolve(p, proj, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rv.credFiles) != 1 || !rv.credFiles[0].Block.HasUnlockKey {
		t.Fatalf("credential groups = %+v, want one project file naming the key", rv.credFiles)
	}
	// No terminal, nothing on stdin: the agent is the only source.
	unlocked, err := unlockCredentials(Streams{Out: io.Discard, Err: io.Discard, In: errReader{}, TTY: false}, CredentialSSHAgent, rv.credFiles)
	if err != nil {
		t.Fatalf("unlock from the agent: %v", err)
	}
	creds, err := decryptCredentialsLocked(rv.credFiles, unlocked, false)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if len(creds.methods) != 1 || creds.methods[0].Method != unlockBySSHKey || creds.methods[0].Key != key.Fingerprint() {
		t.Fatalf("methods = %+v, want the SSH key", creds.methods)
	}

	ident := testIdentity(t, r)
	image := imageTag(p.ID, ident.UID, ident.GID)
	t.Cleanup(func() { _ = r.ImageRemove(image) })
	if err := buildImageWarn(io.Discard, r, p, rv.cfg, rv.skills, image, false, ident); err != nil {
		t.Fatalf("image failed to build: %v", err)
	}
	hostEnv := resolveHostEnv(rv.cfg.Config, rv.gitExe, p.WorkDir)
	params, err := runParams(p, rv, image, false, false, ident, hostEnv)
	if err != nil {
		t.Fatal(err)
	}
	params.Tmpfs = append(params.Tmpfs, credTmpfs(creds, ident, r.Engine()))
	params.Env["BYRE_CRED_EXPECT"] = credExpectFlag
	params.Command = []string{"bash", "-c", `printf '%s' "$AGENT_KEY" > /workspace/cred-out`}
	t.Cleanup(func() {
		_ = exec.Command(string(r.Engine()), "rm", "-f", params.Name).Run()
		for _, v := range params.Volumes {
			_ = r.VolumeRemove(v.Name)
		}
	})
	containerID, err := r.Create(runner.CreateArgs(params))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	done := make(chan struct{})
	injected := make(chan error, 1)
	epoch := time.Now()
	go func() {
		injected <- runCredentialInject(r, io.Discard, workdirLabel(p), containerID, ident, credStream(creds), epoch, done)
	}()
	startErr := r.StartAttach(params.Name)
	close(done)
	if err := <-injected; err != nil {
		t.Fatalf("delivery: %v", err)
	}
	if startErr != nil {
		t.Fatalf("the box exited with an error: %v", startErr)
	}
	// The box wrote this file, so the read is fd-judged and bounded: a FIFO
	// or an endless file planted there fails instead of hanging the test.
	got, err := hostopen.ReadFileBounded(filepath.Join(proj, "cred-out"), false, 4096)
	if err != nil {
		t.Fatalf("the box wrote no output: %v", err)
	}
	if string(got) != "sk-from-agent" {
		t.Fatalf("the box saw AGENT_KEY = %q, want the value set under the key", got)
	}
}
