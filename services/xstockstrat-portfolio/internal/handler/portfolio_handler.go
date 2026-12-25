package handler

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	portfoliov1 "github.com/xstockstrat/contracts/gen/go/portfolio/v1"
	portfoliov1connect "github.com/xstockstrat/contracts/gen/go/portfolio/v1/portfoliov1connect"
	"github.com/xstockstrat/portfolio/internal/middleware"
	"github.com/xstockstrat/portfolio/internal/repository"
	"github.com/xstockstrat/portfolio/internal/service"
)

// callerUserID returns the caller identity from the trusted x-user-id header (set by the unary
// propagation interceptor), not the deprecated request-body user_id.
func callerUserID(ctx context.Context) string {
	return middleware.FromContext(ctx).UserID
}

// streamUserID reads x-user-id from incoming metadata directly: server-streaming RPCs bypass the
// unary interceptor (none is registered for streams), so middleware.FromContext is empty for them.
func streamUserID(ctx context.Context) string {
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

var _ portfoliov1connect.PortfolioServiceHandler = (*PortfolioHandler)(nil)

type snapshotHub interface {
	Subscribe(id, userID string) chan *portfoliov1.PortfolioSnapshot
	Unsubscribe(id string)
}

var _ snapshotHub = (*service.PortfolioService)(nil)

// PortfolioHandler implements the Connect-RPC PortfolioServiceHandler interface.
type PortfolioHandler struct {
	portfoliov1connect.UnimplementedPortfolioServiceHandler
	svc *service.PortfolioService
	hub snapshotHub
}

// NewPortfolioHandler constructs the handler.
func NewPortfolioHandler(svc *service.PortfolioService) *PortfolioHandler {
	return &PortfolioHandler{svc: svc, hub: svc}
}

// streamSnapshots never checks userID: both callers must reject an empty caller before calling it.
func streamSnapshots(ctx context.Context, hub snapshotHub, userID, subID string, mode commonv1.TradingMode, send func(*portfoliov1.PortfolioSnapshot) error) error {
	ch := hub.Subscribe(subID, userID)
	defer hub.Unsubscribe(subID)
	for {
		select {
		case snap, ok := <-ch:
			if !ok {
				return nil
			}
			if mode != 0 && snap.TradingMode != mode {
				continue
			}
			if err := send(snap); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// GetPortfolio returns the full portfolio with positions and live prices.
func (h *PortfolioHandler) GetPortfolio(ctx context.Context, req *connect.Request[portfoliov1.GetPortfolioRequest]) (*connect.Response[portfoliov1.Portfolio], error) {
	if callerUserID(ctx) == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("user_id required"))
	}
	p, err := h.svc.GetPortfolio(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(classifyGetPortfolioError(err), err)
	}
	return connect.NewResponse(p), nil
}

// GetPosition returns a single position with live price.
func (h *PortfolioHandler) GetPosition(ctx context.Context, req *connect.Request[portfoliov1.GetPositionRequest]) (*connect.Response[portfoliov1.Position], error) {
	if callerUserID(ctx) == "" || req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("user_id and symbol required"))
	}
	p, err := h.svc.GetPosition(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(classifyGetPositionError(err), err)
	}
	return connect.NewResponse(p), nil
}

// ListPositions returns paginated positions for a user.
func (h *PortfolioHandler) ListPositions(ctx context.Context, req *connect.Request[portfoliov1.ListPositionsRequest]) (*connect.Response[portfoliov1.ListPositionsResponse], error) {
	if callerUserID(ctx) == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("user_id required"))
	}
	resp, err := h.svc.ListPositions(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(classifyListPositionsError(err), err)
	}
	return connect.NewResponse(resp), nil
}

// GetPnL returns P&L summary for a user over a time range.
func (h *PortfolioHandler) GetPnL(ctx context.Context, req *connect.Request[portfoliov1.GetPnLRequest]) (*connect.Response[portfoliov1.PnLResponse], error) {
	if callerUserID(ctx) == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("user_id required"))
	}
	resp, err := h.svc.GetPnL(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(classifyGetPnLError(ctx, err), err)
	}
	return connect.NewResponse(resp), nil
}

// GetSnapshot retrieves a historical portfolio snapshot.
func (h *PortfolioHandler) GetSnapshot(ctx context.Context, req *connect.Request[portfoliov1.GetSnapshotRequest]) (*connect.Response[portfoliov1.PortfolioSnapshot], error) {
	if req.Msg.PortfolioId == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("portfolio_id required"))
	}
	snap, err := h.svc.GetSnapshot(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeNotFound, err)
	}
	return connect.NewResponse(snap), nil
}

// StreamPortfolioUpdates pushes portfolio snapshots as they occur.
func (h *PortfolioHandler) StreamPortfolioUpdates(ctx context.Context, req *connect.Request[portfoliov1.StreamPortfolioUpdatesRequest], stream *connect.ServerStream[portfoliov1.PortfolioSnapshot]) error {
	userID := streamUserID(ctx)
	if userID == "" {
		return connect.NewError(connect.CodeInvalidArgument, errorf("user_id required"))
	}
	subID := fmt.Sprintf("portfolio-%s-%p", userID, stream)
	return streamSnapshots(ctx, h.hub, userID, subID, req.Msg.TradingMode, stream.Send)
}

// ListPortfolios returns portfolios grouped by broker account.
func (h *PortfolioHandler) ListPortfolios(ctx context.Context, req *connect.Request[portfoliov1.ListPortfoliosRequest]) (*connect.Response[portfoliov1.ListPortfoliosResponse], error) {
	resp, err := h.svc.ListPortfolios(ctx, req.Msg)
	if err != nil {
		return nil, toGRPCError(err)
	}
	return connect.NewResponse(resp), nil
}

// ─── Watchlists (feature 058) ────────────────────────────────────────────────
// The service returns *connect.Error with the right code; handlers pass them through unchanged.

func (h *PortfolioHandler) CreateWatchlist(ctx context.Context, req *connect.Request[portfoliov1.CreateWatchlistRequest]) (*connect.Response[portfoliov1.CreateWatchlistResponse], error) {
	resp, err := h.svc.CreateWatchlist(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) GetWatchlist(ctx context.Context, req *connect.Request[portfoliov1.GetWatchlistRequest]) (*connect.Response[portfoliov1.GetWatchlistResponse], error) {
	resp, err := h.svc.GetWatchlist(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) ListWatchlists(ctx context.Context, req *connect.Request[portfoliov1.ListWatchlistsRequest]) (*connect.Response[portfoliov1.ListWatchlistsResponse], error) {
	resp, err := h.svc.ListWatchlists(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) ListAllWatchlistSymbols(ctx context.Context, req *connect.Request[portfoliov1.ListAllWatchlistSymbolsRequest]) (*connect.Response[portfoliov1.ListAllWatchlistSymbolsResponse], error) {
	resp, err := h.svc.ListAllWatchlistSymbols(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) UpdateWatchlist(ctx context.Context, req *connect.Request[portfoliov1.UpdateWatchlistRequest]) (*connect.Response[portfoliov1.UpdateWatchlistResponse], error) {
	resp, err := h.svc.UpdateWatchlist(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) DeleteWatchlist(ctx context.Context, req *connect.Request[portfoliov1.DeleteWatchlistRequest]) (*connect.Response[portfoliov1.DeleteWatchlistResponse], error) {
	resp, err := h.svc.DeleteWatchlist(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) EnsureSignalWatchlist(ctx context.Context, req *connect.Request[portfoliov1.EnsureSignalWatchlistRequest]) (*connect.Response[portfoliov1.EnsureSignalWatchlistResponse], error) {
	resp, err := h.svc.EnsureSignalWatchlist(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) AddWatchlistSymbols(ctx context.Context, req *connect.Request[portfoliov1.AddWatchlistSymbolsRequest]) (*connect.Response[portfoliov1.AddWatchlistSymbolsResponse], error) {
	resp, err := h.svc.AddWatchlistSymbols(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) RemoveWatchlistSymbols(ctx context.Context, req *connect.Request[portfoliov1.RemoveWatchlistSymbolsRequest]) (*connect.Response[portfoliov1.RemoveWatchlistSymbolsResponse], error) {
	resp, err := h.svc.RemoveWatchlistSymbols(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) UpdateWatchlistBinding(ctx context.Context, req *connect.Request[portfoliov1.UpdateWatchlistBindingRequest]) (*connect.Response[portfoliov1.UpdateWatchlistBindingResponse], error) {
	resp, err := h.svc.UpdateWatchlistBinding(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

func (h *PortfolioHandler) UpdateWatchlistBindings(ctx context.Context, req *connect.Request[portfoliov1.UpdateWatchlistBindingsRequest]) (*connect.Response[portfoliov1.UpdateWatchlistBindingsResponse], error) {
	resp, err := h.svc.UpdateWatchlistBindings(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// GRPCHandler returns a gRPC-compatible adapter around this handler.
func (h *PortfolioHandler) GRPCHandler() *grpcPortfolioAdapter {
	return &grpcPortfolioAdapter{h: h}
}

// grpcPortfolioAdapter wraps the Connect handler to implement portfoliov1.PortfolioServiceServer.
type grpcPortfolioAdapter struct {
	portfoliov1.UnimplementedPortfolioServiceServer
	h *PortfolioHandler
}

func (a *grpcPortfolioAdapter) GetPortfolio(ctx context.Context, req *portfoliov1.GetPortfolioRequest) (*portfoliov1.Portfolio, error) {
	resp, err := a.h.GetPortfolio(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) GetPosition(ctx context.Context, req *portfoliov1.GetPositionRequest) (*portfoliov1.Position, error) {
	resp, err := a.h.GetPosition(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) ListPositions(ctx context.Context, req *portfoliov1.ListPositionsRequest) (*portfoliov1.ListPositionsResponse, error) {
	resp, err := a.h.ListPositions(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) GetPnL(ctx context.Context, req *portfoliov1.GetPnLRequest) (*portfoliov1.PnLResponse, error) {
	resp, err := a.h.GetPnL(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) GetSnapshot(ctx context.Context, req *portfoliov1.GetSnapshotRequest) (*portfoliov1.PortfolioSnapshot, error) {
	resp, err := a.h.GetSnapshot(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) StreamPortfolioUpdates(req *portfoliov1.StreamPortfolioUpdatesRequest, grpcStream portfoliov1.PortfolioService_StreamPortfolioUpdatesServer) error {
	ctx := grpcStream.Context()
	userID := streamUserID(ctx)
	if userID == "" {
		return status.Error(codes.InvalidArgument, "user_id required")
	}
	subID := fmt.Sprintf("portfolio-%s-%p", userID, grpcStream)
	return streamSnapshots(ctx, a.h.hub, userID, subID, req.TradingMode, grpcStream.Send)
}

func (a *grpcPortfolioAdapter) ListPortfolios(ctx context.Context, req *portfoliov1.ListPortfoliosRequest) (*portfoliov1.ListPortfoliosResponse, error) {
	resp, err := a.h.ListPortfolios(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) CreateWatchlist(ctx context.Context, req *portfoliov1.CreateWatchlistRequest) (*portfoliov1.CreateWatchlistResponse, error) {
	resp, err := a.h.CreateWatchlist(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) GetWatchlist(ctx context.Context, req *portfoliov1.GetWatchlistRequest) (*portfoliov1.GetWatchlistResponse, error) {
	resp, err := a.h.GetWatchlist(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) ListWatchlists(ctx context.Context, req *portfoliov1.ListWatchlistsRequest) (*portfoliov1.ListWatchlistsResponse, error) {
	resp, err := a.h.ListWatchlists(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) ListAllWatchlistSymbols(ctx context.Context, req *portfoliov1.ListAllWatchlistSymbolsRequest) (*portfoliov1.ListAllWatchlistSymbolsResponse, error) {
	resp, err := a.h.ListAllWatchlistSymbols(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) UpdateWatchlist(ctx context.Context, req *portfoliov1.UpdateWatchlistRequest) (*portfoliov1.UpdateWatchlistResponse, error) {
	resp, err := a.h.UpdateWatchlist(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) DeleteWatchlist(ctx context.Context, req *portfoliov1.DeleteWatchlistRequest) (*portfoliov1.DeleteWatchlistResponse, error) {
	resp, err := a.h.DeleteWatchlist(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) EnsureSignalWatchlist(ctx context.Context, req *portfoliov1.EnsureSignalWatchlistRequest) (*portfoliov1.EnsureSignalWatchlistResponse, error) {
	resp, err := a.h.EnsureSignalWatchlist(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) AddWatchlistSymbols(ctx context.Context, req *portfoliov1.AddWatchlistSymbolsRequest) (*portfoliov1.AddWatchlistSymbolsResponse, error) {
	resp, err := a.h.AddWatchlistSymbols(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) RemoveWatchlistSymbols(ctx context.Context, req *portfoliov1.RemoveWatchlistSymbolsRequest) (*portfoliov1.RemoveWatchlistSymbolsResponse, error) {
	resp, err := a.h.RemoveWatchlistSymbols(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) UpdateWatchlistBinding(ctx context.Context, req *portfoliov1.UpdateWatchlistBindingRequest) (*portfoliov1.UpdateWatchlistBindingResponse, error) {
	resp, err := a.h.UpdateWatchlistBinding(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func (a *grpcPortfolioAdapter) UpdateWatchlistBindings(ctx context.Context, req *portfoliov1.UpdateWatchlistBindingsRequest) (*portfoliov1.UpdateWatchlistBindingsResponse, error) {
	resp, err := a.h.UpdateWatchlistBindings(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(err)
	}
	return resp.Msg, nil
}

func errorf(msg string) error {
	return fmt.Errorf("%s", msg)
}

// classifyGetPositionError maps GetPosition errors: NotFound only for repository.ErrPositionNotFound,
// else Internal — trading's REDUCE_ONLY fail-closed depends on telling "no position" from "backend down".
func classifyGetPositionError(err error) connect.Code {
	if errors.Is(err, repository.ErrPositionNotFound) {
		return connect.CodeNotFound
	}
	return connect.CodeInternal
}

// classifyListPositionsError maps ListPositions errors: InvalidArgument for a malformed page token, else Internal.
func classifyListPositionsError(err error) connect.Code {
	if errors.Is(err, repository.ErrInvalidPageToken) {
		return connect.CodeInvalidArgument
	}
	return connect.CodeInternal
}

// isModeScopeError reports the two mode refusals of a portfolio read, which are the caller's to fix.
func isModeScopeError(err error) bool {
	return errors.Is(err, service.ErrTradingModeRequired) || errors.Is(err, service.ErrModeContradictsAccount)
}

// classifyGetPortfolioError maps GetPortfolio errors: InvalidArgument for a mode refusal, else Internal.
func classifyGetPortfolioError(err error) connect.Code {
	if isModeScopeError(err) {
		return connect.CodeInvalidArgument
	}
	return connect.CodeInternal
}

// classifyGetPnLError maps GetPnL errors; the caller's ctx wins so its own deadline or cancel is not
// misreported as a dependency gap. Then InvalidArgument for a mode refusal, Unavailable for
// ErrQuotesUnavailable/ErrLedgerUnavailable (retryable), FailedPrecondition for ErrFillUnattributable, else Internal.
func classifyGetPnLError(ctx context.Context, err error) connect.Code {
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return connect.CodeDeadlineExceeded
	case context.Canceled:
		return connect.CodeCanceled
	}
	switch {
	case isModeScopeError(err):
		return connect.CodeInvalidArgument
	case errors.Is(err, service.ErrQuotesUnavailable), errors.Is(err, service.ErrLedgerUnavailable):
		return connect.CodeUnavailable
	case errors.Is(err, service.ErrFillUnattributable):
		return connect.CodeFailedPrecondition
	}
	return connect.CodeInternal
}

func toGRPCError(err error) error {
	var connectErr *connect.Error
	if errors.As(err, &connectErr) && connectErr.Code() != connect.CodeInternal && connectErr.Code() != connect.CodeUnknown {
		return status.Error(codes.Code(connectErr.Code()), connectErr.Message())
	}
	return status.Error(codes.Internal, err.Error())
}
