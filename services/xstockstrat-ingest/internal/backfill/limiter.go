package backfill

import (
	"container/list"
	"context"
	"sync"
)

// Limiter counts running jobs against a limit it re-reads on every admission. Lowering the limit
// never interrupts a holder; raising it admits waiters on Wake. Waiters are admitted in order.
type Limiter struct {
	limit func() int

	mu      sync.Mutex
	inUse   int
	waiters list.List // of chan struct{}, closed on admission
}

// NewLimiter returns a limiter reading limit per admission.
func NewLimiter(limit func() int) *Limiter { return &Limiter{limit: limit} }

// Acquire blocks until a slot is free or ctx is done.
func (l *Limiter) Acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	if l.waiters.Len() == 0 && l.inUse < l.limit() {
		l.inUse++
		l.mu.Unlock()
		return nil
	}
	admitted := make(chan struct{})
	elem := l.waiters.PushBack(admitted)
	l.admit()
	l.mu.Unlock()

	select {
	case <-admitted:
		return nil
	case <-ctx.Done():
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	select {
	case <-admitted: // admitted while giving up: hand the slot on
		l.inUse--
	default:
		l.waiters.Remove(elem)
	}
	l.admit()
	return ctx.Err()
}

// Release frees a slot taken by Acquire.
func (l *Limiter) Release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.inUse--
	l.admit()
}

// Wake re-reads the limit for the waiters; call it when the limit may have changed.
func (l *Limiter) Wake() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.admit()
}

func (l *Limiter) admit() {
	for l.waiters.Len() > 0 && l.inUse < l.limit() {
		close(l.waiters.Remove(l.waiters.Front()).(chan struct{}))
		l.inUse++
	}
}
