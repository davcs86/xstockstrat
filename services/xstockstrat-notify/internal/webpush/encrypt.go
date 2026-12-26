// Package webpush encodes Web Push messages (RFC 8291, RFC 8292) the way the web-push library notify
// used encoded them: one unpadded message with exactly that library's headers.
package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"slices"
)

const (
	recordSize = 4096
	tagSize    = 16
	saltSize   = 16
	// One delimiter octet and the tag leave this much plaintext in a record.
	recordPlaintext = recordSize - tagSize - 1

	delimiterMore = 1
	delimiterLast = 2
)

// ErrSubscriptionKeys marks a subscription whose keys cannot be used.
var ErrSubscriptionKeys = errors.New("invalid subscription keys")

// decodeBase64 is Buffer.from(s, "base64url"): both alphabets, other characters skipped, "=" ends it.
func decodeBase64(s string) []byte {
	out := make([]byte, 0, len(s)*3/4)
	var acc, bits uint
	for i := 0; i < len(s); i++ {
		c := s[i]
		var v byte
		switch {
		case c >= 'A' && c <= 'Z':
			v = c - 'A'
		case c >= 'a' && c <= 'z':
			v = c - 'a' + 26
		case c >= '0' && c <= '9':
			v = c - '0' + 52
		case c == '+' || c == '-':
			v = 62
		case c == '/' || c == '_':
			v = 63
		case c == '=':
			return out
		default:
			continue
		}
		acc, bits = acc<<6|uint(v), bits+6
		if bits >= 8 {
			bits -= 8
			out = append(out, byte(acc>>bits))
		}
	}
	return out
}

// Encrypt returns the aes128gcm body for one subscription. The salt and the sender key must be fresh
// for every message.
func Encrypt(plaintext []byte, p256dh, auth string, salt [saltSize]byte, sender *ecdh.PrivateKey) ([]byte, error) {
	receiverKey, authSecret := decodeBase64(p256dh), decodeBase64(auth)
	if len(receiverKey) != 65 || len(authSecret) < 16 {
		return nil, ErrSubscriptionKeys
	}
	receiver, err := ecdh.P256().NewPublicKey(receiverKey)
	if err != nil {
		return nil, ErrSubscriptionKeys
	}
	shared, err := sender.ECDH(receiver)
	if err != nil {
		return nil, ErrSubscriptionKeys
	}
	senderKey := sender.PublicKey().Bytes()
	info := slices.Concat([]byte("WebPush: info\x00"), receiverKey, senderKey)
	secret, err := hkdf.Key(sha256.New, shared, authSecret, string(info), sha256.Size)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, secret, salt[:], "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, secret, salt[:], "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	out := append([]byte(nil), salt[:]...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, byte(len(senderKey)))
	out = append(out, senderKey...)
	for counter := uint64(0); ; counter++ {
		n, delimiter := len(plaintext), byte(delimiterLast)
		if n > recordPlaintext {
			n, delimiter = recordPlaintext, delimiterMore
		}
		record := append(append(make([]byte, 0, n+1), plaintext[:n]...), delimiter)
		out = gcm.Seal(out, recordNonce(nonce, counter), record, nil)
		plaintext = plaintext[n:]
		if delimiter == delimiterLast {
			return out, nil
		}
	}
}

func recordNonce(base []byte, counter uint64) []byte {
	nonce := slices.Clone(base)
	tail := nonce[len(nonce)-8:]
	binary.BigEndian.PutUint64(tail, binary.BigEndian.Uint64(tail)^counter)
	return nonce
}
