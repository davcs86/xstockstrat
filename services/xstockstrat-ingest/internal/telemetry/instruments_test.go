package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"google.golang.org/grpc/codes"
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

func TestAccessorsRebindWhenProviderChanges(t *testing.T) {
	restoreMeterProvider(t)
	ctx := context.Background()
	c := NewCounter("test.rebind.counter")
	h := NewHistogram("test.rebind.histogram")
	attr := attribute.String("outcome", "ok")

	readerA := newReaderProvider(t)
	c.Add(ctx, 1, attr)
	h.Record(ctx, 0.5, attr)

	readerB := newReaderProvider(t)
	c.Add(ctx, 1, attr)
	h.Record(ctx, 0.25, attr)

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
}

func TestAccessorsAreNoOpWhenDisabled(t *testing.T) {
	t.Setenv("OTEL_ENABLED", "")
	captureSlog(t)
	restoreMeterProvider(t)
	otel.SetMeterProvider(noop.NewMeterProvider())
	ctx := context.Background()

	NewCounter("test.noop.counter").Add(ctx, 1)
	NewHistogram("test.noop.histogram").Record(ctx, 1)

	var nc *Counter
	var nh *Histogram
	nc.Add(ctx, 1)
	nh.Record(ctx, 1)

	LogTickOK(ctx, Loop("noop_loop"), time.Second, "")
}

func captureSlog(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	return &buf
}

func decodeRecords(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var recs []map[string]any
	dec := json.NewDecoder(buf)
	dec.UseNumber()
	for dec.More() {
		rec := map[string]any{}
		if err := dec.Decode(&rec); err != nil {
			t.Fatalf("decode slog record: %v", err)
		}
		recs = append(recs, rec)
	}
	return recs
}

func TestLogTickOKWritesOneInfoRecord(t *testing.T) {
	buf := captureSlog(t)
	LogTickOK(context.Background(), Loop("unit_loop"), 1500*time.Millisecond, "")

	recs := decodeRecords(t, buf)
	if len(recs) != 1 {
		t.Fatalf("got %d records, want 1: %s", len(recs), buf.String())
	}
	rec := recs[0]
	if rec["msg"] != LoopTickOKMsg || LoopTickOKMsg != "loop tick ok" {
		t.Errorf("msg = %v, want %q", rec["msg"], "loop tick ok")
	}
	if rec["level"] != "INFO" {
		t.Errorf("level = %v, want INFO", rec["level"])
	}
	if rec["loop"] != "unit_loop" {
		t.Errorf("loop = %v, want unit_loop", rec["loop"])
	}
	d, ok := rec["duration_ms"].(json.Number)
	if !ok {
		t.Fatalf("duration_ms = %#v, want a JSON number", rec["duration_ms"])
	}
	if n, err := d.Int64(); err != nil || n != 1500 {
		t.Errorf("duration_ms = %v (err %v), want integer 1500", d, err)
	}
	if _, has := rec["state"]; has {
		t.Errorf("state present for an empty state: %v", rec["state"])
	}
}

func TestLogTickOKIncludesNonEmptyState(t *testing.T) {
	buf := captureSlog(t)
	LogTickOK(context.Background(), Loop("unit_loop"), 0, "idle")

	recs := decodeRecords(t, buf)
	if len(recs) != 1 || recs[0]["state"] != "idle" {
		t.Errorf("records = %v, want one record with state idle", recs)
	}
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

var forbiddenLabelKeys = []string{
	"user_id", "email", "client_id", "account_id", "order_id", "intent_id", "symbol", "strategy_id",
	"stream_key", "slug", "category", "internal_caller", "secret", "api_key", "token",
}

// Every ingest instrument is collected under its registered name with label keys from the closed set.
func TestIngestInstrumentsUseTheClosedLabelSet(t *testing.T) {
	restoreMeterProvider(t)
	reader := newReaderProvider(t)
	ctx := context.Background()
	RecordSourcePoll(ctx, "ok")
	RecordSourcePollDuration(ctx, 1500*time.Millisecond)
	RecordSignalDropped(ctx, "non_object")
	RecordSignalOutcome(ctx, "rpc", "ingested")
	RecordBackfillJobFailed(ctx)
	RecordTemplateInstantiate(ctx, codes.OK)

	want := map[string]map[string]string{
		"ingest.source.poll":          {"outcome": "ok"},
		"ingest.source.poll.duration": {},
		"ingest.signal.dropped":       {"stage": "extract", "reason": "non_object"},
		"ingest.signal.outcome":       {"path": "rpc", "outcome": "ingested"},
		"ingest.backfill.jobs":        {"outcome": "failed"},
		"template.instantiate":        {"service": "ingest", "outcome": "ok"},
	}
	allowed := map[string]bool{KeyOutcome: true, KeyStage: true, KeyReason: true, KeyPath: true, KeyService: true}
	for _, k := range forbiddenLabelKeys {
		if allowed[k] {
			t.Errorf("label key %q is forbidden", k)
		}
	}
	got := collect(t, reader)
	if len(got) != len(want) {
		t.Errorf("collected %d instruments, want %d: %v", len(got), len(want), got)
	}
	for name, labels := range want {
		var set attribute.Set
		switch d := got[name].(type) {
		case metricdata.Sum[int64]:
			set = d.DataPoints[0].Attributes
		case metricdata.Histogram[float64]:
			set = d.DataPoints[0].Attributes
			if !slices.Equal(d.DataPoints[0].Bounds, DurationBucketsS) || len(DurationBucketsS) != 23 || d.DataPoints[0].Sum != 1.5 {
				t.Errorf("%s bounds = %v sum = %v", name, d.DataPoints[0].Bounds, d.DataPoints[0].Sum)
			}
		default:
			t.Errorf("%s not collected (%T)", name, got[name])
			continue
		}
		if set.Len() != len(labels) {
			t.Errorf("%s labels = %v, want %v", name, set.ToSlice(), labels)
		}
		for _, kv := range set.ToSlice() {
			if !allowed[string(kv.Key)] || labels[string(kv.Key)] != kv.Value.AsString() {
				t.Errorf("%s label %s=%s, want %v", name, kv.Key, kv.Value.AsString(), labels)
			}
		}
	}
	if h := got["ingest.source.poll.duration"].(metricdata.Histogram[float64]); !slices.Contains(h.DataPoints[0].Bounds, 0.5) || slices.Max(h.DataPoints[0].Bounds) != 1800 {
		t.Errorf("duration bounds %v are not in seconds", h.DataPoints[0].Bounds)
	}
	if len(Loops) != 2 || LoopMCPClient != "mcp_client" || LoopWebhookHandoff != "webhook_handoff" {
		t.Errorf("Loops = %v", Loops)
	}
}

func TestRecordTemplateInstantiateOutcomes(t *testing.T) {
	for code, want := range map[codes.Code]string{
		codes.OK: "ok", codes.Unavailable: "unavailable", codes.NotFound: "not_found", codes.InvalidArgument: "invalid_argument",
		codes.AlreadyExists: "already_exists", codes.FailedPrecondition: "failed_precondition", codes.Internal: "other",
	} {
		restoreMeterProvider(t)
		reader := newReaderProvider(t)
		RecordTemplateInstantiate(context.Background(), code)
		sum := collect(t, reader)["template.instantiate"].(metricdata.Sum[int64])
		if v, _ := sum.DataPoints[0].Attributes.Value(KeyOutcome); v.AsString() != want {
			t.Errorf("%v -> %q, want %q", code, v.AsString(), want)
		}
	}
}

// The log bridge has no level gate: without the floor a DEBUG record would be exported.
func TestInfoFloorDropsDebugOnly(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(InfoFloor(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))).With("a", 1).WithGroup("g")
	log.Debug("hidden")
	log.Info("shown")
	if out := buf.String(); strings.Contains(out, "hidden") || !strings.Contains(out, "shown") {
		t.Errorf("output = %s", out)
	}
}
