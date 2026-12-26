package service

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/ingest/internal/authz"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/handoff"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

const (
	// The agent allow-lists this exact UNAVAILABLE detail; change both together.
	callbackURLUnvalidatedDetail = "callback_url could not be validated; no job was created"
	callbackURLGateDetail        = "callback_url could not be validated: notify refused ingest as a FanoutWebhook caller" +
		" (caller-gate misconfiguration); no job was created"
)

// TriggerBackfill stores a job and starts it in the background. It spends provider quota: an ADMIN may
// ask for anything servable, any other user only for what fits the self-serve envelope.
func (s *Service) TriggerBackfill(ctx context.Context, req *ingestv1.TriggerBackfillRequest) (*ingestv1.TriggerBackfillResponse, error) {
	selfServe := !authz.IsAdmin(ctx)
	if selfServe {
		denial, err := backfill.SelfServeDenial(req, authz.UserID(ctx), s.MaxRangeDays())
		if err != nil {
			return nil, err
		}
		if denial != "" {
			return nil, middleware.Errorf(codes.PermissionDenied, "%s", denial)
		}
	}
	job := backfill.NewJob{JobID: uuid.NewString(), Symbols: req.GetSymbols(), DataKind: backfill.KindFundamentals}
	if req.GetDataKind() != ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS {
		job.DataKind, job.Timeframe = backfill.KindBars, backfill.CanonicalTimeframe(req)
		if job.Timeframe != backfill.ServableTimeframe {
			return nil, middleware.Errorf(codes.InvalidArgument, "%s", backfill.UnservableTimeframeDetail(job.Timeframe))
		}
	}
	if url := req.GetCallbackUrl(); url != "" {
		if err := s.validateCallbackURL(ctx, url); err != nil {
			return nil, err
		}
		job.CallbackURL = &url
	}
	var err error
	if job.RangeStart, err = backfill.Time(req.GetRange().GetStart()); err != nil {
		return nil, err
	}
	if job.RangeEnd, err = backfill.Time(req.GetRange().GetEnd()); err != nil {
		return nil, err
	}
	if err := s.insertJob(ctx, job, selfServe); err != nil {
		return nil, err
	}
	if err := s.Engine.Start(ctx, job, req); err != nil {
		return nil, err
	}
	return &ingestv1.TriggerBackfillResponse{JobId: job.JobID, Status: ingestv1.BackfillStatus_BACKFILL_STATUS_QUEUED}, nil
}

func (s *Service) insertJob(ctx context.Context, job backfill.NewJob, selfServe bool) error {
	if !selfServe {
		return s.Store.InsertJob(ctx, job)
	}
	inserted, err := s.Store.InsertSelfServeJob(ctx, job.Symbols[0], job)
	if err == nil && !inserted {
		return middleware.Errorf(codes.AlreadyExists, "a backfill for %s is already queued or running", job.Symbols[0])
	}
	return err
}

// validateCallbackURL asks notify to judge the URL and fails closed. The URL may carry a token: it is
// never logged.
func (s *Service) validateCallbackURL(ctx context.Context, url string) error {
	callCtx, cancel := context.WithTimeout(ctx, handoff.FanoutTimeout)
	defer cancel()
	_, err := s.Notify.FanoutWebhook(callCtx, &notifyv1.FanoutWebhookRequest{CallbackUrl: url, ValidateOnly: true})
	if err == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	st := status.Convert(err)
	switch st.Code() {
	case codes.InvalidArgument:
		detail := st.Message()
		if detail == "" {
			detail = "callback_url rejected"
		}
		return middleware.Errorf(codes.InvalidArgument, "%s", detail)
	case codes.PermissionDenied:
		slog.ErrorContext(ctx, "notify refused ingest as a FanoutWebhook caller: "+st.Message())
		return middleware.Errorf(codes.FailedPrecondition, callbackURLGateDetail)
	}
	slog.WarnContext(ctx, "callback_url validation failed: notify answered "+pycompat.StatusName(st.Code()))
	return middleware.Errorf(codes.Unavailable, callbackURLUnvalidatedDetail)
}

// job refuses an unknown id.
func (s *Service) job(ctx context.Context, id string) (*backfill.JobRow, error) {
	row, err := s.Store.Job(ctx, id)
	if err == nil && row == nil {
		return nil, middleware.Errorf(codes.NotFound, "job %s not found", id)
	}
	return row, err
}

// GetBackfillStatus returns one job.
func (s *Service) GetBackfillStatus(ctx context.Context, req *ingestv1.GetBackfillStatusRequest) (*ingestv1.BackfillJob, error) {
	row, err := s.job(ctx, req.GetJobId())
	if err != nil {
		return nil, err
	}
	return backfill.JobProto(row)
}

// ListBackfillJobs returns a page of jobs, newest first.
func (s *Service) ListBackfillJobs(ctx context.Context, req *ingestv1.ListBackfillJobsRequest) (*ingestv1.ListBackfillJobsResponse, error) {
	p := newPage(req.GetPage())
	rows, err := s.Store.ListJobs(ctx, backfill.Status(req.GetStatusFilter()), req.GetSymbol(), p.limit, p.offset.String())
	if err != nil {
		return nil, err
	}
	out := &ingestv1.ListBackfillJobsResponse{Page: p.response(len(rows))}
	for i := range rows {
		job, err := backfill.JobProto(&rows[i])
		if err != nil {
			return nil, err
		}
		out.Jobs = append(out.Jobs, job)
	}
	return out, nil
}

// CancelBackfill stops a queued or running job; bars already written stay.
func (s *Service) CancelBackfill(ctx context.Context, req *ingestv1.CancelBackfillRequest) (*ingestv1.BackfillJob, error) {
	if !authz.IsAdmin(ctx) {
		return nil, errAdminOnly()
	}
	row, err := s.job(ctx, req.GetJobId())
	if err != nil {
		return nil, err
	}
	if row.Status != backfill.StatusQueued && row.Status != backfill.StatusRunning {
		return nil, middleware.Errorf(codes.FailedPrecondition, "job not cancelable in state %s", ingestv1.BackfillStatus(row.Status))
	}
	if err := s.Engine.Cancel(ctx, req.GetJobId()); err != nil {
		return nil, err
	}
	if row, err = s.job(ctx, req.GetJobId()); err != nil {
		return nil, err
	}
	return backfill.JobProto(row)
}

func errAdminOnly() error { return middleware.Errorf(codes.PermissionDenied, "admin scope required") }
