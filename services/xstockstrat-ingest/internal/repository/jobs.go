package repository

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/ingest/internal/backfill"
)

const jobColumns = `job_id::text, symbols, timeframe, range_start, range_end, status, bars_processed, bars_total,
	failed_symbols, error, started_at, completed_at, chunks_total, chunks_completed, data_kind, callback_url,
	symbol_results::text`

func scanJob(row pgx.CollectableRow) (backfill.JobRow, error) {
	var j backfill.JobRow
	err := row.Scan(&j.JobID, &j.Symbols, &j.Timeframe, &j.RangeStart, &j.RangeEnd, &j.Status, &j.BarsProcessed, &j.BarsTotal,
		&j.FailedSymbols, &j.Error, &j.StartedAt, &j.CompletedAt, &j.ChunksTotal, &j.ChunksCompleted, &j.DataKind, &j.CallbackURL,
		&j.SymbolResults)
	return j, err
}

// jobUUID accepts what asyncpg accepts: 32 hexadecimal digits with hyphens anywhere. PostgreSQL's own
// rule differs, which would turn some malformed ids into "not found".
func jobUUID(s string) (string, error) {
	digits := strings.ReplaceAll(s, "-", "")
	if _, err := hex.DecodeString(digits); err != nil || len(digits) != 32 || len(s) > 36 {
		return "", fmt.Errorf("invalid UUID %q", s)
	}
	return digits, nil
}

const insertJob = `INSERT INTO ingest.backfill_jobs
	(job_id, symbols, timeframe, range_start, range_end, status, data_kind, callback_url)
	VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8)`

func insertJobArgs(j backfill.NewJob) []any {
	return []any{j.JobID, textArray(j.Symbols), j.Timeframe, j.RangeStart, j.RangeEnd, int16(backfill.StatusQueued), j.DataKind, j.CallbackURL}
}

// InsertJob stores a new job.
func (s *Store) InsertJob(ctx context.Context, j backfill.NewJob) error {
	_, err := exec(ctx, s.pool, insertJob, insertJobArgs(j)...)
	return err
}

// InsertSelfServeJob stores a job unless a queued or running one already lists symbol. The check and
// the insert are serialized per symbol.
func (s *Store) InsertSelfServeJob(ctx context.Context, symbol string, j backfill.NewJob) (inserted bool, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := exec(ctx, tx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "backfill:"+symbol); err != nil {
			return err
		}
		active, err := first(ctx, tx, pgx.RowTo[int32], `SELECT 1 FROM ingest.backfill_jobs
			WHERE $1 = ANY(symbols) AND status = ANY($2::int[]) LIMIT 1`,
			symbol, []int32{int32(backfill.StatusQueued), int32(backfill.StatusRunning)})
		if err != nil || active != nil {
			return err
		}
		inserted = true
		_, err = exec(ctx, tx, insertJob, insertJobArgs(j)...)
		return err
	})
	return inserted && err == nil, err
}

// UpdateJob writes the set fields. Column names come from this function alone (INGEST-2).
func (s *Store) UpdateJob(ctx context.Context, jobID string, u backfill.JobUpdate) error {
	id, err := jobUUID(jobID)
	if err != nil {
		return err
	}
	var sets []string
	var args []any
	set := func(column string, v any) {
		args = append(args, v)
		sets = append(sets, fmt.Sprintf("%s = $%d", column, len(args)))
	}
	if u.Status != nil {
		set("status", int16(*u.Status))
	}
	if u.BarsProcessed != nil {
		set("bars_processed", *u.BarsProcessed)
	}
	if u.BarsTotal != nil {
		set("bars_total", *u.BarsTotal)
	}
	if u.ChunksTotal != nil {
		set("chunks_total", *u.ChunksTotal)
	}
	if u.ChunksCompleted != nil {
		set("chunks_completed", *u.ChunksCompleted)
	}
	if u.FailedSymbols != nil {
		set("failed_symbols", textArray(*u.FailedSymbols))
	}
	if u.Error != nil {
		set("error", *u.Error)
	}
	if u.StartedAt != nil {
		set("started_at", *u.StartedAt)
	}
	if u.CompletedAt != nil {
		set("completed_at", *u.CompletedAt)
	}
	if u.SymbolResults != nil {
		args = append(args, *u.SymbolResults)
		sets = append(sets, fmt.Sprintf("symbol_results = $%d::text::jsonb", len(args)))
	}
	if len(sets) == 0 {
		return nil
	}
	args = append(args, id)
	_, err = exec(ctx, s.pool, fmt.Sprintf("UPDATE ingest.backfill_jobs SET %s WHERE job_id = $%d::uuid", strings.Join(sets, ", "), len(args)), args...)
	return err
}

// Job returns nil when the job does not exist.
func (s *Store) Job(ctx context.Context, jobID string) (*backfill.JobRow, error) {
	id, err := jobUUID(jobID)
	if err != nil {
		return nil, err
	}
	return first(ctx, s.pool, scanJob, `SELECT `+jobColumns+` FROM ingest.backfill_jobs WHERE job_id = $1::uuid`, id)
}

// ListJobs returns the newest jobs first; a zero status or an empty symbol does not narrow.
func (s *Store) ListJobs(ctx context.Context, status backfill.Status, symbol string, limit int32, offset string) ([]backfill.JobRow, error) {
	var conditions []string
	var args []any
	where := func(format string, v any) {
		args = append(args, v)
		conditions = append(conditions, fmt.Sprintf(format, len(args)))
	}
	if status != 0 {
		if status != backfill.Status(int16(status)) {
			return nil, fmt.Errorf("status_filter %d is out of int16 range", status)
		}
		where("status = $%d", int16(status))
	}
	if symbol != "" {
		where("$%d = ANY(symbols)", symbol)
	}
	filter := ""
	if len(conditions) > 0 {
		filter = " WHERE " + strings.Join(conditions, " AND ")
	}
	args = append(args, limit, offset)
	return all(ctx, s.pool, scanJob, fmt.Sprintf(`SELECT %s FROM ingest.backfill_jobs%s ORDER BY created_at DESC LIMIT $%d OFFSET $%d::text::bigint`,
		jobColumns, filter, len(args)-1, len(args)), args...)
}

// ReconcileInterrupted fails the jobs a previous process left queued or running and counts them.
func (s *Store) ReconcileInterrupted(ctx context.Context) (int64, error) {
	return exec(ctx, s.pool, `UPDATE ingest.backfill_jobs SET status = $1, error = $2, completed_at = NOW()
		WHERE status IN ($3, $4)`,
		int16(backfill.StatusFailed), "interrupted by restart", int16(backfill.StatusRunning), int16(backfill.StatusQueued))
}

// WebhookCandidates returns finished jobs whose callback was never handed off, oldest first.
func (s *Store) WebhookCandidates(ctx context.Context, limit int) ([]backfill.JobRow, error) {
	finished := []int16{int16(backfill.StatusCompleted), int16(backfill.StatusPartial), int16(backfill.StatusFailed), int16(backfill.StatusCanceled)}
	return all(ctx, s.pool, scanJob, `SELECT `+jobColumns+` FROM ingest.backfill_jobs
		WHERE callback_url IS NOT NULL AND status = ANY($1::smallint[])
		  AND webhook_enqueued_at IS NULL AND webhook_rejected_at IS NULL
		ORDER BY completed_at, created_at LIMIT $2`, finished, limit)
}

// MarkWebhookEnqueued and MarkWebhookRejected close the job's hand-off for good; false means another
// marker was already set.
func (s *Store) MarkWebhookEnqueued(ctx context.Context, jobID string) (bool, error) {
	return s.markWebhook(ctx, "webhook_enqueued_at", jobID)
}

func (s *Store) MarkWebhookRejected(ctx context.Context, jobID string) (bool, error) {
	return s.markWebhook(ctx, "webhook_rejected_at", jobID)
}

func (s *Store) markWebhook(ctx context.Context, column, jobID string) (bool, error) {
	n, err := exec(ctx, s.pool, `UPDATE ingest.backfill_jobs SET `+column+` = NOW()
		WHERE job_id = $1::uuid AND webhook_enqueued_at IS NULL AND webhook_rejected_at IS NULL`, jobID)
	return n == 1, err
}
