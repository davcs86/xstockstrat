// Package service implements the NotifyService RPCs.
package service

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/notify/internal/alert"
	"github.com/xstockstrat/notify/internal/hub"
	"github.com/xstockstrat/notify/internal/jscompat"
	"github.com/xstockstrat/notify/internal/repository"
	"github.com/xstockstrat/notify/internal/telemetry"
	"github.com/xstockstrat/notify/internal/urlrule"
	"github.com/xstockstrat/notify/internal/webpush"
)

// maxListLimit bounds the rows of one ListAlerts answer, which is held in memory whole.
const (
	defaultListLimit = 50
	maxListLimit     = 200
)

var alertIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Store interface {
	InsertAlert(ctx context.Context, a repository.NewAlert) error
	AcknowledgeAlert(ctx context.Context, userID, alertID string) (bool, error)
	MarkRead(ctx context.Context, userID string, alertIDs []string) error
	ListAlerts(ctx context.Context, userID string, limit int64, unreadOnly bool) (alerts []repository.Alert, unread int64, err error)
	GetAlert(ctx context.Context, userID, alertID string) (*repository.Alert, error)
	UpsertSubscription(ctx context.Context, userID string, s repository.Subscription, userAgent string) (id string, err error)
	DeleteSubscription(ctx context.Context, endpoint string) (bool, error)
	EnqueueWebhook(ctx context.Context, d repository.NewDelivery) error
}

// Fanout copies alerts to Slack and email; the function Admit returns does the sending.
type Fanout interface {
	Admit(ctx context.Context, a *notifyv1.Alert) (send func(context.Context))
}

// Pusher copies alerts to browsers.
type Pusher interface {
	Dispatch(ctx context.Context, a *notifyv1.Alert)
}

type Notify struct {
	notifyv1.UnimplementedNotifyServiceServer
	store  Store
	cfg    urlrule.Config
	urls   *urlrule.Checker
	fanout Fanout
	push   Pusher
	hub    *hub.Hub
}

func New(store Store, cfg urlrule.Config, urls *urlrule.Checker, fanout Fanout, push Pusher) *Notify {
	n := &Notify{store: store, cfg: cfg, urls: urls, fanout: fanout, push: push, hub: hub.New()}
	telemetry.ObserveStreamSubscribers(n.hub.Len)
	return n
}

// Recover answers INTERNAL when a handler panics; without it one bad request would end the process.
func Recover(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "handler panicked", "method", info.FullMethod, "error", fmt.Sprint(p), "stack", string(debug.Stack()))
			resp, err = nil, status.Error(codes.Internal, "internal error")
		}
	}()
	return handler(ctx, req)
}

// ownerOf is the only source of the caller's identity: a user id in a request body is never read.
func ownerOf(ctx context.Context) (string, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	if owner := jscompat.JoinMetadata(md.Get("x-user-id")); owner != "" {
		return owner, nil
	}
	return "", status.Error(codes.InvalidArgument, "x-user-id header required")
}

func internal(err error) error { return status.Error(codes.Internal, repository.Message(err)) }

// One answer for a missing, a malformed and somebody else's id, so that they cannot be told apart.
func notFound() error { return status.Error(codes.NotFound, "alert not found") }

// EmitAlert is deliberately not authorized: every internal service calls it, some without metadata.
func (n *Notify) EmitAlert(ctx context.Context, req *notifyv1.EmitAlertRequest) (*notifyv1.EmitAlertResponse, error) {
	if jscompat.TrimSpace(req.GetTitle()) == "" || jscompat.TrimSpace(req.GetBody()) == "" {
		return nil, status.Error(codes.InvalidArgument, "title and body are required")
	}
	a, err := n.emit(ctx, req)
	if err != nil {
		slog.ErrorContext(ctx, "emitAlert failed", "error", repository.Message(err))
		return nil, internal(err)
	}
	return &notifyv1.EmitAlertResponse{AlertId: a.GetAlertId(), CreatedAt: a.GetCreatedAt()}, nil
}

// EmitInternal raises an alert of notify's own. The caller reports its error.
func (n *Notify) EmitInternal(ctx context.Context, req *notifyv1.EmitAlertRequest) error {
	_, err := n.emit(ctx, req)
	return err
}

// emit stores the alert, queues it on every matching stream and only then starts the side channels, which
// nothing waits for.
func (n *Notify) emit(ctx context.Context, req *notifyv1.EmitAlertRequest) (*notifyv1.Alert, error) {
	now := jscompat.TruncateMillis(time.Now())
	a := &notifyv1.Alert{
		AlertId:       uuid.NewString(),
		Severity:      alert.NormalizeSeverity(req.GetSeverity()),
		Category:      req.GetCategory(),
		Title:         req.GetTitle(),
		Body:          req.GetBody(),
		SourceService: req.GetSourceService(),
		TargetUserId:  req.GetTargetUserId(),
		CreatedAt:     timestamppb.New(now),
		Context:       jscompat.CleanStruct(req.GetContext()),
		Tags:          req.GetTags(),
		CorrelationId: req.GetCorrelationId(),
	}
	err := n.store.InsertAlert(ctx, repository.NewAlert{
		ID: a.AlertId, Severity: int32(a.Severity), Category: a.Category, Title: a.Title, Body: a.Body,
		SourceService: a.SourceService, TargetUserID: a.TargetUserId, ContextJSON: jscompat.StructJSON(a.Context),
		Tags: a.Tags, CorrelationID: a.CorrelationId, CreatedAt: now,
	})
	if err != nil {
		return nil, err
	}
	delivered := n.hub.Broadcast(ctx, a)
	slog.InfoContext(ctx, "Alert emitted", "alertId", a.AlertId, "category", a.Category,
		"severity", alert.SeverityName(a.Severity), "delivered", delivered)

	// The call's context ends with the answer.
	side := context.WithoutCancel(ctx)
	if send := n.fanout.Admit(side, a); send != nil {
		go send(side)
	}
	go n.push.Dispatch(side, a)
	return a, nil
}

func (n *Notify) AcknowledgeAlert(ctx context.Context, req *notifyv1.AcknowledgeAlertRequest) (*notifyv1.AcknowledgeAlertResponse, error) {
	owner, err := ownerOf(ctx)
	if err != nil {
		return nil, err
	}
	if !alertIDPattern.MatchString(req.GetAlertId()) {
		return nil, notFound()
	}
	found, err := n.store.AcknowledgeAlert(ctx, owner, req.GetAlertId())
	if err != nil {
		return nil, internal(err)
	}
	if !found {
		return nil, notFound()
	}
	return &notifyv1.AcknowledgeAlertResponse{Success: true}, nil
}

// MarkAlertRead passes the ids on unchecked: a malformed one is the database's error.
func (n *Notify) MarkAlertRead(ctx context.Context, req *notifyv1.MarkAlertReadRequest) (*notifyv1.MarkAlertReadResponse, error) {
	owner, err := ownerOf(ctx)
	if err != nil {
		return nil, err
	}
	if len(req.GetAlertIds()) > 0 {
		if err := n.store.MarkRead(ctx, owner, req.GetAlertIds()); err != nil {
			return nil, internal(err)
		}
	}
	return &notifyv1.MarkAlertReadResponse{}, nil
}

// ListAlerts ignores categories and page_token, and leaves the context out.
func (n *Notify) ListAlerts(ctx context.Context, req *notifyv1.ListAlertsRequest) (*notifyv1.ListAlertsResponse, error) {
	owner, err := ownerOf(ctx)
	if err != nil {
		return nil, err
	}
	limit := int64(req.GetLimit())
	if limit <= 0 {
		limit = defaultListLimit
	}
	limit = min(limit, maxListLimit)
	rows, unread, err := n.store.ListAlerts(ctx, owner, limit, req.GetUnreadOnly())
	if err != nil {
		return nil, internal(err)
	}
	resp := &notifyv1.ListAlertsResponse{UnreadCount: int32(unread), Alerts: make([]*notifyv1.Alert, 0, len(rows))}
	for i := range rows {
		resp.Alerts = append(resp.Alerts, alertOf(&rows[i]))
	}
	return resp, nil
}

func (n *Notify) GetAlert(ctx context.Context, req *notifyv1.GetAlertRequest) (*notifyv1.Alert, error) {
	owner, err := ownerOf(ctx)
	if err != nil {
		return nil, err
	}
	if !alertIDPattern.MatchString(req.GetAlertId()) {
		return nil, notFound()
	}
	row, err := n.store.GetAlert(ctx, owner, req.GetAlertId())
	if err != nil {
		return nil, internal(err)
	}
	if row == nil {
		return nil, notFound()
	}
	a := alertOf(row)
	if a.Context, err = contextOf(row.ContextJSON); err != nil {
		return nil, status.Error(codes.Internal, "stored context is not JSON")
	}
	return a, nil
}

func (n *Notify) RegisterPushSubscription(ctx context.Context, req *notifyv1.RegisterPushSubscriptionRequest) (*notifyv1.RegisterPushSubscriptionResponse, error) {
	owner, err := ownerOf(ctx)
	if err != nil {
		return nil, err
	}
	s := repository.Subscription{Endpoint: req.GetEndpoint(), P256dh: req.GetP256Dh(), Auth: req.GetAuth()}
	if s.Endpoint == "" || s.P256dh == "" || s.Auth == "" {
		return nil, status.Error(codes.InvalidArgument, "endpoint, p256dh and auth are required")
	}
	if _, err := webpush.CheckEndpoint(s.Endpoint); err != nil {
		return nil, status.Error(codes.InvalidArgument, "endpoint is not a push service URL")
	}
	id, err := n.store.UpsertSubscription(ctx, owner, s, req.GetUserAgent())
	if err != nil {
		slog.ErrorContext(ctx, "registerPushSubscription failed", "error", repository.Message(err))
		return nil, internal(err)
	}
	return &notifyv1.RegisterPushSubscriptionResponse{SubscriptionId: id}, nil
}

// UnregisterPushSubscription needs no owner: whoever knows an endpoint holds the subscription.
func (n *Notify) UnregisterPushSubscription(ctx context.Context, req *notifyv1.UnregisterPushSubscriptionRequest) (*notifyv1.UnregisterPushSubscriptionResponse, error) {
	deleted, err := n.store.DeleteSubscription(ctx, req.GetEndpoint())
	if err != nil {
		return nil, internal(err)
	}
	return &notifyv1.UnregisterPushSubscriptionResponse{Deleted: deleted}, nil
}
