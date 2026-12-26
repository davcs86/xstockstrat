package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/ledger/internal/event"
)

const exportSQL = "SELECT " + event.Columns + " FROM ledger.events WHERE user_id = $1 AND occurred_at BETWEEN $2 AND $3"

// ExportQuery scopes an export to one owner; an empty EventTypes means every type.
type ExportQuery struct {
	UserID     string
	Start, End time.Time
	EventTypes []string
}

// Export must read on its own connection, never the pool: a long export would freeze every append.
// emit must not keep its slice: the page is reused.
func Export(ctx context.Context, cfg *pgx.ConnConfig, q ExportQuery, emit func([]event.Row) error) error {
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return err
	}
	// Closing the connection, not the rows, ends an unfinished read: rows.Close drains the result.
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()

	sql, args := exportSQL, []any{q.UserID, q.Start, q.End}
	if len(q.EventTypes) > 0 {
		sql += " AND event_type = ANY($4)"
		args = append(args, q.EventTypes)
	}
	rows, err := conn.Query(ctx, sql+" ORDER BY sequence ASC", args...)
	if err != nil {
		return err
	}
	flush := func(page []event.Row) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return emit(page)
	}
	page := make([]event.Row, 0, event.ExportBatchSize)
	for rows.Next() {
		row, err := scanRow(rows)
		if err != nil {
			return err
		}
		if page = append(page, row); len(page) == event.ExportBatchSize {
			if err := flush(page); err != nil {
				return err
			}
			page = page[:0]
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(page) == 0 {
		return nil
	}
	return flush(page)
}
