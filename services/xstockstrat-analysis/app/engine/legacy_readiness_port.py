"""Feature 385 — legacy readiness recomputed on stored inputs for the readiness parity job.

C-11 exception (design § 5): the parity job reuses the servicer's interactive readiness assembly
over RPC only (no repository, no pool), reading bars ``stored_only``; it ends with 381.
"""

from datetime import timedelta

from gen.analysis.v1 import analysis_pb2
from gen.common.v1 import common_pb2

from app.identity import owner_metadata
from app.services import sector_params
from app.services.evaluator import StrategyEvaluator
from app.services.readiness import compute_readiness_row

READINESS_WINDOW_DAYS = 400


class Redraw(Exception):
    """The pair's stored inputs cannot reproduce legacy readiness; ``reason`` names the input."""

    def __init__(self, reason: str):
        super().__init__(reason)
        self.reason = reason


class InputsUnknown(Exception):
    """A formula read failed, so whether the definition has fundamentals inputs is unknown."""


def readiness_range(day_end) -> "common_pb2.TimeRange":
    rng = common_pb2.TimeRange()
    rng.start.FromDatetime(day_end - timedelta(days=READINESS_WINDOW_DAYS))
    rng.end.FromDatetime(day_end)
    return rng


def _has_formula(definition) -> bool:
    return any(
        c.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA and c.formula_id
        for c in definition.components
    )


class LegacyReadinessPort:
    def __init__(self, svc):
        self._svc = svc

    async def has_inputs(self, user_id, definition, trace) -> bool:
        """True when the pair's readiness depends on sector overrides or fundamentals inputs."""
        if sector_params.has_overrides(definition):
            return True
        if not _has_formula(definition):
            return False
        meta = [*owner_metadata(user_id), ("x-trace-id", trace)]
        failures: dict = {}
        fmap = await self._svc._formula_fundamentals(definition, meta, failures=failures)
        if failures:
            raise InputsUnknown()
        return bool(fmap)

    async def compute(
        self,
        user_id,
        definition,
        symbol,
        rule,
        *,
        fingerprint,
        strategy_id,
        day_start,
        day_end,
        trace,
    ) -> dict:
        """Legacy ``readiness_json`` for one pair from stored bars, plus the input identity of the
        bars it read under ``IDENTITY_KEY``; raises ``Redraw``."""
        # Lazy: app.jobs imports the parity job, which imports this module.
        from app.jobs.evaluation_inputs import (
            IDENTITY_KEY,
            BenchmarkBars,
            InputOutage,
            has_session_bar,
            input_identity,
            load_primary_bars,
        )

        svc = self._svc
        meta = [*owner_metadata(user_id), ("x-trace-id", trace)]
        try:
            bars = await load_primary_bars(svc._marketdata, symbol, day_start, day_end, meta)
        except InputOutage as e:
            raise Redraw("bars") from e
        if not has_session_bar(bars, day_start, day_end):
            raise Redraw("bars")

        benchmark_bars = {}
        benchmarks = BenchmarkBars()
        for src in sorted({c.source_symbol for c in definition.components if c.source_symbol}):
            try:
                series = await benchmarks.get(
                    svc._marketdata, src, day_start, day_start, day_end, meta
                )
            except InputOutage as e:
                raise Redraw("benchmark") from e
            if series:
                benchmark_bars[src] = series
        benchmark_epoch = max((s[-1].time.seconds for s in benchmark_bars.values()), default=0)
        identity = input_identity(symbol, bars, benchmark_bars)

        sem = svc._readiness_materializer_bars_sem
        failures: dict = {}
        formula_fund_map = await svc._formula_fundamentals(definition, meta, failures=failures)
        fundamentals = await svc._load_fundamentals(
            symbol, definition, meta, sem=sem, failures=failures
        )
        fund_snap = await svc._load_fundamentals_snapshot(
            definition, symbol, meta, formula_fund_map, sem=sem, failures=failures
        )
        if failures:
            raise Redraw("fundamentals")

        errors: list = []

        async def _stored(_symbol, _range, _meta):
            try:
                return list(bars)
            except Exception as e:
                errors.append(e)
                raise

        staged = await compute_readiness_row(
            symbol,
            fetch_bars=_stored,
            bars_sem=sem,
            evaluator=StrategyEvaluator(svc._indicators, meta, component_sem=None),
            definition=await svc._sector_definition(definition, symbol, meta),
            range_msg=readiness_range(day_end),
            propagation_meta=meta,
            benchmark_bars=benchmark_bars or None,
            rule=rule,
            fingerprint=fingerprint,
            strategy_id=strategy_id,
            user_id=user_id,
            now=day_end,
            valid_until=day_end,
            benchmark_epoch=benchmark_epoch,
            fundamentals=fundamentals,
            formula_fundamentals=formula_fund_map,
            formula_fundamentals_data=fund_snap,
        )
        if errors:
            raise Redraw("bars_error")
        return {**staged["readiness_json"], IDENTITY_KEY: identity}
