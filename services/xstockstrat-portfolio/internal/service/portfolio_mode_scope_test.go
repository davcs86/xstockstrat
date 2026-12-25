package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	"github.com/xstockstrat/portfolio/internal/config"
	"github.com/xstockstrat/portfolio/internal/repository"
	"github.com/xstockstrat/portfolio/internal/testdata"
)

// Feature 390 — a portfolio read never sums paper with live (FR-3) and risk alerts name the mode (FR-14).

const (
	modeUser  = "u-1"
	liveAcct  = "acct-live-1"
	paperAcct = "acct-paper-1"
	liveMode  = commonv1.TradingMode_TRADING_MODE_LIVE
	noMode    = commonv1.TradingMode_TRADING_MODE_UNSPECIFIED
)

// modeBal is one stored balance row; day P&L is equity - lastEquity.
type modeBal struct {
	id, mode           string
	equity, lastEquity float64
}

var (
	liveBal  = modeBal{liveAcct, live, 1010, 1000}     // day P&L 10.00
	paperBal = modeBal{paperAcct, paper, 10300, 10000} // day P&L 300.00
)

func expectModeBalances(mock pgxmock.PgxPoolIface, bals ...modeBal) {
	rows := mock.NewRows(testdata.BalanceListCols)
	for _, b := range bals {
		rows.AddRow(b.id, 0.0, 0.0, b.equity, b.lastEquity, b.mode)
	}
	mock.ExpectQuery(`FROM portfolio.account_balances`).WithArgs(modeUser).WillReturnRows(rows)
}

// expectModeOffline registers the caller's offline accounts as (account id, stored mode) pairs.
func expectModeOffline(mock pgxmock.PgxPoolIface, accounts ...[2]string) {
	rows := mock.NewRows(testdata.OfflineAccountCols)
	for _, a := range accounts {
		rows.AddRow(a[0], a[1])
	}
	mock.ExpectQuery(testdata.OfflineAccountsSQL).WithArgs(modeUser).WillReturnRows(rows)
}

// modePos adds a broker-valued position row worth value with the given unrealized P&L.
func modePos(rows *pgxmock.Rows, sym, account, mode string, qty, value, unrealized float64) *pgxmock.Rows {
	cost := value - unrealized
	return rows.AddRow(sym, qty, cost/qty, cost, time.Now(), mode, account,
		value/qty, value, unrealized, 0.0, 0.0, 0.0, "", "", 0, nil)
}

// livePos is the live account's 10 AAPL (total P&L 50.00); paperPos the paper account's 5 AAPL (2500.00).
func livePos(rows *pgxmock.Rows) *pgxmock.Rows {
	return modePos(rows, testdata.Aapl, liveAcct, live, 10, 1050, 50)
}

func paperPos(rows *pgxmock.Rows) *pgxmock.Rows {
	return modePos(rows, testdata.Aapl, paperAcct, paper, 5, 5000, 2500)
}

// expectModePositions registers one positions read whose filters, after the user id, are exactly filters.
func expectModePositions(mock pgxmock.PgxPoolIface, rows *pgxmock.Rows, filters ...any) {
	args := append([]any{modeUser}, filters...)
	args = append(args, pgxmock.AnyArg(), pgxmock.AnyArg())
	mock.ExpectQuery(`FROM portfolio.positions`).WithArgs(args...).WillReturnRows(rows)
}

func expectModeStates(mock pgxmock.PgxPoolIface, ids []string, states map[string]repository.OfflineState) {
	rows := mock.NewRows(stateCols)
	for id, st := range states {
		rows.AddRow(id, st.RealizedPnl, st.RealizedCarried, st.FeesSinceSnapshot, st.FeesCarried, []byte("[]"))
	}
	mock.ExpectQuery(`FROM portfolio\.offline_account_realized WHERE user_id=\$1 AND account_id = ANY`).
		WithArgs(modeUser, ids).WillReturnRows(rows)
}

func modeSvc(t *testing.T) (*PortfolioService, pgxmock.PgxPoolIface) {
	t.Helper()
	return acctSvc(t, &stubMarketData{}, 0)
}

func wantModeRequired(t *testing.T, rpc string, resp any, isNil bool, err error) {
	t.Helper()
	if !errors.Is(err, ErrTradingModeRequired) || !strings.Contains(err.Error(), "trading_mode is required") {
		t.Fatalf("%s: err = %v, want one wrapping ErrTradingModeRequired with \"trading_mode is required\"", rpc, err)
	}
	if !isNil {
		t.Fatalf("%s: a rejected read must return no figures, got %v", rpc, resp)
	}
}

func wantMet(t *testing.T, mock pgxmock.PgxPoolIface) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// bothModeFills realizes 100.00 on the live account and 250.00 on the paper account.
func bothModeFills() *testdata.Ledger {
	return &testdata.Ledger{Events: []*ledgerv1.LedgerEvent{
		testdata.FilledEvent(1, "o-l-buy", modeUser, testdata.Msft, liveAcct, live, 10, 100, buy),
		testdata.FilledEvent(2, "o-l-sell", modeUser, testdata.Msft, liveAcct, live, 10, 110, sell),
		testdata.FilledEvent(3, "o-p-buy", modeUser, testdata.Msft, paperAcct, paper, 10, 100, buy),
		testdata.FilledEvent(4, "o-p-sell", modeUser, testdata.Msft, paperAcct, paper, 10, 125, sell),
	}}
}

// @AC-7 @AC-42: a live and a paper account holding the same symbol stay two positions, each with its stored mode.
func TestModeScope_AC7_AC42_SameSymbolStaysTwoPositionsWithTheirModes(t *testing.T) {
	t.Run("listed with no mode: two positions, each with its own mode", func(t *testing.T) {
		svc, mock := modeSvc(t)
		expectModePositions(mock, paperPos(livePos(mock.NewRows(positionCols))))
		resp, err := svc.ListPositions(ctxWithUser(t, modeUser), &portfoliov1.ListPositionsRequest{})
		if err != nil {
			t.Fatalf("ListPositions: %v", err)
		}
		if len(resp.Positions) != 2 {
			t.Fatalf("positions = %d, want 2 (never netted into one)", len(resp.Positions))
		}
		got := map[commonv1.TradingMode]float64{}
		for _, p := range resp.Positions {
			got[p.TradingMode] = p.Qty
		}
		if got[liveMode] != 10 || got[paperMode] != 5 || len(got) != 2 {
			t.Fatalf("qty by mode = %v, want LIVE 10 and PAPER 5", got)
		}
	})
	t.Run("listed with TRADING_MODE_LIVE: exactly one AAPL of quantity 10", func(t *testing.T) {
		svc, mock := modeSvc(t)
		expectModePositions(mock, livePos(mock.NewRows(positionCols)), live)
		resp, err := svc.ListPositions(ctxWithUser(t, modeUser), &portfoliov1.ListPositionsRequest{TradingMode: liveMode})
		if err != nil {
			t.Fatalf("ListPositions: %v", err)
		}
		if len(resp.Positions) != 1 || resp.Positions[0].Symbol != testdata.Aapl || resp.Positions[0].Qty != 10 ||
			resp.Positions[0].TradingMode != liveMode {
			t.Fatalf("positions = %v, want exactly one LIVE AAPL of quantity 10", resp.Positions)
		}
	})
}

// @AC-59: GetPnL with no account and no mode never returns one figure (2550.00) spanning both modes.
func TestModeScope_AC59_GetPnLNeverOneFigureAcrossModes(t *testing.T) {
	svc, mock := modeSvc(t)
	svc.ledger = &testdata.Ledger{}
	expectModePositions(mock, paperPos(livePos(mock.NewRows(positionCols))))
	resp, err := svc.GetPnL(ctxWithUser(t, modeUser), &portfoliov1.GetPnLRequest{})
	wantModeRequired(t, "GetPnL", resp, resp == nil, err)
}

// @AC-60: a read for one mode excludes the other mode's balances.
func TestModeScope_AC60_GetPortfolioForOneModeExcludesOtherBalances(t *testing.T) {
	svc, mock := modeSvc(t)
	expectModePositions(mock, livePos(mock.NewRows(positionCols)), live)
	expectModeBalances(mock, liveBal, paperBal)
	expectModeOffline(mock)
	pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser), &portfoliov1.GetPortfolioRequest{TradingMode: liveMode})
	if err != nil {
		t.Fatalf("GetPortfolio: %v", err)
	}
	approx(t, "day_pnl", pf.DayPnl, 10)
	approx(t, "total_pnl", pf.TotalPnl, 50)
	if pf.TradingMode != liveMode {
		t.Errorf("trading_mode = %v, want TRADING_MODE_LIVE", pf.TradingMode)
	}
	wantMet(t, mock)
}

// @AC-104: a read without a mode is answered when only one mode exists.
func TestModeScope_AC104_NoModeAnsweredWhenOnlyOneModeExists(t *testing.T) {
	svc, mock := modeSvc(t)
	expectModePositions(mock, paperPos(mock.NewRows(positionCols)))
	expectModeBalances(mock, paperBal)
	expectModeOffline(mock)
	pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser), &portfoliov1.GetPortfolioRequest{})
	if err != nil {
		t.Fatalf("GetPortfolio: %v", err)
	}
	approx(t, "total_pnl", pf.TotalPnl, 2500)
	if pf.TradingMode != paperMode {
		t.Errorf("trading_mode = %v, want TRADING_MODE_PAPER (the one mode summed)", pf.TradingMode)
	}
	wantMet(t, mock)
}

// @AC-105 (GetPortfolio): no mode over rows of both modes is rejected; the live account's id answers for it alone.
func TestModeScope_AC105_GetPortfolioNoModeRejectedWhenBothModesExist(t *testing.T) {
	both := func(mock pgxmock.PgxPoolIface) *pgxmock.Rows { return paperPos(livePos(mock.NewRows(positionCols))) }
	none := func(mock pgxmock.PgxPoolIface) *pgxmock.Rows { return mock.NewRows(positionCols) }
	for _, c := range []struct {
		name      string
		positions func(pgxmock.PgxPoolIface) *pgxmock.Rows
		balances  []modeBal
		offline   [][2]string
	}{
		{"positions and balances of both modes", both, []modeBal{liveBal, paperBal}, nil},
		{"balances of both modes, no positions", none, []modeBal{liveBal, paperBal}, nil},
		{"a paper balance and a live offline account", none, []modeBal{paperBal}, [][2]string{{"off-live", live}}},
		{"offline accounts of both modes", none, nil, [][2]string{{"off-live", live}, {"off-paper", paper}}},
		{"a paper balance and a position stored with no mode", func(mock pgxmock.PgxPoolIface) *pgxmock.Rows {
			return modePos(mock.NewRows(positionCols), testdata.Aapl, paperAcct, "", 5, 5000, 2500)
		}, []modeBal{paperBal}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, mock := modeSvc(t)
			expectModePositions(mock, c.positions(mock))
			expectModeBalances(mock, c.balances...)
			expectModeOffline(mock, c.offline...)
			pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser), &portfoliov1.GetPortfolioRequest{})
			wantModeRequired(t, "GetPortfolio", pf, pf == nil, err)
		})
	}
	t.Run("with the live account's id it answers for the live account only", func(t *testing.T) {
		svc, mock := modeSvc(t)
		expectModePositions(mock, livePos(mock.NewRows(positionCols)), liveAcct)
		expectModeBalances(mock, liveBal, paperBal)
		expectModeOffline(mock)
		pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser), &portfoliov1.GetPortfolioRequest{AccountId: proto.String(liveAcct)})
		if err != nil {
			t.Fatalf("GetPortfolio: %v", err)
		}
		approx(t, "day_pnl", pf.DayPnl, 10)
		approx(t, "total_pnl", pf.TotalPnl, 50)
		if pf.TradingMode != liveMode || pf.AccountId != liveAcct {
			t.Errorf("account %q mode %v, want %s TRADING_MODE_LIVE", pf.AccountId, pf.TradingMode, liveAcct)
		}
		wantMet(t, mock)
	})
}

// @AC-105 (GetPnL): no mode over rows of both modes is rejected; the live account's id answers for it alone.
func TestModeScope_AC105_GetPnLNoModeRejectedWhenBothModesExist(t *testing.T) {
	t.Run("fills of both modes, no positions", func(t *testing.T) {
		svc, mock := modeSvc(t)
		svc.ledger = bothModeFills()
		expectModePositions(mock, mock.NewRows(positionCols))
		resp, err := svc.GetPnL(ctxWithUser(t, modeUser), &portfoliov1.GetPnLRequest{})
		wantModeRequired(t, "GetPnL", resp, resp == nil, err)
	})
	t.Run("a live position and paper fills", func(t *testing.T) {
		svc, mock := modeSvc(t)
		svc.ledger = &testdata.Ledger{Events: bothModeFills().Events[2:]}
		expectModePositions(mock, livePos(mock.NewRows(positionCols)))
		resp, err := svc.GetPnL(ctxWithUser(t, modeUser), &portfoliov1.GetPnLRequest{})
		wantModeRequired(t, "GetPnL", resp, resp == nil, err)
	})
	t.Run("with the live account's id it answers for the live account only", func(t *testing.T) {
		svc, mock := modeSvc(t)
		svc.ledger = bothModeFills()
		expectModePositions(mock, livePos(mock.NewRows(positionCols)), liveAcct)
		resp, err := svc.GetPnL(ctxWithUser(t, modeUser), &portfoliov1.GetPnLRequest{AccountId: proto.String(liveAcct)})
		if err != nil {
			t.Fatalf("GetPnL: %v", err)
		}
		approx(t, "realized_pnl", resp.RealizedPnl, 100)
		approx(t, "unrealized_pnl", resp.UnrealizedPnl, 50)
		wantMet(t, mock)
	})
}

// @AC-106: another user's account id still returns an empty success, whatever mode is asked.
func TestModeScope_AC106_OtherUsersAccountRevealsNothing(t *testing.T) {
	svc, mock := modeSvc(t)
	expectModePositions(mock, mock.NewRows(positionCols), live, "acct-other")
	expectModeBalances(mock, liveBal, paperBal)
	expectModeOffline(mock)
	expectModeStates(mock, []string{"acct-other"}, nil)
	pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser),
		&portfoliov1.GetPortfolioRequest{AccountId: proto.String("acct-other"), TradingMode: liveMode})
	if err != nil {
		t.Fatalf("GetPortfolio: %v, want an empty success (no ownership oracle)", err)
	}
	if len(pf.Positions) != 0 || pf.TotalPnl != 0 || pf.DayPnl != 0 || pf.Equity != 0 || pf.TradingMode != noMode {
		t.Errorf("portfolio = %+v, want no positions, total P&L 0.00 and no mode", pf)
	}
	wantMet(t, mock)
}

// @AC-114: a mode that contradicts the stored mode of the caller's own account is rejected.
func TestModeScope_AC114_ModeContradictingAccountRejected(t *testing.T) {
	for _, c := range []struct {
		name     string
		balances []modeBal
		offline  [][2]string
	}{
		{"a paper account with a stored balance", []modeBal{paperBal}, nil},
		{"a paper offline account", nil, [][2]string{{paperAcct, paper}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, mock := modeSvc(t)
			expectModePositions(mock, mock.NewRows(positionCols), live, paperAcct)
			expectModeBalances(mock, c.balances...)
			expectModeOffline(mock, c.offline...)
			pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser),
				&portfoliov1.GetPortfolioRequest{AccountId: proto.String(paperAcct), TradingMode: liveMode})
			if !errors.Is(err, ErrModeContradictsAccount) || pf != nil {
				t.Fatalf("pf = %v, err = %v, want no portfolio and ErrModeContradictsAccount", pf, err)
			}
		})
	}
}

// @AC-22: a live offline account's realized 100.00 and a paper one's 250.00 are never shown as 350.00.
func TestModeScope_AC22_PaperAndLiveRealizedNeverSummed(t *testing.T) {
	offline := [][2]string{{"off-live", live}, {"off-paper", paper}}
	liveState := map[string]repository.OfflineState{"off-live": {RealizedPnl: 100}}
	t.Run("the live account selected: realized reads 100.00", func(t *testing.T) {
		svc, mock := modeSvc(t)
		expectModePositions(mock, mock.NewRows(positionCols), "off-live")
		expectModeBalances(mock)
		expectModeOffline(mock, offline...)
		expectModeStates(mock, []string{"off-live"}, liveState)
		pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser), &portfoliov1.GetPortfolioRequest{AccountId: proto.String("off-live")})
		if err != nil {
			t.Fatalf("GetPortfolio: %v", err)
		}
		approx(t, "realized_pnl", pf.GetRealizedPnl(), 100)
		if pf.TradingMode != liveMode {
			t.Errorf("trading_mode = %v, want TRADING_MODE_LIVE", pf.TradingMode)
		}
		wantMet(t, mock)
	})
	t.Run("live asked for, no account: only the live account's 100.00", func(t *testing.T) {
		svc, mock := modeSvc(t)
		expectModePositions(mock, mock.NewRows(positionCols), live)
		expectModeBalances(mock)
		expectModeOffline(mock, offline...)
		expectModeStates(mock, []string{"off-live"}, liveState)
		pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser), &portfoliov1.GetPortfolioRequest{TradingMode: liveMode})
		if err != nil {
			t.Fatalf("GetPortfolio: %v", err)
		}
		approx(t, "total_pnl", pf.TotalPnl, 100)
		if pf.OfflineStateUnavailable {
			t.Error("offline_state_unavailable = true, want the live account's state read alone")
		}
		wantMet(t, mock)
	})
	t.Run("realized fills: live asked for reads 100.00, never 350.00", func(t *testing.T) {
		svc, mock := modeSvc(t)
		svc.ledger = bothModeFills()
		expectModePositions(mock, mock.NewRows(positionCols), live)
		resp, err := svc.GetPnL(ctxWithUser(t, modeUser), &portfoliov1.GetPnLRequest{TradingMode: liveMode})
		if err != nil {
			t.Fatalf("GetPnL: %v", err)
		}
		approx(t, "realized_pnl", resp.RealizedPnl, 100)
	})
}

// Rows stored with no mode are their own mode: they are answered alone, and reported as no mode.
func TestModeScope_RowsStoredWithNoModeAreAnsweredAlone(t *testing.T) {
	svc, mock := modeSvc(t)
	expectModePositions(mock, modePos(mock.NewRows(positionCols), testdata.Aapl, "acct-old", "", 5, 5000, 2500))
	expectModeBalances(mock, modeBal{"acct-old", "", 10300, 10000})
	expectModeOffline(mock)
	pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser), &portfoliov1.GetPortfolioRequest{})
	if err != nil {
		t.Fatalf("GetPortfolio: %v", err)
	}
	approx(t, "total_pnl", pf.TotalPnl, 2500)
	if pf.TradingMode != noMode {
		t.Errorf("trading_mode = %v, want TRADING_MODE_UNSPECIFIED (never guessed as paper)", pf.TradingMode)
	}
}

// A scope read that fails is an error: the mode check cannot run over rows that were not read.
func TestModeScope_GetPortfolioScopeReadFailureIsAnError(t *testing.T) {
	down := errors.New("db down")
	for _, c := range []struct {
		name   string
		expect func(pgxmock.PgxPoolIface)
	}{
		{"balance listing", func(mock pgxmock.PgxPoolIface) {
			mock.ExpectQuery(`FROM portfolio.account_balances`).WithArgs(modeUser).WillReturnError(down)
		}},
		{"offline-account listing", func(mock pgxmock.PgxPoolIface) {
			expectModeBalances(mock, paperBal)
			mock.ExpectQuery(testdata.OfflineAccountsSQL).WithArgs(modeUser).WillReturnError(down)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, mock := modeSvc(t)
			expectModePositions(mock, paperPos(mock.NewRows(positionCols)))
			c.expect(mock)
			pf, err := svc.GetPortfolio(ctxWithUser(t, modeUser), &portfoliov1.GetPortfolioRequest{})
			if !errors.Is(err, down) || pf != nil {
				t.Fatalf("pf = %v, err = %v, want no portfolio and the read error", pf, err)
			}
		})
	}
}

// ListPortfolios states each account's stored mode, for a broker account and for an offline one.
func TestModeScope_ListPortfoliosCarriesEachAccountsMode(t *testing.T) {
	svc, mock := modeSvc(t)
	expectModeBalances(mock, liveBal)
	expectModeOffline(mock, [2]string{"off-paper", paper})
	mock.ExpectQuery(`FROM portfolio.positions`).WithArgs(liveAcct).WillReturnRows(livePos(mock.NewRows(positionCols)))
	mock.ExpectQuery(`FROM portfolio.positions`).WithArgs("off-paper").WillReturnRows(mock.NewRows(positionCols))
	expectModeStates(mock, []string{"off-paper"}, map[string]repository.OfflineState{"off-paper": {RealizedPnl: 250}})
	resp, err := svc.ListPortfolios(ctxWithUser(t, modeUser), &portfoliov1.ListPortfoliosRequest{})
	if err != nil {
		t.Fatalf("ListPortfolios: %v", err)
	}
	got := map[string]commonv1.TradingMode{}
	for _, pf := range resp.Portfolios {
		got[pf.AccountId] = pf.TradingMode
	}
	if len(got) != 2 || got[liveAcct] != liveMode || got["off-paper"] != paperMode {
		t.Fatalf("mode by account = %v, want %s LIVE and off-paper PAPER", got, liveAcct)
	}
}

// ListPortfolios for one account states the stored mode of the row that proves the caller owns it.
func TestModeScope_ListPortfoliosOneAccountCarriesItsMode(t *testing.T) {
	one := func(t *testing.T, svc *PortfolioService, account string) *portfoliov1.Portfolio {
		t.Helper()
		resp, err := svc.ListPortfolios(ctxWithUser(t, modeUser), &portfoliov1.ListPortfoliosRequest{AccountId: proto.String(account)})
		if err != nil || len(resp.Portfolios) != 1 {
			t.Fatalf("ListPortfolios(%s) = %v, err %v, want one portfolio", account, resp, err)
		}
		return resp.Portfolios[0]
	}
	t.Run("a flat broker account", func(t *testing.T) {
		svc, mock := modeSvc(t)
		expectModeBalances(mock, paperBal, liveBal)
		mock.ExpectQuery(`FROM portfolio.account_balances`).WithArgs(liveAcct).
			WillReturnRows(mock.NewRows(testdata.BalanceCols).AddRow(0.0, 0.0, 1010.0, 1000.0, live))
		mock.ExpectQuery(`FROM portfolio.positions`).WithArgs(liveAcct).WillReturnRows(mock.NewRows(positionCols))
		if pf := one(t, svc, liveAcct); pf.TradingMode != liveMode {
			t.Fatalf("trading_mode = %v, want TRADING_MODE_LIVE", pf.TradingMode)
		}
	})
	t.Run("an offline account", func(t *testing.T) {
		svc, mock := modeSvc(t)
		expectModeBalances(mock, paperBal)
		expectModeOffline(mock, [2]string{"off-live", live})
		mock.ExpectQuery(`FROM portfolio.account_balances`).WithArgs("off-live").WillReturnRows(mock.NewRows(testdata.BalanceCols))
		mock.ExpectQuery(`FROM portfolio.positions`).WithArgs("off-live").WillReturnRows(mock.NewRows(positionCols))
		expectModeStates(mock, []string{"off-live"}, map[string]repository.OfflineState{"off-live": {RealizedPnl: 100}})
		if pf := one(t, svc, "off-live"); pf.TradingMode != liveMode {
			t.Fatalf("trading_mode = %v, want TRADING_MODE_LIVE", pf.TradingMode)
		}
	})
}

func riskSvc(t *testing.T, key string, limit float64) (*PortfolioService, pgxmock.PgxPoolIface, *recordingNotify) {
	t.Helper()
	svc, mock := modeSvc(t)
	notify := &recordingNotify{}
	svc.cfg = config.MustSnapshotWatcher("portfolio", map[string]*configv1.ConfigValue{
		key: {Value: &configv1.ConfigValue_FloatVal{FloatVal: limit}},
	})
	svc.notify = notify
	return svc, mock, notify
}

func expectModeDrawdowns(mock pgxmock.PgxPoolIface, mode string, rows ...[3]any) {
	r := mock.NewRows([]string{"account_id", "equity", "peak_equity"})
	for _, row := range rows {
		r.AddRow(row[0], row[1], row[2])
	}
	mock.ExpectQuery(`FROM portfolio.account_balances`).WithArgs(modeUser, mode).WillReturnRows(r)
}

// @AC-98: the drawdown alert names the account and its mode.
func TestModeScope_AC98_DrawdownAlertNamesAccountAndMode(t *testing.T) {
	svc, mock, notify := riskSvc(t, "risk.max_drawdown_pct", 0.10)
	expectModePositions(mock, mock.NewRows(positionCols), live)
	expectModeDrawdowns(mock, live, [3]any{liveAcct, 8500.0, 10000.0})

	svc.checkRiskLimits(ctxWithUser(t, modeUser), modeUser, liveMode)

	want := []string{"drawdown limit breach: account acct-live-1 (live) at 15.0% (peak 10000.00, current 8500.00)"}
	if !sameSet(notify.bodies, want) {
		t.Fatalf("alerts = %q, want exactly %q", notify.bodies, want)
	}
}

// @AC-99: the concentration alert names the mode and the accounts holding the symbol; paper never joins live.
func TestModeScope_AC99_ConcentrationAlertNamesModeAndAccounts(t *testing.T) {
	liveBook := func(rows *pgxmock.Rows) *pgxmock.Rows {
		rows = modePos(rows, testdata.Aapl, liveAcct, live, 6, 600, 0)
		rows = modePos(rows, testdata.Msft, liveAcct, live, 2, 200, 0)
		return modePos(rows, "TSLA", liveAcct, live, 2, 200, 0)
	}
	liveAlert := "concentration limit breach: AAPL at 60.0% of live holdings (accounts: acct-live-1)"
	t.Run("the risk check for live reads live positions only", func(t *testing.T) {
		svc, mock, notify := riskSvc(t, "risk.concentration_limit_pct", 0.25)
		expectModePositions(mock, liveBook(mock.NewRows(positionCols)), live)
		expectModeDrawdowns(mock, live)

		svc.checkRiskLimits(ctxWithUser(t, modeUser), modeUser, liveMode)

		if want := []string{liveAlert}; !sameSet(notify.bodies, want) {
			t.Fatalf("alerts = %q, want exactly %q", notify.bodies, want)
		}
		wantMet(t, mock)
	})
	t.Run("rows of both modes are never one denominator", func(t *testing.T) {
		svc, mock, notify := riskSvc(t, "risk.concentration_limit_pct", 0.25)
		rows := modePos(liveBook(mock.NewRows(positionCols)), testdata.Aapl, paperAcct, paper, 1000, 100000, 0)
		expectModePositions(mock, rows, live)
		expectModeDrawdowns(mock, live)

		svc.checkRiskLimits(ctxWithUser(t, modeUser), modeUser, liveMode)

		want := []string{liveAlert, "concentration limit breach: AAPL at 100.0% of paper holdings (accounts: acct-paper-1)"}
		if !sameSet(notify.bodies, want) {
			t.Fatalf("alerts = %q, want exactly %q", notify.bodies, want)
		}
	})
	t.Run("two accounts of one mode holding the symbol are both named, in order", func(t *testing.T) {
		svc, mock, notify := riskSvc(t, "risk.concentration_limit_pct", 0.25)
		rows := modePos(mock.NewRows(positionCols), testdata.Aapl, "acct-live-2", live, 3, 300, 0)
		rows = modePos(rows, testdata.Aapl, liveAcct, live, 3, 300, 0)
		rows = modePos(rows, testdata.Msft, liveAcct, live, 2, 200, 0)
		rows = modePos(rows, "TSLA", liveAcct, live, 2, 200, 0)
		expectModePositions(mock, rows, live)
		expectModeDrawdowns(mock, live)

		svc.checkRiskLimits(ctxWithUser(t, modeUser), modeUser, liveMode)

		want := []string{"concentration limit breach: AAPL at 60.0% of live holdings (accounts: acct-live-1, acct-live-2)"}
		if !sameSet(notify.bodies, want) {
			t.Fatalf("alerts = %q, want exactly %q", notify.bodies, want)
		}
	})
}

// D-22: positions now carry a mode, and risk enrichment still makes no stop lookup.
func TestModeScope_D22_EnrichRiskMakesNoStopLookup(t *testing.T) {
	svc, _ := modeSvc(t)
	svc.stops = newStopStore()
	svc.stops.set(stopKey{user: modeUser, symbol: testdata.Aapl, mode: paperMode}, 90)
	p := &portfoliov1.Position{Symbol: testdata.Aapl, Qty: 10, CurrentPrice: 100, TradingMode: paperMode, AccountId: paperAcct}

	svc.enrichRisk(ctxWithUser(t, modeUser), []*portfoliov1.Position{p})

	if p.StopPrice != 0 {
		t.Fatalf("StopPrice = %v, want 0: the stop store is keyed without the account and must stay off", p.StopPrice)
	}
}
