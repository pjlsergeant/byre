# TODO

**This file is authoritative.** It is the single source of truth for what is
open and what was consciously dropped -- and it is *edited directly* to set
direction: whatever this file says the TODO is, that IS the TODO. Agents:
re-read it at the start of a session, and keep it live. Finished and dropped
items are *removed* and take their rationale with them -- git history is the
archive. Don't restructure it unprompted. Rationale lives in the ADRs and
docs linked per item; when one of them disagrees with this file about status
or scope, this file wins.

Every item carries a t-shirt size -- (XS), (S), (M), (L), (XL) -- estimating
effort to ship, and the list is ordered smallest-first. **Order and size say nothing
about importance**; the file deliberately carries no priority signal. Keep
items to 2-3 lines: what it is, who/when if it matters, one pointer to where
the rationale lives.

## Open

- [ ] (XS) **Bound the stdout read in the runner's capture path** (codex
  review 2026-10-04, unobserved): `captureBoundedInExec` (runner.go ~918)
  reads stdout before `cmd.Wait()`, so an engine subprocess that leaves the
  process group holding stdout can outlive any timeout. Same fix shape as
  `boundPipe` in internal/commands/procgroup.go.

- [ ] (XS) **Add form keeps a fixed validation error on screen** (field QA
  2026-11-06, F2): in Claude Skills add, the ✗ for a bad name stays after the
  name is corrected; Enter still accepts. Other add forms unchecked. Report:
  `~/scratch/qa-v1.14.0.md`.

- [ ] (XS) **Backup preview's reason is untrue for unused machine volumes**
  (field QA 2026-11-06, F3): "the destination binds its own machine-scoped X"
  prints for volumes the project never bound. Listing them is deliberate; the
  sentence is the fault. Report: `~/scratch/qa-v1.14.0.md`.

- [ ] (XS) **`byre context add`/`remove` cycles pile up blank lines** at the end
  of the config (field QA 2026-11-06, F4). Cosmetic. Report:
  `~/scratch/qa-v1.14.0.md`.

- [ ] (S) **A Build files path with a space breaks the build** (field QA
  2026-11-06, F1; also in v1.13.0): the editor and `byre status` accept it, then
  the builder fails with a raw error, because `gen.CopyLine`'s `%q` form splits
  on whitespace. Skill `files` share the emitter, untested. Report:
  `~/scratch/qa-v1.14.0.md`.

- [ ] (S) **Bring QA-PLAYBOOK.md up to v1.14.0** (field QA 2026-11-06, S1-S10):
  nine recipes have stale expectations, and `byre build`, `preset apply --yes`,
  `requires`, no-terminal logins, the claude env credential and the trixie base
  have no journeys; `byre rebuild`'s pull is proven only to exit 0. Report:
  `~/scratch/qa-v1.14.0.md`.

- [ ] (S) **Retire the shared_auth legacy parser arms when their warnings go
  quiet** (ADR 0049 #1/#2, amended policy): the write side and the warning
  channel shipped 2026-08-23; the array and top-level parse arms
  warn-and-keep-working until Pete calls the drop per path.

- [ ] (XS) **`BYRE_SCRATCH` -> prefix-free rename** in
  `/home/dev/pjlsergeant-byre-skills` (2026-07-29, the out-of-tree remainder of
  the shipped state-model worklist): two sites (`skills/devlog/skill.toml:15`,
  `skills/devlog/context.md:12`), plus the published-package tail -- version
  bump, repack, new digest, `[sources]` pin in this repo's `byre.preset`. Same
  shape as the `INTTEST_*` rename. It is why status shows the devlog skill's
  scratch path as a cautiously-treated reserved key.

- [ ] (S) **Understand skill-required environment values** (Pete, 2026-09-08):
  trace and document how a skill can currently say that an environment value
  must be supplied, including what `[runtime].env` and `[runtime.env_docs]`
  actually guarantee. Bring any gap and design choices back to Pete before
  specifying or implementing a change.

- [ ] (S) **GitHub build attestation on releases** (Pete, 2026-09-05): pull
  ADR 0051's deferred trigger early -- the no-key-management option the ADR
  itself names. Checksum wording stays honest (transport integrity); this
  adds provenance. Signing/SBOM remain not done.

- [ ] (L) **Filtering DNS resolver sidecar** (Pete, 2026-07-14; promoted to
  Open 2026-09-05): a resolver byre runs in the box's DNS path, so denials
  are seen as NAMES, not IPs -- it closes the documented DNS-tunneling hole
  (firewall.sh v1 note) and is where denial VISIBILITY (a `byre denials`
  view, counts in status) lands. Design: `wip/filtering-resolver.md` (v11,
  unratified); NEXT STEP is its build-gating probes (Docker Desktop wiring,
  Podman log rotation), not the build. An interim counter-reading tier
  (iptables -vnxL via a post-hoc root helper) was considered and REJECTED
  2026-07-14 -- don't re-propose it; build this instead.

- [ ] (L) **Service sidecars** (Pete, 2026-07-12; promoted 2026-09-05): config
  declares containers byre runs beside the box (postgres, redis, ...) and
  networks in -- the agent gets endpoints, never the daemon. Covers the
  compose-deps case without the docker-host grant. Rides the companion-
  container rails the resolver establishes: read that design for whether it
  already generalises before writing a sidecar design.

- [x] (L) **Box export / import** (Pete, 2026-09-08): shipped 2026-10-02 as
  `byre backup` / `byre restore` (ADR 0059; the `wip/backup-restore.md`
  design absorbed and deleted, git history keeps it and the retired v5
  export/import design). Config byte-for-byte with `--no-credentials` the one
  rewrite, every project volume by default with `--no-volume` to drop one,
  restore proves the base image then pours volumes from it and builds
  nothing. Gated round trip green on Docker and Podman in both directions.
  Logged follow-up, not part of this unit: an editor-style backup form
  (flags only in this cut).

- [ ] (L) **SSH-agent-backed project credentials** (Pete, 2026-09-08): let a
  credentials identity be keyed to a specific key offered by the user's SSH
  agent, without copying the private key into byre custody. Specify selection,
  missing-agent/key behavior, rotation, and passphrase coexistence. ADR 0057.

- [ ] (M) **A symlinked `default.config` or layer file stops being a symlink on
  the first byre save** (found 2026-12-20, plan review for global
  credentials): reads follow the symlink on purpose ("a dotfiles symlink is
  the user's own arrangement", `TestLoadFollowsSymlinkedDefaultConfig`), but
  every save publishes by rename, which replaces the link with a plain file
  and leaves the dotfiles copy stale, with no message. Read from the code,
  not run. Decide how byre treats symlinked host-owned config files in
  general (write through, refuse, or say so at save), then do it for every
  writer. Left alone by the global-credentials work on purpose. Includes
  the config editor's `^e`: it used to depend on the text editor (some
  write through a link, some replace it); since `^e` edits a copy that
  byre publishes, it always replaces the link, as `^s` does.

- [ ] (M) **A multi-line `[env]` value does not arrive in the box intact**
  (found 2026-12-20, plan review for `^e` on env values; read from the
  code, not run): the config accepts it, but the Dockerfile generator
  writes `ENV KEY=%q` (`internal/gen`), and Docker is believed to read the
  resulting `\n` as a backslash and an `n`. The env item editor also turns
  line breaks into spaces when it opens such a value. First confirm with a
  real build on Docker and Podman. If a Dockerfile `ENV` cannot carry a
  line break at all, the fix is a delivery decision (hand such values
  over at launch instead of through the image) and wants its own plan;
  the editor then needs a multi-line view for existing and inherited
  values. `^e` on an env value refuses a line break until then.
  Credential rows already carry multi-line values intact.

- [ ] (S) **Credential writes can make a config file larger than byre
  reads** (found 2026-12-21, review of the editor's oversize-save
  refusal): the editor's `^s` and the commands that share its writer
  (`mcp add`, `context add`, `claude-skill add`) now refuse a result over
  1 MiB, but `byre credentials set` and a credential accepted in the
  editor write through their own path (`writeCredTarget`) with no size
  check. A value can be 256 KiB, so a few large ones, or one added to a
  file already near the limit, write a file byre then refuses to read.
  Fix: the same refusal there, or one check in the shared atomic write.
  Preset apply was not traced.

- [ ] (M) **`byre config` hangs on a very long single line of
  standing-instructions prose** (field QA 2026-12-21, 7b118242,
  reproduced twice): Instructions → add → `^e` with an editor that
  returns 1.2 MB on ONE line freezes the editor at full CPU; no key,
  quit included, gets through and it has to be killed. Nothing is
  written, the session's unsaved edits are lost. A stack dump put the
  main goroutine in `configui.wrapLine` ← `proseBlock` ← `viewItem`.
  The same volume as 15,000 short lines loads at once and the save is
  refused for size as designed. Older than the `^e` work: the wrap is
  unchanged and the handoff never capped a line.

- [ ] (S) **The box prompt is indented after a credential is delivered**
  (field QA 2026-12-21, four launches of four): after `byre:
  credentials: delivered.` the first `dev@…` prompt starts at column 29;
  launches with no credential start at column 0.

- [ ] (S) **`byre config` prints `byre: wrote <path>` for a session whose
  only save was refused** (field QA 2026-12-21, `^e` moved-file step and
  the global-credential moved-file step): another process changed the
  file, so the open-time and quit-time bytes differ and the exit line
  credits this session. The playbook's observation note covers the byte
  comparison but not this case.

- [ ] (S) **The passphrase modals cut off the global-write warning** at
  120 columns (field QA 2026-12-21): `…every project on this machine
  takes…` and no more, so the clause about every launch asking for the
  passphrase is missing from the create and rekey modals. The form
  shows the line whole.

- [ ] (S) **QA-PLAYBOOK corrections from the 2026-12-21 pass**: `^e`
  round-trip step 4, the Packages row shows `1 package` (jq is inside
  the screen); global-credential step 1, the modal does not show "the
  same line" (entry above) and the lock is `$BYRE_HOME/default.lock`
  under an override; step 3, `Override here` opens with Source on
  `[credential]`. Also add the long-single-line probe above once fixed.

- [ ] (S) **Exclusive volume vs a sibling launched BEFORE the declaration**
  (field QA 2026-08-14, reproduced 2026-09-05): QA-PLAYBOOK worktrees 5a
  says main develop must REFUSE while a live worktree box exists after an
  `exclusive` volume is added; byre allows it when that sibling's launch
  record predates the volume (it does not mount it), and refuses only once
  the sibling relaunches with the new cascade. Pete rules: either the recipe
  gains a "relaunch the sibling after the edit" precondition, or develop
  treats a live sibling as a prospective holder (ADR 0054 reads records,
  never config -- that is the line to weigh).

- [ ] (M) **`[sources]` has no editor row (P0 hole)**: nothing in byre
  authors a preset's `[sources]` rows or bumps a digest, and `preset apply
  --yes` (ADR 0063) leans on them. Shape: the Skills screen plus the
  digest-fetch flow.

- [ ] (M) **Nobody reaps orphans in an interactive box**: the launcher execs
  the agent CLI as the container's PID 1, and a node/rust CLI never reaps
  reparented children, so every orphaned helper stays a zombie until the
  container dies (the dev box held 7138 after five days; a test probe that
  walks /proc went from 1 s to 27 s). A bash PID 1 reaps them. Options:
  engine `--init` (tini) on the run line, or the
  launcher staying PID 1 as a reaper and exec'ing the CLI as its child
  (changes who receives the terminal's signals; check the TUI path).
  Seen 2026-11-03.

- [ ] (M) **Site demos: make them look right, then wire them back in**
  (parked 2026-07-18, Pete: "quite far from how I want them to look";
  the rest of the site is done). The pipeline is BUILT and in-tree --
  BYRE_DEMO_REC=1 scenarios (internal/tuitest/demos_test.go), player +
  shortcode + fonts (site/static/vendor) -- but casts are not recorded,
  all slots render invisibly, and CI's recording steps are removed (git
  history of site.yml/ci.yml has the working wiring). The gap is
  presentation: scene pacing, framing, what each demo shows. Revive =
  polish the scenarios, restore the two workflow blocks, re-place the
  {{</* demo */>}} shortcodes. Media tier after: the VM-recorded casts
  (hero clip on the landing, firewall, worktrees). Two repositioning
  requirements (2026-07-29): the hero clip's storyboard must visibly
  show comfort (familiar tools present, agent already authenticated),
  not only develop → Claude; and on the landing, config-tui-walk
  REPLACES the TUI section's curated text block in place -- one moving
  embed per section, never stacked.

## Standing

Disciplines and tripwires, not tasks.

- **Status/marketing lockstep (PLACEMENT.md P9 -- sweep this list, not memory):** the
  surfaces carrying real byre output, re-verified when that output changes:
  - `byre status` block (status.go): README "Quickstart",
    site/content/docs/quickstart.md -- identical blocks.
  - develop launch banner: README hero console block, site landing
    (site/content/_index.md) hero block.
  - `byre config` console block (configui form): README "Change the box
    in seconds", site landing -- identical curated blocks, captured from
    the real editor (tmux capture-pane against a seeded store).
    Re-verify when the form's sections or footer keys change.
  - install commands: README hero + "Install" (brew, blessed), site
    landing hero (brew), site/content/docs/install.md (all routes).
  - How-do-I tldrs: README index and site cookbook are verbatim-identical
    per entry (PLACEMENT.md P6); grep "tldr:" in both when a recipe changes.
  - commands table: generated -- TestCommandsPagePinsSiteFile enforces,
    regenerate with `go run ./cmd/byre commands-page`.
  - demo casts: PARKED, none published (see the Site item). Scenario
    inventory when they revive: config-tui-walk, quickstart-picker-status,
    deliver-paste-flow, completion-tab-walk (internal/tuitest/
    demos_test.go); VM-recorded tier (hero, firewall, worktrees) after.
- **Post-launch why-not tripwire (2026-07-29):** the comparisons live
  on getbyre.com/why-not; README and landing carry only the one-line
  thesis + pointer strip. If "how is this different from X" becomes the
  recurring cold-reader question, the strip was not enough -- a summary
  table returns to the README.
- **`internal/commands` is never carved (2026-07-16, supersedes the
  carve-as-you-touch tripwire):** commands is the thin adapter layer —
  domain logic lives in domain packages, commands files hold Streams-glue
  only. The reviewable invariant: when a commands file accumulates real
  logic, the LOGIC moves to a domain package; the package itself is never
  split. Full rationale in the package comment (commands.go).

## Maybe someday

Stuff Pete has nixed from the todo list. Not quite WONTFIX, but not something I
plan to get to any time soon:

- [ ] (S) **shared-auth field gates: gemini + grok** (parked long-term
  2026-07-17; opencode's two gates closed same day via the agent-contract
  tier). Two live checks, each needing Pete + a real login host-side; each
  flips `companion_for` -> `shared_auth_for` in the skill's skill.toml on
  pass. Runbooks: docs/QA-PLAYBOOK.md, "shared-auth field gates" journey.

- [ ] (M) **Private-https package fetch.** `skill install` has no auth story
  for private hosts (deferred from ADR 0029); design tokens/netrc/redirect
  interaction with the origin-pinning rules before building.

- [ ] (M) **Drag-and-drop into the boxed terminal.** Mostly superseded by
  `byre deliver`; what remains is drop-directly-onto-the-running-terminal
  ergonomics. Needs a design pass: path translation, outside paths as a
  grant question, per-terminal drop behavior.


## Parked / consciously not doing

Decided negatives, recorded so they don't get re-raised. Rationale lives in
the docs cited and in git history.

- **Secret-manager seed backend** -- host-path + config-literal covers the
  single-user case. If revived: the seed-source model reserves a
  resolved-reference kind; don't hardcode new paths to "path".
- **Automatic volume migration** for the baked-UID upgrade -- no-op in
  practice; recovery is `byre reset` + re-login (documented).
- **run_args `--user`/`--userns` detect-and-warn** -- author-only footgun;
  one-sentence spec caveat instead of code.
- ~~**Machine-wide `shared` volume scope**~~ -- REVERSED by ADR 0017;
  machine-scoped volumes shipped with shared auth.
- **Hardening the project store against a --self-edit agent** -- reverted
  (0f35743); `--self-edit` means trusting the agent with the host, full
  stop. Reviewers WILL re-find this class -- don't re-fix. CARVE-OUT
  (2026-07-19): byre must still never let agent-writable state amplify
  into host actions BEYOND the grant -- a self-edit agent redirecting
  byre's OWN host-side writes/deletes outside the mounted store (the
  build-context symlink escape) is a confused-deputy bug, fixed, not this
  parked class. The line: inside the grant is the agent's; byre becoming
  a lever on the host beyond it is not.
- **Runtime-only env** -- no security value under the threat model (images
  never leave the machine; daemon access is root-equivalent; documented in
  the security model, site/content/docs/security-model.md). If revived it's
  build-cache QoL and needs a build_env story.
- **Agent `command` argv validation** -- documented as a deliberate shell
  fragment instead (security model, "A skill is trusted code"); typed-field
  allowlists are legibility, not containment. Don't re-fix.
- **Structured (field-addressable) config validation errors** -- shared
  predicates + `ValidateLayer` is the completeness gate; prose errors
  attribute well enough. Revive trigger: a consumer needing attribution
  WITHOUT an open editor.
- **Path nannying** (refusing dangerous dirs) -- "a knife needs to be
  sharp"; Pete runs byre on `~/.byre` itself.
- **claude-pod feature steals** -- reviewed, nothing adopted, no public
  mention.
- **Qualifying the README headline** ("without risking the farm") -- Pete,
  2026-09-05: the H1 stays, permanently. It is a safety idiom; the plain
  what-it-is sentence under it and the security-model page carry the
  contract. Reviewers WILL re-find the "promise exceeds threat model" class
  -- don't re-raise, don't hedge the line.
- **Full Layer/Resolved type split** -- RULED OUT 2026-08-24 (Pete): the
  staged move (merge bookkeeping in `config.Closures` beside the merged
  Config) closed the only bug class with recorded instances; distinct types
  would buy compile-time enforcement against a mistake class with no
  recorded instance, at the cost of a second ~40-file migration and a
  permanent two-type API. Revive trigger: the first real bug where a raw
  Config is consumed as resolved (or a `Merged` re-enters a fold as a layer).
- **Full catalog signature-threading** -- declined by the same 2026-08-24
  ruling; the loud nil-loader error closed the actual defect. Revive
  triggers: a second binary/entrypoint, or resolve latency showing up in use
  (threading also kills the known double catalog-load in `commands.resolve`).
- **Carving `internal/commands`** -- extraction on the second real
  consumer, never by decree; reconcile CLAUDE/ARCHITECTURE wording when the
  first extraction lands. No open work until a consumer shows.
- **`--build-cache` for hosted runners** (PARKED with `byre run`,
  tag `pre-run-removal`; E1 measured 2026-11-03, write-up at that tag in
  `wip/headless-e1-build-cache.md`): importing a saved layer cache cuts a
  fresh runner's build from ~75 s to 17-23 s on both engines, against a
  ~210 MB download. Deferred until real CI runs show the pain; adopting
  means ADR 0065 plus a flag on `byre build`/`byre run`.
- **Readable per-agent progress rendering for `byre run`** (PARKED
  with `byre run`, tag `pre-run-removal`): the
  terminal shows the agent's raw event stream; ADR 0061 records a readable
  rendering as future work. Design against real transcripts.
- **Host-side bound for `byre run --timeout`** (PARKED with `byre
  run`, tag `pre-run-removal`): the chassis enforces
  the deadline from PID 1, but a process that escapes the run's group can
  SIGSTOP an external command the chassis runs after the run (the publish
  step) and the host then waits forever. byre on the host is outside the
  agent's reach: wait the timeout plus a grace, then stop the box and
  report a host-authority timeout. Needs a --data/outcome decision (exit
  12 is the chassis's verdict; a host stop is a different authority).
  Seen 2026-11-03 (three reviewers, one end-to-end repro).
