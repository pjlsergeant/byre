---
title: Configuration
weight: 30
description: the byre config editor -- widen or narrow the box in seconds
---

<!-- demo-placeholder: config-tui-walk -->

**`byre config`** opens an interactive editor in your terminal. It works
over SSH, and edits take effect on your next `byre develop` -- relaunch
and resume where you left off.

**The keys.** Arrows move between rows; ←/→ change a choice; Enter opens
a row to edit it; **Ctrl-S saves** (from any screen); Esc backs out of a
screen. Leaving with unsaved changes asks first: press Esc (or Ctrl-Q)
a second time to discard them, or Ctrl-S to save. Ctrl-E opens the file
in your `$EDITOR` instead. The footer always shows whether you have
unsaved changes and which file a save writes to.

The editor shows one screen, in sections, starting with what the box
can reach -- the part worth reading twice. A line at the top keeps the
running total, for example `exposure: 6 env vars · network open`.

<!-- image-placeholder: config-grants-section -->

- **GRANTS -- what the box can reach.** **Extra mounts** (a host path,
  an in-box path, read-only or read-write), **Ports** (published on
  localhost only, unless you choose a wider interface), **Egress** (the
  network hosts the box may reach, which only takes effect when a
  firewall skill is enabled), and **Env vars** -- including where each
  value comes from, and project credentials, stored encrypted.
- **BUILD -- how the box is made.** **Base image**, **Template**,
  **Agent**, **Engine** (docker or podman), **Copy agent settings**
  (copy your agent's preference files from your machine -- its theme,
  its keybindings, never a login -- into a new box, once; on, off, or
  inherit), **Packages** (Debian package names, the ones
  `apt-get install` takes: `postgresql-client`, not "postgres"),
  **Skills**, **MCP servers**, **Claude Skills**, and your agent's
  standing [**Instructions**](/docs/how-do-i/configure/#give-my-agent-standing-instructions-in-every-box)
  (prose opens in your `$EDITOR`; inherited ones are readable in full,
  with their source). Adding a postgres client is: arrow to Packages,
  type the name, done -- it installs on the next develop. Two rows here
  are read-only: **Skill files**, the files your skills build into the
  image, and **Package sources**, the install hints `byre preset apply`
  recorded for the packages this config names.
- **EXTENDS.** Build this project on a shared
  [layer](/docs/configuration-reference/#named-layers) of settings.
- **ADVANCED.** The raw controls, for when a typed row can't say it:
  - **Docker run flags** -- extra `docker run` flags, one per line
    (`--cpus=2`, say).
  - **Build files** -- copy files from the project into the image, so a
    Dockerfile line can use them.
  - **Dockerfile at start** and **Dockerfile at end** -- your own
    Dockerfile lines. "At start" lines run first, straight after the base
    image; "at end" lines run last, once packages and skills are
    installed -- the place for a tool that isn't a Debian package
    ([recipe](/docs/how-do-i/configure/#install-a-tool-that-isnt-a-debian-package)).
  - **Volumes** -- the named volumes this config declares: add one,
    edit it (name, mount point, cache or state, shared or single-writer),
    or turn off an inherited one, with every skill's volumes shown
    read-only beside them. A machine-wide volume or a seeded one can't
    be declared here yet; see `scope` and `seed` in the
    [Config file reference](/docs/configuration-reference/#runtime).
  - **Volume data** -- the same volumes as they exist on every engine
    right now, including clearing one deliberately (the only way byre
    ever deletes a machine-wide volume, such as a shared login).

Everything inherited is labelled with where it came from -- a template,
a layer, a skill -- so you always know which file an edit will land in;
the footer names it outright (`Saves to: ~/.byre/projects/<id>/byre.config`).

## Variants

- `byre config --global` -- edit your personal defaults
  (`~/.byre/default.config`): what every box on this machine starts
  from. This editor adds three sections: **ONBOARDING FAVOURITES** (the
  template and agent the first-run picker pre-selects -- they apply
  nothing to any box), **WORKTREES** (where `byre worktree` creates new
  worktrees), and **DEFAULTS** (**Skip questions**, to set up new
  projects from your saved answers without asking, and your saved
  **Shared login** answer, read-only, flagged if the skill it names is
  no longer installed).
- `byre config --layer <name>` -- edit a shared
  [layer](/docs/configuration-reference/#named-layers).
- `byre develop --self-edit` -- let the *agent* edit this box's config
  from inside; announced at launch, summarised at exit
  ([recipe](/docs/how-do-i/configure/#get-the-coding-agent-to-edit-its-own-byre-config)).

## Prefer a text editor?

Underneath, it's a set of plain TOML files, and they're always yours to
edit by hand -- the editor and `vim ~/.byre/projects/<id>/byre.config`
write the same file, held to the same checks. The two coexist: byre's
saves change only what you changed, so your comments and layout
survive. But you shouldn't need to: everything in the files is
reachable in `byre config`, either editable or shown read-only with the
command that writes it named.

If a hand edit leaves a file byre can't parse, the editor won't open it
-- it can't safely edit a document it can't read. It names the file,
and the line, column and key wherever it can pin them down; fix that in
your text editor and run `byre config` again. byre's own saves never
produce such a file.

Every key, the layering rules, presets, and layers are listed in the
[Config file reference](/docs/configuration-reference/).
