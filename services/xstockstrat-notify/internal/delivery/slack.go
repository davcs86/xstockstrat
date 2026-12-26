package delivery

import (
	"context"
	"log/slog"
	"time"

	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/telemetry"
	"github.com/xstockstrat/notify/internal/urlrule"
)

// Fixed invariant (F-07): the limit of one Slack or SendGrid request.
const fanoutTimeout = 3 * time.Second

// Slack posts to an incoming webhook. The URL is a secret and never appears in a log or an error.
type Slack struct {
	configured bool
	url        urlrule.URL
	valid      bool
	http       Follower
}

// NewSlack is disabled by an empty URL. One that does not parse fails every send, not the boot.
func NewSlack(webhookURL string, http Follower) *Slack {
	webhookURL = jscompat.TrimSpace(webhookURL)
	s := &Slack{configured: webhookURL != "", http: http}
	s.url, s.valid = urlrule.Parse(webhookURL)
	return s
}

func (s *Slack) send(ctx context.Context, p email.Payload, alertID string) {
	if !s.configured {
		return
	}
	if !s.valid {
		reportFanoutFailure(ctx, telemetry.ChannelSlack, alertID, "invalid URL")
		return
	}
	body := append(jscompat.AppendString([]byte(`{"text":`), slackText(p)), '}')
	postFanout(ctx, s.http, telemetry.ChannelSlack, s.url, map[string]string{"Content-Type": "application/json"}, body, alertID)
}

func slackText(p email.Payload) string {
	text := "[" + p.Severity + "] " + p.Title
	if p.Symbol != "" {
		text += " (" + p.Symbol + ")"
	}
	text += "\n" + p.Body
	if p.Conviction != nil {
		text += "\nconviction: " + jscompat.FormatNumber(*p.Conviction)
	}
	return text + "\nsource: " + p.Source + " · " + p.Timestamp
}

// postFanout sends once, records the outcome and reports whether the answer was a 2xx.
func postFanout(ctx context.Context, http Follower, channel telemetry.Channel, u urlrule.URL, header map[string]string, body []byte, alertID string) bool {
	ctx, cancel := context.WithTimeout(ctx, fanoutTimeout)
	defer cancel()
	resp, err := http.PostFollow(ctx, u, header, body)
	switch {
	case err != nil:
		reportFanoutFailure(ctx, channel, alertID, outbound.Failure(ctx, err))
		return false
	case !isOK(resp.Status):
		telemetry.RecordDelivery(ctx, channel, telemetry.OutcomeHTTPError)
		logChannelError(ctx, channel, alertID, httpStatus(resp.Status))
		return false
	}
	telemetry.RecordDelivery(ctx, channel, telemetry.OutcomeSent)
	return true
}

func reportFanoutFailure(ctx context.Context, channel telemetry.Channel, alertID, class string) {
	outcome := telemetry.OutcomeError
	if class == outbound.ClassTimeout {
		outcome = telemetry.OutcomeTimeout
	}
	telemetry.RecordDelivery(ctx, channel, outcome)
	logChannelError(ctx, channel, alertID, class)
}

func logChannelError(ctx context.Context, channel telemetry.Channel, alertID, text string) {
	slog.WarnContext(ctx, "fanout channel error", "alertId", alertID, "channel", string(channel), "error", text)
}
