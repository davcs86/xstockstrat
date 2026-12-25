//go:build dbtest

package repository

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/identity/internal/dbtls"
	"github.com/xstockstrat/identity/internal/testdata"
)

// Each test owns a database; none calls t.Parallel(), which would multiply the connections.

type testDB struct {
	*Repo
	t    *testing.T
	pool *pgxpool.Pool
}

// newTestDB opens the production pool (2 connections) on a fresh, migrated database.
func newTestDB(t *testing.T) testDB {
	t.Helper()
	cfg, err := dbtls.PoolConfig(testdata.NewDatabase(t, false), "")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := NewPool(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return testDB{Repo: New(pool), t: t, pool: pool}
}

func (d testDB) exec(sql string, args ...any) {
	d.t.Helper()
	if _, err := d.pool.Exec(context.Background(), sql, args...); err != nil {
		d.t.Fatalf("%.80s: %v", sql, err)
	}
}

func (d testDB) count(sql string, args ...any) (n int) {
	d.t.Helper()
	if err := d.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		d.t.Fatalf("%.80s: %v", sql, err)
	}
	return n
}

func (d testDB) addUser(overrides ...func(*testdata.User)) testdata.User {
	d.t.Helper()
	u := testdata.UserRow(overrides...)
	d.exec(`INSERT INTO identity.users (user_id, email, password_hash, roles, is_active, created_at) VALUES ($1, $2, 'h', $3, $4, $5)`, u.ID, u.Email, u.Roles, u.Active, u.CreatedAt)
	return u
}

func secondUser(u *testdata.User) {
	u.ID, u.Email = "9d1c7a52-0f0f-4b63-8a3b-3c1a2b7c9e44", "bob@example.com"
	u.CreatedAt = u.CreatedAt.Add(time.Hour)
}

// bounded makes a statement that waits for a third connection fail instead of hanging the suite.
func bounded(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// race runs call from 8 goroutines at once and returns their results.
func race[T any](call func(i int) T) []T {
	results := make([]T, 8)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			<-start
			results[i] = call(i)
		})
	}
	close(start)
	wg.Wait()
	return results
}

func fixed(hash string) Successor { return func() (string, int64) { return hash, 60 } }

const unrevoked = `SELECT count(*) FROM identity.refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`

// AC-1, AC-5
func TestRefreshTokenRows(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	ada, bob := db.addUser(), db.addUser(secondUser)
	for i, u := range []testdata.User{ada, ada, bob} {
		if err := db.InsertRefreshToken(ctx, u.ID, fmt.Sprint("hash-", i), 2592000, nil); err != nil {
			t.Fatal(err)
		}
	}
	var clientID *string
	var ttl time.Duration
	if err := db.pool.QueryRow(ctx, `SELECT client_id, expires_at - created_at FROM identity.refresh_tokens WHERE token_hash = 'hash-0'`).Scan(&clientID, &ttl); err != nil {
		t.Fatal(err)
	}
	if clientID != nil || ttl != 30*24*time.Hour {
		t.Errorf("stored client_id %v and lifetime %v, want NULL and 30 days", clientID, ttl)
	}

	if err := db.RevokeRefreshTokens(ctx, ada.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.RevokeRefreshTokens(ctx, ada.ID); err != nil {
		t.Errorf("revoking nothing: %v", err)
	}
	if a, b := db.count(unrevoked, ada.ID), db.count(unrevoked, bob.ID); a != 0 || b != 1 {
		t.Errorf("unrevoked rows: %d for the revoked user, %d for the other, want 0 and 1", a, b)
	}
}

// AC-8: @AC-1 @252 — without the conditional claim more than one caller would win here.
func TestRotateRefreshToken_OneOfEightConcurrentCallersWins(t *testing.T) {
	db, ctx := newTestDB(t), bounded(t)
	ada := db.addUser()
	if err := db.InsertRefreshToken(ctx, ada.ID, "presented", 60, nil); err != nil {
		t.Fatal(err)
	}
	won, lost := 0, 0
	for _, err := range race(func(i int) error {
		_, err := db.RotateRefreshToken(ctx, "presented", i%2 == 0, fixed(fmt.Sprint("next-", i)))
		return err
	}) {
		switch {
		case err == nil:
			won++
		case errors.Is(err, ErrNotFound):
			lost++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if n := db.count(unrevoked, ada.ID); won != 1 || lost != 7 || n != 1 {
		t.Errorf("%d won, %d lost, %d unrevoked rows, want 1, 7 and 1", won, lost, n)
	}
}

// AC-11
func TestRotateRefreshToken_KeepsTheClientAndMarksTheOldRow(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	ada := db.addUser()
	if err := db.InsertOAuthClient(ctx, clientID, []string{uri}, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.InsertRefreshToken(ctx, ada.ID, "old", 60, &clientID); err != nil {
		t.Fatal(err)
	}
	row, err := db.RotateRefreshToken(ctx, "old", true, fixed("new"))
	if err != nil || row.UserID != ada.ID || row.Email != ada.Email || *row.ClientID != clientID || *row.Roles[0] != "trader" {
		t.Fatalf("rotated = %+v, %v", row, err)
	}
	if n := db.count(`SELECT count(*) FROM identity.refresh_tokens WHERE token_hash = 'old' AND revoked_at IS NOT NULL AND last_used_at IS NOT NULL`); n != 1 {
		t.Error("the old row must have revoked_at and last_used_at set")
	}
	if n := db.count(`SELECT count(*) FROM identity.refresh_tokens WHERE token_hash = 'new' AND client_id = $1 AND revoked_at IS NULL AND last_used_at IS NULL`, clientID); n != 1 {
		t.Error("the new row must carry the client and be untouched")
	}
	if _, err := db.RotateRefreshToken(ctx, "new", false, fixed("third")); err != nil {
		t.Fatal(err)
	}
	if n := db.count(`SELECT count(*) FROM identity.refresh_tokens WHERE token_hash = 'new' AND last_used_at IS NULL`); n != 1 {
		t.Error("a first-party rotation must not set last_used_at")
	}
}

func TestRotateRefreshToken_ClaimsNothingItShouldNot(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	ada, off := db.addUser(), db.addUser(secondUser, func(u *testdata.User) { u.Active = false })
	for hash, tc := range map[string]struct {
		user string
		ttl  int64
	}{"expired": {ada.ID, -1}, "revoked": {ada.ID, 60}, "inactive": {off.ID, 60}} {
		if err := db.InsertRefreshToken(ctx, tc.user, hash, tc.ttl, nil); err != nil {
			t.Fatal(err)
		}
	}
	db.exec(`UPDATE identity.refresh_tokens SET revoked_at = NOW() WHERE token_hash = 'revoked'`)
	for _, hash := range []string{"expired", "revoked", "inactive", "unknown"} {
		_, err := db.RotateRefreshToken(ctx, hash, false, func() (string, int64) {
			t.Errorf("%s: a successor was drawn", hash)
			return "x", 1
		})
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v, want ErrNotFound", hash, err)
		}
	}
	if n := db.count(`SELECT count(*) FROM identity.refresh_tokens WHERE revoked_at IS NULL`); n != 2 {
		t.Errorf("%d unrevoked rows, want the 2 untouched ones", n)
	}
}

func (d testDB) addAuthCode(u testdata.User, hash string) {
	d.t.Helper()
	ctx := context.Background()
	if _, err := d.OAuthClient(ctx, clientID); errors.Is(err, ErrNotFound) {
		if err := d.InsertOAuthClient(ctx, clientID, []string{uri}, "App"); err != nil {
			d.t.Fatal(err)
		}
	}
	if err := d.InsertAuthCode(ctx, NewAuthCode{CodeHash: hash, ClientID: clientID, UserID: u.ID, RedirectURI: uri, CodeChallenge: "ch"}); err != nil {
		d.t.Fatal(err)
	}
}

// AC-10
func TestRedeemAuthCode_OneOfEightConcurrentCallersWins(t *testing.T) {
	db, ctx := newTestDB(t), bounded(t)
	ada := db.addUser()
	db.addAuthCode(ada, "code")
	won := 0
	for _, err := range race(func(i int) error {
		return db.RedeemAuthCode(ctx, "code", ada.ID, clientID, fixed(fmt.Sprint("t-", i)))
	}) {
		if err == nil {
			won++
		} else if !errors.Is(err, ErrNotFound) {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if n := db.count(`SELECT count(*) FROM identity.refresh_tokens WHERE user_id = $1 AND client_id = $2`, ada.ID, clientID); won != 1 || n != 1 {
		t.Errorf("%d won and %d refresh tokens exist, want 1 and 1", won, n)
	}
}

// FR-5: when the successor cannot be stored, the presented secret stays usable.
func TestRotateAndRedeem_AFailedSuccessorConsumesNothing(t *testing.T) {
	db, ctx := newTestDB(t), bounded(t)
	ada := db.addUser()
	db.addAuthCode(ada, "code")
	for _, hash := range []string{"presented", "taken"} {
		if err := db.InsertRefreshToken(ctx, ada.ID, hash, 60, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.RotateRefreshToken(ctx, "presented", false, fixed("taken")); !IsUniqueViolation(err) {
		t.Fatalf("rotate = %v, want a unique violation", err)
	}
	if err := db.RedeemAuthCode(ctx, "code", ada.ID, clientID, fixed("taken")); !IsUniqueViolation(err) {
		t.Fatalf("redeem = %v, want a unique violation", err)
	}
	if _, err := db.RotateRefreshToken(ctx, "presented", false, fixed("next")); err != nil {
		t.Errorf("the refresh token was consumed: %v", err)
	}
	if err := db.RedeemAuthCode(ctx, "code", ada.ID, clientID, fixed("next-2")); err != nil {
		t.Errorf("the auth code was consumed: %v", err)
	}
}

// The replies carry the server's own text for a malformed id, in every position an id is bound.
func TestMalformedUUID_KeepsTheServerText(t *testing.T) {
	db, ctx := newTestDB(t), context.Background()
	db.addAuthCode(db.addUser(), "code")
	const want = `invalid input syntax for type uuid: "zzz"`
	for name, call := range map[string]func() error{
		"password user": func() error { _, err := db.PasswordUserByID(ctx, "zzz"); return err },
		"refresh token": func() error { return db.InsertRefreshToken(ctx, "zzz", "h", 1, nil) },
		"revoke all":    func() error { return db.RevokeRefreshTokens(ctx, "zzz") },
		"redeem":        func() error { return db.RedeemAuthCode(ctx, "code", "zzz", clientID, fixed("h")) },
		"auth code": func() error {
			return db.InsertAuthCode(ctx, NewAuthCode{CodeHash: "h", ClientID: clientID, UserID: "zzz", RedirectURI: uri, CodeChallenge: "c"})
		},
		"apps":            func() error { _, err := db.AuthorizedApps(ctx, "zzz"); return err },
		"revoke app":      func() error { return db.RevokeAuthorizedApp(ctx, "zzz", clientID) },
		"metadata":        func() error { _, err := db.UserMetadata(ctx, "zzz"); return err },
		"update metadata": func() error { _, err := db.UpdateUserMetadata(ctx, "zzz", ptr("1"), nil, nil); return err },
		"user":            func() error { _, err := db.User(ctx, "zzz"); return err },
		"password":        func() error { _, err := db.UpdatePasswordHash(ctx, "zzz", "h"); return err },
		"roles":           func() error { _, err := db.SetUserRoles(ctx, "zzz", []string{}, false); return err },
		"active":          func() error { _, err := db.SetUserActive(ctx, "zzz", true); return err },
		"exists":          func() error { _, err := db.UserExists(ctx, "zzz"); return err },
		"session user":    func() error { _, err := db.SessionUser(ctx, "zzz"); return err },
		"link":            func() error { _, err := db.InsertLink(ctx, "i", "s", "zzz"); return err },
		"issuers":         func() error { _, err := db.LinkIssuers(ctx, "zzz"); return err },
	} {
		if err := call(); err == nil || ErrorText(err) != want {
			t.Errorf("%s: %v, want %s", name, err, want)
		}
	}
}

func TestStatementsRunOnTheConnectionLimit(t *testing.T) {
	db := newTestDB(t)
	held, err := db.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Rollback(context.Background()) }()
	ada := db.addUser()
	if err := db.InsertRefreshToken(context.Background(), ada.ID, "h", 60, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// A rotation that needed a second connection would wait for the held one until the deadline.
	if _, err := db.RotateRefreshToken(ctx, "h", false, fixed("h2")); err != nil {
		t.Errorf("rotation with one free connection: %v", err)
	}
	if got := db.pool.Config().MaxConns; got != 2 {
		t.Errorf("MaxConns = %d", got)
	}
}
