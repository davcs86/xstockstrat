// Package notifier tails the ledger's NOTIFY channel on one connection and fans rows out to streams.
package notifier

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/telemetry"
)

const (
	channel        = "ledger_stream_all"
	reconnectDelay = 2000 * time.Millisecond
	// SQLSTATE query_canceled: the session's statement_timeout ended the read.
	queryCanceled = "57014"
)

var errNotConnected = errors.New("notify listener not connected")

// Filter selects the rows a subscriber receives; an empty field matches any value.
type Filter struct{ StreamKey, EventType string }

func (f Filter) matches(row event.Row) bool {
	return (f.StreamKey == "" || f.StreamKey == row.StreamKey) && (f.EventType == "" || f.EventType == row.EventType)
}

// Conn is the listener's connection. Wait blocks until it has delivered notifications or failed;
// Resolve returns nil with no error when the row does not exist. Single statements only (LEDGER-8).
type Conn interface {
	Listen(ctx context.Context, channel string) error
	Wait(ctx context.Context) error
	Resolve(ctx context.Context, eventID, recordedAtText string, timeoutMs int) (*event.Row, error)
	Close(ctx context.Context) error
}

// Dial opens a Conn that calls onNotify with each NOTIFY body at arrival, also while a Resolve runs.
type Dial func(ctx context.Context, onNotify func(payload string)) (Conn, error)

// Subscription is one subscriber's FIFO. It must stay unbounded and append-only for the listener:
// a subscriber that never drains then cannot stall the listener or another subscriber.
type Subscription struct {
	filter Filter
	wake   chan struct{}

	mu    sync.Mutex
	rows  []event.Row
	ended bool
	gap   *GapError
}

func (s *Subscription) push(row event.Row) {
	s.mu.Lock()
	if !s.ended {
		s.rows = append(s.rows, row)
	}
	s.mu.Unlock()
	s.signal()
}

// end records the subscription's ending, a nil gap for a reconnect. The first ending wins.
func (s *Subscription) end(gap *GapError) {
	s.mu.Lock()
	if !s.ended {
		s.ended, s.gap = true, gap
	}
	s.mu.Unlock()
	s.signal()
}

func (s *Subscription) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// take empties the FIFO. Every row it returns was queued before the ending it reports.
func (s *Subscription) take() (rows []event.Row, ended bool, gap *GapError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, s.rows = s.rows, nil
	return rows, s.ended, s.gap
}

func (s *Subscription) ending() (ended bool, gap *GapError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended, s.gap
}

type queued struct {
	row        event.Row
	trimmed    bool
	recordedAt string
	subs       []*Subscription
}

type Notifier struct {
	dial      Dial
	timeoutMs func() int
	after     func(time.Duration) <-chan time.Time
	cancel    context.CancelFunc
	done      chan struct{}

	// Only the listener goroutine touches these two; Start's own attempt runs before it exists.
	connectedOnce bool
	failures      int

	// mu covers Subscribe, the match at arrival and the reconnect broadcast: a subscriber is either
	// told of a reconnect or was added after it.
	mu    sync.Mutex
	subs  map[*Subscription]struct{}
	queue []queued
}

func New(dial Dial, resolveTimeoutMs func() int) *Notifier {
	return &Notifier{dial: dial, timeoutMs: resolveTimeoutMs, after: time.After, subs: map[*Subscription]struct{}{}}
}

// Start makes one connect attempt under ctx and never fails: a failed attempt is retried in the
// background. The listener then runs until Stop, not until ctx ends.
func (n *Notifier) Start(ctx context.Context) {
	life, cancel := context.WithCancel(context.WithoutCancel(ctx))
	n.cancel, n.done = cancel, make(chan struct{})
	conn := n.connect(ctx)
	go n.run(life, conn)
}

// Stop does not end the open streams: their request contexts do.
func (n *Notifier) Stop() {
	if n.cancel == nil {
		return
	}
	n.cancel()
	<-n.done
	n.mu.Lock()
	n.queue = nil
	clear(n.subs)
	n.mu.Unlock()
}

func (n *Notifier) Subscribe(f Filter) *Subscription {
	sub := &Subscription{filter: f, wake: make(chan struct{}, 1)}
	n.mu.Lock()
	n.subs[sub] = struct{}{}
	n.mu.Unlock()
	return sub
}

func (n *Notifier) unsubscribe(sub *Subscription) {
	n.mu.Lock()
	delete(n.subs, sub)
	n.mu.Unlock()
}

func shouldLogFailure(failures int) bool { return failures == 1 || failures%10 == 0 }

func (n *Notifier) run(ctx context.Context, conn Conn) {
	defer close(n.done)
	for {
		if conn != nil {
			n.serve(ctx, conn)
			_ = conn.Close(context.WithoutCancel(ctx))
			if ctx.Err() != nil {
				return
			}
			telemetry.SetNotifyListenerUp(false)
			// The NOTIFYs still queued must reach their subscribers before the reconnect ends them.
			n.drain(ctx, nil)
		}
		select {
		case <-ctx.Done():
			return
		case <-n.after(reconnectDelay):
		}
		conn = n.connect(ctx)
	}
}

// connect makes one attempt; a failure is counted and logged, never returned.
func (n *Notifier) connect(ctx context.Context) Conn {
	conn, err := n.dial(ctx, n.onNotify)
	if err == nil {
		if err = conn.Listen(ctx, channel); err != nil {
			_ = conn.Close(context.WithoutCancel(ctx))
		}
	}
	if err != nil {
		n.failures++
		if shouldLogFailure(n.failures) {
			slog.WarnContext(ctx, "notify listener connect failed, retrying", "error", err, "consecutive_failures", n.failures)
		}
		telemetry.SetNotifyListenerUp(false)
		return nil
	}
	telemetry.SetNotifyListenerUp(true)
	n.failures = 0
	reconnected := n.connectedOnce
	n.connectedOnce = true
	if reconnected {
		telemetry.RecordNotifyListenerReconnect(ctx)
	}
	slog.InfoContext(ctx, "notify listener connected", "channel", channel, "reconnected", reconnected)
	n.mu.Lock()
	n.queue = nil
	// NOTIFYs sent while disconnected are lost. Only a reconnect is broadcast, never the first connect.
	if reconnected {
		for sub := range n.subs {
			sub.end(nil)
		}
	}
	n.mu.Unlock()
	return conn
}

// serve returns when the connection is lost or closed, or the listener is stopping.
func (n *Notifier) serve(ctx context.Context, conn Conn) {
	for n.drain(ctx, conn) {
		if err := conn.Wait(ctx); err != nil {
			if ctx.Err() == nil {
				n.failures++
				if shouldLogFailure(n.failures) {
					slog.WarnContext(ctx, "notify listener error, reconnecting", "error", err, "consecutive_failures", n.failures)
				}
			}
			return
		}
	}
}

func (n *Notifier) onNotify(payload string) {
	if payload == "" {
		return
	}
	row, trimmed, recordedAt, err := event.DecodeNotification(payload)
	if err != nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	// The subscribers are fixed at arrival: one added while the row waits in the queue must not get it.
	var subs []*Subscription
	for sub := range n.subs {
		if sub.filter.matches(row) {
			subs = append(subs, sub)
		}
	}
	n.queue = append(n.queue, queued{row: row, trimmed: trimmed, recordedAt: recordedAt, subs: subs})
}

// fanOut needs n.mu held.
func (n *Notifier) fanOut(row event.Row, subs []*Subscription) {
	for _, sub := range subs {
		if _, ok := n.subs[sub]; ok {
			sub.push(row)
		}
	}
}

// drain delivers the queue in NOTIFY order; a nil conn means the listener is not connected.
// It reports false when conn must be replaced or the listener is stopping.
func (n *Notifier) drain(ctx context.Context, conn Conn) bool {
	for ctx.Err() == nil {
		n.mu.Lock()
		if len(n.queue) == 0 {
			n.queue = nil
			n.mu.Unlock()
			return true
		}
		head := n.queue[0]
		n.queue = n.queue[1:]
		if !head.trimmed {
			n.fanOut(head.row, head.subs)
		}
		n.mu.Unlock()
		if !head.trimmed || len(head.subs) == 0 {
			continue
		}
		if !n.resolve(ctx, conn, head) {
			return false
		}
	}
	return false
}

// resolve reads a trimmed row's full row and delivers it, or ends its subscribers with a gap.
// It reports false when conn must be replaced or the listener is stopping.
func (n *Notifier) resolve(ctx context.Context, conn Conn, head queued) bool {
	started := time.Now()
	var row *event.Row
	err, expired := errNotConnected, false
	if conn != nil {
		timeoutMs := n.timeoutMs()
		// A read that outlives twice the server-side bound has wedged the connection.
		rctx, cancel := context.WithTimeout(ctx, 2*time.Duration(timeoutMs)*time.Millisecond)
		row, err = conn.Resolve(rctx, head.row.EventID, head.recordedAt, timeoutMs)
		expired = err != nil && rctx.Err() != nil
		cancel()
		if ctx.Err() != nil {
			return false
		}
	}
	if err == nil && row != nil {
		n.mu.Lock()
		n.fanOut(*row, head.subs)
		n.mu.Unlock()
		return true
	}

	gap := &GapError{NotFound: err == nil}
	reason := "not_found"
	if gap.NotFound {
		gap.Message = fmt.Sprintf("ledger event %s not found while resolving trimmed notification", head.row.EventID)
	} else {
		gap.Message = fmt.Sprintf("ledger event %s could not be resolved: %s", head.row.EventID, err)
		reason = "error"
		var state interface{ SQLState() string }
		if expired || (errors.As(err, &state) && state.SQLState() == queryCanceled) {
			reason = "timeout"
		}
	}
	n.mu.Lock()
	for _, sub := range head.subs {
		if _, ok := n.subs[sub]; ok {
			delete(n.subs, sub)
			sub.end(gap)
		}
	}
	depth := len(n.queue) + 1
	n.mu.Unlock()
	slog.WarnContext(ctx, "trimmed row resolve failed", "eventId", head.row.EventID, "sequence", head.row.Sequence,
		"reason", reason, "elapsedMs", time.Since(started).Milliseconds(), "queueDepth", depth)
	return !expired
}
