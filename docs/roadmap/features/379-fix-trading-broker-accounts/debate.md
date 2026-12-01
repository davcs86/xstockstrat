# Debate Register: fix-trading-broker-accounts

**State**: approved
**Mode**: full
**Rounds run**: 2 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-30 | /sdd-batch | 5 | 5 | 0 | 3 | 0 | yes |
| 2 | 2026-11-30 | /sdd-batch | 5 | 3 | 3 | 5 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | The sole-account fallback guard is a per-tick pre-resolution in pollFills, used only when len(brokerMap)==1. Before the candidate loop it calls s.accountRepo.GetBrokerAccount once per distinct unpooled account_id, under one batch context bounded by brokerCallTimeout(s.cfgW) called directly (not through alpacaCallContext). Verdicts: ErrNoRows means adopt, a found row means skip with the existing WARN, any other error means skip (fail closed) with the WARN plus an error attribute. | trading.go:1482-1487 (alpacaCallContext returns an unbounded ctx for IBKR); trading.go:2952 (brokerCallTimeout(cfgW)); trading.go:1884-1896; account_repo.go:100; bracket_repo.go:164 | settled |
| D-2 | 1 | There is no persistent verdict cache, positive or negative. Verdicts live in a tick-local map only. | Adversary r1 Objection 5 (C-18 YAGNI). The proposer accepted variant B in r1's 'Strongest risk' section. | settled |
| D-3 | 1 | OFFLINE accounts and active accounts excluded from the pool have rows, so their unpooled orders are skipped by the guard and no longer cross-polled through the sole account. This is stated as intended scope, consistent with @AC-8 @feature-157, and covered by a unit case. | trading.go:1857-1859; adversary r1 Objection 3 | settled |
| D-4 | 1 | Capturing the pre-migration id list in context.md, read-only through operator-db-access.md, is a precondition gate before the merge that ships 013. It is not a trailing doc step. | Adversary r1 Objection 6; 013 reaches every environment through the deploy migration run | settled |
| D-5 | 1 | Migration 013 deactivates rows with user_id='' AND is_active (idempotent), and its down is a comment-only no-op. Rollback is an operator UPDATE by captured id. | account_repo.go:114 (DeactivateBrokerAccount shape); services/xstockstrat-analysis/migrations/029_seed_fundamentals_blend_strategy.down.sql precedent | settled |
| D-6 | 2 | Pre-resolution collects distinct unpooled ids from the `candidates` slice only after s.mu.Unlock(). No GetBrokerAccount call runs while s.mu or brokersMu is held. | trading.go:1862 (brokersMu released), :1878 (s.mu released); adversary r2 C-11 objection | settled |
| D-7 | 2 | A lookup DB error skips the order, counts toward neither polled nor failed, and does not mark the tick failed. The WARN with an `error` attribute is the outage signal, and StartFillPoller/logTick get no hunk. | @AC-6 (GetOrder failure stays the only failed-tick trigger); adversary r2 alternative analysis (failed could exceed polled) | settled |
| D-8 | 2 | The O-1 audit uses the corrected site list: 6 test files (adoption:92, bracket_leg_poll x21 via newLegPollSvc, order_race:30, rate_limit:385, reconciliation:560, telemetry x6). telemetry:744-749 (empty pool) and :606/:682 (pooled ids) do not reach the path. trading_bracket_test.go has no site. Sites that reach the path get an ErrNoRows-default accountRepo fake. | grep -c pollFills( this session; trading_telemetry_test.go:744-749; trading_bracket_leg_poll_test.go:63-67 | settled |
| D-9 | 2 | New tests are built on newLegPollSvc with an injected accountRepo and a fakeBroker 'unexpected GetOrder' fn. A counting-fake case asserts zero GetBrokerAccount calls for a 1-entry all-pooled pool, a 0-entry pool and a 2-entry pool. | trading_bracket_adoption_test.go:74-77 precedent; trading.go:2952-2953 (cfgW dereference); @AC-34/@AC-8 guard | settled |
| D-10 | 2 | The O-2 per-tick orphan WARN and the O-3 residual lookup cost are explicitly accepted. A context.md Open Thread records a future WARN-dedupe or operator-disposition follow-up. The broker.timeout_ms Config Keys row is updated to document the DB-batch coupling. | trading.go:1894-1896 (existing 0/2+-pool behavior); FR-3/AC-2; R-2; adversary r2 docs-drift objection | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Bounding the fallback DB lookup with alpacaCallContext or a hardcoded timeout literal | alpacaCallContext is unbounded for an IBKR sole entry, and a literal breaches the no-hardcoded-values config rule | locked |
| R-2 | 1 | A process-lifetime positive or negative verdict cache on TradingService | Per-tick pre-resolution bounds the cost without the added mutex or invalidation state (C-18) | locked |
| R-3 | 1 | An in-memory known-account-ids set maintained at LoadBrokerPool/Register (alternative A) | Needs a new repo method and write-path hooks, loses GetBrokerAccount reuse, and goes stale against rows created out of process | locked |
| R-4 | 1 | Hydration-time exclusion in LoadInflightOrders | Misses the runtime DeregisterBrokerAccountSvc path, which leaves orders in s.orders (trading.go:3606-3611) | locked |
| R-5 | 1 | Falling back to the sole account on a lookup DB error | Recreates the cross-account GetOrder that FR-3 forbids | locked |
| R-6 | 2 | Throttling the orphan-order WARN once per order id per process | Adds per-order state (C-18) and changes the AC-2 observable on later ticks | locked |
| R-7 | 2 | Counting a fallback lookup DB error as a failed poll in the tick | `failed` could exceed `polled` and the @AC-6 counter meaning would change; the WARN error attribute carries the outage signal | locked |
| R-8 | 2 | A single `WHERE id = ANY($1)` batch query for fallback ids | Needs a new repo method and loses GetBrokerAccount reuse, for N that is almost always 0 or 1 (C-18, R-3 reasoning) | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Spec must enumerate, by grep across the 7 pollFills( test files (including trading_bracket_adoption_test.go:82-92), every test that reaches a 1-account pool with an unpooled order, and give it an accountRepo fake. The nil accountRepo in newLegPollSvc would otherwise panic. | no | closed @ round 2 (Corrected site list verified by grep this session (6 test files, not 7; no trading_bracket_test.go site; telemetry:744-749 has an empty pool and cannot reach the path). The spec classifies each site and gives every reaching site an ErrNoRows-default fake; no production nil-guard.) |
| O-2 | 1 | The repeated per-tick WARN for FR-4 orphan orders must be explicitly accepted or logged as a follow-up. | no | closed @ round 2 (Explicitly accepted: the per-tick WARN matches existing 0/2+-pool behavior and is FR-3's required observable; a context.md Open Thread records the dedupe/disposition follow-up.) |
| O-3 | 1 | The residual one query per tick per distinct FR-5 legacy id, while the pool has 1 account, must be explicitly accepted. | no | closed @ round 2 (Explicitly accepted: at most 1 PK lookup per distinct legacy id per tick, only with a 1-account pool; no TTL or negative cache (R-2).) |
| O-4 | 2 | The impl-spec must state the lock-free pre-resolution placement (after s.mu.Unlock() at trading.go:1878) as a binding constraint. | no | open |
| O-5 | 2 | The impl-spec must record the lookup-error tick semantics (neither polled nor failed; tick not failed) and cover them with the DB-error unit case. | no | open |
| O-6 | 2 | The impl-spec must include the counting-fake zero-GetBrokerAccount test for 1-entry all-pooled, 0-entry and 2-entry pools. | no | open |
| O-7 | 2 | The broker.timeout_ms Config Keys row in the trading CLAUDE.md must be updated for the DB-batch coupling. | no | open |
| O-8 | 2 | New tests must use newLegPollSvc (non-nil cfgW) with an injected accountRepo, not bare TradingService literals. | no | open |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
