---
title: Lifecycle & recovery
weight: 94
description: reset vs forget vs rebuild, moving projects, leaving, reporting bugs
---

## Start over -- and which command do I use?

tldr: `byre reset` wipes this project's volumes, `byre forget` removes
everything byre holds for the directory, `byre rebuild` just refreshes
the image.

`reset` is for a box whose contents have gone wrong: the project's
volumes are deleted -- the agent's login, history and memory included,
plus caches -- and byre names each one first and asks. The image and
config stay. `forget` is the full walk-away: volumes, image, and byre's
config for the directory -- your project files are never touched.
`rebuild` rebuilds the image with the cache off and touches no
volumes. Machine-wide volumes (shared logins) survive all three on
purpose. The [comparison table](/docs/volumes-and-state/#which-command-resets-what)
has the details.

**"podman isn't reachable"?** `reset`, `forget`, `rehome` and `backup` check
every installed engine, because your project's volumes can live in one the
config no longer names -- so an engine they cannot reach stops them rather than
letting "wiped" or "completely still" be half true. Common on a Mac with podman
installed and its machine never started. Start that engine, or tell byre to
leave it out: `byre reset --ignore-podman` (and `--ignore-docker` the other
way round). byre then prints what it did not check or remove there.

## Move or rename a project directory?

tldr: move it, then `byre rehome <old-id>` -- bare `byre rehome` lists
the likely candidates.

A project's identity derives from its path, so a move orphans the old
image and volumes. `rehome` migrates them (and the config) onto the new
path's identity and retires the old one. If the repo has worktrees, run
it from the main worktree.

## Move my box to another machine?

tldr: `byre backup`, send the file, `byre restore <file>` in a fresh
checkout.

`byre backup` writes one file holding this project's config and its state
volumes -- the agent's login, memory and history, your encrypted credentials,
everything byre keeps for the directory. Your project files are not in it,
because git carries those.

**On the old machine:**

1. Stop any running box of the project -- backup needs it completely still.
2. Run `byre backup` in the project. It shows what it will carry and what it
   leaves behind before writing anything.
3. Send the file across, along with anything the backup names but doesn't
   carry: a shared layer the project extends is a plain file under
   `~/.byre/layers/` that you copy yourself.

**On the new machine:**

1. Clone or copy the repo, and **run `byre restore <file>` in that fresh
   checkout**. With no directory named, restore uses the current one, so it
   expects an empty directory or the clean top of a git checkout and refuses
   anything else -- that stops it turning whatever directory you happened to
   be in into the project. Name the directory (`byre restore <file>
   ~/src/thing`) or pass `--allow-nonempty` if you mean it anyway.
2. Read the review: the engine, the volumes it will create, the ones already
   there it will leave alone, the credentials, and every host path this
   machine will need (the ones that don't exist here yet are marked). It
   offers to install any skill or template the config names and the file
   knows where to get, then on your y/n writes the config and unpacks the
   volumes.
3. Run `byre develop`. Restore doesn't build anything; develop builds the
   image and starts the box. If a package is still missing, restore stops and
   prints the install command -- install it and run `byre restore` again.

Credentials travel encrypted and still need the old machine's passphrase at
the first launch -- change it afterwards with `byre credentials rekey` if you
want the new machine on its own. Machine-wide volumes (shared logins) never
travel: log in once on the new machine, as any box does.

Two things to know before you send the file. It is an ordinary file at mode
0600 with no encryption of its own, and whatever is plaintext inside a volume
is plaintext in it -- `--no-credentials` drops the encrypted rows from the
CONFIG copy and says nothing about volume contents, so encrypt the file
yourself if it is crossing anything you don't trust. And byre reads its own
format: don't repack it, or restore will refuse it.

## Pull fresh tool versions?

tldr: `byre rebuild`.

Rebuilds the image with the build cache disabled, so every install step
re-fetches the current upstream -- the deliberate-staleness valve.
Volumes are untouched; your agent stays logged in.

## Stop using byre?

tldr: after a `byre develop`, build `~/.byre/projects/<id>/context/`
with plain `docker build`, then run the command `byre dockerrun` prints;
`byre ejectfirewall` prints the firewall's step.

Every `byre develop` leaves the box's build context in
`~/.byre/projects/<id>/context/` (`byre status` shows the id): the
generated Dockerfile, `Dockerfile.generated`, plus the files it copies
in -- byre's launcher, your skills' files, the agent's settings. Copy it
somewhere of your own (`byre forget` deletes it), and save the run
command while byre is still installed:

```sh
cp -R ~/.byre/projects/<id>/context ~/my-box
byre dockerrun > ~/my-box/run.sh
```

Build the image under the name that command uses -- its last argument,
`byre-<id>-u<uid>-g<gid>` -- passing the same user and
group ids as build arguments, so files the agent writes land owned by
you:

```sh
cd ~/my-box
docker build -f Dockerfile.generated \
  --build-arg BYRE_UID=<uid> --build-arg BYRE_GID=<gid> \
  -t byre-<id>-u<uid>-g<gid> .
sh run.sh
```

Two things byre does from outside the box don't come with it, and the
box stops at launch without them rather than running half-set-up:

- **The firewall.** In the project directory, before you leave,
  `byre ejectfirewall > ~/my-box/firewall.sh` saves the step that
  applies its rules. `sh run.sh` keeps the terminal, so from a second
  one, within about 30 seconds of starting the box, run
  `sh ~/my-box/firewall.sh <container>` -- `<container>` is the
  `--name` in `run.sh`. Or turn the firewall skill off before you
  leave and bring your own.
- **Project credentials.** byre unlocks them with your passphrase and
  hands them to the running box, which nothing else can do. Delete
  `-e BYRE_CRED_EXPECT=...` and the `/run/byre` tmpfs from `run.sh`,
  and pass the values some other way (`-e KEY=...`, say).

The details:
[docs/EJECTING.md](https://github.com/pjlsergeant/byre/blob/main/docs/EJECTING.md).

## Recover from a forgotten credentials passphrase?

tldr: the values can't be recovered -- `byre credentials unset` each
one, delete the `[credentials]` section from that config file, then
`byre credentials set` them again under a new passphrase.

A credential is encrypted to a key that only your passphrase unlocks,
so without it the stored values are gone; you need the originals. Each
config file that holds credentials has its own key, kept in that file's
`[credentials]` section, so this only affects the file whose passphrase
you forgot:

1. `byre credentials unset KEY` for each credential in it (add
   `--layer NAME` for a shared layer).
2. Open the file in your editor -- the project's is
   `~/.byre/projects/<id>/byre.config` -- and delete the whole
   `[credentials]` section.
3. `byre credentials set KEY` for each value again. The first one asks
   you to choose a new passphrase and creates a new key.

To launch in the meantime without the credentials,
`byre develop --credentials=skip`.

## Uninstall byre completely?

tldr: `byre forget` in each project, clear machine volumes from the
**Volume data** section of `byre config`, then delete `~/.byre` and the
binary.

`forget` clears a project's volumes, image, and host-side config across
every installed engine. Machine-wide volumes (shared agent logins)
survive it by design -- clear them from the **Volume data** section of
`byre config`, or remove `byre-machine-u*` volumes with your engine
directly. Everything
byre ever makes is prefixed `byre-` on the engine and lives under
`~/.byre` on the host; there are no daemons, no background services,
and no networks to clean. If you installed the deliver app, delete
`~/Applications/Byre Deliver*.app` and `~/Library/Services/Deliver to
Byre*.workflow` (macOS) or the `byre-deliver*` launchers and icons
under `~/.local/share` (Linux) -- named/remote installs add one
artifact set per target, and each install prints its own paths.

## Report a bug?

tldr: a GitHub issue with `byre version`, `byre status`, and the
generated Dockerfile (`byre dockerfile`).

Open an issue at
[github.com/pjlsergeant/byre/issues](https://github.com/pjlsergeant/byre/issues)
saying what you did, what you expected and what happened, with those
three outputs -- they say exactly which byre, what the box could touch,
and what was built. Skim them before you paste, because they report your
config faithfully: plain env values (source `value`) appear in the
generated Dockerfile as written (`byre status` lists only the names),
and whatever you put in **Docker run flags** or the Dockerfile rows is
echoed back word for word in both. Project credentials never appear in
either -- only their names do -- and agent logins live in volumes, which
show up only as names and paths. Pointing an agent at the byre repo to
check the bug against the source first often turns up the cause
([CONTRIBUTING.md](https://github.com/pjlsergeant/byre/blob/main/CONTRIBUTING.md)
has more). Security-sensitive reports go via GitHub security advisories
instead
([docs/SECURITY.md](https://github.com/pjlsergeant/byre/blob/main/docs/SECURITY.md)).

## …do something not listed here?

tldr: point your agent at
[github.com/pjlsergeant/byre](https://github.com/pjlsergeant/byre) and
ask.

byre's repo documents not just what byre does but why: the
architecture, the design decisions behind each feature, the glossary,
the principles. Your agent can read all of it, which makes it the long
tail of this cookbook: if byre can do the thing, your agent will find
how; if it can't, you'll hear why.
