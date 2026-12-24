# byre configuration reference

The complete config vocabulary, as published at
https://getbyre.com/docs/configuration-reference/ -- baked into this box
so it is readable offline.

The configuration editor (https://getbyre.com/docs/configuration/) and your text editor
write the same files: a cascade of TOML that byre resolves at every
develop. This page is the complete contract.

## The cascade

```text
~/.byre/default.config              your personal baseline
~/.byre/templates/<name>/           template config (+ optional files)
~/.byre/layers/<name>/layer.config  named layers, pulled in via `extends`
~/.byre/projects/<id>/byre.config   this project's overrides (host-side)
```

Layers merge in that order -- defaults, template, the `extends` chain
(root first), project -- and the last layer to speak wins:

- **Scalars override.** A later layer's `base` or `engine` replaces an
  earlier one's -- `seed_prefs` included: an explicit `false` in a later
  layer turns an inherited opt-in off; leaving it unset inherits.
- **Lists union; entries with an identity replace.** `skills`, `apt` and
  `egress` accumulate across layers. Anything with an identity replaces
  the inherited entry of the same identity instead: mounts by target,
  volumes and the `[[mcp]]`/`[[claude_skills]]`/`[[context]]`
  declarations by name, ports by container port.
- **A later layer can remove an inherited entry:** `"!name"` for named
  lists (skills, apt, volumes; mounts by target), and
  `remove = true` for ports (keyed by container port). `!host` entries
  in `egress` are closures: they subtract from the final derived
  allowlist, skill-declared endpoints included.
- **`env` has no unset** -- override the value instead.
- **Raw blocks** (`dockerfile_pre`, `dockerfile_post`, `run_args`) are
  append-only unions: no per-line removal.

byre reads config only from its host-side store (`~/.byre`), never from
inside the project -- the project mount is read-write, so the agent could
edit a config that lived there. The one repo-side artifact is a
**preset** (below), and it is inert until you apply it.

byre saves a config file by writing a new file and renaming it into
place, so a symlinked `~/.byre/default.config` or layer file becomes a
plain file on byre's first save to it (an edit through the editor's `^e`
included), and the file the symlink pointed at (a dotfiles copy, say)
keeps its old content.

## Key reference

The complete vocabulary. Everything here is legal in any layer, with the
exceptions noted inline.

**Composition**

- `engine` -- `"auto"` (default: docker if present, else podman),
  `"docker"`, or `"podman"`.
- `template` -- which `~/.byre/templates/<name>` to layer in. Project
  config only -- banned in layers and template configs.
- `agent` -- `"claude"`, `"codex"`, `"gemini"`, `"grok"`, or
  `"opencode"`: whose command launches in the foreground. Implicitly
  enables that agent's skill. `byre develop -a <name>` overrides it for
  one run -- same implicit enable, nothing written, no shared auth.
- `base` -- the `FROM` image (Debian-derived).
- `extends` -- name this file's one parent layer. Chains are linear and
  walked to the root; cycles fail loudly. Legal in a project config or a
  layer; banned in templates and the default config.
- `skills` -- enabled skills, by name (bundled bare: `"firewall"`;
  installed qualified: `"owner/name"`).
- `sources` -- `id -> { uri, digest }` acquisition hints for packages a
  preset references. Never fetched silently: `preset apply` and `byre
  restore` use them to chauffeur consented installs; everywhere else
  they're only printed as install commands.

**Grants** (each live entry shows in `byre status`)

- `[[mounts]]` -- `host`, `target`, `mode` (`"ro"` default, `"rw"`),
  `disabled` (kept and shown, but not bound). Extra host folders beyond
  the project.
- `[[ports]]` -- `container` (required), `host` (defaults to mirror),
  `interface` (defaults to `127.0.0.1` -- localhost-only unless you
  loudly say otherwise). Publishes a box port to the host.
- `[env_from_host]` -- the deliberate host-to-box value channel:
  `KEY = "env:HOST_VAR"` (a host env var, at runtime),
  `KEY = "git:config.key"` (from `git config`), `KEY = "tz:"` (your
  timezone), `KEY = "cwd:"` (the host directory the box's `/workspace`
  comes from -- the project dir, and under `byre worktree` the worktree --
  so the agent can name host paths for the files it is editing),
  `KEY = ""` (disable an inherited entry).
  Values resolve at
  launch and are never baked into the image. Git identity, `TERM`, and
  `TZ` pass through by default. The `BYRE_` prefix is reserved and
  refused here too -- a passthrough lands in the box's environment
  exactly as an `[env]` literal does, so the same reservation applies;
  the deliberate-override route is the `run_args` one below.
  Two more sources make a row a **project credential** rather than a
  host passthrough -- a value this config carries itself, encrypted:
  `KEY = "encrypted:<blob>"` arrives as an environment variable, and
  `KEY = "encrypted-file:<blob>"` arrives as a file on the session
  tmpfs with `KEY` holding its path.
  **How credentials are keyed:** each config file that holds
  credentials has its own lock -- one passphrase, which opens every
  credential row in that file and nothing in any other file. A launch
  that needs a file's rows needs that file's passphrase. You either type
  it, or your SSH agent produces it from an **SSH unlock key** the file
  names (the `[credentials]` entry below;
  setup (https://getbyre.com/docs/how-do-i/configure/#unlock-credentials-with-my-ssh-key-instead-of-typing-a-passphrase)).
  A lost passphrase cannot be recovered, and neither can the values.
  You never type those rows: `byre
  credentials set KEY` writes one; its input is a single-line masked terminal
  prompt or piped stdin, never a command-line
  argument. The configuration editor's Env screen writes the same encrypted
  row through a masked single-line field; `^e` opens an **unmasked** multiline
  draft after a warning. It keeps tabs and does not strip trailing
  newlines; pasted CR/CRLF become LF by default (see below). It writes no
  plaintext editor files. Enter inserts a newline in the editor and never
  saves the value form. Editor `^s` returns a hidden draft; Esc discards
  editor changes. Form `^s` saves only that credential, with passphrase
  confirmation on a file's first credential. Use terminal bracketed paste,
  not Ctrl-V's host clipboard lookup.
  Terminals send pasted line breaks as CR, so by default the editor turns
  pasted CR and CRLF into LF, says in rainbow that it changed your line
  breaks (until you have used `^t` on the draft), and explains why; the
  line under the marker legend shows both modes with the active one
  highlighted, LF marked recommended. `^t` switches the draft between LF
  and exactly what was pasted, both ways.
  While the draft holds CRs, the editor and the form warn in rainbow with
  their count. Check the LF (`↵`) and CR (`␍`) markers before accepting the
  draft.
  A paste has no line break after its last line, and OpenSSH rejects a key
  file whose `-----END ...-----` line lacks one, so the editor and the form
  warn, in rainbow, when a draft ends that way; press Enter at the end of
  the draft.
  Blue markers display CR/LF as line breaks (CRLF once) and tabs as guides
  to eight-column stops, without changing the stored bytes.
  For byte-exact **file-kind** input, use `byre credentials set KEY --file < path`.
  `--file` selects file-kind delivery (KEY holds a tmpfs path), not just
  reading from a file. For env-kind CLI input, omit `--file`; the CLI removes
  one trailing LF from piped env values. The Env editor preserves it instead.
  This needs an identity in the target file already. If absent, first save
  a temporary text value under the intended KEY in that file's Env editor,
  completing the passphrase prompt; then run the piped command to replace
  that same KEY before launching. For a layer, add `--layer NAME` to the
  piped command so it targets the same file; for the global config,
  `--global`.
  `KEY = ""` in a nearer layer disables an
  inherited credential like any other row.
  A credential in the global config (`byre config --global`, Env vars; or
  `byre credentials set KEY --global`) reaches every project on the
  machine, and a project turns it off with `KEY = ""`. Once the global
  config holds one, every launch on the machine asks for that file's
  passphrase, and a launch with no terminal stops unless it passes
  `--credentials=skip`, `--credentials=stdin`, or (for a file that names
  an SSH unlock key) `--credentials=ssh-agent`. A backup carries the
  project config only, so a global credential does not travel in it: on
  the destination machine, that machine's own global config decides. An env-kind value must be
  NUL-free and at most 64 KiB; the file-kind ceiling is 256 KiB.
- `[credentials]` -- written by `byre credentials` and the editor, not
  by hand: the `identity` that opens THIS file's encrypted rows (an age
  key wrapped under the file's passphrase), the cleartext `recipient`
  new values are encrypted to, and, when the file uses one, its SSH
  unlock key:

  ```toml
  [credentials]
  identity   = "<passphrase-wrapped identity, base64>"
  recipient  = "age1..."
  unlock_key = "ssh-ed25519 AAAAC3..."   # which key produces the passphrase
  ```

  The block belongs to the physical file and never merges
  through the cascade, so a project config can never open a layer's
  rows. `byre credentials rekey` changes the passphrase and leaves every
  stored value byte-identical; choosing a typed passphrase that way
  also removes `unlock_key`.
  `unlock_key` is the public half of an Ed25519 key, exactly two fields
  (no options, no comment). It is not secret, and it is a note, not a
  second lock: it tells byre which key to ask your SSH agent to sign
  with, and the passphrase that signature produces opens the file or
  does not. The same key produces the same passphrase in every file that
  names it. Write it with `byre credentials unlock-key set`, never by
  hand: that command re-wraps the identity under the key's passphrase in
  the same write. Use a key made only for this -- in no
  `authorized_keys`, kept in a password manager or passphrase-protected
  -- because one signature from it is the passphrase for good. A string
  byre cannot read as such a key does not break the file: the launch
  says why and prompts, and `byre credentials unlock-key unset` or `set`
  repairs it. A file that names a key cannot be read by a byre older
  than the feature (security model (https://getbyre.com/docs/security-model/#ssh-unlock-keys)).
  Delivery is **blocking**: byre needs one passphrase per config file
  that contributes a credential, root-most first, and any failure to
  unlock or decrypt stops the launch naming the file, the row, and the
  remedy. With a terminal (`--credentials=ask`, the default) byre first
  asks your SSH agent for each file that names an SSH unlock key, then
  prompts for whatever is still locked. `byre develop
  --credentials=skip` launches deliberately without them;
  `--credentials=stdin` reads passphrases from stdin, one per line, and
  never asks the agent; `--credentials=ssh-agent` takes them only from
  the agent, with or without a terminal, and stops if anything is left
  locked.
- `egress` -- firewall allowlist extensions, `"host[:port]"` (port
  defaults to 443); `"!host[:port]"` closes a door, even a
  skill-declared one. Only meaningful with a network-posture skill
  enabled.
- `egress_offered` -- declared-but-closed convenience doors; always
  inert until the config UI opens one into `egress`.

**Build** (baked into the image)

- `apt` -- packages to install.
- `[env]` -- literal env vars. **Baked into the image**: `docker
  history` shows them and they outlive `byre reset`, so never put
  secrets here -- credentials belong to the agents' own login flows (or
  `env_from_host` for runtime values). The `BYRE_` prefix is reserved
  (those variables parameterize byre's own launch machinery) and
  refused in both user channels, here and in `[env_from_host]`; to
  override one deliberately use
  `run_args = ["-e", "BYRE_X=..."]`, which `byre status` shows verbatim
  while degrading the claims it affects.
- `[files]` -- stages a project file into the build, so a
  `dockerfile_post` line can use it. The build context holds nothing of
  your project otherwise, so this is what makes the standard
  dependency-caching pattern possible:

  ```toml
  files = { "requirements.txt" = "/tmp/requirements.txt" }
  dockerfile_post = ["RUN pip install -r /tmp/requirements.txt"]
  ```

  The install then happens once per build and is cached in the image,
  rather than at every launch. Files are COPY'd in the project block,
  after `dockerfile_pre` and before `dockerfile_post` -- so a
  `dockerfile_post` `RUN` can read them and a `dockerfile_pre` one
  cannot. Sources are **project-relative** (`planFiles`
  refuses an absolute path, a `..` escape, and a symlink out of the
  tree); the destination is an absolute path in the image, and what
  lands there is read-only. It is NOT a way to pull a file in from
  outside the repo -- that is a mount, or a seeded volume. Note that a
  destination under `/workspace` is masked by the project bind mount at
  runtime, and one under a state volume's mountpoint (like `~/.claude`)
  by the volume.
- `dockerfile_pre` / `dockerfile_post` -- raw Dockerfile lines, emitted
  before / after the core block. The build-time raw block, and the
  honest place for project setup that should happen once per build
  rather than at every launch.

**Runtime**

- `[[volumes]]` -- named volumes: `name`, `role` (`"cache"` or
  `"state"`), `target`, optional `scope = "machine"` (per-user
  machine-wide; default is per-project), optional `seed` for state
  volumes (`host` path or `literal` + `path`; never on machine scope --
  a seed populates a fresh state volume exactly once, a copy, never a
  live share). On the engine the names are legible:
  `byre-<project-id>-<name>` for project scope,
  `byre-machine-u<uid>-<name>` for machine scope -- per *user*
  deliberately, so two users on a shared box never silently share
  state. Optional `sharing = "exclusive"` declares the volume
  single-writer: worktree boxes of one project run concurrently and
  mount the same volumes, so `byre develop` refuses to start a second
  box that would mount it while another holds it (exit `3`). The
  default, `"shared"`, is what every byre volume has always been.
  Project scope only -- byre can only see this project's boxes. See
  Volumes & state (https://getbyre.com/docs/volumes-and-state/) for the user-side model.
- `seed_prefs` -- one-time copy of the agent's curated non-secret pref
  files into a fresh state volume. Three states, not two (inherit, on,
  off), so a layer that turns it on can be turned back off downstream.
- `run_args` -- raw `docker run` flags, appended after byre's own, so
  yours win. Cap resources (`--cpus`, `--memory`), change networking --
  anything the engine accepts. byre never parses inside it; posture
  claims in `byre status` degrade honestly when it's present. One
  documented footgun: identity-changing flags (`--user`, `--userns`)
  break the baked-UID ownership model and are unsupported.

**Agent session wiring** (declarations, not grants -- see them with
`byre mcp list` / `byre claude-skill list`)

- `[[mcp]]` -- an MCP server: `name`, then either `command` (argv, local
  stdio) or `url` (remote); `env` names the variables it may consume
  (names, never values), `headers` templates (`${NAME}`) expand at
  launch, `egress` adds hosts beyond the URL when the firewall is on.
- `[[claude_skills]]` -- a Claude Skill: `name` + `path` to a host
  directory whose root holds `SKILL.md`. (A skill.toml contribution
  declares `from` -- a directory relative to the skill -- instead of
  `path`; `from` is not config vocabulary.)
- `[[context]]` -- standing agent instructions: `name` + inline `text`
  or a host `file` (`~/…` or absolute, read at bake). Injected into the
  agent's instructions at launch, after skill context (see
  how instructions reach the agent (https://getbyre.com/docs/how-do-i/configure/#give-my-agent-standing-instructions-in-every-box));
  layers replace by `name`, `!name` removes.

**Host workflow**

- `worktree_base` -- where `byre worktree` creates worktrees:
  `"sibling"` or a host path; unset refuses with instructions. A live
  cascade value like any other, but it steers a host command rather
  than the box, so `byre config --global` owns it and the project
  editor leaves it out.

**Onboarding state** (picker-owned; never a grant)

- `[defaults]` -- state about how the NEXT onboarding runs, never
  anything a box receives. The one section stripped whole from every
  resolved config, so nothing under it can acquire teeth by accident.
  - `shared_auth` -- the first-run picker's remembered favourite: a
    preference about future *answers*. (Before 2026-07-28 this was a
    top-level key; the old spelling is still read and is migrated here
    on the next write.)
  - `skip_questions` -- configure new projects from your stored answers
    without prompting. Includes the shared-auth pick, which *grants*
    (the companion skill goes into the new project), so this key is the
    standing consent for that; `byre develop` says out loud when it
    acted on it.

  Template and agent favourites are deliberately NOT here: they are the
  plain `template` and `agent` keys in `default.config`, kept where they
  have always lived. They are favourites all the same -- resolution
  strips both from every project (a project's shape comes from its own
  `byre.config`, which the picker writes from them), so they pre-select
  the picker and shape no box.

## Presets: `byre.preset`

A preset is a complete proposed config in `byre.config` format,
conventionally shipped as `byre.preset` in a repo. Cloning gives you a
file, not a prompt: nothing takes effect until you run
`byre preset apply`, which chauffeurs any missing package installs (each
with its own grant summary and confirm), shows the composed box's grants
with a diff against your current config -- applying replaces the whole
file -- and writes the project's config on your confirm.
`byre preset inspect` is the same review without the write.

`byre preset apply --yes` applies without a terminal -- for CI. The
review still prints, to stderr; the confirm and the install confirms are
skipped. It refuses an https preset address, a digest-less https source
and any credential row
([ADR 0063](https://github.com/pjlsergeant/byre/blob/main/docs/adr/0063-preset-apply-yes.md)),
so a preset meant for CI pins every package and passes credentials
through from the runner's environment:

```toml
agent  = "claude"
skills = ["firewall", "owner/linter"]
egress = ["api.github.com:443"]

[env_from_host]
ANTHROPIC_API_KEY = "env:ANTHROPIC_API_KEY"

[sources]
"owner/linter" = { uri = "https://raw.githubusercontent.com/owner/linter/v1.0.0/skill.toml", digest = "sha256:..." }
```

## Named layers

A **layer** (`~/.byre/layers/<name>/layer.config`) is a config file any
project or other layer pulls in with `extends`. It carries everything a
config can except `template`, and it's live: edit the layer once and
every extending project picks it up on its next develop. Layers aren't
packages -- no versions, no installing; to share one, send the file.
Every inherited setting is attributed to its layer in `byre config`, and
`byre status` shows the chain. Layer files sit outside `--self-edit`'s
writable set, so a boxed agent can never edit a file that propagates
into other boxes. Manage with `byre layer new / list / validate`; the
design record is
[ADR 0035](https://github.com/pjlsergeant/byre/blob/main/docs/adr/0035-named-layers-and-extends.md).

## Raw-block symmetry

Build side: `base`, `apt`, `[files]`, `[env]`, then
`dockerfile_pre`/`dockerfile_post` for the rest. Runtime side:
`[[mounts]]`, `[[volumes]]`, `[env_from_host]`, then `run_args` for the
rest. There is deliberately no full-Dockerfile opt-out -- if you want to
own the whole file, `byre dockerfile` prints it and you can
leave (https://getbyre.com/docs/how-do-i/recovery/#stop-using-byre).
