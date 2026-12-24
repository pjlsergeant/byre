package config

// Credential rows: an env_from_host row whose source is an age ciphertext
// instead of a host-value scheme, and the file-local [credentials] block that
// can decrypt it.
//
//	[env_from_host]
//	STRIPE_KEY = "encrypted:<base64>"        # delivered as an env var
//	TLS_CERT   = "encrypted-file:<base64>"   # delivered as a tmpfs file
//
//	[credentials]
//	identity  = "<passphrase-wrapped age identity, base64>"
//	recipient = "age1…"                      # the cleartext public half
//
// env_from_host, not [env]: it is already a closed scheme set (git:/env:/tz:)
// gaining two members, its "" disable is already the per-project override
// idiom, and its values are resolved at RUNTIME — an [env] row rides the
// Dockerfile ENV bake, which would put ciphertext in the image and force a
// rebuild on every re-set. [env] literals stay unrestricted, so a literal
// beginning "encrypted:" is still a literal.
//
// Resolution is the ORDINARY cascade merge: the winning row is the value, and
// a nearer layer overrides or empties it exactly as it would any other source.
//
// The [credentials] block is FILE-LOCAL and never merges. That is a semantic,
// so it is enforced structurally: the block is not a Config field at all —
// nothing can merge what the merged type cannot hold. It is parsed out of one
// file's bytes, and a row decrypts only against the block of the file that
// contributed it. A project's identity must never be reached for to open a
// layer's row.
//
// The scheme spelling lives here, not in internal/credentials: that package
// deals in raw bytes and knows nothing about config syntax.

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/pjlsergeant/byre/internal/credentials"
)

const (
	// EncryptedScheme marks an env row delivered as an environment variable;
	// EncryptedFileScheme one written to the session tmpfs with its path
	// carried in the variable. The kind rides the scheme, so a row states
	// what it becomes in the box without a second key.
	EncryptedScheme     = "encrypted:"
	EncryptedFileScheme = "encrypted-file:"
)

// EncryptedRow is one env row carrying a credential: the key, the kind its
// scheme names, and the age ciphertext its payload carries (base64-decoded).
type EncryptedRow struct {
	Key  string
	Kind credentials.Kind
	Blob []byte
}

// ReservedCredentialItem is the one name the delivery stream reserves: the
// receiver writes the launcher's export manifest under it. It is also a legal
// environment variable name, so nothing about the env grammar keeps a
// credential off it — the reservation has to be stated.
const ReservedCredentialItem = "manifest"

// ValidateCredentialKey refuses the env keys a credential may not use.
// Every other env_from_host rule is ValidateEnvFromHostKey's; these are the
// extra ones a CREDENTIAL carries, because a credential value travels to the
// box under its config key -- so not under the name the manifest travels
// under, and not under a name bash owns (the launcher would refuse it).
//
// Its remedy is for a credential row that already sits under the key -- a
// hand-written one, since every byre write path refuses the key first: unset
// that row and set the value again under another name. file is the cascade
// label of the file carrying the row (CascadeFile.Label), so the unset the
// remedy names targets that file. A set asks ValidateCredentialSetKey, which
// knows whether there is a row to unset.
func ValidateCredentialKey(file, key string) error {
	return credentialKeyRefusal(key, CredentialUnsetRemedy(file, key))
}

// CredentialUnsetRemedy is the remedy a refused key carries when a credential
// row already sits under it, in the file labelled file.
func CredentialUnsetRemedy(file, key string) string {
	return fmt.Sprintf("rename the row (%s, then set it under another key)", CredentialRepair(file, "unset "+key))
}

// ValidateCredentialSetKey is ValidateCredentialKey for a set: overRow says a
// credential row already sits under key. Without one there is nothing to
// unset, so the refusal carries NewCredentialKeyRemedy instead.
func ValidateCredentialSetKey(file, key string, overRow bool) error {
	if overRow {
		return ValidateCredentialKey(file, key)
	}
	return credentialKeyRefusal(key, NewCredentialKeyRemedy)
}

// CredentialRepair is the repair a message names for a row in the cascade
// file labelled file (CascadeFile.Label), given the credentials verb that
// would repair it (args, e.g. "unset KEY"). For a file a credentials verb can
// write it is that command plus the flag that targets the file -- --global
// for the global config, --layer <name> for a layer, nothing for the project
// config. An unqualified verb acts on the project config, so naming it for a
// row in another file would remove nothing, or set a project-only shadow
// while the row stays broken everywhere else.
//
// No credentials verb writes a template, so for a template row it names no
// command at all: the repair is a hand edit of the template's file, which
// every message carrying this names in its attribution.
func CredentialRepair(file, args string) string {
	cmd := "byre credentials " + args
	switch {
	case file == "default":
		return cmd + " --global"
	case strings.HasPrefix(file, "layer:"):
		return cmd + " --layer " + strings.TrimPrefix(file, "layer:")
	case strings.HasPrefix(file, "template:"):
		return TemplateCredentialRepair
	}
	return cmd
}

// TemplateCredentialRepair is CredentialRepair's answer for a template row.
const TemplateCredentialRepair = "no byre credentials command writes a template — edit by hand the template config file this message names"

// NewCredentialKeyRemedy is the remedy a refused key carries when no
// credential row sits under it yet.
const NewCredentialKeyRemedy = "choose another key name for this credential"

func credentialKeyRefusal(key, remedy string) error {
	if key == ReservedCredentialItem {
		return fmt.Errorf("%s %s: %q is reserved — a credential travels to the box under its config key, and byre's own export manifest travels under that name; %s",
			EnvFromHostTable, key, ReservedCredentialItem, remedy)
	}
	if BashOwnsName(key) {
		return fmt.Errorf("%s %s: bash owns this name; %s", EnvFromHostTable, key, remedy)
	}
	return nil
}

// bashOwnedCredentialPrefixes and bashOwnedCredentialNames are the names a
// credential cannot travel under because bash itself owns them. This is the
// ONE place the taxonomy is written down:
//
//   - arithmetic: SECONDS, RANDOM, SRANDOM, OPTIND, OPTERR, HISTCMD -- a
//     value that is not a number aborts the launcher, with the value in
//     bash's own error message.
//   - readonly: UID, EUID, PPID, SHELLOPTS, BASHOPTS -- the export fails.
//   - dynamic: _, LINENO, EPOCHSECONDS, EPOCHREALTIME, BASHPID -- bash rewrites
//     the value, so what the agent reads is never what was delivered.
//   - arrays: GROUPS, DIRSTACK, FUNCNAME, PIPESTATUS, BASH_REMATCH, and the
//     BASH_/COMP_/READLINE_ families -- never passed to a child at all, so
//     the agent runs on a PARTIAL set.
//   - reset in every child: BASH, SHLVL, PWD, OLDPWD -- a hook or a `bash -l`
//     agent sees bash's own path, 1, its cwd, unset.
//   - prompt: PS0, PS1, PS2, PS3, PS4 -- an interactive bash would DISPLAY
//     the value; PROMPT_COMMAND -- it would EXECUTE it.
//
// The last two classes export cleanly from the launcher, so its read-back
// backstop cannot catch them; they have to be on the list. The launcher
// refuses the same set, and that rule has to exist in two languages, so its
// case arm is pinned byte-identical to BashOwnedCredentialPattern by test
// (internal/gen) -- edit the list here.
//
// Deliberately NOT here: IFS, PATH, HOME and the other names bash merely
// READS. A credential so named is the user's own footgun (P1), and the
// launcher's manifest parse does not depend on them.
//
// The rule is a CREDENTIAL rule, not an env_from_host one: a passthrough
// (env:/git:/tz:) row travels on docker's -e, not through the launcher's
// export loop, so ValidateEnvFromHostKey does not carry it.
var (
	// BASH_ is a prefix, the un-underscored BASH names are exact: a bare
	// "BASH" prefix would refuse a user's BASHFUL_KEY, which bash never owns.
	bashOwnedCredentialPrefixes = []string{"BASH_", "COMP_", "READLINE_"}
	bashOwnedCredentialNames    = []string{
		"_", "BASH", "BASHPID", "BASHOPTS", "SECONDS", "RANDOM", "SRANDOM", "LINENO", "EPOCHSECONDS", "EPOCHREALTIME",
		"HISTCMD", "OPTIND", "OPTERR", "UID", "EUID", "PPID", "GROUPS", "DIRSTACK",
		"FUNCNAME", "PIPESTATUS", "SHELLOPTS", "SHLVL", "PWD", "OLDPWD",
		"PS0", "PS1", "PS2", "PS3", "PS4", "PROMPT_COMMAND",
	}
)

// BashOwnsName reports whether key is a name bash itself owns, which a
// credential cannot be delivered under (see bashOwnedCredentialNames).
func BashOwnsName(key string) bool {
	for _, p := range bashOwnedCredentialPrefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return slices.Contains(bashOwnedCredentialNames, key)
}

// BashOwnedCredentialPattern is the bash case-arm pattern the launcher
// restates the list as ("BASH_* | COMP_* | ... | PS2"), exported so the
// test in internal/gen can pin the two spellings byte-identical.
func BashOwnedCredentialPattern() string {
	parts := make([]string, 0, len(bashOwnedCredentialPrefixes)+len(bashOwnedCredentialNames))
	for _, p := range bashOwnedCredentialPrefixes {
		parts = append(parts, p+"*")
	}
	parts = append(parts, bashOwnedCredentialNames...)
	return strings.Join(parts, " | ")
}

// ParseEncryptedRow decodes one row value. ok is false for any other source
// (including "", the idiomatic disable). An error means the row NAMES a
// credential scheme and its payload is unusable, which is a stop, not a
// fallback: a value silently delivered as "encrypted:AAAA" would be a
// credential leak spelled as a typo.
//
// The reserved-key check lives here because this is the one gate every reader
// of a credential row passes — the launch-time collection included — so a row
// hand-written into a file cannot reach the delivery stream either.
//
// Table-agnostic on purpose — the CALLER decides which table the schemes are
// legal in, which is how [env] keeps accepting "encrypted:…" as a literal.
// file is the cascade label of the file carrying the row, which the
// reserved-key refusal's remedy names (see CredentialRepair).
func ParseEncryptedRow(file, key, value string) (EncryptedRow, bool, error) {
	kind, scheme, payload, ok := cutEncryptedScheme(value)
	if !ok {
		return EncryptedRow{}, false, nil
	}
	if err := ValidateCredentialKey(file, key); err != nil {
		return EncryptedRow{}, false, err
	}
	blob, err := decodeEncryptedPayload(scheme, payload)
	if err != nil {
		return EncryptedRow{}, false, fmt.Errorf("%s %s: %w", EnvFromHostTable, key, err)
	}
	return EncryptedRow{Key: key, Kind: kind, Blob: blob}, true, nil
}

// EnvFromHostTable is the table credential rows live in, named in every
// refusal so a user knows which block to edit.
const EnvFromHostTable = "env_from_host"

// cutEncryptedScheme splits a value on the two credential schemes; the kind
// rides the scheme, so a row states what it becomes in the box.
func cutEncryptedScheme(value string) (kind credentials.Kind, scheme, payload string, ok bool) {
	// encrypted-file: is tested first — "encrypted:" is not a prefix of it,
	// but keeping the longer scheme first makes that independent of spelling.
	if p, found := strings.CutPrefix(value, EncryptedFileScheme); found {
		return credentials.KindFile, EncryptedFileScheme, p, true
	}
	if p, found := strings.CutPrefix(value, EncryptedScheme); found {
		return credentials.KindEnv, EncryptedScheme, p, true
	}
	return "", "", "", false
}

// decodeEncryptedPayload is the RECOGNITION-level check both the row parse
// and env_from_host's scheme validation share: a payload is present and it is
// base64. Nothing deeper — a row whose ciphertext is damaged must still let
// the editor open, save, and repair the file it sits in.
func decodeEncryptedPayload(scheme, payload string) ([]byte, error) {
	if payload == "" {
		return nil, fmt.Errorf("the %s scheme carries no ciphertext", scheme)
	}
	blob, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		// %q, like every other echo here: the payload is file content, and an
		// unquoted one could carry ESC or CR onto the terminal this refusal
		// prints to.
		return nil, fmt.Errorf("the encrypted value is not valid base64 (%q)", credentials.Echo(payload))
	}
	return blob, nil
}

// validateEncryptedSource is validateHostSource's arm for the two credential
// schemes: recognition only (see decodeEncryptedPayload). ok is false when
// the source names neither scheme, so the caller falls through to git:/env:/tz:.
func validateEncryptedSource(src string) (bool, error) {
	_, scheme, payload, ok := cutEncryptedScheme(src)
	if !ok {
		return false, nil
	}
	if _, err := decodeEncryptedPayload(scheme, payload); err != nil {
		return true, err
	}
	return true, nil
}

// IsCredentialSource reports whether an env_from_host source names one of the
// credential schemes. It is THE predicate for "is this row a credential row",
// asked by every surface that has to treat one differently: the renderer that
// must not call it a host passthrough, the editor that must refuse to open it
// in a picker, the exposure tally that counts it as a credential, and the
// unset verb that removes it.
//
// Deliberately NOT ParseEncryptedRow's ok, which those sites used to ask and
// which is false for a row that names a scheme and cannot be USED — a damaged
// payload, or one on the reserved `manifest` key. Such a row is still a
// credential row: it is what the list shows, it never joins the -e export,
// and it is the row that most needs the picker kept off it. Ask this to
// classify; ask ParseEncryptedRow only when you need the ciphertext.
func IsCredentialSource(src string) bool {
	_, _, _, ok := cutEncryptedScheme(src)
	return ok
}

// CredentialKindOf reports the kind a credential source names — what the box
// gets, a variable or a tmpfs file. ok is false for any other source. Total,
// like IsCredentialSource and unlike ParseEncryptedRow: a row's KIND reads off
// its scheme whether or not its payload is usable, which is what lets a
// comparison of two reads of one cascade speak about a damaged row instead of
// silently dropping it.
func CredentialKindOf(src string) (credentials.Kind, bool) {
	kind, _, _, ok := cutEncryptedScheme(src)
	return kind, ok
}

// DeliversCredential reports whether a WINNING env_from_host row is a
// credential the cascade actually delivers: it names a credential scheme, and
// no explicit [env] literal beats it (ADR 0026 — a literal takes the key out
// of env_from_host entirely, so the box never sees the credential and no
// passphrase is spent on it).
//
// The shadowing rule is spelled ONCE, here, and asked by every surface that
// counts credentials: EncryptedRows builds the launch set with it, and the
// editor's exposure tally excludes the same rows — two tallies of one grant
// that disagreed is exactly what a second spelling produced. envShadowed is
// the caller's own answer to "does an [env] literal set this key", since each
// surface holds the cascade in a different shape.
func DeliversCredential(src string, envShadowed bool) bool {
	return IsCredentialSource(src) && !envShadowed
}

// RenderSource is the one eliding renderer every surface that displays an
// env_from_host source goes through: an ordinary source is short and reads as
// written, and a credential's ciphertext collapses to its scheme. The scheme
// is the part a reader needs (what this row IS); the payload is a wall of
// base64 that would bury the rest of a consent gate or an editor row, and
// showing it buys nobody anything.
func RenderSource(src string) string {
	if _, scheme, _, ok := cutEncryptedScheme(src); ok {
		return scheme + "[…]"
	}
	return src
}

// FormatEncryptedRow spells a ciphertext as the row value a config file
// carries.
func FormatEncryptedRow(kind credentials.Kind, blob []byte) (string, error) {
	switch kind {
	case credentials.KindEnv:
		return EncryptedScheme + base64.StdEncoding.EncodeToString(blob), nil
	case credentials.KindFile:
		return EncryptedFileScheme + base64.StdEncoding.EncodeToString(blob), nil
	}
	return "", fmt.Errorf("credential kind %q invalid (want %s|%s)", credentials.Echo(string(kind)), credentials.KindEnv, credentials.KindFile)
}

// CredentialsBlock is one physical config file's [credentials] table: the
// passphrase-wrapped identity that opens the file's rows, and the cleartext
// recipient new values are encrypted to (which is why setting one never
// prompts).
type CredentialsBlock struct {
	Identity  []byte // the wrapped identity blob, base64 in the file
	Recipient string
	// UnlockKeyRaw is unlock_key as the file holds it; UnlockKeyPresent
	// says the key is there at all (an empty string is a malformed note,
	// not an absent one). It
	// is a NOTE, not a lock: it names the SSH key whose signature produces
	// this file's passphrase, and that passphrase either opens the identity
	// or does not. Review compares this raw value, so a malformed note that
	// is the same on both sides is not a change.
	UnlockKeyRaw     string
	UnlockKeyPresent bool
	// UnlockKey is the parsed note, valid when HasUnlockKey.
	UnlockKey    credentials.UnlockKey
	HasUnlockKey bool
	// UnlockKeyDiagnostic is why a present unlock_key string is not a usable
	// key, "" when it is (or is absent). A malformed note does not make the
	// block unreadable: the identity still opens with the passphrase, and a
	// parse error here would stop the launch and the very verbs that repair
	// it before either could run.
	UnlockKeyDiagnostic string
}

// UnlockKeyField is the [credentials] key naming a file's SSH unlock key.
const UnlockKeyField = "unlock_key"

// CredentialsBlockKeys is every key the [credentials] table may carry, in
// the order its unknown-key refusal names them. The block is not part of
// Config, so the editor-coverage guard that walks Config cannot see these;
// it walks this list instead, and a key added here without an editor row
// fails it.
var CredentialsBlockKeys = []string{"identity", "recipient", UnlockKeyField}

// ParseCredentialsBlock reads the [credentials] table out of one config
// file's bytes. ok is false when the file carries no block.
//
// Deliberately not a Config field and not part of Parse: a file-local table
// that reached the merged Config could be merged, and a project block
// decrypting a layer's row is precisely the accident this design forbids.
// The decode is strict within the table (an unknown key is a typo, not a
// silent default), which is also why it cannot ride Config's strict decode —
// that one would reject every other key in the file.
func ParseCredentialsBlock(raw []byte) (CredentialsBlock, bool, error) {
	var doc struct {
		Credentials any `toml:"credentials"`
	}
	if err := toml.Unmarshal(raw, &doc); err != nil {
		return CredentialsBlock{}, false, err
	}
	if doc.Credentials == nil {
		return CredentialsBlock{}, false, nil
	}
	table, ok := doc.Credentials.(map[string]any)
	if !ok {
		return CredentialsBlock{}, false, errors.New("credentials: must be a [credentials] table holding identity and recipient")
	}
	var b CredentialsBlock
	var identity string
	for _, k := range slices.Sorted(maps.Keys(table)) {
		// The unknown-key check comes FIRST so only the two known names reach
		// the message below: k is file-sourced text, and the type refusal
		// echoed it raw and unbounded (a pasted wall, or an ESC, onto the
		// terminal a develop refusal prints to).
		if !slices.Contains(CredentialsBlockKeys, k) {
			return CredentialsBlock{}, false, fmt.Errorf("credentials: unknown key %q (want %s)", credentials.Echo(k), strings.Join(CredentialsBlockKeys, ", "))
		}
		// A non-string unlock_key stays a parse error like any other
		// mistyped key: byre never writes one, and replacing a table or an
		// array in place is document surgery no byre writer does.
		s, ok := table[k].(string)
		if !ok {
			return CredentialsBlock{}, false, fmt.Errorf("credentials: %s must be a string", k)
		}
		switch k {
		case "identity":
			identity = s
		case "recipient":
			b.Recipient = s
		default:
			b.UnlockKeyRaw, b.UnlockKeyPresent = s, true
		}
	}
	if identity == "" || b.Recipient == "" {
		return CredentialsBlock{}, false, errors.New("credentials: needs both identity (the wrapped key, base64) and recipient (age1…)")
	}
	wrapped, err := base64.StdEncoding.DecodeString(identity)
	if err != nil {
		return CredentialsBlock{}, false, fmt.Errorf("credentials: identity is not valid base64 (%q)", credentials.Echo(identity))
	}
	if err := credentials.ValidateRecipient(b.Recipient); err != nil {
		return CredentialsBlock{}, false, fmt.Errorf("credentials: %w", err)
	}
	b.Identity = wrapped
	if b.UnlockKeyPresent {
		if k, err := credentials.ParseUnlockKeyNote(b.UnlockKeyRaw); err != nil {
			b.UnlockKeyDiagnostic = UnlockKeyDiagnostic(b.UnlockKeyRaw, err)
		} else {
			b.UnlockKey, b.HasUnlockKey = k, true
		}
	}
	return b, true, nil
}

// UnlockKeyDiagnostic is the carried diagnostic for a malformed unlock_key
// string. The value is file text, so it is bounded and quoted (%q renders
// any control byte visibly rather than sending it to the terminal).
func UnlockKeyDiagnostic(raw string, err error) string {
	// The parse error can echo the key blob's bytes (an "unknown key
	// algorithm" names whatever the blob says), so it is bounded and
	// quoted the same way.
	return fmt.Sprintf("credentials: %s %q is not an SSH unlock key (%q)", UnlockKeyField, credentials.Echo(raw), credentials.Echo(err.Error()))
}

// CredentialFile is the winning encrypted rows ONE physical cascade file
// contributed, with that file's own credentials block — the grouping the
// unlock flow prompts over (one passphrase per contributing file, root-most
// first).
type CredentialFile struct {
	Label string // "default", "template:go", "layer:acme", "project"
	Path  string
	// Block opens this file's rows, and only this file's rows. HasBlock is
	// false when the file carries encrypted rows but no block at all — a row
	// copied without its identity. It is reported as that, never repaired
	// from a neighbouring file.
	Block    CredentialsBlock
	HasBlock bool
	// Rows are this file's winning encrypted rows, sorted by key.
	Rows []EncryptedRow
}

// EncryptedRows resolves the cascade's winning encrypted env_from_host rows
// and groups them by the file that contributed each, in merge order
// (root-most first — the order the unlock prompts in). A key a nearer file
// overrides with another source, or empties, is not a credential row and does
// not appear.
//
// An explicit [env] key ANYWHERE in the cascade takes the row out too: that
// is env_from_host's standing precedence (ADR 0026, resolveHostEnv's
// overridden state), and a credential that quietly beat the literal would
// invert it — while still costing a passphrase prompt for a value the box
// never sees.
//
// Files carrying no winning encrypted row are absent from the result,
// including files that carry a [credentials] block: an identity nothing needs
// is never unlocked and never prompted for. An OVERRIDDEN row is not read at
// all — a broken one a nearer file already replaced is not a problem anybody
// has.
func EncryptedRows(files []CascadeFile) ([]CredentialFile, error) {
	winner := map[string]int{}
	overridden := map[string]bool{}
	for i, f := range files {
		for k := range f.Cfg.EnvFromHost {
			winner[k] = i
		}
		for k := range f.Cfg.Env {
			overridden[k] = true
		}
	}
	var out []CredentialFile
	for i, f := range files {
		var rows []EncryptedRow
		for _, k := range slices.Sorted(maps.Keys(f.Cfg.EnvFromHost)) {
			if winner[k] != i || !DeliversCredential(f.Cfg.EnvFromHost[k], overridden[k]) {
				continue
			}
			row, ok, err := ParseEncryptedRow(f.Label, k, f.Cfg.EnvFromHost[k])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", f.attribution(), err)
			}
			if ok {
				rows = append(rows, row)
			}
		}
		if len(rows) == 0 {
			continue
		}
		block, has, err := ParseCredentialsBlock(f.Raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.attribution(), err)
		}
		out = append(out, CredentialFile{Label: f.Label, Path: f.Path, Block: block, HasBlock: has, Rows: rows})
	}
	return out, nil
}
