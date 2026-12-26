package delivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/telemetry"
	"github.com/xstockstrat/notify/internal/urlrule"
)

// WebhookStore is the queue table. An update that finds the row already finished changes nothing.
type WebhookStore interface {
	DueWebhooks(ctx context.Context, exclude []string, limit int) ([]repository.Delivery, error)
	WebhookDelivered(ctx context.Context, id string) error
	RetryWebhook(ctx context.Context, id string, waitSeconds float64, lastError string) error
	WebhookDead(ctx context.Context, id string, addAttempts int, lastError string) (bool, error)
}

// WebhookWorker drains notify.webhook_deliveries with at-least-once delivery.
type WebhookWorker struct {
	*runner
	cfg         Config
	store       WebhookStore
	http        Poster
	urls        *urlrule.Checker
	raiseAlert  RaiseAlert
	environment string
}

// NewWebhookWorker takes the environment name that receivers see.
func NewWebhookWorker(cfg Config, store WebhookStore, http Poster, urls *urlrule.Checker, raiseAlert RaiseAlert, environment string) *WebhookWorker {
	return &WebhookWorker{runner: newRunner(), cfg: cfg, store: store, http: http, urls: urls, raiseAlert: raiseAlert, environment: environment}
}

// Start ticks until Stop. After Stop it does nothing.
func (w *WebhookWorker) Start(ctx context.Context) { w.start(func() { w.Tick(ctx) }) }

// Stop aborts the requests in flight, whose rows stay pending. The channel closes when all work has ended.
func (w *WebhookWorker) Stop() <-chan struct{} { return w.stop() }

// Tick claims the due rows and returns without waiting for their attempts.
func (w *WebhookWorker) Tick(ctx context.Context) {
	w.once(func() {
		if err := guard(func() error { return w.claimDue(ctx) }); err != nil {
			slog.ErrorContext(ctx, "webhook tick failed", "error", errorText(err))
		}
	})
}

func (w *WebhookWorker) claimDue(ctx context.Context) error {
	free, claimed := w.slots()
	if free <= 0 {
		return nil
	}
	rows, err := w.store.DueWebhooks(ctx, claimed, free)
	if err != nil {
		return err
	}
	for _, row := range rows {
		w.claim(ctx, row.ID, func(request context.Context) { w.attempt(ctx, request, row) })
	}
	return nil
}

// errorText is for the log. A database error keeps the server's message only.
func errorText(err error) string {
	if errors.Is(err, errPanic) {
		return err.Error()
	}
	return repository.Message(err)
}

func (w *WebhookWorker) attempt(ctx, request context.Context, row repository.Delivery) {
	err := guard(func() error { return w.deliver(ctx, request, row) })
	if err == nil || w.isStopped() {
		return
	}
	slog.ErrorContext(ctx, "webhook attempt failed", "idempotencyKey", row.IdempotencyKey, "error", errorText(err))
	err = guard(func() error { return w.retry(ctx, row, "internal error", telemetry.OutcomeError) })
	if err != nil {
		slog.ErrorContext(ctx, "webhook retry could not be recorded", "idempotencyKey", row.IdempotencyKey, "error", errorText(err))
	}
}

func (w *WebhookWorker) deliver(ctx, request context.Context, row repository.Delivery) error {
	target, rejected := w.urls.CheckConfigured(ctx, w.cfg, row.CallbackURL)
	if rejected != "" {
		return w.markDead(ctx, row, 0, "url rejected: "+string(rejected))
	}
	body, err := w.body(row)
	if err != nil {
		return err
	}
	request, cancel := context.WithTimeout(request, clampTimeout(w.cfg.GetInt("webhook.request_timeout_seconds", 10)))
	defer cancel()
	resp, err := w.http.Post(request, target, map[string]string{
		"Content-Type": "application/json", "Idempotency-Key": row.IdempotencyKey,
	}, body)
	if err != nil {
		if w.isStopped() {
			return nil // the row stays pending and the attempt is not counted
		}
		// The error text may quote the URL: only its class is kept.
		class := outbound.Failure(request, err)
		if class == outbound.ClassTimeout {
			return w.retry(ctx, row, class, telemetry.OutcomeTimeout)
		}
		return w.retry(ctx, row, class, telemetry.OutcomeError)
	}
	// An answer that arrived is recorded even while stopping: the receiver has seen the event.
	status := "http " + strconv.Itoa(resp.Status)
	switch {
	case isOK(resp.Status):
		if err := w.store.WebhookDelivered(ctx, row.ID); err != nil {
			return err
		}
		telemetry.RecordDelivery(ctx, telemetry.ChannelWebhook, telemetry.OutcomeSent)
		return nil
	case resp.Status == 408, resp.Status == 429, resp.Status >= 500 && resp.Status < 600:
		return w.retry(ctx, row, status, telemetry.OutcomeHTTPError)
	case resp.Status >= 300 && resp.Status < 400:
		return w.markDead(ctx, row, 1, "redirect not followed")
	}
	return w.markDead(ctx, row, 1, status)
}

// body is the wire format receivers rely on: exactly these keys, in this order.
func (w *WebhookWorker) body(row repository.Delivery) ([]byte, error) {
	b := jscompat.AppendString([]byte(`{"event_name":`), row.EventName)
	b = jscompat.AppendString(append(b, `,"payload":{"source_service":`...), row.SourceService)
	b = jscompat.AppendString(append(b, `,"environment":`...), w.environment)
	b = jscompat.AppendString(append(b, `,"occurred_at":`...), jscompat.ISOMillis(row.CreatedAt))
	b, err := jscompat.AppendJSON(append(b, `,"data":`...), []byte(row.PayloadJSON))
	return append(b, `}}`...), err
}

func (w *WebhookWorker) retry(ctx context.Context, row repository.Delivery, lastError string, outcome telemetry.Outcome) error {
	telemetry.RecordDelivery(ctx, telemetry.ChannelWebhook, outcome)
	attempt := row.Attempts + 1
	if int64(attempt) >= positive(w.cfg.GetInt("webhook.max_attempts", 8), 8) {
		return w.markDead(ctx, row, 1, lastError)
	}
	wait := outbound.Backoff(attempt,
		positive(w.cfg.GetInt("webhook.backoff_base_seconds", 30), 30),
		positive(w.cfg.GetInt("webhook.backoff_max_seconds", 3600), 3600))
	return w.store.RetryWebhook(ctx, row.ID, wait, lastError)
}

func (w *WebhookWorker) markDead(ctx context.Context, row repository.Delivery, addAttempts int, lastError string) error {
	ended, err := w.store.WebhookDead(ctx, row.ID, addAttempts, lastError)
	if err != nil || !ended {
		return err
	}
	attempts, origin := row.Attempts+addAttempts, urlrule.DisplayOrigin(row.CallbackURL)
	// Metric and ERROR line first: they are the record if the alert below cannot be stored.
	telemetry.RecordDelivery(ctx, telemetry.ChannelWebhook, telemetry.OutcomeDead)
	slog.ErrorContext(ctx, "webhook delivery dead", "eventName", row.EventName, "origin", origin,
		"idempotencyKey", row.IdempotencyKey, "attempts", attempts, "lastError", lastError)
	err = w.raiseAlert.raise(ctx, internalAlert(categoryWebhook,
		fmt.Sprintf("Webhook delivery dead: %s → %s", row.EventName, origin),
		fmt.Sprintf("Delivery %s was given up after %s. Last error: %s.", row.IdempotencyKey, plural(attempts, "attempt", "attempts"), lastError)))
	if err != nil {
		slog.ErrorContext(ctx, "webhook dead-letter alert failed", "idempotencyKey", row.IdempotencyKey, "error", errorText(err))
	}
	return nil
}
