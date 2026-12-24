package credentials

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// contractSeed is the fixed Ed25519 seed the byte contract is pinned with:
// bytes 0x00..0x1f.
func contractKey(t *testing.T) (ed25519.PrivateKey, UnlockKey) {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		t.Fatal(err)
	}
	k, err := UnlockKeyFrom(pub)
	if err != nil {
		t.Fatal(err)
	}
	return priv, k
}

func keyringWith(t *testing.T, privs ...any) agent.Agent {
	t.Helper()
	kr := agent.NewKeyring()
	for _, p := range privs {
		if err := kr.Add(agent.AddedKey{PrivateKey: p, Comment: "test key"}); err != nil {
			t.Fatal(err)
		}
	}
	return kr
}

// TestUnlockDerivationContract pins the derivation BYTE-EXACT. It is a
// contract: every file locked to an SSH unlock key opens only to the
// passphrase this produces, so a change here strands every such file behind
// its old passphrase. Do not update these values; a failure means the
// derivation changed.
//
// The signature value was also checked against OpenSSH: the same key in a
// real ssh-agent, and `ssh-keygen -Y sign -n byre-credentials-unlock` over the
// message bytes, give this signature byte-identically.
func TestUnlockDerivationContract(t *testing.T) {
	priv, k := contractKey(t)
	const (
		wantNote = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAOhB7/zzhC+HXDdGOdLwJln5NYwm6UNXx3chmQSVTG4"
		wantFP   = "SHA256:lbmsoA0yIEcEiVDRnMWuzm+nV+3ZEEpVIURqFoeSspg"
		wantReq  = "53534853494700000017627972652d63726564656e7469616c732d756e6c6f636b000000000000000673686135313200000040521185c18ba0f2319af6e1534b1fc5b0c7f0b27894da1014528d9b50cd13c0a96338c4546177135be7afef45f84fe504db79b45b1e0e0c879a82a836cee33efb"
		wantSig  = "5c1a7bb9c0259972491ded9cea4d1352fd35b98936ea02c9894b71ea75a938706f6c181ecaca341af5593897e9d5b10438e5d32a19e3028ea9bef58e8a623e08"
		wantPw   = "4x4kbwnsnbk6kbpmzwu5kqgfdnzz4ldqklk2q4rwxwhaj2pfoxaq"
	)
	if got := k.String(); got != wantNote {
		t.Errorf("note = %q, want %q", got, wantNote)
	}
	if got := k.Fingerprint(); got != wantFP {
		t.Errorf("fingerprint = %q, want %q", got, wantFP)
	}
	if got := hex.EncodeToString(UnlockRequest()); got != wantReq {
		t.Errorf("request = %s, want %s", got, wantReq)
	}
	sig, err := SignUnlockRequest(keyringWith(t, priv), k)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(sig.Blob); got != wantSig {
		t.Errorf("signature = %s, want %s", got, wantSig)
	}
	pw, err := PassphraseFromSignature(k, sig)
	if err != nil {
		t.Fatal(err)
	}
	if pw != wantPw || len(pw) != UnlockPassphraseLen {
		t.Errorf("passphrase = %q (%d chars), want %q", pw, len(pw), wantPw)
	}
}

func TestPassphraseFromSignatureRefusesABadSignature(t *testing.T) {
	priv, k := contractKey(t)
	sig, err := SignUnlockRequest(keyringWith(t, priv), k)
	if err != nil {
		t.Fatal(err)
	}
	bad := *sig
	bad.Blob = append([]byte(nil), sig.Blob...)
	bad.Blob[0] ^= 1
	if _, err := PassphraseFromSignature(k, &bad); !errors.Is(err, ErrUnlockSignatureInvalid) {
		t.Fatalf("a flipped bit must be refused as an invalid signature, got %v", err)
	}
	// A signature by ANOTHER key, over the same request.
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	opub, _ := ssh.NewPublicKey(other.Public())
	ok, _ := UnlockKeyFrom(opub)
	osig, err := SignUnlockRequest(keyringWith(t, other), ok)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PassphraseFromSignature(k, osig); !errors.Is(err, ErrUnlockSignatureInvalid) {
		t.Fatalf("another key's signature must be refused, got %v", err)
	}
}

func TestParsePastedUnlockKey(t *testing.T) {
	_, k := contractKey(t)
	b64 := strings.Fields(k.String())[1]
	for _, args := range [][]string{
		{k.String()},
		{k.String() + " me@laptop"},
		{"ssh-ed25519", b64},
		{"ssh-ed25519", b64, "me@laptop"},
		{"  ssh-ed25519   " + b64 + "  a comment with spaces "},
	} {
		got, err := ParsePastedUnlockKey(args)
		if err != nil {
			t.Errorf("%q: %v", args, err)
			continue
		}
		if !got.Equal(k) || got.String() != k.String() {
			t.Errorf("%q: stored as %q, want %q (comment dropped)", args, got.String(), k.String())
		}
	}
}

// Every refusal names the rule that fired and the offending value.
func TestParsePastedUnlockKeyRefusals(t *testing.T) {
	_, k := contractKey(t)
	b64 := strings.Fields(k.String())[1]
	ecPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecPub, _ := ssh.NewPublicKey(&ecPriv.PublicKey)
	ecLine := string(ssh.MarshalAuthorizedKey(ecPub))
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"type", "ssh-rsa " + b64, []string{UnlockKeyTypeRule, `"ssh-rsa"`}},
		{"no key", "ssh-ed25519", []string{"no key after it"}},
		{"bad base64", "ssh-ed25519 !!!", []string{"not valid base64", "!!!"}},
		{"lying type", "ssh-ed25519 " + strings.Fields(ecLine)[1], []string{"the line says ssh-ed25519", "ecdsa-sha2-nistp256"}},
		{"empty", "", []string{"no public key given"}},
	}
	for _, c := range cases {
		_, err := ParsePastedUnlockKey([]string{c.in})
		if err == nil {
			t.Errorf("%s: accepted %q", c.name, c.in)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: error %q missing %q", c.name, err, w)
			}
		}
	}
}

func TestParseUnlockKeyNote(t *testing.T) {
	_, k := contractKey(t)
	got, err := ParseUnlockKeyNote(k.String())
	if err != nil || !got.Equal(k) {
		t.Fatalf("the stored form must parse: %v", err)
	}
	// A note is the two fields only: a comment is a malformed note.
	if _, err := ParseUnlockKeyNote(k.String() + " me@laptop"); err == nil || !strings.Contains(err.Error(), "exactly two fields") {
		t.Fatalf("a note with a comment must be refused by the two-field rule, got %v", err)
	}
	if _, err := ParseUnlockKeyNote("ssh-rsa AAAA"); err == nil || !strings.Contains(err.Error(), UnlockKeyTypeRule) {
		t.Fatalf("an RSA note must be refused by the type rule, got %v", err)
	}
}
