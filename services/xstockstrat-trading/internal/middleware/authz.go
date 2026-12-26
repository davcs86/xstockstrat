package middleware

import (
	"context"
	"strconv"

	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

// AdminScope is the platform-wide admin bitmask (0x04) — must match the Python _ADMIN
// (xstockstrat-agent/app/scopes.py) and adminScope in xstockstrat-config (internal/authz/authz.go).
const AdminScope = 0x04

// TradingScope is the platform-wide trading bitmask (0x08) — must match the Python _TRADING
// (xstockstrat-agent/app/scopes.py) and the UI TRADING (xstockstrat-ui src/lib/auth.ts).
const TradingScope = 0x08

// hasScope reports whether the caller's access-scope carries bit; a non-numeric or empty scope has none.
func hasScope(ctx context.Context, bit int) bool {
	scope, err := strconv.Atoi(FromContext(ctx).AccessScope)
	return err == nil && scope&bit != 0
}

// RequireAdminScope returns PermissionDenied when the caller's access-scope lacks the admin bit.
func RequireAdminScope(ctx context.Context) error {
	if !hasScope(ctx, AdminScope) {
		return grpcstatus.Errorf(codes.PermissionDenied, "admin scope required")
	}
	return nil
}

// RequireTradingScope returns PermissionDenied when the caller's access-scope lacks the trading bit.
func RequireTradingScope(ctx context.Context) error {
	if !hasScope(ctx, TradingScope) {
		return grpcstatus.Errorf(codes.PermissionDenied, "trading scope required for a live account")
	}
	return nil
}
