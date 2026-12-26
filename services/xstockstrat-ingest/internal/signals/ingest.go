package signals

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/lifecycle"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

// Store persists signals and the feed bookkeeping of their source.
type Store interface {
	SourceIsActive(ctx context.Context, owner, slug string) (bool, error)
	InsertSignal(ctx context.Context, row Row, windowHours int64) (id int64, fresh bool, err error)
	ClaimedSignal(ctx context.Context, row Row) (*int64, error)
	MarkSourceFed(ctx context.Context, owner, slug string) error
	MarkSourceError(ctx context.Context, owner, slug, reason string) error
	TouchSource(ctx context.Context, owner, slug string) error
}

// Ledger is the one ledger call this package makes.
type Ledger interface {
	AppendEvent(ctx context.Context, in *ledgerv1.AppendEventRequest, opts ...grpc.CallOption) (*ledgerv1.AppendEventResponse, error)
}

// Ingester is the single path of a signal into the store, for the IngestSignal RPC and the poll loop.
type Ingester struct {
	Store       Store
	Ledger      Ledger
	WindowHours func() int64
}

// Outcome is the ingest.signal.outcome value of an error Ingest returned.
func Outcome(err error) string {
	var refused *middleware.Error
	if errors.As(err, &refused) && (refused.Code == codes.InvalidArgument || refused.Code == codes.NotFound) {
		return "rejected"
	}
	return "error"
}

// Ingest validates sig, files it under owner and announces it. traceID is for callers without inbound
// metadata; an RPC passes "" and its own x-trace-id travels with ctx.
func (i *Ingester) Ingest(ctx context.Context, sig *ingestv1.ExternalSignal, owner, traceID string) (id int64, deduplicated bool, err error) {
	if err := validate(sig); err != nil {
		return 0, false, err
	}
	active, err := i.Store.SourceIsActive(ctx, owner, sig.GetSource())
	if err != nil {
		return 0, false, err
	}
	if !active {
		return 0, false, middleware.Errorf(codes.NotFound, "source '%s' not found", sig.GetSource())
	}
	row, err := newRow(sig, owner)
	if err != nil {
		return 0, false, err
	}

	id, fresh, err := i.insert(ctx, row)
	if err != nil {
		return 0, false, err
	}
	if !fresh {
		return i.duplicate(ctx, row, sig.GetSymbol())
	}

	if err := lifecycle.BestEffort(ctx, "failed to record source feed for "+row.Source, func() error {
		return i.Store.MarkSourceFed(ctx, owner, row.Source)
	}); err != nil {
		return 0, false, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("ingested signal id=%d source=%s symbol=%s direction=%s", id, row.Source, sig.GetSymbol(), row.Direction))
	return id, false, i.announce(ctx, sig, id, owner, traceID)
}

func validate(sig *ingestv1.ExternalSignal) error {
	if sig.GetSource() == "" || sig.GetSymbol() == "" || sig.GetDirection() == "" {
		return middleware.Errorf(codes.InvalidArgument, "source, symbol, and direction are required")
	}
	switch sig.GetDirection() {
	case "buy", "sell", "hold", "watchlist":
	default:
		return middleware.Errorf(codes.InvalidArgument, "direction must be one of {'buy', 'sell', 'hold', 'watchlist'}")
	}
	if c := sig.GetConviction(); !(c >= 0 && c <= 1) { //nolint:staticcheck // QF1001 would admit NaN
		return middleware.Errorf(codes.InvalidArgument, "conviction must be between 0.0 and 1.0")
	}
	return nil
}

func newRow(sig *ingestv1.ExternalSignal, owner string) (Row, error) {
	row := Row{
		Owner:     owner,
		Source:    sig.GetSource(),
		Symbol:    pycompat.Upper(sig.GetSymbol()),
		Direction: sig.GetDirection(),
		Headline:  sig.GetHeadline(),
		RawURL:    sig.GetRawUrl(),
		Tags:      sig.GetTags(),
	}
	if c := sig.GetConviction(); sig.GetConvictionProvided() || c != 0 {
		row.Conviction = &c
	}
	var err error
	if row.ValidFrom, err = moment(sig.GetValidFrom()); err != nil {
		return Row{}, err
	}
	if sig.GetValidUntil().GetSeconds() > 0 {
		until, err := moment(sig.GetValidUntil())
		if err != nil {
			return Row{}, err
		}
		row.ValidUntil = &until
	}
	return row, nil
}

// moment reads an absent timestamp as the epoch.
func moment(ts *timestamppb.Timestamp) (time.Time, error) {
	if ts == nil {
		return time.Unix(0, 0).UTC(), nil
	}
	return ts.AsTime().Truncate(time.Microsecond), ts.CheckValid()
}

func (i *Ingester) insert(ctx context.Context, row Row) (id int64, fresh bool, err error) {
	err = lifecycle.Guard(ctx, func() (err error) {
		id, fresh, err = i.Store.InsertSignal(ctx, row, i.WindowHours())
		return err
	})
	if err == nil || errors.Is(err, lifecycle.ErrStopped) {
		return id, fresh, err
	}
	slog.ErrorContext(ctx, "failed to insert signal: "+err.Error())
	if stopped := lifecycle.BestEffort(ctx, "failed to record source error for "+row.Source, func() error {
		return i.Store.MarkSourceError(ctx, row.Owner, row.Source, err.Error())
	}); stopped != nil {
		return 0, false, stopped
	}
	return 0, false, middleware.Errorf(codes.Internal, "database error: %s", err)
}

// duplicate answers with the signal that holds the claim. The source is alive, so its last_seen_at
// moves; signals_fed does not.
func (i *Ingester) duplicate(ctx context.Context, row Row, symbol string) (int64, bool, error) {
	id, err := i.Store.ClaimedSignal(ctx, row)
	if err != nil {
		return 0, false, err
	}
	if id == nil {
		return 0, false, middleware.Errorf(codes.Internal, "dedup claim lost")
	}
	if err := lifecycle.BestEffort(ctx, "failed to touch last_seen for "+row.Source, func() error {
		return i.Store.TouchSource(ctx, row.Owner, row.Source)
	}); err != nil {
		return 0, false, err
	}
	slog.DebugContext(ctx, fmt.Sprintf("deduplicated signal source=%s symbol=%s direction=%s -> signal_id=%d", row.Source, symbol, row.Direction, *id))
	return *id, true, nil
}

func (i *Ingester) announce(ctx context.Context, sig *ingestv1.ExternalSignal, id int64, owner, traceID string) error {
	return lifecycle.BestEffort(ctx, fmt.Sprintf("failed to emit ledger event for signal %d", id), func() error {
		payload, err := structpb.NewStruct(map[string]any{
			"signal_id": id,
			"user_id":   owner,
			"source":    sig.GetSource(),
			"symbol":    sig.GetSymbol(),
			"direction": sig.GetDirection(),
		})
		if err != nil {
			return err
		}
		if traceID != "" {
			ctx = metadata.AppendToOutgoingContext(ctx, middleware.HeaderTraceID, traceID)
		}
		_, err = i.Ledger.AppendEvent(ctx, &ledgerv1.AppendEventRequest{
			EventType:     "ingest.signal.ingested",
			SourceService: config.ServiceName,
			StreamKey:     "signal:" + sig.GetSource() + ":" + sig.GetSymbol(),
			Payload:       payload,
			UserId:        owner,
			CorrelationId: traceID,
		})
		return err
	})
}
