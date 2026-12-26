// Package repository is notify's database layer. Every method runs one statement (or one batch) and
// returns plain values: the pool has a single connection, so a caller must never hold one while it
// waits for anything else.
package repository

import (
	"context"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// notify connects directly, so its pool counts against the shared connection budget.
const defaultMaxConns int32 = 1

// NewPool takes a config built by dbtls.PoolConfig. DB_POOL_MAX applies only as an integer > 0.
func NewPool(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	cfg.MaxConns = defaultMaxConns
	if n, err := strconv.ParseInt(os.Getenv("DB_POOL_MAX"), 10, 32); err == nil && n > 0 {
		cfg.MaxConns = int32(n)
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

// DB is what the repository needs of a pool. It offers no way to check a connection out.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

type Repo struct{ db DB }

func New(db DB) *Repo { return &Repo{db: db} }

// exec and collect drop the caller's cancellation: pgx closes the connection of a cancelled statement,
// and the only one is shared by every caller.
func (r *Repo) exec(ctx context.Context, sql string, args ...any) (int64, error) {
	tag, err := r.db.Exec(context.WithoutCancel(ctx), sql, args...)
	return tag.RowsAffected(), err
}

func collect[T any](ctx context.Context, r *Repo, scan pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	rows, err := r.db.Query(context.WithoutCancel(ctx), sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}

// nonNil keeps an empty id list from becoming NULL: "id = ANY(NULL)" is never true, and neither is its
// negation.
func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// nullable stores an empty optional string as NULL.
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
