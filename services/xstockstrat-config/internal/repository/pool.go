// Package repository is the config service's database layer.
package repository

import (
	"context"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// Two direct connections are this service's budget (root CLAUDE.md); the listener holds one.
	defaultMaxConns int32 = 2
	statementLimit        = 15 * time.Second
	idleLimit             = 10 * time.Second
	connectLimit          = 2 * time.Minute
)

// NewPool takes a config built by dbtls.PoolConfig. DB_POOL_MAX applies only as an integer > 0; at 1
// the listener takes the only connection and the first load waits forever.
func NewPool(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	cfg.MaxConns = defaultMaxConns
	if n, err := strconv.ParseInt(os.Getenv("DB_POOL_MAX"), 10, 32); err == nil && n > 0 {
		cfg.MaxConns = int32(n)
	}
	cfg.MaxConnIdleTime = idleLimit
	cfg.HealthCheckPeriod = idleLimit
	// Without a limit, acquiring a connection whose peer vanished blocks the ordered queue for minutes.
	cfg.PingTimeout = statementLimit
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = connectLimit
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(statementLimit.Milliseconds(), 10)
	dialer := net.Dialer{KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 10 * time.Second}}
	cfg.ConnConfig.DialFunc = dialer.DialContext
	return pgxpool.NewWithConfig(ctx, cfg)
}
