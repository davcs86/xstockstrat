package service

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/testdata"
)

func TestIngestSignal(t *testing.T) {
	h := newHarness(t)
	seed(h.store)
	resp := must(h.IngestSignal(asUser(t), signal()))(t)
	if resp.GetSignalId() != 41 || resp.GetDeduplicated() {
		t.Errorf("response = %v, want the new signal 41", resp)
	}
	testdata.Same(t, h.store.All(), []string{
		"SourceIsActive u-7/news",
		"InsertSignal u-7/news/AAPL/buy 24",
		"MarkSourceFed u-7/news",
		`event ingest.signal.ingested {"direction":"buy","signal_id":41,"source":"news","symbol":"aapl","user_id":"u-7"}`,
	})
	event := h.peers.Events()[0]
	if event.GetStreamKey() != "signal:news:aapl" || event.GetUserId() != "u-7" || event.GetCorrelationId() != "" {
		t.Errorf("event = %v", event)
	}

	h.store.duplicate, h.store.claimed = true, new(int64(7))
	resp = must(h.IngestSignal(asUser(t), signal()))(t)
	if resp.GetSignalId() != 7 || !resp.GetDeduplicated() || len(h.peers.Events()) != 1 {
		t.Errorf("repeat = %v with %d events, want signal 7 and no new event", resp, len(h.peers.Events()))
	}
}

func TestIngestSignalOutcomeMetric(t *testing.T) {
	for want, setup := range map[string]func(*store) *ingestv1.IngestSignalRequest{
		"ingested": func(*store) *ingestv1.IngestSignalRequest { return signal() },
		"deduplicated": func(s *store) *ingestv1.IngestSignalRequest {
			s.duplicate, s.claimed = true, new(int64(7))
			return signal()
		},
		"rejected": func(*store) *ingestv1.IngestSignalRequest {
			return signal(func(s *ingestv1.ExternalSignal) { s.Source = "gone" })
		},
		"error": func(s *store) *ingestv1.IngestSignalRequest { s.Fail("InsertSignal", errDB); return signal() },
	} {
		h := newHarness(t)
		seed(h.store)
		reader := testdata.MeterReader(t)
		_, _ = h.IngestSignal(asUser(t), setup(h.store))
		if n := testdata.CounterValue(t, reader, "ingest.signal.outcome", "outcome", want); n != 1 {
			t.Errorf("outcome %q counted %d times, want 1", want, n)
		}
		if n := testdata.CounterValue(t, reader, "ingest.signal.outcome", "path", "rpc"); n != 1 {
			t.Errorf("%d outcomes on path rpc, want 1", n)
		}
	}
}

// D-23: a caller that leaves gets CANCELLED; no bookkeeping, log line or metric follows.
func TestCanceledReadsAndWritesStopQuietly(t *testing.T) {
	for name, tc := range map[string]struct {
		block string
		call  func(h *harness, ctx context.Context) error
	}{
		"IngestSignal": {"InsertSignal", func(h *harness, ctx context.Context) error { _, err := h.IngestSignal(ctx, signal()); return err }},
		"QuerySignals": {"Signals", func(h *harness, ctx context.Context) error {
			_, err := h.QuerySignals(ctx, &ingestv1.QuerySignalsRequest{})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			seed(h.store)
			h.store.block = tc.block
			reader := testdata.MeterReader(t)
			logs := testdata.CaptureLogs(t)
			ctx, cancel := context.WithCancel(asUser(t))
			go func() {
				<-h.store.blocked
				cancel()
			}()
			if err := tc.call(h, ctx); status.Code(err) != codes.Canceled {
				t.Errorf("err = %v, want CANCELLED", err)
			}
			h.server.GracefulStop()
			if calls := h.store.Matching("MarkSource"); len(calls) > 0 {
				t.Errorf("bookkeeping after the caller left: %v", calls)
			}
			for _, r := range logs.Records() {
				if r.Message != "config.read_key" && r.Message[:12] != "config value" {
					t.Errorf("logged after the caller left: %q", r.Message)
				}
			}
			if n := testdata.CounterValue(t, reader, "ingest.signal.outcome", "path", "rpc"); n != 0 {
				t.Errorf("%d outcomes counted, want none", n)
			}
		})
	}
}

func TestQuerySignalsFilters(t *testing.T) {
	later := fixedTime.Add(time.Hour)
	at := func(ts time.Time) *timestamppb.Timestamp { return timestamppb.New(ts) }
	base := signals.Query{Owner: "u-7", Limit: 100, Offset: "0"}
	with := func(edit func(*signals.Query)) signals.Query { q := base; edit(&q); return q }
	for name, tc := range map[string]struct {
		req  *ingestv1.QuerySignalsRequest
		want signals.Query
	}{
		"everything": {&ingestv1.QuerySignalsRequest{}, base},
		"fields": {&ingestv1.QuerySignalsRequest{Source: "news", Symbol: "aapl", Direction: "buy", Page: &commonv1.PageRequest{PageSize: 5, PageToken: "10"}},
			signals.Query{Owner: "u-7", Source: "news", Symbol: "AAPL", Direction: "buy", Limit: 5, Offset: "10"}},
		"own":           {&ingestv1.QuerySignalsRequest{Scope: ingestv1.SignalScope_SIGNAL_SCOPE_OWN}, with(func(q *signals.Query) { q.Scope = signals.ScopeOwn })},
		"system":        {&ingestv1.QuerySignalsRequest{Scope: ingestv1.SignalScope_SIGNAL_SCOPE_SYSTEM}, with(func(q *signals.Query) { q.Scope = signals.ScopeSystem })},
		"unknown scope": {&ingestv1.QuerySignalsRequest{Scope: 9}, base},
		"window": {&ingestv1.QuerySignalsRequest{ActiveWindow: &commonv1.TimeRange{Start: at(fixedTime), End: at(later)}},
			with(func(q *signals.Query) { q.ActiveSince, q.ActiveBy = &fixedTime, &later })},
		"window without an end": {&ingestv1.QuerySignalsRequest{ActiveWindow: &commonv1.TimeRange{Start: at(fixedTime)}},
			with(func(q *signals.Query) { q.ActiveSince, q.ActiveBy = &fixedTime, &fixedTime })},
		"window with a zero end": {&ingestv1.QuerySignalsRequest{ActiveWindow: &commonv1.TimeRange{Start: at(fixedTime), End: &timestamppb.Timestamp{}}},
			with(func(q *signals.Query) { q.ActiveSince, q.ActiveBy = &fixedTime, &fixedTime })},
		"window without a start":  {&ingestv1.QuerySignalsRequest{ActiveWindow: &commonv1.TimeRange{End: at(later)}}, base},
		"window before the epoch": {&ingestv1.QuerySignalsRequest{ActiveWindow: &commonv1.TimeRange{Start: &timestamppb.Timestamp{Seconds: -5}}}, base},
		"selector of a non-admin": {&ingestv1.QuerySignalsRequest{OwnerUserId: "u-9"}, base},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			must(h.QuerySignals(asUser(t), tc.req))(t)
			got := h.store.query
			same := func(a, b *time.Time) bool { return (a == nil) == (b == nil) && (a == nil || a.Equal(*b)) }
			if !same(got.ActiveBy, tc.want.ActiveBy) || !same(got.ActiveSince, tc.want.ActiveSince) {
				t.Errorf("window = %v..%v, want %v..%v", got.ActiveSince, got.ActiveBy, tc.want.ActiveSince, tc.want.ActiveBy)
			}
			got.ActiveBy, got.ActiveSince, tc.want.ActiveBy, tc.want.ActiveSince = nil, nil, nil, nil
			if got != tc.want {
				t.Errorf("query = %+v, want %+v", got, tc.want)
			}
			if n := len(h.peers.Events()); n != 0 {
				t.Errorf("%d audit events for a read of own data", n)
			}
		})
	}
}

func TestQuerySignalsRefusesATimeNoCalendarHolds(t *testing.T) {
	h := newHarness(t)
	window := &commonv1.TimeRange{Start: &timestamppb.Timestamp{Seconds: 1}, End: &timestamppb.Timestamp{Seconds: 1 << 60}}
	_, err := h.QuerySignals(asUser(t), &ingestv1.QuerySignalsRequest{ActiveWindow: window})
	if status.Code(err) != codes.Unknown || len(h.store.All()) != 0 {
		t.Errorf("err = %v, calls = %v, want UNKNOWN before any query", err, h.store.All())
	}
}

func TestQuerySignalsResponse(t *testing.T) {
	h := newHarness(t)
	row := signals.Row{Owner: "u-7", Source: "news", Symbol: "AAPL", Direction: "buy", ValidFrom: fixedTime}
	full := row
	full.Conviction, full.ValidUntil, full.Headline, full.RawURL, full.Tags = new(0.0), &fixedTime, "H", "https://x.example", []string{"a", "b"}
	h.store.signals = []signals.Stored{{Row: row, ID: 1, IngestedAt: fixedTime}, {Row: full, ID: 2, IngestedAt: fixedTime}}
	resp := must(h.QuerySignals(asUser(t), &ingestv1.QuerySignalsRequest{Page: &commonv1.PageRequest{PageSize: 2, PageToken: "4"}}))(t)
	stamp := timestamppb.New(fixedTime)
	want := &ingestv1.QuerySignalsResponse{
		Signals: []*ingestv1.ExternalSignal{
			{UserId: "u-7", Source: "news", Symbol: "AAPL", Direction: "buy", ValidFrom: stamp, IngestedAt: stamp},
			{UserId: "u-7", Source: "news", Symbol: "AAPL", Direction: "buy", ValidFrom: stamp, IngestedAt: stamp, ValidUntil: stamp,
				ConvictionProvided: true, Headline: "H", RawUrl: "https://x.example", Tags: []string{"a", "b"}},
		},
		Page: &commonv1.PageResponse{NextPageToken: "6", TotalCount: 2},
	}
	if !proto.Equal(resp, want) {
		t.Errorf("response = %v\nwant %v", resp, want)
	}
}

// AC-20: an ADMIN's read of another owner is on both users' streams before any data is returned.
func TestAdminReadsAreAudited(t *testing.T) {
	h := newHarness(t)
	h.store.signals = []signals.Stored{{ID: 11}, {ID: 12}}
	must(h.QuerySignals(asAdmin(t), &ingestv1.QuerySignalsRequest{OwnerUserId: "u-7", Scope: ingestv1.SignalScope_SIGNAL_SCOPE_SYSTEM}))(t)
	if h.store.query.Owner != "u-7" || h.store.query.Scope != signals.ScopeOwn {
		t.Errorf("query = %+v, want only u-7's own rows", h.store.query)
	}
	streams := map[string]string{}
	for _, e := range h.peers.Events() {
		if e.GetEventType() != "audit.admin_read" || e.GetSourceService() != "xstockstrat-ingest" {
			t.Errorf("event = %v", e)
		}
		streams[e.GetStreamKey()] = e.GetUserId() + " " + testdata.JSON(e.GetPayload())
	}
	payload := ` {"admin_id":"u-1","object_ids":["11","12"],"object_kind":"signal"}`
	if len(h.peers.Events()) != 2 || streams["user:u-1"] != "u-1"+payload || streams["user:u-7"] != "u-7"+payload {
		t.Errorf("audit events = %v", streams)
	}
}

func TestAdminReadThatFindsNothingOrOwnDataIsNotAudited(t *testing.T) {
	h := newHarness(t)
	must(h.QuerySignals(asAdmin(t), &ingestv1.QuerySignalsRequest{OwnerUserId: "u-7"}))(t)
	h.store.signals = []signals.Stored{{ID: 11}}
	must(h.QuerySignals(asAdmin(t), &ingestv1.QuerySignalsRequest{OwnerUserId: "u-1"}))(t)
	if n := len(h.peers.Events()); n != 0 {
		t.Errorf("%d audit events, want none", n)
	}
}
