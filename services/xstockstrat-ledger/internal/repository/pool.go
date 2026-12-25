// Package repository is the ledger's database layer: the query pool, event reads and writes, export.
package repository

import (
	"context"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// One query connection plus the listener is the ledger's whole direct-connection budget.
const defaultMaxConns int32 = 1

// NewPool takes a config built by dbtls.PoolConfig. DB_POOL_MAX applies only as an integer > 0.
func NewPool(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	cfg.MaxConns = defaultMaxConns
	if n, err := strconv.ParseInt(os.Getenv("DB_POOL_MAX"), 10, 32); err == nil && n > 0 {
		cfg.MaxConns = int32(n)
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
