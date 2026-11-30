package handler

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	marketdatav1connect "github.com/xstockstrat/contracts/gen/go/marketdata/v1/marketdatav1connect"
	"github.com/xstockstrat/marketdata/internal/service"
)

var _ marketdatav1connect.MarketDataServiceHandler = (*MarketDataHandler)(nil)

// MarketDataHandler keeps the Connect handler signatures but is served only over native gRPC,
// through the GRPCHandler adapter (the HTTP Connect server was removed).
type MarketDataHandler struct {
	marketdatav1connect.UnimplementedMarketDataServiceHandler
	svc *service.MarketDataService
}

// NewMarketDataHandler constructs the handler.
func NewMarketDataHandler(svc *service.MarketDataService) *MarketDataHandler {
	return &MarketDataHandler{svc: svc}
}

// StreamBars starts the Alpaca bar feed and streams bars to the Connect client.
func (h *MarketDataHandler) StreamBars(ctx context.Context, req *connect.Request[marketdatav1.StreamBarsRequest], stream *connect.ServerStream[marketdatav1.Bar]) error {
	if len(req.Msg.Symbols) == 0 {
		return connect.NewError(connect.CodeInvalidArgument, errorf("symbols required"))
	}
	subID := keyFor(stream)
	ch := h.svc.SubscribeBars(subID)
	defer h.svc.UnsubscribeBars(subID)

	go h.svc.StartBarStream(ctx, req.Msg.Symbols, req.Msg.Timeframe) //nolint:staticcheck // SA1019: string timeframe read during one-release deprecation window (053)

	for {
		select {
		case bar, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(bar); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// StreamQuotes starts the Alpaca quote feed and streams quotes.
func (h *MarketDataHandler) StreamQuotes(ctx context.Context, req *connect.Request[marketdatav1.StreamQuotesRequest], stream *connect.ServerStream[marketdatav1.Quote]) error {
	if len(req.Msg.Symbols) == 0 {
		return connect.NewError(connect.CodeInvalidArgument, errorf("symbols required"))
	}
	subID := keyFor(stream)
	ch := h.svc.SubscribeQuotes(subID)
	defer h.svc.UnsubscribeQuotes(subID)

	go h.svc.StartQuoteStream(ctx, req.Msg.Symbols)

	for {
		select {
		case q, ok := <-ch:
			if !ok {
				return nil
			}
			if err := stream.Send(q); err != nil {
				return err
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// GetBars returns historical OHLCV bars.
func (h *MarketDataHandler) GetBars(ctx context.Context, req *connect.Request[marketdatav1.GetBarsRequest]) (*connect.Response[marketdatav1.GetBarsResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbol required"))
	}
	resp, err := h.svc.GetBars(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(resp), nil
}

// GetLatestQuote returns the most recent NBBO quote.
func (h *MarketDataHandler) GetLatestQuote(ctx context.Context, req *connect.Request[marketdatav1.GetLatestQuoteRequest]) (*connect.Response[marketdatav1.Quote], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbol required"))
	}
	q, err := h.svc.GetLatestQuote(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(q), nil
}

// GetLatestPrice returns the latest trade price + prior-session daily close.
func (h *MarketDataHandler) GetLatestPrice(ctx context.Context, req *connect.Request[marketdatav1.GetLatestPriceRequest]) (*connect.Response[marketdatav1.LatestPrice], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbol required"))
	}
	lp, err := h.svc.GetLatestPrice(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(lp), nil
}

// returnBarsMaxRange caps a return_bars backfill (D-64): the response carries every written bar.
const returnBarsMaxRange = 7 * 24 * time.Hour

// BackfillBars triggers a historical backfill from Alpaca.
func (h *MarketDataHandler) BackfillBars(ctx context.Context, req *connect.Request[marketdatav1.BackfillBarsRequest]) (*connect.Response[marketdatav1.BackfillBarsResponse], error) {
	if len(req.Msg.Symbols) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbols required"))
	}
	if req.Msg.GetReturnBars() {
		r := req.Msg.GetRange()
		if r.GetStart() == nil || r.GetEnd() == nil || r.GetEnd().AsTime().Sub(r.GetStart().AsTime()) > returnBarsMaxRange {
			return nil, connect.NewError(connect.CodeInvalidArgument, errorf("return_bars needs an explicit range of at most 7 days"))
		}
	}
	resp, err := h.svc.BackfillBars(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(resp), nil
}

// GetLastClosedSession reports the last closed NYSE regular session (feature 368).
func (h *MarketDataHandler) GetLastClosedSession(ctx context.Context, req *connect.Request[marketdatav1.GetLastClosedSessionRequest]) (*connect.Response[marketdatav1.GetLastClosedSessionResponse], error) {
	resp, err := h.svc.GetLastClosedSession(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// GetHistoricalFundamentals serves point-in-time historical fundamentals (feature 198). The
// service returns typed connect errors (e.g. InvalidArgument), so pass them through unwrapped.
func (h *MarketDataHandler) GetHistoricalFundamentals(ctx context.Context, req *connect.Request[marketdatav1.GetHistoricalFundamentalsRequest]) (*connect.Response[marketdatav1.GetHistoricalFundamentalsResponse], error) {
	resp, err := h.svc.GetHistoricalFundamentals(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// BackfillFundamentals triggers a point-in-time fundamentals backfill (feature 198).
func (h *MarketDataHandler) BackfillFundamentals(ctx context.Context, req *connect.Request[marketdatav1.BackfillFundamentalsRequest]) (*connect.Response[marketdatav1.BackfillFundamentalsResponse], error) {
	resp, err := h.svc.BackfillFundamentals(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// GetCurrentSector serves sector classification from the local SCD store only (feature 217).
func (h *MarketDataHandler) GetCurrentSector(ctx context.Context, req *connect.Request[marketdatav1.GetCurrentSectorRequest]) (*connect.Response[marketdatav1.GetCurrentSectorResponse], error) {
	resp, err := h.svc.GetCurrentSector(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// GetEtfFlags serves cached FMP isEtf labels only; misses are unset (feature 215).
func (h *MarketDataHandler) GetEtfFlags(ctx context.Context, req *connect.Request[marketdatav1.GetEtfFlagsRequest]) (*connect.Response[marketdatav1.GetEtfFlagsResponse], error) {
	resp, err := h.svc.GetEtfFlags(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// GetSymbolServability classifies symbols against the in-memory asset set (feature 282).
func (h *MarketDataHandler) GetSymbolServability(ctx context.Context, req *connect.Request[marketdatav1.GetSymbolServabilityRequest]) (*connect.Response[marketdatav1.GetSymbolServabilityResponse], error) {
	resp, err := h.svc.GetSymbolServability(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// SyncWatchlistDelistings is internal: xstockstrat-portfolio only (feature 352).
func (h *MarketDataHandler) SyncWatchlistDelistings(ctx context.Context, req *connect.Request[marketdatav1.SyncWatchlistDelistingsRequest]) (*connect.Response[marketdatav1.SyncWatchlistDelistingsResponse], error) {
	resp, err := h.svc.SyncWatchlistDelistings(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// AckDelistingAlerts is internal: xstockstrat-portfolio only (feature 352).
func (h *MarketDataHandler) AckDelistingAlerts(ctx context.Context, req *connect.Request[marketdatav1.AckDelistingAlertsRequest]) (*connect.Response[marketdatav1.AckDelistingAlertsResponse], error) {
	resp, err := h.svc.AckDelistingAlerts(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// GetSectorAsOf serves sector classification from the local SCD store only (feature 217).
func (h *MarketDataHandler) GetSectorAsOf(ctx context.Context, req *connect.Request[marketdatav1.GetSectorAsOfRequest]) (*connect.Response[marketdatav1.GetSectorAsOfResponse], error) {
	resp, err := h.svc.GetSectorAsOf(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// GetSectorHistory serves sector classification from the local SCD store only (feature 217).
func (h *MarketDataHandler) GetSectorHistory(ctx context.Context, req *connect.Request[marketdatav1.GetSectorHistoryRequest]) (*connect.Response[marketdatav1.GetSectorHistoryResponse], error) {
	resp, err := h.svc.GetSectorHistory(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(resp), nil
}

// GetDataCoverage reports stored OHLCV coverage for a symbol+timeframe.
func (h *MarketDataHandler) GetDataCoverage(ctx context.Context, req *connect.Request[marketdatav1.GetDataCoverageRequest]) (*connect.Response[marketdatav1.GetDataCoverageResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbol required"))
	}
	resp, err := h.svc.GetDataCoverage(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(resp), nil
}

// DeleteBackfilledData performs a scoped, admin-only delete of backfilled OHLCV bars (FR-5).
func (h *MarketDataHandler) DeleteBackfilledData(ctx context.Context, req *connect.Request[marketdatav1.DeleteBackfilledDataRequest]) (*connect.Response[marketdatav1.DeleteBackfilledDataResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbol required; refusing unbounded delete"))
	}
	resp, err := h.svc.DeleteBackfilledData(ctx, req.Msg)
	if err != nil {
		// Forward connect-coded errors (InvalidArgument/PermissionDenied) from the service; wrap the rest.
		var cErr *connect.Error
		if errors.As(err, &cErr) {
			return nil, err
		}
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(resp), nil
}

// ListAssets returns all tradable assets from Alpaca.
func (h *MarketDataHandler) ListAssets(ctx context.Context, req *connect.Request[marketdatav1.ListAssetsRequest]) (*connect.Response[marketdatav1.ListAssetsResponse], error) {
	resp, err := h.svc.ListAssets(ctx, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	return connect.NewResponse(resp), nil
}

// GetFundamentals returns cached/fetched fundamental metrics for a symbol. Connect-coded
// errors from the service are forwarded as-is; only un-coded errors are wrapped as Internal.
func (h *MarketDataHandler) GetFundamentals(ctx context.Context, req *connect.Request[marketdatav1.GetFundamentalsRequest]) (*connect.Response[marketdatav1.GetFundamentalsResponse], error) {
	if req.Msg.Symbol == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbol required"))
	}
	f, err := h.svc.GetFundamentals(ctx, req.Msg.Symbol)
	if err != nil {
		return nil, forwardConnectErr(err)
	}
	return connect.NewResponse(&marketdatav1.GetFundamentalsResponse{Fundamentals: f}), nil
}

// GetFundamentalsMulti returns batched fundamentals for a watchlist scan.
func (h *MarketDataHandler) GetFundamentalsMulti(ctx context.Context, req *connect.Request[marketdatav1.GetFundamentalsMultiRequest]) (*connect.Response[marketdatav1.GetFundamentalsMultiResponse], error) {
	if len(req.Msg.Symbols) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbols required"))
	}
	list, err := h.svc.GetFundamentalsMulti(ctx, req.Msg.Symbols)
	if err != nil {
		return nil, forwardConnectErr(err)
	}
	return connect.NewResponse(&marketdatav1.GetFundamentalsMultiResponse{Fundamentals: list}), nil
}

func (h *MarketDataHandler) GetLatestQuotes(ctx context.Context, req *connect.Request[marketdatav1.GetLatestQuotesRequest]) (*connect.Response[marketdatav1.GetLatestQuotesResponse], error) {
	if len(req.Msg.Symbols) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbols required"))
	}
	list, err := h.svc.GetLatestQuotes(ctx, req.Msg.Symbols)
	if err != nil {
		return nil, forwardConnectErr(err)
	}
	return connect.NewResponse(&marketdatav1.GetLatestQuotesResponse{Quotes: list}), nil
}

// BatchGetBars returns batched historical bars for multiple symbols (feature 183).
func (h *MarketDataHandler) BatchGetBars(ctx context.Context, req *connect.Request[marketdatav1.BatchGetBarsRequest]) (*connect.Response[marketdatav1.BatchGetBarsResponse], error) {
	if len(req.Msg.Symbols) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbols required"))
	}
	resp, err := h.svc.BatchGetBars(ctx, req.Msg)
	if err != nil {
		return nil, forwardConnectErr(err)
	}
	return connect.NewResponse(resp), nil
}

// BatchGetLatestPrice returns batched latest price + prev close for multiple symbols (feature 183).
func (h *MarketDataHandler) BatchGetLatestPrice(ctx context.Context, req *connect.Request[marketdatav1.BatchGetLatestPriceRequest]) (*connect.Response[marketdatav1.BatchGetLatestPriceResponse], error) {
	if len(req.Msg.Symbols) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errorf("symbols required"))
	}
	resp, err := h.svc.BatchGetLatestPrice(ctx, req.Msg)
	if err != nil {
		return nil, forwardConnectErr(err)
	}
	return connect.NewResponse(resp), nil
}

// forwardConnectErr returns connect-coded errors unchanged and wraps the rest as Internal.
func forwardConnectErr(err error) error {
	var cErr *connect.Error
	if errors.As(err, &cErr) {
		return err
	}
	return connect.NewError(connect.CodeInternal, err)
}

// GRPCHandler returns a gRPC-compatible adapter around this handler.
func (h *MarketDataHandler) GRPCHandler() *grpcMarketDataAdapter {
	return &grpcMarketDataAdapter{h: h}
}

// grpcMarketDataAdapter wraps the Connect handler to implement marketdatav1.MarketDataServiceServer.
type grpcMarketDataAdapter struct {
	marketdatav1.UnimplementedMarketDataServiceServer
	h *MarketDataHandler
}

func (a *grpcMarketDataAdapter) GetBars(ctx context.Context, req *marketdatav1.GetBarsRequest) (*marketdatav1.GetBarsResponse, error) {
	resp, err := a.h.GetBars(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetLatestQuote(ctx context.Context, req *marketdatav1.GetLatestQuoteRequest) (*marketdatav1.Quote, error) {
	resp, err := a.h.GetLatestQuote(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetLatestPrice(ctx context.Context, req *marketdatav1.GetLatestPriceRequest) (*marketdatav1.LatestPrice, error) {
	resp, err := a.h.GetLatestPrice(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) BackfillBars(ctx context.Context, req *marketdatav1.BackfillBarsRequest) (*marketdatav1.BackfillBarsResponse, error) {
	resp, err := a.h.BackfillBars(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetHistoricalFundamentals(ctx context.Context, req *marketdatav1.GetHistoricalFundamentalsRequest) (*marketdatav1.GetHistoricalFundamentalsResponse, error) {
	resp, err := a.h.GetHistoricalFundamentals(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) BackfillFundamentals(ctx context.Context, req *marketdatav1.BackfillFundamentalsRequest) (*marketdatav1.BackfillFundamentalsResponse, error) {
	resp, err := a.h.BackfillFundamentals(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetCurrentSector(ctx context.Context, req *marketdatav1.GetCurrentSectorRequest) (*marketdatav1.GetCurrentSectorResponse, error) {
	resp, err := a.h.GetCurrentSector(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetEtfFlags(ctx context.Context, req *marketdatav1.GetEtfFlagsRequest) (*marketdatav1.GetEtfFlagsResponse, error) {
	resp, err := a.h.GetEtfFlags(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetSymbolServability(ctx context.Context, req *marketdatav1.GetSymbolServabilityRequest) (*marketdatav1.GetSymbolServabilityResponse, error) {
	resp, err := a.h.GetSymbolServability(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) SyncWatchlistDelistings(ctx context.Context, req *marketdatav1.SyncWatchlistDelistingsRequest) (*marketdatav1.SyncWatchlistDelistingsResponse, error) {
	resp, err := a.h.SyncWatchlistDelistings(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) AckDelistingAlerts(ctx context.Context, req *marketdatav1.AckDelistingAlertsRequest) (*marketdatav1.AckDelistingAlertsResponse, error) {
	resp, err := a.h.AckDelistingAlerts(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetSectorAsOf(ctx context.Context, req *marketdatav1.GetSectorAsOfRequest) (*marketdatav1.GetSectorAsOfResponse, error) {
	resp, err := a.h.GetSectorAsOf(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetSectorHistory(ctx context.Context, req *marketdatav1.GetSectorHistoryRequest) (*marketdatav1.GetSectorHistoryResponse, error) {
	resp, err := a.h.GetSectorHistory(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) ListAssets(ctx context.Context, req *marketdatav1.ListAssetsRequest) (*marketdatav1.ListAssetsResponse, error) {
	resp, err := a.h.ListAssets(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetDataCoverage(ctx context.Context, req *marketdatav1.GetDataCoverageRequest) (*marketdatav1.GetDataCoverageResponse, error) {
	resp, err := a.h.GetDataCoverage(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetLastClosedSession(ctx context.Context, req *marketdatav1.GetLastClosedSessionRequest) (*marketdatav1.GetLastClosedSessionResponse, error) {
	resp, err := a.h.GetLastClosedSession(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) DeleteBackfilledData(ctx context.Context, req *marketdatav1.DeleteBackfilledDataRequest) (*marketdatav1.DeleteBackfilledDataResponse, error) {
	resp, err := a.h.DeleteBackfilledData(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) StreamBars(req *marketdatav1.StreamBarsRequest, grpcStream marketdatav1.MarketDataService_StreamBarsServer) error {
	subID := keyFor(grpcStream)
	ch := a.h.svc.SubscribeBars(subID)
	defer a.h.svc.UnsubscribeBars(subID)
	go a.h.svc.StartBarStream(grpcStream.Context(), req.Symbols, req.Timeframe) //nolint:staticcheck // SA1019: string timeframe read during one-release deprecation window (053)
	for {
		select {
		case bar, ok := <-ch:
			if !ok {
				return nil
			}
			if err := grpcStream.Send(bar); err != nil {
				return err
			}
		case <-grpcStream.Context().Done():
			return grpcStream.Context().Err()
		}
	}
}

func (a *grpcMarketDataAdapter) StreamQuotes(req *marketdatav1.StreamQuotesRequest, grpcStream marketdatav1.MarketDataService_StreamQuotesServer) error {
	subID := keyFor(grpcStream)
	ch := a.h.svc.SubscribeQuotes(subID)
	defer a.h.svc.UnsubscribeQuotes(subID)
	go a.h.svc.StartQuoteStream(grpcStream.Context(), req.Symbols)
	for {
		select {
		case q, ok := <-ch:
			if !ok {
				return nil
			}
			if err := grpcStream.Send(q); err != nil {
				return err
			}
		case <-grpcStream.Context().Done():
			return grpcStream.Context().Err()
		}
	}
}

func (a *grpcMarketDataAdapter) GetFundamentals(ctx context.Context, req *marketdatav1.GetFundamentalsRequest) (*marketdatav1.GetFundamentalsResponse, error) {
	resp, err := a.h.GetFundamentals(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetFundamentalsMulti(ctx context.Context, req *marketdatav1.GetFundamentalsMultiRequest) (*marketdatav1.GetFundamentalsMultiResponse, error) {
	resp, err := a.h.GetFundamentalsMulti(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) GetLatestQuotes(ctx context.Context, req *marketdatav1.GetLatestQuotesRequest) (*marketdatav1.GetLatestQuotesResponse, error) {
	resp, err := a.h.GetLatestQuotes(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) BatchGetBars(ctx context.Context, req *marketdatav1.BatchGetBarsRequest) (*marketdatav1.BatchGetBarsResponse, error) {
	resp, err := a.h.BatchGetBars(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func (a *grpcMarketDataAdapter) BatchGetLatestPrice(ctx context.Context, req *marketdatav1.BatchGetLatestPriceRequest) (*marketdatav1.BatchGetLatestPriceResponse, error) {
	resp, err := a.h.BatchGetLatestPrice(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, toGRPCError(ctx, err)
	}
	return resp.Msg, nil
}

func keyFor(v interface{}) string {
	return fmt.Sprintf("%p", v)
}

func errorf(msg string) error {
	return fmt.Errorf("%s", msg)
}

// toGRPCError must receive the INBOUND request ctx; once it has expired, a genuine Internal
// failure deliberately reports the fixed context text instead (its err text may carry vendor keys).
func toGRPCError(ctx context.Context, err error) error {
	var connectErr *connect.Error
	if errors.As(err, &connectErr) && connectErr.Code() != connect.CodeInternal && connectErr.Code() != connect.CodeUnknown {
		return status.Error(codes.Code(connectErr.Code()), connectErr.Message())
	}
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case context.Canceled:
		return status.Error(codes.Canceled, "request canceled")
	}
	return status.Error(codes.Internal, err.Error())
}
