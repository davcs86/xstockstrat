package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.25.0"
	"google.golang.org/grpc/codes"
)

// logProviderInstalled is set by Init once the global LoggerProvider is in place; WrapLogHandler
// returns its base handler untouched until then.
var logProviderInstalled atomic.Bool

// meterGen is bumped by Init after it installs its MeterProvider; bound instruments rebind when it
// or the global provider's identity changes.
var meterGen atomic.Uint64

const meterName = "xstockstrat.ingest"

// Init initialises the global OTel trace, metric and log providers and returns a shutdown and a
// forceFlush function. When OTEL_ENABLED is not "true" it returns two no-ops immediately. Any
// exporter-construction error returns (nil, nil, err) with nothing installed, so callers stay non-fatal.
func Init(ctx context.Context) (shutdown func(context.Context) error, forceFlush func(context.Context) error, err error) {
	noop := func(context.Context) error { return nil }
	if os.Getenv("OTEL_ENABLED") != "true" {
		return noop, noop, nil
	}

	// No endpoint/insecure options on any exporter: they override OTEL_EXPORTER_OTLP_* (path, TLS, headers).
	texp, err := otlptracehttp.New(ctx, otlptracehttp.WithTimeout(5*time.Second))
	if err != nil {
		return nil, nil, err
	}
	mexp, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, nil, err
	}
	lexp, err := otlploghttp.New(ctx)
	if err != nil {
		return nil, nil, err
	}

	p := hostProvider()
	res, err := newResource(ctx, p)
	if err != nil {
		return nil, nil, err
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(texp),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	// Without a propagator otelgrpc ignores an inbound traceparent, so every RPC becomes a root span.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))

	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(newHostLabelExporter(mexp, p))),
		sdkmetric.WithResource(res),
		sdkmetric.WithView(serverMetricViews()...),
	)
	otel.SetMeterProvider(mp)
	meterGen.Add(1)

	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(lexp)),
		sdklog.WithResource(res),
	)
	otel.SetLoggerProvider(lp)
	logProviderInstalled.Store(true)

	shutdown = func(ctx context.Context) error {
		return errors.Join(tp.Shutdown(ctx), mp.Shutdown(ctx), lp.Shutdown(ctx))
	}
	forceFlush = func(ctx context.Context) error {
		return errors.Join(tp.ForceFlush(ctx), mp.ForceFlush(ctx), lp.ForceFlush(ctx))
	}
	return shutdown, forceFlush, nil
}

// LogInitialised writes the startup line. Call it once slog's default exports, so the line is exported too.
func LogInitialised(ctx context.Context) {
	if os.Getenv("OTEL_ENABLED") != "true" {
		return
	}
	endpoint, set := os.LookupEnv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if !set {
		endpoint = "SDK default"
	}
	slog.InfoContext(ctx, "OTel tracing initialised", "endpoint", endpoint, "service", serviceName())
}

// serverMetricViews keeps only `rpc.server.duration`, the instrument otelgrpc's server handler
// creates, by dropping its four size/count siblings (cardinality, design PR-A Views).
func serverMetricViews() []sdkmetric.View {
	dropped := []string{
		"rpc.server.request.size",
		"rpc.server.response.size",
		"rpc.server.requests_per_rpc",
		"rpc.server.responses_per_rpc",
	}
	views := make([]sdkmetric.View, 0, len(dropped))
	for _, name := range dropped {
		views = append(views, sdkmetric.NewView(
			sdkmetric.Instrument{Name: name},
			sdkmetric.Stream{Aggregation: sdkmetric.AggregationDrop{}},
		))
	}
	return views
}

// serviceName is the SERVICE_NAME default shared by newResource and the log bridge.
func serviceName() string {
	if n := os.Getenv("SERVICE_NAME"); n != "" {
		return n
	}
	return "ingest"
}

func deploymentEnvironment() string {
	if e := os.Getenv("APPLICATION_ENV"); e != "" {
		return e
	}
	return "development"
}

// hostProvider accepts only the exact lowercase deploy-target names; anything else (unset, wrong
// case, unrecognised) is "unknown", never an error.
func hostProvider() string {
	switch p := os.Getenv("HOST_PROVIDER"); p {
	case "digitalocean", "homelab":
		return p
	}
	return "unknown"
}

// newResource builds the sole OTel Resource input to Init (its omissions are guarded by
// TestNewResourceOmitsTradingMode).
func newResource(ctx context.Context, p string) (*resource.Resource, error) {
	return resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceName(serviceName()),
			semconv.DeploymentEnvironment(deploymentEnvironment()),
			semconv.ServiceInstanceID(p+"-"+serviceName()),
			attribute.String("platform", "xstockstrat"),
			attribute.String("host.provider", p),
		),
	)
}

// sameProvider never panics, even when a provider's dynamic type is not comparable.
func sameProvider(a, b metric.MeterProvider) (same bool) {
	defer func() {
		if recover() != nil {
			same = false
		}
	}()
	return a == b
}

type bound[T any] struct {
	provider metric.MeterProvider
	gen      uint64
	inst     T
}

// binding caches one instrument for the MeterProvider and meterGen it was created against.
type binding[T any] struct{ cur atomic.Pointer[bound[T]] }

func (b *binding[T]) get(create func(metric.Meter) (T, error)) (T, bool) {
	var zero T
	p := otel.GetMeterProvider()
	if p == nil {
		return zero, false
	}
	gen := meterGen.Load()
	if c := b.cur.Load(); c != nil && c.gen == gen && sameProvider(c.provider, p) {
		return c.inst, true
	}
	inst, err := create(p.Meter(meterName))
	if err != nil {
		return zero, false
	}
	b.cur.Store(&bound[T]{provider: p, gen: gen, inst: inst})
	return inst, true
}

// Counter is an Int64Counter that rebinds when the global MeterProvider changes.
type Counter struct {
	name string
	opts []metric.Int64CounterOption
	b    binding[metric.Int64Counter]
}

func NewCounter(name string, opts ...metric.Int64CounterOption) *Counter {
	return &Counter{name: name, opts: opts}
}

func (c *Counter) Add(ctx context.Context, n int64, attrs ...attribute.KeyValue) {
	if c == nil {
		return
	}
	inst, ok := c.b.get(func(m metric.Meter) (metric.Int64Counter, error) {
		return m.Int64Counter(c.name, c.opts...)
	})
	if ok {
		inst.Add(ctx, n, metric.WithAttributes(attrs...))
	}
}

// Histogram is a Float64Histogram that rebinds when the global MeterProvider changes.
type Histogram struct {
	name string
	opts []metric.Float64HistogramOption
	b    binding[metric.Float64Histogram]
}

func NewHistogram(name string, opts ...metric.Float64HistogramOption) *Histogram {
	return &Histogram{name: name, opts: opts}
}

func (h *Histogram) Record(ctx context.Context, v float64, attrs ...attribute.KeyValue) {
	if h == nil {
		return
	}
	inst, ok := h.b.get(func(m metric.Meter) (metric.Float64Histogram, error) {
		return m.Float64Histogram(h.name, h.opts...)
	})
	if ok {
		inst.Record(ctx, v, metric.WithAttributes(attrs...))
	}
}

// Loop names a background loop; each service declares its closed constant set and Loops slice.
type Loop string

// LoopTickOKMsg is the liveness record's message; operators match on this exact text.
const LoopTickOKMsg = "loop tick ok"

// LogTickOK takes a duration, not a start time, so the caller's clock seam controls duration_ms.
func LogTickOK(ctx context.Context, loop Loop, d time.Duration, state string) {
	args := []any{"loop", string(loop), "duration_ms", d.Milliseconds()}
	if state != "" {
		args = append(args, "state", state)
	}
	slog.InfoContext(ctx, LoopTickOKMsg, args...)
}

// Ingest label keys; a recorded attribute key outside this set fails the allowlist test.
const (
	KeyOutcome = "outcome"
	KeyStage   = "stage"
	KeyReason  = "reason"
	KeyPath    = "path"
	KeyService = "service"
)

const (
	LoopMCPClient      Loop = "mcp_client"
	LoopWebhookHandoff Loop = "webhook_handoff"
)

var Loops = []Loop{LoopMCPClient, LoopWebhookHandoff}

// DurationBucketsS are the boundaries of every seconds-unit histogram: the SDK defaults are milliseconds.
var DurationBucketsS = []float64{0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10, 15, 30, 60, 120, 300, 600, 1200, 1800}

var (
	sourcePoll         = NewCounter("ingest.source.poll", metric.WithDescription("mcp_client source polls by outcome"))
	sourcePollDuration = NewHistogram("ingest.source.poll.duration",
		metric.WithUnit("s"),
		metric.WithDescription("mcp_client source poll duration"),
		metric.WithExplicitBucketBoundaries(DurationBucketsS...))
	signalDropped       = NewCounter("ingest.signal.dropped", metric.WithDescription("Signal items dropped before ingest, by stage and reason"))
	signalOutcome       = NewCounter("ingest.signal.outcome", metric.WithDescription("Signal ingest attempts by caller path and outcome"))
	backfillJobs        = NewCounter("ingest.backfill.jobs", metric.WithDescription("Backfill job outcomes"))
	templateInstantiate = NewCounter("template.instantiate", metric.WithDescription("InstantiateTemplate calls by outcome"))
)

// RecordSourcePoll: outcome is ok | no_bearer | config_error | all_items_failed | error.
func RecordSourcePoll(ctx context.Context, outcome string) {
	sourcePoll.Add(ctx, 1, attribute.String(KeyOutcome, outcome))
}

func RecordSourcePollDuration(ctx context.Context, d time.Duration) {
	sourcePollDuration.Record(ctx, d.Seconds())
}

// RecordSignalDropped: reason is non_object | bad_symbol_direction | bad_conviction.
func RecordSignalDropped(ctx context.Context, reason string) {
	signalDropped.Add(ctx, 1, attribute.String(KeyStage, "extract"), attribute.String(KeyReason, reason))
}

// RecordSignalOutcome: path is mcp_poll | rpc; outcome is ingested | deduplicated | rejected | error.
func RecordSignalOutcome(ctx context.Context, path, outcome string) {
	signalOutcome.Add(ctx, 1, attribute.String(KeyPath, path), attribute.String(KeyOutcome, outcome))
}

func RecordBackfillJobFailed(ctx context.Context) {
	backfillJobs.Add(ctx, 1, attribute.String(KeyOutcome, "failed"))
}

var templateOutcomes = map[codes.Code]string{
	codes.OK:                 "ok",
	codes.Unavailable:        "unavailable",
	codes.NotFound:           "not_found",
	codes.InvalidArgument:    "invalid_argument",
	codes.AlreadyExists:      "already_exists",
	codes.FailedPrecondition: "failed_precondition",
}

func RecordTemplateInstantiate(ctx context.Context, code codes.Code) {
	outcome, ok := templateOutcomes[code]
	if !ok {
		outcome = "other"
	}
	templateInstantiate.Add(ctx, 1, attribute.String(KeyService, "ingest"), attribute.String(KeyOutcome, outcome))
}

// infoFloor drops records below INFO before the log bridge, which has no level gate of its own.
type infoFloor struct{ slog.Handler }

// InfoFloor keeps DEBUG records out of both stdout and the OTLP export.
func InfoFloor(h slog.Handler) slog.Handler { return infoFloor{h} }

func (h infoFloor) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= slog.LevelInfo && h.Handler.Enabled(ctx, l)
}

func (h infoFloor) WithAttrs(attrs []slog.Attr) slog.Handler {
	return infoFloor{h.Handler.WithAttrs(attrs)}
}

func (h infoFloor) WithGroup(name string) slog.Handler { return infoFloor{h.Handler.WithGroup(name)} }
