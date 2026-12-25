//go:build dbtest

package repository

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/testdata"
)

type appendResult struct {
	eventID  string
	sequence int64
	err      error
}

func appendWithin(t *testing.T, repo *EventRepo, in AppendInput) appendResult {
	t.Helper()
	done := make(chan appendResult, 1)
	go func() {
		eventID, sequence, _, err := repo.Append(context.Background(), in)
		done <- appendResult{eventID, sequence, err}
	}()
	select {
	case r := <-done:
		return r
	case <-time.After(guard):
		t.Fatalf("Append did not return within %s on a one-connection pool", guard)
		return appendResult{}
	}
}

func TestAppend_IdempotentKeyStoresOnce(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	run := runID()
	streamKey, key := "order:idem-"+run, "idem-"+run

	first := appendInput(newRow(streamKey, func(r *event.Row) { r.Payload = json.RawMessage(`{"attempt":1}`) }))
	first.IdempotencyKey = key
	retry := appendInput(newRow(streamKey, func(r *event.Row) { r.Payload = json.RawMessage(`{"attempt":2}`) }))
	retry.IdempotencyKey = key

	stored := appendWithin(t, repo, first)
	if stored.err != nil {
		t.Fatalf("first Append: %v", stored.err)
	}
	again := appendWithin(t, repo, retry)
	if again.err != nil {
		t.Fatalf("retried Append: %v", again.err)
	}
	if stored.eventID != first.EventID {
		t.Fatalf("first Append event_id = %s, want its own %s", stored.eventID, first.EventID)
	}
	if again.eventID != stored.eventID || again.sequence != stored.sequence {
		t.Fatalf("retry = (%s, %d), want the stored event (%s, %d)", again.eventID, again.sequence, stored.eventID, stored.sequence)
	}
	if n := count(t, pool, `SELECT count(*) FROM ledger.events WHERE stream_key = $1`, streamKey); n != 1 {
		t.Fatalf("event rows = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM ledger.idempotency_keys WHERE idempotency_key = $1`, key); n != 1 {
		t.Fatalf("key rows = %d, want 1", n)
	}
	row, err := repo.Get(context.Background(), stored.eventID)
	if err != nil || row == nil {
		t.Fatalf("Get stored event: (%v, %v)", row, err)
	}
	var payload map[string]int
	if err := json.Unmarshal(row.Payload, &payload); err != nil || payload["attempt"] != 1 {
		t.Fatalf("stored payload = %s, want the first attempt's", row.Payload)
	}
}

func walk(t *testing.T, repo *EventRepo, f QueryFilter) (all []event.Row, pages int) {
	t.Helper()
	for {
		pages++
		if pages > 10 {
			t.Fatal("token walk did not terminate")
		}
		rows, err := repo.Query(context.Background(), f)
		if err != nil {
			t.Fatalf("Query page %d: %v", pages, err)
		}
		if len(rows) > f.Limit+1 {
			t.Fatalf("page %d holds %d rows, want at most limit+1 = %d", pages, len(rows), f.Limit+1)
		}
		if len(rows) <= f.Limit {
			return append(all, rows...), pages
		}
		all = append(all, rows[:f.Limit]...)
		f.AfterSequence = &all[len(all)-1].Sequence
	}
}

func TestQuery_KeysetWalkReturnsEachRowOnce(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	run := runID()
	streamKey, owner := "order:walk-"+run, "owner-"+run

	var want, wantOwned []string
	for i := range 5 {
		row := newRow(streamKey)
		if i%2 == 0 {
			row.UserID = &owner
			wantOwned = append(wantOwned, row.EventID)
		}
		mustAppend(t, repo, appendInput(row))
		want = append(want, row.EventID)
	}

	all, pages := walk(t, repo, QueryFilter{StreamKey: streamKey, Limit: 2})
	if got := rowIDs(all); !slices.Equal(got, want) {
		t.Fatalf("walk ids = %v, want %v", got, want)
	}
	if pages != 3 {
		t.Fatalf("walk took %d pages, want 3", pages)
	}
	assertAscending(t, all)

	owned, _ := walk(t, repo, QueryFilter{StreamKey: streamKey, OwnerOnly: true, CallerUserID: owner, Limit: 2})
	if got := rowIDs(owned); !slices.Equal(got, wantOwned) {
		t.Fatalf("owner_only walk ids = %v, want %v", got, wantOwned)
	}
	for _, r := range owned {
		if r.UserID == nil || *r.UserID != owner {
			t.Fatalf("owner_only returned a row owned by %v", r.UserID)
		}
	}

	nobody, _ := walk(t, repo, QueryFilter{StreamKey: streamKey, OwnerOnly: true, Limit: 2})
	if len(nobody) != 0 {
		t.Fatalf("owner_only with an empty caller returned %d rows, want 0", len(nobody))
	}

	from, _ := walk(t, repo, QueryFilter{StreamKey: streamKey, FromSequence: all[3].Sequence, Limit: 2})
	if got := rowIDs(from); !slices.Equal(got, want[3:]) {
		t.Fatalf("from_sequence ids = %v, want %v", got, want[3:])
	}
}

func TestGet_UnknownAndMalformedID(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	ctx := context.Background()

	row, err := repo.Get(ctx, uuid.NewString())
	if err != nil || row != nil {
		t.Fatalf("Get(unknown uuid) = (%v, %v), want (nil, nil)", row, err)
	}
	row, err = repo.Get(ctx, "not-a-uuid")
	if err == nil || row != nil {
		t.Fatalf("Get(not-a-uuid) = (%v, %v), want an error", row, err)
	}
	if _, err := repo.MaxSequence(ctx); err != nil {
		t.Fatalf("the pooled connection is unusable after a malformed id: %v", err)
	}
}

func TestReplayBatch_FiltersAndBounds(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	ctx := context.Background()
	streamKey := "order:replay-" + runID()

	var rows []event.Row
	for i := range 3 {
		row := newRow(streamKey)
		if i == 1 {
			row.EventType = otherEventType
		}
		_, row.Sequence = mustAppend(t, repo, appendInput(row))
		rows = append(rows, row)
	}
	bound, err := repo.MaxSequence(ctx)
	if err != nil {
		t.Fatalf("MaxSequence: %v", err)
	}
	if bound < rows[2].Sequence {
		t.Fatalf("MaxSequence = %d, below the row just stored at %d", bound, rows[2].Sequence)
	}

	cases := []struct {
		name         string
		eventType    string
		after, bound int64
		want         []string
	}{
		{name: "any type", after: 0, bound: bound, want: rowIDs(rows)},
		{name: "one type", eventType: otherEventType, after: 0, bound: bound, want: rowIDs(rows[1:2])},
		{name: "after is exclusive, bound inclusive", after: rows[0].Sequence, bound: rows[1].Sequence, want: rowIDs(rows[1:2])},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.ReplayBatch(ctx, streamKey, tc.eventType, tc.after, tc.bound, event.ReplayBatchSize)
			if err != nil {
				t.Fatalf("ReplayBatch: %v", err)
			}
			if ids := rowIDs(got); !slices.Equal(ids, tc.want) {
				t.Fatalf("ReplayBatch ids = %v, want %v", ids, tc.want)
			}
		})
	}
}

func replayAll(repo *EventRepo, streamKey string) ([]string, error) {
	ctx := context.Background()
	bound, err := repo.MaxSequence(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	after := int64(0)
	for {
		rows, err := repo.ReplayBatch(ctx, streamKey, "", after, bound, event.ReplayBatchSize)
		if err != nil {
			return nil, err
		}
		ids = append(ids, rowIDs(rows)...)
		if len(rows) < event.ReplayBatchSize {
			return ids, nil
		}
		after = rows[len(rows)-1].Sequence
	}
}

func TestReplayBatch_ConcurrentWalksDoNotStarveAppend(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	run := runID()
	streamKey, appendKey := "replay:"+run, "replay-append:"+run
	const n = 2*event.ReplayBatchSize + 500
	seedBulk(t, pool, streamKey, "", n)
	want := storedIDs(t, pool, streamKey)
	if len(want) != n {
		t.Fatalf("seeded %d rows, want %d", len(want), n)
	}

	type walkResult struct {
		ids []string
		err error
	}
	const walkers = 3
	results := make(chan walkResult, walkers)
	for range walkers {
		go func() {
			ids, err := replayAll(repo, streamKey)
			results <- walkResult{ids, err}
		}()
	}

	var finished []walkResult
	var slowest time.Duration
	appends := 0
	deadline := time.Now().Add(6 * guard)
	for len(finished) < walkers {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d replays finished before the deadline", len(finished), walkers)
		}
		start := time.Now()
		mustAppend(t, repo, appendInput(newRow(appendKey)))
		slowest = max(slowest, time.Since(start))
		appends++
		select {
		case r := <-results:
			finished = append(finished, r)
		default:
		}
	}

	for i, r := range finished {
		if r.err != nil {
			t.Fatalf("replay %d: %v", i, r.err)
		}
		if !slices.Equal(r.ids, want) {
			t.Fatalf("replay %d delivered %d rows, want the %d seeded rows once each in sequence order", i, len(r.ids), n)
		}
	}
	t.Logf("replay max_append=%s appends=%d", slowest, appends)
	if slowest >= guard {
		t.Fatalf("slowest Append took %s (ceiling %s)", slowest, guard)
	}
}

func TestAppend_AbandonedCallerStillStored(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	streamKey := "order:late-" + runID()

	held, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatalf("hold the only connection: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, _, _, err := repo.Append(ctx, appendInput(newRow(streamKey)))
		done <- err
	}()
	time.Sleep(2 * time.Second)
	if ctx.Err() == nil {
		t.Fatal("the caller's context has not expired yet")
	}
	held.Release()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Append after its caller gave up: %v", err)
		}
	case <-time.After(guard):
		t.Fatal("Append never returned after the connection was released")
	}
	if n := count(t, pool, `SELECT count(*) FROM ledger.events WHERE stream_key = $1`, streamKey); n != 1 {
		t.Fatalf("rows stored for %s = %d, want 1", streamKey, n)
	}
}

func TestReads_StopWaitingForAConnectionWhenTheCallerGivesUp(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	held, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatalf("hold the only connection: %v", err)
	}
	defer held.Release()

	reads := map[string]func(ctx context.Context) error{
		"Query":       func(ctx context.Context) error { _, err := repo.Query(ctx, QueryFilter{Limit: 1}); return err },
		"Get":         func(ctx context.Context) error { _, err := repo.Get(ctx, uuid.NewString()); return err },
		"MaxSequence": func(ctx context.Context) error { _, err := repo.MaxSequence(ctx); return err },
		"ReplayBatch": func(ctx context.Context) error { _, err := repo.ReplayBatch(ctx, "", "", 0, 0, 1); return err },
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			if err := read(ctx); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("%s while the pool is exhausted = %v, want context.DeadlineExceeded", name, err)
			}
		})
	}
}

func TestAppend_RoundTripsTimestampsAndPayload(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	run := runID()
	occurredAt := time.Date(2026, 10, 21, 12, 0, 0, 123_000_000, time.UTC)
	recordedAt := event.Millis(time.Now())

	cases := map[string]json.RawMessage{
		"nested objects":         json.RawMessage(nestedPayload),
		"over the NOTIFY cutoff": testdata.LargePayload,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			in := appendInput(newRow("order:roundtrip-"+run, ownedBy(ownerUserID), func(r *event.Row) {
				correlation := correlationID
				r.CorrelationID = &correlation
				r.Payload = payload
				r.Metadata = json.RawMessage(brokerMetadata)
				r.OccurredAt = occurredAt
				r.RecordedAt = recordedAt
			}))
			eventID, sequence, returnedAt, err := repo.Append(context.Background(), in)
			if err != nil {
				t.Fatalf("Append: %v", err)
			}
			if eventID != in.EventID || !returnedAt.Equal(recordedAt) {
				t.Fatalf("Append = (%s, %v), want (%s, %v)", eventID, returnedAt, in.EventID, recordedAt)
			}

			row, err := repo.Get(context.Background(), eventID)
			if err != nil || row == nil {
				t.Fatalf("Get: (%v, %v)", row, err)
			}
			if row.Sequence != sequence || row.EventType != in.EventType || row.SourceService != in.SourceService || row.StreamKey != in.StreamKey {
				t.Fatalf("stored row = %+v, want the appended event at sequence %d", row, sequence)
			}
			if row.CorrelationID == nil || *row.CorrelationID != correlationID || row.UserID == nil || *row.UserID != ownerUserID {
				t.Fatalf("stored correlation_id/user_id = %v/%v, want %s/%s", row.CorrelationID, row.UserID, correlationID, ownerUserID)
			}
			for column, pair := range map[string][2]time.Time{"occurred_at": {row.OccurredAt, occurredAt}, "recorded_at": {row.RecordedAt, recordedAt}} {
				if !pair[0].Equal(pair[1]) || pair[0].Nanosecond()%int(time.Millisecond) != 0 {
					t.Fatalf("stored %s = %s, want %s with no sub-millisecond digits", column, pair[0].Format(time.RFC3339Nano), pair[1].Format(time.RFC3339Nano))
				}
			}

			got, err := event.ToProto(*row)
			if err != nil {
				t.Fatalf("event.ToProto: %v", err)
			}
			want := &structpb.Struct{}
			if err := protojson.Unmarshal(payload, want); err != nil {
				t.Fatalf("decode the expected payload: %v", err)
			}
			if !proto.Equal(got.GetPayload(), want) {
				t.Fatalf("payload did not round-trip through JSONB: got %v", got.GetPayload())
			}
			var wantMetadata map[string]string
			if err := json.Unmarshal([]byte(brokerMetadata), &wantMetadata); err != nil {
				t.Fatalf("decode the expected metadata: %v", err)
			}
			if !maps.Equal(got.GetMetadata(), wantMetadata) {
				t.Fatalf("metadata = %v, want %v", got.GetMetadata(), wantMetadata)
			}
		})
	}
}
