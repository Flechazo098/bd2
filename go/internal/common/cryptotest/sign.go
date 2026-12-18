// Package cryptotest provides ephemeral hybrid signers for protocol tests.
// It never reads or creates publisher signing material.
package cryptotest

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
)

func GenerateSigner() ([]byte, func([]byte) []byte, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	pq, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return nil, nil, err
	}
	public = append(public, pq.PublicKey().Bytes()...)
	return public, func(message []byte) []byte {
		sig, err := pq.Sign(rand.Reader, message, &mldsa.Options{})
		if err != nil {
			panic(err)
		}
		return append(ed25519.Sign(private, message), sig...)
	}, nil
}
