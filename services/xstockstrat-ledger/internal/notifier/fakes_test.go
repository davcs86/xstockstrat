package notifier

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/testdata"
)

// No t.Parallel() in this package: the tests share the listener gauge, the meter provider and slog.

// A wait that is still blocked after this long fails its test instead of hanging the run.
const guard = 5 * time.Second

// gate parks one caller at pass until the test opens it.
type gate struct{ parked, release chan struct{} }

func newGate() *gate { return &gate{make(chan struct{}), make(chan struct{})} }

func (g *gate) pass() {
	close(g.parked)
	<-g.release
}

func (g *gate) await(t *testing.T, what string) {
	t.Helper()
	select {
	case <-g.parked:
	case <-time.After(guard):
		t.Fatalf("%s was not reached within %s", what, guard)
	}
}

func (g *gate) open() { close(g.release) }

type resolveReply struct {
	row *event.Row
	err error
}

// resolveCall is one Conn.Resolve call, parked until the test answers it.
type resolveCall struct {
	conn       *fakeConn
	eventID    string
	recordedAt string
	timeoutMs  int
	bound      time.Duration
	reply      chan resolveReply
}

func (c *resolveCall) found(row event.Row) { c.reply <- resolveReply{row: &row} }
func (c *resolveCall) notFound()           { c.reply <- resolveReply{} }
func (c *resolveCall) fail(err error)      { c.reply <- resolveReply{err: err} }

// fakeConn is a scripted listener connection.
type fakeConn struct {
	h        *harness
	onNotify func(string)
	wake     chan struct{}
	waiting  chan struct{}
	lost     chan struct{}
	closed   chan struct{}

	waitOnce, closeOnce sync.Once

	mu      sync.Mutex
	listens []string
	lostErr error
	final   []string
}

func (c *fakeConn) Listen(_ context.Context, channel string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.listens = append(c.listens, channel)
	return nil
}

func (c *fakeConn) Wait(ctx context.Context) error {
	c.waitOnce.Do(func() { close(c.waiting) })
	select {
	case <-c.wake:
		return nil
	case <-c.lost:
		c.mu.Lock()
		final, err := c.final, c.lostErr
		c.final = nil
		c.mu.Unlock()
		for _, payload := range final {
			c.onNotify(payload)
		}
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *fakeConn) Resolve(ctx context.Context, eventID, recordedAtText string, timeoutMs int) (*event.Row, error) {
	call := &resolveCall{conn: c, eventID: eventID, recordedAt: recordedAtText, timeoutMs: timeoutMs, reply: make(chan resolveReply, 1)}
	if deadline, ok := ctx.Deadline(); ok {
		call.bound = time.Until(deadline)
	}
	c.h.resolves <- call
	select {
	case r := <-call.reply:
		return r.row, r.err
	case <-c.lost:
		c.mu.Lock()
		defer c.mu.Unlock()
		return nil, c.lostErr
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *fakeConn) Close(context.Context) error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}

// notify delivers one NOTIFY body the way a live connection does: the callback, then Wait returns.
func (c *fakeConn) notify(payload string) {
	c.onNotify(payload)
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// drop fails the connection: Wait first delivers the final bodies, then it and any Resolve return err.
func (c *fakeConn) drop(err error, final ...string) {
	c.mu.Lock()
	c.lostErr, c.final = err, final
	c.mu.Unlock()
	close(c.lost)
}

func (c *fakeConn) isClosed() bool {
	select {
	case <-c.closed:
		return true
	default:
		return false
	}
}

type fakeTimer struct {
	d  time.Duration
	ch chan time.Time
}

func (tm fakeTimer) fire() { tm.ch <- time.Time{} }

// harness runs a Notifier over scripted connections and a clock the test fires by hand.
type harness struct {
	n         *Notifier
	dialErr   func(attempt int) error
	dials     atomic.Int32
	timeoutMs atomic.Int64
	conns     chan *fakeConn
	timers    chan fakeTimer
	resolves  chan *resolveCall
	probeSeq  int64
}

func newHarness() *harness {
	h := &harness{
		dialErr:  func(int) error { return nil },
		conns:    make(chan *fakeConn, 64),
		timers:   make(chan fakeTimer, 64),
		resolves: make(chan *resolveCall, 64),
	}
	h.timeoutMs.Store(2000)
	h.n = New(h.dial, func() int { return int(h.timeoutMs.Load()) })
	h.n.after = func(d time.Duration) <-chan time.Time {
		tm := fakeTimer{d: d, ch: make(chan time.Time, 1)}
		h.timers <- tm
		return tm.ch
	}
	return h
}

func (h *harness) start(t *testing.T) {
	t.Helper()
	h.n.Start(context.Background())
	t.Cleanup(h.n.Stop)
}

// startConnected starts a notifier whose first dial succeeds and returns that connection.
func startConnected(t *testing.T) (*harness, *fakeConn) {
	t.Helper()
	h := newHarness()
	h.start(t)
	return h, h.connected(t)
}

func (h *harness) dial(_ context.Context, onNotify func(string)) (Conn, error) {
	if err := h.dialErr(int(h.dials.Add(1)) - 1); err != nil {
		return nil, err
	}
	c := &fakeConn{
		h: h, onNotify: onNotify,
		wake: make(chan struct{}, 1), waiting: make(chan struct{}), lost: make(chan struct{}), closed: make(chan struct{}),
	}
	h.conns <- c
	return c, nil
}

// connected returns the next connection once its connect sequence, the reconnect broadcast
// included, is over: the listener has reached its first Wait.
func (h *harness) connected(t *testing.T) *fakeConn {
	t.Helper()
	select {
	case c := <-h.conns:
		select {
		case <-c.waiting:
			return c
		case <-time.After(guard):
			t.Fatalf("the listener did not start waiting on its new connection within %s", guard)
		}
	case <-time.After(guard):
		t.Fatalf("no connection was dialed within %s", guard)
	}
	return nil
}

// timer returns the retry timer the listener is now blocked on.
func (h *harness) timer(t *testing.T) fakeTimer {
	t.Helper()
	select {
	case tm := <-h.timers:
		if tm.d != 2000*time.Millisecond {
			t.Fatalf("retry delay = %s, want 2s", tm.d)
		}
		return tm
	case <-time.After(guard):
		t.Fatalf("the listener asked for no retry timer within %s", guard)
	}
	return fakeTimer{}
}

func (h *harness) resolve(t *testing.T) *resolveCall {
	t.Helper()
	select {
	case call := <-h.resolves:
		return call
	case <-time.After(guard):
		t.Fatalf("no resolve was started within %s", guard)
	}
	return nil
}

func (h *harness) assertNoResolve(t *testing.T) {
	t.Helper()
	if n := len(h.resolves); n != 0 {
		t.Fatalf("%d resolve call(s) started, want none", n)
	}
}

const probeStream = "probe"

// settle returns once the listener has processed every notification delivered on c so far:
// the queue is drained in order, so a probe row reaching its own subscriber proves it.
func (h *harness) settle(t *testing.T, c *fakeConn) {
	t.Helper()
	probe := subscribe(h.n, Filter{StreamKey: probeStream})
	defer h.n.unsubscribe(probe.sub)
	h.probeSeq--
	c.notify(fullBody(row(h.probeSeq, onStream(probeStream))))
	probe.waitRows(t, 1)
}

func (h *harness) subscribed(sub *Subscription) bool {
	h.n.mu.Lock()
	defer h.n.mu.Unlock()
	_, ok := h.n.subs[sub]
	return ok
}

func (h *harness) subscribers() int {
	h.n.mu.Lock()
	defer h.n.mu.Unlock()
	return len(h.n.subs)
}

// recorder is a test subscriber: it drains its subscription into rows and keeps the ending it saw.
type recorder struct {
	sub   *Subscription
	rows  []event.Row
	ended bool
	gap   *GapError
}

func subscribe(n *Notifier, f Filter) *recorder { return &recorder{sub: n.Subscribe(f)} }

// poll skips the rows settle sends: an unfiltered subscriber receives them too.
func (r *recorder) poll() {
	rows, ended, gap := r.sub.take()
	for _, row := range rows {
		if row.StreamKey != probeStream || r.sub.filter.StreamKey == probeStream {
			r.rows = append(r.rows, row)
		}
	}
	r.ended, r.gap = ended, gap
}

func (r *recorder) waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.After(guard)
	for {
		r.poll()
		if ok() {
			return
		}
		select {
		case <-r.sub.wake:
		case <-deadline:
			t.Fatalf("subscriber: %s not seen within %s (rows %v, ended %v)", what, guard, sequences(r.rows), r.ended)
		}
	}
}

func (r *recorder) waitRows(t *testing.T, n int) {
	t.Helper()
	r.waitFor(t, "enough rows", func() bool { return len(r.rows) >= n })
}

func (r *recorder) waitEnded(t *testing.T) {
	t.Helper()
	r.waitFor(t, "an ending", func() bool { return r.ended })
}

func sequences(rows []event.Row) []int64 {
	out := make([]int64, len(rows))
	for i, r := range rows {
		out[i] = r.Sequence
	}
	return out
}

// row is the canonical fixture row at a sequence, with a matching event id ("e<sequence>").
func row(sequence int64, overrides ...func(*event.Row)) event.Row {
	return testdata.MakeEventRow(append([]func(*event.Row){func(r *event.Row) {
		r.Sequence = sequence
		r.EventID = "e" + strconv.FormatInt(sequence, 10)
	}}, overrides...)...)
}

func onStream(key string) func(*event.Row) { return func(r *event.Row) { r.StreamKey = key } }
func ofType(typ string) func(*event.Row)   { return func(r *event.Row) { r.EventType = typ } }
func large(r *event.Row)                   { r.Payload = testdata.LargePayload }

// fullBody is the NOTIFY body the trigger sends for a row under the trim threshold.
func fullBody(r event.Row) string {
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

// stateErr is a database error that carries a SQLSTATE, as the pgx connection returns it.
type stateErr struct{ state, text string }

func (e stateErr) Error() string    { return e.text }
func (e stateErr) SQLState() string { return e.state }

type logRecord struct {
	level slog.Level
	msg   string
	attrs map[string]any
}

type logCapture struct {
	mu      sync.Mutex
	records []logRecord
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler       { return c }
func (c *logCapture) WithGroup(string) slog.Handler            { return c }
func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	rec := logRecord{level: r.Level, msg: r.Message, attrs: map[string]any{}}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.Any()
		return true
	})
	c.mu.Lock()
	c.records = append(c.records, rec)
	c.mu.Unlock()
	return nil
}

func (c *logCapture) all() []logRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.records)
}

func (c *logCapture) withMessage(msg string) []logRecord {
	var out []logRecord
	for _, r := range c.all() {
		if r.msg == msg {
			out = append(out, r)
		}
	}
	return out
}

// failureWarns are the listener WARNs that carry consecutive_failures, in order.
func (c *logCapture) failureWarns() []logRecord {
	var out []logRecord
	for _, r := range c.all() {
		if _, ok := r.attrs["consecutive_failures"]; ok && r.level == slog.LevelWarn {
			out = append(out, r)
		}
	}
	return out
}

func captureLogs(t *testing.T) *logCapture {
	t.Helper()
	c := &logCapture{}
	prev := slog.Default()
	slog.SetDefault(slog.New(c))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return c
}

func meterReader(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()
	prev := otel.GetMeterProvider()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(mp)
	t.Cleanup(func() {
		otel.SetMeterProvider(prev)
		_ = mp.Shutdown(context.Background())
	})
	return reader
}

func collectMetric(t *testing.T, reader *sdkmetric.ManualReader, name string) metricdata.Aggregation {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == name {
				return m.Data
			}
		}
	}
	return nil
}

func listenerUp(t *testing.T, reader *sdkmetric.ManualReader) float64 {
	t.Helper()
	g, ok := collectMetric(t, reader, "ledger.notify.listener_up").(metricdata.Gauge[float64])
	if !ok || len(g.DataPoints) != 1 {
		t.Fatalf("ledger.notify.listener_up: want one gauge point, got %+v", g)
	}
	return g.DataPoints[0].Value
}

// listenerReconnects is 0 until the counter has been incremented once.
func listenerReconnects(t *testing.T, reader *sdkmetric.ManualReader) int64 {
	t.Helper()
	sum, ok := collectMetric(t, reader, "ledger.notify.listener_reconnects").(metricdata.Sum[int64])
	if !ok {
		return 0
	}
	var total int64
	for _, dp := range sum.DataPoints {
		total += dp.Value
	}
	return total
}

// fakeReplayer serves replay batches from rows, which must be in ascending sequence order.
type fakeReplayer struct {
	rows       []event.Row
	max        int64
	maxErr     error
	batchErr   error
	maxGate    *gate
	batchGates map[int]*gate
	sending    *atomic.Bool
	// reading is closed at the first bound read: the stream has subscribed by then.
	reading     chan struct{}
	readingOnce sync.Once

	mu       sync.Mutex
	batches  int
	inBatch  atomic.Bool
	overlaps atomic.Int32
}

func (r *fakeReplayer) MaxSequence(context.Context) (int64, error) {
	r.readingOnce.Do(func() { close(r.reading) })
	r.checkNoSend()
	if r.maxGate != nil {
		r.maxGate.pass()
	}
	if r.maxErr != nil {
		return 0, r.maxErr
	}
	if r.max != 0 || len(r.rows) == 0 {
		return r.max, nil
	}
	return r.rows[len(r.rows)-1].Sequence, nil
}

func (r *fakeReplayer) ReplayBatch(_ context.Context, streamKey, eventType string, after, bound int64, limit int) ([]event.Row, error) {
	r.checkNoSend()
	r.inBatch.Store(true)
	defer r.inBatch.Store(false)
	r.mu.Lock()
	r.batches++
	call := r.batches
	r.mu.Unlock()
	if g := r.batchGates[call]; g != nil {
		g.pass()
	}
	if r.batchErr != nil {
		return nil, r.batchErr
	}
	f := Filter{StreamKey: streamKey, EventType: eventType}
	var out []event.Row
	for _, row := range r.rows {
		if row.Sequence > after && row.Sequence <= bound && f.matches(row) && len(out) < limit {
			out = append(out, row)
		}
	}
	return out, nil
}

func (r *fakeReplayer) checkNoSend() {
	if r.sending != nil && r.sending.Load() {
		r.overlaps.Add(1)
	}
}

func (r *fakeReplayer) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.batches
}

func rowsThrough(last int64) []event.Row {
	rows := make([]event.Row, 0, last)
	for seq := int64(1); seq <= last; seq++ {
		rows = append(rows, row(seq))
	}
	return rows
}

// streamRun is one Stream call on its own goroutine with a recording send.
type streamRun struct {
	sent      chan event.Row
	got       []event.Row
	done      chan error
	cancel    context.CancelFunc
	sendGates map[int]*gate
	sendErrs  map[int]error
	sending   atomic.Bool
	sentCount int
}

func newStreamRun() *streamRun {
	return &streamRun{sent: make(chan event.Row, 8192), done: make(chan error, 1), sendGates: map[int]*gate{}, sendErrs: map[int]error{}}
}

// gateSend parks the n-th send (1-based) after it recorded its row.
func (s *streamRun) gateSend(n int) *gate {
	g := newGate()
	s.sendGates[n] = g
	return g
}

// run returns once the stream has subscribed: a row notified from then on reaches it.
func (s *streamRun) run(t *testing.T, h *harness, r *fakeReplayer, f Filter, from int64) {
	t.Helper()
	r.sending, r.reading = &s.sending, make(chan struct{})
	defer func() {
		select {
		case <-r.reading:
		case <-time.After(guard):
			t.Fatalf("the stream did not read its replay bound within %s", guard)
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go func() {
		s.done <- Stream(ctx, h.n, r, f, from, func(row event.Row) error {
			s.sending.Store(true)
			defer s.sending.Store(false)
			if r.inBatch.Load() {
				r.overlaps.Add(1)
			}
			s.sentCount++
			if err := s.sendErrs[s.sentCount]; err != nil {
				return err
			}
			s.sent <- row
			if g := s.sendGates[s.sentCount]; g != nil {
				g.pass()
			}
			return nil
		})
	}()
}

func (s *streamRun) waitSent(t *testing.T, n int) {
	t.Helper()
	deadline := time.After(guard)
	for len(s.got) < n {
		select {
		case row := <-s.sent:
			s.got = append(s.got, row)
		case <-deadline:
			t.Fatalf("stream delivered %d rows within %s, want %d", len(s.got), guard, n)
		}
	}
}

// result waits for Stream to return and collects every row it delivered.
func (s *streamRun) result(t *testing.T) error {
	t.Helper()
	select {
	case err := <-s.done:
		for {
			select {
			case row := <-s.sent:
				s.got = append(s.got, row)
			default:
				return err
			}
		}
	case <-time.After(guard):
		t.Fatalf("Stream did not return within %s", guard)
	}
	return nil
}

func (s *streamRun) running() bool { return len(s.done) == 0 }
