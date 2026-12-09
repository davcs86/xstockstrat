# Context: eval-parity-comparator-alignment

**Feature**: `docs/roadmap/features/387-eval-parity-comparator-alignment/feature.md`
**Product Spec**: `docs/roadmap/features/387-eval-parity-comparator-alignment/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/387-eval-parity-comparator-alignment/implementation-spec.md`

---

## Session 2026-12-09T06:45Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Origin: Loki review of 385 parity reports 2026-12-01..12-08 (both staging stacks). Failed sessions
  caused by non-behaviour rows: DO readiness 12-01 (LRCX, ODFL macd.histogram), 12-03 (BAC px/RSI);
  homelab readiness 12-02 (CRI px), 12-03 (OTEX vts flip); homelab opportunity 12-03 (RHP conviction
  rel ≈1.7e-9); 369 DO readiness 12-04 (threshold ULP noise, exact `!=` at
  `app/jobs/evaluation_parity.py:119-124`).
- No `data stage finality drift|unavailable` WARN for BAC/CRI/OTEX/LRCX/ODFL in 10 days: the different-bar
  rows are not vendor revisions.
- **USER RULINGS (2026-12-09, verbatim choices):** split "Two features (Recommended)" (386 = DO timeout,
  this = comparator); tolerance "Include as an open FR (Recommended)" → FR-5 + OQ-1; branches
  "feature/<slug> per feature (Recommended)"; depth "All the sdd pipeline until fixing them".
- FR-4 (threshold tolerance) found during story research, inside the same comparator scope the user
  approved; not a separate ask.

## Session 2026-12-09T07:20Z — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready. Product spec approved (round 3; round-2 blocker FR-8 coverage fixed, verified mechanically).
- Warnings:
  - FR-1 vs ledger fails.md:4651 same-instant rule and 385 D-24 stored-only — resolve or record override at design
  - FR-6 opportunity-side bucket coverage relies on conditional AC-3
  - PARITY_TOLERANCE stays a code constant, never config
- Overlap findings: WARN: 381 binding contract (§2.2/§2.3) must be amended + mirrored (FR-8); precedence vs 385 not_comparable.finality set finality-first; files shared with 386/385 (rebase-only)
- Recommended design depth: full design recommended (amends 381's binding gate contract; ledger same-instant trap)

## Session 2026-12-09T09:30Z — sdd-design (Phase 0 Recon)

- Tree: feature/eval-parity-comparator-alignment@152b6819 ≡ origin. Wrote recon.md (full mode).
- OQ-1 evidence: CRI homelab 12-02 legacy px 36.35 = today's stored final close; projection px 36.6 is no stored close
  → the projection evaluated a provisional session bar that marketdata later revised in place (same bar time). Input
  revision, not a window off-by-one. RHP conviction 1.7e-9 shows no input drift → FR-2 likely dropped (design decides).
- 369 @AC-57/@AC-66 already bucket different-bar legacy rows as `window` in the 369 comparator; `bar` must not relabel them.
- Spec correction noted: report tables are `analysis.evaluation_legacy_parity` / `analysis.evaluation_parity`, not
  `evaluation_parity_reports`.

## Session 2026-12-09 — sdd-design round-2 gate (user rulings)

- **P-03 override of fails.md:4651, signed off by the user.** The legacy parity recompute stays at a later instant than the stored projection row. A same-instant recompute was rejected: it doubles DO indicator load and would validate a recompute rather than the stored row. The drift guard is a per-series input fingerprint (D-7) stored with the projection row (D-6).
  - Evidence shown to the user: marketdata `StartBarIngestPoller` upserts every warm symbol's `1d` bar every 5 min, around the clock, using `DO UPDATE SET close` (`marketdata_repo.go:88-93`, `marketdata_service.go:1341-1373`).
- **Correction to the session-1 note "not vendor revisions":** the stored session bar *is* rewritten after the data-stage capture. The likely writer for CRI 12-02 is the warm poller, not the finality refetch (no finality-drift WARN was logged).
- **Compare-first ordering (user ruling).** The user approved REOPEN P-1 of D-5, and D-10 supersedes it. Readiness is compared first; the identity is consulted only on a mismatch. FR-1 wording will be amended in place.

## Session 2026-12-09 — sdd-design round-3 gate

- Round 3 verdict: APPROVE WITH NOTES, no Floor breach. The notes are folded into D-11..D-14: the AC-11 literal digest `02cbea23…d5f0`, AC-12 reworded so it is testable, `identity_diff` total with a one-sided series counting as a difference, and the monotone cap property.
- The user **accepted petition P-2**: D-7 now says "whether the last bar differs", not "only the last bar".
- **User ruling on coverage (385 @AC-13 / 381 § 2.4):** a strategy or fn kind listed in the report as bar-only counts as explained automatically; T4 escalates it after 3 or more sessions.
- The user chose **Run round 4** (final verification) before approving.
