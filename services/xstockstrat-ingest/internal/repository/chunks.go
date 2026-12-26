package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/xstockstrat/ingest/internal/backfill"
)

// Chunk statuses share BackfillStatus numbers; QUEUED means pending.
const (
	chunkPending   = int16(backfill.StatusQueued)
	chunkRunning   = int16(backfill.StatusRunning)
	chunkCompleted = int16(backfill.StatusCompleted)
	chunkFailed    = int16(backfill.StatusFailed)
)

// InsertChunks stores the plan as pending chunks, one statement each: a failure leaves the earlier ones.
func (s *Store) InsertChunks(ctx context.Context, jobID string, chunks []backfill.Chunk) error {
	for _, c := range chunks {
		if _, err := exec(ctx, s.pool, `INSERT INTO ingest.backfill_chunks (job_id, symbols, range_start, range_end, status)
			VALUES ($1::uuid, $2, $3, $4, $5)`, jobID, textArray(c.Symbols), c.Start, c.End, chunkPending); err != nil {
			return err
		}
	}
	return nil
}

// IncompleteChunks returns the job's chunks that are not completed, by range start. One still marked
// running was being fetched when a previous process stopped.
func (s *Store) IncompleteChunks(ctx context.Context, jobID string) ([]backfill.Chunk, error) {
	return all(ctx, s.pool, func(row pgx.CollectableRow) (c backfill.Chunk, err error) {
		err = row.Scan(&c.ID, &c.Symbols, &c.Start, &c.End)
		return c, err
	}, `SELECT chunk_id::text, symbols, range_start, range_end FROM ingest.backfill_chunks
		WHERE job_id = $1::uuid AND status <> $2 ORDER BY range_start`, jobID, chunkCompleted)
}

func (s *Store) MarkChunkRunning(ctx context.Context, chunkID string) error {
	_, err := exec(ctx, s.pool, `UPDATE ingest.backfill_chunks
		SET status = $1, attempt_count = attempt_count + 1, started_at = NOW() WHERE chunk_id = $2::uuid`, chunkRunning, chunkID)
	return err
}

func (s *Store) MarkChunkCompleted(ctx context.Context, chunkID string, bars int64) error {
	_, err := exec(ctx, s.pool, `UPDATE ingest.backfill_chunks
		SET status = $1, bars_written = $2, completed_at = NOW() WHERE chunk_id = $3::uuid`, chunkCompleted, bars, chunkID)
	return err
}

func (s *Store) MarkChunkFailed(ctx context.Context, chunkID, reason string) error {
	_, err := exec(ctx, s.pool, `UPDATE ingest.backfill_chunks
		SET status = $1, error = $2, completed_at = NOW() WHERE chunk_id = $3::uuid`, chunkFailed, reason, chunkID)
	return err
}

// JobsWithIncompleteChunks names every job, finished ones included, that still has work to resume.
func (s *Store) JobsWithIncompleteChunks(ctx context.Context) ([]string, error) {
	return all(ctx, s.pool, pgx.RowTo[string], `SELECT DISTINCT job_id::text FROM ingest.backfill_chunks WHERE status <> $1`, chunkCompleted)
}

// JobSymbols returns the distinct symbols of the job's chunks, in the database's collation order.
func (s *Store) JobSymbols(ctx context.Context, jobID string) ([]string, error) {
	return all(ctx, s.pool, pgx.RowTo[string], `SELECT DISTINCT unnest(symbols) AS symbol FROM ingest.backfill_chunks
		WHERE job_id = $1::uuid ORDER BY symbol`, jobID)
}
