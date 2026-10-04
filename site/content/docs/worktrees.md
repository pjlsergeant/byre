---
title: Worktrees
weight: 60
description: run two agents at once, the git way
---

`byre worktree` gives you a second agent working on the same repo at the
same time: a linked git worktree on its own branch, with its own box,
already logged in.

**Set up once.** byre won't guess where to create worktrees, so tell it:
open `byre config --global` and, under WORKTREES, either tick "sibling
of repo" on the **Worktree location** row (a worktree lands beside the repo, named `<repo>-<branch>`) or
fill in **Base path** with a directory to put them all under. Until you do,
`byre worktree` stops and says so. `--path <dir>` chooses the location
for a single worktree instead.

```sh
byre worktree fix-flaky-tests
```

creates a linked git worktree on branch `fix-flaky-tests` (existing or
new), prints where it put it, and starts a session in it. Add
`-a codex` to run a different agent in that worktree for this session.

**What the sessions share.** The worktree inherits the repo's config,
image, and volumes -- so the agent is already logged in, and its history
is the same one the main checkout's box uses -- but runs in its own
container against its own checkout, so sessions run side by side.
Commits land in the repo's shared history. A volume declared
single-writer (`sharing = "exclusive"`) can't be shared: byre refuses to
start a second box that would mount it while another holds it, and
names the session holding it. If you pass host values in with source
`cwd:`, a worktree's box gets the worktree's own directory.

**Coming back to it.** The worktree is an ordinary directory: `cd` into
it and `byre develop` starts its box again, and your agent's resume
command picks up the conversation. Worktrees you made yourself with
`git worktree add` work the same way -- just `byre develop` in them.
`byre status` shows every worktree session in the project, and
`reset`/`forget` list everything shared they're about to touch before
they touch it.

**Cleaning up.** When you're done, remove the worktree with git, from
the main checkout: `git worktree remove ../myrepo-fix-flaky-tests`, then
delete the branch if you no longer need it. (That runs git on your host
in a repo the agent has worked in -- see
[what comes out of the box](/docs/security-model/#what-comes-out-of-the-box-may-be-executable).)
There's nothing of byre's to remove: the worktree's container goes when
its session ends, and the image and volumes belong to the project.

## Where git runs

`byre worktree` runs the repository's git **inside the box**, never on
your machine: the worktree is registered by a short-lived container from
the project image, and its files are checked out at first launch -- so a
repository's own git hooks and checkout filters run boxed, alongside the
rest of its code, instead of on the host. One consequence: `byre worktree`
needs Docker or Podman installed (it says so and stops if neither is
there), and git -- plus any filter tooling like git-lfs -- has to be in
the box. Made your worktree yourself with `git worktree add`? Then you
already chose to run its git on the host; byre just develops in it.
