package dbtls

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testPassword = "secretpw"
	testHost     = "db.example"
	baseURL      = "postgres://u:" + testPassword + "@" + testHost + ":25060/xstockstrat"

	wantInvalidURL = "db-tls: DATABASE_URL is unset or invalid"
	wantRepeated   = "db-tls: DATABASE_URL sets sslmode more than once"
	wantNoCA       = "db-tls: DATABASE_CA_CERT is required for a TLS database connection (fail-closed); set it or use sslmode=disable"

	wantHostWithoutTLS = "db-tls: TLS cannot be applied to every DATABASE_URL host (fail-closed)"
)

func wantParam(key string) string {
	return `db-tls: DATABASE_URL parameter "` + key + `" is not allowed; TLS is configured by DATABASE_CA_CERT`
}

func newCAPEM(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "dbtls-test-ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func poolOf(t *testing.T, caPEM string) *x509.CertPool {
	t.Helper()
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(caPEM)) {
		t.Fatal("test CA did not parse")
	}
	return pool
}

// resolveBoth runs both constructors and fails unless they agree on the error.
func resolveBoth(t *testing.T, databaseURL, caPEM string) (*pgx.ConnConfig, *pgxpool.Config, error) {
	t.Helper()
	conn, connErr := ConnConfig(databaseURL, caPEM)
	pool, poolErr := PoolConfig(databaseURL, caPEM)
	if (connErr == nil) != (poolErr == nil) || (connErr != nil && connErr.Error() != poolErr.Error()) {
		t.Fatalf("ConnConfig error %v, PoolConfig error %v: the constructors disagree", connErr, poolErr)
	}
	if connErr != nil {
		return nil, nil, connErr
	}
	return conn, pool, nil
}

func assertVerifyFull(t *testing.T, where string, got *tls.Config, wantHost string, wantRoots *x509.CertPool) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: no TLS config, want verify-full", where)
	}
	if got.InsecureSkipVerify {
		t.Errorf("%s: InsecureSkipVerify is set", where)
	}
	if got.VerifyPeerCertificate != nil || got.VerifyConnection != nil {
		t.Errorf("%s: a custom verifier replaces the default chain and host check", where)
	}
	if got.ServerName != wantHost {
		t.Errorf("%s: ServerName = %q, want %q", where, got.ServerName, wantHost)
	}
	if got.RootCAs == nil || !got.RootCAs.Equal(wantRoots) {
		t.Errorf("%s: RootCAs is not exactly the DATABASE_CA_CERT pool", where)
	}
	if len(got.Certificates) != 0 || len(got.NextProtos) != 0 {
		t.Errorf("%s: client certificates or ALPN protocols are set", where)
	}
}

func assertTLS(t *testing.T, cfg *pgx.ConnConfig, hosts []string, roots *x509.CertPool) {
	t.Helper()
	if !TLS(cfg) {
		t.Error("TLS(cfg) = false, want true")
	}
	if cfg.Host != hosts[0] {
		t.Errorf("Host = %q, want %q", cfg.Host, hosts[0])
	}
	assertVerifyFull(t, "primary", cfg.TLSConfig, hosts[0], roots)
	if len(cfg.Fallbacks) != len(hosts)-1 {
		t.Fatalf("got %d fallbacks, want %d (one per extra host, never a plaintext retry)", len(cfg.Fallbacks), len(hosts)-1)
	}
	for i, fb := range cfg.Fallbacks {
		if fb.Host != hosts[i+1] {
			t.Errorf("fallback %d: Host = %q, want %q", i, fb.Host, hosts[i+1])
		}
		assertVerifyFull(t, "fallback "+fb.Host, fb.TLSConfig, hosts[i+1], roots)
	}
	if cfg.SSLNegotiation != "" {
		t.Errorf("SSLNegotiation = %q, want the default", cfg.SSLNegotiation)
	}
}

func assertPlaintext(t *testing.T, cfg *pgx.ConnConfig) {
	t.Helper()
	if TLS(cfg) {
		t.Error("TLS(cfg) = true, want false")
	}
	if cfg.TLSConfig != nil {
		t.Error("TLSConfig is set for sslmode=disable")
	}
	if len(cfg.Fallbacks) != 0 {
		t.Errorf("got %d fallbacks, want none", len(cfg.Fallbacks))
	}
}

func TestResolve_TLSModesVerifyAgainstTheCA(t *testing.T) {
	ca := newCAPEM(t)
	roots := poolOf(t, ca)
	for name, url := range map[string]string{
		"sslmode=require":     baseURL + "?sslmode=require",
		"AC-6 missing":        baseURL,
		"sslmode=verify-full": baseURL + "?sslmode=verify-full",
		"sslmode=verify-ca":   baseURL + "?sslmode=verify-ca",
		"sslmode=prefer":      baseURL + "?sslmode=prefer",
		"sslmode=allow":       baseURL + "?sslmode=allow",
		"sslmode=disabled":    baseURL + "?sslmode=disabled",
		"sslmode=no-verify":   baseURL + "?sslmode=no-verify",
		"sslmode=DISABLE":     baseURL + "?sslmode=DISABLE",
		"postgresql scheme":   "postgresql://u:" + testPassword + "@" + testHost + ":25060/xstockstrat",
	} {
		t.Run(name, func(t *testing.T) {
			conn, pool, err := resolveBoth(t, url, ca)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertTLS(t, conn, []string{testHost}, roots)
			assertTLS(t, pool.ConnConfig, []string{testHost}, roots)
		})
	}
}

func TestResolve_KeepsTheConnectionTarget(t *testing.T) {
	conn, _, err := resolveBoth(t, "postgres://u%40x:p%40ss%2Fw@"+testHost+":25060/xstockstrat?sslmode=disable&application_name=notify", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if conn.Host != testHost || conn.Port != 25060 || conn.Database != "xstockstrat" || conn.User != "u@x" || conn.Password != "p@ss/w" {
		t.Errorf("target = %s:%d/%s user %q password %q", conn.Host, conn.Port, conn.Database, conn.User, conn.Password)
	}
	if conn.RuntimeParams["application_name"] != "notify" {
		t.Errorf("application_name = %q, want notify", conn.RuntimeParams["application_name"])
	}
	for key := range conn.RuntimeParams {
		if strings.HasPrefix(strings.ToLower(key), "ssl") {
			t.Errorf("runtime parameter %q would be sent to the server", key)
		}
	}
}

func TestResolve_DisableConnectsWithoutACA(t *testing.T) {
	for name, ca := range map[string]string{"AC-3/AC-8 no CA": "", "CA ignored": newCAPEM(t), "unparsable CA ignored": "not a pem"} {
		t.Run(name, func(t *testing.T) {
			conn, pool, err := resolveBoth(t, baseURL+"?sslmode=disable", ca)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertPlaintext(t, conn)
			assertPlaintext(t, pool.ConnConfig)
		})
	}
}

func TestResolve_Errors(t *testing.T) {
	ca := newCAPEM(t)
	for _, tc := range []struct {
		name, url, ca, want string
	}{
		{"unset", "", ca, wantInvalidURL},
		{"not a URL", "not a url " + testPassword, ca, wantInvalidURL},
		{"keyword DSN", "host=" + testHost + " user=u password=" + testPassword + " dbname=x sslmode=disable", ca, wantInvalidURL},
		{"other scheme", "mysql://u:" + testPassword + "@" + testHost + "/x?sslmode=disable", ca, wantInvalidURL},
		{"bad port", "postgres://u:" + testPassword + "@" + testHost + ":port/x?sslmode=disable", ca, wantInvalidURL},
		{"bad query escape", baseURL + "?sslmode=disable&a=%zz", ca, wantInvalidURL},
		{"driver rejects a parameter", baseURL + "?sslmode=disable&connect_timeout=soon", ca, wantInvalidURL},

		{"repeated sslmode", baseURL + "?sslmode=disable&sslmode=no-verify", ca, wantRepeated},
		{"repeated sslmode wins over a refused key", baseURL + "?ssl=1&sslmode=require&sslmode=require", ca, wantRepeated},

		{"ssl", baseURL + "?ssl=0", ca, wantParam("ssl")},
		{"sslrootcert", baseURL + "?sslmode=require&sslrootcert=/x", ca, wantParam("sslrootcert")},
		{"uselibpqcompat", baseURL + "?uselibpqcompat=true&sslmode=require", ca, wantParam("uselibpqcompat")},
		{"upper-case SSLMODE", baseURL + "?SSLMODE=require", ca, wantParam("SSLMODE")},
		{"upper-case UseLibpqCompat", baseURL + "?UseLibpqCompat=true", ca, wantParam("UseLibpqCompat")},
		{"disable does not exempt an ssl parameter", baseURL + "?sslmode=disable&ssl=true", "", wantParam("ssl")},
		{"refused key wins over the missing CA", baseURL + "?sslnegotiation=direct", "", wantParam("sslnegotiation")},

		{"AC-6 missing sslmode requires a CA", baseURL, "", wantNoCA},
		{"AC-11 sslmode=require with an empty CA", baseURL + "?sslmode=require", "", wantNoCA},
		{"sslmode=disabled is not disable", baseURL + "?sslmode=disabled", "", wantNoCA},
		{"sslmode=DISABLE is not disable", baseURL + "?sslmode=DISABLE", "", wantNoCA},

		{"non-PEM CA", baseURL + "?sslmode=require", "not a pem", "db-tls: DATABASE_CA_CERT holds no PEM certificate"},
		{"unix-socket host cannot verify", baseURL + "?host=/var/run/postgresql", ca, wantHostWithoutTLS},
		{"unix-socket fallback host cannot verify", baseURL + "?host=" + testHost + ",/var/run/postgresql", ca, wantHostWithoutTLS},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := resolveBoth(t, tc.url, tc.ca)
			if err == nil {
				t.Fatalf("no error, want %q", tc.want)
			}
			if err.Error() != tc.want {
				t.Errorf("error = %q, want %q", err.Error(), tc.want)
			}
			if strings.Contains(err.Error(), testPassword) {
				t.Errorf("error echoes the password: %q", err.Error())
			}
		})
	}
}

func TestResolve_ReportsTheFirstRefusedKeyInURLOrder(t *testing.T) {
	url := baseURL + "?application_name=a&sslkey=/k&sslcert=/c&sslpassword=p&sslsni=0&sslcrl=/r&ssl=1&sslmode=require"
	ca := newCAPEM(t)
	for range 50 {
		if _, _, err := resolveBoth(t, url, ca); err == nil || err.Error() != wantParam("sslkey") {
			t.Fatalf("error = %v, want %q", err, wantParam("sslkey"))
		}
	}
}

func TestResolve_MultiHostVerifiesEveryHost(t *testing.T) {
	ca := newCAPEM(t)
	roots := poolOf(t, ca)
	hosts := []string{"db1.example", "db2.example"}
	for name, query := range map[string]string{"sslmode=require": "?sslmode=require", "no sslmode": ""} {
		t.Run(name, func(t *testing.T) {
			url := "postgres://u:" + testPassword + "@db1.example:25060,db2.example:25061/xstockstrat" + query
			conn, pool, err := resolveBoth(t, url, ca)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			assertTLS(t, conn, hosts, roots)
			assertTLS(t, pool.ConnConfig, hosts, roots)
		})
	}
}

func TestResolve_EnvironmentDoesNotChangeTheResult(t *testing.T) {
	ca := newCAPEM(t)
	roots := poolOf(t, ca)
	missing := t.TempDir() + "/missing.pem"
	for name, env := range map[string]map[string]string{
		"PGSSLMODE=disable":       {"PGSSLMODE": "disable"},
		"PGSSLROOTCERT":           {"PGSSLROOTCERT": missing},
		"PGSSLROOTCERT=system":    {"PGSSLROOTCERT": "system", "PGSSLMODE": "verify-full"},
		"PGSSLCERT and PGSSLKEY":  {"PGSSLCERT": missing, "PGSSLKEY": missing, "PGSSLPASSWORD": "x"},
		"PGSSLNEGOTIATION=direct": {"PGSSLNEGOTIATION": "direct", "PGSSLSNI": "0"},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			for _, url := range []string{baseURL, baseURL + "?sslmode=require"} {
				conn, pool, err := resolveBoth(t, url, ca)
				if err != nil {
					t.Fatalf("%s: unexpected error: %v", url, err)
				}
				assertTLS(t, conn, []string{testHost}, roots)
				assertTLS(t, pool.ConnConfig, []string{testHost}, roots)
			}
			if _, _, err := resolveBoth(t, baseURL, ""); err == nil || err.Error() != wantNoCA {
				t.Errorf("TLS URL without a CA: error = %v, want the fail-closed error", err)
			}
			conn, pool, err := resolveBoth(t, baseURL+"?sslmode=disable", "")
			if err != nil {
				t.Fatalf("sslmode=disable: unexpected error: %v", err)
			}
			assertPlaintext(t, conn)
			assertPlaintext(t, pool.ConnConfig)
		})
	}
}

func TestConfigsAreAcceptedByTheDriver(t *testing.T) {
	const closedLocalPort = "postgres://u:p@127.0.0.1:1/x?sslmode=disable"
	poolCfg, err := PoolConfig(closedLocalPort, "")
	if err != nil {
		t.Fatalf("PoolConfig: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		t.Fatalf("pgxpool.NewWithConfig: %v", err)
	}
	pool.Close()

	connCfg, err := ConnConfig(closedLocalPort, "")
	if err != nil {
		t.Fatalf("ConnConfig: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if conn, err := pgx.ConnectConfig(ctx, connCfg); err == nil {
		_ = conn.Close(context.Background())
		t.Fatal("connected through a cancelled context")
	}
}
