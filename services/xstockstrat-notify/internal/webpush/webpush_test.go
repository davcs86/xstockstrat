package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func load[T any](t *testing.T, name string, file *T) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, file); err != nil {
		t.Fatal(err)
	}
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type encryptFile struct {
	Receiver string `json:"receiver_private"`
	Sender   string `json:"sender_private"`
	P256dh   string
	Auth     string
	Salt     string
	Cases    []struct {
		PlainLen  int `json:"plain_len"`
		CipherLen int `json:"cipher_len"`
		SHA256    string
	}
}

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i % 251)
	}
	return b
}

func ecdhKey(t *testing.T, scalar string) *ecdh.PrivateKey {
	t.Helper()
	key, err := ecdh.P256().NewPrivateKey(unhex(t, scalar))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// AC-8: with the same salt and sender key the body equals the Node library's, across record boundaries.
func TestEncryptMatchesNode(t *testing.T) {
	var file encryptFile
	load(t, "encrypt.json", &file)
	salt := [saltSize]byte(unhex(t, file.Salt))
	for _, c := range file.Cases {
		body, err := Encrypt(pattern(c.PlainLen), file.P256dh, file.Auth, salt, ecdhKey(t, file.Sender))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(body)
		if len(body) != c.CipherLen || hex.EncodeToString(sum[:]) != c.SHA256 {
			t.Errorf("%d bytes: ciphertext of %d bytes differs from Node's %d", c.PlainLen, len(body), c.CipherLen)
		}
		if got := decrypt(t, body, ecdhKey(t, file.Receiver), file.Auth); !slices.Equal(got, pattern(c.PlainLen)) {
			t.Errorf("%d bytes: the receiver decrypts something else", c.PlainLen)
		}
	}
}

// decrypt is a receiver written from RFC 8188 and RFC 8291, independent of Encrypt's helpers.
func decrypt(t *testing.T, body []byte, receiver *ecdh.PrivateKey, auth string) []byte {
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

func TestEncryptRefusesUnusableKeys(t *testing.T) {
	var file encryptFile
	load(t, "encrypt.json", &file)
	offCurve := base64.RawURLEncoding.EncodeToString(append([]byte{4}, make([]byte, 64)...))
	for name, keys := range map[string][2]string{
		"short p256dh": {file.P256dh[:80], file.Auth}, "off the curve": {offCurve, file.Auth},
		"short auth": {file.P256dh, "AAAA"}, "empty": {"", ""},
	} {
		if _, err := Encrypt(nil, keys[0], keys[1], [16]byte{}, ecdhKey(t, file.Sender)); !errors.Is(err, ErrSubscriptionKeys) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Encrypt(nil, file.P256dh, file.Auth+"AAAAAAAA", [16]byte{}, ecdhKey(t, file.Sender)); err != nil {
		t.Errorf("an auth secret over 16 bytes is accepted by Node: %v", err)
	}
}

func TestDecodeBase64MatchesNode(t *testing.T) {
	var file struct {
		Cases []struct{ In, Hex string }
	}
	load(t, "base64.json", &file)
	for _, c := range file.Cases {
		if got := hex.EncodeToString(decodeBase64(c.In)); got != c.Hex {
			t.Errorf("decodeBase64(%q) = %s, want %s", c.In, got, c.Hex)
		}
	}
}

type vapidFile struct {
	Public, Private string
	Header          string `json:"jwt_header"`
	Claims          string `json:"jwt_claims"`
	Cases           []struct{ Subject, Public, Private, Verdict string }
}

// AC-9: which values disable push and which stop the boot.
func TestNewVAPIDMatchesNode(t *testing.T) {
	var file vapidFile
	load(t, "vapid.json", &file)
	for _, c := range file.Cases {
		verdict := "ok"
		if _, err := NewVAPID(c.Subject, c.Public, c.Private); errors.Is(err, ErrSubject) {
			verdict = "disabled"
		} else if err != nil {
			verdict = "boot_error"
			if strings.Contains(err.Error(), c.Private) {
				t.Errorf("the error quotes the private key")
			}
		}
		if verdict != c.Verdict {
			t.Errorf("subject %q, keys of %d and %d characters: %s, want %s", c.Subject, len(c.Public), len(c.Private), verdict, c.Verdict)
		}
	}
}

func TestSealSignsForTheEndpointsOrigin(t *testing.T) {
	var file vapidFile
	load(t, "vapid.json", &file)
	var keys encryptFile
	load(t, "encrypt.json", &keys)
	v, err := NewVAPID("mailto:ops@example.com", file.Public, file.Private)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_798_181_707, 999_000_000)
	endpoint, err := CheckEndpoint("https://push.example/send/abc")
	if err != nil {
		t.Fatal(err)
	}
	m, err := v.Seal(endpoint, keys.P256dh, keys.Auth, []byte("hello"), now)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"TTL": "3600", "Urgency": "normal", "Content-Encoding": "aes128gcm", "Content-Type": "application/octet-stream"} {
		if m.Header[name] != want {
			t.Errorf("%s = %q, want %q", name, m.Header[name], want)
		}
	}
	if len(m.Header) != 5 {
		t.Errorf("headers = %v, want exactly five", m.Header)
	}
	token, k, _ := strings.Cut(strings.TrimPrefix(m.Header["Authorization"], "vapid t="), ", k=")
	if k != file.Public {
		t.Errorf("k = %q", k)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token = %q", token)
	}
	var decoded [3][]byte
	for i, p := range parts {
		if decoded[i], err = base64.RawURLEncoding.DecodeString(p); err != nil {
			t.Fatal(err)
		}
	}
	exp := strconv.FormatInt(1_798_181_707+12*3600, 10)
	if string(decoded[0]) != file.Header || string(decoded[1]) != strings.Replace(file.Claims, "EXP", exp, 1) {
		t.Errorf("token = %s . %s", decoded[0], decoded[1])
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), decodeBase64(file.Public))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(decoded[2]) != 64 || !ecdsa.Verify(pub, digest[:], new(big.Int).SetBytes(decoded[2][:32]), new(big.Int).SetBytes(decoded[2][32:])) {
		t.Error("the signature does not verify with the configured public key")
	}
	if got := decrypt(t, m.Body, ecdhKey(t, keys.Receiver), keys.Auth); string(got) != "hello" {
		t.Errorf("decrypted %q", got)
	}
	again, err := v.Seal(endpoint, keys.P256dh, keys.Auth, []byte("hello"), now)
	if err != nil || slices.Equal(again.Body[:16], m.Body[:16]) || slices.Equal(again.Body[21:86], m.Body[21:86]) {
		t.Error("salt or sender key was reused")
	}
}

func TestSealEdges(t *testing.T) {
	var file vapidFile
	load(t, "vapid.json", &file)
	var keys encryptFile
	load(t, "encrypt.json", &keys)
	v, err := NewVAPID("https://example.com", file.Public, file.Private)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := CheckEndpoint("https://android.googleapis.com/gcm/send/x")
	if err != nil {
		t.Fatal(err)
	}
	if m, err := v.Seal(gcm, keys.P256dh, keys.Auth, nil, time.Now()); err != nil || m.Header["Authorization"] != "" {
		t.Errorf("legacy GCM: %v, %v", m.Header, err)
	}
	withPort, err := CheckEndpoint("https://push.example:8443/x")
	if err != nil {
		t.Fatal(err)
	}
	if got := audience(withPort); got != "https://push.example:8443" {
		t.Errorf("audience = %q", got)
	}
	zero, err := NewVAPID("mailto:a", file.Public, base64.RawURLEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatalf("a zero scalar must not stop the boot: %v", err)
	}
	if _, err := zero.Seal(withPort, keys.P256dh, keys.Auth, nil, time.Now()); err == nil {
		t.Error("a zero scalar signed")
	}
	if _, err := v.Seal(withPort, "x", "y", nil, time.Now()); !errors.Is(err, ErrSubscriptionKeys) {
		t.Errorf("bad keys: %v", err)
	}
}

// AC-20, FR-10(o).
func TestCheckEndpoint(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://push.example/send/abc":             true,
		"https://push.example:8443/x?a=b%20c":       true,
		"https://fcm.googleapis.com/fcm/send/a:b-c": true,
		"not a url":                    false,
		"http://push.example/x":        false,
		"https://PUSH.example:443/x":   false,
		"https://push.example:443/x":   false,
		"https://u:p@push.example/x":   false,
		"https://push.example/a/../b":  false,
		"https://push.example/a|b":     false,
		"https://push.example/a?b='c'": false,
		"https://push.example":         false,
		"https://püsh.example/x":       false,
		"":                             false,
	} {
		if _, err := CheckEndpoint(raw); (err == nil) != ok {
			t.Errorf("CheckEndpoint(%q) = %v, want accepted=%v", raw, err, ok)
		}
	}
}
