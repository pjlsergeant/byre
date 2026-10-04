---
title: Volumes & state
weight: 70
description: what survives a rebuild, what's disposable, and which command resets what
---

The container is throwaway; your state is not. Every `byre develop`
runs a fresh container and removes it on exit -- what carries over is
the project's image and its named volumes:

- **Cache volumes** (`node_modules`, build caches) are disposable.
  Losing one costs a re-download; templates set up the obvious ones.
- **State volumes** (`.claude`, `.codex`) hold what you'd hate to lose:
  the agent's login, its conversation history and memory, its working
  files. Anything that would delete one names it first and asks.
- **Machine-wide volumes** hold shared logins -- one per user per
  machine, used by every project that opts in. That's how a
  [shared login](/docs/how-do-i/configure/#save-my-llm-credentials-so-i-dont-need-to-re-auth-for-each-box)
  serves every box.

So your agent's login and history survive every rebuild: agents log in
once, inside the box, and the login lands in the agent's state volume.
byre never copies your host's logins, keys or credential files into a
box on its own. What crosses is what you choose to pass -- a host
variable on the **Env vars** screen, a project credential, a shared
login -- and `byre status` lists each one.

## Which command resets what

Four commands touch built state, from lightest to heaviest:

| Verb | Volumes | Image | Host-side config | Use it when |
|---|---|---|---|---|
| `byre develop` | untouched | rebuilt only on config change (cached) | untouched | every day |
| `byre rebuild` | untouched | rebuilt with `--no-cache` | untouched | pull fresh upstream tool versions |
| `byre reset` | **project volumes wiped** (named first; confirm) | untouched | untouched | the agent's state has gone wrong; start the box's contents over (login and history included) |
| `byre forget` | **project volumes wiped** | **removed** | **`~/.byre/projects/<id>/` removed** | remove all trace of byre for this directory |

Two more commands move state rather than delete it:

| Command | What it does |
|---|---|
| `byre rehome <old-id>` | moves the image, volumes and config of a project whose directory you moved or renamed onto its new path |
| `byre backup` / `byre restore` | write the project's config and state volumes to one file, and unpack it into a project on another machine |

All of them leave your project files alone -- `forget` removes byre's
*host-side* state, never files in the project. `reset` and `forget` act
across every installed engine, name everything they're about to delete,
and require confirmation (`--force` skips it). Acting across every engine
means they refuse if one cannot be reached -- "wiped" has to be true of all
of it -- naming `--ignore-podman` / `--ignore-docker` as the way past; what
goes unremoved there is then printed. `byre backup` and `byre rehome` take
the same flags.

**Machine volumes are never touched silently.** `reset` and `forget`
leave them out and say so -- resetting one project must never log every
other project out. To delete one deliberately: clear
it from the **Volume data** section of `byre config` (which refuses while
any byre session is running).

**Moved or renamed the project directory?** The identity is derived
from the path, so the old image and volumes would be orphaned --
`byre rehome <old-id>` migrates them onto the new path. Bare
`byre rehome` lists likely candidates: stored projects whose recorded
path no longer exists.

**Moving to another machine?** `byre backup` writes one file holding this
project's config and these volumes, and `byre restore` makes a fresh project
from it on the other side -- the recipe is
[move my box to another machine](/docs/how-do-i/recovery/#move-my-box-to-another-machine).
Machine-wide volumes never travel: you log in once on the new machine.

**Worktree boxes share these volumes, and that is the point** -- two
sessions on one repo, one agent login, one cache. If a volume holds data
that cannot take two writers, declare `sharing = "exclusive"` on it and
`byre develop` will refuse to start the second box rather than corrupt
it, naming the worktree that is holding it.

Declaring your own volumes, engine-side naming, one-time seeds, and the
sharing contract: the
[configuration reference](/docs/configuration-reference/#key-reference).
