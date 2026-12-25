// Package service implements the LedgerService RPCs: it maps repository and notifier results to
// the statuses and messages callers of the ledger rely on.
package service

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	"github.com/xstockstrat/ledger/internal/config"
	"github.com/xstockstrat/ledger/internal/event"
	"github.com/xstockstrat/ledger/internal/notifier"
	"github.com/xstockstrat/ledger/internal/repository"
)

const userIDHeader = "x-user-id"

// Repo is the part of the event repository the RPCs call.
type Repo interface {
	Append(ctx context.Context, in repository.AppendInput) (eventID string, sequence int64, recordedAt time.Time, err error)
	Query(ctx context.Context, f repository.QueryFilter) ([]event.Row, error)
	Get(ctx context.Context, eventID string) (*event.Row, error)
	notifier.Replayer
}

// ExportFunc is repository.Export bound to the service's database connection config.
type ExportFunc func(ctx context.Context, q repository.ExportQuery, emit func([]event.Row) error) error

type Server struct {
	ledgerv1.UnimplementedLedgerServiceServer
	repo     Repo
	export   ExportFunc
	cfg      *config.Watcher
	notifier *notifier.Notifier
	now      func() time.Time
}

func New(repo Repo, export ExportFunc, cfg *config.Watcher, n *notifier.Notifier, now func() time.Time) *Server {
	return &Server{repo: repo, export: export, cfg: cfg, notifier: n, now: now}
}

// callerUserID joins repeated x-user-id values with ", ", as the Node server received them.
// No header is "": as an owner filter it matches nothing, NULL-owned rows included.
func callerUserID(ctx context.Context) string {
	md, _ := metadata.FromIncomingContext(ctx)
	return strings.Join(md.Get(userIDHeader), ", ")
}

// readFailure is for calls that wait on the caller's context: a caller that is gone keeps its
// own status, any other failure is INTERNAL with the database text.
func readFailure(ctx context.Context, prefix string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return status.FromContextError(ctxErr).Err()
	}
	return status.Error(codes.Internal, prefix+repository.ErrorText(err))
}

func toEvents(rows []event.Row) ([]*ledgerv1.LedgerEvent, error) {
	events := make([]*ledgerv1.LedgerEvent, len(rows))
	for i, row := range rows {
		ev, err := event.ToProto(row)
		if err != nil {
			return nil, err
		}
		events[i] = ev
	}
	return events, nil
}

// AppendEvent must not abandon the write when ctx ends: Repo.Append detaches from it, and an
// event whose caller gave up is still stored.
func (s *Server) AppendEvent(ctx context.Context, req *ledgerv1.AppendEventRequest) (*ledgerv1.AppendEventResponse, error) {
	recordedAt := event.Millis(s.now())
	// Owner precedence: the request field, else the x-user-id metadata, else NULL.
	userID := req.GetUserId()
	if userID == "" {
		userID = callerUserID(ctx)
	}
	in := repository.AppendInput{
		EventID:        uuid.NewString(),
		EventType:      req.GetEventType(),
		SourceService:  req.GetSourceService(),
		CorrelationID:  req.GetCorrelationId(),
		StreamKey:      req.GetStreamKey(),
		PayloadJSON:    event.StructJSON(req.GetPayload()),
		MetadataJSON:   event.MetadataJSON(req.GetMetadata()),
		OccurredAt:     event.ValidTime(req.GetOccurredAt(), recordedAt),
		RecordedAt:     recordedAt,
		UserID:         userID,
		IdempotencyKey: req.GetIdempotencyKey(),
	}
	eventID, sequence, storedAt, err := s.repo.Append(ctx, in)
	if errors.Is(err, repository.ErrIdempotentEventMissing) {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err != nil {
		text := repository.ErrorText(err)
		slog.ErrorContext(ctx, "appendEvent failed", "error", text, "streamKey", in.StreamKey)
		return nil, status.Error(codes.Internal, "Internal error: "+text)
	}
	if eventID != in.EventID {
		slog.InfoContext(ctx, "appendEvent deduplicated", "idempotencyKey", in.IdempotencyKey, "eventId", eventID, "streamKey", in.StreamKey)
	}
	return &ledgerv1.AppendEventResponse{EventId: eventID, Sequence: sequence, RecordedAt: timestamppb.New(event.Millis(storedAt))}, nil
}

// timeBound returns nil for an absent bound and fails for one outside the JavaScript Date range:
// Node bound that as an Invalid Date and the database rejected the query.
func timeBound(name string, ts *timestamppb.Timestamp) (*time.Time, error) {
	if ts == nil {
		return nil, nil
	}
	t, ok := event.FromProto(ts)
	if !ok {
		return nil, status.Errorf(codes.Internal, "time_range.%s is outside the supported range", name)
	}
	return &t, nil
}

func (s *Server) QueryEvents(ctx context.Context, req *ledgerv1.QueryEventsRequest) (*ledgerv1.QueryEventsResponse, error) {
	after, firstPage, err := event.ParsePageToken(req.GetPage().GetPageToken())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	f := repository.QueryFilter{
		StreamKey:     req.GetStreamKey(),
		EventType:     req.GetEventType(),
		SourceService: req.GetSourceService(),
		FromSequence:  req.GetFromSequence(),
		OwnerOnly:     req.GetOwnerOnly(),
		Limit:         event.PageLimit(req.GetPage().GetPageSize()),
	}
	if f.OwnerOnly {
		f.CallerUserID = callerUserID(ctx)
	}
	if !firstPage {
		f.AfterSequence = &after
	}
	if f.OccurredFrom, err = timeBound("start", req.GetTimeRange().GetStart()); err != nil {
		return nil, err
	}
	if f.OccurredTo, err = timeBound("end", req.GetTimeRange().GetEnd()); err != nil {
		return nil, err
	}

	rows, err := s.repo.Query(ctx, f)
	if err != nil {
		return nil, readFailure(ctx, "", err)
	}
	// The repository read one row past the page: its presence means a next page exists.
	page := &commonv1.PageResponse{}
	if len(rows) > f.Limit {
		rows = rows[:f.Limit]
		page.NextPageToken = strconv.FormatInt(rows[f.Limit-1].Sequence, 10)
	}
	page.TotalCount = int32(len(rows))
	events, err := toEvents(rows)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &ledgerv1.QueryEventsResponse{Events: events, Page: page}, nil
}

func (s *Server) GetEvent(ctx context.Context, req *ledgerv1.GetEventRequest) (*ledgerv1.LedgerEvent, error) {
	row, err := s.repo.Get(ctx, req.GetEventId())
	if err != nil {
		return nil, readFailure(ctx, "", err)
	}
	if row == nil {
		return nil, status.Errorf(codes.NotFound, "Event %s not found", req.GetEventId())
	}
	ev, err := event.ToProto(*row)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return ev, nil
}
