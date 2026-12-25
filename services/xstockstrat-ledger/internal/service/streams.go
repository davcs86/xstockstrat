package service

import (
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/notifier"
	"github.com/xstockstrat/ledger/internal/repository"
)

const millisPerDay = 86_400_000

// Every ending but a listener reconnect (OK) must be returned as a status: a stream that ends
// without one leaves its client waiting for its own deadline.
func (s *Server) StreamEvents(req *ledgerv1.StreamEventsRequest, stream grpc.ServerStreamingServer[ledgerv1.LedgerEvent]) error {
	if s.notifier == nil {
		return status.Error(codes.Internal, "event notifier not configured")
	}
	ctx := stream.Context()
	filter := notifier.Filter{StreamKey: req.GetStreamKey(), EventType: req.GetEventType()}
	var sendErr error
	err := notifier.Stream(ctx, s.notifier, s.repo, filter, req.GetFromSequence(), func(row event.Row) error {
		ev, err := event.ToProto(row)
		if err != nil {
			sendErr = status.Error(codes.Internal, err.Error())
			return sendErr
		}
		sendErr = stream.Send(ev)
		return sendErr
	})
	var gap *notifier.GapError
	switch {
	case err == nil:
		return nil
	case sendErr != nil:
		return sendErr
	case errors.As(err, &gap) && gap.NotFound:
		return status.Error(codes.Internal, gap.Message)
	case gap != nil:
		return status.Error(codes.Unavailable, gap.Message)
	default:
		return readFailure(ctx, "", err)
	}
}

// eventTypes splits the comma-joined subset, trimming what JavaScript's trim() trims:
// unlike unicode.IsSpace that includes U+FEFF and excludes U+0085.
func eventTypes(joined string) []string {
	var types []string
	for _, part := range strings.Split(joined, ",") {
		part = strings.TrimFunc(part, func(r rune) bool { return r == '\uFEFF' || (unicode.IsSpace(r) && r != '\u0085') })
		if part != "" {
			types = append(types, part)
		}
	}
	return types
}

// ExportEvents reads both config keys on every call: they are live. The window is computed and
// bound on the millisecond-truncated times, never on the raw request timestamps.
func (s *Server) ExportEvents(req *ledgerv1.ExportEventsRequest, stream grpc.ServerStreamingServer[ledgerv1.ExportEventsResponse]) error {
	if !s.cfg.GetBool("export.enabled", true) {
		return status.Error(codes.FailedPrecondition, "ledger export is disabled")
	}
	start := event.ValidTime(req.GetStart(), time.UnixMilli(0))
	end := event.ValidTime(req.GetEnd(), s.now())
	spanDays := float64(end.UnixMilli()-start.UnixMilli()) / millisPerDay
	if spanDays > float64(s.cfg.GetInt("export.max_window_days", 365)) {
		return status.Error(codes.InvalidArgument, "window exceeds ledger.export.max_window_days")
	}

	ctx := stream.Context()
	query := repository.ExportQuery{UserID: callerUserID(ctx), Start: start, End: end, EventTypes: eventTypes(req.GetEventType())}
	err := s.export(ctx, query, func(rows []event.Row) error {
		events, err := toEvents(rows)
		if err != nil {
			return err
		}
		return stream.Send(&ledgerv1.ExportEventsResponse{Events: events})
	})
	if err == nil {
		return nil
	}
	// A client that cancelled stopped the read itself: that is not a failed export.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return status.FromContextError(ctxErr).Err()
	}
	text := repository.ErrorText(err)
	slog.ErrorContext(ctx, "exportEvents failed", "error", text)
	return status.Error(codes.Internal, "Internal error: "+text)
}
