package handler

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	tradingv1 "github.com/xstockstrat/contracts/gen/go/trading/v1"
	tradingv1connect "github.com/xstockstrat/contracts/gen/go/trading/v1/tradingv1connect"
	"github.com/xstockstrat/trading/internal/service"
)

var _ tradingv1connect.TradingServiceHandler = (*TradingHandler)(nil)

// TradingHandler implements the Connect-RPC TradingServiceHandler interface.
type TradingHandler struct {
	tradingv1connect.UnimplementedTradingServiceHandler
	svc *service.TradingService
}

func NewTradingHandler(svc *service.TradingService) *TradingHandler {
	return &TradingHandler{svc: svc}
}

func (h *TradingHandler) PlaceOrder(ctx context.Context, req *connect.Request[tradingv1.PlaceOrderRequest]) (*connect.Response[tradingv1.Order], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("symbol is required"))
	}
	// qty <= 0 is deliberately not rejected here: it means "auto-size", gated downstream by
	// TradingService.PlaceOrder (trading.risk.sizing_enabled).
	order, err := h.svc.PlaceOrder(ctx, req.Msg)
	if err != nil {
		// Preserve the service's gRPC status code (PermissionDenied on a cross-account attempt,
		// InvalidArgument/FailedPrecondition on validation/gating) instead of flattening to Internal.
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(order), nil
}

func (h *TradingHandler) CancelOrder(ctx context.Context, req *connect.Request[tradingv1.CancelOrderRequest]) (*connect.Response[tradingv1.CancelOrderResponse], error) {
	if req.Msg.OrderId == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("order_id is required"))
	}
	resp, err := h.svc.CancelOrder(ctx, req.Msg)
	if err != nil {
		// Preserve the service's gRPC status code (PermissionDenied on a cross-user cancel,
		// FailedPrecondition on an offline order) instead of flattening to Internal.
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(resp), nil
}

func (h *TradingHandler) ReplaceOrder(ctx context.Context, req *connect.Request[tradingv1.ReplaceOrderRequest]) (*connect.Response[tradingv1.Order], error) {
	if req.Msg.OrderId == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("order_id is required"))
	}
	order, err := h.svc.ReplaceOrder(ctx, req.Msg)
	if err != nil {
		// Preserve the service's gRPC status code (NotFound / FailedPrecondition) so the
		// UI can distinguish "missing order" from "not replaceable in this state".
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(order), nil
}

func (h *TradingHandler) ConfirmOrder(ctx context.Context, req *connect.Request[tradingv1.ConfirmOrderRequest]) (*connect.Response[tradingv1.Order], error) {
	if req.Msg.OrderId == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("order_id is required"))
	}
	// Ownership is enforced in the service from the trusted x-user-id header, never a
	// client-supplied request field.
	order, err := h.svc.ConfirmOrder(ctx, req.Msg)
	if err != nil {
		// Preserve the service's gRPC status code (NotFound / FailedPrecondition / InvalidArgument).
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(order), nil
}

func (h *TradingHandler) SnapshotOfflinePositions(ctx context.Context, req *connect.Request[tradingv1.SnapshotOfflinePositionsRequest]) (*connect.Response[tradingv1.SnapshotOfflinePositionsResponse], error) {
	if req.Msg.AccountId == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("account_id is required"))
	}
	// Caller identity from the trusted x-user-id header the edge injects.
	req.Msg.UserId = extractUserID(ctx) //nolint:staticcheck // SA1019: carrier for the header-derived caller (322)
	resp, err := h.svc.SnapshotOfflinePositions(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(resp), nil
}

func (h *TradingHandler) GetOrder(ctx context.Context, req *connect.Request[tradingv1.GetOrderRequest]) (*connect.Response[tradingv1.Order], error) {
	if req.Msg.OrderId == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("order_id is required"))
	}
	order, err := h.svc.GetOrder(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(order), nil
}

func (h *TradingHandler) ListOrders(ctx context.Context, req *connect.Request[tradingv1.ListOrdersRequest]) (*connect.Response[tradingv1.ListOrdersResponse], error) {
	resp, err := h.svc.ListOrders(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(resp), nil
}

func (h *TradingHandler) StreamOrderUpdates(ctx context.Context, req *connect.Request[tradingv1.StreamOrderUpdatesRequest], stream *connect.ServerStream[tradingv1.Order]) error {
	owner, err := h.svc.ResolveOrderOwner(ctx)
	if err != nil {
		return connect.NewError(connectCodeFromErr(err), err)
	}
	subID := fmt.Sprintf("trading-%s-%p", owner, stream)
	ch := h.svc.SubscribeOrderUpdates(subID, owner)
	defer h.svc.UnsubscribeOrderUpdates(subID)

	for {
		select {
		case order, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(order); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// GRPCHandler returns a gRPC-compatible adapter around this handler.
func (h *TradingHandler) GRPCHandler() *grpcTradingAdapter {
	return &grpcTradingAdapter{h: h}
}

// grpcTradingAdapter wraps the Connect handler to implement tradingv1.TradingServiceServer.
type grpcTradingAdapter struct {
	tradingv1.UnimplementedTradingServiceServer
	h *TradingHandler
}

func (a *grpcTradingAdapter) PlaceOrder(ctx context.Context, req *tradingv1.PlaceOrderRequest) (*tradingv1.Order, error) {
	resp, err := a.h.PlaceOrder(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) CancelOrder(ctx context.Context, req *tradingv1.CancelOrderRequest) (*tradingv1.CancelOrderResponse, error) {
	resp, err := a.h.CancelOrder(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) ReplaceOrder(ctx context.Context, req *tradingv1.ReplaceOrderRequest) (*tradingv1.Order, error) {
	resp, err := a.h.ReplaceOrder(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) ConfirmOrder(ctx context.Context, req *tradingv1.ConfirmOrderRequest) (*tradingv1.Order, error) {
	resp, err := a.h.ConfirmOrder(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) SnapshotOfflinePositions(ctx context.Context, req *tradingv1.SnapshotOfflinePositionsRequest) (*tradingv1.SnapshotOfflinePositionsResponse, error) {
	resp, err := a.h.SnapshotOfflinePositions(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) GetOrder(ctx context.Context, req *tradingv1.GetOrderRequest) (*tradingv1.Order, error) {
	resp, err := a.h.GetOrder(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) ListOrders(ctx context.Context, req *tradingv1.ListOrdersRequest) (*tradingv1.ListOrdersResponse, error) {
	resp, err := a.h.ListOrders(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) StreamOrderUpdates(req *tradingv1.StreamOrderUpdatesRequest, grpcStream tradingv1.TradingService_StreamOrderUpdatesServer) error {
	owner, err := a.h.svc.ResolveOrderOwner(grpcStream.Context())
	if err != nil {
		return err
	}
	subID := fmt.Sprintf("trading-%s-%p", owner, grpcStream)
	ch := a.h.svc.SubscribeOrderUpdates(subID, owner)
	defer a.h.svc.UnsubscribeOrderUpdates(subID)
	for {
		select {
		case order, ok := <-ch:
			if !ok {
				return nil
			}
			if err := grpcStream.Send(order); err != nil {
				return err
			}
		case <-grpcStream.Context().Done():
			return grpcStream.Context().Err()
		}
	}
}

func toGRPCError(err error) error {
	var connectErr *connect.Error
	if errors.As(err, &connectErr) {
		switch connectErr.Code() {
		case connect.CodeInvalidArgument:
			return status.Error(codes.InvalidArgument, connectErr.Message())
		case connect.CodeNotFound:
			return status.Error(codes.NotFound, connectErr.Message())
		case connect.CodeFailedPrecondition:
			return status.Error(codes.FailedPrecondition, connectErr.Message())
		case connect.CodePermissionDenied:
			return status.Error(codes.PermissionDenied, connectErr.Message())
		case connect.CodeUnavailable:
			return status.Error(codes.Unavailable, connectErr.Message())
		}
	}
	return status.Error(codes.Internal, err.Error())
}

// connectCodeFromErr maps a gRPC status error (as returned by the service layer) to the
// equivalent Connect error code, defaulting to Internal for unrecognized errors.
func connectCodeFromErr(err error) connect.Code {
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.NotFound:
			return connect.CodeNotFound
		case codes.FailedPrecondition:
			return connect.CodeFailedPrecondition
		case codes.InvalidArgument:
			return connect.CodeInvalidArgument
		case codes.PermissionDenied:
			return connect.CodePermissionDenied
		case codes.Unavailable:
			return connect.CodeUnavailable
		}
	}
	return connect.CodeInternal
}

func extractUserID(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	vals := md.Get("x-user-id")
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}

func (h *TradingHandler) RegisterBrokerAccount(
	ctx context.Context,
	req *connect.Request[tradingv1.RegisterBrokerAccountRequest],
) (*connect.Response[tradingv1.RegisterBrokerAccountResponse], error) {
	userID := extractUserID(ctx)
	account, err := h.svc.RegisterBrokerAccount(ctx, req.Msg, userID)
	if err != nil {
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(&tradingv1.RegisterBrokerAccountResponse{Account: account}), nil
}

func (h *TradingHandler) ListBrokerAccounts(
	ctx context.Context,
	req *connect.Request[tradingv1.ListBrokerAccountsRequest],
) (*connect.Response[tradingv1.ListBrokerAccountsResponse], error) {
	userID := extractUserID(ctx)
	accounts, err := h.svc.ListBrokerAccountsSvc(ctx, userID)
	if err != nil {
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(&tradingv1.ListBrokerAccountsResponse{Accounts: accounts}), nil
}

func (h *TradingHandler) DeregisterBrokerAccount(
	ctx context.Context,
	req *connect.Request[tradingv1.DeregisterBrokerAccountRequest],
) (*connect.Response[tradingv1.DeregisterBrokerAccountResponse], error) {
	userID := extractUserID(ctx)
	if err := h.svc.DeregisterBrokerAccountSvc(ctx, req.Msg.AccountId, userID); err != nil {
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(&tradingv1.DeregisterBrokerAccountResponse{}), nil
}

func (h *TradingHandler) UpdateBrokerAccountCredentials(
	ctx context.Context,
	req *connect.Request[tradingv1.UpdateBrokerAccountCredentialsRequest],
) (*connect.Response[tradingv1.UpdateBrokerAccountCredentialsResponse], error) {
	if req.Msg.AccountId == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("account_id is required"))
	}
	userID := extractUserID(ctx)
	account, err := h.svc.UpdateBrokerAccountCredentials(ctx, req.Msg.AccountId, userID, req.Msg.CredentialsJson)
	if err != nil {
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(&tradingv1.UpdateBrokerAccountCredentialsResponse{Account: account}), nil
}

func (h *TradingHandler) GetTradingEnvironment(
	ctx context.Context,
	_ *connect.Request[tradingv1.GetTradingEnvironmentRequest],
) (*connect.Response[tradingv1.GetTradingEnvironmentResponse], error) {
	return connect.NewResponse(h.svc.GetTradingEnvironment(ctx)), nil
}

func (h *TradingHandler) ResumeAccount(
	ctx context.Context,
	req *connect.Request[tradingv1.ResumeAccountRequest],
) (*connect.Response[tradingv1.ResumeAccountResponse], error) {
	callerUserID := extractUserID(ctx)
	account, err := h.svc.ResumeAccountSvc(ctx, req.Msg.AccountId, req.Msg.Reason, callerUserID)
	if err != nil {
		return nil, connect.NewError(connectCodeFromErr(err), err)
	}
	return connect.NewResponse(&tradingv1.ResumeAccountResponse{Account: account}), nil
}

func (a *grpcTradingAdapter) RegisterBrokerAccount(ctx context.Context, req *tradingv1.RegisterBrokerAccountRequest) (*tradingv1.RegisterBrokerAccountResponse, error) {
	resp, err := a.h.RegisterBrokerAccount(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) ListBrokerAccounts(ctx context.Context, req *tradingv1.ListBrokerAccountsRequest) (*tradingv1.ListBrokerAccountsResponse, error) {
	resp, err := a.h.ListBrokerAccounts(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) DeregisterBrokerAccount(ctx context.Context, req *tradingv1.DeregisterBrokerAccountRequest) (*tradingv1.DeregisterBrokerAccountResponse, error) {
	resp, err := a.h.DeregisterBrokerAccount(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) UpdateBrokerAccountCredentials(ctx context.Context, req *tradingv1.UpdateBrokerAccountCredentialsRequest) (*tradingv1.UpdateBrokerAccountCredentialsResponse, error) {
	resp, err := a.h.UpdateBrokerAccountCredentials(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) GetTradingEnvironment(ctx context.Context, req *tradingv1.GetTradingEnvironmentRequest) (*tradingv1.GetTradingEnvironmentResponse, error) {
	resp, err := a.h.GetTradingEnvironment(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcTradingAdapter) ResumeAccount(ctx context.Context, req *tradingv1.ResumeAccountRequest) (*tradingv1.ResumeAccountResponse, error) {
	resp, err := a.h.ResumeAccount(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}
