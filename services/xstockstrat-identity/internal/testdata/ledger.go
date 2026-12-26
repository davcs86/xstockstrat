package testdata

import (
	"context"
	"net"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
)

// Append is one AppendEvent call the fake ledger received.
type Append struct {
	Request  *ledgerv1.AppendEventRequest
	Headers  metadata.MD
	Deadline bool
}

// FakeLedger is a LedgerService over an in-memory connection. It records every append.
type FakeLedger struct {
	ledgerv1.UnimplementedLedgerServiceServer
	server *grpc.Server
	client ledgerv1.LedgerServiceClient

	mu      sync.Mutex
	appends []Append
	answer  func(context.Context) error
}

func NewFakeLedger(t *testing.T) *FakeLedger {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	l := &FakeLedger{server: grpc.NewServer()}
	ledgerv1.RegisterLedgerServiceServer(l.server, l)
	go func() { _ = l.server.Serve(lis) }()
	conn, err := grpc.NewClient("passthrough:///ledger",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	l.client = ledgerv1.NewLedgerServiceClient(conn)
	t.Cleanup(func() {
		_ = conn.Close()
		l.server.Stop()
	})
	return l
}

func (l *FakeLedger) Client() ledgerv1.LedgerServiceClient { return l.client }

// Answer runs before each reply: it can fail the call or hold it back. nil accepts again.
func (l *FakeLedger) Answer(answer func(context.Context) error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.answer = answer
}

// Stop makes the ledger unreachable.
func (l *FakeLedger) Stop() { l.server.Stop() }

func (l *FakeLedger) Appends() []Append {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Append(nil), l.appends...)
}

func (l *FakeLedger) AppendEvent(ctx context.Context, req *ledgerv1.AppendEventRequest) (*ledgerv1.AppendEventResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	_, deadline := ctx.Deadline()
	l.mu.Lock()
	l.appends = append(l.appends, Append{Request: req, Headers: md, Deadline: deadline})
	answer := l.answer
	l.mu.Unlock()
	if answer != nil {
		if err := answer(ctx); err != nil {
			return nil, err
		}
	}
	return &ledgerv1.AppendEventResponse{}, nil
}
