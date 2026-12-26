package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/testdata"
)

const method = ServicePrefix + "GetBackfillStatus"

func mapped(ctx context.Context, fullMethod string, handler func(context.Context) error) error {
	_, err := MapErrors(ctx, nil, &grpc.UnaryServerInfo{FullMethod: fullMethod}, func(ctx context.Context, _ any) (any, error) {
		return "response", handler(ctx)
	})
	return err
}

func expired(t *testing.T) context.Context {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	t.Cleanup(cancel)
	return ctx
}

func canceled(t *testing.T, deadline time.Time) context.Context {
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	cancel()
	return ctx
}

func TestMapErrorsPrecedence(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	later := time.Now().Add(time.Hour)
	refuse := func(context.Context) error { return Errorf(codes.NotFound, "job %s not found", "j") }
	explode := func(context.Context) error { panic("boom") }
	for name, c := range map[string]struct {
		ctx     context.Context
		handler func(context.Context) error
		code    codes.Code
		message string
		logged  bool
	}{
		"no error outranks a done request": {expired(t), func(context.Context) error { return nil }, codes.OK, "", false},
		"refusal":                          {context.Background(), refuse, codes.NotFound, "job j not found", false},
		"refusal after expiry":             {expired(t), refuse, codes.DeadlineExceeded, "context deadline exceeded", false},
		"refusal after cancel":             {canceled(t, later), refuse, codes.Canceled, "context canceled", false},
		"panic after cancel":               {canceled(t, later), explode, codes.Canceled, "context canceled", false},
		"peer status": {context.Background(), func(context.Context) error { return status.Error(codes.NotFound, "peer") },
			codes.Unknown, "rpc error: code = NotFound desc = peer", true},
		"a derived timeout is not the request's": {context.Background(), func(context.Context) error { return context.DeadlineExceeded },
			codes.Unknown, "context deadline exceeded", true},
		"panic": {context.Background(), explode, codes.Unknown, "boom", true},
	} {
		before := len(logs.Records())
		err := mapped(c.ctx, method, c.handler)
		if s := status.Convert(err); s.Code() != c.code || s.Message() != c.message {
			t.Errorf("%s: %v %q, want %v %q", name, s.Code(), s.Message(), c.code, c.message)
		}
		recs := logs.Records()[before:]
		if (len(recs) == 1) != c.logged {
			t.Errorf("%s: %d log records, want logged=%v", name, len(recs), c.logged)
			continue
		}
		if c.logged && (recs[0].Level != slog.LevelError || recs[0].Message != "Unexpected error raised by servicer method ["+method+"]") {
			t.Errorf("%s: log = %v %q", name, recs[0].Level, recs[0].Message)
		}
	}
}

// A client reset that lands as the deadline passes cancels the context instead of expiring it.
func TestMapErrorsReadsTheClockForAnExpiredDeadline(t *testing.T) {
	for remaining, want := range map[time.Duration]codes.Code{
		-time.Millisecond:     codes.DeadlineExceeded,
		50 * time.Microsecond: codes.DeadlineExceeded,
		time.Second:           codes.Canceled,
	} {
		err := mapped(canceled(t, time.Now().Add(max(remaining, 0))), method, func(ctx context.Context) error {
			time.Sleep(max(-remaining, 0))
			return ctx.Err()
		})
		if status.Code(err) != want {
			t.Errorf("%v left: status = %v, want %v", remaining, err, want)
		}
	}
}

func TestMapErrorsLeavesOtherServicesAlone(t *testing.T) {
	want := status.Error(codes.NotFound, "unknown service")
	if err := mapped(context.Background(), "/grpc.health.v1.Health/Check", func(context.Context) error { return want }); err != want {
		t.Errorf("error = %v, want it unchanged", err)
	}
}

// server answers GetBackfillStatus with whatever the test asks for, behind the real interceptor.
type server struct {
	ingestv1.UnimplementedIngestServiceServer
	handle func(context.Context) error
}

func (s server) GetBackfillStatus(ctx context.Context, _ *ingestv1.GetBackfillStatusRequest) (*ingestv1.BackfillJob, error) {
	return &ingestv1.BackfillJob{}, s.handle(ctx)
}

// Every Python vector's span outcome is reproduced by a real handler; an unknown name fails, so a new
// vector cannot be skipped silently.
func TestStatusCodesMatchTheSharedVectors(t *testing.T) {
	testdata.CaptureLogs(t)
	raw, err := os.ReadFile("../../../../scripts/testdata/rpc-status-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Vectors []struct {
			Name         string
			AppliesTo    []string   `json:"applies_to"`
			ExpectedCode codes.Code `json:"expected_code"`
		}
	}
	// codes.Code decodes from its number.
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	untilDone := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	fail := func(err error) func(context.Context) error { return func(context.Context) error { return err } }
	behaviors := map[string]func(context.Context) error{
		"ok":                      fail(nil),
		"abort NOT_FOUND":         fail(Errorf(codes.NotFound, "nope")),
		"unhandled ValueError":    fail(errors.New("bad value")),
		"bare Exception":          func(context.Context) error { panic(errors.New("bare")) },
		"deadline-expired cancel": untilDone,
		"client cancel":           untilDone,
		"ERROR status only":       fail(status.Error(codes.Unavailable, "a peer's status")),
	}
	for _, vec := range v.Vectors {
		if !slices.Contains(vec.AppliesTo, "python") {
			continue
		}
		handle, ok := behaviors[vec.Name]
		if !ok {
			t.Errorf("vector %q has no behavior in this test", vec.Name)
			continue
		}
		recorded := make(chan codes.Code, 1)
		observe := func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
			resp, err := handler(ctx, req)
			recorded <- status.Code(err)
			return resp, err
		}
		lis := bufconn.Listen(1 << 16)
		srv := grpc.NewServer(grpc.ChainUnaryInterceptor(observe, MapErrors))
		ingestv1.RegisterIngestServiceServer(srv, server{handle: handle})
		go func() { _ = srv.Serve(lis) }()
		conn, err := grpc.NewClient("passthrough:///ingest", grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		switch vec.Name {
		case "deadline-expired cancel":
			ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
		case "client cancel":
			time.AfterFunc(50*time.Millisecond, cancel)
		}
		_, _ = ingestv1.NewIngestServiceClient(conn).GetBackfillStatus(ctx, &ingestv1.GetBackfillStatusRequest{})
		if got := <-recorded; got != vec.ExpectedCode {
			t.Errorf("%s: recorded %v, want %v", vec.Name, got, vec.ExpectedCode)
		}
		cancel()
		_ = conn.Close()
		srv.Stop()
	}
}

func TestPanicLogCarriesTheStack(t *testing.T) {
	logs := testdata.CaptureLogs(t)
	_ = mapped(context.Background(), method, func(context.Context) error { panic("boom") })
	stack := ""
	logs.Records()[0].Attrs(func(a slog.Attr) bool {
		if a.Key == "stack" {
			stack = a.Value.String()
		}
		return true
	})
	if !strings.Contains(stack, "TestPanicLogCarriesTheStack") {
		t.Errorf("stack = %q", stack)
	}
}

// Authorization and propagation must see the same identity: the last value of a repeated header.
func TestCollapseKeepsTheLastIdentityHeader(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-id", "a", "x-user-id", "b", "x-access-scope", "1", "x-access-scope", "4", "x-trace-id", "t1", "x-trace-id", "t2",
		"x-internal-caller", "c1", "x-internal-caller", "c2", "other", "1", "other", "2"))
	_, err := Collapse(ctx, nil, nil, func(ctx context.Context, req any) (any, error) {
		md, _ := metadata.FromIncomingContext(ctx)
		for k, want := range map[string][]string{"x-user-id": {"b"}, "x-access-scope": {"4"}, "x-trace-id": {"t2"}, "x-internal-caller": {"c2"}, "other": {"1", "2"}} {
			if got := md.Get(k); !slices.Equal(got, want) {
				t.Errorf("%s = %v, want %v", k, got, want)
			}
		}
		return UnaryServerInterceptor(ctx, req, nil, func(ctx context.Context, _ any) (any, error) {
			if got, want := FromContext(ctx), (PropagationData{UserID: "b", AccessScope: "4", TraceID: "t2"}); got != want {
				t.Errorf("propagated = %+v, want %+v", got, want)
			}
			return nil, nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if md, _ := metadata.FromIncomingContext(ctx); len(md.Get("x-user-id")) != 2 {
		t.Error("the caller's metadata was changed in place")
	}
}
