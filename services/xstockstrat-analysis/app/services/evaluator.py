"""
Shared strategy evaluator for xstockstrat-analysis.
Reused by RunBacktest (feature 047) and the live runtime (feature 048).

Entry point:
    evaluator = StrategyEvaluator(indicators_stub, propagation_meta=())
    decisions = await evaluator.evaluate(definition, bars, signals_map)
    # returns list[BarDecision] — one per bar

BarDecision has fields: bar_index (int), entry (bool), exit (bool), conviction (float).
"""

import asyncio
import json
import logging
import math
from dataclasses import dataclass
from datetime import UTC
from typing import Any

import grpc
from gen.analysis.v1 import analysis_pb2
from gen.indicators.v1 import indicators_pb2
from google.protobuf.json_format import MessageToDict
from google.protobuf.struct_pb2 import Struct

from app.identity import owner_metadata
from app.services import sector_params

log = logging.getLogger(__name__)

# Below this in-window overlap ratio between a benchmark (source_symbol) component's dates and
# the evaluated symbol's trading days, log a WARN so silent calendar-sparsity is observable.
_SOURCE_JOIN_SPARSITY_WARN = 0.5


def _bar_date(bar):
    """Trading-day date key for a marketdata bar (feature 152).

    Uses the same ``bar.time.ToDatetime(tzinfo=UTC)`` transform the live loop already
    relies on (``live_loop.py``); the date component is the join key that aligns a
    benchmark component's output series onto the evaluated symbol's timeline. Robust to
    per-symbol intraday timestamp differences, and lookahead-safe (benchmark date D maps
    only to evaluated date D — never a future bar). The real timestamp field is
    ``bar.time`` (NOT ``bar.timestamp``)."""
    return bar.time.ToDatetime(tzinfo=UTC).date()


@dataclass
class FundamentalPeriod:
    """One point-in-time fundamentals filing for the evaluated symbol (feature 198).

    ``filed_date`` is a ``datetime.date`` (when the filing became public); ``values`` maps a
    metric name (e.g. ``"pe_ratio"``, ``"eps"``) to its value, or ``None`` when the filing did not
    report it. The servicer builds these from marketdata ``HistoricalFundamentalsPeriod`` protos so
    the evaluator stays proto-free and unit-testable.
    """

    filed_date: Any  # datetime.date
    values: dict


def _needs_eval_dates(definition, formula_fund_map: dict | None = None) -> bool:
    """True when any component needs the bar-date timeline: a ``source_symbol`` benchmark
    (feature 152), a ``COMPONENT_KIND_FUNDAMENTAL`` operand (feature 198), or a fundamentals-only
    ``CUSTOM_FORMULA`` component whose ``formula_id`` declares fundamentals inputs (feature 200 —
    the PIT epoch series is as-of-bar-date, so it needs the timeline; without the map here the
    branch would broadcast nothing → silent hold, design R4/R5)."""
    fmap = formula_fund_map or {}
    return any(
        c.source_symbol
        or c.kind == analysis_pb2.COMPONENT_KIND_FUNDAMENTAL
        or (c.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA and bool(fmap.get(c.formula_id)))
        for c in definition.components
    )


def _fundamental_as_of_series(metric: str, eval_dates: list, fundamentals: list | None) -> list:
    """Carry-forward as-of series for a fundamental metric (feature 198 — no look-ahead, T+1).

    For each evaluated bar date ``d``, the value is ``metric`` from the LATEST filing whose
    ``filed_date`` is **strictly before** ``d`` (T+1 availability — a filing is usable only the day
    after it was filed), carried forward until the next filing; ``None`` before the first such
    filing. Never a future filing (the no-look-ahead guarantee). A None-valued metric on the latest
    filing yields None for that span (the filing simply did not report it)."""
    n = len(eval_dates) if eval_dates else 0
    if not fundamentals or not eval_dates:
        return [None] * n
    periods = sorted(fundamentals, key=lambda p: p.filed_date)
    out: list = []
    for d in eval_dates:
        val = None
        for p in periods:
            if p.filed_date < d:
                val = p.values.get(metric)
            else:
                break
        out.append(val)
    return out


# A refusal of a formula the caller cannot read; imported by the servicer's fundamentals
# classification.
UNREADABLE_FORMULA_CODES = (grpc.StatusCode.NOT_FOUND, grpc.StatusCode.PERMISSION_DENIED)


class FormulaExecutionError(Exception):
    """A custom-formula component failed to execute or returned an out-of-contract
    series (feature 067). Carries the ``formula_id`` and the indicators ``resp.error``
    so the RunBacktest loop can stamp a distinct ``NO_TRADE_REASON_FORMULA_ERROR``
    diagnostic. Mirrors the failure-carrying shape of ``servicer._InsufficientData``.
    ``code`` (a gRPC status name) is set only for an owner-unreadable refusal."""

    def __init__(self, formula_id: str, error: str, code: str = "", exit_reason: int = 0):
        super().__init__(f"formula {formula_id} failed: {error}")
        self.formula_id = formula_id
        self.error = error
        self.code = code
        self.exit_reason = exit_reason


def _finite_or_none(v) -> float | None:
    """Normalize a decoded series element: ``None``/``NaN``/``Inf`` → ``None``,
    otherwise the value as a ``float``. A non-numeric element is treated as ``None``
    (out of a numeric series' contract)."""
    if v is None:
        return None
    try:
        f = float(v)
    except (TypeError, ValueError):
        return None
    return f if math.isfinite(f) else None


def _decode_formula_output(formula_id: str, resp) -> dict:
    """Shared ``ExecuteFormula`` response decode (feature 200): raise ``FormulaExecutionError`` on
    ``not resp.success`` and on the ``MessageToDict`` ``ValueError`` (NaN/Inf — never a fabricated
    value, fails.md:87), else return the decoded ``output`` dict. Reused by the indicator-only list
    path (which then enforces its ``len==n`` + ``"value"``-required policy) and the
    fundamentals-only scalar-broadcast path."""
    if not resp.success:
        raise FormulaExecutionError(formula_id, resp.error, exit_reason=resp.exit_reason)
    try:
        return MessageToDict(resp.output)
    except ValueError as e:
        raise FormulaExecutionError(formula_id, resp.error or str(e)) from e


def _is_transient_formula_error(exc: BaseException) -> bool:
    if isinstance(exc, grpc.RpcError):
        return True
    return (
        isinstance(exc, FormulaExecutionError)
        and exc.exit_reason == indicators_pb2.SANDBOX_EXIT_REASON_TIMEOUT
    )


_SUPPORTED_INDICATORS = {"SMA", "EMA", "RSI", "MACD", "BB", "ATR", "VWAP", "STOCH"}

# Single source of the fundamentals vocabulary (feature 200): the closed FundamentalMetric enum int
# → its snake_case data-key (the marketdata.Fundamentals field name the sandbox reads from `data`).
# This is the ONE enum→key lowering site (design R3); the feature-198 write-time allow-list
# `_FUNDAMENTAL_METRICS` is DERIVED from its values so the two never drift (design R4/R5 Obj-5).
_FUNDAMENTAL_METRIC_DATA_KEY: dict[int, str] = {
    indicators_pb2.FUNDAMENTAL_METRIC_MARKET_CAP: "market_cap",
    indicators_pb2.FUNDAMENTAL_METRIC_PE_RATIO: "pe_ratio",
    indicators_pb2.FUNDAMENTAL_METRIC_PB_RATIO: "pb_ratio",
    indicators_pb2.FUNDAMENTAL_METRIC_DIVIDEND_YIELD: "dividend_yield",
    indicators_pb2.FUNDAMENTAL_METRIC_EPS: "eps",
    indicators_pb2.FUNDAMENTAL_METRIC_BETA: "beta",
    indicators_pb2.FUNDAMENTAL_METRIC_ROE: "roe",
    indicators_pb2.FUNDAMENTAL_METRIC_DEBT_TO_EQUITY: "debt_to_equity",
    indicators_pb2.FUNDAMENTAL_METRIC_PRICE: "price",
    indicators_pb2.FUNDAMENTAL_METRIC_YEAR_HIGH: "year_high",
    indicators_pb2.FUNDAMENTAL_METRIC_YEAR_LOW: "year_low",
}


def fundamental_component_inputs(
    metric_enum_ints, eval_dates: list, fundamentals: list | None
) -> tuple[list[str], dict[str, list]]:
    """``(data_keys, per_metric)`` a fundamentals-only formula is fed (feature 200): the declared
    metrics lowered to data keys and their as-of series. ``([], {})`` when either is empty. Shared
    by the evaluator and the feature-215 guard so "would execute" can never drift from execution."""
    data_keys = [
        _FUNDAMENTAL_METRIC_DATA_KEY[m]
        for m in metric_enum_ints
        if m in _FUNDAMENTAL_METRIC_DATA_KEY
    ]
    if not data_keys or not eval_dates:
        return [], {}
    return data_keys, {k: _fundamental_as_of_series(k, eval_dates, fundamentals) for k in data_keys}


def component_would_execute(data_keys: list[str], per_metric: dict[str, list]) -> bool:
    """True iff some epoch has a non-None value for some declared key — exactly the OR of the
    per-epoch ``if present:`` check in ``_fundamentals_formula_series``."""
    return any(v is not None for k in data_keys for v in per_metric.get(k, ()))


# Canonical fundamental-metric vocabulary a COMPONENT_KIND_FUNDAMENTAL operand may reference
# (feature 198) — DERIVED from the enum lowering map above (one list, one place).
_FUNDAMENTAL_METRICS = frozenset(_FUNDAMENTAL_METRIC_DATA_KEY.values())

# First entry ("value") is the primary series a bare ref_name resolves to; the rest are
# addressable as "<ref_name>.<series>". Must mirror xstockstrat-indicators' indicators_engine.py.
_INDICATOR_SERIES = {
    "SMA": ("value",),
    "EMA": ("value",),
    "RSI": ("value",),
    "MACD": ("value", "signal", "histogram"),
    "BB": ("value", "upper", "lower"),
    "ATR": ("value",),
    "VWAP": ("value",),
    "STOCH": ("value", "d"),
}

_SUPPORTED_FNS = {"crosses_above", "crosses_below", ">", "<", ">=", "<="}


@dataclass
class BarDecision:
    bar_index: int
    entry: bool
    exit: bool
    conviction: float  # 0.0–1.0


class StrategyEvaluator:
    """
    Evaluates a StrategyDefinition against a window of OHLCV bars.

    Design constraints (AC-5, feature 048 reuse):
    - No backtest-only imports, parameters, or side effects in this class.
    - Accepts StrategyDefinition proto message, a list of OHLCV bar dicts, and an
      active signals_map (dict[source, list[signal]]) matching the RunBacktest convention.
    - Returns per-bar BarDecision list; no look-ahead (bar i only uses data from bars 0..i).
    """

    def __init__(
        self,
        indicators_stub,
        propagation_meta=(),
        component_sem=None,
        raise_unreadable=False,
        call_timeout_s: float | None = None,
    ):
        """
        indicators_stub: IndicatorsServiceStub — used to compute built-in indicators
                         and execute custom formulas bar by bar.
        propagation_meta: list of (key, value) tuples propagated from inbound request.
        component_sem: optional asyncio.Semaphore. None ⇒ per-component assembly runs
                       SERIAL (the load-bearing contract the backtest/score sites rely on);
                       a semaphore ⇒ components are dispatched concurrently under that bound
                       (feature 176, FR-3). Reassembly is keyed by ref_name, so the concurrent
                       path is byte-identical to the serial one regardless of gather order.
        raise_unreadable: a formula the owner cannot read (indicators NOT_FOUND) raises
                       FormulaExecutionError (backtest) instead of skipping the component.
        call_timeout_s: gRPC deadline on every indicators call; None (the default) sends none.
        """
        self._indicators = indicators_stub
        self._meta = propagation_meta
        self._component_sem = component_sem
        self._raise_unreadable = raise_unreadable
        self._call_timeout_s = call_timeout_s
        self.unreadable_formulas: set[str] = set()

    def for_owner(self, owner: str) -> "StrategyEvaluator":
        """A clone whose indicators calls carry ``owner`` as ``x-user-id``; raises ValueError for an
        empty or `system` owner."""
        return StrategyEvaluator(
            self._indicators,
            owner_metadata(owner),
            self._component_sem,
            self._raise_unreadable,
            self._call_timeout_s,
        )

    def _call_kw(self) -> dict:
        return {} if self._call_timeout_s is None else {"timeout": self._call_timeout_s}

    async def _execute_formula(self, comp, request, unreadable_sink=None):
        """``ExecuteFormula``, or ``None`` when the owner cannot read ``comp.formula_id`` (the
        component is skipped). Never surfaces as the feature-185 ``"unavailable"`` RpcError."""
        try:
            return await self._indicators.ExecuteFormula(
                request, metadata=self._meta, **self._call_kw()
            )
        except grpc.aio.AioRpcError as e:
            if self._raise_unreadable and e.code() in UNREADABLE_FORMULA_CODES:
                # Never e.details(): the PERMISSION_DENIED detail names the foreign author.
                raise FormulaExecutionError(
                    comp.formula_id, "not readable by owner", e.code().name
                ) from e
            if unreadable_sink is not None and e.code() in UNREADABLE_FORMULA_CODES:
                # Per candidate, so outside the per-evaluator log dedupe below.
                unreadable_sink.add(comp.ref_name)
            elif e.code() != grpc.StatusCode.NOT_FOUND:
                raise
            if comp.formula_id not in self.unreadable_formulas:
                self.unreadable_formulas.add(comp.formula_id)
                log.warning("formula %s not readable by owner", comp.formula_id)
            return None

    async def evaluate(
        self,
        definition,  # analysis_pb2.StrategyDefinition
        bars: list,  # list of OHLCV bar proto messages with .close, .timestamp
        signals_map: dict[str, list] | None = None,
        benchmark_bars: dict | None = None,
        fundamentals: list | None = None,
        formula_fundamentals: dict | None = None,
        formula_fundamentals_data: list | None = None,
        sector_by_bar: list[int] | None = None,
    ) -> list[BarDecision]:
        """
        Compute per-bar entry/exit decisions for the given strategy definition.

        Thin back-compat wrapper: returns only the ``list[BarDecision]`` so existing callers
        (the feature-048 live loop, list-mocking tests) are unaffected. Diagnostics-bearing
        callers use ``evaluate_with_series`` for the computed component series (feature 064).

        ``benchmark_bars`` (feature 152) maps a component's ``source_symbol`` to that
        symbol's preloaded bars; a component with a ``source_symbol`` absent from the map
        resolves to hold (see ``_assemble_component_series``).
        """
        decisions, _ = await self.evaluate_with_series(
            definition,
            bars,
            signals_map,
            benchmark_bars,
            fundamentals,
            formula_fundamentals,
            formula_fundamentals_data,
            sector_by_bar,
        )
        return decisions

    async def evaluate_with_series(
        self,
        definition,  # analysis_pb2.StrategyDefinition
        bars: list,  # list of OHLCV bar proto messages with .close, .timestamp
        signals_map: dict[str, list] | None = None,
        benchmark_bars: dict | None = None,
        fundamentals: list | None = None,
        formula_fundamentals: dict | None = None,
        formula_fundamentals_data: list | None = None,
        sector_by_bar: list[int] | None = None,
    ) -> tuple[list[BarDecision], dict[str, list]]:
        """
        Like ``evaluate`` but also returns the computed ``component_series`` dict (feature 064).

        Steps:
        1. Validate definition (FR-5): check components, entry_rule, exit_rule.
        2. Compute component series for all bars (no look-ahead).
        3. Evaluate entry_rule and exit_rule condition trees bar by bar.
        4. Return (one BarDecision per bar, component_series).

        ``component_series`` maps a bare ``ref_name`` to its primary series and every emitted
        series to ``<ref_name>.<series>`` — the same keys ``_eval_condition`` resolves against.
        """
        if not bars:
            return [], {}

        _validate_definition(definition)

        closes = [b.close for b in bars]
        # Computed lazily: the no-source path must never touch bar.time, or list-mocked bars
        # without a .time field break and byte-identity is lost. Fundamentals also need dates (198).
        eval_dates = (
            [_bar_date(b) for b in bars]
            if _needs_eval_dates(definition, formula_fundamentals)
            else None
        )

        if sector_by_bar is None or not sector_params.has_overrides(definition):
            # No per-bar sector resolution: overrides (if any) resolve to their defaults.
            sector_by_bar = [sector_params.UNSPECIFIED] * len(closes)

        component_series = {}
        for comp in definition.components:
            series_map = await self._assemble_sector_resolved(
                definition,
                comp,
                sector_by_bar,
                closes,
                eval_dates,
                benchmark_bars,
                fundamentals,
                formula_fundamentals,
                formula_fundamentals_data,
            )
            primary = series_map.get("value", [None] * len(closes))
            component_series[comp.ref_name] = primary
            for series_name, series in series_map.items():
                component_series[f"{comp.ref_name}.{series_name}"] = series

        entry_rule = json.loads(definition.entry_rule) if definition.entry_rule else None
        exit_rule = json.loads(definition.exit_rule) if definition.exit_rule else None

        decisions = []
        for i in range(len(bars)):
            entry = _eval_condition(entry_rule, component_series, i) if entry_rule else False
            exit_ = _eval_condition(exit_rule, component_series, i) if exit_rule else False
            conviction = 1.0 if entry else 0.0
            decisions.append(
                BarDecision(bar_index=i, entry=entry, exit=exit_, conviction=conviction)
            )
        return decisions, component_series

    async def evaluate_conditions_traced(
        self,
        definition,  # analysis_pb2.StrategyDefinition
        bars: list,
        symbol: str,
        signals_map: dict[str, list]
        | None = None,  # reserved (entry-rule leaves are component refs)
        *,
        rule: str = "entry",
        benchmark_bars: dict | None = None,
        fundamentals: list | None = None,
        formula_fundamentals: dict | None = None,
        formula_fundamentals_data: list | None = None,
    ) -> dict:
        """Additive sibling (feature 083). Trace the ``entry_rule`` (default) or, with
        ``rule="exit"`` (feature 097), the ``exit_rule`` condition leaves at the LAST bar —
        each leaf's ``lhs_value``, ``threshold``, ``fn``, PASS/SOFT/FAIL ``state`` and
        normalized ``distance_to_threshold`` — plus a deterministic conviction ordinal.

        ``rule`` selects which rule tree is traced (``"entry"`` for signal/watchlist candidates,
        ``"exit"`` for held+attributed candidates); the default preserves every existing caller.

        Does NOT touch ``evaluate`` / ``evaluate_with_series`` / ``_eval_condition``'s bool
        contract — the live loop and the frozen backtest conviction depend on them
        (insights.md 2026-07-08). Reuses the same ``_compute_component`` / ``component_series``
        assembly, so the traced values come from the identical ``_resolve_term`` lookups.

        Returns a ``SymbolReadiness``-shaped dict (snake_case) the servicer maps to proto:
        ``{symbol, conviction, passing_conditions, total_conditions, conditions:[…]}``.
        """
        if not bars:
            # Empty-bars logging is the CALLER's responsibility, not this shared function's: it
            # also runs in _compute_opportunities' per-user compute, where a WARN here would flood.
            return _empty_readiness(symbol)
        _validate_definition(definition)
        # Per call, never instance state: one evaluator is shared across gathered candidates.
        unreadable: set[str] = set()
        closes = [b.close for b in bars]
        eval_dates = (
            [_bar_date(b) for b in bars]
            if _needs_eval_dates(definition, formula_fundamentals)
            else None
        )
        component_series: dict[str, list] = {}
        if self._component_sem is None:
            # SERIAL — byte-for-byte the pre-176 behavior; the backtest (:1463) and score
            # (:2892, which already holds _component_series_sem) sites depend on this.
            for comp in definition.components:
                series_map = await self._assemble_component_series(
                    comp,
                    closes,
                    eval_dates,
                    benchmark_bars,
                    fundamentals,
                    formula_fundamentals,
                    formula_fundamentals_data,
                    unreadable_sink=unreadable,
                )
                primary = series_map.get("value", [None] * len(closes))
                component_series[comp.ref_name] = primary
                for series_name, series in series_map.items():
                    component_series[f"{comp.ref_name}.{series_name}"] = series
        else:
            # CONCURRENT — one coroutine per component under the shared bound. No
            # return_exceptions: a FormulaExecutionError still propagates, matching serial scope.
            async def _assemble(comp):
                async with self._component_sem:
                    return comp.ref_name, await self._assemble_component_series(
                        comp,
                        closes,
                        eval_dates,
                        benchmark_bars,
                        fundamentals,
                        formula_fundamentals,
                        formula_fundamentals_data,
                        unreadable_sink=unreadable,
                    )

            # gather preserves input order, so `assembled` is in definition.components order —
            # the reassembly below is byte-for-byte identical to the serial loop.
            assembled = await asyncio.gather(*[_assemble(comp) for comp in definition.components])
            for ref_name, series_map in assembled:
                primary = series_map.get("value", [None] * len(closes))
                component_series[ref_name] = primary
                for series_name, series in series_map.items():
                    component_series[f"{ref_name}.{series_name}"] = series
        rule_src = definition.exit_rule if rule == "exit" else definition.entry_rule
        parsed_rule = json.loads(rule_src) if rule_src else None
        last = len(bars) - 1
        return trace_rule(parsed_rule, component_series, symbol, last, unreadable)

    async def _assemble_sector_resolved(
        self, definition, comp, sectors: list[int], closes: list[float], *assemble_args
    ) -> dict[str, list[float | None]]:
        """Feature 217: compute ``comp`` once per DISTINCT per-sector param set over the full
        window (correct warm-up at any mid-window sector boundary), then stitch bar i from the
        variant its as-of sector resolves to. No override on ``comp`` → one compute, unchanged."""
        variants = sector_params.component_variants(definition, comp, sectors)
        if len(variants) == 1:
            return await self._assemble_component_series(variants[0][0], closes, *assemble_args)
        n = len(closes)
        stitched: dict[str, list[float | None]] = {}
        for variant, idxs in variants:
            series_map = await self._assemble_component_series(variant, closes, *assemble_args)
            for name, series in series_map.items():
                out = stitched.setdefault(name, [None] * n)
                for i in idxs:
                    out[i] = series[i]
        return stitched

    async def _compute_component(
        self, comp, closes: list[float], *, unreadable_sink=None
    ) -> dict[str, list[float | None]]:
        """
        Compute a single component's output series over all bars.

        Returns a mapping of series name → aligned list (len == len(closes)). Every
        component yields at least a "value" series (the primary output); multi-output
        indicators/formulas add extra named series (e.g. "upper"/"lower" for BB,
        "signal"/"histogram" for MACD), which become addressable in rules as
        "<ref_name>.<series>".
        """
        n = len(closes)
        if comp.kind == analysis_pb2.COMPONENT_KIND_BUILTIN_INDICATOR:
            resp = await self._indicators.ComputeIndicator(
                indicators_pb2.ComputeIndicatorRequest(
                    indicator=comp.indicator,
                    values=closes,
                    params=dict(comp.params),
                ),
                metadata=self._meta,
                **self._call_kw(),
            )
            return align_indicator_points(resp.result, n)
        elif comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA:
            input_struct = Struct()
            input_struct.update({"close": closes})
            # Numeric params go in input_params, never input_data (which carries only the series).
            params_struct = Struct()
            params_struct.update(dict(comp.params))
            resp = await self._execute_formula(
                comp,
                indicators_pb2.ExecuteFormulaRequest(
                    formula_id=comp.formula_id,
                    input_data=input_struct,
                    input_params=params_struct,
                ),
                unreadable_sink=unreadable_sink,
            )
            if resp is None:
                return {"value": [None] * n}
            # Shared decode (raises FormulaExecutionError on failure / NaN / Inf — never a
            # fabricated value). The list path below enforces its len==n + "value"-required policy.
            output = _decode_formula_output(comp.formula_id, resp)
            series: dict[str, list[float | None]] = {}
            for key, raw in output.items():
                # Scalar (non-list) values are dropped; scalar-broadcast is deferred.
                if not isinstance(raw, list):
                    continue
                # Require len == n and raise on any mismatch: a user formula has no warm-up-head
                # invariant to tail-align against, so tail-aligning a short list misaligns bars.
                if len(raw) != n:
                    raise FormulaExecutionError(
                        comp.formula_id,
                        resp.error or f"series '{key}' length {len(raw)} != {n} bars",
                    )
                series[key] = [_finite_or_none(v) for v in raw]
            if "value" not in series:
                # An absent/empty "value" series is a failure, not a silent [None] * n.
                raise FormulaExecutionError(
                    comp.formula_id, resp.error or "formula output missing a 'value' series"
                )
            return series
        return {"value": [None] * n}

    async def _fundamentals_formula_series(
        self,
        comp,
        n: int,
        eval_dates: list,
        fundamentals: list | None,
        metric_enum_ints: list,
        *,
        unreadable_sink=None,
    ) -> dict[str, list[float | None]]:
        """Fundamentals-only formula operand (feature 200): score the declared fundamentals once per
        filing-boundary epoch and broadcast each scalar output across the epoch span.

        - Per declared metric, the as-of scalar series via ``_fundamental_as_of_series`` (strict
          ``filed_date < bar_date`` T+1 — structurally no look-ahead, no ``close`` is ever fed).
        - An **epoch** is a contiguous span where the tuple of per-metric as-of values is constant
          (derived from the as-of series, so both the None→value T+1 step and a value→None drop
          bound an epoch): O(filings) ``ExecuteFormula`` calls, not O(bars).
        - An all-``None`` epoch (pre-first-filing / whole row missing) **skips** the call and holds
          ``None`` across the span (never a fabricated score — FR-6/@AC-5).
        - Otherwise the ``input_data`` **omits** the absent (``None``) metrics — omit-absent, so a
          non-reporting metric neutral-drops rather than scoring as ``0.0`` (feature-200 option b,
          @AC-8) — and every finite scalar output is broadcast (value/quality/composite)."""
        data_keys, per_metric = fundamental_component_inputs(
            metric_enum_ints, eval_dates, fundamentals
        )
        if not data_keys or not eval_dates:
            return {"value": [None] * n}
        params_struct = Struct()
        params_struct.update(dict(comp.params))
        series: dict[str, list[float | None]] = {}
        epochs = 0
        executed = 0
        i = 0
        while i < n:
            epoch_vals = tuple(per_metric[k][i] for k in data_keys)
            j = i + 1
            while j < n and tuple(per_metric[k][j] for k in data_keys) == epoch_vals:
                j += 1
            epochs += 1
            present = {k: v for k, v in zip(data_keys, epoch_vals) if v is not None}
            if present:
                executed += 1
                input_struct = Struct()
                input_struct.update(present)
                resp = await self._execute_formula(
                    comp,
                    indicators_pb2.ExecuteFormulaRequest(
                        formula_id=comp.formula_id,
                        input_data=input_struct,
                        input_params=params_struct,
                    ),
                    unreadable_sink=unreadable_sink,
                )
                if resp is None:
                    return {"value": [None] * n}
                output = _decode_formula_output(comp.formula_id, resp)
                for key, raw in output.items():
                    val = _finite_or_none(raw)
                    lst = series.setdefault(key, [None] * n)
                    for b in range(i, j):
                        lst[b] = val
            # else: all-None epoch → hold None across [i, j) (no ExecuteFormula, no fabrication)
            i = j
        if "value" not in series:
            series["value"] = [None] * n
        # Deployable observability: did the fundamentals formula execute and produce a composite?
        # (epochs total vs executed; an all-None epoch is skipped → held None → no trades).
        comp_vals = [v for v in series.get("composite", []) if v is not None]
        log.debug(
            "fundamentals formula=%s ref=%s bars=%d epochs=%d executed=%d composite_non_none=%d%s",
            comp.formula_id,
            comp.ref_name,
            n,
            epochs,
            executed,
            len(comp_vals),
            f" range=[{min(comp_vals):.4f},{max(comp_vals):.4f}]" if comp_vals else "",
        )
        return series

    async def declared_formula_warmups(self, definition) -> dict[str, int]:
        """Build ``{formula_id: declared warmup_period}`` for a definition's custom-formula
        components via ``GetFormula`` (feature 152).

        Used by the live loop to size a formula-*benchmark* component's warmup with
        ``warmup.required_prefix_bars`` — the live path has no formula-warmup cache of its
        own, so without this a custom-formula benchmark gate would silently under-warm on
        live. An unreachable formula caches 0 (never fails evaluation). The backtest servicer
        keeps its own cache variant (``_declared_formula_warmup``) that additionally records
        soft-delete warnings (feature 086); this method is the live counterpart."""
        cache: dict[str, int] = {}
        for comp in definition.components:
            if (
                comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA
                and comp.formula_id
                and comp.formula_id not in cache
            ):
                try:
                    formula = await self._indicators.GetFormula(
                        indicators_pb2.GetFormulaRequest(formula_id=comp.formula_id),
                        metadata=self._meta,
                        **self._call_kw(),
                    )
                    cache[comp.formula_id] = int(getattr(formula, "warmup_period", 0) or 0)
                except grpc.RpcError:
                    cache[comp.formula_id] = 0
        return cache

    async def declared_formula_fundamentals(self, definition, failures=None) -> dict[str, list]:
        """Feature 200 — build ``{formula_id: [FundamentalMetric enum int]}`` for a definition's
        custom-formula components that declare ``fundamental_inputs``, via ``GetFormula``. The live
        counterpart of the servicer's ``_formula_fundamentals`` (the live loop holds no indicators
        stub of its own, so it routes through the evaluator's). An unreachable formula is treated as
        non-fundamental (``[]``, omitted) — routes indicator-only (fed ``close``), never a silent
        wrong score. Only non-empty entries are returned, so an empty map means no such operand."""
        out: dict[str, list] = {}
        seen: set[str] = set()
        for comp in definition.components:
            if (
                comp.kind != analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA
                or not comp.formula_id
                or comp.formula_id in seen
            ):
                continue
            seen.add(comp.formula_id)
            try:
                formula = await self._indicators.GetFormula(
                    indicators_pb2.GetFormulaRequest(formula_id=comp.formula_id),
                    metadata=self._meta,
                    **self._call_kw(),
                )
                metrics = [int(m) for m in getattr(formula, "fundamental_inputs", [])]
            # Do not merge with servicer._formula_fundamentals: a refusal must still record UNKNOWN
            # here — live behaviour pinned by test.
            except grpc.RpcError as e:
                if (
                    self._call_timeout_s is not None
                    and getattr(e, "code", lambda: None)() == grpc.StatusCode.DEADLINE_EXCEEDED
                ):
                    raise
                metrics = []
                if failures is not None:
                    # Lazy import: fundamentals_guard imports this module.
                    from app.services.fundamentals_guard import Availability

                    failures[("formula", comp.formula_id)] = Availability.UNKNOWN
            if metrics:
                out[comp.formula_id] = metrics
        return out

    async def _assemble_component_series(
        self,
        comp,
        closes: list[float],
        eval_dates: list,
        benchmark_bars: dict | None = None,
        fundamentals: list | None = None,
        formula_fundamentals: dict | None = None,
        formula_fundamentals_data: list | None = None,
        *,
        unreadable_sink=None,
    ) -> dict[str, list[float | None]]:
        """Compute a component's output series, honoring an optional ``source_symbol``
        benchmark operand (feature 152) and the fundamental operand (feature 198).

        This is the single computation unit behind every StrategyComponent-consuming
        site (backtest, live, readiness/opportunities, GetIndicatorSeries), so a
        ``source_symbol`` component behaves identically everywhere.

        - Empty ``source_symbol`` → delegates to ``_compute_component(comp, closes)``
          unchanged (byte-identical to the pre-feature-152 path).
        - Truthy ``source_symbol`` → computes the indicator/formula on the *benchmark's*
          own contiguous closes (compute-then-align: ``align_indicator_points`` / the
          formula ``len==n`` policy assume a contiguous warm-up head, so a gap-injected
          input would misalign), then LEFT-JOINs each output series onto ``eval_dates``
          keyed on the trading-day date. A missing benchmark date → ``None`` (the leaf
          reads hold/false via ``_resolve_term``); no forward-fill; the evaluated symbol
          is never reindexed; no lookahead (date D → date D only).
        - Truthy ``source_symbol`` but no bars supplied for it → all-``None`` (safe hold),
          NEVER computed on the evaluated ``closes``. Callers that do not preload a
          benchmark therefore degrade to hold rather than to a wrong-symbol value.
        """
        n = len(closes)
        # Fundamental operand (feature 198): a point-in-time metric series carry-forward-aligned
        # onto the evaluated symbol's bar dates, resolved as-of each bar (filed_date < bar_date,
        # T+1 — no look-ahead). No indicator/formula compute; source_symbol is ignored (the operand
        # is the EVALUATED symbol's fundamentals). No preloaded fundamentals → all-None (safe hold).
        if comp.kind == analysis_pb2.COMPONENT_KIND_FUNDAMENTAL:
            return {
                "value": _fundamental_as_of_series(
                    comp.fundamental_metric, eval_dates, fundamentals
                )
            }

        # Fundamentals-only CUSTOM_FORMULA operand (feature 200): fed only its declared fundamentals
        # (never OHLCV closes), scored once per filing-boundary epoch, broadcast across the span.
        fmap = formula_fundamentals or {}
        if comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA and fmap.get(comp.formula_id):
            # The 200-formula channel is SEPARATE from the 198-operand channel (`fundamentals`):
            # a non-backtest surface passes the snapshot via `formula_fundamentals_data` while
            # `fundamentals` stays PIT for the 198 operand (C-16 PRESERVE @feature-198). It defaults
            # to `fundamentals` (backtest, where both channels are the same PIT list).
            fdata = (
                formula_fundamentals_data if formula_fundamentals_data is not None else fundamentals
            )
            return await self._fundamentals_formula_series(
                comp, n, eval_dates, fdata, fmap[comp.formula_id], unreadable_sink=unreadable_sink
            )

        source_symbol = comp.source_symbol
        if not source_symbol:
            return await self._compute_component(comp, closes, unreadable_sink=unreadable_sink)

        bench_bars = (benchmark_bars or {}).get(source_symbol)
        if not bench_bars:
            return {"value": [None] * n}

        bench_closes = [b.close for b in bench_bars]
        bench_series = await self._compute_component(
            comp, bench_closes, unreadable_sink=unreadable_sink
        )

        # date → benchmark index (last bar wins on a duplicate date — daily bars are unique)
        idx_by_date: dict = {}
        for i, b in enumerate(bench_bars):
            idx_by_date[_bar_date(b)] = i

        matched = sum(1 for d in eval_dates if d in idx_by_date)
        if eval_dates and matched / len(eval_dates) < _SOURCE_JOIN_SPARSITY_WARN:
            log.warning(
                "benchmark source_symbol=%s ref=%s: only %d/%d evaluated bars matched a "
                "benchmark trading day — benchmark gate reads hold on the rest",
                source_symbol,
                comp.ref_name,
                matched,
                len(eval_dates),
            )

        aligned: dict[str, list[float | None]] = {}
        for name, series in bench_series.items():
            aligned[name] = [
                series[idx_by_date[d]] if d in idx_by_date else None for d in eval_dates
            ]
        return aligned


def align_indicator_points(result_points, n: int) -> dict[str, list[float | None]]:
    """Tail-align ``ComputeIndicatorResponse.result`` points to the ``n`` input bars.

    The indicators servicer omits warm-up rows (the engine's contiguous NaN head)
    from its result without preserving indices, so a shorter result describes the
    LAST ``len(result_points)`` bars. Placing point ``i`` at bar
    ``i + (n - len(result_points))`` restores bar alignment; the leading bars stay
    ``None`` as warm-up. Relies on the invariant that the only absent rows are that
    contiguous head — true for every built-in engine (rolling-window NaN heads).

    Each ``IndicatorPoint`` carries the primary ``.value`` plus an ``.extra`` map of
    secondary series (upper/lower/signal/…); all are captured and aligned.
    """
    series: dict[str, list[float | None]] = {"value": [None] * n}
    offset = max(0, n - len(result_points))
    for i, p in enumerate(result_points):
        idx = i + offset
        if idx >= n:
            break
        series["value"][idx] = p.value
        for k, v in dict(getattr(p, "extra", {}) or {}).items():
            series.setdefault(k, [None] * n)[idx] = v
    return series


def _validate_definition(definition, formula_outputs: dict | None = None) -> None:
    """FR-5: Validate at write time. Raises ValueError on invalid definition.

    ``formula_outputs`` optionally maps a custom-formula ``formula_id`` to the set of
    series it exposes (always including the implicit ``"value"``). When supplied, a
    dotted ``<ref_name>.<series>`` reference into a formula component is checked against
    that set — a formula that declares no extra outputs exposes only ``"value"``. When
    omitted (e.g. the runtime evaluate path, already validated at write time), formula
    series references are not statically checked.
    """
    ref_names = set()
    ref_to_comp = {}
    for comp in definition.components:
        if not comp.ref_name:
            raise ValueError("Each component must have a non-empty ref_name")
        if comp.ref_name in ref_names:
            raise ValueError(f"Duplicate ref_name: {comp.ref_name}")
        ref_names.add(comp.ref_name)
        ref_to_comp[comp.ref_name] = comp
        if comp.kind == analysis_pb2.COMPONENT_KIND_BUILTIN_INDICATOR:
            if comp.indicator.upper() not in _SUPPORTED_INDICATORS:
                raise ValueError(
                    f"Unknown built-in indicator '{comp.indicator}'. "
                    f"Supported: {sorted(_SUPPORTED_INDICATORS)}"
                )
        elif comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA:
            if not comp.formula_id:
                raise ValueError("COMPONENT_KIND_CUSTOM_FORMULA component must have formula_id set")
        elif comp.kind == analysis_pb2.COMPONENT_KIND_FUNDAMENTAL:
            if not comp.fundamental_metric:
                raise ValueError(
                    "COMPONENT_KIND_FUNDAMENTAL component must have fundamental_metric set"
                )
            if comp.fundamental_metric not in _FUNDAMENTAL_METRICS:
                raise ValueError(
                    f"Unknown fundamental_metric '{comp.fundamental_metric}'. "
                    f"Supported: {sorted(_FUNDAMENTAL_METRICS)}"
                )
        else:
            raise ValueError(f"Unknown ComponentKind: {comp.kind}")

    sector_params.validate_overrides(definition)

    # Negative rejected at write; unset (no HasField) and an explicit 0 (no cooldown) both pass.
    if definition.HasField("cooldown_days") and definition.cooldown_days < 0:
        raise ValueError("cooldown_days must be >= 0")

    # Negative rejected at write; unset (no HasField) and an explicit 0 (no min hold) both pass.
    if definition.HasField("exit_cooldown_days") and definition.exit_cooldown_days < 0:
        raise ValueError("exit_cooldown_days must be >= 0")

    # A non-empty signal_params.symbols allowlist and signal_eligible=true are contradictory (both
    # set the universe) — rejected on the MERGED definition, so a two-step masked update is caught.
    _allowlist = []
    if definition.HasField("signal_params"):
        _allowlist = MessageToDict(definition.signal_params).get("symbols") or []
    if _allowlist and definition.signal_eligible:
        raise ValueError(
            "signal_eligible=true conflicts with a non-empty signal_params.symbols allowlist "
            "(the allowlist is already an explicit universe override)"
        )

    for rule_name, rule_json in [
        ("entry_rule", definition.entry_rule),
        ("exit_rule", definition.exit_rule),
    ]:
        if not rule_json:
            continue
        try:
            rule = json.loads(rule_json)
        except json.JSONDecodeError as e:
            raise ValueError(f"{rule_name} is not valid JSON: {e}") from e
        _validate_rule_refs(rule, ref_to_comp, rule_name, formula_outputs)


def _validate_term_ref(
    term: str, ref_to_comp: dict, rule_name: str, side: str, formula_outputs: dict | None
) -> None:
    """
    Validate a string operand: either a component ref_name, or the dotted form
    "<ref_name>.<series>" selecting a specific output series of that component.

    For built-in indicators the series must be one the indicator actually emits
    (see _INDICATOR_SERIES). For custom formulas the series is checked against the
    declared outputs in ``formula_outputs`` when available (a formula with no declared
    outputs exposes only "value"); when ``formula_outputs`` is None the formula series
    is not statically checked.
    """
    base, sep, series = term.partition(".")
    comp = ref_to_comp.get(base)
    if comp is None:
        raise ValueError(
            f"{rule_name}: leaf node {side}='{term}' is not defined as a component ref_name"
        )
    if not sep:
        return  # bare ref → primary "value" series, always valid
    if comp.kind == analysis_pb2.COMPONENT_KIND_BUILTIN_INDICATOR:
        allowed = _INDICATOR_SERIES.get(comp.indicator.upper(), ("value",))
        if series not in allowed:
            raise ValueError(
                f"{rule_name}: indicator '{comp.indicator}' (ref '{base}') has no output "
                f"series '{series}'. Available: {sorted(allowed)}"
            )
    elif comp.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA and formula_outputs is not None:
        # "value" is implicit; a formula with no declared outputs exposes only it.
        allowed = formula_outputs.get(comp.formula_id, {"value"})
        if series not in allowed:
            raise ValueError(
                f"{rule_name}: formula '{comp.formula_id}' (ref '{base}') does not declare output "
                f"series '{series}'. Available: {sorted(allowed)}"
            )


def _validate_rule_refs(
    node: Any, ref_to_comp: dict, rule_name: str, formula_outputs: dict | None = None
) -> None:
    """Recursively validate that leaf-node operands reference defined components/series."""
    if "op" in node and node["op"] in ("AND", "OR"):
        for child in node.get("conditions", []):
            _validate_rule_refs(child, ref_to_comp, rule_name, formula_outputs)
    elif "fn" in node:
        lhs = node.get("lhs", "")
        if isinstance(lhs, str):
            _validate_term_ref(lhs, ref_to_comp, rule_name, "lhs", formula_outputs)
        # rhs may be a numeric literal (threshold) or a string operand (ref / ref.series).
        rhs = node.get("rhs")
        if isinstance(rhs, str):
            _validate_term_ref(rhs, ref_to_comp, rule_name, "rhs", formula_outputs)
        fn = node.get("fn", "")
        if fn not in _SUPPORTED_FNS:
            raise ValueError(
                f"{rule_name}: unsupported function '{fn}'. Supported: {sorted(_SUPPORTED_FNS)}"
            )
    else:
        raise ValueError(f"{rule_name}: unrecognized condition node structure: {node}")


def _iter_leaf_terms(node: Any):
    """Yield every string operand (leaf ``lhs``, and ``rhs`` when it is a ref string) across a
    rule tree. Non-raising: malformed/non-dict nodes are skipped. Shared traversal primitive
    used by ``referenced_refs`` (a numeric ``rhs`` threshold is naturally skipped)."""
    if not isinstance(node, dict):
        return
    if node.get("op") in ("AND", "OR"):
        for child in node.get("conditions", []):
            yield from _iter_leaf_terms(child)
    elif "fn" in node:
        lhs = node.get("lhs")
        if isinstance(lhs, str):
            yield lhs
        rhs = node.get("rhs")
        if isinstance(rhs, str):
            yield rhs


def trace_rule(parsed_rule, series: dict, symbol: str, last: int, unreadable_refs: set) -> dict:
    """The readiness trace of one parsed rule's leaves at bar index ``last`` over ``series``."""
    if unreadable_refs and referenced_refs(parsed_rule) & unreadable_refs:
        return {**_empty_readiness(symbol), "formula_unreadable": True}
    leaves = list(_iter_leaves(parsed_rule)) if parsed_rule else []
    evals = [_eval_leaf_traced(leaf, series, last) for leaf in leaves]
    return _readiness_from_evals(symbol, evals)


def referenced_refs(rule: Any) -> set[str]:
    """Non-raising: the set of component ref_names a parsed rule tree references, with dotted
    ``<ref>.<series>`` operands collapsed to their base ``<ref>`` (feature 064 Option-C warm-up).
    Returns an empty set for a falsy/empty rule."""
    if not rule:
        return set()
    return {term.partition(".")[0] for term in _iter_leaf_terms(rule)}


def _eval_condition(node: Any, series: dict[str, list], i: int) -> bool:
    """
    Evaluate a condition tree at bar index i. No look-ahead: only series[*][0..i] are visible.
    Returns True if the condition is satisfied at bar i.
    """
    if "op" in node and node["op"] == "AND":
        return all(_eval_condition(c, series, i) for c in node.get("conditions", []))
    if "op" in node and node["op"] == "OR":
        return any(_eval_condition(c, series, i) for c in node.get("conditions", []))

    lhs_ref = node.get("lhs")
    rhs = node.get("rhs")
    fn = node.get("fn", "")

    lhs_val = _resolve_term(lhs_ref, series, i)
    rhs_val = _resolve_term(rhs, series, i) if isinstance(rhs, str) else float(rhs)

    if lhs_val is None or rhs_val is None:
        return False  # warm-up period — no signal

    if fn == ">":
        return lhs_val > rhs_val
    if fn == "<":
        return lhs_val < rhs_val
    if fn == ">=":
        return lhs_val >= rhs_val
    if fn == "<=":
        return lhs_val <= rhs_val
    if fn == "crosses_above":
        if i == 0:
            return False
        prev_lhs = _resolve_term(lhs_ref, series, i - 1)
        prev_rhs = _resolve_term(rhs, series, i - 1) if isinstance(rhs, str) else rhs_val
        if prev_lhs is None or prev_rhs is None:
            return False
        return prev_lhs <= prev_rhs and lhs_val > rhs_val
    if fn == "crosses_below":
        if i == 0:
            return False
        prev_lhs = _resolve_term(lhs_ref, series, i - 1)
        prev_rhs = _resolve_term(rhs, series, i - 1) if isinstance(rhs, str) else rhs_val
        if prev_lhs is None or prev_rhs is None:
            return False
        return prev_lhs >= prev_rhs and lhs_val < rhs_val
    return False


def _resolve_term(term: Any, series: dict[str, list], i: int) -> float | None:
    """Resolve a term to a float: look up ref_name in series, or pass through numeric."""
    if isinstance(term, str):
        s = series.get(term, [])
        return s[i] if i < len(s) else None
    return float(term) if term is not None else None


# ── Traced readiness / conviction ────────────────────────────────────────────
# Conviction is a DETERMINISTIC ORDINAL (passing/total leaves + normalized worst-distance
# tie-breaker), NOT a probability — the UI renders "N/M conditions", never a fabricated %.

# Fraction of the threshold within which a not-yet-passing leaf counts as SOFT.
_READINESS_SOFT_BAND = 0.05


def _iter_leaves(node: Any):
    """Yield every leaf (``fn``) node across an AND/OR condition tree. Non-raising:
    malformed/non-dict nodes are skipped."""
    if not isinstance(node, dict):
        return
    if node.get("op") in ("AND", "OR"):
        for child in node.get("conditions", []):
            yield from _iter_leaves(child)
    elif "fn" in node:
        yield node


def _leaf_state(
    lhs: float | None, threshold: float | None, fn: str, soft_band: float = _READINESS_SOFT_BAND
) -> tuple[int, float]:
    """Classify one leaf at the last bar into (ConditionState, normalized distance).

    ``distance`` is the signed margin on the PASSING side, normalized by the threshold
    magnitude: > 0 means comfortably passing, 0 at the threshold, < 0 not passing. A
    ``crosses_above``/``crosses_below`` leaf is read as its current above/below position
    (a cross is momentary; readiness reports proximity to the boundary)."""
    if lhs is None or threshold is None:
        return analysis_pb2.CONDITION_STATE_UNSPECIFIED, 0.0
    if fn in (">", ">=", "crosses_above"):
        margin = lhs - threshold
    elif fn in ("<", "<=", "crosses_below"):
        margin = threshold - lhs
    else:
        return analysis_pb2.CONDITION_STATE_UNSPECIFIED, 0.0
    denom = max(abs(threshold), abs(lhs), 1e-9)
    norm = margin / denom
    if fn in (">", "crosses_above"):
        passed = lhs > threshold
    elif fn == ">=":
        passed = lhs >= threshold
    elif fn in ("<", "crosses_below"):
        passed = lhs < threshold
    else:  # "<="
        passed = lhs <= threshold
    if passed:
        return analysis_pb2.CONDITION_STATE_PASS, norm
    if norm >= -soft_band:
        return analysis_pb2.CONDITION_STATE_SOFT, norm
    return analysis_pb2.CONDITION_STATE_FAIL, norm


def _eval_leaf_traced(leaf: dict, series: dict[str, list], i: int) -> dict:
    """Emit a ConditionEval-shaped dict for a single leaf at bar ``i`` using the same
    ``_resolve_term`` values ``_eval_condition`` reads."""
    lhs_ref = leaf.get("lhs")
    rhs = leaf.get("rhs")
    fn = leaf.get("fn", "")
    lhs_val = _resolve_term(lhs_ref, series, i)
    if isinstance(rhs, str):
        threshold = _resolve_term(rhs, series, i)
    else:
        threshold = float(rhs) if rhs is not None else None
    state, dist = _leaf_state(lhs_val, threshold, fn)
    return {
        "ref_name": lhs_ref if isinstance(lhs_ref, str) else "",
        "lhs_value": lhs_val if lhs_val is not None else 0.0,
        "threshold": threshold if threshold is not None else 0.0,
        "fn": fn,
        "state": state,
        "distance_to_threshold": dist,
    }


def _conviction_ordinal(passing: int, total: int, evals: list[dict]) -> float:
    """Deterministic conviction in [0, 1]: the passing/total ratio, nudged within a single
    ratio-bucket by how close the nearest not-yet-passing leaf sits to its threshold. Strictly
    monotone in ``passing`` (the nudge is < 1/total), so it moves whenever a leaf flips
    (guards against an inert formula, insights.md 2026-07-27)."""
    if total == 0:
        return 0.0
    if passing == total:
        return 1.0
    pass_ratio = passing / total
    soft_or_fail = [
        e["distance_to_threshold"]
        for e in evals
        if e["state"] in (analysis_pb2.CONDITION_STATE_SOFT, analysis_pb2.CONDITION_STATE_FAIL)
    ]
    if soft_or_fail and _READINESS_SOFT_BAND > 0:
        best = max(soft_or_fail)  # closest to the threshold (norm nearest 0, <= 0)
        closeness = min(max(1.0 + best / _READINESS_SOFT_BAND, 0.0), 1.0)
    else:
        closeness = 0.0
    return pass_ratio + (closeness * 0.999) / total


def _readiness_from_evals(symbol: str, evals: list[dict]) -> dict:
    """Assemble the SymbolReadiness-shaped dict from traced leaf evals."""
    total = len(evals)
    passing = sum(1 for e in evals if e["state"] == analysis_pb2.CONDITION_STATE_PASS)
    return {
        "symbol": symbol,
        "conviction": _conviction_ordinal(passing, total, evals),
        "passing_conditions": passing,
        "total_conditions": total,
        "conditions": evals,
    }


def _empty_readiness(symbol: str) -> dict:
    """Readiness for a symbol with no bars: zero conviction, no conditions."""
    return {
        "symbol": symbol,
        "conviction": 0.0,
        "passing_conditions": 0,
        "total_conditions": 0,
        "conditions": [],
    }
