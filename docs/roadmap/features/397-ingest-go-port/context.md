# Context: ingest-go-port

**Feature**: `docs/roadmap/features/397-ingest-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/397-ingest-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/397-ingest-go-port/implementation-spec.md`

---

## Session 2026-12-25 — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Number 397 reserved by `scripts/sdd-allocate-feature-number.py`.
- **Operating mode**: this session is one of four parallel Go ports run by an orchestrating session
  under the operator's autonomy grant ("You have full autonomy for merging changes"; "merge PRs
  without my approval"). Every SDD gate below marked "approved by session under the operator's
  autonomy grant" was decided by this session, not by a human. The grant covers the SDD gates and the
  merge into `main-dev`; it does not cover promotion to `main`.
- **Development branch**: `claude/ingest-go-port-1798181445` (session branch based on `main-dev`) instead of
  `feature/ingest-go-port`; one integration PR into `main-dev`.
- **Assumptions recorded at story time** (each with its basis):
  1. Port in place — same directory, port 50055, proto, schema `ingest`, migrations 000–018, config
     keys. Basis: program brief; feature 393 precedent.
  2. gRPC reflection stays served. Basis: `app/main.py` enables it today; "identical behavior".
  3. The DB connection keeps the pooled-Go-service semantics (PgBouncer `:25061`, `DB_PGBOUNCER`,
     default pool 2), not the ledger's `dbtls`. Basis: the Python service never verifies the DB
     certificate (`ssl.CERT_NONE`) and sets no `DATABASE_CA_CERT`; to be confirmed in recon.
  4. Known ingest defects (findings doc) are preserved, not fixed. Basis: operator instruction.

## Session 2026-12-25 — sdd-review product-spec

- First pass FAIL (criterion 8: AC-7, AC-8, AC-12 contradicted the Python source — validation order,
  a template id that is not seeded, an outcome value that does not exist; criterion 9: one open
  question). Spec and scenarios revised; AC-9 now states literal values produced by running the Python
  planner (7 chunks, bars_total 393); AC-19..AC-22 appended; config table carries seed migrations.
- Second pass PASS WITH WARNINGS; the five warnings (AC-21/AC-22 wording, FR-10(e) keepalive claim
  to verify in design, FR-10(b) audit detail, FR-10(n) WAIT_FOR) were folded into the spec.
- Product spec approved by session under the operator's autonomy grant. Status: draft → spec-ready.
- Tree: branch based on origin/main-dev (0 behind) at review time.
- Overlap findings: no resource-level collision. Rebase-only file overlaps with 297, 298
  (`.github/workflows/ci.yml`), 297 (`packages/otel/produced-signals.tsv`), root `CLAUDE.md`; plus
  the sibling Go ports (393 ledger, identity, notify, config) on the shared FR-11 files.
- Recommended design depth: full (≥2 affected services; concurrency-heavy engine).
