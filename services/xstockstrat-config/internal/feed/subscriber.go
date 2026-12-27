package feed

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/telemetry"
	"github.com/xstockstrat/config/internal/value"
)

const (
	snapshot = configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_SNAPSHOT
	delta    = configv1.ConfigUpdateType_CONFIG_UPDATE_TYPE_DELTA
)

// pauseAt messages waiting behind an unfinished send pause a subscriber's re-sends, nothing else.
const pauseAt = 16

// Request is what a subscriber asked for; UserID "" is the global values.
type Request struct {
	Namespace   string
	Environment string
	UserID      string
	ClientID    string
	TraceID     string
}

// EndError ends a stream whose values could not be read.
type EndError struct{ Cause error }

func (e *EndError) Error() string { return "Internal error: " + e.Cause.Error() }
func (e *EndError) Unwrap() error { return e.Cause }

type message struct {
	ns         *value.Namespace
	updateType configv1.ConfigUpdateType
}

// subscriber is one open stream. Everything below wake is guarded by Feed.mu.
type subscriber struct {
	pair     pair
	userID   string
	clientID string
	traceID  string
	wake     chan struct{}

	seq uint64
	id  string
	// pending: the snapshot read is running. missed: a change was broadcast meanwhile.
	pending bool
	missed  bool
	paused  bool
	last    *value.Namespace
	// out is unbounded: a client that stops reading must not delay the queue or another subscriber.
	out []message
	end error
}

// push queues a message; the caller holds mu.
func (s *subscriber) push(ns *value.Namespace, updateType configv1.ConfigUpdateType) {
	s.last = ns
	s.out = append(s.out, message{ns, updateType})
	if len(s.out) >= pauseAt {
		s.paused = true
	}
	s.signal()
}

func (s *subscriber) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (f *Feed) index(seq uint64) (int, bool) {
	return slices.BinarySearchFunc(f.subs, seq, func(s *subscriber, seq uint64) int { return cmp.Compare(s.seq, seq) })
}

// The next five need mu held.

func (f *Feed) nextAfter(seq uint64) *subscriber {
	if i, _ := f.index(seq + 1); i < len(f.subs) {
		return f.subs[i]
	}
	return nil
}

func (f *Feed) registered(sub *subscriber) bool {
	_, ok := f.index(sub.seq)
	return ok
}

func (f *Feed) register(sub *subscriber) {
	f.seq++
	sub.seq = f.seq
	sub.id = strings.Join([]string{
		sub.pair.namespace, sub.pair.environment, sub.userID, sub.clientID, strconv.FormatUint(sub.seq, 10),
	}, ":")
	f.subs = append(f.subs, sub)
}

// remove reports whether sub was still registered; whoever removes it reports its end.
func (f *Feed) remove(sub *subscriber) bool {
	i, ok := f.index(sub.seq)
	if ok {
		f.subs = slices.Delete(f.subs, i, i+1)
	}
	return ok
}

// fail ends sub because its values could not be read. One failure counts under both reasons: the
// metric has always been recorded that way.
func (f *Feed) fail(sub *subscriber, err error, later *after) {
	if !f.remove(sub) {
		return
	}
	sub.out, sub.end = nil, &EndError{err}
	sub.signal()
	later.add(func() {
		attrs := []any{"subId", sub.id, "clientId", sub.clientID}
		if sub.traceID != "" {
			attrs = append(attrs, "traceId", sub.traceID)
		}
		slog.Error("WatchConfig subscriber terminated", append(attrs, "error", err.Error())...)
		telemetry.RecordWatchTerminated(context.Background(), telemetry.ReasonServerError)
		slog.Warn("WatchConfig subscriber error", "subId", sub.id, "error", sub.end.Error())
		telemetry.RecordWatchTerminated(context.Background(), telemetry.ReasonClientError)
	})
}

// disconnect ends sub because its client is gone or cannot be written to.
func (f *Feed) disconnect(sub *subscriber) {
	f.critical(func(later *after) {
		if f.remove(sub) {
			later.add(func() { slog.Info("Subscriber disconnected", "subId", sub.id) })
		}
	})
}

// Watch streams the values for req through send, on the calling goroutine, until the client leaves or
// the stream fails: a SNAPSHOT first, then a DELTA carrying the full namespace for every change.
func (f *Feed) Watch(ctx context.Context, req Request, send Send) error {
	sub := &subscriber{
		pair:     pair{req.Namespace, req.Environment},
		userID:   req.UserID,
		clientID: req.ClientID,
		traceID:  req.TraceID,
		wake:     make(chan struct{}, 1),
	}
	var base *value.Namespace
	f.critical(func(*after) {
		f.register(sub)
		base = f.current(sub.pair)
		if sub.userID == "" {
			sub.push(base, snapshot)
		} else {
			sub.pending = true
		}
	})
	defer context.AfterFunc(ctx, func() { f.disconnect(sub) })()

	if sub.userID != "" {
		f.catchUp(ctx, sub, base)
	}
	return f.drain(ctx, sub, send)
}

// catchUp reads a per-user subscriber's first snapshot, and reads again as long as changes were
// broadcast during the read. Nothing is sent before it ends: sending would stretch the time in which
// several changes collapse into one.
func (f *Feed) catchUp(ctx context.Context, sub *subscriber, base *value.Namespace) {
	updateType := snapshot
	for pending := true; pending; updateType = delta {
		rows, err := f.source.User(ctx, sub.pair.namespace, sub.pair.environment, sub.userID)
		var ns *value.Namespace
		if err == nil {
			ns = base.Overlay(rows)
		}
		f.critical(func(later *after) {
			pending = false
			if !f.registered(sub) {
				return
			}
			if err != nil {
				f.fail(sub, err, later)
				return
			}
			sub.push(ns, updateType)
			pending, sub.missed = sub.missed, false
			sub.pending = pending
			base = f.current(sub.pair)
		})
	}
}

func (f *Feed) drain(ctx context.Context, sub *subscriber, send Send) error {
	for {
		var next message
		var ok bool
		var end error
		f.critical(func(*after) {
			end = sub.end
			if ok = len(sub.out) > 0; ok {
				next, sub.out[0] = sub.out[0], message{}
				sub.out = sub.out[1:]
			} else {
				sub.out, sub.paused = nil, false
			}
		})
		if end != nil {
			return end
		}
		if !ok {
			select {
			case <-sub.wake:
				continue
			case <-ctx.Done():
				f.disconnect(sub)
				return ctx.Err()
			}
		}
		msg, err := next.ns.Message(next.updateType)
		if err == nil {
			err = send(msg)
		}
		if err != nil {
			f.disconnect(sub)
			return err
		}
	}
}
