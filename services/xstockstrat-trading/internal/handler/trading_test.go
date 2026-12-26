package handler

import (
	"context"
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	"github.com/xstockstrat/trading/internal/middleware"
	"github.com/xstockstrat/trading/internal/service"
)

// passedCodes are the service codes a client sees unchanged; every other code reads Internal.
var passedCodes = []struct {
	grpc    codes.Code
	connect connect.Code
}{
	{codes.InvalidArgument, connect.CodeInvalidArgument},
	{codes.NotFound, connect.CodeNotFound},
	{codes.FailedPrecondition, connect.CodeFailedPrecondition},
	{codes.PermissionDenied, connect.CodePermissionDenied},
	{codes.Unavailable, connect.CodeUnavailable},
}

func TestConnectCodeFromErr(t *testing.T) {
	for _, tc := range passedCodes {
		if got := connectCodeFromErr(status.Error(tc.grpc, "refused")); got != tc.connect {
			t.Errorf("%v maps to %v, want %v", tc.grpc, got, tc.connect)
		}
	}
	for name, err := range map[string]error{"another status": status.Error(codes.Aborted, "refused"), "a plain error": errors.New("refused")} {
		if got := connectCodeFromErr(err); got != connect.CodeInternal {
			t.Errorf("%s maps to %v, want Internal", name, got)
		}
	}
}

func TestToGRPCError(t *testing.T) {
	for _, tc := range passedCodes {
		got := status.Convert(toGRPCError(connect.NewError(tc.connect, errors.New("refused"))))
		if got.Code() != tc.grpc || got.Message() != "refused" {
			t.Errorf("%v maps to %v %q, want %v %q", tc.connect, got.Code(), got.Message(), tc.grpc, "refused")
		}
	}
	for name, err := range map[string]error{"another code": connect.NewError(connect.CodeAborted, errors.New("refused")), "a plain error": errors.New("refused")} {
		if got := status.Code(toGRPCError(err)); got != codes.Internal {
			t.Errorf("%s maps to %v, want Internal", name, got)
		}
	}
}

// A cancel the broker refused while the order is still working answers Unavailable; the two mappers a
// handler method and its gRPC adapter apply in turn keep that code and the service's message.
func TestServiceStatus_KeepsCodeAndMessageThroughBothMappers(t *testing.T) {
	const cancelAgain = "order ord-1: the order is still working or was changed at the broker; cancel again"
	for _, tc := range passedCodes {
		got := status.Convert(toGRPCError(connect.NewError(connectCodeFromErr(status.Error(tc.grpc, cancelAgain)), status.Error(tc.grpc, cancelAgain))))
		if got.Code() != tc.grpc || !strings.Contains(got.Message(), cancelAgain) {
			t.Errorf("%v came out as %v %q, want the same code and the message", tc.grpc, got.Code(), got.Message())
		}
	}
}

// A resume the service refuses reaches the client with the service's code, not Internal.
func TestResumeAccount_RefusalKeepsItsCode(t *testing.T) {
	refusal := status.Convert(middleware.RequireAdminScope(context.Background()))

	// The service refuses a caller without the admin scope before it reads any of its state.
	_, err := NewTradingHandler(&service.TradingService{}).GRPCHandler().ResumeAccount(
		context.Background(), &tradingv1.ResumeAccountRequest{AccountId: "acct-1", Reason: "checked at the broker"})

	got := status.Convert(err)
	if got.Code() != refusal.Code() || !strings.Contains(got.Message(), refusal.Message()) {
		t.Fatalf("resume refusal came out as %v %q, want %v with %q", got.Code(), got.Message(), refusal.Code(), refusal.Message())
	}
}
