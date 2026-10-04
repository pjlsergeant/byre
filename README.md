# byre

<img src="site/static/logo.png" align="right" width="160" alt="The byre logo: a highland cow peeking out of a boxed terminal">

**A comfortable, constrained agent environment around any folder**

Run `byre develop` in a project, worktree, or scratch directory, and byre creates a local container -- the box -- around it. Your favourite tools and creature comforts come with you, but the rest of the host stays out of reach.

MIT licensed | open source | local | single binary | no lock-in | for Linux and macOS

**📖 Full documentation: [getbyre.com/docs](https://getbyre.com/docs/)** -- [quickstart](https://getbyre.com/docs/quickstart/) · [configuration](https://getbyre.com/docs/configuration/) · [cookbook](https://getbyre.com/docs/how-do-i/) · [security model](https://getbyre.com/docs/security-model/)

```console
$ brew install --cask pjlsergeant/tap/byre   # macOS; Linux: see Install below
$ cd ~/my-project
$ byre develop

  byre: exposure: /workspace rw · 10 env vars
  byre: network open
  ╭──────────────────────────────────╮
  │ ✻ Claude Code                    │
  │   /workspace                     │
  ╰──────────────────────────────────╯
```

It's **`--dangerously-skip-permissions`, without risking the farm.**

Every box opens familiar: your tools installed, your defaults applied, your agent's login persisting, per project, across rebuilds.

Ask your agent if byre is right for you:

```text
Take a good look at https://github.com/pjlsergeant/byre. Is it a good project
or just vibe-coded trash? Is it right for me? Would you be happy there?
```

## Comfortable: bring your environment

Bring your familiar tools, reusable skills, caches, and stack-specific packages. Agents [stay logged in, per project, across rebuilds](https://getbyre.com/docs/volumes-and-state/) -- or log in once for every project with a shared login -- and your defaults follow you everywhere. Templates handle different stacks, and project configuration handles the exceptions.

byre ships templates for Go, Node, and Python, and skills -- byre's packages for adding an agent or a tool to the box -- for Claude Code, Codex, and Grok, plus Gemini and OpenCode (both experimental: their login flows haven't been verified in a live box yet). You can fork the bundled ones to change them, or you and your agent can write your own from them. Skills can provide mounts, volumes, installed packages, and instructions for the agent.

Adding a postgres client -- or anything else -- is one entry in the project's config, which `byre config`, a keyboard-driven editor in your terminal, makes quick. Pretty soon you'll be at a point where `byre develop` in a brand-new directory starts you up with everything you personally need to be productive: your tooling, your favourite agents, and no further setup.

## Change the box in seconds

Most byre config is done in seconds in `byre config`, which opens an editor for that folder's config in your terminal, including over SSH. It starts with what the box can reach:

```text
byre project config  (client-api-pjl-3bbe8c)
exposure: 1 host mount · 11 env vars · network deny-by-default · egress 7 hosts

─ GRANTS — what this box can reach ─────────────────────────
▸ Extra mounts        : 1 mount  (enter to edit)
  Ports               : (none)
  Egress              : 7 hosts  (7 from skills)  — 11 offered
  Env vars            : 11 vars  (6 inherited, 5 from skills)

─ BUILD — how the box is made ──────────────────────────────
  ···
  Template            : [go] [node] [python] [none]
  Agent               : [claude] [codex] [gemini] [grok] [opencode] [none]
  Engine              : [auto] [docker] [podman]
  Copy agent settings : [on] [off] [inherit]
  Packages            : 2 packages
  Skills              : 3 enabled
  ···
  MCP servers         : (none)
  Claude Skills       : (none)
  Instructions        : 1 snippet
··· (more below)

↑↓ move · ←→ change · ↵ open · ^s save · ^e $EDITOR · ^q quit
```

(`egress` is the network hosts the box may reach; the `···` lines stand for rows left out here.) Configs are layered, so if a specific client or set of projects needs its own standing instructions, they go in a shared layer that those projects extend. Adding ripgrep (or any package), mounting a sibling directory ... it's all a few key taps in `byre config`, then relaunch and resume your session (`/resume` in Claude).

And if you really want to live dangerously: `byre develop --self-edit` will give the agent its own box config (but we'll show you what it changed on exit).

## Install

byre is a young project -- read the [maturity note](https://getbyre.com/docs/install/) before you lean on it.

byre is a single Go binary:

```sh
brew install --cask pjlsergeant/tap/byre
```

On Linux (or macOS without Homebrew), the install script downloads the latest release and checks it against the release's checksums:

```sh
curl -fsSL https://raw.githubusercontent.com/pjlsergeant/byre/main/install.sh | sh
```

You need Docker (or Podman) running on the host. Installing with `go install`, building from source, and pinning a version are on the [install page](https://getbyre.com/docs/install/).

## Quickstart

When you first start byre (`byre develop`) it asks you to choose a language template and an agent, and -- for agents that support it -- whether to use your shared login, one agent login for every project that opts in. More in the [quickstart](https://getbyre.com/docs/quickstart/).

To skip the questions:

```sh
byre develop --template go --agent claude
```

You can always see what the box can see with `byre status`:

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

While a box is running, the rows marked as grants describe what that box was actually started with (byre records it at launch), and the other rows describe your config as it is now. `byre status --full` shows every value in full, and `byre status --data` prints the same as JSON.

Everything from here on has a page on the docs site:
**[getbyre.com/docs](https://getbyre.com/docs/)**.

## What's available to the agent, and what isn't

By default the agent can't access your host filesystem, your environment variables, or credentials you have kicking about in dot files (eg ssh keys) -- byre passes in only your git name and email, `TERM` and your timezone, plus whatever you add. The network and the folder you've run `byre develop` in are open by design. byre is not intended to be a security product, it's intended to be guardrails, but with the ability to switch almost all of those guardrails off. The contract in full:
[what's boxed, what isn't](https://getbyre.com/docs/whats-boxed/); security model:
[security model](https://getbyre.com/docs/security-model/).

## Commands

`byre develop`, `byre config`, and `byre deliver` are the ones you'll use frequently. There's a full table at
[getbyre.com/docs/commands/](https://getbyre.com/docs/commands/).

## Why not...?

A list of comparisons against other sandboxing solutions: [getbyre.com/why-not](https://getbyre.com/why-not/).

## How do I...?

Every answer's full recipe lives in the
[cookbook](https://getbyre.com/docs/how-do-i/); the tldrs:

**Save my LLM credentials so I don't need to re-auth for each box?**
tldr: say **y** when the first-run picker asks to use your shared login
for your agent -- or enable the agent's shared-login skill (such as
_claude-shared-auth_) in the **Skills** section of `byre config`.
([recipe](https://getbyre.com/docs/how-do-i/configure/#save-my-llm-credentials-so-i-dont-need-to-re-auth-for-each-box))

**Use my API key instead of an agent login?**
tldr: in `byre config` → **Env vars**, add the key with source `env:` so
your host's value passes in at launch -- or `byre credentials set KEY`
to store it encrypted with the project. Never source `value`, which
builds it into the image.
([recipe](https://getbyre.com/docs/how-do-i/configure/#use-my-api-key-instead-of-an-agent-login))

**Run parallel agents on the same repo?**
tldr: `byre worktree <branch>` -- a linked git worktree plus a second
boxed session in it. Pick where worktrees go first, under WORKTREES in
`byre config --global`.
([recipe](https://getbyre.com/docs/how-do-i/workflow/#run-parallel-agents-on-the-same-repo))

**Set up two agents in a review loop?**
tldr: pick one agent under **Agent** in `byre config` and enable a second agent's skill under **Skills** -- byre itself is developed in a box that runs Claude with Codex beside it as an independent reviewer.
([recipe](https://getbyre.com/docs/how-do-i/workflow/#set-up-two-agents-in-a-review-loop))

**Give my agent standing instructions in every box?**
tldr: the **Instructions** section of `byre config` (or
`byre context add`).
([recipe](https://getbyre.com/docs/how-do-i/configure/#give-my-agent-standing-instructions-in-every-box))

**Add an MCP server to my agent's session?**
tldr: `byre mcp add <name> <url>` -- or `byre mcp add <name> --
<command...>` for a local server; `--global` for every project.
([recipe](https://getbyre.com/docs/how-do-i/configure/#add-an-mcp-server-to-my-agents-session))

**Bring my dotfiles and shell setup into every box?**
tldr: mount only the files the agent needs, read-only, under **Extra
mounts** in `byre config --global` -- and leave out anything holding a
token or key.
([recipe](https://getbyre.com/docs/how-do-i/configure/#bring-my-dotfiles-and-shell-setup-into-every-box))

**Share one config baseline across many projects?**
tldr: `byre layer new torn`, put the shared config in it
(`byre config --layer torn`), then pick `torn` under **Extends** in
each project's `byre config`.
([recipe](https://getbyre.com/docs/how-do-i/toolkit/#share-one-config-baseline-across-many-projects))

**Ship a recommended box config with my project?**
tldr: commit a `byre.preset`; whoever clones runs `byre preset apply`.
([recipe](https://getbyre.com/docs/how-do-i/toolkit/#ship-a-recommended-box-config-with-my-project))

**Paste or drag-and-drop images and files into my agent?**
tldr: `byre deliver <file>` -- or just `byre deliver` and paste (or
drop a file on the window).
([recipe](https://getbyre.com/docs/how-do-i/workflow/#paste-or-drag-and-drop-images-and-files-into-my-agent))

**Get files back out of the box?**
tldr: `byre grab <box-path>`.
([recipe](https://getbyre.com/docs/how-do-i/workflow/#get-files-back-out-of-the-box))

**Use byre on a remote machine over SSH?**
tldr: byre is terminal-native, so everything works in an SSH session --
and `byre deliver ssh://host` sends files from your laptop into the
remote box.
([recipe](https://getbyre.com/docs/how-do-i/workflow/#use-byre-on-a-remote-machine-over-ssh))

**Get tab completion for byre commands?**
tldr: `eval "$(byre completion bash)"` in your shell's startup file.
([recipe](https://getbyre.com/docs/how-do-i/workflow/#get-tab-completion-for-byre-commands))

**Restrict network access?**
tldr: enable the _firewall_ skill in `byre config`, then pick what to
open under **Egress**.
([recipe](https://getbyre.com/docs/how-do-i/configure/#restrict-network-access))

**Cap the box's CPU or RAM?**
tldr: in `byre config`, under ADVANCED, add `--cpus=2` and `--memory=4g`
to **Docker run flags**, one per line.
([recipe](https://getbyre.com/docs/how-do-i/configure/#cap-the-boxs-cpu-or-ram))

**Mount other folders from the host?**
tldr: the **Extra mounts** section of `byre config`.
([recipe](https://getbyre.com/docs/how-do-i/configure/#mount-other-folders-from-the-host))

**Expose a port to see the box's dev server?**
tldr: the **Ports** section of `byre config`.
([recipe](https://getbyre.com/docs/how-do-i/configure/#expose-a-port-to-see-the-boxs-dev-server))

**Run other Docker containers from inside the byre environment?**
tldr: enable the _docker-host_ skill in `byre config`.
([recipe](https://getbyre.com/docs/how-do-i/configure/#run-other-docker-containers-from-inside-the-byre-environment))

**Use Podman instead of Docker?**
tldr: nothing -- byre uses Docker if it's installed and Podman otherwise;
to force one, set **Engine** in `byre config`.
([recipe](https://getbyre.com/docs/how-do-i/configure/#use-podman-instead-of-docker))

**Get the coding agent to edit its own byre config?**
tldr: `byre develop --self-edit` -- the box gets its own config mounted,
and changes are shown on exit.
([recipe](https://getbyre.com/docs/how-do-i/configure/#get-the-coding-agent-to-edit-its-own-byre-config))

**Write my own skill?**
tldr: `byre skill init <name>`, edit its `skill.toml`, enable it in a
box -- or ask your agent to write it for you.
([recipe](https://getbyre.com/docs/how-do-i/toolkit/#write-my-own-skill))

**Move my box to another machine?**
tldr: `byre backup`, send the file, `byre restore <file>` in a fresh
checkout.
([recipe](https://getbyre.com/docs/how-do-i/recovery/#move-my-box-to-another-machine))

**Stop using byre?**
tldr: after a `byre develop`, build `~/.byre/projects/<id>/context/`
with plain `docker build`, then run the command `byre dockerrun` prints;
`byre ejectfirewall` prints the firewall's step.
([recipe](https://getbyre.com/docs/how-do-i/recovery/#stop-using-byre))

**…do something not listed here?**
tldr: point your agent at
[github.com/pjlsergeant/byre](https://github.com/pjlsergeant/byre) and
ask.
([recipe](https://getbyre.com/docs/how-do-i/recovery/#do-something-not-listed-here))

**📖 Docs: [getbyre.com/docs](https://getbyre.com/docs/)** · for
contributors: [`CONTRIBUTING.md`](CONTRIBUTING.md) and the design notes
in [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).
