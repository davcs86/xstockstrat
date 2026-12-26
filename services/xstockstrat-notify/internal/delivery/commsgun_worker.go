package delivery

import (
	"context"
	"log/slog"
	"sync"
	"time"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/outbound"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/telemetry"
)

const (
	// A larger backlog is covered by the following ticks.
	sweepBatch = 100
	// A standing incident is alerted when it starts and again each time this much time has passed.
	incidentRepeat = 24 * time.Hour
)

// Values of the outbox columns reroute_reason, state and fallback.
const (
	rerouteDeliberate = "deliberate"
	rerouteLostConfig = "lost_config"
	stateUndelivered  = "undelivered"
	stateRerouted     = "rerouted"
	fallbackSendGrid  = "sendgrid"
	fallbackNone      = "none"
)

// OutboxStore is the commsgun queue table. An update that finds the row already finished changes nothing.
type OutboxStore interface {
	EnqueueEmail(ctx context.Context, alertID, recipient, subject, text string) error
	SweepEmails(ctx context.Context, exclude []string, limit int) ([]repository.SweptEmail, error)
	StampEscalated(ctx context.Context, ids []string) error
	PendingEmails(ctx context.Context) (int, error)
	DueEmails(ctx context.Context, exclude []string, limit int) ([]repository.QueuedEmail, error)
	EmailDelivered(ctx context.Context, id string) error
	RetryEmail(ctx context.Context, id string, waitSeconds float64, errorClass string) error
	EmailRerouted(ctx context.Context, id, reason, fallback string) (bool, error)
	EmailUndelivered(ctx context.Context, id, fallback string, addAttempts int, errorClass string) (bool, error)
	EmailFallbackSent(ctx context.Context, id string) error
}

// KeySource is what the worker asks of the commsgun app key.
type KeySource interface {
	State() (kind email.KeyKind, value string)
	Failures() (count int, statusClass string)
}

// CommsgunWorker drains notify.email_outbox. Its errors are logged as a SQLSTATE or a fixed word, because
// a server message can quote a row.
type CommsgunWorker struct {
	*runner
	cfg        Config
	store      OutboxStore
	key        KeySource
	client     *Commsgun
	sendgrid   *SendGrid
	raiseAlert RaiseAlert

	appMu     sync.Mutex
	lastAppID string

	// Read and written by the tick only. One alert per drain: set by the sweep, cleared when the route
	// leaves that reroute.
	drainAlerted map[string]bool
	// When each standing incident was last alerted; zero while its condition does not hold.
	pinnedAlertedAt, stalledAlertedAt time.Time
}

func NewCommsgunWorker(cfg Config, store OutboxStore, key KeySource, client *Commsgun, sendgrid *SendGrid, raiseAlert RaiseAlert) *CommsgunWorker {
	return &CommsgunWorker{
		runner: newRunner(), cfg: cfg, store: store, key: key, client: client, sendgrid: sendgrid,
		raiseAlert: raiseAlert, drainAlerted: map[string]bool{},
	}
}

// Start ticks until Stop. After Stop it does nothing.
func (w *CommsgunWorker) Start(ctx context.Context) { w.start(func() { w.Tick(ctx) }) }

// Stop aborts the requests in flight, whose rows stay pending. The channel closes when all work has
// ended: a terminal step must not be cut between its update and its sends.
func (w *CommsgunWorker) Stop() <-chan struct{} { return w.stop() }

func (w *CommsgunWorker) KeyKind() email.KeyKind {
	kind, _ := w.key.State()
	return kind
}

// Route is what a tick would do with pending rows right now.
func (w *CommsgunWorker) Route() email.Route {
	return email.WorkerRoute(email.ReadMode(w.cfg), email.ReadSettings(w.cfg).BaseSet(), w.KeyKind())
}

// Enqueue adds at most one row per alert.
func (w *CommsgunWorker) Enqueue(ctx context.Context, alertID, recipient string, e email.Email) error {
	if err := w.store.EnqueueEmail(ctx, alertID, recipient, e.Subject, e.Text); err != nil {
		return err
	}
	if appID := email.ReadSettings(w.cfg).AppID; appID != "" {
		w.swapAppID(appID)
	}
	return nil
}

func (w *CommsgunWorker) swapAppID(appID string) (previous string) {
	w.appMu.Lock()
	defer w.appMu.Unlock()
	previous, w.lastAppID = w.lastAppID, appID
	return previous
}

// Tick raises the alerts that are due and claims the due rows. It returns without waiting for the claims.
func (w *CommsgunWorker) Tick(ctx context.Context) {
	w.once(func() {
		if err := guard(func() error { return w.tick(ctx) }); err != nil {
			slog.ErrorContext(ctx, "commsgun tick failed", "error", repository.Code(err))
		}
	})
}

func (w *CommsgunWorker) tick(ctx context.Context) error {
	// Alerts first: a row a stopped process left without one is covered before new work starts.
	if err := w.sweep(ctx); err != nil {
		return err
	}
	mode, settings, key := email.ReadMode(w.cfg), email.ReadSettings(w.cfg), w.KeyKind()
	route := email.WorkerRoute(mode, settings.BaseSet(), key)
	if route != email.RouteRerouteLost {
		w.drainAlerted[rerouteLostConfig] = false
	}
	if route != email.RouteRerouteDeliberate {
		w.drainAlerted[rerouteDeliberate] = false
	}
	w.standingIncidents(ctx, mode, settings, key)
	if route == email.RouteHold {
		return nil
	}
	free, claimed := w.slots()
	if free <= 0 {
		return nil
	}
	rows, err := w.store.DueEmails(ctx, claimed, free)
	if err != nil {
		return err
	}
	if route != email.RouteAttempt {
		reason := rerouteLostConfig
		if route == email.RouteRerouteDeliberate {
			reason = rerouteDeliberate
		}
		for _, row := range rows {
			w.claim(ctx, row.ID, func(context.Context) { w.rerouteClaimed(ctx, row, reason) })
		}
		return nil
	}
	if len(rows) > 0 && settings.AppID != "" {
		// commsgun scopes idempotency per app: a changed app can duplicate an accepted send.
		if previous := w.swapAppID(settings.AppID); previous != "" && previous != settings.AppID {
			slog.WarnContext(ctx, "commsgun app id changed while emails are queued", "pending", len(rows))
		}
	}
	for _, row := range rows {
		w.claim(ctx, row.ID, func(request context.Context) { w.attempt(ctx, request, row) })
	}
	return nil
}

// sweep raises the alerts that finished rows still require. It never sends an email.
func (w *CommsgunWorker) sweep(ctx context.Context) error {
	_, claimed := w.slots()
	rows, err := w.store.SweepEmails(ctx, claimed, sweepBatch)
	if err != nil {
		return err
	}
	drained := map[string][]repository.SweptEmail{}
	for _, row := range rows {
		if row.State == stateRerouted {
			drained[row.RerouteReason] = append(drained[row.RerouteReason], row)
		} else {
			w.escalate(ctx, row.AlertID, row.ID, row.Attempts, row.LastError, row.Fallback)
		}
	}
	for _, reason := range []string{rerouteDeliberate, rerouteLostConfig} {
		group := drained[reason]
		if len(group) == 0 {
			continue
		}
		if err := guard(func() error { return w.escalateDrain(ctx, reason, group) }); err != nil {
			slog.ErrorContext(ctx, "commsgun reroute alert failed", "reason", reason, "rows", len(group), "error", repository.Code(err))
		}
	}
	return nil
}

// escalate raises the alert of one undelivered row. A row left unstamped is raised again by the sweep.
func (w *CommsgunWorker) escalate(ctx context.Context, alertID, outboxID string, attempts int, errorClass, fallback string) {
	err := w.raiseAlert.raise(ctx, undeliveredAlert(alertID, outboxID, attempts, errorClass, fallback))
	if err == nil {
		err = w.store.StampEscalated(ctx, []string{outboxID})
	}
	if err != nil {
		slog.ErrorContext(ctx, "commsgun escalation alert failed", "alertId", alertID, "outboxId", outboxID, "error", repository.Code(err))
	}
}

func (w *CommsgunWorker) escalateDrain(ctx context.Context, reason string, group []repository.SweptEmail) error {
	if !w.drainAlerted[reason] {
		pending, err := w.store.PendingEmails(ctx)
		if err != nil {
			return err
		}
		if err := w.raiseAlert.raise(ctx, drainAlert(reason, group, pending)); err != nil {
			return err
		}
		w.drainAlerted[reason] = true
	}
	// Rows of a drain already alerted are covered by that alert.
	ids := make([]string, len(group))
	for i, row := range group {
		ids[i] = row.ID
	}
	return w.store.StampEscalated(ctx, ids)
}

func (w *CommsgunWorker) standingIncidents(ctx context.Context, mode email.Mode, settings email.Settings, key email.KeyKind) {
	// Pinned to commsgun while it cannot be addressed: nothing is queued, so nothing else would alert.
	pinned := mode == email.ModeCommsgun && !settings.BaseSet()
	w.pinnedAlertedAt = w.standing(ctx, pinned, w.pinnedAlertedAt, func() *notifyv1.EmitAlertRequest { return pinnedAlert(settings) })

	// Once commsgun is set up, a missing or unreadable key is an incident: auto quietly uses SendGrid,
	// pinned rows stall.
	cause := ""
	if failures, statusClass := w.key.Failures(); key == email.KeyAbsent {
		cause = string(email.KeyAbsent)
	} else if key == email.KeyUnknown && failures >= 2 {
		cause = statusClass
	}
	stalled := mode != email.ModeSendGrid && settings.BaseSet() && cause != ""
	w.stalledAlertedAt = w.standing(ctx, stalled, w.stalledAlertedAt, func() *notifyv1.EmitAlertRequest { return stalledKeyAlert(cause, mode) })
}

// standing returns when the incident was last alerted. A failed alert leaves that unchanged, so the next
// tick tries again.
func (w *CommsgunWorker) standing(ctx context.Context, holds bool, alertedAt time.Time, build func() *notifyv1.EmitAlertRequest) time.Time {
	if !holds {
		return time.Time{}
	}
	now := time.Now()
	if !alertedAt.IsZero() && now.Sub(alertedAt) < incidentRepeat {
		return alertedAt
	}
	if err := w.raiseAlert.raise(ctx, build()); err != nil {
		slog.ErrorContext(ctx, "commsgun incident alert failed", "error", repository.Code(err))
		return alertedAt
	}
	return now
}

func (w *CommsgunWorker) rerouteClaimed(ctx context.Context, row repository.QueuedEmail, reason string) {
	if err := guard(func() error { return w.reroute(ctx, row, reason) }); err != nil {
		slog.ErrorContext(ctx, "commsgun attempt failed", "outboxId", row.ID, "error", repository.Code(err))
	}
}

func (w *CommsgunWorker) attempt(ctx, request context.Context, row repository.QueuedEmail) {
	err := guard(func() error { return w.deliver(ctx, request, row) })
	if err == nil || w.isStopped() {
		return
	}
	slog.ErrorContext(ctx, "commsgun attempt failed", "alertId", row.AlertID, "outboxId", row.ID, "error", repository.Code(err))
	err = guard(func() error { return w.retry(ctx, row, "internal", telemetry.OutcomeError, 0) })
	if err != nil {
		slog.ErrorContext(ctx, "commsgun retry could not be recorded", "alertId", row.AlertID, "outboxId", row.ID, "error", repository.Code(err))
	}
}

func (w *CommsgunWorker) deliver(ctx, request context.Context, row repository.QueuedEmail) error {
	// Read per attempt: a rotated key or a corrected app id reaches rows already queued.
	settings := email.ReadSettings(w.cfg)
	kind, key := w.key.State()
	switch {
	case settings.URL == "" || settings.AppID == "":
		return w.retry(ctx, row, string(telemetry.OutcomeNoEndpoint), telemetry.OutcomeNoEndpoint, 0)
	case kind == email.KeyAbsent:
		return w.retry(ctx, row, string(telemetry.OutcomeNoAppKey), telemetry.OutcomeNoAppKey, 0)
	case kind == email.KeyUnknown:
		return w.retry(ctx, row, string(telemetry.OutcomeSecretUnresolved), telemetry.OutcomeSecretUnresolved, 0)
	}
	result := w.client.Send(request, commsgunRequest{
		endpoint: settings.Endpoint, appID: settings.AppID, key: key, alertID: row.AlertID,
		recipient: row.Recipient, subject: row.Subject, text: row.Text,
	})
	// Stopped meanwhile: the row stays pending whatever the answer was. commsgun drops the repeat.
	if w.isStopped() {
		return nil
	}
	switch result.kind {
	case sendDelivered:
		if err := w.store.EmailDelivered(ctx, row.ID); err != nil {
			return err
		}
		telemetry.RecordDelivery(ctx, telemetry.ChannelCommsgun, telemetry.OutcomeSent)
		return nil
	case sendRetry:
		return w.retry(ctx, row, result.class, result.outcome, result.retryAfter)
	}
	telemetry.RecordDelivery(ctx, telemetry.ChannelCommsgun, telemetry.OutcomeHTTPError)
	return w.giveUp(ctx, row, result.class)
}

func (w *CommsgunWorker) retry(ctx context.Context, row repository.QueuedEmail, errorClass string, outcome telemetry.Outcome, retryAfter int64) error {
	telemetry.RecordDelivery(ctx, telemetry.ChannelCommsgun, outcome)
	attempt := row.Attempts + 1
	if int64(attempt) >= positive(w.cfg.GetInt("commsgun.max_attempts", 8), 8) {
		return w.giveUp(ctx, row, errorClass)
	}
	limit := positive(w.cfg.GetInt("commsgun.backoff_max_seconds", 3600), 3600)
	backoff := outbound.Backoff(attempt, positive(w.cfg.GetInt("commsgun.backoff_base_seconds", 30), 30), limit)
	return w.store.RetryEmail(ctx, row.ID, min(max(backoff, float64(retryAfter)), float64(limit)), errorClass)
}

// giveUp ends the row after a counted attempt. The mode at this moment decides the fallback: a pinned
// mode never falls back, and pinned to sendgrid the row is rerouted like any other pending one.
func (w *CommsgunWorker) giveUp(ctx context.Context, row repository.QueuedEmail, errorClass string) error {
	mode := email.ReadMode(w.cfg)
	if mode == email.ModeSendGrid {
		return w.reroute(ctx, row, rerouteDeliberate)
	}
	fallback := fallbackNone
	if mode == email.ModeAuto {
		fallback = w.fallback()
	}
	ended, err := w.store.EmailUndelivered(ctx, row.ID, fallback, 1, errorClass)
	if err != nil || !ended {
		return err
	}
	attempts := row.Attempts + 1
	// Metric and WARN first: they are the record if the alert below cannot be stored.
	telemetry.RecordDelivery(ctx, telemetry.ChannelCommsgun, telemetry.OutcomeDead)
	slog.WarnContext(ctx, "commsgun delivery undelivered", "alertId", row.AlertID, "outboxId", row.ID, "attempts", attempts, "errorClass", errorClass)
	w.escalate(ctx, row.AlertID, row.ID, attempts, errorClass, fallback)
	if fallback == fallbackSendGrid {
		w.sendFallback(ctx, row)
	}
	return nil
}

func (w *CommsgunWorker) fallback() string {
	if w.sendgrid.Enabled() {
		return fallbackSendGrid
	}
	return fallbackNone
}

// reroute makes no commsgun request and raises no alert: the sweep alerts from what this leaves in the table.
func (w *CommsgunWorker) reroute(ctx context.Context, row repository.QueuedEmail, reason string) error {
	fallback := w.fallback()
	ended, err := w.store.EmailRerouted(ctx, row.ID, reason, fallback)
	if err != nil || !ended {
		return err
	}
	telemetry.RecordDelivery(ctx, telemetry.ChannelCommsgun, telemetry.OutcomeRerouted)
	slog.WarnContext(ctx, "commsgun email rerouted", "alertId", row.AlertID, "outboxId", row.ID, "reason", reason, "fallback", fallback)
	if fallback == fallbackSendGrid {
		w.sendFallback(ctx, row)
	}
	return nil
}

// sendFallback sends at most once: the row has already ended, so a failure here is never retried.
func (w *CommsgunWorker) sendFallback(ctx context.Context, row repository.QueuedEmail) {
	err := guard(func() error {
		if !w.sendgrid.Send(ctx, email.Email{Subject: row.Subject, Text: row.Text}, row.AlertID) {
			return nil
		}
		return w.store.EmailFallbackSent(ctx, row.ID)
	})
	if err != nil {
		slog.ErrorContext(ctx, "commsgun fallback could not be recorded", "alertId", row.AlertID, "outboxId", row.ID, "error", repository.Code(err))
	}
}
