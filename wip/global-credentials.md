# Plan: encrypted credentials in the global config

Status: PLAN, not built. Every open question is ruled (see Decisions). Next:
Codex and Ergo read this corrected plan, then implementation. Delete on ship
(absorbed into the ADR 0057 amendment and the docs).

Provenance labels: **[code]** = read in the tree on 2026-12-20; **[ADR]** =
stated in `docs/adr/0057-project-credentials.md`; **[proposed]** = this plan;
**[unverified]** = believed, not checked; **[review]** = found by the plan
review of 2026-12-20 (Codex, kimi, glm, deepseek, minimax; ergo timed out),
with the number of reviewers that reported it, not re-run by me.

## What the user gets

Today an encrypted value (`byre credentials set KEY`) can live in a project's
config or in a named layer. It cannot be put in the global config
(`~/.byre/default.config`), so "one OpenRouter key, encrypted, in every box
on this machine" has no supported spelling: the choices are a layer every
project must remember to extend, or a plaintext `[env]` literal in the global
config, which is baked into every image.

After this change:

- `byre config --global`, Env vars screen: the Source picker offers the two
  encrypted kinds, the masked value input, the multiline `^e` draft and the
  rekey key -- the same screen a project config already has.
- `byre credentials set KEY --global` (and `unset`, `rekey`) for scripts and
  pipes.
- Every project on the machine then receives the value at launch, after the
  global file's passphrase is entered, unless that project turns the key off
  with `KEY = ""`.

## What already works, and what is missing

Already works **[code]**:

- The launch side reads the global file. `config.CascadeFiles` returns it
  first, labelled `default`; `config.EncryptedRows` groups its winning rows
  with that file's own `[credentials]` block. `resolve.go`, `status.go` and
  `credentials list` all consume that view. The ADR's own example plan line is
  `unlocking credentials: default (2), layer acme (1), project (3)` **[ADR]**.
  So a hand-written global row plus block should already unlock and deliver:
  every stage is label-agnostic by reading **[review, 5 of 5]**. Nothing
  proves it. The one test that writes a global row
  (`TestEncryptedRowsOverTheRealCascade`) has the project switch it off, and
  the launch tests hand-build their groups **[review, 4 of 5]**.

Missing **[code]**:

1. No write target. `credentialTarget` (`internal/commands/credentialscmd.go`)
   resolves to the project config or `--layer <name>` only.
2. No editor path. `commands.Config` passes a nil `CredentialAdmin` for
   `TargetGlobal`, so the Env screen hides the kinds and shows
   `credentialNoWritePathNote` on an existing row.
3. No lock. Project configs are written under the project's setup lock and
   layers under `layers/<name>/lock`; the global file has none, and its
   editor saves "unserialized" by its own comment. The credential write path
   is a compare-and-swap under the lock that belongs to the file **[ADR]**.
4. The ADR records the exclusion as deliberate ("project config, layer -- not
   `default.config`"). It gives no reason beyond "no credentials verb can
   target the file", so this plan reads it as scope, not a ruling against
   **[my reading]**.

## Design **[proposed]**

### One new write target

Add `globalCredTarget(home)` beside `projectCredTarget` and `layerCredTarget`:

- `path`: `<home>/default.config`; `follow: true` for reads (host-owned --
  same class as a layer). Writes replace the file by rename, so a symlinked
  global config stops being a symlink on the first byre write; see Dotfiles
  below.
- `label`: `"global config"` (the label `declLayerPath` already uses).
- `lockFile`: `<home>/default.lock` (new; `config.DefaultLockPath(home)`).
- `prepare`: create `home` when the write lands (as the global editor does).
- `disclosure`: `writes to the global config (<path>) -- every project on
  this machine takes this value`, shown before a value is accepted, CLI and
  editor from the one seam, as the layer disclosure is. It also says that
  every launch on this machine will then ask for this file's passphrase.

Everything downstream of the target (`readCredTarget`, `writeCredTarget`,
`writeCredentialRow`, `writeCredentialRekey`, the `credentialAdmin` seam) is
target-agnostic already and is reused unchanged. No new crypto, no new
storage, no change to the launch flow, the payload stamp or delivery.

### CLI

`--global` on `credentials set|unset|rekey`. `--global` with `--layer` is a
usage error (exit 2) raised at the cobra edge with `usageError` -- `byre
config`'s own check is a plain error that exits 1, so its wording is copied
and its mechanism is not **[review, 2 of 5]**. `credentials list` needs nothing: it already names each row's source
file.

### Editor

`commands.Config` builds a `credentialAdmin` over `globalCredTarget` for
`TargetGlobal` and passes the same lock as the editor's save guard. With no
production target left that lacks a write path, `credentialNoWritePathNote`
and its three call sites are deleted; the nil-`CredentialAdmin` branch stays
only if a test constructor needs it, otherwise goes too.

### The lock, and who takes it

A lost credential write is the failure being guarded: a writer that read the
file before a `set` and saves after it puts the old bytes back, silently
dropping the new row (or reverting a rekey to the old passphrase). The
compare-and-swap catches that only for writers that re-read under the lock.

byre's writers of the global file **[code]**:

| Writer | Where | Today |
|---|---|---|
| `byre config --global` save | `commands/config.go` | drift check, no lock |
| picker favourites | `onboard.SaveDefault` | read-modify-write, no lock |
| shared-login answer | `onboard.SaveSharedAuthDefaultPick` | read-modify-write, no lock |
| `--global` add/remove verbs (MCP servers, context, Claude skills) | `commands/nameddecl.go` | read-modify-write, no lock |

All four take `default.lock` around their read-modify-write. This matches
the layer rule ("every cooperating writer takes it" **[ADR]**). A user
hand-editing the file in their own editor (the editor's `^e` handoff
included) is outside it, as for every byre config.

The add/remove verbs are the sharpest case **[review, 1 of 5]**: they save
with no drift check, and their save deletes rows they did not read. Racing a
global `credentials set` they would drop the new row and keep the
`[credentials]` block -- orphaned rows that stop every launch on the machine.

Rules for the implementer **[review]**:

- **The home directory exists before the lock is taken.** The lock file is
  created in `~/.byre`, and the three non-editor writers create that
  directory inside themselves. So the lock is taken INSIDE those functions,
  after their own mkdir / `prepare`, never around the call -- otherwise the
  first `byre mcp add --global` on a fresh machine fails (3 of 5).
  `writeCredTarget` already runs `prepare` first.
- **Order is project lock, then default lock. Always.** First-run onboarding
  already writes the global file while holding the project setup lock
  (`develop.go` / `build.go` -> `onboardIfNeeded` -> `onboard.SaveDefault`,
  `SaveSharedAuthDefaultPick`) (5 of 5). Nothing takes them the other way
  round. Stated at `DefaultLockPath`.
- **`default.lock` never goes to `withTwoSetupLocks`**: that helper orders by
  path string, which would put the default lock first (1 of 5).
- **A credential commit never runs inside the editor's save guard.** Both use
  `default.lock`, the lock is not re-entrant, and the wait is unbounded: it
  would hang. Today the two never nest, for all three editors (1 of 5).
- **No prompt sits inside the lock.** Onboarding's prompts precede its saves
  today; keep it so.
- The lock-wait line says "another byre setup on this project"; give the
  default lock its own wording.

### Repair messages name the right file

Three existing messages tell the user to run an unqualified credentials verb
**[review, 2 of 5]**: the missing-identity error and the lost-passphrase
refusal in `internal/commands/credentials.go`, and the damaged-row status in
`internal/configui/listitem.go`. For a global row, `byre credentials unset
KEY` fails on the project file, and `byre credentials set KEY` writes a
project-only shadow while the global row stays broken for every other
project. Each message takes the contributing file's flag (`--global`,
`--layer <name>`, or none). Layers have this fault today; this fixes both.

### The editor never writes over a file that moved

Ruled (Decisions 3 and 4). The hole, Codex's one blocker: open the editor;
another command changes the file (adds credential B, or anything else); set
credential A or rekey in the editor; then save normally. The credential
write re-reads the file and keeps the other change, but the editor adopts
the written bytes as its drift baseline (`saveBase`) without loading that
change into its working rows, so the later save passes the drift check and
removes it. `credentialAdmin.Set` states this as an accepted residual today,
for project and layer editors.

The fix, for all three editors (project, layer, global): a credential write
from the editor is held to the editor's OWN baseline. `CredentialWrite` and
the rekey call carry the editor's `saveBase`/`saveBaseErr`; the admin's
compare-and-swap bases on those bytes instead of a fresh read, so a file
that moved since the editor last knew it refuses. The refusal says the file
changed on disk since the editor opened it and to quit and reopen; it
offers no overwrite and attempts no merge. The pending value is dropped with
the attempt, as on every refused write today. The residual comment in
`credentialAdmin.Set` goes. The CLI verbs are unchanged: they have no
stale view, and keep their read-then-compare under the lock.

Accepted consequence: an editor with unsaved edits that hits this refusal
is where an ordinary drifted save already puts it -- save through the
overwrite prompt, or lose the edits.

### Surfaces that need a sentence, not code

- **Backup/restore**: a backup carries the project config only, so global
  rows do not travel in the file; the destination machine's own global
  config decides whether the key is declared there. `--no-credentials` is
  unaffected.
- **Preset apply**: presets replace project configs; the global file is not
  in that path. A preset row that overrides a global credential is the
  ordinary nearer-file-wins rule, shown in the review like any row: no
  warning, no docs note (Decision 6).
- **Dotfiles**: byre saves a config by rename, which replaces a symlink at
  the destination instead of writing through it **[review, 1 of 5; the
  comment in `hostopen/publish.go` agrees; not run]**. So a symlinked global
  config becomes a plain file on the first byre write, and the dotfiles copy
  is left as it was. That would already be true of every byre write to this
  file. This plan does not build write-through; the docs say what happens,
  and TODO.md tracks the fault (Decision 5).
- **`--self-edit`**: binds only the project's store directory
  (`runparams.go`), so the in-box agent cannot rewrite the global file
  **[review, 5 of 5]**. A mount the user adds themselves is their grant.
- **Security-model page**: the accepted consequence in Decision 1 (every
  launch asks; a launch with no terminal stops) is recorded there in the
  same unit of work.

## Tests (rule-asserting, per CLAUDE.md)

- `TestCredentialsSetGlobalMintsTheIdentityAndWritesTheRow` -- row and block
  land in `default.config`, project config byte-identical.
- `TestCredentialsGlobalAndLayerIsAUsageError` -- exit 2, names both flags.
- `TestGlobalCredentialWritesTakeTheDefaultLock` -- mirror of
  `TestLayerCredentialWritesTakeTheLayerLock`.
- `TestGlobalCredentialWritesCompareAndSwap` -- a concurrent change refuses.
- One test per other writer (editor save, favourites, shared-login answer,
  `--global` verbs) that it takes the lock.
- `TestGlobalWriteDisclosureNamesEveryProject` -- fragment + path.
- An editor credential set, and an editor rekey, refuse when the file moved
  since the editor's baseline, leaving the file byte-identical -- one case
  per editor target. Any existing test that pins the old residual changes with
  it.
- A first `--global` add verb on a machine with no `~/.byre` still succeeds
  (the lock-after-mkdir rule).
- Each of the three repair messages names `--global` for a global row and
  `--layer <name>` for a layer row.
- `configui/hostenv_test.go` asserts `credentialNoWritePathNote` today and
  moves with its deletion.
- The gated launch case is listed in the ADR index as `[arm(gated): ...]`
  and lives in an integration-named file, or `TestDoctrineIndexArmsResolve`
  fails.
- `TestDevelopDeliversAGlobalCredential` -- the missing end-to-end: a global
  row unlocks and reaches the payload; a project `KEY = ""` spends no
  passphrase on it.
- configui: the `--global` Env screen offers the kinds and rekey; a tuitest
  screen check, looked at for real before anything is claimed about it.
- Gated: one `byre-inttest` case launching with a global credential, docker
  and podman.

## Docs sweep (same unit of work)

- ADR 0057: dated amendment lifting the `default.config` boundary, naming the
  lock and its four takers; `docs/adr/README.md` index line and arm list.
- GLOSSARY "Project credentials": the term stays; its definition widens to
  a project config, a layer, or the global config (Decision 7). The
  user-facing noun stays "credentials"; no new glossary term.
- README / configuration reference / security-model page / commands page
  (byte-pinned) / `byre credentials` long help: editor path named first,
  then the command.
- QA-PLAYBOOK: a manual pass for the `--global` Env screen.
- `wip/byre-credential-scan.md` (Pete's, untracked): already describes the
  strings generically; no edit needed.

## Build order

1. `DefaultLockPath` + the four existing writers take it, inside each
   writer after its mkdir (no behaviour change, fresh machine included;
   tests).
2. `globalCredTarget`, `--global` on the three verbs, disclosure, the three
   repair messages (tests).
3. Editor: credential writes held to the editor's baseline, all three
   targets (tests).
4. Editor wiring for the global target, note removal (tests, real-screen
   check).
5. End-to-end launch test + inttest case.
6. Docs sweep, ADR amendment.
7. Reviews: Codex, Zai, minimax and kimi, parallel and independent, doctrine
   line required; Ergo if its plan review was useful; Grok if logged in.

Each step is a commit. Implementation by Opus, driven and reviewed here.

## Not in this plan

SSH-agent-backed identities (TODO, L), a secret-manager backend (parked),
any change to how many passphrases a launch asks for, and any opt-in
("stored globally, received only where named") grammar -- ruled out below.

## Decisions (Pete, 2026-12-20)

1. **Every box receives a global credential automatically.** A row in the
   global config behaves like any other global setting; a project opts out
   with `KEY = ""`. Accepted consequence: once one global credential exists,
   every `byre develop` in every project asks for the global passphrase, and
   a launch without a terminal stops unless it passes `--credentials=skip`
   or `--credentials=stdin`. The alternative (stored globally, delivered
   only to projects that name it) was offered and not taken.
2. **Dated amendment to ADR 0057**, not a new ADR.
3. **The editor's silent-loss hole is closed for all three editors**, not
   the global one alone.
4. **It is closed by refusal**: an editor credential set or rekey stops when
   the file changed underneath it and says to quit and reopen. No merge, no
   overwrite prompt.
5. **A symlinked global config is left as it behaves today** (replaced by a
   plain file on save). Docs say so; TODO.md tracks the underlying fault.
6. **No warning when a preset overrides a global credential.** It is the
   ordinary override rule; dropped entirely, docs included.
7. **The glossary term stays "Project credentials"**, definition widened.
8. **Plan review**: Codex (continuing) and Ergo (fresh) on the corrected
   plan. **Code review**: Codex, Zai, minimax, kimi.

## Addition (Pete, 2026-12-20): `ctrl+e` **[Codex round 3: part A clean; part B's one required change applied]**

Two rulings made after the code review of the work above. Both are editor
changes in `internal/configui`; neither changes a file format or the CLI.

### A. Whole-file `ctrl+e` works on a copy

**Today.** In the form, `ctrl+e` hands `$EDITOR` the real config file
(`form.go`, `openEditor(m.filePath, ...)`). The text editor writes it
directly, outside every lock. If another byre command writes that file while
the text editor is open (for the global config: `byre credentials set
--global` from any terminal), the text editor's save puts the old contents
back and the other write is lost without a word from byre. On return,
`onEditorClosed` adopts whatever is on disk as the new baseline, so the
editor's own moved-file check cannot see it either. True of all three
editors (project, layer, global).

**After.** `$EDITOR` never opens the real file. It edits a copy, and byre
publishes the copy's bytes under the lock that owns the file.

**The handoff.** `ctrl+e` on a clean form:

1. Reads the real file with the reader the form uses. If what is on disk
   differs from the editor's baseline (`saveBase` / `saveBaseErr`, bytes or
   existence), it refuses before opening anything: `ErrDrift` and the "quit
   and reopen the editor" sentence. So a handoff always starts from the
   baseline, and "snapshot" below means those baseline bytes. (A clean form
   does NOT imply the file is unmoved: `dirty()` compares form signatures
   only.)
2. Writes the bytes to a private temp file
   (`hostopen.PlainCreateTemp("", "byre-config-*.toml", hostopen.ProcessTemp)`).
   A file that does not exist yet gives an empty copy. A failure creating,
   writing or closing the copy removes it and shows the error.
3. Opens `$EDITOR` on the copy, `editorRoots` passed as today.

**The return.** One table; every row leaves the form and its baseline as a
matched pair, and no row loads the copy into the form unless byre published
it.

| What happened | Real file | Form + baseline | The copy |
|---|---|---|---|
| Copy deleted | untouched | unchanged | gone; error shown |
| Copy unreadable or over `config.MaxConfigBytes` | untouched | unchanged | KEPT on disk, NOT pending; error shown, path named |
| Copy byte-identical to the snapshot (whether or not `$EDITOR` exited clean) | untouched | unchanged | removed; status "No changes" (an `$EDITOR` error is still shown) |
| `$EDITOR` exited with an error and the copy changed | untouched | unchanged | KEPT as the pending edit; message carries the error and says `ctrl+e` reopens the edit |
| Copy does not parse (`config.Parse`) | untouched | unchanged | KEPT as the pending edit; message carries the parse error and says `ctrl+e` reopens it |
| Setup step (`runPrepare`) fails | untouched | unchanged | KEPT as the pending edit; error shown |
| Real file moved since the snapshot (found under the lock) | untouched | unchanged (still the old pair; the next `ctrl+s` meets the existing overwrite prompt) | KEPT on disk, NOT pending; refusal wraps `ErrDrift`, says nothing was written, and names the copy's path so the hand edit can be recovered |
| The lock cannot be taken | untouched | unchanged | KEPT as the pending edit; error shown |
| Publish returns an error | unknown: publish can report an error after its rename landed | unchanged, NOT reloaded. If the rename did land, the next `ctrl+s` or `ctrl+e` meets the moved-file check | KEPT on disk, NOT pending; error shown, path named |
| Published, then the lock's release reports an error | the copy's bytes | as the Published row; the release error is shown as a warning | removed |
| Published | the copy's bytes | form = the parse of the copy's bytes; baseline = those same bytes. One source for both, no re-read | removed; status "Reloaded from file" |

**The apply, in order:** read and parse the changed copy -> `runPrepare`
-> enter the guard -> re-read the real file and compare with the snapshot
(the bytes-plus-existence comparison `Save` uses, refusing other read
errors) -> publish the copy's bytes with the publish call `Save` uses ->
set a "published" flag -> leave the guard. The flag, not the guard's
returned error, decides which row applies: a guard returns its callback's
error and its unlock error combined. The baseline is the bytes byre just
published, so there is no post-publish read to fail. `runPrepare` runs BEFORE the guard
on every apply attempt: on a never-enrolled project the lock's directory
does not exist until it has run. The apply does not call `m.write()` (that
takes the guard itself and reconciles the form; this publishes bytes).

**The pending edit.** At most one, held as a path. Its snapshot is the
baseline at the time of the handoff and is never refreshed.

- `ctrl+e` with a pending edit reopens that copy, and needs a clean form
  exactly as a fresh `ctrl+e` does: with unsaved form changes it refuses
  with the existing "save or discard" message. So applying a pending edit
  can never replace unsaved form changes.
- A pending edit does not make the form dirty. Form edits, structured
  saves and credential writes stay available. One that changes the real
  file's bytes makes a later apply of the pending edit meet the
  moved-file row: refused, copy kept, path named.
- byre never deletes a kept copy except on publish or on the no-change
  row. A kept copy adds no question at quit (the ordinary confirm for
  unsaved form changes is untouched).
- Every kept copy, pending or not, goes on a list of recovery paths; a
  session can collect several. `Run` hands that list to its caller on
  every return, the error return included (its result grows from
  `(bool, error)` to carry it), and the caller prints one line per path.
  The files live in the process temp directory.
- After the moved-file row there is nothing to retry: the snapshot is
  stale for good and the baseline no longer matches the disk, so the next
  `ctrl+e` is refused at the handoff. Quit and reopen.

**Parse, not validate.** The copy must parse (`config.Parse`, the file
loader's decoding rules). It is not run through `ValidateLayer`, and the
"no `template` in a layer" rule is not applied: the raw handoff accepts
what it accepts today, and those rules fire where they fire today, on the next structured save.

**Reporting.** `reportSaved` is unchanged: `uiWrote`, else net content
against the file as the session opened it. The plan does not redefine it.
`savedOnce` is set when byre publishes.

**The setup step.** `runPrepare` moves from before `$EDITOR` opens to the
apply. A look-and-quit, a no-change round trip and a parse failure no
longer enroll a project. A refused apply can still have enrolled (setup ran
before the moved file was found). The existing test that requires a
prepare failure to stop `$EDITOR` launching is replaced.

**Consequences to state, not hide.**
- Whether a symlinked config survived `ctrl+e` depended on the text editor
  (some write through a link, some replace it). Now byre's publish always
  replaces the link with a plain file, as `ctrl+s` does. The TODO.md entry
  on symlinked configs gains this case.
- A hand edit that does not parse is no longer written to the real file.
  Before, the broken file landed and the next launch failed on it.
- The copy holds what the config file holds: encrypted credential rows,
  never a decrypted value.
- Hand-editing the file outside byre, and any writer that is not byre, is
  still outside the lock. The ADR amendment says so in one sentence.
- The published bytes are the user's own, not a `tomldoc` rewrite. That is
  what the raw handoff has always been; ADR 0044's "every byre write rides
  tomldoc" wording gets the exception named.

**Implementer rules.**
- No prompt and no `$EDITOR` run inside the guard.
- The prose and Dockerfile handoffs (`prosePath`) are untouched. The new
  state has its own field, so `editorClosedMsg` routing stays unambiguous
  across the four handoffs (whole file, env value, context, Dockerfile).
- Removing a temp file uses `hostopen.PlainRemove(path, hostopen.ByreCreated)`.

### B. `ctrl+e` on any env value

**Today.** In the env item editor `ctrl+e` acts only on a credential row,
where it opens byre's built-in multi-line box (a secret must never reach a
temp file). On an ordinary `[env]` value it does nothing.

**After.** With the value field focused and the source picker on the
literal choice (decided by the picker's selected scheme, never by what the
text looks like: an `[env]` string that begins `env:` is still a literal),
`ctrl+e` writes the value plus one newline to a temp file
(`byre-env-*.txt`), opens `$EDITOR`, and reads it back into the field with
exactly one trailing newline dropped, still unaccepted: `enter`/`^s` accept
and `esc` discards, as for typing. The read is bounded
(`config.MaxConfigBytes`). The single-line field cannot hold a tab or any
other control character (its widget turns them into spaces), and it drops others (U+FFFD, bytes that are not valid UTF-8). The rule is
therefore general: the returned value is ACCEPTED only if the field, once
set, holds exactly the returned bytes. Otherwise it is REJECTED: the field
is put back to what it had and the message says the value holds characters
this field cannot keep. On a rejection, a read failure, an over-size file
or an `$EDITOR` error the temp file is kept and its path named (and joins
the recovery list above); it is removed only when its value went into the
field. The help line names `^e  $EDITOR` as the
other screens do. Credential rows keep the built-in box. Host rows (`git:`,
`env:`, `tz:`, `cwd:`, disabled) are unchanged.

**Line breaks: AWAITING PETE (until he rules, the general rule above rejects them, which is option (a) without the TODO entry).** Codex found (round 1) that an `[env]` value
with a line break is accepted by the config but does not arrive intact:
the Dockerfile generator writes it with Go's `%q` (`gen.go:450`), which
Docker reads as a literal backslash and `n`; and opening such a value in
the item editor today turns its line breaks into spaces. So a multi-line
`[env]` value is already broken end to end, before this change. Options:
(a) B is single-line: if `$EDITOR` returns a line break, the field is left
as it was and the message says an env value is one line; TODO.md records
that multi-line `[env]` values do not work. (b) B includes making
multi-line `[env]` values work: generator fix, a multi-line draft in the
item editor (for existing and inherited rows too), and a real-build test.

### Tests

Whole file:
- Published: real file has the edit, baseline moved, guard entered once,
  prepare ran before the guard.
- Each row of the return table, asserting the real file's bytes, the
  form's displayed value, the baseline, and whether the copy exists.
- Handoff refused when the file moved before `ctrl+e`.
- Moved-file refusal followed by a structured `ctrl+s`: the overwrite
  prompt appears; the other writer's bytes are not silently replaced.
- Parse failure -> `ctrl+e` reopens the same copy -> fixed -> published.
- `$EDITOR` exits non-zero after saving a change: copy kept and pending.
- Pending edit, then a structured save, then `ctrl+e` and apply: refused.
- Missing vs empty real file; file created or deleted by another writer
  during the handoff.
- Never-enrolled project and missing global directory: no-change and
  parse failure create nothing; a changed apply prepares before locking.
- Quit with a kept copy: the exit line names its path.
- Global editor: the guard is the default lock (existing seam in
  `internal/commands`).
- `reportSaved` after a prior `ctrl+s`, and after edit-then-revert.
- Pending edit plus UNSAVED form changes: `ctrl+e` refuses, the form's
  changes survive.
- Oversized and unreadable copies are kept and named.
- Lock cannot be taken; publish returns an error (form not reloaded);
  published then unlock error (form shows the copy, warning shown).
- Another writer changes the file right after the guard releases: the
  next save meets the moved-file check.
- Two kept copies in one session, and an error return from `Run`: both
  paths reach the caller.
- "Pending, then structured save, then apply" uses a save that really
  changes the file's bytes (the comparison is bytes and existence).

Env value:
- Literal value round-trips through a fake editor; an empty value; text that looks like a scheme.
- A returned tab, control character, U+FFFD or invalid UTF-8 is rejected, field unchanged,
  temp file kept. `$EDITOR` error, unreadable and over-size file likewise.
- Credential row still opens the built-in box; host rows do nothing; the
  key field does nothing.
- `enter` vs `^s` vs `esc` after the return.
- The four handoffs' close messages each route to their own handler.

Gated: a TUI test driving real `ctrl+e` with `EDITOR` set to a script, for
the whole-file path and the env value path, in the shipped-binary/tmux form
ADR 0038 sets.

### Docs

ADR 0057 amendment (the `ctrl+e` and hand-edit sentence), ADR 0044 (the
raw-handoff exception named), `docs/PRINCIPLES.md` P6 where it describes
`ctrl+e` recovery, `docs/ARCHITECTURE.md`, the user docs that mention
`ctrl+e`, `docs/QA-PLAYBOOK.md`, `TODO.md` symlink entry, `CHANGES.md`.

### Build order

1. A: copy-and-apply for the whole-file handoff, with its tests.
2. B: env value handoff, with its tests (after Pete rules on line breaks).
3. Docs.
