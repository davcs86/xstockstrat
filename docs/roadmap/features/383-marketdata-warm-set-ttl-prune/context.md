# Context: marketdata-warm-set-ttl-prune

**Feature**: `docs/roadmap/features/383-marketdata-warm-set-ttl-prune/feature.md`
**Product Spec**: `docs/roadmap/features/383-marketdata-warm-set-ttl-prune/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/383-marketdata-warm-set-ttl-prune/implementation-spec.md`

---

## Session 2026-12-01T01:10Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from the operator's request to reserve the follow-up recorded by feature 325 (O-5: warm-set growth has no code guard).
- NNN 383 reserved via `scripts/sdd-allocate-feature-number.py` (origin `sdd/feature-cursor`).
- Grounding read: `services/xstockstrat-marketdata/internal/service/marketdata_service.go` `markWarm` (add-only insert into `warmSymbols`), `warmSnapshot` (consumed by the bar ingester and `classification_service.go`), `StartWarmQuotePoller`.
- Assumptions made in this story (each to be confirmed at `/sdd-review` / `/sdd-design`):
  - TTL measured from the last mark, refreshed on every mark (FR-1). Basis: "touched within a TTL" in the operator's follow-up.
  - Key name `marketdata.stream.warm_ttl_ms`, sitting with the sibling `stream.warm_interval_ms`; unit ms like its siblings.
  - Default 24 h; ≤ 0 disables (sibling convention). Open question recorded.
  - Consumer surface None: no user-visible behaviour change (FR-3 keeps reads working).

## Session 2026-12-01 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready.
- OPERATOR DECISIONS: none recorded.
- Warnings (criteria verdict PASS WITH WARNINGS, no fails, no floor breaches):
  - FR-4 / C-05: bounds [0, 604800000] need an entry in the config service's scalar-bounds table plus a `setConfigScalarBounds.test.ts` case, not just the seed migration. RESOLVED in product-spec.md (Config Key Changes).
  - Seed row should carry the same catalog fields as `stream.warm_interval_ms` (reader-catalog path, description with the <= 0 meaning). RESOLVED in product-spec.md; exact text settled at /sdd-spec.
  - Migration number 064 is the next free number (trunk highest is 063); recheck at /sdd-spec in case a peer feature claims it.
  - No scenario for the FR-2 classification-refresh clause. RESOLVED: added AC-7.
  - No scenario for the FR-4 upper bound or TTL shorter than the poll interval. RESOLVED: added AC-8 and AC-9.
- Overlap findings: CLEAN (PASS). No config key, proto, migration or same-file collision with a live feature; 064 free. Low-risk shared context: markWarm/warmSymbols/warmSnapshot were edited by shipped features 282, 291 and 325 (282 and 291 require markWarm never to consult hold state, which FR-1 must respect); `stream.bar_ingest_backoff_ms` is out of scope; closes 325's O-5 follow-up; 317 uses a distinct key `bars.miss_backoff_ms`; 368 and 369 cite markWarm call sites (line drift is rebase-only). No merge-order entry required.
- Recommended design depth: quick (single-service internal change, no proto or DB change, consumer surface None, clean overlap scan).
