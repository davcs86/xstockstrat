package testdata

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// MeterReader installs a readable MeterProvider for the test's duration.
func MeterReader(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()
	prev := otel.GetMeterProvider()
	reader := sdkmetric.NewManualReader()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	t.Cleanup(func() { otel.SetMeterProvider(prev) })
	return reader
}

// CounterValue sums a counter's points whose attribute key has this value.
func CounterValue(t *testing.T, reader *sdkmetric.ManualReader, name, key, value string) int {
	t.Helper()
	total := 0
	if sum, ok := collect(t, reader, name).(metricdata.Sum[int64]); ok {
		for _, dp := range sum.DataPoints {
			for _, kv := range dp.Attributes.ToSlice() {
				if string(kv.Key) == key && kv.Value.AsString() == value {
					total += int(dp.Value)
				}
			}
		}
	}
	return total
}

// HistogramCount returns how many values a histogram recorded.
func HistogramCount(t *testing.T, reader *sdkmetric.ManualReader, name string) int {
	t.Helper()
	total := 0
	if h, ok := collect(t, reader, name).(metricdata.Histogram[float64]); ok {
		for _, dp := range h.DataPoints {
			total += int(dp.Count)
		}
	}
	return total
}

func collect(t *testing.T, reader *sdkmetric.ManualReader, name string) metricdata.Aggregation {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == name {
				return m.Data
			}
		}
	}
	return nil
}
