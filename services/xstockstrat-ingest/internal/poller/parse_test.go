package poller

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/testdata"
)

// dropCounts reads ingest.signal.dropped by reason.
func dropCounts(t *testing.T, reader *sdkmetric.ManualReader) map[string]int {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "ingest.signal.dropped" {
				continue
			}
			for _, dp := range m.Data.(metricdata.Sum[int64]).DataPoints {
				reason, _ := dp.Attributes.Value("reason")
				out[reason.AsString()] += int(dp.Value)
			}
		}
	}
	return out
}

func TestResultPipelineMatchesPython(t *testing.T) {
	var v struct {
		Now   struct{ Seconds, Nanos int64 }
		Cases []struct {
			Doc struct {
				Structured json.RawMessage
				Text       string
			}
			Result struct {
				SelectRaise  string `json:"select_raise"`
				ExtractRaise string `json:"extract_raise"`
				Text         string
				Selected     int
				Drops        []string
				Built        []struct {
					Signal json.RawMessage
					Raise  string
				}
			}
		}
	}
	testdata.Vectors(t, "mcpresult", &v)
	now := time.Unix(v.Now.Seconds, v.Now.Nanos)
	ctx := context.Background()
	for i, c := range v.Cases {
		r := Result{Text: c.Doc.Text}
		if len(c.Doc.Structured) > 0 && string(c.Doc.Structured) != "null" {
			o, err := pycompat.DecodeJSON(string(c.Doc.Structured))
			if err != nil {
				t.Fatal(err)
			}
			r.Structured = o.(*pycompat.Object)
		}
		entries, err := r.items()
		if (err != nil) != (c.Result.SelectRaise != "") {
			t.Errorf("case %d: selection error %v, want raise %q", i, err, c.Result.SelectRaise)
		}
		if err != nil {
			if c.Result.SelectRaise == "ValueError" && err.Error() != c.Result.Text {
				t.Errorf("case %d: %q, want %q", i, err, c.Result.Text)
			}
			continue
		}
		reader := testdata.MeterReader(t)
		parsed, err := extract(ctx, entries, "s")
		if (err != nil) != (c.Result.ExtractRaise != "") {
			t.Errorf("case %d: extraction error %v, want raise %q", i, err, c.Result.ExtractRaise)
		}
		if err != nil {
			continue
		}
		if len(entries) != c.Result.Selected || len(parsed) != len(c.Result.Built) {
			t.Errorf("case %d: selected %d kept %d, want %d and %d", i, len(entries), len(parsed), c.Result.Selected, len(c.Result.Built))
			continue
		}
		drops := dropCounts(t, reader)
		for _, reason := range slices.Compact(slices.Sorted(slices.Values(c.Result.Drops))) {
			want := 0
			for _, d := range c.Result.Drops {
				if d == reason {
					want++
				}
			}
			if drops[reason] != want {
				t.Errorf("case %d: %d %s drops, want %d", i, drops[reason], reason, want)
			}
		}
		for j, want := range c.Result.Built {
			got, err := parsed[j].signal("slug-x", now)
			if (err != nil) != (want.Raise != "") {
				t.Errorf("case %d item %d: error %v, want raise %q", i, j, err, want.Raise)
			}
			if err == nil && want.Raise == "" {
				if diff := testdata.SameProto(t, got, want.Signal); diff != "" {
					t.Errorf("case %d item %d:\n%s", i, j, diff)
				}
			}
		}
	}
}

// Python tests the symbol first, so a list direction beside an empty symbol only drops the item.
func TestEmptySymbolIsCheckedBeforeTheDirection(t *testing.T) {
	o := pycompat.NewObject()
	o.Set("symbol", "")
	o.Set("direction", []any{"buy"})
	if got, err := extract(context.Background(), []any{o}, "s"); len(got) != 0 || err != nil {
		t.Errorf("extract = %v, %v", got, err)
	}
}

// @AC-53 @feature-294: a drop log names the source and at most 200 characters of the item.
func TestDropLogNamesTheSourceAndBoundsTheItem(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	o := pycompat.NewObject()
	o.Set("headline", strings.Repeat("é", 500))
	if _, err := extract(context.Background(), []any{o, pycompat.Int("5")}, "my-feed"); err != nil {
		t.Fatal(err)
	}
	const prefix = "mcp_client: skipping item with bad symbol/direction (source my-feed): "
	msg := logs.Records()[0].Message
	if !strings.HasPrefix(msg, prefix+"{'headline': 'é") || len([]rune(strings.TrimPrefix(msg, prefix))) != logItemChars {
		t.Errorf("log = %q", msg)
	}
	if got := logs.Records()[1].Message; got != "mcp_client: skipping non-object result item (source my-feed)" {
		t.Errorf("log = %q", got)
	}
}

// Python's float() raises on such an integer, outside the per-item checks; a too-large float is only inf.
func TestAConvictionBeyondFloatFailsThePoll(t *testing.T) {
	const good = `{"symbol":"A","direction":"buy","conviction":0.5}`
	for conviction, fails := range map[string]bool{"1" + strings.Repeat("0", 400): true, "-1" + strings.Repeat("0", 400): true, "1" + strings.Repeat("0", 300): false, "1e400": false} {
		doc, err := pycompat.DecodeJSON(`[` + good + `,{"symbol":"B","direction":"buy","conviction":` + conviction + `}]`)
		if err != nil {
			t.Fatal(err)
		}
		items, err := extract(context.Background(), doc.([]any), "s")
		if (err != nil) != fails || !fails && len(items) != 1 {
			t.Errorf("conviction %.6s: %d items, %v", conviction, len(items), err)
		}
	}
}

func TestSignalListSelection(t *testing.T) {
	for _, c := range []struct {
		doc     string
		symbols []string
	}{
		{`{"other":[{"symbol":"B"}],"signals":[{"symbol":"A"}]}`, []string{"A"}},
		{`{"symbol":"A","direction":"buy","conviction":0.5,"tags":["x","y"]}`, []string{"A"}},
	} {
		doc, err := pycompat.DecodeJSON(c.doc)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := Result{Structured: doc.(*pycompat.Object)}.items()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range entries {
			got = append(got, e.(*pycompat.Object).Get("symbol").(string))
		}
		if !slices.Equal(got, c.symbols) {
			t.Errorf("%s: selected %v, want %v", c.doc, got, c.symbols)
		}
		if o := entries[0].(*pycompat.Object); o.Has("tags") && pycompat.EncodeJSON(o.Get("tags")) != `["x", "y"]` {
			t.Errorf("tags = %s", pycompat.EncodeJSON(o.Get("tags")))
		}
	}
}
