package credentials

// unlockkey.go turns one Ed25519 SSH key into a passphrase: an SSH agent
// signs a fixed request with the key, and the signature becomes a long
// passphrase through HKDF. The passphrase is then an ordinary one -- it wraps
// and unwraps the identity through the same scrypt path as a typed passphrase
// -- so a file locked this way has ONE lock still, and the passphrase can be
// pasted at a prompt wherever no agent is reachable.
//
// Same key, same passphrase, every time: Ed25519 signatures are deterministic
// (RFC 8032), and nothing per file enters the derivation. That determinism is
// what the whole scheme stands on, which is why every other key type is
// refused where a key is chosen.
//
// The derivation is a BYTE CONTRACT. Changing any constant below changes
// every derived passphrase, and a file locked to the old one then opens only
// to the old passphrase pasted as text. They are permanent.

import (
	"bytes"
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

const (
	// unlockMessage is the message the SSHSIG request signs, exactly these
	// bytes with no trailing newline.
	unlockMessage = "byre-credentials-unlock/v1"
	// UnlockNamespace is the SSHSIG namespace: OpenSSH's own domain
	// separation, so the signed blob can be neither an ssh login signature
	// (those begin with a length-prefixed session id) nor a git signature
	// (namespace "git").
	UnlockNamespace = "byre-credentials-unlock"
	unlockHKDFSalt  = "byre-credentials-unlock/v1/hkdf"
	unlockHKDFInfo  = "byre-credentials-unlock/v1/passphrase"
	// unlockSecretLen is the HKDF output length; its base32 form is
	// UnlockPassphraseLen characters.
	unlockSecretLen = 32
	// UnlockPassphraseLen is the length of every derived passphrase.
	UnlockPassphraseLen = 52
)

// DedicatedKeySentence is said wherever an SSH unlock key is chosen. byre
// cannot check that a key is dedicated, so this is disclosure, not a gate.
const DedicatedKeySentence = "Use an SSH key made only for this: in no authorized_keys, and kept in a password manager or passphrase-protected. One signature from it yields this passphrase for good, so an approval for this key should never be routine."

// SaveUnlockPassphraseInstruction is what follows every write that locks a
// file to an SSH unlock key. show is the `unlock-key show` command for that
// file, spelled with its --global or --layer flag.
func SaveUnlockPassphraseInstruction(show string) string {
	return fmt.Sprintf("run `%s` once and save its output in a password manager: without it there is no way in where there is no SSH agent, and if the key is ever lost the values are lost with it (pasting the SSH key at a prompt does nothing).", show)
}

// UnlockKeyReplacedWarning is what follows a write that replaced one SSH
// unlock key with another: the identity is unchanged, so a leaked copy of
// the file still opens with the old key's passphrase. old is the replaced
// key's fingerprint.
func UnlockKeyReplacedWarning(old string) string {
	return fmt.Sprintf("this replaced SSH key %s. If that key may have leaked together with a copy of this file, changing the key is not enough: the identity is unchanged, so the old copy still opens with the old passphrase and decrypts values added later. Change the credentials at their issuer, remove the rows and the [credentials] block, and set them again.", old)
}

// UnlockKey is one Ed25519 public key named as a file's SSH unlock key.
type UnlockKey struct {
	pub ssh.PublicKey
}

// String is the key as a config file stores it: exactly two fields, the type
// and the base64 key, no options and no comment.
func (k UnlockKey) String() string {
	return k.pub.Type() + " " + base64.StdEncoding.EncodeToString(k.pub.Marshal())
}

// Fingerprint is the key's OpenSSH SHA256 fingerprint, the form every
// message names it by.
func (k UnlockKey) Fingerprint() string { return ssh.FingerprintSHA256(k.pub) }

// PublicKey is the key in x/crypto's form.
func (k UnlockKey) PublicKey() ssh.PublicKey { return k.pub }

// Equal reports whether two unlock keys are the same key.
func (k UnlockKey) Equal(o UnlockKey) bool {
	if k.pub == nil || o.pub == nil {
		return k.pub == nil && o.pub == nil
	}
	return bytes.Equal(k.pub.Marshal(), o.pub.Marshal())
}

// UnlockKeyFrom wraps an Ed25519 public key, refusing every other type.
func UnlockKeyFrom(pub ssh.PublicKey) (UnlockKey, error) {
	if err := unlockKeyType(pub.Type()); err != nil {
		return UnlockKey{}, err
	}
	return UnlockKey{pub: pub}, nil
}

// ParseUnlockKeyNote reads the unlock_key a config file stores. The stored
// form is strict: two fields, ssh-ed25519 and the base64 key. The OpenSSH
// parser would also take options and a comment, which a note never carries.
func ParseUnlockKeyNote(s string) (UnlockKey, error) {
	fields := strings.Fields(s)
	if len(fields) != 2 {
		return UnlockKey{}, fmt.Errorf("want exactly two fields, %s and the base64 key (found %d)", ssh.KeyAlgoED25519, len(fields))
	}
	return parseUnlockKeyFields(fields[0], fields[1])
}

// ParsePastedUnlockKey reads a public key as people paste it: `ssh-ed25519
// AAAA... comment`, the line `ssh-add -L` prints and a .pub file holds. args
// is the command line's operands -- one quoted argument, or the fields given
// bare. The comment is dropped; options and every other key type are
// refused, naming the reason.
func ParsePastedUnlockKey(args []string) (UnlockKey, error) {
	fields := strings.Fields(strings.Join(args, " "))
	if len(fields) == 0 {
		return UnlockKey{}, errors.New("no public key given (paste the ssh-ed25519 line `ssh-add -L` prints)")
	}
	if !isKeyTypeName(fields[0]) {
		for _, f := range fields[1:] {
			if isKeyTypeName(f) {
				return UnlockKey{}, fmt.Errorf("the key line starts with options (%q): an SSH unlock key is the bare %s line, without authorized_keys options", Echo(fields[0]), ssh.KeyAlgoED25519)
			}
		}
		return UnlockKey{}, fmt.Errorf("%q is not an SSH public key type (want %s)", Echo(fields[0]), ssh.KeyAlgoED25519)
	}
	if err := unlockKeyType(fields[0]); err != nil {
		return UnlockKey{}, err
	}
	if len(fields) < 2 {
		return UnlockKey{}, fmt.Errorf("%s with no key after it", ssh.KeyAlgoED25519)
	}
	return parseUnlockKeyFields(fields[0], fields[1])
}

func parseUnlockKeyFields(typ, b64 string) (UnlockKey, error) {
	if err := unlockKeyType(typ); err != nil {
		return UnlockKey{}, err
	}
	blob, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return UnlockKey{}, fmt.Errorf("the key is not valid base64 (%q)", Echo(b64))
	}
	pub, err := ssh.ParsePublicKey(blob)
	if err != nil {
		return UnlockKey{}, fmt.Errorf("the key does not parse: %v", err)
	}
	if pub.Type() != typ {
		return UnlockKey{}, fmt.Errorf("the line says %s but the key inside is %s", typ, Echo(pub.Type()))
	}
	return UnlockKeyFrom(pub)
}

// isKeyTypeName reports whether s names an SSH public key or certificate
// type, which is how a leading options field is told from a key type.
func isKeyTypeName(s string) bool {
	switch {
	case s == ssh.KeyAlgoED25519, s == ssh.KeyAlgoRSA, s == ssh.KeyAlgoDSA,
		s == ssh.KeyAlgoSKED25519, s == ssh.KeyAlgoSKECDSA256:
		return true
	case strings.HasPrefix(s, "ecdsa-sha2-"), strings.HasSuffix(s, "-cert-v01@openssh.com"):
		return true
	}
	return false
}

// UnlockKeyTypeRule is the stable fragment of every refusal of a key type
// that is not Ed25519.
const UnlockKeyTypeRule = "an SSH unlock key must be ssh-ed25519"

// unlockKeyType holds a key type to the one the derivation can use, naming
// why each other kind cannot.
func unlockKeyType(typ string) error {
	switch {
	case typ == ssh.KeyAlgoED25519:
		return nil
	case strings.HasPrefix(typ, "sk-"):
		return fmt.Errorf("%s: %s is a FIDO key, whose signatures carry a counter and are never the same twice, so they cannot produce a passphrase", UnlockKeyTypeRule, Echo(typ))
	case strings.HasSuffix(typ, "-cert-v01@openssh.com"):
		return fmt.Errorf("%s: %s is a certificate; name the bare key", UnlockKeyTypeRule, Echo(typ))
	case typ == ssh.KeyAlgoRSA, typ == ssh.KeyAlgoDSA, strings.HasPrefix(typ, "ecdsa-sha2-"):
		return fmt.Errorf("%s: %s signatures are not reliably the same twice, so they cannot produce a passphrase", UnlockKeyTypeRule, Echo(typ))
	}
	return fmt.Errorf("%s: %q is not a key type byre knows", UnlockKeyTypeRule, Echo(typ))
}

// UnlockRequest is the bytes the agent is asked to sign: an SSHSIG signed
// blob (OpenSSH PROTOCOL.sshsig) over unlockMessage, the shape `ssh-keygen -Y
// sign` and git commit signing send to an agent.
//
//	"SSHSIG" || string(namespace) || string("") || string("sha512")
//	         || string(SHA-512(message))
func UnlockRequest() []byte {
	h := sha512.Sum512([]byte(unlockMessage))
	var b bytes.Buffer
	b.WriteString("SSHSIG")
	for _, f := range [][]byte{[]byte(UnlockNamespace), nil, []byte("sha512"), h[:]} {
		b.Write(ssh.Marshal(struct{ S []byte }{f}))
	}
	return b.Bytes()
}

// ErrUnlockSignatureInvalid is a signature the agent returned that does not
// verify against the key it was asked to sign with: the agent is at fault,
// and no repair on byre's side exists.
var ErrUnlockSignatureInvalid = errors.New("the SSH agent's signature does not verify against the key")

// PassphraseFromSignature verifies sig against key over UnlockRequest and
// derives the passphrase from it:
//
//	secret     = HKDF-SHA256(ikm = the 64 raw Ed25519 signature bytes,
//	                         salt = unlockHKDFSalt,
//	                         info = unlockHKDFInfo || 0x00 || SHA-256(key wire form))
//	passphrase = lower-case RFC 4648 base32 of secret, no padding
//
// The input is sig.Blob, the raw signature, never the marshalled signature
// (which also carries the format name).
func PassphraseFromSignature(key UnlockKey, sig *ssh.Signature) (string, error) {
	if key.pub == nil {
		return "", errors.New("no SSH unlock key")
	}
	if sig == nil || sig.Format != ssh.KeyAlgoED25519 || len(sig.Blob) != 64 {
		return "", ErrUnlockSignatureInvalid
	}
	if err := key.pub.Verify(UnlockRequest(), sig); err != nil {
		return "", ErrUnlockSignatureInvalid
	}
	keyHash := sha256.Sum256(key.pub.Marshal())
	info := unlockHKDFInfo + "\x00" + string(keyHash[:])
	secret, err := hkdf.Key(sha256.New, sig.Blob, []byte(unlockHKDFSalt), info, unlockSecretLen)
	if err != nil {
		return "", err
	}
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)), nil
}

// Agent is the part of an SSH agent the unlock uses.
type Agent interface {
	List() ([]*agent.Key, error)
	Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error)
}

// AgentConn is one connection to an agent. The agent client sets no
// deadline of its own, so every bound on a wait is a deadline set here.
type AgentConn interface {
	Agent
	SetDeadline(t time.Time) error
	Close() error
}

// NewAgentConn wraps an open connection to an agent.
func NewAgentConn(c net.Conn) AgentConn {
	return &agentConn{ExtendedAgent: agent.NewClient(c), conn: c}
}

type agentConn struct {
	agent.ExtendedAgent
	conn net.Conn
}

func (a *agentConn) SetDeadline(t time.Time) error { return a.conn.SetDeadline(t) }
func (a *agentConn) Close() error                  { return a.conn.Close() }

// DialAgent connects to the agent's unix socket. deadline bounds the dial
// itself and is then set on the connection, so whatever is asked first (the
// key list) shares it.
func DialAgent(socket string, deadline time.Time) (AgentConn, error) {
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	c, err := dialUnix(ctx, socket)
	if err != nil {
		return nil, err
	}
	if err := c.SetDeadline(deadline); err != nil {
		c.Close()
		return nil, err
	}
	return NewAgentConn(c), nil
}

// dialUnix is the connect itself, bounded by ctx; a var so a test can stand
// in a connect that never completes on its own.
var dialUnix = func(ctx context.Context, socket string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", socket)
}

// SignUnlockRequest asks the agent to sign UnlockRequest with key.
func SignUnlockRequest(a Agent, key UnlockKey) (*ssh.Signature, error) {
	return a.Sign(key.pub, UnlockRequest())
}

// AgentHolds finds key among the agent's listed keys.
func AgentHolds(keys []*agent.Key, key UnlockKey) (*agent.Key, bool) {
	if key.pub == nil {
		return nil, false
	}
	want := key.pub.Marshal()
	for _, k := range keys {
		if bytes.Equal(k.Blob, want) {
			return k, true
		}
	}
	return nil, false
}
