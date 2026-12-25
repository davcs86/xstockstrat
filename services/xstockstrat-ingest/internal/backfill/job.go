package backfill

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
)

// Stored data_kind values.
const (
	KindBars         = "BARS"
	KindFundamentals = "FUNDAMENTALS"
)

// Status is a stored BackfillStatus number.
type Status int16

const (
	StatusQueued    = Status(ingestv1.BackfillStatus_BACKFILL_STATUS_QUEUED)
	StatusRunning   = Status(ingestv1.BackfillStatus_BACKFILL_STATUS_RUNNING)
	StatusCompleted = Status(ingestv1.BackfillStatus_BACKFILL_STATUS_COMPLETED)
	StatusFailed    = Status(ingestv1.BackfillStatus_BACKFILL_STATUS_FAILED)
	StatusPartial   = Status(ingestv1.BackfillStatus_BACKFILL_STATUS_PARTIAL)
	StatusCanceled  = Status(ingestv1.BackfillStatus_BACKFILL_STATUS_CANCELED)
)

// JobRow is an ingest.backfill_jobs row.
type JobRow struct {
	JobID           string
	Symbols         []string
	Timeframe       string
	RangeStart      *time.Time
	RangeEnd        *time.Time
	Status          Status
	BarsProcessed   int64
	BarsTotal       int64
	FailedSymbols   []string
	Error           string
	StartedAt       *time.Time
	CompletedAt     *time.Time
	ChunksTotal     int32
	ChunksCompleted int32
	DataKind        string
	CallbackURL     *string
	SymbolResults   *string
}

// JobProto maps a row to its message. The deprecated timeframe string is left out.
func JobProto(row *JobRow) (*ingestv1.BackfillJob, error) {
	stored := ""
	if row.SymbolResults != nil {
		stored = *row.SymbolResults
	}
	results, err := decodeResults(stored)
	if err != nil {
		return nil, err
	}
	merged, err := mergeResults(results)
	if err != nil {
		return nil, err
	}
	kind := ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_BARS
	if row.DataKind == KindFundamentals {
		kind = ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS
	}
	return &ingestv1.BackfillJob{
		JobId:           row.JobID,
		Symbols:         row.Symbols,
		TimeframeEnum:   timeframeEnums[rowTimeframe(row.Timeframe)],
		Range:           jobRange(row),
		Status:          ingestv1.BackfillStatus(row.Status),
		BarsProcessed:   row.BarsProcessed,
		BarsTotal:       row.BarsTotal,
		StartedAt:       protoTime(row.StartedAt),
		CompletedAt:     protoTime(row.CompletedAt),
		Error:           row.Error,
		FailedSymbols:   row.FailedSymbols,
		ChunksTotal:     row.ChunksTotal,
		ChunksCompleted: row.ChunksCompleted,
		DataKind:        kind,
		SymbolResults:   merged,
	}, nil
}

func jobRange(row *JobRow) *commonv1.TimeRange {
	if row.RangeStart == nil && row.RangeEnd == nil {
		return nil
	}
	return &commonv1.TimeRange{Start: protoTime(row.RangeStart), End: protoTime(row.RangeEnd)}
}

func protoTime(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

// NewJob is a job to insert; it starts QUEUED.
type NewJob struct {
	JobID       string
	Symbols     []string
	Timeframe   string
	RangeStart  *time.Time
	RangeEnd    *time.Time
	DataKind    string
	CallbackURL *string
}

// JobUpdate lists the mutable columns of a job; a nil field is left as it is.
type JobUpdate struct {
	Status          *Status
	BarsProcessed   *int64
	BarsTotal       *int64
	ChunksTotal     *int
	ChunksCompleted *int
	FailedSymbols   *[]string
	Error           *string
	StartedAt       *time.Time
	CompletedAt     *time.Time
	SymbolResults   *string
}
