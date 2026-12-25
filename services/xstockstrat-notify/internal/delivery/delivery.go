// Package delivery carries alerts out of the platform: Slack, email through SendGrid or commsgun, and
// the outbound webhook queue.
package delivery

import (
	"context"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/urlrule"
)

// Config is the live config every decision reads at the moment it is taken; nothing here caches a value.
type Config interface {
	GetString(key, def string) string
	GetInt(key string, def int64) int64
	GetFloat(key string, def float64) float64
}

// Poster sends one request and never follows a redirect.
type Poster interface {
	Post(ctx context.Context, u urlrule.URL, header map[string]string, body []byte) (outbound.Response, error)
}

// Follower sends a request and follows redirects.
type Follower interface {
	PostFollow(ctx context.Context, u urlrule.URL, header map[string]string, body []byte) (outbound.Response, error)
}

// RaiseAlert stores and fans out an alert of notify's own.
type RaiseAlert func(ctx context.Context, req *notifyv1.EmitAlertRequest) error

const (
	// CategoryCommsgun is reserved: an alert about commsgun is never emailed, or a failure would loop.
	CategoryCommsgun = "commsgun"
)

func isOK(status int) bool { return status >= 200 && status < 300 }
