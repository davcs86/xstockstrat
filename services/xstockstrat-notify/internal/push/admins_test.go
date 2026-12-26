package push

import (
	"context"
	"crypto/tls"
	"errors"
	"maps"
	"net"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/notify/internal/testutil"
)

// fakeIdentity answers in place of the client; reply sees the call number, from 1.
type fakeIdentity struct {
	identityv1.IdentityServiceClient
	reply func(ctx context.Context, n int) ([]string, error)

	mu    sync.Mutex
	heads []metadata.MD
}

func (f *fakeIdentity) ListAdminUserIds(ctx context.Context, _ *identityv1.ListAdminUserIdsRequest, _ ...grpc.CallOption) (*identityv1.ListAdminUserIdsResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	f.mu.Lock()
	f.heads = append(f.heads, md)
	n := len(f.heads)
	f.mu.Unlock()
	ids, err := f.reply(ctx, n)
	return &identityv1.ListAdminUserIdsResponse{UserIds: ids}, err
}

func inbound(ctx context.Context, pairs ...string) context.Context {
	return metadata.NewIncomingContext(ctx, metadata.Pairs(pairs...))
}

func TestAdminsAreAskedForEveryTime(t *testing.T) {
	client := &fakeIdentity{reply: func(_ context.Context, n int) ([]string, error) {
		switch n {
		case 1:
			return []string{"user-99"}, nil
		case 2:
			return nil, status.Error(codes.Unavailable, "down")
		}
		return nil, nil
	}}
	a := &Admins{client: client}
	if ids, err := a.List(t.Context()); err != nil || !slices.Equal(ids, []string{"user-99"}) {
		t.Fatalf("%v, %v", ids, err)
	}
	if _, err := a.List(t.Context()); status.Code(err) != codes.Unavailable {
		t.Errorf("%v", err)
	}
	if ids, err := a.List(t.Context()); err != nil || len(ids) != 0 {
		t.Errorf("after a demotion: %v, %v", ids, err)
	}
}

func TestConcurrentLookupsShareOneCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		client := &fakeIdentity{reply: func(ctx context.Context, _ int) ([]string, error) {
			<-release
			return []string{"user-99"}, ctx.Err()
		}}
		a := &Admins{client: client}
		// The first caller goes away while the others wait for its lookup.
		first, cancel := context.WithCancel(inbound(t.Context(), "x-trace-id", "t-0"))
		var wg sync.WaitGroup
		for i := range 5 {
			wg.Go(func() {
				ctx := inbound(t.Context(), "x-trace-id", "t-other")
				if i == 0 {
					ctx = first
				} else {
					time.Sleep(time.Millisecond)
				}
				if ids, err := a.List(ctx); err != nil || !slices.Equal(ids, []string{"user-99"}) {
					t.Errorf("%v, %v", ids, err)
				}
			})
		}
		time.Sleep(10 * time.Millisecond)
		synctest.Wait()
		cancel()
		close(release)
		wg.Wait()
		if len(client.heads) != 1 || !slices.Equal(client.heads[0].Get("x-trace-id"), []string{"t-0"}) {
			t.Errorf("calls = %v", client.heads)
		}
	})
}

func TestLookupDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := &fakeIdentity{reply: func(ctx context.Context, _ int) ([]string, error) {
			<-ctx.Done()
			return nil, status.FromContextError(ctx.Err()).Err()
		}}
		begin := time.Now()
		_, err := (&Admins{client: client}).List(t.Context())
		if status.Code(err) != codes.DeadlineExceeded || time.Since(begin) != 2*time.Second {
			t.Errorf("%v after %v", err, time.Since(begin))
		}
	})
}

func TestLookupForwardsOnlyTheCallerHeaders(t *testing.T) {
	for name, c := range map[string]struct {
		ctx  context.Context
		want map[string]string
	}{
		"all three, nothing else": {
			inbound(t.Context(), "x-user-id", "u-1", "x-access-scope", "7", "x-trace-id", "t-1", "authorization", "Bearer secret"),
			map[string]string{"x-user-id": "u-1", "x-access-scope": "7", "x-trace-id": "t-1"},
		},
		"a missing one is not sent empty": {inbound(t.Context(), "x-user-id", "", "x-trace-id", "t-1"), map[string]string{"x-trace-id": "t-1"}},
		"repeated values are joined":      {inbound(t.Context(), "x-trace-id", "a", "x-trace-id", "b"), map[string]string{"x-trace-id": "a, b"}},
		"no inbound call":                 {t.Context(), map[string]string{}},
	} {
		client := &fakeIdentity{reply: func(context.Context, int) ([]string, error) { return nil, nil }}
		if _, err := (&Admins{client: client}).List(c.ctx); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for key, values := range client.heads[0] {
			got[key] = values[0]
		}
		if !maps.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestMissingEndpoint(t *testing.T) {
	logs := testutil.CaptureLogs(t)
	a, err := NewAdmins("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.List(t.Context()); !errors.Is(err, errNoIdentity) {
		t.Errorf("%v", err)
	}
	if n := len(logs.Find("IDENTITY_ENDPOINT unset — untargeted Web Push disabled")); n != 1 {
		t.Errorf("%d startup lines", n)
	}
}

type identityServer struct {
	identityv1.UnimplementedIdentityServiceServer
	calls chan string
}

func (s identityServer) ListAdminUserIds(ctx context.Context, _ *identityv1.ListAdminUserIdsRequest) (*identityv1.ListAdminUserIdsResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	p, _ := peer.FromContext(ctx)
	san := p.AuthInfo.(credentials.TLSInfo).State.VerifiedChains[0][0].DNSNames[0]
	s.calls <- san + " " + md.Get("x-user-id")[0] + " " + md.Get("x-trace-id")[0]
	return &identityv1.ListAdminUserIdsResponse{UserIds: []string{"admin-1"}}, nil
}

func TestLookupOverMTLS(t *testing.T) {
	ca := testutil.NewCA(t)
	certPEM, keyPEM := ca.LeafPEM(time.Now().Add(time.Hour), "xstockstrat-notify")
	t.Setenv("MTLS_CERT", certPEM)
	t.Setenv("MTLS_KEY", keyPEM)
	t.Setenv("MTLS_CA_CERT", ca.PEM())

	for san, reached := range map[string]bool{"xstockstrat-identity": true, "xstockstrat-other": false} {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		impl := identityServer{calls: make(chan string, 1)}
		srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
			Certificates: []tls.Certificate{ca.Leaf(san)}, ClientCAs: ca.Pool(), ClientAuth: tls.RequireAndVerifyClientCert,
		})))
		identityv1.RegisterIdentityServiceServer(srv, impl)
		go func() { _ = srv.Serve(ln) }()
		t.Cleanup(srv.Stop)

		a, err := NewAdmins(ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		ids, err := a.List(inbound(t.Context(), "x-user-id", "u-1", "x-trace-id", "t-1"))
		if !reached {
			if status.Code(err) != codes.Unavailable {
				t.Errorf("a server that is not identity: %v, %v", ids, err)
			}
			continue
		}
		if err != nil || !slices.Equal(ids, []string{"admin-1"}) {
			t.Fatalf("%v, %v", ids, err)
		}
		if got := <-impl.calls; got != "xstockstrat-notify u-1 t-1" {
			t.Errorf("identity saw %q", got)
		}
	}
}

func TestMissingCertificateStopsTheBoot(t *testing.T) {
	for _, name := range []string{"MTLS_CERT", "MTLS_KEY", "MTLS_CA_CERT"} {
		t.Setenv(name, "")
	}
	if _, err := NewAdmins("identity:50058"); err == nil {
		t.Error("dialed without a client certificate")
	}
}
