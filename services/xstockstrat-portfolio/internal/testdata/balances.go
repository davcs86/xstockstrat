package testdata

// Feature 390: the row shapes of the reads that return the stored trading_mode.

// OfflineAccountsSQL matches only the ListOfflineAccountIdsByUser query.
const OfflineAccountsSQL = `SELECT account_id, trading_mode FROM portfolio.offline_account_realized`

var (
	// BalanceListCols is the ListAccountBalancesByUser column order.
	BalanceListCols = []string{"account_id", "cash", "buying_power", "equity", "last_equity", "trading_mode"}
	// BalanceCols is the GetAccountBalance column order.
	BalanceCols = []string{"cash", "buying_power", "equity", "last_equity", "trading_mode"}
	// OfflineAccountCols is the ListOfflineAccountIdsByUser column order.
	OfflineAccountCols = []string{"account_id", "trading_mode"}
)
