package wire

import (
	"errors"
	"math"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// The largest |milliseconds| a JavaScript Date holds.
const maxDateMillis = 8.64e15

// ErrSerialize carries the status text callers have always received for an unrepresentable time.
var ErrSerialize = errors.New("Error serializing response") //nolint:staticcheck // ST1005: the text is the reply

// Millis is the precision of every timestamp the service compares or replies with.
func Millis(t time.Time) time.Time { return t.Truncate(time.Millisecond).UTC() }

// Timestamp splits the milliseconds toward zero, so an instant before 1970 has negative nanos.
func Timestamp(t time.Time) *timestamppb.Timestamp {
	ms := t.UnixMilli()
	return &timestamppb.Timestamp{Seconds: ms / 1000, Nanos: int32(ms%1000) * 1_000_000}
}

func SecondsToTimestamp(seconds float64) (*timestamppb.Timestamp, error) {
	ms := seconds * 1000
	if math.IsNaN(ms) || math.Abs(ms) > maxDateMillis {
		return nil, ErrSerialize
	}
	return Timestamp(time.UnixMilli(int64(ms))), nil
}
