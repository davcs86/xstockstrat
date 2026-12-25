//go:build dbtest

package repository

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/notify/internal/testutil"
)

func open(t *testing.T) (context.Context, *Repo, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.SinglePool(t, testutil.DatabaseURL(t))
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	// The repository detaches from ctx, so a wait for a second connection must fail the test itself.
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			panic("a repository call hung: something holds the only connection")
		}
	}()
	return ctx, New(pool), pool
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (r *Repo) seedAlert(t *testing.T, ctx context.Context, target, title string, at time.Time) string {
	t.Helper()
	id := uuid.NewString()
	must(t, r.InsertAlert(ctx, NewAlert{ID: id, Severity: 2, Category: "trade", Title: title, Body: "b", SourceService: "s", TargetUserID: target, ContextJSON: `{"b":1,"a":"x"}`, CreatedAt: at}))
	return id
}

func titles(alerts []Alert) []string {
	out := []string{}
	for _, a := range alerts {
		out = append(out, a.Title)
	}
	return out
}

func TestAlertsAsOneUserSeesThem(t *testing.T) {
	ctx, r, pool := open(t)
	at := time.Date(2026, 12, 25, 6, 55, 7, 84_000_000, time.UTC)
	a := r.seedAlert(t, ctx, "u-7", "A", at)
	b := r.seedAlert(t, ctx, "", "B", at.Add(time.Millisecond))
	c := r.seedAlert(t, ctx, "u-8", "C", at.Add(2*time.Millisecond))

	alerts, unread, err := r.ListAlerts(ctx, "u-7", 50, false)
	must(t, err)
	if !slices.Equal(titles(alerts), []string{"B", "A"}) || unread != 2 {
		t.Errorf("u-7 sees %v, %d unread", titles(alerts), unread)
	}
	if got := alerts[1]; got.ID != a || got.Severity != 2 || got.TargetUserID != "u-7" || got.CorrelationID != "" || !got.CreatedAt.Equal(at) || got.ReadAt != nil || len(got.Tags) != 0 || got.ContextJSON != "" {
		t.Errorf("listed alert = %+v", got)
	}
	if one, _, err := r.ListAlerts(ctx, "u-7", 1, false); err != nil || !slices.Equal(titles(one), []string{"B"}) {
		t.Errorf("limit 1: %v, %v", titles(one), err)
	}

	if got, err := r.GetAlert(ctx, "u-7", b); err != nil || got == nil || got.TargetUserID != "" || got.ContextJSON != `{"a": "x", "b": 1}` {
		t.Errorf("GetAlert(B) = %+v, %v", got, err)
	}
	for _, id := range []string{c, uuid.NewString()} {
		if got, err := r.GetAlert(ctx, "u-7", id); err != nil || got != nil {
			t.Errorf("an invisible alert was returned: %+v, %v", got, err)
		}
		if ok, err := r.AcknowledgeAlert(ctx, "u-7", id); err != nil || ok {
			t.Errorf("an invisible alert was acknowledged: %v, %v", ok, err)
		}
	}
	if ok, err := r.AcknowledgeAlert(ctx, "u-7", b); err != nil || !ok {
		t.Errorf("acknowledge B: %v, %v", ok, err)
	}
	if got := testutil.QueryStrings(t, pool, `SELECT acknowledged_by FROM notify.alerts WHERE acknowledged`); !slices.Equal(got, []string{"u-7"}) {
		t.Errorf("acknowledged_by = %v", got)
	}
}

// AC-7.
func TestMarkReadKeepsTheFirstTimeAndTruncatesOnRead(t *testing.T) {
	ctx, r, pool := open(t)
	id := r.seedAlert(t, ctx, "u-7", "A", time.Now())
	_, err := pool.Exec(ctx, `INSERT INTO notify.alert_reads VALUES ($1, 'u-7', '2026-12-25T06:55:07.148999Z')`, id)
	must(t, err)
	must(t, r.MarkRead(ctx, "u-7", []string{id, uuid.NewString()}))
	if got := testutil.QueryStrings(t, pool, `SELECT to_char(read_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US') FROM notify.alert_reads`); !slices.Equal(got, []string{"2026-12-25T06:55:07.148999"}) {
		t.Errorf("read_at = %v, want one row with the first time", got)
	}
	got, err := r.GetAlert(ctx, "u-7", id)
	must(t, err)
	if want := time.Date(2026, 12, 25, 6, 55, 7, 148_000_000, time.UTC); got.ReadAt == nil || !got.ReadAt.Equal(want) {
		t.Errorf("ReadAt = %v, want %v", got.ReadAt, want)
	}
	if unread, n, err := r.ListAlerts(ctx, "u-7", 50, true); err != nil || len(unread) != 0 || n != 0 {
		t.Errorf("unread: %v, %d, %v", titles(unread), n, err)
	}
	err = r.MarkRead(ctx, "u-7", []string{id, "nope"})
	if err == nil || Message(err) != `invalid input syntax for type uuid: "nope"` {
		t.Errorf("malformed id: %v", err)
	}
}

func TestSubscriptions(t *testing.T) {
	ctx, r, _ := open(t)
	sub := Subscription{Endpoint: "https://push.example/1", P256dh: "p", Auth: "a"}
	first, err := r.UpsertSubscription(ctx, "u-7", sub, "")
	must(t, err)
	sub.P256dh = "p2"
	second, err := r.UpsertSubscription(ctx, "u-8", sub, "agent")
	must(t, err)
	if first != second {
		t.Errorf("an endpoint registered twice changed its id")
	}
	if subs, err := r.SubscriptionsOf(ctx, []string{"u-7"}); err != nil || len(subs) != 0 {
		t.Errorf("the previous owner keeps %v, %v", subs, err)
	}
	if subs, err := r.SubscriptionsOf(ctx, []string{"u-7", "u-8"}); err != nil || len(subs) != 1 || subs[0].P256dh != "p2" || subs[0].ID != first {
		t.Errorf("SubscriptionsOf = %v, %v", subs, err)
	}
	if subs, err := r.SubscriptionsOf(ctx, nil); err != nil || len(subs) != 0 {
		t.Errorf("no users: %v, %v", subs, err)
	}
	for _, want := range []bool{true, false} {
		if deleted, err := r.DeleteSubscription(ctx, sub.Endpoint); err != nil || deleted != want {
			t.Errorf("DeleteSubscription = %v, %v; want %v", deleted, err, want)
		}
	}
}

func webhookRow(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	return testutil.QueryStrings(t, pool, `SELECT state || ' ' || attempts || ' ' || COALESCE(last_error, '-') || ' ' ||
		ROUND(EXTRACT(EPOCH FROM next_attempt_at - updated_at)) FROM notify.webhook_deliveries`)[0]
}

// AC-11, AC-12.
func TestWebhookDeliveries(t *testing.T) {
	ctx, r, pool := open(t)
	d := NewDelivery{IdempotencyKey: "backfill:j1:done", CallbackURL: `https://H.example\x`, EventName: "e", PayloadJSON: `{"b":1,"9":2}`, SourceService: "xstockstrat-ingest"}
	must(t, r.EnqueueWebhook(ctx, d))
	again := d
	again.PayloadJSON = `{"other":true}`
	must(t, r.EnqueueWebhook(ctx, again))

	due, err := r.DueWebhooks(ctx, nil, 4)
	must(t, err)
	if len(due) != 1 || due[0].CallbackURL != d.CallbackURL || due[0].PayloadJSON != `{"9": 2, "b": 1}` || due[0].SourceService != d.SourceService || due[0].Attempts != 0 {
		t.Fatalf("due = %+v", due)
	}
	id := due[0].ID
	if excluded, err := r.DueWebhooks(ctx, []string{id}, 4); err != nil || len(excluded) != 0 {
		t.Errorf("an excluded row came back: %v, %v", excluded, err)
	}
	must(t, r.RetryWebhook(ctx, id, 30, "http 503"))
	if got := webhookRow(t, pool); got != "pending 1 http 503 30" {
		t.Errorf("after a retry: %s", got)
	}
	if later, err := r.DueWebhooks(ctx, nil, 4); err != nil || len(later) != 0 {
		t.Errorf("a row waiting for its backoff is due: %v, %v", later, err)
	}
	if ended, err := r.WebhookDead(ctx, id, 1, "http 404"); err != nil || !ended {
		t.Errorf("WebhookDead = %v, %v", ended, err)
	}
	// Nothing may change a finished row, and only the first call may raise its alert.
	if ended, err := r.WebhookDead(ctx, id, 1, "late"); err != nil || ended {
		t.Errorf("a second WebhookDead = %v, %v", ended, err)
	}
	must(t, r.WebhookDelivered(ctx, id))
	must(t, r.RetryWebhook(ctx, id, 1, "late"))
	if got := webhookRow(t, pool); got[:len("dead 2 http 404")] != "dead 2 http 404" {
		t.Errorf("the finished row changed: %s", got)
	}
}

func outbox(t *testing.T, pool *pgxpool.Pool, id string) string {
	t.Helper()
	return testutil.QueryStrings(t, pool, `SELECT concat_ws(' ', state, attempts, COALESCE(last_error, '-'), COALESCE(fallback, '-'),
		COALESCE(reroute_reason, '-'), CASE WHEN subject IS NULL THEN 'cleared' ELSE 'content' END,
		CASE WHEN fallback_sent_at IS NULL THEN '-' ELSE 'sent' END) FROM notify.email_outbox WHERE outbox_id = $1`, id)[0]
}

// AC-14, AC-15: each terminal write satisfies every CHECK of migration 005.
func TestEmailOutbox(t *testing.T) {
	ctx, r, pool := open(t)
	queue := func() string {
		alert := uuid.NewString()
		must(t, r.EnqueueEmail(ctx, alert, "me@example.com", "S", "T"))
		must(t, r.EnqueueEmail(ctx, alert, "other@example.com", "S2", "T2"))
		ids := testutil.QueryStrings(t, pool, `SELECT outbox_id::text FROM notify.email_outbox WHERE alert_id = $1`, alert)
		if len(ids) != 1 {
			t.Fatalf("%d rows for one alert", len(ids))
		}
		return ids[0]
	}
	delivered, undelivered, noFallback, lost, unconfirmed, sentReroute, pending := queue(), queue(), queue(), queue(), queue(), queue(), queue()

	must(t, r.EmailDelivered(ctx, delivered))
	for _, c := range []struct {
		id, fallback string
	}{{undelivered, "sendgrid"}, {noFallback, "none"}} {
		if ended, err := r.EmailUndelivered(ctx, c.id, c.fallback, 1, "5xx"); err != nil || !ended {
			t.Fatalf("EmailUndelivered = %v, %v", ended, err)
		}
	}
	if ended, err := r.EmailUndelivered(ctx, undelivered, "none", 1, "late"); err != nil || ended {
		t.Errorf("a finished row ended again: %v, %v", ended, err)
	}
	for _, c := range []struct{ id, reason, fallback string }{{lost, "lost_config", "none"}, {unconfirmed, "deliberate", "sendgrid"}, {sentReroute, "deliberate", "sendgrid"}} {
		if ended, err := r.EmailRerouted(ctx, c.id, c.reason, c.fallback); err != nil || !ended {
			t.Fatalf("EmailRerouted = %v, %v", ended, err)
		}
	}
	must(t, r.EmailFallbackSent(ctx, sentReroute))
	must(t, r.EmailFallbackSent(ctx, noFallback))
	must(t, r.RetryEmail(ctx, pending, 120, "429"))
	for id, want := range map[string]string{
		delivered:   "delivered 1 - - - cleared -",
		undelivered: "undelivered 1 5xx sendgrid - cleared -",
		noFallback:  "undelivered 1 5xx none - cleared -",
		lost:        "rerouted 0 - none lost_config cleared -",
		unconfirmed: "rerouted 0 - sendgrid deliberate cleared -",
		sentReroute: "rerouted 0 - sendgrid deliberate cleared sent",
		pending:     "pending 1 429 - - content -",
	} {
		if got := outbox(t, pool, id); got != want {
			t.Errorf("row = %q, want %q", got, want)
		}
	}
	if n, err := r.PendingEmails(ctx); err != nil || n != 1 {
		t.Errorf("PendingEmails = %d, %v", n, err)
	}

	swept, err := r.SweepEmails(ctx, nil, 100)
	must(t, err)
	got := map[string]string{}
	for _, s := range swept {
		got[s.ID] = fmt.Sprintf("%s %s %s %d %s %v", s.State, s.Fallback, s.RerouteReason, s.Attempts, s.LastError, s.FallbackSent)
	}
	want := map[string]string{
		undelivered: "undelivered sendgrid  1 5xx false",
		noFallback:  "undelivered none  1 5xx false",
		lost:        "rerouted none lost_config 0 unknown false",
		unconfirmed: "rerouted sendgrid deliberate 0 unknown false",
	}
	if len(got) != len(want) {
		t.Errorf("swept %d rows, want %d", len(got), len(want))
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("swept %q, want %q", got[id], w)
		}
	}
	must(t, r.StampEscalated(ctx, []string{undelivered, lost, unconfirmed}))
	if left, err := r.SweepEmails(ctx, []string{noFallback}, 100); err != nil || len(left) != 0 {
		t.Errorf("still needing an alert: %v, %v", left, err)
	}
}

func TestDueEmails(t *testing.T) {
	ctx, r, pool := open(t)
	alert := uuid.NewString()
	must(t, r.EnqueueEmail(ctx, alert, "me@example.com", "S", "T\u2028"))
	due, err := r.DueEmails(ctx, nil, 4)
	must(t, err)
	if len(due) != 1 || due[0] != (QueuedEmail{ID: due[0].ID, AlertID: alert, Recipient: "me@example.com", Subject: "S", Text: "T\u2028"}) {
		t.Fatalf("due = %+v", due)
	}
	must(t, r.RetryEmail(ctx, due[0].ID, 0.5, "timeout"))
	if wait := testutil.QueryStrings(t, pool, `SELECT EXTRACT(EPOCH FROM next_attempt_at - updated_at)::text FROM notify.email_outbox`)[0]; wait != "0.500000" {
		t.Errorf("waits %s s", wait)
	}
}
