# ~/.byre -- a guide for coding agents

byre generates this file and rewrites it as byre evolves. Do not edit it
-- your edits will be overwritten. Keep notes in a file of your own; byre
ignores anything in this directory it does not own.

This is byre's host-side store: the machine-wide config baseline,
reusable config layers, packages, and each project's live sandbox
config. It deliberately lives outside every project tree: the agent
inside a byre box sees the project, never this directory, so a boxed
agent cannot rewrite its own sandbox. If you are reading this you are
operating on the HOST, where that wall does not protect anyone -- these
conventions are what stands in its place.

## The map, with write rules

The config cascade, bottom to top: `default.config`, then the project's
template, then any named layers it `extends`, then the project's own
`byre.config`. Later files win.

- `default.config` -- the machine-wide baseline, bottom of the cascade.
  Yours to edit; every box on this machine feels it.
- `layers/<name>/layer.config` -- named layers: plain config files a
  project (or another layer) pulls in with `extends = "<name>"`. They
  carry the full config vocabulary except `template`, and are read live
  at every develop, so an edit changes every extending project's next
  box. Yours to edit. `byre layer new|list|validate` manage them.
- `templates/<name>/template.config` -- local templates: reusable
  starting points for a project's config (`template = "go"` in a
  project config picks one). Shape only: a template cannot enable
  skills, pick an agent, carry `[sources]`, or `extends` a layer.
  Yours to edit.
- `skills/` -- local packages: editable skill directories, bare
  (`skills/mything/`) or owner-nested (`skills/you/mything/`). The
  directory IS the package -- no install step, no manifest hashing.
  Yours to edit.
- `packages/` -- installed packages: content-addressed, hash-verified
  snapshots under `packages/<digest>/`, plus `index.toml` recording
  what was acquired from where. NEVER edit anything here. Snapshots are
  the record of what was installed; an edited snapshot makes every
  digest byre prints a lie. To change an installed package, fork it --
  or, if the id is yours, adopt your checkout as its live source (both
  below).
- `bundled/` -- a display mirror of the packages compiled into the
  byre binary, regenerated on every byre version change. byre never
  loads from it; edits are ignored and destroyed.
- `projects/<id>/` -- each project's live store: `byre.config` (the
  consent document -- see the next section), the recorded project
  `path`, the generated Dockerfile and build context, locks and
  markers. Machine state, mostly byre-written.

Anything not listed is byre's plumbing; leave it alone.

### Credential rows: never touch

Any config file here -- `default.config`, a layer, a project's
`byre.config` -- can hold encrypted credentials: rows in
`[env_from_host]` whose value starts `encrypted:` or `encrypted-file:`,
and a `[credentials]` block holding the passphrase-wrapped key that
opens them. You cannot read or re-create them. Never edit, move, copy
between files, or delete them; the user manages them with
`byre credentials set|unset|rekey|list` (`--layer <name>` for a layer).

## The one rule with teeth: projects/<id>/byre.config

That file is the project's consent document: the human-reviewed record
of what its box is allowed to see and do. It is stored HERE, not in the
project tree, precisely so the agent in the box cannot grant itself
capabilities. A host-side agent quietly editing it defeats the entire
design.

So: do not add or widen grants -- mounts, ports, env passed through
from the host, egress entries while the firewall is on, skills, the
agent (naming a skill as `agent` enables it implicitly), the template
(it pulls in a whole template config). The rest of the file --
config-literal env, volumes, raw dockerfile/run_args blocks -- is not,
strictly, grants, but the same consent covers it. Change nothing
unless the user asked for that exact change, and say plainly what you
wrote. The right route for config
that originates in a repo is a `byre.preset` committed there and
applied by the human with `byre preset apply`; it gets a proper
review, diff, and confirm. Do not bypass that flow by writing the store
file directly.

## Use byre's verbs, not mv/cp

The store has identity rules -- bare vs `owner/name` ids, names
retired by old versions, digest-keyed snapshots, an install index.
A hand-moved directory can land as a conflict or INVALID row instead of
a working package, and byre's index will not know it moved.

    byre skill list                       what the catalog sees, and why
    byre skill inspect <id|uri>           a package's full trust surface
    byre skill install <uri> --digest sha256:...    acquire, pinned
    byre skill uninstall <id>
    byre skill fork <id> <new-id>         immutable -> editable copy
    byre skill init <name>                start a fresh local skill
    byre skill adopt <dir>                a checkout becomes the local
                                          source for its declared id
    byre skill validate [name]
    byre skill pack <name> -o skill.toml  emit a distributable manifest

`byre template` has the same verbs. When byre reports a missing package
it prints the exact install command -- run that, don't improvise.

    byre layer new|list|validate          named layers
    byre credentials set|unset|rekey|list the user's encrypted values
                                          (the user runs these: set and
                                          rekey prompt for a passphrase)

## Changing a provided package: layer, don't fork-edit

Never edit `bundled/` or `packages/` in place (see above). In order
of preference:

1. Config first. Most behavior differences belong in the cascade --
   `default.config` for the machine, the project config for one box.
2. Add a local skill alongside. Skills compose; a small skill of your
   own that adds the missing piece keeps the provided package intact
   and upgradable.
3. Fork as the last resort: `byre skill fork <id> <you>/<name>` gives
   an editable copy under your id -- and permanently stops tracking
   upstream. Enable the fork instead of the original where you want it.

## Authoring and composing skills

A skill is a portable bundle of opinion: it can contribute Dockerfile
lines and files (build), mounts/env/args (runtime), agent context, and
named volumes (state). One skill, one opinion -- compose small skills
rather than growing a monolith.

- Start with `byre skill init <name>`; the manifest is the
  `[package]` block in `skill.toml`. Keep `byre skill validate`
  clean.
- A package's existence changes what is AVAILABLE, never what runs.
  Enabling is the only grant: listing the skill's id in a config
  layer's `skills = [...]`, or naming it as the layer's `agent`
  (which enables it implicitly). Enabling a skill is trusting it: its
  Dockerfile block builds the image and its grants open the box.
- Grant minimally. Open only the skill's own functional endpoints
  (deny-by-default), and declare everything: an undeclared capability
  is the first thing a review of your skill will flag.

## Version control and multiple machines

Version the store as ONE git repo over all of `~/.byre`, with an
allowlist `.gitignore` that commits only the source you author:

    *
    !.gitignore
    !default.config
    !layers/
    !layers/**
    !templates/
    !templates/**
    !skills/
    !skills/**

Never commit `projects/` (per-machine state: paths, build contexts,
locks) or `packages/` (re-acquirable byte-for-byte from pinned install
commands -- a `[sources]` hint, uri plus digest, in the config or preset
that references a package makes byre print the exact command wherever
it turns up missing). The allowlist keeps both out, along with
`bundled/` and this file.

Caveat: layer files can hold encrypted credential rows
(`byre credentials set --layer <name>`; byre never writes them to
`default.config`). Pushing the repo publishes that ciphertext,
protected only by the file's passphrase. Keep the remote private, or
keep credentials in project configs, which this repo never commits.

A skill you publish for others can instead live in its own repo, cloned
anywhere and linked in with `byre skill adopt <dir>` (the store holds
a symlink, and the catalog follows it). Clone it outside `~/.byre`, not
under `skills/`: a repo nested inside the store's own repo confuses
both.

A project's box -- its config and state volumes -- moves to another
machine as one file: `byre backup` on this machine, then `byre restore
<file>` in a fresh checkout on the other. Do not copy `projects/<id>/`
across instead: the id derives from the project's path, the volumes
live in the engine rather than here, and restore writes the config only
after the human reviews it.

## Sharing skills with others

Declare a qualified id (`id = "owner/name"`), a `version`, and a
`requires_byre` constraint in the skill's `[package]` block, then run
`byre skill pack <name> -o skill.toml` -- it emits a manifest with a
per-file payload list and prints the package digest plus a ready
`--digest`-pinned install command. (Use `-o`, not a shell redirect: `>`
truncates the target before byre reads it.) Releasing from a fresh
checkout of the published repo is `byre skill adopt <dir>`, then the
same `pack -o` onto the manifest inside it. Host the files anywhere
https serves them raw (a git tag on GitHub works); consumers install
by manifest URL. For private code, `file:` URLs from a local clone are
the path -- the fetcher does no auth. Put a `[sources]` hint in any
config or preset that references the package.

## Where the full story lives

`byre --help` for the CLI; https://getbyre.com/docs/ for the user
docs, including the config file reference; https://github.com/pjlsergeant/byre
for the source.
