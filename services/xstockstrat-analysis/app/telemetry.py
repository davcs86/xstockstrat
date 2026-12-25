"""OpenTelemetry initialisation for xstockstrat-analysis.

Activated only when OTEL_ENABLED=true. All imports are deferred so the
service starts cleanly if the OTel packages are absent.
"""

import asyncio
import inspect
import logging
import os
import time
from enum import StrEnum

import grpc

log = logging.getLogger(__name__)

# Matches scripts/testdata/rpc-status-vectors.json bucket bounds (shared by all runtimes).
RPC_DURATION_BUCKETS_MS = [0, 5, 10, 25, 50, 75, 100, 250, 500, 750, 1000, 2500, 5000, 7500, 10000]
# Every unit="s" histogram passes this: the SDK default buckets are ms-scale (feature 380).
DURATION_BUCKETS_S = [
    0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5,
    10, 15, 30, 60, 120, 300, 600, 1200, 1800,
]  # fmt: skip


def _enabled() -> bool:
    return os.getenv("OTEL_ENABLED", "false").lower() == "true"


def _host_provider() -> str:
    # Exact lowercase deploy-target names only; anything else is "unknown", never an error.
    p = os.getenv("HOST_PROVIDER", "")
    return p if p in ("digitalocean", "homelab") else "unknown"


def _build_resource():
    """Build the sole OTel Resource passed to init_telemetry (SDK import deferred; the omitted
    attributes are guarded by tests/test_telemetry.py)."""
    from opentelemetry.sdk.resources import Resource

    service_name = os.getenv("SERVICE_NAME", "analysis")
    provider = _host_provider()
    return Resource.create(
        {
            "service.name": service_name,
            "deployment.environment": os.getenv("APPLICATION_ENV", "development"),
            "platform": "xstockstrat",
            "host.provider": provider,
            "service.instance.id": f"{provider}-{service_name}",
        }
    )


def _with_host_provider(exporter, host_provider: str):
    """Stamps host.provider on every datapoint; a labelling failure exports the batch unlabelled."""
    import dataclasses

    from opentelemetry.sdk.metrics.export import MetricExporter

    class HostProviderExporter(MetricExporter):
        def __init__(self) -> None:
            super().__init__(
                preferred_temporality=getattr(exporter, "_preferred_temporality", None),
                preferred_aggregation=getattr(exporter, "_preferred_aggregation", None),
            )
            self._warned = False

        def _labelled(self, metrics_data):
            def point(p):
                return dataclasses.replace(
                    p, attributes={**p.attributes, "host.provider": host_provider}
                )

            def metric(m):
                data = dataclasses.replace(
                    m.data, data_points=[point(p) for p in m.data.data_points]
                )
                return dataclasses.replace(m, data=data)

            def scope(sm):
                return dataclasses.replace(sm, metrics=[metric(m) for m in sm.metrics])

            def resource(rm):
                return dataclasses.replace(rm, scope_metrics=[scope(sm) for sm in rm.scope_metrics])

            return dataclasses.replace(
                metrics_data,
                resource_metrics=[resource(rm) for rm in metrics_data.resource_metrics],
            )

        def export(self, metrics_data, *args, **kwargs):
            out = metrics_data
            try:
                out = self._labelled(metrics_data)
            except Exception as exc:  # noqa: BLE001
                if not self._warned:
                    self._warned = True
                    log.warning("host_provider labelling failed; exporting without it: %s", exc)
            return exporter.export(out, *args, **kwargs)

        def force_flush(self, *args, **kwargs):
            return exporter.force_flush(*args, **kwargs)

        def shutdown(self, *args, **kwargs):
            return exporter.shutdown(*args, **kwargs)

    return HostProviderExporter()


def grpc_status_code(span) -> int:
    """Integer gRPC status of a finished SERVER span; first match wins."""
    from opentelemetry.trace import StatusCode

    code = span.attributes.get("rpc.grpc.status_code")
    if isinstance(code, int) and not isinstance(code, bool) and code != 0:
        return code
    if any(event.name == "exception" for event in span.events):
        return 2
    if span.status.status_code == StatusCode.ERROR:
        return 2
    return 0


def _make_rpc_duration_processor():
    from opentelemetry import metrics
    from opentelemetry.sdk.trace import SpanProcessor
    from opentelemetry.trace import SpanKind

    class RpcDurationProcessor(SpanProcessor):
        """Records `rpc.server.duration` (ms) from finished gRPC SERVER spans: instrumentation-grpc
        emits no RPC metric, so the histogram is derived from the span it already creates."""

        def __init__(self) -> None:
            self._histogram = None

        def on_end(self, span) -> None:
            attrs = span.attributes or {}
            if span.kind != SpanKind.SERVER or attrs.get("rpc.system") != "grpc":
                return
            if self._histogram is None:
                # Created on first use, from the provider installed by then.
                self._histogram = metrics.get_meter("xstockstrat.rpc").create_histogram(
                    "rpc.server.duration",
                    unit="ms",
                    explicit_bucket_boundaries_advisory=RPC_DURATION_BUCKETS_MS,
                )
            self._histogram.record(
                (span.end_time - span.start_time) / 1e6,
                {
                    "rpc.system": "grpc",
                    "rpc.service": str(attrs.get("rpc.service", "")),
                    "rpc.method": str(attrs.get("rpc.method", "")),
                    "rpc.grpc.status_code": grpc_status_code(span),
                },
            )

    return RpcDurationProcessor()


def _stamp_cancel_status(context) -> None:
    """Stamp the live span 4 (deadline expired) or 1 (client cancel) before the cancel unwinds."""
    from opentelemetry import trace

    try:
        remaining = context.time_remaining()
    except Exception:  # noqa: BLE001
        remaining = None
    code = 4 if remaining is not None and remaining <= 0 else 1
    trace.get_current_span().set_attribute("rpc.grpc.status_code", code)


class _CancelStatusInterceptor(grpc.aio.ServerInterceptor):
    """Stamps the span's status on cancellation, which instrumentation-grpc never sees (it catches
    Exception, and CancelledError is a BaseException)."""

    _FACTORIES = {
        (False, False): ("unary_unary", grpc.unary_unary_rpc_method_handler),
        (False, True): ("unary_stream", grpc.unary_stream_rpc_method_handler),
        (True, False): ("stream_unary", grpc.stream_unary_rpc_method_handler),
        (True, True): ("stream_stream", grpc.stream_stream_rpc_method_handler),
    }

    async def intercept_service(self, continuation, handler_call_details):
        handler = await continuation(handler_call_details)
        if handler is None:
            return None
        attr, factory = self._FACTORIES[
            (bool(handler.request_streaming), bool(handler.response_streaming))
        ]
        behavior = getattr(handler, attr, None)
        if behavior is None:
            return handler

        if inspect.isasyncgenfunction(behavior):

            async def wrapped(request_or_iterator, context):
                try:
                    async for item in behavior(request_or_iterator, context):
                        yield item
                except asyncio.CancelledError:
                    _stamp_cancel_status(context)
                    raise

        elif inspect.iscoroutinefunction(behavior):

            async def wrapped(request_or_iterator, context):
                try:
                    return await behavior(request_or_iterator, context)
                except asyncio.CancelledError:
                    _stamp_cancel_status(context)
                    raise

        else:
            return handler

        return factory(
            wrapped,
            request_deserializer=handler.request_deserializer,
            response_serializer=handler.response_serializer,
        )


def server_interceptors() -> list:
    """Interceptors for grpc.aio.server(); empty when telemetry is disabled."""
    return [_CancelStatusInterceptor()] if _enabled() else []


def init_telemetry() -> None:
    """Configure OTel trace, metric and log providers and instrument gRPC. No-op when disabled."""
    if not _enabled():
        return

    try:
        from opentelemetry import metrics, trace
        from opentelemetry._logs import set_logger_provider
        from opentelemetry.exporter.otlp.proto.http._log_exporter import OTLPLogExporter
        from opentelemetry.exporter.otlp.proto.http.metric_exporter import OTLPMetricExporter
        from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
        from opentelemetry.instrumentation.grpc import (
            GrpcAioInstrumentorClient,
            GrpcAioInstrumentorServer,
        )
        from opentelemetry.instrumentation.logging.handler import LoggingHandler
        from opentelemetry.sdk._logs import LoggerProvider
        from opentelemetry.sdk._logs.export import BatchLogRecordProcessor
        from opentelemetry.sdk.metrics import MeterProvider
        from opentelemetry.sdk.metrics.export import PeriodicExportingMetricReader
        from opentelemetry.sdk.trace import TracerProvider
        from opentelemetry.sdk.trace.export import BatchSpanProcessor

        endpoint = os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
        if endpoint is None:
            endpoint = "SDK default"
        svc_name = os.getenv("SERVICE_NAME", "analysis")

        resource = _build_resource()
        host_provider = str(resource.attributes["host.provider"])
        # No endpoint/insecure args: they override OTEL_EXPORTER_OTLP_* (path, TLS, headers).
        span_exporter = OTLPSpanExporter()
        metric_exporter = _with_host_provider(OTLPMetricExporter(), host_provider)
        log_exporter = OTLPLogExporter()

        provider = TracerProvider(resource=resource)
        provider.add_span_processor(BatchSpanProcessor(span_exporter))
        provider.add_span_processor(_make_rpc_duration_processor())
        trace.set_tracer_provider(provider)

        meter_provider = MeterProvider(
            resource=resource,
            metric_readers=[PeriodicExportingMetricReader(metric_exporter)],
        )
        metrics.set_meter_provider(meter_provider)

        logger_provider = LoggerProvider(resource=resource)
        logger_provider.add_log_record_processor(BatchLogRecordProcessor(log_exporter))
        set_logger_provider(logger_provider)

        # Providers register their own atexit flush. The filter keeps SDK/exporter failure logs
        # ("opentelemetry*") off this handler so they cannot loop back into export.
        handler = LoggingHandler(level=logging.NOTSET, logger_provider=logger_provider)
        handler.addFilter(lambda record: not record.name.startswith("opentelemetry"))
        logging.getLogger().addHandler(handler)

        GrpcAioInstrumentorServer().instrument()
        # Patches grpc.aio.*_channel: only channels created after this call inject traceparent.
        GrpcAioInstrumentorClient().instrument()

        log.info("OTel tracing initialised", extra={"endpoint": endpoint, "service": svc_name})

    except Exception as exc:  # noqa: BLE001
        log.warning("OTel init failed — continuing without tracing: %s", exc)


_METER_NAME = "xstockstrat.analysis"


def _current_provider():
    """The installed MeterProvider, or None while only the API's default proxy is in place."""
    from opentelemetry import metrics
    from opentelemetry.metrics import _internal as metrics_internal

    provider = metrics.get_meter_provider()
    if provider is getattr(metrics_internal, "_PROXY_METER_PROVIDER", None):
        return None
    return provider


class _Bound:
    """One instrument, re-created whenever the global MeterProvider's identity changes."""

    def __init__(self, name: str, **kwargs) -> None:
        self._name = name
        self._kwargs = kwargs
        self._provider = None
        self._inst = None

    def _create(self, meter):
        raise NotImplementedError

    def _instrument(self):
        provider = _current_provider()
        if provider is None:
            return None
        if self._inst is None or provider is not self._provider:
            self._inst = self._create(provider.get_meter(_METER_NAME))
            self._provider = provider
        return self._inst


class Counter(_Bound):
    def __init__(self, name: str, unit: str = "", description: str = "") -> None:
        super().__init__(name, unit=unit, description=description)

    def _create(self, meter):
        return meter.create_counter(self._name, **self._kwargs)

    def add(self, amount: int = 1, attributes: dict | None = None) -> None:
        try:
            inst = self._instrument()
            if inst is not None:
                inst.add(amount, attributes)
        except Exception:  # noqa: BLE001
            pass


class Histogram(_Bound):
    def __init__(
        self,
        name: str,
        unit: str = "",
        description: str = "",
        buckets: list[float] | None = None,
    ) -> None:
        super().__init__(
            name, unit=unit, description=description, explicit_bucket_boundaries_advisory=buckets
        )

    def _create(self, meter):
        return meter.create_histogram(self._name, **self._kwargs)

    def record(self, value: float, attributes: dict | None = None) -> None:
        try:
            inst = self._instrument()
            if inst is not None:
                inst.record(value, attributes)
        except Exception:  # noqa: BLE001
            pass


class Gauge(_Bound):
    """Observable gauge; `observe()` returns the sample, a list of `(value, attributes)` pairs, or
    None to report nothing. Call `register()` after the MeterProvider is installed (and again
    after it changes)."""

    def __init__(self, name: str, observe, unit: str = "", description: str = "") -> None:
        super().__init__(name, unit=unit, description=description)
        self._observe = observe

    def _create(self, meter):
        from opentelemetry.metrics import Observation

        created = []

        def callback(_options):
            try:
                # A superseded provider keeps calling this; only the current binding reports.
                if created and self._inst is created[0]:
                    value = self._observe()
                    if isinstance(value, list):
                        return [Observation(v, attrs) for v, attrs in value]
                    if value is not None:
                        return [Observation(value)]
            except Exception:  # noqa: BLE001
                pass
            return []

        inst = meter.create_observable_gauge(self._name, callbacks=[callback], **self._kwargs)
        created.append(inst)
        return inst

    def register(self) -> None:
        try:
            self._instrument()
        except Exception:  # noqa: BLE001
            pass


# Operators match on this exact text.
LOOP_TICK_OK = "loop tick ok"


class Loop(StrEnum):
    """Closed set of background-loop names written as the `loop` attribute."""

    FUNDSIGNAL = "fundsignal"
    OPPORTUNITY_REFRESH = "opportunity_refresh"
    READINESS_MATERIALIZER = "readiness_materializer"
    TEMPLATE_INTENT_SWEEP = "template_intent_sweep"
    PNL_CONSUMER = "pnl_consumer"
    PIPELINE_WORKER = "pipeline_worker"


def log_tick_ok(logger: logging.Logger, loop, duration_ms: float, state: str | None = None) -> None:
    """One INFO per successful tick; `extra` keys become OTel log attributes via LoggingHandler."""
    extra = {"loop": str(loop), "duration_ms": int(duration_ms)}
    if state:
        extra["state"] = state
    logger.info(LOOP_TICK_OK, extra=extra)


# Label keys; every attribute written by the helpers below uses one of these.
KEY_OUTCOME = "outcome"
KEY_SOURCE = "source"
KEY_TRIGGER = "trigger"
KEY_KIND = "kind"
KEY_SERVICE = "service"
KEY_LANE = "lane"
KEY_STEP = "step"
KEY_PHASE = "phase"
KEY_VERDICT = "verdict"
KEY_STATE = "state"
KEY_REASON = "reason"
KEY_RESULT = "result"
KEY_ASPECT = "aspect"

_LIVE_LOOP_PAIRS = Counter(
    "analysis.live_loop.pairs", description="Live (strategy, symbol) evaluations by outcome"
)
_LIVE_LOOP_DRAIN_FAILURES = Counter(
    "analysis.live_loop.drain_failures", description="Live-loop universe drain RPC failures"
)
_LIVE_LOOP_TRIGGERS = Counter(
    "analysis.live_loop.triggers", description="Live-loop entry/exit transitions by alert outcome"
)
_LIVE_LOOP_CYCLE_DURATION = Histogram(
    "analysis.live_loop.cycle.duration",
    unit="s",
    description="Live-loop cycle duration",
    buckets=DURATION_BUCKETS_S,
)
_FUNDSIGNAL_SIGNALS = Counter(
    "analysis.fundsignal.signals", description="Fundamentals signal emits by outcome"
)
_OPPORTUNITY_RECOMPUTE = Counter(
    "analysis.opportunity.recompute", description="Background opportunity recomputes by outcome"
)
_OPPORTUNITY_READ_REISSUE = Counter(
    "analysis.opportunity.read_reissue",
    description="ListOpportunities re-reads after expired live-only rows",
)
_TEMPLATE_INSTANTIATE = Counter(
    "template.instantiate", description="InstantiateTemplate calls by outcome"
)
_PIPELINE_ATTEMPTS = Counter(
    "analysis.pipeline.attempts", description="Pipeline job attempts by how they left running"
)
_PIPELINE_LEASE_EVENTS = Counter(
    "analysis.pipeline.lease_events", description="Pipeline lease losses and dropped results"
)
_PIPELINE_DB_DURATION = Histogram(
    "analysis.pipeline.db.duration",
    unit="s",
    description="Pipeline job-graph database steps: wait for a connection, and total",
    buckets=[0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30],
)
_DATA_STAGE_SYMBOLS = Counter(
    "analysis.data_stage.symbols", description="Data-stage coverage rows by bar verdict"
)
_DATA_STAGE_FUNDAMENTALS = Counter(
    "analysis.data_stage.fundamentals", description="Data-stage coverage rows by fundamentals state"
)
_DATA_STAGE_BACKFILLS = Counter(
    "analysis.data_stage.backfills", description="Data-stage bar backfills by kind and outcome"
)
_DATA_STAGE_FILINGS = Counter(
    "analysis.data_stage.filings", description="Data-stage filings refreshes by outcome"
)
_DATA_STAGE_SNAPSHOT_USERS = Counter(
    "analysis.data_stage.snapshot_users", description="Data-stage universe snapshots per user"
)
_OPPORTUNITY_BLEND_UNVERIFIED = Counter(
    "analysis.opportunity.blend_unverified",
    description="Projection blend opportunity rows kept on a failed-open system snapshot",
)
_DATA_STAGE_SIGNAL_SNAPSHOT = Counter(
    "analysis.data_stage.signal_snapshot",
    description="Data-stage signal snapshots per signal source",
)
_DATA_STAGE_HOLES_CONFIRMED = Counter(
    "analysis.data_stage.holes_confirmed", description="Data-stage confirmed bar holes by kind"
)
_DATA_STAGE_FETCH_DEFERRED = Counter(
    "analysis.data_stage.fetch_deferred", description="Data-stage fetches deferred to a retry pass"
)
_DATA_STAGE_FINALITY = Counter(
    "analysis.data_stage.finality", description="Data-stage vendor-finality checks by result"
)

_EVALUATION_STRATEGIES = Counter(
    "analysis.evaluation.strategies", description="Evaluated (strategy, symbol) results by outcome"
)
_EVALUATION_SYMBOLS = Counter(
    "analysis.evaluation.symbols", description="Evaluation symbol jobs by how they ended"
)
_EVALUATION_INDICATOR_CALLS = Counter(
    "analysis.evaluation.indicator_calls", description="Evaluation indicator calls and memo hits"
)
_EVALUATION_FORMULA_DURATION = Histogram(
    "analysis.evaluation.formula_call.duration",
    unit="s",
    description="Evaluation custom-formula call duration",
    buckets=DURATION_BUCKETS_S,
)
_EVALUATION_SECTOR_UNCONFIGURED = Counter(
    "analysis.evaluation.sector_unconfigured",
    description="Evaluation sector lookups with no configured sector",
)
_EVALUATION_OUTBOX = Counter(
    "analysis.evaluation.outbox", description="Evaluation transition outbox rows by state"
)
_EVALUATION_PARITY = Counter(
    "analysis.evaluation.parity", description="Evaluation parity comparisons by aspect and result"
)
_EVALUATION_RUN_DRAIN = Histogram(
    "analysis.evaluation.run_drain",
    unit="s",
    description="Time from an evaluation run's start to its last finished job",
    buckets=[60, 300, 600, 1800, 3600, 7200, 14400],
)

# A ready-stats snapshot older than this reports nothing (stats run every 15 s).
PIPELINE_STATS_STALE_S = 45
_PIPELINE_READY: dict = {"stats": None, "at": 0.0}


def set_pipeline_ready_stats(stats, *, at: float) -> None:
    """stats: lane label → (depth, oldest ready age in seconds); `at` is a time.monotonic()."""
    _PIPELINE_READY["stats"] = dict(stats)
    _PIPELINE_READY["at"] = at


def _pipeline_ready(index: int):
    stats = _PIPELINE_READY["stats"]
    if stats is None or time.monotonic() - _PIPELINE_READY["at"] > PIPELINE_STATS_STALE_S:
        return None
    return [(values[index], {KEY_LANE: lane}) for lane, values in sorted(stats.items())]


_PIPELINE_READY_DEPTH = Gauge(
    "analysis.pipeline.ready_depth",
    lambda: _pipeline_ready(0),
    description="Claimable ready pipeline jobs per lane",
)
_PIPELINE_OLDEST_READY_AGE = Gauge(
    "analysis.pipeline.oldest_ready_age",
    lambda: _pipeline_ready(1),
    unit="s",
    description="Age of the oldest claimable ready pipeline job per lane",
)


_PIPELINE_DEAD_TUPLES: dict = {"ratio": None, "at": 0.0}


def set_pipeline_dead_tuple_ratio(ratio, *, at: float) -> None:
    """ratio: dead over live tuples of the job table, or None; `at` is a time.monotonic()."""
    _PIPELINE_DEAD_TUPLES["ratio"] = ratio
    _PIPELINE_DEAD_TUPLES["at"] = at


def _pipeline_dead_tuple_ratio():
    ratio = _PIPELINE_DEAD_TUPLES["ratio"]
    if ratio is None or time.monotonic() - _PIPELINE_DEAD_TUPLES["at"] > PIPELINE_STATS_STALE_S:
        return None
    return [(ratio, {})]


_PIPELINE_DEAD_TUPLE_RATIO = Gauge(
    "analysis.pipeline.dead_tuple_ratio",
    _pipeline_dead_tuple_ratio,
    description="Dead over live tuples of analysis.pipeline_jobs",
)


def register_pipeline_gauges() -> None:
    _PIPELINE_READY_DEPTH.register()
    _PIPELINE_OLDEST_READY_AGE.register()
    _PIPELINE_DEAD_TUPLE_RATIO.register()


_TEMPLATE_ABORT_CODES = frozenset(
    {
        grpc.StatusCode.UNAVAILABLE,
        grpc.StatusCode.NOT_FOUND,
        grpc.StatusCode.ALREADY_EXISTS,
        grpc.StatusCode.INTERNAL,
        grpc.StatusCode.ABORTED,
    }
)


def record_live_loop_pair(outcome: str) -> None:
    """outcome: ok | no_bars | error | unreadable | timeout."""
    _LIVE_LOOP_PAIRS.add(1, {KEY_OUTCOME: outcome})


def record_live_loop_drain_failure(source: str) -> None:
    """source: signals | held | watchlist | calendar."""
    _LIVE_LOOP_DRAIN_FAILURES.add(1, {KEY_SOURCE: source})


def record_live_loop_trigger(trigger: str, outcome: str) -> None:
    """trigger: entry | exit; outcome: alerted | throttled | alert_failed."""
    _LIVE_LOOP_TRIGGERS.add(1, {KEY_TRIGGER: trigger, KEY_OUTCOME: outcome})


def record_live_loop_cycle_duration(seconds: float) -> None:
    _LIVE_LOOP_CYCLE_DURATION.record(seconds)


def record_fundsignal_signal(outcome: str) -> None:
    """outcome: emitted | failed."""
    _FUNDSIGNAL_SIGNALS.add(1, {KEY_OUTCOME: outcome})


def record_opportunity_recompute(kind: str, outcome: str) -> None:
    """kind: full | retry; outcome: ok | failed."""
    _OPPORTUNITY_RECOMPUTE.add(1, {KEY_KIND: kind, KEY_OUTCOME: outcome})


def record_opportunity_read_reissue() -> None:
    _OPPORTUNITY_READ_REISSUE.add(1)


def record_template_instantiate(code: grpc.StatusCode | None = None) -> None:
    """None is success (`ok`); a known abort code is its lower-cased name, anything else `other`."""
    if code is None:
        outcome = "ok"
    elif code in _TEMPLATE_ABORT_CODES:
        outcome = code.name.lower()
    else:
        outcome = "other"
    _TEMPLATE_INSTANTIATE.add(1, {KEY_SERVICE: "analysis", KEY_OUTCOME: outcome})


def record_pipeline_attempt(outcome: str) -> None:
    """outcome: succeeded | parked | blocked | retried | failed | dead | expired."""
    _PIPELINE_ATTEMPTS.add(1, {KEY_OUTCOME: outcome})


def record_pipeline_lease_event(outcome: str) -> None:
    """outcome: lost_heartbeat | lost_self_fence | report_rejected | report_abandoned |
    handler_abandoned."""
    _PIPELINE_LEASE_EVENTS.add(1, {KEY_OUTCOME: outcome})


def record_data_stage_symbol(verdict: str) -> None:
    """verdict: covered | no_vendor_data | fetch_failed."""
    _DATA_STAGE_SYMBOLS.add(1, {KEY_VERDICT: verdict})


def record_data_stage_fundamentals(state: str) -> None:
    """state: fresh | stale | unavailable."""
    _DATA_STAGE_FUNDAMENTALS.add(1, {KEY_STATE: state})


def record_data_stage_backfill(kind: str, outcome: str) -> None:
    """kind: history | final; outcome: written | empty | skipped | failed."""
    _DATA_STAGE_BACKFILLS.add(1, {KEY_KIND: kind, KEY_OUTCOME: outcome})


def record_data_stage_filings(outcome: str) -> None:
    """outcome: written | empty | skipped | failed | disabled | error."""
    _DATA_STAGE_FILINGS.add(1, {KEY_OUTCOME: outcome})


def record_data_stage_snapshot_user(outcome: str) -> None:
    """outcome: ok | failed."""
    _DATA_STAGE_SNAPSHOT_USERS.add(1, {KEY_OUTCOME: outcome})


def record_opportunity_blend_unverified(n: int = 1) -> None:
    """No labels."""
    _OPPORTUNITY_BLEND_UNVERIFIED.add(n)


def record_data_stage_signal_snapshot(outcome: str) -> None:
    """outcome: ok | truncated | failed."""
    _DATA_STAGE_SIGNAL_SNAPSHOT.add(1, {KEY_OUTCOME: outcome})


def record_data_stage_hole(kind: str) -> None:
    """kind: short | long."""
    _DATA_STAGE_HOLES_CONFIRMED.add(1, {KEY_KIND: kind})


def record_data_stage_fetch_deferred(reason: str) -> None:
    """reason: rpc | symbol | budget."""
    _DATA_STAGE_FETCH_DEFERRED.add(1, {KEY_REASON: reason})


def record_data_stage_finality(result: str) -> None:
    """result: match | drift | adjusted | unavailable."""
    _DATA_STAGE_FINALITY.add(1, {KEY_RESULT: result})


def record_pipeline_db_duration(
    step: str, phase: str, seconds: float, outcome: str | None = None
) -> None:
    """step: heartbeat | claim | reap | settle | ensure | stats | report | park | handler;
    phase: wait | total; outcome (ok | error | timeout) only on phase=total."""
    attrs = {KEY_STEP: step, KEY_PHASE: phase}
    if outcome is not None:
        attrs[KEY_OUTCOME] = outcome
    _PIPELINE_DB_DURATION.record(seconds, attrs)


def record_evaluation_strategy(outcome: str) -> None:
    """outcome: ok | formula_unreadable | evaluation_failed | defect | data_unavailable | deferred
    | unrun."""
    _EVALUATION_STRATEGIES.add(1, {KEY_OUTCOME: outcome})


def record_evaluation_symbol(outcome: str) -> None:
    """outcome: complete | incomplete | superseded | over_budget | yielded | disabled."""
    _EVALUATION_SYMBOLS.add(1, {KEY_OUTCOME: outcome})


def record_evaluation_indicator_call(kind: str) -> None:
    """kind: builtin | builtin_memo_hit | formula | formula_memo_hit | get_formula."""
    _EVALUATION_INDICATOR_CALLS.add(1, {KEY_KIND: kind})


def record_evaluation_formula_duration(seconds: float) -> None:
    """No labels."""
    _EVALUATION_FORMULA_DURATION.record(seconds)


def record_evaluation_sector_unconfigured() -> None:
    """No labels."""
    _EVALUATION_SECTOR_UNCONFIGURED.add(1)


def record_evaluation_outbox(state: str, n: int = 1) -> None:
    """state: pending | suppressed."""
    _EVALUATION_OUTBOX.add(n, {KEY_STATE: state})


def record_evaluation_parity(aspect: str, result: str, n: int = 1) -> None:
    """aspect: transition | readiness; result: match | mismatch | carried | reconverged |
    new_only | not_comparable. Feature 385 aspects legacy_readiness | legacy_opportunity; result:
    match | mismatch | not_comparable_inputs | not_comparable_finality | not_comparable_definition |
    held_changed | rotation_carried | compute_failed | not_snapshotted | legacy_session |
    signal_snapshot_diff | binding_changed | strategy_after_run | projection_unevaluated |
    fallback | paired_with_marker | membership | unattributed | binding_not_live |
    binding_unevaluable | projection_only | not_comparable_bar | redraw. `not_comparable_bar` and
    `redraw` are overlapping, not additive."""
    _EVALUATION_PARITY.add(n, {KEY_ASPECT: aspect, KEY_RESULT: result})


def record_evaluation_run_drain(seconds: float) -> None:
    """No labels."""
    _EVALUATION_RUN_DRAIN.record(seconds)
