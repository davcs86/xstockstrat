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

- [ ] Memory limit pair (96m/72MiB vs 128m/96MiB) — D-23 step 7 = spec Step 13.
- [ ] Unbounded subscriber FIFO defect report — D-23 step 9 = spec Step 16.
- [ ] DigitalOcean DB certificate SAN check note in the PR — D-23 step 8 = spec Steps 14/16.
- [ ] UI export 400/403 end-to-end — D-23 step 10 = spec Step 17.
- [ ] `/sdd-review ledger-go-port impl-spec` to confirm the spec-level choices listed in the sdd-spec session.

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
