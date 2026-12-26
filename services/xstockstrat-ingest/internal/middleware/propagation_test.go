package middleware

import (
	"context"
	"reflect"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func outgoingAfter(t *testing.T, inbound metadata.MD) metadata.MD {
	t.Helper()
	var out metadata.MD
	_, err := UnaryServerInterceptor(metadata.NewIncomingContext(context.Background(), inbound), nil, nil,
		func(ctx context.Context, _ any) (any, error) {
			return nil, UnaryClientInterceptor(ctx, "/x", nil, nil, nil, func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
				out, _ = metadata.FromOutgoingContext(ctx)
				return nil
			})
		})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPropagationForwardsTheTrio(t *testing.T) {
	got := outgoingAfter(t, metadata.Pairs("x-user-id", "u1", "x-access-scope", "4", "x-trace-id", "t1", "x-internal-caller", "c", "other", "o"))
	want := metadata.Pairs("x-user-id", "u1", "x-access-scope", "4", "x-trace-id", "t1")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("outgoing = %v, want %v", got, want)
	}
}

// FR-10(o): absent members travel empty as soon as one is present; none travels when all are absent.
func TestPropagationOfPartialAndAbsentTrio(t *testing.T) {
	if got, want := outgoingAfter(t, metadata.Pairs("x-trace-id", "t1")), metadata.Pairs("x-user-id", "", "x-access-scope", "", "x-trace-id", "t1"); !reflect.DeepEqual(got, want) {
		t.Errorf("partial trio: outgoing = %v, want %v", got, want)
	}
	if got := outgoingAfter(t, metadata.MD{}); len(got) != 0 {
		t.Errorf("no trio: outgoing = %v, want none", got)
	}
}
