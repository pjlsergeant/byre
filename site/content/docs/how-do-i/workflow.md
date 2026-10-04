---
title: Daily workflow
weight: 92
description: parallel agents, review loops, delivering files, remote SSH, completions
---

## Run parallel agents on the same repo?

tldr: `byre worktree <branch>` -- a linked git worktree plus a second
boxed session in it. Pick where worktrees go first, under WORKTREES in
`byre config --global`.

<!-- demo-placeholder: worktree-parallel-session -->

byre won't guess where to put a new worktree, so the first
`byre worktree` refuses until you choose: tick "sibling of repo" (the
worktree lands beside the repo as `<repo>-<branch>`) or give a base
directory, under WORKTREES in `byre config --global`. `--path <dir>`
sets the location for one worktree instead.

The worktree inherits the repo's config, image, and volumes -- the agent
is already logged in -- but runs in its own container against its own
checkout, so sessions run side by side. `-a codex` runs a different
agent in it. Hand-made worktrees (`git worktree add`) inherit the same
way. Setup, cleanup, and what the sessions share are on the
[worktrees page](/docs/worktrees/).

## Set up two agents in a review loop?

tldr: pick one agent under **Agent** in `byre config` and enable a second agent's skill under **Skills** -- byre itself is developed in a box that runs Claude with Codex beside it as an independent reviewer.

More than one agent skill can be enabled in a box: **Agent** decides
which one launches, and the rest install their CLI and keep their own
login. Log the second one in once from `byre shell` (Codex, for
instance, offers its login at launch). Then tell the launched agent how
to use it, in
[standing instructions](/docs/how-do-i/configure/#give-my-agent-standing-instructions-in-every-box):
for example, "after each change, run `codex exec` asking for a review of
the diff, and fix or answer every finding". byre develops itself this
way -- Claude launches, Codex reviews, and a small skill ships the
review habits as instructions. The live example is
[byre.preset](https://github.com/pjlsergeant/byre/blob/main/byre.preset)
in byre's own repo.

## Get a second shell in the box?

tldr: `byre shell`.

A second shell (as the dev user) in the running session -- for logins,
running tests, poking around while the agent works. It sees the box's
environment, with one difference: project credentials (`byre
credentials`) are exported only into the agent's session, so they
aren't set as variables in the shell. The delivered values are still
there as files under `/run/byre/credentials/`, readable by the shell
(it runs as the same user).

## Resume my session after a config change?

tldr: exit the agent, `byre develop`, then your agent's own resume verb
(Claude's `/resume`).

Config edits apply on the next develop; the rebuild touches only the
layers after what changed, so relaunches are quick. The agent's history
lives in its state volume, so resuming lands you back in the same
conversation.

## Paste or drag-and-drop images and files into my agent?

tldr: `byre deliver <file>` -- or just `byre deliver` and paste (or
drop a file on the window).

<!-- demo-placeholder: deliver-paste-flow -->

Anything you deliver lands in the box's `/inbox` and the in-box path
comes back on your clipboard, ready to paste into the agent prompt.
With no arguments byre reads your *clipboard* -- so screenshot,
`byre deliver`, Ctrl-V, done. Ctrl-V is what triggers the delivery
(a terminal won't pass an image through Cmd-V); Cmd-V then pastes the
returned path into your agent. Dragging a file from
Finder onto the deliver window names the host path and asks before opening
and delivering it; whole directories
arrive intact; `byre deliver --install-app` adds a Dock-droppable
app and a Finder "Deliver to Byre" Quick Action on macOS -- and takes
an `ssh://` target and/or `--name`, so several drag targets can
coexist, each labeled and delivering to its own (local or remote)
box. Works from any directory -- it finds your running box. The full surface, including
piping from stdin:
[docs/DELIVER.md](https://github.com/pjlsergeant/byre/blob/main/docs/DELIVER.md).

## Get files back out of the box?

tldr: `byre grab <box-path>`.

The agent made you something -- a PDF, a chart, a patch --
`byre grab out/report.pdf` copies it out and prints where it landed.
Box paths count from `/workspace`; directories come out recursively;
a second argument names the destination, and `-` streams to stdout
(`byre grab build.log - | grep error`). Grab never overwrites your
files: name collisions land uniquified (`report-2.pdf`) and byre says
so. Works from any directory -- it finds your running box, exactly like
deliver. The full surface:
[docs/DELIVER.md](https://github.com/pjlsergeant/byre/blob/main/docs/DELIVER.md).

## Use byre on a remote machine over SSH?

tldr: byre is terminal-native, so everything works in an SSH session --
and `byre deliver ssh://host` sends files from your laptop into the
remote box.

The config TUI, the pickers, and the agent session all run in a plain
SSH terminal. Delivered paths land on your local clipboard where the
terminal supports OSC 52, and are always printed regardless. The one
thing a terminal can't carry is an image paste -- so deliver runs a
remote mode: `byre deliver ssh://dev@studio shot.png` streams from the
laptop side, with the box picked locally and plain ssh doing transport
and auth. byre must be installed on both ends (if the two can't speak the same
delivery protocol, it fails loudly before anything moves;
`--remote-byre` points at a binary sshd can't find). The drag targets work for remotes too:
`byre deliver --install-app ssh://dev@studio` installs a
"Byre Deliver (dev@studio)" app (distinct icon) whose drops ship
straight to the remote box.

## Get tab completion for byre commands?

tldr: `eval "$(byre completion bash)"` in your shell's startup file.

<!-- demo-placeholder: completion-tab-walk -->

Completions cover every command and flag -- bash, zsh, fish, and
powershell. One line in your rc file regenerates the script at shell
startup (~3ms), so it never goes stale across byre upgrades and needs no
extra packages:

```sh
eval "$(byre completion bash)"        # ~/.bashrc
source <(byre completion zsh)         # ~/.zshrc, after compinit
byre completion fish | source         # ~/.config/fish/config.fish
```

`byre completion --help` has the powershell line and the details.
