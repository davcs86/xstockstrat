package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/config"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/notifier"
	"github.com/xstockstrat/ledger/internal/repository"
	"github.com/xstockstrat/ledger/internal/testdata"
)

// No t.Parallel() in this package: the tests swap slog's default logger.

// A wait that is still blocked after this long fails its test instead of hanging the run.
const guard = 5 * time.Second

// fixedNow carries sub-millisecond digits so a missing truncation shows.
var fixedNow = time.Date(2026, 10, 21, 12, 0, 0, 123456789, time.UTC)

// wire is a bufconn gRPC server running the handlers under test.
type wire struct {
	lis    *bufconn.Listener
	server *grpc.Server
}

func serve(t *testing.T, srv ledgerv1.LedgerServiceServer) *wire {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	gs := grpc.NewServer()
	ledgerv1.RegisterLedgerServiceServer(gs, srv)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)
	return &wire{lis: lis, server: gs}
}

func (w *wire) client(t *testing.T, opts ...grpc.DialOption) ledgerv1.LedgerServiceClient {
	t.Helper()
	opts = append([]grpc.DialOption{
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return w.lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	}, opts...)
	conn, err := grpc.NewClient("passthrough:///ledger", opts...)
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return ledgerv1.NewLedgerServiceClient(conn)
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), guard)
	t.Cleanup(cancel)
	return ctx
}

// asUser sends the caller the only way a real client can: as outgoing x-user-id metadata.
func asUser(ctx context.Context, userID string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "x-user-id", userID)
}

func assertStatus(t *testing.T, err error, code codes.Code, message string) {
	t.Helper()
	st, ok := status.FromError(err)
	if !ok || st.Code() != code || st.Message() != message {
		t.Fatalf("error = %v, want %s %q", err, code, message)
	}
}

func boolValue(v bool) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_BoolVal{BoolVal: v}}
}

func intValue(v int64) *configv1.ConfigValue {
	return &configv1.ConfigValue{Value: &configv1.ConfigValue_IntVal{IntVal: v}}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// row is the canonical fixture row at a sequence, with a matching event id ("e<sequence>").
func row(sequence int64, overrides ...func(*event.Row)) event.Row {
	return testdata.MakeEventRow(append([]func(*event.Row){func(r *event.Row) {
		r.Sequence = sequence
		r.EventID = "e" + itoa(sequence)
	}}, overrides...)...)
}

func onStream(key string) func(*event.Row) { return func(r *event.Row) { r.StreamKey = key } }

func ownedBy(userID string) func(*event.Row) {
	return func(r *event.Row) { r.UserID = &userID }
}

func rowsBetween(first, last int64, overrides ...func(*event.Row)) []event.Row {
	rows := make([]event.Row, 0, last-first+1)
	for seq := first; seq <= last; seq++ {
		rows = append(rows, row(seq, overrides...))
	}
	return rows
}

func sequencesOf(events []*ledgerv1.LedgerEvent) []int64 {
	out := make([]int64, len(events))
	for i, ev := range events {
		out[i] = ev.GetSequence()
	}
	return out
}

// fakeRepo is an in-memory event store with the repository's query semantics.
type fakeRepo struct {
	mu      sync.Mutex
	rows    []event.Row
	keys    map[string]event.Row
	nextSeq int64
	// fail makes every call return it; lookupMiss makes a repeated key lose its event.
	fail       error
	replayFail error
	lookupMiss bool
	// storedFraction is added to the recorded_at an append returns, as a row written elsewhere has it.
	storedFraction time.Duration

	appends []repository.AppendInput
	queries []repository.QueryFilter
	gets    []string
	replays []notifier.Filter
	// reading gets one token per bound read: that stream has subscribed by then.
	reading chan struct{}
}

func newFakeRepo(rows ...event.Row) *fakeRepo {
	return &fakeRepo{rows: rows, keys: map[string]event.Row{}, nextSeq: 41, reading: make(chan struct{}, 64)}
}

func (r *fakeRepo) Append(_ context.Context, in repository.AppendInput) (string, int64, time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.appends = append(r.appends, in)
	if r.fail != nil {
		return "", 0, time.Time{}, r.fail
	}
	if stored, ok := r.keys[in.IdempotencyKey]; ok {
		if r.lookupMiss {
			return "", 0, time.Time{}, repository.ErrIdempotentEventMissing
		}
		return stored.EventID, stored.Sequence, stored.RecordedAt, nil
	}
	stored := event.Row{EventID: in.EventID, Sequence: r.nextSeq, RecordedAt: in.RecordedAt.Add(r.storedFraction)}
	r.nextSeq++
	if in.IdempotencyKey != "" {
		r.keys[in.IdempotencyKey] = stored
	}
	return stored.EventID, stored.Sequence, stored.RecordedAt, nil
}

func (r *fakeRepo) Query(_ context.Context, f repository.QueryFilter) ([]event.Row, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queries = append(r.queries, f)
	if r.fail != nil {
		return nil, r.fail
	}
	var out []event.Row
	for _, row := range r.rows {
		if f.StreamKey != "" && row.StreamKey != f.StreamKey {
			continue
		}
		if f.OwnerOnly && (row.UserID == nil || *row.UserID != f.CallerUserID) {
			continue
		}
		if f.AfterSequence != nil && row.Sequence <= *f.AfterSequence {
			continue
		}
		if len(out) <= f.Limit {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *fakeRepo) Get(_ context.Context, eventID string) (*event.Row, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gets = append(r.gets, eventID)
	if r.fail != nil {
		return nil, r.fail
	}
	for _, row := range r.rows {
		if row.EventID == eventID {
			return &row, nil
		}
	}
	return nil, nil
}

func (r *fakeRepo) MaxSequence(context.Context) (int64, error) {
	r.reading <- struct{}{}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail != nil {
		return 0, r.fail
	}
	var highest int64
	for _, row := range r.rows {
		highest = max(highest, row.Sequence)
	}
	return highest, nil
}

func (r *fakeRepo) ReplayBatch(_ context.Context, streamKey, eventType string, after, bound int64, limit int) ([]event.Row, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replays = append(r.replays, notifier.Filter{StreamKey: streamKey, EventType: eventType})
	if r.replayFail != nil {
		return nil, r.replayFail
	}
	var out []event.Row
	for _, row := range r.rows {
		matches := (streamKey == "" || row.StreamKey == streamKey) && (eventType == "" || row.EventType == eventType)
		if matches && row.Sequence > after && row.Sequence <= bound && len(out) < limit {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *fakeRepo) appended(t *testing.T) repository.AppendInput {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.appends) != 1 {
		t.Fatalf("the repository saw %d appends, want 1", len(r.appends))
	}
	return r.appends[0]
}

func (r *fakeRepo) queried(t *testing.T) repository.QueryFilter {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.queries) != 1 {
		t.Fatalf("the repository saw %d queries, want 1", len(r.queries))
	}
	return r.queries[0]
}

func (r *fakeRepo) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.appends) + len(r.queries) + len(r.gets) + len(r.replays)
}

// fakeExport stands in for repository.Export: the caller's rows in the window, in pages.
type fakeExport struct {
	rows     []event.Row
	pageSize int
	fail     error
	// endless keeps emitting the first page until emit or the context stops it.
	endless  bool
	returned chan error

	mu      sync.Mutex
	queries []repository.ExportQuery
}

func (e *fakeExport) run(ctx context.Context, q repository.ExportQuery, emit func([]event.Row) error) (err error) {
	defer func() { e.returned <- err }()
	e.mu.Lock()
	e.queries = append(e.queries, q)
	e.mu.Unlock()
	if e.fail != nil {
		return e.fail
	}
	var owned []event.Row
	for _, row := range e.rows {
		if row.UserID != nil && *row.UserID == q.UserID {
			owned = append(owned, row)
		}
	}
	for page := range slices.Chunk(owned, max(e.pageSize, 1)) {
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := emit(page); err != nil {
				return err
			}
			if !e.endless {
				break
			}
		}
	}
	return nil
}

func (e *fakeExport) asked(t *testing.T) repository.ExportQuery {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.queries) != 1 {
		t.Fatalf("the export read ran %d times, want 1", len(e.queries))
	}
	return e.queries[0]
}

func (e *fakeExport) runs() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.queries)
}

// scriptedConn is the listener connection of a notifier the test drives by hand.
type scriptedConn struct {
	onNotify func(string)
	resolve  func(eventID string) (*event.Row, error)
	wake     chan struct{}
	lost     chan struct{}
}

func (c *scriptedConn) Listen(context.Context, string) error { return nil }

func (c *scriptedConn) Wait(ctx context.Context) error {
	select {
	case <-c.wake:
		return nil
	case <-c.lost:
		return errors.New("listener connection lost")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *scriptedConn) Resolve(_ context.Context, eventID, _ string, _ int) (*event.Row, error) {
	return c.resolve(eventID)
}

func (c *scriptedConn) Close(context.Context) error { return nil }

// notify delivers one NOTIFY body the way a live connection does: the callback, then Wait returns.
func (c *scriptedConn) notify(body string) {
	c.onNotify(body)
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *scriptedConn) drop() { close(c.lost) }

// notifyBody is the NOTIFY body the trigger sends for a row under the trim threshold.
func notifyBody(r event.Row) string {
	body, err := json.Marshal(map[string]any{
		"event_id": r.EventID, "event_type": r.EventType, "source_service": r.SourceService,
		"correlation_id": r.CorrelationID, "stream_key": r.StreamKey, "payload": r.Payload, "metadata": r.Metadata,
		"occurred_at": r.OccurredAt.Format(time.RFC3339Nano), "recorded_at": r.RecordedAt.Format(time.RFC3339Nano),
		"sequence": r.Sequence, "user_id": r.UserID,
	})
	if err != nil {
		panic(err)
	}
	return string(body)
}

type setup struct {
	rows       []event.Row
	config     map[string]*configv1.ConfigValue
	noNotifier bool
	resolve    func(eventID string) (*event.Row, error)
}

// harness is the real Server behind a bufconn gRPC server, over fakes the test scripts.
type harness struct {
	repo   *fakeRepo
	export *fakeExport
	conns  chan *scriptedConn
	wire   *wire
	client ledgerv1.LedgerServiceClient
}

func start(t *testing.T, s setup) *harness {
	t.Helper()
	h := &harness{
		repo:   newFakeRepo(s.rows...),
		export: &fakeExport{pageSize: event.ExportBatchSize, returned: make(chan error, 8)},
		conns:  make(chan *scriptedConn, 8),
	}
	var n *notifier.Notifier
	if !s.noNotifier {
		n = notifier.New(func(_ context.Context, onNotify func(string)) (notifier.Conn, error) {
			c := &scriptedConn{onNotify: onNotify, resolve: s.resolve, wake: make(chan struct{}, 1), lost: make(chan struct{})}
			h.conns <- c
			return c, nil
		}, func() int { return 2000 })
		n.Start(context.Background())
		t.Cleanup(n.Stop)
	}
	srv := New(h.repo, h.export.run, config.MustSnapshotWatcher("ledger", s.config), n, func() time.Time { return fixedNow })
	h.wire = serve(t, srv)
	h.client = h.wire.client(t)
	return h
}

// listener returns the notifier's next connection: the first one, or the one after a drop.
func (h *harness) listener(t *testing.T) *scriptedConn {
	t.Helper()
	select {
	case c := <-h.conns:
		return c
	case <-time.After(guard):
		t.Fatalf("the notifier dialed no connection within %s", guard)
		return nil
	}
}

type logRecord struct {
	level slog.Level
	attrs map[string]any
}

type logCapture struct {
	mu      sync.Mutex
	records map[string][]logRecord
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler       { return c }
func (c *logCapture) WithGroup(string) slog.Handler            { return c }
func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	rec := logRecord{level: r.Level, attrs: map[string]any{}}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.Any()
		return true
	})
	c.mu.Lock()
	defer c.mu.Unlock()
	c.records[r.Message] = append(c.records[r.Message], rec)
	return nil
}

// one returns the only record logged with msg.
func (c *logCapture) one(t *testing.T, msg string) logRecord {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.records[msg]) != 1 {
		t.Fatalf("%d records logged with %q, want 1", len(c.records[msg]), msg)
	}
	return c.records[msg][0]
}

func captureLogs(t *testing.T) *logCapture {
	t.Helper()
	capture := &logCapture{records: map[string][]logRecord{}}
	previous := slog.Default()
	slog.SetDefault(slog.New(capture))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return capture
}
