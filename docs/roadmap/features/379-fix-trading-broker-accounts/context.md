# Context: fix-trading-broker-accounts  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (2), fails.md (3) — see the 2026-12-02 entries keyed `fix-trading-broker-accounts`.
**Scenario promotion (C-16)**: All 5 `@AC-*` are DUP in services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature (`@feature-379`); its description's report citation (:7) is repointed automatically. No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/379-fix-trading-broker-accounts/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect` (`git show a47de0e9:docs/reports/2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md`).
**Open threads**: AC-1's post-deploy check (no `LoadBrokerPool: account has no owner` log on the first dev boot after 013) was never recorded, and nobody counted NEW/PARTIALLY_FILLED orders on DO staging account 6c9252af-393a-49a5-8af3-e36845249078, which would now WARN every tick. Any disposition path for owner-less accounts or their orders must respect the 2026-12-01 ruling that admins must not see other users' accounts (no admin cross-user read or UI), and must not auto-cancel or expire in-flight orders; the D-4 rollback id list stays in context.md § "Pre-migration id capture (D-4)", which 013's down.sql:3 points at.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: The defect report asked only for a data cleanup. The fix shipped two changes. First, trading migration `013` deactivates (and never re-owns) every active `user_id = ''` broker account; its down migration is a deliberate no-op. Second, the `pollFills` sole-account fallback is narrowed: when the pool holds exactly one account, it is adopted only for an order whose `account_id` has **no** `broker_accounts` row. Deactivating the rows alone could not fix the real harm. That harm was a *foreign* `broker_order_id` sent through the only remaining trader's broker client, with the result applied to an order that trader does not own (product-spec.md@a47de0e9:16-19). AC-1's cross-polling Then was moved to AC-2 for exactly this reason (acceptance.feature:3). The only real row was one paper ALPACA account on DO staging (`6c9252af-…`). Homelab staging had none, and no production instance exists.

**Why (irrecoverable rationale, incl. operator rulings)**:
- **Deactivate, not re-own.** A headerless registration recorded no caller, so any owner would be a guess and would break feature 312's owner-trust model (product-spec.md@a47de0e9:82-84).
- **No-op down.** A reactivation keyed on a predicate cannot tell the rows 013 deactivated from rows that were already inactive, and reactivating them would restore the defect. So rollback is an operator `UPDATE` by captured id (product-spec.md@a47de0e9:132-136; design.md@a47de0e9:23).
- **No quiesce and no reader risk.** Feature 312 gates every write on a non-empty caller, so no concurrent writer can create `''` rows. The only readers of `is_active` are the pool and owner-scoped reads, which already hide owner-less rows (recon.md@a47de0e9:88-89).
- **Fix in `pollFills`, not at hydration.** Only `pollFills` covers the runtime `DeregisterBrokerAccountSvc` path, which removes the pool entry but leaves the account's orders in `s.orders`. That path reproduces the cross-poll with no owner-less row and no restart (recon.md@a47de0e9:30,77-80; R-4).
- **Fail closed on a lookup DB error.** Falling back on an error would recreate the forbidden cross-account `GetOrder` (R-5). Such a skip counts as neither polled nor failed, because counting it as failed could make `failed > polled` and would change what `@AC-6 @feature-294` means (D-7/R-7, debate.md@a47de0e9:25,41).
- **Lookup bounded by `broker.timeout_ms`, not `alpacaCallContext`.** `alpacaCallContext` is unbounded for an IBKR sole entry, and a literal timeout would breach the no-hardcoded-values rule (R-1). The accepted cost: raising the key for slow broker HTTP also raises the worst-case DB stall per tick (design.md@a47de0e9:122).
- **Operator rulings:**
  - Standing authorization (2026-11-30): the design gate auto-approves once rounds ≥ 2, with no Floor breach and no blocking objection. *Every* impl-spec review warning must be addressed, or recorded as an Open Thread with its reason (context.md@a47de0e9:34-35).
  - The production row count was waived: "production out of scope, never launched" (product-spec.md@a47de0e9:46,156).
  - 2026-12-01: "no production instance is running", so the D-4 captures for DO production and homelab production were ruled not applicable (context.md@a47de0e9:284).
  - 2026-12-01: DBA sign-off on 013 was granted by the operator acting as DBA ("you got it, not a blocker") (context.md@a47de0e9:286).
  - Verification re-specs were approved by operator decisions B (Step 2) and A (Step 3) (context.md@a47de0e9:145,154).
  - The corrected C-16 promotion plan was operator-approved (context.md@a47de0e9:188-196).

**Rejected alternatives & why** (debate.md@a47de0e9:35-42; design.md@a47de0e9:111-118):
- R-1: bound the lookup with `alpacaCallContext` or a literal. Lost because `alpacaCallContext` is unbounded on IBKR and a literal breaks the config rule.
- R-2: a process-lifetime positive or negative verdict cache. Lost because per-tick pre-resolution already bounds the cost with no mutex or invalidation state (C-18). Recon had argued "row exists" is stable once seen (recon.md@a47de0e9:82); YAGNI won.
- R-3: an in-memory known-ids set maintained at LoadBrokerPool/Register. Lost because it needs a new repo method and write hooks, and goes stale against rows written out of process.
- R-4: exclude the orders at hydration in `LoadInflightOrders`. Lost because it misses the runtime Deregister path.
- R-5: fall back to the sole account on a DB error. Lost because it re-creates the FR-3 defect.
- R-6: throttle the orphan WARN to once per order. Lost because it adds per-order state and changes what AC-2 observes on later ticks.
- R-7: count a lookup error as a failed poll. Lost because `failed` could exceed `polled`, breaking the `@AC-6` counter meaning.
- R-8: one `WHERE id = ANY($1)` batch query. Lost because it needs a new repo method for an N that is almost always 0 or 1.
- Reusing `offlineAccountRepo`, `fixedAccountRepo` or `mockResumeAccountRepo` as the test fake. Lost because none returns a wrapped `pgx.ErrNoRows`, counts calls or records the deadline, and changing them would alter their own tests (implementation-spec.md@a47de0e9:363-374).

**Scars & gotchas (build-time)**:
- **Nil `cfgW` panics through another path.** Setting `cfgW = nil` to prove "no config read" panics anyway when the sole entry is ALPACA: the pooled `GetOrder` goes `alpacaCallContext` → `brokerTimeout()` (`trading.go:2953` on the execute-time tree; `brokerTimeout` is now at `:2994`), unrelated to the new code. Guard (a) had to use an IBKR sole entry (implementation-spec.md@a47de0e9:750-753). `config.Watcher` embeds `watchCore` by value, so a nil watcher panics in `GetFloat`. That is why the lookup context is created lazily (implementation-spec.md@a47de0e9:187).
- **`trading_telemetry_test.go:749` is a tripwire.** It has a 0-entry pool, an unpooled order and a nil `accountRepo`, so it panics if the `len(brokerMap) == 1` gate ever regresses. Production code has no nil-guard because `main.go` always wires `accountRepo` (context.md@a47de0e9:75; design.md@a47de0e9:59).
- **The migration order gate passed vacuously.** `scripts/check-migration-order.py` diffs `origin/main-dev...HEAD`, so run before the commit it printed "0 new migration(s)" and proved nothing. Real proof came from a throwaway `git commit-tree` probe in a detached worktree (implementation-spec.md@a47de0e9:765-768).
- **Bare `cd` broke Verification blocks again.** The fences in Steps 2 and 3 failed as one shell, and each needed an operator blocker decision. Fixing only the line the operator named would have left Step 3's lint silently skipped and the final grep printing 0 (implementation-spec.md@a47de0e9:745-758).
- **Step 5's `test` lines print nothing either way.** The block's exit status was only its last line's (implementation-spec.md@a47de0e9:770-773).
- **The promotion planner read a stale file.** It read main-dev's triage-era `acceptance.feature`, so the main session rebuilt the C-16 plan from the branch (context.md@a47de0e9:190,195).
- **The executor could not run the D-4 capture.** The worktree agent has no operator DB credentials, no `doctl`, and homelab is tailnet-only behind sops. The gate was therefore defined as blocking the **merge**, not the commit, so Steps 2–6 could proceed (context.md@a47de0e9:129; implementation-spec.md@a47de0e9:65-69).
- **Local tooling mismatch.** The host's golangci-lint v2.5.0 shadows the pinned v2.14.0 on PATH, so `/root/go/bin` had to be prepended (context.md@a47de0e9:120,146).
- **379 is the first caller to tell a missing row from a DB error.** Before it, the only not-found caller (`DeregisterBrokerAccountSvc`) mapped any error to `NotFound` (recon.md@a47de0e9:35).

**Permanent deviations (shipped contradicts design)**:
- Design said build red tests first (build order item 1) → shipped Step 2 (service) before Step 3 (test) → because F-05 forbids committing a step whose own Verification fails; red-first was kept inside the TDD cycle instead (design.md@a47de0e9:103-107; implementation-spec.md@a47de0e9:27-31).
- Design said reaching call sites get an `ErrNoRows`-default fake that reuses `offlineAccountRepo` or `fixedAccountRepo` → shipped: no existing site reaches the path, so no existing test was edited, and one new single-consumer `fallbackLookupRepo` plus helpers was added → because the existing fakes cannot express the verdicts (design.md@a47de0e9:76-77; implementation-spec.md@a47de0e9:344,363-374,760-763).
- Design said verify 013 with up/up/down/up through `scripts/db-migrate.sh` → shipped the CI `migration-rerun` SQL assertion `scripts/migration-assertions/trading-013.sql` (whole-row snapshot diffs inside `BEGIN … ROLLBACK`) → because the executor may not start a DB, and the glob picks the file up with no script edit (design.md@a47de0e9:26; context.md@a47de0e9:72-74).
- Design said capture ids in dev, prod and homelab → shipped 2 captured and 2 ruled not applicable → because of the operator's no-production-instance ruling (design.md@a47de0e9:24,125; context.md@a47de0e9:279-285).
- Design said guard (a) runs on a 1-entry all-pooled pool with no broker type fixed → shipped on IBKR → because of the nil-`cfgW` panic above.
- The design called `brokerCallTimeout(s.cfgW)` directly; shipped code calls the method form `s.brokerTimeout()`. This is behaviorally identical, recorded so it does not read as a drift.
- Design said update `reconciliation.md:48` → the owner-less skip text was actually in trading `CLAUDE.md:48`, so the docs landed there and in reconciliation.md § Order Status Reconciliation (recon.md@a47de0e9:40; context.md@a47de0e9:81).
- **Intended behavior narrowing (D-3).** Unpooled orders on OFFLINE accounts, or on active accounts left out of the pool, were cross-polled through a sole account before this fix and are now skipped. No promoted @AC covered the old fallback (recon.md@a47de0e9:64; debate.md@a47de0e9:21).

**Cross-feature signal (visible only post-launch)**:
- **Feature 312 left a cleanup behind.** It added the write gate and the `LoadBrokerPool` skip but left the existing violating rows. The cleanup became a separate defect report and a full SDD cycle (report:56-58). This is the same class as fails.md:3130 (a fix assumed to reach existing rows).
- **Recurrences of existing ledger rules:** a bare `cd` in Verification (fails.md:4153) and the stale-main-dev promotion planner (fails.md:4237). Both recurred here despite the recorded rules. A third recurrence of the trailing-exit Verification trap (fails.md:4166) also appeared.
- **Overlap with 322.** Feature 322 shared `trading.go` and trading `CLAUDE.md`; the edits were disjoint and checked at Step 6 (context.md@a47de0e9:184).

**Deferred follow-ons**:
- **Orphan in-flight orders.** Orders on deactivated accounts log `fill poll: no broker for account` on every tick indefinitely. A future feature may dedupe or rate-limit that WARN, or give operators a disposition path for those orders. Not allocated (context.md@a47de0e9:57; design.md@a47de0e9:127).
  - **Conflict flag with the 2026-12-01 operator ruling** (315 context.md:12,83: admins must NOT see other users' accounts). The "operator disposition path", and product-spec's deferred "UI/agent surface for operators to manage owner-less accounts" (product-spec.md@a47de0e9:154), must not be built as an admin cross-user account or order read or UI. Owner-less rows belong to no user, so only a runbook or DB-level operator action fits the ruling. Re-confirm with the operator before scoping.

#### Unresolved operational follow-ups

**Substantive**
- **Keep the rollback id list (dangling-pointer risk).** `services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql:3` points to "feature 379 context.md, 'Pre-migration id capture (D-4)'". The rewritten context.md MUST keep a section with that exact heading, containing:
  - DO staging: `6c9252af-393a-49a5-8af3-e36845249078`, captured by the operator 2026-12-01; only the id was recorded.
  - Homelab staging: `0 rows`, captured 2026-12-01.
  - DO production and homelab production: not applicable, per the operator's 2026-12-01 no-production-instance ruling.
  - Rollback: `UPDATE trading.broker_accounts SET is_active = TRUE, updated_at = NOW() WHERE id IN ('6c9252af-393a-49a5-8af3-e36845249078')`.
  - Source: context.md@a47de0e9:279-286. This list is the *only* rollback source.
- **AC-1's last Then was never observed live.** Nothing records that the first xstockstrat-trading boot on dev after 013 logged no `LoadBrokerPool: account has no owner, skipping account` (context.md@a47de0e9:93,137,282).
- **Orphan orders on `6c9252af-…` were never counted.** No one checked whether DO staging holds NEW or PARTIALLY_FILLED orders on that account. If it does, they now WARN every tick. Operator read-only check: `SELECT order_id, status FROM trading.orders WHERE account_id = '6c9252af-393a-49a5-8af3-e36845249078' AND status IN (…NEW, PARTIALLY_FILLED…)`.

**Low-weight**
- **CI run link missing.** The `migration-rerun` run link was never recorded. Only "migration-rerun CI job green" is stated (context.md@a47de0e9:94,109,286).
- **Durable suite cites the doomed report.** `services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature:7` names `docs/reports/2026-11-20-…-defect.md`. Re-point it to `docs/roadmap/features/379-fix-trading-broker-accounts/`.
- **Retained feature files cite the report.** `docs/roadmap/features/379-fix-trading-broker-accounts/feature.md:5,18` and `acceptance.feature:2` cite the report, so they dangle after the prune. `feature.md:57`'s "Next Action" is also stale.
- **Production.** The line says "re-check if a production DB exists" (context.md@a47de0e9:284). A production DB built from migration 001 makes 013 a no-op, so this matters only if a pre-312 data dump is ever restored.
- **Debate objections never formally closed.** O-4 to O-8 stayed `open` in debate.md. The spec satisfied them (implementation-spec.md@a47de0e9:51-57), so this is moot once debate.md is deleted.

#### Ledger candidates

### insights.md
- [NEW] design
  - Pattern: A "sole resource" fallback that adopts the only pool entry for an unresolved key must tell "unknown key" (legacy/default, which adopts) apart from "known but excluded" (inactive, OFFLINE or skipped, which is skipped). Do it with an existence lookup with three verdicts: `ErrNoRows` adopts, a row skips, any other error skips (fail closed). The lookup runs only on the exact condition where the fallback fires (a 1-entry pool and an unpooled order). It runs once per distinct id per tick, after every lock is released, under one batch deadline from the existing timeout key, with a tick-local map and no cache. Skips count toward neither polled nor failed.
  - Evidence: `services/xstockstrat-trading/internal/service/trading.go:1881-1947`; debate.md@a47de0e9:19-28 (D-1, D-3, D-6, D-7) and :35-42 (R-2, R-5, R-7, R-8).
  - Rule it implies: Never let "absent from the in-memory pool" stand for "has no account". Guard the fallback at the consumer, not at the loader (R-4: runtime deregistration bypasses hydration), and gate the extra I/O so the common path makes zero calls, proved by a counting fake.
- [NEW] design (migration)
  - Pattern: For an irreversible data-cleanup migration with a no-op down, a read-only id capture per environment, taken before apply into `context.md`, is the rollback source. It gates the **merge** that ships the migration to each environment, not the commit. An unreachable environment records `not captured — <reason>`, which blocks only its named merge, so authoring is not stalled. The down's comment points to the capture.
  - Evidence: debate.md@a47de0e9:22 (D-4); implementation-spec.md@a47de0e9:61-69; context.md@a47de0e9:126-137,279-286; `013_…down.sql:3`. Extends insights.md:4701 (no-op down), which covers only the down.
  - Rule it implies: A no-op-down data migration ships only with a per-environment pre-apply id capture and a rollback `UPDATE`, recorded where the down's comment points. That capture must survive archival.

### fails.md
- [DUP:fails.md:4153] assumption: bare `cd` in Verification blocks recurred in Steps 2 and 3. Each needed an operator blocker decision and a re-spec commit (`5d5aab5d7`, `dc2d11e85`), and the impl-spec review (7 WARNs) did not catch it. This is recurrence #2, so propose promoting the rule to a binding Constitution rule (spec template or impl-spec review check).
- [DUP:fails.md:4237] assumption: the scenario promoter read the stale main-dev `acceptance.feature` again, and the main session had to rebuild the plan (context.md@a47de0e9:190,195). Recurrence, so propose a binding fix in the promoter.
- [DUP:fails.md:4166] assumption: Step 5's silent `test` lines, where the block exit status is the last line's (implementation-spec.md@a47de0e9:770-773).
- [NEW] migration
  - Mistake: The spec put `python3 scripts/check-migration-order.py origin/main-dev` in a Verification that runs before the step's commit. The gate diffs `origin/main-dev...HEAD`, so it reported "ok — 0 new migration(s)" and proved nothing about 013.
  - Evidence: implementation-spec.md@a47de0e9:587,765-768 (probe `git commit-tree` `aa5299304` in a detached worktree gave "1 new migration(s)").
  - Rule it implies: Any gate that diffs against HEAD runs after the commit, or on a probe commit object, and the Verification must assert the new-file count is ≥ 1, never just "ok".
- [NEW] assumption
  - Mistake: A guard test meant to prove "the new code reads no config" set `cfgW = nil`. It panicked through an unrelated pre-existing path on the same tick: an ALPACA pooled `GetOrder` → `alpacaCallContext` → `brokerTimeout()`.
  - Evidence: implementation-spec.md@a47de0e9:750-753; `trading.go:1907`.
  - Rule it implies: A nil-dependency guard must pick inputs where no other path in the tick touches that dependency (here an IBKR sole entry), or use a counting fake. Trace the whole tick, not just the new function.

#### Reports

### Report lessons — 2026-11-20-trading-broker-accounts-ownerless-rows-cleanup-defect.md (triaged, feature:379-fix-trading-broker-accounts)
- [NEW] fails.md, scope-creep/assumption
  - Mistake: The report framed an orphaned-data defect as data-only: "Expected: deactivate or re-own", with a candidate migration (report:28-29,56-58). Yet its own Observed list named a code-path harm: the sole-account cross-poll (report:19-21). That code path (`pollFills` treating "not pooled" as "no account") is also reachable with no bad data, through runtime `DeregisterBrokerAccountSvc`. Deactivating the rows would have left the cross-poll in place. Separately, feature 312 introduced the gate that strands the rows without cleaning them up.
  - Evidence: acceptance.feature:3 ("deactivation is not enough to satisfy it on its own"); recon.md@a47de0e9:77-80; related to fails.md:3130.
  - Rule it implies: When a defect report's symptoms include a behavior (not just a stale row), triage must ask "is this path reachable without the bad data?" and scope a code guard as well as the cleanup. A write-gate feature that strands existing violating rows ships their cleanup or explicitly allocates it.
- Excluded: the observed behavior, repro SQL, `trading.go` line evidence and the "012" candidate number (drifted to 013). All are recoverable from the fix commit, migration 013 and the durable suite.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- TRADING-* candidate: `DeregisterBrokerAccountSvc` deactivates the row and deletes the pool entry but leaves that account's NEW/PARTIALLY_FILLED orders in `s.orders`. They keep reaching `pollFills` (now skipped with a WARN on every tick) and are never purged (recon.md@a47de0e9:30,77; design R-4). Any new pool-keyed consumer must handle orders whose account is no longer pooled.
- TRADING-* test-harness candidate: `config.Watcher` embeds `watchCore` by value, so a nil `cfgW` panics in `GetFloat`. Any non-IBKR broker call goes through `alpacaCallContext` → `brokerTimeout()` and reads `cfgW` (implementation-spec.md@a47de0e9:187,752).
- Not routed: the sole-account fallback contract itself, already documented in `services/xstockstrat-trading/docs/reconciliation.md:22-29`.

#### Excluded
- FR-1 to FR-5, the consumer-surface statement and broker/environment coverage → retained `acceptance.feature` and the durable suite `services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature`.
- The 6 numbered steps, edit snippets and test case list → git history, `trading_fill_poll_fallback_test.go` and `trading.go:1881-1947`.
- Migration SQL and the assertion structure → `013_*.sql` and `scripts/migration-assertions/trading-013.sql`.
- The `broker.timeout_ms` coupling and the narrowed fallback → trading `CLAUDE.md:50,88` and `docs/reconciliation.md:22-29`.
- Line-number hints, re-verification tables and the call-site audit table (D-8) → stale, or derivable by grep.
- The C-16 PRESERVE list → design-time, with no CHANGE or EXTEND, so nothing durable is lost.
- The status timeline and the 322 overlap → `feature.md` and git.
- Tooling-detection logs (`.sdd-logs`) → ephemeral.

#### Scenario promotion plan
- The source `acceptance.feature` has **5** `@AC` tag lines: :5, :17, :27, :36, :43.
- AC-1: DUP @feature-379 (`services/xstockstrat-trading/acceptance/fix-trading-broker-accounts.feature:10`)
- AC-2: DUP @feature-379 (same file:22)
- AC-3: DUP @feature-379 (:32)
- AC-4: DUP @feature-379 (:41)
- AC-5: DUP @feature-379 (:48)
- All five match the source verbatim; only `@feature-379` was added. NEW: 0. STALE: 0.
- Header fix: the durable file's line 7 cites the defect report. Re-point it to `docs/roadmap/features/379-fix-trading-broker-accounts/`.

#### Self-verify
I re-read product-spec.md, recon.md, debate.md, design.md and implementation-spec.md (all @a47de0e9) against the synthesis.
- **Captured:**
  - All D-1 to D-10 and R-1 to R-8 reasoning.
  - Every Open Risk (timeout coupling, the DB outage signal, rollback capture, capture in every environment, manual site classification, the orphan WARN).
  - All Deviation Log entries.
  - The recon-only facts: the runtime Deregister path, no reader depending on an active owner-less row, no concurrent writer so no quiesce, and no prior caller separating no-row from DB error.
  - The FR-1 decision basis and the D-3 narrowing.
- **Borderline, left out on purpose:**
  - product-spec's "owner-less rows are invisible to every user-facing read since 312" (product-spec.md@a47de0e9:108-112). This is derivable from 312's owner-scoped reads.
  - The AC-3 and AC-5 "guard vs red" labels (implementation-spec.md@a47de0e9:376-385). They are recoverable from the test doc comments.
  - `logTick` writing a `skipped` state when nothing was reached (implementation-spec.md@a47de0e9:173-174,457). This is recoverable from `logTick` and the test.
- **Verdict: complete.** One condition: the rewritten context.md must keep the "Pre-migration id capture (D-4)" section verbatim (ids and rollback SQL), because `013_…down.sql:3` depends on it.
#### Verify round 1 folds
- **Why the fix writes no fill, cancel or expiry to in-flight orders on deactivated accounts (FR-4)**: the broker-side truth for an unreachable account is unknown (product-spec.md@a47de0e9:97-100). Any future disposition feature must not auto-cancel or expire them on that basis.
- Accepted cost (O-3, debate.md@a47de0e9:51): a legacy `alpaca-default` order in a 1-account pool costs one primary-key lookup every tick, indefinitely, with no TTL and no negative cache — the price of rejecting R-2/R-8.

#### Pre-migration id capture (D-4)

Chronological; the final state is the "D-4 gate status" line (the earlier "Still open" lines were resolved by the lines after them). Kept verbatim from context.md@a47de0e9:279-286 because `services/xstockstrat-trading/migrations/013_deactivate_ownerless_broker_accounts.down.sql:3` points here; this is the only rollback source for migration 013.

- homelab staging: **captured 2026-12-01 by the operator** — `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active;` on database `xstockstrat-staging` via `psql "$DATABASE_URL"` from the homelab host → `0 rows`. Matches the O-11 expectation. 013 is a no-op here; nothing to roll back.
- Still open: DO staging (blocks the integration PR to `main-dev`), DO production and homelab production (block the `/promote` PR that carries 013).
- DO staging (dev app): **captured 2026-12-01 by the operator** — `SELECT id FROM trading.broker_accounts WHERE user_id = '' AND is_active;` on database `xstockstrat-staging` → 1 row: `6c9252af-393a-49a5-8af3-e36845249078`. Matches the O-11 expectation. Only the id was captured (display_name/broker_type/is_paper/created_at not recorded). Rollback for this environment: `UPDATE trading.broker_accounts SET is_active = TRUE, updated_at = NOW() WHERE id IN ('6c9252af-393a-49a5-8af3-e36845249078')`. Post-deploy check applies: after 013 deploys to dev, the next xstockstrat-trading boot logs no `LoadBrokerPool: account has no owner, skipping account`.
- Staging captures complete (DO staging, homelab staging) → the D-4 gate on the integration PR to `main-dev` is satisfied. Still open: DO production and homelab production (block the `/promote` PR that carries 013).
- DO production and homelab production: **not applicable — operator statement 2026-12-01: no production instance is running**, so there is no production `trading.broker_accounts` table to capture from and 013 has no production rows to deactivate. If a production instance is created later, it starts from an empty schema (migrations from 001) and, since feature 312 blocks owner-less writes, can hold no owner-less row — 013 is then a no-op. Re-check this line before `/promote` only if a production database exists by then.
- D-4 gate status: all four environments resolved (2 captured, 2 not applicable). The gate no longer blocks the integration PR or `/promote`. Remaining before merge: DBA sign-off on 013.
- **DBA sign-off on migration `013_deactivate_ownerless_broker_accounts`: granted 2026-12-01 by the operator, acting as DBA** ("you got it, not a blocker"). Approval Flow (DB migration: DBA + service owner) satisfied for this feature. With D-4 resolved and the migration-rerun CI job green, #1669 is clear to merge into `main-dev` once its CI is green on the current head.
