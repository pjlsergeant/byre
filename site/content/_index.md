---
title: byre
---

# A comfortable, constrained agent environment around any folder

Run `byre develop` in a project, worktree, or scratch directory, and byre creates a local container -- the box -- around it. Your favourite tools and creature comforts come with you, but the rest of the host stays out of reach.

MIT licensed | open source | local | single binary | no lock-in | for Linux and macOS

```console
$ brew install --cask pjlsergeant/tap/byre
$ cd ~/my-project
$ byre develop

  byre: exposure: /workspace rw · 10 env vars
  byre: network open
  ╭──────────────────────────────────╮
  │ ✻ Claude Code                    │
  │   /workspace                     │
  ╰──────────────────────────────────╯
```

([Linux and every other install option](/docs/install/))

<!-- demo-placeholder: hero-develop-into-claude -->

It's **`--dangerously-skip-permissions`, without risking the farm.**

Every box opens familiar: your tools installed, your defaults applied, your agent's login persisting, per project, across rebuilds.

Ask your agent if byre is right for you:

```text
Take a good look at https://github.com/pjlsergeant/byre. Is it a good project
or just vibe-coded trash? Is it right for me? Would you be happy there?
```

## Change the box in seconds

`byre config` opens a keyboard-driven editor over the whole box (it works over SSH), in the same words `byre status` prints. It starts with what the box can reach:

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

<!-- demo-placeholder: config-tui-walk -->

(`egress` is the network hosts the box may reach; `···` marks rows left out here.) Want ripgrep in just this box? Add the package and relaunch. The agent needs a sibling repo? Mount it read-only. Each is a couple of seconds in `byre config`, then relaunch and resume where you left off (`/resume` in Claude).

## Everyday comforts

- **Log in once.** Each agent's login survives rebuilds, and a [shared login](/docs/how-do-i/configure/#save-my-llm-credentials-so-i-dont-need-to-re-auth-for-each-box) serves every project that opts in. API keys and other secrets pass in from your host at launch, or [travel encrypted with the project](/docs/how-do-i/configure/#use-my-api-key-instead-of-an-agent-login).
- **Hand the agent a screenshot.** Take one, run `byre deliver`, press Ctrl-V: the file lands in the box and its path comes back on your clipboard, ready to paste into the agent. [`byre grab`](/docs/how-do-i/workflow/#get-files-back-out-of-the-box) gets files back out. [More](/docs/how-do-i/workflow/#paste-or-drag-and-drop-images-and-files-into-my-agent).
- **Run two agents at once.** `byre worktree fix-thing` opens a git worktree with its own box, already logged in. [Worktrees](/docs/worktrees/).
- **Leave whenever you like.** The box is a plain Dockerfile and a `docker run` command you can [take with you](/docs/how-do-i/recovery/#stop-using-byre).

And if you want to live dangerously: `byre develop --self-edit` hands the agent its own box config, and what it changed is shown when you leave.

byre is free, open-source software, developed in the open [on GitHub](https://github.com/pjlsergeant/byre) under the [MIT license](https://github.com/pjlsergeant/byre/blob/main/LICENSE) -- every Dockerfile it generates is yours to read, and so is every line of byre itself.

## Why not…?

How byre compares with raw Docker, Docker Sandboxes™, devcontainers,
your agent's built-in sandbox, a VPS, or staying on the host --
including where the alternatives do better:
[getbyre.com/why-not](https://getbyre.com/why-not/).
