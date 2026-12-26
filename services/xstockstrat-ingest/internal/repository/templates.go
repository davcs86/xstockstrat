package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/xstockstrat/ingest/internal/sources"
)

const templateColumns = `template_id, name, description, payload::text, version, retired_at, created_by, created_at, updated_at`

func scanTemplate(row pgx.CollectableRow) (sources.TemplateRow, error) {
	var r sources.TemplateRow
	err := row.Scan(&r.TemplateID, &r.Name, &r.Description, &r.Payload, &r.Version, &r.RetiredAt, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

// ActiveTemplates returns the catalog, oldest first, without retired templates.
func (s *Store) ActiveTemplates(ctx context.Context) ([]sources.TemplateRow, error) {
	return all(ctx, s.pool, scanTemplate, `SELECT `+templateColumns+` FROM ingest.source_templates WHERE retired_at IS NULL ORDER BY created_at ASC`)
}

// Template returns a template, retired or not; nil when it does not exist.
func (s *Store) Template(ctx context.Context, id string) (*sources.TemplateRow, error) {
	return first(ctx, s.pool, scanTemplate, `SELECT `+templateColumns+` FROM ingest.source_templates WHERE template_id = $1`, id)
}

const uniqueViolation = "23505"

// CreateTemplate returns nil when the id is taken.
func (s *Store) CreateTemplate(ctx context.Context, id, name, description, payload, createdBy string) (*sources.TemplateRow, error) {
	row, err := first(ctx, s.pool, scanTemplate, `INSERT INTO ingest.source_templates (template_id, name, description, payload, created_by)
		VALUES ($1, $2, $3, $4::text::jsonb, $5) RETURNING `+templateColumns, id, name, description, payload, createdBy)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return nil, nil
	}
	return row, err
}

// UpdateTemplate replaces an active template's content and bumps its version; nil when it is missing
// or retired.
func (s *Store) UpdateTemplate(ctx context.Context, id, name, description, payload string) (*sources.TemplateRow, error) {
	return first(ctx, s.pool, scanTemplate, `UPDATE ingest.source_templates
		SET name = $2, description = $3, payload = $4::text::jsonb, version = version + 1, updated_at = NOW()
		WHERE template_id = $1 AND retired_at IS NULL RETURNING `+templateColumns, id, name, description, payload)
}

// RetireTemplate hides a template; the first retirement time is kept. nil when it does not exist.
func (s *Store) RetireTemplate(ctx context.Context, id string) (*sources.TemplateRow, error) {
	return first(ctx, s.pool, scanTemplate, `UPDATE ingest.source_templates
		SET retired_at = COALESCE(retired_at, NOW()), updated_at = NOW() WHERE template_id = $1 RETURNING `+templateColumns, id)
}

// LatestTemplateVersions maps each active template among ids to its version.
func (s *Store) LatestTemplateVersions(ctx context.Context, ids []string) (map[string]int32, error) {
	out := map[string]int32{}
	if len(ids) == 0 {
		return out, nil
	}
	type version struct {
		id string
		n  int32
	}
	rows, err := all(ctx, s.pool, func(row pgx.CollectableRow) (v version, err error) {
		err = row.Scan(&v.id, &v.n)
		return v, err
	}, `SELECT template_id, version FROM ingest.source_templates WHERE template_id = ANY($1::text[]) AND retired_at IS NULL`, ids)
	for _, v := range rows {
		out[v.id] = v.n
	}
	return out, err
}
