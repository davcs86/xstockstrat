package handoff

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
	"google.golang.org/grpc/status"

	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/testdata"
)

// memStore serves the unmarked rows and applies the markers, as the table does.
type memStore struct {
	*testdata.Calls
	rows   []backfill.JobRow
	marked map[string]bool
	stale  bool // another process already marked the rows
}

func (s *memStore) WebhookCandidates(ctx context.Context, limit int) ([]backfill.JobRow, error) {
	var out []backfill.JobRow
	for _, r := range s.rows {
		if !s.marked[r.JobID] {
			out = append(out, r)
		}
	}
	return out, s.Do(ctx, "candidates %d", limit)
}
func (s *memStore) MarkWebhookEnqueued(ctx context.Context, id string) (bool, error) {
	s.marked[id] = true
	return !s.stale, s.Do(ctx, "enqueued %s", id)
}
func (s *memStore) MarkWebhookRejected(ctx context.Context, id string) (bool, error) {
	s.marked[id] = true
	return !s.stale, s.Do(ctx, "rejected %s", id)
}

func row(id string, st backfill.Status) backfill.JobRow {
	return backfill.JobRow{
		JobID: id, Status: st, DataKind: "BARS", Symbols: []string{"AAPL", "MSFT"}, FailedSymbols: []string{"MSFT"}, BarsProcessed: 12,
		StartedAt: new(time.Date(2024, 1, 2, 3, 4, 5, 678000, time.UTC)), Error: "dial 10.0.0.1", CallbackURL: new("https://hooks.example.com/x"),
		SymbolResults: new(`{"c1": {}}`),
	}
}

func newLoop(t *testing.T, rows ...backfill.JobRow) (*Loop, *memStore, *testdata.Peers, *testdata.Logs) {
	calls := &testdata.Calls{}
	store, peers := &memStore{Calls: calls, rows: rows, marked: map[string]bool{}}, &testdata.Peers{Calls: calls}
	return NewLoop(store, peers, func() time.Duration { return time.Minute }), store, peers, testdata.CaptureLogs(t)
}

func ticks(logs *testdata.Logs) int { return logs.Count(slog.LevelInfo, "loop tick ok") }

func cycle(t *testing.T, l *Loop) {
	t.Helper()
	if err := l.RunCycle(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestEachFinishedJobIsHandedOffOnce(t *testing.T) {
	l, store, peers, logs := newLoop(t, row("a", backfill.StatusCompleted), row("b", backfill.StatusPartial), row("c", backfill.StatusFailed), row("d", backfill.StatusCanceled))
	began := time.Now()
	cycle(t, l)
	testdata.Same(t, store.All(), []string{
		"candidates 50", "fanout backfill:a:COMPLETED", "enqueued a", "fanout backfill:b:PARTIAL", "enqueued b",
		"fanout backfill:c:FAILED", "enqueued c", "fanout backfill:d:CANCELED", "enqueued d",
	})
	var events []string
	for _, f := range peers.Fanouts() {
		events = append(events, f.GetEventName())
	}
	testdata.Same(t, events, []string{"ingest.backfill.completed", "ingest.backfill.completed", "ingest.backfill.failed", "ingest.backfill.canceled"})
	first := peers.Fanouts()[0]
	if first.GetCallbackUrl() != "https://hooks.example.com/x" || first.GetValidateOnly() {
		t.Errorf("request = %v", first)
	}
	want := `{"bars_processed":12,"completed_at":null,"data_kind":"BARS","failed_symbols":["MSFT"],"job_id":"a","started_at":"2024-01-02T03:04:05.000678+00:00","status":"COMPLETED","symbols":["AAPL","MSFT"]}`
	if got := testdata.JSON(first.GetPayload()); got != want {
		t.Errorf("payload = %s, want %s", got, want)
	}
	traces := map[string]bool{}
	for _, ctx := range peers.Contexts() {
		md := testdata.Outgoing(ctx)
		if len(md) != 1 || len(md.Get("x-trace-id")) != 1 {
			t.Errorf("metadata = %v, want only a trace id", md)
		}
		traces[md.Get("x-trace-id")[0]] = true
		if deadline, ok := ctx.Deadline(); !ok || deadline.Before(began.Add(4*time.Second)) || deadline.After(time.Now().Add(FanoutTimeout)) {
			t.Errorf("deadline = %v, %v", deadline, ok)
		}
	}
	if FanoutTimeout != 5*time.Second || hasAttr(logs, "state", "") || hasAttr(logs, "state", "idle") {
		t.Errorf("timeout %v, logs %v", FanoutTimeout, logs.Records())
	}
	if len(traces) != 4 || ticks(logs) != 1 {
		t.Errorf("%d trace ids, %d ticks", len(traces), ticks(logs))
	}
	cycle(t, l)
	if len(peers.Fanouts()) != 4 {
		t.Error("a marked job was handed off again")
	}
}

func TestPayloadNamesTheRowsDataKind(t *testing.T) {
	r := row("a", backfill.StatusCompleted)
	r.DataKind = "FUNDAMENTALS"
	l, _, peers, _ := newLoop(t, r)
	cycle(t, l)
	if got := peers.Fanouts()[0].GetPayload().GetFields()["data_kind"].GetStringValue(); got != "FUNDAMENTALS" {
		t.Errorf("data_kind = %q", got)
	}
}

func TestAFailureEndsTheCycleWithoutATick(t *testing.T) {
	for name, c := range map[string]struct {
		err   error
		level slog.Level
		msg   string
	}{
		"unavailable": {status.Error(codes.Unavailable, "down"), slog.LevelWarn, "webhook hand-off for job a failed: UNAVAILABLE"},
		"deadline":    {status.Error(codes.DeadlineExceeded, ""), slog.LevelWarn, "webhook hand-off for job a failed: DEADLINE_EXCEEDED"},
		"refused":     {status.Error(codes.PermissionDenied, "not you"), slog.LevelError, "webhook hand-off for job a refused by notify's caller gate: not you"},
		"other":       {errors.New("boom"), slog.LevelWarn, "webhook hand-off for job a failed: UNKNOWN"},
	} {
		l, store, peers, logs := newLoop(t, row("a", backfill.StatusCompleted), row("b", backfill.StatusCompleted))
		peers.Fail("fanout", c.err)
		cycle(t, l)
		testdata.Same(t, store.All(), []string{"candidates 50", "fanout backfill:a:COMPLETED"})
		if logs.Count(c.level, c.msg) != 1 || ticks(logs) != 0 {
			t.Errorf("%s: logs %v", name, logs.Records())
		}
		peers.OnCall(nil)
		cycle(t, l)
		if len(store.Matching("enqueued")) != 2 {
			t.Errorf("%s: not retried", name)
		}
	}
}

// @AC-20 @feature-268
func TestARefusedURLIsMarkedThenAlerted(t *testing.T) {
	refusal := status.Error(codes.InvalidArgument, "host not allowed")
	l, store, peers, logs := newLoop(t, row("a", backfill.StatusCompleted), row("b", backfill.StatusCompleted))
	peers.OnCall(func(call string) error {
		if strings.HasPrefix(call, "fanout backfill:a") {
			return refusal
		}
		if strings.HasPrefix(call, "alert") {
			return status.Error(codes.Unavailable, "down")
		}
		return nil
	})
	cycle(t, l)
	testdata.Same(t, store.All(), []string{
		"candidates 50", "fanout backfill:a:COMPLETED", "rejected a", "alert Backfill job a: no webhook will be sent (host not allowed)",
		"fanout backfill:b:COMPLETED", "enqueued b",
	})
	alert := peers.Alerts()[0]
	if alert.GetSeverity().String() != "ALERT_SEVERITY_WARNING" || alert.GetCategory() != "backfill" || alert.GetTitle() != "Backfill a webhook callback rejected" ||
		alert.GetSourceService() != "xstockstrat-ingest" || fmt.Sprint(alert.GetTags()) != "[job_id:a]" || testdata.JSON(alert.GetContext()) != `{"job_id":"a","reason":"host not allowed"}` {
		t.Errorf("alert = %v", alert)
	}
	if testdata.Outgoing(peers.Contexts()[0]).Get("x-trace-id")[0] != testdata.Outgoing(peers.Contexts()[1]).Get("x-trace-id")[0] {
		t.Error("the alert has another trace id than its hand-off")
	}
	if ticks(logs) != 1 || logs.Count(slog.LevelWarn, "failed to emit webhook-rejected alert for job a: rpc error: code = Unavailable desc = down") != 1 {
		t.Errorf("logs = %v", logs.Records())
	}

	l, store, peers, _ = newLoop(t, row("a", backfill.StatusCompleted))
	store.stale = true
	peers.Fail("fanout", refusal)
	cycle(t, l)
	if len(peers.Alerts()) != 0 {
		t.Error("alerted although another process had marked the job")
	}
}

func TestStoreErrorsEndTheCycle(t *testing.T) {
	for _, at := range []string{"candidates", "enqueued", "rejected"} {
		l, _, peers, logs := newLoop(t, row("a", backfill.StatusCompleted))
		peers.OnCall(func(call string) error {
			if at == "rejected" && strings.HasPrefix(call, "fanout") {
				return status.Error(codes.InvalidArgument, "no")
			}
			if strings.HasPrefix(call, at) {
				return errors.New("db down")
			}
			return nil
		})
		if err := l.RunCycle(context.Background()); err == nil || err.Error() != "db down" || ticks(logs) != 0 || len(peers.Alerts()) != 0 {
			t.Errorf("%s: %v, %d ticks", at, err, ticks(logs))
		}
	}
}

func TestIdleTick(t *testing.T) {
	l, _, _, logs := newLoop(t)
	cycle(t, l)
	if ticks(logs) != 1 || !hasAttr(logs, "state", "idle") || !hasAttr(logs, "loop", "webhook_handoff") {
		t.Errorf("logs = %v", logs.Records())
	}
}

func hasAttr(logs *testdata.Logs, key, value string) (found bool) {
	for _, r := range logs.Records() {
		r.Attrs(func(a slog.Attr) bool {
			found = found || a.Key == key && a.Value.String() == value
			return true
		})
	}
	return found
}

func TestRunWaitsWakesAndSurvivesFailures(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := &testdata.Calls{}
		store := &memStore{Calls: calls, marked: map[string]bool{}}
		var interval atomic.Int64
		interval.Store(int64(time.Minute))
		l := NewLoop(store, &testdata.Peers{Calls: calls}, func() time.Duration { return time.Duration(interval.Load()) })
		logs := testdata.CaptureLogs(t)
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { l.Run(ctx); close(done) }()
		cycles := func(want int) {
			t.Helper()
			synctest.Wait()
			if n := len(calls.All()); n != want {
				t.Errorf("%d cycles, want %d", n, want)
			}
		}
		time.Sleep(59 * time.Second)
		cycles(0)
		interval.Store(int64(10 * time.Second)) // read again before the next wait
		time.Sleep(time.Second)
		cycles(1)
		calls.OnCall(func(string) error { panic("aargh") })
		time.Sleep(10 * time.Second)
		cycles(2)
		calls.Fail("candidates", errors.New("db down"))
		time.Sleep(10 * time.Second)
		cycles(3)
		calls.OnCall(func(string) error {
			calls.OnCall(nil)
			l.Wake()
			l.Wake() // both are served by one more cycle
			return nil
		})
		l.Wake()
		cycles(5)
		time.Sleep(10 * time.Second)
		cycles(6)
		if logs.Count(slog.LevelWarn, "webhook hand-off cycle failed: aargh") != 1 || logs.Count(slog.LevelWarn, "webhook hand-off cycle failed: db down") != 1 {
			t.Errorf("logs = %v", logs.Records())
		}
		stop()
		<-done
	})
}

// @AC-21
func TestShutdownDuringACycleMarksNothing(t *testing.T) {
	for _, during := range []string{"candidates", "fanout", "alert"} {
		l, store, peers, logs := newLoop(t, row("a", backfill.StatusCompleted), row("b", backfill.StatusCompleted))
		ctx, stop := context.WithCancel(context.Background())
		peers.OnCall(func(call string) error {
			if strings.HasPrefix(call, during) {
				stop()
				return status.FromContextError(ctx.Err()).Err()
			}
			if during == "alert" && strings.HasPrefix(call, "fanout") {
				return status.Error(codes.InvalidArgument, "no")
			}
			return nil
		})
		l.Wake()
		l.Run(ctx)
		all := store.All()
		if !strings.HasPrefix(all[len(all)-1], during) || len(logs.Records()) != 0 {
			t.Errorf("%s: calls %v, logs %v", during, all, logs.Records())
		}
	}
}
