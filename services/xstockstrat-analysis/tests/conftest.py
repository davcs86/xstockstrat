"""
pytest conftest: add the shared proto stubs to sys.path so that
`from gen.xxx.v1 import ...` works in tests without a running container.
"""

import asyncio
import contextlib
import contextvars
import functools
import importlib.util
import json
import math
import pathlib
import sys
import types
import uuid
from unittest.mock import AsyncMock, MagicMock

import asyncpg
import grpc
import pytest


def _setup_gen_path() -> None:
    """Register the proto gen directory as the 'gen' namespace package."""
    service_root = pathlib.Path(__file__).resolve().parents[1]
    proto_gen = (service_root / "../../packages/proto/gen/python").resolve()

    if not proto_gen.exists():
        return

    if str(proto_gen) not in sys.path:
        sys.path.insert(0, str(proto_gen))

    if "gen" not in sys.modules:
        gen_mod = types.ModuleType("gen")
        gen_mod.__path__ = [str(proto_gen)]
        gen_mod.__package__ = "gen"
        sys.modules["gen"] = gen_mod


_setup_gen_path()

from datetime import UTC, date, datetime, timedelta  # noqa: E402

from gen.marketdata.v1 import marketdata_pb2  # noqa: E402

from app.services.evaluator import FundamentalPeriod  # noqa: E402


def fund_period(filed_date, **values):
    """One evaluator PIT filing (feature 215 fixtures)."""
    return FundamentalPeriod(filed_date=filed_date, values=dict(values))


def fundamentals_row(symbol, missing=(), **metrics):
    """A real ``marketdata.v1.Fundamentals`` row; ``missing`` is passed through verbatim."""
    return marketdata_pb2.Fundamentals(symbol=symbol, missing_metrics=list(missing), **metrics)


def snapshot_watcher(namespace="analysis", **values):
    """Canonical dial-free ConfigWatcher; rejects a key with its own `<namespace>.` prefix."""
    from gen.config.v1 import config_pb2

    from app.config.watcher import ConfigWatcher

    # __new__ bypasses __init__'s channel + watch-task dial (fails-074: never a live watcher).
    w = ConfigWatcher.__new__(ConfigWatcher)
    w.endpoint = "localhost:50060"
    w.namespace = namespace
    w._snapshot_event = asyncio.Event()
    snap = config_pb2.ConfigSnapshot()
    for key, val in values.items():
        if key.startswith(namespace + "."):
            raise ValueError(
                f"snapshot_watcher: key {key!r} is namespace-prefixed; "
                f"use the relative key {key[len(namespace) + 1 :]!r}"
            )
        # bool before int: bool is an int subclass.
        if isinstance(val, bool):
            snap.values[key].bool_val = val
        elif isinstance(val, int):
            snap.values[key].int_val = val
        elif isinstance(val, float):
            snap.values[key].float_val = val
        elif isinstance(val, str):
            snap.values[key].string_val = val
        else:
            raise TypeError(f"snapshot_watcher: unsupported value type for {key}: {type(val)!r}")
    w._snapshot = snap
    return w


def admit_all_cutoff():
    """Feature 382: a live-loop cutoff that admits every fixture bar."""
    return types.SimpleNamespace(current=AsyncMock(return_value=datetime.max.replace(tzinfo=UTC)))


def real_live_loop(ingest, indicators, rows, *, config_watcher, marketdata_stub, cutoff=None):
    """A real ``LiveEvaluationLoop`` over ``rows`` with empty portfolio pages; no cooldowns repo."""
    from app.engine.live_loop import LiveEvaluationLoop
    from app.services.evaluator import StrategyEvaluator

    eof = types.SimpleNamespace(next_page_token="")
    db = MagicMock()
    db.fetch = AsyncMock(return_value=rows)
    portfolio = MagicMock()
    portfolio.ListPositions = AsyncMock(return_value=types.SimpleNamespace(positions=[], page=eof))
    portfolio.ListWatchlists = AsyncMock(
        return_value=types.SimpleNamespace(watchlists=[], page=eof)
    )
    return LiveEvaluationLoop(
        config_watcher=config_watcher,
        db_pool=db,
        marketdata_stub=marketdata_stub,
        ingest_stub=ingest,
        notify_stub=AsyncMock(),
        ledger_stub=AsyncMock(),
        evaluator=StrategyEvaluator(indicators, ()),
        portfolio_stub=portfolio,
        cutoff=cutoff or admit_all_cutoff(),
    )


# Feature 215 PIT fixtures: SCHD (an ETF) has no SEC filings; AAPL has quarterly filings carrying
# all six seeded fscore inputs (pe, pb, dividend_yield, roe, debt_to_equity, eps).
SCHD_PIT_PERIODS = []
AAPL_PIT_PERIODS = [
    fund_period(
        filed,
        pe_ratio=30.0,
        pb_ratio=45.0,
        dividend_yield=0.005,
        roe=1.5,
        debt_to_equity=1.8,
        eps=6.0,
    )
    for filed in (date(2024, 5, 3), date(2024, 8, 2), date(2024, 11, 1))
]


def ctx_with(headers):
    """A gRPC servicer context replaying ``headers`` ([(key, value)]); ``abort`` raises."""
    ctx = MagicMock()
    ctx.invocation_metadata = MagicMock(return_value=list(headers))
    ctx.abort = AsyncMock(side_effect=Exception("aborted"))
    return ctx


def aio_rpc_error(code, details=""):
    """A ``grpc.aio.AioRpcError`` with ``code`` and ``details`` and empty metadata."""
    return grpc.aio.AioRpcError(code, grpc.aio.Metadata(), grpc.aio.Metadata(), details)


OWNER_HEADERS = [("x-user-id", "u-1"), ("x-access-scope", "1"), ("x-trace-id", "t-1")]
OTHER_HEADERS = [("x-user-id", "u-2"), ("x-access-scope", "1"), ("x-trace-id", "t-2")]

# The trading mode as analysis stores it: the enum name taken from the event payload.
PAPER_MODE = "TRADING_MODE_PAPER"
LIVE_MODE = "TRADING_MODE_LIVE"
# trading_mode values GetAttribution / QueryPnLPatterns refuse: UNSPECIFIED and an unknown number.
REFUSED_MODES = (0, 99)


def rows_of_mode(rows, trading_mode):
    """``rows`` a mode-filtered fake repository returns: a row with no ``trading_mode`` key
    belongs to every mode."""
    return [r for r in rows if r.get("trading_mode", trading_mode) == trading_mode]


class RecordingStub:
    """A fake gRPC stub: every attribute is an AsyncMock recording ``(method, request, metadata)``
    into ``calls``. ``responses`` maps a method name to a return value, an exception to raise, or a
    function of the request; an unmapped method returns a ``MagicMock``."""

    def __init__(self, responses=None):
        self.calls: list[tuple[str, object, list]] = []
        self._responses = dict(responses or {})

    def __getattr__(self, name):
        if name.startswith("_"):
            raise AttributeError(name)

        async def _call(request, metadata=None, **_kw):
            self.calls.append((name, request, list(metadata or ())))
            resp = self._responses.get(name)
            if isinstance(resp, BaseException):
                raise resp
            if isinstance(resp, types.FunctionType):
                return resp(request)
            return MagicMock() if resp is None else resp

        mock = AsyncMock(side_effect=_call)
        setattr(self, name, mock)
        return mock

    def of(self, method):
        return [c for c in self.calls if c[0] == method]


class FakeTx:
    """A fake unmanaged asyncpg transaction recording BEGIN READ ONLY / COMMIT / ROLLBACK into its
    connection's ``log``; stall/raise injection is configured on the owning ``FakeConn``."""

    def __init__(self, conn):
        self._conn = conn

    async def start(self):
        await self._conn._hook("begin")
        self._conn.log.append("BEGIN READ ONLY")

    async def commit(self):
        await self._conn._hook("commit")
        self._conn.log.append("COMMIT")

    async def rollback(self):
        await self._conn._hook("rollback")
        self._conn.log.append("ROLLBACK")


class FakeConn:
    """A fake asyncpg pool connection. ``stall`` names stages that never return and ``raise_on``
    maps a stage to the exception it raises; stages: begin, commit, rollback, set_local, fetch,
    fetchval, fetchrow, terminate. ``detached`` makes every method raise ``InterfaceError``, as a
    proxy does once asyncpg has released it (``pool.terminate()`` or a lost connection)."""

    def __init__(self, *, stall=(), raise_on=None, detached=False, closed=False):
        self.log: list[str] = []
        self.stall = set(stall)
        self.raise_on = dict(raise_on or {})
        self.detached = detached
        self.closed = closed
        self.terminated = 0
        self.released = False

    def _check_detached(self):
        if self.detached:
            raise asyncpg.InterfaceError("cannot call Connection method: it has been released")

    async def _hook(self, stage):
        self._check_detached()
        exc = self.raise_on.get(stage)
        if exc is not None:
            raise exc
        if stage in self.stall:
            await asyncio.Event().wait()

    def transaction(self, readonly=False):
        assert readonly, "the read DB phase must open a READ ONLY transaction"
        return FakeTx(self)

    async def execute(self, sql, *args):
        await self._hook("set_local")
        self.log.append(sql)

    async def fetch(self, *args, **kwargs):
        await self._hook("fetch")
        self.log.append("fetch")
        return []

    async def fetchval(self, *args, **kwargs):
        await self._hook("fetchval")
        self.log.append("fetchval")
        return None

    async def fetchrow(self, *args, **kwargs):
        await self._hook("fetchrow")
        self.log.append("fetchrow")
        return None

    def is_closed(self):
        self._check_detached()
        return self.closed

    def terminate(self):
        self._check_detached()
        exc = self.raise_on.get("terminate")
        if exc is not None:
            raise exc
        self.terminated += 1


class FakePool:
    """A fake asyncpg pool handing out ``conns`` in order (a fresh ``FakeConn`` once exhausted).
    ``acquire_stall`` never returns; ``acquire_raise`` / ``release_raise`` raise on that call.
    ``release`` marks the connection ``released`` and appends "release" to its log."""

    def __init__(self, *conns, acquire_stall=False, acquire_raise=None, release_raise=None):
        self._pending = list(conns)
        self.handed: list[FakeConn] = []
        self.acquire_timeouts: list[float] = []
        self.release_timeouts: list[float] = []
        self.acquire_stall = acquire_stall
        self.acquire_raise = acquire_raise
        self.release_raise = release_raise

    async def acquire(self, timeout=None):
        self.acquire_timeouts.append(timeout)
        if self.acquire_raise is not None:
            raise self.acquire_raise
        if self.acquire_stall:
            await asyncio.Event().wait()
        con = self._pending.pop(0) if self._pending else FakeConn()
        self.handed.append(con)
        return con

    async def release(self, con, timeout=None):
        self.release_timeouts.append(timeout)
        if self.release_raise is not None:
            raise self.release_raise
        con.released = True
        con.log.append("release")


_BC_METHOD_FOR = {"count_for_user": "fetchval", "get": "fetchrow", "has_fresh": "fetchval"}


class _BcRoutedRepo:
    def __init__(self, bc, repo):
        self._bc = bc
        self._repo = repo

    def __getattr__(self, name):
        target = getattr(self._repo, name)
        if not callable(target):
            return target

        async def _routed(*args, **kwargs):
            await getattr(self._bc, _BC_METHOD_FOR.get(name, "fetch"))(f"-- {name}")
            return await target(*args, **kwargs)

        return _routed


def bc_routed(fake_repo):
    """A repo factory ``bc -> wrapper``: each wrapper method issues exactly one ``bc.fetch`` /
    ``fetchval`` / ``fetchrow`` on the ``BudgetedConn`` then delegates to ``fake_repo``. A ``None``
    repo yields a factory returning ``None``, matching the direct path's absent state repo."""
    if fake_repo is None:
        return lambda bc: None
    return lambda bc: _BcRoutedRepo(bc, fake_repo)


_SET_LOCAL = "SET LOCAL statement_timeout = "
_BC_STATEMENTS = ("fetch", "fetchval", "fetchrow")


def assert_budgeted_read_order(conn, budget_ms):
    """One ``FakeConn``'s log is BEGIN READ ONLY → (SET LOCAL nᵢ → stmt)+ → COMMIT → release, with
    every nᵢ in (0, budget_ms] and the sequence non-increasing (the shared budget only drains)."""
    log = conn.log
    assert log[:1] == ["BEGIN READ ONLY"] and log[-2:] == ["COMMIT", "release"], log
    body = log[1:-2]
    assert body and len(body) % 2 == 0, log
    ms = []
    for set_local, stmt in zip(body[0::2], body[1::2], strict=True):
        assert set_local.startswith(_SET_LOCAL) and stmt in _BC_STATEMENTS, log
        ms.append(int(set_local[len(_SET_LOCAL) :]))
    assert all(0 < m <= budget_ms for m in ms), ms
    assert ms == sorted(ms, reverse=True), ms


_request_conns: contextvars.ContextVar = contextvars.ContextVar("_request_conns", default=None)


class _RequestTrackingPool(FakePool):
    """A shared ``FakePool`` that also files each handed-out conn under the acquiring request."""

    async def acquire(self, timeout=None):
        con = await super().acquire(timeout=timeout)
        conns = _request_conns.get()
        if conns is not None:
            conns.append(con)
        return con


def _assert_request_conns_released(where):
    conns = _request_conns.get()
    if conns:
        assert all(c.released for c in conns), f"read connection still held at {where}"


@pytest.fixture(params=["direct", "pool"])
def read_path(request, monkeypatch):
    """Runs a ``ListOpportunities`` test on the injected-repo path or the budgeted pool path. Pool
    mode routes the test's own fake repos through ``bc_routed`` and asserts, per request, exactly
    one acquired conn, its statement order, and that it is released before enrichment and kicks."""
    if request.param == "direct":
        return "direct"
    from app.handlers import servicer as servicer_mod

    cls = servicer_mod.AnalysisServicer
    orig_list = cls.ListOpportunities

    @functools.wraps(orig_list)
    async def list_opportunities(self, req, context):
        if not isinstance(self._db_pool, _RequestTrackingPool):
            self._db_pool = _RequestTrackingPool()
        self._opps_repo_factory = bc_routed(self._opportunities_repo)
        self._state_repo_factory = bc_routed(self._opportunity_compute_state_repo)
        conns: list = []
        token = _request_conns.set(conns)
        try:
            resp = await orig_list(self, req, context)
        finally:
            _request_conns.reset(token)
        if self._opportunities_repo is not None and resp is not None:
            assert len(conns) == 1, f"expected one budgeted read connection, got {len(conns)}"
            assert_budgeted_read_order(conns[0], servicer_mod._DEFAULT_OPP_READ_DB_BUDGET_MS)
        return resp

    def _released_first(name):
        orig = getattr(cls, name)

        @functools.wraps(orig)
        def checked(self, *args, **kwargs):
            _assert_request_conns_released(name)
            return orig(self, *args, **kwargs)

        monkeypatch.setattr(cls, name, checked)

    monkeypatch.setattr(cls, "ListOpportunities", list_opportunities)
    for name in (
        "_enrich_opportunities_live",
        "_kick_opportunity_recompute",
        "_kick_opportunity_retry",
    ):
        _released_first(name)
    return "pool"


_LOCAL_PG = pathlib.Path(__file__).resolve().parents[3] / "scripts" / "local_pg.py"
_local_pg_spec = importlib.util.spec_from_file_location("local_pg", _LOCAL_PG)
_local_pg_mod = importlib.util.module_from_spec(_local_pg_spec)
_local_pg_spec.loader.exec_module(_local_pg_mod)
local_pg = _local_pg_mod.local_pg


_MIGRATIONS_DIR = pathlib.Path(__file__).resolve().parent.parent / "migrations"
_PIPELINE_FINISHED = ("succeeded", "failed", "dead", "blocked")


async def pipeline_pool(dsn, size=4):
    """A pool on ``local_pg`` shaped like the service's PgBouncer pools (no statement cache)."""
    return await asyncpg.create_pool(dsn, min_size=1, max_size=size, statement_cache_size=0)


@pytest.fixture
async def pipeline_pg(local_pg):
    """Feature 367: a pool over fresh ``analysis.pipeline_jobs`` / ``pipeline_job_deps`` tables,
    built by running the owning migration file alone (it is self-contained)."""
    (owner,) = sorted(_MIGRATIONS_DIR.glob("*_pipeline_job_graph.up.sql"))
    others = [
        p.name
        for p in sorted(_MIGRATIONS_DIR.glob("*.up.sql"))
        if p != owner and "pipeline_job" in p.read_text()
    ]
    assert others == [], others
    pool = await pipeline_pool(local_pg)
    try:
        await pool.execute(
            "CREATE SCHEMA IF NOT EXISTS analysis; "
            "DROP TABLE IF EXISTS analysis.pipeline_job_deps; "
            "DROP TABLE IF EXISTS analysis.pipeline_jobs;"
        )
        await pool.execute(owner.read_text())
        yield pool
    finally:
        await pool.close()


async def insert_pipeline_job(pool, **overrides):
    """Insert one job row in any state with consistent defaults; returns its ``job_id``.
    Time columns default to the database clock; pass a value to set one directly."""
    row = {
        "kind": "probe",
        "subject": "AAPL",
        "epoch": "2026-11-27",
        "run_id": "run-2026-11-27",
        "lane": 10,
        "state": "ready",
        "attempts": 0,
        "wait_round": 0,
    }
    row.update(overrides)
    exprs = {"next_attempt_at": "now()"}
    if row["state"] == "running":
        exprs["lease_token"] = "gen_random_uuid()"
        exprs["lease_expires_at"] = "now() + interval '60 seconds'"
    if row["state"] in _PIPELINE_FINISHED:
        exprs["finished_at"] = "now()"
    if row["state"] == "blocked":
        row.setdefault("verdict", "no_vendor_data")
    exprs = {k: v for k, v in exprs.items() if k not in row}
    columns = [*row, *exprs]
    values = [f"${i}" for i in range(1, len(row) + 1)] + list(exprs.values())
    return await pool.fetchval(
        f"INSERT INTO analysis.pipeline_jobs ({', '.join(columns)}) "
        f"VALUES ({', '.join(values)}) RETURNING job_id",
        *row.values(),
    )


@pytest.fixture
async def data_stage_pg(pipeline_pg):
    """Feature 368: ``pipeline_pg`` plus fresh stage tables (the owning migration alone) and a
    minimal ``analysis.strategies``."""
    (owner,) = sorted(_MIGRATIONS_DIR.glob("*_symbol_data_stage.up.sql"))
    down = owner.with_name(owner.name.replace(".up.sql", ".down.sql"))
    await pipeline_pg.execute(down.read_text())
    await pipeline_pg.execute(owner.read_text())
    # feature 385 — the snapshot tables and `signals_truncated` the universe job now writes.
    (snap,) = sorted(_MIGRATIONS_DIR.glob("*_eval_parity_opportunities.up.sql"))
    await pipeline_pg.execute(snap.with_name(snap.name.replace(".up.sql", ".down.sql")).read_text())
    await pipeline_pg.execute(snap.read_text())
    await pipeline_pg.execute(
        "DROP TABLE IF EXISTS analysis.strategies; "
        "CREATE TABLE analysis.strategies (user_id text, strategy_id text, display_name text, "
        "active boolean, definition_json jsonb);"
    )
    yield pipeline_pg


class StageJob:
    """A handler-facing job (the fields of ``ClaimedJob``) whose ``db(budget)`` is a bare
    ``bounded_txn`` on ``pool``; ``blocks`` records each block's budget in order."""

    def __init__(self, pool, *, kind, subject, epoch, run_id="run", lane=10, attempts=1, **kw):
        self.pool = pool
        self.job_id = kw.pop("job_id", 1)
        self.kind, self.subject, self.epoch, self.run_id = kind, subject, epoch, run_id
        self.lane = lane
        self.attempts = attempts
        self.wait_round = kw.pop("wait_round", 0)
        assert not kw, kw
        self.blocks: list[float] = []

    @contextlib.asynccontextmanager
    async def db(self, budget):
        from app.repositories.read_budget import bounded_txn

        self.blocks.append(budget)
        async with bounded_txn(self.pool, budget) as tx:
            yield tx
        await self.after_block()

    async def after_block(self):
        """Hook for a test that observes the database between blocks."""


def stage_marketdata_stub(*, bars=None, coverage=None, fundamentals=None, filings=None):
    """Feature 368: a ``RecordingStub`` answering the four marketdata calls of the data job; each
    value is a response, an exception, or a function of the request."""
    return RecordingStub(
        {
            "BackfillBars": bars,
            "GetDataCoverage": coverage,
            "GetHistoricalFundamentals": fundamentals,
            "BackfillFundamentals": filings,
        }
    )


@pytest.fixture
async def evaluation_pg(data_stage_pg):
    """Feature 369: ``data_stage_pg`` plus fresh evaluation tables (the owning migration alone),
    the two ``analysis.strategies`` columns the evaluation SQL reads, the cooldown table and the
    readiness cache."""
    (owner,) = sorted(_MIGRATIONS_DIR.glob("*_strategy_eval_projection.up.sql"))
    down = owner.with_name(owner.name.replace(".up.sql", ".down.sql"))
    await data_stage_pg.execute(down.read_text())
    await data_stage_pg.execute(owner.read_text())
    await data_stage_pg.execute(
        "ALTER TABLE analysis.strategies "
        "ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now(), "
        "ADD COLUMN IF NOT EXISTS live_enabled boolean NOT NULL DEFAULT false;"
    )
    await data_stage_pg.execute("DROP TABLE IF EXISTS analysis.strategy_cooldowns;")
    for prefix in ("009", "012", "014"):
        (mig,) = sorted(_MIGRATIONS_DIR.glob(f"{prefix}_*.up.sql"))
        await data_stage_pg.execute(mig.read_text())
    (cache,) = sorted(_MIGRATIONS_DIR.glob("022_*.up.sql"))
    await data_stage_pg.execute("DROP TABLE IF EXISTS analysis.readiness_cache;")
    await data_stage_pg.execute(cache.read_text())
    yield data_stage_pg


def daily_bars(session, n, *, close=100.0, closes=None):
    """``n`` daily ``marketdata_pb2.Bar`` on consecutive weekdays ending on ``session``, each at
    05:00 UTC of its date; ``closes`` (oldest first) overrides the flat ``close``."""
    days = []
    day = session
    while len(days) < n:
        if day.weekday() < 5:
            days.append(day)
        day -= timedelta(days=1)
    days.reverse()
    values = list(closes) if closes is not None else [close] * n
    assert len(values) == n, (len(values), n)
    bars = []
    for d, c in zip(days, values, strict=True):
        b = marketdata_pb2.Bar(open=c, high=c, low=c, close=c, volume=1000)
        b.time.FromDatetime(datetime(d.year, d.month, d.day, 5, tzinfo=UTC))
        bars.append(b)
    return bars


# Feature 387 AC-11 golden: the input_identity of
# daily_bars(date(2026, 12, 3), 2, closes=[47.17, 47.49]); its literals pin the hash format.
BAC_20261203_IDENTITY = {
    "P": {
        "digest": "02cbea238b3985cab6f7315e27e51a916c35ec9b4ff907a77cd08f02ddaed5f0",
        "last_epoch": 1796274000,
        "last_close": 47.49,
    }
}


def _utc_at(day, hour, minute=0, second=0):
    return datetime(day.year, day.month, day.day, hour, minute, second, tzinfo=UTC)


async def seed_session(
    pool,
    session,
    *,
    users,
    universe,
    bars,
    done=True,
    snapshotted=None,
    stage_pass_age_s=0,
    eval_pass=1,
    eval_pass_age_s=0,
    eval_done_age_s=None,
    eval_closed=False,
):
    """Feature 369: one session's 368 run row, snapshot users, universe and bar records, and the
    ``analysis.evaluation_runs`` row the handlers read (``eval_pass=None`` writes none)."""
    if eval_closed:
        assert eval_done_age_s is not None, "eval_closed needs eval_done_age_s"
    snap = set(users) if snapshotted is None else set(snapshotted)
    await pool.execute(
        "INSERT INTO analysis.data_stage_runs (session_date, closed_at, day_start, day_end, "
        "delay_minutes, pass, pass_created_at, done_at) VALUES ($1, $2, $3, $4, 30, 1, "
        "now() - make_interval(secs => $5), "
        "CASE WHEN $6 THEN now() - make_interval(secs => $5) END)",
        session,
        _utc_at(session, 21),
        _utc_at(session, 5),
        _utc_at(session + timedelta(days=1), 4, 59, 59),
        float(stage_pass_age_s),
        done,
    )
    counts = {}
    for user, _symbol, _held in universe:
        counts[user] = counts.get(user, 0) + 1
    rows = [("system", True, None, counts.get("system", 0))]
    for user in users:
        ok = user in snap
        rows.append((user, ok, None if ok else "held", counts.get(user, 0)))
    await pool.execute(
        "INSERT INTO analysis.data_stage_users (session_date, user_id, snapshotted, "
        "failed_source, symbol_count) "
        "SELECT $1, * FROM unnest($2::text[], $3::boolean[], $4::text[], $5::int[])",
        session,
        [r[0] for r in rows],
        [r[1] for r in rows],
        [r[2] for r in rows],
        [r[3] for r in rows],
    )
    if universe:
        await pool.execute(
            "INSERT INTO analysis.data_stage_universe (session_date, user_id, symbol, held) "
            "SELECT $1, * FROM unnest($2::text[], $3::text[], $4::boolean[])",
            session,
            [u[0] for u in universe],
            [u[1] for u in universe],
            [u[2] for u in universe],
        )
    if bars:
        await pool.execute(
            "INSERT INTO analysis.symbol_bar (symbol, session_date, run_id, open, high, low, "
            "close, volume, created_at) "
            "SELECT s, $1, $2, 100.0, 100.0, 100.0, 100.0, 1000, $3 FROM unnest($4::text[]) s",
            session,
            f"data_stage:{session.isoformat()}#1",
            _utc_at(session, 22),
            list(bars),
        )
    if eval_pass is None:
        return
    done_sql = "CASE WHEN $5 THEN now() - make_interval(secs => $4) END"
    await pool.execute(
        "INSERT INTO analysis.evaluation_runs (session_date, pass, pass_created_at, done_at, "
        "unevaluated, closed_at) VALUES ($1, $2, now() - make_interval(secs => $3), "
        f"{done_sql}, CASE WHEN $5 THEN 0 END, CASE WHEN $6 THEN {done_sql} END)",
        session,
        eval_pass,
        float(eval_pass_age_s),
        float(eval_done_age_s if eval_done_age_s is not None else 0),
        eval_done_age_s is not None,
        eval_closed,
    )


async def seed_strategy(
    pool, user_id, strategy_id, definition_json, *, active=True, live_enabled=False, created_at=None
):
    """Feature 369: one ``analysis.strategies`` row; ``created_at=None`` is one day ago."""
    await pool.execute(
        "INSERT INTO analysis.strategies (user_id, strategy_id, display_name, active, "
        "definition_json, live_enabled, created_at) "
        "VALUES ($1, $2, $2, $3, $4::jsonb, $5, COALESCE($6, now() - interval '1 day'))",
        user_id,
        strategy_id,
        active,
        definition_json if isinstance(definition_json, str) else json.dumps(definition_json),
        live_enabled,
        created_at,
    )


_RESULT_STATE_COLUMNS = (
    "decision",
    "in_position",
    "state_source",
    "bar_time",
    "bar_epoch",
    "first_bar_time",
    "entry_readiness",
    "exit_readiness",
)


async def seed_result(pool, user_id, strategy_id, symbol, bar_date, **fields):
    """Feature 369: one ``analysis.strategy_eval_results`` row, a success row by default;
    ``failure=`` clears the decision and state columns (``formula_unreadable`` keeps the traces).
    ``input_identity=`` (feature 387) merges into the non-empty readiness traces only."""
    from app.jobs.evaluation_inputs import IDENTITY_KEY

    bar_time = _utc_at(bar_date, 5)
    row = {
        "fingerprint": "fp1",
        "def_fingerprint": "fp1",
        "run_id": f"evaluation:{bar_date.isoformat()}#1",
        "failure": None,
        "defer_reason": None,
        "decision": "neither",
        "in_position": False,
        "entry_at": None,
        "last_exit_at": None,
        "state_source": "replayed",
        "entry_denied": None,
        "inputs_differ": False,
        "bar_time": bar_time,
        "bar_epoch": int(bar_time.timestamp()),
        "first_bar_time": _utc_at(bar_date - timedelta(days=399), 5),
        "conviction": None,
        "entry_readiness": {},
        "exit_readiness": {},
    }
    failure = fields.get("failure")
    if failure is not None:
        for col in _RESULT_STATE_COLUMNS:
            if failure == "formula_unreadable" and col in ("entry_readiness", "exit_readiness"):
                continue
            row[col] = None
    row["computed_at"] = None
    identity = fields.pop("input_identity", None)
    row.update(fields)
    if identity is not None:
        for col in ("entry_readiness", "exit_readiness"):
            if isinstance(row[col], dict) and row[col]:
                row[col] = {**row[col], IDENTITY_KEY: identity}
    for col in ("entry_readiness", "exit_readiness"):
        if row[col] is not None and not isinstance(row[col], str):
            row[col] = json.dumps(row[col])
    columns = ["user_id", "strategy_id", "symbol", "bar_date", *row]
    values = [user_id, strategy_id, symbol, bar_date, *row.values()]
    casts = {"entry_readiness": "::jsonb", "exit_readiness": "::jsonb"}
    placeholders = [
        f"COALESCE(${i}::timestamptz, now())" if c == "computed_at" else f"${i}{casts.get(c, '')}"
        for i, c in enumerate(columns, start=1)
    ]
    await pool.execute(
        f"INSERT INTO analysis.strategy_eval_results ({', '.join(columns)}) "
        f"VALUES ({', '.join(placeholders)})",
        *values,
    )


async def seed_marker(pool, session, symbol, *, pass_=1, complete=True, deferred=0):
    """Feature 369: one ``analysis.evaluation_symbols`` row."""
    await pool.execute(
        "INSERT INTO analysis.evaluation_symbols (session_date, symbol, pass, complete, deferred) "
        "VALUES ($1, $2, $3, $4, $5)",
        session,
        symbol,
        pass_,
        complete,
        deferred,
    )


def _raise_or(value):
    if isinstance(value, list):
        value = value.pop(0) if value else None
    if isinstance(value, BaseException):
        raise value
    return value


def eval_marketdata_stub(*, bars=None, filings=None, sector=None, errors=None):
    """Feature 369: a ``RecordingStub`` answering ``GetBars``, ``GetHistoricalFundamentals`` and
    ``GetSectorAsOf`` from per-symbol tables; ``errors[(method, symbol)]`` (an exception, or a list
    consumed one per call) is raised instead."""
    bars, filings, sector, errors = bars or {}, filings or {}, sector or {}, errors or {}

    def _err(method, symbol):
        if (method, symbol) in errors:
            _raise_or(errors[(method, symbol)])

    def _bars(request):
        _err("GetBars", request.symbol)
        value = bars.get(request.symbol, [])
        if isinstance(value, marketdata_pb2.GetBarsResponse):
            return value
        return marketdata_pb2.GetBarsResponse(bars=list(value))

    def _filings(request):
        _err("GetHistoricalFundamentals", request.symbol)
        value = filings.get(request.symbol, [])
        if isinstance(value, marketdata_pb2.GetHistoricalFundamentalsResponse):
            return value
        return marketdata_pb2.GetHistoricalFundamentalsResponse(periods=list(value))

    def _sector(request):
        _err("GetSectorAsOf", request.symbol)
        return marketdata_pb2.GetSectorAsOfResponse(sector=sector.get(request.symbol, 0))

    return RecordingStub(
        {"GetBars": _bars, "GetHistoricalFundamentals": _filings, "GetSectorAsOf": _sector}
    )


def eval_indicators_stub(*, formulas=None, compute=None, execute=None, errors=None, delay=None):
    """Feature 369: a ``RecordingStub`` for ``GetFormula`` (``formulas`` by formula id),
    ``ComputeIndicator`` and ``ExecuteFormula`` (a response or a function of the request);
    ``errors[method]`` is an exception or a list consumed one per call; ``delay`` is seconds slept
    per call, or a function ``(method, request) -> seconds``."""
    from gen.indicators.v1 import indicators_pb2

    formulas, errors = formulas or {}, errors or {}

    def _answer(method, table, request):
        if method in errors:
            _raise_or(errors[method])
        if isinstance(table, types.FunctionType):
            return table(request)
        return table

    def _formula(request):
        if "GetFormula" in errors:
            _raise_or(errors["GetFormula"])
        return _raise_or(formulas.get(request.formula_id)) or indicators_pb2.FormulaDefinition(
            formula_id=request.formula_id
        )

    stub = RecordingStub(
        {
            "GetFormula": _formula,
            "ComputeIndicator": lambda r: _answer(
                "ComputeIndicator", compute or indicators_pb2.ComputeIndicatorResponse(), r
            ),
            "ExecuteFormula": lambda r: _answer(
                "ExecuteFormula", execute or indicators_pb2.ExecuteFormulaResponse(success=True), r
            ),
        }
    )
    if delay is not None:
        for method in ("GetFormula", "ComputeIndicator", "ExecuteFormula"):
            inner = getattr(stub, method)

            async def _slow(request, metadata=None, _inner=inner, _method=method, **kw):
                seconds = delay(_method, request) if callable(delay) else delay
                if seconds:
                    await asyncio.sleep(seconds)
                return await _inner(request, metadata=metadata, **kw)

            setattr(stub, method, AsyncMock(side_effect=_slow))
    return stub


def eval_strategy_row(strategy_id, user_id, *, components, entry_rule, exit_rule=None, **fields):
    """Feature 369: an ``analysis.strategies`` row as the repository returns it
    (``definition_json`` a dict); ``entry_rule``/``exit_rule`` are dicts or JSON strings and any
    extra ``fields`` go into the definition."""

    def _rule(rule):
        if rule is None or isinstance(rule, str):
            return rule
        return json.dumps(rule)

    definition = {"components": list(components), "entry_rule": _rule(entry_rule)}
    if exit_rule is not None:
        definition["exit_rule"] = _rule(exit_rule)
    definition.update(fields)
    return {
        "user_id": user_id,
        "strategy_id": strategy_id,
        "display_name": strategy_id,
        "active": True,
        "live_enabled": False,
        "created_at": datetime(2026, 1, 1, tzinfo=UTC),
        "definition_json": definition,
    }


async def shift_pipeline_job(pool, job_id, **columns_to_seconds):
    """Rewrite time columns to ``now()`` plus the given seconds (negative = past); never sleeps."""
    sets = ", ".join(
        f"{col} = now() + make_interval(secs => ${i}::float8)"
        for i, col in enumerate(columns_to_seconds, start=2)
    )
    await pool.execute(
        f"UPDATE analysis.pipeline_jobs SET {sets} WHERE job_id = $1",
        job_id,
        *columns_to_seconds.values(),
    )


async def seed_blocked_parents(pool, n):
    """Insert ``n`` waiting parents, each with a dead child (lower id) and a failed child."""
    await pool.execute(
        """
INSERT INTO analysis.pipeline_jobs
       (kind, subject, epoch, run_id, lane, state, next_attempt_at, finished_at, error_class)
SELECT 'probe', 'dead-' || g, 'e', 'r', 10, 'dead', now(), now(), 'transient'
  FROM generate_series(1, $1::int) g;
INSERT INTO analysis.pipeline_jobs
       (kind, subject, epoch, run_id, lane, state, next_attempt_at, finished_at, error_class)
SELECT 'probe', 'failed-' || g, 'e', 'r', 10, 'failed', now(), now(), 'permanent'
  FROM generate_series(1, $1::int) g;
INSERT INTO analysis.pipeline_jobs (kind, subject, epoch, run_id, lane, state, next_attempt_at)
SELECT 'probe', 'parent-' || g, 'e', 'r', 10, 'waiting', now() FROM generate_series(1, $1::int) g;
INSERT INTO analysis.pipeline_job_deps (parent_id, child_id)
SELECT p.job_id, c.job_id
  FROM analysis.pipeline_jobs p
  JOIN analysis.pipeline_jobs c
    ON c.subject IN ('dead-' || substr(p.subject, 8), 'failed-' || substr(p.subject, 8))
 WHERE p.subject LIKE 'parent-%';
""".replace("$1::int", str(int(n)))
    )


class VirtualTime:
    """Feature 367: the running loop's clock, moved only by ``advance`` (never by real time)."""

    def __init__(self, loop):
        self._loop = loop
        # A whole-second start keeps repeated 5 s advances exact (no 59.999... s gaps);
        # ceil, not round, so the clock never starts behind the loop's scheduled timers.
        self.now = float(math.ceil(loop.time()))

    async def _drain(self):
        for _ in range(60):
            await asyncio.sleep(0)

    async def advance(self, seconds: float) -> None:
        """Run every timer due within ``seconds`` in order, then stop the clock at the target."""
        target = self.now + seconds
        while True:
            await self._drain()
            due = [h.when() for h in self._loop._scheduled if not h.cancelled()]
            nxt = min(due, default=None)
            if nxt is None or nxt > target:
                break
            self.now = max(self.now, nxt)
        self.now = target
        await self._drain()


@pytest.fixture
async def virtual_time():
    loop = asyncio.get_running_loop()
    vt = VirtualTime(loop)
    loop.time = lambda: vt.now
    try:
        yield vt
    finally:
        del loop.time


class FakeJobRepo:
    """Feature 367: an in-memory ``PipelineJobsRepository`` on the virtual clock.

    ``calls`` records every method called; ``fail[method]`` is a list of exceptions raised by the
    next calls; ``delay[method]`` is virtual seconds each call takes while it holds the lane;
    ``omit_renewals`` makes a committed heartbeat renew nothing.
    """

    def __init__(self, clock):
        self._clock = clock
        self._lane = asyncio.Lock()
        self.jobs: dict[int, dict] = {}
        self.edges: set[tuple[int, int]] = set()
        self.calls: list[str] = []
        self.fail: dict[str, list] = {}
        self.delay: dict[str, float] = {}
        self.lane_queue_max = 0
        self.omit_renewals = False
        self.dead_ratio = None
        self._next_id = 1

    def add(self, *, kind="probe", subject="AAPL", epoch="2026-11-27", lane=10, **fields):
        job_id = self._next_id
        self._next_id += 1
        self.jobs[job_id] = {
            "job_id": job_id,
            "kind": kind,
            "subject": subject,
            "epoch": epoch,
            "run_id": "run-2026-11-27",
            "lane": lane,
            "state": "ready",
            "attempts": 0,
            "wait_round": 0,
            "next_at": self._clock(),
            "lease_token": None,
            "expires": None,
            "verdict": None,
            **fields,
        }
        return job_id

    async def _enter(self, name):
        self.calls.append(name)
        if self.delay.get(name):
            await asyncio.sleep(self.delay[name])
        pending = self.fail.get(name)
        if pending:
            raise pending.pop(0)

    def lane(self):
        repo = self

        class _Lane:
            async def __aenter__(self):
                repo.lane_queue_max = max(repo.lane_queue_max, len(repo._lane._waiters or ()) + 1)
                await repo._lane.acquire()

            async def __aexit__(self, *exc):
                repo._lane.release()

        return _Lane()

    async def _laned(self, name, lane_held):
        if lane_held:
            await self._enter(name)
            return None
        await self._lane.acquire()
        try:
            await self._enter(name)
        except BaseException:
            self._lane.release()
            raise
        return self._lane

    def _row(self, j):
        keys = ("job_id", "kind", "subject", "epoch", "run_id", "lane", "attempts", "wait_round")
        return {**{k: j[k] for k in keys}, "lease_token": j["lease_token"]}

    async def claim(self, kinds, limit, lease_seconds, *, conn=None, lane_held=False):
        held = await self._laned("claim", lane_held)
        try:
            now = self._clock()
            ready = sorted(
                (
                    j
                    for j in self.jobs.values()
                    if j["state"] == "ready" and j["next_at"] <= now and j["kind"] in kinds
                ),
                key=lambda j: (-j["lane"], j["next_at"], j["job_id"]),
            )[:limit]
            for j in ready:
                j.update(
                    state="running",
                    attempts=j["attempts"] + 1,
                    lease_token=uuid.uuid4(),
                    expires=now + lease_seconds,
                )
            return [self._row(j) for j in ready], now
        finally:
            held and held.release()

    async def reap(self, max_attempts, *, conn=None):
        held = await self._laned("reap", False)
        try:
            now, requeued, dead = self._clock(), 0, 0
            for j in self.jobs.values():
                if j["state"] == "running" and j["expires"] < now:
                    if j["attempts"] >= max_attempts:
                        j.update(state="dead", last_error="lease_expired")
                        dead += 1
                    else:
                        j.update(state="ready", next_at=now)
                        requeued += 1
                    j.update(lease_token=None, expires=None)
            return requeued, dead
        finally:
            held.release()

    async def heartbeat(self, pairs, lease_seconds):
        await self._enter("heartbeat")
        now, renewed = self._clock(), set()
        for job_id, token in [] if self.omit_renewals else pairs:
            j = self.jobs.get(job_id)
            if j and j["state"] == "running" and j["lease_token"] == token:
                j["expires"] = now + lease_seconds
                renewed.add((job_id, token))
        return renewed, now

    async def report(
        self,
        job_id,
        lease_token,
        outcome,
        *,
        max_attempts,
        retry_delay_s=0,
        verdict=None,
        error=None,
        lane_held=False,
    ):
        held = await self._laned("report", lane_held)
        try:
            j = self.jobs.get(job_id)
            if not j or j["state"] != "running" or j["lease_token"] != lease_token:
                return None
            if outcome == "transient":
                state = "dead" if j["attempts"] >= max_attempts else "ready"
            else:
                state = {"succeeded": "succeeded", "permanent": "failed", "verdict": "blocked"}[
                    outcome
                ]
            j.update(
                state=state,
                lease_token=None,
                expires=None,
                verdict=verdict,
                last_error=error,
                next_at=self._clock() + retry_delay_s,
            )
            return state
        finally:
            held and held.release()

    async def park(self, job_id, lease_token, children, *, lane_held=False):
        held = await self._laned("park", lane_held)
        try:
            j = self.jobs.get(job_id)
            if not j or j["state"] != "running" or j["lease_token"] != lease_token:
                return False
            for kind, subject, epoch, lane in sorted(children, key=lambda c: c[:3]):
                found = [
                    c
                    for c in self.jobs.values()
                    if (c["kind"], c["subject"], c["epoch"]) == (kind, subject, epoch)
                ]
                child = (
                    found[0]["job_id"]
                    if found
                    else self.add(kind=kind, subject=subject, epoch=epoch, lane=lane or j["lane"])
                )
                self.edges.add((job_id, child))
            j.update(state="waiting", lease_token=None, expires=None, attempts=j["attempts"] - 1)
            return True
        finally:
            held and held.release()

    async def settle_batch(self, *, conn=None):
        held = await self._laned("settle_batch", False)
        try:
            woken = blocked = 0
            for j in self.jobs.values():
                if j["state"] != "waiting":
                    continue
                kids = [self.jobs[c] for p, c in sorted(self.edges) if p == j["job_id"]]
                bad = [c for c in kids if c["state"] in ("failed", "dead", "blocked")]
                if bad:
                    j.update(state="blocked", verdict=bad[0]["verdict"] or "dependency_failed")
                    blocked += 1
                elif all(c["state"] == "succeeded" for c in kids):
                    j.update(state="ready", wait_round=j["wait_round"] + 1, next_at=self._clock())
                    woken += 1
            return woken, blocked, False
        finally:
            held.release()

    async def enqueue(self, kind, subject, epoch, *, run_id, lane, conn=None):
        held = await self._laned("enqueue", False)
        try:
            for j in self.jobs.values():
                if (j["kind"], j["subject"], j["epoch"]) == (kind, subject, epoch):
                    return j["job_id"], False
            return self.add(
                kind=kind, subject=subject, epoch=epoch, lane=int(lane), run_id=run_id
            ), True
        finally:
            held.release()

    async def list_by_run(self, run_id, *, conn=None):
        held = await self._laned("list_by_run", False)
        try:
            return [
                self._row(j) | {"state": j["state"], "finished_at": j.get("finished_at")}
                for j in self.jobs.values()
                if j["run_id"] == run_id
            ]
        finally:
            held.release()

    async def count_by_run(self, run_id, *, conn=None):
        held = await self._laned("count_by_run", False)
        try:
            rows = [j for j in self.jobs.values() if j["run_id"] == run_id]
            unfinished = [j for j in rows if j["state"] not in _PIPELINE_FINISHED]
            return len(rows), len(unfinished)
        finally:
            held.release()

    async def dead_tuple_ratio(self, *, conn=None):
        return self.dead_ratio

    async def ready_stats(self, *, conn=None):
        held = await self._laned("ready_stats", False)
        try:
            now, stats = self._clock(), {10: (0, 0.0), 20: (0, 0.0)}
            for lane in stats:
                due = [
                    j["next_at"]
                    for j in self.jobs.values()
                    if j["lane"] == lane and j["state"] == "ready" and j["next_at"] <= now
                ]
                if due:
                    stats[lane] = (len(due), now - min(due))
            return stats
        finally:
            held.release()


@pytest.fixture
def otel_reset(monkeypatch):
    """Isolate a test calling init_telemetry: the OTel providers are set-once per process."""
    import logging

    from opentelemetry import metrics, trace
    from opentelemetry._logs import _internal as logs_internal
    from opentelemetry.instrumentation.grpc import (
        GrpcAioInstrumentorClient,
        GrpcAioInstrumentorServer,
    )
    from opentelemetry.metrics import _internal as metrics_internal
    from opentelemetry.util._once import Once

    monkeypatch.setattr(trace, "_TRACER_PROVIDER_SET_ONCE", Once())
    monkeypatch.setattr(trace, "_TRACER_PROVIDER", None)
    monkeypatch.setattr(metrics_internal, "_METER_PROVIDER_SET_ONCE", Once())
    monkeypatch.setattr(metrics_internal, "_METER_PROVIDER", None)
    monkeypatch.setattr(logs_internal, "_LOGGER_PROVIDER_SET_ONCE", Once())
    monkeypatch.setattr(logs_internal, "_LOGGER_PROVIDER", None)
    monkeypatch.setenv("NO_PROXY", "127.0.0.1")
    monkeypatch.setenv("no_proxy", "127.0.0.1")
    monkeypatch.setattr(GrpcAioInstrumentorServer, "instrument", lambda self, **kw: None)
    monkeypatch.setattr(GrpcAioInstrumentorClient, "instrument", lambda self, **kw: None)
    root = logging.getLogger()
    handlers_before = list(root.handlers)
    yield
    for h in list(root.handlers):
        if h not in handlers_before:
            root.removeHandler(h)
    for provider in (
        trace.get_tracer_provider(),
        metrics.get_meter_provider(),
        logs_internal.get_logger_provider(),
    ):
        if hasattr(provider, "shutdown"):
            provider.shutdown()


class FakeDataStageRuns:
    """Feature 368: an in-memory ``DataStageRuns``; ``clock()`` is the database's wall time.
    ``pending_value`` answers ``pending``; rows are returned as copies, never shared."""

    def __init__(self, clock):
        self._clock = clock
        self.rows: dict = {}
        self.pending_value = True
        self.calls: list[str] = []

    def seed(self, session, *, closed_at, delay=30, p=1, pass_created_at=None, done_at=None):
        self.rows[session] = {
            "session_date": session,
            "closed_at": closed_at,
            "day_start": closed_at - timedelta(hours=16),
            "day_end": closed_at + timedelta(hours=8) - timedelta(seconds=1),
            "delay_minutes": delay,
            "pass": p,
            "pass_created_at": pass_created_at or self._clock(),
            "done_at": done_at,
        }

    def _copy(self, session):
        row = self.rows.get(session)
        return None if row is None else dict(row)

    async def insert(self, session, closed_at, day_start, day_end, delay):
        self.calls.append("insert")
        if session not in self.rows and self._clock() >= closed_at + timedelta(minutes=delay):
            self.seed(session, closed_at=closed_at, delay=delay)
            self.rows[session].update(day_start=day_start, day_end=day_end)
        return self._copy(session)

    async def read(self, session):
        self.calls.append("read")
        return self._copy(session)

    async def pending(self, session):
        self.calls.append("pending")
        return self.pending_value

    async def mark_done(self, session, p):
        self.calls.append("mark_done")
        row = self.rows.get(session)
        if row is None or row["pass"] != p or row["done_at"] is not None:
            return False
        row["done_at"] = self._clock()
        return True

    async def advance(self, session, p):
        self.calls.append("advance")
        row = self.rows.get(session)
        if (
            row is None
            or row["pass"] != p
            or row["done_at"] is not None
            or self._clock() < row["pass_created_at"] + timedelta(minutes=30)
        ):
            return False
        row.update({"pass": p + 1, "pass_created_at": self._clock()})
        return True

    async def finality_due(self, session):
        self.calls.append("finality_due")
        return self._clock() >= self.rows[session]["closed_at"] + timedelta(hours=16)
