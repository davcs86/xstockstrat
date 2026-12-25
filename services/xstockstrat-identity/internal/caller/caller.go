// Package caller reads who is calling: the propagated identity headers and the mTLS peer.
package caller

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

const (
	HeaderUserID      = "x-user-id"
	HeaderAccessScope = "x-access-scope"
	HeaderTraceID     = "x-trace-id"
)

const adminScope = 0x04

// First returns the header's value, or "". Repeated lines are one comma-joined value, a line wrapped
// in space is dropped, and one illegal character voids the header: reading more would grant access.
func First(md metadata.MD, key string) string {
	lines := make([]string, 0, 1)
	for _, line := range md.Get(key) {
		if strings.Trim(line, " \t") == line && !strings.ContainsFunc(line, isControl) {
			lines = append(lines, line)
		}
	}
	value := strings.Join(lines, ", ")
	if strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r > 0x7e }) {
		return ""
	}
	return value
}

func isControl(r rune) bool { return (r < 0x20 && r != '\t') || r == 0x7f }

func UserID(md metadata.MD) string { return First(md, HeaderUserID) }

// HasAdminScope reads the scope's leading integer ("4,0" is 4) as a 32-bit mask. It fails closed.
func HasAdminScope(md metadata.MD) bool {
	text := strings.TrimLeft(First(md, HeaderAccessScope), " ")
	end := 0
	if end < len(text) && (text[end] == '+' || text[end] == '-') {
		end++
	}
	digits := end
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if end == digits {
		return false
	}
	scope, _ := strconv.ParseFloat(text[:end], 64)
	if math.IsInf(scope, 0) {
		return false
	}
	return uint32(int64(math.Mod(scope, 1<<32)))&adminScope != 0
}

// PeerDNSNames returns the verified peer leaf's DNS SANs, nil for an unverified peer.
func PeerDNSNames(ctx context.Context) []string {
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

// HasPeerSAN is exact membership, never a prefix match.
func HasPeerSAN(ctx context.Context, allowed ...string) bool {
	return slices.ContainsFunc(PeerDNSNames(ctx), func(name string) bool { return slices.Contains(allowed, name) })
}
