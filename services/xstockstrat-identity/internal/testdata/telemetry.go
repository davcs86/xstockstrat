package testdata

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// Metrics reads what the code under test records. It replaces the process-global MeterProvider: a
// test that uses it must not run in parallel.
type Metrics struct {
	t      *testing.T
	reader *sdkmetric.ManualReader
}

func CaptureMetrics(t *testing.T) Metrics {
	t.Helper()
	previous := otel.GetMeterProvider()
	m := Metrics{t: t, reader: sdkmetric.NewManualReader()}
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(m.reader)))
	t.Cleanup(func() { otel.SetMeterProvider(previous) })
	return m
}

// Totals maps "name" or "name{key=value}" to a counter's sum or a histogram's count.
func (m Metrics) Totals() map[string]int64 {
	m.t.Helper()
	var rm metricdata.ResourceMetrics
	if err := m.reader.Collect(context.Background(), &rm); err != nil {
		m.t.Fatal(err)
	}
	totals := map[string]int64{}
	for _, scope := range rm.ScopeMetrics {
		for _, metric := range scope.Metrics {
			switch data := metric.Data.(type) {
			case metricdata.Sum[int64]:
				for _, dp := range data.DataPoints {
					name := metric.Name
					for _, kv := range dp.Attributes.ToSlice() {
						name += "{" + string(kv.Key) + "=" + kv.Value.Emit() + "}"
					}
					totals[name] += dp.Value
				}
			case metricdata.Histogram[float64]:
				for _, dp := range data.DataPoints {
					totals[metric.Name] += int64(dp.Count)
				}
			}
		}
	}
	return totals
}

// LogLine is one record without its time.
type LogLine struct {
	Level  string
	Msg    string
	Fields map[string]any
}

// Logs captures slog's default logger; a test that uses it must not run in parallel.
type Logs struct {
	t   *testing.T
	mu  sync.Mutex
	buf bytes.Buffer
}

func CaptureLogs(t *testing.T) *Logs {
	t.Helper()
	l := &Logs{t: t}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(l, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return l
}

func (l *Logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *Logs) Lines() []LogLine {
	l.t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	var lines []LogLine
	for raw := range bytes.Lines(l.buf.Bytes()) {
		fields := map[string]any{}
		if err := json.Unmarshal(raw, &fields); err != nil {
			l.t.Fatalf("log line %q: %v", raw, err)
		}
		line := LogLine{Level: fields["level"].(string), Msg: fields["msg"].(string), Fields: fields}
		delete(fields, "level")
		delete(fields, "msg")
		delete(fields, "time")
		lines = append(lines, line)
	}
	return lines
}
