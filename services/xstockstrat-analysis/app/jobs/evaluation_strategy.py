"""The evaluation of one strategy for one symbol and bar (feature 369): outcome and state fold."""

import json
import logging
from dataclasses import dataclass
from datetime import UTC, datetime

import grpc
from gen.analysis.v1 import analysis_pb2
from gen.indicators.v1 import indicators_pb2

from app import telemetry
from app.engine.live_loop import _apply_transition, _replay_state
from app.handlers.servicer import (
    _definition_fingerprint,
    _evidence_fingerprint,
    _formula_digest,
    _normalize_symbol,
    _row_to_strategy_definition,
)
from app.identity import owner_metadata
from app.jobs.evaluation_inputs import InputOutage, input_identity
from app.services import sector_params
from app.services.cooldown import resolve_cooldown_days
from app.services.evaluator import (
    UNREADABLE_FORMULA_CODES,
    FormulaExecutionError,
    StrategyEvaluator,
    _bar_date,
    _empty_readiness,
    _is_transient_formula_error,
    trace_rule,
)
from app.services.fundamentals_guard import (
    Availability,
    _definition_has_fundamental,
    _definition_wants_fundamentals_formula,
    assess,
)

log = logging.getLogger(__name__)

_FAILED_CODES = (
    grpc.StatusCode.INVALID_ARGUMENT,
    grpc.StatusCode.FAILED_PRECONDITION,
    grpc.StatusCode.UNIMPLEMENTED,
)
_REFUSAL_DIGEST = {
    grpc.StatusCode.NOT_FOUND: "not_found",
    grpc.StatusCode.PERMISSION_DENIED: "permission_denied",
}


class FormulaReads:
    """One ``GetFormula`` per ``(owner, formula_id)`` per attempt; a formula or a refusal code is
    remembered, an outage raises ``InputOutage("formula")`` and is not."""

    def __init__(self, indicators):
        self._indicators = indicators
        self._memo: dict[tuple[str, str], object] = {}

    async def get(self, owner: str, formula_id: str):
        key = (owner, formula_id)
        if key not in self._memo:
            try:
                self._memo[key] = await self._indicators.GetFormula(
                    indicators_pb2.GetFormulaRequest(formula_id=formula_id),
                    metadata=owner_metadata(owner),
                )
            except grpc.aio.AioRpcError as e:
                if e.code() not in UNREADABLE_FORMULA_CODES:
                    raise InputOutage("formula") from e
                self._memo[key] = e.code()
            except grpc.RpcError as e:
                raise InputOutage("formula") from e
        return self._memo[key]


@dataclass(frozen=True)
class StrategyOutcome:
    """The column values of one ``analysis.strategy_eval_results`` row, or a deferral
    (``failure='deferred'`` with ``defer_reason`` ``rpc`` or ``budget``)."""

    user_id: str
    strategy_id: str
    fingerprint: str
    def_fingerprint: str
    outcome: str
    failure: str | None = None
    defer_reason: str | None = None
    decision: str | None = None
    in_position: bool | None = None
    entry_at: datetime | None = None
    last_exit_at: datetime | None = None
    state_source: str | None = None
    entry_denied: str | None = None
    inputs_differ: bool = False
    bar_time: datetime | None = None
    bar_epoch: int | None = None
    first_bar_time: datetime | None = None
    conviction: float | None = None
    entry_readiness: dict | None = None
    exit_readiness: dict | None = None
    input_identity: dict | None = None

    @property
    def deferred(self) -> bool:
        return self.failure == "deferred"


def _bar_dt(bar) -> datetime:
    return bar.time.ToDatetime(tzinfo=UTC)


def fold_state(prior, bars, decisions, cooldown_days, exit_cooldown_days, deny_entry):
    """``(in_position, entry_at, last_exit_at, decision, state_source)`` at the last bar."""
    dates = [_bar_date(b) for b in bars]
    start = dates.index(prior["bar_date"]) if prior and prior["bar_date"] in dates[:-1] else None
    if start is not None:
        in_pos, entry_at, last_exit = prior["in_position"], prior["entry_at"], prior["last_exit_at"]
        for bar, decision in zip(bars[start + 1 : -1], decisions[start + 1 : -1], strict=True):
            in_pos, entry_at, last_exit, _ = _apply_transition(
                in_pos,
                entry_at,
                last_exit,
                decision,
                _bar_dt(bar),
                cooldown_days,
                exit_cooldown_days,
            )
        source = "chained" if start == len(bars) - 2 else "caught_up"
    else:
        in_pos, entry_at, last_exit = _replay_state(
            bars[:-1],
            decisions[:-1],
            cooldown_days,
            exit_cooldown_days,
            initial_entry_time=prior["entry_at"] if prior else None,
            initial_last_exit_at=prior["last_exit_at"] if prior else None,
        )
        source = "replayed"
    in_pos, entry_at, last_exit, trigger = _apply_transition(
        in_pos,
        entry_at,
        last_exit,
        decisions[-1],
        _bar_dt(bars[-1]),
        cooldown_days,
        exit_cooldown_days,
        deny_entry=deny_entry,
    )
    return in_pos, entry_at, last_exit, trigger or "neither", source


def _formula_ids(definition) -> list[str]:
    return sorted(
        {
            c.formula_id
            for c in definition.components
            if c.kind == analysis_pb2.COMPONENT_KIND_CUSTOM_FORMULA and c.formula_id
        }
    )


def _parsed(rule_src):
    return json.loads(rule_src) if rule_src else None


def _classify(exc) -> tuple[str, str]:
    """``(failure, outcome)`` of an exception raised in a strategy body (design.md § 3)."""
    if isinstance(exc, InputOutage):
        return "deferred", "deferred"
    if isinstance(exc, grpc.aio.AioRpcError) and exc.code() in _FAILED_CODES:
        return "evaluation_failed", "evaluation_failed"
    if isinstance(exc, grpc.RpcError) or (
        isinstance(exc, FormulaExecutionError) and _is_transient_formula_error(exc)
    ):
        return "deferred", "deferred"
    if isinstance(exc, ValueError | FormulaExecutionError):
        return "evaluation_failed", "evaluation_failed"
    return "evaluation_failed", "defect"


async def evaluate_strategy(
    row,
    *,
    symbol,
    bars,
    prior,
    inputs,
    indicators,
    formulas,
    fundamentals_enabled,
    default_days,
    default_exit_days,
) -> StrategyOutcome:
    user, strategy_id = row["user_id"], row["strategy_id"]
    def_fp = _definition_fingerprint(row["definition_json"])
    keys = {
        "user_id": user,
        "strategy_id": strategy_id,
        "def_fingerprint": def_fp,
        "fingerprint": def_fp,
    }
    inputs_differ = False
    try:
        definition = _row_to_strategy_definition(row)
        digests: dict[str, str] = {}
        fmap: dict[str, list] = {}
        not_found: set[str] = set()
        denied_read = False
        for fid in _formula_ids(definition):
            read = await formulas.get(user, fid)
            if isinstance(read, grpc.StatusCode):
                digests[fid] = _REFUSAL_DIGEST[read]
                not_found |= {fid} if read == grpc.StatusCode.NOT_FOUND else set()
                denied_read |= read == grpc.StatusCode.PERMISSION_DENIED
                continue
            digests[fid] = _formula_digest(read)
            metrics = [int(m) for m in read.fundamental_inputs]
            if metrics:
                fmap[fid] = metrics
        needs_fund = fundamentals_enabled and (
            _definition_has_fundamental(definition)
            or _definition_wants_fundamentals_formula(definition, fmap)
        )
        has_overrides = sector_params.has_overrides(definition)
        inputs_differ = needs_fund or has_overrides
        keys["fingerprint"] = _evidence_fingerprint(row["definition_json"], digests)
        if denied_read:
            return _unreadable(keys, symbol, inputs_differ)

        benchmark_bars = {}
        for source in sorted({c.source_symbol for c in definition.components if c.source_symbol}):
            series = await inputs.benchmark(source)
            if series:
                benchmark_bars[source] = series
        filings = await inputs.filings() if needs_fund else None
        if has_overrides:
            definition = sector_params.apply_sector(definition, await inputs.sector())

        deny_entry, entry_denied = False, None
        if _normalize_symbol(symbol) in {_normalize_symbol(s) for s in definition.denied_symbols}:
            deny_entry, entry_denied = True, "deny_list"
        elif (
            assess(
                definition,
                fmap,
                [_bar_date(b) for b in bars],
                symbol=symbol,
                pit=filings,
                snap=None,
                failures={},
                gate_enabled=fundamentals_enabled,
            )
            is Availability.UNAVAILABLE
        ):
            deny_entry, entry_denied = True, "fundamentals_unavailable"

        ev = StrategyEvaluator(indicators, ()).for_owner(user)
        try:
            decisions, series = await ev.evaluate_with_series(
                definition, bars, None, benchmark_bars or None, filings, fmap or None, None
            )
        except grpc.aio.AioRpcError as e:
            if e.code() == grpc.StatusCode.PERMISSION_DENIED:
                return _unreadable(keys, symbol, inputs_differ)
            raise
        unreadable_ids = not_found | ev.unreadable_formulas
        unreadable_refs = {
            c.ref_name for c in definition.components if c.formula_id in unreadable_ids
        }
        last = len(bars) - 1
        entry_trace = trace_rule(
            _parsed(definition.entry_rule), series, symbol, last, unreadable_refs
        )
        exit_trace = trace_rule(
            _parsed(definition.exit_rule), series, symbol, last, unreadable_refs
        )
        all_series = [bars, *benchmark_bars.values()]
        identity = input_identity(symbol, bars, benchmark_bars)
        bar_epoch = max(s[-1].time.seconds for s in all_series)
        first_bar_time = min(_bar_dt(s[0]) for s in all_series)
        cooldown_days, exit_cooldown_days = resolve_cooldown_days(
            definition, default_days, default_exit_days
        )
        in_pos, entry_at, last_exit, decision, source = fold_state(
            prior, bars, decisions, cooldown_days, exit_cooldown_days, deny_entry
        )
    except Exception as exc:
        failure, outcome = _classify(exc)
        if outcome == "defect":
            log.error(
                "evaluation defect: user=%s strategy=%s symbol=%s",
                user,
                strategy_id,
                symbol,
                exc_info=True,
            )
        elif failure == "evaluation_failed":
            log.warning(
                "evaluation failed: user=%s strategy=%s symbol=%s: %s",
                user,
                strategy_id,
                symbol,
                type(exc).__name__,
            )
        telemetry.record_evaluation_strategy(outcome)
        return StrategyOutcome(
            **keys,
            outcome=outcome,
            failure=failure,
            defer_reason="rpc" if failure == "deferred" else None,
            inputs_differ=inputs_differ,
        )
    telemetry.record_evaluation_strategy("ok")
    return StrategyOutcome(
        **keys,
        outcome="ok",
        decision=decision,
        in_position=in_pos,
        entry_at=entry_at,
        last_exit_at=last_exit,
        state_source=source,
        entry_denied=entry_denied,
        inputs_differ=inputs_differ,
        bar_time=_bar_dt(bars[-1]),
        bar_epoch=bar_epoch,
        first_bar_time=first_bar_time,
        conviction=float(decisions[-1].conviction),
        entry_readiness=entry_trace,
        exit_readiness=exit_trace,
        input_identity=identity,
    )


def _unreadable(keys, symbol, inputs_differ) -> StrategyOutcome:
    marker = {**_empty_readiness(symbol), "formula_unreadable": True}
    telemetry.record_evaluation_strategy("formula_unreadable")
    return StrategyOutcome(
        **keys,
        outcome="formula_unreadable",
        failure="formula_unreadable",
        inputs_differ=inputs_differ,
        entry_readiness=marker,
        exit_readiness=dict(marker),
    )
