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
