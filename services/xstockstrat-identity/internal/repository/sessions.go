package repository

import (
	"context"
	"strconv"
)

type PasswordUser struct {
	UserID       string
	Email        string
	PasswordHash string
	Roles        []*string
	IsActive     bool
}

func (r *Repo) PasswordUserByEmail(ctx context.Context, email string) (*PasswordUser, error) {
	return r.passwordUser(ctx, `SELECT user_id, email, password_hash, roles, is_active FROM identity.users WHERE email = $1`, email)
}

func (r *Repo) PasswordUserByID(ctx context.Context, userID string) (*PasswordUser, error) {
	return r.passwordUser(ctx, `SELECT user_id, email, password_hash, roles, is_active FROM identity.users WHERE user_id = $1`, userID)
}

func (r *Repo) passwordUser(ctx context.Context, sql, key string) (*PasswordUser, error) {
	var u PasswordUser
	if err := one(r.db.QueryRow(ctx, sql, key), &u.UserID, &u.Email, &u.PasswordHash, &u.Roles, &u.IsActive); err != nil {
		return nil, err
	}
	return &u, nil
}

const insertRefreshToken = `INSERT INTO identity.refresh_tokens (user_id, token_hash, expires_at, client_id)
	VALUES ($1, $2, NOW() + ($3 || ' seconds')::interval, $4)`

// InsertRefreshToken: a nil clientID is a first-party session, which no authorized-app list shows.
func (r *Repo) InsertRefreshToken(ctx context.Context, userID, tokenHash string, ttlSeconds int64, clientID *string) error {
	return r.exec(ctx, insertRefreshToken, userID, tokenHash, strconv.FormatInt(ttlSeconds, 10), clientID)
}

func (r *Repo) RevokeRefreshTokens(ctx context.Context, userID string) error {
	return r.exec(ctx, `UPDATE identity.refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
}

type RotatedRow struct {
	UserID   string
	ClientID *string
	Email    string
	Roles    []*string
}

// Successor draws the replacing refresh token. It is called only once the claim has succeeded.
type Successor func() (tokenHash string, ttlSeconds int64)

const (
	claimRefreshToken = `UPDATE identity.refresh_tokens rt
	SET revoked_at = NOW()`
	claimRefreshTokenWhere = `
	FROM identity.users u
	WHERE u.user_id = rt.user_id
	  AND rt.token_hash = $1
	  AND rt.revoked_at IS NULL
	  AND rt.expires_at > NOW()
	  AND u.is_active = true
	RETURNING rt.user_id, rt.client_id, u.email, u.roles`
)

// RotateRefreshToken replaces a refresh token. The conditional claim lets one concurrent caller win
// (the others get ErrNotFound); claim and successor commit together, so a failure revokes nothing.
func (r *Repo) RotateRefreshToken(ctx context.Context, tokenHash string, touchLastUsed bool, successor Successor) (*RotatedRow, error) {
	claim := claimRefreshToken
	if touchLastUsed {
		claim += ", last_used_at = NOW()"
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var row RotatedRow
	if err := one(tx.QueryRow(ctx, claim+claimRefreshTokenWhere, tokenHash), &row.UserID, &row.ClientID, &row.Email, &row.Roles); err != nil {
		return nil, err
	}
	hash, ttl := successor()
	// The client tag moves to the new token: without it the app grant can no longer be listed or revoked.
	if err := NewWithDB(tx).InsertRefreshToken(ctx, row.UserID, hash, ttl, row.ClientID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &row, nil
}

// RedeemAuthCode spends an auth code and stores its refresh token, with the same guarantees as
// RotateRefreshToken: a lost race is ErrNotFound, a failure leaves the code unspent.
func (r *Repo) RedeemAuthCode(ctx context.Context, codeHash, userID, clientID string, successor Successor) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var claimed string
	if err := one(tx.QueryRow(ctx, `UPDATE identity.oauth_auth_codes SET consumed_at = NOW()
	WHERE code = $1 AND consumed_at IS NULL AND expires_at > NOW()
	RETURNING code`, codeHash), &claimed); err != nil {
		return err
	}
	hash, ttl := successor()
	if err := NewWithDB(tx).InsertRefreshToken(ctx, userID, hash, ttl, &clientID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
