package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IntentState mirrors the trading.v1.IntentState proto enum's integer values —
// the order_intents.state column is SMALLINT, never compared against a string literal.
const (
	IntentStateUnspecified int16 = 0
	IntentStatePending     int16 = 1
	IntentStateCompleted   int16 = 2
	IntentStateRejected    int16 = 3
	IntentStateUnknown     int16 = 4
)

type OrderIntentRecord struct {
	IntentID        string
	OrderID         string
	RequestHash     string
	State           int16
	BrokerAccountID string
	FirstResponse   []byte // JSONB, nil if unset
	LatestResponse  []byte
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// OrderIntentRepository is the insert-or-return-existing dedup store. An interface so
// internal/service tests can substitute a fake without a live DB.
type OrderIntentRepository interface {
	// InsertIntent does an ON CONFLICT DO NOTHING RETURNING insert. ok=true means this call owns
	// the intent (proceed to broker); ok=false means an existing row was found (GetIntentByID + branch).
	InsertIntent(ctx context.Context, rec *OrderIntentRecord) (ok bool, err error)
	GetIntentByID(ctx context.Context, intentID string) (*OrderIntentRecord, error)
	// ReclaimOrphanIntent is the single CAS shared by the reactive path and the sweeper.
	// reclaimed=false means already reclaimed or no longer stale — a safe no-op, not an error.
	ReclaimOrphanIntent(ctx context.Context, intentID string, staleBefore time.Time) (reclaimed bool, rec *OrderIntentRecord, err error)
	FinalizeIntent(ctx context.Context, intentID, orderID string, state int16, response []byte) error
	// ReopenFinishedIntent moves a COMPLETED/REJECTED intent back to PENDING for one more broker call,
	// guarded on the row being exactly the one seen. reopened=false means another caller changed it first.
	ReopenFinishedIntent(ctx context.Context, seen *OrderIntentRecord, orderID string) (reopened bool, err error)
	// SweepStalePending returns up to limit PENDING intents older than staleBefore.
	SweepStalePending(ctx context.Context, staleBefore time.Time, limit int) ([]*OrderIntentRecord, error)
	// ListUnknownForAccount returns every UNKNOWN-state intent for one broker account.
	ListUnknownForAccount(ctx context.Context, brokerAccountID string) ([]*OrderIntentRecord, error)
	// ResolveUnknownIntent CAS-transitions an UNKNOWN intent to COMPLETED/REJECTED, guarded on
	// state=Unknown. resolved=false means it was no longer UNKNOWN — a safe no-op, not an error.
	ResolveUnknownIntent(ctx context.Context, intentID string, newState int16, response []byte) (resolved bool, err error)
	// ReleasePendingIntent deletes a dedup row only while PENDING and only after a definite broker
	// non-processing: broker.ErrRateLimited, or a cancel the broker refused while the order is still
	// working or was replaced. released=false means the row was already reclaimed.
	ReleasePendingIntent(ctx context.Context, intentID string) (released bool, err error)
}

type pgOrderIntentRepo struct {
	pool *pgxpool.Pool
}

func NewOrderIntentRepo(pool *pgxpool.Pool) OrderIntentRepository {
	return &pgOrderIntentRepo{pool: pool}
}

const insertIntentSQL = `
INSERT INTO trading.order_intents
    (intent_id, order_id, request_hash, state, broker_account_id, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, now(), now())
ON CONFLICT (intent_id) DO NOTHING
RETURNING intent_id, order_id, request_hash, state, broker_account_id,
          first_response, latest_response, created_at, updated_at`

func (r *pgOrderIntentRepo) InsertIntent(ctx context.Context, rec *OrderIntentRecord) (bool, error) {
	row := r.pool.QueryRow(ctx, insertIntentSQL,
		rec.IntentID, rec.OrderID, rec.RequestHash, IntentStatePending, rec.BrokerAccountID)
	var out OrderIntentRecord
	err := row.Scan(&out.IntentID, &out.OrderID, &out.RequestHash, &out.State, &out.BrokerAccountID,
		&out.FirstResponse, &out.LatestResponse, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

const getIntentByIDSQL = `
SELECT intent_id, order_id, request_hash, state, broker_account_id,
       first_response, latest_response, created_at, updated_at
FROM trading.order_intents WHERE intent_id = $1`

func (r *pgOrderIntentRepo) GetIntentByID(ctx context.Context, intentID string) (*OrderIntentRecord, error) {
	row := r.pool.QueryRow(ctx, getIntentByIDSQL, intentID)
	var out OrderIntentRecord
	err := row.Scan(&out.IntentID, &out.OrderID, &out.RequestHash, &out.State, &out.BrokerAccountID,
		&out.FirstResponse, &out.LatestResponse, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

// reclaimOrphanIntentSQL is the single CAS shared by the reactive path and the sweeper.
const reclaimOrphanIntentSQL = `
UPDATE trading.order_intents
SET state = $1, updated_at = now()
WHERE intent_id = $2 AND state = $3 AND updated_at < $4
RETURNING intent_id, order_id, request_hash, broker_account_id, updated_at`

func (r *pgOrderIntentRepo) ReclaimOrphanIntent(ctx context.Context, intentID string, staleBefore time.Time) (bool, *OrderIntentRecord, error) {
	row := r.pool.QueryRow(ctx, reclaimOrphanIntentSQL, IntentStateUnknown, intentID, IntentStatePending, staleBefore)
	var out OrderIntentRecord
	err := row.Scan(&out.IntentID, &out.OrderID, &out.RequestHash, &out.BrokerAccountID, &out.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil, nil
		}
		return false, nil, err
	}
	return true, &out, nil
}

// finalizeIntentSQL's WHERE state=Pending guard fires the CAS at most once per row; a 0-row
// affect (a reclaimed row) is a deliberate no-op — resurrecting it reintroduces the ambiguity.
const finalizeIntentSQL = `
UPDATE trading.order_intents
SET state = $1, order_id = $2,
    first_response = COALESCE(first_response, $3), latest_response = $3, updated_at = now()
WHERE intent_id = $4 AND state = $5
RETURNING intent_id`

// jsonbArg binds a response as text: under QueryExecModeExec (PgBouncer) a []byte is sent as bytea,
// which a JSONB column refuses.
func jsonbArg(response []byte) any {
	if response == nil {
		return nil
	}
	return string(response)
}

func (r *pgOrderIntentRepo) FinalizeIntent(ctx context.Context, intentID, orderID string, state int16, response []byte) error {
	row := r.pool.QueryRow(ctx, finalizeIntentSQL, state, orderID, jsonbArg(response), intentID, IntentStatePending)
	var discard string
	err := row.Scan(&discard)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Deliberate no-op — the intent was already reclaimed to UNKNOWN between this
			// handler's broker call starting and returning. Not an error.
			return nil
		}
		return err
	}
	return nil
}

const reopenFinishedIntentSQL = `
UPDATE trading.order_intents SET state = $1, order_id = $2, updated_at = now()
WHERE intent_id = $3 AND state IN ($4, $5) AND updated_at = $6
RETURNING intent_id`

func (r *pgOrderIntentRepo) ReopenFinishedIntent(ctx context.Context, seen *OrderIntentRecord, orderID string) (bool, error) {
	var discard string
	err := r.pool.QueryRow(ctx, reopenFinishedIntentSQL, IntentStatePending, orderID, seen.IntentID,
		IntentStateCompleted, IntentStateRejected, seen.UpdatedAt).Scan(&discard)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// releasePendingIntentSQL is the only DELETE on trading.order_intents; the state guard is the same CAS
// the sweeper races on, so a finalized or reclaimed row can never be removed (TRADING-8).
const releasePendingIntentSQL = `
DELETE FROM trading.order_intents WHERE intent_id = $1 AND state = $2 RETURNING intent_id`

func (r *pgOrderIntentRepo) ReleasePendingIntent(ctx context.Context, intentID string) (bool, error) {
	var discard string
	if err := r.pool.QueryRow(ctx, releasePendingIntentSQL, intentID, IntentStatePending).Scan(&discard); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

const sweepSelectSQL = `
SELECT intent_id, order_id, request_hash, broker_account_id
FROM trading.order_intents
WHERE state = $1 AND updated_at < $2
ORDER BY updated_at
LIMIT $3`

func (r *pgOrderIntentRepo) SweepStalePending(ctx context.Context, staleBefore time.Time, limit int) ([]*OrderIntentRecord, error) {
	rows, err := r.pool.Query(ctx, sweepSelectSQL, IntentStatePending, staleBefore, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*OrderIntentRecord
	for rows.Next() {
		var rec OrderIntentRecord
		if err := rows.Scan(&rec.IntentID, &rec.OrderID, &rec.RequestHash, &rec.BrokerAccountID); err != nil {
			return nil, err
		}
		out = append(out, &rec)
	}
	return out, rows.Err()
}

const listUnknownForAccountSQL = `
SELECT intent_id, order_id, request_hash, state, broker_account_id,
       first_response, latest_response, created_at, updated_at
FROM trading.order_intents
WHERE broker_account_id = $1 AND state = $2`

func (r *pgOrderIntentRepo) ListUnknownForAccount(ctx context.Context, brokerAccountID string) ([]*OrderIntentRecord, error) {
	rows, err := r.pool.Query(ctx, listUnknownForAccountSQL, brokerAccountID, IntentStateUnknown)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*OrderIntentRecord
	for rows.Next() {
		var rec OrderIntentRecord
		if err := rows.Scan(&rec.IntentID, &rec.OrderID, &rec.RequestHash, &rec.State, &rec.BrokerAccountID,
			&rec.FirstResponse, &rec.LatestResponse, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, &rec)
	}
	return out, rows.Err()
}

const resolveUnknownIntentSQL = `
UPDATE trading.order_intents
SET state = $1, latest_response = $2, updated_at = now()
WHERE intent_id = $3 AND state = $4
RETURNING intent_id`

func (r *pgOrderIntentRepo) ResolveUnknownIntent(ctx context.Context, intentID string, newState int16, response []byte) (bool, error) {
	row := r.pool.QueryRow(ctx, resolveUnknownIntentSQL, newState, jsonbArg(response), intentID, IntentStateUnknown)
	var discard string
	err := row.Scan(&discard)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
