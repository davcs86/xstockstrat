"""Feature 369 parity report (design.md § 7; D-3, D-22)."""

import json
import logging
from datetime import UTC, date, datetime, timedelta

import pytest
from gen.portfolio.v1 import portfolio_pb2

from app.engine.job_graph import JobGraphSettings, Succeeded
from app.handlers.servicer import _row_to_strategy_definition
from app.jobs import evaluation_parity
from app.jobs.evaluation import PARITY_KIND
from app.jobs.evaluation_inputs import IDENTITY_KEY
from app.jobs.evaluation_parity import (
    classify_transition,
    live_coverage,
    make_parity_handler,
    readiness_equal,
)
from tests import test_telemetry
from tests.conftest import (
    RecordingStub,
    StageJob,
    seed_result,
    seed_session,
    seed_strategy,
    snapshot_watcher,
)
from tests.test_live_loop_telemetry import metric_sum

pytestmark = pytest.mark.real_pg

metric_reader = test_telemetry.metric_reader

S = date(2026, 11, 27)
EPOCH = "2026-11-27"
BAR_TIME = datetime(2026, 11, 27, 5, tzinfo=UTC)
BAR_EPOCH = int(BAR_TIME.timestamp())
COMPARABLE_AT = datetime(2026, 11, 27, 23, tzinfo=UTC)
BOOT = datetime(2026, 11, 27, 1, tzinfo=UTC)


def _settings(enabled=True):
    return JobGraphSettings(snapshot_watcher(**{"pipeline.evaluation_enabled": enabled}))


def _cfg():
    return snapshot_watcher(**{"engine.fundamentals_blend_strategy_id": "blend"})


def _portfolio(symbols=(), error=None):
    resp = portfolio_pb2.ListWatchlistsResponse(
        watchlists=[portfolio_pb2.Watchlist(symbols=list(symbols))]
    )
    return RecordingStub({"ListWatchlists": error if error is not None else resp})


def _job(pool, cls=StageJob):
    return cls(pool, kind=PARITY_KIND, subject="global", epoch=EPOCH, run_id="x")


async def _parity(pool, *, portfolio=None, settings=None, job=None, booted_at=BOOT):
    job = job or _job(pool)
    handler = make_parity_handler(
        settings or _settings(),
        portfolio=portfolio or _portfolio(),
        cfg=_cfg(),
        booted_at=booted_at,
    )
    return await handler(job), job


async def _report(pool, session=S):
    raw = await pool.fetchval(
        "SELECT report FROM analysis.evaluation_parity WHERE session_date = $1", session
    )
    return None if raw is None else json.loads(raw)


def _definition(*, allowlist=(), denied=(), signal_eligible=False):
    d = {"denied_symbols": list(denied), "signal_eligible": signal_eligible}
    if allowlist:
        d["signal_params"] = {"symbols": list(allowlist)}
    return d


async def _session(pool, symbols, *, users=("u1",), held=()):
    await seed_session(
        pool,
        S,
        users=list(users),
        universe=[(u, s, s in held) for u in users for s in symbols],
        bars=list(symbols),
        eval_done_age_s=0,
    )


async def _cooldown(pool, user, strategy, symbol, *, entry=None, exit_=None):
    await pool.execute(
        "INSERT INTO analysis.strategy_cooldowns "
        "(user_id, strategy_id, symbol, last_entry_at, last_exit_at) VALUES ($1, $2, $3, $4, $5)",
        user,
        strategy,
        symbol,
        entry,
        exit_,
    )


def _trace(symbol, *, passing=1, conviction=0.5, lhs=1.0):
    return {
        "symbol": symbol,
        "conviction": conviction,
        "passing_conditions": passing,
        "total_conditions": 1,
        "conditions": [
            {
                "ref_name": "rsi",
                "lhs_value": lhs,
                "threshold": 30.0,
                "fn": "lt",
                "state": "passing" if passing else "failing",
                "distance_to_threshold": 1.0,
            }
        ],
    }


async def _legacy(pool, rows):
    """``rows``: (user, strategy, symbol, readiness_json, computed_at, bar_epoch)."""
    await pool.executemany(
        "INSERT INTO analysis.readiness_cache (user_id, strategy_id, rule, symbol, "
        "def_fingerprint, bar_epoch, readiness_json, computed_at, valid_until) "
        "VALUES ($1, $2, 'entry', $3, 'fp1', $6, $4::jsonb, $5::timestamptz, "
        "$5::timestamptz + interval '1 day')",
        [(u, s, sym, json.dumps(r), at, ep) for u, s, sym, r, at, ep in rows],
    )


def _log_lines(caplog, prefix):
    return [r for r in caplog.records if r.getMessage().startswith(prefix)]


async def test_ac18_the_report_counts_matches_mismatches_and_new_only_pairs(evaluation_pg, caplog):
    aligned = [f"A{i:02d}" for i in range(40)]
    only_new = [f"N{i:02d}" for i in range(25)]
    await _session(evaluation_pg, aligned + only_new)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=aligned), live_enabled=True
    )
    await seed_strategy(evaluation_pg, "u1", "S2", _definition(allowlist=only_new))
    for i, sym in enumerate(aligned):
        fields = {"decision": "entry", "in_position": True} if i == 0 else {}
        await seed_result(evaluation_pg, "u1", "S1", sym, S, **fields)
    for sym in only_new:
        await seed_result(evaluation_pg, "u1", "S2", sym, S)
    with caplog.at_level(logging.INFO):
        result, _ = await _parity(evaluation_pg)
    assert result == Succeeded()
    report = await _report(evaluation_pg)
    t = report["transitions"]
    assert (t["aligned"], t["match"], t["mismatch"], t["new_only"]) == (40, 39, 1, 25)
    (info,) = _log_lines(caplog, "evaluation parity report")
    assert '"aligned": 40' in info.getMessage() and '"new_only": 25' in info.getMessage()
    (warn,) = _log_lines(caplog, "evaluation parity mismatch")
    msg = warn.getMessage()
    assert warn.levelno == logging.WARNING
    for part in ("user=u1", "strategy=S1", "symbol=A00", "bar_date=2026-11-27"):
        assert part in msg
    assert "live=neither" in msg and "new=entry" in msg


async def test_ac19_mismatch_detail_is_bounded_per_aspect(evaluation_pg, caplog):
    symbols = [f"M{i:03d}" for i in range(500)]
    await _session(evaluation_pg, symbols)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=symbols), live_enabled=True
    )
    for sym in symbols:
        await seed_result(
            evaluation_pg,
            "u1",
            "S1",
            sym,
            S,
            decision="entry",
            in_position=True,
            entry_readiness=_trace(sym, passing=1),
        )
    await _legacy(
        evaluation_pg,
        [("u1", "S1", s, _trace(s, passing=0), COMPARABLE_AT, BAR_EPOCH) for s in symbols],
    )
    with caplog.at_level(logging.INFO):
        await _parity(evaluation_pg)
    report = await _report(evaluation_pg)
    assert report["transitions"]["mismatch"] == 500
    assert report["readiness"]["mismatching"] == 500
    warns = _log_lines(caplog, "evaluation parity mismatch")
    assert sum("aspect=transition" in w.getMessage() for w in warns) == 100
    assert sum("aspect=readiness" in w.getMessage() for w in warns) == 100


async def test_ac29_readiness_compares_comparable_rows_and_has_no_opportunity_section(
    evaluation_pg,
):
    symbols = [f"R{i}" for i in range(10)]
    await _session(evaluation_pg, symbols)
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(allowlist=symbols))
    for sym in symbols:
        await seed_result(evaluation_pg, "u1", "S1", sym, S, entry_readiness=_trace(sym))
    legacy = [
        ("u1", "S1", s, _trace(s, passing=0 if i == 0 else 1), COMPARABLE_AT, BAR_EPOCH)
        for i, s in enumerate(symbols)
    ]
    await _legacy(evaluation_pg, legacy)
    await _parity(evaluation_pg)
    report = await _report(evaluation_pg)
    assert (report["readiness"]["compared"], report["readiness"]["mismatching"]) == (10, 1)
    assert not any("opportunit" in k for k in report)


async def test_ac55_a_pair_in_a_different_state_is_carried_not_a_mismatch(evaluation_pg):
    await _session(evaluation_pg, ["AAPL"])
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=["AAPL"]), live_enabled=True
    )
    await _cooldown(evaluation_pg, "u1", "S1", "AAPL", entry=BAR_TIME - timedelta(days=10))
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S)
    await _parity(evaluation_pg)
    t = (await _report(evaluation_pg))["transitions"]
    assert t["carried"] + t["reconverged"] == 1
    assert t["mismatch"] == 0


@pytest.mark.parametrize(
    "entry,exit_",
    [
        (datetime(2026, 11, 30, 5, tzinfo=UTC), None),
        (BAR_TIME, BAR_TIME + timedelta(hours=1)),
    ],
)
async def test_ac56_a_stamp_after_the_session_or_two_on_it_is_not_comparable(
    evaluation_pg, entry, exit_
):
    await _session(evaluation_pg, ["AAPL"])
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=["AAPL"]), live_enabled=True
    )
    await _cooldown(evaluation_pg, "u1", "S1", "AAPL", entry=entry, exit_=exit_)
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S)
    await _parity(evaluation_pg)
    t = (await _report(evaluation_pg))["transitions"]
    assert t["not_comparable"]["stamp"] == 1
    assert t["aligned"] == 0


@pytest.mark.parametrize(
    "computed_at,bar_epoch",
    [
        (datetime(2026, 11, 27, 21, tzinfo=UTC), BAR_EPOCH),  # @AC-57 before the bar record
        (COMPARABLE_AT, BAR_EPOCH - 86400),  # @AC-57 another bar
        (datetime(2026, 11, 28, 6, tzinfo=UTC), BAR_EPOCH),  # @AC-66 window moved
    ],
)
async def test_ac57_ac66_legacy_rows_outside_the_window_are_not_comparable(
    evaluation_pg, computed_at, bar_epoch
):
    await _session(evaluation_pg, ["AAPL"])
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(allowlist=["AAPL"]))
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S, entry_readiness=_trace("AAPL"))
    await _legacy(evaluation_pg, [("u1", "S1", "AAPL", _trace("AAPL"), computed_at, bar_epoch)])
    await _parity(evaluation_pg)
    r = (await _report(evaluation_pg))["readiness"]
    assert r["not_comparable"]["window"] == 1
    assert r["compared"] == 0


@pytest.mark.parametrize(
    "fields",
    [
        {"inputs_differ": True},
        {"failure": "formula_unreadable", "entry_readiness": {}, "exit_readiness": {}},
    ],
)
async def test_ac68_rows_with_other_inputs_are_not_comparable(evaluation_pg, fields):
    await _session(evaluation_pg, ["AAPL"])
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=["AAPL"]), live_enabled=True
    )
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S, **fields)
    await _legacy(evaluation_pg, [("u1", "S1", "AAPL", _trace("AAPL"), COMPARABLE_AT, BAR_EPOCH)])
    await _parity(evaluation_pg)
    report = await _report(evaluation_pg)
    assert report["transitions"]["not_comparable"]["inputs"] == 1
    assert report["readiness"]["not_comparable"]["inputs"] == 1


async def test_ac58_an_existing_report_makes_the_job_a_no_op(evaluation_pg, caplog, metric_reader):
    await _session(evaluation_pg, ["AAPL"])
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=["AAPL"]), live_enabled=True
    )
    await seed_result(evaluation_pg, "u1", "S1", "AAPL", S)
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_parity (session_date, report) VALUES ($1, '{}')", S
    )
    with caplog.at_level(logging.INFO):
        result, job = await _parity(evaluation_pg)
    assert result == Succeeded()
    assert len(job.blocks) == 1
    assert not _log_lines(caplog, "evaluation parity")
    assert await evaluation_pg.fetchval("SELECT count(*) FROM analysis.evaluation_parity") == 1
    assert metric_sum(metric_reader, "analysis.evaluation.parity") == 0


def _def(**kw):
    row = {
        "strategy_id": kw.pop("strategy_id", "S1"),
        "display_name": "S1",
        "active": True,
        "live_enabled": True,
        "user_id": "u1",
        "definition_json": _definition(**kw),
    }
    return _row_to_strategy_definition(row)


@pytest.mark.parametrize(
    "kw,symbol,flags,expected",
    [
        ({"allowlist": ["AAPL"], "denied": ["MSFT"]}, "AAPL", {}, "covered"),
        ({"allowlist": ["AAPL", "MSFT"], "denied": ["MSFT"]}, "MSFT", {}, "not_covered"),
        ({"allowlist": ["AAPL"], "denied": ["MSFT"]}, "MSFT", {"held": True}, "covered"),
        ({"allowlist": ["AAPL"]}, "TSLA", {"in_snapshot": True}, "not_covered"),
        ({}, "AAPL", {"held": True}, "covered"),
        ({"signal_eligible": True}, "AAPL", {"in_snapshot": True}, "covered"),
        ({}, "AAPL", {"in_snapshot": True, "in_watchlist": True}, "covered"),
        ({}, "AAPL", {"in_snapshot": True}, "undecidable"),
        ({}, "AAPL", {"in_watchlist": True}, "undecidable"),
        ({}, "AAPL", {}, "not_covered"),
        ({"denied": ["AAPL"]}, "AAPL", {"in_snapshot": True, "in_watchlist": True}, "not_covered"),
        ({"strategy_id": "blend"}, "AAPL", {"held": True}, "not_covered"),
    ],
)
def test_live_coverage_follows_the_live_loop_rule(kw, symbol, flags, expected):
    args = {"held": False, "in_snapshot": False, "in_watchlist": False, **flags}
    assert live_coverage(_def(**kw), symbol, blend_id="blend", **args) == expected


async def test_a_failed_watchlist_drain_marks_the_owners_undecided_pairs(evaluation_pg):
    await _session(evaluation_pg, ["AAPL", "MSFT"], held=("MSFT",))
    await seed_strategy(evaluation_pg, "u1", "S1", _definition(), live_enabled=True)
    for sym in ("AAPL", "MSFT"):
        await seed_result(evaluation_pg, "u1", "S1", sym, S)
    await _parity(evaluation_pg, portfolio=_portfolio(error=RuntimeError("down")))
    t = (await _report(evaluation_pg))["transitions"]
    assert t["not_comparable"]["drain"] == 1
    assert t["match"] == 1


async def test_candidates_need_an_active_live_strategy_and_live_coverage(evaluation_pg):
    await _session(evaluation_pg, ["AAPL", "TSLA"])
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=["AAPL"]), live_enabled=True
    )
    await seed_strategy(
        evaluation_pg, "u1", "S2", _definition(allowlist=["AAPL"]), active=False, live_enabled=True
    )
    await seed_strategy(
        evaluation_pg, "u1", "blend", _definition(allowlist=["AAPL"]), live_enabled=True
    )
    for strategy, sym in (("S1", "TSLA"), ("S2", "AAPL"), ("blend", "AAPL")):
        await seed_result(evaluation_pg, "u1", strategy, sym, S)
    await _parity(evaluation_pg)
    t = (await _report(evaluation_pg))["transitions"]
    assert t["new_only"] == 3
    assert t["aligned"] == 0


def test_readiness_equality_uses_a_relative_tolerance():
    base = _trace("AAPL", conviction=1.0, lhs=1.0)
    assert readiness_equal(base, _trace("AAPL", conviction=1.0 + 1e-12, lhs=1.0 + 1e-12))
    assert not readiness_equal(base, _trace("AAPL", conviction=1.0 + 1e-6))
    assert not readiness_equal(base, _trace("AAPL", lhs=1.0 + 1e-6, conviction=1.0))
    assert not readiness_equal(base, _trace("AAPL", passing=0, conviction=1.0))
    other = _trace("AAPL", conviction=1.0)
    other["conditions"][0]["fn"] = "gt"
    assert not readiness_equal(base, other)
    assert readiness_equal({}, {})


def test_ac5_ac6_threshold_uses_the_relative_tolerance():
    assert evaluation_parity.PARITY_TOLERANCE == 1e-8
    near, far = _trace("AAPL"), _trace("AAPL")
    near["conditions"][0]["threshold"] = 216.67614999999998
    far["conditions"][0]["threshold"] = 216.67615
    assert readiness_equal(near, far) is True
    near["conditions"][0]["threshold"] = 216.676
    far["conditions"][0]["threshold"] = 216.677
    assert readiness_equal(near, far) is False


def test_readiness_equal_ignores_the_input_identity():
    x = _trace("AAPL")
    other = {**x, IDENTITY_KEY: {"P": {"digest": "d", "last_epoch": 1, "last_close": 1.0}}}
    assert readiness_equal(x, other) is True


def test_classify_transition_buckets():
    row = {"decision": "neither", "in_position": False, "inputs_differ": False, "failure": None}
    none = {
        "last_entry_at": None,
        "last_exit_at": None,
        "entry_session": None,
        "exit_session": None,
    }
    assert classify_transition(row, none, "covered", S) == ("match", None)
    entered = {**row, "decision": "entry", "in_position": True}
    assert classify_transition(entered, none, "covered", S) == ("mismatch", None)
    live_entry = {**none, "last_entry_at": BAR_TIME, "entry_session": S}
    assert classify_transition(entered, live_entry, "covered", S) == ("match", None)
    assert classify_transition(row, none, "undecidable", S) == ("not_comparable", "membership")
    assert classify_transition(row, none, "drain", S) == ("not_comparable", "drain")
    assert classify_transition(row, none, "not_covered", S) == ("new_only", None)
    held = {
        **none,
        "last_entry_at": BAR_TIME - timedelta(days=3),
        "entry_session": S - timedelta(days=3),
    }
    assert classify_transition(row, held, "covered", S) == ("carried", None)
    assert classify_transition(entered, held, "covered", S) == ("reconverged", None)
    exited = {**row, "decision": "exit", "in_position": False}
    assert classify_transition(exited, held, "covered", S) == ("mismatch", None)


async def test_the_report_carries_boot_restart_and_truncation(evaluation_pg, monkeypatch):
    symbols = [f"T{i}" for i in range(5)]
    await _session(evaluation_pg, symbols)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=symbols), live_enabled=True
    )
    for sym in symbols:
        await seed_result(evaluation_pg, "u1", "S1", sym, S)
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_parity (session_date, report) VALUES ($1, $2::jsonb)",
        S - timedelta(days=1),
        json.dumps({"booted_at": "2026-11-20T00:00:00+00:00"}),
    )
    monkeypatch.setattr(evaluation_parity, "PARITY_PAGE", 2)

    class Job(StageJob):
        async def after_block(self):
            if len(self.blocks) == 2:
                monkeypatch.setattr(evaluation_parity, "PARITY_BUDGET_S", 0)

    await _parity(evaluation_pg, job=_job(evaluation_pg, cls=Job))
    report = await _report(evaluation_pg)
    assert report["truncated"] is True
    assert report["booted_at"] == BOOT.isoformat()
    assert report["restarted_since_prev_report"] is True
    assert report["transitions"]["match"] == 2


async def test_each_watchlist_drain_carries_the_owner_and_one_trace(evaluation_pg):
    await _session(evaluation_pg, ["AAPL"], users=("u1", "u2"))
    for user in ("u1", "u2"):
        await seed_strategy(evaluation_pg, user, "S1", _definition(), live_enabled=True)
        await seed_result(evaluation_pg, user, "S1", "AAPL", S)
    portfolio = _portfolio(["AAPL"])
    await _parity(evaluation_pg, portfolio=portfolio)
    calls = portfolio.of("ListWatchlists")
    assert [dict(c[2])["x-user-id"] for c in calls] == ["u1", "u2"]
    assert all("x-internal-caller" not in dict(c[2]) for c in calls)
    assert len({dict(c[2])["x-trace-id"] for c in calls}) == 1
    assert (await _report(evaluation_pg))["transitions"]["match"] == 2


async def test_the_switch_off_writes_nothing(evaluation_pg, caplog):
    await _session(evaluation_pg, ["AAPL"])
    with caplog.at_level(logging.INFO):
        result, _ = await _parity(evaluation_pg, settings=_settings(enabled=False))
    assert result == Succeeded()
    assert await _report(evaluation_pg) is None
    assert not _log_lines(caplog, "evaluation parity")


async def test_the_counter_adds_the_report_counts_once(evaluation_pg, metric_reader):
    symbols = ["AAPL", "MSFT", "TSLA"]
    await _session(evaluation_pg, symbols)
    await seed_strategy(
        evaluation_pg, "u1", "S1", _definition(allowlist=symbols), live_enabled=True
    )
    for i, sym in enumerate(symbols):
        fields = {"decision": "entry", "in_position": True} if i == 0 else {}
        await seed_result(evaluation_pg, "u1", "S1", sym, S, **fields)
    await _parity(evaluation_pg)
    await _parity(evaluation_pg)
    sums = metric_sum(
        metric_reader, "analysis.evaluation.parity", aspect="transition", result="match"
    )
    assert sums == 2
    assert (
        metric_sum(
            metric_reader, "analysis.evaluation.parity", aspect="transition", result="mismatch"
        )
        == 1
    )
