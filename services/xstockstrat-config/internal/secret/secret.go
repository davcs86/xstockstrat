// Package secret encrypts config secrets at rest: AES-256-GCM, stored as nonce(12) || ciphertext ||
// tag(16) without additional data, the layout every existing row has.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strconv"
)

const (
	keyEnv     = "CONFIG_SECRETS_ENCRYPTION_KEY"
	keyBytes   = 32
	nonceBytes = 12
	tagBytes   = 16
)

// LoadKey reads the master key from the environment on every call.
func LoadKey() ([]byte, error) {
	text := os.Getenv(keyEnv)
	if text == "" {
		return nil, errors.New(keyEnv + " is required (64 hex chars / 32 bytes) to encrypt config secrets")
	}
	key := decodeHex(text)
	if len(key) != keyBytes {
		return nil, fmt.Errorf("%s must decode to %d bytes (got %d)", keyEnv, keyBytes, len(key))
	}
	return key, nil
}

// decodeHex stops at the first invalid pair instead of failing: a key the Node service accepted with
// trailing characters must keep decrypting its rows.
func decodeHex(s string) []byte {
	var out []byte
	for ; len(s) >= 2; s = s[2:] {
		b, err := strconv.ParseUint(s[:2], 16, 8)
		if err != nil {
			break
		}
		out = append(out, byte(b))
	}
	return out
}

func gcm(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Encrypt seals plaintext under a fresh random nonce.
func Encrypt(key []byte, plaintext string) ([]byte, error) {
	nonce := make([]byte, nonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return seal(key, nonce, plaintext)
}

func seal(key, nonce []byte, plaintext string) ([]byte, error) {
	aead, err := gcm(key)
	if err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, []byte(plaintext), nil), nil
}

// Decrypt opens a stored blob; any authentication failure is an error, never a partial value.
func Decrypt(key, blob []byte) (string, error) {
	if len(blob) < nonceBytes+tagBytes {
		return "", errors.New("ciphertext too short")
	}
	aead, err := gcm(key)
	if err != nil {
		return "", err
	}
	plaintext, err := aead.Open(nil, blob[:nonceBytes], blob[nonceBytes:], nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}
