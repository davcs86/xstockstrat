package notifier

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/testdata"
)

var errLost = errors.New("connection lost")

func TestNotifier_ListensOnSharedChannelAndStopCloses(t *testing.T) {
	h, c := startConnected(t)
	c.mu.Lock()
	listens := slices.Clone(c.listens)
	c.mu.Unlock()
	if !slices.Equal(listens, []string{"ledger_stream_all"}) {
		t.Errorf("LISTEN channels = %v, want [ledger_stream_all]", listens)
	}
	h.n.Stop()
	if !c.isClosed() {
		t.Error("Stop left the listener connection open")
	}
}

func TestNotifier_FansOutToSubscriber(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{})
	c.notify(fullBody(row(5)))
	a.waitRows(t, 1)
	if got := sequences(a.rows); !slices.Equal(got, []int64{5}) {
		t.Errorf("delivered %v, want [5]", got)
	}
}

func TestNotifier_FiltersByStreamKeyAndEventType(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{StreamKey: "order:1", EventType: "order.filled"})
	c.notify(fullBody(row(1, onStream("order:2"))))
	c.notify(fullBody(row(2, ofType("order.canceled"))))
	c.notify(fullBody(row(3)))
	h.settle(t, c)
	a.poll()
	if got := sequences(a.rows); !slices.Equal(got, []int64{3}) {
		t.Fatalf("delivered %v, want only [3]", got)
	}
	if a.rows[0].StreamKey != "order:1" || a.rows[0].EventType != "order.filled" {
		t.Errorf("delivered %+v", a.rows[0])
	}
}

func TestNotifier_UnsubscribeStopsDelivery(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{})
	c.notify(fullBody(row(1)))
	a.waitRows(t, 1)
	h.n.unsubscribe(a.sub)
	c.notify(fullBody(row(2)))
	h.settle(t, c)
	a.poll()
	if got := sequences(a.rows); !slices.Equal(got, []int64{1}) {
		t.Errorf("delivered %v, want [1]: nothing after unsubscribe", got)
	}
}

func TestNotifier_IgnoresMalformedPayloads(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{})
	c.notify("{not json")
	c.notify("")
	h.settle(t, c)
	a.poll()
	if len(a.rows) != 0 || a.ended {
		t.Errorf("rows %v, ended %v: want a malformed NOTIFY body ignored", sequences(a.rows), a.ended)
	}
	h.assertNoResolve(t)
}

// AC-9: a subscriber that never drains its FIFO stalls neither the listener nor another subscriber.
func TestNotifier_StalledSubscriberDoesNotBlockOthers(t *testing.T) {
	h, c := startConnected(t)
	stalled := h.n.Subscribe(Filter{})
	reader := subscribe(h.n, Filter{})
	const n = 100
	started := time.Now()
	for seq := int64(1); seq <= n; seq++ {
		c.notify(fullBody(row(seq)))
	}
	reader.waitRows(t, n)
	if elapsed := time.Since(started); elapsed >= 5*time.Second {
		t.Errorf("the reading subscriber had its rows after %s, want well inside 5 s", elapsed)
	}
	if got := sequences(reader.rows); !slices.Equal(got, sequences(rowsThrough(n))) {
		t.Errorf("the reading subscriber got %v, want 1..%d in order", got, n)
	}
	rows, ended, _ := stalled.take()
	if len(rows) != n || ended {
		t.Errorf("the stalled subscriber holds %d rows (ended %v), want all %d kept and no ending", len(rows), ended, n)
	}
}

// Start never fails boot. A subscriber from before the first successful connect missed what was appended
// until then, so that connect ends it although it is not counted as a reconnect.
func TestNotifier_StartDoesNotFailWhenFirstDialFails(t *testing.T) {
	logs, reader := captureLogs(t), meterReader(t)
	h := newHarness()
	h.dialErr = func(attempt int) error {
		if attempt == 0 {
			return errors.New("connect refused")
		}
		return nil
	}
	h.start(t)

	if up := listenerUp(t, reader); up != 0 {
		t.Errorf("listener_up = %v after a failed first dial, want 0", up)
	}
	warns := logs.failureWarns()
	if len(warns) != 1 || warns[0].msg != "notify listener connect failed, retrying" || warns[0].attrs["consecutive_failures"] != int64(1) {
		t.Fatalf("failure warns = %+v, want one connect-failed warn with consecutive_failures 1", warns)
	}
	if err, ok := warns[0].attrs["error"].(error); !ok || err.Error() != "connect refused" {
		t.Errorf("error attr = %v, want the dial error", warns[0].attrs["error"])
	}
	a := subscribe(h.n, Filter{})

	tm := h.timer(t)
	if got := h.dials.Load(); got != 1 {
		t.Fatalf("%d dials before the retry delay passed, want 1", got)
	}
	tm.fire()
	c := h.connected(t)
	if up := listenerUp(t, reader); up != 1 {
		t.Errorf("listener_up = %v after the retry connected, want 1", up)
	}
	if got := listenerReconnects(t, reader); got != 0 {
		t.Errorf("listener_reconnects = %d after the first successful connect, want 0", got)
	}
	connected := logs.withMessage("notify listener connected")
	if len(connected) != 1 || connected[0].attrs["reconnected"] != false || connected[0].attrs["channel"] != "ledger_stream_all" {
		t.Errorf("connected log = %+v, want one with reconnected=false and the channel", connected)
	}

	a.waitEnded(t)
	if a.gap != nil {
		t.Errorf("ending = %v, want a plain end (no gap)", a.gap)
	}
	late := subscribe(h.n, Filter{})
	c.notify(fullBody(row(1)))
	late.waitRows(t, 1)
	if late.ended {
		t.Error("a subscriber added after the first connect was ended by it")
	}
	if a.poll(); len(a.rows) != 0 {
		t.Errorf("the ended subscriber received %v", sequences(a.rows))
	}
}

func TestNotifier_ReconnectBroadcastsToSubscribers(t *testing.T) {
	h, c0 := startConnected(t)
	a := subscribe(h.n, Filter{})
	c0.drop(errLost)
	tm := h.timer(t)
	if a.poll(); a.ended {
		t.Fatal("the subscriber ended at the drop, before any reconnect")
	}
	tm.fire()
	c1 := h.connected(t)
	a.waitEnded(t)
	if a.gap != nil {
		t.Errorf("ending = %v, want a reconnect (no gap)", a.gap)
	}
	if !c0.isClosed() || c1.isClosed() {
		t.Errorf("dropped connection closed = %v, replacement closed = %v", c0.isClosed(), c1.isClosed())
	}
	if got := h.dials.Load(); got != 2 {
		t.Errorf("%d dials, want 2", got)
	}

	late := subscribe(h.n, Filter{})
	c1.notify(fullBody(row(9)))
	late.waitRows(t, 1)
	if late.ended {
		t.Error("a subscriber added after the reconnect was ended by it")
	}
	if a.poll(); len(a.rows) != 0 {
		t.Errorf("the ended subscriber received %v: rows after an ending must be dropped", sequences(a.rows))
	}
}

// D-7: the first ending wins, and rows after it are dropped.
func TestNotifier_FirstEndingWins(t *testing.T) {
	h, c0 := startConnected(t)
	a := subscribe(h.n, Filter{})
	c0.drop(errLost)
	h.timer(t).fire()
	c1 := h.connected(t)
	a.waitEnded(t)

	c1.notify(fullBody(row(1)))
	c1.notify(testdata.TrimmedStub(row(2)))
	h.resolve(t).notFound()
	h.settle(t, c1)
	if a.poll(); a.gap != nil || len(a.rows) != 0 {
		t.Errorf("after a later gap: ending %v, rows %v; want the reconnect ending kept and no row", a.gap, sequences(a.rows))
	}
}

// @AC-2 @248 / AC-6: a stub keeps its place in NOTIFY order and is delivered resolved.
func TestNotifier_TrimmedRowKeepsItsPlace(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{})
	c.notify(fullBody(row(1)))
	c.notify(testdata.TrimmedStub(row(2)))
	c.notify(fullBody(row(3)))

	call := h.resolve(t)
	if a.poll(); !slices.Equal(sequences(a.rows), []int64{1}) {
		t.Fatalf("delivered %v while the stub resolves, want [1]: nothing past the stub", sequences(a.rows))
	}
	if call.conn != c || call.eventID != "e2" {
		t.Errorf("resolve of %q on another connection (%v), want e2 on the LISTEN connection", call.eventID, call.conn != c)
	}
	call.found(row(2, large))
	a.waitRows(t, 3)
	if got := sequences(a.rows); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Fatalf("delivered %v, want [1 2 3]", got)
	}
	if !bytes.Equal(a.rows[1].Payload, testdata.LargePayload) {
		t.Errorf("the stub was delivered with a %d-byte payload, want the full row", len(a.rows[1].Payload))
	}
	h.assertNoResolve(t)
}

// @AC-3 @248: a stub no subscriber matched is not read.
func TestNotifier_EventTypeFilteredStub(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{EventType: "order.filled"})
	c.notify(testdata.TrimmedStub(row(4, ofType("order.canceled"))))
	h.settle(t, c)
	h.assertNoResolve(t)

	c.notify(testdata.TrimmedStub(row(5)))
	h.resolve(t).found(row(5, large))
	a.waitRows(t, 1)
	if len(a.rows) != 1 || !bytes.Equal(a.rows[0].Payload, testdata.LargePayload) {
		t.Errorf("delivered %v, want row 5 with its full payload", sequences(a.rows))
	}
}

// @AC-8 @248
func TestNotifier_StreamKeyFilteredStub(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{StreamKey: "order-42"})
	c.notify(testdata.TrimmedStub(row(6, onStream("order-7"))))
	h.settle(t, c)
	h.assertNoResolve(t)

	occurred := time.Date(2026, 10, 21, 11, 59, 59, 0, time.UTC)
	c.notify(testdata.TrimmedStub(row(7, onStream("order-42"))))
	h.resolve(t).found(row(7, onStream("order-42"), large, func(r *event.Row) { r.OccurredAt = occurred }))
	a.waitRows(t, 1)
	if len(a.rows) != 1 || !bytes.Equal(a.rows[0].Payload, testdata.LargePayload) || !a.rows[0].OccurredAt.Equal(occurred) {
		t.Errorf("delivered %+v, want row 7 with its full payload and occurred_at", a.rows)
	}
}

// @AC-6 @AC-7 @248 / AC-7: an unresolved stub ends only the subscribers it matched.
func TestNotifier_UnresolvedStubGapsOnlyMatchingSubscribers(t *testing.T) {
	for _, tc := range []struct {
		name     string
		answer   func(*resolveCall)
		notFound bool
		message  string
	}{
		{"read error", func(c *resolveCall) { c.fail(errors.New("boom")) }, false, "ledger event e11 could not be resolved: boom"},
		{"no row", (*resolveCall).notFound, true, "ledger event e11 not found while resolving trimmed notification"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, c := startConnected(t)
			s1 := subscribe(h.n, Filter{StreamKey: "order:big"})
			s2 := subscribe(h.n, Filter{StreamKey: "order:other"})
			c.notify(testdata.TrimmedStub(row(11, onStream("order:big"))))
			tc.answer(h.resolve(t))
			s1.waitEnded(t)
			if s1.gap == nil || s1.gap.NotFound != tc.notFound || s1.gap.Message != tc.message {
				t.Fatalf("gap = %+v, want NotFound=%v %q", s1.gap, tc.notFound, tc.message)
			}
			if h.subscribed(s1.sub) || !h.subscribed(s2.sub) {
				t.Errorf("subscribed: gapped %v, other %v; want false, true", h.subscribed(s1.sub), h.subscribed(s2.sub))
			}

			c.notify(fullBody(row(12, onStream("order:other"))))
			c.notify(fullBody(row(13, onStream("order:big"))))
			s2.waitRows(t, 1)
			h.settle(t, c)
			s1.poll()
			s2.poll()
			if len(s1.rows) != 0 {
				t.Errorf("the gapped subscriber received %v, want nothing", sequences(s1.rows))
			}
			if !slices.Equal(sequences(s2.rows), []int64{12}) || s2.ended {
				t.Errorf("the other subscriber: rows %v, ended %v; want [12] and still subscribed", sequences(s2.rows), s2.ended)
			}
			if c.isClosed() || len(h.timers) != 0 {
				t.Error("the listener connection was replaced after a resolve failure that is not a timeout")
			}
		})
	}
}

// LEDGER-8: the server-side bound (SQLSTATE 57014) gaps the subscriber and keeps the connection.
func TestNotifier_StatementTimeoutKeepsConnection(t *testing.T) {
	logs := captureLogs(t)
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{})
	b := subscribe(h.n, Filter{StreamKey: "order:9"})
	c.notify(testdata.TrimmedStub(row(13)))
	h.resolve(t).fail(stateErr{state: "57014", text: "canceling statement due to statement timeout"})
	a.waitEnded(t)
	if a.gap == nil || a.gap.NotFound || a.gap.Message != "ledger event e13 could not be resolved: canceling statement due to statement timeout" {
		t.Fatalf("gap = %+v, want an unavailable gap with the server's message", a.gap)
	}

	c.notify(fullBody(row(14, onStream("order:9"))))
	b.waitRows(t, 1)
	if b.ended || c.isClosed() || len(h.timers) != 0 || h.dials.Load() != 1 {
		t.Errorf("after a 57014: other subscriber ended %v, connection closed %v, retry timers %d, dials %d; want the connection kept",
			b.ended, c.isClosed(), len(h.timers), h.dials.Load())
	}
	if warns := logs.withMessage("trimmed row resolve failed"); len(warns) != 1 || warns[0].attrs["reason"] != "timeout" {
		t.Errorf("resolve warns = %+v, want one with reason timeout", warns)
	}
}

// @AC-9 @248 / LEDGER-8: a resolve that outlives twice the bound gaps its subscribers, replaces
// the connection and resyncs every other subscriber.
func TestNotifier_ResolveExpiryClosesConnectionAndResyncs(t *testing.T) {
	logs := captureLogs(t)
	h, c0 := startConnected(t)
	h.timeoutMs.Store(5)
	a := subscribe(h.n, Filter{})
	b := subscribe(h.n, Filter{StreamKey: "order:9"})
	c0.notify(testdata.TrimmedStub(row(13)))
	call := h.resolve(t)
	if call.timeoutMs != 5 || call.bound > 10*time.Millisecond {
		t.Errorf("resolve got timeout %d ms under a %s bound, want 5 ms under at most 10 ms", call.timeoutMs, call.bound)
	}

	a.waitEnded(t)
	if a.gap == nil || a.gap.NotFound || a.gap.Message != "ledger event e13 could not be resolved: context deadline exceeded" {
		t.Fatalf("gap = %+v, want an unavailable gap for the expired resolve", a.gap)
	}
	tm := h.timer(t)
	if !c0.isClosed() {
		t.Fatal("the wedged listener connection was not closed")
	}
	if b.poll(); b.ended {
		t.Fatal("the non-matching subscriber ended before the reconnect")
	}
	tm.fire()
	h.connected(t)
	b.waitEnded(t)
	if b.gap != nil {
		t.Errorf("the non-matching subscriber ended with %v, want a reconnect", b.gap)
	}
	if a.poll(); a.gap == nil {
		t.Error("the reconnect replaced the gapped subscriber's ending: the first ending must win")
	}
	if warns := logs.withMessage("trimmed row resolve failed"); len(warns) != 1 || warns[0].attrs["reason"] != "timeout" {
		t.Errorf("resolve warns = %+v, want one with reason timeout", warns)
	}
	if warns := logs.failureWarns(); len(warns) != 0 {
		t.Errorf("failure warns = %+v, want none: closing a wedged connection is not a listener failure", warns)
	}
}

func TestNotifier_ResolveReceivesStubTextAndCurrentTimeout(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{})
	c.notify(testdata.TrimmedStub(row(1)))
	call := h.resolve(t)
	if call.eventID != "e1" || call.recordedAt != testdata.TrimmedRecordedAt {
		t.Errorf("resolve(%q, %q), want the stub's event id and its recorded_at text verbatim", call.eventID, call.recordedAt)
	}
	if call.timeoutMs != 2000 || call.bound > 4*time.Second || call.bound <= 3*time.Second {
		t.Errorf("resolve got timeout %d ms under a %s bound, want 2000 ms under 4 s (twice the timeout)", call.timeoutMs, call.bound)
	}
	call.found(row(1, large))

	h.timeoutMs.Store(200)
	c.notify(testdata.TrimmedStub(row(2)))
	call = h.resolve(t)
	if call.timeoutMs != 200 || call.bound > 400*time.Millisecond {
		t.Errorf("resolve got timeout %d ms under a %s bound after the config changed, want 200 ms under at most 400 ms", call.timeoutMs, call.bound)
	}
	call.found(row(2, large))
	a.waitRows(t, 2)
}

func TestNotifier_SubscriberAddedAfterEnqueueIsNeitherGappedNorDelivered(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{})
	c.notify(testdata.TrimmedStub(row(14)))
	call := h.resolve(t)
	late := subscribe(h.n, Filter{})
	call.notFound()
	a.waitEnded(t)
	h.settle(t, c)
	if late.poll(); late.ended || len(late.rows) != 0 {
		t.Errorf("the late subscriber: rows %v, ended %v; want neither", sequences(late.rows), late.ended)
	}

	c.notify(testdata.TrimmedStub(row(15)))
	call = h.resolve(t)
	later := subscribe(h.n, Filter{})
	call.found(row(15, large))
	late.waitRows(t, 1)
	h.settle(t, c)
	if later.poll(); len(later.rows) != 0 {
		t.Errorf("a subscriber added during the resolve received %v, want nothing", sequences(later.rows))
	}
}

func TestNotifier_SubscriberRemovedDuringResolveIsNotWrittenTo(t *testing.T) {
	for name, answer := range map[string]func(*resolveCall){
		"resolved":  func(c *resolveCall) { c.found(row(15, large)) },
		"not found": (*resolveCall).notFound,
	} {
		t.Run(name, func(t *testing.T) {
			h, c := startConnected(t)
			a := subscribe(h.n, Filter{})
			c.notify(testdata.TrimmedStub(row(15)))
			call := h.resolve(t)
			h.n.unsubscribe(a.sub)
			answer(call)
			h.settle(t, c)
			if a.poll(); a.ended || len(a.rows) != 0 {
				t.Errorf("rows %v, ended %v: want nothing written after unsubscribe", sequences(a.rows), a.ended)
			}
		})
	}
}

// D-20: at a connection loss the queue is drained before the retry delay starts.
func TestNotifier_ConnectionLossDrainsQueueBeforeReconnect(t *testing.T) {
	logs, reader := captureLogs(t), meterReader(t)
	h, c0 := startConnected(t)
	full := subscribe(h.n, Filter{StreamKey: "order:2"})
	trimmed := subscribe(h.n, Filter{StreamKey: "order:3"})
	c0.drop(errLost,
		fullBody(row(17, onStream("order:2"))),
		testdata.TrimmedStub(row(18, onStream("order:3"))),
		fullBody(row(19, onStream("order:3"))),
		fullBody(row(20, onStream("order:2"))),
	)

	tm := h.timer(t)
	full.poll()
	trimmed.poll()
	if !slices.Equal(sequences(full.rows), []int64{17, 20}) || full.ended {
		t.Errorf("full rows queued at the loss: delivered %v, ended %v; want [17 20] before any ending", sequences(full.rows), full.ended)
	}
	if !trimmed.ended || trimmed.gap == nil || trimmed.gap.NotFound ||
		trimmed.gap.Message != "ledger event e18 could not be resolved: notify listener not connected" {
		t.Errorf("trimmed row queued at the loss: ended %v, gap %+v; want an unavailable gap, notify listener not connected", trimmed.ended, trimmed.gap)
	}
	if len(trimmed.rows) != 0 {
		t.Errorf("the gapped subscriber received %v, want nothing", sequences(trimmed.rows))
	}
	h.assertNoResolve(t)
	if up := listenerUp(t, reader); up != 0 {
		t.Errorf("listener_up = %v while disconnected, want 0", up)
	}
	if warns := logs.withMessage("trimmed row resolve failed"); len(warns) != 1 || warns[0].attrs["reason"] != "error" || warns[0].attrs["eventId"] != "e18" {
		t.Errorf("resolve warns = %+v, want one for e18 with reason error", warns)
	}

	tm.fire()
	h.connected(t)
	full.waitEnded(t)
	if full.gap != nil || !slices.Equal(sequences(full.rows), []int64{17, 20}) {
		t.Errorf("after the reconnect: gap %v, rows %v; want a reconnect ending after [17 20]", full.gap, sequences(full.rows))
	}
}

// FR-10(e), D-20: a resolve in flight when the connection is lost gaps its subscribers; Node
// dropped the stale result and ended them through the reconnect.
func TestNotifier_ConnectionLossDuringResolveGapsItsSubscribers(t *testing.T) {
	h, c0 := startConnected(t)
	a := subscribe(h.n, Filter{})
	c0.notify(testdata.TrimmedStub(row(16)))
	c0.notify(fullBody(row(17)))
	h.resolve(t)
	c0.drop(errLost)

	a.waitEnded(t)
	if a.gap == nil || a.gap.NotFound || a.gap.Message != "ledger event e16 could not be resolved: connection lost" {
		t.Fatalf("gap = %+v, want an unavailable gap carrying the connection error", a.gap)
	}
	h.timer(t).fire()
	h.connected(t)
	if a.poll(); a.gap == nil || len(a.rows) != 0 {
		t.Errorf("after the reconnect: gap %v, rows %v; want the gap kept and row 17 never delivered", a.gap, sequences(a.rows))
	}
	h.assertNoResolve(t)
}

func TestNotifier_StopDuringResolveWritesNothing(t *testing.T) {
	h, c := startConnected(t)
	a := subscribe(h.n, Filter{})
	c.notify(testdata.TrimmedStub(row(18)))
	c.notify(fullBody(row(19)))
	call := h.resolve(t)
	h.n.Stop()
	call.found(row(18, large))
	if a.poll(); a.ended || len(a.rows) != 0 {
		t.Errorf("rows %v, ended %v: want nothing written after Stop", sequences(a.rows), a.ended)
	}
	if !c.isClosed() || len(h.timers) != 0 {
		t.Errorf("connection closed %v, retry timers %d; want closed and no retry after Stop", c.isClosed(), len(h.timers))
	}
}

// FR-10(e), D-20: one goroutine owns connection and queue, so no stale drain exists; a stub that
// arrives on the replacement connection is resolved there.
func TestNotifier_StubOnReplacementConnectionResolvesThere(t *testing.T) {
	h, c0 := startConnected(t)
	a := subscribe(h.n, Filter{})
	c0.notify(testdata.TrimmedStub(row(19)))
	h.resolve(t)
	c0.drop(errLost)
	a.waitEnded(t)
	h.timer(t).fire()
	c1 := h.connected(t)

	b := subscribe(h.n, Filter{})
	c1.notify(testdata.TrimmedStub(row(20)))
	call := h.resolve(t)
	if call.conn != c1 || call.eventID != "e20" {
		t.Fatalf("resolve of %q, on the replacement connection: %v; want e20 there", call.eventID, call.conn == c1)
	}
	call.found(row(20, large))
	b.waitRows(t, 1)
	if !slices.Equal(sequences(b.rows), []int64{20}) || !bytes.Equal(b.rows[0].Payload, testdata.LargePayload) {
		t.Errorf("delivered %v, want row 20 resolved", sequences(b.rows))
	}
	if a.poll(); len(a.rows) != 0 {
		t.Errorf("the gapped subscriber received %v, want nothing", sequences(a.rows))
	}
}

func TestNotifier_EveryResolveFailureWarns(t *testing.T) {
	logs := captureLogs(t)
	h, c := startConnected(t)
	h.n.Subscribe(Filter{})
	h.n.Subscribe(Filter{})
	for seq := int64(21); seq <= 24; seq++ {
		c.notify(testdata.TrimmedStub(row(seq)))
	}
	h.resolve(t).notFound()
	h.resolve(t).fail(stateErr{state: "57014", text: "canceling statement"})
	h.resolve(t).fail(errors.New("boom"))
	// The fourth resolve starting proves the three failures before it are logged.
	h.resolve(t).found(row(24, large))

	warns := logs.withMessage("trimmed row resolve failed")
	if len(warns) != 3 {
		t.Fatalf("%d resolve warns, want 3: %+v", len(warns), warns)
	}
	for i, want := range []struct {
		eventID, reason string
		sequence, depth int64
	}{{"e21", "not_found", 21, 4}, {"e22", "timeout", 22, 3}, {"e23", "error", 23, 2}} {
		got := warns[i].attrs
		if got["eventId"] != want.eventID || got["sequence"] != want.sequence || got["reason"] != want.reason || got["queueDepth"] != want.depth {
			t.Errorf("warn %d = %v, want eventId %s sequence %d reason %s queueDepth %d", i, got, want.eventID, want.sequence, want.reason, want.depth)
		}
		if ms, ok := got["elapsedMs"].(int64); !ok || ms < 0 {
			t.Errorf("warn %d elapsedMs = %v, want a non-negative integer", i, got["elapsedMs"])
		}
	}
}

// @AC-27 @294
func TestNotifier_GaugeFollowsConnectionAndReconnectsAreCounted(t *testing.T) {
	reader := meterReader(t)
	h, c0 := startConnected(t)
	if up := listenerUp(t, reader); up != 1 {
		t.Fatalf("listener_up = %v once connected, want 1", up)
	}
	before := listenerReconnects(t, reader)

	c0.drop(errLost)
	tm := h.timer(t)
	if up := listenerUp(t, reader); up != 0 {
		t.Errorf("listener_up = %v after the drop, want 0", up)
	}
	if got := h.dials.Load(); got != 1 {
		t.Fatalf("%d dials before the 2 s delay passed, want 1", got)
	}
	tm.fire()
	h.connected(t)
	if up := listenerUp(t, reader); up != 1 {
		t.Errorf("listener_up = %v after the reconnect, want 1", up)
	}
	if got := listenerReconnects(t, reader); got != before+1 {
		t.Errorf("listener_reconnects = %d, want %d", got, before+1)
	}
}

// @AC-40 @294
func TestNotifier_ConnectFailuresWarnOnFirstAndEveryTenth(t *testing.T) {
	logs, reader := captureLogs(t), meterReader(t)
	h := newHarness()
	h.dialErr = func(attempt int) error {
		if attempt < 30 {
			return errors.New("connect refused")
		}
		return nil
	}
	h.start(t)
	for attempt := int32(2); attempt <= 30; attempt++ {
		tm := h.timer(t)
		if got := h.dials.Load(); got != attempt-1 {
			t.Fatalf("%d dials before retry %d's delay passed, want %d", got, attempt, attempt-1)
		}
		tm.fire()
	}
	tm := h.timer(t)
	var counts []any
	for _, w := range logs.failureWarns() {
		if w.msg != "notify listener connect failed, retrying" {
			t.Errorf("failure warn %q, want the connect-failed message", w.msg)
		}
		counts = append(counts, w.attrs["consecutive_failures"])
	}
	if !slices.Equal(counts, []any{int64(1), int64(10), int64(20), int64(30)}) {
		t.Errorf("warned at failures %v, want [1 10 20 30]", counts)
	}
	if up := listenerUp(t, reader); up != 0 {
		t.Errorf("listener_up = %v while every connect fails, want 0", up)
	}

	tm.fire()
	c := h.connected(t)
	if got := h.dials.Load(); got != 31 {
		t.Errorf("%d dials, want 31", got)
	}
	if up := listenerUp(t, reader); up != 1 {
		t.Errorf("listener_up = %v after attempt 31 connected, want 1", up)
	}

	c.drop(errLost)
	h.timer(t)
	warns := logs.failureWarns()
	last := warns[len(warns)-1]
	if last.msg != "notify listener error, reconnecting" || last.attrs["consecutive_failures"] != int64(1) {
		t.Errorf("warn after a later drop = %q %v, want the listener-error message counted from 1", last.msg, last.attrs["consecutive_failures"])
	}
}

// @AC-40 @294
func TestNotifier_DropCountsOneFailureThenConnectFailuresContinueTheCount(t *testing.T) {
	logs := captureLogs(t)
	h := newHarness()
	h.dialErr = func(attempt int) error {
		if attempt > 0 {
			return errors.New("connect refused")
		}
		return nil
	}
	h.start(t)
	c := h.connected(t)
	c.drop(errLost)
	tm := h.timer(t)
	warns := logs.failureWarns()
	if len(warns) != 1 || warns[0].msg != "notify listener error, reconnecting" || warns[0].attrs["consecutive_failures"] != int64(1) {
		t.Fatalf("failure warns after the drop = %+v, want one listener-error warn counted 1", warns)
	}
	if err, ok := warns[0].attrs["error"].(error); !ok || !errors.Is(err, errLost) {
		t.Errorf("error attr = %v, want the connection error", warns[0].attrs["error"])
	}

	for failure := 2; failure <= 9; failure++ {
		tm.fire()
		tm = h.timer(t)
	}
	if got, warns := h.dials.Load(), logs.failureWarns(); got != 9 || len(warns) != 1 {
		t.Fatalf("%d dials, %d failure warns; want 9 dials and failures 2-9 not logged", got, len(warns))
	}
	tm.fire()
	h.timer(t)
	warns = logs.failureWarns()
	last := warns[len(warns)-1]
	if len(warns) != 2 || last.msg != "notify listener connect failed, retrying" || last.attrs["consecutive_failures"] != int64(10) {
		t.Errorf("failure warns = %+v, want the 10th failure logged as connect failed", warns)
	}
}

func TestNotifier_ListenFailureIsAFailedConnect(t *testing.T) {
	logs := captureLogs(t)
	h := newHarness()
	listenErr := errors.New("LISTEN refused")
	h.n.dial = func(ctx context.Context, onNotify func(string)) (Conn, error) {
		conn, err := h.dial(ctx, onNotify)
		if h.dials.Load() == 1 {
			return failingListen{Conn: conn, err: listenErr}, err
		}
		return conn, err
	}
	h.start(t)
	first := <-h.conns
	if !first.isClosed() {
		t.Error("the connection whose LISTEN failed was left open")
	}
	warns := logs.failureWarns()
	if len(warns) != 1 || warns[0].msg != "notify listener connect failed, retrying" {
		t.Fatalf("failure warns = %+v, want one connect-failed warn", warns)
	}
	h.timer(t).fire()
	h.connected(t)
}

type failingListen struct {
	Conn
	err error
}

func (f failingListen) Listen(context.Context, string) error { return f.err }

func TestNotifier_StopBeforeStartAndTwiceIsHarmless(t *testing.T) {
	h := newHarness()
	h.n.Stop()
	h.start(t)
	h.connected(t)
	h.n.Stop()
	h.n.Stop()
}
