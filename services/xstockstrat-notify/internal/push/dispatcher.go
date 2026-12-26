// Package push copies alerts to browsers through Web Push.
package push

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/grpc/status"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/telemetry"
	"github.com/xstockstrat/notify/internal/urlrule"
	"github.com/xstockstrat/notify/internal/webpush"
)

// Fixed invariant (F-07): one failed lookup per interval is an ERROR line, the rest only count.
const lookupErrorInterval = time.Minute

type Config interface {
	GetInt(key string, def int64) int64
}

type Store interface {
	SubscriptionsOf(ctx context.Context, userIDs []string) ([]repository.Subscription, error)
	DeleteSubscription(ctx context.Context, endpoint string) (bool, error)
}

type Directory interface {
	List(ctx context.Context) ([]string, error)
}

// Poster sends one request, follows no redirect and reads the whole answer.
type Poster interface {
	Post(ctx context.Context, u urlrule.URL, header map[string]string, body []byte) (status int, err error)
}

// Keys are the three VAPID settings as deployed.
type Keys struct{ Subject, Public, Private string }

// Dispatcher is best effort: nothing it does may change the result of the emit.
type Dispatcher struct {
	cfg    Config
	store  Store
	admins Directory
	http   Poster
	vapid  *webpush.VAPID // nil disables the channel

	mu              sync.Mutex
	lastLookupError time.Time
}

// NewDispatcher fails on malformed keys. A missing value or a subject of the wrong scheme only disables
// the channel.
func NewDispatcher(cfg Config, store Store, admins Directory, http Poster, keys Keys) (*Dispatcher, error) {
	p := &Dispatcher{cfg: cfg, store: store, admins: admins, http: http}
	subject, public, private := jscompat.TrimSpace(keys.Subject), jscompat.TrimSpace(keys.Public), jscompat.TrimSpace(keys.Private)
	if subject == "" || public == "" || private == "" {
		return p, nil
	}
	vapid, err := webpush.NewVAPID(subject, public, private)
	if errors.Is(err, webpush.ErrSubject) {
		slog.Error("VAPID_SUBJECT must be a mailto: or https: URL — Web Push disabled until corrected", "subject", subject)
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	p.vapid = vapid
	slog.Info("Web Push channel enabled")
	return p, nil
}

func (p *Dispatcher) Enabled() bool { return p.vapid != nil }

// Dispatch pushes a to its target's devices, or to the admins' when it has no target, never to everyone.
func (p *Dispatcher) Dispatch(ctx context.Context, a *notifyv1.Alert) {
	// A panic here would otherwise end the process.
	defer func() {
		if r := recover(); r != nil {
			failed(ctx, a, fmt.Sprintf("panic: %v", r))
		}
	}()
	if p.vapid == nil {
		record(ctx, telemetry.OutcomeDisabled)
		return
	}
	minSeverity := min(max(p.cfg.GetInt("push.min_severity", 2), 0), 4)
	if int64(a.GetSeverity()) < minSeverity {
		record(ctx, telemetry.OutcomeGatedSeverity)
		return
	}
	audience := []string{a.GetTargetUserId()}
	if a.GetTargetUserId() == "" {
		admins, err := p.admins.List(ctx)
		if err != nil {
			record(ctx, telemetry.OutcomeAdminLookupError)
			p.reportLookupError(ctx, a, err)
			return
		}
		if len(admins) == 0 {
			record(ctx, telemetry.OutcomeNoAudience)
			return
		}
		audience = admins
	}
	subscriptions, err := p.store.SubscriptionsOf(ctx, audience)
	if err != nil {
		failed(ctx, a, repository.Message(err))
		return
	}
	if len(subscriptions) == 0 {
		record(ctx, telemetry.OutcomeNoAudience)
		return
	}
	payload := payloadOf(a)
	for _, s := range subscriptions {
		p.send(ctx, a, s, payload)
	}
}

func record(ctx context.Context, outcome telemetry.Outcome) {
	telemetry.RecordDelivery(ctx, telemetry.ChannelPush, outcome)
}

func failed(ctx context.Context, a *notifyv1.Alert, text string) {
	record(ctx, telemetry.OutcomeDispatchError)
	slog.WarnContext(ctx, "push dispatch error", "alertId", a.GetAlertId(), "channel", "push", "error", text)
}

func payloadOf(a *notifyv1.Alert) []byte {
	// Browsers collapse visible notifications with the same tag.
	tag := a.GetCategory()
	if tag == "" {
		tag = "xstockstrat"
	}
	b := []byte("{")
	for i, field := range [][2]string{
		{"title", a.GetTitle()},
		{"body", a.GetBody()},
		{"icon", "/icon-192.png"},
		{"tag", tag},
		{"url", "/accounts/notifications/" + a.GetAlertId()},
	} {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(jscompat.AppendString(b, field[0]), ':')
		b = jscompat.AppendString(b, field[1])
	}
	return append(b, '}')
}

func (p *Dispatcher) send(ctx context.Context, a *notifyv1.Alert, s repository.Subscription, payload []byte) {
	code, failure := p.post(ctx, s, payload)
	// The endpoint is a capability: only the subscription's id is logged.
	attrs := []any{"alertId", a.GetAlertId(), "subscriptionId", s.ID}
	switch {
	case code == 404 || code == 410:
		if _, err := p.store.DeleteSubscription(ctx, s.Endpoint); err != nil {
			record(ctx, telemetry.OutcomeError)
			slog.WarnContext(ctx, "failed to prune push subscription", append(attrs, "error", repository.Message(err))...)
			return
		}
		record(ctx, telemetry.OutcomePruned)
		slog.InfoContext(ctx, "pruned expired push subscription", append(attrs, "status", code)...)
	case failure != "":
		record(ctx, telemetry.OutcomeError)
		slog.WarnContext(ctx, "push channel error", append(attrs, "channel", "push", "error", failure)...)
	default:
		record(ctx, telemetry.OutcomeSent)
	}
}

// post returns the failure as a text that names no endpoint, "" for an accepted message.
func (p *Dispatcher) post(ctx context.Context, s repository.Subscription, payload []byte) (code int, failure string) {
	endpoint, err := webpush.CheckEndpoint(s.Endpoint)
	if err != nil {
		return 0, err.Error()
	}
	m, err := p.vapid.Seal(endpoint, s.P256dh, s.Auth, payload, time.Now())
	if err != nil {
		return 0, err.Error()
	}
	code, err = p.http.Post(ctx, endpoint, m.Header, m.Body)
	if err != nil {
		return 0, outbound.Failure(ctx, err)
	}
	if code < 200 || code > 299 {
		return code, fmt.Sprintf("HTTP %d", code)
	}
	return code, ""
}

func (p *Dispatcher) reportLookupError(ctx context.Context, a *notifyv1.Alert, err error) {
	p.mu.Lock()
	recent := !p.lastLookupError.IsZero() && time.Since(p.lastLookupError) < lookupErrorInterval
	if !recent {
		p.lastLookupError = time.Now()
	}
	p.mu.Unlock()
	if recent {
		return
	}
	attrs := []any{"alertId", a.GetAlertId(), "channel", "push"}
	text := err.Error()
	if s, ok := status.FromError(err); ok {
		attrs = append(attrs, "code", int(s.Code()))
		text = fmt.Sprintf("%d %s: %s", s.Code(), jscompat.GRPCStatusName(err), s.Message())
	}
	slog.ErrorContext(ctx, "push admin lookup failed — untargeted push skipped", append(attrs, "error", text)...)
}
