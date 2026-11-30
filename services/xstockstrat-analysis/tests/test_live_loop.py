"""
Unit tests for the LiveEvaluationLoop (feature 048-live-strategy-alert-engine).

Covers edge-triggered alerting (FR-4), the FR-6 no-trading safety guard, alert
throttling (FR-3), and per-(strategy, symbol) isolation (FR-8).
"""

import inspect
import logging
import time
from datetime import UTC, datetime, timedelta
from types import SimpleNamespace
from unittest.mock import AsyncMock, MagicMock, call

import pytest
from gen.analysis.v1 import analysis_pb2
from gen.common.v1 import common_pb2
from gen.marketdata.v1 import marketdata_pb2

import app.engine.live_loop as live_loop_module
from app.engine.live_loop import LiveEvaluationLoop
from app.services.evaluator import FormulaExecutionError
from tests.conftest import admit_all_cutoff, snapshot_watcher

# Fixed default bar time; feature 069 made _eval_pair read bars[-1].time, so the mock bar must
# carry a real, tz-aware protobuf Timestamp (an object() stub has no .time).
_DEFAULT_BAR_DT = datetime(2026, 1, 1, tzinfo=UTC)


def _bar_at(dt: datetime):
    """A real marketdata Bar whose ``time`` is ``dt`` (tz-aware)."""
    bar = marketdata_pb2.Bar(symbol="AAPL", close=100.0)
    bar.time.FromDatetime(dt)
    return bar


def _make_loop(cooldowns_repo=None) -> LiveEvaluationLoop:
    cfg = MagicMock()
    cfg.get_int = MagicMock(side_effect=lambda key, default=0: default)
    # feature 116: get_int_present (not get_int) resolves exit_cooldown_days' platform default.
    cfg.get_int_present = MagicMock(side_effect=lambda key, default: default)
    loop = LiveEvaluationLoop(
        config_watcher=cfg,
        db_pool=AsyncMock(),
        marketdata_stub=AsyncMock(),
        ingest_stub=AsyncMock(),
        notify_stub=AsyncMock(),
        ledger_stub=AsyncMock(),
        evaluator=AsyncMock(),
        cooldowns_repo=cooldowns_repo,
        cutoff=admit_all_cutoff(),
    )
    # feature 224: the loop evaluates via a per-owner clone; the mock clones to itself.
    loop._evaluator.for_owner = MagicMock(return_value=loop._evaluator)
    loop._marketdata.GetBars = AsyncMock(
        return_value=SimpleNamespace(bars=[_bar_at(_DEFAULT_BAR_DT)])
    )
    loop._notify.EmitAlert = AsyncMock(return_value=MagicMock())
    loop._ledger.AppendEvent = AsyncMock(return_value=MagicMock())
    return loop


def _decision(entry: bool, exit_: bool, conviction: float = 1.0):
    return SimpleNamespace(entry=entry, exit=exit_, conviction=conviction)


class TestLiveEvaluationLoopStateTracking:
    @pytest.mark.asyncio
    async def test_entry_exit_edge_triggered(self):
        loop = _make_loop()
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")

        # 1. Entry transition (False → True) fires one alert.
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        await loop._eval_pair(defn, "AAPL", throttle=0)
        assert loop._notify.EmitAlert.await_count == 1

        # 2. Steady-state (still entry, already in position) fires nothing.
        await loop._eval_pair(defn, "AAPL", throttle=0)
        assert loop._notify.EmitAlert.await_count == 1

        # 3. Exit transition (True → False) fires the second alert.
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        await loop._eval_pair(defn, "AAPL", throttle=0)
        assert loop._notify.EmitAlert.await_count == 2

    @pytest.mark.asyncio
    async def test_242_ac4_trigger_alert_targets_owner(self):
        """@AC-4: a live-loop strategy trigger alert is pushed to the strategy owner only."""
        loop = _make_loop()
        defn = analysis_pb2.StrategyDefinition(
            strategy_id="strat-1", user_id="user-42", display_name="S1"
        )
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        await loop._eval_pair(defn, "AAPL", throttle=0)
        req = loop._notify.EmitAlert.await_args.args[0]
        assert req.target_user_id == "user-42"
        assert req.category == "strategy"
        assert req.severity == live_loop_module.notify_pb2.ALERT_SEVERITY_WARNING
        assert req.title == "Strategy strat-1 entry on AAPL"

    @pytest.mark.asyncio
    async def test_no_bars_no_alert(self):
        loop = _make_loop()
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=[]))
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1")
        # feature 140 FR-6: an empty GetBars fires no alert AND signals the gap to _run_cycle.
        result = await loop._eval_pair(defn, "AAPL", throttle=0)
        loop._notify.EmitAlert.assert_not_called()
        assert result == live_loop_module._EVAL_NO_BARS


class TestLiveEvaluationLoopMissingDataLogging:
    """feature 140 FR-6: data-less live evaluations, previously silent, now emit one summarized
    WARN per cycle (not a per-pair flood)."""

    @pytest.mark.asyncio
    async def test_dataless_pairs_logged_once_per_cycle(self, caplog):
        loop = _make_loop()
        # resolve_universe: the explicit allowlist yields the {AAA, BBB} evaluation universe.
        loop._db.fetch = AsyncMock(
            return_value=[
                {
                    "strategy_id": "s1",
                    "user_id": "u1",
                    "display_name": "S1",
                    "active": True,
                    "live_enabled": True,
                    "definition_json": {"signal_params": {"symbols": ["AAA", "BBB"]}},
                }
            ]
        )
        # Both symbols come back with no bars (the gap FR-6 surfaces).
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=[]))

        with caplog.at_level(logging.WARNING, logger="app.engine.live_loop"):
            await loop._run_cycle()

        summaries = [
            r
            for r in caplog.records
            if r.levelno == logging.WARNING and "had no 1d bars this cycle" in r.getMessage()
        ]
        assert len(summaries) == 1, "expected exactly one summarized WARN for the whole cycle"
        msg = summaries[0].getMessage()
        assert "2/2" in msg  # both evaluated pairs were data-less
        assert "AAA" in msg and "BBB" in msg  # bounded sample names the pairs

    @pytest.mark.asyncio
    async def test_no_warn_when_all_pairs_have_bars(self, caplog):
        loop = _make_loop()  # default GetBars mock returns one bar
        loop._db.fetch = AsyncMock(
            return_value=[
                {
                    "strategy_id": "s1",
                    "user_id": "u1",
                    "display_name": "S1",
                    "active": True,
                    "live_enabled": True,
                    "definition_json": {"signal_params": {"symbols": ["AAA"]}},
                }
            ]
        )
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, False)])
        with caplog.at_level(logging.WARNING, logger="app.engine.live_loop"):
            await loop._run_cycle()
        assert not [r for r in caplog.records if "had no 1d bars this cycle" in r.getMessage()]


class TestLiveEvaluationLoopRequestShape:
    @pytest.mark.asyncio
    async def test_getbars_sends_canonical_string_and_enum(self):
        loop = _make_loop()
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, False)])
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")

        await loop._eval_pair(defn, "AAPL", throttle=0)

        called_req = loop._marketdata.GetBars.await_args.args[0]
        assert called_req.timeframe == "1d"
        assert called_req.timeframe_enum == common_pb2.Timeframe.TIMEFRAME_1DAY

    @pytest.mark.asyncio
    async def test_cycle_queries_getbars_for_every_universe_symbol(self):
        # feature 140 autonomous-freshness guard: the live loop must issue GetBars for EVERY symbol
        # it evaluates. That GetBars call is exactly what marks the symbol "warm" in marketdata, so
        # the always-on ingester keeps its daily bars fresh WITHOUT anyone opening a chart/portal.
        # If a refactor ever stopped the loop querying per symbol (e.g. batching or caching bars),
        # autonomous strategies would silently run on stale data — this test fails first.
        loop = _make_loop()
        loop._db.fetch = AsyncMock(
            return_value=[
                {
                    "strategy_id": "s1",
                    "user_id": "u1",
                    "display_name": "S1",
                    "active": True,
                    "live_enabled": True,
                    "definition_json": {"signal_params": {"symbols": ["AAA", "BBB"]}},
                }
            ]
        )
        loop._evaluator.evaluate = AsyncMock(return_value=[])  # no decisions → stop after fetch
        await loop._run_cycle()

        queried = {call.args[0].symbol for call in loop._marketdata.GetBars.await_args_list}
        assert queried == {"AAA", "BBB"}  # every universe symbol was queried → all get warmed
        # Every query targets the canonical 1d bars the ingester now refreshes (FR-2).
        assert all(
            call.args[0].timeframe == "1d" for call in loop._marketdata.GetBars.await_args_list
        )


class TestLiveEvaluationLoopThrottle:
    @pytest.mark.asyncio
    async def test_alert_suppressed_within_throttle(self):
        loop = _make_loop()
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1")
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        # Pretend an alert just fired for this pair.
        loop._last_alert_ts[("u1", "s1", "AAPL")] = time.monotonic()
        await loop._eval_pair(defn, "AAPL", throttle=10_000)
        loop._notify.EmitAlert.assert_not_called()


class TestLiveEvaluationLoopSafety:
    def test_no_trading_imports(self):
        src = inspect.getsource(live_loop_module)
        # FR-6: the loop never places orders / touches trading. feature 132 added a READ-ONLY
        # portfolio query (owner watchlist/held for universe resolution), so portfolio_pb2 is no
        # longer forbidden — but the trading write surface remains banned.
        for forbidden in ("trading_pb2", "TradingService", "PlaceOrder", "CreateOrder"):
            assert forbidden not in src, f"FR-6 violation: {forbidden} present in live_loop"


class TestLiveEvaluationLoopIsolation:
    @pytest.mark.asyncio
    async def test_one_pair_error_does_not_block_others(self):
        loop = _make_loop()
        # feature 132: universe now comes from resolve_universe — an explicit signal_params.symbols
        # allowlist yields the {AAA, BBB} evaluation universe (sorted → AAA, BBB).
        loop._db.fetch = AsyncMock(
            return_value=[
                {
                    "strategy_id": "s1",
                    "user_id": "u1",
                    "display_name": "S1",
                    "active": True,
                    "live_enabled": True,
                    "definition_json": {"signal_params": {"symbols": ["AAA", "BBB"]}},
                }
            ]
        )
        calls = []

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            calls.append(symbol)
            if symbol == "AAA":
                raise RuntimeError("boom")

        loop._eval_pair = fake_eval
        await loop._run_cycle()
        assert calls == ["AAA", "BBB"]  # BBB still evaluated despite AAA error

    @pytest.mark.asyncio
    async def test_formula_error_is_contained_by_the_loop(self):
        # feature 067: FormulaExecutionError is a plain Exception subclass, so the live
        # loop's existing broad `except Exception` already catches it and continues — no
        # new safety code (design § 5, confirm-only). A failing formula must not propagate
        # out of the cycle, and must leave _last_state untouched for the failed pair.
        loop = _make_loop()
        loop._db.fetch = AsyncMock(
            return_value=[
                {
                    "strategy_id": "s1",
                    "user_id": "u1",
                    "display_name": "S1",
                    "active": True,
                    "live_enabled": True,
                    "definition_json": {"signal_params": {"symbols": ["AAA", "BBB"]}},
                }
            ]
        )
        # Force the alert throttle to 0 so the healthy pair's entry alert is not suppressed.
        # (_run_cycle reads alert_throttle_seconds, default 300; on a freshly-booted host
        # time.monotonic() can be < 300, which would throttle the first-ever alert and make
        # the await_count assertion flaky — as it did on CI.)
        loop._cfg.get_int = MagicMock(
            side_effect=lambda key, default=0: (
                0 if key == "engine.alert_throttle_seconds" else default
            )
        )
        # The evaluator raises FormulaExecutionError for AAA, returns a clean entry for BBB.
        evaluated = []

        async def fake_evaluate(defn, bars, signals, benchmark_bars=None, fundamentals=None, *a):
            symbol = "AAA" if not evaluated else "BBB"
            evaluated.append(symbol)
            if symbol == "AAA":
                raise FormulaExecutionError("f-1", "boom")
            return [_decision(True, False)]

        loop._evaluator.evaluate = AsyncMock(side_effect=fake_evaluate)

        # Must not raise out of the cycle.
        await loop._run_cycle()

        # Both pairs attempted; the loop continued past the AAA formula error.
        assert evaluated == ["AAA", "BBB"]
        # The failed pair recorded no state; the healthy pair fired its entry alert.
        assert ("u1", "s1", "AAA") not in loop._last_state
        assert loop._last_state.get(("u1", "s1", "BBB")) is True
        assert loop._notify.EmitAlert.await_count == 1


class TestLiveEvaluationLoopCooldown:
    """Feature 069 — durable re-entry cooldown on the live path (FR-8) + backtest/live parity."""

    @pytest.mark.asyncio
    async def test_entry_suppressed_inside_cooldown_window(self):
        """AC-4: an in-window re-entry emits no alert / no state flip; after the window it does."""
        loop = _make_loop()
        defn = analysis_pb2.StrategyDefinition(
            strategy_id="s1", user_id="u1", display_name="S1"
        )  # unset → 31
        key = ("u1", "s1", "AAPL")
        last_exit = datetime(2026, 3, 1, tzinfo=UTC)
        loop._last_exit_at[key] = last_exit
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])

        # Bar 5 days after the exit → inside the 31-day window → suppressed.
        loop._marketdata.GetBars = AsyncMock(
            return_value=SimpleNamespace(bars=[_bar_at(last_exit + timedelta(days=5))])
        )
        await loop._eval_pair(defn, "AAPL", throttle=0)
        loop._notify.EmitAlert.assert_not_called()
        # feature 116: the replay-then-read step (this key's first-ever _eval_pair call) now
        # explicitly resolves and records _last_state[key] (False, matching the pre-116 default)
        # instead of leaving it absent — the gated entry attempt itself still writes nothing
        # further. Equivalent check to the old "key not in loop._last_state" for what actually
        # matters here: no transition was recorded.
        assert loop._last_state.get(key) is False

        # Bar 35 days after the exit → window elapsed → entry allowed.
        loop._marketdata.GetBars = AsyncMock(
            return_value=SimpleNamespace(bars=[_bar_at(last_exit + timedelta(days=35))])
        )
        await loop._eval_pair(defn, "AAPL", throttle=0)
        assert loop._notify.EmitAlert.await_count == 1
        assert loop._last_state[key] is True

    @pytest.mark.asyncio
    async def test_exit_persists_cooldown_via_repo(self):
        """An exit upserts the last-exit timestamp to the durable repo (bar time)."""
        repo = AsyncMock()
        loop = _make_loop(cooldowns_repo=repo)
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1")
        loop._last_state[("u1", "s1", "AAPL")] = True  # currently in position
        bar_dt = datetime(2026, 4, 1, tzinfo=UTC)
        # feature 116: mark this key as already-replayed so the replay-then-read step (which
        # would otherwise run on this key's first _eval_pair call and re-derive in_position from
        # an empty bars[:-1] window, clobbering the True just set above) is bypassed — this test
        # wants to exercise the transition logic directly, not replay reconstruction. Also seed
        # a known entry anchor — an unresolved one would correctly trigger the skip-until-known
        # guard (Step 11 tests that mechanism directly), which is not what this test is about.
        loop._replayed.add(("u1", "s1", "AAPL"))
        loop._last_entry_at[("u1", "s1", "AAPL")] = bar_dt - timedelta(days=1)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=[_bar_at(bar_dt)]))

        await loop._eval_pair(defn, "AAPL", throttle=0)
        repo.upsert_exit.assert_awaited_once()
        args = repo.upsert_exit.await_args.args
        assert args[0] == "u1" and args[1] == "s1" and args[2] == "AAPL" and args[3] == bar_dt

    @pytest.mark.asyncio
    async def test_exit_persists_even_when_alert_throttled(self):
        """R1: the cooldown clock starts on the exit fact even when the alert is throttled."""
        repo = AsyncMock()
        loop = _make_loop(cooldowns_repo=repo)
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1")
        loop._last_state[("u1", "s1", "AAPL")] = True
        bar_dt = datetime(2026, 4, 1, tzinfo=UTC)
        loop._replayed.add(("u1", "s1", "AAPL"))  # feature 116: bypass replay, see the sibling test
        loop._last_entry_at[("u1", "s1", "AAPL")] = bar_dt - timedelta(days=1)  # known entry anchor
        loop._last_alert_ts[("u1", "s1", "AAPL")] = time.monotonic()  # force throttle
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=[_bar_at(bar_dt)]))

        await loop._eval_pair(defn, "AAPL", throttle=10_000)
        loop._notify.EmitAlert.assert_not_called()  # alert throttled
        repo.upsert_exit.assert_awaited_once()  # but the cooldown still persisted

    @pytest.mark.asyncio
    async def test_write_cooldown_failure_never_propagates(self):
        """FR-8 best-effort: a DB write failure is swallowed and state still advances."""
        repo = AsyncMock()
        repo.upsert_exit = AsyncMock(side_effect=RuntimeError("db down"))
        loop = _make_loop(cooldowns_repo=repo)
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1")
        loop._last_state[("u1", "s1", "AAPL")] = True
        bar_dt = datetime(2026, 4, 1, tzinfo=UTC)
        # feature 116: bypass replay (see test_exit_persists_cooldown_via_repo) — without this,
        # replay would reset in_position to False on an empty bars[:-1] window, the exit branch
        # would never fire, and this test would pass without ever exercising the write-failure
        # path it claims to test (a false-positive green). Also seed a known entry anchor — an
        # unresolved one would correctly trigger the skip-until-known guard instead.
        loop._replayed.add(("u1", "s1", "AAPL"))
        loop._last_entry_at[("u1", "s1", "AAPL")] = bar_dt - timedelta(days=1)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=[_bar_at(bar_dt)]))
        await loop._eval_pair(defn, "AAPL", throttle=0)  # must not raise
        repo.upsert_exit.assert_awaited_once()  # the write was actually attempted (and failed)
        assert loop._last_state[("u1", "s1", "AAPL")] is False  # state still flipped

    @pytest.mark.asyncio
    async def test_restart_durability_via_hydrate(self):
        """AC-7: a fresh loop hydrated from the repo still suppresses an in-window re-entry."""
        last_exit = datetime(2026, 3, 1, tzinfo=UTC)
        repo = AsyncMock()
        repo.list_all = AsyncMock(
            return_value=[
                {"user_id": "u1", "strategy_id": "s1", "symbol": "AAPL", "last_exit_at": last_exit}
            ]
        )
        loop = _make_loop(cooldowns_repo=repo)  # simulates a restart — in-memory state empty
        await loop.hydrate_cooldowns()
        assert loop._last_exit_at[("u1", "s1", "AAPL")] == last_exit

        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1")
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        loop._marketdata.GetBars = AsyncMock(
            return_value=SimpleNamespace(bars=[_bar_at(last_exit + timedelta(days=5))])
        )
        await loop._eval_pair(defn, "AAPL", throttle=0)
        loop._notify.EmitAlert.assert_not_called()  # cooldown survived the "restart"

    @pytest.mark.asyncio
    async def test_hydrate_noop_without_repo(self):
        loop = _make_loop(cooldowns_repo=None)
        await loop.hydrate_cooldowns()  # must not raise
        assert loop._last_exit_at == {}

    def test_parity_with_backtest_gate(self):
        """FR-4 / C-10(b): both sites feed the SAME shared helper the same inputs."""
        from app.services.cooldown import is_cooldown_active

        last_exit = datetime(2026, 3, 1, tzinfo=UTC)
        inside = last_exit + timedelta(days=5)
        outside = last_exit + timedelta(days=31)
        # Identical (last_exit, current_ts, cooldown_days) → identical verdict at both call sites.
        assert is_cooldown_active(last_exit, inside, 31) is True
        assert is_cooldown_active(last_exit, outside, 31) is False


class TestLiveEvaluationLoopExitCooldown:
    """Feature 116 — durable exit-cooldown on the live path: min-hold gate, skip-until-known,
    and structural live/replay parity (design.md's three required paired tests + parity)."""

    @pytest.mark.asyncio
    async def test_exit_suppressed_while_min_hold_active(self):
        loop = _make_loop()
        key = ("u1", "s1", "AAPL")
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")
        defn.exit_cooldown_days = 5
        entry_dt = datetime(2026, 5, 1, tzinfo=UTC)
        loop._last_state[key] = True
        loop._last_entry_at[key] = entry_dt
        loop._replayed.add(key)  # bypass replay — testing the transition gate directly
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])

        # 1 day after entry — inside the 5-day minimum hold.
        loop._marketdata.GetBars = AsyncMock(
            return_value=SimpleNamespace(bars=[_bar_at(entry_dt + timedelta(days=1))])
        )
        await loop._eval_pair(defn, "AAPL", throttle=0)
        loop._notify.EmitAlert.assert_not_called()
        assert loop._last_state[key] is True  # no transition recorded

    @pytest.mark.asyncio
    async def test_exit_allowed_once_min_hold_elapses(self):
        loop = _make_loop()
        key = ("u1", "s1", "AAPL")
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")
        defn.exit_cooldown_days = 5
        entry_dt = datetime(2026, 5, 1, tzinfo=UTC)
        loop._last_state[key] = True
        loop._last_entry_at[key] = entry_dt
        loop._replayed.add(key)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])

        # 35 days after entry — well past the 5-day minimum hold.
        loop._marketdata.GetBars = AsyncMock(
            return_value=SimpleNamespace(bars=[_bar_at(entry_dt + timedelta(days=35))])
        )
        await loop._eval_pair(defn, "AAPL", throttle=0)
        assert loop._notify.EmitAlert.await_count == 1
        assert loop._last_state[key] is False

    @pytest.mark.asyncio
    async def test_exit_suppressed_when_entry_time_unresolved(self):
        """Required (a) — design.md's skip-until-known guard: a known-open pair whose entry
        anchor is still unresolved must not permit an ungated exit."""
        loop = _make_loop()
        key = ("u1", "s1", "AAPL")
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")
        defn.exit_cooldown_days = 5
        loop._last_state[key] = True
        loop._replayed.add(key)  # in_position known; entry anchor deliberately NOT seeded
        assert key not in loop._last_entry_at
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        loop._marketdata.GetBars = AsyncMock(
            return_value=SimpleNamespace(bars=[_bar_at(datetime(2026, 5, 1, tzinfo=UTC))])
        )

        await loop._eval_pair(defn, "AAPL", throttle=0)

        loop._notify.EmitAlert.assert_not_called()
        loop._ledger.AppendEvent.assert_not_called()
        assert loop._last_state[key] is True  # the skip, not a false exit

    @pytest.mark.asyncio
    async def test_exit_fires_once_entry_time_resolves(self):
        """Required (b) — once the entry anchor becomes known (e.g. the boot-time backfill
        lands), the exit-cooldown gate evaluates normally on the next cycle."""
        loop = _make_loop()
        key = ("u1", "s1", "AAPL")
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")
        defn.exit_cooldown_days = 5
        loop._last_state[key] = True
        loop._replayed.add(key)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        bar_dt = datetime(2026, 5, 1, tzinfo=UTC)
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=[_bar_at(bar_dt)]))

        # First cycle: unresolved, skipped (mirrors the prior test).
        await loop._eval_pair(defn, "AAPL", throttle=0)
        loop._notify.EmitAlert.assert_not_called()

        # The backfill resolves the entry anchor, well past the 5-day minimum hold.
        loop._last_entry_at[key] = bar_dt - timedelta(days=35)
        await loop._eval_pair(defn, "AAPL", throttle=0)
        assert loop._notify.EmitAlert.await_count == 1
        assert loop._last_state[key] is False

    @pytest.mark.asyncio
    async def test_unresolved_entry_time_does_not_suppress_reentry_gate(self):
        """Required (c) — isolation: the skip-until-known guard lives entirely inside the exit
        branch (anchored on _last_entry_at) and has zero effect on the sibling entry/re-entry
        branch (anchored on the different dict, _last_exit_at) — mirrors
        test_entry_suppressed_inside_cooldown_window exactly, just with an unresolved entry
        anchor present (and absent from _last_state) to prove it doesn't leak across branches."""
        loop = _make_loop()
        key = ("u1", "s1", "AAPL")
        defn = analysis_pb2.StrategyDefinition(
            strategy_id="s1", user_id="u1", display_name="S1"
        )  # unset → 31
        last_exit = datetime(2026, 3, 1, tzinfo=UTC)
        loop._last_exit_at[key] = last_exit
        assert key not in loop._last_state
        assert key not in loop._last_entry_at
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])

        # 5 days after the exit — inside the 31-day re-entry window → suppressed, exactly as
        # the feature-069 gate already proves, unaffected by the exit-cooldown guard.
        loop._marketdata.GetBars = AsyncMock(
            return_value=SimpleNamespace(bars=[_bar_at(last_exit + timedelta(days=5))])
        )
        await loop._eval_pair(defn, "AAPL", throttle=0)
        loop._notify.EmitAlert.assert_not_called()
        assert loop._last_state.get(key) is False

    def test_replay_state_matches_sequential_apply_transition(self):
        """FR-4 parity: one bulk _replay_state call must equal N sequential _apply_transition
        calls over the same (bar, decision) sequence — the fold-equivalence a shared-core
        design gives structurally, not by hand-synchronized duplicate logic."""
        from app.engine.live_loop import _apply_transition, _replay_state

        bars = [_bar_at(datetime(2026, 1, 1, tzinfo=UTC) + timedelta(days=i)) for i in range(11)]
        # entry@1, an exit attempt@2 (gated — exit_cooldown_days=5, only 1 day held), exit@10
        # (9 days held — allowed).
        decisions = [_decision(False, False) for _ in range(11)]
        decisions[1] = _decision(True, False)
        decisions[2] = _decision(False, True)
        decisions[10] = _decision(False, True)
        cooldown_days, exit_cooldown_days = 31, 5

        replayed = _replay_state(bars, decisions, cooldown_days, exit_cooldown_days)

        state = (False, None, None)
        for bar, decision in zip(bars, decisions, strict=True):
            bar_dt = bar.time.ToDatetime(tzinfo=UTC)
            in_position, entry_time, last_exit_at, _trigger = _apply_transition(
                *state, decision, bar_dt, cooldown_days, exit_cooldown_days
            )
            state = (in_position, entry_time, last_exit_at)

        assert replayed == state
        # Pin the actual expected values too, not just self-agreement.
        assert replayed == (False, None, bars[10].time.ToDatetime(tzinfo=UTC))

    @pytest.mark.asyncio
    async def test_replay_seeded_steady_state_emits_no_alert(self):
        """Replay reconstructing 'already in position' for a key's first-seen-since-restart
        cycle must not itself fire a spurious transition alert — only the seeding, no trigger."""
        loop = _make_loop()
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")
        base = datetime(2026, 6, 1, tzinfo=UTC)
        # bar0: entry (establishes in_position=True during replay). bar1: steady (still held).
        # bar2 (the "current"/latest bar): steady — no transition on this cycle.
        bars = [_bar_at(base + timedelta(days=i)) for i in range(3)]
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=bars))
        loop._evaluator.evaluate = AsyncMock(
            return_value=[_decision(True, False), _decision(False, False), _decision(False, False)]
        )

        await loop._eval_pair(defn, "AAPL", throttle=0)

        loop._notify.EmitAlert.assert_not_called()
        loop._ledger.AppendEvent.assert_not_called()
        assert loop._last_state[("u1", "s1", "AAPL")] is True  # replay correctly resolved it open
        assert ("u1", "s1", "AAPL") in loop._replayed

    @pytest.mark.asyncio
    async def test_replay_only_runs_once_per_key(self):
        """A key's bar-replay runs at most once — never re-run on a later cycle."""
        from unittest.mock import patch

        loop = _make_loop()
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, False)])
        key = ("u1", "s1", "AAPL")

        with patch(
            "app.engine.live_loop._replay_state", wraps=live_loop_module._replay_state
        ) as spy:
            await loop._eval_pair(defn, "AAPL", throttle=0)
            assert key in loop._replayed
            assert spy.call_count == 1

            await loop._eval_pair(defn, "AAPL", throttle=0)
            assert spy.call_count == 1  # not re-run on the second cycle


# ── feature 132 — deny list, fair-share rotation, owner-scoped universe ──────────


def _live_row(
    strategy_id, user_id, symbols=None, denied=None, signal_eligible=False, created_at=None
):
    """A live analysis.strategies row for _run_cycle (definition_json carries the 132 fields)."""
    dj = {}
    if symbols is not None:
        dj["signal_params"] = {"symbols": list(symbols)}
    if denied is not None:
        dj["denied_symbols"] = list(denied)
    if signal_eligible:
        dj["signal_eligible"] = True
    return {
        "strategy_id": strategy_id,
        "user_id": user_id,
        "display_name": strategy_id.upper(),
        "active": True,
        "live_enabled": True,
        "created_at": created_at or datetime(2024, 1, 1, tzinfo=UTC),
        "definition_json": dj,
    }


class TestLiveLoopEntryOnlyDeny:
    @pytest.mark.asyncio
    async def test_deny_entry_suppresses_entry_but_allows_exit(self):
        """AC (entry-only deny): deny_entry=True short-circuits the entry edge; the exit edge on a
        held position still fires."""
        loop = _make_loop()
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1", display_name="S1")
        key = ("u1", "s1", "TSLA")

        # 1. Entry decision + deny_entry=True → no alert.
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        await loop._eval_pair(defn, "TSLA", throttle=0, deny_entry=True)
        assert loop._notify.EmitAlert.await_count == 0
        assert loop._last_state.get(key) is False  # never entered

        # 2. Seed a held position with a resolved entry time; exit decision + deny_entry=True → the
        #    exit still fires (deny is entry-only).
        loop._last_state[key] = True
        loop._last_entry_at[key] = _DEFAULT_BAR_DT - timedelta(days=30)
        loop._replayed.add(key)  # skip replay so the seeded state stands
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        await loop._eval_pair(defn, "TSLA", throttle=0, deny_entry=True)
        assert loop._notify.EmitAlert.await_count == 1  # exit fired despite deny_entry

    def test_replay_state_ignores_deny_entry_by_default(self):
        """_replay_state must reconstruct a truthful entry_time on restart for a held-denied symbol
        (it never passes deny_entry → default False), so its live exit is not tripped by the
        unresolved-entry-time skip."""
        from app.engine.live_loop import _replay_state

        bars = [_bar_at(_DEFAULT_BAR_DT - timedelta(days=5)), _bar_at(_DEFAULT_BAR_DT)]
        decisions = [_decision(True, False), _decision(False, False)]
        in_pos, entry_time, _last_exit = _replay_state(bars, decisions, 0, 0)
        assert in_pos is True
        assert entry_time is not None  # reconstructed despite the symbol being deny-listed live


class TestLiveLoopFairShare:
    def _cfg_max(self, loop, max_pairs):
        loop._cfg.get_int = MagicMock(
            side_effect=lambda key, default=0: (
                max_pairs if key == "engine.max_strategies_per_cycle" else default
            )
        )

    @pytest.mark.asyncio
    async def test_rotation_covers_every_pair_across_cycles(self):
        loop = _make_loop()
        self._cfg_max(loop, 2)  # budget 2 pairs/cycle
        loop._db.fetch = AsyncMock(
            return_value=[_live_row("s1", "u1", symbols=["A", "B", "C", "D", "E"])]
        )
        seen = []

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            seen.append(symbol)

        loop._eval_pair = fake_eval
        for _ in range(3):  # ceil(5/2) = 3 cycles cover all 5
            await loop._run_cycle()
        assert set(seen) == {"A", "B", "C", "D", "E"}
        assert seen[:2] == ["A", "B"]  # first cycle starts at the oldest
        assert seen[2:4] == ["C", "D"]  # cursor advanced, not restarted

    @pytest.mark.asyncio
    async def test_empty_universe_leaves_cursor_untouched(self):
        loop = _make_loop()
        loop._db.fetch = AsyncMock(return_value=[])
        loop._cursor_key = ("sentinel",)
        await loop._run_cycle()
        assert loop._cursor_key == ("sentinel",)  # zero-guard

    @pytest.mark.asyncio
    async def test_restart_resets_cursor_to_oldest(self):
        loop = _make_loop()
        self._cfg_max(loop, 2)
        loop._db.fetch = AsyncMock(return_value=[_live_row("s1", "u1", symbols=["A", "B", "C"])])
        seen = []

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            seen.append(symbol)

        loop._eval_pair = fake_eval
        await loop._run_cycle()  # A, B
        loop._cursor_key = None  # simulate a restart
        seen.clear()
        await loop._run_cycle()
        assert seen == ["A", "B"]  # resumes at the oldest, not mid-list

    @pytest.mark.asyncio
    async def test_truncation_warns_only_when_over_budget(self, caplog):
        loop = _make_loop()

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            pass

        loop._eval_pair = fake_eval
        # Under budget → no warning.
        self._cfg_max(loop, 50)
        loop._db.fetch = AsyncMock(return_value=[_live_row("s1", "u1", symbols=["A", "B"])])
        with caplog.at_level("WARNING"):
            await loop._run_cycle()
        assert not any("exceed max_strategies_per_cycle" in r.message for r in caplog.records)
        # Over budget → one warning.
        caplog.clear()
        self._cfg_max(loop, 2)
        loop._db.fetch = AsyncMock(
            return_value=[_live_row("s1", "u1", symbols=["A", "B", "C", "D"])]
        )
        with caplog.at_level("WARNING"):
            await loop._run_cycle()
        assert sum("exceed max_strategies_per_cycle" in r.message for r in caplog.records) == 1

    @pytest.mark.asyncio
    async def test_rotation_logs_window_cursor_and_cycle_summary(self, caplog):
        loop = _make_loop()
        self._cfg_max(loop, 2)
        loop._db.fetch = AsyncMock(
            return_value=[_live_row("s1", "u1", symbols=["A", "B", "C", "D", "E"])]
        )

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            pass

        loop._eval_pair = fake_eval
        with caplog.at_level("INFO"):
            await loop._run_cycle()  # window 0..1, cursor start
            await loop._run_cycle()  # window 2..3, resuming after s1/B
        warns = [r for r in caplog.records if "exceed max_strategies_per_cycle" in r.message]
        assert all(r.levelname == "WARNING" for r in warns)
        assert "5 live (strategy,symbol) pairs across 1 strategies" in warns[0].message
        assert "window 0..1 of 5" in warns[0].message
        assert "resuming after start" in warns[0].message
        assert "~3 cycles" in warns[0].message
        assert len(warns) == 1
        summaries = [r.message for r in caplog.records if "evaluated 2/5 pairs" in r.message]
        assert len(summaries) == 2
        assert "errors=0, no_bars=0" in summaries[0]
        assert "cursor now at s1/B" in summaries[0]
        assert "cursor now at s1/D" in summaries[1]

    @pytest.mark.asyncio
    async def test_overflow_warn_once_per_state(self, caplog, monkeypatch):
        loop = _make_loop()

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            pass

        loop._eval_pair = fake_eval
        counter = MagicMock()
        monkeypatch.setattr(live_loop_module, "_TRUNCATION_COUNTER", counter)
        warn_total = 0

        async def cycle(n_pairs, budget):
            nonlocal warn_total
            loop._cfg = snapshot_watcher(**{"engine.max_strategies_per_cycle": budget})
            symbols = [f"S{i:04d}" for i in range(n_pairs)]
            loop._db.fetch = AsyncMock(
                return_value=[_live_row("s1", "u1", symbols=symbols)] if n_pairs else []
            )
            caplog.clear()
            with caplog.at_level("INFO"):
                await loop._run_cycle()
            warn_total += sum(
                "exceed max_strategies_per_cycle" in r.message for r in caplog.records
            )
            return [r.message for r in caplog.records]

        for i in range(10):
            messages = await cycle(690, 200)
            assert warn_total == 1, f"cycle {i}"
            assert any("evaluated 200/690 pairs" in m for m in messages), f"cycle {i}"
        for _ in range(5):
            await cycle(700, 200)
        assert warn_total == 1
        await cycle(700, 250)
        assert warn_total == 2
        await cycle(240, 250)
        assert warn_total == 2
        await cycle(690, 250)
        assert warn_total == 3
        await cycle(0, 250)
        assert warn_total == 3
        await cycle(690, 250)
        assert warn_total == 4
        assert counter.add.call_args_list == [call(490)] * 10 + [call(500)] * 5 + [
            call(450),
            call(440),
            call(440),
        ]

    @pytest.mark.asyncio
    @pytest.mark.parametrize("budget", (50, 40))
    async def test_budget_read_from_snapshot_seeded_value(self, caplog, budget):
        loop = _make_loop()
        loop._cfg = snapshot_watcher(**{"engine.max_strategies_per_cycle": budget})

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            pass

        loop._eval_pair = fake_eval
        loop._db.fetch = AsyncMock(
            return_value=[_live_row("s1", "u1", symbols=[f"S{i:02d}" for i in range(60)])]
        )
        with caplog.at_level("INFO"):
            await loop._run_cycle()
        assert any(f"evaluated {budget}/60 pairs" in r.message for r in caplog.records)


class TestLiveLoopOwnerScoped:
    def _wire(self, loop, positions_by_owner, signals=()):
        loop._portfolio = AsyncMock()

        async def _list_positions(req, metadata=None):
            owner = req.user_id
            syms = positions_by_owner.get(owner, [])
            return SimpleNamespace(
                positions=[SimpleNamespace(symbol=s) for s in syms],
                page=SimpleNamespace(next_page_token=""),
            )

        loop._portfolio.ListPositions = AsyncMock(side_effect=_list_positions)
        loop._portfolio.ListWatchlists = AsyncMock(
            return_value=SimpleNamespace(watchlists=[], page=SimpleNamespace(next_page_token=""))
        )
        loop._ingest.QuerySignals = AsyncMock(
            return_value=SimpleNamespace(
                signals=[SimpleNamespace(symbol=s) for s in signals],
                page=SimpleNamespace(next_page_token=""),
            )
        )

    @pytest.mark.asyncio
    async def test_memoized_per_owner_and_signals_once(self):
        loop = _make_loop()
        loop._db.fetch = AsyncMock(
            return_value=[
                _live_row("s1", "u1"),  # no allowlist, signal_eligible=false
                _live_row("s2", "u1"),
                _live_row("s3", "u2"),
            ]
        )
        self._wire(loop, {"u1": ["AAA"], "u2": ["BBB"]}, signals=["ZZZ"])
        seen = []

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            seen.append((defn.user_id, symbol))

        loop._eval_pair = fake_eval
        await loop._run_cycle()
        # one ListPositions + one ListWatchlists per owner (memoized), QuerySignals once per cycle
        assert loop._portfolio.ListPositions.await_count == 2
        assert loop._portfolio.ListWatchlists.await_count == 2
        assert loop._ingest.QuerySignals.await_count == 1
        # signal_eligible=false → ZZZ excluded; each owner sees only its own held symbol
        assert set(seen) == {("u1", "AAA"), ("u2", "BBB")}
        # outbound x-user-id metadata equals the strategy owner (C-03)
        owners = {
            dict(c.kwargs["metadata"])["x-user-id"]
            for c in loop._portfolio.ListPositions.await_args_list
        }
        assert owners == {"u1", "u2"}

    @pytest.mark.asyncio
    async def test_signal_eligible_true_joins_platform_signals(self):
        loop = _make_loop()
        loop._db.fetch = AsyncMock(return_value=[_live_row("s1", "u1", signal_eligible=True)])
        self._wire(loop, {"u1": ["AAA"]}, signals=["ZZZ"])
        seen = []

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            seen.append(symbol)

        loop._eval_pair = fake_eval
        await loop._run_cycle()
        assert set(seen) == {"AAA", "ZZZ"}  # held ∪ platform signals (signal_eligible)

    @pytest.mark.asyncio
    async def test_held_denied_symbol_marked_deny_entry(self):
        loop = _make_loop()
        loop._db.fetch = AsyncMock(
            return_value=[_live_row("s1", "u1", denied=["AAA"], signal_eligible=True)]
        )
        self._wire(loop, {"u1": ["AAA"]}, signals=[])
        seen = {}

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            seen[symbol] = deny_entry

        loop._eval_pair = fake_eval
        await loop._run_cycle()
        # AAA is held AND denied → retained in the universe but flagged deny_entry (exit-only)
        assert seen == {"AAA": True}


class TestLiveLoopFundamentalsUniverse:
    """feature 168 — the once-per-cycle fundamentals-universe resolver: symbols with an active
    signal from the fundamentals source INTERSECTED with symbols that have actual fundamentals data,
    failing closed to empty on any error (never a broad fallback)."""

    def _cfg_slug(self, loop):
        # _make_loop's cfg only stubs get_int/get_int_present; add get_str for the source slug.
        loop._cfg.get_str = MagicMock(side_effect=lambda key, default="": default)

    @pytest.mark.asyncio
    async def test_intersection_keeps_only_signal_and_fundamentals(self):
        # AC-1: signals for AAPL/MSFT/ZZZZ (source fundamentals); only AAPL/MSFT have fundamentals.
        loop = _make_loop()
        self._cfg_slug(loop)
        loop._ingest.QuerySignals = AsyncMock(
            return_value=SimpleNamespace(
                signals=[SimpleNamespace(symbol=s) for s in ("AAPL", "MSFT", "ZZZZ")],
                page=SimpleNamespace(next_page_token=""),
            )
        )
        loop._marketdata.GetFundamentalsMulti = AsyncMock(
            return_value=SimpleNamespace(
                fundamentals=[SimpleNamespace(symbol=s) for s in ("AAPL", "MSFT")]
            )
        )

        result = await loop._resolve_fundamentals_universe()

        assert result == {"AAPL", "MSFT"}  # ZZZZ: has a signal but no fundamentals row → dropped
        # The QuerySignals call filtered by the fundamentals source slug.
        assert loop._ingest.QuerySignals.await_args.args[0].source == "fundamentals"

    @pytest.mark.asyncio
    async def test_querysignals_error_fails_closed_to_empty(self):
        # AC-6: an ingest failure yields an empty universe — never a broad watchlist/held fallback.
        loop = _make_loop()
        self._cfg_slug(loop)
        loop._ingest.QuerySignals = AsyncMock(side_effect=RuntimeError("ingest down"))
        loop._marketdata.GetFundamentalsMulti = AsyncMock(
            return_value=SimpleNamespace(fundamentals=[])
        )
        assert await loop._resolve_fundamentals_universe() == set()

    @pytest.mark.asyncio
    async def test_getfundamentals_error_fails_closed_to_empty(self):
        # AC-6: a marketdata failure also fails closed to empty.
        loop = _make_loop()
        self._cfg_slug(loop)
        loop._ingest.QuerySignals = AsyncMock(
            return_value=SimpleNamespace(
                signals=[SimpleNamespace(symbol=s) for s in ("AAPL", "MSFT")],
                page=SimpleNamespace(next_page_token=""),
            )
        )
        loop._marketdata.GetFundamentalsMulti = AsyncMock(side_effect=RuntimeError("md down"))
        assert await loop._resolve_fundamentals_universe() == set()


class TestLiveLoopBlendUniverse:
    """feature 168 — the config-gated fundamentals-universe force-run inside _run_cycle. The
    governed strategy (analysis.engine.fundamentals_blend_strategy_id) is evaluated over the
    fundamentals universe (signals from the fundamentals source ∩ symbols with fundamentals data),
    minus its own deny list; every other strategy is byte-for-byte unchanged, and no fundamentals
    call is made when the blend strategy is not live this cycle (FR-5/AC-4) or the kill-switch is
    off (AC-6)."""

    BLEND_ID = "fundamentals_macd_blend"
    SLUG = "fundamentals"

    def _cfg(self, loop, *, blend_id=BLEND_ID, enabled=True):
        # _make_loop's cfg stubs only get_int/get_int_present; add the two feature-168 reads.
        loop._cfg.get_str = MagicMock(
            side_effect=lambda key, default="": {
                "engine.fundamentals_blend_strategy_id": blend_id,
                "fundsignal.source_slug": self.SLUG,
            }.get(key, default)
        )
        loop._cfg.get_bool = MagicMock(
            side_effect=lambda key, default=False: (
                enabled if key == "engine.fundamentals_blend_enabled" else default
            )
        )

    def _wire(
        self,
        loop,
        *,
        positions_by_owner=None,
        watch_by_owner=None,
        fundamentals_signals=(),
        fundamentals_rows=None,
        platform_signals=(),
        fundamentals_raises=False,
    ):
        """Wire portfolio held/watch per owner, the source-filtered fundamentals QuerySignals vs
        the plain platform drain (keyed on req.source), and GetFundamentalsMulti."""
        positions_by_owner = positions_by_owner or {}
        watch_by_owner = watch_by_owner or {}
        loop._portfolio = AsyncMock()

        async def _list_positions(req, metadata=None):
            syms = positions_by_owner.get(req.user_id, [])
            return SimpleNamespace(
                positions=[SimpleNamespace(symbol=s) for s in syms],
                page=SimpleNamespace(next_page_token=""),
            )

        async def _list_watchlists(req, metadata=None):
            owner = dict(metadata or []).get("x-user-id")
            syms = watch_by_owner.get(owner, [])
            return SimpleNamespace(
                watchlists=[SimpleNamespace(bindings=[], symbols=list(syms))],
                page=SimpleNamespace(next_page_token=""),
            )

        loop._portfolio.ListPositions = AsyncMock(side_effect=_list_positions)
        loop._portfolio.ListWatchlists = AsyncMock(side_effect=_list_watchlists)

        async def _query_signals(req, metadata=None):
            if req.source == self.SLUG:
                if fundamentals_raises:
                    raise RuntimeError("ingest down")
                syms = fundamentals_signals
            else:
                syms = platform_signals
            return SimpleNamespace(
                signals=[SimpleNamespace(symbol=s) for s in syms],
                page=SimpleNamespace(next_page_token=""),
            )

        loop._ingest.QuerySignals = AsyncMock(side_effect=_query_signals)

        rows = fundamentals_rows if fundamentals_rows is not None else fundamentals_signals
        loop._marketdata.GetFundamentalsMulti = AsyncMock(
            return_value=SimpleNamespace(fundamentals=[SimpleNamespace(symbol=s) for s in rows])
        )

    @staticmethod
    def _seen_capture(loop):
        seen: set = set()

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            seen.add((defn.strategy_id, symbol))

        loop._eval_pair = fake_eval
        return seen

    @pytest.mark.asyncio
    async def test_blend_runs_on_intersection(self):
        # AC-1: the live blend strategy is evaluated exactly on the fundamentals universe
        # (signals AAPL/MSFT/ZZZZ ∩ fundamentals AAPL/MSFT), never on ZZZZ (no fundamentals row).
        loop = _make_loop()
        self._cfg(loop)
        loop._db.fetch = AsyncMock(return_value=[_live_row(self.BLEND_ID, "u-1")])
        self._wire(
            loop,
            fundamentals_signals=("AAPL", "MSFT", "ZZZZ"),
            fundamentals_rows=("AAPL", "MSFT"),
        )
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        assert {sym for (sid, sym) in seen if sid == self.BLEND_ID} == {"AAPL", "MSFT"}
        assert (self.BLEND_ID, "ZZZZ") not in seen

    @pytest.mark.asyncio
    async def test_blend_excluded_outside_universe(self):
        # AC-2: watchlist GME + held AMC (neither a fundamentals signal) must NOT reach the blend —
        # its universe is the fundamentals set only, not the owner's watchlist/held.
        loop = _make_loop()
        self._cfg(loop)
        loop._db.fetch = AsyncMock(return_value=[_live_row(self.BLEND_ID, "u-1")])
        self._wire(
            loop,
            positions_by_owner={"u-1": ["AMC"]},
            watch_by_owner={"u-1": ["GME"]},
            fundamentals_signals=("AAPL", "MSFT"),
            fundamentals_rows=("AAPL", "MSFT"),
        )
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        blend_syms = {sym for (sid, sym) in seen if sid == self.BLEND_ID}
        assert blend_syms & {"GME", "AMC"} == set()
        assert blend_syms <= {"AAPL", "MSFT"}  # subset of the fundamentals universe

    @pytest.mark.asyncio
    async def test_blend_additive_other_strategy_unchanged(self):
        # AC-3 (no-regression): a co-owner's sma_cross keeps its full watchlist universe
        # {AAPL, GME}; the blend is ADDED (only AAPL, the fundamentals symbol), never substituted.
        loop = _make_loop()
        self._cfg(loop)
        loop._db.fetch = AsyncMock(
            return_value=[_live_row("sma_cross", "u-1"), _live_row(self.BLEND_ID, "u-1")]
        )
        self._wire(
            loop,
            watch_by_owner={"u-1": ["AAPL", "GME"]},
            fundamentals_signals=("AAPL",),
            fundamentals_rows=("AAPL",),
        )
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        assert ("sma_cross", "AAPL") in seen and ("sma_cross", "GME") in seen
        assert {sym for (sid, sym) in seen if sid == self.BLEND_ID} == {"AAPL"}

    @pytest.mark.asyncio
    async def test_noop_when_blend_strategy_not_live(self):
        # AC-4: no blend row live this cycle → the resolver is never invoked (F-06 pacing) and
        # ordinary strategies evaluate exactly as before.
        loop = _make_loop()
        self._cfg(loop)
        loop._db.fetch = AsyncMock(return_value=[_live_row("sma_cross", "u-1")])
        self._wire(
            loop,
            watch_by_owner={"u-1": ["AAPL", "GME"]},
            fundamentals_signals=("AAPL",),
            fundamentals_rows=("AAPL",),
        )
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        assert ("sma_cross", "AAPL") in seen and ("sma_cross", "GME") in seen
        assert loop._marketdata.GetFundamentalsMulti.await_count == 0

    @pytest.mark.asyncio
    async def test_config_retargets_to_other_id(self):
        # AC-5: retarget the rule to fund_blend_v2 via config. fund_blend_v2 becomes the
        # fundamentals-universe strategy; fundamentals_macd_blend reverts to an ordinary strategy.
        loop = _make_loop()
        self._cfg(loop, blend_id="fund_blend_v2")
        loop._db.fetch = AsyncMock(
            return_value=[
                _live_row("fund_blend_v2", "u-1"),
                _live_row("fundamentals_macd_blend", "u-1"),
            ]
        )
        self._wire(
            loop,
            watch_by_owner={"u-1": ["AAPL", "GME"]},
            fundamentals_signals=("AAPL",),
            fundamentals_rows=("AAPL",),
        )
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        assert {sym for (sid, sym) in seen if sid == "fund_blend_v2"} == {"AAPL"}
        # fundamentals_macd_blend is now just a normal strategy over its own watchlist.
        assert {sym for (sid, sym) in seen if sid == "fundamentals_macd_blend"} == {"AAPL", "GME"}

    @pytest.mark.asyncio
    async def test_resolution_failure_yields_empty_not_broad(self):
        # AC-6: the source-filtered QuerySignals raises → fundamentals universe fails closed to
        # empty, so the blend evaluates ZERO symbols (never the owner's watchlist), and the owner's
        # other live strategies still evaluate normally.
        loop = _make_loop()
        self._cfg(loop)
        loop._db.fetch = AsyncMock(
            return_value=[_live_row(self.BLEND_ID, "u-1"), _live_row("sma_cross", "u-1")]
        )
        self._wire(
            loop,
            watch_by_owner={"u-1": ["AAPL", "TSLA"]},
            fundamentals_raises=True,
        )
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        assert {sym for (sid, sym) in seen if sid == self.BLEND_ID} == set()
        assert ("sma_cross", "AAPL") in seen and ("sma_cross", "TSLA") in seen

    @pytest.mark.asyncio
    async def test_kill_switch_disables_override(self):
        # AC-1 (feature 186): fundamentals_blend_enabled=false → the blend strategy is SKIPPED
        # entirely (never falls through to resolve_universe).
        loop = _make_loop()
        self._cfg(loop, enabled=False)
        loop._db.fetch = AsyncMock(return_value=[_live_row(self.BLEND_ID, "u-1")])
        self._wire(
            loop,
            watch_by_owner={"u-1": ["AAPL", "GME"]},
            fundamentals_signals=("AAPL",),
            fundamentals_rows=("AAPL",),
        )
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        assert {sym for (sid, sym) in seen if sid == self.BLEND_ID} == set()
        assert loop._marketdata.GetFundamentalsMulti.await_count == 0

    @pytest.mark.asyncio
    async def test_blend_skipped_when_disabled(self):
        # AC-1 (feature 186): blend_enabled=False → blend strategy is not evaluated at all.
        # Also assert no fundamentals QuerySignals call is issued.
        loop = _make_loop()
        self._cfg(loop, enabled=False)
        loop._db.fetch = AsyncMock(return_value=[_live_row(self.BLEND_ID, "u-1")])
        self._wire(loop, fundamentals_signals=("AAPL",), fundamentals_rows=("AAPL",))
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        assert seen == set()
        # No fundamentals resolution attempted when kill-switch is off.
        assert loop._marketdata.GetFundamentalsMulti.await_count == 0

    @pytest.mark.asyncio
    async def test_blend_skipped_when_universe_empty(self):
        # AC-2 (feature 186): blend_enabled=True but fundamentals universe is empty →
        # blend strategy is SKIPPED entirely.
        loop = _make_loop()
        self._cfg(loop, enabled=True)
        loop._db.fetch = AsyncMock(return_value=[_live_row(self.BLEND_ID, "u-1")])
        self._wire(loop, fundamentals_signals=(), fundamentals_rows=())
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        assert seen == set()

    @pytest.mark.asyncio
    async def test_blend_evaluates_only_fundamentals_universe(self):
        # AC-3 (feature 186): blend evaluates ONLY against the fundamentals universe; a
        # co-owner's non-blend strategy still resolves its own watchlist universe.
        loop = _make_loop()
        self._cfg(loop, enabled=True)
        loop._db.fetch = AsyncMock(
            return_value=[
                _live_row(self.BLEND_ID, "u-1"),
                _live_row("sma_cross", "u-1"),
            ]
        )
        self._wire(
            loop,
            watch_by_owner={"u-1": ["TSLA"]},
            fundamentals_signals=("AAPL", "MSFT", "GOOG"),
            fundamentals_rows=("AAPL", "MSFT", "GOOG"),
        )
        seen = self._seen_capture(loop)
        await loop._run_cycle()
        blend_syms = {sym for (sid, sym) in seen if sid == self.BLEND_ID}
        assert blend_syms == {"AAPL", "MSFT", "GOOG"}
        assert ("sma_cross", "TSLA") in seen
        # Blend does not see TSLA (not in fundamentals universe).
        assert (self.BLEND_ID, "TSLA") not in seen

    @pytest.mark.asyncio
    async def test_blend_does_not_fallthrough_to_resolve_universe(self):
        # AC-1/AC-2 reinforcement (feature 186): when kill-switch is off, the blend strategy
        # must NOT trigger a resolve_universe call. Only the non-blend strategy should.
        from unittest.mock import patch

        from app.engine.live_loop import resolve_universe

        loop = _make_loop()
        self._cfg(loop, enabled=False)
        loop._db.fetch = AsyncMock(
            return_value=[
                _live_row(self.BLEND_ID, "u-1"),
                _live_row("sma_cross", "u-1"),
            ]
        )
        self._wire(
            loop,
            watch_by_owner={"u-1": ["AAPL"]},
            fundamentals_signals=("AAPL",),
            fundamentals_rows=("AAPL",),
        )
        seen = self._seen_capture(loop)
        with patch("app.engine.live_loop.resolve_universe", wraps=resolve_universe) as mock_resolve:
            await loop._run_cycle()
        # resolve_universe called once — for sma_cross only.
        assert mock_resolve.call_count == 1
        assert mock_resolve.call_args[0][0].strategy_id == "sma_cross"
        # Blend was skipped entirely.
        assert {sym for (sid, sym) in seen if sid == self.BLEND_ID} == set()


class TestLiveLoopSignalScopes:
    """feature 224 — signal eligibility reads the owner's own signals plus the `system` signals,
    never another user's (AC-11/AC-26)."""

    def _wire(self, loop, own_by_owner, system_signals):
        from gen.ingest.v1 import ingest_pb2

        loop._portfolio = AsyncMock()
        loop._portfolio.ListPositions = AsyncMock(
            return_value=SimpleNamespace(positions=[], page=SimpleNamespace(next_page_token=""))
        )
        loop._portfolio.ListWatchlists = AsyncMock(
            return_value=SimpleNamespace(watchlists=[], page=SimpleNamespace(next_page_token=""))
        )

        async def _query_signals(req, metadata=None):
            meta = dict(metadata or ())
            if req.scope == ingest_pb2.SIGNAL_SCOPE_SYSTEM:
                assert meta == {"x-user-id": "system", "x-internal-caller": "analysis-system-read"}
                syms = system_signals
            elif req.scope == ingest_pb2.SIGNAL_SCOPE_OWN:
                assert "x-internal-caller" not in meta
                syms = own_by_owner.get(meta.get("x-user-id"), [])
            else:
                raise AssertionError(f"unscoped QuerySignals: {req} {metadata}")
            return SimpleNamespace(
                signals=[SimpleNamespace(symbol=s) for s in syms],
                page=SimpleNamespace(next_page_token=""),
            )

        loop._ingest.QuerySignals = AsyncMock(side_effect=_query_signals)

    async def _seen(self, loop):
        seen = set()

        async def fake_eval(defn, symbol, throttle, deny_entry=False, **_kw):
            seen.add((defn.user_id, symbol))

        loop._eval_pair = fake_eval
        await loop._run_cycle()
        return seen

    @pytest.mark.asyncio
    async def test_ac11_other_users_signal_not_eligible(self):
        loop = _make_loop()
        loop._db.fetch = AsyncMock(return_value=[_live_row("s-sig", "bob", signal_eligible=True)])
        # alice's TSLA signal lives only in alice's own scope; the system drain has none.
        self._wire(loop, {"alice": ["TSLA"], "bob": []}, system_signals=[])
        assert ("bob", "TSLA") not in await self._seen(loop)

    @pytest.mark.asyncio
    async def test_ac26_system_signal_joins_owner_universe(self):
        loop = _make_loop()
        loop._db.fetch = AsyncMock(
            return_value=[
                _live_row("s-fund", "bob", signal_eligible=True),
                _live_row("s-own", "carol", signal_eligible=True),
            ]
        )
        self._wire(loop, {"bob": ["AMD"], "carol": ["NVDA"]}, system_signals=["MSFT"])
        seen = await self._seen(loop)
        assert seen == {("bob", "AMD"), ("bob", "MSFT"), ("carol", "NVDA"), ("carol", "MSFT")}
        # One system drain per cycle, one own drain per owner.
        assert loop._ingest.QuerySignals.await_count == 3

    @pytest.mark.asyncio
    async def test_fundamentals_universe_reads_system_scope(self):
        from gen.ingest.v1 import ingest_pb2

        loop = _make_loop()
        loop._cfg.get_str = MagicMock(side_effect=lambda key, default="": default)
        self._wire(loop, {}, system_signals=["MSFT"])
        loop._marketdata.GetFundamentalsMulti = AsyncMock(
            return_value=SimpleNamespace(fundamentals=[SimpleNamespace(symbol="MSFT")])
        )
        assert await loop._resolve_fundamentals_universe() == {"MSFT"}
        req = loop._ingest.QuerySignals.await_args.args[0]
        assert req.scope == ingest_pb2.SIGNAL_SCOPE_SYSTEM and req.source == "fundamentals"

    @pytest.mark.asyncio
    async def test_eval_pair_evaluates_with_owner_identity(self):
        from app.services.evaluator import StrategyEvaluator
        from tests.conftest import RecordingStub

        loop = _make_loop()
        indicators = RecordingStub()
        loop._evaluator = StrategyEvaluator(indicators, ())
        definition = analysis_pb2.StrategyDefinition(
            strategy_id="s1",
            user_id="bob",
            components=[
                analysis_pb2.StrategyComponent(
                    ref_name="a",
                    kind=analysis_pb2.COMPONENT_KIND_BUILTIN_INDICATOR,
                    indicator="SMA",
                    params={"period": 2.0},
                )
            ],
            entry_rule='{"fn": ">", "lhs": "a", "rhs": 0}',
        )
        try:
            await loop._eval_pair(definition, "AAPL", 300)
        except Exception:  # noqa: BLE001 — only the outbound identity matters here
            pass
        assert indicators.calls
        assert {dict(m).get("x-user-id") for _n, _r, m in indicators.calls} == {"bob"}


# ── feature 215: live deny-entry + state-change WARN/alert ────────────────────────────────────


def _rpc(code):
    import grpc

    return grpc.aio.AioRpcError(code, grpc.aio.Metadata(), grpc.aio.Metadata(), "x")


class TestLiveLoopFundamentalsDenyEntry_feature215:
    """@AC-6/@AC-5/@AC-9/@AC-12: a fundamentals strategy on a symbol with no usable fundamentals
    is denied entry (exits still fire) with one WARN + one alert per unavailable episode."""

    _SID = "fundamentals_macd_blend"

    def _loop(self, snapshot):
        from tests.test_backtest_fundamentals_guard import _FSCORE_INPUTS

        loop = _make_loop()
        loop._cfg.get_bool = MagicMock(
            side_effect=lambda k, d=False: k == "backtest.fundamentals.enabled" or d
        )
        loop._evaluator.declared_formula_fundamentals = AsyncMock(
            return_value={"fscore": list(_FSCORE_INPUTS)}
        )
        loop._marketdata.GetFundamentals = AsyncMock(side_effect=snapshot)
        return loop

    def _blend(self):
        return analysis_pb2.StrategyDefinition(
            strategy_id=self._SID,
            user_id="u1",
            display_name="Blend",
            components=[
                analysis_pb2.StrategyComponent(
                    ref_name="fscore",
                    kind=analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA,
                    formula_id="fscore",
                )
            ],
        )

    @staticmethod
    def _aapl_snapshot(*_a, **_k):
        from tests.conftest import AAPL_PIT_PERIODS

        row = marketdata_pb2.Fundamentals(symbol="AAPL", **AAPL_PIT_PERIODS[-1].values)
        return marketdata_pb2.GetFundamentalsResponse(fundamentals=row)

    @staticmethod
    def _not_found(*_a, **_k):
        import grpc

        raise _rpc(grpc.StatusCode.NOT_FOUND)

    def _fund_alerts(self, loop):
        return [
            c
            for c in loop._notify.EmitAlert.await_args_list
            if "fundamentals unavailable" in c.args[0].title
        ]

    @pytest.mark.asyncio
    async def test_ac6_ac5_denied_three_cycles_one_warn_one_alert(self, caplog):
        loop = self._loop(self._not_found)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        with caplog.at_level(logging.WARNING):
            for _ in range(3):
                await loop._eval_pair(self._blend(), "SCHD", throttle=0)
        assert loop._last_state.get(("u1", self._SID, "SCHD")) is False  # no entry
        warns = [
            r
            for r in caplog.records
            if r.levelno == logging.WARNING
            and "SCHD" in r.getMessage()
            and self._SID in r.getMessage()
            and "NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE" in r.getMessage()
        ]
        assert len(warns) == 1
        assert loop._notify.EmitAlert.await_count == 1
        req = loop._notify.EmitAlert.await_args.args[0]
        assert req.title == f"Strategy {self._SID}: fundamentals unavailable for SCHD"
        assert req.severity == live_loop_module.notify_pb2.ALERT_SEVERITY_WARNING
        assert req.category == "strategy"
        assert f"strategy_id:{self._SID}" in req.tags
        assert req.target_user_id == "u1"

    @pytest.mark.asyncio
    async def test_242_ac7_fundamentals_alert_targets_owner(self):
        """@AC-7: the fundamentals-unavailable alert is pushed to the strategy owner only."""
        loop = self._loop(self._not_found)
        defn = self._blend()
        defn.user_id = "user-42"
        defn.strategy_id = "strat-2"
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        await loop._eval_pair(defn, "MSFT", throttle=0)
        alerts = self._fund_alerts(loop)
        assert len(alerts) == 1
        req = alerts[0].args[0]
        assert req.target_user_id == "user-42"
        assert req.category == "strategy"
        assert req.severity == live_loop_module.notify_pb2.ALERT_SEVERITY_WARNING
        assert req.title == "Strategy strat-2: fundamentals unavailable for MSFT"

    @pytest.mark.asyncio
    async def test_held_exit_still_fires(self):
        loop = self._loop(self._not_found)
        key = ("u1", self._SID, "SCHD")
        loop._last_state[key] = True
        loop._last_entry_at[key] = _DEFAULT_BAR_DT - timedelta(days=30)
        loop._replayed.add(key)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        await loop._eval_pair(self._blend(), "SCHD", throttle=0)
        titles = [c.args[0].title for c in loop._notify.EmitAlert.await_args_list]
        assert f"Strategy {self._SID} exit on SCHD" in titles
        assert loop._last_state[key] is False

    @pytest.mark.asyncio
    async def test_recover_then_relapse_realerts(self):
        loop = self._loop(self._not_found)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, False)])
        await loop._eval_pair(self._blend(), "SCHD", throttle=0)
        loop._marketdata.GetFundamentals = AsyncMock(side_effect=self._aapl_snapshot)
        await loop._eval_pair(self._blend(), "SCHD", throttle=0)
        assert ("u1", self._SID, "SCHD") not in loop._fund_unavailable
        loop._marketdata.GetFundamentals = AsyncMock(side_effect=self._not_found)
        await loop._eval_pair(self._blend(), "SCHD", throttle=0)
        assert len(self._fund_alerts(loop)) == 2

    @pytest.mark.asyncio
    async def test_failed_send_does_not_realert(self):
        loop = self._loop(self._not_found)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, False)])
        loop._notify.EmitAlert = AsyncMock(side_effect=RuntimeError("notify down"))
        await loop._eval_pair(self._blend(), "SCHD", throttle=0)
        await loop._eval_pair(self._blend(), "SCHD", throttle=0)
        assert loop._notify.EmitAlert.await_count == 1

    @pytest.mark.parametrize("code", ["FAILED_PRECONDITION", "UNAVAILABLE"])
    @pytest.mark.asyncio
    async def test_ac9_disabled_and_unknown_snapshot_no_state_change(self, code):
        import grpc

        def _err(*_a, **_k):
            raise _rpc(getattr(grpc.StatusCode, code))

        loop = self._loop(_err)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        await loop._eval_pair(self._blend(), "SCHD", throttle=0)
        assert self._fund_alerts(loop) == []
        assert loop._fund_unavailable == set()
        assert loop._last_state[("u1", self._SID, "SCHD")] is True  # entry not denied

    @pytest.mark.asyncio
    async def test_pit_outage_unknown_no_alert(self):
        import grpc

        loop = self._loop(self._not_found)
        loop._marketdata.GetHistoricalFundamentals = AsyncMock(
            side_effect=_rpc(grpc.StatusCode.UNAVAILABLE)
        )
        defn = analysis_pb2.StrategyDefinition(
            strategy_id="pe_gate",
            user_id="u1",
            components=[
                analysis_pb2.StrategyComponent(
                    ref_name="pe",
                    kind=analysis_pb2.COMPONENT_KIND_FUNDAMENTAL,
                    fundamental_metric="pe_ratio",
                )
            ],
        )
        loop._evaluator.declared_formula_fundamentals = AsyncMock(return_value={})
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, False)])
        await loop._eval_pair(defn, "SCHD", throttle=0)
        assert loop._notify.EmitAlert.await_count == 0
        assert loop._fund_unavailable == set()

    @pytest.mark.asyncio
    async def test_empty_bars_not_assessed_no_alert(self):
        loop = self._loop(self._not_found)
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=[]))
        assert (
            await loop._eval_pair(self._blend(), "SCHD", throttle=0)
            == live_loop_module._EVAL_NO_BARS
        )
        loop._notify.EmitAlert.assert_not_awaited()
        assert loop._fund_unavailable == set()

    @pytest.mark.asyncio
    async def test_aapl_with_fundamentals_enters_normally(self):
        loop = self._loop(self._aapl_snapshot)
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        await loop._eval_pair(self._blend(), "AAPL", throttle=0)
        titles = [c.args[0].title for c in loop._notify.EmitAlert.await_args_list]
        assert titles == [f"Strategy {self._SID} entry on AAPL"]

    @pytest.mark.asyncio
    async def test_ac12_two_page_pit_history_loaded_and_entry_allowed(self):
        from tests.conftest import AAPL_PIT_PERIODS, fund_period
        from tests.test_backtest_fundamentals_guard import _proto_page

        old = [fund_period(datetime(2000, 1, 1).date() + timedelta(days=30 * i)) for i in range(60)]
        pages = {"": _proto_page(old, token="p2"), "p2": _proto_page(AAPL_PIT_PERIODS)}
        loop = self._loop(self._not_found)
        loop._marketdata.GetHistoricalFundamentals = AsyncMock(
            side_effect=lambda req, metadata=None, timeout=None: pages[req.page.page_token]
        )
        defn = analysis_pb2.StrategyDefinition(
            strategy_id="dy_gate",
            user_id="u1",
            components=[
                analysis_pb2.StrategyComponent(
                    ref_name="dy",
                    kind=analysis_pb2.COMPONENT_KIND_FUNDAMENTAL,
                    fundamental_metric="dividend_yield",
                )
            ],
        )
        loop._evaluator.declared_formula_fundamentals = AsyncMock(return_value={})
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(True, False)])
        await loop._eval_pair(defn, "AAPL", throttle=0)
        assert loop._marketdata.GetHistoricalFundamentals.await_count == 2
        fed = loop._evaluator.evaluate.await_args.args[4]
        assert len(fed) == len(old) + len(AAPL_PIT_PERIODS)
        assert loop._fund_unavailable == set()
        assert loop._last_state[("u1", "dy_gate", "AAPL")] is True


class TestStoredZeroAlertThrottle:
    """Feature 244 @AC-9: a stored alert_throttle_seconds of 0 reaches _eval_pair and disables
    the throttle."""

    @pytest.mark.asyncio
    async def test_stored_zero_throttle_reaches_eval_pair(self):
        loop = _make_loop()
        loop._cfg = snapshot_watcher(**{"engine.alert_throttle_seconds": 0})
        loop._db.fetch = AsyncMock(
            return_value=[
                {
                    "strategy_id": "s1",
                    "user_id": "u1",
                    "display_name": "S1",
                    "active": True,
                    "live_enabled": True,
                    "definition_json": {"signal_params": {"symbols": ["AAPL"]}},
                }
            ]
        )
        loop._eval_pair = AsyncMock()
        await loop._run_cycle()
        loop._eval_pair.assert_awaited()
        assert [call.args[2] for call in loop._eval_pair.await_args_list] == [0]

    @pytest.mark.asyncio
    async def test_zero_throttle_emits_an_alert_inside_the_old_window(self):
        loop = _make_loop()
        key = ("u1", "s1", "AAPL")
        defn = analysis_pb2.StrategyDefinition(strategy_id="s1", user_id="u1")
        bar_dt = datetime(2026, 4, 1, tzinfo=UTC)
        loop._last_state[key] = True
        loop._replayed.add(key)  # bypass replay so the exit transition is exercised directly
        loop._last_entry_at[key] = bar_dt - timedelta(days=1)
        loop._last_alert_ts[key] = time.monotonic() - 10
        loop._evaluator.evaluate = AsyncMock(return_value=[_decision(False, True)])
        loop._marketdata.GetBars = AsyncMock(return_value=SimpleNamespace(bars=[_bar_at(bar_dt)]))
        await loop._eval_pair(defn, "AAPL", throttle=0)
        loop._notify.EmitAlert.assert_awaited_once()


class _StopLoop(BaseException):
    """Ends run_forever after one iteration; not an Exception so the loop's handler can't eat it."""


class TestLiveLoopHeartbeat:
    """Feature 274 @AC-3: `live_loop: cycle complete` is the liveness signal for the alert."""

    @staticmethod
    def _one_iteration(monkeypatch):
        calls = []

        async def _sleep(_seconds):
            calls.append(_seconds)
            if len(calls) > 1:
                raise _StopLoop

        monkeypatch.setattr(live_loop_module.asyncio, "sleep", _sleep)
        return calls

    @staticmethod
    def _heartbeats(caplog):
        return [r for r in caplog.records if r.getMessage() == "live_loop: cycle complete"]

    @pytest.mark.asyncio
    async def test_successful_cycle_logs_exactly_one_heartbeat(self, monkeypatch, caplog):
        loop = _make_loop()
        loop._run_cycle = AsyncMock()
        self._one_iteration(monkeypatch)
        with caplog.at_level(logging.INFO), pytest.raises(_StopLoop):
            await loop.run_forever()
        loop._run_cycle.assert_awaited_once()
        assert len(self._heartbeats(caplog)) == 1

    @pytest.mark.asyncio
    async def test_failed_cycle_logs_error_not_heartbeat(self, monkeypatch, caplog):
        loop = _make_loop()
        loop._run_cycle = AsyncMock(side_effect=RuntimeError("boom"))
        self._one_iteration(monkeypatch)
        with caplog.at_level(logging.INFO), pytest.raises(_StopLoop):
            await loop.run_forever()
        assert self._heartbeats(caplog) == []
        assert "live_loop: cycle error: boom" in caplog.text

    @pytest.mark.asyncio
    async def test_skipped_cycle_logs_skipping_not_heartbeat(self, monkeypatch, caplog):
        loop = _make_loop()
        loop._run_cycle = AsyncMock()
        self._one_iteration(monkeypatch)
        async with loop._lock:
            with caplog.at_level(logging.INFO), pytest.raises(_StopLoop):
                await loop.run_forever()
        loop._run_cycle.assert_not_awaited()
        assert self._heartbeats(caplog) == []
        assert "live_loop: previous cycle still running — skipping" in caplog.text

    @pytest.mark.asyncio
    @pytest.mark.parametrize("value", (60, 90))
    async def test_run_forever_reads_interval_from_snapshot(self, monkeypatch, value):
        loop = _make_loop()
        loop._cfg = snapshot_watcher(**{"engine.eval_interval_seconds": value})
        loop._run_cycle = AsyncMock()
        calls = self._one_iteration(monkeypatch)
        with pytest.raises(_StopLoop):
            await loop.run_forever()
        assert calls[0] == value
