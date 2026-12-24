# byre QA playbook

The standing journey suite for the release-time field-QA pass (see
RELEASING.md): per journey, the keystroke recipe, the screens to expect,
and what pass means. Each QA pass EXECUTES this playbook and EXTENDS it;
exploratory probing happens at the edges and graduates in here once
repeatable. Findings are never fixed mid-pass: they go to TODO.md, and
leave it by being dispatched into fixes plus regression tests, which the
recipes here then assert. This file holds the procedure only -- pass
reports and dispatched findings live in git history and TODO.md.

Recipes assume the sacrificial inttest VM, a fresh
`BYRE_HOME=$HOME/<qa>/home`, and the tmux vocabulary from
BYRE-DEVELOPMENT.md (`tmux -L <sock>`, capture with `grep -a` -- TUI box
glyphs otherwise trip grep's binary heuristic).

## Conventions

- One tmux window per journey; kill boxes/volumes between journeys unless
  the journey needs residue.
- Dummy credentials only, except where a journey explicitly says a capped
  live key adds a liveness leg.
- Every recipe ends with TEARDOWN so residue never contaminates the next
  journey.

## Journey: opencode cold user

The full first-contact flow, wizard to working agent.

1. Fresh project dir + `BYRE_HOME=<qa>/home byre develop`.
   Expect: store notices naming the REAL home (never `~/.byre` under an
   override), then the wizard: `Template — go node python none [none]:`.
2. Enter (none) → `Agent — claude codex gemini grok opencode none [none]:`
   → type `opencode`, Enter.
   Expect: `Use machine-wide credentials to log in to opencode?
   [y/N, i for info]:` -- bare line, NO provenance parenthetical (bundled
   claimant), no note line above.
3. `i`, Enter. Expect: the skill named with "(bundled with byre)", the
   machine-wide volume named, y/n write scopes, save-as-default's
   prefill-only effect. Question re-asked after.
4. `y` → `Save these as your default for new projects? [y/N]:` → `y`.
   Expect after build: exactly `skills = ["opencode-shared-auth"]` added
   to this project's byre.config; default.config gains `agent` +
   `shared_auth` favourites only.
5. Box launches into the firstrun login: "Pick a provider below; stored
   machine-wide (shared-auth: all your byre projects)."
   [liveness leg, capped key] provider → API key → paste → opencode TUI
   up, model line populated; a trivial prompt answers.
6. In-box: `auth.json` at the XDG data path is a SYMLINK into
   `/home/dev/.byre-identity/opencode/`; the shared store holds the entry.
7. SECOND fresh project: wizard prefills `[opencode]` and the offer
   `[Y/n]`; accept both → box comes up LOGGED IN, no prompt, no re-ask of
   save-default.
8. TEARDOWN: rm boxes, project state volumes, the identity volume; revoke
   any live key.

## Journey: MCP delivery to opencode

1. In a project with the opencode agent: append to its byre.config:
   `[[mcp]]` `name = "qa-probe"` `command = ["echo", "hi"]`.
2. `byre develop` (rebuild picks up the config).
   Expect in-box: `/etc/byre/mcp.json` carries qa-probe; the agent's
   PID 1 env carries `OPENCODE_CONFIG_CONTENT={"mcp":{"qa-probe":…}}`.
   (opencode's status line says "0 MCP" -- that counts CONNECTED servers;
   an echo stub can't handshake. Not a failure.)
3. `byre status` from the project dir.
   Expect: `qa-probe — local: echo hi  (config)  — delivered`; with
   `--full` the verdict expands to
   `-> the agent session receives: qa-probe  (injected via /etc/byre/mcp.json)`.
   PID 1 is byre's launcher until the agent execs, so read the injected
   env from the agent's process, not from PID 1 while the firstrun login
   gate is still up.
4. TEARDOWN: rm box.

## Journey: deliver flows

Exit codes per DELIVER.md. Two boxes running (A: cwd-owned, B: other
project).
1. `byre deliver <file>` from inside A's workdir → lands in A's /inbox,
   bytes exact; repeat same name → `-2` suffix, never clobbered.
2. `echo x | byre deliver` from a NEUTRAL dir, no tty →
   "2 boxes are running — pick one with --box" + candidates; exit 1.
3. Same, with a tty → picker opens; `q` → "cancelled — nothing
   delivered"; exit 1.
4. Same, pick a box with Enter → stdin lands as `stdin-<stamp>`; OSC 52
   clipboard note.
5. TEARDOWN: rm boxes.

## Journey: grab flows

deliver's mirror; exit codes per DELIVER.md. Needs two boxes running (A:
cwd-owned, B: other project).

1. Plant a file in A's box (`docker exec … sh -c 'printf x > /workspace/out.txt'`);
   `byre grab /workspace/out.txt` from A's workdir → lands in the cwd,
   bytes exact; repeat → `-2` suffix, never clobbered.
2. Directory: plant `qa-dir/` holding two files in subdirs, a symlink and
   a FIFO. `byre grab /workspace/qa-dir` → regular files land with the
   tree shape; the symlink and FIFO each get a loud
   "skipping … (not a regular file or directory)"; summary counts files
   + bytes; rc=0.
3. From a NEUTRAL dir, no tty → "2 boxes are running — pick one with
   --box" + candidates; rc=1.
4. Missing box path → "no such path in the box: <path>", rc=1.
5. TEARDOWN: rm boxes, rm the landed files.

## Journey: standing instructions ([[context]])

No engine needed until step 5.

1. `byre context add lint --text "Always run gofmt."` → "added" + the
   applies-next-develop note. Bare `add lint` with EDITOR exiting
   unchanged → "context lint unchanged." rc=0. Empty editor on a NEW
   name → "no text written — nothing added" (no remove hint); on an
   EXISTING name → the remove hint, rc=1 both.
2. Same name at two layers (`--global` then project) → `context list`
   attributes: `lint  "…"  (project — overrides default)`; a
   project-only snippet shows `(project)`. `context remove` of an
   inherited-only name → closure written (`"!name"`), list shows the
   shadow row `name  — removed by project  (was default)`.
3. `add notes --file <missing>` → accepted WITH the ⚠ does-not-exist
   warning; the next develop fails loudly naming context + file.
4. Size tiers (develop-time, both forms): ≥100 KiB note, ≥500 KiB ⚠,
   ≥1 MiB 🛑 suggesting a skill -- develop PROCEEDS through all three; a
   >16 MiB file refuses with "not agent-memory-sized" (fstat-judged; a
   sparse file stages it cheaply). `byre dockerfile` does NOT exercise
   the tiers; a non-tty `byre develop </dev/null` prints them before it
   stops at attach, which is enough to read them without a box.
5. develop (agent none suffices): /etc/byre/agent-context.md carries the
   merged prose, cascade order (layer before project), after byre's own
   and the skills' context.
6. TUI: `byre config` → Instructions → rows attributed `(layer:x)`;
   `d` on an inherited row → "removed here" + Restore action; item
   editor `^e` prose round-trip returns with the edited text shown.
7. TEARDOWN: rm box + store.

## Journey: exit report

The report names changes in
the places the HOST runs code from that `git diff` cannot show you. Its
survival condition is SILENCE, so the quiet leg matters more than the
loud one.

PREREQ: the box image must carry git (`apt = ["git"]` in the STORE
config) -- the `none` template has none, and a git-less box makes every
leg vacuous rather than failing. Fresh git repo with a commit and a `.env`.

1. **Quiet leg (the one that matters).** In-box: commit some work,
   `git config remote.origin.url …`, `git config branch.main.remote …`,
   `git config filter.lfs.smudge "git-lfs smudge -- %f"`. Exit.
   PASS = NO report at all. Any output here is the wallpaper failure the
   ranking exists to prevent.
2. **Hooks.** In-box `date > .git/hooks/pre-commit; chmod +x` → exit.
   Expect `⚠ we thought you should know …` + `(byre checks a handful of
   places, not everything)` then
   `.git/hooks/pre-commit was added -- your git runs this, on your machine`.
   Append to it next session → `changed`, same suffix.
3. **Config, value shown vs withheld.** `git config core.hooksPath
   .husky/_` → `core.hookspath is set to .husky/_` (path-like: the
   destination IS the message). `git config credential.helper
   XhelperSECRETX` → `credential.helper was set` and the value must NOT
   appear -- and the verb must not dangle ("is set to" with nothing
   after it).
4. **Key userinfo redaction.** `git config
   url.https://tok3nSECRET@example.com/.insteadOf git@example.com:` →
   `url.https://<redacted>@example.com/.insteadof was set`. The token
   string must be absent from the pane. (Secrets live in the KEY for
   this shape; disable bash history expansion with `set +H` first or
   `!`-bearing values die as "event not found".)
5. **Env keys, names only.** Rewrite `.env` changing one key and adding
   another → `.env: added NODE_OPTIONS` / `.env: changed DATABASE_URL`.
   No VALUE may appear anywhere in the pane. `.envrc` is NOT watched
   (direnv gates it itself) -- writing one must stay silent.
6. **Nonzero exit still reports.** With something changed, `exit 3` →
   the report still prints AND develop propagates rc=3.
7. TEARDOWN: rm box + project volumes + image; rm the QA project.

## Journey: config UI, Claude Skills + dirty flag

1. `byre config` in a project → main form renders; `▸` cursor moves.
2. Down to `Claude Skills`, Enter → "(none yet)"; `a` → two-field
   form. Junk NAME → the rule line shows live; ✗ validation renders on
   the accept attempt (Enter). Valid name + nonexistent dir → live note
   "⚠ path missing — build will fail (accepted anyway…)"; accepting
   lists the row with the same warning suffix.
3. Esc → main shows `● Unsaved changes`; `^q` → discard needs a SECOND
   confirm; after discard the file on disk is byte-identical.
4. TEARDOWN: none (nothing saved).

## Journey: agent cold flows -- claude / codex / grok

Per agent, fresh dir + wizard (`template` Enter, agent name, decline
save-default).
1. Vouched agents (claude, codex, opencode): expect the sharing question
   `Use machine-wide credentials to log in to <agent>? [y/N, i for info]:`
   -- bare line. `i` → info text names the skill "(bundled with byre)",
   the volume, y/n write scopes, save-default's prefill-only effect.
   `y` → exactly `skills = ["<agent>-shared-auth"]` in the project config.
2. Unvouched companions (gemini, grok): expect NO sharing question --
   straight from Agent to save-default. (Flips when their skill gains
   `shared_auth_for`; update this recipe then.)
3. In-box firstrun: claude prompts for a setup-token paste, Enter skips
   ("byre: skipped — using this project's own login") -- the paste prompt
   belongs to claude-shared-auth, so it appears ONLY with the skill
   enabled (sharing answered y, or the skill added to the store config);
   with sharing declined claude goes straight to its own onboarding.
   codex/grok run a device login, Ctrl-C skips (trap prints the
   byre-shell-later line -- the agent's own alt-screen may repaint over
   it immediately; scrollback still shows it).
4. After any skip the agent shows its OWN onboarding/login -- a skip gets
   a box, not a ready agent (informational, all agents).
5. Exits: gemini Ctrl-C at its login → exits 0, develop propagates; grok
   ctrl+q; claude's tmux-driven theme picker can wedge -- if keys stop
   landing, `docker rm -f` the box (develop then reports the decoded
   `byre: exit status 137 (SIGKILL — the box was killed out from under
   the session: …)`, rc 1 -- deliberate, ≥128 = the signal range byre
   decodes; everything below it is the agent's own status).
6. TEARDOWN: rm boxes + per-project volumes.

## Journey: seeded gemini -- chooser must not appear

1. gemini-shared-auth is companion_for → not offered; hand-enable:
   `skills = ["gemini-shared-auth"]` in the STORE config
   (`$BYRE_HOME/projects/<slug>/byre.config`) -- NOT a `byre.config` at
   the project root, which byre flags as the retired preset name with a
   rename-to-`byre.preset` remedy and never applies.
2. `byre develop`. Expect: jq + firstrun layers in the build; box up.
3. PASS = gemini goes STRAIGHT to the oauth-personal URL/code prompt -- no
   auth-method chooser anywhere in `capture-pane -S` scrollback (contrast:
   a plain gemini box shows the chooser).
4. In-box: all four identity files in ~/.gemini are symlinks into
   /home/dev/.byre-identity/gemini (the machine volume, mounted);
   settings.json == {"security":{"auth":{"selectedType":"oauth-personal"}}}.
5. Garbage at the code prompt → invalid_grant + re-prompt (gemini's own
   handling); Ctrl-C → gemini exits 0.
6. TEARDOWN: rm box; keep or rm the machine identity volume deliberately.

## Journey: rude inputs

- Ctrl-C at the wizard: process dies on SIGINT (rc 130), store gains NO
  config. An enrolment stub does remain (`projects/<id>/` with `path`,
  `lock`, an empty `context/`) -- that is the store's shape, not a
  written answer; the next develop re-runs the wizard.
- Ctrl-C mid-build: buildx prints CANCELED/context canceled; develop
  exits 130; no stray containers; next develop skips onboarding and
  rebuilds clean. (Window is short on cached bases -- use a fresh
  python/node project for an uncached pull.)
- Garbage at any y/N prompt (sharing question, save-default, reset/
  forget Proceed): reprompts with "unrecognized — y, n, …"; y/Y/n/N and
  i/I answer, Enter takes the default.
- Resize mid-wizard: line prompts rewrap, keep answering. Resize
  mid-config-UI: re-clips live, "··· (more below)" + footer intact.

## Journey: reset / forget / develop-while-running

1. Second `byre develop` while one runs: decline + how-to-reach text,
   rc=3 (byre's refused-launch code; develop's
   exit code otherwise carries the agent's own status; reset/forget's
   decline-while-running stays rc=1, a deliberate asymmetry).
2. `byre reset` while a session runs: "a session is running … exit it
   before reset", rc=1 (measure it per "Capturing an exit status"
   below).
3. reset with the session down (on a project that HAS volumes -- an
   agent project; an agentless one prints `no volumes to reset` and
   proves nothing here): kill-list enumerated with engine suffix
   `[docker]`, re-auth warning, default No; y → per-project volumes
   removed, machine-wide identity volumes NAMED as not-touched with the
   deliberate-delete path. rc=0.
4. forget: kill-list = image + store dir (config, marker, context); y →
   both gone; next develop re-onboards from the wizard. rc=0.
5. Orphaned box: develop in a private tmux server, wait for the in-box
   prompt, kill the whole tmux server. The container SURVIVES
   (deliberate -- a crashed terminal must not kill the agent). Expect:
   `byre status` shows "running (…) — orphaned: the byre that started it
   is gone" naming `byre shell` and `<engine> stop <id>`; `byre reset`
   refuses with the same stop command appended. `docker stop <id>` then
   reset → normal kill-list. (Older boxes without the byre.client label
   just say "running".)
6. TEARDOWN: rm boxes + per-project volumes.

## Journey: launch record (status describes the RUNNING box)

Needs a real engine; the split only shows against a live container.
1. Add `[[mounts]]` `host = "~/qa-secrets"` `target = "/secrets"` to the
   project config, `byre develop` in one window.
2. Host-side: `docker inspect -f '{{index .Config.Labels "byre.launch"}}'
   byre-<id>` prints a 64-hex address, and
   `~/.byre/projects/<id>/launches/<that>.toml` exists.
   `shasum -a 256` of the file equals the label. It carries `record = 1`,
   an `[image]` with a real `digest`, `[[binds]]` including `/secrets`,
   and `env_keys` with KEYS only -- no values anywhere in the file.
3. BEFORE changing anything, `byre status` from another window.
   Expect: `Host mounts` lists `/secrets` and there is NO `Next launch`
   section at all. (The tilde matters: the record holds the EXPANDED
   `/home/<you>/qa-secrets` and the config still says `~/qa-secrets`, so a
   naive compare would show a permanent false `- …/qa-secrets` beside
   `+ ~/qa-secrets`. Same class: with a firewall skill enabled and an
   `egress = ["!statsig.anthropic.com"]` closure, no `+ Egress statsig…`
   line may appear either.)
4. Now delete the mount from the config (`byre config` or the file), then
   `byre status` again.
   Expect: `Host mounts` STILL lists `/secrets`; the `Container` row is
   followed by "↳ the grant rows above describe THIS box (launch record
   …)"; a `Next launch` section lists `- Bind …/qa-secrets -> /secrets`.
   `byre status --data` says `"subject": "running_box"` and carries the
   same line under `changes_on_next_launch`.
5. `byre config` while the box runs: the exposure headline ends
   "· box running -- changes apply at next launch"; the footer says
   `Saved ✓` on ctrl+s and the quit-time write report carries
   "— a box is running; changes apply at the next develop." (a dirty
   save -- a clean form's ctrl+s writes nothing to report).
6. Edit one byte of the record file host-side, `byre status` again.
   Expect: no subject line; the ⚠ qualifier says the record "does NOT
   match its own address" and the rows describe the CURRENT CONFIG.
   Restore it, then `chmod 000` it (or replace it with a directory):
   the qualifier must now say "present but unreadable", NOT "no longer
   in the store" -- byre could not look, which is not the same as gone.
7. Exit the box, `byre develop` again, then check
   `~/.byre/projects/<id>/launches/`: the old record is gone (reaped) and
   exactly one new one is there.
8. Sibling-engine reap (needs both engines): with a worktree box live
   under one engine, `byre develop` the main tree under the other.
   The worktree's record must SURVIVE -- reaping from one engine's view
   would make the live worktree box's status say "missing".
9. TEARDOWN: rm box; restore the config.

## Journey: worktrees

Needs a git repo with a commit; main project already developed, and the
box image must CARRY git (`apt = ["git"]` or a template that ships it) --
creation runs `git worktree add` in a one-shot container on the
project image. A git-less image refuses loudly, naming the `byre config`
remedy, and creates nothing.
1. `byre worktree wt1 --path ../got-wt1` from the main tree.
   Expect: registration runs in-box, then develop starts IN the worktree
   and prints "populated the worktree checkout inside the box" (files
   appear at FIRST LAUNCH, not at create); image is the MAIN project's
   (no rebuild beyond cache); container slug from the worktree DIR name
   (`--path ../got-wt1` → `got-wt1-…`).
2. In-box: /workspace is the worktree, `git branch --show-current` works
   (worktree-metadata mount path).
2b. Stale-registration remedy: exit the wt session, `rm -rf` the worktree
   dir (registration stays), re-run the same `byre worktree`. Expect the
   targeted remedy naming `git -C <main> worktree prune` -- never the
   engine-gate message and never a raw git error. (Pinned unit-side:
   recognition must compare git's RESOLVED path spelling even when the
   dir is gone.) The no-engine refusal itself is not stageable on the VM
   (see "Setup" below).
3. Concurrent main-tree develop in another window: both boxes up.
4. `byre status` in the project: "Worktrees: 1 other session(s) live:
   <id> (share these volumes)".
5. deliver from the main tree: resolves to the cwd's OWN box, no picker
   (picker is for ambiguity); `deliver --box <wt-id>` lands in the
   worktree box's /inbox (verify bytes), labeled by the box's own
   workdir id ("delivering to <proj>-wt1-…"). status shows siblings the
   same way: "workdir-id (short-id)".
5a. Single-writer: exit both boxes, add `[[volumes]] name = "ledger"
   role = "state" target = "/var/lib/ledger" sharing = "exclusive"`, start
   the worktree box, then develop from the main tree. It must REFUSE
   (exit 3) naming `ledger`, the worktree holding it, and `docker stop
   <id>`; nothing built, nothing created. Stop the worktree box and the
   same develop succeeds. status then marks `ledger (exclusive)` on its
   State vols row, and the Worktrees row (with a sibling up again) names
   it rather than saying only "share these volumes". Only the gated
   integration suite can stage two live boxes -- this is the journey that
   proves the refusal against a real engine.
5b. A worktree box started BEFORE `ledger` was declared has a launch
   record listing other volumes only, so the main develop proceeds (ADR
   0054's "other volumes only" row).
6. TEARDOWN: exit both; `git worktree remove` on the host if re-running.

## Journey: config UI, pickers follow an Extends flip

The scalar pickers' inherit rows are rebuilt when the
Extends (or Template) picker moves; a none chosen against the freshly
inherited agent is what develop gets.

1. `byre layer new qateam`, append `agent = "claude"`; a fresh project
   with an empty config. `byre config` -> Down to Extends (16 rows) ->
   Left: `[qateam]` selected and the Agent row, on the spot, grows
   `[(inherit: claude)]` with the selection on it.
2. Up to Agent (10 rows), Left -> `[none]`. ctrl+s -> `Saved ✓`; quit.
   The file carries `agent = "none"` beside `extends = "qateam"`, and
   `byre status` says `Agent: (none)`. (Pinned:
   TestIntegrationTUIConfigNoneBeatsALayerAgentPickedMidSession.)
3. Variant: a layer saying `agent = "none"` shows as `[(inherit: none)]`,
   not a bare none -- the layer's decision, named.
4. TEARDOWN: rm the layer + project.

## Journey: config UI ^e round-trip

1. `byre config` → `^e` → $EDITOR (vi) on a COPY: the title bar shows a
   `byre-config-*.toml` temp file, not the store config.
2. Write an INVALID key (`packages = […]` -- the Packages row's key is
   `apt`), :wq. Expect: UI keeps last-good values + red banner naming
   "the edited file has an error … unknown key(s): [packages]", "nothing
   was written", "ctrl+e reopens the edit" and the copy's path; the
   store config on disk does NOT carry the bad edit.
3. `^e` again: vi reopens the SAME copy with the bad line in it. Remove
   the line, :wq → "No changes" (the copy is back to the file's bytes;
   nothing written, the copy is removed). `^q` → "byre: config
   unchanged." and no kept-copy line.
4. `^e`, add `apt = ["jq"]`, :wq → "Reloaded from file", the Packages
   row shows jq, the store config carries it. `^q` → "byre: wrote …".
5. Moved file: `^e`, and before :wq open a second `byre config` on the
   same project in another terminal, change any row, `^s`, quit it.
   :wq → banner says the file changed on disk, "nothing was written"
   and names the copy; the other writer's change is still in the file.
   `^q` → a "did not apply or could not remove is at <path>" line
   naming the copy; the copy holds your edit.
6. Env value: Env vars → a (add) → key → Down → `^e` → vi on a
   `byre-env-*.txt` file holding the value. Write `hello`, :wq → the
   Value field shows `hello`, unsaved until Enter. `^e` again, add a
   second line, :wq → "cannot keep", the field unchanged, the temp file
   named (and named again at exit).
7. Failed editor on prose and Dockerfile text: `EDITOR='sh -c "echo x >
   \"\$1\"; exit 1" sh' byre config` → Instructions → a → `^e` →
   "$EDITOR: exit status 1; nothing was loaded; the edited text is kept at
   <path>", the draft unchanged, the file holding `x`; the same on
   Dockerfile before → `^e`. Both paths are named again at exit.
8. Pickers render `none` exactly once, whatever the config says.

## Journey: firewall egress

Run on `template = "none"` -- the bare base is the regression-sensitive
case (language templates ship CA certs transitively and would mask it).

1. `skills = ["firewall"]`, no egress key → banner flips to
   "byre: network deny-by-default · egress none"; box still launches
   (gate opened = rules verified). curl anything → timeout, 000.
2. Add `egress = ["example.com"]` → banner "egress 1 host";
   `curl https://example.com` = 200 EVEN ON the none template (the
   skill ships ca-certificates with its diagnostic curl -- a 77
   cert-verify error here is the trust-store regression, distinct from
   a block's timeout/000); everything else still times out.
3. TEARDOWN: rm box.

## Journey: templates + named layers

1. go/node/python templates: wizard-onboard each, box up. Toolchain on
   PATH in the box's LOGIN shell -- `go version`, `node --version`,
   `python3 --version` in the agent=none foreground shell and via
   `byre shell`. (The login-shell leg matters: /etc/profile resets PATH,
   and byre-env.sh restores the image ENV PATH from the baked
   /etc/byre/image-path. If go vanishes, compare with
   `docker exec <box> go version` -- ENV intact there -- to distinguish
   shim regression from a broken image.)
2. Layers: `byre layer new qa2base` → scaffold under $BYRE_HOME/layers
   (self-documenting comments; vocabulary = full config minus template).
   Add `apt = ["ripgrep"]` + `egress = ["example.com"]`; `byre layer
   validate qa2base` → ok. Project config gains `extends = "qa2base"` →
   next develop REBUILDS with rg baked in (`command -v rg`) and the
   layer's egress in the banner/probe. Edit the layer → next develop
   picks it up (live resolution).

## Journey: firstrun failure disclosure

The disclosure line is the assert, the surviving box is the contract.

1. Local skill shipping a failing hook: `skill.toml` with `[package]`
   (id/kind) and `[build]` `files = { "hook.sh" =
   "/etc/byre/firstrun.d/50-qa-failhook.sh" }` (the files map goes under
   `[build]` -- a bare `files` line below `[package]` is `package.files`,
   and the catalog refuses the local package naming the key and the move).
   `hook.sh`: echo something, `exit 7`.
2. Enable it (`skills = ["qa/failhook"]` in the STORE config), develop
   (template/agent none). Expect, between the network banner and the
   prompt: the hook's own output, then
   `byre: firstrun hook /etc/byre/firstrun.d/50-qa-failhook.sh exited 7 (continuing)`
   -- and the `dev@` prompt after it (the box LAUNCHES).
3. TEARDOWN: rm box + image; drop the skill.

## Journey: manifest spellings + fork refusal

No engine needed.

1. Fork any bundled skill, then rewrite its primary's `[package]` header
   to `["package"] # comment` (keep the fields). `skill validate` must
   ACCEPT (rc 0) -- the quoted spelling and trailing comment are valid
   TOML.
2. Corrupt the fork's primary (`[package` unclosed) and fork FROM it:
   the refusal is loud at the catalog layer ("invalid: parse
   [package]: ..."), rc 1 -- and if a corruption ever slips past
   resolve, the fork-time strip guard refuses before publishing rather
   than shipping a double `[package]`.
3. Body key under `[package]`: a local `skill.toml` with
   a top-level key such as `companion_for = "gemini"` written BELOW the
   `[package]` header -> `skill validate` refuses, rc 1, naming the key
   and the move (`[package] carries key(s) it does not define:
   companion_for ... move it above [package], or under the table it
   belongs to`); `skill list` shows the dir INVALID with the same reason;
   the same key above the header loads. (Use a real top-level key: `files`
   belongs under `[build]`, so above the header it refuses as an unknown
   key, and `description` is a `[package]` field, valid in both places.)
   A template (`template.config`) with `base` below `[package]` refuses the
   same way. Installed and bundled packages are NOT checked (stage 1 stays
   lenient).
4. byre's own writers place the header correctly: `template
   fork go qa/tgo` keeps `base`/`egress_offered` ABOVE the fork's
   `[package]` and validates; `skill fork gemini-shared-auth qa/gsa`
   keeps `companion_for` above it; `template init` / `skill init`
   scaffolds validate as written (the template scaffold's `base` is above
   the header).
5. TEARDOWN: rm the fork dirs from the store.

## Journey: skill authoring round trip (adopt / pack / shadow)

Steps 1-4 need no engine; step 5 needs a develop (ADR 0055 + 0056).

1. Make a checkout dir with a `[package]`-only skill.toml (qualified id,
   `version`, `requires_byre`) and one payload file. `byre skill adopt <dir>` →
   "adopted <id> -> <store path>" plus a Publish hint naming the exact
   `pack -o` line. `skill list` shows the id with provenance `local`.
2. `pack -o` onto the manifest INSIDE the linked dir: a refusal (e.g.
   strip `requires_byre` first) must leave the manifest bytes intact --
   the write happens after all reads. Restore, pack twice: same digest
   both times, `[[package.files]]` list appended once.
3. Edit the checkout's declared id WITHOUT re-adopting: `skill list`
   shows an INVALID row naming the mismatch ("declared id X does not
   match store path Y"), never a silent skip. Re-adopt lands the new id;
   rm the stale link.
4. Shadow: rm the adopted link, `skill install` the packed manifest
   (file path is fine), then re-adopt the checkout. The label reads
   `local (shadows installed X.Y.Z)` (the raw declared version, no `v`
   prefix) -- not a duplicate-id conflict --
   on `skill list` and in the config UI picker.
5. Dest collision (engine): two enabled skills with DISTINCT ids -- one
   installed, one an adopted checkout -- whose `files` entries claim
   the same image dest. Byte-identical copies compose, including the
   checkout's 0664 copy vs the installed snapshot's 0644 (umask bits
   are not divergence). Divergent bytes refuse the develop naming both
   skills + the path; an exec-bit-only difference refuses naming the
   exec bit.
6. TEARDOWN: uninstall the installed copy, rm the adopted links + the
   checkout, rm box if built.

## Journey: security-guard clobber note

On a project with a netns skill enabled (`skills = ["firewall"]`):
1. Add a `files` entry targeting a guarded path:
   `[files]` `"fake-launch" = "/usr/local/bin/byre-launch"` (any source
   file). `byre dockerfile` → stderr carries the note ("a `files` entry
   targets /usr/local/bin/byre-launch, a byre-managed security path …
   byre re-asserts its own copy at the build tail"); stdout stays the
   clean Dockerfile, whose tail shows the guard block re-COPYing the
   launcher, the launch gate, and the netns script before
   HEALTHCHECK/USER/ENTRYPOINT.
2. `byre develop` prints the same note; in the built box
   `/usr/local/bin/byre-launch` is byre's launcher (shebang + header),
   not the planted file -- and the deny-by-default banner still holds.
3. The runtime half, which no guard covers: add `[[volumes]]` `name =
   "gate"` `role = "state"` `target = "/etc/byre"`. `byre develop` prints
   the 🛑 line naming `/etc/byre (config)`; `byre status` carries it as a
   Containment row, and the Network row still reads `deny-by-default
   (skill: firewall)` -- the claim describes what byre built, the
   Containment line disclaims what the box has. In the box, `/etc/byre` is
   the volume (`mount | grep /etc/byre`), populated from the image on
   first use.
4. TEARDOWN: remove the entry + the volume + rm box.

## Journey: config UI, env_from_host scheme picker

1. Project config `agent = "none"` (byre ships six passthroughs, so the
   screen always has rows). `byre config` → ↓↓↓ Enter. Expect the explainer
   above the rows, six `KEY <- host <scheme>  (byre default)` rows, and the
   exposure line matching the row count.
2. Enter on a row → `Set in: byre default` + `Override here`. Enter → the
   picker renders FIRST with the row's current scheme highlighted (prove
   with `capture-pane -e`, not plain text) and the argument label matching.
3. ←/→ across all seven sources (`[value] [git:] [env:] [tz:] [cwd:]
   [disabled] [credential]`): the label column must not change width, and
   on a fresh add the argument's placeholder explains schemes that take no
   argument (`cwd:` → "the host directory /workspace comes from"). From
   `[credential]` one more → wraps to `[value]`. The highlight moves only
   while the cursor is ON the Source row (↑ first); with the cursor on Key,
   ←/→ land nowhere, so prove each move with `capture-pane -e`.
4. Scheme `value` on a key that is also a passthrough → an `[env]` literal
   row PLUS the passthrough row annotated `(… — overridden by [env], not
   passed)`; the counts must not move (one key, one grant -- the field
   summary counts distinct keys, and must equal the exposure line).
5. Add a NEW key with scheme `env:` → the row appears and both counts rise
   BEFORE any save.
6. Set an inherited key to `disabled` → the row reads `KEY <- disabled`,
   drops out of both counts; save, quit, reopen → the key is still visible
   and re-enableable from the screen.
7. Rude keys -- `BAD KEY`, `1STARTS_WITH_DIGIT`, `ünïcödé`, `K=EQUALS`,
   `BYRE_EGRESS` -- each rejected naming the rule that fired; `git:` with
   `user name with spaces` rejected as an invalid git config key.
8. `cwd:`, on a git project whose image carries git
   (`apt = ["git"]`): add `HOST_CWD` with source `[cwd:]` → the row reads
   `HOST_CWD <- host cwd:  (set here)` and the exposure count rises before
   any save. `byre status` counts it among "keys from host"; `--full`
   shows `HOST_CWD <- cwd:`. `byre develop` → in the box `echo $HOST_CWD`
   prints the project's HOST path; `byre worktree wt1 --path ../<p>-wt1`
   → in that box it prints the worktree's host path. Hand-edit the row to
   `cwd:x` (and `cwd:/tmp`) → `byre status` and `byre develop` both exit 1
   with `"cwd:" takes no argument (it always means the host directory the
   box's /workspace comes from)`; `CWD:` and bare `cwd` fall to the
   supported-sources list.
9. TEARDOWN: step 6 saves, so restore the project config; rm the boxes;
   `git worktree remove` the worktree.

## Journey: config UI, Build files

1. `byre config` → ADVANCED → Build files. Expect the one-line explainer
   above the rows and `+ add Build files`.
2. Refusals, each naming its rule: absolute source; relative destination;
   empty source; empty destination; whitespace-only source; a duplicate
   source already listed; `../../../etc/shadow` → "escapes the project dir"
   (editor and `byre dockerfile` must agree).
3. A source that does not exist: live note `⚠ source not in the project —
   build will fail (accepted anyway…)`, the Claude Skills affordance. Row
   accepted; `byre dockerfile` then refuses naming the entry and the remedy
   ("create it, or remove the entry"), never a raw lstat error.
4. Valid entry + a real file → `byre develop` (agent none, template none) →
   the file is at the destination in the box, and `byre dockerfile` shows
   `COPY "files/<src>" "<dest>"` (both quoted) before the guard block.
5. Destination `/usr/local/bin/byre-launch` with `skills = ["firewall"]` →
   the clobber note on stderr and the guard block re-COPYing the launcher
   at the tail (see the security-guard journey).
6. TEARDOWN: rm box + image; delete the entries.

## Probe: hostile config strings

Load a config whose values carry TOML `\r` and `\u001b` escapes in `[env]`,
`[files]` and mount targets (literal control bytes never parse; the escape
form is the live path), then read every config-UI screen with
`capture-pane | cat -v` and `capture-pane -e`. No value may move the
cursor, overwrite a row, or emit SGR that outlives its own row; the
printable payload text must survive, stripped, on its own row.
Residual, deliberate: the item editor's prefill and the raw-block textarea
render through bubbletea widgets and do not strip -- editing surfaces show
the raw truth.

## Journey: Volumes screen scope grouping

With at least one project volume and one machine identity volume
existing: `byre config` → Volume data. Expect two groups -- "Project
volumes" and "Machine volumes — shared by all your projects" -- engine
suffix per row, and the state-volume explainer line at the bottom.

## Journey: delete / clear a shared login from the global editor

With a shared-auth companion enabled in `default.config` and its identity
volume on disk, and one box using it running: `byre config --global` ->
Volumes, cursor on the `*-identity` row. `d` names `x`/`c`; enter opens
Delete and Clear. Delete: refused, naming the running box. Clear: confirm
says shared by all projects; `y` reports "emptied in place — still
mounted by <box>; exit those boxes and start them again..."; `ls -A ~/.byre-identity/<agent>` in that box is empty.
Exit the box; Delete now succeeds and the Volume data section no longer
lists it.

## Journey: backup → restore round trip

ADR 0059. `byre restore` is terminal-only: drive it in
tmux or a python pty (the runner's script(1) dies on stdin EOF). Needs a
git project with a commit, an agent (claude is cheapest), and passphrase
prompts answered in tmux.

1. SETUP: wizard (template none, agent claude, decline sharing). Plant
   in the box (`docker exec -u dev`): `~/.claude/qa-marker.txt`, an
   absolute symlink, a traversing symlink (`../../../../x`) and a FIFO.
   Exit, then write the store config with a `[[mounts]]` (an existing
   host dir), a `[[volumes]]` `role = "state"` and one `role = "cache"`.
   `byre credentials set QA_TOKEN` (mints the identity: passphrase twice,
   value) and `printf '...' | byre credentials set --file QA_FILE`.
   develop once so the new volumes exist; plant data in both.
2. With the box RUNNING, `byre backup`: the preview prints and asks
   `Proceed?`; `y` → refusal naming the session and its `docker stop`
   line, rc 1. (The sweep runs under the lock AFTER the y/n, by design.)
3. Box stopped, `byre backup`. Preview: `volumes carried` (agent + state
   volume), `left behind` (`<cache>: not carried (cache)`), config bytes
   and `N credential rows, carried encrypted under this file's own
   passphrase`, references (mounts, agent, base). `y` → `byre: wrote
   <dir>/<folder>-<YYYY-MM-DD>.byre-backup.tar.gz`, mode 0600, entries in
   order `backup.toml`, `byre.config`, `volumes/*.tar`; the summary lists
   the symlinks verbatim and the FIFO as dropped-by-restore. rc 0.
4. Same command again → `already exists and byre backup never
   overwrites — move it, or name another path with --output`, rc 1.
   `--output <existing dir>` refuses the same way; `--output
   <missing-dir>/x` names the missing directory. `--no-credentials` → the
   copy has no `[credentials]`, no `encrypted:` rows, and no `[env_from_host]`
   header those rows alone filled (the source keeps them).
   `--no-volume <state>` → `left behind: <name>: not carried
   (--no-volume)`; an unknown name lists the carried candidates; a cache
   name says it is not carried anyway. All refusals rc 1.
5. Off a terminal, `byre restore FILE DIR </dev/null` → `restore is
   interactive ... run it on a TTY`, rc 1, DIR not created.
6. Move the mount's host dir aside. `byre restore FILE <new empty DIR>`:
   the review shows `Names this machine must satisfy` with the mount
   marked `(missing on this machine now)`, `What the source saw`, `From
   the backup` (each volume `will be restored`, the cache volume `left to
   the first develop`, credential state, symlinks, the FIFO, `this file's
   authorship is not proven`), the credentials-identity ⚠, then `[y/N]`.
   `y` → `restored <folder> into <DIR>`, `next: byre develop`, rc 0, and
   `~/.byre/staging` empty.
7. `byre develop` there: passphrase prompt, then the missing-mount refusal
   (see the missing-mount journey), rc 1, nothing built. Restore the
   mount dir, develop again: the marker, the symlinks and the state data
   are back with mtimes intact, the cache dir is empty, and the agent
   process (`/proc/1/environ`) carries QA_TOKEN and QA_FILE with the
   SAME passphrase.
8. Refusals, each rc 1: restore into the project from step 6 → `already
   has a config; restore into a fresh checkout`; from inside a linked
   worktree (cwd or DIR) → `is a linked worktree of <main>; restore in
   the main worktree`; a non-empty non-git dir (a lone dotfile counts),
   a dirty git root, a subdirectory of a clean checkout (names the root),
   and $HOME by default → `expects an empty directory or the clean root
   of a git checkout ... --allow-nonempty`; a regular file as DIR. A clean
   git root reaches the review; declining → `not restored; nothing
   written`, rc 0, no enrolment left.
9. `--allow-nonempty` into the non-empty dir: the review AND the summary
   both carry `restoring into <DIR>, which is not empty (--allow-nonempty):
   <reason>`.
10. Rude files, each refused before anything is written, no DIR left: a
    flipped byte (sha256 mismatch naming the member); a payload edited and
    recompressed; plain GNU tar repack (`... bytes follow the last member
    inside the archive`); truncated; bytes appended; a second gzip member
    (`data follows the gzip member`); not gzip; empty; a FIFO or directory
    as FILE (`not a regular file`); missing. Repack with `tar -b 1` to
    edit the index: `format = 2` → the newer-format sentence; an unknown
    key → `unknown key(s) at format 1`; a lying `credentials` state is
    described from the verified bytes, not refused.
11. Both engines: a second `BYRE_HOME` whose `default.config` says
    `engine = "podman"` is "another machine". Restore the docker backup
    there, develop on podman (marker + credentials), add a marker, back up
    from podman, restore into the docker home, develop: both markers and
    both credentials present.
12. TEARDOWN: rm the boxes, every project volume, the images, both
    stores and homes, the backup files and fixture dirs.

## Probe: interrupting backup and restore

Give a state volume ~600 MB of incompressible data (`docker run --rm -v
<vol>:/v debian:bookworm sh -c 'head -c 600M /dev/urandom > /v/big.bin'`)
for a usable window, and send Ctrl-C from the RUNNER side when the state
you want appears (`docker ps --filter label=byre.helper`, a
`.byre-publish-*` temp in the output dir): a laptop-side sleep is too
coarse. Record `docker events --filter label=byre.helper` alongside.

- Backup mid-capture and mid-publish: `backup cancelled; nothing written`,
  rc 1, no helper, no temp, `~/.byre/staging` empty.
- Restore mid-pour: `restoring volume <v> failed: cancelled while pouring`,
  the volume being poured removed, volumes poured whole `already
  restored, and kept`, the dir and store stay and it says so; a re-run
  reports the kept volume `exists here; the backed-up copy is dropped`
  and pours the rest whole (compare a sha256 inside both volumes).
- Sweep the delay after the first helper appears (0-2 s): every point
  must leave no helper container, and name none as `could not be
  removed` unless `docker ps -a --filter label=byre.helper` still lists
  it. A cancel after `y` but before the first pour leaves the DIR and the
  store, names both paths, and ends `restore cancelled; no config written
  and no volume created`, never `nothing written`.

## Journey: --ignore-docker / --ignore-podman (backup, reset, forget, rehome)

Make an engine unreachable for ONE command without
touching the daemon: `CONTAINER_HOST=unix:///tmp/dead.sock` (podman
answers `Cannot connect to Podman`, rc 125) or `DOCKER_HOST=unix:///tmp/
dead.sock`. A DECLINED engine (ADR 0047) is an executable `podman` script
inside the project dir, put first on PATH.

1. backup (docker source), podman dead, no flag → `byre backup expects to
   check every installed engine ... podman isn't reachable (...): start
   podman, or run with --ignore-podman`, rc 1. With `--ignore-podman` →
   written, and `podman ignored (--ignore-podman): volumes of this project
   there, if any, are not in this backup, and a session there could not
   be ruled out`. `--ignore-docker` (the source), dead or alive, and both
   flags together → `docker is the engine this backup reads, so it cannot
   be skipped`, rc 1. Docker dead, no flag → `start docker and re-run`
   only (no switch offered).
2. Create `byre-<id>-.claude` and `byre-<id>-extra` on podman: the preview
   lists both under `left behind` as `(on podman; this backup reads
   docker)`; with podman ignored they are absent and the ignored line
   stands in; `--no-volume extra` says it is not carried anyway.
3. reset / forget / rehome, each: unreachable engine without the flag →
   the same refusal with its own verb, rc 1; with the flag → proceeds and
   prints its cost (reset: `were NOT removed`; forget: `... stay behind as
   orphans under this project's prefix — list them later with <engine>
   volume ls --filter name=byre-<id>-`; rehome: `were not migrated — they
   stay under byre-<old-id>-`). Declined podman + `--ignore-podman` →
   `this command speaks in totals and byre cannot account for podman:
   byre declines to run podman: PATH resolves it to ...`, rc 1, whatever
   the flag says.
4. TEARDOWN: rm the planted podman volumes and the orphans the flags left.

## Journey: develop names every missing mount host

Agentless project with an image already built; record its image ID.

1. Config with mounts whose hosts are: missing (`~/...`), a missing deep
   absolute path (`mode = "rw"`), a dangling symlink, a missing file path,
   one that exists, and one missing with `disabled = true`.
2. `byre develop` → `N mount host path(s) do not exist on this machine:`
   listing every enabled missing one (the dangling symlink included, the
   disabled one NOT), then `create each missing path (the file or
   directory the mount names), disable the mount in `byre config`
   (Mounts), or remove it ...`, rc 1, image ID unchanged.
3. Same config with `engine = "podman"` and no podman image: the same
   list before any build; still no podman image afterwards.
4. TEARDOWN: restore the config.

## Journey: credentials reach first-run hooks

A local skill whose `[build]` `files` installs a bash
hook at `/etc/byre/firstrun.d/50-qa-credhook.sh` that prints
`${!k}` for each name below plus `cat "$QA_FILE"` and a count of
`env | grep '^BYRE_cred'`.

1. `byre credentials set QA_ENV` in tmux (passphrase twice, value), then
   piped sets: `--file QA_FILE`, and `cred_lineno`, `hook`, `BASHFUL_KEY`,
   `FIRSTRUN_DIR`, `CMD`, `cred_key` -- all rc 0.
2. `byre develop` → passphrase, then `byre: credentials: delivered.`
   BEFORE the first hook line (the hook's first line may share that row --
   disclosed residual); every value intact, QA_FILE a path whose file
   holds both lines, zero BYRE_cred* vars. The session shell sees the
   same values.
3. Refused at `set` (rc 1, `bash owns this name; choose another key name ...`):
   SECONDS UID _ PS0 PS1 PS4 PROMPT_COMMAND SHLVL EUID RANDOM LINENO HISTCMD
   BASHOPTS BASH_ENV BASH_FOO COMP_WORDS READLINE_LINE. Accepted: IFS PATH
   HOME BASHFUL_KEY2 COMPUTE_KEY PS5 bash_lower (unset them straight away;
   a delivered PATH would break the box).
4. Hand-rename a row to `SECONDS = "encrypted:..."`: `credentials list`
   names it, `byre develop` exits 1 naming it (never the value), and
   `byre credentials unset SECONDS` removes it.
5. `byre config` → Env vars → `a` → ↑ to Source, → to `[credential]`,
   ↓ Key `SECONDS`, Tab, value, `^s` (Enter never saves; pressing it puts
   the value field into a newline-error state -- Esc and redo) → the same
   `✗ ... bash owns this name` rule; `PROMPT_COMMAND` likewise; `IFS` is
   written. A develop with IFS delivered launches; `/proc/1/environ`
   carries it.
6. TEARDOWN: unset the rows; rm box, image, the skill.

## Journey: a credential in the global config

A fresh `BYRE_HOME` with no `default.config`, two project dirs A and B,
each developed once.

1. `byre config --global` → Env vars → `a` → ↑ to Source, → to
   `[credential]`, ↓ Key `QA_GLOBAL`, Tab, value. Before `^s` the form
   shows `writes to the global config (<home>/default.config) — every
   project on this machine takes this value, and every launch on this
   machine will then ask for this file's passphrase`; `^s` opens the
   passphrase modal with the same line; passphrase twice → the row lists
   as a credential. Quit. `default.config` has the row and a
   `[credentials]` block; A's and B's configs are untouched, and
   `~/.byre/default.lock` exists.
2. `byre develop` in A → `byre: unlocking credentials: global config (1)`, one
   prompt `passphrase for default credentials`, then `byre: credentials:
   delivered.`; `printenv QA_GLOBAL` in the box shows the value. Same in B.
   `byre develop < /dev/null` in A stops naming `--credentials=stdin` and
   `--credentials=skip`.
3. Opt B out: `byre config` in B → Env vars → Enter on the inherited
   `QA_GLOBAL` row → `Override here` → Source to `[disabled]`, accept,
   `^s`. `byre develop` in B → no unlocking
   line, no prompt, and `QA_GLOBAL` is unset in the box. A still asks.
4. Rotate: `byre config --global` → Env vars → `r` → the unlock page →
   `Change the passphrase (typed)…` → current passphrase, new one twice →
   the modal closes with no error. A's next develop accepts only the new
   passphrase. `byre credentials rekey --global` from any directory
   (outside A and B too) does the same and enrolls no project there.
5. Moved file: open `byre config --global` → Env vars in one window; in
   another, `byre mcp add --global qa https://example.com/mcp`. Back in
   the editor, add a second credential → `✗ the config file changed on
   disk since this editor opened it — nothing was written; quit and
   reopen ...`; `default.config` still has the `[[mcp]]` entry and no
   second row. Quit, reopen, add it → written.
6. `byre credentials set QA_X --global --layer acme` → rc 2, `--global
   and --layer are different files; pick one`.
7. TEARDOWN: `byre credentials unset QA_GLOBAL --global` (and the step-5
   row), `byre mcp remove --global qa`, delete the `[credentials]` block;
   rm both boxes and images.

## Journey: SSH unlock key, field checks

The unit and gated suites drive an in-process agent and a stock
`ssh-agent`; these legs need real agents, a real ssh hop and a phone, so
they run by hand before a release. Use a throwaway Ed25519 key made for
the pass (never a login key), a project P with one dummy credential, and
OpenSSH's `ssh-agent` unless the leg names another. Never sign with the
key outside byre: a signature over byre's request IS the passphrase.

1. Local 1Password agent (`SSH_AUTH_SOCK` at 1Password's socket; key
   created in 1Password). `byre credentials unlock-key set '<key line>'`
   → two approval prompts (note what 1Password's prompt says, and whether
   it asks for both requests or remembers the first); `byre: the project
   config (...) now unlocks with SSH key SHA256:...`, then the
   save-the-passphrase instruction. `byre develop` → `byre: unlocking
   credentials: project (1, SSH key)`, the `asking your SSH agent` line,
   one approval, `project config credentials unlocked by SSH key ...`,
   no passphrase prompt, value in the box. Lock 1Password and run
   `byre develop` again: note whether the key is still listed (a
   prompt to unlock 1Password) or reported `not in your agent` (then
   the passphrase prompt).
2. Forwarded 1Password agent: `ssh -A` to the inttest VM from the
   1Password machine, `byre develop` P's copy there (restored from a
   backup, or locked to the same key) → the approval appears on the
   laptop, the box gets the value. `byre credentials unlock-key show`
   on the remote side prints the same 52 characters as on the laptop.
3. `ssh-add -c ~/.ssh/<qa key>` → `byre develop` → the `ssh-askpass`
   confirm appears; declining it → `the SSH agent refused to sign ...`,
   then the passphrase prompt; accepting → unlocked.
4. Stale forwarded socket in tmux: start tmux inside an `ssh -A`
   session, detach, log out, log back in WITHOUT reattaching the old
   socket's session, attach the old tmux → `byre develop` there → `byre:
   the SSH agent at <socket> did not answer` (or `no SSH agent
   reachable`) within about 2 seconds, then the passphrase prompt.
   `byre develop --credentials=ssh-agent < /dev/null` stops naming the
   locked file and the other modes.
5. Phone with no agent: save `byre credentials unlock-key show` output
   in the password manager; from the phone's ssh client (no agent
   forwarded) `byre develop` → no agent line beyond `no SSH agent
   reachable`, the passphrase prompt; paste the saved passphrase →
   unlocked, value in the box.
6. Editor: `byre config` → Env vars → the top row reads `Unlock: names
   SSH key SHA256:...`; Enter → the unlock page shows the dedicated-key
   warning and `The passphrase is never shown here; ...`; with the agent
   unreachable, locking to a key says so and `Change the passphrase
   (typed)…` still works.
7. TEARDOWN: `byre credentials unlock-key unset`, unset the row, remove
   the qa key from every agent and delete it from 1Password.

## Journey: shared-auth hooks with dummy logins

opencode-, gemini-, codex-shared-auth. Loginless: plant
dummy files straight into the volumes with `docker run --rm -u 1000:1000
-v <vol>:/d debian:bookworm ...`. Start with NO `byre-machine-u<uid>-*`
volumes (they are shared by every project on the engine). opencode's TUI
clears the scrollback: record the raw pane with `tmux pipe-pane -o 'cat
>> log'` and read the hook lines from the log.

1. Promote: project with the agent and sharing declined; develop once
   (Ctrl-C at the login gate). Plant a dummy login in the state volume
   (opencode `auth.json` in `.opencode`; gemini's four identity files in
   `.gemini`; codex `{"OPENAI_API_KEY":"sk-DUMMY"}` as `auth.json` in
   `.codex`). Add `skills = ["<agent>-shared-auth"]` to the store config
   and develop. Expect `promoted this box's ...` (codex: `published this
   box's Codex login as the machine-wide credential`); the local file is
   now a symlink into `/home/dev/.byre-identity/<agent>/`, the machine
   volume holds the dummy at 0600.
2. Refuse: with a regular local login in place, replace the SHARED file
   in the machine volume with a symlink (`-> /etc/passwd`), then a FIFO,
   then a directory, one launch each. Expect `refusing: the shared ...
   is a symlink or not a regular file`, the local login byte-identical,
   and the hook done within seconds (the agent then runs). gemini judges
   each of its four files separately (one healthy file still links).
3. gemini `settings.json` as a FIFO in `.gemini` → `... is a symlink or
   not a regular file; not seeding selectedType`, no hang.
4. TEARDOWN: rm boxes, project volumes, and the three machine identity
   volumes.

## Journey: shared-auth field gates -- gemini + grok (PARKED -- live logins + maintainer)

Not part of a normal pass: two live checks, each needing the maintainer
and a real login host-side (an exception to the dummy-creds convention).
Each flips `companion_for` -> `shared_auth_for` in the skill's skill.toml
on pass (plus the `TestBuiltinSharedAuthDeclarations` table and the
skill's composition pin test). A vouch follows its field gate, never
source alone (the grok-v1 lesson). Tracked in TODO.md ("Maybe someday").

1. **gemini two-box OAuth:** two boxes with gemini + gemini-shared-auth.
   Box A: real "Login with Google" paste-code flow -- the seeded
   `selectedType` means NO auth-method picker appears (if it does,
   that's a finding); after login, `~/.gemini/oauth_creds.json` must
   still be a SYMLINK into `~/.byre-identity/gemini/` (a regular file =
   the login-fork came back). Box B, launched after: `gemini -p 'say ok'`
   with no login prompt. GOTCHA: do not open gemini's `/auth` dialog
   after login -- it rm's the symlink and re-forks. Rotation is already
   proven safe (Google installed-app refresh tokens don't rotate;
   AGENT-CREDENTIAL-MECHANICS, the Gemini section's CORRECTED / CONFIRMED
   2026-07-16 block), and the seed plumbing is
   field-proven credential-less -- only the live cross-box login
   remains.
2. **grok ~6h broker rollover (ADR 0036):** watch a real box refresh
   through the broker across the access-token lifetime -- or force it
   (the broker honors `GROK_AUTH_EXPIRED=1`; see
   `grok-shared-auth/grok-auth-broker.sh`) -- and confirm the backend
   accepts the refreshed pair end to end.

## Harness conventions (carry between passes)

### Setup

- ONE driver per VM at a time. The gated suite assumes an exclusive
  engine: a concurrent QA pass's boxes walk into the deliver pool-scan
  tests ("want exactly this box") and fail them. Before starting a suite
  run or a pass, check for a live driver: `tmux ls` on every socket you
  know (`tmux -L <sock> ls`), and `docker ps --filter
  label=byre.project` for boxes you don't own.
- Build the candidate from `git archive <sha>`, never the working tree
  (docs are embedded in the binary, and another session may be editing
  them). The archive carries no VCS stamp, so `byre version` says
  `(devel)` -- expected.
- A bare `byre-inttest` can report a green gate it did not run: go test
  replays CACHED package results, including the docker-touching ones
  (`internal/runner (cached)` on a suite that builds boxes). For a release
  gate always pass `-count=1`, and prove the tier fired at least once per
  pass with `-v`: count `=== RUN` and account for every `SKIP` (a missing
  `BYRE_DOCKER_TESTS`/`BYRE_TUI_TESTS` skips silently and still prints
  `ok`; the agent-contract tests are the expected skips, per RELEASING.md).
- Memory: the runner has ~4 GB and may host the owner's other stacks.
  Check `free -m` before agent legs. An agent TUI killed with `exit status
  137` right after its login gate is the kernel OOM killer (`docker
  events` shows `oom`; `dmesg` names the process), not byre -- redo any
  leg that died that way.
- A cold Claude install is too slow for short automated passes; use an
  agent-less or pre-warmed box when the journey isn't about install.
- /bin is usr-merged on the VM, so PATH-stripping cannot hide docker for
  a no-engine leg; an engine-less environment (e.g. a macOS host) exercises
  those messages instead.
- `/workspace` in the box IS the project dir, bind-mounted: a file
  planted there with `docker exec` appears on the host, and a host-side
  `rm` of it before `grab` makes grab report "no such path". Plant grab
  fixtures under `/tmp` in the box.
- Seeding a config by appending `agent = "none"` AFTER a `[[context]]`
  table writes `context.agent` -- the TOML-scoping footgun byre refuses
  in packages -- and `byre config` refuses the file. Put bare keys first,
  or write the whole file.
- Write config and layer files via an ssh heredoc, never typed keys: a
  quoted TOML string inside an ssh+send-keys wrapper gets stripped by the
  REMOTE shell before the keys land, and byre rightly refuses the
  quoteless result.
- Name a python pty driver anything but `pty.py`: it shadows the stdlib
  `pty` module and every run dies with an AttributeError.

### Process control

- Create QA windows as bare shells and send commands with send-keys:
  tmux `respawn-pane -k` RERUNS the window's original command, so a
  window created with an inline `develop` relaunches the session.
- Non-TTY `develop` hangs at attach (expected) -- always drive it under
  tmux/a real pty.
- Send each Ctrl-C (and each Escape) as its own send-keys call with a
  beat between: two in ONE send-keys can arrive as one, and TUIs (claude)
  swallow them.
- gemini's auth chooser, code prompt and folder-trust dialog each
  swallow a lone Ctrl-C. Send Ctrl-C twice as separate calls, then VERIFY
  the session died (`docker ps`) before treating later screens as the new
  box's or planting into its volumes. Its oauth code prompt also times out
  after 5 minutes of inactivity (its own limit, exit 41) -- drive it
  promptly.
- Driving `vi` through `^e`: `o` on a COMMENT line inherits vim's comment
  leader, so an intended invalid-key edit lands as `# packages = [...]` --
  valid config, and the UI correctly says "Reloaded from file". A journey
  step expecting the error banner then passes for the wrong reason.
  Position on a non-comment line first (`:N`, then `o`), and always `cat`
  the file to confirm the edit you think you made.

### Capturing an exit status

- Never pipe the measured command (`cmd | tail` makes `$?` tail's), and
  never chain `; echo rc=$?` on a line you might Ctrl-C -- an interrupt
  aborts the whole line. Send the echo as its own keystroke afterwards
  (`$?` survives until the next command).
- Over ssh there is a THIRD shell layer: an unquoted `$?` in an
  ssh+send-keys wrapper is expanded by the REMOTE shell, so it reports the
  wrapper's own last status. Send `echo rc=$?` single-quoted end to end.
- A passphrase prompt swallows whatever is typed next, masked: an `echo
  rc=$?` sent while develop waits at `passphrase for ...` becomes a wrong
  passphrase. Wait for the prompt to be answered before measuring.
- After a Ctrl-C the tmux wrapper's `; echo $? > file` never runs, so an
  empty status file proves nothing about whether the process died. Judge
  death by `tmux list-panes -F '#{pane_dead}'` and a `pgrep`, and re-test
  a "the first Ctrl-C was ignored" impression before reporting it.

### Observation

- Wait for meaning, never for names that also appear in the build log: a
  pattern naming the agent (`grok`, `codex`) or a skill
  (`opencode-shared-auth`) matches the build's COPY lines long before the
  firstrun prompt, and a Ctrl-C sent on that match lands in the build.
  Wait for login- or hook-specific text (`one-time code`, `Open this
  link`, `promoted`, `refusing`), with `grep -E` when the pattern
  alternates.
- "Box up" means the `dev@` prompt, never a banner alone, and never a
  match from the PREVIOUS session's scrollback: `clear` + `tmux
  clear-history` before a relaunch you intend to wait on, or match against
  `tail -1` of the pane, not the whole capture.
- Wizard answers race the prompts at fixed sleeps; capture the pane after
  each answer when a journey depends on WHICH question consumed a key.
- The opencode shared-auth firstrun gate re-runs on EVERY launch until a
  login exists, so a loginless box must be skipped past the gate before
  probing agent env.
- `byre: wrote <path>` on `^q` after a `^e` edit is NOT a spurious save:
  reportSaved compares open-time and quit-time BYTES, so a lasting
  published edit reports written and a net-identical session (an edit,
  then another `^e` that reverts it) reports unchanged. Don't file the
  first case as a bug.

### Teardown

- Filter teardown by the journey's own project id. A blanket `docker rm
  -f $(docker ps -q --filter label=byre.project)` kills every OTHER
  journey's box on the VM, which byre then reports faithfully as `exit
  status 137 (SIGKILL -- the box was killed out from under the session
  ...)`.
