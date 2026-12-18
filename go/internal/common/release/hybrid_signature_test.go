package release

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestHybridSignatureRequiresBothPinnedComponents(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pq, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	combined := append(append([]byte{}, public...), pq.PublicKey().Bytes()...)
	key := TrustedKey{ID: KeyID(combined), PublicKey: base64.StdEncoding.EncodeToString(combined), Algorithm: HybridSignatureAlgorithm}
	message := []byte("bd2-release-manifest-v1\ntrusted bytes")
	pqSig, err := pq.Sign(rand.Reader, message, &mldsa.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sig := append(ed25519.Sign(private, message), pqSig...)
	encode := base64.StdEncoding.EncodeToString
	if err := VerifySignature(key.ID, encode(sig), message, []TrustedKey{key}); err != nil {
		t.Fatal(err)
	}
	for _, position := range []int{0, ed25519.SignatureSize, len(sig) - 1} {
		bad := append([]byte{}, sig...)
		bad[position] ^= 1
		if VerifySignature(key.ID, encode(bad), message, []TrustedKey{key}) == nil {
			t.Fatalf("accepted corruption at %d", position)
		}
	}
	if VerifySignature(key.ID, encode(sig[:ed25519.SignatureSize]), message, []TrustedKey{key}) == nil {
		t.Fatal("accepted PQ stripping")
	}
	if VerifySignature(key.ID, encode(sig), append(message, 'x'), []TrustedKey{key}) == nil {
		t.Fatal("accepted message mutation")
	}
	key.Algorithm = "ed25519"
	if VerifySignature(key.ID, encode(sig[:ed25519.SignatureSize]), message, []TrustedKey{key}) == nil {
		t.Fatal("accepted algorithm downgrade")
	}
}

func TestOfficialChannelHasNoClassicalOnlyTrustRoot(t *testing.T) {
	keys := BuiltinChannel().TrustedKeys
	if len(keys) == 0 {
		t.Fatal("official channel has no trust root")
	}
	for _, key := range keys {
		if key.Algorithm != HybridSignatureAlgorithm {
			t.Fatalf("official key %s permits classical-only verification", key.ID)
		}
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	legacy := TrustedKey{ID: KeyID(public), PublicKey: base64.StdEncoding.EncodeToString(public)}
	message := []byte("message")
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(private, message))
	if VerifySignature(legacy.ID, signature, message, keys) == nil {
		t.Fatal("official channel trusted a legacy Ed25519 identity")
	}
	if VerifySignature(legacy.ID, signature, message, []TrustedKey{legacy}) == nil {
		t.Fatal("caller-supplied classical-only key bypassed the PQ requirement")
	}
}

func TestCheckedInPublisherArtifactsUsePinnedHybridRoot(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	keys := BuiltinChannel().TrustedKeys
	raw, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	signature, err := os.ReadFile(filepath.Join(root, ChangelogSignatureName))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyChangelog(raw, signature, keys); err != nil {
		t.Fatalf("independent publisher changelog: %v", err)
	}
	if _, err := LoadFingerprint(filepath.Join(root, FingerprintFileName), keys); err != nil {
		t.Fatalf("independent publisher fingerprint: %v", err)
	}
}
