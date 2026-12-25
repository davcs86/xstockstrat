package authz

import (
	"slices"
	"strings"

	"github.com/xstockstrat/config/internal/jsvalue"
)

const adminScope = 0x04

// Admin reports the ADMIN bit of x-access-scope, parsed as parseInt does; it fails closed.
func (c Caller) Admin() bool {
	return jsvalue.ToInt32(jsvalue.ParseInt(c.Scope))&adminScope != 0
}

// BoundReadUserID is the scope GetConfig and ListKeys read: a non-admin asking for another user reads
// its own rows. A caller without an identity and an empty body id are left alone.
func (c Caller) BoundReadUserID(bodyUserID string) string {
	if c.UserID != "" && !c.Admin() && bodyUserID != "" && bodyUserID != c.UserID {
		return c.UserID
	}
	return bodyUserID
}

type writeGrant struct {
	callerID  string
	namespace string
	key       string
	// targets are the only values the caller may write: escalation, never release.
	targets []string
	peerSAN string
}

var internalWriteGrants = []writeGrant{
	{
		callerID:  "trading-reconciliation-poller",
		namespace: "platform",
		key:       "trading_state",
		targets:   []string{"REDUCE_ONLY", "HALTED"},
		// Must equal the leaf SAN scripts/gen-dev-certs.sh mints; any other form denies the escalation.
		peerSAN: "xstockstrat-trading",
	},
}

// InternalWriteGranted needs both the x-internal-caller value and the grant's exact peer SAN: the
// header alone is spoofable (PLAT-21).
func (c Caller) InternalWriteGranted(namespace, key, target string) bool {
	if c.Internal == "" {
		return false
	}
	return slices.ContainsFunc(internalWriteGrants, func(g writeGrant) bool {
		return g.callerID == c.Internal && g.namespace == namespace && g.key == key &&
			slices.Contains(g.targets, target) && slices.Contains(c.SANs, g.peerSAN)
	})
}

type secretGrant struct {
	callerID    string
	namespace   string
	keys        []string
	keyPrefixes []string
	peerSAN     string
}

func (g secretGrant) covers(namespace, key string) bool {
	return g.namespace == namespace && (slices.Contains(g.keys, key) ||
		slices.ContainsFunc(g.keyPrefixes, func(p string) bool { return strings.HasPrefix(key, p) }))
}

var secretGrants = []secretGrant{
	{
		callerID:  "marketdata",
		namespace: "marketdata",
		keys:      []string{"alpaca.api_key", "alpaca.api_secret", "fmp.api_key", "finnhub.api_key"},
		peerSAN:   "xstockstrat-marketdata",
	},
	{
		callerID:    "ingest",
		namespace:   "ingest",
		keyPrefixes: []string{"mcp_credential."},
		peerSAN:     "xstockstrat-ingest",
	},
	{
		callerID:  "notify",
		namespace: "notify",
		keys:      []string{"commsgun.app_key"},
		peerSAN:   "xstockstrat-notify",
	},
	{
		callerID:  "ui",
		namespace: "ui",
		keys:      []string{"oidc.client_secret"},
		peerSAN:   "xstockstrat-ui",
	},
}

// The reasons SecretDenialReason gives, for the log only.
const (
	ReasonNoCallerHeader  = "no_caller_header"
	ReasonUnknownCaller   = "unknown_caller"
	ReasonKeyNotGranted   = "key_not_granted"
	ReasonPeerSANMismatch = "peer_san_mismatch"
)

// SecretDenialReason is why the caller may not resolve the secret, or "" when it may.
func (c Caller) SecretDenialReason(namespace, key string) string {
	if c.Internal == "" {
		return ReasonNoCallerHeader
	}
	known, covered := false, false
	for _, g := range secretGrants {
		if g.callerID != c.Internal {
			continue
		}
		known = true
		if !g.covers(namespace, key) {
			continue
		}
		covered = true
		if slices.Contains(c.SANs, g.peerSAN) {
			return ""
		}
	}
	switch {
	case !known:
		return ReasonUnknownCaller
	case !covered:
		return ReasonKeyNotGranted
	default:
		return ReasonPeerSANMismatch
	}
}

// Relative strips a leading "<namespace>." from key.
func Relative(namespace, key string) string {
	return strings.TrimPrefix(key, namespace+".")
}
