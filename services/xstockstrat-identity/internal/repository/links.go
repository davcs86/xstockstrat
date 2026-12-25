package repository

import (
	"context"
	"errors"
)

// The CONSTRAINT names of migrations/007_external_identities.up.sql: InsertLink decides by them.
const (
	externalIdentitiesPkey          = "external_identities_pkey"
	externalIdentitiesIssuerUserKey = "external_identities_issuer_user_key"
)

// The refusals of InsertLink. The UI matches on the text.
const (
	RefusalAccountLinked = "account already linked"
	RefusalIssuerLinked  = "already linked to this issuer"
)

type ExternalIdentityRow struct {
	UserID   string
	Roles    []*string
	IsActive bool
}

func (r *Repo) ResolveExternalIdentity(ctx context.Context, issuer, subject string) (*ExternalIdentityRow, error) {
	var e ExternalIdentityRow
	err := one(r.db.QueryRow(ctx, `SELECT u.user_id, u.roles, u.is_active FROM identity.external_identities e
	JOIN identity.users u USING (user_id) WHERE e.issuer = $1 AND e.subject = $2`, issuer, subject),
		&e.UserID, &e.Roles, &e.IsActive)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

type SessionUserRow struct {
	UserID   string
	Email    string
	Roles    []*string
	IsActive bool
}

func (r *Repo) SessionUser(ctx context.Context, userID string) (*SessionUserRow, error) {
	var u SessionUserRow
	err := one(r.db.QueryRow(ctx, `SELECT user_id, email, roles, is_active FROM identity.users WHERE user_id = $1`, userID),
		&u.UserID, &u.Email, &u.Roles, &u.IsActive)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// InsertLink returns a refusal, or "" once the row is stored.
func (r *Repo) InsertLink(ctx context.Context, issuer, subject, userID string) (refusal string, err error) {
	// The second try is for an owner that was unlinked between the failed insert and the lookup.
	for range 2 {
		err = r.exec(ctx, `INSERT INTO identity.external_identities (issuer, subject, user_id) VALUES ($1, $2, $3)`, issuer, subject, userID)
		if err == nil || !IsUniqueViolation(err) {
			return "", err
		}
		switch constraint(err) {
		case externalIdentitiesIssuerUserKey:
			return RefusalIssuerLinked, nil
		case externalIdentitiesPkey:
		default:
			return "", err
		}
		var owner string
		lookup := one(r.db.QueryRow(ctx, `SELECT user_id FROM identity.external_identities WHERE issuer = $1 AND subject = $2`, issuer, subject), &owner)
		switch {
		case errors.Is(lookup, ErrNotFound):
		case lookup != nil:
			return "", lookup
		// Compared as text: the caller's own id in upper case counts as another account (open finding).
		case owner == userID:
			return RefusalIssuerLinked, nil
		default:
			return RefusalAccountLinked, nil
		}
	}
	return "", err
}

func (r *Repo) LinkIssuers(ctx context.Context, userID string) ([]string, error) {
	return r.texts(ctx, `SELECT issuer FROM identity.external_identities WHERE user_id = $1 ORDER BY issuer`, userID)
}
