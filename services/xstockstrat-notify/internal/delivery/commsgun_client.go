package delivery

import (
	"context"
	"regexp"
	"strconv"
	"time"

	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/telemetry"
	"github.com/xstockstrat/notify/internal/urlrule"
)

type sendKind int

const (
	sendDelivered sendKind = iota
	sendRetry
	sendPermanent
)

// sendResult holds classes only, never a URL, a key or an error text.
type sendResult struct {
	kind       sendKind
	class      string
	outcome    telemetry.Outcome
	retryAfter int64 // seconds; 0 when the answer names none
}

// Commsgun enqueues one email at the homelab hub.
type Commsgun struct {
	cfg  Config
	http Poster
}

func NewCommsgun(cfg Config, http Poster) *Commsgun { return &Commsgun{cfg: cfg, http: http} }

type commsgunRequest struct {
	endpoint                 urlrule.URL
	appID, key, alertID      string
	recipient, subject, text string
}

// commsgunBody has a fixed key order and no sender: commsgun answers 409 to a retry whose bytes differ,
// and 422 to a field it does not know.
func commsgunBody(recipient, subject, text string) []byte {
	b := jscompat.AppendString([]byte(`{"channel":"email","to":[`), recipient)
	b = jscompat.AppendString(append(b, `],"subject":`...), subject)
	b = jscompat.AppendString(append(b, `,"text":`...), text)
	return append(b, '}')
}

func (c *Commsgun) requestTimeout() time.Duration {
	v := c.cfg.GetInt("commsgun.request_timeout_seconds", 10)
	return clampTimeout(v)
}

// clampTimeout reads a stored value <= 0 as the default and keeps the rest within 1 to 60 s.
func clampTimeout(seconds int64) time.Duration {
	if seconds <= 0 {
		seconds = 10
	}
	return time.Duration(min(seconds, 60)) * time.Second
}

// Send makes one attempt. ctx carries the worker's stop signal; the request timeout is added here.
func (c *Commsgun) Send(ctx context.Context, r commsgunRequest) sendResult {
	ctx, cancel := context.WithTimeout(ctx, c.requestTimeout())
	defer cancel()
	resp, err := c.http.Post(ctx, r.endpoint, map[string]string{
		"Content-Type":    "application/json",
		"X-Commsgun-App":  r.appID,
		"Authorization":   "Bearer " + r.key,
		"Idempotency-Key": "alert:" + r.alertID,
	}, commsgunBody(r.recipient, r.subject, r.text))
	if err != nil {
		class := outbound.Failure(ctx, err)
		if class == outbound.ClassTimeout {
			return sendResult{kind: sendRetry, class: class, outcome: telemetry.OutcomeTimeout}
		}
		return sendResult{kind: sendRetry, class: class, outcome: telemetry.OutcomeError}
	}
	result := classifyStatus(resp.Status)
	if result.kind == sendRetry {
		result.retryAfter = parseRetryAfter(resp.RetryAfter())
	}
	return result
}

func classifyStatus(status int) sendResult {
	retry := func(class string) sendResult {
		return sendResult{kind: sendRetry, class: class, outcome: telemetry.OutcomeHTTPError}
	}
	permanent := func(class string) sendResult { return sendResult{kind: sendPermanent, class: class} }
	switch {
	case isOK(status):
		return sendResult{kind: sendDelivered}
	case status == 408, status == 429:
		return retry(strconv.Itoa(status))
	case status >= 500 && status < 600:
		return retry("5xx")
	case status == 401, status == 403, status == 409, status == 413, status == 422:
		return permanent(strconv.Itoa(status))
	case status >= 300 && status < 400:
		return permanent("3xx")
	case status >= 400 && status < 500:
		return permanent("4xx")
	}
	return permanent("other")
}

var retryAfterSeconds = regexp.MustCompile(`^[0-9]{1,9}$`)

// parseRetryAfter reads integer seconds only; any other form is ignored.
func parseRetryAfter(value string) int64 {
	text := jscompat.TrimSpace(value)
	if !retryAfterSeconds.MatchString(text) {
		return 0
	}
	seconds, _ := strconv.ParseInt(text, 10, 64)
	return seconds
}
