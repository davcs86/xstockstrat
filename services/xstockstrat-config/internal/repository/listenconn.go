package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/config/internal/feed"
)

const closeLimit = time.Second

// listenConn is a pool connection held for as long as it listens, so that the pool's maximum is the
// service's whole connection count.
type listenConn struct {
	held *pgxpool.Conn
	conn *pgx.Conn // held forgets it on release
}

func AcquireListener(pool *pgxpool.Pool) feed.Acquire {
	return func(ctx context.Context) (feed.Conn, error) {
		c, err := pool.Acquire(ctx)
		if err != nil {
			return nil, plain(err)
		}
		return &listenConn{c, c.Conn()}, nil
	}
}

func (l *listenConn) Listen(ctx context.Context, channel string) error {
	_, err := l.conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize())
	return plain(err)
}

func (l *listenConn) Wait(ctx context.Context, until time.Time) (*feed.Notification, bool, error) {
	bounded, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	n, err := l.conn.WaitForNotification(bounded)
	switch {
	case n != nil: // an error that came with it shows again on the next call
		return &feed.Notification{Channel: n.Channel, Payload: n.Payload}, false, nil
	case err != nil && bounded.Err() != nil && ctx.Err() == nil && !l.Broken():
		return nil, true, nil
	default:
		return nil, false, plain(err)
	}
}

func (l *listenConn) Notify(ctx context.Context, channel, payload string) error {
	_, err := l.conn.Exec(ctx, notifySQL, channel, payload)
	return plain(err)
}

func (l *listenConn) Broken() bool { return l.conn.IsClosed() }

// Close closes the connection before it gives it back: a session that still listens must not serve
// queries.
func (l *listenConn) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), closeLimit)
	defer cancel()
	_ = l.conn.Close(ctx)
	l.held.Release()
}
