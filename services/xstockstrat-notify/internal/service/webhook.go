package service

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/repository"
)

const (
	webhookNameMaxChars    = 256
	webhookPayloadMaxBytes = 64 * 1024
)

// Only the verified certificate authorizes FanoutWebhook, never a header.
var webhookCallers = []string{"xstockstrat-ingest"}

// peerNames returns nil when any link of the verified chain is missing.
func peerNames(ctx context.Context) []string {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 || len(info.State.VerifiedChains[0]) == 0 {
		return nil
	}
	return info.State.VerifiedChains[0][0].DNSNames
}

// FanoutWebhook queues one delivery. Every check precedes the insert, and a callback URL is a capability:
// no error or log line repeats it.
func (n *Notify) FanoutWebhook(ctx context.Context, req *notifyv1.FanoutWebhookRequest) (*notifyv1.FanoutWebhookResponse, error) {
	i := slices.IndexFunc(peerNames(ctx), func(name string) bool { return slices.Contains(webhookCallers, name) })
	if i < 0 {
		return nil, status.Error(codes.PermissionDenied, "peer not authorized for FanoutWebhook")
	}
	source := peerNames(ctx)[i]
	target, rejected := n.urls.CheckConfigured(ctx, n.cfg, req.GetCallbackUrl())
	if rejected != "" {
		return nil, status.Error(codes.InvalidArgument, "callback_url rejected: "+string(rejected))
	}
	if req.GetValidateOnly() {
		return &notifyv1.FanoutWebhookResponse{}, nil
	}
	if !validWebhookName(req.GetEventName()) || !validWebhookName(req.GetIdempotencyKey()) {
		return nil, status.Error(codes.InvalidArgument,
			fmt.Sprintf("event_name and idempotency_key are required (max %d characters)", webhookNameMaxChars))
	}
	payload := jscompat.StructJSON(jscompat.CleanStruct(req.GetPayload()))
	if len(payload) > webhookPayloadMaxBytes {
		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("payload exceeds %d bytes", webhookPayloadMaxBytes))
	}
	err := n.store.EnqueueWebhook(ctx, repository.NewDelivery{
		IdempotencyKey: req.GetIdempotencyKey(), CallbackURL: req.GetCallbackUrl(), EventName: req.GetEventName(),
		PayloadJSON: payload, SourceService: source,
	})
	if err != nil {
		slog.ErrorContext(ctx, "fanoutWebhook failed", "error", repository.Message(err), "origin", target.Authority())
		return nil, status.Error(codes.Internal, "webhook delivery could not be stored")
	}
	return &notifyv1.FanoutWebhookResponse{}, nil
}

func validWebhookName(s string) bool { return s != "" && jscompat.UTF16Len(s) <= webhookNameMaxChars }
