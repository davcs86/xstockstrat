package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/identity/internal/wire"
)

const metadataColumns = "user_id, email, phone, display_name, metadata, metadata_updated_at"

type MetadataRow struct {
	UserID      string
	Email       string
	Phone       *string
	DisplayName *string
	Metadata    []byte
	UpdatedAt   *time.Time
}

func metadataRow(row pgx.Row) (*MetadataRow, error) {
	var m MetadataRow
	if err := one(row, &m.UserID, &m.Email, &m.Phone, &m.DisplayName, &m.Metadata, &m.UpdatedAt); err != nil {
		return nil, err
	}
	m.UpdatedAt = millis(m.UpdatedAt)
	return &m, nil
}

func (r *Repo) UserMetadata(ctx context.Context, userID string) (*MetadataRow, error) {
	return metadataRow(r.db.QueryRow(ctx, "SELECT "+metadataColumns+" FROM identity.users WHERE user_id = $1", userID))
}

// UpdateUserMetadata writes the fields that are not nil; an empty string is a value.
func (r *Repo) UpdateUserMetadata(ctx context.Context, userID string, phone, displayName, metadataJSON *string) (*MetadataRow, error) {
	var sets []string
	var args []any
	set := func(column string, value *string) {
		if value != nil {
			args = append(args, *value)
			sets = append(sets, fmt.Sprintf("%s = $%d", column, len(args)))
		}
	}
	set("phone", phone)
	set("display_name", displayName)
	set("metadata", metadataJSON)
	sets = append(sets, "metadata_updated_at = NOW()")
	args = append(args, userID)
	return metadataRow(r.db.QueryRow(ctx, fmt.Sprintf(`UPDATE identity.users SET %s WHERE user_id = $%d
	RETURNING %s`, strings.Join(sets, ", "), len(args), metadataColumns), args...))
}

const userColumns = "user_id, email, roles, is_active, created_at"

type UserRow struct {
	UserID    string
	Email     string
	Roles     []*string
	IsActive  bool
	CreatedAt time.Time
}

func scanUser(row pgx.Row) (UserRow, error) {
	var u UserRow
	err := one(row, &u.UserID, &u.Email, &u.Roles, &u.IsActive, &u.CreatedAt)
	u.CreatedAt = wire.Millis(u.CreatedAt)
	return u, err
}

func userRow(row pgx.Row) (*UserRow, error) {
	u, err := scanUser(row)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repo) InsertUser(ctx context.Context, email, passwordHash string, roles []string) (*UserRow, error) {
	return userRow(r.db.QueryRow(ctx, `INSERT INTO identity.users (email, password_hash, roles)
	VALUES ($1, $2, $3)
	RETURNING `+userColumns, email, passwordHash, roles))
}

func (r *Repo) ListUsers(ctx context.Context) ([]UserRow, error) {
	rows, err := r.db.Query(ctx, "SELECT "+userColumns+" FROM identity.users ORDER BY created_at")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (UserRow, error) { return scanUser(row) })
}

func (r *Repo) User(ctx context.Context, userID string) (*UserRow, error) {
	return userRow(r.db.QueryRow(ctx, "SELECT "+userColumns+" FROM identity.users WHERE user_id = $1", userID))
}

// UpdatePasswordHash returns the email of the user it changed.
func (r *Repo) UpdatePasswordHash(ctx context.Context, userID, passwordHash string) (email string, err error) {
	err = one(r.db.QueryRow(ctx, `UPDATE identity.users SET password_hash = $1, updated_at = NOW() WHERE user_id = $2 RETURNING email`, passwordHash, userID), &email)
	return email, err
}

// lastAdminGuard keeps one active admin. It must stay inside the UPDATE: a count read before the
// write would let two concurrent demotions remove both.
const lastAdminGuard = `
	    OR NOT ('admin' = ANY(roles))
	    OR EXISTS (SELECT 1 FROM identity.users
	               WHERE user_id <> $1 AND is_active = true AND 'admin' = ANY(roles))
	  )
	RETURNING ` + userColumns

// SetUserRoles is ErrNotFound for an unknown user and for the last active admin: UserExists tells which.
func (r *Repo) SetUserRoles(ctx context.Context, userID string, roles []string, hasAdmin bool) (*UserRow, error) {
	return userRow(r.db.QueryRow(ctx, `UPDATE identity.users SET roles = $2::text[], updated_at = NOW()
	WHERE user_id = $1
	  AND (
	    $3 = true`+lastAdminGuard, userID, roles, hasAdmin))
}

// SetUserActive reports refusals as SetUserRoles does.
func (r *Repo) SetUserActive(ctx context.Context, userID string, active bool) (*UserRow, error) {
	return userRow(r.db.QueryRow(ctx, `UPDATE identity.users SET is_active = $2, updated_at = NOW()
	WHERE user_id = $1
	  AND (
	    $2 = true`+lastAdminGuard, userID, active))
}

func (r *Repo) UserExists(ctx context.Context, userID string) (bool, error) {
	tag, err := r.db.Exec(ctx, `SELECT 1 FROM identity.users WHERE user_id = $1`, userID)
	return tag.RowsAffected() > 0, err
}

func (r *Repo) AdminUserIDs(ctx context.Context) ([]string, error) {
	return r.texts(ctx, `SELECT user_id::text AS user_id FROM identity.users WHERE is_active = true AND 'admin' = ANY(roles)`)
}
