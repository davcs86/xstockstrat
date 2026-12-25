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
