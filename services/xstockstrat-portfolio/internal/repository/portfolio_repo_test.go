package repository

import (
	"context"
	"encoding/base64"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
)

// positionRowCols mirrors positionColumns for pgxmock result rows.
var positionRowCols = []string{
	"symbol", "qty", "avg_entry_price", "cost_basis", "opened_at", "trading_mode", "account_id",
	"current_price", "market_value", "unrealized_pnl", "unrealized_pnl_pct", "day_pnl",
	"day_pnl_pct", "stop_order_id", "take_profit_order_id", "source", "as_of",
}

// fakeNoRowsRow simulates a pgx.Row whose Scan reports no matching row.
type fakeNoRowsRow struct{}

func (fakeNoRowsRow) Scan(dest ...any) error { return pgx.ErrNoRows }

// fakeScanErrRow simulates a genuine scan/DB failure, distinct from "no rows".
type fakeScanErrRow struct{}

func (fakeScanErrRow) Scan(dest ...any) error { return errors.New("connection reset") }

func TestScanPositionRow_NoRows_ReturnsErrPositionNotFound(t *testing.T) {
	_, err := scanPositionRow(fakeNoRowsRow{})
	if !errors.Is(err, ErrPositionNotFound) {
		t.Fatalf("expected ErrPositionNotFound, got %v", err)
	}
}

func TestScanPositionRow_OtherScanError_NotErrPositionNotFound(t *testing.T) {
	_, err := scanPositionRow(fakeScanErrRow{})
	if err == nil {
		t.Fatal("expected an error")
	}
	if errors.Is(err, ErrPositionNotFound) {
		t.Fatal("a generic scan failure must not be classified as ErrPositionNotFound")
	}
}

// TestGetPosition_ScopesToRequestedAccount is the feature-125 regression for the account_id
// passthrough fix. Two accounts hold the same (user, symbol, mode); we request the account whose
// row is NOT the most-recently-opened, so the pre-fix query — `ORDER BY opened_at DESC LIMIT 1`
// with no account predicate — would return the other account's row. pgxmock asserts the emitted
// SQL carries the `account_id=$4` predicate, binds the requested account, and that GetPosition
// returns that account's distinguishing value (qty). The service has no live-DB test harness and
// CI provisions no database, so the query is exercised through pgxmock (feature 125, FR-14).
func TestGetPosition_ScopesToRequestedAccount(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &PortfolioRepo{db: mock}

	// The requested account ("acc-target") holds qty 10; the other account ("acc-other", the
	// most-recently-opened) holds qty 999. Only the account-scoped query returns qty 10.
	rows := mock.NewRows(positionRowCols).AddRow(
		"AAPL", 10.0, 150.0, 1500.0, time.Now(), "TRADING_MODE_PAPER", "acc-target",
		0.0, 0.0, 0.0, 0.0, 0.0, 0.0, "", "", 0, nil,
	)

	mock.ExpectQuery(`account_id=\$4`).
		WithArgs("user-1", "AAPL", commonv1.TradingMode_TRADING_MODE_PAPER.String(), "acc-target").
		WillReturnRows(rows)

	pos, err := repo.GetPosition(
		context.Background(), "user-1", "AAPL",
		commonv1.TradingMode_TRADING_MODE_PAPER, "acc-target",
	)
	if err != nil {
		t.Fatalf("GetPosition: %v", err)
	}
	if pos.Qty != 10.0 {
		t.Fatalf("expected qty 10 for the requested account, got %v (wrong account returned)", pos.Qty)
	}
	if pos.AccountId != "acc-target" {
		t.Fatalf("expected account_id acc-target, got %q", pos.AccountId)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("pgxmock expectations unmet (query did not carry the account_id predicate/arg): %v", err)
	}
}

// TestGetAccountDrawdowns_ScopesToUserAndMode is the feature-172 regression proving the drawdown
// fetch projects account_id/equity/peak_equity and scopes to (user_id=$1, trading_mode=$2). CI
// provisions no database, so the query shape is asserted through pgxmock.
func TestGetAccountDrawdowns_ScopesToUserAndMode(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &PortfolioRepo{db: mock}

	rows := mock.NewRows([]string{"account_id", "equity", "peak_equity"}).
		AddRow("acc-breach", 97.0, 100.0). // 3% drawdown
		AddRow("acc-ok", 99.0, 100.0)      // 1% drawdown

	mock.ExpectQuery(`SELECT account_id, equity, peak_equity.*WHERE user_id=\$1 AND trading_mode=\$2`).
		WithArgs("user-1", commonv1.TradingMode_TRADING_MODE_PAPER.String()).
		WillReturnRows(rows)

	got, err := repo.GetAccountDrawdowns(
		context.Background(), "user-1", commonv1.TradingMode_TRADING_MODE_PAPER.String())
	if err != nil {
		t.Fatalf("GetAccountDrawdowns: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].AccountID != "acc-breach" || got[0].Equity != 97.0 || got[0].PeakEquity != 100.0 {
		t.Fatalf("row[0] = %+v, want {acc-breach 97 100}", got[0])
	}
	if got[1].AccountID != "acc-ok" || got[1].Equity != 99.0 || got[1].PeakEquity != 100.0 {
		t.Fatalf("row[1] = %+v, want {acc-ok 99 100}", got[1])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

// TestUpsertAccountBalance_RaisesPeakEquityWithGreatest asserts the feature-172 HWM SQL contract:
// the upsert carries peak_equity in the INSERT and raises it with GREATEST on conflict, so the
// high-water-mark rises with each balance sync and never falls. The runtime GREATEST semantics
// (rises to 120, stays 120 on a later 90) are proven at CI/deploy migration apply, not in unit
// tests — CI provisions no database (mirrors offline migration verification).
func TestUpsertAccountBalance_RaisesPeakEquityWithGreatest(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &PortfolioRepo{db: mock}

	mock.ExpectExec(`(?s)peak_equity.*peak_equity = GREATEST\(portfolio\.account_balances\.peak_equity, EXCLUDED\.equity\)`).
		WithArgs("acc-1", "user-1", commonv1.TradingMode_TRADING_MODE_PAPER.String(),
			0.0, 0.0, 120.0, 100.0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))

	err = repo.UpsertAccountBalance(
		context.Background(), "acc-1", "user-1",
		commonv1.TradingMode_TRADING_MODE_PAPER.String(), 0.0, 0.0, 120.0, 100.0)
	if err != nil {
		t.Fatalf("UpsertAccountBalance: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

// emptyStringSlice matches only a non-nil, zero-length []string: a nil slice binds SQL NULL, which
// turns the first-page cursor predicate into NULL and returns no rows.
type emptyStringSlice struct{}

func (emptyStringSlice) Match(v interface{}) bool {
	s, ok := v.([]string)
	return ok && s != nil && len(s) == 0
}

func positionRow(rows *pgxmock.Rows, symbol, mode, account string) *pgxmock.Rows {
	return rows.AddRow(symbol, 1.0, 1.0, 1.0, time.Now(), mode, account,
		0.0, 0.0, 0.0, 0.0, 0.0, 0.0, "", "", 0, nil)
}

func TestListPositions_FirstPageBindsEmptyCursorArray(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()
	repo := &PortfolioRepo{db: mock}

	rows := mock.NewRows(positionRowCols)
	for _, r := range [][3]string{
		{"AAPL", "TRADING_MODE_PAPER", "a"},
		{"AAPL", "TRADING_MODE_PAPER", "b"},
		{"AAPL", "TRADING_MODE_PAPER", "c"},
		{"MSFT", "TRADING_MODE_PAPER", "a"},
	} {
		positionRow(rows, r[0], r[1], r[2])
	}
	mock.ExpectQuery(`(?s)cardinality\(\$\d+::text\[\]\).*\(\$\d+::text\[\]\)\[1\]`).
		WithArgs("u1", emptyStringSlice{}, 4).
		WillReturnRows(rows)

	got, next, err := repo.ListPositions(context.Background(), "u1", commonv1.TradingMode_TRADING_MODE_UNSPECIFIED,
		3, "", "", "", portfoliov1.PositionSide_POSITION_SIDE_UNSPECIFIED)
	if err != nil {
		t.Fatalf("ListPositions: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d positions, want 3", len(got))
	}
	cursor, err := decodePositionCursor(next)
	if err != nil {
		t.Fatalf("decodePositionCursor(%q): %v", next, err)
	}
	if want := []string{"AAPL", "TRADING_MODE_PAPER", "c"}; !reflect.DeepEqual(cursor, want) {
		t.Fatalf("next token decodes to %q, want the last returned row %q (not the look-ahead row)", cursor, want)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("pgxmock expectations unmet: %v", err)
	}
}

// Feature 390 @AC-42: every read that selects a stored trading_mode returns it; an empty stored mode
// stays UNSPECIFIED, never paper.
func TestStoredTradingModeIsReturned(t *testing.T) {
	newRepo := func(t *testing.T) (*PortfolioRepo, pgxmock.PgxPoolIface) {
		t.Helper()
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatalf("pgxmock.NewPool: %v", err)
		}
		t.Cleanup(mock.Close)
		return &PortfolioRepo{db: mock}, mock
	}
	const live, paper = "TRADING_MODE_LIVE", "TRADING_MODE_PAPER"
	wantLive, wantPaper, wantNone := commonv1.TradingMode_TRADING_MODE_LIVE, commonv1.TradingMode_TRADING_MODE_PAPER,
		commonv1.TradingMode_TRADING_MODE_UNSPECIFIED

	t.Run("position scan", func(t *testing.T) {
		repo, mock := newRepo(t)
		rows := positionRow(positionRow(positionRow(mock.NewRows(positionRowCols), "AAPL", live, "a"), "AAPL", paper, "b"), "MSFT", "", "c")
		mock.ExpectQuery(`FROM portfolio.positions`).WithArgs("u1", emptyStringSlice{}, 11).WillReturnRows(rows)
		got, _, err := repo.ListPositions(context.Background(), "u1", wantNone, 10, "", "", "", portfoliov1.PositionSide_POSITION_SIDE_UNSPECIFIED)
		if err != nil || len(got) != 3 {
			t.Fatalf("ListPositions: %d positions, err %v", len(got), err)
		}
		if got[0].TradingMode != wantLive || got[1].TradingMode != wantPaper || got[2].TradingMode != wantNone {
			t.Fatalf("modes = %v %v %v, want LIVE PAPER UNSPECIFIED", got[0].TradingMode, got[1].TradingMode, got[2].TradingMode)
		}
	})
	t.Run("one account balance", func(t *testing.T) {
		repo, mock := newRepo(t)
		mock.ExpectQuery(`SELECT cash, buying_power, equity, last_equity, trading_mode\s+FROM portfolio.account_balances`).WithArgs("a").
			WillReturnRows(mock.NewRows([]string{"cash", "buying_power", "equity", "last_equity", "trading_mode"}).AddRow(1.0, 2.0, 3.0, 4.0, live))
		bal, err := repo.GetAccountBalance(context.Background(), "a")
		if err != nil || bal == nil || bal.TradingMode != wantLive || bal.Equity != 3 {
			t.Fatalf("GetAccountBalance = %+v, err %v, want equity 3 and LIVE", bal, err)
		}
	})
	t.Run("a user's balances", func(t *testing.T) {
		repo, mock := newRepo(t)
		mock.ExpectQuery(`SELECT account_id, cash, buying_power, equity, last_equity, trading_mode\s+FROM portfolio.account_balances`).WithArgs("u1").
			WillReturnRows(mock.NewRows([]string{"account_id", "cash", "buying_power", "equity", "last_equity", "trading_mode"}).
				AddRow("a", 1.0, 2.0, 3.0, 4.0, live).AddRow("b", 1.0, 2.0, 3.0, 4.0, paper))
		got, err := repo.ListAccountBalancesByUser(context.Background(), "u1")
		if err != nil || len(got) != 2 || got[0].Balance.TradingMode != wantLive || got[1].Balance.TradingMode != wantPaper {
			t.Fatalf("ListAccountBalancesByUser = %+v, err %v, want a LIVE and b PAPER", got, err)
		}
	})
	t.Run("a user's offline accounts", func(t *testing.T) {
		repo, mock := newRepo(t)
		mock.ExpectQuery(`SELECT account_id, trading_mode FROM portfolio.offline_account_realized WHERE user_id=\$1`).WithArgs("u1").
			WillReturnRows(mock.NewRows([]string{"account_id", "trading_mode"}).AddRow("off-a", live).AddRow("off-b", paper))
		got, err := repo.ListOfflineAccountIdsByUser(context.Background(), "u1")
		want := []OfflineAccount{{AccountID: "off-a", TradingMode: wantLive}, {AccountID: "off-b", TradingMode: wantPaper}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("ListOfflineAccountIdsByUser = %+v, err %v, want %+v", got, err, want)
		}
	})
	t.Run("drawdown rows carry the mode asked for", func(t *testing.T) {
		repo, mock := newRepo(t)
		mock.ExpectQuery(`FROM portfolio.account_balances`).WithArgs("u1", live).
			WillReturnRows(mock.NewRows([]string{"account_id", "equity", "peak_equity"}).AddRow("a", 85.0, 100.0))
		got, err := repo.GetAccountDrawdowns(context.Background(), "u1", live)
		if err != nil || len(got) != 1 || got[0].TradingMode != wantLive {
			t.Fatalf("GetAccountDrawdowns = %+v, err %v, want one LIVE row", got, err)
		}
	})
}

func TestListPositions_CursorPageBindsDecodedTuple(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()
	repo := &PortfolioRepo{db: mock}

	mock.ExpectQuery(`(?s)cardinality\(\$\d+::text\[\]\)`).
		WithArgs("u1", []string{"AAPL", "TRADING_MODE_PAPER", "c"}, 4).
		WillReturnRows(positionRow(mock.NewRows(positionRowCols), "MSFT", "TRADING_MODE_PAPER", "a"))

	token := encodePositionCursor("AAPL", "TRADING_MODE_PAPER", "c")
	got, next, err := repo.ListPositions(context.Background(), "u1", commonv1.TradingMode_TRADING_MODE_UNSPECIFIED,
		3, token, "", "", portfoliov1.PositionSide_POSITION_SIDE_UNSPECIFIED)
	if err != nil {
		t.Fatalf("ListPositions: %v", err)
	}
	if len(got) != 1 || next != "" {
		t.Fatalf("got %d positions, next %q; want 1 position and an empty token", len(got), next)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("pgxmock expectations unmet: %v", err)
	}
}

func TestListPositions_MalformedTokenIssuesNoQuery(t *testing.T) {
	for _, token := range []string{"AAPL", "BRK.B"} {
		t.Run(token, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatalf("pgxmock.NewPool: %v", err)
			}
			defer mock.Close()
			repo := &PortfolioRepo{db: mock}

			_, _, err = repo.ListPositions(context.Background(), "u1", commonv1.TradingMode_TRADING_MODE_UNSPECIFIED,
				3, token, "", "", portfoliov1.PositionSide_POSITION_SIDE_UNSPECIFIED)
			if !errors.Is(err, ErrInvalidPageToken) {
				t.Fatalf("got err %v, want ErrInvalidPageToken", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("a malformed token must not issue a query: %v", err)
			}
		})
	}
}

func TestPositionCursorCodec(t *testing.T) {
	for _, tuple := range [][3]string{
		{"AAPL", "TRADING_MODE_PAPER", "a"},
		{"BRK|B", "TRADING_MODE_LIVE", "x,\"{}\\ y"},
		{"", "", ""},
	} {
		got, err := decodePositionCursor(encodePositionCursor(tuple[0], tuple[1], tuple[2]))
		if err != nil {
			t.Fatalf("round trip %q: %v", tuple, err)
		}
		if want := tuple[:]; !reflect.DeepEqual(got, want) {
			t.Fatalf("round trip got %q, want %q", got, want)
		}
	}

	empty, err := decodePositionCursor("")
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf(`decodePositionCursor("") = %#v, %v; want a non-nil empty slice`, empty, err)
	}

	b64 := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for _, token := range []string{
		"AAPL", "BRK.B", "!!!",
		b64(`["a","b"]`), b64(`[1,2,3]`), b64(`{"a":"b"}`), b64(`null`),
	} {
		if _, err := decodePositionCursor(token); !errors.Is(err, ErrInvalidPageToken) {
			t.Errorf("decodePositionCursor(%q) err = %v, want ErrInvalidPageToken", token, err)
		}
	}
}

// TestGetSnapshot_UsesMockableDB realizes @AC-1 (feature 323): GetSnapshot must read through the
// mockable db handle, since NewPortfolioRepoWithDB leaves pool nil.
func TestGetSnapshot_UsesMockableDB(t *testing.T) {
	at := time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC)
	snapCols := []string{"portfolio_id", "snapshot_time", "equity", "cash", "day_pnl", "open_positions", "trading_mode"}

	t.Run("row returned", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatalf("pgxmock.NewPool: %v", err)
		}
		defer mock.Close()
		repo := NewPortfolioRepoWithDB(mock)

		mock.ExpectQuery(`FROM portfolio.snapshots`).
			WithArgs("pf-1", at).
			WillReturnRows(mock.NewRows(snapCols).AddRow("pf-1", at, 1250.5, 300.25, 12.75, int32(4), "TRADING_MODE_LIVE"))

		snap, err := repo.GetSnapshot(context.Background(), "pf-1", at)
		if err != nil {
			t.Fatalf("GetSnapshot: %v", err)
		}
		if snap.PortfolioId != "pf-1" || snap.Equity != 1250.5 || snap.Cash != 300.25 ||
			snap.DayPnl != 12.75 || snap.OpenPositions != 4 {
			t.Fatalf("unexpected snapshot: %+v", snap)
		}
		if snap.TradingMode != commonv1.TradingMode_TRADING_MODE_LIVE {
			t.Fatalf("TradingMode = %v, want the row's stored mode TRADING_MODE_LIVE", snap.TradingMode)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("pgxmock expectations unmet: %v", err)
		}
	})

	t.Run("mock error", func(t *testing.T) {
		mock, err := pgxmock.NewPool()
		if err != nil {
			t.Fatalf("pgxmock.NewPool: %v", err)
		}
		defer mock.Close()
		repo := NewPortfolioRepoWithDB(mock)

		mock.ExpectQuery(`FROM portfolio.snapshots`).
			WithArgs("pf-1", at).
			WillReturnError(pgx.ErrNoRows)

		snap, err := repo.GetSnapshot(context.Background(), "pf-1", at)
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("expected an error wrapping pgx.ErrNoRows, got %v", err)
		}
		if snap != nil {
			t.Fatalf("expected a nil snapshot, got %+v", snap)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("pgxmock expectations unmet: %v", err)
		}
	})
}

func TestCountPositions_UsesMockableDB(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()
	repo := NewPortfolioRepoWithDB(mock)

	mock.ExpectQuery(`FROM portfolio.positions`).
		WithArgs("user-1", commonv1.TradingMode_TRADING_MODE_PAPER.String()).
		WillReturnRows(mock.NewRows([]string{"count"}).AddRow(3))

	got, err := repo.CountPositions(context.Background(), "user-1", commonv1.TradingMode_TRADING_MODE_PAPER)
	if err != nil {
		t.Fatalf("CountPositions: %v", err)
	}
	if got != 3 {
		t.Fatalf("count = %d, want 3", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("pgxmock expectations unmet: %v", err)
	}
}

func TestUpdatePositionBracket_UsesMockableDB(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()
	repo := NewPortfolioRepoWithDB(mock)

	mock.ExpectExec(`UPDATE portfolio.positions`).
		WithArgs("user-1", "AAPL", commonv1.TradingMode_TRADING_MODE_PAPER.String(), "acc-1", "stop-1", "tp-1").
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))

	err = repo.UpdatePositionBracket(context.Background(), "user-1", "AAPL",
		commonv1.TradingMode_TRADING_MODE_PAPER.String(), "acc-1", "stop-1", "tp-1")
	if err != nil {
		t.Fatalf("UpdatePositionBracket: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("pgxmock expectations unmet: %v", err)
	}
}
