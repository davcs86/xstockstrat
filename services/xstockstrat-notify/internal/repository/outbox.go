package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// QueuedEmail is an outbox row that is due.
type QueuedEmail struct {
	ID, AlertID, Recipient, Subject, Text string

	Attempts int
}

// SweptEmail is a finished outbox row whose alert has not been raised.
type SweptEmail struct {
	ID, AlertID, State, Fallback, RerouteReason string

	Attempts     int
	LastError    string // "unknown" when the row holds none
	FallbackSent bool
}

// EnqueueEmail does nothing when the alert already has a row: at most one email per alert.
func (r *Repo) EnqueueEmail(ctx context.Context, alertID, recipient, subject, text string) error {
	_, err := r.exec(ctx, `INSERT INTO notify.email_outbox (alert_id, recipient, subject, text_body)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (alert_id) DO NOTHING`, alertID, recipient, subject, text)
	return err
}

// SweepEmails repeats the predicate of idx_email_outbox_needs_alert.
func (r *Repo) SweepEmails(ctx context.Context, exclude []string, limit int) ([]SweptEmail, error) {
	return collect(ctx, r, pgx.RowToStructByPos[SweptEmail], `SELECT outbox_id::text, alert_id::text, state, COALESCE(fallback, ''), COALESCE(reroute_reason, ''),
		        attempts, COALESCE(last_error, 'unknown'), fallback_sent_at IS NOT NULL
		   FROM notify.email_outbox
		  WHERE escalated_at IS NULL AND (state = 'undelivered' OR (state = 'rerouted' AND (reroute_reason = 'lost_config' OR fallback_sent_at IS NULL)))
		    AND NOT (outbox_id = ANY($1::uuid[]))
		  ORDER BY outbox_id
		  LIMIT $2`, nonNil(exclude), limit)
}

// StampEscalated records that the rows' alert was raised.
func (r *Repo) StampEscalated(ctx context.Context, ids []string) error {
	_, err := r.exec(ctx, `UPDATE notify.email_outbox SET escalated_at = NOW(), updated_at = NOW()
		  WHERE outbox_id = ANY($1::uuid[]) AND escalated_at IS NULL`, nonNil(ids))
	return err
}

func (r *Repo) PendingEmails(ctx context.Context) (int, error) {
	counts, err := collect(ctx, r, pgx.RowTo[int], `SELECT COUNT(*)::int FROM notify.email_outbox WHERE state = 'pending'`)
	if err != nil {
		return 0, err
	}
	return counts[0], nil
}

func (r *Repo) DueEmails(ctx context.Context, exclude []string, limit int) ([]QueuedEmail, error) {
	return collect(ctx, r, pgx.RowToStructByPos[QueuedEmail], `SELECT outbox_id::text, alert_id::text, recipient, subject, text_body, attempts
		   FROM notify.email_outbox
		  WHERE state = 'pending' AND next_attempt_at <= NOW()
		    AND NOT (outbox_id = ANY($1::uuid[]))
		  ORDER BY next_attempt_at
		  LIMIT $2`, nonNil(exclude), limit)
}

// Every terminal update clears the message content: a CHECK allows it on pending rows only.

func (r *Repo) EmailDelivered(ctx context.Context, id string) error {
	_, err := r.exec(ctx, `UPDATE notify.email_outbox
		    SET state = 'delivered', attempts = attempts + 1, last_error = NULL,
		        recipient = NULL, subject = NULL, text_body = NULL, updated_at = NOW()
		  WHERE outbox_id = $1 AND state = 'pending'`, id)
	return err
}

func (r *Repo) RetryEmail(ctx context.Context, id string, waitSeconds float64, errorClass string) error {
	_, err := r.exec(ctx, `UPDATE notify.email_outbox
		    SET attempts = attempts + 1, next_attempt_at = NOW() + make_interval(secs => $2),
		        last_error = $3, updated_at = NOW()
		  WHERE outbox_id = $1 AND state = 'pending'`, id, waitSeconds, errorClass)
	return err
}

// EmailRerouted reports whether this call ended the row: only then may SendGrid be asked to send it.
func (r *Repo) EmailRerouted(ctx context.Context, id, reason, fallback string) (bool, error) {
	n, err := r.exec(ctx, `UPDATE notify.email_outbox
		    SET state = 'rerouted', reroute_reason = $2, fallback = $3, last_error = NULL,
		        recipient = NULL, subject = NULL, text_body = NULL, updated_at = NOW()
		  WHERE outbox_id = $1 AND state = 'pending'`, id, reason, fallback)
	return n == 1, err
}

// EmailUndelivered reports whether this call ended the row: only then may its side effects run.
func (r *Repo) EmailUndelivered(ctx context.Context, id, fallback string, addAttempts int, errorClass string) (bool, error) {
	n, err := r.exec(ctx, `UPDATE notify.email_outbox
		    SET state = 'undelivered', fallback = $2, attempts = attempts + $3, last_error = $4,
		        recipient = NULL, subject = NULL, text_body = NULL, updated_at = NOW()
		  WHERE outbox_id = $1 AND state = 'pending'`, id, fallback, addAttempts, errorClass)
	return n == 1, err
}

func (r *Repo) EmailFallbackSent(ctx context.Context, id string) error {
	_, err := r.exec(ctx, `UPDATE notify.email_outbox SET fallback_sent_at = NOW(), updated_at = NOW()
		  WHERE outbox_id = $1 AND fallback = 'sendgrid' AND fallback_sent_at IS NULL`, id)
	return err
}
