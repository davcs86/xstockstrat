package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/identity/internal/wire"
)

// dbQuerier is satisfied by *pgxpool.Pool, pgx.Tx and pgxmock.
type dbQuerier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repo binds every uuid, interval and jsonb argument as a Go string: the server then parses it, and
// its error text for a malformed id is part of the replies.
type Repo struct{ db dbQuerier }

func New(pool *pgxpool.Pool) *Repo { return NewWithDB(pool) }

func NewWithDB(db dbQuerier) *Repo { return &Repo{db: db} }

// ErrNotFound: the statement matched no row.
var ErrNotFound = errors.New("no row")

const (
	codeUniqueViolation = "23505"
	codeCheckViolation  = "23514"
)

func IsUniqueViolation(err error) bool { return sqlState(err) == codeUniqueViolation }

func IsCheckViolation(err error) bool { return sqlState(err) == codeCheckViolation }

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func constraint(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

// ErrorText is the message replies and logs carry: a server error's own message, without the
// severity and SQLSTATE pgx adds around it.
func ErrorText(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Message
	}
	return err.Error()
}

// one scans a single row and reports no row as ErrNotFound.
func one(row pgx.Row, into ...any) error {
	err := row.Scan(into...)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (r *Repo) exec(ctx context.Context, sql string, args ...any) error {
	_, err := r.db.Exec(ctx, sql, args...)
	return err
}

// texts reads a one-column result; it returns an empty slice, never nil, when no row matched.
func (r *Repo) texts(ctx context.Context, sql string, args ...any) ([]string, error) {
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func millis(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	m := wire.Millis(*t)
	return &m
}
