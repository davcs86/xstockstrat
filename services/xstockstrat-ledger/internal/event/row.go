// Package event holds the ledger's pure row, timestamp, token and JSON conversions.
package event

import (
	"encoding/json"
	"fmt"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
)

// Row is one ledger.events row, fields in Columns order. A nil Payload is a trimmed NOTIFY stub.
type Row struct {
	EventID       string
	EventType     string
	SourceService string
	CorrelationID *string
	StreamKey     string
	Payload       json.RawMessage
	Metadata      json.RawMessage
	OccurredAt    time.Time
	RecordedAt    time.Time
	Sequence      int64
	UserID        *string
}

// Columns is the SELECT list every read of ledger.events names; never SELECT *.
const Columns = "event_id, event_type, source_service, correlation_id, stream_key, payload, metadata, occurred_at, recorded_at, sequence, user_id"

func ToProto(r Row) (*ledgerv1.LedgerEvent, error) {
	payload := &structpb.Struct{}
	if err := protojson.Unmarshal(r.Payload, payload); err != nil {
		return nil, fmt.Errorf("event %s: payload: %w", r.EventID, err)
	}
	var metadata map[string]string
	if len(r.Metadata) > 0 {
		if err := json.Unmarshal(r.Metadata, &metadata); err != nil {
			return nil, fmt.Errorf("event %s: metadata: %w", r.EventID, err)
		}
	}
	ev := &ledgerv1.LedgerEvent{
		EventId:       r.EventID,
		EventType:     r.EventType,
		SourceService: r.SourceService,
		StreamKey:     r.StreamKey,
		Payload:       payload,
		Metadata:      metadata,
		OccurredAt:    timestamppb.New(Millis(r.OccurredAt)),
		RecordedAt:    timestamppb.New(Millis(r.RecordedAt)),
		Sequence:      r.Sequence,
	}
	if r.CorrelationID != nil {
		ev.CorrelationId = *r.CorrelationID
	}
	if r.UserID != nil {
		ev.UserId = *r.UserID
	}
	return ev, nil
}
