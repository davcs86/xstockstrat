// Package audit reports admin user changes to the ledger. It is best-effort: a ledger outage must
// never fail, hold up for longer than appendTimeout, or roll back the change it reports.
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

// appendTimeout is how long an admin's reply can wait for a stuck ledger.
const appendTimeout = 3 * time.Second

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

type Client struct {
	ledger  ledgerv1.LedgerServiceClient
	timeout time.Duration
}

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

func NewWithClient(client ledgerv1.LedgerServiceClient) *Client {
	return &Client{ledger: client, timeout: appendTimeout}
}

// Append returns when the ledger has answered or failed, or after the timeout: the ledger may still
// store that event. It logs and counts a failure.
func (c *Client) Append(ctx context.Context, eventType, targetUserID string, md metadata.MD, payload map[string]any) {
	// A caller that hangs up does not cancel the report.
	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout)
	defer cancel()
	err := c.append(callCtx, eventType, targetUserID, md, payload)
	if err == nil {
		return
	}
	telemetry.RecordAuditFailure(ctx, eventType)
	// Not callCtx.Err(): gRPC can report the timeout just before the context does.
	if deadline, _ := callCtx.Deadline(); !time.Now().Before(deadline) {
		slog.ErrorContext(ctx, "ledger did not answer the audit append in time (best-effort)", "eventType", eventType, "timeout", c.timeout.String())
		return
	}
	slog.ErrorContext(ctx, "ledger audit append failed (best-effort)", "eventType", eventType, "error", errorText(err))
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

	started := time.Now()
	defer func() { telemetry.RecordAuditAppendDuration(ctx, time.Since(started).Seconds()) }()
	body, err := structpb.NewStruct(payload)
	if err != nil {
		return err
	}
	// No idempotency key: nothing is retried, and one built from the caller's trace id would let a reused
	// id hide a later change.
	_, err = c.ledger.AppendEvent(metadata.NewOutgoingContext(ctx, outgoing), &ledgerv1.AppendEventRequest{
		EventType:     eventType,
		SourceService: "xstockstrat-identity",
		StreamKey:     "user:" + targetUserID,
		CorrelationId: traceID,
		Payload:       body,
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
