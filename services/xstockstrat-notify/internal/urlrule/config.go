package urlrule

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Fixed invariant (F-07): at most one malformed-allowlist WARN in this window.
const malformedWarnInterval = time.Minute

// Config is the live config the rule reads on every check.
type Config interface {
	GetString(key, def string) string
}

// Checker applies the rule with the configured allowlist. One instance is shared by the RPC and the
// worker, so that the WARN is limited across both.
type Checker struct {
	mu       sync.Mutex
	lastWarn time.Time
}

// CheckConfigured reads webhook.allowed_origins on every call: an origin an operator removes must stop
// deliveries already queued.
func (c *Checker) CheckConfigured(ctx context.Context, cfg Config, raw string) (URL, Reason) {
	allowed := cfg.GetString("webhook.allowed_origins", "")
	if _, malformed := ParseAllowedOrigins(allowed); malformed > 0 && c.shouldWarn() {
		slog.WarnContext(ctx, "webhook.allowed_origins has malformed entries — they match nothing", "malformed", malformed)
	}
	return Check(raw, allowed)
}

func (c *Checker) shouldWarn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if !c.lastWarn.IsZero() && now.Sub(c.lastWarn) < malformedWarnInterval {
		return false
	}
	c.lastWarn = now
	return true
}
