package service

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/encoding/gzip"
	"google.golang.org/grpc/keepalive"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/testdata"
)

func TestKeepalive_AcceptsIdlePingsAndSetsNoIdleLimit(t *testing.T) {
	wantEqual(t, "keepaliveEnforcement", keepaliveEnforcement, keepalive.EnforcementPolicy{MinTime: 10 * time.Second, PermitWithoutStream: true})
	// Equality on the whole struct pins the idle and age limits at zero.
	wantEqual(t, "keepaliveParams", keepaliveParams, keepalive.ServerParameters{Time: 30 * time.Second, Timeout: 10 * time.Second})
}

func TestServer_AcceptsACompressedRequest(t *testing.T) {
	h := newHarness(t, &fakeStore{}, nil)
	conn, err := grpc.NewClient("passthrough:///identity", grpc.WithContextDialer(h.dial), grpc.WithTransportCredentials(testCA.ClientOf(peerUI)),
		grpc.WithDefaultCallOptions(grpc.UseCompressor(gzip.Name)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_, err = getUser("")(asAdmin(), identityv1.NewIdentityServiceClient(conn))
	wantStatus(t, err, 3, "user_id required")
}

// A caller without a certificate of the platform's CA gets no answer at all.
func TestServer_RefusesAnUnknownCertificate(t *testing.T) {
	h := newHarness(t, &fakeStore{}, nil)
	stranger := testdata.NewCA()
	stranger.Pool = testCA.Pool // it trusts this server: only the server's own check is left
	for name, creds := range map[string]credentials.TransportCredentials{
		"another CA": stranger.ClientOf(peerNotify), "no certificate": credentials.NewClientTLSFromCert(testCA.Pool, "xstockstrat-identity"),
	} {
		conn, err := grpc.NewClient("passthrough:///identity", grpc.WithContextDialer(h.dial), grpc.WithTransportCredentials(creds))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if _, err := listAdmins(ctx, identityv1.NewIdentityServiceClient(conn)); err == nil {
			t.Errorf("%s: the call was answered", name)
		}
		cancel()
		_ = conn.Close()
	}
}
