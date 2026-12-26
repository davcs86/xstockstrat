// Package repository is identity's database layer: every SQL statement of the service.
package repository

import (
	"context"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Identity's whole share of the direct connection budget (root CLAUDE.md § Connection Pool Budget).
const defaultMaxConns int32 = 2

// NewPool takes a config built by dbtls.PoolConfig. DB_POOL_MAX applies only as an integer > 0.
func NewPool(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	cfg.MaxConns = defaultMaxConns
	if n, err := strconv.ParseInt(os.Getenv("DB_POOL_MAX"), 10, 32); err == nil && n > 0 {
		cfg.MaxConns = int32(n)
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
