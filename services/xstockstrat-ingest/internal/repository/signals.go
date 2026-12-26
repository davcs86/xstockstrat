package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/signals"
)

// SourceIsActive reports whether owner holds an active source with that slug.
func (s *Store) SourceIsActive(ctx context.Context, owner, slug string) (bool, error) {
	found, err := first(ctx, s.pool, pgx.RowTo[string],
		`SELECT slug FROM ingest.signal_sources WHERE user_id = $1 AND slug = $2 AND active = TRUE`, owner, slug)
	return found != nil, err
}

var errDuplicate = errors.New("duplicate signal")

// InsertSignal stores a signal unless it repeats the owner's claim on (source, symbol, direction): the
// claim is free when it is older than windowHours or when the conviction or expiry differs. A repeat
// rolls the inserted row back and returns fresh=false.
func (s *Store) InsertSignal(ctx context.Context, r signals.Row, windowHours int64) (id int64, fresh bool, err error) {
	var conviction *string
	if r.Conviction != nil {
		text := pycompat.DecimalText(*r.Conviction)
		conviction = &text
	}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		inserted, err := first(ctx, tx, pgx.RowTo[int64], `INSERT INTO ingest.newsletter_signals
			(source, symbol, direction, conviction, valid_from, valid_until, headline, raw_url, tags, user_id)
			VALUES ($1, $2, $3, $4::text::numeric, $5, $6, NULLIF($7, ''), NULLIF($8, ''), $9, $10) RETURNING id`,
			r.Source, r.Symbol, r.Direction, conviction, r.ValidFrom, r.ValidUntil, r.Headline, r.RawURL, textArray(r.Tags), r.Owner)
		if err != nil {
			return err
		}
		id = *inserted
		claimed, err := first(ctx, tx, pgx.RowTo[int64], `INSERT INTO ingest.signal_dedup_claims
			(user_id, source, symbol, direction, signal_id, conviction, valid_until, claimed_at)
			VALUES ($1, $2, $3, $4, $5, $6::text::numeric, $7, NOW())
			ON CONFLICT (user_id, source, symbol, direction) DO UPDATE
				SET signal_id = EXCLUDED.signal_id, conviction = EXCLUDED.conviction,
				    valid_until = EXCLUDED.valid_until, claimed_at = EXCLUDED.claimed_at
				WHERE ingest.signal_dedup_claims.claimed_at < NOW() - make_interval(hours => $8::int)
				   OR ingest.signal_dedup_claims.conviction IS DISTINCT FROM EXCLUDED.conviction
				   OR ingest.signal_dedup_claims.valid_until IS DISTINCT FROM EXCLUDED.valid_until
			RETURNING signal_id`,
			r.Owner, r.Source, r.Symbol, r.Direction, id, conviction, r.ValidUntil, windowHours)
		if err == nil && claimed == nil {
			return errDuplicate
		}
		return err
	})
	if errors.Is(err, errDuplicate) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// ClaimedSignal returns the id holding the claim r repeats; nil when the claim is gone.
func (s *Store) ClaimedSignal(ctx context.Context, r signals.Row) (*int64, error) {
	return first(ctx, s.pool, pgx.RowTo[int64], `SELECT signal_id FROM ingest.signal_dedup_claims
		WHERE user_id = $1 AND source = $2 AND symbol = $3 AND direction = $4`, r.Owner, r.Source, r.Symbol, r.Direction)
}

// Signals returns stored signals, the latest arrival first.
func (s *Store) Signals(ctx context.Context, q signals.Query) ([]signals.Stored, error) {
	predicate, usesOwner := scopePredicate(q.Scope, 1)
	conditions := []string{predicate}
	var args []any
	if usesOwner {
		args = append(args, q.Owner)
	}
	where := func(format string, v any) {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf(format, len(args)))
	}
	if q.Source != "" {
		where("source = $%d", q.Source)
	}
	if q.Symbol != "" {
		where("symbol = $%d", q.Symbol)
	}
	if q.Direction != "" {
		where("direction = $%d", q.Direction)
	}
	if q.ActiveSince != nil {
		where("valid_from <= $%d", *q.ActiveBy)
		where("(valid_until IS NULL OR valid_until >= $%d)", *q.ActiveSince)
	}
	args = append(args, q.Limit, q.Offset)
	return all(ctx, s.pool, func(row pgx.CollectableRow) (r signals.Stored, err error) {
		err = row.Scan(&r.ID, &r.Owner, &r.Source, &r.Symbol, &r.Direction, &r.Conviction, &r.ValidFrom, &r.ValidUntil,
			&r.Headline, &r.RawURL, &r.Tags, &r.IngestedAt)
		return r, err
	}, fmt.Sprintf(`SELECT id, user_id, source, symbol, direction, conviction::float8, valid_from, valid_until,
			COALESCE(headline, ''), COALESCE(raw_url, ''), tags, ingested_at
		FROM ingest.newsletter_signals WHERE %s ORDER BY ingested_at DESC LIMIT $%d OFFSET $%d::text::bigint`,
		strings.Join(conditions, " AND "), len(args)-1, len(args)), args...)
}
