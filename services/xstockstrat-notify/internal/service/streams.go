package service

import (
	"google.golang.org/grpc"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/hub"
)

// StreamAlerts runs until the client leaves or falls too far behind. include_acknowledged has no effect:
// an alert is never acknowledged when it is emitted.
func (n *Notify) StreamAlerts(req *notifyv1.StreamAlertsRequest, stream grpc.ServerStreamingServer[notifyv1.Alert]) error {
	ctx := stream.Context()
	owner, err := ownerOf(ctx)
	if err != nil {
		return err
	}
	sub := n.hub.Add(ctx, hub.Filter{UserID: owner, Categories: req.GetCategories(), Severities: req.GetSeverities()})
	return n.hub.Serve(ctx, sub, stream.Send)
}
