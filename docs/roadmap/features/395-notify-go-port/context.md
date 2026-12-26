# Context: notify-go-port

**Feature**: `docs/roadmap/features/395-notify-go-port/feature.md`
**Product Spec**: `docs/roadmap/features/395-notify-go-port/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/395-notify-go-port/implementation-spec.md`

---

## Standing operator instructions (program, 2026-12-25)

- Task as relayed by the orchestrating session (`session_01NpS3HTCaZXMz9xj5mSRSDc`), quoting the
  operator: migrate backend services to Go to reduce memory; keep only the Python services that
  need NumPy/scientific libraries; preserve existing logic; do not fix bugs found along the way,
  report them through the SDD pipeline; "full autonomy for merging"; "keep going, merge PRs without
  my approval"; "Parallelize other services".
- Operator-confirmed interpretation (recorded in feature 393 `context.md`): the autonomy grant
  covers the SDD phase gates (P-04) and merges into `main-dev`; each self-approval is logged here as
  "approved by session under the operator's autonomy grant". Promotion to `main` is NOT covered.
- This is the explicit sign-off for the phase gates and for the C-16 CHANGE items that follow
  necessarily from replacing the Node runtime.
- Development branch: `claude/notify-go-port-n7k2` (created by this session from `origin/main-dev`;
  the session started on a detached `main-dev` with no pre-assigned branch), not
  `feature/notify-go-port`. One commit per step, one integration PR into `main-dev` (squash).
- Template: feature 393 `ledger-go-port` (PR #1718, branch `claude/friendly-newton-lgk1l3`, not yet
  merged when this feature started). No Go code is written before it is on `main-dev`, or — if it is
  still open at execution — the shared files are copied from that branch and re-synced after it merges.
- Merge coordination: four ports run in parallel (identity, notify, ingest, config); config merges last.

## Session 2026-12-25T07:00Z — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from the user story.
- Assumptions made by the session (basis in parentheses):
  - Slug `notify-go-port`, number 395 (allocator).
  - Port in place, no proto/schema/config-key change (program brief; feature 393 template).
  - FR-10 starts from feature 393's list; notify-specific letters (m)–(t) added from probes below.
- Facts verified against the running Node service (native process, Node v22.24.0, base
  `origin/main-dev@0db7a79`; session probes, not committed):
  - `StreamAlerts` without `x-user-id` → INVALID_ARGUMENT `x-user-id header required` delivered in
    41 ms (the `call.emit('error')` chain delivers a status, unlike the ledger's `call.destroy`).
  - `x-user-id` `" u1"` / `"u1 "` → INVALID_ARGUMENT (the Node runtime drops the header) → FR-10(m).
  - `EmitAlert` context keys named `__proto__` are dropped at the top level, in nested objects and
    inside lists; `-0` is stored as `0`; `GetAlert` returns integer-like keys first (`"9","10"`).
  - Severity 99 and `UNRECOGNIZED` are stored as `-1` and re-encoded on the wire as `-1`.
  - Title `U+FEFF U+00A0 SPACE` is rejected as blank; title `U+0085` is accepted (ECMAScript `trim`).
  - `MarkAlertRead ["nope"]` → INTERNAL `invalid input syntax for type uuid: "nope"`.
  - `FanoutWebhook` from the `xstockstrat-ui` certificate → PERMISSION_DENIED.
  - `fetch` (undici 6.29.2): HTTP/1.1; default headers `accept: */*`, `accept-language: *`,
    `sec-fetch-mode: cors`, `user-agent: node`, `accept-encoding: gzip, deflate`; the request target
    is the WHATWG-serialized path and query (`%zz`, `|`, `^` kept; `{}"<>` and backtick encoded);
    `redirect: 'manual'` returns the 3xx itself (`type` `basic`).
  - node-pg timestamp parsing truncates microseconds to milliseconds with no rounding edge case
    (all 1,000,000 fractional values checked).
  - `web-push` 3.6.7 sends with `https.request` (no `User-Agent`, no redirect following, socket
    inactivity timeout), parses the endpoint with legacy `url.parse`, and always speaks TLS.
- Baseline: idle RSS of the Node notify service 77 MiB (program measurement, telemetry on).

## Session 2026-12-25T07:40Z — sdd-review product-spec

- Tree: `claude/notify-go-port-n7k2@0ec19fd` (the artifacts exist only on this branch;
  `origin/main-dev@0db7a79` is its parent, tracked tree clean).
- First pass FAIL (criterion 6: config table lacked seed migration, reader and live mechanism) with
  13 warnings. Spec revised: full per-key config table; FR-3 `MarkAlertRead` header-only on the wire;
  FR-4 tag fallback, no `User-Agent`/`Accept-Encoding`, no redirects; FR-5 exact character set; FR-6
  3 s Slack/SendGrid timeout and the full secret re-resolve rules; FR-7 `rpc.server.duration`,
  `host.provider` and shutdown; FR-8 `xstockstrat.code-workspace`, `.gitleaks.toml`, NOTIFY-7;
  FR-9 thresholds; FR-10(n) `connection` header, (p) closed class list; AC-3/6/10/12/17 reworded,
  AC-20 gains `DB_POOL_MAX`, AC-21 (shutdown) appended.
- Second pass PASS WITH WARNINGS; the three warnings were folded in: FR-9 outcome above 108 MiB;
  the 10 s connect limit of Node's `fetch` (FR-5, `UND_ERR_CONNECT_TIMEOUT` in FR-10(p) — to be
  verified by a probe in design); AC-17 literals are written by the measurement step.
- Product spec approved by session under the operator's autonomy grant. Status: draft → spec-ready.
- Overlap findings: no config, proto or migration collision. Rebase-only file overlaps: `ci.yml`
  (297, 298), root `CLAUDE.md` (298), `produced-signals.tsv` (297), and the shared files of the
  sibling Go ports (393 ledger, identity, ingest, config). Launched 324 wires notify into the Node
  coverage gate — removed with the Node matrices at cutover.
- Recommended design depth: full (2 affected services; WHATWG URL rule and Web Push crypto are
  security-relevant re-implementations).

## Session 2026-12-25T09:00Z — sdd-design

- Phase 0 Recon: wrote recon.md (services: xstockstrat-notify, one xstockstrat-ui guard test; key reuse:
  the Go siblings' `watchcore.go`/`mtls.go`/telemetry core, feature 393's `dbtls`, server and test harness).
- Phase 1 Grilling: 2 rounds (full). Chosen approach: pure-logic packages counted by the coverage gate, a
  mutex-guarded hub with bounded queues, in-tree Web Push and a WHATWG URL library, one cancellable step
  per delivery attempt. Rejected: R-1..R-12.
- Product spec amended: FR-10 gains (u) and (v), withdraws (m), rewords (a)(b)(c)(l)(n)(o)(p)(q); FR-2, FR-3,
  FR-9 tightened; AC-3, AC-6, AC-20 extended.
- Session probes behind the design (tooling not committed): Node 24.24.0 `fetch` — 10 s connect limit, 82
  refused ports, bare `?` kept, header-value rules, 101/oversized headers are errors; `web-push` never
  settles on a truncated response; a repeated `x-user-id` reaches Node as `a, b`; pgx 5.9.2 gives the same
  server error text as node-pg; Go 1.27.5 `URL.Opaque`, inactivity deadlines and transport replay.
- Constitution rules touched: see design.md. Floor breaches: none.
- Design approved by session under the operator's autonomy grant. Status: spec-ready → design-approved.

## Open Threads

- [x] Memory limit pair (FR-9, AC-17 literals) — `160m`/`128MiB`, step 25.
- [ ] First build of the unmodified Dockerfile — post-merge `Deploy dev`.
- [ ] Live: one push accepted by a real push service; commsgun over the tailnet; resident memory.
- [ ] Re-verify the shared files after every merge of `main-dev` (D-49).

## Session 2026-12-25T09:40Z — sdd-spec

- Generated implementation-spec.md with 29 steps. Status → implementation-ready. Written inline by the
  session that ran recon and design (the skill's fork would have started without that context).
- PR #1727 opened early (marked in progress) because the branch was pushed; it stays the one integration PR.
- Key findings: feature 393's cutover diff is the shape for every shared file; `.pre-commit-config.yaml` of
  the service runs pnpm hooks and is replaced at the cutover; `service` and `repository` are outside the
  coverage gate, so their guards map to named tests.

## Session 2026-12-25T10:20Z — sdd-review impl-spec (advisory)

- Result: 7 failures, 9 warnings (advisory — did not block). All were fixed in the spec before execution:
  - Step 1 [x] the `cmp` against the Go ledger needed PR #1718, now merged (`main-dev@a2fca28`).
  - Steps 11, 12 [x] `DB_POOL_MAX` parsing had no step.
  - Steps 2, 11, 12 [x] `go.mod`/`go.sum` missing from Files.
  - Step 22 [x] no test proved the seeded config keys reach their real readers; AC cases named.
  - Steps 23, 24, 27, 29 [x] coverage thresholds stated.
  - Step 28 [x] its grep matched an applied migration and could never pass; seven files added.
  - Steps 15, 19 [x] worker interface and dial-option citations clarified.
  - Step 29 [x] post-merge checks moved to the open threads.
- Overlap findings: `.github/workflows/ci.yml` with feature 357 Step 2 (disjoint lines, rebase-only).

## Session 2026-12-25T10:30Z — sdd-execute (sequential)

- Mode: sequential, confirmed by the session under the operator's autonomy grant; one commit per step on
  `claude/notify-go-port-n7k2`, one integration PR (#1727).
- `origin/main-dev@a2fca28` merged before Step 1 (merge `948978e`, no conflicts; no notify file changed
  upstream; `ledger-guard.py --own-slug notify-go-port`: clean).
- Step 1 done — Go module, seven byte-identical copies, `config.go` (whole-snapshot stream wrapper, `Version`,
  `ResolveSecret`), `otel.go` with the three instruments; `go.work`, watcher group, `.jscpd.json`, go-lint
  matrix row. BUILD + LINT clean, copies compared, both gates pass.
- Step 2 done — covers AC-16 (90 s wait). TDD: red with the naive config stream (`a = 5, b = 2; want 5 and the default
  9`; `metadata = map[x-internal-caller:[notify] x-trace-id:[t]], want only x-internal-caller`) → green, `-race
  -count=3`. Coverage 71.2%. Copied suites: red N/A (characterization). `testutil.Config` wraps the real watcher
  instead of a map double.
- Step 3 done — `internal/jscompat`. BUILD + LINT clean.
- Step 4 done — covers AC-1, AC-2, AC-12. TDD: red with `strings.TrimSpace` and `json.Marshal` in place of the
  JavaScript rules (U+0085, U+FEFF, `<`, U+2028, index-key order) → green; six vector files from Node 24.24.0.
- Step 5 done — `internal/urlrule` (whatwg-url v0.9.2) and `internal/email`; receivers registered; wiring gate exit 0.
- Step 6 done — covers AC-10, AC-14. TDD: red with `net/url` and byte lengths (hundreds of verdicts differ, e.g.
  `HOOKS.example.com`, `0x7f.1`) → green on 3,100+ Node verdicts, over 500 of them accepted URLs with `href` and origin.
- Step 7 done — `internal/outbound` (`Fetch`, `Push`, error classes, backoff, 82 blocked ports). BUILD + LINT clean.
- Step 8 done — covers AC-12, AC-14, AC-20. TDD: red by mutation (target through `net/url` → `/a%25zz%7Cx%3F`; no
  blocked ports → dialed; `Authorization` kept across origins; 20 KiB of headers accepted; 21 redirects followed; the
  10 s tie read as a connect timeout; a truncated push answer accepted) → green, `-race -count=10`. Eleven failure
  classes come from real sockets. `testutil/pki.go` added (test CA for later steps).
  - Correction: commit `4defbfe` landed with a data race in the test harness (F-05 missed: the helper script did not
    check the test result). Fixed in the next commit; the helper now refuses to commit unless vet, race tests and lint
    pass.
- Step 9 done — `internal/webpush` on the standard library; `urlrule.IsURL` added for the VAPID subject.
- Step 10 done — covers AC-8, AC-9, AC-20. TDD: red by mutation (record delimiter, nonce counter, TTL equal to the
  send timeout, `exp`, unnormalized endpoints, the subject rule — all killed) → green. Ciphertext equals the Node
  library's at ten lengths from 0 to 8,200 bytes and is decrypted by a receiver written from the RFCs. The step 8
  "tie" mutation had survived; `TestRequestDeadlineIsATimeoutAndWinsTheTie` now reaches that branch.
- Step 11 done — `internal/repository`: 23 methods, plain values only, no way to check a connection out.
- Step 12 done — covers AC-7, AC-11, AC-20. TDD: red by mutation on the real database (no `state` guard, nil array,
  microseconds kept, content kept on a terminal row, `read_at` overwritten — all killed) → green, 0 skipped. Unset
  URL under `CI=true` fails. Job `notify-db-test` added to `ci-gate`. DEV-1 logged.
- Step 13 done — `internal/hub`; `internal/alert` holds the severity rules every part shares.
- Step 14 done — covers AC-3, AC-4, AC-5. TDD: red by mutation (bound ignoring the alert in flight → deadlock, backlog
  dropped, target ignored, disconnect counted as `write_error`, filter not normalized — all killed) → green,
  `-race -count=3`, 75 concurrent subscriber lifecycles against four emitters.
- Step 16 done — covers AC-13, AC-14, AC-15. TDD: red by mutation, 14 mutants killed. One first survived (retry after a
  failure at an already resolved version) and got its own test. Status classes 100–700, `Retry-After` and the commsgun
  body come from Node vectors.
- Step 15 done — `internal/delivery` (admission, Slack, SendGrid, commsgun client, secret, channels line); three receivers
  registered; wiring gate exit 0. `outbound.NewResponse` added for stub transports.
  - Correction: the step 16 commit (`35e351c`) landed first and does not build alone. The gate had refused step 15 over a
    flaky outbound test (a connection reused while returning to the idle pool), and the two commits were not chained. The
    test now uses one transport per case (25 repeats under `-race`); the helper refuses a step whose predecessor is open.
- Step 17 done — `runner`, `WebhookWorker`, `CommsgunWorker`; receivers `webhook.go:w.cfg` and `commsgun_worker.go:w.cfg`
  registered, wiring gate exit 0. `Stop()` returns a channel that closes when all work has ended, so that `main` can stop
  both workers first and then wait for them under one deadline.
- Step 18 done — covers AC-12, AC-14, AC-15, AC-21. TDD: red by mutation, 25 mutants killed; two had survived (the claim
  context, a commsgun statement failing during stop) and got assertions. 117 alert vectors from the Node workers match in
  text and order. The real tables run at `MaxConns=1` with four concurrent terminal steps. As in DEV-1, no CI change and no
  `internal/testdata/deliveries.go`: the fixtures have one consumer.
- Step 19 done — `push.Dispatcher` and `push.Admins`; `golang.org/x/sync/singleflight` (already an indirect dependency)
  does the single-flight; `dispatcher.go:p.cfg` registered, wiring gate exit 0. The lookup drops its caller's cancellation:
  joiners share it.
- Step 20 done — covers AC-8, AC-9, AC-20 (DEV-2). TDD: red by mutation, 17 of 17 mutants killed.
- Step 21 done — `internal/service` and `cmd/server`. The stream log line prints `categories` as `[]`, as Node does, not `null`.
- Step 22 done — covers AC-1..AC-7, AC-9, AC-11, AC-16, AC-21. No `ci.yml` change (DEV-1). `TestMain` runs the test binary as
  the service, with an exact environment. The seeded keys and their types are read from the config migrations. The keepalive case
  pings every 12 s, the fastest that is safe against the 10 s policy; it takes 65 s and runs only with the dbtest tag.
  TDD: red by mutation, 38 of 40 killed. Survivors: the workers' start context (the repository and `emit` drop cancellation
  themselves) and the health status at shutdown (a draining server accepts no new probe).
- CI secret scan: two synthetic test literals (a derived push `auth` value, a patterned commsgun key) allowlisted by exact
  literal in `.gitleaks.toml`, as for features 147, 166 and 338; same gitleaks version run locally, no leak found.

### Step 23 — golden transcripts and wire captures

- Recorded from the Node service (sources equal to `0db7a79`, image digest in the files) twice, byte-identical, for both files.
- Replay on Go: every step and the five-table dump equal Node's, with **no** FR-10 override needed. Wire: five channels equal
  except the FR-10(n) default headers.
- Found by comparing environment reads: Go did not trim `SLACK_WEBHOOK_URL` and `SENDGRID_API_KEY` as Node does. Fixed, with tests (DEV-3).
- Red checks: altered golden values (message, attempts, millisecond flag, header, number text, push length) and both removed trims fail.


## Session 2026-12-25 — step 24 (ported-case ledger)

- `ported-cases.tsv`: 437 executed Node cases (host Node 22, which has the `openssl` binary the TLS cases need; the Alpine image lacks it): 398 ported, 2 changed (a, t), 37 not applicable. Every named test and subtest was matched against the PASS lines of a full `-tags dbtest` run.
- Cases without a Go test got one: database handshake against a wrong CA, config dial (keepalive, pinned server name), WARN for an unusable config key, commsgun timeout and missing URL, commsgun-category alert in the two pinned modes, an answer whose body never arrives, an unconfirmed deliberate reroute in the sweep, an empty subscriber id, INTERNAL from the admin lookup, look-alike hosts and ports in the URL rule. All passed at once: no behavior was missing.
- Assumption: the Node cases on a throwing meter are matched by a Go meter that returns an error, which is how the Go API reports it.

## Session 2026-12-25 — merge of main-dev (feature 399)

- `main-dev` added an INFO floor to the shared `telemetry/logbridge.go`. notify's copy and its new test follow, byte-identical. RED: `exported 3 DEBUG and 3 INFO records, want 0 and 3`; GREEN after the copy. The Node service exports nothing below INFO either, so this removes a difference instead of adding one.
- Watcher groups byte-identical; ledger-guard clean. The binary measured in step 25 was built just before this change; it logs no DEBUG line, so the load is the same.

## Session 2026-12-25 — step 25 (memory measurement)

Scenario and decision rule: design.md § Memory measurement, unchanged. Load per run: 500 list rows, 5 push subscriptions, 100 outbox rows of 253,944 bytes, 80 webhook rows of 64 KiB, 50 reading and 5 stalled streams, 3 × 500 emits, 8 `ListAlerts` loops.

| Run | `GOMEMLIMIT` | Idle `VmRSS` | After the stalled phase | Peak `VmHWM` | Valid |
|---|---|---|---|---|---|
| run-1-72 | 72MiB | 24.7 MiB | 69.0 MiB | **109.4 MiB** (112,024 kB) | yes; above the 80 MiB line |
| run-1-96 | 96MiB | 24.6 MiB | 70.0 MiB | **112.0 MiB** (114,736 kB) | yes; above the 108 MiB line |
| container-160m (limit 160 MiB) | 128MiB | 26.8 MiB | 71.0 MiB | **143.2 MiB** (146,672 kB) | yes; no OOM kill, 0 restarts, healthy; cgroup peak 127.7 MiB |
| run-g (goroutine count; not deciding) | 128MiB | 25.3 MiB | — | 142.2 MiB | yes; peak 2,091 goroutines |
| prof-96 (profiling build; not deciding) | 96MiB | — | — | 113.5 MiB | yes |
| idle-node (the Node.js service) | — | **75.2 MiB** | — | 87.9 MiB (boot) | idle only |

- **Selected: `mem_limit: 160m`, `GOMEMLIMIT: 128MiB`** (FR-9's last tier). **Finding**: the port does not lower notify's memory budget. Reported to the program before the cutover. Idle resident memory falls from 75 to 25 MiB.
- Why: at 96 MiB the live heap is about 38 MiB (17.6 MiB of it the alerts queued for stalled clients); the rest is garbage between collections and up to about 2,100 goroutine stacks. The profile showed no waste to remove, and the pass line was not moved.
- One run per tier, not three: the rule takes the highest of three, so a first run above the line already decides. Run 2 at 72 MiB was started and stopped for that reason.
- Validity in every full run: no eviction, every reader got every matching alert, each stalled client drained 1,000, no unexpected ERROR line, 80 of 80 webhook rows delivered, slowest emit 0.54 s, peak 673 sockets.
- Assumptions: "every outbox row terminal" is read as the 100 seeded rows (the 1,500 rows queued by the live emits stay pending, because commsgun answers 500 with attempts left); 80 webhook rows instead of 60, so that four requests stay in flight for all 3 minutes (more load, not less).
- Harness (session tooling, not committed): `MEM_BIN=<binary> | MEM_IMAGE=<image> MEM_LIMIT=160m`, `MEM_LABEL`, `MEM_GOMEMLIMIT`, `./harness -test.run '^TestMem$'`; `VmHWM`/`VmRSS` from `/proc/<pid>/status`.

### Defect found while editing the durable suite (fixed)

- `@AC-2 @feature-266` requires the certificate verification error in the log. The step 21 boot path logged `database unavailable` for it, because FR-10(b) hides connection-level error text. RED: `TestBoot_UntrustedDatabaseCertificateIsNamed` → `logged "database unavailable"`; GREEN: the boot line now appends the TLS verification error (it names no user or password). RPC messages are unchanged.
- Step 25 done — covers AC-17 (selection).

## Session 2026-12-25 — steps 26+27 (atomic cutover, guards)

- Node sources and manifests deleted; Dockerfile, compose files, app specs, CI matrices, registries and the lockfile follow.
- RED: with `src/` gone the UI guard fails (`ENOENT … scandir services/xstockstrat-notify/src`); against the old oracle the three new `mem-limit:xstockstrat-notify` mutations fail. GREEN: UI 1,243 tests, scripts 701 tests, `pnpm install --frozen-lockfile`, actionlint, watcher copies, config wiring, produced signals all pass.
- Image: the committed Dockerfile was built with its real base images; only the module download came from the local cache (`--network none`, `GOPROXY=off`). Healthy 5 s after start; `docker exec … /app/service healthcheck` exits 0, and 1 with `GRPC_PORT` at a closed port.

## Session 2026-12-25 — step 28 (docs, reports, durable rules)

- Constitution rows, patterns, runbooks, skills and agents that named notify's TypeScript files now cite Go. `platform.feature`: five Examples tables EXTENDED, five rules CHANGED as signed, two titles reworded. Eight defect reports open; behavior note covers FR-10 (a)–(v).

## Session 2026-12-25 — step 29 (live checks before the merge)

Subject: the image built from the committed Dockerfile, host network, fake config service, real PostgreSQL. Command: a temporary dbtest-tagged test, `go test -tags dbtest -run TestLive -v ./cmd/server` (not committed).

| Check | Output |
|---|---|
| no config service | `exit 1 after 1m30s`; last line `Fatal: config snapshot timeout: 1m30s elapsed` |
| client pings every 30 s for 3 minutes, no stream | `180 s, pings every 30 s: still READY` (no GOAWAY) |
| database connections | `[1]` |
| `docker stop` with a webhook request in flight | `132ms, exit=0 oom=false`; rows `k delivered 1`, `k2 pending 0` (the row in flight is left for the next start) |

## Session 2026-12-25 — all steps done (integration)

- Merge-order gate: `merge-order.md` has no entry for `notify-go-port`. Config wiring gate exit 0.
- C-16 promotion (approved by session under the operator's autonomy grant): 15 scenarios verbatim to `services/xstockstrat-notify/acceptance/notify-go-port.feature` (AC-1, 2, 3, 5–12, 14, 16, 20, 21); AC-17 to `platform.feature`. Not promoted: AC-4, 13, 15 (already guaranteed by the owner-trust, external-fanout and commsgun suites), AC-18, 19 (one-time comparison with the Node service; carried by the golden replay and `ported-cases.tsv`).
- Defect reports resolved by this feature: none (it files eight, fixes none).

## Session 2026-12-25 — independent review before the merge

- A reviewer compared all Go sources with the Node sources: nothing above low severity; three low findings (DEV-6). Fixed: repeated `x-user-id` values. RED: `JoinMetadata(["alice" "bé"]) = "alice", want ""`; expected values recorded from grpc-js 1.14.7 over raw HTTP/2; GREEN after the fix.
- Listed as differences: (w) non-ASCII host spellings, (l) bounded shutdown wait. The list now has 22 differences.

## Session 2026-12-25 — merge of main-dev after identity's Go port (#1736)

- Every shared list keeps both services as Go; `config` is the only Node backend. No Node `configWatcher.ts` copy is left, so the `node` group of `check-watcher-copies.py` is gone; notify's `dbtls.go` joined group `go-dbtls` (byte-identical to the ledger's).
- Checks after the merge: Go suite with `-tags dbtest -race` passes; scripts 704 tests (one test used the removed `node` group and now uses `go-dbtls`); UI 1,242 and config 482 tests pass; wiring, produced signals, context map, ledger guard, actionlint and gitleaks clean.

## Session 2026-12-25 — queue handover from Node to Go

One-off run (not committed: it needs the deleted Node sources). The real Node workers of `main-dev` `4c0904f2` fill a database with 40 webhooks and 40 emails, drain part of it and are stopped with 4 requests of each kind in flight; the Go workers then drain the same database.

| Check | Result |
|---|---|
| left by Node | 28 pending webhooks and 28 pending emails (24 never tried, 4 waiting for a retry, in each queue); 4 undelivered emails whose alert was never raised |
| accepted by the receiver | 72 of 72 deliverable keys, each exactly once; the 8 refused for good (404, 401) were not sent again |
| resent keys (4 answered 503 and 4 in flight, in each queue) | 16; URL and body identical to Node's in all of them (unusual JSON, U+2028, emoji, control characters) |
| missing alerts | the 4 were raised once each; SendGrid fallback not repeated (4 by Node, 0 by Go) |

**Revert** (Go fills, drains and is stopped the same way; Node drains the rest): the same counts, 72 of 72 accepted once, 16 resent with identical URL and body, 4 missing alerts raised by Node, no fallback repeated, 3 of 3 push subscriptions intact. So a revert of the PR needs no data step.

- Limit, unchanged from Node: delivery is at least once. If a receiver acts on a request that was in flight at the stop, it gets the same request again with the same `Idempotency-Key`.
- `platform.feature`: `@AC-3..6 @feature-252` and the winston row of `@AC-11 @feature-274` moved to config, the last Node service. Checked on config: AC-3 exit 2; AC-4 97% and 100% lines, 94% in total; AC-6 exit 1 with `# pass 0`.

## Session 2026-12-25 — Node under the same load as Go

The step 25 scenario and harness, run against the Node service of `main-dev` `4c0904f2` (`node:24-alpine`, `NODE_OPTIONS=--max-old-space-size=96` as deployed, host network). One run each.

| | Node, limit 160 MiB (as deployed) | Node, limit 1 GiB | Go, limit 160 MiB |
|---|---|---|---|
| Idle `VmRSS`, 60 s after boot | 87.4 MiB | 87.4 MiB | 26.8 MiB |
| After the stalled phase | 129.0 MiB | — | 71.0 MiB |
| Peak `VmHWM` | **OOM-killed by the kernel** in the first burst, 159 MiB anonymous | **346.0 MiB** | 143.2 MiB, no kill |
| Slowest emit / `ListAlerts` answered | — | 4.23 s / 2,960 | 0.26 s / 16,715 |

- The limit stays at 160 MiB, but it now covers this load; with Node it did not. The heap flag bounds only V8's old space, not buffers and native memory.
- The 1 GiB run is marked invalid by the harness (2 of 18 webhook cycles had fewer than 4 requests open), so Node carried slightly less load; its peak is a lower bound.
- Correction: the 75.2 MiB idle figure of step 25 was taken on the host's Node 22. The deployed Node 24 image idles at 87.4 MiB.

## Session 2026-12-26 — merge of main-dev after ingest (#1738) and #1739

- 25 files conflicted. Every list now has identity, notify and ingest as Go (seven Go backends), three Python services and config as the only Node backend; NOTIFY-11 points at ingest's Go hand-off loop.
- Corrected with it: `CLAUDE.md` and `docs/setup/digitalocean.md` still called notify a Node service in the pool paragraph, and `docker-build.md` used it as the Node example.
- Checked after the merge: every line either side added to a file both changed is present or was combined on purpose; watcher copies byte-identical (seven Go); notify `-race -tags dbtest` with the golden replay, script tests (707), config coverage, wiring, signals, context map, shell freeze, actionlint, gitleaks and golangci-lint pass.

## Session 2026-12-26 — staging rollout verified

- Merged as `ffb46720` (#1727); homelab deploy run 51912616305, Go notify up at 07:10:39Z.
- Three owner-approved alerts to the owner's own account, `EmitAlert` 3/3 code 0:
  - info: stored, held back by `push.min_severity` = 2 (`gated_severity` 1).
  - warning 1: delivered over a live `StreamAlerts` stream (`delivered` 1).
  - warning 2: Web Push shown on the owner's phone, right after `RegisterPushSubscription` (code 0).
- `notify_delivery_total{channel="push",outcome="sent"}` ended at 3 for the two warnings. Read as 1 + 2: a subscription
  saved under Node still works, and the phone's new one was added before the second. Inferred from counts, not logged per device.
- `ListAlerts` 4, `GetAlert` 1, `MarkAlertRead` 1, all code 0. `StreamAlerts` ends with code 1 when the client disconnects.
- Not exercised by real traffic: webhooks, email, untargeted push (no `IDENTITY_ENDPOINT` on homelab, defect report open).
- A 23rd difference was found after the merge: letter (x), DEV entry in `implementation-spec.md`.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
