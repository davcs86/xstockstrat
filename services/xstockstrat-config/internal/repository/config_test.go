package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"

	"github.com/xstockstrat/config/internal/rules"
	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

func newMock(t *testing.T) (*Repo, pgxmock.PgxPoolIface) {
	t.Helper()
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(pgxmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		mock.Close()
	})
	return NewWithDB(mock), mock
}

var rowNames = []string{"namespace", "key", "value_type", "value_data", "is_secret", "environment", "updated_at"}

func TestSnapshotReads(t *testing.T) {
	repo, mock := newMock(t)
	row := testdata.Row("limits.max", "int", "5")
	result := func() *pgxmock.Rows {
		return mock.NewRows(rowNames).AddRow(row.Namespace, row.Key, row.ValueType, row.Data, row.Secret, row.Environment, row.UpdatedAt)
	}
	ctx := context.Background()
	mock.ExpectQuery(globalsSQL).WillReturnRows(result())
	mock.ExpectQuery(namespaceSQL).WithArgs("acme", "staging").WillReturnRows(result())
	mock.ExpectQuery(userSQL).WithArgs("acme", "staging", "u-7").WillReturnRows(result())
	if got, err := repo.Globals(ctx); err != nil || !reflect.DeepEqual(got, []value.Row{row}) {
		t.Errorf("globals: %+v, %v", got, err)
	}
	if got, err := repo.Namespace(ctx, "acme", "staging"); err != nil || !reflect.DeepEqual(got, []value.Row{row}) {
		t.Errorf("namespace: %+v, %v", got, err)
	}
	if got, err := repo.User(ctx, "acme", "staging", "u-7"); err != nil || !reflect.DeepEqual(got, []value.Row{row}) {
		t.Errorf("user: %+v, %v", got, err)
	}
}

func decision(change func(*rules.Decision)) *rules.Decision {
	d := &rules.Decision{
		Namespace: "acme", Key: "k", ValueType: "string", Text: "PLAINTEXT", Author: "u-1", Reason: "why", Environment: "staging",
	}
	change(d)
	return d
}

func TestUpsert(t *testing.T) {
	repo, mock := newMock(t)
	ok := pgconn.NewCommandTag("INSERT 0 1")
	mock.ExpectExec(upsertSQL).
		WithArgs("acme", "k", "string", "PLAINTEXT", []byte(nil), false, "u-1", "why", "staging", "", "").WillReturnResult(ok)
	mock.ExpectExec(upsertSQL).
		WithArgs("acme", "k", "string", "[redacted]", []byte("blob"), true, "u-1", "why", "staging", "u-1", "poller").WillReturnResult(ok)

	ctx := context.Background()
	if err := repo.Upsert(ctx, decision(func(*rules.Decision) {}), nil); err != nil {
		t.Error(err)
	}
	secret := decision(func(d *rules.Decision) { d.Secret, d.UserID, d.CallerIdentity = true, "u-1", "poller" })
	if err := repo.Upsert(ctx, secret, []byte("blob")); err != nil {
		t.Error(err)
	}
	if err := repo.Upsert(ctx, secret, nil); err == nil || strings.Contains(err.Error(), "PLAINTEXT") {
		t.Errorf("a secret without ciphertext: %v", err)
	}
}

func TestSingleRowReads(t *testing.T) {
	repo, mock := newMock(t)
	ctx := context.Background()
	flag := func(rows *pgxmock.Rows) {
		mock.ExpectQuery(storedKeySQL).WithArgs("acme", "k", "staging", "").WillReturnRows(rows)
	}
	flag(mock.NewRows([]string{"is_secret", "value_type"}).AddRow(true, "int"))
	if got, err := repo.StoredKey(ctx, "acme", "k", "staging", ""); err != nil || got == nil || *got != (rules.StoredKey{Secret: true, ValueType: "int"}) {
		t.Errorf("flag = %v, %v", got, err)
	}
	flag(mock.NewRows([]string{"is_secret", "value_type"}))
	if got, err := repo.StoredKey(ctx, "acme", "k", "staging", ""); err != nil || got != nil {
		t.Errorf("flag without a row = %v, %v", got, err)
	}
	blob := func(rows *pgxmock.Rows) {
		mock.ExpectQuery(secretSQL).WithArgs("acme", "k", "staging", "u-7").WillReturnRows(rows)
	}
	blob(mock.NewRows([]string{"value_encrypted"}).AddRow([]byte{1, 2}))
	if got, err := repo.SecretBlob(ctx, "acme", "k", "staging", "u-7"); err != nil || len(got) != 2 {
		t.Errorf("blob = %v, %v", got, err)
	}
	blob(mock.NewRows([]string{"value_encrypted"}).AddRow([]byte(nil)))
	blob(mock.NewRows([]string{"value_encrypted"}))
	for range 2 {
		if got, err := repo.SecretBlob(ctx, "acme", "k", "staging", "u-7"); err != nil || len(got) != 0 {
			t.Errorf("unset blob = %v, %v", got, err)
		}
	}
}

func TestErrorsReadAsTheServersMessage(t *testing.T) {
	repo, mock := newMock(t)
	for code, caller := range map[string]bool{"23514": true, "23505": true, "23502": false, "57014": false} {
		mock.ExpectExec(notifySQL).WithArgs("config_changed", "{}").
			WillReturnError(&pgconn.PgError{Severity: "ERROR", Code: code, Message: "the primary message", Detail: "detail"})
		err := repo.Announce(context.Background(), "{}")
		if err == nil || err.Error() != "the primary message" || CallerError(err) != caller {
			t.Errorf("%s: %v, caller error %v", code, err, CallerError(err))
		}
	}
	other := errors.New("dial tcp: refused")
	mock.ExpectQuery(globalsSQL).WillReturnError(other)
	if _, err := repo.Globals(context.Background()); !errors.Is(err, other) || CallerError(err) {
		t.Errorf("err = %v", err)
	}
	if plain(nil) != nil || CallerError(nil) {
		t.Error("nil must stay nil")
	}
}

type deadlineConn struct{ seen context.Context }

func (d *deadlineConn) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	d.seen = ctx
	return pgconn.CommandTag{}, ctx.Err()
}

func (d *deadlineConn) Query(context.Context, string, ...any) (pgx.Rows, error) { panic("unused") }

func TestAStatementOutlivesItsCallerButNotItsLimit(t *testing.T) {
	db := &deadlineConn{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := NewWithDB(db).Announce(ctx, "{}"); err != nil {
		t.Errorf("a cancelled caller cancelled the statement: %v", err)
	}
	deadline, ok := db.seen.Deadline()
	if left := time.Until(deadline); !ok || left > 15*time.Second || left < 14*time.Second {
		t.Errorf("the statement's limit is %v away", left)
	}
}
