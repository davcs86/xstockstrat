package backfill

import (
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

// ServableTimeframe is the only bar interval the platform fetches.
const ServableTimeframe = "1d"

// 15m and 1h stay for historical rows; no other interval resolves.
var timeframeEnums = map[string]commonv1.Timeframe{
	"15m": commonv1.Timeframe_TIMEFRAME_15MIN, //nolint:staticcheck // historical rows
	"1h":  commonv1.Timeframe_TIMEFRAME_1HOUR, //nolint:staticcheck // historical rows
	"1d":  commonv1.Timeframe_TIMEFRAME_1DAY,
}

// rowTimeframe normalizes the legacy "1Day" spelling that stored rows may hold.
func rowTimeframe(stored string) string {
	if stored == "1Day" {
		return "1d"
	}
	return stored
}

// CanonicalTimeframe prefers the request's enum over its deprecated string; neither set means 1d.
func CanonicalTimeframe(req *ingestv1.TriggerBackfillRequest) string {
	for name, enum := range timeframeEnums {
		if req.GetTimeframeEnum() == enum {
			return name
		}
	}
	//nolint:staticcheck // the deprecated string is still accepted from older clients
	if tf := req.GetTimeframe(); tf != "" {
		return rowTimeframe(tf)
	}
	return ServableTimeframe
}

// UnservableTimeframeDetail is the INVALID_ARGUMENT text for any other interval.
func UnservableTimeframeDetail(timeframe string) string {
	return fmt.Sprintf("timeframe %s not supported; only '1d' is servable", pycompat.Repr(timeframe))
}

// Time converts a request timestamp, at microsecond precision. Seconds of 0 count as unset.
func Time(ts *timestamppb.Timestamp) (*time.Time, error) {
	if ts.GetSeconds() == 0 {
		return nil, nil
	}
	if err := ts.CheckValid(); err != nil {
		return nil, err
	}
	t := ts.AsTime().Truncate(time.Microsecond)
	return &t, nil
}

const denialPrefix = "self-serve backfill denied: "

const tokenRangeTooLong = "range_too_long"

// SelfServeDenial returns the detail for the first self-serve condition the request fails, or "" when
// a non-admin may run it. The token set, order and format are a wire contract read by the UI and the
// agent (tests/fixtures/self_serve_denial.json).
func SelfServeDenial(req *ingestv1.TriggerBackfillRequest, userID string, maxDays int) (string, error) {
	start, err := Time(req.GetRange().GetStart())
	if err != nil {
		return "", err
	}
	end, err := Time(req.GetRange().GetEnd())
	if err != nil {
		return "", err
	}
	rangeUnset := start == nil || end == nil || !start.Before(*end)
	kind := req.GetDataKind()
	for _, condition := range []struct {
		token  string
		failed bool
	}{
		{"multi_symbol", len(req.GetSymbols()) != 1},
		{"data_kind", kind != ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_UNSPECIFIED && kind != ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_BARS},
		{"fill_mode", req.GetFillMode() != ingestv1.FillMode_FILL_MODE_GAPS_ONLY},
		{"overwrite", req.GetOverwrite()},
		{"range_unset", rangeUnset},
		{tokenRangeTooLong, !rangeUnset && end.After(start.AddDate(0, 0, min(maxDays, maxWindowDays)))},
		{"callback_url", req.GetCallbackUrl() != ""},
		{"no_user", userID == "" || userID == "system"},
	} {
		if !condition.failed {
			continue
		}
		detail := denialPrefix + condition.token
		if condition.token == tokenRangeTooLong {
			detail += fmt.Sprintf(" (max %d days)", maxDays)
		}
		return detail, nil
	}
	return "", nil
}
