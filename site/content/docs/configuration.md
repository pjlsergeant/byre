---
title: Configuration
weight: 30
description: the byre config editor -- widen or narrow the box in seconds
---

<!-- demo-placeholder: config-tui-walk -->

**`byre config`** opens an interactive editor in your terminal. It's
keyboard-driven (arrows to move, Enter to edit, Esc to back out; Esc from
the form leaves), works over SSH, and edits take effect on your next
`byre develop` -- relaunch and resume where you left off.

The editor shows one screen, organized the way `byre status` reports:
**grants first**, because they're the part worth reading twice.

- **Grants -- what the box can reach.** Extra host mounts (a path, an
  in-box path, read-only or read-write), published ports
  (localhost-only unless you loudly choose otherwise), env vars, and --
  when a firewall skill is enabled -- the egress doors. A summary line
  at the top keeps the running total honest: `exposure: 6 env vars ·
  network open`. An env var's value opens in your `$EDITOR` with `^e`
  and comes back to the field for Enter to keep; it is one line, so a
  value with a line break, a tab or another control character is refused,
  and the file your editor saved is kept, its path named. Once the file
  holds a credential, an **Unlock** row heads the env vars and says how
  its credentials unlock (`Unlock: passphrase`, or the SSH key it
  names); Enter on it changes that
  ([how](/docs/how-do-i/configure/#unlock-credentials-with-my-ssh-key-instead-of-typing-a-passphrase)).

<!-- image-placeholder: config-grants-section -->

- **Build -- how the box is made.** Base image, engine (docker/podman),
  packages, enabled skills, MCP servers, Claude Skills, and your
  agent's standing
  [instructions](/docs/how-do-i/configure/#give-my-agent-standing-instructions-in-every-box)
  (prose opens in your `$EDITOR`, and if your editor exits with an
  error the draft is left as it was and the file it saved is kept, its
  path named; inherited snippets are readable in full, attributed to
  their layer). Adding a postgres client is: arrow
  to Packages, type the name, done -- it installs on the next develop.
  Also here: whether to seed the agent's curated prefs into a state
  volume being created (three-state -- inherit, on, off), and a
  read-only list of the `[sources]` install hints `byre preset apply`
  recorded for the packages this config names.
- **Onboarding favourites.** The template and agent answers the
  first-run picker will pre-select next time. Preferences, never
  grants -- they apply nothing to any box. `--global` also shows your
  stored shared-credentials answer read-only, beside the checkbox that
  decides whether new projects take it without asking -- and flags it if
  the companion skill it names is no longer installed.
- **Volumes.** The named volumes this config declares -- add, edit, and
  turn an inherited one off, with every skill's contribution shown
  read-only beside them.
- **Volume data.** The same volumes as they exist on every engine right
  now. **Delete** removes one (refused while a box is using it, naming
  the boxes); **Clear** empties it in place, so it works while boxes
  run. Enter on a row under **Volumes** offers the same two. In
  `byre config --global` this section lists the machine-wide volumes
  (shared agent logins), and this is the only way byre ever deletes
  one.
- **Advanced.** Extra engine `run_args`, `[files]` copied into the
  image, and raw Dockerfile lines that run before and after byre's own.
  The two Dockerfile screens open in your `$EDITOR` with `^e`; what you
  save there comes back to the screen (if your editor exits with an
  error, nothing comes back and the file is kept, its path named), and
  `^s` keeps it as written:
  indentation, tabs and blank lines inside the block are kept (only blank
  lines around it are trimmed), so a `RUN <<EOF` heredoc builds the file
  you wrote. Typing on the screen itself turns tabs into spaces, so use
  `^e` when they matter.
  `run_args` is one flag per line.
- **Extends.** Chain this project onto a shared config layer.

Everything inherited is labeled with where it came from -- a template,
a layer, a skill -- so you always know which file an edit will land in;
the footer names it outright (`Saves to: ~/.byre/projects/<id>/byre.config`).
A save that would make that file larger than 1 MiB, the most byre
reads, is refused and nothing is written; long `[[context]]` prose
belongs in a file the item points at with `file`.

## Variants

- `byre config --global` -- edit your personal baseline
  (`~/.byre/default.config`): what every box on this machine starts
  from.
- `byre config --layer <name>` -- edit a shared
  [layer](/docs/configuration-reference/#named-layers).
- `byre develop --self-edit` -- let the *agent* edit this box's config
  from inside; announced at launch, diffed at exit
  ([recipe](/docs/how-do-i/configure/#get-the-coding-agent-to-edit-its-own-byre-config)).

## Prefer a text editor?

Underneath, it's a cascade of plain TOML files, and they're always
yours to edit by hand -- the editor and
`vim ~/.byre/projects/<id>/byre.config` write the same file, held to
the same validation. The two coexist safely: byre's saves edit only
what you changed, so your comments, formatting, and hand-arranged
layout survive every save byte-for-byte. That's a right byre defends, never a requirement
it imposes: `byre config` is the interface, every config feature is
reachable there -- editable, or shown read-only with the flow that
writes it named (the `[sources]` install hints `byre preset apply`
records; your stored shared-credentials answer) -- and no error message
will ever send you into the files. One recipe does: no flow authors a
preset's `[sources]` rows, so
[shipping a preset](/docs/how-do-i/toolkit/#ship-a-recommended-box-config-with-my-project)
means adding them to `byre.preset` by hand.

The other exception only arrives if you went into the files first: a
config file hand-edited into something the TOML parser refuses. The
editor will not reconcile against a document it cannot read -- it would
have to guess what to preserve, and guess wrong about the rest of your
file -- so it hands you the repair instead: the file, and the line,
column and key wherever it can pin them down. Where it can't, it says
so by staying quiet about the position rather than guessing at one.
byre's own saves cannot turn a loadable file into an unloadable one;
only a hand edit outside byre gets you here.

`^e` on the main screen opens the whole file in your `$EDITOR`, and
byre writes what you saved to the file when your editor exits.
Your editor works on a copy: an edit that doesn't parse is not written
(the message says why, and `^e` reopens your edit to fix it), and if
something else changed the file while you were editing -- another
`byre config`, a `byre credentials set` -- byre writes nothing, keeps
your copy, and names its path when you quit `byre config`. Have unsaved
changes on screen? Save or discard them first.

The complete vocabulary, the cascade's merge rules, presets,
and layers live in the
[configuration reference](/docs/configuration-reference/).
