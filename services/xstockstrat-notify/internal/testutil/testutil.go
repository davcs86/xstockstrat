// Package testutil holds the test doubles the notify suites share.
package testutil

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	"github.com/xstockstrat/notify/internal/config"
)

const namespace = "notify"

// Config is the real watcher serving a fixed snapshot of ConfigValues(values).
func Config(values map[string]any) *config.Watcher {
	return config.MustSnapshotWatcher(namespace, ConfigValues(values))
}

// SetConfig replaces the whole snapshot, as a config push does.
func SetConfig(w *config.Watcher, values map[string]any) {
	w.ApplyUpdate(namespace, &configv1.ConfigSnapshot{
		Namespace:  namespace,
		UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT,
		Values:     ConfigValues(values),
	})
}

// ConfigValues is a snapshot's content; values are string, int, float64 or bool.
func ConfigValues(values map[string]any) map[string]*configv1.ConfigValue {
	out := make(map[string]*configv1.ConfigValue, len(values))
	for key, value := range values {
		switch v := value.(type) {
		case string:
			out[key] = &configv1.ConfigValue{Value: &configv1.ConfigValue_StringVal{StringVal: v}}
		case int:
			out[key] = &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: int64(v)}}
		case float64:
			out[key] = &configv1.ConfigValue{Value: &configv1.ConfigValue_FloatVal{FloatVal: v}}
		case bool:
			out[key] = &configv1.ConfigValue{Value: &configv1.ConfigValue_BoolVal{BoolVal: v}}
		default:
			panic(fmt.Sprintf("testutil: config value %q has unsupported type %T", key, value))
		}
	}
	return out
}

// Record is one captured log line.
type Record struct {
	Level   slog.Level
	Message string
	Attrs   map[string]any
}

// Logs records every line written through the default logger.
type Logs struct {
	mu      sync.Mutex
	records []Record
}

// CaptureLogs replaces the default logger until the test ends; the test must not be parallel.
func CaptureLogs(t testing.TB) *Logs {
	t.Helper()
	logs := &Logs{}
	prev := slog.Default()
	slog.SetDefault(slog.New(logHandler{logs: logs}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return logs
}

type logHandler struct {
	logs  *Logs
	attrs []slog.Attr
}

func (logHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h logHandler) WithGroup(string) slog.Handler          { return h }
func (h logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return logHandler{logs: h.logs, attrs: append(append([]slog.Attr(nil), h.attrs...), attrs...)}
}

func (h logHandler) Handle(_ context.Context, r slog.Record) error {
	rec := Record{Level: r.Level, Message: r.Message, Attrs: map[string]any{}}
	for _, a := range h.attrs {
		rec.Attrs[a.Key] = a.Value.Resolve().Any()
	}
	r.Attrs(func(a slog.Attr) bool {
		rec.Attrs[a.Key] = a.Value.Resolve().Any()
		return true
	})
	h.logs.mu.Lock()
	defer h.logs.mu.Unlock()
	h.logs.records = append(h.logs.records, rec)
	return nil
}

// Find returns the captured lines with this message.
func (l *Logs) Find(message string) []Record {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []Record
	for _, r := range l.records {
		if r.Message == message {
			out = append(out, r)
		}
	}
	return out
}

// Text renders every captured line, for assertions that a value never reaches a log.
func (l *Logs) Text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var b strings.Builder
	for _, r := range l.records {
		fmt.Fprintf(&b, "%s %s %v\n", r.Level, r.Message, r.Attrs)
	}
	return b.String()
}

// Metrics reads the notify instruments through a real SDK provider.
type Metrics struct {
	t      testing.TB
	reader *sdkmetric.ManualReader
}

// CaptureMetrics installs a fresh global MeterProvider until the test ends; the test must not be parallel.
func CaptureMetrics(t testing.TB) *Metrics {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	prev := otel.GetMeterProvider()
	otel.SetMeterProvider(provider)
	t.Cleanup(func() {
		otel.SetMeterProvider(prev)
		_ = provider.Shutdown(context.Background())
	})
	return &Metrics{t: t, reader: reader}
}

func (m *Metrics) collect() map[string]metricdata.Aggregation {
	m.t.Helper()
	var rm metricdata.ResourceMetrics
	if err := m.reader.Collect(context.Background(), &rm); err != nil {
		m.t.Fatalf("collect metrics: %v", err)
	}
	out := map[string]metricdata.Aggregation{}
	for _, scope := range rm.ScopeMetrics {
		for _, metric := range scope.Metrics {
			out[metric.Name] = metric.Data
		}
	}
	return out
}

// Counts returns a counter's totals keyed by its attribute values joined with "/", in key order.
func (m *Metrics) Counts(name string) map[string]int64 {
	m.t.Helper()
	out := map[string]int64{}
	sum, _ := m.collect()[name].(metricdata.Sum[int64])
	for _, dp := range sum.DataPoints {
		var parts []string
		for _, kv := range dp.Attributes.ToSlice() {
			parts = append(parts, kv.Value.String())
		}
		out[strings.Join(parts, "/")] += dp.Value
	}
	return out
}

// Deliveries is notify.delivery as "channel/outcome" totals.
func (m *Metrics) Deliveries() map[string]int64 { return m.Counts("notify.delivery") }

// WantDeliveries fails the test unless notify.delivery holds exactly want.
func (m *Metrics) WantDeliveries(want map[string]int64) {
	m.t.Helper()
	if got := m.Deliveries(); !maps.Equal(got, want) {
		m.t.Errorf("notify.delivery = %v, want %v", got, want)
	}
}

// Gauge returns the single value of a gauge, or false when it was not collected.
func (m *Metrics) Gauge(name string) (float64, bool) {
	m.t.Helper()
	g, ok := m.collect()[name].(metricdata.Gauge[float64])
	if !ok || len(g.DataPoints) != 1 {
		return 0, false
	}
	return g.DataPoints[0].Value, true
}
