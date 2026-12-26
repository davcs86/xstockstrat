# Context: ledger-go-port

**Feature**: `docs/roadmap/features/393-ledger-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/393-ledger-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/393-ledger-go-port/implementation-spec.md`

---

## Standing operator instructions (session 2026-12-25)

- Task as given by the operator: migrate backend services to Go to reduce memory; keep only the
  Python service(s) that need NumPy/scientific/specialized libraries; preserve existing logic; do not
  fix bugs found along the way, report them through the SDD pipeline; "full autonomy for merging".
- **Operator confirmation (2026-12-25, in-session message: "Your assumptions are correct. Keep agent
  and analysis. Migrate analysis in a future feature, file it.")** — confirms the interpretation
  below and the program scope: port ledger, identity, notify, config and ingest; `indicators`,
  `agent` and `analysis` stay Python; an analysis port is filed as a future feature, not built.
  This is the explicit sign-off for the phase gates (P-04) and for the C-16 CHANGE items that follow
  necessarily from replacing the Node runtime (listed in recon.md / design.md).
- Interpretation recorded by the session (confirmed by the operator, above): the
  autonomy grant covers the SDD phase gates (P-04) and merges into `main-dev`; each self-approval is
  logged here as "approved by session under the operator's autonomy grant". Promotion to `main` is
  NOT covered.
- Development branch is the harness-assigned `claude/friendly-newton-lgk1l3` (the session may push
  only there), not `feature/ledger-go-port`.

## Session 2026-12-25T03:00Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- Measured baseline (sandbox, native processes, OTEL on, idle ~1 min): config 76, ledger 75,
  identity 78, notify 77 MiB (Node 22 locally; images use Node 24); portfolio (Go) 30 MiB.

## Session 2026-12-25T03:20Z — sdd-review product-spec

- First pass FAIL (criterion 2: status-code parity vs missing stream status; criterion 9: four open
  questions). Verified the Node behavior against the running service (ExportEvents, no start, 8 s
  deadline → DEADLINE_EXCEEDED after 8009 ms, no INVALID_ARGUMENT). Spec revised: FR-10 enumerates
  deliberate differences (a)(b)(c); open questions resolved; AC-15, AC-16 appended.
- Second pass PASS WITH WARNINGS; the three warnings (FR-10(a) chosen codes, config table reader +
  live mechanism, shared-copy registration wording) were folded into the spec.
- Product spec approved by session under the operator's autonomy grant. Status: draft → spec-ready.
- Overlap findings: no hard collision. Rebase-only file overlaps with 297 and 333
  (`packages/otel/produced-signals.tsv`, `.github/workflows/ci.yml`), 357 and 330 (`ci.yml`).
- Recommended design depth: full (≥2 affected services).

## Session 2026-12-25T04:10Z — sdd-design

- Phase 0 Recon: wrote recon.md (services: xstockstrat-ledger, xstockstrat-ui test; key reuse
  patterns: portfolio's byte-identical `watchcore.go`/`mtls.go`/telemetry core; `dbtest` helper and
  `portfolio-db-test` CI job).
- Phase 1 Grilling: 2 rounds (full). Chosen approach: pgxpool(1) + one listener goroutine with inline
  trimmed-row resolve + single-FIFO stream state machine in a counted package; golden transcripts
  recorded from Node for parity; memory limit selected by measurement. Rejected: R-1..R-9 (debate.md).
- Petition P-1 (reopen D-13 for AppendEvent) accepted at the gate → D-15.
- Product spec amended during design: FR-9 (limit selected by measurement), FR-10 closed list
  (a)–(q), AC-13/AC-14 reworded, AC-17 and AC-18 appended.
- Constitution rules touched: C-01, C-08, C-10, C-13, C-15, C-16, C-18, P-04, F-01, F-05, F-06, F-07,
  F-08. Floor breaches: none.
- Verified facts: Go OTel SDK v1.47.0 default histogram boundaries equal the Node bucket list;
  homelab DB server certificate is issued with a SAN (`homelab-platform/scripts/init_secrets.py:361`).
- Design approved by session under the operator's delegation. Status: spec-ready → design-approved.

## Session 2026-12-25T03:40Z — sdd-spec

- Generated implementation-spec.md with 17 steps. Status → implementation-ready.
- Tree: `claude/friendly-newton-lgk1l3@b16cfd1` (local-only branch — not on `origin`, so
  `tree-freshness.md` would name `main-dev` as TARGET; the tree was not switched because the feature
  artifacts exist only on this branch; `origin/main-dev@baf38f9` is an ancestor, tracked tree clean).
- No `codebase-discovery` subagent was available in this session: discovery ran inline with the same
  checklist, reusing recon.md and re-reading the lines the spec cites.
- D-23's ten phases map to spec steps 1-2, 3-4, 5-6, 7-8, 9-10, 11, 12-13, 14-15, 16, 17 (table in the
  spec). "step 7/8/9/10" in design.md, debate.md and the threads below are D-23 phase numbers.
- Key codebase findings:
  - `check-config-wiring.mjs --final` fails with `…:unattributed` for an unregistered Go read and
    passes with Node and Go readers of the same key registered side by side (run on a scratch copy
    of the tree); the copied `watchcore.go` needs no registry entry.
  - Coupled files recon did not list: `scripts/tests/test_homelab_release_env.py` (`MUTATIONS`, the
    oracle's negative cases — AC-13), `scripts/tests/test_bootstrap.py:163` (pins the first
    `NODE_SERVICES` entry), `.claude/skills/sdd-qa/reference/lang-node.md:3`,
    `.claude/skills/onboard/SKILL.md:165`, `.claude/skills/sdd-spec/reference/spec-template.md:163`.
  - `pgxpool.NewWithConfig` rejects a config not built by `pgxpool.ParseConfig` (pgx v5.9.2
    `pgxpool/pool.go:225`), so `dbtls` exposes both a pool config and a connection config.
  - Other homelab services keep `WAIT_FOR: … xstockstrat-ledger:50057` (a TCP wait; unaffected).
  - `go list ./...` in the service directory is not polluted by `node_modules`/`dist` (no `.go` files).
- Choices made by the spec where design.md left the detail open (for `/sdd-review impl-spec`):
  - Go config readers: `internal/config/config.go:StreamResolveTimeoutMs` (receiver `w`) and
    `internal/service/streams.go:ExportEvents` (receiver `s.cfg`).
  - The pgx implementation of the notifier's `Conn` lives in `internal/repository/listenconn.go`
    (uncounted, DB layer); `internal/notifier` stays free of pgx.
  - (superseded by the impl-spec revision below: sequences compare by `$seq.N` symbols) Golden comparison normalizes `sequence` (and page tokens) to offsets from the transcript's first
    append, like `event_id`: the dbtest database is shared, so absolute values cannot match.
  - `otel.go` keeps the Go core's instrumentation scope (`ledger`, Node used `xstockstrat.ledger`);
    nothing reads the scope name; reported under FR-10(p) in the Step 16 behavior note.
  - `docs/launch-pdfs/*.md` are left as they are (point-in-time sources of committed PDFs).
  - AC-12/AC-15 are covered in-process (keepalive policy values, boot order, the 90 s constant) and
    by live runs in Step 17 (3-minute ping run, 90 s exit, 2 connections).

## Open Threads

- [x] Memory limit pair (96m/72MiB vs 128m/96MiB) — D-23 step 7 = spec Step 13. Selected 128m/96MiB; confirmed in a container (Steps 14 and 17).
- [x] Unbounded subscriber FIFO defect report — D-23 step 9 = spec Step 16. Filed: `docs/reports/2026-12-25-ledger-stream-subscriber-queue-unbounded-defect.md`.
- [ ] DigitalOcean DB certificate SAN check note in the PR — D-23 step 8 = spec Steps 14/16.
- [x] UI export 400/403 end-to-end — D-23 step 10 = spec Step 17. Closed by the 6b run (session "live verification").
- [x] `/sdd-review ledger-go-port impl-spec` to confirm the spec-level choices listed in the sdd-spec session. Done (advisory review session; findings fixed before execution).

## Session 2026-12-25T05:00Z — sdd-review impl-spec (advisory)

- Result: 5 failures, 8 warnings (advisory — did not block). All were fixed in the spec before
  execution (step bodies freeze at execution, F-09):
  - Step 1 [x] unused `log/slog` import in the copied `otel.go`.
  - Step 2 [x] ported telemetry test referenced dropped helpers.
  - Steps 3/4/5/9 [x] D-10 millisecond helper applied to query `time_range` and export bounds;
    `event.FromProto` reproduces ts-proto's float conversion (differs from plain truncation within
    ~122 ns below a millisecond boundary and before 1970).
  - Steps 7/9 [x] `Replayer` signature aligned with the repository's `ReplayBatch`.
  - Step 8 [x] corrected: `from_sequence = 0` replays everything (Node behavior), not live-tail only.
  - Step 11 [x] golden replay made rerunnable (`{{run}}` namespace, `$id/$seq/$rec` symbols, scoped
    reads, explicit times, D-16 field binding).
  - Step 12 [x] dispositions in context.md with a pointer line in design.md.
  - Step 14 [x] exact file list; verification fallback for a sandbox that cannot build images.
  - Step 15 [x] RED-only mutations, typed declaration, Covers corrected.
  - Step 16 [x] five more language-coupled docs added to Files.
  - Step 17 [x] runnable live checks (`internal/service/live_test.go`, env-gated).
- Session decision on the Step 14 fallback: do NOT dispatch `Build homelab images` for the branch
  (it pushes all images and moves the shared `homelab-manual` tag). Pre-merge evidence is a locally
  built equivalent image; the unmodified Dockerfile's first build is the post-merge `deploy-dev.yml`
  run, watched by the session.
- Sandbox facts for execution: Docker daemon runs and can pull images, but build containers cannot
  reach package registries (egress proxy with a private CA) — hence the fallback. A migrated
  TimescaleDB is available at `postgres://xstockstrat:devpassword@localhost:5432/xstockstrat?sslmode=disable`;
  the Node config/ledger/identity/notify services run natively on 50060/50057/50058/50059 with dev
  mTLS certs under `certs/` (ignored).
- Overlap findings: unchanged from the product-spec review (rebase-only).

## Session 2026-12-25T05:40Z — sdd-execute (sequential)

- Mode: sequential, entered and confirmed by the session under the operator's delegation; one commit
  per step on `claude/friendly-newton-lgk1l3`, a single integration PR to `main-dev` at the end.
  Step implementation is written by one worker at a time; the session re-runs each step's
  Verification itself before committing.
- Step 1 done — Go module, byte-identical copies (`mtls.go`, `watchcore.go`, telemetry
  `shutdown/logbridge/hostlabel`), `config.go`, `otel.go` with the two ledger instruments; `go.work`,
  watcher-copies `go` group, `.jscpd.json`. BUILD + LINT clean (0 issues), cmp loop identical,
  check-watcher-copies "all groups byte-identical", config-wiring `--final` exit 0, Node suite
  unaffected (169 pass, 85.77% lines).
  - Dependency note: `go mod tidy` first resolved `otelgrpc` v0.73.0 / otel 1.48; pinned to
    portfolio's versions (otelgrpc v0.52.0, proto/otlp v1.11.0, protobuf v1.36.11).
- Step 2 done — config, mTLS and telemetry suites (covers AC-11, AC-15). TDD: red
  (`config_test.go:21: GRPCPort default: got "50052", want "50057"`; `client_id = "go-portfolio-…",
  want the go-ledger- prefix`; `serviceName() = "portfolio", want ledger`; `undefined:
  SetNotifyListenerUp`) → green (45 PASS, 0 FAIL; `-count=3` green). Coverage total 81.5% (gate 40%).
  Copied suites: red N/A — characterization of byte-identical code.
  - Deviation (minor): the ported watcher test `TestWatcher_AC27_…` was renamed
    `TestWatcher_IntWidensToFloatWithoutWarn` and uses key `f` instead of portfolio's
    `risk.max_drawdown_pct` (no portfolio domain literal in the ledger, C-13). `mtls_test.go` is a
    byte-identical copy (it names no service).
- Step 3 done — `internal/dbtls` (the only DB config constructor; TLS forced to `verify-full`,
  `RootCAs` on the config and every fallback, `PGSSL*` pinned empty, parse errors never echoed) and
  `internal/event` (row/NOTIFY conversions, millisecond helper reproducing ts-proto, page token,
  `JSON.stringify`-equivalent Struct writer). BUILD + LINT clean on the Step-3-only tree.
- Step 4 done — covers AC-2, AC-3, AC-11. TDD: red (naive implementation: `AC-6_missing:
  InsecureSkipVerify is set; got 1 fallbacks, want 0`; `error echoes the password`;
  `FromProto{1798000000 s, 123999900 ns} = …123 ms, want …124`; `sequence = 9007199254740992, want
  …993`; `ParsePageToken("+1") = (1, false, <nil>)`; 14 failing) → green (38 PASS, stable at
  `-count=5`). Coverage total 88.2%. Expected values for timestamps, `JSON.stringify`, `rowToEvent`
  wire bytes and `parseSequenceToken` were generated by running the Node code.
- DEV-1 logged: FR-10 gains (r) `__proto__` keys kept, (s) timestamp edges, (t) `DATABASE_URL`
  lexical edges (found while generating vectors from Node).
- Step 5 done — `internal/repository`: pool (default 1), append (plain + idempotent transaction with
  the duplicate lookup on the held connection, never following the caller's cancellation), query
  keyset, get, replay batch, export on a dedicated connection. BUILD + LINT clean on the
  Step-5-only tree.
- Step 6 done — covers AC-1, AC-3, AC-4, AC-17. TDD: red against a naive implementation (LEDGER-1:
  `Append did not return within 5s on a one-connection pool`; AC-17: `rows stored for order:late-… =
  0, want 1`; D-13/D-15: `statement ran under an ended context`) → green: 17 unit tests, 30 PASS in
  the dbtest-tagged run (13 real-PostgreSQL), 0 skipped; rerun twice and at `-count=5`. With the URL
  unset and `CI=true` the suite fails instead of skipping. Coverage total 88.2%.
  - Verified on the real database: a malformed `event_id` yields the same server text as Node
    (`invalid input syntax for type uuid: "not-a-uuid"`).
- DEV-2 logged. Pre-existing defect found: `stream_key` longer than 49 characters cannot be appended
  (`pg_notify` channel-name limit) — to be reported in Step 16.
- Step 7 done — `internal/notifier` (listener goroutine, ordered queue, inline trimmed-row resolve,
  per-subscriber unbounded FIFO, `Stream` state machine) and `repository/listenconn.go`; reader
  `internal/config/config.go:StreamResolveTimeoutMs` registered in `scripts/config-wiring.json`.
  BUILD + LINT + `check-config-wiring --final` clean on the Step-7-only tree.
- Step 8 done — covers AC-5, AC-6, AC-7, AC-8, AC-9, AC-18. TDD: red against a naive `Stream`
  (AC-18 `row 2501, queued before the reconnect, was delivered after row 1000`; gap-mid-replay
  `delivered 1001 rows [… 999 1000 1501]`) → green. Notifier unit suite 43 PASS; `-race -count=30`
  clean; dbtest-tagged run 38 PASS (8 new listener tests on the real trigger), 0 skipped.
  Coverage total 92.0% (`internal/notifier` 100%). 17 hand mutations of notifier/stream/config each
  killed by a test.
  - Port ledger so far (Step 12 input): 43 runtime cases of `eventNotifier`/`eventRowResolver`/
    `streamResolveWired`/`db/streamResolve` → 36 `ported`, 2 `changed`, 5 `not-applicable`.
- DEV-3 logged: FR-10 gains (u); (c) covers UNAVAILABLE text.

## Session 2026-12-25T07:10Z — main-dev merge and re-spec of pending steps

- `origin/main-dev@93a7722` merged into the development branch (merge `5b820df`, no conflicts): it
  carries feature 391 (xstockstrat-ui rewritten on SvelteKit) and a defect report on the deploy
  workflows. `scripts/ledger-guard.py --own-slug ledger-go-port`: clean. Gates, the Go suites and the
  Node suite re-run green on the merged tree.
- Re-spec (sequential-mode §5.3, pending steps only, before they execute): Steps 14–17 and the
  preamble re-cited against the merged tree — UI guard test now
  `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts` (run with `pnpm run test:unit`,
  typecheck by `svelte-check`), export BFF route `src/routes/trader/api/ledger/export/+server.ts`,
  `ci.yml` and doc line numbers shifted, lockfile check diffs against `HEAD`. Steps 1–13 untouched.
- Known stale citations in done steps (not edited, F-09): Step 4 cites the pre-391 guard path;
  Step 6 cites `ci.yml:1103` (now `:1102`).
- Operator message 2026-12-25 (in session): "keep going, merge PRs without my approval" — the
  integration PR is merged by the session once `CI Gate` is green on an up-to-date branch (ruleset:
  squash only, 0 required approvals).
- Deploy facts for the post-merge check: on `main-dev` the image build precedes both deploys; the
  DigitalOcean deploy step fails on every push (defect report
  `docs/reports/…deploy-workflows-fail-at-the-digitalocean-step…`, PR #1719) while "Deploy to homelab
  staging" succeeds — the homelab job is the rollout to watch.

## Session 2026-12-25T08:00Z — sdd-execute (sequential), continued

- Step 9 done — `internal/service` (five RPCs mapping repository/notifier results to the Node
  statuses) and `cmd/server` (boot order, mTLS, keepalive enforcement 10 s + 30 s/10 s server pings
  with no idle limit, health service, no reflection, `healthcheck` subcommand, 5 s shutdown);
  readers `internal/service/streams.go` (`export.enabled`, `export.max_window_days`) registered in
  `scripts/config-wiring.json`. BUILD + LINT + `check-config-wiring --final` clean on the
  Step-9-only tree (without the receiver the gate exits 1 with two `unattributed` lines).
- Step 10 done — covers AC-1..AC-5, AC-9..AC-12, AC-15..AC-17. TDD: red against a naive
  implementation (20 failing; AC-16 `error = <nil>, want InvalidArgument "window exceeds
  ledger.export.max_window_days"`; AC-2 `stored owner = "", want "u-7"`; AC-11 `run = mtls config: …,
  want the db-tls DATABASE_CA_CERT error`; AC-12 `keepaliveParams = {MaxConnectionIdle:1m0s …}`;
  D-10 `query from T+400µs = []`) → green: 45 unit PASS (`-race -count=5`), dbtest-tagged run 84
  PASS, 0 skipped. Coverage total 94.0%. 33 hand mutations all killed.
  - Smoke run of the built binary (port 50157, real config service + database): `Config snapshot
    received`, `Database connected`, `Event notifier started`, `Ledger gRPC service listening on
    port 50157`; `healthcheck` exit 0 while serving, 1 after SIGTERM; SIGTERM exit 0 in 9 ms idle and
    3.0 s with an open stream; ExportEvents with no start → INVALID_ARGUMENT in 10 ms; with OTel on
    and an unreachable collector it serves and holds 2 database connections.
  - Port ledger (Step 12 input): 67 runtime rows of `ledgerServiceImpl`/`dbTlsBoot`/
    `db/queryPagination` → 58 `ported`, 6 `changed:a`, 3 `not-applicable`.
- DEV-4 logged: FR-10 gains (v).
- Step 11 done — covers AC-14. Golden transcripts recorded from the Node service at `baf38f93`
  (`git diff --quiet baf38f93 -- src package.json` exits 0): `main.json` 35 steps (AppendEvent 8 + 4
  while a stream is open, GetEvent 9, QueryEvents 11, StreamEvents 3, ExportEvents 4) against the
  running Node ledger; `export_disabled.json` 1 step against a second Node ledger instance fed by a
  stand-in config service serving `export.enabled=false` (the real config service was not touched;
  both extra processes stopped afterwards). Each file was recorded twice, byte-identical.
  - Replay on Go: every step matches Node except two `go` overrides, both letter **(a)**, fields
    `code`+`message`: `export-without-start` (Node 4 `Deadline exceeded` → Go 3 `window exceeds
    ledger.export.max_window_days`) and `export-while-disabled` (Node 4 → Go 9 `ledger export is
    disabled`). No (c) override was needed: `GetEvent "not-a-uuid"` matches Node exactly. No
    difference outside FR-10 was found.
  - TDD: comparator rules red against a stub (39 FAIL) → green (51 PASS); replay: red N/A —
    characterization. Replay green at `-count=2` and `-count=20`; ten hand mutations of the
    transcripts all rejected. Coverage total 94.0%; full dbtest run 0 FAIL, 0 SKIP.
  - Provenance note: recorded on Node v22.24.0 (the sandbox's runtime; images pin Node 24) and on
    the shared dbtest database, every read run-namespaced.
  - Deviation (wording only): the step's Verification comment says override letters "a-q"; FR-10
    now runs (a)–(v) (DEV-1, DEV-3, DEV-4). Letters used: `a`.
- Step 13 done — memory measurement and limit selection (D-18). Binary built from `4a1ac3d`,
  native process, `DB_POOL_MAX=1`, OTel on with an unreachable collector, separate database
  `xstockstrat_mem` seeded with 200,000 events (198,000 ≈1.03 KiB and 2,000 ≈16.4 KiB payloads; five
  portfolio event types × 20,000, four other types × 25,000; 50,000 owned by one user inside a
  300-day window). Driver (session tooling, not committed): six `from_sequence=0` streams (five
  filtered by the portfolio types, one unfiltered), one 50,000-row export, one subscriber that never
  reads, 10,000 appends of 1 KiB during and after the replays (75 s).

  | Run | GOMEMLIMIT | Rows at start | VmHWM | Final VmRSS | Slowest / p99 append |
  |---|---|---|---|---|---|
  | 1 | 72MiB | 200,000 | **80.21 MiB** | 69.7 MiB | 308 / 202 ms |
  | 2 | 96MiB | 210,000 | 81.39 MiB | 69.9 MiB | 213 / 162 ms |
  | 3 (repeat) | 96MiB | 220,000 | 80.41 MiB | 70.6 MiB | 220 / 166 ms |
  | 4 (extra) | 72MiB | 230,000 | 79.66 MiB | 68.8 MiB | 221 / 176 ms |

  Idle VmRSS 60 s after a fresh boot: **27.2 MiB** (Node baseline 75 MiB). In every run all six
  streams ended on their expected last sequence with exact counts and no reconnect, the export
  returned 50,000 rows, all 10,000 appends succeeded.
  - Decision rule applied as written: the 72MiB run fails only on VmHWM (80.21 > 80 MiB, by
    0.21 MiB); the 96MiB runs pass twice (≤ 108 MiB). **Selected: `mem_limit: 128m`,
    `GOMEMLIMIT: 96MiB`** — the limit drops 160 → 128 MiB (−32 MiB of the 3072 MiB budget), not to
    96 MiB. The rule was fixed before measuring and a 0.21 MiB miss is still a miss; an ~80 MiB peak
    under a 96 MiB limit would also leave only ~16 MiB for kernel socket buffers on the platform's
    shared event store.
  - What the numbers say beyond the rule: `GOMEMLIMIT` never binds (GC heap goal peaked at
    53–54 MB), so both settings give the same peak; ~21 MiB of the peak is the file-backed binary
    (RssAnon peaked at 56–59 MiB); the peak comes from the first ~4 s (export + concurrent replays),
    not from the stalled subscriber. Replays took 4.7–5.5 s (filtered) and 13.2–15.8 s (unfiltered),
    the export 3.2–3.7 s.
  - **The measurement does not bound a longer subscriber stall (R-2)**: the never-reading
    subscriber's queue grows linearly, ≈3.3 KiB of RSS per queued 1 KiB event (RSS 50 → 70 MiB over
    10,000 appends; a control run without it stayed flat at 37 MiB). Reported as a defect in Step 16.
  - Not covered by this run: 16 KiB events appended live (trimmed-NOTIFY resolve under load); the
    in-container confirmation run at the chosen limit (done with the cutover image, Step 14/17).
- Re-spec of pending Step 16 (before it runs): one more defect report added to its Files and
  Instructions — `stream_key` longer than 49 characters fails the append (found in Step 6, DEV-2) —
  and the behavior note covers FR-10 (a)–(v) plus a "pre-existing observations" section.

## Session 2026-12-25T09:30Z — sdd-execute (sequential), cutover

- Steps 14+15 done (atomic unit) — covers AC-13 (and supports AC-12). Node sources and manifests
  removed (34 files); Go Dockerfile (distroless); `docker-compose.yml`, `deploy/homelab/compose.yml`
  (`mem_limit: 128m`, `GOMEMLIMIT: 96MiB`, exec healthcheck, no `WAIT_FOR`/`NODE_OPTIONS`),
  `render-assert.jq` (asserts both values), `.do/app*.yaml`; CI (Go lint/test matrix row, Go
  `ledger-db-test` triggered by `go-shared`, removed from the Node matrices, watchcore filter);
  `pnpm-lock.yaml` (only the ledger importer, `pg-cursor` and its types removed; frozen install
  passes); registries (`check-watcher-copies.py`, `.jscpd.json`, `config-wiring.json`,
  `produced-signals.tsv`, `bootstrap.py`); guards (UI `dbTlsPlatformGuard.test.ts`, homelab oracle
  tests, bootstrap tests).
  - TDD (Step 15): guard test red `ENOENT … scandir '…/xstockstrat-ledger/src'` → 17 passed; oracle
    mutations with the base oracle restored: 3 failed (`"mem-limit:xstockstrat-ledger" in "[]"`) →
    3 passed; bootstrap 3 failed → green.
  - Verification: BUILD ok, LINT 0 issues, coverage 94.0%, dbtests 0 FAIL / 0 SKIP, the three gates
    exit 0, scripts pytest 169 passed, UI lint 0 errors / typecheck clean / unit 1244 passed,
    hadolint and actionlint clean, shell-freeze and context-map checks pass.
  - Image evidence (fallback 2a, DEV-5): equivalent image built locally (34.5 MB), `docker compose up
    -d --wait` → Healthy; `exec /app/service healthcheck` → exit 0; `docker inspect` → healthy with
    test `["CMD","/app/service","healthcheck"]`; healthcheck against a closed port → exit 1.
  - D-18 in-container confirmation (`--memory=128m --memory-swap=128m`, `GOMEMLIMIT=96MiB`, full
    load scenario twice): `OOMKilled=false` both runs, cgroup peak 61.3 MiB (`failcnt=0`), VmHWM
    71.6 / 76.3 MiB, all six streams exact, export 50,000 rows, 10,000/10,000 appends, slowest
    append 240 ms. Open thread "memory limit pair" closed: 128m / 96MiB.
- DEV-5 logged.
- Step 12 done (scope expanded, DEV-6) — ported-case ledger `ported-cases.tsv`: 154 rows, one per
  Node test case at `baf38f93`. The first pass found 11 cases with no Go test in the ledger module
  (three asserted only in xstockstrat-trading on the byte-identical `watchcore.go`; eight nowhere).
  Ten got Go tests (`internal/config/{watchcore,dial}_test.go`, additions to `config_test.go`,
  `mtls_test.go`, `otel_test.go`, `instruments_test.go`, `cmd/server/main_test.go`), each shown to
  fail under a temporary mutation of the production code (liveness 45 s → "no 30 s liveness timer is
  armed"; backoff always reset → "14 stream opens in 10 s … want 2..5"; `MTLS_*` cached → "server saw
  the leaf "xstockstrat-test", want "xstockstrat-client-rotated""; `return err` on a failed telemetry
  init → "want boot to go on to the config gate"). The eleventh is a real difference: FR-10 **(w)**.
  Final: 130 `ported`, 9 `changed`, 15 `not-applicable` (no Go subject). Coverage total 98.2%.

## Ported-case dispositions

Step 12 (D-22). `ported-cases.tsv` holds 154 rows, one per `it(`/`test(` call declared under
`services/xstockstrat-ledger/src/__tests__/` at `baf38f93` (file names below are relative to that
directory): 130 `ported`, 8 `changed` and 16 `not-applicable`, of which 1 carries the
marker `UNCOVERED`: part of the Node behavior is not asserted by any test of the ledger module,
because the Go service does not have it. An `UNCOVERED` row is a gap to close, not a settled
disposition.

### UNCOVERED — Node behavior the Go service does not have (1)

- `telemetryInstruments.test.ts` — a throwing meter, instrument or observe callback never escapes the accessors — `changed:w

### Changed by an FR-10 letter (8)

- `eventNotifier.test.ts` — EventNotifier — trimmed-row resolve (feature 248) > the queue is cleared on reconnect: a stale result and the rows behind it are dropped — `changed:u` (Go: `TestNotifier_ConnectionLossDuringResolveGapsItsSubscribers`)
- `eventNotifier.test.ts` — EventNotifier — trimmed-row resolve (feature 248) > stale-drain guard: a stub enqueued on the new generation is resolved and delivered — `changed:u` (Go: `TestNotifier_StubOnReplacementConnectionResolvesThere`)
- `ledgerServiceImpl.test.ts` — exportEvents > AC-10 + AC-12 a: rejects with FAILED_PRECONDITION (code 9) when export.enabled=false — `changed:a` (Go: `TestExportEvents_DisabledIsFailedPrecondition`)
- `ledgerServiceImpl.test.ts` — exportEvents > AC-5: rejects with INVALID_ARGUMENT (code 3) + exact message when window exceeds max — `changed:a` (Go: `TestExportEvents_WindowIsComputedAndBoundAtTheMillisecond`)
- `ledgerServiceImpl.test.ts` — exportEvents > AC-2 ledger: a stored export.max_window_days=30 (default 365) rejects a 60-day window — `changed:a` (Go: `TestExportEvents_MaxWindowDaysIsReadFromConfig`)
- `ledgerServiceImpl.test.ts` — streamEvents onGap > ${label}, never a clean end() [×2: AC-7: no row → INTERNAL (13) | AC-6: read error → UNAVAILABLE (14)] — `changed:a` (Go: `TestStreamEvents_UnresolvedTrimmedRowEndsTheStreamWithAStatus`)
- `ledgerServiceImpl.test.ts` — streamEvents bounded replay > a failing replay SELECT destroys the call with that error after cleanup — `changed:a` (Go: `TestStreamEvents_ReplayFailureIsInternalWithTheDatabaseText`)
- `telemetry.export.test.ts` — bridges a winston record to /otlp/v1/logs, and exporter failures stay off it — `changed:b` (Go: `TestInitLogsExportFailure/bridge,_400_response`)

### No Go subject (15)

- `eventNotifier.test.ts` — test harness > imports the implementation under test — `not-applicable:asserts that the TypeScript module imports; a Go test file that does not compile fails the package`
- `eventNotifier.test.ts` — EventNotifier > one subscriber throwing does not break fan-out to others — `not-applicable:a Go subscriber is a FIFO the listener appends to and runs no callback on the listener, so it cannot throw into the fan-out; isolation from a stalled subscriber is asserted by TestNotifier_StalledSubscriberDoesNotBlockOthers`
- `eventRowResolver.test.ts` — test harness > imports the implementation under test — `not-applicable:asserts that the TypeScript module imports; a Go test file that does not compile fails the package`
- `eventRowResolver.test.ts` — streamResolveTimeoutMs (AC-9 clamp) > floors a fractional value — `not-applicable:GetInt returns an int64, so no fraction can reach the clamp; a float-stored value is a type mismatch that yields 2000 (asserted in TestStreamResolveTimeoutMs), as the real Node watcher also returned`
- `ledgerServiceImpl.test.ts` — test harness > imports the implementation under test — `not-applicable:asserts that the TypeScript module imports; a Go test file that does not compile fails the package`
- `ledgerServiceImpl.test.ts` — queryEvents > toSeq compares numerically and parseSequenceToken treats empty as first page — `not-applicable:four of its five assertions are on toSeq, which has no Go subject (a sequence is an int64, so the comparison is numeric by type and a '1e3' string cannot occur); the fifth, parseSequenceToken('') = first page, is TestParsePageToken_EmptyIsTheFirstPage in internal/event`
- `ledgerServiceImpl.test.ts` — streamEvents sequence normalisation > encodes a string int64 sequence from a pg row without throwing — `not-applicable:pgx scans BIGINT into an int64, so no string sequence reaches the encoder; an int64 sequence is carried exactly in TestToProto_KeepsASequenceAbove2To53Exact`
- `streamResolveWired.test.ts` — test harness > imports the implementations under test — `not-applicable:asserts that the TypeScript modules import; a Go test file that does not compile fails the package`
- `telemetry.export.test.ts` — AC-1: startup log names SDK default when OTEL_EXPORTER_OTLP_ENDPOINT is ${label} [×2: unset | empty] — `not-applicable:the Go telemetry core writes no startup line naming the OTLP endpoint; feature 329 AC-1 lists Node and Python services only`
- `telemetry.hostProvider.test.ts` — omits selectors the inner exporter does not define — `not-applicable:a Go metric exporter must implement Temporality and Aggregation, so an inner exporter without selectors cannot exist`
- `telemetry.test.ts` — histogram is created on first onEnd, so a pre-provider span records nothing and a later one does — `not-applicable:RpcDurationProcessor, which derives rpc.server.duration from ended spans and creates its histogram lazily, has no Go subject; otelgrpc's stats handler records the histogram`
- `telemetry.test.ts` — rpc status vector: ${vector.name} [×8: ok | abort NOT_FOUND | unhandled ValueError | deadline-expired cancel | client cancel | node error without code | node string code | ERROR status only] — `not-applicable:the status derivation from span data is RpcDurationProcessor's and the shared vectors apply to python and node only; otelgrpc records the real RPC status, whose integer code and shared bucket bounds are asserted by TestServerDurationRecordsStatusCode`
- `telemetry.test.ts` — grpcStatusCode: out-of-range and non-integer attributes fall back — `not-applicable:grpcStatusCode is a helper of the Node span processor; no Go code reads a status code from span attributes`
- `telemetry.test.ts` — non-SERVER and non-grpc spans are ignored — `not-applicable:the span-kind and rpc.system filter belongs to the Node span processor; in Go only the server stats handler records rpc.server.duration`
- `telemetryInstruments.test.ts` — an active span survives queueMicrotask — `not-applicable:asserts that Node's AsyncLocalStorage context manager carries the active span across queueMicrotask; Go passes the span explicitly in context.Context`

### Notes on `ported` rows

- Loop-declared cases: 11 declared calls stand for 32 runtime cases (`[×N: …]` in `ts_case`). The
  members of each loop share one disposition, so no row hides a weaker member; `go_test` names the
  parent Go test whose subtests or table cover them.
- `go_test` names one Go test per row. For the rows below a second test completes the assertion
  (the Node case checked the handler and the SQL, or the unit and the wire, in one test):
  - `eventRowResolver.test.ts` — resolveEventRow > issues one PK SELECT with the stub recorded_at text and query_timeout = 2B — `TestNotifier_ResolveReceivesStubTextAndCurrentTimeout`, with TestListener_TrimmedLiveRowResolvesToTheStoredRow
  - `eventRowResolver.test.ts` — resolveEventRow > propagates a 'Query read timeout' rejection unchanged — `TestListenConn_ResolveErrors/a_client-side_error_is_returned_as_it_is`, with TestNotifier_ResolveExpiryClosesConnectionAndResyncs
  - `ledgerServiceImpl.test.ts` — queryEvents > ownerOnly binds the caller x-user-id as a user_id predicate — `TestQueryEvents_OwnerOnlyScopesToTheCaller`, with TestQuery_ConditionsInOrderAndLimitPlusOne
  - `ledgerServiceImpl.test.ts` — queryEvents > ownerOnly with no caller binds the empty string (matches nothing) — `TestQueryEvents_OwnerOnlyScopesToTheCaller`, with TestQuery_ConditionsInOrderAndLimitPlusOne
  - `ledgerServiceImpl.test.ts` — queryEvents > flag absent leaves the SQL and params unchanged (internal callers) — `TestQueryEvents_FiltersReachTheRepository`, with TestQuery_ConditionsInOrderAndLimitPlusOne
  - `ledgerServiceImpl.test.ts` — queryEvents > @AC-7 an omitted page_token returns the oldest page in sequence order — `TestQueryEvents_PageSizeDefaultsAndIsCapped`, with TestQuery_ConditionsInOrderAndLimitPlusOne
  - `ledgerServiceImpl.test.ts` — queryEvents > ownerOnly and a page token compose as ANDed predicates with LIMIT last (263) — `TestQueryEvents_OwnerOnlyComposesWithAPageToken`, with TestQuery_ConditionsInOrderAndLimitPlusOne
  - `ledgerServiceImpl.test.ts` — appendEvent > idempotent path: returns the stored event on a duplicate key (no second insert) — `TestAppend_IdempotentDuplicateRollsBackThenReturnsTheStoredEvent`, with TestAppendEvent_RetriedKeyReturnsTheStoredEvent
  - `ledgerServiceImpl.test.ts` — appendEvent > stamps NULL when neither req.userId nor x-user-id metadata is present — `TestAppendEvent_OwnerPrecedence`, with TestAppend_EmptyCorrelationAndOwnerBindNull
  - `ledgerServiceImpl.test.ts` — exportEvents > AC-11 + AC-1: scopes to the caller (WHERE user_id = $1) and orders by sequence ASC — `TestExportEvents_ReturnsOnlyTheCallersEventsOnePagePerMessage`, with TestExport_StreamsOnlyTheCallersRowsInPagesOffThePool
  - `ledgerServiceImpl.test.ts` — exportEvents > AC-3: applies an event_type = ANY() predicate for a comma-joined subset — `TestExportEvents_EventTypeSubset`, with TestExport_StreamsOnlyTheCallersRowsInPagesOffThePool
  - `ledgerServiceImpl.test.ts` — exportEvents > AC-4: omits the event_type predicate when empty (all types) — `TestExportEvents_EventTypeSubset`, with TestExport_StreamsOnlyTheCallersRowsInPagesOffThePool
  - `ledgerServiceImpl.test.ts` — exportEvents > AC-7: streams in batches (multiple write()s) via the dedicated client, never this.pool — `TestExportEvents_ReturnsOnlyTheCallersEventsOnePagePerMessage`, with TestExport_StreamsOnlyTheCallersRowsInPagesOffThePool
  - `ledgerServiceImpl.test.ts` — LedgerServiceImpl.appendEvent — DB failures (feature 258) > @AC-10 releases the client with the error when a query in the transaction fails — `TestAppend_IdempotentInsertFailureRollsBack`, with TestAppendEvent_DatabaseFailureIsInternal
  - `ledgerServiceImpl.test.ts` — streamEvents bounded replay > AC-5: a queued AppendEvent runs between replay batches (FIFO interleave) — `TestStream_ReplayReadsNeverOverlapSends`, with TestDB_TokenWalkAndConcurrentReplaysOnOneConnection
  - `ledgerServiceImpl.test.ts` — streamEvents bounded replay > a failing replay SELECT destroys the call with that error after cleanup — `TestStreamEvents_ReplayFailureIsInternalWithTheDatabaseText`, with TestStream_ReplayErrorsEndTheStreamAndUnsubscribe
  - `streamResolveWired.test.ts` — StreamEvents live trimmed-row resolve (wired) > AC-4: the resolve never borrows the query pool, so AppendEvent runs while the reader is stalled — `TestStream_ResolveRunsWhileTheReaderIsStalled`, with TestListener_ResolveDoesNotUseTheQueryPool
  - `dbTls.test.ts` — resolveDbConnection > ${name} with a CA verifies against it and strips ssl params [×3: sslmode=require | AC-6: missing sslmode | sslmode=verify-full] — `TestResolve_TLSModesVerifyAgainstTheCA`, with TestResolve_KeepsTheConnectionTarget (no `ssl*` parameter is sent to the server)
  - `telemetry.test.ts` — built Resource stamps host.provider and the <provider>-<service> instance id — `TestNewResourceOmitsTradingMode`, with TestExportedSignalsCarryHostProvider, TestExportedSpanCarriesDigitalOcean (the `<provider>-ledger` instance id)
  - `telemetry.export.test.ts` — exports a span over OTLP/HTTP to <endpoint>/v1/traces with the Authorization header — `TestInitExportsOverOTLPHTTP`, with TestExportedSignalsCarryHostProvider (`host.provider` on the trace resource)
  - `telemetry.export.test.ts` — exports a recorded counter to /otlp/v1/metrics with auth and the resource trio — `TestExportedMetricsCarryResource`, with TestInitExportsMetricsAndLogsOverOTLPHTTP (path and auth), TestExportedSignalsCarryHostProvider (provider, instance id, datapoints)
  - `telemetry.export.test.ts` — bridges a winston record to /otlp/v1/logs, and exporter failures stay off it — `TestInitLogsExportFailure/bridge,_400_response`, with TestInitExportsMetricsAndLogsOverOTLPHTTP (path and auth), TestExportedSignalsCarryHostProvider (`host.provider` on the log resource)
  - `telemetry.export.test.ts` — shutdownTelemetry flushes traces, metrics and logs before resolving (${headers}) [×2: Authorization=Basic dGVzdDprZXk= | Authorization=Basic%20dGVzdDprZXk%3D] — `TestInitExportsMetricsAndLogsOverOTLPHTTP`, with TestInitExportsOverOTLPHTTP (shutdown delivers the span, both header forms), TestStopServerFlushesBeforeGracefulStop
  - `telemetry.export.test.ts` — unrecognised HOST_PROVIDER exports unknown; init and shutdown stay clean (AC-4 SERVING proxy) — `TestNewResourceOmitsTradingMode/unrecognised`, with TestExportedSignalsCarryHostProvider (the resource reaches the wire on all three signals)
  - `telemetry.export.test.ts` — an unrecognised HOST_PROVIDER labels datapoints and resource unknown — `TestExportedSignalsCarryHostProvider`, with TestNewResourceOmitsTradingMode/wrong_case (`Homelab` → `unknown`)
  - `telemetryAllowlist.test.ts` — AC-42: with OTEL_ENABLED unset no exporter starts and every record call is a no-op — `TestDisabledInstallsNothing`, with TestAccessorsAreNoOpWhenDisabled
  - `telemetryAllowlist.test.ts` — AC-41: every collected label key is a module KEY_ constant and none is an identifier — `TestNotifyListenerUpExportsLastValueSet`, with TestNotifyListenerReconnectIncrementsCounter
- Assertions inside a `ported` row that the Go test does not repeat:
  - `telemetry.hostProvider.test.ts` — "overwrites an existing host.provider key and leaves the input
    untouched": the overwrite is asserted; the second half is inverted, the Go wrapper labels the
    batch in place and `TestHostLabelOverwritesAnExistingKey` asserts that. This is the operator-signed
    CHANGE `@AC-13 @337` of design.md § Business Rules Touched, not an FR-10 letter.
  - `telemetry.hostProvider.test.ts` — "forwards selectors bound to the inner exporter, flush and
    shutdown": Temporality, ForceFlush and Shutdown are asserted; Aggregation forwarding is not (the
    wrapper embeds the inner exporter).
  - `telemetry.export.test.ts` — "shutdownTelemetry flushes …": a second shutdown call returning the
    same promise has no Go form; a second Go shutdown is exercised by the test cleanup, not asserted.
  - `telemetry.test.ts` — "built Resource stamps host.provider …": the `host.provider` table is asserted
    for all values; the instance id is asserted for `homelab` and `digitalocean`, not `unknown-ledger`.
  - `telemetry.export.test.ts` — the two "unrecognised HOST_PROVIDER" cases are asserted by composition
    (the value `unknown` on the built resource; the resource and the datapoint label on the wire for
    `homelab`); no Go test exports with an unrecognised provider and decodes the wire.
- `ported` rows whose Go test asserts the same behavior by another route:
  - `configWatcher.test.ts` — "dials with client keepalive and the xstockstrat-config target
    override": grpc-go exposes no accessor for a connection's dial options, so
    `TestNewWatcher_DialsWithKeepaliveAndPinsTheConfigServerName` reads the keepalive parameters from
    grpc's unexported fields on the connection `NewWatcher` made (a grpc release that renames them
    fails the test by name); the server name is asserted by a handshake with a server whose
    certificate is valid for `xstockstrat-config` only.
  - `telemetryAllowlist.test.ts` — "AC-42: a failing OTel init is caught and the service keeps
    starting": asserted at `run` in `cmd/server`, which logs the warning and goes on to the config
    gate; the init error is the trace exporter's (a TLS client setting on a plain-http endpoint).
  - `telemetryAllowlist.test.ts` — "AC-41: rpc.server.duration keeps its name and attribute keys":
    asserted on the wire through `Init`, where the key set is the four RPC keys plus `host.provider`.
  - `mtls.test.ts` — "@AC-6: a rotated leaf …": as in Node, `MTLS_*` is read when credentials are
    built, so the running server accepts a peer's rotated leaf; the service's own leaf changes only
    at a restart.
- Differences from the implementers' Step 8 / Step 10 inputs: the two `eventNotifier` rows above were
  recorded under letter (e) before DEV-3 added letter (u) for exactly that difference (a resolve in
  flight when the listener connection is lost ends its subscriber with UNAVAILABLE); they now carry (u).
  The `toSeq` row stays without a Go subject although the step text offers letter (k) as its example:
  the Go sequence is an `int64`, so no comparison helper exists to assert on.

- Step 16 done — docs and reports. Root `CLAUDE.md` (registry + connection-budget rows), the ledger
  `CLAUDE.md` rewritten for the Go service, ledger constitution (LEDGER-1..9 re-pointed to Go
  symbols; new LEDGER-10 `dbtls` is the only DB-config constructor, -11 append never follows the
  caller's cancellation, -12 first ending wins and an ending during replay discards the queue,
  -13 keepalive policy must permit 30 s pings without a stream) and findings, root constitution and
  findings, `docs/patterns/*`, setup docs, runbooks and the `.claude` language maps: the ledger
  moved from the Node lists to the Go lists. `docs/patterns/observability.md` needed no change.
  - Reports filed: `docs/reports/2026-12-25-ledger-go-port-behavior-differences.md` (FR-10 (a)–(w)
    with what a caller or operator can observe, plus pre-existing observations) and three defects
    with `.status` = `open`: `…-ledger-stream-subscriber-queue-unbounded-defect` (SEV-3),
    `…-ledger-listener-first-connect-no-resync-defect` (SEV-2),
    `…-ledger-stream-key-over-49-chars-append-fails-defect` (SEV-3; reproduced on the database:
    `ERROR: 22023: channel name too long … PL/pgSQL function ledger.notify_event_inserted() line 18
    at PERFORM`; 49 characters succeed, 50 fail; the trader BFF's `copilot:{uuid}:default` key is 52
    characters, so copilot notes cannot be stored today).
  - Verification: context-map check OK; config-wiring `--doc-check`, otel-signals and
    watcher-copies exit 0; the step's greps as expected; markdownlint 0 issues.
  - Drift noticed and left for the follow-up docs PR (outside this step's Files):
    `.claude/skills/sdd-qa/reference/lang-go.md:3,44` and `fixtures.md:26`; `docker-compose.yml:39`
    and `.do/app*.yaml` "Node.js services" comments; `scripts/bootstrap.py:25-27`,
    `xstockstrat.code-workspace:52-60`, `spec-template.md:164` (removed Next.js services);
    `.claude/skills/onboard/SKILL.md:127` (port 8057); `infra-cost-reduction.md:16`;
    `ci-overview.md:19` (no `go-test` job); root findings `:29`, `:73`; `docs/repo-surveyor/*`.

## Session 2026-12-25T10:30Z — sdd-execute (sequential), live verification

- Step 17 done — covers AC-10, AC-12, AC-15, AC-16. `internal/service/live_test.go`: three live
  checks that skip unless `LEDGER_LIVE_ENDPOINT` is set (BUILD ok, LINT 0 issues, the three report
  `--- SKIP` without it). Closes DEV-4's coverage gap (keepalive wiring into `newServer`).
  - What ran: **image** = `ghcr.io/davcs86/xstockstrat/xstockstrat-ledger:latest-dev`
    (`sha256:88009d12…`, the DEV-5 equivalent image; no non-test Go source changed after it was
    built) as container `xstockstrat-ledger` on host network, port 50057, from a scratch copy of the
    compose block; **binary** = `CGO_ENABLED=0 go build -ldflags="-s -w" ./cmd/server` at `d6fb0dc`.
    Database: the compose TimescaleDB on `localhost:5432`; config, identity and notify: the Node
    services already running natively (50060, 50058, 50059). The old Node ledger process on 50057
    was stopped first and is not restarted (retired).
  - One reading of the step text corrected in the test: with `from_sequence: 0` a stream replays its
    key and then tails (Step 8 review note), so the appended event is delivered whether it lands
    before or after the subscription; the test appends once and asserts the delivered `event_id`.

```text
# 1. AC-12 healthcheck (image, then binary)
$ docker compose -f <scratch>/compose.ledger.yml up -d --wait xstockstrat-ledger      -> Healthy
$ docker compose -f <scratch>/compose.ledger.yml exec xstockstrat-ledger /app/service healthcheck
container healthcheck exit=0
$ GRPC_PORT=50057 "$BIN" healthcheck
binary healthcheck exit=0
# after `docker compose stop xstockstrat-ledger` (Status=exited ExitCode=0), with MTLS_* set:
$ GRPC_PORT=50057 "$BIN" healthcheck
rpc error: code = Unavailable desc = connection error: desc = "transport: Error while dialing: dial tcp 127.0.0.1:50057: connect: connection refused"
binary healthcheck (service stopped) exit=1
$ docker run --rm --network host -e MTLS_CERT -e MTLS_KEY -e MTLS_CA_CERT -e GRPC_PORT=50057 <image> healthcheck
image healthcheck (service stopped) exit=1            # same connection-refused text

# 2. AC-12 keepalive — 30 s pings, no stream, 180 s, against the image on 50057 (final test file)
$ LEDGER_LIVE_ENDPOINT=127.0.0.1:50057 GRPC_GO_LOG_SEVERITY_LEVEL=error GOWORK=off go test ./internal/service/ -run 'TestLive_KeepaliveIdlePings' -count=1 -v -timeout 300s
--- PASS: TestLive_KeepaliveIdlePings (180.02s)
ok  	github.com/xstockstrat/ledger/internal/service	180.029s
$ grep -c "too_many_pings\|ENHANCE_YOUR_CALM" keepalive.log
0
# control (not in the step): the same test against a scratch grpc-go server with the DEFAULT keepalive policy
2026/12/25 07:01:05 ERROR: [transport] Client received GoAway with error code ENHANCE_YOUR_CALM and debug data equal to ASCII "too_many_pings".
    live_test.go:68: connection left READY for IDLE while pinging every 30 s with no stream
--- FAIL: TestLive_KeepaliveIdlePings (90.05s)

# 3. AC-15 config gate (binary; nothing listens on 127.0.0.1:1)
$ GRPC_PORT=50157 CONFIG_ENDPOINT=127.0.0.1:1 DATABASE_URL="$LEDGER_DB_TEST_URL" "$BIN"   # port probed with nc -z every second
config-gate rc=1 elapsed=90s accepted=0
config-gate PASS
{"time":"2026-12-25T06:57:50.391497859Z","level":"ERROR","msg":"Fatal error","error":"config snapshot timeout: 1m30s elapsed"}

# 4. AC-15 OTel on with an unreachable collector, DB_POOL_MAX unset (binary, port 50158)
$ env -u DB_POOL_MAX GRPC_PORT=50158 CONFIG_ENDPOINT=127.0.0.1:50060 APPLICATION_ENV=development OTEL_ENABLED=true OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 DATABASE_URL="${LEDGER_DB_TEST_URL}&application_name=ledger-live-5933" "$BIN"
otel-unreachable healthcheck exit=0
DB_POOL_MAX in the service env: 0
$ psql -Atc "SELECT application_name, state, left(query,40) FROM pg_stat_activity WHERE application_name='ledger-live-5933'"
ledger-live-5933|idle|SELECT 1
ledger-live-5933|idle|LISTEN "ledger_stream_all"
{"level":"ERROR","msg":"traces export: Post \"http://127.0.0.1:9/v1/traces\": dial tcp 127.0.0.1:9: connect: connection refused"}

# 5. AC-15 / AC-10 / AC-16 against that instance
$ LEDGER_LIVE_ENDPOINT=127.0.0.1:50158 LEDGER_LIVE_APP_NAME=ledger-live-5933 GOWORK=off go test ./internal/service/ -run 'TestLive_TwoDatabaseConnections|TestLive_ExportWindowStatus' -count=1 -v
--- PASS: TestLive_TwoDatabaseConnections (0.04s)
--- PASS: TestLive_ExportWindowStatus (0.01s)
# control: LEDGER_LIVE_APP_NAME=no-such-app -> live_test.go:99: idle service holds 0 database connections, want 2 (1 pooled, 1 listener)
# direct gRPC against the image on 50057 (scratch Go client, leaf of xstockstrat-ledger, x-user-id metadata):
ExportEvents{} deadline=30s -> code=InvalidArgument message="window exceeds ledger.export.max_window_days" events=0 pages=0 elapsed=7.685ms
ExportEvents as u-7-230906612 -> err=<nil> pages=1 events=2 ids=[a4e2ae86-… 87297c4f-…] owners=[u-7-230906612 u-7-230906612] exactly-the-callers=true     # 24 h window; u-7 appended 2, u-8 appended 1 on one key
ExportEvents as u-8-230906612 -> err=<nil> pages=1 events=1 ids=[6a594609-…] owners=[u-8-230906612] exactly-the-callers=true
# with ledger / export.enabled / staging = false:
ExportEvents{} deadline=30s -> code=FailedPrecondition message="ledger export is disabled" events=0 pages=0 elapsed=7.028ms

# 6. AC-10 / AC-16 through the SvelteKit UI BFF — form 6b (built server on the host, Node v22.24.0; the repo pins 24)
$ (cd services/xstockstrat-ui && pnpm build)                                 -> checkThemeBundle: staging bundle OK, exit 0
$ node build   # PORT=3000, env of the step; LEDGER_ENDPOINT=127.0.0.1:50057 = the image
ui health HTTP 200
export (no session) HTTP 303 location=http://localhost:3000/auth/login?redirect=%2Ftrader%2Fapi%2Fledger%2Fexport
login HTTP 200                 # a temporary admin+trader user made with manage-users.py create-user, deleted afterwards
1                              # access_token in the cookie jar
$ curl -b "$JAR" http://localhost:3000/trader/api/ledger/export
export HTTP 400 in 0.017023s
{"error":"window exceeds ledger.export.max_window_days"}
$ curl -b "$JAR" "http://localhost:3000/trader/api/ledger/export?start=<now-12h>&end=<now+12h>"
export 1-day HTTP 200 content-type=application/x-ndjson bytes=0             # the new user owns no events
$ curl -b "$JAR" -H 'content-type: application/json' -d '{"namespace":"ledger","key":"export.enabled","value":{"boolVal":false},"reason":"393 step 17 live verification","environment":"ENVIRONMENT_STAGING"}' http://localhost:3000/config-ui/api/xstockstrat.config.v1.ConfigService/SetConfig
SetConfig HTTP 200             # the Config UI's own BFF call; row 138|staging|bool|false
export HTTP 403 in 0.005931s
{"error":"ledger export is disabled"}
# the same call with boolVal true -> SetConfig HTTP 200, row 138|staging|bool|true, and the export call again:
export HTTP 400 in 0.005502s

# 7. D-18 — the image under --memory=128m --memory-swap=128m, GOMEMLIMIT=96MiB, Step 13's driver (third run)
$ docker inspect --format 'OOMKilled={{.State.OOMKilled}} Running={{.State.Running}}' ledger-limit
OOMKilled=false Running=true
cgroup: max_usage_in_bytes=58884096 failcnt=0 oom_kill 0; VmHWM 73548 kB; streams exact, export 50000/50000 rows, appends 10000 ok / 0 failed, slowest 205 ms
```

  - State left: Go ledger not running (container removed, port 50057 free); UI server stopped and
    its `build/` output removed; temporary user deleted; `ledger` `export.enabled` (staging) back to
    `true` — its `updated_by` / `update_reason` / `updated_at` now carry the two writes (they were
    NULL from the seed) and `config.config_audit` gained 2 rows. Append-only rows left in the dev
    database: 5 in `ledger.events` (`live:*`, `live-own:*`); the `xstockstrat_mem` scratch database
    grew by 10,000 rows.
  - Not verified here: the image built from the committed `Dockerfile` itself (DEV-5, first build is
    the post-merge deploy); the UI on Node 24 and form 6a (no UI image in the session).
  - Open thread "UI export 400/403 end-to-end" closed by the 6b run. No defect of the Go service
    was found in this step.

## Session 2026-12-25T11:00Z — sdd-execute ALL-DONE (integration)

- Step 17 done (record above). All 17 steps `done`.
- Config-key wiring gate: `node scripts/check-config-wiring.mjs --final` exit 0 (the two `REPORTED …
  readers-disagree` lines are pre-existing and concern analysis and trading).
- Merge-order gate: no entry for `ledger-go-port` in `merge-order.md`.
- C-16 promotion (approved by session under the operator's delegation): 11 scenarios promoted
  verbatim to `services/xstockstrat-ledger/acceptance/ledger-go-port.feature` (AC-1, 2, 4, 7, 8, 9,
  12, 15, 16, 17, 18) and AC-13 to `docs/sdd/business-rules/platform.feature`, each tagged
  `@feature-393`. Not promoted: AC-3, 5, 6, 10, 11 (already guaranteed by `@feature-257/251/248/021/
  304/210/266` rules), AC-14 (one-time replay against the Node service; carried by the golden
  replay tests).
- C-16 curation of existing rules (each annotated with a `# Changed/Extended by @feature-393`
  comment): design.md's CHANGE items — `@AC-4 @feature-274` (winston → service logger),
  `@AC-2 @feature-252` (Go suite; the two named mutations were re-run: removing the duplicate-key
  branch fails `TestAppend_IdempotentDuplicateRollsBackThenReturnsTheStoredEvent`, removing fan-out
  delivery fails `TestNotifier_FansOutToSubscriber`), platform `@AC-3..6 @feature-252` and
  `@AC-2,3 @feature-175` (the ledger leaves the Node lists), `@AC-5,13 @feature-337` (Go telemetry
  seam); EXTEND items — ledger rows added to `@AC-6,7,21 @feature-279` and `@AC-15 @feature-337`.
  Beyond the signed list, wording only, behavior unchanged (session-approved): platform
  `@AC-1,2 @feature-266` titles ("A Node backend or the Go ledger …"), and
  `@AC-5,10 @feature-258` in the ledger suite (runtime-neutral wording); one comment re-pointed in
  `config-keys-relative-consumers.feature`.
  - Noticed, not fixed: `platform.feature` has a wrapped step line in `@AC-2 @feature-175` that a
    strict Gherkin parser rejects (pre-existing at HEAD; no CI job parses the suites).
- No promotion scan found an existing rule that the Go ledger violates.
- Defect reports resolved by this feature: none (it files three, fixes none).

## Session 2026-12-25T08:52Z — staging rollout verified

- PR #1718 merged as `a2fca28` (07:38Z, operator-enabled auto-merge). `Deploy dev` run 51748809436:
  the committed ledger `Dockerfile` built (closes DEV-5's limitation) and "Deploy to homelab staging"
  succeeded at 08:48Z. The DigitalOcean job is the known failure (#1719).
- Live evidence (Loki, Prometheus): `db-tls: verifying server cert against DATABASE_CA_CERT` then
  `Database connected`, so FR-10(g) holds for the homelab certificate; `notify listener connected`;
  `Ledger gRPC service listening on port 50057`; portfolio `HydrateStops: replayed resting stops from
  ledger`; 66 AppendEvent and 1 QueryEvents, all status 0. Node stopped 08:47:40Z, Go served
  08:48:14Z. Resident memory on the VM was not read (no container metrics are collected).
- **Missed difference, added as FR-10 (x)**: DEBUG records reach Grafana Cloud. The parity work
  compared RPC results and stdout, never exported log volume. Defect filed for all Go services:
  `docs/reports/2026-12-25-go-otlp-log-bridge-exports-debug-defect.md`.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
