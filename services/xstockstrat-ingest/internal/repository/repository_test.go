package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v4"

	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/sources"
	"github.com/xstockstrat/ingest/internal/testdata"
)

func TestNewPoolReadsItsEnvironment(t *testing.T) {
	const url = "postgres://u:p@127.0.0.1:1/db?sslmode=disable"
	for max, want := range map[string]int32{"": 2, "5": 5, "0": 2, "-1": 2, "x": 2, "3abc": 2, "99999999999": 2} {
		t.Setenv("DB_POOL_MAX", max)
		pool, err := NewPool(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		if got := pool.Config().MaxConns; got != want {
			t.Errorf("DB_POOL_MAX=%q: MaxConns = %d, want %d", max, got, want)
		}
		pool.Close()
	}
	for flag, want := range map[string]pgx.QueryExecMode{"": pgx.QueryExecModeCacheStatement, "true": pgx.QueryExecModeExec, "1": pgx.QueryExecModeExec, "false": pgx.QueryExecModeCacheStatement} {
		t.Setenv("DB_PGBOUNCER", flag)
		pool, err := NewPool(context.Background(), url)
		if err != nil {
			t.Fatal(err)
		}
		if got := pool.Config().ConnConfig.DefaultQueryExecMode; got != want {
			t.Errorf("DB_PGBOUNCER=%q: exec mode = %v, want %v", flag, got, want)
		}
		pool.Close()
	}
	if _, err := NewPool(context.Background(), "postgres://%zz"); err == nil {
		t.Error("a malformed URL must fail")
	}
}

// The text of a connection failure reaches callers and stored rows.
func TestConnectionErrorsHideUserAndDatabase(t *testing.T) {
	pool, err := NewPool(context.Background(), "postgres://secretuser:pw@127.0.0.1:1/secretdb?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := NewStore(pool)
	_, jobErr := s.Job(context.Background(), "1c2d3e4f-0000-4000-8000-00000000abcd")
	_, _, txErr := s.InsertSignal(context.Background(), signals.Row{}, 24)
	for name, err := range map[string]error{"query": jobErr, "exec": s.MarkSourceFed(context.Background(), "u", "s"), "transaction": txErr} {
		if err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "refused") {
			t.Errorf("%s error = %v", name, err)
		}
	}
}

func TestJobUUIDMatchesAsyncpg(t *testing.T) {
	var v struct {
		UUID []struct {
			In string
			OK *string
		}
	}
	testdata.Vectors(t, "database", &v)
	for _, c := range v.UUID {
		got, err := jobUUID(c.In)
		if (err == nil) != (c.OK != nil) || (err == nil && !strings.EqualFold(got, strings.ReplaceAll(*c.OK, "-", ""))) {
			t.Errorf("jobUUID(%q) = %q, %v; want %v", c.In, got, err, c.OK)
		}
	}
	mock, s := mockStore(t)
	if _, err := s.Job(context.Background(), "nope"); err == nil {
		t.Error("Job must refuse a malformed id")
	}
	status := backfill.StatusFailed
	if err := s.UpdateJob(context.Background(), "nope", backfill.JobUpdate{Status: &status}); err == nil {
		t.Error("UpdateJob must refuse a malformed id")
	}
	expectationsMet(t, mock)
}

func mockStore(t *testing.T) (pgxmock.PgxPoolIface, *Store) {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mock.Close)
	return mock, NewStore(mock)
}

func anyArgs(n int) []any { return slices.Repeat([]any{pgxmock.AnyArg()}, n) }

func expectationsMet(t *testing.T, mock pgxmock.PgxPoolIface) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestUpdateJobWritesOnlyTheSetColumns(t *testing.T) {
	const id = "1c2d3e4f00004000800000000000abcd"
	mock, s := mockStore(t)
	if err := s.UpdateJob(context.Background(), id, backfill.JobUpdate{}); err != nil {
		t.Errorf("an empty update must do nothing: %v", err)
	}
	status, results, nanos := backfill.StatusPartial, "{}", time.Date(2024, 1, 1, 0, 0, 0, 1999, time.UTC)
	mock.ExpectExec(`^UPDATE ingest\.backfill_jobs SET status = \$1, failed_symbols = \$2, completed_at = \$3, symbol_results = \$4::text::jsonb WHERE job_id = \$5::uuid$`).
		WithArgs(int16(5), []string{}, nanos.Truncate(time.Microsecond), "{}", id).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := s.UpdateJob(context.Background(), id, backfill.JobUpdate{Status: &status, FailedSymbols: new([]string), CompletedAt: &nanos, SymbolResults: &results}); err != nil {
		t.Error(err)
	}
	expectationsMet(t, mock)
}

var errBoom = errors.New("boom")

func TestTransactionsRollBackOnError(t *testing.T) {
	ctx := context.Background()
	const lock = `SELECT pg_advisory_xact_lock`
	for name, c := range map[string]struct {
		expect func(pgxmock.PgxPoolIface)
		run    func(*Store) error
	}{
		"signal insert fails": {
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(`INSERT INTO ingest\.newsletter_signals`).WithArgs(anyArgs(10)...).WillReturnError(errBoom)
			},
			func(s *Store) error { _, _, err := s.InsertSignal(ctx, signals.Row{}, 24); return err },
		},
		"claim fails": {
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(`INSERT INTO ingest\.newsletter_signals`).WithArgs(anyArgs(10)...).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(7)))
				m.ExpectQuery(`INSERT INTO ingest\.signal_dedup_claims`).WithArgs(anyArgs(8)...).WillReturnError(errBoom)
			},
			func(s *Store) error { _, _, err := s.InsertSignal(ctx, signals.Row{}, 24); return err },
		},
		"self-serve lock fails": {
			func(m pgxmock.PgxPoolIface) { m.ExpectExec(lock).WithArgs("backfill:AAPL").WillReturnError(errBoom) },
			func(s *Store) error { _, err := s.InsertSelfServeJob(ctx, "AAPL", backfill.NewJob{}); return err },
		},
		"self-serve insert fails": {
			func(m pgxmock.PgxPoolIface) {
				m.ExpectExec(lock).WithArgs(anyArgs(1)...).WillReturnResult(pgxmock.NewResult("SELECT", 1))
				m.ExpectQuery(`SELECT 1 FROM ingest\.backfill_jobs`).WithArgs(anyArgs(2)...).WillReturnRows(pgxmock.NewRows([]string{"n"}))
				m.ExpectExec(`INSERT INTO ingest\.backfill_jobs`).WithArgs(anyArgs(8)...).WillReturnError(errBoom)
			},
			func(s *Store) error {
				inserted, err := s.InsertSelfServeJob(ctx, "AAPL", backfill.NewJob{})
				if inserted {
					t.Error("a failed insert reported as inserted")
				}
				return err
			},
		},
		"register refused by the check": {
			func(m pgxmock.PgxPoolIface) {
				m.ExpectExec(lock).WithArgs("s").WillReturnResult(pgxmock.NewResult("SELECT", 1))
				m.ExpectQuery(`SELECT user_id FROM ingest\.signal_sources`).WithArgs(anyArgs(1)...).WillReturnRows(pgxmock.NewRows([]string{"user_id"}).AddRow("system"))
			},
			func(s *Store) error {
				row, err := s.RegisterSource(ctx, "u", sources.Write{Slug: "s"}, nil, func(holders []string) error {
					if len(holders) != 1 || holders[0] != "system" {
						t.Errorf("holders = %v", holders)
					}
					return errBoom
				})
				if row != nil {
					t.Error("a refused register returned a row")
				}
				return err
			},
		},
	} {
		mock, s := mockStore(t)
		mock.MatchExpectationsInOrder(true)
		mock.ExpectBegin()
		c.expect(mock)
		mock.ExpectRollback()
		mock.ExpectRollback().WillReturnError(pgx.ErrTxClosed) // pgx.BeginFunc's deferred second call
		if err := c.run(s); !errors.Is(err, errBoom) {
			t.Errorf("%s: error = %v", name, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCreateTemplateReportsATakenID(t *testing.T) {
	mock, s := mockStore(t)
	mock.ExpectQuery(`INSERT INTO ingest\.source_templates`).WithArgs(anyArgs(5)...).WillReturnError(&pgconn.PgError{Code: "23505"})
	if row, err := s.CreateTemplate(context.Background(), "t", "n", "d", "{}", "u"); row != nil || err != nil {
		t.Errorf("taken id: %v, %v, want nil, nil", row, err)
	}
	mock.ExpectQuery(`INSERT INTO ingest\.source_templates`).WithArgs(anyArgs(5)...).WillReturnError(&pgconn.PgError{Code: "23514", Message: "check"})
	if _, err := s.CreateTemplate(context.Background(), "t", "n", "d", "{}", "u"); err == nil {
		t.Error("any other violation must be an error")
	}
	if got, err := s.LatestTemplateVersions(context.Background(), nil); len(got) != 0 || err != nil {
		t.Errorf("no ids: %v, %v", got, err)
	}
	expectationsMet(t, mock)
}
