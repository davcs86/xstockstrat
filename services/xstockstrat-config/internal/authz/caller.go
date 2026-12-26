// Package authz decides what a config caller may read and write. Entry points authenticate and set
// x-access-scope; this service only checks roles, identities and mTLS peers.
package authz

import (
	"context"
	"strings"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

const (
	headerAccessScope    = "x-access-scope"
	headerUserID         = "x-user-id"
	headerInternalCaller = "x-internal-caller"
	headerTraceID        = "x-trace-id"
)

// Caller is everything a decision may depend on, read once per call.
type Caller struct {
	Scope    string
	UserID   string
	Internal string
	TraceID  string
	SANs     []string // DNS SANs of the verified mTLS peer leaf
}

func FromContext(ctx context.Context) Caller {
	md, _ := metadata.FromIncomingContext(ctx)
	return Caller{
		Scope:    header(md, headerAccessScope),
		UserID:   header(md, headerUserID),
		Internal: header(md, headerInternalCaller),
		TraceID:  header(md, headerTraceID),
		SANs:     peerDNSNames(ctx),
	}
}

// header drops a value that starts or ends with white space and joins the rest, so a padded or repeated
// header grants exactly what it did behind the Node HTTP/2 stack.
func header(md metadata.MD, name string) string {
	var kept []string
	for _, v := range md.Get(name) {
		if strings.Trim(v, " \t") == v {
			kept = append(kept, v)
		}
	}
	return strings.Join(kept, ", ")
}

// peerDNSNames is nil when any link to a verified leaf is missing.
func peerDNSNames(ctx context.Context) []string {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 || len(info.State.VerifiedChains[0]) == 0 {
		return nil
	}
	return info.State.VerifiedChains[0][0].DNSNames
}
