// Package lifecycle keeps background work inside the process's lifetime: what stops it, what survives
// a request, and what may no longer happen once it is stopped.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
)

// ErrStopped reports work abandoned because its context ended. Whoever receives it writes, emits and
// logs nothing more: the pool and the peers may already be closing.
var ErrStopped = errors.New("stopped")

// JobContext is the context of work a request starts and does not wait for: it ends with life, not with
// the request, and still carries the request's values (identity headers, trace).
func JobContext(life, request context.Context) context.Context {
	return jobContext{Context: life, values: request}
}

type jobContext struct {
	context.Context
	values context.Context
}

func (c jobContext) Value(key any) any { return c.values.Value(key) }

// Guard runs fn and turns a panic into an error. When ctx is done it returns ErrStopped whatever fn
// returned, so ctx must be the job's or the request's own context, never one with a derived timeout.
func Guard(ctx context.Context, fn func() error) (err error) {
	if ctx.Err() != nil {
		return ErrStopped
	}
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(ctx, "recovered panic", "error", r, "stack", string(debug.Stack()))
			err = fmt.Errorf("%v", r)
		}
		if ctx.Err() != nil {
			err = ErrStopped
		}
	}()
	return fn()
}

// BestEffort runs a step whose failure is logged as "<what>: <error>" and otherwise ignored. It returns
// ErrStopped when ctx is done, which the caller must pass on.
func BestEffort(ctx context.Context, what string, fn func() error) error {
	err := Guard(ctx, fn)
	if errors.Is(err, ErrStopped) {
		return err
	}
	if err != nil {
		slog.WarnContext(ctx, what+": "+err.Error())
	}
	return nil
}
