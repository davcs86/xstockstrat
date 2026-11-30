# Implementation Spec: fix-trading-broker-accounts

**Status**: `pending`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/379-fix-trading-broker-accounts/feature.md`
**Total Steps**: 6
**Feature Branch**: `feature/fix-trading-broker-accounts`
**Tree**: `feature/fix-trading-broker-accounts@1e6b81f7f` (contains `origin/main-dev@c1d66ca3b`). The
`trading.go` line hints were re-read on this tree on 2026-11-30 and still match.

---

## Execution Summary

The design (`design.md` § Chosen Approach) has two independent changes inside xstockstrat-trading.
The first is a lock-free, per-tick `GetBrokerAccount` pre-resolution of the `pollFills`
sole-account fallback (FR-3, FR-5). The second is migration `013_deactivate_ownerless_broker_accounts`,
which deactivates active `user_id = ''` rows (FR-1, FR-2). The steps follow the design's build order:

| Step | Design build-order item |
|---|---|
| 1 | 0, the D-4 pre-migration id-capture gate |
| 2–3 | 1–2, the fill-poller change and its tests |
| 4–5 | 3, migration 013 and its CI replay assertion |
| 6 | 4, docs |

One numbering change: the design lists red tests (item 1) before the implementation (item 2). Here
the `service` step (2) comes before its `test` step (3), because F-05 forbids committing a step whose
own `**Verification**` fails, and a red test committed alone would fail it. Red still comes first:
`/sdd-execute` writes Step 3's test, runs it red on the pre-Step-2 tree, and only then implements
Step 2 (`.claude/skills/sdd-execute/reference/tdd-gate.md`).

**Consumer surface (C-14):** `None — internal/platform-only`, per product-spec § Consumer
Surface(s). This is a recorded decision, not an omission. No RPC, proto, UI segment or MCP tool
changes, so no UI or agent step exists.

**Durable suites (C-16):** every touched business rule is PRESERVE (design § Business Rules Touched).
`/sdd-execute`'s integration PR promotes AC-1..AC-5 into
`services/xstockstrat-trading/acceptance/`, a directory that already exists.

### Scenario Coverage (C-15)

| Scenario | Covered by | How |
|---|---|---|
| `@AC-1` | Step 5 (+ Step 1 rollout check) | **DB Thens:** the SQL replay assertion runs in the CI `migration-rerun` job. It checks that no active owner-less row remains, that `6c9252af-…` is inactive with `user_id` still `''`, and that the owned and already-inactive rows are unchanged. **Boot-WARN Then:** this follows structurally. `LoadBrokerPool` reads only `ListActiveBrokerAccounts` (`WHERE is_active = TRUE`, `account_repo.go:124`), and the WARN branch is already pinned by `trading_broker_owner_gate_test.go:158`. The live dev-log absence is the post-deploy check recorded in Step 1's capture block (Open Thread). |
| `@AC-2` | Step 3 | `TestPollFills_KnownUnpooledAccountSkipped_AC2` (red on today's code) |
| `@AC-3` | Step 3 | `TestPollFills_LegacyAccountAdoptsSoleEntry_AC3` (guard: passes today, labelled as such) |
| `@AC-4` | Step 5 | SQL replay assertion: a no-match apply, then a re-apply, changes no `is_active`/`updated_at` |
| `@AC-5` | Step 3 | `TestPollFills_PooledFillHandlingUnchanged_AC5` (guard: PARTIALLY_FILLED and FILLED outline rows) |

### Design open objections satisfied here

- **O-4:** Step 2 binding constraint 1.
- **O-5:** Step 2 constraint 3, plus Step 3 `TestPollFills_LookupErrorFailsClosed`.
- **O-6:** Step 3 `TestPollFills_NoLookupOnCommonPath`.
- **O-7:** Step 6.
- **O-8:** every Step 3 test builds on `newLegPollSvc` and injects `accountRepo`.

## Step Dependencies

- Step 1 must be `done` before the integration PR that ships Step 4 merges to `main-dev`. This is the
  D-4 precondition gate: migration 013 reaches DO staging on that merge, and it reaches production on
  the `/promote` merge. Rollback of 013 is possible only from the captured ids (design § Open Risks
  "Rollback").
  - The gate is the **merge**, not the commit (design D-4: "before the merge that ships 013"). Steps
    2–6 may be authored and committed while Step 1 is only partly captured. Committing 013 to the
    feature branch applies it to no environment.
  - If an environment is unreachable from the executor, Step 1 records `not captured — <reason>` and
    execution continues. The named merge stays blocked until an operator fills that line.
- Step 3 [test] covers Step 2 [service] (C-08). The two are **not** an atomic unit, because no
  `step-constraints.md` §C trigger applies:
  - Step 2 changes no signature, constructor or return shape (`pollFills(ctx)` is unchanged) and adds
    an unexported helper.
  - Step 3 references only symbols that exist before Step 2 (`accountRepo` `trading.go:140`,
    `newLegPollSvc` `trading_bracket_leg_poll_test.go:63`, `fakeBroker` `trading_bracket_test.go:28`,
    `captureLogs` `trading_sync_test.go:16`, `logsWithMsg` `trading_telemetry_test.go:352`, `floatCfg`
    `trading_bracket_adoption_test.go:47`), so its RED is a behavior failure, not a compile failure.
  - Step 2 passes its own Verification on a tree without Step 3: the call-site audit (Step 3
    § Codebase Evidence) found no existing `pollFills(` site that reaches the new lookup.
- Step 5 [test] covers Step 4 [migration]. Step 5's `\ir` names Step 4's file, so Step 4 comes first.
  Each step passes its own offline Verification alone, so this is not an atomic unit.
- Step 6 [docs] describes the behavior of Steps 2 and 4, so it comes after both.
- Shared file with in-flight feature `322-fix-retired-surface-proto-cleanup`:
  `internal/service/trading.go`. The functions touched are disjoint (`SnapshotOfflinePositions`,
  config readers), so only a textual rebase is needed (context.md, sdd-review overlap findings). 322
  also edits `trading_offline_test.go` and, in its Step 33, `services/xstockstrat-trading/CLAUDE.md`
  (`:13`, `:21`, `:298`). Those lines are disjoint from this feature's Step 6 targets (`:46-49`,
  `:86`). Re-check both overlaps at execute time, because 322 is still in flight.
- No other feature claims trading migration `013`. This was checked with
  `git log --remotes -- 'services/xstockstrat-trading/migrations/013*'`, which returned nothing, and
  with a `grep` of `docs/roadmap/features/`, which found only this feature.

---

### Step 1 — docs: Pre-migration owner-less id capture (D-4 precondition gate)

**Status**: `done`
**Service**: `xstockstrat-trading` (operator, read-only)
**Files**:
- `docs/roadmap/features/379-fix-trading-broker-accounts/context.md` — modify (append the capture block)

**Reviewers**: none

**Codebase Evidence**:
- Runbook: `docs/runbooks/operator-db-access.md`.
  - `:42` § Running admin SQL covers the DO clusters (`doctl`, direct `:25060`).
  - `:55` § Homelab database covers the tailnet-only host. Its password comes from
    `homelab.DB_PASSWORD` in `secrets/staging.enc.yaml` and in `secrets/production.enc.yaml` (`:64`).
  - `:81` § Safety: "Prefer read-only inspection".
- Known size (product-spec § Problem Statement, O-11 from feature 312):
  - DO staging: 1 row, `6c9252af-393a-49a5-8af3-e36845249078`.
  - Homelab staging: 0 rows.
  - Production: not taken.
- Design D-4 and § Open Risks "Rollback" and "Capture in every environment" make this capture a
  precondition, not a trailing doc step.

**TDD**: N/A (docs, operator read-only capture; no executable logic)

**Covers**: —

**Instructions**:
1. For each database that the trading migration run reaches, run this statement read-only through
   `docs/runbooks/operator-db-access.md`. The databases are DO staging (the dev app), DO production,
   homelab staging, and homelab production (§ Homelab database lists a secret for each).
   ```sql
   SELECT id, display_name, broker_type, is_paper, created_at FROM trading.broker_accounts WHERE user_id = '' AND is_active ORDER BY id;
   ```
   Run nothing else. Do not run an `UPDATE`.
2. Append a `### Pre-migration id capture (D-4) — <date>` block to `context.md`. It needs one line per
   environment, giving the environment, the capture timestamp and the returned ids (or `0 rows`).
   This list is the only rollback source for migration 013, because its down is a no-op. The rollback
   is `UPDATE trading.broker_accounts SET is_active = TRUE, updated_at = NOW() WHERE id IN (<captured ids>)`.
3. If an environment cannot be reached, its line reads `not captured — <reason>`. The block then
   names which merge stays blocked:
   - DO staging or homelab staging: the integration PR to `main-dev`.
   - DO production or homelab production: the `/promote` PR that carries 013.

   Do not guess an id list (P-03).
4. If the capture shows that DO staging still holds `6c9252af-…`, record the expected post-deploy
   check in the block. After 013 deploys, the next xstockstrat-trading boot on dev logs no
   `LoadBrokerPool: account has no owner, skipping account` (AC-1, last Then).

**Verification**:
```bash
grep -n "Pre-migration id capture (D-4)" docs/roadmap/features/379-fix-trading-broker-accounts/context.md
grep -nE "DO staging|DO production|homelab staging|homelab production" docs/roadmap/features/379-fix-trading-broker-accounts/context.md
```
Both commands must print a match. The second must show all four environment lines, each with an id
list, `0 rows`, or `not captured — <reason>` plus the named blocked merge.

---

### Step 2 — service: Per-tick pre-resolution of the `pollFills` sole-account fallback

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading.go` — modify

**Reviewers**: xstockstrat-trading owner — order execution correctness, broker API safety, fill detection, paper-only dev invariant

**Codebase Evidence**:
- `pollFills` is at `trading.go:1850`. Its parts:
  - `:1854-1862` snapshots the non-OFFLINE pool into the local `brokerMap` under `brokersMu.RLock`,
    released at `:1862`.
  - `:1864-1878` collects `candidates` under `s.mu`, released at `:1878`.
  - `:1880` is `polled, failed := 0, 0`.
  - `:1883` is `entry, ok := brokerMap[order.AccountId]`.
  - `:1884-1893` is the sole-account fallback, `if len(brokerMap) == 1 { for _, e := range brokerMap { entry = e; ok = true; break } }`.
  - `:1894-1897` is `slog.WarnContext(ctx, "fill poll: no broker for account", "order_id", order.OrderId, "account_id", order.AccountId)` followed by `continue`.
  - `:1899` is `polled++`, `:1909` is `s.applyBrokerOrderStatus`, `:1911` is `s.logTick(ctx, telemetry.LoopFillPoller, start, len(candidates), polled, failed)`, and `:1912` is `s.pollBracketLegFills(ctx, brokerMap)`. All were re-read this session.
- `StartFillPoller` (`:1827-1846`; its doc comment is `:1826`) calls `s.pollFills(ctx)` at `:1836`. **No hunk here** (feature-294 `@AC-6`).
- `logTick` (`:2193-2205`) writes no record when `reached > 0 && failed == reached`. It writes state
  `skipped` when `reached == 0` and `total > 0`. **No hunk here.**
- Lookup helper to reuse: `AccountRepository.GetBrokerAccount` (`internal/repository/account_repo.go:45`, implementation `:100-111`).
  - It runs `SELECT … FROM trading.broker_accounts WHERE id = $1` with **no `is_active` filter**.
  - It returns `fmt.Errorf("GetBrokerAccount %s: %w", id, err)` around the raw `row.Scan` error from `scanBrokerAccount` (`:177`).
  - A missing row therefore satisfies `errors.Is(err, pgx.ErrNoRows)`, which is the repo idiom at `bracket_repo.go:164`, `offline_baseline_repo.go:212` and `order_intent_repo.go:80`.
- Timeout:
  - `brokerCallTimeout(cfgW)` (`trading.go:2952-2958`) reads `broker.timeout_ms` (default 5000; `<= 0` reads as 5000).
  - Its method form is `s.brokerTimeout()` (`:2960-2962`).
  - **Not** `alpacaCallContext` (`:1482-1487`), which returns the unbounded `ctx` for an IBKR entry (R-1).
- Field: `accountRepo repository.AccountRepository` is at `trading.go:140`. `main.go` always wires it (recon.md Codebase Map), so production code gets no nil-guard (design).
- Imports (`trading.go:3-42`): `errors` is already imported (`:7`).
  - `github.com/jackc/pgx/v5` is not imported in non-test `internal/service/*.go` (grep). It is a direct dependency in `go.mod:8` (`v5.9.2`) and is already imported by `trading_flatten_rejection_test.go`.
  - goimports `local-prefixes: github.com/xstockstrat` (`.golangci.yml`) puts it in the third-party group, beside `github.com/google/uuid`.
- `config.Watcher` embeds `watchCore` by value (`internal/config/config.go:60-61`). `GetFloat` (`watchcore.go:406`) dereferences it, so a nil `cfgW` panics. That is why the lookup context below is built lazily, only once there is at least one unpooled id.

**TDD**: red-green required. The RED is Step 3's AC-2, lookup-error and OFFLINE cases, run on the pre-Step-2 tree. Each records a `GetOrder` call for the foreign `broker_order_id`.

**Covers**: — (behavior verified by Step 3: AC-2, AC-3, AC-5)

**Instructions**:

Binding constraints. The design makes these binding; the review loop checks O-4 and O-5 against them.

1. **Placement (D-6, O-4).** The pre-resolution runs **after** `s.mu.Unlock()` (`:1878`) and before
   the `for _, order := range candidates` loop (`:1881`). It reads only the local `brokerMap` and
   `candidates`. No `GetBrokerAccount` call may run while `s.brokersMu` or `s.mu` is held.
2. **Gate (D-1, D-2).** It runs only when `len(brokerMap) == 1`. All lookups in one tick share one
   `context.WithTimeout(ctx, s.brokerTimeout())`. Each distinct unpooled `order.AccountId` is looked
   up at most once. Verdicts live in a map local to the tick: no field on `TradingService`, no cache
   across ticks, no new mutex.
3. **Verdicts and tick semantics (D-3, D-7, O-5).**

   | Lookup result | Action |
   |---|---|
   | `errors.Is(err, pgx.ErrNoRows)` | Adopt the sole entry, as today (FR-5) |
   | Row found (`err == nil`), whatever its `is_active` or `broker_type` | Skip with the existing WARN `fill poll: no broker for account` (`order_id`, `account_id`) |
   | Any other error, including the batch deadline | Skip with the same WARN plus `"error", err` (fail closed, R-5) |

   A skipped order counts toward neither `polled` nor `failed`, like the existing `continue` at
   `:1896`. So a lookup error never makes a tick "failed", and a `GetOrder` failure stays the only
   way to fail a tick.

Edits:

a. Add the import `"github.com/jackc/pgx/v5"` to the third-party block of `trading.go` (`:18-26`).

b. Add one unexported method immediately after `pollFills`, before the `const (` block at `:1915`.
   Give it at most a 2-line comment that states the constraint (CLAUDE.md "How to Act" #5):
   ```go
   // fallbackLookups resolves, outside every lock, whether each unpooled account of a 1-entry pool has a
   // broker_accounts row; only an ErrNoRows verdict may adopt the sole entry (FR-3/FR-5).
   func (s *TradingService) fallbackLookups(ctx context.Context, brokerMap map[string]brokerPoolEntry, candidates []*tradingv1.Order) map[string]error {
   	if len(brokerMap) != 1 {
   		return nil
   	}
   	var lookups map[string]error
   	var lookupCtx context.Context
   	for _, o := range candidates {
   		if _, pooled := brokerMap[o.AccountId]; pooled {
   			continue
   		}
   		if _, seen := lookups[o.AccountId]; seen {
   			continue
   		}
   		if lookupCtx == nil {
   			var cancel context.CancelFunc
   			lookupCtx, cancel = context.WithTimeout(ctx, s.brokerTimeout())
   			defer cancel()
   			lookups = map[string]error{}
   		}
   		_, err := s.accountRepo.GetBrokerAccount(lookupCtx, o.AccountId)
   		lookups[o.AccountId] = err
   	}
   	return lookups
   }
   ```
   The shape is advisory, but the behavior is binding:
   - A 1-entry pool whose orders are all pooled reads neither `cfgW` nor `accountRepo`.
   - A 0-entry or 2-or-more-entry pool reads neither.

   The `defer cancel()` sits inside the loop, but it runs at most once because of the `lookupCtx ==
   nil` gate. The service's `.golangci.yml` enables `govet`, `errcheck`, `staticcheck`, `ineffassign`,
   `unused` and `sloglint`, and not `gocritic`, so `deferInLoop` is not checked. If the Step 2 lint run
   flags it anyway, hoist the context creation. First collect the distinct unpooled ids, then return
   `nil` if there are none, else create one context, `defer cancel()`, and look each id up. The lazy
   behavior above stays binding.

c. In `pollFills`, insert `lookups := s.fallbackLookups(ctx, brokerMap, candidates)` right after
   `s.mu.Unlock()` (`:1878`).

d. Replace the fallback body at `:1884-1893`. Keep the existing `if !ok` WARN at `:1894-1897`
   unchanged. The `entry, ok := …` line stays as it is.
   ```go
   if !ok {
   	if err, looked := lookups[order.AccountId]; looked {
   		if errors.Is(err, pgx.ErrNoRows) {
   			for _, e := range brokerMap {
   				entry = e
   				ok = true
   				break
   			}
   		} else if err != nil {
   			slog.WarnContext(ctx, "fill poll: no broker for account", "order_id", order.OrderId, "account_id", order.AccountId, "error", err)
   			continue
   		}
   	}
   }
   ```
   A row found (`err == nil`) leaves `ok == false`, so the order falls through to the existing WARN
   and `continue`. An id that has no `lookups` entry also falls through there. This happens only when
   the pool does not have exactly one entry, and it is today's behavior.

e. Leave these unchanged: `StartFillPoller`, `logTick`, `pollBracketLegFills` (it has no sole-account
   fallback: `:1938`, `:1950`), `resolveAccount` (`:364`), `LoadBrokerPool` (`:297`),
   `LoadInflightOrders` (`:345`) and `applyBrokerOrderStatus` (`:2209`).

Trading-domain notes (`step-constraints.md` §A):
- **Broker coverage:** the lookup does not depend on the broker. It is bounded by `broker.timeout_ms`
  whether the sole entry is ALPACA or IBKR. OFFLINE entries stay out of `brokerMap` (`:1856-1858`), so
  an order on an OFFLINE account is "unpooled". Because its row exists, it is skipped (D-3,
  `@AC-8 @feature-157` preserved).
- **Trading mode gate:** not touched, because no order placement or submission path changes.
- **Order type coverage:** unaffected by this step.
- **Fill state completeness:** `applyBrokerOrderStatus` is untouched. PARTIALLY_FILLED and FILLED
  handling on pooled accounts is unchanged and pinned by Step 3 AC-5.

Header propagation (§B): no new outbound gRPC call. `GetBrokerAccount` is a DB read on the existing pool.

**Verification**:
```bash
( cd services/xstockstrat-trading && GOWORK=off go build ./... && GOWORK=off go vet ./internal/service/ \
  && GOWORK=off go test ./internal/service/ -race -count=1 \
  && GOWORK=off golangci-lint run --modules-download-mode=mod )
git diff -U0 origin/main-dev -- services/xstockstrat-trading/internal/service/trading.go | grep -nE "^@@.*func \(s \*TradingService\) (StartFillPoller|logTick)" ; test $? -eq 1
grep -n "fallbackLookups\|pgx.ErrNoRows" services/xstockstrat-trading/internal/service/trading.go
```
The whole `internal/service` package must pass with no edit to an existing test: the call-site
audit in Step 3 found no reaching site. The diff `grep` must find no hunk header inside
`StartFillPoller` or `logTick`. Treat that grep as advisory: if a hunk header names a neighbouring
function, confirm by reading the diff.

---

### Step 3 — test: Fill-poller fallback tests (AC-2, AC-3, AC-5, lookup error, OFFLINE, distinct ids, zero-lookup guard)

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/internal/service/trading_fill_poll_fallback_test.go` — create (confirmed absent: `ls` → No such file)

**Reviewers**: xstockstrat-trading owner — fill detection, broker API safety

**Codebase Evidence**:
- **Call-site audit (D-8, O-1).** Every test-file `pollFills(` site was opened this session. A site
  reaches the new lookup only if the pool snapshot has exactly 1 non-OFFLINE entry **and** an
  in-flight order whose `AccountId` is absent from it. None does:

  | File:line | Pool / orders | Verdict |
  |---|---|---|
  | `trading_bracket_adoption_test.go:92` (`newAdoptHarness` `:69-87`) | Built on `newLegPollSvc`. `orders` is empty (`trading_bracket_leg_poll_test.go:66`), and the file has no `.orders` write (grep) | does not reach |
  | `trading_bracket_leg_poll_test.go:124,125,177,198,202-204,244,274,288,310,325,336,355,379,400,430,481,510,528` | All on `newLegPollSvc` (`:122,174,196,240,272,428,507` and inline), so `orders` is empty | does not reach |
  | `trading_bracket_leg_poll_test.go:557` (`TestLegPoll_AC6_TickRecordUnchangedByLegs`, `:550-556`) | Pool `acc-6`, and the order is on `acc-6` | pooled, does not reach |
  | `trading_order_race_test.go:30` (`notCancelableSvc`, `trading_cancel_not_cancelable_test.go:25-38`) | Pool `acct-1`, and the order is on `acct-1` | pooled, does not reach |
  | `trading_rate_limit_test.go:385` (`newRateLimitHarness` `:157-195`, test `:365-372`) | Pool `acct-1` (`:192-194`), and the orders are on `acct-1` | pooled, does not reach (feature-347 `@AC-34` timing unaffected) |
  | `trading_reconciliation_test.go:560` (`newTestReconciliationService` `:176`, a 1-line wrapper over `newTestReconciliationServiceWithIntents` `:184`) | `orders` is empty in the `:184` struct literal (`:197`) | does not reach |
  | `trading_telemetry_test.go:612-613` (`runPartialThenFill`) | Pool `acc-45`, and the order is on `acc-45` | pooled, does not reach |
  | `trading_telemetry_test.go:688,690` (`TestPollFills_TickRecordUsesInjectedClock`) | Pool `acc-6`, and the order is on `acc-6` | pooled, does not reach |
  | `trading_telemetry_test.go:744` ("fill_poller idle") | 0-entry pool, no orders | does not reach |
  | `trading_telemetry_test.go:749` ("fill_poller skipped") | **0-entry pool** with an unpooled order. `cfgW` and `accountRepo` are nil | does not reach, because of the `len(brokerMap) == 1` gate. This is also an existing guard: if the gate were wrong, this site would panic on the nil `accountRepo` |

  No call site needs an `accountRepo` fake, so no existing test file is edited. `grep -ln "recover()"`
  in the package found only `trading_bracket_test.go` and `trading_offline_test.go`, and neither
  calls `pollFills(`. This is the fails.md (2026-11-16, alpaca-adaptive-rate-limit) check.
- Harness, all of which exists before Step 2:
  - `newLegPollSvc(brokers, repo, ledger)` (`trading_bracket_leg_poll_test.go:63-68`). It sets
    `cfgW: &config.Watcher{}` and `orders: map[string]*tradingv1.Order{}`, and leaves `accountRepo` nil
    (O-8).
  - `floatCfg` (`trading_bracket_adoption_test.go:47-53`) builds a snapshot `config.Watcher` with
    `broker.timeout_ms`.
  - `fakeBroker` (`trading_bracket_test.go:28`). `GetOrder` (`:66-73`) records into `getOrderCalls`
    and panics when `getOrderFn` is nil. The precedent for an "unexpected GetOrder" `getOrderFn` is
    `trading_bracket_adoption_test.go:74-77`.
  - `captureLogs` (`trading_sync_test.go:16`) and `logsWithMsg` (`trading_telemetry_test.go:352`). The
    WARN-capture precedent is `trading_broker_owner_gate_test.go:150-160`.
  - Persistence and emit fakes for the AC-5 apply path: `persistedStatusDB` (`trading_telemetry_test.go:577`),
    `repository.NewTradingRepoWithDB`, `recordingLedgerClient`, `fakeNotifyClient`, and
    `waitForLedgerEvents` (`trading_order_state_audit_test.go:94`), as used by `runPartialThenFill`
    (`trading_telemetry_test.go:591-614`).
  - `telemetry.LoopTickOKMsg`, as asserted in `trading_telemetry_test.go:692`.
- **Account-repo fake.** The existing fakes cannot express the verdicts this step needs:
  - `offlineAccountRepo.GetBrokerAccount` (`trading_offline_test.go:44`) and
    `fixedAccountRepo.GetBrokerAccount` (`trading_owner_scope_test.go:315`) always return one fixed
    record.
  - `mockResumeAccountRepo.GetBrokerAccount` (`trading_resume_account_test.go:44-56`) returns a plain
    `fmt.Errorf("account %s not found")`, which is not `pgx.ErrNoRows`. It counts no calls and records
    no deadline.

  Changing any of them would change the semantics of their existing tests, so this step adds one
  small fake in the new file. It follows their shape: it embeds `repository.AccountRepository` for
  interface satisfaction, as `trading_offline_test.go:32-33` does. This is DRY-compliant (C-18): there
  is no near-duplicate, because the miss mirrors the real repo's wrapping at `account_repo.go:108-110`.

**TDD**: red-green required. Run against the pre-Step-2 tree:
- These must **fail**, because today the sole fallback sends `GetOrder` for the foreign order:
  - `TestPollFills_KnownUnpooledAccountSkipped_AC2`
  - `TestPollFills_LookupErrorFailsClosed`
  - `TestPollFills_DistinctUnpooledIdsLookedUpOnce`. Today it also makes 0 lookups where 1 is wanted.
- These are **guards** that pass on today's code. They are labelled as guards in their doc comments,
  per the fails.md 2026-11-16 rule that every scenario gets a "does it fail today?" check:
  - `TestPollFills_LegacyAccountAdoptsSoleEntry_AC3`, apart from its one-lookup assertion, which is red today.
  - `TestPollFills_PooledFillHandlingUnchanged_AC5`.
  - `TestPollFills_NoLookupOnCommonPath`.

**Covers**: AC-2, AC-3, AC-5

**Instructions**:
1. Create `trading_fill_poll_fallback_test.go` (`package service`). Define:
   ```go
   // fallbackLookupRepo serves GetBrokerAccount for the pollFills fallback: a row per id, a forced error,
   // or the repo's own wrapped pgx.ErrNoRows for a miss; it records every call and whether it had a deadline.
   type fallbackLookupRepo struct {
   	repository.AccountRepository
   	mu         sync.Mutex
   	rows       map[string]*repository.BrokerAccountRecord
   	err        error
   	calls      []string
   	noDeadline int
   }
   ```
   `GetBrokerAccount(ctx, id)` locks, appends `id` to `calls`, and increments `noDeadline` when
   `ctx.Deadline()` reports none. It then returns `r.err` if that is set, `rows[id]` if present, and
   otherwise `fmt.Errorf("GetBrokerAccount %s: %w", id, pgx.ErrNoRows)`.

   Add one constructor helper, `fallbackSvc(t, brokers, repo)`. It returns
   `newLegPollSvc(brokers, &fakeBracketRepo{}, &legLedger{})` with `svc.accountRepo = repo`. Every
   test is built on `newLegPollSvc`, never on a bare `&TradingService{}` literal (O-8).

   C-13: the ids `6c9252af-393a-49a5-8af3-e36845249078`, `acct-owned-1`, `alpaca-default`, `ord-901`,
   `ord-902`, `ord-903`, `brk-901`, `brk-902` and `brk-903` come from `acceptance.feature`. They are
   scenario literals with **one consumer** (this file), so they stay inline as local `const`s.
   `internal/testdata/` holds no account or order fixture that matches them (`grep -n "^func \|^var "
   internal/testdata/*.go`).

2. **`TestPollFills_KnownUnpooledAccountSkipped_AC2`** (`@AC-2`, `@FR-3`, `@FR-4`). This test is red today.
   - Use a table over the sole pool entry `acct-owned-1`, with subtests `alpaca` (`alpacaType`) and
     `ibkr` (`ibkrType`). These cover both broker dispatch paths (§A broker coverage).
   - `fakeBroker.getOrderFn` returns `errors.New("unexpected GetOrder")`.
   - The repo has
     `rows["6c9252af-…"] = {ID: …, UserID: "", IsActive: false, BrokerType: alpacaType}`.
   - `svc.orders["ord-901"]` is `{OrderId: "ord-901", AccountId: "6c9252af-…", BrokerOrderId: "brk-901", Status: PARTIALLY_FILLED, Qty: 10, FilledQty: 4}`.
     The order is set directly in `svc.orders`, which is equivalent to the `LoadInflightOrders`
     hydration at `trading.go:345-355`.
   - Call `svc.pollFills(ctx)` once.
   - Assert:
     - `fb.getOrderCalls` does not contain `"brk-901"`.
     - Exactly one WARN `fill poll: no broker for account` has `order_id == "ord-901"` and
       `account_id == "6c9252af-…"`, and has no `error` key.
     - `svc.orders["ord-901"]` still has `Status == PARTIALLY_FILLED` and `FilledQty == 4`.
     - `repo.calls == ["6c9252af-…"]`.
   - Add a third subtest, `offline row`. The row has `BrokerType: int32(commonv1.BrokerType_BROKER_TYPE_OFFLINE)`
     and `IsActive: true`, and the sole entry is ALPACA. It must give the same assertions (D-3).

3. **`TestPollFills_LegacyAccountAdoptsSoleEntry_AC3`** (`@AC-3`, `@FR-5`). This is a guard, except
   for the lookup count.
   - The repo has no `"alpaca-default"` row.
   - The sole entry `acct-owned-1` (ALPACA) has a `getOrderFn` that returns
     `&broker.BrokerOrder{Status: "new"}` for `"brk-902"`.
   - The order is `ord-902` on `alpaca-default`, with `brk-902`, status NEW.
   - Set `svc.repo = repository.NewTradingRepoWithDB(&persistedStatusDB{})`, `svc.ledger = &recordingLedgerClient{}`
     and `svc.notify = &fakeNotifyClient{}`, as `runPartialThenFill` does.
   - Assert:
     - `fb.getOrderCalls == ["brk-902"]`. The status-applied path runs as today: with the same status
       NEW, `applyBrokerOrderStatus` is the same-status no-op at `trading.go:2218`, so the order stays NEW.
     - `repo.calls == ["alpaca-default"]`, which is red today.

4. **`TestPollFills_LookupErrorFailsClosed`** (R-5, D-7, O-5). This test is red today.
   - Set `svc.cfgW = floatCfg(map[string]float64{"broker.timeout_ms": 250})`.
   - Set `repo.err = errors.New("db down")`.
   - Use the AC-2 order and a sole ALPACA entry whose `getOrderFn` returns "unexpected GetOrder".
   - Assert:
     - There is no `GetOrder` call.
     - Exactly one WARN `fill poll: no broker for account` has an `error` attribute containing `"db down"`.
     - `repo.noDeadline == 0`: the batch is bounded by `broker.timeout_ms`, not unbounded (R-1).
     - Exactly one `telemetry.LoopTickOKMsg` record exists, with `state == "skipped"`. The tick is
       **not** failed, so the order counts toward neither `polled` nor `failed`.

5. **`TestPollFills_DistinctUnpooledIdsLookedUpOnce`** (D-2). This test is red today.
   - Two orders, `ord-a` and `ord-b`, are both on the deactivated `6c9252af-…`, with broker order ids
     `brk-a` and `brk-b`.
   - Assert:
     - `len(repo.calls) == 1`.
     - There is no `GetOrder` call.
     - There are two WARNs, one per order.

6. **`TestPollFills_PooledFillHandlingUnchanged_AC5`** (`@AC-5`, `@FR-4`). This is a guard.
   - Use a table that matches the Examples:
     - `PARTIALLY_FILLED`: broker status `"partially_filled"`, filled 4.
     - `FILLED`: broker status `"filled"`, filled 10.
   - Both rows use `FilledAvgPrice: 101.25`.
   - Order `ord-903` is on `acct-owned-1` (the pooled sole entry), with `brk-903`, NEW, Qty 10.
   - Use the same repo, ledger and notify fakes as case 3.
   - Assert:
     - `fb.getOrderCalls == ["brk-903"]`.
     - `svc.orders["ord-903"]` has the expected `Status`, `FilledQty` and `FilledAvgPrice == 101.25`.
     - `len(repo.calls) == 0`.
   - Use `waitForLedgerEvents(t, ledger, 1)` before the asserts if the emit is asynchronous, as at
     `trading_telemetry_test.go:614`.

7. **`TestPollFills_NoLookupOnCommonPath`** (O-6; guards feature-347 `@AC-34` and feature-157 `@AC-8`).
   Subtests:
   - **(a) 1-entry pool, every order pooled.** `cfgW` is set to `nil` after construction, to prove
     the lazy context reads no config.
   - **(b) 0-entry pool** with an unpooled order.
   - **(c) 2-entry pool** (`acct-owned-1`, `acct-owned-2`) with an order on `6c9252af-…`.

   Each subtest asserts `len(repo.calls) == 0`. (b) and (c) also assert the existing
   `fill poll: no broker for account` WARN and no `GetOrder`.

8. Use `slog.WarnContext`-captured JSON only via `captureLogs`. Do not add a new log helper.

**Verification**:
```bash
( cd services/xstockstrat-trading && GOWORK=off go test ./internal/service/ -race -count=1 -run 'TestPollFills_(KnownUnpooledAccountSkipped_AC2|LegacyAccountAdoptsSoleEntry_AC3|LookupErrorFailsClosed|DistinctUnpooledIdsLookedUpOnce|PooledFillHandlingUnchanged_AC5|NoLookupOnCommonPath)' -v )
( cd services/xstockstrat-trading && GOWORK=off COVERPKGS=$(go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') && GOWORK=off go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" && go tool cover -func=coverage.out | grep "^total:" )
( cd services/xstockstrat-trading && GOWORK=off golangci-lint run --modules-download-mode=mod )
grep -rn "type fallbackLookupRepo" --include="*_test.go" services/xstockstrat-trading | wc -l   # expect 1 (C-13: single declaration site)
```
- The first command must show every listed test `PASS`, and the guard comments must be present.
- The second command is a CI-parity run (`.github/workflows/ci.yml:377-378`, threshold 40 at `:334`).
  Its total must be at least 40%, but it does **not** measure this step. `internal/service` is excluded
  from `COVERPKGS`, so no coverage threshold applies to the new code. The behavioral proof is the first
  command's named `-run` list, which must cover every case in Instructions 2–7.
- Lint must be clean.

---

### Step 4 — migration: `013_deactivate_ownerless_broker_accounts`

**Status**: `done`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql` — create
- `services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql` — create

**Reviewers**: DBA — migration NNN numbering (no gaps, no conflicts), up+down pair present, run-order compliance with `scripts/db-migrate.sh`; xstockstrat-trading owner — broker API safety, fill detection

**Codebase Evidence**:
- `ls services/xstockstrat-trading/migrations/` ends at `012_bracket_legs.{up,down}.sql`, so `013` is
  next. `origin/main-dev` has the same tip (`git ls-tree`).
- No other feature claims `013`: `git log --remotes -- 'services/xstockstrat-trading/migrations/013*'`
  returned nothing.
- Table DDL is `002_broker_accounts.up.sql`:
  - `is_active BOOLEAN NOT NULL DEFAULT TRUE` (`:6`), `user_id TEXT NOT NULL` (`:7`),
    `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()` (`:10`).
  - The partial index `broker_accounts_active_idx … WHERE is_active = TRUE` (`:14`).
  - `credentials_enc` became nullable in `008_offline_accounts.up.sql`.
- SQL shape to mirror: `DeactivateBrokerAccount` (`account_repo.go:114-121`),
  `SET is_active = FALSE, updated_at = NOW() WHERE id = $1`.
- Header style: `012_bracket_legs.up.sql:1-2` (`-- Migration: …` / `-- Service: xstockstrat-trading — feature …`).
- Comment-only no-op downs:
  - `services/xstockstrat-trading/migrations/010_normalize_tif.down.sql`, the in-service precedent
    ("-- No-op: the normalization is data-cleanup…").
  - `services/xstockstrat-analysis/migrations/029_seed_fundamentals_blend_strategy.down.sql`
    ("a down may delete only rows it can prove it wrote").
- Gate scripts (fails.md 2026-11-18, "grep the gate scripts for the service's tip literal"):
  - `scripts/migration-rerun.py` lists `trading` in `SCHEMAS` (`:31`). Its clean-end-state check pins
    only `ingest`, `analysis` and `config` (`:1114`). `PRE_224` (`:38`) and `REPLAYS` (`:53-59`) do not
    name trading.
  - No `scripts/migration-assertions/*.sql` file mentions `broker_accounts` (grep). So no earlier
    assertion pins the old table contents, and the fails.md:4124 rule ("a data migration must edit
    every earlier assertion…") requires no edit.
  - `scripts/check-migration-order.py` checks that the new version is above the base max and unique.
  - `scripts/check-migration-contract.py` applies only to `-- contract-of:` files. 013 is not one.
- Run order: `config → ledger → identity → marketdata → trading → …` (`docs/patterns/database.md:38`).
  013 reads only `trading.broker_accounts`, so it has no cross-schema dependency.

**TDD**: N/A (migration; the replay proof is Step 5's CI assertion)

**Covers**: —

**Instructions**:
1. Create `013_deactivate_ownerless_broker_accounts.up.sql`:
   ```sql
   -- Migration: 013_deactivate_ownerless_broker_accounts.up.sql
   -- Service: xstockstrat-trading — feature 379: deactivate, never re-own, pre-feature-312 owner-less rows (no caller was recorded).
   UPDATE trading.broker_accounts
   SET is_active = FALSE, updated_at = NOW()
   WHERE user_id = '' AND is_active;
   ```
   - Modify no other column, and especially not `user_id` (feature-312 `@AC-2`, feature-315 `@AC-1`)
     or the halt columns (feature-169 `@AC-1`).
   - Touch no other table. In-flight `trading.orders` rows are left as they are (FR-4).
   - The predicate excludes rows the migration has already changed, so a re-run is a no-op (FR-2,
     AC-4). No `IF EXISTS` or quiesce is needed: feature 312 gates every write on a non-empty caller,
     so no concurrent writer creates `user_id = ''` rows (recon.md § Risks).
2. Create `013_deactivate_ownerless_broker_accounts.down.sql`, comment-only:
   ```sql
   -- Migration: 013_deactivate_ownerless_broker_accounts.down.sql
   -- Service: xstockstrat-trading — feature 379: deliberate no-op; a predicate cannot tell the rows 013 deactivated from rows already inactive, and reactivating them restores the defect.
   -- Rollback: an operator UPDATE by the ids captured before apply (feature 379 context.md, "Pre-migration id capture (D-4)").
   ```
3. Do not add `-- contract-of:` (013 is not a contract migration). The files must not use `${`, so
   that `render-migrations.sh` envsubst passes them through unchanged.

**Verification** (offline; no database is started):
```bash
ls services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql
ls services/xstockstrat-trading/migrations/ | grep -c '^013_'   # expect 2
grep -n "SET is_active = FALSE, updated_at = NOW()" services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql
grep -n "WHERE user_id = '' AND is_active;" services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql
grep -c "user_id *=" services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql   # expect 1 (only in WHERE; never SET)
grep -vE '^\s*(--|$)' services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql | wc -l   # expect 0 (comment-only)
grep -n '\${' services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.*.sql; test $? -eq 1
git fetch --no-tags origin main-dev && python3 scripts/check-migration-order.py origin/main-dev
```
Then read both files. The down has no inverse statement by design, which is the reviewed exception
(product-spec § Fix Scope; design D-5).

---

### Step 5 — test: CI replay assertion `scripts/migration-assertions/trading-013.sql`

**Status**: `done`
**Service**: `xstockstrat-trading` (`scripts/migration-assertions/`)
**Files**:
- `scripts/migration-assertions/trading-013.sql` — create (confirmed absent: `ls scripts/migration-assertions/` lists no `trading-*`)

**Reviewers**: DBA — migration NNN numbering, up+down pair present, run-order compliance with `scripts/db-migrate.sh`; xstockstrat-trading owner — broker API safety

**Codebase Evidence**:
- `scripts/migration-rerun.py`:
  - `assertion_names()` (`:575-576`) globs every `scripts/migration-assertions/*.sql`.
  - `split_assertions` (`:562-572`) puts every file that does not match `fixtures-*` and is not a
    `config-NNN` file into the post-recovery set. That set runs at `:1119-1120`, after
    `db-migrate.sh up` ends clean (`:1112-1117`).
  - `psql_cmd` (`:397-398`) runs with `ON_ERROR_STOP=1`.

  So a new file is picked up with **no script edit**.
- CI job `migration-rerun` (`.github/workflows/ci.yml:955-991`) runs on TimescaleDB pg16 when the
  path filter matches `migrations`. This is the live proof. `/sdd-execute` never starts a database
  (spec-template § Migration step verification).
- Pattern to mirror: `scripts/migration-assertions/ingest-017.sql`:
  - A post-state `DO $$ … RAISE EXCEPTION … $$` block.
  - A replay of the up inside `BEGIN; … ROLLBACK;` against a `CREATE TEMP TABLE … ON COMMIT DROP AS`
    snapshot, using `\ir ../../services/xstockstrat-<svc>/migrations/<file>.up.sql`.
  - The down, also inside its own `BEGIN … ROLLBACK`.
- Fixture-in-transaction rule (insights.md:4283): states that must not persist in the shared rerun
  DB go inside the transaction, and every statement in the migration must be re-runnable. 013's
  single `UPDATE` is re-runnable.
- No pre-existing fixture inserts `trading.broker_accounts` (grep of `scripts/migration-assertions/`
  and `scripts/migration-rerun.py`). Required columns without a default are `id`, `display_name`,
  `broker_type` and `user_id` (`002_broker_accounts.up.sql:2-7`). `credentials_enc` is nullable since `008`.

**TDD**: N/A. The SQL assertion runs only against a live DB in the CI `migration-rerun` job, which
the offline executor may not start. It is red by construction before Step 4, because the `\ir`
target is missing, and Step 4 precedes it.

**Covers**: AC-1, AC-4

**Instructions**:
1. Header lines:
   `-- trading 013 deactivate_ownerless_broker_accounts (feature 379: AC-1, AC-4): run by migration-rerun.py after pass 3.`
   `-- Fixtures live inside each BEGIN ... ROLLBACK, so nothing persists in the shared rerun DB.`
2. **Post-state block.** A `DO $$` block raises if
   `SELECT count(*) FROM trading.broker_accounts WHERE user_id = '' AND is_active` is greater than 0.
3. **AC-1 block** (`BEGIN; … ROLLBACK;`):
   - INSERT three rows, each with `updated_at = '2026-05-31 00:00:00+00'`:
     - `('6c9252af-393a-49a5-8af3-e36845249078', 'Alpaca 1', 1, TRUE /*is_paper*/, TRUE /*is_active*/, '')`
     - `('acct-owned-1', 'Owned', 1, TRUE, TRUE, 'user-42')`
     - `('acct-ownerless-old', 'Old', 2, TRUE, FALSE, '')`
   - Snapshot `trading.broker_accounts` into the temp table `trading_013_before`, covering every column.
   - `\ir ../../services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql`.
   - Then a `DO $$` block raises unless all of these hold:
     - There is no active `user_id = ''` row.
     - `6c9252af-…` has `is_active = FALSE`, `user_id = ''`, and an `updated_at` that differs from
       the snapshot. Every other column is unchanged.
     - `acct-owned-1` and `acct-ownerless-old` are unchanged in every column against the snapshot
       (`IS DISTINCT FROM` over the whole row).
     - No row outside the three fixtures changed.
   - **Replay:** snapshot again into `trading_013_after1`, `\ir` the up a second time, and raise if
     any row's `is_active` or `updated_at` differs from `trading_013_after1`.
   - **Down:** `\ir` the `.down.sql` and raise if any row differs from `trading_013_after1`. The down
     is a no-op.
   - `ROLLBACK;`
4. **AC-4 block** (`BEGIN; … ROLLBACK;`):
   - INSERT only `acct-owned-1` (active, `user-42`) and `acct-ownerless-old` (inactive, `''`).
     Neither matches the up's predicate.
   - Snapshot, `\ir` the up, `\ir` the up again, and raise if any row's `is_active` or `updated_at`
     differs from the snapshot. Both runs must succeed (`ON_ERROR_STOP=1`).
   - `ROLLBACK;`
5. Every `RAISE EXCEPTION` message starts with `trading 013:` and names the AC, as `ingest-017.sql` does.

**Verification** (offline; the live run is the CI `migration-rerun` job):
```bash
ls scripts/migration-assertions/trading-013.sql
test -f "$(dirname scripts/migration-assertions/trading-013.sql)/../../services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql"
test -f "$(dirname scripts/migration-assertions/trading-013.sql)/../../services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql"
test "$(grep -c '^BEGIN;' scripts/migration-assertions/trading-013.sql)" = "$(grep -c '^ROLLBACK;' scripts/migration-assertions/trading-013.sql)"
grep -c "trading 013: AC-1\|trading 013: AC-4" scripts/migration-assertions/trading-013.sql   # expect >= 2
grep -n 'glob.glob(os.path.join(ASSERTIONS, "\*.sql"))' scripts/migration-rerun.py
```
These checks are structural only. AC-1 and AC-4 are **not** proven locally, and no coverage
threshold applies to a SQL assertion. The live proof is the CI job `Migration rerun (idempotent
replay)`, which must pass on the integration PR. Record its run link in `context.md` at integration
and close the matching Open Thread there. Until then, AC-1 and AC-4 count as unverified.

---

### Step 6 — docs: Trading service docs for the narrowed fallback, migration 013 and the `broker.timeout_ms` coupling

**Status**: `pending`
**Service**: `xstockstrat-trading`
**Files**:
- `services/xstockstrat-trading/CLAUDE.md` — modify
- `services/xstockstrat-trading/docs/reconciliation.md` — modify

**Reviewers**: none

**Codebase Evidence**:
- `services/xstockstrat-trading/CLAUDE.md:46-49` is the **Broker-account owner gate** paragraph. It
  ends with "`LoadBrokerPool` skips an owner-less (`user_id = ''`) account with a WARN, so it never
  enters the broker pool."
- `services/xstockstrat-trading/CLAUDE.md:86` is the Config Keys row
  `| broker.timeout_ms | int | 5000 | Timeout of each Alpaca request and each signed IBKR request. Read live before every request (brokerCallTimeout) and applied as the deadline of each attempt. |`.
- `services/xstockstrat-trading/docs/reconciliation.md:3-20` is § Order Status Reconciliation. It
  documents `pollFills` (`:5`) and the feature-347 per-poll deadline (`:16-20`), and it does **not**
  document the sole-account fallback (grep of `sole` finds nothing).
- Correction to recon.md: recon cited `docs/reconciliation.md:48` for the `LoadBrokerPool`
  owner-less skip. That text is in `CLAUDE.md:48`. `reconciliation.md:44-48` covers
  `KnownBrokerOrderIDs`. The docs edit therefore targets `CLAUDE.md:46-49` and
  `reconciliation.md` § Order Status Reconciliation.

**TDD**: N/A (docs)

**Covers**: —

**Instructions**:
1. In `CLAUDE.md`, append to the owner-gate paragraph (`:46-49`):
   - Trading migration `013` (feature 379) deactivated the pre-feature-312 active owner-less rows.
     It never re-owns them.
   - The `LoadBrokerPool` skip stays as the guard for any future owner-less row.
2. In `CLAUDE.md`, extend the `broker.timeout_ms` row (`:86`) with one sentence (D-10, O-7). The key
   also bounds the batch of `GetBrokerAccount` lookups the fill poller makes for its sole-account
   fallback, one deadline per tick. So raising the key also raises the worst-case DB wait per tick
   while the DB is degraded (design § Open Risks "Timeout coupling").
3. In `reconciliation.md` § Order Status Reconciliation, add one paragraph after `:20`:
   - The sole-account fallback applies only when the pool holds exactly one non-OFFLINE account. It
     applies only to an order whose `account_id` has **no** `trading.broker_accounts` row, such as
     the legacy `alpaca-default` (migration `003`).
   - An order whose account has a row but is not pooled (inactive, OFFLINE, or skipped at load) is
     skipped with the WARN `fill poll: no broker for account`.
   - A lookup error also skips the order, with the same WARN plus `error`, and fails closed. Such
     skips count as neither polled nor failed, so the tick is not failed.
   - Orders on deactivated accounts keep their status, are never cross-polled, and log the WARN on
     every tick (feature 379, FR-3/FR-4).
4. Keep each addition factual. Add no history narration beyond the feature reference (CLAUDE.md "How to Act" #5).

**Verification**:
```bash
grep -n "013" services/xstockstrat-trading/CLAUDE.md | grep -i "owner"
grep -n "broker.timeout_ms" services/xstockstrat-trading/CLAUDE.md | grep -i "fallback\|GetBrokerAccount"
grep -n "sole-account fallback\|no broker for account" services/xstockstrat-trading/docs/reconciliation.md
```
Each command must print at least one line.

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._

### Step 2 — Verification fence re-specced (2026-11-30)
- **Spec said**: line 1 of the Verification block ran `cd services/xstockstrat-trading && …` in the top-level shell, so lines 2-3 resolved their repo-root paths from the service directory.
- **Actual**: operator decision B on the Step 2 blocker. A separate `respec(fix-trading-broker-accounts)` commit (`5d5aab5d7`) wrapped line 1 in a subshell `( cd services/xstockstrat-trading && … )`; lines 2-3 now run from the repo root. No other step text changed.
- **Disposition**: operator-approved re-spec (sequential-mode §5.3/§5.7).

### Step 2 — Step 3 guard (a) needs an IBKR sole entry (2026-11-30)
- **Spec said**: Step 3 Instruction 7(a) sets `cfgW` to `nil` on a 1-entry pool whose orders are all pooled.
- **Actual**: with an ALPACA sole entry the pooled `GetOrder` goes through `alpacaCallContext` → `brokerTimeout()` and panics on the nil `cfgW` (observed in the Step 2 RED run, `trading.go:2953`), independent of the new lookup. The RED/GREEN copy of the Step 3 test used an IBKR sole entry for (a), for which `alpacaCallContext` reads no config. Step 2's own code is unaffected.
- **Disposition**: carried to Step 3 — build subtest (a) on `ibkrType` (the instruction leaves the broker type open).

### Step 3 — Verification fence re-specced (2026-11-30)
- **Spec said**: lines 1-3 of the Verification block each ran `cd services/xstockstrat-trading && …` in the top-level shell. Line 1 moved the shell, so every later relative `cd` and the line-4 repo-root `grep` failed.
- **Actual**: operator decision A on the Step 3 blocker. A separate `respec(fix-trading-broker-accounts)` commit (`dc2d11e85`) wrapped the `cd` lines in subshells. The operator note named only line 1. Lines 2 and 3 were wrapped too, because with line 1 alone, line 2 still moves the shell, line 3's `cd` fails (lint silently skipped) and line 4 prints 0. That would miss the re-spec's stated goal ("lines 2-4 run from the repo root"). No other step text changed.
- **Disposition**: operator-approved re-spec (sequential-mode §5.3/§5.7). The extension to lines 2-3 is reported for operator confirmation.

### Step 3 — guard (a) on an IBKR sole entry; single-consumer test helpers (2026-11-30)
- **Spec said**: Instruction 7(a) leaves the sole entry's broker type open. The instructions name one fake (`fallbackLookupRepo`) and one constructor helper (`fallbackSvc`).
- **Actual**: (a) uses `ibkrType`, per the Step 2 deviation above. The new file also adds small helpers used only there: a `getOrders` method on `fakeBroker` (a race-safe read of `getOrderCalls`), `unexpectedGetOrderBroker`, `ownerlessOrder`, `orderSnapshot` and `noBrokerWarns`. No existing test file is edited.
- **Disposition**: in-scope helpers in the step's own file (C-13 single consumer).

### Step 4 — Order gate run on an unreferenced probe commit (2026-11-30)
- **Spec said**: the last Verification line runs `python3 scripts/check-migration-order.py origin/main-dev` before the step commit.
- **Actual**: the gate diffs `origin/main-dev...HEAD`, so before the commit it saw neither new file. The specced run (`.sdd-logs/v-1.log`, exit=0) printed `order-gate: ok — 0 new migration(s)`, which proves nothing about 013. The same script was then run unchanged in a throwaway detached worktree, at an unreferenced `git commit-tree` object holding the staged files (`aa5299304`, no ref moved, worktree removed). It printed `A services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.up.sql` and `order-gate: ok — 1 new migration(s), each above the base maximum` (`v-2.log`, exit=0). No database was started.
- **Disposition**: CI-equivalent fallback. The same script and base ref were used, and CI's PR run repeats the check on the real commit.

### Step 5 — Silent `test` lines checked per line; no local SQL run (2026-11-30)
- **Spec said**: the six Verification lines are structural checks, and the live proof is CI `migration-rerun`.
- **Actual**: the block's exit status is that of its last line (`v-2.log`, exit=0), and its three `test` lines print nothing whether they pass or fail. A separate per-line run (`v-3.log`) confirmed them: `up-rc=0`, `down-rc=0`, `balance-rc=0` (2 `BEGIN;` / 2 `ROLLBACK;`), and no `${`. The SQL was neither parsed nor executed locally, because no database is started, so a syntax error would show up first in CI.
- **Disposition**: supplementary offline check. AC-1 and AC-4 stay unverified until CI `migration-rerun` passes on the integration PR.
