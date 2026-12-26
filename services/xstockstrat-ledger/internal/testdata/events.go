// Package testdata holds the ledger's canonical event-row fixtures (Constitution C-13).
package testdata

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/xstockstrat/ledger/internal/event"
)

// TrimmedRecordedAt is the stub's recorded_at as the trigger prints it, microseconds included.
const TrimmedRecordedAt = "2026-10-21T12:00:00.123456+00:00"

// LargePayload is 8000 bytes of JSON: over the NOTIFY trigger's 7000-character trim threshold.
var LargePayload = json.RawMessage(`{"blob":"` + strings.Repeat("x", 8000-len(`{"blob":""}`)) + `"}`)

func MakeEventRow(overrides ...func(*event.Row)) event.Row {
	at := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	row := event.Row{
		EventID:       "evt-1",
		EventType:     "order.filled",
		SourceService: "xstockstrat-trading",
		StreamKey:     "order:1",
		Payload:       json.RawMessage(`{}`),
		Metadata:      json.RawMessage(`{}`),
		OccurredAt:    at,
		RecordedAt:    at,
		Sequence:      1,
	}
	for _, override := range overrides {
		override(&row)
	}
	return row
}

// TrimmedStub is the NOTIFY body the trigger sends for an over-threshold row: its five keys, no payload.
func TrimmedStub(row event.Row) string {
	body, err := json.Marshal(struct {
		EventID    string `json:"event_id"`
		EventType  string `json:"event_type"`
		StreamKey  string `json:"stream_key"`
		Sequence   int64  `json:"sequence"`
		RecordedAt string `json:"recorded_at"`
	}{row.EventID, row.EventType, row.StreamKey, row.Sequence, TrimmedRecordedAt})
	if err != nil {
		panic(err)
	}
	return string(body)
}
