package commands

// Gated (BYRE_DOCKER_TESTS=1): a credential stored in the GLOBAL config
// reaches a real box. The unit suite proves the cascade, unlock and stream
// over a fake engine (TestDevelopDeliversAGlobalCredential); this is the half
// only a live engine can vouch for -- the receiver takes the stream onto the
// session tmpfs and the launcher exports the value into the command it runs.

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pjlsergeant/byre/internal/builtins"
	"github.com/pjlsergeant/byre/internal/runner"
)

func TestIntegrationGlobalCredentialReachesTheBox(t *testing.T) {
	r := requireEngineRunner(t)
	p, proj := testPaths(t)
	if err := builtins.EnsureStoreOut(p.Home, nil); err != nil {
		t.Fatal(err)
	}
	writeStoreConfig(t, proj, "")

	// The value lands in default.config through the real verb.
	passphraseSeam(t, "global-pw", "global-pw", "sk-or-global")
	var errBuf bytes.Buffer
	if err := CredentialsSet(ttyStreams(&errBuf), proj, "OPENROUTER_KEY", false, true, "", ""); err != nil {
		t.Fatalf("global set: %v", err)
	}

	rv, err := resolve(p, proj, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rv.credFiles) != 1 || rv.credFiles[0].Label != "default" {
		t.Fatalf("credential groups = %+v, want one from default", rv.credFiles)
	}
	unlocked, err := unlockCredentials(Streams{Out: io.Discard, Err: io.Discard, In: strings.NewReader("global-pw\n")}, CredentialStdin, rv.credFiles)
	if err != nil {
		t.Fatalf("unlock: %v", err)
	}
	creds, err := decryptCredentialsLocked(rv.credFiles, unlocked, false)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}

	ident := testIdentity(t, r)
	image := imageTag(p.ID, ident.UID, ident.GID)
	t.Cleanup(func() { _ = r.ImageRemove(image) })
	if err := buildImageWarn(io.Discard, r, p, rv.cfg, rv.skills, image, false, ident); err != nil {
		t.Fatalf("image failed to build: %v", err)
	}

	// The same params develop assembles for a delivery in flight: the session
	// tmpfs and the launcher's bounded wait.
	hostEnv := resolveHostEnv(rv.cfg.Config, rv.gitExe, p.WorkDir)
	params, err := runParams(p, rv, image, false, false, ident, hostEnv)
	if err != nil {
		t.Fatal(err)
	}
	params.Tmpfs = append(params.Tmpfs, credTmpfs(creds, ident, r.Engine()))
	params.Env["BYRE_CRED_EXPECT"] = credExpectFlag
	params.Command = []string{"bash", "-c", `printf '%s' "$OPENROUTER_KEY" > /workspace/cred-out`}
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

	got, err := os.ReadFile(filepath.Join(proj, "cred-out"))
	if err != nil {
		t.Fatalf("the box wrote no output: %v", err)
	}
	if string(got) != "sk-or-global" {
		t.Fatalf("the box saw OPENROUTER_KEY = %q, want the global value", got)
	}
}
