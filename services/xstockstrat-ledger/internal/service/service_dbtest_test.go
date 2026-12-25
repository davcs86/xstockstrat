//go:build dbtest

package service

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/config"
	"github.com/xstockstrat/ledger/internal/dbtls"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/notifier"
	"github.com/xstockstrat/ledger/internal/repository"
)

// ledger.events is append-only and shared: every test scopes its rows by runID, never by sequence.

// dbHarness is the real Server over the real repository and listener, behind a bufconn gRPC server.
type dbHarness struct {
	pool   *pgxpool.Pool
	wire   *wire
	client ledgerv1.LedgerServiceClient
}

func startDB(t *testing.T) *dbHarness {
	t.Helper()
	url := os.Getenv("LEDGER_DB_TEST_URL")
	if url == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("LEDGER_DB_TEST_URL is unset under CI=true; the ledger-db-test job must provide it")
		}
		t.Skip("LEDGER_DB_TEST_URL unset; skipping real-Postgres test")
	}
	poolCfg, err := dbtls.PoolConfig(url, "")
	if err != nil {
		t.Fatalf("dbtls.PoolConfig: %v", err)
	}
	connCfg, err := dbtls.ConnConfig(url, "")
	if err != nil {
		t.Fatalf("dbtls.ConnConfig: %v", err)
	}
	t.Setenv("DB_POOL_MAX", "1")
	pool, err := repository.NewPool(context.Background(), poolCfg)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() {
			pool.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(guard):
			t.Error("pool.Close blocked: a connection was never released")
		}
	})

	resolveTimeoutMs := func() int { return 2000 }
	n := notifier.New(repository.DialListener(connCfg, resolveTimeoutMs), resolveTimeoutMs)
	n.Start(context.Background())
	t.Cleanup(n.Stop)
	export := func(ctx context.Context, q repository.ExportQuery, emit func([]event.Row) error) error {
		return repository.Export(ctx, connCfg, q, emit)
	}
	srv := New(repository.NewEventRepo(pool), export, config.MustSnapshotWatcher("ledger", nil), n, time.Now)
	h := &dbHarness{pool: pool, wire: serve(t, srv)}
	h.client = h.wire.client(t)
	return h
}

// runID stays short: a stream_key over 49 characters fails the insert (NOTIFY channel-name cap).
func runID() string { return uuid.NewString()[:13] }

func (h *dbHarness) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := h.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func (h *dbHarness) storedIDs(t *testing.T, where string, arg any) []string {
	t.Helper()
	rows, err := h.pool.Query(context.Background(), `SELECT event_id::text FROM ledger.events WHERE `+where+` ORDER BY sequence ASC`, arg)
	if err != nil {
		t.Fatalf("read stored ids: %v", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan stored id: %v", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read stored ids: %v", err)
	}
	return ids
}

func (h *dbHarness) mustAppend(t *testing.T, ctx context.Context, req *ledgerv1.AppendEventRequest) *ledgerv1.AppendEventResponse {
	t.Helper()
	resp, err := h.client.AppendEvent(ctx, req)
	if err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	return resp
}

func onKey(streamKey string) func(*ledgerv1.AppendEventRequest) {
	return func(r *ledgerv1.AppendEventRequest) { r.StreamKey = streamKey }
}

func idsOf(events []*ledgerv1.LedgerEvent) []string {
	ids := make([]string, len(events))
	for i, ev := range events {
		ids[i] = ev.GetEventId()
	}
	return ids
}

func TestDB_AppendWhoseCallerGaveUpIsStillStored(t *testing.T) {
	h := startDB(t)
	streamKey := "order:late-" + runID()
	const held = 2 * time.Second

	only, err := h.pool.Acquire(context.Background())
	if err != nil {
		t.Fatalf("hold the only connection: %v", err)
	}
	holding := time.AfterFunc(held, only.Release)
	t.Cleanup(func() {
		if holding.Stop() {
			only.Release()
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err = h.client.AppendEvent(ctx, appendRequest(onKey(streamKey)))
	if elapsed := time.Since(started); elapsed >= held {
		t.Fatalf("the caller waited %s: it did not give up while the connection was held", elapsed)
	}
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("AppendEvent = %v, want DEADLINE_EXCEEDED", err)
	}

	time.Sleep(time.Until(started.Add(held)))
	deadline := time.Now().Add(guard)
	stored := h.count(t, `SELECT count(*) FROM ledger.events WHERE stream_key = $1`, streamKey)
	for stored == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		stored = h.count(t, `SELECT count(*) FROM ledger.events WHERE stream_key = $1`, streamKey)
	}
	if stored != 1 {
		t.Fatalf("rows stored for %s = %d, want 1", streamKey, stored)
	}
}

func TestDB_AppendWithoutAConnectionIsInternal(t *testing.T) {
	h := startDB(t)
	h.pool.Close()
	for name, key := range map[string]string{"plain": "", "idempotent": "k-" + runID()} {
		t.Run(name, func(t *testing.T) {
			_, err := h.client.AppendEvent(testContext(t), appendRequest(onKey("order:"+runID()), func(r *ledgerv1.AppendEventRequest) {
				r.IdempotencyKey = key
			}))
			assertStatus(t, err, codes.Internal, "Internal error: closed pool")
		})
	}
}

func TestDB_RetriedIdempotentAppendStoresOneRow(t *testing.T) {
	h := startDB(t)
	ctx := testContext(t)
	run := runID()
	streamKey := "order:" + run
	withPayload := func(amount float64) *ledgerv1.AppendEventRequest {
		return appendRequest(onKey(streamKey), func(r *ledgerv1.AppendEventRequest) {
			r.IdempotencyKey = "fill:ord-" + run + ":1"
			r.Payload, _ = structpb.NewStruct(map[string]any{"amount": amount})
		})
	}

	first := h.mustAppend(t, ctx, withPayload(500))
	second := h.mustAppend(t, ctx, withPayload(900))
	if second.GetEventId() != first.GetEventId() || second.GetSequence() != first.GetSequence() ||
		!second.GetRecordedAt().AsTime().Equal(first.GetRecordedAt().AsTime()) {
		t.Fatalf("retry response = %v, want the first call's %v", second, first)
	}
	if n := h.count(t, `SELECT count(*) FROM ledger.events WHERE stream_key = $1`, streamKey); n != 1 {
		t.Fatalf("rows stored for the key = %d, want 1", n)
	}
	stored, err := h.client.GetEvent(ctx, &ledgerv1.GetEventRequest{EventId: first.GetEventId()})
	if err != nil {
		t.Fatalf("GetEvent: %v", err)
	}
	if got := stored.GetPayload().GetFields()["amount"].GetNumberValue(); got != 500 || stored.GetSequence() != first.GetSequence() {
		t.Fatalf("stored event = %v, want the first call's payload at sequence %d", stored, first.GetSequence())
	}
}

func TestDB_StreamReplaysThenTailsRealNotifications(t *testing.T) {
	h := startDB(t)
	ctx := testContext(t)
	streamKey := "order:" + runID()
	var want []int64
	for i := range 5 {
		resp := h.mustAppend(t, ctx, appendRequest(onKey(streamKey)))
		if i >= 2 {
			want = append(want, resp.GetSequence())
		}
	}

	stream, err := h.client.StreamEvents(ctx, &ledgerv1.StreamEventsRequest{StreamKey: streamKey, FromSequence: want[0]})
	if err != nil {
		t.Fatalf("StreamEvents: %v", err)
	}
	got := sequencesOf(receive(t, stream, 3))
	want = append(want, h.mustAppend(t, ctx, appendRequest(onKey(streamKey))).GetSequence())
	got = append(got, sequencesOf(receive(t, stream, 1))...)
	if !slices.Equal(got, want) {
		t.Fatalf("delivered %v, want %v: the third to fifth rows then the live sixth, once each", got, want)
	}
}

func TestDB_ExportReturnsOnlyTheCallersRows(t *testing.T) {
	h := startDB(t)
	run := runID()
	streamKey, caller := "export:"+run, "u-7-"+run
	own := asUser(testContext(t), caller)
	want := []string{
		h.mustAppend(t, own, appendRequest(onKey(streamKey))).GetEventId(),
		h.mustAppend(t, asUser(testContext(t), "u-8-"+run), appendRequest(onKey(streamKey))).GetEventId(),
		h.mustAppend(t, own, appendRequest(onKey(streamKey))).GetEventId(),
	}
	want = slices.Delete(want, 1, 2)

	now := time.Now()
	pages, err := export(own, h.client, exportWindow(now.Add(-time.Hour), now.Add(time.Hour)))
	if err != nil {
		t.Fatalf("ExportEvents: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("%d messages, want 1 page", len(pages))
	}
	if got := idsOf(pages[0].GetEvents()); !slices.Equal(got, want) {
		t.Fatalf("exported %v, want the caller's 2 events %v", got, want)
	}
	for _, ev := range pages[0].GetEvents() {
		if ev.GetUserId() != caller {
			t.Fatalf("exported an event owned by %q", ev.GetUserId())
		}
	}
}

func TestDB_TimeBoundsFilterAtTheMillisecond(t *testing.T) {
	h := startDB(t)
	run := runID()
	streamKey, caller := "bounds:"+run, "u-bounds-"+run
	ctx := asUser(testContext(t), caller)
	occurredAt := event.Millis(time.Now().Add(-time.Hour))
	stored := h.mustAppend(t, ctx, appendRequest(onKey(streamKey), func(r *ledgerv1.AppendEventRequest) {
		r.OccurredAt = timestamppb.New(occurredAt)
	})).GetEventId()

	query := func(rng *commonv1.TimeRange) []string {
		t.Helper()
		resp, err := h.client.QueryEvents(ctx, &ledgerv1.QueryEventsRequest{StreamKey: streamKey, TimeRange: rng})
		if err != nil {
			t.Fatalf("QueryEvents: %v", err)
		}
		return idsOf(resp.GetEvents())
	}
	exported := func(start, end time.Time) []string {
		t.Helper()
		pages, err := export(ctx, h.client, exportWindow(start, end))
		if err != nil {
			t.Fatalf("ExportEvents: %v", err)
		}
		var ids []string
		for _, page := range pages {
			ids = append(ids, idsOf(page.GetEvents())...)
		}
		return ids
	}

	if got := query(&commonv1.TimeRange{Start: timestamppb.New(occurredAt.Add(fraction))}); !slices.Equal(got, []string{stored}) {
		t.Errorf("query from T+400µs = %v, want the event at T: the bound is T", got)
	}
	if got := exported(occurredAt.Add(fraction), occurredAt.Add(time.Second)); !slices.Equal(got, []string{stored}) {
		t.Errorf("export from T+400µs = %v, want the event at T: the bound is T", got)
	}
	if got := query(&commonv1.TimeRange{Start: timestamppb.New(occurredAt.Add(time.Millisecond))}); len(got) != 0 {
		t.Errorf("query from T+1ms = %v, want nothing", got)
	}
	if got := exported(occurredAt.Add(time.Millisecond), occurredAt.Add(time.Second)); len(got) != 0 {
		t.Errorf("export from T+1ms = %v, want nothing", got)
	}
	if got := query(&commonv1.TimeRange{End: timestamppb.New(occurredAt.Add(-600 * time.Microsecond))}); len(got) != 0 {
		t.Errorf("query to T-600µs = %v, want nothing: the bound is T-1ms", got)
	}
}

// Three replay batches: the pool's only connection must be free between them.
const paginationRows = 2*event.ReplayBatchSize + 1

func TestDB_TokenWalkAndConcurrentReplaysOnOneConnection(t *testing.T) {
	h := startDB(t)
	run := runID()
	streamKey, owner := "page:"+run, "owner-"+run
	_, err := h.pool.Exec(context.Background(),
		`INSERT INTO ledger.events
		   (event_id, event_type, source_service, stream_key, payload, metadata, occurred_at, recorded_at, user_id)
		 SELECT gen_random_uuid(), 'pagination.seed', 'xstockstrat-test', $1, '{}'::jsonb, '{}'::jsonb, now(), now(),
		        CASE WHEN i % 2 = 0 THEN $2::text ELSE NULL END
		   FROM generate_series(1, $3::int) AS i`, streamKey, owner, paginationRows)
	if err != nil {
		t.Fatalf("seed %d rows: %v", paginationRows, err)
	}
	want := h.storedIDs(t, "stream_key = $1", streamKey)
	if len(want) != paginationRows {
		t.Fatalf("seeded %d rows, want %d", len(want), paginationRows)
	}

	t.Run("the page-token walk returns every row once in sequence order", func(t *testing.T) {
		walk := func(ctx context.Context, ownerOnly bool) (events []*ledgerv1.LedgerEvent, pages int) {
			t.Helper()
			for token := ""; ; pages++ {
				if pages > 10 {
					t.Fatal("the token walk did not end")
				}
				resp, err := h.client.QueryEvents(ctx, &ledgerv1.QueryEventsRequest{
					StreamKey: streamKey, OwnerOnly: ownerOnly, Page: &commonv1.PageRequest{PageSize: event.MaxPageSize, PageToken: token},
				})
				if err != nil {
					t.Fatalf("QueryEvents page %d: %v", pages, err)
				}
				events = append(events, resp.GetEvents()...)
				if token = resp.GetPage().GetNextPageToken(); token == "" {
					return events, pages + 1
				}
			}
		}
		all, pages := walk(testContext(t), false)
		if got := idsOf(all); !slices.Equal(got, want) {
			t.Fatalf("the walk returned %d events, want the %d seeded rows once each in stored order", len(got), len(want))
		}
		if seqs := sequencesOf(all); !slices.IsSorted(seqs) || len(slices.Compact(seqs)) != paginationRows {
			t.Fatal("the walk's sequences are not strictly ascending")
		}
		if pages != 3 {
			t.Fatalf("the walk took %d pages, want 3", pages)
		}

		owned, pages := walk(asUser(testContext(t), owner), true)
		if got, wantOwned := idsOf(owned), h.storedIDs(t, "user_id = $1", owner); !slices.Equal(got, wantOwned) || len(got) != paginationRows/2 {
			t.Fatalf("the owner_only walk returned %d events, want the owner's %d", len(got), len(wantOwned))
		}
		if pages != 1 {
			t.Fatalf("the owner_only walk took %d pages, want 1", pages)
		}
	})

	t.Run("concurrent replays do not starve AppendEvent", func(t *testing.T) {
		const replays = 3
		ctx, cancel := context.WithTimeout(context.Background(), 6*guard)
		defer cancel()
		type result struct {
			ids []string
			err error
		}
		results := make(chan result, replays)
		for range replays {
			go func() {
				stream, err := h.client.StreamEvents(ctx, &ledgerv1.StreamEventsRequest{StreamKey: streamKey})
				if err != nil {
					results <- result{err: err}
					return
				}
				ids := make([]string, 0, paginationRows)
				for len(ids) < paginationRows {
					ev, err := stream.Recv()
					if err != nil {
						results <- result{ids: ids, err: err}
						return
					}
					ids = append(ids, ev.GetEventId())
				}
				results <- result{ids: ids}
			}()
		}

		appendKey := "page-append:" + run
		var slowest time.Duration
		appends := 0
		for finished := 0; finished < replays; {
			started := time.Now()
			h.mustAppend(t, ctx, appendRequest(onKey(appendKey)))
			slowest = max(slowest, time.Since(started))
			appends++
			select {
			case r := <-results:
				if r.err != nil {
					t.Fatalf("replay ended after %d rows: %v", len(r.ids), r.err)
				}
				if !slices.Equal(r.ids, want) {
					t.Fatalf("a replay delivered %d rows, want the %d seeded rows once each in sequence order", len(r.ids), len(want))
				}
				finished++
			case <-time.After(5 * time.Millisecond):
			}
		}
		t.Logf("replay max_append=%s appends=%d", slowest, appends)
		if slowest >= guard {
			t.Fatalf("slowest AppendEvent took %s (ceiling %s)", slowest, guard)
		}
	})
}
