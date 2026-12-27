// Package outbound holds the HTTP transports notify POSTs through and the error classes it stores.
package outbound

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"syscall"
	"time"

	"github.com/xstockstrat/notify/internal/jscompat"
)

// ClassTimeout is the class of a request that ran into its own deadline.
const ClassTimeout = "timeout"

var (
	errBadPort        = errors.New("port is blocked")
	errRedirect       = errors.New("redirect refused")
	errConnectTimeout = errors.New("connect timeout")
	errNoFinalStatus  = errors.New("connection upgraded instead of answered")
)

var errnoNames = map[syscall.Errno]string{
	syscall.ECONNREFUSED: "ECONNREFUSED",
	syscall.ECONNRESET:   "ECONNRESET",
	syscall.ETIMEDOUT:    "ETIMEDOUT",
	syscall.EHOSTUNREACH: "EHOSTUNREACH",
	syscall.ENETUNREACH:  "ENETUNREACH",
	syscall.EPIPE:        "EPIPE",
}

// ErrorClass names a failed request with the code Node stored for it. The classes are written to
// last_error and alert texts; the error's own text can quote a URL and must not be used instead.
func ErrorClass(err error) string { return "network: " + errorCode(err) }

func errorCode(err error) string {
	var (
		errno    syscall.Errno
		dns      *net.DNSError
		hostname x509.HostnameError
		invalid  x509.CertificateInvalidError
	)
	switch {
	case errors.Is(err, errNotPublic):
		return errNotPublic.Error()
	case errors.Is(err, errConnectTimeout):
		return "UND_ERR_CONNECT_TIMEOUT"
	case errors.Is(err, jscompat.ErrHeaderControl):
		return "UND_ERR_INVALID_ARG"
	case errors.As(err, &dns):
		if dns.IsNotFound {
			return "ENOTFOUND"
		}
		return "EAI_AGAIN"
	case errors.As(err, &errno) && errnoNames[errno] != "":
		return errnoNames[errno]
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, errNoFinalStatus):
		return "UND_ERR_SOCKET"
	case errors.As(err, &hostname):
		return "ERR_TLS_CERT_ALTNAME_INVALID"
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return "CERT_HAS_EXPIRED"
	}
	return "error"
}

// Failure is the class of a request that ran under ctx's deadline. The deadline wins a tie with the
// connect limit, because it started first.
func Failure(ctx context.Context, err error) string {
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ClassTimeout
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return ClassTimeout
	}
	return ErrorClass(err)
}

// Backoff is the wait in seconds after failed attempt n: min(base*2^(n-1), limit), without jitter.
func Backoff(n int, base, limit int64) float64 {
	return math.Min(float64(base)*math.Pow(2, float64(n-1)), float64(limit))
}
