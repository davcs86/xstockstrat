//go:build dbtest

package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/identity/internal/credential"
	"github.com/xstockstrat/identity/internal/dbtls"
	"github.com/xstockstrat/identity/internal/repository"
	"github.com/xstockstrat/identity/internal/testdata"
)

type dbHarness struct {
	*harness
	pool *pgxpool.Pool
}

// openPool is the pool the service opens.
func openPool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	cfg, err := dbtls.PoolConfig(url, "")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := repository.NewPool(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// newDBHarness is the harness over the production pool on a fresh database that holds ada.
func newDBHarness(t *testing.T, keepSeedAdmin bool) dbHarness {
	t.Helper()
	pool := openPool(t, testdata.NewDatabase(t, keepSeedAdmin))
	if _, err := pool.Exec(context.Background(), `INSERT INTO identity.users (user_id, email, password_hash, roles) VALUES ($1, $2, $3, $4)`, ada.ID, ada.Email, adaHash, ada.Roles); err != nil {
		t.Fatal(err)
	}
	return dbHarness{harness: newHarness(t, repository.New(pool), nil), pool: pool}
}

func (h dbHarness) count(sql string, args ...any) (n int) {
	h.t.Helper()
	if err := h.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func bounded(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(asAdmin(), 15*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// race starts 8 calls at once and returns the winners; every loser must answer 16 with message.
func race[T any](t *testing.T, message string, call func() (T, error)) (winners []T) {
	t.Helper()
	results, errs := make([]T, 8), make([]error, 8)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			<-start
			results[i], errs[i] = call()
		})
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err == nil {
			winners = append(winners, results[i])
		} else {
			wantStatus(t, err, 16, message)
		}
	}
	if len(winners) != 1 {
		t.Fatalf("%d of 8 calls won, want 1", len(winners))
	}
	return winners
}

const unrevoked = `SELECT count(*) FROM identity.refresh_tokens WHERE revoked_at IS NULL`

// AC-8
func TestConcurrentRefresh_OneCallerWins(t *testing.T) {
	h, ctx := newDBHarness(t, false), bounded(t)
	client := h.as(peerUI)
	first, err := client.AuthenticateUser(ctx, &identityv1.AuthenticateUserRequest{Email: ada.Email, Password: password})
	if err != nil {
		t.Fatal(err)
	}
	won := race(t, "invalid or expired refresh token", func() (*identityv1.AuthTokenResponse, error) {
		return client.RefreshToken(ctx, &identityv1.RefreshTokenRequest{RefreshToken: first.RefreshToken})
	})
	if !uuidV4.MatchString(won[0].RefreshToken) || h.count(unrevoked) != 1 {
		t.Errorf("refresh token %q, %d unrevoked rows, want a UUIDv4 and 1", won[0].RefreshToken, h.count(unrevoked))
	}
	if n := h.count(unrevoked+` AND token_hash = $1`, credential.SHA256Hex(won[0].RefreshToken)); n != 1 {
		t.Error("the unrevoked row is not the returned token's")
	}
	wantEqual(t, "rejections", h.totals(), map[string]int64{"identity.refresh.rejections{kind=first_party}": 7})
}

// AC-9, AC-10 and AC-1 @252: a code and each OAuth refresh token work once.
func TestConcurrentOAuth_OneCallerWins(t *testing.T) {
	h, ctx := newDBHarness(t, false), bounded(t)
	client := h.as(peerAgent)
	registered, err := client.RegisterOAuthClient(ctx, &identityv1.RegisterOAuthClientRequest{RedirectUris: []string{appURI}, ClientName: "App"})
	if err != nil {
		t.Fatal(err)
	}
	issued, err := client.IssueAuthCode(ctx, &identityv1.IssueAuthCodeRequest{UserId: ada.ID, ClientId: registered.ClientId, RedirectUri: appURI, CodeChallenge: challenge})
	if err != nil {
		t.Fatal(err)
	}
	won := race(t, "invalid_grant", func() (*identityv1.OAuthTokenResponse, error) {
		return client.ExchangeAuthCode(ctx, exchangeRequest(func(r *identityv1.ExchangeAuthCodeRequest) { r.Code, r.ClientId = issued.Code, registered.ClientId }))
	})
	// A loser either read the code after the winner spent it, or lost the redemption itself.
	totals := h.totals()
	const failures = "identity.oauth.exchange_failures"
	if n := totals[failures+"{reason=replay}"] + totals[failures+"{reason=redeem_race}"]; n != 7 {
		t.Errorf("replay + redeem_race = %d, want 7 (%v)", n, totals)
	}
	race(t, "invalid_grant", func() (*identityv1.OAuthTokenResponse, error) {
		return client.RefreshOAuthToken(ctx, &identityv1.RefreshOAuthTokenRequest{RefreshToken: won[0].RefreshToken})
	})
	if n := h.count(unrevoked+` AND client_id = $1`, registered.ClientId); n != 1 {
		t.Errorf("%d unrevoked tokens of the client, want 1", n)
	}
}

type signalStore struct {
	Store
	entered chan struct{}
}

func (s signalStore) SetUserActive(ctx context.Context, id string, active bool) (*repository.UserRow, error) {
	close(s.entered)
	return s.Store.SetUserActive(ctx, id, active)
}

// D-15: the caller gives up while its statement waits for a connection.
func TestCancelledCaller_StillCommits(t *testing.T) {
	h := newDBHarness(t, false)
	entered := make(chan struct{})
	h.server.store = signalStore{h.server.store, entered}
	var held []*pgxpool.Conn
	for range h.pool.Config().MaxConns {
		conn, err := h.pool.Acquire(bounded(t))
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, conn)
	}
	ctx, cancel := context.WithCancel(asAdmin())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := setActive(ada.ID, false)(ctx, h.as(peerUI))
		done <- err
	}()
	<-entered
	cancel()
	if err := <-done; status.Code(err) != codes.Canceled {
		t.Fatalf("the caller got %v, want Canceled", err)
	}
	time.Sleep(50 * time.Millisecond) // the reset frame reaches the server
	for _, conn := range held {
		conn.Release()
	}
	h.waitForAudit("identity.user.deactivated")
	if n := h.count(`SELECT count(*) FROM identity.users WHERE user_id = $1 AND NOT is_active`, ada.ID); n != 1 {
		t.Error("the deactivation was lost with its caller")
	}
}

func TestMalformedUserID_AnswersTheServerText(t *testing.T) {
	h, ctx := newDBHarness(t, false), bounded(t)
	registered, err := h.as(peerAgent).RegisterOAuthClient(ctx, &identityv1.RegisterOAuthClientRequest{RedirectUris: []string{appURI}})
	if err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"GetUser":      func() error { _, err := getUser("zzz")(ctx, h.as(peerUI)); return err },
		"SetUserRoles": func() error { _, err := setRoles("zzz")(ctx, h.as(peerUI)); return err },
		"IssueAuthCode": func() error {
			_, err := h.as(peerAgent).IssueAuthCode(ctx, &identityv1.IssueAuthCodeRequest{UserId: "zzz", ClientId: registered.ClientId, RedirectUri: appURI, CodeChallenge: challenge})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) { wantStatus(t, call(), 13, `invalid input syntax for type uuid: "zzz"`) })
	}
	_, err = h.as(peerAgent).IssueAuthCode(ctx, &identityv1.IssueAuthCodeRequest{UserId: "zzz", ClientId: "nobody", RedirectUri: appURI, CodeChallenge: challenge})
	wantStatus(t, err, 5, "client not found")
}

// AC-7, against the row migration 002 seeds.
func TestSeedAdmin_IsRefusedInProductionOnly(t *testing.T) {
	h, ctx := newDBHarness(t, true), bounded(t)
	call := func() error { _, err := login("admin@localhost", "admin")(ctx, h.as(peerUI)); return err }
	if err := call(); err != nil {
		t.Fatalf("outside production: %v", err)
	}
	t.Setenv("APPLICATION_ENV", "production")
	wantStatus(t, call(), 16, "invalid credentials")
	wantEqual(t, "metrics", h.totals(), loginFailure("blocked_default_admin"))
	var seedAdminID string
	if err := h.pool.QueryRow(ctx, `SELECT user_id FROM identity.users WHERE email = 'admin@localhost'`).Scan(&seedAdminID); err != nil {
		t.Fatal(err)
	}
	lines := h.serviceLogs()
	wantEqual(t, "log", lines[len(lines)-1], logLine("WARN", seedNotice, "user_id", seedAdminID))
	if n := h.count(unrevoked); n != 1 {
		t.Errorf("%d sessions, want only the first login's", n)
	}
}
