package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// NewDelivery is an accepted webhook. CallbackURL is stored as received, not normalized.
type NewDelivery struct{ IdempotencyKey, CallbackURL, EventName, PayloadJSON, SourceService string }

// Delivery is a webhook that is due.
type Delivery struct {
	ID, IdempotencyKey, CallbackURL, EventName, PayloadJSON, SourceService string

	Attempts  int
	CreatedAt time.Time
}

// EnqueueWebhook does nothing when the idempotency key is already known, whatever the payload.
func (r *Repo) EnqueueWebhook(ctx context.Context, d NewDelivery) error {
	_, err := r.exec(ctx, `INSERT INTO notify.webhook_deliveries
		   (idempotency_key, callback_url, event_name, payload, source_service)
		 VALUES ($1,$2,$3,$4,$5)
		 ON CONFLICT (idempotency_key) DO NOTHING`,
		d.IdempotencyKey, d.CallbackURL, d.EventName, d.PayloadJSON, d.SourceService)
	return err
}

func (r *Repo) DueWebhooks(ctx context.Context, exclude []string, limit int) ([]Delivery, error) {
	return collect(ctx, r, pgx.RowToStructByPos[Delivery], `SELECT delivery_id::text, idempotency_key, callback_url, event_name, payload::text, source_service,
		        attempts, created_at
		   FROM notify.webhook_deliveries
		  WHERE state = 'pending' AND next_attempt_at <= NOW()
		    AND NOT (delivery_id = ANY($1::uuid[]))
		  ORDER BY next_attempt_at
		  LIMIT $2`, nonNil(exclude), limit)
}

// The state guard of every update below keeps a late attempt from overwriting a finished row.

func (r *Repo) WebhookDelivered(ctx context.Context, id string) error {
	_, err := r.exec(ctx, `UPDATE notify.webhook_deliveries
		    SET state = 'delivered', attempts = attempts + 1, last_error = NULL, updated_at = NOW()
		  WHERE delivery_id = $1 AND state = 'pending'`, id)
	return err
}

func (r *Repo) RetryWebhook(ctx context.Context, id string, waitSeconds float64, lastError string) error {
	_, err := r.exec(ctx, `UPDATE notify.webhook_deliveries
		    SET attempts = attempts + 1, next_attempt_at = NOW() + make_interval(secs => $2),
		        last_error = $3, updated_at = NOW()
		  WHERE delivery_id = $1 AND state = 'pending'`, id, waitSeconds, lastError)
	return err
}

// WebhookDead reports whether this call ended the row: only then may its alert be raised.
func (r *Repo) WebhookDead(ctx context.Context, id string, addAttempts int, lastError string) (bool, error) {
	n, err := r.exec(ctx, `UPDATE notify.webhook_deliveries
		    SET state = 'dead', attempts = attempts + $2, last_error = $3, updated_at = NOW()
		  WHERE delivery_id = $1 AND state = 'pending'`, id, addAttempts, lastError)
	return n == 1, err
}
