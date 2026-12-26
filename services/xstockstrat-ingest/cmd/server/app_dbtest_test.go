//go:build dbtest

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	"github.com/xstockstrat/ingest/internal/mtls"
	"github.com/xstockstrat/ingest/internal/testdata"
)

const (
	jobA = "00000000-0000-4000-8000-00000000000a"
	jobB = "00000000-0000-4000-8000-00000000000b"
	jobC = "00000000-0000-4000-8000-00000000000c"

	queued, running, completed, failed = 1, 2, 3, 4 // a pending chunk is queued
)

// process is run() against the test database and a fake platform.
type process struct {
	ingestv1.IngestServiceClient
	stop func() error // ends the process as SIGTERM does and returns run's result
}

func boot(t *testing.T) *process {
	t.Helper()
	t.Setenv("DATABASE_URL", testdata.DatabaseURL(t))
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- run(ctx) }()
	stop := func() error {
		cancel()
		select {
		case err := <-result:
			result <- err
			return err
		case <-time.After(shutdownBudget):
			t.Errorf("the process is still running %v after the signal", shutdownBudget)
			return nil
		}
	}
	t.Cleanup(func() { _ = stop() })
	eventually(t, "the port", func() bool { return bound(os.Getenv("GRPC_PORT")) })
	creds, err := mtls.ClientConfig("xstockstrat-ingest")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := grpc.NewClient("127.0.0.1:"+os.Getenv("GRPC_PORT"), grpc.WithTransportCredentials(creds))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &process{ingestv1.NewIngestServiceClient(conn), stop}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !cond(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func insertJob(t *testing.T, db *pgxpool.Pool, id, symbol string, status int, callback *string) {
	t.Helper()
	exec(t, db, `INSERT INTO ingest.backfill_jobs (job_id, symbols, timeframe, status, data_kind, callback_url)
		VALUES ($1, ARRAY[$2], '1d', $3, 'BARS', $4)`, id, symbol, status, callback)
}

func insertChunk(t *testing.T, db *pgxpool.Pool, id, job, symbol string, status int) {
	t.Helper()
	exec(t, db, `INSERT INTO ingest.backfill_chunks (chunk_id, job_id, symbols, range_start, range_end, status)
		VALUES ($1, $2, ARRAY[$3], '2024-01-01Z', '2024-02-01Z', $4)`, id, job, symbol, status)
}

func exec(t *testing.T, db *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// week is short enough for one chunk.
func week() *commonv1.TimeRange {
	start := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	return &commonv1.TimeRange{Start: timestamppb.New(start), End: timestamppb.New(start.AddDate(0, 0, 7))}
}

func jobStatus(t *testing.T, db *pgxpool.Pool, id string) int {
	t.Helper()
	return int(testdata.Value[int16](t, db, `SELECT status FROM ingest.backfill_jobs WHERE job_id = $1`, id))
}

// D-22: a stop in the middle of a chunk writes nothing more, so the next boot can still tell that the
// job was interrupted.
func TestStopMidChunkLeavesTheJobRunning(t *testing.T) {
	db := testdata.ResetDatabase(t)
	p := newPlatform(t)
	fetching, release := make(chan struct{}), make(chan struct{})
	p.Bars = func(int, *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
		close(fetching)
		<-release
		return &marketdatav1.BackfillBarsResponse{BarsWritten: 5}, nil
	}
	t.Cleanup(func() { close(release) })
	ingest := boot(t)
	ctx := metadata.AppendToOutgoingContext(t.Context(), "x-user-id", "u-1", "x-access-scope", "7")
	resp, err := ingest.TriggerBackfill(ctx, &ingestv1.TriggerBackfillRequest{Symbols: []string{"AAPL"}, Range: week()})
	if err != nil {
		t.Fatal(err)
	}
	<-fetching
	started := time.Now()
	if err := ingest.stop(); err != nil {
		t.Errorf("run = %v, want a clean stop", err)
	}
	if took := time.Since(started); took >= backgroundWait {
		t.Errorf("stopping took %v: the running job was waited for, not canceled", took)
	}
	chunk := testdata.Value[int16](t, db, `SELECT status FROM ingest.backfill_chunks WHERE job_id = $1`, resp.GetJobId())
	if got := jobStatus(t, db, resp.GetJobId()); got != running || chunk != running {
		t.Errorf("job status = %d, chunk = %d, want both RUNNING", got, chunk)
	}
	if n := testdata.Value[int64](t, db, `SELECT count(*) FROM ingest.backfill_jobs WHERE error <> '' OR completed_at IS NOT NULL`); n != 0 {
		t.Errorf("%d jobs carry an outcome", n)
	}
	for _, call := range p.received() {
		if call.method == "EmitAlert" {
			t.Error("the stop raised an alert")
		}
	}
	if events := p.Matching("event ingest.backfill."); len(events) != 2 {
		t.Errorf("events = %v, want queued and running only", events)
	}
}

// AC-11: reconcile fails what a previous process left, then resume revives the jobs with work left.
func TestBootReconcilesThenResumes(t *testing.T) {
	db := testdata.ResetDatabase(t)
	insertJob(t, db, jobA, "AAPL", running, nil)
	insertJob(t, db, jobB, "MSFT", running, nil)
	insertJob(t, db, jobC, "NVDA", queued, nil)
	insertChunk(t, db, "00000000-0000-4000-8000-0000000000c1", jobB, "MSFT", completed)
	insertChunk(t, db, "00000000-0000-4000-8000-0000000000c2", jobB, "PEND", queued)
	p := newPlatform(t)
	var atFetch struct {
		status int
		reason string
	}
	p.Bars = func(int, *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
		atFetch.status = jobStatus(t, db, jobB)
		atFetch.reason = testdata.Value[string](t, db, `SELECT coalesce(error, '') FROM ingest.backfill_jobs WHERE job_id = $1`, jobB)
		return &marketdatav1.BackfillBarsResponse{BarsWritten: 5}, nil
	}
	boot(t)
	eventually(t, "the resumed job", func() bool { return jobStatus(t, db, jobB) == completed })
	if atFetch.status != running || atFetch.reason != "interrupted by restart" {
		t.Errorf("the resumed job was fetched in status %d with error %q, want RUNNING after a reconcile", atFetch.status, atFetch.reason)
	}
	testdata.Same(t, p.Matching("bars"), []string{"bars [PEND] 2024-01-01..2024-02-01"})
	for _, id := range []string{jobA, jobC} {
		reason := testdata.Value[string](t, db, `SELECT error FROM ingest.backfill_jobs WHERE job_id = $1`, id)
		if jobStatus(t, db, id) != failed || reason != "interrupted by restart" {
			t.Errorf("job %s = %d %q, want FAILED \"interrupted by restart\"", id, jobStatus(t, db, id), reason)
		}
	}
}

// @AC-1 and @AC-2 of feature 401: a chunk that was being fetched when the process stopped is fetched again.
func TestBootFetchesTheChunkLeftRunning(t *testing.T) {
	db := testdata.ResetDatabase(t)
	insertJob(t, db, jobA, "ONLY", running, nil)
	insertChunk(t, db, "00000000-0000-4000-8000-0000000000c1", jobA, "ONLY", running)
	insertJob(t, db, jobB, "THREE", running, nil)
	insertChunk(t, db, "00000000-0000-4000-8000-0000000000c2", jobB, "DONE", completed)
	insertChunk(t, db, "00000000-0000-4000-8000-0000000000c3", jobB, "INFLIGHT", running)
	insertChunk(t, db, "00000000-0000-4000-8000-0000000000c4", jobB, "PEND", queued)
	p := newPlatform(t)
	boot(t)
	eventually(t, "both resumed jobs", func() bool {
		return jobStatus(t, db, jobA) == completed && jobStatus(t, db, jobB) == completed
	})
	fetched := p.Matching("bars")
	slices.Sort(fetched)
	testdata.Same(t, fetched, []string{
		"bars [INFLIGHT] 2024-01-01..2024-02-01", "bars [ONLY] 2024-01-01..2024-02-01", "bars [PEND] 2024-01-01..2024-02-01",
	})
	if n := testdata.Value[int64](t, db, `SELECT count(*) FROM ingest.backfill_chunks WHERE status <> $1`, completed); n != 0 {
		t.Errorf("%d chunks are unfinished under COMPLETED jobs", n)
	}
}

// A resumed job is still FAILED until Resume has run: a hand-off cycle before that would announce it as failed.
func TestHandoffLoopStartsAfterResume(t *testing.T) {
	db := testdata.ResetDatabase(t)
	insertJob(t, db, jobA, "AAPL", completed, new("https://h.example/a"))
	p := newPlatform(t)
	p.settings["backfill.webhook_sweep_interval_seconds"] = &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: 1}}
	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), `LOCK TABLE ingest.backfill_chunks`); err != nil { // stalls Resume
		t.Fatal(err)
	}
	boot(t)
	time.Sleep(1500 * time.Millisecond)
	if n := len(p.Fanouts()); n != 0 {
		t.Errorf("%d hand-offs before Resume finished", n)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the hand-off", func() bool { return len(p.Fanouts()) == 1 })
}

func TestStopExportsPendingTelemetry(t *testing.T) {
	testdata.ResetDatabase(t)
	var mu sync.Mutex
	bodies := map[string]string{}
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies[r.URL.Path] += string(body)
		mu.Unlock()
	}))
	t.Cleanup(collector.Close)
	newPlatform(t)
	t.Setenv("OTEL_ENABLED", "true")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.URL)
	ingest := boot(t)
	ctx := metadata.AppendToOutgoingContext(t.Context(), "x-user-id", "u-1")
	if _, err := ingest.InstantiateTemplate(ctx, &ingestv1.InstantiateTemplateRequest{TemplateId: "none"}); err == nil {
		t.Error("an unknown template was instantiated")
	}
	if err := ingest.stop(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	// Protobuf keeps text readable in the body.
	for path, want := range map[string]string{"/v1/metrics": "template.instantiate", "/v1/logs": "OTel tracing initialised", "/v1/traces": "InstantiateTemplate"} {
		if !strings.Contains(bodies[path], want) {
			t.Errorf("%s lacks %q (%d bytes)", path, want, len(bodies[path]))
		}
	}
}

// D-8: which identity headers reach each peer, by the origin of the work (PLAT-4).
func TestIdentityHeadersReachEveryPeer(t *testing.T) {
	db := testdata.ResetDatabase(t)
	insertJob(t, db, jobA, "RESUME", running, nil)
	insertChunk(t, db, "00000000-0000-4000-8000-0000000000c1", jobA, "RESUME", queued)
	insertJob(t, db, jobB, "HANDOFF", completed, new("https://h.example/a"))

	tool := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("MCP request carries Authorization %q", r.Header.Get("Authorization"))
		}
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&msg)
		w.Header().Set("Content-Type", "application/json")
		switch msg.Method {
		case "initialize":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(msg.ID)+`,"result":{"protocolVersion":"2025-11-25","capabilities":{"tools":{}},"serverInfo":{"name":"s","version":"1"}}}`)
		case "tools/call":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(msg.ID)+`,"result":{"content":[],"structuredContent":{"signals":[{"symbol":"AAPL","direction":"buy","conviction":0.7}]}}}`)
		default:
			w.WriteHeader(http.StatusAccepted)
		}
	}))
	t.Cleanup(tool.Close)
	exec(t, db, `INSERT INTO ingest.signal_sources (user_id, slug, display_name, source_type, extractor_module, active, reliability_weight, credentials_ref, config_json)
		VALUES ('u-7', 'mcp-a', 'M', 'mcp_client', 'x', TRUE, 1, 'ingest.mcp_credential.k1', jsonb_build_object('mcp_endpoint', $1::text, 'mcp_tool', 'scan'))`, tool.URL+"/mcp")

	p := newPlatform(t)
	p.settings["mcp_client.poll_interval_seconds"] = &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: 1}}
	p.settings["backfill.webhook_sweep_interval_seconds"] = p.settings["mcp_client.poll_interval_seconds"]
	p.secrets["u-7/mcp_credential.k1"] = "tok"
	p.Coverage = func(n int, _ *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
		if n > 0 {
			return &marketdatav1.GetDataCoverageResponse{}, nil // filled by the fetch
		}
		return &marketdatav1.GetDataCoverageResponse{Gaps: []*commonv1.TimeRange{week()}}, nil
	}
	ingest := boot(t)
	booted := time.Now()

	admin := metadata.AppendToOutgoingContext(t.Context(), "x-user-id", "u-1", "x-access-scope", "7", "x-trace-id", "t-rpc")
	job, err := ingest.TriggerBackfill(admin, &ingestv1.TriggerBackfillRequest{Symbols: []string{"RPC"}, CallbackUrl: "https://h.example/b",
		FillMode: ingestv1.FillMode_FILL_MODE_GAPS_ONLY, Range: week()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ingest.ListSignalSources(admin, &ingestv1.ListSignalSourcesRequest{OwnerUserId: "u-7"}); err != nil {
		t.Fatal(err)
	}
	fundamentals := &ingestv1.TriggerBackfillRequest{Symbols: []string{"RPC"}, DataKind: ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS}
	if _, err := ingest.TriggerBackfill(admin, fundamentals); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the poll loop's signal", func() bool { return len(p.Matching("event ingest.signal.ingested")) > 0 })
	if waited := time.Since(booted); waited < 800*time.Millisecond {
		t.Errorf("the first poll came %v after boot, want one interval", waited)
	}
	for _, id := range []string{jobA, job.GetJobId()} {
		eventually(t, "job "+id, func() bool { return jobStatus(t, db, id) == completed })
	}
	eventually(t, "both hand-offs", func() bool {
		return testdata.Value[int64](t, db, `SELECT count(*) FROM ingest.backfill_jobs WHERE webhook_enqueued_at IS NOT NULL`) == 2
	})
	if err := ingest.stop(); err != nil {
		t.Fatal(err)
	}

	const trio = "x-access-scope=7 x-trace-id=t-rpc x-user-id=u-1"
	got := map[string]map[string]bool{}
	for _, call := range p.received() {
		headers := call.headers
		// A trace id made by a loop or a resume is random; only its presence is fixed.
		if id, own := strings.CutPrefix(headers, "x-trace-id="); own && len(id) == 36 {
			headers = "x-trace-id=<new>"
		}
		if got[call.method] == nil {
			got[call.method] = map[string]bool{}
		}
		got[call.method][headers] = true
	}
	for method, want := range map[string][]string{
		"GetSecret":            {"x-internal-caller=ingest"},
		"BackfillBars":         {trio, "x-trace-id=<new>"},
		"BackfillFundamentals": {trio},
		"GetDataCoverage":      {trio},
		"FanoutWebhook":        {trio, "x-trace-id=<new>"}, // judged for the caller, handed off by the loop
		"AppendEvent":          {trio, "x-trace-id=<new>"},
	} {
		var seen []string
		for h := range got[method] {
			seen = append(seen, h)
		}
		slices.Sort(seen)
		slices.Sort(want)
		if !slices.Equal(seen, want) {
			t.Errorf("%s was called with %q, want %q", method, seen, want)
		}
	}
	signal := p.Events()[slices.IndexFunc(p.Events(), func(e *ledgerv1.AppendEventRequest) bool { return e.GetEventType() == "ingest.signal.ingested" })]
	if len(signal.GetCorrelationId()) != 36 || signal.GetUserId() != "u-7" {
		t.Errorf("the loop's signal event = %v", signal)
	}
}
