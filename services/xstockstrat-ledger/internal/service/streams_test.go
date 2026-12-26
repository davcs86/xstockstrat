package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/notifier"
	"github.com/xstockstrat/ledger/internal/testdata"
)

const (
	windowTooWide = "window exceeds ledger.export.max_window_days"
	day           = 24 * time.Hour
)

func exportConfig(enabled bool, maxWindowDays int64) map[string]*configv1.ConfigValue {
	return map[string]*configv1.ConfigValue{"export.enabled": boolValue(enabled), "export.max_window_days": intValue(maxWindowDays)}
}

func exportWindow(start, end time.Time) *ledgerv1.ExportEventsRequest {
	return &ledgerv1.ExportEventsRequest{Start: timestamppb.New(start), End: timestamppb.New(end)}
}

// export runs one ExportEvents call to its end and returns the pages and the ending status.
func export(ctx context.Context, client ledgerv1.LedgerServiceClient, req *ledgerv1.ExportEventsRequest) ([]*ledgerv1.ExportEventsResponse, error) {
	stream, err := client.ExportEvents(ctx, req)
	if err != nil {
		return nil, err
	}
	var pages []*ledgerv1.ExportEventsResponse
	for {
		page, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return pages, nil
		}
		if err != nil {
			return pages, err
		}
		pages = append(pages, page)
	}
}

func TestExportEvents_DisabledIsFailedPrecondition(t *testing.T) {
	h := start(t, setup{config: exportConfig(false, 365)})
	_, err := export(asUser(testContext(t), "u-7"), h.client, exportWindow(instant, instant.Add(day)))
	assertStatus(t, err, codes.FailedPrecondition, "ledger export is disabled")
	if n := h.export.runs(); n != 0 {
		t.Fatalf("the export read ran %d times, want 0", n)
	}
}

func TestExportEvents_WindowErrorReachesTheClientAsAStatus(t *testing.T) {
	h := start(t, setup{config: exportConfig(true, 365)})
	ctx, cancel := context.WithTimeout(asUser(context.Background(), "u-7"), 30*time.Second)
	defer cancel()
	started := time.Now()
	_, err := export(ctx, h.client, &ledgerv1.ExportEventsRequest{})
	elapsed := time.Since(started)
	assertStatus(t, err, codes.InvalidArgument, windowTooWide)
	if elapsed >= time.Second {
		t.Fatalf("the status arrived after %s, want under 1s", elapsed)
	}
	if n := h.export.runs(); n != 0 {
		t.Fatalf("the export read ran %d times, want 0", n)
	}
}

func TestExportEvents_MaxWindowDaysIsReadFromConfig(t *testing.T) {
	for _, tc := range []struct {
		name     string
		config   map[string]*configv1.ConfigValue
		days     int
		accepted bool
	}{
		{name: "a stored 30 rejects a 60-day window", config: exportConfig(true, 30), days: 60},
		{name: "a stored 30 accepts a 30-day window", config: exportConfig(true, 30), days: 30, accepted: true},
		{name: "absent keys enable the export with 365 days", days: 365, accepted: true},
		{name: "absent keys reject 366 days", days: 366},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{config: tc.config})
			_, err := export(asUser(testContext(t), "u-7"), h.client, exportWindow(instant, instant.Add(time.Duration(tc.days)*day)))
			if !tc.accepted {
				assertStatus(t, err, codes.InvalidArgument, windowTooWide)
				return
			}
			if err != nil || h.export.runs() != 1 {
				t.Fatalf("export = %v after %d reads, want one read and OK", err, h.export.runs())
			}
		})
	}
}

func TestExportEvents_ReturnsOnlyTheCallersEventsOnePagePerMessage(t *testing.T) {
	rows := []event.Row{
		row(1, ownedBy("u-7"), func(r *event.Row) { r.Payload = []byte(`{"qty":1}`) }),
		row(2, ownedBy("u-8")),
		row(3, ownedBy("u-7")),
		row(4),
	}
	t.Run("caller u-7 gets its 2 events", func(t *testing.T) {
		h := start(t, setup{config: exportConfig(true, 365)})
		h.export.rows, h.export.pageSize = rows, 1
		pages, err := export(asUser(testContext(t), "u-7"), h.client, exportWindow(instant, instant.Add(day)))
		if err != nil {
			t.Fatalf("ExportEvents: %v", err)
		}
		if got := h.export.asked(t).UserID; got != "u-7" {
			t.Fatalf("the read was scoped to %q, want u-7", got)
		}
		if len(pages) != 2 || len(pages[0].GetEvents()) != 1 || len(pages[1].GetEvents()) != 1 {
			t.Fatalf("%d messages, want 2 with one event each", len(pages))
		}
		first, second := pages[0].GetEvents()[0], pages[1].GetEvents()[0]
		if first.GetSequence() != 1 || second.GetSequence() != 3 || first.GetUserId() != "u-7" || second.GetUserId() != "u-7" {
			t.Fatalf("events = %v and %v, want sequences 1 and 3 of u-7", first, second)
		}
		canonical := testdata.MakeEventRow()
		if first.GetEventId() != "e1" || first.GetEventType() != canonical.EventType || first.GetSourceService() != canonical.SourceService ||
			first.GetStreamKey() != canonical.StreamKey || first.GetPayload().GetFields()["qty"].GetNumberValue() != 1 {
			t.Fatalf("event = %v, want the stored row's fields", first)
		}
	})
	t.Run("no caller is asked for as the empty user", func(t *testing.T) {
		h := start(t, setup{config: exportConfig(true, 365)})
		h.export.rows = rows
		pages, err := export(testContext(t), h.client, exportWindow(instant, instant.Add(day)))
		if err != nil || len(pages) != 0 {
			t.Fatalf("export = %d messages, %v; want none and OK", len(pages), err)
		}
		if got := h.export.asked(t).UserID; got != "" {
			t.Fatalf("the read was scoped to %q, want the empty user", got)
		}
	})
}

func TestExportEvents_EventTypeSubset(t *testing.T) {
	for requested, want := range map[string][]string{
		"":              nil,
		"fill,signal":   {"fill", "signal"},
		"a, b,,":        {"a", "b"},
		" , ":           nil,
		"\ufeffa\u00a0": {"a"},
		"a\u0085":       {"a\u0085"},
	} {
		t.Run(requested, func(t *testing.T) {
			h := start(t, setup{config: exportConfig(true, 365)})
			req := exportWindow(instant, instant.Add(day))
			req.EventType = requested
			if _, err := export(asUser(testContext(t), "u-7"), h.client, req); err != nil {
				t.Fatalf("ExportEvents: %v", err)
			}
			if got := h.export.asked(t).EventTypes; !slices.Equal(got, want) {
				t.Fatalf("event types = %q, want %q", got, want)
			}
		})
	}
}

func TestExportEvents_ReadFailureIsInternal(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail error
		text string
	}{
		{name: "a server error carries its primary message", fail: &pgconn.PgError{Code: "57014", Message: "canceling statement due to statement timeout"}, text: "canceling statement due to statement timeout"},
		{name: "a driver error carries its own text", fail: errors.New("connection refused"), text: "connection refused"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{config: exportConfig(true, 365)})
			h.export.fail = tc.fail
			logs := captureLogs(t)
			_, err := export(asUser(testContext(t), "u-7"), h.client, exportWindow(instant, instant.Add(day)))
			assertStatus(t, err, codes.Internal, "Internal error: "+tc.text)

			rec := logs.one(t, "exportEvents failed")
			if want := map[string]any{"error": tc.text}; rec.level != slog.LevelError || !mapsEqual(rec.attrs, want) {
				t.Fatalf("failure log = %v %v, want ERROR %v", rec.level, rec.attrs, want)
			}
		})
	}
}

func TestExportEvents_CancelledClientStopsTheRead(t *testing.T) {
	h := start(t, setup{config: exportConfig(true, 365)})
	h.export.rows, h.export.endless = []event.Row{row(1, ownedBy("u-7"))}, true
	logs := captureLogs(t)
	ctx, cancel := context.WithCancel(asUser(testContext(t), "u-7"))
	stream, err := h.client.ExportEvents(ctx, exportWindow(instant, instant.Add(day)))
	if err != nil {
		t.Fatalf("ExportEvents: %v", err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("first page: %v", err)
	}
	cancel()
	select {
	case err := <-h.export.returned:
		if err == nil {
			t.Fatal("the read ran to its end, want it stopped")
		}
	case <-time.After(guard):
		t.Fatalf("the read was still running %s after the client cancelled", guard)
	}
	h.wire.server.GracefulStop()
	logs.mu.Lock()
	defer logs.mu.Unlock()
	if n := len(logs.records["exportEvents failed"]); n != 0 {
		t.Fatalf("a cancelled export logged %d failures, want 0", n)
	}
}

func TestExportEvents_WindowIsComputedAndBoundAtTheMillisecond(t *testing.T) {
	epoch := time.UnixMilli(0).UTC()
	for _, tc := range []struct {
		name       string
		request    *ledgerv1.ExportEventsRequest
		start, end time.Time
		tooWide    bool
	}{
		{
			name:    "both bounds lose their digits under the millisecond",
			request: exportWindow(instant.Add(fraction), instant.Add(time.Second+fraction)),
			start:   instant, end: instant.Add(time.Second),
		},
		{
			name:    "no end is the server clock at the millisecond",
			request: &ledgerv1.ExportEventsRequest{Start: timestamppb.New(fixedNow.Add(-day))},
			start:   event.Millis(fixedNow.Add(-day)), end: recordedNow,
		},
		{
			name:    "no start is the epoch",
			request: &ledgerv1.ExportEventsRequest{End: timestamppb.New(epoch.Add(day))},
			start:   epoch, end: epoch.Add(day),
		},
		{
			name:    "a start outside the Date range is the epoch",
			request: &ledgerv1.ExportEventsRequest{Start: &timestamppb.Timestamp{Seconds: beyondDateRange}, End: timestamppb.New(epoch.Add(day))},
			start:   epoch, end: epoch.Add(day),
		},
		{
			name:    "365 days plus digits under the millisecond is 365 days",
			request: exportWindow(instant, instant.Add(365*day+fraction)),
			start:   instant, end: instant.Add(365 * day),
		},
		{
			name:    "365 days plus one millisecond is too wide",
			request: exportWindow(instant, instant.Add(365*day+time.Millisecond)),
			tooWide: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{config: exportConfig(true, 365)})
			_, err := export(asUser(testContext(t), "u-7"), h.client, tc.request)
			if tc.tooWide {
				assertStatus(t, err, codes.InvalidArgument, windowTooWide)
				return
			}
			if err != nil {
				t.Fatalf("ExportEvents: %v", err)
			}
			got := h.export.asked(t)
			if !got.Start.Equal(tc.start) || !got.End.Equal(tc.end) {
				t.Fatalf("read bounds = %s .. %s, want %s .. %s", got.Start.Format(time.RFC3339Nano), got.End.Format(time.RFC3339Nano),
					tc.start.Format(time.RFC3339Nano), tc.end.Format(time.RFC3339Nano))
			}
		})
	}
}

func TestExportEvents_UnconvertibleRowIsInternal(t *testing.T) {
	h := start(t, setup{config: exportConfig(true, 365)})
	h.export.rows = []event.Row{row(1, ownedBy("u-7"), func(r *event.Row) { r.Payload = []byte(`[1]`) })}
	_, err := export(asUser(testContext(t), "u-7"), h.client, exportWindow(instant, instant.Add(day)))
	if st, _ := status.FromError(err); st.Code() != codes.Internal || !strings.HasPrefix(st.Message(), "Internal error: event e1: payload:") {
		t.Fatalf("error = %v, want INTERNAL naming the event", err)
	}
}

// receive reads the next n events of a stream.
func receive(t *testing.T, stream grpc.ServerStreamingClient[ledgerv1.LedgerEvent], n int) []*ledgerv1.LedgerEvent {
	t.Helper()
	events := make([]*ledgerv1.LedgerEvent, 0, n)
	for len(events) < n {
		ev, err := stream.Recv()
		if err != nil {
			t.Fatalf("stream ended after %d of %d events: %v", len(events), n, err)
		}
		events = append(events, ev)
	}
	return events
}

// openStream returns once the stream has subscribed: a row notified from then on reaches it.
func openStream(t *testing.T, h *harness, client ledgerv1.LedgerServiceClient, req *ledgerv1.StreamEventsRequest) grpc.ServerStreamingClient[ledgerv1.LedgerEvent] {
	t.Helper()
	stream, err := client.StreamEvents(testContext(t), req)
	if err != nil {
		t.Fatalf("StreamEvents: %v", err)
	}
	select {
	case <-h.repo.reading:
	case <-time.After(guard):
		t.Fatalf("the stream did not start its replay within %s", guard)
	}
	return stream
}

func TestStreamEvents_ReplaysFromSequenceThenTailsWithoutDuplicates(t *testing.T) {
	h := start(t, setup{rows: rowsBetween(1, 5)})
	conn := h.listener(t)
	stream := openStream(t, h, h.client, &ledgerv1.StreamEventsRequest{FromSequence: 3})

	conn.notify(notifyBody(row(5)))
	conn.notify(notifyBody(row(6)))
	if got := sequencesOf(receive(t, stream, 4)); !slices.Equal(got, []int64{3, 4, 5, 6}) {
		t.Fatalf("delivered %v, want [3 4 5 6]", got)
	}
	conn.notify(notifyBody(row(6)))
	conn.notify(notifyBody(row(7)))
	if got := sequencesOf(receive(t, stream, 1)); !slices.Equal(got, []int64{7}) {
		t.Fatalf("next delivered %v, want [7]: no sequence twice", got)
	}
}

func TestStreamEvents_FiltersApplyToReplayAndLiveRows(t *testing.T) {
	other := func(r *event.Row) { r.EventType = "order.cancelled" }
	rows := []event.Row{row(1, onStream("order:a")), row(2, onStream("order:b")), row(3, onStream("order:a"), other)}
	h := start(t, setup{rows: rows})
	conn := h.listener(t)
	stream := openStream(t, h, h.client, &ledgerv1.StreamEventsRequest{StreamKey: "order:a", EventType: "order.filled"})

	conn.notify(notifyBody(row(4, onStream("order:b"))))
	conn.notify(notifyBody(row(5, onStream("order:a"), other)))
	conn.notify(notifyBody(row(6, onStream("order:a"))))
	if got := sequencesOf(receive(t, stream, 2)); !slices.Equal(got, []int64{1, 6}) {
		t.Fatalf("delivered %v, want [1 6]", got)
	}
	h.repo.mu.Lock()
	defer h.repo.mu.Unlock()
	if want := (notifier.Filter{StreamKey: "order:a", EventType: "order.filled"}); h.repo.replays[0] != want {
		t.Fatalf("replay filter = %+v, want %+v", h.repo.replays[0], want)
	}
}

func TestStreamEvents_StalledClientDoesNotDelayAnother(t *testing.T) {
	const appended = 100
	h := start(t, setup{})
	conn := h.listener(t)
	// A fixed 64 KiB window: the 800 KB below cannot reach a client that never reads.
	stalled := openStream(t, h, h.wire.client(t, grpc.WithStaticStreamWindowSize(65535)), &ledgerv1.StreamEventsRequest{})
	reading := openStream(t, h, h.wire.client(t), &ledgerv1.StreamEventsRequest{})

	large := func(r *event.Row) { r.Payload = testdata.LargePayload }
	started := time.Now()
	for seq := int64(1); seq <= appended; seq++ {
		conn.notify(notifyBody(row(seq, large)))
	}
	got := sequencesOf(receive(t, reading, appended))
	if elapsed := time.Since(started); elapsed >= guard {
		t.Fatalf("the reading client got its events after %s, want under %s", elapsed, guard)
	}
	if got[0] != 1 || got[appended-1] != appended || !slices.IsSorted(got) {
		t.Fatalf("the reading client got %d..%d, want 1..%d in order", got[0], got[appended-1], appended)
	}
	if late := sequencesOf(receive(t, stalled, appended)); late[0] != 1 || late[appended-1] != appended {
		t.Fatalf("the stalled client later read %d..%d, want every queued event 1..%d", late[0], late[appended-1], appended)
	}
}

func TestStreamEvents_ListenerReconnectEndsTheStreamOK(t *testing.T) {
	h := start(t, setup{rows: rowsBetween(1, 2)})
	conn := h.listener(t)
	stream := openStream(t, h, h.client, &ledgerv1.StreamEventsRequest{FromSequence: 1})
	receive(t, stream, 2)

	conn.drop()
	h.listener(t)
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("stream ended with %v, want OK", err)
	}
}

func TestStreamEvents_UnresolvedTrimmedRowEndsTheStreamWithAStatus(t *testing.T) {
	for _, tc := range []struct {
		name    string
		resolve func(string) (*event.Row, error)
		code    codes.Code
		message string
	}{
		{
			name:    "no row is INTERNAL",
			resolve: func(string) (*event.Row, error) { return nil, nil },
			code:    codes.Internal, message: "ledger event e6 not found while resolving trimmed notification",
		},
		{
			name: "a failed read is UNAVAILABLE",
			resolve: func(string) (*event.Row, error) {
				return nil, errors.New("canceling statement due to statement timeout")
			},
			code: codes.Unavailable, message: "ledger event e6 could not be resolved: canceling statement due to statement timeout",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := start(t, setup{rows: rowsBetween(1, 5), resolve: tc.resolve})
			conn := h.listener(t)
			stream := openStream(t, h, h.client, &ledgerv1.StreamEventsRequest{FromSequence: 5})
			receive(t, stream, 1)

			conn.notify(testdata.TrimmedStub(row(6)))
			_, err := stream.Recv()
			assertStatus(t, err, tc.code, tc.message)
		})
	}
}

func TestStreamEvents_ResolvedTrimmedRowIsDeliveredFull(t *testing.T) {
	full := row(6, func(r *event.Row) { r.Payload = testdata.LargePayload })
	h := start(t, setup{resolve: func(string) (*event.Row, error) { return &full, nil }})
	conn := h.listener(t)
	stream := openStream(t, h, h.client, &ledgerv1.StreamEventsRequest{})

	conn.notify(testdata.TrimmedStub(full))
	got := receive(t, stream, 1)[0]
	if blob := got.GetPayload().GetFields()["blob"].GetStringValue(); got.GetSequence() != 6 || len(blob) < 7000 {
		t.Fatalf("delivered sequence %d with a %d-byte blob, want the full row 6", got.GetSequence(), len(blob))
	}
}

func TestStreamEvents_ReplayFailureIsInternalWithTheDatabaseText(t *testing.T) {
	for name, arrange := range map[string]func(*fakeRepo){
		"reading the bound": func(r *fakeRepo) { r.fail = &pgconn.PgError{Code: "42P01", Message: "replay failed"} },
		"reading a batch":   func(r *fakeRepo) { r.replayFail = errors.New("replay failed") },
	} {
		t.Run(name, func(t *testing.T) {
			h := start(t, setup{rows: rowsBetween(1, 3)})
			arrange(h.repo)
			stream, err := h.client.StreamEvents(testContext(t), &ledgerv1.StreamEventsRequest{FromSequence: 1})
			if err != nil {
				t.Fatalf("StreamEvents: %v", err)
			}
			_, err = stream.Recv()
			assertStatus(t, err, codes.Internal, "replay failed")
		})
	}
}

func TestStreamEvents_WithoutANotifierIsInternal(t *testing.T) {
	h := start(t, setup{rows: rowsBetween(1, 3), noNotifier: true})
	stream, err := h.client.StreamEvents(testContext(t), &ledgerv1.StreamEventsRequest{FromSequence: 1})
	if err != nil {
		t.Fatalf("StreamEvents: %v", err)
	}
	_, err = stream.Recv()
	assertStatus(t, err, codes.Internal, "event notifier not configured")
	if n := h.repo.calls(); n != 0 {
		t.Fatalf("the repository was called %d times, want 0", n)
	}
}

func TestStreamEvents_UnconvertibleRowEndsTheStreamInternal(t *testing.T) {
	rows := []event.Row{row(1), row(2, func(r *event.Row) { r.Payload = []byte(`[1]`) }), row(3)}
	h := start(t, setup{rows: rows})
	stream := openStream(t, h, h.client, &ledgerv1.StreamEventsRequest{FromSequence: 1})
	receive(t, stream, 1)
	_, err := stream.Recv()
	if st, _ := status.FromError(err); st.Code() != codes.Internal || !strings.HasPrefix(st.Message(), "event e2: payload:") {
		t.Fatalf("error = %v, want INTERNAL naming event e2", err)
	}
}

func TestStreamEvents_CancelledClientEndsCancelled(t *testing.T) {
	srv := New(newFakeRepo(), nil, nil, notifier.New(nil, nil), time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := srv.StreamEvents(&ledgerv1.StreamEventsRequest{}, cancelledStream{ctx: ctx})
	if status.Code(err) != codes.Canceled {
		t.Fatalf("StreamEvents = %v, want CANCELLED", err)
	}
}

type cancelledStream struct {
	grpc.ServerStreamingServer[ledgerv1.LedgerEvent]
	ctx context.Context
}

func (s cancelledStream) Context() context.Context { return s.ctx }
