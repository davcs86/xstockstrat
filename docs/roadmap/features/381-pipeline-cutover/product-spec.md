# Product Spec: pipeline-cutover

**Created**: 2026-11-30
**Program**: feature 4 of 9, `docs/roadmap/program-job-graph-analysis-pipeline.md`. Prerequisites
367 (`pipeline-job-graph`, launched), 368 (`symbol-data-stage`, launched) and 369
(`strategy-eval-projection`, code-completed on `main-dev`, running in shadow on staging).

---

## Problem Statement

Alerts and the readiness and opportunity reads still come from six bespoke loops: the live loop, the
opportunity daily refresh and its read kicks, the readiness materializer and its cache, and the
per-cycle caps. These loops carry the structural causes the program traced (tick-sized units of work,
in-memory progress, read paths that trigger compute). Feature 369 built the replacement (per-symbol
evaluation jobs, stored result rows, an outbox and a parity report) in shadow; nothing consumes it
yet, so the old loops keep running and the operator pays for both.

## User Story

As the operator (the only user today), I want my strategy alerts and the readiness and opportunity
views to be served by the job-graph evaluation pipeline instead of the live loop and the compute
loops, so that one durable, per-item pipeline replaces six bespoke loops, and I want the switch to
happen only once the shadow parity run on staging shows the new path agrees with the old one.

## Functional Requirements

FR-1. **Parity sign-off gates the switch.** The switch is made only after the 369 parity report on
staging (homelab and digitalocean) meets the sign-off criteria recorded in this feature's design. The
proposed criteria are state-based: for every pair both paths cover, the per-pair entry/exit state and
the readiness verdict are compared every closed session, and the run must reach `<N>` consecutive
sessions with zero unexplained mismatches (placeholder, set at design after the transition-baseline
investigation; see Q4).

FR-2. **O-1 re-measure before the switch.** The O-1 sandbox measurement (p50/p95 of
`indicators.sandbox.duration` and `indicators.sandbox.queue_wait` per staging host, ≥ 50 formula runs)
is re-taken over a window that starts after feature 380 is deployed on staging, and is recorded in
this feature's `context.md` before the switch. This replaces the "before 369's production promotion"
wording recorded by 369 and 380.

FR-3. **Alerts are delivered by the outbox dispatcher.** The 369 dispatcher gains delivery: for each
pending outbox transition it emits the strategy alert to notify and the `analysis.strategy.triggered`
ledger event, exactly once per outbox row, and marks the row delivered. Before the switch it keeps
marking rows `suppressed`.

FR-4. **The first evaluated bar after the switch seeds state and alerts nothing.** When delivery is
switched on, transitions whose bar is at or before the last bar the live loop evaluated are not
delivered; state already true at the switch produces no alert.

FR-5. **Readiness and opportunity reads come from the projection.** `EvaluateReadiness` and
`GetWatchlistReadiness` read the projection (369's `analysis.projection.read_source` = `projection`),
and `ListOpportunities` gains a projection source that answers from stored rows as a pure read: no
recompute, no read kick, no materializer.

FR-6. **Retire the old loops.** After the switch, the live loop; the opportunity daily refresh, read
kicks and compute state; 366's rotation cursor, cycle keys and read branches; 365's filtered-read
kick branch; the readiness materializer and its cache; the per-cycle and per-compute caps; and 308's
isolated fan-out sites are removed from the analysis service, and their config keys are removed by a
config migration (C-05: no read key is left unseeded, no seeded key is left unread).

FR-7. **Rollback until retirement.** Until the retirement of FR-6 ships, switching back to the legacy
alert path and the `legacy` read source restores today's behaviour with no data repair.

## Out of Scope

- Change-driven re-evaluation (program feature 5), fundamentals inputs and signal retirement
  (feature 6), presentational watchlist bindings (feature 7), multi-instance (feature 8), built-in
  indicator store (feature 9).
- Production: it is not running and will start on the new path after the homelab move.
- Intraday activation (program D-2: evaluation fires only on a closed daily bar).

## Affected Services

- `xstockstrat-analysis` — delivering dispatcher, `ListOpportunities` projection source, switch, retirement of the loops.
- `xstockstrat-config` — migration removing the retired keys and changing the read-source default.
- `xstockstrat-ui` — opportunity and readiness views that rely on retired semantics (cold-read state, composite and symbol scores, filters, PENDING/UNKNOWN); see Consumer Surface(s).
- `xstockstrat-agent` — `ListOpportunities`- and readiness-backed tools whose response semantics change.

## Consumer Surface(s)

- [x] **UI** — `xstockstrat-ui` `/insights`: opportunities page (`src/app/insights/opportunities/page.tsx`, `src/hooks/useOpportunities.ts`) and watchlist readiness (`src/components/insights/WatchlistReadiness.tsx`, `src/hooks/useWatchlistReadiness.ts`, `src/lib/readinessRollup.ts`). Response semantics change (no cold-read state, PENDING/UNKNOWN mapping, possibly composite and signal scores); exact UI changes are a design output. _(Author inference — Q2.)_
- [x] **Agent** — `xstockstrat-agent` tools backed by `ListOpportunities` and readiness (`app/tools.py`): response semantics change; `docs/runbooks/mcp-tools.md` parity. _(Author inference — Q2.)_
- [ ] **None**

## Proto Contract Changes

- [ ] No proto changes required — to be confirmed at design (FR-5 may need fields the projection lacks; 369 `recon.md` C-10(b) note).

## Config Key Changes

- Removal of the retired loops' keys (the live-loop `analysis.engine.*` keys, the opportunity compute, rotation and cap `analysis.opportunity.*` keys, and the `analysis.readiness_materializer.*` and `analysis.readiness.*` keys). The exact list is a design output, each with the reader `path:symbol` showing it is no longer read.
- The default of `analysis.projection.read_source` (369, config migration `063`) moves to `projection` at the switch, or the key is retired with the legacy path (design output).
- A delivery switch for the dispatcher (FR-3): new key or reuse (design output, Q3).

## Database Changes

- Likely: delivered state on `analysis.strategy_eval_outbox`, and dropping the tables and compute state the retired loops own (design output; DBA review).

## Feature Workflow Notes

Branch to create: `feature/pipeline-cutover` (branch from `main-dev`)
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (non-breaking proto or config change)
- [ ] 2 service owners + platform lead (breaking proto change) — only if FR-5 removes fields
- [x] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [ ] **Q1 (scope — operator).** (a) Ship the switch behind flags defaulting to legacy, flip after parity sign-off, and retire the old loops in a later step after `<M>` sessions on the new path, so rollback stays possible (FR-7) — author inference; or (b) switch and retire together.
- [ ] **Q2 (C-14 — operator).** Adapt the UI and agent in this feature (author inference), or keep their contracts byte-identical and defer any UI/agent change to a named follow-up.
- [ ] **Q3 (activation — operator).** After merge: delivery off and read source `legacy` until the operator flips both on staging (author inference), or on by default.
- [ ] **Q4 (transition baseline).** Staging's live loop has produced zero entry/exit transitions in 90 days (no `analysis_live_loop_triggers_total` series) while evaluating ~480 pairs per minute. A separate read-only investigation sets the baseline; `<N>` in FR-1 and the transition part of parity are set from it.
- [ ] **Q5 (design gate).** Every read-path CHANGE row recorded in 369 `recon.md` (features 131, 177, 180, 181, 185, 187, 190, 191, 199, 200, 289, 365, 366) needs an operator-signed C-16 CHANGE at the design gate, plus N1 (blend universe) and whether live-quote enrichment survives a pure read.
- Known trap (ledger `fails.md`, feature 193): a documented fallback the code did not implement — the blend kill-switch doc/code gap was resolved in favour of the loop's behaviour; the projection must not change it silently.
