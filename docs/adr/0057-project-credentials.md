# Project credentials: encrypted values inline in the config files

> **Amended 2026-12-20**: the global config (`~/.byre/default.config`)
> holds credentials too. `byre credentials set|unset|rekey --global`
> write it, and the `byre config --global` Env screen writes it through
> the same seam as the project and layer editors. The exclusion below
> ("project config, layer -- not `default.config`") is lifted; it rested
> on no credentials verb being able to target the file. Without this, one
> key for every box on a machine meant a layer every project must extend,
> or a plaintext `[env]` literal baked into every image.
>
> Every box receives a global credential automatically, as it receives
> any other global setting; a project opts out with `KEY = ""`. Accepted
> consequence: once the global config carries one credential, every
> `byre develop` on the machine asks for that file's passphrase, and a
> launch with no terminal stops unless it passes `--credentials=skip` or
> `--credentials=stdin`. Rejected (offered and not taken): storing a
> value globally but delivering it only to projects that name it. A
> global credential follows the rule every global setting follows, the
> ordinary cascade.
>
> The global config has its own lock, `~/.byre/default.lock`, because
> no project's setup lock can serialize a file every project reaches.
> Every byre writer of the file takes it around its whole
> read-modify-write: the `byre config --global` save, the `--global`
> credential writes, the onboarding favourites and shared-login saves,
> and the `--global` add/remove verbs (`byre mcp`, `byre context`,
> `byre claude-skill`). Order: a project setup lock first, then the
> default lock, never the reverse -- onboarding writes the global config
> under the project lock -- and nothing waits on another lock while
> holding it. The lock file is created in `~/.byre`, so each writer
> creates that directory first.
>
> The editor's `ctrl+e` handoff is a byre writer of the file too, in all
> three editors: `$EDITOR` edits a private copy, and byre publishes the
> copy's bytes under the lock that owns the file, only if the file is
> still what the copy was taken from; otherwise nothing is written and
> the copy is kept and named. Hand-editing the file outside byre, and any
> writer that is not byre, is still outside the lock.
>
> An editor credential set or rekey is held to the editor's own drift
> baseline, for all three editor targets (project, layer, global): the
> compare-and-swap compares the file with the bytes the editor last knew,
> and a file another writer changed since is refused with the editor's
> drift wording and one remedy, quit and reopen. No overwrite, no merge.
> This replaces an accepted residual: the write used to re-read the file
> and hand the result back as the editor's baseline, so a change another
> writer landed first became part of that baseline without entering the
> editor's rows, and the next ordinary save removed it. The CLI verbs
> keep their fresh read; they hold no stale view.
>
> Repair messages that name a credentials verb (the missing-identity
> stop, the lost-passphrase stop, the editor's damaged-row status, the
> bash-owned and reserved-key remedies, the orphan-rows warning) carry
> the flag for the file that contributed the row: `--global`,
> `--layer <name>`, or none for the project config. An unqualified verb
> acts on the project config, so for any other file it removed nothing,
> or set a project-only shadow while the real row stayed broken.
>
> Unchanged by this amendment: byre saves a config by rename, so a
> symlinked global config becomes a plain file on byre's first save and
> the dotfiles copy keeps its old content. That was already true of
> every byre write to the file; TODO.md tracks it.

> **Amended 2026-12-24**: a file's passphrase can be PRODUCED by an
> Ed25519 key held in an SSH agent -- the **SSH unlock key** -- instead of
> typed. The file still has one lock, its passphrase; a fourth
> `--credentials` mode, `ssh-agent`, joins `ask|skip|stdin`; the launch
> record gains `credential_methods`. The decision, its byte contract and
> its residuals are the section
> [SSH unlock key](#ssh-unlock-key-amended-2026-12-24) at the end.

Without this, handing an agent an API key means `env_from_host` (the host
environment must already carry it) or a plaintext `[env]` literal (baked into
the image; the reference warns against it); neither stores a secret for the
project. Decided 2026-08-13: values are encrypted **inline** in
`env_from_host`, as `encrypted:` or `encrypted-file:` rows carrying an age
ciphertext. Each physical file owns the identity that opens its rows (in a
file-local `[credentials]` table, scrypt-wrapped under a passphrase) and the
cleartext recipient new values encrypt to; launch unlocks each contributing
file with its passphrase.

```toml
[env_from_host]
STRIPE_KEY = "encrypted:<age blob, base64>"        # arrives as an env var
TLS_CERT   = "encrypted-file:<age blob, base64>"   # arrives as a tmpfs file, path in an env var

[credentials]
identity  = "<scrypt-passphrase-wrapped age X25519 identity, base64>"
recipient = "age1..."   # the cleartext public half, so `set` never prompts
```

Principles: P1 (the footgun doctrine -- the threat model is the agent, and the
config files are the user's own; byre discloses rather than gates), P4
(legibility: the answer to the one real residual here is a louder consent
gate, not a storage architecture; a claim byre cannot stand behind is
qualified), P0 (the editor authors these; "expert vocabulary, hand-edit it" is
not an answer byre gives). Related: ADR 0026 (env_from_host -- the scheme set
these two members join), ADR 0031 (the scheme grammar), ADR 0035 (a layer's
values reach every project extending it, live), ADR 0011 (the fail-closed gate
whose shape the launcher wait takes), ADR 0052 (the tmpfs is a managed
path), ADR 0053 (the record carries outcomes, never values).

## Rejected: a vault directory

A separate store (named values under `~/.byre/projects/<id>/credentials/`,
`[[credentials]]` declarations naming what may be delivered and where, and a
join between the two) was ratified first and overturned in the 2026-08-13
grilling. Config can already hold an opaque 256-character plaintext API key,
so value legibility was never an invariant and "ciphertext doesn't belong in
config" defends nothing. An encrypted row is a plaintext env row plus at-rest
protection: blobs change only when a human re-sets the value (rekey does not
rewrite them), so a plain byte compare gives drift the same semantics as any
other value, and inline values keep the ordinary cascade semantics. The
vault's one real asymmetry (the preset bridge, below) is answered with
legibility at the consent gate; everything else it cost -- a join key, two
divergence states, credential-specific resolution with its own
orphan-shadowing hazard, an index, a lifecycle CLI -- bought nothing.

## The threat model IS the decision

The feature's security content is exactly three things, and the list of what
it does NOT defend is as binding as the list of what it does:

- **Confidentiality at rest against off-box disk access** (stolen laptop,
  backup blob, synced dotfiles): each value is an age ciphertext, X25519 to
  the recipient in its own file's `[credentials]` block, whose identity is
  scrypt-wrapped under the passphrase (pinned work factor; `SetMaxWorkFactor`
  bounds the unwrap as a LIVENESS measure, not a defense). The passphrase is
  the protection -- a weak one weakens the claim, and that is the user's
  residual. The recipient being CLEARTEXT is what makes passphrase-free writes
  possible: `set` encrypts to it without prompting, and rekey rewraps the
  identity alone, leaving every value blob byte-identical.
- **Explicit per-launch consent**: the row IS the standing, cascade-visible
  consent to the value (there is no second declaration to keep in step with
  it), and the passphrase entry is both authentication and the per-launch
  consent act. A value never arrives as a command-line argument (argv is shell
  history and the process list).
- **byre's own plaintext hygiene**: byre writes plaintext filesystem artifacts
  in exactly ONE place -- the session tmpfs at `/run/byre` (`--tmpfs`: no image
  layer, no writable layer, empties when the box stops). No plaintext host
  file, image layer, engine-visible config value, or volume content. The rows
  ride env_from_host and NOT `[env]` for exactly this reason among others: an
  `[env]` row bakes into the image through the Dockerfile, which would put
  ciphertext in every layer and force a rebuild on every re-set. Encrypted
  rows are excluded from the ordinary env_from_host `-e` export and travel
  only on the delivery channel. Transient process and pipe memory is disclosed
  separately (swap/core/hibernation residency, security-model page).

Explicitly NOT defended:

- **The agent reading or re-persisting its credentials.** It is HANDED them;
  that is the contract. Friction against a live privileged reader is
  theatre; a copy that outlives the unlock window is a real hole, and the
  tmpfs dying with the box answers it. Verifying the in-box execution
  environment would defend plaintext against the party it was given to; it
  is not built.
- **The user's own mounts and store edits** (footgun doctrine, P1). The tmpfs
  is an ADR 0052 managed path: a mount over `/run/byre` relocates delivered
  plaintext onto durable storage -- and a durable shadow can re-surface AND
  re-export the bytes on a bare `docker restart` without a fresh unlock.
  Disclosed by the shadow machinery, never gated.
- **Integrity of the config files themselves.** They are shared-custody: the
  user's editor, byre's own writers, and -- for a repo-shipped preset -- an
  agent-writable tree all reach them. The payload's key and kind stamps are
  ACCIDENT guards, never integrity mechanisms (below). Whoever can write a
  file can change what a row delivers; the preset bridge is where that
  actually bites, and it is answered at the consent gate.

## Payload binding is an accident guard, not integrity

The encrypted payload is stamped with a format version plus the config key and
kind it was set for. A mismatch after decryption fails loudly naming both
keys (`row-mismatch`). It catches a blob swapped between rows, a value
replayed from git history onto a renamed key, a transplant across files, and
honest copy-paste. It is NOT integrity: anyone holding the cleartext recipient
can mint a correctly-bound blob, and that is stated rather than fought.

## The launch flow

1. Resolve the cascade. Collect the winning `encrypted:`/`encrypted-file:`
   rows and group them by the physical file that contributed each (provenance
   the effective view already tracks). An `[env]` literal beating a credential
   row takes the key out of env_from_host entirely (ADR 0026), so no
   passphrase is spent on it -- one rule, `DeliversCredential`, spelled once and
   asked by every surface that counts credentials.
2. Print the plan line before asking for anything --
   `unlocking credentials: global config (2), layer acme (1), project config (3)` --
   so a user knows how many passphrases they are about to be asked for. Then
   prompt per contributing file, root-most first. Each entered passphrase is
   first tried against every still-locked identity, because people reuse them;
   only the files still locked are prompted for.
3. **Credentials are BLOCKING.** A declared credential is delivered or the
   launch stops: wrong passphrase (three attempts), unparseable file, broken
   identity, undecryptable blob, a row that appeared while develop waited for
   the setup lock -- each stops the launch naming the file, the row, and the
   remedy. `--credentials=ask|skip|stdin`: `ask` is the default; `skip` is the
   one deliberate way to launch without them; `stdin` reads passphrase lines,
   each tried against every still-locked identity in order and each counting
   as an attempt against the root-most file still locked, under that same
   three-attempt bound. What the unlock consented to bounds what the decrypt
   delivers: never a row beyond the set the plan line counted -- a row removed
   under the lock is not delivered, since the consent
   is an upper bound, not a promise of presence.
4. Delivery: decrypt under the setup lock, stream framed base64 over container
   stdin to the baked receiver, land on the per-session tmpfs. Never `docker
   -e`, never an image layer, volume, or writable layer. The export map rides
   the stream as a non-secret MANIFEST written before the `.done` sentinel,
   which is written LAST, so the launcher never observes a half-written tree.
   The receiver is handed KEYS, which are already env-grammar -- it restates no
   name grammar of its own.
5. **The launcher wait is bounded FAIL-CLOSED** -- ADR 0011's shape, not its
   opposite. No sentinel, a manifest line the launcher cannot honor, a value
   file it cannot read, or a bare restart with credentials scheduled, and the
   agent never runs. The host Stops the container on an inject failure and the
   launch fails. Order inside the launcher: launch gate, then the credential
   wait and export, then the firstrun hooks (children, so they inherit the
   delivered values and a login hook stands down on one; a failed-closed
   launch runs no hook at all), then the env.d loop (ADR 0028), then the
   export again so credential exports win env collisions. Env-kind exports
   are byte-exact (`read -rd ''`, never command substitution).
6. **Honesty by measurement**: the inject's stderr outcome says plain
   "delivered" only when it provably landed inside the launcher's wait (the
   epoch is captured before the goroutine spawns, so the measurement
   overestimates); past that it hedges. The launch record carries the unlock
   outcome and per-key decrypt outcomes ("scheduled", deliberately not
   "delivered": the record is immutable and written pre-start). There is NO
   live-state surface anywhere: byre does not probe the box. Status shows the
   launch-time outcome and claims nothing live.

## Resolution and scope

Resolution is the ORDINARY cascade merge -- the winning row IS the value, and
`KEY = ""` in a nearer file is the idiomatic disable. There is no
credential-specific resolution, no nearest-vault-wins, and no orphan-shadowing
state to reason about.

The `[credentials]` block is **file-local**: it belongs to the physical file
and never cascade-merges, so a project block can never decrypt a layer's rows.
That is why `Parse` deliberately drops it (a block that reached the merged
`Config` could be merged) and why reading one takes `ParseCredentialsBlock`
over a single file's raw bytes.

Credential state is the config cascade's, not the store's: worktrees share
the project config and the setup lock (ADR 0009), and the tmpfs is owned by
the container identity (ADR 0032).

## Write discipline

- `set`, `unset`, rekey and identity creation are a **compare-and-swap on the
  complete physical file** under the lock that guards THAT file -- the project's
  setup lock for a project config, the layer's own lock for a layer (which
  `byre layer new` and the `--layer` editor take too). The FILE owns the lock;
  every cooperating writer takes it. The race this closes: `set` reads
  recipient R, a concurrent identity replacement lands R2, and the R-encrypted
  blob beside R2 is permanently undecryptable though both writes "succeeded".
  The identity race is refused in BOTH directions and named as what happened.
- The expensive work happens BEFORE the lock is taken: the scrypt unwrap runs
  at the prompt, because holding the setup lock for an authentication cost
  would stall sibling worktrees. Only the cheap per-row decrypts run under it.
- Setting an inherited credential **names the physical write target before the
  value is accepted** -- "writes to layer acme (…), used by 3 projects -- this
  changes the value for every project extending it". Layer changes propagate
  live (ADR 0035), so the cross-project effect must be unmistakable. Editor
  and CLI both, from one seam.
- Removing a row removes the ciphertext. There is no undeclare-keeps-the-value
  state, deliberately. Removing the *last* row leaves the file's
  `[credentials]` block in place (ruled 2026-08-14): the identity is the
  file's, not any row's, and the next `set` reuses it under the passphrase the
  user already knows instead of minting a new one.
- `byre credentials set|unset|rekey|list`. There is no `init`: the first `set`
  mints the identity, prompting for a new passphrase. `list` reads config rows
  -- key, kind, source file (a row IS the value, so there is no set/unset
  state). `set --layer <name>` targets a layer
  file explicitly; the default target is the project config.

## Size

The per-value plaintext cap is 256 KiB -- no real credential is big, and
base64+age overhead keeps several such values comfortably inside the existing
1 MiB config read bound, so no config-infrastructure bound moves. Kind-specific
rules ride on top: an env-kind value must be NUL-free and is capped at the
existing `MaxEnvValue` (64 KiB), because an environment variable cannot carry
a NUL through the launcher export; 256 KiB is the file-kind ceiling. Enforced
at `set`, with the payload's own cap backstopping decrypt.

## The preset bridge residual (disclosed, accepted, annotated)

The repo is agent-writable and `preset apply` is the reviewed bridge into the
trusted store. If a user ships credentials through a preset (which ships the
recipient too), a hostile writer of that repo can **MINT** a chosen value;
even without the recipient it can **SWAP**, **TRANSPLANT**, or **REPLAY**
existing blobs. The gain is durable poisoning of future sessions -- a swapped
Stripe key that outlives the box -- not plaintext, since the box receives
delivered plaintext anyway.

Accepted because: never-shared credentials have no exposure at all; a foreign
identity block fails loudly at unlock; and strictly more direct legible
attacks (`run_args`, egress) already ride the same channel behind the same
gate.

**The mitigation is the consent gate, not storage.** The preset review
annotates, at ⚠ weight:

- any changed row where EITHER side is a credential scheme -- encrypted to
  encrypted (rotation or swap), encrypted to a plaintext scheme or an `[env]`
  literal, and plaintext to encrypted -- with *"credential value changed … if
  you didn't rotate this credential, reject"*. Either-side is the point:
  replacing ciphertext with plaintext must not dodge the classifier.
- a credential row that appeared or vanished, more quietly: those are
  declarations, and the grant summary already lists them.
- any change to the file's `[credentials]` block -- identity or recipient
  appearing, changing, or vanishing -- which is otherwise invisible, since
  `Parse` drops the block by design. *"this preset replaces the file's
  credentials identity -- its rows open under ITS passphrase, and values you
  set afterward would encrypt to ITS recipient; if you didn't do this,
  reject."*

Judged over both files' RAW bytes, ciphertext elided (`RenderSource`), values
never rendered. It does not gate.

Residuals the annotation does NOT close, named rather than fought: a change
absorbed BEFORE the user reaches the gate (an agent that edits the repo preset
and the applied marker together shows a clean drift state, exactly as it can
for `run_args`), and a value changed in one window and reviewed in
another by a user who no longer remembers whether they rotated it. Both are
the standing limit of a review gate, not of credentials.

## Consequences

- `filippo.io/age` joins the dependency set (P7: the crypto is owned, not
  reimplemented).
- PRINCIPLES' "not a secret manager" narrows to the rotation/IAM sense.
- The security-model page carries the at-rest claim and the residual list,
  including mint/swap/transplant/replay in those words.
- The editor is where these are authored (P0): credential rows show on the Env
  screen, the Source picker carries both kinds, the single-line Value input is masked, and saving a
  value through the form IS the `set` path -- same CAS, same file lock, same
  write-target disclosure, reached through a seam (`configui.CredentialAdmin`)
  rather than a second spelling. Rekey is an editor surface too (the Env
  screen), riding the same seam. The first credential in a file opens the
  per-file passphrase modal. Boundaries taken deliberately: the credential
  kinds appear only where a credentials verb can target the file (project
  config, layer -- not `default.config`); a damaged or reserved-key row refuses
  and names the CLI; the form's `^s` encrypts and writes the value, and the
  form says so before a value is typed; a credential row's key cannot be
  renamed in place, since the payload is stamped with the key; and a file whose
  identity is gone gets told the truth about its orphaned rows rather than a
  modal claiming it holds no credentials.
- Multiline values (2026-09-08): the Env editor's `^e` opens an unmasked
  multiline draft that writes no plaintext editor files, never loads a
  stored credential (empty keeps the stored value), and keeps the draft's
  bytes recoverable: pasted CR/CRLF convert to LF by default, because
  terminals send pasted line breaks as CR and a key without LF fails, and
  `^t` restores exactly what was pasted. The configuration reference
  carries the controls and warnings. Residuals: viewers and recorders can
  read the visible draft; unbracketed controls can act as shortcuts;
  Key-field text is visible; the decoder drops invalid UTF-8 and U+FFFD;
  the creation/rekey passphrase widgets may normalize pasted controls.

## SSH unlock key (amended 2026-12-24)

Typing a passphrase at every `byre develop` that delivers a credential
pushes people toward a short, reused one. Decided 2026-12-24: a file's
passphrase can be **produced** by an SSH agent instead. byre asks the agent
to sign one fixed request with a named Ed25519 key and turns the signature
into a long passphrase. In the owner's words: one long shared passphrase
that happens to be askable through an SSH agent. The motivating setup is
1Password's SSH agent, used locally and forwarded to a remote machine, with
a phone (whose ssh client has FIDO-only hardware-key support) still able to
get in by pasting the passphrase.

### Decisions

1. **One lock.** The identity stays wrapped under one passphrase, through
   the existing scrypt wrap. There is no second wrapping: the key is a way
   to produce the passphrase, so everything above about the passphrase
   (rekey, the three attempts, the `stdin` mode) holds unchanged, and the
   derived passphrase pasted at the ordinary prompt opens the file.
2. **Same key, same passphrase, everywhere.** Nothing per file enters the
   derivation, so one signature per launch opens every file whose
   passphrase came from that key -- what one reused typed passphrase does
   today. A file that should need its own approval uses its own key.
3. **Named per file, pasted, never picked.** Each file's `[credentials]`
   block records the public key to ask for, `unlock_key = "ssh-ed25519
   AAAA..."`: exactly two fields, no options, no comment. It is a NOTE, not
   a lock -- the passphrase it yields opens the file or does not. The user
   pastes the key; byre never offers a pick-list of the agent's keys, so a
   login key is never one keystroke from being chosen.
4. **A dedicated key, said everywhere.** byre expects an Ed25519 key made
   only for this, in no `authorized_keys`. It cannot check that, so it is
   disclosure, not a gate (P1). One sentence
   (`credentials.DedicatedKeySentence`) is printed wherever a key is chosen
   (`unlock-key set`, `set --unlock-key`, the editor's unlock page and
   first-credential modal, `unlock-key --help`).
5. **Ed25519 only.** The scheme stands on the same signature every time.
   Ed25519 signatures are deterministic (RFC 8032); `sk-*` (FIDO) keys sign
   a counter, and RSA and ECDSA signatures are not reliably repeatable.
   Other types are refused where the key is pasted, naming the rule, and
   `unlock-key set` asks for two signatures and refuses a key whose two
   differ.
6. **The passphrase on demand.** `byre credentials unlock-key show` prints
   the derived passphrase, after checking it opens the file, for saving in
   a password manager. That is the way in where there is no agent (the
   phone), and the only way in if the key is lost. Every write that locks a
   file to a key says to run it once. The editor never shows it: a secret on
   a screen that may be shared or recorded should take a deliberate command.
7. **No terminal still stops**, unless `--credentials=ssh-agent` is passed
   (agent only, terminal or not, reads nothing from stdin). The mode is
   `ssh-agent`, not `agent`, because "agent" means the AI agent everywhere
   else in byre. `stdin` and `skip` never contact the agent: with `stdin`,
   lines byre had no reason to read would stay on the stdin the box
   inherits, where the AI agent would read them.
8. **A key is offered only from files above.** When a file's first
   credential is set, a key named by a file that applies BEFORE it is
   offered: for a project config the global file and the layers and
   template it uses, for a layer the global file; the nearest wins. A key
   named only in the file itself is never offered, because a project config
   is writable from inside a `--self-edit` box and none of the files above
   are.
9. **Built into byre**, not an external age plugin (the idea is the one in
   `eszio/age-plugin-sshagent`). `golang.org/x/crypto` becomes a direct
   dependency for its `ssh` and `ssh/agent` packages.
10. **The editor shows how a file unlocks, prominently**: a standing
    `Unlock:` row at the top of the Env list and a page behind it (P0).
11. **A malformed `unlock_key` string does not make the block unreadable.**
    The block still parses and carries one diagnostic; launch prints it and
    prompts, and `unlock-key set`/`unset` repair it. A strict rule would
    stop a launch the passphrase can complete, and leave only a hand edit
    as the repair. An `unlock_key` that is not a string at all fails as any
    other malformed table does. This is permanent behaviour, not a
    compatibility window (ADR 0049).

### The derivation (a byte contract)

```
to_sign    = SSHSIG blob (OpenSSH PROTOCOL.sshsig): "SSHSIG"
               || string("byre-credentials-unlock")      # namespace
               || string("") || string("sha512")
               || string(SHA-512("byre-credentials-unlock/v1"))
signature  = agent.Sign(unlock_key, to_sign).Blob   # 64 raw Ed25519 bytes,
                                                    # verified before use
secret     = HKDF-SHA256(ikm = signature,
                         salt = "byre-credentials-unlock/v1/hkdf",
                         info = "byre-credentials-unlock/v1/passphrase" || 0x00
                                || SHA-256(wire form of unlock_key),
                         32 bytes)
passphrase = lower-case RFC 4648 base32 of secret, no padding (52 characters)
```

The agent signs an SSHSIG blob rather than a bare string because it is the
shape `ssh-keygen -Y sign` and git commit signing send, and the namespace is
OpenSSH's own domain separation: the blob can be neither an ssh login
signature nor a git one. Tested against OpenSSH's agent: byre's signature is
byte-identical to the one inside `ssh-keygen -Y sign -n
byre-credentials-unlock` output for the same message. 1Password's agent gave
identical bytes on two runs (owner's report; the forwarded case was not
separately confirmed). `TestUnlockDerivationContract` pins a fixed key to a
fixed passphrase. The constants are permanent: changing one changes every
derived passphrase, and a file locked to the old one then opens only to the
old passphrase pasted as text.

The signature IS the secret, and stock tools can make it: anyone with the
agent can run that `ssh-keygen` command against a real unlock key and hold
the bytes the passphrase comes from, and the agent's prompt for it looks the
same as byre's. Such a `.sig` file is the passphrase. byre's docs never show
the command against a real key.

### Launch

After the plan line (which marks a file that names a key: `project (3, SSH
key)`) and before any prompt, the **agent pass** runs if any contributing
file names a key; otherwise the agent is not contacted. One connection;
connecting and listing keys share a 2s deadline, and the pass as a whole
ends at 60s. It asks each distinct key named by a still-locked file at most
once, in cascade order, and tries that key's passphrase only on the files
that name it -- trying it elsewhere could only be an accident, and would
report a file as opened by a key it does not name. Agent trouble (no
`SSH_AUTH_SOCK`, a silent socket, a key the agent does not hold, a refusal,
a signature that does not verify, the time running out) is one stderr line
and the files stay locked for the prompt; a damaged identity still stops
the launch, as it does today. A verified signature that opens some files
naming the key but not another means that file's note is stale: byre warns
and names `unlock-key unset` or `unlock-key set` for it. One that opens
none says the notes are wrong or the agent no longer signs the same way,
and that the saved passphrase is the way in. An agent attempt is not one of
the three passphrase attempts. `SSH_AUTH_SOCK= byre develop` forces the
prompt for one launch. The out-of-attempts stop names `unlock-key show` for
a file that names a key (not for a template, which no verb targets).

The consented row set is recorded as for any passphrase unlock, since it is
one, and the agent work runs before the setup lock, where the scrypt unwrap
already runs. The record's `credential_unlock` keeps its two words. A new
field, `credential_methods`, lists `{file, method, key}` in cascade order --
`method` is `passphrase` or `ssh-key`, `key` the fingerprint, present only
for `ssh-key`, never a value. It is declared after the record's last scalar,
older readers skip it, and the record version does not move (ADR 0053). A
record that says `unlocked` without it was written by an older byre, and
status says the methods are not recorded rather than guessing. Status also
shows, per cascade file with a block, what the file says TODAY, in the words
`byre credentials list` uses; `status --data` carries both as
`credential_methods` and `credential_unlock_notes` (`StatusDataVersion`
4 to 5).

### Commands and the editor

`byre credentials unlock-key set <public key>` re-wraps the identity under
the derived passphrase and writes `unlock_key` in one compare-and-swap; the
identity does not change, so every value row stays byte-identical. The
current passphrase comes from, in order: the key's own passphrase (the way
back after `unset`), the key the file names now, a prompt. Replacing a key
warns that a copy of the file taken while the old key may have leaked still
opens with the old passphrase -- the identity is unchanged -- and names the
real remedy (change the credentials at their issuer, remove the rows and the
block, set them again). `unset` removes the note and leaves the passphrase;
`show` prints it; `where [<public key>]` lists every config file on the
machine that names a key -- the global file, every layer (symlinked layer
directories included), every stored project, templates -- and lists a file
it could not read rather than skipping it, because after a leak that is a
file the user must look at. `byre credentials set KEY --unlock-key <public
key>` makes the choice on a file's first credential; on a terminal the
offer of a key from above is a `[Y/n]` question. A typed `rekey` removes
`unlock_key` in the same write, because typed means byre stops asking the
agent. `set`, `unset` and `show` take `--global` / `--layer`; agent work at
the verbs has the launch's bounds, and a timeout or Ctrl-C writes nothing.
The editor reaches the same through `configui.CredentialAdmin`, held to the
drift baseline as `Set` and `Rekey` are; its agent waits run off the update
loop so `esc` cancels them, and a write that lands becomes the new baseline.
The tests that hold every config key to an editor row walk `config.Config`,
which the block is deliberately not part of, so
`TestEveryCredentialsBlockKeyHasAReachableRow` holds the block's keys.

The preset and restore reviews give `unlock_key` appearing, changing or
vanishing its own credential line, compared by the value the file holds, so
`preset apply --yes` refuses it (ADR 0063), on a block with no rows too.

### What byre claims now

- **At rest.** "The passphrase is the protection" stays true. A derived
  passphrase is far harder to guess than a typed one, and no safer than the
  private key behind it: anyone who gets ONE signature from an agent
  holding the key has the passphrase. An unencrypted key file on the same
  disk or in the same backup opens the credentials with no secret at all,
  and the file names the key to ask for.
- **One signature is the passphrase for good, for every file locked to
  that key**, on any machine, files made later included, until each is
  rekeyed. After a suspected leak: a new key, `unlock-key set` on each file
  (`unlock-key where` lists them), and for any file a copy of which may
  have been taken, the full remedy -- change the credentials at the issuer,
  remove the rows and the whole block, set them again. The block outlives
  its last row by design, so unsetting rows alone reuses the old identity.
- **Losing the key loses the values**, unless the passphrase was saved. That
  agents sign the same way every time is how they behave today, not a
  vendor promise; if one stops, the saved passphrase is the only way in.
- **`unlock-key show` output is the secret itself**, on the terminal, in
  scrollback, in whatever records the session.
- **Files are linkable**: the public key shows which files and backups share
  one passphrase.
- **A copied block.** Whoever can read one config file and write another can
  copy the first file's block and rows into the second, and one approval at
  the second's next launch delivers them into its box. Reuse of a typed
  passphrase already allowed this; one key across files makes it the
  normal case. Accepted: transplant and replay are already named residuals,
  and the preset and restore reviews flag an identity replacement at full
  weight.
- **Per-launch consent is whatever the agent demands**: an approval in
  1Password, a confirm for a key added with `ssh-add -c`, or nothing for a
  plain agent. byre does not detect which; it prints which key opened which
  file. The agent's prompt names the key, never the file or that the result
  is a lasting passphrase -- the practical reason for a dedicated key.
- **A launch with no terminal** still stops, with one more deliberate way
  through: with `--credentials=ssh-agent` and a silent agent, credentials
  are delivered with no human act.
- **Forwarded agents.** A machine the agent is forwarded to can request the
  signature; on any machine but the one running byre, that is a reason for
  the key to be dedicated.
- **The box.** byre does not pass the host's agent socket into a box. A user
  who mounts it in gives the AI agent the passphrase of every file locked to
  a key that agent holds. Disclosed, not gated (P1).
- **Self-edit plus a silent agent.** A `--self-edit` box can mint a row in
  its project's config (already accepted above); with a key on an agent that
  approves silently, that row is delivered with nothing asked. The plan line
  and the "unlocked by SSH key" line are the only signs.
- **Whoever writes a config file can name any Ed25519 key**, a login key
  included. The cost is one approval prompt for a key the user did not
  choose (none on a silent agent); the passphrase opens nothing unless the
  file also carries a block locked to that key, which is the copied block
  above. The launch line names the file that asked.
- **Launch delay.** A silent agent costs up to 2s, the pass as a whole up to
  60s, before the prompt; only Ctrl-C (which stops the launch) or
  `SSH_AUTH_SOCK=` cuts it short.
- **Outside text.** The key comment (written by whoever added the key to the
  agent) and the socket path are bounded and escaped where printed (P4). The
  comment is not stored, so `list`, status and the Env row show the
  fingerprint alone.

### Older byre

The table's decode is strict (an unknown key is an error), so a byre older
than this cannot read a block that carries `unlock_key`. Its launch (for a
file that contributes a row) and credentials verbs refuse, naming the key;
`byre credentials list` and `byre status` show the error and carry on;
`byre backup` without `--no-credentials` fails and writes no archive; and it
cannot read or restore an ARCHIVE whose config carries the field. The remedy
is upgrading. Accepted, and stated on the security-model page and in
CHANGES: a backup taken once a file names a key needs this byre or newer to
restore.

### Left out of this cut

More than one key per file; any FIDO (`sk-*`) path, since those signatures
cannot derive anything; Windows named-pipe agents (Unix socket only;
elsewhere byre says no agent is reachable and prompts); showing the
passphrase in the editor; switching every file from one key to another in
one command (`where` finds them, and each switch is seen on its own); a
keystroke that abandons the agent wait for the prompt.
