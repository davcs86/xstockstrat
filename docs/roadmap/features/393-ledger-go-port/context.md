# Context: ledger-go-port

**Feature**: `docs/roadmap/features/393-ledger-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/393-ledger-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/393-ledger-go-port/implementation-spec.md`

---

## Standing operator instructions (session 2026-12-25)

- Task as given by the operator: migrate backend services to Go to reduce memory; keep only the
  Python service(s) that need NumPy/scientific/specialized libraries; preserve existing logic; do not
  fix bugs found along the way, report them through the SDD pipeline; "full autonomy for merging".
- **Operator confirmation (2026-12-25, in-session message: "Your assumptions are correct. Keep agent
  and analysis. Migrate analysis in a future feature, file it.")** — confirms the interpretation
  below and the program scope: port ledger, identity, notify, config and ingest; `indicators`,
  `agent` and `analysis` stay Python; an analysis port is filed as a future feature, not built.
  This is the explicit sign-off for the phase gates (P-04) and for the C-16 CHANGE items that follow
  necessarily from replacing the Node runtime (listed in recon.md / design.md).
- Interpretation recorded by the session (confirmed by the operator, above): the
  autonomy grant covers the SDD phase gates (P-04) and merges into `main-dev`; each self-approval is
  logged here as "approved by session under the operator's autonomy grant". Promotion to `main` is
  NOT covered.
- Development branch is the harness-assigned `claude/friendly-newton-lgk1l3` (the session may push
  only there), not `feature/ledger-go-port`.

## Session 2026-12-25T03:00Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Measured baseline (sandbox, native processes, OTEL on, idle ~1 min): config 76, ledger 75,
  identity 78, notify 77 MiB (Node 22 locally; images use Node 24); portfolio (Go) 30 MiB.

## Session 2026-12-25T03:20Z — sdd-review product-spec

- First pass FAIL (criterion 2: status-code parity vs missing stream status; criterion 9: four open
  questions). Verified the Node behavior against the running service (ExportEvents, no start, 8 s
  deadline → DEADLINE_EXCEEDED after 8009 ms, no INVALID_ARGUMENT). Spec revised: FR-10 enumerates
  deliberate differences (a)(b)(c); open questions resolved; AC-15, AC-16 appended.
- Second pass PASS WITH WARNINGS; the three warnings (FR-10(a) chosen codes, config table reader +
  live mechanism, shared-copy registration wording) were folded into the spec.
- Product spec approved by session under the operator's autonomy grant. Status: draft → spec-ready.
- Overlap findings: no hard collision. Rebase-only file overlaps with 297 and 333
  (`packages/otel/produced-signals.tsv`, `.github/workflows/ci.yml`), 357 and 330 (`ci.yml`).
- Recommended design depth: full (≥2 affected services).
