# SSH unlock key for credentials

Status: DESIGN, nothing built. Written 2026-12-24. Answers the TODO.md entry
"SSH-agent-backed project credentials" (2026-09-08). Amends ADR 0057 when it
ships; this file is deleted then. This one-lock design replaces an earlier
two-lock draft that seven reviewers read; it has NOT been reviewed itself.

Labels used below, so nothing here hides where it came from:

- **[PETE]** -- decided by Pete in conversation, 2026-12-24.
- **[CALL]** -- the designer's choice; revisable, nobody ruled on it.
- **[CODE]** -- read in the tree at 59157218.
- **[TESTED]** -- run in this box, 2026-12-24.
- **[UNVERIFIED]** -- believed, not checked. Each one names its check.

## The problem

Every `byre develop` that delivers a credential needs that config file's
passphrase, typed at a prompt or piped with `--credentials=stdin`
[CODE: `unlockCredentials`, internal/commands/credentials.go]. A passphrase
typed that often ends up short and reused. [PETE] wants to stop typing it,
and to approve the unlock from 1Password's SSH agent instead -- including
when byre runs on a remote machine reached over ssh with the agent forwarded.
The phone (an ssh client whose hardware-key support is FIDO only) must still
have a way in.

## The design in one paragraph

A config file's credentials have one lock, its passphrase, and that does not
change [PETE]. What is new is a way to PRODUCE a passphrase: byre asks an SSH
agent to sign a fixed request with one named Ed25519 key and turns the
signature into a long passphrase. Same key, same passphrase, every time. A
file that uses this records which public key to ask for. At launch byre gets
the passphrase from the agent and tries it exactly as it tries a typed one;
with no agent it prompts as today, and the user pastes the same passphrase
from a password manager. In Pete's words: one long shared passphrase that
happens to be askable through an SSH agent.

## Decisions

1. **[PETE] One lock.** The identity in a file's `[credentials]` block stays
   wrapped under one passphrase [CODE]. There is no second wrapping.
2. **[PETE] Same key, same passphrase.** Nothing per file goes into the
   derivation, so one signature per launch opens every file whose passphrase
   came from that key -- as one reused typed passphrase does today.
3. **[PETE] Per file.** Each config file names the key to ask for. Different
   files may name different keys; a file that should need its own approval
   uses its own key.
4. **[PETE] The user pastes the public key.** byre never offers a pick-list
   of the agent's keys, so a login key is never one keystroke from being
   chosen.
5. **[PETE] A dedicated key, said everywhere.** byre expects an Ed25519 key
   that exists only for this and is in no `authorized_keys`. byre cannot
   check that, so it is disclosure, not a gate (PRINCIPLES P1).
6. **[PETE] The passphrase on demand.** `byre credentials unlock-key show`
   prints the derived passphrase, for saving in a password manager. That is
   the way in where there is no agent (the phone).
7. **[PETE] No terminal still stops**, unless the new mode
   `--credentials=agent` is passed. A piped launch never contacts the agent.
8. **[PETE] The editor shows how a file unlocks, prominently**: a standing
   row on the Env screen and a page behind it.
9. **[PETE] Built into byre.** No external age plugin. The idea is the one in
   `eszio/age-plugin-sshagent` (read and run here [TESTED]: two separate
   agents holding the same key produced the same result).
10. **[PETE] Names.** Glossary term "SSH unlock key"; verbs `byre credentials
    unlock-key set|unset|show`; field `unlock_key`; the product's word stays
    "passphrase".
11. **[CALL] Ed25519 only.** The derivation needs the same signature every
    time. Ed25519 signatures are deterministic (RFC 8032). `sk-*` (FIDO) keys
    sign a counter, and RSA and ECDSA signatures are not reliably repeatable.
    Those types are refused where the key is pasted, naming the reason.

## What is stored

One new key in the file-local `[credentials]` table:

```toml
[credentials]
identity   = "<passphrase-wrapped identity, base64>"   # unchanged
recipient  = "age1..."                                  # unchanged
unlock_key = "ssh-ed25519 AAAAC3..."   # which key produces the passphrase
```

- `unlock_key` is exactly two fields, `ssh-ed25519` and the base64 key: no
  options and no comment (the OpenSSH parser would accept both). It is not
  secret, and it is a NOTE, not a lock: it tells byre which key to ask, and
  the passphrase it yields either opens the file or does not.
- **[CALL] A bad `unlock_key` does not make the block unreadable.** A value
  that is not a string, or not a two-field Ed25519 public key: the block
  still parses, with its `identity` and `recipient`, and carries one
  diagnostic string. Launch prints it and prompts; `unlock-key set` and
  `unlock-key unset` are the repair. The reason: `EncryptedRows` and
  `readCredTarget` fail on a block parse error before any unlock or repair
  runs [CODE], so a strict rule would stop a launch the passphrase can
  complete and leave only a hand edit as the repair. Everything else about
  the table stays strict. This is permanent behaviour, not a compatibility
  window (ADR 0049). The diagnostic never repeats file text raw
  (`credentials.Echo`, and byre's terminal escaping).
- The table's decode is strict today (an unknown key is an error) [CODE]. So
  a byre older than this feature refuses a file that carries `unlock_key`,
  with "unknown key", wherever it parses the block: launch for a file that
  contributes a row, the credentials verbs, review, status, the backup
  preview. `config.Parse` drops the block and `backup --no-credentials`
  removes the whole table without parsing it, so both are unaffected [CODE].
  Loud, and the remedy is upgrading; accepted.

## The derivation (a byte contract)

```
message    = "byre-credentials-unlock/v1"
to_sign    = SSHSIG blob (OpenSSH PROTOCOL.sshsig):
               "SSHSIG" || string(namespace = "byre-credentials-unlock")
                        || string("") || string("sha512")
                        || string(SHA-512(message))
signature  = agent.Sign(unlock_key, to_sign).Blob   # the 64 raw Ed25519 bytes,
             NOT the marshalled signature (83 bytes)
             -- verified against unlock_key before use
secret     = HKDF-SHA256(ikm = signature,
                         salt = "byre-credentials-unlock/v1/hkdf",
                         info = "byre-credentials-unlock/v1/passphrase" || 0x00
                                || SHA-256(ssh.PublicKey.Marshal() of
                                   unlock_key), 32 bytes)
passphrase = lower-case RFC 4648 base32 of secret, no padding  (52 characters)
```

- The passphrase is then used as any passphrase is: it goes through the
  existing scrypt wrap and unwrap [CODE: `wrapIdentity`, `unwrapIdentity`].
  byre owns only the HKDF step and the encoding; `crypto/hkdf` and
  `encoding/base32` are standard library.
- **[CALL] The agent signs an SSHSIG blob, not a bare string.** It is the
  shape `ssh-keygen -Y sign` and git commit signing send to an agent, and the
  namespace is OpenSSH's own domain separation: the blob cannot be an ssh
  login signature (those begin with a length-prefixed session id) or a git
  signature (namespace `git`).
- **[TESTED]** against OpenSSH's agent with `x/crypto` v0.53: `Sign(...).Blob`
  is 64 bytes and the marshalled signature 83; and the signature byre gets
  over this blob is byte-identical to the one inside `ssh-keygen -Y sign -n
  byre-credentials-unlock` output for the same message. So the signed blob
  has no version or algorithm field (those belong to the armored envelope
  `ssh-keygen` writes), and the `ssh-keygen` check exercises what byre sends.
- **[PETE, reported 2026-12-24]** `ssh-keygen -Y sign -n
  byre-credentials-unlock` against 1Password's agent, run twice, gives
  identical bytes. The forwarded-agent case is assumed included in that
  report; it was not separately confirmed.
- A unit test pins the contract byte-exact: a fixed SSH key gives a fixed
  passphrase. Changing any constant changes every derived passphrase, and a
  file locked to the old one then opens only to the old passphrase as text.
  So the constants are permanent once shipped.

`golang.org/x/crypto` moves from an indirect to a direct dependency (its `ssh`
and `ssh/agent` packages).

## Launch

Today: print the plan line, then ask for a passphrase per contributing file,
root-most first, trying each answer on every still-locked file [CODE:
`tryPassphrase`].

New: the agent pass. It runs after the existing no-block refusal and the plan
line and before any prompt, over the distinct `unlock_key`s named by the
contributing files, in cascade order. It uses one agent connection, closed
when the pass ends, and returns no error: every failure is one stderr line.
A file whose block carries the diagnostic has it printed once and names no
key. The plan line marks files that name a key: `project (3, SSH key)`.
[CALL]

1. `SSH_AUTH_SOCK` unset or the socket does not connect: say `byre: no SSH
   agent reachable`, end the pass. Connected but the key list fails or takes
   more than 2s: say `byre: the SSH agent at <socket> did not answer` (a
   forwarded socket gone stale looks like this), end the pass.
2. For each key: if the agent does not list it, say `byre: SSH unlock key
   SHA256:... (named by <file>) is not in your agent`, next key.
3. Print `byre: asking your SSH agent for the passphrase (key SHA256:...
   <comment>, named by <file>)` and request the signature, bounded at 60s
   [CALL]. Ctrl-C cancels the launch as at a prompt.
4. Refused or failed: one line, next key. Timed out: one line, end the pass
   (nobody is answering); the connection is closed and a late answer
   discarded. An approval prompt may be left showing on the user's side.
5. Signed but the signature does not verify against the key: the agent is at
   fault. Say so, name no repair, next key.
6. Verified: derive the passphrase and hand it to `tryPassphrase`, which
   tries it on every still-locked file. For each file it opens, print `byre:
   <file> credentials unlocked by SSH key SHA256:... (<comment>)`.
7. A file that names this key and is still locked: its passphrase is no
   longer the key's (changed by hand, or the note is wrong). Warn, naming the
   repair (`byre credentials unlock-key set` or `unset` for that file, with
   `--global` or `--layer <name>` as `config.CredentialRepair` spells it).

Each key is asked at most once per launch. An agent problem never stops a
launch in the default mode: whatever is still locked gets the prompt.

Modes:

- `--credentials=ask` (default), with a terminal: the agent pass, then
  prompts for what is left. An agent attempt is not one of the three
  passphrase attempts.
- `--credentials=ask` with no terminal: stops as today, before any agent
  contact [PETE]. Where a contributing file names a key, the message also
  names `--credentials=agent`.
- `--credentials=agent` (new) [PETE]: the agent pass only, terminal or not.
  Anything still locked afterwards stops the launch, naming the files and
  the other modes. It reads nothing from stdin.
- `--credentials=stdin`: unchanged; no agent pass. The caller chose the
  channel. (Why not try the key first: the box inherits byre's stdin when it
  starts [CODE: runner.go hands `os.Stdin` to the attach], so passphrase
  lines byre had no reason to read would be read by the AI agent in the box.)
- `--credentials=skip`: unchanged; the agent is not contacted.
- The out-of-attempts refusal says a lost passphrase makes the values
  unrecoverable [CODE: `refuseAfterAttempts`]. For a file that names a key
  it adds that `unlock-key show` re-derives the passphrase.
- To force a prompt for one launch: `SSH_AUTH_SOCK= byre develop`. [CALL]

The consented row set is recorded as for any passphrase unlock, since it IS a
passphrase unlock [CODE: `unlockedFile`], and the agent work happens before
the setup lock, where the scrypt unwrap already happens [CODE].

The launch record's `credential_unlock` keeps its two words [CODE:
`credentialUnlockLine` reads anything but `unlocked` as "launched without
credentials"]. A NEW field lists `{file, method, key}` in cascade order:
`file` is the cascade label the record's credential entries use as their
source; method is `passphrase` or `ssh-key`; `key` is the fingerprint,
present only for `ssh-key`. Never a value. It is declared after the record's
scalars, as the record's own comment requires [CODE]. Older readers skip
unknown fields, so the record version does not move [CODE:
`readLaunchRecord`]. `byre status` renders it as its own launch-time list,
straight from the record, because the credential groups status shows come
from the CURRENT cascade [CODE: status.go reads them with `EncryptedRows`].
Separately, status shows how each file with a block unlocks today, in the
words `byre credentials list` uses. `byre status --data` gains both lists
and `StatusDataVersion` moves from 4 [CODE], with a CHANGES note.

## Commands

All three take `--global` or `--layer <name>`, as the other credentials verbs
do; the default target is the project config. Agent bounds are the launch's
(2s to list, 60s per signature); a timeout or Ctrl-C writes nothing.

**`byre credentials unlock-key set <public key>`** -- make this file's
passphrase the one the key produces.

1. Refuse a file with no `[credentials]` block, naming `byre credentials set
   KEY --unlock-key <public key>` (below).
2. Print the dedicated-key sentence and, for a layer or the global file, a
   disclosure written for this command: it changes how the whole file opens,
   for every project the file reaches. (The existing disclosures speak of
   changing a value [CODE: `globalWriteDisclosure`, `layerWriteDisclosure`].)
3. Check the pasted key: two-field Ed25519, held by the agent. Show its
   fingerprint and the agent's comment. Request the signature TWICE and
   compare; different bytes refuse the key as not repeatable. Verify. Derive.
4. Get the file's CURRENT passphrase [CALL]: if the file already names a key
   the agent holds, derive it from that; otherwise prompt (so a terminal is
   needed only then).
5. One compare-and-swap through the existing rekey path
   (`writeCredentialRekey`, `writeCredTarget`) [CODE]: re-wrap the identity
   under the derived passphrase and write `unlock_key`, together. The
   identity does not change, so every value row stays byte-identical. All
   agent and scrypt work happens before the file's lock is taken.
6. Print one line saying to run `unlock-key show` once and save its output
   in a password manager, because without it there is no way in where there
   is no agent (pasting the SSH key at a prompt does nothing). The passphrase
   is never printed unasked.
7. When this replaced a different key, also say: if the old key may have
   leaked together with a copy of this file, changing the key is not enough
   -- the identity is unchanged, so the old copy still opens with the old
   passphrase and decrypts values added later. The remedy is the existing
   one: change the credentials at their issuer, remove the rows and the
   `[credentials]` block, and set them again.

**`byre credentials set KEY --unlock-key <public key>`** -- the same choice
on a file's FIRST credential, where byre would otherwise ask for a new
passphrase: steps 2 and 3, then the identity is minted under the derived
passphrase with `unlock_key` in the same write. On a file that already has a
block the flag is refused, naming `unlock-key set`. Without the flag, if
another file in the cascade names a key, the new-passphrase prompt is
preceded by one line offering the flag with that key. [CALL]

**`byre credentials unlock-key unset`** -- remove the note. The passphrase
is unchanged and still opens the file when pasted; byre says so, and names
`rekey` for changing it. Asks for nothing. Also the repair for a malformed
`unlock_key`. On a file with no `unlock_key`, or no block, it says so, writes
nothing and exits 0. [CALL]

**`byre credentials unlock-key show`** -- ask the agent, derive, print the
passphrase alone on stdout. If it does not open the file, say so on stderr.

**`byre credentials rekey`** [CALL] -- gains two behaviours on a file that
names a key: the current passphrase comes from the agent when it can, and
changing to a typed passphrase removes `unlock_key` in the same write, since
the key no longer produces the file's passphrase.

**`byre credentials list`** adds one stderr line per cascade file that has a
block, contributing a row or not: `unlock: passphrase`, `unlock: passphrase
from SSH key SHA256:...`, or the diagnostic. The rows on stdout are
unchanged, and the lines print even when the rows cannot be resolved (the
command returns early today in that case [CODE]). [CALL]

## Interactions with what exists

- **Backup.** `--no-credentials` removes the whole table [CODE:
  `StripCredentials`], so `unlock_key` goes with it. A normal backup carries
  it byte for byte; a restorer opens the file with the key or the passphrase.
- **Preset review** (`credentialBlockLine`, internal/commands/review.go)
  compares `identity` and `recipient` today [CODE]. `unlock_key` appearing,
  changing or vanishing is one more credential review line, compared by the
  value the file holds (the parsed block carries it; review does not decode
  the table a second time). It trips the `preset apply --yes` refusal (ADR
  0063), on a block with no rows too, and that is intended. A malformed
  value that is the same on both sides is not a change and gives no line
  [CALL]. The restore review shares the line. A whole block copied from
  another file is an identity replacement and gets that louder existing
  line.
- **Outside text.** The key comment comes from whoever added the key to the
  agent. Every printer bounds it and passes it through byre's terminal
  escaping (P4). Comments are not stored, so `list`, status and the Env row
  show the fingerprint alone.

## The editor

Through the existing `configui.CredentialAdmin` seam, which gains the read of
`unlock_key`, a check of a pasted key against the agent, and the writes; the
writes are held to the editor's drift baseline exactly as `Set` and `Rekey`
are [CODE].

- **A standing row at the top of the Env list**, whenever the file has a
  block: `Unlock: passphrase`, `Unlock: passphrase from SSH key SHA256:...`,
  or the diagnostic.
- **Enter opens the unlock page**: set or replace the key by pasting the
  public key, remove it, change the passphrase (today's rekey modal). It
  carries the dedicated-key sentence above the paste field and the
  cross-project disclosure for a layer or the global file. **`r`** on the Env
  list opens this page (it opens the rekey modal today).
- **The first-credential passphrase modal** gains the choice: type a
  passphrase, or paste an SSH public key. Where another file in the cascade
  names a key, the field is pre-filled with it.
- **Agent work runs off the update loop**, as commands whose results come
  back as messages, with a cancel the page owns: the existing seam is called
  synchronously from the update handler [CODE], which would leave `esc`
  unread for up to a minute. The page shows "waiting for your SSH agent to
  approve". `esc` or a timeout during the signatures closes the connection
  and writes nothing; a late answer is discarded. Once the signatures are in,
  the write cannot be cancelled. A write that succeeds becomes the editor's
  new baseline, as rekey's does [CODE: `writeRekey`]; a refused one leaves
  the baseline alone.
- **[CALL] The passphrase is not shown in the editor.** The page names
  `byre credentials unlock-key show`. A secret on a screen that may be shared
  or recorded should take a deliberate command.
- No agent reachable: the page says so; typed-passphrase actions still work.

Wording and layout are settled against the real screen when built. Each of
the three editors (project, layer, global) shows its own file.

## What byre claims (ADR 0057 amendment)

- **At rest.** "The passphrase is the protection" stays true, and a derived
  passphrase is far stronger than a typed one. What is new: the passphrase
  can be had by anyone who can get ONE signature from an agent holding the
  key. So the claim is no stronger than how the private key is kept -- an
  unencrypted key file on the same disk or in the same backup opens the
  credentials with no secret at all -- and the file names the key to ask, so
  disk access plus one agent request is enough, with no launch involved.
- **One signature is the passphrase for good, for every file.** Whoever
  obtains it once can open every file whose passphrase came from that key,
  on any machine, including files made later, until each is rekeyed to
  another key. After a suspected leak: make a new key and `unlock-key set`
  each file to it; and for any file a copy of which may have been taken,
  the existing remedy -- change the credentials at whoever issued them, take
  the rows out, delete the whole `[credentials]` block, and set the values
  again, which mints a new identity. The block outlives its last row by
  design [CODE, ADR 0057], so unsetting rows alone reuses the old identity.
- **A copied block.** Someone who can read one config file and write another
  can copy the first file's block and encrypted rows into the second. One
  approval at the second's next launch delivers the first file's credentials
  into the second's box. This already works today wherever one typed
  passphrase is reused across files, which byre accommodates [CODE:
  `tryPassphrase`]; one key across files makes that the normal case.
  Accepted [PETE]: ADR 0057 already names transplant and replay as
  residuals, and the preset and restore reviews flag the identity
  replacement at full weight. A test pins that the review line fires.
- **Per-launch consent.** Today typing the passphrase is the consent act.
  With a key it is whatever the agent demands: an approval in 1Password, a
  confirm for a key added with `ssh-add -c`, or nothing for a plain agent.
  byre does not detect which; it prints which key opened which file. The
  agent's own prompt cannot say what the signature is for -- it names the
  key, never the file or that the result is a lasting passphrase -- which is
  the practical reason for a dedicated key: a prompt for it can only mean
  this.
- **A launch with no terminal** still stops (ADR 0057, 2026-12-20), with one
  more deliberate way through, `--credentials=agent`. With that flag and a
  silent agent, credentials are delivered with no human act.
- **Forwarded agents.** A machine the agent is forwarded to can request the
  signature. On the machine running byre that is the point; on any other it
  is a reason for the key to be dedicated.
- **The box.** byre does not pass the host's agent socket into a box [CODE:
  no `SSH_AUTH_SOCK` handling anywhere]. A user who mounts it in gives the AI
  agent the passphrase of every file locked to a key that agent holds.
  Disclosed on the security page; not gated (P1).
- **Self-edit plus a silent agent.** A box with `--self-edit` can write its
  project's config, and ADR 0057 accepts that it can mint a row. With a key
  on an agent that approves silently, that row is delivered with nothing
  asked; the plan line and the "unlocked by SSH key" line are the only signs.
- **A footnote [PETE].** Whoever writes a config file can put any Ed25519
  key in `unlock_key`, the user's login key included. The cost is one
  approval prompt for a key the user did not choose; the passphrase it
  yields opens nothing, and nothing leaves byre. The launch line names the
  file that asked.
- **Launch delay.** An agent that connects and does not answer costs up to
  2s, and an unanswered approval up to 60s, before the prompt appears.
- **Not defended, unchanged:** the AI agent reading the credentials it is
  handed, the user's own mounts, integrity of the config files.

## The dedicated-key sentence

One exported const, printed wherever a key is chosen: `unlock-key set`, `set
--unlock-key`, the editor's unlock page and first-credential modal, and
`unlock-key --help`. The security page and the configuration reference state
it in their own prose. Draft:

"Use an SSH key made only for this: in no authorized_keys, and kept in a
password manager or passphrase-protected. One signature from it yields this
passphrase for good, so an approval for this key should never be routine."

## Not in this cut

- More than one key per file.
- Any FIDO (`sk-*`) path. Those signatures cannot derive anything.
- Windows named-pipe agents. Unix socket only; elsewhere byre says no agent
  is reachable and prompts.
- Showing the passphrase inside the editor.

## Tests

- Unit, with an in-process agent (`agent.NewKeyring`): the byte contract;
  `unlock-key set` then a launch; each launch step 1-7 by its identifying
  fragment; refusal of `sk-*`, RSA, ECDSA and commented or optioned keys,
  naming the rule; an agent that returns different signatures refused at
  set; a malformed `unlock_key` gives the diagnostic, never a parse error,
  and the file still launches by prompt.
- One signature per distinct key per launch, with two files naming one key
  and a third naming another; a refused key is not asked again.
- A fake agent that never answers, with the bounds shortened through a test
  seam: the 2s and 60s bounds at launch (a timeout ends the pass) and at
  `unlock-key set`; a cancel followed by a late answer writes nothing.
- Modes: `ask` with no terminal makes no agent contact and names `agent`;
  `agent` with everything opened launches with no terminal; `agent` with a
  file still locked stops; `stdin` and `skip` never contact the agent.
- `unlock-key set` leaves every value row byte-identical and writes
  `unlock_key` in the same write; replacing a key takes the current
  passphrase from the old key; `set KEY --unlock-key` on a file with no
  block; the flag refused on a file with one.
- `rekey` to a typed passphrase removes `unlock_key`; `unlock-key unset`
  leaves the passphrase working; a stale `unlock_key` warns and prompts.
- `unlock-key show` prints exactly the passphrase the launch derives.
- The launch record with files opened by different methods, and an old
  record without the field; `status --data` at its new version.
- Preset review: `unlock_key` appearing, changing, vanishing; a block with no
  rows; `--yes` refused; a whole copied block shows the identity
  replacement.
- A key comment carrying an escape sequence, on each printer.
- The editor: `esc` during the signatures writes nothing; a write in flight
  re-baselines. TUI: the Env row in each state, the unlock page, the
  first-credential choice.
- Gated (`BYRE_DOCKER_TESTS=1`): `--credentials=agent` with no terminal and a
  real `ssh-agent` delivers a credential into the box.
- Field checks before release, none of which this box can run: the forwarded
  1Password case confirmed on its own; what 1Password's prompt says and
  whether it repeats per request [UNVERIFIED]; whether it lists keys while
  locked [UNVERIFIED]; `ssh-add -c`; a forwarded socket gone stale in tmux.

## Docs when it ships

ADR 0057 amendment and its index arms; ADR 0063's index line (its refusal
list gains the `unlock_key` line); ADR 0053's description of the record and
its contract test; ADR 0059 and its index line (a restorer may open a
backup's credentials with the key); a note that the editor-coverage check
walks `config.Config` and so does not see `[credentials]` keys; GLOSSARY
("SSH unlock key", and the `[credentials]` block definition); security-model
page; configuration reference; a how-do-i page; the commands page pin;
QA-PLAYBOOK journey; CHANGES.md; remove the TODO.md entry.

## Build order

0. Done: the 1Password check (reported by Pete, above).
1. `internal/credentials`: the derivation and the byte-contract test.
2. `internal/config`: `unlock_key` in the block, with the carried
   diagnostic.
3. `unlock-key set|unset|show`, `set --unlock-key`, the `rekey` changes, the
   `list` lines, the preset review line.
4. Launch: the agent pass, `--credentials=agent`, the launch record field,
   status.
5. Editor: the seam methods, the Env row, the unlock page, the
   first-credential choice.
6. Docs sweep.
