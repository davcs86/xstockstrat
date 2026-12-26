package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/testdata"
)

// TestGetOrder_ExercisesIntentLateralJoin is the red-before-green regression guard for the
// intentLateralJoinOn ambiguous-column fix (trading_repo.go:87): the ExpectQuery regex requires
// the literal substring "intent_updated_at" — before the Step 1 rename, GetOrder's emitted SQL
// text still reads bare "updated_at" and this test fails red (pgxmock: "call to QueryRow was not
// expected"); after the rename, it matches green.
func TestGetOrder_ExercisesIntentLateralJoin(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	updatedAt := time.Now().Truncate(time.Second)
	rows := pgxmock.NewRows(testdata.OrderRowColumns).AddRow(testdata.NewOrderRow("order-1", updatedAt, 2)...)

	mock.ExpectQuery(`(?s)filled_at, fees, li\.state.*LEFT JOIN LATERAL.*intent_updated_at.*WHERE order_id = \$1`).
		WithArgs("order-1").
		WillReturnRows(rows)

	o, err := repo.GetOrder(context.Background(), "order-1")
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if !o.UpdatedAt.AsTime().Equal(updatedAt) {
		t.Errorf("UpdatedAt = %v, want %v (trading.orders' own value, unaffected by the intent_updated_at rename)", o.UpdatedAt.AsTime(), updatedAt)
	}
	if int16(o.IntentState) != 2 {
		t.Errorf("IntentState = %v, want 2", o.IntentState)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// TestListOrders_ExercisesIntentLateralJoinWithMultipleFilters is defensive coverage (beyond
// this bug's literal scope, per design.md) for the positional $N filter builder fails.md already
// flagged once in this function (2026-08-06: a missing i++ went unnoticed until a later feature
// extended it) — asserting two simultaneous optional filters land on distinct, correctly-ordered
// placeholders catches a future arg-index-skip regression the same way the historical bug would
// have been caught.
func TestListOrders_ExercisesIntentLateralJoinWithMultipleFilters(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	updatedAt := time.Now().Truncate(time.Second)
	rows := pgxmock.NewRows(testdata.OrderRowColumns).AddRow(testdata.NewOrderRow("order-2", updatedAt, 1)...)

	mock.ExpectQuery(`(?s)filled_at, fees, li\.state.*LEFT JOIN LATERAL.*intent_updated_at.*AND user_id = \$1.*AND status = \$2`).
		WithArgs("user-1", "new").
		WillReturnRows(rows)

	orders, err := repo.ListOrders(
		context.Background(),
		"user-1",
		tradingv1.OrderStatus_ORDER_STATUS_NEW,
		commonv1.TradingMode_TRADING_MODE_UNSPECIFIED,
		"", "", tradingv1.OrderSide_ORDER_SIDE_UNSPECIFIED, tradingv1.OrderType_ORDER_TYPE_UNSPECIFIED,
		"", nil,
	)
	if err != nil {
		t.Fatalf("ListOrders: %v", err)
	}
	if len(orders) != 1 {
		t.Fatalf("len(orders) = %d, want 1", len(orders))
	}
	if !orders[0].UpdatedAt.AsTime().Equal(updatedAt) {
		t.Errorf("UpdatedAt = %v, want %v", orders[0].UpdatedAt.AsTime(), updatedAt)
	}
	if int16(orders[0].IntentState) != 1 {
		t.Errorf("IntentState = %v, want 1", orders[0].IntentState)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// TestKnownBrokerOrderIDs_ReturnsPersistedSubset proves the reconciliation DB-grounding query:
// only the account's persisted broker_order_ids come back, scoped by account_id + = ANY($2), so
// the reconciliation poller can tell a platform-placed terminal order (present here, absent from
// the in-memory map) from a genuinely foreign one.
func TestKnownBrokerOrderIDs_ReturnsPersistedSubset(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	// The account knows bo-1 but not bo-2 (bo-2 is genuinely foreign).
	rows := pgxmock.NewRows([]string{"broker_order_id"}).AddRow("bo-1")

	mock.ExpectQuery(`(?s)SELECT broker_order_id.*FROM trading\.orders.*WHERE account_id = \$1.*broker_order_id = ANY\(\$2\)`).
		WithArgs("acct-1", []string{"bo-1", "bo-2"}).
		WillReturnRows(rows)

	known, err := repo.KnownBrokerOrderIDs(context.Background(), "acct-1", []string{"bo-1", "bo-2"})
	if err != nil {
		t.Fatalf("KnownBrokerOrderIDs: %v", err)
	}
	if !known["bo-1"] {
		t.Error("bo-1 should be reported as known")
	}
	if known["bo-2"] {
		t.Error("bo-2 must NOT be reported as known (genuinely foreign)")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// TestKnownBrokerOrderIDs_IncludesBracketLegs proves stop / take-profit leg ids persisted only in
// trading.order_brackets count as known, so a live leg is never classified unknown_broker_order.
func TestKnownBrokerOrderIDs_IncludesBracketLegs(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	rows := pgxmock.NewRows([]string{"broker_order_id"}).AddRow("leg-stop").AddRow("leg-tp")

	mock.ExpectQuery(`(?s)FROM trading\.orders.*WHERE account_id = \$1.*broker_order_id = ANY\(\$2\).*UNION.*stop_leg_order_id.*FROM trading\.order_brackets.*WHERE account_id = \$1.*stop_leg_order_id = ANY\(\$2\).*take_profit_leg_order_id.*FROM trading\.order_brackets.*WHERE account_id = \$1.*take_profit_leg_order_id = ANY\(\$2\)`).
		WithArgs("acct-1", []string{"leg-stop", "leg-tp", "foreign"}).
		WillReturnRows(rows)

	known, err := repo.KnownBrokerOrderIDs(context.Background(), "acct-1", []string{"leg-stop", "leg-tp", "foreign"})
	if err != nil {
		t.Fatalf("KnownBrokerOrderIDs: %v", err)
	}
	if !known["leg-stop"] || !known["leg-tp"] {
		t.Errorf("bracket legs must be known, got %v", known)
	}
	if known["foreign"] {
		t.Error("foreign must NOT be reported as known")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// TestKnownBrokerOrderIDs_IncludesTrackedLegAfterResize: a leg id a resize blanked from
// trading.order_brackets is still known through its trading.bracket_legs row (tombstones included).
func TestKnownBrokerOrderIDs_IncludesTrackedLegAfterResize(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	rows := pgxmock.NewRows([]string{"broker_order_id"}).AddRow("leg-old")

	mock.ExpectQuery(`(?s)take_profit_leg_order_id = ANY\(\$2\)\s+UNION\s+SELECT leg_order_id\s+FROM trading\.bracket_legs\s+WHERE account_id = \$1\s+AND leg_order_id = ANY\(\$2\)\s*$`).
		WithArgs("acct-1", []string{"leg-old", "foreign"}).
		WillReturnRows(rows)

	known, err := repo.KnownBrokerOrderIDs(context.Background(), "acct-1", []string{"leg-old", "foreign"})
	if err != nil {
		t.Fatalf("KnownBrokerOrderIDs: %v", err)
	}
	if !known["leg-old"] || known["foreign"] {
		t.Errorf("known = %v, want only leg-old", known)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// TestKnownBrokerOrderIDs_EmptyInputShortCircuits proves no query is issued for an empty ID set —
// the common case (no unmatched broker orders this tick) must not touch the DB.
func TestKnownBrokerOrderIDs_EmptyInputShortCircuits(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	known, err := repo.KnownBrokerOrderIDs(context.Background(), "acct-1", nil)
	if err != nil {
		t.Fatalf("KnownBrokerOrderIDs: %v", err)
	}
	if len(known) != 0 {
		t.Errorf("known = %v, want empty", known)
	}
	// No ExpectQuery registered → ExpectationsWereMet passes only if no query ran.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations (a query was issued for empty input): %v", err)
	}
}

// TestNetFilledQtyBySymbol_SumsSignedAndDedups proves the feature-206 position-side grounding query:
// BUY adds, SELL subtracts, deduped to the latest row per order_id (DISTINCT ON) so a multi-row
// order is never double-counted, scoped by account_id + symbol = ANY($2).
func TestNetFilledQtyBySymbol_SumsSignedAndDedups(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	rows := pgxmock.NewRows([]string{"symbol", "net"}).AddRow("AMAT", 10.0).AddRow("MSFT", -5.0)

	mock.ExpectQuery(`(?s)SELECT symbol, SUM\(CASE WHEN side = 'sell' THEN -filled_qty ELSE filled_qty END\).*DISTINCT ON \(order_id\).*FROM trading\.orders.*WHERE account_id = \$1.*symbol = ANY\(\$2\).*ORDER BY order_id, created_at DESC.*GROUP BY symbol`).
		WithArgs("acct-1", []string{"AMAT", "MSFT"}).
		WillReturnRows(rows)

	net, err := repo.NetFilledQtyBySymbol(context.Background(), "acct-1", []string{"AMAT", "MSFT"})
	if err != nil {
		t.Fatalf("NetFilledQtyBySymbol: %v", err)
	}
	if net["AMAT"] != 10.0 {
		t.Errorf("AMAT net = %v, want 10", net["AMAT"])
	}
	if net["MSFT"] != -5.0 {
		t.Errorf("MSFT net = %v, want -5 (net short)", net["MSFT"])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// TestNetFilledQtyBySymbol_AddsBracketLegsObservedQty: tracked legs are UNION ALLed under the same
// sign CASE as orders, summed from observed_filled_qty (not the emit cursor), with no status filter
// so a zero-quantity tombstone leaves the orders total unchanged.
func TestNetFilledQtyBySymbol_AddsBracketLegsObservedQty(t *testing.T) {
	var gotSQL string
	captureSQL := pgxmock.QueryMatcherFunc(func(expectedSQL, actualSQL string) error {
		gotSQL = actualSQL
		return pgxmock.QueryMatcherRegexp.Match(expectedSQL, actualSQL)
	})
	mock, err := pgxmock.NewPool(pgxmock.QueryMatcherOption(captureSQL))
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	// Buy 10 on an order, a sell leg observed at 4 and a tombstone at 0: the server returns 6.
	rows := pgxmock.NewRows([]string{"symbol", "net"}).AddRow("AAPL", 6.0)

	mock.ExpectQuery(`(?s)SELECT symbol, SUM\(CASE WHEN side = 'sell' THEN -filled_qty ELSE filled_qty END\)\s+FROM \(.*DISTINCT ON \(order_id\).*FROM trading\.orders.*ORDER BY order_id, created_at DESC.*UNION ALL\s+SELECT symbol, side, observed_filled_qty\s+FROM trading\.bracket_legs\s+WHERE account_id = \$1\s+AND symbol = ANY\(\$2\)\s+\) fills\s+GROUP BY symbol`).
		WithArgs("acct-1", []string{"AAPL"}).
		WillReturnRows(rows)

	net, err := repo.NetFilledQtyBySymbol(context.Background(), "acct-1", []string{"AAPL"})
	if err != nil {
		t.Fatalf("NetFilledQtyBySymbol: %v", err)
	}
	if net["AAPL"] != 6.0 {
		t.Errorf("AAPL net = %v, want 6", net["AAPL"])
	}
	_, legBranch, found := strings.Cut(gotSQL, "UNION ALL")
	if !found || strings.Contains(legBranch, "status") {
		t.Errorf("leg branch must exist and carry no status filter, got %q", legBranch)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// TestNetFilledQtyBySymbol_EmptyInputShortCircuits proves no query is issued when no symbols diverge —
// the common case (projection agrees with the broker) must not touch the DB.
func TestNetFilledQtyBySymbol_EmptyInputShortCircuits(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	net, err := repo.NetFilledQtyBySymbol(context.Background(), "acct-1", nil)
	if err != nil {
		t.Fatalf("NetFilledQtyBySymbol: %v", err)
	}
	if len(net) != 0 {
		t.Errorf("net = %v, want empty", net)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations (a query was issued for empty input): %v", err)
	}
}

// TestListSubmittedOrders_ExercisesIntentLateralJoin covers the third caller of
// intentLateralJoinOn — no filter args, but the same LATERAL-join ambiguity risk.
func TestListSubmittedOrders_ExercisesIntentLateralJoin(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	updatedAt := time.Now().Truncate(time.Second)
	rows := pgxmock.NewRows(testdata.OrderRowColumns).AddRow(testdata.NewOrderRow("order-3", updatedAt, 2)...)

	mock.ExpectQuery(`(?s)filled_at, fees, li\.state.*LEFT JOIN LATERAL.*intent_updated_at.*status IN \('new', 'partially_filled'\)`).
		WithArgs(pgxmock.AnyArg()).WillReturnRows(rows)

	orders, err := repo.ListSubmittedOrders(context.Background())
	if err != nil {
		t.Fatalf("ListSubmittedOrders: %v", err)
	}
	if len(orders) != 1 {
		t.Fatalf("len(orders) = %d, want 1", len(orders))
	}
	if !orders[0].UpdatedAt.AsTime().Equal(updatedAt) {
		t.Errorf("UpdatedAt = %v, want %v", orders[0].UpdatedAt.AsTime(), updatedAt)
	}
	if int16(orders[0].IntentState) != 2 {
		t.Errorf("IntentState = %v, want 2", orders[0].IntentState)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

// upsertArgs matches UpsertOrder's 23 positional args, pinning only the trailing fees arg.
func upsertArgs(fees any) []any {
	args := make([]any, 22)
	for i := range args {
		args[i] = pgxmock.AnyArg()
	}
	return append(args, fees)
}

// TestUpsertOrder_PersistsFeesPresence covers the AC-18 repo half: nil fees persist as SQL NULL and an
// explicit 0 persists as 0 (nullableFloat would have collapsed 0 to NULL).
func TestUpsertOrder_PersistsFeesPresence(t *testing.T) {
	cases := []struct {
		name string
		fees *float64
		want any
	}{
		{"unset (typed nil → SQL NULL)", nil, (*float64)(nil)},
		{"explicit zero", proto.Float64(0), proto.Float64(0)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatalf("pgxmock.NewPool: %v", err)
			}
			defer mock.Close()

			repo := &TradingRepo{db: mock}
			mock.ExpectExec(`(?s)filled_at, fees\s*\).*\$22, \$23.*fees\s+= EXCLUDED\.fees`).
				WithArgs(upsertArgs(tc.want)...).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))

			err = repo.UpsertOrder(context.Background(), &tradingv1.Order{OrderId: "ord-f", Fees: tc.fees})
			if err != nil {
				t.Fatalf("UpsertOrder: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet expectations: %v", err)
			}
		})
	}
}

// TestUpsertOrder_RequiresApprovalFromStatus_F321_AC3 pins the requires_approval bind ($17) to the
// insert-time status and the DO UPDATE SET list that keeps it out of the conflict update.
func TestUpsertOrder_RequiresApprovalFromStatus_F321_AC3(t *testing.T) {
	const fullUpdateSet = `(?s)ON CONFLICT \(order_id, created_at\) DO UPDATE SET\s+` +
		`broker_order_id\s+= EXCLUDED\.broker_order_id,\s+status\s+= EXCLUDED\.status,\s+` +
		`filled_qty\s+= EXCLUDED\.filled_qty,\s+filled_avg_price\s+= EXCLUDED\.filled_avg_price,\s+` +
		`updated_at\s+= EXCLUDED\.updated_at,\s+account_id\s+= EXCLUDED\.account_id,\s+` +
		`broker_type\s+= EXCLUDED\.broker_type,\s+filled_at\s+= EXCLUDED\.filled_at,\s+` +
		`fees\s+= EXCLUDED\.fees,\s+qty\s+= EXCLUDED\.qty,\s+limit_price\s+= EXCLUDED\.limit_price,\s+` +
		`stop_price\s+= EXCLUDED\.stop_price,\s+time_in_force\s+= EXCLUDED\.time_in_force\s*$`
	cases := []struct {
		status tradingv1.OrderStatus
		want   bool
		sql    string
	}{
		{tradingv1.OrderStatus_ORDER_STATUS_PENDING_APPROVAL, true, fullUpdateSet},
		{tradingv1.OrderStatus_ORDER_STATUS_NEW, false, `INSERT INTO trading\.orders`},
		{tradingv1.OrderStatus_ORDER_STATUS_FILLED, false, `INSERT INTO trading\.orders`},
	}
	for _, tc := range cases {
		t.Run(tc.status.String(), func(t *testing.T) {
			mock, err := pgxmock.NewPool()
			if err != nil {
				t.Fatalf("pgxmock.NewPool: %v", err)
			}
			defer mock.Close()

			args := make([]any, 23)
			for i := range args {
				args[i] = pgxmock.AnyArg()
			}
			args[16] = tc.want // $17 requires_approval
			repo := &TradingRepo{db: mock}
			mock.ExpectExec(tc.sql).WithArgs(args...).WillReturnResult(pgxmock.NewResult("INSERT", 1))

			if err := repo.UpsertOrder(context.Background(), &tradingv1.Order{OrderId: "ord-a", Status: tc.status}); err != nil {
				t.Fatalf("UpsertOrder: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unmet expectations: %v", err)
			}
		})
	}
}

// TestScanOrder_FeesNullVsZero is the AC-18 broker-unset vs offline-set split on read-back.
func TestScanOrder_FeesNullVsZero(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	updatedAt := time.Now().Truncate(time.Second)
	feesIdx := -1
	for i, c := range testdata.OrderRowColumns {
		if c == "fees" {
			feesIdx = i
		}
	}
	if feesIdx < 0 {
		t.Fatalf("OrderRowColumns has no fees column; scanOrder cannot read fees")
	}
	withFees := testdata.NewOrderRow("order-fees", updatedAt, 2)
	withFees[feesIdx] = proto.Float64(1.5)
	rows := pgxmock.NewRows(testdata.OrderRowColumns).
		AddRow(testdata.NewOrderRow("order-null", updatedAt, 2)...).
		AddRow(withFees...)

	mock.ExpectQuery(`(?s)filled_at, fees, li\.state.*FROM trading\.orders`).
		WithArgs(pgxmock.AnyArg()).WillReturnRows(rows)

	orders, err := repo.ListSubmittedOrders(context.Background())
	if err != nil {
		t.Fatalf("ListSubmittedOrders: %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("len(orders) = %d, want 2", len(orders))
	}
	if orders[0].Fees != nil {
		t.Errorf("NULL fees read back as %v, want unset", *orders[0].Fees)
	}
	if orders[1].Fees == nil || *orders[1].Fees != 1.5 {
		t.Errorf("fees = %v, want 1.5", orders[1].Fees)
	}
}

// TestListConfirmedOfflineOrdersByAccount_DistinctOnBeforeFilter pins R5: the latest row per order_id
// is chosen before the status filter, so an un-confirmed newer row hides an older FILLED one.
// SQL-shape proof only — pgxmock cannot execute DISTINCT ON.
func TestListConfirmedOfflineOrdersByAccount_DistinctOnBeforeFilter(t *testing.T) {
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	defer mock.Close()

	repo := &TradingRepo{db: mock}
	rows := pgxmock.NewRows(testdata.OrderRowColumns).
		AddRow(testdata.NewOrderRow("order-c", time.Now().Truncate(time.Second), 2)...)

	mock.ExpectQuery(`(?s)DISTINCT ON \(order_id\).*WHERE account_id\s*=\s*\$1.*ORDER BY order_id, created_at DESC\s*\) o.*WHERE order_id = o\.order_id.*o\.status IN \('partially_filled', ?'filled'\).*ORDER BY o\.filled_at ASC NULLS LAST`).
		WithArgs("acct-1").
		WillReturnRows(rows)

	orders, err := repo.ListConfirmedOfflineOrdersByAccount(context.Background(), "acct-1")
	if err != nil {
		t.Fatalf("ListConfirmedOfflineOrdersByAccount: %v", err)
	}
	if len(orders) != 1 {
		t.Fatalf("len(orders) = %d, want 1", len(orders))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}
