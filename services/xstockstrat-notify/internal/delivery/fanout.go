package delivery

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/types/known/structpb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/alert"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/telemetry"
)

// CommsgunQueue is the part of the commsgun worker that dispatch needs.
type CommsgunQueue interface {
	Enqueue(ctx context.Context, alertID, recipient string, e email.Email) error
	KeyKind() email.KeyKind
	Route() email.Route
}

// Fanout copies qualifying alerts to Slack and email. It is best effort: nothing it does may change the
// result of the emit.
type Fanout struct {
	cfg      Config
	slack    *Slack
	sendgrid *SendGrid
	commsgun CommsgunQueue

	mu    sync.Mutex
	dedup map[[sha256.Size]byte]int64 // content hash to the time it was admitted, in ms
}

func NewFanout(cfg Config, slack *Slack, sendgrid *SendGrid, commsgun CommsgunQueue) *Fanout {
	return &Fanout{cfg: cfg, slack: slack, sendgrid: sendgrid, commsgun: commsgun, dedup: map[[sha256.Size]byte]int64{}}
}

// Admit decides whether a goes out. It runs before the emit returns, so that of two identical alerts the
// first one always wins; the returned function does the sending and is nil when there is nothing to send.
func (f *Fanout) Admit(ctx context.Context, a *notifyv1.Alert) (send func(context.Context)) {
	defer f.contain(ctx, a)
	admitted, err := f.admit(ctx, a)
	if err != nil {
		f.failed(ctx, a, err)
		return nil
	}
	if !admitted {
		return nil
	}
	return func(ctx context.Context) {
		defer f.contain(ctx, a)
		f.send(ctx, a)
	}
}

// contain must be deferred: a panic here would otherwise end the process.
func (f *Fanout) contain(ctx context.Context, a *notifyv1.Alert) {
	if p := recover(); p != nil {
		f.failed(ctx, a, fmt.Errorf("panic: %v", p))
	}
}

func (f *Fanout) failed(ctx context.Context, a *notifyv1.Alert, err error) {
	telemetry.RecordDelivery(ctx, telemetry.ChannelFanout, telemetry.OutcomeDispatchError)
	slog.WarnContext(ctx, "fanout dispatch error", "alertId", a.GetAlertId(), "error", err.Error())
}

func (f *Fanout) admit(ctx context.Context, a *notifyv1.Alert) (bool, error) {
	minSeverity := min(max(f.cfg.GetInt("fanout.min_severity", 2), 0), 4)
	if int64(a.GetSeverity()) < minSeverity {
		telemetry.RecordDelivery(ctx, telemetry.ChannelFanout, telemetry.OutcomeGatedSeverity)
		return false, nil
	}
	conviction, err := convictionOf(a)
	if err != nil {
		return false, err
	}
	// An alert without a numeric conviction is gated by severity alone.
	if conviction != nil && *conviction < f.cfg.GetFloat("fanout.min_confidence_threshold", 0.7) {
		telemetry.RecordDelivery(ctx, telemetry.ChannelFanout, telemetry.OutcomeGatedConviction)
		return false, nil
	}
	key, err := contentHash(a)
	if err != nil {
		return false, err
	}
	if f.seen(key, float64(f.cfg.GetInt("fanout.dedup_window_seconds", 300))*1000) {
		telemetry.RecordDelivery(ctx, telemetry.ChannelFanout, telemetry.OutcomeDeduped)
		return false, nil
	}
	return true, nil
}

func convictionOf(a *notifyv1.Alert) (*float64, error) {
	raw := a.GetContext().GetFields()["conviction"]
	if jscompat.IsNullish(raw) {
		return nil, nil
	}
	conviction, err := jscompat.ToNumber(raw)
	if err != nil || math.IsNaN(conviction) || math.IsInf(conviction, 0) {
		return nil, err
	}
	return &conviction, nil
}

// contentHash leaves the severity out: the same message at another severity is a repeat.
func contentHash(a *notifyv1.Alert) ([sha256.Size]byte, error) {
	parts := []string{a.GetCategory(), a.GetSourceService(), a.GetTitle(), a.GetBody()}
	for _, key := range []string{"symbol", "trigger_type", "strategy_id"} {
		value := a.GetContext().GetFields()[key]
		if jscompat.IsNullish(value) {
			continue
		}
		text, err := jscompat.ToString(value)
		if err != nil {
			return [sha256.Size]byte{}, err
		}
		parts = append(parts, key+"="+text)
	}
	return sha256.Sum256([]byte(strings.Join(parts, "|"))), nil
}

// seen forgets everything older than the window first, so the map cannot grow without bound. A repeat
// does not extend the window.
func (f *Fanout) seen(key [sha256.Size]byte, windowMillis float64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now().UnixMilli()
	for k, at := range f.dedup {
		if float64(at) < float64(now)-windowMillis {
			delete(f.dedup, k)
		}
	}
	if _, repeated := f.dedup[key]; repeated {
		return true
	}
	f.dedup[key] = now
	return false
}

func (f *Fanout) send(ctx context.Context, a *notifyv1.Alert) {
	p := payloadOf(a)
	f.slack.send(ctx, p, a.GetAlertId())
	f.sendEmail(ctx, a, email.Render(p))
}

func payloadOf(a *notifyv1.Alert) email.Payload {
	p := email.Payload{
		Source:    a.GetSourceService(),
		Severity:  alert.SeverityName(a.GetSeverity()),
		Title:     a.GetTitle(),
		Body:      a.GetBody(),
		Timestamp: jscompat.ISOMillis(a.GetCreatedAt().AsTime()),
	}
	if symbol, isString := a.GetContext().GetFields()["symbol"].GetKind().(*structpb.Value_StringValue); isString {
		p.Symbol = symbol.StringValue
	}
	// Admission already failed on a value that cannot be converted.
	p.Conviction, _ = convictionOf(a)
	return p
}

// sendEmail sends at most one email per alert: through SendGrid now, or as one outbox row for commsgun.
func (f *Fanout) sendEmail(ctx context.Context, a *notifyv1.Alert, e email.Email) {
	if a.GetCategory() == CategoryCommsgun {
		return
	}
	mode, settings := email.ReadMode(f.cfg), email.ReadSettings(f.cfg)
	switch email.DispatchAction(mode, settings.BaseSet(), f.commsgun.KeyKind()) {
	case email.ActionUnconfigured:
		telemetry.RecordDelivery(ctx, telemetry.ChannelCommsgun, telemetry.OutcomeUnconfigured)
		return
	case email.ActionQueue:
		err := f.commsgun.Enqueue(ctx, a.GetAlertId(), settings.To, e)
		if err == nil {
			telemetry.RecordDelivery(ctx, telemetry.ChannelCommsgun, telemetry.OutcomeQueued)
			return
		}
		// The error text can quote the row: only the alert id and the channel are logged.
		telemetry.RecordDelivery(ctx, telemetry.ChannelCommsgun, telemetry.OutcomeEnqueueError)
		slog.WarnContext(ctx, "fanout channel error", "alertId", a.GetAlertId(), "channel", "commsgun", "error", "enqueue failed")
		if mode != email.ModeAuto {
			return // a pinned commsgun mode never uses SendGrid
		}
	}
	if f.sendgrid.Enabled() {
		f.sendgrid.Send(ctx, e, a.GetAlertId())
	}
}
