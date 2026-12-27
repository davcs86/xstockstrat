//go:build dbtest

package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/test/bufconn"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/dbtls"
	"github.com/xstockstrat/config/internal/feed"
	"github.com/xstockstrat/config/internal/repository"
	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

// quiet is how long nothing may arrive for a message count to be final.
const quiet = 2 * time.Second

// gatedSource is the real repository whose per-user reads can be held: a row lock would not block a
// plain SELECT.
type gatedSource struct {
	*repository.Repo

	mu      sync.Mutex
	reached chan struct{}
	release chan struct{}
}

func (g *gatedSource) hold() (reached, release chan struct{}) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reached, g.release = make(chan struct{}), make(chan struct{})
	return g.reached, g.release
}

func (g *gatedSource) User(ctx context.Context, namespace, environment, userID string) ([]value.Row, error) {
	g.mu.Lock()
	reached, release := g.reached, g.release
	g.reached, g.release = nil, nil
	g.mu.Unlock()
	rows, err := g.Repo.User(ctx, namespace, environment, userID)
	if reached != nil {
		close(reached)
		<-release
	}
	return rows, err
}

// dbRig is the service on the real database, under an application_name of its own.
type dbRig struct {
	t           *testing.T
	admin       *pgxpool.Pool
	application string
	namespace   string
	source      *gatedSource
	logs        *logBuffer
	ca          *testdata.CA
	lis         *bufconn.Listener
}

func randomHex() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func databaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("CONFIG_DB_TEST_URL")
	if url == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("CONFIG_DB_TEST_URL is unset under CI=true; the config-db-test job must provide it")
		}
		t.Skip("CONFIG_DB_TEST_URL unset; skipping real-Postgres test")
	}
	return url
}

func servicePool(t *testing.T) (pool *pgxpool.Pool, application string) {
	t.Helper()
	cfg, err := dbtls.PoolConfig(databaseURL(t), "")
	if err != nil {
		t.Fatal(err)
	}
	application = "config-test-" + randomHex()
	cfg.ConnConfig.RuntimeParams["application_name"] = application
	if pool, err = repository.NewPool(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, application
}

func newDBRig(t *testing.T, options feed.Options) *dbRig {
	t.Helper()
	admin, err := pgxpool.New(context.Background(), databaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	t.Setenv("CONFIG_SECRETS_ENCRYPTION_KEY", testdata.MasterKey)
	pool, application := servicePool(t)
	r := &dbRig{
		t: t, admin: admin, application: application, namespace: "t" + randomHex(),
		source: &gatedSource{Repo: repository.New(pool)}, logs: captureLogs(t), ca: testdata.NewCA(t),
	}
	t.Cleanup(func() { r.exec(`DELETE FROM config.config_values WHERE namespace = $1`, r.namespace) })
	changes := feed.New(r.source, repository.AcquireListener(pool), options)
	if err := changes.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(changes.Stop)
	r.lis = serve(t, r.ca, New(changes, r.source.Repo, time.Now))
	return r
}

func (r *dbRig) exec(sql string, args ...any) {
	r.t.Helper()
	if _, err := r.admin.Exec(context.Background(), sql, args...); err != nil {
		r.t.Fatalf("%s: %v", sql, err)
	}
}

func (r *dbRig) client(sans ...string) configv1.ConfigServiceClient {
	r.t.Helper()
	return dial(r.t, r.lis, r.ca, sans...)
}

func (r *dbRig) set(key string, v *configv1.ConfigValue) {
	r.t.Helper()
	req := &configv1.SetConfigRequest{Namespace: r.namespace, Key: key, Value: v, CreateKey: true}
	if _, err := r.client().SetConfig(asAdmin(r.t), req); err != nil {
		r.t.Fatal(err)
	}
}

func (r *dbRig) stored(key string) string {
	r.t.Helper()
	var row string
	err := r.admin.QueryRow(context.Background(),
		`SELECT concat_ws('|', value_type, value_data) FROM config.config_values WHERE namespace = $1 AND key = $2`, r.namespace, key).Scan(&row)
	if err != nil {
		r.t.Fatal(err)
	}
	return row
}

// counter collects every message of a subscription, so that a test can count them.
type counter struct {
	messages chan *configv1.ConfigSnapshot
	ended    chan error
}

func (r *dbRig) subscribe(userID string) *counter {
	r.t.Helper()
	s := watch(r.t, r.client(), &configv1.WatchConfigRequest{Namespace: r.namespace, UserId: userID})
	c := &counter{make(chan *configv1.ConfigSnapshot, 1000), make(chan error, 1)}
	go func() {
		for {
			msg, err := s.recv.Recv()
			if err != nil {
				c.ended <- err
				return
			}
			c.messages <- msg
		}
	}()
	return c
}

func (c *counter) next(t *testing.T) *configv1.ConfigSnapshot {
	t.Helper()
	select {
	case msg := <-c.messages:
		return msg
	case err := <-c.ended:
		t.Fatalf("the stream ended: %v", err)
	case <-time.After(guard):
		t.Fatalf("nothing arrived within %s", guard)
	}
	return nil
}

func (c *counter) nothingMore(t *testing.T) {
	t.Helper()
	select {
	case msg := <-c.messages:
		t.Errorf("an extra message arrived: %v", msg)
	case err := <-c.ended:
		t.Errorf("the stream ended: %v", err)
	case <-time.After(quiet):
	}
}

func TestDB_AChangeReachesEverySubscriberOnce(t *testing.T) { // AC-4, AC-8
	r := newDBRig(t, feed.Options{DisableTick: true})
	r.set("limits.max", integer(5))
	r.set("feature.on", text("yes"))
	c, own := r.subscribe(""), r.subscribe("u-7")
	first := c.next(t)
	own.next(t)

	r.exec(`SELECT pg_notify('config_changed', $1)`, `{"namespace":"`+r.namespace+`","environment":"staging"}`) // nothing changed
	r.set("limits.max", integer(7))
	for _, sub := range []*counter{c, own} {
		msg := sub.next(t)
		if msg.GetUpdateType() != delta || msg.GetValues()["limits.max"].GetIntVal() != 7 || len(msg.GetValues()) != 2 || msg.GetVersion() == first.GetVersion() {
			t.Errorf("DELTA = %v", msg)
		}
		sub.nothingMore(t)
	}
}

func TestDB_AChangeDuringTheSnapshotReadGivesOneDelta(t *testing.T) { // AC-6
	r := newDBRig(t, feed.Options{DisableTick: true})
	r.set("limits.max", integer(5))
	other := r.subscribe("")
	other.next(t)

	reached, release := r.source.hold()
	own := r.subscribe("u-7")
	select {
	case <-reached:
	case <-time.After(guard):
		t.Fatal("the snapshot read was not reached")
	}
	r.set("limits.max", integer(6))
	if got := other.next(t).GetValues()["limits.max"].GetIntVal(); got != 6 {
		t.Fatalf("the change was broadcast as %d", got)
	}
	close(release)
	a, b := own.next(t), own.next(t)
	if a.GetUpdateType() != snapshot || a.GetValues()["limits.max"].GetIntVal() != 5 ||
		b.GetUpdateType() != delta || b.GetValues()["limits.max"].GetIntVal() != 6 {
		t.Errorf("got %v then %v", a, b)
	}
	own.nothingMore(t)
}

func TestDB_JunkNotificationsAreIgnored(t *testing.T) { // AC-10
	r := newDBRig(t, feed.Options{DisableTick: true})
	r.set("k", text("a"))
	c := r.subscribe("")
	c.next(t)
	r.exec(`UPDATE config.config_values SET value_data = 'b' WHERE namespace = $1`, r.namespace) // unannounced
	for _, payload := range []string{"not json", `{"key":"x"}`, `{"marker":"relative_keys_v1"}`, `{"Namespace":"` + r.namespace + `"}`, ""} {
		r.exec(`SELECT pg_notify('config_changed', $1)`, payload)
	}
	r.exec(`SELECT pg_notify('config_heartbeat', '00000000-0000-4000-8000-000000000000:1')`)
	c.nothingMore(t)
	r.exec(`SELECT pg_notify('config_changed', $1)`, `{"namespace":"`+r.namespace+`"}`) // no environment means staging
	if got := c.next(t).GetValues()["k"].GetStringVal(); got != "b" {
		t.Errorf("k = %q", got)
	}
}

func TestDB_WritesAreStoredAsNodeStoredThem(t *testing.T) { // AC-14
	r := newDBRig(t, feed.Options{DisableTick: true})
	r.set("limits.label", text("five"))
	r.set("limits.label", number(5.0))
	if got := r.stored("limits.label"); got != "string|5" {
		t.Errorf("limits.label is %s, want string|5", got)
	}
	r.set("big", number(1e21))
	if got := r.stored("big"); got != "float|1e+21" {
		t.Errorf("big is %s", got)
	}
	_, err := r.client().SetConfig(asAdmin(t), &configv1.SetConfigRequest{Namespace: r.namespace, Key: "a\x00b", Value: text("x"), CreateKey: true})
	wantStatus(t, err, codes.Internal, `invalid byte sequence for encoding "UTF8": 0x00`)
}

// Feature 390: the former poller writes nothing, from the trading peer included; an admin still does.
// It needs the seeded platform/trading_state row; it is put back as it was.
func TestDB_OnlyAnAdminWritesTheTradingState(t *testing.T) {
	r := newDBRig(t, feed.Options{DisableTick: true})
	const scope = ` WHERE namespace = 'platform' AND key = 'trading_state' AND environment = 'staging' AND user_id IS NULL`
	const poller = "trading-reconciliation-poller"
	var data, updatedBy, reason, identity *string
	if err := r.admin.QueryRow(context.Background(), `SELECT value_data, updated_by, update_reason, caller_identity FROM config.config_values`+scope).
		Scan(&data, &updatedBy, &reason, &identity); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		r.exec(`UPDATE config.config_values SET value_data = $1, updated_by = $2, update_reason = $3, caller_identity = $4`+scope, data, updatedBy, reason, identity)
	})
	read := func(sql string) (got string) {
		if err := r.admin.QueryRow(context.Background(), sql).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	const rowSQL = `SELECT concat_ws('|', value_data, updated_by, coalesce(caller_identity, 'NULL'), update_reason) FROM config.config_values` + scope
	const auditSQL = `SELECT count(*)::text FROM config.config_audit WHERE changed_by = '` + poller + `' OR caller_identity = '` + poller + `'`
	row, audit := read(rowSQL), read(auditSQL)
	send := func(ctx context.Context, san, state string) error {
		_, err := r.client(san).SetConfig(ctx, &configv1.SetConfigRequest{Namespace: "platform", Key: "trading_state", Value: text(state), Reason: "drift"})
		return err
	}
	for _, san := range []string{"xstockstrat-trading", "xstockstrat-notify"} {
		for _, state := range []string{"REDUCE_ONLY", "HALTED", "ACTIVE"} {
			wantStatus(t, send(with(t, "x-internal-caller", poller), san, state), codes.PermissionDenied, "admin scope required")
		}
	}
	if got := read(rowSQL); got != row {
		t.Errorf("row %s, want %s", got, row)
	}
	if got := read(auditSQL); got != audit {
		t.Errorf("%s audit rows name the poller, want %s", got, audit)
	}
	if err := send(with(t, "x-access-scope", "7", "x-user-id", "admin-7", "x-internal-caller", poller), "xstockstrat-trading", "HALTED"); err != nil {
		t.Fatal(err)
	}
	if got := read(rowSQL); got != "HALTED|admin-7|NULL|drift" {
		t.Errorf("row %s", got)
	}
}

func (r *dbRig) connections() (total, listening int) {
	r.t.Helper()
	err := r.admin.QueryRow(context.Background(), `SELECT count(*), count(*) FILTER (WHERE query ILIKE 'LISTEN%' OR query LIKE '%pg_notify%')
		FROM pg_stat_activity WHERE application_name = $1`, r.application).Scan(&total, &listening)
	if err != nil {
		r.t.Fatal(err)
	}
	return total, listening
}

func TestDB_ALostListenerRecovers(t *testing.T) { // AC-9
	r := newDBRig(t, feed.Options{})
	r.set("k", text("a"))
	c := r.subscribe("")
	first := c.next(t)
	r.exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		WHERE application_name = $1 AND (query ILIKE 'LISTEN%' OR query LIKE '%config_heartbeat%')`, r.application)
	msg := c.next(t)
	if msg.GetUpdateType() != delta || msg.GetVersion() != first.GetVersion() {
		t.Errorf("after the reconnect: %v", msg)
	}
	if line := r.logs.want(t, "config LISTEN connection lost"); !strings.Contains(line["error"].(string), "terminating connection") {
		t.Errorf("log = %v", line)
	}
	r.set("k", text("b"))
	if got := c.next(t).GetValues()["k"].GetStringVal(); got != "b" {
		t.Errorf("k = %q: the new listener does not deliver", got)
	}
}

func TestDB_TwoConnectionsAtMost(t *testing.T) { // AC-7, AC-21
	r := newDBRig(t, feed.Options{})
	r.set("k", text("a"))
	subs := []*counter{r.subscribe(""), r.subscribe("u-7"), r.subscribe("u-8")}
	for _, c := range subs {
		c.next(t)
	}
	for started := time.Now(); time.Since(started) < 30*time.Second; time.Sleep(250 * time.Millisecond) {
		if _, err := r.client().GetConfig(with(t), get(r.namespace, "u-7")); err != nil {
			t.Fatal(err)
		}
		if total, listening := r.connections(); total > 2 || listening != 1 {
			t.Fatalf("%d connections, %d of them the listener", total, listening)
		}
	}
	for i, c := range subs {
		if n := len(c.messages); n < 2 || n > 3 {
			t.Errorf("subscriber %d got %d re-sends in 30 s, want one every 10 s", i, n)
		}
	}
}

func TestDB_APoolOfOneNeverFinishesBooting(t *testing.T) {
	t.Setenv("DB_POOL_MAX", "1")
	pool, _ := servicePool(t)
	changes := feed.New(repository.New(pool), repository.AcquireListener(pool), feed.Options{})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := changes.Start(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Start returned %v; the listener holds the only connection", err)
	}
	go changes.Stop()
}
