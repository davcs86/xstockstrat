# Recon: fix-listalerts-limit-cap

**Created**: 2026-12-27
**From**: product-spec.md
**Tree**: main-dev@1b2b17691 ≡ origin/main-dev
**Affected services**: xstockstrat-notify

---

## Objective

Bound the rows one `ListAlerts` call reads.

## Codebase Map

- **`xstockstrat-notify`** (Go): `internal/service/notify.go#ListAlerts` handles only the zero default; `internal/repository/alerts.go#ListAlerts` binds the limit
- Callers: `services/xstockstrat-ui` (`alertShared.ts`, `useLiveStrategies.ts`, `useAlerts.ts`), all with 50; no Go or Python caller

## Patterns to REUSE

- The existing `defaultListLimit` handling in the same function

## Existing Business Rules (preserve / extend)

- **PRESERVE** the `ListAlerts` scenarios of `alert-read-unread-persistence.feature`, `fix-read-path-owner-trust.feature` and `notify-go-port.feature`; none
  asks for more than 200 alerts
- **EXTEND** with `fix-listalerts-limit-cap.feature`

## Dependencies

- Proto/RPC: none. Migration: none. Config keys: none. Inter-service edges: none. New env vars / ports: none

## Risks / Not-found

- The golden recording uses limits 2 and -1 only
- `fails.md`: no entry about list limits

## Recommended Scope

One step in the handler.
