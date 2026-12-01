# Context Log: fix-trading-broker-accounts

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-30 (/sdd-triage)

- Bug reported via defect report `docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`: trading.broker_accounts rows with user_id = '' need cleanup
- Severity: SEV-3 (Severity field; single SEV token in report)
- Config-only fix possible: no → not Track B; SEV-3 → routed to SDD path (Track C)
- Created: feature.md, product-spec.md, acceptance.feature (regression scenario), context.md
- Report sidecar stamped `triaged` / `ref: feature:379-fix-trading-broker-accounts`
- Affected services (from report): xstockstrat-trading
- Root cause hypothesis: see product-spec.md § Root Cause Hypothesis (from report)
- Recommended design depth: full → `/sdd-design fix-trading-broker-accounts` (rationale: escalate signal: the candidate fix is a DB data migration (`trading` `012`, deactivating active `user_id = ''` rows) touching dev and production data, with DBA + service-owner approval (root CLAUDE.md § Approval Flow); deactivate vs. re-own, and in-flight NEW/PARTIALLY_FILLED orders on those accounts, are open design questions)
- Development branch: feature/fix-trading-broker-accounts

## Session 2026-11-30 — sdd-review product-spec

- Product spec approved (PASS WITH WARNINGS, no FAIL, no Floor breach). Status: draft → spec-ready.
- Warnings (4):
  1. Criterion 9: Fix Scope left two `- [ ]` boxes (Migration, Service change) that read like open questions. **Resolved this session:** both relabelled "Planned change (not an open question)".
  2. C-5: no scenario guarded FR-4's "fill handling unchanged on pooled accounts". **Resolved this session:** added `@AC-5 @FR-4` (Scenario Outline: PARTIALLY_FILLED 4/10 and FILLED 10/10 on pooled "acct-owned-1" applied as before).
  3. Evidence line numbers are approximate. Reviewer confirmed `trading.go:308` (owner-less WARN), `:1895` (pollFills WARN), `:1883-1897` (sole-account fallback) and the migration tip `012_bracket_legs` (so `013` is free). **Carried to design:** re-verify every cited line at recon.
  4. FR-3 leaves the check location open (pollFills fallback vs exclusion at hydration). **Carried to design:** the chosen mechanism must tell a pooled-but-skipped account (row exists, absent from pool; AC-2) apart from a no-row legacy account (FR-5, AC-3).
- Overlap findings (WARN, no FAIL):
  - Shared file `services/xstockstrat-trading/internal/service/trading.go` with `322-fix-retired-surface-proto-cleanup` (`SnapshotOfflinePositions` ~`:1174`, config readers ~`:2729`/`:3739`). Disjoint functions; textual rebase only.
  - Trading migration `013_<slug>` — no in-flight feature claims trading 013 (311's `012_bracket_legs` is on disk and launched). Not a collision.
- Recommended design depth: full (a DB data migration on dev/prod data with DBA + service-owner approval, plus a fill-polling behavior change in trading).

### OPERATOR DECISIONS (binding, recorded 2026-11-30)

- Standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'): the orchestrator auto-approves the design gate once rounds >= 2, no unresolved Floor (F-*) breach and no blocking objection remain, and every CHANGE to an existing @AC business rule is covered by an operator decision below.
- Impl-spec review loop: address EVERY warning (not only clearly-correct/cheap ones); anything that genuinely cannot be addressed must be recorded as an Open Thread with the reason.

## Session 2026-11-30 — sdd-design

- Phase 0 Recon: wrote recon.md (services: xstockstrat-trading; key reuse patterns: `AccountRepository.GetBrokerAccount` + `errors.Is(err, pgx.ErrNoRows)`, the `DeactivateBrokerAccount` SQL shape, the comment-only down precedent analysis `029`).
- Phase 1 Grilling: 2 rounds (full, run by /sdd-batch). Chosen approach: migration `013_deactivate_ownerless_broker_accounts` (deactivate `user_id = '' AND is_active`, comment-only down) + a lock-free, per-tick `GetBrokerAccount` pre-resolution of the `pollFills` sole-account fallback (only when `len(brokerMap)==1`; ErrNoRows → adopt, row → skip+WARN, other error → skip+WARN with `error`, fail closed). Rejected: R-1..R-8 (alpacaCallContext/literal bound, verdict cache, known-ids set, hydration-time exclusion, DB-error fallback, WARN throttle, lookup error as `failed`, `ANY($1)` batch query).
- Constitution rules touched: C-08, C-11, C-16, C-18, P-02, P-03. Floor breaches: none.
- Business rules: PRESERVE only (`@AC-34`, `@AC-6`, `@AC-8 @feature-157`, and the recon list); no CHANGE, so no operator decision needed under C-16.
- Approval: auto-approved under the operator standing authorization (operator instruction in Claude Code session session_01NpS3HUK8kHaucYF2BrRoae on 2026-11-30: design gate = 'Auto approve, but it should address all warnings in the impl-spec review loop'); rounds >= 2, no Floor breach, no blocking objection. No reopen petitions were filed.
- Status: spec-ready → design-approved.

### Decisions

- D-1..D-10 in debate.md. Spec-binding: D-4 (id capture into this file is a precondition gate before the merge that ships 013), D-6 (collect distinct unpooled ids from `candidates` only after `s.mu.Unlock()` at `trading.go:1878`; no `GetBrokerAccount` under `s.mu`/`brokersMu`), D-7 (lookup error counts toward neither polled nor failed; tick not failed; no hunk in `StartFillPoller`/`logTick`), D-8 (corrected 6-file `pollFills(` audit list), D-9 (new tests on `newLegPollSvc` + injected `accountRepo`; counting-fake zero-call case for 1-entry all-pooled, 0-entry, 2-entry pools), D-10 (`broker.timeout_ms` Config Keys row documents the DB-batch coupling).
- Open non-blocking objections O-4..O-8 must be satisfied by the impl-spec and checked in its review loop.

### Open Threads

- [ ] Coupling the DB-batch bound to `broker.timeout_ms` raises the worst-case per-tick DB stall when the key is raised — accepted; document in the trading CLAUDE.md Config Keys row (target: docs step).
- [ ] During a DB outage the tick still logs ok; the WARN `error` attribute is the only signal — accepted; asserted by the DB-error unit case (target: pre-resolution step).
- [ ] Rollback of 013 depends on the pre-apply id capture (D-4) — capture the active `user_id = ''` id list read-only per environment (dev, prod, homelab; homelab expected empty per AC-4) into this file (target: Step 0, before the merge that ships 013).
- [ ] O-1 call-site classification is manual per test body; a misclassified site surfaces as a test nil-interface panic (target: red-test + audit step).
- [ ] Follow-up (out of scope, FR-4): orphan in-flight orders on deactivated accounts log `fill poll: no broker for account` every tick indefinitely. A future feature may dedupe/rate-limit the WARN or give operators a disposition path for them (target: future feature; not allocated).

## Session 2026-11-30 — sdd-spec

- Generated implementation-spec.md with 6 steps. Status: design-approved → implementation-ready.
  1. docs: D-4 pre-migration id-capture gate.
  2. service: `pollFills` per-tick `fallbackLookups` pre-resolution.
  3. test: `trading_fill_poll_fallback_test.go`.
  4. migration: `013_deactivate_ownerless_broker_accounts`.
  5. test: `scripts/migration-assertions/trading-013.sql`.
  6. docs: trading CLAUDE.md and reconciliation.md.
- Tree: `feature/fix-trading-broker-accounts@b5b8188ab` (contains `origin/main-dev@c1d66ca3b`). The recon line numbers in `trading.go` were re-read and still match (`pollFills` `:1850`, fallback `:1884-1893`, WARN `:1894-1897`, `s.mu.Unlock()` `:1878`).
- Key codebase findings:
  - The trading migration tip on disk and on `origin/main-dev` is `012_bracket_legs`. No remote branch carries a `services/xstockstrat-trading/migrations/013*` file.
  - Gate scripts:
    - `scripts/migration-rerun.py` pins the clean end state only for ingest, analysis and config (`:1114`), and globs every `migration-assertions/*.sql` (`:575`). A new `trading-013.sql` is therefore picked up with no script edit.
    - No existing assertion mentions `broker_accounts`, so the fails.md:4124 "edit earlier assertions" rule needs no edit.
    - `.github/workflows/ci.yml:955` `migration-rerun` is the live replay proof for AC-1 (DB Thens) and AC-4.
  - Call-site audit (D-8): every test `pollFills(` site was opened. None has a 1-entry pool together with an unpooled in-flight order, so no existing test file needs an `accountRepo` fake. `trading_telemetry_test.go:749` (a 0-entry pool, an unpooled order, nil `accountRepo`) doubles as a guard for the `len(brokerMap) == 1` gate.
  - Lookups and lookup context:
    - `pgx` (`github.com/jackc/pgx/v5`, a direct dependency in `go.mod:8`) is not yet imported by non-test `internal/service`. Step 2 adds it, for `errors.Is(err, pgx.ErrNoRows)`.
    - The batch deadline uses `s.brokerTimeout()` (`trading.go:2960`), not `alpacaCallContext` (R-1).
    - The lookup context is created lazily, because `config.Watcher` embeds `watchCore` by value and a nil `cfgW` panics. A 1-entry pool whose orders are all pooled therefore reads no config and makes no DB call.
  - None of the existing `GetBrokerAccount` fakes (`offlineAccountRepo`, `fixedAccountRepo`, `mockResumeAccountRepo`) returns a wrapped `pgx.ErrNoRows`, counts calls or records the deadline. Step 3 adds one single-consumer fake, `fallbackLookupRepo` (C-13 inline; C-18 trade-off: changing the shared fakes would alter their tests' semantics).
  - Recon correction: the `LoadBrokerPool` owner-less skip doc is at `services/xstockstrat-trading/CLAUDE.md:46-49`, not `docs/reconciliation.md:48`. Step 6 targets the CLAUDE.md paragraph and `reconciliation.md` § Order Status Reconciliation.

### Decisions

- Step 2 (service) is numbered before Step 3 (test), against the design's build order of red tests first. A red test committed alone would fail F-05, so it cannot be its own earlier step. Red still comes first inside the `/sdd-execute` TDD cycle (`tdd-gate.md`). No step-constraints §C trigger applies, so neither the 2/3 pair nor the 4/5 pair is a `**Lands with**` unit.
- AC-3, AC-5 and the zero-lookup test pass on today's code, so they are labelled guards. AC-3's one-lookup assertion is red today. AC-2, the lookup-error case and the distinct-ids case are the red tests (fails.md 2026-11-16 rule).
- The migration 013 down mirrors the in-service no-op precedent, `010_normalize_tif.down.sql`, and analysis `029`.
- O-4..O-8 are satisfied in the spec (see its Execution Summary). Their debate.md status is left to the impl-spec review loop.

### Open Threads

- [ ] The product spec waived a production row *count*. Design D-4 nonetheless requires the rollback id capture in every environment that the migration reaches, production included. Step 1 records any environment that cannot be reached as `not captured — <reason>`, which blocks the merge that ships 013 to that environment. Target: Step 1, and the `/promote` PR for production.
- [ ] AC-1's last Then ("`LoadBrokerPool` logs no owner-less WARN") follows structurally from the deactivation plus `ListActiveBrokerAccounts`' `is_active = TRUE` filter. The live proof is the dev-log check after deploy, recorded in Step 1's capture block. Target: after the integration PR deploys to dev.
- [ ] Step 5's SQL assertion can run only in CI `migration-rerun`, because the offline executor may not start a DB. Record its run link at integration. Target: the integration PR.

## Session 2026-11-30 — sdd-review impl-spec

- Result: PASS WITH WARNINGS. 0 FAIL, 7 WARN, no Floor breach. Advisory: lifecycle unchanged (`implementation-ready`).
- Overlap: WARN only. 322 shares `internal/service/trading.go` (disjoint functions; textual rebase). Trading migration `013` is unclaimed. No proto or config-key collision.
- Addressed in implementation-spec.md (commit `05820d86d`):
  - [x] W1 (Step 1 needs live access to four DBs, so execute could stall). Step Dependencies now state that the D-4 gate is the **merge**, not the commit (design D-4). Steps 2–6 may be authored while Step 1 is only partly captured, and an unreachable environment records `not captured — <reason>`.
  - [x] W3 (Step 3's 40% floor does not measure `internal/service`). Verification now labels the coverage command a CI-parity run (`ci.yml:377-378`, threshold `:334`) and names the `-run` list as the behavioral proof.
  - [x] W4 (stale tree pin). Tree is now `@1e6b81f7f`. Line hints re-read on that tree: `pollFills` `:1850`, `s.mu.Unlock()` `:1878`, fallback `:1884-1893`, WARN `:1894-1897`, `applyBrokerOrderStatus` `:1909`, `logTick` `:1911`, `pollBracketLegFills` `:1912`, `const (` `:1915`, `accountRepo` `:140`, `brokerTimeout` `:2960`.
  - [x] W5 (`defer cancel()` inside the loop). The service `.golangci.yml` does not enable `gocritic`, so `deferInLoop` is not checked. Step 2 now gives a hoisted shape to use if lint flags it anyway.
  - [x] W6 (pgx import couples the service to the driver). This is a NOTE. It was already recorded as the repo idiom (C-18), so no change.
  - [x] W7 (322 overlap). Step Dependencies now name 322's other edits: `trading_offline_test.go`, and in its Step 33, trading `CLAUDE.md` `:13`, `:21` and `:298`. These are disjoint from Step 6's `:46-49` and `:86`.
  - [x] W2, spec side. Step 5 Verification now states that AC-1 and AC-4 are not proven locally and stay unverified until the CI run passes.
- Still open (carried into /sdd-execute):
  - [ ] W2: AC-1 and AC-4 are proven only by the CI `migration-rerun` job. Record its run link here at integration. Reason left open: no database may be started offline.
  - [ ] W7: re-check the 322 overlap on `trading.go`, `trading_offline_test.go` and trading `CLAUDE.md` at execute time. Reason left open: 322 is still in flight, so its line numbers may move.
  - [ ] W1: the Step 1 capture of the four environments still needs operator DB access. It blocks only the named merges. Reason left open: it needs live access to the tailnet and production.

## Session 2026-11-30 — sdd-execute sequential (sdd-batch-execute)

- Up-front confirmation: the operator approved the plan with this binding record (verbatim):
  `{"dev":"c8e7909c178b1133b1a390d7814b4039c2adaf8d","directive":"conditional","mainDev":"7233c52d41ddeede8d961071c628ea6b5591cc26","mismatches":[{"detail":"Minor line-hint drift only, no substantive mismatch. trading.go: StartFillPoller's func line is :1827, not :1826 (:1826 is its doc comment), and the s.pollFills(ctx) call is at :1836 as specced. Everything else re-verified as specced: pollFills :1850, the 1-entry fallback :1884-1893, the WARN :1894-1897, logTick :2193-2205, brokerCallTimeout :2952, brokerTimeout :2960, alpacaCallContext :1482, accountRepo :140, errors import :7, the third-party import block :18-26, GetBrokerAccount (account_repo.go:45/:100-111, no is_active filter, wraps the error with %w), the ErrNoRows idiom sites, config.go:60-61, watchcore.go:406, pgx/v5 only in trading_flatten_rejection_test.go, go.mod:8 v5.9.2, and the .golangci.yml linters and local-prefixes. Files path exists.","n":2},{"detail":"Minor line-hint drift only. In the call-site audit row for trading_reconciliation_test.go, newTestReconciliationService is at :176 and is a 1-line wrapper; the struct literal (orders empty at :197) is newTestReconciliationServiceWithIntents at :184. The verdict (does not reach) still holds. All listed pollFills( call sites match exactly, and recover() appears only in trading_bracket_test.go and trading_offline_test.go. Every harness symbol exists at the cited lines: newLegPollSvc :63, floatCfg :47, fakeBroker :28 / GetOrder :66-73, captureLogs :16, logsWithMsg :352, persistedStatusDB :577, waitForLedgerEvents :94, alpacaType/ibkrType, legLedger, fakeBracketRepo, recordingLedgerClient, fakeNotifyClient, NewTradingRepoWithDB. The new file trading_fill_poll_fallback_test.go is confirmed absent. CI refs ci.yml:334 (threshold 40) and :377-378 (COVERPKGS) match. Separately, in the C-15 table (AC-1), account_repo.go:124 is the ListActiveBrokerAccounts func line; its WHERE is_active = TRUE is at :130.","n":3}],"pending":[1,2,3,4,5,6],"specHash":"7e4d993cb5e91d0c92f46e49e73be12961f80fa0"}`
- Merged `origin/main-dev` `7233c52d4` into the feature branch (`1c25ebfc2`). No conflicts, and ledger-guard reported it clean.
- Re-spec commits (directive conditional, steps 2,3 only):
  - `b7e33f7fe` respec(fix-trading-broker-accounts): align steps 2,3 with current codebase. Line hints only: Step 2 `StartFillPoller` `:1827`, and the Step 3 reconciliation audit row now names the `:176` wrapper and the `:184` literal. The C-15 AC-1 hint (`account_repo.go:124`, with the WHERE at `:130`) is outside the step bodies and was left unchanged.
- Tooling detection: go1.27.0 is present, and psql is present. golangci-lint is v2.5.0 (built with go1.25.1), not the pinned v2.14.0, so Steps 2 and 3 must install it with `GOTOOLCHAIN=go1.27.0 go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0` before lint.

```sdd-batch-setup
{"mainDev":"7233c52d41ddeede8d961071c628ea6b5591cc26","date":"2026-11-30"}
```

### Pre-migration id capture (D-4) — 2026-11-30

Query (read-only, `docs/runbooks/operator-db-access.md`): `SELECT id, display_name, broker_type, is_paper, created_at FROM trading.broker_accounts WHERE user_id = '' AND is_active ORDER BY id;`
Executor attempt 2026-11-30T20:57Z. The `/sdd-batch-execute` worktree agent ran no query: it is not authorized to use operator credentials against live databases, `doctl` is not installed on its host, and the homelab host is tailnet-only (sops-decrypted `homelab.DB_PASSWORD`). An operator must fill each line below (environment, capture timestamp, ids or `0 rows`) before the named merge.

- DO staging (dev app): not captured — executor has no operator DB access (no `doctl`, no authorization for live-DB credentials). Blocks: the integration PR to `main-dev`. Expected (O-11, feature 312): 1 row, `6c9252af-393a-49a5-8af3-e36845249078`; do not treat that as captured.
- DO production: not captured — executor has no operator DB access (no `doctl`, no authorization for production credentials). Blocks: the `/promote` PR that carries 013.
- homelab staging: not captured — tailnet-only host; the executor is not authorized to decrypt `homelab.DB_PASSWORD` from `secrets/staging.enc.yaml`. Blocks: the integration PR to `main-dev`. Expected (O-11): 0 rows.
- homelab production: not captured — tailnet-only host; the executor is not authorized to decrypt `homelab.DB_PASSWORD` from `secrets/production.enc.yaml`. Blocks: the `/promote` PR that carries 013.

Rollback (013's down is a no-op; this list is the only source): `UPDATE trading.broker_accounts SET is_active = TRUE, updated_at = NOW() WHERE id IN (<captured ids>)`.
Post-deploy check (if the DO staging capture still shows `6c9252af-…`): after 013 deploys, the next xstockstrat-trading boot on dev logs no `LoadBrokerPool: account has no owner, skipping account` (AC-1, last Then).

### Step 1 — docs: Pre-migration owner-less id capture (D-4 precondition gate) [done]
- Appended the D-4 capture block above. All four environments read `not captured — <reason>` with the blocked merge named (Instruction 3); TDD: N/A (docs). The D-4 gate stays open: the integration PR to `main-dev` and the `/promote` PR stay blocked until an operator fills the lines.
- Files modified: `docs/roadmap/features/379-fix-trading-broker-accounts/context.md`
- Deviations: none

### Step 2 — service: Per-tick pre-resolution of the `pollFills` sole-account fallback [done]
- Blocker decision (operator, binding): **B** — Step 2's Verification re-specced in `5d5aab5d7` (line 1 wrapped in a subshell so lines 2-3 run from the repo root), then Step 2 re-run from scratch.
- Tooling setup (step 2): go1.27.0 ✓ · golangci-lint ⬇ v2.14.0 (built with go1.27.0, `/root/go/bin`; the host `/usr/local/bin` v2.5.0 shadows it on PATH, so verification ran with `/root/go/bin` prepended).
- Added `fallbackLookups` (after `pollFills`) and the `pgx` import in `trading.go`; `pollFills` calls it after `s.mu.Unlock()` and adopts the sole entry only on `pgx.ErrNoRows`, skips a found row with the existing WARN, and skips any other lookup error with the WARN plus `error` (fail closed; counts toward neither polled nor failed).
- TDD: RED with Step 3's test file present on the pre-Step-2 tree (`.sdd-logs/v-2.log`, exit=1): AC-2 alpaca/ibkr/offline_row `GetOrder called for brk-901 through acct-owned-1's client`; AC-3 `lookups = [], want [alpaca-default]`; lookup-error `GetOrder calls = [brk-901], want none on a lookup error`; distinct-ids `lookups = [], want exactly one`; guards AC-5 and NoLookupOnCommonPath passed. GREEN (`v-3.log`, exit=0): `ok github.com/xstockstrat/trading/internal/service 14.048s`, `0 issues.`; a `-run … -v` check showed all 6 tests (11 cases incl. subtests) PASS. Committed-tree run without the Step 3 file (`v-4.log`, exit=0): `ok … 15.119s`, `0 issues.`; diff hunks touch only imports and `pollFills` (no `StartFillPoller`/`logTick` hunk). No coverage threshold applies (`internal/service` is outside `COVERPKGS`).
- Step 3's test file was written only to run RED/GREEN and is not committed here (F-08); Step 3 authors and commits it. Config-key wiring gate: N/A (no `## Config Key Changes`, no key touched).
- Files modified: `services/xstockstrat-trading/internal/service/trading.go`
- Deviations: Verification re-spec (operator B); Step 3 guard (a) must use an IBKR sole entry — see Deviation Log.

### Step 3 — test: Fill-poller fallback tests (AC-2, AC-3, AC-5, lookup error, OFFLINE, distinct ids, zero-lookup guard) [done]
- Blocker decision (operator, binding): **A**. Step 3's Verification was re-specced in `dc2d11e85`, with its `cd` lines wrapped in subshells. The note named line 1; lines 2-3 were also wrapped so lint and the line-4 grep actually run (see Deviation Log). Then Step 3 was re-run from scratch.
- Tooling: go1.27.0 ✓ · golangci-lint v2.14.0 ✓ (`/root/go/bin`, prepended to PATH). Config-key wiring gate: N/A (no key touched).
- Created `trading_fill_poll_fallback_test.go`: `fallbackLookupRepo`, `fallbackSvc`, and the 6 tests (13 cases). Guard (a) runs on an IBKR sole entry.
- TDD: RED with the pre-Step-2 `trading.go` (`0944a3728^`) restored in the worktree only (`.sdd-logs/v-1.log`, exit=0 is the trailing `wc`). AC-2 alpaca/ibkr/offline_row: `GetOrder called for brk-901 through acct-owned-1's client`. AC-3: `lookups = [], want [alpaca-default]`. Lookup error: `GetOrder calls = [brk-901], want none on a lookup error`. Distinct ids: `lookups = [], want exactly one`. Guards AC-5 and NoLookupOnCommonPath: PASS.
- GREEN on the committed tree (`.sdd-logs/v-2.log`, exit=0): all 6 tests and their subtests PASS (`ok …/internal/service 1.048s`); CI-parity `total: 85.6%` (≥40); `0 issues.`; `type fallbackLookupRepo` count `1`.
- Files modified: `services/xstockstrat-trading/internal/service/trading_fill_poll_fallback_test.go`
- Deviations: Verification re-spec (operator A, extended to lines 2-3); guard (a) on IBKR plus single-consumer helpers. See Deviation Log.

### Step 4 — migration: `013_deactivate_ownerless_broker_accounts` [done]
- Created the 013 pair as specced. The up runs `UPDATE trading.broker_accounts SET is_active = FALSE, updated_at = NOW() WHERE user_id = '' AND is_active;`, which leaves `user_id`, the halt columns and every other table untouched. The down is comment-only: a deliberate no-op whose rollback runs from the D-4 id capture above. TDD: N/A (migration). Config-key wiring gate: N/A (no config insert, no `## Config Key Changes`). Tooling: none (offline migration check, no DB started).
- Verification (`.sdd-logs/v-1.log`, exit=0): both files listed, `013_` count `2`, `4:SET is_active = FALSE, updated_at = NOW()`, `5:WHERE user_id = '' AND is_active;`, `user_id =` count `1`, down non-comment lines `0`, no `${`. The order gate saw `0 new migration(s)` because it diffs committed HEAD. Re-run on an unreferenced probe commit (`v-2.log`, exit=0): `order-gate: ok — 1 new migration(s), each above the base maximum`. Both files were read: the down has no inverse by design (design D-5).
- Files modified: `services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql`, `services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql`
- Deviations: the order gate was run on a probe commit (CI-equivalent fallback). See Deviation Log.

### Step 5 — test: CI replay assertion `scripts/migration-assertions/trading-013.sql` [done]
- Created `trading-013.sql` with three parts:
  - A post-state block: no active `user_id = ''` row remains.
  - An AC-1 `BEGIN … ROLLBACK`: 3 fixtures, a whole-row `to_jsonb` snapshot diff, a replay of the up, and the no-op down.
  - An AC-4 `BEGIN … ROLLBACK`: 2 non-matching fixtures, with the up applied twice.
- Every `RAISE` starts `trading 013: AC-1` or `AC-4`. The glob in `migration-rerun.py` (`:576`) picks the file up with no script edit. Tooling: none (offline structural checks, no DB started). Config-key wiring gate: N/A (no key touched).
- TDD, red (structural only): before authoring, `.sdd-logs/v-1.log` printed `ls: cannot access 'scripts/migration-assertions/trading-013.sql'`. Its exit=0 comes from the trailing grep.
- TDD, green (`v-2.log`, exit=0): `scripts/migration-assertions/trading-013.sql`, AC-message count `7`, and the glob line at `:576`. A per-line check of the silent `test` lines (`v-3.log`) printed `up-rc=0`, `down-rc=0` and `balance-rc=0`.
- AC-1 and AC-4 are not proven locally. The Open Thread for the CI `migration-rerun` run link at integration stays open. No coverage threshold applies.
- Files modified: `scripts/migration-assertions/trading-013.sql`
- Deviations: a supplementary per-line check of the silent `test` lines. See Deviation Log.

### Step 6 — docs: Trading service docs for the narrowed fallback, migration 013 and the `broker.timeout_ms` coupling [done]
- Trading `CLAUDE.md`: the owner-gate paragraph now records that migration `013` deactivated the pre-feature-312 active owner-less rows, never re-owns them, and that the `LoadBrokerPool` skip stays as the guard. The `broker.timeout_ms` row now documents the per-tick `GetBrokerAccount` batch deadline and the worst-case DB-wait coupling (D-10, O-7). `docs/reconciliation.md` § Order Status Reconciliation gained one paragraph on the narrowed sole-account fallback, the `fill poll: no broker for account` WARN (plus `error` on a lookup error, fail closed, neither polled nor failed) and the per-tick WARN for deactivated accounts (FR-3/FR-4). TDD: N/A (docs). Tooling: none.
- Verification: pre-edit baseline `.sdd-logs/v-1.log` exit=1, empty. GREEN `.sdd-logs/v-2.log` exit=0. All three greps printed: `50:Trading migration \`013\` (feature 379) deactivated … owner-less rows …`, `88:| \`broker.timeout_ms\` | … \`GetBrokerAccount\` lookups … sole-account fallback …`, and `22:`/`26:` in reconciliation.md.
- Config-key wiring: step-time gate N/A (no key changed, no `## Config Key Changes`). Final gate `node scripts/check-config-wiring.mjs --final` (`.sdd-logs/v-3.log`, exit=0) printed only two pre-existing `REPORTED:` baseline lines (`fundsignal_loop.py` `fundamentals.provider`, `trading.go` `platform/trading_state`, both `readers-disagree`) that this feature did not cause. status.md → `code-completed`.
- W7 re-check: `origin/feature/fix-retired-surface-proto-cleanup` (322) edits trading `CLAUDE.md` only around `:238` (`TRADING_MODE` env line) and does not touch `reconciliation.md`. It is disjoint from this step's edits.
- Files modified: `services/xstockstrat-trading/CLAUDE.md`, `services/xstockstrat-trading/docs/reconciliation.md`
- Deviations: none

## Session 2026-11-30 (main session — corrected C-16 promotion plan, operator-approved)

- Plan built from the branch's acceptance.feature (the workflow's planner reads the stale main-dev copy). The LAST block is authoritative.

```sdd-batch-promotion-plan
## Promotion plan - fix-trading-broker-accounts (feature 379) — CORRECTED 2026-11-30 (main session, operator-approved handling)

Built from acceptance.feature on origin/feature/fix-trading-broker-accounts (5 scenarios); the workflow's scenario-promoter reads the
main checkout (main-dev), whose copy is the stale triage-era file. The LAST block is authoritative.

### Verdicts
| @AC | target suite (path) | CREATE/APPEND | verdict | note |
|---|---|---|---|---|
| AC-1 | services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature | CREATE | NEW | |
| AC-2 | services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature | CREATE | NEW | |
| AC-3 | services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature | CREATE | NEW | |
| AC-4 | services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature | CREATE | NEW | |
| AC-5 | services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature | CREATE | NEW | |

### Ready-to-write blocks
--- services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature (CREATE) ---
# Promoted from docs/roadmap/features/379-fix-trading-broker-accounts/acceptance.feature at integration
# (Constitution C-16). Source-feature provenance is carried on every scenario's `@feature-379` tag.
# Durable business rules xstockstrat-trading already guarantees — a rule enters only by promotion
# from a reviewed feature acceptance.feature, never by hand-authoring.

Feature: fix-trading-broker-accounts (bug fix)
  Regression guard for defect report docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md: trading.broker_accounts rows with user_id = '' need cleanup.
  AC IDs are append-only. AC-1's cross-account-polling Then moved to AC-2 (FR-3), where deactivation is not enough to satisfy it on its own.

  @AC-1 @FR-1 @FR-2 @regression @feature-379
  Scenario: No active owner-less broker account remains and trading boots without the owner-less WARN
    Given `trading.broker_accounts` holds an active row id "6c9252af-393a-49a5-8af3-e36845249078", display_name "Alpaca 1", broker_type 1 (ALPACA), is_paper true, user_id ''
    And an active row id "acct-owned-1", broker_type 1 (ALPACA), user_id "user-42"
    And an inactive row id "acct-ownerless-old", broker_type 2 (IBKR), user_id '', is_active false
    When the trading 013 migration is applied and xstockstrat-trading restarts
    Then `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active` returns no rows
    And row "6c9252af-393a-49a5-8af3-e36845249078" has is_active false and its user_id is still ''
    And row "acct-owned-1" is still active with user_id "user-42"
    And row "acct-ownerless-old" is unchanged
    And `LoadBrokerPool` logs no `account has no owner, skipping account` WARN

  @AC-2 @FR-3 @FR-4 @regression @feature-379
  Scenario: An in-flight order on a deactivated owner-less account is not polled through the sole remaining broker
    Given broker account "6c9252af-393a-49a5-8af3-e36845249078" is deactivated with user_id ''
    And the broker pool holds exactly one non-offline account "acct-owned-1" (ALPACA, user_id "user-42")
    And `trading.orders` holds order "ord-901" with account_id "6c9252af-393a-49a5-8af3-e36845249078", broker_order_id "brk-901", status PARTIALLY_FILLED, qty 10, filled_qty 4
    When xstockstrat-trading restarts and the fill poller runs
    Then the "acct-owned-1" broker client receives no `GetOrder` call for "brk-901"
    And the poller logs `fill poll: no broker for account` with order_id "ord-901" and account_id "6c9252af-393a-49a5-8af3-e36845249078"
    And order "ord-901" keeps status PARTIALLY_FILLED with filled_qty 4

  @AC-3 @FR-5 @regression @feature-379
  Scenario: A legacy order whose account matches no broker_accounts row still uses the sole-account fallback
    Given the broker pool holds exactly one non-offline account "acct-owned-1" (ALPACA, user_id "user-42")
    And `trading.broker_accounts` has no row with id "alpaca-default"
    And `trading.orders` holds order "ord-902" with account_id "alpaca-default", broker_order_id "brk-902", status NEW
    When the fill poller runs
    Then the "acct-owned-1" broker client receives a `GetOrder` call for "brk-902"
    And the broker's returned status for "ord-902" is applied as today

  @AC-4 @FR-2 @regression @feature-379
  Scenario: The migration is a no-op where no owner-less active row exists
    Given `trading.broker_accounts` holds no row with user_id '' and is_active true
    When the trading 013 migration is applied, and then applied again
    Then both runs succeed
    And no `trading.broker_accounts` row's is_active or updated_at changes

  @AC-5 @FR-4 @regression @feature-379
  Scenario Outline: Partial and full fills on a pooled account are applied exactly as before the fix
    Given the broker pool holds exactly one non-offline account "acct-owned-1" (ALPACA, user_id "user-42")
    And `trading.orders` holds order "ord-903" with account_id "acct-owned-1", broker_order_id "brk-903", status NEW, qty 10, filled_qty 0
    When the fill poller runs and the "acct-owned-1" broker client returns status <broker_status> with filled_qty <filled> and filled_avg_price 101.25 for "brk-903"
    Then the "acct-owned-1" broker client receives a `GetOrder` call for "brk-903"
    And order "ord-903" has status <broker_status>, filled_qty <filled> and filled_avg_price 101.25

    Examples:
      | broker_status    | filled |
      | PARTIALLY_FILLED | 4      |
      | FILLED           | 10     |

### Notes
- Dedup: trading suites + platform.feature grep for owner-less/LoadBrokerPool/sole-account/pollFills — signal-map-instrumentation (pollFills clock/log), alpaca-adaptive-rate-limit (throttled poller) and fix-read-path-owner-trust (ListOrders) assert behaviour this feature preserves. No overlap, no CHANGE.
- Scenario text is copied verbatim from the branch acceptance.feature; only `@feature-379` is appended to each tag line.

### Coverage check
- Source scenarios: 5. Planned: 5 (NEW 5). Nothing skipped.
```

## Session 2026-12-01 (main session — operator D-4 capture)

### Pre-migration id capture (D-4) — 2026-12-01 (supersedes the matching `not captured` line above)
- homelab staging: **captured 2026-12-01 by the operator** — `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active;` on database `xstockstrat-staging` via `psql "$DATABASE_URL"` from the homelab host → `0 rows`. Matches the O-11 expectation. 013 is a no-op here; nothing to roll back.
- Still open: DO staging (blocks the integration PR to `main-dev`), DO production and homelab production (block the `/promote` PR that carries 013).
- DO staging (dev app): **captured 2026-12-01 by the operator** — `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active;` on database `xstockstrat-staging` → 1 row: `6c9252af-393a-49a5-8af3-e36845249078`. Matches the O-11 expectation. Only the id was captured (display_name/broker_type/is_paper/created_at not recorded). Rollback for this environment: `UPDATE trading.broker_accounts SET is_active = TRUE, updated_at = NOW() WHERE id IN ('6c9252af-393a-49a5-8af3-e36845249078')`. Post-deploy check applies: after 013 deploys to dev, the next xstockstrat-trading boot logs no `LoadBrokerPool: account has no owner, skipping account`.
- Staging captures complete (DO staging, homelab staging) → the D-4 gate on the integration PR to `main-dev` is satisfied. Still open: DO production and homelab production (block the `/promote` PR that carries 013).
- DO production and homelab production: **not applicable — operator statement 2026-12-01: no production instance is running**, so there is no production `trading.broker_accounts` table to capture from and 013 has no production rows to deactivate. If a production instance is created later, it starts from an empty schema (migrations from 001) and, since feature 312 blocks owner-less writes, can hold no owner-less row — 013 is then a no-op. Re-check this line before `/promote` only if a production database exists by then.
- D-4 gate status: all four environments resolved (2 captured, 2 not applicable). The gate no longer blocks the integration PR or `/promote`. Remaining before merge: DBA sign-off on 013.
- **DBA sign-off on migration `013_deactivate_ownerless_broker_accounts`: granted 2026-12-01 by the operator, acting as DBA** ("you got it, not a blocker"). Approval Flow (DB migration: DBA + service owner) satisfied for this feature. With D-4 resolved and the migration-rerun CI job green, #1669 is clear to merge into `main-dev` once its CI is green on the current head.

## Session 2026-12-01 (CI: feature status automation)

- Promotion PR #1674 merged to main
- Feature promoted and committed: 095a942406b4f1011fb4f490b34be692cb669c7b
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-01
