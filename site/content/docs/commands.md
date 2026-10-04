---
title: Commands
weight: 40
description: every byre command, generated from the binary
---

<!-- GENERATED FILE — do not edit. Rendered from the cobra command tree:
     go run ./cmd/byre commands-page > site/content/docs/commands.md
     TestCommandsPagePinsSiteFile pins this file to that output. -->

Every command, one line each, straight from the binary. Flags and detail:
`byre <command> --help` -- and
[completions](/docs/how-do-i/workflow/#get-tab-completion-for-byre-commands) cover
every command and flag.

## Daily driving

| Command | What it does |
|---|---|
| `byre develop` | Set up and run the project box in the foreground. |
| `byre shell` | Open a shell (as the dev user) in the running session. |
| `byre worktree <name>` | Create a git worktree and start a parallel session in it. |
| `byre deliver [<path>... \| -]` | Deliver files from the host into a running box's /inbox. |
| `byre grab <box-path> [<host-path> \| -]` | Grab a file or directory out of a running box onto the host. |

## Inspection

| Command | What it does |
|---|---|
| `byre status` | Show this project's resolved config, mounts, skills and session state. |
| `byre dockerfile` | Print the generated Dockerfile for this project. |
| `byre dockerrun` | Print the docker/podman run command byre would use. |
| `byre ejectfirewall` | Print the firewall rules byre applies from outside the box, as a script. |
| `byre version` | Print the byre version. |

## Configuration

| Command | What it does |
|---|---|
| `byre config` | Edit this project's config interactively. |
| `byre preset` | Review and apply a config preset (byre.preset, a path, or an https URI). |
| `byre preset apply [<uri>\|<path>]` | Install any missing packages first (after asking), review the box, write the project config. |
| `byre preset inspect [<uri>\|<path>]` | The apply review without the write (read-only). |
| `byre layer` | Manage named config layers (new, list, validate). |
| `byre layer new <name>` | Scaffold a named layer. |
| `byre layer list` | List named layers, flagging broken ones. |
| `byre layer validate [<name>]` | Parse a layer and walk its extends chain (or all). |
| `byre mcp` | Manage the MCP servers this project's agent can call (add, remove, list). |
| `byre mcp add <name> (<url> \| -- <command>...)` | Declare an MCP server in the project config (or --global defaults). |
| `byre mcp remove <name>` | Remove an MCP server, and turn off one a skill or layer added. |
| `byre mcp list` | Show the effective MCP set (config + skills, attributed) and its delivery. |
| `byre claude-skill` | Manage the Claude Skills staged into this project's box (add, remove, list). |
| `byre claude-skill add <dir>` | Declare a Claude Skill (a directory with a SKILL.md) in the project config (or --global defaults). |
| `byre claude-skill remove <name>` | Remove a Claude Skill, and turn off one a skill or layer added. |
| `byre claude-skill list` | Show the effective Claude Skill set (config + skills, attributed) and its delivery. |
| `byre context` | Manage standing instructions for the agent (add, remove, list). |
| `byre context add <name>` | Add or update standing instructions in the project config (or --global defaults). |
| `byre context remove <name>` | Remove standing instructions, and turn off ones a layer added. |
| `byre context list` | Show the resolved standing instructions (name + source). |
| `byre credentials` | Manage this project's credentials (encrypted in its config, unlocked by passphrase at each develop). |
| `byre credentials set <key>` | Store an encrypted value: typed at a masked prompt, or piped whole on stdin. Never an argument. |
| `byre credentials unset <key>` | Remove a credential. Its encrypted value goes with it; no copy is kept. |
| `byre credentials rekey` | Change one config file's credentials passphrase (the stored values are untouched). |
| `byre credentials list` | Show the credentials set for this project, from every config file: key, kind, file. Never the values. |

## Skills & templates

| Command | What it does |
|---|---|
| `byre skill` | Manage skill packages (list, inspect, install, uninstall, pack, fork, init, adopt, validate). |
| `byre skill list` | List skill packages in the catalog. |
| `byre skill inspect <id\|uri>` | Show skill package metadata and grants (URIs fetch without installing). |
| `byre skill install <manifest-uri>` | Fetch, verify, and snapshot a skill package (grants nothing until enabled). |
| `byre skill uninstall <id>` | Remove an installed skill package (referencing boxes are listed first). |
| `byre skill pack <name>` | Emit the distribution manifest for a local skill. |
| `byre skill fork <id> <new-id>` | Fork an immutable skill into a local editable package. |
| `byre skill init <name>` | Scaffold a new local skill package. |
| `byre skill adopt <dir>` | Make a directory the local source for the skill id it declares (symlink into the store). |
| `byre skill validate [<name>]` | Check a local skill (or all) parses and its references resolve. |
| `byre template` | Manage template packages (list, inspect, install, uninstall, pack, fork, init, adopt, validate). |
| `byre template list` | List template packages in the catalog. |
| `byre template inspect <id\|uri>` | Show template package metadata (URIs fetch without installing). |
| `byre template install <manifest-uri>` | Fetch, verify, and snapshot a template package (grants nothing until enabled). |
| `byre template uninstall <id>` | Remove an installed template package (referencing boxes are listed first). |
| `byre template pack <name>` | Emit the distribution manifest for a local template. |
| `byre template fork <id> <new-id>` | Fork an immutable template into a local editable package. |
| `byre template init <name>` | Scaffold a new local template package. |
| `byre template adopt <dir>` | Make a directory the local source for the template id it declares (symlink into the store). |
| `byre template validate [<name>]` | Check a local template (or all) parses. |

## Lifecycle & recovery

| Command | What it does |
|---|---|
| `byre reset` | Wipe this project's named volumes. |
| `byre rebuild` | Rebuild the image with the cache disabled. |
| `byre rehome [<old-id>]` | Re-point this project's identity after its directory moved. |
| `byre forget` | Remove all byre host-side state for this project. |
| `byre backup [<dir>]` | Write one file holding this project's config and its state volumes. |
| `byre restore <file> [<dir>]` | Make a fresh project from a backup file: write the config, unpack the volumes. |

## Shell integration

| Command | What it does |
|---|---|
| `byre completion <shell>` | Generate a shell completion script. |

## Exit codes

Scriptable, and the same for every command unless a row says otherwise.

| Code | Meaning |
|---|---|
| `0` | Success. For `byre deliver` and `byre grab`, that means bytes landed. |
| `1` | byre failed, with the reason on stderr. Also every nothing-was-delivered outcome -- a cancelled picker, an empty paste, an ambiguous box set with no terminal. |
| `2` | You typed it wrong: an unknown flag, a bad argument count. (A rare byre crash can also exit `2`; a Go panic trace on stderr instead of a usage message tells you which.) |
| `3` | `byre develop` declined to start: a session is already live in this directory, or a live box of this project is holding a volume declared `sharing = "exclusive"` (or byre could not establish that none is). `reset` and `forget` decline the same situation with `1` -- a deliberate asymmetry, since only `develop` has a code to spare. |
| `4` | Used only by byre's own internal box listing for remote delivery: it listed some of the boxes but not all of them. |
| `70` | byre crashed. That is a bug in byre; the report is on stderr and we would like to see it. |

### What `byre develop` does differently

Once the box has actually run, **whatever status the agent's own process
exits with, `0` through `127`, is passed straight through** -- no byre
banner -- so a script sees what your agent did rather than what byre made
of it.

That band covers the whole table above, and byre does not renumber
around it. `1` is the collision you will actually meet: an agent that
exits `1` and a byre that failed before the box ever launched both
leave you with process status `1`. `3` and `70` collide the same way --
an agent exiting either gives you `develop` exit `3` or `70`,
indistinguishable BY CODE from byre's own refusal or byre's own crash.

What separates them is the shape of byre's own output, and that rule
holds:

- A byre failure carries the `byre: ` error banner.
- A refusal (`3`) carries byre's own report naming what it declined
  over -- the running box and how to reach it, or the exclusive volume
  and who is holding it.
- A crash (`70`) carries the panic report.
- A passed-through agent status carries **no byre error banner at all**.

Note what that does NOT say: quiet output is not the test. The agent's
own stderr is yours to read either way, and byre's exit report (what
changed in the box) prints on a normal session end too. The test is the
absence of a byre ERROR banner, not the absence of output.

Past `127` the passthrough stops: byre exits `1` on its own account,
with the box's real status in the message. It is careful about how much
it claims that status means:

- `137` is read as SIGKILL and said so plainly: the box was killed out
  from under the session -- removed externally, engine shutdown, or the
  kernel's OOM killer. Nothing in a box's normal life ends that way.
- `129`-`192` are decoded **tentatively** ("possibly SIGTERM"), because
  `128+n` is a convention and not a guarantee: a process can exit `130`
  deliberately with no signal anywhere near it.
- `128`, and `193` upward, are left undecoded. Outside the signal range
  there is nothing honest to add.
