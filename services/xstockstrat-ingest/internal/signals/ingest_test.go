package signals

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/lifecycle"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/testdata"
)

type fakeStore struct {
	*testdata.Calls
	inactive  bool
	duplicate bool
	claimed   *int64
	row       Row
}

func (s *fakeStore) SourceIsActive(ctx context.Context, owner, slug string) (bool, error) {
	return !s.inactive, s.Do(ctx, "active %s/%s", owner, slug)
}
func (s *fakeStore) InsertSignal(ctx context.Context, row Row, hours int64) (int64, bool, error) {
	s.row = row
	if err := s.Do(ctx, "insert %s/%s %s %d", row.Owner, row.Source, row.Symbol, hours); err != nil {
		return 0, false, err
	}
	return 42, !s.duplicate, nil
}
func (s *fakeStore) ClaimedSignal(ctx context.Context, row Row) (*int64, error) {
	return s.claimed, s.Do(ctx, "claimed %s", row.Symbol)
}
func (s *fakeStore) MarkSourceFed(ctx context.Context, owner, slug string) error {
	return s.Do(ctx, "fed %s/%s", owner, slug)
}
func (s *fakeStore) MarkSourceError(ctx context.Context, owner, slug, reason string) error {
	return s.Do(ctx, "error %s/%s %s", owner, slug, reason)
}
func (s *fakeStore) TouchSource(ctx context.Context, owner, slug string) error {
	return s.Do(ctx, "touch %s/%s", owner, slug)
}

func newIngester() (*Ingester, *fakeStore, *testdata.Peers) {
	calls := &testdata.Calls{}
	store, peers := &fakeStore{Calls: calls}, &testdata.Peers{Calls: calls}
	return &Ingester{Store: store, Ledger: peers, WindowHours: func() int64 { return 24 }}, store, peers
}

func signal(change func(*ingestv1.ExternalSignal)) *ingestv1.ExternalSignal {
	s := &ingestv1.ExternalSignal{Source: "feed", Symbol: "aapl", Direction: "buy", Conviction: 0.8}
	if change != nil {
		change(s)
	}
	return s
}

func refusal(err error) (codes.Code, string) {
	var e *middleware.Error
	if !errors.As(err, &e) {
		return codes.Unknown, ""
	}
	return e.Code, e.Message
}

func TestIngestStoresAndAnnounces(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	i, _, peers := newIngester()
	id, dup, err := i.Ingest(context.Background(), signal(nil), "u1", "trace-1")
	if id != 42 || dup || err != nil {
		t.Fatalf("Ingest = %d, %v, %v", id, dup, err)
	}
	testdata.Same(t, peers.All(), []string{
		"active u1/feed", "insert u1/feed AAPL 24", "fed u1/feed",
		`event ingest.signal.ingested {"direction":"buy","signal_id":42,"source":"feed","symbol":"aapl","user_id":"u1"}`,
	})
	event := peers.Events()[0]
	if event.GetUserId() != "u1" || event.GetCorrelationId() != "trace-1" || event.GetStreamKey() != "signal:feed:aapl" || event.GetSourceService() != "xstockstrat-ingest" {
		t.Errorf("event = %v", event)
	}
	if md := testdata.Outgoing(peers.Contexts()[0]); len(md) != 1 || md.Get("x-trace-id")[0] != "trace-1" {
		t.Errorf("metadata = %v, want only the trace id", md)
	}
	if logs.Count(slog.LevelInfo, "ingested signal id=42 source=feed symbol=aapl direction=buy") != 1 {
		t.Errorf("logs = %v", logs.Records())
	}
	if _, _, err := i.Ingest(context.Background(), signal(nil), "u1", ""); err != nil {
		t.Fatal(err)
	}
	if md := testdata.Outgoing(peers.Contexts()[1]); len(md) != 0 || peers.Events()[1].GetCorrelationId() != "" {
		t.Errorf("an RPC's event carries metadata %v from here", md)
	}
}

func TestIngestRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		change   func(*ingestv1.ExternalSignal)
		inactive bool
		code     codes.Code
		message  string
	}{
		"no source":           {change: func(s *ingestv1.ExternalSignal) { s.Source = "" }, code: codes.InvalidArgument, message: "source, symbol, and direction are required"},
		"no symbol":           {change: func(s *ingestv1.ExternalSignal) { s.Symbol = "" }, code: codes.InvalidArgument, message: "source, symbol, and direction are required"},
		"no direction":        {change: func(s *ingestv1.ExternalSignal) { s.Direction = "" }, code: codes.InvalidArgument, message: "source, symbol, and direction are required"},
		"bad direction":       {change: func(s *ingestv1.ExternalSignal) { s.Direction = "BUY" }, code: codes.InvalidArgument, message: "direction must be one of {'buy', 'sell', 'hold', 'watchlist'}"},
		"conviction above 1":  {change: func(s *ingestv1.ExternalSignal) { s.Conviction = 1.01 }, code: codes.InvalidArgument, message: "conviction must be between 0.0 and 1.0"},
		"negative conviction": {change: func(s *ingestv1.ExternalSignal) { s.Conviction = -0.01 }, code: codes.InvalidArgument, message: "conviction must be between 0.0 and 1.0"},
		"NaN conviction":      {change: func(s *ingestv1.ExternalSignal) { s.Conviction = math.NaN() }, code: codes.InvalidArgument, message: "conviction must be between 0.0 and 1.0"},
		"unregistered source": {inactive: true, code: codes.NotFound, message: "source 'feed' not found"},
	} {
		i, store, peers := newIngester()
		store.inactive = c.inactive
		_, _, err := i.Ingest(context.Background(), signal(c.change), "u1", "")
		if code, message := refusal(err); code != c.code || message != c.message {
			t.Errorf("%s: %v %q", name, code, message)
		}
		if Outcome(err) != "rejected" || len(peers.Matching("insert")) != 0 {
			t.Errorf("%s: outcome %s, calls %v", name, Outcome(err), peers.All())
		}
	}
}

func TestSignalRowMapping(t *testing.T) {
	i, store, _ := newIngester()
	run := func(change func(*ingestv1.ExternalSignal)) Row {
		t.Helper()
		if _, _, err := i.Ingest(context.Background(), signal(change), "u1", ""); err != nil {
			t.Fatal(err)
		}
		return store.row
	}
	epoch := time.Unix(0, 0).UTC()
	if r := run(func(s *ingestv1.ExternalSignal) { s.Conviction = 0 }); r.Conviction != nil || !r.ValidFrom.Equal(epoch) || r.ValidUntil != nil {
		t.Errorf("omitted conviction and times: %+v", r)
	}
	if r := run(func(s *ingestv1.ExternalSignal) { s.Conviction = 0; s.ConvictionProvided = true }); r.Conviction == nil || *r.Conviction != 0 {
		t.Errorf("explicit zero conviction: %v", r.Conviction)
	}
	at := time.Date(2024, 1, 2, 3, 4, 5, 6999, time.UTC)
	r := run(func(s *ingestv1.ExternalSignal) {
		s.ValidFrom, s.ValidUntil = timestamppb.New(at), timestamppb.New(at.Add(time.Hour))
		s.Headline, s.RawUrl, s.Tags = "h", "r", []string{"a"}
	})
	if !r.ValidFrom.Equal(at.Truncate(time.Microsecond)) || !r.ValidUntil.Equal(at.Add(time.Hour).Truncate(time.Microsecond)) || r.Headline != "h" || r.RawURL != "r" || len(r.Tags) != 1 || *r.Conviction != 0.8 {
		t.Errorf("full row: %+v", r)
	}
	if r := run(func(s *ingestv1.ExternalSignal) { s.ValidUntil = &timestamppb.Timestamp{Nanos: 5} }); r.ValidUntil != nil {
		t.Errorf("valid_until at the epoch second must read as unset: %v", r.ValidUntil)
	}
	for name, change := range map[string]func(*ingestv1.ExternalSignal){
		"valid_from":  func(s *ingestv1.ExternalSignal) { s.ValidFrom = &timestamppb.Timestamp{Seconds: 1 << 60} },
		"valid_until": func(s *ingestv1.ExternalSignal) { s.ValidUntil = &timestamppb.Timestamp{Seconds: 1 << 60} },
	} {
		_, _, err := i.Ingest(context.Background(), signal(change), "u1", "")
		if code, _ := refusal(err); err == nil || code != codes.Unknown || Outcome(err) != "error" {
			t.Errorf("%s out of range: %v", name, err)
		}
	}
}

// @AC-6
func TestDuplicateReturnsTheClaimedSignal(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	i, store, peers := newIngester()
	store.duplicate, store.claimed = true, new(int64(7))
	id, dup, err := i.Ingest(context.Background(), signal(nil), "u1", "")
	if id != 7 || !dup || err != nil {
		t.Errorf("Ingest = %d, %v, %v", id, dup, err)
	}
	testdata.Same(t, peers.All(), []string{"active u1/feed", "insert u1/feed AAPL 24", "claimed AAPL", "touch u1/feed"})
	if logs.Count(slog.LevelDebug, "deduplicated signal source=feed symbol=aapl direction=buy -> signal_id=7") != 1 {
		t.Errorf("logs = %v", logs.Records())
	}

	store.claimed = nil
	_, _, err = i.Ingest(context.Background(), signal(nil), "u1", "")
	if code, message := refusal(err); code != codes.Internal || message != "dedup claim lost" || Outcome(err) != "error" {
		t.Errorf("a lost claim: %v", err)
	}
}

func TestIngestFailurePaths(t *testing.T) {
	boom := errors.New("boom")
	for name, c := range map[string]struct {
		fail    string
		dup     bool
		message string // of an INTERNAL refusal; "raw" for an unhandled error
		log     string
		last    string
	}{
		"source lookup":  {fail: "active", message: "raw", last: "active"},
		"insert":         {fail: "insert", message: "database error: boom", log: "failed to insert signal: boom", last: "error u1/feed boom"},
		"claimed lookup": {fail: "claimed", dup: true, message: "raw", last: "claimed"},
		"feed":           {fail: "fed", log: "failed to record source feed for feed: boom", last: "event"},
		"ledger":         {fail: "event", log: "failed to emit ledger event for signal 42: boom", last: "event"},
		"touch":          {fail: "touch", dup: true, log: "failed to touch last_seen for feed: boom", last: "touch"},
	} {
		logs := testdata.CaptureLogs(t)
		i, store, peers := newIngester()
		store.duplicate, store.claimed = c.dup, new(int64(7))
		peers.Fail(c.fail, boom)
		_, dup, err := i.Ingest(context.Background(), signal(nil), "u1", "")
		code, message := refusal(err)
		switch c.message {
		case "":
			if err != nil || dup != c.dup {
				t.Errorf("%s: %v, %v", name, dup, err)
			}
		case "raw":
			if !errors.Is(err, boom) || code != codes.Unknown {
				t.Errorf("%s: %v", name, err)
			}
		default:
			if code != codes.Internal || message != c.message {
				t.Errorf("%s: %v %q", name, code, message)
			}
		}
		if c.log != "" && logs.Count(slog.LevelWarn, c.log)+logs.Count(slog.LevelError, c.log) != 1 {
			t.Errorf("%s: logs %v", name, logs.Records())
		}
		all := peers.All()
		if !strings.HasPrefix(all[len(all)-1], c.last) {
			t.Errorf("%s: calls %v", name, all)
		}
	}
}

// @AC-22: once the caller is gone nothing further is written, logged or announced.
func TestIngestStopsWhenTheRequestEnds(t *testing.T) {
	for _, during := range []string{"insert", "fed", "event", "claimed", "touch"} {
		logs := testdata.CaptureLogs(t)
		i, store, peers := newIngester()
		store.duplicate, store.claimed = during == "claimed" || during == "touch", new(int64(7))
		ctx, cancel := context.WithCancel(context.Background())
		peers.OnCall(func(call string) error {
			if strings.HasPrefix(call, during) {
				cancel()
				return ctx.Err()
			}
			return nil
		})
		if _, _, err := i.Ingest(ctx, signal(nil), "u1", ""); err == nil {
			t.Errorf("%s: no error", during)
		}
		all := peers.All()
		if !strings.HasPrefix(all[len(all)-1], during) {
			t.Errorf("%s: calls after the end: %v", during, all)
		}
		for _, r := range logs.Records() {
			if r.Level > slog.LevelInfo {
				t.Errorf("%s: logged %q", during, r.Message)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	i, _, peers := newIngester()
	peers.OnCall(func(string) error { cancel(); return nil })
	if _, _, err := i.Ingest(ctx, signal(nil), "u1", ""); !errors.Is(err, lifecycle.ErrStopped) {
		t.Errorf("stopped after the lookup: %v", err)
	}
}
