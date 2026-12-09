"""Feature 385 opportunity parity aspect (design § 5a, § 5c)."""

import asyncio
import json
import logging
from datetime import UTC, date, datetime, timedelta

import pytest
from gen.analysis.v1 import analysis_pb2

from app.engine.job_graph import JobGraphSettings
from app.engine.legacy_opportunity_port import LegacyOpportunityPort, Observation
from app.engine.projection_opportunities import ProjectionRow
from app.handlers.servicer import _definition_fingerprint
from app.jobs import evaluation_legacy_opportunity as module
from app.jobs.evaluation import LEGACY_OPPORTUNITY_KIND
from app.jobs.evaluation_legacy_opportunity import (
    OpportunityTotals,
    _legacy_session,
    classify_user,
    make_legacy_opportunity_handler,
)
from app.repositories.opportunities import OpportunitiesRepository
from app.repositories.opportunity_compute_state import OpportunityComputeStateRepository
from app.repositories.strategies import StrategiesRepository
from tests import test_telemetry
from tests.conftest import (
    _MIGRATIONS_DIR,
    StageJob,
    seed_result,
    seed_session,
    seed_strategy,
    snapshot_watcher,
)
from tests.test_live_loop_telemetry import metric_sum
from tests.test_opportunity_rotation import _SHORTFALL, POOL, _live_strats, _rotation_svc

metric_reader = test_telemetry.metric_reader

S = date(2026, 12, 16)
EPOCH = int(datetime(2026, 12, 16, 5, tzinfo=UTC).timestamp())
FIRST_BAR = datetime(2025, 11, 12, 5, tzinfo=UTC)
DONE = datetime(2026, 12, 16, 22, tzinfo=UTC)
ENTER = analysis_pb2.OPPORTUNITY_ACTION_TAG_ENTER
ADD = analysis_pb2.OPPORTUNITY_ACTION_TAG_ADD


# ── pure classifier ──────────────────────────────────────────────────────────────


def _obs(**kw):
    fields = {
        "signal_symbols": frozenset(),
        "best_signal": {},
        "held": frozenset(),
        "bindings": frozenset(),
        "live_by_symbol_capped": {},
        "pool": (),
        "chunk": (),
        "range_start": int(FIRST_BAR.timestamp()) - 3600,
        "session_end_seconds": EPOCH,
        "drain_degraded": False,
    }
    fields.update(kw)
    return Observation(**fields)


def _proj(strategy_id, symbol, user_id="u1", **kw):
    fields = {
        "user_id": user_id,
        "strategy_id": strategy_id,
        "symbol": symbol,
        "session_date": S.isoformat(),
        "action": ENTER,
        "conviction": 0.5,
        "passing_conditions": 1,
        "total_conditions": 2,
        "readiness": {"conditions": [{"fn": ">"}]},
        "muted": False,
        "provenance": (),
        "signal_confidence": None,
        "best_direction": "",
        "thesis": "",
        "blend_unverified": False,
        "held": False,
        "failure": None,
        "defer_reason": None,
        "def_fingerprint": "fp",
        "first_bar_time": FIRST_BAR,
        "bar_epoch": EPOCH,
        "from_fallback": False,
    }
    fields.update(kw)
    return ProjectionRow(**fields)


def _legacy(strategy_id, symbol, user_id="u1", **kw):
    row = {
        "opportunity_key": f"{user_id}|{symbol}|{strategy_id}",
        "symbol": symbol,
        "strategy_id": strategy_id,
        "action": ENTER,
        "conviction": 0.5,
        "readiness_json": {"passing_conditions": 1, "total_conditions": 2},
        "provenance": ["live_strategy"],
    }
    row.update(kw)
    return row


def _strategy(*, active=True, live=True, created_at=None, fingerprint="fp"):
    return {
        "active": active,
        "live_enabled": live,
        "created_at": created_at or datetime(2026, 1, 1, tzinfo=UTC),
        "fingerprint": fingerprint,
    }


def _classify(legacy, projection, obs=None, *, status="ok", strategies=None, **snapshot):
    return classify_user(
        "u1",
        status,
        legacy,
        projection,
        obs or _obs(),
        strategies=strategies or {"s1": _strategy()},
        held=snapshot.get("held", set()),
        bindings=snapshot.get("bindings", set()),
        signal_symbols=snapshot.get("signals", set()),
        done_at=DONE,
    )


def _report(*results, truncated=False):
    totals = OpportunityTotals()
    for r in results:
        totals.add("ok", r)
    return totals.report(S, truncated=truncated, signals_truncated=[])


def test_ac21_unattributed_and_non_live_bindings_sit_outside_the_ratio():
    symbols = [f"S{i:02d}" for i in range(60)]
    legacy = [_legacy("s1", s) for s in symbols]
    legacy += [_legacy("", f"U{i}") for i in range(5)]
    legacy += [_legacy("rsi-dip", s, provenance=["watchlist"]) for s in ("AMD", "IBM")]
    projection = [_proj("s1", s) for s in symbols] + [_proj("rsi-dip", s) for s in ("AMD", "IBM")]
    obs = _obs(bindings=frozenset({("AMD", "rsi-dip"), ("IBM", "rsi-dip")}))
    strategies = {"s1": _strategy(), "rsi-dip": _strategy(live=False)}

    report = _report(_classify(legacy, projection, obs, strategies=strategies))

    assert report["denominator"] == 60
    assert report["legacy"]["unattributed"] == 5
    assert report["legacy"]["changed.binding_not_live"] == 2
    assert report["add_up"] is True and report["counts"] is True
    assert report["per_strategy"] == {"u1/s1": 60}
    assert report["per_fn"] == {">": 60}


def test_ac22_an_action_only_difference_is_compared_and_changed():
    result = _classify([_legacy("s1", "AAPL", action=ADD)], [_proj("s1", "AAPL")])

    assert (result.legacy["compared"], result.changed_action, result.mismatches) == (1, 1, 0)


def test_a_field_difference_is_an_unexplained_mismatch():
    result = _classify([_legacy("s1", "AAPL", conviction=0.6)], [_proj("s1", "AAPL")])

    report = _report(result)
    assert (report["mismatches"], report["unexplained"]) == (1, 1)
    assert report["details"][0]["legacy"]["conviction"] == 0.6
    assert report["counts"] is False


def _keys(value):
    if isinstance(value, dict):
        return set(value) | {k for v in value.values() for k in _keys(v)}
    if isinstance(value, list):
        return {k for v in value for k in _keys(v)}
    return set()


def test_ac7_conviction_noise_within_the_tolerance_is_compared():
    result = _classify(
        [_legacy("s1", "RHP", conviction=0.8722605736685058)],
        [_proj("s1", "RHP", conviction=0.872260572156325)],
    )

    assert result.mismatches == 0
    assert result.legacy["compared"] == 1
    assert "not_comparable.bar" not in _keys(_report(result))


def test_ac8_a_conviction_difference_above_the_tolerance_is_a_mismatch():
    result = _classify(
        [_legacy("s1", "RHP", conviction=0.8722)], [_proj("s1", "RHP", conviction=0.8730)]
    )

    report = _report(result)
    assert report["mismatches"] == 1
    assert report["counts"] is False


def test_ac23_buckets_that_do_not_add_up_fail_the_report(caplog):
    totals = OpportunityTotals()
    totals.add("ok", _classify([_legacy("s1", "AAPL")], [_proj("s1", "AAPL")]))
    totals.legacy_rows += 1
    with caplog.at_level(logging.WARNING):
        report = totals.report(S, truncated=False, signals_truncated=[])

    assert report["counts"] is False and report["add_up"] is False
    (line,) = [r.getMessage() for r in caplog.records if "do not add up" in r.getMessage()]
    assert "session=2026-12-16" in line and "side=legacy" in line and "off_by=-1" in line


def test_ac30_a_projection_row_paired_with_a_legacy_marker():
    legacy = [_legacy("sma-cross", "AMD", provenance=["watchlist", "unavailable"], conviction=0.0)]
    strategies = {"sma-cross": _strategy()}

    result = _classify(legacy, [_proj("sma-cross", "AMD")], strategies=strategies)

    assert result.legacy["markers"] == 1 and result.projection["paired_with_marker"] == 1
    assert _report(result)["add_up"] is True


def test_a_held_evaluation_failed_legacy_row_is_compared():
    legacy = [_legacy("s1", "AAPL", provenance=["position", "evaluation_failed"])]
    obs = _obs(held=frozenset({"AAPL"}))

    result = _classify(legacy, [_proj("s1", "AAPL", held=True)], obs)

    assert result.legacy["compared"] == 1


def test_ac36_a_deferred_projection_row_is_projection_unevaluated_in_the_ratio():
    projection = [_proj("sma-cross", "NVDA", failure="deferred", defer_reason="budget")]
    result = _classify(
        [_legacy("sma-cross", "NVDA")], projection, strategies={"sma-cross": _strategy()}
    )

    report = _report(result)
    assert report["legacy"]["not_comparable.projection_unevaluated"] == 1
    assert report["projection"]["not_comparable.projection_unevaluated"] == 1
    assert report["denominator"] == 1


def test_a_fallback_projection_row_is_not_comparable_fallback():
    result = _classify([_legacy("s1", "AAPL")], [_proj("s1", "AAPL", from_fallback=True)])

    assert result.legacy["not_comparable.fallback"] == 1


def test_ac37_a_legacy_only_row_without_explanation_is_membership():
    result = _classify([_legacy("rsi-dip", "IBM")], [], strategies={"rsi-dip": _strategy()})

    report = _report(result)
    assert report["legacy"]["legacy_only.membership"] == 1 and report["denominator"] == 1


def test_a_legacy_only_binding_to_an_inactive_strategy_is_unevaluable():
    obs = _obs(bindings=frozenset({("IBM", "old")}))
    result = _classify(
        [_legacy("old", "IBM")],
        [],
        obs,
        strategies={"old": _strategy(active=False)},
        bindings={("IBM", "old")},
    )

    assert result.legacy["legacy_only.binding_unevaluable"] == 1


def test_a_changed_definition_is_not_comparable():
    result = _classify(
        [_legacy("s1", "AAPL")],
        [_proj("s1", "AAPL")],
        strategies={"s1": _strategy(fingerprint="new")},
    )

    assert result.legacy["not_comparable.definition"] == 1
    assert result.projection["not_comparable.definition"] == 1


def test_ac49_a_position_bought_after_the_snapshot_is_held_changed():
    obs = _obs(held=frozenset({"TSLA"}))
    result = _classify(
        [_legacy("sma-cross", "TSLA")],
        [_proj("sma-cross", "TSLA", held=False)],
        obs,
        strategies={"sma-cross": _strategy()},
    )

    report = _report(result)
    assert report["legacy"]["not_comparable.held_changed"] == 1
    assert report["projection"]["not_comparable.held_changed"] == 1
    assert report["denominator"] == 0


def test_ac50_a_carried_live_only_row_is_rotation_carried():
    carried = _legacy("macd-x", "AMD", computed_at=datetime(2026, 12, 15, tzinfo=UTC))
    result = _classify([carried], [], strategies={"macd-x": _strategy()})

    report = _report(result)
    assert report["legacy"]["not_comparable.rotation_carried"] == 1 and report["denominator"] == 0


def test_ac55_a_signal_missing_from_the_snapshot_is_signal_snapshot_diff():
    obs = _obs(signal_symbols=frozenset({"PLTR"}))
    result = _classify(
        [_legacy("sig-follow", "PLTR")], [], obs, strategies={"sig-follow": _strategy()}
    )

    report = _report(result)
    assert report["legacy"]["legacy_only.signal_snapshot_diff"] == 1
    assert report["denominator"] == 0


def test_ac56_a_binding_added_after_the_snapshot_is_binding_changed():
    obs = _obs(bindings=frozenset({("SNOW", "sma-cross")}))
    result = _classify(
        [_legacy("sma-cross", "SNOW")], [], obs, strategies={"sma-cross": _strategy()}
    )

    report = _report(result)
    assert report["legacy"]["legacy_only.binding_changed"] == 1 and report["denominator"] == 0


def test_ac57_a_strategy_created_after_the_run_is_strategy_after_run():
    late = _strategy(created_at=datetime(2026, 12, 16, 22, 30, tzinfo=UTC))
    result = _classify([_legacy("new-strat", "AAPL")], [], strategies={"new-strat": late})

    report = _report(result)
    assert report["legacy"]["legacy_only.strategy_after_run"] == 1 and report["denominator"] == 0


def test_ac58_projection_only_rows_from_held_and_binding_changes():
    projection = [
        _proj("sma-cross", "CRM", held=True),
        _proj("sma-cross", "ORCL"),
    ]
    result = _classify(
        [],
        projection,
        strategies={"sma-cross": _strategy()},
        held={"CRM"},
        bindings={("ORCL", "sma-cross")},
    )

    report = _report(result)
    assert report["projection"]["projection_only.held_changed"] == 1
    assert report["projection"]["projection_only.binding_changed"] == 1
    assert report["denominator"] == 0


def test_ac59_a_legacy_compute_without_bars_is_legacy_session():
    projection = [_proj("s1", "AAPL")]
    assert _legacy_session(_obs(session_end_seconds=0), projection, S) is True
    assert _legacy_session(_obs(), projection, S) is False

    result = _classify([_legacy("s1", "AAPL")], projection, status="legacy_session")
    report = _report(result)
    assert report["projection"]["not_comparable.legacy_session"] == 1
    assert report["legacy_rows"] == 0 and report["denominator"] == 0


def test_ac62_a_strategy_beyond_the_live_cap_is_uncapped_live():
    ids = [f"s{i}" for i in range(1, 7)]
    obs = _obs(live_by_symbol_capped={"AAPL": tuple(ids[:5])})
    result = _classify([], [_proj("s6", "AAPL")], obs, strategies={i: _strategy() for i in ids})

    assert result.projection["projection_only.uncapped_live"] == 1


def test_ac63_a_live_only_symbol_outside_the_chunk_is_rotation_not_due():
    pool = tuple(sorted([f"P{i:02d}" for i in range(29)] + ["ZM"]))
    obs = _obs(pool=pool, chunk=tuple(s for s in pool if s != "ZM")[:20])
    result = _classify([], [_proj("s1", "ZM")], obs)

    assert result.projection["projection_only.rotation_not_due"] == 1


def test_ac64_an_unexplained_projection_only_row_is_other():
    result = _classify([], [_proj("sma-cross", "QQQ")], strategies={"sma-cross": _strategy()})

    report = _report(result)
    assert report["projection"]["projection_only.other"] == 1 and report["add_up"] is True


def test_projection_only_blend_unverified_wins_and_is_counted_once():
    result = _classify([], [_proj("blend", "XOM", blend_unverified=True, held=True)])

    assert result.projection["projection_only.blend_unverified"] == 1
    assert result.blend_unverified == 1


def test_ac66_a_legacy_window_starting_after_the_first_bar_is_legacy_session():
    first = datetime(2025, 11, 11, 21, tzinfo=UTC)
    late_start = int(datetime(2025, 11, 12, 2, 30, tzinfo=UTC).timestamp())
    projection = [_proj("s1", "AAPL", first_bar_time=first)]

    assert _legacy_session(_obs(range_start=late_start), projection, S) is True


# ── handler (real PostgreSQL) ─────────────────────────────────────────────────────


def _settings(enabled=True):
    return JobGraphSettings(snapshot_watcher(**{"pipeline.evaluation_enabled": enabled}))


def _cfg():
    return snapshot_watcher(**{"engine.fundamentals_blend_strategy_id": "blend"})


class FakePort:
    """A legacy port answering per user; ``slow`` users sleep, ``clock`` advances per call."""

    def __init__(self, answers, *, slow=(), clock=None, step=0.0):
        self.answers, self.slow, self.clock, self.step = answers, set(slow), clock, step
        self.calls = []

    async def compute_legacy(self, user_id, trace):
        self.calls.append(user_id)
        if self.clock is not None:
            self.clock[0] += self.step
        if user_id in self.slow:
            await asyncio.sleep(1)
        return self.answers[user_id]


def _job(pool):
    return StageJob(pool, kind=LEGACY_OPPORTUNITY_KIND, subject="global", epoch=S.isoformat())


async def _run(pool, port, *, settings=None, **kw):
    handler = make_legacy_opportunity_handler(settings or _settings(), port=port, cfg=_cfg(), **kw)
    return await handler(_job(pool))


async def _rows(pool):
    rows = await pool.fetch(
        "SELECT aspect, counts, report FROM analysis.evaluation_legacy_parity "
        "WHERE session_date = $1 ORDER BY aspect",
        S,
    )
    return {r["aspect"]: (r["counts"], json.loads(r["report"])) for r in rows}


async def _seed(pool, users=("u1",)):
    """One bound, evaluated AAPL pair per user and the matching legacy answer."""
    await seed_session(
        pool,
        S,
        users=list(users),
        universe=[(u, "AAPL", False) for u in users],
        bars=["AAPL"],
        eval_done_age_s=60,
        eval_closed=True,
    )
    answers = {}
    for u in users:
        await seed_strategy(pool, u, "s1", {}, live_enabled=True)
        await pool.execute(
            "INSERT INTO analysis.data_stage_bindings VALUES ($1, $2, 'AAPL', 's1')", S, u
        )
        await seed_result(
            pool,
            u,
            "s1",
            "AAPL",
            S,
            def_fingerprint=_definition_fingerprint({}),
            entry_readiness={"conviction": 0.5, "passing_conditions": 1, "total_conditions": 2},
        )
        row = _legacy("s1", "AAPL", user_id=u, provenance=["watchlist"])
        answers[u] = ([row], _obs(bindings=frozenset({("AAPL", "s1")})))
    return answers


@pytest.mark.real_pg
async def test_ac43_evaluation_off_writes_nothing(evaluation_pg):
    answers = await _seed(evaluation_pg)

    await _run(evaluation_pg, FakePort(answers), settings=_settings(enabled=False))

    assert await _rows(evaluation_pg) == {}


@pytest.mark.real_pg
async def test_ac44_a_retry_writes_only_the_missing_opportunity_row(evaluation_pg):
    answers = await _seed(evaluation_pg)
    await evaluation_pg.execute(
        "INSERT INTO analysis.evaluation_legacy_parity (session_date, aspect, counts, report) "
        "VALUES ($1, 'readiness', true, '{\"kept\": 1}')",
        S,
    )

    await _run(evaluation_pg, FakePort(answers))
    await _run(evaluation_pg, FakePort(answers))

    rows = await _rows(evaluation_pg)
    assert rows["readiness"] == (True, {"kept": 1})
    counts, report = rows["opportunity"]
    assert report["compared"] == 1 and report["mismatches"] == 0
    assert report["counts"] is counts is False  # fewer than 50 compared


@pytest.mark.real_pg
async def test_ac52_a_timed_out_user_is_compute_failed_and_the_next_is_compared(
    evaluation_pg, monkeypatch
):
    answers = await _seed(evaluation_pg, users=("u2", "u3"))
    monkeypatch.setattr(module, "PER_USER_COMPUTE_S", 0.05)

    await _run(evaluation_pg, FakePort(answers, slow={"u2"}))

    _counts, report = (await _rows(evaluation_pg))["opportunity"]
    assert report["projection"]["not_comparable.compute_failed"] == 1
    assert report["compared"] == 1
    assert report["users"] == {"compute_failed": 1, "ok": 1}


@pytest.mark.real_pg
async def test_ac67_a_degraded_drain_is_compute_failed_not_drift(evaluation_pg):
    answers = await _seed(evaluation_pg)
    rows, _obs_ok = answers["u1"]
    answers["u1"] = (rows, _obs(drain_degraded=True, signal_symbols=frozenset({"AAPL"})))

    await _run(evaluation_pg, FakePort(answers))

    _counts, report = (await _rows(evaluation_pg))["opportunity"]
    assert report["projection"] == {"not_comparable.compute_failed": 1}
    assert report["legacy"] == {}


@pytest.mark.real_pg
async def test_ac60_a_retry_outside_the_window_writes_nothing(evaluation_pg, caplog):
    answers = await _seed(evaluation_pg)
    closed_at = await evaluation_pg.fetchval(
        "SELECT closed_at FROM analysis.evaluation_runs WHERE session_date = $1", S
    )
    late = closed_at + timedelta(hours=3, minutes=20)

    with caplog.at_level(logging.WARNING):
        await _run(evaluation_pg, FakePort(answers), utc_now=lambda: late)

    assert await _rows(evaluation_pg) == {}
    skips = [r for r in caplog.records if "legacy parity skipped: outside window" in r.getMessage()]
    assert len(skips) == 1 and "aspect=opportunity" in skips[0].getMessage()


@pytest.mark.real_pg
async def test_ac61_a_self_stopped_run_is_final_and_does_not_count(evaluation_pg):
    answers = await _seed(evaluation_pg, users=("u1", "u2", "u3"))
    clock = [0.0]
    port = FakePort(answers, clock=clock, step=360.0)

    await _run(evaluation_pg, port, monotonic=lambda: clock[0])
    await _run(evaluation_pg, port, monotonic=lambda: clock[0])

    counts, report = (await _rows(evaluation_pg))["opportunity"]
    assert port.calls == ["u1", "u2"]
    assert report["truncated"] is True and counts is False
    assert report["compared"] == 2


@pytest.mark.real_pg
async def test_ac15_a_blend_unverified_projection_row_is_counted(evaluation_pg, metric_reader):
    await seed_session(
        evaluation_pg, S, users=["u1"], universe=[], bars=[], eval_closed=True, eval_done_age_s=60
    )
    await evaluation_pg.execute(
        "UPDATE analysis.data_stage_users SET signals_truncated = true "
        "WHERE session_date = $1 AND user_id = 'system'",
        S,
    )
    await seed_strategy(evaluation_pg, "u1", "blend", {}, live_enabled=True)
    await seed_result(evaluation_pg, "u1", "blend", "XOM", S)

    await _run(evaluation_pg, FakePort({"u1": ([], _obs())}))

    assert metric_sum(metric_reader, "analysis.opportunity.blend_unverified") == 1
    _counts, report = (await _rows(evaluation_pg))["opportunity"]
    assert report["projection"]["projection_only.blend_unverified"] == 1
    assert report["signals_truncated"] == ["system"]


# ── AC-48: the in-process legacy compute writes nothing (real PostgreSQL) ───────


async def _opportunity_tables(pool):
    for prefix in ("011", "024", "025", "023", "030"):
        (mig,) = sorted(_MIGRATIONS_DIR.glob(f"{prefix}_*.up.sql"))
        await pool.execute(mig.read_text())


async def _dump(pool):
    opportunities = await pool.fetch(
        "SELECT * FROM analysis.opportunities WHERE user_id = 'u1' ORDER BY opportunity_key"
    )
    state = await pool.fetch(
        "SELECT * FROM analysis.opportunity_compute_state WHERE user_id = 'u1'"
    )
    return [tuple(r) for r in opportunities], [tuple(r) for r in state]


@pytest.mark.real_pg
async def test_ac48_the_legacy_compute_at_close_writes_nothing(evaluation_pg, caplog):
    pool = evaluation_pg
    await pool.execute(
        "DROP TABLE IF EXISTS analysis.opportunities, analysis.opportunity_compute_state"
    )
    await _opportunity_tables(pool)
    await seed_session(
        pool, S, users=["u1"], universe=[], bars=[], eval_closed=True, eval_done_age_s=60
    )
    svc = _rotation_svc(cycle_days=1)
    for row in _live_strats(POOL):
        await seed_strategy(
            pool,
            "u1",
            row["strategy_id"],
            row["definition_json"],
            live_enabled=True,
            created_at=row["created_at"],
        )
    svc._strategies_repo = StrategiesRepository(pool)
    svc._opportunities_repo = OpportunitiesRepository(pool)
    svc._opportunity_compute_state_repo = OpportunityComputeStateRepository(pool)
    await pool.execute(
        "INSERT INTO analysis.opportunity_compute_state (user_id, valid_until, live_only_cursor) "
        "VALUES ('u1', now() + interval '1 day', 'MSFT')"
    )
    await pool.execute(
        "INSERT INTO analysis.opportunities (user_id, opportunity_key, symbol, strategy_id, "
        "action, conviction, provenance, valid_until, computed_at) VALUES "
        "('u1', 'u1|NVDA|squeeze_breakout_trend', 'NVDA', 'squeeze_breakout_trend', 1, 0.4, "
        "'[\"live_strategy\"]', now() + interval '1 day', now() - interval '1 hour'), "
        "('u1', 'u1|AAPL|dip_buyer_vol_stop', 'AAPL', 'dip_buyer_vol_stop', 1, 0.2, "
        "'[\"watchlist\"]', now() + interval '1 day', now() - interval '1 hour')"
    )
    before = await _dump(pool)

    with caplog.at_level(logging.INFO, logger="app.handlers.servicer"):
        await _run(pool, LegacyOpportunityPort(svc))

    assert await _dump(pool) == before
    assert not [r for r in caplog.records if _SHORTFALL in r.getMessage()]
    assert "opportunity" in await _rows(pool)
