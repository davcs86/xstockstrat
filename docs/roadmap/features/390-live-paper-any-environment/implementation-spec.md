# Implementation Spec: live-paper-any-environment

**Status**: `in-progress`
**Created**: 2026-12-24
**Feature**: `docs/roadmap/features/390-live-paper-any-environment/feature.md`
**Total Steps**: 48 (Steps 34–37 superseded by Steps 44–48 after feature 391 rewrote the UI)
**Feature Branch**: `feature/live-paper-any-environment`

Discovery tree: `claude/live-paper-env-flexibility-393494@2f4bcb9 ≡ origin/feature/live-paper-any-environment (merged origin/main-dev@8d04892)`.
Every `path:line` below was read on that tree (recon.md, debate.md evidence, or a `codebase-discovery`
digest whose `Checkout:` line matched). `/sdd-execute` re-greps before editing; a moved line is not a
deviation, a missing symbol is.

Path aliases: `T` = `services/xstockstrat-trading`, `S` = `T/internal/service/trading.go`,
`B` = `T/internal/broker`, `TR` = `T/internal/repository/trading_repo.go`,
`P` = `services/xstockstrat-portfolio`, `A` = `services/xstockstrat-analysis`,
`C` = `services/xstockstrat-config`, `UI` = `services/xstockstrat-ui`, `G` = `services/xstockstrat-agent`,
`PF` = `docs/sdd/business-rules/platform.feature`. `D-n` / `R-n` = rows of `debate.md` (a later row wins
over `design.md`).

---

## Execution Summary

The order is the one fixed by the design (design.md §11, D-48, D-56): proto first, because every
service and both consumer surfaces compile against the new fields; then seven trading units (account
mode, role gate, live switch, per-account block, edit link, history filter, watchdog stopgap), each a
`service` step with its `test` step in one commit; then config, portfolio, analysis, the agent, the two
UI segments, the deploy tooling, and last the documents and durable suites. Trading goes before its
consumers so the UI and agent steps test against real server behaviour. The deploy step comes after the
code so the switch it delivers already has a reader. Both consumer surfaces named by the product spec
are reached: UI `/trader` (Steps 34–35), UI `/insights` (Steps 36–37), Agent (Steps 3, 32–33) — C-14.

Nothing in this spec turns live trading on. Setting `LIVE_TRADING_ENABLED` and changing
`platform.trading_state` happen at rollout, each after the owner's explicit yes (design.md §11 Rollout).

## Preconditions (not steps)

**P — Python port of the release-env builder (D-33, D-47).** Before Step 38 can run,
`scripts/homelab-release-env.sh` must have been replaced on `main-dev` by a behaviour-identical, tested
`scripts/homelab-release-env.py`, through its own PR from `claude/homelab-release-env-python-port`, and
proven by the automatic staging deploy. It is a tooling PR, not a step (a step PR may not target
`main-dev`, F-03).
- State at spec time: **not done**. `scripts/homelab-release-env.py` — Not found. The branch
  `claude/homelab-release-env-python-port` — Not found on `origin`. `scripts/homelab-release-env.sh`
  exists (`:16-18` target table, `:39` owned-key filter, `:43` writes `APPLICATION_ENV`/`TRADING_MODE`).
- **Done 2026-12-24.** PR #1694, merge SHA on `main-dev`: `baf38f93`; deploy run: `51674157701`
  (job "Deploy to homelab staging / deploy" succeeded; release `baf38f93e0a3-5167415770101`; 55 keys in
  the same order as the previous release, no value differing outside image digests and per-release leaf
  certificates; 12 containers healthy). The run's overall conclusion is `failure` only because of its
  "Deploy to dev / deploy" job, which targets the deleted DigitalOcean app.
- After P merges, `main-dev` is merged into the feature branch on the host (the merged tree is tested
  in the build container before the push, D-50). Steps 38–40 name the port's files by the names D-33
  fixes (`scripts/homelab-release-env.py`); the pytest file name the port chooses is not known yet and
  is marked "Not found — created by P" where it is needed.
- Steps 1–37 do not depend on P.

**B — Build container (D-46, D-50, D-52).** The hypervisor has no Go, Node, pnpm, buf, Docker,
PostgreSQL or `migrate`, and gets none. Every `**Verification**` below runs inside the throwaway
unprivileged LXC, at the root of the repository copy. Files are edited in the host worktree, go in as a
patch, are tested and committed inside, and return as a verified git bundle. No secret, token or key
enters the container. **Recorded deviation from `/sdd-execute`'s plain host commits** (D-50). Python
commands use `uv run --no-sync` (D-53e); `CI=true` is never set in the container.

**CI-only checks (never run locally; each step that depends on one says so):** the real-database jobs
(`trading-db-test`, `portfolio-db-test`, analysis `real_pg`), `migration-rerun` and the migration order
and contract gates, `config-wiring-stored` (the stored wiring set), the production e2e build, the secret
scan (D-50).

## Verification command reference

Each step repeats the commands it needs in full; the names (`V-…`) only label them. All are run from the
repository root.

```bash
# V-TRADING  (coverage gate ≥ 40% + lint; `service/`, `repository/`, `handler/`, `telemetry/`, `cmd/` are excluded from measurement)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )

# V-PORTFOLIO  (same gate)
( cd services/xstockstrat-portfolio && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-portfolio && GOWORK=off golangci-lint run --modules-download-mode=mod )

# V-ANALYSIS
( cd services/xstockstrat-analysis && uv run --no-sync pytest --cov=app --cov-fail-under=40 && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )

# V-AGENT  (threshold 40, `.github/workflows/ci.yml` Python matrix row `xstockstrat-agent`)
( cd services/xstockstrat-agent && uv run --no-sync pytest --cov=app --cov-fail-under=40 && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )

# V-CONFIG
( cd services/xstockstrat-config && pnpm run test:coverage && pnpm run lint )

# V-UI  (CI runs `pnpm run test:coverage`, `.github/workflows/ci.yml:832-834`; 40% lines/functions/statements over `src/lib/**`, `services/xstockstrat-ui/vitest.config.ts:28-37`; e2e runs through Docker)
( cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage )
python3 scripts/run-e2e.py --grep "<pattern given by the step>"

# V-SCRIPTS  (CI job `scripts-python`, `.github/workflows/ci.yml:921-959`)
( cd scripts && uv run --no-sync pytest && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )

# V-WIRING  (CI job `config-wiring`, `.github/workflows/ci.yml:1435-1459`)
node --test scripts/config-wiring.test.mjs && node scripts/check-config-wiring.mjs --final && node scripts/check-config-wiring.mjs --doc-check
```

Coverage note for every trading and portfolio `test` step: new logic is mostly in excluded packages
(`service/`, `repository/`, `handler/`) — no coverage threshold applies to it; the package tests are the
verification. Logic added to measured packages (`T/internal/middleware`, `T/internal/config`,
`T/internal/broker`) must keep the total ≥ 40%.

## Step Dependencies

Order:
- Steps 4–37 require Steps 1–3: they compile against the regenerated stubs.
- Step 8 requires Step 6 (the pool entry's `isPaper` and `displayName`). Step 10 requires Step 8 (the
  role gate sits before the switch, D-41). Step 14 requires Step 10 (`routable()`). Step 16 requires
  Step 14 (the gate order of `ReplaceOrder`, D-58). Step 19 requires Step 16 (`ignorableUnmatchedOrder`
  and `finishedBrokerStatus` are created there). Step 22 requires Step 10 (the watchdog skip of D-36).
- Step 21 requires Steps 10, 14 and 16 (it tests the codes those steps return) and open decision OD-2.
- Step 25 requires Step 14: the poller must stop writing before its grant is removed.
- Steps 27, 30, 32 require Steps 1–2 only. Step 32 also requires Step 6 (the server rejects a
  registration without a mode).
- Step 34 requires Steps 6, 8, 10, 14, 27 (per-account mode, `PermissionDenied`, `live_trading_enabled`,
  `broker_unreachable`, `Portfolio.trading_mode`). Step 36 requires Steps 30 and 34.
- Steps 38–40 require **Precondition P** and Step 10 (the deploy guard reads the trading config file).
- Steps 41–43 are last: the documents describe what the earlier steps built.

Atomic units (`**Lands with**`, step-constraints §C):
- Steps 1+2+3 land together: a `.proto` edit needs its `proto-gen` step, and the new
  `BrokerAccount.broker_unreachable` field turns the agent's descriptor-parity guard red
  (`G/tests/test_broker_account_client.py:288-318`). **This unit crosses surfaces (backend → agent) on
  purpose** (D-27, D-30): the guard compares a frozen field set with the proto descriptor, so it cannot
  be green on any tree between Step 2 and Step 3.
- Steps 4+5+6+7 land together: Step 4 deletes the seed of `broker.paper` and Step 6 deletes its only
  reader — `scripts/check-config-wiring.mjs` fails on either alone (`seeded-unread` / `read-unseeded`);
  Step 6 changes `brokerPoolEntry` and deletes two functions in a Go package whose tests compile with it.
- Steps 8+9, 10+11, 16+17, 19+20, 22+23 land together: each `service` step changes behaviour or a
  signature that existing `_test.go` files in the same package assert or compile against.
- Steps 12+13+14+15 land together: Step 12 removes one seed and adds another, Step 14 removes the one
  reader and adds the other; Step 14 changes the signature of `reconcileTick` (1 production and 35 test
  call sites).
- Steps 25+26 land together: the config service's `test` script compiles the tests (`tsc && …`,
  `C/package.json:11-12`) and existing tests in four files assert the grant that Step 25 removes.
- Steps 27+28, 30+31, 32+33 land together: existing tests pin the changed alert strings, build the two
  analysis requests without a mode, and assert the agent client's positional arguments.
- Steps 44+45 and 46+47 land together (each pair one unit); Step 46 requires Step 44 (`groupByMode`, the account state); Step 48 requires Steps 44–47. They replace Steps 34–37 on the SvelteKit UI.
- Steps 34+35 and 36+37 land together: existing Playwright specs assert the deployment badge and the
  "Paper Trading" label that the `service` steps remove.
- Steps 38+39+40 land together: the release builder, the compose file and `render-assert.jq` are
  checked by one render test; any one alone fails it.
- Steps 41+42+43 land together: the wording test of Step 43 is red until the documents of Steps 41–42
  exist (it is written first and seen failing).

Test pairing (C-08): Step 7 covers 6, 9 covers 8, 11 covers 10, 15 covers 14, 17 covers 16, 20 covers 19,
23 covers 22, 26 covers 25, 28 covers 27, 31 covers 30, 33 covers 32, 35 covers 34, 37 covers 36, 39 covers 38. Steps 3 and 21 carry their tests in their own file lists. Step 5 tests the
migration of Step 4, and Step 13 extends it for Step 12.

**Open decision OD-1 — blocks Step 12 (must be answered at `/sdd-review impl-spec`, before execution
reaches Step 12).** The design says the config migration is "one file, extended by a later step"
(D-12, D-31a, D-53f; product-spec § Database Changes). Found during this spec: the required CI job
`migration-order-gate` (`.github/workflows/ci.yml:1023-1043`) runs on every pull request with
`check-migration-order.py "origin/$BASE_REF"`, and that script refuses any up-file that is *modified*
relative to the PR base (`scripts/check-migration-order.py`: kind `M` → "an applied migration was
modified (F-01)"). Step 12's PR targets the feature branch, where the file exists after Step 4 merged, so
the gate fails and `ci-gate` (which needs it, `ci.yml:1535`) cannot go green. The design did not see
this. Options:
1. **Two files (recommended):** Step 4 creates `066_…`, Step 12 creates a second, new file `067_…`
   instead of editing `066_…`. Each reader still lands with its own migration part (D-31a holds); only
   "one file" (D-12) changes. F-01 and the gate both hold.
2. One file, created only in Step 12 with all three changes; Step 4–7 then keep the `broker.paper` seed
   and carry a temporary `seeded-unread` baseline entry in `scripts/config-wiring.json` that Step 12
   removes. Keeps D-12, breaks D-31a.
3. One file extended as designed; the Step 12–15 PR is merged with `migration-order-gate` red by an
   explicit owner decision.
Step 12 is written for option 1 and says what changes under options 2 and 3. Until the owner answers,
Step 12 is not executable; Steps 1–11 are unaffected.
**Answered by the owner, 2026-12-24: option 1 — "Two files (Recommended)" (debate.md D-60a). Step 12 is
executable as written; its option 2 and 3 notes do not apply.**

**Open decision OD-2 — decides whether Step 21 runs. Answered by the owner, 2026-12-24: option 1 —
"Keep Step 21 (Recommended)" (debate.md D-60b); Step 21 runs as written.** Found during this spec, not addressed by the
design: the trading handler passes only four status codes through to a client
(`T/internal/handler/trading.go:231-264`: InvalidArgument, NotFound, FailedPrecondition,
PermissionDenied). (a) `ResumeAccount` (`:335-345`) wraps the service error with `toGRPCError`, which
only unwraps Connect errors, so every refusal from resume — including the new live-switch
`FailedPrecondition` of `@AC-54` — reaches the client as `Internal`. (b) `Unavailable` has no case, so
the "cancel again" answers of `@AC-145` and `@AC-159` (and today's rate-limit answers, `S:1469`,
`:1499`, `:1503`) reach the client as `Internal` with the right message. The service-layer tests of
Steps 11, 15 and 17 assert the codes the scenarios name, so the scenarios pass either way. This was
read in the code, not reproduced by running the service. Options:
1. **Fix both in Step 21 (recommended):** two mapper cases and one call-site change, with client-level
   tests. Changes what clients see for existing resume and rate-limit errors (real code instead of
   `Internal`).
2. Leave the handler alone: delete Step 21; record the gap as an eighth defect report.
Step 21 is written for option 1. No other step depends on it.

Design-mandated differences from the spec template (each is a recorded decision, not an omission):
- **New env var without `docker-compose.yml` / `.do/*` entries (Step 10).** The template asks a step
  that introduces an env var to list `docker-compose.yml`, `.do/app.dev.yaml` and `.do/app.yaml`.
  `LIVE_TRADING_ENABLED` is deliberately absent from local compose (unset = off, D-20) and the two
  `.do/*` files are out of scope (product-spec § Out of Scope: DigitalOcean is decommissioned, PR 1691).
  The homelab compose entry is Step 40. Ledger `fails.md:3455` (a defaulted env var missing from one
  compose file) is answered by Step 40's render assertion, which fails when trading lacks the variable.
- **`TRADING_MODE` parity (step-constraints §A).** The §A check `grep TRADING_MODE docker-compose.yml
  .do/app.dev.yaml .do/app.yaml` is replaced: after Step 40 the variable is gone from
  `docker-compose.yml` and `deploy/homelab/compose.yml`; `.do/app.yaml:30-31` (`live`) and
  `.do/app.dev.yaml:30-31` (`paper`) are left untouched on purpose.
- **Stored wiring set comes from CI (Steps 4, 12).** `scripts/config-wiring-stored.json` is regenerated
  only by `scripts/config-wiring-stored.py`, which needs a database and `migrate`; the container has
  neither (D-46). Procedure, as in feature 386's Deviation Log
  (`docs/roadmap/features/386-indicators-warm-sandbox-pool/implementation-spec.md:971-972`): push the
  unit's commit, let the CI job `config-wiring-stored` (`ci.yml:1463-1515`) regenerate and upload the
  file as the artifact `config-wiring-stored`, download it on the host with `gh run download`, and add
  it byte-for-byte as a second commit of the same step PR (through the container bridge). Never
  hand-edit it. Until that second commit, `check-config-wiring.mjs --final` reports `STALE-STORED`
  (`scripts/check-config-wiring.mjs:714-717`) and `scripts/tests/test_config_wiring_stored.py:39-43` is
  red: that is expected and is the only allowed red. The same artifact carries
  `scripts/config-heal/dryrun-fresh.tsv`; commit it too only if CI's "Fresh 041 dry-run" diff is not
  empty. Repeat after any merge of `main-dev` that touches config migrations.
- **Migration number.** `066` is the next free number on every `origin/*` ref at spec time (highest is
  `065_indicators_sandbox_warm_pool_key`; `064_marketdata_warm_ttl` is held by
  `origin/feature/marketdata-warm-set-ttl-prune`). Re-derive when Step 4 is written and again before the
  integration merge (D-31b). A renumbering after Step 4 merged is done inside a host-side `main-dev`
  merge commit, not a step PR (the order gate is PR-only and would refuse the rename).

Open risks from design.md, and where each is handled:
- Alpaca's real edit and cancel behaviour is unproven → rollout step 4 (paper-account gate); operator
  note, Step 41. No step can prove it.
- Partly-filled refusal lags Alpaca by one fill poll; auto-sized stop-type entry not refused; taken-over
  positions have no stop; a failed first sync can halt once; approval thresholds on closing orders;
  turning live off needs `REDUCE_ONLY` → operator note rows, Step 41.
- A replacement rejected after the original filled → defect report 6, Step 18 (halt is asserted by
  AC-157, Step 17).
- Delayed fill-poller upsert writing pre-edit columns → predates the feature; follow-up feature 392.
  No step.
- Watchdog stopgap limits → defect report 1, Step 24; operator note, Step 41.
- IBKR parent fills not recognised (trading findings row 36) → no step; told to the owner at approval.
- Config migration number → re-derived (above).
- Feature 357 overlap on portfolio position listing → at spec time feature 357 is not in progress on
  this tree: the only hits are the promoted suite
  `P/acceptance/fix-portfolio-internal-position.feature:1` and its tests. `/sdd-review impl-spec`
  re-checks with the `feature-overlap` scan.
- Seven defect reports, texts shown to the owner first → Steps 18 (reports 5–7), 24 (reports 1–3),
  29 (report 4).

Deferred work: follow-up feature **392 `broker-account-adoption-baseline`**
(`origin/feature/broker-account-adoption-baseline`) — stored baseline at registration, IBKR accounts
with outside history, automatic handling of uncertain and rejected edits, lifting the two refused edits,
"a bracket only for an auto-sized order". No consumer surface of this feature is deferred.

Ledger traps applied (each cited where it shaped a step): `fails.md:4231` (every pool fixture sets the
mode explicitly), `fails.md:4019` and `:4618` (nil-dependency and `recover()` tests when a poller gains a
config read), `fails.md:2758` (new gates before the intent claim), `fails.md:1673` (gate the state write,
not only the broker call), `fails.md:3492` (two accounts holding one symbol), `fails.md:4415`/`:3214`
(signature change and call sites in one commit), `fails.md:1150` (parity guards in the proto unit),
`fails.md:3954`/`:3961` (grep tests, `.feature` files and `scripts/migration-assertions/` for retired
literals), `fails.md:4516`/`:3834` (number collisions; a down that deletes only its own rows),
`fails.md:4101` (regenerate the stored file), `fails.md:2352` (type-anchored SQL parameter, real-database
coverage), `fails.md:2307`/`:2322`/`:2499` (scope dialog assertions; grep every e2e spec; keep refetch
triggers), `fails.md:4106` (`buf breaking` baseline is `main-dev`, not the feature branch),
`fails.md:4658` (walk every operator-note instruction to a step or a filed decision — Step 43).

## Scenario Coverage

Every `@AC-N` of `acceptance.feature` (1–160) → the step whose `**Covers**` lists it. Nine scenarios are
tagged `@out-of-scope` (superseded, D-51); each is listed with its replacements and no test of its own.

| Scenarios | Step |
|---|---|
| AC-1, 2, 3, 4, 6, 8, 14, 15, 18, 19, 20, 21, 30, 31, 34, 37, 38, 39, 40, 41, 112, 113, 120, 121, 122 | 7 |
| AC-7, AC-42 | 7 (trading stamps), 28 (portfolio keeps them apart) |
| AC-9 | 5 (and Step 13 for the second key) |
| AC-65, 100, 115, 116, 134, 135, 136 | 9 |
| AC-24, 25, 26, 43, 44, 45, 48, 49, 52, 53, 54, 107, 108, 117, 138 | 11 |
| AC-28, 74, 75, 76, 77, 78, 79, 80, 81, 82, 83, 84, 101, 102, 103 | 15 |
| AC-51 | 15 (trading sends no write), 26 (config holds no grant) |
| AC-142, 143, 144, 145, 146, 147, 148, 157, 159, 160 | 17 |
| AC-149, 150, 151, 152, 153, 154, 155, 156, 158 | 20 |
| AC-128, 129, 130, 131, 132, 133 | 23 |
| AC-59, 60, 98, 99, 104, 105, 106, 114 | 28 |
| AC-22 | 28 (server), 45 (screen; first 35) |
| AC-58 | 31 |
| AC-56, AC-97 | 31 (server), 47 (screen; first 37) |
| AC-13, 23, 33, 110, 118, 141 | 33 |
| AC-88 | 3 (projection), 33 (tool) |
| AC-11, 12, 22, 29, 35, 61, 62, 63, 85, 86, 87, 89, 90, 91, 92, 93, 94, 111, 119, 123, 124, 125, 126, 127, 137, 139 | 45 (SvelteKit UI; first built by 35 on the Next.js UI) |
| AC-46, 47, 56, 95, 96, 97 | 47 (SvelteKit UI; first built by 37 on the Next.js UI) |
| AC-66, 67, 68, 69, 70, 71, 72, 73, 140 | 39 |
| AC-16, 17, 109 | 43 |
| AC-5 `@out-of-scope` → AC-120, 121, 122 | 7 |
| AC-10 `@out-of-scope` → AC-66, 67, 70 | 39 |
| AC-27 `@out-of-scope` → AC-74; AC-36 → AC-75; AC-50 → AC-80; AC-55 → AC-81 | 15 |
| AC-32 `@out-of-scope` → AC-96; AC-57 → AC-97 | 37, 31 |
| AC-64 `@out-of-scope` → AC-98, 99 | 28 |

The mapping was made from each scenario's title and `@FR` tag; `/sdd-execute` reads the scenario body
before writing its RED assertion and records any scenario that needs a second step in the Deviation Log.

---
### Step 1 — proto: mode, live-switch and block fields; old-rule comments

**Status**: `done`
**Service**: `packages/proto`
**Files**:
- `packages/proto/trading/v1/trading.proto` — modify
- `packages/proto/portfolio/v1/portfolio.proto` — modify
- `packages/proto/analysis/v1/analysis.proto` — modify
- `packages/proto/common/v1/common.proto` — modify (comment only)
- `packages/proto/config/v1/config.proto` — modify (comments only)
- `packages/proto/docs/context-constitution.md` — modify (rows PROTO-2, PROTO-3)

**Reviewers**: Proto Reviewer — field number uniqueness per message, no breaking change without a deprecation comment, `buf lint` and `buf breaking` pass; `xstockstrat-trading` owner — order execution correctness, broker API safety; `xstockstrat-portfolio` owner — P&L calculation accuracy; `xstockstrat-analysis` owner — strategy scoring determinism; `xstockstrat-ui` owner — Connect-RPC call safety; `xstockstrat-agent` owner — MCP tool contract stability

**Codebase Evidence**:
- `trading.proto:238-258` `message BrokerAccount`, highest field 12 (`halt_source`); `:242` "// is_paper is derived from the deployment environment, not chosen per account."; `:243` `bool is_paper = 4;`
- `trading.proto:260-273` `RegisterBrokerAccountRequest`, highest field 4; `:263-265` deprecation comment naming `trading.broker.paper`; `:266` `bool is_paper = 3 [deprecated = true];`
- `trading.proto:292-297` `GetTradingEnvironmentResponse`: `:293-294` `trading_mode = 1`, `:296` `string application_env = 2`; rpc comment `:32-33` "reports the deployment-fixed trading mode … the environment owns this decision."
- `trading.proto:127-128` "// If UNSPECIFIED, the service uses trading.broker.paper config key to determine mode." / `trading_mode = 12`
- `portfolio.proto:47-71` `message Portfolio`, last field `:70` `bool offline_state_unavailable = 17;`; `common/v1/common.proto` imported at `:9`; `:182` and `:211` comments say UNSPECIFIED returns all modes / combined P&L
- `analysis.proto:902-908` `QueryPnLPatternsRequest` fields 1–5; `:915-919` `GetAttributionRequest` fields 1–3; `:10` `import "common/v1/common.proto";`
- `common.proto:58-60` "trading mode is DERIVED from the environment (production=live, staging=paper)"; `config.proto:14-15` and `:43` "paper/live derives from environment"
- `packages/proto/docs/context-constitution.md:15` (PROTO-2, cites `RegisterBrokerAccountRequest.is_paper`), `:16` (PROTO-3, UNSPECIFIED on a request filter means "no filter")
- CI excludes this file from `buf breaking`: `.github/workflows/ci.yml:256` `--exclude-path trading/v1/trading.proto`; locally `scripts/buf-gen.sh:38-42` runs `buf breaking` against local `main-dev` with no exclusion, only when that ref exists.

**Lands with**: `Step 2, Step 3`

**TDD**: `N/A (proto contract; the red is the agent parity guard of Step 3)`

**Covers**: —

**Instructions**:
1. `trading.proto`
   - `BrokerAccount`: add `bool broker_unreachable = 13;` with a comment: true while the account is blocked because its broker did not answer; never true together with `halted`. Replace the `:242` comment: the mode is chosen at registration and never changes.
   - `RegisterBrokerAccountRequest`: add `xstockstrat.common.v1.TradingMode trading_mode = 5;` — required, UNSPECIFIED is rejected with `InvalidArgument`. Rewrite the `:263-265` comment: field 3 stays deprecated and ignored; it cannot carry the mode because an omitted bool reads as live (D-2).
   - `GetTradingEnvironmentResponse`: mark field 1 `[deprecated = true]`, comment "always TRADING_MODE_UNSPECIFIED; the mode belongs to the account"; add `bool live_trading_enabled = 3;` (D-3). Rewrite the rpc comment at `:32-33`. Do not touch field 2 or its comment.
   - `PlaceOrderRequest` field 12 comment (`:127`), per D-42: a value that contradicts the account is `InvalidArgument`; a live broker account requires `TRADING_MODE_LIVE`; paper and offline orders may omit it.
2. `portfolio.proto`: add `xstockstrat.common.v1.TradingMode trading_mode = 18;` to `Portfolio` (the stored mode of the rows it sums; UNSPECIFIED when the server cannot state one). Rewrite `:182` and `:211`: a read without a mode is answered only when the summed rows have one mode, else `InvalidArgument` (D-23).
3. `analysis.proto`: add `xstockstrat.common.v1.TradingMode trading_mode = 4;` to `GetAttributionRequest` and `= 6` to `QueryPnLPatternsRequest`, each commented "required: PAPER or LIVE; anything else is INVALID_ARGUMENT" (D-5).
4. `common.proto:58-60`, `config.proto:14-15,43`: replace "derived from environment" with "a property of the broker account (feature 390)". No field changes in either file.
5. `packages/proto/docs/context-constitution.md`: PROTO-2 — keep the rule, correct the cite text for `RegisterBrokerAccountRequest.is_paper` and name `trading_mode = 5` as its replacement; PROTO-3 — add the recorded exception: the two analysis selectors and the register request are *required* selectors, UNSPECIFIED is rejected (D-5).
6. Never delete or renumber a field (PROTO-2). Every new enum-typed field reuses `xstockstrat.common.v1.TradingMode`; no new enum.

**Verification**:
```bash
# inside the codegen image (Dockerfile.codegen; image name xstockstrat-codegen, scripts/localenv-setup.py:21-22)
git show-ref --verify refs/heads/main-dev   # must exist, or buf-gen.sh skips `buf breaking` (scripts/buf-gen.sh:38-42)
( cd packages/proto && buf lint && buf breaking --against "../../.git#branch=main-dev,subdir=packages/proto" )
grep -n "broker_unreachable = 13\|trading_mode = 5\|live_trading_enabled = 3" packages/proto/trading/v1/trading.proto
grep -n "trading_mode = 18" packages/proto/portfolio/v1/portfolio.proto
grep -n "trading_mode = 4\|trading_mode = 6" packages/proto/analysis/v1/analysis.proto
```
The baseline is `main-dev`, not the feature branch: a feature-branch baseline passes vacuously once this step has merged (ledger `fails.md:4106`).

---

### Step 2 — proto-gen: regenerate Go, Python and TypeScript stubs

**Status**: `done`
**Service**: `packages/proto`
**Files**:
- `packages/proto/gen/go/**` — modify (generated)
- `packages/proto/gen/python/**` — modify (generated)
- `packages/proto/gen/ts/**` — modify (generated, including `gen/ts/dist/`)

**Reviewers**: inherited from Step 1

**Codebase Evidence**:
- `scripts/buf-gen.sh:35` `buf lint`, `:48` `buf generate`, `:61-66` Python stubs through `python3 -m grpc_tools.protoc`, `:84-91` TS build through `pnpm --filter @xstockstrat/proto run build`
- CI job `proto-freshness` fails on any diff under `packages/proto/gen/` after regeneration (root `CLAUDE.md` § Proto Contract Governance)

**Lands with**: `Step 1, Step 3`

**TDD**: `N/A (generated code)`

**Covers**: —

**Instructions**:
1. Run `./scripts/buf-gen.sh` from the repository root inside the codegen image. Do not hand-edit anything under `packages/proto/gen/`.
2. Commit every changed generated file. Never read or grep the generated stubs to learn a field name — read the `.proto`.

**Verification**:
```bash
./scripts/buf-gen.sh && git status --porcelain packages/proto/gen/ | wc -l    # > 0 before the commit
./scripts/buf-gen.sh && git diff --exit-code packages/proto/gen/               # empty after the commit (second run reproduces the committed stubs)
( cd services/xstockstrat-trading && GOWORK=off go build ./... && cd ../xstockstrat-portfolio && GOWORK=off go build ./... )
( cd services/xstockstrat-ui && pnpm run typecheck )
```

---

### Step 3 — service: agent account projection carries `broker_unreachable`

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/app/client.py` — modify
- `services/xstockstrat-agent/tests/test_broker_account_client.py` — modify

**Reviewers**: `xstockstrat-agent` owner — MCP tool contract stability (return shape) and `docs/runbooks/mcp-tools.md` parity

**Codebase Evidence**:
- `G/app/client.py:2454-2465` `_account_to_dict`: `MessageToDict(..., preserving_proto_field_name=True)`; `:2463` `for _bool_field in ("is_paper", "is_active", "halted"):` (proto3 false bools are surfaced explicitly)
- `G/tests/test_broker_account_client.py:288-318` `test_account_to_dict_covers_every_broker_account_field` — frozen set at `:296-309` (12 names); any new `BrokerAccount` field fails it
- `G/tests/test_broker_account_client.py:321-341` `test_account_to_dict_always_surfaces_scalar_bools_even_when_false`, pinned set `("is_active", "is_paper", "halted")` at `:339`

**Lands with**: `Step 1, Step 2`

**TDD**: `red-green required` — the red is `test_account_to_dict_covers_every_broker_account_field` failing on the regenerated descriptor

**Covers**: `AC-88` (the projection half; the tool half is Step 33)

**Instructions**:
1. `_account_to_dict`: add `"broker_unreachable"` to the always-surfaced bool tuple at `:2463`, so a healthy account reports `broker_unreachable: false` instead of omitting the key.
2. `test_broker_account_client.py`: add `broker_unreachable` to the frozen field set (`:296-309`) and to the pinned bool set (`:339`). Add one assertion that a message with `broker_unreachable=True` projects `True`.
3. C-13: the field name is a proto name, not domain data — nothing moves to `tests/conftest.py`.
4. The tool docstring and `docs/runbooks/mcp-tools.md` change in Step 32, with the rest of the tool surface.

**Verification**:
```bash
( cd services/xstockstrat-agent && uv run --no-sync pytest tests/test_broker_account_client.py -q )
# V-AGENT
( cd services/xstockstrat-agent && uv run --no-sync pytest --cov=app --cov-fail-under=40 && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
```

---

### Step 4 — migration: config migration, part 1 — retire `trading.broker.paper`

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/migrations/066_trading_account_mode_keys.up.sql` — create
- `services/xstockstrat-config/migrations/066_trading_account_mode_keys.down.sql` — create
- `scripts/config-heal/catalog.tsv` — modify (delete row `:171`)
- `scripts/config-wiring-stored.json` — modify (CI artifact, second commit — see Step Dependencies)
- `scripts/config-heal/dryrun-fresh.tsv` — modify only if CI's fresh dry-run diff is not empty

**Reviewers**: DBA — migration numbering, up+down pair, run order; `xstockstrat-config` owner — config key naming, environment scoping

**Codebase Evidence**:
- Highest config migration on every `origin/*` ref: `065_indicators_sandbox_warm_pool_key`; no `064` on this tree
- Retire pattern: `C/migrations/034_retire_portfolio_snapshot_interval.up.sql:6-8` (`DELETE FROM config.config_values WHERE namespace = … AND key IN (…)`), down `:8-13` re-inserts with `ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING`
- Seed being retired: `C/migrations/059_trading_broker_paper_per_environment.up.sql:4-13` — rows `('trading','broker.paper','bool','true', <desc>, 'true','xstockstrat-trading','system:config-migration-feature-321','staging',NULL)` and the `'false'` production twin
- `scripts/config-heal/catalog.tsv:171` row `trading	trading.broker.paper	exact	bool	…` (reader refs `environmentIsPaper`, `resolveTradingMode`)
- `scripts/config-wiring-stored.json:4899-4922` the two `broker.paper` entries; `scripts/config-wiring.json:5` `"findings": []` (no baseline entry to remove)
- Contract (C-05) of the retired key: namespace `trading`, stored key `broker.paper`, `bool`, code default `APPLICATION_ENV != "production"`, reader `S:3192 environmentIsPaper` (read at `S:3193`), seed `059`, live through `WatchConfig`

**Lands with**: `Step 5, Step 6, Step 7`

**TDD**: `N/A (SQL migration; its shape test is Step 5)`

**Covers**: —

**Instructions**:
1. Re-derive the number first: list `services/xstockstrat-config/migrations/` on every `origin/*` ref and take the highest + 1 (D-31b). `066` is assumed below; use the derived number in both file names.
2. `…up.sql`: one statement — `DELETE FROM config.config_values WHERE namespace = 'trading' AND key = 'broker.paper';` (global and per-user rows, both environments; pattern `034`). Header comment: service, feature 390, "stored keys are namespace-relative".
3. `…down.sql`: one statement — re-insert the two `059` rows verbatim (same column list, values, description and `updated_by = 'system:config-migration-feature-321'`) with `ON CONFLICT … DO NOTHING`. Header comment as in `034` down: operator edits and per-user rows are not restored.
4. Do not edit `059_*` or any other committed migration (F-01). Do not add `-- contract-of:`.
5. `catalog.tsv`: delete line `:171`. Keep the header and every other row byte-identical (tab-separated, 10 columns).
6. `scripts/config-wiring-stored.json`: follow the CI-artifact procedure of § Step Dependencies. Never hand-edit.
7. Grep for the retired literal before committing (ledger `fails.md:3954`, `:3961`): `grep -rn "broker\.paper" services scripts docs/sdd --include='*.go' --include='*.ts' --include='*.py' --include='*.sql' --include='*.feature' --include='*.tsv' --include='*.mjs'`. Expected survivors after Steps 4–7: the `059` files and their test `C/src/__tests__/brokerPaperSeedMigration.test.ts` (history, not edited), `C/migrations/041_*` (history), `PF` and `C/docs`, `T/CLAUDE.md` (Steps 41–42). Anything else is a missed reader.
8. This migration is applied nowhere before the integration merge (D-53f).

**Verification**:
```bash
ls services/xstockstrat-config/migrations/066_*.up.sql services/xstockstrat-config/migrations/066_*.down.sql
# read both: the up deletes exactly the key the down re-inserts; the down's two tuples equal 059's
grep -c "trading.broker.paper" scripts/config-heal/catalog.tsv    # 0
# V-WIRING — before the stored-set commit the only finding is STALE-STORED; after it, clean
node --test scripts/config-wiring.test.mjs && node scripts/check-config-wiring.mjs --final && node scripts/check-config-wiring.mjs --doc-check
```
CI-only: `migration-rerun`, `migration-order-gate`, `config-wiring-stored`.

---

### Step 5 — test: config migration shape test

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/src/__tests__/tradingAccountModeKeysMigration.test.ts` — create

**Reviewers**: `xstockstrat-config` owner — config key naming, environment scoping

**Codebase Evidence**:
- Helpers: `C/src/__tests__/migrationSql.ts` — `findOne(suffix, ext)`, `splitStatements`, `onlyStatement` (`:62-66`), `SEED_INSERT_HEAD` (`:56-58`), `SEED_ON_CONFLICT` (`:59-60`), `seedRows` (`:68`)
- Existing test of the seed being retired: `C/src/__tests__/brokerPaperSeedMigration.test.ts:5-8` (`SUFFIX = '_trading_broker_paper_per_environment'`, `ACTOR = 'system:config-migration-feature-321'`), tests at `:28`, `:34`, `:52`, `:56` — it reads the `059` files, which are not edited, so it keeps passing and is **not** changed (reading of D-12's "the 059 seed test follows": nothing to follow, the retirement is asserted by the new test)
- Test runner: `C/package.json:11-12` — `tsc && node --test dist/__tests__/*.test.js`, coverage `c8 --check-coverage --lines 40`

**Lands with**: `Step 4, Step 6, Step 7`

**TDD**: `red-green required` — written first; fails because `findOne('_trading_account_mode_keys', 'up')` finds no file

**Covers**: `AC-9`

**Instructions**:
1. Assert on the Step 4 files, found by suffix (never by number, so a renumbering does not break the test): the up is exactly one statement, a `DELETE FROM config.config_values` scoped to `namespace = 'trading'` and `key = 'broker.paper'`; the down is exactly one insert-if-absent INSERT whose head is `SEED_INSERT_HEAD`, whose tail is `SEED_ON_CONFLICT`, and whose two tuples are staging `'true'` and production `'false'` with the feature-321 actor.
2. C-13: the key and actor literals have one consumer in this file; the same literals in `brokerPaperSeedMigration.test.ts` describe a different migration. Inline is compliant; no fixture module.
3. Step 13 extends this file for the second and third key.

**Verification**:
```bash
# V-CONFIG
( cd services/xstockstrat-config && pnpm run test:coverage && pnpm run lint )
grep -n "__tests__/fixtures" services/xstockstrat-config/src/__tests__/tradingAccountModeKeysMigration.test.ts   # no hit: single-consumer inline literals (C-13)
```

---

### Step 6 — service: trading takes the mode from the account

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, the paper-only dev invariant this feature replaces

**Codebase Evidence**:
- `S:75-82` `type brokerPoolEntry struct` (`client broker.Broker` `:77`, `brokerType int32` `:78`, `userID string` `:81`); populated at `S:315`, `:329` (`LoadBrokerPool` `S:298`), `:3074`, `:3112` (`RegisterBrokerAccount` `S:3052`), `:3169` (`UpdateBrokerAccountCredentials` `S:3124`); zero-value returns at `:372`, `:393`, `:395`
- `S:3192` `environmentIsPaper` — reads `broker.paper` at `:3193`; callers `:1087`, `:3064`, `:3098`, `:3181`, `:4260`
- `S:4256` `resolveTradingMode` — callers `:512` (`PlaceOrder`), `:824` (`recordOfflineOrder` `S:823`), `:3446` (`flattenAndHalt` `S:3384`)
- `S:365` `resolveAccount(accountID string)` — sole-account fallback at `S:377-395` ("auto-select only when exactly one BROKER account is registered"); callers `:479` (`PlaceOrder`), `:1385` (`CancelOrder`), `:1566` (`ReplaceOrder`); fill-poller fallback `S:1881-1904` through `fallbackLookups` (`S:1924`)
- `S:103` `validateIBKRCreds` — callers `:3083`, `:3143`
- `S:3179` `GetTradingEnvironment(_ context.Context) *tradingv1.GetTradingEnvironmentResponse`; `cfg.ApplicationEnv` returned at `:3186`
- `S:1025` `recomputeAndEmitOfflinePositions(ctx, accountID, userID)`; `S:2640`, `S:2935` `client.IsPaper()` (sync and reconcile mode, built from the record — kept, D-1); `rec.IsPaper` used at `:339`, `:3573`, `:3733`, `:3762`
- `T/internal/repository/account_repo.go:18-39` `BrokerAccountRecord` (`DisplayName` `:20`, `IsPaper` `:22`, `IsActive` `:23`); `GetBrokerAccount` `:100` has no active filter; `UpdateCredentials` `:142-149` does not touch `is_paper`
- `B/alpaca.go:24` `ClientConfig.Paper`, `:183-193` `baseURL` / `IsPaper`; `B/ibkr.go:127-129` `IsPaper`
- No production code reads the `TRADING_MODE` env var (digest: only `T/CLAUDE.md:13` and `otel_test.go:51`)

**Lands with**: `Step 4, Step 5, Step 7`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. **Pool entry (D-1).** Add `isPaper bool` and `displayName string` to `brokerPoolEntry`; set both from the account record at all five populated build sites. Add one helper on the entry that maps `isPaper` to `commonv1.TradingMode` and use it wherever a mode is derived from an account.
2. **Delete** `environmentIsPaper` and `resolveTradingMode` with every call. `APPLICATION_ENV` is no longer consulted for the mode. `S:2640` and `S:2935` keep `client.IsPaper()`.
3. **`RegisterBrokerAccount` (D-2).** `req.TradingMode` UNSPECIFIED (or any value but PAPER/LIVE) → `InvalidArgument`, before any validation call, encryption or write. `IsPaper` on the stored record = `req.TradingMode == PAPER`, at both branches (`:3064` offline, `:3098` broker). `req.IsPaper` stays ignored. All three broker types take the same rule: ALPACA, IBKR, OFFLINE.
4. **IBKR check (D-13).** `validateIBKRCreds` takes the account's mode and returns `InvalidArgument` when `ibkr_account_id` contradicts it (`DU` prefix ⇔ paper). Register passes the requested mode; credential update passes the stored `rec.IsPaper`. It runs before encryption and before any write. It is a mislabel guard only — say so in the error text and nowhere claim it proves the account type. ALPACA and OFFLINE are unaffected by this check.
5. **`UpdateBrokerAccountCredentials` (D-37).** Return `NotFound` for a record with `IsActive == false`. After the pool insert at `:3169`, re-read the record and remove the entry again when it is no longer active (deregister writes the row before it leaves the pool). The mode is never changed by this RPC.
6. **`GetTradingEnvironment` (D-3).** Stop setting `TradingMode` (it stays UNSPECIFIED). Keep `ApplicationEnv`. `LiveTradingEnabled` is set in Step 10.
7. **`PlaceOrder` mode assertion (D-42)**, at the position of the deleted call (`:512`), before sizing, the intent insert and any broker call: stated mode ≠ account mode → `InvalidArgument`; live, non-offline account with UNSPECIFIED → `InvalidArgument` "trading_mode TRADING_MODE_LIVE is required for a live account"; paper or offline account with UNSPECIFIED → the account's mode. Order types MARKET, LIMIT, STOP, STOP_LIMIT, TRAILING_STOP are all subject to the same rule; order-type handling itself is unchanged.
8. **Sole-account fallbacks never cross modes (D-14).** With no `account_id`: `PlaceOrder` auto-selects a sole live account only when the request asserts LIVE, otherwise `InvalidArgument` "account_id is required". The fill poller's fallback (`S:1881-1904`) and the empty-account cancel and replace paths (`resolveAccount` calls at `S:1385`, `:1566`) use the sole entry only when its mode equals the order's stored mode; on cancel a mismatch returns `FailedPrecondition` before the intent insert. Keep "unknown account" and "known but excluded" apart and add no I/O on the common path (ledger `insights.md:5253`).
9. **Derived records (D-1).** `recordOfflineOrder` (`:824`) and `recomputeAndEmitOfflinePositions` (`:1087`) stamp the offline account's own mode; `flattenAndHalt` (`:3446`) uses the account entry's mode for both the position lookup and the flatten order. Fills and bracket legs keep the stored order's mode — fill handling for PARTIALLY_FILLED and FILLED is otherwise unchanged.
10. **Trading-mode gate (§A).** A paper account cannot reach a live host: the broker client is built from the record's `IsPaper` (`B/alpaca.go:183-193`, `S:3727 ibkrClientConfig`). That existing gate is reused, not replaced; this step removes only the environment as its input.
11. No new outbound gRPC call. No config key is added; the reader of `broker.paper` is removed (its seed goes in Step 4).
12. Comments: at most two lines each, constraints only (root `CLAUDE.md` rule 5). Delete the comments at `S:3190-3191` and `S:4254-4255` with their functions, and reword the one at `S:511`.

**Verification**:
```bash
grep -n "environmentIsPaper\|resolveTradingMode\|broker\.paper" services/xstockstrat-trading/internal/service/trading.go   # no hit
grep -n "TradingMode\|isPaper" services/xstockstrat-trading/internal/service/trading.go | head -40                           # the mode gate reads the account
# V-TRADING — (run with Step 7's tests in the tree)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
# V-WIRING — (no read-unseeded / seeded-unread finding for broker.paper)
node --test scripts/config-wiring.test.mjs && node scripts/check-config-wiring.mjs --final && node scripts/check-config-wiring.mjs --doc-check
```

---

### Step 7 — test: account-mode tests; every pool fixture states its mode

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading_paper_env_test.go` — delete
- `services/xstockstrat-trading/internal/service/trading_account_mode_test.go` — create
- `services/xstockstrat-trading/internal/service/resolve_account_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_bracket_adoption_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_bracket_leg_poll_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_bracket_legs_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_bracket_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_broker_owner_gate_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_cancel_not_cancelable_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_fill_poll_fallback_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_flatten_rejection_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_ibkr_auth_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_offline_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_order_state_audit_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_owner_scope_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_ownership_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_rate_limit_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_replace_tif_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_state_gate_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_telemetry_test.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety

**Codebase Evidence**:
- `trading_paper_env_test.go:12` `paperEnvService`, `:23` `TestEnvironmentIsPaper_F321_AC4` — the only direct test of the two deleted functions (`:46-61`)
- Pool-entry literals in tests: 115 values in 17 files (digest §1), e.g. `trading_reconciliation_test.go:293…1249` (23), `trading_telemetry_test.go:63-66…770` (22), `trading_bracket_leg_poll_test.go:122…552` (17). All are keyed, so they compile after Step 6 and silently get `isPaper: false` — **live**
- Fakes disagree today: `fakeBroker.IsPaper()` is hard-coded true (`trading_bracket_test.go:84`); `fakeReconciliationBroker.isPaper` defaults false (`trading_reconciliation_test.go:90`, method `:123`, only `:1253` sets true)
- `RegisterBrokerAccount(` test calls: `trading_broker_owner_gate_test.go:77` (IBKR case uses `"ibkr_account_id":"U1"` at `:61`), `trading_ibkr_auth_test.go:315` (`"val-U1"` at `:283`), `trading_offline_test.go:320`, `trading_owner_scope_test.go:381` (loops ALPACA/IBKR/OFFLINE at `:377`)
- No IBKR id in the tree starts with `DU` (digest §3). `trading_ibkr_auth_test.go:248,259` is a *stored* record (`IsPaper: true`, id `U123`) loaded at boot — the D-13 check does not run there
- Harness helpers: `newTestReconciliationService` `trading_reconciliation_test.go:176`, `newTestBracketService` `trading_bracket_test.go:379`, `ownerGateService` `trading_broker_owner_gate_test.go:37`, `callCtx` `trading_owner_scope_test.go:54-62`, `swapDefaultTransport` `trading_ibkr_auth_test.go:58`, `fakeAccountRepo` `trading_bracket_test.go:642`, `offlineAccountRepo` `trading_offline_test.go:32`
- `trading_order_state_audit_test.go:813` calls `submitOrder(... TRADING_MODE_PAPER ...)` directly — signature unchanged

**Lands with**: `Step 4, Step 5, Step 6`

**TDD**: `red-green required` — new tests are written first; they fail to compile or fail on the old rule, then pass

**Covers**: `AC-1, AC-2, AC-3, AC-4, AC-6, AC-7, AC-8, AC-14, AC-15, AC-18, AC-19, AC-20, AC-21, AC-30, AC-31, AC-34, AC-37, AC-38, AC-39, AC-40, AC-41, AC-42, AC-112, AC-113, AC-120, AC-121, AC-122` (and the superseded `AC-5` through 120–122)

**Instructions**:
1. Delete `trading_paper_env_test.go`.
2. **Every pool-entry literal in the 17 files sets `isPaper` explicitly** to the mode the test means (paper unless the test is about live), and each fake broker's `IsPaper()` agrees with its entry. Assert literal enums (`TRADING_MODE_LIVE`), never a value re-derived from the fake (ledger `fails.md:4231`).
3. The four `RegisterBrokerAccount` test calls gain `TradingMode`. IBKR registrations use an id that matches the declared mode (`DU…` for paper); the missing-field test at `trading_ibkr_auth_test.go:283-315` keeps its meaning — the omitted field must still be what rejects it, so its id and mode agree.
4. `trading_account_mode_test.go` — one test per covered scenario, named with its `@AC` id. Minimum set: a live account registered with `APPLICATION_ENV=staging` and a paper one with `production` (AC-1, AC-2, AC-8); no mode rejected before any repo write, using an account repo fake that fails the test if `CreateBrokerAccount` is called (AC-3); offline with a mode (AC-18); credential update keeps the mode (AC-4) and cannot re-point an IBKR paper account at a non-`DU` id (AC-37); the four `DU` combinations (AC-19, AC-20, AC-38, AC-39); inactive account → `NotFound`, and the pool entry removed when deregistration races the update (AC-112); `PlaceOrder` contradiction (AC-6), LIVE stated → stored LIVE and sent to the live host (AC-120), live without a mode refused with no intent row and no broker call (AC-121), paper and offline without a mode accepted (AC-122); no `account_id` with one live account and no stated mode → `InvalidArgument` (AC-113); **two accounts of different modes holding the same symbol** (ledger `fails.md:3492`) → the flatten and the sync use the account's own mode (AC-7, AC-41); partial fill and full fill on a live order both recorded LIVE (AC-21, AC-40 — both fill states, §A); offline recompute stamps the account's mode (AC-34); boot with stored paper and live rows keeps each mode, and a stored order keeps its stored mode after `LoadInflightOrders` (AC-15, AC-42); with `platform.trading_state` HALTED a live order is refused, a halted live account refuses, and a live order above `approval.require_above_qty` waits for approval — each with `APPLICATION_ENV=staging` (AC-14, AC-30, AC-31).
5. Broker coverage (§A): the registration and order tests run for ALPACA and IBKR dispatch paths and for OFFLINE where the rule applies.
6. C-13: account ids and display names used by one test file stay inline. A literal needed by a second file moves to `T/internal/testdata/` (existing home: `order_rows.go`, `offline_history.go`) in this step; do not create a new testdata file speculatively.
7. Run the whole package, not only the new file: nil-dependency tests and `recover()` paths break silently when a gate moves (ledger `fails.md:4019`).

**Verification**:
```bash
ls services/xstockstrat-trading/internal/service/trading_paper_env_test.go 2>/dev/null | wc -l     # 0
grep -rn "brokerPoolEntry{" services/xstockstrat-trading/internal/service/*_test.go | grep -v "isPaper" | grep -v "map\[string\]brokerPoolEntry{$"   # review each remaining hit: only zero-value literals may lack isPaper
grep -n "TRADING_MODE_LIVE\|TRADING_MODE_PAPER" services/xstockstrat-trading/internal/service/trading_account_mode_test.go | head
# V-TRADING — new logic is in an excluded package (service/): no coverage threshold applies; the package tests are the verification
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 8 — service: trading-scope gate, account labels in alerts, live-registration record

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/middleware/authz.go` — modify
- `services/xstockstrat-trading/internal/service/trading.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety

**Codebase Evidence**:
- `T/internal/middleware/authz.go:13` `const AdminScope = 0x04`; `:17` `RequireAdminScope(ctx context.Context) error`; `:18-23` `strconv.Atoi(data.AccessScope)` (an error gives 0) then `scope&AdminScope == 0` → `PermissionDenied`. No other scope bit exists
- `RequireAdminScope` is used only at `S:3669` (`ResumeAccountSvc`); the service never reads `x-access-scope` directly
- Ownership gates: `PlaceOrder` `S:489`, `ConfirmOrder` `:974`, `CancelOrder` `:1325`, `ReplaceOrder` `:1536`; the internal flatten calls `submitOrder` directly (`S:3466`), bypassing `PlaceOrder`
- The UI already forwards the scope: `UI/src/lib/bffShared.ts:53` `String(rolesToAccessScope(claims.roles))`; `UI/src/lib/auth.ts:109` local `TRADING = 0x08`. The agent forwards it at `G/app/client.py:106`
- Alert sites (`S`): `:2423` "Broker state mismatch: %s" (reconciliation, CRITICAL), `:3367` "Account halted: %s" (halt, CRITICAL), `:3707` "Broker account %s resumed" (account, INFO), `:4016` "Bracket order failed: %s %s x%.2f" (bracket, CRITICAL), `:4461` "Order requires approval: %s %s %.2f" (approval, WARNING), `:4476` "Order filled: %s %s %.2f @ %.4f" (trade, INFO); `alertKind` constants `S:4427-4432`, `recordAlertEmit` `S:4435`
- Best-effort ledger + alert pattern after a state change: `ResumeAccountSvc` `S:3699-3714`
- Outbound `x-user-id` injection for detached calls: `S:2455`, `:3413`, `:4217`

**Lands with**: `Step 9`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. **`RequireTradingScope` (D-41).** In `authz.go` add `const TradingScope = 0x08` and `RequireTradingScope(ctx) error`, sharing one bit-check helper with `RequireAdminScope`. A missing or non-numeric scope is refused. Message: `trading scope required for a live account`, code `PermissionDenied`.
2. **Call sites**, only when the account is live: `RegisterBrokerAccount` (requested mode LIVE; after the mode validation of Step 6, before any write), `UpdateBrokerAccountCredentials` (stored mode; after ownership), `PlaceOrder` (pooled account's mode; after the ownership gate at `:489`), `ReplaceOrder` (pooled account live or stored order mode LIVE; after the ownership gate at `:1536`). An offline account registered as live follows the same rule. Not gated: `CancelOrder`, `ConfirmOrder`, deregister, reads, resume, and the internal flatten path. All broker types (ALPACA, IBKR, OFFLINE) and all five order types take the same gate.
3. Resulting order in `PlaceOrder` so far: resolve account → ownership → role → mode assertion → offline branch → halt → `platform.trading_state` (the switch and the block join in Steps 10 and 14, D-39/D-41). Every gate sits before the intent claim (ledger `fails.md:2758`).
4. **Account label (D-24).** One helper returns `<display name> (<mode>)` for an account id, from the pool entry of Step 6, falling back to the id when the account is not pooled. Use it in the six alert sites above. The exact titles and bodies are the ones written in `@AC-65` and `@AC-100`; keep category, severity, alert kind and `TargetUserId` of each site unchanged (TRADING-10).
5. **Live-registration record (D-45).** After a live account's row is stored (both branches of `RegisterBrokerAccount`), emit ledger event `account.live_registered` on stream `account:{account_id}` (payload: account id, user id, display name, broker type, mode — never credentials) and one WARNING alert to the owner, title `Live account registered: <display name> (live)`, category `account`, kind `alertKindAccount`. Both are detached and best-effort: a ledger or notify failure is logged and never fails or delays the registration. Not emitted for a paper registration, a credential update or a deregistration.
6. Header propagation (§B): no new client. The event and the alert reuse the ledger and notify clients and the detached-call metadata helper already used at `S:3699-3714`; they carry `x-user-id`, `x-access-scope` and `x-trace-id` exactly as the resume path does.
7. Fill handling, order types and broker dispatch are unaffected by this step beyond the gate and the label.

**Verification**:
```bash
grep -n "RequireTradingScope" services/xstockstrat-trading/internal/middleware/authz.go services/xstockstrat-trading/internal/service/trading.go   # 1 definition + 4 call sites
grep -n "account.live_registered" services/xstockstrat-trading/internal/service/trading.go
grep -n "x-user-id" services/xstockstrat-trading/internal/service/trading.go | head     # the detached emit path still injects the caller
# V-TRADING — (with Step 9)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 9 — test: role gate, alert labels, live-registration record

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/middleware/authz_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_owner_scope_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_account_mode_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_resume_account_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_bracket_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety

**Codebase Evidence**:
- `T/internal/middleware/authz_test.go` exists (measured package — coverage counts here)
- `trading_owner_scope_test.go:54-62` `callCtx` sets `x-user-id` and `x-access-scope` on a real gRPC client; `export_test.go:12` `NewOwnerScopeTestService`
- `trading_resume_account_test.go:168` `TestResumeAccountSvc_HappyPath`, `:318` `TestResumeAccountSvc_AlertFailureNonFatal`; `failingNotifyClient` `:353`
- `fakeNotifyClient` `trading_bracket_test.go:346`; `fakeLedgerClient` `:371`; `recordingLedgerClient` `trading_reconciliation_test.go:145`; `failingLedgerClient` `ledger_emit_mtls_test.go:19`
- Halt alert tests: `trading_bracket_test.go:772`, `:799` call `haltAccount`

**Lands with**: `Step 8`

**TDD**: `red-green required`

**Covers**: `AC-65, AC-100, AC-115, AC-116, AC-134, AC-135, AC-136`

**Instructions**:
1. `authz_test.go`: table test for `RequireTradingScope` — scope 8 and 12 pass; 0, 4, empty and `"abc"` are `PermissionDenied` with the exact message.
2. Gate tests go through the production interceptor chain, not a seeded context (ledger `insights.md:4982`): in `trading_owner_scope_test.go`, for each of the four RPCs, a live account with scope 4 is `PermissionDenied` and with scope 8 passes the gate (AC-115); cancel, deregister, list and a paper order succeed with scope 0 (AC-116). For each guard, name the test that goes red when only that guard is removed (ledger `insights.md:4840`).
3. Every existing harness that reaches a live action now carries scope 8 (D-41). Do not weaken a paper test by adding a scope it does not need.
4. Alert text: assert the exact strings of AC-65 (approval) and AC-100 (halt and resume) with a display name, and the id fallback for an account that is not pooled. Update the existing assertions in `trading_resume_account_test.go`, `trading_bracket_test.go` and `trading_reconciliation_test.go` that pin the old titles.
5. Registration record: live registration → exactly one `account.live_registered` event on `account:{id}` whose payload has no credential field, and one WARNING alert targeted at the owner (AC-134); paper registration, credential update and deregistration emit neither (AC-135); with a failing ledger client and a failing notify client the registration still succeeds (AC-136).
6. C-13: the alert strings are asserted where they are produced; no shared fixture.

**Verification**:
```bash
grep -n "AC-115\|AC-116\|AC-134\|AC-135\|AC-136\|AC-65\|AC-100" services/xstockstrat-trading/internal/service/*_test.go | head -20
# V-TRADING — confirm total ≥ 40% (middleware is a measured package)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 10 — service: live-trading switch

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/config/config.go` — modify
- `services/xstockstrat-trading/cmd/server/main.go` — modify
- `services/xstockstrat-trading/internal/service/trading.go` — modify

(`docker-compose.yml`, `.do/app.dev.yaml`, `.do/app.yaml` are **not** listed — design-mandated, see § Step Dependencies. `deploy/homelab/compose.yml` is Step 40.)

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, the paper-only dev invariant this feature replaces

**Codebase Evidence**:
- `T/internal/config/config.go:19-31` `type Config struct` (`ApplicationEnv` `:30`); `:33` `LoadFromEnv`; `:45` `ApplicationEnv: getEnv("APPLICATION_ENV", "development")`; `:49` `getEnv`
- `T/cmd/server/main.go:56` `cfg := config.LoadFromEnv()`; `:111` `service.NewTradingService(cfg, …)`; `:117` `LoadBrokerPool(ctx)` (fatal on error); `:124` `LoadInflightOrders`; loops started at `:129` fill poller, `:131` position sync, `:133` credential health, `:135` intent sweeper, `:137` bracket watchdog, `:139` reconciliation
- `S:298-342` `LoadBrokerPool`; `instantiateBrokerLocked` `S:3744`, called at `:324`, `:3107`, `:3164`
- Loop bodies that test for OFFLINE today (D-7 evidence): `pollFills` `S:1852` (`:1859`), `reconcileTick` `S:2501` (`:2507`), `syncPositions` `S:2878` (`:2888`), `checkCredentialHealth` `S:3267` (`:3274`), `flattenAndHalt` `S:3384` (`:3395`); `checkBracketProtection` `S:3520` spawns the flatten at `:3544`; fill-poller sole-account lookups `S:1881-1904`
- Gated RPCs: `PlaceOrder` `S:456`, `ConfirmOrder` `S:948`, `SnapshotOfflinePositions` `S:1181`, `CancelOrder` `S:1308`, `ReplaceOrder` `S:1519`, `RegisterBrokerAccount` `S:3052`, `UpdateBrokerAccountCredentials` `S:3124`, `ResumeAccountSvc` `S:3668`; not gated: `DeregisterBrokerAccountSvc` `S:3629`, `ListBrokerAccountsSvc` `S:3551`, `ListOrders` `S:1717`
- `T/internal/handler/trading.go:250-264` `connectCodeFromErr` maps NotFound, FailedPrecondition, InvalidArgument, PermissionDenied; `:335-345` `ResumeAccount` returns `toGRPCError(err)`, and `toGRPCError` (`:231-246`) only unwraps `*connect.Error`, so every service status from resume reaches the client as `Internal`
- `LIVE_TRADING_ENABLED` — Not found anywhere in code (new)

**Lands with**: `Step 11`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. **Read once at boot (D-7).** Add `LiveTradingEnabled bool` to `Config`; `LoadFromEnv` sets it true only for the exact value `true` of `LIVE_TRADING_ENABLED` (anything else, including `TRUE`, `1` and empty, is off). `main.go` logs the resolved state once after `:56`. It is a boot variable like the mTLS variables — never a `WatchConfig` key (F-07 as honored in design.md).
2. **Pooling (D-7, D-36, R-1).** In `LoadBrokerPool`, for a live record while the switch is off: check the switch **before** credentials are decrypted, and pool the account with its real broker type, `client: nil`, `isPaper: false`, display name, owner and its halt and credential state hydrated. An undecryptable blob on such an account does not fail the boot. At most one log line per account.
3. **`routable()`.** One predicate on the pool entry: broker type is not OFFLINE and the client is not nil. It replaces the OFFLINE test at the five loop sites above. `checkBracketProtection` skips an account that is not routable before spawning a flatten (D-36). `pollFills` skips such an account before the sole-account fallback lookups and without a per-order WARN (D-31c). Walk every iteration over the broker pool, including `LoadInflightOrders`, and confirm none dereferences a nil client (ledger `insights.md:2448`).
4. **Gates (D-8)** — `FailedPrecondition`, text naming that live trading is not enabled on this deployment. An order is live when its pooled account is live or its stored mode is LIVE. Positions:
   - `RegisterBrokerAccount`: after mode validation and the role gate, before any write (covers a live OFFLINE account);
   - `PlaceOrder`: after ownership and role, before the mode assertion (covers the offline branch);
   - `ReplaceOrder`, `ConfirmOrder`, `SnapshotOfflinePositions`: right after ownership (and role, for replace);
   - `CancelOrder`: after ownership and the offline check, before the intent insert and before the fail-open path — and it guards the local CANCELED write itself, not only the broker call (ledger `fails.md:1673`);
   - `UpdateBrokerAccountCredentials`: after ownership and role, before validation;
   - `ResumeAccountSvc`: after the not-halted early return, before the DB clear.
   Deregister and every read stay ungated.
5. Order of checks in `PlaceOrder` after this step: resolve account → ownership → role → live switch → mode assertion → offline branch → halt → `platform.trading_state` (D-39, D-41). The gate reads the pool entry (memory), which is the source the rest of `PlaceOrder` uses.
6. **`GetTradingEnvironment`** sets `LiveTradingEnabled` from the config.
7. Broker coverage (§A): the nil-client rule applies to ALPACA and IBKR live accounts; OFFLINE live accounts have no client by design and are refused by the RPC gates. Paper accounts of every type are untouched — paper trading works with the switch off. Order types and fill handling are unaffected.
8. The handler is not touched here. Today the resume gate's `FailedPrecondition` reaches a client as `Internal` (evidence above); whether to change that is open decision OD-2, isolated in Step 21. AC-54 is asserted at the service layer in Step 11.
9. No new outbound gRPC call. No config key.

**Verification**:
```bash
grep -n "LIVE_TRADING_ENABLED" services/xstockstrat-trading/internal/config/config.go          # one reader
grep -rn "LIVE_TRADING_ENABLED" services/xstockstrat-trading --include='*.go' | grep -v _test | wc -l   # 1
grep -n "routable()" services/xstockstrat-trading/internal/service/trading.go | wc -l         # ≥ 7 (5 loop sites, watchdog, fill-poller skip)
grep -n "TRADING_MODE\|TradingMode\|paper\|PAPER" services/xstockstrat-trading/internal/service/trading.go | head   # mode gate still present
grep -n "LIVE_TRADING_ENABLED\|TRADING_MODE" docker-compose.yml .do/app.dev.yaml .do/app.yaml   # docker-compose.yml: TRADING_MODE still there until Step 40; .do files unchanged; no LIVE_TRADING_ENABLED anywhere
# V-TRADING — (with Step 11)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 11 — test: nil-client live accounts, gated RPCs, boot parsing

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading_live_switch_test.go` — create
- `services/xstockstrat-trading/internal/config/config_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_account_mode_test.go` — modify (switch on in its live harnesses)
- `services/xstockstrat-trading/internal/service/trading_owner_scope_test.go` — modify (same)
- `services/xstockstrat-trading/internal/service/trading_resume_account_test.go` — modify (same, only if it holds a live account)

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety

**Codebase Evidence**:
- `T/internal/config/config_test.go:522-537` existing env-driven tests of `LoadFromEnv` / `APPLICATION_ENV`
- Loop tick functions callable from tests: `pollFills` `S:1852`, `reconcileTick` `S:2501`, `syncPositions` `S:2878`, `checkCredentialHealth` `S:3267`, `checkBracketProtection` `S:3520`
- `ibkrAuthService` `trading_ibkr_auth_test.go:71` and `testEncKeyHex` `:31` (a service with a real encryption key, for the "not decrypted" assertion); `fakeBracketRepo` `trading_bracket_test.go:118`
- A config-guard test that panics on an unrelated config read in the same tick is a known trap (ledger `fails.md:4618`)

**Lands with**: `Step 10`

**TDD**: `red-green required`

**Covers**: `AC-24, AC-25, AC-26, AC-43, AC-44, AC-45, AC-48, AC-49, AC-52, AC-53, AC-54, AC-107, AC-108, AC-117, AC-138`

**Instructions**:
1. **The nil-client test (hard requirement, D-7/D-36).** One pool with a live ALPACA entry, a live IBKR entry (both `client: nil`), a live OFFLINE entry and a paper ALPACA entry with a counting fake broker. Run every loop tick once (`pollFills`, `reconcileTick`, `syncPositions`, `checkCredentialHealth`, `checkBracketProtection` with an expired bracket on the live account, `LoadInflightOrders`) and every gated RPC: no panic, no call on any live client, the paper account is processed normally (AC-26, AC-52). The fill poller logs at most one line for the live account and no per-order WARN (AC-107); the watchdog does not spawn a flatten on every tick (AC-108).
2. Per-RPC gate tests, each asserting `FailedPrecondition` **and** that nothing was written (no intent row, no order status change, no repo write): register (AC-24), place on a live account and on a live offline account (AC-25, AC-45), cancel (AC-43), credential update (AC-48), replace and confirm (AC-53), snapshot and resume — the account stays halted (AC-54). Reads return the live account and its orders (AC-44); deregister succeeds (AC-49).
3. A caller without the trading scope gets `PermissionDenied`, not the switch error (AC-117): the role is checked first.
4. Boot: stored live credentials are not decrypted while the switch is off — use a blob that cannot be decrypted and assert `LoadBrokerPool` succeeds and the entry is pooled with a nil client (AC-138).
5. `config_test.go`: table for `LIVE_TRADING_ENABLED` — `true` → on; unset, empty, `false`, `TRUE`, `1`, `yes` → off.
6. For each fail-closed guard in a loop, name the test that goes red when only that guard is removed (ledger `insights.md:4840`). Use counting fakes; do not rely on a nil config watcher (ledger `fails.md:4618`).
7. C-13: single-consumer literals stay inline.
8. **Earlier live tests (review item 1).** The switch defaults to off and the harnesses build `cfg: &config.Config{}` (18 sites, e.g. `trading_offline_test.go:313`). Every test added by Steps 7 and 9 that uses a live account (AC-1, 14, 30, 31, 115, 120, 121, 134) must run with the switch on from this commit: set it in those tests' harness. Find them with `grep -ln "isPaper: *false\|TRADING_MODE_LIVE" services/xstockstrat-trading/internal/service/*_test.go`; a file found there and not listed above is added to the staged list and recorded as a deviation (P-03). Paper-only harnesses stay on the zero config.

**Verification**:
```bash
grep -c "func Test" services/xstockstrat-trading/internal/service/trading_live_switch_test.go
# V-TRADING — confirm total ≥ 40% (internal/config is a measured package)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---
### Step 12 — migration: config migration, part 2 — retire `systemic_threshold_pct`, seed `unreachable_ticks`

**Status**: `done`
**Blocked on**: open decision OD-1 (§ Step Dependencies) — not executable until the owner answers
**Service**: `xstockstrat-config`
**Files** (written for OD-1 option 1):
- `services/xstockstrat-config/migrations/067_trading_reconciliation_unreachable_ticks.up.sql` — create
- `services/xstockstrat-config/migrations/067_trading_reconciliation_unreachable_ticks.down.sql` — create
- `scripts/config-heal/catalog.tsv` — modify (delete row `:186`; add one row for the new key)
- `scripts/config-wiring-stored.json` — modify (CI artifact, second commit)
- `scripts/config-heal/dryrun-fresh.tsv` — modify only if CI's fresh dry-run diff is not empty

**Reviewers**: DBA — migration numbering, up+down pair, run order; `xstockstrat-config` owner — config key naming, environment scoping

**Codebase Evidence**:
- Order gate: `.github/workflows/ci.yml:1023-1043` job `migration-order-gate` → `scripts/check-migration-order.py "origin/$BASE_REF"`; the script fails on any `M` of an existing `*.up.sql` ("an applied migration was modified (F-01)") — the reason for OD-1
- Stored rows to retire: `scripts/config-wiring-stored.json:5259-5282` — `trading` / `reconciliation.systemic_threshold_pct`, `float`, default `0.5`, both environments, global, from `041_heal_config_keys_to_reader_catalog.up.sql` (`C/migrations/041_*.up.sql:224`)
- Sibling key that stays: `reconciliation.grace_ticks` (`config-wiring-stored.json:5187-5210`, `catalog.tsv:183`)
- `scripts/config-heal/catalog.tsv:186` row `trading	trading.reconciliation.systemic_threshold_pct	exact	float	0.5	…	services/xstockstrat-trading/internal/service/trading.go:StartReconciliationPoller	false`; row shape for an int key: `:183`
- Seed shape: `C/migrations/065_indicators_sandbox_warm_pool_key.up.sql` (column list, two tuples staging + production, `ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING`); down scoped by `updated_by` + `value_data` + `user_id IS NULL` (`065_*.down.sql`)

**Lands with**: `Step 13, Step 14, Step 15`

**TDD**: `N/A (SQL migration; its shape test is Step 13)`

**Covers**: —

**Instructions**:
1. **Config key contract (C-05) — new key.** Namespace `trading`; stored key `reconciliation.unreachable_ticks` (FQN `trading.reconciliation.unreachable_ticks`, display only); `value_type` `int`; default `10`; reader `S:2359 StartReconciliationPoller` (added in Step 14, beside the `grace_ticks` read at `S:2369`); seed migration: this file; live: read on every poller tick through the `WatchConfig` cache (`T/internal/config/watchcore.go:393 GetInt`), no restart. Global, both environments, no per-user row.
2. Re-derive the number as in Step 4 (highest on every `origin/*` ref + 1; `067` assumes Step 4 took `066`).
3. `…up.sql`, two statements:
   - `DELETE FROM config.config_values WHERE namespace = 'trading' AND key = 'reconciliation.systemic_threshold_pct';`
   - one insert-if-absent of `('trading', 'reconciliation.unreachable_ticks', 'int', '10', <description>, '10', 'xstockstrat-trading', 'system:config-migration-feature-390', <env>, NULL)` for `staging` and `production`, column list and `ON CONFLICT … DO NOTHING` exactly as `065`. Description: consecutive reconciliation ticks with a failed broker read before the account is blocked; effective value `max(value, 1 + grace_ticks)`.
4. `…down.sql`, two statements, the inverse: delete the two seeded rows scoped by `updated_by = 'system:config-migration-feature-390'`, `value_data = '10'`, `user_id IS NULL` (a row an operator changed is never deleted — ledger `fails.md:3834`); re-insert `reconciliation.systemic_threshold_pct` (`float`, `0.5`, the `041` description, both environments, namespace-relative key) with `ON CONFLICT … DO NOTHING`.
5. `catalog.tsv`: delete line `:186`; add one row for `trading.reconciliation.unreachable_ticks` in the shape of `:183` (`exact`, `int`, `10`, reader `…/trading.go:StartReconciliationPoller`). `scripts/check-config-wiring.mjs:527` and `scripts/config-heal-dryrun.py:160` read this file. Not verified: whether a catalog row is required for a key seeded after `041` (no key seeded by `065` has one — `grep -c warm_pool scripts/config-heal/catalog.tsv` is 0). If `check-config-wiring.mjs --final` is clean without the new row, do not add it and record that in the Deviation Log.
6. Stored wiring set: CI-artifact procedure of § Step Dependencies. Never hand-edit.
7. Under OD-1 **option 3** instead: no new files — append both statements to Step 4's up file and prepend their inverses to its down file; the `migration-order-gate` failure on this PR is the accepted one. Under **option 2**: Step 4 creates no migration; this step creates the single file with all three changes and removes the temporary baseline entry.
8. Grep for the retired literal (ledger `fails.md:3954`): `grep -rn "systemic_threshold_pct" services scripts docs/sdd`. Expected survivors after Steps 12–15: `C/migrations/041_*` (history), the new down file, documents edited in Steps 41–42.

**Verification**:
```bash
ls services/xstockstrat-config/migrations/067_*.up.sql services/xstockstrat-config/migrations/067_*.down.sql
# read both: the down deletes exactly the two rows the up seeds and re-inserts exactly the key the up deletes
grep -c "systemic_threshold_pct" scripts/config-heal/catalog.tsv     # 0
# V-WIRING — before the stored-set commit the only finding is STALE-STORED; after it, clean
node --test scripts/config-wiring.test.mjs && node scripts/check-config-wiring.mjs --final && node scripts/check-config-wiring.mjs --doc-check
```
CI-only: `migration-rerun`, `migration-order-gate`, `config-wiring-stored`.

---

### Step 13 — test: config migration shape test, part 2

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/src/__tests__/tradingAccountModeKeysMigration.test.ts` — modify

**Reviewers**: `xstockstrat-config` owner — config key naming, environment scoping

**Codebase Evidence**:
- `C/src/__tests__/globalIntSeedCases.ts:48` `globalIntSeedCases(seed)` — shared cases for a two-row global int seed; it expects the up file to be exactly one INSERT and the down to be unconditional, so it does **not** fit a file that also deletes a key and whose down is scoped by `updated_by`
- `C/src/__tests__/migrationSql.ts` `findOne`, `splitStatements`, `seedRows` (`:68`), `SEED_INSERT_HEAD`, `SEED_ON_CONFLICT`

**Lands with**: `Step 12, Step 14, Step 15`

**TDD**: `red-green required` — fails first on the missing `_trading_reconciliation_unreachable_ticks` file

**Covers**: `AC-9` (second half: the reconciliation keys)

**Instructions**:
1. Add cases for the Step 12 files, found by suffix: the up has exactly two statements — the scoped `DELETE` of `reconciliation.systemic_threshold_pct` and an insert-if-absent whose two tuples are `trading` / `reconciliation.unreachable_ticks` / `int` / `10` / `xstockstrat-trading` for `staging` and `production`, `user_id` NULL; the down deletes only rows with the feature-390 actor and value `10`, and re-inserts the retired key with value `0.5` and a namespace-relative key (no `trading.` prefix).
2. Do not use `globalIntSeedCases` (evidence above); use `splitStatements` and `seedRows` directly.
3. Under OD-1 option 3 the assertions move to the single file's suffix; the statement counts become three and three.

**Verification**:
```bash
# V-CONFIG
( cd services/xstockstrat-config && pnpm run test:coverage && pnpm run lint )
```

---

### Step 14 — service: broker failure typing, per-account block, escalation removed

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/broker/alpaca.go` — modify
- `services/xstockstrat-trading/internal/broker/ibkr.go` — modify
- `services/xstockstrat-trading/internal/broker/ibkr_session.go` — modify
- `services/xstockstrat-trading/internal/service/trading.go` — modify
- `services/xstockstrat-trading/internal/config/config.go` — modify (delete `Watcher.SetConfig`)
- `services/xstockstrat-trading/internal/telemetry/otel.go` — modify (delete the escalation counter)

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, fill detection

**Codebase Evidence**:
- Sentinels: `B/broker.go:20` `ErrInvalidCredentials`, `:32` `ErrRateLimited`
- Alpaca: `ListOrders` `B/alpaca.go:485` (`ListOrdersLimit = 500` `:481`); `GetPositions` `:530`, non-200 returned as a plain error at `:543`; 401/403 typed only in `ValidateCredentials` (`:643-644`); 429 typed only on the paced path (`:142`, `:167`)
- IBKR: `ListOrders` `B/ibkr.go:454` (non-OK `:467-468`), `GetPositions` `:492` (`:502-503`); `B/ibkr_session.go:367-372` `sessionErr` keeps `%w` only for credentials and formats everything else with `%v`; status error `:137`; no 429 handling anywhere in the IBKR adapter
- Poller: `S:2359` `StartReconciliationPoller`; `S:2369-2370` `s.reconcileTick(ctx, int(s.cfgW.GetInt("reconciliation.grace_ticks", 1)), s.cfgW.GetFloat("reconciliation.systemic_threshold_pct", 0.5))`
- `S:2501` `reconcileTick(ctx, graceTicks int, systemicThresholdPct float64) (systemicCount, totalAccounts int)`; `S:2386` `recordReconciliationCandidate(key string, graceTicks int) bool` (callers `:2573`, `:2583`, `:2617`, `:2685`); `S:196-197` `reconcileCandidates map[string]int` + mutex
- Escalation: `S:2711` `escalateSystemic` (call `:2701`); `S:47` `configSetConfigForwarder` interface, field `configSetter` `:137`, wired to the config watcher inside the constructor at `:269`, used `:2717` (`SetConfig(ctx, "trading-reconciliation-poller", …)`); alert `:2729`; counter `T/internal/telemetry/otel.go:336`, `RecordEscalationSystemic` `:376-378` (call `S:2712`); `T/internal/config/config.go:124-131` `Watcher.SetConfig`
- Halt state: `S:184` `haltedMu sync.Mutex`; `haltAccount` `S:3344`; resume `S:3668`; deregister `S:3629`
- Account mapper: `recordToProtoAccount` `S:3568`, production callers `:3076`, `:3119`, `:3174`, `:3561`, `:3680`, `:3724`
- Flatten rate-limit branch: `S:3462-3490` (halt-first, retries with fresh client order ids, `order.max_retries`); cancel and replace rate-limit refusal `S:1493 refuseRateLimitedMutation` (callers `:1397`, `:1631`)
- `alertKind` constants `S:4427-4432` (no connectivity kind today)

**Lands with**: `Step 12, Step 13, Step 15`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. **Adapter typing (D-19).** Alpaca: `ListOrders` and `GetPositions` return `ErrInvalidCredentials` (wrapped with `%w`) on HTTP 401/403 and `ErrRateLimited` on an unpaced 429. IBKR: a 429 at the Live Session Token handshake and on `ListOrders` / `GetPositions` returns `ErrRateLimited`; `sessionErr` keeps whichever sentinel it received with `%w`. Nothing else is typed: a 429 on the IBKR contract search or order POST stays an ordinary rejection (D-34). OFFLINE has no adapter.
2. **Delete the platform-wide escalation (D-11).** Remove `escalateSystemic`, the `configSetConfigForwarder` interface with the `configSetter` field and its wiring, `Watcher.SetConfig` (the method that attaches `x-internal-caller`, `T/internal/config/config.go:122-131`), the counter `trading.escalation.systemic` with `RecordEscalationSystemic`, and the `systemicThresholdPct` parameter. `reconcileTick`'s two return values exist only for the escalation — remove them with it; the per-tick failed count that `logTick` receives (`S:2704`) stays as a local. The poller no longer reads `reconciliation.systemic_threshold_pct` and never writes `platform.trading_state`.
3. **New signature**: `reconcileTick(ctx context.Context, graceTicks, unreachableTicks int)`. `StartReconciliationPoller` reads `reconciliation.unreachable_ticks` (default 10) on every tick, beside `grace_ticks`. Update the production call (`S:2369`) and the 35 test calls in the same commit (ledger `fails.md:4415`, `:3214`; Step 15).
4. **Failure classification (D-19)**, on a broker read error, in this order: parent context cancelled → return, nothing counted; `ErrInvalidCredentials` or `ErrRateLimited` → skip the account for this tick (run held); anything else → one failed tick for that account. Other accounts are processed normally in the same tick.
5. **Run arithmetic (D-25, D-32).** `n = max(unreachableTicks, 1 + max(graceTicks, 0))`; pass `n - 1` to `recordReconciliationCandidate` under a per-account key in `reconcileCandidates`. The counter deletes itself when it fires, so it fires again every `n` failed ticks: setting the block is idempotent and the alert is sent only on the unblocked → blocked transition.
6. **Run semantics (D-10, D-18).** The run resets on any tick where the broker answered both reads, even if a platform-side read then failed. It is held only on a tick skipped before the broker answered both calls.
7. **Block state (D-17).** `brokerUnreachable map[string]time.Time` on the service, guarded by `haltedMu`; in memory only — no DB write, no `HaltSource` value, no ledger event. Set on the firing tick after re-checking under the lock that the account is still pooled and not halted. Blocked accounts keep being polled. `haltAccount`, resume and deregister delete the run and the block (a halt deletes the block under the same lock, so `halted` and `broker_unreachable` are never both true). Accounts that are not `routable()` and halted accounts are never counted or blocked.
8. **Lift (D-17, D-18).** Only on a clean tick: both broker calls, the platform read and the DB lookups succeeded and no mismatch was seen, including one still inside its grace window. A mismatch found on recovery keeps the block until the halt replaces it.
9. **Refusals (D-17, D-29).** `PlaceOrder` and `ReplaceOrder`, after the halt check and before `platform.trading_state`: `FailedPrecondition`, text naming `<display name> (<mode>)` and containing "when the broker answers and the reconciliation check passes" (pointing at the credentials when their status is INVALID). A halt error wins. `CancelOrder` and the emergency flatten stay allowed. Final `PlaceOrder` order: resolve → ownership → role → live switch → mode assertion → offline → halt → block → `trading_state` (D-39). The refusal sits before the intent claim (ledger `fails.md:2758`). All five order types are refused alike.
10. **Alerts (D-24).** New `alertKind` for connectivity. On block: CRITICAL, title `Broker unreachable: <label>`; on lift: WARNING, title `Broker reachable again: <label>`; category `broker_connectivity`, targeted at the owner, emitted through `recordAlertEmit`. Reuse the label helper of Step 8.
11. **`BrokerAccount.broker_unreachable` (D-30).** `recordToProtoAccount` takes a required `brokerUnreachable bool`; its only production caller is one new service method that reads the block map under `haltedMu`, so all six response sites (register ×2, credential update, list, resume ×2) agree and a forgotten site does not compile.
12. **IBKR flatten on a rate-limited handshake (D-34).** No new branch: with instruction 1 the flatten takes the existing halt-first branch at `S:3462-3490` for IBKR as for Alpaca — the attempt is stored REJECTED, the account halts with one CRITICAL alert before the second attempt, retries use fresh client order ids for the first attempt plus `order.max_retries` retries, and the account stays halted. An IBKR cancel or replace refused by a 429 handshake takes `refuseRateLimitedMutation`. Verify by test, change code only where a test of Step 15 is red.
13. Fill handling (PARTIALLY_FILLED, FILLED) is unchanged; no new broker call enters the reconciler or the fill poller.
14. No new outbound gRPC client: the alert reuses the notify client. Config key read: `reconciliation.unreachable_ticks`, seeded by Step 12 (contract there).
15. A poller that gains a config read must still survive a nil config watcher where existing tests construct the service without one (ledger `fails.md:4019`, `:4618`).

**Verification**:
```bash
grep -rn "escalateSystemic\|configSetter\|configSetConfigForwarder\|x-internal-caller\|systemicThresholdPct\|RecordEscalationSystemic\|systemic_threshold_pct" services/xstockstrat-trading --include='*.go' | grep -v _test   # no hit
grep -n "reconciliation.unreachable_ticks" services/xstockstrat-trading/internal/service/trading.go                     # one reader
grep -n "brokerUnreachable" services/xstockstrat-trading/internal/service/trading.go | head
grep -n "ErrRateLimited\|ErrInvalidCredentials" services/xstockstrat-trading/internal/broker/alpaca.go services/xstockstrat-trading/internal/broker/ibkr.go services/xstockstrat-trading/internal/broker/ibkr_session.go
# V-TRADING — (with Step 15)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
# V-WIRING — (no read-unseeded for unreachable_ticks, no seeded-unread for systemic_threshold_pct)
node --test scripts/config-wiring.test.mjs && node scripts/check-config-wiring.mjs --final && node scripts/check-config-wiring.mjs --doc-check
```

---

### Step 15 — test: block boundaries, classification, mapper parity, escalation gone

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading_broker_unreachable_test.go` — create
- `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_telemetry_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_ibkr_auth_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_rate_limit_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_flatten_rejection_test.go` — modify
- `services/xstockstrat-trading/internal/service/telemetry_allowlist_test.go` — modify
- `services/xstockstrat-trading/internal/config/config_test.go` — modify
- `services/xstockstrat-trading/internal/broker/alpaca_test.go` — modify
- `services/xstockstrat-trading/internal/broker/ibkr_test.go` — modify
- `services/xstockstrat-trading/internal/broker/ibkr_session_internal_test.go` — modify (the `sessionErr` sentinel case)
- `services/xstockstrat-trading/internal/testdata/caller_ids.go` — delete

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, fill detection

**Codebase Evidence**:
- `reconcileTick(` test calls: `trading_ibkr_auth_test.go:381`; `trading_reconciliation_test.go` (29 sites, e.g. `:302`, `:912`, `:1319`); `trading_telemetry_test.go:271`, `:565`, `:752`, `:755`, `:758`
- Escalation tests to delete: `fakeConfigSetter` `trading_reconciliation_test.go:900`; `svc.configSetter` assigned at `trading_ibkr_auth_test.go:379`, `trading_reconciliation_test.go:930`, `:981`, `trading_telemetry_test.go:562`; counter assertions `trading_telemetry_test.go:568-569`, `T/internal/service/telemetry_allowlist_test.go:39` (allowlist entry) and `:51` (`telemetry.RecordEscalationSystemic(ctx)`); `Watcher.SetConfig` tests `T/internal/config/config_test.go:570`, `:605`
- Mapper test calls: `trading_reconciliation_test.go:44`, `:69` (`recordToProtoAccount`)
- Fakes: `fakeReconciliationBroker` (`trading_reconciliation_test.go:87-123`), `noopAccountRepo` `:258`, `rlReplaceBroker` `trading_rate_limit_test.go:596`, `swapDefaultTransport` `trading_ibkr_auth_test.go:58` (IBKR handshake over a fake transport), `memIntentRepo` `trading_flatten_rejection_test.go:40`
- `T/internal/testdata/caller_ids.go:5` `ReconciliationPollerCallerID` — the file's only constant; consumers are `trading_reconciliation_test.go:960-961` and `T/internal/config/config_test.go:591-614`, all deleted by this step, so the file goes too

**Lands with**: `Step 12, Step 13, Step 14`

**TDD**: `red-green required`

**Covers**: `AC-28, AC-51, AC-74, AC-75, AC-76, AC-77, AC-78, AC-79, AC-80, AC-81, AC-82, AC-83, AC-84, AC-101, AC-102, AC-103` (and the superseded `AC-27, AC-36, AC-50, AC-55`)

**Instructions**:
1. Update all 35 test calls of `reconcileTick(` to the new signature; delete the escalation tests, `fakeConfigSetter`, the counter assertions, the two `SetConfig` tests and `internal/testdata/caller_ids.go`.
2. `trading_broker_unreachable_test.go`, one test per scenario, named with its `@AC` id:
   - boundary (D-25): with value 10 and grace 1 an order is accepted after tick 9, refused after tick 10 with the exact message parts of AC-74, exactly one CRITICAL alert by tick 20; value 1 with grace 1 acts on tick 2; the other account and `platform.trading_state` are untouched (AC-74, AC-28);
   - non-consecutive failures do not block (AC-75); lift on the first clean tick with exactly one WARNING and no `ResumeAccount` call (AC-76); replace refused with the stored quantity unchanged, cancel reaches the broker, flatten is submitted (AC-77); a mismatch on recovery keeps the refusal, then halts with `HALT_SOURCE_RECONCILIATION` and no "reachable again" alert (AC-78); a platform-side read failure restarts the run and does not lift a block (AC-79);
   - classification outlines: Alpaca 401, 403 and IBKR 401 (AC-80); 429 on Alpaca `ListOrders`, Alpaca `GetPositions`, the IBKR handshake, IBKR `ListOrders`, IBKR `GetPositions` (AC-81) — neither halted nor blocked, no `broker_connectivity` alert;
   - list, credential update and resume all report `broker_unreachable: true`, `halted: false` and the account stays blocked (AC-82); a halt clears the flag and the order error contains "account is halted" (AC-83); a fresh service (restart) reports false after tick 9 and true after tick 10 (AC-84);
   - no call to a config setter exists: the tick over a pool where every account fails leaves `platform.trading_state` unread and unwritten (AC-51, trading half).
3. **Parity test (D-30)**: every field of `tradingv1.BrokerAccount` (walk the descriptor) is either set by the mapper or listed in an explicit exemption set — a new proto field fails the test.
4. IBKR rate limit (D-34) through `swapDefaultTransport`: handshake 429 once then success → halted with exactly one CRITICAL halt alert before the second attempt, first attempt REJECTED, second accepted with a different client order id, still halted (AC-101); handshake always 429 with `order.max_retries` 3 → exactly 4 REJECTED flatten orders with 4 distinct client order ids, no order POST (AC-102); cancel twice → the first fails with "refused by the broker rate limit; the order is unchanged", the second reaches the broker and the order is CANCELED (AC-103).
5. Adapter tests (measured package): Alpaca `ListOrders` / `GetPositions` 401, 403, 429 map to the sentinels (`errors.Is`); IBKR handshake and both reads on 429; `sessionErr` keeps the sentinel.
6. For each fail-closed guard name the test that goes red when only that guard is removed (ledger `insights.md:4840`); use a counting fake for the config watcher (ledger `fails.md:4618`).
7. Broker coverage (§A): ALPACA and IBKR both exercised; an OFFLINE account in the pool is never counted. Order types: the refusal test loops MARKET, LIMIT, STOP, STOP_LIMIT, TRAILING_STOP. Fill states: one case asserts that a PARTIALLY_FILLED order on a blocked account can still be cancelled.
8. **Seeded-key read (review item 5, C-05).** One test builds a config snapshot holding `reconciliation.unreachable_ticks` = 3 under namespace `trading` and drives the poller's own read (the function `StartReconciliationPoller` uses each tick, not a parameter): the block starts on the 3rd failed tick. A second case with no row uses the code default 10. Use a counting fake watcher (ledger `fails.md:4618`).
9. C-13: single-consumer literals inline.

**Verification**:
```bash
grep -rn "fakeConfigSetter\|RecordEscalationSystemic\|escalation.systemic\|ReconciliationPollerCallerID" services/xstockstrat-trading --include='*_test.go'   # no hit
grep -c "func Test" services/xstockstrat-trading/internal/service/trading_broker_unreachable_test.go
# V-TRADING — total ≥ 40% (internal/broker and internal/config are measured packages)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 16 — service: an edited order stays linked to its broker order; stop-order guard

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/broker/broker.go` — modify
- `services/xstockstrat-trading/internal/broker/alpaca.go` — modify
- `services/xstockstrat-trading/internal/repository/trading_repo.go` — modify
- `services/xstockstrat-trading/internal/repository/order_intent_repo.go` — modify (interface comment only)
- `services/xstockstrat-trading/internal/service/trading.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, fill detection

**Codebase Evidence**:
- `B/broker.go:38-52` `type BrokerOrder struct` — no quantity, price, replaced-by or created-at field; `:28` `ErrOrderNotCancelable`
- `B/alpaca.go:201-222` `AlpacaOrder` (`qty` `:206`, `limit_price` `:212`, `stop_price` `:213`, `created_at` `:214`, legs `:218-221`; no `replaced_by`); maps: `SubmitOrder` `:322-331`, `ReplaceOrder` `:364` returning only id and status (`:422`), `GetOrder` `:466-476`, `ListOrders` `:521-524`; `CancelOrder` `:336`, HTTP 422 → `ErrOrderNotCancelable` `:352`
- `TR:53` `UpsertOrder`; `ON CONFLICT … DO UPDATE SET` at `TR:77-86` updates `broker_order_id, status, filled_qty, filled_avg_price, updated_at, account_id, broker_type, filled_at, fees` — not `qty`, `limit_price`, `stop_price`, `time_in_force` (trading findings row 30, `T/docs/context-constitution-findings.md:30`)
- `T/internal/repository/order_intent_repo.go:52-54` — "ReleasePendingIntent deletes a dedup row only while PENDING and only after a definite broker non-processing (broker.ErrRateLimited)."; implementation `:156-165`
- `S:1308` `CancelOrder`; `S:1376` `prevIntent := order.IntentState`; not-cancelable branch `S:1393` → `S:1461 reconcileNotCancelable(ctx, order, entry, intentID)`; `S:1469` existing `Unavailable` answer; `S:1484 alpacaCallContext`; `S:1493 refuseRateLimitedMutation(ctx, op, order, intentID, prevIntent, cause)` (callers `:1397`, `:1631`)
- `S:1519` `ReplaceOrder`; ownership `:1536`; status gate `S:1540-1548`; broker call `S:1629`; final upsert and event `S:1644-1661`
- Unknown-order step of reconciliation: `S:2593-2620` (candidate at `:2617`); `S:2343 isTerminalOrderStatus`
- `S:4035` `maybeSubmitBracket(ctx, order, accountEntry, brokerOrder, stopPrice, entryPriceProxy, bracketOrdersEnabled)`; existing guard `S:4036-4037`; callers `:796`, `:2293`, `:2311`; `S:4067 createBracket`

**Lands with**: `Step 17`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-54, D-57, D-58, D-59 — trading only; no proto, migration or config):
1. **`BrokerOrder`** gains `CreatedAt time.Time`, `ReplacedBy string`, `Qty`, `LimitPrice`, `StopPrice float64`. `AlpacaOrder` decodes `replaced_by`. One method `AlpacaOrder.normalized()` builds the `BrokerOrder` for replace, single read and list; `created_at` is parsed as RFC 3339 and an unparsable value leaves `CreatedAt` zero. `SubmitOrder` keeps its own mapping. IBKR leaves the new fields zero.
2. **`ReplaceOrder` adopts the new id.** Keep the adapter's returned order; when its id is non-empty and different, the order's broker order id becomes the new one (an empty or equal id keeps the current one). The existing final upsert and the stored replay response carry it. The `order.replaced` payload gains `broker_order_id` and `previous_broker_order_id`.
3. **`UpsertOrder`**: the `ON CONFLICT` set also updates `qty`, `limit_price`, `stop_price`, `time_in_force`. No caller passes a partial order (verify with `grep -n "UpsertOrder(" services/xstockstrat-trading`; a caller that does is a blocker to raise, not to patch around).
4. **Helpers beside `isTerminalOrderStatus`**: `finishedBrokerStatus(raw string) bool` and `ignorableUnmatchedOrder(bo, registeredAt time.Time) bool`. In this step the predicate has only its status clause: true for raw `replaced` or `pending_replace`. The time clause and the `registeredAt` argument's use land in Step 19. In the unknown-order step an ignorable order is skipped and its candidate cleared. An order edited at the broker's own site still halts through its unknown successor.
5. **`reconcileNotCancelable`**, branch order exactly (D-58.1): re-read error (unchanged) → raw `canceled` (unchanged) → raw `replaced`: when it carries a `ReplacedBy`, read the successor under the one shared `alpacaCallContext` deadline and, only while the order's current broker id is still the one that was read, adopt the successor's id, its non-zero quantity and limit price, and its stop price only for STOP and STOP_LIMIT orders; set `UpdatedAt`, persist with reason `cancel_link`, broadcast; a failed successor read adopts nothing; with or without a successor this branch ends in *release* → `finishedBrokerStatus` (`filled`, `expired`, `rejected`: unchanged, stored "not canceled") → every other status: *release*. The helper is never asked about `replaced` first.
6. **Release** = `ReleasePendingIntent`. Released → restore the intent state captured at `S:1376`, answer `Unavailable` "order %s: the order is still working or was changed at the broker; cancel again". Not released → UNKNOWN and `Unavailable` "cancel on order %s was refused by the broker and its cancel intent could not be released; verify with the broker before retrying". No second broker mutation is sent (R-21). Extract the release-and-restore core of `refuseRateLimitedMutation` as `releaseMutationIntent`; each caller keeps its own message. Update the interface comment at `order_intent_repo.go:52-54` to name this second caller.
7. **Refused edits (D-57b, D-58.2)** on an account that is not IBKR (same test as `alpacaCallContext`), paper and live, placed after the time-in-force check and before the intent id is derived: a PARTIALLY_FILLED order → `FailedPrecondition` "order %s is partly filled and cannot be edited at Alpaca; cancel it and place a new order"; a MARKET or LIMIT order with `StopPrice > 0` → "order %s carries a stop price and cannot be edited at Alpaca; cancel it and place a new order". No intent row, no broker call. STOP, STOP_LIMIT and TRAILING_STOP orders are not refused by the second rule.
8. Resulting order of checks in `ReplaceOrder`: found → ownership → role → live switch → status → halt → block → `trading_state` → broker id → resolve account → time in force → refused edits → intent (D-58).
9. **Stop-order guard (D-59).** `maybeSubmitBracket` returns, right after its existing guard, when the order type is STOP, STOP_LIMIT or TRAILING_STOP **and** the broker order carries neither a stop-leg id nor a take-profit-leg id: no bracket row, no `order.bracket_updated` event. A stop-type entry whose broker order carries leg ids keeps its row; MARKET and LIMIT entries are untouched on both brokers.
10. Fill-state note (§A): FILLED handling is unchanged; the PARTIALLY_FILLED rule above is the only fill-state change, and it applies to Alpaca accounts only — IBKR partly filled edits keep working.
11. Not handled here, on purpose: a replacement Alpaca rejects after the original filled (the account halts loudly — defect report 6, Step 18).
12. No new outbound gRPC call; no config key.

**Verification**:
```bash
grep -n "ReplacedBy\|CreatedAt" services/xstockstrat-trading/internal/broker/broker.go
grep -n "func (.*AlpacaOrder) normalized" services/xstockstrat-trading/internal/broker/alpaca.go
grep -n "limit_price = EXCLUDED.limit_price\|time_in_force = EXCLUDED.time_in_force" services/xstockstrat-trading/internal/repository/trading_repo.go
grep -n "releaseMutationIntent\|ignorableUnmatchedOrder\|finishedBrokerStatus" services/xstockstrat-trading/internal/service/trading.go
grep -n "cancel it and place a new order" services/xstockstrat-trading/internal/service/trading.go | wc -l    # 2
# V-TRADING — (with Step 17)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 17 — test: edit link, cancel link, refused edits, stop-order guard

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading_replace_id_test.go` — create
- `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_cancel_not_cancelable_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_order_state_audit_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_rate_limit_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_bracket_test.go` — modify
- `services/xstockstrat-trading/internal/broker/alpaca_test.go` — modify
- `services/xstockstrat-trading/internal/repository/trading_repo_test.go` — modify
- `services/xstockstrat-trading/internal/repository/trading_repo_edit_dbtest_test.go` — create (`//go:build dbtest`, CI-only)

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, fill detection

**Codebase Evidence**:
- `B/alpaca_test.go:481-534` `TestReplaceOrder_Alpaca` — the PATCH fixture answers with the same id `alpaca-order-123` (`:490`)
- `T/internal/repository/trading_repo_test.go:387-393` `fullUpdateSet` pins the `ON CONFLICT` column list (second regex `:370`)
- `trading_order_state_audit_test.go:280-284` `TestReplaceOrder_…PartiallyFilled_FinalWriteFailureLogged_AC6` on an Alpaca harness (`replaceOKBroker` `:69`, `auditSvc` `:118`) — must move to an IBKR harness (D-57b)
- `trading_cancel_not_cancelable_test.go:42`, `:78`, `:98`, `:121` — existing branches of `reconcileNotCancelable`
- `trading_replace_tif_test.go:21` `replaceTIFHarness`; `trading_rate_limit_test.go:596` `rlReplaceBroker`
- `trading_bracket_test.go:379` `newTestBracketService`, `fakeBracketRepo` `:118`, 21 `maybeSubmitBracket` test calls in the package
- Real-database convention: `//go:build dbtest`, env `TRADING_DB_TEST_URL`, helpers `T/internal/repository/dbtest_helpers_test.go`, siblings `bracket_legs_dbtest_test.go`, `trading_repo_legs_dbtest_test.go`; CI job `trading-db-test` (`.github/workflows/ci.yml:1208`) runs `./internal/repository/...`

**Lands with**: `Step 16`

**TDD**: `red-green required`

**Covers**: `AC-142, AC-143, AC-144, AC-145, AC-146, AC-147, AC-148, AC-157, AC-159, AC-160`

**Instructions**:
1. `alpaca_test.go`: the PATCH fixture returns a **new** id and the old order carries `replaced_by`; assert `normalized()` fills id, status, quantity, limit and stop price, `CreatedAt` and `ReplacedBy` for replace, single read and list; an unparsable `created_at` yields a zero time.
2. `trading_replace_id_test.go`: new id adopted, stored replay response and `order.replaced` payload carry `broker_order_id` "b-2" and `previous_broker_order_id` "b-1", the next fill poll reads "b-2" and a cancel is sent for "b-2" (AC-142); same or empty id keeps the current id on an IBKR order (AC-148, outline); the four refusal rows of AC-146 on paper and live, each asserting `FailedPrecondition`, the exact text, no intent row and no broker call; a STOP order with a stop price is **not** refused.
3. `trading_reconciliation_test.go`: old order listed `replaced` / `pending_replace` with the new one `new` → no halt and no `reconciliation.mismatch_found` over 3 runs (AC-143); an order edited at the broker's site halts through unknown "b-9" after 2 runs (AC-147); a rejected replacement whose original filled halts the account (AC-157).
4. `trading_cancel_not_cancelable_test.go`: first cancel links to "b-2" with quantity 7, answers `Unavailable` containing "cancel again", the order is still NEW and no cancel was sent for "b-2"; the second cancel reaches "b-2" and the order is CANCELED (AC-145); a 422 whose re-read is still working releases the intent, and an identical cancel really retries (AC-159, outline); the not-released path answers the UNKNOWN wording; the existing `canceled` / `filled` / `expired` / `rejected` cases stay green; a `replaced` re-read is never stored as "not canceled".
5. `trading_rate_limit_test.go`: the existing rate-limit refusals keep their messages after the `releaseMutationIntent` extraction.
6. `trading_order_state_audit_test.go`: move the partly-filled replace test to an IBKR entry (broker type IBKR, IBKR-shaped fake) so it keeps testing the final-write-failure log.
7. `trading_bracket_test.go` (AC-160, outline): a filled standalone STOP, STOP_LIMIT and TRAILING_STOP without leg ids opens no bracket row and emits no `order.bracket_updated`; a stop-type entry with leg ids still activates its row; MARKET and LIMIT entries unchanged.
8. `trading_repo_test.go`: extend `fullUpdateSet` with the four columns. `trading_repo_edit_dbtest_test.go` (CI-only): upsert an order, upsert it again with quantity 7, limit 99.50, GTC and a new broker id, reload — the edited values are stored (AC-144). The same scenario is asserted at the service layer with the in-memory repo fake so the container run covers it.
9. Fill states (§A): PARTIALLY_FILLED (refused on Alpaca, allowed on IBKR) and FILLED (AC-157, AC-160) are both exercised. Order types: MARKET, LIMIT, STOP, STOP_LIMIT, TRAILING_STOP each appear in at least one case of this step.
10. C-13: broker order ids used across the new file and `trading_reconciliation_test.go` are scenario literals; if the same order fixture is built in two files, move the builder to `T/internal/testdata/order_rows.go` (existing home) in this step.

**Verification**:
```bash
grep -n "b-2\|previous_broker_order_id" services/xstockstrat-trading/internal/service/trading_replace_id_test.go | head
( cd services/xstockstrat-trading && GOWORK=off go vet -tags dbtest ./internal/repository/... )    # the CI-only file compiles
# V-TRADING — total ≥ 40% (internal/broker is a measured package)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```
CI-only: `trading-db-test` runs `trading_repo_edit_dbtest_test.go`.

---

### Step 18 — docs: defect reports 5, 6 and 7

**Status**: `done`
**Service**: `root`
**Files** (`<date>` = the ISO date of filing):
- `docs/reports/<date>-trading-repeated-edit-answered-from-stored-result-defect.md` — create
- `docs/reports/<date>-trading-repeated-edit-answered-from-stored-result-defect.status` — create
- `docs/reports/<date>-trading-rejected-replacement-loses-original-fill-defect.md` — create
- `docs/reports/<date>-trading-rejected-replacement-loses-original-fill-defect.status` — create
- `docs/reports/<date>-trading-stray-stop-price-opens-bracket-defect.md` — create
- `docs/reports/<date>-trading-stray-stop-price-opens-bracket-defect.status` — create

**Reviewers**: none (docs) — but see instruction 1

**Codebase Evidence**:
- Template and sidecar format: `.claude/skills/sdd-qa/reference/defect-filing.md` § "The output", § "The status sidecar", § "The template" (headings `Observed`, `Expected`, `Reproduction`, `Evidence`, `Root cause hypothesis`, `Confidence` are parsed by `/sdd-triage`)
- Existing reports in `docs/reports/` follow `<ISO-date>-<slug>-defect.md` + `.status`
- Report 5 evidence (D-56): `T/internal/service/order_intent.go:45-53,79-81`, `S:1609-1614`; a fix touches `@AC-3 @feature-349`
- Report 6 evidence (D-57c): `S:1540-1548`; recovery today is to remove and re-register the account
- Report 7 evidence (D-59): `S:4036-4037`, `S:4079-4088`

**Lands with**: —

**TDD**: `N/A (documents)`

**Covers**: —

**Instructions**:
1. **Show the three texts to the owner before filing** (design.md § Open Risks: "texts shown to the owner first"). This is a stop: `/sdd-execute` presents the drafts and waits.
2. Each report uses every template heading. Sidecar: the single line `open`, no `ref:` line.
3. Report 5 — an identical repeat of an earlier edit (or a retry after a rejected one) is answered from the stored result without a broker call; proposed SEV-2. Report 6 — a replacement Alpaca rejects after the original filled: the order is recorded rejected, the filled original is unknown, the account halts; positions stay correct, that trade's P&L is missing; proposed SEV-2. Report 7 — a MARKET or LIMIT order carrying a stray stop price (not auto-sized) still opens a bracket row, and on IBKR the same hook would send opposite-side legs once IBKR fills are recognised; proposed SEV-3, latent.
4. Re-grep each cited `path:line` on the tree at filing time and quote the matched line (the template's `Evidence` block).
5. Each report names follow-up feature 392 where the fix belongs there.

**Verification**:
```bash
ls docs/reports/*-trading-repeated-edit-answered-from-stored-result-defect.{md,status} docs/reports/*-trading-rejected-replacement-loses-original-fill-defect.{md,status} docs/reports/*-trading-stray-stop-price-opens-bracket-defect.{md,status}
head -1 docs/reports/*-trading-rejected-replacement-loses-original-fill-defect.status    # open
grep -c "^## " docs/reports/*-trading-stray-stop-price-opens-bracket-defect.md           # 6
```

---

### Step 19 — service: history filter, registration sync, position tolerance

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, fill detection, position limit enforcement

**Codebase Evidence**:
- `T/internal/repository/account_repo.go:30` `BrokerAccountRecord.CreatedAt`
- Pool build sites: `S:315`, `:329` (boot), `:3112` (register, broker branch), `:3169` (credential update), plus the nil-client entry added in Step 10
- Valid-client branch of `RegisterBrokerAccount`: `S:3107-3117` (`instantiateBrokerLocked` at `:3107`); the offline branch returns earlier (`S:3064-3076`)
- `S:3605` `credentialsKnownInvalid(status int32) bool`
- `S:2923` `syncAccountPositions(ctx, accountID, client, userID) bool` (caller `:2910`, inside `syncPositions` `S:2878`, started by `StartPositionSyncPoller` `S:2834`)
- Position comparison in `reconcileTick`: `S:2624-2689` — `!=` at the diverging-symbol test and `==` at the accept test (D-55); `S:2338` `qtyApproxEqual(a, b float64) bool`, today called only at `:2681`
- `B/ibkr.go:454-489` IBKR `ListOrders` carries no creation time
- Helpers created in Step 16: `ignorableUnmatchedOrder`, `finishedBrokerStatus`

**Lands with**: `Step 20`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-55, D-58):
1. `brokerPoolEntry` gains `registeredAt time.Time` = the account record's `CreatedAt`, set at four build sites: boot, register, credential update (which keeps the original value), and the switched-off live entry of Step 10.
2. **Time clause of `ignorableUnmatchedOrder(bo, registeredAt)`**: besides the status clause of Step 16, true only when `bo.CreatedAt` and `registeredAt` are both non-zero, `bo.CreatedAt` is before `registeredAt`, and the raw status is one of `filled`, `canceled`, `expired`, `replaced`, `rejected`. No clock margin. A missing creation time, an order still working, or one created at or after the registration halts as today. "Finished" is judged on every tick.
3. **Registration sync.** Inside the valid-client branch, after the pool insert, when `req.BrokerType != IBKR && !credentialsKnownInvalid(rec.CredentialStatus)`: run `syncAccountPositions` once in the background on `context.WithoutCancel(ctx)`. It never fails or delays the registration; a failure is logged. No sync after a credential update. OFFLINE accounts never reach this branch.
4. **Position tolerance.** Both comparisons in the position check go through `qtyApproxEqual` (not `==` / `!=`). A projection of 0 against a non-zero broker position still halts.
5. Broker coverage (§A): ALPACA gets the filter and the sync; IBKR is unchanged (its list has no time, and the sync is skipped); OFFLINE is not reconciled. Fill handling and order types are unaffected.
6. The background sync reuses the portfolio client path of `syncAccountPositions`; it carries the registering user's id as the periodic poller does (`S:2923` signature). No new client, no config key.

**Verification**:
```bash
grep -n "registeredAt" services/xstockstrat-trading/internal/service/trading.go | head -12     # field + 4 build sites + the predicate
grep -n "qtyApproxEqual(" services/xstockstrat-trading/internal/service/trading.go | wc -l     # ≥ 3 (definition excluded: 2 call sites + the existing one, or 2 if they coincide — review)
grep -n "WithoutCancel" services/xstockstrat-trading/internal/service/trading.go | head
# V-TRADING — (with Step 20)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 20 — test: history filter, registration sync, tolerance

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading_register_sync_test.go` — create
- `services/xstockstrat-trading/internal/service/trading_reconciliation_test.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, fill detection

**Codebase Evidence**:
- `swapDefaultTransport` `trading_ibkr_auth_test.go:58` — registration tests reach the adapter through the default HTTP transport; there is no production seam for a fake broker at registration (D-56)
- `newTestReconciliationService` `trading_reconciliation_test.go:176`; `fakeReconciliationBroker` `:87-123`
- Durable rules to keep green: `T/acceptance/fix-reconciliation-false-halt.feature` `@AC-1..3` and `@AC-2 @feature-206` (projection 0 still halts) — D-55

**Lands with**: `Step 19`

**TDD**: `red-green required`

**Covers**: `AC-149, AC-150, AC-151, AC-152, AC-153, AC-154, AC-155, AC-156, AC-158`

**Instructions**:
1. `trading_reconciliation_test.go`, outlines with literal times: a finished order created before the registration is ignored for each of `filled`, `canceled`, `expired`, `replaced`, `rejected` (AC-149); an order from before the registration that is not finished halts (AC-150); a finished order created at or after the registration halts — include the equal-time row (AC-151); an order with a zero or unparsable creation time halts (AC-152); IBKR reconciliation is unchanged with the same list (AC-153); an account registered again ignores its own earlier finished orders (AC-156); a taken-over position of 0.123456789 against a projection stored with 8 decimals does not halt, and a projection of 0 still halts (AC-158).
2. `trading_register_sync_test.go`, through `swapDefaultTransport`: positions held at registration are synced once (AC-154); a failing first sync does not fail or delay the registration (AC-155) — assert the RPC returns before the sync finishes by blocking the fake transport; no sync for IBKR, for an account whose credentials are known invalid, or after a credential update.
3. `registeredAt` is set explicitly in every pool fixture that reaches the filter (ledger `fails.md:4231`): a zero value means "halt as today", which silently hides a missing assignment.
4. C-13: creation times are scenario literals, inline.

**Verification**:
```bash
grep -c "func Test" services/xstockstrat-trading/internal/service/trading_register_sync_test.go
# V-TRADING — new logic is in an excluded package (service/): no coverage threshold applies; the package tests are the verification
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 21 — service: trading handler returns `Unavailable` and resume codes to the client (OD-2)

**Status**: `done`
**Blocked on**: open decision OD-2 (§ Step Dependencies) — runs only under option 1
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/handler/trading.go` — modify
- `services/xstockstrat-trading/internal/handler/trading_test.go` — create

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety

**Codebase Evidence**:
- `T/internal/handler/trading.go:231-246` `toGRPCError` — unwraps only `*connect.Error`, cases InvalidArgument, NotFound, FailedPrecondition, PermissionDenied, default `Internal`
- `:250-264` `connectCodeFromErr` — maps a gRPC status to a Connect code for the same four codes, default `CodeInternal`
- `:335-345` `ResumeAccount` — `return nil, toGRPCError(err)` on a service error that is a gRPC status, so it always becomes `Internal`
- Service answers with `codes.Unavailable`: `S:1015`, `:1469`, `:1499`, `:1503`, `:4226`, plus the two messages added in Step 16
- `T/internal/handler/` contains only `trading.go` — no handler test exists
- The handler package is excluded from the coverage measurement (V-TRADING)

**Lands with**: —

**TDD**: `red-green required` — the test file is written first and fails on today's mapping. The test is in this step's own file list (a two-case mapper change; a separate test step would have nothing else to cover).

**Covers**: — (the scenarios are covered at the service layer in Steps 11, 15 and 17; this step makes the same codes visible to clients)

**Instructions**:
1. Add `Unavailable` to both mappers (`toGRPCError` and `connectCodeFromErr`).
2. `ResumeAccount` maps the service error the way the other Connect methods of this file do (through `connectCodeFromErr`), so `FailedPrecondition`, `PermissionDenied` and `NotFound` from resume reach the client.
3. `trading_test.go`: table tests of both mappers for the five codes and the `Internal` default; one test that a resume refusal with `FailedPrecondition` and a cancel answer with `Unavailable` keep their code and message through the handler.
4. Side effect, stated so it is not a surprise (review): every method that already goes through these mappers now also passes `Unavailable` — `ConfirmOrder` (`S:1015`) and the trading-state check (`S:4226`) among them; the agent already expects `Unavailable` there (`services/xstockstrat-agent/app/tools.py:249`). The handler test builds the handler over a small fake of the service interface it needs; if `TradingHandler` holds the concrete `*service.TradingService`, test the two mappers directly and the two pass-through cases through an exported-for-test seam in `export_test.go` — do not add a production interface for the test.
5. Do not change any other mapping. Under OD-2 option 2 this step is deleted and an eighth defect report is filed in Step 24 instead.

**Verification**:
```bash
grep -c "Unavailable" services/xstockstrat-trading/internal/handler/trading.go    # 4 lines (two `case` lines, two returns)
# V-TRADING — the handler package is excluded from coverage: no threshold applies
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 22 — service: bracket watchdog after a restart (stopgap)

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety, position limit enforcement

**Codebase Evidence**:
- `S:3384` `flattenAndHalt(ctx, bracket *repository.OrderBracketRecord)`; the entry order is read from memory only and the "not in memory" branch is at `S:3401-3408` (D-49 evidence); caller `S:3544` in `checkBracketProtection` (`S:3520`)
- `S:3344` `haltAccount(ctx, accountID, ownerUserID, reason string, haltSource int32)` — no return value; callers `:2419`, `:3471`, `:3495`; tests `trading_bracket_test.go:772`, `:799`
- `T/internal/repository/bracket_repo.go:35` / `:174` `UpdateBracketStatus(ctx, id, status int32, stopLegID, takeProfitLegID, failReason)`; SQL `:110-116`; `ListExpiredProtection` `:327`, `WHERE status IN (0,1,2,4) AND protection_deadline < $1` (`:334`) — FAILED is outside the scan
- Bracket status constants `S:3947-3953`; bracket alert `S:4016` (category `bracket`, CRITICAL), `alertKindBracket` `S:4430`
- Watchdog skip for a non-routable account: Step 10

**Lands with**: `Step 23`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-44, D-49, D-53b — only the "entry order not in memory" branch changes):
1. `haltAccount` returns `bool`: whether this call set the halt. The three existing callers ignore the result.
2. In that branch: send **no order**, make no broker call and no portfolio call. Call `haltAccount` with `HALT_SOURCE_BRACKET_PROTECTION`. Then move the bracket row to FAILED through `UpdateBracketStatus`, passing the row's own stop-leg and take-profit-leg ids (so they stay known to reconciliation) and the reason as `fail_reason`. The write error is handled, never discarded (ledger `fails.md:3537`); a failed write is retried on the next tick because the row is still inside the expired scan.
3. Alerts: when this call set the halt, the halt alert of `haltAccount` is the one CRITICAL alert (title per Step 8: `Account halted: <label>`). When the account was already halted — or for a second expired bracket on the same account — send one CRITICAL alert of category `bracket`, title `Bracket protection expired: <label>`, to the owner, **after** the row write succeeded. Never an alert per tick. If that alert cannot be sent, log at ERROR with the account id and entry order id (D-49); it is not retried.
4. Alert body (halt reason and bracket alert), exact text after the label: "bracket protection expired for entry order <id>, which is not in memory (usually after a restart). No order was sent and the position may be unprotected. Check it at the broker. Then ask an admin to resume the account and close or protect the position through xstockstrat. A stop or take-profit still working at the broker can block the closing order or fire after it: cancel it there just before you close the position. In an emergency act at the broker directly, but an order placed there is unknown to xstockstrat and will halt the account again."
5. Telemetry outcome stays `order_not_found`. The in-memory path (entry order present) is not touched: flatten for MARKET-closing, both brokers, PARTIALLY_FILLED and FILLED entries behave as today.
6. A live account with the switch off is skipped by Step 10 and is halted, not flattened, on the first tick after live is turned on.
7. No new outbound client; no config key.

**Verification**:
```bash
grep -n "func (s \*TradingService) haltAccount" services/xstockstrat-trading/internal/service/trading.go    # returns bool
grep -n "No order was sent" services/xstockstrat-trading/internal/service/trading.go
grep -n "_ = s.bracketRepo\|_ = .*UpdateBracketStatus" services/xstockstrat-trading/internal/service/trading.go   # no hit
# V-TRADING — (with Step 23)
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 23 — test: watchdog stopgap

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading_watchdog_restart_test.go` — create
- `services/xstockstrat-trading/internal/service/trading_flatten_rejection_test.go` — modify
- `services/xstockstrat-trading/internal/service/trading_bracket_test.go` — modify

**Reviewers**: `xstockstrat-trading` owner — order execution correctness, broker API safety

**Codebase Evidence**:
- `flattenAndHalt` test calls: `trading_flatten_rejection_test.go:128`, `:278`; `haltAccount` test calls `trading_bracket_test.go:772`, `:799`
- `fakeBracketRepo` `trading_bracket_test.go:118` (extend with a "reject the first N writes" option); `fakeNotifyClient` `:346`
- Durable rules that must keep their meaning (D-44): `@AC-28 @feature-347`, `@AC-2` and `@AC-57 @feature-294` — the in-memory flatten path

**Lands with**: `Step 22`

**TDD**: `red-green required`

**Covers**: `AC-128, AC-129, AC-130, AC-131, AC-132, AC-133`

**Instructions**:
1. After a restart (entry order absent from memory), for a paper and a live account: no call reaches the broker, the account is halted with `HALT_SOURCE_BRACKET_PROTECTION`, exactly one CRITICAL alert "Account halted: <name> (<mode>)" to the owner whose body contains "ord-1", "No order was sent", "may be unprotected", "resume the account" and "cancel it there"; no other account is halted (AC-128).
2. Five more ticks, an admin resume, five more ticks → not halted, still exactly one alert, the bracket row is FAILED with a fail reason naming the order and its stored leg ids unchanged (AC-129).
3. Already halted for a mismatch → exactly one CRITICAL "Bracket protection expired: Alpaca paper (paper)" containing "ord-1"; halt reason and source unchanged (AC-130). Two expired brackets → one alert of category `halt`, one of category `bracket`, each order named by exactly one (AC-131).
4. Bracket table rejects the first five writes, ten sequential ticks → halted from tick 1; exactly one `halt` alert by tick 5; one `halt` and one `bracket` alert by tick 10; no order; row FAILED (AC-132).
5. Live account, switch off → five ticks, not halted, no alert; a new service with the switch on → halted on the first tick, no order sent (AC-133).
6. The existing in-memory flatten tests stay green unchanged except for `haltAccount`'s return value.
7. C-13: inline literals; the alert body is asserted by its fragments, as the scenarios do.

**Verification**:
```bash
grep -c "func Test" services/xstockstrat-trading/internal/service/trading_watchdog_restart_test.go
# V-TRADING — new logic is in an excluded package (service/): no coverage threshold applies
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 24 — docs: defect reports 1, 2 and 3

**Status**: `done`
**Service**: `root`
**Files** (`<date>` = the ISO date of filing):
- `docs/reports/<date>-trading-watchdog-restart-flatten-defect.md` — create
- `docs/reports/<date>-trading-watchdog-restart-flatten-defect.status` — create
- `docs/reports/<date>-trading-ibkr-fill-to-bracket-crash-window-defect.md` — create
- `docs/reports/<date>-trading-ibkr-fill-to-bracket-crash-window-defect.status` — create
- `docs/reports/<date>-trading-cancel-of-filled-ibkr-order-defect.md` — create
- `docs/reports/<date>-trading-cancel-of-filled-ibkr-order-defect.status` — create

**Reviewers**: none (docs) — but see instruction 1

**Codebase Evidence**:
- Template: `.claude/skills/sdd-qa/reference/defect-filing.md` (as Step 18)
- Report 1 evidence (D-44, D-49): `S:3384-3408` (order read from memory only), the whole-position sell further down `flattenAndHalt`, `T/internal/repository/bracket_repo.go:327-335`
- Report 2 evidence (D-44): the IBKR window between a stored fill and its bracket row — `S:4067 createBracket`
- Report 3 evidence (D-53d): `S:1308-1317`, `S:1392-1395`, `S:1398-1445`

**Lands with**: —

**TDD**: `N/A (documents)`

**Covers**: —

**Instructions**:
1. Show the three texts to the owner before filing (as Step 18).
2. Report 1 — the long-term restart flatten: an automatic flatten that first proves the position is unprotected and is limited to what the entry bought; carries the stopgap's known limits (it also halts when the position is already closed; a failed boot load of open orders makes every expired bracket halt; an alert lost to a notify outage is not retried), the leg and repair notes of D-53(d) and "to verify: legs of an unfilled Alpaca bracket entry". SEV-2.
3. Report 2 — IBKR crash window between a stored fill and its bracket row. SEV-3, latent (design.md § Open Risks; D-49 proposed SEV-2 earlier — the design's final list wins; state both in the report).
4. Report 3 — cancelling a filled IBKR order records it as canceled and can cancel its protective legs. SEV-3.
5. Sidecars: `open`, no `ref:` line. Re-grep and quote every cited line at filing time.
6. Under OD-2 option 2, an eighth report (handler status mapping, proposed SEV-3) is filed here too.

**Verification**:
```bash
ls docs/reports/*-trading-watchdog-restart-flatten-defect.{md,status} docs/reports/*-trading-ibkr-fill-to-bracket-crash-window-defect.{md,status} docs/reports/*-trading-cancel-of-filled-ibkr-order-defect.{md,status}
head -1 docs/reports/*-trading-watchdog-restart-flatten-defect.status     # open
```

---
### Step 25 — service: config removes the reconciliation poller's write grant

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/src/grpc/authz.ts` — modify

**Reviewers**: `xstockstrat-config` owner — global/per-user scoping, secret encryption + redaction, WatchConfig stream stability

**Codebase Evidence**:
- `C/src/grpc/authz.ts:74` `HEADER_INTERNAL_CALLER = 'x-internal-caller'`; `:76-84` `interface InternalCallerGrant`; `:86-97` `INTERNAL_CALLER_ALLOWLIST` with its only entry `callerID: 'trading-reconciliation-poller'`, `namespace: 'platform'`, `key: 'trading_state'`, `allowedTargetValues: ['REDUCE_ONLY', 'HALTED']`, `peerSan: 'xstockstrat-trading'`
- `:110-126` `hasInternalCallerAuthority(call, namespace, key, targetValue)` — `.some(...)` over the list, fails closed
- Callers of the authority check: `C/src/grpc/configServiceImpl.ts:762-787` (the `SetConfig` gate, `trading_state` at `:775`)
- The last sender of `x-internal-caller` (`T/internal/config/config.go:122-131`) is deleted in Step 14

**Lands with**: `Step 26`

**TDD**: `red-green required`

**Covers**: —

**Instructions**:
1. Empty `INTERNAL_CALLER_ALLOWLIST` (remove the one grant and its comments). Keep the `InternalCallerGrant` type, `HEADER_INTERNAL_CALLER`, `hasInternalCallerAuthority` and the denial path in `configServiceImpl.ts` unchanged (D-11, R-8): with an empty list every internal-caller write is denied.
2. Do not touch the `platform.trading_state` enum guard (`configServiceImpl.ts:814-821`) or the admin write path: an admin still sets `trading_state` through the UI or the agent.
3. No config key, no proto, no migration. No outbound call changes.
4. If lint reports the now-unused optional members of `InternalCallerGrant`, keep the type as is and do not add a suppression; report it instead (the type is the documented shape of a future grant, R-8).

**Verification**:
```bash
grep -n "trading-reconciliation-poller" services/xstockstrat-config/src/grpc/authz.ts     # no hit
grep -n "hasInternalCallerAuthority" services/xstockstrat-config/src/grpc/*.ts            # definition + the SetConfig gate still present
# V-CONFIG — (with Step 26)
( cd services/xstockstrat-config && pnpm run test:coverage && pnpm run lint )
```

---

### Step 26 — test: config denies every internal-caller write

**Status**: `done`
**Service**: `xstockstrat-config`
**Files**:
- `services/xstockstrat-config/src/__tests__/internalCallerAuthz.test.ts` — modify
- `services/xstockstrat-config/src/__tests__/internalCallerSetConfig.test.ts` — modify
- `services/xstockstrat-config/src/__tests__/setConfigAuthz.test.ts` — modify
- `services/xstockstrat-config/src/__tests__/setConfigSpelling.test.ts` — modify

**Reviewers**: `xstockstrat-config` owner — global/per-user scoping, WatchConfig stream stability

**Codebase Evidence**:
- `internalCallerAuthz.test.ts:27-150` — 12 cases; five assert an authorization (`:28`, `:40`, `:92`, `:145`, and the allowed half of `:76`), seven assert a denial (`:52`, `:64`, `:88`, `:104`, `:116`, `:128`, `:133`)
- `internalCallerSetConfig.test.ts:83`, `:106`, `:116`, `:126`, `:136`, `:146`, `:177`, `:213` — `SetConfig` through the service with the poller identity
- `setConfigAuthz.test.ts:174`, `:282-285`; `setConfigSpelling.test.ts:202-258` — cases that use the grant
- Runner: `C/package.json:11-12` (`tsc && node --test dist/__tests__/*.test.js`)

**Lands with**: `Step 25`

**TDD**: `red-green required` — the rewritten cases are written first and fail while the grant exists

**Covers**: `AC-51` (config half: the grant no longer exists)

**Instructions**:
1. Every case that asserted an authorization for `trading-reconciliation-poller` now asserts a denial with the same inputs (correct SAN, `REDUCE_ONLY` and `HALTED`): the former identity cannot write `platform.trading_state`. Keep the test names' scenario tags; change the wording from "authorizes" to "denies".
2. Keep every fail-closed case (absent metadata, no auth context, no SAN, unlisted caller, prefixed key).
3. `internalCallerSetConfig.test.ts`: the `SetConfig` call with the poller header and a non-admin scope is rejected with the permission error the denial path returns today, and no row is written; an admin write of `trading_state` still succeeds.
4. Do not add a test-only way to inject a grant.
5. C-13: the caller id literal `trading-reconciliation-poller` is used by more than one test file here — check `C/src/__tests__/` for an existing shared constant (`grep -rn "trading-reconciliation-poller" services/xstockstrat-config/src/__tests__`); reuse it if one exists, otherwise leave the literals as they are (existing duplication, not introduced by this step).

**Verification**:
```bash
# V-CONFIG
( cd services/xstockstrat-config && pnpm run test:coverage && pnpm run lint )
grep -rn "authorizes" services/xstockstrat-config/src/__tests__/internalCallerAuthz.test.ts    # no hit
```

---

### Step 27 — service: portfolio reads never span both modes; alert texts; position mode

**Status**: `done`
**Service**: `xstockstrat-portfolio`
**Files**:
- `services/xstockstrat-portfolio/internal/service/portfolio_service.go` — modify
- `services/xstockstrat-portfolio/internal/repository/portfolio_repo.go` — modify
- `services/xstockstrat-portfolio/internal/handler/portfolio_handler.go` — modify

**Reviewers**: `xstockstrat-portfolio` owner — P&L calculation accuracy, position snapshot consistency, concurrent write safety

**Codebase Evidence** (`PS` = `P/internal/service/portfolio_service.go`, `PR` = `P/internal/repository/portfolio_repo.go`, `PH` = `P/internal/handler/portfolio_handler.go`):
- `PS:882-978` `GetPortfolio` (positions `:885`, balances `:890-898`, scope reads `:899-916`, single-account return `:938-941`, aggregate `:943-976`); `Portfolio` built at `PS:927-933`, `:946`, `:1949-1954` (`buildAccountPortfolio` `:1948`)
- `PS:1028-1060` `GetPnL` — `account_id` ignored (`:1030`); `PS:1161-1166` `normalisedMode` (unstamped = paper)
- `PS:2014-2104` `ListPortfolios`; `PS:1298-1314` `GetSnapshot`
- `PS:1394` `evaluateDrawdowns`, format string `:1402-1404`; `PS:1410-1451` `checkRiskLimits`, concentration text `:1440`; `PS:1454-1473` `emitRiskAlert`
- `PS:781-790` `enrichRisk` (stop lookup `:801`, key `stopKey` `PS:87-92`), callers `:925`, `:2046`, `:2100`
- `PR:235` `scanPositionRowWithMode` — the position literal at `:254-270` does not set `TradingMode`; `PR:364-369` `AccountBalance` (no mode field); `PR:421` `GetAccountBalance`; `PR:531` `ListAccountBalancesByUser` (no `trading_mode` column selected); `PR:556` `ListOfflineAccountIdsByUser`; `PR:185` `GetSnapshot`; stored mode columns: `P/migrations/004_account_balances.up.sql:5-8`, `012_offline_account_realized.up.sql:8-11`
- `PH:89-92` `GetPortfolio` wraps every service error as `CodeInternal`; `:125-128`; classifiers `:417`, `:425`, `:435-449`; `toGRPCError` `:451-457`
- `ListPositions` / `GetPosition` keep UNSPECIFIED valid (`@AC-52 @feature-240`)

**Lands with**: `Step 28`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-6, D-22, D-23, D-24):
1. **Fail-closed reads.** `GetPortfolio` and `GetPnL` without a mode compute the set of modes from the rows actually summed, after the account filter: one mode → answer; more than one → `InvalidArgument` "trading_mode is required". Fills go through `normalisedMode`; an empty stored mode on a position, balance or offline row counts as its own mode.
2. With a mode, `GetPortfolio` filters balances and offline accounts by stored mode. An `account_id` whose stored mode contradicts the requested mode → `InvalidArgument`. An account's mode is derived only from the caller's own rows; an account the caller does not own, or one with no rows, still returns empty success (no existence leak).
3. `GetPnL` honours `account_id`.
4. Scope-read failures in `GetPortfolio` (`PS:899-916`) become errors. The `ListPortfolios` path stays non-fatal.
5. `AccountBalance` gains the stored mode; `GetAccountBalance`, `ListAccountBalancesByUser` and the offline-account listing select and return it; `GetSnapshot` returns the row's mode.
6. **`Portfolio.trading_mode`** (field 18) is set at every construction site from the mode of the rows summed; UNSPECIFIED when the server cannot state one.
7. **`Position.TradingMode`** is set in `scanPositionRowWithMode`. At the `enrichRisk` call sites pass the stop store as `nil`, so the dormant stop lookup stays off (it never matches today; turning it on is defect report 4, Step 29). Do not change `stopKey`.
8. **Handler.** New sentinel errors for "mode required" and "mode contradicts account" are mapped to `InvalidArgument` on both handlers (Connect and gRPC adapter) — `GetPortfolio` no longer wraps them as `Internal`.
9. **Alert texts (D-24).** Drawdown: `drawdown limit breach: account <id> (<mode>) at …`. Concentration: `concentration limit breach: <symbol> at …% of <mode> holdings (accounts: <ids holding it>)`; concentration is computed per mode, never across modes. Category, severity and target are unchanged.
10. Concurrency: the mode set is computed from the rows already read in the same call — no extra query between read and sum.
11. No new outbound call, no config key, no migration (the columns exist).

**Verification**:
```bash
grep -n "trading_mode is required" services/xstockstrat-portfolio/internal/service/portfolio_service.go
grep -n "TradingMode" services/xstockstrat-portfolio/internal/repository/portfolio_repo.go | head
grep -n "drawdown limit breach\|concentration limit breach" services/xstockstrat-portfolio/internal/service/portfolio_service.go
# V-PORTFOLIO — (with Step 28)
( cd services/xstockstrat-portfolio && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-portfolio && GOWORK=off golangci-lint run --modules-download-mode=mod )
```

---

### Step 28 — test: portfolio mode isolation and alert texts

**Status**: `done`
**Service**: `xstockstrat-portfolio`
**Files**:
- `services/xstockstrat-portfolio/internal/service/portfolio_mode_scope_test.go` — create
- `services/xstockstrat-portfolio/internal/service/portfolio_position_drain_test.go` — modify
- `services/xstockstrat-portfolio/internal/service/portfolio_quote_deadline_test.go` — modify
- `services/xstockstrat-portfolio/internal/service/offline_account_pnl_test.go` — modify
- `services/xstockstrat-portfolio/internal/service/portfolio_telemetry_test.go` — modify
- `services/xstockstrat-portfolio/internal/repository/portfolio_repo_test.go` — modify
- `services/xstockstrat-portfolio/internal/handler/portfolio_handler_test.go` — modify

**Reviewers**: `xstockstrat-portfolio` owner — P&L calculation accuracy, position snapshot consistency

**Codebase Evidence**:
- Tests use pgxmock through `NewPortfolioRepoWithDB` (`PR:50`)
- Alert-string pins: `portfolio_position_drain_test.go:260`, `:339`; `portfolio_quote_deadline_test.go:459`, `:484`, `:531`, `:584-585`, `:606-607`
- Query mocks that list balance columns: `portfolio_quote_deadline_test.go:119` (`expectAllAccounts`), `offline_account_pnl_test.go:73-85`, `portfolio_telemetry_test.go:194-196`
- Test data home: `P/internal/testdata/` (`ledger.go`, `marks.go`, `offline_pnl.go`)
- Real-database convention: `//go:build dbtest`, env `PORTFOLIO_DB_TEST_URL` (CI-only)

**Lands with**: `Step 27`

**TDD**: `red-green required`

**Covers**: `AC-7, AC-22, AC-42, AC-59, AC-60, AC-98, AC-99, AC-104, AC-105, AC-106, AC-114` (and the superseded `AC-64`)

**Instructions**:
1. `portfolio_mode_scope_test.go`, one test per scenario with literal modes: a read never returns one figure spanning both modes (AC-59); a read for one mode excludes the other mode's balances (AC-60); a read without a mode is answered when only one mode exists (AC-104) and rejected with `InvalidArgument` when both exist — outline over `GetPortfolio` and `GetPnL` (AC-105); another user's account id still returns empty success (AC-106); a mode that contradicts the account is `InvalidArgument` (AC-114); paper and live realized P&L are never summed (AC-22); a paper and a live account holding the same symbol stay two positions with their own modes (AC-7, AC-42).
2. Alert texts: assert the exact drawdown text with account id and mode (AC-98) and the concentration text with mode and the ids of the accounts holding the symbol (AC-99); update the pinned strings listed above.
3. Update the pgxmock column lists for the balance and offline-account queries that now select the stored mode.
4. `portfolio_repo_test.go`: the position scan sets `TradingMode`. `portfolio_handler_test.go`: the two new sentinels map to `InvalidArgument` on both handlers; an unrelated error still maps to `Internal`.
5. One regression test that `enrichRisk` makes no stop lookup (the stop store is nil) while positions carry a mode — D-22.
6. C-13: a mode-tagged balance row used by two test files goes to `P/internal/testdata/` (existing home) in this step; single-consumer literals stay inline.

**Verification**:
```bash
grep -c "func Test" services/xstockstrat-portfolio/internal/service/portfolio_mode_scope_test.go
# V-PORTFOLIO — new logic is in excluded packages (service/, repository/, handler/): no coverage threshold applies; the package tests are the verification
( cd services/xstockstrat-portfolio && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-portfolio && GOWORK=off golangci-lint run --modules-download-mode=mod )
```
CI-only: `portfolio-db-test` (existing `dbtest` files must still compile: `GOWORK=off go vet -tags dbtest ./...`).

---

### Step 29 — docs: defect report 4 (portfolio stop lookup)

**Status**: `done`
**Service**: `root`
**Files** (`<date>` = the ISO date of filing):
- `docs/reports/<date>-portfolio-stop-lookup-never-matches-defect.md` — create
- `docs/reports/<date>-portfolio-stop-lookup-never-matches-defect.status` — create

**Reviewers**: none (docs)

**Codebase Evidence**:
- `PS:87-92` `stopKey`; `PS:781-801` `enrichRisk` and its stop lookup; `PR:254-270` (the position literal never set `TradingMode`, so the key never matched) — D-22
- Template: `.claude/skills/sdd-qa/reference/defect-filing.md`

**Lands with**: —

**TDD**: `N/A (documents)`

**Covers**: —

**Instructions**:
1. Show the text to the owner before filing.
2. Content: the stop lookup in portfolio risk enrichment has never matched because positions carried no mode; this feature sets the mode and deliberately keeps the lookup off (stop store passed as nil). Proposed SEV-3, accepted. Every template heading; sidecar `open`, no `ref:` line; quote the cited lines as they are at filing time.

**Verification**:
```bash
ls docs/reports/*-portfolio-stop-lookup-never-matches-defect.md docs/reports/*-portfolio-stop-lookup-never-matches-defect.status
head -1 docs/reports/*-portfolio-stop-lookup-never-matches-defect.status    # open
```

---

### Step 30 — service: analysis attribution and P&L patterns require a mode

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/app/handlers/servicer.py` — modify
- `services/xstockstrat-analysis/app/repositories/pnl_positions.py` — modify
- `services/xstockstrat-analysis/app/repositories/pnl_pattern_samples.py` — modify

**Reviewers**: `xstockstrat-analysis` owner — strategy scoring determinism, no look-ahead bias

**Codebase Evidence**:
- `A/app/handlers/servicer.py:517-530` `owner_scoped` decorator; `:4627-4628` `QueryPnLPatterns` (repo-None return `:4635-4636`, repo call `:4640-4646`); `:4682-4683` `GetAttribution` (caller `:4687`, None check `:4688-4689`, repo call `:4693-4695`); abort idiom `:814`
- `A/app/repositories/pnl_positions.py:86-88` query signature, `:93` WHERE clause, `:97-103` parameters
- `A/app/repositories/pnl_pattern_samples.py:36-38` signature, `:51-55` the `pnl_positions` subquery
- The stored mode is the enum **name** string taken from the event payload: `A/app/engine/pnl_pattern_consumer.py:352` (`trading_mode = payload.get("trading_mode") or payload.get("mode") or ""`); schema `A/migrations/016_order_snapshots_pnl_patterns.up.sql:42`
- `A/app/engine/entry_backfill.py` exists; the product spec's `app/pipeline/entry_backfill.py` — Not found (the spec's path is wrong; no change to that file is required by the design)

**Lands with**: `Step 31`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-5):
1. In `GetAttribution` and `QueryPnLPatterns`, as the first statement of the handler body (after the auth decorator, before the repo-None early return): anything but `TRADING_MODE_PAPER` or `TRADING_MODE_LIVE` → abort `INVALID_ARGUMENT` using the idiom at `:814`. The message names the field `trading_mode`.
2. Pass the mode's enum name to the repositories. `pnl_positions.py`: add the mode predicate to the WHERE at `:93`. `pnl_pattern_samples.py`: add it inside the `pnl_positions` subquery at `:51-55`, so samples are computed from one mode only.
3. Type-anchor the new bound parameter in SQL (an explicit `::text` cast) — an untyped parameter in a predicate is a known trap (ledger `fails.md:2352`).
4. Reproducibility: the filter is a pure predicate on stored rows; no ordering, time or sampling change.
5. No config key, no migration, no new outbound call. The lock file is untouched (no dependency change).

**Verification**:
```bash
grep -n "trading_mode" services/xstockstrat-analysis/app/repositories/pnl_positions.py services/xstockstrat-analysis/app/repositories/pnl_pattern_samples.py
grep -n "INVALID_ARGUMENT" services/xstockstrat-analysis/app/handlers/servicer.py | sed -n 1,5p
# V-ANALYSIS — (with Step 31)
( cd services/xstockstrat-analysis && uv run --no-sync pytest --cov=app --cov-fail-under=40 && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
```

---

### Step 31 — test: analysis mode filter

**Status**: `done`
**Service**: `xstockstrat-analysis`
**Files**:
- `services/xstockstrat-analysis/tests/test_get_attribution.py` — modify
- `services/xstockstrat-analysis/tests/test_query_pnl_patterns.py` — modify
- `services/xstockstrat-analysis/tests/test_owner_header_guard.py` — modify
- `services/xstockstrat-analysis/tests/test_pnl_mode_filter_real_pg.py` — create (`real_pg` marker, CI-only)

**Reviewers**: `xstockstrat-analysis` owner — strategy scoring determinism

**Codebase Evidence**:
- `tests/test_get_attribution.py:22-31` `_FakePositionsRepo`; requests built without a mode at `:84`, `:288` (the repo-None test), `:315`
- `tests/test_query_pnl_patterns.py:69-78` `_FakeSamplesRepo`; `:95`, `:112-115` (repo-None test), `:132-135`, `:140-151`, `:161`, `:174`, `:192`
- `tests/test_owner_header_guard.py:30`, `:288` — builds both requests for the owner guard
- Shared fixtures: `tests/conftest.py:142-147`, `:155`, `:271`, `:420-424`
- Real-database marker `real_pg` (`A/pyproject.toml:34`); existing files `tests/test_*_real_pg.py`

**Lands with**: `Step 30`

**TDD**: `red-green required`

**Covers**: `AC-56, AC-58, AC-97` (and the superseded `AC-57`)

**Instructions**:
1. Every existing request in the three files gains an explicit `trading_mode`; the two repo-None tests (`test_get_attribution.py:288`, `test_query_pnl_patterns.py:112-115`) must build a valid mode or they now fail on the mode check instead of what they test.
2. New cases: UNSPECIFIED and an out-of-range value are `INVALID_ARGUMENT` on both RPCs, and the rejection happens before the repo is touched (fake repo records no call) and before the repo-None return (AC-58); attribution over paper and live rows returns only the requested mode (AC-56); P&L pattern samples come from one mode only (AC-97). The fakes record the mode they were called with; assert the enum name string.
3. `test_owner_header_guard.py`: the owner guard still answers first for a request with a valid mode.
4. `test_pnl_mode_filter_real_pg.py` (CI-only, ledger `fails.md:2352`): seed paper and live rows, run both repository queries with each mode, assert the rows and that the typed parameter executes on a real server.
5. C-13: reuse the fixtures in `tests/conftest.py`; a new row builder needed by both test files goes there, not inline twice.

**Verification**:
```bash
# V-ANALYSIS
( cd services/xstockstrat-analysis && uv run --no-sync pytest --cov=app --cov-fail-under=40 && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
( cd services/xstockstrat-analysis && uv run --no-sync pytest tests/test_get_attribution.py tests/test_query_pnl_patterns.py tests/test_owner_header_guard.py -q )
```
CI-only: the `real_pg` test.

---

### Step 32 — service: agent tools take a mode; the offline tool refuses broker accounts

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/app/tools.py` — modify
- `services/xstockstrat-agent/app/client.py` — modify
- `services/xstockstrat-agent/app/scopes.py` — modify (docstring only)
- `docs/runbooks/mcp-tools.md` — modify

**Reviewers**: `xstockstrat-agent` owner — MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity; tool-count statements kept in sync across all six inventory surfaces

**Codebase Evidence**:
- `G/app/tools.py:2554-2555` `manage_offline_account` (`create_account` `:2612-2615` → `client.register_offline_account(user_id, display_name)`; `record_order` `:2616-2626`); `:2670` `manage_account` (`register` `:2710-2723`, existing errors `:2711`, `:2716`, client call `:2721`, unknown-operation error `:2745-2748`); `:2760` `list_accounts`
- `G/app/client.py:2468-2487` `register_offline_account`; `:2490-2527` `record_offline_order`; `:2685-2713` `register_broker_account` (request built `:2705-2709`); `:2776-2792` `list_broker_accounts`; `:87-115` `_metadata` (forwards `x-access-scope`, `:106`)
- Docs: `docs/runbooks/mcp-tools.md:1658-1714` (`manage_offline_account`), `:1716-1754` (`manage_account`), `:1756-1768` (`list_accounts`), `:1374-1375`
- `G/app/scopes.py:26-27` docstring: "Feature 147 removed the trading_mode axis (paper/live is derived from environment) and renamed dev→staging." (FR-9 names this line)
- Tool count: `G/tests/test_tools_endpoint.py:16` `_TOOL_COUNT = 45` — no tool is added or removed, so no inventory surface changes
- Durable error texts that must stand: `G/acceptance/agent-broker-account-tools.feature` `@AC-2`, `@AC-3` `@feature-164` (D-15)
- `plugins/strat-lab/` — no mention of these tools; no skill update needed

**Lands with**: `Step 33`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-15, D-35, D-41):
1. `manage_account` and `manage_offline_account` gain `mode: str = ""` (`"paper"` / `"live"`, case-insensitive after trimming). It is required for `register` and `create_account`; the existing broker-type and missing-field errors are checked first so their text stands; then a missing or unknown mode raises a tool error naming the two allowed values. Other operations ignore the parameter.
2. `register_broker_account` and `register_offline_account` in the client take the mode and set `trading_mode` on the request (never the deprecated `is_paper`). Add the parameter last in both signatures.
3. **`record_order` refuses broker accounts (D-35).** Before calling `PlaceOrder`, look the account up in the caller's broker-account list; raise a tool error unless its type is OFFLINE. Fail closed: a lookup error or an absent id is also a tool error, and no order is sent.
4. `list_accounts` keeps reporting `is_paper` and now `broker_unreachable` (Step 3); update the three docstrings: the mode parameter, the blocked state, and that a live action needs a session with the trading scope (a server `PermissionDenied` is passed through as a clear tool error — check that the existing error mapping keeps the server's message; add nothing if it does).
5. `docs/runbooks/mcp-tools.md`: update the three tool sections and `:1374-1375` in the same commit (reviewer focus: parity). Tool names, count and all other parameters are unchanged.
6. Header propagation: no new outbound call; the lookup uses `list_broker_accounts`, which already forwards `x-user-id`, `x-access-scope` and `x-trace-id` through `_metadata`.
7. `scopes.py:26-27`: correct the docstring — the config *environment* scope is still a deployment property; paper/live is a property of the broker account. No code change in that file.
8. No dependency change → `uv.lock` untouched.

**Verification**:
```bash
grep -n "mode: str = \"\"" services/xstockstrat-agent/app/tools.py | wc -l        # 2
grep -n "trading_mode" services/xstockstrat-agent/app/client.py | head
grep -n "x-user-id\|x-access-scope\|x-trace-id" services/xstockstrat-agent/app/client.py | head -5
grep -n "mode" docs/runbooks/mcp-tools.md | sed -n 1,10p
# V-AGENT — (with Step 33)
( cd services/xstockstrat-agent && uv run --no-sync pytest --cov=app --cov-fail-under=40 && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
```

---

### Step 33 — test: agent tools

**Status**: `done`
**Service**: `xstockstrat-agent`
**Files**:
- `services/xstockstrat-agent/tests/test_account_tools.py` — modify
- `services/xstockstrat-agent/tests/test_offline_client.py` — modify
- `services/xstockstrat-agent/tests/test_broker_account_client.py` — modify
- `services/xstockstrat-agent/tests/test_position_tools.py` — modify
- `services/xstockstrat-agent/tests/test_tool_errors.py` — modify

**Reviewers**: `xstockstrat-agent` owner — MCP tool contract stability

**Codebase Evidence**:
- `tests/test_account_tools.py:64` `assert_awaited_once_with("u-2", "My Alpaca", "alpaca", '{"api_key":"AK"}')` (positional — breaks when the client gains a parameter); `:177`, `:265`, `:282`
- `tests/test_offline_client.py:73`, `:97`, `:123`, `:466-480`
- `tests/test_broker_account_client.py:105` (request assertion for register)
- `tests/test_position_tools.py:148`, `:197-208` (`record_order` paths); `tests/test_tool_errors.py:411`
- `tests/test_tools_endpoint.py:16`, `:61`, `:160-176` — tool count 45, unchanged

**Lands with**: `Step 32`

**TDD**: `red-green required`

**Covers**: `AC-13, AC-23, AC-33, AC-88, AC-110, AC-118, AC-141`

**Instructions**:
1. Register with `mode="live"` and `mode="paper"` → the request carries `TRADING_MODE_LIVE` / `TRADING_MODE_PAPER` and never sets `is_paper` (AC-13); no mode → tool error, no client call; the existing broker-type and missing-field errors still win when both are wrong (AC-23); offline `create_account` with a mode (AC-33).
2. `list_accounts` output includes `broker_unreachable` true for a blocked account and false otherwise (AC-88, tool half).
3. `record_order` with a broker account id → tool error and `PlaceOrder` is never called (AC-110); outline: the lookup raises, the id is absent from the list, the list is empty → tool error, no order (AC-141).
4. A server `PermissionDenied` "trading scope required for a live account" surfaces as a tool error containing that text (AC-118).
5. Update the positional assertions listed above for the new parameter.
6. C-13: account dictionaries used by more than one test file come from `tests/conftest.py` (check for an existing account fixture first: `grep -n "broker_type\|def .*account" services/xstockstrat-agent/tests/conftest.py`); single-consumer literals stay inline.

**Verification**:
```bash
# V-AGENT
( cd services/xstockstrat-agent && uv run --no-sync pytest --cov=app --cov-fail-under=40 && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
( cd services/xstockstrat-agent && uv run --no-sync pytest tests/test_tools_endpoint.py -q )     # tool count still 45
```

---

### Step 34 — service: UI `/trader` — per-account mode, live confirm, blocked state

**Status**: `done`
**Service**: `xstockstrat-ui` (consumer surface: **UI `/trader`**, C-14)
**Files**:
- `services/xstockstrat-ui/src/context/AccountContext.tsx` — modify
- `services/xstockstrat-ui/src/app/api/auth/me/route.ts` — modify
- `services/xstockstrat-ui/src/lib/auth.ts` — modify (export the trading-scope test used by `me`)
- `services/xstockstrat-ui/src/lib/tradingMode.ts` — modify
- `services/xstockstrat-ui/src/lib/portfolioTotals.ts` — modify
- `services/xstockstrat-ui/src/hooks/usePortfolio.ts` — modify
- `services/xstockstrat-ui/src/hooks/useOrders.ts` — modify
- `services/xstockstrat-ui/src/hooks/useAccountPortfolios.ts` — modify
- `services/xstockstrat-ui/src/hooks/usePositionLineage.ts` — modify (type import only)
- `services/xstockstrat-ui/src/lib/positionLineage.ts` — modify (type import only)
- `services/xstockstrat-ui/src/components/shared/TradingModeBadge.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/AppShell.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/AccountSelector.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/accountShared.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/AccountsModule.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/AccountManagementPanel.tsx` — delete (no importer; it reads `environmentMode`)
- `services/xstockstrat-ui/src/components/trader/OrderForm.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/EditOrderDialog.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/OrdersTable.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/PortfolioPanel.tsx` — modify
- `services/xstockstrat-ui/src/components/trader/LiveConfirmDialog.tsx` — create
- `services/xstockstrat-ui/src/app/trader/page.tsx` — modify
- `services/xstockstrat-ui/src/app/trader/orders/page.tsx` — modify
- `services/xstockstrat-ui/src/app/trader/orders/[id]/page.tsx` — modify
- `services/xstockstrat-ui/src/app/trader/positions/page.tsx` — modify
- `services/xstockstrat-ui/src/app/trader/positions/[symbol]/page.tsx` — modify
- `services/xstockstrat-ui/src/app/trader/portfolio/page.tsx` — modify

**Reviewers**: `xstockstrat-ui` owner — trading UI correctness, Connect-RPC call safety, environment scope correctness, no secret values rendered in UI

**Codebase Evidence**:
- `UI/src/context/AccountContext.tsx:11` (`EnvironmentMode` type), `:13-28` (context value incl. `environmentMode` `:27`), `:37-49` `fetchAccounts` (first-active auto-selection `:41-45`; errors swallowed `:46-48`; no loading/failed flag), `:51-54` `applyAccountUpdate`, `:56-63` `fetchEnvironment` (`getTradingEnvironment` → `'live'`/`'paper'`), `:65-68` one effect on mount, no polling; old-rule comments `:10`, `:23-26`
- `environmentMode` consumers: `app/trader/page.tsx:12,15,19,32,36`; `orders/page.tsx:15-16,21-26,48,59`; `positions/page.tsx:48-50,64,115,514` (totals `:85-110`, "last reconciled" `:370-378`, halt badges `:379-393`); `positions/[symbol]/page.tsx:127-132,462-467,615`; `portfolio/page.tsx:26-27,29,32,40-43,167-193,195-257`; `components/trader/AppShell.tsx:13,21-22`; `AccountsModule.tsx:20-21,55-62,106,174`; `AccountManagementPanel.tsx:9-19` (dead: no importer); `components/insights/PerformanceDashboard.tsx:56,120-128` (**Step 36**)
- `AccountProvider` mounts: `app/trader/providers.tsx:14`, `PerformanceDashboard.tsx:295-297`
- `components/trader/accountShared.tsx`: `credentialSchema` `:80-119`, `EditCredentialsForm` `:187-258`, `AccountRow` `:264-392` (`isAdmin` `:276`, menu `:336-378`), `addAccountSchema` `:400-407`, `AddAccountForm` `:409-530` (comment `:452`, register call `:453`, Offline option `:499`)
- `AccountSelector.tsx:16-26,41-53,59,63-77` (comment `:50-52`); `components/shared/TradingModeBadge.tsx:5,12,18` (comment `:7-11`); `lib/tradingMode.ts:1,5`
- `OrderForm.tsx:62-72,81-89,111`; submit `:114-169` (`tradingMode` `:140`, `accountId` `:141`, `clientOrderId` `:142`, id rotation `:159`); `:125-128`, `:192-205`, `:248-255`, `:292-305`; mounted on three pages
- `EditOrderDialog.tsx:17-21,27-41,47-73,76`; `OrdersTable.tsx:50,149-161,199-205`; `orders/[id]/page.tsx:54,124-153,174,181,219`
- `PortfolioPanel.tsx:77,87-156,169-172,176-207`; `lib/portfolioTotals.ts:3-15,18,20,35-69`; `hooks/usePortfolio.ts:8,20,38,60`; `hooks/useOrders.ts:27,45,53` (sends `accountId` only from `filters`); `hooks/useAccountPortfolios.ts:10-21` (30 s refetch)
- `lib/auth.ts:104,106-117` (`rolesToAccessScope`, local `TRADING = 0x08` at `:109`), `:120-122`; `app/api/auth/me/route.ts:9,11-14` (returns no `canTrade`); `lib/bffShared.ts:50-61`
- Dialog precedent: `components/ui/alert-dialog.tsx`; `app/insights/backfills/page.tsx:406-429`. Badge variants `components/ui/badge.tsx:23-25`. Query client defaults `lib/queryClient.ts:13-25`
- Patterns: `docs/patterns/nextjs-frontends.md`, `docs/patterns/ui-ux-governance.md` (tokens, shadcn variants, state primitives)

**Lands with**: `Step 35`

**TDD**: `red-green required` — the unit tests and Playwright specs of Step 35 are written first

**Covers**: —

**Instructions** (D-16, D-21, D-26, D-30, D-38, D-41, D-43):
1. **`AccountContext`.** The accounts list is loaded through a query that refetches every 30 s (the cadence of `useAccountPortfolios`); `applyAccountUpdate` writes the query cache; the first-active auto-selection runs only on the first loaded list and a poll never replaces an existing selection (ledger `fails.md:2499`); "failed" means no list was ever loaded. The context exposes: the selected account's mode (from the account, never the deployment), the list status (`loading` / `failed` / `ready`), `liveTradingEnabled` (`true` / `false` / unknown while `GetTradingEnvironment` is loading or failed), `canTrade` (from `/api/auth/me`), and one derived `liveBlockedReason`: "Live trading is not enabled on this deployment" when the switch is off or unknown, else "Your role cannot trade live accounts" when `canTrade` is false, else none.
2. **`environmentMode` stays in the context value in this step**, marked as read only by `PerformanceDashboard`; every `/trader` consumer listed above stops reading it. It is removed in Step 36 with its last reader (D-27). This keeps the tree compiling and the insights specs green between the two steps.
3. `/api/auth/me` gains `canTrade` (the trading bit of the session's roles; reuse the constant in `lib/auth.ts` — export it, do not duplicate the literal, DRY guard rail).
4. **Mode-taking hooks** (`usePortfolio`, `useOrders`) run only when a mode is known; `useOrders` keeps sending `accountId` from `filters`.
5. **Badges.** Remove the deployment badge from `AppShell`. `TradingModeBadge` takes the account's (or order's) mode and appears on the selector, each account row and the ticket. Account rows and the selector show a "Broker unreachable" badge when `brokerUnreachable` is true (counted by `hasAccountIssue`); no Resume action for it (Resume stays tied to `halted`). The Exposure page (`positions/page.tsx`) hides the healthy "last reconciled" line for a blocked account. Colours come from tokens and existing badge variants only.
6. **Registration forms.** `AddAccountForm` (broker and offline) has a Paper/Live choice with nothing preselected and sends `tradingMode`; submit is disabled until one is chosen. Live is visible but disabled, with `liveBlockedReason` as the visible reason, when that reason exists.
7. **Live rows with a block reason:** replace, cancel-confirm for offline orders, snapshot, "Edit keys" and Resume are disabled on live rows while the switch is off or unknown; Remove stays; Cancel and Remove ignore the role. Views keep showing stored data.
8. **`LiveConfirmDialog`** (one shared component on `alert-dialog`). `OrderForm`: when the selected account is live and not OFFLINE, freeze the built request and open "Place live order?" (Live badge, account name, side, quantity or "auto-sized quantity" for a blank-quantity signal ticket, symbol, type, price). Confirm sends exactly the frozen request once, with `tradingMode` LIVE and the same `clientOrderId`; a retry after a failure keeps that id; Cancel sends nothing. Confirm is disabled while a submit is pending. Paper orders and offline records send at once. Submit is disabled unless the selected account is resolved in the list **and active**.
9. **`EditOrderDialog`.** Shows the account name (the id when the account is not listed) and the mode badge from the order. Saving a change to an order that is neither offline nor paper opens the shared dialog titled "Change live order?" with current → new for each sent field, and sends the frozen request once. On a live order "Save changes" is disabled with `liveBlockedReason`. The sheet resets every field when the order **id** changes and not when the same order's object is refreshed.
10. **Cross-account views** (`app/trader/page.tsx`, `portfolio/page.tsx`, `PortfolioPanel`): group portfolios by `Portfolio.tradingMode` into Paper, Live and "Mode unknown", call `sumPortfolioTotals` once per group (the offline exclusion stays), never one total across groups. With no account selected, no page totals both modes.
11. A server refusal (`FailedPrecondition`, `PermissionDenied`, `InvalidArgument`) is shown with the server's message through the existing mutation-error primitive; the order refusal stays authoritative when the badge lags by up to 30 s.
12a. **The mode type (review item 2).** `EnvironmentMode` (`'paper' | 'live'`, `AccountContext.tsx:11`) is imported by `useOrders.ts:3`, `usePortfolio.ts:3`, `usePositionLineage.ts:5`, `lib/positionLineage.ts:3`, `lib/tradingMode.ts:1`, `TradingModeBadge.tsx:5` and the three `/trader` pages. Declare `export type AccountMode = 'paper' | 'live'` in `lib/tradingMode.ts` and repoint every one of those imports to it in this step. `AccountContext` keeps `EnvironmentMode` only for its own `environmentMode` value until Step 36 removes both.
12. Delete `AccountManagementPanel.tsx` (it has no importer and would not compile once `environmentMode` goes; confirm with `grep -rn AccountManagementPanel services/xstockstrat-ui/src`).
13. Remove the old-rule comments at `AccountContext.tsx:10` and `:23-26` (the type and field themselves go in Step 36), `TradingModeBadge.tsx:7-11`, `AccountSelector.tsx:50-52`, `accountShared.tsx:452`, `trader/page.tsx:17-18`, `positions/page.tsx:49`, `orders/page.tsx:13`.
14. Browser clients keep calling through `/trader/api`; no new BFF route besides the `me` field; no direct DB access; no secret rendered (the credentials form is unchanged apart from being disabled).

**Verification**:
```bash
grep -rni "environmentMode" services/xstockstrat-ui/src --include='*.ts' --include='*.tsx' | grep -v "context/AccountContext.tsx\|components/insights/PerformanceDashboard.tsx"   # no hit (case-insensitive: catches the EnvironmentMode type too)
grep -rn "AccountManagementPanel" services/xstockstrat-ui/src | wc -l      # 0
grep -n "canTrade" services/xstockstrat-ui/src/app/api/auth/me/route.ts
# V-UI — lint, typecheck, test:coverage (40% over src/lib/**) (with Step 35's unit tests)
( cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage )
```

---

### Step 35 — test: UI `/trader` unit tests and Playwright specs

**Status**: `done`
**Service**: `xstockstrat-ui` (consumer surface: **UI `/trader`**)
**Files**:
- `services/xstockstrat-ui/src/lib/portfolioTotals.test.ts` — modify
- `services/xstockstrat-ui/src/lib/tradingMode.test.ts` — modify
- `services/xstockstrat-ui/e2e/helpers/auth.ts` — modify
- `services/xstockstrat-ui/e2e/mock-backend.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/accounts.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/portfolios.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/orders.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/INVENTORY.md` — modify
- `services/xstockstrat-ui/e2e/trader/account-mode.spec.ts` — create
- `services/xstockstrat-ui/e2e/trader/live-order-confirm.spec.ts` — create
- `services/xstockstrat-ui/e2e/trader/order-form.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/account-selector.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/account-resume.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/offline-accounts.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/orders.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/portfolio.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/positions-reconciliation.spec.ts` — modify
- `services/xstockstrat-ui/e2e/theme/theme-bundle.spec.ts-snapshots/shell.aria.yml` — modify (the deployment badge leaves the shell, `:33-34`)

**Reviewers**: `xstockstrat-ui` owner — trading UI correctness, Connect-RPC call safety

**Codebase Evidence**:
- `e2e/helpers/auth.ts:29` `signTestJwt(roles = [], user)`, `:69` `addCookieWithRoles`, `:100` `addAuthCookie` (no roles), `:105` `addAdminCookie` — default sessions carry no role, so `canTrade` is false for every existing spec
- `e2e/mock-backend.ts:429-461` (accounts and environment handlers), `:497-502`, `:509-511`, `:535-538`, `:574-597` (order placement), `:1496-1502`, `:1541-1551`
- `e2e/fixtures/accounts.ts:15,24,37,48,61,76,89` — seven accounts, all `isPaper: true`; no live fixture; `portfolios.ts:13-99`; `orders.ts:17-101`; `INVENTORY.md` rows 18, 19, 28, 73, 74
- Specs asserting today's behaviour: `e2e/trader/order-form.spec.ts:149,200,209-234,287`; `account-selector.spec.ts:26-297`; `offline-accounts.spec.ts:102,248,287,311`; `orders.spec.ts:130,180,321-325`; `portfolio.spec.ts:16,33`; `positions-reconciliation.spec.ts`; `e2e/alert-bell.spec.ts:88-94`
- e2e entry point: `python3 scripts/run-e2e.py [--grep …]` (Docker); `UI/package.json` has no `test` script, `test:e2e` = `playwright test`

**Lands with**: `Step 34`

**TDD**: `red-green required`

**Covers**: `AC-11, AC-12, AC-22, AC-29, AC-35, AC-61, AC-62, AC-63, AC-85, AC-86, AC-87, AC-89, AC-90, AC-91, AC-92, AC-93, AC-94, AC-111, AC-119, AC-123, AC-124, AC-125, AC-126, AC-127, AC-137, AC-139`

**Instructions**:
1. **Fixtures (C-12).** Add to `fixtures/accounts.ts`: a live Alpaca account, a live offline account, a blocked paper account, an inactive account. Add mode-tagged portfolios (paper, live, unknown) to `fixtures/portfolios.ts` and a live order to `fixtures/orders.ts`. Register every new fixture in `INVENTORY.md`. No inline account, portfolio or order literal in a spec.
2. `e2e/helpers/auth.ts`: add a trader-session helper (roles that set the trading bit); the mock backend's environment handler takes `liveTradingEnabled` per test (on, off, failing).
3. Unit (`vitest`): `sumPortfolioTotals` per group — paper, live and unknown never merge, the offline exclusion holds (AC-35, AC-111, AC-22); mode helper maps account and order modes.
4. `account-mode.spec.ts`: the form offers Paper/Live with nothing preselected and sends the chosen mode (AC-11); each row and the selector show the account's own mode (AC-12, AC-62); a live account's rows are listed (AC-61); with no account selected no page totals both modes (AC-63); switch off → Live option disabled with the deployment reason, live rows read-only, Remove enabled (AC-93); environment call failing → treated as off (AC-94); a user without the trading role → Live controls disabled with the role reason, outline over the Live option, the ticket, the edit sheet and "Edit keys" (AC-119); blocked account → badge, no Resume (AC-85), the Exposure page does not show the healthy line (AC-86), and the badge appears after a poll without a reload — advance the 30 s refetch with Playwright's clock (AC-87).
5. `live-order-confirm.spec.ts`: a live broker order is sent exactly once after Confirm, with `tradingMode` LIVE — outline over the three mounts of the form; count requests in the mock backend (AC-89); Cancel sends nothing (AC-90); paper orders and offline records send at once without a dialog (AC-91); submit disabled while the selected account is not resolved (AC-92) and for a removed/inactive account (AC-139); the ticket shows the mode of the account traded (AC-29); a failed live order retried keeps its `clientOrderId` (AC-137); the edit sheet names account and mode (AC-123); a live edit is sent once after Confirm with current → new shown (AC-124); paper and offline edits need no dialog (AC-125); values typed for one order never reach another when the sheet is reopened on a different order (AC-126); a live order cannot be edited while the switch is off (AC-127).
6. Scope every dialog assertion to the dialog (`getByRole('alertdialog')`), not the page: the same words appear on the ticket (ledger `fails.md:2307`).
7. Grep **every** e2e spec — not only `e2e/trader/` — for the removed deployment badge and for sessions that now need the trader role (ledger `fails.md:2322`): `grep -rn "Paper Trading\|Live Trading\|trading-mode" services/xstockstrat-ui/e2e`. Update each hit, including `shell.aria.yml` and `e2e/alert-bell.spec.ts` if it matches. Insights specs are Step 37 and must stay green here (the context still carries `environmentMode`).
8. Every modified spec keeps its existing scenario tags.

**Verification**:
```bash
# V-UI — lint, typecheck, test:coverage (40% over src/lib/**)
( cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage )
python3 scripts/run-e2e.py --grep "account-mode|live-order-confirm|order-form|account-selector|account-resume|offline-accounts|orders|portfolio|positions-reconciliation|theme-bundle"
python3 scripts/run-e2e.py          # the full suite once before the commit: the context change reaches every trader page
```
CI-only: the production e2e build.

---

### Step 36 — service: UI `/insights` — one Paper/Live control; `environmentMode` removed

**Status**: `done`
**Service**: `xstockstrat-ui` (consumer surface: **UI `/insights`**, C-14)
**Files**:
- `services/xstockstrat-ui/src/context/AccountContext.tsx` — modify (remove `environmentMode` and the old-rule type)
- `services/xstockstrat-ui/src/components/insights/PerformanceDashboard.tsx` — modify
- `services/xstockstrat-ui/src/components/insights/TradingModeToggle.tsx` — create
- `services/xstockstrat-ui/src/components/insights/AccountPortfolioSelector.tsx` — modify
- `services/xstockstrat-ui/src/lib/performanceMetrics.ts` — modify
- `services/xstockstrat-ui/src/hooks/useSignalAttribution.ts` — modify
- `services/xstockstrat-ui/src/hooks/usePnLPatterns.ts` — modify
- `services/xstockstrat-ui/src/app/insights/attribution/page.tsx` — modify
- `services/xstockstrat-ui/src/app/insights/pnl-patterns/page.tsx` — modify
- `services/xstockstrat-ui/src/app/insights/page.tsx` — modify (only if the home totals are summed there and not in the selector — see evidence)

**Reviewers**: `xstockstrat-ui` owner — analytics display accuracy, Connect-RPC call safety, environment scope correctness

**Codebase Evidence**:
- `components/insights/PerformanceDashboard.tsx:32`; `:56` reads `environmentMode`; `:60-70` loads closed positions with `pageSize` 500 and ignores `nextPageToken`; `:72-108`; `:120-128` (mode label from the environment); `:135-170`; `:174-279`; `:293-298` (own `AccountProvider`); route `app/insights/performance/page.tsx:12-14`
- `lib/performanceMetrics.ts:56-77` — does not read the payload's `trading_mode`; test `lib/performanceMetrics.test.ts:47-62`
- Producer payload: `P/internal/service/portfolio_service.go:531,590-594` writes `"TRADING_MODE_PAPER"` / `"TRADING_MODE_LIVE"`; contract `P/docs/position-closed-contract.md:4-5`
- Ledger paging: `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:14-15,223,233` (default 100, max 1000, ascending sequence); read-all-pages precedent `hooks/useOpportunities.ts:73-86` (no shared helper exists)
- `app/insights/attribution/page.tsx:30-37,45,50-54,84-92,105-148`; `hooks/useSignalAttribution.ts:13-26`; `app/insights/pnl-patterns/page.tsx:61-63,79-85`; `hooks/usePnLPatterns.ts:10-15`
- `components/insights/AccountPortfolioSelector.tsx:26,30,33-41,70,131-164`, rendered at `app/insights/page.tsx:65-75,89`
- Toggle precedent: `components/ui/toggle-group.tsx:86`, used at `app/insights/screener/page.tsx:18,429-440`
- Providers: `app/insights/layout.tsx:10`, `app/insights/providers.tsx:2`, `components/shared/QueryProviders.tsx:15`; browser clients — analysis and ledger through `/insights/api`, trading and portfolio through `/trader/api` (`lib/browserClients/{tradingClient,portfolioClient}.ts:5`)

**Lands with**: `Step 37`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-16, D-26, D-27, D-38):
1. **`TradingModeToggle`**: one shared Paper/Live control on `toggle-group`, used by the performance dashboard, attribution and P&L patterns. Default: Live when any *active* account is live, else Paper. While the accounts list is loading or failed nothing is preselected and no query runs; the control still works by hand.
2. Mount `AccountProvider` on the attribution and P&L-patterns pages as well (it is mounted only by the dashboard today).
3. **Performance dashboard**: the mode comes from the control, not the deployment. Closed positions are filtered on the payload's `trading_mode` (the enum name string) in `performanceMetrics.ts`, and every page is read through the ledger's page token (follow the loop shape of `useOpportunities.ts:73-86`; do not add a shared helper for one more caller). One mode at a time; the label names the selected mode.
4. **Attribution and P&L patterns**: both hooks send `tradingMode` (required by the server since Step 30) and are disabled until a mode is selected.
5. **Insights home** (`AccountPortfolioSelector`): totals are grouped by `Portfolio.tradingMode` with the helper of Step 34; paper and live are never summed.
6. **Remove `environmentMode`** from `AccountContext` (value, type and the `GetTradingEnvironment` → mode mapping); `liveTradingEnabled` stays. After this step no file reads it.
7. Tokens and existing variants only; loading, empty and error states use the shared primitives (`docs/patterns/ui-ux-governance.md`).

**Verification**:
```bash
grep -rni "environmentMode" services/xstockstrat-ui/src | wc -l           # 0 (case-insensitive: value and type)
grep -rn "TradingModeToggle" services/xstockstrat-ui/src --include='*.tsx' | wc -l    # definition + 3 uses
grep -n "tradingMode" services/xstockstrat-ui/src/hooks/useSignalAttribution.ts services/xstockstrat-ui/src/hooks/usePnLPatterns.ts
# V-UI — lint, typecheck, test:coverage (40% over src/lib/**) (with Step 37)
( cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage )
```

---

### Step 37 — test: UI `/insights` unit tests and Playwright specs

**Status**: `done`
**Service**: `xstockstrat-ui` (consumer surface: **UI `/insights`**)
**Files**:
- `services/xstockstrat-ui/src/lib/performanceMetrics.test.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/ledgerEvents.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/attribution.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/pnlPatterns.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/INVENTORY.md` — modify
- `services/xstockstrat-ui/e2e/mock-backend.ts` — modify
- `services/xstockstrat-ui/e2e/insights/performance.spec.ts` — modify
- `services/xstockstrat-ui/e2e/insights/attribution.spec.ts` — modify
- `services/xstockstrat-ui/e2e/insights/pnl-patterns.spec.ts` — modify
- `services/xstockstrat-ui/e2e/insights/account-portfolio.spec.ts` — modify

**Reviewers**: `xstockstrat-ui` owner — analytics display accuracy

**Codebase Evidence**:
- `e2e/insights/performance.spec.ts:23-27,41,51,57,60-66,72,85,97,114` (asserts the "Paper Trading" label from the environment); `attribution.spec.ts:11,35,51`; `pnl-patterns.spec.ts:10`; `account-portfolio.spec.ts:5-47`
- Fixtures: `e2e/fixtures/ledgerEvents.ts:94-200` (closed-position events), `attribution.ts:9`, `pnlPatterns.ts:9`
- `lib/performanceMetrics.test.ts:47-62`

**Lands with**: `Step 36`

**TDD**: `red-green required`

**Covers**: `AC-46, AC-47, AC-56, AC-95, AC-96, AC-97` (and the superseded `AC-32`)

**Instructions**:
1. Fixtures (C-12): closed-position events tagged `TRADING_MODE_LIVE` and `TRADING_MODE_PAPER`, enough of them to span two ledger pages; mode-keyed attribution and P&L-pattern responses in the mock backend (it answers by the request's `tradingMode` and rejects a request without one, as the server does). Register them in `INVENTORY.md`.
2. Unit: `performanceMetrics` counts only events of the selected mode and ignores events without a mode for either selection.
3. `performance.spec.ts`: opens on Paper for a user with no live account (AC-47) and on Live when an active live account exists; shows one mode at a time and switches with the control; events from the second page are included (AC-96).
4. Outline over the three pages: while the accounts list is loading, and when it failed, nothing is preselected and no analysis or ledger request is sent; choosing a mode by hand loads the data (AC-95).
5. `attribution.spec.ts` and `pnl-patterns.spec.ts`: the request carries the selected mode and the page shows only that mode's rows (AC-56, AC-97 — screen half).
6. `account-portfolio.spec.ts`: the home totals show Paper and Live separately (AC-46).
7. Keep existing scenario tags on modified tests.

**Verification**:
```bash
# V-UI — lint, typecheck, test:coverage (40% over src/lib/**)
( cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage )
python3 scripts/run-e2e.py --grep "performance|attribution|pnl-patterns|account-portfolio"
python3 scripts/run-e2e.py          # full suite once: `environmentMode` is gone from the shared context
```
CI-only: the production e2e build.

---
### Step 38 — service: release builder writes the switch; deploy guard helper

**Status**: `done`
**Blocked on**: Precondition P (§ Preconditions)
**Service**: `root` (`scripts/`)
**Files**:
- `scripts/homelab-release-env.py` — modify (created by Precondition P; Not found on the tree at spec time)
- `scripts/check-live-trading-gate.py` — create

**Reviewers**: Platform Lead — cross-service architecture, deploy pipeline; `xstockstrat-trading` owner — the paper-only dev invariant this feature replaces

**Codebase Evidence**:
- Today's builder (the behaviour the port keeps): `scripts/homelab-release-env.sh:13` usage, `:15-18` target table (`staging` → `APPLICATION_ENV=staging`, mode paper; `production` → live), `:39` the owned-key filter that strips pipeline-owned keys from `APP_ENV`, `:41` write-then-replace, `:43` writes `APPLICATION_ENV` and `TRADING_MODE`
- `scripts/homelab-release-env.py` — Not found (Precondition P creates it with the same arguments, env inputs, stderr text, exit codes, 0600 mode and output order — D-33, D-47)
- Script conventions: tested Python only, no new `.sh` (`docs/patterns/script-tooling.md`; CI job `shell-freeze`); sibling checkers `scripts/check-migration-order.py`, `scripts/check-shell-freeze.py`; tests in `scripts/tests/test_*.py`; CI job `scripts-python` `.github/workflows/ci.yml:921-959`
- The reader the guard looks for: `services/xstockstrat-trading/internal/config/config.go` (`LIVE_TRADING_ENABLED`, added by Step 10)
- Guard call site: `.github/workflows/deploy-homelab.yml:73-86`, step "Validate the image tag (production only from main)" — `src=$(git rev-parse …)` then the production branch check, then `SRC_SHA` written to `GITHUB_ENV` (`:86`)

**Lands with**: `Step 39, Step 40`

**TDD**: `red-green required`

**Covers**: —

**Instructions** (D-20, D-33, D-40, D-47 — the new behaviour is in Python only):
1. **Builder.** `LIVE_TRADING_ENABLED` is read from the job environment: unset or empty → `false`; exactly `true` or `false` → that value; anything else (`1`, `TRUE`, `yes`, …) → non-zero exit with an error naming `LIVE_TRADING_ENABLED`, and neither the release `.env` nor its `.tmp` file is left behind. It is written exactly once as a pipeline-owned key, so the owned-key filter strips any copy from `APP_ENV` in every spelling the filter already handles (`KEY=`, `export KEY=`, `KEY: `).
2. The builder no longer writes `TRADING_MODE`; the owned-key filter keeps stripping a `TRADING_MODE` line from `APP_ENV`. `APPLICATION_ENV` is written as before.
3. **Guard helper** `scripts/check-live-trading-gate.py <commit>`: reads `services/xstockstrat-trading/internal/config/config.go` at that commit with `git show` (no checkout) and exits non-zero, with an error naming the commit and `LIVE_TRADING_ENABLED`, unless the file reads that variable. It takes no input from the job's `LIVE_TRADING_ENABLED` — the result is the same whatever the variable says (unconditional, D-20). A missing file at that commit is a refusal.
4. Python 3.13, standard library only (no dependency change → `scripts/uv.lock` untouched). Exit codes and stderr style follow the sibling checkers.
5. This step sets nothing on GitHub. The variable is set at rollout, on the `staging` environment only, after the owner's yes.

**Verification**:
```bash
ls scripts/homelab-release-env.py scripts/check-live-trading-gate.py
grep -n "TRADING_MODE" scripts/homelab-release-env.py     # only in the owned-key filter, never written
python3 scripts/check-live-trading-gate.py "$(git rev-parse HEAD)"; echo "exit=$?"     # exit=0
# V-SCRIPTS — (with Step 39)
( cd scripts && uv run --no-sync pytest && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
```

---

### Step 39 — test: release builder, deploy guard, render and workflow order

**Status**: `done`
**Service**: `root` (`scripts/`)
**Files**:
- `scripts/tests/test_homelab_release_env.py` — modify (created by Precondition P, PR #1694: the builder-contract tests and the render assertions that were `scripts/homelab-render.test.sh`)
- `scripts/tests/test_check_live_trading_gate.py` — create
- `scripts/tests/test_deploy_homelab_workflow.py` — create

**Reviewers**: Platform Lead — deploy pipeline

**Codebase Evidence**:
- Assertions that move with the port (today in shell): `scripts/homelab-render.test.sh:51-52,59-64` (target values incl. `TRADING_MODE`), `:76`, `:106`, `:116`, `:128`, `:194` (broken-render cases reported by `render-assert.jq`)
- `scripts/homelab-render-check.sh:13,21` — stays in shell and is run by the pytest as a subprocess (D-33); a missing `docker compose` or `jq` fails the test under CI, never skips it
- `scripts/tests/conftest.py`, `stub_tools.py` — existing harness; sibling test `scripts/tests/test_check_migration_order.py`
- Workflow text under test: `.github/workflows/deploy-homelab.yml:40-47` (`validate` job, no environment), `:49-53` (`deploy`, `needs: validate`, `environment:`), `:73-86`, `:122-127`

**Lands with**: `Step 38, Step 40`

**TDD**: `red-green required` — written first and seen failing

**Covers**: `AC-66, AC-67, AC-68, AC-69, AC-70, AC-71, AC-72, AC-73, AC-140` (and the superseded `AC-10`)

**Instructions**:
1. Builder: unset and empty → exit 0, the line `LIVE_TRADING_ENABLED=false` exactly once, `APPLICATION_ENV=staging`, no line starting with `TRADING_MODE=` (AC-66); `true` → `LIVE_TRADING_ENABLED=true` exactly once (AC-67); outline `1`, `TRUE`, `yes` → non-zero, error names the variable, neither `.env` nor `.tmp` exists (AC-68); outline over the three `APP_ENV` spellings → the only line is `LIVE_TRADING_ENABLED=false` (AC-69).
2. Render (through `homelab-render-check.sh`): with a staging release `.env` carrying `true`, `xstockstrat-trading` has `LIVE_TRADING_ENABLED` "true" and no other service has it; no service has `TRADING_MODE`; `docker-compose.yml` names neither variable; changing the rendered trading value to `yes` reports `live-trading:xstockstrat-trading`, adding the variable to `xstockstrat-ui` reports `live-trading:xstockstrat-ui` (AC-70). Remove the moved `TRADING_MODE` assertions.
3. Guard: build a temporary git repository with one commit whose trading config lacks the variable and one that reads it; the first is refused with an error naming the commit and the variable, with the job variable unset, `false` and `true` (AC-71); the repository's own `HEAD` passes (AC-72).
4. Workflow order (read the YAML as text or with the parser the harness already uses — add no dependency): inside the step named exactly "Validate the image tag (production only from main)" the guard call comes after the "production deploys run only from main" check and before `SRC_SHA=` is written, and that step precedes "Check out the images' own commit" (AC-73); the `validate` job declares no `environment`, contains a step that fails with an error naming `LIVE_TRADING_ENABLED` and "environment" when `vars.LIVE_TRADING_ENABLED` is non-empty, and `deploy` still has `needs: validate` (AC-140).
5. C-13: the temporary-repository builder is used by one test file; if the port's tests already have one in `scripts/tests/conftest.py`, reuse it.

**Verification**:
```bash
# V-SCRIPTS
( cd scripts && uv run --no-sync pytest && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
( cd scripts && uv run --no-sync pytest tests/test_check_live_trading_gate.py tests/test_deploy_homelab_workflow.py -q )
```
The render test needs `docker compose` and `jq` in the container (D-46); if either is missing the test fails — install it, do not skip.

---

### Step 40 — config: compose files, render assertions, deploy workflow, CI path filters

**Status**: `done`
**Service**: `root` (`deploy/`, `.github/`)
**Files**:
- `deploy/homelab/compose.yml` — modify
- `deploy/homelab/render-assert.jq` — modify
- `docker-compose.yml` — modify
- `.github/workflows/deploy-homelab.yml` — modify
- `.github/workflows/ci.yml` — modify (path filters only)

(`.do/app.yaml` and `.do/app.dev.yaml` are **not** modified — product-spec § Out of Scope.)

**Reviewers**: Platform Lead — deploy pipeline, service registry consistency; `xstockstrat-trading` owner — the paper-only dev invariant this feature replaces

**Codebase Evidence**:
- `deploy/homelab/compose.yml:4-11` shared env anchor, `:6` `TRADING_MODE: ${TRADING_MODE:?…}`; trading service `:228`, its `environment` `:232-245`
- `deploy/homelab/render-assert.jq:3-4` (wanted values per target incl. `mode`), `:23` (the env projection — a variable not listed there is invisible to every check), `:38-41` (per-app checks; `trading-mode:<svc>` at `:40`)
- `docker-compose.yml:15-22` shared env, `:17` `TRADING_MODE: paper`; trading block `:448`, env `:456-470`
- `.github/workflows/deploy-homelab.yml`: `validate` `:40-47`; `deploy` `:49`, `environment: ${{ inputs.environment }}` `:53`, job env `:60-64`; step "Validate the image tag (production only from main)" `:73-86`; "Check out the images' own commit" `:122-127` (after P it names `scripts/homelab-release-env.py`); builder call `:158-161`; render check `:163-164`
- `.github/workflows/ci.yml:101-106` `homelab:` path filter (`deploy/homelab/**`, `scripts/homelab-*`, …); `:68-88` `scripts:` filter; `homelab-render` job `:1380-1391`
- `.do/app.yaml:30-31` (`TRADING_MODE` live), `.do/app.dev.yaml:30-31` (paper) — left as they are

**Lands with**: `Step 38, Step 39`

**TDD**: `N/A (deployment configuration; asserted by Step 39's render and workflow tests)`

**Covers**: —

**Instructions** (D-20, D-33, D-40):
1. `deploy/homelab/compose.yml`: remove `TRADING_MODE` from the shared anchor; add `LIVE_TRADING_ENABLED: ${LIVE_TRADING_ENABLED:?…}` to the `xstockstrat-trading` service only (required, no default — the builder always writes it).
2. `render-assert.jq`: add `LIVE_TRADING_ENABLED` to the projection at `:23` and remove `TRADING_MODE` from it and from the wanted values; new checks — `live-trading:<svc>` when trading's value is not exactly `"true"` or `"false"`, or when any other service carries the variable; a check that no service carries `TRADING_MODE`. Remove the `trading-mode:` check.
3. `docker-compose.yml`: remove `TRADING_MODE` (`:17`); set nothing for the new variable (local = off).
4. `deploy-homelab.yml`:
   - `deploy` job env gains `LIVE_TRADING_ENABLED: ${{ vars.LIVE_TRADING_ENABLED }}` (the environment-level value; empty when unset).
   - In the step "Validate the image tag (production only from main)" — **the step name must not change** — call `python3 scripts/check-live-trading-gate.py "$src"` after the production branch check and before the line that writes `SRC_SHA` (it runs from the workflow ref, before the images' commit is checked out).
   - `validate` job: one more step that fails with `::error::` naming `LIVE_TRADING_ENABLED` and "environment" when `${{ vars.LIVE_TRADING_ENABLED }}` is non-empty there (that job has no environment, so a non-empty value is a repository- or organisation-level variable).
5. `ci.yml` path filters (D-40): the `homelab` filter gains `services/xstockstrat-trading/internal/config/config.go` (the guard test's input) and `docker-compose.yml`; the `scripts` filter gains the new script and test files if its globs do not already match them; the filter that runs the wording test of Step 43 gains the documents it reads (Step 43 names them). Change filters only — no job logic.
6. §A parity note: after this step `grep TRADING_MODE docker-compose.yml deploy/homelab/compose.yml` is empty and the two `.do/*` files still carry it; that asymmetry is intended (DigitalOcean is decommissioned).
7. Grep the whole tree for other readers of the removed variable before committing: `grep -rn "TRADING_MODE" --include='*.yml' --include='*.yaml' --include='*.jq' --include='*.py' --include='*.sh' --include='*.mjs' . | grep -v "^./docs/roadmap\|^./.do/\|TRADING_MODE_"`. `scripts/integration-test.sh:24,37` is a request-payload variable, not service environment — leave it.

**Verification**:
```bash
grep -n "TRADING_MODE" docker-compose.yml deploy/homelab/compose.yml deploy/homelab/render-assert.jq | grep -v "no service carries"    # no env entry left
grep -n "LIVE_TRADING_ENABLED" deploy/homelab/compose.yml | wc -l          # 1 (trading only)
grep -n "LIVE_TRADING_ENABLED" docker-compose.yml | wc -l                  # 0
grep -n "Validate the image tag (production only from main)" .github/workflows/deploy-homelab.yml | wc -l   # 1
grep -n "TRADING_MODE" .do/app.yaml .do/app.dev.yaml                       # unchanged: 2 files, lines 30-31
# V-SCRIPTS — (Step 39's render and workflow tests)
( cd scripts && uv run --no-sync pytest && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
```
CI-only: `homelab-render`, the secret scan.

---

### Step 41 — docs: FR-9 corrections and the operator note

**Status**: `done`
**Service**: `root` and service docs
**Files**:
- `docs/runbooks/live-paper-accounts-rollout.md` — create
- `docs/runbooks/CLAUDE.md` — modify (index row for the new runbook)
- `CLAUDE.md` — modify (`:167`, § Config Governance Rules: the "Paper/live is derived from environment" sentence)
- `docs/patterns/config-governance.md` — modify (`:9,10,42,140,149,302,308-318,937,966,1073,1079-1086,1134`)
- `docs/patterns/ci-overview.md` — modify (`:80`)
- `docs/context-constitution.md` — modify (`:32` PLAT-8, `:33` PLAT-9)
- `docs/context-constitution-findings.md` — modify (`:7,19,40,41,62,118`)
- `docs/runbooks/reviewer-registry.md` — modify (`:13` "paper-only dev invariant")
- `docs/runbooks/feature-workflow.md` — modify (`:22,156,206,241,334`)
- `docs/setup/alpaca.md` — modify (`:173,265-267,273`)
- `.claude/skills/sdd-review/reference/impl-spec-criteria.md` — modify (`:45,52,54`)
- `.claude/skills/sdd-review/reference/product-spec-criteria.md` — modify (`:43,52,54`)
- `.claude/skills/sdd-spec/reference/discovery-checklist.md` — modify (`:65,69-70`)
- `.claude/skills/sdd-spec/reference/step-constraints.md` — modify (`:14,16`)
- `services/xstockstrat-trading/CLAUDE.md` — modify (`:13,21,87,103,107,135,151,182,228`)
- `services/xstockstrat-trading/docs/reconciliation.md` — modify (`:35-42,50-66,95,120`)
- `services/xstockstrat-trading/docs/context-constitution.md` — modify (`:16` TRADING-2, `:22` TRADING-8, `:24` TRADING-10)
- `services/xstockstrat-trading/docs/context-constitution-findings.md` — modify (`:19,22,30,32,35,36,71`)
- `services/xstockstrat-portfolio/CLAUDE.md` — modify (`:11`)
- `services/xstockstrat-portfolio/docs/context-constitution.md` — modify (`:45-46`)
- `services/xstockstrat-analysis/CLAUDE.md` — modify (`:47`)
- `services/xstockstrat-config/CLAUDE.md` — modify (`:30-52`)
- `services/xstockstrat-config/docs/context-constitution.md` — modify (`:16,21,22,33`)

**Reviewers**: none (docs)

**Codebase Evidence**:
- FR-9's list: `product-spec.md:85-94`; FR-10: `product-spec.md:120-128`; the scenario tables `acceptance.feature` `@AC-17` (`:120-124`) and `@AC-109` (`:835` onward)
- Every `path:line` in the file list was found by the FR-9 sweep on this tree (search terms of `@AC-16`: "derived from environment", "derived from the environment", "derived from the deployment environment", "owned by the deployment environment", "production = live", "environment-owned", "environment-derived", "environment-fixed", "deployment-fixed", "paper-only dev invariant", plus `TRADING_MODE`, `broker.paper`, `systemic_threshold_pct`, `x-internal-caller`)
- Already corrected in earlier steps: proto comments (Step 1), PROTO-2/PROTO-3 (Step 1), `scripts/config-heal/catalog.tsv` (Steps 4, 12), `docs/runbooks/mcp-tools.md` and `services/xstockstrat-agent/app/scopes.py:26-27` (Step 32), UI code comments (Step 34). The UI service docs contain no statement of the old rule (sweep: no hit)
- Not rewritten, as history or decommissioned (FR-9, `@AC-16`): `docs/roadmap/features/`, `docs/roadmap/ledger/`, `docs/reports/`; also left: `docs/setup/digitalocean.md`, `docs/launch-pdfs/*`, `docs/repo-surveyor/*`, `docs/runbooks/hotfix-log.md` (DigitalOcean-era or dated records)
- `T/docs/context-constitution.md:16` (TRADING-2): its line cites are already stale on this tree — correct them while editing the row
- Runbook index format: `docs/runbooks/CLAUDE.md:9,15`

**Lands with**: `Step 42, Step 43`

**TDD**: `N/A (documents; the wording test is Step 43)`

**Covers**: —

**Instructions**:
1. Re-run the sweep first (line numbers move as Steps 1–40 land): `grep -rnE "derived from (the )?(deployment )?environment|owned by the deployment environment|production = live|environment-(owned|derived|fixed)|deployment-fixed|paper-only dev invariant" CLAUDE.md docs services/*/CLAUDE.md services/*/docs services/*/acceptance packages/proto/*/v1/*.proto scripts/config-heal/catalog.tsv .claude/skills | grep -v "^docs/roadmap/\|^docs/reports/"`. Every hit that states paper/live as a property of the environment is corrected; a hit in a file not listed above is added to this step and recorded in the Deviation Log.
2. The corrected rule, in each place in that document's own words: the mode is a property of the broker account, chosen at registration and never changed; `APPLICATION_ENV` no longer decides it; a deployment trades live only when `LIVE_TRADING_ENABLED` is exactly `true`; `trading.broker.paper` and `TRADING_MODE` are gone.
3. Content beyond the sweep that the design assigns to documents:
   - `T/CLAUDE.md` also (D-58(12), review): § Order Replace states that an Alpaca edit returns a new broker order id which xstockstrat adopts, the two refused edits and the Cancel-links-then-cancel behaviour; the ledger-events table's `order.replaced` row gains `broker_order_id` and `previous_broker_order_id`; the bracket section states the stop-order guard of Step 16 (no bracket row for a STOP / STOP_LIMIT / TRAILING_STOP order without leg ids).
   - `T/CLAUDE.md`: config table (remove `broker.paper` and `reconciliation.systemic_threshold_pct`, add `reconciliation.unreachable_ticks` default 10), env table (remove `TRADING_MODE`, add `LIVE_TRADING_ENABLED`), the gate order of `PlaceOrder` and `ReplaceOrder`, the block, the rate-limit section's IBKR line (D-34), the watchdog text;
   - `T/docs/reconciliation.md`: the unknown-order rule with the `replaced` / `pending_replace` skip and the registration-time filter, the removed systemic escalation, the block and its counting rules;
   - TRADING-8 names `reconcileNotCancelable` as the second caller of `ReleasePendingIntent`; TRADING-10 the new label; trading findings row 30 resolved (Step 16), rows 19 and 41 corrected, row 36 kept;
   - `C/CLAUDE.md` and `C/docs/context-constitution.md`: no internal caller holds a write grant; the allowlist is empty and the denial path stays;
   - `docs/patterns/config-governance.md`: the global key table and the registered-keys log gain feature 390's rows (one key retired ×2, one seeded); PLAT-8 / PLAT-9 reworded;
   - `P/CLAUDE.md`, `A/CLAUDE.md`: the mode-required reads;
   - the four `.claude/skills` files and `reviewer-registry.md:13`: "paper-only dev invariant" becomes the account-mode and live-switch rule (these are the files FR-9 names; change only the sentences that state the old rule).
4. **Operator note** `docs/runbooks/live-paper-accounts-rollout.md`: every item of `@AC-17` and every row of `@AC-109`'s table, each with the action to take — read both scenarios and copy their item lists into a checklist first, then write the text. It also carries: the rollout steps 1–8 of design.md § 11 (including the hard paper-account gate and the two points that wait for the owner's yes), the turn-off procedure of D-53(a), the stopgap's limits (D-49), the account-with-history rows (D-55, D-56), the edit rows (D-58), the open-risk rows listed in § Step Dependencies, the residual that the guard lives in the workflow file (D-33), and macOS-compatible commands only (root `CLAUDE.md` § Language Versions).
5. Comments and prose follow root `CLAUDE.md` rule 5 and the Litmus test: state rules, not history.
6. `CLAUDE.md` and `.claude/skills/` are edited only at the lines FR-9 names; nothing else in them changes.

**Verification**:
```bash
ls docs/runbooks/live-paper-accounts-rollout.md
grep -n "live-paper-accounts-rollout" docs/runbooks/CLAUDE.md
grep -rnE "derived from (the )?(deployment )?environment|owned by the deployment environment|production = live|environment-(owned|derived|fixed)|deployment-fixed|paper-only dev invariant" CLAUDE.md docs services/*/CLAUDE.md services/*/docs packages/proto/*/v1/*.proto scripts/config-heal/catalog.tsv .claude/skills | grep -v "^docs/roadmap/\|^docs/reports/"    # every remaining hit reviewed: none states the old rule
node scripts/check-config-wiring.mjs --doc-check
```

---

### Step 42 — docs: durable business-rule suites (C-16 CHANGE and EXTEND)

**Status**: `done`
**Service**: `root` and service acceptance suites
**Files**:
- `docs/sdd/business-rules/platform.feature` — modify
- `services/xstockstrat-portfolio/acceptance/offline-account-portfolios.feature` — modify
- `services/xstockstrat-portfolio/acceptance/fix-push-untargeted-broadcast.feature` — modify
- `services/xstockstrat-portfolio/acceptance/fix-after-hours-positions-priced.feature` — modify
- `services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature` — modify
- `services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature` — modify
- `services/xstockstrat-ui/acceptance/strategy-performance-dashboard.feature` — modify
- `services/xstockstrat-ui/acceptance/signal-performance-attribution.feature` — modify
- `services/xstockstrat-ui/acceptance/order-snapshots-pnl-patterns.feature` — modify
- `services/xstockstrat-ui/acceptance/offline-account-full-pnl.feature` — modify
- `services/xstockstrat-trading/acceptance/offline-account-portfolios.feature` — modify
- `services/xstockstrat-trading/acceptance/signal-map-instrumentation.feature` — modify
- `services/xstockstrat-trading/acceptance/fix-alert-event-targeting.feature` — modify
- `services/xstockstrat-trading/acceptance/fix-ibkr-request-signing.feature` — modify
- `services/xstockstrat-trading/acceptance/config-keys-relative-consumers.feature` — modify (EXTEND)
- `services/xstockstrat-agent/acceptance/agent-broker-account-tools.feature` — modify
- `services/xstockstrat-analysis/acceptance/signal-performance-attribution.feature` — modify
- `services/xstockstrat-analysis/acceptance/order-snapshots-pnl-patterns.feature` — modify
- `services/xstockstrat-analysis/acceptance/private-by-default-enforce-contract.feature` — modify
- `services/xstockstrat-config/acceptance/config-keys-alias-removal.feature` — modify
- `services/xstockstrat-config/acceptance/fix-config-audit-author-spoof.feature` — modify
- `services/xstockstrat-config/acceptance/fix-config-keys-drift.feature` — modify
- `services/xstockstrat-config/acceptance/fix-auth-trust-hardening.feature` — modify
- `services/xstockstrat-config/acceptance/signal-map-instrumentation.feature` — modify (wording)

**Reviewers**: none (docs) — the C-16 sign-off is the owner's, recorded in `context.md` (round-2 gate "34 existing rules change"; round-3 gate `@AC-19 @feature-279`; round-7 gate for the documented unknown-order rule)

**Codebase Evidence** (tag line → lines that change; all read on this tree):
- `PF`: `@AC-9 @feature-196` tag `:344` (lines `:346`, `:348`); `@AC-4 @feature-321` tag `:2818` (`:2822`, `:2824-2825`); `@AC-22 @feature-279` tag `:1208` (`:1210`, `:1212`); `@AC-29 @feature-279` tag `:1258` (`:1260`, `:1262`); `@AC-18 @feature-332` tag `:2369` (`:2373`); `@AC-19 @feature-279` tag `:1180` (`:1184`, `:1186`); `@AC-14 @feature-304` tag `:2107` (already marked "Superseded by @feature-321 @AC-4" at `:2106`). No scenario in `PF` names `LIVE_TRADING_ENABLED` today
- Portfolio: `offline-account-portfolios.feature` tag `:14` (line `:18`); `fix-push-untargeted-broadcast.feature` tag `:13` (`:18`); `fix-after-hours-positions-priced.feature` tags `:35` (`:42`) and `:64` (`:73`)
- UI: `fix-ui-trader-feedback.feature` tags `:23` (`:24-28`), `:84` (`:85-88`); `opportunity-live-market-enrichment.feature` tag `:66` (`:68`, `:70`); `strategy-performance-dashboard.feature` tags `:8`, `:40`, `:47`, `:53`, `:60`, `:67`, `:87`, `:93`; `signal-performance-attribution.feature` tags `:14`, `:21`; `order-snapshots-pnl-patterns.feature` tag `:10`; `offline-account-full-pnl.feature` tag `:32` (`:35-38`)
- Trading: `offline-account-portfolios.feature` tags `:13` (`:16`), `:21` (`:24`); `signal-map-instrumentation.feature` tag `:55` (`:57`, `:60`); `fix-alert-event-targeting.feature` tag `:9` (`:16`); `fix-ibkr-request-signing.feature` tag `:103` (`:105`, `:109-110`); `config-keys-relative-consumers.feature` tag `:7` (`:13`)
- Agent: `agent-broker-account-tools.feature` tag `:8` (`:11-12`)
- Analysis: `signal-performance-attribution.feature` tags `:14` (`:16`, `:18`), `:60` (`:63`), `:67` (`:71`); `order-snapshots-pnl-patterns.feature` tag `:25` (`:27`, `:29`); `private-by-default-enforce-contract.feature` tag `:22` (`:26`)
- Config: `config-keys-alias-removal.feature` tag `:27` (`:32-33`); `fix-config-audit-author-spoof.feature` tag `:25` (`:27-29`); `fix-config-keys-drift.feature` tag `:88` (`:90-91`); `fix-auth-trust-hardening.feature` tag `:10` (`:16`); `signal-map-instrumentation.feature` tag `:30` (`:32`)
- Suite headers that restrict edits: `UI/acceptance/strategy-performance-dashboard.feature` ("Additive only; never rewrite or delete a promoted scenario"); `T/acceptance/signal-map-instrumentation.feature:1` and `C/acceptance/signal-map-instrumentation.feature:1` ("Verbatim; do not edit by hand"), with a recorded signed-CHANGE precedent at `C/…/signal-map-instrumentation.feature:2`
- The full list with the direction of each change: design.md § "Business Rules Touched (C-16)" (`design.md:343-398`)

**Lands with**: `Step 41, Step 43`

**TDD**: `N/A (documents)`

**Covers**: —

**Instructions**:
1. For each CHANGE scenario listed in design.md § "Business Rules Touched": **replace** the scenario text with the new rule and append `@feature-390` to its tag line. Never leave a stale scenario with a comment above it (D-40). Keep the scenario's `@AC` id and its other provenance tags.
2. Directions (design.md `:349-378`): `PF` — the mode comes from the account, `TRADING_MODE` is gone, trading carries `LIVE_TRADING_ENABLED`, and `@AC-19 @feature-279` becomes "a commit that contains the gate is deployed" (the "older commit is refused" rule lives in this feature's `@AC-71`, not as a hand-written durable scenario — D-47); portfolio — the account's mode and the new alert texts; UI — per-account mode, the Paper/Live control, separate groups; trading — registration states a mode, the systemic escalation is gone, alerts name account and mode; agent — the `mode` parameter; analysis — the required mode selector; config — no internal caller holds a write grant.
3. EXTEND: `T/acceptance/config-keys-relative-consumers.feature:13` states that its account is paper; `UI/acceptance/strategy-performance-dashboard.feature` scenarios at tags `:40-67` are read with Paper selected (add the Given; this suite's header says additive only — the owner's C-16 sign-off covers the CHANGE rows at tags `:8` and `:87-93`; quote it in the PR body).
4. `T/acceptance/signal-map-instrumentation.feature:1` and `C/acceptance/signal-map-instrumentation.feature:1` say "Verbatim; do not edit by hand" (they were promoted, not generated — no generator exists). Follow the recorded precedent at `C/acceptance/signal-map-instrumentation.feature:2`: replace the scenario text and add one dated header line that names feature 390, the scenario id and the owner's C-16 sign-off. That header line records a signed change; it is not a comment above a stale scenario (D-40).
5. PRESERVE rows (design.md `:379-396`) are not edited. Re-read every suite this step touches in full before editing (the round-4 sweep was by keyword — design.md `:397-398`); a scenario that states the old rule and is not in the list is added and reported to the owner before the commit (C-16 needs the sign-off).
6. No new durable scenario is promoted here: promotion of this feature's `@AC-*` happens at launch (C-16, `/sdd-archiver`).
7. Record the C-16 sign-off quote and the list of edited tag lines in `context.md`.

**Verification**:
```bash
grep -c "@feature-390" docs/sdd/business-rules/platform.feature          # ≥ 6
grep -rln "@feature-390" services/*/acceptance | wc -l                    # ≥ 20
grep -rn "TRADING_MODE=\|TRADING_MODE \"" docs/sdd/business-rules/platform.feature | grep -v "no .*TRADING_MODE\|TRADING_MODE_"   # no scenario still asserts a rendered TRADING_MODE
grep -rn "trading-reconciliation-poller" services/xstockstrat-config/acceptance | grep -vi "no \|denied\|not "    # no scenario still grants the poller a write
```

---

### Step 43 — test: wording test for the documents and the operator note

**Status**: `done`
**Service**: `root` (`scripts/tests/`)
**Files**:
- `scripts/tests/test_live_paper_docs_wording.py` — create
- `.github/workflows/ci.yml` — modify (path filter of the job that runs `scripts/tests/`, if it does not already match the documents this test reads — D-40)

**Reviewers**: Platform Lead — CI path filters

**Codebase Evidence**:
- `@AC-16` search roots and terms: `acceptance.feature:113-118`; `@AC-17` items `:120-124`; `@AC-109` table `:835` onward
- Harness: `scripts/tests/conftest.py`; CI job `scripts-python` (`.github/workflows/ci.yml:921-959`), path filter `scripts:` (`:68-88`)
- Operator-note trap: every instruction in an operator note must be walked to a step or a filed decision (ledger `fails.md:4658`)

**Lands with**: `Step 41, Step 42`

**TDD**: `red-green required` — written first; red until Steps 41–42 are in the tree

**Covers**: `AC-16, AC-17, AC-109`

**Instructions**:
1. AC-16: walk the roots the scenario names (`CLAUDE.md`, `docs/`, `services/*/CLAUDE.md`, `services/*/docs/`, `services/*/acceptance/`, `packages/proto/*/v1/*.proto`, `scripts/config-heal/catalog.tsv`), excluding `docs/roadmap/features/`, `docs/roadmap/ledger/` and `docs/reports/`, and fail on any of the ten phrases. A phrase that legitimately survives (for example inside the operator note describing what changed) is listed in an explicit allowlist in the test with its file and reason — no blanket exclusion.
2. AC-17: `docs/runbooks/live-paper-accounts-rollout.md` contains each item: `trading.broker.paper`, `TRADING_MODE`, `LIVE_TRADING_ENABLED`, the changed `RegisterBrokerAccount` behaviour, the changed reconciliation behaviour, the thresholds 500 shares and 50000 notional, the `platform.trading_state` row left at `REDUCE_ONLY`, the opportunity ranking weight and held state, the strategy "taken" count, and the offline account "Smoke test 357" that stays paper.
3. AC-109: one assertion per row of the scenario's table (read the table from `acceptance.feature` at test-writing time and keep the row wording as the assertion's key phrase).
4. Before the commit, walk every instruction of the operator note to a step of this spec or a recorded decision and list the mapping in `context.md` (ledger `fails.md:4658`).
5. C-13: the phrase list is used by this test only; inline.

**Verification**:
```bash
# V-SCRIPTS
( cd scripts && uv run --no-sync pytest && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . )
( cd scripts && uv run --no-sync pytest tests/test_live_paper_docs_wording.py -q )
```

---

---

## Steps 44–48 — the UI on SvelteKit (replacement of Steps 34–37)

Feature 391 rewrote `xstockstrat-ui` on SvelteKit while this feature was executing (Deviation Log,
"Steps 34–37 … superseded"). Steps 34–37 keep their bodies and `done` status as the record of what was
built on the Next.js UI; the steps below build the same behaviour on the new UI, by design.md
§ "Addendum — the UI on SvelteKit" (D-61 … D-75; a later register row wins).

Discovery tree for these steps: `origin/feature/live-paper-any-environment@4b0483ce` (tree equal to
the merge `4f2da264`). Evidence was read on that tree by recon.md's addendum and the round-10/11
passes. Aliases: `U` = `services/xstockstrat-ui/src`, `TR` = `U/routes/(app)/(workspace)/trader`,
`IN` = `U/routes/(app)/(workspace)/insights`, `CT` = `U/lib/components/trader`,
`E` = `services/xstockstrat-ui/e2e`.

Verification for the UI units (`V-UI2`, run in the build container; Playwright runs in CI on the unit
PR, as for every earlier UI unit):

```bash
( cd services/xstockstrat-ui && pnpm run lint && pnpm run typecheck && pnpm run test:coverage && pnpm run lint:dup )
```

### Step 44 — service: UI `/trader` on SvelteKit — per-account mode, block reasons, live confirm, grouped totals

**Status**: `done`
**Service**: `xstockstrat-ui` (consumer surface: **UI `/trader`**, C-14)
**Files**:
- `services/xstockstrat-ui/src/lib/client/accountState.svelte.ts` — modify
- `services/xstockstrat-ui/src/lib/client/useLiveStrategies.ts` — modify (export the `/api/auth/me` query options)
- `services/xstockstrat-ui/src/lib/client/recordForm.svelte.ts` — modify (`confirm` option)
- `services/xstockstrat-ui/src/lib/client/useOrders.ts` — modify
- `services/xstockstrat-ui/src/lib/client/usePortfolio.ts` — modify
- `services/xstockstrat-ui/src/lib/client/usePositionLineage.ts` — modify
- `services/xstockstrat-ui/src/lib/tradingMode.ts` — modify
- `services/xstockstrat-ui/src/lib/positionLineage.ts` — modify (type import only)
- `services/xstockstrat-ui/src/lib/portfolioTotals.ts` — modify (`groupByMode`)
- `services/xstockstrat-ui/src/lib/accountListStatus.ts` — create
- `services/xstockstrat-ui/src/lib/server/auth.ts` — modify (`TRADING_SCOPE`, `hasTradingScope`)
- `services/xstockstrat-ui/src/routes/api/auth/me/+server.ts` — modify (`canTrade`)
- `services/xstockstrat-ui/src/routes/(app)/+layout.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/TradingModeBadge.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/AccountSelector.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/BrokerUnreachableBadge.svelte` — create
- `services/xstockstrat-ui/src/lib/components/trader/LiveConfirm.svelte` — create
- `services/xstockstrat-ui/src/lib/components/trader/AccountNotice.svelte` — create
- `services/xstockstrat-ui/src/lib/components/trader/OrderBook.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/trader/OrderTicket.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/trader/OrdersTable.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/trader/PortfolioPanel.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/trader/PositionSheet.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/trader/SignalTicket.svelte` — modify
- `services/xstockstrat-ui/src/lib/components/trader/symbol/SymbolView.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/accounts/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/accounts/new/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/accounts/[id]/credentials/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/orders/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/orders/[id]/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/orders/[id]/edit/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/orders/[id]/confirm/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/portfolio/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/trader/positions/+page.svelte` — modify

**Reviewers**: `xstockstrat-ui` owner — order-entry safety, Connect-RPC call safety, kit-components-only governance, accessibility baseline

**Codebase Evidence** (tree above; re-grep before editing):
- Account state: `U/lib/client/accountState.svelte.ts:9-14` (fields), `:17-22,57-61` (lazy browser start), `:28` (first active), `:29-31,44-46` (failures swallowed), `:40-47` (`environmentMode`, `:43` not-LIVE → paper), `:34-37` (`applyAccountUpdate`); provided at `U/routes/(app)/+layout.svelte:23-25`, header badge `:48-52`.
- `environmentMode` consumers: `CT/OrderBook.svelte:14,48`; `TR/orders/+page.svelte:9,13,20,43`; `CT/symbol/SymbolView.svelte:46,349`; `CT/SignalTicket.svelte:16`; `TR/portfolio/+page.svelte:22`; `TR/positions/+page.svelte:45,60,338`; `CT/PositionSheet.svelte:33`; `CT/OrderTicket.svelte:116,145`; `TR/accounts/+page.svelte:141-149`; `IN/performance/+page.svelte:103-110` (kept until Step 46).
- Mode type: `U/lib/tradingMode.ts:4,7-13`; importers `useOrders.ts:8`, `usePortfolio.ts:5`, `positionLineage.ts:3-4`, `usePositionLineage.ts:5`, `OrderTicket.svelte:26`, `accountState.svelte.ts:6`, `TradingModeBadge.svelte:3`.
- Session: `U/routes/api/auth/me/+server.ts:12-15`; `U/lib/server/auth.ts:108-126` (`ADMIN_SCOPE`, local `TRADING = 0x08` at `:113`, `hasAdminScope` `:124`); `U/lib/client/useLiveStrategies.ts:40-82` (`/api/auth/me` query: 5 min stale, `{}` on a non-OK answer, `useIsAdmin`, `useCurrentUserId`).
- Record form: `U/lib/client/recordForm.svelte.ts:29-82` (`:48-54` validate → busy → save; `:55-69` reread, close, toast, failure, finally).
- Ticket: `CT/OrderTicket.svelte:51` (`recording`), `:104-129` (request, `orderNonce.for`, saved text), `:135-146` (header, "Select an account above to place an order." `:143`), `:162-165` (kit `RadioGroup`), `:239` (submit). `U/lib/client/orderNonce.ts:5-14`.
- Confirm pattern: `U/lib/components/RowMenu.svelte:66-89` (kit `AlertDialog`).
- Accounts: `TR/accounts/+page.svelte:44` (`useIsAdmin`), `:55-87` (resume, remove, `:81-84` next selection), `:90-128` (row actions), `:202-226` (empty text, rows); `TR/accounts/new/+page.svelte:26,38-56,67,72-96`; `TR/accounts/[id]/credentials/+page.svelte:40-46,58-85`; `U/lib/components/AccountSelector.svelte:9,14-27,31-44,55-60`; `U/lib/components/HaltBadge.svelte:8`.
- Orders: `CT/OrdersTable.svelte:114-143` (`:133` Cancel); `TR/orders/[id]/+page.svelte:36-42,72-89,108-130,167-186`; `TR/orders/[id]/edit/+page.svelte:57-64,83-140`; `TR/orders/[id]/confirm/+page.svelte:43-49,103-106`; `packages/proto/trading/v1/trading.proto:63,66` (`Order.trading_mode`, `Order.broker_type`), `:239-262` (`BrokerAccount`), `:264-278` (register), `:298-303` (environment).
- Totals and states: `U/lib/portfolioTotals.ts:35-69`; `TR/portfolio/+page.svelte:19,30,124-166,211-212`; `CT/PortfolioPanel.svelte:16,20,84-197`; `CT/PositionSheet.svelte:151-155`; `CT/symbol/SymbolView.svelte:162-163,195-197,258-269,346-356`; `TR/positions/+page.svelte:110-128,234-252,329-343,443`; `CT/OrderBook.svelte:36-48`.
- Kit and library behaviour for the dialog: D-70's evidence (kit 1.8.0, bits-ui 2.21.0).

**Lands with**: `Step 45`

**TDD**: `red-green required` — Step 45's unit tests and specs are written first and fail on the tip.

**Instructions** (D-61 … D-65, D-68, D-70 … D-75):
1. **`tradingMode.ts`**: `EnvironmentMode` becomes `AccountMode`; add pure `accountMode(account)` (`isPaper` → `'paper'`, else `'live'`), `orderMode(tradingMode)` (PAPER → `'paper'`, LIVE → `'live'`, else `null`), `switchBlockedReason(liveTradingEnabled)` and `liveBlockedReason(liveTradingEnabled, canTrade)` with the texts and order of D-72 (each input is `true`, `false` for off or failed, or `undefined` for unanswered). `toPbTradingMode` stays. `accountListStatus.ts`: pure `accountListStatus(hasData, errorCount)` → `'ready' | 'failed' | 'loading'`.
2. **`AccountState`** per D-74: constructor takes the query client; queries `['broker-accounts']` (refetch 30 s), `['trading-environment']` (30 s until answered), `['auth-me']` (exported options; this observer refetches every 30 s while `canTrade` is absent); getters `accounts`, `status`, `selectedAccount`, `selectedMode`, `liveTradingEnabled`, `canTrade`, `switchBlockedReason`, `liveBlockedReason`; `environmentMode` kept as a getter with today's meaning, commented as read only by the performance page until Step 46; first-active selection once; `refreshAccounts()` returns the list and never throws; `applyAccountUpdate` cancels in-flight reads, then writes the cache (callers await it). `+layout.svelte` passes the client and draws the header's **only** mode badge, for the selected account (D-72: exactly one; `E/alert-bell.spec.ts:96` is strict).
3. **Session**: export `TRADING_SCOPE` and `hasTradingScope(roles)` in `auth.ts` (no second literal); `/api/auth/me` returns `canTrade`.
4. **Reads need a mode** (D-62): `useOrders`, `usePortfolio`, `usePositions`, `usePosition`, `usePositionLineage` are enabled only when the mode is not null; keys keep their shape with `selectedMode` in place of the old value.
5. **`AccountNotice`** and the state table of D-71, surface by surface, including the symbol page's orders (the branch is in `SymbolView.svelte`, around `SymbolOrders`, whose file does not change), `/trader/accounts` ("No accounts registered." only when ready and empty) and the credentials page ("Loading account…" only while loading; then the alert or "Account not found"). `PortfolioPanel` asks for one account only when a mode is known.
6. **Badges** (D-65): `TradingModeBadge` takes `AccountMode | null`, "Mode unknown" where D-72 says so, no "fixed" title; selector option text `name · broker · Live|Paper` (+ ` · Broker unreachable`, independent of the keys note), the keys and `BrokerUnreachableBadge` badges beside it but **no mode badge of its own** (the layout draws it), issue dot counts the block; account rows get the mode badge and `BrokerUnreachableBadge`; `healthyAt` requires `!brokerUnreachable`. The "Environment mode" sentence is removed.
7. **Registration** (D-63): kit `RadioGroup` "Trading mode" for every broker type, nothing preselected; Live disabled while `liveBlockedReason` is set, the reason as a visible line under the group; `validate()` refuses with "Choose paper or live" (or the block reason); the submit stays enabled; `save` sends `tradingMode`. The form stays server-rendered with `method="POST"` and `disabled={!form.ready}` (`E/nojs.spec.ts:191-212`).
8. **`recordForm.confirm` and `LiveConfirm`** exactly as D-73; `LiveConfirm` is rendered after and outside the `<form>`, with no Escape, outside-click or focus handler of its own (D-70).
9. **Ticket** (D-64, D-72): `validate` freezes `{order, account}`; the dialog "Place live order?" (Live badge, account name, side, quantity or "auto-sized quantity", symbol, type, prices) opens when the frozen account is live and its broker type is not OFFLINE; `save` and the saved text read the frozen copy; `tradingMode` comes from the frozen account; submit disabled with one visible line per D-71/D-72 (loading, failed, no selection, inactive account, live account blocked).
10. **Order pages** (D-72): order detail shows the mode badge (or "Mode unknown") and the account name (else id); on an order that is **not paper**, "Confirm fill" and its page's submit, and row Cancel on an offline non-terminal record, follow `switchBlockedReason` (a paper order's are never blocked); offline is read from the order, else from its account, else it is not offline; the row Cancel reason is one line above the table and the row's "Edit" item stays enabled; the edit page shows account and badge, freezes current and new values, opens "Change live order?" (current → new per sent field) when the order is neither paper nor offline, and disables "Save changes" by `liveBlockedReason` on a not-paper order; "Edit keys" (reason line in that account's row) and the credentials submit follow `liveBlockedReason` on a live account; Resume follows `switchBlockedReason` on a live account; Cancel on a broker order and Remove are untouched.
11. **Totals** (D-65, D-75): `groupByMode(portfolios)` in `portfolioTotals.ts` (Live, Paper, "Mode unknown"; empty groups omitted); `/trader/portfolio` and `PortfolioPanel` draw one card per group, titled by the group, tile "Equity"; "Combined equity", "blended" and "All accounts" are removed; a group card is addressable by exact name.
12. Order types, time in force, quantities, prices and fill states sent to the service are unchanged; only `tradingMode`'s source changes.
13. Remove the old-rule comments and text in the files this step edits (`accountState.svelte.ts:8,12`, `AccountSelector.svelte:9`, `TradingModeBadge.svelte:5,12`, `TR/accounts/new/+page.svelte:26`, `TR/orders/+page.svelte:9`). Comments state constraints only, two lines at most.

**Verification**:
```bash
grep -rn "environmentMode" services/xstockstrat-ui/src | grep -v "accountState.svelte.ts\|insights/performance"   # empty
grep -rn "EnvironmentMode\|Combined equity\|All accounts\|Environment mode" services/xstockstrat-ui/src          # empty
# V-UI2 (with Step 45's tests)
```

### Step 45 — test: UI `/trader` on SvelteKit — unit tests, fixtures, Playwright specs

**Status**: `done`
**Service**: `xstockstrat-ui` (consumer surface: **UI `/trader`**)
**Files**:
- `services/xstockstrat-ui/src/lib/tradingMode.test.ts` — modify
- `services/xstockstrat-ui/src/lib/accountListStatus.test.ts` — create
- `services/xstockstrat-ui/src/lib/portfolioTotals.test.ts` — modify
- `services/xstockstrat-ui/src/lib/server/auth.test.ts` — modify
- `services/xstockstrat-ui/src/routes/api/auth/me/server.test.ts` — create
- `services/xstockstrat-ui/e2e/fixtures/accounts.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/portfolios.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/orders.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/INVENTORY.md` — modify
- `services/xstockstrat-ui/e2e/mock-backend.ts` — modify
- `services/xstockstrat-ui/e2e/trader/live-accounts.spec.ts` — create
- `services/xstockstrat-ui/e2e/trader/account-selector.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/account-resume.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/order-form.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/orders.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/offline-pnl.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/portfolio.spec.ts` — modify
- `services/xstockstrat-ui/e2e/trader/ledger-export.spec.ts` — modify

**Reviewers**: `xstockstrat-ui` owner — test coverage of order-entry safety; fixture homes (C-12)

**Codebase Evidence**:
- Unit scope: `services/xstockstrat-ui/vitest.config.ts:25,33,38-49` (node; `src/**/*.test.ts`; 40% over `src/lib/**` minus `components/**`, `client/**`, `browserClients/**`).
- Mock backend: `E/mock-backend.ts:487-508` (`placeOrder`, always PAPER), `:514` (`replaceOrder`), `:554-557` (accounts), `:566-568` (`getTradingEnvironment`), `:578-592` (portfolios). It records no requests; specs capture with `page.on('request')` / `page.route` (`E/insights/attribution.spec.ts:83-98`). No page in scope is server-loaded, so `page.route` is enough.
- Sign-in: `E/helpers/auth.ts:75` (`addCookieWithRoles`), `:106`, `:111`.
- Fixtures: `E/fixtures/accounts.ts` (no live account), `portfolios.ts` (no `tradingMode`), `orders.ts`; `E/fixtures/INVENTORY.md:10` (row format), rows `:18-21` (accounts, portfolios), `:60` (orders).
- Specs that assert the old rule or removed text: `E/trader/account-selector.spec.ts:39,72-75,97,143,187-188,195,307,351,380`; `E/trader/order-form.spec.ts:170-241`; `E/trader/orders.spec.ts:56,68,146`; `E/trader/offline-pnl.spec.ts:34-57,114,178`; `E/trader/portfolio.spec.ts:22`; `E/trader/ledger-export.spec.ts:118,148,167`; `E/trader/account-resume.spec.ts:226-263,289-298`.
- Pins that must keep passing unedited: `E/nojs.spec.ts:191-212`; `E/trader/positions.spec.ts:186-196`; `E/alert-bell.spec.ts:88-97`; `E/trader/position-detail.spec.ts:92-105`; `E/trader/account-selector.spec.ts:418`.

**Lands with**: `Step 44`

**Covers**: `AC-11, AC-12, AC-22, AC-29, AC-35, AC-61, AC-62, AC-63, AC-85, AC-86, AC-87, AC-89, AC-90, AC-91, AC-92, AC-93, AC-94, AC-111, AC-119, AC-123, AC-124, AC-125, AC-126, AC-127, AC-137, AC-139`

**Instructions**:
1. **Fixtures** (C-12; enum names in hand-written Connect JSON, `fails.md:676-678`): `BROKER_ACCOUNT_LIVE`, `BROKER_ACCOUNT_LIVE_HALTED`, `BROKER_ACCOUNT_OFFLINE_LIVE`, `BROKER_ACCOUNT_UNREACHABLE`, an inactive live account; `tradingMode` on every existing portfolio, plus `PORTFOLIO_LIVE`, `PORTFOLIO_PAPER_LARGE`, `PORTFOLIO_MODE_UNKNOWN` and a live offline portfolio with realized P&L 100.00; `ORDER_LIVE_WORKING`, `ORDER_LIVE_GONE_ACCOUNT`, `ORDER_OFFLINE_LIVE`, an order with no mode. One `INVENTORY.md` row per new symbol group.
2. **Mock backend**: `placeOrder` echoes the request's `tradingMode`; `getTradingEnvironment` returns `liveTradingEnabled: false` and keeps the deprecated mode until Step 47. Every test that sends, edits or resumes on a live account stubs `GetTradingEnvironment` with `liveTradingEnabled: true`. The inline orders at `E/trader/orders.spec.ts:236-266` get a `tradingMode`.
3. **Coverage table** — every row is a named test; the title starts with the tag in the first column.

| Scenario / clause | File | Test |
|---|---|---|
| AC-11 | `live-accounts.spec.ts` | registration offers Paper and Live, nothing preselected; no choice → "Choose paper or live", no request; Live sends `TRADING_MODE_LIVE` |
| AC-12, AC-62 | `account-selector.spec.ts` | each option and row carries its own mode word; badges beside the selector |
| AC-22 | `offline-pnl.spec.ts` | on `/trader` with the live offline account selected, the panel's "Realized (since snapshot)" is that account's own figure; with none selected, Live and Paper cards each show their own |
| AC-35, AC-111 | `portfolio.spec.ts` + `portfolioTotals.test.ts` | Live, Paper and "Mode unknown" cards with separate totals; no cross-group figure |
| AC-29 | `order-form.spec.ts` | the ticket shows the selected account's mode and sends it; for "Alpaca live" the confirmation contains "Live" and "Alpaca live" |
| AC-61 | `live-accounts.spec.ts` | a live account's orders and positions are listed with LIVE in the request |
| AC-63, D-71 | `live-accounts.spec.ts` | no selection / list failed / list loading on `/trader`, `/trader/orders`, `/trader/positions`, the `/trader/portfolio` positions card and `/trader/positions/AAPL`: the notice, no orders or positions request, no permanent "Loading…"; the totals stay per mode |
| D-62, D-71 | `live-accounts.spec.ts` | `PositionSheet`'s fills and the signal ticket with no known mode; `/trader/accounts` and the credentials page: loading, failed (alert) and empty / "Account not found" |
| AC-85, AC-86 | `account-resume.spec.ts` | "Broker unreachable" badge in the account list and in the selector, no Resume; Exposure hides "last reconciled" |
| AC-87, D-74 | `live-accounts.spec.ts` | fake clock: a 30 s poll shows the block and keeps the selection; "failed" stays failed across a second failure |
| D-70 (first, written before the rest) | `live-accounts.spec.ts` | dialog over the ticket sheet: Escape closes only the dialog, values kept, submit focused, no request; overlay click leaves the sheet |
| AC-89, AC-137 | `live-accounts.spec.ts` | Confirm sends once with LIVE (double-click: one request); a failed send retried keeps `clientOrderId`; blank quantity says "auto-sized quantity" |
| AC-90 | `live-accounts.spec.ts` | Cancel and browser Back send nothing |
| AC-91 | `order-form.spec.ts` | paper order and offline record send at once, no dialog |
| AC-92, AC-139 | `live-accounts.spec.ts` | submit disabled with its line while the account is unknown, removed or inactive |
| AC-93, AC-94, D-72 | `live-accounts.spec.ts` + `tradingMode.test.ts` | switch off / unanswered / failed: each control's state and sentence; Cancel on a broker order and Remove enabled; offline-record Cancel disabled (D-68); "Confirm fill" blocked by the switch only; switch on with the session read unanswered → no switch reason |
| AC-119 | `live-accounts.spec.ts` + `server.test.ts` + `auth.test.ts` | viewer session and `/api/auth/me` HTTP 500: role sentence on the four role-gated controls; `canTrade` in the body |
| AC-123, AC-124, AC-125 | `orders.spec.ts` | edit shows account and badge; live edit asks "Change live order?" with current → new and sends once; paper and offline edits send at once; an order with no mode reads "Mode unknown" and asks |
| AC-126 | `orders.spec.ts` | a value typed in one order's edit sheet is absent from the next |
| AC-127 | `orders.spec.ts` | "Save changes" disabled with the reason on a live order while the switch is off |
| D-75 | `live-accounts.spec.ts` | offline is judged when the order is sent: switching to an offline account before submit records without a dialog, and back asks again |
| D-73 | `live-accounts.spec.ts` | a second submit while the dialog is open opens nothing and sends nothing; going offline while the dialog is open gives the offline failure |
| D-74 | `account-resume.spec.ts` | Resume's answer is not overwritten by a poll that started before it |
| D-65 | `account-selector.spec.ts` | header at 390 px shows the mode badge |
| unit | `accountListStatus.test.ts`, `tradingMode.test.ts` | every branch of the pure rules |

4. Rewrite the old-rule assertions listed under Evidence (the removed sentence, submits without a mode, the order-book table with no accounts, "No paper flag is sent", "Combined equity", "All accounts" by exact name, the header badge). 270 `@AC-12`'s test is scoped to the header, `ticket-account` and account badges (D-69).
5. Before committing, grep all of `E/` for `Combined equity`, `All accounts`, `Environment mode`, `registered in this mode`, `isPaper`, `environment` and fix or justify every hit (`fails.md:2322`).
6. Red before green: run the new unit tests on the tip before Step 44's code and record the failures. Playwright does not run in the build container; for each new spec record the assertion that fails on the tip (by reading the page it targets) and then the green CI run of the unit PR.

**Verification** (coverage threshold: lines, functions, branches and statements ≥ 40 % over `src/lib/**`, enforced by `test:coverage`):
```bash
# V-UI2
grep -rn "Combined equity\|Environment mode\|registered in this mode" services/xstockstrat-ui/e2e   # empty
# CI on the unit PR: ui-e2e green (chromium, no-js, chromium-sso)
```

### Step 46 — service: UI `/insights` on SvelteKit — one Paper/Live control; `environmentMode` removed

**Status**: `done`
**Service**: `xstockstrat-ui` (consumer surface: **UI `/insights`**, C-14)
**Files**:
- `services/xstockstrat-ui/src/lib/client/accountState.svelte.ts` — modify (drop `environmentMode`, add `resultsMode`)
- `services/xstockstrat-ui/src/lib/tradingMode.ts` — modify (`defaultResultsMode`)
- `services/xstockstrat-ui/src/lib/performanceMetrics.ts` — modify
- `services/xstockstrat-ui/src/lib/client/useSignalAttribution.ts` — modify
- `services/xstockstrat-ui/src/lib/client/usePnLPatterns.ts` — modify
- `services/xstockstrat-ui/src/lib/components/insights/TradingModeToggle.svelte` — create
- `services/xstockstrat-ui/src/lib/components/insights/AccountPortfolioSelector.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/insights/performance/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/insights/attribution/+page.svelte` — modify
- `services/xstockstrat-ui/src/routes/(app)/(workspace)/insights/pnl-patterns/+page.svelte` — modify

**Reviewers**: `xstockstrat-ui` owner — analytics display accuracy, Connect-RPC call safety

**Codebase Evidence**:
- `IN/performance/+page.svelte:39,43-53` (one page of 500, no token loop, key without a mode), `:97-110` (title, badge, "Paper Trading"), `:199`; `U/lib/performanceMetrics.ts:20-26,56-77`; ledger order and page cap `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:15,223,233`; producer `services/xstockstrat-portfolio/internal/service/portfolio_service.go:430-432,592,1247`.
- `U/lib/client/useSignalAttribution.ts:13-25`; `U/lib/client/usePnLPatterns.ts:11-13`; `packages/proto/analysis/v1/analysis.proto:909,922`; errors `IN/attribution/+page.svelte:131-133`, `IN/pnl-patterns/+page.svelte:9,73-77`.
- `U/lib/components/insights/AccountPortfolioSelector.svelte:12,22-30,55-58,83-93` (`:92` "across all accounts"); `U/lib/client/useAccountPortfolios.ts:11-24`.
- Control precedent: `IN/screener/+page.svelte:334-347` (kit single `ToggleGroup`, deselect guarded). Page drain precedent: `U/lib/client/useOpportunities.ts:64-83`.

**Lands with**: `Step 47`

**TDD**: `red-green required` — Step 47's tests first.

**Instructions** (D-66, D-74, D-65):
1. `AccountState`: remove `environmentMode` and the environment's mode mapping; add `resultsMode: AccountMode | null` (unset). `defaultResultsMode(accounts)`: `'live'` when any active account is live, else `'paper'`.
2. `TradingModeToggle`: kit single `ToggleGroup` labelled "Trading mode" (Paper, Live), bound to `resultsMode`, deselect guarded; one effect sets the default when the list is ready and no mode is chosen. Unset shows "Choose Paper or Live" on each page and no query runs.
3. Performance: `fetchClosedPositionEvents` moves to `performanceMetrics.ts` (taking the ledger call as an argument, so it is unit-tested) and drains every page with the query's abort signal and throws after 100 pages; `closedTradesFromEvents(events, mode)` filters on the payload's `trading_mode` (anything not LIVE is paper); the query is disabled until a mode is chosen; the mode is not in the key; the mode badge stays beside the title; the "Paper Trading" label is removed.
4. Attribution and P&L patterns: the hooks take the mode, send `tradingMode`, key on it and are disabled until it is set; each page mounts the toggle.
5. `AccountPortfolioSelector`: totals per `groupByMode` group through `sumPortfolioTotals`; "across all accounts" is reworded per group; options show the mode word.

**Verification**:
```bash
grep -rn "environmentMode\|getTradingEnvironment({})\|Paper Trading\|across all accounts" services/xstockstrat-ui/src   # only the live-switch read in accountState
# V-UI2 (with Step 47's tests)
```

### Step 47 — test: UI `/insights` on SvelteKit — unit tests and Playwright specs

**Status**: `done`
**Service**: `xstockstrat-ui` (consumer surface: **UI `/insights`**)
**Files**:
- `services/xstockstrat-ui/src/lib/performanceMetrics.test.ts` — modify
- `services/xstockstrat-ui/src/lib/tradingMode.test.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/ledgerEvents.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/attribution.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/pnlPatterns.ts` — modify
- `services/xstockstrat-ui/e2e/fixtures/INVENTORY.md` — modify
- `services/xstockstrat-ui/e2e/mock-backend.ts` — modify
- `services/xstockstrat-ui/e2e/insights/performance.spec.ts` — modify
- `services/xstockstrat-ui/e2e/insights/attribution.spec.ts` — modify
- `services/xstockstrat-ui/e2e/insights/pnl-patterns.spec.ts` — modify
- `services/xstockstrat-ui/e2e/insights/account-portfolio.spec.ts` — modify

**Reviewers**: `xstockstrat-ui` owner — analytics display accuracy

**Codebase Evidence**:
- `E/mock-backend.ts:566-568` (`getTradingEnvironment`), `:631-654` (`queryEvents`: no `trading_mode`, ignores paging), `:1553` (`queryPnLPatterns`), `:1557` (`getAttribution`).
- `E/fixtures/ledgerEvents.ts:94,102,186` (`ClosedPositionRow`, `CLOSED_POSITION_ROWS`, `closedPositionEventWire`); `INVENTORY.md:30,77,78`.
- `E/insights/performance.spec.ts:52-73` (old-rule label); `attribution.spec.ts:72,82-98`; `pnl-patterns.spec.ts:34,47-60`; `account-portfolio.spec.ts` ("Total Equity", "All Accounts").

**Lands with**: `Step 46`

**Covers**: `AC-46, AC-47, AC-56, AC-95, AC-96, AC-97` (and the superseded `AC-32`)

**Instructions**:
1. Fixtures: optional `tradingMode` on `ClosedPositionRow`, one live row (+100), a 501-paper-row builder; moded attribution and pattern answers. Mock backend: `queryEvents` carries `trading_mode` and honours page size and token; `queryPnLPatterns` and `getAttribution` refuse an UNSPECIFIED mode; `getTradingEnvironment` drops the deprecated mode.
2. Coverage table (the title starts with the tag):

| Scenario / clause | File | Test |
|---|---|---|
| AC-46 | `account-portfolio.spec.ts` | home totals show Paper and Live blocks, no cross-mode total |
| AC-47, D-66 | `performance.spec.ts` | opens on Paper with no live account, on Live with an active live account; after registering a live account elsewhere and navigating client-side it opens on Live; a manual choice is kept |
| AC-95 | `performance.spec.ts`, `attribution.spec.ts`, `pnl-patterns.spec.ts` | list loading or failed: nothing preselected, "Choose Paper or Live", no query; choosing by hand runs it |
| AC-96 | `performance.spec.ts` + `performanceMetrics.test.ts` | one mode at a time; 501 events across pages all counted; a faulty token throws, no partial total; absent and UNSPECIFIED payload modes count as paper |
| AC-56 | `attribution.spec.ts` | the request carries the chosen mode; Live shows P&L 100.00 and count 1, Paper 250.00 and count 1; the Paper CSV holds 250.00 and no 350.00 |
| AC-97 | `pnl-patterns.spec.ts` | the request carries the chosen mode |
| unit | `tradingMode.test.ts` | `defaultResultsMode` over active / inactive / no accounts |

3. Grep all of `E/` for `Paper Trading`, `paper-trading-label`, `All Accounts`, `Total Equity`, `getTradingEnvironment` and fix or justify every hit.

**Verification** (coverage threshold: lines, functions, branches and statements ≥ 40 % over `src/lib/**`, enforced by `test:coverage`):
```bash
# V-UI2
grep -rn "paper-trading-label\|Paper Trading" services/xstockstrat-ui   # empty
# CI on the unit PR: ui-e2e green
```

### Step 48 — docs: the UI documents and the two reworded rules

**Status**: `pending`
**Service**: `xstockstrat-ui` (documents and durable rule wording)
**Files**:
- `services/xstockstrat-ui/CLAUDE.md` — modify
- `docs/patterns/ui-ux-governance.md` — modify
- `services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature` — modify
- `services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature` — modify
- `docs/runbooks/live-paper-accounts-rollout.md` — modify

**Reviewers**: `xstockstrat-ui` owner — UI/UX governance; platform lead — durable rule wording (C-16, signed off by the owner, D-69)

**Codebase Evidence**:
- `docs/patterns/ui-ux-governance.md:101` (the deployment badge in the shell contract), `:130` (confirm rule).
- `services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature:23-26` (270 `@AC-3`), `:84-96` (270 `@AC-12`, unchanged); `services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature:60,66-69` (095 `@AC-9`, `@AC-10`).
- `services/xstockstrat-ui/CLAUDE.md` § Layout of `src/`, § Writing a page, § Config Keys Consumed (`trading_state` row).
- `scripts/tests/test_live_paper_docs_wording.py` (reads the operator note and the documents; must stay green).

**TDD**: `N/A` (documents; the wording test of Step 43 is the gate).

**Instructions**:
1. `ui-ux-governance.md:101`: the shell shows the selected account's mode badge, not a deployment badge. UI `CLAUDE.md`: `accountState` owns the selected account's mode, the list status and the two block reasons; a live write asks through `recordForm`'s `confirm`; `/api/auth/me` reports `canTrade`.
2. Reword the two When lines exactly as D-69; change nothing else in either scenario.
3. Operator note: add to its § "Orders and edits on a live account" (prose only; nothing in the "Breaking changes" table) that with no account selected the trader pages show no orders or positions, that an order with no stored mode reads "Mode unknown", and which controls the live switch and the trading role disable (D-72).

**Verification**:
```bash
( cd scripts && uv run pytest tests/test_live_paper_docs_wording.py -q )
node scripts/check-config-wiring.mjs --doc-check
grep -c 'When the trader opens "Place order" on "/trader" and enters a buy 1 "AAPL" market order in the sheet' services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature   # 1
grep -c 'When the trader opens "Place order", submits the ticket in the sheet and clicks Confirm in the "Place live order?" dialog' services/xstockstrat-ui/acceptance/opportunity-live-market-enrichment.feature   # 1
```

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### Deviation: Step 1 — proto: mode, live-switch and block fields; old-rule comments
**Spec said**: "`GetTradingEnvironmentResponse`: mark field 1 `[deprecated = true]`, comment \"always TRADING_MODE_UNSPECIFIED; the mode belongs to the account\""
**Actual**: Step 1 adds `live_trading_enabled = 3` and rewrites the rpc comment, but leaves field 1 and its comment unchanged. The `[deprecated = true]` marker and the new comment land with Steps 4–7, which regenerate the stubs again (`packages/proto/trading/v1/trading.proto` and `packages/proto/gen/**` are added to that unit's files).
**Reason**: with the marker, `golangci-lint` (staticcheck SA1019) fails on `services/xstockstrat-trading/internal/service/trading.go:3185` and `trading_paper_env_test.go:52`, which still use the field until Step 6 rewrites the first and Step 7 deletes the second. Checked in the build container: 2 issues with the marker, 0 without. This was the unverified Step 1 risk of the impl-spec review.
**Disposition**: owner decision 2026-12-24 — "Mark deprecated in unit 2" (not chosen: suppress on two lines; merge units 1 and 2).

### Deviation: Step 6 — service: trading takes the mode from the account (files staged outside the unit's list)
**Spec said**: Steps 4–7 list no proto file and no generated stub.
**Actual**: the unit also stages `packages/proto/trading/v1/trading.proto` (`GetTradingEnvironmentResponse.trading_mode = 1` gains `[deprecated = true]` and the comment "always TRADING_MODE_UNSPECIFIED; the mode belongs to the account") and the regenerated `packages/proto/gen/**`.
**Reason**: the marker was carried out of Step 1 (see the Step 1 deviation above); Step 6 removes the last production use of the field, so the marker can land without a lint failure.
**Disposition**: owner decision 2026-12-24 — "Mark deprecated in unit 2".

### Deviation: Step 6 — offline position recompute for an account that has left the pool
**Spec said**: "`recordOfflineOrder` (`:824`) and `recomputeAndEmitOfflinePositions` (`:1087`) stamp the offline account's own mode"
**Actual**: the recompute takes the mode from the pool entry and, when the account is not pooled, from the stored record (`storedAccountMode`, one `GetBrokerAccount` read on that path only). With neither it returns an error and publishes nothing.
**Reason**: `ConfirmOrder` and `SnapshotOfflinePositions` do not require a pooled account, and a deregistered account leaves the pool. The environment no longer supplies a mode, so the pool alone would have made every later confirm on a deregistered offline account fail with "positions not published". The stored `is_paper` is the account's mode (D-1); the pool is a copy of it.
**Disposition**: in-scope detail of instruction 9, recorded per P-03; reported to the owner in the unit's progress update. No extra read on the pooled (common) path.

### Deviation: Steps 4–7 — interim red of the wiring test before the stored-set commit
**Spec said**: "Until that second commit, `check-config-wiring.mjs --final` reports `STALE-STORED` … and `scripts/tests/test_config_wiring_stored.py:39-43` is red: that is expected and is the only allowed red."
**Actual**: before the stored-set commit `--final` also prints `…059_trading_broker_paper_per_environment.up.sql:trading/broker.paper:seeded-unread`, and three cases of `scripts/config-wiring.test.mjs` are red (`baseline 1`, `baseline 2`, `dead 3`; 72 of 75 pass).
**Reason**: all four come from the same stale file. The finding is derived from the rows of `scripts/config-wiring-stored.json` (`check-config-wiring.mjs:597-618`), which still hold the two `broker.paper` rows that migration 066 deletes; the three cases run `--final` or compare the file's `inputs_sha256`.
**Disposition**: same cause and same cure as the spec's allowed red — cleared by the CI-artifact second commit; re-checked there.

### Deviation: Step 9 — test: role gate, alert labels, live-registration record (where the gate tests run)
**Spec said**: "in `trading_owner_scope_test.go`, for each of the four RPCs, a live account with scope 4 is `PermissionDenied` and with scope 8 passes the gate (AC-115); cancel, deregister, list and a paper order succeed with scope 0 (AC-116)"
**Actual**: over the real gRPC wire in `trading_owner_scope_test.go` (`TestTradingScope_OnTheWire_AC115_AC116`): register, credential update and replace with scope 1, 4 and 8; list and deregister with scope 0; a cancel with scope 0 that reaches the offline-order rule (so no scope gate stopped it). `PlaceOrder` on a live account (scopes "", 1, 4, abc refused; 8 and 12 pass; ALPACA, IBKR, OFFLINE), a successful cancel on a live account and a successful paper order run in `trading_account_mode_test.go`. Their context is built by the production `middleware.UnaryServerInterceptor` from incoming `x-user-id` / `x-access-scope` request metadata (`headerCtx`), not seeded.
**Reason**: those three calls need a pooled broker account. The wire harness builds its service with `NewOwnerScopeTestService` (`export_test.go:12`), which leaves the broker pool nil, and `export_test.go` is not in the step's files; its header says to keep it to its two exports. An in-package test cannot import the handler (import cycle).
**Disposition**: recorded per P-03 and reported to the owner in the unit's progress update; no production behaviour differs. Guard-by-guard check: with only the `PlaceOrder` guard removed `TestPlaceOrder_LiveAccountNeedsTradingScope_AC115` fails; `ReplaceOrder` → `TestReplaceOrder_LiveNeedsTradingScope_AC115` and the wire test; register → `TestLiveAccountChangesNeedTradingScope_AC115` and the wire test; credential update → the same two.

### Deviation: Step 11 — test: nil-client live accounts, gated RPCs, boot parsing (a test file outside the step's list)
**Spec said**: the step's files are `trading_live_switch_test.go`, `config_test.go`, `trading_account_mode_test.go`, `trading_owner_scope_test.go` and `trading_resume_account_test.go`; "a file found [by the grep] and not listed above is added to the staged list and recorded as a deviation (P-03)".
**Actual**: `services/xstockstrat-trading/internal/service/trading_offline_test.go` is staged too. Three fixture records in it (`:664` inside `newSnapshotTestService`, `:1157` and `:1486` — the offline account `acc-1` twice and the Alpaca account `broker-1`) now state `IsPaper: true`. The spec's grep does not find this file; the failing tests did.
**Reason**: those records never stated a mode, so since Step 6 they read as live accounts, while the orders the same tests place on them are stamped PAPER. Step 10's switch refuses snapshot and confirm on a live account when live trading is off, which produced 28 failures in the snapshot and confirm tests. None of them tests a live rule, so the fixture states the mode it always meant instead of the harness turning the switch on.
**Disposition**: fixed under the owner's standing rule for a unit that breaks a test outside its file list (smallest fix on the broken lines, logged, reported in the next progress update). No test assertion in that file changed.

### Deviation: Step 11 — test: nil-client live accounts, gated RPCs, boot parsing (the wire harness runs with the switch off)
**Spec said**: "`trading_owner_scope_test.go` — modify (switch on in its live harnesses)".
**Actual**: the wire test `TestTradingScope_OnTheWire_AC115_AC116` runs with the switch off. Its scope-8 cases now expect `FailedPrecondition` "live trading is not enabled on this deployment" (they expected the next refusal after the role gate before); the scope-1 and scope-4 cases are unchanged (`PermissionDenied`). The test is tagged `@AC-117` as well: over the real interceptor chain it shows the role is checked before the switch.
**Reason**: the wire harness builds its service with `NewOwnerScopeTestService` (`export_test.go:12`), which sets no config, and `export_test.go` is not in the step's file list. `liveTradingEnabled()` reads a missing config as off (fail closed), so that harness cannot turn the switch on without a change to `export_test.go`.
**Disposition**: recorded per P-03 and reported to the owner. Every live call with the switch on is covered in-package (`trading_account_mode_test.go`, whose two harness builders `registrationSvc` and `orderSvc` now set `LiveTradingEnabled: true`, and `TestResumeAccountSvc_HappyPath`). With only the register or the credential-update switch gate removed, the wire test fails.

### Deviation: Step 12 — migration: config migration, part 2 (catalog row for the new key; interim wiring findings)
**Spec said**: "add one row for `trading.reconciliation.unreachable_ticks`" to `scripts/config-heal/catalog.tsv`, and "If `check-config-wiring.mjs --final` is clean without the new row, do not add it and record that in the Deviation Log"; "before the stored-set commit the only finding is STALE-STORED".
**Actual**: the first commit deletes the retired row and adds no row for the new key. Before the stored-set commit `--final` exits 1 with three lines, not one: `STALE-STORED`, `seeded-unread` for `trading/reconciliation.systemic_threshold_pct` (its stored rows still come from `041`) and `read-unseeded` for `reconciliation.unreachable_ticks` (its seed is not in the stored set yet).
**Reason**: whether the new key needs a catalog row can only be read from `--final` once CI has regenerated `scripts/config-wiring-stored.json`; no key seeded after `041` has a row. The two extra lines are the same stale stored set seen from both keys, as in unit {4–7}.
**Disposition**: the stored-set commit of this unit runs `--final` again; the row is added only if that run names the missing row. The result is recorded in context.md under the stored-set entry.

### Deviation: Step 13 — test: config migration shape test, part 2 (`seedRows` cannot read a two-statement file)
**Spec said**: "use `splitStatements` and `seedRows` directly".
**Actual**: the new cases use `splitStatements` and a helper local to the test file, `seedTuples(insert, row)`. The file's existing down case (the `broker.paper` restore) now calls the same helper in place of its own copy of those lines; what it asserts is unchanged.
**Reason**: `seedRows` (`migrationSql.ts:68`) reads its statement through `onlyStatement`, which fails on a file with more than one statement. `migrationSql.ts` is not in the step's file list, and a second copy of the tuple check in one file would break the DRY guard rail.
**Disposition**: recorded per P-03 and reported to the owner. No assertion was weakened.

### Deviation: Step 14 — service: broker failure typing, per-account block, escalation removed (where the tick counts are read)
**Spec said**: "`StartReconciliationPoller` reads `reconciliation.unreachable_ticks` (default 10) on every tick, beside `grace_ticks`."
**Actual**: both reads sit in a new three-line method `reconcileOnce(ctx)`, which `StartReconciliationPoller` calls once per tick and which calls `reconcileTick`. There is still one reader of each key.
**Reason**: Step 15 instruction 8 requires a test that drives "the function `StartReconciliationPoller` uses each tick, not a parameter"; the poller's loop itself only returns when its context ends, so the read needed a callable seam.
**Disposition**: recorded per P-03. `scripts/config-heal/catalog.tsv` still names `StartReconciliationPoller` as the reader of `reconciliation.grace_ticks`; `check-config-wiring.mjs` reports no finding for it and the row is left as it is.

### Deviation: Step 14 — service: broker failure typing, per-account block, escalation removed (`otel.go` alignment)
**Spec said**: "`telemetry/otel.go` — modify (delete the escalation counter)".
**Actual**: beside the deleted counter and `RecordEscalationSystemic`, the five counter declarations that stay in the same `var` block are re-aligned.
**Reason**: the deleted name was the longest in the block, so `gofmt -l` flagged the file.
**Disposition**: formatting of the block the step itself changed (the lint exception of /sdd-execute). No name, type or value changed.

### Deviation: Step 15 — test: block boundaries, classification, mapper parity, escalation gone (two test lines outside the step's list)
**Spec said**: the step's files are the twelve listed; "Update the production call and the 35 test calls in the same commit".
**Actual**: two more test files each have one line changed: `trading_live_switch_test.go` (`svc.reconcileTick(context.Background(), 1, 10)`) and `trading_account_mode_test.go` (`recordToProtoAccount(rec, false).IsPaper`).
**Reason**: Step 14 changes the signatures of `reconcileTick` and `recordToProtoAccount`; both lines stopped compiling. Both files were written by units {10,11} and {4–7}, after the spec's count of call sites.
**Disposition**: fixed under the owner's standing rule for a unit that breaks a test outside its file list (smallest fix on the broken lines, logged, reported in the next progress update). No assertion changed.

### Deviation: Step 16 — service: an edited order stays linked to its broker order; stop-order guard (a refused cancel of a partly filled order records the fill first)
**Spec said**: instruction 5 — "… → `finishedBrokerStatus` (`filled`, `expired`, `rejected`: unchanged, stored "not canceled") → every other status: *release*."
**Actual**: when the re-read status is raw `partially_filled`, the cancel path first applies the broker status as it did before this feature (the fill is recorded and `order.partially_filled` is emitted), then releases the cancel intent and answers `Unavailable` "cancel again". Every other status in that branch is released without a status change, as the spec says.
**Reason**: a plain release drops durable rule `@AC-10 @feature-251` (`services/xstockstrat-trading/acceptance/fix-getpnl-source-service.feature`), whose `partially_filled` row requires the fill found on the not-cancelable path to be emitted with side, source and fees. Recon and D-54 had classed that rule PRESERVE ("Durable rules: none change"); the conflict showed when `TestFillEmit251_AC10_CarriesSideSourceAndFees` failed against the spec's branch order.
**Disposition**: owner decision of 2026-12-24, "Record fill, then retry" (context.md, Step 16 entry; P-04). The rule's outcome holds for both of its rows; only the answer of that cancel changes, from "not canceled" to "cancel again". Pinned by `TestCancelOrder_RefusedPartlyFilledRecordsTheFillThenRetries_F390`.

### Deviation: Step 16 — service: an edited order stays linked to its broker order; stop-order guard (the verification grep's spacing)
**Spec said**: verification `grep -n "limit_price = EXCLUDED.limit_price\|time_in_force = EXCLUDED.time_in_force" …/trading_repo.go`.
**Actual**: the four new lines are aligned with the nine that were there (`limit_price       = EXCLUDED.limit_price,`), so the literal grep matches nothing; the check was run as `grep -nE "limit_price += EXCLUDED.limit_price|time_in_force += EXCLUDED.time_in_force"` and matches both lines.
**Reason**: the existing `ON CONFLICT` set is column-aligned; single-space lines would be the only unaligned ones in the statement.
**Disposition**: recorded per P-03. The column list itself is pinned by `fullUpdateSet` in `trading_repo_test.go`, which tolerates any spacing.

### Deviation: Step 17 — test: edit link, cancel link, refused edits, stop-order guard (a test file outside the step's list)
**Spec said**: the step's files are the nine listed.
**Actual**: `services/xstockstrat-trading/internal/service/trading_fill_side_test.go` is changed too: each row of `TestFillEmit251_AC10_CarriesSideSourceAndFees` names the answer it expects from the cancel (`filled` → OK, `partially_filled` → `Unavailable`), and the file imports `codes` and `grpcstatus` for that.
**Reason**: Step 16 changes the answer of a refused cancel whose re-read is `partially_filled`; the test asserted "no error" for both rows. What it asserts about the fill event (side, source, fees) is unchanged.
**Disposition**: fixed under the owner's decision above and the standing rule for a unit that breaks a test outside its file list; reported in the next progress update.

### Deviation: Step 17 — test: edit link, cancel link, refused edits, stop-order guard (the service-layer half of AC-144)
**Spec said**: instruction 8 — "The same scenario is asserted at the service layer with the in-memory repo fake so the container run covers it."
**Actual**: `TestReplaceOrder_EditedValuesAreWritten_F390_AC144` puts a recording database (`upsertArgsDB`, embedding the existing `execOnlyDB`) under the real `repository.TradingRepo` and asserts the bind arguments of the edit's `INSERT INTO trading.orders … ON CONFLICT` write: broker order id "b-2", quantity 7, limit price 99.5, time in force "gtc".
**Reason**: `TradingService.repo` is the concrete `*repository.TradingRepo`; the package has no in-memory fake of it, only fakes of the database underneath (`execOnlyDB`, `ctxCapturingDB`). The reload itself needs PostgreSQL and is the CI-only `trading_repo_edit_dbtest_test.go`.
**Disposition**: recorded per P-03. Together with `fullUpdateSet` (the columns the conflict branch updates) the container run covers both halves of the write; CI covers the reload.

### Deviation: Step 20 — test: history filter, registration sync, tolerance (a test file outside the step's list)
**Spec said**: the step's files are `trading_register_sync_test.go` (new) and `trading_reconciliation_test.go`.
**Actual**: `services/xstockstrat-trading/internal/service/trading_account_mode_test.go` is changed too. Three tests that register an Alpaca account through the swapped HTTP transport (`TestRegisterBrokerAccount_ModeComesFromTheRequest_AC1_AC2_AC8_AC18`, `TestPlaceOrder_GoesToTheAccountsHost_AC120_AC8`, `TestRegisterLiveAccount_LeavesARecordAndTellsTheOwner_AC134`) now wait for the registration sync's positions read (`awaitFirstSync`) before they end; two of them swap `refuseBrokerHTTP` for the recording wire `syncWire`, which refuses every request the same way.
**Reason**: Step 19's detached first sync outlived those tests. The race detector reported its read of `http.DefaultTransport` against the test cleanup that restores it, and after the restore the sync could have sent a real request to Alpaca's host. This is the effect the impl-spec review item on Step 19 asked about; its guess (a missing portfolio client) did not apply, because the sync writes ledger events and calls no portfolio client.
**Disposition**: fixed under the owner's standing rule for a unit that breaks a test outside its file list; what the three tests assert is unchanged. Reported in the next progress update.

### Deviation: Step 20 — test: history filter, registration sync, tolerance (tests beyond the step's list)
**Spec said**: instructions 1–2 name the scenarios AC-149..AC-156 and AC-158 and the three "no sync" cases.
**Actual**: three additions. (1) `TestBrokerPool_CarriesTheRegistrationTime_F390` asserts `registeredAt` on the pool entry after boot, after boot of a live account with live trading off, after registration and after a credential update. (2) `TestIgnorableUnmatchedOrder_NeedsBothTimes_F390` calls the predicate with a missing creation time and with a missing registration time. (3) AC-152 reads its orders through the real Alpaca adapter over the fake transport and has a third, dated row that must not halt.
**Reason**: Step 19's instruction 1 (the build sites) and the "both non-zero" half of instruction 2 had no scenario; without (1) and (2) removing either leaves every listed test green. AC-152's values (`""`, `"not-a-date"`) are wire values, which only the adapter turns into a missing time; the dated row shows the same wire is ignored once the time parses.
**Disposition**: recorded per P-03; tests only, inside the step's two files.

### Deviation: Step 21 — service: trading handler returns `Unavailable` and resume codes to the client (shape of the pass-through test)
**Spec said**: one test that a resume refusal with `FailedPrecondition` and a cancel answer with `Unavailable` keep their code and message through the handler, through an exported-for-test seam in `export_test.go` when `TradingHandler` holds the concrete `*service.TradingService`.
**Actual**: no `export_test.go`. `TestResumeAccount_RefusalKeepsItsCode` calls the real handler and its gRPC adapter over an empty `service.TradingService`; the refusal it gets is the admin-scope one (`PermissionDenied`), not `FailedPrecondition`. `TestServiceStatus_KeepsCodeAndMessageThroughBothMappers` passes a service status with the cancel message through `connectCodeFromErr` and `toGRPCError` in the order a handler method and its adapter apply them, for all five codes. `FailedPrecondition` itself is a row of both mapper tables.
**Reason**: `TradingHandler` holds the concrete service, and the handler package cannot set the service's unexported fields, so a seam in the handler package cannot make the service answer `FailedPrecondition` (a halted live account with live trading off) or `Unavailable` (a broker refusal). The admin-scope refusal is the one refusal the service gives before it reads any state. The other route is a test in the `service_test` package (as `trading_owner_scope_test.go` does), a file outside this step's list.
**Disposition**: recorded per P-03; tests only, inside the step's two files. The red run shows the resume refusal arriving as `Internal` before the change.

### Deviation: Step 23 — test: watchdog stopgap (a listed file not changed, one test beyond the list)
**Spec said**: the step modifies `trading_flatten_rejection_test.go` and `trading_bracket_test.go` and creates `trading_watchdog_restart_test.go`; instructions 1–5 name AC-128..AC-133.
**Actual**: `trading_flatten_rejection_test.go` is not changed. One test is added beyond the list: `TestBracketWatchdog_UnsentBracketAlertIsLoggedNotRetried_F390` (a bracket alert that cannot be sent is tried once and logged at ERROR with the account id and the entry order id).
**Reason**: the existing `haltAccount` and `flattenAndHalt` test calls do not read a return value, so the new `bool` needs no change there. Step 22 instruction 3's last sentence had no scenario; without the added test the ERROR log could be removed, or the alert retried, with every listed test green.
**Disposition**: recorded per P-03; tests only.

### Deviation: Step 26 — test: config denies every internal-caller write (one listed file unchanged; one case added)
**Spec said**: `setConfigAuthz.test.ts` — modify (cases at `:174`, `:282-285` "use the grant"); "an admin write of `trading_state` still succeeds".
**Actual**: `setConfigAuthz.test.ts` is not changed. `internalCallerSetConfig.test.ts` gains one case, "an admin still writes trading_state, attributed to the admin"; the former "@AC-2 accepts" case is now the denial and also carries `390 @AC-51`. The second half of the `@AC-1 (319)` case (the same request from the trading leaf) now asserts a denial instead of a success.
**Reason**: the two `setConfigAuthz.test.ts` cases name the poller identity but already assert a denial that does not depend on the grant (a write of `ACTIVE`; an admin scope with no `x-user-id`). They pass before and after Step 25. No existing case wrote `trading_state` as an admin, so the "still succeeds" half needed a new one.
**Disposition**: recorded per P-03; tests only, inside the step's file list.

### Deviation: Step 27 — service: portfolio reads never span both modes (one more scope read; two declarations the step does not name)
**Spec said**: instruction 5 — "`AccountBalance` gains the stored mode; `GetAccountBalance`, `ListAccountBalancesByUser` and the offline-account listing select and return it"; instruction 9 — the drawdown text names the mode; instruction 10 — "no extra query between read and sum".
**Actual**: (a) `ListOfflineAccountIdsByUser` keeps its name and now returns `[]OfflineAccount` (a new type: account id + stored mode). (b) `AccountDrawdown` gains `TradingMode`, set from the mode `GetAccountDrawdowns` was asked for; the drawdown text prints that. (c) `GetPortfolio` with an `account_id` now also runs the offline-account listing (before, only the no-account branch did), so one more query per account-scoped read. All scope reads still happen before the mode check and the sum; nothing is re-read between them.
**Reason**: (a) the name is cited in `services/xstockstrat-portfolio/CLAUDE.md` and in a promoted acceptance scenario of feature 294; a rename would leave both stale and they are outside this unit. (b) the label has to come from somewhere the pure `evaluateDrawdowns` can read without a new parameter at its four test call sites. (c) the stored mode of an offline account lives only in its `offline_account_realized` row, and instruction 2 needs it to refuse a contradicting mode.
**Disposition**: recorded per P-03; inside the step's three files.

### Deviation: Step 28 — test: portfolio mode isolation and alert texts (one file beyond the list; tests beyond the list)
**Spec said**: seven test files; one test per scenario; instruction 6 — a mode-tagged balance row used by two test files goes to `P/internal/testdata/`.
**Actual**: (a) `services/xstockstrat-portfolio/internal/testdata/balances.go` is created (the column lists of the three reads that now return the mode, and the offline-listing SQL matcher; used by four test files). It is named by instruction 6 but not in `**Files**`. (b) `portfolio_mode_scope_test.go` has 16 tests: the eleven scenarios plus a failed scope read is an error, rows stored with no mode are answered alone, `ListPortfolios` carries each account's mode (all accounts, one account), and the `enrichRisk` regression. (c) `portfolio_repo_test.go` checks the stored mode on five reads, not only the position scan. (d) AC-22 is checked at the service (two offline accounts through `GetPortfolio`, fills through `GetPnL`); its `/trader` panel half belongs to the UI steps.
**Reason**: 31 mutations of the step-27 code were run; the extra tests are the ones that catch the mutants the listed scenarios do not.
**Disposition**: recorded per P-03; tests and test data only.

### Deviation: Step 31 — test: analysis mode filter (one file beyond the list; one test beyond the list; the real-database red)
**Spec said**: four test files; instruction 5 — a row builder needed by both test files goes to `tests/conftest.py`; TDD red-green for every test.
**Actual**: (a) `services/xstockstrat-analysis/tests/conftest.py` is modified: the two stored mode names, the two refused request values and `rows_of_mode` (what a mode-filtered fake returns), used by three test files. It is named by instruction 5 but not in `**Files**`. (b) `test_get_attribution.py` has one test beyond the listed cases: the attribution repository binds the mode as typed text (the same check the samples repository already had). (c) `test_pnl_mode_filter_real_pg.py` skips where there are no PostgreSQL binaries, so neither its red nor its green was run in the build container. Its red is inferred: the two repository SQL tests make the same calls and fail on the old code with `got an unexpected keyword argument 'trading_mode'`. Its green is the CI job of the unit's PR. (d) AC-56 is checked at the service (the mode control and CSV of `/insights/attribution` belong to the UI steps).
**Reason**: (a) C-13. (b) one of 14 mutations (the mode predicate dropped from the attribution query) is caught only by it outside CI. (c) no database is started to verify a step.
**Disposition**: recorded per P-03 and P-06; tests and test data only.

### Deviation: Step 33 — test: agent tools (one listed file not changed; where the scenarios are tested)
**Spec said**: five test files, among them `tests/test_position_tools.py` (`:148`, `:197-208` "`record_order` paths").
**Actual**: (a) `test_position_tools.py` is not changed: it has no `record_order` call (the cited lines are `get_positions` and `list_positions` tests) and passes unchanged. (b) AC-110 and AC-141 are in `test_offline_client.py` and AC-88 and AC-118 in `test_broker_account_client.py`, driven through the tool and the real client against a stubbed trading service, so the assertion is on `PlaceOrder` / the request metadata itself. (c) The AC-88 test and the "older errors win" cases pass on the old code as well (Step 3 already pinned `broker_unreachable`; the older errors already came first): they guard, they were not red.
**Reason**: (a) nothing in that file exercises the changed code. (b) "no PlaceOrder call is made" cannot be asserted with the client function patched out.
**Disposition**: recorded per P-03; tests only.

### Deviation: Step 34 — service: UI `/trader` per-account mode (form rule; which Cancel is disabled; files beyond the list)
**Spec said**: (a) instruction 6: the registration form's "submit is disabled until one is chosen". (b) instruction 7: "replace, cancel-confirm for offline orders, snapshot, 'Edit keys' and Resume are disabled on live rows while the switch is off or unknown". (c) a file list without `BrokerUnreachableBadge.tsx`, `OrderBook.tsx` and `hooks/useLiveStrategies.ts`.
**Actual**: (a) submit stays enabled; submitting with no mode shows "Choose paper or live" and sends nothing. (b) Read as: on a live order, "Save changes" in the edit sheet and "Confirm fill" on an offline record are disabled, and Cancel is disabled on a live **offline** record only. Cancel on a live broker order stays enabled (the server refuses it with its own message while the switch is off). The Edit menu item still opens the sheet, where the reason is shown. The UI has no snapshot control (agent tool only), so nothing to disable. (c) `BrokerUnreachableBadge.tsx` is new (one label and test id for the selector and the rows); `OrderBook.tsx` drops its `mode` prop and reads the selected account's mode, because `trader/page.tsx` no longer has a mode to pass; `useLiveStrategies.ts` gains `useCanTrade` beside `useIsAdmin` (the same `/api/auth/me` query). Other visible changes inside listed files: the portfolio page's first tile is "Equity" (was "Combined equity"); the "All accounts" card of the portfolio panel is one card per mode; the order page's "Mode" field shows a dash for an unknown mode (was PAPER).
**Reason**: (a) `@AC-11` requires the error text, which a disabled submit can never show; the acceptance file governs (C-15). (b) the sentence does not say whether Cancel covers broker orders; Cancel is the operator's de-risk tool and an unknown switch state must not hide it. (c) each is the smallest change that keeps the tree compiling and the label in one place (DRY guard rail).
**Disposition**: recorded per P-03; (b) reported to the owner as an interpretation.

### Deviation: Step 35 — test: UI `/trader` tests (four listed files not changed; three files beyond the list; guard tests not red)
**Spec said**: modify `e2e/mock-backend.ts`, `account-resume.spec.ts`, `offline-accounts.spec.ts` and `orders.spec.ts`; "the mock backend's environment handler takes `liveTradingEnabled` per test"; a file list without `e2e/helpers/tradingMock.ts`, `e2e/alert-bell.spec.ts` and `e2e/trader/offline-pnl.spec.ts`.
**Actual**: (a) those four files are unchanged and pass. The live switch, the accounts list and request counting are set per test with `page.route` in the new `e2e/helpers/tradingMock.ts` (`stubLiveSwitch` on / off / failing, `stubAccounts`, `captureRpc`). (b) `alert-bell.spec.ts` (named by instruction 7) and `offline-pnl.spec.ts` are updated: the header badge and the "All accounts" card they asserted are gone. (c) `@AC-3` and `@AC-12` of feature 270 in `order-form.spec.ts` now test an unreadable accounts list: nothing is sent and no mode badge shows. (d) Not red against the old source: `@AC-91` (paper), both `@AC-125` cases and the six rewritten feature-270 cases.
**Reason**: (a) the shared mock backend is one process for all workers and cannot hold per-test state; `page.route` is this suite's idiom for that. (b) standing authorization: the smallest fix on the lines this unit broke. (c) recon marks both rules CHANGE: the mode now comes from the account. (d) they assert behaviour the old code already had (no dialog; nothing shown when nothing is known).
**Disposition**: recorded per P-03; tests only.

### Deviation: Step 36 — service: UI `/insights` one Paper/Live control (label; latched default; page cap; home cards)
**Spec said**: (a) instruction 3: "the label names the selected mode". (b) instruction 1: "Default: Live when any *active* account is live, else Paper". (c) instruction 3: "every page is read through the ledger's page token". (d) instruction 5: "totals are grouped by `Portfolio.tradingMode`". (e) `src/app/insights/page.tsx` — "modify (only if the home totals are summed there and not in the selector)".
**Actual**: (a) the dashboard's yellow "Paper Trading" text (`data-testid="paper-trading-label"`) is removed; the selected mode is shown by the shared mode badge in the header and by the control itself. (b) the default is taken once, from the first accounts list that loads; a later poll or a later registration does not move a page the user is reading, and a choice made by hand is never replaced. (c) the read stops with an error after 100 pages of 500 events (50,000 closes) instead of showing a partial total. (d) "All Accounts" is one card per mode group (Paper, Live, "Mode unknown"), each titled with the group; with no portfolios no card is drawn (was an "All Accounts" card showing $0.00), and the positions line reads "N positions" (was "N positions across all accounts"). (e) `page.tsx` is unchanged: the totals are summed in the selector. `TradingModeToggle.tsx` also exports the default rule (`useInsightsMode`) and the no-selection state (`TradingModePrompt`), so the three pages share one copy of each.
**Reason**: (a) one way to show a mode across the UI (Step 34's badge) instead of a second, differently styled label; recon marks feature 031's `AC-9`/`AC-10` label rules CHANGE. (b) the instruction does not say when the default is re-evaluated; a control that flips under the reader would show a different book without a click. (c) an unbounded loop on a faulty page token would never end, and a silent cut-off would show a wrong total as if it were complete. (d) a single card can only show one total; the instruction forbids the cross-mode one.
**Disposition**: recorded per P-03; (a)–(d) reported to the owner. The durable text of the two feature-031 label rules changes in Step 42.

### Deviation: Step 37 — test: UI `/insights` tests (two files beyond the list; where the per-mode answers come from)
**Spec said**: a file list without `e2e/fixtures/accounts.ts` and `e2e/helpers/tradingMock.ts`; instruction 1: closed-position events "enough of them to span two ledger pages; mode-keyed attribution and P&L-pattern responses in the mock backend".
**Actual**: (a) `e2e/fixtures/accounts.ts` gains `BROKER_ACCOUNT_LIVE_INACTIVE` (the `@AC-47` case: a live account that is not active). `e2e/helpers/tradingMock.ts` gains `stubAccountsOutage` (accounts list failed / never answered, for `@AC-95`), `watchRpc` (records request bodies and lets the call through) and the `analysisRpc` / `ledgerRpc` route globs. (b) the shared mock backend answers attribution and P&L patterns by the request's mode and rejects a request without one (`InvalidArgument`), but it does not page the ledger: the two-page case (`@AC-96`) and the exact per-mode values of `@AC-56` / `@AC-97` are served per test with `page.route` from the same fixtures (`closedPositionPagesWire`, `NEWSLETTER_A_ATTRIBUTION`, `PNL_PATTERNS_RSI_14`).
**Reason**: (a) C-12 puts account literals in the fixture file, and the outage and request-recording helpers are shared by three specs (DRY guard rail). (b) the mock backend is one process for the whole run and holds no per-test state; a 502-event default would slow every other dashboard test.
**Disposition**: recorded per P-03; no behaviour difference.

### Deviation: Step 39 — test: release builder, deploy guard, render and workflow order (full scripts run in the build container)
**Spec said**: V-SCRIPTS: `( cd scripts && uv run --no-sync pytest && … )` passes.
**Actual**: in the build container the full run is 738 passed and 3 errors: the three `test_manage_users_real_pg.py` cases need PostgreSQL binaries, which the container does not have. The step's own three files pass (189), and `ruff check` / `ruff format --check` pass.
**Reason**: no database is installed or started to verify a step (HARD CONSTRAINT); those three tests are untouched by this unit.
**Disposition**: the `scripts-python` CI job installs PostgreSQL and runs the full suite on the unit's PR.

### Deviation: Step 40 — config: compose files, render assertions, deploy workflow, CI path filters (projection keeps a flag; one more filter line)
**Spec said**: (a) instruction 2: "add `LIVE_TRADING_ENABLED` to the projection at `:23` and remove `TRADING_MODE` from it … a check that no service carries `TRADING_MODE`". (b) instruction 5: "the `homelab` filter gains `services/xstockstrat-trading/internal/config/config.go` (the guard test's input) and `docker-compose.yml`"; "the filter that runs the wording test of Step 43 gains the documents it reads".
**Actual**: (a) the projection no longer carries the value of `TRADING_MODE`; it carries one boolean, `legacy_mode` (is the variable present), which the new check reports as `legacy-trading-mode:<service>`. The `live-trading:<service>` check covers every service of the render, `db-migrator` included. (b) `config.go` is added to the `scripts` filter as well as the `homelab` one. The Step 43 part is left to Step 43, whose own file list has `ci.yml`.
**Reason**: (a) the oracle only sees what the projection keeps, so a check on `TRADING_MODE` needs something there; a presence flag keeps the value out, as the file's header requires. (b) the guard's own tests (`test_check_live_trading_gate.py`, which checks this repository's commit) run in `scripts-python`, selected by the `scripts` filter; `homelab-render` runs only `test_homelab_release_env.py`, so the `homelab` line alone would not rerun them when `config.go` changes. Filters only; no job logic changed.
**Disposition**: recorded per P-03; no behaviour difference from the design.

### Deviation: Step 41 — docs: FR-9 corrections and the operator note (the registered-keys log is append-only)
**Spec said**: file list: "`docs/patterns/config-governance.md` — modify (`:9,10,42,140,149,302,308-318,937,966,1073,1079-1086,1134`)"; instruction 3: "the global key table and the registered-keys log gain feature 390's rows".
**Actual**: lines 10 and 140 and the author-sentinel paragraph are corrected, and the log gains a feature 390 entry (two keys retired, one seeded) that names what it supersedes. The older entries (feature 321 `broker.paper`, feature 102 `systemic_threshold_pct` and the platform-wide escalation, feature 147 "paper/live now derived from environment") are not rewritten. The global key table gets no row: neither retired key and not the new one is a `platform` key, and its `platform.trading_state` row states nothing about the mode.
**Reason**: the log's own rule ("Append-only log … Don't edit past entries; superseding a key's behavior gets a new entry, not a rewrite of the old one") and its precedent (the feature 321 entry: "this supersedes the … wording of the feature-249 and feature-101 entries, which stay unedited").
**Disposition**: the wording test allowlists the one surviving phrase (`docs/patterns/config-governance.md`, "derived from environment", exactly once) and fails if it appears a second time or disappears. Reported to the owner, who may prefer the old entries rewritten.

### Deviation: Step 42 — docs: durable business-rule suites (one verification grep cannot be empty)
**Spec said**: Verification: `grep -rn "trading-reconciliation-poller" services/xstockstrat-config/acceptance | grep -vi "no \|denied\|not "` prints nothing.
**Actual**: it prints three lines: `fix-config-audit-author-spoof.feature:46` (an Examples row of `@AC-3 @feature-241`: a caller with the header and no user id is `INVALID_ARGUMENT`, still true), `fix-config-keys-contract.feature:38` (`@AC-5 @feature-296`, retired by its own file header since feature 306) and `:82` (an Examples row of `@AC-17 @feature-296`: who had written a row before a rename, a fact about stored data).
**Reason**: none of the three is in the signed-off list, and none states that the poller holds a grant today; rewriting them would be a C-16 CHANGE without the owner's sign-off.
**Disposition**: left as they are and reported to the owner.

### Deviation: Steps 34–37 — UI `/trader` and `/insights` (superseded by feature 391's rewrite of the UI)
**Spec said**: Steps 34–37 change the Next.js UI (`src/app/**`, `src/components/**`, `src/context/AccountContext.tsx`, `src/hooks/**`, `e2e/**`).
**Actual**: the four steps were built, tested and merged on the feature branch (units 17 and 18). Feature 391 then replaced the UI with a SvelteKit application on `main-dev`, deleting 30 of the files those steps changed. The merge of `main-dev` takes 391's UI as it is, so none of Steps 34–37's source or test changes is in the tree any more; only their rule-suite changes (Step 42) remain.
**Reason**: `main-dev` moved under the feature; the owner chose "Port inside 390" (context.md, 2026-12-24).
**Disposition**: the four steps keep `done` as the record of the Next.js work. New steps, numbered from 44, redo the same acceptance scenarios on the SvelteKit UI after a recon and one design round; the feature returns to `in-progress` until they land.

### Deviation: Step 45 — test: UI `/trader` on SvelteKit (Playwright ran in the build container)
**Spec said**: instruction 6: "Playwright does not run in the build container; for each new spec record the assertion that fails on the tip (by reading the page it targets) and then the green CI run of the unit PR".
**Actual**: Chromium was installed in the build container (`playwright install --with-deps chromium`), so red and green are both real runs: the eight changed or new trader specs against the old pages (62 failed, 71 passed), then the whole `chromium` and `no-js` projects against the new ones (all passed). CI still runs all three projects on the unit's PR.
**Reason**: a run is better evidence than a reading; the container is deleted at the end of the rollout.
**Disposition**: recorded per P-03; no change to what is delivered.

### Deviation: Step 46 — service: UI `/insights` on SvelteKit (the copied CSV writes P&L with two decimals)
**Spec said**: the step does not mention the CSV's number format; `@AC-56` says "the copied CSV contains 250.00 and does not contain 350.00".
**Actual**: `attribution/+page.svelte` writes the total P&L column with two decimals, as the table shows it. It wrote the raw number before ("250").
**Reason**: the scenario cannot hold otherwise.
**Disposition**: recorded per P-03 and reported to the owner; the other CSV columns are unchanged.
