//go:build dbtest

package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// AC-16, against the constraints of migration 007.
func TestInsertLink_RefusalsOnTheRealConstraints(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	ada, bob := db.addUser(), db.addUser(secondUser)
	for _, step := range []struct{ name, issuer, subject, user, refusal string }{
		{"first link", "https://sso", "s-1", ada.ID, ""},
		{"same subject, other user", "https://sso", "s-1", bob.ID, "account already linked"},
		{"same link again", "https://sso", "s-1", ada.ID, "already linked to this issuer"},
		{"own id in upper case", "https://sso", "s-1", strings.ToUpper(ada.ID), "account already linked"},
		{"second subject of the issuer", "https://sso", "s-2", ada.ID, "already linked to this issuer"},
		{"another issuer", "https://a", "s-1", ada.ID, ""},
		{"other user, own subject", "https://sso", "s-2", bob.ID, ""},
	} {
		if refusal, err := db.InsertLink(ctx, step.issuer, step.subject, step.user); refusal != step.refusal || err != nil {
			t.Errorf("%s: %q, %v, want %q", step.name, refusal, err, step.refusal)
		}
	}
	if issuers, err := db.LinkIssuers(ctx, ada.ID); err != nil || !slices.Equal(issuers, []string{"https://a", "https://sso"}) {
		t.Errorf("issuers = %v, %v", issuers, err)
	}
	if e, err := db.ResolveExternalIdentity(ctx, "https://sso", "s-2"); err != nil || e.UserID != bob.ID || !e.IsActive || *e.Roles[0] != "trader" {
		t.Errorf("resolve = %+v, %v", e, err)
	}
	if _, err := db.ResolveExternalIdentity(ctx, "https://sso", "none"); !errors.Is(err, ErrNotFound) {
		t.Errorf("no link = %v", err)
	}
	if _, err := db.InsertLink(ctx, "i", "s", "00000000-0000-4000-8000-000000000000"); err == nil || !strings.Contains(ErrorText(err), "violates foreign key constraint") {
		t.Errorf("an unknown user = %v", err)
	}
}

func TestInsertLink_ConcurrentAccountsGetOneOwner(t *testing.T) {
	db, ctx := newTestDB(t), bounded(t)
	ada, bob := db.addUser(), db.addUser(secondUser)
	stored := 0
	for _, refusal := range race(func(i int) string {
		user := ada.ID
		if i%2 == 1 {
			user = bob.ID
		}
		refusal, err := db.InsertLink(ctx, "https://sso", "s-1", user)
		if err != nil {
			t.Errorf("%v", err)
		}
		return refusal
	}) {
		if refusal == "" {
			stored++
		}
	}
	if stored != 1 {
		t.Errorf("%d calls stored the link, want 1", stored)
	}
}
