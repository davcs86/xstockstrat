# Design: ledger-go-port

**Created**: 2026-12-25
**Rounds**: 2 (full; termination: approved)
**Approved by**: session under the operator's gate delegation (operator confirmation 2026-12-25, context.md § Standing operator instructions) @ 2026-12-25T04:10Z
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

Internal-only (C-14 "None"): the consumer surface is the unchanged gRPC contract. `L/` =
`services/xstockstrat-ledger`.

**Layout (D-1, D-2, D-21).** `L/cmd/server/main.go`; `L/internal/config` (byte-identical
`watchcore.go` + service `config.go`), `mtls` (byte-identical), `telemetry` (byte-identical
`shutdown.go`, `logbridge.go`, `hostlabel.go`; `otel.go` core with the ledger's service name and two
instruments), `dbtls`, `event`, `notifier` (listener + `stream.go`), `repository`, `service`.
`service` implements `LedgerServiceServer` directly. The coverage gate counts `config`, `mtls`,
`dbtls`, `event`, `notifier` (recon § Dependencies, `ci.yml:378`), so the stream state machine and
all pure conversion logic sit in counted packages.

**Database (D-3, D-4, D-5, D-9, D-11, D-13, D-15, D-19).**
- `dbtls` is the only constructor of DB configs: Node's five rules in order (recon § Codebase Map,
  `src/dbTls.ts:9-36`), scheme required, parse error never wrapped, TLS forced to `verify-full` with
  `RootCAs` on the config and every fallback, PEM parse failure fatal, `PGSSL*` cannot weaken it.
- Query pool: pgxpool max 1 by default (`DB_POOL_MAX`), `SELECT 1` at boot. SQL names its 11 columns.
- Append: one acquired connection; idempotent path BEGIN → claim → insert → COMMIT; on a duplicate
  ROLLBACK and lookup on the same connection (LEDGER-1). Acquire and execute under
  `context.WithoutCancel` (D-15). Query/Get/replay acquire under the request context and execute
  under `WithoutCancel` (D-13).
- Listener: one goroutine owns one `pgx.Conn`; `OnNotification` decodes into a typed row
  (`Sequence int64`, raw JSON payload, nil payload = trimmed stub), snapshots matching subscribers at
  arrival, appends to the queue; the loop drains in order then waits. Trimmed rows resolve inline:
  `SET statement_timeout` on change, PK read with the stub's original `recorded_at` text, context
  2×T. 57014 → gap UNAVAILABLE; 2×T expiry → connection closed and reconnect (LEDGER-8).
- Export: dedicated non-pool connection, `pgx.Rows` iterated, one message per 1000 rows (D-5 is the
  recorded reading of `@AC-7 @021`).
- Timestamps: every inbound and outbound timestamp goes through one millisecond helper that also
  reproduces `toValidDate` (D-10). Payload/metadata: Struct→JSON walker matching `JSON.stringify`,
  JSONB→Struct by protojson at Send (D-11, D-19).

**Streaming (D-6, D-7, D-20, D-21).** `notifier.Stream` runs on the handler goroutine: subscribe →
capture `MAX(sequence)` → replay in 1000-row batches (connection released before any Send) → drain
the subscriber's single unbounded FIFO skipping `seq <= last delivered`. First terminal wins; a
terminal before replay completes ends the stream at once and discards the FIFO; after replay a
reconnect delivers queued rows then OK, a gap delivers rows queued before it then INTERNAL/UNAVAILABLE.
Listener start never fails boot; reconnect after 2000 ms; failures logged on the 1st and every 10th;
resync broadcast only after a previous successful connect; subscribe, matching and broadcast share
one mutex; on connection loss the queue is drained before sleeping.

**Server (D-8, D-12).** mTLS server credentials; `keepalive.EnforcementPolicy{MinTime: 10s,
PermitWithoutStream: true}`; `ServerParameters{Time: 30s, Timeout: 10s}` without `MaxConnectionIdle`;
health service; no reflection; otelgrpc stats handler; port bound after config snapshot (90 s), DB
check and the first listener start attempt; `StopServer` 2 s flush + 3 s graceful. Status codes and
messages per product-spec FR-1..FR-5, FR-10.

**Telemetry (D-2, D-17).** `ledger.notify.listener_up`, `ledger.notify.listener_reconnects` at the
same transitions as Node (recon § Codebase Map, `src/telemetry.ts:355-364`); `rpc.server.duration`
ms histogram with the SDK default boundaries, which equal Node's list; a ported test pins them
against `scripts/testdata/rpc-status-vectors.json`.

**Verification (D-16, D-18, D-22).** Unit tests per package (standard `testing`, fakes, pgxmock,
bufconn); `dbtest` suite in `repository`/`service` run with `-p 1`; committed golden transcripts
recorded from the Node service at the base commit and replayed against Go with per-letter field
binding; `ported-cases.tsv` gives every one of the 154 TypeScript cases a disposition; the memory
limit is selected by the D-18 load measurement and asserted by `render-assert.jq`.

**Cutover (D-14, D-23).** One PR; steps ordered per D-23 with the image build, container start and
`/app/service healthcheck` inside the cutover step's own verification. Rollback is reverting the PR
(image and compose revert together; pinning only `IMAGE_LEDGER` to a Node tag leaves the service
unhealthy and blocks its dependents).

## Rejected Alternatives

- `R-1` `DECLARE CURSOR`/`FETCH` for export — a transaction and round trips for no memory gain.
- `R-2` Bounded subscriber FIFO with eviction — adds a stream ending Node does not have; a defect fix, not a port.
- `R-3` Separate replay buffer plus a `live` flag — needs an atomic switch a single FIFO avoids.
- `R-4` Resolve trimmed rows on the query pool — breaks `@AC-4 @248` / LEDGER-8 at pool size 1.
- `R-5` Sibling `KeepaliveParams` verbatim (`MaxConnectionIdle: 60s`) — GOAWAYs the Node server never sent.
- `R-6` Keep Node and tune its heap — the ~75 MiB idle is mostly runtime.
- `R-7` Shared Go module for mTLS/watcher/telemetry — out of scope; rejected in feature 347.
- `R-8` Committed recorder program or `-record` flag — dead code after the cutover.
- `R-9` One database per dbtest package — more CI setup than `-p 1` needs.

## Open Risks

- [ ] The load measurement may select 128m instead of 96m (D-18) — decided at step 7.
- [ ] The measured scenario does not bound a longer subscriber stall (unbounded FIFO, R-2) — reported
      as a defect at step 9; not fixed.
- [ ] The DigitalOcean managed-PostgreSQL certificate's SAN was not inspected (the homelab generator
      issues one — `homelab-platform/scripts/init_secrets.py:361`); FR-10(g) — check before a
      DigitalOcean environment is brought up on a Go ledger image; noted in the PR at step 8.
- [ ] UI BFF export 400/403 mapping becomes reachable for the first time (FR-10(a)) — verified end to
      end at step 10.
- [ ] Rebase-only overlaps with features 297, 333 (`produced-signals.tsv`, `ci.yml`), 357, 330
      (`ci.yml`) — resolved at merge time.

## Constitution Rules Touched

- `C-01` / `F-04` — honored: every claim cites recon or code; runtime claims are backed by a probe
  (missing stream status) or pinned by a test (buckets, keepalive, error text).
- `C-08` / `P-06` — honored: each code step has a paired test step; RED tests named for
  reconnect-mid-replay, gap-mid-replay, the abandoned append; coverage carried by counted packages.
- `C-10` — honored: every instance of the language-coupled surfaces in recon § Dependencies is updated in step 8/9.
- `C-13` — honored: Go fixtures in `internal/testdata/` (port of `src/__tests__/fixtures`).
- `C-14` — internal-only; stated in the product spec.
- `C-15` — honored: AC-1..AC-18 each map to a test step; AC-14 by the golden replay.
- `C-16` — see Business Rules Touched; CHANGE items carry the operator sign-off.
- `C-18` — honored: copies follow the existing convention (R-7 recorded); no recorder kept (R-8).
- `P-04` — gates approved by the session under the operator's recorded delegation.
- `F-01` — honored: no migration edited; config migration `041` and the frozen catalog stay untouched.
- `F-05` — honored: the cutover step verifies its own image and healthcheck before commit.
- `F-06` — honored: direct connections stay at 2 (pool 1 + listener); `DB_POOL_MAX` fallback is 1, never 10; export connections are short-lived and bounded by keepalive.
- `F-07` — honored: the three keys are read per use from the watcher.
- `F-08` — honored: registry/CI edits are listed in the step that needs them (D-23).

## Business Rules Touched (C-16)

Sign-off for every CHANGE below: operator confirmation 2026-12-25 (context.md § Standing operator
instructions) — changes that follow necessarily from replacing the Node runtime.

- CHANGE `@AC-4 @274` (`L/acceptance/otel-metrics-logs-export.feature`) — stdout parity with OTel
  on/off is kept; "through winston" becomes the slog handler (FR-10(b)).
- CHANGE `@AC-2 @252` (`L/acceptance/fix-identity-ledger-test-suites.feature`) — the suite that runs
  the real implementation and notifier is the Go suite.
- CHANGE `@AC-3,4,5,6 @252` (`docs/sdd/business-rules/platform.feature`) — the ledger leaves the
  Node harness rules (c8, compiled-JS subject); `@AC-5` "no tests deleted or skipped" is honored by
  `ported-cases.tsv`: every non-`ported` disposition is listed in context.md at step 7.
  Non-`ported` dispositions (D-22): context.md § Ported-case dispositions.
- CHANGE `@AC-2,3 @175` (`platform.feature`) — the ledger leaves the Node source-tree lists.
- CHANGE `@AC-5 @337`, `@AC-13 @337` (`platform.feature`) — the ledger moves from the Node telemetry
  seam to the Go one (label wrapper, `host.provider` stamping).
- EXTEND `@AC-6,7,21 @279`, `@AC-15 @337` (`platform.feature`) — Go healthcheck and label-wrapper rules gain the ledger.
- PRESERVE (now actually deliverable, FR-10(a)) `@AC-5,10 @021`, `@AC-6,7,9 @248` — a gapped
  subscriber receives nothing after the gap; export errors reach the BFF as statuses.
- PRESERVE — every other rule listed in recon § Existing Business Rules: ledger behavior
  (`@248`, `@257`, `@251`, `@258`, `@021`, `@304`, `@295`, `@294`, `@163`), platform (`@266`, `@210`,
  `@295`, `@279`, `@171`, `@226`, `@274`, `@294`, `@332`, `@337` incl. AC-14 temporality env,
  `@278`, `@296`, `@304`, `@322`, `@323`, `@021`), UI (`@021`, `@270`, `@263`, `@251`, `@345`, `@266`).
