package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Subscription is one browser's Web Push registration.
type Subscription struct{ ID, Endpoint, P256dh, Auth string }

// UpsertSubscription moves an endpoint that is already registered to userID.
func (r *Repo) UpsertSubscription(ctx context.Context, userID string, s Subscription, userAgent string) (id string, err error) {
	ids, err := collect(ctx, r, pgx.RowTo[string], `INSERT INTO notify.push_subscriptions (user_id, endpoint, p256dh, auth, user_agent)
		 VALUES ($1,$2,$3,$4,$5)
		 ON CONFLICT (endpoint) DO UPDATE
		   SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh,
		       auth = EXCLUDED.auth, user_agent = EXCLUDED.user_agent, created_at = NOW()
		 RETURNING subscription_id::text`, userID, s.Endpoint, s.P256dh, s.Auth, nullable(userAgent))
	if err != nil {
		return "", err
	}
	return ids[0], nil
}

// DeleteSubscription is deliberately not scoped to a user: holding the endpoint proves possession, and
// an upsert may have moved it to somebody else.
func (r *Repo) DeleteSubscription(ctx context.Context, endpoint string) (bool, error) {
	n, err := r.exec(ctx, `DELETE FROM notify.push_subscriptions WHERE endpoint = $1`, endpoint)
	return n > 0, err
}

func (r *Repo) SubscriptionsOf(ctx context.Context, userIDs []string) ([]Subscription, error) {
	return collect(ctx, r, pgx.RowToStructByPos[Subscription], `SELECT subscription_id::text, endpoint, p256dh, auth
		   FROM notify.push_subscriptions WHERE user_id = ANY($1::text[])`, nonNil(userIDs))
}
