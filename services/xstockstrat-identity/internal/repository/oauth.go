package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/identity/internal/wire"
)

type ClientRow struct {
	ClientID     string
	RedirectURIs []*string
	ClientName   *string
	CreatedAt    time.Time
}

// InsertOAuthClient stores an empty name as NULL.
func (r *Repo) InsertOAuthClient(ctx context.Context, clientID string, redirectURIs []string, clientName string) error {
	return r.exec(ctx, `INSERT INTO identity.oauth_clients (client_id, redirect_uris, client_name)
	VALUES ($1, $2, $3)`, clientID, redirectURIs, nullIfEmpty(clientName))
}

func (r *Repo) OAuthClient(ctx context.Context, clientID string) (*ClientRow, error) {
	var c ClientRow
	err := one(r.db.QueryRow(ctx, `SELECT client_id, redirect_uris, client_name, created_at FROM identity.oauth_clients WHERE client_id = $1`, clientID),
		&c.ClientID, &c.RedirectURIs, &c.ClientName, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	c.CreatedAt = wire.Millis(c.CreatedAt)
	return &c, nil
}

func (r *Repo) ClientRedirectURIs(ctx context.Context, clientID string) ([]*string, error) {
	var uris []*string
	if err := one(r.db.QueryRow(ctx, `SELECT redirect_uris FROM identity.oauth_clients WHERE client_id = $1`, clientID), &uris); err != nil {
		return nil, err
	}
	return uris, nil
}

type NewAuthCode struct {
	CodeHash      string
	ClientID      string
	UserID        string
	RedirectURI   string
	CodeChallenge string
	Resource      string
}

// InsertAuthCode stores an empty resource as NULL. The code lives 60 seconds.
func (r *Repo) InsertAuthCode(ctx context.Context, c NewAuthCode) error {
	return r.exec(ctx, `INSERT INTO identity.oauth_auth_codes
	  (code, client_id, user_id, redirect_uri, code_challenge, resource, expires_at)
	VALUES ($1, $2, $3, $4, $5, $6, NOW() + interval '60 seconds')`,
		c.CodeHash, c.ClientID, c.UserID, c.RedirectURI, c.CodeChallenge, nullIfEmpty(c.Resource))
}

type AuthCodeRow struct {
	ClientID      string
	UserID        string
	RedirectURI   string
	CodeChallenge string
	Resource      *string
	ConsumedAt    *time.Time
	ExpiresAt     time.Time
	Email         string
	Roles         []*string
}

// AuthCode does not look at users.is_active: a user deactivated within the code's 60 seconds can
// still exchange it (open finding, docs/context-constitution-findings.md).
func (r *Repo) AuthCode(ctx context.Context, codeHash string) (*AuthCodeRow, error) {
	var c AuthCodeRow
	err := one(r.db.QueryRow(ctx, `SELECT ac.client_id, ac.user_id, ac.redirect_uri, ac.code_challenge, ac.resource,
	       ac.consumed_at, ac.expires_at, u.email, u.roles
	FROM identity.oauth_auth_codes ac
	JOIN identity.users u ON u.user_id = ac.user_id
	WHERE ac.code = $1`, codeHash),
		&c.ClientID, &c.UserID, &c.RedirectURI, &c.CodeChallenge, &c.Resource, &c.ConsumedAt, &c.ExpiresAt, &c.Email, &c.Roles)
	if err != nil {
		return nil, err
	}
	c.ConsumedAt, c.ExpiresAt = millis(c.ConsumedAt), wire.Millis(c.ExpiresAt)
	return &c, nil
}

type AppRow struct {
	ClientID     string
	ClientName   *string
	RedirectURIs []*string
	AuthorizedAt time.Time
	LastUsedAt   *time.Time
}

func (r *Repo) AuthorizedApps(ctx context.Context, userID string) ([]AppRow, error) {
	rows, err := r.db.Query(ctx, `SELECT rt.client_id,
	       oc.client_name,
	       oc.redirect_uris,
	       MIN(rt.created_at)   AS authorized_at,
	       MAX(rt.last_used_at) AS last_used_at
	FROM identity.refresh_tokens rt
	JOIN identity.oauth_clients oc ON oc.client_id = rt.client_id
	WHERE rt.user_id = $1
	  AND rt.client_id IS NOT NULL
	  AND rt.revoked_at IS NULL
	  AND rt.expires_at > NOW()
	GROUP BY rt.client_id, oc.client_name, oc.redirect_uris`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AppRow, error) {
		var a AppRow
		err := row.Scan(&a.ClientID, &a.ClientName, &a.RedirectURIs, &a.AuthorizedAt, &a.LastUsedAt)
		a.AuthorizedAt, a.LastUsedAt = wire.Millis(a.AuthorizedAt), millis(a.LastUsedAt)
		return a, err
	})
}

// RevokeAuthorizedApp is scoped by user and client: either alone would revoke someone else's grant.
func (r *Repo) RevokeAuthorizedApp(ctx context.Context, userID, clientID string) error {
	return r.exec(ctx, `UPDATE identity.refresh_tokens SET revoked_at = NOW()
	WHERE user_id = $1 AND client_id = $2 AND revoked_at IS NULL`, userID, clientID)
}
