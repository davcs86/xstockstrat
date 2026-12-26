//go:build dbtest

package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/xstockstrat/ledger/internal/dbtls"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/notifier"
	"github.com/xstockstrat/ledger/internal/testdata"
)

// The listener shares ledger_stream_all with every other writer of this database: each test
// subscribes to its own run-scoped stream key and never assumes an absolute sequence.

// The service hands the repository to notifier.Stream as it is: no adapter exists.
var _ notifier.Replayer = (*EventRepo)(nil)

func listenerConfig(t *testing.T) *pgx.ConnConfig {
	t.Helper()
	cfg, err := dbtls.ConnConfig(testURL(t), "")
	if err != nil {
		t.Fatalf("dbtls.ConnConfig: %v", err)
	}
	return cfg
}

// resolveHook runs before a real resolve; answered true makes its row and error the result.
type resolveHook func(ctx context.Context, l *listenConn) (answered bool, row *event.Row, err error)

type hookedConn struct {
	*listenConn
	before resolveHook
}

func (c hookedConn) Resolve(ctx context.Context, eventID, recordedAtText string, timeoutMs int) (*event.Row, error) {
	if c.before != nil {
		if answered, row, err := c.before(ctx, c.listenConn); answered {
			return row, err
		}
	}
	return c.listenConn.Resolve(ctx, eventID, recordedAtText, timeoutMs)
}

// startListener runs the production listener and reports each connection it opens.
func startListener(t *testing.T, timeoutMs int, before resolveHook) (*notifier.Notifier, <-chan *listenConn) {
	t.Helper()
	timeout := func() int { return timeoutMs }
	dial := DialListener(listenerConfig(t), timeout)
	conns := make(chan *listenConn, 8)
	n := notifier.New(func(ctx context.Context, onNotify func(string)) (notifier.Conn, error) {
		conn, err := dial(ctx, onNotify)
		if err != nil {
			return nil, err
		}
		l := conn.(*listenConn)
		conns <- l
		return hookedConn{listenConn: l, before: before}, nil
	}, timeout)
	n.Start(context.Background())
	t.Cleanup(n.Stop)
	if len(conns) != 1 {
		t.Fatal("the listener's first connect attempt failed")
	}
	return n, conns
}

func nextConn(t *testing.T, conns <-chan *listenConn) *listenConn {
	t.Helper()
	select {
	case l := <-conns:
		return l
	case <-time.After(guard):
		t.Fatalf("the listener opened no connection within %s", guard)
		return nil
	}
}

// replaySignal closes replayed when the stream's replay has read its last batch.
type replaySignal struct {
	*EventRepo
	once     sync.Once
	replayed chan struct{}
}

func (r *replaySignal) ReplayBatch(ctx context.Context, streamKey, eventType string, after, bound int64, limit int) ([]event.Row, error) {
	rows, err := r.EventRepo.ReplayBatch(ctx, streamKey, eventType, after, bound, limit)
	if err != nil || len(rows) < limit {
		r.once.Do(func() { close(r.replayed) })
	}
	return rows, err
}

// liveStream is one notifier.Stream call on its own goroutine.
type liveStream struct {
	rows   chan event.Row
	done   chan error
	cancel context.CancelFunc
	// hold, when set, parks every send until it is closed: a reader that has stopped reading.
	hold chan struct{}
}

// openStream returns once the stream has subscribed and its replay read is complete: rows appended
// from then on reach it live.
func openStream(t *testing.T, n *notifier.Notifier, repo *EventRepo, f notifier.Filter, from int64, hold chan struct{}) *liveStream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s := &liveStream{rows: make(chan event.Row, 64), done: make(chan error, 1), cancel: cancel, hold: hold}
	replay := &replaySignal{EventRepo: repo, replayed: make(chan struct{})}
	go func() {
		s.done <- notifier.Stream(ctx, n, replay, f, from, func(row event.Row) error {
			if s.hold != nil {
				<-s.hold
			}
			s.rows <- row
			return nil
		})
	}()
	select {
	case <-replay.replayed:
	case <-time.After(guard):
		t.Fatalf("the stream's replay did not complete within %s", guard)
	}
	return s
}

func (s *liveStream) next(t *testing.T) event.Row {
	t.Helper()
	select {
	case row := <-s.rows:
		return row
	case err := <-s.done:
		t.Fatalf("the stream ended with %v while a row was expected", err)
	case <-time.After(guard):
		t.Fatalf("no row arrived within %s", guard)
	}
	return event.Row{}
}

func (s *liveStream) ended(t *testing.T, within time.Duration) error {
	t.Helper()
	select {
	case err := <-s.done:
		return err
	case <-time.After(within):
		t.Fatalf("the stream did not end within %s", within)
		return nil
	}
}

// delivered empties what the stream has sent; call it after the stream ended or while it is quiet.
func (s *liveStream) delivered() []string {
	var ids []string
	for {
		select {
		case row := <-s.rows:
			ids = append(ids, row.EventID)
		default:
			return ids
		}
	}
}

func nextSequence(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	var next int64
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(MAX(sequence), 0) + 1 FROM ledger.events`).Scan(&next); err != nil {
		t.Fatalf("read the next sequence: %v", err)
	}
	return next
}

func large(r *event.Row) { r.Payload = testdata.LargePayload }

func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && bytes.Equal(mustJSON(x), mustJSON(y))
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func assertSameRow(t *testing.T, got, want event.Row) {
	t.Helper()
	text := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}
	if got.EventID != want.EventID || got.EventType != want.EventType || got.SourceService != want.SourceService ||
		got.StreamKey != want.StreamKey || got.Sequence != want.Sequence ||
		text(got.CorrelationID) != text(want.CorrelationID) || text(got.UserID) != text(want.UserID) ||
		!bytes.Equal(got.Payload, want.Payload) || !bytes.Equal(got.Metadata, want.Metadata) ||
		!got.OccurredAt.Equal(want.OccurredAt) || !got.RecordedAt.Equal(want.RecordedAt) {
		t.Errorf("row differs from the stored row:\n got %+v\nwant %+v", got, want)
	}
}

// recordedAtText is recorded_at as the NOTIFY trigger prints it in a stub.
func recordedAtText(t *testing.T, pool *pgxpool.Pool, eventID string) string {
	t.Helper()
	var text string
	err := pool.QueryRow(context.Background(), `SELECT to_json(recorded_at) #>> '{}' FROM ledger.events WHERE event_id = $1`, eventID).Scan(&text)
	if err != nil {
		t.Fatalf("read recorded_at text: %v", err)
	}
	return text
}

func statementTimeoutMs(t *testing.T, l *listenConn) int {
	t.Helper()
	var ms int
	err := l.conn.QueryRow(context.Background(), `SELECT setting::int FROM pg_settings WHERE name = 'statement_timeout'`).Scan(&ms)
	if err != nil {
		t.Fatalf("read the session statement_timeout: %v", err)
	}
	return ms
}

var chunkRelation = regexp.MustCompile(`^_hyper_\d+_\d+_chunk$`)

func chunkScans(node map[string]any) int {
	n := 0
	if name, _ := node["Relation Name"].(string); chunkRelation.MatchString(name) {
		n++
	}
	children, _ := node["Plans"].([]any)
	for _, child := range children {
		if plan, ok := child.(map[string]any); ok {
			n += chunkScans(plan)
		}
	}
	return n
}

// @AC-1 @248 / AC-6: a LargePayload append reaches a live stream as the stored row, through one
// primary-key read that the stub's recorded_at text confines to one chunk.
func TestListener_TrimmedLiveRowResolvesToTheStoredRow(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	n, _ := startListener(t, 2000, nil)
	ctx, cancel := context.WithTimeout(context.Background(), guard)
	defer cancel()

	raw, err := pgx.ConnectConfig(ctx, listenerConfig(t))
	if err != nil {
		t.Fatalf("open the observing connection: %v", err)
	}
	defer func() { _ = raw.Close(context.Background()) }()
	if _, err := raw.Exec(ctx, `LISTEN ledger_stream_all`); err != nil {
		t.Fatalf("LISTEN: %v", err)
	}

	streamKey := "order:" + runID()
	s := openStream(t, n, repo, notifier.Filter{StreamKey: streamKey}, nextSequence(t, pool), nil)
	correlation, owner := "corr-42", "user-7"
	appended := newRow(streamKey, large, ownedBy(owner), func(r *event.Row) {
		r.CorrelationID = &correlation
		r.Metadata = json.RawMessage(`{"broker":"alpaca"}`)
		r.RecordedAt = time.Now().UTC().Truncate(time.Millisecond).Add(789 * time.Microsecond)
	})
	eventID, sequence := mustAppend(t, repo, appendInput(appended))

	live := s.next(t)
	stored, err := repo.Get(ctx, eventID)
	if err != nil || stored == nil {
		t.Fatalf("Get(%s) = %v, %v", eventID, stored, err)
	}
	assertSameRow(t, live, *stored)
	if live.Sequence != sequence || !sameJSON(live.Payload, testdata.LargePayload) || !sameJSON(live.Metadata, appended.Metadata) ||
		live.CorrelationID == nil || *live.CorrelationID != correlation || live.UserID == nil || *live.UserID != owner {
		t.Errorf("live row %+v, want the appended 8000-byte payload, metadata, correlation_id and user_id", live)
	}

	var stub map[string]any
	for stub["event_id"] != eventID {
		notification, err := raw.WaitForNotification(ctx)
		if err != nil {
			t.Fatalf("the appended event's NOTIFY was not observed: %v", err)
		}
		stub = nil
		if err := json.Unmarshal([]byte(notification.Payload), &stub); err != nil {
			t.Fatalf("NOTIFY body %q: %v", notification.Payload, err)
		}
	}
	keys := make([]string, 0, len(stub))
	for key := range stub {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"event_id", "event_type", "recorded_at", "sequence", "stream_key"}) {
		t.Fatalf("NOTIFY body keys = %v, want the trimmed stub's five keys and no payload", keys)
	}
	recordedAt, _ := stub["recorded_at"].(string)

	var planJSON []byte
	if err := pool.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+resolveEventSQL, eventID, recordedAt).Scan(&planJSON); err != nil {
		t.Fatalf("EXPLAIN the resolve read: %v", err)
	}
	var plan []struct {
		Plan map[string]any `json:"Plan"`
	}
	if err := json.Unmarshal(planJSON, &plan); err != nil || len(plan) != 1 {
		t.Fatalf("plan %s: %v", planJSON, err)
	}
	if got := chunkScans(plan[0].Plan); got != 1 {
		t.Errorf("the resolve read scans %d chunks, want exactly 1:\n%s", got, planJSON)
	}
	if got := count(t, pool, "SELECT count(*) FROM ("+resolveEventSQL+") found", eventID, recordedAt); got != 1 {
		t.Errorf("the stub's recorded_at text %q matches %d rows, want 1", recordedAt, got)
	}
}

// @AC-4 @248, R-4: the resolve never borrows the query pool.
func TestListener_ResolveDoesNotUseTheQueryPool(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	n, _ := startListener(t, 2000, nil)
	streamKey := "order:" + runID()
	stopped := make(chan struct{})
	s := openStream(t, n, repo, notifier.Filter{StreamKey: streamKey}, nextSequence(t, pool), stopped)

	big := appendInput(newRow(streamKey, large))
	small := appendInput(newRow(streamKey))
	bigID, _ := mustAppend(t, repo, big)
	if got := appendWithin(t, repo, small); got.err != nil {
		t.Fatalf("Append while the reader is stalled: %v", got.err)
	}

	held, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatalf("acquire the pool's only connection: %v", err)
	}
	heldBig := appendInput(newRow(streamKey, large))
	var sequence int64
	var recordedAt time.Time
	defer held.Release()
	if err := held.QueryRow(context.Background(), insertEventSQL, heldBig.insertArgs()...).Scan(&sequence, &recordedAt); err != nil {
		t.Fatalf("insert on the held connection: %v", err)
	}
	close(stopped)
	got := []string{s.next(t).EventID, s.next(t).EventID}
	third := s.next(t)

	if want := []string{bigID, small.EventID}; !slices.Equal(got, want) {
		t.Errorf("delivered %v, want %v in order", got, want)
	}
	if third.EventID != heldBig.EventID || !sameJSON(third.Payload, testdata.LargePayload) {
		t.Errorf("with the pool's only connection held, the stream got %s (%d payload bytes), want the trimmed row %s resolved",
			third.EventID, len(third.Payload), heldBig.EventID)
	}
}

// @AC-6 @AC-7 @248 / AC-7: an unresolved stub ends the stream with a gap and delivers nothing
// after it; a replay from the stub's sequence recovers the rows.
func TestListener_UnresolvedStubEndsTheStreamAndAReplayRecoversTheRows(t *testing.T) {
	for _, tc := range []struct {
		name     string
		err      error
		notFound bool
		message  string
	}{
		{name: "read error", err: errors.New("injected resolve failure"), message: "ledger event %s could not be resolved: injected resolve failure"},
		{name: "no row", notFound: true, message: "ledger event %s not found while resolving trimmed notification"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testPool(t)
			repo := NewEventRepo(pool)
			var once sync.Once
			n, _ := startListener(t, 2000, func(context.Context, *listenConn) (answered bool, row *event.Row, err error) {
				once.Do(func() { answered = true })
				return answered, nil, tc.err
			})
			streamKey := "order:" + runID()
			f := notifier.Filter{StreamKey: streamKey}
			s := openStream(t, n, repo, f, nextSequence(t, pool), nil)

			e10, _ := mustAppend(t, repo, appendInput(newRow(streamKey)))
			e11, e11Sequence := mustAppend(t, repo, appendInput(newRow(streamKey, large)))
			e12, _ := mustAppend(t, repo, appendInput(newRow(streamKey)))

			var gap *notifier.GapError
			if err := s.ended(t, guard); !errors.As(err, &gap) || gap.NotFound != tc.notFound || gap.Message != expand(tc.message, e11) {
				t.Fatalf("the stream ended with %v, want the gap for %s (NotFound=%v)", err, e11, tc.notFound)
			}
			if got := s.delivered(); !slices.Equal(got, []string{e10}) {
				t.Errorf("delivered %v, want only %v: nothing from the stub on", got, []string{e10})
			}

			replay := openStream(t, n, repo, f, e11Sequence, nil)
			first, second := replay.next(t), replay.next(t)
			if first.EventID != e11 || second.EventID != e12 || !sameJSON(first.Payload, testdata.LargePayload) {
				t.Errorf("the replay delivered %s, %s; want %s with its full payload, then %s", first.EventID, second.EventID, e11, e12)
			}
			replay.cancel()
			if err := replay.ended(t, guard); !errors.Is(err, context.Canceled) {
				t.Errorf("the replay stream ended with %v, want context.Canceled", err)
			}
			if extra := replay.delivered(); len(extra) != 0 {
				t.Errorf("the replay delivered %v beyond the two rows", extra)
			}
		})
	}
}

func expand(message, eventID string) string {
	return string(bytes.ReplaceAll([]byte(message), []byte("%s"), []byte(eventID)))
}

// @AC-9 @248 / LEDGER-8: a resolve past statement_timeout ends only the matching stream, within
// twice the bound, and the listener connection survives.
func TestListener_ResolvePastStatementTimeoutEndsOnlyTheMatchingStream(t *testing.T) {
	const bound = 200 * time.Millisecond
	pool := testPool(t)
	repo := NewEventRepo(pool)
	n, conns := startListener(t, int(bound.Milliseconds()), func(ctx context.Context, l *listenConn) (bool, *event.Row, error) {
		if _, err := l.conn.Exec(ctx, `SELECT pg_sleep(1)`); err != nil {
			return true, nil, serverError(err)
		}
		return false, nil, nil
	})
	nextConn(t, conns)
	streamKey := "order:" + runID()
	from := nextSequence(t, pool)
	matching := openStream(t, n, repo, notifier.Filter{StreamKey: streamKey, EventType: "order.filled"}, from, nil)
	other := openStream(t, n, repo, notifier.Filter{StreamKey: streamKey, EventType: "account.balance.synced"}, from, nil)

	e10, _ := mustAppend(t, repo, appendInput(newRow(streamKey)))
	if got := matching.next(t); got.EventID != e10 {
		t.Fatalf("first live row = %s, want %s", got.EventID, e10)
	}
	started := time.Now()
	e11, e11Sequence := mustAppend(t, repo, appendInput(newRow(streamKey, large)))
	e12, _ := mustAppend(t, repo, appendInput(newRow(streamKey)))
	err := matching.ended(t, 2*time.Second)
	elapsed := time.Since(started)

	var gap *notifier.GapError
	if !errors.As(err, &gap) || gap.NotFound || gap.Message != "ledger event "+e11+" could not be resolved: canceling statement due to statement timeout" {
		t.Fatalf("the matching stream ended with %v, want the unavailable gap carrying the server's timeout message", err)
	}
	if elapsed >= 2*bound {
		t.Errorf("the stream ended after %s, want under %s", elapsed, 2*bound)
	}
	if got := matching.delivered(); len(got) != 0 {
		t.Errorf("delivered %v after the first row, want neither %s nor %s", got, e11, e12)
	}
	if len(other.done) != 0 || len(other.rows) != 0 {
		t.Error("the non-matching stream was ended or written to")
	}

	replay := openStream(t, n, repo, notifier.Filter{StreamKey: streamKey}, e11Sequence, nil)
	first, second := replay.next(t), replay.next(t)
	if first.EventID != e11 || second.EventID != e12 || !sameJSON(first.Payload, testdata.LargePayload) {
		t.Errorf("the replay delivered %s, %s; want %s with its full payload, then %s", first.EventID, second.EventID, e11, e12)
	}

	synced, _ := mustAppend(t, repo, appendInput(newRow(streamKey, func(r *event.Row) { r.EventType = "account.balance.synced" })))
	if got := other.next(t); got.EventID != synced {
		t.Errorf("the non-matching stream got %s after the timeout, want %s", got.EventID, synced)
	}
	if len(conns) != 0 {
		t.Error("the listener connection was replaced after a statement timeout: SQLSTATE 57014 must keep it")
	}
}

// D-20, D-22: losing the listener's backend ends every stream OK; the next stream is served by the
// replacement connection. Only this test's own listener backend is terminated.
func TestListener_ReconnectsAfterItsBackendIsTerminated(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	n, conns := startListener(t, 2000, nil)
	first := nextConn(t, conns)
	streamKey := "order:" + runID()
	f := notifier.Filter{StreamKey: streamKey}
	s := openStream(t, n, repo, f, nextSequence(t, pool), nil)
	before, beforeSequence := mustAppend(t, repo, appendInput(newRow(streamKey)))
	if got := s.next(t); got.EventID != before {
		t.Fatalf("live row = %s, want %s", got.EventID, before)
	}

	pid := first.conn.PgConn().PID()
	var terminated bool
	if err := pool.QueryRow(context.Background(), `SELECT pg_terminate_backend($1)`, int64(pid)).Scan(&terminated); err != nil || !terminated {
		t.Fatalf("pg_terminate_backend(%d) = %v, %v", pid, terminated, err)
	}
	while, _ := mustAppend(t, repo, appendInput(newRow(streamKey)))
	if err := s.ended(t, 2*guard); err != nil {
		t.Fatalf("the stream ended with %v, want nil for a reconnect", err)
	}
	second := nextConn(t, conns)
	if second.conn.PgConn().PID() == pid || !first.conn.IsClosed() {
		t.Errorf("replacement backend %d, first closed %v; want a new backend and the lost connection closed", second.conn.PgConn().PID(), first.conn.IsClosed())
	}

	resumed := openStream(t, n, repo, f, beforeSequence+1, nil)
	if got := resumed.next(t); got.EventID != while {
		t.Errorf("the resumed stream's first row = %s, want %s, appended while the listener was down", got.EventID, while)
	}
	after, _ := mustAppend(t, repo, appendInput(newRow(streamKey, large)))
	if got := resumed.next(t); got.EventID != after || !sameJSON(got.Payload, testdata.LargePayload) {
		t.Errorf("the resumed stream's live row = %s, want %s resolved on the replacement connection", got.EventID, after)
	}
}

func dialListener(t *testing.T, timeoutMs int) *listenConn {
	t.Helper()
	conn, err := DialListener(listenerConfig(t), func() int { return timeoutMs })(context.Background(), func(string) {})
	if err != nil {
		t.Fatalf("dial the listener connection: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn.(*listenConn)
}

func TestListenConn_ResolveReadsTheRowByItsPrimaryKey(t *testing.T) {
	pool := testPool(t)
	repo := NewEventRepo(pool)
	ctx := context.Background()
	l := dialListener(t, 2000)
	eventID, _ := mustAppend(t, repo, appendInput(newRow("order:"+runID(), ownedBy("user-7"))))
	text := recordedAtText(t, pool, eventID)

	got, err := l.Resolve(ctx, eventID, text, 2000)
	if err != nil || got == nil {
		t.Fatalf("Resolve = %v, %v", got, err)
	}
	stored, err := repo.Get(ctx, eventID)
	if err != nil || stored == nil {
		t.Fatalf("Get = %v, %v", stored, err)
	}
	assertSameRow(t, *got, *stored)

	if got, err := l.Resolve(ctx, uuid.NewString(), text, 2000); got != nil || err != nil {
		t.Errorf("Resolve of an unknown event = %v, %v; want nil, nil", got, err)
	}
	if got, err := l.Resolve(ctx, eventID, "2001-01-01T00:00:00+00:00", 2000); got != nil || err != nil {
		t.Errorf("Resolve with another recorded_at = %v, %v; want nil, nil", got, err)
	}
}

// @AC-9 @248: the session bound is set at connect and again only when the configured value changes.
func TestListenConn_StatementTimeoutFollowsTheConfiguredValue(t *testing.T) {
	ctx := context.Background()
	l := dialListener(t, 1500)
	if got := statementTimeoutMs(t, l); got != 1500 {
		t.Fatalf("session statement_timeout = %d ms at connect, want 1500", got)
	}
	resolve := func(timeoutMs int) {
		t.Helper()
		if _, err := l.Resolve(ctx, uuid.NewString(), "2001-01-01T00:00:00+00:00", timeoutMs); err != nil {
			t.Fatalf("Resolve: %v", err)
		}
	}
	// A value set behind the connection's back shows whether Resolve issued a SET of its own.
	if _, err := l.conn.Exec(ctx, `SET statement_timeout = 1234`); err != nil {
		t.Fatal(err)
	}
	resolve(1500)
	if got := statementTimeoutMs(t, l); got != 1234 {
		t.Errorf("statement_timeout = %d ms after a resolve with the unchanged value, want 1234: no SET expected", got)
	}
	resolve(200)
	if got := statementTimeoutMs(t, l); got != 200 {
		t.Errorf("statement_timeout = %d ms after the value changed to 200, want 200", got)
	}
	if _, err := l.conn.Exec(ctx, `SET statement_timeout = 1234`); err != nil {
		t.Fatal(err)
	}
	resolve(200)
	if got := statementTimeoutMs(t, l); got != 1234 {
		t.Errorf("statement_timeout = %d ms after a second resolve at 200, want 1234: no SET expected", got)
	}
	if other := dialListener(t, 200); statementTimeoutMs(t, other) != 200 {
		t.Error("a second connection did not open with its own statement_timeout")
	}
}

func TestListenConn_ResolveErrors(t *testing.T) {
	ctx := context.Background()
	var state interface{ SQLState() string }

	t.Run("a server error reads as its primary message and keeps its SQLSTATE", func(t *testing.T) {
		l := dialListener(t, 2000)
		_, err := l.Resolve(ctx, "not-a-uuid", "2001-01-01T00:00:00+00:00", 2000)
		if err == nil || err.Error() != `invalid input syntax for type uuid: "not-a-uuid"` || !errors.As(err, &state) || state.SQLState() != "22P02" {
			t.Errorf("Resolve = %v, want the server's primary message with SQLSTATE 22P02", err)
		}
	})
	t.Run("statement_timeout is SQLSTATE 57014 and keeps the connection", func(t *testing.T) {
		l := dialListener(t, 100)
		_, err := l.conn.Exec(ctx, `SELECT pg_sleep(1)`)
		err = serverError(err)
		if err == nil || err.Error() != "canceling statement due to statement timeout" || !errors.As(err, &state) || state.SQLState() != "57014" {
			t.Fatalf("a statement past the session bound = %v, want SQLSTATE 57014 with the server's message", err)
		}
		if got, err := l.Resolve(ctx, uuid.NewString(), "2001-01-01T00:00:00+00:00", 100); got != nil || err != nil || l.conn.IsClosed() {
			t.Errorf("after the timeout: Resolve = %v, %v, closed %v; want the connection still usable", got, err, l.conn.IsClosed())
		}
	})
	t.Run("a client-side error is returned as it is", func(t *testing.T) {
		l := dialListener(t, 2000)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		_, err := l.Resolve(cancelled, uuid.NewString(), "2001-01-01T00:00:00+00:00", 2000)
		var rewritten *resolveError
		if !errors.Is(err, context.Canceled) || errors.As(err, &rewritten) {
			t.Errorf("Resolve under a cancelled context = %v, want context.Canceled unchanged", err)
		}
	})
}
