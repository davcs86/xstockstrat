package event

import (
	"math"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// The largest |milliseconds| a JavaScript Date holds; beyond it Node read an Invalid Date.
const maxDateMillis = 8.64e15

func Millis(t time.Time) time.Time { return t.Truncate(time.Millisecond).UTC() }

// FromProto must stay Node's float sum truncated toward zero, not AsTime().Truncate: the two differ
// within ~122 ns below a millisecond boundary and before 1970.
func FromProto(ts *timestamppb.Timestamp) (t time.Time, ok bool) {
	if ts == nil {
		return time.Time{}, false
	}
	// The float64 conversion keeps the product from being fused into the sum.
	ms := float64(float64(ts.GetSeconds())*1000) + float64(ts.GetNanos())/1e6
	if math.Abs(ms) > maxDateMillis {
		return time.Time{}, false
	}
	return time.UnixMilli(int64(ms)).UTC(), true
}

func ValidTime(ts *timestamppb.Timestamp, fallback time.Time) time.Time {
	if t, ok := FromProto(ts); ok {
		return t
	}
	return Millis(fallback)
}
