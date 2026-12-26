package push

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"

	identityv1 "github.com/xstockstrat/contracts/gen/go/identity/v1"
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/mtls"
	"github.com/xstockstrat/notify/internal/telemetry"
)

// Fixed invariant (F-07): the deadline of one admin lookup.
const lookupDeadline = 2 * time.Second

var (
	errNoIdentity = errors.New("IDENTITY_ENDPOINT unset")

	propagatedHeaders = []string{"x-user-id", "x-access-scope", "x-trace-id"}
)

// Admins asks identity who the admins are. It never caches: a demoted admin stops receiving at once.
type Admins struct {
	client identityv1.IdentityServiceClient // nil when no endpoint is configured
	flight singleflight.Group
}

// NewAdmins dials lazily. Without an endpoint every lookup fails, which disables untargeted push.
func NewAdmins(endpoint string) (*Admins, error) {
	if endpoint == "" {
		slog.Error("IDENTITY_ENDPOINT unset — untargeted Web Push disabled")
		return &Admins{}, nil
	}
	creds, err := mtls.ClientConfig("xstockstrat-identity")
	if err != nil {
		return nil, fmt.Errorf("mtls identity: %w", err)
	}
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(creds), telemetry.ClientStatsHandler(),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 30 * time.Second, Timeout: 10 * time.Second, PermitWithoutStream: true}))
	if err != nil {
		return nil, fmt.Errorf("dial identity: %w", err)
	}
	return &Admins{client: identityv1.NewIdentityServiceClient(conn)}, nil
}

// List forwards the caller headers of the inbound call in ctx. Concurrent calls share one lookup and with
// it the headers of the first caller.
func (a *Admins) List(ctx context.Context) ([]string, error) {
	if a.client == nil {
		return nil, errNoIdentity
	}
	ids, err, _ := a.flight.Do("", func() (any, error) {
		in, _ := metadata.FromIncomingContext(ctx)
		out := metadata.MD{}
		for _, name := range propagatedHeaders {
			if v := jscompat.JoinMetadata(in.Get(name)); v != "" {
				out.Set(name, v)
			}
		}
		// The caller's own deadline must not fail the lookup for those who joined it.
		call, cancel := context.WithTimeout(context.WithoutCancel(ctx), lookupDeadline)
		defer cancel()
		resp, err := a.client.ListAdminUserIds(metadata.NewOutgoingContext(call, out), &identityv1.ListAdminUserIdsRequest{})
		return resp.GetUserIds(), err
	})
	if err != nil {
		return nil, err
	}
	return ids.([]string), nil
}
