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

## Session 2026-12-25 — sdd-design (in progress)

- Tree: `claude/ingest-go-port-1798181445@1748a7f`, based on `origin/main-dev@0db7a79` (0 behind).
- Phase 0 Recon: wrote recon.md from four scouts (language couplings, Go conventions, tests/telemetry/
  schema, existing business rules).
- **Runtime probes against the running Python service** (native, Python 3.13 env for vectors; the
  service `.venv` uv creates locally is 3.12, the image is 3.13 — vectors and recordings use 3.13):
  - Unhandled handler errors → UNKNOWN `Unexpected <class '…'>: …`.
  - `page_token` lexical edges and `NormalizeRawData` error texts — recon § Verified runtime facts.
  - Keepalive: the Python server answers 30 s idle pings with GOAWAY `too_many_pings` at ~90 s;
    the Go server will accept them → FR-10(e) is a real difference.
  - `MessageToDict` (protobuf 6.33.5) keeps integral floats as floats (`{"k": 3.0}`); asyncpg binds a
    float to NUMERIC by exact binary expansion (0.0045 → `0.004`, 0.0005 → `0.001`); jsonb text orders
    keys by length then bytes; root log level INFO → no DEBUG record is emitted or exported.
  - Idle baseline, native Python, telemetry off: VmRSS 57.7 MiB, VmHWM 64.4 MiB.
- Phase 1 round 1: proposer + adversary (19 objections, no Floor breach). Synthesis in debate.md:
  D-1..D-21 settled, R-1..R-14 locked, O-2/O-5/O-7/O-14/O-16 carried into round 2.
- Gate after round 1 (session under the operator's autonomy grant): run another round (full mode
  mandates two).
- MCP probe (real Python client, mcp 2.2.0, against a raw Streamable-HTTP server): offers protocol
  `2025-11-25`, `User-Agent: python-httpx2/2.12.0`, clientInfo `mcp`/`0.1.0`; sequence initialize →
  initialized → GET (standalone stream) → tools/call → tools/list (output-schema refresh) → DELETE;
  a list, string or number `structuredContent`, or a result without `content`, raises (the source
  fails with `unhandled errors in a TaskGroup (1 sub-exception)`); a bare `NaN` is accepted in
  `structuredContent` and in the text block; an `isError` text result fails in `json.loads`.
- Phase 1 round 2: proposer (resolutions for O-2/5/7/14/16) + adversary (10 objections, no Floor
  breach, one register violation fixed in synthesis, one petition). debate.md: D-22..D-30, R-15, R-16.
- **Gate after round 2 — REOPEN D-13 accepted** (session under the operator's autonomy grant):
  petition P-1 cites evidence not on record (Python stamps cancelled/expired RPCs 1/4, not UNKNOWN).
  D-13 is reopened; round 3 settles its replacement and the final FR-10 text (O-20, O-28).
- Phase 1 round 3 (narrow): D-31 replaces D-13; D-32..D-34; R-17; every objection closed; no Floor
  breach.
- **Gate after round 3 — design approved by session under the operator's autonomy grant.** Status:
  spec-ready → design-approved.
- **C-16 sign-off.** The CHANGE rows in design.md § Business Rules Touched follow from the operator's
  instruction to migrate ingest to Go. One of them, `@AC-2 @feature-323`, reverses an explicit operator
  ruling (O-2, "keep `noop.py`"): the file cannot outlive the Python service, the stored label stays.
  This session decided it under the grant; it is named in the final report so the operator can object.
- `main-dev` merged after the ledger port (#1718) landed; the Go template is now in tree.

## Open Threads

- [ ] MCP interop beyond the scripted servers — poller step, then staging.
- [ ] FR-12 memory pair — measurement step; write it into product-spec FR-12 and AC-16.
- [ ] `QueryExecModeExec` against real PgBouncer — staging, after merge.
- [ ] Shared-file conflicts with the parallel ports (identity, notify #1727, config #1726).

## Session 2026-12-25 — sdd-spec

- Generated implementation-spec.md with 21 steps (written inline in this session, which holds the
  design context, instead of in a forked agent). Status → implementation-ready.
- Key codebase findings: the ledger port gives the exact cutover file list and the `ledger-db-test` job
  to copy; seven sibling files are byte-identical by hash; dbtests can reset the `ingest` tables
  (unlike the append-only ledger), so golden ids are deterministic.
- FR-10 (j), (m), (r) gained three edges found while fixing package APIs, before any code was written.

## Session 2026-12-25 — sdd-review impl-spec (advisory)

- Result: 5 failures, 8 warnings, no Floor breach. All thirteen were fixed in the spec before Step 1 was
  committed (missing coupled files in Steps 19–20, runnable verification for 16–18 and 21, cutover
  instructions spelled out, C-03 stated in Step 11, scenario notes for AC-15 and AC-19).
- Unresolved ✗ / ⚠ carried into execution: none.
- Overlap findings: not re-scanned; the product-spec scan stands, and the only live overlaps are the
  parallel ports (identity, notify #1727, config #1726) on the shared cutover files, resolved at each
  merge of `main-dev`.

## Session 2026-12-25 — sdd-execute (sequential)

- **Steps 1+2** done. RED (naive implementation: a stored 0 not clamped, `go-ingest-` client id, no INFO
  floor): `TestIntKeysZeroHandling`, `TestWatcher_SubscribesToIngestNamespaceWithIngestClientID`,
  `TestInfoFloorDropsDebugOnly` fail. GREEN: 4 packages, counted coverage 95.7 %, lint 0 issues, copy,
  wiring and signal gates pass, Python suite unchanged.
- **Steps 3+4** done. RED: the first run against the Python vectors failed 60+ cases (CPython's C
  clock parser differs from its pure-Python twin: a fraction may follow any field, text before an
  offset is ignored; `int()` trims ASCII strings with C's `isspace`). GREEN on every vector, plus
  54,343 fuzzed timestamps and 100,000 fuzzed CSV/JSON payloads compared with Python 3.13 (session
  tooling, not committed). Counted coverage 95.3 %.
- **Steps 5+6** done. RED: mutation run — 17 single-line mutations of the planner, merge, limiter,
  denial, validation, health and result-selection rules; 14 were caught, one exposed a redundant
  condition (removed) and three exposed missing assertions (added). GREEN against every vector, the
  shared denial fixture and AC-9's literal values.
- **Steps 7+8** done. RED: `TestStatusCodesMatchTheSharedVectors` failed on the first run
  (`deadline-expired cancel` recorded CANCELLED): a client's timeout reset reaches a Go server up to
  39 µs before the server's own timer, while Python reports 0 s left in 300 of 300 calls (both
  measured). → DEV-1. Mutation run: 10 of 10 caught. Counted coverage 97.0 %.
- **Steps 9+10** done. RED: the first real-Postgres run failed on result-key order and rollback sequencing in the tests; a mutation run of 21 SQL changes left 4 alive (webhook marker exclusivity, two owner predicates on source health writes, claim lookup by direction), so assertions were added; all are caught now. GREEN in both exec modes, race detector on, 98.7 % of the package; NUMERIC and UUID behaviour match values recorded from asyncpg. → DEV-2.
- **Steps 11+12** done. RED: the first run of the suites found one defect in the new code — an `mcp_endpoint` without a scheme was repeated in the stored error — plus test races and one hand-computed expectation, which Python showed to be wrong (32, not 36). Mutation run: 54 single-line mutations of the engine, loops and MCP client; 8 survived at first, assertions were added for each, and all 54 are caught now. Counted coverage 96.1 %, race detector on, lint 0 issues. The config-wiring gate had been failing since Step 3: a map field called `values` reads as a config lookup to it; renamed. → DEV-3.
- **Steps 13+14** done. Handlers, boot and shutdown, with their tests in the same commit. The handlers were written before the tests, so RED is by mutation, not by first run: 45 mutations of handlers and boot code, each failing at least one test (or the build) after the tests were tightened (first pass left 9 alive: 6 in handlers, 3 in boot); one mutant is equivalent (the explicit gzip import is also made by the OTLP exporter; kept so the service does not rely on it). GREEN: `go test ./... -race`, dbtest `cmd/server` + `internal/repository` x3 with `-race`, counted coverage 96.4 %, lint 0 with and without the dbtest tag, watcher-copies / config-wiring / otel-signals gates exit 0. `backfill.Status` is int32 so an out-of-range `status_filter` cannot wrap; the repository suite passes with it in both exec modes. See DEV-4.
- **Steps 15** done. 15 scenarios (12 RPCs, 6 loop/boot actions) recorded from Python at a2fca28 on 2026-12-25 and replayed against Go: equal in every response, peer call (method, body, identity headers, order) and changed row, x4 with `-race`. 37 lettered overrides, all generated from a reviewed diff and each re-checked by the comparator: 35 of (b), 1 of (c), 1 of (i). Seeded faults (page size, job order, audit scope, event key) are caught by the replay alone. Pinned on purpose, because Python does it: a chunk left RUNNING at a restart is never fetched and its job still ends COMPLETED (`cancel_and_restart`); a job with no symbols is accepted and completes; the self-serve duplicate check is case-sensitive; a signal whose valid_until precedes valid_from is stored; a negative page_token fails with INTERNAL.
- **Steps 16** done. done. `ported-cases.tsv` lists all 487 Python test cases, none without a Go counterpart or a stated reason; the two checks of the step print nothing. The table exposed uncovered cases, closed with new unit and dbtest cases and four new recorded scenarios (`backfill_edges`, `owner_isolation`, `signals_no_window`, `source_edits`): 19 scenarios, 39 overrides (37 b, 1 c, 1 i), recorded again from Python. A comparison of every log text of both sources found a DEBUG line with the normalized symbol and two changed telemetry-setup texts; restored, and what remains is DEV-6. One new boot test was flaky (1 of 4 runs): a watcher left by an earlier test redialed a reused port and was counted as a database connection; the fake database now counts only PostgreSQL startup packets, 8 runs of 8 pass. Counted coverage 96.4 %, race detector on, lint 0 with and without dbtest, gates exit 0.
- **Steps 17** done. done. Selected pair: `mem_limit: 96m`, `GOMEMLIMIT: 72MiB` (peak 76,552 kB, under the 81,920 kB line fixed before measuring). Five-minute worst-case load (D-21), telemetry on, native processes, same machine, one after the other; VmHWM / VmRSS from /proc:

  | Process | Peak (VmHWM) | RSS at load end | RSS idle 60 s later | Queries answered | Calls cut at the end |
  |---|---|---|---|---|---|
  | Go, `GOMEMLIMIT=72MiB` | 76,552 kB (74.8 MiB) | 62,944 kB | 42,968 kB (42.0 MiB) | 68,785 | 0 |
  | Go, `GOMEMLIMIT=96MiB` | 77,720 kB (75.9 MiB) | 56,976 kB | 44,472 kB (43.4 MiB) | 59,106 | 1 |
  | Python | 131,220 kB (128.1 MiB) | 125,912 kB | 125,348 kB (122.4 MiB) | 14,612 | 5 |

  The load is closed-loop, so the faster Go service was given 4.7 times as many queries: its numbers are for more work, not less. Calls cut at the end are the harness's own five-minute deadline reaching the last calls; no call failed before it. VmHWM of a native process counts file-backed pages of the binary; the check inside a container at the chosen limit is part of Step 18.
- **Steps 18** done. done together with Step 19. The Python service, its tests and build files are gone; `tests/fixtures/self_serve_denial.json` stays. **Image substitution (sandbox):** build containers cannot reach the Go proxy, so `RUN go mod download` was replaced by a copy of the module cache with `GOPROXY=off`; every other line is the committed Dockerfile (38.8 MB). The first build of the unmodified file is the post-merge `Deploy dev` run. Container at `--memory=96m --memory-swap=96m`, `GOMEMLIMIT=72MiB`, same load as Step 17: a 5-minute run and a 2-minute run, `OOMKilled=false` in both; cgroup counters read in the second: limit 100,663,296, peak 58,396,672 (55.7 MiB), `failcnt` 0. The healthcheck inside the container is in Step 21.
- **Steps 19** done. done together with Step 18. RED on the Step 18 tree: `check-watcher-copies` and `check-otel-produced-signals` exit 1, agent `test_unavailable_pass_strings_match_backend_sources` and `test_peer_identity_copies_exist_and_are_identical` fail (`config-wiring` passes: it ignores entries of files that are gone). GREEN: all gates exit 0; scripts pytest 701 passed (three new `mem-limit:xstockstrat-ingest` mutations included), agent pytest 1048 passed, UI `backtestBackfill.test.ts` 33 passed, config-wiring node tests 76 passed, ingest dbtest and unit suites, coverage 96.4 %, lint 0. `actionlint` is not installed here; CI runs it.
- **Steps 20** done. done. Suites edited under the C-16 sign-off recorded in § sdd-design; 19 scenarios promoted to `services/xstockstrat-ingest/acceptance/ingest-go-port.feature`. Seven defects filed (`docs/reports/2026-12-25-ingest-*-defect.md`): a restart loses the chunk in flight and the job reports COMPLETED (SEV-2); resumed jobs ignore the job limit; cancel does not stop the remaining chunks; page request not validated; case-sensitive duplicate check; backfill without symbols completes; inverted validity window stored. `check-context-map` exits 0; the remaining `xstockstrat-ingest/app/` mentions are the frozen migration 041 and its catalog, test fixtures of the wiring gate, history rows and dated reports.
- **Steps 21** done. done, on the merged tree with the local config service and dev certificates. `healthcheck`: 1 while stopped, 0 while serving; inside the rebuilt container (`--memory=96m`, `GOMEMLIMIT=72MiB`) `docker exec … /app/service healthcheck` → 0, against a closed port → 1; `docker stop` exits 0. SIGTERM with a resumed job in its retry wait: exit 0 in 4 ms, job row 2 (RUNNING) before and after. Idle client with 30 s keepalive: READY for 200 s, no GOAWAY. `CONFIG_ENDPOINT=localhost:1`: exit 1 after 90 s (`config snapshot timeout: 1m30s elapsed`), port 50055 never bound (sampled each second; the detector reports the port when the service does serve).

## Session 2026-12-25 — before the merge

- **`noop.py` sign-off, corrected.** The orchestrating session objected that the autonomy grant does not cover
  reversing a named operator ruling (O-2 of feature 323), asked the operator, and relayed the answer: "yes, noop.py
  can go, keep going". Terms: the Python file goes, the stored label `app.extractors.noop` stays, and a Go test
  pins it (`TestEveryMediatedTypeStoresTheNoopLabel`: all five mediated types, register, update and read). This
  replaces the "decided under the grant" wording in § sdd-design. This session saw the answer only as relayed.
- **The other 25 lettered differences** were checked against the operator rulings recorded in the context logs
  and suites that name ingest, backfill, sources or telemetry: none contradicts one.
- **Handover from a running Python service** (session tooling: Python at `main-dev` stopped mid-run, then Python
  or Go started on the same database; SIGTERM and SIGKILL). Go did what a Python restart does, in all four runs:
  - Backfill, 9 chunks, stopped with 2 done, 3 in flight, 4 pending: the 4 pending chunks are fetched once, no chunk
    twice. **The 3 in flight are never fetched and the job ends COMPLETED** — the kept defect
    `ingest-resume-skips-chunk-left-running`. The rollout itself is such a restart, so merge while no backfill runs.
  - `mcp_client` poll stopped after 4 of 6 signals: 6 rows, 6 distinct, one event each.
  - A mediated signal sent again after the switch: `deduplicated`, same id, one row.
- **Independent parity review**: no lost data, crash or access leak; seven small differences, five fixed and two added to letter (j) → DEV-8.

## Session 2026-12-26 — staging rollout, reads and dedup verified

- Merged as `430e3455` (#1738); run 51908539051, Go ingest up since 06:26Z. No backfill was running at the switch.
- `QuerySignals` about 12 a minute, all code 0. `ManageSignalSource` answers ALREADY_EXISTS once per analysis start, as before.
- Duplicate check at the owner's request: signal 13333 (prnewswire_releases, DBX, watchlist), stored at 00:08Z by the
  Python service, was sent again. Go answered `signal_id` 13333, `deduplicated` true, so claims written by Python still match.
- Still open: a repeat stops before the commit of a new row, the source's fed counter and the `ingest.signal.ingested`
  event. The daily fundamentals batch (about 340 signals near 00:30Z) covers them.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26

## Session 2026-12-27 — daily batch verified, program closed

- The fundamentals batch of 00:32Z: 337 emitted by analysis, 0 failed; `IngestSignal` 337, all code 0, all `ingested`; the ledger's
  successful appends rose by 341 in the same five minutes (about 2 is normal). This closes the open write-path item above.
- AC-17 and AC-19 stay out of the durable suite: one compares with the removed Python service, the other is a one-time memory measurement.
