// Package hub fans alerts out to the open StreamAlerts calls.
package hub

import (
	"context"
	"log/slog"
	"slices"
	"sync"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/alert"
	"github.com/xstockstrat/notify/internal/telemetry"
)

// Fixed invariant (F-07): a memory bound in alerts per subscriber, not a config key.
const maxQueued = 1024

// Filter selects the alerts of one subscriber; empty Categories or Severities match everything.
type Filter struct {
	UserID     string
	Categories []string
	Severities []notifyv1.AlertSeverity
}

func (f Filter) matches(a *notifyv1.Alert) bool {
	return (a.GetTargetUserId() == "" || a.GetTargetUserId() == f.UserID) &&
		(len(f.Categories) == 0 || slices.Contains(f.Categories, a.GetCategory())) &&
		(len(f.Severities) == 0 || slices.Contains(f.Severities, a.GetSeverity()))
}

// Subscriber is one open stream. Its queue is closed when it is evicted.
type Subscriber struct {
	id     string
	filter Filter
	queue  chan *notifyv1.Alert
	// pending counts alerts not yet handed to the transport, the one being sent included; Hub.mu guards it.
	pending int
}

type Hub struct {
	mu   sync.Mutex
	subs map[*Subscriber]struct{}
}

func New() *Hub { return &Hub{subs: map[*Subscriber]struct{}{}} }

// Len is the number of open streams.
func (h *Hub) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

func (h *Hub) Add(ctx context.Context, f Filter) *Subscriber {
	severities := make([]notifyv1.AlertSeverity, len(f.Severities))
	for i, s := range f.Severities {
		severities[i] = alert.NormalizeSeverity(s)
	}
	f.Severities = severities
	sub := &Subscriber{id: uuid.NewString(), filter: f, queue: make(chan *notifyv1.Alert, maxQueued)}
	h.mu.Lock()
	h.subs[sub] = struct{}{}
	h.mu.Unlock()
	slog.InfoContext(ctx, "New StreamAlerts subscriber", "subId", sub.id, "userId", f.UserID,
		"categories", append([]string{}, f.Categories...)) // [] rather than null
	return sub
}

// remove reports whether this call took the subscriber out: only then may its end be counted or logged.
func (h *Hub) remove(sub *Subscriber) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, open := h.subs[sub]
	delete(h.subs, sub)
	return open
}

// Broadcast queues a for every matching subscriber and returns how many took it. It never waits: a
// subscriber that already has maxQueued alerts is evicted. The alert must not be changed afterwards.
func (h *Hub) Broadcast(ctx context.Context, a *notifyv1.Alert) (delivered int) {
	evicted := 0
	h.mu.Lock()
	for sub := range h.subs {
		if !sub.filter.matches(a) {
			continue
		}
		if sub.pending >= maxQueued {
			delete(h.subs, sub)
			close(sub.queue)
			evicted++
			continue
		}
		sub.pending++
		sub.queue <- a // cannot block: pending is never below the queue's length
		delivered++
	}
	h.mu.Unlock()
	for range evicted {
		telemetry.RecordStreamEviction(ctx, telemetry.EvictionBackpressure)
		slog.WarnContext(ctx, "StreamAlerts subscriber evicted", "reason", string(telemetry.EvictionBackpressure))
	}
	return delivered
}

// Serve sends sub's alerts until the client leaves, a send fails or sub is evicted. An evicted
// subscriber still gets what was queued for it before the status.
func (h *Hub) Serve(ctx context.Context, sub *Subscriber, send func(*notifyv1.Alert) error) error {
	for {
		select {
		case <-ctx.Done():
			return h.disconnected(ctx, sub)
		case a, open := <-sub.queue:
			if !open {
				return status.Error(codes.ResourceExhausted, "slow consumer evicted")
			}
			if err := send(a); err != nil {
				if ctx.Err() != nil {
					return h.disconnected(ctx, sub)
				}
				if h.remove(sub) {
					telemetry.RecordStreamEviction(ctx, telemetry.EvictionWriteError)
					slog.WarnContext(ctx, "StreamAlerts subscriber evicted", "reason", string(telemetry.EvictionWriteError))
				}
				return err
			}
			h.mu.Lock()
			sub.pending--
			h.mu.Unlock()
		}
	}
}

func (h *Hub) disconnected(ctx context.Context, sub *Subscriber) error {
	if h.remove(sub) {
		slog.InfoContext(ctx, "StreamAlerts subscriber disconnected", "subId", sub.id)
	}
	return status.FromContextError(ctx.Err()).Err()
}
