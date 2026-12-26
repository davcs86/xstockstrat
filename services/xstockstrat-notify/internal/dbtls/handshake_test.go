package dbtls_test

import (
	"crypto/x509"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/notify/internal/dbtls"
	"github.com/xstockstrat/notify/internal/testutil"
)

func TestConnect_OnlyTheConfiguredCAIsTrusted(t *testing.T) {
	server, other := testutil.NewCA(t), testutil.NewCA(t)
	for name, c := range map[string]struct {
		ca      *testutil.CA
		trusted bool
	}{"right CA": {server, true}, "wrong CA": {other, false}} {
		address, completed := testutil.TLSDatabase(t, server)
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
