package event_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/xstockstrat/ledger/internal/event"
)

func TestMillis_DropsEverythingBelowTheMillisecond(t *testing.T) {
	in := time.Date(2026, 12, 23, 9, 46, 40, 123_456_789, time.FixedZone("EST", -5*3600))
	got := event.Millis(in)
	if want := time.Date(2026, 12, 23, 14, 46, 40, 123_000_000, time.UTC); !got.Equal(want) || got.Nanosecond() != 123_000_000 {
		t.Errorf("Millis = %s, want %s", got.Format(time.RFC3339Nano), want.Format(time.RFC3339Nano))
	}
	if got.Location() != time.UTC {
		t.Errorf("Millis location = %s, want UTC", got.Location())
	}
	if got := event.Millis(time.Unix(0, -500_000)).UnixNano(); got != -1_000_000 {
		t.Errorf("Millis(-0.5 ms) = %d ns, want -1000000", got)
	}
}

// Each want is the getTime() of the Date the Node service's request decoder builds from {seconds, nanos}.
var fromProtoVectors = []struct {
	seconds int64
	nanos   int32
	wantMs  int64
	wantOK  bool
}{
	{1798000000, 123400000, 1798000000123, true},
	{1798000000, 123999900, 1798000000124, true},
	{-2, 500500000, -1499, true},
	{0, 0, 0, true},
	{1798000000, 123000000, 1798000000123, true},
	{1798000000, 999999999, 1798000001000, true},
	{1798000000, 123999999, 1798000000124, true},
	{1798000000, 123999800, 1798000000123, true},
	{8640000000000, 0, 8640000000000000, true},
	{8640000000000, 1, 8640000000000000, true},
	{8640000000000, 999999999, 0, false},
	{8640000000001, 0, 0, false},
	{-8640000000000, 0, -8640000000000000, true},
	{-8640000000001, 0, 0, false},
	{1, -1, 999, true},
	{-1, 0, -1000, true},
	{0, 999999, 0, true},
	{0, -999999, 0, true},
	{-1, 999999999, 0, true},
	{9007199254740991, 0, 0, false},
}

func TestFromProto_MatchesTheNodeDecoder(t *testing.T) {
	for _, v := range fromProtoVectors {
		got, ok := event.FromProto(&timestamppb.Timestamp{Seconds: v.seconds, Nanos: v.nanos})
		if ok != v.wantOK {
			t.Errorf("FromProto{%d s, %d ns} ok = %v, want %v", v.seconds, v.nanos, ok, v.wantOK)
			continue
		}
		if !ok {
			continue
		}
		if got.UnixMilli() != v.wantMs || got.Nanosecond()%1_000_000 != 0 || got.Location() != time.UTC {
			t.Errorf("FromProto{%d s, %d ns} = %s (%d ms), want %d ms in UTC with no sub-millisecond part",
				v.seconds, v.nanos, got.Format(time.RFC3339Nano), got.UnixMilli(), v.wantMs)
		}
	}
}

func TestFromProto_NilIsNotOK(t *testing.T) {
	if _, ok := event.FromProto(nil); ok {
		t.Error("FromProto(nil) ok = true, want false")
	}
}

func TestFromProto_MillisecondExactValueRoundTrips(t *testing.T) {
	want := time.UnixMilli(1798000000123).UTC()
	got, ok := event.FromProto(timestamppb.New(want))
	if !ok || !got.Equal(want) {
		t.Errorf("FromProto = (%s, %v), want (%s, true)", got.Format(time.RFC3339Nano), ok, want.Format(time.RFC3339Nano))
	}
}

func TestValidTime(t *testing.T) {
	fallback := time.Unix(1798000000, 123_456_789)
	wantFallback := time.UnixMilli(1798000000123).UTC()
	for name, ts := range map[string]*timestamppb.Timestamp{
		"nil":          nil,
		"out of range": {Seconds: 8640000000001},
	} {
		if got := event.ValidTime(ts, fallback); !got.Equal(wantFallback) || got.Location() != time.UTC {
			t.Errorf("ValidTime(%s) = %s, want the fallback truncated to %s", name, got.Format(time.RFC3339Nano), wantFallback.Format(time.RFC3339Nano))
		}
	}
	got := event.ValidTime(&timestamppb.Timestamp{Seconds: 1798000000, Nanos: 123999900}, fallback)
	if got.UnixMilli() != 1798000000124 {
		t.Errorf("ValidTime(valid) = %d ms, want 1798000000124", got.UnixMilli())
	}
}
