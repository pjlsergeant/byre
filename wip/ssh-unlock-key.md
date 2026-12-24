# SSH unlock key for credentials

Status: DESIGN, nothing built. Written 2026-12-24. Answers the TODO.md entry
"SSH-agent-backed project credentials" (2026-09-08). Amends ADR 0057 when it
ships; this file is deleted then.

Labels used below, so nothing here hides where it came from:

- **[PETE]** -- decided by Pete in conversation, 2026-12-24.
- **[CALL]** -- the designer's choice; revisable, nobody ruled on it.
- **[CODE]** -- read in the tree at 59157218.
- **[TESTED]** -- run in this box, 2026-12-24.
- **[UNVERIFIED]** -- believed, not checked. Each one names its check.

## The problem

Every `byre develop` that delivers a credential needs that config file's
passphrase, typed at a prompt or piped with `--credentials=stdin`
[CODE: `unlockCredentials`, internal/commands/credentials.go]. A
passphrase typed that often ends up short and reused. [PETE] wants to stop
typing it, and to approve the unlock from 1Password's SSH agent instead --
including when byre runs on a remote machine reached over ssh with the agent
forwarded. The phone (an ssh client whose hardware-key support is FIDO only)
must still have a way in.

## The design in one paragraph

A config file's credentials already have ONE decryption key, the age identity
in its `[credentials]` block, stored wrapped under the passphrase [CODE]. This
adds a second, optional wrapping of that same identity: wrapped to a key
derived from a signature that an SSH agent makes with one named Ed25519 key.
At launch byre tries the agent first and falls back to the passphrase. The
passphrase stays, becomes a long random one kept in a password manager, and is
the phone's way in. Values, recipient, rows, rekey and the cascade are
untouched.

## Decisions

1. **[PETE] Built into byre.** No external age plugin. The derivation below is
   the same trick as `eszio/age-plugin-sshagent` (read and run here [TESTED]:
   two separate agents holding the same key opened the same file), but byre
   does not use that binary or its format.
2. **[PETE] The passphrase lock stays.** The SSH unlock key is an addition,
   never a replacement. A file can have a passphrase alone, or a passphrase
   plus one SSH unlock key. There is no file with an SSH unlock key alone.
3. **[PETE] A dedicated key, said everywhere.** byre expects the SSH unlock
   key to be an Ed25519 key that exists only for this and is in no
   `authorized_keys`. byre cannot check that, so it is disclosure, not a gate
   (PRINCIPLES P1). The sentence is one exported const, printed in the three
   places of "Surfaces" below.
4. **[PETE] The editor shows how a file unlocks, prominently.** A standing row
   on the Env screen and a page behind it (below). The footer-only `r rekey`
   hint is not enough once there are two locks.
5. **[CALL] One SSH unlock key per file.** Several keys would need an array
   of tables in a block that is flat today. The second way in is the
   passphrase. Revisit only if someone has two agents with different keys and
   no shared one.
6. **[CALL] Ed25519 only.** The derivation needs the same signature every
   time. Ed25519 signatures are deterministic (RFC 8032). `sk-*` (FIDO) keys
   sign a counter, and RSA and ECDSA signatures are not reliably repeatable
   across agents. Those types are refused at setup, naming the reason.
7. **[CALL] The verb is `byre credentials unlock-key set|unset`.** The
   glossary term is "SSH unlock key". Both names are open to Pete.

## What is stored

Three new keys in the file-local `[credentials]` table, all present or all
absent:

```toml
[credentials]
identity       = "<passphrase-wrapped identity, base64>"   # unchanged
recipient      = "age1..."                                  # unchanged
unlock_key     = "ssh-ed25519 AAAAC3..."   # the SSH public key, no comment
unlock_salt    = "<32 random bytes, base64>"
unlock_wrapped = "<the same identity, age-encrypted to the derived key, base64>"
```

- `unlock_key` is exactly two fields, `ssh-ed25519` and the base64 key: no
  options and no comment (the OpenSSH parser would accept both). Anything
  else is the diagnostic below.
- `ParseCredentialsBlock` learns the three keys. The diagnostic never
  repeats file text raw: anything quoted from the file goes through
  `credentials.Echo` and byre's terminal escaping. **[CALL] A bad SSH lock
  does not make the block unreadable.** A partial set, an `unlock_key` that
  is not an `ssh-ed25519` public key, a salt that is not 32 bytes, or
  `unlock_wrapped` that is not base64, or any of the three holding something
  other than a string: the block still parses, with its
  `identity` and `recipient`, and carries one diagnostic string naming the
  first thing wrong with the SSH lock, plus the three values as the file
  holds them (so review can compare them, below). Launch prints the
  diagnostic and uses the passphrase; `unlock-key set` and `unlock-key
  unset` replace or remove the fields, and are the only repair. This is
  permanent behaviour, not a compatibility window (ADR 0049). The
  reason: `EncryptedRows` and `readCredTarget` fail on a block parse error
  before any unlock or repair runs [CODE], so a strict rule here would stop a
  launch the passphrase can complete and would leave only a hand edit as the
  repair. Everything else about the table stays strict: a key that is none of
  the five, a bad `identity` or `recipient`, and invalid TOML are still
  errors.
- Every surface that would state the SSH lock shows the diagnostic in its
  place when the block carries one: `byre credentials list`, `byre status`,
  the editor's Env row and unlock page. None of them claims a working SSH
  key for a damaged lock (a malformed `unlock_key` has no fingerprint to show
  anyway). The verbs that write the file (`set`, `unset`, `rekey`, and the
  editor's credential writes) say once that the file's SSH unlock key is
  damaged and name `unlock-key unset`; they still do their own work.
- The table's decode is strict today (an unknown key is an error) [CODE]. So a
  byre older than this feature refuses a file that carries an SSH unlock key,
  with "unknown key", wherever it parses the block: launch for a file that
  contributes a row, the credentials verbs, review, status, the backup
  preview. `config.Parse` drops the block and `backup --no-credentials`
  removes the whole table without parsing it, so both are unaffected [CODE].
  That is loud and its remedy is upgrading; accepted.
- The public key is stored whole, not as a fingerprint, so the signature can
  be verified against the file and not against whatever the agent lists.
  Surfaces show its `SHA256:` fingerprint plus the comment the agent reports.
- None of the three is secret. Disk access learns which SSH key unlocks the
  file, as it already learns the recipient.

## The derivation (a byte contract)

```
message   = "byre-credentials-unlock/v1" || 0x00 || unlock_salt
to_sign   = SSHSIG blob (OpenSSH PROTOCOL.sshsig):
              "SSHSIG" || string(namespace = "byre-credentials-unlock")
                       || string("") || string("sha512")
                       || string(SHA-512(message))
signature = agent.Sign(unlock_key, to_sign).Blob   # the 64 raw Ed25519 bytes,
            NOT the marshalled signature (which wraps them as
            string("ssh-ed25519") || string(sig), 83 bytes)
            -- verified against unlock_key before use
secret    = HKDF-SHA256(ikm = signature, salt = unlock_salt,
                        info = "byre-credentials-unlock/v1/x25519" || 0x00
                               || SHA-256(ssh.PublicKey.Marshal() of
                                  unlock_key), 32 bytes)
derived   = age.ParseX25519Identity(upper(bech32("AGE-SECRET-KEY-", secret)))
            -- age has no constructor from 32 raw bytes, and its bech32
            encoder is internal; byre carries its own encoder (about 40
            lines; BIP-173 bech32, not bech32m), pinned by the byte-contract
            test. The upper-casing is required: age rejects a lower-case
            identity string
unlock_wrapped = age.Encrypt(identity string, to derived.Recipient())
```

- **[CALL] The agent signs an SSHSIG blob, not a bare string.** It is the
  shape `ssh-keygen -Y sign` and git commit signing send to an agent, so an
  agent that inspects what it signs has seen it before, and the namespace
  field is OpenSSH's own domain separation: the blob cannot be an ssh login
  signature (those begin with a length-prefixed session id) or a git
  signature (namespace `git`).
- **[TESTED] the two byte-level facts above**, against OpenSSH's agent with
  `x/crypto` v0.53: `Sign(...).Blob` is 64 bytes and the marshalled signature
  83; and the signature byre gets over this blob is byte-identical to the one
  inside `ssh-keygen -Y sign -n byre-credentials-unlock` output for the same
  message. So the signed blob has no version or algorithm field (those belong
  to the armored envelope `ssh-keygen` writes around the signature), and the
  `ssh-keygen` check below exercises exactly what byre will send. One
  reviewer claimed otherwise on both points; this is why they are recorded.
- **[UNVERIFIED] that 1Password's agent signs this and returns the same bytes
  each time.** Check, on a machine with 1Password, before any code:
  `echo x > m; ssh-keygen -Y sign -n byre-credentials-unlock -f key.pub m`
  twice, then compare the two `m.sig` files. Same check through a forwarded
  agent. If it fails, this design does not work for its main user and stops
  here.
- The salt is per file and random, so two files locked to the same SSH key
  have unrelated derived keys.
- Wrapping to an age X25519 recipient keeps the encryption inside
  `filippo.io/age` (P7). What byre owns is the HKDF step that turns a
  signature into a key, and the bech32 encoding that hands that key to age.
- A unit test pins this byte-exact: a fixed SSH key, salt and identity give a
  fixed `derived` recipient. Changing any constant breaks every stored SSH
  lock. It does not lose data: the passphrase still opens the file and the
  lock can be set again.

`golang.org/x/crypto` moves from an indirect to a direct dependency (its `ssh`
and `ssh/agent` packages; HKDF is the standard library's `crypto/hkdf`).

## Launch

Today: print the plan line, then ask for a passphrase per contributing file,
root-most first, trying each answer on every still-locked file [CODE].

New: the SSH pass. It runs once, after the existing no-block refusal and the
plan line, and before any passphrase is asked for. It uses one agent
connection, closed when the pass ends. It returns no error: every failure
below is one stderr line and a file left locked. The plan line marks the
files that have a lock, `project (3, SSH key)`, since it no longer counts
passphrase prompts. [CALL]

A file whose block carries the diagnostic is treated as having no SSH unlock
key: its diagnostic is printed, once, after the plan line, and it takes no
further part in the pass.

For each contributing file with a usable SSH unlock key, root-most first:

1. If `SSH_AUTH_SOCK` is unset or the socket does not connect: skip every
   file's SSH unlock, say once `byre: no SSH agent reachable -- using
   passphrases`, continue. If it connects but the key list fails or takes
   more than 2s: the same, saying `byre: the SSH agent at <socket> did not
   answer -- using passphrases` (a forwarded socket gone stale looks like
   this, and "no agent" would send the user after the wrong thing).
   A process with no terminal still reaches a reachable agent.
2. If the agent does not list the file's `unlock_key`: say
   `byre: <file>: SSH unlock key SHA256:... is not in your agent`, continue.
3. Otherwise print `byre: asking your SSH agent to unlock <file> credentials
   (key SHA256:... <comment>, named by <file path>)` and request the
   signature. The path is there because whoever writes that file chooses
   which key is asked for. The wait is for a
   person (an approval prompt, possibly on another machine), so it is bounded
   at 60s per signature request [CALL] and Ctrl-C cancels the launch as it
   does at the passphrase prompt. With no terminal the bound is 5s [CALL]:
   nobody is there to approve, a silent agent answers at once, and a launch
   that used to stop immediately must not sit for a minute first.
4. Refused or failed: say so in one line, continue, and do not ask for that
   key again in this launch -- the other files locked to it go to the
   passphrase. Timed out: say so, and skip the SSH unlock for every remaining
   file -- nobody is answering, and three files must not mean three minutes
   [CALL]. The connection is closed and a late answer is discarded; an
   approval prompt may be left showing on the user's side, which is harmless.
5. Signed and verified: verify the signature against `unlock_key`, derive, decrypt
   `unlock_wrapped`, parse the identity, and check its recipient equals the
   block's `recipient`. All good: the file is unlocked, and byre prints
   `byre: <file> credentials unlocked by SSH key SHA256:... (<comment>)`.
6. Signed, but the signature does not verify against `unlock_key`: the
   agent is at fault, not the file. Say that, name no repair, continue.
7. Signature good but another check in 5 fails: the stored lock is stale or
   damaged, or the agent's signatures are not repeatable. Warn, naming the
   repair (`byre credentials unlock-key set` for that file, with `--global`
   or `--layer <name>` as `config.CredentialRepair` spells it), continue.

"Continue" always means: that file is still locked and gets the passphrase
prompt. An SSH unlock problem never stops a launch by itself; only the
existing passphrase rules do. The recipient check in step 5 matters because
without it a lock left over from a replaced identity would open the wrong
identity, every row would then fail as undecryptable, and the launch would
stop where the passphrase would have worked.

Modes:

- `--credentials=ask` (default): the SSH pass runs; if it leaves nothing
  locked, `unlockCredentials` returns there. Otherwise
  prompts for what is left. The no-terminal check applies only when a file is
  still locked, so a launch with no terminal whose files all opened by SSH
  key now proceeds; otherwise it stops with today's no-terminal message,
  counting the rows still locked. [CALL]
- `--credentials=stdin`: unchanged; there is no SSH pass. The caller chose
  the channel. (Why not try the key first: the box inherits byre's stdin
  when it starts [CODE: runner.go hands `os.Stdin` to the attach], so if a
  key opened the file, the passphrase lines byre then had no reason to read
  would be read by the AI agent in the box.)
- `--credentials=skip`: unchanged; the agent is not contacted.
- An SSH unlock attempt is not one of the three passphrase attempts.
- The out-of-attempts refusal says the values "cannot be recovered" if the
  passphrase is lost [CODE: `refuseAfterAttempts`]. For a file with an SSH
  unlock key that is untrue: the key still opens it at launch. The message
  says so for such a file, and says that nothing in this version sets a new
  passphrase from the key.
- To force the passphrase for one launch: `SSH_AUTH_SOCK= byre develop`. No
  new flag. [CALL]

The consented row set is recorded for an SSH unlock exactly as for a
passphrase unlock (the keys the plan line counted) [CODE: `unlockedFile`].
The agent work happens before the setup lock, where the scrypt unwrap already
happens [CODE].

The launch record's `credential_unlock` keeps its two words (`unlocked`, or
the skip outcome) [CODE: `credentialUnlockLine` reads anything but `unlocked`
as "launched without credentials"]. How each file was opened goes in a NEW
field: a list of `{file, method, key}` in cascade order. `file` is the
cascade label the record's credential entries already use as their source;
method is `passphrase` or `ssh-key`; `key` is the SSH key's fingerprint as
captured at unlock, present only for `ssh-key`. Never a value. A record
without the field (an older launch) shows no method. `byre status` and its
JSON render this as its own launch-time list, straight from the record: the
credential groups status already shows come from the CURRENT cascade [CODE:
status.go reads them with `EncryptedRows`; `applyLaunchRecord` leaves them
alone], and a method attached to those would be lost when a
file stops contributing, or pinned on rows that changed since. Nothing here
is rebuilt from the current config. Separately, status shows how each file
with a block unlocks TODAY, from the current config, in the same words as
`byre credentials list`.
Unknown fields are skipped by older readers, so the record version does not
move [CODE: `readLaunchRecord` decodes leniently]. The record's own comment
requires scalars before tables [CODE], so the new list is declared after
them. `byre status --data` is a separately versioned document whose version
moves when its shape changes [CODE: `StatusDataVersion`]; it gains both
lists and its version moves, with a CHANGES note.

Files locked to the same SSH key still need one signature each, because the
salts differ. With an agent that approves per request that is one approval
per file; 1Password's approve-for-session setting collapses them.
[UNVERIFIED: 1Password's exact prompt behaviour for repeated requests.]

## Managing the lock

`byre credentials unlock-key set [--key <selector>] [--global | --layer <name>]`

Needs a terminal, as `rekey` does. Agent listing is bounded at 2s and each
signature request at 60s, as at launch; a timeout or Ctrl-C writes nothing.

1. Refuse if the file has no `[credentials]` block ("nothing to unlock yet --
   set a credential first").
2. Print the dedicated-key sentence and, for a layer or the global file, a
   disclosure written for this command: it changes how the whole file opens,
   for every project the file reaches. The existing disclosures speak of
   changing a value, and the global one says every launch will ask for the
   passphrase [CODE: `globalWriteDisclosure`, `layerWriteDisclosure`]; that
   sentence is reworded where it is no longer true.
3. Ask for the file's passphrase and unwrap the identity. (This is the proof
   that the person adding a lock can already open the file.)
4. List the agent's `ssh-ed25519` keys. With `--key`: it must match exactly
   one of them by fingerprint or comment substring, even when the agent holds
   only one; no match or several is an error listing the candidates. Without
   `--key`: one eligible key is used, several are listed and the command
   stops. No eligible key: stop, saying which key types were seen and why
   they do not qualify.
5. New random salt. Request the signature TWICE and compare; different bytes
   refuse the key as not repeatable. Verify, derive, wrap.
6. Compare-and-swap the three keys into the file under the lock that owns
   that file, through `writeCredTarget` as rekey does [CODE]. The passphrase
   work and both signatures happen before the lock is taken. It writes all
   three keys, so it is also the repair for a damaged lock.

Setting over an existing SSH unlock key replaces it.

`byre credentials unlock-key unset [--global | --layer <name>]` removes
whichever of the three keys are present, so it also repairs a damaged lock.
It asks for nothing: removing a way in needs no secret, as `unset` of a row
needs none. On a file with none of the three, or with no `[credentials]`
block at all, it says so, writes nothing and exits 0. [CALL]

`byre credentials list` adds one line for each cascade file that has a
`[credentials]` block, whether or not it contributes a winning row:
`unlock: passphrase` or `unlock: passphrase, SSH key SHA256:...`. These go to
stderr, with the command's other notes; the rows on stdout are unchanged.
They are printed even when the rows cannot be resolved (the command returns
early today in that case [CODE]). [CALL]

Interactions with what exists:

- **Passphrase rekey** leaves the SSH lock valid, because the identity does
  not change. `setCredentialsBlock` writes `identity` and `recipient` and
  leaves other keys in the table alone [CODE]; a test pins that.
- **Minting an identity** happens only where a file has no block [CODE], so
  byre never writes a new identity beside an old SSH lock. A hand edit can;
  launch step 7 covers it.
- **The first credential in a file** asks for a passphrase only, as today.
  The SSH unlock key is added afterwards. [CALL]
- **`byre backup --no-credentials`** strips credentials from the stored
  config by removing the whole table [CODE: `StripCredentials`], so the three
  new keys go with it. A normal backup carries them byte for byte, and they are useless
  without the SSH key.
- **Preset review** (`credentialBlockLine`, internal/commands/review.go)
  compares `identity` and `recipient` today [CODE]. It gains a line when an
  SSH unlock key appears, changes or vanishes. All three fields are
  compared, so a changed salt or wrapping under the same public key shows
  too; no ciphertext is displayed. The line is a credential review line: it
  trips the `preset apply --yes` refusal (ADR 0063), including on a file with
  a block and no rows, and that is intended. It is worded more quietly than
  an identity replacement, because a writer who cannot already open the file
  cannot make a NEW working lock for it (wrapping needs the identity). What
  such a writer can do is copy another file's whole block, which is an
  identity replacement and gets that louder existing line; see "A copied
  block" under the claims. The restore review shares the line. Because a damaged SSH
  lock no longer fails the block parse, review loses the warning a parse
  error gives it today [CODE: `credentialReviewLines`]. So the three fields
  are compared by the values the file holds, which the parsed block carries
  for this purpose (review does not decode the table a second time), and not
  by what they decode to; quoting and spacing are not part of a value: any
  difference is a credential review line, carrying the incoming side's
  diagnostic when it has one, and two different damaged values with the same
  diagnostic still show as a change. Damage that is the same on both sides is
  not a change and produces no line [CALL]; otherwise `--yes` would refuse
  for ever over old damage.

## The editor

Reached through the existing `configui.CredentialAdmin` seam, which gains the
lock's read, the list of eligible keys in the agent, and the two writes; the
writes are held to the editor's drift baseline exactly as `Set` and `Rekey`
are [CODE].

- **A standing row at the top of the Env list**, present whenever the file
  has a `[credentials]` block: `Unlock: passphrase` or
  `Unlock: passphrase + SSH key SHA256:...`.
- **Enter opens the unlock page** for this file: one entry per lock.
  Passphrase: change it (today's rekey modal). SSH unlock key: add, replace,
  remove. The page carries the dedicated-key sentence above the key picker,
  and the cross-project disclosure for a layer or the global file.
- **Adding** asks for the passphrase, then lists the agent's Ed25519 keys to
  pick from, then shows "waiting for your SSH agent to approve" with `esc` to
  cancel while the two signatures are made. The key listing and the
  signatures run as commands off the update loop, with a cancel the page
  owns; their results come back as messages (the existing credential seam is called synchronously from the
  update handler [CODE], which would leave `esc` unread during the wait).
  `esc` or a timeout during the signatures closes the connection and writes
  nothing; an answer that arrives afterwards is discarded. Once the second
  signature has returned, the write cannot be cancelled. A write that
  succeeds always becomes the editor's new baseline, as rekey's does [CODE:
  `writeRekey`]: discarding one that landed would make the next save report
  the editor's own change as someone else's. A refused write leaves the
  baseline alone.
- **`r`** on the Env list opens the same page (it opens the rekey modal
  today).
- No agent, or no Ed25519 key in it: the page says so and names the CLI verb;
  the passphrase entry still works.

The row and page wording and layout are settled against the real screen when
built, not from this text. Each of the three editors (project, layer, global)
shows its own file's locks.

## What byre claims, and stops claiming (ADR 0057 amendment)

- **At rest.** Today: "the passphrase is the protection". With an SSH unlock
  key the file opens to the passphrase OR to anyone who can get one signature
  from an agent holding that key. The claim is as strong as the weaker of the
  two, and the SSH side is no stronger than how the private key itself is
  kept: an unencrypted key file on the same disk, or in the same backup,
  opens the credentials with no secret at all. The file is also its own
  request: it holds everything needed to ask the agent for the signature
  that opens it, so disk access plus one agent request is enough, at any
  time and with no launch involved.
- **A copied block.** Someone who can read one SSH-locked config file and
  write another can copy the first file's whole `[credentials]` block and
  its encrypted rows into the second. The next launch of the second asks the
  agent for the same signature, and one approval delivers the first file's
  credentials into the second's box. The recipient check cannot see it,
  because the recipient was copied too. With a different passphrase per file
  the copy would have failed; with one passphrase reused across files, which
  byre accommodates today [CODE: `tryPassphrase`], it already works. One SSH
  key across files makes the reused case the normal one. Accepted and
  disclosed: ADR 0057 already names transplant and replay as residuals, the
  preset and restore reviews flag the identity replacement at full weight,
  and binding the lock to more fields in the same file would not stop a
  copy of the whole file. A test pins that the review line fires.
- **A launch with no terminal.** ADR 0057 (2026-12-20) says a launch with no
  terminal stops unless it passes `skip` or `stdin`. That stops being true:
  with a reachable agent that approves silently, any process running as the
  user gets credentials delivered into a box with no human act.
- **Whoever writes a config file picks the key that is asked for.** A box
  with `--self-edit`, or a preset, can set `unlock_key` and `unlock_salt` to
  any Ed25519 key the agent holds, the user's login key included. Every
  launch then asks the agent to sign with it and can wait up to 60s. The
  signature never leaves byre, and with made-up fields it opens nothing; the
  cost is approval prompts for a key the user never chose, and the wait. The launch line
  names the file that asked, and the preset review shows the key appearing.
- **One signature is the key for good.** Whoever obtains the signature for a
  file's salt can open every copy of that file that carries that lock,
  forever. Removing or replacing the lock does not help against a copy
  already taken. The remedy is the existing one for a leaked file plus
  passphrase, and it has three parts: change the credentials themselves at
  whoever issued them (nothing else un-leaks a value); take the rows out and
  delete the file's whole `[credentials]` block, SSH lock fields included;
  set the new values, which mints a new identity. Unsetting the rows alone
  is not enough: the block outlives its last row by design [CODE, ADR 0057]
  and the next `set` would reuse the same identity.
- **Per-launch consent.** Today the passphrase entry is the consent act. With
  an SSH unlock key the act is whatever the agent demands: an approval in
  1Password, a confirm for a key added with `ssh-add -c`, or nothing at all
  for a plain agent. byre does not detect which. It prints which key opened
  which file on every launch, and the security page says a silent agent means
  a silent unlock. The agent's own prompt cannot say what the signature is
  for: it names the key, and perhaps the asking program, never the file, the
  project, or that the result is a lasting decryption key. Only byre's line
  on the terminal says that, and the approval may happen on another screen.
  This is the practical reason for the dedicated key: a prompt for it can
  only mean this.
- **Launch delay.** A reachable agent that does not answer costs up to 2s,
  and an unanswered approval up to 60s (5s with no terminal), before the
  passphrase prompt appears.
- **Forwarded agents.** A machine the agent is forwarded to can request the
  signature. On the machine running byre that is the point. On any other
  machine it is a reason for the key to be dedicated: a dedicated key that
  leaks opens byre credentials and nothing else.
- **The box.** byre does not pass the host's agent socket into a box
  [CODE: no `SSH_AUTH_SOCK` handling outside tests]. A user who mounts it in
  gives the AI agent the means to derive the unlock key for any config file
  it can read (with `--self-edit`, the project's). Disclosed on the security
  page; not gated (P1).
- **Self-edit plus a silent agent.** A box with `--self-edit` can write its
  project's config, and ADR 0057 already accepts that it can mint a row. Today
  that row is delivered only after a passphrase is typed. With an SSH unlock
  key on an agent that approves silently, it is delivered with nothing asked:
  the plan line and the "unlocked by SSH key" line are the only signs.
- **Not defended, unchanged:** the AI agent reading the credentials it is
  handed, the user's own mounts, integrity of the config files.

## Surfaces that carry the dedicated-key sentence

One exported const, three printers: `unlock-key set` before it asks for
anything, the editor's unlock page, and `byre credentials unlock-key --help`.
The security page and the configuration reference state it in their own
prose.

The key comment is text from outside byre (whoever added the key to the agent
wrote it). Every printer bounds it and passes it through byre's terminal
escaping, as other outside text is (P4); a test covers a comment carrying an
escape sequence. Comments are not stored, so a surface with no agent to ask
(`list`, the Env row, `byre status`) shows the fingerprint alone.

Draft: "Use an SSH key made only for this: in no authorized_keys, and kept
in a password manager or passphrase-protected. One signature from it opens
these credentials for good, so an approval for this key should never be
routine."

## Not in this cut

- More than one SSH unlock key per file (decision 5).
- An SSH unlock key with no passphrase.
- Changing a forgotten passphrase by proving the SSH key. Possible (the key
  opens the identity), and worth a TODO; the passphrase is expected to live in
  a password manager.
- Any FIDO (`sk-*`) path. Those signatures cannot derive a key.
- Windows named-pipe agents. Unix socket only; elsewhere byre says no agent
  is reachable and uses the passphrase.

## Tests

- Unit, with an in-process agent (`agent.NewKeyring`): the byte contract; set
  then unlock; each launch branch 1-7 asserted by its identifying fragment;
  refusal of `sk-*`, RSA and ECDSA keys naming the rule; an agent that
  returns different signatures refused at set; a partial or wrong-typed set of
  `unlock_*` keys gives the block diagnostic, never a parse error; rekey keeps the lock; preset review lines.
- A fake agent that never answers, to pin the 2s and 60s bounds (with the
  bounds shortened through a test seam): at launch, where the first timeout
  ends the SSH pass for the remaining files; at `unlock-key set`, for each of
  its two requests; and a cancel followed by a late answer, which writes
  nothing.
- A block with a damaged SSH lock still launches by passphrase, and
  `unlock-key unset` repairs it.
- The launch record with files opened by different methods, and an old
  record without the field.
- Preset review: each of the three fields changed alone; a block with no
  rows; `--yes` refused; damage that is unchanged, and two different damaged
  values that share a diagnostic.
- `list` and the Env row over a damaged lock show the diagnostic.
- `--credentials=stdin` never contacts the agent.
- `unlock-key set` over a damaged lock repairs it; `unlock-key unset` with
  only one of the three keys present removes it.
- A refused signature is not asked for again for another file locked to the
  same key; with no terminal the signature bound is the short one.
- A whole block and its rows copied from another file: the review shows the
  identity replacement.
- `set`, `unset` and `rekey` on a file with a damaged lock say so and still
  work.
- The editor: `esc` during the signatures writes nothing; a write in flight
  re-baselines.
- Gated (`BYRE_DOCKER_TESTS=1`): a launch with no terminal and a real
  `ssh-agent` delivers a credential into the box.
- TUI: the Env row in both states; the unlock page; add and remove.
- Field checks, none of which this box can run. Before any code (build step
  0): 1Password's agent, locally and forwarded, with the result recorded
  here; also whether it lists keys while locked, and what it does for a
  process with no terminal. Before release: `ssh-add -c`; a forwarded socket gone stale inside
  tmux.

## Docs when it ships

ADR 0057 amendment and its index arms (the no-terminal arm
`TestDevelopNonTTYStopsWithRemedies` changes meaning); ADR 0063's index line
(its refusal list gains the lock lines); ADR 0053's description of the
record and its contract test; ADR 0059 and its index line (a backup's
credentials are no longer opened by the passphrase alone, and a restorer may
use the SSH key); the note that the editor-coverage check walks
`config.Config` and so does not see `[credentials]` keys; GLOSSARY ("SSH unlock key", and the
`[credentials]` block definition); security-model page; configuration
reference; a how-do-i page; the commands page pin; QA-PLAYBOOK journey;
CHANGES.md; remove the TODO.md entry.

## Build order

0. The 1Password check under "The derivation". Stop if it fails.
1. `internal/credentials`: derivation, wrap, unwrap, the byte-contract test.
2. `internal/config`: the three block keys; a bad or partial set gives a
   carried diagnostic, not a parse error.
3. `unlock-key set|unset`, `list` line, preset review lines.
4. Launch: the agent pass, the mode rules, the launch record field.
5. Editor: the seam methods, the Env row, the unlock page.
6. Docs sweep.
