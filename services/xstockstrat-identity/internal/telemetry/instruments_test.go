package telemetry

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// No t.Parallel() in this file: every test swaps the process-global MeterProvider or slog default.

func restoreMeterProvider(t *testing.T) {
	t.Helper()
	prev := otel.GetMeterProvider()
	t.Cleanup(func() { otel.SetMeterProvider(prev) })
}

func newReaderProvider(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithView(serverMetricViews()...))
	t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })
	otel.SetMeterProvider(mp)
	return reader
}

func collect(t *testing.T, reader *sdkmetric.ManualReader) map[string]metricdata.Aggregation {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	out := map[string]metricdata.Aggregation{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			out[m.Name] = m.Data
		}
	}
	return out
}

func counterSum(t *testing.T, got map[string]metricdata.Aggregation, name string) int64 {
	t.Helper()
	sum, ok := got[name].(metricdata.Sum[int64])
	if !ok {
		t.Fatalf("%s not collected as an int64 sum (seen=%v)", name, got)
	}
	var total int64
	for _, dp := range sum.DataPoints {
		total += dp.Value
	}
	return total
}

func histogramCount(t *testing.T, got map[string]metricdata.Aggregation, name string) uint64 {
	t.Helper()
	h, ok := got[name].(metricdata.Histogram[float64])
	if !ok {
		t.Fatalf("%s not collected as a float64 histogram (seen=%v)", name, got)
	}
	var n uint64
	for _, dp := range h.DataPoints {
		n += dp.Count
	}
	return n
}

func gaugeValues(t *testing.T, got map[string]metricdata.Aggregation, name string) []float64 {
	t.Helper()
	g, ok := got[name].(metricdata.Gauge[float64])
	if !ok {
		t.Fatalf("%s not collected as a float64 gauge (seen=%v)", name, got)
	}
	vals := make([]float64, 0, len(g.DataPoints))
	for _, dp := range g.DataPoints {
		vals = append(vals, dp.Value)
	}
	return vals
}

func TestAccessorsRebindWhenProviderChanges(t *testing.T) {
	restoreMeterProvider(t)
	ctx := context.Background()
	c := NewCounter("test.rebind.counter")
	h := NewHistogram("test.rebind.histogram")
	gaugeVal := 1.0
	g := NewGauge("test.rebind.gauge", func(context.Context) (float64, bool) { return gaugeVal, true })
	attr := attribute.String("outcome", "ok")

	readerA := newReaderProvider(t)
	c.Add(ctx, 1, attr)
	h.Record(ctx, 0.5, attr)
	g.Register()
	g.Register()

	readerB := newReaderProvider(t)
	c.Add(ctx, 1, attr)
	h.Record(ctx, 0.25, attr)
	gaugeVal = 2
	g.Register()

	gotA, gotB := collect(t, readerA), collect(t, readerB)
	if n := counterSum(t, gotA, "test.rebind.counter"); n != 1 {
		t.Errorf("provider A counter = %d, want exactly its own 1", n)
	}
	if n := counterSum(t, gotB, "test.rebind.counter"); n != 1 {
		t.Errorf("provider B counter = %d, want exactly its own 1", n)
	}
	if n := histogramCount(t, gotA, "test.rebind.histogram"); n != 1 {
		t.Errorf("provider A histogram count = %d, want 1", n)
	}
	if n := histogramCount(t, gotB, "test.rebind.histogram"); n != 1 {
		t.Errorf("provider B histogram count = %d, want 1", n)
	}
	if vals := gaugeValues(t, gotB, "test.rebind.gauge"); len(vals) != 1 || vals[0] != 2 {
		t.Errorf("provider B gauge = %v, want [2]", vals)
	}
	if g, ok := gotA["test.rebind.gauge"].(metricdata.Gauge[float64]); ok && len(g.DataPoints) != 0 {
		t.Errorf("provider A still observes the gauge after the move to B: %v", g.DataPoints)
	}
}

func TestGaugeSkipsObservationWhenNotOK(t *testing.T) {
	restoreMeterProvider(t)
	reader := newReaderProvider(t)
	NewGauge("test.gauge.skip", func(context.Context) (float64, bool) { return 7, false }).Register()

	if g, ok := collect(t, reader)["test.gauge.skip"].(metricdata.Gauge[float64]); ok && len(g.DataPoints) != 0 {
		t.Errorf("gauge reported %v while observe returned false", g.DataPoints)
	}
}

func TestAccessorsAreNoOpWhenDisabled(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "")
	captureSlog(t)
	restoreMeterProvider(t)
	otel.SetMeterProvider(noop.NewMeterProvider())
	ctx := context.Background()

	NewCounter("test.noop.counter").Add(ctx, 1)
	NewHistogram("test.noop.histogram").Record(ctx, 1)
	NewGauge("test.noop.gauge", func(context.Context) (float64, bool) { return 1, true }).Register()
	NewGauge("test.noop.gauge.nilobserve", nil).Register()

	var nc *Counter
	var nh *Histogram
	var ng *Gauge
	nc.Add(ctx, 1)
	nh.Record(ctx, 1)
	ng.Register()
}

func captureSlog(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	return &buf
}

func TestServerMetricViewsUnchangedAndNoClientInstruments(t *testing.T) {
	views := serverMetricViews()
	if len(views) != 4 {
		t.Fatalf("serverMetricViews() has %d views, want exactly 4", len(views))
	}
	dropped := []string{
		"rpc.server.request.size",
		"rpc.server.response.size",
		"rpc.server.requests_per_rpc",
		"rpc.server.responses_per_rpc",
	}
	for i, name := range dropped {
		s, ok := views[i](sdkmetric.Instrument{Name: name})
		if !ok {
			t.Errorf("view %d does not match %q", i, name)
			continue
		}
		if _, drop := s.Aggregation.(sdkmetric.AggregationDrop); !drop {
			t.Errorf("view %d aggregation for %q = %T, want AggregationDrop", i, name, s.Aggregation)
		}
	}
	for i, v := range views {
		if _, ok := v(sdkmetric.Instrument{Name: "rpc.server.duration"}); ok {
			t.Errorf("view %d matches rpc.server.duration, which must be kept", i)
		}
	}

	restoreMeterProvider(t)
	reader := newReaderProvider(t)
	ctx := context.Background()
	NewCounter("test.views.counter").Add(ctx, 1)
	NewHistogram("test.views.histogram").Record(ctx, 1)
	NewGauge("test.views.gauge", func(context.Context) (float64, bool) { return 1, true }).Register()
	got := collect(t, reader)
	if len(got) == 0 {
		t.Fatal("reader collected nothing after exercising the accessors")
	}
	for name := range got {
		if strings.HasPrefix(name, "rpc.client.") {
			t.Errorf("unexpected client instrument %q collected", name)
		}
	}
}

// Every produced instrument: its name, and the one label key it carries ("" for none).
var identityInstruments = map[string]string{
	"identity.login.failures":          "reason",
	"identity.token.validate_failures": "reason",
	"identity.oauth.exchange_failures": "reason",
	"identity.refresh.rejections":      "kind",
	"identity.revoke.unverifiable":     "",
	"identity.link.failures":           "reason",
	"identity.audit.failures":          "event_type",
	"identity.audit.append.duration":   "",
}

func recordEveryInstrument(ctx context.Context) {
	RecordLoginFailure(ctx, "bad_password")
	RecordValidateFailure(ctx, "expired")
	RecordExchangeFailure(ctx, "replay")
	RecordRefreshRejection(ctx, "oauth")
	RecordRevokeUnverifiable(ctx)
	RecordLinkFailure(ctx, "link_disabled")
	RecordAuditFailure(ctx, "identity.user.created")
	RecordAuditAppendDuration(ctx, 0.02)
}

// AC-23: exactly the eight instruments, each with its label key and no other.
func TestIdentityInstruments_NamesAndLabels(t *testing.T) {
	restoreMeterProvider(t)
	reader := newReaderProvider(t)
	recordEveryInstrument(context.Background())

	got := collect(t, reader)
	if len(got) != len(identityInstruments) {
		t.Errorf("collected %d instruments, want %d: %v", len(got), len(identityInstruments), got)
	}
	for name, key := range identityInstruments {
		var sets []attribute.Set
		switch data := got[name].(type) {
		case metricdata.Sum[int64]:
			if n := counterSum(t, got, name); n != 1 {
				t.Errorf("%s = %d, want 1", name, n)
			}
			for _, dp := range data.DataPoints {
				sets = append(sets, dp.Attributes)
			}
		case metricdata.Histogram[float64]:
			for _, dp := range data.DataPoints {
				sets = append(sets, dp.Attributes)
			}
		default:
			t.Errorf("%s was not collected", name)
			continue
		}
		for _, set := range sets {
			if key == "" {
				if set.Len() != 0 {
					t.Errorf("%s labels = %v, want none", name, set.ToSlice())
				}
				continue
			}
			if _, ok := set.Value(attribute.Key(key)); !ok || set.Len() != 1 {
				t.Errorf("%s labels = %v, want only %q", name, set.ToSlice(), key)
			}
		}
	}
}

func TestRecordAuditFailure_LabelsOnlyAuditedEventTypes(t *testing.T) {
	restoreMeterProvider(t)
	reader := newReaderProvider(t)
	ctx := context.Background()
	want := map[string]int64{"other": 2}
	for _, eventType := range AuditEventTypes {
		RecordAuditFailure(ctx, eventType)
		want[eventType] = 1
	}
	RecordAuditFailure(ctx, "x")
	RecordAuditFailure(ctx, "")

	if len(AuditEventTypes) != 7 {
		t.Errorf("AuditEventTypes has %d entries, want 7", len(AuditEventTypes))
	}
	got := map[string]int64{}
	for _, dp := range collect(t, reader)["identity.audit.failures"].(metricdata.Sum[int64]).DataPoints {
		label, _ := dp.Attributes.Value(KeyEventType)
		got[label.AsString()] += dp.Value
	}
	if !maps.Equal(got, want) {
		t.Errorf("identity.audit.failures by event_type = %v, want %v", got, want)
	}
}

// The SDK default bounds are milliseconds: a seconds histogram without its own bounds is one bucket.
func TestAuditAppendDuration_IsASecondsHistogram(t *testing.T) {
	restoreMeterProvider(t)
	reader := newReaderProvider(t)
	RecordAuditAppendDuration(context.Background(), 0.02)

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	m := rm.ScopeMetrics[0].Metrics[0]
	if m.Name != "identity.audit.append.duration" || m.Unit != "s" {
		t.Fatalf("collected %q with unit %q, want identity.audit.append.duration in s", m.Name, m.Unit)
	}
	want := []float64{0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10, 15, 30, 60, 120, 300, 600, 1200, 1800}
	if bounds := m.Data.(metricdata.Histogram[float64]).DataPoints[0].Bounds; !slices.Equal(bounds, want) {
		t.Errorf("bucket bounds = %v, want %v", bounds, want)
	}
}

func TestIdentityInstruments_AreNoOpsWithoutAProvider(t *testing.T) {
	logs := captureSlog(t)
	restoreMeterProvider(t)
	otel.SetMeterProvider(noop.NewMeterProvider())
	recordEveryInstrument(context.Background())
	if logs.Len() != 0 {
		t.Errorf("recording without a provider logged %s", logs)
	}
}

var errInstrumentFault = errors.New("instrument fault")

// faultyProvider hands out meters that build every instrument on a real SDK meter and still report
// an error, so an accessor that ignored the error would export.
type faultyProvider struct {
	metric.MeterProvider
	failInstruments bool
	registrations   atomic.Int64
}

type faultyMeter struct {
	metric.Meter
	p *faultyProvider
}

func (p *faultyProvider) Meter(name string, opts ...metric.MeterOption) metric.Meter {
	return &faultyMeter{Meter: p.MeterProvider.Meter(name, opts...), p: p}
}

func (m *faultyMeter) fault(err error) error {
	if m.p.failInstruments {
		return errInstrumentFault
	}
	return err
}

func (m *faultyMeter) Int64Counter(name string, opts ...metric.Int64CounterOption) (metric.Int64Counter, error) {
	inst, err := m.Meter.Int64Counter(name, opts...)
	return inst, m.fault(err)
}

func (m *faultyMeter) Float64Histogram(name string, opts ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
	inst, err := m.Meter.Float64Histogram(name, opts...)
	return inst, m.fault(err)
}

func (m *faultyMeter) Float64ObservableGauge(name string, opts ...metric.Float64ObservableGaugeOption) (metric.Float64ObservableGauge, error) {
	inst, err := m.Meter.Float64ObservableGauge(name, opts...)
	return inst, m.fault(err)
}

func (m *faultyMeter) RegisterCallback(metric.Callback, ...metric.Observable) (metric.Registration, error) {
	m.p.registrations.Add(1)
	return noop.Registration{}, errInstrumentFault
}

// An erroring meter is the Go form of the Node suite's throwing meter.
func TestAccessorsDropAnInstrumentWhoseMeterErrors(t *testing.T) {
	for _, tc := range []struct {
		name              string
		failInstruments   bool
		wantRegistrations int64
		wantDropped       []string
	}{
		// The gauge is dropped before its callback is ever offered to the meter.
		{"instrument creation fails", true, 0, []string{"test.fault.counter", "test.fault.histogram"}},
		// A failed registration is not kept: the second Register offers the callback again.
		{"callback registration fails", false, 2, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			restoreMeterProvider(t)
			reader := newReaderProvider(t)
			faulty := &faultyProvider{MeterProvider: otel.GetMeterProvider(), failInstruments: tc.failInstruments}
			otel.SetMeterProvider(faulty)
			ctx := context.Background()

			c := NewCounter("test.fault.counter")
			h := NewHistogram("test.fault.histogram")
			g := NewGauge("test.fault.gauge", func(context.Context) (float64, bool) { return 1, true })
			for range 2 {
				c.Add(ctx, 1)
				h.Record(ctx, 1)
				g.Register()
			}

			if n := faulty.registrations.Load(); n != tc.wantRegistrations {
				t.Errorf("the gauge callback was offered to the meter %d times, want %d", n, tc.wantRegistrations)
			}
			got := collect(t, reader)
			for _, name := range tc.wantDropped {
				if data, ok := got[name]; ok {
					t.Errorf("%s was exported although its meter reported an error: %+v", name, data)
				}
			}
		})
	}
}
