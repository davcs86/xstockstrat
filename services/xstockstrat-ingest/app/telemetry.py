"""OpenTelemetry initialisation for xstockstrat-ingest.

Activated only when OTEL_ENABLED=true. All imports are deferred so the
service starts cleanly if the OTel packages are absent.
"""

import asyncio
import inspect
import logging
import os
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

    service_name = os.getenv("SERVICE_NAME", "ingest")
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
        from opentelemetry.instrumentation.grpc import GrpcAioInstrumentorServer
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
        svc_name = os.getenv("SERVICE_NAME", "ingest")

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

        log.info("OTel tracing initialised", extra={"endpoint": endpoint, "service": svc_name})

    except Exception as exc:  # noqa: BLE001
        log.warning("OTel init failed — continuing without tracing: %s", exc)


_METER_NAME = "xstockstrat.ingest"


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
    """Observable gauge; `observe()` returns the sample, or None to report nothing. Call
    `register()` after the MeterProvider is installed (and again after it changes)."""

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

    MCP_CLIENT = "mcp_client"
    WEBHOOK_HANDOFF = "webhook_handoff"


def log_tick_ok(logger: logging.Logger, loop, duration_ms: float, state: str | None = None) -> None:
    """One INFO per successful tick; `extra` keys become OTel log attributes via LoggingHandler."""
    extra = {"loop": str(loop), "duration_ms": int(duration_ms)}
    if state:
        extra["state"] = state
    logger.info(LOOP_TICK_OK, extra=extra)


# Label keys; every attribute written by the helpers below uses one of these.
KEY_OUTCOME = "outcome"
KEY_STAGE = "stage"
KEY_REASON = "reason"
KEY_PATH = "path"
KEY_SERVICE = "service"

_SOURCE_POLL = Counter("ingest.source.poll", description="mcp_client source polls by outcome")
_SOURCE_POLL_DURATION = Histogram(
    "ingest.source.poll.duration",
    unit="s",
    description="mcp_client source poll duration",
    buckets=DURATION_BUCKETS_S,
)
_SIGNAL_DROPPED = Counter(
    "ingest.signal.dropped", description="Signal items dropped before ingest, by stage and reason"
)
_SIGNAL_OUTCOME = Counter(
    "ingest.signal.outcome", description="Signal ingest attempts by caller path and outcome"
)
_BACKFILL_JOBS = Counter("ingest.backfill.jobs", description="Backfill job outcomes")
_TEMPLATE_INSTANTIATE = Counter(
    "template.instantiate", description="InstantiateTemplate calls by outcome"
)

_TEMPLATE_ABORT_CODES = frozenset(
    {
        grpc.StatusCode.UNAVAILABLE,
        grpc.StatusCode.NOT_FOUND,
        grpc.StatusCode.INVALID_ARGUMENT,
        grpc.StatusCode.ALREADY_EXISTS,
        grpc.StatusCode.FAILED_PRECONDITION,
    }
)


def record_source_poll(outcome: str) -> None:
    """outcome: ok | no_bearer | config_error | all_items_failed | error."""
    _SOURCE_POLL.add(1, {KEY_OUTCOME: outcome})


def record_source_poll_duration(seconds: float) -> None:
    _SOURCE_POLL_DURATION.record(seconds)


def record_signal_dropped(stage: str, reason: str) -> None:
    """stage: extract; reason: non_object | bad_symbol_direction | bad_conviction."""
    _SIGNAL_DROPPED.add(1, {KEY_STAGE: stage, KEY_REASON: reason})


def record_signal_outcome(path: str, outcome: str) -> None:
    """path: mcp_poll | rpc; outcome: ingested | deduplicated | rejected | error."""
    _SIGNAL_OUTCOME.add(1, {KEY_PATH: path, KEY_OUTCOME: outcome})


def record_backfill_job(outcome: str) -> None:
    """outcome: failed."""
    _BACKFILL_JOBS.add(1, {KEY_OUTCOME: outcome})


def record_template_instantiate(code: grpc.StatusCode | None = None) -> None:
    """None is success (`ok`); a known abort code is its lower-cased name, anything else `other`."""
    if code is None:
        outcome = "ok"
    elif code in _TEMPLATE_ABORT_CODES:
        outcome = code.name.lower()
    else:
        outcome = "other"
    _TEMPLATE_INSTANTIATE.add(1, {KEY_SERVICE: "ingest", KEY_OUTCOME: outcome})
