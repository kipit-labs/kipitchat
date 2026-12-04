package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

// Secrets seals the authenticator apps' keys with AES-256-GCM, under a key derived from the hoster's secret
// (KIPITCHAT_SECRET_KEY). It implements accounts.Secrets.
type Secrets struct {
	aead cipher.AEAD
}

// NewSecrets seals under key, any non-empty string: its SHA-256 is the AES key.
func NewSecrets(key string) (*Secrets, error) {
	if key == "" {
		return nil, errors.New("security: an empty secret key")
	}
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Secrets{aead: aead}, nil
}

// Seal returns a random nonce followed by the ciphertext.
func (s *Secrets) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(plain)+s.aead.Overhead())
	_, _ = rand.Read(nonce) // crypto/rand never fails
	return s.aead.Seal(nonce, nonce, plain, nil), nil
}

// Open fails for anything Seal didn't make with the same key.
func (s *Secrets) Open(sealed []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n {
		return nil, errors.New("security: a sealed secret too short")
	}
	return s.aead.Open(nil, sealed[:n], sealed[n:], nil)
}
