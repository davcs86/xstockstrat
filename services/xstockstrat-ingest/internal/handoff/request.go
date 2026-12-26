package handoff

import (
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/structpb"

	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	notifyv1 "github.com/xstockstrat/contracts/gen/go/notify/v1"
	"github.com/xstockstrat/ingest/internal/backfill"
	"github.com/xstockstrat/ingest/internal/pycompat"
)

func eventName(s backfill.Status) string {
	switch s {
	case backfill.StatusFailed:
		return "ingest.backfill.failed"
	case backfill.StatusCanceled:
		return "ingest.backfill.canceled"
	}
	return "ingest.backfill.completed"
}

// fanoutRequest builds a job's webhook event. It leaves the job's error out: that text can carry
// internal addresses, and the event goes to a third party.
func fanoutRequest(row *backfill.JobRow) (*notifyv1.FanoutWebhookRequest, error) {
	status := strings.TrimPrefix(ingestv1.BackfillStatus(row.Status).String(), "BACKFILL_STATUS_")
	payload, err := structpb.NewStruct(map[string]any{
		"job_id":         row.JobID,
		"status":         status,
		"data_kind":      row.DataKind,
		"symbols":        backfill.AnyList(row.Symbols),
		"bars_processed": row.BarsProcessed,
		"failed_symbols": backfill.AnyList(row.FailedSymbols),
		"started_at":     isoOrNull(row.StartedAt),
		"completed_at":   isoOrNull(row.CompletedAt),
	})
	if err != nil {
		return nil, err
	}
	return &notifyv1.FanoutWebhookRequest{
		CallbackUrl:    *row.CallbackURL,
		EventName:      eventName(row.Status),
		Payload:        payload,
		IdempotencyKey: "backfill:" + row.JobID + ":" + status,
	}, nil
}

func isoOrNull(t *time.Time) any {
	if t == nil {
		return nil
	}
	return pycompat.ISOFormat(*t)
}
