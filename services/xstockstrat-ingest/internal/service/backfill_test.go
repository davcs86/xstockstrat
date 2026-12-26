package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/handoff"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/testdata"
)

func TestTriggerBackfillStoresThenAnnouncesThenRuns(t *testing.T) {
	h := newHarness(t)
	resp := must(h.TriggerBackfill(asAdmin(t), &ingestv1.TriggerBackfillRequest{
		Symbols: []string{"AAPL"}, TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1DAY, Range: days(30), CallbackUrl: "https://h.example/a",
	}))(t)
	h.engine.Wait()
	if resp.GetStatus() != ingestv1.BackfillStatus_BACKFILL_STATUS_QUEUED || len(resp.GetJobId()) != 36 {
		t.Errorf("response = %v, want a QUEUED job with a UUID", resp)
	}
	calls := h.store.All()
	order := []string{"fanout ", `InsertJob [AAPL] "1d" BARS`, "event ingest.backfill.queued", "UpdateJob BACKFILL_STATUS_RUNNING", "bars [AAPL]", "UpdateJob BACKFILL_STATUS_COMPLETED"}
	at := 0
	for _, call := range calls {
		if at < len(order) && strings.HasPrefix(call, order[at]) {
			at++
		}
	}
	if at != len(order) {
		t.Errorf("calls %v: %q is missing or out of order", calls, order[at])
	}
	job := h.store.jobs[0]
	if job.JobID != resp.GetJobId() || *job.CallbackURL != "https://h.example/a" || !job.RangeEnd.Equal(fixedTime) || !job.RangeStart.Equal(fixedTime.AddDate(0, 0, -30)) {
		t.Errorf("stored job = %+v", job)
	}
	ask := h.peers.Fanouts()[0]
	if !ask.GetValidateOnly() || ask.GetCallbackUrl() != "https://h.example/a" || ask.GetIdempotencyKey() != "" {
		t.Errorf("validation request = %v", ask)
	}
	if deadline, ok := h.peers.Contexts()[0].Deadline(); !ok || time.Until(deadline) > handoff.FanoutTimeout {
		t.Errorf("validation deadline = %v, want at most %v", deadline, handoff.FanoutTimeout)
	}
}

func TestTriggerBackfillVariants(t *testing.T) {
	for name, tc := range map[string]struct {
		req  *ingestv1.TriggerBackfillRequest
		want string
	}{
		"fundamentals have no timeframe": {&ingestv1.TriggerBackfillRequest{Symbols: []string{"A"}, DataKind: ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS,
			TimeframeEnum: commonv1.Timeframe_TIMEFRAME_1HOUR}, `InsertJob [A] "" FUNDAMENTALS`}, //nolint:staticcheck // retired enum
		"no timeframe means daily":  {&ingestv1.TriggerBackfillRequest{Symbols: []string{"A"}}, `InsertJob [A] "1d" BARS`},
		"legacy spelling":           {&ingestv1.TriggerBackfillRequest{Symbols: []string{"A"}, Timeframe: "1Day"}, `InsertJob [A] "1d" BARS`}, //nolint:staticcheck // legacy field
		"an admin is never deduped": {&ingestv1.TriggerBackfillRequest{Symbols: []string{"AAPL"}}, `InsertJob [AAPL] "1d" BARS`},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.store.jobs = []backfill.JobRow{{JobID: job1, Symbols: []string{"AAPL"}, Status: backfill.StatusRunning}}
			must(h.TriggerBackfill(asAdmin(t), tc.req))(t)
			h.engine.Wait()
			testdata.Same(t, h.store.Matching("InsertJob"), []string{tc.want})
			if n := len(h.store.Matching("fanout")); n != 0 {
				t.Errorf("%d validation calls without a callback_url", n)
			}
		})
	}
}

func TestSelfServeBackfillIsAccepted(t *testing.T) {
	h := newHarness(t)
	must(h.TriggerBackfill(asUser(t), selfServe("NVDA")))(t)
	h.engine.Wait()
	testdata.Same(t, h.store.Matching("InsertSelfServeJob"), []string{"InsertSelfServeJob NVDA"})
}

func TestFailedInsertAnnouncesAndRunsNothing(t *testing.T) {
	for insert, req := range map[string]*ingestv1.TriggerBackfillRequest{
		"InsertSelfServeJob": selfServe("NVDA"),
		"InsertJob":          {Symbols: []string{"NVDA"}},
	} {
		h := newHarness(t)
		h.store.Fail(insert, errors.New("disk full"))
		ctx := asUser(t)
		if insert == "InsertJob" {
			ctx = asAdmin(t)
		}
		if _, err := h.TriggerBackfill(ctx, req); status.Code(err) != codes.Unknown {
			t.Errorf("%s: err = %v, want UNKNOWN", insert, err)
		}
		h.engine.Wait()
		if calls := h.store.All(); len(calls) != 1 || !strings.HasPrefix(calls[0], insert+" ") {
			t.Errorf("calls after a failed %s = %v", insert, calls)
		}
	}
}

// The callback URL may hold a secret: neither its refusal nor its failure may log it.
func TestCallbackValidationLogs(t *testing.T) {
	for name, tc := range map[string]struct {
		err   error
		level slog.Level
		msg   string
	}{
		"caller gate": {status.Error(codes.PermissionDenied, "not on the list"), slog.LevelError, "notify refused ingest as a FanoutWebhook caller: not on the list"},
		"unreachable": {status.Error(codes.Unavailable, "dial https://h.example/s3cret"), slog.LevelWarn, "callback_url validation failed: notify answered UNAVAILABLE"},
		"refused":     {status.Error(codes.InvalidArgument, "host not allowed"), 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.store.Fail("fanout", tc.err)
			logs := testdata.CaptureLogs(t)
			_, err := h.TriggerBackfill(asAdmin(t), &ingestv1.TriggerBackfillRequest{Symbols: []string{"X"}, CallbackUrl: "https://h.example/s3cret"})
			if err == nil || (tc.msg != "" && logs.Count(tc.level, tc.msg) != 1) || (tc.msg == "" && len(logs.Records()) != 0) {
				t.Errorf("err = %v, records = %v, want %q once", err, logs.Records(), tc.msg)
			}
			for _, r := range logs.Records() {
				if strings.Contains(r.Message, "s3cret") {
					t.Errorf("the URL was logged: %q", r.Message)
				}
			}
		})
	}
}

// D-23: a caller that leaves gets CANCELLED and nothing runs. Once the job is stored, it stays QUEUED.
func TestTriggerBackfillCanceled(t *testing.T) {
	for during, stored := range map[string]int{"fanout": 0, "event ingest.backfill.queued": 1} {
		t.Run(during, func(t *testing.T) {
			h := newHarness(t)
			logs := testdata.CaptureLogs(t)
			reached := make(chan struct{})
			h.store.OnCall(func(call string) error {
				if !strings.HasPrefix(call, during) {
					return nil
				}
				contexts := h.peers.Contexts()
				close(reached)
				<-contexts[len(contexts)-1].Done()
				return contexts[len(contexts)-1].Err()
			})
			ctx, cancel := context.WithCancel(asAdmin(t))
			go func() {
				<-reached
				cancel()
			}()
			_, err := h.TriggerBackfill(ctx, &ingestv1.TriggerBackfillRequest{Symbols: []string{"X"}, CallbackUrl: "https://h.example/a"})
			if status.Code(err) != codes.Canceled {
				t.Errorf("err = %v, want CANCELLED", err)
			}
			h.server.GracefulStop()
			h.engine.Wait()
			if len(h.store.jobs) != stored || (stored == 1 && h.store.jobs[0].Status != backfill.StatusQueued) || len(h.store.Matching("bars")) != 0 {
				t.Errorf("jobs = %+v, calls = %v, want %d QUEUED and none run", h.store.jobs, h.store.All(), stored)
			}
			if len(logs.Records()) != 0 {
				t.Errorf("logged after the caller left: %v", logs.Records())
			}
		})
	}
}

func TestListBackfillJobsPages(t *testing.T) {
	h := newHarness(t)
	h.store.jobs = []backfill.JobRow{{JobID: job2, Symbols: []string{"B"}, Timeframe: "1d", Status: backfill.StatusFailed, Error: "boom"}, {JobID: job1}}
	for _, tc := range []struct {
		req  *ingestv1.ListBackfillJobsRequest
		call string
		next string
	}{
		{&ingestv1.ListBackfillJobsRequest{}, `ListJobs 0 "" 100 0`, ""},
		{&ingestv1.ListBackfillJobsRequest{Page: &commonv1.PageRequest{PageSize: 2}}, `ListJobs 0 "" 2 0`, "2"},
		{&ingestv1.ListBackfillJobsRequest{Page: &commonv1.PageRequest{PageSize: 2, PageToken: "7"}}, `ListJobs 0 "" 2 7`, "9"},
		{&ingestv1.ListBackfillJobsRequest{Page: &commonv1.PageRequest{PageSize: 2, PageToken: "abc"}}, `ListJobs 0 "" 2 0`, "2"},
		{&ingestv1.ListBackfillJobsRequest{Page: &commonv1.PageRequest{PageSize: -1, PageToken: "-3"}}, `ListJobs 0 "" 100 -3`, ""},
		{&ingestv1.ListBackfillJobsRequest{Page: &commonv1.PageRequest{PageSize: 2, PageToken: "99999999999999999999"}}, `ListJobs 0 "" 2 99999999999999999999`, "100000000000000000001"},
		{&ingestv1.ListBackfillJobsRequest{StatusFilter: ingestv1.BackfillStatus_BACKFILL_STATUS_FAILED, Symbol: "B"}, `ListJobs 4 "B" 100 0`, ""},
		// No stored status equals it, and it must not wrap to one that does.
		{&ingestv1.ListBackfillJobsRequest{StatusFilter: 65537}, `ListJobs 65537 "" 100 0`, ""},
	} {
		resp := must(h.ListBackfillJobs(caller(t, "", ""), tc.req))(t)
		if calls := h.store.All(); calls[len(calls)-1] != tc.call {
			t.Errorf("%v: call = %q, want %q", tc.req, calls[len(calls)-1], tc.call)
		}
		if resp.GetPage().GetNextPageToken() != tc.next || resp.GetPage().GetTotalCount() != 2 || len(resp.GetJobs()) != 2 {
			t.Errorf("%v: response = %v, want next %q and 2 jobs", tc.req, resp, tc.next)
		}
	}
	job := must(h.GetBackfillStatus(caller(t, "", ""), &ingestv1.GetBackfillStatusRequest{JobId: job2}))(t)
	if job.GetError() != "boom" || job.GetStatus() != ingestv1.BackfillStatus_BACKFILL_STATUS_FAILED {
		t.Errorf("job = %v", job)
	}
}

func TestCancelBackfillReturnsTheCanceledJob(t *testing.T) {
	for _, st := range []backfill.Status{backfill.StatusQueued, backfill.StatusRunning} {
		h := newHarness(t)
		h.store.jobs = []backfill.JobRow{{JobID: job1, Status: st}}
		job := must(h.CancelBackfill(asAdmin(t), &ingestv1.CancelBackfillRequest{JobId: job1}))(t)
		if job.GetStatus() != ingestv1.BackfillStatus_BACKFILL_STATUS_CANCELED {
			t.Errorf("canceling a job in state %d returned %v", st, job)
		}
		want := []string{"Job", "UpdateJob BACKFILL_STATUS_CANCELED", `event ingest.backfill.canceled {"canceled":true,"job_id":"` + job1 + `"}`, "Job"}
		testdata.Same(t, h.store.All(), want)
	}
}

// The peers' own interceptors read the trio from the context; a fake peer sees the context itself.
func TestBackgroundJobKeepsTheCallersIdentity(t *testing.T) {
	h := newHarness(t)
	// Repeated headers: authorization and forwarding must read the same, last, value.
	ctx := caller(t, "", "", "x-user-id", "u-9", "x-user-id", "u-1", "x-access-scope", "1", "x-access-scope", "7", "x-trace-id", "t-1")
	must(h.TriggerBackfill(ctx, &ingestv1.TriggerBackfillRequest{Symbols: []string{"X"}}))(t)
	h.engine.Wait()
	want := middleware.PropagationData{UserID: "u-1", AccessScope: "7", TraceID: "t-1"}
	contexts := h.peers.Contexts()
	if len(contexts) < 4 {
		t.Fatalf("%d peer calls, want the three events and the fetch", len(contexts))
	}
	if i := slices.IndexFunc(contexts, func(c context.Context) bool { return middleware.FromContext(c) != want }); i >= 0 {
		t.Errorf("peer call %d carries %+v, want %+v", i, middleware.FromContext(contexts[i]), want)
	}
}

func TestNormalizeRawData(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		format, raw string
		rows        int64
		failed      string
	}{
		{"csv", "a,b\n1,2\n3,4\n", 2, ""},
		{"json", `[{"a":1},2,3]`, 3, ""},
		{"alpaca_v2", `{"bars":[]}`, 1, ""},
		{"xml", "<a/>", 0, "Unknown format: xml"},
		{"", "", 0, "Unknown format: "},
		{"csv", "\xff", 0, "invalid UTF-8"},
		{"json", "{", 0, "*"},
		{"json", "\xff\xfe", 0, "*"},
	} {
		resp := must(h.NormalizeRawData(caller(t, "", ""), &ingestv1.NormalizeRawDataRequest{Format: tc.format, RawData: []byte(tc.raw)}))(t)
		errs := resp.GetErrors()
		if resp.GetRowsNormalized() != tc.rows || (tc.failed == "") != (len(errs) == 0) || (len(tc.failed) > 1 && errs[0] != tc.failed) {
			t.Errorf("%s %q = %v, want %d rows, error %q", tc.format, tc.raw, resp, tc.rows, tc.failed)
		}
	}
}
