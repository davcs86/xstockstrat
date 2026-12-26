package repository

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/ledger/internal/event"
)

var ErrIdempotentEventMissing = errors.New("idempotency key present but its event was not found")

const (
	// sequence is never listed: the column default draws it from the global sequence.
	insertEventSQL = `INSERT INTO ledger.events
  (event_id, event_type, source_service, correlation_id, stream_key,
   payload, metadata, occurred_at, recorded_at, user_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING sequence, recorded_at`
	claimKeySQL = `INSERT INTO ledger.idempotency_keys (idempotency_key, event_id)
VALUES ($1, $2) ON CONFLICT (idempotency_key) DO NOTHING
RETURNING event_id`
	lookupKeySQL = `SELECT e.event_id, e.sequence, e.recorded_at
  FROM ledger.idempotency_keys k
  JOIN ledger.events e ON e.event_id = k.event_id
 WHERE k.idempotency_key = $1`
	selectEvents   = "SELECT " + event.Columns + " FROM ledger.events"
	getEventSQL    = selectEvents + " WHERE event_id = $1"
	maxSequenceSQL = "SELECT COALESCE(MAX(sequence), 0) FROM ledger.events"
	replayBatchSQL = selectEvents + `
 WHERE ($1::text IS NULL OR stream_key = $1)
   AND ($2::text IS NULL OR event_type = $2)
   AND sequence > $3::bigint AND sequence <= $4::bigint
 ORDER BY sequence ASC LIMIT $5`
)

// conn is the statement surface of one held connection; *pgxpool.Conn and pgxmock both satisfy it.
type conn interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type EventRepo struct {
	acquire func(ctx context.Context) (c conn, release func(), err error)
}

func NewEventRepo(pool *pgxpool.Pool) *EventRepo {
	return &EventRepo{acquire: func(ctx context.Context) (conn, func(), error) {
		c, err := pool.Acquire(ctx)
		if err != nil {
			return nil, nil, err
		}
		return c, c.Release, nil
	}}
}

// NewEventRepoWithDB runs every statement on db, for tests that script the connection.
func NewEventRepoWithDB(db conn) *EventRepo {
	return &EventRepo{acquire: func(context.Context) (conn, func(), error) { return db, func() {}, nil }}
}

// AppendInput is one event to store. The JSON fields are bound as text: a []byte reaches JSONB as
// bytea. An empty CorrelationID or UserID is stored as NULL; an empty IdempotencyKey always inserts.
type AppendInput struct {
	EventID        string
	EventType      string
	SourceService  string
	CorrelationID  string
	StreamKey      string
	PayloadJSON    string
	MetadataJSON   string
	OccurredAt     time.Time
	RecordedAt     time.Time
	UserID         string
	IdempotencyKey string
}

func (in AppendInput) insertArgs() []any {
	return []any{in.EventID, in.EventType, in.SourceService, nullIfEmpty(in.CorrelationID), in.StreamKey,
		in.PayloadJSON, in.MetadataJSON, in.OccurredAt, in.RecordedAt, nullIfEmpty(in.UserID)}
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Append returns the stored event: for a repeated idempotency key, the first call's.
// It never follows the caller's cancellation: an append whose caller gave up is still stored.
func (r *EventRepo) Append(ctx context.Context, in AppendInput) (eventID string, sequence int64, recordedAt time.Time, err error) {
	ctx = context.WithoutCancel(ctx)
	c, release, err := r.acquire(ctx)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	defer release()
	if in.IdempotencyKey == "" {
		err = c.QueryRow(ctx, insertEventSQL, in.insertArgs()...).Scan(&sequence, &recordedAt)
		return in.EventID, sequence, recordedAt, err
	}
	return appendIdempotent(ctx, c, in)
}

// The duplicate lookup must run on c: a second pooled connection never arrives at pool size 1.
func appendIdempotent(ctx context.Context, c conn, in AppendInput) (eventID string, sequence int64, recordedAt time.Time, err error) {
	tx, err := c.Begin(ctx)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	err = tx.QueryRow(ctx, claimKeySQL, in.IdempotencyKey, in.EventID).Scan(&eventID)
	if errors.Is(err, pgx.ErrNoRows) {
		if err = tx.Rollback(ctx); err != nil {
			return "", 0, time.Time{}, err
		}
		err = c.QueryRow(ctx, lookupKeySQL, in.IdempotencyKey).Scan(&eventID, &sequence, &recordedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			err = ErrIdempotentEventMissing
		}
		return eventID, sequence, recordedAt, err
	}
	if err == nil {
		err = tx.QueryRow(ctx, insertEventSQL, in.insertArgs()...).Scan(&sequence, &recordedAt)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		_ = tx.Rollback(ctx)
		return "", 0, time.Time{}, err
	}
	return in.EventID, sequence, recordedAt, nil
}

// QueryFilter holds the QueryEvents conditions; a zero field adds none. Limit is the page size:
// Query reads one row more so the caller can tell whether a next page exists.
type QueryFilter struct {
	StreamKey     string
	EventType     string
	SourceService string
	OccurredFrom  *time.Time
	OccurredTo    *time.Time
	FromSequence  int64
	OwnerOnly     bool
	CallerUserID  string
	AfterSequence *int64
	Limit         int
}

func (r *EventRepo) Query(ctx context.Context, f QueryFilter) ([]event.Row, error) {
	var conds []string
	var args []any
	bind := func(arg any) string {
		args = append(args, arg)
		return "$" + strconv.Itoa(len(args))
	}
	if f.StreamKey != "" {
		conds = append(conds, "stream_key = "+bind(f.StreamKey))
	}
	if f.EventType != "" {
		conds = append(conds, "event_type = "+bind(f.EventType))
	}
	if f.SourceService != "" {
		conds = append(conds, "source_service = "+bind(f.SourceService))
	}
	if f.OccurredFrom != nil {
		conds = append(conds, "occurred_at >= "+bind(*f.OccurredFrom))
	}
	if f.OccurredTo != nil {
		conds = append(conds, "occurred_at <= "+bind(*f.OccurredTo))
	}
	if f.FromSequence != 0 {
		conds = append(conds, "sequence >= "+bind(f.FromSequence))
	}
	// An empty caller is still bound: user_id = '' matches nothing, NULL-owned rows included.
	if f.OwnerOnly {
		conds = append(conds, "user_id = "+bind(f.CallerUserID))
	}
	if f.AfterSequence != nil {
		conds = append(conds, "sequence > "+bind(*f.AfterSequence)+"::bigint")
	}
	sql := selectEvents
	if len(conds) > 0 {
		sql += " WHERE " + strings.Join(conds, " AND ")
	}
	sql += " ORDER BY sequence ASC LIMIT " + bind(f.Limit+1)
	return r.rows(ctx, sql, args...)
}

// Get returns nil with no error when no event has the id.
func (r *EventRepo) Get(ctx context.Context, eventID string) (*event.Row, error) {
	rows, err := r.rows(ctx, getEventSQL, eventID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *EventRepo) MaxSequence(ctx context.Context) (maxSequence int64, err error) {
	c, release, err := r.acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer release()
	err = c.QueryRow(context.WithoutCancel(ctx), maxSequenceSQL).Scan(&maxSequence)
	return maxSequence, err
}

// ReplayBatch reads rows with after < sequence <= bound; an empty streamKey or eventType matches any.
func (r *EventRepo) ReplayBatch(ctx context.Context, streamKey, eventType string, after, bound int64, limit int) ([]event.Row, error) {
	return r.rows(ctx, replayBatchSQL, nullIfEmpty(streamKey), nullIfEmpty(eventType), after, bound, limit)
}

// Reads wait for a connection under the caller's context, then run the statement detached from
// it: a cancellation mid-statement would close the pool's only connection.
func (r *EventRepo) rows(ctx context.Context, sql string, args ...any) ([]event.Row, error) {
	c, release, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	rows, err := c.Query(context.WithoutCancel(ctx), sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRow)
}

// The scan targets follow event.Columns order.
func scanRow(row pgx.CollectableRow) (event.Row, error) {
	var r event.Row
	err := row.Scan(&r.EventID, &r.EventType, &r.SourceService, &r.CorrelationID, &r.StreamKey,
		(*[]byte)(&r.Payload), (*[]byte)(&r.Metadata), &r.OccurredAt, &r.RecordedAt, &r.Sequence, &r.UserID)
	return r, err
}

// ErrorText is the text an INTERNAL status carries: the server's primary message when the
// database raised the error, else the driver's wording.
func ErrorText(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Message
	}
	return err.Error()
}
