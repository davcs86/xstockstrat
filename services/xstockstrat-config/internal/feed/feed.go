// Package feed holds the current config snapshots and streams them to subscribers.
//
// Feed.mu stands in for the single thread this service was designed on: a critical section covers
// everything that must look instantaneous to the other goroutines, and the lock is released only for
// a Source read, a Conn call or a send. Splitting a section lets a subscriber see an extra or a
// missing update.
package feed

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	configv1 "github.com/xstockstrat/contracts/gen/go/config/v1"

	"github.com/xstockstrat/config/internal/telemetry"
	"github.com/xstockstrat/config/internal/value"
)

// Constants rather than config keys: config cannot watch its own keys. Clients redial after 30 s of
// silence, so tickInterval must stay well under that (PLAT-20).
const (
	backoffInitial    = time.Second
	backoffMax        = 30 * time.Second
	tickInterval      = 10 * time.Second
	heartbeatDeadline = 30 * time.Second
	stallAfter        = 30 * time.Second
	backstopInterval  = 300 * time.Second
	statementLimit    = 15 * time.Second
)

// Source reads config rows. A read must not depend on the cancellation of the context it is given.
type Source interface {
	Globals(ctx context.Context) ([]value.Row, error)
	Namespace(ctx context.Context, namespace, environment string) ([]value.Row, error)
	User(ctx context.Context, namespace, environment, userID string) ([]value.Row, error)
}

// Send delivers one message to a client.
type Send func(*configv1.ConfigSnapshot) error

// Options are for tests; the zero value is what the service runs with.
type Options struct {
	// DisableTick turns the 10 s re-send off, so that a test can count messages.
	DisableTick bool
}

type pair struct{ namespace, environment string }

type Feed struct {
	source     Source
	acquire    Acquire
	options    Options
	instanceID string

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	work   chan struct{}
	beats  int // sent so far; only the listener goroutine counts

	mu        sync.Mutex
	snapshots map[pair]*value.Namespace
	subs      []*subscriber // ascending seq
	seq       uint64

	jobs          []job
	queued        int
	headStartedAt time.Time
	stalled       bool

	session       *session
	connectedOnce bool
	backoff       time.Duration
	reconnectAt   time.Time
}

func New(source Source, acquire Acquire, options Options) *Feed {
	ctx, cancel := context.WithCancel(context.Background())
	return &Feed{
		source:     source,
		acquire:    acquire,
		options:    options,
		instanceID: uuid.NewString(),
		ctx:        ctx,
		cancel:     cancel,
		work:       make(chan struct{}, 1),
		snapshots:  map[pair]*value.Namespace{},
		backoff:    backoffInitial,
	}
}

// Start listens, loads every global row and then keeps running until Stop. It fails when there is no
// connection to listen on, when LISTEN fails or when the load fails.
func (f *Feed) Start(ctx context.Context) error {
	boot := make(chan error, 1)
	f.wg.Go(f.runJobs)
	f.wg.Go(func() { f.runListener(boot) })
	select {
	case err := <-boot:
		if err != nil {
			return err
		}
	case <-ctx.Done():
		return ctx.Err()
	}
	if !f.options.DisableTick {
		f.wg.Go(func() { f.every(tickInterval, f.tick) })
	}
	f.wg.Go(func() { f.every(backstopInterval, f.backstop) })
	return nil
}

// Stop ends the feed and waits for its goroutines; a read in progress is waited for.
func (f *Feed) Stop() {
	f.cancel()
	f.wg.Wait()
}

func (f *Feed) every(interval time.Duration, run func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			run()
		case <-f.ctx.Done():
			return
		}
	}
}

// after collects what a critical section wants done once the lock is released: logs and metrics.
type after []func()

func (a *after) add(fn func()) { *a = append(*a, fn) }

// critical runs section under mu. The unlock is deferred so that a recovered panic cannot leave every
// subscriber blocked.
func (f *Feed) critical(section func(later *after)) {
	var later after
	func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		section(&later)
	}()
	for _, fn := range later {
		fn()
	}
}

// current is the global snapshot of p; the caller holds mu.
func (f *Feed) current(p pair) *value.Namespace {
	if ns, ok := f.snapshots[p]; ok {
		return ns
	}
	return value.Empty(p.namespace, p.environment)
}

// Resolve returns the effective values for a user, or the global ones for "".
func (f *Feed) Resolve(ctx context.Context, namespace, environment, userID string) (*value.Namespace, error) {
	var base *value.Namespace
	f.critical(func(*after) { base = f.current(pair{namespace, environment}) })
	if userID == "" {
		return base, nil
	}
	rows, err := f.source.User(ctx, namespace, environment, userID)
	if err != nil {
		return nil, err
	}
	return base.Overlay(rows), nil
}

// tick keeps the streams alive: it drops a silent listener, notices a wedged queue and re-sends every
// subscriber's last payload, unless the queue is wedged, so that clients redial.
func (f *Feed) tick() {
	defer func() {
		if r := recover(); r != nil {
			slog.Warn("config liveness tick failed", "error", panicText(r))
		}
	}()
	f.critical(func(later *after) {
		now := time.Now()
		if s := f.session; s != nil && now.Sub(s.lastBeatAt) > heartbeatDeadline {
			f.drop(s, errHeartbeatMissed, later)
		}
		if age := now.Sub(f.headStartedAt); !f.headStartedAt.IsZero() && age > stallAfter && !f.stalled {
			f.stalled = true
			queued := f.queued
			later.add(func() {
				slog.Error("config serial chain stalled", "headAgeMs", age.Milliseconds(), "queued", queued)
			})
		}
		if f.stalled {
			return
		}
		count := 0
		for _, sub := range f.subs {
			if sub.pending || sub.paused || sub.last == nil {
				continue
			}
			sub.push(sub.last, delta)
			count++
		}
		later.add(func() { slog.Debug("Re-sent last config payload", "subscribers", count) })
	})
}

func markReloaded() { telemetry.SetLastReload(time.Now()) }
