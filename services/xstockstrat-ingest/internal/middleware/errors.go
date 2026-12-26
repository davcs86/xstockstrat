package middleware

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ServicePrefix scopes ingest's own interceptors: health checks pass them untouched.
const ServicePrefix = "/xstockstrat.ingest.v1.IngestService/"

// Error is a refusal a handler chose. Only this type decides a status code: a peer's status that
// escapes a handler is an unhandled error, never this RPC's own code.
type Error struct {
	Code    codes.Code
	Message string
}

func (e *Error) Error() string { return e.Message }

// Errorf returns an *Error.
func Errorf(code codes.Code, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// MapErrors turns a handler's failure into the RPC's status; it must be the outermost interceptor.
// A done request outranks every other failure, a recovered panic included.
func MapErrors(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	if !strings.HasPrefix(info.FullMethod, ServicePrefix) {
		return handler(ctx, req)
	}
	defer func() {
		r := recover()
		if r != nil {
			err = fmt.Errorf("%v", r)
		}
		if err == nil {
			return
		}
		resp = nil
		if ctx.Err() != nil {
			err = doneStatus(ctx)
			return
		}
		var refusal *Error
		if errors.As(err, &refusal) {
			err = status.Error(refusal.Code, refusal.Message)
			return
		}
		args := []any{"error", err}
		if r != nil {
			args = append(args, "stack", string(debug.Stack()))
		}
		slog.ErrorContext(ctx, "Unexpected error raised by servicer method ["+info.FullMethod+"]", args...)
		err = status.Error(codes.Unknown, err.Error())
	}()
	return handler(ctx, req)
}

// deadlineSlack covers a client that times out and resets the call microseconds before the server's own
// timer fires: that is an expired deadline, not a cancellation.
const deadlineSlack = 10 * time.Millisecond

// doneStatus reads the clock because such a reset cancels ctx, so ctx.Err alone would misname it.
func doneStatus(ctx context.Context) error {
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= deadlineSlack {
		return status.Error(codes.DeadlineExceeded, context.DeadlineExceeded.Error())
	}
	return status.Error(codes.Canceled, context.Canceled.Error())
}
