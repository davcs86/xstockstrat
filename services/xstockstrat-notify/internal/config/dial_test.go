package config_test

import (
	"crypto/tls"
	"net"
	"reflect"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/notify/internal/config"
	"github.com/xstockstrat/notify/internal/testutil"
)

type snapshotServer struct {
	configv1.UnimplementedConfigServiceServer
}

func (snapshotServer) WatchConfig(req *configv1.WatchConfigRequest, stream grpc.ServerStreamingServer[configv1.ConfigSnapshot]) error {
	if err := stream.Send(&configv1.ConfigSnapshot{Namespace: req.GetNamespace(), Version: "1",
		UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT, Values: testutil.ConfigValues(map[string]any{"k": 700})}); err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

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

// The server holds a certificate for xstockstrat-config only and is dialed by address, so the snapshot
// arrives only if NewWatcher pins that server name.
func TestNewWatcher_DialsWithKeepaliveAndPinsTheConfigServerName(t *testing.T) {
	ca := testutil.NewCA(t)
	certPEM, keyPEM := ca.LeafPEM(time.Now().Add(time.Hour), "xstockstrat-notify")
	t.Setenv("MTLS_CERT", certPEM)
	t.Setenv("MTLS_KEY", keyPEM)
	t.Setenv("MTLS_CA_CERT", ca.PEM())
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{ca.Leaf("xstockstrat-config")}, ClientCAs: ca.Pool(), ClientAuth: tls.RequireAndVerifyClientCert,
	})))
	configv1.RegisterConfigServiceServer(srv, snapshotServer{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	w, err := config.NewWatcher(lis.Addr().String(), "notify", "staging")
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); w.GetInt("k", 0) != 700; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no snapshot within 5s")
		}
	}

	// grpc exposes no accessor for a connection's dial options: read them where NewClient stored them.
	params := structField(t, structField(t, structField(t, structField(t, structField(t, reflect.ValueOf(w), "client"), "cc"), "dopts"), "copts"), "KeepaliveParams")
	got := keepalive.ClientParameters{
		Time:                time.Duration(structField(t, params, "Time").Int()),
		Timeout:             time.Duration(structField(t, params, "Timeout").Int()),
		PermitWithoutStream: structField(t, params, "PermitWithoutStream").Bool(),
	}
	if want := (keepalive.ClientParameters{Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true}); got != want {
		t.Errorf("dialed keepalive = %+v, want %+v", got, want)
	}
}
