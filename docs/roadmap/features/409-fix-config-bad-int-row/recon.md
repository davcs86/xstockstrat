# Recon: fix-config-bad-int-row

**Created**: 2026-12-27
**From**: product-spec.md
**Tree**: main-dev@faa34eae8 ≡ origin/main-dev
**Affected services**: xstockstrat-config

---

## Objective

Limit the effect of an unreadable stored number to its own key, and stop `SetConfig` from storing one.

## Codebase Map

- **`xstockstrat-config`** (Go)
  - Rows to snapshot: `internal/value/namespace.go#assemble` (used by `Build` and `Overlay`), `#proto`, `ErrUnserializable`
  - Callers: `internal/feed/queue.go` (reload, boot load, per-user broadcast), `internal/feed/subscriber.go#catchUp`, `internal/feed/feed.go#Resolve`; none holds `Feed.mu` there
  - Write path: `internal/service/write.go#SetConfig` → `internal/repository/config.go#SecretFlag` (exact row, then the global one) → `internal/rules/decision.go#Resolve`
  - `internal/repository/config.go#upsertSQL` keeps the stored `value_type` on an update

## Patterns to REUSE

- The two existing reads of the stored row, extended by `value_type`, so no query is added
- `internal/jsvalue#ParseInt`, `#ParseFloat` (what readers get) and `#Number` (the whole text)

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-2 @feature-396` — a stored `5.9` still reads 5 and `TRUE` still reads false: only writes are stricter
- **PRESERVE** `@AC-11 @feature-396` — the new check is the last one, after registration
- **PRESERVE** `@AC-14 @feature-396` — a string row still takes a number
- **EXTEND** the read and write rules with `fix-config-bad-int-row.feature`

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- The Node.js recordings `read.json`, `write.json` and `watch.json` contain the defect; `version-vectors.json` has three such rows
- `fails.md`: no entry about config value types

## Recommended Scope

One step: skip on read, refuse on write, and their tests.
