# byre config file reference

The complete config vocabulary, as published at
https://getbyre.com/docs/configuration-reference/ -- baked into this box
so it is readable offline.

You shouldn't need this page to configure byre: `byre config` (https://getbyre.com/docs/configuration/)
edits everything on it. It's for reading or hand-editing the files
themselves -- which is also what an agent does under
`byre develop --self-edit`.

The editor and your text editor write the same files: a cascade of TOML
that byre resolves at every develop.

## The cascade

```text
~/.byre/default.config              your personal defaults
~/.byre/templates/<name>/           template config (+ optional files)
~/.byre/layers/<name>/layer.config  shared layers, pulled in via `extends`
~/.byre/projects/<id>/byre.config   this project's config
```

They merge in that order -- defaults, template, the `extends` chain
(the furthest parent first), project -- and the last one to speak wins:

- **Scalars override.** A later file's `base` or `engine` replaces an
  earlier one's -- `seed_prefs` included: an explicit `false` in a later
  file turns an inherited opt-in off; leaving it unset inherits.
- **Lists union; entries with an identity replace.** `skills`, `apt` and
  `egress` accumulate across files. Anything with an identity replaces
  the inherited entry of the same identity instead: mounts by target,
  volumes and the `[[mcp]]`/`[[claude_skills]]`/`[[context]]`
  declarations by name, ports by container port.
- **A later file can remove an inherited entry:** `"!name"` for named
  lists (skills, apt, volumes; mounts by target; `[[mcp]]`,
  `[[claude_skills]]` and `[[context]]` entries by name -- `name =
  "!github"`), and `remove = true` for ports (keyed by container port).
  An `!name` on an MCP server or Claude Skill also removes one a skill
  declared. `!host` entries in `egress` subtract from the final
  allowlist, skill-declared endpoints included.
- **`env` has no unset** -- override the value instead.
  `[env_from_host]` rows are switched off with `KEY = ""`.
- **Raw blocks** (`dockerfile_pre`, `dockerfile_post`, `run_args`) are
  append-only unions: no per-line removal.

byre reads config only from its store (`~/.byre`), never from inside
the project -- the project mount is read-write, so the agent could edit
a config that lived there. The one file in the repo is a **preset**
(below), and it does nothing until you apply it.

## Key reference

Every key is legal in any of the files, except where an entry says
otherwise. Template files (`template.config`) never carry `skills`,
`agent`, `sources` or `extends`: a template is the shape of a box, and
choosing what goes in it belongs to a project, a layer or a preset.

### Composition

- `engine` -- `"auto"` (default: docker if present, else podman),
  `"docker"`, or `"podman"`.
- `template` -- which template to build on (`"go"`, a local
  `"my-node"`, or an installed `"owner/name"`); `"none"` for no
  template. It selects the template only in a project config; in
  `default.config` it's your favourite, pre-selected by the first-run
  picker, and it shapes no box. Not allowed in layers or templates.
- `agent` -- which agent launches in the foreground: `"claude"`,
  `"codex"`, `"gemini"`, `"grok"`, `"opencode"`, any other skill that
  defines an agent command (yours or an installed one), or
  `"none"` for no agent (the box opens a shell instead). Implicitly
  enables that agent's skill. In `default.config` it's your favourite,
  like `template`. `byre develop -a <name>` overrides it for one run --
  same implicit enable, nothing written, and never a shared-login skill.
  Not allowed in templates.
- `base` -- the `FROM` image (Debian-derived).
- `extends` -- name this file's one parent layer. Chains are linear and
  walked to the end; a loop is an error. Legal in a project config or a
  layer; not allowed in templates or the default config.
- `skills` -- enabled skills, by name (bundled bare: `"firewall"`;
  installed qualified: `"owner/name"`). Not allowed in templates.
- `sources` -- `id -> { uri, digest }` install hints for packages a
  config or preset names. Never fetched on their own: `preset apply` and
  `byre restore` offer to install from them, after asking; everywhere
  else they're only printed as install commands. Not allowed in
  templates.

### Grants

Each live entry shows in `byre status`.

- `[[mounts]]` -- `host`, `target`, `mode` (`"ro"` default, `"rw"`),
  `disabled` (kept and shown, but not bound). Extra host folders beyond
  the project.
- `[[ports]]` -- `container` (required), `host` (defaults to the same
  number), `interface` (defaults to `127.0.0.1` -- localhost only unless
  you choose a wider one). Publishes a box port to the host.
- `[env_from_host]` -- host values passed into the box at launch:
  `KEY = "env:HOST_VAR"` (a host env var), `KEY = "git:config.key"`
  (from `git config`), `KEY = "tz:"` (your timezone), `KEY = "cwd:"`
  (the host directory the box's `/workspace` comes from -- the project
  dir, and under `byre worktree` the worktree -- so the agent can name
  host paths for the files it is editing), `KEY = ""` (switch off an
  inherited entry). Values resolve at launch and are never built into
  the image. Git identity, `TERM`, and `TZ` pass through by default.
  Names starting `BYRE_` are refused here, as in `[env]`; the way to set
  one deliberately is the `run_args` route below.

  Two more sources make a row a **project credential** -- a value this
  config carries itself, encrypted: `KEY = "encrypted:<blob>"` arrives
  as an environment variable, and `KEY = "encrypted-file:<blob>"`
  arrives as a file on a temporary in-memory filesystem, with `KEY`
  holding its path. You never type those rows: `byre credentials set
  KEY` (or source `credential` on the editor's **Env vars** screen)
  writes one. An env-kind value must be NUL-free and at most 64 KiB; a
  file-kind one at most 256 KiB. Setting and recovering credentials,
  step by step:
  the credentials recipe (https://getbyre.com/docs/how-do-i/configure/#use-my-api-key-instead-of-an-agent-login).
- `[credentials]` -- written by `byre credentials`, never by hand
  (except to delete it after a
  forgotten passphrase (https://getbyre.com/docs/how-do-i/recovery/#recover-from-a-forgotten-credentials-passphrase)):
  the `identity` that opens THIS file's encrypted rows (a key wrapped
  under your passphrase) and the cleartext `recipient` new values are
  encrypted to. The block belongs to its own file and never merges
  through the cascade, so a project config can never open a layer's
  rows. `byre credentials rekey` changes the passphrase and leaves every
  stored value byte-identical. Delivery is **blocking**: byre asks for
  one passphrase per config file that contributes a credential, the
  furthest parent first, and any failure to unlock or decrypt stops the
  launch, naming the file, the row, and the remedy. `byre develop
  --credentials=skip` launches deliberately without them;
  `--credentials=stdin` reads passphrases from stdin, one per line.
- `egress` -- hosts the firewall lets the box reach, `"host[:port]"`
  (the port defaults to 443); `"!host[:port]"` closes one, even one a
  skill declared. Only takes effect with a firewall skill enabled.
- `egress_offered` -- hosts suggested but closed; nothing opens until
  you open one in `byre config`, which writes it into `egress`.

### Build (built into the image)

- `apt` -- Debian packages to install.
- `[env]` -- literal env vars. **Built into the image**: `docker
  history` shows them and they outlive `byre reset`, so they're for
  configuration, never secrets -- use `[env_from_host]` (a host value or
  a project credential) for those. Names starting `BYRE_` are refused
  here and in `[env_from_host]`, because they control byre's own launch
  machinery; to set one deliberately use `run_args = ["-e",
  "BYRE_X=..."]`, which `byre status` shows verbatim while qualifying
  the claims it affects.
- `[files]` -- copies a project file into the build, so a
  `dockerfile_post` line can use it. Nothing of your project is in the
  build otherwise, so this is what makes the standard
  dependency-caching pattern possible:

  ```toml
  files = { "requirements.txt" = "/tmp/requirements.txt" }
  dockerfile_post = ["RUN pip install -r /tmp/requirements.txt"]
  ```

  The install then happens once per build and is cached in the image,
  rather than at every launch. Files are copied in the project block,
  after `dockerfile_pre` and before `dockerfile_post` -- so a
  `dockerfile_post` `RUN` can read them and a `dockerfile_pre` one
  cannot. Sources must be inside the project: absolute paths, `..`, and
  links out of the project are refused. The destination is an absolute
  path in the image, and what lands there is read-only. It is NOT a way
  to pull in a file from outside the repo -- that is a mount, or a
  seeded volume. A destination under `/workspace` is hidden by the
  project mount at runtime, and one under a state volume's mountpoint
  (like `~/.claude`) by the volume.
- `dockerfile_pre` / `dockerfile_post` -- your own Dockerfile lines.
  `dockerfile_pre` lines come straight after `FROM`, before byre's core
  block and the skills; `dockerfile_post` lines come last, after the
  packages, skills and `[files]` -- the place for project setup that
  should happen once per build rather than at every launch.

### Runtime

- `[[volumes]]` -- named volumes: `name`, `role` (`"cache"` or
  `"state"`), `target`, optional `scope = "machine"` (one volume per
  user per machine, shared by every project that declares it; the
  default is per project), optional `seed` for state volumes (a `host`
  path, or `literal` text plus a `path` inside the volume; not for
  machine scope) -- copied into a fresh state volume exactly once,
  never a live link. On the engine the names are readable:
  `byre-<project-id>-<name>` for project scope,
  `byre-machine-u<uid>-<name>` for machine scope -- per *user*
  deliberately, so two users on a shared machine never share state by
  accident. Optional `sharing = "exclusive"` declares the volume
  single-writer: worktree boxes of one project run at the same time and
  mount the same volumes, so `byre develop` refuses to start a second
  box that would mount it while another holds it (exit `3`). The
  default is `"shared"`. Exclusive is for project scope only -- byre can
  only see this project's boxes. See
  Volumes & state (https://getbyre.com/docs/volumes-and-state/) for how volumes behave.
- `seed_prefs` -- copy the agent's preference files (theme, keybindings
  -- never a login) from your machine into a fresh agent volume, once.
  Three states, not two (inherit, on, off), so a layer that turns it on
  can be turned back off further down.
- `run_args` -- extra `docker run` flags, added after byre's own, so
  yours win -- except the labels byre identifies its boxes by, which it
  always adds last. Cap resources (`--cpus`, `--memory`), change
  networking -- anything the engine accepts. byre never interprets
  them; `byre status` qualifies the claims they could affect.
  User-changing flags (`--user`, `--userns`) break the way byre makes
  files land owned by you, and aren't supported.

### Agent session wiring

Declarations, not grants -- list them with `byre mcp list`,
`byre claude-skill list` and `byre context list`.

- `[[mcp]]` -- an MCP server: `name`, then either `command` (argv, run
  in the box) or `url` (remote); `env` names the variables it may use
  (names, never values); `headers` values are templates (`${NAME}`)
  filled in at launch; `egress` adds hosts beyond the URL when the
  firewall is on. Delivered to Claude, Codex and OpenCode.
- `[[claude_skills]]` -- a Claude Skill: `name` + `path` to a host
  directory whose root holds `SKILL.md`. (A skill.toml declares `from`
  -- a directory relative to the skill -- instead of `path`; `from` is
  not a config key.) Delivered to Claude.
- `[[context]]` -- standing agent instructions: `name` + inline `text`
  or a host `file` (`~/…` or absolute, read at image build). Given to
  the agent at launch, after skills' instructions (see
  how instructions reach the agent (https://getbyre.com/docs/how-do-i/configure/#give-my-agent-standing-instructions-in-every-box)).

### Host workflow

- `worktree_base` -- where `byre worktree` creates worktrees:
  `"sibling"` or a host path; unset, `byre worktree` refuses and says
  how to set it. It steers a host command rather than the box, so it's
  set in `byre config --global` (under WORKTREES) and the project editor
  leaves it out.

### Onboarding state

Owned by the first-run picker; never a grant.

- `[defaults]` -- how the NEXT first run behaves, never anything a box
  receives. It's removed whole from every resolved config, so nothing
  under it can take effect on a box by accident.
  - `shared_auth` -- the picker's remembered shared-login answer: a
    preference about future *answers*.
  - `skip_questions` -- set up new projects from your stored answers
    without asking. That includes the shared-login answer, which *does*
    grant something (the shared-login skill goes into the new project),
    so this key is your standing consent for that; `byre develop` says
    out loud when it acted on it.

  The template and agent favourites aren't here: they are the plain
  `template` and `agent` keys in `default.config`. They are favourites
  all the same -- byre ignores both in your defaults when resolving a
  project (a project's template and agent come from its own
  `byre.config`, which the picker writes), so they pre-select the
  picker and shape no box.

## Presets: `byre.preset`

A preset is a complete proposed config in `byre.config` format,
conventionally shipped as `byre.preset` in a repo. Cloning gives you a
file, not a prompt: nothing takes effect until you run `byre preset
apply`, which first offers to install any packages it names that you
don't have (each with its own grant summary and confirm), then shows
the composed box's grants with a diff against your current config --
applying replaces the whole file -- and writes the project's config on
your confirm. `byre preset inspect` is the same review without the
write.

## Named layers

A **layer** (`~/.byre/layers/<name>/layer.config`) is a config file any
project or other layer pulls in with `extends`. It carries everything a
config can except `template`, and it's live: edit the layer once and
every extending project picks it up on its next develop. Layers aren't
packages -- no versions, no installing; to share one, send the file.
Every inherited setting is attributed to its layer in `byre config`, and
`byre status` shows the chain. Layer files aren't mounted by
`--self-edit`, so a boxed agent can never edit a file that reaches
other projects. Manage them with `byre layer new / list / validate`.

## Raw-block symmetry

Build side: `base`, `apt`, `[files]`, `[env]`, then
`dockerfile_pre`/`dockerfile_post` for the rest. Runtime side:
`[[mounts]]`, `[[volumes]]`, `[env_from_host]`, then `run_args` for the
rest. There is deliberately no way to replace the whole Dockerfile -- if
you want to own it outright,
leave byre (https://getbyre.com/docs/how-do-i/recovery/#stop-using-byre) with the
Dockerfile it generated.
