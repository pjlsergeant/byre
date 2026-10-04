package commands

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/pjlsergeant/byre/internal/build"
	"github.com/pjlsergeant/byre/internal/config"
	"github.com/pjlsergeant/byre/internal/hostexec"
	"github.com/pjlsergeant/byre/internal/packages"
	"github.com/pjlsergeant/byre/internal/project"
	"github.com/pjlsergeant/byre/internal/runner"
)

// Dockerfile implements `byre dockerfile`: resolve identity, resolve the config
// cascade + skills, render the Dockerfile in memory, and print it. Side-effect-
// free for the project: ValidateExisting (not Bootstrap) keeps the collision
// check without enrolling an uninitialized project in ~/.byre/projects, just as
// build.Render keeps the build context untouched.
func Dockerfile(s Streams, projectDir string) error {
	paths, err := project.Resolve(projectDir)
	if err != nil {
		return err
	}
	if err := paths.ValidateExisting(); err != nil {
		return err
	}
	rv, err := resolve(paths, projectDir, s.Err)
	if err != nil {
		return err
	}
	df, err := build.Render(paths, rv.cfg, rv.skills)
	if err != nil {
		return err
	}
	// Ejection legibility (ADR 0019): a firewalled image gates on byre's
	// launch-time handshake and refuses to start without it — the printed
	// artifact must explain its own booby trap. Command-layer prepend, so the
	// generated Dockerfile (and its golden test) stays byte-identical.
	if len(rv.skills.NetnsInits()) > 0 {
		fmt.Fprint(s.Out, ejectGateComment)
	}
	// A `files` entry shadowing a byre-managed security path is overridden by the
	// tail guard; say so on stderr so the printed artifact isn't read as if the
	// clobber took effect (stdout stays the clean Dockerfile).
	warnGuardCollisions(s.Err, rv.cfg.Config, rv.skills)
	_, err = io.WriteString(s.Out, df)
	return err
}

// ejectGateComment heads `byre dockerfile` output when a netns hook (the
// firewall) is enabled: outside byre this image fails closed at its launch
// gate, and the reader deserves to learn that from the artifact itself.
const ejectGateComment = `# NOTE (byre): this image expects byre's launch-time firewall.
# The firewall skill applies egress rules from OUTSIDE the container at
# launch; the baked launch gate (/etc/byre/launch-gate) waits for that and
# exits after ~30s if it never comes -- failing closed rather than running
# unwalled. Ejected from byre, either:
#   - apply the rules yourself: byre ejectfirewall > firewall.sh, then
#     sh firewall.sh <container name> right after starting the box
#   - or run WITHOUT the walls: delete /etc/byre/launch-gate from the image
#     (or set BYRE_LAUNCH_GATE_FILE=/dev/null), accepting an open network.

`

// DockerRun implements `byre dockerrun`: print the `docker run` (or `podman run`)
// invocation byre would use for this project — the run-time counterpart to
// `byre dockerfile`. Informational and side-effect-free: it resolves config +
// skills and assembles the exact argv (env, workspace bind, mounts, volumes,
// ports, caps, raw run_args, label, image), but builds/runs nothing, so it works
// even before the image exists or without the engine on PATH.
func DockerRun(s Streams, projectDir string) error {
	paths, err := project.Resolve(projectDir)
	if err != nil {
		return err
	}
	if err := paths.ValidateExisting(); err != nil {
		return err
	}
	// Same guard develop applies: a comma in a bind source can't be expressed in
	// a docker --mount, so don't advertise a command develop would refuse to run.
	if err := checkMountPaths(paths); err != nil {
		return err
	}
	rv, err := resolve(paths, projectDir, s.Err)
	if err != nil {
		return err
	}
	// A cascade whose credential rows byre cannot read yields no gate to
	// print, and the rows are still declared — so a command printed anyway
	// would launch a box that declares credentials and waits for none. That
	// is the silent credential-less run this whole gate exists to refuse, and
	// it would come out of the one command whose entire contract is printing
	// what develop would run. develop refuses this config outright (its own
	// credErr check is unconditional — even --credentials=skip does not get
	// past it), so this refuses too, before any runnable line reaches stdout.
	if rv.credErr != nil {
		return fmt.Errorf("credentials: %w — byre prints no run command for this project: the rows are declared, so the command would carry no credential gate and the box would run without the values its config names. Fix the row, or take it out with `byre credentials unset`, then re-run. `byre develop` refuses this config for the same reason", rv.credErr)
	}
	roots := boxWritableRoots(paths)
	engine, ident := resolveEngineIdentity(rv.cfg.Config, roots)
	image := imageTag(paths.ID, ident.UID, ident.GID)
	// A git byre won't run resolves the `git:` env sources to empty, exactly as
	// an absent git does -- and the printed argv is then what develop would
	// actually pass, which is the whole contract of this command.
	gitExe, _ := hostGit(roots)
	params, err := runParams(paths, rv, image, false, s.TTY, ident, resolveHostEnv(rv.cfg.Config, gitExe, paths.WorkDir))
	if err != nil {
		return err
	}
	// Declared credentials arm the box's own fail-CLOSED wait, and that
	// arming lives on the run argv (BYRE_CRED_EXPECT plus the session tmpfs
	// the receiver writes and the launcher reads). Rendered here for the same
	// reason the firewall gets its note: a printed command that omitted them
	// would launch a box that declares credentials and never waits for any —
	// a silent credential-less run, from the one command whose whole contract
	// is that it prints what develop would run. develop adds these under the
	// setup lock, after this function's argv is built, so they cannot be
	// inherited from there.
	credRows := countRows(rv.credFiles)
	if credRows > 0 {
		params.Tmpfs = append(params.Tmpfs, credTmpfsDeclared(rv.credFiles, ident, runner.Engine(engine)))
		params.Env["BYRE_CRED_EXPECT"] = credExpectFlag
	}
	argv := append([]string{engine}, runner.RunArgs(params)...)
	fmt.Fprintln(s.Out, shellCommand(argv))
	// Ejection legibility (ADR 0019): with the firewall enabled, this command
	// alone yields a box that dies at its launch gate. Stderr, so the
	// copy-pasteable stdout line stays clean.
	if len(rv.skills.NetnsInits()) > 0 {
		fmt.Fprintln(s.Err, "byre: note — this project runs a firewall byre applies at launch; started with just this command, the box fails closed at its launch gate (~30s). `byre ejectfirewall` prints the firewall script to run alongside it.")
	}
	// The credential twin of that note: byre delivers the values after start,
	// over an exec into the box, and nothing outside byre does.
	if credRows > 0 {
		fmt.Fprintf(s.Err, "byre: note — this project declares %d credential row(s) byre delivers after launch; started with just this command, the box stops at its credential gate (~20s). Deliver them with `byre develop`, or drop the -e BYRE_CRED_EXPECT and the /run/byre tmpfs to launch deliberately without them.\n", credRows)
	}
	return nil
}

// resolveEngineIdentity yields the best-effort engine name and matching
// identity for an informational render: fall back to the configured engine
// (or docker) so the output stays useful with no engine installed, and let
// the identity follow the engine (keep-id under rootless Podman) so the
// printed argv matches what develop would run -- host identity when no
// engine is reachable.
func resolveEngineIdentity(cfg config.Config, roots hostexec.Roots) (string, runner.Identity) {
	engine := orDefault(cfg.Engine, "docker")
	ident := hostIdentity()
	if eng, exe, derr := runner.Detect(cfg.Engine, hostexec.Looker(roots)); derr == nil {
		engine = string(eng)
		ident = engineIdentity(runner.New(eng, exe), os.Getuid(), os.Getgid())
	}
	return engine, ident
}

// EjectFirewall implements `byre ejectfirewall`: print, as a standalone shell
// script, the firewall netns helper byre runs for this project — the one piece of
// the box `byre dockerfile` + `byre dockerrun` cannot carry (ADR 0019), made
// portable. The enforcement script already ships inside the image; ejected,
// the user replays byre's own invocation of it against their running box.
func EjectFirewall(s Streams, projectDir string) error {
	paths, err := project.Resolve(projectDir)
	if err != nil {
		return err
	}
	if err := paths.ValidateExisting(); err != nil {
		return err
	}
	rv, err := resolve(paths, projectDir, s.Err)
	if err != nil {
		return err
	}
	hooks := rv.skills.NetnsInits()
	if len(hooks) == 0 {
		return fmt.Errorf("no firewall skill is enabled for this project — nothing to eject")
	}
	engine, ident := resolveEngineIdentity(rv.cfg.Config, boxWritableRoots(paths))
	image := imageTag(paths.ID, ident.UID, ident.GID)

	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	b.WriteString("# byre ejectfirewall — the firewall rules byre applies from outside the box for " + paths.ID + ",\n")
	b.WriteString("# as a standalone script. Start the box first (see `byre dockerrun`); it\n")
	b.WriteString("# waits at its launch gate (~30s) for this to apply and verify the egress\n")
	b.WriteString("# rules, and proceeds only then (no rules = the box exits, failing closed).\n")
	b.WriteString("# The allowlist below was resolved by byre (skills' egress + the config\n")
	b.WriteString("# `egress` key); edit it here as your needs change.\n")
	b.WriteString("set -e\n")
	b.WriteString(`BOX="${1:?usage: $0 <container id or name> (the just-started box)}"` + "\n")
	for _, h := range hooks {
		b.WriteString(shellCommand([]string{
			engine, "run", "--rm", "-u", "0:0", "--cap-add", "NET_ADMIN",
			"--entrypoint", h.Path,
			"-e", "BYRE_EGRESS=" + strings.Join(resolvedEgress(rv), " "),
			"-e", "BYRE_EGRESS_DENY=" + strings.Join(rv.cfg.Closures.Egress, " "),
		}))
		// Keep-id boxes (rootless Podman) own their netns from inside their
		// userns; the helper must join it or iptables gets EPERM (mirrors
		// runner.NetnsInit).
		if ident.KeepID {
			b.WriteString(` --userns "container:$BOX"`)
		}
		b.WriteString(` --net "container:$BOX" ` + packages.ShellArg(image) + "\n")
	}
	_, err = io.WriteString(s.Out, b.String())
	return err
}

// shellCommand renders an argv as a copy-pasteable shell command line, quoting
// only the args that need it.
func shellCommand(argv []string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = packages.ShellArg(a)
	}
	return strings.Join(quoted, " ")
}
