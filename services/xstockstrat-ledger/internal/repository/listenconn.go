package repository

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/notifier"
)

// recorded_at must be bound as the NOTIFY stub's own text: it keeps the microseconds of the
// primary key and lets the read exclude every other chunk.
const resolveEventSQL = selectEvents + " WHERE event_id = $1 AND recorded_at = $2::timestamptz"

// listenConn runs single statements only, never a transaction or a bulk read: every stream waits
// behind whatever the listener connection is doing (LEDGER-8).
type listenConn struct {
	conn *pgx.Conn
	// The statement_timeout the session holds, in milliseconds.
	applied int
}

// DialListener takes a config built by dbtls.ConnConfig.
func DialListener(cfg *pgx.ConnConfig, timeoutMs func() int) notifier.Dial {
	return func(ctx context.Context, onNotify func(payload string)) (notifier.Conn, error) {
		cfg := cfg.Copy()
		ms := timeoutMs()
		cfg.RuntimeParams["statement_timeout"] = strconv.Itoa(ms)
		cfg.OnNotification = func(_ *pgconn.PgConn, n *pgconn.Notification) { onNotify(n.Payload) }
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return &listenConn{conn: conn, applied: ms}, nil
	}
}

func (l *listenConn) Listen(ctx context.Context, channel string) error {
	_, err := l.conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize())
	return err
}

func (l *listenConn) Wait(ctx context.Context) error {
	_, err := l.conn.WaitForNotification(ctx)
	return err
}

func (l *listenConn) Resolve(ctx context.Context, eventID, recordedAtText string, timeoutMs int) (*event.Row, error) {
	if timeoutMs != l.applied {
		if _, err := l.conn.Exec(ctx, "SET statement_timeout = "+strconv.Itoa(timeoutMs)); err != nil {
			return nil, serverError(err)
		}
		l.applied = timeoutMs
	}
	rows, err := l.conn.Query(ctx, resolveEventSQL, eventID, recordedAtText)
	if err != nil {
		return nil, serverError(err)
	}
	found, err := pgx.CollectRows(rows, scanRow)
	if err != nil || len(found) == 0 {
		return nil, serverError(err)
	}
	return &found[0], nil
}

func (l *listenConn) Close(ctx context.Context) error { return l.conn.Close(ctx) }

// resolveError reads as the server's primary message, the text a stream's gap status carries,
// and keeps the SQLSTATE the notifier classifies a statement timeout by.
type resolveError struct{ pg *pgconn.PgError }

func (e *resolveError) Error() string    { return e.pg.Message }
func (e *resolveError) SQLState() string { return e.pg.Code }

// serverError leaves nil and client-side errors as they are.
func serverError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return &resolveError{pg: pgErr}
	}
	return err
}
