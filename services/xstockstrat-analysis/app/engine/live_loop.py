"""
LiveEvaluationLoop — continuous strategy-to-alert runtime (feature 048).

Runs as an asyncio background task alongside the gRPC server. On a configurable
cadence it evaluates every live-enabled strategy (``analysis.strategies.live_enabled
= TRUE``) against recent bars using the **shared 047 evaluator**, and emits an alert
via xstockstrat-notify on entry/exit *transitions* (edge-triggered, FR-4).

Safety (FR-6): this module never places orders or touches the trading write surface — it
only reads market data / signals / portfolio (watchlist + held positions) and writes alerts
+ ledger events. The read-only portfolio query is feature 132 (owner-scoped universe).

Symbols (feature 132): each live strategy's evaluation universe is resolved by
``resolve_universe`` from the owner's watchlist + held positions + (iff ``signal_eligible``)
the owner's own + `system` active signals, minus the strategy's ``denied_symbols`` deny list.
A held + denied symbol is retained for exit only (entry-only deny). The pre-132
``signal_params.symbols`` list remains an explicit universe override when set.
"""

import asyncio
import logging
import time
import uuid
from bisect import bisect_right
from datetime import UTC, date, datetime, timedelta
from typing import NamedTuple

import grpc
from gen.analysis.v1 import analysis_pb2
from gen.common.v1 import common_pb2
from gen.ingest.v1 import ingest_pb2
from gen.marketdata.v1 import marketdata_pb2
from gen.notify.v1 import notify_pb2
from google.protobuf import json_format
from google.protobuf.struct_pb2 import Struct
from google.protobuf.timestamp_pb2 import Timestamp
from opentelemetry import metrics

from app import telemetry
from app.config.watcher import int_positive
from app.engine.fundsignal_loop import fundsignal_source_slug
from app.engine.universe_reads import (
    DRAIN_PAGE_SIZE,
    DRAIN_PAGES,
    UniverseReadError,
    drain_signals,
    drain_watchlist,
)
from app.handlers.servicer import (
    _definition_fingerprint,
    _drain_positions_paged,
    _fetch_historical_fundamentals_paged,
    _normalize_symbol,
    _PositionsPageError,
    _record_pit_failure,
    _record_snapshot_failure,
    _row_to_strategy_definition,
    _snapshot_periods,
    blend_strategy_id,
    default_cooldown_days,
)
from app.identity import SYSTEM_READ_META, owner_metadata
from app.repositories.strategies import StrategiesRepository
from app.services import sector_params, warmup
from app.services.cooldown import is_cooldown_active, resolve_cooldown_days
from app.services.evaluator import _bar_date, _is_transient_formula_error, _validate_definition
from app.services.fundamentals_guard import (
    Availability,
    _definition_has_fundamental,
    _definition_wants_fundamentals_formula,
    assess,
)

log = logging.getLogger(__name__)

_LOOKBACK_DAYS = 365  # window of bars fetched per (strategy, symbol) for warm-up + evaluation
# symbols per GetFundamentalsMulti chunk
_FUNDAMENTALS_CHUNK = 50

# Sentinel _eval_pair returns when GetBars came back empty, so _run_cycle can distinguish a
# genuine data gap (worth a WARN) from an evaluated-but-no-decision pair.
_EVAL_NO_BARS = "no_bars"
_EVAL_TIMEOUT = "timeout"
_EVAL_UNCHANGED = "unchanged"

# >= indicators sandbox.timeout_ms + startup_grace_ms + 0.5 s on every staging host (15.5/20.5 s
# measured); revisit if those keys rise.
_LIVE_CALL_TIMEOUT_S = 30
_LIVE_MD_TIMEOUT_S = 10
_LIVE_EMIT_TIMEOUT_S = 5
_COOLDOWN_WRITE_BUDGET_S = 5
_PAIR_COMPUTE_DEADLINE_S = 120
_MAX_CONSECUTIVE_TIMEOUTS = 5
# Refusals (PERMISSION_DENIED, NOT_FOUND, ...) stay `error`: feature 289 @AC-11 pins their log line.
_PAIR_TIMEOUT_CODES = frozenset({grpc.StatusCode.DEADLINE_EXCEEDED, grpc.StatusCode.UNAVAILABLE})

# Live (strategy, symbol) pairs deferred past max_strategies_per_cycle in a cycle.
_TRUNCATION_COUNTER = metrics.get_meter(__name__).create_counter(
    "analysis.live_loop.truncated_pairs",
    description="Live (strategy, symbol) pairs deferred past max_strategies_per_cycle in one cycle",
)


def _is_pair_timeout(exc: BaseException) -> bool:
    if isinstance(exc, TimeoutError):
        return True
    if isinstance(exc, grpc.RpcError):
        code = getattr(exc, "code", None)
        return callable(code) and code() in _PAIR_TIMEOUT_CODES
    return _is_transient_formula_error(exc)


def _pair_label(key: tuple | None) -> str:
    """Rotation cursor ``(created_at, strategy_id, symbol)`` rendered as ``strategy_id/symbol``."""
    return "start" if key is None else f"{key[1]}/{key[2]}"


def strategy_symbols(definition) -> list[str]:
    """The per-strategy symbol universe from ``signal_params.symbols`` (empty if unset).

    Single source of the live-loop firing contract (feature 089): the loop selects rows and the
    SetStrategyLive precondition both call this, so an "enabled but never-fires" (no-symbols) config
    is rejected by exactly the predicate the consumer applies — no drift (C-10).
    """
    if not definition.HasField("signal_params"):
        return []
    params = json_format.MessageToDict(definition.signal_params)
    return [str(s) for s in (params.get("symbols") or [])]


class ResolvedUniverse(NamedTuple):
    """Owner-scoped evaluation universe for one strategy, deny list applied (feature 132)."""

    universe: set  # entry-eligible: (union − denied) ∪ (held ∩ denied)
    deny_entry: set  # held ∩ denied — entry edge suppressed, exit edge still traces
    union: set  # pre-deny coverage (allowlist override, else watchlist∪held∪signals-if-eligible)
    denied: set  # normalized denied_symbols


def resolve_universe(
    definition,
    watchlist,
    held,
    signals,
    *,
    blend_id: str = "",
    fundamentals_universe=None,
) -> "ResolvedUniverse":
    """Owner-scoped evaluation universe for a strategy, with the deny list applied (feature 132).

    Supersedes the feature-089 ``strategy_symbols`` allowlist-only contract. ``watchlist`` /
    ``held`` / ``signals`` are the caller's per-owner symbol sets (normalized here defensively).

    - ``union`` (pre-deny coverage): a non-empty ``signal_params.symbols`` allowlist is an explicit
      universe override (AC-5), used verbatim; otherwise
      ``watchlist ∪ held ∪ (signals iff signal_eligible)``.
    - ``denied``: normalized ``denied_symbols``.
    - ``universe`` (entry-eligible): ``(union − denied) ∪ (held ∩ denied)`` — a held+denied symbol
      is retained so its EXIT edge still traces (entry-only deny); caller suppresses only its entry.
    - ``deny_entry``: ``held ∩ denied`` — held+denied members whose entry edge is muted.

    Feature 168 (blend force-run): when ``blend_id`` is set and this strategy IS it, the pre-deny
    coverage is the platform-wide ``fundamentals_universe`` (fundamentals-source signals ∩ symbols
    with fundamentals data) rather than watchlist/held/signals, so the blend evaluates on the
    fundamentals universe "and nowhere else" on **every** caller (the live loop, the opportunity
    queue, and the boot entry-backfill) — not only the loop. ``signal_eligible`` is inert for the
    blend by construction. A held+denied symbol is still retained (exit-only). Callers pass these
    kwargs only when the blend is active (kill-switch on AND that strategy live) with a non-empty
    universe; otherwise the blend contributes nothing and the caller skips it (loop-pacing parity).
    """
    denied = {_normalize_symbol(s) for s in definition.denied_symbols}
    held = {_normalize_symbol(s) for s in held}
    deny_entry = held & denied
    if blend_id and definition.strategy_id == blend_id:
        # Pre-deny coverage = the fundamentals universe; deny_entry re-adds held+denied for exits.
        union = {_normalize_symbol(s) for s in (fundamentals_universe or ())} | deny_entry
    else:
        allowlist = {_normalize_symbol(s) for s in strategy_symbols(definition)}
        watchlist = {_normalize_symbol(s) for s in watchlist}
        signals = {_normalize_symbol(s) for s in signals}
        union = allowlist or (watchlist | held | (signals if definition.signal_eligible else set()))
    universe = (union - denied) | deny_entry
    return ResolvedUniverse(universe=universe, deny_entry=deny_entry, union=union, denied=denied)


async def resolve_fundamentals_universe(ingest, marketdata, cfg) -> set:
    """feature 168 — the platform-wide fundamentals universe shared by every caller of the blend
    force-run: symbols with an active signal from the fundamentals source AND actual fundamentals
    data (a ``GetFundamentalsMulti`` row). Fails **closed to empty** on any error (FR-6/AC-6) —
    never a broad watchlist/held fallback. The producer's signals are `system`-owned, so this reads
    the SYSTEM scope as the granted `system` identity (feature 224). Extracted from the loop so the
    opportunity queue and the entry-backfill resolve the identical set (the single seam that keeps
    the three callers aligned).
    """
    try:
        if ingest is None or marketdata is None:
            return set()
        # The fundamentals source slug is config-driven, never hardcoded.
        slug = fundsignal_source_slug(cfg)
        # Signals set S: active signals filtered to the fundamentals source, paginated.
        now = Timestamp()
        now.GetCurrentTime()
        window = common_pb2.TimeRange(start=now, end=now)
        signal_symbols: set = set()
        page_token = ""
        for _ in range(DRAIN_PAGES):
            resp = await ingest.QuerySignals(
                ingest_pb2.QuerySignalsRequest(
                    source=slug,
                    active_window=window,
                    page=common_pb2.PageRequest(page_size=DRAIN_PAGE_SIZE, page_token=page_token),
                    scope=ingest_pb2.SIGNAL_SCOPE_SYSTEM,
                ),
                metadata=SYSTEM_READ_META,
            )
            signal_symbols.update(_normalize_symbol(s.symbol) for s in resp.signals)
            page_token = resp.page.next_page_token
            if not page_token:
                break
        # Fundamentals set F: keep only symbols marketdata has a fundamentals row for.
        fundamentals_symbols: set = set()
        ordered = sorted(signal_symbols)
        for i in range(0, len(ordered), _FUNDAMENTALS_CHUNK):
            chunk = ordered[i : i + _FUNDAMENTALS_CHUNK]
            resp = await marketdata.GetFundamentalsMulti(
                marketdata_pb2.GetFundamentalsMultiRequest(symbols=chunk),
            )
            fundamentals_symbols.update(_normalize_symbol(f.symbol) for f in resp.fundamentals)
        return signal_symbols & fundamentals_symbols
    except Exception as e:  # fail-closed to empty; no broad fallback
        log.warning("fundamentals-universe resolve failed: %s", e)
        return set()


def _apply_transition(
    in_position: bool,
    entry_time: datetime | None,
    last_exit_at: datetime | None,
    decision,
    bar_dt: datetime,
    cooldown_days: int,
    exit_cooldown_days: int,
    deny_entry: bool = False,
) -> tuple[bool, datetime | None, datetime | None, str | None]:
    """Pure edge-triggered transition step — the ONE shared core for both the live bar
    (_eval_pair) and historical replay (_replay_state), so live/replay parity is structural.
    Returns (new_in_position, new_entry_time, new_last_exit_at, trigger_or_None). `trigger` is
    "entry"/"exit" only on an actual transition; None on steady state OR a gated
    (cooldown-suppressed) attempt. A None entry_time while in_position is an active gate, never
    "never entered".

    ``deny_entry`` (entry-only deny): when True the entry branch is short-circuited while the
    exit branch is byte-for-byte untouched, so a held position on a denied symbol can always
    still be exited. Historical replay never passes it (default False), so a held-denied symbol
    reconstructs a truthful entry_time on restart and its exit still fires.
    """
    if not in_position and decision.entry:
        if deny_entry:
            return in_position, entry_time, last_exit_at, None
        if is_cooldown_active(last_exit_at, bar_dt, cooldown_days):
            return in_position, entry_time, last_exit_at, None
        return True, bar_dt, last_exit_at, "entry"
    if in_position and decision.exit:
        if entry_time is None or is_cooldown_active(entry_time, bar_dt, exit_cooldown_days):
            return in_position, entry_time, last_exit_at, None
        return False, None, bar_dt, "exit"
    return in_position, entry_time, last_exit_at, None


def _replay_state(
    bars,
    decisions,
    cooldown_days: int,
    exit_cooldown_days: int,
    initial_entry_time: datetime | None = None,
    initial_last_exit_at: datetime | None = None,
):
    """Fold _apply_transition over historical (bar, decision) pairs to seed state for a key
    reached for the first time since restart. Pure — plain data in, plain data out; cannot emit
    an alert or ledger write by construction.

    Starts from ``initial_entry_time``/``initial_last_exit_at`` (the caller's already-known
    anchors for this key) rather than unconditionally blank — a short or empty replay window
    must never regress an already-known anchor back to ``None``. `in_position` always starts
    `False` regardless: only the replayed decisions can establish "currently open", never
    durable state (hydration has no concept of it).
    """
    in_position, entry_time, last_exit_at = False, initial_entry_time, initial_last_exit_at
    for bar, decision in zip(bars, decisions, strict=True):
        bar_dt = bar.time.ToDatetime(tzinfo=UTC)
        in_position, entry_time, last_exit_at, _trigger = _apply_transition(
            in_position,
            entry_time,
            last_exit_at,
            decision,
            bar_dt,
            cooldown_days,
            exit_cooldown_days,
        )
    return in_position, entry_time, last_exit_at


class ClosedBarCutoff:
    """Exclusive upper bound on the bar times the live loop decides on: bars of the last closed
    session S once 369 would evaluate S (its data-stage run done), else only bars before S."""

    def __init__(self, marketdata, runs, settings, *, now=lambda: datetime.now(UTC)):
        self._marketdata = marketdata
        self._runs = runs
        self._settings = settings
        self._now = now
        self._keep_before: datetime | None = None

    async def current(self) -> datetime | None:
        # lazy: data_stage_ensure -> app.jobs -> evaluation_parity imports this module
        from app.engine.data_stage_ensure import ASK_TIMEOUT_S, _ts

        try:
            resp = await self._marketdata.GetLastClosedSession(
                marketdata_pb2.GetLastClosedSessionRequest(as_of=_ts(self._now())),
                metadata=[*SYSTEM_READ_META, ("x-trace-id", uuid.uuid4().hex)],
                timeout=ASK_TIMEOUT_S,
            )
            session = date.fromisoformat(resp.session_date)
            closed_at = resp.closed_at.ToDatetime(tzinfo=UTC)
            day_start = resp.day_start.ToDatetime(tzinfo=UTC)
            day_end = resp.day_end.ToDatetime(tzinfo=UTC)
            if self._settings.data_stage_enabled():
                run = await self._runs.read(session)
                admitted = run is not None and run["done_at"] is not None
            else:
                delay = timedelta(minutes=self._settings.data_stage_delay_minutes())
                admitted = self._now() >= closed_at + delay
        except Exception as e:  # noqa: BLE001 — the last good cutoff is the fallback
            log.warning(
                "live_loop: calendar ask failed (%s: %s) — reusing last cutoff", type(e).__name__, e
            )
            telemetry.record_live_loop_drain_failure("calendar")
            return self._keep_before
        self._keep_before = day_end + timedelta(seconds=1) if admitted else day_start
        return self._keep_before


def _trim(bars, cutoff):
    if cutoff is None:
        return bars
    return [b for b in bars if b.time.ToDatetime(tzinfo=UTC) < cutoff]


class LiveEvaluationLoop:
    def __init__(
        self,
        config_watcher,
        db_pool,
        marketdata_stub,
        ingest_stub,
        notify_stub,
        ledger_stub,
        evaluator,
        cooldowns_repo=None,
        portfolio_stub=None,
        *,
        cutoff,
    ):
        self._cfg = config_watcher
        self._db = db_pool
        self._marketdata = marketdata_stub
        self._ingest = ingest_stub
        self._notify = notify_stub
        self._ledger = ledger_stub
        # Owner watchlist/held source for universe resolution; None in no-portfolio tests.
        self._portfolio = portfolio_stub
        # Fair-share rotation cursor: last (created_at, strategy_id, symbol) processed, so the next
        # cycle resumes just past it. In-memory — a restart resets to None (resume at the oldest).
        self._cursor_key: tuple | None = None
        self._cutoff = cutoff
        # Once per closed session (feature 382): key -> (cutoff, definition fingerprint) of its last
        # committed evaluation. In-memory, so a restart re-evaluates once.
        self._evaluated: dict[tuple[str, str, str], tuple[datetime, str]] = {}
        self._evaluator = evaluator
        # All live-loop state is keyed by (user_id, strategy_id, symbol) so two owners registering
        # the same strategy_id never share transition/cooldown state.
        self._last_state: dict[tuple[str, str, str], bool] = {}  # (user, strat, sym) → in_position
        # Feature 215: pairs currently denied entry for unavailable fundamentals. In-memory, so a
        # restart re-alerts at most once per still-unavailable pair.
        self._fund_unavailable: set[tuple[str, str, str]] = set()
        self._last_alert_ts: dict[tuple[str, str, str], float] = {}
        # Durable re-entry cooldown: _last_exit_at parallels _last_state; the repo (None in tests)
        # persists it so the cooldown survives a restart.
        self._cooldowns_repo = cooldowns_repo
        self._last_exit_at: dict[tuple[str, str, str], datetime] = {}
        # Exit-cooldown state: _last_entry_at parallels _last_exit_at (durable). _replayed = keys
        # whose one-time-since-restart bar-replay ran; _logged_unresolved = log-once-per-key set.
        self._last_entry_at: dict[tuple[str, str, str], datetime] = {}
        # Boot-time last_entry_at snapshot: an entry on that same bar was already alerted.
        self._hydrated_entry_at: dict[tuple[str, str, str], datetime] = {}
        self._replayed: set[tuple[str, str, str]] = set()
        self._logged_unresolved: set[tuple[str, str, str]] = set()
        # Effective budget the overflow WARN already fired for; None = not over budget. In-memory,
        # so a restart re-warns once.
        self._overflow_warned_budget: int | None = None
        self._invalid_definition_warned: set[tuple[str, str]] = set()
        self._no_components_warned: set[tuple[str, str]] = set()
        self._lock = asyncio.Lock()

    async def hydrate_cooldowns(self):
        """Load persisted last-exit/last-entry timestamps at boot.

        Does NOT touch `_last_state`/`_replayed` — hydration recovers durable anchors only, never
        `in_position`. Marking a hydrated key "already replayed" here would skip replay and leave
        `in_position` at its `False` default forever — the restart gap bar-replay exists to close.
        """
        if self._cooldowns_repo is None:
            return
        for r in await self._cooldowns_repo.list_all():
            key = (r["user_id"], r["strategy_id"], r["symbol"])
            self._last_exit_at[key] = r["last_exit_at"]
            # .get tolerates an absent last_entry_at (old row / test double); absent = no anchor.
            last_entry_at = r.get("last_entry_at")
            if last_entry_at is not None:
                self._last_entry_at[key] = last_entry_at
                self._hydrated_entry_at[key] = last_entry_at

    async def run_forever(self):
        """Entry point — runs indefinitely. Call as asyncio.create_task(loop.run_forever())."""
        while True:
            interval = int_positive(self._cfg, "engine.eval_interval_seconds", 60)
            await asyncio.sleep(interval)
            if self._lock.locked():
                log.info("live_loop: previous cycle still running — skipping")
                continue
            async with self._lock:
                t0 = time.monotonic()
                try:
                    await self._run_cycle()
                    log.info("live_loop: cycle complete")
                except Exception as e:  # never let one bad cycle kill the loop
                    log.error("live_loop: cycle error: %s", e, exc_info=True)
                finally:
                    telemetry.record_live_loop_cycle_duration(time.monotonic() - t0)

    async def _run_cycle(self):
        """One evaluation pass (feature 132 — fair-share rotation over owner-scoped universes).

        Each live strategy's evaluation universe is resolved by ``resolve_universe`` from the
        owner's watchlist + held positions + (iff ``signal_eligible``) the owner's own + `system`
        active signals, minus the strategy's deny list. All (strategy, symbol) pairs across every
        live strategy are flattened, globally ordered by ``(created_at, strategy_id, symbol)``, and
        a rotating cursor evaluates at most ``max_strategies_per_cycle`` of them per cycle — so a
        large fleet is covered fairly across cycles instead of the first N always winning.
        """
        keep_before = await self._cutoff.current()
        if keep_before is None:
            log.warning("live_loop: no closed-session cutoff yet — skipping cycle")
            return
        max_pairs = int_positive(self._cfg, "engine.max_strategies_per_cycle", 50)
        throttle = self._cfg.get_int("engine.alert_throttle_seconds", default=300)
        # Fundamentals-universe force-run: blend_id names the governed strategy; blend_enabled is
        # the operator kill-switch (get_bool honors an explicit false via HasField).
        blend_id = blend_strategy_id(self._cfg)
        blend_enabled = self._cfg.get_bool("engine.fundamentals_blend_enabled", True)
        rows = await StrategiesRepository(self._db).list_live_enabled()
        # The override activates only when the kill-switch is on AND that strategy is live now.
        blend_active = blend_enabled and any(
            dict(row).get("strategy_id") == blend_id for row in rows
        )
        # `system` signals once per cycle; each owner's own signals once per owner, drained only
        # for a signal_eligible strategy (the only consumer). Joined per-strategy iff eligible.
        system_signals = await self._drain_system_signals()
        own_cache: dict[str, set] = {}
        # Resolve the fundamentals universe exactly ONCE, only when the blend strategy is live —
        # when not blend_active, no QuerySignals/GetFundamentalsMulti call is issued (pacing).
        fundamentals_universe = (
            await self._resolve_fundamentals_universe() if blend_active else set()
        )
        # Per-owner watchlist/held sets, memoized within this cycle so N strategies of one owner
        # cost one ListPositions + one ListWatchlists, not N of each.
        held_cache: dict[str, set] = {}
        watch_cache: dict[str, set] = {}
        failed_owners: set[str] = set()
        # records: (created_at, strategy_id, symbol, definition, deny_entry) — extra per-pair state
        # rides the sortable key so no (strategy_id, symbol) collision across owners loses it.
        records: list[tuple] = []
        unreadable = 0
        for row in rows:
            d = dict(row)
            row_key = (d.get("user_id"), d.get("strategy_id"))
            try:
                definition = _row_to_strategy_definition(d)
                _validate_definition(definition)
            except json_format.ParseError as e:
                log.warning(
                    "live_loop: strategy %s/%s skipped — unreadable definition: %s", *row_key, e
                )
                telemetry.record_live_loop_pair("unreadable")
                unreadable += 1
                continue
            except ValueError as e:
                if row_key not in self._invalid_definition_warned:
                    self._invalid_definition_warned.add(row_key)
                    log.warning(
                        "live_loop: strategy %s/%s skipped — unreadable definition: %s",
                        *row_key,
                        e,
                    )
                telemetry.record_live_loop_pair("unreadable")
                unreadable += 1
                continue
            owner = definition.user_id
            if owner in failed_owners:
                continue
            try:
                if owner not in held_cache:
                    held_cache[owner] = await self._drain_held(owner)
                    watch_cache[owner] = await self._drain_watchlist(owner)
                signal_symbols = system_signals
                if definition.signal_eligible and definition.strategy_id != blend_id:
                    if owner not in own_cache:
                        own_cache[owner] = await self._drain_owner_signals(owner)
                    signal_symbols = own_cache[owner] | system_signals
            except _PositionsPageError as e:
                log.warning(
                    "live_loop: strategy %s owner %s skipped — held drain failed: %s",
                    definition.strategy_id,
                    owner,
                    e,
                )
                failed_owners.add(owner)
                continue
            except ValueError as e:
                log.warning("live_loop: strategy %s skipped — %s", definition.strategy_id, e)
                continue
            if not definition.components and row_key not in self._no_components_warned:
                self._no_components_warned.add(row_key)
                log.warning(
                    "live_loop: strategy %s/%s has no components — it can never enter", *row_key
                )
            created_at = d.get("created_at")
            if definition.strategy_id == blend_id:
                # Blend strategy — fundamentals-only execution (FR-1, FR-4).
                if not blend_active or not fundamentals_universe:
                    continue  # skip entirely — never evaluate off the fundamentals universe
                resolved = resolve_universe(
                    definition,
                    watch_cache[owner],
                    held_cache[owner],
                    signal_symbols,
                    blend_id=blend_id,
                    fundamentals_universe=fundamentals_universe,
                )
            else:
                # Every other strategy uses ordinary owner-scoped resolution.
                resolved = resolve_universe(
                    definition, watch_cache[owner], held_cache[owner], signal_symbols
                )
            universe = resolved.universe
            deny_entry = resolved.deny_entry
            fingerprint = _definition_fingerprint(d.get("definition_json"))
            for symbol in sorted(universe):
                records.append(
                    (
                        created_at,
                        definition.strategy_id,
                        symbol,
                        definition,
                        symbol in deny_entry,
                        fingerprint,
                    )
                )
        if not records:
            self._overflow_warned_budget = None
            return  # zero-guard: nothing live → leave the rotation cursor untouched
        records.sort(key=lambda r: (r[0], r[1], r[2]))
        pairs = [(r[0], r[1], r[2]) for r in records]
        n = min(max_pairs, len(pairs))
        if n == 0:
            return  # max_pairs misconfigured to 0 → skip without touching the cursor
        start = bisect_right(pairs, self._cursor_key) if self._cursor_key is not None else 0
        if start >= len(pairs):
            start = 0  # cursor past the end (fleet shrank) → resume at the oldest
        if len(pairs) > max_pairs:
            # A fleet larger than the per-cycle budget rotates across cycles, not silently dropped.
            if self._overflow_warned_budget != max_pairs:
                self._overflow_warned_budget = max_pairs
                log.warning(
                    "live_loop: %d live (strategy,symbol) pairs across %d strategies exceed "
                    "max_strategies_per_cycle=%d — evaluating %d this cycle (window %d..%d of "
                    "%d%s, resuming after %s), rotating the rest; full rotation takes ~%d cycles",
                    len(pairs),
                    len({(r[3].user_id, r[1]) for r in records}),
                    max_pairs,
                    n,
                    start,
                    (start + n - 1) % len(pairs),
                    len(pairs),
                    ", wrapping" if start + n > len(pairs) else "",
                    _pair_label(self._cursor_key),
                    -(-len(pairs) // n),
                )
            _TRUNCATION_COUNTER.add(len(pairs) - max_pairs)
        else:
            self._overflow_warned_budget = None
        last_idx = None
        dataless: list = []
        errors = 0
        timeouts = 0
        unchanged = 0
        consecutive_timeouts = 0
        attempted = 0
        t0 = time.monotonic()
        for i in range(n):
            idx = (start + i) % len(pairs)
            _ca, strategy_id, symbol, definition, deny_entry, fingerprint = records[idx]
            last_idx = idx
            attempted += 1
            try:  # per-pair isolation
                outcome = await self._eval_pair(
                    definition,
                    symbol,
                    throttle,
                    deny_entry=deny_entry,
                    cutoff=keep_before,
                    fingerprint=fingerprint,
                )
            except Exception as e:
                errors += 1
                consecutive_timeouts = 0
                telemetry.record_live_loop_pair("error")
                log.warning("live_loop: (%s,%s) error: %s — continuing", strategy_id, symbol, e)
                continue
            if outcome == _EVAL_TIMEOUT:
                timeouts += 1
                consecutive_timeouts += 1
                telemetry.record_live_loop_pair("timeout")
                if consecutive_timeouts >= _MAX_CONSECUTIVE_TIMEOUTS:
                    log.warning(
                        "live_loop: %d consecutive pair timeouts — ending cycle early",
                        consecutive_timeouts,
                    )
                    break
                continue
            if outcome == _EVAL_UNCHANGED:
                unchanged += 1
                continue
            consecutive_timeouts = 0
            if outcome == _EVAL_NO_BARS:
                dataless.append((strategy_id, symbol))
                telemetry.record_live_loop_pair("no_bars")
            else:
                telemetry.record_live_loop_pair("ok")
        self._cursor_key = pairs[last_idx]
        log.info(
            "live_loop: evaluated %d/%d pairs in %.1fs (errors=%d, no_bars=%d, timeouts=%d, "
            "unchanged=%d, unreadable=%d); cursor now at %s",
            attempted,
            len(pairs),
            time.monotonic() - t0,
            errors,
            len(dataless),
            timeouts,
            unchanged,
            unreadable,
            _pair_label(self._cursor_key),
        )
        if dataless:
            # One summarized WARN per cycle with a bounded sample (a per-pair WARN would flood a
            # large fleet); data gaps otherwise surface only in RPC response fields.
            log.warning(
                "live_loop: %d/%d evaluated (strategy,symbol) pairs had no 1d bars this "
                "cycle; sample=%s",
                len(dataless),
                n,
                dataless[:10],
            )

    async def _drain_system_signals(self) -> set:
        """Active `system`-owned signal symbols (normalized), once per cycle."""
        return await self._drain_signals_with(SYSTEM_READ_META, ingest_pb2.SIGNAL_SCOPE_SYSTEM)

    async def _drain_owner_signals(self, owner: str) -> set:
        """Active signal symbols (normalized) the owner ingested themselves."""
        return await self._drain_signals_with(owner_metadata(owner), ingest_pb2.SIGNAL_SCOPE_OWN)

    async def _drain_signals_with(self, meta, scope) -> set:
        """Active-signal symbols (normalized) for one identity/scope. Best-effort — an ingest
        failure yields the partial set so signal-eligible strategies simply see fewer signals."""
        if self._ingest is None:
            return set()
        try:
            return await drain_signals(self._ingest, meta, scope)
        except UniverseReadError as err:
            if err.reason == "rpc":
                log.warning("live_loop: QuerySignals failed: %s", err.__cause__)
                telemetry.record_live_loop_drain_failure("signals")
            return err.partial

    async def _resolve_fundamentals_universe(self) -> set:
        """feature 168 — resolve the blend force-run's fundamentals universe once per cycle. Thin
        wrapper over the shared ``resolve_fundamentals_universe`` so the loop, the opportunity
        queue, and the entry-backfill resolve the identical set (feature-168 single-seam)."""
        return await resolve_fundamentals_universe(self._ingest, self._marketdata, self._cfg)

    async def _drain_held(self, owner: str) -> set:
        """Owner's held symbols (normalized). Synthetic ``x-user-id`` metadata scopes ownership
        server-side (C-03; mirrors feature 133 / fundsignal_loop). A failed drain is counted
        and raises ``_PositionsPageError``."""
        if self._portfolio is None:
            return set()
        meta = owner_metadata(owner)
        try:
            rows = await _drain_positions_paged(self._portfolio, owner, meta)
        except _PositionsPageError:
            telemetry.record_live_loop_drain_failure("held")
            raise
        return {_normalize_symbol(p.symbol) for p in rows}

    async def _drain_watchlist(self, owner: str) -> set:
        """Owner's watchlisted symbols (normalized) across all their watchlists. Reads the
        feature-097 ``bindings`` (symbol per binding), falling back to the deprecated flat
        ``symbols`` mirror for legacy rows. Synthetic ``x-user-id`` metadata (C-03). Best-effort."""
        if self._portfolio is None:
            return set()
        try:
            return await drain_watchlist(self._portfolio, owner_metadata(owner))
        except UniverseReadError as err:
            if err.reason == "rpc":
                log.warning("live_loop: ListWatchlists(%s) failed: %s", owner, err.__cause__)
                telemetry.record_live_loop_drain_failure("watchlist")
            return err.partial

    def _recent_range(self) -> common_pb2.TimeRange:
        end = Timestamp()
        end.GetCurrentTime()
        start = Timestamp()
        start.FromDatetime(datetime.now(UTC) - timedelta(days=_LOOKBACK_DAYS))
        return common_pb2.TimeRange(start=start, end=end)

    async def _load_benchmark_bars(self, definition, cutoff=None):
        """Feature 152 — preload bars for each distinct ``source_symbol`` a component
        references, over the live window widened by that benchmark's own warmup (builtins via
        ``builtin_lookback_bars``, custom formulas via the declared ``warmup_period``), so a
        benchmark gate is actually warm on the live path (not the bare ``_LOOKBACK_DAYS``
        window, which would silently never-warm a long-lookback gate → always-hold, P-03).

        Degrades safely: a benchmark whose fetch fails or returns nothing is simply omitted
        from the map, so the evaluator reads it as a gap (hold) rather than crashing the loop.
        Returns ``{source_symbol: [bars]}`` or ``None`` when no component sets a
        ``source_symbol``."""
        source_symbols = sorted({c.source_symbol for c in definition.components if c.source_symbol})
        if not source_symbols:
            return None
        evaluator = self._evaluator.for_owner(definition.user_id)
        out: dict = {}
        for sym in source_symbols:
            sliced = analysis_pb2.StrategyDefinition()
            sliced.CopyFrom(definition)
            del sliced.components[:]
            sliced.components.extend(c for c in definition.components if c.source_symbol == sym)
            formula_cache = await evaluator.declared_formula_warmups(sliced)
            required_prefix = warmup.required_prefix_bars(sliced, formula_cache)
            extra_days = warmup.prefix_calendar_days(required_prefix) if required_prefix else 0
            rng = self._recent_range()
            rng.start.FromDatetime(datetime.now(UTC) - timedelta(days=_LOOKBACK_DAYS + extra_days))
            try:
                resp = await self._marketdata.GetBars(
                    marketdata_pb2.GetBarsRequest(
                        symbol=sym,
                        timeframe="1d",
                        timeframe_enum=common_pb2.Timeframe.TIMEFRAME_1DAY,
                        range=rng,
                    ),
                    timeout=_LIVE_MD_TIMEOUT_S,
                )
                bench_bars = _trim(list(resp.bars), cutoff)
            except Exception as e:  # noqa: BLE001 — a benchmark fetch must never crash the loop
                log.warning("live_loop: benchmark GetBars(%s) failed: %s", sym, e)
                bench_bars = []
            if bench_bars:
                out[sym] = bench_bars
        return out or None

    async def _load_fundamentals(self, definition, symbol, failures=None):
        """Feature 198 — preload the evaluated symbol's point-in-time fundamentals for the live
        path, mirroring the servicer backtest preload for backtest/live parity. Returns ``None``
        when the definition references no fundamental operand (the common case), else the full
        filing history (the evaluator applies the per-bar ``filed_date < bar_date`` T+1 gate — the
        sole no-look-ahead authority, so the window is deliberately unclipped). A fetch failure
        degrades to ``[]`` (every fundamental leaf reads hold), never crashing the loop.

        Honors the ``analysis.backtest.fundamentals.enabled`` kill-switch (default OFF) so the live
        path stays in parity with the servicer chokepoint — disabled ⇒ ``None`` (operand → hold)."""
        if not _definition_has_fundamental(definition):
            return None
        if not self._cfg.get_bool("backtest.fundamentals.enabled", False):
            return None
        try:
            return await _fetch_historical_fundamentals_paged(self._marketdata, symbol, ())
        except Exception as e:  # noqa: BLE001 — a fundamentals fetch must never crash the loop
            log.warning("live_loop: GetHistoricalFundamentals(%s) failed: %s", symbol, e)
            _record_pit_failure(failures, symbol, e)
            return []

    async def _load_fundamentals_snapshot(
        self, definition, symbol, formula_fund_map, failures=None
    ):
        """Feature 200 — snapshot fundamentals for a fundamentals-only formula on the LIVE surface:
        the current ``GetFundamentals`` row lowered into a one-element ``[FundamentalPeriod]``
        with a ``filed_date`` sentinel strictly before every bar, so the evaluator broadcasts it as
        one degenerate epoch (one code shape, PIT + snapshot — servicer parity). A SEPARATE
        channel from the 198 PIT ``_load_fundamentals`` above (C-16 PRESERVE). ``None`` when a
        definition has no fundamentals-formula operand or the kill-switch is off; degrades to ``[]``
        (formula holds) on any fetch error — never crashes the loop."""
        if not _definition_wants_fundamentals_formula(definition, formula_fund_map):
            return None
        if not self._cfg.get_bool("backtest.fundamentals.enabled", False):
            return None
        try:
            resp = await self._marketdata.GetFundamentals(
                marketdata_pb2.GetFundamentalsRequest(symbol=symbol), timeout=_LIVE_MD_TIMEOUT_S
            )
        except Exception as e:  # noqa: BLE001 — a fundamentals fetch must never crash the loop
            log.warning("live_loop: GetFundamentals(%s) snapshot failed: %s", symbol, e)
            _record_snapshot_failure(failures, symbol, e)
            return []
        return _snapshot_periods(resp)

    async def _eval_pair(
        self, definition, symbol, throttle, deny_entry=False, *, cutoff=None, fingerprint=None
    ):
        key = (definition.user_id, definition.strategy_id, symbol)
        memo = (cutoff, fingerprint) if cutoff is not None and fingerprint is not None else None
        if (
            memo is not None
            and self._evaluated.get(key) == memo
            and key not in self._fund_unavailable
        ):
            return _EVAL_UNCHANGED
        try:
            computed = await asyncio.wait_for(
                self._compute_pair(definition, symbol, deny_entry, cutoff),
                _PAIR_COMPUTE_DEADLINE_S,
            )
        except Exception as e:
            if not _is_pair_timeout(e):
                raise
            log.warning(
                "live_loop: (%s,%s) abandoned — compute did not finish (%s: %s)",
                definition.strategy_id,
                symbol,
                type(e).__name__,
                e,
            )
            return _EVAL_TIMEOUT
        if computed == _EVAL_NO_BARS:
            return _EVAL_NO_BARS
        bars, decisions, avail, deny_entry, definition = computed
        await self._apply_pair(definition, symbol, throttle, bars, decisions, avail, deny_entry)
        if memo is not None and key not in self._fund_unavailable:
            self._evaluated[key] = memo

    async def _compute_pair(self, definition, symbol, deny_entry, cutoff=None):
        """Pure half: reads and evaluation only — no state write, no side-effecting RPC."""
        bars_resp = await self._marketdata.GetBars(
            marketdata_pb2.GetBarsRequest(
                symbol=symbol,
                timeframe="1d",
                timeframe_enum=common_pb2.Timeframe.TIMEFRAME_1DAY,
                range=self._recent_range(),
            ),
            timeout=_LIVE_MD_TIMEOUT_S,
        )
        bars = _trim(list(bars_resp.bars), cutoff)
        if not bars:
            # Report the gap to _run_cycle for a summarized per-cycle WARN; a data-less live
            # evaluation was otherwise silent (gaps live only in RPC response fields).
            return _EVAL_NO_BARS

        # Preload benchmark (source_symbol) bars for backtest/live parity; the call shape is
        # unchanged when no component sets a source_symbol (the common case).
        benchmark_bars = await self._load_benchmark_bars(definition, cutoff)
        # Preload point-in-time fundamentals (feature 198) for backtest/live parity — None unless a
        # COMPONENT_KIND_FUNDAMENTAL operand is present; the evaluator applies the per-bar T+1 gate.
        failures: dict = {}
        fundamentals = await self._load_fundamentals(definition, symbol, failures=failures)
        # Feature 200 — fundamentals-only formula routing map + snapshot on a SEPARATE channel from
        # the 198 PIT `fundamentals` above (C-16 PRESERVE); both None in the common case.
        evaluator = self._evaluator.for_owner(definition.user_id)
        formula_fund_map = await evaluator.declared_formula_fundamentals(
            definition, failures=failures
        )
        fund_snap = await self._load_fundamentals_snapshot(
            definition, symbol, formula_fund_map, failures=failures
        )
        # Feature 215 (FR-4): deny entry (exits still fire) while fundamentals are unavailable.
        avail = assess(
            definition,
            formula_fund_map,
            [_bar_date(b) for b in bars],
            symbol=symbol,
            pit=fundamentals,
            snap=fund_snap,
            failures=failures,
            gate_enabled=self._cfg.get_bool("backtest.fundamentals.enabled", False),
        )
        if avail is Availability.UNAVAILABLE:
            deny_entry = True
        if sector_params.has_overrides(definition):  # feature 217: current-sector params
            sector, _ = await sector_params.fetch_current_sector(self._marketdata, symbol)
            definition = sector_params.apply_sector(definition, sector)
        decisions = await evaluator.evaluate(
            definition, bars, None, benchmark_bars, fundamentals, formula_fund_map, fund_snap
        )
        return bars, decisions, avail, deny_entry, definition

    async def _apply_pair(self, definition, symbol, throttle, bars, decisions, avail, deny_entry):
        key = (definition.user_id, definition.strategy_id, symbol)
        # Feature 215: WARN + alert only on entering the unavailable state; UNKNOWN/DISABLED/
        # NOT_ASSESSED change nothing. Runs even when there are no decisions.
        if avail is Availability.UNAVAILABLE:
            if key not in self._fund_unavailable:
                self._fund_unavailable.add(key)
                log.warning(
                    "live_loop: (%s,%s) entry denied — NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE "
                    "(fundamentals unavailable)",
                    definition.strategy_id,
                    symbol,
                )
                try:
                    await self._emit_fundamentals_unavailable_alert(definition, symbol)
                except Exception as e:  # noqa: BLE001 — an alert failure never re-alerts or crashes
                    log.warning("live_loop: fundamentals-unavailable alert failed: %s", e)
        elif avail in (Availability.AVAILABLE, Availability.NOT_REQUIRED):
            self._fund_unavailable.discard(key)
        if not decisions:
            return

        latest = decisions[-1]

        # Cooldown inputs use bar time (bars[-1]) — the SAME time-source the backtest gate feeds
        # the shared helper, so both call sites stay in parity.
        current_bar_dt = bars[-1].time.ToDatetime(tzinfo=UTC)
        # A configured 0 is a legitimate exit-cooldown default (no minimum hold).
        cooldown_days, exit_cooldown_days = resolve_cooldown_days(
            definition,
            default_cooldown_days(self._cfg),
            self._cfg.get_int_present("strategy.default_exit_cooldown_days", 0),
        )

        # Replay-then-read, never read-then-replay: a key first reached since restart is fully
        # resolved from historical bars BEFORE _last_state is read below. Runs at most once per key.
        if key not in self._replayed:
            replayed_in_pos, replayed_entry, replayed_exit = _replay_state(
                bars[:-1],
                decisions[:-1],
                cooldown_days,
                exit_cooldown_days,
                initial_entry_time=self._last_entry_at.get(key),
                initial_last_exit_at=self._last_exit_at.get(key),
            )
            self._last_state[key] = replayed_in_pos
            self._last_entry_at[key] = replayed_entry
            self._last_exit_at[key] = replayed_exit
            self._replayed.add(key)

        in_position = self._last_state.get(key, False)
        new_in_position, new_entry_time, new_last_exit_at, trigger = _apply_transition(
            in_position,
            self._last_entry_at.get(key),
            self._last_exit_at.get(key),
            latest,
            current_bar_dt,
            cooldown_days,
            exit_cooldown_days,
            deny_entry=deny_entry,
        )

        if trigger is None:
            # A known-open pair whose entry anchor is unresolved is silently included in this
            # no-transition case — surface it once per key (not every cycle). Pinned by tests.
            if (
                in_position
                and self._last_entry_at.get(key) is None
                and key not in self._logged_unresolved
            ):
                self._logged_unresolved.add(key)
                log.warning(
                    "live_loop: (%s,%s) in position with unresolved entry time — exit-cooldown "
                    "gate is skipping this pair until app.engine.entry_backfill resolves it "
                    "(feature 116)",
                    key[0],
                    key[1],
                )
            return  # steady state or a gated transition attempt — no alert, no state write

        if trigger == "entry" and self._hydrated_entry_at.get(key) == current_bar_dt:
            self._last_state[key] = True
            self._last_entry_at[key] = new_entry_time
            return  # alerted before the restart

        new_state = new_in_position
        if trigger == "exit":
            # Start the cooldown clock on the exit fact, BEFORE the alert-throttle check below —
            # the throttle governs alert cadence, not the exit fact.
            self._last_exit_at[key] = new_last_exit_at
            await self._write_cooldown(key, new_last_exit_at)
        else:  # "entry"
            self._last_entry_at[key] = new_entry_time
            await self._write_entry_cooldown(key, new_entry_time)

        # Alert throttle: suppress repeats within alert_throttle_seconds.
        now = time.monotonic()
        last_alert = self._last_alert_ts.get(key)
        # monotonic() counts from boot: a 0.0 default would throttle every first alert near boot.
        if last_alert is not None and now - last_alert < throttle:
            self._last_state[key] = new_state  # still record the transition
            telemetry.record_live_loop_trigger(trigger, "throttled")
            return

        try:
            await self._emit_alert(definition, symbol, trigger, latest)
        except Exception:
            telemetry.record_live_loop_trigger(trigger, "alert_failed")
            raise
        telemetry.record_live_loop_trigger(trigger, "alerted")
        await self._emit_ledger(definition, symbol, trigger)
        self._last_alert_ts[key] = now
        self._last_state[key] = new_state

    async def _emit_alert(self, definition, symbol, trigger, decision):
        ctx = Struct()
        ctx.update(
            {
                "strategy_id": definition.strategy_id,
                "symbol": symbol,
                "trigger_type": trigger,
                "conviction": float(decision.conviction),
            }
        )
        await self._notify.EmitAlert(
            notify_pb2.EmitAlertRequest(
                severity=notify_pb2.ALERT_SEVERITY_WARNING,
                category="strategy",
                title=f"Strategy {definition.strategy_id} {trigger} on {symbol}",
                body=f"{definition.display_name or definition.strategy_id} "
                f"triggered {trigger} for {symbol}",
                source_service="xstockstrat-analysis",
                tags=[f"strategy_id:{definition.strategy_id}"],
                context=ctx,
                target_user_id=definition.user_id,
            ),
            timeout=_LIVE_EMIT_TIMEOUT_S,
        )

    async def _emit_fundamentals_unavailable_alert(self, definition, symbol):
        ctx = Struct()
        ctx.update({"strategy_id": definition.strategy_id, "symbol": symbol})
        await self._notify.EmitAlert(
            notify_pb2.EmitAlertRequest(
                severity=notify_pb2.ALERT_SEVERITY_WARNING,
                category="strategy",
                title=f"Strategy {definition.strategy_id}: fundamentals unavailable for {symbol}",
                body=f"{definition.display_name or definition.strategy_id} requires fundamentals "
                f"and {symbol} has none usable — entry denied (exits still evaluate)",
                source_service="xstockstrat-analysis",
                tags=[f"strategy_id:{definition.strategy_id}"],
                context=ctx,
                target_user_id=definition.user_id,
            ),
            timeout=_LIVE_EMIT_TIMEOUT_S,
        )

    async def _emit_ledger(self, definition, symbol, trigger):
        from gen.ledger.v1 import ledger_pb2

        payload = Struct()
        payload.update(
            {"strategy_id": definition.strategy_id, "symbol": symbol, "trigger_type": trigger}
        )
        try:
            await self._ledger.AppendEvent(
                ledger_pb2.AppendEventRequest(
                    event_type="analysis.strategy.triggered",
                    source_service="xstockstrat-analysis",
                    stream_key=f"strategy:{definition.strategy_id}",
                    payload=payload,
                ),
                timeout=_LIVE_EMIT_TIMEOUT_S,
            )
        except Exception as e:
            log.warning("live_loop: ledger emit failed: %s", e)

    async def _write_cooldown(self, key, ts):
        """Best-effort durable upsert of a pair's last-exit timestamp (feature 069, FR-8).

        Mirrors _emit_ledger's isolation: a DB failure is swallowed here so it can never propagate
        out of _eval_pair and never prevents the in-memory state transition from completing (which
        would otherwise wedge the pair "in position" until the DB recovered).
        """
        if self._cooldowns_repo is None:
            return
        try:
            await self._cooldowns_repo.upsert_exit(
                key[0], key[1], key[2], ts, budget_s=_COOLDOWN_WRITE_BUDGET_S
            )
        except Exception as e:
            log.warning("live_loop: cooldown write failed: %s", e)

    async def _write_entry_cooldown(self, key, ts):
        """Best-effort durable upsert of a pair's last-entry timestamp (feature 116, FR-8).

        Mirrors _write_cooldown's isolation exactly, targeting upsert_entry instead.
        """
        if self._cooldowns_repo is None:
            return
        try:
            await self._cooldowns_repo.upsert_entry(
                key[0], key[1], key[2], ts, budget_s=_COOLDOWN_WRITE_BUDGET_S
            )
        except Exception as e:
            log.warning("live_loop: entry cooldown write failed: %s", e)
