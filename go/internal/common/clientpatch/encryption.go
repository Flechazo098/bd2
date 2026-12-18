package clientpatch

import (
	"bytes"
	"crypto/hpke"
	"crypto/mlkem"
	"errors"
)

const hybridMagic = "BD2PATCH\x02"
const HybridPublicKeySize = 32 + mlkem.EncapsulationKeySize768
const hybridHeaderSize = len(hybridMagic) + 32 + mlkem.CiphertextSize768
const MaxEncryptedSize = MaxPlaintext + hybridHeaderSize + 16

var hybridInfo = []byte("bd2-client-patch-hpke-xwing-aes256gcm-v2")

type Recipient struct{ key hpke.PrivateKey }

func GenerateRecipient() (*Recipient, error) {
	key, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		return nil, err
	}
	return &Recipient{key: key}, nil
}

func (r *Recipient) PublicBytes() []byte { return r.key.PublicKey().Bytes() }

// Seal delegates the combiner, key schedule and encryption to Go's
// standard HPKE implementation (X-Wing, HKDF-SHA256 and AES-256-GCM).
func Seal(signed, public []byte) ([]byte, error) {
	if len(public) != HybridPublicKeySize || len(signed) == 0 || len(signed) > MaxPlaintext {
		return nil, errors.New("clientpatch: invalid hybrid input")
	}
	key, err := hpke.MLKEM768X25519().NewPublicKey(public)
	if err != nil {
		return nil, err
	}
	encrypted, err := hpke.Seal(key, hpke.HKDFSHA256(), hpke.AES256GCM(), hybridInfo, signed)
	if err != nil {
		return nil, err
	}
	return append([]byte(hybridMagic), encrypted...), nil
}

// Open fails closed on legacy envelopes. A network peer cannot downgrade
// an updated client to X25519-only patch encryption.
func Open(file []byte, private *Recipient) ([]byte, error) {
	if private == nil || private.key == nil || len(file) < hybridHeaderSize+16 || len(file) > MaxEncryptedSize || !bytes.Equal(file[:len(hybridMagic)], []byte(hybridMagic)) {
		return nil, errors.New("clientpatch: invalid hybrid encrypted file")
	}
	plain, err := hpke.Open(private.key, hpke.HKDFSHA256(), hpke.AES256GCM(), hybridInfo, file[len(hybridMagic):])
	if err != nil || len(plain) == 0 {
		return nil, errors.New("clientpatch: hybrid authentication failed")
	}
	return plain, nil
}
