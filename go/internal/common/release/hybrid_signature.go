package release

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"encoding/base64"
	"errors"
)

// HybridSignatureAlgorithm pins both algorithms in the trusted key, never in
// attacker-controlled envelope fields. Both signatures must verify.
const HybridSignatureAlgorithm = "ed25519-mldsa65-v1"

type verificationKey struct {
	classical ed25519.PublicKey
	pq        *mldsa.PublicKey
}

func decodePublicKey(key TrustedKey) (verificationKey, error) {
	raw, err := base64.StdEncoding.Strict().DecodeString(key.PublicKey)
	if key.Algorithm != HybridSignatureAlgorithm || err != nil || len(raw) <= ed25519.PublicKeySize || key.ID != KeyID(raw) {
		return verificationKey{}, errors.New("release: invalid hybrid signing key")
	}
	pq, err := mldsa.NewPublicKey(mldsa.MLDSA65(), raw[ed25519.PublicKeySize:])
	if err != nil {
		return verificationKey{}, err
	}
	return verificationKey{classical: raw[:ed25519.PublicKeySize], pq: pq}, nil
}

// VerifySignature requires both signature components. Classical-only keys and
// incomplete hybrid signatures are rejected, including for caller-supplied keys.
func VerifySignature(id, encoded string, message []byte, keys []TrustedKey) error {
	key, err := trusted(id, keys)
	if err != nil {
		return err
	}
	signature, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil {
		return errors.New("release: malformed signature")
	}
	if len(signature) <= ed25519.SignatureSize || !ed25519.Verify(key.classical, message, signature[:ed25519.SignatureSize]) {
		return errors.New("release: hybrid Ed25519 signature invalid")
	}
	if err := mldsa.Verify(key.pq, message, signature[ed25519.SignatureSize:], nil); err != nil {
		return errors.New("release: hybrid ML-DSA-65 signature invalid")
	}
	return nil
}
