package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/sources"
)

const sourceColumns = `user_id, slug, display_name, source_type, extractor_module, credentials_ref, active, config_json::text,
	last_seen_at, last_error, signals_fed, reliability_weight, origin_template_id, origin_template_version, extraction_instructions`

func scanSource(row pgx.CollectableRow) (sources.Row, error) {
	var r sources.Row
	err := row.Scan(&r.UserID, &r.Slug, &r.DisplayName, &r.SourceType, &r.ExtractorModule, &r.CredentialsRef, &r.Active, &r.ConfigJSON,
		&r.LastSeenAt, &r.LastError, &r.SignalsFed, &r.ReliabilityWeight, &r.OriginTemplateID, &r.OriginTemplateVersion, &r.ExtractionInstructions)
	return r, err
}

// scopePredicate returns a WHERE fragment and whether it uses parameter n as the owner. An unknown
// scope reads as own and system.
func scopePredicate(scope signals.Scope, n int) (sql string, usesOwner bool) {
	switch scope {
	case signals.ScopeOwn:
		return fmt.Sprintf("user_id = $%d", n), true
	case signals.ScopeSystem:
		return "user_id = '" + sources.SystemOwner + "'", false
	}
	return fmt.Sprintf("(user_id = $%d OR user_id = '%s')", n, sources.SystemOwner), true
}

// ActiveSources returns every owner's active sources: only the poller reads across owners.
func (s *Store) ActiveSources(ctx context.Context) ([]sources.Row, error) {
	return all(ctx, s.pool, scanSource, `SELECT `+sourceColumns+` FROM ingest.signal_sources WHERE active = TRUE ORDER BY created_at ASC`)
}

// Sources returns the sources owner may see under scope, oldest first.
func (s *Store) Sources(ctx context.Context, owner string, scope signals.Scope, includeInactive bool) ([]sources.Row, error) {
	predicate, usesOwner := scopePredicate(scope, 1)
	var args []any
	if usesOwner {
		args = append(args, owner)
	}
	if !includeInactive {
		predicate += " AND active = TRUE"
	}
	return all(ctx, s.pool, scanSource, `SELECT `+sourceColumns+` FROM ingest.signal_sources WHERE `+predicate+` ORDER BY created_at ASC`, args...)
}

func slugHolders(ctx context.Context, q querier, slug string) ([]string, error) {
	return all(ctx, q, pgx.RowTo[string], `SELECT user_id FROM ingest.signal_sources WHERE slug = $1 ORDER BY user_id`, slug)
}

// SlugHolders names every owner of slug, whoever asks: the reserved-slug rules need the full set.
func (s *Store) SlugHolders(ctx context.Context, slug string) ([]string, error) {
	return slugHolders(ctx, s.pool, slug)
}

// Source returns nil when the owner holds no source with that slug.
func (s *Store) Source(ctx context.Context, owner, slug string) (*sources.Row, error) {
	return first(ctx, s.pool, scanSource, `SELECT `+sourceColumns+` FROM ingest.signal_sources WHERE user_id = $1 AND slug = $2`, owner, slug)
}

// RegisterSource inserts a source for owner after check accepts the slug's current holders. Registers
// of one slug are serialized, so two owners cannot both pass the check. A non-nil origin records the
// template the source came from.
func (s *Store) RegisterSource(ctx context.Context, owner string, w sources.Write, origin *sources.Origin, check func(holders []string) error) (*sources.Row, error) {
	var out *sources.Row
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := exec(ctx, tx, `SELECT pg_advisory_xact_lock(hashtext($1))`, w.Slug); err != nil {
			return err
		}
		holders, err := slugHolders(ctx, tx, w.Slug)
		if err != nil {
			return err
		}
		if err := check(holders); err != nil {
			return err
		}
		out, err = first(ctx, tx, scanSource, `INSERT INTO ingest.signal_sources
			(slug, display_name, source_type, extractor_module, credentials_ref, config_json, active, reliability_weight, user_id, extraction_instructions)
			VALUES ($1, $2, $3, $4, $5, $6::text::jsonb, TRUE, $7, $8, $9) RETURNING `+sourceColumns,
			w.Slug, w.DisplayName, w.SourceType, w.ExtractorModule, w.CredentialsRef, w.ConfigJSON, w.ReliabilityWeight, owner, w.ExtractionInstructions)
		if err != nil || origin == nil {
			return err
		}
		out, err = first(ctx, tx, scanSource, `UPDATE ingest.signal_sources SET origin_template_id = $3, origin_template_version = $4
			WHERE user_id = $1 AND slug = $2 RETURNING `+sourceColumns, owner, w.Slug, origin.TemplateID, origin.Version)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateSource writes merged columns; it never touches active. nil means the row is gone.
func (s *Store) UpdateSource(ctx context.Context, owner string, w sources.Write) (*sources.Row, error) {
	return first(ctx, s.pool, scanSource, `UPDATE ingest.signal_sources SET display_name = $2, source_type = $3, extractor_module = $4,
		credentials_ref = $5, config_json = $6::text::jsonb, reliability_weight = $7, extraction_instructions = $9
		WHERE slug = $1 AND user_id = $8 RETURNING `+sourceColumns,
		w.Slug, w.DisplayName, w.SourceType, w.ExtractorModule, w.CredentialsRef, w.ConfigJSON, w.ReliabilityWeight, owner, w.ExtractionInstructions)
}

// SetSourceActive returns nil when the owner holds no such source.
func (s *Store) SetSourceActive(ctx context.Context, owner, slug string, active bool) (*sources.Row, error) {
	return first(ctx, s.pool, scanSource, `UPDATE ingest.signal_sources SET active = $3 WHERE user_id = $1 AND slug = $2 RETURNING `+sourceColumns,
		owner, slug, active)
}

// MarkSourceFed records a new signal: it clears the last error.
func (s *Store) MarkSourceFed(ctx context.Context, owner, slug string) error {
	_, err := exec(ctx, s.pool, `UPDATE ingest.signal_sources SET last_seen_at = NOW(), signals_fed = signals_fed + 1, last_error = NULL
		WHERE user_id = $1 AND slug = $2`, owner, slug)
	return err
}

func (s *Store) MarkSourceError(ctx context.Context, owner, slug, reason string) error {
	_, err := exec(ctx, s.pool, `UPDATE ingest.signal_sources SET last_error = $3 WHERE user_id = $1 AND slug = $2`, owner, slug, reason)
	return err
}

// TouchSource records that a source is alive without counting a signal: it sent a duplicate.
func (s *Store) TouchSource(ctx context.Context, owner, slug string) error {
	_, err := exec(ctx, s.pool, `UPDATE ingest.signal_sources SET last_seen_at = NOW() WHERE user_id = $1 AND slug = $2`, owner, slug)
	return err
}
