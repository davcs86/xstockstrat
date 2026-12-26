package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/repository"
)

// The largest seconds value a JavaScript Date holds is 8640000000000: one more read as Invalid Date.
const beyondDateRange = 8640000000001

var (
	// instant is millisecond-exact; fraction is the digits under the millisecond a request adds to it.
	instant     = time.Date(2026, 6, 12, 11, 51, 55, 250_000_000, time.UTC)
	fraction    = 400 * time.Microsecond
	recordedNow = event.Millis(fixedNow)
)

func appendRequest(overrides ...func(*ledgerv1.AppendEventRequest)) *ledgerv1.AppendEventRequest {
	req := &ledgerv1.AppendEventRequest{EventType: "order.filled", SourceService: "xstockstrat-trading", StreamKey: "order:1"}
	for _, override := range overrides {
		override(req)
	}
	return req
}

func TestAppendEvent_RetriedKeyReturnsTheStoredEvent(t *testing.T) {
	h := start(t, setup{})
	ctx := testContext(t)
	logs := captureLogs(t)
	withKey := func(amount float64) *ledgerv1.AppendEventRequest {
		return appendRequest(func(r *ledgerv1.AppendEventRequest) {
			r.IdempotencyKey = "fill:ord-1:1"
			r.Payload, _ = structpb.NewStruct(map[string]any{"amount": amount})
		})
	}

	first, err := h.client.AppendEvent(ctx, withKey(500))
	if err != nil {
		t.Fatalf("first AppendEvent: %v", err)
	}
	if first.GetSequence() != 41 || first.GetEventId() == "" {
		t.Fatalf("first response = %v, want a server event id at sequence 41", first)
	}
	second, err := h.client.AppendEvent(ctx, withKey(900))
	if err != nil {
		t.Fatalf("second AppendEvent: %v", err)
	}
	if second.GetEventId() != first.GetEventId() || second.GetSequence() != 41 || !second.GetRecordedAt().AsTime().Equal(first.GetRecordedAt().AsTime()) {
		t.Fatalf("retry response = %v, want the first call's %v", second, first)
	}

	rec := logs.one(t, "appendEvent deduplicated")
	want := map[string]any{"idempotencyKey": "fill:ord-1:1", "eventId": first.GetEventId(), "streamKey": "order:1"}
	if rec.level != slog.LevelInfo || !mapsEqual(rec.attrs, want) {
		t.Fatalf("dedup log = %v %v, want INFO %v", rec.level, rec.attrs, want)
	}
}

func mapsEqual(got, want map[string]any) bool {
	if len(got) != len(want) {
		return false
	}
	for k, v := range want {
		if got[k] != v {
			return false
		}
	}
	return true
}

func TestAppendEvent_OwnerPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name      string
		requested string
		headers   []string
		want      string
	}{
		{name: "the x-user-id metadata owns the event when the request names nobody", headers: []string{"u-7"}, want: "u-7"},
		{name: "the request user_id wins over the metadata", requested: "u-42", headers: []string{"u-7"}, want: "u-42"},
		{name: "neither stores no owner", want: ""},
		{name: "an empty metadata value stores no owner", headers: []string{""}, want: ""},
		{name: "repeated metadata values arrive as one comma-joined value", headers: []string{"u-7", "u-8"}, want: "u-7, u-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{})
			ctx := testContext(t)
			if tc.headers != nil {
				md := metadata.MD{}
				md.Append("x-user-id", tc.headers...)
				ctx = metadata.NewOutgoingContext(ctx, md)
			}
			_, err := h.client.AppendEvent(ctx, appendRequest(func(r *ledgerv1.AppendEventRequest) { r.UserId = tc.requested }))
			if err != nil {
				t.Fatalf("AppendEvent: %v", err)
			}
			if got := h.repo.appended(t).UserID; got != tc.want {
				t.Fatalf("stored owner = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAppendEvent_Timestamps(t *testing.T) {
	for _, tc := range []struct {
		name       string
		occurredAt *timestamppb.Timestamp
		want       time.Time
	}{
		{name: "an absent occurred_at is the recorded time", want: recordedNow},
		{name: "an occurred_at outside the Date range is the recorded time", occurredAt: &timestamppb.Timestamp{Seconds: beyondDateRange}, want: recordedNow},
		{name: "a given occurred_at is kept", occurredAt: timestamppb.New(instant), want: instant},
		{name: "a given occurred_at loses its digits under the millisecond", occurredAt: timestamppb.New(instant.Add(fraction)), want: instant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{})
			h.repo.storedFraction = fraction
			resp, err := h.client.AppendEvent(testContext(t), appendRequest(func(r *ledgerv1.AppendEventRequest) { r.OccurredAt = tc.occurredAt }))
			if err != nil {
				t.Fatalf("AppendEvent: %v", err)
			}
			in := h.repo.appended(t)
			if !in.OccurredAt.Equal(tc.want) {
				t.Errorf("bound occurred_at = %s, want %s", in.OccurredAt.Format(time.RFC3339Nano), tc.want.Format(time.RFC3339Nano))
			}
			if !in.RecordedAt.Equal(recordedNow) {
				t.Errorf("bound recorded_at = %s, want the server clock at the millisecond %s", in.RecordedAt.Format(time.RFC3339Nano), recordedNow.Format(time.RFC3339Nano))
			}
			for name, bound := range map[string]time.Time{"occurred_at": in.OccurredAt, "recorded_at": in.RecordedAt} {
				if bound.Nanosecond()%int(time.Millisecond) != 0 {
					t.Errorf("bound %s = %s has digits under the millisecond", name, bound.Format(time.RFC3339Nano))
				}
			}
			if got := resp.GetRecordedAt().AsTime(); !got.Equal(recordedNow) {
				t.Errorf("response recorded_at = %s, want %s", got.Format(time.RFC3339Nano), recordedNow.Format(time.RFC3339Nano))
			}
		})
	}
}

func TestAppendEvent_BindsTheRequestAndReturnsTheStoredEvent(t *testing.T) {
	h := start(t, setup{})
	payload, err := structpb.NewStruct(map[string]any{"amount": 500, "legs": []any{"a", nil}})
	if err != nil {
		t.Fatalf("payload: %v", err)
	}
	resp, err := h.client.AppendEvent(testContext(t), &ledgerv1.AppendEventRequest{
		EventType: "order.filled", SourceService: "xstockstrat-trading", CorrelationId: "corr-42", StreamKey: "order:1",
		Payload: payload, Metadata: map[string]string{"broker": "alpaca"}, IdempotencyKey: "k-1",
	})
	if err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	in := h.repo.appended(t)
	id, err := uuid.Parse(in.EventID)
	if err != nil || id.Version() != 4 {
		t.Fatalf("bound event_id = %q, want a version 4 UUID", in.EventID)
	}
	if !in.OccurredAt.Equal(recordedNow) || !in.RecordedAt.Equal(recordedNow) {
		t.Fatalf("bound times = %s and %s, want %s", in.OccurredAt, in.RecordedAt, recordedNow)
	}
	in.EventID, in.OccurredAt, in.RecordedAt = "", time.Time{}, time.Time{}
	want := repository.AppendInput{
		EventType: "order.filled", SourceService: "xstockstrat-trading", CorrelationID: "corr-42", StreamKey: "order:1",
		PayloadJSON: `{"amount":500,"legs":["a",null]}`, MetadataJSON: `{"broker":"alpaca"}`, IdempotencyKey: "k-1",
	}
	if in != want {
		t.Fatalf("bound input = %+v, want %+v", in, want)
	}
	if resp.GetEventId() != id.String() || resp.GetSequence() != 41 {
		t.Fatalf("response = %v, want event %s at sequence 41", resp, id)
	}
}

func TestAppendEvent_AbsentPayloadAndMetadataAreEmptyObjects(t *testing.T) {
	h := start(t, setup{})
	if _, err := h.client.AppendEvent(testContext(t), appendRequest()); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	if in := h.repo.appended(t); in.PayloadJSON != "{}" || in.MetadataJSON != "{}" {
		t.Fatalf("bound payload %q and metadata %q, want {} and {}", in.PayloadJSON, in.MetadataJSON)
	}
}

func TestAppendEvent_DatabaseFailureIsInternal(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail error
		text string
	}{
		{name: "a server error carries its primary message", fail: &pgconn.PgError{Code: "23514", Message: "new row violates check constraint", Detail: "not sent"}, text: "new row violates check constraint"},
		{name: "a driver error carries its own text", fail: errors.New("insert failed"), text: "insert failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{})
			h.repo.fail = tc.fail
			logs := captureLogs(t)
			_, err := h.client.AppendEvent(testContext(t), appendRequest())
			assertStatus(t, err, codes.Internal, "Internal error: "+tc.text)

			rec := logs.one(t, "appendEvent failed")
			want := map[string]any{"error": tc.text, "streamKey": "order:1"}
			if rec.level != slog.LevelError || !mapsEqual(rec.attrs, want) {
				t.Fatalf("failure log = %v %v, want ERROR %v", rec.level, rec.attrs, want)
			}
		})
	}
}

func TestAppendEvent_KeyWithoutItsEventIsInternal(t *testing.T) {
	h := start(t, setup{})
	ctx := testContext(t)
	withKey := appendRequest(func(r *ledgerv1.AppendEventRequest) { r.IdempotencyKey = "k-1" })
	if _, err := h.client.AppendEvent(ctx, withKey); err != nil {
		t.Fatalf("first AppendEvent: %v", err)
	}
	h.repo.lookupMiss = true
	_, err := h.client.AppendEvent(ctx, withKey)
	assertStatus(t, err, codes.Internal, "idempotency key present but its event was not found")
}

func queryRequest(overrides ...func(*ledgerv1.QueryEventsRequest)) *ledgerv1.QueryEventsRequest {
	req := &ledgerv1.QueryEventsRequest{}
	for _, override := range overrides {
		override(req)
	}
	return req
}

func page(size int32, token string) func(*ledgerv1.QueryEventsRequest) {
	return func(r *ledgerv1.QueryEventsRequest) { r.Page = &commonv1.PageRequest{PageSize: size, PageToken: token} }
}

func TestQueryEvents_PagesBySequenceToken(t *testing.T) {
	onA := func(r *ledgerv1.QueryEventsRequest) { r.StreamKey = "order:a" }
	// 9 is the walk across a digit boundary: the token is a number, never compared as text.
	for _, first := range []int64{10, 9} {
		t.Run("from "+itoa(first), func(t *testing.T) {
			rows := append(rowsBetween(first, first+2, onStream("order:a")), row(first+3, onStream("order:b")))
			h := start(t, setup{rows: rows})
			ctx := testContext(t)

			head, err := h.client.QueryEvents(ctx, queryRequest(onA, page(2, "")))
			if err != nil {
				t.Fatalf("first page: %v", err)
			}
			if got := sequencesOf(head.GetEvents()); !slices.Equal(got, []int64{first, first + 1}) {
				t.Fatalf("first page sequences = %v, want [%d %d]", got, first, first+1)
			}
			if head.GetPage().GetNextPageToken() != itoa(first+1) || head.GetPage().GetTotalCount() != 2 {
				t.Fatalf("first page = %v, want next_page_token %d and total_count 2", head.GetPage(), first+1)
			}

			last, err := h.client.QueryEvents(ctx, queryRequest(onA, page(2, head.GetPage().GetNextPageToken())))
			if err != nil {
				t.Fatalf("last page: %v", err)
			}
			if got := sequencesOf(last.GetEvents()); !slices.Equal(got, []int64{first + 2}) {
				t.Fatalf("last page sequences = %v, want [%d]", got, first+2)
			}
			if last.GetPage().GetNextPageToken() != "" || last.GetPage().GetTotalCount() != 1 {
				t.Fatalf("last page = %v, want an empty next_page_token and total_count 1", last.GetPage())
			}
		})
	}
}

func TestQueryEvents_NoFilterReturnsEveryEvent(t *testing.T) {
	h := start(t, setup{rows: []event.Row{row(1, onStream("order:a"), ownedBy("u-a")), row(2, onStream("order:b"))}})
	resp, err := h.client.QueryEvents(asUser(testContext(t), "u-a"), queryRequest(page(100, "")))
	if err != nil {
		t.Fatalf("QueryEvents: %v", err)
	}
	if got := sequencesOf(resp.GetEvents()); !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("sequences = %v, want [1 2]", got)
	}
	if resp.GetPage().GetNextPageToken() != "" || resp.GetPage().GetTotalCount() != 2 {
		t.Fatalf("page = %v, want no next_page_token and total_count 2", resp.GetPage())
	}
}

func TestQueryEvents_ExactlyFullLastPageHasNoToken(t *testing.T) {
	h := start(t, setup{rows: rowsBetween(1, 2)})
	resp, err := h.client.QueryEvents(testContext(t), queryRequest(page(2, "")))
	if err != nil {
		t.Fatalf("QueryEvents: %v", err)
	}
	if len(resp.GetEvents()) != 2 || resp.GetPage().GetNextPageToken() != "" {
		t.Fatalf("%d events with token %q, want 2 and no token", len(resp.GetEvents()), resp.GetPage().GetNextPageToken())
	}
}

func TestQueryEvents_PageSizeDefaultsAndIsCapped(t *testing.T) {
	for _, tc := range []struct {
		name    string
		request *ledgerv1.QueryEventsRequest
		want    int
	}{
		{name: "no page", request: queryRequest(), want: 100},
		{name: "page_size 0", request: queryRequest(page(0, "")), want: 100},
		{name: "page_size 10", request: queryRequest(page(10, "")), want: 10},
		{name: "page_size 1000000", request: queryRequest(page(1_000_000, "")), want: 1000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{rows: rowsBetween(1, 1200)})
			resp, err := h.client.QueryEvents(testContext(t), tc.request)
			if err != nil {
				t.Fatalf("QueryEvents: %v", err)
			}
			if got := h.repo.queried(t).Limit; got != tc.want {
				t.Fatalf("repository page size = %d, want %d", got, tc.want)
			}
			first := sequencesOf(resp.GetEvents())
			if len(first) != tc.want || first[0] != 1 || !slices.IsSorted(first) {
				t.Fatalf("%d events starting at %d, want the oldest %d in sequence order", len(first), first[0], tc.want)
			}
			if resp.GetPage().GetNextPageToken() != itoa(int64(tc.want)) || int(resp.GetPage().GetTotalCount()) != tc.want {
				t.Fatalf("page = %v, want next_page_token %d and total_count %d", resp.GetPage(), tc.want, tc.want)
			}
		})
	}
}

func TestQueryEvents_BadPageTokenIsInvalidArgumentWithoutAQuery(t *testing.T) {
	for _, bad := range []string{"abc", "-1", "9223372036854775808", "0b9c6f1e-2d3a-4b5c-8d7e-1f2a3b4c5d6e"} {
		t.Run(bad, func(t *testing.T) {
			h := start(t, setup{rows: rowsBetween(1, 1)})
			_, err := h.client.QueryEvents(testContext(t), queryRequest(page(10, bad)))
			assertStatus(t, err, codes.InvalidArgument, "invalid page_token")
			if n := h.repo.calls(); n != 0 {
				t.Fatalf("the repository was called %d times, want 0", n)
			}
		})
	}
}

func TestQueryEvents_FiltersReachTheRepository(t *testing.T) {
	h := start(t, setup{})
	_, err := h.client.QueryEvents(asUser(testContext(t), "u-a"), &ledgerv1.QueryEventsRequest{
		StreamKey: "order:1", EventType: "order.filled", SourceService: "xstockstrat-trading", FromSequence: 7,
	})
	if err != nil {
		t.Fatalf("QueryEvents: %v", err)
	}
	got := h.repo.queried(t)
	if got.StreamKey != "order:1" || got.EventType != "order.filled" || got.SourceService != "xstockstrat-trading" || got.FromSequence != 7 {
		t.Fatalf("filter = %+v, want the four request filters", got)
	}
	if got.OwnerOnly || got.CallerUserID != "" || got.AfterSequence != nil || got.OccurredFrom != nil || got.OccurredTo != nil {
		t.Fatalf("filter = %+v, want no owner, token or time condition", got)
	}
}

func TestQueryEvents_OwnerOnlyScopesToTheCaller(t *testing.T) {
	rows := []event.Row{row(1, ownedBy("u-a")), row(2), row(3, ownedBy("u-b")), row(4, ownedBy("u-a"))}
	for _, tc := range []struct {
		name   string
		caller string
		want   []int64
	}{
		{name: "the caller's rows only", caller: "u-a", want: []int64{1, 4}},
		{name: "no caller matches nothing", caller: "", want: []int64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{rows: rows})
			ctx := testContext(t)
			if tc.caller != "" {
				ctx = asUser(ctx, tc.caller)
			}
			resp, err := h.client.QueryEvents(ctx, queryRequest(func(r *ledgerv1.QueryEventsRequest) { r.OwnerOnly = true }))
			if err != nil {
				t.Fatalf("QueryEvents: %v", err)
			}
			if got := h.repo.queried(t); !got.OwnerOnly || got.CallerUserID != tc.caller {
				t.Fatalf("filter = %+v, want owner_only for caller %q", got, tc.caller)
			}
			if got := sequencesOf(resp.GetEvents()); !slices.Equal(got, tc.want) {
				t.Fatalf("sequences = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestQueryEvents_OwnerOnlyComposesWithAPageToken(t *testing.T) {
	h := start(t, setup{rows: rowsBetween(9, 12, ownedBy("u-a"))})
	resp, err := h.client.QueryEvents(asUser(testContext(t), "u-a"), queryRequest(page(10, "10"), func(r *ledgerv1.QueryEventsRequest) { r.OwnerOnly = true }))
	if err != nil {
		t.Fatalf("QueryEvents: %v", err)
	}
	got := h.repo.queried(t)
	if !got.OwnerOnly || got.CallerUserID != "u-a" || got.AfterSequence == nil || *got.AfterSequence != 10 || got.Limit != 10 {
		t.Fatalf("filter = %+v, want owner u-a after sequence 10 with page size 10", got)
	}
	if seqs := sequencesOf(resp.GetEvents()); !slices.Equal(seqs, []int64{11, 12}) {
		t.Fatalf("sequences = %v, want [11 12]", seqs)
	}
}

func TestQueryEvents_TimeRangeIsBoundAtTheMillisecond(t *testing.T) {
	later := instant.Add(time.Second)
	for _, tc := range []struct {
		name     string
		rng      *commonv1.TimeRange
		from, to *time.Time
	}{
		{name: "no time_range binds nothing"},
		{name: "an empty time_range binds nothing", rng: &commonv1.TimeRange{}},
		{
			name: "both bounds lose their digits under the millisecond",
			rng:  &commonv1.TimeRange{Start: timestamppb.New(instant.Add(fraction)), End: timestamppb.New(later.Add(fraction))},
			from: &instant, to: &later,
		},
		{name: "only end binds one bound", rng: &commonv1.TimeRange{End: timestamppb.New(later.Add(fraction))}, to: &later},
		{name: "only start binds one bound", rng: &commonv1.TimeRange{Start: timestamppb.New(instant)}, from: &instant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{})
			_, err := h.client.QueryEvents(testContext(t), queryRequest(func(r *ledgerv1.QueryEventsRequest) { r.TimeRange = tc.rng }))
			if err != nil {
				t.Fatalf("QueryEvents: %v", err)
			}
			got := h.repo.queried(t)
			for name, pair := range map[string][2]*time.Time{"start": {got.OccurredFrom, tc.from}, "end": {got.OccurredTo, tc.to}} {
				bound, want := pair[0], pair[1]
				if (bound == nil) != (want == nil) || (bound != nil && !bound.Equal(*want)) {
					t.Errorf("bound %s = %v, want %v", name, bound, want)
				}
			}
		})
	}
}

func TestQueryEvents_TimeRangeOutsideTheDateRangeIsInternalWithoutAQuery(t *testing.T) {
	outside := &timestamppb.Timestamp{Seconds: beyondDateRange}
	for name, rng := range map[string]*commonv1.TimeRange{
		"start": {Start: outside},
		"end":   {Start: timestamppb.New(instant), End: outside},
	} {
		t.Run(name, func(t *testing.T) {
			h := start(t, setup{rows: rowsBetween(1, 1)})
			_, err := h.client.QueryEvents(testContext(t), queryRequest(func(r *ledgerv1.QueryEventsRequest) { r.TimeRange = rng }))
			assertStatus(t, err, codes.Internal, "time_range."+name+" is outside the supported range")
			if n := h.repo.calls(); n != 0 {
				t.Fatalf("the repository was called %d times, want 0", n)
			}
		})
	}
}

func TestQueryEvents_FailureIsInternalWithTheBareText(t *testing.T) {
	t.Run("a database failure", func(t *testing.T) {
		h := start(t, setup{})
		h.repo.fail = &pgconn.PgError{Code: "22P02", Message: `invalid input syntax for type bigint: "x"`}
		_, err := h.client.QueryEvents(testContext(t), queryRequest())
		assertStatus(t, err, codes.Internal, `invalid input syntax for type bigint: "x"`)
	})
	t.Run("a stored row that cannot be converted", func(t *testing.T) {
		h := start(t, setup{rows: []event.Row{row(1, func(r *event.Row) { r.Payload = []byte(`[1]`) })}})
		_, err := h.client.QueryEvents(testContext(t), queryRequest())
		if status.Code(err) != codes.Internal {
			t.Fatalf("error = %v, want INTERNAL", err)
		}
	})
}

func TestGetEvent(t *testing.T) {
	const unknown = "00000000-0000-4000-8000-000000000000"
	stored := row(10, ownedBy("u-7"), func(r *event.Row) {
		r.Payload = []byte(`{"qty":1}`)
		r.Metadata = []byte(`{"broker":"alpaca"}`)
	})
	t.Run("returns the stored event", func(t *testing.T) {
		h := start(t, setup{rows: []event.Row{stored}})
		got, err := h.client.GetEvent(testContext(t), &ledgerv1.GetEventRequest{EventId: stored.EventID})
		if err != nil {
			t.Fatalf("GetEvent: %v", err)
		}
		if got.GetEventId() != stored.EventID || got.GetSequence() != 10 || got.GetUserId() != "u-7" ||
			got.GetPayload().GetFields()["qty"].GetNumberValue() != 1 || got.GetMetadata()["broker"] != "alpaca" ||
			!got.GetOccurredAt().AsTime().Equal(stored.OccurredAt) {
			t.Fatalf("event = %v, want the stored row %+v", got, stored)
		}
	})
	t.Run("an unknown id is NOT_FOUND", func(t *testing.T) {
		h := start(t, setup{rows: []event.Row{stored}})
		_, err := h.client.GetEvent(testContext(t), &ledgerv1.GetEventRequest{EventId: unknown})
		assertStatus(t, err, codes.NotFound, "Event "+unknown+" not found")
	})
	t.Run("a database failure is INTERNAL with the bare text", func(t *testing.T) {
		h := start(t, setup{})
		h.repo.fail = &pgconn.PgError{Code: "22P02", Message: `invalid input syntax for type uuid: "not-a-uuid"`}
		_, err := h.client.GetEvent(testContext(t), &ledgerv1.GetEventRequest{EventId: "not-a-uuid"})
		assertStatus(t, err, codes.Internal, `invalid input syntax for type uuid: "not-a-uuid"`)
	})
}

// A handler that waited on its caller's context reports that context's status, not INTERNAL.
func TestReads_CallerGoneKeepsItsOwnStatus(t *testing.T) {
	repo := newFakeRepo()
	repo.fail = context.Canceled
	srv := New(repo, nil, nil, nil, time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := srv.QueryEvents(ctx, queryRequest()); status.Code(err) != codes.Canceled {
		t.Errorf("QueryEvents = %v, want CANCELLED", err)
	}
	if _, err := srv.GetEvent(ctx, &ledgerv1.GetEventRequest{EventId: "e1"}); status.Code(err) != codes.Canceled {
		t.Errorf("GetEvent = %v, want CANCELLED", err)
	}
}
