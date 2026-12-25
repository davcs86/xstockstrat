package backfill

import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	ledgerv1 "github.com/xstockstrat/contracts/gen/go/ledger/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/ingest/internal/config"
	"github.com/xstockstrat/ingest/internal/lifecycle"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

// Ledger is the one ledger call this package makes.
type Ledger interface {
	AppendEvent(ctx context.Context, in *ledgerv1.AppendEventRequest, opts ...grpc.CallOption) (*ledgerv1.AppendEventResponse, error)
}

// Notify is the one notify call this package makes.
type Notify interface {
	EmitAlert(ctx context.Context, in *notifyv1.EmitAlertRequest, opts ...grpc.CallOption) (*notifyv1.EmitAlertResponse, error)
}

// emit appends one job event to the ledger; only a done ctx is an error.
func (e *Engine) emit(ctx context.Context, eventType, jobID string, fields map[string]any) error {
	return lifecycle.BestEffort(ctx, fmt.Sprintf("failed to emit %s for job %s", eventType, jobID), func() error {
		fields["job_id"] = jobID
		payload, err := structpb.NewStruct(fields)
		if err != nil {
			return err
		}
		_, err = e.ledger.AppendEvent(ctx, &ledgerv1.AppendEventRequest{
			EventType:     eventType,
			SourceService: config.ServiceName,
			StreamKey:     "backfill:" + jobID,
			Payload:       payload,
		})
		return err
	})
}

// alert tells the operator about a FAILED or PARTIAL job. detail is the body's text; reason goes in the
// alert context only.
func (e *Engine) alert(ctx context.Context, jobID string, status Status, failedSymbols []string, reason, detail string) error {
	label, severity := "partial", notifyv1.AlertSeverity_ALERT_SEVERITY_WARNING
	if status == StatusFailed {
		label, severity = "failed", notifyv1.AlertSeverity_ALERT_SEVERITY_ERROR
	}
	return lifecycle.BestEffort(ctx, "failed to emit alert for job "+jobID, func() error {
		details, err := structpb.NewStruct(map[string]any{"job_id": jobID, "failed_symbols": AnyList(failedSymbols), "error": reason})
		if err != nil {
			return err
		}
		_, err = e.notify.EmitAlert(ctx, &notifyv1.EmitAlertRequest{
			Severity:      severity,
			Category:      "backfill",
			Title:         fmt.Sprintf("Backfill %s %s", jobID, label),
			Body:          fmt.Sprintf("Backfill job %s %s: %s", jobID, label, detail),
			SourceService: config.ServiceName,
			Tags:          []string{"job_id:" + jobID},
			Context:       details,
		})
		return err
	})
}

// failureDetail is the alert text for a job error: a peer's status, else a fixed text, because other
// error texts can carry internal addresses.
func failureDetail(err error) string {
	st, ok := status.FromError(err)
	switch {
	case !ok:
		return "unexpected error — see the alert details"
	case st.Message() == "":
		return pycompat.StatusName(st.Code())
	}
	return pycompat.StatusName(st.Code()) + " — " + st.Message()
}

// AnyList converts text for a protobuf Struct.
func AnyList(items []string) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}
