package backfill

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/xstockstrat/contracts/gen/go/common/v1"
	ingestv1 "github.com/xstockstrat/contracts/gen/go/ingest/v1"
	marketdatav1 "github.com/xstockstrat/contracts/gen/go/marketdata/v1"
	"github.com/xstockstrat/ingest/internal/lifecycle"
	"github.com/xstockstrat/ingest/internal/middleware"
	"github.com/xstockstrat/ingest/internal/pycompat"
	"github.com/xstockstrat/ingest/internal/telemetry"
)

// Reserved symbol_results keys beside the chunk ids. Resume verifies coverage only when gapsOnlyKey is
// present, so a GAPS_ONLY job stores it before its first chunk (INGEST-14).
const (
	fundamentalsKey = "fundamentals"
	gapsOnlyKey     = "gaps_only"
)

// headProbe is how far before a first gap the store must hold a bar for that gap to count as missing: a
// fixed invariant, aligned with backfill.self_serve_max_range_days, not a config key.
const headProbe = 730 * day

const defaultRange = 365 * day

// Store persists jobs and their chunks.
type Store interface {
	UpdateJob(ctx context.Context, jobID string, u JobUpdate) error
	Job(ctx context.Context, jobID string) (*JobRow, error)
	InsertChunks(ctx context.Context, jobID string, chunks []Chunk) error
	IncompleteChunks(ctx context.Context, jobID string) ([]Chunk, error)
	MarkChunkRunning(ctx context.Context, chunkID string) error
	MarkChunkCompleted(ctx context.Context, chunkID string, bars int64) error
	MarkChunkFailed(ctx context.Context, chunkID, reason string) error
	JobsWithIncompleteChunks(ctx context.Context) ([]string, error)
	JobSymbols(ctx context.Context, jobID string) ([]string, error)
}

// Marketdata is the part of the marketdata service that fetches history.
type Marketdata interface {
	BackfillBars(ctx context.Context, in *marketdatav1.BackfillBarsRequest, opts ...grpc.CallOption) (*marketdatav1.BackfillBarsResponse, error)
	BackfillFundamentals(ctx context.Context, in *marketdatav1.BackfillFundamentalsRequest, opts ...grpc.CallOption) (*marketdatav1.BackfillFundamentalsResponse, error)
	GetDataCoverage(ctx context.Context, in *marketdatav1.GetDataCoverageRequest, opts ...grpc.CallOption) (*marketdatav1.GetDataCoverageResponse, error)
}

// Limits are the live config values, read per use.
type Limits interface {
	BackfillMaxConcurrentJobs() int
	BackfillRetryOnFailure() bool
	BackfillMaxRetryAttempts() int
	BackfillChunkMaxBars() int
	BackfillChunkWindowDays() int
	BackfillMaxConcurrentChunks() int
	OnChange(fn func(namespace, version string))
}

// Engine runs backfill jobs in the background of one process.
type Engine struct {
	life       context.Context
	store      Store
	marketdata Marketdata
	ledger     Ledger
	notify     Notify
	limits     Limits
	finished   func()

	slots    *Limiter
	canceled cancelSet
	running  sync.WaitGroup
}

// NewEngine returns an engine whose work ends with life. finished is called after every terminal status
// write.
func NewEngine(life context.Context, store Store, md Marketdata, ledger Ledger, notify Notify, limits Limits, finished func()) *Engine {
	e := &Engine{life: life, store: store, marketdata: md, ledger: ledger, notify: notify, limits: limits, finished: finished}
	e.slots = NewLimiter(limits.BackfillMaxConcurrentJobs)
	limits.OnChange(func(string, string) { e.slots.Wake() })
	return e
}

// Wait blocks until no job, resume or chunk is running.
func (e *Engine) Wait() { e.running.Wait() }

// Start announces a stored QUEUED job and runs it in the background. When the request ends before the
// announcement returns, the job is left QUEUED and lifecycle.ErrStopped is returned.
func (e *Engine) Start(ctx context.Context, job NewJob, req *ingestv1.TriggerBackfillRequest) error {
	if err := e.emit(ctx, "ingest.backfill.queued", job.JobID, map[string]any{
		"symbols": AnyList(job.Symbols), "timeframe": job.Timeframe, "data_kind": job.DataKind,
	}); err != nil {
		return err
	}
	jobCtx := lifecycle.JobContext(e.life, ctx)
	e.running.Go(func() { e.run(jobCtx, job.JobID, req) })
	return nil
}

// Cancel stores and announces a cancellation. The runner must see it before the CANCELED row exists.
func (e *Engine) Cancel(ctx context.Context, jobID string) error {
	e.canceled.add(jobID)
	if err := e.finish(ctx, jobID, JobUpdate{Status: new(StatusCanceled), CompletedAt: new(time.Now())}); err != nil {
		return err
	}
	return e.emit(ctx, "ingest.backfill.canceled", jobID, map[string]any{"canceled": true})
}

// Resume re-drives every job that still has a chunk that is not completed and returns how many there are.
// Resumed jobs do not take a job slot.
func (e *Engine) Resume(ctx context.Context) (int, error) {
	ids, err := e.store.JobsWithIncompleteChunks(ctx)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		e.running.Go(func() { _ = e.resumeJob(id) })
	}
	return len(ids), nil
}

// finish writes a terminal status and wakes the webhook hand-off.
func (e *Engine) finish(ctx context.Context, jobID string, u JobUpdate) error {
	if err := e.store.UpdateJob(ctx, jobID, u); err != nil {
		return err
	}
	e.finished()
	return nil
}

func (e *Engine) run(ctx context.Context, jobID string, req *ingestv1.TriggerBackfillRequest) {
	err := lifecycle.Guard(ctx, func() error { return e.attempt(ctx, jobID, req) })
	if err == nil || errors.Is(err, lifecycle.ErrStopped) {
		return
	}
	if e.canceled.take(jobID) {
		slog.InfoContext(ctx, fmt.Sprintf("backfill job %s canceled; not marking failed: %s", jobID, err))
		return
	}
	slog.ErrorContext(ctx, fmt.Sprintf("backfill job %s failed: %s", jobID, err))
	reason, detail := err.Error(), failureDetail(err)
	err = lifecycle.Guard(ctx, func() error {
		if err := e.finish(ctx, jobID, JobUpdate{Status: new(StatusFailed), Error: &reason, CompletedAt: new(time.Now())}); err != nil {
			return err
		}
		if err := e.emit(ctx, "ingest.backfill.failed", jobID, map[string]any{"error": reason}); err != nil {
			return err
		}
		return e.alert(ctx, jobID, StatusFailed, req.GetSymbols(), reason, detail)
	})
	if err != nil && !errors.Is(err, lifecycle.ErrStopped) {
		slog.ErrorContext(ctx, fmt.Sprintf("backfill job %s could not be marked failed: %s", jobID, err))
	}
}

// attempt holds a job slot only while it runs: the FAILED write of run happens after the release.
func (e *Engine) attempt(ctx context.Context, jobID string, req *ingestv1.TriggerBackfillRequest) error {
	if err := e.slots.Acquire(ctx); err != nil {
		return err
	}
	defer e.slots.Release()
	if e.canceled.take(jobID) {
		slog.InfoContext(ctx, fmt.Sprintf("backfill job %s canceled while queued; not starting", jobID))
		return nil
	}
	if err := e.store.UpdateJob(ctx, jobID, JobUpdate{Status: new(StatusRunning), StartedAt: new(time.Now())}); err != nil {
		return err
	}
	if err := e.emit(ctx, "ingest.backfill.running", jobID, map[string]any{"symbols": AnyList(req.GetSymbols())}); err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("backfill job %s running symbols=%s", jobID, pycompat.ReprList(req.GetSymbols())))
	if req.GetDataKind() == ingestv1.BackfillDataKind_BACKFILL_DATA_KIND_FUNDAMENTALS {
		return e.fundamentals(ctx, jobID, req)
	}
	return e.bars(ctx, jobID, req)
}

// fundamentals is one marketdata call for all symbols; there are no bars to plan chunks from.
func (e *Engine) fundamentals(ctx context.Context, jobID string, req *ingestv1.TriggerBackfillRequest) error {
	resp, err := e.marketdata.BackfillFundamentals(ctx, &marketdatav1.BackfillFundamentalsRequest{
		Symbols: req.GetSymbols(), Range: present(req.GetRange()), Overwrite: req.GetOverwrite(),
	})
	if err != nil {
		return err
	}
	failed := resp.GetFailedSymbols()
	entries := newSymbolEntries()
	entries.recordResponse(req.GetSymbols(), resp)
	if e.canceled.take(jobID) {
		slog.InfoContext(ctx, fmt.Sprintf("fundamentals backfill job %s canceled mid-run; not finalizing", jobID))
		return nil
	}
	final := StatusCompleted
	if len(failed) > 0 {
		final = StatusPartial
	}
	results := pycompat.NewObject()
	results.Set(fundamentalsKey, entries.Object)
	if err := e.finish(ctx, jobID, JobUpdate{
		Status:        &final,
		BarsProcessed: new(resp.GetPeriodsWritten()), // reused as periods written
		FailedSymbols: &failed,
		CompletedAt:   new(time.Now()),
		SymbolResults: new(pycompat.EncodeJSON(results)),
	}); err != nil {
		return err
	}
	if err := e.emit(ctx, "ingest.backfill.completed", jobID, map[string]any{
		"periods_written": resp.GetPeriodsWritten(), "failed_symbols": AnyList(failed), "data_kind": KindFundamentals,
	}); err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("fundamentals backfill job %s completed: %d periods, %d failed symbols", jobID, resp.GetPeriodsWritten(), len(failed)))
	return nil
}

// unit is a range to fetch for a set of symbols, before chunk planning.
type unit struct {
	symbols    []string
	start, end time.Time
}

// workRanges is the whole request in FULL mode. In GAPS_ONLY mode it is each symbol's missing ranges,
// merged while a merged range spans at most one chunk window.
func (e *Engine) workRanges(ctx context.Context, req *ingestv1.TriggerBackfillRequest, timeframe commonv1.Timeframe) ([]unit, error) {
	end, err := timeOr(req.GetRange().GetEnd(), time.Now())
	if err != nil {
		return nil, err
	}
	start, err := timeOr(req.GetRange().GetStart(), end.Add(-defaultRange))
	if err != nil {
		return nil, err
	}
	if req.GetFillMode() != ingestv1.FillMode_FILL_MODE_GAPS_ONLY {
		return []unit{{req.GetSymbols(), start, end}}, nil
	}
	window := time.Duration(min(e.limits.BackfillChunkWindowDays(), maxDurationDays)) * day
	var units []unit
	for _, symbol := range req.GetSymbols() {
		coverage, err := e.coverage(ctx, symbol, timeframe, req.GetRange())
		if err != nil {
			return nil, err
		}
		first := len(units)
		for _, gap := range coverage.GetGaps() {
			gapStart, err := timeOr(gap.GetStart(), start)
			if err != nil {
				return nil, err
			}
			gapEnd, err := timeOr(gap.GetEnd(), end)
			if err != nil {
				return nil, err
			}
			if last := len(units) - 1; last >= first && gapEnd.Sub(units[last].start) <= window {
				units[last].end = gapEnd
				continue
			}
			units = append(units, unit{[]string{symbol}, gapStart, gapEnd})
		}
	}
	return units, nil
}

// maxDurationDays keeps a window in days inside time.Duration.
const maxDurationDays = 100_000

func timeOr(ts *timestamppb.Timestamp, def time.Time) (time.Time, error) {
	t, err := Time(ts)
	if err != nil || t == nil {
		return def, err
	}
	return *t, nil
}

func (e *Engine) coverage(ctx context.Context, symbol string, timeframe commonv1.Timeframe, r *commonv1.TimeRange) (*marketdatav1.GetDataCoverageResponse, error) {
	return e.marketdata.GetDataCoverage(ctx, &marketdatav1.GetDataCoverageRequest{Symbol: symbol, Timeframe: timeframe, Range: present(r)})
}

// present sends an absent range as an empty one, as every caller of these RPCs always has.
func present(r *commonv1.TimeRange) *commonv1.TimeRange {
	if r == nil {
		return &commonv1.TimeRange{}
	}
	return r
}

// bars plans the job into stored chunks, runs them and sets the final status.
func (e *Engine) bars(ctx context.Context, jobID string, req *ingestv1.TriggerBackfillRequest) error {
	timeframe := CanonicalTimeframe(req)
	windowDays, maxBars := e.limits.BackfillChunkWindowDays(), e.limits.BackfillChunkMaxBars()
	units, err := e.workRanges(ctx, req, timeframeEnums[timeframe])
	if err != nil {
		return err
	}
	var planned []Chunk
	for _, u := range units {
		planned = append(planned, PlanChunks(u.symbols, u.start, u.end, windowDays, maxBars)...)
	}
	if len(planned) == 0 {
		if err := e.finish(ctx, jobID, JobUpdate{
			Status: new(StatusCompleted), ChunksTotal: new(0), ChunksCompleted: new(0), CompletedAt: new(time.Now()),
		}); err != nil {
			return err
		}
		if err := e.emit(ctx, "ingest.backfill.completed", jobID, map[string]any{"bars_written": 0, "failed_symbols": []any{}, "chunks_total": 0}); err != nil {
			return err
		}
		slog.InfoContext(ctx, fmt.Sprintf("backfill job %s completed with no chunks (nothing to fetch)", jobID))
		return nil
	}

	gapsOnly := req.GetFillMode() == ingestv1.FillMode_FILL_MODE_GAPS_ONLY
	update := JobUpdate{ChunksTotal: new(len(planned)), BarsTotal: new(EstimateBars(planned))}
	results := pycompat.NewObject()
	if gapsOnly {
		results.Set(gapsOnlyKey, pycompat.NewObject())
		update.SymbolResults = new(pycompat.EncodeJSON(results))
	}
	if err := e.store.InsertChunks(ctx, jobID, planned); err != nil {
		return err
	}
	if err := e.store.UpdateJob(ctx, jobID, update); err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("backfill job %s planned %d chunk(s)", jobID, len(planned)))

	chunks, err := e.store.IncompleteChunks(ctx, jobID)
	if err != nil {
		return err
	}
	r := &chunkRun{engine: e, jobID: jobID, timeframe: timeframe, overwrite: req.GetOverwrite(), results: results, failedSymbols: map[string]struct{}{}}
	if err := r.run(ctx, chunks); err != nil {
		return err
	}
	if gapsOnly {
		symbols := map[string]struct{}{}
		for _, c := range planned {
			for _, s := range c.Symbols {
				symbols[s] = struct{}{}
			}
		}
		if err := r.verify(ctx, slices.Sorted(maps.Keys(symbols)), req.GetRange()); err != nil {
			return err
		}
	}
	return r.finalize(ctx, len(planned))
}

// resumeJob continues a job a previous process left unfinished, with its own trace id and no user
// identity. The error is logged and counted here; it is returned for the caller to see it too.
func (e *Engine) resumeJob(jobID string) error {
	ctx := metadata.AppendToOutgoingContext(e.life, middleware.HeaderTraceID, uuid.NewString())
	err := lifecycle.Guard(ctx, func() error { return e.resume(ctx, jobID) })
	if err != nil && !errors.Is(err, lifecycle.ErrStopped) {
		slog.ErrorContext(ctx, "_resume_job failed job="+jobID, "error", err)
		telemetry.RecordBackfillJobFailed(ctx)
	}
	return err
}

func (e *Engine) resume(ctx context.Context, jobID string) error {
	row, err := e.store.Job(ctx, jobID)
	if err != nil || row == nil {
		return err
	}
	if row.Status == StatusCanceled {
		slog.InfoContext(ctx, fmt.Sprintf("skipping resume of canceled job %s", jobID))
		return nil
	}
	timeframe := rowTimeframe(row.Timeframe)
	if timeframe == "" {
		timeframe = ServableTimeframe
	}
	if err := e.store.UpdateJob(ctx, jobID, JobUpdate{Status: new(StatusRunning)}); err != nil {
		return err
	}
	chunks, err := e.store.IncompleteChunks(ctx, jobID)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("resuming backfill job %s with %d incomplete chunk(s)", jobID, len(chunks)))
	stored := ""
	if row.SymbolResults != nil {
		stored = *row.SymbolResults
	}
	results, err := decodeResults(stored)
	if err != nil {
		return err
	}
	r := &chunkRun{engine: e, jobID: jobID, timeframe: timeframe, results: results, failedSymbols: map[string]struct{}{}}
	if err := r.run(ctx, chunks); err != nil {
		return err
	}
	if r.results.Has(gapsOnlyKey) {
		symbols, err := e.store.JobSymbols(ctx, jobID)
		if err != nil {
			return err
		}
		slices.Sort(symbols)
		if err := r.verify(ctx, symbols, jobRange(row)); err != nil {
			return err
		}
	}
	return r.finalize(ctx, len(chunks))
}

// chunkRun is the state of one pass over a job's chunks.
type chunkRun struct {
	engine    *Engine
	jobID     string
	timeframe string
	overwrite bool

	// mu also spans the writes that store the state, so a later total never lands before an earlier one.
	mu            sync.Mutex
	bars          int64
	done          int
	failed        int
	failedSymbols map[string]struct{}
	incomplete    []string
	results       *pycompat.Object // symbol_results: chunk id -> entries
}

// run fetches the chunks in plan order, several at a time, and returns at the first chunk error while
// the other workers go on.
func (r *chunkRun) run(ctx context.Context, chunks []Chunk) error {
	// Checked once, before any fetch: a cancellation that arrives later does not stop these chunks.
	if r.engine.canceled.has(r.jobID) || len(chunks) == 0 {
		return nil
	}
	retries := 0
	if r.engine.limits.BackfillRetryOnFailure() {
		retries = r.engine.limits.BackfillMaxRetryAttempts()
	}
	queue := make(chan Chunk, len(chunks))
	for _, c := range chunks {
		queue <- c
	}
	close(queue)
	outcomes := make(chan error, len(chunks))
	for range min(r.engine.limits.BackfillMaxConcurrentChunks(), len(chunks)) {
		r.engine.running.Go(func() {
			for c := range queue {
				outcomes <- lifecycle.Guard(ctx, func() error { return r.chunk(ctx, c, retries) })
			}
		})
	}
	for range chunks {
		if err := <-outcomes; err != nil {
			return err
		}
	}
	return nil
}

// chunk fetches one chunk, retrying its failed symbols after 2, 4, 8, … seconds.
func (r *chunkRun) chunk(ctx context.Context, c Chunk, retries int) error {
	e := r.engine
	if err := e.store.MarkChunkRunning(ctx, c.ID); err != nil {
		return err
	}
	remaining, failed := c.Symbols, []string(nil)
	entries := newSymbolEntries()
	var bars int64
	var lastErr error
	for attempt := 0; ; {
		var resp *marketdatav1.BackfillBarsResponse
		resp, lastErr = e.marketdata.BackfillBars(ctx, &marketdatav1.BackfillBarsRequest{
			Symbols:           remaining,
			Timeframe:         r.timeframe, //nolint:staticcheck // still sent beside the enum
			TimeframeEnum:     timeframeEnums[r.timeframe],
			Range:             &commonv1.TimeRange{Start: timestamppb.New(c.Start), End: timestamppb.New(c.End)},
			OverwriteExisting: r.overwrite,
		})
		if ctx.Err() != nil {
			return lifecycle.ErrStopped
		}
		if lastErr != nil {
			failed = remaining
			entries.recordError(remaining, lastErr)
			if status.Code(lastErr) == codes.InvalidArgument {
				attempt = retries // a permanent refusal: a retry cannot succeed
			}
		} else {
			bars += resp.GetBarsWritten()
			failed = resp.GetFailedSymbols()
			entries.recordResponse(remaining, resp)
		}
		if len(failed) == 0 || attempt >= retries {
			break
		}
		attempt++
		select {
		case <-ctx.Done():
			return lifecycle.ErrStopped
		case <-time.After(time.Second << min(attempt, 30)):
		}
		remaining = failed
	}
	return r.record(ctx, c, entries, bars, failed, lastErr)
}

func (r *chunkRun) record(ctx context.Context, c Chunk, entries symbolEntries, bars int64, failed []string, lastErr error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if lastErr != nil && bars == 0 {
		if err := r.engine.store.MarkChunkFailed(ctx, c.ID, lastErr.Error()); err != nil {
			return err
		}
		r.failed++
		failed = c.Symbols
		entries = newSymbolEntries()
		entries.recordError(c.Symbols, lastErr)
		slog.WarnContext(ctx, fmt.Sprintf("backfill job %s chunk %s failed: %s", r.jobID, c.ID, lastErr))
	} else {
		if err := r.engine.store.MarkChunkCompleted(ctx, c.ID, bars); err != nil {
			return err
		}
		r.done++
		r.bars += bars
	}
	for _, s := range failed {
		r.failedSymbols[s] = struct{}{}
	}
	r.results.Set(c.ID, entries.Object)
	return r.engine.store.UpdateJob(ctx, r.jobID, JobUpdate{
		BarsProcessed: new(r.bars), ChunksCompleted: new(r.done), SymbolResults: new(pycompat.EncodeJSON(r.results)),
	})
}

// verify re-reads the coverage of a GAPS_ONLY job and marks the symbols whose sessions are still
// missing.
func (r *chunkRun) verify(ctx context.Context, symbols []string, window *commonv1.TimeRange) error {
	if r.engine.canceled.has(r.jobID) {
		return nil
	}
	merged, err := mergeResults(r.results)
	if err != nil {
		return err
	}
	skipped := map[string]bool{}
	for _, m := range merged {
		skipped[m.GetSymbol()] = m.GetOutcome() == outcomeSkipped
	}
	entries, incomplete := newSymbolEntries(), pycompat.NewObject()
	for _, symbol := range symbols {
		if skipped[symbol] {
			continue
		}
		if r.engine.canceled.has(r.jobID) {
			return nil
		}
		missing, err := r.missing(ctx, symbol, window)
		if ctx.Err() != nil {
			return lifecycle.ErrStopped
		}
		if err != nil {
			entries.set(symbol, outcomeFailed, "coverage verify failed: "+err.Error())
			r.failedSymbols[symbol] = struct{}{}
			continue
		}
		if len(missing) == 0 {
			continue
		}
		reason, err := missingSessions(missing)
		if err != nil {
			return err
		}
		entries.set(symbol, outcomeIncomplete, reason)
		incomplete.Set(symbol, reason)
		r.incomplete = append(r.incomplete, symbol)
	}
	r.results.Set(gapsOnlyKey, entries.Object)
	if err := r.engine.store.UpdateJob(ctx, r.jobID, JobUpdate{SymbolResults: new(pycompat.EncodeJSON(r.results))}); err != nil {
		return err
	}
	if incomplete.Len() > 0 {
		slog.WarnContext(ctx, fmt.Sprintf("backfill job %s incomplete: %s", r.jobID, pycompat.ReprValue(incomplete)))
	}
	return nil
}

// missing returns the gaps that count: every gap after the first, and the first when the store holds a
// bar in the headProbe before it (otherwise the symbol may not have been listed yet).
func (r *chunkRun) missing(ctx context.Context, symbol string, window *commonv1.TimeRange) ([]*commonv1.TimeRange, error) {
	timeframe := timeframeEnums[r.timeframe]
	coverage, err := r.engine.coverage(ctx, symbol, timeframe, window)
	if err != nil {
		return nil, err
	}
	gaps := coverage.GetGaps()
	if len(gaps) == 0 {
		return nil, nil
	}
	start, err := requiredTime(gaps[0].GetStart())
	if err != nil {
		return nil, err
	}
	before, err := r.engine.coverage(ctx, symbol, timeframe, &commonv1.TimeRange{Start: timestamppb.New(start.Add(-headProbe)), End: gaps[0].GetStart()})
	if err != nil {
		return nil, err
	}
	if before.GetBarsTotal() > 0 {
		return gaps, nil
	}
	return gaps[1:], nil
}

func missingSessions(gaps []*commonv1.TimeRange) (string, error) {
	text := "missing sessions "
	for i, gap := range gaps {
		start, err := requiredTime(gap.GetStart())
		if err != nil {
			return "", err
		}
		end, err := requiredTime(gap.GetEnd())
		if err != nil {
			return "", err
		}
		if i > 0 {
			text += "; "
		}
		text += start.Format(time.DateOnly) + ".." + end.Format(time.DateOnly)
	}
	return text, nil
}

func requiredTime(ts *timestamppb.Timestamp) (time.Time, error) {
	t, err := Time(ts)
	if err == nil && t == nil {
		err = errors.New("a coverage gap has no start or end")
	}
	if err != nil {
		return time.Time{}, err
	}
	return *t, nil
}

// finalize sets the job's terminal status, unless a cancellation already did.
func (r *chunkRun) finalize(ctx context.Context, total int) error {
	e := r.engine
	if e.canceled.take(r.jobID) {
		return nil
	}
	failedSymbols := slices.Sorted(maps.Keys(r.failedSymbols))
	failedWork := len(failedSymbols) > 0 || r.failed > 0
	final := StatusCompleted
	switch {
	case r.failed > 0 && r.done == 0:
		final = StatusFailed
	case failedWork || len(r.incomplete) > 0:
		final = StatusPartial
	}
	if err := e.finish(ctx, r.jobID, JobUpdate{
		Status: &final, BarsProcessed: &r.bars, ChunksCompleted: &r.done, FailedSymbols: &failedSymbols, CompletedAt: new(time.Now()),
	}); err != nil {
		return err
	}

	if final == StatusFailed {
		if err := e.emit(ctx, "ingest.backfill.failed", r.jobID, map[string]any{"error": "all chunks failed", "failed_symbols": AnyList(failedSymbols)}); err != nil {
			return err
		}
		const reason = "all backfill chunks failed"
		if err := e.alert(ctx, r.jobID, final, failedSymbols, reason, reason); err != nil {
			return err
		}
		slog.ErrorContext(ctx, fmt.Sprintf("backfill job %s failed: all chunk(s) errored", r.jobID))
		return nil
	}

	if err := e.emit(ctx, "ingest.backfill.completed", r.jobID, map[string]any{
		"bars_written": r.bars, "failed_symbols": AnyList(failedSymbols), "incomplete_symbols": AnyList(r.incomplete),
	}); err != nil {
		return err
	}
	label := "completed"
	if final == StatusPartial {
		label = "partial"
	}
	// A job that is only incomplete raises no alert: the vendor lacks the data, so every retry repeats it.
	if final == StatusPartial && failedWork {
		const reason = "some chunks/symbols failed to backfill"
		if err := e.alert(ctx, r.jobID, final, failedSymbols, reason, reason); err != nil {
			return err
		}
	}
	slog.InfoContext(ctx, fmt.Sprintf("backfill job %s %s bars=%d chunks=%d/%d", r.jobID, label, r.bars, r.done, total))
	return nil
}
