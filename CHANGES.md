# Changes

## unreleased

- **Credentials can unlock with an SSH key instead of a typed
  passphrase.** Name an Ed25519 key from your SSH agent for a config
  file -- `byre config` -> Env vars -> the new **Unlock** row, or
  `byre credentials unlock-key set '<public key>'` -- and byre asks the
  agent to sign with it at launch and turns the signature into the
  file's passphrase. It works with 1Password's SSH agent and with an
  agent forwarded over ssh. The passphrase is still the file's one lock:
  `byre credentials unlock-key show` prints it, for saving in a password
  manager and pasting at the prompt where there is no agent. The same
  key gives the same passphrase in every file, so one approval opens all
  of them. Use a key made only for this. `unlock-key unset` stops asking
  the agent and keeps the passphrase; `unlock-key where` lists every
  config file on the machine that names a key; `byre credentials set KEY
  --unlock-key '<public key>'` locks a file's first credential to a key,
  and a key your global config or a layer names is offered there. A
  typed `byre credentials rekey` removes the key. If the agent is
  missing, silent, or refuses, the launch says so in one line and
  prompts as before. A launch with no terminal still stops, unless you
  pass the new `--credentials=ssh-agent`, which takes passphrases only
  from the agent. `--credentials=stdin` and `skip` never contact it.
  `byre credentials list` and `byre status` say how each file unlocks,
  and the preset and restore reviews flag an unlock key appearing,
  changing or vanishing, which `preset apply --yes` refuses.
  `site/content/docs/how-do-i/configure.md`,
  `site/content/docs/security-model.md`.
- **A byre older than this cannot read a config file that names an SSH
  unlock key.** Its launch and credentials commands refuse the file,
  its `byre backup` fails on the project unless `--no-credentials`, and
  it cannot restore a backup of one. Upgrade byre on every machine that opens such a file.
- **`byre status --data` is version 5.** It gains
  `credential_methods` -- how the running box's launch got each file's
  passphrase (`file`, `method` = `passphrase` or `ssh-key`, `key`) --
  and `credential_unlock_notes` -- how each config file with credentials
  says it unlocks today (`file`, `unlock`, `key`, or `error`). Both are
  omitted when empty (StatusDataVersion 4 → 5).

## v1.16.0 — 2026-12-23

- **`byre config` refuses a save that would make the config file
  larger than byre reads (1 MiB).** Pasting or `^e`-loading very long
  `[[context]]` prose or Dockerfile lines used to save a file every
  later byre command refused. Now nothing is written, your edits stay
  on screen, and the message gives the sizes; long context prose can
  move to a file the item names with `file`.
  `site/content/docs/configuration.md`.
- **`^e` in `byre config` edits a copy of the file.** Your `$EDITOR`
  no longer opens the real config file. It edits a copy, and byre
  writes your saved copy to the file when the editor exits -- under the
  same lock as every other byre write to it, and only if nothing else
  changed the file meanwhile (a `byre credentials set` from another
  terminal used to be lost when the editor saved over it). If the file
  did change, nothing is written and your copy is kept; `byre config`
  names every kept copy when it exits. An edit that doesn't parse is no
  longer written to the file: the message says why and `^e` reopens it.
  Opening `^e` and quitting no longer sets up a never-configured
  project. A symlinked config is now always replaced by a plain file on
  an `^e` edit, as on `^s`. `site/content/docs/configuration.md`.
- **`^e` on an env var's value opens your `$EDITOR`.** In Env vars, with
  the Value field of a plain value focused, `^e` hands the value to your
  editor and brings back what you save, for Enter to keep. The field is
  one line: a value with a line break, a tab or another control
  character is refused and the file is kept, its path named. Credential
  values keep byre's own multiline box.
- **Credentials can live in the global config.** `byre config --global`
  -> Env vars now offers the two encrypted kinds and rekey, as a project
  config does, and `byre credentials set|unset|rekey` take `--global`.
  Every project on the machine receives a global credential unless it
  sets the key to `""`, and every launch on the machine then asks for
  the global config's passphrase. `--global` with `--layer` is a usage
  error. Repair messages that name a credentials command now add the
  flag for the file the row is in. Every byre writer of
  `~/.byre/default.config` now takes a lock (`~/.byre/default.lock`).
  `site/content/docs/how-do-i/configure.md`,
  `site/content/docs/security-model.md`.
- **The editor refuses a credential write over a file that changed.**
  Setting a credential or rotating the passphrase in `byre config`
  (project, layer or global) now stops if another command changed the
  file since the editor last read it, and says to quit and reopen. It
  used to write, and the editor's next save could then remove the other
  command's change.

- **The Dockerfile before/after screens open in your `$EDITOR`.**
  `^e` on either one hands what's there to your editor and brings back
  what you save; `^s` keeps it, Esc throws it away. Every screen where
  `^e` opens your editor now says so the same way, `^e $EDITOR` in its
  help line -- the standing-instructions editor gains it. If your
  editor exits with an error, or byre cannot read back what it saved,
  nothing comes back to the screen and the file is kept, its path named
  there and again when `byre config` exits; standing-instructions prose
  now does the same, where it used to delete the file.
  `site/content/docs/configuration.md`.
- **Edited Dockerfile lines are saved as written.** The editor used to
  drop blank lines and leading spaces from a `dockerfile_pre` /
  `dockerfile_post` you changed, which rewrote the body of a
  `RUN <<EOF` heredoc. It now keeps them, trimming only blank lines
  around the block. `run_args` is still one trimmed flag per line.

## v1.15.0 — 2026-11-26

- **Shared logins can be deleted or cleared from `byre config
  --global`.** Enter on a machine-wide volume (a shared agent login)
  under Volumes now offers **Delete** and **Clear**, and the global
  editor gets the Volume data section listing every machine volume on
  disk. Delete refuses only while a box is using that volume, and names
  those boxes; it no longer refuses over every byre box on the machine.
  Clear empties the volume in place, so it works while boxes are
  running: the way to force a fresh shared login. An agent already
  running can write back the login it holds, so after a Clear exit the
  boxes still using it and start them again with `byre develop`, as
  the editor's note says. The same two actions
  are on every volume row in a project's editor; on the Volume data
  screen `d` deletes and `c` now clears (it used to delete).
  `site/content/docs/volumes-and-state.md`.
- **Remote deliver apps no longer share one Dock icon.** A labeled
  install (`ssh://` target or `--name`) draws up to two letters or
  digits over its icon, uppercased, from the host or the name;
  `--icon-letters XY` picks them when two clash. Re-run `--install-app`
  to pick them up. The unnamed local app keeps the plain icon unless
  `--icon-letters` is given. Icons are now drawn at every size, the
  letters redrawn rather than shrunk, so they stay crisp at 16-64 px;
  Linux installs write a set of icon-theme sizes (16 to 512 px; the
  desktop scales them for the rest), so the launcher's icon now shows
  in menus that never looked at the old 1024x1024 one.
  `docs/DELIVER.md`.

## v1.14.0 — 2026-11-07

- **Skills can declare what they require.** `requires = ["codex"]` in a
  skill.toml names skills it does not work without. byre refuses a box
  where one is not enabled, and never enables it for you. Older byre
  releases refuse a skill.toml carrying the key. Author contract:
  `docs/SKILLS.md`; ADR 0062.
- **`byre preset apply --yes`: apply a committed preset from a script.**
  For a new-machine bootstrap or a CI job: no terminal needed, the full
  review still prints to stderr, and the confirm is skipped. It refuses an https preset URL, a digest-less
  https `[sources]` row, and any credential row -- pass credentials with
  `env_from_host` instead. ADR 0063.
- **`byre build`: the image without a session.** It builds what `byre
  develop` would and prints the image tag as the one line on stdout,
  creating no container; cookbook: "Build the box without starting a
  session?".
- **A program planted in `~/.local/bin` no longer stands in for byre's
  own helpers at launch.** The launcher, the launch env hooks, the
  agents' launch adapters and codex-shared-auth's reconciler run their
  helpers from the system PATH, and first-run hooks run under `/bin/bash`
  by path. Mechanics: `docs/ARCHITECTURE.md`; why: ADR 0028; what still
  rides the agent's PATH: the security-model page.
- **A box with no terminal no longer stalls ten minutes on a login.** The
  codex, grok and opencode login hooks (and grok-shared-auth's
  shared-store login) skip the login when stdin is not a terminal and
  print the remedy instead of sitting out the 600 s bound. Each agent's
  remedy: `docs/AGENT-CREDENTIAL-MECHANICS.md`, "Login hooks with nobody
  to answer".
- **Claude with an env credential skips its first-run wizard.** A box given
  `CLAUDE_CODE_OAUTH_TOKEN`, `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN`
  by env still stopped in Claude's setup wizard, login step included, on a
  fresh project. The claude skill now marks onboarding complete on a fresh
  config dir when one of those is set, as claude-shared-auth already did
  for its shared token. Neither ever writes through a symlink at
  `.claude.json` any more.
- **The default base is now Debian 13 (`debian:trixie`).** A project with
  no `base` key built on `debian:bookworm`, which has left Debian's security
  team for volunteer LTS. Such projects rebuild from cold once, on the next
  `byre develop`; `byre status` shows the pending `~ Base` line beforehand
  where the box's launch record is recent enough to hold its base. The
  go, node and python templates move to `golang:1.27-trixie`,
  `node:26-trixie` and `python:3.13-trixie` -- a new Go, Node and Python
  as well as a new Debian, so project code can notice. To stay where you
  were, set the base in `byre config` (Base image row) or in the config.
  A project with no `base` key pins `base = "debian:bookworm"`. A project
  on a template pins that template's previous tag (`golang:1.26-bookworm`,
  `node:22-bookworm`, `python:3.12-bookworm`), or the `-trixie` variant of
  the same language line to take the new Debian and keep the language.
  ADR 0060 has the rule for future bumps.
- **The gemini skill keeps a Node the base already has.** It installed
  Node 22 over whatever was there, so on the node template it replaced
  Node 26 with 22. A base with Node 20 or newer AND npm now keeps its own;
  gemini still brings Node 22 where there is none, an older one, or one
  without npm (Debian's own `nodejs` package).
- **`byre rebuild` now pulls the base image too.** It rebuilt with the
  cache off but on the base already in Docker's local store, so it re-ran
  every install step without fetching a republished tag. It now passes
  `--pull=true` as well as `--no-cache`, so a republished base -- a security
  rebuild of `debian:trixie`, a new `node:26` point release -- actually
  reaches the box. An ordinary `byre develop` still builds on the local
  copy.

## v1.13.0 — 2026-10-22

- **A failed agent install can no longer be cached as a success.** The
  claude, codex, grok and opencode skills installed their CLI with
  `curl ... | bash`. When the download host refused the fetch (a 429 while
  Anthropic's download quota was exhausted), the shell ran an empty script
  and exited 0, so Docker kept a layer with no binary in it; every later
  `byre develop` reused that layer and failed one step on, until a
  `byre rebuild`. Agent skills now install through `byre-fetch-run`, a
  helper in every image that downloads the installer with bounded retries,
  refuses anything that is not a script (the host can answer 200 with an
  error page or an empty body), and only then runs it. A failed fetch fails
  the build loudly and the next `byre develop` simply tries again. Every
  box rebuilds once for the new helper; a box already stuck on a cached
  empty layer is fixed by that rebuild, no `--no-cache` needed. The inttest
  runner recipes carry the same guard for their Docker install.
- **Ctrl-C during `byre restore` no longer reports a helper container that
  is already gone.** A helper removes itself when it ends, so byre's own
  removal can lose that race and fail. Only a container still there
  afterwards is named, with the command that removes it.
- **Ctrl-C right after answering `y` at the restore review says what it
  left.** Restore has enrolled the project by then, so the new project
  directory and the project's store stay. Instead of "nothing written" it
  names both paths and ends "restore cancelled; no config written and no
  volume created". Running the same restore again carries on.
- **`byre status` finds a running box after you switch engines.** With a
  box running on docker and the config then set to `engine = "podman"`,
  status said "not running" while `byre shell` walked straight in. Status
  now looks on every installed engine, the way shell and deliver do, judges
  ownership with the same check, and describes the box shell would enter.
  When that box is on an engine other than the configured one, or the
  configured engine can't be resolved, the Container row names its engine
  (`running on docker (…)`), and `status --data` names the engine holding
  any box it finds as `container.engine` (StatusDataVersion 3 → 4). A
  sibling worktree on the other engine is listed with that engine named,
  and is no longer said to share this one's volumes. An engine it cannot
  reach stays quiet unless this worktree last ran there.
- **Smaller fixes.** `context list`, `mcp list` and `claude-skill list`
  print their delivery line as a sentence instead of a raw struct. A
  credential key bash owns is refused with "choose another key name" when
  there is no row to unset, and `_` is now one of those names. The env
  picker no longer shows a stale argument beside `(no argument)`. Counts
  read "1 entry" / "1 file"; the missing-mount remedy no longer assumes a
  directory; `reset` and `rehome` under `--ignore-<engine>` say which
  engines they found nothing on; and `backup --no-credentials` drops an
  `[env_from_host]` table its deletions left empty.
- **Claude boxes no longer share a baked-in machine ID.** The Claude
  installer writes a `~/.claude.json` holding a machine ID, and every box
  built from the image carried that same file. In a byre box Claude keeps
  its state elsewhere and leaves that file unchanged, so the image now drops
  it. Boxes using the Claude agent rebuild once.
- **Line breaks pasted into the credential editor become LF.** Terminals
  send pasted line breaks as CR, so a key pasted at `^e` was stored without
  a single LF and ssh-keygen rejected it. The editor now turns pasted CR
  and CRLF into LF by default, says in rainbow that it changed your line
  breaks (until you have used `^t` on the draft), and explains why; one
  line under the marker legend shows both modes with the active one
  highlighted, LF marked recommended. `^t` switches the draft between LF
  and exactly what was pasted, both ways: a draft already full of `␍`
  markers is fixed without pasting again, and `^t` again restores the
  pasted line breaks exactly. While the draft holds CRs, the editor and
  the form warn in rainbow with their count. A
  paste carries no line break after its last line, and OpenSSH rejects a
  key whose `-----END ...-----` line has none, so the editor (and the
  form, before you save) warns in rainbow when the draft ends that way:
  press Enter at the end. It warns only; the draft is never changed for
  you. At its minimum size the editor keeps a long error and every control
  fully on screen. `byre credentials set` is unchanged:
  piped file values are stored byte for byte, and env values drop one
  trailing newline.

## v1.12.0 — 2026-10-03

- **`byre backup` writes one file holding a project's config and its state
  volumes, and `byre restore` makes a fresh project from it.** Move a box to
  another machine, or keep a copy of one: the agent's login, memory and
  history, your encrypted credential rows and the project's config all
  travel. `byre backup` previews what it will carry -- and names everything
  it leaves behind, with the reason: a cache volume, a `--no-volume` you
  asked for, a machine-wide login that never travels, a volume living on
  another installed engine. It needs the project completely still, so stop
  any running box first; it refuses rather than stopping one for you. The
  default file is `<folder>-<date>.byre-backup.tar.gz` in the current
  directory (`--output` puts it elsewhere), mode 0600, and an existing file
  at that path is never overwritten. `--no-credentials` drops the encrypted
  rows and the `[credentials]` block from the config copy that travels; with
  them included they stay encrypted end to end, and the first `byre develop`
  on the far side asks for the source config's passphrase (`byre credentials
  rekey` rotates it afterwards).

- **`--ignore-docker` / `--ignore-podman` on `backup`, `reset`, `forget` and
  `rehome`.** These four check every installed engine -- your project's
  volumes can live in one your config no longer names -- so an engine they
  cannot reach used to stop them with the engine's own error and nothing else.
  Now the refusal names the way past it ("start podman, or run with
  --ignore-podman"), and the flag skips that engine entirely: nothing there is
  queried, and the output says what that cost -- volumes not in the backup,
  not removed by `reset`/`forget` (and still orphaned under the project's
  prefix once `forget` removes the store), not migrated by `rehome`. `byre
  backup` cannot ignore the engine it reads, and an engine byre declined to
  RUN still refuses whatever the flags say.

- **`byre restore <file>` writes the config and pours the volumes, after a
  review.** It extends `byre preset apply`: the same grant review, plus what
  this machine must satisfy (mount hosts, context files, `[files]` sources,
  Claude Skill paths, seed sources, `engine`, `worktree_base`), what the
  source machine saw, and every volume in play -- restored, already here
  and kept, or left to the first develop.
  It offers to install a skill or template the config names where the file
  carries an install hint, and stops naming the install command where it
  does not: restore never proceeds with a package whose grants it could not
  show you. It builds nothing, so `byre develop` is the next step. Restore
  needs a terminal and a fresh checkout -- it refuses a project that already
  has a config, and refuses to run from a linked worktree. The directory it
  restores into must be an empty one or the clean root of a git checkout, so
  that a `byre restore <file>` typed in the wrong place cannot turn your home
  directory into a byre project; `--allow-nonempty` restores there anyway and
  says so in the review and the summary.

- **`byre develop` names every missing mount host before it builds.** A
  config whose `[[mounts]]` point at host paths this machine does not have --
  the normal state of a config that has just arrived from another machine --
  used to build the image and then fail deep in the launch with the engine's
  own error naming ONE of them. Now develop checks every enabled mount first
  and refuses with the whole list, and the remedy: create the directory,
  disable the mount in `byre config` (Mounts), or remove it. Under Docker
  Desktop it warns instead and lets the engine decide, because a bind resolves
  inside Desktop's VM where a path the host cannot see may still be served.
  A socket a skill mounts -- `docker-host`'s Docker socket, say -- is not on
  the list anywhere: it comes and goes with its daemon, so develop launches
  over a missing one and the engine decides, with a warning everywhere but
  Docker Desktop.

- **The workspace, the image, layers, skills and templates are not in the
  file.** Git carries your code; the image bakes this machine's user id and
  is rebuilt on the other side; layers are plain files you copy across
  yourself; packages are installed. The backup names every one of them so
  nothing is a surprise at restore. A backup is not an archive format for
  other tools: it is byre's own, and repacking it makes it unreadable.

- **First-run hooks now see your `byre credentials` values.** The box
  used to export them only after every hook had run, so a login hook
  asked for a key you had already given byre, and byre's own
  "credentials: delivered." line landed on its prompt. Both now happen
  before any hook starts (a hook that prompts the instant it starts can
  still share that first line), and a launch whose credentials never
  arrive fails before any hook runs. Credentials still beat a skill's
  env hook that sets the same variable.

- **A credential named after one of the box launcher's own variables no
  longer breaks the launch.** One named `cred_lineno` or `cred_key` used
  to stop the launch with part of the secret in a shell error, or reach
  the agent rewritten; one named `FIRSTRUN_DIR`, `hook` or `CMD` reached
  hooks and the agent as the launcher's own value instead of yours. The
  launcher now keeps its state under byre's reserved `BYRE_` names,
  which a credential cannot use, so every other name is simply yours.

- **Credential names bash itself owns are refused, with the remedy.**
  `byre credentials set`, the config editor and `byre develop` turn down
  a credential named `SECONDS`, `UID`, `SHLVL`, `PROMPT_COMMAND`, the
  `PS0`-`PS4` prompts, anything starting `BASH_`, `COMP_` or `READLINE_`
  (`BASHFUL_KEY` is still yours) or any other name bash owns, and say to
  rename the row: bash would not hand the value to the agent as you set
  it -- it would treat it as a number, keep it read-only, rewrite it in
  every shell it starts, print it as a prompt or RUN it -- and some of
  them launched the box with only part of your set. A box refuses one
  that arrives anyway -- naming the manifest line, never the value -- as
  it now also does for a credential that does not survive the export
  byte-for-byte, or whose value it cannot read. `IFS`, `PATH` and `HOME`
  stay yours to use.

- **Shared auth: a failed promotion or link now keeps the per-project
  login.** `opencode-shared-auth`, `gemini-shared-auth` and
  `codex-shared-auth` link a box's login into the machine-wide identity
  volume, and a failure partway -- a full or read-only volume, a link
  that could not be made -- used to leave no credential at all. Two
  boxes promoting a login at the same moment no longer overwrite each
  other (exactly one becomes the shared login; two fresh logins racing
  through the link are still not serialized). A symlink planted at the
  shared path or on the way to it is refused rather than followed, and a
  FIFO or directory where a login belongs is left alone and named -- at
  `~/.gemini/settings.json` one used to hang the launch.

- **`env_from_host` can pass the host directory your box's `/workspace`
  comes from.** `HOST_CWD = "cwd:"` hands the box that path -- your
  project directory, or the worktree for a `byre worktree` box -- so the
  agent can name a file the way you see it on the host instead of as
  `/workspace/...`. It takes no argument, like `tz:`, and `byre config`
  -> Env vars offers it in the source picker. The value resolves at
  launch like every other passthrough, and the row is a grant: status
  attributes it and the exposure tally counts it.

Known issues in this release:

- Pressing Ctrl-C during `byre restore` can report a helper container
  that "could not be removed" and say backup, reset and forget will refuse
  until it is gone, when the container has in fact already removed
  itself. Check with `docker ps -a --filter label=byre.helper` (or
  `podman ps -a ...`); if it lists nothing, there is nothing to do.
- Pressing Ctrl-C immediately after answering `y` at the restore review
  can leave the new project directory and a partial project record behind
  while saying "nothing written". Running the same restore again works.
- In a worktree, `byre status` can show its own running box as not running
  after the config's `engine` is switched while that box runs. `byre
  shell` and `byre deliver` still find it.
- Refusing a credential name bash owns tells you to `byre credentials
  unset` it first even when no such row exists yet; just choose another
  name.

## v1.11.0 — 2026-09-13

- **Builds require Go 1.27.1 or newer.** CI and release builds use the
  patched toolchain declared in `go.mod`; the site build follows it too.

- **Credentials have an explicit multiline editor.** The Env screen refuses
  pasted newlines in its masked single-line field instead of flattening them.
  Enter no longer saves the credential value form. `^e` opens an in-memory
  editor after a visible-secret warning; its `^s` returns a hidden, unsaved draft, and the
  form's `^s` encrypts and saves it. Tabs and trailing newlines are preserved.
  Blue whitespace guides show line breaks and tab spacing without changing bytes.
  Stored credentials are never loaded into the editor.
  A file's first credential still needs passphrase confirmation to complete
  the requested save.

## v1.10.0 — 2026-09-05

- **A Dock-icon drop on the deliver app no longer declines docker and
  podman.** Finder launches the applet from the filesystem root, and
  deliver's cwd fallback then named `/` as the box-writable root, so every
  binary on the machine fell "inside" it. `/` is never a directory a box
  writes and is dropped from the roots. The one residual, recorded in
  ADR 0047 and on the security-model page: a project deliberately rooted
  at `/` loses project-tree coverage of the shadow check (the store root
  still declines).

- **The Env screen's "— from skills —" heading tells the truth.** The
  `env_from_host` block rendered after the skill block, so a credential
  passthrough set in this file, and byre's own shipped defaults, read as
  skill payload. Passthrough rows now sit above the skill rows.

- **The config editor's Template, Agent and Engine pickers follow a
  mid-session change of Extends or Template.** Their inherit rows were
  computed once at open, so after picking a layer that sets an agent the
  Agent picker still offered a bare `none` with nothing to be told apart
  from; choosing it wrote no key, and the next develop handed the box the
  layer's agent despite the explicit no. The pickers now rebuild from the
  live selection. A `none`/`auto` you rest a picker on is written
  explicitly (as onboarding always did), so it beats a layer added later;
  choosing the inherit row withdraws it. A lower layer's own off-switch
  shows as `(inherit: none)` rather than reading as nothing below, and the
  editor's inherited view now folds byre's core layer and the extends
  chain from the moment it opens.

- **default.config's `template` and `agent` no longer show as inherited
  in a project's editor.** They are the first-run picker's favourites and
  resolution has always stripped them; the editor folded the raw file and
  could paint an `(inherit: claude)` row for an agent no develop would
  deliver. Both folds now go through one strip, and the global editor's
  DEFAULTS label no longer calls them "real config, not just prefill" --
  the opposite of what its own FAVOURITES header says.

- **A body key written under `[package]` makes a local package INVALID,
  naming the key and the move.** TOML gives a bare key to the most recent
  table header, so `files = {...}` below `[package]` was `package.files`,
  stripped with the package tree before the strict parse ever saw it: the
  contribution vanished silently while `skill validate` said ok. Local
  ingest now refuses it (`move it above [package], or under the table it
  belongs to`); installed and bundled packages stay lenient. byre's own
  writers were bitten: the `template init` scaffold put `base` below the
  header (every scaffolded template was built from the default base), and
  `fork` prepended the header to the body (forked bundled templates lost
  `base`/`egress_offered`, forked shared-auth companions lost
  `companion_for`). `pack`, `fork`, `init` and the bundled mirror now
  place the header below the leading bare keys. An existing scaffolded or
  forked local dir may list INVALID with the remedy; the fix is the move
  it names.

- **`byre develop` says which `env_from_host` rows resolved empty.**
  One warning per source, keys grouped; the git identity rows name the
  remedy (`git config --global user.name "..."`) and the consequence
  (commits in the box fail until it is set). Status already carried the
  outcome, but the first symptom used to be a failed commit mid-session.
  Legibility only; the launch proceeds.

- **Host-side path handling: two agent-reachable wedges and the audit's
  blind spots closed.** A git hook, pager or credential helper inheriting
  the exit-report probe's stdout could hold `develop` past its deadline;
  the probe (and the clipboard reader) now kills the whole process group
  and closes the pipe a beat after the deadline. `filepath.EvalSymlinks`
  and `Walk` joined the plain-`os` conformance watch (fourteen resolves
  and one walk had gone unaudited; the Claude Skills directory walk now
  runs through a no-follow root, and a top-level symlink there is refused
  by name with the remedy). Containment judgments that resolved a path
  twice now judge the one pathname they return.

- **Smaller:** the codex login hook's TERM→KILL grace is
  `BYRE_CODEX_REAP_GRACE` (default unchanged, one second); the
  `go-isatty` dependency is gone (`x/term` already provided the call).

## v1.9.0 — 2026-08-25

- **`byre deliver --install-app` now installs remote (`ssh://`) and named
  (`--name`) drag targets.** Several can coexist — a remote install is
  named for its target (or `--name`), with a distinct icon, and
  `--remote-byre` is baked into the launcher when the remote binary isn't
  on ssh's PATH. Unnamed local stays the singleton. Every named artifact
  carries an identity token, so two labels that sanitize to the same
  filename refuse rather than overwrite each other; regeneration headers
  carry the exact re-run invocation.

- **Remote-target parsing is stricter and round-trip-safe.** A
  colon-bearing host must be a real (bracketed) IPv6 literal — zoned
  literals like `ssh://[fe80::1%25en0]` now work — and `--install-app`
  refuses values (control characters, XML noncharacters, invalid UTF-8)
  that no generated launcher grammar can carry.

## v1.8.0 — 2026-08-24

- **Legacy config spellings now warn, everywhere byre speaks.** ADR 0049's
  retirement policy gained a warning channel: a cascade file carrying a
  legacy spelling (today: the top-level `shared_auth` home, and the
  array-shaped value below) gets a warning naming the file and the fix —
  on `byre develop`, on `byre status`, in the config editor's shared-auth
  row, and in `status --data` as a structured `warnings` array
  (StatusDataVersion 2 → 3). The config keeps working as written;
  removal of a warned spelling is a later, separate release.

- **A repo preset named `byre.config` is no longer applied.** The legacy
  preset name (renamed to `byre.preset` in v0.2.0) is now refused wherever
  it appears — conventional discovery, an explicit `preset apply` path or
  URI argument, and the passive status/develop note — always with the
  remedy: rename the file to `byre.preset`. Detection is permanent, so an
  old repo shipping the retired name fails loudly instead of silently
  doing nothing.

- **The archive-legacy machinery is gone.** `byre skill archive-legacy`,
  the store-setup "legacy materialized package" notice, and the catalog's
  dedicated LEGACY provenance were recovery UX for stores predating the
  packages redesign (v0.2.0). A local dir wearing a protected (bundled or
  retired) name is still never loaded — that protection is permanent —
  and now lists as an ordinary INVALID row with the remedy: rename or
  remove the directory (`skills.legacy/`/`templates.legacy/` parking by
  hand still works, byre just no longer does it for you).

- **The legacy array-shaped `shared_auth` value is no longer written, and
  saves clean it out.** `shared_auth = ["claude"]` ("yes, but no companion
  package recorded") was half an answer: it prefilled the Yes and did
  nothing under `skip_questions`. byre now stores only complete answers
  (agent → companion pick); a yes with no companion records nothing, and
  any save of a file still carrying yes-only entries drops them — answer
  the shared-auth question again (`byre config --global`, or your next
  onboard) to re-record. Existing arrays still parse and still prefill
  until then. (ADR 0049 amendment, 2026-08-23.)

- **`byre develop --agent <name>` (`-a`) runs a one-off session with a
  different agent.** On a configured project the flag overrides the
  `agent` key for that run exactly as if the config said so — the
  agent's skill is enabled for the run even when it isn't in the config
  (installed packages only), and nothing is written: the next plain
  develop is back on the config. Shared-auth companions never ride an
  override. The launch record now carries the agent (and whether it was
  an override), and `byre status` reports the running box's agent with
  an override or config-drift qualifier; `status --data` mirrors it as
  `agent_note`. `byre worktree -a <name>` forwards the flag to the new
  worktree's session (a never-developed repo refuses it rather than
  letting onboarding configure the whole repo from it). `--template`/`--shared-auth` remain first-run-only.
  (ADR 0058.)

## v1.7.0 — 2026-08-14

- **Several configuration and package-store edge cases now fail or render
  correctly.** The config editor accepts egress closures such as `!host`,
  preserves an inherited mount's read/write mode when disabling it, and no
  longer counts disabled mounts as effective grants. MCP URLs refuse ports
  outside 1–65535 during validation; shared-auth preference changes compare
  their actual agent keys before deciding nothing changed; and package
  snapshots fail closed when a non-directory occupies the expected digest
  path.

- **Path-shaped terminal pastes require confirmation before byre opens host
  files.** The no-argument deliver beat names every inferred drag path and
  asks first; if clipboard comparison fails it treats the paste as literal
  text instead. Container control replies are now bounded while captured, so
  a box cannot grow host memory without limit through a forged reply.

- **Destructive project-state actions now refuse while another setup operation
  is in progress.** `byre reset`, `byre forget`, and the config editor's volume
  Clear tell you to wait and retry instead of queueing behind a build or
  migration and then deleting its result. Conversely, setup writers that lose
  the lock race to `forget` detect the cleared project record and abort rather
  than silently recreating it; a worktree already created in that race stays
  usable, but its automatic session is cancelled.

- **A project can now carry its own credentials, encrypted, in its config
  files.** An `env_from_host` row whose value is `encrypted:` (arrives as an
  environment variable) or `encrypted-file:` (arrives as a file on the box's
  session tmpfs, its path in the variable) holds an age ciphertext; a
  file-local `[credentials]` block holds the identity that opens THAT file's
  rows, wrapped under a passphrase, beside the cleartext recipient new values
  encrypt to. Nothing merges across files: a project's identity can never
  open a layer's row. `byre credentials set|unset|rekey|list` writes and
  reads them (`set --layer NAME` targets a layer; the first `set` mints the
  identity; setting an inherited value names the file it writes to and the
  projects that share it before the value is accepted); the Env screen in
  `byre config` authors the same rows through the same write path, masked,
  with the per-file passphrase asked once. Resolution is the ordinary cascade
  merge — a nearer `KEY = ""` disables, an `[env]` literal still wins — so
  there is no second set of precedence rules to learn.

  Launching is **fail-closed**: `byre develop` prints what it is about to
  unlock, asks once per contributing file (a reused passphrase is entered
  once, root-most first, three attempts), decrypts under the setup lock, and
  streams the values into the box over container stdin onto a per-session
  tmpfs — never `-e`, never an image layer or volume. A declared credential
  that cannot be delivered stops the launch naming the file, the row and the
  remedy, and the box's own launcher will not start the agent without the
  values it was promised. `--credentials=ask|skip|stdin` chooses how the
  passphrases arrive; `skip` is the one deliberate way to launch without
  them, and it says so on screen and in the launch record. The record carries
  keys and outcomes, never values.

  `byre preset apply`'s review annotates credential changes at ⚠ weight: a
  changed row where either side is a credential ("if you didn't rotate this
  credential, reject"), a row that appeared or vanished, and any change to a
  file's `[credentials]` identity or recipient — which is otherwise invisible.
  Ciphertext elides to its scheme everywhere it is shown, and values are
  never rendered.

- **The already-running refusal now tells you how to get back in — or how to
  clear a dead marker.** Its first remedy is the re-attach command with the
  detach keys pinned (`docker attach --detach-keys=ctrl-p,ctrl-q <id>`), so
  returning to a live session stops being special knowledge. And when the
  match is on another engine (found via `ps -a`, so it can be a stopped
  container where attach/shell/stop all fail), the refusal appends the
  removal remedy that always clears it: `<engine> rm <id>`.

- **Config editor: inherit choices simplified.** Template/agent/engine
  inherit rows now sit last in each picker and read `(inherit: value)`;
  seed preferences order their answers on, off, inherit. What gets written
  to the config is unchanged.

- **Codex shared login no longer restores a revoked credential after
  re-authentication.** Codex 0.146 clears and revokes existing auth before
  every OAuth login, unlinking byre's shared-auth symlink and saving the new
  live credential as a regular per-box file. The old startup heal discarded
  that file and re-linked the revoked shared bytes. Shared auth now reconciles
  under a machine-volume lock, validates both candidates, chooses the newer
  login by refresh time (mtime fallback), publishes it atomically, and restores
  the symlink. Missing local auth never deletes shared auth, and byre-managed
  device login publishes its replacement immediately. At cold start, byre now
  asks Codex to refresh ChatGPT credentials only when they are close to expiry
  — a deliberately narrower rule than Codex's own proactive refresh; a
  confirmed unavailable account starts device login,
  while network and protocol ambiguity preserve the credential and launch with
  a warning. Shared login detaches only the box-local symlink first, preventing
  Codex's implicit pre-login logout from revoking the machine-wide credential.

## v1.6.0 — 2026-07-30

- **The baked `dev` user now has a proper `/etc/shadow` record.** The
  core block wrote `dev:x:...` to /etc/passwd -- an explicit pointer to
  a shadow record it never created -- so anything PAM-flavored (sudo's
  account phase under some configs, `su`, cron, sshd from skills)
  refused the user. The core block now writes `dev:*::0:99999:7:::`
  itself (`*` locks password auth; no password ever authenticates), and
  the pre-existing-dev scrub covers /etc/shadow and /etc/gshadow
  alongside passwd and group -- previously a base image shipping its
  own `dev` left those lines orphaned, where they (and any real
  password hash in them) would attach to the user and group byre
  creates.

- **Publishing a skill from a fresh machine now has a supported path.**
  The round trip back from a distribution repo used to dead-end: the
  catalog knew your id only as *installed*, `pack` pointed at `fork`
  (the wrong tool -- new id, old payload), and the symlink escape hatch
  was silently skipped by the store walk. Now: `byre skill adopt <dir>`
  (and `byre template adopt`) makes a checkout the local source for the
  id it declares; a symlinked
  package dir loads like a real one; a local package shadows your own
  installed copy with the label saying so (`local (shadows installed
  v1.4.0)`) instead of dying as a duplicate-id conflict; and
  `pack -o skill.toml` writes after all reads, so packing onto the
  manifest inside the linked dir no longer truncates it first.

- **Two skills installing different bytes to the same image path now
  refuse the build.** Cross-skill destination collisions used to
  resolve by build order, last writer wins, silently -- so a lib one
  skill shipped could be replaced by another skill's older copy and the
  loser failed inscrutably at runtime. Byte-identical copies (the
  deliberate each-works-alone pattern) still compose; divergence
  refuses the develop naming both skills, the path, and what differed.
  Staged file modes are normalized git-style (0644, or 0755 for an
  executable source), so the authoring host's umask neither leaks into
  the image nor counts as divergence -- a working-tree checkout's 0664
  copy composes with an installed snapshot's 0644 one, and only a real
  exec-bit difference refuses.

## v1.5.0 — 2026-07-29

- **A firstrun hook that fails now says so.** Skill setup scripts
  (`/etc/byre/firstrun.d/`) run at every launch, and one that failed
  vanished silently -- the box still started, subtly wrong, with nothing
  on the screen to say why. The launcher now prints one line naming the
  hook and its exit status, and keeps launching: one skill's broken
  setup should cost you a warning, not your box.

- **Valid manifests stopped being rejected for their spelling.** byre
  judged a package's `[package]` table with hand-rolled text scanning,
  and valid TOML the scanner didn't expect -- `["package"]`,
  `[package] # a comment`, `package.id = "..."`, an inline
  `package = {...}`, a multiline array above the first table -- was
  misread: manifests falsely rejected, an empty `["package"]` reported
  as no package at all, re-packs of quoted spellings accreting duplicate
  generated comments. All structural judgment now rides the TOML parser
  itself. If your skill.toml was valid TOML, it now parses; nothing that
  parsed before stopped parsing. (A manifest that does not parse at all
  now always says so, instead of sometimes being treated as
  package-less.)

- **`byre skill fork` refuses a source it cannot rewrite.** Forking
  rewrites the source's `[package]` header into the fork's identity; a
  source whose primary would not parse used to ship the fork with the
  old table still inside. It now refuses with the reason instead of
  publishing a broken fork.

- **A volume can now say it must not have two writers.** Worktrees of one
  project are designed to run at the same time, and they mount the same
  named volumes -- that is the point for a cache and for an agent's state
  directory. It is not the point for a single-writer database, and until
  now nothing in the `[[volumes]]` grammar could say so: `scope` chose
  WHICH boxes see a volume, and nothing chose how many may hold it at once.

  `sharing = "exclusive"` declares single-writer data. `byre develop` then
  reads the **launch records** of your project's live boxes -- what they
  actually mounted, not what your config says today -- and refuses to start
  (exit `3`, the same code a live session gets) rather than mount a volume
  one of them is holding. It names the volume, the worktree holding it, and
  how to stop that box. This one BLOCKS on purpose: byre degrades rather
  than blocks over its own bookkeeping, but this is your data's contract,
  and a corrupted volume is not something a later disclosure undoes.

  It refuses just as firmly where it cannot establish that nobody is
  holding it: a sibling started by an older byre (no record), a record
  that is missing, unreadable, or does not match its own address, a box
  whose labels the engine would not answer for, an engine byre cannot
  reach or will not run. Each says which. A wrong refusal costs you one
  command; a wrong launch costs the volume.

  The default, `sharing = "shared"`, is exactly what every byre volume has
  always been -- nothing byre ships declares otherwise, and the check does
  not even run unless something in your config does. The volumes editor
  gains a **Sharing** picker beside Role, `byre status` marks an exclusive
  volume in its row and qualifies the Worktrees line (that qualifier speaks
  for the NEXT develop, so it follows your current config even while the
  rows above describe a running box), and the combination with
  `scope = "machine"` is refused: byre can see this project's boxes, not
  your other projects'. `byre status --data` carries `sharing` on every
  volume -- always spelled out, like `scope` -- folded into document
  version 2 rather than bumping it, since no release has published 2.
  (ADR 0054)

- **`byre status` now describes the box that is RUNNING, not the one your
  config would launch next.** Until now status resolved the config as it is
  right now and rendered that beside a live container: delete a
  `~/secrets` mount from your config and status showed a mount list with no
  `/secrets` row in it, directly above `Container: running` on a box that
  was still holding the secrets. Nothing about a launch survived it --
  container labels carried identity only.

  Every container byre creates now carries a **launch record**: what byre
  told the engine (binds, ports, volumes, env KEYS -- never values --
  network posture and resolved egress, the image tag AND its digest, the
  base, `run_args` verbatim, and the skill identities), written under the
  setup lock at create to `~/.byre/projects/<id>/launches/<sha256>.toml`
  and pointed at by a `byre.launch=<sha256>` container label. The image
  digest is the quiet win: `byre rebuild` moves the tag, and only the
  digest pins what the running box was BUILT from.

  With a box running, the grant rows come from its record and the
  `Container` row says so, an `Image` row names what it ran, and a **`Next
  launch`** section lists only what differs in your current config (`- Bind
  /home/pete/secrets -> /secrets  (ro)`, `+ Network deny-by-default`) --
  absent entirely when nothing differs. Every line in it is a real
  difference: both sides are normalized the way the engine got them
  (so `~/secrets` and `/home/you/secrets` are one mount, not a pair), egress
  is compared after your `!host` closures rather than before, the base is
  compared (and recorded) as the image byre will actually `FROM` rather than
  as the config's spelling of it, and `run_args` are compared as an argv
  rather than as a joined string. With no box running, nothing changes: the
  rows are the next launch, as before.

  byre re-hashes the record rather than trusting it (under `--self-edit`
  the store is the box's to write), and every state it cannot use degrades
  with one qualifier instead of a guess: a box started by an older byre
  says it predates launch records, a deleted record says so, bytes that do
  not match their own address are refused and disclosed, and a record from
  a newer byre gets liveness only -- and only a record byre can PROVE is
  absent reads as deleted; one it merely could not open says so instead.
  The record informs a human reading status and drives no host action.
  Records are reaped opportunistically when no container on any engine byre
  can see points at them, and any engine it cannot query abandons the reap
  rather than widening it; failing to write a record never blocks a launch.
  (ADR 0053)

- **The config editor says when your changes take effect.** With a box
  already running, the exposure headline gains `· box running -- changes
  apply at next launch` and the save report reads `byre: wrote <path> — a
  box is running; changes apply at the next develop.` The headline itself
  is unchanged: it always described the config being edited, and this
  labels that rather than re-scoping it. An unreachable engine degrades to
  the plain messages, silently.

- **`byre status --data` is version 2**: it gains `subject`
  (`running_box` / `next_launch`), a `launch` object carrying the record --
  or the state and the sentence explaining why there isn't one -- and
  `changes_on_next_launch`. Still versioned, not frozen.

- **`byre status` gets three tiers, and stops shredding its own layout.**
  Long values used to run off the end of the line and let the TERMINAL wrap
  them, so the continuation landed at column zero where it reads as a new
  row -- `Host env`, `Reserved env` and `Raw build` all did it, and a skill
  id longer than 24 characters pushed its own provenance out of alignment
  with every row above it. Wrapping is now byre's: values hang to the value
  column, break at the separators the rows already use rather than through
  a path, and the id column is sized from the widest id on the page. It
  lays out to your terminal's width (clamped to 48-160 columns), or to a
  fixed 80 when the output is not a terminal, so a redirected `byre status`
  is the same wherever it is produced. Width is counted in terminal CELLS,
  so a CJK path in a mount, an emoji in a skill name, and byre's own
  two-cell 🛑 containment marker no longer overrun the line they were
  measured into.

  The page itself is now the DEFAULT of three tiers. It shows every row that
  exists -- a grant, mount, volume, skill, port or reserved key is never
  elided -- and cuts long values down, marking each cut with a count and a
  pointer (`Raw build: 2 lines  (passed through, not introspected; --full to
  show)`, `(--full for package digests)` under a skill whose acquisition
  digest it dropped). It folds the delivery arrows that say delivery WORKS into the
  rows they qualify, and never folds one that has stopped asserting. A claim
  degradation and a containment disclosure stay at full strength: they are
  what the page is for. **`byre status --full`** is the same page
  untruncated. **`byre status --data`** is the same content as JSON, with a
  `version` field; it is versioned but NOT frozen, nothing consumes it yet,
  and it is deliberately not documented as a scripting interface -- changes
  to its shape will be noted here.

- **A skill's `BYRE_`-prefixed variable byre has never heard of stops being
  announced as a byre control.** A skill setting a reserved key degrades the
  claims that could ride it, conservatively, whether or not byre recognizes
  the key -- that is unchanged. But the row said `sets BYRE_SCRATCH — byre
  runtime control`, which is a claim about a variable byre has no knowledge
  of: it wears byre's prefix and nothing more. It now reads `not a control
  this byre recognizes; treated cautiously`, and still names the skill, the
  key and the claims that ride it.

- **The config editor's exposure line stops asserting a network posture a
  skill has skewed.** `byre status` and the launch banner both qualify the
  posture when an enabled skill sets one of byre's own `BYRE_` network knobs
  (the launch gate, the announced egress) -- the box no longer runs the wall
  byre built, so the claim stops standing behind it. The editor's headline
  `exposure:` line was the one surface still printing `network
  deny-by-default` flat in that case, which is the claim at its most
  confident on the screen where you are choosing skills. It now renders the
  same hedge as the other two, and it follows the tick: enabling such a skill
  qualifies the line in the same keystroke that adds its mounts and env.

- **`byre config` with no terminal says what to use instead.** It used to
  reach past your redirected stdin for the controlling terminal and draw the
  editor there, or fail with `could not open a new TTY` if there wasn't one.
  It now refuses up front, like `byre preset apply` does, and names the
  scripting route: `byre mcp`, `byre context`, `byre claude-skill`, or the
  config file itself. **If you were driving the editor with stdin
  redirected** (`byre config < /dev/null` from a script, in a terminal), that
  stops working -- run it with a terminal on stdin.

- **A config file byre refuses now says which line.** A syntax error in
  `byre.config` (or `default.config`, or a layer) got you the file's path and
  `toml: unexpected character U+000A at start of value` -- nothing about
  where. Every config parse failure now carries the line, the column and the
  key wherever the decoder can identify them -- including the unknown-key
  list, so a typo reads `unknown key(s): [templte (line 4, column 1)]`
  instead of leaving you to search. Where a position genuinely cannot exist
  it says nothing rather than guessing: a `shared_auth` value is decoded from
  a rewritten fragment, so it names the field and stops, because any line
  number there would address bytes you never wrote. This is the one error
  class byre has no repair route for: `byre config` parses the file before it
  opens a screen, so it refuses a broken one too -- which is why the two
  messages that used to answer "byre config --global opens it" now send you
  to your own editor.

- **A skill package is checked when byre gets it, not when you finally run
  it.** `network_posture = "Deny-Default"` used to pass `byre skill validate`,
  `pack`, `inspect`, `install` and `list` -- every command that looks at a
  package -- and fail at the first `byre develop`, because the value rules
  lived only in the resolver develop runs. Every rule byre can judge from ONE
  manifest now runs wherever the manifest is judged: validate, install, and
  the catalog scan. **Accepted consequence:** a package with a bad value that
  installs today will start refusing to install, and one installed but never
  enabled flips to INVALID on the next catalog scan -- with the reason, which
  it never had before. This also couples installability to byre's vocabulary
  version: a package using vocabulary a newer byre accepts now refuses on an
  older one, where it used to install and fail later. Rules that are
  properties of a SET (two skills declaring a network posture, colliding MCP
  names, the agent naming an unenabled skill) still resolve at develop and
  cannot move -- `byre skill validate` is a partial promise by construction,
  and `docs/SKILLS.md` now says so.

- **First-run onboarding shows a broken agent instead of hiding it.** The
  picker's Template and Agent lists were bare name lists, so a package byre
  could not use was simply left out -- and if the missing one was the agent you
  were looking for, first-run offered no explanation at all, just a list
  without it. Broken packages are now listed above the prompt with the reason
  byre refused them, not offered as choices, and typing one repeats the reason
  rather than calling the name unknown. `--agent` / `--template` naming a
  broken package answer the same way.

- **A skill too broken to load is listed as broken instead of disappearing.**
  A skill whose `skill.toml` parses but whose full load fails -- a mount
  target that is not an absolute path, a `[context]` file that is missing or
  oversized -- was dropped from every list byre builds while its catalog row
  still read healthy. It showed up in `byre skill list` as fine, in the config
  editor's skills screen not at all, and in the agent picker not at all: if it
  was your agent, the picker was simply empty. It is a problem row now, with
  its reason, on all three surfaces.

- **A firewall hook that fails now ends the session, instead of trusting the
  box to time out.** byre applies a netns skill's rules from a helper container
  outside the box while the box waits at its launch gate; when that helper
  failed, byre printed "the launch gate will not open" and left it there. That
  was only true while a failure meant the helper had exited -- and byre now
  bounds these calls, which kills the engine client, not the container it
  started. A helper byre cannot confirm dead can still finish its rules and
  open the gate itself, so byre stops the box instead of predicting an outcome
  it no longer controls. The helper containers are also named now, and killed
  by name when their call fails, so a bounded call cleans up after itself.

- **Four things your config could hold that the editor could not show you.**
  `byre config` now has: a **Volumes** screen that declares, edits and turns
  off `[[volumes]]` entries -- with every skill's contribution listed
  read-only beside yours -- in the project, layer and global editors alike
  (the engine-side list-and-clear moves to its own **Volume data** row, and
  still needs an engine); a three-state **Seed prefs** row, because
  `seed_prefs` has three answers (inherit, on, off) and no checkbox can say
  the third; a read-only **Package sources** screen for the `[sources]`
  install hints `byre preset apply` records, which is what turns "skill
  acme/tool is missing" into a copyable command; and a read-only
  **Shared creds** row in `--global` showing the companion skill your stored
  answer names -- flagged if nothing installed claims that pairing any more.
  A test now fails when a config key has no editor row at all, so this class
  of gap is caught before a release rather than after one.

- **Binding a port your config already inherits now REPLACES it instead of
  publishing both.** `[[ports]]` was the one identity-keyed thing in a byre
  config that unioned: a project binding container port 3000 on a different
  host port got the inherited publish *and* its own, and the only way to
  change an inherited binding was to write a `remove = true` marker beside the
  new one -- two entries for what `mounts`, `volumes`, `[[mcp]]` and the rest
  say in one. A binding now replaces every accumulated binding of the same
  container port, which is the identity `remove = true` already used. Removal
  markers are unchanged, and a marker beside a binding for one port in one
  layer still resolves off. Accepted consequence: publishing one container
  port on two host ports from a single config file no longer works -- it did,
  by accident of the union -- and the config editor now shows a replaced
  binding as replaced rather than counting it as a live publish.

- **A stored shared-credentials answer is checked against what is actually
  installed before it is applied.** With `defaults.skip_questions` set, a new
  project took the remembered companion skill on faith. If that skill had been
  uninstalled since, the next `byre develop` failed on an unknown skill; if a
  DIFFERENT package had taken the id in the meantime, it received the
  machine-wide credential grant with nobody asked -- your stored answer
  consented to a skill, not to a name. The name is now checked against the
  skills that actually claim to be that agent's companion, exactly as the
  interactive offer already did, and a pick that no longer matches is reported
  and skipped rather than applied. Relatedly, `--shared-auth` with SEVERAL
  installed companions said "no ready shared-auth companion skill" -- an
  ambiguity reported as an absence, sending you to install a package you had
  two of. It now names the rivals and both ways out.

- **The firewall skill stops telling the agent to diagnose the wall with
  `ping`.** Under deny-by-default the rules accept TCP to allowlisted
  (host, port) pairs and drop everything else, ICMP included -- so ping and
  traceroute time out for an allowlisted host exactly as they do for a
  blocked one, and an agent following the old instruction reported a working
  door as shut. The box's context now teaches the port-scoped probes
  (`curl`, `nc -vz host 443`, `telnet host 443`) and says why the ICMP tools
  cannot answer the question; the two packages are no longer installed in a
  deny-by-default box. `firewall-open` keeps them: its policy stays open, so
  there they still tell you something.

- **An agent exiting 125, 126 or 127 now gives byre that exit status, with
  no byre error banner.** Those three codes are what `docker run` reserves
  for its own failures, but a byre session is not a `docker run`: byre
  creates the container and attaches to it with `start`, which reports an
  engine-level failure as exit 1 with the cause on stderr. So the band was
  reserved against nothing, and an agent whose shell answered "command not
  found" (127) had its own status swallowed and reported as a byre failure.
  Accepted consequence: an engine that does spend one of those codes on the
  attach itself will now be reported as the agent's exit -- the engine's own
  message on stderr is what tells the two apart.

- **What byre reports back to you is rendered as data.** A path, a skill
  name, a filename or a git config value byre did not write itself could
  carry terminal escape sequences, and byre printed them straight through --
  so a name chosen for the purpose could erase the line reporting it, rewrite
  the lines above, or add lines of its own that read as byre's. `byre status`,
  the end-of-session report, the self-edit report, `byre skill inspect`,
  `byre deliver` and `byre grab` in every mode -- archives included, where the
  names come from whoever built the tar, and grabs, where they come from the
  box -- and the install, layer and preset reviews now strip control sequences
  from everything they quote back and hold each report to one line. The text
  still shows: these surfaces tell you what is there, they just no longer let
  it type. The one deliberate exception stays: the containment warnings in a
  preset review are still highlighted on a terminal, because byre wrote that
  highlight.

- **Saving no longer breaks a config that spells a section inline.** If your
  file said `defaults = { skip_questions = true }` rather than a `[defaults]`
  block, `byre config` wrote a second `[defaults]` beside it -- the file it
  had just saved, and every command after it, then failed to load; dropping a
  key out of such a section did nothing at all, silently. An edit inside an
  inline table now rewrites that one construct carrying its members -- as a
  proper section (the comment above it comes along), or in place where it
  sits inside an entry of a `[[block]]` list, since moving it there would
  hand it to a different entry -- and every edit is re-read
  with the strict parser before it is handed back, so this class of mistake
  cannot reach your file again. Three further byte-level bugs the new fuzzer
  found went with it: a config whose last line carried no newline refused
  every new key it was given -- or, where that line was a comment, swallowed
  the key into it -- an empty `[section]` was removed or added to as if it
  owned the line after it, and a key needing quotes was spelled with Go's
  escapes instead of TOML's.

- **A mount or volume over byre's own paths is disclosed once, and skills
  are no longer exempt.** byre re-asserts its launcher, launch gate and
  firewall script at the end of the build, but a bind or named volume is
  applied by the engine over the finished image, where byre has nothing left
  to re-assert with -- a volume at `/etc/byre` is filled once, when it is
  created, and is the authority ever after, so the launch gate a later build
  bakes never reaches the box, and the launcher reads no gate as nothing to
  wait for. develop, `byre status`, and the grant review a preset asks you to
  approve now say so in one loud Containment line per offending target,
  naming the project config or the skill that declared it, instead of one
  line per byre path plus a hedge on the Network row. Every other row keeps
  describing what byre built. A skill's own mounts are checked now too: what
  made the same collision harmless for `files` was the build-tail
  re-assertion, not the skill's good name, and no builtin skill mounts
  anywhere near those paths.

## v1.4.0 -- 2026-07-28

- **The gemini skill installs Node from nodejs.org, not NodeSource.** On
  2026-07-27 `deb.nodesource.com/setup_22.x` began answering 403 -- with the
  apt repos behind it -- which broke every gemini box build (the agent canary
  caught it on the first push that could have seen it). Node 22 now comes
  from nodejs.org's own `latest-v22.x` dist channel, checksum-verified
  against `SHASUMS256.txt` before it is unpacked, on both arches.

- **BREAKING: `npm_global` is removed.** It assumed node/npm in the image and
  named one ecosystem in core config, which no other package key does. A
  config (or a skill manifest's `[build] npm_global`) carrying the key now
  **fails at load** rather than ignoring it -- a build key that silently
  stopped installing would change what your image contains without saying so.
  The replacement is a raw build line, which the refusal spells out:
  `dockerfile_pre = ["RUN npm install -g <pkg>"]` (skills: `[build]`
  `dockerfile = [...]`).
- **`[defaults]` is a real config section, and onboarding's questions have an
  off switch.** The picker's saved answers (the shared-auth favourite) used to
  live at the top level; they now have a home of their own, stripped from the
  cascade by construction so nothing in it can acquire teeth. New in it:
  `skip_questions = true`, which configures a new project from your stored
  answers -- template, agent, and the shared-auth pick -- without asking.
  That pick GRANTS (the companion skill goes into the new project's config),
  so the key is the standing consent for it: hand-set, at machine scope, and
  develop says out loud when it acted on one. The old top-level spelling is
  still read.
- **Two configs that used to build now refuse, both loudly.** Two `[files]`
  entries naming the same source by different spellings (`./x` and `x`) is
  refused as "two spellings of one path; keep one" -- previously one silently
  won. And the configuration editor now refuses to save over a file that
  changed underneath it, offering the overwrite rather than reverting another
  session's work silently.
- **`byre config` gains two screens, and `env_from_host` stops being a
  read-only dead end.** The passthrough rows (byre ships six -- your git
  identity, `TERM`, `TZ`) used to tell you to go hand-edit the TOML; they are
  now editable in place. `[env]` literals and host passthroughs share one
  **Source** picker -- `[value] [git:] [env:] [tz:] [disabled]` -- because
  they answer one question, "where does this variable's value come from", and
  switching it MOVES an entry between the two rather than leaving a twin
  behind. Inherited rows say where they came from; Delete on one you set here
  drops back to the cascade. Separately, `[files]` was invisible in the editor
  and now has two screens, because it is two things sharing a key name:
  **Build files** (ADVANCED, beside the raw Dockerfile blocks) stages a
  project file so a `dockerfile_post` line can read it, and **Skill
  files** is a read-only view of what your skills bake into the image,
  attributed -- fork a skill to change one. Non-obvious screens now carry a
  one-line explainer under their title.
- **The `BYRE_` namespace is now refused in `env_from_host` too, as it already
  was in `[env]`.** Those variables parameterize byre's own launch machinery
  (the launch gate, the announced egress), so passing one through would switch
  byre's machinery while `byre status` kept asserting over it -- the hole
  ADR 0050 closed for `[env]`, on the channel that had no editor path when it
  was written. To set one deliberately, `run_args = ["-e", "BYRE_X=..."]`,
  which status shows verbatim while degrading the claims it affects. If you
  have a `BYRE_`-prefixed key in `env_from_host`, it now fails at config load
  with that spelling in the message: byre's own `inttest` skill had four, all
  renamed prefix-free (`INTTEST_USER/_VM/_PORT/_KEY` -- a skill's variables
  were squatting in byre's vocabulary; the wrapper still reads the old
  spellings from the environment with a rename note). Update `byre.preset`
  and re-install the skill.
- **A byre crash no longer looks like a usage error to a script.** Go exits a
  panic with 2, which is byre's usage code, so every crash was
  indistinguishable from a bad flag to anything reading the exit status --
  against DELIVER.md's promise that byre's exit codes are script-trustworthy.
  A crash now exits **70**, printing the panic and its stack unchanged plus a
  line saying it is byre's bug, not yours. (Main-goroutine panics only.)
- **The firewall stops letting its IPv4 check vouch for IPv6.** The post-start
  verification that egress is really blocked only ever probed v4, while the
  completion line claimed deny-by-default outright -- and the two families are
  separate rule sets, either of which can be broken while the other holds. It
  now probes v6 too where the box has a global v6 address, and where it
  cannot, says the v6 side was applied but not verified rather than letting
  silence imply otherwise.
- **`--self-edit` in a git worktree now says the store is the REPO's.** A
  worktree looks disposable, which is exactly the wrong intuition: worktrees
  inherit the repo's identity, so configuration the agent rewrites there
  governs the main worktree and every sibling's next launch.
- **Docs: `[files]` stops advertising something byre refuses.** The dotfiles
  how-to said a template's `[files]` could bake `~/.config/starship.toml` into
  the image. It cannot -- sources are project-relative, and an absolute path,
  a `..` escape and a symlink out of the tree are all refused. Mounting is the
  answer there. The configuration reference now leads with what `[files]` is
  actually for (staging a project file so a raw Dockerfile line can read it,
  with the dependency-caching example) and names the two traps: a destination
  under `/workspace` is masked by the project mount, one under a state
  volume's mountpoint by the volume. `docs/SKILLS.md` documents the other half
  -- a skill's `[build].files` resolves against the SKILL's directory, not the
  project. `[files]` shapes are also checked at config-load now rather than
  only at build: an absolute source or a relative destination was always
  refused, just later and with a build-time error.

- **Plain filesystem calls are banned outside `internal/hostopen`, and byre's
  own records stopped following symlinks planted at their names.** Every one
  of ~220 host-side filesystem calls now either rides hostopen or names, at
  the call site, the closed-set reason it is safe without it -- so a new call
  can no longer inherit an old call's reasoning, and `rg` audits the lot. The
  sweep through that inventory reviewed all 40 unexamined calls and left
  none, closing several real windows in paths a `--self-edit` box can write:
  the setup lock refuses to follow a symlink at its name and re-checks the
  locked inode the same way it opened it; byre's records (project config,
  path record, session-engine record) stage and publish through ONE directory
  descriptor rather than resolving the directory twice, and refuse to report
  success if that directory was moved out from under them mid-write;
  existence probes describe the record byre asked about rather than whatever
  a link there points at; and **`byre forget` will no longer empty a
  directory it was pointed at through a symlink** -- its store clear now
  enumerates and deletes through one verified descriptor, so a store dir
  replaced with a link is refused outright instead of having the link's
  target emptied. What a user might notice: a **symlink** standing where byre
  keeps its own lock, records, or store directory is now refused or replaced
  instead of followed. Symlinked config files are deliberately untouched -- a
  dotfiles-managed `~/.byre/default.config` keeps working exactly as before,
  as does a `~/.byre` symlinked out of a dotfiles repo.
- **Config-family reads are fd-judged and bounded; a planted FIFO or symlink
  refuses instead of hanging.** Every host-side read of a path a box can
  shape (the store project `byre.config` a `--self-edit` box mounts, the
  path record, preset review snapshots, a repo-side `byre.preset`) now opens
  through `internal/hostopen`: non-regular files and oversize reads fail
  loudly with the path named. The one case a user may notice: a **symlink**
  planted as a store project config now refuses -- replace the symlink with
  the real file and re-run. Host-owned homes are deliberately exempt: a
  dotfiles-symlinked `~/.byre/default.config` (and named layers) keeps
  working -- the loader follows symlinks exactly where no agent can reach.
  An AST conformance test enforces the rule tree-wide from here on.
- **Help vocabulary matches the glossary: box and session, not container.**
  The root, develop, status, and shell help now say "box"/"session state";
  engine-level rows keep "container". One registrar now builds the `skill`
  and `template` subtrees, so a fix lands on both nouns by construction; the
  site commands page regenerated byte-identical apart from the wording
  above.
- **`docs/PLACEMENT.md` holds the placement principles** (P1-P11, numbering
  intact) extracted from the marketing doc; ADR 0048 promotes the accretion
  guardrails into PRINCIPLES.md, ADR 0049 records the compat-retirement
  windows and inventory, and `wip/config-complexity-todo.md` is absorbed
  and deleted.

- **`--self-edit` boxes now carry the full configuration reference, and the
  injected note shrinks to a pointer at it.** The old `self-edit.md` -- folded
  whole into the agent's session context -- had rotted three ways: it said
  `apt`/`npm_global` "just union" (both take `!name` removal, ADR 0018), its
  agent enum stopped at gemini, and its heading named a `byre --self-edit`
  invocation that doesn't exist. It also competed for bytes with the
  operator's standing instructions on argv-budgeted agents. The complete key
  vocabulary now bakes at `/etc/byre/config-reference.md`, derived from the
  site's configuration-reference page (one source, two renderings -- the
  commands-page pattern, pointed the other way); a growth-guard test walks
  every `config.Config` toml tag, so a new config key cannot ship without
  its reference entry.
- **Shared-auth firstrun hooks announce a failed setup instead of degrading
  silently.** codex and gemini ported opencode's mkdir-failure announcement:
  the user was otherwise left on a per-project login while believing the
  machine-wide credential was in play. grok's login hook also stops saying
  "shared-auth is retired" unqualified -- v1 file-sharing is what ADR 0023
  retired; the message now points at the live grok-shared-auth broker.
- **The README/site hero banner is now output byre can produce.** The old
  block showed one line (with an `extra host mounts: none` segment that the
  exposure line skips at zero); the heroes now carry develop's real two-line
  exposure output.

- **Usage errors on the package and layer verbs now exit 2, like every other
  usage error.** Sixteen commands (`skill`/`template` inspect, pack, fork,
  init, validate, install, uninstall; `preset apply`/`inspect`; `layer
  new`/`validate`) used cobra's own arity validators, so a missing or extra
  argument exited **1** with `byre: accepts 1 arg(s), received 0` -- which
  reads as byre failing internally, names neither the command nor the
  argument, and offers no remedy. They now exit 2 with the usage line:
  `usage: byre skill fork <id> <new-id>`.

- **A replaced mount or volume now takes the replacing layer's position.**
  Previously it stayed in the slot the *base* entry occupied, so a later
  layer's mount could be ordered before entries it never replaced. The
  named-declaration genus was fixed this way in v1.3.0 (`[[context]]`
  prose has to speak in cascade order); mounts and volumes are where that
  algorithm was copied from and kept the old form. Order is observable:
  `byre status` renders it, and it is `--mount` argv order, which decides
  what a nested target sees.
- **A bare `!` is no longer treated as a removal marker anywhere.** A
  marker needs an identity -- `!name`. A lone `!` was being consumed as a
  removal of the empty name in the merge (so it vanished silently instead
  of being rejected), and the config UI's effective view rendered it twice,
  once as an invalid entry and once as a stale marker. It is now a plain
  entry everywhere, which validation rejects loudly, and the resolver and
  the preview agree.
- **Renamed in help text and the config UI.** `byre ejectfirewall` now calls
  what it prints the **netns helper** rather than "the firewall sidecar" -- the
  glossary's name for it, and the accurate one (it is a run-to-completion
  container sharing only the box's network namespace, not a long-running
  companion). "Sidecar" is reserved for the service sidecars on the project
  TODO, so the two stopped colliding. The config UI's agent field is labelled
  **Agent**, matching `byre status`, the config key, and the glossary; it read
  "Pri. Agent", an abbreviation that saved nothing.
- **Fixed:** a delivered filename containing a newline is now quoted on the
  clipboard. The payload is newline-delimited, so an unquoted one read as
  two separate delivered paths.
- **Fixed:** `byre skill inspect` and the eject paths no longer print an
  unbounded amount of a child's error output. The cap that already
  protected one in-box exec transport now covers the other.

## v1.3.1 -- 2026-07-26

- **Sessions end by pointing out what changed where you can't see it.**
  Most of what an agent writes lands in your diff, where reviewing it is
  already your job. A few places don't: the git admin directory is
  outside the working tree, and `.env` files are usually ignored. So a
  session that touched one now ends with a note --

  ```
  ⚠ we thought you should know -- a few things changed during this run
    (byre checks a handful of places, not everything):
     .git/config: core.hookspath is set to .husky/_
     .git/hooks/pre-commit was added -- your git runs this, on your machine
     .env: added NODE_OPTIONS
  ```

  Silent when nothing worth saying changed, which is nearly always:
  ordinary config churn (`git remote add`, `push -u` writing
  `branch.*.remote`) says nothing, and only keys that put a program on
  your host's path of execution speak up. `.env` keys are named, never
  their values. A worktree session covers the main tree's git directory
  too, since that is the one it shares. It is a notice, not a scan --
  a quiet exit is not a clean bill of health, and byre is not a security
  product (ADR 0047).
- **The security contract now says what a writable project actually
  means.** `/workspace` being read-write was described as "an agent can
  exfiltrate the project it's working on" -- a confidentiality bound, and
  the wrong one. The project is a directory your host tools *run code
  from*: an agent can leave a git hook, or a git config naming a program
  (`core.hooksPath`, `credential.helper`, `core.sshCommand`, a `filter.*`
  helper), and a later host-side `git` that reaches it runs it, as you.
  Some
  of that never appears in `git diff` -- the git admin directory is
  outside the working tree. The firewall skill does not help; this rides
  the filesystem, not the wire. ARCHITECTURE's contract and the security
  model's sharp facts now say so, and ADR 0047 records the decision:
  byre states the channel and points out what it notices, and gates
  nothing.
- **The threat model stops over-promising.** It said byre "is meant to
  contain ... agents ... up to the strength of a container". byre is
  *built for* over-eager, reckless or misbehaving agents; against an
  actively malicious one it takes some simple precautions and claims
  nothing more. It isn't a security product, and the page says that in
  the threat model now rather than only between the lines.

## v1.3.0 -- 2026-07-26

- **Standing agent instructions.** Tell your agent "always run the
  linter" once, at the scope you mean it: `byre context add
  house-rules` opens your $EDITOR (the git-commit shape) — `--global`
  reaches every box on the machine, plain just this project; a named
  layer covers a stack. The **Instructions** section of `byre config`
  is the same feature with effective-view rows attributing each
  snippet to its layer, and `byre context list|remove` round it out —
  list answers "where did my snippet go?": every row names the layer
  that speaks it, overrides name what they override, and removed
  snippets show who removed them and what was lost. Prose size is
  never capped — escalating disclosures instead (and agents whose
  injection channel is a command-line argument truncate very large
  text near 100 KiB, disclosed in-session).
  The prose is injected into the agent's own instruction channel at
  launch — Claude's appended system prompt, codex's developer
  instructions, grok's session rules, gemini's context memory,
  opencode's instructions config — whatever agent the box runs, after
  any enabled skills' context. byre writes NOTHING into the agent's
  own files: your `~/.claude/CLAUDE.md` (and every agent's equivalent)
  belongs to you again, inside the box and out — the old mechanism
  rewrote it on every launch, and anything you'd put there yourself
  was lost. Config lives host-side, so the boxed agent can't rewrite
  its own standing orders (short of a `--self-edit` session's explicit
  grant over the project layer). The context-only-skill recipe is
  superseded for operator prose. ADR 0043, ADR 0046.

- **Saves preserve your files.** `byre config`, the `byre
  mcp|claude-skill|context` verbs, and the onboarding picker now edit
  config files with targeted, style-preserving edits: hand-written
  comments, formatting, and unusual-but-valid TOML spellings survive
  every save byte-identically outside the thing you actually changed.
  The destroys-comments warning is gone because the destruction is.
  Also fixed on the way: a `byre config --global` save of a file
  carrying the onboarding-written `shared_auth` preference produced a
  file byre then refused to load. ADR 0044.

- **`seed_prefs` can be turned off per project.** An explicit
  `seed_prefs = false` in a later layer now wins over an inherited
  `true`, like every other scalar — previously a silent no-op the docs
  described as deliberate. ADR 0045.

- **Field-QA fixes.** `byre status --box` no longer duplicates a row;
  the config editor's save/quit reports stop claiming writes that
  didn't happen (and never claim "unchanged" when they can't know);
  `byre context add --file` warns up front when the file doesn't exist
  yet instead of failing at the next develop.

## v1.2.0 -- 2026-07-22

- **`byre grab <box-path> [<host-path>]` -- deliver's mirror.** Pull a
  file or directory out of the running box: `byre grab /workspace/out.pdf`
  lands it beside you on the host (or at the path you name), with the
  same session discovery, picker, and uid accident-guard as `byre
  deliver`. Directory grabs enumerate inside the box and stream out
  entry by entry; because that listing is agent-shaped, byre bounds what
  it will hold in host memory (500k entries / 64 MiB of pathnames) and
  says plainly when a grab was truncated or the stream went malformed --
  a hostile tree can make a grab incomplete (loudly), never wedge or
  OOM the host. Destinations are anchored swap-safely, so a symlink
  planted where the files land can't redirect the write elsewhere.
  Reference: docs/DELIVER.md.

- **Single-session now survives an engine switch.** Flipping `engine`
  while a box runs left that box invisible to the newly configured
  engine, so a second `byre develop` would happily launch a second
  autonomous agent on the same working tree. develop now checks the
  other installed engine for a competing session under the setup lock
  and refuses with the session named. To keep that check from nagging --
  nobody wants "podman isn't reachable" on every develop beside a
  podman that's merely installed-but-stopped -- byre records which
  engine each session starts under (per worktree, in the project
  store): the steady state skips the query entirely, a real switch
  checks exactly the engines a prior session implicated, and an
  implicated engine that can't be reached stays marked unresolved and
  is re-checked, with the disclosure repeated, until one develop finds
  it reachable and clear. ADR 0004 records the rulings and residuals.

- **`byre shell` respects Unix identity on a shared rootful daemon.**
  A rootful Docker daemon shows every user's containers; `byre shell`
  would open the first match for the project even when another Unix
  user started it -- handing you their mounted checkout and agent
  credentials. A box whose recorded dev identity isn't yours is now
  hidden (matching deliver/grab's accident guard), with
  `--skip-uid-check` to enter it deliberately; rootless podman is
  per-user storage and is exempt. When byre can't even determine the
  engine's rootless mode it still hides the box but says exactly that,
  instead of asserting someone else owns it. The "N containers match"
  disclosure now counts only boxes you could actually enter.

- **A mount or seed source inside the project tree can't be retargeted
  out of it.** The agent owns the tree between sessions, so a configured
  in-tree path (`<project>/data`, say) could be swapped for a symlink to
  `~/.ssh` and the next develop would mount or seed the target. develop
  now resolves in-tree sources and refuses ones that escape the tree --
  judged by file identity rather than path spelling, so alias spellings,
  case-insensitive filesystems (macOS), and `..` tricks all classify
  correctly, and the exact path byre checked is the exact path the
  engine receives. Sources outside the tree are untouched: those are
  your own host paths, and byre doesn't police your choices.

- **A mount or volume covering a byre security path degrades the
  network claim.** byre re-asserts its launcher, launch gate, and
  firewall script at the image's build tail, but a runtime mount or
  volume over one of those paths shadows the file where byre cannot
  re-assert. develop now warns at launch and `byre status` qualifies
  the Network row ("a mount/volume over a security path present -- not
  guaranteed") instead of letting the deny-by-default claim stand.
  Relatedly, the build-time guard now resolves its protected sources
  only from the network-posture skill's own files, so another skill's
  block can't shadow the gate or firewall script with a stub while the
  guard re-asserts the wrong content.

- **`byre worktree` derives the repository root structurally.** It used
  `git rev-parse --show-toplevel`, which honors `core.worktree` in
  `.git/config` -- a file the boxed agent can write. Aimed at an
  unrelated host repository, that retargeted worktree creation (and its
  rw mounts) onto a repo you never named. byre now walks the invocation
  directory's ancestors for the `.git` entry itself, follows no symlinked
  `.git`, and never consults the config for the answer. (ADR 0009.)

- **The box's agent memory announces more of its real situation.** The
  agent context now names the base image it's running on, the enforced
  egress allowlist when a deny-by-default firewall is up, and the
  packages the config provisioned -- so the agent stops rediscovering
  (or guessing wrong about) its own sandbox.

- **Cheaper rebuilds through steadier Dockerfile layers.** Skill blocks
  now emit in provenance order (bundled, installed, local) with their
  apt installs hoisted into the shared apt layer, so editing a local
  skill or project config no longer busts the cache for every layer
  beneath it. (ADRs 0041, 0042.)

- **Hardening grab bag.** `develop`/`rebuild` re-check enrollment under
  the setup lock, so racing a `byre forget` can't resurrect a project
  the forget just tore down; the `--self-edit` exit report reads the
  store through the descriptor-judging choke point (a planted FIFO or
  device can't hang it) and its config diff names which side was
  unreadable instead of printing a contradiction; and in-box command
  stderr is capped in host memory, closing the last unbounded buffer an
  agent could grow from inside.

## v1.1.0 -- 2026-07-19

- **`byre worktree` now runs the repository's git entirely inside the
  box.** Creating a worktree used to run `git worktree add` on the host,
  and git runs the repository's own machinery -- hooks, filters -- as it
  works; code a repo brings belongs inside the box, not on your machine.
  Both halves of creation moved: the registration runs in a short-lived
  container on the project image (with no network -- it needs none), and
  the files are checked out inside the box at first launch. No host-side
  mutating git remains; the host's role is reduced to read-only probes,
  making the mount point, and starting containers. Two things you'll
  notice: the new worktree's files appear at first launch (not before),
  and `byre worktree` needs a container engine -- it says so and stops if
  there isn't one, rather than leave you a half-made worktree. A worktree
  you make yourself with `git worktree add` is unchanged -- that was
  always yours.

- **The generated Dockerfile re-asserts byre's security files at the
  tail.** Docker's rule is last-write-wins, and the project's `files`
  entries and raw build lines are emitted after byre's own blocks -- so a
  project could silently COPY over the launcher, the launch gate, or the
  firewall's enforcement script, leaving `byre status` claiming
  deny-by-default that the image no longer delivered. byre already forced
  USER/ENTRYPOINT/HEALTHCHECK to the tail; the same treatment now covers
  the security-critical file *contents*, so the claim is true rather than
  clobberable. Legibility over refusal: a `files` entry targeting one of
  these paths still builds, and `byre develop` / `byre dockerfile` print a
  note that byre's copy wins there.

- **Host-side reads of agent-writable paths can no longer hang, stall, or
  mislead byre.** A wave of hardening from external reports and paid
  review rounds, closed as a class rather than per-instance: a FIFO,
  device node, symlink swap, or mid-read growing file planted in the
  project tree (or a hand-dropped skill dir) could previously wedge
  develop/status indefinitely, buffer unbounded data into host memory, or
  race a delivery into reading a directory the user never named. Every
  such read now goes through one shared choke point that judges the
  opened descriptor (never the pathname), bounds what it reads, and
  degrades to a scoped, legible failure instead of blocking -- covering
  build staging, `byre deliver` (including a directory source-selection
  race on both engines), package load and fetch, the preset drift check,
  and the worktree's git probes.

- **Shared-auth onboarding works for installed third-party agents.**
  Accepting shared auth with save-as-default for a qualified agent id
  (`owner/name`) wrote an unparseable config line and aborted onboarding;
  pick keys are now quoted.

- **Sharper conflict and uninstall messages.** Cross-source mount/volume
  collisions name both sides with provenance ("skill byre/docker-host's
  mount ... collides with config's mount ...") instead of restating one
  path twice, and the uninstall/replace reference scan now covers named
  layers and follows symlinked config dirs, so an in-use package can't
  dodge the warning.

- **The Volumes screen groups by scope.** Project-scoped and
  machine-scoped volumes render as separate groups in the config editor,
  matching how their lifecycles differ.

- **State-integrity fixes from an external review.** One wave of smaller
  repairs: a corrupted installed-package index can no longer point package
  removal outside the store (digests are validated at read, and every
  deletion site re-checks); `byre status` now says "unknown" with the
  engine's error when a found docker/podman binary won't answer, instead
  of the confident lie "not running"; a failed `skill fork`/`template
  fork` no longer leaves a partial package poisoning the retry (the fork
  stages beside its destination and publishes with one rename); the temp
  directories bundled packages extract into are cleaned up at exit rather
  than accumulating until the OS sweeps /tmp; the macOS deliver-app
  installer checks both destinations before touching either, so a foreign
  Quick Action refuses the install up front instead of after the app half
  was already committed; and the project-id collision fence is now
  race-proof — two concurrent first enrollments of id-colliding paths
  can no longer both slip past it and silently share state (exactly one
  wins; the other gets the loud collision error the fence always
  promised); and the build-context assembly is confined to the real
  context directory through a descriptor, so a `develop --self-edit`
  agent that replaced it with a symlink can no longer redirect byre's
  own host-side cleanup or writes outside the project store.

- **First compatibility sunset.** Several transition aids for behavior
  that changed before v1.0 have reached the end of their support window
  and are removed together:
  - `shared_auth_declined` in `default.config` (v0.1.7's decline record;
    nothing has read it since the offer's default became No). The stale
    key still parses and is ignored -- delete the line at your leisure.
  - The adoption-record migration: pre-preset `adopted`/`declined` files
    in project stores no longer auto-migrate to the `applied` marker on
    store setup. Old records are inert; if you jump many versions and
    your repo preset shows "unapplied", run `byre preset apply` once to
    re-record it.
  - `byre skill update`, the transitional no-op from the packages
    migration (bundled packages update with byre itself; legacy dirs are
    reported by store setup and `byre skill archive-legacy`).
  - The `devloop` compat stub (the skill was renamed `devlog` 2026-07-12,
    then moved out of byre). A config naming `devloop` now fails loudly
    with the pinned `pjlsergeant/devlog` install remedy instead of
    silently contributing nothing.

## v1.0.0 -- 2026-07-18

- **Groundwork: self-recording site demos (not yet published).** A
  recording tier now rides the tmux TUI test harness: gated tests drive
  real byre flows with an asciinema spectator attached, assert every
  screen, and emit playable casts — so a published demo could never show
  yesterday's screens. The player (self-hosted asciinema-player), the
  Hugo embed, and four recorded scenarios are in-tree but parked: no
  casts ship until the demos look the part.

- **The site's docs became the real documentation.** getbyre.com/docs
  now carries the canonical operational reference -- the full
  configuration vocabulary and merge rules, the volumes model with a
  reset/forget/rebuild comparison, the skills packaging system, a "How
  it works" pipeline walk, the security model (moved from repo
  docs/SECURITY.md), and a thirty-recipe cookbook grouped by situation
  (dotfiles, review loops, API keys, remote SSH, full uninstall...).
  The README trimmed to the conversion story plus a verbatim tldr
  index; the commands page is now generated from the binary's own
  command tree (a hidden `byre commands-page`), pinned by test so it
  can't go stale. CONTRIBUTING.md ships. Demo-cast slots are marked
  across the site, pipeline prototyped.

- **The Volumes screen survives an unreachable engine.** With podman
  installed but its machine stopped (macOS's usual state), the config
  editor's Volumes section died wholesale on the first failed engine
  query — including Docker's perfectly listable rows. An unreachable
  engine now narrows the view instead: its copies become a loud
  "podman unreachable — its copies aren't shown and can't be cleared
  here" note (first line of the engine error only) while reachable
  engines list normally — deliver's partial-pool posture, applied.

- **Config editor: resizing no longer litters the screen, and the
  Volumes table aligns.** Shrinking the terminal left stale fragments
  of the previous frame above the editor (the inline renderer can't
  clear old lines that wrapped at the new width) — a resize now forces
  a full repaint. The Volumes screen sizes its columns from the actual
  rows instead of fixed widths, so long identity names and target-less
  orphan rows no longer shatter the table.

- **Config editor polish** (live field reports): section-rule headers
  align with the field labels below (one-dash prefix); the bundled
  provenance suffix ("bundled (devel)") is gone from the picker lines —
  bundled is the unmarked default, only exceptional provenance (fork,
  local, installed) earns a label; and empty list screens no longer
  float their "+ add" row on a phantom indent (a newline inside a
  styled render — lipgloss pads multi-line renders — also fixed in the
  volumes and skills empty states).

- **Config editor design accents.** Section headers render as dim rules
  with the name in a single accent color (4-bit cyan — the terminal
  theme picks the shade), shared by the cursor and focused picker
  selection; errors are bold red, "Saved" green, and yellow stays
  reserved for cross-project-reach warnings. Long lines truncate with a
  visible ellipsis instead of a silent cut, sub-screens carry a
  breadcrumb, and monochrome terminals degrade to exactly the old
  rendering.

- **A store write can no longer resurrect a forgotten store.** Config
  writes (`AtomicWrite`) used to create their parent directory, so a
  write racing a concurrent `byre forget` could re-create the project
  store WITHOUT its path record — a half-enrollment invisible to the
  id-collision check. Writers no longer create directories: store dirs
  come only from Bootstrap (dir + record together), and a store that
  vanished mid-flow fails the write loudly. The `mcp`/`claude-skill`
  layer verbs also validate before enrolling, matching the config
  editor's ordering, and the global/layer editors now create their
  (store-free) target dirs only when a write actually lands. `byre
  reset` and `byre forget` join the contract from the teardown side: on
  a never-enrolled project they say so and touch nothing, instead of
  enrolling a store just to have something to tear down (or leaving one
  behind after a declined confirm). And `byre deliver` closes the last
  id-keyed surface without the loud collision check: a directory whose
  recorded canonical path names a DIFFERENT project now aborts box
  selection outright — previously the collided id could match (or fall
  through to the sole-session fallback and still select) another
  project's box, silently delivering files into a stranger's /inbox.

- **Orphaned boxes are labeled, not hidden.** A box deliberately
  survives its byre client dying (terminal killed, ssh dropped) — but
  nothing said so: `status` reported a plain "running" and the
  reset/forget refusal pointed at a session no terminal could reach.
  Sessions now carry a `byre.client=<pid>` label; `status` reports
  "running — orphaned" with the ways out (`byre shell`, or
  `<engine> stop <id>`), and the reset/forget refusals name the stop
  command for the unreachable case.

- **Field-QA fixes from the grok explore pass** (`docs/QA-PLAYBOOK.md`):
  the firewall and firewall-open skills' apt lists gain
  `ca-certificates` — Debian's curl doesn't pull the trust store, so the
  skills' own diagnostic curl arrived broken on bare bases
  (`template = "none"`), failing TLS (77) against allowlisted/reachable
  hosts; the "already configured" refusal
  of `--template`/`--agent`/`--shared-auth` now points at `byre config`
  as the way to reconfigure; and `byre mcp add --help` shows an argv
  example so TOML's `command = [...]` key name doesn't tempt typing the
  word `command` into the argv.

- **No write, no enrollment.** Commands that only show or review now leave a
  never-seen project un-enrolled: `byre dockerfile`, `byre dockerrun`, and
  `byre ejectfirewall` are documented side-effect-free but bootstrapped the
  project's host-side store (`~/.byre/projects/<id>/` + path record) before
  rendering, leaving a durable identity record behind — they now run a
  read-only check (`ValidateExisting`) that keeps the loud id-collision
  error without creating anything. The same deferral applies wherever a
  flow can end without a write: `byre config` opened-and-quit-unsaved (a
  save the validator refuses also enrolls nothing; the one exception is
  the ctrl+e $EDITOR hand-off, which must create the store up front so
  the editor has a directory to write into), `byre mcp remove` with
  nothing to remove, and a declined `byre preset apply` no longer create
  the store — enrollment now rides the first landed write. Read-only views
  (`status`, `mcp list`, `claude-skill list`, `preset inspect`) gained the
  same loud collision check — as did `byre shell`, which keys its session
  lookup on the project id and on a collision would exec into another
  project's container — and after a ctrl+e round-trip that wrote the file
  the editor now reports "wrote", not "config unchanged".

- **Box login shells keep the image's PATH.** Debian's `/etc/profile`
  resets PATH in login shells, so a `template = "go"` box had no `go` on
  PATH in `byre shell` or the agent-less foreground shell (the agent
  itself was unaffected — the launcher execs with the container env).
  The image's effective PATH is now baked at build time
  (`/etc/byre/image-path`) and byre's profile shim restores whatever a
  login shell is missing — additive, image order first.

- **Prompts never take garbage silently.** Every interactive y/N
  question (the wizard, the shared-credentials offer, `reset`/`forget`
  confirms, preset/install consents) accepts y/Y/n/N (and i/I where
  offered), Enter keeps the default, and anything else reprompts — a
  typo'd `i` at the shared-auth offer used to read as a silent decline.

- **Field-QA legibility fixes** (from the pass-2 report,
  `docs/QA-PLAYBOOK.md`): a box killed out from under a session says so
  (`exit status 137 (SIGKILL — the box was killed …)`) instead of the
  bare number; `byre deliver` names a worktree box by its own workdir id
  instead of the shared project id; `byre status` lists sibling worktree
  sessions as `workdir-id (container-id)` instead of a bare container
  id; and the config UI no longer renders `[none]` twice for
  agent-less projects.

- **Field-QA fixes across onboarding, deliver, and the config UI** (from
  byre's first agent-driven exploratory QA pass). The shared-auth offer
  is one plain question — "Use machine-wide credentials to log in to
  <agent>?" — with the mechanism, volume, and write-scopes detailed under
  `i`; a third-party companion's provenance rides the question line,
  loud. `byre deliver` exit codes are script-trustworthy: cancelling the
  picker or paste prompt (or an empty paste) now exits 1 like every other
  nothing-was-delivered outcome. The config UI wraps long validation
  errors instead of truncating them at the pane edge, and the Claude
  Skills editor warns — without blocking — when a declared directory
  would fail the build (missing, not a dir, no SKILL.md). Store notices
  name the real byre home instead of a hardcoded `~/.byre`.

- **MCP servers now reach OpenCode boxes (`mcp = "inject"`).** The
  opencode skill launches through `byre-opencode-mcp-launch`, which
  builds an `OPENCODE_CONFIG_CONTENT` from the baked `/etc/byre/mcp.json`
  (deep-merged by opencode over the user's own config — byre's servers
  compose, never replace) and execs opencode. Live-verified 2026-07-17
  on opencode 1.18.3; previously declared servers showed
  declared-but-not-delivered.

- **OpenCode shared auth is now vouched (`shared_auth_for`).** The
  two-box field gate passed live: a real `opencode auth login` in one
  box stores its API key through the shared-auth symlink into the
  machine-wide identity volume, and a second project's box reads it —
  so onboarding now offers the share to opencode users. API-key logins
  only; OAuth entries (Claude Pro/Max etc.) race across boxes and draw
  a launch warning instead.

- **Agent-contract canary tier.** `BYRE_AGENT_TESTS=1` gates new
  integration tests (`internal/commands/agent_contract_test.go`) that
  build each agent's real box — live installers, the same unpinned
  versions a user's rebuild pulls — and probe the agent-side assumptions
  byre's skills depend on (opencode's config-injection seam and
  credential path, codex's `-c mcp_servers` overrides, gemini's
  settings/store tokens, grok's broker env seams). They run every two
  days and on push via `.github/workflows/agents.yml`, so an agent
  release that breaks a contract surfaces within days instead of at a
  user's next rebuild.

- **Shared-auth hardening for Gemini, OpenCode, and Codex** (source pass
  over all three trees; at landing time no `shared_auth_for` vouches were
  flipped — opencode's gate later passed and flipped, see the entry above;
  gemini's and grok's live checks are still pending, see each skill.toml).
  `gemini-shared-auth` now seeds `security.auth.selectedType =
  "oauth-personal"` so Gemini's auth-method dialog — which deletes the
  symlinked credential and silently forks the login off the shared
  volume — never opens; Google OAuth rotation was confirmed safe from
  primary docs (non-rotating refresh tokens, no cross-box cascade).
  `opencode-shared-auth` is scoped to API-key logins: OAuth entries
  (e.g. Claude Pro/Max) race across boxes and now draw a launch warning
  (the credential itself is never touched). The codex and opencode
  login hooks trust only a symlink to the exact shared credential path,
  not anything under the identity volume. `codex logout` is documented
  as a shared-auth hazard (it revokes the refresh token server-side for
  every box). Gemini boxes also install ripgrep (its native search
  tool; it warned and fell back to a slower one every session).

- **macOS binaries run again on current macOS; Go floor is now 1.25.**
  The v0.1.1 darwin release binaries were linked without an `LC_UUID`
  load command (Go 1.22's linker omits it under `CGO_ENABLED=0`), which
  modern macOS dyld aborts on sight ("missing LC_UUID load command")
  and macOS 15's local-network permission system can't attribute. Found
  by the new macOS CI leg on its first run. Go 1.24+ emits the UUID by
  default; the module now requires Go 1.25 (the oldest supported
  release), so `go install` and release builds both link runnable
  darwin binaries.

- **Claude Skills delivery (ADR 0039).** `[[claude_skills]]` blocks
  declare Claude Skills (Anthropic's agent-skill format: a directory
  whose root holds a `SKILL.md`) for the box — wiring, not a grant,
  with the same merge taxonomy as `[[mcp]]`: config layers replace by
  name, skill.toml contributions union after, `!name` closes even a
  skill-declared entry. Config declares a host `path`; a byre skill
  contributes a package-relative `from`. The merged set is validated
  and baked to `/etc/byre/claude-skills` in every image, and the claude
  skill injects it via `--add-dir` (`claude_skills = "inject"`, the
  author's vouch); an agent without the vouch shows
  declared-but-NOT-delivered in the new status section. Manage from the
  CLI (`byre claude-skill add/remove/list`) or the config UI's new
  editor screen.

- **The deliver picker survives a busy stdin.** `cmd | byre deliver`
  with several boxes running now opens the interactive picker on your
  controlling terminal (`/dev/tty` -- the same contract ssh's own
  prompts use) instead of erroring with a candidates list; the piped
  bytes stay the payload. Scripts and truly detached runs (no terminal
  at all) keep the legible `--box`-or-error degradation.

- **Remote delivery over ssh (ADR 0037).** `byre deliver
  ssh://[user@]host[:port] ...` delivers through another machine running
  byre: two headless ssh invocations — enumerate the remote's boxes
  (`--boxes`, a frozen tab-separated line grammar; skipped when `--box`
  is given), pick locally, then stream every source as ONE tar archive
  into a single targeted remote deliver (`--tar -`). No staging, no
  remote temp files — the archive feeds the existing per-file transport
  entry by entry, claims uniquify exactly as local delivery does, and
  the landed paths come back to YOUR stdout and clipboard. Every local
  input mode works unchanged (paths, `-`, the paste beat, clipboard).
  `--proto` pins the whole ssh-facing surface and fails legibly on
  version skew; `--remote-byre` names the remote binary when sshd's
  sparse non-interactive PATH hides it; a partial remote pool (exit 4)
  is never auto-picked. Authentication is your own ssh — keys, agents,
  and prompts behave exactly as `ssh host` would. Supersedes ADR 0021's
  unbuilt scp/`--porcelain`/`--consume` shape.

- **grok-shared-auth v2: the auth broker (ADR 0036).** One Grok
  subscription login shared across boxes again — rebuilt on
  `GROK_AUTH_PROVIDER_COMMAND`, grok's own (now publicly documented)
  external-auth seam, replacing the retired v1 symlink (ADR 0023). A
  small broker script answers grok's credential requests under one
  machine-wide flock, so exactly one process ever spends the single-use
  refresh token; seeding logs in through grok itself
  (`GROK_AUTH_PATH` → the shared store), dead chains self-heal by
  move-aside + re-seed (v1's orphaned credential included), and a
  transient refresh failure degrades to the cached token instead of
  breaking the session. Every pre-build gate from the parked designs
  was answered against the published Grok Build source (the tree also
  upgraded/corrected the AGENT-CREDENTIAL-MECHANICS Grok record:
  temp+rename and reuse-revocation confirmed; the headless auth hang is
  vendor-fixed by 0.2.101; grok's own lock is a real flock that still
  cannot serialize across containers). Hand-enable alongside grok
  (`skills = ["grok-shared-auth"]`); the onboarding offer
  (`shared_auth_for`) waits for the live field gate.

- **Named layers and the extends chain (ADR 0035).** Shared,
  user-authored config baselines at `~/.byre/layers/<name>/layer.config`:
  a project's `byre.config` (or another layer) names at most one parent
  via `extends = "<name>"`, and the cascade becomes
  `default ⊕ template ⊕ chain(root … parent) ⊕ project`. Chains are
  linear and walked to the root; cycles and dangling parents fail loudly
  (the dangling error names the exact path to create). Layers carry the
  full config vocabulary except `template`, are plain files rather than
  packages (send the file to share it), and resolve LIVE at every
  develop -- edit the employer layer once, every extending project's
  next box picks it up. New verbs: `byre layer new|list|validate`;
  `byre config` gains an EXTENDS section and attributes inherited rows
  `layer:<name>`; `byre config --layer <name>` edits a layer with the
  same effective-state editor (ancestor attribution, no template picker,
  cycle-safe extends options). `byre status` prints the chain; a preset
  may carry `extends`, its review resolves the chain and shows
  layer-contributed grants, and apply hard-fails on a layer the machine
  doesn't have. Layer files sit outside the `--self-edit` writable set.

- **MCP provisioning (ADR 0033).** `[[mcp]]` blocks in config layers and
  skill.toml declare MCP servers for the box -- local (`command` argv) or
  remote (`url`), with env var NAMES (never values) and optional extra
  egress. Wiring, not grants: declarations list as configuration in
  `byre status`; the egress a remote url implies (plus declared extras)
  joins the firewall allowlist and status attributed `mcp:<name>`, and
  each consumed env name gets a provided / NOT-provided verdict. Config
  layers replace by name; skill declarations union after the merge;
  `!name` closures subtract LAST (ADR 0030 semantics), so one server can
  be dropped out of a toolkit skill. The effective set bakes
  deterministically to `/etc/byre/mcp.json` in every image (empty set
  included -- the path is a stable contract). Delivery is injection,
  per-agent: the claude skill's command carries `--mcp-config` (an
  injected server shadows a same-name in-box addition, others union in),
  and the codex skill ships a launch wrapper deriving per-invocation `-c`
  overrides from the same file (codex scrubs its servers' env, so
  declared env NAMES ride the file's `x_byre_env` key into codex's
  by-name `env_vars` passthrough). byre never writes an agent's MCP
  state -- a designed state-writing registrar was deliberately walked
  back (ADR 0033 records why). The claude skill also sets
  `ENABLE_CLAUDEAI_MCP_SERVERS=false`, keeping claude.ai account
  connectors out of the box -- ambient host-account authority is not
  inherited just because the login is. Agents without an MCP adapter
  (gemini, grok) degrade honestly: status shows declared-but-NOT-
  delivered plus the baked path. Remote OAuth stays agent-owned on the
  project volume (`claude mcp login --no-browser` works headless via URL
  paste-back).
- **MCP header auth (`headers` on remote declarations).** Static-token
  remote servers -- `Authorization: Bearer`, API keys behind a reverse
  proxy -- are now declarable: `headers = { Authorization = "Bearer
  ${TOKEN}" }`, where `${NAME}` refs expand from the box env AT LAUNCH
  (claude expands natively inside --mcp-config; the codex wrapper maps a
  pure bearer to codex's native bearer_token_env_var, pure `${VAR}` values
  to env_http_headers, and expands the rest itself), so the baked
  mcp.json carries only template text -- token values never enter config
  or image. `byre mcp add` grows `--header "Name: value"` and `--bearer
  TOKEN_ENV_NAME`; the config UI's MCP editor gains a Headers input
  (quoted "Name: value" tokens); header env refs join the status rows'
  provided/NOT-provided verdicts. Literal header fragments are allowed
  and documented as baking into the image, like [env] values.
- **The config UI's MCP editor got rebuilt** around a Kind (local|remote)
  picker driving a single Endpoint input -- requiredness on the labels,
  the name auto-lowercased, and the url's implied egress shown live
  ("opened automatically under a firewall") instead of left to guesswork.
- **claude-shared-auth no longer offers to sign you out of MCP servers.**
  The firstrun hook's stale-login remediation keyed off `.credentials.json`
  EXISTING; MCP server OAuth tokens live in the same file (`mcpOAuth`,
  verified live against a real OAuth MCP), and in a shared-token box the
  file is typically MCP-only -- so one MCP login made every launch falsely
  warn and offer (default Y) a move-aside that nuked the MCP tokens. The
  hook now detects the actual hijacker (a `claudeAiOauth` block); an
  mcpOAuth-only file triggers nothing, and a both-keys move discloses the
  MCP sign-out collateral. Same verification confirmed the good news: MCP
  OAuth persists per-project on the `.claude` volume, injected servers
  pick tokens up by URL, and creds are keyed by name+URL-hash (no stale
  inheritance behind a reused name).
- **IPv6 egress entries (bracketed).** The egress grammar accepts
  `[2001:db8::1]` / `[addr]:port` -- the RFC 3986 convention, parsed with
  the stdlib and canonicalized -- everywhere egress is spoken: the `egress`
  config key, `!` closures (portless still closes every port), skill
  declarations, and MCP remote urls (whose IPv6 endpoints previously drew
  a validation refusal). Both firewall helpers program the literals
  directly via ip6tables -- no resolution step, so a v6-less network can't
  misread a literal as unresolvable. Bare (bracketless) IPv6 is rejected
  with a pointer at the brackets. Hostname AAAA resolution already worked
  (getent ahosts); this closes the literal-endpoint gap.
- **`byre mcp add|remove|list`.** CLI sugar over the `[[mcp]]` vocabulary:
  `add` is add-or-update into the project's host-side config (`--global`
  for default.config), `remove` is closure-smart (deletes the layer's own
  block and/or writes `!name` when a lower layer or skill still declares
  it -- saying which), `list` renders the effective attributed set through
  status's own renderer. The interactive `byre config` editor gains a full
  MCP screen: this layer's declarations editable, inherited ones
  override-by-name, and skill-declared servers closable per entry.

## v0.4.0 -- 2026-07-14

- **Rootless Podman is supported (ADR 0032).** `byre develop` now
  mode-selects per engine: under rootless Podman (4.3+) it builds a
  generic-uid image and runs the box -- and every volume-filling helper --
  with `--userns=keep-id:uid=1000,gid=1000`, so files land owned by you
  exactly like the rootful bake. The firewall sidecar joins the box's own
  user namespace; deliver knows rootless engines only show your own boxes.
  Rootless Podman older than 4.3 keeps the previous refusal
  (`BYRE_ALLOW_ROOTLESS_PODMAN=1` override unchanged), and rootful
  Docker/Podman behavior is untouched. The whole gated integration suite
  (firewall included) runs and passes on rootless Podman;
  `BYRE_TEST_ENGINE` pins the suite to one engine on hosts with both.
- **Boxes now inherit the host's TERM and timezone.** `TERM` and `TZ`
  join byre's shipped `env_from_host` layer alongside git identity (`TZ`
  from the host's TZ var, else the `/etc/localtime` symlink's IANA
  name), so the box renders and timestamps like the terminal it was
  launched from. Same rails as before: visible in `byre status`, counted
  in exposure, disable-able per layer (`TERM = ""`).
- **`env_from_host` accepts `env:` and `tz:` sources (ADR 0031).**
  `KEY = "env:HOST_VAR"` passes a named host env var into the box (the
  reservation from ADR 0026, now deliberately designed); an absent host
  var sets nothing. Sources stay a closed scheme set -- a literal value
  belongs in `[env]`, and the validation error says so.
- **Skills can document the env vars they consume.**
  `[runtime.env_docs]` (`NAME = "one-line guidance"`) declares vars a
  skill reads but does not set -- an API key, a feature toggle. Pure
  documentation: nothing validates or warns, but the config editor's env
  screen shows each unprovided var as a dim suggestion row attributed to
  the skill, and enter prefills the add editor. `skill inspect` lists
  them as `env consumed`.

## v0.3.0 -- 2026-07-14

- **Egress closures and the `firewall-open` skill (ADR 0030).** `!host[:port]`
  entries in the `egress` key are now closures that survive the config
  cascade and subtract from the *derived* allowlist -- after skill egress
  unions in, so a config can finally say "claude minus statsig". Portless
  `!host` closes every port; `!host:port` just that one. The new
  `firewall-open` builtin enforces closures on an otherwise-open network
  (posture `open-denylist`: best-effort per-IP drops aimed at well-behaved
  telemetry clients -- the deny-by-default firewall remains the containment
  posture). Closures are never invisible: `byre status` prints them under
  every posture, and a subtracted allowlist entry shows as closed-by, not
  vanished. An unresolvable closure fails the launch (under an open network
  it would stay silently reachable beneath an "N hosts blocked" claim).
- **The firewall now fails closed on a broken IPv6 stack.** A netns with
  real (non-loopback) IPv6 interfaces whose `ip6tables` is unavailable used
  to skip the v6 rules -- leaving that entire side policy-ACCEPT under a
  deny-by-default claim. The launch gate now stays shut instead; the skip
  remains only for a truly v6-less netns, where there is nothing to leak.
- **The gated integration suite is agent-runnable and gates CI.** New
  coverage: the real launch path (ownership round-trip, fresh-volume uid),
  machine-volume sharing across projects (ADR 0017), concurrent worktree
  sessions (ADR 0009), fail-closed across `docker restart`, and the
  firewall-open pair. The suite runs in CI (and so in the release gate) on
  every push.
- **The firewall's IP-snapshot limitation is documented honestly**
  (SECURITY.md, README pointer, the skill's own docs): hostname grants pin
  the IPs resolved at launch, and on per-query-rotating resolvers a granted
  host can start failing -- closed, never open -- seconds after launch.
- **`skill inspect` shows a digest for bundled packages too** (computed
  from the embedded payloads -- the ADR 0029 deferral), so bundled and
  installed inspect output rank equally.
- **Generated Dockerfiles emit `HEALTHCHECK NONE` once, at the tail.** The
  tail placement means a raw block (skill Dockerfile lines,
  `dockerfile_post`) reintroducing a healthcheck still loses -- a probe
  would do network I/O before the launch gate lands -- and single emission
  stops buildkit's MultipleInstructionsDisallowed warning on every build.
- **Skill manifests are validated for mount/volume shape at load**, so
  `byre skill validate` green means the skill's grants can actually run,
  instead of a bad host path surfacing at the next develop. Config-side,
  host paths on mounts and seeds are checked at save (absolute or `~/`,
  no comma) for the same reason.

- **`~/.byre/AGENTS.md`: a byre-owned guide for host-side coding agents.**
  Every store-mutating command now lands (and keeps current) an agent
  guide at the store root: the directory map with per-entry write rules,
  the consent-document rule for `projects/<id>/byre.config`, the byre
  verbs to prefer over `mv`/`cp`, layering over provided packages instead
  of editing in place, and the version-control conventions (git at the
  `skills/<owner>/` level, never the whole store). byre owns the file --
  edits are overwritten whenever it differs from the running binary's
  copy. A pre-existing AGENTS.md that byre never wrote is preserved as
  `AGENTS.md.bak` before the takeover -- preservation is a precondition,
  never best-effort -- and a symlink at the path is replaced as a link,
  never written through.
- **`skill|template pack` output is now a fixed point of pack.** Re-packing
  a previously packed manifest (the documented publishing flow writes pack
  output over the primary in place) used to accrete a duplicate generated
  marker comment per round, and the source file's trailing-blank shape
  leaked into the emitted bytes -- identical payloads could pack to
  different digests. Pack now strips its own stale markers (only when
  attached to a `[[package.files]]` block; lookalike lines in strings or
  author comments survive) and normalizes trailing whitespace, so
  `pack(pack(x)) == pack(x)` byte-for-byte, digest included.

## v0.2.0 -- 2026-07-13

**Breaking:** the `codereview` and `devlog` skills moved out of the binary
(their bare names are retired; the error tells you the one-time install),
and the develop-time adoption prompt is gone in favor of `byre preset
apply`. Both migrations are automatic or one command -- details below.

- **Presets replace the adoption offer.** A repo-shipped config is now like
  `package.json`: cloning gives you a file, not a prompt. The conventional
  name is **`byre.preset`** (`byre.config` is reserved for the box's live
  consent document); a legacy repo `byre.config` still works with a rename
  note. `byre preset apply [<uri>|<path>]` is the one solicited flow: it
  validates the preset, walks you through installing any missing packages it
  references (each install gets its own grant summary and confirm --
  declining any still completes the apply honestly), shows the composed
  box's full grant review with a diff against your current config, and
  writes `byre.config` on confirm. `byre preset inspect` is the same review
  without the write. Drift is passive and legible: develop and status note
  "not applied" and "differs from the version you applied" (steady state is
  silent); the states derive from an `applied` marker recorded at apply
  time. **Migration:** the develop-time "adopt this byre.config?" prompt is
  gone; existing `adopted` records migrate to `applied` markers
  automatically (your history lands in the right drift state), and sticky
  `declined` records are deleted -- with no unsolicited prompt there is
  nothing to decline.
- **Skills are packages; `codereview` and `devlog` moved out of the binary.**
  Byre now has a real package model: bundled packages live inside the byre
  binary (immutable, `byre/*` ids, display mirror at `~/.byre/bundled/`),
  local packages are editable directories under `~/.byre/skills|templates/`,
  and installed packages are content-addressed snapshots acquired with
  `byre skill|template install <manifest-url> [--digest sha256:...]` --
  fetched, hash-verified per file, and inert until a box's config enables
  them. New verbs on both nouns: `install`, `uninstall`, `pack`, plus
  `inspect <url>` to review a package without installing. `[sources]` in a
  config records where its packages come from; missing packages print the
  exact install command.
  **Migration:** the `codereview` and `devlog` skills left the binary and
  live at github.com/pjlsergeant/pjlsergeant-byre-skills. Their bare names
  are permanently retired -- a config naming them gets the pinned install
  command in the error; install once per machine, then reference
  `pjlsergeant/codereview` / `pjlsergeant/devlog` in `skills`. `byre skill
  update` is a no-op stub (bundled packages update with byre itself);
  materialized copies under `~/.byre/skills/` from older releases are never
  loaded -- byre offers `byre skill archive-legacy` to move them aside.
- **Store honesty under failure.** A broken installed snapshot is repairable
  in place (the printed digest-pinned reinstall command re-lands the exact
  verified bytes, with consent) and stays removable; an installed id can
  never change kind; uninstalling one side of a contested id says exactly
  who -- if anyone -- provides the id afterwards. The passive preset drift
  check reads under the same size bound as `preset apply`.
- **Picker polish.** Description-only compatibility stubs (`devloop`,
  `grok-shared-auth`) are no longer offered in pickers -- there is nothing
  to enable; a config already naming one still shows it. Dev builds label
  bundled packages `bundled (devel)` instead of a pseudo-version string.
- **`docker-host` skill**: optional grant of the host's Docker daemon via
  its socket. Installs `docker-ce-cli` + compose + buildx from Docker's
  apt repo; mounts `/var/run/docker.sock`; runner probes the socket gid
  engine-side and injects numeric `--group-add` (no hardcoded gid; works
  on Docker Desktop and native Linux). New skill keys: `sock_groups`
  (attributed grant) and `containment` (warranty disclaimer on status,
  launch, adoption, and config UI -- multi-declarer renders all). Missing
  socket is an attributed warning, not a refusal (engine stays authority;
  Desktop host-stat false-negatives suppressed). Core plumbing:
  `BYRE_PROJECT` + `BYRE_WORKTREE` in every box; compose project name
  defaults to `byre-$BYRE_WORKTREE` so sibling worktrees do not collide.
  User-facing discussion: `docs/DOCKER-HOST.md`; design record: ADR 0027.
- **`env.d` hooks are pure env-setters, and `byre shell` now shares the
  agent's environment.** `env.d` hooks (which set launch-time environment)
  are contractually export-only -- any command, prompt, or file mutation
  belongs in `firstrun.d`. A baked `/etc/profile.d` shim sources `env.d`
  into login shells, so a `byre shell` session gets the same env.d-provided
  environment the agent does (e.g. `COMPOSE_PROJECT_NAME`, and the
  `claude-shared-auth` token). `claude-shared-auth`'s interactive
  stale-login remediation moved from its env hook to its firstrun hook
  accordingly. Design record: ADR 0028.

## v0.1.9 -- 2026-07-12

- **Config UI: ctrl+s and ctrl+q work from every screen.** ctrl+s saves the
  file from anywhere -- on the item and text editors it accepts the open edit
  first (an invalid item keeps its editor open and saves nothing), elsewhere
  it saves in place; save feedback shows on the screen where you pressed it.
  ctrl+q goes up one level from anywhere (screen -> form -> quit), with the
  usual unsaved-changes confirm at the top. In the raw-text overlay ctrl+s
  now writes the file too (it used to only stage the buffer).
- **`byre-codereview --continue` now actually resumes codex sessions**: the
  resume path passed `--sandbox`, which `codex exec resume` rejects, so every
  codex `--continue` silently fell back to a fresh review. The sandbox rides
  a `-c sandbox_mode` override instead (verified enforcing on resume).
- **`byre-codereview --reviewer claude`**: Claude joins codex and grok as a
  reviewer, driven headless (`claude -p`) with edit tools and subagents
  stripped and sessions resumable via `--continue`. Caveat, stated in the
  shipped context too: claude reviewing the claude agent's own work is a
  second pass, not a second opinion -- prefer a different-model reviewer
  when one is installed.
- **`byre-codereview --raw "prompt"`**: sends your prompt verbatim instead
  of the built-in review prompt. Enforcement flags, session resume, the
  tripwire, and the review log (tagged "raw") all still apply; the review
  policy is whatever your prompt says.
- **`byre-codereview` is its own skill** (behavior change for devloop users):
  the review script and its loop conventions moved out of the old devloop
  skill into a new `codereview` builtin. A box that wants the reviewer now
  enables `skills = ["codex", "codereview", ...]`; the dev-workflow half
  (conventions, diary, scratch volume) stays behind in what is now the
  `devlog` skill (renamed in this same release -- next bullet). The two
  skills share the devlog dir without depending on each other.
- **The devloop skill is now `devlog`**: the dev-workflow skill (diary,
  devlog dir bootstrap, scratch volume) is named for the devlog dir it
  curates -- devloop-the-skill next to devlog-the-dir was a two-letter
  confusion generator. Swap `devloop` for `devlog` in your `skills` lists;
  a no-op stub keeps configs naming `devloop` resolving (they launch, but
  contribute no diary/conventions/scratch until renamed -- the stub's
  description says so). Scratch volumes are keyed by volume name, so a
  renamed box picks its data straight back up.
- **Upgrading through both changes above takes two steps.** (1) Run
  `byre skill update`: a store materialized before this release still
  holds the old full devloop -- its `byre-codereview` would silently win
  over the new skill's at rebuild and keep recreating `.devloop/`, and
  the rename stub is not automatic either (materialization never clobbers
  an existing store copy); the update swaps in the stub and installs
  `devlog`. (2) Edit each config's `skills` list: `devloop` -> `devlog`,
  and add `codereview` wherever you want the reviewer -- the update can't
  do that for you, and until it's done the stub means those boxes launch
  without diary/conventions/scratch.
- **`.devloop/` is now `.byre-devlog/`** (breaking, by design): the
  self-ignoring working-tree dir for the agent diary and review log is named
  for byre, not for one skill (glossary: "devlog dir"). There is no automatic
  migration -- an existing `.devloop/` is never read, moved, or deleted;
  rename it by hand (`mv .devloop .byre-devlog`) to keep its history, and
  note a box built from a pre-rename image recreates `.devloop/` until its
  next rebuild.

## v0.1.8 -- 2026-07-12

- **Consent surfaces stop under-stating scope** (doctrine audit,
  2026-07-12). The adoption review's ⚠ summary now covers every Grant
  class: machine-scoped volumes -- the shared-credential shape, the one
  grant that crosses project scope -- get a bold-yellow line whether
  declared by the config or a skill (skill volumes never surfaced at
  all before), ports get a line, and egress entries always appear with
  their honest live/inert status under the resolved posture. The global
  config editor's offered-egress action stops saying "Open in this
  project" while writing default.config: in --global mode it reads
  "⚠ Open for every project on this machine" and the confirmation
  names the file and both undo routes.
- **env_from_host: the host git identity becomes visible, overridable
  config** (ADR 0026). The GIT_AUTHOR/COMMITTER_* passthrough was
  invisible plumbing; it is now byre's shipped default layer of a real
  config key (`env_from_host = { KEY = "git:<config-key>" }`, `""`
  disables a key, explicit `[env]` beats it; `env:` sources are
  reserved and rejected). Counted in the launch exposure tally, one
  attributed `Host env:` row in `byre status`, read-only rows in the
  config editor's Env screen, and flagged at adoption when a proposal
  asks for anything beyond the shipped defaults.
- **Onboarding: explicit beats implicit** (doctrine audit). A non-TTY
  partially-flagged onboarding errors (naming both flags and `none`)
  instead of silently writing your machine favourite into a new
  project's config -- a favourite is what Enter means, and a pipe has
  no Enter. The new tri-state `--shared-auth` flag answers the offer
  for automation (yes opts the box in via its own byre.config, loudly
  refusing agents with no ready companion). And `"none"` is now a
  stored answer that WINS: a template's `agent` can no longer silently
  override a project's explicit no-agent choice.
- **The config UI's Volumes screen sweeps every installed engine** --
  one row per engine copy, clears exactly the row's engine, and says
  the clear is engine-local when both docker and podman are installed
  (the advertised machine-volume delete route could previously leave a
  live login on the engine your config didn't name).
- **Legibility batch**: the --global editor files template/agent under
  ONBOARDING FAVOURITES (they prefill the picker; they configure no
  box) and drops the false "(primary agent)" locked row -- enabling an
  agent's skill machine-wide via the global Skills screen now actually
  works; shared-auth firstrun hooks say aloud when they promote a
  per-box login to the machine credential or replace a fork; devloop
  warns and stands down instead of silently destroying a non-directory
  `.devloop`; assorted doc drift (firewall base list is offered, not
  unioned; real `byre status` output in ARCHITECTURE; grok restored to
  the agent lists).

- **The shared-auth offer is per box; the saved answer is a favourite,
  never a grant** (ADR 0025, rescoping v0.1.7's ADR 0024). Every box's
  onboarding asks "Opt this box into <agent> shared credentials?": yes
  puts the companion skill in **this project's** `byre.config` `skills`
  (the same representation as a hand-enabled skill, written in the same
  atomic byre.config creation) -- the only grant the answer ever makes;
  no writes nothing. Saying yes to "Save these as your default for new
  projects?" saves the answer alongside the template/agent favourites
  (the picker-owned `shared_auth` list): the next box's offer then
  prefills [Y/n], so opting in costs one Enter -- but every box still
  gets its own question and its own byre.config entry. The picker never
  writes `default.config`'s `skills`; that stays a deliberate hand-made
  (or `byre config --global`) machine-wide grant, and is the one thing
  that suppresses the offer (the cascade already covers the box). This
  replaces v0.1.7's behavior, where one project's answer silently set a
  machine-wide default: a "y" enabled the companion for every future
  box and an "n" was a permanent never-ask (`shared_auth_declined` --
  now vestigial: still parsed, read by nothing; old decliners are
  simply asked again per box, default No; an old machine-wide "y" keeps
  working as the hand-grant it is). Unrecognized input at a prefilled
  offer never opts in, and answering `i` ([y/N, i for info]) prints exactly what
  each answer writes -- scopes, the companion skill's name, the save
  question's prefill-only effect -- then re-asks.

## v0.1.7 -- 2026-07-12

- **`byre config`: ctrl+q quits the form** (pairing with ctrl+s save), and
  the dirty-quit confirmation now arms and confirms on any quit key --
  esc, ctrl+c, or ctrl+q; the banner names all three.
- **Onboarding offers shared auth** (ADR 0024): when the first-run
  picker's chosen agent has a ready shared-auth companion skill (one
  declaring the new `shared_auth_for` key -- claude and codex today),
  it asks "Share one <agent> login across all byre projects on this
  machine (<agent>-shared-auth)? [y/N]" once. Yes enables the
  companion machine-wide (`skills` in `~/.byre/default.config`, written
  surgically -- comments preserved, every edit re-parsed and verified
  before writing); no is remembered in the picker-owned
  `shared_auth_declined` list, so the offer never nags. The offer
  follows the agent question directly (before "save as default"), and
  all answers are collected before anything is written -- Ctrl-D
  anywhere in the picker aborts with no side effects. Fully-flagged
  onboardings (`--template` + `--agent`) keep their zero-prompt
  contract and are never asked. Gemini (OAuth gate-pending) and grok
  (retired, ADR 0023) deliberately don't declare the key and are never
  offered; existing installs pick the offer up with `byre skill update`.
- **grok-shared-auth RETIRED** (ADR 0023). The symlinked-credential design
  failed its field gates: grok rotates a single-use refresh token every ~6h
  and writes via temp+rename, so the shared copy forks, dies, and the
  skill's every-launch heal then clobbered working per-box logins with the
  dead credential. The skill is now a resolvable no-op stub (configs naming
  it still launch; the picker shows the retirement); the grok skill's login
  hook removes any symlinked auth.json, healing damaged boxes at next
  launch. Grok logs in per project -- that path is unaffected and correct.
  Rebuild designs (auth broker on `GROK_AUTH_PROVIDER_COMMAND`; watcher +
  refresh jitter) are parked with their gates in
  `wip/grok-shared-auth-v2-designs.md`; mechanics and field evidence in
  `docs/AGENT-CREDENTIAL-MECHANICS.md` §6. Ride-along corrections: the
  "~7 days" grok token lifetime in hooks/messages was wrong (~6h access
  tokens, silent refresh), and `XAI_API_KEY` is a fallback the stored login
  SHADOWS, not an override (vendor auth guide).
- **Lifecycle correctness batch** (2026-07-11 external-review triage):
  - `develop` now creates the session container **under the setup lock**
    and starts it after release, closing the window where a concurrent
    `byre reset`/`forget` saw no live session and wiped freshly seeded
    volumes (or the store) from under a launching session. Cleanup
    commands see containers in every state: a created-but-not-started
    container is a develop's ownership marker -- they remove it
    (forcelessly, so a session that started meanwhile aborts them) and
    that develop's start fails loudly instead of launching against
    wiped state. Sibling-worktree sessions stay concurrent.
  - `reset`/`forget`/`rehome` now inspect **every installed engine**
    (docker and podman), not the configured one: an engine switch or a
    broken config could previously make `forget` clean docker, find
    nothing, delete the store, and strand all podman state -- a false
    "completely removed". Listings are labeled by engine when both are
    installed; `forget` refuses to delete the store if either engine
    can't be queried or cleaned.
  - `rehome` now migrates the **stored config and adoption records**
    alongside volumes (conflict-checked, never clobbering the new id's
    own config) and retires the old id's image and store dir on
    success -- previously the old store haunted `byre rehome`'s
    candidate list forever and a store-only config was silently
    orphaned.
  - Config adoption writes atomically (`AtomicWrite`, like every other
    config writer) and is serialized under the setup lock; the proposal
    is re-read after review and adopted only if it still holds the
    reviewed bytes.
  - Skill resolution rejects a second `netns_init` (the launch gate is
    opened by the hook's own script, so a second hook could run after
    the agent was already released) -- same stance as the single
    `network_posture` rule.
  - `develop` **refuses rootless Podman** instead of warning (the
    baked-UID ownership model is known-broken there);
    `BYRE_ALLOW_ROOTLESS_PODMAN=1` overrides with the warning kept,
    mirroring `BYRE_ALLOW_ROOT`.
  - Port `interface` values must be canonical IPv4 literals; hostnames,
    IPv6, and colon-bearing strings now fail validation instead of
    failing (or changing meaning) inside docker's `-p` grammar.
  - Honest picker descriptions: gemini is labeled EXPERIMENTAL (its
    autonomy flag/auth flow are still unverified), and grok-shared-auth
    is labeled BROKEN pending its API-key rebuild (its symlink design
    failed the field gate).

## v0.1.6 -- 2026-07-11

- **`byre completion --install` removed** (added earlier in v0.1.5,
  walked back the same day): the recommended setup is now one line in
  your shell's startup file -- `eval "$(byre completion bash)"` and
  friends, shown in `byre completion --help`. It regenerates at shell
  startup (~3ms), never goes stale across upgrades, works without the
  bash-completion package (the script carries its own fallback), and
  byre writes no files into shell-managed directories. If you ran
  `--install` while it existed, the written script keeps working --
  delete the path it printed whenever you switch to the eval line.

## v0.1.5 -- 2026-07-11

- **New `byre deliver`** (ADR 0021): get files from the host into a running
  box in one move -- `byre deliver report.pdf` streams into the box's new
  `/inbox` and puts the in-box path on your clipboard, ready to paste into
  the agent prompt. Plain `byre deliver` delivers your *clipboard*: it
  samples what's on offer (files, image, text -- types only, never content),
  waits for a paste gesture (Ctrl-V reads images and copied files directly;
  dragging a file onto the window delivers that file), and confirms kind and
  size, never content. `-` streams stdin (`--name` names it). byre's first
  machine-scoped verb: it finds your running box from anywhere (unique
  `--box` prefix, cwd match from any subdirectory, sole session, or an
  interactive picker), across docker and podman, only boxes you own
  (`--skip-uid-check` widens). Names are preserved and collisions
  uniquified, never overwritten; directories deliver recursively as one
  path; every landed path prints to stdout (the machine contract) with the
  clipboard as best-effort garnish (pbcopy/wl-copy/xclip, OSC 52 over SSH,
  `--no-clip` to skip). The inbox dies with the box -- re-deliver, it's one
  command. Boxes built before this release need one rebuild to gain
  `/inbox`. User guide: docs/DELIVER.md.
- **New `byre deliver --install-app`**: generates the deliver app -- a
  "Byre Deliver" Dock/Finder drag target and a right-click "Deliver to
  Byre" Quick Action on macOS (assembled locally by `osacompile` from a
  readable AppleScript source shipped inside the bundle -- nothing
  prebuilt, nothing to notarize), a `.desktop` launcher on Linux. Drop
  files on it, or open it plain to deliver the clipboard; outcomes
  arrive as OS notifications (which no-TTY graphical launches of
  `byre deliver` now use generally). Re-run after moving the byre
  binary; `--box` bakes a fixed target; uninstall by deleting the
  printed paths. Regeneration never clobbers a same-named artifact
  byre didn't write. **macOS is the tested platform for the graphical
  layer; on Linux the `.desktop` launcher, graphical picker, and
  notifications are experimental and unverified across desktop
  environments -- the terminal `byre deliver` flows are the supported
  Linux path.**
- **Tab completion + restructured help** (ADR 0022): the CLI now rides
  cobra. `byre completion bash|zsh|fish|powershell` prints a completion
  script covering every command and flag, and `--install` (all but
  powershell) writes it where your shell will find it and prints the
  path -- byre never edits shell rc files; when zsh needs one fpath
  line, it prints the line instead. Help gained `Flags:` sections and
  `byre help <command>`; `--flag=value` now works everywhere. Exit
  codes and command behavior are unchanged; error and usage wording
  shifted to cobra's shape.
- **`byre rehome` validates the old id**: a malformed id (anything byre
  couldn't have generated) is refused up front instead of being used as a
  store path component.
- **Security docs sharpened** (external-review follow-up): SECURITY.md now
  states plainly that a skill is trusted code (enabling one hands it the
  box) and that config `env` values are baked into image layers -- with a
  matching don't-put-secrets-in-env warning in the README.
- **claude-shared-auth now offers the shadowing-login fix**: when a leftover
  per-project `/login` credential sits alongside the shared token (the
  combination that 401s the box ~8h later), an interactive launch now asks
  to move `.credentials.json` aside (default yes) instead of only warning.
  Non-interactive launches keep the warn-and-leave behavior.

## v0.1.4 -- 2026-07-08

- **Deny-by-default now means it** (ADR 0020, behavior change): a firewalled
  box opens your agent's own API endpoints and *nothing else*. Git hosting,
  apt mirrors, and language registries -- previously auto-open -- are now
  **offered, not open**: new `egress_offered` key (templates and skills
  declare doors; always inert), shown in the config UI's Egress screen as
  closed switches, one press writing the entry into your own `egress`.
  Expect `git`/`apt`/`go get`/`npm install` to hang on a fresh firewalled
  box until you open their doors -- that's the firewall working.
  (`storage.googleapis.com` is gone entirely: Go's proxy serves content
  directly, and a blanket GCS allowance was an exfiltration-grade hole.)
- **New `egress` config key** (ADR 0019): extra firewall-allowlist entries
  as first-class config -- `egress = ["internal.example.com", "api.stripe.com:8443"]`
  -- unioned across cascade layers like every other list (`!entry` removes),
  shown in the config UI's GRANTS section and in `byre status`, attributed.
  Inert without a posture skill, and the UI says so. **`FIREWALL_ALLOW` is
  retired**: the firewall no longer reads it -- move any value into `egress`.
- **New `byre ejectfirewall`**: prints the firewall sidecar byre runs at
  launch as a standalone script, so leaving byre no longer means leaving
  the walls. With the firewall enabled, `byre dockerfile` and
  `byre dockerrun` now explain the launch gate an ejected image would
  otherwise die at, and the gate's failure message points the same way.
- New `docs/EJECTING.md` + a "Stop using byre?" How-do-I: leaving byre is
  `byre dockerfile` + `byre dockerrun` (+ `byre ejectfirewall` if
  firewalled).
- Config UI fixes: frames now clip to the terminal width (an over-width
  row used to corrupt the repaint and strand stale rows from the previous
  screen), and the item editor's title no longer mangles "Egress".

## v0.1.3 -- 2026-07-08

- **The `byre config` list screens now tell the truth about the whole
  cascade** (ADR 0018): Packages, Env vars, Extra mounts, and Ports show
  the effective merged state -- inherited entries tagged `(default)` /
  `(template:x)`, skill-contributed mounts and env shown read-only as
  `(skill:x)` -- while every edit still writes only the file being
  edited. Enter on a row opens a small action menu offering exactly
  what that row supports (Edit, Delete, Override here, Remove in this
  project, Restore) with a where-it's-set line; `e`/`d` accelerate the
  same actions. Form summaries count effective state too
  (`3 packages (2 inherited)`).
- **Every cascade list now has an off-switch**: `apt`/`npm_global`
  accept the same `!name` removal marker as skills, mounts, and
  volumes; ports gain `remove = true` (keyed by container port alone --
  a port has no name for `!` to ride). Env stays override-only:
  shadow an inherited key's value, including with empty; unset is
  deliberately deferred.

## v0.1.2 -- 2026-07-07

Shared agent logins, and a rebuilt README.

- **Log in once per machine, not once per project** (opt-in): enable
  `claude-shared-auth`, `codex-shared-auth`, or `gemini-shared-auth`
  alongside your agent and one login covers every byre project on the
  machine. byre still reads and copies nothing from your host --
  the credential lives in a shared Docker volume that `byre reset` /
  `byre forget` deliberately never touch (they tell you so, and how to
  delete it on purpose). Gemini note: the API-key path is verified;
  OAuth sharing is still gated (see the skill's description).
- If a box adopting the shared Claude login already had its own
  `/login`, the leftover credential quietly shadows the shared token
  and the box starts failing with 401s about 8h later (Claude prefers
  the stored login and stops refreshing it -- while claiming env-token
  auth). byre now warns at launch when it sees the combination and
  names the one-command fix.
- New `[[volumes]]` grammar: `scope = "machine"` -- one volume per user
  per machine, shared by every project that declares it.
- Skills can carry a one-line `description`, shown in the `byre config`
  skills screen so similar names are tellable apart.
- The `byre config` skills screen now shows INHERITED skills (enabled by
  `default.config` or the template) as on, marked "(inherited)" -- they
  used to render unchecked, which read as off. Toggling one writes the
  cascade's `!name` off-switch into the project layer, and the form's
  skill count now reports the same effective state the checkboxes show.
- Gemini fixes: logins now survive rebuilds (gemini encrypts its
  credential against the hostname; byre boxes now have a stable one),
  and the untrusted-folder and 256-color warnings are gone.
- `byre-codereview` now works in non-git folders.
- New `docs/SECURITY.md`: the security model, stated plainly.
- README rewritten post-release: honest contract renamed to "What's
  boxed, what isn't", toolkit section rebuilt, Homebrew line added
  (the tap itself may lag the release).

## v0.1.1 -- 2026-07-06

First version to actually ship: v0.1.0's release run was (correctly)
refused by the CI gate.

- Fix two seed tests that assumed a real `~/.claude` on the test host.

## v0.1.0 -- 2026-07-06

First public release.
