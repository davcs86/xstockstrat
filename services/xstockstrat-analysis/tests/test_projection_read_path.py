"""Feature 369 projection read path of EvaluateReadiness and GetWatchlistReadiness (§ 6)."""

import inspect
import json
from datetime import UTC, date, datetime
from unittest.mock import MagicMock

import pytest
from gen.analysis.v1 import analysis_pb2
from gen.common.v1 import common_pb2
from gen.portfolio.v1 import portfolio_pb2

from app.handlers import servicer as servicer_mod
from app.handlers.servicer import AnalysisServicer, _definition_fingerprint
from app.repositories.strategies import StrategiesRepository
from app.repositories.strategy_eval_results import StrategyEvalResultsRepository
from app.services.evaluator import _empty_readiness
from tests.conftest import (
    RecordingStub,
    eval_strategy_row,
    seed_marker,
    seed_result,
    seed_session,
    seed_strategy,
)
from tests.test_analysis_servicer import _HEADERS, _ctx, make_servicer
from tests.test_evaluation_strategy import ABOVE_100, BELOW_90, SMA, _evaluate, _rising

S = date(2026, 11, 27)
REQUEST_AT = datetime(2026, 11, 28, 15, tzinfo=UTC)
ROW_AT = datetime(2026, 11, 27, 22, tzinfo=UTC)
RESOLVED = analysis_pb2.READINESS_STATE_RESOLVED
PENDING = analysis_pb2.READINESS_STATE_PENDING
UNKNOWN = analysis_pb2.READINESS_STATE_UNKNOWN
MARKER = {**_empty_readiness("AAPL"), "formula_unreadable": True}


def _trace(symbol, passing, total=3):
    return {
        "symbol": symbol,
        "conviction": passing / total,
        "passing_conditions": passing,
        "total_conditions": total,
        "conditions": [
            {
                "ref_name": f"c{i}",
                "lhs_value": float(i),
                "threshold": 1.0,
                "fn": ">",
                "state": "CONDITION_STATE_PASS" if i < passing else "CONDITION_STATE_FAIL",
                "distance_to_threshold": 0.5,
            }
            for i in range(total)
        ],
    }


def _row(strategy_id="S1", user="u1"):
    return eval_strategy_row(strategy_id, user, components=[SMA], entry_rule=ABOVE_100)


def _fp(row):
    return _definition_fingerprint(row["definition_json"])


@pytest.fixture
def at(monkeypatch):
    """Pin the servicer's request time: ``at(instant)``."""

    def _pin(instant):
        class _Fixed(datetime):
            @classmethod
            def now(cls, tz=None):
                return instant if tz is None else instant.astimezone(tz)

        monkeypatch.setattr(servicer_mod, "datetime", _Fixed)

    _pin(REQUEST_AT)
    return _pin


class _Spy(StrategyEvalResultsRepository):
    def __init__(self, pool):
        super().__init__(pool)
        self.calls: list[str] = []

    async def latest(self, *a, **kw):
        self.calls.append("latest")
        return await super().latest(*a, **kw)

    async def can_arrive(self, *a, **kw):
        self.calls.append("can_arrive")
        return await super().can_arrive(*a, **kw)


def _svc(pool, *, source="projection", bindings=()):
    svc = make_servicer()
    svc._cfg.get_str = MagicMock(
        side_effect=lambda key, default="": source if key == "projection.read_source" else default
    )
    svc._strategies_repo = StrategiesRepository(pool)
    svc._eval_results_repo = _Spy(pool)
    svc._marketdata = RecordingStub()
    svc._indicators = RecordingStub()
    wl = portfolio_pb2.GetWatchlistResponse(
        watchlist=portfolio_pb2.Watchlist(
            bindings=[portfolio_pb2.WatchlistBinding(symbol=s, strategy_id=t) for s, t in bindings]
        )
    )
    svc._portfolio = RecordingStub({"GetWatchlist": wl})
    svc._readiness_cache_repo = None
    svc._kick_readiness_refresh = MagicMock()
    return svc


def _eval_req(symbols, *, strategy_id="S1", rule=analysis_pb2.READINESS_RULE_UNSPECIFIED):
    return analysis_pb2.EvaluateReadinessRequest(
        strategy_id=strategy_id, symbols=list(symbols), rule=rule
    )


def _wl_req(page_size=0, page_token=""):
    return analysis_pb2.GetWatchlistReadinessRequest(
        watchlist_id="wl1",
        page=common_pb2.PageRequest(page_size=page_size, page_token=page_token),
    )


def _headers(user="u1"):
    return _ctx({**_HEADERS, "x-user-id": user})


def _by_pair(resp):
    return {(r.symbol, r.strategy_id): r for r in resp.rows}


def _no_compute(svc):
    assert svc._marketdata.calls == []
    assert svc._indicators.calls == []
    svc._kick_readiness_refresh.assert_not_called()


async def _strategy(pool, row=None, **kw):
    row = row or _row()
    await seed_strategy(pool, row["user_id"], row["strategy_id"], row["definition_json"], **kw)
    return row


async def _no_jobs(pool):
    return await pool.fetchval("SELECT count(*) FROM analysis.pipeline_jobs") == 0


# ── EvaluateReadiness ──────────────────────────────────────────────────────────────────────


@pytest.mark.real_pg
async def test_ac15_legacy_source_never_reads_the_projection(evaluation_pg, at):
    row = await _strategy(evaluation_pg)
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S, def_fingerprint=_fp(row))
    svc = _svc(evaluation_pg, source="legacy", bindings=[("AAPL", "S1")])
    await svc.EvaluateReadiness(_eval_req(["AAPL"]), _headers())
    await svc.GetWatchlistReadiness(_wl_req(), _headers())
    assert svc._eval_results_repo.calls == []
    assert svc._marketdata.of("GetBars")
    assert svc._marketdata.of("GetDataCoverage")


def test_ac16_list_opportunities_never_reads_the_source_key():
    src = inspect.getsource(AnalysisServicer.ListOpportunities)
    assert "_read_source" not in src
    assert "projection.read_source" not in src
    assert "_eval_results_repo" not in src
    servicer_src = inspect.getsource(servicer_mod)
    assert servicer_src.count("self._read_source()") == 2


@pytest.mark.real_pg
@pytest.mark.parametrize(
    "rule,trace_col",
    [
        (analysis_pb2.READINESS_RULE_UNSPECIFIED, "entry"),
        (analysis_pb2.READINESS_RULE_EXIT, "exit"),
    ],
)
async def test_ac24_a_stored_row_is_served_without_compute(evaluation_pg, at, rule, trace_col):
    row = await _strategy(evaluation_pg)
    traces = {"entry": _trace("AAPL", 2), "exit": _trace("AAPL", 1)}
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        S,
        def_fingerprint=_fp(row),
        entry_readiness=traces["entry"],
        exit_readiness=traces["exit"],
        computed_at=ROW_AT,
    )
    svc = _svc(evaluation_pg)
    resp = await svc.EvaluateReadiness(_eval_req(["AAPL"], rule=rule), _headers())
    (r,) = resp.readiness
    want = traces[trace_col]
    assert (r.passing_conditions, r.total_conditions) == (
        want["passing_conditions"],
        want["total_conditions"],
    )
    assert resp.computed_at.ToDatetime(tzinfo=UTC) == ROW_AT
    _no_compute(svc)
    assert await _no_jobs(evaluation_pg)


@pytest.mark.real_pg
async def test_ac17_no_row_serves_empty_readiness_at_request_time(evaluation_pg, at):
    row = await _strategy(evaluation_pg, _row(user="u9"))
    assert row["user_id"] == "u9"
    svc = _svc(evaluation_pg)
    resp = await svc.EvaluateReadiness(_eval_req(["AAPL"]), _headers("u9"))
    (r,) = resp.readiness
    assert r.symbol == "AAPL" and r.total_conditions == 0 and r.conviction == 0.0
    assert resp.computed_at.ToDatetime(tzinfo=UTC) == REQUEST_AT
    _no_compute(svc)
    assert await _no_jobs(evaluation_pg)


@pytest.mark.real_pg
async def test_computed_at_is_the_minimum_and_failures_follow_the_rules(evaluation_pg, at):
    row = await _strategy(evaluation_pg)
    fp = _fp(row)
    early = datetime(2026, 11, 27, 21, tzinfo=UTC)
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S, def_fingerprint=fp, computed_at=ROW_AT)
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "MSFT",
        S,
        def_fingerprint=fp,
        failure="formula_unreadable",
        entry_readiness={**MARKER, "symbol": "MSFT"},
        exit_readiness={**MARKER, "symbol": "MSFT"},
        computed_at=early,
    )
    await seed_result(
        evaluation_pg, "u1", "S1", "TSLA", S, def_fingerprint=fp, failure="evaluation_failed"
    )
    svc = _svc(evaluation_pg)
    resp = await svc.EvaluateReadiness(_eval_req(["AAPL", "MSFT", "TSLA"]), _headers())
    by = {r.symbol: r for r in resp.readiness}
    assert by["MSFT"].formula_unreadable is True
    assert by["TSLA"].total_conditions == 0 and not by["TSLA"].formula_unreadable
    assert resp.computed_at.ToDatetime(tzinfo=UTC) == early


@pytest.mark.real_pg
@pytest.mark.parametrize("source", ["legacy", "projection"])
async def test_a_strategy_the_caller_does_not_own_is_denied(evaluation_pg, at, source):
    await _strategy(evaluation_pg, _row(user="u2"))
    svc = _svc(evaluation_pg, source=source)
    ctx = _headers()
    await svc.EvaluateReadiness(_eval_req(["AAPL"]), ctx)
    assert ctx.abort.await_args.args[0].name == "PERMISSION_DENIED"


# ── GetWatchlistReadiness ──────────────────────────────────────────────────────────────────


async def _snapshot(pool, symbols, *, session=S, done=False, users=("u1",), extra=()):
    await seed_session(
        pool,
        session,
        users=list(users),
        universe=[(u, s, False) for u in users for s in symbols] + list(extra),
        bars=list(symbols),
        eval_done_age_s=60 if done else None,
    )


@pytest.mark.real_pg
async def test_ac25_a_row_is_resolved_and_a_coming_row_is_pending(evaluation_pg, at):
    row = await _strategy(evaluation_pg)
    await _snapshot(evaluation_pg, ["AAPL", "MSFT"])
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        S,
        def_fingerprint=_fp(row),
        entry_readiness=_trace("AAPL", 2),
        computed_at=ROW_AT,
    )
    svc = _svc(evaluation_pg, bindings=[("AAPL", "S1"), ("MSFT", "S1")])
    resp = await svc.GetWatchlistReadiness(_wl_req(), _headers())
    by = _by_pair(resp)
    assert by[("AAPL", "S1")].state == RESOLVED
    assert by[("AAPL", "S1")].readiness.passing_conditions == 2
    assert by[("AAPL", "S1")].computed_at.ToDatetime(tzinfo=UTC) == ROW_AT
    assert by[("MSFT", "S1")].state == PENDING
    assert [c[0] for c in svc._portfolio.calls] == ["GetWatchlist"]
    _no_compute(svc)
    assert await _no_jobs(evaluation_pg)


@pytest.mark.real_pg
async def test_ac53_a_complete_marker_or_a_done_run_means_unknown(evaluation_pg, at):
    await _strategy(evaluation_pg)
    await _snapshot(evaluation_pg, ["AAPL", "MSFT"])
    await seed_marker(evaluation_pg, S, "MSFT")
    svc = _svc(evaluation_pg, bindings=[("AAPL", "S1"), ("MSFT", "S1")])
    by = _by_pair(await svc.GetWatchlistReadiness(_wl_req(), _headers()))
    assert by[("MSFT", "S1")].state == UNKNOWN
    assert by[("AAPL", "S1")].state == PENDING
    await evaluation_pg.execute(
        "UPDATE analysis.evaluation_runs SET done_at = now(), unevaluated = 0"
    )
    by = _by_pair(await svc.GetWatchlistReadiness(_wl_req(), _headers()))
    assert by[("AAPL", "S1")].state == UNKNOWN


@pytest.mark.real_pg
@pytest.mark.parametrize(
    "case,expected",
    [
        ("stale_snapshot", UNKNOWN),
        ("inactive", UNKNOWN),
        ("not_in_universe", UNKNOWN),
        ("boundary_in", PENDING),
        ("boundary_out", UNKNOWN),
        ("benchmark_only", UNKNOWN),
        ("no_bar_open", PENDING),
        ("no_bar_done", UNKNOWN),
    ],
)
async def test_ac69_when_a_row_can_still_arrive(evaluation_pg, at, case, expected):
    session = S
    symbols = ["AAPL"]
    kw = {}
    if case == "stale_snapshot":
        session = date(2026, 11, 20)
    if case in ("boundary_in", "boundary_out"):
        session = date(2026, 11, 20)
        at(
            datetime(2026, 11, 28, 3, tzinfo=UTC)
            if case == "boundary_in"
            else datetime(2026, 11, 28, 6, tzinfo=UTC)
        )
    await _strategy(evaluation_pg, active=case != "inactive")
    if case == "not_in_universe":
        symbols = ["MSFT"]
    if case == "benchmark_only":
        symbols = []
        kw["extra"] = [("benchmark", "AAPL", False)]
    if case in ("no_bar_open", "no_bar_done"):
        await seed_session(
            evaluation_pg,
            session,
            users=["u1"],
            universe=[("u1", "AAPL", False)],
            bars=[],
            eval_done_age_s=60 if case == "no_bar_done" else None,
        )
    else:
        await _snapshot(evaluation_pg, symbols, session=session, **kw)
    svc = _svc(evaluation_pg, bindings=[("AAPL", "S1")])
    by = _by_pair(await svc.GetWatchlistReadiness(_wl_req(), _headers()))
    assert by[("AAPL", "S1")].state == expected


@pytest.mark.real_pg
@pytest.mark.parametrize("failure", ["deferred", "data_unavailable", "evaluation_failed"])
async def test_ac54_failure_rows_are_unknown_at_their_time(evaluation_pg, at, failure):
    row = await _strategy(evaluation_pg)
    fields = {"defer_reason": "rpc"} if failure == "deferred" else {}
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        S,
        def_fingerprint=_fp(row),
        failure=failure,
        computed_at=ROW_AT,
        **fields,
    )
    svc = _svc(evaluation_pg, bindings=[("AAPL", "S1")])
    r = _by_pair(await svc.GetWatchlistReadiness(_wl_req(), _headers()))[("AAPL", "S1")]
    assert r.state == UNKNOWN
    assert r.computed_at.ToDatetime(tzinfo=UTC) == ROW_AT


@pytest.mark.real_pg
async def test_ac54_formula_unreadable_is_resolved_with_the_marker(evaluation_pg, at):
    row = await _strategy(evaluation_pg)
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        S,
        def_fingerprint=_fp(row),
        failure="formula_unreadable",
        entry_readiness=MARKER,
        exit_readiness=MARKER,
    )
    svc = _svc(evaluation_pg, bindings=[("AAPL", "S1")])
    r = _by_pair(await svc.GetWatchlistReadiness(_wl_req(), _headers()))[("AAPL", "S1")]
    assert r.state == RESOLVED and r.readiness.formula_unreadable is True


@pytest.mark.real_pg
async def test_ac51_an_edited_strategy_is_served_its_last_row(evaluation_pg, at):
    await _strategy(evaluation_pg)
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        S,
        def_fingerprint="old-definition",
        entry_readiness=_trace("AAPL", 1),
        computed_at=ROW_AT,
    )
    svc = _svc(evaluation_pg, bindings=[("AAPL", "S1")])
    r = _by_pair(await svc.GetWatchlistReadiness(_wl_req(), _headers()))[("AAPL", "S1")]
    assert r.state == RESOLVED
    assert r.computed_at.ToDatetime(tzinfo=UTC) == ROW_AT


@pytest.mark.real_pg
async def test_ac52_the_newest_bar_wins_then_the_current_definition(evaluation_pg, at):
    row = await _strategy(evaluation_pg)
    fp = _fp(row)
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        date(2026, 11, 25),
        def_fingerprint=fp,
        entry_readiness=_trace("AAPL", 3),
    )
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        S,
        def_fingerprint="old",
        fingerprint="old",
        entry_readiness=_trace("AAPL", 1),
    )
    svc = _svc(evaluation_pg)
    (r,) = (await svc.EvaluateReadiness(_eval_req(["AAPL"]), _headers())).readiness
    assert r.passing_conditions == 1
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        S,
        def_fingerprint=fp,
        fingerprint=fp,
        entry_readiness=_trace("AAPL", 2),
    )
    (r,) = (await svc.EvaluateReadiness(_eval_req(["AAPL"]), _headers())).readiness
    assert r.passing_conditions == 2


@pytest.mark.real_pg
async def test_unowned_binding_is_unknown_and_paging_matches_legacy(evaluation_pg, at):
    row = await _strategy(evaluation_pg)
    await _strategy(evaluation_pg, _row("S2", user="u2"))
    for sym in ("AAPL", "MSFT", "TSLA"):
        await seed_result(evaluation_pg, "u1", "S1", sym, S, def_fingerprint=_fp(row))
    bindings = [("TSLA", "S1"), ("AAPL", "S1"), ("MSFT", "S1"), ("AAPL", "S2")]
    proj = _svc(evaluation_pg, bindings=bindings)
    legacy = _svc(evaluation_pg, source="legacy", bindings=bindings)
    p1 = await proj.GetWatchlistReadiness(_wl_req(page_size=2), _headers())
    l1 = await legacy.GetWatchlistReadiness(_wl_req(page_size=2), _headers())
    assert [(r.symbol, r.strategy_id) for r in p1.rows] == [
        (r.symbol, r.strategy_id) for r in l1.rows
    ]
    assert p1.page.next_page_token == l1.page.next_page_token
    by = _by_pair(p1)
    assert by[("AAPL", "S2")].state == UNKNOWN
    assert by[("AAPL", "S2")].computed_at.ToDatetime(tzinfo=UTC) == REQUEST_AT
    token = p1.page.next_page_token
    p2 = await proj.GetWatchlistReadiness(_wl_req(page_size=2, page_token=token), _headers())
    l2 = await legacy.GetWatchlistReadiness(_wl_req(page_size=2, page_token=token), _headers())
    assert [(r.symbol, r.strategy_id) for r in p2.rows] == [("MSFT", "S1"), ("TSLA", "S1")]
    assert [(r.symbol, r.strategy_id) for r in l2.rows] == [("MSFT", "S1"), ("TSLA", "S1")]
    full = await proj.GetWatchlistReadiness(_wl_req(), _headers())
    assert len(full.rows) == 4


@pytest.mark.real_pg
async def test_the_can_arrive_check_runs_only_when_a_pair_has_no_row(evaluation_pg, at):
    row = await _strategy(evaluation_pg)
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S, def_fingerprint=_fp(row))
    svc = _svc(evaluation_pg, bindings=[("AAPL", "S1")])
    await svc.GetWatchlistReadiness(_wl_req(), _headers())
    assert svc._eval_results_repo.calls == ["latest"]
    svc = _svc(evaluation_pg, bindings=[("AAPL", "S1"), ("MSFT", "S1")])
    await svc.GetWatchlistReadiness(_wl_req(), _headers())
    assert svc._eval_results_repo.calls == ["latest", "can_arrive"]


# ── Descriptor parity (the TestOpportunityRowParity template) ──────────────────────────────


class TestReadinessProjectionParity:
    _MAPPED = {
        "symbol",
        "conviction",
        "passing_conditions",
        "total_conditions",
        "conditions",
        "formula_unreadable",
    }
    _RESPONSE_MAPPED = {"readiness", "computed_at"}
    _INTENTIONALLY_UNSET: set[str] = set()

    def test_mapper_covers_every_proto_field(self):
        assert self._MAPPED | self._INTENTIONALLY_UNSET == set(
            analysis_pb2.SymbolReadiness.DESCRIPTOR.fields_by_name
        )
        assert self._RESPONSE_MAPPED == set(
            analysis_pb2.EvaluateReadinessResponse.DESCRIPTOR.fields_by_name
        )

    def test_guard_has_teeth(self):
        assert (self._MAPPED - {"conditions"}) | self._INTENTIONALLY_UNSET != set(
            analysis_pb2.SymbolReadiness.DESCRIPTOR.fields_by_name
        )

    @pytest.mark.real_pg
    async def test_a_success_row_populates_every_mapped_field(self, evaluation_pg, at):
        row = await _strategy(evaluation_pg)
        trace = {**_trace("AAPL", 2), "formula_unreadable": True}
        await seed_result(
            evaluation_pg, "u1", "S1", "AAPL", S, def_fingerprint=_fp(row), entry_readiness=trace
        )
        resp = await _svc(evaluation_pg).EvaluateReadiness(_eval_req(["AAPL"]), _headers())
        (r,) = resp.readiness
        for name in self._MAPPED:
            field = analysis_pb2.SymbolReadiness.DESCRIPTOR.fields_by_name[name]
            if field.is_repeated:
                assert len(getattr(r, name)) > 0, name
            else:
                assert getattr(r, name), name
        assert resp.HasField("computed_at")


class TestWatchlistReadinessProjectionParity:
    _MAPPED = {"symbol", "strategy_id", "state", "readiness", "computed_at"}
    _RESPONSE_MAPPED = {"rows", "page"}
    _INTENTIONALLY_UNSET: set[str] = set()

    def test_mapper_covers_every_proto_field(self):
        assert self._MAPPED | self._INTENTIONALLY_UNSET == set(
            analysis_pb2.WatchlistReadinessRow.DESCRIPTOR.fields_by_name
        )
        assert self._RESPONSE_MAPPED == set(
            analysis_pb2.GetWatchlistReadinessResponse.DESCRIPTOR.fields_by_name
        )

    def test_guard_has_teeth(self):
        assert (self._MAPPED - {"state"}) | self._INTENTIONALLY_UNSET != set(
            analysis_pb2.WatchlistReadinessRow.DESCRIPTOR.fields_by_name
        )

    @pytest.mark.real_pg
    async def test_a_success_row_populates_every_mapped_field(self, evaluation_pg, at):
        row = await _strategy(evaluation_pg)
        await seed_result(
            evaluation_pg,
            "u1",
            "S1",
            "AAPL",
            S,
            def_fingerprint=_fp(row),
            entry_readiness=_trace("AAPL", 2),
        )
        svc = _svc(evaluation_pg, bindings=[("AAPL", "S1"), ("MSFT", "S1")])
        resp = await svc.GetWatchlistReadiness(_wl_req(page_size=1), _headers())
        (r,) = resp.rows
        assert r.symbol and r.strategy_id and r.state == RESOLVED
        assert r.HasField("readiness") and r.HasField("computed_at")
        assert resp.page.next_page_token


# ── Behavioural parity ─────────────────────────────────────────────────────────────────────


@pytest.mark.real_pg
@pytest.mark.parametrize("rule", ["entry", "exit"])
async def test_a_row_written_by_evaluate_strategy_serves_the_legacy_readiness(
    evaluation_pg, at, rule
):
    row = eval_strategy_row("S1", "u1", components=[SMA], entry_rule=ABOVE_100, exit_rule=BELOW_90)
    await _strategy(evaluation_pg, row)
    out = await _evaluate(row, _rising())
    await seed_result(
        evaluation_pg,
        "u1",
        "S1",
        "AAPL",
        S,
        def_fingerprint=_fp(row),
        entry_readiness=out.entry_readiness,
        exit_readiness=out.exit_readiness,
    )
    proto_rule = analysis_pb2.READINESS_RULE_EXIT if rule == "exit" else 0
    resp = await _svc(evaluation_pg).EvaluateReadiness(
        _eval_req(["AAPL"], rule=proto_rule), _headers()
    )
    trace = out.entry_readiness if rule == "entry" else out.exit_readiness
    legacy = servicer_mod._symbol_readiness_from_json(json.loads(json.dumps(trace)), "AAPL")
    assert resp.readiness[0] == legacy
