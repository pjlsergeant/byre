---
title: Security model
weight: 85
description: the threat model, what the box can and can't reach, and the sharp facts
params:
  reference: true
---

This is the straight version of byre's security story -- the facts that
are true and important but too sharp for a pitch.
[What's boxed, what isn't](/docs/whats-boxed/) is the summary; this is
the detail. byre is young; read the note on the
[install page](/docs/install/) first.

## Threat model

**The threat is the agent, never the user.** byre exists so an
autonomous coding agent can run at full permissions without wearing your
identity or reaching your machine. It is NOT designed to protect you
from yourself: every protection is one config edit from off, and that is
deliberate -- the box is locked against the agent, not against you.
byre's standing promise is that you can see what's open, not that it
stops you opening it: `byre status` always tells you what the box can
reach.

byre is built for over-eager, reckless, or misbehaving agents -- the
ordinary case, where the agent isn't trying to do anything to you.
Against an actively malicious agent, including one acting on hostile
instructions it read somewhere, byre takes some simple precautions; that
is all it offers. This isn't a security product. It is not built to
resist an agent deliberately working to get out, or a dedicated attacker
with kernel exploits.

## The contract

- **Boxed** ([what's boxed](/docs/whats-boxed/) is the one-breath
  version): the agent sees the project folder, plus exactly what you
  mount, pass, or enable -- nothing else. byre never copies your host's
  logins, keys or credential files into a box on its own. A credential
  reaches the box only through a channel you set up, each listed by
  `byre status`:
  - **an agent login made inside the box**, kept in that project's
    volume;
  - **a shared login** -- one of the five shared-login skills (Claude,
    Codex, Gemini, Grok, OpenCode), which keeps one login in a
    machine-wide volume for every project that opts in. Claude's is a
    token you mint yourself with `claude setup-token` and paste at an
    explicit prompt;
  - **a host value passed at launch** -- an **Env vars** row whose
    source is `env:` (or `git:`, `tz:`, `cwd:`); byre passes your git
    name and email, `TERM` and your timezone this way by default;
  - **a project credential** -- a value stored encrypted in the config
    with `byre credentials`, unlocked with your passphrase at launch.
- **Not boxed, by design:** the network (open by default; the
  default-deny firewall skill closes it to an allowlist derived from what
  you enabled) and the project tree, which stays read-write because
  editing it is the job.
- **A container is not a microVM.** The box shares your kernel. If your
  requirement is "the agent must never share a kernel with my machine",
  use a microVM product or a separate physical box.
- **A release is as trustworthy as the account that publishes it.**
  The install script checks a download against `checksums.txt` from the
  same GitHub release, which catches corruption, not a compromised
  release; releases are not signed, and the Homebrew cask removes
  macOS's quarantine flag so the unsigned binary can run.

## Specific facts worth knowing

### Project credentials protect the disk, not the running box

A credential is an age-encrypted value stored in your config files --
an `encrypted:` or `encrypted-file:` row in `[env_from_host]`, opened by
the key in that file's own `[credentials]` section, which is itself
encrypted under your passphrase (with scrypt). The passphrase is the
protection: byre decrypts only at launch, after you enter it. That is
real protection against someone reading your disk (a stolen laptop, a
backup, a synced dotfiles directory), and it is the whole of the
security it offers. byre writes the decrypted values to exactly one
place -- a per-session in-memory filesystem that empties when the box
stops -- and to no host file, image layer, engine-visible setting, or
volume.

What it deliberately does NOT do:

- The agent is handed the delivered values -- that is the point -- and
  can copy or send them anywhere it can reach. They land as files on
  that in-memory filesystem, readable by anything running in the box as
  its user, `byre shell` included. An open network can
  carry an unlocked credential away, so pair credentials with the
  firewall skill.
- The **key names are cleartext**, and so is the public key each value
  is encrypted to. Someone reading the disk learns which credentials
  exist and what they are called.
- A mount placed over the delivery filesystem moves the values onto
  durable storage, where a plain restart of the container can surface
  them again without a fresh unlock (byre discloses this as a mount
  over its own paths, [below](#a-mount-over-byres-own-paths-wins-at-runtime)).
- **Anyone who can write your config files can change what a row
  delivers.** The encrypted value is stamped with the key and kind it
  was set for, which catches accidents -- a value swapped between rows,
  replayed from git history onto a renamed key, copy-pasted across
  files -- but it is not integrity: anyone holding the cleartext public
  key can produce a correctly stamped value. This bites in two places:
  - **`byre preset apply`.** Your repo is the box's own writable tree,
    so if you ship credentials through a repo preset, whatever writes
    that repo can **mint** a value of its choosing (it has the public
    key), or **swap**, **transplant**, or **replay** existing ones
    without it.
  - **`byre restore`.** A backup carries the config file as it is, rows
    and `[credentials]` section included; `byre backup` writes it to the
    current directory by default -- often the project folder, which the
    box can write -- and restore writes the rows it carries byte for
    byte, so whatever writes the file before you restore it can do the
    same.

  The prize is durable poisoning of future sessions -- a swapped API key
  that outlives the box -- not the values themselves, which the box is
  handed anyway. byre answers this at the moment you consent rather than
  by hiding the values: the apply review flags every changed row where
  either side is a credential ("if you didn't rotate this credential,
  reject"), rows that appeared or vanished, and any change to the
  `[credentials]` section itself. Restore has no earlier file to compare
  against, so its review lists every credential as new, says the backup
  brings its own key, and says nothing proves who wrote the file.
  Credentials you never ship through a preset or a backup have no
  exposure here.
- Values briefly in memory -- byre's during launch, the agent's
  afterwards -- can reach swap, core dumps, or a hibernation image.
- A weak passphrase weakens the encryption to match. Your backups and
  any synced dotfiles carry the encrypted values, so the passphrase is
  what stands between a copied config file and the value inside it.
- Typing a value: the editor's multi-line draft (`^e` on the **Env
  vars** screen) shows the value **unmasked**, after a warning, so
  anyone watching or recording your screen sees it; nothing is written
  to a plaintext file. Terminals can change pasted text (line endings,
  invalid characters) before byre receives it, and text pasted into the
  Key field is visible.
- `--self-edit` hands the agent authorship of your project's config
  files, credentials included -- its own warning covers that.
- **A forgotten passphrase can't be recovered.** The values are gone;
  you need the originals. Unset each credential in that file, delete
  its `[credentials]` section by hand, and set the values again under a
  new passphrase
  ([step by step](/docs/how-do-i/recovery/#recover-from-a-forgotten-credentials-passphrase)).

### Docker daemon access is root-equivalent

Anyone who can talk to the Docker daemon (the `docker` group) can mount
any named volume -- byre's included, shared-login volumes included -- or
the host filesystem itself. This is Docker's design, not a byre gap, and
byre cannot change it. On shared machines, treat daemon access as root.
byre's per-user naming (`byre-<id>-u<uid>-...` images,
`byre-machine-u<uid>-...` volumes) prevents users *accidentally*
sharing state; it cannot stop a daemon user doing it deliberately.
**Project state volumes (`byre-<id>-...`) are not per-user**, so two
Unix users sharing one checkout on the same daemon share -- and one's
`reset`/`forget` can delete -- that agent state; byre is a
single-operator tool and does not rename them. `byre shell` does hide a
box started by another Unix user (`--skip-uid-check` enters it anyway,
as that box's dev user). The optional `docker-host` skill is exactly
this grant, made visible: see
[docs/DOCKER-HOST.md](https://github.com/pjlsergeant/byre/blob/main/docs/DOCKER-HOST.md)
before enabling it.

### A skill is trusted code -- enabling one hands it the box

Skills ship raw Dockerfile lines, shell hooks run at launch, and (for a
firewall skill) a root helper in the box's network namespace. The
limits on a skill's typed fields (`apt`, env keys, `egress`) exist so
that a typed field always reads as plain data -- not as containment;
there is no sandbox between an enabled skill and the box it builds. The
agent's launch `command` is deliberately a shell fragment for the same
reason (flags ride in it; quoting it would contain nothing). Treat
enabling a skill like installing an editor extension: a trust decision
about its author, made once, with the consequences listed in
`byre status`.

### Config env values are built into the image

Env vars with source `value` (`[env]` in the file) become Dockerfile
`ENV` lines, so `docker history` shows them to anyone with daemon
access, and they live in the image -- surviving `byre reset`, which
clears volumes, not images -- until it is rebuilt or deleted. To be
clear about what this does NOT change: byre images never leave your
machine (byre never pushes them), and daemon access is root-equivalent
anyway -- nobody can read the layer who couldn't already read the
running container's env, the volumes, and the host. So this is a
hygiene fact, not a new exposure. The reasons to know it: a value stays
in image layers after you delete it from config, and changing one
re-runs the project block's installs. Secrets belong in an agent login,
a shared login, an `env:` row passing a host value at launch, or a
project credential -- none of which is built into the image.

### An open network is an exfiltration channel

With the default open network, an agent can send anywhere -- including
the project it is working on, or any credential you passed in. The
firewall skill (deny-by-default, an allowlist derived from your skills,
applied from outside the box, launch refused if it fails) is the
mitigation; enable it if this is in your threat model. The
firewall-open skill is NOT: it blocks a snapshot of the named hosts'
addresses -- hygiene against well-behaved telemetry, trivially routed
around by an agent that wants to. The network under it is still open,
and this page treats it as such.

### An allowlisted host is a channel, not a permission

The firewall grants *reachability of an endpoint*, never an intent:
byre cannot see what travels through a door you opened, and does not
try. Three shapes of this are worth naming, and they get one disclaimer
rather than three:

- **DNS still resolves under deny-by-default.** The rules allow port 53
  to the nameservers the box actually uses, because a box that cannot
  resolve cannot work -- so data can be tunnelled out through your own
  resolver. byre accepts this today; a filtering resolver is the
  candidate fix.
- **A CDN or platform host fronts many services.** An allowlisted CDN
  or platform host is an address that serves many things and, on the
  ones that host user content, an upload endpoint; opening `443` to it
  opens everything reachable at that address on that port.
- **A tunnel skill is its function.** A skill whose *job* is a tunnel --
  exposing a local port to the public internet -- declares the
  endpoints it needs, and byre opens them, because a skill's own
  essential endpoints are exactly what opens automatically: enabling it
  is the grant.

The firewall's job is that the list of open doors is short, derived
from what you enabled, and listed in `byre status`. It is not that what
goes through them is safe.

### A mount over byre's own paths wins at runtime

byre builds its machinery into the image -- the launcher, the launch
gate the firewall's wait reads, and the delivery files under
`/etc/byre` -- and copies the security-critical ones again at the end of
the build, so a build file cannot quietly replace them. A bind mount or
a named volume is different: the engine applies it over the finished
image, and byre has nothing that runs afterwards. A volume at
`/etc/byre` is filled once -- from the image when the engine first
mounts an empty one, or from your seed if it has one -- and is the
authority from then on, so a gate a later build adds never reaches the
box, and anything that empties the file it holds is permanent. The
launcher treats no gate as nothing to wait for, so the next `docker
restart` brings the box up without its firewall. `byre status`,
`byre develop`, and the grant review a preset asks you to approve all
disclose any mount or volume covering those paths -- the project's own
and any a skill declares, named -- in the Containment rows, and then
run it: byre only tells you, because this is your configuration to
make.

### Concurrent sessions share a pathname race

Every byre bind mount is handed to the engine as a pathname, not a
handle pinned to a file -- the docker/podman command line passes
pathnames, resolved by the daemon in its own namespace (a VM under
Docker Desktop), so byre cannot pin them from the host side. The
consequence: an agent in a concurrent read-write session that can
rename a parent directory of a mount source during *another* launch's
short window between checking and mounting could redirect that mount.
Worktrees make concurrent sessions an ordinary workflow, which is why
this is worth knowing; the window belongs to a launch in progress -- a
session already running is not affected.

### The firewall's allowlist is an IP snapshot

A hostname is looked up once, at session launch, and the rules pin
those addresses; the name is never looked up again while the box runs.
If the host's DNS answer moves after that -- CDNs rotating a pool, and
some resolvers rotating the answer on *every query* (Azure's forwarding
DNS does) -- connections to that host start failing even though it is
granted. On a per-query resolver this can bite seconds after launch, not
just mid-session. The failure is always closed: rotation can cost you
reachability, never containment. A session restart looks the names up
again; for an endpoint with a stable address, granting the IP directly
avoids the problem.

### What comes out of the box may be executable

The project is not just data; it is a directory your host tools run
code from. An agent with the project mount can leave behind a git hook,
a git config that names a program (`core.hooksPath`,
`credential.helper`, `core.sshCommand`, `core.fsmonitor`, a `filter.*`
or `diff.*` helper), an `.envrc` that direnv evaluates when you `cd`
into the project, an `.env` whose values steer a later process, an
editor task, or a build script -- and your later host command that
reaches it runs it, as you. Which command depends on what was planted,
but ordinary use of the project is the trigger and nothing else has to
go wrong.

- **The firewall doesn't help here:** this rides the filesystem, not the
  network.
- **Reading the diff only partly helps.** The git admin directory sits
  outside the working tree and never shows in `git status` or
  `git diff`, and ignored files are normally left out as well, while
  editor tasks and build scripts usually do show. Git's configuration
  is also more than one file: `include.path` and `includeIf` can pull in
  others.

The practical rule is that a tree an agent has worked in is its output
rather than your code, and running anything out of it -- `git` included
-- runs what it wrote. When a session ends byre mentions changes it
noticed in a few of those places, as a heads-up; it checks a handful of
spots, not everything, and a quiet exit is not a clean bill of health.

byre holds its OWN host commands to the same rule: the engine CLI,
`git`, `ssh`, the shell it opens your `$EDITOR` through and the
clipboard helpers are each looked up once per run, and a program your
PATH finds in a directory that project's box can write is declined by
name -- the tool, the path and the directory, so the fix is reordering
PATH. It is no comment on your PATH, and no judgement of what is inside
a program; where byre found it is the whole test. One directory is never
treated as box-writable: the filesystem root. A project AT `/` would
make every program on the machine "inside" the box's tree and byre would
decline to run anything at all -- and graphical launches start byre
from `/` -- so for a box you deliberately run on `/`, the project-tree
half of that check is gone (byre's own store for the project is still
covered). That is a real gap: such a box can write whatever your user
can write, PATH entries included. Running byre on `/` hands the agent
your whole writable surface, and byre takes you at your word.

### `--self-edit` is transitive trust of the agent with your host

A self-edit agent writes the next develop's config -- mounts, Docker run
flags, Dockerfile lines -- through the front door. There is no
meaningful containment beyond that point, and byre does not pretend
otherwise: the launch banner says exactly this, and the session ends
with a summary of what changed in the store.

### A `--self-edit` box can stop `byre status` describing it

Every container has a launch record -- what byre told the engine, kept
in the project's store and named by the hash of its own contents -- and
that store is exactly what `--self-edit` mounts read-write. byre
re-hashes rather than trusts, so a record an agent EDITS is refused, not
believed; but an agent can delete its own record or make it unreadable,
and status then says so and falls back to describing your current
config. The failure is a claim withdrawn, never a false one, and the
record only ever informs a person reading status -- byre takes no action
on the host because of it. Boxes started by an older byre, before launch
records existed, fall back the same way.

### Shared logins cross project boundaries

The shared-login skills put one agent login where every one of your
projects' boxes can use it -- that is their purpose. A misbehaving agent
in ANY box that uses it can read (and so send away) that login, exactly
as it can its own per-project login; the tokens involved are limited to
inference where the vendor allows it (Claude's setup-token). `byre
status` names shared volumes; `reset` / `forget` never delete them.

### A single-writer volume is byre's contract, not the kernel's

A volume can declare `sharing = "exclusive"`, and `byre develop` then
refuses to start a second box of the project while another one holds it
-- reading the live boxes' launch records to find out, and refusing
just the same where it cannot establish that none is holding it. What
that does NOT cover: a `docker run -v` you type yourself, anything
already inside a running box, and a stopped box that someone starts by
hand while a launch is in progress. Exclusive is also refused on a
machine-wide volume, because the boxes that could break the contract
there belong to your other projects, which byre's check does not see --
so data shared across projects has no single-writer option at all.

### A backup is an unencrypted file of your project's state

`byre backup` writes one gzip tar holding the project's config and its
state volumes. It is mode 0600 and that is the whole of the protection:
whatever is plaintext inside a volume is plaintext in the file, and
`--no-credentials` covers the CONFIG file only -- it drops the encrypted
rows and the `[credentials]` section from the copy that travels, and
says nothing about a volume's contents or about any other file you send
alongside. Encrypt the file yourself if it is leaving your machine.

Nine more facts, each a limitation rather than a bug:

- **Stillness is cooperative.** Backup refuses unless no container of
  the project exists on any installed engine, and holds the project's
  lock through the copy, but a `docker run` you type yourself can start
  a box during one, outside anything byre can coordinate.
- **An engine you tell byre to ignore is not checked.**
  `--ignore-podman` (or `--ignore-docker`) skips that engine entirely,
  so a box of the project there is not ruled out and its volumes are not
  in the file; the preview and the summary both say so.
- **Nothing proves who wrote the file.** The per-volume checksum
  detects corruption, not authorship, and the restore review says so in
  those words.
- **A restored agent login shares its rotating token with the original
  box.** The first refresh on either side can log the other out. That's
  your call to make; byre neither warns nor blocks.
- **A shared layer can change while a backup runs.** Layers have their
  own lock, which the project's lock doesn't cover, so the one version
  of the layer the file records can be out of date by the time the last
  volume is written.
- **A crash byre cannot catch runs no cleanup.** A SIGKILL or power loss
  can leave a staging directory under `~/.byre/staging` holding volume
  contents, plaintext secrets included. Because byre cannot tell a
  crashed command's leftovers from another command's live staging, the
  next backup or restore NAMES a stale one and leaves it for you.
- **Restore reads only the engine it is restoring to,** so a project
  volume of the same name on another installed engine is not consulted
  and not reported.
- **A project set up after restore's ownership check is outside it.**
  That check, taken under the lock, is the boundary between projects,
  and it is a moment rather than a hold on every other project's store.
- **A helper container that outlives an engine outage is named, not
  removed.** Backup, restore, develop, `reset`, `forget`, `rehome` and
  the config editor's volume Clear each refuse while one is there,
  printing its `rm -f` line, so it is never silent -- but removing it is
  yours.

### Agents hold usable credentials by construction

Whatever login you choose, the agent can read its own credential -- it
needs it to work. byre's job is that the credential's scope is what you
chose, its location is visible, and nothing you did not choose comes
along.

## Reporting

Report security issues via GitHub security advisories on
[pjlsergeant/byre](https://github.com/pjlsergeant/byre/security) -- the
policy lives in
[docs/SECURITY.md](https://github.com/pjlsergeant/byre/blob/main/docs/SECURITY.md).

The reasoning behind each of these positions is recorded in byre's
[design decision records](https://github.com/pjlsergeant/byre/tree/main/docs/adr).
