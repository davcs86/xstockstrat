// Package repository is the only code that talks to PostgreSQL. It knows no proto message.
//
// Under PgBouncer (DB_PGBOUNCER) pgx cannot ask the server for parameter types, so a parameter whose Go
// type does not name its SQL type carries a cast in the statement.
package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// defaultMaxConns caps the pool to stay within the shared DB connection budget (root CLAUDE.md).
const defaultMaxConns int32 = 2

// NewPool opens a pgxpool with MaxConns bounded by DB_POOL_MAX (default 2).
func NewPool(ctx context.Context, connStr string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.ParseConfig: %w", err)
	}
	cfg.MaxConns = defaultMaxConns
	if n, err := strconv.ParseInt(os.Getenv("DB_POOL_MAX"), 10, 32); err == nil && n > 0 {
		cfg.MaxConns = int32(n)
	}
	// Transaction pooling may run consecutive queries on different backends, so named prepared
	// statements are unsafe there.
	if v := os.Getenv("DB_PGBOUNCER"); v == "true" || v == "1" {
		cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Pool is what a Store needs of a pgxpool.Pool.
type Pool interface {
	querier
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Store holds every ingest statement.
type Store struct{ pool Pool }

// NewStore returns a Store on pool.
func NewStore(pool Pool) *Store { return &Store{pool: pool} }

// clean drops the database user and name that pgx puts into connection errors: the text reaches
// callers and stored rows.
func clean(err error) error {
	var connect *pgconn.ConnectError
	if errors.As(err, &connect) {
		return connect.Unwrap()
	}
	return err
}

// microseconds drops the digits timestamptz cannot hold: PostgreSQL would round them, Python never
// sent them.
func microseconds(args []any) []any {
	for i, a := range args {
		switch t := a.(type) {
		case time.Time:
			args[i] = t.Truncate(time.Microsecond)
		case *time.Time:
			if t != nil {
				args[i] = t.Truncate(time.Microsecond)
			}
		}
	}
	return args
}

func exec(ctx context.Context, q querier, sql string, args ...any) (rows int64, err error) {
	tag, err := q.Exec(ctx, sql, microseconds(args)...)
	return tag.RowsAffected(), clean(err)
}

func all[T any](ctx context.Context, q querier, scan func(pgx.CollectableRow) (T, error), sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, microseconds(args)...)
	if err != nil {
		return nil, clean(err)
	}
	out, err := pgx.CollectRows(rows, scan)
	return out, clean(err)
}

// first returns nil when the statement yields no row.
func first[T any](ctx context.Context, q querier, scan func(pgx.CollectableRow) (T, error), sql string, args ...any) (*T, error) {
	out, err := all(ctx, q, scan, sql, args...)
	if err != nil || len(out) == 0 {
		return nil, err
	}
	return &out[0], nil
}

// inTx commits when fn succeeds and rolls back otherwise.
func (s *Store) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return clean(pgx.BeginFunc(ctx, s.pool, fn))
}

// textArray never binds NULL: a nil slice, which is what protobuf returns for an empty list, would
// violate the NOT NULL array columns.
func textArray(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}
