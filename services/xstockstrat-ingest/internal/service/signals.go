package service

import (
	"context"
	"log/slog"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	"github.com/xstockstrat/ingest/internal/authz"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/signals"
	"github.com/xstockstrat/ingest/internal/telemetry"
)

// IngestSignal files one signal under the caller.
func (s *Service) IngestSignal(ctx context.Context, req *ingestv1.IngestSignalRequest) (*ingestv1.IngestSignalResponse, error) {
	id, deduplicated, err := s.Ingester.Ingest(ctx, req.GetSignal(), authz.Owner(ctx), "")
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	outcome := "ingested"
	switch {
	case err != nil:
		outcome = signals.Outcome(err)
	case deduplicated:
		outcome = "deduplicated"
	}
	telemetry.RecordSignalOutcome(ctx, "rpc", outcome)
	if err != nil {
		return nil, err
	}
	return &ingestv1.IngestSignalResponse{SignalId: id, Deduplicated: deduplicated}, nil
}

// QuerySignals returns a page of signals, latest arrival first. Without active_window expired signals
// are included.
func (s *Service) QuerySignals(ctx context.Context, req *ingestv1.QuerySignalsRequest) (*ingestv1.QuerySignalsResponse, error) {
	owner := authz.Owner(ctx)
	foreign := authz.ForeignOwner(ctx, owner, req.GetOwnerUserId())
	p := newPage(req.GetPage())
	q := signals.Query{
		Owner:     owner,
		Scope:     scopeOf(req.GetScope()),
		Source:    req.GetSource(),
		Symbol:    pycompat.Upper(req.GetSymbol()),
		Direction: req.GetDirection(),
		Limit:     p.limit,
		Offset:    p.offset.String(),
	}
	if foreign != "" {
		q.Owner, q.Scope = foreign, signals.ScopeOwn
	}
	if err := activeWindow(&q, req.GetActiveWindow()); err != nil {
		return nil, err
	}
	rows, err := s.Store.Signals(ctx, q)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		slog.ErrorContext(ctx, "failed to query signals: "+err.Error())
		return nil, middleware.Errorf(codes.Internal, "database error: %s", err)
	}
	if foreign != "" {
		ids := make([]string, len(rows))
		for i, row := range rows {
			ids[i] = strconv.FormatInt(row.ID, 10)
		}
		if err := s.auditAdminRead(ctx, owner, foreign, "signal", ids); err != nil {
			return nil, err
		}
	}
	out := &ingestv1.QuerySignalsResponse{Page: p.response(len(rows))}
	for _, row := range rows {
		out.Signals = append(out.Signals, signalProto(row))
	}
	return out, nil
}

func scopeOf(scope ingestv1.SignalScope) signals.Scope {
	switch scope {
	case ingestv1.SignalScope_SIGNAL_SCOPE_OWN:
		return signals.ScopeOwn
	case ingestv1.SignalScope_SIGNAL_SCOPE_SYSTEM:
		return signals.ScopeSystem
	default:
		return signals.ScopeOwnAndSystem
	}
}

// activeWindow keeps the signals whose validity overlaps the window. A window without a start does not
// filter; one without an end is the start's instant.
func activeWindow(q *signals.Query, window *commonv1.TimeRange) error {
	if window.GetStart().GetSeconds() <= 0 {
		return nil
	}
	start, err := backfill.Time(window.GetStart())
	if err != nil {
		return err
	}
	q.ActiveSince, q.ActiveBy = start, start
	if window.GetEnd().GetSeconds() > 0 {
		q.ActiveBy, err = backfill.Time(window.GetEnd())
	}
	return err
}

func signalProto(row signals.Stored) *ingestv1.ExternalSignal {
	out := &ingestv1.ExternalSignal{
		UserId:     row.Owner,
		Source:     row.Source,
		Symbol:     row.Symbol,
		Direction:  row.Direction,
		Headline:   row.Headline,
		RawUrl:     row.RawURL,
		Tags:       row.Tags,
		ValidFrom:  timestamppb.New(row.ValidFrom),
		IngestedAt: timestamppb.New(row.IngestedAt),
	}
	if row.Conviction != nil {
		out.Conviction, out.ConvictionProvided = *row.Conviction, true
	}
	if row.ValidUntil != nil {
		out.ValidUntil = timestamppb.New(*row.ValidUntil)
	}
	return out
}
