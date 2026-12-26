package poller

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/grpc/codes"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/sources"
	"github.com/xstockstrat/ingest/internal/testdata"
)

const itemJSON = `{"symbol":"AAPL","direction":"buy","conviction":0.5}`

type fakes struct {
	*testdata.Calls
	rows     []sources.Row
	secrets  map[string]string
	interval atomic.Int64
	reply    string // the tool's text content
	signals  []*ingestv1.ExternalSignal
	traces   []string
	dup      bool
}

func (f *fakes) ActiveSources(ctx context.Context) ([]sources.Row, error) {
	return f.rows, f.Do(ctx, "sources")
}
func (f *fakes) MarkSourceError(ctx context.Context, owner, slug, reason string) error {
	return f.Do(ctx, "error %s/%s %s", owner, slug, reason)
}
func (f *fakes) MCPPollInterval() time.Duration   { return time.Duration(f.interval.Load()) }
func (f *fakes) MCPRequestTimeout() time.Duration { return 7 * time.Second }
func (f *fakes) ResolveSecret(ctx context.Context, key, userID string, timeout time.Duration) (string, bool, error) {
	v, found := f.secrets[userID+"/"+key]
	if !found {
		v = "must be ignored"
	}
	return v, found, f.Do(ctx, "secret %s/%s %v", userID, key, timeout)
}
func (f *fakes) Fetch(ctx context.Context, endpoint, tool string, arguments *pycompat.Object, bearer string, timeout time.Duration) (Result, error) {
	return Result{Text: f.reply}, f.Do(ctx, "fetch %s %s %s %s %v", endpoint, tool, pycompat.EncodeJSON(arguments), bearer, timeout)
}
func (f *fakes) Ingest(ctx context.Context, sig *ingestv1.ExternalSignal, owner, traceID string) (int64, bool, error) {
	f.signals, f.traces = append(f.signals, sig), append(f.traces, traceID)
	return 1, f.dup, f.Do(ctx, "ingest %s/%s %s", owner, sig.GetSource(), sig.GetSymbol())
}

func source(owner, slug string) sources.Row {
	return sources.Row{UserID: owner, Slug: slug, SourceType: "mcp_client", CredentialsRef: new("ingest.mcp_credential.k"), ConfigJSON: new(`{"mcp_endpoint":"https://mcp.example.com/x","mcp_tool":"scan","mcp_arguments":{"n":1}}`)}
}

func newLoop(rows ...sources.Row) (*Loop, *fakes) {
	f := &fakes{Calls: &testdata.Calls{}, rows: rows, reply: "[" + itemJSON + "]", secrets: map[string]string{}}
	f.interval.Store(int64(time.Minute))
	for _, r := range rows {
		f.secrets[r.UserID+"/mcp_credential.k"] = "tok-" + r.UserID
	}
	return &Loop{Store: f, Settings: f, Fetcher: f, Ingester: f}, f
}

func cycle(t *testing.T, l *Loop) {
	t.Helper()
	if err := l.RunCycle(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func ticks(logs *testdata.Logs) int { return logs.Count(slog.LevelInfo, "loop tick ok") }

func tickAttr(logs *testdata.Logs, key string) (value string) {
	for _, r := range logs.Records() {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == key {
				value = a.Value.String()
			}
			return true
		})
	}
	return value
}

func TestCycleIngestsAsTheSourceOwner(t *testing.T) {
	logs, reader := testdata.CaptureLogs(t), testdata.MeterReader(t)
	other := source("u1", "web")
	other.SourceType = "website"
	l, f := newLoop(source("u1", "scan"), other, source("u2", "scan"))
	f.reply = "[" + itemJSON + "," + itemJSON + "]"
	cycle(t, l)
	const call = `https://mcp.example.com/x scan {"n":1}`
	testdata.Same(t, normalize(f.All()), []string{
		"sources",
		"secret u1/mcp_credential.k 7s", "fetch " + call + " tok-u1 7s", "ingest u1/scan AAPL", "ingest u1/scan AAPL",
		"secret u2/mcp_credential.k 7s", "fetch " + call + " tok-u2 7s", "ingest u2/scan AAPL", "ingest u2/scan AAPL",
	})
	if f.traces[0] == "" || f.traces[0] != f.traces[1] || f.traces[2] != f.traces[3] || f.traces[0] == f.traces[2] {
		t.Errorf("trace ids %v, want one per source", f.traces)
	}
	if !f.signals[0].GetConvictionProvided() {
		t.Error("conviction presence is not marked")
	}
	if ticks(logs) != 1 || tickAttr(logs, "state") != "" || tickAttr(logs, "loop") != "mcp_client" || logs.Count(slog.LevelInfo, "mcp_client loop: source scan polled ingested=2 skipped=0") != 2 {
		t.Errorf("logs = %v", logs.Records())
	}
	if n := testdata.CounterValue(t, reader, "ingest.source.poll", "outcome", "ok"); n != 2 {
		t.Errorf("%d ok polls", n)
	}
	if n := testdata.CounterValue(t, reader, "ingest.signal.outcome", "outcome", "ingested"); n != 4 {
		t.Errorf("%d ingested", n)
	}
	if n := testdata.HistogramCount(t, reader, "ingest.source.poll.duration"); n != 2 {
		t.Errorf("%d durations", n)
	}
	if n := testdata.CounterValue(t, reader, "ingest.signal.outcome", "path", "mcp_poll"); n != 4 {
		t.Errorf("%d outcomes on the poll path", n)
	}
	f.dup = true
	cycle(t, l)
	if n := testdata.CounterValue(t, reader, "ingest.signal.outcome", "outcome", "deduplicated"); n != 4 {
		t.Errorf("%d deduplicated", n)
	}
}

func normalize(calls []string) []string {
	out := make([]string, len(calls))
	for i, c := range calls {
		out[i] = strings.ReplaceAll(c, `": `, `":`)
	}
	return out
}

func TestSourceOutcomes(t *testing.T) {
	config := func(js string) func(*sources.Row, *fakes) {
		return func(r *sources.Row, _ *fakes) { r.ConfigJSON = &js }
	}
	const missing = "mcp_endpoint/mcp_tool missing from config_json"
	for name, c := range map[string]struct {
		change  func(*sources.Row, *fakes)
		outcome string
		failure string // logged and recorded on the source
		ticks   int
	}{
		"no config":        {func(r *sources.Row, _ *fakes) { r.ConfigJSON = nil }, "config_error", missing, 0},
		"no tool":          {config(`{"mcp_endpoint":"https://x"}`), "config_error", missing, 0},
		"empty endpoint":   {config(`{"mcp_endpoint":"","mcp_tool":"t"}`), "config_error", missing, 0},
		"list arguments":   {config(`{"mcp_endpoint":"https://x","mcp_tool":"t","mcp_arguments":[1]}`), "error", "mcp_arguments must be an object", 0},
		"numeric tool":     {config(`{"mcp_endpoint":"https://x","mcp_tool":5}`), "error", "mcp_endpoint/mcp_tool must be text", 0},
		"no reference":     {func(r *sources.Row, _ *fakes) { r.CredentialsRef = nil }, "no_bearer", "", 1},
		"unset secret":     {func(_ *sources.Row, f *fakes) { f.secrets = nil }, "no_bearer", "", 1},
		"empty secret":     {func(_ *sources.Row, f *fakes) { f.secrets["u1/mcp_credential.k"] = "" }, "no_bearer", "", 1},
		"secret failure":   {func(_ *sources.Row, f *fakes) { f.Fail("secret", errors.New("config down")) }, "error", "config down", 0},
		"fetch failure":    {func(_ *sources.Row, f *fakes) { f.Fail("fetch", errors.New("401")) }, "error", "401", 0},
		"ambiguous result": {func(_ *sources.Row, f *fakes) { f.reply = `{"a":[` + itemJSON + `],"b":[` + itemJSON + `]}` }, "error", "", 0},
		"empty result":     {func(_ *sources.Row, f *fakes) { f.reply = `[]` }, "ok", "", 1},
		"every item fails": {func(_ *sources.Row, f *fakes) { f.Fail("ingest", errors.New("db down")) }, "all_items_failed", "all 1 items failed: db down", 0},
	} {
		logs, reader := testdata.CaptureLogs(t), testdata.MeterReader(t)
		l, f := newLoop(source("u1", "s"))
		c.change(&f.rows[0], f)
		cycle(t, l)
		if n := testdata.CounterValue(t, reader, "ingest.source.poll", "outcome", c.outcome); n != 1 {
			t.Errorf("%s: outcome %s counted %d times", name, c.outcome, n)
		}
		if ticks(logs) != c.ticks {
			t.Errorf("%s: %d ticks", name, ticks(logs))
		}
		recorded := f.Matching("error")
		switch {
		case c.outcome == "no_bearer":
			testdata.Same(t, recorded, []string{"error u1/s bearer not configured"})
			if logs.Count(slog.LevelWarn, "mcp_client loop: source s bearer not configured") != 1 || len(f.Matching("fetch")) != 0 {
				t.Errorf("%s: logs %v", name, logs.Records())
			}
		case c.failure != "":
			testdata.Same(t, recorded, []string{"error u1/s " + c.failure})
			if logs.Count(slog.LevelWarn, "mcp_client loop: source s failed: "+c.failure) != 1 {
				t.Errorf("%s: logs %v", name, logs.Records())
			}
		case c.outcome == "error" && len(recorded) != 1:
			t.Errorf("%s: recorded %v", name, recorded)
		}
	}
}

func TestOneBadItemDoesNotDropTheOthers(t *testing.T) {
	logs, reader := testdata.CaptureLogs(t), testdata.MeterReader(t)
	l, f := newLoop(source("u1", "s"))
	f.reply = `[{"symbol":"BAD","direction":"buy","conviction":0.5},{"symbol":"PANIC","direction":"buy","conviction":0.5},{"symbol":7,"direction":"buy","conviction":0.5},` + itemJSON + `]`
	f.OnCall(func(call string) error {
		switch {
		case strings.HasSuffix(call, "BAD"):
			return middleware.Errorf(codes.NotFound, "source 's' not found")
		case strings.HasSuffix(call, "PANIC"):
			panic("aargh")
		}
		return nil
	})
	cycle(t, l)
	for msg, level := range map[string]slog.Level{
		"mcp_client loop: source s item skipped: aargh":                      slog.LevelWarn,
		"mcp_client loop: source s item skipped: symbol is not a text value": slog.LevelWarn,
		"mcp_client loop: source s polled ingested=1 skipped=3":              slog.LevelInfo,
	} {
		if logs.Count(level, msg) != 1 {
			t.Errorf("no record %q", msg)
		}
	}
	for outcome, want := range map[string]int{"rejected": 1, "error": 2, "ingested": 1} {
		if n := testdata.CounterValue(t, reader, "ingest.signal.outcome", "outcome", outcome); n != want {
			t.Errorf("%s = %d, want %d", outcome, n, want)
		}
	}
	if ticks(logs) != 1 || len(f.Matching("error")) != 0 {
		t.Error("a source with one good item is healthy")
	}
}

func TestAllItemsFailingReportsTheFirstError(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	l, f := newLoop(source("u1", "s"))
	f.reply = `[` + itemJSON + `,{"symbol":7,"direction":"buy","conviction":0.5}]`
	f.Fail("ingest", errors.New("db down"))
	cycle(t, l)
	testdata.Same(t, f.Matching("error"), []string{"error u1/s all 2 items failed: db down"})
	var polled, failed int
	for i, r := range logs.Records() {
		switch r.Message {
		case "mcp_client loop: source s polled ingested=0 skipped=2":
			polled = i + 1
		case "mcp_client loop: source s failed: all 2 items failed: db down":
			failed = i + 1
		}
	}
	if polled == 0 || failed <= polled {
		t.Errorf("logs = %v, want the poll line and then the failure", logs.Records())
	}
}

func TestAFailedSourceDoesNotStopTheNext(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	l, f := newLoop(source("u1", "a"), source("u2", "b"))
	f.OnCall(func(call string) error {
		if strings.HasPrefix(call, "secret u1") {
			panic("aargh")
		}
		if strings.HasPrefix(call, "error") {
			return errors.New("db down")
		}
		return nil
	})
	cycle(t, l)
	testdata.Same(t, append(f.Matching("error"), f.Matching("ingest")...), []string{"error u1/a aargh", "ingest u2/b AAPL"})
	if logs.Count(slog.LevelWarn, "mcp_client loop: failed to record error for a: db down") != 1 || ticks(logs) != 1 {
		t.Errorf("logs = %v", logs.Records())
	}
}

func TestIdleAndFailingCycles(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	l, f := newLoop()
	cycle(t, l)
	if ticks(logs) != 1 || tickAttr(logs, "state") != "idle" {
		t.Errorf("logs = %v", logs.Records())
	}
	f.Fail("sources", errors.New("db down"))
	if err := l.RunCycle(context.Background()); err == nil || ticks(logs) != 1 {
		t.Errorf("RunCycle = %v", err)
	}
}

func TestRunSleepsFirstAndNeverExits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := testdata.CaptureLogs(t)
		l, f := newLoop()
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { l.Run(ctx); close(done) }()
		cycles := func(want int) {
			t.Helper()
			synctest.Wait()
			if n := len(f.All()); n != want {
				t.Errorf("%d cycles, want %d", n, want)
			}
		}
		time.Sleep(59 * time.Second)
		cycles(0)
		f.interval.Store(int64(10 * time.Second))
		f.OnCall(func(string) error { panic("aargh") })
		time.Sleep(time.Second)
		cycles(1)
		f.Fail("sources", errors.New("db down"))
		time.Sleep(10 * time.Second)
		cycles(2)
		time.Sleep(10 * time.Second)
		cycles(3)
		if logs.Count(slog.LevelWarn, "mcp_client loop cycle failed: aargh") != 1 || logs.Count(slog.LevelWarn, "mcp_client loop cycle failed: db down") != 2 {
			t.Errorf("logs = %v", logs.Records())
		}
		stop()
		<-done
	})
}

// @AC-21
func TestShutdownDuringACycleRecordsNothing(t *testing.T) {
	for _, during := range []string{"sources", "secret", "fetch", "ingest", "error"} {
		logs, reader := testdata.CaptureLogs(t), testdata.MeterReader(t)
		l, f := newLoop(source("u1", "a"), source("u2", "b"))
		f.interval.Store(0)
		ctx, stop := context.WithCancel(context.Background())
		f.OnCall(func(call string) error {
			if strings.HasPrefix(call, during) {
				stop()
				return ctx.Err()
			}
			if during == "error" && strings.HasPrefix(call, "fetch") {
				return errors.New("401")
			}
			return nil
		})
		l.Run(ctx)
		all := f.All()
		if !strings.HasPrefix(all[len(all)-1], during) || ticks(logs) != 0 {
			t.Errorf("%s: calls %v", during, all)
		}
		if n := testdata.CounterValue(t, reader, "ingest.source.poll", "outcome", "error"); during != "error" && n != 0 {
			t.Errorf("%s: a stopped poll was counted", during)
		}
		for _, r := range logs.Records() {
			if during != "error" {
				t.Errorf("%s: logged %s", during, fmt.Sprint(r.Message))
			}
		}
	}
}
