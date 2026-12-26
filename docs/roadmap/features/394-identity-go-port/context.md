# Context: identity-go-port

**Feature**: `docs/roadmap/features/394-identity-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/394-identity-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/394-identity-go-port/implementation-spec.md`

---

## Standing operator instructions

Relayed by the orchestrating session (`session_01NpS3HTCaZXMz9xj5mSRSDc`, this session's parent) on
2026-12-25, quoting the repo owner: migrate backend services to Go to reduce memory; preserve existing
logic; bugs found are reported through the SDD pipeline, not fixed; "You have full autonomy for merging
changes"; "keep going, merge PRs without my approval"; "Parallelize other services".
Owner-confirmed interpretation: the grant covers the SDD phase gates and merging into `main-dev`; it does
not cover promotion to `main`. Every gate below marked "approved by session under the operator's autonomy
grant" rests on this.

## Assumptions made by the session (basis)

- Development branch is `claude/identity-go-port` from `main-dev` — the harness assigned no branch name;
  root CLAUDE.md § Branch Strategy puts harness work on `claude/*` based on `main-dev`.
- Template is feature 393 read from `origin/claude/friendly-newton-lgk1l3` until PR #1718 merges.

---

## Session 2026-12-25T07:00Z — sdd-story

- Reserved feature number 394 with `scripts/sdd-allocate-feature-number.py`.
- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from the story.
- Ledger read (P-05): `fails.md` 2026-09-06 / 2026-10-20 entries on identity's vacuous node:test suite
  (strip-types) — the Go suite replaces that harness; no trap carries over. Feature 393's four insights
  (closed difference list, golden transcripts, beside-then-cutover ordering, measured limit) are adopted.

## Session 2026-12-25T07:30Z — sdd-review product-spec

- First pass FAIL (3 blockers: no seed-migration column, test-case count 188 not matching the code and
  without a unit, four open questions unresolved). Fixed in the spec; second pass PASS WITH WARNINGS.
- Product spec approved by session under the operator's autonomy grant. Status: draft → spec-ready.
- Warnings: (1) FR-11/AC-20 literal pair pending the measurement — filled at the measurement step;
  (2) AC-9 IssueAuthCode lacked redirect_uri — fixed; (3) C-16: design must check the durable identity
  suites, in particular `fix-identity-ledger-test-suites` AC-1.
- Overlap findings: none (live set 297, 298, 320, 330, 333, 357 does not touch identity). Sibling ports
  (393 ledger, notify, ingest, config) share only the cross-service registry files — merge-time.
- Recommended design depth: full (language rewrite of the auth service; wire contracts with UI and agent).
- Tree: claude/identity-go-port @ cd881f8 (based on origin/main-dev 0db7a79).

## Session 2026-12-25T10:30Z — sdd-design

- Phase 0 Recon: wrote recon.md (services: identity, ui test file). Node behavior was measured against the
  running service (bcrypt, JWT mint/verify, metadata parsing, UUID error text, SAN gates, gzip). Old suite:
  228 cases by `node --test` (N for AC-22). Node idle RSS, OTel off: 72 MiB (VmHWM 74.6 MiB).
  Key reuse: feature 393's port template (dbtls, StructJSON, golden mechanism); Go siblings' shared copies.
- Phase 1 Grilling: 2 rounds (full). Chosen approach: hand-rolled HS256 + bcrypt wrapper pinned by
  Node-generated vectors; per-handler behavior table (design.md) as the coding source; golden transcripts
  with per-step logs/audits and per-file counters. Rejected: JWT library, ts-proto coercions, generic
  propagation interceptor, exec mode, request-context cancellation, no gzip, late CI rows, per-transcript logs.
- Gate decisions taken by the session under the operator's autonomy grant:
  - Design approved (round 2; no Floor breach; all 26 objections closed).
  - Reopen P-1 accepted: D-20 superseded by D-25 (shared watcher/telemetry copies log in the Go form).
  - FR-12 extended with (p)–(t) and widened (a), (b), (g); the product spec's first open question was
    amended accordingly (letter (p) refuses non-minted claim types instead of reproducing coercions).
  - C-16 CHANGE sign-off: `@AC-1 @252` (identity suite), `@AC-3,4,5,6 @252`, `@AC-3 @175`, `@AC-11 @274`,
    `@AC-5,13 @337` (platform.feature) — each follows necessarily from replacing the Node runtime.
- Constitution rules touched: C-01, C-03, C-05, C-08, C-10, C-13, C-14, C-15, C-16, C-18, P-04, P-06,
  F-01, F-04, F-05, F-06, F-07, F-08. Floor breaches: none.
- Status: spec-ready → design-approved.

## Open Threads

- [ ] DigitalOcean database certificate SAN unverified (FR-12(d)) — PR note; the owner checks it before the
      production promotion.
- [x] Memory limit pair — `mem_limit: 96m`, `GOMEMLIMIT=72MiB` (Steps 13–14, 17).
- [ ] **Owner decision:** turn audit delivery on, and with or without `target_email` —
      `docs/reports/2026-12-25-identity-audit-events-never-delivered-defect.md`.
- [x] Stalled-ledger handler accumulation — measured on the build that sent events; latent while none is sent;
      `docs/reports/2026-12-25-identity-audit-stalled-ledger-parks-handlers-defect.md`.
- [x] Shared copies re-synced with `main-dev`, last at `96e4fab` (log bridge INFO floor).
- [x] Preserved findings reported — four `docs/reports/2026-12-25-identity-*-defect.md`, read from the code, not reproduced.
- [ ] Not exercised before the merge: the unmodified Dockerfile build and compose `depends_on` start order —
      the post-merge `Deploy dev` run covers both.

## Session 2026-12-25T07:45Z — sdd-spec

- Generated implementation-spec.md with 17 steps. Status → implementation-ready.
- The forked /sdd-spec run stopped on a model usage limit after writing the whole spec; this session read
  it end to end and completed the lifecycle bookkeeping (status, feature.md, this entry).
- PR #1718 (ledger port) merged as `a2fca281`; `main-dev` merged into this branch (6d11bff).
- Key codebase findings: the six shared Go files are byte-identical across portfolio/trading/marketdata;
  `check-config-wiring.mjs` attributes a Go read only as `<recv>.GetInt("literal", …)`; the UI guard test
  and `test_bootstrap.py` pin the cutover, hence the atomic unit of Steps 14+15.

## Session 2026-12-25T08:15Z — sdd-review impl-spec (advisory)

- Result: 4 failures, 9 warnings (advisory — did not block). All were fixed in the spec before execution
  (step bodies freeze from here); none is carried:
  - [x] Step 6: `testdata` → `repository` → `wire` → (tests) `testdata` import cycle (F-05) — `testdata` imports no service package.
  - [x] Step 12: wildcard in **Files** — named by reference to the earlier steps' test files.
  - [x] Step 17: `create-user` takes `--roles`; COVERAGE added to the verification.
  - [x] Steps 3, 5, 6, 10: greps that matched allowed text or passed vacuously.
  - [x] Steps 7/8: `clientKeepalive` named; Steps 9/10: server options move to `service.NewGRPCServer` (D-1).
  - [x] Step 14: form 2b does not permit the commit; `GOMEMLIMIT` scope stated. Step 15: UI thresholds named.
  - Not taken: splitting Step 16 (one docs commit, as feature 393 did).
- Added to Step 3 from reading `jsonwebtoken/decode.js` and `jws/verify-stream.js`: the second parse of a
  text payload and the `null`-without-`typ` case (both covered by the verify vectors).
- Overlap findings: none besides the shared registry files the sibling ports edit.

## Execution gate decisions (approved by session under the operator's autonomy grant)

- Mode entry and up-front confirmation for `/sdd-execute identity-go-port sequential`: approved.
- Checkpoints do not pause (standing instruction: "keep going"); each step's record stays in this file.
- `/sdd-execute` forbids starting a database to verify a step. The program brief relayed by the
  orchestrator directs a local PostgreSQL for the dbtest and golden runs (no migration is added by this
  feature), so the local compose `timescaledb` is used.

## Session 2026-12-25T07:49Z — sdd-execute, step 1 — Go module, shared copies, config readers and telemetry core

- Tooling: go1.27.5, golangci-lint v2.14.0, pnpm 9.15.9, Node 22 (sandbox; CI runs 24), PostgreSQL via compose `timescaledb`.
- Module `github.com/xstockstrat/identity`; six shared files byte-identical to portfolio's; `otel.go` starts from the ledger's core (it already dropped the loop helpers).
- Identity is in `go-lint` from this commit; Node suite still 228/228.
- TDD: RED for `config.go`/`otel.go` is captured in step 2 (its paired test step). Deviations: none.

## Session 2026-12-25T07:52Z — sdd-execute, step 2 — config, mTLS and telemetry suites

- Suites adapted from the ledger's copies (which already carry feature 393's DEV-6 additions) plus identity-specific tests. Copied suites: red N/A — characterization of byte-identical code.
- TDD red (stubbed `config.go`/`otel.go`: clamped TTLs, no log-once, no OnChange, wrong client id and port, no event-type allow-list, no seconds buckets, wrong service name): `TestTokenTTLs`, `TestAuthMode_SharedVectors/empty`, `TestAuthMode_InvalidValueWarnsOncePerValue`, `TestWatchAuthMode_*`, `TestWatcher_SubscribesTo…`, `TestLoadFromEnv_Defaults`, `TestRecordAuditFailure_*`, `TestAuditAppendDuration_*`, `TestServiceNameDefaultsToIdentity` failed → green: all pass; coverage 95.2 %.
- AC-18, AC-19 (config gate, mTLS, telemetry), AC-23 (names, labels) covered here. `ported-cases.tsv` started: 59 rows (43 ported, 1 changed:a, 15 not-applicable). The row 'a throwing meter, instrument or observe callback' covers meters and instruments; identity registers no gauge, so the callback half has no subject in either implementation's instruments.
- Deviations: none.

## Session 2026-12-25T07:58Z — sdd-execute, step 3 — token, credential, caller, wire and dbtls

- `token` (hand-rolled HS256), `credential`, `caller`, `wire`, and the ledger's `dbtls.go` (copied from the tree at a2fca281). `golang.org/x/crypto` v0.62.0 added; pgx pinned at the siblings' v5.9.2.
- Deviations: DEV-1 (no `NodePgTime`), DEV-2 (`NonNull`; header character rule).

## Session 2026-12-25T07:58Z — sdd-execute, step 4 — Node-generated vectors for the pure packages; dbtls rules and guard

- Vectors generated by running the Node libraries (session tooling in the scratchpad): 11 mint, 246 verify, 43 bcrypt (4 written by Python bcrypt 5.0.0), 50 header, 314 wire cases. Every verify vector passed on the first implementation run.
- TDD red (naive: `encoding/json` payload, a syntax failure classed as an invalid signature, no `$2b$` prefix/length/truncation, first header value + `Atoi`, nil slices, HTML escaping): 79 subtests failed across the four packages → green: all pass; coverage 97.4 %.
- AC-1, 3, 4, 5, 6, 7, 9, 12, 13, 14, 15, 19 (DB TLS) pinned at package level. `dbtls` tests are byte-identical copies: red N/A.
- `ported-cases.tsv`: +20 rows (dbTls 14, roleWire 6).

## Session 2026-12-25T08:01Z — sdd-execute, step 5 — repository (pool, SQL, the two transactions, link insert)

- Six files; SQL text as in `identityServiceImpl.ts` (the last-admin guard, written twice there, is one constant). Deviation: DEV-3 (result conventions). TDD: RED/GREEN in step 6.

## Session 2026-12-25T08:13Z — sdd-execute, step 6 — repository unit suite, real-Postgres suite, identity-db-test

- pgxmock: every statement compared with the SQL text of the Node source (whitespace aside), its argument types, its no-row and error results; both transactions; `InsertLink` in 11 constraint/owner sequences.
- Real PostgreSQL (`identity-db-test`, one database per test, dropped at cleanup): 18 tests. TDD red: claim and insert on pool connections without a transaction → both races time out (8 open transactions wait for a third connection) and a failed successor consumes the token and the code; without the single-use conditions → **8 of 8** callers win → green: exactly 1 of 8, three rounds.
- The race tests carry a 15 s deadline so such a regression fails instead of hanging.
- AC-1, 5, 8, 9, 10, 11, 13, 14, 16 covered at this level. `ported-cases.tsv`: +13 rows.
- Deviations: none beyond the recorded database use.

## Session 2026-12-25T08:15Z — sdd-execute, step 7 — audit (best-effort ledger AppendEvent client)

- Explicit per-call metadata (`caller.First`, non-empty only), no interceptor, no deadline, detached from the caller; keepalive 30 s/10 s. The status code name comes from `genproto/googleapis/rpc/code` (already in the module graph).

## Session 2026-12-25T08:15Z — sdd-execute, step 8 — audit against a fake ledger

- `testdata.FakeLedger` (LedgerService over bufconn: records requests and headers, can fail, stall, stop), `testdata.CaptureMetrics`/`CaptureLogs` (DEV-4).
- TDD red (first raw header value sent even when empty, the caller's context, `status.Error` text, an idempotency key without a trace): `TestAppend_AbsentAndRepeatedHeaders`, `TestAppend_FailuresAre…/{status,unlisted event type}`, `TestAppend_OutlivesItsCaller` failed → green. (A first attempt did not compile and was discarded as evidence.)
- AC-17 (client half), `@AC-52 @294` (no deadline). `ported-cases.tsv`: +3 rows; the two OTLP log cases point at step 10 tests.

## Session 2026-12-25T08:18Z — sdd-execute, step 9 — gRPC service (26 handlers) and cmd/server

- 26 handlers written from design § Per-RPC entries 1–26; server options, keepalive, gzip and health in `service.NewGRPCServer` (D-1). `cmd/server` boots in the D-19 order. Deviation: DEV-5 (`secretMissing` is a `Server` field).
- Gates: config wiring exit 0 with no identity `unattributed`; no config read outside `internal/config`; no reflection, no `MaxConnectionIdle`; 26 RPC methods.

## Session 2026-12-25T08:31Z — sdd-execute, step 10 — RPC behavior over mutual TLS, service dbtests, boot order

- Harness: the production `NewGRPCServer` over mutual TLS on bufconn, a fake store, a fake ledger, captured logs and metrics. Every case compares status, reply, store calls, counters, log lines and audit events.
- All 26 RPCs covered; 5 real-PostgreSQL service tests (8-way refresh, 8-way exchange and OAuth refresh, a cancelled caller while the pool is held, malformed ids, the seeded admin row), `-count=3` all pass.
- TDD red: ten handler mutations, each caught by a named test — gate after validation; admin audit in a goroutine; no detach; SAN gate also accepting the admin scope; link audit before the reply; stored `aud` winning over the requested one; no `aud` on OAuth refresh; `aud` on a login token; `secret_missing` logged each time; an expired token not revoking.
- `ported-cases.tsv` is complete: 228 rows. A script ran the whole Go suite and confirmed that each named Go test exists and passes.
- Gates: lint 0 issues, race suite passes, coverage 97.7 %, `healthcheck` exits 1 with no server, Node suite 228/228.
- Deviation: DEV-6.

## Session 2026-12-25T09:01Z — sdd-execute, step 11 — golden transcripts recorded from Node, replayed on Go

- Ten transcripts (376 calls, 271 KB; one process and one fresh database each) recorded from `dist/index.js` at base `0db7a791` (`git diff --quiet 0db7a791 -- …/src …/package.json` clean) over mutual TLS, with a scripted config source, a fake ledger and an OTLP receiver owned by the recorder. Recorded **twice**: byte-identical after normalization, all ten (D-36).
- **Found: no audit event of the Node service ever reached the ledger.** Its request omits the `metadata` map and the generated encoder throws (`Cannot convert undefined or null to object`). Not known to the recon, the debate or any findings file; the Node unit tests replace the client. Decided under the operator's autonomy grant: Go sends the event → FR-12 letter (u), DEV-7; defect report in step 16. Grafana held no identity audit line or metric in the last 30 days, which neither confirms nor refutes it for the deployed service.
- (u) overrides are not hand-written: they come from a third recording of the same Node build in which a preload filled in only that map. Hand-written overrides: (p) `RevokeToken` with a numeric `user_id`, (q) `users.metadata` holding a list, and the wording of an unreachable ledger (grpc-go's). Letters used: p, q, u.
- First replay on the Go service: every difference was one of these; no other status, message, reply, row, log line, counter or audit field differed. Now 10 of 10 pass, twice, with `-race`.
- TDD: the replay is a characterization — red N/A — characterization. Comparator rules red against stubs (8 of 10 tests failed; the other two test request expansion and the files themselves) → green. The replay itself was checked with three faults in the service (a log text, a counter label, the audit source name): each failed it.
- Recording mistakes caught by reading the output before use: config integers sent as floats (every lifetime silently fell back to its default; `configValues` now panics on an unknown type), a row value that depended on elapsed time, tokens named by value.
- Cross-implementation run (Go binary on a fresh database; Node config, Node ledger and Node identity; one `JWT_SECRET`; password `pässword`):
  - `jsonwebtoken verify: ok` — HS256 only; the payload equals the reply's claims; no `aud`
  - Go token on Node `ValidateToken`: ok; Node token on Go `ValidateToken`: ok, `aud ""`
  - stored hash `$2b$10$…`, 60 characters: `bcrypt node: true`, `bcrypt python: True`; a hash written by Node logs in on Go, and a wrong password does not
  - ledger rows for one `CreateUser` on each service: `identity.user.created` from Go; none from Node
- Deviations: DEV-7, DEV-8.

## Ported-case dispositions

206 of 228 rows are `ported`; the other 22:

- **not-applicable** — a smoke check of the c8/compiled-JS test harness; Go tests compile with the package
  - `adminDirectory.test.ts`: ListAdminUserIds (SAN-gated, header-blind) > harness: the handler module loads
- **not-applicable** — grpc-js and grpc-go always hand the handler a metadata object, so the "missing metadata" branch is unreachable on both servers
  - `identityServiceImpl.test.ts`: getUserMetadata > rejects when call.metadata is missing
- **not-applicable** — the generated Go server interface makes a missing handler visible as Unimplemented; every RPC is called by the service tests
  - `identityServiceImpl.test.ts`: handler registration (smoke) > getUserMetadata is a callable method on the prototype
  - `identityServiceImpl.test.ts`: handler registration (smoke) > updateUserMetadata is a callable method on the prototype
  - `identityServiceImpl.test.ts`: admin metadata handler registration (smoke) > adminGetUserMetadata / adminUpdateUserMetadata are callable prototype methods
- **not-applicable** — pins ts-proto's camelCase request objects; Go reads generated struct fields and has no second spelling
  - `identityServiceImpl.test.ts`: adminUpdateUserMetadata (AC-8) > reads user_id via ts-proto camelCase (a snake_case-only user_id is not read → INVALID_ARGUMENT)
- **changed:a**
  - `telemetry.export.test.ts`: bridges a winston record to /otlp/v1/logs, and exporter failures stay off it
- **not-applicable** — the Go telemetry core writes no startup line naming the OTLP endpoint; feature 329 AC-1 lists Node and Python services only
  - `telemetry.export.test.ts`: AC-1: startup log names SDK default when OTEL_EXPORTER_OTLP_ENDPOINT is unset
  - `telemetry.export.test.ts`: AC-1: startup log names SDK default when OTEL_EXPORTER_OTLP_ENDPOINT is empty
- **not-applicable** — a Go metric exporter must implement Temporality and Aggregation, so an inner exporter without selectors cannot exist
  - `telemetry.hostProvider.test.ts`: omits selectors the inner exporter does not define
- **not-applicable** — RpcDurationProcessor, which derives rpc.server.duration from ended spans and creates its histogram lazily, has no Go subject; otelgrpc's stats handler records the histogram
  - `telemetry.test.ts`: histogram is created on first onEnd, so a pre-provider span records nothing and a later one does
- **not-applicable** — the status derivation from span data is the Node RpcDurationProcessor's and the shared vectors apply to python and node only; otelgrpc records the real RPC status, asserted by TestServerDurationRecordsStatusCode
  - `telemetry.test.ts`: rpc status vector: ok
  - `telemetry.test.ts`: rpc status vector: abort NOT_FOUND
  - `telemetry.test.ts`: rpc status vector: unhandled ValueError
  - `telemetry.test.ts`: rpc status vector: deadline-expired cancel
  - `telemetry.test.ts`: rpc status vector: client cancel
  - `telemetry.test.ts`: rpc status vector: node error without code
  - `telemetry.test.ts`: rpc status vector: node string code
  - `telemetry.test.ts`: rpc status vector: ERROR status only
- **not-applicable** — grpcStatusCode is a helper of the Node span processor; no Go code reads a status code from span attributes
  - `telemetry.test.ts`: grpcStatusCode: out-of-range and non-integer attributes fall back
- **not-applicable** — the span-kind and rpc.system filter belongs to the Node span processor; in Go only the server stats handler records rpc.server.duration
  - `telemetry.test.ts`: non-SERVER and non-grpc spans are ignored
- **not-applicable** — asserts that Node's AsyncLocalStorage context manager carries the active span across queueMicrotask; Go passes the span explicitly in context.Context
  - `telemetryInstruments.test.ts`: an active span survives queueMicrotask

## Session 2026-12-25T09:02Z — sdd-execute, step 12 — ported-case ledger closed

- The case list regenerated from the Node tree equals column 1–2 of `ported-cases.tsv`: 228 cases, one row each, after one row whose suite name was missing was corrected (its Go test was right); per-file counts as in the spec. No missing Go test, so no test was added and TDD is N/A.
- 206 `ported`, 1 `changed:a`, 21 `not-applicable` (§ Ported-case dispositions). design.md: one pointer line added, nothing else changed since its approval.

## Session 2026-12-25T09:15Z — sdd-execute, step 13 — memory measured, 96m/72MiB selected

- **Selected: `mem_limit: 96m`, `GOMEMLIMIT: 72MiB`** — highest VmHWM of three runs 73.8 MiB (≤ 80 MiB, FR-11). The 96 MiB fallback runs were not needed.
- Scenario (D-24): native binary built as in the Dockerfile, `GOMEMLIMIT=72MiB`, `DB_POOL_MAX=2`, `OTEL_ENABLED=true` against a local OTLP sink, the real Node config service, a fresh database with all migrations and 1,000 users of about 8 KiB metadata each. Load generator: `@grpc/grpc-js` over mTLS. All calls answered without error in every run.

| Phase | Run 1 VmRSS / VmHWM | Run 2 | Run 3 | Node, one run |
|---|---|---|---|---|
| idle 60 s | 24.4 / 24.4 | 25.1 / 25.1 | 25.1 / 25.1 | 77.5 / 92.2 |
| 64 callers, 20,000 Validate/Refresh | 34.2 / 34.8 | 34.0 / 35.1 | 32.7 / 35.7 | 138.4 / 138.4 |
| 16 callers, 500 logins | 31.9 / 34.8 | 32.8 / 35.1 | 32.5 / 35.7 | 139.1 / 139.1 |
| 16 callers, 500 ListUsers (8 MB replies) | 68.4 / 73.4 | 69.3 / 72.0 | 70.5 / 73.8 | 209.9 / 209.9 |
| 200 admin mutations, ledger down | 68.4 / 73.4 | 69.4 / 72.0 | 70.5 / 73.8 | 210.4 / 210.4 |
| 64 admin mutations, ledger accepts and never answers | 63.5 / 73.4 | 69.4 / 72.0 | 70.5 / 73.8 | 108.8 / 210.6 |
| idle again 60 s | 63.5 / 73.4 | 69.4 / 72.0 | 70.6 / 73.8 | 109.0 / 210.6 |

  (MiB. Node ran without the homelab's `--max-old-space-size=96`, so its peak is not what the homelab container reached; its idle figure is comparable.) After a ListUsers burst Go keeps the memory it reached: the limit is not crossed, but idle RSS after such a burst is about 70 MiB, not 25.
- **Stalled ledger — correction to the design's Open Risk.** Go: 64 events parked at the ledger, 64 of 64 callers waited until their own 8 s deadline; no measurable memory growth from 64 parked handlers. Node, same phase: 0 events reached the ledger and all 64 callers were answered within 117 ms, because every audit event failed in serialization before it was sent (FR-12(u)). So "a stalled ledger parks admin handlers" is what the Node code was written to do (no deadline, `@AC-52 @294`) but not what it did: the exposure becomes real with this port. It is reported that way in the Step 16 defect report, not as preserved behavior.

## Session 2026-12-25T09:21Z — sdd-execute, step 14+15 — atomic cutover to the Go service, with its guards

- **Precondition (D-35) met:** PR #1718 is in the tree; the "Deploy to homelab staging / deploy" job of its `Deploy dev` run succeeded at 2026-12-25T08:48Z — https://github.com/davcs86/xstockstrat/actions/runs/51748809436 (the run as a whole is red because of the known DigitalOcean job, PR #1719). `main-dev` was merged first. `dbtls.go` equals the ledger's, the Step 1 copies equal portfolio's.
- Cutover list of Step 14 applied as written. The lockfile change only removes lines (439), one importer.
- RED/GREEN: the UI guard failed on the missing `services/xstockstrat-identity/src` ("no tests") → 16 passed; the three identity oracle cases 3 failed with the old oracle → 3 passed. Homelab, bootstrap and watcher-copy suites: 172 passed. UI 1,243 passed / 2 skipped, notify 437 passed.
- **Image (fallback 2a):** `docker compose build` pulled both base images but `go mod download` cannot verify the sandbox proxy's certificate inside the build. The image was built from a copy of the Dockerfile that differs in the two spec-named lines (module cache as a build context, `GOPROXY=off`): 35 MB. `docker compose up --wait` → healthy, 0 restarts; `/app/service healthcheck` in the container → exit 0; `ls` → not found in the image. Config and the Go ledger ran natively on the host (`extra_hosts` in a scratch override, `--no-deps`), so compose's own `depends_on` start was not exercised. The first build of the unmodified Dockerfile is the post-merge `Deploy dev` run — see Open Threads.
- `scripts/check-watcher-copies.py`: `ruff format` puts the now single-file `node` group on one line.
- Correction of a citation used in design.md, debate.md and earlier entries: the durable rule "the AppendEvent call still has no deadline" is `@AC-24 @feature-294`, not `@AC-52 @294`.
- Local dev certificates were regenerated: an earlier listing of environment variables had printed fragments of the container-local identity key (git-ignored, throwaway CA, never deployed).

## Session 2026-12-25T09:27Z — sdd-execute, step 16 — docs, constitution, behavior note and defect reports

- Docs re-pointed to the Go service (platform constitution and patterns, setup, runbooks, `.claude`, identity's CLAUDE.md, constitution and findings; IDENTITY-18..22 added). Behavior note and six defect reports written under `docs/reports/2026-12-25-identity-*`: five open, one resolved by this feature (audit events never delivered).
- **Found: letter (v).** The shared Go log bridge exports DEBUG to Grafana Cloud, which the Node service did not. Added to FR-12 (DEV-9) and to the existing open report for the other Go services. The closed list is now (a)–(v), 22 items.
- The auth-code, audience, password and link reports rest on reading the code; their reproductions were not run. The stalled-ledger and undelivered-audit reports are measured.
- Checks: `check-context-map` OK; `check-config-wiring --doc-check`, `check-otel-produced-signals`, `check-watcher-copies` exit 0; markdownlint: the two emphasis-style findings left in identity's findings file were there before; none added; the leftover-path greps match Resolved/history entries only; UI lint 0 errors.

## Session 2026-12-25T09:37Z — sdd-execute, step 17 — live verification

- `internal/service/live_test.go` added: three env-gated checks; without `IDENTITY_LIVE_ENDPOINT` all three skip. Lint 0 issues, race suites ok, coverage 97.7%.
- Config and the Go ledger ran natively, identity in its container on :50058. No image could be built from the unmodified Dockerfile here (step 14).

```text
# 1 healthcheck
container healthcheck exit=0
binary healthcheck exit=0
# 2 config service unreachable
config-gate rc=1 elapsed=91s accepted=0 healthy=0
config-gate PASS            (last line: ERROR "Fatal error" "config snapshot timeout: 1m30s elapsed")
# 3 30 s pings, no stream, 180 s
--- PASS: TestLive_KeepaliveIdlePings (180.02s)      too_many_pings / ENHANCE_YOUR_CALM: 0
# 4 collector unreachable, DB_POOL_MAX unset, 16 callers for 5 s
otel-unreachable healthcheck exit=0
--- PASS: TestLive_AtMostTwoDatabaseConnections (5.01s)
--- PASS: TestLive_ValidateTokenStatuses (0.01s)
service exit after SIGTERM=0
# 5 user created by scripts/manage-users.py (Python hash $2b$10$), UI built and run on the host
login HTTP 200
wrong password HTTP 401
access_token cookies: 1
session page HTTP 200       (/trader; without a session: 303 to /auth/login)
refresh HTTP 200, session page after refresh HTTP 200
# 6 the image with --memory 96m --memory-swap 96m, GOMEMLIMIT=72MiB, step 13's scenario
idle 60 s                   VmRSS 25.1  VmHWM 25.1 MiB   container  8.1 MiB
64x Validate/Refresh 20000  VmRSS 34.0  VmHWM 35.2 MiB   container 16.4 MiB
16x ListUsers 500           VmRSS 73.1  VmHWM 73.1 MiB   container 55.3 MiB
64x admin, ledger stalled   VmRSS 71.4  VmHWM 72.6 MiB   container 53.8 MiB
every call answered; stalled ledger: 64 of 64 callers hit their own 8 s deadline
OOMKilled=false Running=true Restarts=0 Memory=100663296
```

- The first run of block 6 drove no load: the driver loaded grpc-js from identity's `node_modules`, which the cutover removed. It now uses notify's; the figures above are the second run.
- The test user and the scratch database were removed afterwards.

## Session 2026-12-25 — close-out

- **C-16 promotion**: 14 scenarios → `services/xstockstrat-identity/acceptance/identity-go-port.feature`, `@AC-20` →
  `platform.feature`. Not promoted: duplicates of 242/265/294/319/345 rules (AC-5, 10, 15, 23), one-time checks
  (AC-3, 21, 22), and AC-11, which would pin an open defect as a guarantee.
- **Beyond the signed CHANGE list** (approved by session under the autonomy grant): notify replaces identity in the
  Node harness rules (`@AC-3..6 @252`) and carries the winston row of `@AC-11 @274`; dropping identity alone would have
  left the outlines without rows. Each notify claim was run: unloadable import → exit 2, coverage 91.27 %, compiled
  subject deleted → exit 1 with `# pass 0`, a WARN inside a span exported with the span's trace id.
- The mutation named in `@AC-1 @252` was run: `TestRotateRefreshToken_OneOfEightConcurrentCallersWins` fails.
- **Letter (v) withdrawn**: `main-dev` gained the log bridge INFO floor (feature 399); identity took it (DEV-9).
  The closed list was then (a)–(u); (u) was withdrawn later, see the next session.
- Status: in-progress → code-completed.

## Session 2026-12-25 — close-out, letter (u) withdrawn and cross-build replays

- **Decision reversed: audit events stay undelivered** (DEV-10). Step 11 had decided, under the autonomy grant, to
  send them. The orchestrating session held the pull request for it: the owner's instruction is to preserve the logic
  and report bugs. FR-12 has 20 items, (a)–(t); the defect report is open with the decision the owner has to take.
- RED: with the (u) overrides removed, the replay failed on every audited step of `admin`, `external`, `metadata`,
  `production` and `ledger_down`. GREEN: 10 of 10 transcripts against the unmodified recording; the binary no longer
  depends on the ledger contract (`go list -deps ./cmd/server`).
- `@AC-17` now describes the failure and is not promoted: like `@AC-11` it would make an open defect a guarantee.
  `@AC-8 @feature-043` ("every user-management action writes a ledger audit event") is **not** satisfied, before or
  after this port.
- `ported-cases.tsv`: 203 ported, 1 ported without its payload assertion, 1 changed under (a), 23 not applicable.
- **Cross-build replays, both directions** (Node `dist/index.js` at `0db7a791` and the Go binary, one database, one
  `JWT_SECRET`, `auth.mode` `both`, 34 of 34 checks passed; 17 per direction):
  - first-party refresh token issued by one build, rotated by the other, and its successor rotated back;
  - OAuth client and code created on one build, code exchanged on the other, refresh token rotated both ways;
  - SSO link written by one build and resolved by the other; `IssueSessionForUser` session validated and refreshed on
    the other, and refreshed back;
  - a rotated token and a redeemed code are refused by both with the same status and message;
  - access tokens from each path validate on the other build.
- Test users, clients and tokens were removed and `auth.mode` restored to `local`.
- **CI secret scan**: gitleaks reported 213 findings, all in the generated `vectors/{jwt_mint,jwt_verify,bcrypt}.json`.
  Checked before allowlisting: no token is signed with a platform key, the test keys and passwords stand in the same
  files, and the rest are deliberately invalid. `.gitleaks.toml` names the three files by exact path; the same token
  in a sibling file is still reported (gitleaks 8.24.3, the CI version).

## Session 2026-12-26 — staging rollout verified

- Merged as `4c0904f` (#1736). Its own deploy (run 51768841922) stopped at "Join the tailnet": the homelab login server
  answered 502 from 2026-12-25 to 2026-12-26, so nothing was shipped. Run 51903540404 (`2929b22`) shipped it, 05:56:54Z.
- Boot on staging: `db-tls: verifying…`, `Config snapshot received`, `Database connected`, listening on 50058, healthy.
- Real traffic on Go, every call with code 0: `ResolveExternalIdentity`, `GetUserMetadata`, and one owner sign-out and
  sign-in at about 06:37Z: `RefreshToken` 1, `RevokeToken` 1, `IssueSessionForUser` 1.
- Not exercised by real traffic: `AuthenticateUser`, the OAuth client and code RPCs, `ListAdminUserIds` (notify has no
  `IDENTITY_ENDPOINT` on homelab, see its defect report) and every admin write. Staging memory was not measured.
- Trap: after a redeploy Prometheus still returns the old process's counters for about five minutes. Compare the
  series over time before counting a call as served by the new build.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
