package poller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/types/known/timestamppb"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/telemetry"
)

// logItemChars bounds the item excerpt in a drop log.
const logItemChars = 200

// item is one accepted result entry; only the direction and the conviction are typed yet.
type item struct {
	fields     *pycompat.Object
	direction  string
	conviction float64
}

// extract keeps the well-formed entries and drops the others with a log line and a counter.
func extract(ctx context.Context, entries []any, slug string) ([]item, error) {
	var out []item
	drop := func(reason, format string, args ...any) {
		slog.WarnContext(ctx, fmt.Sprintf(format, args...))
		telemetry.RecordSignalDropped(ctx, reason)
	}
	for _, entry := range entries {
		o, ok := entry.(*pycompat.Object)
		if !ok {
			drop("non_object", "mcp_client: skipping non-object result item (source %s)", slug)
			continue
		}
		symbolSet := pycompat.Truthy(o.Get("symbol"))
		if symbolSet && !hashable(o.Get("direction")) {
			return nil, errors.New("direction is a list or an object")
		}
		direction, _ := o.Get("direction").(string)
		if !symbolSet || !validDirection(direction) {
			drop("bad_symbol_direction", "mcp_client: skipping item with bad symbol/direction (source %s): %s", slug, excerpt(o))
			continue
		}
		conviction, isNumber := pycompat.Number(o.Get("conviction"))
		if _, isInt := o.Get("conviction").(pycompat.Int); isInt && math.IsInf(conviction, 0) {
			return nil, errors.New("conviction is an integer too large for a float")
		}
		if !isNumber || !(conviction >= 0 && conviction <= 1) { //nolint:staticcheck // QF1001 would admit NaN
			drop("bad_conviction", "mcp_client: skipping item with out-of-range conviction (source %s): %s", slug, excerpt(o))
			continue
		}
		out = append(out, item{fields: o, direction: direction, conviction: conviction})
	}
	return out, nil
}

func excerpt(o *pycompat.Object) string {
	return pycompat.Truncate(pycompat.ReprValue(o), logItemChars)
}

func validDirection(d string) bool {
	switch d {
	case "buy", "sell", "hold", "watchlist":
		return true
	}
	return false
}

func hashable(v any) bool {
	switch v.(type) {
	case []any, *pycompat.Object:
		return false
	}
	return true
}

// signal builds the message for one item. An error skips that item only.
func (it item) signal(slug string, now time.Time) (*ingestv1.ExternalSignal, error) {
	out := &ingestv1.ExternalSignal{
		Source:             slug,
		Direction:          it.direction,
		Conviction:         it.conviction,
		ConvictionProvided: true,
	}
	var err error
	if out.Symbol, err = text("symbol", it.fields.Get("symbol")); err != nil {
		return nil, err
	}
	for _, optional := range []struct {
		key string
		dst *string
	}{{"headline", &out.Headline}, {"raw_url", &out.RawUrl}} {
		if v := it.fields.Get(optional.key); pycompat.Truthy(v) {
			if *optional.dst, err = text(optional.key, v); err != nil {
				return nil, err
			}
		}
	}
	if out.Tags, err = tags(it.fields.Get("tags")); err != nil {
		return nil, err
	}
	if out.ValidFrom, err = timestamp(it.fields.Get("valid_from")); err != nil {
		return nil, err
	}
	if out.ValidFrom == nil {
		out.ValidFrom = timestamppb.New(now.Truncate(time.Microsecond))
	}
	if out.ValidUntil, err = timestamp(it.fields.Get("valid_until")); err != nil {
		return nil, err
	}
	return out, nil
}

func text(field string, v any) (string, error) {
	s, ok := v.(string)
	if !ok || !utf8.ValidString(s) {
		return "", fmt.Errorf("%s is not a text value", field)
	}
	return s, nil
}

// tags accepts whatever Python can iterate: a string gives its characters, an object its keys.
func tags(v any) ([]string, error) {
	if !pycompat.Truthy(v) {
		return nil, nil
	}
	var out []string
	switch v := v.(type) {
	case []any:
		for _, t := range v {
			s, err := text("tags", t)
			if err != nil {
				return nil, err
			}
			out = append(out, s)
		}
		return out, nil
	case string:
		if _, err := text("tags", v); err != nil {
			return nil, err
		}
		for _, r := range v {
			out = append(out, string(r))
		}
		return out, nil
	case *pycompat.Object:
		return v.Keys(), nil
	}
	return nil, errors.New("tags is not a list")
}

// timestamp returns nil for anything that is not a parseable text value.
func timestamp(v any) (*timestamppb.Timestamp, error) {
	s, _ := v.(string)
	t, ok, err := pycompat.ParseTimestamp(s)
	if err != nil || !ok {
		return nil, err
	}
	return timestamppb.New(t), nil
}
