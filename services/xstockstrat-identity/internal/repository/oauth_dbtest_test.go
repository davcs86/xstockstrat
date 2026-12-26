//go:build dbtest

package repository

import (
	"context"
	"testing"
	"time"
)

// AC-9: what is stored for a client and a code.
func TestOAuthRows(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	ada := db.addUser()
	db.addAuthCode(ada, "code-hash")

	var resource *string
	var lifetime time.Duration
	if err := db.pool.QueryRow(ctx, `SELECT resource, expires_at - created_at FROM identity.oauth_auth_codes WHERE code = 'code-hash'`).Scan(&resource, &lifetime); err != nil {
		t.Fatal(err)
	}
	if resource != nil || lifetime != time.Minute {
		t.Errorf("stored resource %v and lifetime %v, want NULL and 60 s", resource, lifetime)
	}

	code, err := db.AuthCode(ctx, "code-hash")
	if err != nil || code.UserID != ada.ID || code.ClientID != clientID || code.RedirectURI != uri || code.ConsumedAt != nil || code.Email != ada.Email || code.ExpiresAt.Nanosecond()%1e6 != 0 {
		t.Errorf("read back %+v, %v", code, err)
	}
	if err := db.RedeemAuthCode(ctx, "code-hash", ada.ID, clientID, fixed("t")); err != nil {
		t.Fatal(err)
	}
	if code, err = db.AuthCode(ctx, "code-hash"); err != nil || code.ConsumedAt == nil {
		t.Errorf("a spent code reads %+v, %v", code, err)
	}

	if err := db.InsertOAuthClient(ctx, "unnamed", []string{uri, "https://b.example"}, ""); err != nil {
		t.Fatal(err)
	}
	c, err := db.OAuthClient(ctx, "unnamed")
	if err != nil || c.ClientName != nil || len(c.RedirectURIs) != 2 || *c.RedirectURIs[1] != "https://b.example" {
		t.Errorf("client = %+v, %v", c, err)
	}
	if uris, err := db.ClientRedirectURIs(ctx, "unnamed"); err != nil || len(uris) != 2 {
		t.Errorf("redirect uris = %v, %v", uris, err)
	}
}

func TestAuthorizedApps_ListsAndRevokesOneUsersActiveGrants(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	ada, bob := db.addUser(), db.addUser(secondUser)
	for _, c := range []string{"c1", "c2"} {
		if err := db.InsertOAuthClient(ctx, c, []string{uri}, "App "+c); err != nil {
			t.Fatal(err)
		}
	}
	c1, c2 := "c1", "c2"
	for hash, tc := range map[string]struct {
		user   string
		client *string
		ttl    int64
	}{
		"a1": {ada.ID, &c1, 60}, "a2": {ada.ID, &c1, 60}, "a3": {ada.ID, &c2, 60}, "a4": {ada.ID, nil, 60}, "a5": {ada.ID, &c2, -1}, "b1": {bob.ID, &c1, 60},
	} {
		if err := db.InsertRefreshToken(ctx, tc.user, hash, tc.ttl, tc.client); err != nil {
			t.Fatal(err)
		}
	}
	db.exec(`UPDATE identity.refresh_tokens SET created_at = '2026-01-01T00:00:00.1239Z', last_used_at = '2026-01-02T00:00:00.4569Z' WHERE token_hash = 'a1'`)

	apps, err := db.AuthorizedApps(ctx, ada.ID)
	if err != nil || len(apps) != 2 {
		t.Fatalf("apps = %+v, %v, want 2", apps, err)
	}
	for _, app := range apps {
		if app.ClientID == "c1" && (app.AuthorizedAt.UnixMilli() != 1767225600123 || app.LastUsedAt.UnixMilli() != 1767312000456 || *app.ClientName != "App c1") {
			t.Errorf("c1 = %+v", app)
		}
		if app.ClientID == "c2" && app.LastUsedAt != nil {
			t.Errorf("c2 was never refreshed but has last_used_at %v", app.LastUsedAt)
		}
	}

	if err := db.RevokeAuthorizedApp(ctx, ada.ID, "c1"); err != nil {
		t.Fatal(err)
	}
	if a, b := db.count(unrevoked, ada.ID), db.count(unrevoked, bob.ID); a != 3 || b != 1 {
		t.Errorf("unrevoked rows after the revocation: %d and %d, want 3 and 1", a, b)
	}
}
