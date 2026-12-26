package caller

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"slices"
	"testing"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"

	"github.com/xstockstrat/identity/internal/testdata"
)

type headerVector struct {
	Lines []string
	Value string
	Admin bool
}

// AC-12: the value and the admin verdict for header lines as they arrive on the wire.
func TestFirstAndAdminScope_MatchEveryRecordedHeader(t *testing.T) {
	for _, v := range testdata.Load[headerVector](t, "caller") {
		t.Run(fmt.Sprintf("%.40q", v.Lines), func(t *testing.T) {
			md := metadata.MD{HeaderAccessScope: v.Lines}
			if got := First(md, HeaderAccessScope); got != v.Value {
				t.Errorf("First = %q, want %q", got, v.Value)
			}
			if got := HasAdminScope(md); got != v.Admin {
				t.Errorf("HasAdminScope = %v, want %v", got, v.Admin)
			}
		})
	}
}

func TestMissingMetadataFailsClosed(t *testing.T) {
	if First(nil, HeaderUserID) != "" || UserID(nil) != "" || HasAdminScope(nil) {
		t.Error("nil metadata must read as no caller")
	}
	if got := UserID(metadata.Pairs("X-User-Id", "u-1")); got != "u-1" {
		t.Errorf("UserID = %q", got)
	}
}

func peerContext(verified bool, sans ...string) context.Context {
	leaf := &x509.Certificate{DNSNames: sans}
	state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf}}
	if verified {
		state.VerifiedChains = [][]*x509.Certificate{{leaf}}
	}
	return peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{}, AuthInfo: credentials.TLSInfo{State: state}})
}

// AC-15
func TestHasPeerSAN_ExactAndVerifiedOnly(t *testing.T) {
	for name, tc := range map[string]struct {
		ctx  context.Context
		want bool
	}{
		"exact":              {peerContext(true, "xstockstrat-notify"), true},
		"one of several":     {peerContext(true, "localhost", "xstockstrat-notify"), true},
		"second allowed":     {peerContext(true, "xstockstrat-ui"), true},
		"another service":    {peerContext(true, "xstockstrat-trading"), false},
		"longer name":        {peerContext(true, "xstockstrat-notify.evil.example"), false},
		"shorter name":       {peerContext(true, "xstockstrat-not"), false},
		"no SAN":             {peerContext(true), false},
		"unverified chain":   {peerContext(false, "xstockstrat-notify"), false},
		"no peer":            {context.Background(), false},
		"peer without TLS":   {peer.NewContext(context.Background(), &peer.Peer{}), false},
		"empty verification": {peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{}}}}}), false},
	} {
		if got := HasPeerSAN(tc.ctx, "xstockstrat-notify", "xstockstrat-ui"); got != tc.want {
			t.Errorf("%s: HasPeerSAN = %v, want %v", name, got, tc.want)
		}
	}
	if got := PeerDNSNames(peerContext(true, "a", "b")); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("PeerDNSNames = %v", got)
	}
}
