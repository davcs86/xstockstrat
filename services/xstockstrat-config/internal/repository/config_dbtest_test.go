//go:build dbtest

package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/authz"
	"github.com/xstockstrat/config/internal/rules"
	"github.com/xstockstrat/config/internal/value"
)

func write(t *testing.T, repo *Repo, namespace, key, userID, text string, change ...func(*rules.Decision)) {
	t.Helper()
	d := &rules.Decision{
		Namespace: namespace, Key: key, ValueType: "string", Text: text, Author: "u-1", Reason: "test", Environment: "staging", UserID: userID,
	}
	var blob []byte
	for _, fn := range change {
		fn(d)
	}
	if d.Secret {
		blob = []byte(text)
	}
	if err := repo.Upsert(context.Background(), d, blob); err != nil {
		t.Fatal(err)
	}
}

func TestDB_ReadsNeverCrossScopes(t *testing.T) {
	db := admin(t)
	ns := scratch(t, db)
	pool, _ := testPool(t)
	repo, ctx := New(pool), context.Background()
	write(t, repo, ns, "theme", "", "light")
	write(t, repo, ns, "theme", "u-7", "dark")
	write(t, repo, ns, "only.own", "u-7", "x")
	write(t, repo, ns, "theme", "", "prod", func(d *rules.Decision) { d.Environment = "production" })
	write(t, repo, ns, "s", "", "blob-global", func(d *rules.Decision) { d.Secret = true })

	texts := func(rows []value.Row, err error) []string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			if r.UpdatedAt.IsZero() {
				t.Errorf("%s has no updated_at", r.Key)
			}
			out = append(out, r.Key+"="+r.Data)
		}
		slices.Sort(out)
		return out
	}
	if got, want := texts(repo.Namespace(ctx, ns, "staging")), []string{"s=[redacted]", "theme=light"}; !slices.Equal(got, want) {
		t.Errorf("global rows %q, want %q", got, want)
	}
	if got, want := texts(repo.User(ctx, ns, "staging", "u-7")), []string{"only.own=x", "theme=dark"}; !slices.Equal(got, want) {
		t.Errorf("own rows %q, want %q", got, want)
	}
	all, err := repo.Globals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	all = slices.DeleteFunc(all, func(r value.Row) bool { return r.Namespace != ns })
	if got, want := texts(all, nil), []string{"s=[redacted]", "theme=light", "theme=prod"}; !slices.Equal(got, want) {
		t.Errorf("all global rows %q, want %q", got, want)
	}

	blob := func(userID string) string {
		b, err := repo.SecretBlob(ctx, ns, "s", "staging", userID)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if blob("") != "blob-global" || blob("u-7") != "" {
		t.Errorf("secret blobs: global %q, u-7 %q; a user must not fall back to the global secret", blob(""), blob("u-7"))
	}
	if flag, err := repo.SecretFlag(ctx, ns, "only.own", "staging", ""); err != nil || flag != nil {
		t.Errorf("a per-user row answered for the global scope: %v, %v", flag, err)
	}
}

func TestDB_KeysListsOneRowPerKey(t *testing.T) {
	db := admin(t)
	ns := scratch(t, db)
	pool, _ := testPool(t)
	repo := New(pool)
	write(t, repo, ns, "b", "", "global-b")
	write(t, repo, ns, "a", "", "global-a")
	write(t, repo, ns, "a", "u-7", "own-a")
	write(t, repo, ns, "c", "u-8", "foreign")

	list := func(userID string) string {
		rows, err := repo.Keys(context.Background(), ns, "staging", userID)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.Key+"="+r.Data)
			if r.Description != "" || r.DefaultValue != "" || r.ConsumingService != "" || r.Environment != "staging" || r.UpdatedAt.IsZero() {
				t.Errorf("row %+v", r)
			}
		}
		return strings.Join(out, " ")
	}
	for userID, want := range map[string]string{"": "a=global-a b=global-b", "u-7": "a=own-a b=global-b", "u-8": "a=global-a b=global-b c=foreign"} {
		if got := list(userID); got != want {
			t.Errorf("keys for %q: %s, want %s", userID, got, want)
		}
	}
}

func TestDB_UpsertKeepsTheTypeAndWritesTheAudit(t *testing.T) {
	db := admin(t)
	ns := scratch(t, db)
	pool, _ := testPool(t)
	repo := New(pool)
	write(t, repo, ns, "k", "", "five")
	write(t, repo, ns, "k", "", "5", func(d *rules.Decision) { d.ValueType, d.CallerIdentity, d.Reason = "float", "poller", "" })
	row := scan[string](t, db, `SELECT concat_ws('|', value_type, value_data, value_encrypted IS NULL, is_secret, updated_by,
		'<' || update_reason || '>', caller_identity, user_id IS NULL) FROM config.config_values WHERE namespace = $1`, ns)
	if want := "string|5|t|f|u-1|<>|poller|t"; row != want {
		t.Errorf("row %s, want %s", row, want)
	}
	if n := scan[int](t, db, `SELECT count(*) FROM config.config_audit WHERE namespace = $1`, ns); n != 2 {
		t.Errorf("%d audit rows, want 2", n)
	}
}

func TestDB_Siblings(t *testing.T) {
	db := admin(t)
	ns := scratch(t, db)
	pool, _ := testPool(t)
	repo := New(pool)
	write(t, repo, ns, "a.b", "", "1")
	write(t, repo, ns, "c", "", "2")
	write(t, repo, ns, "c", "u-7", "9")
	rows, err := repo.Siblings(context.Background(), "staging", []string{ns + ".a.b", ns + ".c", ns + ".missing"})
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(rows, func(a, b rules.SiblingRow) int { return strings.Compare(a.Key, b.Key) })
	if want := []rules.SiblingRow{{Namespace: ns, Key: "a.b", Data: "1"}, {Namespace: ns, Key: "c", Data: "2"}}; !slices.Equal(rows, want) {
		t.Errorf("siblings %+v, want %+v", rows, want)
	}
}

func TestDB_Errors(t *testing.T) {
	db := admin(t)
	ns := scratch(t, db)
	pool, _ := testPool(t)
	repo, ctx := New(pool), context.Background()

	prefixed := &rules.Decision{Namespace: ns, Key: ns + ".k", ValueType: "string", Author: "u", Environment: "staging"}
	if err := repo.Upsert(ctx, prefixed, nil); !CallerError(err) || !strings.Contains(err.Error(), "config_values_key_relative_check") {
		t.Errorf("a prefixed key: %v", err)
	}
	if _, err := repo.User(ctx, ns, "staging", "a\x00b"); err == nil || err.Error() != `invalid byte sequence for encoding "UTF8": 0x00` || CallerError(err) {
		t.Errorf("a NUL: %v", err)
	}
}

func TestDB_ASlowStatementEndsAndTheConnectionServesOn(t *testing.T) {
	pool, _ := testPool(t)
	repo := New(pool)
	started := time.Now()
	err := repo.run(context.Background(), func(ctx context.Context, c conn) error {
		_, err := c.Exec(ctx, `SELECT pg_sleep(30)`)
		return err
	})
	if took := time.Since(started); err == nil || took < 14*time.Second || took > 17*time.Second {
		t.Errorf("err %v after %v", err, took)
	}
	if _, err := repo.Namespace(context.Background(), "platform", "staging"); err != nil {
		t.Errorf("the next read failed: %v", err)
	}
}

func TestDB_AnnounceArrivesByteEqual(t *testing.T) {
	db := admin(t)
	ns := scratch(t, db)
	pool, _ := testPool(t)
	listener, err := db.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Release()
	if _, err := listener.Exec(context.Background(), "LISTEN config_changed"); err != nil {
		t.Fatal(err)
	}
	d := rules.NewDecision(&configv1.SetConfigRequest{Namespace: ns, Key: `q"<é>`, UserId: "u-7"}, authz.Caller{})
	if err := New(pool).Announce(context.Background(), d.ChangePayload()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), guard)
	defer cancel()
	for {
		n, err := listener.Conn().WaitForNotification(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(n.Payload, ns) {
			if want := `{"namespace":"` + ns + `","key":"q\"<é>","environment":"staging","user_id":"u-7"}`; n.Payload != want {
				t.Errorf("payload %s, want %s", n.Payload, want)
			}
			return
		}
	}
}

func TestDB_PgErrorStaysReachable(t *testing.T) {
	pool, _ := testPool(t)
	_, err := New(pool).User(context.Background(), "x", "staging", "\x00")
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "22021" {
		t.Errorf("err = %#v", err)
	}
}
