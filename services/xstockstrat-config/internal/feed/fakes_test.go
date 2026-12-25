package feed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/testdata"
	"github.com/xstockstrat/config/internal/value"
)

// No t.Parallel() in this package: the tests share the slog default and the meter provider.

const acme = testdata.Namespace

var (
	errBoom       = errors.New("boom")
	errTerminated = errors.New("terminating connection due to administrator command")
	acmePair      = pair{acme, value.Staging}
)

// rig is a feed over scripted fakes, inside a synctest bubble: time is virtual, and settle returns
// once every goroutine waits.
type rig struct {
	t    *testing.T
	feed *Feed

	mu     sync.Mutex
	events []string // LISTENs, reads and acquires, in order
	global map[pair][]value.Row
	users  map[string][]value.Row
	// before runs at the start of a read or an acquire of that name; it may block or fail it.
	before map[string]func() error
	conns  []*fakeConn
	mute   bool // new connections do not echo heartbeats

	logs   *logBuffer
	reader *sdkmetric.ManualReader
}

func newRig(t *testing.T, options Options, rows ...value.Row) *rig {
	t.Helper()
	r := &rig{
		t: t, global: map[pair][]value.Row{}, users: map[string][]value.Row{}, before: map[string]func() error{},
		logs: &logBuffer{}, reader: sdkmetric.NewManualReader(),
	}
	r.set(rows...)

	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(r.logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	provider := otel.GetMeterProvider()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(r.reader)))
	r.feed = New(r, r.acquire, options)
	t.Cleanup(func() {
		r.feed.Stop()
		slog.SetDefault(previous)
		otel.SetMeterProvider(provider)
	})
	return r
}

func started(t *testing.T, options Options, rows ...value.Row) *rig {
	t.Helper()
	r := newRig(t, options, rows...)
	if err := r.feed.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	synctest.Wait()
	return r
}

// set replaces the global rows of the namespaces it is given rows for.
func (r *rig) set(rows ...value.Row) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fresh := map[pair][]value.Row{}
	for _, row := range rows {
		p := pair{row.Namespace, row.Environment}
		fresh[p] = append(fresh[p], row)
	}
	for p, rows := range fresh {
		r.global[p] = rows
	}
}

func (r *rig) clear(p pair) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.global, p)
}

func (r *rig) setUser(userID string, rows ...value.Row) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users[userID] = rows
}

// hook installs fn for name, or removes it when nil.
func (r *rig) hook(name string, fn func() error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.before[name] = fn
}

func (r *rig) failing(name string, err error) { r.hook(name, func() error { return err }) }

// hold blocks every call of name until the returned function is called with the calls' outcome.
func (r *rig) hold(name string) (release func(error)) {
	gate := make(chan error)
	r.hook(name, func() error { return <-gate })
	return func(err error) {
		r.hook(name, nil)
		gate <- err
		synctest.Wait()
	}
}

func (r *rig) enter(name, event string) error {
	r.mu.Lock()
	r.events = append(r.events, event)
	fn := r.before[name]
	r.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return nil
}

func (r *rig) Globals(context.Context) ([]value.Row, error) {
	if err := r.enter("globals", "globals"); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var rows []value.Row
	for _, group := range r.global {
		rows = append(rows, group...)
	}
	return rows, nil
}

func (r *rig) Namespace(_ context.Context, namespace, environment string) ([]value.Row, error) {
	if err := r.enter("namespace", "namespace "+namespace+" "+environment); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.global[pair{namespace, environment}]), nil
}

func (r *rig) User(_ context.Context, _, _, userID string) ([]value.Row, error) {
	if err := r.enter("user", "user "+userID); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.users[userID]), nil
}

func (r *rig) acquire(context.Context) (Conn, error) {
	if err := r.enter("acquire", "acquire"); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	c := &fakeConn{rig: r, mute: r.mute, notes: make(chan *Notification, 100), lost: make(chan error, 1)}
	r.conns = append(r.conns, c)
	return c, nil
}

func (r *rig) eventLog() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events)
}

func (r *rig) countEvents(event string) (n int) {
	for _, e := range r.eventLog() {
		if e == event {
			n++
		}
	}
	return n
}

// conn is the i-th connection acquired so far.
func (r *rig) conn(i int) *fakeConn {
	r.t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if i >= len(r.conns) {
		r.t.Fatalf("connection %d was not acquired; there are %d", i, len(r.conns))
	}
	return r.conns[i]
}

func (r *rig) acquired() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.conns)
}

// notify delivers a config_changed notification on the newest connection and lets it be handled.
func (r *rig) notify(payload string) {
	r.t.Helper()
	r.conn(r.acquired() - 1).notes <- &Notification{channelChanged, payload}
	synctest.Wait()
}

func (r *rig) changed() { r.t.Helper(); r.notify(`{"namespace":"acme","environment":"staging"}`) }

func (r *rig) after(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func (r *rig) metrics() map[string]float64 {
	r.t.Helper()
	var rm metricdata.ResourceMetrics
	if err := r.reader.Collect(context.Background(), &rm); err != nil {
		r.t.Fatal(err)
	}
	out := map[string]float64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			switch data := m.Data.(type) {
			case metricdata.Gauge[float64]:
				for _, dp := range data.DataPoints {
					out[m.Name] = dp.Value
				}
			case metricdata.Sum[int64]:
				for _, dp := range data.DataPoints {
					reason, _ := dp.Attributes.Value("reason")
					out[strings.TrimSuffix(m.Name+"/"+reason.AsString(), "/")] = float64(dp.Value)
				}
			}
		}
	}
	return out
}

type fakeConn struct {
	rig   *rig
	mute  bool
	notes chan *Notification
	lost  chan error

	mu     sync.Mutex
	beats  []string
	broken bool
	closed bool
	// notifyErr and notifyHold script Notify.
	notifyErr  error
	notifyHold bool
}

func (c *fakeConn) Listen(ctx context.Context, channel string) error {
	if err := c.rig.enter("listen", "LISTEN "+channel); err != nil {
		return err
	}
	return ctx.Err()
}

func (c *fakeConn) Wait(ctx context.Context, until time.Time) (*Notification, bool, error) {
	select {
	case n := <-c.notes:
		return n, false, nil
	default:
	}
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	select {
	case n := <-c.notes:
		return n, false, nil
	case err := <-c.lost:
		c.mu.Lock()
		defer c.mu.Unlock()
		c.broken = true
		return nil, false, err
	case <-ctx.Done():
		return nil, false, ctx.Err()
	case <-timer.C:
		return nil, true, nil
	}
}

func (c *fakeConn) Notify(ctx context.Context, channel, payload string) error {
	c.mu.Lock()
	c.beats = append(c.beats, payload)
	err, hold := c.notifyErr, c.notifyHold
	c.mu.Unlock()
	if hold {
		<-ctx.Done()
		return ctx.Err()
	}
	if err == nil && !c.mute {
		c.notes <- &Notification{channel, payload}
	}
	return err
}

func (c *fakeConn) Broken() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.broken
}

func (c *fakeConn) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
}

func (c *fakeConn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

func (c *fakeConn) beatCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.beats)
}

func (c *fakeConn) lose(err error) {
	c.lost <- err
	synctest.Wait()
}

// client is one Watch call. Its send blocks while it is stuck.
type client struct {
	t      *testing.T
	cancel context.CancelFunc

	mu      sync.Mutex
	msgs    []*configv1.ConfigSnapshot
	ended   bool
	err     error
	stuck   chan struct{}
	sendErr error
}

func (r *rig) watch(userID string) *client { r.t.Helper(); return r.watchAs(userID, "") }

func (r *rig) watchAs(userID, traceID string) *client {
	r.t.Helper()
	c := r.open(userID, traceID, nil)
	synctest.Wait()
	return c
}

func (r *rig) open(userID, traceID string, stuck chan struct{}) *client {
	ctx, cancel := context.WithCancel(context.Background())
	c := &client{t: r.t, cancel: cancel, stuck: stuck}
	r.t.Cleanup(func() { cancel(); c.unstick() })
	go func() {
		err := r.feed.Watch(ctx, Request{acme, value.Staging, userID, "c1", traceID}, c.send)
		c.mu.Lock()
		defer c.mu.Unlock()
		c.ended, c.err = true, err
	}()
	return c
}

func (c *client) send(m *configv1.ConfigSnapshot) error {
	c.mu.Lock()
	stuck, err := c.stuck, c.sendErr
	c.mu.Unlock()
	if stuck != nil {
		<-stuck
	}
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.msgs = append(c.msgs, m)
	return nil
}

func (c *client) unstick() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stuck != nil {
		close(c.stuck)
		c.stuck = nil
	}
}

func (c *client) leave() {
	c.cancel()
	synctest.Wait()
}

func (c *client) messages() []*configv1.ConfigSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.msgs)
}

func (c *client) result() (ended bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ended, c.err
}

// trail shows what a client received as "S:<limits.max>" and "D:<limits.max>".
func (c *client) trail() string {
	var out []string
	for _, m := range c.messages() {
		kind := "D"
		if m.GetUpdateType() == snapshot {
			kind = "S"
		}
		out = append(out, fmt.Sprintf("%s:%d", kind, m.GetValues()["limits.max"].GetIntVal()))
	}
	return strings.Join(out, " ")
}

func (c *client) want(trail string) {
	c.t.Helper()
	if got := c.trail(); got != trail {
		c.t.Errorf("received %q, want %q", got, trail)
	}
}

func limit(n int) value.Row { return testdata.Row("limits.max", "int", fmt.Sprint(n)) }

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// lines returns the records whose message is msg, or all of them for "".
func (b *logBuffer) lines(t *testing.T, msg string) []map[string]any {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []map[string]any
	for line := range bytes.Lines(b.buf.Bytes()) {
		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		if msg == "" || record["msg"] == msg {
			out = append(out, record)
		}
	}
	return out
}

func (r *rig) wantLogs(msg string, n int) []map[string]any {
	r.t.Helper()
	lines := r.logs.lines(r.t, msg)
	if len(lines) != n {
		r.t.Fatalf("%q was logged %d times, want %d: %v", msg, len(lines), n, lines)
	}
	return lines
}
