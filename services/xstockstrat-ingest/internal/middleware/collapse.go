package middleware

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// Identity headers.
const (
	HeaderUserID         = "x-user-id"
	HeaderAccessScope    = "x-access-scope"
	HeaderTraceID        = "x-trace-id"
	HeaderInternalCaller = "x-internal-caller"
)

// Collapse reduces each repeated identity header to its last value. It must run before
// UnaryServerInterceptor, which forwards the first: otherwise a request could be authorized as one
// user and forwarded as another.
func Collapse(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	collapsed := false
	for _, k := range []string{HeaderUserID, HeaderAccessScope, HeaderTraceID, HeaderInternalCaller} {
		if v := md.Get(k); len(v) > 1 {
			md.Set(k, v[len(v)-1])
			collapsed = true
		}
	}
	if collapsed {
		ctx = metadata.NewIncomingContext(ctx, md)
	}
	return handler(ctx, req)
}
