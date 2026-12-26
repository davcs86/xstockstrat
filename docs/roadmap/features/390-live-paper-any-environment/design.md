# Design: live-paper-any-environment

**Created**: 2026-12-24
**Rounds**: 11 — rounds 10–11 are the UI port addendum at the end of this file (quick mode, second round at the owner's request). Rounds 1–9: (full; the cap of 5 was overridden by the owner at the round-5 gate; termination: approved)
**Approved by**: user @ 2026-12-24 (round-9 gate, recorded in context.md)
**Grounded in**: recon.md
**Debate register**: debate.md — every decision below cites its `D-n`; the register row carries the
`path:line` evidence. Where this file and a register row differ, the later-numbered register row wins.

Path aliases: `S` = `services/xstockstrat-trading/internal/service/trading.go`,
`B` = `services/xstockstrat-trading/internal/broker`, `UI` = `services/xstockstrat-ui/src`.

---

## Chosen Approach

Paper or live becomes a property of the broker account, chosen at registration and never changed.
The environment name decides nothing. Real-money trading is gated by one boot variable and by the
user's trading permission. A reconciliation failure affects only its own account.

### 1. The account is the only source of the mode

- `trading.broker_accounts.is_paper` is the single source. The pool entry carries `isPaper` and the
  display name; `resolveTradingMode` and `environmentIsPaper` are deleted, with the config key
  `trading.broker.paper` (D-1, D-12).
- `RegisterBrokerAccountRequest.trading_mode = 5` is required; UNSPECIFIED is `InvalidArgument`. The
  deprecated bool stays ignored (D-2). `GetTradingEnvironment` is kept: field 1 is deprecated and
  always UNSPECIFIED, `live_trading_enabled = 3` is added (D-3).
- `PlaceOrder`: a stated mode that contradicts the account is `InvalidArgument`; a live, non-offline
  account requires `TRADING_MODE_LIVE`; paper and offline orders may omit it (D-42, replaces D-4).
- Sole-account fallbacks never cross modes (D-14). IBKR ids are checked against the mode by the `DU`
  prefix at registration and credential update (D-13). A credential update cannot revive a
  deregistered account (D-37).
- Records derived from an account take its mode: orders, fills, bracket legs, syncs, the offline
  recompute (D-1). Portfolio sets `Position.trading_mode` in the repository scan (D-22).

### 2. Live-trading switch

- `LIVE_TRADING_ENABLED` is read once at boot by trading only; exactly `true` enables it (D-7).
- With it off, a live account stays pooled with its real broker type and a nil client. The switch is
  checked before credentials are decrypted. One `routable()` predicate replaces the OFFLINE tests at
  the loop sites, the fill poller and the bracket watchdog skip such accounts, and one test runs every
  loop and every gated RPC against a nil-client live entry (D-7, D-31c, D-36).
- Gated RPCs return `FailedPrecondition`: register, place, replace, confirm, snapshot, cancel,
  credential update, resume. Deregister and reads are not gated (D-8).
- Delivery: a GitHub *environment* variable on `staging`, passed by the deploy workflow to the release
  script, which accepts `true`/`false`, defaults to `false` and writes it as a pipeline-owned key.
  `TRADING_MODE` leaves compose and the pipeline (D-20, D-33).
- Deploy guards: the workflow refuses an image commit whose trading service has no switch, and its
  `validate` job fails when the variable resolves at repository or organisation level (D-20, D-40).
- The release script is first ported to tested Python in its own PR to `main-dev` (D-33, D-47).

### 3. Trading permission and gate order

- `RequireTradingScope` (scope bit `0x08`, trader and admin roles) returns `PermissionDenied`
  "trading scope required for a live account" on `RegisterBrokerAccount`,
  `UpdateBrokerAccountCredentials`, `PlaceOrder` and `ReplaceOrder` when the account is live. Offline
  accounts registered as live follow the same rule. Cancel, deregister, reads and the internal flatten
  are not gated (D-41).
- `PlaceOrder` order of checks: resolve account → ownership → role → live switch → mode assertion →
  offline branch → halt → block → `platform.trading_state` (D-39, D-41).
- `ReplaceOrder`: found → ownership → role → live switch → status → halt → block → `trading_state` →
  broker id → resolve account → time-in-force → refused edits (§9) → intent (D-58).
- A live registration writes ledger event `account.live_registered` on `account:{account_id}` and one
  WARNING alert to the owner, both best-effort (D-45).

### 4. Reconciliation isolation

- The platform-wide escalation is deleted: `escalateSystemic`, its config forwarder, the counter, the
  `systemic_threshold_pct` key and the poller's write grant. The empty internal-caller allowlist and
  its denial path stay (D-11, R-8).
- A confirmed mismatch halts the one account, as today.
- An account whose broker reads fail on `trading.reconciliation.unreachable_ticks` consecutive ticks
  (default 10, effective `max(value, 1 + grace_ticks)`) is **blocked** in memory: `PlaceOrder` and
  `ReplaceOrder` are refused, cancel and the emergency flatten work. The block lifts on the first
  clean tick. One CRITICAL alert when it starts, one WARNING when it lifts, category
  `broker_connectivity` (D-9, D-10, D-17, D-18, D-24, D-25, D-29, D-32).
- Failure classification: cancelled context → nothing counted; rejected credentials or a rate-limit
  refusal → the tick is skipped; anything else counts. The adapters type the two sentinels (D-19). An
  IBKR flatten refused by a rate-limited handshake halts first and keeps retrying (D-34).
- `BrokerAccount.broker_unreachable = 13` reports the block through one mapper used by every response
  site (D-30).
- One config migration (number derived when written and re-derived before the integration merge):
  deletes `broker.paper` and `reconciliation.systemic_threshold_pct`, seeds
  `reconciliation.unreachable_ticks`. It is one file, extended by a later step, applied nowhere before
  the integration merge. Each part lands with the reader change it serves (D-12, D-31, D-53f).

### 5. Portfolio and analysis

- `GetPortfolio` and `GetPnL` with no mode answer when the summed rows have one mode and return
  `InvalidArgument` "trading_mode is required" when they have more than one (D-23).
- `Portfolio.trading_mode = 18` lets the UI group cross-account views (D-6).
- `GetAttributionRequest.trading_mode = 4` and `QueryPnLPatternsRequest.trading_mode = 6` are required
  selectors (D-5).
- Alert texts: portfolio names account ids and the mode; trading names `<display name> (<mode>)`
  (D-24).

### 6. Consumer surfaces (C-14)

**UI `/trader`** (D-16, D-21, D-26, D-38, D-41, D-43):
- The registration forms take Paper/Live with nothing preselected. Live is disabled with a reason
  when live trading is off or unknown, or the user lacks the trading permission (`/api/auth/me` gains
  `canTrade`; `AccountContext.liveBlockedReason`).
- The mode badge is on the selector, account rows and the ticket; the deployment badge goes away.
- A live broker order opens "Place live order?" and sends the frozen request once. Paper orders and
  offline records send at once.
- Every edit sheet shows the account and mode; a live broker edit opens "Change live order?"; the
  sheet resets when the order id changes.
- Cross-account views show Paper, Live and "Mode unknown" groups with separate totals.
- Account rows show the blocked state.

**UI `/insights`**: one shared Paper/Live control on the performance dashboard, attribution and P&L
patterns. It opens on Live when an active live account exists; nothing is preselected or queried while
the accounts list is loading or failed (D-16, D-26).

**Agent**: `manage_account` and `manage_offline_account` take `mode` (`"paper"`/`"live"`), required
when registering; `list_accounts` reports the mode and blocked state; `manage_offline_account`
`record_order` refuses an account that is not offline (D-15, D-35).

### 7. Bracket watchdog after a restart (stopgap)

Only the "entry order not in memory" branch of `flattenAndHalt` changes (D-44, D-49, D-53b):
- no order is sent; the one account is halted (`haltAccount` now reports whether it set the halt);
- the bracket row moves to FAILED keeping its own leg ids, so it acts once and a resume lasts;
- one CRITICAL alert; when the account was already halted, one `bracket` alert instead;
- the alert text ends with the leg sentence of D-53(b).

Automatic flatten from a stored order is rejected (R-18). The long-term fix is defect report 1.

### 8. Stop orders and brackets

`maybeSubmitBracket` returns, after its existing guard, when the order type is STOP, STOP_LIMIT or
TRAILING_STOP **and** the broker order carries no leg id. A filled standalone stop opens no bracket
row; an auto-sized stop-type entry with native legs keeps its row (D-59, R-24). Needed because the
rollout tells the owner to place standalone protective stops on live.

### 9. An edited order stays linked (FR-18)

Trading only; no proto, migration or config (D-54, D-57, D-58):
1. `BrokerOrder` gains `CreatedAt`, `ReplacedBy`, `Qty`, `LimitPrice`, `StopPrice`. One
   `AlpacaOrder.normalized()` mapping serves replace, single read and list. IBKR leaves them zero.
2. `ReplaceOrder` keeps the adapter's answer and adopts a non-empty broker id. The existing final
   upsert and the stored replay response carry it. `order.replaced` gains `broker_order_id` and
   `previous_broker_order_id`.
3. `UpsertOrder`'s `ON CONFLICT` also updates `qty`, `limit_price`, `stop_price`, `time_in_force`
   (resolves trading finding row 30). No caller passes a partial order.
4. Reconciliation skips an unmatched broker order whose raw status is `replaced` or
   `pending_replace` (§10 helper). A foreign edit still halts through its unknown successor.
5. `reconcileNotCancelable`, in this order: re-read error (unchanged) → `canceled` (unchanged) →
   `replaced` (read the successor under the one shared deadline; adopt its id, non-zero quantity and
   limit, and its stop price only for STOP/STOP_LIMIT; set `UpdatedAt`, persist as `cancel_link`,
   broadcast; then release) → `filled`/`expired`/`rejected` (unchanged) → anything else: release.
   Release = `ReleasePendingIntent`, restore the prior intent state, answer `Unavailable` "…cancel
   again". No second broker mutation (R-21). `releaseMutationIntent` is shared with the rate-limit
   refusal.
6. Refused on accounts that are not IBKR, paper and live, with `FailedPrecondition` "…cancel it and
   place a new order": any PARTIALLY_FILLED order, and any MARKET or LIMIT order with a stop price.

A replacement Alpaca rejects after the original filled is not handled: the account halts loudly
(D-57c, R-23, defect report 6).

### 10. Accounts with history (FR-19)

(D-55, D-58)
- The pool entry gains `registeredAt` from the account record's `CreatedAt`, at four build sites.
- `ignorableUnmatchedOrder(bo, registeredAt)`: true for raw `replaced`/`pending_replace`; otherwise
  true only when both times are non-zero, the order was created before the registration and its raw
  status is `filled`, `canceled`, `expired`, `replaced` or `rejected`. The status clause lands with
  the edit step, the time clause with the history step.
- After a successful registration of a non-IBKR account whose credentials are not known invalid,
  `syncAccountPositions` runs once in the background. It never fails or delays the registration.
- The position check compares through `qtyApproxEqual` at both sites.
- IBKR is unchanged (its order list carries no time).

### 11. Delivery

**Build container (D-46, D-50, D-52).** The hypervisor has no toolchain and gets none. Steps are
tested and committed in a throwaway unprivileged LXC: files are edited in the host worktree, go in as
a patch, are tested and committed inside, and come back as a verified git bundle. The repository is
copied in, never mounted. No secret, token or key enters the container. It is deleted at the end and
the "gone" checks are run. The only allowed hypervisor change is the `rootdir` content type on `local`
storage as Docker fallback, restored at teardown.

**Step order (D-48, D-56, D-27's `Lands with` rule).** Precondition P: the Python port PR, merged
and proven by a staging deploy. Then, as step PRs into `feature/live-paper-any-environment`:
1. proto, with the agent parity guard;
2. trading: account mode, LIVE required, D-37, the migration part retiring `broker.paper`;
3. trading: role gate, alert labels, registration record;
4. trading: live switch with the nil-client test;
5. trading: broker failure typing and block, with the migration part for the reconciliation keys;
6. trading: edit keeps the broker link (FR-18; includes the stop-order guard and defect reports 5–7);
7. trading: history filter, registration sync, position tolerance (FR-19);
8. trading: watchdog stopgap (defect reports 1–3);
9. config allowlist;
10. portfolio (defect report 4);
11. analysis;
12. agent;
13. UI `/trader`;
14. UI `/insights`;
15. deploy (switch, compose, render assertions, guards, `TRADING_MODE` removal);
16. docs, durable suites, operator note.

The staged list of a step is its files plus its spec files. Host-side `main-dev` merges are the one
exception to "commits are made in the container"; the merged tree is tested there before the push.

**Rollout (D-40, D-48, D-49, D-54, D-55).**
1. Integration PR green. Read-only check that staging has no expired non-terminal bracket rows.
2. With `gh`: restrict the `staging` environment's deployments to `main-dev`; read back that no
   repository-level variable exists.
3. Squash-merge; staging deploys with live off; read-only checks; one pre-feature SHA is dispatched
   and must be refused.
4. **Paper-account gate (hard).** Place a far-from-market paper limit order, edit it in xstockstrat,
   wait more than two reconciliation ticks, cancel it in xstockstrat: new broker id shown, no halt,
   canceled at Alpaca. Edit a paper order on Alpaca's site and press Cancel twice in xstockstrat: the
   first links, the second cancels. Run the edit with the market open and closed. Let one standalone
   paper stop fill: no order is sent, no halt. Pass only if cancelling a replaced order answers HTTP
   422 and the single-order read carries `replaced_by`. Anything else stops the rollout before live.
   Observations go to context.md.
5. With the owner's yes: `platform.trading_state`.
6. With the owner's yes: set `LIVE_TRADING_ENABLED` on the `staging` environment, redeploy the same
   tag, read the boot log.
7. The owner registers the live account, with the market closed, following the account-with-history
   rows of the operator note.
8. The build container is deleted.

**Documents.** FR-9's list, the durable suites below, and the operator note
`docs/runbooks/live-paper-accounts-rollout.md` with every item of `@AC-17` and `@AC-109`.

**Follow-up feature** 392 `broker-account-adoption-baseline` (created with `/sdd-story` after this
approval, on `origin/feature/broker-account-adoption-baseline`): a stored baseline of open orders and positions at registration; IBKR accounts with outside
history; pre-registration orders still working; own-fills protection for symbols held before
registration; a guard until the first sync has succeeded; automatic resolution of uncertain and
rejected edits; lifting the two refused edits once Alpaca's behaviour is proven; a bracket only for an
order that was auto-sized (persisted flag).

## Rejected Alternatives

- `R-1` Leave live accounts out of the pool when the switch is off — the remaining paper account
  would become the "sole" account and halt state would not load.
- `R-2` Reuse `grace_ticks` as the unreachable run length — a two-minute outage would act on every
  account of a broker.
- `R-3` A `broker.ErrUnreachable` allow-list — unsound for IBKR and fails open.
- `R-4` Remove the `GetTradingEnvironment` RPC — proto rule: never delete.
- `R-5` A `trading_mode` field on `BrokerAccount` — duplicates `is_paper`.
- `R-6` UI derives a portfolio's mode by joining to the accounts list — lost when the list fails.
- `R-7` Reject every portfolio read that names neither account nor mode — changes preserved rules for
  no safety gain.
- `R-8` Delete the internal-caller channel with its only grant — the secret gate shares its header.
- `R-9` A per-target constant in the release script — re-couples real money to the environment name.
- `R-10` Deliver the switch as a SOPS row — no age key on this host; changes the flat-key shape.
- `R-11` Port the release script to Python in this feature — first rejected, then **reopened by the
  owner and adopted** as D-33/D-47 (port first, in its own PR).
- `R-12` A portfolio migration storing display names — a schema change for alert wording.
- `R-13` Two releases — one release with the variable unset gives the same safety.
- `R-14` Account names on sync payloads plus a map in portfolio — a new cross-service mechanism for
  alert wording.
- `R-15` A three-state deploy guard keyed on the variable being non-empty — deleting the variable
  would disarm it.
- `R-16` An INFO unblock alert — it would never reach the owner's phone.
- `R-17` A second, Python writer appending to the shell script's `.env` — two owners of one file.
- `R-18` After a restart, flatten an expired bracket automatically from the stored entry order — it
  can sell a protected position and the whole holding.
- `R-19` Lineage rule for replaced orders — hides a real fill.
- `R-20` Fill-poller adoption of a replacement — the shared intent state would adopt silently.
- `R-21` Cancel-through with a second cancel — a failed second cancel makes the order uncancelable.
- `R-22` A clock margin, a synchronous or guarded registration sync, a sync after a credential
  update — little gain; the owner asked for one sync at registration.
- `R-23` Automatic handling of a rejected replacement here — as proposed it halted anyway, and it
  rests on unobserved Alpaca statuses.
- `R-24` A bare order-type guard on bracket creation — would orphan the native legs of an auto-sized
  stop-type entry.

## Open Risks

- [ ] **Alpaca's real behaviour on edit and cancel is unproven** (new id, `replaced_by` on the single
  read, 422 on cancelling a replaced order). — settled by the paper-account gate, rollout step 4; a
  miss stops the rollout before live.
- [ ] **Partly-filled refusal lags Alpaca by one fill poll (~5 s).** An edit sent just after a first
  partial fill goes through and may record a wrong filled quantity. — operator note row (step 16);
  follow-up feature.
- [ ] **A replacement rejected after the original filled** halts the account; that trade's P&L is
  missing. — defect report 6 (step 6); follow-up feature.
- [ ] **An auto-sized stop-type entry is not refused for edit**; if Alpaca renumbers its legs the
  account halts. — operator note (step 16); follow-up feature.
- [ ] **Delayed fill-poller upsert can write pre-edit columns and the old broker id**; after a restart
  the account halts and Cancel links the order. Predates this feature. — follow-up feature.
- [ ] **Taken-over positions have no stop**, and for a symbol held before registration the own-fills
  protection is weaker. — operator note (step 16); follow-up feature.
- [ ] **A failed first position sync can halt the account once.** — operator note (step 16).
- [ ] **Watchdog stopgap limits**: it also halts when the position is already closed; a switched-off
  live account is halted, not flattened, when live returns; a lost alert is not retried. — defect
  report 1 (step 8).
- [ ] **IBKR parent fills are not recognised today** (trading finding row 36), so IBKR automatic
  brackets do not open at all. Not caused or fixed here; defect reports 2 and 7 are latent behind it.
  — reported to the owner at approval; no step.
- [ ] **Closing orders over 500 shares or $50,000 wait for an approval nobody can give.** — operator
  note (step 16).
- [ ] **Turning live off needs `REDUCE_ONLY`, which also stops new paper entries.** — operator note
  (step 16).
- [ ] **Config migration number** may collide with another branch. — re-derived before the
  integration merge (D-31b).
- [ ] **Feature 357 overlap** on portfolio position listing. — re-checked by `/sdd-review impl-spec`.
- [ ] **Defect reports to file**, texts shown to the owner first: 1 watchdog restart (SEV-2); 2 IBKR
  fill-to-bracket crash window (SEV-3, latent); 3 cancel of a filled IBKR order (SEV-3); 4 portfolio
  stop lookup (SEV-3); 5 a repeated edit answered from the stored result (SEV-2); 6 rejected
  replacement loses the original fill (SEV-2); 7 a market or limit order with a stray stop price
  opens a bracket, and IBKR would send opposite-side legs (SEV-3). — steps 6, 8, 10.

## Constitution Rules Touched

- `F-01` — honored by: no committed migration is edited; one new config migration file.
- `F-02` — honored by: step PRs target the feature branch; the port and the integration reach
  `main-dev` only through PRs.
- `F-03` — honored by: every step PR targets `feature/live-paper-any-environment`; the port is a
  tooling PR outside the step list (D-47).
- `F-04` — honored by: every path and symbol comes from recon or a round's code read; unverified
  Alpaca behaviour is marked and gated at rollout.
- `F-05` — honored by: each step's verification runs in the build container before its commit
  (D-46, D-50); CI-only checks are listed per step.
- `F-07` — honored by: the run length is a config key; the switch is a boot variable by design, like
  the mTLS variables, and is never a `WatchConfig` key.
- `F-08` — honored by: the staged list is the step's files plus its spec files.
- `F-11` — honored by: no round ended with an open Floor breach.
- `P-01`/`P-02` — honored by: one orchestrator wrote every file; proposer and adversary saw only
  mediated state.
- `P-03` — honored by: the larger-than-described edit fix and each severity change were put to the
  owner.
- `P-04` — honored by: nine gates, each answer recorded verbatim in context.md.
- `P-06` — honored by: red-before-green per step; the port's assertions are moved first and seen
  failing.
- `C-05` — honored by: `reconciliation.unreachable_ticks` is seeded by the feature's migration; the
  retired keys leave with their readers.
- `C-08` — honored by: each service step is paired with its tests; pairs that cannot pass apart
  declare `Lands with`.
- `C-10`/`C-14` — honored by: every backend change reaches `/trader`, `/insights` or an agent tool in
  the same feature (§6).
- `C-15` — honored by: FR-1..FR-19 each have scenarios; ids 1–160 are append-only; nine superseded
  scenarios are tagged `@out-of-scope`.
- `C-16` — honored by: the list below; every CHANGE has the owner's sign-off.
- `C-18` — honored by: rejected mechanisms R-12, R-14, R-19..R-24; work beyond the minimum went to
  the follow-up feature or a defect report.

## Business Rules Touched (C-16)

CHANGE — signed off by the user @ 2026-12-24 (context.md, round-2 gate: "34 existing rules change";
round-3 gate: `@AC-19 @feature-279`). Each edit replaces the text and appends `@feature-390`.
`PF` = `docs/sdd/business-rules/platform.feature`.

- CHANGE `PF` `@AC-9 @feature-196`, `@AC-4 @feature-321`, `@AC-22`/`@AC-29 @feature-279`,
  `@AC-18 @feature-332`, `@AC-19 @feature-279`, `@AC-14 @feature-304` — the mode comes from the
  account; `TRADING_MODE` is gone; trading carries `LIVE_TRADING_ENABLED`; an older commit is refused.
- CHANGE `services/xstockstrat-portfolio/acceptance/offline-account-portfolios.feature:18`,
  `fix-push-untargeted-broadcast.feature:18`, `fix-after-hours-positions-priced.feature:42,73` —
  the account's mode; new alert texts.
- CHANGE `services/xstockstrat-ui/acceptance/fix-ui-trader-feedback.feature:24-28,85-88`,
  `opportunity-live-market-enrichment.feature:68,70`,
  `strategy-performance-dashboard.feature:10,15,88-97`, `signal-performance-attribution.feature:16-27`,
  `order-snapshots-pnl-patterns.feature:12,15`, `offline-account-full-pnl.feature:34-38` — per-account
  mode, the Paper/Live control, separate groups.
- CHANGE `services/xstockstrat-trading/acceptance/offline-account-portfolios.feature:16,24`,
  `signal-map-instrumentation.feature:56-60`, `fix-alert-event-targeting.feature:16`,
  `fix-ibkr-request-signing.feature:104-110` — registration states a mode; the systemic escalation is
  gone; alert texts name the account and mode.
- CHANGE `services/xstockstrat-agent/acceptance/agent-broker-account-tools.feature:11-12` — `mode`.
- CHANGE `services/xstockstrat-analysis/acceptance/signal-performance-attribution.feature:18,63,71`,
  `order-snapshots-pnl-patterns.feature:27,29`,
  `private-by-default-enforce-contract.feature:26` — the required mode selector.
- CHANGE `services/xstockstrat-config/acceptance/config-keys-alias-removal.feature:32-33`,
  `fix-config-audit-author-spoof.feature:26-32`, `fix-config-keys-drift.feature:89-92`,
  `fix-auth-trust-hardening.feature:16`, `signal-map-instrumentation.feature:32` (wording) — no
  internal caller holds a write grant.
- CHANGE the documented unknown-order rule in `services/xstockstrat-trading/docs/reconciliation.md:34-36,50-59`
  (no Gherkin scenario states it) — signed off by the user @ 2026-12-24 (round-7 gate: the time
  filter), including the `replaced`/`pending_replace` skip.
- EXTEND `services/xstockstrat-trading/acceptance/config-keys-relative-consumers.feature:13` — its
  account is paper.
- EXTEND `services/xstockstrat-ui/acceptance/strategy-performance-dashboard.feature:42-70` — read with
  Paper selected.
- PRESERVE `@AC-28 @feature-347`, `@AC-2` and `@AC-57 @feature-294` — the in-memory flatten path is
  unchanged.
- PRESERVE `@AC-16`, `@AC-28`, `@AC-36 @feature-347` — no new broker call in the reconciler or fill
  poller; the cancel re-read still makes one bounded attempt and one mutation.
- PRESERVE `@AC-3`/`@AC-4 @feature-349` — identical-replay rule untouched (defect report 5 records its
  cost).
- PRESERVE `fix-reconciliation-false-halt.feature` `@AC-1..3` and `@AC-2 @feature-206` — a foreign
  position with projection 0 still halts.
- PRESERVE `fix-replace-tif-before-intent.feature` `@AC-1..4`, `@AC-6 @feature-267` — time-in-force is
  still checked first; an open limit order is still editable.
- PRESERVE `services/xstockstrat-trading/acceptance/signal-map-instrumentation.feature:23-28,66` —
  bracket creation for auto-sized entries.
- PRESERVE `@AC-8 @feature-279`, `@AC-2 @feature-302`, `@AC-42 @feature-279`, `@AC-10 @feature-279`,
  `@AC-16 @feature-307`, `@AC-1 @feature-322`, `@AC-2 @feature-312`, `@AC-54 @feature-294`,
  `@AC-1..17 @feature-251`, `@AC-29`/`@AC-39 @feature-240`,
  `services/xstockstrat-trading/acceptance/resume-halted-account.feature:41-45` — not regressed (round
  4 §3c sweep and later rounds).

The round-4 sweep was by keyword, not a full read of every suite; `/sdd-spec` re-checks each suite a
step touches.

---

## Addendum — the UI on SvelteKit (rounds 10–11)

**Approved by**: user @ 2026-12-24 (round-11 gate, recorded in context.md). **Grounded in**: recon.md
§ "Addendum (2026-12-24) — the UI after feature 391 (SvelteKit)". Feature 391 rewrote
`xstockstrat-ui` while this feature was executing; Steps 34–37 were built on the Next.js UI and are
superseded. This addendum replaces the *mechanism* of § 6 "UI `/trader`" and "UI `/insights`"; the
behaviour settled there (D-16, D-21, D-26, D-27, D-30, D-38, D-41, D-43) stands except where a
decision below says otherwise. The register rows D-61 … D-75 carry the `path:line` evidence.

### Chosen approach
1. **Account state** (D-61, D-74). `AccountState` holds three browser-only queries — the accounts
   list (30 s), the live switch and the session's trading flag (each retried every 30 s until
   answered) — and exposes the selected account's mode, the list status, `switchBlockedReason` and
   `liveBlockedReason`. `/api/auth/me` gains `canTrade`. First-active selection runs once.
2. **No mode, no query** (D-62, D-71). Orders, portfolio, positions and lineage reads run only with
   a known mode. One `AccountNotice` says why a surface is empty: loading accounts, failed to load
   accounts, or select an account. The accounts list and the credentials page get the same states.
3. **Blocked controls** (D-63, D-68, D-72). Switch or role: the Live option, the ticket, "Save
   changes", "Edit keys". Switch only: Resume, "Confirm fill", Cancel on a live offline record.
   Never: Cancel on a broker order, Remove. An order states its own mode and broker type; one with
   no stored mode reads "Mode unknown" and asks for confirmation. Each reason is a visible line.
4. **Live confirm** (D-64, D-70, D-73). `recordForm` gains one optional `confirm` step between
   validation and send. `LiveConfirm` (kit `AlertDialog`) serves "Place live order?" and "Change
   live order?" over the sheet with no custom layer handling; the frozen request is sent once.
5. **Badges and totals** (D-65, D-75). Mode badge on the selector (text in each option, badge
   beside it), account rows, ticket, order detail and edit page; one badge in the header; a
   "Broker unreachable" badge. Totals are grouped by `Portfolio.tradingMode` into Live, Paper and
   "Mode unknown" cards with an "Equity" tile; no total crosses groups.
6. **Insights** (D-66, D-74). One `TradingModeToggle` backed by a shared `resultsMode`; the default
   is applied when an insights page first has a loaded list; performance drains every ledger page
   and filters on the payload's mode; attribution and patterns send the mode.
7. **Delivery** (D-67, D-75). Steps 44 (`/trader`) + 45 (tests) as one unit, 46 (`/insights`) + 47
   (tests) as one unit, 48 (documents and rule wording). The implementation spec carries a coverage
   table, scenario or decision clause → test, written before the steps.

### Rejected alternatives (locked)
- R-25 — a polling timer on the plain state class: contradicts D-30 and keeps proto messages in
  deep state.
- R-26 — a confirm built separately inside each page's `save`: duplicates busy and leave handling
  and turns a cancelled confirm into a shown failure.
- R-27 — the trading flag through layout server data: `@AC-119` names `/api/auth/me`.
- R-28 — `LiveConfirm` mounted above the sheet as a sibling: needs cross-tree state and buys
  nothing (D-70).

### Open risks
- The dialog-over-sheet behaviour is proven from library source, not yet by a run: Step 45's first
  Playwright case confirms it, and a failure stops execution and returns to design (D-70).
- A double-clicked Cancel in the dialog can close the sheet and lose typed values; nothing is sent.
  Accepted by the owner (O-86).
- With no account selected, `/trader` pages show no orders or positions where they list every mode
  today (D-62; settled by D-16).
- The session flag and the accounts list keep polling every 30 s on every signed-in page once an
  account page was visited (D-30).
- D-26's "snapshot" control does not exist in this UI; nothing maps to it (D-63).

### Constitution rules touched
- **C-14** — the consumer surface is rebuilt on the new UI in this feature, not deferred.
- **C-15 / C-08 / P-06** — every covered scenario and decision clause is mapped to a named test in
  the coverage table; each unit records red before green.
- **C-12 / C-13** — new fixtures live in `e2e/fixtures/` with `INVENTORY.md` rows.
- **C-16** — see below. **C-17 / C-18** — no false empty or loading state (D-71); no new shared
  abstraction beyond one `recordForm` option and two small components.
- **F-08 / F-09** — Steps 34–37 keep their bodies and `done` status; the replacement is new steps.
- UI rule "A deviation is the owner's decision": none taken; the kit's `AlertDialog`, `RadioGroup`
  and `ToggleGroup` are used as shipped.

### Business rules touched (C-16) — signed off by the user @ 2026-12-24 (round-10 gate, D-69)
- CHANGE (wording only) 270 `@AC-3` — When line: `When the trader opens "Place order" on "/trader"
  and enters a buy 1 "AAPL" market order in the sheet`.
- CHANGE (wording only) 095 `@AC-10` — When line: `When the trader opens "Place order", submits the
  ticket in the sheet and clicks Confirm in the "Place live order?" dialog`.
- PRESERVE 270 `@AC-12` — read as a rule about the selected account's label; group headings show a
  portfolio's stored mode; text unchanged, test scoped.
- EXTEND 157 `@AC-3`, 159 `@AC-3`/`@AC-4`, 179 `@AC-1`, 110 `@AC-3`/`@AC-8`; PRESERVE the rest of
  recon.md's list (notably 110 `@AC-5`/`@AC-6`, 350 `@AC-1…10`, 179 `@AC-2…6`, 307 `@AC-5`/`@AC-7`).
