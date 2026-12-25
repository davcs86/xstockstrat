// Package rules decides SetConfig and GetSecret requests and describes keys. It does no I/O: every rule
// here is pinned against decisions recorded from the Node service.
package rules

// Bounds is an inclusive range.
type Bounds struct{ Min, Max float64 }

// ScalarBounds is enforced on writes only, keyed "<namespace>.<key>". Keep one row per line in this
// form: agent tests parse this file to check deadlines against the ceilings.
var ScalarBounds = map[string]Bounds{
	"analysis.scoring.signal_decay_half_life_hours": {Min: 0, Max: 8760},
	// Below the 86400 s daily-bar cadence: a stale verdict must never outlive a new bar. 0 = always stale.
	"analysis.readiness.stale_after_seconds":             {Min: 0, Max: 86399},
	"analysis.readiness_materializer.refresh_hour_utc":   {Min: 0, Max: 23},
	"analysis.readiness_materializer.valid_window_hours": {Min: 1, Max: 168},
	// Ceiling = marketdata's PgBouncer pool size; above it bar reads exhaust TimescaleDB locks. Readers clamp
	// 0 to their default, so the floor is 1.
	"analysis.readiness_materializer.max_concurrent_bars_fetches": {Min: 1, Max: 5},
	"analysis.opportunity.refresh_hour_utc":                       {Min: 0, Max: 23},
	// Same ceiling as the materializer's key above.
	"analysis.opportunity.max_concurrent_bars_fetches":       {Min: 1, Max: 5},
	"analysis.opportunity.signal_rank_weight":                {Min: 0, Max: 1},
	"analysis.opportunity.max_universe_size":                 {Min: 1, Max: 1000},
	"analysis.opportunity.max_live_strategies_per_symbol":    {Min: 1, Max: 50},
	"analysis.opportunity.max_live_only_symbols_per_compute": {Min: 1, Max: 500},
	"analysis.opportunity.live_only_cycle_max_days":          {Min: 1, Max: 30},
	"analysis.opportunity.max_live_held_symbols_per_compute": {Min: 1, Max: 500},
	"analysis.opportunity.max_concurrent_candidates":         {Min: 1, Max: 50},
	"analysis.opportunity.valid_window_hours":                {Min: 1, Max: 168},
	// These two keep an opportunity read under the BFF's 30 s deadline; live_enrich_timeout_ms must also stay
	// above the marketdata price batch (crosskey.go).
	"analysis.opportunity.read_db_budget_ms":      {Min: 1000, Max: 20000},
	"analysis.opportunity.live_enrich_timeout_ms": {Min: 500, Max: 4000},
	// Interval plus cycle time must stay under the 1800 s window of the xstk-analysis-no-scoring alert.
	"analysis.engine.max_strategies_per_cycle": {Min: 1, Max: 1000},
	"analysis.engine.eval_interval_seconds":    {Min: 30, Max: 600},
	"marketdata.price.batch_timeout_ms":        {Min: 500, Max: 2500},
	// Auth (10 s) + policy read (3 s) + this must stay <= 57 s, 3 s under the MCP client's timeout.
	"agent.opportunities.read_timeout_seconds": {Min: 30, Max: 44},
	// Auth (10 s) + source lookup (10 s) + this must stay <= 57 s.
	"agent.extract.call_budget_seconds":     {Min: 5, Max: 35},
	"portfolio.marketdata.quote_timeout_ms": {Min: 500, Max: 8000},
	// Ceiling 720 h stays below the 31-day floor of marketdata.retention.quotes_days.
	"marketdata.quotes.latest_lookback_hours": {Min: 24, Max: 720},
	"marketdata.quotes.batch_timeout_ms":      {Min: 500, Max: 5000},
	"marketdata.retention.quotes_days":        {Min: 31, Max: 3650},
	// Ceiling = the quotes.batch_timeout_ms default, so a mark never extends the cold path.
	"marketdata.quotes.mark_timeout_ms": {Min: 100, Max: 2500},
	// 120 h covers Friday's daily bar on a holiday Monday evening.
	"marketdata.quotes.mark_close_max_age_hours": {Min: 120, Max: 720},
	// 0 is the kill switch; 24 h bounds how long a false hold freezes a symbol's daily bar.
	"marketdata.stream.bar_ingest_backoff_ms": {Min: 0, Max: 86400000},
	// 0 is the kill switch; 6 h bounds how long a new symbol waits for its first live fetch.
	"marketdata.bars.miss_backoff_ms":               {Min: 0, Max: 21600000},
	"portfolio.marketdata.last_close_lookback_days": {Min: 5, Max: 60},
	// Mirrors the portfolio reader's clamp.
	"portfolio.watchlist.signal_prune_interval_seconds": {Min: 60, Max: 86400},
	// 24 h stays below marketdata's 48 h minIngestLookback.
	"marketdata.assets.refresh_interval_hours": {Min: 1, Max: 24},
	// Mirrors the marketdata reader's clamp.
	"marketdata.assets.delisting_confirmation_trading_days": {Min: 1, Max: 30},
	// Must stay cheap relative to the 4000 ms portfolio quote deadline.
	"portfolio.marketdata.servability_timeout_ms": {Min: 500, Max: 4000},
	// Ceiling = GetSymbolServability's request bound; a larger list would fail open.
	"portfolio.watchlist.max_symbols_per_list": {Min: 1, Max: 1000},
	// The agent derives its test_formula deadline from timeout + grace; these ceilings cap it at 45 s.
	"indicators.sandbox.timeout_ms":        {Min: 100, Max: 33000},
	"indicators.sandbox.startup_grace_ms":  {Min: 1000, Max: 10000},
	"analysis.compute.max_worker_threads":  {Min: 1, Max: 16},
	"analysis.pipeline.worker_concurrency": {Min: 1, Max: 16},
	"analysis.pipeline.poll_interval_ms":   {Min: 200, Max: 5000},
	// 45 s lets a holder survive two failed renewals at the fixed 7.5 s heartbeat.
	"analysis.pipeline.lease_seconds":            {Min: 45, Max: 600},
	"analysis.pipeline.max_attempts":             {Min: 2, Max: 20},
	"analysis.pipeline.retention_days":           {Min: 1, Max: 90},
	"analysis.pipeline.data_stage_delay_minutes": {Min: 5, Max: 360},
	// Floor = the 200-bar drawn window; the ceiling is the signed ohlcv lock budget
	// (docs/runbooks/ohlcv-lock-budget-tuning.md).
	"ui.chart.indicator_history_bars": {Min: 200, Max: 1000},
}

// BoundsFor looks a namespace-relative key up.
func BoundsFor(namespace, key string) (Bounds, bool) {
	b, ok := ScalarBounds[namespace+"."+key]
	return b, ok
}
