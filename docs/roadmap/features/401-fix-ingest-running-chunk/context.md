# Context: fix-ingest-running-chunk

**Feature**: `docs/roadmap/features/401-fix-ingest-running-chunk/feature.md`
**Product Spec**: `docs/roadmap/features/401-fix-ingest-running-chunk/product-spec.md`

---

## Session 2026-12-26 — triage and fix

- **Order**: each fix has its own pull request into `main-dev`. The owner first wanted them after the config port, then
  on 2026-12-26: "merge them when green".
- **Track**: C. The report is SEV-2, but production is not covered: merging to `main` stays the owner's decision.
- **Phases skipped**: no recon or implementation spec, although the rubric says `quick` for SEV-2: one service, a confirmed
  cause, two `WHERE` clauses.
- **Choice**: the two resume queries select every chunk that is not COMPLETED. The report suggested resetting RUNNING chunks
  to PENDING in the boot reconcile. That was built first and dropped: it adds a table write to every start and changes the
  lock behavior `TestHandoffLoopStartsAfterResume` relies on, for the same result.
- **Old jobs are included**: the first start after this change also fetches chunks that earlier restarts left RUNNING, in
  jobs that ended COMPLETED or FAILED. Of the 100 newest jobs on staging one qualifies (0 of 2 chunks, 2026-12-01).
- **What that first start can show**: such a job goes back to RUNNING, its counters then count the refetched chunks only, and it
  ends FAILED with an alert if they all fail. Both are the open findings listed under Out of Scope.
- **Fetching twice is safe**: marketdata upserts bars, and a chunk is marked COMPLETED only after its fetch.
- **RED**: `TestChunkLifecycle`, `TestBootFetchesTheChunkLeftRunning` and the `cancel_and_restart` transcript fail on the old
  queries. **GREEN**: `internal/repository` and `cmd/server` with `-tags dbtest -race -count=2`, and all other packages.
- **Golden transcript**: `cancel_and_restart.json` keeps the Python recording; the resumed step and the job list carry `go`
  overrides under the new letter `401`, which covers calls, rows and the two progress counts only.
- **Independent review**: no defect in the fix. It found that a stop while the plan is being stored still ends COMPLETED with
  missing chunks: `docs/reports/2026-12-26-ingest-partly-stored-plan-completes-defect.md`, not fixed here.

## Session 2026-12-26 — staging verification

- Merged as `9e9d7cb2` (#1743); homelab staging deploy finished 08:47Z.
- **Proven**: the first start resumed exactly the one expected job, `edc77dce` (2026-12-01), and fetched its 2 chunks.
- **The job ended PARTIAL with 0 bars**, not because of the fix: its only symbol is `AAPL LYFT TSLA` as one value, which
  Alpaca refuses (400). It keeps the old error text "interrupted by restart". Every chunk is now COMPLETED, so it is not
  resumed again.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
