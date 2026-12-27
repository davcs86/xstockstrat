package secret

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/xstockstrat/config/internal/testdata"
)

type nodeFile struct {
	Blobs []struct {
		Plaintext   string
		Nonce, Blob []byte
	}
	LoadKey []struct {
		Env   string
		Bytes int
		Error string
	} `json:"load_key"`
	UnsetError string `json:"unset_error"`
}

func load(t *testing.T) nodeFile {
	t.Helper()
	raw, err := os.ReadFile("testdata/node-blobs.json")
	if err != nil {
		t.Fatal(err)
	}
	var f nodeFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Blobs) != 3 || len(f.LoadKey) < 8 {
		t.Fatalf("%d blobs, %d keys", len(f.Blobs), len(f.LoadKey))
	}
	return f
}

func masterKey(t *testing.T) []byte {
	t.Helper()
	t.Setenv(keyEnv, testdata.MasterKey)
	key, err := LoadKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// AC-17: byte equality for the recorded nonce shows that Node's decryptor accepts what Go writes.
func TestNodeInterop(t *testing.T) {
	key := masterKey(t)
	for _, b := range load(t).Blobs {
		got, err := Decrypt(key, b.Blob)
		if err != nil || got != b.Plaintext {
			t.Errorf("Decrypt of Node's blob for %.12q = %.12q, %v", b.Plaintext, got, err)
		}
		sealed, err := seal(key, slices.Clone(b.Nonce), b.Plaintext)
		if err != nil || !bytes.Equal(sealed, b.Blob) {
			t.Errorf("sealing %.12q under Node's nonce does not reproduce Node's blob (err %v)", b.Plaintext, err)
		}
	}
}

func TestRoundTripUsesAFreshNonce(t *testing.T) {
	key := masterKey(t)
	a, err := Encrypt(key, "s3cr3t-ü")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Encrypt(key, "s3cr3t-ü")
	if bytes.Equal(a, b) {
		t.Error("two encryptions of one plaintext are equal")
	}
	if want := nonceBytes + len("s3cr3t-ü") + tagBytes; len(a) != want {
		t.Errorf("blob is %d bytes, want %d", len(a), want)
	}
	if got, err := Decrypt(key, a); err != nil || got != "s3cr3t-ü" {
		t.Errorf("Decrypt = %q, %v", got, err)
	}
}

func TestDecryptRejectsWhatItCannotAuthenticate(t *testing.T) {
	key := masterKey(t)
	blob, err := Encrypt(key, "PK123")
	if err != nil {
		t.Fatal(err)
	}
	for i := range blob {
		tampered := slices.Clone(blob)
		tampered[i] ^= 1
		if got, err := Decrypt(key, tampered); err == nil || got != "" {
			t.Fatalf("byte %d flipped: got %q, err %v", i, got, err)
		}
	}
	other := slices.Clone(key)
	other[0] ^= 1
	if got, err := Decrypt(other, blob); err == nil || got != "" {
		t.Errorf("wrong key: got %q, err %v", got, err)
	}
	for _, n := range []int{0, 27} {
		if _, err := Decrypt(key, make([]byte, n)); err == nil || err.Error() != "ciphertext too short" {
			t.Errorf("%d bytes: err %v", n, err)
		}
	}
}

func TestLoadKeyFollowsNode(t *testing.T) {
	f := load(t)
	for _, tc := range f.LoadKey {
		t.Setenv(keyEnv, tc.Env)
		key, err := LoadKey()
		switch {
		case tc.Error == "" && (err != nil || len(key) != tc.Bytes):
			t.Errorf("a %d-character key: %d bytes, err %v; Node accepts it", len(tc.Env), len(key), err)
		case tc.Error != "" && (err == nil || err.Error() != tc.Error):
			t.Errorf("a %d-character key: err %v, want %q", len(tc.Env), err, tc.Error)
		}
	}
	t.Setenv(keyEnv, "")
	if _, err := LoadKey(); err == nil || err.Error() != f.UnsetError {
		t.Errorf("unset: err %v, want %q", err, f.UnsetError)
	}
}

func TestLoadKeyReadsTheEnvironmentEachTime(t *testing.T) {
	masterKey(t)
	t.Setenv(keyEnv, "")
	if _, err := LoadKey(); err == nil {
		t.Error("a removed key was served from memory")
	}
}
