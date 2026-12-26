package repository

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// Message is the text of err for a status or a log line: the server's own message, or a fixed phrase,
// because the driver's connection errors name the database user and host.
func Message(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Message
	}
	return "database unavailable"
}

// Code is the SQLSTATE of err, or "error". Paths that handle message content log only this: a server
// message can quote row values.
func Code(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code != "" {
		return pgErr.Code
	}
	return "error"
}
