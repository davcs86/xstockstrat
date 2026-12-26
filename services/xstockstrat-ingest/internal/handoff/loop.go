// Package handoff passes each finished backfill job that has a callback URL to notify, once. Notify owns
// the URL rule, the delivery and its retries.
package handoff

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/lifecycle"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/telemetry"
)

const batchSize = 50

// FanoutTimeout bounds one FanoutWebhook call.
const FanoutTimeout = 5 * time.Second

// Store lists and marks the jobs awaiting hand-off.
type Store interface {
	WebhookCandidates(ctx context.Context, limit int) ([]backfill.JobRow, error)
	MarkWebhookEnqueued(ctx context.Context, jobID string) (bool, error)
	MarkWebhookRejected(ctx context.Context, jobID string) (bool, error)
}

// Notify is the part of the notify service this package calls.
type Notify interface {
	FanoutWebhook(ctx context.Context, in *notifyv1.FanoutWebhookRequest, opts ...grpc.CallOption) (*notifyv1.FanoutWebhookResponse, error)
	EmitAlert(ctx context.Context, in *notifyv1.EmitAlertRequest, opts ...grpc.CallOption) (*notifyv1.EmitAlertResponse, error)
}

// Loop is the hand-off's background loop.
type Loop struct {
	store    Store
	notify   Notify
	interval func() time.Duration
	wake     chan struct{}
}

// NewLoop returns a loop that waits at most interval between two cycles.
func NewLoop(store Store, notify Notify, interval func() time.Duration) *Loop {
	return &Loop{store: store, notify: notify, interval: interval, wake: make(chan struct{}, 1)}
}

// Wake starts the next cycle without waiting for the interval.
func (l *Loop) Wake() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// Run waits, then runs a cycle, until ctx is done.
func (l *Loop) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-l.wake:
		case <-time.After(l.interval()):
			// A wake that arrives at the same moment is served by this cycle.
			select {
			case <-l.wake:
			default:
			}
		}
		err := lifecycle.Guard(ctx, func() error { return l.RunCycle(ctx) })
		if errors.Is(err, lifecycle.ErrStopped) {
			return
		}
		if err != nil {
			slog.WarnContext(ctx, "webhook hand-off cycle failed: "+err.Error())
		}
	}
}

// RunCycle hands off the waiting jobs, oldest first. It ends at the first failure that is not a refused
// URL; the jobs left over wait for the next cycle.
func (l *Loop) RunCycle(ctx context.Context) error {
	started := time.Now()
	rows, err := l.store.WebhookCandidates(ctx, batchSize)
	if err != nil {
		return err
	}
	for _, row := range rows {
		more, err := l.handOff(ctx, &row)
		if err != nil || !more {
			return err
		}
	}
	state := ""
	if len(rows) == 0 {
		state = "idle"
	}
	telemetry.LogTickOK(ctx, telemetry.LoopWebhookHandoff, time.Since(started), state)
	return nil
}

func (l *Loop) handOff(ctx context.Context, row *backfill.JobRow) (more bool, err error) {
	jobID := row.JobID
	traced := metadata.AppendToOutgoingContext(ctx, middleware.HeaderTraceID, uuid.NewString())
	err = lifecycle.Guard(ctx, func() error {
		req, err := fanoutRequest(row)
		if err != nil {
			return err
		}
		callCtx, cancel := context.WithTimeout(traced, FanoutTimeout)
		defer cancel()
		_, err = l.notify.FanoutWebhook(callCtx, req)
		return err
	})
	refusal := status.Convert(err)
	switch {
	case errors.Is(err, lifecycle.ErrStopped):
		return false, err
	case err == nil:
		_, err := l.store.MarkWebhookEnqueued(ctx, jobID)
		return true, err
	case refusal.Code() == codes.InvalidArgument:
		// Marker first: the alert is best effort and must not make the job retry.
		marked, err := l.store.MarkWebhookRejected(ctx, jobID)
		if err != nil || !marked {
			return true, err
		}
		return true, l.alertRejected(traced, jobID, refusal.Message())
	case refusal.Code() == codes.PermissionDenied:
		slog.ErrorContext(ctx, fmt.Sprintf("webhook hand-off for job %s refused by notify's caller gate: %s", jobID, refusal.Message()))
	default:
		slog.WarnContext(ctx, fmt.Sprintf("webhook hand-off for job %s failed: %s", jobID, pycompat.StatusName(refusal.Code())))
	}
	return false, nil
}

func (l *Loop) alertRejected(ctx context.Context, jobID, reason string) error {
	return lifecycle.BestEffort(ctx, "failed to emit webhook-rejected alert for job "+jobID, func() error {
		details, err := structpb.NewStruct(map[string]any{"job_id": jobID, "reason": reason})
		if err != nil {
			return err
		}
		_, err = l.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
			Severity:      notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING,
			Category:      "backfill",
			Title:         fmt.Sprintf("Backfill %s webhook callback rejected", jobID),
			Body:          fmt.Sprintf("Backfill job %s: no webhook will be sent (%s)", jobID, reason),
			SourceService: config.ServiceName,
			Tags:          []string{"job_id:" + jobID},
			Context:       details,
		})
		return err
	})
}
