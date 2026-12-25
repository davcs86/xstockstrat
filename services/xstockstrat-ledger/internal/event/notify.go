package event

import (
	"encoding/json"
	"fmt"
	"time"
)

type notification struct {
	EventID       string          `json:"event_id"`
	EventType     string          `json:"event_type"`
	SourceService string          `json:"source_service"`
	CorrelationID *string         `json:"correlation_id"`
	StreamKey     string          `json:"stream_key"`
	Payload       json.RawMessage `json:"payload"`
	Metadata      json.RawMessage `json:"metadata"`
	OccurredAt    string          `json:"occurred_at"`
	RecordedAt    string          `json:"recorded_at"`
	Sequence      int64           `json:"sequence"`
	UserID        *string         `json:"user_id"`
}

// DecodeNotification decodes a NOTIFY body. trimmed means it has no payload key; recordedAtText is
// recorded_at exactly as sent, which the resolve read binds as $2::timestamptz.
func DecodeNotification(payload string) (row Row, trimmed bool, recordedAtText string, err error) {
	var n notification
	if err := json.Unmarshal([]byte(payload), &n); err != nil {
		return Row{}, false, "", fmt.Errorf("decode notification: %w", err)
	}
	row = Row{
		EventID:       n.EventID,
		EventType:     n.EventType,
		SourceService: n.SourceService,
		CorrelationID: n.CorrelationID,
		StreamKey:     n.StreamKey,
		Payload:       n.Payload,
		Metadata:      n.Metadata,
		Sequence:      n.Sequence,
		UserID:        n.UserID,
	}
	for _, field := range []struct {
		text string
		into *time.Time
	}{{n.OccurredAt, &row.OccurredAt}, {n.RecordedAt, &row.RecordedAt}} {
		if field.text == "" {
			continue
		}
		if *field.into, err = time.Parse(time.RFC3339Nano, field.text); err != nil {
			return Row{}, false, "", fmt.Errorf("decode notification: %w", err)
		}
	}
	return row, n.Payload == nil, n.RecordedAt, nil
}
