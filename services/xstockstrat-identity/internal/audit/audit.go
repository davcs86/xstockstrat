// Package audit reports admin user changes to the ledger. It is best-effort: a ledger outage must
// never fail, delay past the ledger's own answer, or roll back the change it reports.
package audit

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/genproto/googleapis/rpc/code"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/identity/internal/caller"
	"github.com/xstockstrat/identity/internal/mtls"
	"github.com/xstockstrat/identity/internal/telemetry"
)

// Without pings an append to a ledger that vanished would wait for the TCP timeout: it has no deadline.
var clientKeepalive = keepalive.ClientParameters{
	Time:                30 * time.Second,
	Timeout:             10 * time.Second,
	PermitWithoutStream: true,
}

// Appender takes the caller's metadata and a payload of safe fields only: never a request, a
// password, a hash or a token.
type Appender interface {
	Append(ctx context.Context, eventType, targetUserID string, md metadata.MD, payload map[string]any)
}

type Client struct{ ledger ledgerv1.LedgerServiceClient }

// New does not connect: the ledger may start after this service.
func New(endpoint string) (*Client, error) {
	creds, err := mtls.ClientConfig("xstockstrat-ledger")
	if err != nil {
		return nil, fmt.Errorf("mtls ledger: %w", err)
	}
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(creds), grpc.WithKeepaliveParams(clientKeepalive), telemetry.ClientStatsHandler())
	if err != nil {
		return nil, fmt.Errorf("dial ledger %s: %w", endpoint, err)
	}
	return NewWithClient(ledgerv1.NewLedgerServiceClient(conn)), nil
}

func NewWithClient(client ledgerv1.LedgerServiceClient) *Client { return &Client{ledger: client} }

// Append returns when the ledger has answered or failed. It logs and counts a failure.
func (c *Client) Append(ctx context.Context, eventType, targetUserID string, md metadata.MD, payload map[string]any) {
	if err := c.append(ctx, eventType, targetUserID, md, payload); err != nil {
		telemetry.RecordAuditFailure(ctx, eventType)
		slog.ErrorContext(ctx, "ledger audit append failed (best-effort)", "eventType", eventType, "error", errorText(err))
	}
}

func (c *Client) append(ctx context.Context, eventType, targetUserID string, md metadata.MD, payload map[string]any) error {
	// The headers are set here, not by an interceptor: a joined value goes out whole, an empty one not at all.
	outgoing := metadata.MD{}
	for _, header := range []string{caller.HeaderUserID, caller.HeaderAccessScope, caller.HeaderTraceID} {
		if v := caller.First(md, header); v != "" {
			outgoing.Set(header, v)
		}
	}
	traceID := caller.First(md, caller.HeaderTraceID)
	// Empty without a trace id: a key built from the clock would defeat the ledger's deduplication.
	idempotencyKey := ""
	if traceID != "" {
		idempotencyKey = eventType + ":" + targetUserID + ":" + traceID
	}

	started := time.Now()
	defer func() { telemetry.RecordAuditAppendDuration(ctx, time.Since(started).Seconds()) }()
	body, err := structpb.NewStruct(payload)
	if err != nil {
		return err
	}
	// No deadline, and a caller that hangs up does not cancel the report.
	_, err = c.ledger.AppendEvent(metadata.NewOutgoingContext(context.WithoutCancel(ctx), outgoing), &ledgerv1.AppendEventRequest{
		EventType:      eventType,
		SourceService:  "xstockstrat-identity",
		StreamKey:      "user:" + targetUserID,
		CorrelationId:  traceID,
		Payload:        body,
		IdempotencyKey: idempotencyKey,
	})
	return err
}

// errorText keeps the "<code> <NAME>: <details>" form log queries know.
func errorText(err error) string {
	s, ok := status.FromError(err)
	if !ok {
		return err.Error()
	}
	return fmt.Sprintf("%d %s: %s", s.Code(), code.Code(s.Code()), s.Message())
}
