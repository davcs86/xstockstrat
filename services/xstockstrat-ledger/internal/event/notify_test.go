package event_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/testdata"
)

// The text PostgreSQL's row_to_json prints for a ledger.events row (session TimeZone UTC).
const fullNotification = `{"event_id":"0b9c6f1e-2d3a-4b5c-8d7e-1f2a3b4c5d6e","event_type":"order.filled","source_service":"xstockstrat-trading","correlation_id":null,"stream_key":"order:1","payload":{"qty": 2, "nested": {"a": [1, null]}},"metadata":{"k": "v"},"occurred_at":"2024-01-01T00:00:00+00:00","recorded_at":"2024-01-01T00:00:00.123+00:00","sequence":9007199254740993,"user_id":"u_7"}`

func TestDecodeNotification_FullRow(t *testing.T) {
	row, trimmed, recordedAtText, err := event.DecodeNotification(fullNotification)
	if err != nil {
		t.Fatalf("DecodeNotification: %v", err)
	}
	if trimmed {
		t.Error("trimmed = true for a row that carries its payload")
	}
	if recordedAtText != "2024-01-01T00:00:00.123+00:00" {
		t.Errorf("recordedAtText = %q", recordedAtText)
	}
	if row.EventID != "0b9c6f1e-2d3a-4b5c-8d7e-1f2a3b4c5d6e" || row.EventType != "order.filled" ||
		row.SourceService != "xstockstrat-trading" || row.StreamKey != "order:1" {
		t.Errorf("row = %+v", row)
	}
	if row.CorrelationID != nil {
		t.Errorf("correlation_id = %q, want nil", *row.CorrelationID)
	}
	if row.UserID == nil || *row.UserID != "u_7" {
		t.Errorf("user_id = %v, want u_7", row.UserID)
	}
	if row.Sequence != 9007199254740993 {
		t.Errorf("sequence = %d, want 9007199254740993 (above 2^53, exact)", row.Sequence)
	}
	if string(row.Payload) != `{"qty": 2, "nested": {"a": [1, null]}}` || string(row.Metadata) != `{"k": "v"}` {
		t.Errorf("payload %s, metadata %s: want the raw JSON unchanged", row.Payload, row.Metadata)
	}
	if want := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC); !row.OccurredAt.Equal(want) {
		t.Errorf("occurred_at = %s, want %s", row.OccurredAt, want)
	}
	if want := time.Date(2024, 1, 1, 0, 0, 0, 123_000_000, time.UTC); !row.RecordedAt.Equal(want) {
		t.Errorf("recorded_at = %s, want %s", row.RecordedAt, want)
	}

	ev, err := event.ToProto(row)
	if err != nil {
		t.Fatalf("ToProto of a decoded row: %v", err)
	}
	if ev.GetSequence() != 9007199254740993 || ev.GetPayload().GetFields()["qty"].GetNumberValue() != 2 || ev.GetMetadata()["k"] != "v" {
		t.Errorf("event = %v", ev)
	}
}

func TestDecodeNotification_TrimmedStub(t *testing.T) {
	const seq = int64(1)<<53 + 1
	source := testdata.MakeEventRow(func(r *event.Row) {
		r.Payload = testdata.LargePayload
		r.Sequence = seq
	})
	row, trimmed, recordedAtText, err := event.DecodeNotification(testdata.TrimmedStub(source))
	if err != nil {
		t.Fatalf("DecodeNotification: %v", err)
	}
	if !trimmed {
		t.Error("trimmed = false for a stub without a payload key")
	}
	if recordedAtText != testdata.TrimmedRecordedAt {
		t.Errorf("recordedAtText = %q, want %q verbatim", recordedAtText, testdata.TrimmedRecordedAt)
	}
	if row.EventID != source.EventID || row.EventType != source.EventType || row.StreamKey != source.StreamKey || row.Sequence != seq {
		t.Errorf("row = %+v", row)
	}
	if row.Payload != nil {
		t.Errorf("payload = %s, want none", row.Payload)
	}
	if want := time.Date(2026, 10, 21, 12, 0, 0, 123_456_000, time.UTC); !row.RecordedAt.Equal(want) {
		t.Errorf("recorded_at = %s, want %s", row.RecordedAt.Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
}

func TestDecodeNotification_NullPayloadIsNotTrimmed(t *testing.T) {
	_, trimmed, _, err := event.DecodeNotification(`{"event_id":"e","payload":null,"sequence":1,"recorded_at":"2024-01-01T00:00:00+00:00"}`)
	if err != nil || trimmed {
		t.Errorf("trimmed = %v, err = %v: want a present payload key to count as a full row", trimmed, err)
	}
}

func TestDecodeNotification_Errors(t *testing.T) {
	for name, payload := range map[string]string{
		"empty":                  "",
		"malformed JSON":         `{"event_id":"e"`,
		"not an object":          `["e"]`,
		"fractional sequence":    `{"event_id":"e","sequence":1.5}`,
		"sequence beyond int64":  `{"event_id":"e","sequence":9223372036854775808}`,
		"unparsable recorded_at": `{"event_id":"e","sequence":1,"recorded_at":"infinity"}`,
	} {
		if _, _, _, err := event.DecodeNotification(payload); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestLargePayloadFixtureIsOverTheTrimThreshold(t *testing.T) {
	if len(testdata.LargePayload) != 8000 || !json.Valid(testdata.LargePayload) {
		t.Errorf("LargePayload is %d bytes (valid JSON: %v), want 8000", len(testdata.LargePayload), json.Valid(testdata.LargePayload))
	}
}
