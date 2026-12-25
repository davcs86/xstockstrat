package event_test

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/testdata"
)

func ptr(s string) *string { return &s }

func TestColumns_AreTheElevenTableColumnsInOrder(t *testing.T) {
	want := []string{
		"event_id", "event_type", "source_service", "correlation_id", "stream_key",
		"payload", "metadata", "occurred_at", "recorded_at", "sequence", "user_id",
	}
	if got := strings.Split(event.Columns, ", "); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Columns = %q, want %q", got, want)
	}
}

// Each wire is the LedgerEvent the Node service's rowToEvent and codec produce for the same fixture row.
func TestToProto_MatchesNodeRowToEvent(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  event.Row
		wire string
	}{
		{
			"defaults",
			testdata.MakeEventRow(),
			"0a056576742d31120c6f726465722e66696c6c65641a137873746f636b73747261742d74726164696e672a06088081c8ac063206088081c8ac063a00480152076f726465723a31",
		},
		{
			"every field",
			testdata.MakeEventRow(func(r *event.Row) {
				r.EventID = "evt-x"
				r.CorrelationID = ptr("c-1")
				r.UserID = ptr("u_7")
				r.Sequence = 42
				r.Payload = json.RawMessage(`{"qty": 2, "nested": {"a": [1, null]}}`)
				r.Metadata = json.RawMessage(`{"k": "v"}`)
				r.OccurredAt = time.Date(2024, 1, 1, 0, 0, 0, 123_000_000, time.UTC)
				r.RecordedAt = time.Date(2024, 1, 1, 0, 0, 1, 456_000_000, time.UTC)
			}),
			"0a056576742d78120c6f726465722e66696c6c65641a137873746f636b73747261742d74726164696e672203632d312a0b088081c8ac0610c0a9d33a320c088181c8ac06108084b8d9013a380a100a0371747912091100000000000000400a240a066e6573746564121a2a180a160a01611211320f0a0911000000000000f03f0a02080042060a016b120176482a52076f726465723a315a03755f37",
		},
		{
			"null metadata and user_id",
			testdata.MakeEventRow(func(r *event.Row) { r.Metadata = nil }),
			"0a056576742d31120c6f726465722e66696c6c65641a137873746f636b73747261742d74726164696e672a06088081c8ac063206088081c8ac063a00480152076f726465723a31",
		},
	} {
		raw, err := hex.DecodeString(tc.wire)
		if err != nil {
			t.Fatalf("%s: vector is not hex: %v", tc.name, err)
		}
		want := &ledgerv1.LedgerEvent{}
		if err := proto.Unmarshal(raw, want); err != nil {
			t.Fatalf("%s: vector does not decode: %v", tc.name, err)
		}
		got, err := event.ToProto(tc.row)
		if err != nil {
			t.Fatalf("%s: ToProto: %v", tc.name, err)
		}
		if !proto.Equal(got, want) {
			t.Errorf("%s:\n got %v\nwant %v", tc.name, got, want)
		}
	}
}

func TestToProto_Defaults(t *testing.T) {
	got, err := event.ToProto(testdata.MakeEventRow(func(r *event.Row) { r.Metadata = json.RawMessage(`null`) }))
	if err != nil {
		t.Fatalf("ToProto: %v", err)
	}
	if got.GetCorrelationId() != "" || got.GetUserId() != "" || len(got.GetMetadata()) != 0 {
		t.Errorf("correlation_id %q, user_id %q, metadata %v: want empty", got.GetCorrelationId(), got.GetUserId(), got.GetMetadata())
	}
	if got.GetPayload() == nil || len(got.GetPayload().GetFields()) != 0 {
		t.Errorf("payload = %v, want an empty struct", got.GetPayload())
	}

	got, err = event.ToProto(testdata.MakeEventRow(func(r *event.Row) { r.UserID = ptr("u_7") }))
	if err != nil {
		t.Fatalf("ToProto: %v", err)
	}
	if got.GetUserId() != "u_7" {
		t.Errorf("user_id = %q, want u_7", got.GetUserId())
	}
}

func TestToProto_TimestampsAreMilliseconds(t *testing.T) {
	got, err := event.ToProto(testdata.MakeEventRow(func(r *event.Row) {
		r.OccurredAt = time.Date(2026, 10, 21, 12, 0, 0, 123_456_789, time.UTC)
		r.RecordedAt = time.Date(2026, 10, 21, 7, 0, 0, 999_999_999, time.FixedZone("CDT", -5*3600))
	}))
	if err != nil {
		t.Fatalf("ToProto: %v", err)
	}
	if s, n := got.GetOccurredAt().GetSeconds(), got.GetOccurredAt().GetNanos(); s != 1792584000 || n != 123_000_000 {
		t.Errorf("occurred_at = {%d s, %d ns}, want {1792584000 s, 123000000 ns}", s, n)
	}
	if s, n := got.GetRecordedAt().GetSeconds(), got.GetRecordedAt().GetNanos(); s != 1792584000 || n != 999_000_000 {
		t.Errorf("recorded_at = {%d s, %d ns}, want {1792584000 s, 999000000 ns}", s, n)
	}
}

func TestToProto_KeepsASequenceAbove2To53Exact(t *testing.T) {
	const seq = int64(1)<<53 + 1
	got, err := event.ToProto(testdata.MakeEventRow(func(r *event.Row) { r.Sequence = seq }))
	if err != nil {
		t.Fatalf("ToProto: %v", err)
	}
	if got.GetSequence() != seq {
		t.Errorf("sequence = %d, want %d", got.GetSequence(), seq)
	}
}

func TestToProto_ConvertsANestedPayload(t *testing.T) {
	want, err := structpb.NewStruct(map[string]any{"s": "x", "n": 1.5, "b": true, "z": nil, "l": []any{1, "two", map[string]any{"k": false}}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := event.ToProto(testdata.MakeEventRow(func(r *event.Row) {
		r.Payload = json.RawMessage(`{"s": "x", "n": 1.5, "b": true, "z": null, "l": [1, "two", {"k": false}]}`)
	}))
	if err != nil {
		t.Fatalf("ToProto: %v", err)
	}
	if !proto.Equal(got.GetPayload(), want) {
		t.Errorf("payload = %v, want %v", got.GetPayload(), want)
	}
}

func TestToProto_ReturnsAConversionError(t *testing.T) {
	for name, override := range map[string]func(*event.Row){
		"truncated payload":         func(r *event.Row) { r.Payload = json.RawMessage(`{"a":`) },
		"payload is not an object":  func(r *event.Row) { r.Payload = json.RawMessage(`[1]`) },
		"trimmed stub (no payload)": func(r *event.Row) { r.Payload = nil },
		"metadata value not a string": func(r *event.Row) {
			r.Metadata = json.RawMessage(`{"k": 1}`)
		},
	} {
		if got, err := event.ToProto(testdata.MakeEventRow(override)); err == nil {
			t.Errorf("%s: ToProto = %v, want an error", name, got)
		}
	}
}
