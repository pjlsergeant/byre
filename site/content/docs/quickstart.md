---
title: Quickstart
weight: 20
description: first run, the picker, logging in, and byre status
---

<!-- demo-placeholder: quickstart-picker-status -->

**Before you start:** byre [installed](/docs/install/), and Docker or
Podman running (Docker Desktop started, on a Mac). The first build pulls
a base image and installs your agent, so it takes a few minutes;
later launches reuse it and start in seconds.

```sh
cd ~/my-project
byre develop
```

The first `byre develop` in a project asks a few quick questions:

- **Template** -- the stack the box is built for (go, node, python, or
  one of your own): the base image, its packages, and the package
  registries it offers. `none` gives a plain Debian box.
- **Agent** -- which coding agent launches in the box: Claude Code,
  Codex, Grok, or the experimental Gemini and OpenCode. `none` builds
  the box with no agent, and `byre develop` drops you into a shell
  instead.
- **Shared login** -- for Claude, Codex and OpenCode: "Use your shared
  login for &lt;agent&gt;?". Yes means this box uses one machine-wide
  login that every project you opt in shares; no means it logs in on
  its own (see
  [How do I…?](/docs/how-do-i/configure/#save-my-llm-credentials-so-i-dont-need-to-re-auth-for-each-box)).

byre saves your answers as this project's config, under `~/.byre` --
never in the project itself, where the agent could edit it. If your
answers differ from your saved favourites, it then asks "Save these as
your default for new projects?" (default no); say yes and the next
project's picker pre-selects them, so it's a couple of Enters. To skip
the questions entirely:

```sh
byre develop --template go --agent claude
```

byre generates a Dockerfile from your config, builds it (only when
something changed), and drops you into the agent in the foreground.

**Logging in.** The first launch asks the agent to log in, from inside
the box:

- **Codex, Grok and OpenCode**: byre runs the agent's own login before
  the session starts -- you open the URL it prints in your host's
  browser and enter the code (Ctrl-C skips it; do it later from
  `byre shell`).
- **Claude and Gemini** ask inside the session, the way they do on your
  machine.
- **With Claude's shared login**, byre first asks you to paste a token:
  run `claude setup-token` on your host, where a browser is handy, and
  paste what it prints. Every project that opts in then uses it.

The login is stored in a volume, so it survives rebuilds and you do it
once per project -- or once per machine with a shared login.

Exit the agent and the session ends; run `byre develop` again and
resume your conversation (`/resume` in Claude). If your config holds
[project credentials](/docs/how-do-i/configure/#use-my-api-key-instead-of-an-agent-login),
each launch first asks for their passphrase.

Ask byre what the box can touch, any time, from a second terminal on
your host (not inside the box):

```text
$ byre status
Project id:   my-project-pjl-069d95
Agent:        byre/claude
Template:     byre/go      bundled v1.12.0
Engine:       docker
Project:      ~/my-project -> /workspace  (rw)
Image:        byre-my-project-pjl-069d95-u501-g20  (sha256:1f0b7c9d4e2a…
              (--full to show); base golang:1.26-bookworm)
Network:      open
Ports:        none
Host mounts:  none
Skills:       byre/claude  bundled v1.12.0
State vols:   .claude
Cache vols:   none
Box env:      10 keys the box received  (values never recorded; --full to show)
Container:    running (0d95f3a2c1b4)
              ↳ the grant rows above describe THIS box (launch record
              4c1e8a7b2d90). Other rows describe the current config.
```

Every row that exists is on that page -- long values are cut down and
each cut says so. While the box runs, the rows about what it can reach
describe what it was actually started with; the rest describe your
config now. `byre status --full` shows everything whole; `byre status
--data` prints the same as JSON.

From here:

- [Configuration](/docs/configuration/) -- add a package, a mount, a
  skill, in `byre config`.
- [Deliver a screenshot](/docs/how-do-i/workflow/#paste-or-drag-and-drop-images-and-files-into-my-agent)
  or any file to the agent, and
  [grab](/docs/how-do-i/workflow/#get-files-back-out-of-the-box) what
  it makes.
- [Worktrees](/docs/worktrees/) -- a second agent, in parallel.
- [What's boxed, what isn't](/docs/whats-boxed/) -- what the box can
  and can't reach.
