"""
AnalysisServicer — strategy backtesting and scoring.

RunBacktest implements a real SMA crossover engine that:
  1. Fetches OHLCV bars from xstockstrat-marketdata
  2. Computes SMA indicators via xstockstrat-indicators
  3. Optionally fetches newsletter signals from xstockstrat-ingest for signal-weighted strategies
  4. Simulates trades bar-by-bar and computes performance metrics

ScoreStrategy grades backtests using Sharpe ratio, max drawdown, and win rate.
"""

import asyncio
import base64
import bisect
import functools
import hashlib
import json
import logging
import math
import random
import time
import uuid
from collections.abc import Mapping
from dataclasses import dataclass, field
from datetime import UTC, date, datetime, timedelta
from typing import NamedTuple

import asyncpg
import grpc
import numpy as np
from gen.analysis.v1 import analysis_pb2, analysis_pb2_grpc
from gen.common.v1 import common_pb2
from gen.indicators.v1 import indicators_pb2, indicators_pb2_grpc
from gen.ingest.v1 import ingest_pb2, ingest_pb2_grpc
from gen.ledger.v1 import ledger_pb2, ledger_pb2_grpc
from gen.marketdata.v1 import marketdata_pb2, marketdata_pb2_grpc
from gen.notify.v1 import notify_pb2_grpc
from gen.portfolio.v1 import portfolio_pb2, portfolio_pb2_grpc
from gen.trading.v1 import trading_pb2, trading_pb2_grpc
from google.protobuf import json_format
from google.protobuf.timestamp_pb2 import Timestamp

from app import telemetry
from app.admin_audit import audit_admin_read
from app.config.live_limits import ResizableLimiter
from app.config.watcher import ConfigWatcher, float_positive, int_positive, str_nonempty
from app.engine.durable_schedule import DurableSchedule, seconds_until_hour_utc
from app.engine.legacy_opportunity_port import Observation
from app.identity import SYSTEM_IDENTITY, owner_metadata
from app.repositories.backtest_details import BacktestDetailsRepository
from app.repositories.backtest_run_symbols import BacktestRunSymbolsRepository
from app.repositories.backtest_runs import BacktestRunsRepository
from app.repositories.opportunities import (
    _PROVENANCE_STRUCTURAL_MARKERS,
    EVALUATION_FAILED_PROVENANCE,
    OpportunitiesRepository,
)
from app.repositories.opportunity_actions import OpportunityActionsRepository
from app.repositories.opportunity_compute_state import OpportunityComputeStateRepository
from app.repositories.order_snapshots import OrderSnapshotsRepository
from app.repositories.pnl_pattern_samples import PnLPatternSamplesRepository
from app.repositories.pnl_positions import PnLPositionsRepository
from app.repositories.read_budget import budgeted_read, is_transient_db_error
from app.repositories.readiness_cache import ReadinessCacheRepository
from app.repositories.strategies import StrategiesRepository
from app.repositories.strategy_eval_results import StrategyEvalResultsRepository
from app.repositories.strategy_scores import StrategyScoresRepository
from app.repositories.strategy_templates import StrategyTemplatesRepository
from app.repositories.template_intents import TemplateIntentsRepository
from app.services import scoring, sector_params, warmup
from app.services.compute_pool import ComputePool
from app.services.cooldown import effective_cooldown_days, is_cooldown_active
from app.services.evaluator import (
    _FUNDAMENTAL_METRICS,
    UNREADABLE_FORMULA_CODES,
    FormulaExecutionError,
    FundamentalPeriod,
    StrategyEvaluator,
    _bar_date,
    _empty_readiness,
    _is_transient_formula_error,
    _validate_definition,
    align_indicator_points,
    referenced_refs,
)
from app.services.fundamentals_guard import (
    Availability,
    _definition_has_fundamental,
    _definition_wants_fundamentals_formula,
    assess,
    epoch_eval_dates,
)
from app.services.isolation import isolated, log_isolation_tally
from app.services.readiness import (
    compute_readiness_row,
    is_readiness_row_fresh,
    readiness_valid_until,
    unavailable_readiness_row,
)
from app.services.screener import ScreenerEngine
from app.supervision import retry_until_ok, run_supervised

# Back-compat alias: existing imports of _compute_signal_score from this module must stay valid.
_compute_signal_score = scoring.compute_signal_score

log = logging.getLogger(__name__)


@dataclass(frozen=True)
class BarIntent:
    """Feature 150: per-in-window-bar SIGNAL intent for a symbol — the raw entry/exit signal
    computed *before* any position/cooldown/capital gate, so the portfolio simulator can decide
    execution against a shared pool. This is signal intent, NOT realized execution (a
    capital-skipped entry has no realized action to replay — the reason ``_simulate_portfolio``
    consumes intent rather than ``BarDiagnostic.action``). ``timestamp`` is a proto Timestamp;
    ``close`` the bar close.
    """

    timestamp: Timestamp
    close: float
    entry_intent: bool
    exit_intent: bool
    conviction: float


@dataclass
class _PendingFill:
    """Feature 151: a signal committed on a prior/current bar, awaiting execution at ``fill_idx``.

    ``fill_idx`` is the bar the fill lands on: the signal bar itself in same-bar-close mode, or the
    *next* bar in next-bar-open mode. One slot per simulator — a new signal is never queued while a
    fill is in flight (so a bar-i signal in next-bar mode can't be overwritten before it fills).
    """

    fill_idx: int
    side: str  # "enter" | "exit"


@dataclass
class SimState:
    """Feature 151: the per-symbol simulation state threaded through ``_apply_fill``.

    Holds everything a fill mutates so the deferred-execution state machine is the single place that
    opens/closes positions — the simulator loop stays the sole writer of ``diags[...].action`` and
    the sole appender to ``daily_equity`` (the feature-071 1:1 ``daily_equity[j]↔diags[j]``
    invariant). ``entry_time`` is a proto Timestamp (the fill bar's time); ``last_exit_time`` is
    (the re-entry cooldown clock, feature 069).
    """

    equity: float
    position: float = 0.0
    entry_price: float = 0.0
    entry_time: Timestamp | None = None
    last_exit_time: datetime | None = None
    pending: _PendingFill | None = None
    trades: list = field(default_factory=list)


def _set_pending(
    state: SimState, i: int, entry_signal: bool, exit_signal: bool, fill_model
) -> None:
    """Feature 151: queue a fill from a bar-``i`` signal, if the slot is free and the signal is
    actionable given the current position. ``fill_idx`` is ``i`` in same-bar mode, ``i+1`` in
    next-bar mode. Never overwrites an in-flight pending (a next-bar deferral must fill first).
    """
    if state.pending is not None:
        return
    fill_idx = i + 1 if fill_model == analysis_pb2.FILL_MODEL_NEXT_BAR_OPEN else i
    if state.position == 0.0 and entry_signal:
        state.pending = _PendingFill(fill_idx, "enter")
    elif state.position > 0.0 and exit_signal:
        state.pending = _PendingFill(fill_idx, "exit")


def _apply_fill(
    state: SimState,
    bars,
    i: int,
    fill_model,
    commission: float,
    slippage: float,
    symbol: str,
    cooldown_days: int,
    exit_cooldown_days: int,
):
    """Feature 151: execute a pending fill scheduled for bar ``i`` (deferred-execution machine).

    Returns the fill-bar ``BarAction`` (ENTER_LONG / EXIT_LONG) or ``None`` when nothing fills.
    **Never touches ``diags``** — the caller loop applies the returned action, keeping the loop the
    sole writer of ``diags[...].action`` and the sole appender to ``daily_equity``.

    Fill price: bar ``i``'s close (same-bar-close, legacy) or open (next-bar-open), each ± slippage
    with today's signs (buy ``*(1+slippage)``, sell ``*(1-slippage)``). Byte-identical to the legacy
    inline blocks in same-bar mode (``fill_idx == signal bar``). Cooldown (feature 069/116) is
    pinned to the **fill-bar** time; ``cooldown_days``/``exit_cooldown_days`` 0 disables its gate
    (the SMA path, which has no cooldown, passes 0/0).
    """
    p = state.pending
    if p is None or p.fill_idx != i:
        return None
    bar = bars[i]
    px = bar.open if fill_model == analysis_pb2.FILL_MODEL_NEXT_BAR_OPEN else bar.close
    state.pending = None
    if p.side == "enter":
        # Re-entry cooldown, keyed on the fill-bar time.
        if is_cooldown_active(state.last_exit_time, bar.time.ToDatetime(tzinfo=UTC), cooldown_days):
            return None
        fill_price = px * (1 + slippage)
        shares = (state.equity * 0.95) / fill_price
        cost = shares * fill_price * (1 + commission)
        if cost <= state.equity:
            state.position = shares
            state.entry_price = fill_price
            entry_ts = Timestamp()
            entry_ts.CopyFrom(bar.time)
            state.entry_time = entry_ts
            state.equity -= cost
            return analysis_pb2.BAR_ACTION_ENTER_LONG
        return None
    # Exit cooldown / min-hold, keyed on the fill-bar time vs the entry-bar time.
    entry_dt = state.entry_time.ToDatetime(tzinfo=UTC) if state.entry_time is not None else None
    if is_cooldown_active(entry_dt, bar.time.ToDatetime(tzinfo=UTC), exit_cooldown_days):
        return None
    fill_price = px * (1 - slippage)
    proceeds = state.position * fill_price * (1 - commission)
    pnl = proceeds - (state.position * state.entry_price * (1 + commission))
    exit_ts = Timestamp()
    exit_ts.CopyFrom(bar.time)
    entry_ts = Timestamp()
    entry_ts.CopyFrom(state.entry_time)
    state.trades.append(
        analysis_pb2.TradeRecord(
            symbol=symbol,
            side="long",
            qty=state.position,
            entry_price=state.entry_price,
            exit_price=fill_price,
            pnl=pnl,
            entry_time=entry_ts,
            exit_time=exit_ts,
        )
    )
    state.equity += proceeds
    state.position = 0.0
    state.entry_price = 0.0
    state.entry_time = None
    state.last_exit_time = bar.time.ToDatetime(tzinfo=UTC)  # cooldown clock
    return analysis_pb2.BAR_ACTION_EXIT_LONG


def _deleted_formula_warning(name: str, formula_id: str) -> str:
    """Feature 086: the single, shared wording for a soft-deleted-formula run/status warning."""
    return (
        f"Formula '{name}' ({formula_id}) referenced by this strategy has been deleted; "
        f"the run used its last-saved definition."
    )


class _InsufficientData(Exception):
    """Raised by a per-symbol backtest when there are too few bars to run it.

    Carries the data needed to build an ``analysis_pb2.CoverageGap`` instead of silently
    fabricating a flat-equity "success" (feature 053, FR-2 / AC-2).
    """

    def __init__(self, symbol: str, bars_have: int, bars_need: int, gap_range=None):
        super().__init__(f"{symbol}: have {bars_have} bars, need {bars_need}")
        self.symbol = symbol
        self.bars_have = bars_have
        self.bars_need = bars_need
        # For a pre-window warm-up shortfall the actionable backfill span is the PREFIX
        # (start - warmup … start), not the caller's window. None → the caller's requested range.
        self.gap_range = gap_range


class _FundamentalsUnavailable(Exception):
    """A fundamentals strategy cannot evaluate ``symbol``: it has no usable fundamentals (FR-2)."""

    def __init__(self, symbol: str):
        super().__init__(f"{symbol}: fundamentals unavailable")
        self.symbol = symbol


class _GradeInputsUnknown(Exception):
    """A recompute could not tell whether an evidence symbol is refused; keep the old grade."""

    def __init__(self, symbol: str):
        super().__init__(f"{symbol}: fundamentals availability unknown")
        self.symbol = symbol


class _FormulaVersionUnknown(_GradeInputsUnknown):
    """A formula could not be read, so the evidence fingerprint is unknown; keep the old grade."""

    def __init__(self, formula_id: str):
        Exception.__init__(self, f"{formula_id}: formula version unavailable")
        self.formula_id = formula_id


class _FundamentalsUnknown(Exception):
    """A fundamentals fetch for ``symbol`` failed, so availability is unknown (never a refusal)."""

    def __init__(self, symbol: str):
        super().__init__(f"{symbol}: fundamentals availability unknown")
        self.symbol = symbol


# marketdata's GetBars defaults to a 500-bar page ordered ASC, so an unpaginated request silently
# drops the NEWEST bars once a range exceeds that (730 days ≈ 504 bars). _fetch_bars_paged pages.
# Current-sector reads are cached briefly per process: sectors change rarely and the live surfaces
# would otherwise issue one GetCurrentSector per (strategy, symbol) evaluation (feature 217).
_SECTOR_CACHE_TTL_SECONDS = 600

_BAR_PAGE_SIZE = 1000

# Backstop against a non-advancing cursor (32 pages × 1000 bars ≈ 128 years, unreachable under
# max_range_days). Exhausting it RAISES — silently truncating would reintroduce the fixed bug.
_MAX_BAR_PAGES = 32

_BACKTEST_MAX_DURATION_DEFAULT_S = 300

# PIT fundamentals pager bounds (feature 215): 8 × 200 periods covers decades of filings; a
# stalled cursor or the cap raises so the loader reports UNKNOWN, never a truncated history.
_FUND_PAGE_SIZE = 200
_MAX_FUND_PAGES = 8
# Per-page deadline: a stuck marketdata call reads as UNKNOWN instead of hanging the surface.
_FUND_PAGE_TIMEOUT_SECONDS = 10
# Caps concurrent paged GetHistoricalFundamentals per interactive recompute; marketdata's pooled
# DB budget is 2 (root CLAUDE.md pool table).
_INTERACTIVE_DERIVATION_CONCURRENCY = 4
# Fixed thread ceiling of the compute pool (F-07 invariant): analysis.compute.max_worker_threads
# is the live limit beneath it, so a value above 16 runs at most 16 cores at once.
_COMPUTE_THREADS = 16
# ScoreStrategy excluded-symbols trailer: key must match the agent's client._EXCLUDED_TRAILER_KEY;
# a value over the cap is omitted (never truncated) so the agent reports null.
_EXCLUDED_TRAILER_KEY = "x-score-excluded-symbols"
_EXCLUDED_TRAILER_MAX_BYTES = 4096

# Recent-bar lookback for EvaluateReadiness: ~400 calendar days ≈ 280 trading bars, enough to
# warm up long indicators (e.g. SMA/EMA up to ~200 periods) for a last-bar readiness read.
_READINESS_LOOKBACK_DAYS = 400
# Feature 180: narrow window for the FAST-gate GetDataCoverage latest-bar probe — wide enough to
# always contain the most recent daily bar across weekends/holidays, small enough to bound the
# server-side MIN/MAX/COUNT scan (we consume only `.latest`).
_READINESS_COVERAGE_PROBE_DAYS = 10
# Feature 181: cooldown before an UNKNOWN (bar_epoch < 0 sentinel — a raised bars fetch, or a
# per-symbol failure the kick/materializer isolated, feature 308) watchlist-readiness row is
# re-kicked, so a persistently failing pair retries at most once per this window rather
# than on every poll. A module constant (not a config key) — an internal recovery heuristic.
_READINESS_UNKNOWN_RETRY_SECONDS = 300
# feature 185 FR-4: bounded cold-recompute attempts before ListOpportunities reports a terminal
# compute_failed state instead of "computing" forever (@AC-7). A module constant (not a config key)
# — an internal recovery heuristic, mirroring the _READINESS_UNKNOWN_RETRY_SECONDS precedent (F-07).
_OPPORTUNITY_COMPUTE_MAX_ATTEMPTS = 3
# feature 185 FR-5: a served data-unavailable opportunity row older than this cooldown triggers a
# surgical read-time recovery of only that symbol; a still-unavailable retry re-stamps computed_at
# so it does not re-kick before the next window. A module constant (not a config key), mirroring the
# _READINESS_UNKNOWN_RETRY_SECONDS precedent (F-07).
_OPPORTUNITY_UNAVAILABLE_RETRY_SECONDS = 300
# Feature 181: default page size for GetWatchlistReadiness when the request omits one (mirrors the
# UI's 25-row page).
_DEFAULT_WATCHLIST_READINESS_PAGE_SIZE = 25
# Backstop for draining paginated QuerySignals / ListPositions in ListOpportunities.
_MAX_DRAIN_PAGES = 50
# Default queue page size when the request omits one.
_DEFAULT_OPP_PAGE_SIZE = 50
# Defaults for the opportunities read deadlines; a non-positive or float-typed config value
# falls back here, so the analysis bound stays under the UI BFF's 30s deadline.
_DEFAULT_OPP_READ_DB_BUDGET_MS = 20000
_DEFAULT_OPP_LIVE_ENRICH_TIMEOUT_MS = 3000
# Fixed invariant cap (operator round-5 ruling, not a config key): ambiguous (user_id, strategy_id)
# score pairs recomputed per boot pass, bounding boot latency against the pooled DB.
_BOOT_RECOMPUTE_MAX_PAIRS = 50
# Fixed invariants (operator ruling, not config keys): a PENDING intent older than this is presumed
# orphaned by a crashed request and aborted by the sweep, which runs every _INTENT_SWEEP_SECONDS.
_INTENT_STALE_SECONDS = 900
_INTENT_SWEEP_SECONDS = 300
# The SAN-bound grant indicators requires on the saga RPCs; never the N-only `analysis` bypass id.
_TEMPLATE_SAGA_CALLER = "analysis-template-saga"
_PROPAGATED_HEADERS = ("x-user-id", "x-access-scope", "x-trace-id")
EVAL_FAILED_WARNING = "backtest symbol {symbol} not evaluated: {code}"


def blend_strategy_id(cfg) -> str:
    """The strategy id the fundamentals-blend rules govern (feature 168); the sole reader."""
    return str_nonempty(cfg, "engine.fundamentals_blend_strategy_id", "fundamentals_macd_blend")


def default_cooldown_days(cfg) -> int:
    """Platform-wide re-entry cooldown default (feature 069); the sole reader."""
    return int_positive(cfg, "strategy.default_cooldown_days", 31)


def _log_items_tick(loop, t0: float, total: int, failed: int) -> None:
    """`loop tick ok` for a per-item pass: none when every item failed, `idle` for no items."""
    if total > 0 and failed == total:
        return
    state = "idle" if total == 0 else None
    telemetry.log_tick_ok(log, loop, (time.monotonic() - t0) * 1000, state)


class _BarFetchError(Exception):
    """Raised when bar pagination cannot complete safely (non-advancing cursor, page cap)."""


class _FundamentalsPageError(Exception):
    """Raised when PIT fundamentals pagination cannot complete safely (stalled cursor, page cap)."""


class _PositionsPageError(Exception):
    """Raised when positions pagination cannot complete safely (page error, repeated token,
    page cap)."""


def bucket_pnl_factors(samples, *, min_sample, bucket_count):
    """Query-time bucketing for QueryPnLPatterns (feature 042, design § 3). Pure — no I/O.

    ``samples`` are pnl_pattern_samples rows (dicts: factor_name, factor_type, indicator_value,
    signal_present, realized_pnl). Indicator factors split into ``bucket_count`` quantile buckets
    (data-dependent boundaries); signal factors are grouped by presence. A bucket/group with fewer
    than ``min_sample`` samples is dropped. Returns a list of ``analysis_pb2.PnLPatternFactor``.
    """
    by_factor: dict[tuple, list[dict]] = {}
    for s in samples:
        by_factor.setdefault((s["factor_name"], s["factor_type"]), []).append(s)

    factors = []
    for (name, ftype), rows in by_factor.items():
        if ftype == "indicator":
            valued = sorted(
                (r for r in rows if r.get("indicator_value") is not None),
                key=lambda r: float(r["indicator_value"]),
            )
            if not valued:
                continue
            n_buckets = max(1, int(bucket_count))
            size = max(1, len(valued) // n_buckets)
            # Contiguous quantile buckets of ~equal count; the last bucket absorbs the remainder.
            i = 0
            while i < len(valued):
                bucket = valued[i : i + size]
                # Fold a trailing short bucket into the previous one to avoid a tiny tail bucket.
                if 0 < len(valued) - (i + size) < size:
                    bucket = valued[i:]
                    i = len(valued)
                else:
                    i += size
                if len(bucket) < min_sample:
                    continue
                vals = [float(b["indicator_value"]) for b in bucket]
                pnls = [float(b["realized_pnl"]) for b in bucket]
                factors.append(
                    analysis_pb2.PnLPatternFactor(
                        factor_name=name,
                        factor_type=analysis_pb2.FACTOR_TYPE_INDICATOR,
                        value_range_low=min(vals),
                        value_range_high=max(vals),
                        sample_count=len(bucket),
                        avg_pnl_impact=sum(pnls) / len(pnls),
                    )
                )
        else:  # signal
            present = [r for r in rows if r.get("signal_present")]
            if len(present) < min_sample:
                continue
            pnls = [float(r["realized_pnl"]) for r in present]
            factors.append(
                analysis_pb2.PnLPatternFactor(
                    factor_name=name,
                    factor_type=analysis_pb2.FACTOR_TYPE_SIGNAL,
                    sample_count=len(present),
                    avg_pnl_impact=sum(pnls) / len(pnls),
                )
            )
    return factors


def attribute_trade(source_values: dict[str, float]) -> dict[str, float]:
    """Winner-takes-all signal attribution for one closed position (feature 029, FR-3).

    ``source_values`` maps each contributing signal source (slug) to its highest conviction across
    the position's snapshots. The source(s) holding the top value split weight 1.0: a clear winner
    gets 1.0 (AC-4); an exact tie splits equally — a two-way tie is 0.5/0.5 (AC-5, the only V1
    fractional case). A position with no signals yields ``{}`` → the trade is ``manual`` and is
    excluded from per-source metrics (AC-3)."""
    if not source_values:
        return {}
    top = max(source_values.values())
    winners = [s for s, v in source_values.items() if v == top]
    share = 1.0 / len(winners)
    return {s: share for s in winners}


def _parse_signals(raw) -> list[dict]:
    """Normalize an order_snapshot's `signals` JSONB (a JSON string from asyncpg, or an
    already-parsed list in tests) to a list of {name, value, source} dicts; else []."""
    if raw is None:
        return []
    if isinstance(raw, str):
        try:
            raw = json.loads(raw)
        except (TypeError, ValueError):
            return []
    return raw if isinstance(raw, list) else []


class _CallerRejected(Exception):
    """An inbound identity the owner-scoped gate refuses, with the gRPC status to abort with."""

    def __init__(self, code: grpc.StatusCode, message: str):
        super().__init__(message)
        self.code = code
        self.message = message


def owner_scoped(fn):
    """Run the inbound identity gate before an owner-scoped RPC body (feature 225, FR-1)."""

    @functools.wraps(fn)
    async def wrapper(self, request, context):
        try:
            self._caller_user_id(context)
        except _CallerRejected as e:
            await context.abort(e.code, e.message)
            return None  # a non-raising abort (test contexts) must not enter the body
        return await fn(self, request, context)

    wrapper.__owner_scoped__ = True
    return wrapper


_PNL_READ_MODES = (common_pb2.TRADING_MODE_PAPER, common_pb2.TRADING_MODE_LIVE)


async def _required_trading_mode(request, context) -> str | None:
    """The request's trading mode as its enum name (the form analysis stores); aborts
    INVALID_ARGUMENT, returning None, for anything but PAPER or LIVE."""
    if request.trading_mode not in _PNL_READ_MODES:
        await context.abort(
            grpc.StatusCode.INVALID_ARGUMENT,
            "trading_mode must be TRADING_MODE_PAPER or TRADING_MODE_LIVE",
        )
        return None
    return common_pb2.TradingMode.Name(request.trading_mode)


@dataclass
class _OpportunityQueueRead:
    """A ListOpportunities DB-phase result; kicks fire only after its connection is released."""

    rows: list = field(default_factory=list)
    available: list = field(default_factory=list)
    served_include_expired: bool = False
    computing: bool = False
    compute_failed: bool = False
    kick_full: bool = False
    retry_symbols: set = field(default_factory=set)


class AnalysisServicer(analysis_pb2_grpc.AnalysisServiceServicer):
    def _live_limit(self, limit_fn) -> ResizableLimiter:
        lim = ResizableLimiter(limit_fn)
        self._cfg.on_change(lim.wake)
        return lim

    def __init__(
        self,
        config_watcher: ConfigWatcher,
        marketdata_channel,
        indicators_channel,
        ingest_channel,
        ledger_channel,
        db_pool=None,
        notify_channel=None,
        portfolio_channel=None,
        trading_channel=None,
    ):
        self._cfg = config_watcher
        # Raw asyncpg pool: the servicer otherwise keeps db_pool only inside its repos, but
        # DurableSchedule (the opportunity refresh) needs the raw pool. None in the no-DB test path.
        self._db_pool = db_pool
        self._marketdata = marketdata_pb2_grpc.MarketDataServiceStub(marketdata_channel)
        self._indicators = indicators_pb2_grpc.IndicatorsServiceStub(indicators_channel)
        self._ingest = ingest_pb2_grpc.IngestServiceStub(ingest_channel)
        self._ledger = ledger_pb2_grpc.LedgerServiceStub(ledger_channel)
        self._notify = notify_pb2_grpc.NotifyServiceStub(notify_channel) if notify_channel else None
        # Trading stub — GetStrategyAnalytics reads ListOrders for the "taken" count (non-cyclic
        # analysis→trading edge). None when TRADING_ENDPOINT is not wired (tests).
        self._trading = (
            trading_pb2_grpc.TradingServiceStub(trading_channel) if trading_channel else None
        )
        # Portfolio stub — watchlist/held reads. None when PORTFOLIO_ENDPOINT is not wired (tests).
        self._portfolio = (
            portfolio_pb2_grpc.PortfolioServiceStub(portfolio_channel)
            if portfolio_channel
            else None
        )
        # Keyed by backtest_id AND by the owner key (user_id, strategy_id).
        self._backtests: dict[str | tuple[str, str], analysis_pb2.BacktestResult] = {}
        self._strategies: dict[tuple[str, str], analysis_pb2.StrategyScore] = {}
        self._strategies_repo = StrategiesRepository(db_pool) if db_pool else None
        self._strategy_templates_repo = StrategyTemplatesRepository(db_pool) if db_pool else None
        self._template_intents_repo = TemplateIntentsRepository(db_pool) if db_pool else None
        # Process-lifetime limiters resized in place on config change (shared by reference with
        # evaluator/readiness/screener). Bounds cross-request GetIndicatorSeries compute.
        self._component_series_sem = self._live_limit(
            lambda: int_positive(self._cfg, "series.max_concurrent_components", 4)
        )
        # Bounds cross-request bars fetches (TimescaleDB OOM fix); per-call bounds bind nothing.
        self._bars_fetch_sem = self._live_limit(
            lambda: int_positive(self._cfg, "opportunity.max_concurrent_bars_fetches", 2)
        )
        # Bounds the Phase-2 per-candidate fan-out in _compute_opportunities (feature 176, FR-1).
        # DISTINCT from _bars_fetch_sem (avoids a self-deadlock re-entering the benchmark loader,
        # and keeps a large opportunity compute from starving interactive readiness).
        self._candidates_sem = self._live_limit(
            lambda: int_positive(self._cfg, "opportunity.max_concurrent_candidates", 4)
        )
        # Pure-CPU simulator cores + screener sync tail run here, off the event loop (feature 176).
        # F-06: these cores open NO DB connection, so the asyncpg pool stays 2.
        self._compute = ComputePool(
            limit_fn=lambda: int_positive(self._cfg, "compute.max_worker_threads", 4),
            threads=_COMPUTE_THREADS,
        )
        self._cfg.on_change(self._compute.wake)
        # Durable backup for the in-memory _strategies dict: reads stay in-memory, this persists on
        # score and hydrates at boot. None in the no-DB test path.
        self._scores_repo = StrategyScoresRepository(db_pool) if db_pool else None
        # Durable backtest-run history: RunBacktest appends a summary row, ListBacktests reads it
        # back. None in the no-DB test path.
        self._backtest_runs_repo = BacktestRunsRepository(db_pool) if db_pool else None
        # Full per-run detail: OK runs persist their serialized BacktestResult here; GetBacktest
        # reads it back (DB-only, never the in-memory dict). None in the no-DB test path.
        self._backtest_details_repo = BacktestDetailsRepository(db_pool) if db_pool else None
        # Per-symbol evidence cells for the derived headline grade: RunBacktest buffers one cell
        # per symbol on an OK run, _recompute_headline reads them back. None in the no-DB test path.
        self._backtest_run_symbols_repo = BacktestRunSymbolsRepository(db_pool) if db_pool else None
        # Persisted per-user opportunity dispositions, read by ListOpportunities. None in no-DB.
        self._opportunity_actions_repo = OpportunityActionsRepository(db_pool) if db_pool else None
        # Materialized per-user opportunity queue: ListOpportunities is a pure read of this table,
        # kept fresh by compute-on-read + stale-while-revalidate + a daily refresh. None in no-DB.
        self._opportunities_repo = OpportunitiesRepository(db_pool) if db_pool else None
        self._opps_repo_factory = OpportunitiesRepository
        # feature 177 FR-1: per-(user,strategy,rule,symbol) readiness cache backing the FAST path.
        self._readiness_cache_repo = ReadinessCacheRepository(db_pool) if db_pool else None
        self._eval_results_repo = StrategyEvalResultsRepository(db_pool) if db_pool else None
        # feature 180: the readiness materializer's OWN bars-fetch semaphore — SEPARATE from
        # _bars_fetch_sem so the background pre-warm can never starve interactive readiness
        # (feature-176 priority-inversion guard). A stored value ≤ 0 reads as the default.
        self._readiness_materializer_bars_sem = self._live_limit(
            lambda: int_positive(self._cfg, "readiness_materializer.max_concurrent_bars_fetches", 2)
        )
        # feature 177 FR-3: per-user empty-universe compute-state gating redundant recompute.
        self._opportunity_compute_state_repo = (
            OpportunityComputeStateRepository(db_pool) if db_pool else None
        )
        self._state_repo_factory = OpportunityComputeStateRepository
        # P&L pattern attribution samples: written by the pnl_pattern_consumer, read here by
        # QueryPnLPatterns with query-time quantile bucketing.
        self._pnl_samples_repo = PnLPatternSamplesRepository(db_pool) if db_pool else None
        # Signal-performance attribution reads: closed positions (net = realized - fees_total) +
        # their order-snapshot signal inputs. None in tests.
        self._pnl_positions_repo = PnLPositionsRepository(db_pool) if db_pool else None
        self._order_snapshots_repo = OrderSnapshotsRepository(db_pool) if db_pool else None
        # Per-user compute serialization: a lazy Lock so two tabs' cold reads don't double-compute;
        # the set marks users with a background recompute in flight. Single-process protection only.
        self._opportunity_locks: dict[str, asyncio.Lock] = {}
        self._opportunity_recomputing: set[str] = set()
        # feature 185 FR-4: per-user consecutive cold-recompute failure count. Incremented on a
        # kicked recompute's failure, reset on success; ListOpportunities reports compute_failed
        # once it reaches _OPPORTUNITY_COMPUTE_MAX_ATTEMPTS. In-memory (process-local, reset on
        # restart) — the _opportunity_recomputing guard precedent.
        self._opportunity_compute_failures: dict[str, int] = {}
        # feature 366 FR-2a: per-user last (projected_computes, per_compute, cycle_days) key, so
        # the shortfall line is logged only when it changes. In-memory, process-local.
        self._live_only_shortfall_key: dict[str, tuple[int, int, int]] = {}
        # feature 185 FR-5: in-flight guard for the surgical read-time recovery, keyed by user_id,
        # so concurrent fresh reads don't stack duplicate per-symbol retries. Cleared in a finally.
        self._opportunity_retrying: set[str] = set()
        # feature 181: in-flight guard for the GetWatchlistReadiness background refresh, keyed
        # (owner, strategy_id, symbol) — the true unit of work, so disjoint pages proceed
        # concurrently and two views of one pair collapse to one kick (like the opportunity guard).
        self._readiness_kicking: set[tuple[str, str, str]] = set()
        # feature 177 FR-4: process-lifetime, success-only per-symbol live-enrichment memo —
        # symbol → (monotonic_expiry, {"last_price", "prev_close", "spark"}). A fetch failure or an
        # unavailable quote is never memoized (AC-11), so a stale price is never served as current.
        self._live_enrich_memo: dict[str, tuple[float, dict]] = {}
        # Per-strategy recompute serialization: asyncio.Lock is non-reentrant, so a trigger already
        # holding it calls only _recompute_headline_locked. Single-process only, by owner key.
        self._recompute_locks: dict[tuple[str, str], asyncio.Lock] = {}
        # Set by main.py after the fundamentals signal loop is constructed; RunFundamentalsScan
        # invokes its shared run_once path.
        self._fundsignal_loop = None

    @staticmethod
    def _has_admin_scope(context) -> bool:
        """Role check on the propagated x-access-scope ADMIN bit (0x04).

        Internal services trust the access scope set by the entry points (UI BFF via JWT,
        MCP agent via its OAuth 2.1 Streamable HTTP auth layer) and do a role check at
        most — they do not re-authenticate. Shared by ManageStrategy and (feature 048)
        SetStrategyLive.
        """
        metadata = dict(context.invocation_metadata())
        try:
            access_scope = int(metadata.get("x-access-scope", "0"))
        except (TypeError, ValueError):
            access_scope = 0
        return bool(access_scope & 0x04)

    async def _require_admin_for_blend_id(self, context, strategy_id: str) -> bool:
        """Abort FAILED_PRECONDITION (→ True) when a non-admin targets the configured blend id."""
        if strategy_id != blend_strategy_id(self._cfg) or self._has_admin_scope(context):
            return False
        await context.abort(
            grpc.StatusCode.FAILED_PRECONDITION,
            "the fundamentals blend strategy id is reserved for admins",
        )
        return True

    @staticmethod
    def _caller_user_id(context) -> str:
        """The caller's ``x-user-id``; analysis grants no inbound ``system``. Raises
        ``_CallerRejected``, which ``owner_scoped`` turns into an abort before any body runs."""
        caller = dict(context.invocation_metadata()).get("x-user-id", "")
        if not caller:
            raise _CallerRejected(grpc.StatusCode.UNAUTHENTICATED, "x-user-id required")
        if caller == SYSTEM_IDENTITY:
            raise _CallerRejected(
                grpc.StatusCode.PERMISSION_DENIED, "the system identity is not granted on analysis"
            )
        return caller

    def _read_source(self) -> str:
        """``projection`` only for that exact stored value; every other value reads ``legacy``."""
        if self._cfg.get_str("projection.read_source", "legacy") == "projection":
            return "projection"
        return "legacy"

    def _admin_owner_selector(self, context, caller_user_id: str, owner_user_id: str) -> str:
        """FR-13: the owner whose rows a read targets — ``owner_user_id`` only for an ADMIN."""
        if owner_user_id and caller_user_id and self._has_admin_scope(context):
            return owner_user_id
        return caller_user_id

    async def _audit_admin_read(self, context, object_kind, ids_by_owner) -> bool:
        """Audit an admin foreign read; on failure abort ``UNAVAILABLE`` and return False."""
        try:
            await audit_admin_read(
                self._ledger,
                self._caller_user_id(context),
                object_kind,
                ids_by_owner,
                context.invocation_metadata(),
            )
        except Exception as e:
            log.warning("admin-read audit failed: %s", e)
            await context.abort(grpc.StatusCode.UNAVAILABLE, "admin read audit unavailable")
            return False
        return True

    async def _fetch_formula_outputs(self, definition, propagation_meta) -> dict:
        """Map each custom-formula component's formula_id to the set of series it exposes.

        Always includes the implicit "value" series. Used at strategy write time to
        validate dotted ``<ref_name>.<series>`` references against the formula's declared
        outputs. A formula that can't be fetched defaults to {"value"} (strict).
        """
        formula_outputs: dict[str, set[str]] = {}
        for comp in definition.components:
            if comp.kind != analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA:
                continue
            if not comp.formula_id or comp.formula_id in formula_outputs:
                continue
            allowed = {"value"}
            try:
                formula = await self._indicators.GetFormula(
                    indicators_pb2.GetFormulaRequest(formula_id=comp.formula_id),
                    metadata=propagation_meta,
                )
                allowed.update(o.name for o in formula.outputs)
            except grpc.aio.AioRpcError as e:
                log.warning("could not fetch formula %s outputs: %s", comp.formula_id, e)
            formula_outputs[comp.formula_id] = allowed
        return formula_outputs

    async def _formula_status_warnings(
        self, definition, propagation_meta, *, include_unreadable=True
    ) -> list[str]:
        """Warnings for each custom-formula component whose formula is soft-deleted (feature 086)
        or, with ``include_unreadable``, not readable by the caller (feature 224 NOT_FOUND).

        Each referenced formula is fetched once; any other fetch failure is swallowed. Used to flag
        status on read (GetStrategy) and write (REGISTER/UPDATE), and to refuse a deleted binding.
        """
        warnings: list[str] = []
        seen: set[str] = set()
        for comp in definition.components:
            if comp.kind != analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA:
                continue
            if not comp.formula_id or comp.formula_id in seen:
                continue
            seen.add(comp.formula_id)
            try:
                formula = await self._indicators.GetFormula(
                    indicators_pb2.GetFormulaRequest(formula_id=comp.formula_id),
                    metadata=propagation_meta,
                )
            except grpc.aio.AioRpcError as e:
                if include_unreadable and e.code() == grpc.StatusCode.NOT_FOUND:
                    warnings.append(f"formula {comp.formula_id} not readable by owner")
                continue
            if formula.deleted:
                warnings.append(_deleted_formula_warning(formula.name, comp.formula_id))
        return warnings

    async def _refuse_deleted_bindings(self, definition, context, propagation_meta) -> bool:
        """Write-time guard (feature 086): refuse binding a strategy to a soft-deleted formula.

        Checks the request's own components (not the stored union), so an update that leaves an
        already-deleted binding untouched is not blocked, but no new deleted binding is accepted.
        Returns True if it aborted.
        """
        warnings = await self._formula_status_warnings(
            definition, propagation_meta, include_unreadable=False
        )
        if warnings:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, warnings[0])
            return True
        return False

    async def _validate_definition_proto(self, definition, context, warnings=()) -> None:
        """Validate a StrategyDefinition; abort INVALID_ARGUMENT on failure, naming ``warnings``
        first (an unreadable formula's outputs read as {"value"}, so its cause must lead)."""
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        # Refuse binding a strategy to a soft-deleted formula (aborts on the first).
        if await self._refuse_deleted_bindings(definition, context, propagation_meta):
            return
        # Feature 200 — a fundamentals-only formula is fed only its declared metrics (never bars),
        # so a `source_symbol` benchmark operand on the SAME component is contradictory: the
        # benchmark selects whose *bars* to compute on, but the formula reads no bars. Reject it at
        # write time (XOR) rather than silently ignoring one side.
        formula_fund_map = await self._formula_fundamentals(definition, propagation_meta)
        conflict = _fundamentals_source_symbol_conflict(definition, formula_fund_map)
        if conflict:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, conflict)
            return
        formula_outputs = await self._fetch_formula_outputs(definition, propagation_meta)
        try:
            _validate_definition(definition, formula_outputs)
        except ValueError as e:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "; ".join([*warnings, str(e)]))

    @owner_scoped
    async def RunBacktest(self, request, context):
        limit = self._cfg.get_int_present(
            "backtest.max_duration_seconds", _BACKTEST_MAX_DURATION_DEFAULT_S
        )
        if limit < 0:
            log.warning(
                "analysis.backtest.max_duration_seconds=%d is negative — using %ds",
                limit,
                _BACKTEST_MAX_DURATION_DEFAULT_S,
            )
            limit = _BACKTEST_MAX_DURATION_DEFAULT_S
        try:
            async with asyncio.timeout(limit or None) as cm:
                return await self._run_backtest(request, context, lambda: cm.reschedule(None))
        except TimeoutError:
            if not cm.expired():
                raise
            await context.abort(
                grpc.StatusCode.DEADLINE_EXCEEDED, f"backtest exceeded {limit}s deadline"
            )
            return None
        except _BarFetchError as e:
            await context.abort(
                grpc.StatusCode.FAILED_PRECONDITION, f"backtest bar series incomplete: {e}"
            )
            return None

    async def _run_backtest(self, request, context, disarm):
        backtest_id = str(uuid.uuid4())
        commission = self._cfg.get_float("backtest.default_commission_pct", 0.001)
        slippage = self._cfg.get_float("backtest.default_slippage_pct", 0.0005)
        # Resolve the effective fill model: request wins, else config default, else legacy.
        # default_fill_model 0 means legacy whether stored or absent (UNSPECIFIED → SAME_BAR_CLOSE).
        effective_fill_model = (
            request.fill_model
            if request.fill_model != analysis_pb2.FILL_MODEL_UNSPECIFIED
            else self._cfg.get_int("backtest.default_fill_model", 0)
        )
        if effective_fill_model == analysis_pb2.FILL_MODEL_UNSPECIFIED:
            effective_fill_model = analysis_pb2.FILL_MODEL_SAME_BAR_CLOSE

        log.info(
            "running backtest id=%s strategy=%s symbols=%s",
            backtest_id,
            request.strategy_id,
            list(request.symbols),
        )

        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        # The caller owns any registered strategy this run touches and any headline recompute after.
        caller_user_id = self._caller_user_id(context)

        from google.protobuf.struct_pb2 import Struct

        payload = Struct()
        payload.update({"backtest_id": backtest_id, "strategy_id": request.strategy_id})
        await self._ledger.AppendEvent(
            ledger_pb2.AppendEventRequest(
                event_type="analysis.backtest.started",
                source_service="xstockstrat-analysis",
                stream_key=f"backtest:{backtest_id}",
                payload=payload,
            ),
            metadata=propagation_meta,
        )

        params = {}
        if request.HasField("strategy_params"):
            params = dict(request.strategy_params.fields)
            params = {k: _unwrap_value(v) for k, v in params.items()}

        fast_period = int(params.get("fast_period", 20))
        slow_period = int(params.get("slow_period", 50))
        min_conviction = float(params.get("min_conviction", 0.0))
        # A strategy's backtest score is TECHNICAL-ONLY — a signal is a separate queue ranking axis,
        # never an input to the score (compute_signal_score/combine_score stay for the screener).

        # Resolve strategy definition: inline takes precedence over strategy_id_ref; if neither is
        # supplied, fall through to the legacy SMA-crossover path.
        active_definition = None
        executed_row = None
        if request.HasField("inline_definition"):
            active_definition = request.inline_definition
        elif request.strategy_id_ref:
            if self._strategies_repo:
                # A backtest against a REGISTERED strategy is owner-scoped — a caller can only run
                # their own. Inline/legacy runs (no strategy_id_ref) are unaffected.
                row = await self._strategies_repo.get_by_owner_and_id(
                    caller_user_id, request.strategy_id_ref
                )
                if row:
                    active_definition = _row_to_strategy_definition(row)
                    executed_row = row
                else:
                    await context.abort(
                        grpc.StatusCode.PERMISSION_DENIED,
                        f"strategy '{request.strategy_id_ref}' not found or not owned",
                    )
                    return

        # Fingerprint the executed definition only when the run executes the strategy's OWN
        # registered definition; the hash is from the DB definition_json, never a request dict.
        stamps_fingerprint = bool(
            request.strategy_id_ref
            and request.strategy_id == request.strategy_id_ref
            and executed_row is not None
        )

        # Cap every backtest to analysis.backtest.max_range_days: both bounds set + span over cap
        # → reject (not silent clamp); an unset bound is defaulted so ALL backtests stay bounded.
        max_range_days = int_positive(self._cfg, "backtest.max_range_days", 730)
        cap_seconds = max_range_days * 86_400
        start_set = request.range.start.seconds > 0
        end_set = request.range.end.seconds > 0
        if start_set and end_set:
            span_seconds = request.range.end.seconds - request.range.start.seconds
            if span_seconds > cap_seconds:
                await context.abort(
                    grpc.StatusCode.INVALID_ARGUMENT,
                    f"backtest range span {span_seconds // 86_400} days exceeds the "
                    f"{max_range_days}-day (~2 year) maximum",
                )
                return
        else:
            now_ts = Timestamp()
            now_ts.GetCurrentTime()
            end_sec = request.range.end.seconds if end_set else now_ts.seconds
            start_sec = request.range.start.seconds if start_set else max(end_sec - cap_seconds, 0)
            request.range.start.seconds = start_sec
            request.range.start.nanos = 0
            request.range.end.seconds = end_sec
            request.range.end.nanos = 0

        all_trades: list[analysis_pb2.TradeRecord] = []
        equity = float(request.initial_capital) if request.initial_capital > 0 else 100_000.0
        initial_equity = equity
        daily_equity: list[float] = [equity]
        coverage_gaps: list[analysis_pb2.CoverageGap] = []
        all_diagnostics: list[analysis_pb2.SymbolDiagnostics] = []
        # Count symbols dropped by a custom-formula execution error, so the status gate reports
        # INSUFFICIENT_DATA (never OK+scored) on a no-usable-evidence run.
        formula_errors: int = 0
        eval_failures: list[tuple[str, str]] = []
        # One per-symbol evidence cell buffered per traded symbol; flushed on OK.
        symbol_cells: list[dict] = []
        # Per-symbol signal-intent lists, buffered for the optional portfolio simulator. Populated
        # in both modes but only consumed on the portfolio branch; legacy metrics are unaffected.
        symbol_intents: dict[str, list[BarIntent]] = {}
        # Declared formula warm-ups fetched once per run, reused across symbols.
        formula_warmup_cache: dict[str, int] = {}
        # Deleted-formula warnings captured during that same single fetch per formula.
        formula_deleted_cache: dict[str, str] = {}
        # Resolved BEFORE the loop, so symbol 1 sizes its prefix from the same cache symbol N
        # does (see _prefetch_formula_warmups). Feature 200 — a prefixed run folds the
        # fundamentals-formula routing map into that SAME single fetch per formula (no extra
        # GetFormula pass); an unprefixed run skips the (prefix-only) prefetch, so it builds the
        # map with a standalone GetFormula pass instead. Either way the map covers every formula
        # component (routing must work on any backtest). Backtest is PIT: the map only ROUTES the
        # formula onto the fundamentals channel; the data is the per-symbol PIT `fundamentals` list
        # (formula_fundamentals_data left None).
        # Feature 215: run-level PIT cache + loader/formula failures (created before the formula-map
        # build so a GetFormula outage reads UNKNOWN), refusal counters and refused diagnostics.
        fund_cache: dict = {}
        fund_failures: dict = {}
        fund_refusals = 0
        fund_unknown: list[str] = []
        refused_diags: dict[str, analysis_pb2.SymbolDiagnostics] = {}
        formula_digests: dict = {}
        formula_fund_map: dict[str, list] = {}
        if active_definition is not None:
            if start_set:
                await self._prefetch_formula_warmups(
                    active_definition,
                    formula_warmup_cache,
                    propagation_meta,
                    formula_deleted_cache,
                    formula_fund_map,
                    failures=fund_failures,
                    digests=formula_digests,
                )
            else:
                formula_fund_map = await self._formula_fundamentals(
                    active_definition,
                    propagation_meta,
                    failures=fund_failures,
                    digests=formula_digests,
                )
        run_fingerprint = None
        if stamps_fingerprint and all(isinstance(d, str) for d in formula_digests.values()):
            run_fingerprint = _evidence_fingerprint(
                executed_row["definition_json"], formula_digests
            )

        # Benchmark (source_symbol) bars preloaded ONCE per run, shared across evaluated symbols.
        # A benchmark warmup shortfall is a run-wide coverage gap → INSUFFICIENT_DATA (AC-4).
        benchmark_bars = None
        symbols_to_run = list(request.symbols)
        if active_definition is not None:
            try:
                benchmark_bars = await self._load_benchmark_bars(
                    active_definition,
                    request.range,
                    formula_warmup_cache,
                    propagation_meta,
                    warmup_prefix=start_set,
                )
            except _InsufficientData as ins:
                log.warning(
                    "backtest benchmark %s insufficient data: have %d, need %d",
                    ins.symbol,
                    ins.bars_have,
                    ins.bars_need,
                )
                coverage_gaps.append(
                    analysis_pb2.CoverageGap(
                        symbol=ins.symbol,
                        timeframe=common_pb2.Timeframe.TIMEFRAME_1DAY,
                        requested_range=request.range,
                        bars_have=ins.bars_have,
                        bars_need=ins.bars_need,
                        gap=ins.gap_range if ins.gap_range is not None else request.range,
                    )
                )
                # No evaluated symbol can resolve the benchmark gate — skip the loop; the
                # status gate below reports INSUFFICIENT_DATA.
                symbols_to_run = []

        # Feature 217: ONE batched sector-history snapshot per run (never per bar), only when the
        # strategy declares per-sector overrides. Failure degrades to default values + a warning.
        sector_history: dict[str, list] = {}
        seed_symbols: set[str] = set()
        sector_warnings: list[str] = []
        if (
            active_definition is not None
            and sector_params.has_overrides(active_definition)
            and symbols_to_run
        ):
            sector_history, err = await self._load_sector_history(
                symbols_to_run, request.range, propagation_meta
            )
            if err:
                sector_warnings.append(sector_params.SECTOR_UNAVAILABLE_WARNING.format(error=err))

        for symbol in symbols_to_run:
            try:
                if active_definition is not None:
                    (
                        trades,
                        equity,
                        daily_eq,
                        sym_diag,
                        sym_intent,
                    ) = await self._backtest_symbol_evaluated(
                        symbol=symbol,
                        range_msg=request.range,
                        definition=active_definition,
                        initial_equity=equity,
                        commission=commission,
                        slippage=slippage,
                        propagation_meta=propagation_meta,
                        formula_warmup_cache=formula_warmup_cache,
                        # Prefix ONLY when the caller supplied an explicit start; `start_set` is
                        # snapshotted before the defaulting block mutates request.range in place.
                        warmup_prefix=start_set,
                        fill_model=effective_fill_model,  # feature 151
                        benchmark_bars=benchmark_bars,  # feature 152
                        formula_fund_map=formula_fund_map,  # feature 200
                        sector_rows=sector_history.get(symbol.upper()),  # feature 217
                        seed_symbols=seed_symbols,
                        fund_cache=fund_cache,  # feature 215
                        fund_failures=fund_failures,
                    )
                else:
                    (
                        trades,
                        equity,
                        daily_eq,
                        sym_diag,
                        sym_intent,
                    ) = await self._backtest_symbol(
                        symbol=symbol,
                        range_msg=request.range,
                        fast_period=fast_period,
                        slow_period=slow_period,
                        min_conviction=min_conviction,
                        initial_equity=equity,
                        commission=commission,
                        slippage=slippage,
                        propagation_meta=propagation_meta,
                        warmup_prefix=start_set,
                        fill_model=effective_fill_model,  # feature 151
                    )
                # Buffer intent for the optional portfolio simulator.
                symbol_intents[symbol] = sym_intent
                # Buffer one per-symbol evidence cell (metrics from daily_eq[0], the symbol's own
                # start). Zero-trade cells ARE buffered — non-participation is evidence.
                if len(daily_eq) > 1:
                    cell_m = _compute_metrics(daily_eq, trades, daily_eq[0])
                    symbol_cells.append(
                        {
                            "symbol": symbol,
                            "sharpe_ratio": cell_m["sharpe_ratio"],
                            "max_drawdown": cell_m["max_drawdown"],
                            "win_rate": cell_m["win_rate"],
                            "total_return": cell_m["total_return"],
                            "total_trades": len(trades),
                            "trading_days": len(daily_eq) - 1,
                        }
                    )
                all_trades.extend(trades)
                daily_equity.extend(daily_eq)
                all_diagnostics.append(sym_diag)
            except _InsufficientData as ins:
                # FR-2: surface a structured coverage gap instead of faking flat equity.
                log.warning(
                    "backtest symbol %s insufficient data: have %d, need %d",
                    ins.symbol,
                    ins.bars_have,
                    ins.bars_need,
                )
                coverage_gaps.append(
                    analysis_pb2.CoverageGap(
                        symbol=ins.symbol,
                        timeframe=common_pb2.Timeframe.TIMEFRAME_1DAY,
                        requested_range=request.range,
                        bars_have=ins.bars_have,
                        bars_need=ins.bars_need,
                        # For a warm-up shortfall the actionable backfill span is the prefix,
                        # not the caller's window (which may be fully covered).
                        gap=ins.gap_range if ins.gap_range is not None else request.range,
                    )
                )
                continue
            except _FundamentalsUnavailable:
                log.warning(
                    "backtest refused symbol=%s strategy=%s: fundamentals unavailable — "
                    "NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE",
                    symbol,
                    request.strategy_id,
                )
                refused = analysis_pb2.SymbolDiagnostics(
                    symbol=symbol,
                    bars=[],
                    no_trade_reason=analysis_pb2.NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE,
                    bars_total=0,
                    warmup_bars=0,
                )
                refused_diags[symbol] = refused
                all_diagnostics.append(refused)
                fund_refusals += 1
                continue
            except _FundamentalsUnknown:
                log.warning(
                    "backtest symbol=%s strategy=%s: fundamentals fetch failed — not evaluated",
                    symbol,
                    request.strategy_id,
                )
                fund_unknown.append(symbol)
                continue
            except FormulaExecutionError as fe:
                # A custom-formula execution/contract error stamps FORMULA_ERROR directly here —
                # the single site that sets it (_classify_no_trade_reason never returns it).
                log.warning("backtest symbol %s formula error: %s — skipping", symbol, fe.error)
                all_diagnostics.append(
                    analysis_pb2.SymbolDiagnostics(
                        symbol=symbol,
                        bars=[],
                        no_trade_reason=analysis_pb2.NO_TRADE_REASON_FORMULA_ERROR,
                        bars_total=0,
                        warmup_bars=0,
                    )
                )
                formula_errors += 1
                if fe.code:
                    eval_failures.append((symbol, fe.code))
                continue
            except _BarFetchError:
                raise
            except Exception as e:
                code = (
                    e.code().name
                    if isinstance(e, grpc.RpcError) and callable(getattr(e, "code", None))
                    else type(e).__name__
                )
                symbol_intents.pop(symbol, None)
                log.warning(
                    "backtest symbol=%s strategy=%s not evaluated: %s (%s) trace_id=%s",
                    symbol,
                    request.strategy_id,
                    code,
                    e,
                    dict(propagation_meta).get("x-trace-id", ""),
                    exc_info=not isinstance(e, grpc.RpcError),
                )
                all_diagnostics.append(
                    analysis_pb2.SymbolDiagnostics(
                        symbol=symbol,
                        bars=[],
                        no_trade_reason=analysis_pb2.NO_TRADE_REASON_EVALUATION_FAILED,
                        bars_total=0,
                        warmup_bars=0,
                    )
                )
                eval_failures.append((symbol, code))
                continue

        # Resolve capital-allocation model: LEGACY → serial per-symbol path; PORTFOLIO → shared-pool
        # simulator. A completed run always records LEGACY or PORTFOLIO, never UNSPECIFIED.
        sizing_mode = (
            analysis_pb2.SIZING_MODE_PORTFOLIO
            if request.sizing_mode == analysis_pb2.SIZING_MODE_PORTFOLIO
            else analysis_pb2.SIZING_MODE_LEGACY
        )

        # Annualize over the real window span, not the concatenated multi-symbol curve length.
        # Order-independent, so the portfolio path reuses the same span.
        _span_seconds = request.range.end.seconds - request.range.start.seconds
        _period_years = (_span_seconds / 86_400.0) / 365.25 if _span_seconds > 0 else None

        portfolio_equity_curve: list = []
        capital_skips: list = []
        resolved_position_weight: float | None = None
        resolved_max_concurrent: int | None = None
        if sizing_mode == analysis_pb2.SIZING_MODE_PORTFOLIO:
            # Resolve sizing params once: a stored value ≤ 0 reads as the default, so a zero or
            # negative weight / max_concurrent never reaches the sim.
            resolved_position_weight = float_positive(
                self._cfg, "backtest.portfolio_position_weight", 0.10
            )
            resolved_max_concurrent = int_positive(
                self._cfg, "backtest.portfolio_max_concurrent", 9
            )
            # Cooldown days: strategy-level (uniform across symbols), resolved exactly as the
            # evaluated serial path does (servicer cooldown block); SMA path has no cooldown → 0.
            if active_definition is not None:
                port_cooldown_days = effective_cooldown_days(
                    active_definition.cooldown_days
                    if active_definition.HasField("cooldown_days")
                    else None,
                    default_cooldown_days(self._cfg),
                )
                port_exit_cooldown_days = effective_cooldown_days(
                    active_definition.exit_cooldown_days
                    if active_definition.HasField("exit_cooldown_days")
                    else None,
                    self._cfg.get_int_present("strategy.default_exit_cooldown_days", 0),
                )
            else:
                port_cooldown_days = 0
                port_exit_cooldown_days = 0
            (
                portfolio_equity_curve,
                capital_skips,
                portfolio_trades,
            ) = await self._simulate_portfolio(
                symbol_intents,
                initial_capital=initial_equity,
                position_weight=resolved_position_weight,
                max_concurrent=resolved_max_concurrent,
                commission=commission,
                slippage=slippage,
                cooldown_days=port_cooldown_days,
                exit_cooldown_days=port_exit_cooldown_days,
            )
            # Aggregate metrics come from the order-independent portfolio curve (FR-1). The
            # per-symbol evidence cells + diagnostics above stay byte-identical (FR-4/AC-5).
            _port_curve_floats = [p.equity for p in portfolio_equity_curve]
            metrics = _compute_metrics(
                _port_curve_floats, portfolio_trades, initial_equity, _period_years
            )
            agg_trades = portfolio_trades
        else:
            metrics = _compute_metrics(daily_equity, all_trades, initial_equity, _period_years)
            agg_trades = all_trades

        now = Timestamp()
        now.GetCurrentTime()

        result = analysis_pb2.BacktestResult(
            backtest_id=backtest_id,
            strategy_id=request.strategy_id,
            total_return=metrics["total_return"],
            annualized_return=metrics["annualized_return"],
            sharpe_ratio=metrics["sharpe_ratio"],
            max_drawdown=metrics["max_drawdown"],
            win_rate=metrics["win_rate"],
            total_trades=len(agg_trades),
            profit_factor=metrics["profit_factor"],
            completed_at=now,
            trades=agg_trades,
            # The effective seed (100k default when omitted) — required to interpret the
            # persisted equity curve for a historical run.
            initial_capital=initial_equity,
            # The mode actually used (never UNSPECIFIED on a completed run).
            sizing_mode=sizing_mode,
            # The effective fill model the run used (never UNSPECIFIED — normalized above), so
            # the echoed value always equals what routed the sim.
            fill_model=effective_fill_model,
        )
        # Portfolio-only outputs (empty in legacy mode — additive; a legacy run's persisted bytes
        # are unchanged apart from the new sizing_mode field 17).
        if capital_skips:
            result.capital_skips.extend(capital_skips)
        if portfolio_equity_curve:
            result.portfolio_equity_curve.extend(portfolio_equity_curve)
        # No trades + no usable curve (all insufficient, formula-failed or not evaluated) →
        # INSUFFICIENT_DATA, never a fabricated flat-equity success. A partial run stays OK.
        if (
            not all_trades
            and len(daily_equity) <= 1
            and (coverage_gaps or formula_errors or fund_refusals or fund_unknown or eval_failures)
        ):
            result.status = analysis_pb2.BACKTEST_STATUS_INSUFFICIENT_DATA
        else:
            result.status = analysis_pb2.BACKTEST_STATUS_OK
        if coverage_gaps:
            result.coverage_gaps.extend(coverage_gaps)
        if refused_diags:
            labels = await self._fundamentals_gap_labels(refused_diags, propagation_meta)
            for sym, diag in refused_diags.items():
                diag.fundamentals_gap = labels.get(
                    sym.upper(), analysis_pb2.FUNDAMENTALS_GAP_UNSPECIFIED
                )
        if all_diagnostics:  # per-bar diagnostics for every simulated symbol
            result.diagnostics.extend(all_diagnostics)
        # Flag any referenced formula that was soft-deleted (run completed on its last-saved
        # definition). Detected during the warm-up prefetch's GetFormula — no extra fetch here.
        if formula_deleted_cache:
            result.warnings.extend(formula_deleted_cache.values())
        if stamps_fingerprint and any(d is None for d in formula_digests.values()):
            result.warnings.append(_FORMULA_VERSION_WARNING)
        if seed_symbols:
            sector_warnings.append(
                sector_params.SEED_SPAN_WARNING.format(symbols=", ".join(sorted(seed_symbols)))
            )
        if sector_warnings:
            result.warnings.extend(sector_warnings)
        if fund_unknown:  # @AC-8: an outage is a rerun prompt, never a refusal
            result.warnings.extend(
                f"fundamentals fetch failed for {sym} — rerun" for sym in fund_unknown
            )
        if eval_failures:
            result.warnings.extend(
                EVAL_FAILED_WARNING.format(symbol=s, code=c) for s, c in eval_failures
            )
        # Deadline ends here so persistence always completes; no awaited state-writing call may
        # move above this disarm().
        disarm()
        self._backtests[backtest_id] = result
        self._backtests[(caller_user_id, request.strategy_id)] = result

        # The backtest range (fully set after defaulting) is stamped on the run-history row and
        # every evidence cell.
        range_start_dt = (
            request.range.start.ToDatetime() if request.range.start.seconds > 0 else None
        )
        range_end_dt = request.range.end.ToDatetime() if request.range.end.seconds > 0 else None

        # Persist per-symbol evidence cells for OK runs (the base the derived headline grade
        # aggregates over). Best-effort — a cells-flush failure never fails the run.
        if result.status == analysis_pb2.BACKTEST_STATUS_OK:
            await self._persist_symbol_cells(
                symbol_cells,
                backtest_id=backtest_id,
                strategy_id=request.strategy_id,
                fingerprint=run_fingerprint,
                range_start=range_start_dt,
                range_end=range_end_dt,
                user_id=caller_user_id,
            )

        # Grade THIS run for the run-history row only — the headline grade is derived from the
        # strategy's full evidence base below. INSUFFICIENT_DATA runs record score = None.
        score = None
        if result.status == analysis_pb2.BACKTEST_STATUS_OK:
            sharpe_weight = self._cfg.get_float("scoring.sharpe_weight", 0.4)
            drawdown_weight = self._cfg.get_float("scoring.drawdown_weight", 0.3)
            winrate_weight = self._cfg.get_float("scoring.win_rate_weight", 0.3)
            score = _score_from_result(
                request.strategy_id, result, sharpe_weight, drawdown_weight, winrate_weight
            )
        await self._persist_backtest_run(
            result,
            list(request.symbols),
            score,
            range_start=range_start_dt,
            range_end=range_end_dt,
            # Record the resolved sizing model + params (None on the legacy branch).
            position_weight=resolved_position_weight,
            max_concurrent=resolved_max_concurrent,
            user_id=caller_user_id,
        )
        # Persist full result (trades + equity + diagnostics) for OK runs only. Best-effort;
        # ordered after the summary insert so the FK (detail ⇒ listed summary) can hold.
        if result.status == analysis_pb2.BACKTEST_STATUS_OK:
            await self._persist_backtest_detail(result, user_id=caller_user_id)

        # Recompute the headline grade from the strategy's full evidence base. Best-effort;
        # ordered BEFORE the completion emit so a subscriber sees the post-run grade.
        # Feature 215 (@AC-11): a refused-only run still recomputes, so a legacy grade built on
        # the refused symbol clears; the run-level PIT cache/failures are reused.
        if result.status == analysis_pb2.BACKTEST_STATUS_OK or fund_refusals > 0:
            recompute_formulas = {
                fid: _FormulaRead(formula_fund_map.get(fid, []), d)
                for fid, d in formula_digests.items()
                if d is not None
            }
            try:
                await self._recompute_headline(
                    caller_user_id,
                    request.strategy_id,
                    fund_cache=fund_cache,
                    formula_cache=recompute_formulas,
                    failures=fund_failures,
                    meta=propagation_meta,
                )
            except _FormulaVersionUnknown as e:
                log.warning("formula version unavailable — grade unchanged: %s", e)
            except _GradeInputsUnknown as e:
                log.warning("fundamentals availability unknown — grade unchanged: %s", e)
            except Exception as e:
                log.warning("failed to recompute headline score: %s", e)

        payload2 = Struct()
        payload2.update(
            {
                "backtest_id": backtest_id,
                "total_return": result.total_return,
                "sharpe_ratio": result.sharpe_ratio,
                "max_drawdown": result.max_drawdown,
                "total_trades": result.total_trades,
            }
        )
        await self._ledger.AppendEvent(
            ledger_pb2.AppendEventRequest(
                event_type="analysis.backtest.completed",
                source_service="xstockstrat-analysis",
                stream_key=f"backtest:{backtest_id}",
                payload=payload2,
            ),
            metadata=propagation_meta,
        )

        return result

    async def _sector_definition(self, definition, symbol, propagation_meta):
        """Live-snapshot resolution (feature 217): the definition with per-sector overrides applied
        for ``symbol``'s CURRENT sector. No overrides → the same object, no RPC. A marketdata
        failure resolves to the default bucket — evaluation never fails on classification."""
        if not sector_params.has_overrides(definition):
            return definition
        sym = symbol.upper()
        now = time.monotonic()
        cache = self.__dict__.setdefault("_sector_cache", {})
        hit = cache.get(sym)
        if hit is not None and now - hit[1] < _SECTOR_CACHE_TTL_SECONDS:
            return sector_params.apply_sector(definition, hit[0])
        sector, ok = await sector_params.fetch_current_sector(
            self._marketdata, sym, propagation_meta
        )
        if ok:
            cache[sym] = (sector, now)
        return sector_params.apply_sector(definition, sector)

    async def _load_sector_history(self, symbols, range_msg, propagation_meta):
        """One batched GetSectorHistory (feature 217) for the run's symbols, rows grouped by symbol.

        Returns ``(by_symbol, error)``; on an RPC failure ``by_symbol`` is empty so every bar
        resolves to the default bucket (never fails the backtest)."""
        req = marketdata_pb2.GetSectorHistoryRequest(symbols=[s.upper() for s in symbols])
        if range_msg is not None and range_msg.HasField("end"):
            req.end.CopyFrom(range_msg.end)
        try:
            resp = await self._marketdata.GetSectorHistory(req, metadata=propagation_meta)
        except grpc.RpcError as e:
            code = e.code().name if hasattr(e, "code") and e.code() else "UNKNOWN"
            log.warning("GetSectorHistory failed (%s); per-sector overrides use defaults", code)
            return {}, code
        by_symbol: dict[str, list] = {}
        for row in resp.rows:
            by_symbol.setdefault(row.symbol, []).append(row)
        return by_symbol, None

    async def _fetch_bars_paged(self, symbol, range_msg, propagation_meta):
        """Fetch every bar in ``range_msg``, following marketdata's pagination (feature 071).

        Both engine paths previously issued a single un-paged ``GetBars``, which marketdata
        serves with ``pageSize := 500`` and ``ORDER BY time ASC LIMIT`` — so any range wider
        than 500 bars silently lost its **newest** bars.

        Safety properties (a partial series must never be returned silently):
        - **Strict cursor monotonicity.** A page with no bar strictly newer than the last one
          seen raises when a token was sent **and** the response re-issues a non-empty token
          (marketdata falls back to ``cursor = start`` on an unparseable page token, re-serving
          the identical page); with an empty response token it is EOF.
        - **Page cap.** ``_MAX_BAR_PAGES`` bounds the loop. Exhausting it raises.

        A full page with an empty ``next_page_token`` is genuine EOF, not a lost tail:
        marketdata queries ``LIMIT pageSize+1`` and only sets a token when it saw the extra
        row, so it cannot both fill a page and forget the cursor.
        """
        bars: list = []
        page_token = ""
        last_seen = None

        for _ in range(_MAX_BAR_PAGES):
            resp = await self._marketdata.GetBars(
                marketdata_pb2.GetBarsRequest(
                    symbol=symbol,
                    timeframe="1d",  # canonical: matches the backfill path's stored "1d" bars
                    timeframe_enum=common_pb2.Timeframe.TIMEFRAME_1DAY,
                    range=range_msg,
                    page=common_pb2.PageRequest(page_size=_BAR_PAGE_SIZE, page_token=page_token),
                ),
                metadata=propagation_meta,
            )
            page = list(resp.bars)

            fresh = [
                b for b in page if last_seen is None or (b.time.seconds, b.time.nanos) > last_seen
            ]
            if not fresh:
                # `page_token` is still the token just sent: a sent token answered by a re-issued
                # token is a re-served page (raise); any other empty-of-fresh page is EOF.
                if page_token and resp.page.next_page_token:
                    raise _BarFetchError(
                        f"{symbol}: page_token {page_token!r} added no newer bar and "
                        f"re-issued a cursor ({len(bars)} bars so far) "
                        "— refusing to return a truncated series"
                    )
                return bars

            bars.extend(fresh)
            newest = fresh[-1].time
            last_seen = (newest.seconds, newest.nanos)

            page_token = resp.page.next_page_token
            if not page_token:
                return bars

        raise _BarFetchError(
            f"{symbol}: bar pagination exceeded {_MAX_BAR_PAGES} pages "
            f"({len(bars)} bars so far) — refusing to return a truncated series"
        )

    async def _resolve_prefixed_bars(self, symbol, range_msg, required_prefix, propagation_meta):
        """Fetch bars with `required_prefix` bars of pre-window history (feature 071).

        Returns ``(bars, trade_start_idx)`` where ``bars[trade_start_idx]`` is the first bar
        inside the caller's window. Indicators are computed over the whole list so they are
        already warm at that bar; the engine simulates only from ``trade_start_idx`` onward, so
        no trade can open before `start` and the prefix is pure seeding.

        The fetched prefix is truncated to **exactly** `required_prefix` bars. That is what makes
        `prefix_calendar_days`' bars→days conversion sizing-only: an over-estimate is discarded
        deterministically here, and an under-estimate raises below. The conversion can therefore
        never quietly change a result — only over-fetch or report.
        """
        if required_prefix <= 0:
            return await self._fetch_bars_paged(symbol, range_msg, propagation_meta), 0

        prefix_days = warmup.prefix_calendar_days(required_prefix)
        prefixed = common_pb2.TimeRange()
        prefixed.CopyFrom(range_msg)
        prefixed.start.seconds = max(0, range_msg.start.seconds - prefix_days * 86_400)
        prefixed.start.nanos = 0

        bars = await self._fetch_bars_paged(symbol, prefixed, propagation_meta)

        window_start = range_msg.start.seconds
        available = 0
        for bar in bars:
            if bar.time.seconds >= window_start:
                break
            available += 1

        if available < required_prefix:
            gap = common_pb2.TimeRange()
            gap.start.CopyFrom(prefixed.start)
            gap.end.CopyFrom(range_msg.start)
            raise _InsufficientData(symbol, available, required_prefix, gap_range=gap)

        # Discard the surplus so the anchor is a deterministic function of (definition, start).
        return bars[available - required_prefix :], required_prefix

    async def _backtest_symbol(
        self,
        symbol,
        range_msg,
        fast_period,
        slow_period,
        min_conviction,
        initial_equity,
        commission,
        slippage,
        propagation_meta=(),
        *,
        warmup_prefix: bool = False,
        fill_model=analysis_pb2.FILL_MODEL_SAME_BAR_CLOSE,
    ):
        """Run SMA crossover backtest for a single symbol.

        Returns (trades, final_equity, daily_equity, diagnostics, intents).
        ``fill_model`` (feature 151) selects same-bar-close (legacy) vs next-bar-open execution;
        it defaults to legacy so existing callers/tests are byte-for-byte unchanged.
        """

        # 1. Fetch OHLCV bars (paged, plus a pre-window prefix when the caller supplied an explicit
        # start). The legacy engine's binding lookback is slow_period.
        required_prefix = (
            warmup.builtin_lookback_bars("SMA", {"period": slow_period}) if warmup_prefix else 0
        )
        bars, trade_start_idx = await self._resolve_prefixed_bars(
            symbol, range_msg, required_prefix, propagation_meta
        )
        if len(bars) < slow_period + 2:
            log.warning(
                "symbol %s has insufficient bars (%d < %d)", symbol, len(bars), slow_period + 2
            )
            raise _InsufficientData(symbol, len(bars), slow_period + 2)

        closes = [b.close for b in bars]

        # 2. Compute fast and slow SMAs via indicators service
        fast_resp = await self._indicators.ComputeIndicator(
            indicators_pb2.ComputeIndicatorRequest(
                indicator="SMA",
                values=closes,
                params={"period": float(fast_period)},
                symbol=symbol,
                timeframe="1d",
            ),
            metadata=propagation_meta,
        )
        slow_resp = await self._indicators.ComputeIndicator(
            indicators_pb2.ComputeIndicatorRequest(
                indicator="SMA",
                values=closes,
                params={"period": float(slow_period)},
                symbol=symbol,
                timeframe="1d",
            ),
            metadata=propagation_meta,
        )

        def _core():
            # Tail-align SMA maps: ComputeIndicator omits warm-up rows without preserving indices,
            # so map the shortened result back onto the bars (same helper as the evaluator path).
            n = len(bars)
            fast_values = {
                i: v
                for i, v in enumerate(align_indicator_points(fast_resp.result, n)["value"])
                if v is not None
            }
            slow_values = {
                i: v
                for i, v in enumerate(align_indicator_points(slow_resp.result, n)["value"])
                if v is not None
            }

            # The backtest score is technical-only — no newsletter-signal fetch or blend. It is
            # a queue ranking axis, never an input to a strategy's internal score.

            # Warm-up = first bar where BOTH SMAs are resolved.
            warmup_bars = max(min(fast_values, default=n - 1), min(slow_values, default=n - 1))
            # warmup_bars indexes the fetched series (may carry a pre-window prefix); report it
            # relative to the first in-window bar. On an unprefixed run (k == 0) this is a no-op.
            warmup_bars = max(0, warmup_bars - trade_start_idx)

            # One diagnostic row per bar, iterated independently of the trade loop (from index 1)
            # so bar 0 is captured. Present-only indicators map.
            diags = []
            for i in range(trade_start_idx, n):
                indicators = {}
                if i in fast_values:
                    indicators["sma_fast"] = fast_values[i]
                if i in slow_values:
                    indicators["sma_slow"] = slow_values[i]
                diags.append(
                    _build_bar_diagnostic(
                        symbol=symbol,
                        bar_index=i - trade_start_idx,
                        bar=bars[i],
                        indicators=indicators,
                        signal_score=0.0,
                        conviction=0.0,
                        action=analysis_pb2.BAR_ACTION_HOLD_FLAT,
                        warmup=False,
                    )
                )

            # 4. Simulate trades bar by bar (shared deferred-execution state machine; SMA has no
            # cooldown, so it passes 0/0 gates — byte-identical to legacy inline blocks same-bar).
            state = SimState(equity=initial_equity)
            # daily_equity[j] pairs 1:1 with diags[j]. Unprefixed (k==0): index 0 is the bar-0 seed;
            # prefixed: bar k is the first simulated bar with no separate seed row (else drift).
            daily_equity = [state.equity] if trade_start_idx == 0 else []
            # Per-in-window-bar signal intent (independent of position/capital), consumed by the
            # portfolio simulator; the legacy return/flow below is unchanged.
            intents: list[BarIntent] = []
            buy_threshold = scoring.buy_threshold(min_conviction)
            sell_threshold = scoring.sell_threshold()

            for i in range(max(1, trade_start_idx), n):
                bar = bars[i]
                price = bar.close

                # (A) Execute any pending fill due THIS bar BEFORE the warm-up continue, so it is
                # never skipped. Inert in same-bar mode (state.pending is always None here).
                action = _apply_fill(state, bars, i, fill_model, commission, slippage, symbol, 0, 0)

                # Skip until both SMAs are available (these are warm-up bars — labelled below)
                if i not in fast_values or i not in slow_values:
                    if (
                        action is not None
                    ):  # unreachable in practice; keep the loop the sole diag writer
                        diags[i - trade_start_idx].action = action
                    daily_equity.append(state.equity + state.position * price)
                    intents.append(BarIntent(bar.time, price, False, False, 0.0))
                    continue

                prev_fast = fast_values.get(i - 1)
                prev_slow = slow_values.get(i - 1)
                curr_fast = fast_values[i]
                curr_slow = slow_values[i]

                if prev_fast is None or prev_slow is None:
                    if action is not None:
                        diags[i - trade_start_idx].action = action
                    daily_equity.append(state.equity + state.position * price)
                    intents.append(BarIntent(bar.time, price, False, False, 0.0))
                    continue

                # Technical signal: +1 (bullish crossover), -1 (bearish crossover), 0 (no change)
                if prev_fast <= prev_slow and curr_fast > curr_slow:
                    tech_signal = 1.0
                elif prev_fast >= prev_slow and curr_fast < curr_slow:
                    tech_signal = -1.0
                else:
                    tech_signal = 0.0

                # Technical-only conviction: the pure-technical mapping (-1→0, 0→0.5, +1→1) with no
                # newsletter-signal blend.
                combined = tech_signal * 0.5 + 0.5
                diags[i - trade_start_idx].signal_score = 0.0
                diags[i - trade_start_idx].conviction = combined
                # Signal intent, independent of the position/capital gate below
                intents.append(
                    BarIntent(
                        bar.time,
                        price,
                        combined >= buy_threshold,
                        combined <= sell_threshold,
                        combined,
                    )
                )
                # (B) Detect a new signal → queue a pending fill; (C) execute it if due this bar
                # (same-bar mode). Next-bar mode defers the fill to (A) next iteration.
                _set_pending(
                    state, i, combined >= buy_threshold, combined <= sell_threshold, fill_model
                )
                action2 = _apply_fill(
                    state, bars, i, fill_model, commission, slippage, symbol, 0, 0
                )
                if action2 is not None:
                    action = action2

                bar_action = (
                    action
                    if action is not None
                    else (
                        analysis_pb2.BAR_ACTION_HOLD_LONG
                        if state.position > 0.0
                        else analysis_pb2.BAR_ACTION_HOLD_FLAT
                    )
                )
                diags[i - trade_start_idx].action = bar_action
                daily_equity.append(state.equity + state.position * price)

            # Close any open position at last bar price
            if state.position > 0.0 and bars:
                last_bar = bars[-1]
                fill_price = last_bar.close * (1 - slippage)
                proceeds = state.position * fill_price * (1 - commission)
                pnl = proceeds - (state.position * state.entry_price * (1 + commission))
                now_ts = Timestamp()
                now_ts.CopyFrom(last_bar.time)
                entry_ts2 = Timestamp()
                entry_ts2.CopyFrom(state.entry_time)
                state.trades.append(
                    analysis_pb2.TradeRecord(
                        symbol=symbol,
                        side="long",
                        qty=state.position,
                        entry_price=state.entry_price,
                        exit_price=fill_price,
                        pnl=pnl,
                        entry_time=entry_ts2,
                        exit_time=now_ts,
                    )
                )
                state.equity += proceeds
                daily_equity[-1] = state.equity
                # The forced close labels the last bar an exit (AC-3)
                diags[-1].action = analysis_pb2.BAR_ACTION_EXIT_LONG

            symbol_diag = _finalize_symbol_diagnostics(
                symbol, diags, warmup_bars, state.trades, daily_equity
            )
            # intents is the additive 5th element; legacy callers ignore it.
            return state.trades, state.equity, daily_equity, symbol_diag, intents

        return await self._compute.run(_core)

    async def _load_benchmark_bars(
        self,
        definition,
        range_msg,
        formula_warmup_cache,
        propagation_meta,
        warmup_prefix: bool,
    ):
        """Feature 152 — preload bars for every distinct ``source_symbol`` referenced by a
        component, each fetched over the same window plus its own warmup prefix (so the
        benchmark indicator/formula is warmed from before ``start`` exactly like the
        evaluated symbol — the reproducible-window guarantee).

        Returns ``{source_symbol: [bars]}`` or ``None`` when no component sets a
        ``source_symbol`` (the common case — the evaluate path then skips all benchmark
        work). A benchmark warmup shortfall propagates as ``_InsufficientData(source_symbol,
        …)`` so the caller reports a ``CoverageGap`` naming the benchmark.
        """
        source_symbols = sorted({c.source_symbol for c in definition.components if c.source_symbol})
        if not source_symbols:
            return None
        out: dict = {}
        for sym in source_symbols:
            # Slice the definition to this symbol's components (keep the rules) so warmup sizes on
            # the benchmark's own components; the ref-walk tolerates missing non-benchmark refs.
            sliced = analysis_pb2.StrategyDefinition()
            sliced.CopyFrom(definition)
            del sliced.components[:]
            sliced.components.extend(c for c in definition.components if c.source_symbol == sym)
            required_prefix = (
                warmup.required_prefix_bars(sliced, formula_warmup_cache) if warmup_prefix else 0
            )
            bars, _trade_start_idx = await self._resolve_prefixed_bars(
                sym, range_msg, required_prefix, propagation_meta
            )
            out[sym] = bars
        return out

    async def _load_fundamentals(
        self,
        symbol,
        definition,
        propagation_meta,
        *,
        sem=None,
        cache=None,
        formula_fund_map=None,
        failures=None,
    ):
        """Feature 198 — preload the evaluated symbol's point-in-time fundamentals filings for a
        backtest/live/readiness/opportunities evaluation, or ``None`` when the definition references
        no fundamental operand (the common case — the evaluator then skips all fundamental work).

        The full filing history is fetched (``as_of_date`` / ``range`` left open): the evaluator's
        per-bar ``filed_date < bar_date`` carry-forward (``_fundamental_as_of_series``) is the sole
        no-look-ahead authority, so clipping the RPC window would drop an older filing that must
        still carry forward into the early part of the window. ``sem`` bounds fetch concurrency on
        the read-path fan-out; ``cache`` (keyed by symbol) dedups a symbol's history across an
        opportunities/readiness compute pass. A fetch failure degrades to ``[]`` (every fundamental
        leaf reads ``None`` → hold), never aborting the evaluation.

        The single chokepoint every consumer (backtest/live/readiness/opportunities) routes through,
        so the ``analysis.backtest.fundamentals.enabled`` kill-switch (default OFF) is enforced here
        once: disabled ⇒ ``None`` (the operand reads all-``None`` → hold on every surface)."""
        # feature 201: the backtest evaluator defaults a fundamentals-FORMULA operand's data channel
        # to this PIT list, so a formula-only strategy must load here too — not just a 198 operand.
        if not (
            _definition_has_fundamental(definition)
            or _definition_wants_fundamentals_formula(definition, formula_fund_map or {})
        ):
            return None
        if not self._cfg.get_bool("backtest.fundamentals.enabled", False):
            return None
        if cache is not None and symbol in cache:
            return cache[symbol]
        try:
            if sem is not None:
                async with sem:
                    out = await _fetch_historical_fundamentals_paged(
                        self._marketdata, symbol, propagation_meta
                    )
            else:
                out = await _fetch_historical_fundamentals_paged(
                    self._marketdata, symbol, propagation_meta
                )
        except Exception as e:  # noqa: BLE001 — fundamentals fetch is best-effort (degrade to hold)
            log.warning("GetHistoricalFundamentals fetch failed for %s: %s", symbol, e)
            _record_pit_failure(failures, symbol, e)
            out = []
        # Deployable observability (fundamentals_history is usually checked via SQL): periods loaded
        # + per-metric non-None counts, so an operator sees what PIT data actually feeds the rule.
        present = {
            m: sum(1 for p in out if p.values.get(m) is not None)
            for m in sorted(_FUNDAMENTAL_METRICS)
        }
        log.debug(
            "PIT fundamentals loaded symbol=%s periods=%d present=%s", symbol, len(out), present
        )
        if cache is not None:
            cache[symbol] = out
        return out

    async def _formula_fundamentals(
        self,
        definition,
        propagation_meta,
        *,
        cache=None,
        failures=None,
        warmups=None,
        digests=None,
    ):
        """Feature 200 — build ``{formula_id: [FundamentalMetric enum int]}`` for the definition's
        custom-formula components that declare fundamentals inputs, via one ``GetFormula`` per
        distinct formula id (``cache`` dedups across a pass — mirrors ``_load_fundamentals``'s
        cache). An empty result means the definition has no fundamentals-formula operand. A
        refused ``GetFormula`` (NOT_FOUND/PERMISSION_DENIED) is "not a fundamentals formula" and
        records no failure; an outage records UNKNOWN. Either caches ``[]``. When ``warmups`` is
        given, each fetched formula's declared ``warmup_period`` is recorded in it (feature 341),
        and when ``digests`` is given, every visited formula's ``_formula_digest`` (feature 327)."""
        out: dict[str, list] = {}
        for comp in definition.components:
            if comp.kind != analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA or not comp.formula_id:
                continue
            fid = comp.formula_id
            if fid in out:
                continue
            if cache is not None and fid in cache:
                metrics, digest = cache[fid]
            else:
                try:
                    formula = await self._indicators.GetFormula(
                        indicators_pb2.GetFormulaRequest(formula_id=fid),
                        metadata=propagation_meta,
                    )
                    metrics = [int(m) for m in getattr(formula, "fundamental_inputs", [])]
                    digest = _formula_digest(formula)
                    if warmups is not None:
                        warmups[fid] = int(getattr(formula, "warmup_period", 0) or 0)
                except grpc.RpcError as e:
                    metrics = []
                    digest = _UNREADABLE if _rpc_code(e) in UNREADABLE_FORMULA_CODES else None
                    if failures is not None and _rpc_code(e) not in UNREADABLE_FORMULA_CODES:
                        failures[("formula", fid)] = Availability.UNKNOWN
                if cache is not None:
                    cache[fid] = _FormulaRead(metrics, digest)
            if digests is not None:
                digests[fid] = digest
            if metrics:
                out[fid] = metrics
        return out

    async def _load_fundamentals_snapshot(
        self,
        definition,
        symbol,
        propagation_meta,
        formula_fund_map,
        *,
        sem=None,
        cache=None,
        failures=None,
    ):
        """Feature 200 — snapshot fundamentals for a fundamentals-only formula on a NON-backtest
        surface (live/screener/readiness/opportunities/GetIndicatorSeries): the current marketdata
        ``GetFundamentals`` row lowered into a **one-element** ``[FundamentalPeriod]`` with a
        ``filed_date`` sentinel strictly before every bar, so the evaluator's epoch broadcast
        spreads it across all bars as one degenerate epoch (one code shape, PIT + snapshot).

        Reads the **same** ``analysis.backtest.fundamentals.enabled`` gate as the PIT loader (one
        key, two enforcement sites — design § Gate). ``None`` when the definition has no
        fundamentals-formula operand or the gate is off. ``sem``/``cache`` bound + dedup the
        per-symbol fetch (@AC-5 feature-176). Kept **separate** from ``_load_fundamentals`` so a
        co-occurring feature-198 single-metric operand stays PIT (C-16 PRESERVE @feature-198)."""
        if not _definition_wants_fundamentals_formula(definition, formula_fund_map):
            return None
        if not self._cfg.get_bool("backtest.fundamentals.enabled", False):
            return None
        if cache is not None and symbol in cache:
            return cache[symbol]
        req = marketdata_pb2.GetFundamentalsRequest(symbol=symbol)
        try:
            if sem is not None:
                async with sem:
                    resp = await self._marketdata.GetFundamentals(req, metadata=propagation_meta)
            else:
                resp = await self._marketdata.GetFundamentals(req, metadata=propagation_meta)
            out = _snapshot_periods(resp)
        except Exception as e:  # noqa: BLE001 — snapshot fetch is best-effort (degrade to hold)
            log.warning("GetFundamentals snapshot fetch failed for %s: %s", symbol, e)
            _record_snapshot_failure(failures, symbol, e)
            out = []
        if cache is not None:
            cache[symbol] = out
        return out

    async def _load_benchmark_bars_windowed(
        self, definition, range_msg, propagation_meta, *, cache=None, sem=None
    ):
        """Feature 152 — benchmark (source_symbol) bars for the readiness / opportunities
        surfaces, fetched over the SAME fixed window as the evaluated symbol (those surfaces
        use a plain lookback with no warm-up prefix, so the benchmark matches — no
        prefix-widening here, unlike the backtest ``_load_benchmark_bars``).

        ``cache`` dedups benchmark loads across an opportunities compute pass — one VOO fetch
        for every evaluated symbol that references it. ``sem`` bounds fetch concurrency
        (feature 141's ``_bars_fetch_sem``). A failed fetch caches ``[]`` (→ the benchmark
        reads as a gap → hold), never raising. Returns ``{source_symbol: [bars]}`` or ``None``.
        """
        source_symbols = sorted({c.source_symbol for c in definition.components if c.source_symbol})
        if not source_symbols:
            return None
        out: dict = {}
        for sym in source_symbols:
            if cache is not None and sym in cache:
                bars = cache[sym]
            else:
                try:
                    if sem is not None:
                        async with sem:
                            bars = await self._fetch_bars_paged(sym, range_msg, propagation_meta)
                    else:
                        bars = await self._fetch_bars_paged(sym, range_msg, propagation_meta)
                except Exception as e:  # noqa: BLE001 — benchmark fetch is best-effort
                    log.warning("benchmark bars fetch failed for %s: %s", sym, e)
                    bars = []
                if cache is not None:
                    cache[sym] = bars
            if bars:
                out[sym] = bars
        return out or None

    async def _benchmark_series_bars(self, comp, times, evaluator, propagation_meta):
        """Feature 152 — fetch a single benchmark component's bars for GetIndicatorSeries,
        covering the caller's chart window (``times``) widened by that component's warmup
        (builtin lookback or the declared formula ``warmup_period`` via
        ``evaluator.declared_formula_warmups``). Best-effort: on any fetch error return ``[]``
        so the chart degrades to a warm-up/gap head rather than failing the component."""
        if not times:
            return []
        sliced = analysis_pb2.StrategyDefinition(
            components=[comp],
            entry_rule=json.dumps({"fn": ">", "lhs": comp.ref_name, "rhs": 0}),
        )
        formula_cache = await evaluator.declared_formula_warmups(sliced)
        required_prefix = warmup.required_prefix_bars(sliced, formula_cache)
        extra_days = warmup.prefix_calendar_days(required_prefix) if required_prefix else 0
        range_msg = common_pb2.TimeRange()
        range_msg.start.seconds = max(0, times[0].seconds - extra_days * 86_400)
        range_msg.end.CopyFrom(times[-1])
        try:
            return await self._fetch_bars_paged(comp.source_symbol, range_msg, propagation_meta)
        except Exception as e:  # noqa: BLE001 — chart benchmark fetch is best-effort
            log.warning(
                "GetIndicatorSeries benchmark fetch failed for %s: %s", comp.source_symbol, e
            )
            return []

    async def _fundamentals_gap_labels(self, symbols, propagation_meta) -> dict[str, int]:
        """Best-effort ETF / not-ETF label for refused symbols (FR-11): cache-only on marketdata,
        and any failure returns ``{}`` so the label never affects the refusal itself."""
        try:
            resp = await self._marketdata.GetEtfFlags(
                marketdata_pb2.GetEtfFlagsRequest(symbols=sorted(symbols)),
                metadata=propagation_meta,
            )
        except Exception as e:  # noqa: BLE001 — label is best-effort
            log.warning("GetEtfFlags failed for %s: %s", sorted(symbols), e)
            return {}
        out: dict[str, int] = {}
        for flag in resp.flags:
            if not flag.HasField("is_etf"):
                gap = analysis_pb2.FUNDAMENTALS_GAP_UNSPECIFIED
            elif flag.is_etf:
                gap = analysis_pb2.FUNDAMENTALS_GAP_ETF
            else:
                gap = analysis_pb2.FUNDAMENTALS_GAP_NOT_ETF
            out[flag.symbol.upper()] = gap
        return out

    async def _label_fundamentals_skip_rows(self, items, propagation_meta) -> None:
        """Stamp the best-effort ETF label into each ``(symbol, readiness_json)`` of a skip row (one
        GetEtfFlags call); an unknown label leaves the key absent ("fundamentals unavailable")."""
        if not items:
            return
        labels = await self._fundamentals_gap_labels({sym for sym, _ in items}, propagation_meta)
        for sym, readiness in items:
            label = labels.get(sym.upper(), analysis_pb2.FUNDAMENTALS_GAP_UNSPECIFIED)
            if label:
                readiness["fundamentals_gap"] = label

    async def _backtest_symbol_evaluated(
        self,
        symbol,
        range_msg,
        definition,
        initial_equity,
        commission,
        slippage,
        propagation_meta=(),
        formula_warmup_cache=None,
        *,
        warmup_prefix: bool = False,
        fill_model=analysis_pb2.FILL_MODEL_SAME_BAR_CLOSE,
        benchmark_bars=None,
        formula_fund_map=None,
        sector_rows=None,
        seed_symbols=None,
        fund_cache=None,
        fund_failures=None,
    ):
        """Run a stored/inline StrategyDefinition for one symbol via the shared evaluator.

        Drives entry/exit from StrategyEvaluator decisions (backtest/live parity).
        Returns (trades, final_equity, daily_equity, diagnostics, intents).
        ``fill_model`` (feature 151) selects same-bar-close (legacy) vs next-bar-open execution;
        defaults to legacy so existing callers/tests are byte-for-byte unchanged.
        """
        # Paged, plus a pre-window prefix when the caller supplied an explicit start.
        # Declared (never observed) — see app/services/warmup.py.
        required_prefix = (
            warmup.required_prefix_bars(definition, formula_warmup_cache) if warmup_prefix else 0
        )
        bars, trade_start_idx = await self._resolve_prefixed_bars(
            symbol, range_msg, required_prefix, propagation_meta
        )
        if len(bars) < 2:
            log.warning("symbol %s has insufficient bars (%d)", symbol, len(bars))
            raise _InsufficientData(symbol, len(bars), 2)

        # Batch backtest path: SERIAL component assembly (component_sem=None).
        evaluator = StrategyEvaluator(
            self._indicators, propagation_meta, component_sem=None, raise_unreadable=True
        )
        # Per-symbol point-in-time fundamentals (feature 198/201) — a 198 operand or a fundamentals
        # formula (routed via formula_fund_map) loads the PIT list; else None. T+1 carry-forward.
        fundamentals = await self._load_fundamentals(
            symbol,
            definition,
            propagation_meta,
            formula_fund_map=formula_fund_map,
            cache=fund_cache,
            failures=fund_failures,
        )
        # Feature 215 (FR-2): judge availability over the in-window bars only; backtest has no
        # DISABLED state (GetHistoricalFundamentals is ungated).
        avail = assess(
            definition,
            formula_fund_map or {},
            [_bar_date(b) for b in bars[trade_start_idx:]],
            symbol=symbol,
            pit=fundamentals,
            snap=None,
            failures=fund_failures or {},
            gate_enabled=self._cfg.get_bool("backtest.fundamentals.enabled", False),
        )
        if avail is Availability.UNAVAILABLE:
            raise _FundamentalsUnavailable(symbol)
        if avail is Availability.UNKNOWN:
            raise _FundamentalsUnknown(symbol)
        # Capture the computed component series for diagnostics. benchmark_bars (preloaded once
        # per run, shared across symbols) resolve source_symbol components via the evaluator.
        # formula_fund_map (feature 200) routes fundamentals-only formulas onto the fundamentals
        # channel; backtest is PIT, so the data itself is the PIT `fundamentals` list (no snapshot).
        # Feature 217: per-bar as-of sector from the run's one GetSectorHistory snapshot.
        sectors = None
        if sector_params.has_overrides(definition):
            sectors, used_seed = sector_params.sector_by_bar(sector_rows or [], bars)
            if used_seed and seed_symbols is not None:
                seed_symbols.add(symbol)
        decisions, component_series = await evaluator.evaluate_with_series(
            definition,
            bars,
            None,
            benchmark_bars,
            fundamentals,
            formula_fund_map or {},
            sector_by_bar=sectors,
        )

        n = len(bars)
        warmup_bars_full = await self._compute_evaluated_warmup(
            definition, component_series, n, formula_warmup_cache, propagation_meta
        )

        def _core():
            # That index is into the fetched series (may carry a pre-window prefix); report it
            # relative to the first in-window bar. On an unprefixed run (k == 0) this is a no-op.
            warmup_bars = max(0, warmup_bars_full - trade_start_idx)

            # Per-bar diagnostics (independent of the trade loop → bar 0 captured). Present-only
            # indicators map, dropping the redundant "<ref>.value" alias.
            diags = []
            for i in range(trade_start_idx, n):
                indicators = {
                    key: series[i]
                    for key, series in component_series.items()
                    if not key.endswith(".value") and i < len(series) and series[i] is not None
                }
                diags.append(
                    _build_bar_diagnostic(
                        symbol=symbol,
                        bar_index=i - trade_start_idx,
                        bar=bars[i],
                        indicators=indicators,
                        signal_score=0.0,  # evaluator path carries no newsletter signals (FR-4a)
                        conviction=decisions[i].conviction,
                        action=analysis_pb2.BAR_ACTION_HOLD_FLAT,
                        warmup=False,
                    )
                )

            # Shared deferred-execution state machine (byte-identical to legacy inline blocks in
            # same-bar mode); _apply_fill is the sole opener/closer.
            state = SimState(equity=initial_equity)
            # daily_equity[j] pairs 1:1 with diags[j]. Unprefixed (k==0): index 0 is the bar-0 seed;
            # prefixed: bar k is the first simulated bar with no separate seed row (else drift).
            daily_equity = [state.equity] if trade_start_idx == 0 else []
            # Per-in-window-bar signal intent (independent of position/cooldown/capital), consumed
            # only by the portfolio simulator; the legacy return/flow below is unchanged.
            intents: list[BarIntent] = []

            # Re-entry cooldown: ephemeral per-RunBacktest state — last_exit_time is a plain local,
            # never persisted to analysis.strategy_cooldowns, so two runs can't cross-contaminate.
            cooldown_days = effective_cooldown_days(
                definition.cooldown_days if definition.HasField("cooldown_days") else None,
                default_cooldown_days(self._cfg),
            )
            # Exit cooldown (min holding period), ephemeral per-RunBacktest state. A configured 0
            # is legitimate (no minimum hold).
            exit_cooldown_days = effective_cooldown_days(
                definition.exit_cooldown_days
                if definition.HasField("exit_cooldown_days")
                else None,
                self._cfg.get_int_present("strategy.default_exit_cooldown_days", 0),
            )

            for i in range(max(1, trade_start_idx), n):
                bar = bars[i]
                price = bar.close
                decision = decisions[i]
                # Signal intent, independent of the position/cooldown/capital gate below
                intents.append(
                    BarIntent(
                        bar.time,
                        price,
                        decision.entry,
                        decision.exit,
                        decision.conviction,
                    )
                )
                # (A) Execute a pending fill due this bar; inert in same-bar mode. Cooldown pins
                # to the fill-bar time in _apply_fill (byte-identical to legacy when signal==fill).
                action = _apply_fill(
                    state,
                    bars,
                    i,
                    fill_model,
                    commission,
                    slippage,
                    symbol,
                    cooldown_days,
                    exit_cooldown_days,
                )
                # (B) Detect this bar's signal → queue a pending fill; (C) execute if due this bar.
                # cooldown gate lives in _apply_fill, which rejects a cooldown-blocked fill.
                _set_pending(state, i, decision.entry, decision.exit, fill_model)
                action2 = _apply_fill(
                    state,
                    bars,
                    i,
                    fill_model,
                    commission,
                    slippage,
                    symbol,
                    cooldown_days,
                    exit_cooldown_days,
                )
                if action2 is not None:
                    action = action2

                bar_action = (
                    action
                    if action is not None
                    else (
                        analysis_pb2.BAR_ACTION_HOLD_LONG
                        if state.position > 0.0
                        else analysis_pb2.BAR_ACTION_HOLD_FLAT
                    )
                )
                diags[i - trade_start_idx].action = bar_action
                daily_equity.append(state.equity + state.position * price)

            # Close any open position at the last bar price
            if state.position > 0.0 and bars:
                last_bar = bars[-1]
                fill_price = last_bar.close * (1 - slippage)
                proceeds = state.position * fill_price * (1 - commission)
                pnl = proceeds - (state.position * state.entry_price * (1 + commission))
                now_ts = Timestamp()
                now_ts.CopyFrom(last_bar.time)
                entry_ts2 = Timestamp()
                entry_ts2.CopyFrom(state.entry_time)
                state.trades.append(
                    analysis_pb2.TradeRecord(
                        symbol=symbol,
                        side="long",
                        qty=state.position,
                        entry_price=state.entry_price,
                        exit_price=fill_price,
                        pnl=pnl,
                        entry_time=entry_ts2,
                        exit_time=now_ts,
                    )
                )
                state.equity += proceeds
                daily_equity[-1] = state.equity
                diags[-1].action = analysis_pb2.BAR_ACTION_EXIT_LONG

            symbol_diag = _finalize_symbol_diagnostics(
                symbol, diags, warmup_bars, state.trades, daily_equity
            )
            # intents is the additive 5th element; legacy callers ignore it.
            return state.trades, state.equity, daily_equity, symbol_diag, intents

        return await self._compute.run(_core)

    async def _simulate_portfolio(
        self,
        symbol_intents: dict[str, list["BarIntent"]],
        initial_capital: float,
        position_weight: float,
        max_concurrent: int,
        commission: float,
        slippage: float,
        cooldown_days: int,
        exit_cooldown_days: int,
    ):
        """Feature 150: portfolio sizing — one shared cash pool, concurrent positions, one equity
        curve. Consumes the per-symbol signal intent already built in-process by the simulators
        (adds NO new gRPC/DB edge, reuses their fetched bars). Returns
        ``(portfolio_equity_curve, capital_skips, portfolio_trades)``.

        Design contract (design.md / implementation-spec Step 5):
        - Shared calendar = union of every symbol's intent timestamps, ascending.
        - Mark-to-market a symbol with no bar on a union date at its **last on-or-before** close
          (forward-fill — provably past-only, no look-ahead). A terminal/held symbol freezes at its
          last close; never a synthetic sell.
        - Per union date, ascending: process EXITS first (free cash), then entry-intent symbols not
          already held, ordered by **symbol ASC** (documented-arbitrary deterministic tiebreak given
          binary conviction), opening each while ``len(positions) < max_concurrent`` AND
          ``cash >= position_weight * initial_capital``; else record a ``PortfolioCapitalSkip`` and
          open nothing (FR-5/AC-6 — never a zero-sized fill).
        - Cooldown parity (FR-6): reuse ``effective_cooldown_days`` + ``is_cooldown_active`` against
          **portfolio-local** ephemeral per-symbol last-exit / entry anchors (never touches
          ``analysis.strategy_cooldowns``). Gate order per entry: cooldown first, capital second;
          mutate anchors only on an actual fill.
        - Per-bar equity = ``cash + Σ(shares × marked-to-market close)`` over open positions (AC-2).
        - Terminal policy: on the final union date, force-close every open position at its
          last-known close (realized semantics, matching the serial forced-close), one
          ``TradeRecord`` per close.

        v1 caveats (design Open Risks, kept as inline documentation):
        - Forward-filling a halted/missing symbol holds equity flat then jumps, so a mid-gap
          ``max_drawdown`` is understated — legacy-realized parity is chosen over gap fidelity here.
        - The symbol-ASC entry tiebreak is a systematic bias, not neutral.
        """

        def _core():
            # Build per-symbol close/intent maps keyed by tz-aware-UTC datetime + union calendar.
            close_maps: dict[str, dict[datetime, float]] = {}
            intent_maps: dict[str, dict[datetime, BarIntent]] = {}
            all_dts: set[datetime] = set()
            for sym, sym_intents in symbol_intents.items():
                cmap: dict[datetime, float] = {}
                imap: dict[datetime, BarIntent] = {}
                for it in sym_intents:
                    d = it.timestamp.ToDatetime(tzinfo=UTC)
                    cmap[d] = it.close
                    imap[d] = it
                    all_dts.add(d)
                close_maps[sym] = cmap
                intent_maps[sym] = imap
            calendar = sorted(all_dts)

            cash = float(initial_capital)
            alloc = position_weight * initial_capital  # cash committed per concurrent position
            positions: dict[str, dict] = {}  # symbol -> {shares, entry_price, entry_ts, entry_dt}
            last_close: dict[str, float] = {}  # forward-fill state (updated on-or-before each date)
            last_exit: dict[str, datetime] = {}  # portfolio-local re-entry anchor (FR-6)

            equity_curve: list = []
            capital_skips: list = []
            trades: list = []

            for idx, d in enumerate(calendar):
                is_terminal = idx == len(calendar) - 1
                ts_d = Timestamp()
                ts_d.FromDatetime(d)

                # 1. Advance forward-fill: any symbol with a bar on d updates its last close.
                for sym, cmap in close_maps.items():
                    if d in cmap:
                        last_close[sym] = cmap[d]

                # 2. Exits first (free cash). Only symbols with a bar (intent) on d can act.
                for sym in sorted(positions.keys()):
                    intent = intent_maps[sym].get(d)
                    if intent is None or not intent.exit_intent:
                        continue
                    if is_cooldown_active(positions[sym]["entry_dt"], d, exit_cooldown_days):
                        continue  # min-hold not satisfied yet
                    pos = positions.pop(sym)
                    fill_price = intent.close * (1 - slippage)
                    proceeds = pos["shares"] * fill_price * (1 - commission)
                    pnl = proceeds - (pos["shares"] * pos["entry_price"] * (1 + commission))
                    cash += proceeds
                    last_exit[sym] = d
                    exit_ts = Timestamp()
                    exit_ts.CopyFrom(intent.timestamp)
                    trades.append(
                        analysis_pb2.TradeRecord(
                            symbol=sym,
                            side="long",
                            qty=pos["shares"],
                            entry_price=pos["entry_price"],
                            exit_price=fill_price,
                            pnl=pnl,
                            entry_time=pos["entry_ts"],
                            exit_time=exit_ts,
                        )
                    )

                # 3. Entries: symbols signaling entry, not held, symbol-ASC. Cooldown, then capital.
                for sym in sorted(intent_maps.keys()):
                    intent = intent_maps[sym].get(d)
                    if intent is None or not intent.entry_intent or sym in positions:
                        continue
                    if is_cooldown_active(last_exit.get(sym), d, cooldown_days):
                        continue  # re-entry cooldown active; not a capital skip
                    if len(positions) >= max_concurrent or cash < alloc:
                        capital_skips.append(
                            analysis_pb2.PortfolioCapitalSkip(
                                symbol=sym,
                                timestamp=intent.timestamp,
                                intended_weight=alloc,
                                available_cash=cash,
                            )
                        )
                        continue  # never a zero-sized fill (FR-5/AC-6)
                    fill_price = intent.close * (1 + slippage)
                    if fill_price <= 0.0:
                        continue
                    shares = alloc / (fill_price * (1 + commission))
                    cost = shares * fill_price * (1 + commission)
                    cash -= cost
                    entry_ts = Timestamp()
                    entry_ts.CopyFrom(intent.timestamp)
                    positions[sym] = {
                        "shares": shares,
                        "entry_price": fill_price,
                        "entry_ts": entry_ts,
                        "entry_dt": d,
                    }

                # 4. Terminal force-close (realized semantics; matches the serial forced-close).
                if is_terminal:
                    for sym in sorted(positions.keys()):
                        pos = positions.pop(sym)
                        close_px = last_close.get(sym, pos["entry_price"])
                        fill_price = close_px * (1 - slippage)
                        proceeds = pos["shares"] * fill_price * (1 - commission)
                        pnl = proceeds - (pos["shares"] * pos["entry_price"] * (1 + commission))
                        cash += proceeds
                        trades.append(
                            analysis_pb2.TradeRecord(
                                symbol=sym,
                                side="long",
                                qty=pos["shares"],
                                entry_price=pos["entry_price"],
                                exit_price=fill_price,
                                pnl=pnl,
                                entry_time=pos["entry_ts"],
                                exit_time=ts_d,
                            )
                        )

                # 5. Per-bar equity = cash + Σ marked-to-market open positions (AC-2).
                mtm = sum(
                    pos["shares"] * last_close.get(sym, pos["entry_price"])
                    for sym, pos in positions.items()
                )
                equity_curve.append(analysis_pb2.EquityPoint(timestamp=ts_d, equity=cash + mtm))

            return equity_curve, capital_skips, trades

        return await self._compute.run(_core)

    async def _compute_evaluated_warmup(
        self, definition, component_series, n, formula_warmup_cache, propagation_meta
    ):
        """Option-C hybrid warm-up length for the evaluator path: the max lookback over the
        components the active entry/exit rules reference. Built-in → observed first-resolved
        index (capped n-1). Custom formula → its *declared* warmup_period via GetFormula
        (cached by formula_id across symbols; never observed, so an all-None formula series
        can't inflate the warm-up — design.md Open Risk mitigation)."""
        entry_rule = json.loads(definition.entry_rule) if definition.entry_rule else None
        exit_rule = json.loads(definition.exit_rule) if definition.exit_rule else None
        refs = referenced_refs(entry_rule) | referenced_refs(exit_rule)
        if not refs:
            return 0
        if formula_warmup_cache is None:
            formula_warmup_cache = {}
        ref_to_comp = {c.ref_name: c for c in definition.components}
        warmup = 0
        for ref in refs:
            comp = ref_to_comp.get(ref)
            if comp is None:
                continue
            if comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA:
                declared = await self._declared_formula_warmup(
                    comp.formula_id, formula_warmup_cache, propagation_meta
                )
                warmup = max(warmup, declared)
            else:
                warmup = max(warmup, _first_resolved_index(component_series.get(ref, []), n))
        return warmup

    async def _declared_formula_warmup(
        self,
        formula_id,
        cache,
        propagation_meta,
        deleted_cache=None,
        fund_map=None,
        failures=None,
        digests=None,
    ) -> int:
        """Declared `warmup_period` for one formula, memoized in `cache` for the whole run.

        An unreachable formula caches 0 rather than raising: a missing declaration must not
        fail a backtest, and the 0 is cached so one dead formula can't re-issue the failing
        RPC once per symbol. When `deleted_cache` is provided (feature 086), the same single
        fetch also records a soft-delete warning for the formula — no extra GetFormula.

        Feature 200 — when `fund_map` is provided, the SAME single fetch also records the
        formula's declared `fundamental_inputs` (as enum ints) under `formula_id` when non-empty,
        so the backtest's fundamentals-formula routing map costs no extra GetFormula pass. Such a
        formula also gets ZERO bar warmup (it is scored per filing epoch, fed only fundamentals,
        so no rolling window / prefix is needed) regardless of any declared `warmup_period`.
        """
        if formula_id not in cache:
            try:
                formula = await self._indicators.GetFormula(
                    indicators_pb2.GetFormulaRequest(formula_id=formula_id),
                    metadata=propagation_meta,
                )
                fund_inputs = [int(m) for m in getattr(formula, "fundamental_inputs", [])]
                if fund_inputs:
                    cache[formula_id] = 0
                    if fund_map is not None:
                        fund_map[formula_id] = fund_inputs
                else:
                    cache[formula_id] = int(getattr(formula, "warmup_period", 0) or 0)
                if deleted_cache is not None and getattr(formula, "deleted", False):
                    deleted_cache[formula_id] = _deleted_formula_warning(formula.name, formula_id)
                if digests is not None:
                    digests[formula_id] = _formula_digest(formula)
            except grpc.RpcError as e:
                cache[formula_id] = 0
                if digests is not None:
                    digests[formula_id] = (
                        _UNREADABLE if _rpc_code(e) in UNREADABLE_FORMULA_CODES else None
                    )
                if (
                    fund_map is not None
                    and failures is not None
                    and _rpc_code(e) not in UNREADABLE_FORMULA_CODES
                ):
                    failures[("formula", formula_id)] = Availability.UNKNOWN
        return cache[formula_id]

    async def _prefetch_formula_warmups(
        self,
        definition,
        cache,
        propagation_meta,
        deleted_cache=None,
        fund_map=None,
        failures=None,
        digests=None,
    ) -> None:
        """Fill `cache` for every referenced custom formula BEFORE the symbol loop (feature 071).

        Ordering matters: `warmup.required_prefix_bars` is pure and reads this cache at the
        *top* of each symbol's run, while `_compute_evaluated_warmup` fills it at the *bottom*.
        Without a prefetch the first symbol of a formula-using strategy would size its prefix
        from an empty cache — no prefix, short-warmed — while every later symbol got the full
        one. That makes a run's result depend on symbol order, breaking both FR-4 determinism
        and the per-symbol comparability the feature-065 evidence cells assume.

        Feature 200 — when `fund_map` is provided, EVERY custom-formula component (not just
        rule-referenced ones) is fetched so the fundamentals-formula routing map is complete: an
        unreferenced fundamentals-formula component is still assembled per-component and would be
        fed `close` (→ FormulaExecutionError) if it were missing from the map. The single fetch
        per formula fills warmup + fund_map + deleted_cache together (no extra GetFormula pass).
        """
        entry_rule = json.loads(definition.entry_rule) if definition.entry_rule else None
        exit_rule = json.loads(definition.exit_rule) if definition.exit_rule else None
        refs = referenced_refs(entry_rule) | referenced_refs(exit_rule)
        ref_to_comp = {c.ref_name: c for c in definition.components}
        # Referenced formulas size the warmup prefix; when building the fund_map, also cover every
        # (possibly unreferenced) formula component so routing is complete. Cache dedups the fetch.
        formula_ids: list[str] = []
        seen: set[str] = set()
        for ref in refs:
            comp = ref_to_comp.get(ref)
            if (
                comp is not None
                and comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA
                and comp.formula_id not in seen
            ):
                seen.add(comp.formula_id)
                formula_ids.append(comp.formula_id)
        if fund_map is not None:
            for comp in definition.components:
                if (
                    comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA
                    and comp.formula_id
                    and comp.formula_id not in seen
                ):
                    seen.add(comp.formula_id)
                    formula_ids.append(comp.formula_id)
        for fid in formula_ids:
            await self._declared_formula_warmup(
                fid, cache, propagation_meta, deleted_cache, fund_map, failures, digests
            )

    @owner_scoped
    async def ScoreStrategy(self, request, context):
        """Manually recompute a strategy's headline grade from its evidence cells (feature 065).

        Repurposed from the old "re-score the latest in-memory backtest": the headline grade is
        now derived from the strategy's full (symbol × window) evidence base, so this RPC is the
        manual refresh after a scoring-config change (RunBacktest / ManageStrategy UPDATE recompute
        automatically). ``ScoreStrategyRequest.range`` is IGNORED — the evidence base is the whole
        eligible cell set, not a window. Unlike the best-effort trigger path, this RPC surfaces
        errors: unregistered → NOT_FOUND, no eligible evidence → clear stale grade + NOT_FOUND,
        cells/store error → UNAVAILABLE.
        """
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        if self._strategies_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "strategy store unavailable")
            return
        # Owner-scoped — uniform PERMISSION_DENIED on a non-owned/missing strategy.
        caller_user_id = self._caller_user_id(context)
        row = await self._strategies_repo.get_by_owner_and_id(caller_user_id, request.strategy_id)
        if row is None:
            await context.abort(
                grpc.StatusCode.PERMISSION_DENIED, "strategy not found or not owned"
            )
            return

        async with self._lock_for(caller_user_id, request.strategy_id):
            excluded: list[str] = []
            unreadable: list[str] = []
            try:
                score = await self._fetch_and_aggregate(
                    caller_user_id,
                    request.strategy_id,
                    row,
                    meta=propagation_meta,
                    excluded=excluded,
                    unreadable=unreadable,
                )
            except _FormulaVersionUnknown as e:
                log.warning("score: formula version unavailable for %s", e.formula_id)
                await context.abort(
                    grpc.StatusCode.UNAVAILABLE,
                    "fundamentals availability unknown — grade unchanged"
                    if self._cfg.get_bool("backtest.fundamentals.enabled", False)
                    else _FORMULA_VERSION_UNKNOWN_MSG,
                )
                return
            except _GradeInputsUnknown as e:
                log.warning("score: fundamentals availability unknown for %s", e.symbol)
                await context.abort(
                    grpc.StatusCode.UNAVAILABLE,
                    "fundamentals availability unknown — grade unchanged",
                )
                return
            except Exception as e:
                log.warning("failed to read evidence cells for score: %s", e)
                await context.abort(grpc.StatusCode.UNAVAILABLE, "evidence store unavailable")
                return
            if score is None:
                # No eligible evidence: clear any stale grade. This delete is NON-best-effort —
                # a failure aborts UNAVAILABLE rather than leaving a stale grade behind.
                self._strategies.pop((caller_user_id, request.strategy_id), None)
                if self._scores_repo is not None:
                    try:
                        await self._scores_repo.delete(caller_user_id, request.strategy_id)
                    except Exception as e:
                        log.warning("failed to clear stale score: %s", e)
                        await context.abort(grpc.StatusCode.UNAVAILABLE, "score store unavailable")
                        return
                if unreadable:
                    await context.abort(
                        grpc.StatusCode.NOT_FOUND,
                        f"no eligible evidence — formula {', '.join(unreadable)} is not readable "
                        "and no evidence was recorded for a readable version; restore access to "
                        "the formula or rebind the component, then run a backtest",
                    )
                    return
                if excluded:
                    await context.abort(
                        grpc.StatusCode.NOT_FOUND,
                        "no eligible evidence — all evidence symbols excluded "
                        f"(fundamentals unavailable: {', '.join(excluded)})",
                    )
                    return
                await context.abort(
                    grpc.StatusCode.NOT_FOUND, "no eligible evidence — run a backtest"
                )
                return
            await self._persist_strategy_score(caller_user_id, score)

        from google.protobuf.struct_pb2 import Struct

        payload = Struct()
        payload.update(
            {
                "strategy_id": request.strategy_id,
                "overall_score": score.overall_score,
                "rating": score.rating,
            }
        )
        try:
            await self._ledger.AppendEvent(
                ledger_pb2.AppendEventRequest(
                    event_type="analysis.strategy.scored",
                    source_service="xstockstrat-analysis",
                    stream_key=f"strategy:{request.strategy_id}",
                    payload=payload,
                ),
                metadata=propagation_meta,
            )
        except Exception as e:
            log.warning("failed to emit ledger event for score: %s", e)

        encoded = json.dumps(excluded, separators=(",", ":"))
        if len(encoded.encode("utf-8")) > _EXCLUDED_TRAILER_MAX_BYTES:
            log.warning(
                "score: excluded-symbols trailer omitted (%d bytes > cap) for %s",
                len(encoded.encode("utf-8")),
                request.strategy_id,
            )
        else:
            context.set_trailing_metadata(((_EXCLUDED_TRAILER_KEY, encoded),))
        return score

    async def _persist_strategy_score(self, user_id: str, score) -> None:
        """Update the in-memory serving dict and best-effort durably persist a score.

        Reads serve from ``self._strategies``, so a swallowed write never loses the caller's
        read-your-writes (feature 064, FR-7). The ``math.isfinite`` filter guards the JSONB
        column against a non-finite component (NaN/Infinity would make Postgres reject it).
        Shared by ScoreStrategy and RunBacktest's auto-scoring so the two never diverge.
        """
        self._strategies[(user_id, score.strategy_id)] = score
        if self._scores_repo is None:
            return
        try:
            components = {k: v for k, v in dict(score.component_scores).items() if math.isfinite(v)}
            await self._scores_repo.upsert(
                user_id,
                score.strategy_id,
                score.overall_score,
                score.rating,
                components,
                n_symbols=score.evidence_symbols,
                total_trading_days=score.evidence_days,
                provisional=score.provisional,
            )
        except Exception as e:
            log.warning("failed to persist strategy score: %s", e)

    def _lock_for(self, user_id: str, strategy_id: str) -> asyncio.Lock:
        """Return the (lazily created) per-owned-strategy recompute lock."""
        key = (user_id, strategy_id)
        lock = self._recompute_locks.get(key)
        if lock is None:
            lock = asyncio.Lock()
            self._recompute_locks[key] = lock
        return lock

    def _derive_score_from_cells(self, strategy_id, strategy_row, cells):
        """Pure: score each eligible cell and aggregate into a headline StrategyScore.

        Returns the (unpersisted) StrategyScore with evidence provenance, or ``None`` when the
        cells carry zero evidence weight (``Σ trading_days == 0``). Does not touch the DB.
        """
        sharpe_weight = self._cfg.get_float("scoring.sharpe_weight", 0.4)
        drawdown_weight = self._cfg.get_float("scoring.drawdown_weight", 0.3)
        winrate_weight = self._cfg.get_float("scoring.win_rate_weight", 0.3)
        scored: list[tuple[int, float, dict]] = []
        for c in cells:
            overall, comps = _score_from_metrics(
                c["sharpe_ratio"],
                c["max_drawdown"],
                c["win_rate"],
                sharpe_weight,
                drawdown_weight,
                winrate_weight,
            )
            scored.append((int(c["trading_days"]), overall, comps))
        k = int_positive(self._cfg, "scoring.shrinkage_days", 250)
        agg = _aggregate_cells(scored, k)
        if agg is None:
            return None
        overall, components, n_symbols, total_days = agg
        min_symbols = self._cfg.get_int("scoring.min_evidence_symbols", 3)
        min_days = self._cfg.get_int("scoring.min_evidence_days", 500)
        provisional = n_symbols < min_symbols or total_days < min_days
        return analysis_pb2.StrategyScore(
            strategy_id=strategy_id,
            overall_score=overall,
            rating=_grade(overall),
            component_scores=components,
            evidence_symbols=n_symbols,
            evidence_days=total_days,
            provisional=provisional,
        )

    async def _exclude_refused_cells(
        self, user_id, definition, cells, *, fund_cache, formula_cache, failures, meta, sem
    ):
        """Drop the cells whose window the fundamentals guard refuses, then keep the first
        surviving cell per symbol (``cells`` arrive in ``_ELIGIBILITY_ORDER``).

        Returns ``(kept, excluded)`` where ``excluded`` lists symbols left with no cell. Raises
        ``_GradeInputsUnknown`` when any window's availability is UNKNOWN (feature 215, H)."""
        gate_sem = (
            sem if sem is not None else asyncio.Semaphore(_INTERACTIVE_DERIVATION_CONCURRENCY)
        )
        fmap = await self._formula_fundamentals(
            definition, meta, cache=formula_cache, failures=failures
        )
        symbols = sorted({c["symbol"] for c in cells})
        loaded = await asyncio.gather(
            *(
                self._load_fundamentals(
                    sym,
                    definition,
                    meta,
                    sem=gate_sem,
                    cache=fund_cache,
                    formula_fund_map=fmap,
                    failures=failures,
                )
                for sym in symbols
            )
        )
        pit_by_symbol = dict(zip(symbols, loaded, strict=True))
        gate_enabled = self._cfg.get_bool("backtest.fundamentals.enabled", False)
        kept: dict[str, dict] = {}
        for cell in cells:
            sym = cell["symbol"]
            if sym in kept:
                continue
            start = cell["range_start"].date() if cell.get("range_start") else date.min
            end = (cell.get("range_end") or cell["completed_at"]).date()
            pit = pit_by_symbol[sym]
            avail = assess(
                definition,
                fmap,
                epoch_eval_dates(start, end, pit or []),
                symbol=sym,
                pit=pit,
                snap=None,
                failures=failures,
                gate_enabled=gate_enabled,
            )
            if avail is Availability.UNKNOWN:
                raise _GradeInputsUnknown(sym)
            if avail is Availability.UNAVAILABLE:
                log.info(
                    "grade-derivation excluded symbol=%s strategy=%s window=%s..%s",
                    sym,
                    definition.strategy_id,
                    start,
                    end,
                )
                continue
            kept[sym] = cell
        return list(kept.values()), sorted(set(symbols) - kept.keys())

    async def _fetch_and_aggregate(
        self,
        user_id,
        strategy_id,
        strategy_row,
        *,
        fund_cache=None,
        formula_cache=None,
        failures=None,
        meta=None,
        sem=None,
        excluded=None,
        unreadable=None,
    ):
        """Read eligible cells for the strategy's CURRENT formula-aware evidence fingerprint and
        derive a score.

        Returns the derived (unpersisted) StrategyScore, or ``None`` when there is zero eligible
        evidence. Raises on a cells-read error so callers can choose best-effort vs. abort. Does
        NOT mutate in-memory or DB state — pure read + compute.

        Feature 215 (H): with the fundamentals gate on and a FUNDAMENTAL/CUSTOM_FORMULA component,
        guard-refused cells are excluded before the per-symbol dedup (never deleted). ``meta``
        defaults to the owner identity (the boot path has no inbound request).
        """
        formula_cache = formula_cache if formula_cache is not None else {}
        failures = failures if failures is not None else {}
        meta = meta if meta is not None else owner_metadata(user_id)
        def_hash = _definition_fingerprint(strategy_row["definition_json"])
        definition = _row_to_strategy_definition(strategy_row)
        fingerprint = def_hash
        if any(
            c.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA and c.formula_id
            for c in definition.components
        ):
            digests: dict = {}
            await self._formula_fundamentals(
                definition, meta, cache=formula_cache, failures=failures, digests=digests
            )
            missing = sorted(fid for fid, d in digests.items() if d is None)
            refused = sorted(fid for fid, d in digests.items() if d is _UNREADABLE)
            if missing:
                raise _FormulaVersionUnknown(missing[0])
            if refused:
                fingerprint = await self._backtest_run_symbols_repo.latest_formula_fingerprint(
                    user_id, strategy_id, def_hash
                )
                if fingerprint is None:
                    if unreadable is not None:
                        unreadable.extend(refused)
                    return None
            else:
                fingerprint = _evidence_fingerprint(strategy_row["definition_json"], digests)
        guarded = self._cfg.get_bool("backtest.fundamentals.enabled", False) and any(
            c.kind
            in (analysis_pb2.COMPONENT_KIND_FUNDAMENTAL, analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA)
            for c in definition.components
        )
        if not guarded:
            cells = await self._backtest_run_symbols_repo.fetch_eligible(
                user_id, strategy_id, fingerprint
            )
            if not cells:
                return None
            return self._derive_score_from_cells(strategy_id, strategy_row, cells)
        cells = await self._backtest_run_symbols_repo.fetch_all_for_fingerprint(
            user_id, strategy_id, fingerprint
        )
        if not cells:
            return None
        cells, dropped = await self._exclude_refused_cells(
            user_id,
            definition,
            cells,
            fund_cache=fund_cache if fund_cache is not None else {},
            formula_cache=formula_cache,
            failures=failures,
            meta=meta,
            sem=sem,
        )
        if excluded is not None:
            excluded.extend(dropped)
        if not cells:
            return None
        return self._derive_score_from_cells(strategy_id, strategy_row, cells)

    async def _recompute_headline(self, user_id: str, strategy_id: str, **derive_kw):
        """Derive + persist a strategy's headline grade from its full evidence base.

        Resolves the strategy row BEFORE taking the lock (no lock leak from ad-hoc/unregistered
        ids → returns None). Best-effort trigger path (RunBacktest / ManageStrategy UPDATE);
        callers wrap it in try/except. Returns the new StrategyScore or None.

        Feature 133: owner-scoped — an empty/wrong owner resolves to None (no-op), so a shared
        strategy_id never recomputes the wrong owner's grade.
        """
        if self._strategies_repo is None:
            return None
        row = await self._strategies_repo.get_by_owner_and_id(user_id, strategy_id)
        if row is None:
            return None
        async with self._lock_for(user_id, strategy_id):
            return await self._recompute_headline_locked(user_id, strategy_id, row, **derive_kw)

    async def _recompute_headline_locked(self, user_id, strategy_id, strategy_row, **derive_kw):
        """Recompute the headline grade; the caller MUST already hold the strategy's lock.

        Zero eligible evidence → clear any stale grade (in-memory pop + best-effort DB delete),
        return None. Otherwise derive, persist via the shared score funnel, return the score.
        asyncio.Lock is non-reentrant, so triggers already inside the lock call ONLY this variant.
        """
        score = await self._fetch_and_aggregate(user_id, strategy_id, strategy_row, **derive_kw)
        if score is None:
            self._strategies.pop((user_id, strategy_id), None)
            if self._scores_repo is not None:
                try:
                    await self._scores_repo.delete(user_id, strategy_id)
                except Exception as e:
                    log.warning("failed to clear stale strategy score: %s", e)
            return None
        await self._persist_strategy_score(user_id, score)
        return score

    async def _persist_backtest_run(
        self,
        result,
        symbols,
        score,
        range_start=None,
        range_end=None,
        position_weight=None,
        max_concurrent=None,
        user_id=None,
    ) -> None:
        """Best-effort append of a completed backtest to the durable run-history table.

        Fixes "cannot see past run results": the in-memory ``_backtests`` dict only holds
        the latest run per strategy and is lost on restart, so every run is also recorded
        here (summary metrics + the score it earned). No-op in the no-DB test path. The
        ``range_start``/``range_end`` (feature 065) record the window each run covered.

        feature 150: the resolved sizing model + params are persisted so a run is reproducible
        despite WatchConfig drift. ``sizing_mode`` is the enum **name** (mirrors the ``status``
        column); ``position_weight``/``max_concurrent`` are None on the legacy branch (NULL rows).
        feature 151: ``fill_model`` is likewise the effective enum **name** read from the result.
        """
        if self._backtest_runs_repo is None:
            return
        try:
            await self._backtest_runs_repo.insert(
                backtest_id=result.backtest_id,
                strategy_id=result.strategy_id,
                status=analysis_pb2.BacktestStatus.Name(result.status),
                metrics={
                    "total_return": result.total_return,
                    "annualized_return": result.annualized_return,
                    "sharpe_ratio": result.sharpe_ratio,
                    "max_drawdown": result.max_drawdown,
                    "win_rate": result.win_rate,
                    "total_trades": result.total_trades,
                    "profit_factor": result.profit_factor,
                },
                symbols=symbols,
                overall_score=score.overall_score if score is not None else None,
                rating=score.rating if score is not None else None,
                range_start=range_start,
                range_end=range_end,
                user_id=user_id,
                sizing_mode=analysis_pb2.SizingMode.Name(result.sizing_mode),
                position_weight=position_weight,
                max_concurrent=max_concurrent,
                fill_model=analysis_pb2.FillModel.Name(result.fill_model),
            )
        except Exception as e:
            log.warning("failed to persist backtest run history: %s", e)

    async def _persist_backtest_detail(self, result, user_id=None) -> None:
        """Best-effort persist of an OK run's full serialized result (feature 068).

        Stores the exact wire bytes ``GetBacktest`` will serve back ("store what you
        serve") and evicts beyond the newest N per strategy in the same repo call.
        The FK to ``backtest_runs`` makes a failed-summary-insert case fail here too,
        inside the same warning wrapper (C-10(b) existence parity). No-op in the no-DB
        test path; a DB error never fails the run.
        """
        if self._backtest_details_repo is None:
            return
        # Clamp: a value ≤ 0 reads as the default 20; a negative eviction LIMIT would raise
        # (swallowed → unbounded growth).
        retention = int_positive(self._cfg, "backtest.detail_retention_per_strategy", 20)
        try:
            await self._backtest_details_repo.insert(
                backtest_id=result.backtest_id,
                strategy_id=result.strategy_id,
                completed_at=result.completed_at.ToDatetime(),
                result_pb=result.SerializeToString(),
                retention=retention,
                user_id=user_id,
            )
        except Exception as e:
            log.warning("failed to persist backtest detail: %s", e)

    async def _persist_symbol_cells(
        self, cells, *, backtest_id, strategy_id, fingerprint, range_start, range_end, user_id=None
    ) -> None:
        """Best-effort flush of per-symbol evidence cells for an OK run (feature 065).

        One row per traded symbol; stamps the shared backtest_id, strategy_id, definition
        fingerprint, and range. No-op in the no-DB test path or when the buffer is empty. A DB
        error is swallowed (mirrors the score/history persists) so a cells-flush failure never
        fails the run.
        """
        if self._backtest_run_symbols_repo is None or not cells:
            return
        try:
            rows = [
                {
                    "backtest_id": backtest_id,
                    "strategy_id": strategy_id,
                    "symbol": c["symbol"],
                    "sharpe_ratio": c["sharpe_ratio"],
                    "max_drawdown": c["max_drawdown"],
                    "win_rate": c["win_rate"],
                    "total_return": c["total_return"],
                    "total_trades": c["total_trades"],
                    "trading_days": c["trading_days"],
                    "definition_fingerprint": fingerprint,
                    "range_start": range_start,
                    "range_end": range_end,
                    "user_id": user_id,
                }
                for c in cells
            ]
            await self._backtest_run_symbols_repo.insert_many(rows)
        except Exception as e:
            log.warning("failed to persist backtest symbol cells: %s", e)

    async def hydrate_scores(self) -> None:
        """Load persisted scores from the DB into the in-memory serving dict at boot.

        Feature 064: makes ListStrategies/GetStrategyReport survive a restart. No-op when
        there is no DB pool (test path). Called best-effort from main.py; ListStrategies
        and GetStrategyReport stay unchanged (they serve self._strategies).
        """
        if self._scores_repo is None:
            return
        rows = await self._scores_repo.list()
        for r in rows:
            self._strategies[(r["user_id"], r["strategy_id"])] = _row_to_score(r)

    async def recompute_unscored_pairs(self) -> int:
        """Boot pass: recompute ambiguous owner pairs with no v2 score, best-effort per pair.

        At most ``_BOOT_RECOMPUTE_MAX_PAIRS`` per pass; the rest wait for the next boot pass.
        """
        if self._scores_repo is None:
            return 0
        pairs = await self._scores_repo.list_unscored_pairs(limit=_BOOT_RECOMPUTE_MAX_PAIRS)
        pairs = pairs[:_BOOT_RECOMPUTE_MAX_PAIRS]
        # PIT history is user-independent, so one pass-wide cache bounds marketdata calls.
        fund_cache: dict = {}
        formula_caches: dict[str, dict] = {}
        failures: dict = {}
        for user_id, strategy_id in pairs:
            try:
                await self._recompute_headline(
                    user_id,
                    strategy_id,
                    fund_cache=fund_cache,
                    formula_cache=formula_caches.setdefault(user_id, {}),
                    failures=failures,
                    sem=self._readiness_materializer_bars_sem,
                )
            except Exception as e:
                log.warning("boot recompute failed for %s/%s: %s", user_id, strategy_id, e)
        return len(pairs)

    @owner_scoped
    async def ListStrategies(self, request, context):
        # Owner-scoped — return only the caller's own scores, cross-checked against the repo.
        if self._strategies_repo is not None:
            caller_user_id = self._caller_user_id(context)
            owned, _ = await self._strategies_repo.list(caller_user_id, include_inactive=True)
            strategies = []
            for r in owned:
                cached = self._strategies.get((caller_user_id, r["strategy_id"]))
                if cached is None:
                    continue
                score = analysis_pb2.StrategyScore()
                score.CopyFrom(cached)
                _set_origin_from_row(score.origin, r)
                strategies.append(score)
            await self._fill_template_origins([s.origin for s in strategies])
        else:
            strategies = list(self._strategies.values())
        return analysis_pb2.ListStrategiesResponse(strategies=strategies)

    @owner_scoped
    async def GetStrategyReport(self, request, context):
        # Owner-scoped — uniform PERMISSION_DENIED for a non-owned/missing strategy.
        caller_user_id = self._caller_user_id(context)
        if self._strategies_repo is not None:
            owned = await self._strategies_repo.get_by_owner_and_id(
                caller_user_id, request.strategy_id
            )
            if owned is None:
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"strategy '{request.strategy_id}' not found or not owned",
                )
                return
        score = self._strategies.get((caller_user_id, request.strategy_id))
        if score is None:
            await context.abort(
                grpc.StatusCode.NOT_FOUND, f"strategy {request.strategy_id} not found"
            )
            return
        result = self._backtests.get((caller_user_id, request.strategy_id))
        return analysis_pb2.StrategyReport(
            strategy_id=request.strategy_id,
            score=score,
            latest_backtest=result,
        )

    @owner_scoped
    async def ListBacktests(self, request, context):
        """Return past backtest-run summaries for a strategy, newest first.

        Reads the durable ``analysis.backtest_runs`` table so past run results survive a
        restart (the in-memory ``_backtests`` dict only holds the latest per strategy). The
        full trades/diagnostics are intentionally not returned — history is a compact summary.
        Returns an empty list in the no-DB test path or on any read error.
        """
        if self._backtest_runs_repo is None:
            return analysis_pb2.ListBacktestsResponse()
        # Owner-scoped — resolve ownership before returning another user's run history.
        caller_user_id = self._caller_user_id(context)
        if self._strategies_repo is not None:
            owned = await self._strategies_repo.get_by_owner_and_id(
                caller_user_id, request.strategy_id
            )
            if owned is None:
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"strategy '{request.strategy_id}' not found or not owned",
                )
                return
        limit = request.limit if request.limit > 0 else 20
        try:
            rows = await self._backtest_runs_repo.list_by_strategy(
                caller_user_id, request.strategy_id, limit=limit
            )
        except Exception as e:
            log.warning("failed to read backtest run history: %s", e)
            return analysis_pb2.ListBacktestsResponse()
        return analysis_pb2.ListBacktestsResponse(runs=[_row_to_backtest_summary(r) for r in rows])

    @owner_scoped
    async def GetBacktest(self, request, context):
        """Return the persisted full result of a past run (feature 068).

        DB-only read path (design.md — the in-memory ``_backtests`` dict is never
        consulted: it stores INSUFFICIENT results unconditionally, holds colliding
        strategy_id keys, and never evicts). NOT_FOUND is the single state for legacy,
        evicted, and INSUFFICIENT runs — and for the no-DB/read-error paths, which
        degrade the same way (``ListBacktests`` empty-response precedent). No outbound
        gRPC calls. A run owned by someone else is PERMISSION_DENIED (``ListBacktests`` parity),
        admins included: FR-13's audited admin read view does not cover backtests.
        """
        row = None
        if self._backtest_details_repo is not None:
            try:
                row = await self._backtest_details_repo.get(request.backtest_id)
            except Exception as e:
                log.warning("failed to read backtest detail: %s", e)
                row = None
        # Abort OUTSIDE the except block: context.abort raises, and a nested abort would be
        # swallowed by the bare except.
        if row is None:
            await context.abort(grpc.StatusCode.NOT_FOUND, "no detailed data for this run")
            return
        row_bytes, owner = row
        caller_user_id = self._caller_user_id(context)
        if not owner or owner != caller_user_id:
            await context.abort(
                grpc.StatusCode.PERMISSION_DENIED, "backtest not found or not owned"
            )
            return
        result = analysis_pb2.BacktestResult()
        result.ParseFromString(row_bytes)
        return result

    @owner_scoped
    async def ManageStrategy(self, request, context):
        # Ownership-gated (no admin gate). REGISTER opens to any authenticated caller under their
        # own user_id; UPDATE/DEACTIVATE/REACTIVATE require ownership. No x-user-id owns nothing.
        caller_user_id = self._caller_user_id(context)
        if self._strategies_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "strategy store unavailable")
            return

        definition = request.definition
        op = request.operation

        # Normalize benchmark source_symbol server-side (uppercase/trim, empty → unset) on every
        # write path before serialization — never client-side (bypassable) and never two sites.
        _normalize_source_symbols(definition)
        # R1-D1: strip the dead feature-097 blend keys from the request so a REGISTER (or a
        # signal_params-touching UPDATE) is born clean; the read path strips existing rows on serve.
        _strip_dead_signal_params(definition)

        if op == analysis_pb2.STRATEGY_OPERATION_REGISTER:
            propagation_meta = [
                (k, v)
                for k, v in context.invocation_metadata()
                if k in ("x-user-id", "x-access-scope", "x-trace-id")
            ]
            status_warnings = await self._formula_status_warnings(definition, propagation_meta)
            await self._validate_definition_proto(definition, context, status_warnings)
            # Owner is server-authoritative — set from the header, never the request body. Two
            # users may share a strategy_id (composite PK), so the duplicate check is owner-scoped.
            definition.user_id = caller_user_id
            if await self._require_admin_for_blend_id(context, definition.strategy_id):
                return
            # Strict register: an existing id (active OR deactivated) is a conflict — route the
            # caller to reactivate rather than silently overwrite or crash on the PK.
            if (
                await self._strategies_repo.get_by_owner_and_id(
                    caller_user_id, definition.strategy_id
                )
                is not None
            ):
                await context.abort(
                    grpc.StatusCode.ALREADY_EXISTS,
                    f"strategy '{definition.strategy_id}' already exists; use the reactivate "
                    "operation to bring back a deactivated strategy",
                )
                return
            definition_json = json_format.MessageToDict(
                definition, preserving_proto_field_name=True
            )
            try:
                row = await self._strategies_repo.create(
                    caller_user_id,
                    definition.strategy_id,
                    definition.display_name,
                    definition_json,
                )
            except asyncpg.UniqueViolationError:
                # Atomic backstop for a concurrent duplicate that raced get_by_owner_and_id.
                await context.abort(
                    grpc.StatusCode.ALREADY_EXISTS,
                    f"strategy '{definition.strategy_id}' already exists",
                )
                return
            registered = _row_to_strategy_definition(row)
            registered.warnings.extend(status_warnings)
            return registered
        if op == analysis_pb2.STRATEGY_OPERATION_UPDATE:
            # An update_mask turns UPDATE into a partial merge; an absent mask keeps the
            # full-replace path byte-for-byte, so existing clients are unaffected.
            has_mask = request.HasField("update_mask")
            mask_paths = list(request.update_mask.paths) if has_mask else []
            for path in mask_paths:
                if path in _COLUMN_AUTHORITATIVE_PATHS:
                    await context.abort(
                        grpc.StatusCode.INVALID_ARGUMENT,
                        f"update_mask path '{path}' is column-authoritative and cannot be masked; "
                        f"use the dedicated operation instead",
                    )
                    return
                if path not in _MASKABLE_PATHS:
                    await context.abort(
                        grpc.StatusCode.INVALID_ARGUMENT,
                        f"unknown update_mask path '{path}'. Allowed: {sorted(_MASKABLE_PATHS)}",
                    )
                    return

            propagation_meta = [
                (k, v)
                for k, v in context.invocation_metadata()
                if k in ("x-user-id", "x-access-scope", "x-trace-id")
            ]
            # Pre-fetch formula outputs BEFORE the txn — `apply_fn` runs row-locked and must not do
            # I/O. Fetch the union of request + stored components; a missing entry fails closed.
            pre = await self._strategies_repo.get_by_owner_and_id(
                caller_user_id, definition.strategy_id
            )
            if pre is None:
                # Uniform PERMISSION_DENIED: never reveal whether the id exists under another owner.
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"strategy '{definition.strategy_id}' not found or not owned",
                )
                return
            # Refuse a new binding to a soft-deleted formula. Checks the request's own components
            # only, so an update leaving an existing (already-deleted) binding is not blocked.
            if await self._refuse_deleted_bindings(definition, context, propagation_meta):
                return
            status_warnings = await self._formula_status_warnings(definition, propagation_meta)
            union = analysis_pb2.StrategyDefinition()
            union.CopyFrom(_row_to_strategy_definition(pre))
            union.components.extend(definition.components)
            formula_outputs = await self._fetch_formula_outputs(union, propagation_meta)
            locked_hash: list[str] = []

            async def _apply(current, _defn=definition, _mask=mask_paths, _has=has_mask):
                old_json = current["definition_json"] or {}
                locked_hash[:] = [_definition_fingerprint(old_json)]
                if _has:
                    merged_json = _merge_definition_json(old_json, _defn, _mask)
                    # Rebuild through the shared row→proto mapper (single source of the overlay),
                    # but feed it the merged display_name or a masked rename would be lost.
                    synthetic = {
                        **current,
                        "definition_json": merged_json,
                        "display_name": merged_json.get("display_name", current["display_name"]),
                    }
                    # strip_dead_signal_params=False: this output is PERSISTED, so re-keying a
                    # dirty row here (e.g. on a rename) would churn its fingerprint (R1-D1).
                    to_write = _row_to_strategy_definition(
                        synthetic, strip_dead_signal_params=False
                    )
                    # Persist what was validated, not the raw merged dict: ParseDict drops
                    # unknown keys and coerces map<string,double>, so the two can differ.
                    new_json = json_format.MessageToDict(to_write, preserving_proto_field_name=True)
                    new_name = to_write.display_name
                else:
                    to_write = _defn
                    new_json = json_format.MessageToDict(_defn, preserving_proto_field_name=True)
                    new_name = _defn.display_name

                err = _guard_erasure(old_json, new_json, set(_mask))
                if err is not None:
                    raise _MergeRejected(err)
                try:
                    _validate_definition(to_write, formula_outputs)
                except ValueError as e:
                    raise _MergeRejected(str(e)) from e
                return new_name, new_json

            try:
                row = await self._strategies_repo.update_locked(
                    caller_user_id, definition.strategy_id, _apply
                )
            except _MergeRejected as e:
                await context.abort(
                    grpc.StatusCode.INVALID_ARGUMENT, "; ".join([*status_warnings, str(e)])
                )
                return
            if row is None:
                await context.abort(
                    grpc.StatusCode.NOT_FOUND,
                    f"strategy '{definition.strategy_id}' not found",
                )
                return
            # Clear the grade first only when the hash of the row update_locked locked differs from
            # the written one: a rename must keep the grade when the recompute cannot run.
            sid = definition.strategy_id
            changed = not locked_hash or locked_hash[0] != _definition_fingerprint(
                row["definition_json"]
            )
            async with self._lock_for(caller_user_id, sid):
                if changed:
                    self._strategies.pop((caller_user_id, sid), None)
                try:
                    await self._recompute_headline_locked(
                        caller_user_id, sid, row, meta=propagation_meta
                    )
                except Exception as e:
                    log.warning("failed to recompute headline after update: %s", e)
            updated = _row_to_strategy_definition(row)
            updated.warnings.extend(status_warnings)
            return updated
        if op == analysis_pb2.STRATEGY_OPERATION_DEACTIVATE:
            if definition.strategy_id == blend_strategy_id(self._cfg):
                await context.abort(
                    grpc.StatusCode.FAILED_PRECONDITION,
                    "the fundamentals blend strategy cannot be deactivated; "
                    "it is a protected platform resource",
                )
                return
            row = await self._strategies_repo.deactivate(caller_user_id, definition.strategy_id)
            if row is None:
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"strategy '{definition.strategy_id}' not found or not owned",
                )
                return
            return _row_to_strategy_definition(row)
        if op == analysis_pb2.STRATEGY_OPERATION_REACTIVATE:
            # Reactivation re-validates the STORED definition first (a referenced formula may have
            # gone missing while deactivated) so it satisfies the firing contract.
            existing = await self._strategies_repo.get_by_owner_and_id(
                caller_user_id, definition.strategy_id
            )
            if existing is None:
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"strategy '{definition.strategy_id}' not found or not owned",
                )
                return
            await self._validate_definition_proto(_row_to_strategy_definition(existing), context)
            row = await self._strategies_repo.reactivate(caller_user_id, definition.strategy_id)
            if row is None:
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"strategy '{definition.strategy_id}' not found or not owned",
                )
                return
            return _row_to_strategy_definition(row)
        await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "unknown strategy operation")

    @owner_scoped
    async def GetStrategy(self, request, context):
        if self._strategies_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "strategy store unavailable")
            return
        # Owner-scoped read. A non-owner gets a uniform PERMISSION_DENIED, never NOT_FOUND —
        # no existence probing via response code.
        caller_user_id = self._caller_user_id(context)
        owner = self._admin_owner_selector(context, caller_user_id, request.owner_user_id)
        row = await self._strategies_repo.get_by_owner_and_id(owner, request.strategy_id)
        if row is None:
            await context.abort(
                grpc.StatusCode.PERMISSION_DENIED,
                f"strategy '{request.strategy_id}' not found or not owned",
            )
            return
        if owner != caller_user_id and not await self._audit_admin_read(
            context, "strategy", {owner: [request.strategy_id]}
        ):
            return
        definition = _row_to_strategy_definition(row)
        # Surface a warning if this strategy references a soft-deleted formula (still evaluates on
        # the last-saved definition) or one its reader cannot read (the component is skipped).
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        definition.warnings.extend(
            await self._formula_status_warnings(definition, propagation_meta)
        )
        await self._fill_template_origins([definition.origin])
        return definition

    @owner_scoped
    async def ListStrategyDefinitions(self, request, context):
        if self._strategies_repo is None:
            return analysis_pb2.ListStrategyDefinitionsResponse()
        # Header-derived owner filter (never read ListStrategiesRequest.user_id from the wire).
        # An empty caller id lists nothing.
        caller_user_id = self._caller_user_id(context)
        owner = self._admin_owner_selector(context, caller_user_id, request.owner_user_id)
        rows, total = await self._strategies_repo.list(
            owner,
            include_inactive=request.include_inactive,
            page_size=request.page_size,
            page_offset=request.page_offset,
        )
        if (
            owner != caller_user_id
            and rows
            and not await self._audit_admin_read(
                context, "strategy", {owner: [r["strategy_id"] for r in rows]}
            )
        ):
            return
        definitions = [_row_to_strategy_definition(r) for r in rows]
        await self._fill_template_origins([d.origin for d in definitions])
        return analysis_pb2.ListStrategyDefinitionsResponse(
            definitions=definitions, total_count=total
        )

    @owner_scoped
    async def SetStrategyLive(self, request, context):
        # Ownership-gated (no admin gate). Any authenticated caller may toggle live on their OWN
        # strategy; a non-owner (or empty caller) gets a uniform PERMISSION_DENIED.
        caller_user_id = self._caller_user_id(context)

        if self._strategies_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "strategy store unavailable")
            return

        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]

        # Enabling live on an inactive strategy is rejected FAILED_PRECONDITION; disabling is
        # allowed for all strategies except the fundamentals blend strategy (feature 186).
        if request.live_enabled:
            existing = await self._strategies_repo.get_by_owner_and_id(
                caller_user_id, request.strategy_id
            )
            if existing is None:
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"strategy '{request.strategy_id}' not found or not owned",
                )
                return
            if not existing["active"]:
                await context.abort(
                    grpc.StatusCode.FAILED_PRECONDITION,
                    "cannot enable live evaluation on an inactive strategy; reactivate it first",
                )
                return

        if not request.live_enabled:
            if request.strategy_id == blend_strategy_id(self._cfg):
                await context.abort(
                    grpc.StatusCode.FAILED_PRECONDITION,
                    "the fundamentals blend strategy cannot be set non-live; "
                    "it is a protected platform resource",
                )
                return

        row = await self._strategies_repo.set_live_enabled(
            caller_user_id, request.strategy_id, request.live_enabled
        )
        if row is None:
            await context.abort(
                grpc.StatusCode.PERMISSION_DENIED,
                f"strategy '{request.strategy_id}' not found or not owned",
            )
            return

        # Best-effort ledger event (same swallow-exceptions pattern as ScoreStrategy).
        try:
            from google.protobuf.struct_pb2 import Struct

            payload = Struct()
            payload.update(
                {"strategy_id": request.strategy_id, "live_enabled": request.live_enabled}
            )
            await self._ledger.AppendEvent(
                ledger_pb2.AppendEventRequest(
                    event_type="analysis.strategy.live_toggled",
                    source_service="xstockstrat-analysis",
                    stream_key=f"strategy:{request.strategy_id}",
                    payload=payload,
                ),
                metadata=propagation_meta,
            )
        except Exception as e:
            log.warning("failed to emit live_toggled ledger event: %s", e)

        return analysis_pb2.SetStrategyLiveResponse(definition=_row_to_strategy_definition(row))

    # ── Strategy template catalog + InstantiateTemplate saga (feature 224) ──────────────────────

    async def _fill_template_origins(self, origins) -> None:
        """Set latest_version/update_available on ``origins`` with ONE batched template lookup."""
        ids = sorted({o.template_id for o in origins if o.template_id})
        if not ids or self._strategy_templates_repo is None:
            return
        latest = await self._strategy_templates_repo.latest_versions(ids)
        for o in origins:
            if o.template_id:
                o.latest_version = latest.get(o.template_id, 0)
                o.update_available = o.latest_version > o.template_version

    async def _validate_template_definition(self, definition, context) -> bool:
        """Validate a strategy-template payload whose formula ids are formula TEMPLATE ids, against
        indicators' active FormulaTemplate payloads (never GetFormula). True if it aborted."""
        propagation_meta = [
            (k, v) for k, v in context.invocation_metadata() if k in _PROPAGATED_HEADERS
        ]
        try:
            resp = await self._indicators.ListTemplates(
                indicators_pb2.ListTemplatesRequest(), metadata=propagation_meta
            )
        except grpc.RpcError as e:
            log.warning("formula template catalog read failed: %s", e)
            await context.abort(grpc.StatusCode.UNAVAILABLE, "formula template catalog unavailable")
            return True
        active = {t.meta.template_id: t.payload for t in resp.templates if not t.meta.retired}
        formula_outputs: dict[str, set[str]] = {}
        formula_fund_map: dict[str, list] = {}
        for comp in definition.components:
            if comp.kind != analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA or not comp.formula_id:
                continue
            payload = active.get(comp.formula_id)
            if payload is None:
                await context.abort(
                    grpc.StatusCode.INVALID_ARGUMENT,
                    f"component '{comp.ref_name}': no active formula template '{comp.formula_id}'",
                )
                return True
            formula_outputs[comp.formula_id] = {"value"} | {o.name for o in payload.outputs}
            formula_fund_map[comp.formula_id] = [int(m) for m in payload.fundamental_inputs]
        conflict = _fundamentals_source_symbol_conflict(definition, formula_fund_map)
        if conflict:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, conflict)
            return True
        try:
            _validate_definition(definition, formula_outputs)
        except ValueError as e:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, str(e))
            return True
        return False

    @owner_scoped
    async def ListTemplates(self, request, context):
        if self._strategy_templates_repo is None:
            return analysis_pb2.ListTemplatesResponse()
        rows = await self._strategy_templates_repo.list_active()
        return analysis_pb2.ListTemplatesResponse(
            templates=[_row_to_strategy_template(r) for r in rows]
        )

    @owner_scoped
    async def ManageTemplate(self, request, context):
        caller_user_id = self._caller_user_id(context)
        if not self._has_admin_scope(context):
            await context.abort(
                grpc.StatusCode.PERMISSION_DENIED, "admin scope required to manage templates"
            )
            return
        if self._strategy_templates_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "template store unavailable")
            return
        meta = request.template.meta
        if not meta.template_id or meta.kind not in (
            common_pb2.TEMPLATE_KIND_UNSPECIFIED,
            common_pb2.TEMPLATE_KIND_STRATEGY,
        ):
            await context.abort(
                grpc.StatusCode.INVALID_ARGUMENT,
                "template.meta needs a template_id and the STRATEGY kind",
            )
            return
        op = request.operation
        if op in (common_pb2.TEMPLATE_OPERATION_UPDATE, common_pb2.TEMPLATE_OPERATION_RETIRE):
            existing = await self._strategy_templates_repo.get(meta.template_id)
            if existing is not None and existing.get("created_by") == SYSTEM_IDENTITY:
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"system template '{meta.template_id}' is read-only",
                )
                return
        if op == common_pb2.TEMPLATE_OPERATION_RETIRE:
            row = await self._strategy_templates_repo.retire(meta.template_id)
        elif op in (common_pb2.TEMPLATE_OPERATION_CREATE, common_pb2.TEMPLATE_OPERATION_UPDATE):
            payload = analysis_pb2.StrategyDefinition()
            payload.CopyFrom(request.template.payload)
            if not payload.strategy_id:
                await context.abort(
                    grpc.StatusCode.INVALID_ARGUMENT, "template payload needs a strategy_id"
                )
                return
            _normalize_source_symbols(payload)
            _strip_dead_signal_params(payload)
            if await self._validate_template_definition(payload, context):
                return
            payload_json = json_format.MessageToDict(payload, preserving_proto_field_name=True)
            if op == common_pb2.TEMPLATE_OPERATION_CREATE:
                try:
                    row = await self._strategy_templates_repo.create(
                        meta, payload_json, caller_user_id
                    )
                except asyncpg.UniqueViolationError:
                    await context.abort(
                        grpc.StatusCode.ALREADY_EXISTS,
                        f"template '{meta.template_id}' already exists",
                    )
                    return
            else:
                row = await self._strategy_templates_repo.update(meta, payload_json)
        else:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "unsupported template operation")
            return
        if row is None:
            await context.abort(
                grpc.StatusCode.NOT_FOUND, f"template '{meta.template_id}' not found"
            )
            return
        return _row_to_strategy_template(row)

    @staticmethod
    def _saga_request_meta(context) -> list:
        """The caller's trio + the saga grant, for the indicators saga calls on the request path."""
        trio = [(k, v) for k, v in context.invocation_metadata() if k in _PROPAGATED_HEADERS]
        return [*trio, ("x-internal-caller", _TEMPLATE_SAGA_CALLER)]

    @staticmethod
    def _saga_sweep_meta(user_id: str) -> list:
        """Sweep-path metadata: the intent's owner, the saga grant, a fresh trace id (no scope)."""
        return [
            *owner_metadata(user_id),
            ("x-internal-caller", _TEMPLATE_SAGA_CALLER),
            ("x-trace-id", uuid.uuid4().hex),
        ]

    async def _resolve_intent(self, intent_id: str, commit: bool, meta) -> bool:
        try:
            await self._indicators.ResolveTemplateIntent(
                indicators_pb2.ResolveTemplateIntentRequest(intent_id=intent_id, commit=commit),
                metadata=meta,
            )
        except grpc.RpcError as e:
            log.warning("ResolveTemplateIntent(%s, commit=%s) failed: %s", intent_id, commit, e)
            return False
        return True

    async def _abort_intent(self, intent_id: str, meta, *, claimed: bool = False) -> None:
        """PENDING→ABORTING (skipped when ``claimed``), delete the copies, →ABORTED. A lost CAS
        means the sweep owns the intent; a failed delete leaves ABORTING for the sweep to retry."""
        repo = self._template_intents_repo
        if not claimed and not await repo.cas(intent_id, "PENDING", "ABORTING"):
            return
        if await self._resolve_intent(intent_id, False, meta):
            await repo.cas(intent_id, "ABORTING", "ABORTED")

    async def _finalize_intent(self, intent_id: str, meta) -> None:
        if await self._resolve_intent(intent_id, True, meta):
            await self._template_intents_repo.cas(intent_id, "COMMITTED", "FINALIZED")

    async def _free_strategy_id(self, owner: str, base: str) -> str:
        """``base`` if the owner does not hold it, else the first free ``base_2``, ``base_3``, …"""
        candidate, n = base, 1
        while await self._strategies_repo.get_by_owner_and_id(owner, candidate) is not None:
            n += 1
            candidate = f"{base}_{n}"
        return candidate

    @owner_scoped
    async def InstantiateTemplate(self, request, context):
        owner = self._caller_user_id(context)
        if (
            self._strategies_repo is None
            or self._strategy_templates_repo is None
            or self._template_intents_repo is None
        ):
            telemetry.record_template_instantiate(grpc.StatusCode.UNAVAILABLE)
            await context.abort(grpc.StatusCode.UNAVAILABLE, "strategy store unavailable")
            return
        tpl = await self._strategy_templates_repo.get(request.template_id)
        if tpl is None or tpl["retired_at"] is not None:
            telemetry.record_template_instantiate(grpc.StatusCode.NOT_FOUND)
            await context.abort(
                grpc.StatusCode.NOT_FOUND, f"template '{request.template_id}' not found"
            )
            return
        definition = json_format.ParseDict(
            tpl["payload"] or {}, analysis_pb2.StrategyDefinition(), ignore_unknown_fields=True
        )
        if request.strategy_id:
            if await self._strategies_repo.get_by_owner_and_id(owner, request.strategy_id):
                telemetry.record_template_instantiate(grpc.StatusCode.ALREADY_EXISTS)
                await context.abort(
                    grpc.StatusCode.ALREADY_EXISTS,
                    f"strategy '{request.strategy_id}' already exists",
                )
                return
            final_id = request.strategy_id
        else:
            final_id = await self._free_strategy_id(owner, definition.strategy_id)
        try:
            blend_refused = await self._require_admin_for_blend_id(context, final_id)
        except grpc.aio.AbortError:  # a real context.abort raises
            telemetry.record_template_instantiate(grpc.StatusCode.FAILED_PRECONDITION)
            raise
        if blend_refused:
            telemetry.record_template_instantiate(grpc.StatusCode.FAILED_PRECONDITION)
            return

        template_ids = list(
            dict.fromkeys(
                c.formula_id
                for c in definition.components
                if c.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA and c.formula_id
            )
        )
        intent_id = str(uuid.uuid4())
        meta = self._saga_request_meta(context)
        await self._template_intents_repo.create(
            {
                "intent_id": intent_id,
                "user_id": owner,
                "template_id": tpl["template_id"],
                "template_version": tpl["version"],
                "strategy_id": final_id,
            }
        )
        copies: dict[str, str] = {}
        if template_ids:
            try:
                resp = await self._indicators.InstantiateTemplate(
                    indicators_pb2.InstantiateTemplateRequest(
                        template_ids=template_ids, intent_id=intent_id
                    ),
                    metadata=meta,
                )
            except grpc.RpcError as e:
                await self._abort_intent(intent_id, meta)
                telemetry.record_template_instantiate(e.code())
                await context.abort(e.code(), e.details())
                return
            copies = dict(resp.formula_ids_by_template)
            missing = [t for t in template_ids if not copies.get(t)]
            if missing:
                await self._abort_intent(intent_id, meta)
                telemetry.record_template_instantiate(grpc.StatusCode.INTERNAL)
                await context.abort(
                    grpc.StatusCode.INTERNAL, f"no formula copy returned for {missing}"
                )
                return

        for comp in definition.components:
            if comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA and comp.formula_id:
                comp.formula_id = copies[comp.formula_id]
        definition.strategy_id = final_id
        definition.user_id = owner
        definition.active = False
        definition.live_enabled = False
        definition.ClearField("origin")
        del definition.warnings[:]
        definition_json = json_format.MessageToDict(definition, preserving_proto_field_name=True)

        async def _commit_intent(conn):
            return await self._template_intents_repo.cas(
                intent_id, "PENDING", "COMMITTED", conn=conn, user_id=owner
            )

        try:
            row = await self._strategies_repo.create_from_template(
                owner,
                final_id,
                definition.display_name,
                definition_json,
                tpl["template_id"],
                tpl["version"],
                commit_intent=_commit_intent,
            )
        except asyncpg.UniqueViolationError:
            await self._abort_intent(intent_id, meta)
            telemetry.record_template_instantiate(grpc.StatusCode.ALREADY_EXISTS)
            await context.abort(
                grpc.StatusCode.ALREADY_EXISTS, f"strategy '{final_id}' already exists"
            )
            return
        if row is None:
            # The sweep aborted this intent first; it owns deleting the copies.
            telemetry.record_template_instantiate(grpc.StatusCode.ABORTED)
            await context.abort(
                grpc.StatusCode.ABORTED, "template instantiation was aborted; retry"
            )
            return
        try:
            await self._finalize_intent(intent_id, meta)
        except Exception as e:  # the sweep finalizes a COMMITTED intent
            log.warning("template intent %s finalize deferred to sweep: %s", intent_id, e)
        created = _row_to_strategy_definition(row)
        await self._fill_template_origins([created.origin])
        telemetry.record_template_instantiate()
        return created

    @owner_scoped
    async def ScreenSymbols(self, request, context):
        """Screen a symbol universe against weighted criteria (feature 060).

        Delegates to the pure-ish ScreenerEngine, reusing the same source-weighted scoring
        as a backtest (FR-4) and ExecuteFormula invocation (FR-3). Fundamental criteria
        degrade to skipped when marketdata's GetFundamentals is unavailable (FR-5). Does not
        touch RunBacktest/ScoreStrategy (FR-8).
        """
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]

        # Source weights come from ingest.SignalSource.reliability_weight ([0,1]). Both analysis
        # read paths share the one _drain_source_weights helper.
        source_weights = await self._drain_source_weights(propagation_meta)

        engine = ScreenerEngine(
            self._marketdata,
            self._indicators,
            self._ingest,
            self._cfg,
            source_weights,
            compute_pool=self._compute,
        )

        # Enforce the overall scan deadline (default 120s).
        deadline = int_positive(self._cfg, "screener.max_duration_seconds", 120)
        try:
            resp = await asyncio.wait_for(
                engine.screen(request, propagation_meta), timeout=deadline
            )
        except TimeoutError:
            await context.abort(
                grpc.StatusCode.DEADLINE_EXCEEDED,
                f"screen exceeded {deadline}s deadline",
            )
            return
        except ValueError as e:
            # An unknown fundamental metric_name surfaces as INVALID_ARGUMENT rather than a
            # silent skip.
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, str(e))
            return
        # Mark rows the caller already holds (best-effort cross-ref).
        user_id = self._caller_user_id(context)
        try:
            held = await self._drain_held_symbols(user_id, propagation_meta)
        except _PositionsPageError as e:
            log.warning("ScreenSymbols: held cross-reference skipped for user=%s: %s", user_id, e)
            held = {}
        for r in resp.results:
            # _drain_held_symbols keys by normalized symbol, so normalize the membership test
            # (no-op for uppercase broker tickers; correct for mixed case).
            if _normalize_symbol(r.symbol) in held:
                r.held = True
        return resp

    async def RunFundamentalsScan(self, request, context):
        """Manually trigger one fundamentals signal producer scan (feature 062, admin-scoped).

        Reuses the producer's single ``run_once`` path so the scheduled loop and the manual
        trigger never diverge. Forwards the caller's propagation metadata to all outbound calls.
        """
        if not self._has_admin_scope(context):
            await context.abort(grpc.StatusCode.PERMISSION_DENIED, "admin scope required")
            return
        if self._fundsignal_loop is None:
            await context.abort(
                grpc.StatusCode.UNAVAILABLE, "fundamentals signal producer not initialized"
            )
            return

        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        return await self._fundsignal_loop.run_once(
            force=request.force,
            dry_run=request.dry_run,
            override_symbols=list(request.symbols) or None,
            metadata=propagation_meta,
        )

    # ── Opportunity queue + readiness (feature 083) ─────────────────────────────

    @owner_scoped
    async def EvaluateReadiness(self, request, context):
        """Trace a strategy's entry- or exit-rule conditions against recent bars for each requested
        symbol (feature 083). Returns per-symbol PASS/SOFT/FAIL leaves + a deterministic
        conviction ordinal. Propagates the C-03 header tuple on every outbound call.

        feature 138: ``request.rule`` selects which rule tree to trace — ``READINESS_RULE_EXIT``
        traces the ``exit_rule`` (so a held REDUCE/ADD opportunity's readiness panel explains the
        exit rule that actually fired, matching the queue's exit-derived conviction); UNSPECIFIED
        and ENTRY trace the ``entry_rule`` (the back-compat default — watchlist readiness relies on
        it)."""
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        if self._strategies_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "strategy store unavailable")
            return
        # Owner-scoped — uniform PERMISSION_DENIED on a non-owned/missing strategy.
        caller_user_id = self._caller_user_id(context)
        row = await self._strategies_repo.get_by_owner_and_id(caller_user_id, request.strategy_id)
        if row is None:
            await context.abort(
                grpc.StatusCode.PERMISSION_DENIED,
                f"strategy '{request.strategy_id}' not found or not owned",
            )
            return
        definition = _row_to_strategy_definition(row)
        # Trace the exit rule only when explicitly requested (held REDUCE/ADD panel); UNSPECIFIED/
        # ENTRY keep the entry-rule default so watchlist readiness is unchanged.
        rule = "exit" if request.rule == analysis_pb2.READINESS_RULE_EXIT else "entry"
        if self._read_source() == "projection" and self._eval_results_repo is not None:
            return await self._projection_readiness(caller_user_id, row, rule, request.symbols)
        # Interactive readiness path: per-component fan-out bounded by the shared component sem.
        evaluator = StrategyEvaluator(
            self._indicators, propagation_meta, component_sem=self._component_series_sem
        )
        range_msg = _recent_range(_READINESS_LOOKBACK_DAYS)
        # One benchmark load for the whole request (shared across request.symbols).
        benchmark_bars = await self._load_benchmark_bars_windowed(
            definition, range_msg, propagation_meta
        )
        # Feature 200 — fundamentals-only formula routing map (one GetFormula pass per request); the
        # per-symbol snapshot itself is loaded lazily in _readiness_for and memoized in _fund_snap.
        formula_fund_map = await self._formula_fundamentals(definition, propagation_meta)
        _fund_snap: dict = {}

        # FR-1 readiness cache: read the staleness window + definition fingerprint once, load the
        # request set in a single query. A fresh, fingerprint-matching, unexpired row serves FAST.
        now = datetime.now(UTC)
        stale_after = self._cfg.get_int_present("readiness.stale_after_seconds", 30)
        fingerprint = _definition_fingerprint(row["definition_json"])
        cached = (
            await self._readiness_cache_repo.read_many(
                caller_user_id, request.strategy_id, rule, list(request.symbols)
            )
            if self._readiness_cache_repo is not None
            else {}
        )

        def _benchmark_epoch():
            e = 0
            if benchmark_bars:
                for bench in benchmark_bars.values():
                    if bench:
                        e = max(e, bench[-1].time.seconds)
            return e

        # FR-2: SLOW per-symbol body gated by _bars_fetch_sem (opportunity bars-fetch bound, default
        # 2). FR-1: FAST serves a fresh cache hit WITHOUT the sem, a fetch, or a re-evaluation.
        # Returns (proto, staged_cache_row | None, computed_at). gather preserves request order.
        async def _readiness_for(symbol):
            c = cached.get(symbol)
            if c is not None and is_readiness_row_fresh(
                c,
                now=now,
                fingerprint=fingerprint,
                latest_bar_epoch=latest_bar_epoch.get(symbol, 0),
            ):
                return (
                    _symbol_readiness_from_json(c["readiness_json"], symbol),
                    None,
                    c["computed_at"],
                )
            # SLOW body extracted to the shared compute path (feature 180) so the interactive
            # handler and the readiness materializer produce byte-identical rows.
            fundamentals = await self._load_fundamentals(
                symbol, definition, propagation_meta, sem=self._bars_fetch_sem
            )
            # Feature 200 — snapshot fundamentals (NON-backtest → current row broadcast) on a
            # SEPARATE channel from the 198 PIT `fundamentals` above (C-16 PRESERVE @feature-198).
            fund_snap = await self._load_fundamentals_snapshot(
                definition,
                symbol,
                propagation_meta,
                formula_fund_map,
                sem=self._bars_fetch_sem,
                cache=_fund_snap,
            )
            staged = await compute_readiness_row(
                symbol,
                fetch_bars=self._fetch_bars_paged,
                bars_sem=self._bars_fetch_sem,
                evaluator=evaluator,
                definition=await self._sector_definition(definition, symbol, propagation_meta),
                range_msg=range_msg,
                propagation_meta=propagation_meta,
                benchmark_bars=benchmark_bars,
                rule=rule,
                fingerprint=fingerprint,
                strategy_id=request.strategy_id,
                user_id=caller_user_id,
                now=now,
                valid_until=now + timedelta(seconds=stale_after),
                benchmark_epoch=_benchmark_epoch(),
                fundamentals=fundamentals,
                formula_fundamentals=formula_fund_map,
                formula_fundamentals_data=fund_snap,
            )
            return _readiness_to_proto(staged["readiness_json"]), staged, now

        # Feature 180: bar_epoch-aware FAST gate. Fetch each distinct symbol's latest 1d-bar epoch
        # ONCE, before the gather (C-08: fill-before-loop, never lazily inside it), so a new daily
        # bar busts a still-in-window cached row. GetDataCoverage is a MIN/MAX/COUNT metadata read;
        # bound the scan to a narrow recent window (we only consume .latest) so this per-symbol
        # per-read probe stays cheap. Best-effort — a coverage miss (0) never falsely busts a row.
        latest_bar_epoch: dict[str, int] = {}
        coverage_range = _recent_range(_READINESS_COVERAGE_PROBE_DAYS)
        for symbol in dict.fromkeys(request.symbols):
            try:
                cov = await self._marketdata.GetDataCoverage(
                    marketdata_pb2.GetDataCoverageRequest(
                        symbol=symbol,
                        timeframe=common_pb2.Timeframe.TIMEFRAME_1DAY,
                        range=coverage_range,
                    ),
                    metadata=propagation_meta,
                )
                latest_bar_epoch[symbol] = cov.latest.seconds
            except Exception as e:  # best-effort — a coverage miss never blocks the read
                log.warning("EvaluateReadiness: GetDataCoverage failed for %s: %s", symbol, e)
                latest_bar_epoch[symbol] = 0

        pairs = await asyncio.gather(*[isolated(_readiness_for(s)) for s in request.symbols])
        results = []
        failures: list[tuple[str, Exception]] = []
        for symbol, (result, exc) in zip(request.symbols, pairs, strict=True):
            if exc is not None:
                # Feature 308 @AC-2: the failing symbol is returned empty and never staged.
                failures.append((symbol, exc))
                result = (_symbol_readiness_from_json({}, symbol), None, now)
            results.append(result)
        log_isolation_tally(log, "evaluate_readiness", failures, len(request.symbols))
        protos = [r[0] for r in results]
        staged_rows = [r[1] for r in results if r[1] is not None]
        # Persist the SLOW rows once, out of the per-symbol hot path (best-effort — a write failure
        # never fails the read, mirroring the opportunity recompute).
        if staged_rows and self._readiness_cache_repo is not None:
            try:
                await self._readiness_cache_repo.upsert_many(staged_rows)
            except Exception as e:  # noqa: BLE001 — cache write is best-effort
                log.warning("EvaluateReadiness: readiness cache upsert failed: %s", e)
        # FR-5: computed_at = the OLDEST per-symbol computed_at served — never fresher than that.
        resp = analysis_pb2.EvaluateReadinessResponse(readiness=protos)
        served = [r[2] for r in results if r[2] is not None]
        if served:
            resp.computed_at.FromDatetime(min(served))
        return resp

    @owner_scoped
    async def GetWatchlistReadiness(self, request, context):
        """Cache-first readiness decoration for a keyset page of a watchlist's bound
        (symbol, strategy_id) pairs (feature 181). The server derives the pairs from the OWNER'S OWN
        watchlist over the existing analysis→portfolio edge (anti-IDOR; no reverse cycle),
        reads the readiness cache ONLY (never a SLOW compute in the RPC body), and classifies each
        pair four ways — sentinel(bar_epoch<0)→UNKNOWN, fresh→RESOLVED (inline SymbolReadiness),
        else→PENDING — kicking a best-effort background refresh for the not-fresh pairs. Owner from
        the x-user-id header; body carries no user_id. Propagates the C-03 header trio."""
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        if self._portfolio is None or self._strategies_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "watchlist/strategy store unavailable")
            return
        caller_user_id = self._caller_user_id(context)

        # Watchlist read over the existing analysis→portfolio stub; portfolio enforces ownership
        # server-side from the forwarded x-user-id. A portfolio failure is the RPC's own error.
        try:
            wl_resp = await self._portfolio.GetWatchlist(
                portfolio_pb2.GetWatchlistRequest(watchlist_id=request.watchlist_id),
                metadata=propagation_meta,
            )
        except grpc.aio.AioRpcError as e:
            await context.abort(e.code(), e.details())
            return

        # Total order over the owner's bound pairs, then keyset slice (drift-proof — ListPositions
        # precedent, NOT ListOpportunities' offset). Only bound pairs (strategy_id != "").
        pairs = sorted(
            {(b.symbol, b.strategy_id) for b in wl_resp.watchlist.bindings if b.strategy_id}
        )
        cursor = _decode_pair_token(request.page.page_token)
        if cursor is not None:
            pairs = [p for p in pairs if p > cursor]
        page_size = (
            request.page.page_size
            if request.page.page_size > 0
            else _DEFAULT_WATCHLIST_READINESS_PAGE_SIZE
        )
        page_pairs = pairs[:page_size]
        next_token = _encode_pair_token(page_pairs[-1]) if len(pairs) > page_size else ""

        now = datetime.now(UTC)
        if self._read_source() == "projection" and self._eval_results_repo is not None:
            return await self._projection_watchlist_readiness(
                caller_user_id, page_pairs, next_token, now
            )

        # Probe each distinct page symbol's latest 1d-bar epoch ONCE (bar_epoch-aware freshness),
        # bounded/best-effort (a miss → 0 never falsely busts). Mirrors EvaluateReadiness's probe.
        page_symbols = list(dict.fromkeys(sym for sym, _ in page_pairs))
        latest_bar_epoch: dict[str, int] = {}
        coverage_range = _recent_range(_READINESS_COVERAGE_PROBE_DAYS)
        for symbol in page_symbols:
            try:
                cov = await self._marketdata.GetDataCoverage(
                    marketdata_pb2.GetDataCoverageRequest(
                        symbol=symbol,
                        timeframe=common_pb2.Timeframe.TIMEFRAME_1DAY,
                        range=coverage_range,
                    ),
                    metadata=propagation_meta,
                )
                latest_bar_epoch[symbol] = cov.latest.seconds
            except Exception as e:  # best-effort — a coverage miss never blocks the read
                log.warning("GetWatchlistReadiness: GetDataCoverage failed for %s: %s", symbol, e)
                latest_bar_epoch[symbol] = 0

        # Classify per distinct strategy on the page (cache read only). Group symbols per strategy.
        by_strategy: dict[str, list[str]] = {}
        for sym, sid in page_pairs:
            by_strategy.setdefault(sid, []).append(sym)

        # (symbol, strategy_id) -> (state, SymbolReadiness|None, computed_at)
        classified: dict[tuple[str, str], tuple[int, object, datetime]] = {}
        not_fresh: dict[str, list[str]] = {}  # strategy_id -> symbols to refresh
        for sid, syms in by_strategy.items():
            srow = await self._strategies_repo.get_by_owner_and_id(caller_user_id, sid)
            if srow is None:
                # Binding to a non-owned/missing strategy — cannot evaluate; degrade to UNKNOWN
                # (best-effort per row, FR-5), never a kick.
                for sym in syms:
                    classified[(sym, sid)] = (
                        analysis_pb2.READINESS_STATE_UNKNOWN,
                        None,
                        now,
                    )
                continue
            fingerprint = _definition_fingerprint(srow["definition_json"])
            cached = (
                await self._readiness_cache_repo.read_many(caller_user_id, sid, "entry", syms)
                if self._readiness_cache_repo is not None
                else {}
            )
            for sym in syms:
                c = cached.get(sym)
                lbe = latest_bar_epoch.get(sym, 0)
                if c is not None and c["bar_epoch"] < 0:
                    # Data-unavailable sentinel → UNKNOWN (checked first). Re-kick only after the
                    # cooldown so a persistently-down source retries at most once per window.
                    classified[(sym, sid)] = (
                        analysis_pb2.READINESS_STATE_UNKNOWN,
                        None,
                        c["computed_at"],
                    )
                    if now - c["computed_at"] > timedelta(seconds=_READINESS_UNKNOWN_RETRY_SECONDS):
                        not_fresh.setdefault(sid, []).append(sym)
                elif c is not None and is_readiness_row_fresh(
                    c, now=now, fingerprint=fingerprint, latest_bar_epoch=lbe
                ):
                    classified[(sym, sid)] = (
                        analysis_pb2.READINESS_STATE_RESOLVED,
                        _symbol_readiness_from_json(c["readiness_json"], sym),
                        c["computed_at"],
                    )
                else:
                    classified[(sym, sid)] = (
                        analysis_pb2.READINESS_STATE_PENDING,
                        None,
                        c["computed_at"] if c is not None else now,
                    )
                    not_fresh.setdefault(sid, []).append(sym)

        # Fire the best-effort, guard-set-deduped background refresh for the not-fresh pairs.
        if not_fresh:
            self._kick_readiness_refresh(caller_user_id, not_fresh, propagation_meta)

        rows = []
        for sym, sid in page_pairs:
            state, readiness, computed_at = classified[(sym, sid)]
            row_msg = analysis_pb2.WatchlistReadinessRow(symbol=sym, strategy_id=sid, state=state)
            if readiness is not None:
                row_msg.readiness.CopyFrom(readiness)
            if computed_at is not None:
                row_msg.computed_at.FromDatetime(computed_at)
            rows.append(row_msg)
        return analysis_pb2.GetWatchlistReadinessResponse(
            rows=rows,
            page=common_pb2.PageResponse(next_page_token=next_token),
        )

    async def _projection_readiness(self, user_id, row, rule, symbols):
        """EvaluateReadiness from stored result rows (feature 369, design.md § 6): no call."""
        now = datetime.now(UTC)
        stored = await self._eval_results_repo.latest(
            user_id,
            row["strategy_id"],
            list(symbols),
            _definition_fingerprint(row["definition_json"]),
        )
        protos, served = [], []
        for symbol in symbols:
            r = stored.get(symbol)
            if r is not None and r["failure"] in (None, "formula_unreadable"):
                protos.append(_symbol_readiness_from_json(r[f"{rule}_readiness"], symbol))
                served.append(r["computed_at"])
            else:
                protos.append(_symbol_readiness_from_json({}, symbol))
                served.append(now)
        resp = analysis_pb2.EvaluateReadinessResponse(readiness=protos)
        if served:
            resp.computed_at.FromDatetime(min(served))
        return resp

    async def _projection_watchlist_readiness(self, user_id, page_pairs, next_token, now):
        """GetWatchlistReadiness from stored result rows (feature 369, design.md § 6): no call."""
        by_strategy: dict[str, list[str]] = {}
        for sym, sid in page_pairs:
            by_strategy.setdefault(sid, []).append(sym)
        classified: dict[tuple[str, str], tuple[int, object, datetime]] = {}
        missing: list[tuple[str, str]] = []
        for sid, syms in by_strategy.items():
            srow = await self._strategies_repo.get_by_owner_and_id(user_id, sid)
            if srow is None:
                for sym in syms:
                    classified[(sym, sid)] = (analysis_pb2.READINESS_STATE_UNKNOWN, None, now)
                continue
            stored = await self._eval_results_repo.latest(
                user_id, sid, syms, _definition_fingerprint(srow["definition_json"])
            )
            for sym in syms:
                r = stored.get(sym)
                if r is None:
                    if srow["active"]:
                        missing.append((sym, sid))
                    else:
                        classified[(sym, sid)] = (analysis_pb2.READINESS_STATE_UNKNOWN, None, now)
                elif r["failure"] in (None, "formula_unreadable"):
                    classified[(sym, sid)] = (
                        analysis_pb2.READINESS_STATE_RESOLVED,
                        _symbol_readiness_from_json(r["entry_readiness"], sym),
                        r["computed_at"],
                    )
                else:
                    classified[(sym, sid)] = (
                        analysis_pb2.READINESS_STATE_UNKNOWN,
                        None,
                        r["computed_at"],
                    )
        if missing:
            arriving = await self._eval_results_repo.can_arrive(
                user_id, sorted({sym for sym, _ in missing}), now=now
            )
            for sym, sid in missing:
                state = (
                    analysis_pb2.READINESS_STATE_PENDING
                    if sym in arriving
                    else analysis_pb2.READINESS_STATE_UNKNOWN
                )
                classified[(sym, sid)] = (state, None, now)
        rows = []
        for sym, sid in page_pairs:
            state, readiness, computed_at = classified[(sym, sid)]
            row_msg = analysis_pb2.WatchlistReadinessRow(symbol=sym, strategy_id=sid, state=state)
            if readiness is not None:
                row_msg.readiness.CopyFrom(readiness)
            row_msg.computed_at.FromDatetime(computed_at)
            rows.append(row_msg)
        return analysis_pb2.GetWatchlistReadinessResponse(
            rows=rows,
            page=common_pb2.PageResponse(next_page_token=next_token),
        )

    def _kick_readiness_refresh(self, user_id: str, by_strategy: dict, propagation_meta) -> None:
        """Fire-and-forget background readiness refresh for GetWatchlistReadiness not-fresh pairs
        (feature 181). Guard-set deduped per (owner, strategy_id, symbol); bars gated by the
        materializer's OWN semaphore (never the interactive one — feature-176 priority-inversion
        guard); stamps the 24h materializer backstop so a warmed page stays RESOLVED across polls.
        Mirrors _kick_opportunity_recompute; a refresh failure never touches the RPC response."""
        triples: list[tuple[str, str]] = []
        for sid, syms in by_strategy.items():
            for sym in syms:
                key = (user_id, sid, sym)
                if key in self._readiness_kicking:
                    continue
                self._readiness_kicking.add(key)
                triples.append((sid, sym))
        if not triples:
            return

        async def _run():
            try:
                now = datetime.now(UTC)
                valid_window = self._cfg.get_int_present(
                    "readiness_materializer.valid_window_hours", 24
                )
                range_msg = _recent_range(_READINESS_LOOKBACK_DAYS)
                grouped: dict[str, list[str]] = {}
                for sid, sym in triples:
                    grouped.setdefault(sid, []).append(sym)
                staged_all = []
                failures: list[tuple[str, Exception]] = []
                for sid, syms in grouped.items():
                    srow = await self._strategies_repo.get_by_owner_and_id(user_id, sid)
                    if srow is None:
                        continue
                    definition = _row_to_strategy_definition(srow)
                    fingerprint = _definition_fingerprint(srow["definition_json"])
                    evaluator = StrategyEvaluator(
                        self._indicators, propagation_meta, component_sem=self._component_series_sem
                    )
                    benchmark_bars = await self._load_benchmark_bars_windowed(
                        definition, range_msg, propagation_meta
                    )
                    bench_epoch = 0
                    if benchmark_bars:
                        for bench in benchmark_bars.values():
                            if bench:
                                bench_epoch = max(bench_epoch, bench[-1].time.seconds)
                    fundamentals_cache: dict[str, list] = {}  # feature 198 — per-symbol PIT dedup
                    # feature 200 — routing map (one GetFormula pass) + per-symbol snapshot dedup.
                    formula_fund_map = await self._formula_fundamentals(
                        definition, propagation_meta
                    )
                    fund_snap_cache: dict[str, list] = {}
                    valid_until = readiness_valid_until(now, valid_window_hours=valid_window)

                    async def _kick_row(sym):
                        fundamentals = await self._load_fundamentals(
                            sym,
                            definition,
                            propagation_meta,
                            sem=self._readiness_materializer_bars_sem,
                            cache=fundamentals_cache,
                        )
                        fund_snap = await self._load_fundamentals_snapshot(
                            definition,
                            sym,
                            propagation_meta,
                            formula_fund_map,
                            sem=self._readiness_materializer_bars_sem,
                            cache=fund_snap_cache,
                        )
                        return await compute_readiness_row(
                            sym,
                            fetch_bars=self._fetch_bars_paged,
                            bars_sem=self._readiness_materializer_bars_sem,
                            evaluator=evaluator,
                            definition=await self._sector_definition(
                                definition, sym, propagation_meta
                            ),
                            range_msg=range_msg,
                            propagation_meta=propagation_meta,
                            benchmark_bars=benchmark_bars,
                            rule="entry",
                            fingerprint=fingerprint,
                            strategy_id=sid,
                            user_id=user_id,
                            now=now,
                            valid_until=valid_until,
                            benchmark_epoch=bench_epoch,
                            fundamentals=fundamentals,
                            formula_fundamentals=formula_fund_map,
                            formula_fundamentals_data=fund_snap,
                        )

                    for sym in syms:
                        staged, exc = await isolated(_kick_row(sym))
                        if exc is not None:
                            failures.append((sym, exc))
                            staged = unavailable_readiness_row(
                                sym,
                                rule="entry",
                                fingerprint=fingerprint,
                                strategy_id=sid,
                                user_id=user_id,
                                now=now,
                                valid_until=valid_until,
                            )
                        staged_all.append(staged)
                log_isolation_tally(log, "readiness_kick", failures, len(triples))
                if staged_all and self._readiness_cache_repo is not None:
                    await self._readiness_cache_repo.upsert_many(staged_all)
            except Exception as e:  # a refresh failure never fails the read
                log.warning("readiness refresh kick failed for user=%s: %s", user_id, e)
            finally:
                for sid, sym in triples:
                    self._readiness_kicking.discard((user_id, sid, sym))

        asyncio.get_event_loop().create_task(_run())

    @owner_scoped
    async def QueryPnLPatterns(self, request, context):
        """Ranked P&L-attribution factors (feature 042). Reads the raw pnl_pattern_samples for the
        symbol (optionally narrowed by strategy/time) and buckets at QUERY time (design § 3):
        indicator
        factors into quantile buckets, signal factors by presence; drops buckets below
        ``analysis.patterns.min_sample_count``; splits positive/negative by ``avg_pnl_impact``,
        ranking each by |impact| desc under ``request.limit``. Owner-scoped DB-only read (FR-7)."""
        trading_mode = await _required_trading_mode(request, context)
        if trading_mode is None:
            return None
        if self._pnl_samples_repo is None:
            return analysis_pb2.QueryPnLPatternsResponse()

        from_ts = request.from_ts.ToDatetime() if request.HasField("from_ts") else None
        to_ts = request.to_ts.ToDatetime() if request.HasField("to_ts") else None
        samples = await self._pnl_samples_repo.query(
            user_id=self._caller_user_id(context),
            symbol=request.symbol,
            trading_mode=trading_mode,
            strategy_id=request.strategy_id,
            from_ts=from_ts,
            to_ts=to_ts,
        )

        min_sample = self._cfg.get_int("patterns.min_sample_count", 5)
        bucket_count = int_positive(self._cfg, "patterns.indicator_bucket_count", 5)
        factors = bucket_pnl_factors(samples, min_sample=min_sample, bucket_count=bucket_count)

        positive = sorted(
            (f for f in factors if f.avg_pnl_impact > 0),
            key=lambda f: abs(f.avg_pnl_impact),
            reverse=True,
        )
        negative = sorted(
            (f for f in factors if f.avg_pnl_impact < 0),
            key=lambda f: abs(f.avg_pnl_impact),
            reverse=True,
        )
        limit = request.limit or len(factors)
        return analysis_pb2.QueryPnLPatternsResponse(
            positive_factors=positive[:limit],
            negative_factors=negative[:limit],
        )

    async def _resolve_source_names(self, propagation_meta) -> dict[str, str]:
        """Best-effort slug → display_name from ingest ListSignalSources (feature 029). An ingest
        failure yields {} so every slug falls back to itself — which also satisfies AC-9 (a source
        registered after ship, unknown to this map, still appears keyed by its slug)."""
        try:
            resp = await self._ingest.ListSignalSources(
                ingest_pb2.ListSignalSourcesRequest(include_inactive=True),
                metadata=propagation_meta,
            )
        except grpc.RpcError as e:
            log.warning("_resolve_source_names: ListSignalSources failed: %s", e)
            return {}
        return {src.slug: (src.display_name or src.slug) for src in resp.sources}

    @owner_scoped
    async def GetAttribution(self, request, context):
        """Per-source attribution over closed positions (feature 029). Aggregates
        042's analysis.pnl_positions (net = realized_pnl - fees_total) + order_snapshots.signals
        (winner-takes-all conviction). Owner-scoped via x-user-id; read-only, DB-only."""
        trading_mode = await _required_trading_mode(request, context)
        if trading_mode is None:
            return None
        caller = self._caller_user_id(context)
        if self._pnl_positions_repo is None or self._order_snapshots_repo is None:
            return analysis_pb2.GetAttributionResponse()

        start = request.start.ToDatetime() if request.HasField("start") else None
        end = request.end.ToDatetime() if request.HasField("end") else None
        rows = await self._pnl_positions_repo.list_closed_for_attribution(
            user_id=caller, trading_mode=trading_mode, start=start, end=end
        )

        trade_count: dict[str, float] = {}
        win_count: dict[str, float] = {}
        total_pnl: dict[str, float] = {}
        return_sum: dict[str, float] = {}
        return_weight: dict[str, float] = {}

        for row in rows:
            inputs = await self._order_snapshots_repo.attribution_inputs_for_position(
                row["position_id"]
            )
            # Collapse the position's snapshot signals to each source's peak conviction.
            source_values: dict[str, float] = {}
            for snap in inputs:
                for sig in _parse_signals(snap.get("signals")):
                    src = sig.get("source") or ""
                    if not src:
                        continue
                    val = float(sig.get("value") or 0.0)
                    if src not in source_values or val > source_values[src]:
                        source_values[src] = val
            weights = attribute_trade(source_values)
            if not weights:
                continue  # manual / no-signal trade — excluded from per-source metrics (AC-3)
            net = float(row.get("realized_pnl") or 0.0) - float(row.get("fees_total") or 0.0)
            win = net > 0.0  # net of fees (AC-6/AC-10/AC-11)
            # Approximate cost basis: |earliest snapshot price × quantity| (v1 approximation).
            cost_basis = 0.0
            if inputs:
                first = inputs[0]
                cost_basis = abs(
                    float(first.get("price") or 0.0) * float(first.get("quantity") or 0.0)
                )
            for src, w in weights.items():
                trade_count[src] = trade_count.get(src, 0.0) + w
                if win:
                    win_count[src] = win_count.get(src, 0.0) + w
                total_pnl[src] = total_pnl.get(src, 0.0) + w * net
                if (
                    cost_basis > 0.0
                ):  # a 0 cost basis (degraded snapshot) is excluded from the mean only
                    return_sum[src] = return_sum.get(src, 0.0) + w * (net / cost_basis)
                    return_weight[src] = return_weight.get(src, 0.0) + w

        source_filter = request.source_id or ""  # optional slug filter (AC-7)
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        # Only the caller-visible (own + system) sources: a legacy snapshot may name a foreign slug.
        names = await self._resolve_source_names(propagation_meta) if trade_count else {}
        surviving = [
            s for s in trade_count if s in names and (not source_filter or s == source_filter)
        ]

        attributions = []
        for src in surviving:
            tc = trade_count[src]
            wc = win_count.get(src, 0.0)
            rw = return_weight.get(src, 0.0)
            attributions.append(
                analysis_pb2.SourceAttribution(
                    source_id=src,
                    source_name=names.get(src, src),
                    trade_count=tc,
                    win_count=wc,
                    win_rate=(wc / tc) if tc > 0 else 0.0,
                    avg_return=(return_sum.get(src, 0.0) / rw) if rw > 0 else 0.0,
                    total_pnl=total_pnl.get(src, 0.0),
                )
            )
        return analysis_pb2.GetAttributionResponse(attributions=attributions)

    @owner_scoped
    async def GetIndicatorSeries(self, request, context):
        """Per-component historical indicator series for a strategy over the caller's own bar window
        (feature 125, FR-6). Reuses ``StrategyEvaluator._compute_component`` per declared component
        in this handler's OWN loop — never the shared ``evaluate_conditions_traced`` that
        ``ListOpportunities`` depends on — under a process-lifetime semaphore, with per-component
        fault isolation: a component that fails to compute populates ``ComponentSeries.error`` and
        never fails the whole RPC. ``None`` points (warm-up head / NaN / gap) round-trip as an unset
        ``DoubleValue``, never a fabricated ``0.0`` (AC-4a / P-03). Owner-scoped like
        ``EvaluateReadiness`` (feature 133). Overrides use the current sector (feature 375)."""
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        if self._strategies_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "strategy store unavailable")
            return
        caller_user_id = self._caller_user_id(context)
        row = await self._strategies_repo.get_by_owner_and_id(caller_user_id, request.strategy_id)
        if row is None:
            await context.abort(
                grpc.StatusCode.PERMISSION_DENIED,
                f"strategy '{request.strategy_id}' not found or not owned",
            )
            return
        definition = await self._sector_definition(
            _row_to_strategy_definition(row), request.symbol, propagation_meta
        )
        # ScoreStrategy already acquires _component_series_sem at its call site — pass None to
        # avoid a double-acquire (SERIAL assembly inside the already-held bound).
        evaluator = StrategyEvaluator(self._indicators, propagation_meta, component_sem=None)
        closes = list(request.closes)
        component_series = []
        # feature 200 — fundamentals-only formula routing map (one GetFormula pass per RPC).
        formula_warmups: dict[str, int] = {}
        formula_fund_map = await self._formula_fundamentals(
            definition, propagation_meta, warmups=formula_warmups
        )
        # Sequential loop (no gather) so the singleton semaphore bounds cross-request compute.
        # Benchmark components compute on the benchmark's own bars, aligned onto request.times.
        # Fundamental operands (feature 198) and fundamentals-only formulas (feature 200) also need
        # the request-times date timeline for the as-of carry-forward / epoch broadcast join.
        eval_dates = (
            [t.ToDatetime(tzinfo=UTC).date() for t in request.times]
            if any(
                c.source_symbol
                or c.kind == analysis_pb2.COMPONENT_KIND_FUNDAMENTAL
                or (
                    c.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA
                    and formula_fund_map.get(c.formula_id)
                )
                for c in definition.components
            )
            else None
        )
        # feature 198 — the evaluated symbol's PIT fundamentals, fetched once per RPC (single
        # symbol); None unless a component is a fundamental operand.
        fundamentals = await self._load_fundamentals(request.symbol, definition, propagation_meta)
        # feature 200 — snapshot fundamentals (NON-backtest) on the SEPARATE formula channel.
        fund_snap = await self._load_fundamentals_snapshot(
            definition, request.symbol, propagation_meta, formula_fund_map
        )
        for comp in definition.components:
            try:
                async with self._component_series_sem:
                    if comp.source_symbol:
                        bench_bars = await self._benchmark_series_bars(
                            comp, list(request.times), evaluator, propagation_meta
                        )
                        series_map = await evaluator._assemble_component_series(
                            comp,
                            closes,
                            eval_dates,
                            {comp.source_symbol: bench_bars} if bench_bars else {},
                        )
                    elif comp.kind == analysis_pb2.COMPONENT_KIND_FUNDAMENTAL:
                        series_map = await evaluator._assemble_component_series(
                            comp, closes, eval_dates, None, fundamentals
                        )
                    elif (
                        comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA
                        and formula_fund_map.get(comp.formula_id)
                    ):
                        # feature 200 — fundamentals-only formula: fed only its declared metrics
                        # (snapshot on this surface), never the request closes.
                        series_map = await evaluator._assemble_component_series(
                            comp,
                            closes,
                            eval_dates,
                            None,
                            fundamentals,
                            formula_fund_map,
                            fund_snap,
                        )
                    else:
                        series_map = await evaluator._compute_component(comp, closes)
                named = [
                    analysis_pb2.NamedSeries(
                        name=name,
                        # A None point (warm-up head / NaN / gap) → an IndicatorValue with `value`
                        # UNSET (proto3 explicit presence), never a fabricated 0.0 (AC-4a / P-03).
                        values=[
                            analysis_pb2.IndicatorValue(value=v)
                            if v is not None
                            else analysis_pb2.IndicatorValue()
                            for v in series
                        ],
                    )
                    for name, series in series_map.items()
                ]
                component_series.append(
                    analysis_pb2.ComponentSeries(
                        ref_name=comp.ref_name,
                        kind=comp.kind,
                        series=named,
                        first_value_bars=warmup.first_value_bars(
                            comp, formula_warmups, formula_fund_map
                        ),
                    )
                )
            # Per-component fault isolation: catches FormulaExecutionError + any sandbox/RPC error
            # (broad by design — one bad component must not fail the whole RPC).
            except Exception as e:  # noqa: BLE001
                component_series.append(
                    analysis_pb2.ComponentSeries(
                        ref_name=comp.ref_name, kind=comp.kind, error=_component_error_text(e)
                    )
                )
        return analysis_pb2.GetIndicatorSeriesResponse(
            times=request.times, components=component_series
        )

    @owner_scoped
    async def ListOpportunities(self, request, context):
        """Pure read of the materialized per-user opportunity queue (feature 097). The Universe
        (active signals ∪ held positions ∪ watchlist ``(symbol, strategy)`` bindings) is computed
        and persisted to ``analysis.opportunities`` by ``_compute_opportunities``; this RPC just
        reads it back, LEFT JOIN ``opportunity_actions`` to drop DISMISS + active SNOOZE, ranked
        by ``(1-w)·conviction + w·signal_axis`` (the independent signal axis — Option 2/OR-G).

        Freshness (lazy compute-on-read + stale-while-revalidate — OR-A/OR-B):
        - **Cold** (never materialized): feature 185 FR-4 — **non-blocking**. Kick a background
          recompute and return an empty page with ``computing=True`` (or ``compute_failed=True``
          after ``_OPPORTUNITY_COMPUTE_MAX_ATTEMPTS`` consecutive failures); the client polls. No
          synchronous compute under the per-user lock.
        - **Empty universe** (a fresh empty-compute stamp): serve empty with **neither** flag set —
          the distinctness proof vs. cold (feature 177 FR-3 kick preserved).
        - **Stale** (rows exist but all expired): serve the stale rows immediately and kick a
          background recompute; the UI shows ``computed_at`` as "as of".
        - **Fresh**: read and serve.
        """
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        user_id = self._caller_user_id(context)

        if self._opportunities_repo is None:  # no-DB test path
            return analysis_pb2.ListOpportunitiesResponse(page=common_pb2.PageResponse())

        # Simple offset pagination (page_token = integer offset).
        page_size = request.page.page_size if request.page.page_size > 0 else _DEFAULT_OPP_PAGE_SIZE
        try:
            offset = int(request.page.page_token) if request.page.page_token else 0
        except ValueError:
            offset = 0
        budget_ms = int_positive(
            self._cfg, "opportunity.read_db_budget_ms", _DEFAULT_OPP_READ_DB_BUDGET_MS
        )

        q = _OpportunityQueueRead()
        err = None
        try:
            if self._db_pool is not None:
                async with budgeted_read(self._db_pool, budget_ms / 1000) as bc:
                    await self._read_opportunity_queue(
                        self._opps_repo_factory(bc),
                        self._state_repo_factory(bc),
                        user_id,
                        request,
                        offset,
                        q,
                    )
            else:  # injected-repo test path: no pool, no budget
                await self._read_opportunity_queue(
                    self._opportunities_repo,
                    self._opportunity_compute_state_repo,
                    user_id,
                    request,
                    offset,
                    q,
                )
        except Exception as e:  # an external CancelledError propagates unlogged
            err = e
        finally:
            if q.kick_full:
                self._kick_opportunity_recompute(user_id, propagation_meta)
            if q.retry_symbols:
                self._kick_opportunity_retry(user_id, q.retry_symbols, propagation_meta)
        if err is not None:
            if is_transient_db_error(err):
                log.warning(
                    "ListOpportunities: opportunities store unavailable (%s: %s); "
                    "returning UNAVAILABLE",
                    type(err).__name__,
                    err,
                )
                await context.abort(
                    grpc.StatusCode.UNAVAILABLE, "opportunities store unavailable; retry"
                )
                return None  # a non-raising abort (test contexts) must not serve a response
            log.error(
                "ListOpportunities: opportunities read failed (%s: %s)", type(err).__name__, err
            )
            raise err

        rows = q.rows
        window = rows[offset : offset + page_size]
        next_token = str(offset + page_size) if offset + page_size < len(rows) else ""
        opps = [_row_to_opportunity(r) for r in window]
        # Read-time live-market enrichment, AFTER ranking, so the live quote never enters the
        # conviction/ORDER BY path.
        await self._enrich_opportunities_live(opps, propagation_meta)
        return analysis_pb2.ListOpportunitiesResponse(
            opportunities=opps,
            page=common_pb2.PageResponse(next_page_token=next_token),
            computing=q.computing,
            compute_failed=q.compute_failed,
            available_sources=q.available,
        )

    async def _read_opportunity_queue(self, opps, state_repo, user_id, request, offset, q) -> None:
        """The ListOpportunities DB phase, filling ``q``. Statements run strictly sequentially
        (one budgeted connection); kicks are only recorded, never fired, here."""
        w = self._cfg.get_float("opportunity.signal_rank_weight", 0.3)
        # feature 190 — server-side filters/sort forwarded from the request into the read.
        req_sources = list(request.sources)
        req_symbol = _normalize_symbol(request.symbol) if request.symbol else ""
        rows = await opps.read(
            user_id,
            request.min_conviction,
            w,
            include_expired=True,
            sources=req_sources,
            action_filter=request.action_filter,
            sort=request.sort,
            symbol=req_symbol,
        )
        now = datetime.now(UTC)
        expired = [r for r in rows if r["valid_until"] <= now]
        if any(not _is_live_only_row(r.get("provenance")) for r in expired):
            # (i)/(ii) an expired curated row: serve stale, revalidate in the background.
            q.kick_full = True
            q.served_include_expired = True  # feature 190 O7 — facet matches served freshness
        elif len(expired) < len(rows):
            if expired:
                # (iv) never kicks: every expiry kick would schedule another one a cycle later.
                rows = await opps.read(
                    user_id,
                    request.min_conviction,
                    w,
                    include_expired=False,
                    sources=req_sources,
                    action_filter=request.action_filter,
                    sort=request.sort,
                    symbol=req_symbol,
                )
                telemetry.record_opportunity_read_reissue()
            # feature 185 FR-5 — surgical read-time recovery. On a FRESH read, a served row that
            # is data-unavailable and older than the retry cooldown gets a per-symbol recovery
            # (not the full universe). Not on the cold/empty or stale branches (the stale branch
            # already fires a full recompute). Deduped by the _opportunity_retrying guard.
            if user_id not in self._opportunity_retrying:
                q.retry_symbols = {
                    r["symbol"]
                    for r in rows
                    if "unavailable" in (r.get("provenance") or [])
                    and r.get("computed_at") is not None
                    and (now - r["computed_at"]).total_seconds()
                    > _OPPORTUNITY_UNAVAILABLE_RETRY_SECONDS
                }
        elif not await opps.has_fresh(user_id):
            # fresh-but-filtered-empty falls through: no kick, empty page (365 FR-1)
            n = await opps.count_for_user(user_id)
            q.kick_full = True  # cold or all-stale: revalidate in the background
            if n == 0:
                # Cold read (never materialized) OR a legitimately-empty universe. Feature 177
                # FR-3: a still-fresh empty stamp serves empty WITHOUT a pending flag (@AC-6
                # distinctness); otherwise (feature 185 FR-4) the cold read is non-blocking and
                # reports computing, or compute_failed once the attempts are exhausted (@AC-7).
                state = await state_repo.get(user_id) if state_repo is not None else None
                if not (state is not None and datetime.now(UTC) < state["valid_until"]):
                    if (
                        self._opportunity_compute_failures.get(user_id, 0)
                        >= _OPPORTUNITY_COMPUTE_MAX_ATTEMPTS
                    ):
                        q.compute_failed = True
                    else:
                        q.computing = True
            else:
                # All rows stale: serve stale now, revalidate in the background.
                q.served_include_expired = True  # feature 190 O7 — facet matches served freshness
                rows = await opps.read(
                    user_id,
                    request.min_conviction,
                    w,
                    include_expired=True,
                    sources=req_sources,
                    action_filter=request.action_filter,
                    sort=request.sort,
                    symbol=req_symbol,
                )
        else:
            rows = []  # (v) only expired live-only rows here, fresh rows elsewhere: an empty page
        q.rows = rows
        # feature 190 — the source-facet, computed only on page 0 (offset==0; the client reads it),
        # scoped to the SAME freshness that produced the served rows (O1/O7) and independent of the
        # request filters (O3) so a selected source can never vanish from the chip menu (@AC-12).
        q.available = (
            await opps.available_sources(user_id, include_expired=q.served_include_expired)
            if offset == 0
            else []
        )

    async def _enrich_opportunities_live(self, opps, propagation_meta) -> None:
        """Attach live_price / change_pct to already-ranked Opportunities (feature 095).

        Read-time only — never called from _compute_opportunities, so the live quote is never a
        ranking input (FR-8/AC-14). One BatchGetLatestPrice under asyncio.wait_for (no semaphore),
        deduped per symbol per pass; prev_close is served from marketdata's cache/DB. A
        GetLatestPrice miss or RPC error leaves the live fields UNSET (AC-11) and never aborts the
        read.

        Sparkline bars were removed from the server-side enrichment path (latency M-1) — the UI
        fetches them asynchronously via its own getBars calls, decoupling the heavyweight bars RPC
        from the critical ListOpportunities read latency.
        """
        if not opps:
            return
        # FR-4: a short success-only memo skips the live RPC for a symbol re-enriched within
        # the window (0 disables the memo → always fetch). Read once per pass (F-07).
        ttl = self._cfg.get_int_present("opportunity.live_enrich_ttl_seconds", 20)
        enrich_ms = int_positive(
            self._cfg,
            "opportunity.live_enrich_timeout_ms",
            _DEFAULT_OPP_LIVE_ENRICH_TIMEOUT_MS,
        )
        # Dedup the marketdata reads per symbol — several opportunities can share one symbol.
        by_symbol: dict[str, list] = {}
        for opp in opps:
            by_symbol.setdefault(opp.symbol, []).append(opp)

        def _apply_live_fields(targets: list, last_price, prev_close) -> None:
            for opp in targets:
                if last_price is not None:
                    opp.live_price = last_price
                    if prev_close is not None and prev_close != 0.0:
                        opp.change_pct = (last_price - prev_close) / prev_close

        # Partition symbols into memo-hit vs needs-fetch.
        needs_fetch: list[str] = []
        for symbol, targets in by_symbol.items():
            if ttl > 0:
                cached = self._live_enrich_memo.get(symbol)
                if cached is not None and time.monotonic() < cached[0]:
                    m = cached[1]
                    _apply_live_fields(targets, m["last_price"], m["prev_close"])
                    continue
            needs_fetch.append(symbol)

        if not needs_fetch:
            return

        # Batch price data — one RPC for all symbols (AC-8).
        price_by_symbol: dict[str, tuple] = {}
        try:
            price_resp = await asyncio.wait_for(
                self._marketdata.BatchGetLatestPrice(
                    marketdata_pb2.BatchGetLatestPriceRequest(symbols=needs_fetch),
                    metadata=propagation_meta,
                ),
                timeout=enrich_ms / 1000,
            )
            for sp in price_resp.results:
                lp = sp.last_price if sp.HasField("last_price") else None
                pc = sp.prev_close if sp.HasField("prev_close") else None
                price_by_symbol[sp.symbol] = (lp, pc)
        except Exception as e:
            log.warning(
                "_enrich_opportunities_live: BatchGetLatestPrice failed (%s: %s); "
                "serving unenriched",
                type(e).__name__,
                e,
            )

        # Apply results per symbol, memoize full successes (AC-11 omit-not-fabricate).
        for symbol in needs_fetch:
            targets = by_symbol[symbol]
            last_price, prev_close = price_by_symbol.get(symbol, (None, None))
            if ttl > 0 and last_price is not None:
                self._live_enrich_memo[symbol] = (
                    time.monotonic() + ttl,
                    {"last_price": last_price, "prev_close": prev_close},
                )
            _apply_live_fields(targets, last_price, prev_close)

    # ── Materialized-queue compute (feature 097) ────────────────────────────────

    def _opportunity_lock(self, user_id: str) -> "asyncio.Lock":
        """Lazily-created per-user compute lock (OR-A). asyncio.Lock is non-reentrant."""
        lock = self._opportunity_locks.get(user_id)
        if lock is None:
            lock = asyncio.Lock()
            self._opportunity_locks[user_id] = lock
        return lock

    def _live_only_cycle_days(self) -> int:
        """feature 366 — the single read of the live-only rotation cycle bound (days)."""
        return int_positive(self._cfg, "opportunity.live_only_cycle_max_days", 3)

    def _log_live_only_shortfall(
        self, user_id: str, pool_size: int, n: int, cycle_days: int
    ) -> None:
        """feature 366 FR-2a — operators alert on this exact INFO text; it fires only when the
        (projected_computes, per_compute, cycle_days) key changes, and is labelled in computes."""
        projected = -(-pool_size // n)
        key = (projected, n, cycle_days)
        if self._live_only_shortfall_key.get(user_id) == key:
            return
        self._live_only_shortfall_key[user_id] = key
        if projected > cycle_days:
            log.info(
                "opportunity live-only rotation shortfall: user=%s pool=%d per_compute=%d "
                "projected_computes=%d cycle_max_days=%d",
                user_id,
                pool_size,
                n,
                projected,
                cycle_days,
            )

    async def _replace_and_stamp_compute_state(
        self, user_id: str, rows, propagation_meta=None, cursor=None
    ) -> None:
        """Replace the user's materialized rows, then (feature 177 FR-3) stamp the empty-universe
        compute-state when the compute yielded nothing. An empty ``replace_for_user`` DELETEs
        without inserting, so ``count_for_user`` stays 0 and every poll recomputes; the stamp
        records a short ``valid_until`` window so the empty result is served without a synchronous
        recompute until it elapses. Stamping is best-effort (mirrors the recompute try/except) — it
        never fails the write path. ``propagation_meta`` is accepted for call-site symmetry (the
        DB-only stamp needs no header trio). A non-None live-only ``cursor`` (feature 366) commits
        in the same transaction as the queue replace; the empty stamp stays outside, after it."""
        if cursor is not None and self._opportunity_compute_state_repo is not None:
            async with self._opportunities_repo.transaction() as conn:
                await self._opportunities_repo.replace_for_user(user_id, rows, conn=conn)
                await self._opportunity_compute_state_repo.write_cursor(user_id, cursor, conn=conn)
        else:
            await self._opportunities_repo.replace_for_user(user_id, rows)
        if not rows and self._opportunity_compute_state_repo is not None:
            ttl = max(1, self._cfg.get_int_present("opportunity.empty_recompute_ttl_seconds", 30))
            try:
                await self._opportunity_compute_state_repo.upsert(
                    user_id, datetime.now(UTC) + timedelta(seconds=ttl)
                )
            except Exception as e:  # best-effort — a stamp failure never fails the read/refresh
                log.warning("empty-universe compute-state stamp failed for user=%s: %s", user_id, e)

    def _kick_opportunity_recompute(self, user_id: str, propagation_meta) -> None:
        """Fire-and-forget background recompute (stale-while-revalidate). Guarded so a burst of
        stale reads kicks exactly one recompute per user at a time."""
        if user_id in self._opportunity_recomputing:
            return
        self._opportunity_recomputing.add(user_id)

        async def _run():
            try:
                async with self._opportunity_lock(user_id):
                    rows, cursor = await self._compute_opportunities(user_id, propagation_meta)
                    await self._replace_and_stamp_compute_state(
                        user_id, rows, propagation_meta, cursor=cursor
                    )
                # feature 185 FR-4 — a successful recompute clears the terminal-failed counter.
                self._opportunity_compute_failures.pop(user_id, None)
                telemetry.record_opportunity_recompute("full", "ok")
            except Exception as e:  # a recompute failure never takes down the loop/read
                # feature 185 FR-4 — count consecutive failures so a persistently-failing cold
                # compute surfaces compute_failed (@AC-7) rather than "computing" forever.
                self._opportunity_compute_failures[user_id] = (
                    self._opportunity_compute_failures.get(user_id, 0) + 1
                )
                log.warning(
                    "opportunity recompute failed for user=%s: %s", user_id, e, exc_info=True
                )
                telemetry.record_opportunity_recompute("full", "failed")
            finally:
                self._opportunity_recomputing.discard(user_id)

        asyncio.get_event_loop().create_task(_run())

    def _kick_opportunity_retry(self, user_id: str, symbols, propagation_meta) -> None:
        """feature 185 FR-5 — generic, reusable fire-and-forget SURGICAL recovery: re-fetch +
        re-evaluate ONLY ``symbols`` (a bounded per-symbol footprint, NOT a full-universe recompute,
        the scalable choice under a marketdata outage) and heal their data-unavailable rows
        UPDATE-in-place. Built generic for later fundsignal adoption (feature 186); wired only into
        opportunities here.

        Skipped when a full recompute is already in flight (it heals these too) or a retry is
        already running for this user (dedup); the retry guard is cleared in a ``finally``."""
        if user_id in self._opportunity_recomputing or user_id in self._opportunity_retrying:
            return
        self._opportunity_retrying.add(user_id)

        async def _run():
            try:
                async with self._opportunity_lock(user_id):
                    await self._retry_unavailable_symbols(user_id, set(symbols), propagation_meta)
                telemetry.record_opportunity_recompute("retry", "ok")
            except Exception as e:  # a surgical retry failure never takes down the read
                log.warning("opportunity surgical retry failed for user=%s: %s", user_id, e)
                telemetry.record_opportunity_recompute("retry", "failed")
            finally:
                self._opportunity_retrying.discard(user_id)

        asyncio.get_event_loop().create_task(_run())

    async def _retry_unavailable_symbols(
        self, user_id: str, symbols: set, propagation_meta
    ) -> None:
        """Re-fetch + re-evaluate only the data-unavailable rows for ``symbols`` and heal them in
        place (feature 185 FR-5). Never resurrects a dropped row (heal-only UPDATE via
        ``replace_symbols``); re-drains active signals so a healed row restores BOTH conviction and
        ``signal_axis`` (@AC-8); a row still unavailable keeps the sentinel with computed_at
        re-stamped (cooldown holds); and a recovered watchlist×strategy ENTRY pair also upserts the
        fresh readiness-cache subset, success-only (@AC-9). Runs the fetch on the background sem
        (FR-3) and NEVER stamps the empty-universe compute-state (that stays the full compute's
        concern — @AC-4 untouched). A timeout or RpcError keeps the row ``unavailable``; any
        other failure rewrites it to ``evaluation_failed`` (terminal for the heal, mirroring the
        compute)."""
        w = self._cfg.get_float("opportunity.signal_rank_weight", 0.3)
        current = await self._opportunities_repo.read(user_id, 0.0, w, include_expired=True)
        targets = [
            r
            for r in current
            if r["symbol"] in symbols and "unavailable" in (r.get("provenance") or [])
        ]
        if not targets:
            return

        evaluator = StrategyEvaluator(
            self._indicators, propagation_meta, component_sem=self._component_series_sem
        )
        range_msg = _recent_range(_READINESS_LOOKBACK_DAYS)
        window_hours = int_positive(self._cfg, "opportunity.valid_window_hours", 24)

        # Re-drain active signals once so a healed row restores signal_axis (both axes, @AC-8).
        signals = await self._drain_active_signals(propagation_meta)
        now_utc = datetime.now(UTC)
        half_life = self._cfg.get_float_present("scoring.signal_decay_half_life_hours", 24.0)
        # feature 199 — composite_score fusion params (same reads as the main compute pass).
        composite_k = self._cfg.get_float_present("scoring.composite_shrinkage_k", 1.0)
        composite_w_readiness = self._cfg.get_float_present(
            "scoring.composite_weight_readiness", 1.0
        )
        composite_w_signal = self._cfg.get_float_present("scoring.composite_weight_signal", 1.0)
        source_weights = await self._drain_source_weights(propagation_meta)
        signals_by_symbol: dict[str, list] = {}
        for sig in signals:
            signals_by_symbol.setdefault(_normalize_symbol(sig.symbol), []).append(sig)

        def _axis_for(sym: str) -> float:
            axis = 0.0
            for sig in signals_by_symbol.get(_normalize_symbol(sym), []):
                axis = max(axis, _signal_decay(sig, source_weights, now_utc, half_life)[0])
            return axis

        def _composite_for(sym: str, readiness: dict) -> "float | None":
            # feature 199 — recompute the composite for a HEALED row through the SAME fusion as the
            # main path. best_direction is anchored on RAW conviction (like _compute_opportunities),
            # not the decayed measure, so heal and compute agree byte-for-byte.
            contribs: list[tuple[str, float]] = []
            best_direction = ""
            best_raw = -1.0
            for sig in signals_by_symbol.get(_normalize_symbol(sym), []):
                eff = _signal_decay(sig, source_weights, now_utc, half_life)[0]
                contribs.append((sig.direction, eff))
                if sig.conviction > best_raw:
                    best_raw = sig.conviction
                    best_direction = sig.direction
            scored: list[tuple[float, float]] = []
            if readiness["total_conditions"] > 0:
                scored.append((composite_w_readiness, readiness["conviction"]))
            if contribs:
                scored.append(
                    (composite_w_signal, _composite_signal_subscore(contribs, best_direction))
                )
            return _composite_score(scored, composite_k)

        strat_rows: dict[str, dict | None] = {}

        async def _strategy_row(strategy_id: str):
            # Owner-scoped row (same active + live_enabled gate as _load_strategy_definition),
            # cached per distinct strategy. The ROW (not just definition) is needed for the
            # readiness fingerprint (@AC-9).
            if strategy_id not in strat_rows:
                row = await self._strategies_repo.get_by_owner_and_id(user_id, strategy_id)
                strat_rows[strategy_id] = (
                    row
                    if row is not None and row.get("active") and row.get("live_enabled")
                    else None
                )
            return strat_rows[strategy_id]

        benchmark_cache: dict[str, list] = {}
        fundamentals_cache: dict[str, list] = {}  # feature 198 — per-symbol PIT history dedup
        # feature 200 — routing map keyed by formula_id (shared across strategies) + snapshot dedup.
        formula_fund_cache: dict[str, _FormulaRead] = {}
        fund_snap_cache: dict[str, list] = {}
        heal_failures: dict = {}  # feature 215 — this heal's loader failures (guard input)
        fund_gate = self._cfg.get_bool("backtest.fundamentals.enabled", False)
        skip_labels: list[tuple[str, dict]] = []
        session_end_seconds = 0
        heal_rows: list[dict] = []
        readiness_stage: list[dict] = []
        failures: list[tuple[str, Exception]] = []
        for r in targets:
            sym = r["symbol"]
            strat = r["strategy_id"]
            provenance = list(r.get("provenance") or [])
            readiness = _empty_readiness(sym)
            rule = "exit" if "position" in provenance else "entry"
            still_unavailable = True  # until a fetch + eval both succeed
            unreadable = False
            eval_failed = False
            row = await _strategy_row(strat) if strat else None
            definition = _row_to_strategy_definition(row) if row is not None else None
            benchmark_bars = None
            if definition is not None:
                try:
                    async with self._readiness_materializer_bars_sem:
                        bars = await self._fetch_bars_paged(sym, range_msg, propagation_meta)
                except Exception as e:  # noqa: BLE001 — bars fetch still best-effort per symbol
                    log.warning("surgical retry: bars fetch still failing for %s: %s", sym, e)
                else:
                    try:
                        benchmark_bars = await self._load_benchmark_bars_windowed(
                            definition,
                            range_msg,
                            propagation_meta,
                            cache=benchmark_cache,
                            sem=self._readiness_materializer_bars_sem,
                        )
                        fundamentals = await self._load_fundamentals(
                            sym,
                            definition,
                            propagation_meta,
                            sem=self._readiness_materializer_bars_sem,
                            cache=fundamentals_cache,
                            failures=heal_failures,
                        )
                        formula_fund_map = await self._formula_fundamentals(
                            definition,
                            propagation_meta,
                            cache=formula_fund_cache,
                            failures=heal_failures,
                        )
                        fund_snap = await self._load_fundamentals_snapshot(
                            definition,
                            sym,
                            propagation_meta,
                            formula_fund_map,
                            sem=self._readiness_materializer_bars_sem,
                            cache=fund_snap_cache,
                            failures=heal_failures,
                        )
                        avail = assess(
                            definition,
                            formula_fund_map,
                            [_bar_date(b) for b in bars],
                            symbol=sym,
                            pit=fundamentals,
                            snap=fund_snap,
                            failures=heal_failures,
                            gate_enabled=fund_gate,
                            bars_failed=not bars,
                        )
                        if rule == "entry" and avail is Availability.UNAVAILABLE:
                            # Feature 215 (@AC-13): heal into the skip row; COALESCE rewrites
                            # action.
                            skip_readiness = _empty_readiness(sym)
                            skip_labels.append((sym, skip_readiness))
                            heal_rows.append(
                                {
                                    "opportunity_key": r["opportunity_key"],
                                    "action": int(analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED),
                                    "conviction": 0.0,
                                    "readiness_json": skip_readiness,
                                    "signal_axis": 0.0,
                                    "provenance": [p for p in provenance if p != "unavailable"]
                                    + ["fundamentals_unavailable"],
                                    "thesis": r.get("thesis", ""),
                                    "valid_until": None,
                                    "composite_score": None,
                                    "_healed": True,
                                }
                            )
                            if bars:
                                session_end_seconds = max(
                                    session_end_seconds, bars[-1].time.seconds
                                )
                            continue
                        if avail is Availability.UNKNOWN:  # an outage stays unavailable and retries
                            log.warning("surgical retry: fundamentals still unknown for %s", sym)
                        else:
                            readiness = await evaluator.evaluate_conditions_traced(
                                await self._sector_definition(definition, sym, propagation_meta),
                                bars,
                                sym,
                                rule=rule,
                                benchmark_bars=benchmark_bars,
                                fundamentals=fundamentals,
                                formula_fundamentals=formula_fund_map,
                                formula_fundamentals_data=fund_snap,
                            )
                            still_unavailable = False
                            unreadable = bool(readiness.get("formula_unreadable"))
                            if bars:
                                session_end_seconds = max(
                                    session_end_seconds, bars[-1].time.seconds
                                )
                    except Exception as e:
                        # A timeout or RpcError keeps the row `unavailable`; any other failure
                        # rewrites it to `evaluation_failed`. CancelledError propagates.
                        if _is_transient_formula_error(e):
                            log.warning(
                                "surgical retry: indicator RPC still failing for %s: %s", sym, e
                            )
                        else:
                            eval_failed = True
                            still_unavailable = False
                        failures.append((sym, e))

            if still_unavailable:
                # Keep the sentinel + zeroed axes; replace_symbols re-stamps computed_at (cooldown),
                # and the existing valid_until is preserved (never extend a dead row).
                if "unavailable" not in provenance:
                    provenance.append("unavailable")
                heal_rows.append(
                    {
                        "opportunity_key": r["opportunity_key"],
                        "conviction": 0.0,
                        "readiness_json": readiness,
                        "signal_axis": 0.0,
                        "provenance": provenance,
                        "thesis": r.get("thesis", ""),
                        "valid_until": r["valid_until"],
                        # both axes absent → NULL, matching the main path's sym_unavailable branch.
                        "composite_score": None,
                        "_healed": False,
                    }
                )
                continue

            if eval_failed:
                # Mirrors the unreadable branch. No cache row is staged (success-only, feature-185
                # @AC-9), and dropping `unavailable` keeps the heal selector from picking it again.
                held = rule == "exit"
                provenance = [
                    p for p in provenance if p not in ("unavailable", EVALUATION_FAILED_PROVENANCE)
                ] + [EVALUATION_FAILED_PROVENANCE]
                marked = {
                    "opportunity_key": r["opportunity_key"],
                    "conviction": 0.0,
                    "readiness_json": readiness,
                    "signal_axis": _axis_for(sym) if held else 0.0,
                    "provenance": provenance,
                    "thesis": r.get("thesis", ""),
                    "valid_until": None,  # filled with the fresh window post-loop
                    "composite_score": _composite_for(sym, readiness) if held else None,
                    "_healed": True,
                }
                if not held:
                    marked["action"] = int(analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED)
                heal_rows.append(marked)
                continue

            if unreadable:
                # feature 289 — a held row omits `action` so replace_symbols keeps the stored one
                # (COALESCE); a non-held row binds UNSPECIFIED and is zeroed like the skip row.
                held = rule == "exit"
                provenance = [
                    p for p in provenance if p not in ("unavailable", "formula_unreadable")
                ] + ["formula_unreadable"]
                marked = {
                    "opportunity_key": r["opportunity_key"],
                    "conviction": 0.0,
                    "readiness_json": readiness,
                    "signal_axis": _axis_for(sym) if held else 0.0,
                    "provenance": provenance,
                    "thesis": r.get("thesis", ""),
                    "valid_until": None,  # filled with the fresh window post-loop
                    "composite_score": _composite_for(sym, readiness) if held else None,
                    "_healed": True,
                }
                if not held:
                    marked["action"] = int(analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED)
                heal_rows.append(marked)
            else:
                # Healed — drop the sentinel, restore BOTH ranking axes.
                provenance = [p for p in provenance if p != "unavailable"]
                heal_rows.append(
                    {
                        "opportunity_key": r["opportunity_key"],
                        "conviction": readiness["conviction"],
                        "readiness_json": readiness,
                        "signal_axis": _axis_for(sym),
                        "provenance": provenance,
                        "thesis": r.get("thesis", ""),
                        "valid_until": None,  # filled with the fresh window post-loop
                        "composite_score": _composite_for(sym, readiness),
                        "_healed": True,
                    }
                )
            # @AC-9 — a recovered watchlist×strategy ENTRY pair also refreshes the readiness cache
            # (success-only). Reuses compute_readiness_row + upsert_many; a still-down re-fetch
            # (bar_epoch < 0) is NOT staged.
            if (
                rule == "entry"
                and "watchlist" in provenance
                and strat
                and row is not None
                and self._readiness_cache_repo is not None
            ):
                try:
                    benchmark_epoch = 0
                    if benchmark_bars:
                        for bench in benchmark_bars.values():
                            if bench:
                                benchmark_epoch = max(benchmark_epoch, bench[-1].time.seconds)
                    # feature 198 — cache hit (this symbol's PIT history was loaded above for the
                    # eval).
                    fundamentals = await self._load_fundamentals(
                        sym,
                        definition,
                        propagation_meta,
                        sem=self._readiness_materializer_bars_sem,
                        cache=fundamentals_cache,
                    )
                    staged = await compute_readiness_row(
                        sym,
                        fetch_bars=self._fetch_bars_paged,
                        bars_sem=self._readiness_materializer_bars_sem,
                        evaluator=evaluator,
                        definition=await self._sector_definition(definition, sym, propagation_meta),
                        range_msg=range_msg,
                        propagation_meta=propagation_meta,
                        benchmark_bars=benchmark_bars,
                        rule="entry",
                        fingerprint=_definition_fingerprint(row["definition_json"]),
                        strategy_id=strat,
                        user_id=user_id,
                        now=now_utc,
                        valid_until=readiness_valid_until(now_utc, valid_window_hours=window_hours),
                        benchmark_epoch=benchmark_epoch,
                        fundamentals=fundamentals,
                        # feature 200 — same map/snapshot computed for the eval above (healed path
                        # only reached when the fetch+eval succeeded, so both are in scope for this
                        # symbol).
                        formula_fundamentals=formula_fund_map,
                        formula_fundamentals_data=fund_snap,
                    )
                    if staged.get("bar_epoch", -1) >= 0:  # success-only
                        readiness_stage.append(staged)
                except Exception as e:
                    failures.append((sym, e))

        log_isolation_tally(log, "opportunity_heal", failures, len(targets))
        # Healed rows get a fresh window (session date + valid_window, fall back to now); a still-
        # unavailable row keeps its existing valid_until.
        session_end = (
            datetime.fromtimestamp(session_end_seconds, tz=UTC)
            if session_end_seconds > 0
            else datetime.now(UTC)
        )
        healed_valid_until = session_end + timedelta(hours=window_hours)
        cycle_days = self._live_only_cycle_days()
        for hr in heal_rows:
            if hr.pop("_healed", False):
                hr["valid_until"] = (
                    datetime.now(UTC) + timedelta(days=cycle_days)
                    if _is_live_only_row(hr["provenance"])
                    else healed_valid_until
                )
        await self._label_fundamentals_skip_rows(skip_labels, propagation_meta)

        await self._opportunities_repo.replace_symbols(user_id, heal_rows)
        # feature 200 — the heal changed some composites, so re-fold each touched symbol's WHOLE row
        # set and re-stamp the symbol-uniform symbol_score (byte-parity with a full compute over the
        # same inputs). Same shared fold; owner-gated by the symbol's own persisted rows.
        ss_gamma = min(
            max(self._cfg.get_float_present("scoring.symbol_score_decay", 0.5), 0.0), 0.99
        )
        ss_floor = self._cfg.get_float_present("scoring.strategy_weight_floor", 0.5)
        for sym in {r["symbol"] for r in targets}:
            terms = await self._opportunities_repo.symbol_composite_terms(user_id, sym)
            owned = {t["strategy_id"] for t in terms if t.get("strategy_id")}
            score = _symbol_score_for_group(
                terms, self._owner_grade_lookup(user_id, owned), ss_gamma, ss_floor
            )
            await self._opportunities_repo.stamp_symbol_score(user_id, sym, score)
        if readiness_stage:
            try:
                await self._readiness_cache_repo.upsert_many(readiness_stage)
            except Exception as e:  # noqa: BLE001 — readiness-cache heal is best-effort
                log.warning("surgical retry: readiness-cache upsert failed for %s: %s", user_id, e)

    def _owner_grade_lookup(self, user_id: str, owned_ids: "set[str]"):
        """feature 200 — build the ``grade_lookup(strategy_id) -> (overall_score, provisional)``
        closure for the symbol_score fold, owner-gated: a strategy_id NOT in ``owned_ids`` (or with
        no cached score) reads ``(None, False)`` so ``_strategy_weight`` falls to the floor. The
        grade cache is owner-keyed (feature 224), so only ``user_id``'s own grades can weight their
        roll-up (anti-IDOR, fails.md:1153)."""

        def _lookup(sid: str) -> "tuple[float | None, bool]":
            sc = self._strategies.get((user_id, sid)) if sid in owned_ids else None
            if sc is None:
                return (None, False)
            return (sc.overall_score, sc.provisional)

        return _lookup

    async def _compute_opportunities(
        self, user_id: str, propagation_meta, *, observe_only: bool = False
    ) -> tuple[list[dict], "str | None | Observation"]:
        """Build the user's opportunity Universe and return persistable row dicts (feature 097).

        Universe = active signals (QuerySignals) ∪ held positions (ListPositions) ∪ watchlist
        ``(symbol, strategy)`` bindings (ListWatchlists) — all over already-wired edges; the new
        ``ListWatchlists`` call is a new method on the existing portfolio channel, not a new edge.

        Attribution: a watchlist binding → its ``strategy_id`` (traced); everything else is
        **unattributed** (``strategy_id=""``, no trace, 0/0) — held positions carry no portfolio
        strategy, so none is fabricated (P-03). Readiness uses the entry-rule trace for entry
        candidates and the **exit-rule trace** for held+attributed candidates (FR-8). The signal
        contributes to a candidate exactly once, on the separate ``signal_axis`` — never folded
        into readiness (FR-3/AC-4). Multiple origins for one ``(symbol, strategy)`` collapse into
        a single row whose ``provenance`` lists them all (FR-4/AC-2).

        ``observe_only`` (feature 385 parity) returns ``(rows, Observation)``: no shortfall log, no
        shared component semaphore, and drain degradation recorded; callers write nothing.
        """
        degraded: list[str] = []
        drain_kw = {"degraded": degraded} if observe_only else {}
        signals, held_value_by_symbol, bindings, source_weights = await asyncio.gather(
            self._drain_active_signals(propagation_meta, **drain_kw),
            self._drain_held_symbols(user_id, propagation_meta),
            self._drain_watchlist_bindings(propagation_meta, **drain_kw),
            self._drain_source_weights(propagation_meta),
        )
        # One reference instant per compute pass, captured AFTER asyncio.gather — prevents
        # timestamp staleness equal to the duration of the slowest drain.
        now_utc = datetime.now(UTC)
        half_life = self._cfg.get_float_present("scoring.signal_decay_half_life_hours", 24.0)
        # feature 199 — composite_score fusion params, read once per pass (deterministic).
        composite_k = self._cfg.get_float_present("scoring.composite_shrinkage_k", 1.0)
        composite_w_readiness = self._cfg.get_float_present(
            "scoring.composite_weight_readiness", 1.0
        )
        composite_w_signal = self._cfg.get_float_present("scoring.composite_weight_signal", 1.0)
        # feature 200 — symbol_score fold params. γ read-clamped to [0, 0.99]: a configured γ≥1
        # stops the rank-decay (γ=1) or inverts it (γ>1 up-weights the tail), breaking @AC-3; a
        # configured 0 collapses the fold to the top term. floor = neutral grade weight (>0, @AC-7).
        symbol_score_decay = min(
            max(self._cfg.get_float_present("scoring.symbol_score_decay", 0.5), 0.0), 0.99
        )
        strategy_weight_floor = self._cfg.get_float_present("scoring.strategy_weight_floor", 0.5)
        missing_ingested_at_count = 0
        total_signal_count = len(signals)

        # Index the origins by normalized symbol.
        watchlist_by_symbol: dict[str, set[str]] = {}
        for sym, strat in bindings:
            watchlist_by_symbol.setdefault(_normalize_symbol(sym), set()).add(strat)
        signals_by_symbol: dict[str, list] = {}
        for sig in signals:
            signals_by_symbol.setdefault(_normalize_symbol(sig.symbol), []).append(sig)
        held_norm = set(held_value_by_symbol)  # keys already normalized

        # Live-strategy symbol coverage: a held/signal symbol covered by a live strategy surfaces
        # that strategy's trace. list_live_enabled is owner-scoped (no cross-user attribution).
        live_by_symbol: dict[str, set[str]] = {}
        created_at_by_strategy: dict[str, object] = {}
        # (sym, strat) pairs where sym is deny-listed AND within pre-deny coverage become muted
        # rows below (held+denied keeps its exit; non-held gets a 0/0 placeholder).
        denied_covered: list[tuple[str, str]] = []
        if self._strategies_repo is not None:
            from app.engine.live_loop import (  # noqa: PLC0415 (avoids import cycle)
                resolve_fundamentals_universe,
                resolve_universe,
            )

            # resolve_universe.union is the strategy's pre-deny coverage (allowlist override, else
            # watchlist ∪ held ∪ signals-iff-eligible), already normalized.
            wl_set = set(watchlist_by_symbol)
            sig_set = set(signals_by_symbol)
            live_rows = list(await self._strategies_repo.list_live_enabled(user_id))
            # feature 168: the blend force-run runs on the fundamentals universe and nowhere else —
            # the queue MUST apply the same restriction as the live loop, else it over-attributes.
            blend_id = blend_strategy_id(self._cfg)
            blend_enabled = self._cfg.get_bool("engine.fundamentals_blend_enabled", True)
            blend_active = blend_enabled and any(r["strategy_id"] == blend_id for r in live_rows)
            fundamentals_universe = (
                await resolve_fundamentals_universe(self._ingest, self._marketdata, self._cfg)
                if blend_active
                else set()
            )
            for row in live_rows:
                definition = _row_to_strategy_definition(row)
                if definition.strategy_id == blend_id and not (
                    blend_active and fundamentals_universe
                ):
                    continue  # blend inactive/empty → contributes no queue rows (loop-skip parity)
                resolved = resolve_universe(
                    definition,
                    wl_set,
                    held_norm,
                    sig_set,
                    blend_id=blend_id,
                    fundamentals_universe=fundamentals_universe,
                )
                for sym in resolved.union:
                    live_by_symbol.setdefault(sym, set()).add(row["strategy_id"])
                created_at_by_strategy[row["strategy_id"]] = row["created_at"]
                for sym in resolved.denied & resolved.union:
                    denied_covered.append((sym, row["strategy_id"]))

        # Per-symbol live-attribution fan-out cap, applied ONLY at candidate-CREATION sites. The
        # exclude-before-slice order is LOAD-BEARING so the budget goes to genuinely-new strategies.
        max_live_strats = int_positive(self._cfg, "opportunity.max_live_strategies_per_symbol", 5)

        def _capped_live(sym: str, exclude=frozenset()) -> list[str]:
            return sorted(
                live_by_symbol.get(sym, set()) - exclude,
                key=lambda s: created_at_by_strategy[s],
            )[:max_live_strats]

        candidates: dict[tuple[str, str], dict] = {}

        def _candidate(sym: str, strat: str) -> dict:
            key = (sym, strat)
            c = candidates.get(key)
            if c is None:
                c = {
                    "symbol": sym,
                    "strategy_id": strat,
                    "provenance": [],  # ordered, de-duplicated
                    "signal_axis": 0.0,
                    "thesis": "",
                    "is_watchlist": False,
                    "is_held": False,
                    "is_live": False,
                    "muted": False,  # on the strategy's deny list
                    "best_direction": "",
                    "_best_sig_conv": -1.0,
                    # feature 199 — (direction, decayed_conviction) per contributing signal, for
                    # the composite signal sub-score. Local sig_contribs is not visible in _row_for.
                    "_composite_sig_contribs": [],
                }
                candidates[key] = c
            return c

        def _add_provenance(c: dict, origin: str) -> None:
            if origin and origin not in c["provenance"]:
                c["provenance"].append(origin)

        # 1. Watchlist bindings — each (symbol, strategy) is a ready-made candidate.
        for sym, strats in watchlist_by_symbol.items():
            for strat in strats:
                c = _candidate(sym, strat)
                c["is_watchlist"] = True
                _add_provenance(c, "watchlist")
                # Tag (never cap) a watchlist strategy that is also live-covered.
                if strat in live_by_symbol.get(sym, set()):
                    c["is_live"] = True
                    _add_provenance(c, "live_strategy")

        # 2. Held positions — attribute to each watchlist strategy, plus bounded live-covered
        #    strategies; else an unattributed (symbol, "") row. Every held symbol yields ≥1 row.
        max_live_held = int_positive(self._cfg, "opportunity.max_live_held_symbols_per_compute", 20)
        live_eligible_held = [
            sym
            for sym in held_norm
            if _capped_live(sym, exclude=watchlist_by_symbol.get(sym, set()))
        ]
        ranked_held = sorted(
            live_eligible_held,
            key=lambda sym: (-held_value_by_symbol.get(sym, 0.0), sym),
        )
        held_live_budget = set(ranked_held[:max_live_held])
        for sym in held_norm:
            watch = watchlist_by_symbol.get(sym, set())
            live_all = live_by_symbol.get(sym, set())
            live_new = _capped_live(sym, exclude=watch) if sym in held_live_budget else []
            targets = list(watch | set(live_new)) if (watch or live_new) else [""]
            for strat in targets:
                c = _candidate(sym, strat)
                c["is_held"] = True
                _add_provenance(c, "position")
                if strat in live_all:
                    c["is_live"] = True
                    _add_provenance(c, "live_strategy")

        # 2b. Live-only symbols — distinct NON-held symbols with both an active signal and live
        #     coverage get a new live-attributed row, bounded per compute. Pre-seeds the row.
        def _new_live_strats(sym: str) -> list[str]:
            # _capped_live with no exclude — exclude-before-slice would breach the per-symbol cap.
            return [s for s in _capped_live(sym) if (sym, s) not in candidates]

        # The − held_norm exclusion is load-bearing: a held symbol here would produce a wrongly
        # entry-traced duplicate (held symbols already got their exit-traced rows above).
        live_signal_symbols = (signals_by_symbol.keys() & live_by_symbol.keys()) - held_norm
        competitive_pool = [sym for sym in live_signal_symbols if _new_live_strats(sym)]
        # feature 366: the per-compute chunk limit of the live-only rotation (feature 131's cap).
        max_live_only = int_positive(self._cfg, "opportunity.max_live_only_symbols_per_compute", 20)
        cycle_days = self._live_only_cycle_days()
        pool = sorted(competitive_pool)
        if pool:
            state = (
                await self._opportunity_compute_state_repo.get(user_id)
                if self._opportunity_compute_state_repo is not None
                else None
            )
            chunk, new_cursor = _rotation_chunk(
                pool, (state or {}).get("live_only_cursor"), max_live_only
            )
            if not observe_only:
                self._log_live_only_shortfall(user_id, len(pool), max_live_only, cycle_days)
            stored = (
                await self._opportunities_repo.read_attributed_rows(user_id)
                if self._opportunities_repo is not None
                else []
            )
        else:
            chunk, new_cursor, stored = [], None, []
        for sym in chunk:
            for strat in _new_live_strats(sym):
                c = _candidate(sym, strat)
                c["is_live"] = True
                _add_provenance(c, "live_strategy")

        # Carry selection (feature 366 D-12), from data known before step 3. (a)+(b) make every
        # carried symbol non-held, which (c)'s denied_covered test relies on (D-15).
        denied_covered_set = set(denied_covered)
        chunk_set = set(chunk)
        pool_set = set(pool)
        best_direction_by_symbol: dict[str, str] = {}
        for sym in pool_set - chunk_set:
            best_conv, best_dir = -1.0, ""
            for sig in signals_by_symbol[sym]:
                if sig.conviction > best_conv:  # step 3's tie rule: first seen, strict >
                    best_conv, best_dir = sig.conviction, sig.direction
            best_direction_by_symbol[sym] = best_dir
        carried: list[dict] = []
        for r in stored:
            sym, strat = r["symbol"], r["strategy_id"]
            if not _is_live_only_row(r["provenance"]) or sym not in best_direction_by_symbol:
                continue  # (a), (b)
            if strat not in _capped_live(sym) or (sym, strat) in denied_covered_set:
                continue  # (c)
            if not _carry_within_cycle(r["valid_until"], r["computed_at"], now_utc, cycle_days):
                continue  # (e)
            expected = _resolve_action_tag(
                {
                    "is_held": False,
                    "is_watchlist": False,
                    "best_direction": best_direction_by_symbol[sym],
                },
                False,
            )
            if expected is None:
                continue  # (f)
            prov = r["provenance"]
            if not (
                "fundamentals_unavailable" in prov
                or "formula_unreadable" in prov
                or int(expected) == r["action"]
            ):
                continue  # (f)
            carried.append(r)
        carried_symbols = {r["symbol"] for r in carried}

        # 3. Signals — merge into every existing candidate for the symbol (collapse); if none
        #    exists, stand alone as an unattributed (symbol, "") candidate.
        for sym, sigs in signals_by_symbol.items():
            targets = [k for k in candidates if k[0] == sym]
            if not targets:
                if sym in carried_symbols:
                    continue  # its carried rows stand in for the (sym, "") row (D-4)
                _candidate(sym, "")
                targets = [(sym, "")]

            # Decay + source weighting computed ONCE per signal, hoisted above the targets loop so
            # a symbol bound to multiple strategies does not re-decay/re-count the same signal.
            sig_contribs = []
            for sig in sigs:
                # feature 185 — the decay/source-weight arithmetic is now the shared _signal_decay
                # helper (reused by the FR-5 surgical recovery); the compute keeps the aggregated
                # missing-ingested_at count + per-signal debug log here.
                (
                    effective_conviction,
                    age_hours,
                    age_known,
                    age_clamped,
                    decay_multiplier,
                ) = _signal_decay(sig, source_weights, now_utc, half_life)
                if not age_known:
                    missing_ingested_at_count += 1
                log.debug(
                    "signal_axis decay: symbol=%s source=%s raw_conviction=%s source_weight=%s "
                    "age_hours=%s age_known=%s age_clamped=%s decay_multiplier=%s "
                    "effective_conviction=%s",
                    sym,
                    sig.source,
                    sig.conviction,
                    source_weights.get(sig.source, 1.0),
                    age_hours,
                    age_known,
                    age_clamped,
                    decay_multiplier,
                    effective_conviction,
                )
                sig_contribs.append((sig, effective_conviction))

            for key in targets:
                c = candidates[key]
                for sig, effective_conviction in sig_contribs:
                    _add_provenance(c, sig.source)
                    c["signal_axis"] = max(c["signal_axis"], effective_conviction)  # decayed
                    # feature 199 — decayed contrib per direction for the composite signal sub-score
                    c["_composite_sig_contribs"].append((sig.direction, effective_conviction))
                    if sig.conviction > c["_best_sig_conv"]:  # thesis/direction on RAW conviction
                        c["_best_sig_conv"] = sig.conviction
                        c["best_direction"] = sig.direction
                        if not c["thesis"]:
                            c["thesis"] = sig.headline

        # One aggregated WARNING per compute pass (never one-per-signal — it would scale as
        # signals × users). Signals missing ingested_at are treated as fresh.
        if missing_ingested_at_count > 0:
            log.warning(
                "%d of %d signals missing ingested_at this compute pass; treated as fresh "
                "(decay_multiplier=1.0)",
                missing_ingested_at_count,
                total_signal_count,
            )

        # Muted (deny-listed) rows: one per denied (sym, strat). Held+denied flags its exit-traced
        # row; non-held gets a 0/0 placeholder. muted rides the "denied" provenance marker.
        for sym, strat in denied_covered:
            c = _candidate(sym, strat)
            if sym in held_norm:
                c["is_held"] = True  # keep the exit trace on the held+denied row
                _add_provenance(c, "position")
            _add_provenance(c, "denied")
            c["muted"] = "denied" in c["provenance"]

        # Rank curated (watchlist/held/live) ABOVE the max_universe_size cut so it is never
        # truncated; a muted_only bucket ranks above the speculative tail too.
        max_universe = int_positive(self._cfg, "opportunity.max_universe_size", 100)

        def _sel(c: dict) -> bool:
            return c["is_watchlist"] or c["is_held"] or c["is_live"]

        curated = [c for c in candidates.values() if _sel(c)]
        muted_only = [c for c in candidates.values() if c["muted"] and not _sel(c)]
        speculative = [c for c in candidates.values() if not (_sel(c) or c["muted"])]
        speculative.sort(key=lambda c: c["signal_axis"], reverse=True)
        budget = max(0, max_universe - len(curated) - len(muted_only))
        selected = curated + muted_only + speculative[:budget]

        # Readiness + row assembly. Attributed candidates fetch bars once each and trace; the
        # session date (for valid_until) is the newest bar seen across the whole compute.
        # Interactive opportunity path: per-component fan-out bounded by the shared component sem.
        evaluator = StrategyEvaluator(
            self._indicators,
            propagation_meta,
            component_sem=None if observe_only else self._component_series_sem,
        )
        range_msg = _recent_range(_READINESS_LOOKBACK_DAYS)
        strategy_defs: dict[str, object] = {}  # strategy_id → StrategyDefinition | None (cache)
        # Per-pass symbol-keyed bars dedup — one fetch per unique symbol. A failed fetch caches []
        # and is not retried this pass; every candidate still resolves to a trace or 0/0 fallback.
        bars_by_symbol: dict[str, list] = {}
        # Benchmark (source_symbol) bars deduped once per compute pass — one fetch shared across
        # evaluated symbols/strategies, bounded by the background _readiness_materializer_bars_sem
        # (feature 185 FR-3, same background bucket as the primary fetch).
        benchmark_bars_cache: dict[str, list] = {}
        # feature 198 — per-symbol PIT fundamentals history deduped once per compute pass (each
        # symbol distinct, so keyed by symbol not source_symbol); populated only for candidates
        # whose strategy carries a fundamental operand.
        fundamentals_cache: dict[str, list] = {}
        # feature 200 — fundamentals-only formula routing map (keyed by formula_id, shared across
        # candidates) + per-symbol snapshot dedup; both filled lazily in _row_for (idempotent).
        formula_fund_cache: dict[str, _FormulaRead] = {}
        fund_snap_cache: dict[str, list] = {}
        # Feature 215: (channel, symbol)/(formula, id) loader failures for this pass; row-local,
        # never folded into the symbol-wide fetch_failed.
        fund_failures: dict = {}
        fund_gate = self._cfg.get_bool("backtest.fundamentals.enabled", False)
        session_end_seconds = 0
        window_hours = int_positive(self._cfg, "opportunity.valid_window_hours", 24)

        # FR-1/FR-6 (feature 176): three-phase single-flight fan-out. Serial-identical output —
        # per-candidate eligibility, session_end, dedup and ordering are all preserved; only the
        # fetch/evaluate scheduling is parallelized. user_id is the caller's (owner-scoping / IDOR
        # guard, fails.md:1153) and is closed over by every phase — no unscoped read.

        # Phase 0 — one StrategyDefinition load per unique eligible strategy_id (owner-scoped).
        # Eligible = attributed AND not a muted-non-held deny placeholder (verbatim serial rule).
        eligible = [
            c for c in selected if c["strategy_id"] and not (c["muted"] and not c["is_held"])
        ]
        for strat_id in dict.fromkeys(c["strategy_id"] for c in eligible):
            await self._load_strategy_definition(user_id, strat_id, strategy_defs)
        defined_eligible = [c for c in eligible if strategy_defs.get(c["strategy_id"]) is not None]

        # Phase 1 — single-flight: fetch each unique defined-eligible symbol + each unique benchmark
        # once. feature 185 (FR-3): the compute fan-out runs on the BACKGROUND
        # _readiness_materializer_bars_sem (NOT the interactive _bars_fetch_sem), so a heavy
        # cold/daily recompute cannot starve an interactive read (EvaluateReadiness, which stays
        # on _bars_fetch_sem). Reuses the existing materializer sem
        # rather than minting a third [1,5] key (avoids the feature-141 SEV-2: 3×[1,5]=15 > the
        # marketdata pool ceiling). Fetching exactly the serial-eligible set keeps
        # session_end_seconds identical (an over-fetch would raise it, breaking @AC-14).
        # feature 185 — symbols whose bars/indicator data could not be fetched during this
        # compute. Distinct from a legitimate thin-`[]` return (a warm-up-thin symbol that did
        # NOT raise stays an evaluated 0/N row, @AC-2) — membership is recorded ONLY in an
        # except branch, never inferred from `bars == []`.
        fetch_failed: set[str] = set()

        unique_symbols = list(dict.fromkeys(c["symbol"] for c in defined_eligible))
        if unique_symbols:
            try:
                batch_resp = await self._marketdata.BatchGetBars(
                    marketdata_pb2.BatchGetBarsRequest(
                        symbols=unique_symbols,
                        timeframe="1d",
                        timeframe_enum=common_pb2.Timeframe.TIMEFRAME_1DAY,
                        start=range_msg.start,
                        end=range_msg.end,
                        max_bars_per_symbol=_READINESS_LOOKBACK_DAYS,
                    ),
                    metadata=propagation_meta,
                )
                returned = {sb.symbol for sb in batch_resp.results}
                for sb in batch_resp.results:
                    bars_by_symbol[sb.symbol] = list(sb.bars)
                    if sb.bars:
                        session_end_seconds = max(session_end_seconds, sb.bars[-1].time.seconds)
                for sym in unique_symbols:
                    if sym not in returned:
                        bars_by_symbol[sym] = []
            except Exception as e:  # batch transport failure — mark all symbols failed
                log.warning("_compute_opportunities: BatchGetBars failed: %s", e)
                for sym in unique_symbols:
                    fetch_failed.add(sym)
                    bars_by_symbol[sym] = []

        async def _fetch_benchmark_into(sym):
            async with self._readiness_materializer_bars_sem:
                try:
                    return sym, await self._fetch_bars_paged(sym, range_msg, propagation_meta)
                except Exception as e:  # noqa: BLE001 — benchmark fetch is best-effort
                    log.warning("benchmark bars fetch failed for %s: %s", sym, e)
                    fetch_failed.add(sym)
                    return sym, []

        benchmark_syms = list(
            dict.fromkeys(
                ss
                for sid in dict.fromkeys(c["strategy_id"] for c in defined_eligible)
                for ss in sorted(
                    {
                        comp.source_symbol
                        for comp in strategy_defs[sid].components
                        if comp.source_symbol
                    }
                )
            )
        )
        for sym, bars in await asyncio.gather(*[_fetch_benchmark_into(s) for s in benchmark_syms]):
            benchmark_bars_cache[sym] = bars

        # feature 185 — a failed benchmark (source_symbol) fetch makes every candidate whose
        # strategy depends on that benchmark data-unavailable: the cross-symbol regime gate
        # cannot be evaluated honestly. Map each failed benchmark back to those candidate symbols
        # via the same strategy_defs[sid].components[*].source_symbol relation that built
        # benchmark_syms.
        failed_benchmarks = {s for s in benchmark_syms if s in fetch_failed}
        if failed_benchmarks:
            for c in defined_eligible:
                srcs = {
                    comp.source_symbol
                    for comp in strategy_defs[c["strategy_id"]].components
                    if comp.source_symbol
                }
                if srcs & failed_benchmarks:
                    fetch_failed.add(c["symbol"])

        # Phase 2 — per-candidate evaluate under _candidates_sem, CACHE-ONLY: Phase 1 warmed both
        # caches so every _load_benchmark_bars_windowed here is a cache hit (no sem); component RPCs
        # still fan out bounded by _component_series_sem. A per-candidate failure degrades only its
        # own row; gather keeps `selected` order and dropping None reproduces the serial `continue`.
        failures: list[tuple[str, Exception]] = []

        async def _row_for(c):
            async with self._candidates_sem:
                sym = c["symbol"]
                strat = c["strategy_id"]
                readiness = _empty_readiness(sym)
                exit_fires = False
                fund_skip = False
                fund_unknown = False
                unreadable = False
                eval_outage = False
                eval_failed = False

                evaluated = bool(strat) and not (c["muted"] and not c["is_held"])
                if evaluated:
                    definition = strategy_defs.get(strat)
                    if definition is not None:
                        try:
                            bars = bars_by_symbol.get(sym, [])
                            benchmark_bars = await self._load_benchmark_bars_windowed(
                                definition,
                                range_msg,
                                propagation_meta,
                                # feature 185 FR-3 — background sem (Phase 1 warmed the cache so
                                # this is normally a hit with no acquire; a miss still runs off the
                                # background bucket, never the interactive _bars_fetch_sem).
                                cache=benchmark_bars_cache,
                                sem=self._readiness_materializer_bars_sem,
                            )
                            # feature 198 — per-symbol PIT fundamentals (None unless a fundamental
                            # operand), same background sem; per-symbol cache dedups repeats.
                            fundamentals = await self._load_fundamentals(
                                sym,
                                definition,
                                propagation_meta,
                                sem=self._readiness_materializer_bars_sem,
                                cache=fundamentals_cache,
                                failures=fund_failures,
                            )
                            # feature 200 — routing map + snapshot on the SEPARATE formula channel.
                            formula_fund_map = await self._formula_fundamentals(
                                definition,
                                propagation_meta,
                                cache=formula_fund_cache,
                                failures=fund_failures,
                            )
                            fund_snap = await self._load_fundamentals_snapshot(
                                definition,
                                sym,
                                propagation_meta,
                                formula_fund_map,
                                sem=self._readiness_materializer_bars_sem,
                                cache=fund_snap_cache,
                                failures=fund_failures,
                            )
                            # Held + attributed → exit-rule trace (FR-8); else entry-rule trace.
                            rule = "exit" if c["is_held"] else "entry"
                            # Feature 215 (FR-3): an entry with no usable fundamentals is a skip
                            # row; an outage (UNKNOWN) is row-local data-unavailable. Held exits
                            # evaluate.
                            avail = assess(
                                definition,
                                formula_fund_map,
                                [_bar_date(b) for b in bars],
                                symbol=sym,
                                pit=fundamentals,
                                snap=fund_snap,
                                failures=fund_failures,
                                gate_enabled=fund_gate,
                                bars_failed=(sym in fetch_failed or not bars),
                            )
                            if rule == "entry" and avail is Availability.UNAVAILABLE:
                                fund_skip = True
                            elif avail is Availability.UNKNOWN:
                                fund_unknown = True
                            if not (fund_skip or fund_unknown):
                                readiness = await evaluator.evaluate_conditions_traced(
                                    await self._sector_definition(
                                        definition, sym, propagation_meta
                                    ),
                                    bars,
                                    sym,
                                    rule=rule,
                                    benchmark_bars=benchmark_bars,
                                    fundamentals=fundamentals,
                                    formula_fundamentals=formula_fund_map,
                                    formula_fundamentals_data=fund_snap,
                                )
                                unreadable = bool(readiness.get("formula_unreadable"))
                                if c["is_held"]:
                                    total = readiness["total_conditions"]
                                    exit_fires = (
                                        total > 0 and readiness["passing_conditions"] == total
                                    )
                                # Persist strategy target/stop from signal_params into readiness
                                # JSONB (no new column); present → store, absent → nothing.
                                _sp = json_format.MessageToDict(definition.signal_params)
                                for _key, _dst in (
                                    ("target", "target_price"),
                                    ("stop", "stop_price"),
                                ):
                                    _val = _sp.get(_key)
                                    if isinstance(_val, (int, float)) and not isinstance(
                                        _val, bool
                                    ):
                                        readiness[_dst] = float(_val)
                        except Exception as e:
                            # This candidate's row only: a timeout or RpcError is `unavailable`,
                            # anything else is `evaluation_failed`. CancelledError propagates.
                            if _is_transient_formula_error(e):
                                eval_outage = True
                            else:
                                eval_failed = True
                            readiness = _empty_readiness(sym)
                            failures.append((sym, e))

                action = _resolve_action_tag(c, exit_fires)
                if action is None:
                    if c["muted"]:
                        # A muted, otherwise-non-actionable row is informational — keep it
                        # (UNSPECIFIED tag), never drop it. The mute is the signal.
                        action = analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED
                    else:
                        return None  # speculative sell-with-no-position → not actionable, drop
                if fund_skip:
                    action = analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED
                    _add_provenance(c, "fundamentals_unavailable")
                if unreadable:
                    # feature 289 — a held row keeps its signal/fallback action (REDUCE/ADD).
                    _add_provenance(c, "formula_unreadable")
                    if not c["is_held"]:
                        action = analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED

                # Carry the raw max ExternalSignal.conviction via readiness_json (no column).
                # _best_sig_conv stays -1.0 with no signal → leave unset, never a fabricated 0.0.
                if c["_best_sig_conv"] >= 0.0:
                    readiness["signal_confidence"] = c["_best_sig_conv"]

                # feature 185 — a data-unavailable candidate (primary/benchmark bars fetch failure
                # or an indicators transport outage) is stamped terminal-unavailable via the
                # "unavailable" provenance marker (rides the existing JSONB, feature-131 precedent)
                # and zeroed on BOTH ranking axes so the read ORDER BY sinks it out of the hot
                # path — distinct from an evaluated 0/N quiet row (which keeps its real conviction).
                # Feature 215: `not fund_skip` keeps the skip row exclusive of "unavailable" even
                # when a sibling candidate adds this symbol to fetch_failed concurrently.
                sym_unavailable = (
                    evaluated
                    and not fund_skip
                    and not unreadable
                    and (sym in fetch_failed or fund_unknown or eval_outage)
                )
                if sym_unavailable:
                    _add_provenance(c, "unavailable")
                eval_failed = eval_failed and not sym_unavailable
                if eval_failed:
                    _add_provenance(c, EVALUATION_FAILED_PROVENANCE)
                    if not c["is_held"]:
                        action = analysis_pb2.OPPORTUNITY_ACTION_TAG_UNSPECIFIED
                zeroed = (
                    sym_unavailable
                    or fund_skip
                    or ((unreadable or eval_failed) and not c["is_held"])
                )

                # feature 199 — composite_score over the axes PRESENT at compute, evaluated on the
                # real readiness/signal BEFORE axis-zeroing. sym_unavailable forces both absent
                # (empty scored → NULL), preserving "unavailable != evaluated-low". readiness is
                # present iff it evaluated any condition; the signal axis iff any signal contributed
                # it. A present sub-score of 0.0 still counts its weight (an active pull-down).
                composite_scored: list[tuple[float, float]] = []
                if not zeroed:
                    if readiness["total_conditions"] > 0:
                        composite_scored.append((composite_w_readiness, readiness["conviction"]))
                    if c["_composite_sig_contribs"]:
                        s_signal = _composite_signal_subscore(
                            c["_composite_sig_contribs"], c["best_direction"]
                        )
                        composite_scored.append((composite_w_signal, s_signal))
                composite = _composite_score(composite_scored, composite_k)

                return {
                    "opportunity_key": _opportunity_key(user_id, sym, strat),
                    "symbol": sym,
                    "strategy_id": strat,
                    "action": int(action),
                    "conviction": 0.0 if zeroed else readiness["conviction"],
                    "readiness_json": readiness,
                    "signal_axis": 0.0 if zeroed else c["signal_axis"],
                    "provenance": c["provenance"],
                    "thesis": c["thesis"],
                    "composite_score": composite,
                }

        rows = []
        for c, (row, exc) in zip(
            selected, await asyncio.gather(*[isolated(_row_for(c)) for c in selected]), strict=True
        ):
            if exc is not None:
                failures.append((c["symbol"], exc))
            elif row is not None:
                rows.append(row)
        log_isolation_tally(log, "opportunity_compute", failures, len(selected))
        await self._label_fundamentals_skip_rows(
            [
                (r["symbol"], r["readiness_json"])
                for r in rows
                if "fundamentals_unavailable" in r["provenance"]
            ],
            propagation_meta,
        )

        # One session date for the whole compute → uniform valid_until; fall back to now when no
        # bars were fetched. The mixed-calendar residual is accepted (revalidated on next read).
        if session_end_seconds > 0:
            session_end = datetime.fromtimestamp(session_end_seconds, tz=UTC)
        else:
            session_end = datetime.now(UTC)
        valid_until = session_end + timedelta(hours=window_hours)
        # feature 366 D-7: a live-only row lives one rotation cycle from now (no 168h cap, O-5).
        live_only_valid_until = now_utc + timedelta(days=cycle_days)
        for r in rows:
            r["valid_until"] = (
                live_only_valid_until if _is_live_only_row(r["provenance"]) else valid_until
            )
        # Carried rows keep their stored computed_at/valid_until/composite_score; fresh wins (D-6).
        fresh_keys = {r["opportunity_key"] for r in rows}
        rows.extend(r for r in carried if r["opportunity_key"] not in fresh_keys)
        # feature 200 — roll each symbol's opportunities into one bounded symbol_score and stamp it
        # (symbol-uniform) on EVERY row of the symbol (incl. NULL-composite / muted /
        # data-unavailable rows). owned_ids = the strategies the user owns (watchlist ∪ live
        # coverage), so the shared fold's grade_lookup never applies a global grade for an unowned
        # strategy (anti-IDOR, fails.md:1153). Same helper the surgical heal re-uses (parity).
        owned_ids: set[str] = set()
        for _sids in watchlist_by_symbol.values():
            owned_ids |= _sids
        for _sids in live_by_symbol.values():
            owned_ids |= _sids
        grade_lookup = self._owner_grade_lookup(user_id, owned_ids)
        rows_by_symbol: dict[str, list[dict]] = {}
        for r in rows:
            rows_by_symbol.setdefault(r["symbol"], []).append(r)
        for sym_rows in rows_by_symbol.values():
            score = _symbol_score_for_group(
                sym_rows, grade_lookup, symbol_score_decay, strategy_weight_floor
            )
            for r in sym_rows:
                r["symbol_score"] = score
        if observe_only:
            best_signal = {}
            for sym, sigs in signals_by_symbol.items():
                conv, direction = -1.0, ""
                for sig in sigs:
                    if sig.conviction > conv:
                        conv, direction = sig.conviction, sig.direction
                best_signal[sym] = (conv, direction)
            return rows, Observation(
                signal_symbols=frozenset(signals_by_symbol),
                best_signal=best_signal,
                held=frozenset(held_norm),
                bindings=frozenset((_normalize_symbol(sym), strat) for sym, strat in bindings),
                live_by_symbol_capped={s: tuple(_capped_live(s)) for s in live_by_symbol},
                pool=tuple(pool),
                chunk=tuple(chunk),
                range_start=range_msg.start.seconds,
                session_end_seconds=session_end_seconds,
                drain_degraded=bool(degraded),
            )
        return rows, new_cursor

    async def _load_strategy_definition(self, user_id: str, strategy_id: str, cache: dict):
        """Load + cache a StrategyDefinition for the compute (one DB read per distinct strategy).
        Returns None (cached) when the strategy is missing, deactivated, or not live-enabled — a
        dangling or disabled binding stays a candidate but traces to 0/0 rather than fabricating
        readiness for a strategy the operator turned off (mirrors the live loop's own
        `live_enabled AND active` gate, live_loop.py)."""
        if strategy_id in cache:
            return cache[strategy_id]
        definition = None
        if self._strategies_repo is not None:
            # Resolve the binding under the computing user's ownership; a binding to a strategy_id
            # owned by another user resolves to None → unattributed, never cross-attributing.
            row = await self._strategies_repo.get_by_owner_and_id(user_id, strategy_id)
            if row is not None and row.get("active") and row.get("live_enabled"):
                definition = _row_to_strategy_definition(row)
        cache[strategy_id] = definition
        return definition

    async def _drain_watchlist_bindings(
        self, propagation_meta, *, degraded=None
    ) -> list[tuple[str, str]]:
        """Drain the user's watchlist ``(symbol, strategy_id)`` bindings across all watchlists
        (paginated). Ownership is taken from the propagated ``x-user-id`` header server-side
        (never from the wire). Best-effort: a portfolio failure yields no bindings.

        Reads ``Watchlist.bindings`` (feature 097) and falls back to the deprecated flat
        ``symbols`` mirror (unbound → ``strategy_id=""``) for old rows (FR-6)."""
        if self._portfolio is None:
            return []
        out: list[tuple[str, str]] = []
        page_token = ""
        for _ in range(_MAX_DRAIN_PAGES):
            try:
                resp = await self._portfolio.ListWatchlists(
                    portfolio_pb2.ListWatchlistsRequest(
                        page=common_pb2.PageRequest(
                            page_size=_BAR_PAGE_SIZE, page_token=page_token
                        ),
                    ),
                    metadata=propagation_meta,
                )
            except grpc.RpcError as e:
                if degraded is not None:
                    degraded.append("bindings")
                log.warning("_compute_opportunities: ListWatchlists failed: %s", e)
                return out
            for wl in resp.watchlists:
                if wl.bindings:
                    out.extend(
                        (b.symbol, b.strategy_id) for b in wl.bindings if not b.HasField("delisted")
                    )
                else:  # legacy row: flat deprecated symbols mirror, unbound
                    out.extend((s, "") for s in wl.symbols)
            page_token = resp.page.next_page_token
            if not page_token:
                break
        return out

    def _opportunity_refresh_hour(self) -> int:
        """The wall-clock anchor hour for the daily opportunity refresh (read presence-aware —
        `0` = midnight is legitimate). Passed as DurableSchedule's zero-arg anchor callable."""
        return self._cfg.get_int_present("opportunity.refresh_hour_utc", 0)

    async def _opportunity_refresh_tick(self, schedule: DurableSchedule) -> float:
        """One scheduler iteration for the opportunity refresh. Returns the seconds run_forever
        should sleep afterward. When due, runs one pass and advances the wall-clock schedule.

        Enumeration failure raises → retry soon (feature 158, @AC-9 — the deliberate change from the
        old skip-to-tomorrow `continue`). Per-user failures stay swallowed, so a completed pass
        (even with some users failing) advances to the next wall-clock hour.
        """
        sleep_s = await schedule.next_sleep_seconds()
        if sleep_s > 0:
            return sleep_s
        t0 = time.monotonic()
        # Due. Enumerate the known-user set; a failure retries after retry_seconds (clamped ≥ 1).
        try:
            user_ids = await self._opportunities_repo.distinct_user_ids()
        except Exception as e:
            log.warning("opportunity daily refresh: user enumeration failed: %s", e)
            retry = max(1, self._cfg.get_int_present("opportunity.retry_seconds", 300))
            await schedule.advance(retry)
            return 0.0
        failed = 0
        for uid in user_ids:
            try:
                meta = owner_metadata(uid)
                async with self._opportunity_lock(uid):
                    rows, cursor = await self._compute_opportunities(uid, meta)
                    await self._replace_and_stamp_compute_state(uid, rows, meta, cursor=cursor)
            except Exception as e:  # one bad user never kills the pass
                failed += 1
                telemetry.record_opportunity_recompute("full", "failed")
                log.warning(
                    "opportunity daily refresh failed for user=%s: %s", uid, e, exc_info=True
                )
            await asyncio.sleep(0)  # cooperative pacing point
        # A completed pass advances to the next wall-clock hour.
        await schedule.advance(seconds_until_hour_utc(self._opportunity_refresh_hour()))
        _log_items_tick(telemetry.Loop.OPPORTUNITY_REFRESH, t0, len(user_ids), failed)
        return 0.0

    async def run_opportunity_refresh_forever(self):
        """Configured **daily** refresh pass (feature 097, OR-C) — a wall-clock refresh at
        ``analysis.opportunity.refresh_hour_utc``, NOT market close (holiday/DST/early-close
        drift is expected). Recomputes the OR-E known-user set (``opportunities`` ∪
        ``opportunity_actions``); a watchlist-only user who never reads is never materialized here
        (accepted — the live loop owns alerting). Call as a ``create_task`` on this coroutine.

        Feature 158: the schedule is now durable (compute-sleep-until-due, re-anchor across
        redeploys, prompt re-run after a crash) via the shared DurableSchedule (wall-clock mode),
        with a bounded one-shot startup jitter. `instance_count:1` → no lease/CAS fencing.
        """
        if self._opportunities_repo is None:
            return
        schedule = DurableSchedule(
            self._db_pool,
            "opportunity",
            "wallclock",
            anchor_hour=self._opportunity_refresh_hour,
        )
        await retry_until_ok(schedule.seed, "opportunity-refresh seed")
        # One-shot bounded startup jitter to stagger concurrent redeploys (mirror fundsignal_loop).
        jitter = self._cfg.get_int_present("opportunity.startup_jitter_seconds", 30)
        await asyncio.sleep(random.uniform(0, max(0, jitter)))
        await run_supervised(
            functools.partial(self._opportunity_refresh_tick, schedule), "opportunity-refresh"
        )

    # ── Readiness materializer (feature 180) ────────────────────────────────────

    def _readiness_materializer_hour(self) -> int:
        """Wall-clock anchor hour (UTC) for the daily readiness re-warm — a DEDICATED key,
        decoupled from the opportunity refresh (D-2), so tuning one loop never moves the other.
        Read presence-aware (`0` = midnight is legitimate)."""
        return self._cfg.get_int_present("readiness_materializer.refresh_hour_utc", 0)

    async def _materialize_readiness_for_owner(self, owner: str, live_by_id: dict) -> None:
        """Warm one owner's watchlist-bound (symbol, strategy) entry-rule readiness rows.
        Best-effort: a failure here is caught by the caller so one bad owner never halts a cycle."""
        meta = owner_metadata(owner)
        bindings = await self._drain_watchlist_bindings(meta)
        # Keep only bindings to THIS owner's live strategies (FR-6). A binding to a non-live/foreign
        # strategy is skipped, never fabricated (P-03 / fails.md:1153). Group symbols per strategy.
        by_strategy: dict[str, list[str]] = {}
        for symbol, strategy_id in bindings:
            if strategy_id and strategy_id in live_by_id:
                by_strategy.setdefault(strategy_id, []).append(_normalize_symbol(symbol))
        if not by_strategy:
            return
        now = datetime.now(UTC)
        valid_window = self._cfg.get_int_present("readiness_materializer.valid_window_hours", 24)
        range_msg = _recent_range(_READINESS_LOOKBACK_DAYS)
        coverage_range = _recent_range(_READINESS_COVERAGE_PROBE_DAYS)
        staged_rows: list[dict] = []
        failures: list[tuple[str, Exception]] = []
        computed = 0
        valid_until = readiness_valid_until(now, valid_window_hours=valid_window)
        for strategy_id, symbols in by_strategy.items():
            row = live_by_id[strategy_id]
            definition = _row_to_strategy_definition(row)
            fingerprint = _definition_fingerprint(row["definition_json"])
            evaluator = StrategyEvaluator(self._indicators, meta, component_sem=None)
            benchmark_bars = await self._load_benchmark_bars_windowed(definition, range_msg, meta)
            benchmark_epoch = 0
            if benchmark_bars:
                for bench in benchmark_bars.values():
                    if bench:
                        benchmark_epoch = max(benchmark_epoch, bench[-1].time.seconds)
            fundamentals_cache: dict[str, list] = {}  # feature 198 — per-symbol PIT dedup
            # feature 200 — routing map (one GetFormula pass per strategy) + snapshot dedup.
            formula_fund_map = await self._formula_fundamentals(definition, meta)
            fund_snap_cache: dict[str, list] = {}
            existing = (
                await self._readiness_cache_repo.read_many(owner, strategy_id, "entry", symbols)
                if self._readiness_cache_repo is not None
                else {}
            )
            # Fill the latest-bar epoch memo once, before the per-symbol compute (C-08).
            latest_bar_epoch: dict[str, int] = {}
            for symbol in dict.fromkeys(symbols):
                try:
                    cov = await self._marketdata.GetDataCoverage(
                        marketdata_pb2.GetDataCoverageRequest(
                            symbol=symbol,
                            timeframe=common_pb2.Timeframe.TIMEFRAME_1DAY,
                            range=coverage_range,
                        ),
                        metadata=meta,
                    )
                    latest_bar_epoch[symbol] = cov.latest.seconds
                except Exception as e:  # best-effort — a coverage miss never falsely busts a row
                    log.warning(
                        "readiness materializer: GetDataCoverage failed for %s: %s", symbol, e
                    )
                    latest_bar_epoch[symbol] = 0
            for symbol in symbols:
                c = existing.get(symbol)
                if c is not None and is_readiness_row_fresh(
                    c,
                    now=now,
                    fingerprint=fingerprint,
                    latest_bar_epoch=latest_bar_epoch.get(symbol, 0),
                ):
                    continue  # skip-fresh (fails.md:118 steady state)

                async def _materialized_row(symbol):
                    fundamentals = await self._load_fundamentals(
                        symbol,
                        definition,
                        meta,
                        sem=self._readiness_materializer_bars_sem,
                        cache=fundamentals_cache,
                    )
                    fund_snap = await self._load_fundamentals_snapshot(
                        definition,
                        symbol,
                        meta,
                        formula_fund_map,
                        sem=self._readiness_materializer_bars_sem,
                        cache=fund_snap_cache,
                    )
                    return await compute_readiness_row(
                        symbol,
                        fetch_bars=self._fetch_bars_paged,
                        bars_sem=self._readiness_materializer_bars_sem,
                        evaluator=evaluator,
                        definition=await self._sector_definition(definition, symbol, meta),
                        range_msg=range_msg,
                        propagation_meta=meta,
                        benchmark_bars=benchmark_bars,
                        rule="entry",
                        fingerprint=fingerprint,
                        strategy_id=strategy_id,
                        user_id=owner,
                        now=now,
                        valid_until=valid_until,
                        benchmark_epoch=benchmark_epoch,
                        fundamentals=fundamentals,
                        formula_fundamentals=formula_fund_map,
                        formula_fundamentals_data=fund_snap,
                    )

                computed += 1
                staged, exc = await isolated(_materialized_row(symbol))
                if exc is not None:
                    failures.append((symbol, exc))
                    staged = unavailable_readiness_row(
                        symbol,
                        rule="entry",
                        fingerprint=fingerprint,
                        strategy_id=strategy_id,
                        user_id=owner,
                        now=now,
                        valid_until=valid_until,
                    )
                staged_rows.append(staged)
        log_isolation_tally(log, "readiness_materializer", failures, computed)
        if staged_rows and self._readiness_cache_repo is not None:
            try:
                await self._readiness_cache_repo.upsert_many(staged_rows)
            except Exception as e:  # noqa: BLE001 — cache write is best-effort
                log.warning("readiness materializer: upsert failed for owner=%s: %s", owner, e)

    async def _readiness_materializer_tick(self, schedule: "DurableSchedule") -> float:
        """One scheduler iteration for the readiness materializer. Returns the seconds to sleep.
        When due: kill-switch check, enumerate live strategies, warm each owner's bound pairs, then
        advance to the next wall-clock hour. Enumeration failure retries soon (mirrors the
        opportunity loop); a per-owner failure is swallowed so a completed pass advances."""
        sleep_s = await schedule.next_sleep_seconds()
        if sleep_s > 0:
            return sleep_s
        t0 = time.monotonic()
        if not self._cfg.get_bool("readiness_materializer.enabled", False):
            # Kill-switch OFF (default): advance to the next wall-clock hour, do nothing.
            await schedule.advance(seconds_until_hour_utc(self._readiness_materializer_hour()))
            telemetry.log_tick_ok(
                log,
                telemetry.Loop.READINESS_MATERIALIZER,
                (time.monotonic() - t0) * 1000,
                state="disabled",
            )
            return 0.0
        try:
            live_rows = await self._strategies_repo.list_live_enabled()
        except Exception as e:
            log.warning("readiness materializer: live-strategy enumeration failed: %s", e)
            retry = max(1, self._cfg.get_int_present("opportunity.retry_seconds", 300))
            await schedule.advance(retry)
            return 0.0
        # Group live strategies by owner → {strategy_id: row} (warm-set = live strategies, FR-6).
        by_owner: dict[str, dict[str, dict]] = {}
        for row in live_rows:
            by_owner.setdefault(row["user_id"], {})[row["strategy_id"]] = row
        failed = 0
        for owner, live_by_id in by_owner.items():
            try:
                await self._materialize_readiness_for_owner(owner, live_by_id)
            except Exception as e:  # one bad owner never kills the cycle (@AC-6)
                failed += 1
                log.warning("readiness materializer failed for owner=%s: %s", owner, e)
            await asyncio.sleep(0)  # cooperative pacing point
        await schedule.advance(seconds_until_hour_utc(self._readiness_materializer_hour()))
        _log_items_tick(telemetry.Loop.READINESS_MATERIALIZER, t0, len(by_owner), failed)
        return 0.0

    async def run_readiness_materializer_forever(self):
        """Feature 180: dedicated daily background loop that pre-warms watchlist-bound readiness
        rows into ``analysis.readiness_cache`` so the /insights overlay reads cache-only. Wall-clock
        anchored to the DEDICATED ``analysis.readiness_materializer.refresh_hour_utc`` (decoupled
        from the opportunity loop, D-2); kill-switch default OFF. Reuses the shared asyncpg pool
        (F-06) and mirrors ``run_opportunity_refresh_forever``'s durable-schedule scaffolding."""
        if (
            self._readiness_cache_repo is None
            or self._strategies_repo is None
            or self._db_pool is None
        ):
            return
        schedule = DurableSchedule(
            self._db_pool,
            "readiness_materializer",
            "wallclock",
            anchor_hour=self._readiness_materializer_hour,
        )
        await retry_until_ok(schedule.seed, "readiness-materializer seed")
        # One-shot bounded startup jitter (reuse the opportunity operational knob — not the daily
        # anchor, which is the dedicated key above).
        jitter = self._cfg.get_int_present("opportunity.startup_jitter_seconds", 30)
        await asyncio.sleep(random.uniform(0, max(0, jitter)))
        await run_supervised(
            functools.partial(self._readiness_materializer_tick, schedule), "readiness-materializer"
        )

    # ── Template intent reconcile sweep (feature 224) ───────────────────────────────────────────

    async def _template_intent_sweep_tick(self, schedule: "DurableSchedule") -> float:
        """Abort stale PENDING intents, retry ABORTING aborts and COMMITTED commits; a per-intent
        failure is swallowed (retried next pass). Returns the seconds to sleep."""
        sleep_s = await schedule.next_sleep_seconds()
        if sleep_s > 0:
            return sleep_s
        t0 = time.monotonic()
        repo = self._template_intents_repo
        enum_failed = False
        try:
            intents = [
                *await repo.stale(("PENDING",), _INTENT_STALE_SECONDS),
                *await repo.stale(("ABORTING", "COMMITTED"), 0),
            ]
        except Exception as e:
            log.warning("template intent sweep: enumeration failed: %s", e)
            intents = []
            enum_failed = True
        failed = 0
        for intent in intents:
            try:
                meta = self._saga_sweep_meta(intent["user_id"])
                if intent["state"] == "COMMITTED":
                    await self._finalize_intent(intent["intent_id"], meta)
                else:
                    await self._abort_intent(
                        intent["intent_id"], meta, claimed=intent["state"] == "ABORTING"
                    )
            except Exception as e:  # one bad intent never kills the pass
                failed += 1
                log.warning("template intent sweep failed for %s: %s", intent["intent_id"], e)
        await schedule.advance(_INTENT_SWEEP_SECONDS)
        if not enum_failed:
            _log_items_tick(telemetry.Loop.TEMPLATE_INTENT_SWEEP, t0, len(intents), failed)
        return 0.0

    async def run_template_intent_sweep_forever(self):
        """Reconcile stranded InstantiateTemplate saga intents. Call as a ``create_task``."""
        if self._template_intents_repo is None or self._db_pool is None:
            return
        schedule = DurableSchedule(self._db_pool, "template_intent_sweep", "interval")
        await retry_until_ok(schedule.seed, "template-intent-sweep seed")
        await run_supervised(
            functools.partial(self._template_intent_sweep_tick, schedule), "template-intent-sweep"
        )

    @owner_scoped
    async def SetOpportunityAction(self, request, context):
        """Persist a per-user disposition (snooze/dismiss/take) for a queued opportunity
        (feature 097). ``user_id`` comes from the propagated ``x-user-id`` header; the
        ``opportunity_key`` is the server-issued key the client echoes verbatim. Unlike the
        best-effort background writes, this write is user-visible (the UI reports success), so a
        DB failure surfaces as ``UNAVAILABLE`` rather than being swallowed."""
        user_id = self._caller_user_id(context)
        if not request.opportunity_key:
            await context.abort(grpc.StatusCode.INVALID_ARGUMENT, "opportunity_key required")
        if self._opportunity_actions_repo is None:
            await context.abort(grpc.StatusCode.UNAVAILABLE, "opportunity store unavailable")

        snooze_until = None
        if request.action == analysis_pb2.OPPORTUNITY_ACTION_SNOOZE:
            if request.HasField("snooze_until"):
                snooze_until = request.snooze_until.ToDatetime(tzinfo=UTC)
            else:
                hours = int_positive(self._cfg, "opportunity.snooze_default_hours", 24)
                snooze_until = datetime.now(UTC) + timedelta(hours=hours)

        try:
            await self._opportunity_actions_repo.upsert(
                user_id=user_id,
                opportunity_key=request.opportunity_key,
                action=int(request.action),
                snooze_until=snooze_until,
            )
        except Exception as e:  # noqa: BLE001 — surface any DB failure to the caller
            log.warning("SetOpportunityAction upsert failed: %s", e)
            await context.abort(grpc.StatusCode.UNAVAILABLE, "failed to persist opportunity action")
        return analysis_pb2.SetOpportunityActionResponse()

    async def _drain_active_signals(self, propagation_meta, *, degraded=None) -> list:
        """Drain all currently-active ingest signals (paginated). Best-effort: an ingest
        failure yields an empty queue rather than aborting."""
        window = _recent_range(0)  # [now, now] — signals whose validity covers now
        out: list = []
        page_token = ""
        for _ in range(_MAX_DRAIN_PAGES):
            try:
                resp = await self._ingest.QuerySignals(
                    ingest_pb2.QuerySignalsRequest(
                        active_window=window,
                        page=common_pb2.PageRequest(
                            page_size=_BAR_PAGE_SIZE, page_token=page_token
                        ),
                    ),
                    metadata=propagation_meta,
                )
            except grpc.RpcError as e:
                if degraded is not None:
                    degraded.append("signals")
                log.warning("ListOpportunities: QuerySignals failed: %s", e)
                return out
            out.extend(resp.signals)
            page_token = resp.page.next_page_token
            if not page_token:
                break
        return out

    async def _drain_source_weights(self, propagation_meta) -> dict[str, float]:
        """Drain per-source reliability weights from ingest (feature 134). Single unpaginated
        ListSignalSources call, best-effort (an ingest failure yields an empty map so the caller
        falls back to the neutral 1.0 multiplier), mirroring ``_drain_active_signals``. Returns
        ``{slug: reliability_weight}`` — the shape ``scoring.compute_signal_score`` consumes."""
        try:
            resp = await self._ingest.ListSignalSources(
                ingest_pb2.ListSignalSourcesRequest(include_inactive=True),
                metadata=propagation_meta,
            )
        except grpc.RpcError as e:
            log.warning("_drain_source_weights: ListSignalSources failed: %s", e)
            return {}
        return {src.slug: src.reliability_weight for src in resp.sources}

    async def _drain_held_symbols(self, user_id, propagation_meta) -> "dict[str, float]":
        """Drain the user's held symbols across all accounts/modes (paginated), keyed by
        **normalized** symbol and valued by summed ``abs(Position.market_value)``.
        ``ListPositions(user_id)`` with ``account_id`` unset + ``TradingMode UNSPECIFIED``
        already returns every held position — no new global-positions RPC needed.

        Feature 131: normalized at construction (not the read site) — the opportunity ranking reads
        ``held_value_by_symbol.get(sym, 0.0)`` where ``sym`` iterates the already-normalized
        ``held_norm``, so a raw key would silently rank a real held symbol at 0.0."""
        if self._portfolio is None:
            return {}
        rows = await _drain_positions_paged(self._portfolio, user_id, propagation_meta)
        held: dict[str, float] = {}
        for p in rows:
            norm = _normalize_symbol(p.symbol)
            held[norm] = held.get(norm, 0.0) + abs(p.market_value)
        return held

    @owner_scoped
    async def GetStrategyAnalytics(self, request, context):
        """Per-strategy analytics for the Engine → Strategies surface (feature 083).

        expectancy / hit-rate / max-DD derive from persisted analysis.backtest_runs (win_rate +
        profit_factor — no per-trade column, no new migration); signals_30d from ingest
        QuerySignals (30-day window); taken from the analysis→trading ListOrders edge, reconciled
        against queue-derived TAKE dispositions (FR-7). queue_share is now real (feature 097) —
        the strategy's share of the user's valid materialized queue. C-03 headers propagate on
        every outbound call."""
        propagation_meta = [
            (k, v)
            for k, v in context.invocation_metadata()
            if k in ("x-user-id", "x-access-scope", "x-trace-id")
        ]
        user_id = self._caller_user_id(context)
        strategy_id = request.strategy_id

        # Owner-scoped analytics: a caller may only read analytics for their OWN strategy — uniform
        # PERMISSION_DENIED otherwise (the no-DB test path, repo is None, is unaffected).
        if self._strategies_repo is not None:
            owned = await self._strategies_repo.get_by_owner_and_id(user_id, strategy_id)
            if owned is None:
                await context.abort(
                    grpc.StatusCode.PERMISSION_DENIED,
                    f"strategy '{strategy_id}' not found or not owned",
                )
                return

        expectancy = 0.0
        blended_hit_rate = 0.0
        max_drawdown = 0.0
        if self._backtest_runs_repo is not None:
            runs = await self._backtest_runs_repo.list_by_strategy(user_id, strategy_id, limit=20)
            ok_runs = [r for r in runs if float(r.get("total_trades") or 0) > 0]
            if ok_runs:
                latest = ok_runs[0]
                expectancy = _expectancy_from_metrics(
                    float(latest.get("win_rate") or 0.0), float(latest.get("profit_factor") or 0.0)
                )
                blended_hit_rate = sum(float(r.get("win_rate") or 0.0) for r in ok_runs) / len(
                    ok_runs
                )
                max_drawdown = max(float(r.get("max_drawdown") or 0.0) for r in ok_runs)

        signals_30d = 0
        try:
            sig_resp = await self._ingest.QuerySignals(
                ingest_pb2.QuerySignalsRequest(active_window=_recent_range(30)),
                metadata=propagation_meta,
            )
            signals_30d = len(sig_resp.signals)
        except grpc.RpcError as e:
            log.warning("GetStrategyAnalytics: QuerySignals failed: %s", e)

        taken = 0
        if self._trading is not None:
            try:
                orders_resp = await self._trading.ListOrders(
                    trading_pb2.ListOrdersRequest(strategy_id=strategy_id, user_id=user_id),
                    metadata=propagation_meta,
                )
                taken = len(orders_resp.orders)
            except grpc.RpcError as e:
                log.warning("GetStrategyAnalytics: ListOrders failed: %s", e)

        # Real queue_share + taken reconciliation over the materialized queue.
        queue_share = 0.0
        if self._opportunities_repo is not None:
            try:
                queue_share = await self._opportunities_repo.queue_share(user_id, strategy_id)
                # Reconcile the two "taken" sources so they read consistently: a TAKE recorded on
                # the queue but not yet reflected as a filled order still counts.
                taken = max(taken, await self._opportunities_repo.taken_count(user_id, strategy_id))
            except Exception as e:  # analytics is read-only best-effort
                log.warning("GetStrategyAnalytics: queue_share/taken reconcile failed: %s", e)

        return analysis_pb2.StrategyAnalytics(
            strategy_id=strategy_id,
            expectancy=expectancy,
            blended_hit_rate=blended_hit_rate,
            max_drawdown=max_drawdown,
            signals_30d=signals_30d,
            taken=taken,
            queue_share=queue_share,
        )


# ── Helpers ───────────────────────────────────────────────────────────────────


# ── Opportunity queue / readiness helpers (feature 083) ─────────────────────────


def _encode_pair_token(pair: tuple[str, str]) -> str:
    """Opaque keyset cursor for GetWatchlistReadiness (feature 181): base64 of
    ``symbol\\x00strategy_id`` — the last-seen pair of the ``(symbol, strategy_id)``-sorted page."""
    raw = f"{pair[0]}\x00{pair[1]}".encode()
    return base64.urlsafe_b64encode(raw).decode()


def _decode_pair_token(token: str) -> "tuple[str, str] | None":
    """Decode an ``_encode_pair_token`` cursor back to ``(symbol, strategy_id)``; empty/garbage →
    ``None`` (first page). Best-effort: a malformed token is treated as the first page."""
    if not token:
        return None
    try:
        symbol, _, strategy_id = base64.urlsafe_b64decode(token.encode()).decode().partition("\x00")
        return (symbol, strategy_id)
    except Exception:
        return None


def _recent_range(lookback_days: int) -> "common_pb2.TimeRange":
    """A ``TimeRange`` ending now and starting ``lookback_days`` before it (0 → a point at
    now). Used for the readiness bar window and the active-signal query window."""
    now_ts = Timestamp()
    now_ts.GetCurrentTime()
    rng = common_pb2.TimeRange()
    rng.end.seconds = now_ts.seconds
    rng.start.seconds = max(0, now_ts.seconds - lookback_days * 86_400)
    return rng


def _readiness_to_proto(trace: dict) -> "analysis_pb2.SymbolReadiness":
    """Map a traced-readiness dict (evaluator._readiness_from_evals shape) to proto."""
    return analysis_pb2.SymbolReadiness(
        symbol=trace["symbol"],
        conviction=trace["conviction"],
        passing_conditions=trace["passing_conditions"],
        total_conditions=trace["total_conditions"],
        conditions=[
            analysis_pb2.ConditionEval(
                ref_name=c["ref_name"],
                lhs_value=c["lhs_value"],
                threshold=c["threshold"],
                fn=c["fn"],
                state=c["state"],
                distance_to_threshold=c["distance_to_threshold"],
            )
            for c in trace["conditions"]
        ],
        formula_unreadable=bool(trace.get("formula_unreadable", False)),
    )


def _symbol_readiness_from_json(
    readiness_json: dict, symbol: str
) -> "analysis_pb2.SymbolReadiness":
    """Rebuild a SymbolReadiness proto from a cached readiness_json trace (feature 177 FR-1). Routes
    through _readiness_to_proto so a FAST-served row is byte-identical to a freshly computed one; an
    empty ({}) cache row rebuilds the zero-conviction empty readiness."""
    return _readiness_to_proto(readiness_json if readiness_json else _empty_readiness(symbol))


def _action_for(direction: str, held: bool):
    """Derive an OpportunityActionTag from a signal's direction × held-position, using real
    data only: buy&!held→ENTER, buy&held→ADD, sell&held→REDUCE. Returns None for the
    non-actionable cases (hold/watchlist, or a sell with no position to reduce)."""
    d = (direction or "").lower()
    if d == "buy":
        return (
            analysis_pb2.OPPORTUNITY_ACTION_TAG_ADD
            if held
            else analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER
        )
    if d == "sell" and held:
        return analysis_pb2.OPPORTUNITY_ACTION_TAG_REDUCE
    return None


def _normalize_symbol(symbol: str) -> str:
    """Single canonicalizer (feature 097) feeding every Universe drain and the opportunity_key —
    uppercase + trim so `` aapl`` / ``AAPL`` collapse to one candidate/key."""
    return (symbol or "").strip().upper()


def _normalize_source_symbols(definition) -> None:
    """Feature 152 — canonicalize every component's ``source_symbol`` in place: trimmed +
    uppercased, empty-after-trim collapses to ``""`` (unset → evaluated-symbol behavior).

    Server-authoritative: applied on every ManageStrategy write path (REGISTER + UPDATE) so a
    benchmark written as ``"voo "`` and ``"VOO"`` can never fingerprint as two different
    strategies, and a whitespace-only value never persists as a bogus benchmark. Reuses the
    ``_normalize_symbol`` canonicalizer so it stays identical to the universe/opportunity-key
    normalization."""
    for comp in definition.components:
        comp.source_symbol = _normalize_symbol(comp.source_symbol)


def _fundamentals_source_symbol_conflict(definition, formula_fund_map) -> str | None:
    """The INVALID_ARGUMENT message for a component that sets ``source_symbol`` on a
    fundamentals-input formula (``formula_fund_map``: formula id → metrics), else None."""
    for comp in definition.components:
        if (
            comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA
            and comp.source_symbol
            and formula_fund_map.get(comp.formula_id)
        ):
            return (
                f"component '{comp.ref_name}': a fundamentals-input formula "
                f"('{comp.formula_id}') cannot also set source_symbol "
                f"('{comp.source_symbol}') — it reads fundamentals, not bars"
            )
    return None


def _fundamental_periods_from_response(resp) -> list[FundamentalPeriod]:
    """``_fundamental_periods`` over one ``GetHistoricalFundamentalsResponse`` page."""
    return _fundamental_periods(resp.periods)


def _fundamental_periods(periods) -> list[FundamentalPeriod]:
    """Map marketdata ``HistoricalFundamentalsPeriod``s to evaluator ``FundamentalPeriod``s
    (feature 198), shared by the servicer backtest path and the live loop so the PIT-mapping rules
    never drift between backtest and live (backtest/live parity).

    A period with no ``filed_date`` is dropped — without a filing date its point-in-time visibility
    is undefined, and admitting it as an epoch-0 filing would leak it into every bar (a look-ahead
    hole). A metric listed in the proto's ``missing_metrics`` is stored as ``None`` so a genuine
    ``0.0`` reading is never confused with 'not reported' (marketdata.proto field 21)."""
    out: list[FundamentalPeriod] = []
    for p in periods:
        if not (p.filed_date.seconds or p.filed_date.nanos):
            continue
        missing = set(p.missing_metrics)
        values = {m: (None if m in missing else getattr(p, m)) for m in _FUNDAMENTAL_METRICS}
        out.append(
            FundamentalPeriod(filed_date=p.filed_date.ToDatetime(tzinfo=UTC).date(), values=values)
        )
    return out


async def _fetch_historical_fundamentals_paged(stub, symbol, metadata) -> list[FundamentalPeriod]:
    """Drain every ``GetHistoricalFundamentals`` page for ``symbol`` (feature 215).

    marketdata pages ascending by ``(period_end, fiscal_period)``, so page 1 alone drops the
    NEWEST filings. Each page's first period must sort strictly after the last one seen (a bad
    token re-serves page 1); a stalled cursor or ``_MAX_FUND_PAGES`` raises
    ``_FundamentalsPageError`` rather than returning a truncated history."""
    periods: list = []
    token = ""
    last_seen = None
    for _ in range(_MAX_FUND_PAGES):
        resp = await stub.GetHistoricalFundamentals(
            marketdata_pb2.GetHistoricalFundamentalsRequest(
                symbol=symbol,
                page=common_pb2.PageRequest(page_size=_FUND_PAGE_SIZE, page_token=token),
            ),
            metadata=metadata,
            timeout=_FUND_PAGE_TIMEOUT_SECONDS,
        )
        page = list(resp.periods)
        if page:
            first = _period_sort_key(page[0])
            if last_seen is not None and first <= last_seen:
                raise _FundamentalsPageError(f"{symbol}: fundamentals cursor did not advance")
            last_seen = _period_sort_key(page[-1])
            periods.extend(page)
        token = resp.pagination.next_page_token
        if not token:
            return _fundamental_periods(periods)
    raise _FundamentalsPageError(
        f"{symbol}: fundamentals pagination exceeded {_MAX_FUND_PAGES} pages"
    )


async def _drain_positions_paged(stub, user_id, metadata, timeout=None) -> list:
    """Drain every ``ListPositions`` page for ``user_id``; raises ``_PositionsPageError`` on a
    page error, a repeated page token or the page cap, never returning partial rows."""
    rows: list = []
    token = ""
    for _ in range(_MAX_DRAIN_PAGES):
        try:
            resp = await stub.ListPositions(
                portfolio_pb2.ListPositionsRequest(
                    user_id=user_id,
                    page=common_pb2.PageRequest(page_size=_BAR_PAGE_SIZE, page_token=token),
                ),
                metadata=metadata,
                **({} if timeout is None else {"timeout": timeout}),
            )
            page = list(resp.positions)
            nxt = resp.page.next_page_token
        except Exception as e:
            raise _PositionsPageError(f"{user_id}: ListPositions failed: {e}") from e
        rows.extend(page)
        if not nxt:
            return rows
        if nxt == token:
            raise _PositionsPageError(f"{user_id}: ListPositions repeated page token")
        token = nxt
    log.warning(
        "ListPositions(%s) exceeded %d pages with a token pending", user_id, _MAX_DRAIN_PAGES
    )
    raise _PositionsPageError(
        f"{user_id}: ListPositions pagination exceeded {_MAX_DRAIN_PAGES} pages"
    )


def _period_sort_key(p):
    return (p.period_end.seconds, p.period_end.nanos, p.fiscal_period)


def _rpc_code(e):
    return e.code() if isinstance(e, grpc.RpcError) and hasattr(e, "code") else None


def _record_pit_failure(failures, symbol, e) -> None:
    """A PIT fetch error is UNKNOWN unless marketdata said NOT_FOUND (absence, feature 215)."""
    if failures is not None and _rpc_code(e) != grpc.StatusCode.NOT_FOUND:
        failures[("pit", symbol)] = Availability.UNKNOWN


def _record_snapshot_failure(failures, symbol, e) -> None:
    """Snapshot errors: NOT_FOUND is absence, FAILED_PRECONDITION is DISABLED, else UNKNOWN."""
    if failures is None:
        return
    code = _rpc_code(e)
    if code == grpc.StatusCode.NOT_FOUND:
        return
    failures[("snap", symbol)] = (
        Availability.DISABLED
        if code == grpc.StatusCode.FAILED_PRECONDITION
        else Availability.UNKNOWN
    )


def _snapshot_periods(resp) -> list[FundamentalPeriod]:
    """Lower a single-symbol ``GetFundamentalsResponse`` into a one-element ``[FundamentalPeriod]``
    (feature 200), or ``[]`` when the row is absent."""
    if not resp.HasField("fundamentals"):
        return []
    row = resp.fundamentals
    missing = set(row.missing_metrics)
    values = {m: (None if m in missing else getattr(row, m)) for m in _FUNDAMENTAL_METRICS}
    # date.min is strictly before every real bar date → visible on every bar (T+1 holds
    # trivially), so the single snapshot row broadcasts as one epoch.
    return [FundamentalPeriod(filed_date=date.min, values=values)]


def _signal_decay(sig, source_weights: dict, now_utc: datetime, half_life: float):
    """One active signal's decayed, source-weighted contribution to the ranking ``signal_axis``
    (feature 022/134). Returns ``(effective_conviction, age_hours|None, age_known, age_clamped,
    decay_multiplier)``; ``effective_conviction`` is finite (a non-finite product guards to 0.0).
    Extracted (feature 185) so the compute fan-out AND the FR-5 surgical recovery derive the axis
    identically — a healed row's restored ``signal_axis`` matches what a full compute would produce.
    """
    source_weight = source_weights.get(sig.source, 1.0)
    if sig.HasField("ingested_at"):
        ingested_dt = sig.ingested_at.ToDatetime(tzinfo=UTC)
        raw_age_hours = (now_utc - ingested_dt).total_seconds() / 3600
        age_hours = max(0.0, raw_age_hours)  # defensive clamp (race / clock skew)
        age_clamped = raw_age_hours < 0.0
        age_known = True
    else:
        age_hours = None
        age_clamped = False
        age_known = False
    decay_multiplier = (
        math.exp(-math.log(2) / half_life * age_hours) if (half_life > 0 and age_known) else 1.0
    )
    effective_conviction = sig.conviction * source_weight * decay_multiplier
    if not math.isfinite(effective_conviction):
        effective_conviction = 0.0  # explicit guard (future-refactor insurance)
    return effective_conviction, age_hours, age_known, age_clamped, decay_multiplier


def _opportunity_key(user_id: str, symbol: str, strategy_id: str) -> str:
    """Server-authoritative opaque key ``user|symbol_norm|strategy_id`` (feature 097). The action
    is a stored annotation, NOT part of the key, so a snooze survives an ENTER→ADD flip. The
    client echoes this verbatim to SetOpportunityAction and never derives it."""
    return f"{user_id}|{_normalize_symbol(symbol)}|{strategy_id}"


def _is_live_only_row(provenance) -> bool:
    """A row attributed only through live coverage (feature 366): never watchlist, held or muted."""
    p = provenance or []
    return "live_strategy" in p and not any(m in p for m in ("watchlist", "position", "denied"))


def _rotation_chunk(pool: list[str], cursor: str | None, n: int) -> tuple[list[str], str | None]:
    """The next ``min(n, len(pool))`` symbols of the sorted ``pool`` after ``cursor``, wrapping
    (the live_loop identity-resume algorithm); an empty pool leaves the cursor unchanged."""
    if not pool:
        return [], cursor
    start = bisect.bisect_right(pool, cursor) if cursor is not None else 0
    if start >= len(pool):
        start = 0
    chunk = [pool[(start + i) % len(pool)] for i in range(min(n, len(pool)))]
    return chunk, chunk[-1]


def _carry_within_cycle(valid_until, computed_at, now, cycle_days: int) -> bool:
    """A row aged exactly one cycle is dropped (FR-8 ``>=``). The age clause only bites after
    ``live_only_cycle_max_days`` is lowered — do not delete it as redundant."""
    return valid_until > now and now - computed_at < timedelta(days=cycle_days)


def _resolve_action_tag(candidate: dict, exit_fires: bool):
    """Derive an OpportunityActionTag for a materialized candidate (feature 097), real data only.

    Priority: (1) a held+attributed position whose exit_rule fires → REDUCE (FR-8a, signal-free);
    (2) a signal's ``direction × held`` via ``_action_for`` (feature-083 semantics, FR-8b);
    (3) a curated candidate with no actionable signal → ADD if held (a monitored holding), else
    ENTER (a curated entry candidate). A *speculative* signal-only candidate with no actionable
    signal (e.g. a sell with no position) returns None → the caller drops it (matches the
    pre-097 behavior where such a signal produced no row)."""
    held = candidate["is_held"]
    if held and exit_fires:
        return analysis_pb2.OPPORTUNITY_ACTION_TAG_REDUCE
    if candidate["best_direction"]:
        a = _action_for(candidate["best_direction"], held)
        if a is not None:
            return a
    if candidate["is_watchlist"] or candidate["is_held"]:
        return (
            analysis_pb2.OPPORTUNITY_ACTION_TAG_ADD
            if held
            else analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER
        )
    return None


def _primary_source(provenance: list[str]) -> str:
    """The single ``Opportunity.source`` string (kept for back-compat) = the first signal-source
    origin in ``provenance``, skipping the ``_PROVENANCE_STRUCTURAL_MARKERS`` structural markers
    (``watchlist``/``position``/``denied``). feature 190: iterates the SAME constant the read-path
    LATERAL binds, so the SQL and Python derivations can never drift."""
    for origin in provenance:
        if origin not in _PROVENANCE_STRUCTURAL_MARKERS:
            return origin
    return ""


def _clamp01(x: float) -> float:
    """Clamp to [0, 1]."""
    return 0.0 if x < 0.0 else 1.0 if x > 1.0 else x


_COMPOSITE_OPPOSING_DIRECTION = {"buy": "sell", "sell": "buy"}


def _composite_signal_subscore(contribs: "list[tuple[str, float]]", best_direction: str) -> float:
    """Direction-scoped multiplicative attenuation for the composite_score signal axis (feature
    199). ``contribs`` is ``[(direction, decayed_conviction), …]``. Anchored on ``best_direction``
    (which the main compute picks on RAW conviction, not the decayed measure) so heal and compute
    agree: ``agree`` = max decayed among contribs matching ``best_direction``; ``conflict`` = max
    decayed among the opposing TRADEABLE direction (buy↔sell; ``hold``/``""`` count as neither).
    ``s = clamp(agree)·(1 − clamp(conflict))`` — multiplicative, MAX-consistent with ``signal_axis``
    (a sum/count fold would re-introduce an incommensurable 0.5-neutral scale). Presence is the
    caller's job (``contribs`` non-empty)."""
    opposing = _COMPOSITE_OPPOSING_DIRECTION.get(best_direction, "")
    max_agree = 0.0
    max_conflict = 0.0
    for direction, eff in contribs:
        if direction == best_direction:
            max_agree = max(max_agree, eff)
        elif opposing and direction == opposing:
            max_conflict = max(max_conflict, eff)
    return _clamp01(max_agree) * (1.0 - _clamp01(max_conflict))


def _composite_score(scored: "list[tuple[float, float]]", k: float) -> "float | None":
    """Per-opportunity composite ranking ordinal via empirical-Bayes shrinkage over the axes
    PRESENT at compute (feature 199). ``scored`` is ``[(wᵢ, sᵢ), …]``; returns
    ``(Σwᵢ·sᵢ + 0.5·k)/(Σwᵢ + k)``. ``Σw ≤ 0 → None`` (never a computed 0.5): the honest
    not-yet-computed / nothing-to-fuse state. A PRESENT sub-score of 0.0 is an active pull-down (its
    weight is counted), distinct from an ABSENT axis (weight omitted). This is a RANKING ordinal,
    NOT a probability / sizing / alert / risk input (ANALYSIS-11; cf. ExternalSignal.conviction)."""
    total_w = sum(w for w, _s in scored)
    if total_w <= 0:
        return None
    return (sum(w * s for w, s in scored) + 0.5 * k) / (total_w + k)


def _strategy_weight(overall_score: "float | None", provisional: bool, floor: float) -> float:
    """feature 200 — affine grade weight for the symbol_score fold. Returns ``floor`` when the
    strategy has no graded score (``overall_score is None``) OR its grade is provisional (too little
    evidence to trust); else ``floor + (1 - floor)·clamp01(overall_score)``. Never 0 — an unproven
    strategy's opportunity still contributes a term (FR-4/@AC-7)."""
    if overall_score is None or provisional:
        return floor
    return floor + (1.0 - floor) * _clamp01(overall_score)


def _symbol_score(terms: "list[float]", gamma: float) -> "float | None":
    """feature 200 — geometric rank-decay fold of a symbol's per-opportunity terms
    (``composite × strategy_weight``): ``Σ γ^i · t_(i)`` with ``terms`` sorted DESC, so the fold is
    order-insensitive (@AC-10; heal/compute byte-parity) and diminishing (each successive term is
    down-weighted). Empty ``terms`` → ``None`` (no score-eligible opportunity for the symbol). A
    RANKING ordinal on a bounded non-``[0,1]`` scale (< 2·max_term for γ<1), NOT a cardinal input
    (ANALYSIS-13). The caller read-clamps γ to ``[0, 0.99]`` (γ≥1 stops the decay / inverts)."""
    if not terms:
        return None
    return sum(gamma**i * t for i, t in enumerate(sorted(terms, reverse=True)))


def _symbol_score_for_group(
    rows, grade_lookup, cfg_gamma: float, cfg_floor: float
) -> "float | None":
    """feature 200 — the SINGLE shared fold both the compute pass and the surgical heal call, so the
    two produce a byte-identical symbol_score for the same inputs (determinism parity). A
    NULL-composite row contributes no term (skipped, never coerced to 0 — @AC-6).
    ``grade_lookup(strategy_id)`` returns ``(overall_score, provisional)`` and is owner-gated by the
    caller (a strategy the caller does not own weights at the floor — anti-IDOR, fails.md:1153)."""
    terms = [
        r["composite_score"] * _strategy_weight(*grade_lookup(r["strategy_id"]), cfg_floor)
        for r in rows
        if r["composite_score"] is not None
    ]
    return _symbol_score(terms, cfg_gamma)


def _row_to_opportunity(row: dict) -> "analysis_pb2.Opportunity":
    """Map a materialized ``analysis.opportunities`` row (LEFT JOIN read) to an ``Opportunity``
    proto (feature 097). This is the producer↔reader↔UI contract point the OR-F descriptor-parity
    test pins — every ``Opportunity`` field is populated here, so a newly-added proto field fails
    the parity test until it is carried."""
    readiness = row.get("readiness_json") or {}
    provenance = list(row.get("provenance") or [])
    opp = analysis_pb2.Opportunity(
        symbol=row["symbol"],
        action=int(row["action"]),
        conviction=float(row.get("conviction") or 0.0),
        passing_conditions=int(readiness.get("passing_conditions", 0)),
        total_conditions=int(readiness.get("total_conditions", 0)),
        thesis=row.get("thesis", ""),
        strategy_id=row.get("strategy_id", ""),
        source=_primary_source(provenance),
        opportunity_key=row["opportunity_key"],
        provenance=provenance,
        # muted is derived from the "denied" provenance marker (analysis.opportunities has no
        # muted column), so it survives the DB round-trip.
        muted=("denied" in provenance),
        # feature 185 — data_unavailable is likewise derived from the "unavailable" provenance
        # marker (no column), so a terminal data-unavailable sentinel survives the JSONB round-trip.
        data_unavailable=("unavailable" in provenance),
        fundamentals_unavailable=("fundamentals_unavailable" in provenance),
        # feature 289 — derived from the "formula_unreadable" provenance marker (no column).
        formula_unreadable=("formula_unreadable" in provenance),
        # feature 215 — the gap label rides readiness_json (no column), like target_price.
        fundamentals_gap=int(readiness.get("fundamentals_gap", 0) or 0),
    )
    valid_until = row.get("valid_until")
    if valid_until is not None:
        opp.valid_until.FromDatetime(valid_until)
    # Compute-time strategy enrichment persisted in readiness_json. conditions = the already-traced
    # leaves (no recompute); target_price/stop_price carried ONLY when present, never fabricated.
    for cond in readiness.get("conditions") or []:
        opp.conditions.append(
            analysis_pb2.ConditionEval(
                ref_name=cond.get("ref_name", ""),
                lhs_value=float(cond.get("lhs_value", 0.0)),
                threshold=float(cond.get("threshold", 0.0)),
                fn=cond.get("fn", ""),
                state=int(cond.get("state", 0)),
                distance_to_threshold=float(cond.get("distance_to_threshold", 0.0)),
            )
        )
    target_price = readiness.get("target_price")
    if target_price is not None:
        opp.target_price = float(target_price)
    stop_price = readiness.get("stop_price")
    if stop_price is not None:
        opp.stop_price = float(stop_price)
    # The raw max ExternalSignal.conviction, carried from readiness_json as explicit-presence
    # (unset when the symbol had no active signal — never a fabricated 0.0).
    signal_confidence = readiness.get("signal_confidence")
    if signal_confidence is not None:
        opp.signal_confidence = float(signal_confidence)
    # feature 199 — composite_score is a dedicated column (not readiness_json); explicit-presence
    # (unset when NULL — nothing to fuse / never computed — never a fabricated 0.0).
    composite_score = row.get("composite_score")
    if composite_score is not None:
        opp.composite_score = float(composite_score)
    # feature 200 — symbol_score is a dedicated column (symbol-uniform roll-up); explicit-presence
    # (unset when NULL — no score-eligible opportunity for the symbol — never a fabricated 0.0).
    symbol_score = row.get("symbol_score")
    if symbol_score is not None:
        opp.symbol_score = float(symbol_score)
    return opp


def _expectancy_from_metrics(win_rate: float, profit_factor: float) -> float:
    """Closed-form expectancy (in avg-loss units) from a run's win_rate + profit_factor —
    no per-trade column needed (feature 083). profit_factor = (wins·avg_win)/(losses·avg_loss),
    so payoff_ratio = profit_factor·(1−win_rate)/win_rate and
    expectancy = win_rate·payoff_ratio − (1−win_rate). Guards win_rate ∈ {0, 1}."""
    if win_rate <= 0.0:
        return 0.0
    if win_rate >= 1.0:
        # All wins: no losing side to normalize against; expectancy is the whole win_rate.
        return win_rate
    payoff_ratio = profit_factor * (1.0 - win_rate) / win_rate
    return win_rate * payoff_ratio - (1.0 - win_rate)


# ── Backtest per-bar diagnostics helpers (feature 064-backtest-debug-info) ───────


def _build_bar_diagnostic(
    symbol, bar_index, bar, indicators, signal_score, conviction, action, warmup
):
    """Assemble one BarDiagnostic row. Shared by both backtest paths (DRY — avoids the
    jscpd block-clone). ``bar.time`` (the marketdata Bar timestamp field) is copied into
    ``timestamp``; ``indicators`` is present-only (unresolved series omitted)."""
    diag = analysis_pb2.BarDiagnostic(
        symbol=symbol,
        bar_index=bar_index,
        open=bar.open,
        high=bar.high,
        low=bar.low,
        close=bar.close,
        volume=bar.volume,
        vwap=bar.vwap,
        signal_score=signal_score,
        conviction=conviction,
        action=action,
        warmup=warmup,
    )
    diag.timestamp.CopyFrom(bar.time)
    for key, value in indicators.items():
        diag.indicators[key] = value
    return diag


def _first_resolved_index(series, n) -> int:
    """First index where ``series`` has a non-None value (observed built-in warm-up length),
    capped at ``n-1``. An all-None series yields ``n-1``."""
    for i, v in enumerate(series):
        if v is not None:
            return min(i, max(n - 1, 0))
    return max(n - 1, 0)


def _classify_no_trade_reason(trades, warmup_bars, n):
    """FR-6: reason a symbol produced 0 trades. Only meaningful when ``trades`` is empty;
    a traded symbol is UNSPECIFIED. INSUFFICIENT_CAPITAL is defined but not emitted (design.md)."""
    if trades:
        return analysis_pb2.NO_TRADE_REASON_UNSPECIFIED
    if warmup_bars >= n:
        return analysis_pb2.NO_TRADE_REASON_ENTIRE_RANGE_WARMUP
    return analysis_pb2.NO_TRADE_REASON_ENTRY_NEVER_TRUE


def _finalize_symbol_diagnostics(symbol, diags, warmup_bars, trades, daily_equity):
    """Apply the Option-C warm-up override pass (bar < warmup_bars → warmup=True, action=WARMUP)
    and classify no_trade_reason, then wrap the rows in a SymbolDiagnostics.

    Also stamps per-bar equity (feature 068): ``daily_equity`` is aligned 1:1 with ``diags``
    by construction (seed point + one append per simulated bar, forced-close patch included),
    and this shared finalize pass is the single stamping point for both engine paths — the
    shared builder ``_build_bar_diagnostic`` runs before the simulation loop computes equity,
    so it cannot carry the value (context.md, sdd-spec session).
    """
    n = len(diags)
    # The two lists must stay 1:1 — `diags[j].equity = daily_equity[j]` is positional. The two
    # engine paths build them differently, so assert it here to fail loudly on any drift.
    assert n == len(daily_equity), (
        f"diags/daily_equity length mismatch for {symbol}: {n} vs {len(daily_equity)} — "
        f"the per-bar equity stamps would be misaligned"
    )
    for i in range(min(n, len(daily_equity))):
        diags[i].equity = daily_equity[i]
    for i in range(n):
        if i < warmup_bars:
            diags[i].warmup = True
            diags[i].action = analysis_pb2.BAR_ACTION_WARMUP
    return analysis_pb2.SymbolDiagnostics(
        symbol=symbol,
        bars=diags,
        no_trade_reason=_classify_no_trade_reason(trades, warmup_bars, n),
        bars_total=n,
        warmup_bars=warmup_bars,
    )


def _score_from_metrics(
    sharpe_ratio: float,
    max_drawdown: float,
    win_rate: float,
    sharpe_weight: float,
    drawdown_weight: float,
    winrate_weight: float,
) -> tuple[float, dict]:
    """Blend raw performance metrics into ``(overall, component_scores)``.

    Extracted from ``_score_from_result`` (feature 065) so a single BacktestResult and a
    per-symbol evidence cell grade through exactly one code path — the derived headline scores
    each cell with this before aggregating.
    """
    sharpe_component = min(max(sharpe_ratio / 2.0, 0.0), 1.0)
    drawdown_component = max(1.0 - (max_drawdown / 0.5), 0.0)
    winrate_component = min(max(win_rate, 0.0), 1.0)
    overall = (
        sharpe_weight * sharpe_component
        + drawdown_weight * drawdown_component
        + winrate_weight * winrate_component
    )
    return overall, {
        "sharpe": sharpe_component,
        "drawdown": drawdown_component,
        "win_rate": winrate_component,
    }


def _grade(overall: float) -> str:
    """Map an overall score in [0, 1] to a letter grade (A/B/C/D/F)."""
    if overall >= 0.8:
        return "A"
    if overall >= 0.65:
        return "B"
    if overall >= 0.5:
        return "C"
    if overall >= 0.35:
        return "D"
    return "F"


def _aggregate_cells(
    scored_cells: list[tuple[int, float, dict]], k: int
) -> tuple[float, dict, int, int] | None:
    """Aggregate per-symbol scored evidence cells into a shrunk headline score.

    ``scored_cells`` is ``[(trading_days, cell_overall, cell_components), ...]``. Evidence
    weights are ``wᵢ = trading_days`` (weight by evidence, never by outcome). The overall is an
    empirical-Bayes shrinkage toward a neutral 0.5 prior:
    ``overall = (Σ wᵢ·sᵢ + 0.5·k) / (Σ wᵢ + k)`` where ``k`` (``analysis.scoring.shrinkage_days``)
    is the pseudo-count in trading days. Each component is shrunk identically (same k, same 0.5
    prior) over its weighted mean (weights renormalized wᵢ/Σw), and non-finite aggregated
    components are dropped (mirrors ``_persist_strategy_score``'s isfinite guard). ``Σw == 0``
    (zero evidence) → ``None`` — never an equal-weighted fallback. Returns
    ``(overall, components, n_symbols, total_days)``.
    """
    total_w = sum(days for days, _s, _c in scored_cells)
    if total_w <= 0:
        return None
    kf = float(k)
    prior = 0.5
    denom = total_w + kf

    weighted_overall = sum(days * s for days, s, _c in scored_cells)
    overall = (weighted_overall + prior * kf) / denom

    comp_keys: set[str] = set()
    for _d, _s, comps in scored_cells:
        comp_keys.update(comps.keys())
    components: dict[str, float] = {}
    for key in comp_keys:
        weighted_c = sum(
            days * comps[key]
            for days, _s, comps in scored_cells
            if key in comps and math.isfinite(comps[key])
        )
        shrunk = (weighted_c + prior * kf) / denom
        if math.isfinite(shrunk):
            components[key] = shrunk

    return overall, components, len(scored_cells), int(total_w)


def _score_from_result(
    strategy_id: str,
    result: "analysis_pb2.BacktestResult",
    sharpe_weight: float,
    drawdown_weight: float,
    winrate_weight: float,
) -> "analysis_pb2.StrategyScore":
    """Grade a single backtest into a StrategyScore (Sharpe / drawdown / win-rate blend).

    Keeps its signature and delegates to ``_score_from_metrics`` / ``_grade`` (feature 065) so
    the per-run history score and the derived headline share one scoring code path.
    """
    overall, components = _score_from_metrics(
        result.sharpe_ratio,
        result.max_drawdown,
        result.win_rate,
        sharpe_weight,
        drawdown_weight,
        winrate_weight,
    )
    return analysis_pb2.StrategyScore(
        strategy_id=strategy_id,
        overall_score=overall,
        rating=_grade(overall),
        component_scores=components,
    )


def _row_to_backtest_summary(row: dict) -> "analysis_pb2.BacktestRunSummary":
    """Convert an analysis.backtest_runs row to a BacktestRunSummary proto.

    ``status`` is stored as the enum name (e.g. "BACKTEST_STATUS_OK"); an unknown/blank value
    maps to UNSPECIFIED. A null score persists as 0 / "" (proto3 scalars have no null).
    """
    try:
        status = analysis_pb2.BacktestStatus.Value(row.get("status") or "")
    except ValueError:
        status = analysis_pb2.BACKTEST_STATUS_UNSPECIFIED
    # sizing_mode stored as the enum name; a null/legacy row → UNSPECIFIED.
    try:
        sizing_mode = analysis_pb2.SizingMode.Value(row.get("sizing_mode") or "")
    except ValueError:
        sizing_mode = analysis_pb2.SIZING_MODE_UNSPECIFIED
    # fill_model stored as the enum name; a null/pre-151 row → UNSPECIFIED.
    try:
        fill_model = analysis_pb2.FillModel.Value(row.get("fill_model") or "")
    except ValueError:
        fill_model = analysis_pb2.FILL_MODEL_UNSPECIFIED
    summary = analysis_pb2.BacktestRunSummary(
        backtest_id=row.get("backtest_id", ""),
        strategy_id=row.get("strategy_id", ""),
        status=status,
        total_return=float(row.get("total_return") or 0.0),
        annualized_return=float(row.get("annualized_return") or 0.0),
        sharpe_ratio=float(row.get("sharpe_ratio") or 0.0),
        max_drawdown=float(row.get("max_drawdown") or 0.0),
        win_rate=float(row.get("win_rate") or 0.0),
        total_trades=int(row.get("total_trades") or 0),
        profit_factor=float(row.get("profit_factor") or 0.0),
        symbols=list(row.get("symbols") or []),
        overall_score=float(row["overall_score"]) if row.get("overall_score") is not None else 0.0,
        rating=row.get("rating") or "",
        sizing_mode=sizing_mode,
        fill_model=fill_model,
    )
    completed = row.get("completed_at")
    if completed is not None:
        ts = Timestamp()
        ts.FromDatetime(completed)
        summary.completed_at.CopyFrom(ts)
    return summary


# ── Partial strategy update ───────────────────────────────────────────────────
#
# Top-level StrategyDefinition paths an update_mask may name. Deliberately flat and closed —
# a mask is an authorization-shaped input and an open path set invites surprises.
_MASKABLE_PATHS = frozenset(
    {
        "display_name",
        "components",
        "entry_rule",
        "exit_rule",
        "signal_params",
        "cooldown_days",
        "exit_cooldown_days",
        "denied_symbols",  # entry-only deny list (rides definition_json)
        "signal_eligible",  # gates the platform-wide active-signal universe term
        "sector_param_overrides",  # feature 217 per-sector component-param overrides
    }
)

# These live in real columns and are overlaid at read time by _row_to_strategy_definition, so
# masking them would write a value that the next read silently discards. Rejected outright.
_COLUMN_AUTHORITATIVE_PATHS = frozenset({"strategy_id", "active", "live_enabled"})


class _MergeRejected(Exception):
    """A merged definition failed validation or the erasure guard — abort INVALID_ARGUMENT."""


def _merge_definition_json(stored_json: dict, definition, mask_paths) -> dict:
    """AIP-161 field-mask merge of `definition` onto the stored JSON (feature 070).

    One uniform rule for every path — deliberately NOT "scalars from the proto object, repeated
    and message fields from the dict". `MessageToDict` omits default-valued no-presence fields,
    so a two-rule merge silently no-ops three of the six maskable paths: a masked
    ``components: []`` never appears in the dict (component clear does nothing), and a
    masked-unset ``signal_params`` read off the proto persists ``{}`` where the key was
    previously absent — changing the JSONB key set and therefore the definition fingerprint.

    So: **masked path present in the request → overwrite; masked path absent → clear.** That
    "absent means clear" half is the only way to express erasure at all, because proto3 gives
    ``components`` / ``entry_rule`` / ``exit_rule`` no field presence.
    """
    full = json_format.MessageToDict(definition, preserving_proto_field_name=True)
    merged = dict(stored_json or {})
    for path in mask_paths:
        if path in full:
            merged[path] = full[path]
        else:
            merged.pop(path, None)
    return merged


def _guard_erasure(old_json: dict, new_json: dict, mask_paths: set) -> str | None:
    """Reject a write that would strip an existing strategy's components or rules (FR-2b).

    "Explicitly requested" means the path is named in the mask. This deliberately applies to a
    **maskless** UPDATE too, so the reported incident fails closed even against a completely
    unpatched client — the server alone stops the data loss. No legitimate caller trips it: the
    StrategyWizard's own step gates require a non-empty component list and non-blank rules
    before it can submit.

    Returns an error message, or None when the write is safe.
    """
    old_json = old_json or {}
    new_json = new_json or {}

    if old_json.get("components") and not new_json.get("components"):
        if "components" not in mask_paths:
            return (
                "refusing to clear 'components' on an existing strategy: the request carried no "
                "components and did not name it in update_mask. To erase deliberately, include "
                "'components' in update_mask."
            )

    for rule in ("entry_rule", "exit_rule"):
        if old_json.get(rule) and not new_json.get(rule) and rule not in mask_paths:
            return (
                f"refusing to blank '{rule}' on an existing strategy: the request carried no "
                f"{rule} and did not name it in update_mask. To erase deliberately, include "
                f"'{rule}' in update_mask."
            )
    return None


_FINGERPRINT_EXCLUDED_KEYS = frozenset({"display_name", "active", "live_enabled", "origin"})


def _definition_fingerprint(definition_json: dict) -> str:
    """sha256 of a strategy's scoring-relevant definition — the evidence-cell eligibility key.

    Canonicalization rule (design.md § fingerprint, open-risk mitigation): only ever hash a
    DB-returned ``strategies`` row's ``definition_json`` (post-``StrategiesRepository._to_dict``),
    never a request proto dict — ``_row_to_strategy_definition`` overlays the column-authoritative
    fields (strategy_id/display_name/active/live_enabled) at read time, so a request dict would not
    canonicalize to the same bytes. ``display_name``/``active``/``live_enabled`` are excluded so a
    rename or a live-toggle never invalidates a strategy's accumulated evidence; a change to the
    entry/exit rules or components (which DO change scoring behavior) yields a new fingerprint and a
    fresh evidence base. ``None``/``{}`` hash identically.
    """
    filtered = {
        k: v for k, v in (definition_json or {}).items() if k not in _FINGERPRINT_EXCLUDED_KEYS
    }
    canonical = json.dumps(filtered, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


# Every FormulaDefinition/FormulaParameter/FormulaOutput field must sit in exactly one set; the
# descriptor-walk test fails on an unclassified proto field. `author` stays DISPLAY (legacy repair).
_FORMULA_BEHAVIOURAL_FIELDS = frozenset(
    {"source", "input_schema", "parameters", "outputs", "warmup_period", "fundamental_inputs"}
)
_FORMULA_DISPLAY_FIELDS = frozenset(
    {
        "formula_id",
        "name",
        "description",
        "author",
        "created_at",
        "updated_at",
        "is_public",
        "deleted",
        "origin",
    }
)
_FORMULA_PARAMETER_BEHAVIOURAL_FIELDS = frozenset(
    {"name", "type", "default_value", "required", "min", "max"}
)
_FORMULA_PARAMETER_DISPLAY_FIELDS = frozenset({"description"})
_FORMULA_OUTPUT_BEHAVIOURAL_FIELDS = frozenset({"name"})
_FORMULA_OUTPUT_DISPLAY_FIELDS = frozenset({"description"})


def _formula_digest(formula) -> str:
    """sha256 of a formula's behavioural content; a display-only edit leaves it unchanged."""
    raw = json_format.MessageToDict(formula, preserving_proto_field_name=True)
    kept = {k: v for k, v in raw.items() if k in _FORMULA_BEHAVIOURAL_FIELDS}
    if "parameters" in kept:
        kept["parameters"] = [
            {k: v for k, v in p.items() if k in _FORMULA_PARAMETER_BEHAVIOURAL_FIELDS}
            for p in kept["parameters"]
        ]
    if "outputs" in kept:
        kept["outputs"] = [
            {k: v for k, v in o.items() if k in _FORMULA_OUTPUT_BEHAVIOURAL_FIELDS}
            for o in kept["outputs"]
        ]
    canonical = json.dumps(kept, sort_keys=True, separators=(",", ":"))
    return hashlib.sha256(canonical.encode("utf-8")).hexdigest()


# A refused formula's digest marker; an object(), never a string, so it can never be hashed.
_UNREADABLE = object()
_FORMULA_VERSION_WARNING = "evidence not recorded: formula version unavailable — rerun"
_FORMULA_VERSION_UNKNOWN_MSG = "formula version unavailable — grade unchanged"


class _FormulaRead(NamedTuple):
    metrics: list
    digest: object  # hex str, _UNREADABLE, or None for an outage


def _evidence_fingerprint(definition_json: dict, digests: dict) -> str:
    """The evidence-cell key: the definition hash, plus a formula suffix when digests exist."""
    def_hash = _definition_fingerprint(definition_json)
    if not digests:
        return def_hash
    if any(not isinstance(d, str) for d in digests.values()):
        raise ValueError("a refused or unknown formula digest cannot be stamped")
    joined = ";".join(f"{fid}={digests[fid]}" for fid in sorted(digests))
    return def_hash + "." + hashlib.sha256(joined.encode("utf-8")).hexdigest()


def _row_to_strategy_template(row: dict) -> "analysis_pb2.StrategyTemplate":
    meta = common_pb2.TemplateMeta(
        template_id=row["template_id"],
        kind=common_pb2.TEMPLATE_KIND_STRATEGY,
        name=row.get("name") or "",
        description=row.get("description") or "",
        version=int(row.get("version") or 0),
        retired=row.get("retired_at") is not None,
        read_only=row.get("created_by") == SYSTEM_IDENTITY,
    )
    if row.get("created_at") is not None:
        meta.created_at.FromDatetime(row["created_at"])
    if row.get("updated_at") is not None:
        meta.updated_at.FromDatetime(row["updated_at"])
    payload = json_format.ParseDict(
        row.get("payload") or {}, analysis_pb2.StrategyDefinition(), ignore_unknown_fields=True
    )
    return analysis_pb2.StrategyTemplate(meta=meta, payload=payload)


def _row_to_score(row: dict) -> "analysis_pb2.StrategyScore":
    """Convert an analysis.strategy_scores_v2 row to a StrategyScore proto (feature 064).

    Decodes the ``component_scores`` map (NOT ``definition_json`` — the copy-trap the design
    called out); the repo's _to_dict already JSON-decodes the JSONB column to a plain dict.
    """
    return analysis_pb2.StrategyScore(
        strategy_id=row["strategy_id"],
        overall_score=row["overall_score"],
        rating=row["rating"],
        component_scores=row.get("component_scores") or {},
        # Evidence provenance; pre-007 rows lack these keys → defaults.
        evidence_symbols=int(row.get("n_symbols") or 0),
        evidence_days=int(row.get("total_trading_days") or 0),
        provisional=bool(row.get("provisional") or False),
    )


# Dead feature-097 blend keys (no StrategyDefinition consumer reads them); stripped at READ only —
# re-keying stored definition_json would churn the fingerprint. Load-bearing: symbols/target/stop.
_DEAD_SIGNAL_PARAM_KEYS = frozenset(
    {"signal_sources", "signal_weight", "technical_weight", "min_conviction"}
)


def _strip_dead_signal_params(definition) -> None:
    """Drop the dead feature-097 blend keys from a definition's ``signal_params`` in place, keeping
    every load-bearing key (``symbols``/``target``/``stop``). No-op when the struct is unset."""
    if not definition.HasField("signal_params"):
        return
    fields = definition.signal_params.fields
    for key in _DEAD_SIGNAL_PARAM_KEYS:
        if key in fields:
            del fields[key]


def _component_error_text(e: Exception) -> str:
    """User-facing `ComponentSeries.error`: an RpcError's `details()`, never its repr with transport
    internals."""
    if isinstance(e, grpc.RpcError):
        return e.details() or e.code().name
    return str(e)


def _row_to_strategy_definition(
    row: dict, *, strip_dead_signal_params: bool = True
) -> "analysis_pb2.StrategyDefinition":
    """Convert an analysis.strategies row (definition_json JSONB) to a StrategyDefinition proto.

    ``strip_dead_signal_params`` (default True) drops the dead feature-097 blend keys so every
    served payload is clean. The persist-building UPDATE-merge site passes **False** so a masked
    update that does not touch ``signal_params`` (e.g. a rename) never re-keys an existing dirty
    row's JSON and thereby churns its fingerprint (R1-D1 — see ``_DEAD_SIGNAL_PARAM_KEYS``).
    A present, non-object `definition_json` raises `json_format.ParseError`."""
    definition_json = row.get("definition_json", {})
    if not isinstance(definition_json, Mapping):
        raise json_format.ParseError(
            f"strategy {row.get('user_id')}/{row.get('strategy_id')}: definition_json is not "
            f"a JSON object ({type(definition_json).__name__})"
        )
    definition = json_format.ParseDict(
        definition_json, analysis_pb2.StrategyDefinition(), ignore_unknown_fields=True
    )
    # Column values are authoritative over the embedded JSON copy.
    definition.strategy_id = row["strategy_id"]
    definition.display_name = row["display_name"]
    definition.active = row["active"]
    # live_enabled column absent on rows predating that migration.
    definition.live_enabled = bool(row.get("live_enabled", False))
    # The user_id column is authoritative — a migrated row carries its owner only on the column;
    # the live loop keys its state by this value (must match the cooldown rows).
    definition.user_id = row.get("user_id", "") or ""
    # Provenance is column-authoritative; a body-supplied origin is never served.
    definition.ClearField("origin")
    _set_origin_from_row(definition.origin, row)
    if strip_dead_signal_params:
        _strip_dead_signal_params(definition)
    return definition


def _set_origin_from_row(origin, row: dict) -> None:
    """Copy a strategies row's origin columns into ``origin`` (no-op when not an instance)."""
    if row.get("origin_template_id"):
        origin.template_id = row["origin_template_id"]
        origin.template_version = int(row.get("origin_template_version") or 0)


def _unwrap_value(v):
    """Unwrap a google.protobuf.Value to a Python scalar."""
    kind = v.WhichOneof("kind")
    if kind == "number_value":
        return v.number_value
    if kind == "string_value":
        return v.string_value
    if kind == "bool_value":
        return v.bool_value
    if kind == "list_value":
        return [_unwrap_value(i) for i in v.list_value.values]
    if kind == "struct_value":
        return {k: _unwrap_value(vv) for k, vv in v.struct_value.fields.items()}
    return None


# The module-level alias near the imports preserves the old _compute_signal_score name for callers.


def _compute_metrics(
    daily_equity: list[float],
    trades: list,
    initial_equity: float,
    period_years: float | None = None,
) -> dict:
    """Compute backtest performance metrics from daily equity curve and trade list.

    ``period_years`` (feature 149): annualize ``annualized_return`` over the run's real
    window span rather than the equity-curve length. The aggregate ``daily_equity`` is a
    concatenation of N per-symbol curves (RunBacktest threads one running equity serially
    through each symbol and extends the curve), so ``len(daily_equity)-1`` is ~N× the true
    trading-day count and under-scaled the old ``252/n_days`` exponent by ~N. When
    ``period_years`` is None (per-symbol evidence cells, which pass a single-symbol curve
    whose length ≈ the window) the legacy curve-length behaviour is preserved, keeping the
    feature-065 derived grade unchanged.
    """
    if len(daily_equity) < 2:
        return {
            "total_return": 0.0,
            "annualized_return": 0.0,
            "sharpe_ratio": 0.0,
            "max_drawdown": 0.0,
            "win_rate": 0.0,
            "profit_factor": 1.0,
        }

    equity = np.array(daily_equity, dtype=float)
    returns = np.diff(equity) / equity[:-1]
    returns = returns[np.isfinite(returns)]

    total_return = (equity[-1] - initial_equity) / initial_equity
    if period_years is not None and period_years > 0:
        annualized_return = (1 + total_return) ** (1.0 / period_years) - 1
    else:
        n_days = len(daily_equity) - 1
        annualized_return = (
            (1 + total_return) ** (252.0 / max(n_days, 1)) - 1 if n_days > 0 else 0.0
        )

    mean_r = float(np.mean(returns)) if len(returns) > 0 else 0.0
    std_r = float(np.std(returns)) if len(returns) > 1 else 1e-9
    sharpe_ratio = (mean_r / max(std_r, 1e-9)) * math.sqrt(252)

    # Max drawdown via cumulative high-water mark
    cummax = np.maximum.accumulate(equity)
    drawdowns = (equity - cummax) / cummax
    max_drawdown = float(abs(np.min(drawdowns))) if len(drawdowns) > 0 else 0.0

    pnls = [t.pnl for t in trades]
    win_rate = (sum(1 for p in pnls if p > 0) / len(pnls)) if pnls else 0.0
    gross_profit = sum(p for p in pnls if p > 0)
    gross_loss = abs(sum(p for p in pnls if p < 0))
    profit_factor = (
        (gross_profit / gross_loss) if gross_loss > 0 else (1.0 if gross_profit == 0 else 999.0)
    )

    return {
        "total_return": float(total_return),
        "annualized_return": float(annualized_return),
        "sharpe_ratio": float(sharpe_ratio),
        "max_drawdown": float(max_drawdown),
        "win_rate": float(win_rate),
        "profit_factor": float(profit_factor),
    }
