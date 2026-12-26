package service

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/testdata"
)

func sealed(t *testing.T, plaintext string) []byte {
	t.Helper()
	t.Setenv("CONFIG_SECRETS_ENCRYPTION_KEY", testdata.MasterKey)
	blob, err := encrypt(plaintext)
	if err != nil {
		t.Fatal(err)
	}
	return blob
}

func TestGetSecret(t *testing.T) { // AC-18, AC-27
	r := newRig(t,
		global("alpaca.api_key", "string", "[redacted]", in("marketdata"), secretRow(sealed(t, "PK123"))),
		global("fmp.api_key", "string", "[redacted]", in("marketdata"), secretRow(nil)),
		global("alpaca.api_secret", "string", "[redacted]", in("marketdata"), secretRow([]byte("not a ciphertext at all, but long enough"))),
		global("mcp_credential.uw", "string", "[redacted]", in("ingest"), secretRow(sealed(t, "alice")), owned("alice")),
		global("commsgun.app_key", "string", "[redacted]", in("notify"), secretRow(sealed(t, "N"))),
		global("oidc.client_secret", "string", "[redacted]", in("ui"), secretRow(sealed(t, "U"))))
	const denied = "not authorized to resolve this secret"
	for _, tc := range []struct {
		name, san, caller, namespace, key, userID string
		value                                     string
		found                                     bool
		code                                      codes.Code
		message                                   string
		reason                                    string
	}{
		{name: "granted", san: "marketdata", caller: "marketdata", namespace: "marketdata", key: "alpaca.api_key", value: "PK123", found: true},
		{name: "notify", san: "notify", caller: "notify", namespace: "notify", key: "commsgun.app_key", value: "N", found: true},
		{name: "ui", san: "ui", caller: "ui", namespace: "ui", key: "oidc.client_secret", value: "U", found: true},
		{name: "per-user, exact owner", san: "ingest", caller: "ingest", namespace: "ingest", key: "mcp_credential.uw", userID: "alice", value: "alice", found: true},
		{name: "unset", san: "marketdata", caller: "marketdata", namespace: "marketdata", key: "fmp.api_key"},
		{name: "no row", san: "marketdata", caller: "marketdata", namespace: "marketdata", key: "finnhub.api_key"},
		{name: "never falls back to the global row", san: "marketdata", caller: "marketdata", namespace: "marketdata", key: "alpaca.api_key", userID: "u-7"},
		{name: "never falls back to a user's row", san: "ingest", caller: "ingest", namespace: "ingest", key: "mcp_credential.uw"},
		{name: "never another user's row", san: "ingest", caller: "ingest", namespace: "ingest", key: "mcp_credential.uw", userID: "bob"},
		{name: "other peer", san: "ingest", caller: "marketdata", namespace: "marketdata", key: "alpaca.api_key", code: 7, message: denied, reason: "peer_san_mismatch"},
		{name: "agent sends ui's header", san: "agent", caller: "ui", namespace: "ui", key: "oidc.client_secret", code: 7, message: denied, reason: "peer_san_mismatch"},
		{name: "key outside the grant", san: "marketdata", caller: "marketdata", namespace: "notify", key: "commsgun.app_key", code: 7, message: denied, reason: "key_not_granted"},
		{name: "unknown caller", san: "agent", caller: "agent", namespace: "marketdata", key: "alpaca.api_key", code: 7, message: denied, reason: "unknown_caller"},
		{name: "no header", san: "marketdata", namespace: "marketdata", key: "alpaca.api_key", code: 7, message: denied, reason: "no_caller_header"},
		{
			name: "prefixed before the allow-list", san: "agent", namespace: "marketdata", key: "marketdata.alpaca.api_key", code: 3,
			message: `config key must be namespace-relative: send "alpaca.api_key" with namespace "marketdata" (got "marketdata.alpaca.api_key")`,
		},
		{name: "corrupt", san: "marketdata", caller: "marketdata", namespace: "marketdata", key: "alpaca.api_secret", code: 13, message: "secret decrypt failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r.logs.reset()
			r.db.took()
			var headers []string
			if tc.caller != "" {
				headers = []string{"x-internal-caller", tc.caller}
			}
			resp, err := r.as("xstockstrat-"+tc.san).GetSecret(with(t, headers...),
				&configv1.GetSecretRequest{Namespace: tc.namespace, Key: tc.key, UserId: tc.userID})
			reads := len(r.db.took())
			if tc.code != codes.OK {
				wantStatus(t, err, tc.code, tc.message)
			} else if err != nil || resp.GetValue() != tc.value || resp.GetFound() != tc.found {
				t.Errorf("got %v, %v", resp, err)
			}
			switch {
			case tc.reason != "":
				line := r.logs.want(t, "GetSecret denied — caller not on the secret allow-list")
				if line["level"] != "WARN" || line["reason"] != tc.reason || line["callerId"] != tc.caller || line["key"] != tc.key || line["hadPeerSan"] != true {
					t.Errorf("log = %v", line)
				}
				if reads != 0 {
					t.Error("a denied call read the secret")
				}
			case tc.code == codes.OK:
				if line := r.logs.want(t, "GetSecret served"); line["found"] != tc.found || line["callerId"] != tc.caller {
					t.Errorf("log = %v", line)
				}
			case tc.code == codes.Internal:
				if line := r.logs.want(t, "GetSecret decrypt failed"); line["level"] != "ERROR" || line["userId"] != nil || line["env"] != "staging" {
					t.Errorf("log = %v", line)
				}
			}
			for _, sensitive := range []string{"PK123", `"alice"`, testdata.MasterKey, "not a ciphertext"} {
				if strings.Contains(r.logs.all(), sensitive) {
					t.Errorf("the log holds %q", sensitive)
				}
			}
		})
	}

	r.db.failing("blob", errBoom)
	_, err := r.as("xstockstrat-ui").GetSecret(with(t, "x-internal-caller", "ui"), &configv1.GetSecretRequest{Namespace: "ui", Key: "oidc.client_secret"})
	wantStatus(t, err, codes.Internal, "boom")
	if line := r.logs.want(t, "GetSecret DB error"); line["error"] != "boom" || line["callerId"] != "ui" {
		t.Errorf("log = %v", line)
	}
}

func (b *logBuffer) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}
