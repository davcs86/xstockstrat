package credential

import (
	"regexp"
	"testing"

	"github.com/google/uuid"
)

// AC-9
func TestSecretFormats(t *testing.T) {
	for name, tc := range map[string]struct {
		mint    func() string
		pattern string
	}{
		"client id": {NewClientID, `^oauthc_[0-9a-f]{32}$`},
		"auth code": {NewAuthCode, `^[0-9a-f]{64}$`},
	} {
		first, second := tc.mint(), tc.mint()
		if !regexp.MustCompile(tc.pattern).MatchString(first) || first == second {
			t.Errorf("%s: %q then %q, want two different values matching %s", name, first, second, tc.pattern)
		}
	}
	id, err := uuid.Parse(NewRefreshToken())
	if err != nil || id.Version() != 4 {
		t.Errorf("refresh token %v (%v), want a version 4 UUID", id, err)
	}
}

func TestDigests(t *testing.T) {
	// RFC 7636, appendix B.
	if got := PKCEChallenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Errorf("PKCEChallenge = %s", got)
	}
	if got := SHA256Hex("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Errorf("SHA256Hex = %s", got)
	}
}
