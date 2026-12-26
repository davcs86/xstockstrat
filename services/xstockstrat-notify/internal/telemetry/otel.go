package telemetry

import (
	"context"
	"errors"
	"os"
	"sync"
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
)

// logProviderInstalled is set by Init once the global LoggerProvider is in place; WrapLogHandler
// returns its base handler untouched until then.
var logProviderInstalled atomic.Bool

// meterGen is bumped by Init after it installs its MeterProvider; bound instruments rebind when it
// or the global provider's identity changes.
var meterGen atomic.Uint64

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
	return "notify"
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
			semconv.DeploymentEnvironment(os.Getenv("APPLICATION_ENV")),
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
	inst, err := create(p.Meter(serviceName()))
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

// Gauge is a Float64ObservableGauge; observe reports a sample only when its bool is true.
type Gauge struct {
	name    string
	observe func(context.Context) (float64, bool)
	opts    []metric.Float64ObservableGaugeOption

	mu       sync.Mutex
	provider metric.MeterProvider
	gen      uint64
	reg      metric.Registration
}

func NewGauge(name string, observe func(context.Context) (float64, bool), opts ...metric.Float64ObservableGaugeOption) *Gauge {
	return &Gauge{name: name, observe: observe, opts: opts}
}

// Register is idempotent per provider; a provider change moves the callback to the new provider.
func (g *Gauge) Register() {
	if g == nil || g.observe == nil {
		return
	}
	p := otel.GetMeterProvider()
	if p == nil {
		return
	}
	gen := meterGen.Load()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.reg != nil && g.gen == gen && sameProvider(g.provider, p) {
		return
	}
	m := p.Meter(serviceName())
	inst, err := m.Float64ObservableGauge(g.name, g.opts...)
	if err != nil {
		return
	}
	reg, err := m.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		if v, ok := g.observe(ctx); ok {
			o.ObserveFloat64(inst, v)
		}
		return nil
	}, inst)
	if err != nil {
		return
	}
	if g.reg != nil {
		_ = g.reg.Unregister()
	}
	g.provider, g.gen, g.reg = p, gen, reg
}

const (
	KeyChannel = "channel"
	KeyOutcome = "outcome"
	KeyReason  = "reason"
)

// Channel and Outcome are the closed label values of notify.delivery.
type (
	Channel        string
	Outcome        string
	EvictionReason string
)

const (
	ChannelFanout   Channel = "fanout"
	ChannelSlack    Channel = "slack"
	ChannelSendGrid Channel = "sendgrid"
	ChannelPush     Channel = "push"
	ChannelWebhook  Channel = "webhook"
	ChannelCommsgun Channel = "commsgun"
)

const (
	OutcomeGatedSeverity    Outcome = "gated_severity"
	OutcomeGatedConviction  Outcome = "gated_conviction"
	OutcomeDeduped          Outcome = "deduped"
	OutcomeDispatchError    Outcome = "dispatch_error"
	OutcomeSent             Outcome = "sent"
	OutcomeHTTPError        Outcome = "http_error"
	OutcomeTimeout          Outcome = "timeout"
	OutcomeError            Outcome = "error"
	OutcomeDisabled         Outcome = "disabled"
	OutcomeAdminLookupError Outcome = "admin_lookup_error"
	OutcomeNoAudience       Outcome = "no_audience"
	OutcomePruned           Outcome = "pruned"
	OutcomeDead             Outcome = "dead"
	OutcomeQueued           Outcome = "queued"
	OutcomeEnqueueError     Outcome = "enqueue_error"
	OutcomeUnconfigured     Outcome = "unconfigured"
	OutcomeNoAppKey         Outcome = "no_app_key"
	OutcomeSecretUnresolved Outcome = "secret_unresolved"
	OutcomeNoEndpoint       Outcome = "no_endpoint"
	OutcomeRerouted         Outcome = "rerouted"
)

const (
	EvictionWriteError   EvictionReason = "write_error"
	EvictionBackpressure EvictionReason = "backpressure"
)

var (
	delivery = NewCounter("notify.delivery",
		metric.WithDescription("Side-channel delivery outcomes by channel"))
	streamEvictions = NewCounter("notify.stream.evictions",
		metric.WithDescription("StreamAlerts subscribers removed by reason"))
	readSubscribers   atomic.Pointer[func() int]
	streamSubscribers = NewGauge("notify.stream.subscribers", func(context.Context) (float64, bool) {
		if read := readSubscribers.Load(); read != nil {
			return float64((*read)()), true
		}
		return 0, true
	})
)

// RecordDelivery never labels by category or source service: both are unbounded.
func RecordDelivery(ctx context.Context, channel Channel, outcome Outcome) {
	delivery.Add(ctx, 1, attribute.String(KeyChannel, string(channel)), attribute.String(KeyOutcome, string(outcome)))
}

func RecordStreamEviction(ctx context.Context, reason EvictionReason) {
	streamEvictions.Add(ctx, 1, attribute.String(KeyReason, string(reason)))
	streamSubscribers.Register()
}

// ObserveStreamSubscribers makes notify.stream.subscribers report read(); call it after Init.
func ObserveStreamSubscribers(read func() int) {
	readSubscribers.Store(&read)
	streamSubscribers.Register()
}
