//go:build dbtest

package delivery

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/email"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/testutil"
	"github.com/xstockstrat/notify/internal/urlrule"
)

func openPool(t *testing.T) (context.Context, *pgxpool.Pool, *repository.Repo) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	pool := testutil.SinglePool(t, testutil.DatabaseURL(t))
	return ctx, pool, repository.New(pool)
}

func exec(t *testing.T, ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

// AC-14, AC-15, AC-21: four concurrent terminal steps, each of which also stores an alert, share the one
// connection without a deadlock.
func TestOutboxWorkerOnTheRealTable(t *testing.T) {
	ctx, pool, repo := openPool(t)
	cfg := testutil.Config(merged(sendgridKeys, commsgunKeys))
	raise := func(ctx context.Context, a *notifyv1.EmitAlertRequest) error {
		_, err := pool.Exec(ctx, `INSERT INTO notify.alerts (alert_id, severity, category, title, body, source_service) VALUES (gen_random_uuid(), 2, $1, $2, $3, $4)`,
			a.GetCategory(), a.GetTitle(), a.GetBody(), a.GetSourceService())
		return err
	}
	worker := func(status int) *CommsgunWorker {
		return NewCommsgunWorker(cfg, repo, &fakeKey{kind: email.KeyPresent, value: appKey}, NewCommsgun(cfg, answers(status)), NewSendGrid(cfg, apiKey, answers(202)), raise)
	}
	run := func(w *CommsgunWorker, ticks int) {
		t.Helper()
		for range ticks {
			w.Tick(ctx)
			w.running.Wait()
		}
		<-w.Stop()
	}
	rows := func() []string {
		t.Helper()
		return testutil.QueryStrings(t, pool, `SELECT concat_ws('/', state, fallback, reroute_reason, attempts, last_error, COALESCE(recipient, '-'),
			(escalated_at IS NOT NULL)::text, (fallback_sent_at IS NOT NULL)::text) || ' x' || COUNT(*) FROM notify.email_outbox
			GROUP BY state, fallback, reroute_reason, attempts, last_error, recipient, escalated_at IS NOT NULL, fallback_sent_at IS NOT NULL`)
	}
	want := func(step, row string) {
		t.Helper()
		if got := rows(); !slices.Equal(got, []string{row}) {
			t.Errorf("%s: rows = %q, want %q", step, got, row)
		}
	}
	enqueue := func() {
		t.Helper()
		exec(t, ctx, pool, `TRUNCATE notify.email_outbox, notify.alerts`)
		exec(t, ctx, pool, `INSERT INTO notify.email_outbox (alert_id, recipient, subject, text_body) SELECT gen_random_uuid(), 'ops@example.com', 's', 't' FROM generate_series(1, 4)`)
	}

	enqueue()
	run(worker(503), 2) // the second tick finds nothing due
	want("retry", "pending/1/5xx/ops@example.com/false/false x4")
	exec(t, ctx, pool, `UPDATE notify.email_outbox SET next_attempt_at = NOW()`)
	run(worker(202), 1)
	want("delivered", "delivered/2/-/false/false x4")

	enqueue()
	run(worker(401), 1)
	want("undelivered", "undelivered/sendgrid/1/401/-/true/true x4")

	// Lost configuration: the rows are rerouted by one tick and alerted, once, by the next.
	enqueue()
	testutil.SetConfig(cfg, merged(sendgridKeys, commsgunKeys, map[string]any{"commsgun.app_id": ""}))
	run(worker(500), 3)
	want("rerouted", "rerouted/sendgrid/lost_config/0/-/true/true x4")
	titles := testutil.QueryStrings(t, pool, `SELECT title FROM notify.alerts`)
	if !slices.Equal(titles, []string{"Commsgun is no longer ready: queued emails were rerouted"}) {
		t.Errorf("alerts = %q, want one for the whole drain", titles)
	}
}

func TestWebhookWorkerOnTheRealTable(t *testing.T) {
	ctx, pool, repo := openPool(t)
	cfg := testutil.Config(map[string]any{"webhook.allowed_origins": hookOrigin})
	for _, key := range []string{"k-1", "k-2", "k-3", "k-4", "k-5"} {
		if err := repo.EnqueueWebhook(ctx, repository.NewDelivery{IdempotencyKey: key, CallbackURL: hookURL, EventName: "e", PayloadJSON: `{"k":1}`, SourceService: "s"}); err != nil {
			t.Fatal(err)
		}
	}
	http := script(201, 404, 503, errRefused, 201)
	alerts := 0
	w := NewWebhookWorker(cfg, repo, http, &urlrule.Checker{}, func(ctx context.Context, _ *notifyv1.EmitAlertRequest) error {
		alerts++
		return pool.Ping(ctx)
	}, "staging")
	for range 3 {
		w.Tick(ctx)
		w.running.Wait()
	}
	<-w.Stop()
	got := testutil.QueryStrings(t, pool, `SELECT concat_ws('/', state, attempts, last_error, (next_attempt_at > NOW())::text) FROM notify.webhook_deliveries ORDER BY 1`)
	want := []string{"dead/1/http 404/false", "delivered/1/false", "delivered/1/false", "pending/1/http 503/true", "pending/1/network: ECONNREFUSED/true"}
	if !slices.Equal(got, want) || alerts != 1 || len(http.seen()) != 5 {
		t.Errorf("rows = %q, want %q (%d alerts, %d requests)", got, want, alerts, len(http.seen()))
	}
}
