package testdata

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"google.golang.org/grpc/credentials"
)

// CA is a throwaway certificate authority: tests never need the repository's dev certificates.
type CA struct {
	PEM  string
	Pool *x509.CertPool
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// NewCA panics on failure: a TestMain has no *testing.T.
func NewCA() *CA {
	key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "xstockstrat-test-ca"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der := must(x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key))
	ca := &CA{PEM: encode("CERTIFICATE", der), cert: must(x509.ParseCertificate(der)), key: key, Pool: x509.NewCertPool()}
	ca.Pool.AddCert(ca.cert)
	return ca
}

func encode(kind string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der}))
}

// Leaf issues a certificate for the DNS names, usable as a server and as a client.
func (ca *CA) Leaf(dnsNames ...string) (certPEM, keyPEM string) {
	key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	template := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "leaf"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		DNSNames: dnsNames,
	}
	der := must(x509.CreateCertificate(rand.Reader, template, ca.cert, &key.PublicKey, ca.key))
	return encode("CERTIFICATE", der), encode("EC PRIVATE KEY", must(x509.MarshalECPrivateKey(key)))
}

// UseAs makes the process present a leaf for dnsName wherever it loads MTLS_*.
func (ca *CA) UseAs(t *testing.T, dnsName string) {
	t.Helper()
	certPEM, keyPEM := ca.Leaf(dnsName)
	t.Setenv("MTLS_CERT", certPEM)
	t.Setenv("MTLS_KEY", keyPEM)
	t.Setenv("MTLS_CA_CERT", ca.PEM)
}

// ClientOf is what a peer whose certificate carries dnsNames dials this service with.
func (ca *CA) ClientOf(dnsNames ...string) credentials.TransportCredentials {
	certPEM, keyPEM := ca.Leaf(dnsNames...)
	return credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{must(tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)))},
		RootCAs:      ca.Pool, ServerName: "xstockstrat-identity", MinVersion: tls.VersionTLS12,
	})
}
