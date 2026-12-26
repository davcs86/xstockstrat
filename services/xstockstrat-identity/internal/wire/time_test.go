package wire

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/xstockstrat/identity/internal/testdata"
)

type wireVector struct {
	Kind, Name  string
	Text        string
	Ms          int64
	Seconds     float64
	OK          bool
	OutSeconds  int64   `json:"out_seconds"`
	OutNanos    int32   `json:"out_nanos"`
	RequestHex  string  `json:"request_hex"`
	JSON        string  `json:"json"`
	Stored      *string `json:"stored"`
	ResponseHex string  `json:"response_hex"`
}

func eachVector(t *testing.T, kind string, check func(*testing.T, wireVector)) {
	t.Helper()
	n := 0
	for _, v := range testdata.Load[wireVector](t, "wire") {
		if v.Kind == kind {
			n++
			t.Run(v.Name, func(t *testing.T) { check(t, v) })
		}
	}
	if n == 0 {
		t.Fatalf("no vector of kind %q", kind)
	}
}

func TestMillis_MatchesTheRecordedDatabaseTimes(t *testing.T) {
	eachVector(t, "pg", func(t *testing.T, v wireVector) {
		at, err := time.Parse("2006-01-02 15:04:05.999999-07", v.Text)
		if err != nil {
			t.Fatal(err)
		}
		if got := Millis(at); got.UnixMilli() != v.Ms || got.Nanosecond()%1e6 != 0 {
			t.Errorf("Millis(%s) = %v, want %d ms", v.Text, got, v.Ms)
		}
	})
}

func TestSecondsToTimestamp_MatchesTheRecordedDates(t *testing.T) {
	eachVector(t, "seconds", func(t *testing.T, v wireVector) {
		ts, err := SecondsToTimestamp(v.Seconds)
		if !v.OK {
			if !errors.Is(err, ErrSerialize) {
				t.Fatalf("= %v, %v, want ErrSerialize", ts, err)
			}
			return
		}
		if err != nil || ts.Seconds != v.OutSeconds || ts.Nanos != v.OutNanos {
			t.Errorf("= %v, %v, want %d s %d ns", ts, err, v.OutSeconds, v.OutNanos)
		}
	})
	if _, err := SecondsToTimestamp(math.NaN()); err == nil || err.Error() != "Error serializing response" {
		t.Errorf("NaN: %v", err)
	}
}
