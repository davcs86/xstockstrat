// Package authz decides who the caller of an IngestService method is and what the method allows them.
package authz

import (
	"context"
	"slices"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"

	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

const (
	systemOwner    = "system"
	systemGrantSAN = "xstockstrat-analysis"
)

type policy int

const (
	open policy = iota + 1 // the handler applies its own check, if any
	ownerScoped
)

// policies names every IngestService method; one that is missing here is refused.
var policies = map[string]policy{
	"TriggerBackfill":     open,
	"GetBackfillStatus":   open,
	"ListBackfillJobs":    open,
	"CancelBackfill":      open,
	"NormalizeRawData":    open,
	"IngestSignal":        ownerScoped,
	"QuerySignals":        ownerScoped,
	"ListSignalSources":   ownerScoped,
	"ManageSignalSource":  ownerScoped,
	"ListTemplates":       ownerScoped,
	"ManageTemplate":      ownerScoped,
	"InstantiateTemplate": ownerScoped,
}

// systemGrants maps an x-internal-caller to the methods it may call as the system owner. The header
// alone is forgeable: the verified peer certificate must also carry systemGrantSAN.
var systemGrants = map[string][]string{
	"analysis-fundsignal":  {"ManageSignalSource", "IngestSignal"},
	"analysis-system-read": {"QuerySignals", "ListSignalSources"},
}

type ownerKey struct{}

// Gate applies the method's policy before the handler runs and records the owner in the context.
func Gate(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	method, ours := strings.CutPrefix(info.FullMethod, middleware.ServicePrefix)
	if !ours {
		return handler(ctx, req)
	}
	switch policies[method] {
	case open:
	case ownerScoped:
		owner, err := resolveOwner(ctx, method)
		if err != nil {
			return nil, err
		}
		ctx = context.WithValue(ctx, ownerKey{}, owner)
	default:
		return nil, middleware.Errorf(codes.PermissionDenied, "method %s has no access policy", method)
	}
	return handler(ctx, req)
}

// Owner is the caller an owner-scoped method runs as. Calling it from an open method is a bug.
func Owner(ctx context.Context) string { return ctx.Value(ownerKey{}).(string) }

// UserID is the inbound x-user-id, "" when absent.
func UserID(ctx context.Context) string { return header(ctx, middleware.HeaderUserID) }

func header(ctx context.Context, key string) string {
	md, _ := metadata.FromIncomingContext(ctx)
	if v := md.Get(key); len(v) > 0 {
		return v[len(v)-1]
	}
	return ""
}

func resolveOwner(ctx context.Context, method string) (string, error) {
	user := UserID(ctx)
	switch {
	case user == "":
		return "", middleware.Errorf(codes.Unauthenticated, "x-user-id required")
	case user != systemOwner:
		return user, nil
	case slices.Contains(systemGrants[header(ctx, middleware.HeaderInternalCaller)], method) && peerHasSAN(ctx, systemGrantSAN):
		return systemOwner, nil
	}
	return "", middleware.Errorf(codes.PermissionDenied, "x-user-id '%s' is not granted %s", systemOwner, method)
}

// peerHasSAN reports whether the verified mTLS peer certificate carries exactly this DNS name. It
// fails closed when any link is missing.
func peerHasSAN(ctx context.Context, name string) bool {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return false
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 || len(info.State.VerifiedChains[0]) == 0 {
		return false
	}
	return slices.Contains(info.State.VerifiedChains[0][0].DNSNames, name)
}

const adminScopeBit = 2 // x-access-scope & 0x04

// IsAdmin reads the ADMIN bit of the propagated x-access-scope; anything but a whole number is no scope.
func IsAdmin(ctx context.Context) bool {
	scope, ok := pycompat.ParseInt(header(ctx, middleware.HeaderAccessScope))
	return ok && scope.Bit(adminScopeBit) == 1
}

// ForeignOwner returns the owner_user_id an ADMIN asks to read, or "" when the caller reads their own
// data: a selector from anyone else is ignored, not refused.
func ForeignOwner(ctx context.Context, owner, requested string) string {
	if requested == owner || !IsAdmin(ctx) {
		return ""
	}
	return requested
}
