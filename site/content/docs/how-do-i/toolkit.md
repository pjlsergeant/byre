---
title: Skills & templates
weight: 93
description: writing and sharing skills, templates, layers, presets
---

## Write my own skill?

tldr: `byre skill init <name>`, edit its `skill.toml`, enable it in a
box -- or ask your agent to write it for you.

A skill can install packages, ship files into the image, declare
volumes and network endpoints, and carry agent context --
[the model](/docs/skills-and-templates/). `byre skill validate` checks
your work; `byre skill fork` turns any bundled or installed package
into an editable local copy to start from. The full authoring
reference:
[docs/SKILLS.md](https://github.com/pjlsergeant/byre/blob/main/docs/SKILLS.md).

## Make a template for a stack byre doesn't ship?

tldr: `byre template init <name>`, set its base image and packages,
then pick it under **Template** in a project's `byre config`.

A template is the shape of a box, not its behaviour: base image,
packages, offered network hosts, optional files. To adjust a stack byre
ships, fork it (`byre template fork byre/python my-python`) and edit
from there; for a new stack, start from `byre template init` and set
the base to that language's official Debian-based image. Templates
can't enable skills or pick an agent -- that's what a project's config,
a [shared layer](#share-one-config-baseline-across-many-projects), or a
[preset](#ship-a-recommended-box-config-with-my-project) is for.

## Share a skill or template with someone else?

tldr: `byre skill pack <id> -o skill.toml`, host the directory anywhere
https reaches; they run `byre skill install <uri> --digest sha256:...`.

Before packing, the skill needs a published identity in its
`skill.toml`'s `[package]` table: a qualified id (`owner/name` -- create
it with `byre skill init owner/name`, or rename the directory to
match), a `version`, and a `requires_byre` constraint such as
`">=1.12.0"`; `pack` names whichever is missing. `pack` emits a
manifest carrying every file's hash and the package digest, so
`install` verifies byte-for-byte and `--digest` pins to exactly what
was reviewed. `byre skill inspect <uri>` shows the full
trust surface -- contributions, grants, hashes -- without installing,
and installing grants nothing until a box enables the skill.

To cut a release from a fresh checkout of your published repo,
`byre skill adopt <dir>` makes the checkout the live source for the id
it declares (shadowing any installed copy of your own skill -- the
catalog label says so), then `pack -o` the manifest inside it.

## Share one config baseline across many projects?

tldr: `byre layer new torn`, put the shared config in it
(`byre config --layer torn`), then pick `torn` under **Extends** in
each project's `byre config`.

A **named layer** is a config file any project (or another layer --
chains work) pulls in with `extends`; it slots between the template and
the project in the cascade, and it's live -- edit the layer once and
every extending project picks it up on its next develop. Full semantics:
[shared layers](/docs/configuration-reference/#named-layers).

## Ship a recommended box config with my project?

tldr: commit a `byre.preset`; whoever clones runs `byre preset apply`.

A preset is a complete proposed config in `byre.config` format --
cloning gives your teammates a file, not a prompt. `apply` walks them
through any missing package installs (each with its own grant review),
shows the composed box's grants, and writes the project config on their
confirm; `[sources]` hints pin where the packages come from and their
digests. [The full flow](/docs/configuration-reference/#presets-byrepreset).

To write one, start from a project config that works -- your own
`~/.byre/projects/<id>/byre.config` (`byre status` shows the id) -- copy
it to `byre.preset` in the repo, and take out what only makes sense on
your machine: host mounts, `env:` rows naming your own variables, and
any credentials. For each skill or template that isn't bundled, add its
install source and digest so teammates can install it; the
[Config file reference](/docs/configuration-reference/#key-reference)
describes `sources`. `byre preset inspect` shows you what they'll be
asked to approve.

## Version-control my `~/.byre`?

tldr: one git repo over all of `~/.byre`, with a `.gitignore` that
keeps `default.config`, `layers/`, `templates/` and `skills/` and
ignores everything else.

The store is plain files, so git works on it unmodified. Put this
`.gitignore` in `~/.byre` -- it ignores everything, then lets back in
the parts worth keeping:

```text
*
!.gitignore
!default.config
!layers/
!layers/**
!templates/
!templates/**
!skills/
!skills/**
```

then `git init`, `git add .` and commit as usual. Never commit
`projects/` (per-machine: project identities come from paths, and it
holds build state) or `packages/` (installed copies you can fetch
again); `bundled/` is a mirror byre rewrites itself.

One caution: layers can hold encrypted credentials (set on the
**Env vars** screen of `byre config --layer <name>`, or with
`byre credentials set --layer <name>`; byre never writes them to
`default.config`). They stay encrypted in git, but pushing the repo
anywhere publishes the encrypted values and their names, and a weak
passphrase is then all that protects them.

If you publish skills or templates for other people, give each one its
own repo instead and link the checkout in with `byre skill adopt` (or
`byre template adopt`) -- see
[sharing a skill](#share-a-skill-or-template-with-someone-else).
