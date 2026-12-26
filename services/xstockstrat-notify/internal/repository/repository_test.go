package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AC-20, FR-10(h): Node would have opened ten connections for "" and "0" and three for "3abc".
func TestNewPoolSize(t *testing.T) {
	for value, want := range map[string]int32{"": 1, "0": 1, "-2": 1, "3abc": 1, " 3": 1, "3": 3, "99999999999": 1} {
		t.Setenv("DB_POOL_MAX", value)
		cfg, err := pgxpool.ParseConfig("postgres://u@db.invalid/x?sslmode=disable")
		if err != nil {
			t.Fatal(err)
		}
		pool, err := NewPool(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		if got := pool.Config().MaxConns; got != want {
			t.Errorf("DB_POOL_MAX=%q: %d connections, want %d", value, got, want)
		}
		pool.Close()
	}
}

func TestErrorText(t *testing.T) {
	pgErr := &pgconn.PgError{Code: "22P02", Message: `invalid input syntax for type uuid: "nope"`, Detail: "secret"}
	wrapped := errors.Join(errors.New("outer"), pgErr)
	if Message(wrapped) != pgErr.Message || Code(wrapped) != "22P02" {
		t.Errorf("server error: %q %q", Message(wrapped), Code(wrapped))
	}
	driver := errors.New("failed to connect to `user=xstockstrat database=prod`: 10.0.0.1")
	if Message(driver) != "database unavailable" || Code(driver) != "error" {
		t.Errorf("driver error: %q %q", Message(driver), Code(driver))
	}
}

// ctxDB fails every call and reports whether the caller's cancellation reached it.
type ctxDB struct{ t *testing.T }

var errStub = errors.New("stub")

func (d ctxDB) check(ctx context.Context) {
	d.t.Helper()
	if ctx.Err() != nil {
		d.t.Errorf("the statement ran under a cancelled context")
	}
	if _, ok := ctx.Deadline(); ok {
		d.t.Error("the statement ran under the caller's deadline")
	}
}

func (d ctxDB) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	d.check(ctx)
	return pgconn.CommandTag{}, errStub
}

func (d ctxDB) Query(ctx context.Context, _ string, _ ...any) (pgx.Rows, error) {
	d.check(ctx)
	return nil, errStub
}

func (d ctxDB) SendBatch(ctx context.Context, _ *pgx.Batch) pgx.BatchResults {
	d.check(ctx)
	return failedBatch{}
}

type failedBatch struct{ pgx.BatchResults }

func (failedBatch) Close() error { return errStub }

// A caller that went away must not cost the service its only connection.
func TestNoStatementFollowsTheCallersCancellation(t *testing.T) {
	r := New(ctxDB{t: t})
	ctx, cancel := context.WithTimeout(t.Context(), 0)
	defer cancel()
	for name, call := range map[string]func() error{
		"InsertAlert":        func() error { return r.InsertAlert(ctx, NewAlert{}) },
		"AcknowledgeAlert":   func() error { _, err := r.AcknowledgeAlert(ctx, "", ""); return err },
		"MarkRead":           func() error { return r.MarkRead(ctx, "", nil) },
		"ListAlerts":         func() error { _, _, err := r.ListAlerts(ctx, "", 1, false); return err },
		"GetAlert":           func() error { _, err := r.GetAlert(ctx, "", ""); return err },
		"UpsertSubscription": func() error { _, err := r.UpsertSubscription(ctx, "", Subscription{}, ""); return err },
		"DeleteSubscription": func() error { _, err := r.DeleteSubscription(ctx, ""); return err },
		"SubscriptionsOf":    func() error { _, err := r.SubscriptionsOf(ctx, nil); return err },
		"EnqueueWebhook":     func() error { return r.EnqueueWebhook(ctx, NewDelivery{}) },
		"DueWebhooks":        func() error { _, err := r.DueWebhooks(ctx, nil, 1); return err },
		"WebhookDelivered":   func() error { return r.WebhookDelivered(ctx, "") },
		"RetryWebhook":       func() error { return r.RetryWebhook(ctx, "", 1, "") },
		"WebhookDead":        func() error { _, err := r.WebhookDead(ctx, "", 1, ""); return err },
		"EnqueueEmail":       func() error { return r.EnqueueEmail(ctx, "", "", "", "") },
		"SweepEmails":        func() error { _, err := r.SweepEmails(ctx, nil, 1); return err },
		"StampEscalated":     func() error { return r.StampEscalated(ctx, nil) },
		"PendingEmails":      func() error { _, err := r.PendingEmails(ctx); return err },
		"DueEmails":          func() error { _, err := r.DueEmails(ctx, nil, 1); return err },
		"EmailDelivered":     func() error { return r.EmailDelivered(ctx, "") },
		"RetryEmail":         func() error { return r.RetryEmail(ctx, "", 1, "") },
		"EmailRerouted":      func() error { _, err := r.EmailRerouted(ctx, "", "", ""); return err },
		"EmailUndelivered":   func() error { _, err := r.EmailUndelivered(ctx, "", "", 1, ""); return err },
		"EmailFallbackSent":  func() error { return r.EmailFallbackSent(ctx, "") },
	} {
		if err := call(); !errors.Is(err, errStub) {
			t.Errorf("%s returned %v, want the database's error", name, err)
		}
	}
}
