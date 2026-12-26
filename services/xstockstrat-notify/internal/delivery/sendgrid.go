package delivery

import (
	"context"
	"strconv"

	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/telemetry"
	"github.com/xstockstrat/notify/internal/urlrule"
)

const sendgridURL = "https://api.sendgrid.com/v3/mail/send"

type SendGrid struct {
	cfg    Config
	apiKey string
	url    urlrule.URL
	http   Follower
}

func NewSendGrid(cfg Config, apiKey string, http Follower) *SendGrid {
	u, _ := urlrule.Parse(sendgridURL)
	return &SendGrid{cfg: cfg, apiKey: jscompat.TrimSpace(apiKey), url: u, http: http}
}

// HasCredential is not Enabled: email is still off while an address key is empty.
func (s *SendGrid) HasCredential() bool { return s.apiKey != "" }

func (s *SendGrid) Enabled() bool {
	_, _, ok := s.target()
	return ok
}

// target is read per decision, so an address change needs no restart.
func (s *SendGrid) target() (from, to string, ok bool) {
	if s.apiKey == "" {
		return "", "", false
	}
	from = s.cfg.GetString("fanout.sendgrid_from_email", "")
	to = s.cfg.GetString("fanout.sendgrid_to_email", "")
	return from, to, from != "" && to != ""
}

// Send makes one attempt and reports whether SendGrid accepted it.
func (s *SendGrid) Send(ctx context.Context, e email.Email, alertID string) bool {
	from, to, ok := s.target()
	if !ok {
		return false
	}
	b := jscompat.AppendString([]byte(`{"personalizations":[{"to":[{"email":`), to)
	b = jscompat.AppendString(append(b, `}]}],"from":{"email":`...), from)
	b = jscompat.AppendString(append(b, `},"subject":`...), e.Subject)
	b = jscompat.AppendString(append(b, `,"content":[{"type":"text/plain","value":`...), e.Text)
	b = append(b, `}]}`...)
	header := map[string]string{"Authorization": "Bearer " + s.apiKey, "Content-Type": "application/json"}
	return postFanout(ctx, s.http, telemetry.ChannelSendGrid, s.url, header, b, alertID)
}

func httpStatus(status int) string { return "HTTP " + strconv.Itoa(status) }
