package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/config/internal/rules"
	"github.com/xstockstrat/config/internal/value"
)

// The snapshot reads carry no ORDER BY: their row order is what changed_keys reports.
const (
	rowColumns = `SELECT namespace, key, value_type, value_data, is_secret, environment, updated_at FROM config.config_values`

	globalsSQL   = rowColumns + ` WHERE user_id IS NULL`
	namespaceSQL = rowColumns + ` WHERE namespace = $1 AND environment = $2 AND user_id IS NULL`
	userSQL      = rowColumns + ` WHERE namespace = $1 AND environment = $2 AND user_id = $3`

	secretSQL = `SELECT value_encrypted FROM config.config_values
		WHERE namespace = $1 AND key = $2 AND environment = $3 AND COALESCE(user_id,'') = $4 LIMIT 1`

	siblingsSQL = `SELECT namespace, key, value_data FROM config.config_values
		WHERE environment = $1 AND user_id IS NULL AND namespace || '.' || key = ANY($2::text[])`

	storedKeySQL = `SELECT is_secret, value_type FROM config.config_values
		WHERE namespace = $1 AND key = $2 AND environment = $3 AND COALESCE(user_id,'') = $4`

	// value_type is not updated: a key keeps the type its readers expect.
	upsertSQL = `INSERT INTO config.config_values
		(namespace, key, value_type, value_data, value_encrypted, is_secret, updated_by, update_reason, environment, user_id, caller_identity)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, ''), NULLIF($11, ''))
		ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO UPDATE
		SET value_data = EXCLUDED.value_data,
			value_encrypted = EXCLUDED.value_encrypted,
			is_secret = EXCLUDED.is_secret,
			updated_by = EXCLUDED.updated_by,
			update_reason = EXCLUDED.update_reason,
			caller_identity = EXCLUDED.caller_identity,
			updated_at = NOW()`

	notifySQL = `SELECT pg_notify($1, $2)`

	// One row per key, the user's own before the global one.
	keysSQL = `SELECT DISTINCT ON (key)
		key, COALESCE(description, ''), COALESCE(default_value, ''), value_data, is_secret,
		COALESCE(consuming_service, ''), environment, updated_at
		FROM config.config_values
		WHERE namespace = $1 AND environment = $2 AND (user_id IS NULL OR user_id = $3)
		ORDER BY key, (user_id = $3) DESC NULLS LAST`
)

type conn interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Repo runs every statement on its own, never in a transaction. A caller that gives up does not
// cancel its statement: a write it sent is still stored, and the connection stays usable.
type Repo struct {
	acquire func(ctx context.Context) (c conn, release func(), err error)
}

func New(pool *pgxpool.Pool) *Repo {
	return &Repo{acquire: func(ctx context.Context) (conn, func(), error) {
		c, err := pool.Acquire(ctx)
		if err != nil {
			return nil, nil, err
		}
		return c, c.Release, nil
	}}
}

// NewWithDB runs every statement on db, for tests that script the connection.
func NewWithDB(db conn) *Repo {
	return &Repo{acquire: func(context.Context) (conn, func(), error) { return db, func() {}, nil }}
}

func (r *Repo) run(ctx context.Context, statement func(ctx context.Context, c conn) error) error {
	ctx = context.WithoutCancel(ctx)
	c, release, err := r.acquire(ctx)
	if err != nil {
		return plain(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, statementLimit)
	defer cancel()
	return plain(statement(ctx, c))
}

func collect[T any](ctx context.Context, r *Repo, scan pgx.RowToFunc[T], sql string, args ...any) (found []T, err error) {
	err = r.run(ctx, func(ctx context.Context, c conn) error {
		rows, err := c.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		found, err = pgx.CollectRows(rows, scan)
		return err
	})
	return found, err
}

func scanRow(row pgx.CollectableRow) (v value.Row, err error) {
	err = row.Scan(&v.Namespace, &v.Key, &v.ValueType, &v.Data, &v.Secret, &v.Environment, &v.UpdatedAt)
	return v, err
}

// Globals reads the global rows of every namespace.
func (r *Repo) Globals(ctx context.Context) ([]value.Row, error) {
	return collect(ctx, r, scanRow, globalsSQL)
}

func (r *Repo) Namespace(ctx context.Context, namespace, environment string) ([]value.Row, error) {
	return collect(ctx, r, scanRow, namespaceSQL, namespace, environment)
}

// User reads only the rows userID owns.
func (r *Repo) User(ctx context.Context, namespace, environment, userID string) ([]value.Row, error) {
	return collect(ctx, r, scanRow, userSQL, namespace, environment, userID)
}

// Siblings reads the global rows of fully qualified keys.
func (r *Repo) Siblings(ctx context.Context, environment string, fqns []string) ([]rules.SiblingRow, error) {
	return collect(ctx, r, pgx.RowToStructByPos[rules.SiblingRow], siblingsSQL, environment, fqns)
}

// StoredKey describes the row at exactly this scope, userID "" being the global one, or is nil without a
// row.
func (r *Repo) StoredKey(ctx context.Context, namespace, key, environment, userID string) (*rules.StoredKey, error) {
	return first(collect(ctx, r, pgx.RowToStructByPos[rules.StoredKey], storedKeySQL, namespace, key, environment, userID))
}

// SecretBlob is the ciphertext at exactly this scope, empty when the secret is unset. It never falls
// back to another scope.
func (r *Repo) SecretBlob(ctx context.Context, namespace, key, environment, userID string) ([]byte, error) {
	blob, err := first(collect(ctx, r, pgx.RowTo[[]byte], secretSQL, namespace, key, environment, userID))
	if blob == nil {
		return nil, err
	}
	return *blob, nil
}

func first[T any](found []T, err error) (*T, error) {
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

var errSecretWithoutBlob = errors.New("a secret row needs its ciphertext")

// Upsert stores the decided write. A secret stores blob and only the redaction marker as its text.
func (r *Repo) Upsert(ctx context.Context, d *rules.Decision, blob []byte) error {
	text := d.Text
	if d.Secret {
		if len(blob) == 0 {
			return errSecretWithoutBlob
		}
		text = value.Redacted
	}
	return r.run(ctx, func(ctx context.Context, c conn) error {
		_, err := c.Exec(ctx, upsertSQL,
			d.Namespace, d.Key, d.ValueType, text, blob, d.Secret, d.Author, d.Reason, d.Environment, d.UserID, d.CallerIdentity)
		return err
	})
}

// Announce tells every config instance that the row changed.
func (r *Repo) Announce(ctx context.Context, payload string) error {
	return r.run(ctx, func(ctx context.Context, c conn) error {
		_, err := c.Exec(ctx, notifySQL, "config_changed", payload)
		return err
	})
}

// Keys lists one row per key, userID's own row before the global one.
func (r *Repo) Keys(ctx context.Context, namespace, environment, userID string) ([]rules.KeyRow, error) {
	return collect(ctx, r, func(row pgx.CollectableRow) (k rules.KeyRow, err error) {
		err = row.Scan(&k.Key, &k.Description, &k.DefaultValue, &k.Data, &k.Secret, &k.ConsumingService, &k.Environment, &k.UpdatedAt)
		return k, err
	}, keysSQL, namespace, environment, userID)
}
