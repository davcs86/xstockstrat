package testutil

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"slices"
	"testing"
)

// Browser holds the keys of one push subscription.
type Browser struct {
	t            testing.TB
	key          *ecdh.PrivateKey
	P256dh, Auth string
}

func NewBrowser(t testing.TB) *Browser {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	if _, err := rand.Read(auth); err != nil {
		t.Fatal(err)
	}
	return &Browser{t: t, key: key, P256dh: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Auth: base64.RawURLEncoding.EncodeToString(auth)}
}

func (b *Browser) Decrypt(body []byte) string {
	b.t.Helper()
	return string(DecryptPush(b.t, body, b.key, b.Auth))
}

// DecryptPush is a receiver written from RFC 8188 and RFC 8291, independent of the sender's code.
func DecryptPush(t testing.TB, body []byte, receiver *ecdh.PrivateKey, auth string) []byte {
	t.Helper()
	salt, size, idLen := body[:16], int(binary.BigEndian.Uint32(body[16:20])), int(body[20])
	senderKey, records := body[21:21+idLen], body[21+idLen:]
	sender, err := ecdh.P256().NewPublicKey(senderKey)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := receiver.ECDH(sender)
	if err != nil {
		t.Fatal(err)
	}
	authSecret, err := base64.RawURLEncoding.DecodeString(auth)
	if err != nil {
		t.Fatal(err)
	}
	derive := func(secret, salt []byte, info string, n int) []byte {
		k, err := hkdf.Key(sha256.New, secret, salt, info, n)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	ikm := derive(shared, authSecret, "WebPush: info\x00"+string(receiver.PublicKey().Bytes())+string(senderKey), 32)
	block, err := aes.NewCipher(derive(ikm, salt, "Content-Encoding: aes128gcm\x00", 16))
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	base := derive(ikm, salt, "Content-Encoding: nonce\x00", 12)
	var plain []byte
	for seq := 0; len(records) > 0; seq++ {
		n := min(size, len(records))
		nonce := slices.Clone(base)
		nonce[11] ^= byte(seq)
		record, err := gcm.Open(nil, nonce, records[:n], nil)
		if err != nil {
			t.Fatalf("record %d: %v", seq, err)
		}
		records = records[n:]
		want := byte(1)
		if len(records) == 0 {
			want = 2
		}
		if record[len(record)-1] != want {
			t.Fatalf("record %d ends with delimiter %d, want %d", seq, record[len(record)-1], want)
		}
		plain = append(plain, record[:len(record)-1]...)
	}
	return plain
}
