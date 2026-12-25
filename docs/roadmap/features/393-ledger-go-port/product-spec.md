# Product Spec: ledger-go-port

**Created**: 2026-12-25

---

## Problem Statement

The homelab stack runs twelve containers inside a CI-enforced 3072 MiB budget on a 4 GiB VM
(`deploy/homelab/compose.yml`). Each Node.js backend holds a 160 MiB limit and idles at ~75 MiB
resident (measured, telemetry on), against ~30 MiB and a 96 MiB limit for the existing Go services.
`xstockstrat-ledger` needs nothing Node-specific, so its footprint is pure runtime overhead.

## User Story

As the platform operator, I want `xstockstrat-ledger` reimplemented in Go with behavior identical to
the Node.js implementation, so that its memory footprint and homelab memory limit drop without any
caller, operator runbook or stored row changing.

## Functional Requirements

FR-1. The Go service serves the unchanged `xstockstrat.ledger.v1.LedgerService` contract on gRPC
port 50057: `AppendEvent`, `QueryEvents`, `StreamEvents`, `GetEvent`, `ExportEvents`, with the same
status codes, messages, defaults, ordering and pagination as the Node service.

FR-2. `AppendEvent` keeps its write semantics: server-assigned UUIDv4 `event_id`, owner precedence
(request `user_id`, else `x-user-id`, else NULL), millisecond-precision `occurred_at`/`recorded_at`,
`occurred_at` defaulting to the server time when absent or invalid, and at-most-once append per
non-empty `idempotency_key` (a retry returns the stored event), safe at query-pool size 1.

FR-3. `StreamEvents` keeps its delivery semantics: subscribe before replay, bounded replay batches
of 1000 that release the pool between batches, deduplication by sequence across the replay→live
switch, `from_sequence` inclusive, a stream ended with OK when the listener reconnects, and a
non-OK end when a trimmed NOTIFY row cannot be resolved (INTERNAL when the row is not found,
UNAVAILABLE otherwise).

FR-4. Live tailing uses one dedicated LISTEN connection on `ledger_stream_all` with ordered fan-out;
trimmed (>7000 char) notifications are resolved on that connection by primary key using the
notification's original `recorded_at` text, under `ledger.stream.resolve_timeout_ms`. A slow
subscriber never blocks delivery to another subscriber or the listener.

FR-5. `ExportEvents` keeps its gate and scope: FAILED_PRECONDITION `ledger export is disabled` when
`ledger.export.enabled` is false, INVALID_ARGUMENT `window exceeds ledger.export.max_window_days`
when the window is too wide, rows scoped to the inbound `x-user-id` only, pages of 1000 events, read
on a connection that is not the query pool.

FR-6. Boot and platform contracts are unchanged: fail-closed mTLS from `MTLS_CERT`/`MTLS_KEY`/
`MTLS_CA_CERT`; the fail-closed DB TLS rules for `DATABASE_URL` + `DATABASE_CA_CERT`; config
snapshot for namespace `ledger` within 90 s before serving; `DB_POOL_MAX` default 1 plus the one
listener connection (direct route, budget row unchanged); OTel off unless `OTEL_ENABLED=true` and
never fatal; the produced metric and log signal names keep their registry entries.

FR-7. The container exposes readiness through an exec-form healthcheck (`/app/service healthcheck`,
gRPC health over mTLS) in every compose file, and accepts the 30 s keepalive pings existing clients
send without a stream.

FR-8. Every artifact outside the service that is coupled to its language is updated in the same
change so all CI gates stay green: CI job matrix (Go lint/test/coverage and a Go `ledger-db-test`),
`go.work`, the pnpm workspace lockfile, `docker-compose.yml`, `deploy/homelab/compose.yml` +
`render-assert.jq`, `scripts/check-watcher-copies.py`, `scripts/config-wiring.json`,
`packages/otel/produced-signals.tsv`, the UI `dbTlsPlatformGuard` test, `.jscpd.json`, and the docs
that describe the ledger as Node.js.

FR-9. The homelab memory limit for the ledger drops from 160 MiB to 96 MiB with `GOMEMLIMIT` set
the way the existing Go services set it, and the stack total in `render-assert.jq` still holds.

FR-10. Behavior the Go runtime cannot reproduce is listed as a deliberate difference in `design.md`
and reported as a defect report under `docs/reports/`; no existing bug is fixed by this feature.

## Out of Scope

- Any proto, schema, migration or config-key change.
- Fixing known ledger defects (export backpressure/cancel, `from_sequence = 0` semantics, missing
  stream status on error) beyond what the Go runtime makes unavoidable (FR-10).
- Extracting shared Go packages (mTLS, config watcher, telemetry) out of the per-service copies.
- The other Node/Python services (separate features: identity, notify, config, ingest, analysis).
- Resizing the homelab VM (owner value in the instance config repository).

## Affected Services

Exact service names from CLAUDE.md Service Registry:
- `xstockstrat-ledger` — reimplemented in Go.
- `xstockstrat-ui` — test-only: `src/lib/dbTlsPlatformGuard.test.ts` enumerates the Node `dbTls.ts`
  copies and must stop expecting the ledger's.

## Consumer Surface(s)

- [ ] **UI** — none.
- [ ] **Agent** — none.
- [x] **None** — internal/platform-only. The ledger is consumed only by other backend services and
  the UI BFF over the unchanged gRPC contract; a successful port is one no consumer can observe.

## Proto Contract Changes

- [x] No proto changes required

## Config Key Changes

- [x] No new config keys

The three existing keys keep their names, types, defaults and seed migrations; only their reader
`path:symbol` entries in `scripts/config-wiring.json` move from TypeScript to Go:
`ledger.export.enabled`, `ledger.export.max_window_days`, `ledger.stream.resolve_timeout_ms`.

## Database Changes

- [x] No schema changes

## Feature Workflow Notes

Branch to create: `claude/friendly-newton-lgk1l3` (harness-assigned session branch, based on
`main-dev`, PR into `main-dev`; used instead of `feature/ledger-go-port` because the session may push
to that branch only).
Approval gates required (per docs/runbooks/feature-workflow.md):
- [x] 1 service owner approval (no proto or config change; language change of one service)
- [ ] 2 service owners + platform lead (breaking proto change)
- [ ] DBA review + service owner (schema migration)

## Acceptance Criteria

See `acceptance.feature` (scenarios `@AC-*`) — the single source of acceptance truth (Constitution
**C-15**). Each `FR-N` above is covered by ≥1 tagged scenario there.

## Open Questions

- [ ] Known trap (`docs/roadmap/ledger/fails.md`, grpc-js push stream ignoring `write()`'s false
  return: "299,937 messages queued, RSS 59 → 476 MB"): the Go fan-out needs an explicit per-subscriber
  queue; its bound and overflow behavior must match what Node does today (unbounded) or be recorded
  as a deliberate difference — decide in design.
- [ ] Node `call.destroy(err)` on a server stream delivers no status to the client (it waits for its
  own deadline); Go returns the status. Decide in design whether this is a deliberate difference
  (FR-10) and file the defect.
- [ ] The Go services log `config.read_key` as structured slog while Node logs flat text; confirm
  which log queries/alerts match the ledger's lines (`scripts/config-heal`, `packages/otel/alerts`).
- [ ] Where do the per-service copies (`mtls.go`, `watchcore.go`, telemetry core) come from —
  byte-identical copies registered in `scripts/check-watcher-copies.py` (existing convention) is the
  default; confirm in design against feature 347's rejected shared-module alternative.
