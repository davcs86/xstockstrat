"""The daily symbol data stage (feature 368): the universe, shard and data job handlers."""

import asyncio
import logging
import math
import re
import time
import uuid
import zlib
from dataclasses import dataclass
from datetime import UTC, date, datetime, timedelta
from datetime import time as dtime

import grpc
from gen.common.v1 import common_pb2
from gen.ingest.v1 import ingest_pb2
from gen.marketdata.v1 import marketdata_pb2
from google.protobuf import json_format
from google.protobuf.timestamp_pb2 import Timestamp

from app import telemetry
from app.engine.fundsignal_loop import fundsignal_source_slug
from app.engine.job_graph import Child, Lane, PermanentJobError, Succeeded, WaitOn
from app.engine.universe_reads import (
    UniverseReadError,
    drain_signal_snapshot,
    drain_watchlist_bindings,
)
from app.handlers.servicer import (
    _drain_positions_paged,
    _normalize_symbol,
    _PositionsPageError,
    _row_to_strategy_definition,
    _rpc_code,
)
from app.identity import SYSTEM_IDENTITY, SYSTEM_READ_META, is_real_owner, owner_metadata
from app.repositories.strategies import _to_dict

log = logging.getLogger(__name__)

UNIVERSE_KIND = "data_stage.universe"
SHARD_KIND = "data_stage.shard"
SYMBOL_KIND = "data_stage.symbol"
FINALITY_KIND = "data_stage.finality"
GLOBAL_SUBJECT = "global"
# A snapshot list name, never an identity: it is never passed to owner_metadata.
BENCHMARK_LIST = "benchmark"

# Fixed invariants (design.md § 12), not config keys.
PASSES = 4
SHARD_SIZE = 500
SNAPSHOT_BLOCK_ROWS = 5000
READ_BUDGET_S = 300
READ_PAGE_TIMEOUT_S = 10
RETENTION_BATCH = 5000
RETENTION_SELF_STOP_S = 120
SESSION_KEEP_MIN_DAYS = 30
HOLE_KEEP_DAYS = 730
FILINGS_KEEP_DAYS = 365
WINDOW_DAYS = 730
LONG_HOLE_DAYS = 30
FETCH_ATTEMPTS_PER_PASS = 2
STALE_AFTER_DAYS = 190
FILING_DUE_DAYS = 105
FILING_RECHECK_DAYS = 7
NO_FILINGS_RECHECK_DAYS = 28
BACKFILL_TIMEOUT_S = 120
COVERAGE_TIMEOUT_S = 30
DATA_STAGE_CALLER = "analysis-data-stage"
PASS_BUDGET = "30 minutes"
FUNDAMENTALS_READ_TIMEOUT_S = 10
FUNDAMENTALS_BACKFILL_TIMEOUT_S = 120
FUNDAMENTALS_STEP_BUDGET_S = 160
FUNDAMENTALS_PAGE = 50
FINALITY_SAMPLE = 50
FINALITY_CALL_TIMEOUT_S = 30
FINALITY_BUDGET_S = 300
PRICE_REL_TOL = 1e-6
VOLUME_REL_TOL = 0.01
ADJUSTED_ABS_TOL = 0.011
ADJUSTED_REL_TOL = 1e-4

_SESSION_TABLES = (
    "symbol_coverage",
    "symbol_bar",
    "data_stage_finality",
    "data_stage_signals",
    "data_stage_bindings",
    "data_stage_universe",
    "data_stage_users",
    "data_stage_runs",
)

_EPOCH_RE = re.compile(r"(\d{4}-\d{2}-\d{2})#(\d+)")


def stage_epoch(session: date, p: int) -> str:
    return f"{session.isoformat()}#{p}"


def parse_stage_epoch(epoch: str) -> tuple[date, int]:
    m = _EPOCH_RE.fullmatch(epoch or "")
    if m is None or not 1 <= int(m.group(2)) <= PASSES:
        raise PermanentJobError(f"data stage: malformed epoch {epoch!r}")
    try:
        return date.fromisoformat(m.group(1)), int(m.group(2))
    except ValueError as e:
        raise PermanentJobError(f"data stage: malformed epoch {epoch!r}") from e


def stage_run_id(session: date, p: int) -> str:
    return f"data_stage:{session.isoformat()}#{p}"


def finality_run_id(session: date) -> str:
    return f"data_stage_finality:{session.isoformat()}"


def _benchmarks(rows) -> set:
    out: set = set()
    for row in rows:
        d = _to_dict(row)
        try:
            definition = _row_to_strategy_definition(d)
        except json_format.ParseError as e:
            log.warning(
                "data stage: unreadable strategy definition %s/%s (%s)",
                d.get("user_id"),
                d.get("strategy_id"),
                e,
            )
            continue
        out.update(_normalize_symbol(c.source_symbol) for c in definition.components)
    return out - {""}


async def _read_owner(portfolio, ingest, owner, trace, *, slug, last):
    """→ ``(held, watch_symbols, bindings, own_fold, truncated)`` for one owner; a held or watchlist
    failure raises ``_OwnerReadError``. Signals soft-truncate (feature 385, D-24): a page cap on any
    attempt, an RPC error only on the last attempt (earlier attempts raise and retry)."""
    meta = [*owner_metadata(owner), trace]
    source = "held"
    try:
        rows = await _drain_positions_paged(portfolio, owner, meta, timeout=READ_PAGE_TIMEOUT_S)
        held = {_normalize_symbol(p.symbol) for p in rows}
        source = "watchlist"
        watch, bindings = await drain_watchlist_bindings(
            portfolio, meta, timeout=READ_PAGE_TIMEOUT_S
        )
    except (_PositionsPageError, UniverseReadError) as e:
        raise _OwnerReadError(source) from e
    try:
        own, truncated = await drain_signal_snapshot(
            ingest,
            meta,
            ingest_pb2.SIGNAL_SCOPE_OWN,
            fundsignal_slug=slug,
            timeout=READ_PAGE_TIMEOUT_S,
        )
    except UniverseReadError as e:
        if not last:
            raise _OwnerReadError("signals") from e
        own, truncated = e.partial, True
    return held, watch, bindings, own, truncated


class _OwnerReadError(Exception):
    def __init__(self, source: str):
        super().__init__(source)
        self.source = source


async def _read_universe(portfolio, ingest, owners, *, last: bool, slug: str):
    """→ (per-user ``{symbol: held}``, ``{user: failed_source}``, the system fold, per-user
    bindings, per-user own folds, ``{user: signals_truncated}``). A system drain that returned
    keeps its set even when the read budget then expires; only an unfinished one is ``budget``."""
    trace = ("x-trace-id", uuid.uuid4().hex)
    snapshot: dict[str, dict[str, bool]] = {}
    failed: dict[str, str] = {}
    system: dict = {}
    bindings: dict[str, set] = {}
    folds: dict[str, dict] = {}
    truncated: dict[str, bool] = {}
    system_complete = False
    try:
        async with asyncio.timeout(READ_BUDGET_S):
            try:
                system, truncated[SYSTEM_IDENTITY] = await drain_signal_snapshot(
                    ingest,
                    [*SYSTEM_READ_META, trace],
                    ingest_pb2.SIGNAL_SCOPE_SYSTEM,
                    fundsignal_slug=slug,
                    timeout=READ_PAGE_TIMEOUT_S,
                )
            except UniverseReadError as e:
                if not last:
                    raise
                system, truncated[SYSTEM_IDENTITY] = e.partial, True
            system_complete = True
            for owner in owners:
                try:
                    held, watch, owned, own, trunc = await _read_owner(
                        portfolio, ingest, owner, trace, slug=slug, last=last
                    )
                except _OwnerReadError as e:
                    if not last:
                        raise
                    failed[owner] = e.source
                    continue
                syms = dict.fromkeys(watch | set(own), False)
                syms.update(dict.fromkeys(held, True))
                snapshot[owner] = syms
                bindings[owner] = owned
                folds[owner] = own
                truncated[owner] = trunc
    except TimeoutError:
        if not last:
            raise
        for user in (SYSTEM_IDENTITY, *owners):
            if user == SYSTEM_IDENTITY and system_complete:
                continue
            if user not in snapshot and user not in failed:
                failed[user] = "budget"
        if failed.get(SYSTEM_IDENTITY) == "budget":
            system = {}
    return snapshot, failed, system, bindings, folds, truncated


def _retention_plan(settings, session):
    """(table, date column, cutoff) per pruned table; rows strictly below the cutoff go."""
    keep = timedelta(days=max(SESSION_KEEP_MIN_DAYS, settings.retention_days()))
    plan = [(t, "session_date", session - keep) for t in _SESSION_TABLES]
    plan.append(("symbol_bar_hole", "last_session", session - timedelta(days=HOLE_KEEP_DAYS)))
    plan.append(
        ("symbol_filings_check", "next_check_on", session - timedelta(days=FILINGS_KEEP_DAYS))
    )
    return plan


async def _write_chunks(job, session, table, insert_tail, rows, columns):
    """Block-chunked delete-then-insert of one session table (delete in the first block only)."""
    chunks = [
        rows[i : i + SNAPSHOT_BLOCK_ROWS] for i in range(0, len(rows), SNAPSHOT_BLOCK_ROWS)
    ] or [[]]
    for i, chunk in enumerate(chunks):
        async with job.db(30) as conn:
            if i == 0:
                await conn.execute(f"DELETE FROM analysis.{table} WHERE session_date = $1", session)
            if chunk:
                await conn.execute(
                    f"INSERT INTO analysis.{table} {insert_tail}", session, *columns(chunk)
                )


def make_universe_handler(settings, *, portfolio, ingest, cfg, monotonic=time.monotonic):
    async def handler(job):
        started = monotonic()
        if job.wait_round > 0:
            return Succeeded()
        session, p = parse_stage_epoch(job.epoch)
        if not settings.data_stage_enabled():
            log.info("data stage disabled; session %s pass %d skipped", session, p)
            return Succeeded()
        if p == 1:
            await _retention(job, session, started)
        async with job.db(5) as conn:
            marked = await conn.fetchval(
                "SELECT EXISTS (SELECT 1 FROM analysis.data_stage_users WHERE session_date = $1)",
                session,
            )
        if not marked:
            await _snapshot(job, session)
        async with job.db(5) as conn:
            n = await conn.fetchval(
                "SELECT count(DISTINCT symbol) FROM analysis.data_stage_universe "
                "WHERE session_date = $1",
                session,
            )
        if n == 0:
            return Succeeded()
        return WaitOn(
            tuple(Child(SHARD_KIND, str(k), job.epoch) for k in range(math.ceil(n / SHARD_SIZE)))
        )

    async def _retention(job, session, started):
        for table, column, cutoff in _retention_plan(settings, session):
            full = True
            while full:
                async with job.db(30) as conn:
                    deleted = await conn.fetchval(
                        f"WITH gone AS (DELETE FROM analysis.{table} WHERE ctid IN ("
                        f"SELECT ctid FROM analysis.{table} WHERE {column} < $1 LIMIT $2) "
                        "RETURNING 1) SELECT count(*) FROM gone",
                        cutoff,
                        RETENTION_BATCH,
                    )
                full = deleted == RETENTION_BATCH
                if monotonic() - started >= RETENTION_SELF_STOP_S:
                    return

    async def _snapshot(job, session):
        async with job.db(5) as conn:
            owner_rows = await conn.fetch("SELECT DISTINCT user_id FROM analysis.strategies")
            strategy_rows = await conn.fetch(
                "SELECT * FROM analysis.strategies WHERE active AND user_id <> $1",
                SYSTEM_IDENTITY,
            )
        owners = sorted(r["user_id"] for r in owner_rows if is_real_owner(r["user_id"]))
        benchmarks = _benchmarks(strategy_rows)
        last = job.attempts >= settings.max_attempts()
        slug = fundsignal_source_slug(cfg)
        snapshot, failed, system, bindings, folds, truncated = await _read_universe(
            portfolio, ingest, owners, last=last, slug=slug
        )

        rows = [(u, s, h) for u, syms in snapshot.items() for s, h in sorted(syms.items())]
        rows += [(SYSTEM_IDENTITY, s, False) for s in sorted(system)]
        rows += [(BENCHMARK_LIST, s, False) for s in sorted(benchmarks)]
        signals = [(u, s, b) for u in snapshot for s, b in sorted(folds[u].items())]
        signals += [(SYSTEM_IDENTITY, s, b) for s, b in sorted(system.items())]
        bound = [(u, s, sid) for u in snapshot for s, sid in sorted(bindings[u])]
        users = [(u, True, None, len(syms), truncated[u]) for u, syms in snapshot.items()]
        users += [(u, False, src, 0, False) for u, src in failed.items()]
        if SYSTEM_IDENTITY not in failed:
            users.append(
                (SYSTEM_IDENTITY, True, None, len(system), truncated.get(SYSTEM_IDENTITY, False))
            )

        # The users insert below is the commit point (`marked`): every other table is written
        # first, so a crash leaves the session unmarked and the retry rewrites them (385 N3).
        await _write_chunks(
            job,
            session,
            "data_stage_universe",
            "(session_date, user_id, symbol, held) "
            "SELECT $1, * FROM unnest($2::text[], $3::text[], $4::boolean[])",
            rows,
            lambda c: ([r[0] for r in c], [r[1] for r in c], [r[2] for r in c]),
        )
        await _write_chunks(
            job,
            session,
            "data_stage_signals",
            "(session_date, user_id, symbol, best_conviction, best_direction, best_headline, "
            "fundsignal) SELECT $1, * FROM unnest($2::text[], $3::text[], "
            "$4::double precision[], $5::text[], $6::text[], $7::boolean[])",
            signals,
            lambda c: (
                [r[0] for r in c],
                [r[1] for r in c],
                [r[2].conviction for r in c],
                [r[2].direction for r in c],
                [r[2].headline for r in c],
                [r[2].fundsignal for r in c],
            ),
        )
        await _write_chunks(
            job,
            session,
            "data_stage_bindings",
            "(session_date, user_id, symbol, strategy_id) "
            "SELECT $1, * FROM unnest($2::text[], $3::text[], $4::text[])",
            bound,
            lambda c: ([r[0] for r in c], [r[1] for r in c], [r[2] for r in c]),
        )
        async with job.db(30) as conn:
            await conn.execute(
                "INSERT INTO analysis.data_stage_users "
                "(session_date, user_id, snapshotted, failed_source, symbol_count, "
                "signals_truncated) SELECT $1, * FROM unnest($2::text[], $3::boolean[], "
                "$4::text[], $5::integer[], $6::boolean[])",
                session,
                [u[0] for u in users],
                [u[1] for u in users],
                [u[2] for u in users],
                [u[3] for u in users],
                [u[4] for u in users],
            )
        for _, ok, _, _, trunc in users:
            telemetry.record_data_stage_snapshot_user("ok" if ok else "failed")
            telemetry.record_data_stage_signal_snapshot(
                ("truncated" if trunc else "ok") if ok else "failed"
            )

    return handler


def make_shard_handler():
    async def handler(job):
        if job.wait_round > 0:
            return Succeeded()
        session, _ = parse_stage_epoch(job.epoch)
        try:
            k = int(job.subject)
        except ValueError as e:
            raise PermanentJobError(f"data stage: shard subject {job.subject!r}") from e
        if k < 0:
            raise PermanentJobError(f"data stage: shard subject {job.subject!r}")
        async with job.db(5) as conn:
            rows = await conn.fetch(
                "SELECT symbol, bool_or(held) AS held FROM analysis.data_stage_universe "
                "WHERE session_date = $1 GROUP BY symbol ORDER BY symbol OFFSET $2 LIMIT $3",
                session,
                k * SHARD_SIZE,
                SHARD_SIZE,
            )
            covered = await conn.fetch(
                "SELECT symbol FROM analysis.symbol_coverage "
                "WHERE session_date = $1 AND symbol = ANY($2::text[])",
                session,
                [r["symbol"] for r in rows],
            )
        if not rows:
            log.warning("data stage: shard %d of session %s has an empty slice", k, session)
            return Succeeded()
        done = {r["symbol"] for r in covered}
        children = tuple(
            Child(SYMBOL_KIND, r["symbol"], job.epoch, Lane.HELD if r["held"] else Lane.WATCHLIST)
            for r in rows
            if r["symbol"] not in done
        )
        return WaitOn(children) if children else Succeeded()

    return handler


# The data job's rules (design.md §§ 6, 8): pure functions, no I/O.

_OUTCOME_NAMES = {
    common_pb2.BACKFILL_SYMBOL_OUTCOME_EMPTY: "empty",
    common_pb2.BACKFILL_SYMBOL_OUTCOME_SKIPPED: "skipped",
    common_pb2.BACKFILL_SYMBOL_OUTCOME_FAILED: "failed",
}


def coverage_window(session: date) -> tuple[datetime, datetime]:
    cov_end = datetime.combine(session, dtime(16), tzinfo=UTC)
    return cov_end - timedelta(days=WINDOW_DAYS), cov_end


def gap_dates(gap) -> tuple[date, date]:
    return gap.start.ToDatetime(tzinfo=UTC).date(), gap.end.ToDatetime(tzinfo=UTC).date()


def _pre_session_runs(gaps, session: date):
    last_allowed = session - timedelta(days=1)
    for gap in gaps:
        first, last = gap_dates(gap)
        last = min(last, last_allowed)
        if first <= last:
            yield first, last


def _contained(run, runs) -> bool:
    first, last = run
    return any(a <= first and last <= b for a, b in runs)


def unconfirmed_gaps(gaps, session: date, stored_runs) -> list[tuple[date, date]]:
    return [r for r in _pre_session_runs(gaps, session) if not _contained(r, stored_runs)]


def holes_to_store(gaps, history_start: date, session: date) -> list[tuple[date, date]]:
    return [
        (max(first, history_start), last)
        for first, last in _pre_session_runs(gaps, session)
        if max(first, history_start) <= last
    ]


def is_long_hole(first: date, last: date) -> bool:
    return (last - first).days + 1 > LONG_HOLE_DAYS


def symbol_outcome(response, symbol: str) -> str:
    for result in response.symbol_results:
        if result.symbol == symbol:
            return _OUTCOME_NAMES[result.outcome]
    return "written"


filings_outcome_of = symbol_outcome


def bar_verdict(final_outcome, latest_date, session, pre_session_gaps, contained_by) -> str:
    if (
        final_outcome == "written"
        and latest_date == session
        and all(_contained(g, contained_by) for g in pre_session_gaps)
    ):
        return "covered"
    return "no_vendor_data"


def captured_bar(bars, day_start: datetime, day_end: datetime):
    inside = [b for b in bars if day_start <= b.time.ToDatetime(tzinfo=UTC) <= day_end]
    return inside[0] if len(inside) == 1 else None


def filings_weekday(symbol: str) -> int:
    return zlib.crc32(symbol.encode()) % 5


def shift(d: date, w: int) -> date:
    return d + timedelta(days=(w - d.weekday()) % 7)


def fundamentals_state(newest_period_end, session: date, read_failed: bool) -> str:
    if read_failed or newest_period_end is None:
        return "unavailable"
    if newest_period_end >= session - timedelta(days=STALE_AFTER_DAYS):
        return "fresh"
    return "stale"


def first_check_on(newest_period_end, session: date, w: int) -> date:
    if newest_period_end is None:
        return shift(session, w)
    due = newest_period_end + timedelta(days=FILING_DUE_DAYS)
    return shift(session, w) if due <= session else shift(due, w)


def next_check_after_call(newest_period_end, session: date, w: int, outcome: str) -> date:
    if newest_period_end is None:
        return shift(session + timedelta(days=NO_FILINGS_RECHECK_DAYS), w)
    due = newest_period_end + timedelta(days=FILING_DUE_DAYS)
    if fundamentals_state(newest_period_end, session, False) == "fresh" and due > session:
        return shift(due, w)
    return shift(session + timedelta(days=FILING_RECHECK_DAYS), w)


class SymbolFetchFailed(RuntimeError):
    """A per-symbol ``FAILED`` outcome from ``BackfillBars`` (design.md § 6, fetch failure)."""

    def __init__(self, symbol: str, call: str):
        super().__init__(f"data stage: {call} fetch failed for {symbol}")
        self.symbol, self.call = symbol, call


@dataclass
class BarFetch:
    final_outcome: str | None = None
    history_outcome: str | None = None
    captured: object = None
    coverage: object = None
    history_start: date | None = None
    holes: list | None = None
    verdict: str | None = None


def _range(start: datetime, end: datetime):
    return common_pb2.TimeRange(start=_timestamp(start), end=_timestamp(end))


def _timestamp(dt: datetime):
    ts = Timestamp()
    ts.FromDatetime(dt)
    return ts


async def _backfill_bars(
    marketdata, meta, symbol, start, end, *, return_bars, call, timeout=BACKFILL_TIMEOUT_S
):
    response = await marketdata.BackfillBars(
        marketdata_pb2.BackfillBarsRequest(
            symbols=[symbol],
            timeframe_enum=common_pb2.Timeframe.TIMEFRAME_1DAY,
            range=_range(start, end),
            return_bars=return_bars,
        ),
        metadata=list(meta) + [("x-internal-caller", DATA_STAGE_CALLER)],
        timeout=timeout,
    )
    outcome = symbol_outcome(response, symbol)
    if outcome == "failed":
        raise SymbolFetchFailed(symbol, call)
    return outcome, response


async def _coverage(marketdata, meta, symbol, session):
    return await marketdata.GetDataCoverage(
        marketdata_pb2.GetDataCoverageRequest(
            symbol=symbol,
            timeframe=common_pb2.Timeframe.TIMEFRAME_1DAY,
            range=_range(*coverage_window(session)),
        ),
        metadata=list(meta),
        timeout=COVERAGE_TIMEOUT_S,
    )


def _latest_date(coverage):
    return coverage.latest.ToDatetime(tzinfo=UTC).date() if coverage.HasField("latest") else None


async def fetch_bars(marketdata, meta, symbol, session, day_start, day_end, stored_runs, out):
    """Design.md § 6 steps 2-7; ``out`` holds every outcome observed before a raised failure."""
    out.final_outcome, final = await _backfill_bars(
        marketdata, meta, symbol, day_start, day_end, return_bars=True, call="final"
    )
    out.captured = captured_bar(final.bars, day_start, day_end)
    out.coverage = await _coverage(marketdata, meta, symbol, session)
    unconfirmed = unconfirmed_gaps(out.coverage.gaps, session, stored_runs)
    if unconfirmed:
        out.history_start = min(first for first, _ in unconfirmed)
        out.history_outcome, _ = await _backfill_bars(
            marketdata,
            meta,
            symbol,
            datetime.combine(out.history_start, dtime(0), tzinfo=UTC),
            day_start - timedelta(seconds=1),
            return_bars=False,
            call="history",
        )
        out.coverage = await _coverage(marketdata, meta, symbol, session)
    out.holes = (
        holes_to_store(out.coverage.gaps, out.history_start, session)
        if out.history_outcome in ("written", "empty")
        else []
    )
    latest = _latest_date(out.coverage)
    out.verdict = bar_verdict(
        out.final_outcome,
        latest,
        session,
        list(_pre_session_runs(out.coverage.gaps, session)),
        list(stored_runs) + out.holes,
    )
    if out.final_outcome == "written" and latest != session:
        log.warning("data stage: final bar written but not stored: %s %s", symbol, session)


@dataclass
class FundamentalsCheck:
    state: str = "unavailable"
    outcome: str | None = None
    next_check_on: date | None = None


async def _fundamentals_page(marketdata, meta, symbol, *, range_start, page_size):
    request = marketdata_pb2.GetHistoricalFundamentalsRequest(
        symbol=symbol, page=common_pb2.PageRequest(page_size=page_size)
    )
    if range_start is not None:
        request.range_start.CopyFrom(_timestamp(range_start))
    response = await marketdata.GetHistoricalFundamentals(
        request, metadata=list(meta), timeout=FUNDAMENTALS_READ_TIMEOUT_S
    )
    return [p.period_end.ToDatetime(tzinfo=UTC).date() for p in response.periods]


async def read_fundamentals(marketdata, meta, symbol, session) -> tuple[str, date | None]:
    """Design.md § 8 read; on an empty recent page one unranged period tells stale from none."""
    try:
        since = session - timedelta(days=STALE_AFTER_DAYS)
        ends = await _fundamentals_page(
            marketdata,
            meta,
            symbol,
            range_start=datetime.combine(since, dtime(0), tzinfo=UTC),
            page_size=FUNDAMENTALS_PAGE,
        )
        if not ends:
            ends = await _fundamentals_page(marketdata, meta, symbol, range_start=None, page_size=1)
    except Exception as e:
        log.warning("data stage: fundamentals read failed for %s: %s", symbol, e)
        return "unavailable", None
    newest = max(ends, default=None)
    return fundamentals_state(newest, session, False), newest


async def check_fundamentals(marketdata, meta, symbol, session, row) -> FundamentalsCheck:
    """Design.md § 8; never raises (D-25). A cut step keeps the state and stores no schedule."""
    result = FundamentalsCheck()
    try:
        async with asyncio.timeout(FUNDAMENTALS_STEP_BUDGET_S):
            result.state, newest = await read_fundamentals(marketdata, meta, symbol, session)
            w = filings_weekday(symbol)
            first = first_check_on(newest, session, w) if row is None else None
            due = row["next_check_on"] <= session if row is not None else first <= session
            if not due:
                result.next_check_on = first
                return result
            try:
                response = await marketdata.BackfillFundamentals(
                    marketdata_pb2.BackfillFundamentalsRequest(symbols=[symbol]),
                    metadata=list(meta),
                    timeout=FUNDAMENTALS_BACKFILL_TIMEOUT_S,
                )
                outcome = filings_outcome_of(response, symbol)
            except grpc.RpcError as e:
                failed_precondition = _rpc_code(e) == grpc.StatusCode.FAILED_PRECONDITION
                outcome = "disabled" if failed_precondition else "error"
            result.outcome = outcome
            result.next_check_on = next_check_after_call(newest, session, w, outcome)
    except Exception as e:
        log.warning("data stage: fundamentals step cut for %s: %r", symbol, e)
        result.outcome = result.next_check_on = None
    return result


def _date_of(coverage, field):
    return (
        getattr(coverage, field).ToDatetime(tzinfo=UTC).date() if coverage.HasField(field) else None
    )


def _runs_after_write(stored_runs, out, session):
    """The symbol's hole runs once § 6 step 9.3 has run (D-37), keyed by first session."""
    last_allowed = session - timedelta(days=1)
    runs = dict(stored_runs)
    if out.history_outcome in ("written", "empty"):
        runs = {
            first: last
            for first, last in runs.items()
            if not (first >= out.history_start and last <= last_allowed)
        }
        for first, last in out.holes:
            runs[first] = max(runs.get(first, last), last)
    return runs


async def _write_hole_runs(*, conn, symbol, out, session):
    await conn.execute(
        "DELETE FROM analysis.symbol_bar_hole WHERE symbol = $1 "
        "AND first_session >= $2 AND last_session <= $3",
        symbol,
        out.history_start,
        session - timedelta(days=1),
    )
    for first, last in out.holes:
        await conn.execute(
            "INSERT INTO analysis.symbol_bar_hole (symbol, first_session, last_session, "
            "confirmed_on) VALUES ($1, $2, $3, $4) ON CONFLICT (symbol, first_session) DO UPDATE "
            "SET last_session = GREATEST(analysis.symbol_bar_hole.last_session, "
            "EXCLUDED.last_session), confirmed_on = GREATEST(analysis.symbol_bar_hole.confirmed_on,"
            " EXCLUDED.confirmed_on)",
            symbol,
            first,
            last,
            session,
        )


async def _write_filings(*, conn, symbol, check, session):
    if check.outcome is None:
        await conn.execute(
            "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on) VALUES ($1, $2) "
            "ON CONFLICT (symbol) DO UPDATE SET next_check_on = EXCLUDED.next_check_on",
            symbol,
            check.next_check_on,
        )
        return
    await conn.execute(
        "INSERT INTO analysis.symbol_filings_check (symbol, next_check_on, last_checked_on, "
        "last_outcome) VALUES ($1, $2, $3, $4) ON CONFLICT (symbol) DO UPDATE SET "
        "next_check_on = EXCLUDED.next_check_on, last_checked_on = EXCLUDED.last_checked_on, "
        "last_outcome = EXCLUDED.last_outcome",
        symbol,
        check.next_check_on,
        session,
        check.outcome,
    )


def _superseded(row, p) -> bool:
    return row["pass"] != p or row["done_at"] is not None


async def _claim_coverage(*, conn, symbol, session, p, out, verdict, fail_reason, gaps, state):
    """§ 6 steps 9.1-9.2: the locked run-row re-read (D-62), then the coverage insert. True only
    when this attempt stored the row; the caller then writes the rest in the same block."""
    locked = await conn.fetchrow(
        "SELECT pass, done_at FROM analysis.data_stage_runs WHERE session_date = $1 FOR SHARE",
        session,
    )
    if locked is None or _superseded(locked, p):
        log.info("data stage job superseded: %s %s#%d", symbol, session, p)
        return False
    coverage = out.coverage
    inserted = await conn.fetchval(
        "INSERT INTO analysis.symbol_coverage (symbol, session_date, run_id, pass, bar_verdict, "
        "fail_reason, earliest_bar, latest_bar, bars_in_window, confirmed_gaps, history_outcome, "
        "final_outcome, fundamentals_state) "
        "VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) "
        "ON CONFLICT DO NOTHING RETURNING 1",
        symbol,
        session,
        stage_run_id(session, p),
        p,
        verdict,
        fail_reason,
        _date_of(coverage, "earliest") if coverage is not None else None,
        _date_of(coverage, "latest") if coverage is not None else None,
        coverage.bars_total if coverage is not None else None,
        gaps,
        out.history_outcome,
        out.final_outcome,
        state,
    )
    return inserted is not None


def _fetch_failure_reason(error, attempts):
    """Design.md § 6 "Fetch failure": the reason, or a raise for a real defect or attempt 1."""
    if isinstance(error, SymbolFetchFailed):
        reason = "symbol"
    elif _rpc_code(error) == grpc.StatusCode.INVALID_ARGUMENT:
        raise PermanentJobError(f"data stage: marketdata refused the request: {error}") from error
    else:
        reason = "rpc"
    if attempts < FETCH_ATTEMPTS_PER_PASS:
        raise error
    return reason


def make_symbol_handler(*, marketdata):
    async def handler(job):
        session, p = parse_stage_epoch(job.epoch)
        symbol = job.subject
        meta = [*SYSTEM_READ_META, ("x-trace-id", uuid.uuid4().hex)]
        async with job.db(10) as conn:
            replay = await conn.fetchval(
                "SELECT EXISTS (SELECT 1 FROM analysis.symbol_coverage "
                "WHERE symbol = $1 AND session_date = $2)",
                symbol,
                session,
            )
            if replay:
                return Succeeded()
            run = await conn.fetchrow(
                "SELECT pass, done_at, day_start, day_end, "
                "(now() - pass_created_at) > $2::text::interval AS over_budget "
                "FROM analysis.data_stage_runs WHERE session_date = $1",
                session,
                PASS_BUDGET,
            )
            if run is None:
                raise PermanentJobError(f"data stage: no run row for session {session}")
            if _superseded(run, p):
                log.info("data stage job superseded: %s %s#%d", symbol, session, p)
                return Succeeded()
            stored = await conn.fetch(
                "SELECT first_session, last_session FROM analysis.symbol_bar_hole "
                "WHERE symbol = $1",
                symbol,
            )
            filings_row = await conn.fetchrow(
                "SELECT next_check_on, last_checked_on, last_outcome "
                "FROM analysis.symbol_filings_check WHERE symbol = $1",
                symbol,
            )
        stored_runs = [(r["first_session"], r["last_session"]) for r in stored]
        out = BarFetch()
        reason = "budget" if run["over_budget"] else None
        if reason is None:
            try:
                await fetch_bars(
                    marketdata,
                    meta,
                    symbol,
                    session,
                    run["day_start"],
                    run["day_end"],
                    stored_runs,
                    out,
                )
            except (grpc.RpcError, SymbolFetchFailed) as e:
                reason = _fetch_failure_reason(e, job.attempts)
        if reason is not None:
            return await _fetch_failed(job, marketdata, meta, symbol, session, p, out, reason)
        check = await check_fundamentals(marketdata, meta, symbol, session, filings_row)
        runs = _runs_after_write(stored_runs, out, session)
        window_start = coverage_window(session)[0].date()
        last_allowed = session - timedelta(days=1)
        confirmed = sum(
            1 for first, last in runs.items() if last >= window_start and first <= last_allowed
        )
        async with job.db(10) as conn:
            claimed = await _claim_coverage(
                conn=conn,
                symbol=symbol,
                session=session,
                p=p,
                out=out,
                verdict=out.verdict,
                fail_reason=None,
                gaps=confirmed,
                state=check.state,
            )
            if not claimed:
                return Succeeded()
            if out.history_outcome in ("written", "empty"):
                await _write_hole_runs(conn=conn, symbol=symbol, out=out, session=session)
            if check.next_check_on is not None:
                await _write_filings(conn=conn, symbol=symbol, check=check, session=session)
            if out.verdict == "covered":
                bar = out.captured
                await conn.execute(
                    "INSERT INTO analysis.symbol_bar (symbol, session_date, run_id, open, high, "
                    "low, close, volume) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) "
                    "ON CONFLICT DO NOTHING",
                    symbol,
                    session,
                    stage_run_id(session, p),
                    *(
                        (bar.open, bar.high, bar.low, bar.close, bar.volume)
                        if bar is not None
                        else (None,) * 5
                    ),
                )
        _record_symbol(symbol, out, check)
        return Succeeded()

    return handler


async def _fetch_failed(job, marketdata, meta, symbol, session, p, out, reason):
    """Design.md § 7: passes 1-3 defer; the last pass records ``fetch_failed`` (D-47, D-61)."""
    if p < PASSES:
        telemetry.record_data_stage_fetch_deferred(reason)
        return Succeeded()
    state = "unavailable"
    if reason != "budget":
        state, _ = await read_fundamentals(marketdata, meta, symbol, session)
    async with job.db(10) as conn:
        claimed = await _claim_coverage(
            conn=conn,
            symbol=symbol,
            session=session,
            p=p,
            out=out,
            verdict="fetch_failed",
            fail_reason=reason,
            gaps=None,
            state=state,
        )
    if claimed:
        telemetry.record_data_stage_symbol("fetch_failed")
        telemetry.record_data_stage_fundamentals(state)
    return Succeeded()


def _record_symbol(symbol, out, check):
    telemetry.record_data_stage_symbol(out.verdict)
    telemetry.record_data_stage_fundamentals(check.state)
    telemetry.record_data_stage_backfill("final", out.final_outcome)
    if out.history_outcome is not None:
        telemetry.record_data_stage_backfill("history", out.history_outcome)
    if check.outcome is not None:
        telemetry.record_data_stage_filings(check.outcome)
    for first, last in out.holes or ():
        long = is_long_hole(first, last)
        telemetry.record_data_stage_hole("long" if long else "short")
        if long:
            log.warning("data stage: long hole confirmed: %s %s..%s", symbol, first, last)


# The vendor-finality check (design.md § 9): a sample of the session's bars re-fetched later.


def _within(n, c, rel):
    return abs(n - c) <= rel * abs(c)


def classify_finality(captured, refetched) -> str:
    """``captured``/``refetched`` are ``(open, high, low, close, volume)``; ``refetched`` is None
    when the re-fetch gave no single bar of the session."""
    if refetched is None:
        return "unavailable"
    c_prices, c_vol = captured[:4], captured[4]
    n_prices, n_vol = refetched[:4], refetched[4]
    if any(c == 0 for c in c_prices):
        return "match" if tuple(refetched) == tuple(captured) else "drift"
    volume_same = _within(n_vol, c_vol, VOLUME_REL_TOL)
    if volume_same and all(_within(n, c, PRICE_REL_TOL) for n, c in zip(n_prices, c_prices)):
        return "match"
    ratio = n_prices[3] / c_prices[3]
    if (
        abs(ratio - 1) > PRICE_REL_TOL
        and all(
            abs(n - ratio * c) <= ADJUSTED_ABS_TOL + ADJUSTED_REL_TOL * abs(n)
            for n, c in zip(n_prices[:3], c_prices[:3])
        )
        and (volume_same or _within(n_vol * ratio, c_vol, VOLUME_REL_TOL))
    ):
        return "adjusted"
    return "drift"


async def _refetch(marketdata, meta, symbol, day_start, day_end):
    try:
        outcome, response = await _backfill_bars(
            marketdata,
            meta,
            symbol,
            day_start,
            day_end,
            return_bars=True,
            call="finality",
            timeout=FINALITY_CALL_TIMEOUT_S,
        )
    except (grpc.RpcError, SymbolFetchFailed):
        return None
    if outcome != "written":
        return None
    bar = captured_bar(response.bars, day_start, day_end)
    return None if bar is None else (bar.open, bar.high, bar.low, bar.close, bar.volume)


def make_finality_handler(*, marketdata):
    async def handler(job):
        try:
            session = date.fromisoformat(job.epoch)
        except ValueError as e:
            raise PermanentJobError(f"data stage finality: malformed epoch {job.epoch!r}") from e
        async with job.db(10) as conn:
            done = await conn.fetchval(
                "SELECT EXISTS (SELECT 1 FROM analysis.data_stage_finality "
                "WHERE session_date = $1)",
                session,
            )
            if done:
                return Succeeded()
            run = await conn.fetchrow(
                "SELECT day_start, day_end FROM analysis.data_stage_runs WHERE session_date = $1",
                session,
            )
            if run is None:
                raise PermanentJobError(f"data stage finality: no run row for session {session}")
            sample = await conn.fetch(
                "SELECT symbol, open, high, low, close, volume FROM analysis.symbol_bar "
                "WHERE session_date = $1 AND close IS NOT NULL "
                "ORDER BY md5(symbol || $1::text) LIMIT $2",
                session,
                FINALITY_SAMPLE,
            )
        if not sample:
            log.info("data stage finality: no covered bar for session %s", session)
            return Succeeded()
        meta = [*SYSTEM_READ_META, ("x-trace-id", uuid.uuid4().hex)]
        refetched: dict[str, tuple] = {}
        try:
            async with asyncio.timeout(FINALITY_BUDGET_S):
                for row in sample:
                    value = await _refetch(
                        marketdata, meta, row["symbol"], run["day_start"], run["day_end"]
                    )
                    if value is not None:
                        refetched[row["symbol"]] = value
        except TimeoutError:
            log.info("data stage finality: budget expired for session %s", session)
        checks = []
        for row in sample:
            captured = (row["open"], row["high"], row["low"], row["close"], row["volume"])
            value = refetched.get(row["symbol"])
            checks.append((row["symbol"], captured, value, classify_finality(captured, value)))
        async with job.db(10) as conn:
            inserted = await conn.fetch(
                "INSERT INTO analysis.data_stage_finality (session_date, symbol, result, open, "
                "high, low, close, volume) SELECT $1, * FROM unnest($2::text[], $3::text[], "
                "$4::float8[], $5::float8[], $6::float8[], $7::float8[], $8::bigint[]) "
                "ON CONFLICT DO NOTHING RETURNING symbol, result",
                session,
                [c[0] for c in checks],
                [c[3] for c in checks],
                *([None if c[2] is None else c[2][i] for c in checks] for i in range(5)),
            )
        by_symbol = {c[0]: c for c in checks}
        for row in inserted:
            telemetry.record_data_stage_finality(row["result"])
            if row["result"] == "drift":
                symbol, captured, value, _ = by_symbol[row["symbol"]]
                log.warning(
                    "data stage finality drift: %s %s captured=%s refetched=%s",
                    symbol,
                    session,
                    captured,
                    value,
                )
        if inserted and all(r["result"] == "unavailable" for r in inserted):
            log.warning(
                "data stage finality unavailable: session %s, %d symbols", session, len(inserted)
            )
        return Succeeded()

    return handler
