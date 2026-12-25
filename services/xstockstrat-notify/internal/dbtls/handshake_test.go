package dbtls_test

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/notify/internal/dbtls"
	"github.com/xstockstrat/notify/internal/testutil"
)

// tlsDatabase answers PostgreSQL's SSLRequest, starts TLS and reports whether the handshake completed.
func tlsDatabase(t *testing.T, ca *testutil.CA) (address string, completed <-chan bool) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	done := make(chan bool, 1)
	go func() {
		conn, err := lis.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if _, err := io.ReadFull(conn, make([]byte, 8)); err != nil {
			done <- false
			return
		}
		_, _ = conn.Write([]byte("S"))
		secure := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{ca.Leaf("127.0.0.1")}})
		if secure.Handshake() != nil {
			done <- false
			return
		}
		// Under TLS 1.3 only a first record from the client shows that it accepted the certificate.
		_, err = secure.Read(make([]byte, 1))
		done <- err == nil
	}()
	return lis.Addr().String(), done
}

func TestConnect_OnlyTheConfiguredCAIsTrusted(t *testing.T) {
	server, other := testutil.NewCA(t), testutil.NewCA(t)
	for name, c := range map[string]struct {
		ca      *testutil.CA
		trusted bool
	}{"right CA": {server, true}, "wrong CA": {other, false}} {
		address, completed := tlsDatabase(t, server)
		cfg, err := dbtls.ConnConfig("postgres://u:p@"+address+"/x?sslmode=require", c.ca.PEM())
		if err != nil {
			t.Fatal(err)
		}
		_, err = pgx.ConnectConfig(t.Context(), cfg)
		var unknown x509.UnknownAuthorityError
		if err == nil || errors.As(err, &unknown) == c.trusted {
			t.Errorf("%s: %v", name, err)
		}
		if got := <-completed; got != c.trusted {
			t.Errorf("%s: handshake completed = %v", name, got)
		}
	}
}
