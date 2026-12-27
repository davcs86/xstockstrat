package repository

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// databaseError reads as the server's primary message, the text clients and logs carry.
type databaseError struct{ pg *pgconn.PgError }

func (e *databaseError) Error() string { return e.pg.Message }
func (e *databaseError) Unwrap() error { return e.pg }

// plain gives a server error its short text and leaves every other error alone.
func plain(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return &databaseError{pg}
	}
	return err
}

// CallerError reports a CHECK or UNIQUE violation: the write was wrong, not the database.
func CallerError(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && (pg.Code == "23514" || pg.Code == "23505")
}
