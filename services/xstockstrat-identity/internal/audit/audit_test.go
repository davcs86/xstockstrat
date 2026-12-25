package audit

import (
	"context"
	"reflect"
	"testing"

	"github.com/xstockstrat/identity/internal/testdata"
)

// AC-17: what the Node.js service logged and counted for every event.
func TestAppend_ReportsTheRecordedFailure(t *testing.T) {
	metrics, logs := testdata.CaptureMetrics(t), testdata.CaptureLogs(t)
	Append(context.Background(), "identity.user.created")

	wantLogs := []testdata.LogLine{{Level: "ERROR", Msg: "ledger audit append failed (best-effort)", Fields: map[string]any{
		"eventType": "identity.user.created",
		"error":     "13 INTERNAL: Request message serialization failure: Cannot convert undefined or null to object",
	}}}
	if got := logs.Lines(); !reflect.DeepEqual(got, wantLogs) {
		t.Errorf("logs = %v\nwant   %v", got, wantLogs)
	}
	wantMetrics := map[string]int64{"identity.audit.failures{event_type=identity.user.created}": 1, "identity.audit.append.duration": 1}
	if got := metrics.Totals(); !reflect.DeepEqual(got, wantMetrics) {
		t.Errorf("metrics = %v\nwant      %v", got, wantMetrics)
	}
}
