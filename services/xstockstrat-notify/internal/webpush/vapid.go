package webpush

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/urlrule"
)

const (
	// Fixed invariants (F-07). The TTL is how long a push service keeps a message for an offline device; it
	// is unrelated to the send timeout.
	messageTTL    = "3600"
	tokenLifetime = 12 * time.Hour
)

var (
	// ErrSubject marks a subject that is neither mailto: nor https:. It disables push instead of stopping
	// the boot: every send would otherwise fail, one swallowed warning at a time.
	ErrSubject = errors.New("VAPID subject is not a mailto: or https: URL")

	errSubjectURL = errors.New("vapid: VAPID_SUBJECT is not a valid URL")
	errPublicKey  = errors.New("vapid: VAPID_PUBLIC_KEY must be 65 bytes of URL-safe base64 without padding")
	errPrivateKey = errors.New("vapid: VAPID_PRIVATE_KEY must be 32 bytes of URL-safe base64 without padding")
	errSigning    = errors.New("VAPID_PRIVATE_KEY cannot sign")

	subjectScheme = regexp.MustCompile(`^(mailto:|https:)`)
	urlSafeBase64 = regexp.MustCompile(`^[A-Za-z0-9\-_]+$`)
)

// VAPID identifies this server to push services.
type VAPID struct {
	subject, publicKey string
	privateKey         []byte
}

// NewVAPID checks the three values as the library did at boot. A scalar outside the curve's order passes
// here and fails every send.
func NewVAPID(subject, publicKey, privateKey string) (*VAPID, error) {
	switch {
	case !subjectScheme.MatchString(subject):
		return nil, ErrSubject
	case !urlrule.IsURL(subject):
		return nil, errSubjectURL
	case !urlSafeBase64.MatchString(publicKey) || len(decodeBase64(publicKey)) != 65:
		return nil, errPublicKey
	case !urlSafeBase64.MatchString(privateKey) || len(decodeBase64(privateKey)) != 32:
		return nil, errPrivateKey
	}
	return &VAPID{subject: subject, publicKey: publicKey, privateKey: decodeBase64(privateKey)}, nil
}

// Message is one encrypted request to a push service.
type Message struct {
	Header map[string]string
	Body   []byte
}

// Seal encrypts payload for one subscription with a fresh salt and sender key.
func (v *VAPID) Seal(endpoint urlrule.URL, p256dh, auth string, payload []byte, now time.Time) (Message, error) {
	var salt [saltSize]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return Message{}, err
	}
	sender, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return Message{}, err
	}
	body, err := Encrypt(payload, p256dh, auth, salt, sender)
	if err != nil {
		return Message{}, err
	}
	header := map[string]string{
		"TTL":              messageTTL,
		"Content-Type":     "application/octet-stream",
		"Content-Encoding": "aes128gcm",
		"Urgency":          "normal",
	}
	// The legacy GCM host does not take VAPID, and the library sent it no Authorization at all.
	if !strings.HasPrefix(endpoint.Href, "https://android.googleapis.com/gcm/send") {
		token, err := v.token(audience(endpoint), now)
		if err != nil {
			return Message{}, err
		}
		header["Authorization"] = "vapid t=" + token + ", k=" + v.publicKey
	}
	return Message{Header: header, Body: body}, nil
}

func audience(endpoint urlrule.URL) string {
	if endpoint.Port == "443" {
		return "https://" + endpoint.Host
	}
	return "https://" + endpoint.Authority()
}

func (v *VAPID) token(aud string, now time.Time) (string, error) {
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), v.privateKey)
	if err != nil {
		return "", errSigning
	}
	signed := base64.RawURLEncoding.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." +
		base64.RawURLEncoding.EncodeToString(v.claims(aud, now))
	digest := sha256.Sum256([]byte(signed))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", errSigning
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func (v *VAPID) claims(aud string, now time.Time) []byte {
	b := jscompat.AppendString([]byte(`{"aud":`), aud)
	b = append(b, `,"exp":`...)
	b = strconv.AppendInt(b, now.Add(tokenLifetime).Unix(), 10)
	b = jscompat.AppendString(append(b, `,"sub":`...), v.subject)
	return append(b, '}')
}
