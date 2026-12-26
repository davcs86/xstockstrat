package email

import (
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/urlrule"
)

type Mode string

const (
	ModeAuto     Mode = "auto"
	ModeCommsgun Mode = "commsgun"
	ModeSendGrid Mode = "sendgrid"
)

// KeyKind is what is known about the commsgun app key.
type KeyKind string

const (
	KeyPresent KeyKind = "key"
	KeyAbsent  KeyKind = "absent"
	KeyUnknown KeyKind = "unknown"
)

// Action is what dispatch does with a qualifying alert's email.
type Action string

const (
	ActionSendGrid     Action = "sendgrid"
	ActionQueue        Action = "queue"
	ActionUnconfigured Action = "unconfigured"
)

// Route is what a worker tick does with pending rows.
type Route string

const (
	RouteAttempt           Route = "attempt"
	RouteHold              Route = "hold"
	RouteRerouteLost       Route = "reroute_lost"
	RouteRerouteDeliberate Route = "reroute_deliberate"
)

// Config is the live config the provider decisions read.
type Config interface {
	GetString(key, def string) string
}

// Settings is the base configuration: commsgun can be addressed only when all three are non-empty.
type Settings struct {
	Endpoint urlrule.URL
	URL      string // as configured; "" when it fails the URL rule
	AppID    string
	To       string
}

func (s Settings) BaseSet() bool { return s.URL != "" && s.AppID != "" && s.To != "" }

// ReadMode reads anything other than the two pinned values as auto.
func ReadMode(cfg Config) Mode {
	switch stored := Mode(cfg.GetString("fanout.email_provider", "auto")); stored {
	case ModeCommsgun, ModeSendGrid:
		return stored
	}
	return ModeAuto
}

// ReadSettings reads a URL that fails the URL rule as unset: the bearer key goes with every enqueue.
func ReadSettings(cfg Config) Settings {
	raw := jscompat.TrimSpace(cfg.GetString("commsgun.enqueue_url", ""))
	s := Settings{
		AppID: jscompat.TrimSpace(cfg.GetString("commsgun.app_id", "")),
		To:    jscompat.TrimSpace(cfg.GetString("commsgun.to_email", "")),
	}
	if endpoint, reason := urlrule.CheckHTTPS(raw); reason == "" {
		s.Endpoint, s.URL = endpoint, raw
	}
	return s
}

func DispatchAction(mode Mode, baseSet bool, key KeyKind) Action {
	switch {
	case mode == ModeSendGrid:
		return ActionSendGrid
	case mode == ModeCommsgun && baseSet:
		return ActionQueue
	case mode == ModeCommsgun:
		return ActionUnconfigured
	case baseSet && key == KeyPresent:
		return ActionQueue
	}
	return ActionSendGrid
}

func WorkerRoute(mode Mode, baseSet bool, key KeyKind) Route {
	switch {
	case mode == ModeCommsgun:
		return RouteAttempt
	case mode == ModeSendGrid:
		return RouteRerouteDeliberate
	case !baseSet || key == KeyAbsent:
		// Without the base the key state is irrelevant: hold applies only once commsgun is set up.
		return RouteRerouteLost
	case key == KeyPresent:
		return RouteAttempt
	}
	return RouteHold
}
