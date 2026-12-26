// Package dbtls builds every database connection config of the service; TLS is fail-closed.
package dbtls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errInvalidURL     = errors.New("db-tls: DATABASE_URL is unset or invalid")
	errRepeatedMode   = errors.New("db-tls: DATABASE_URL sets sslmode more than once")
	errCARequired     = errors.New("db-tls: DATABASE_CA_CERT is required for a TLS database connection (fail-closed); set it or use sslmode=disable")
	errCANotPEM       = errors.New("db-tls: DATABASE_CA_CERT holds no PEM certificate")
	errHostWithoutTLS = errors.New("db-tls: TLS cannot be applied to every DATABASE_URL host (fail-closed)")
)

// Set to empty in the URL given to pgx: a key the URL leaves out is read from its PGSSL* variable.
var pinnedParams = []string{"sslrootcert", "sslcert", "sslkey", "sslpassword", "sslsni", "sslnegotiation"}

func PoolConfig(databaseURL, caPEM string) (*pgxpool.Config, error) {
	if !strings.HasPrefix(databaseURL, "postgres://") && !strings.HasPrefix(databaseURL, "postgresql://") {
		return nil, errInvalidURL
	}
	// Parse errors quote the URL and its password: return the fixed text, never wrap or log them.
	u, err := url.Parse(databaseURL)
	if err != nil {
		return nil, errInvalidURL
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, errInvalidURL
	}
	modes := query["sslmode"]
	if len(modes) > 1 {
		return nil, errRepeatedMode
	}
	for _, pair := range strings.Split(u.RawQuery, "&") {
		rawKey, _, _ := strings.Cut(pair, "=")
		key, _ := url.QueryUnescape(rawKey)
		k := strings.ToLower(key)
		if (strings.HasPrefix(k, "ssl") && key != "sslmode") || k == "uselibpqcompat" {
			return nil, fmt.Errorf("db-tls: DATABASE_URL parameter %q is not allowed; TLS is configured by DATABASE_CA_CERT", key)
		}
	}

	var roots *x509.CertPool
	mode := "disable"
	if len(modes) == 0 || modes[0] != "disable" {
		if caPEM == "" {
			return nil, errCARequired
		}
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM([]byte(caPEM)) {
			return nil, errCANotPEM
		}
		mode = "verify-full"
	}

	query.Set("sslmode", mode)
	for _, key := range pinnedParams {
		query.Set(key, "")
	}
	u.RawQuery = query.Encode()
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return nil, errInvalidURL
	}
	if roots == nil {
		return cfg, nil
	}

	// pgx does not copy a TLS change to Fallbacks: a host left without one connects in plaintext.
	conn := cfg.ConnConfig
	if conn.TLSConfig == nil {
		return nil, errHostWithoutTLS
	}
	conn.TLSConfig = &tls.Config{RootCAs: roots, ServerName: conn.Host}
	for _, fb := range conn.Fallbacks {
		if fb.TLSConfig == nil {
			return nil, errHostWithoutTLS
		}
		fb.TLSConfig = &tls.Config{RootCAs: roots, ServerName: fb.Host}
	}
	return cfg, nil
}

func ConnConfig(databaseURL, caPEM string) (*pgx.ConnConfig, error) {
	cfg, err := PoolConfig(databaseURL, caPEM)
	if err != nil {
		return nil, err
	}
	return cfg.ConnConfig, nil
}

func TLS(cfg *pgx.ConnConfig) bool { return cfg.TLSConfig != nil }
