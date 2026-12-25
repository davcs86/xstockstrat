package config

// Watcher-core tests ported from xstockstrat-trading/internal/config/config_test.go: watchcore.go is
// byte-identical there. The fakes wake their waiters through signal, so no test polls or sleeps.

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"
)

const waitLimit = 5 * time.Second

// signal wakes every waiter each time a fake records a change.
type signal struct {
	mu sync.Mutex
	ch chan struct{}
}

func newSignal() *signal { return &signal{ch: make(chan struct{})} }

func (s *signal) notify() {
	s.mu.Lock()
	close(s.ch)
	s.ch = make(chan struct{})
	s.mu.Unlock()
}

// wait blocks until cond holds; cond is evaluated again after every notify.
func (s *signal) wait(t *testing.T, what string, cond func() bool) {
	t.Helper()
	limit := time.NewTimer(waitLimit)
	defer limit.Stop()
	for {
		s.mu.Lock()
		ch := s.ch
		s.mu.Unlock()
		if cond() {
			return
		}
		select {
		case <-ch:
		case <-limit.C:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

var fakeEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// fakeClock drives the core's backoff, liveness and coverage timers. Sleep advances time and returns
// at once; once parkAt (if set) is reached it parks forever.
type fakeClock struct {
	sig *signal

	mu      sync.Mutex
	now     time.Time
	timers  []*fakeTimer
	created []time.Duration
	sleeps  []time.Duration
	parkAt  time.Duration
	parked  chan struct{}
}

type fakeTimer struct {
	clk *fakeClock
	at  time.Time
	ch  chan time.Time
}

func newFakeClock(sig *signal) *fakeClock {
	return &fakeClock{sig: sig, now: fakeEpoch, parked: make(chan struct{})}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) NewTimer(d time.Duration) Timer {
	c.mu.Lock()
	t := &fakeTimer{clk: c, at: c.now.Add(d), ch: make(chan time.Time, 1)}
	c.timers = append(c.timers, t)
	c.created = append(c.created, d)
	c.mu.Unlock()
	c.sig.notify()
	return t
}

func (t *fakeTimer) C() <-chan time.Time { return t.ch }

func (t *fakeTimer) Stop() bool {
	t.clk.mu.Lock()
	defer t.clk.mu.Unlock()
	for i, x := range t.clk.timers {
		if x == t {
			t.clk.timers = append(t.clk.timers[:i], t.clk.timers[i+1:]...)
			return true
		}
	}
	return false
}

func (c *fakeClock) Sleep(d time.Duration) {
	c.mu.Lock()
	c.sleeps = append(c.sleeps, d)
	c.mu.Unlock()
	c.Advance(d)
	if c.parkAt > 0 && c.Now().Sub(fakeEpoch) >= c.parkAt {
		close(c.parked)
		select {}
	}
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	var keep []*fakeTimer
	for _, t := range c.timers {
		if t.at.After(c.now) {
			keep = append(keep, t)
			continue
		}
		t.ch <- c.now
	}
	c.timers = keep
}

// pendingIn reports whether an unfired timer is due exactly d from now.
func (c *fakeClock) pendingIn(d time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range c.timers {
		if x.at.Sub(c.now) == d {
			return true
		}
	}
	return false
}

// timersCreated counts the timers ever started with duration d.
func (c *fakeClock) timersCreated(d time.Duration) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, x := range c.created {
		if x == d {
			n++
		}
	}
	return n
}

func (c *fakeClock) slept() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration{}, c.sleeps...)
}

// stallClient serves scripts[n] on the n-th WatchConfig, then blocks Recv until the stream ctx is
// cancelled (a silently stalled stream); with eof set, each stream ends instead.
type stallClient struct {
	configv1.ConfigServiceClient
	sig     *signal
	clk     *fakeClock
	scripts [][]*configv1.ConfigSnapshot
	gates   map[int]chan struct{} // the n-th open blocks until its gate is closed
	eof     bool

	mu    sync.Mutex
	calls []stallCall
}

type stallCall struct {
	ctx context.Context
	at  time.Time
}

func (f *stallClient) WatchConfig(ctx context.Context, _ *configv1.WatchConfigRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[configv1.ConfigSnapshot], error) {
	f.mu.Lock()
	n := len(f.calls)
	f.calls = append(f.calls, stallCall{ctx: ctx, at: f.clk.Now()})
	var script []*configv1.ConfigSnapshot
	if n < len(f.scripts) {
		script = f.scripts[n]
	}
	f.mu.Unlock()
	f.sig.notify()
	if gate := f.gates[n]; gate != nil {
		<-gate
	}
	return &stallStream{ctx: ctx, snaps: script, eof: f.eof}, nil
}

func (f *stallClient) opened() []stallCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]stallCall{}, f.calls...)
}

type stallStream struct {
	grpc.ClientStream
	ctx   context.Context
	snaps []*configv1.ConfigSnapshot
	i     int
	eof   bool
}

func (s *stallStream) Recv() (*configv1.ConfigSnapshot, error) {
	if s.i < len(s.snaps) {
		s.i++
		return s.snaps[s.i-1], nil
	}
	if s.eof {
		return nil, io.EOF
	}
	<-s.ctx.Done()
	return nil, s.ctx.Err()
}

func resolveTimeoutSnapshot(ms int64) *configv1.ConfigSnapshot {
	return &configv1.ConfigSnapshot{
		Namespace:  "ledger",
		UpdateType: configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT,
		Values:     map[string]*configv1.ConfigValue{StreamResolveTimeoutKey: {Value: &configv1.ConfigValue_IntVal{IntVal: ms}}},
	}
}

// logCapture records every slog record the watcher core emits through WithLogger.
type logCapture struct {
	sig  *signal
	mu   sync.Mutex
	recs []capturedLog
}

type capturedLog struct {
	level slog.Level
	msg   string
	attrs map[string]string
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler       { return c }
func (c *logCapture) WithGroup(string) slog.Handler            { return c }
func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	rec := capturedLog{level: r.Level, msg: r.Message, attrs: map[string]string{}}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.String()
		return true
	})
	c.mu.Lock()
	c.recs = append(c.recs, rec)
	c.mu.Unlock()
	c.sig.notify()
	return nil
}

// count returns the INFO records with message msg whose attrs include every pair in want.
func (c *logCapture) count(msg string, want map[string]string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
outer:
	for _, r := range c.recs {
		if r.level != slog.LevelInfo || r.msg != msg {
			continue
		}
		for k, v := range want {
			if r.attrs[k] != v {
				continue outer
			}
		}
		n++
	}
	return n
}

// startWatcher builds the ledger watcher on the fake client and clock through the core's options (no dial).
func startWatcher(f *stallClient, logs *logCapture) *Watcher {
	if f.sig == nil {
		f.sig = newSignal()
	}
	if f.clk == nil {
		f.clk = newFakeClock(f.sig)
	}
	if logs == nil {
		logs = &logCapture{}
	}
	logs.sig = f.sig
	return newWatcher(f, "ledger", commonv1.Environment_ENVIRONMENT_STAGING, WithClock(f.clk), WithLogger(slog.New(logs)))
}

func waitReady(t *testing.T, w *Watcher) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	if err := w.WaitForSnapshot(ctx); err != nil {
		t.Fatalf("WaitForSnapshot: %v", err)
	}
}

// @AC-10: a silently stalled stream is abandoned at the 30 s liveness deadline and redialled, while
// the last snapshot keeps serving.
func TestWatcher_AC10_StalledStreamRedialsAfterLivenessDeadline(t *testing.T) {
	gate := make(chan struct{})
	f := &stallClient{
		scripts: [][]*configv1.ConfigSnapshot{{resolveTimeoutSnapshot(700)}, {resolveTimeoutSnapshot(900)}},
		gates:   map[int]chan struct{}{1: gate},
	}
	w := startWatcher(f, nil)
	w.OnChange(func(string, string) { f.sig.notify() })
	waitReady(t, w)
	if !f.clk.pendingIn(30 * time.Second) {
		t.Fatal("no 30 s liveness timer is armed after the snapshot")
	}

	f.clk.Advance(29 * time.Second)
	first := f.opened()[0]
	if !f.clk.pendingIn(time.Second) || first.ctx.Err() != nil || len(f.opened()) != 1 {
		t.Fatal("the stream was abandoned before the 30 s liveness deadline")
	}

	f.clk.Advance(time.Second)
	select {
	case <-first.ctx.Done():
	case <-time.After(waitLimit):
		t.Fatal("the stalled stream was not cancelled at the 30 s liveness deadline")
	}
	f.sig.wait(t, "a redial", func() bool { return len(f.opened()) == 2 })
	if got := w.StreamResolveTimeoutMs(); got != 700 {
		t.Errorf("while redialling %s = %d, want the last snapshot's 700", StreamResolveTimeoutKey, got)
	}
	sleeps := f.clk.slept()
	if len(sleeps) != 1 || sleeps[0] <= 0 || sleeps[0] > time.Second {
		t.Errorf("backoff before the redial = %v, want one delay in (0, 1s]", sleeps)
	}
	close(gate)
	f.sig.wait(t, "the post-redial value 900", func() bool { return w.StreamResolveTimeoutMs() == 900 })
}

// @AC-11: snapshot-then-EOF never resets the backoff, so at most 5 streams open in 10 s.
func TestWatcher_AC11_CleanEOFBacksOffWithoutReset(t *testing.T) {
	sig := newSignal()
	clk := newFakeClock(sig)
	clk.parkAt = 10 * time.Second
	snap := []*configv1.ConfigSnapshot{resolveTimeoutSnapshot(700)}
	f := &stallClient{sig: sig, clk: clk, eof: true, scripts: [][]*configv1.ConfigSnapshot{snap, snap, snap, snap, snap, snap, snap, snap}}
	startWatcher(f, nil)
	select {
	case <-clk.parked:
	case <-time.After(waitLimit):
		t.Fatal("the watcher never slept past 10 s of fake time: the backoff is not on the injected clock")
	}
	if opens := len(f.opened()); opens > 5 || opens < 2 {
		t.Errorf("%d stream opens in 10 s of fake time, want 2..5", opens)
	}
	sleeps := clk.slept()
	for i, d := range sleeps {
		if d <= 0 {
			t.Errorf("delay %d = %v after a clean EOF, want > 0", i, d)
		}
		if i > 0 && d < sleeps[i-1] {
			t.Errorf("delays %v decrease at %d: the backoff reset on a stream healthy < 15 s", sleeps, i)
		}
	}
}

// @AC-15: config.read_key is logged once per key; the 6 h tick logs config.read_coverage once and
// re-emits the read key.
func TestWatcher_ReadKeyEvidenceAndCoverageTick(t *testing.T) {
	logs := &logCapture{}
	f := &stallClient{scripts: [][]*configv1.ConfigSnapshot{{resolveTimeoutSnapshot(700)}}}
	w := startWatcher(f, logs)
	waitReady(t, w)
	readKey := map[string]string{"ns": "ledger", "key": StreamResolveTimeoutKey}
	coverage := map[string]string{"ns": "ledger"}
	if n := logs.count("config.read_coverage", coverage); n != 1 {
		t.Fatalf("%d config.read_coverage lines after the first snapshot, want 1", n)
	}

	w.StreamResolveTimeoutMs()
	w.StreamResolveTimeoutMs()
	if n := logs.count("config.read_key", readKey); n != 1 {
		t.Fatalf("%d config.read_key lines after two reads of one key, want 1", n)
	}

	f.sig.wait(t, "the 6 h coverage timer", func() bool { return f.clk.timersCreated(6*time.Hour) == 1 })
	f.clk.Advance(6 * time.Hour)
	// The loop re-arms its timer only after the tick's lines are written.
	f.sig.wait(t, "the coverage timer to be re-armed after the tick", func() bool { return f.clk.timersCreated(6*time.Hour) == 2 })
	if n := logs.count("config.read_coverage", coverage); n != 2 {
		t.Errorf("%d config.read_coverage lines after one tick, want 2 (first snapshot + tick)", n)
	}
	if n := logs.count("config.read_key", readKey); n != 2 {
		t.Errorf("%d config.read_key lines after one tick, want 2 (first read + re-emit)", n)
	}
}
