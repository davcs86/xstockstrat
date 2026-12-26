package testutil

import (
	"crypto/tls"
	"io"
	"net"
	"testing"
)

// TLSDatabase answers PostgreSQL's SSLRequest, starts TLS and reports whether the handshake completed.
func TLSDatabase(t testing.TB, ca *CA) (address string, completed <-chan bool) {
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
