package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"reflect"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/ledger/internal/mtls"
)

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  string
}

func newTestCA(t *testing.T) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ca key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test-platform-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("ca cert: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse ca cert: %v", err)
	}
	return testCA{cert: cert, key: key, pem: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

// useLeaf mints a leaf whose only SAN is dnsName and points MTLS_* at it for the rest of the test.
func (c testCA) useLeaf(t *testing.T, dnsName string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("leaf key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: dnsName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames:     []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, c.cert, &key.PublicKey, c.key)
	if err != nil {
		t.Fatalf("leaf cert: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("leaf key encoding: %v", err)
	}
	t.Setenv("MTLS_CERT", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	t.Setenv("MTLS_KEY", string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})))
	t.Setenv("MTLS_CA_CERT", c.pem)
}

// snapshotServer answers every WatchConfig with one snapshot and keeps the stream open.
type snapshotServer struct {
	configv1.UnimplementedConfigServiceServer
}

func (snapshotServer) WatchConfig(_ *configv1.WatchConfigRequest, stream grpc.ServerStreamingServer[configv1.ConfigSnapshot]) error {
	if err := stream.Send(resolveTimeoutSnapshot(700)); err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

// structField fails the test when a walked struct has no such field, which is how a grpc release
// that moved its unexported dial options shows up.
func structField(t *testing.T, v reflect.Value, name string) reflect.Value {
	t.Helper()
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	f := v.FieldByName(name)
	if !f.IsValid() {
		t.Fatalf("%s has no field %q: the walk to grpc's keepalive dial option needs a new path", v.Type(), name)
	}
	return f
}

// The config server presents a certificate for xstockstrat-config only and is dialled by address,
// so the snapshot arrives only if NewWatcher pins that server name.
func TestNewWatcher_DialsWithKeepaliveAndPinsTheConfigServerName(t *testing.T) {
	ca := newTestCA(t)
	ca.useLeaf(t, "xstockstrat-config")
	serverCreds, err := mtls.ServerConfig()
	if err != nil {
		t.Fatalf("mtls.ServerConfig: %v", err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := grpc.NewServer(grpc.Creds(serverCreds))
	configv1.RegisterConfigServiceServer(srv, snapshotServer{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	ca.useLeaf(t, "xstockstrat-ledger")
	w, err := NewWatcher(lis.Addr().String(), "ledger", "staging")
	if err != nil {
		t.Fatalf("NewWatcher: %v", err)
	}
	waitReady(t, w)
	if got := w.StreamResolveTimeoutMs(); got != 700 {
		t.Errorf("%s = %d, want the served 700", StreamResolveTimeoutKey, got)
	}

	// grpc exposes no accessor for a connection's dial options: read them where NewClient stored them.
	params := structField(t, structField(t, structField(t, structField(t, reflect.ValueOf(w.client), "cc"), "dopts"), "copts"), "KeepaliveParams")
	got := keepalive.ClientParameters{
		Time:                time.Duration(structField(t, params, "Time").Int()),
		Timeout:             time.Duration(structField(t, params, "Timeout").Int()),
		PermitWithoutStream: structField(t, params, "PermitWithoutStream").Bool(),
	}
	if want := (keepalive.ClientParameters{Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true}); got != want {
		t.Errorf("dialled keepalive = %+v, want %+v", got, want)
	}
}
