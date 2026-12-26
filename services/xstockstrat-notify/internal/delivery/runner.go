package delivery

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
)

// Fixed mechanism constants (F-07), the same for both queues.
const (
	tickInterval = 5 * time.Second
	maxInFlight  = 4
)

// runner owns what both queue workers share: the ticker, the claims and the stop. A row whose id is in
// inFlight belongs to a running attempt; that is valid for one service instance only.
type runner struct {
	mu       sync.Mutex
	inFlight map[string]context.CancelFunc
	ticking  bool
	started  bool
	stopped  bool
	quit     chan struct{}
	running  sync.WaitGroup // the loop, the tick and every claim
}

func newRunner() *runner {
	return &runner{inFlight: map[string]context.CancelFunc{}, quit: make(chan struct{})}
}

func (r *runner) start(tick func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started || r.stopped {
		return
	}
	r.started = true
	r.running.Go(func() {
		ticker := time.NewTicker(tickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-r.quit:
				return
			case <-ticker.C:
			}
			tick()
			// A tick that came due meanwhile is dropped, not run at once.
			select {
			case <-ticker.C:
			default:
			}
		}
	})
}

// stop cancels the requests in flight and refuses new work. The channel closes once every tick and
// claim has ended; nothing but the requests is cut short.
func (r *runner) stop() <-chan struct{} {
	r.mu.Lock()
	if !r.stopped {
		r.stopped = true
		close(r.quit)
	}
	for _, cancel := range r.inFlight {
		cancel()
	}
	r.mu.Unlock()
	done := make(chan struct{})
	go func() {
		r.running.Wait()
		close(done)
	}()
	return done
}

func (r *runner) isStopped() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stopped
}

// once runs tick unless one is running already.
func (r *runner) once(tick func()) {
	r.mu.Lock()
	if r.ticking || r.stopped {
		r.mu.Unlock()
		return
	}
	r.ticking = true
	r.running.Add(1)
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.ticking = false
		r.mu.Unlock()
		r.running.Done()
	}()
	tick()
}

// slots is one consistent view: how many claims are free, and the ids a select must leave out.
func (r *runner) slots() (free int, claimed []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.inFlight {
		claimed = append(claimed, id)
	}
	return maxInFlight - len(r.inFlight), claimed
}

// claim runs work on its own goroutine. The context it passes ends when the runner stops and is for the
// outbound request only: a statement or an alert under way must finish.
func (r *runner) claim(ctx context.Context, id string, work func(request context.Context)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, taken := r.inFlight[id]; taken || r.stopped {
		return
	}
	request, cancel := context.WithCancel(ctx)
	r.inFlight[id] = cancel
	r.running.Go(func() {
		defer func() {
			cancel()
			r.mu.Lock()
			defer r.mu.Unlock()
			delete(r.inFlight, id)
		}()
		work(request)
	})
}

var errPanic = errors.New("panic")

// guard turns a panic into an error. Only a runtime error's own text is kept: any other value could
// carry message content.
func guard(work func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = errPanic
			if re, ok := p.(runtime.Error); ok {
				err = fmt.Errorf("%w: %w", errPanic, re)
			}
		}
	}()
	return work()
}

// positive reads a stored value <= 0 as the default.
func positive(stored, def int64) int64 {
	if stored > 0 {
		return stored
	}
	return def
}
