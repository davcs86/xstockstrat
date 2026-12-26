# Context: live-paper-any-environment

**Feature**: `docs/roadmap/features/390-live-paper-any-environment/feature.md`
**Product Spec**: `docs/roadmap/features/390-live-paper-any-environment/product-spec.md`
**Implementation Spec**: `docs/roadmap/features/390-live-paper-any-environment/implementation-spec.md`

---

## Session 2026-12-24 — sdd-story

- Created feature.md (status: draft), product-spec.md, acceptance.feature, context.md from user story.
- **Owner mandate (verbatim)**: "Reverse a previously irrevocable decision: from now on, Live and Paper
  accounts are going to run in any environment. The separation between environments
  (staging/production) will be only the name and a different set of environment variables." The owner
  accepts a breaking migration provided it is communicated, and stated the homelab is the only host
  (DigitalOcean is deleted).
- **Live state read 2026-12-24 (read-only SQL on the homelab `db` container)**: only the staging VM
  runs (`HOMELAB_STAGING_ENABLED=true`, no production VM, `xstockstrat-production` has no schemas).
  `xstockstrat-staging`: 2 broker accounts (1 Alpaca with credentials, 1 offline), both
  `is_paper=true`; `trading.orders` is empty; `trading.broker.paper` rows are `true` (staging) /
  `false` (production), both still carrying `system:config-migration-feature-321`;
  `platform.trading_state` is `REDUCE_ONLY` on staging.
- **Assumptions made by the author (not confirmed by the owner)** — each is restated in
  product-spec.md § Open Questions for the design phase to confirm or overturn:
  1. "Accounts run in any environment" means mode is per broker account, chosen at registration.
  2. An account's mode is immutable after registration.
  3. The config `environment` axis (`staging`/`production` rows) stays: it is "the name".
  4. Standing up a homelab production environment is out of scope.

## Session 2026-12-24 — sdd-review product-spec (attempt 1: FAIL) and owner decisions

- `/sdd-review product-spec` attempt 1 returned **FAIL** (no Floor breach). Blockers: unchecked
  open questions; no broker-type scope (IBKR does not route on `is_paper` — one host,
  `internal/broker/ibkr.go`); the UI uses the deployment mode as the query filter on every
  orders/positions/P&L read (`src/context/AccountContext.tsx` → trader pages,
  `PerformanceDashboard.tsx`), offline registration is a second `RegisterBrokerAccount` path, and
  the offline recompute stamps mode from the environment (`trading.go` offline recompute).
  Overlap pass: no FAIL; provisional WARN with in-progress 357 in portfolio position listing.
- **Owner decisions, asked and answered 2026-12-24 (verbatim answers):**
  1. Live guard → "Env-var switch (Recommended)". Recorded as FR-11.
  2. IBKR mode → "Combine approaches 2 and 1." (operator declares **and** the account-ID prefix is
     checked). Recorded as FR-12. The `DU` prefix is unverified this session — design must source it.
  3. Halt scope → "Reconciliation failures should block only the account with the problem."
     Recorded as FR-13. This is narrower than either option offered: it removes the poller's
     platform-wide escalation. The author assumes the **manual** `platform.trading_state` and
     `maintenance_mode` switches stay shared by both modes (not stated by the owner).
  4. Staging limits → "Leave and document (Recommended)". Recorded in FR-10.
- **Live evidence for decision 3 (read-only SQL, 2026-12-24)**: staging `platform.trading_state` is
  `REDUCE_ONLY`, `updated_by = trading-reconciliation-poller`, reason "reconciliation: 1/1 accounts
  unreachable/unprotected this tick", set 2026-12-20 06:47 UTC. One paper account's failure reduced
  the whole deployment. After FR-13 nothing sets it back automatically; the operator note (FR-10)
  must say so.
- Product spec and acceptance.feature rewritten: FR-11..13 added, FR-1/3/5/6/9/10 widened, safety
  property table added, all open questions resolved or explicitly deferred to design, AC-18..35
  appended, AC-11/AC-16/AC-17 tightened.
- **IBKR `DU` prefix — evidence gathered 2026-12-24 (web search, not a live endpoint)**: no official
  IBKR page found states "paper account IDs begin with DU" as a rule. Supporting evidence only:
  IBKR's OAuth guide (`https://www.interactivebrokers.com/webtradingapi/oauth.pdf`, dated 2018) uses
  the example paper account `DU216409` and documents an `is_paper` boolean returned with the access
  token secret; third-party guides state the `DU` prefix outright. IBKR's own guidance for finding a
  paper account number is the Client Portal settings page
  (`https://www.interactivebrokers.com/docs/web-api/authentication/paper`). **Status: convention,
  not a documented guarantee.** Design must treat the prefix check as a guard against an obvious
  mislabel, never as proof of mode, and say so in the form and docs (FR-12 already requires this).

## Session 2026-12-24 — sdd-review product-spec (attempt 2: FAIL) and spec fixes

- Attempt 2 returned **FAIL** (no Floor breach), 2 blockers. Overlap delta scan: WARN only (shared
  docs with 297/298/330, portfolio with 357; the 066 migration race with 330 is moot — 330's
  migration is already on trunk as `055_analysis_live_enrich_ttl_reseed`).
- **B1 fixed**: `UpdateBrokerAccountCredentials` only runs `validateIBKRCreds` (required fields), so
  an IBKR paper account could be re-pointed at a live account ID. FR-2/FR-12 now bind every path
  that sets an IBKR account ID; AC-37 added.
- **B2 fixed — author's interpretation of owner decision 3, NOT yet confirmed by the owner**:
  FR-13b says a sustained unreachable broker halts that account through the existing per-account
  halt (owner alerted, cleared by `ResumeAccount`). Today that case halts nothing; it only feeds
  `escalateSystemic`, which is also its only alert. The self-clearing alternative must be put to
  the owner at the `/sdd-design` approval gate.
- FR-11 made precise (a–e): switch off ⇒ live accounts read-only, no live broker contact, cancel
  included, offline included. Author's decision; basis: the switch exists to make a non-homelab
  deployment unable to touch real money, and one rule is easier to test than a per-RPC list.
- `trading.reconciliation.systemic_threshold_pct` declared retired (its only reader goes with
  FR-13).
- Analysis opportunity ranking (`_drain_held_symbols`) sums held value across modes by design;
  accepted and placed Out of Scope, to be listed in the operator note.
- AC-36..46 appended; AC-27 strengthened; AC-16 search strings widened.

## Session 2026-12-24 — sdd-review product-spec (attempt 3: FAIL) and spec fixes

- Attempt 3 returned **FAIL**, 1 blocker (attempt-2 blockers confirmed resolved).
- **B1 fixed**: the `/insights` performance dashboard has no account selector and computes its
  figures from unfiltered `portfolio.position.closed` events (`PerformanceDashboard.tsx`,
  `performanceMetrics.ts:closedTradesFromEvents`), so paper and live P&L would be summed. FR-5e now
  gives the page a Paper / Live control (opens on Live when the user has a live account) and
  restricts every figure to that mode; AC-32 rewritten with figures, AC-47 added. Author's decision.
- FR-11 extended (e–g): with the switch off, credential update and resume on a live account are
  rejected; deregistration is allowed. FR-13 extended (e–f): rejected credentials are not
  "unreachable" (existing durable rule preserved); the poller's write grant on
  `platform.trading_state` is removed.
- FR-9 now names the durable scenarios deliberately changed (C-16), and excludes `docs/reports/`
  as history.
- **To put to the owner at the `/sdd-design` approval gate** (author's decisions, not the owner's):
  (1) FR-13b: a sustained unreachable broker halts the account until `ResumeAccount`, versus a block
  that clears itself; (2) FR-11b: cancel is rejected on a live account when the switch is off,
  reversing "CancelOrder is never gated" for that case; (3) FR-5e: the performance dashboard's
  default mode.
- AC-48..51 appended; `LIVE_TRADING_ENABLED "true"` made explicit in AC-4, 7, 21, 27, 28, 29, 30,
  31, 34, 40, 41.

## Session 2026-12-24 — sdd-review product-spec (attempt 4: FAIL) and spec fixes

- Attempt 4 returned **FAIL**, 2 blockers (attempt-3 blocker confirmed resolved).
- **B1 fixed**: `/trader/portfolio` (`src/app/trader/portfolio/page.tsx`) calls
  `usePortfolios(null)` and shows Combined equity / Cash / Buying power / Day P&L / Total P&L over
  every account; the old AC-35 named no real page. FR-5d now lists the three cross-account views
  and AC-35 targets `/trader/portfolio` with figures.
- **B2 fixed**: FR-11c now names every background caller; AC-52 asserts zero requests to the live
  host across boot and two cycles of each poller with the switch off.
- FR-13e defines "cannot be reached" (no answer: network error, timeout, 5xx) and excludes rejected
  credentials and rate-limit responses — author's decision, basis: a rate-limited broker answered,
  and a manual resume per account after a 429 burst would be worse than today's behaviour.
- FR-9's C-16 list extended with the config suites that mention the poller's write grant;
  AC-50 corrected (credential status is a Given); AC-53..55 appended.

## Session 2026-12-24 — sdd-review product-spec (attempt 5: FAIL) and spec fixes

- Attempt 5 returned **FAIL**, 1 blocker (attempt-4 blockers confirmed resolved), found by the
  explicit UI/agent mode-aggregation sweep the author asked the reviewer to run.
- **B1 fixed — scope grows to `xstockstrat-analysis`**: `/insights/attribution` (`GetAttribution`)
  and `/insights/pnl-patterns` (`QueryPnLPatterns`) aggregate every closed position regardless of
  mode. Author's decision: **include, not defer** — `analysis.pnl_positions.trading_mode` already
  exists (migration 016), so it is two additive request fields, two `WHERE` clauses and the same
  Paper / Live control FR-5e already introduces; deferring would need a C-14 override and leave the
  owner with wrong analytics the day a live account is funded. FR-5e widened; AC-56..58 added.
- FR-3 now forbids any portfolio/P&L read returning one figure across modes (portfolio
  `GetPortfolio` takes Day/Total P&L from every balance account; `GetPnL` with no mode sums both) —
  AC-59 added; reject-or-per-mode is a design decision.
- Accepted cross-mode behaviours, both Out of Scope and both in the operator note (FR-10, AC-17):
  opportunity ranking weight (`_drain_held_symbols`) and the strategy "taken" count
  (`GetStrategyAnalytics`).
- AC-22 rewritten to a figure the UI actually shows (offline accounts' realized row in the
  portfolio panel).
- **Review-loop note**: five attempts, each failing on a different integration-completeness miss
  (C-10) rather than on a repeat. The spec was written before recon; the misses are all surfaces a
  full Phase-0 recon would have listed. Candidate ledger entry at design completion.

## Session 2026-12-24 — sdd-review product-spec (attempt 6: PASS WITH WARNINGS)

- Product spec approved. Status: draft → spec-ready. Tree: `claude/live-paper-env-flexibility-393494@bbd3b19 ≡ origin/main-dev`.
- The reviewer's exhaustive sweep (UI pages, agent tools, portfolio/analysis/trading/notify/ledger
  reads, every `trading_mode`/`is_paper` write) found no uncovered path that sums paper with live
  money, mis-stamps a mode, or reaches a live broker with the switch off.
- Warnings (all six folded into the spec after the verdict; not re-reviewed, they are additive):
  W1 `GetPortfolio` with a mode and no account takes P&L from every balance account → AC-60;
  W2 FR-5c had no scenario → AC-61..63 and the no-account-selected rule;
  W3 no scenario for where the live variable is set → AC-10 extended;
  W4 the cross-mode "held" state is displayed (screener badge, opportunity held rows) → Out of Scope
  line widened, operator note item added;
  W5 risk and approval alerts name no mode → new FR-14, AC-64..65;
  W6 the existing offline account stays paper → operator note item added.
- Overlap findings: no FAIL. WARN: shared docs with 297/298/330 (rebase only);
  `scripts/config-wiring-stored.json` regeneration after any rebase; portfolio
  `portfolio_service.go` with in-progress 357 (re-check at `/sdd-spec`).
- Demoted-duplicate check: ten `demoted/canceled` features exist (017, 018, 024–028, 034–036); none
  concerns paper/live or environments. Not a re-attempt.
- Recommended design depth: **full** (proto change; config migration; seven affected services
  including both consumer surfaces; warning-level overlaps).
- **Pipeline authority**: the owner's session instruction (2026-12-24) grants autonomy to complete
  the goal and asks for "a solid design and implementation plan"; the author runs `/sdd-design`
  next on that basis. The design's approval gate remains the owner's.

## Session 2026-12-24 — sdd-design (Phase 0 recon)

- Boot: lifecycle `spec-ready`; `Tree: claude/live-paper-env-flexibility-393494@aac01d5 ≡ origin/feature/live-paper-any-environment`; mode full (2–5 rounds).
- Five read-only scouts (trading; portfolio + analysis; ui; agent + config + proto + deploy; existing
  business rules), every digest's `Checkout:` line equal to the stamp. `recon.md` written.
- Facts that change the design space (all cited in `recon.md`):
  - trading: `brokerPoolEntry` carries no mode; `resolveTradingMode` never consults the account;
    cancel is fail-open when the account cannot be resolved; a broker-typed pool entry with a nil
    client would panic in every loop; `ErrRateLimited` counts toward the systemic total today.
  - portfolio: `Position.trading_mode` is never populated on reads; `GetPortfolio` without an
    account adds Day/Total P&L across modes; `Portfolio` has no mode field; no display name and no
    trading client, so FR-14 alert wording can name only the account ID.
  - ui: `OrderForm` has no pre-submit confirmation step, yet `@AC-29` asserts one.
  - analysis: `engine/entry_backfill.py` nets fills across modes — not in the spec's accepted list.
  - deploy: the homelab release script is a frozen `legacy` shell script (script-tooling rule 0);
    no GitHub variable reaches it; no SOPS key on this host.
- **C-16**: 34 durable scenarios change. Ten are not named in FR-9: trading
  `offline-account-portfolios` `@AC-1`, `@AC-2`; agent `agent-broker-account-tools` `@AC-1`;
  analysis `private-by-default-enforce-contract` `@AC-14`; ui `offline-account-full-pnl` `@AC-30`;
  config `config-keys-alias-removal` `@AC-3`; portfolio `fix-push-untargeted-broadcast` `@AC-6`,
  `fix-after-hours-positions-priced` `@AC-3`, `@AC-9`; and `platform.feature` `@AC-9 @feature-196`.
  To be put to the owner with the design.
- **Host constraint**: pve01 has `uv` and `python3` only — no Go, Node, pnpm, buf, Docker, psql or
  migrate. Verification route for Go/UI/proto steps is decided at `/sdd-spec`.

## Session 2026-12-24 — sdd-design (Phase 1, round 1)

- Round 1: proposer → adversary → synthesis. `debate.md` written: 16 decisions settled (D-1..D-16),
  14 alternatives rejected and locked (R-1..R-14), 21 objections open (O-1..O-21). No Floor breach.
- Adversary's three blocking objections: a rollback to a pre-390 build with a live account
  registered would trade real money stamped paper (O-1); the proposed release-script constant
  re-coupled the switch to the environment name (O-2, now R-9); the proposed `ErrUnreachable`
  allow-list was unsound for IBKR and failed open (O-3, now R-3).
- **Owner decisions at the round-1 gate (2026-12-24, via AskUserQuestion, verbatim option labels):**
  1. Unreachable broker → **"Block, self-clearing (Recommended)"**: new orders refused, one alert;
     the block lifts by itself when the broker answers and the check passes, with a second alert.
     A real mismatch still halts until an admin resumes. This replaces FR-13b as written (halt
     until `ResumeAccount`) and resolves the author decision carried from `/sdd-review`.
  2. Live order → **"Confirm dialog, live only (Recommended)"**: a live order opens a dialog naming
     the account and "Live"; paper and offline-record orders keep the one-click flow.
  3. What counts as unreachable → **"Any other failure (Recommended)"**: every reconciliation
     failure except rejected credentials and rate limits counts. FR-13e is widened accordingly.
  4. Portfolio risk alerts → **"Account ID + mode (Recommended)"**: portfolio names the account by
     ID plus mode; trading's alerts use display name plus mode. `@AC-64` is reconciled.
- Still to be put to the owner at the approval gate: cancel gated with the switch off (FR-11b);
  the `/insights` default mode (FR-5e); accepting `entry_backfill` cross-mode netting (O-14); the
  rule-0 waiver for editing the legacy release script in place (O-20); the 34 CHANGE scenarios.

## Session 2026-12-24 — sdd-design (Phase 1, round 2)

- Round 2: proposer resolved O-1..O-21 under the four round-1 steers; the adversary closed 15,
  left 6 open on details and raised six more (alert category, inconsistent block reporting, races
  and untrue refusal text, run-reset rule, a mode-set rule contradicting `normalisedMode`, a step
  order that left step PRs red, vacuous acceptance scenarios). No Floor breach, no register
  violation. Synthesis adopted every required change: D-17..D-28, R-15, R-16.
- **Owner decisions at the round-2 gate (2026-12-24, via AskUserQuestion, verbatim option labels):**
  1. Block display → **"Also show in account lists"**: the blocked state is reported on the account
     API, as a badge in the UI account rows and selector, and in the agent's `list_accounts`
     (O-23; the author had recommended alerts and refusal text only).
  2. Block scope → **"Refuse modify too (Recommended)"**: a blocked account refuses replace as well
     as new orders; cancel stays allowed (D-29).
  3. Sign-offs, selected: **"Cancel refused when live is off"** (FR-11b — the author decision carried
     from `/sdd-review` is now the owner's); **"Paper/live netting in entry alerts"** (O-14 —
     `entry_backfill` cross-mode netting is left as is and documented); **"34 existing rules
     change"** — the owner signs off every CHANGE row in `recon.md` § Existing Business Rules,
     including the ten not named in FR-9 (**C-16 sign-off, 2026-12-24**).
  4. Sign-off **not** given: **"Edit release script in place"** — no waiver of script-tooling rule 0.
     O-20 stays open; round 3 must deliver the switch without extending the legacy shell script, or
     port it.
  5. Design gate → **"Run another round"**. Not yet accepted (they rode on the approve option):
     pre-feature builds refused by the deploy workflow; the `/insights` default; a rate-limited IBKR
     emergency flatten halting like Alpaca (O-30); the stop-lookup defect filed as SEV-3.

- **Owner steer during round 3 (2026-12-24, verbatim):** "Do as many rounds as necessary to get a
  clean design, do not take shortcuts or force things to fit". Applied as: approval is not
  recommended until an adversary pass returns no new major objection against the *consolidated*
  design; an objection is closed only when the adversary confirms the resolution, not by synthesis
  alone; a rule that does not fit is resolved by changing the design, never by a waiver request.
  The skill's five-round cap is put to the owner if it is reached.

## Session 2026-12-24 — sdd-design (Phase 1, round 3)

- Round 3: proposer resolved O-20 (port the release-env builder to Python, then add the switch),
  O-23 (blocked state on the account API, UI and agent) and O-30 (IBKR flatten on a 429 handshake)
  and filed two petitions. The adversary re-verified the whole consolidated design with the code
  open: verdict SOUND, no Floor breach, no register violation, **no new major or blocking
  objection**, four minor ones (all adopted, D-31). Its "not verified" items were checked by the
  orchestrator: every FR keeps ≥1 scenario after the planned supersessions; `@AC-4`/`@AC-8`
  `@feature-249` are untouched by D-19 (no 429 row); `@AC-9 @feature-249` and
  `@AC-18 @feature-332` were already CHANGE rows in recon.md.
- **Owner decisions at the round-3 gate (2026-12-24, via AskUserQuestion, verbatim option labels):**
  1. Script port → **"Port it (Recommended)"**: petitions P-1 (reopen R-11) and P-2 (reopen the
     "edited in place" clause of D-20) are granted by the owner. Recorded as D-33.
  2. 35th rule → **"Accept the change (Recommended)"**: durable `@AC-19 @feature-279` changes
     (C-16 sign-off, 2026-12-24); the ten filename-only edits in `platform.feature` ride with the port.
  3. IBKR flatten → **"Halt first, like Alpaca (Recommended)"** (D-34).
  4. Design gate → **"Run another round"**. Still not accepted (they rode on the approve option):
     pre-feature builds refused by the deploy workflow (the 35th-rule answer accepts its
     consequence for `@AC-19`, not the item itself); the `/insights` default; the stop-lookup
     defect filed as SEV-3.
- Register after the gate: no open objection. Round 4 therefore attacks the design from angles not
  yet used (authorization, concurrency, scenario-by-scenario satisfiability, port equivalence,
  test strategy) instead of repeating round 3.

- **Owner note during round 4 (2026-12-24, verbatim):** "Just a note. You have access to change
  GitHub environments ans variables using gh." Applied as: setting `LIVE_TRADING_ENABLED` on the
  GitHub `staging` environment and restricting that environment's deployment branches are rollout
  steps the implementer carries out with `gh` and verifies by read-back, not operator-note items.
  Turning the switch **on** still waits for the owner's explicit yes at rollout time (author's
  reading of the note: a capability, not a standing go-ahead for real-money trading).
- GitHub state read with `gh` on 2026-12-24 (names only, no values): environments `staging`,
  `production`, `copilot` — none has protection rules or a deployment-branch policy; repository
  variables `HOMELAB_STAGING_ENABLED`, `SOPS_OPERATOR_AGE_RECIPIENT`, `TAILNET_LOGIN_SERVER`,
  `TS_AUTHKEY_EXPIRES`; `staging` environment variable `DEPLOY_HOST`; `production` has none.
  `deploy-homelab.yml` reads `vars.*` in the job that declares `environment: ${{ inputs.environment }}`
  (`:53,63-64`). No `LIVE_TRADING_ENABLED` variable exists at any level today.

## Session 2026-12-24 — sdd-design (Phase 1, round 4)

- Round 4 (asked for by the owner although round 3 had no open objection): the proposer wrote the
  design out in full (FR trace, verdict on all 65 scenarios, text of the new ones, durable-suite
  list, port inventory, security, concurrency, test strategy) and reported twenty misfits; the
  adversary confirmed all twenty against the code and returned **BLOCKED**: one Floor breach
  (**F-05** — the test strategy proved Go/UI steps only in CI, i.e. commit before verification) and
  four majors. Adopted without owner input: D-35..D-40. Verified by the orchestrator in the code:
  the agent's offline tool forwards any `account_id` to `PlaceOrder`; only `ResumeAccount` is
  role-gated; `flattenAndHalt` reads the entry order from memory only while boot reloads only
  NEW/PARTIALLY_FILLED orders; the edit sheet shows neither account nor mode; the workflow's
  `validate` job declares no environment; egress for Go 1.27, Node, pnpm and buf is open.
- **Owner decisions at the round-4 gate (2026-12-24, via AskUserQuestion, verbatim):**
  1. Live access → **"Trader role required (Recommended)"**: live register, live credential update,
     live place and live replace require the existing TRADING scope; cancel and deregister stay open.
  2. Live assertion → **"Require LIVE (Recommended)"**: petition P-3 granted, D-4 reopened — an
     order on a live broker account must state LIVE; `@AC-5` is superseded.
  3. Live edit → **"Confirm live edits (Recommended)"**.
  4. Bracket bug → **"Fix inside this feature"** (the author had recommended a separate fix): the
     restart defect in the protection watchdog is fixed in this feature's trading steps with its
     own scenario. Recorded as an owner-directed scope addition.
  5. Toolchain → **"B. But you need to delete it afterwards."** — option B was "Dedicated build
     container": a new LXC on the Proxmox host with the toolchain and Docker inside and the repo
     mounted into it; nothing is installed on the hypervisor itself; the container is **deleted
     when the work is finished** (owner condition).
  6. Port order → **"Port first, on its own (Recommended)"**: the behaviour-identical Python port
     of the release-env builder ships to `main-dev` as its own PR and is proven by a real staging
     deploy before the rest of the feature. (Supersedes the "port and guard reach `main-dev`
     together" clause of D-31e/D-33 — to be restated in round 5.)
  7. Live notice → **"Ledger event + alert"** (the author had recommended not in this feature):
     registering a live account writes a ledger event and sends one alert to the account owner.
     Recorded as an owner-directed scope addition.
- Not approved: the Floor breach stays open until round 5 verifies the build-container plan.
  Round 5 is the skill's last round (cap 5); the owner's standing instruction is "as many rounds
  as necessary", so a sixth is put to the owner if round 5 does not come back clean.

## Session 2026-12-24 — sdd-design (Phase 1, round 5)

- Round 5 designed the seven round-4 owner decisions. Adversary verdict: **NEEDS WORK, no Floor
  breach** (F-05 satisfied in design once Docker storage in the build container is proven before
  step 1 and every step's Verification line is a local command). Closed: O-37, O-38, O-40..O-44.
  Settled: D-41 (trading-scope gate), D-42 (replaces D-4), D-43 (edit sheet), D-45 (live-registration
  record), D-46 (build container, with the adversary's corrections folded in: `--no-hardlinks`
  clone, ~8 GB / 6 cores, Docker storage fallback), D-47 (port first), D-48 (step order, rollout).
- **Still open — O-39, the watchdog restart fix.** The proposer found that loading the order from
  the database is not enough (portfolio can be stale after downtime; a flat bracket never closes)
  and proposed asking the broker before selling. The adversary found four majors in that: it can
  sell a position that already has a working stop; it sells the whole holding, not what the entry
  bought; one false "holds nothing" switches protection off for good; and it changes two durable
  rules (`@AC-2`, `@AC-57 @feature-294`). Verified by the orchestrator in the code: the flatten
  reads the entry order from memory only (`trading.go` `flattenAndHalt`), sells the full portfolio
  quantity, the Alpaca bracket is attached at entry submit, and the expired scan covers every
  non-ACTIVE, non-terminal row. Alternative on record: after a restart, halt the account and alert
  instead of selling. This is an owner decision (it decides whether the system may sell real
  shares on its own after a restart).
- New owner questions: O-45 (do offline accounts registered as live need the role and trigger the
  registration alert), O-46 (IBKR crash window between the stored fill and the bracket row — fix
  here or separate defect). O-47 (duplicate flatten after a crash) is moot unless the restart path
  sells.
- Round 5 was the skill's last round (cap 5). O-36 and O-39 are amended but not re-verified, so
  the orchestrator asks the owner for a sixth, focused round under the owner's standing
  instruction ("as many rounds as necessary").
- **Owner decisions at the round-5 gate (2026-12-24, via AskUserQuestion, verbatim):**
  1. Restart fix → **"Option 1 as stopgap + File defect to work on a long term fix."** Option 1 was
     "Halt and alert": an expired bracket whose entry order is not in memory halts that one account
     and sends one CRITICAL alert; no automatic order. A defect report carries the long-term fix.
  2. Offline live → **"Yes, same rule (Recommended)"**: offline accounts registered as live need the
     trader role and send the registration event and alert.
  3. IBKR gap → **"Separate defect (Recommended)"**.
  4. Round 6 → **"Option 1. I override the design rounds cap, a clean design is more important
     here."** — explicit owner override of the skill's five-round cap (a Commandment-level process
     bound, not a Floor rule); recorded here as the sign-off.

## Session 2026-12-24 — sdd-design (Phase 1, round 6; cap overridden by the owner)

- Focused round on the watchdog stopgap, the build-container runbook and the final ledger.
  Adversary verdict: **NEEDS WORK — text and commands only, no Floor breach, no further round
  needed if folded.** F-05, F-02, F-03, F-08 confirmed satisfied. O-36 and O-39 closed.
  Settled: D-49 (stopgap shape), D-50 (build-container bridge: edit on the host, patch in, test and
  commit in the container, bundle out), D-51 (FR-1..FR-17; AC-66..AC-141; nine supersessions).
- One major found and folded (O-48): the alert told the owner to act at the broker and then
  resume; a broker-side order is unknown to the platform and halts the account again after each
  resume. Verified by the orchestrator in `alpaca.go` `ListOrders`, the reconciliation tick and
  `KnownBrokerOrderIDs`. The text now says: resume, then act through xstockstrat.
- Read-only staging check (2026-12-24): `trading.order_brackets` has 0 rows, `trading.orders` 0,
  2 accounts, none halted — the stopgap halts nothing on its first boot there. To be repeated just
  before the integration merge.
- Petition P-4 (pending owner): copy the repository into the build container instead of mounting
  it. Still to be put to the owner at the approval gate: the stopgap's limits, the Docker storage
  fallback, the open defect reports, pre-feature builds refused by the deploy workflow, the
  `/insights` default.
- **Owner decisions at the round-6 gate (2026-12-24, via AskUserQuestion, verbatim):**
  1. Repo copy → **"Copy it in (Recommended)"** — petition P-4 granted; the build container gets a
     copy of the repository, no host directory is mounted.
  2. Docker fallback → **"Allow host setting"** (the author had recommended fuse-overlayfs): if
     Docker's default storage fails in the container, add `rootdir` to the hypervisor's `local`
     storage for a Docker volume and restore it at teardown.
  3. Accepted (all four ticked): **"Stopgap limits"**, **"Defect reports"**, **"Old builds
     refused"**, **"Insights default"**.
  4. Design gate → **"Run round 7"** — not approved yet; one more independent pass over the folded
     round-6 corrections.

## Session 2026-12-24 — sdd-design (Phase 1, round 7; asked for by the owner)

- The proposer wrote the post-round-6 texts out in final form and, checking whether the owner can
  actually close a position after a stopgap halt, found five facts no earlier round had: the
  platform cannot cancel the legs of a failed bracket; a broker-side cancel of a stored leg does not
  halt; expired Alpaca rows usually have no stored leg ids; **no call lets an operator halt an
  account** (the turn-off procedure said "halt, cancel and flatten"); and **an account with outside
  order history is halted after registration**.
- Adversary verdict: **NEEDS WORK, no Floor breach** (F-05, F-02, F-03, F-08 hold with the final
  runbook; the bridge is "acceptable as is"). All five facts confirmed. Two new majors, both
  existing behaviour that this feature's first real use meets, both owner decisions: **O-49**
  (editing an Alpaca order loses track of it — verified in `ReplaceOrder`, the adapter and Alpaca's
  SDK) and **O-50** (order history or positions at registration halt the account).
- Settled without owner input (D-53): the corrected turn-off procedure (`REDUCE_ONLY`), the amended
  alert sentence, new operator-note rows, a third defect report (IBKR cancel of a filled order,
  SEV-3 proposed), runbook command fixes, and the clarifying lines for design.md. D-4 marked
  superseded by D-42.
- **Owner decisions at the round-7 gate (2026-12-24, via AskUserQuestion, verbatim):**
  1. Alpaca edit → **"Fix in this feature (Recommended)"**: adopt the new broker order id after an
     edit and do not treat the replaced old order as unknown; one scenario.
  2. Order history → **"Option 1. Open a follow up feature to close gaps."** Option 1 was "Time
     filter": ignore unmatched broker orders created before the registration and already finished,
     and sync positions once at registration (Alpaca only, no migration). The option text said it
     changes one existing durable rule and that choosing it is the sign-off (C-16) — recorded as
     given. *Orchestrator's reading of the second sentence:* a separate follow-up feature is to be
     created for what the time filter leaves open (IBKR, pre-registration orders still working, a
     stored baseline); it is created with `/sdd-story` once this design is approved.
  3. Your account → **"Yes, it has history"**: the first live Alpaca account has outside order
     history and/or positions, so the time filter is needed before live is usable and the rollout
     must check that account's open orders and positions.
  4. Next step → **"Run round 8 (Recommended)"** — not approved yet.

## Session 2026-12-24 — sdd-design (Phase 1, round 8; asked for by the owner)

- Scope: the two additions from the round-7 gate (Alpaca edit fix, order-history filter).
- Proposer: one trading step, no proto/migration/config; edit fix with seven change items (id
  adoption, lineage rule, persisted edit columns, poller adoption, un-reject, cancel-through) and
  the time filter with a background position sync at registration. It found that positions held at
  registration do **not** need closing first: the position check accepts portfolio's projection or
  the platform's own fills.
- Adversary verdict: **NEEDS WORK, no Floor breach**, everything foldable as text. Five majors:
  the un-reject handling halts the account it means to save (O-51); the lineage rule hides a real
  fill, the plain status rule is smaller and safe (O-52); cancel-through must adopt values and must
  not send a second cancel (O-53); two unverified Alpaca edit cases become silent once the halt is
  gone and should be refused (O-54); a fractional taken-over position never matches (`==` against
  eight stored decimals) and would keep the owner's account halted (O-56).
- Orchestrator checks in code: `reconcileNotCancelable` finalizes a non-terminal re-read as a stored
  failure; `ReleasePendingIntent` exists with one caller; the position check uses `!=`/`==`;
  portfolio `qty` is `NUMERIC(18,8)`; the replace status gate allows PARTIALLY_FILLED; a filled
  order with a stop price reaches `createBracket`, which on Alpaca only records (empty) leg ids.
- Settled: D-54 (edit link, minimum safe set + hard-gated paper proof), D-55 (filter, sync,
  tolerance, rollout check for the owner's account), D-56 (FR-18/FR-19, AC-142..159, two new steps,
  operator rows, seven defect reports, follow-up feature scope). Locked: R-19..R-22.
- O-50 closed. O-49 stays open on two owner decisions: O-51 and O-54.
- Note for the owner: the edit fix was described at the round-7 gate as "two small changes and one
  scenario"; the minimum safe set is five changes (six with the refusal) and about nine scenarios.
- **Owner decisions at the round-8 gate (2026-12-24, via AskUserQuestion, verbatim):**
  1. Edit fix size → **"Full safe set (Recommended)"** (five trading changes, about nine scenarios).
  2. Refuse 2 edits → **"Yes, refuse both (Recommended)"** (partly filled order; unfilled auto-sized
     entry; Alpaca accounts, paper and live).
  3. Rejected edit → **"Yes, halt + defect (Recommended)"** (SEV-2 defect report, automatic handling
     in the follow-up feature).
  4. Next step → **"Run round 9 (Recommended)"** — a narrow independent check of the round-8 texts;
     not approved yet.

## Session 2026-12-24 — sdd-design (Phase 1, round 9; asked for by the owner)

- Scope: an independent check of the round-8 decisions, written out in implementable form
  (change-by-change edits, AC-142..159 in full, three defect report texts, operator rows, two steps).
- Proposer: everything fits the code; two corrections (stop price adopted only for stop-type
  orders; defect report 7 is latent on IBKR because IBKR parent fills are never recognised —
  findings row 36 — so IBKR automatic brackets do not open today).
- Adversary verdict: **NEEDS WORK, no Floor breach, C-16 regressions none.** Sound: the cancel
  rewrite (a timed-out edit does not block Cancel), id adoption, the widened upsert (no caller
  passes a partial order), the predicate, the registration sync, the scenarios. One major (O-58):
  a filled standalone stop opens a bracket row and, in a narrow failure, the watchdog sells the
  rest of the holding — and the rollout check tells the owner to place such stops on live. Seven
  smaller corrections folded as D-58.
- Orchestrator checks in code: `S:732-735` (native bracket attach has no order-type test),
  `S:3476-3497` (flatten sells and halts only when the sale fails), `B/alpaca.go:352-357` (only
  HTTP 422 maps to "not cancelable"), `S:1374-1376` and `S:1493-1506` (intent capture and release).
- Open: O-58 (owner decision). Everything else closed.
- **Owner decisions at the round-9 gate (2026-12-24, via AskUserQuestion, verbatim):**
  1. Stop orders → **"Option 1. And place a follow up defect/feature."** Option 1 was "Add the guard
     here". *Orchestrator's reading of the second sentence:* the part the guard does not cover is
     filed as a defect report (report 7, SEV-3 proposed) and the clean rule goes into the follow-up
     feature.
  2. Design gate → **"Approve the design (Recommended)"**. The design is approved after 9 rounds
     (cap overridden by the owner at round 5).

## Session 2026-12-24 — sdd-design (completion)

- Phase 0 Recon: wrote recon.md (services: trading, portfolio, analysis, config, ui, agent, proto,
  deploy tooling; key reuse patterns: the per-account halt, the pool entry, the shared mode badge).
- Phase 1 Grilling: 9 rounds (full; cap overridden by the owner). Chosen approach: the account row is
  the only source of the mode; `LIVE_TRADING_ENABLED` and the trading permission gate real money; a
  reconciliation failure affects only its account (halt for a mismatch, self-clearing block for an
  unreachable broker). Rounds 7–9 added what the first real live account needs from existing trading
  code: the edit link (FR-18), the history filter (FR-19), the watchdog stopgap, the stop-order guard.
  Rejected: R-1..R-24 (design.md).
- Constitution rules touched: F-01, F-02, F-03, F-04, F-05, F-07, F-08, F-11, P-01..P-04, P-06, C-05,
  C-08, C-10, C-14, C-15, C-16, C-18. Floor breaches: none open (the F-05 gap of round 4 — no
  toolchain on the host — is resolved by the build container, D-46/D-50/D-52).
- Reconciled in the same session: product-spec.md (FR-2, 3, 5, 6, 9, 10, 11, 13, 14 reworded; FR-15
  to FR-19 added; proto, config, database and out-of-scope sections), acceptance.feature (AC-66 to
  AC-160 appended; AC-5, 10, 27, 32, 36, 50, 55, 57, 64 tagged `@out-of-scope`).
- Status: spec-ready → design-approved.

### Open Threads (from design.md § Open Risks)

- [ ] Alpaca edit/cancel behaviour unproven — paper-account gate at rollout, before the live variable.
- [ ] Seven defect reports to file, texts shown to the owner first — steps 6, 8, 10.
- [x] Follow-up feature created: **392 `broker-account-adoption-baseline`** (status `draft`), story files
  on `origin/feature/broker-account-adoption-baseline` (commit `cad06ec8`). Not to start before 390 has
  launched and its paper-account observations are recorded.
- [ ] Config migration number — re-derive before the integration merge.
- [ ] Feature 357 overlap on portfolio position listing — `/sdd-review impl-spec`.
- [ ] Build container must be deleted and the "gone" checks run — end of rollout.
- [ ] Owner's yes needed at rollout for: `platform.trading_state`, then `LIVE_TRADING_ENABLED`.
- [ ] IBKR parent fills are not recognised (trading finding row 36): IBKR automatic brackets do not
  open today. Not part of this feature; told to the owner at approval.

## Session 2026-12-24 — sdd-spec

- Generated implementation-spec.md with 43 steps. Status → implementation-ready.
- Discovery tree: `claude/live-paper-env-flexibility-393494@2f4bcb9 ≡ origin/feature/live-paper-any-environment`
  (merged `origin/main-dev@8d04892` before discovery; merge commit `2f4bcb9` pushed to the feature
  branch without force). Nine `codebase-discovery` digests, each with a matching `Checkout:` line.
- Step order = design.md §11 (D-48, D-56). Steps: 1–3 proto + stubs + agent parity guard; 4–7
  trading account mode with config migration part 1; 8–9 role gate, labels, registration record;
  10–11 live switch; 12–15 block with config migration part 2; 16–18 edit link (FR-18) and defect
  reports 5–7; 19–20 history filter (FR-19); 21 handler codes (OD-2); 22–24 watchdog stopgap and
  defect reports 1–3; 25–26 config allowlist; 27–29 portfolio and defect report 4; 30–31 analysis;
  32–33 agent; 34–35 UI `/trader`; 36–37 UI `/insights`; 38–40 deploy; 41–43 documents, durable
  suites, wording test.
- Key codebase findings:
  - **OD-1 (open, blocks Step 12).** The design's "one config migration file, extended by a later
    step" (D-12, D-31a, D-53f) meets the required CI job `migration-order-gate`
    (`.github/workflows/ci.yml:1023-1043`, `scripts/check-migration-order.py`): on a step PR whose
    base is the feature branch, editing the already-merged up file is refused as "an applied
    migration was modified (F-01)". The design did not see this. The spec is written for two files
    (`066` then `067`, each landing with its reader) and lists the two alternatives. Owner decides.
  - **OD-2 (open, decides Step 21).** The trading handler passes only four status codes to a client
    (`internal/handler/trading.go:231-264`); `ResumeAccount` (`:335-345`) turns every service
    refusal into `Internal`, and `Unavailable` has no case, so the "cancel again" answers of AC-145
    and AC-159 and today's rate-limit answers reach a client as `Internal`. Service-layer tests
    assert the codes the scenarios name. The spec proposes fixing both in Step 21. Owner decides.
  - Next config migration number is `066` on every `origin/*` ref (`064` is held by
    `origin/feature/marketdata-warm-set-ttl-prune`, `065` is the highest on this tree).
  - `scripts/config-wiring-stored.json` cannot be regenerated in the build container (no database,
    no `migrate`). Procedure = feature 386's recorded one: let CI's `config-wiring-stored` job
    regenerate it, download the artifact, commit it byte-for-byte as a second commit of the step PR.
  - Trading test fixtures: 115 pool-entry literals in 17 test files are keyed and will silently read
    as live once `isPaper` exists; every one must state its mode (Step 7). No IBKR id in the tree
    starts with `DU`. `fakeBroker.IsPaper()` is hard-coded true, `fakeReconciliationBroker` defaults
    to false.
  - `reconcileTick` has 1 production and 35 test call sites; its signature changes in Step 14.
  - The escalation seam is named `configSetConfigForwarder` (`trading.go:47`), wired inside the
    constructor; `internal/testdata/caller_ids.go` loses its last consumer and is deleted.
  - Analysis: the mode check goes before the repo-None return, so two existing repo-None tests must
    build a valid mode. The product spec's `app/pipeline/entry_backfill.py` does not exist (the file
    is `app/engine/entry_backfill.py`); no change to it is needed.
  - Portfolio: `GetPortfolio`'s handler wraps every error as `Internal`
    (`portfolio_handler.go:89-92`), so D-23's `InvalidArgument` needs new sentinel mapping.
  - UI: every Playwright session today has no role, so `canTrade` is false for all existing specs; a
    trader-session helper is needed. `AccountManagementPanel.tsx` has no importer and is deleted.
    `environmentMode` leaves the trader pages in Step 34 and the context in Step 36 (D-27).
  - Two durable suites say "Verbatim; do not edit by hand"; there is no generator. The recorded
    precedent for a signed change is a dated header line
    (`services/xstockstrat-config/acceptance/signal-map-instrumentation.feature:2`).
  - Feature 357 is not in progress on this tree (only its promoted suite and tests remain).
- Precondition P is not done: `scripts/homelab-release-env.py` and the branch
  `claude/homelab-release-env-python-port` do not exist yet. Steps 38–40 wait for it.
- Design-mandated differences from the spec template, recorded in the spec: no
  `docker-compose.yml` / `.do/*` entry for `LIVE_TRADING_ENABLED`; `TRADING_MODE` stays in the two
  `.do/*` files; all verification runs in the build container (D-46, D-50).
- Names chosen by the spec where the design fixed none (change them at `/sdd-review impl-spec` if
  wanted): migration suffixes `_trading_account_mode_keys` and
  `_trading_reconciliation_unreachable_ticks`; `scripts/check-live-trading-gate.py`;
  `scripts/tests/test_live_paper_docs_wording.py`; UI components `LiveConfirmDialog` and
  `TradingModeToggle`; new trading test files `trading_account_mode_test.go`,
  `trading_live_switch_test.go`, `trading_broker_unreachable_test.go`,
  `trading_watchdog_restart_test.go`; the seven defect-report slugs.

### Open Threads (after sdd-spec; replaces the list above)

- [ ] **OD-1** — one config migration file or two (blocks Step 12). Owner.
- [ ] **OD-2** — fix the trading handler's status mapping in Step 21, or file it as a defect. Owner.
- [ ] Precondition P — Python port PR merged to `main-dev` and proven by a staging deploy; record
  its merge SHA and deploy run in implementation-spec.md § Preconditions before Step 38.
- [ ] Alpaca edit/cancel behaviour unproven — paper-account gate at rollout, before the live variable.
- [ ] Seven defect reports to file, texts shown to the owner first — Steps 18, 24, 29.
- [x] Follow-up feature created: **392 `broker-account-adoption-baseline`**.
- [ ] Config migration number — `066` at spec time; re-derive at Step 4 and before the integration merge.
- [ ] Feature 357 overlap — not in progress at spec time; `/sdd-review impl-spec` re-checks.
- [ ] Stored wiring set — commit CI's artifact after Step 4 and after Step 12; again after any
  `main-dev` merge that touches config migrations.
- [ ] Build container must be deleted and the "gone" checks run — end of rollout.
- [ ] Owner's yes needed at rollout for: `platform.trading_state`, then `LIVE_TRADING_ENABLED`.
- [ ] IBKR parent fills are not recognised (trading finding row 36). Not part of this feature.

## Session 2026-12-24 — build container (D-46, D-50, D-52)

- **Container 190 `xss-build-390` EXISTS on pve01** (created 2026-12-24): unprivileged LXC, Debian
  13.6, 6 cores, 8 GB, `cpuunits 20`, rootfs `local-zfs:subvol-190-disk-0` 60 G, `onboot 0`, no mount
  point, DHCP on `vmbr0`. Host transfer directory: `/root/src/xss390-xfer` (mode 0700; holds `env`,
  `guard.py`, `storage.before`). **Both must be deleted at the end of the rollout** (owner: "B. But you
  need to delete it afterwards.") — teardown is runbook §2.9; this line is updated when it is done.
- Pre-checks passed: id 190 free; 15,666 MB available (floor 12,288); `local` storage content recorded
  as `snippets,backup,import,iso,vztmpl` (unchanged).
- No secret, token or key has entered the container.

## Session 2026-12-24 — sdd-spec + sdd-review impl-spec (advisory)

- `/sdd-spec` wrote implementation-spec.md (43 steps); status design-approved → implementation-ready.
- Tree at review: `claude/live-paper-env-flexibility-393494@0f4f5cac ≡ origin/feature/live-paper-any-environment`, main-dev merged.
- Result: 8 failures, 14 warnings (advisory — did not block). Overlap: no FAIL-level collision.
- Corrected in the spec right after the review (each checked in code first):
  - [x] Steps 10+11: live tests of Steps 7/9 would fail once the switch defaults to off — Step 11 now
    turns the switch on in those harnesses (C-08).
  - [x] Steps 34/36: `EnvironmentMode` type has nine importers the steps did not name — Step 34 moves
    them to `AccountMode` in `lib/tradingMode.ts`; greps are case-insensitive (F-08).
  - [x] Steps 34–37: UI verification is `pnpm run test:coverage` (40% over `src/lib/**`), as CI runs.
  - [x] Step 15: a test of the poller's real read of the seeded key (C-05).
  - [x] Step 14 keeps the failed count for `logTick`; Step 22 logs at ERROR when the already-halted
    alert fails (D-49); Step 41 covers trading CLAUDE.md § Order Replace (D-58(12)); Step 21 states its
    side effect on `ConfirmOrder` and the trading-state check.
  - [x] Review item 4 (`@AC-5 @feature-296`, poller write accepted) needs no sign-off: that scenario was
    retired by feature 306 with the operator's sign-off (`services/xstockstrat-config/acceptance/fix-config-keys-contract.feature:5-8`).
- Unresolved ✗ / ⚠ carried into execution:
  - Step 12: **OD-1** — two config migration files (066, 067) instead of the one file of D-12/D-53(f),
    because CI's `migration-order-gate` refuses an edited up-file on a step PR. Needs the owner's
    answer (P-03) — [x] owner: "Two files (Recommended)" (D-60a)
  - Step 21: **OD-2** — handler passes `Unavailable` and resume refusals to clients; new behaviour not
    in debate.md. Needs the owner's answer (C-18, P-03) — [x] owner: "Keep Step 21 (Recommended)" (D-60b)
  - Step 39: file name of the port's test is unknown until Precondition P merges — [x] pinned:
    `scripts/tests/test_homelab_release_env.py` (PR #1694)
  - Step 1: unverified — deprecating `trading_mode` may trip staticcheck SA1019 at `S:3185` before
    Step 6 — [x] confirmed in the container; owner: "Mark deprecated in unit 2" (Deviation Log, Step 1)
  - Step 19: unverified — the new background sync runs inside existing Alpaca registration tests whose
    harness may lack a portfolio client — [x] no portfolio client is involved (the sync writes ledger
    events); the real effect was a race with the transport restore in three tests, fixed in unit 8
    (Deviation Log, Step 20)
  - Step 31: the `real_pg` test skips locally, so its red run is seen only in CI (P-06) — [x] landed with Step 31; its red was not run anywhere (Deviation Log), its green is the CI job
  - Steps 18/24/29: defect report file names take the filing date — [x] filed 2026-12-24 (Steps 18, 24, 29)
  - Steps 30–36 leave the two insights pages failing at runtime on the feature branch until Step 36
    (harmless before integration) — noted
- Overlap findings (WARN, merge conflicts only): `scripts/config-wiring-stored.json` and
  `scripts/config-heal/catalog.tsv` with 330; `portfolio_service.go` with 357; `servicer.py` and
  `analysis.proto` with 385 (different messages). Migrations 066/067, the six proto field numbers and
  the new config key are free. A merge-order.md row for 390 is recommended, not yet written.
- Build container: Docker storage probe passed on the default storage (`overlayfs`; hello-world;
  image build) — **no hypervisor storage change was needed**. Toolchain: go1.27.5, golangci-lint 2.14.0
  (built with go1.27.5), node v24.20.0, pnpm 9.15.9, uv 0.14.0, Python 3.13.5, Docker 29.10.2, Compose
  v5.8.1, sops 3.13.3 and age 1.3.2 (binaries only, no key).

## Session 2026-12-24 — Precondition P (Python port of the release builder)

- PR #1694 `claude/homelab-release-env-python-port` → `main-dev`, commit `d57456fa` (one commit; parent
  `8d048926`). `scripts/homelab-release-env.sh` → `scripts/homelab-release-env.py`;
  `scripts/homelab-render.test.sh` → `scripts/tests/test_homelab_release_env.py` (143 cases: builder
  contract without Docker, then the render groups with `docker compose config` + `jq`). Both shell files
  and their allowlist lines deleted. `TRADING_MODE` untouched.
- Proof before commit (build container): red at collection without the port; 143 passed with it; whole
  `scripts` suite 692 passed, 3 skipped; ruff, shell-freeze, shellcheck, shfmt, `sops-secrets.test.sh`
  clean; differential run of old vs new on 22 inputs — 0 differences (leaf certificate values masked),
  repeated against the committed tree.
- Stated differences from the shell script (in the PR body): a missing required variable prints
  `homelab-release-env: <NAME> is required` (bash printed its own line-number prefix); a non-UTF-8 input
  is refused by name; script paths resolve from the script's location, not the working directory.
- `@AC-19 @feature-279` example changed with the owner's round-3 sign-off ("Accept the change
  (Recommended)"); the scenario text now says a commit that contains `scripts/homelab-release-env.py`.
- Container additions made for this work: `yq` 4.44.3 (checksum verified; `sops-secrets.test.sh` needs
  it) and `git config user.name/email` copied from the host. No secret entered the container.
- Step 39's test file name is pinned in the spec: `scripts/tests/test_homelab_release_env.py`.
- Bridge note for later steps: the host editor tools cannot write outside this session's worktree, so
  files for another worktree are written in the scratchpad and copied in.

## Session 2026-12-24 — sdd-execute (boot, execution gate)

- Port PR #1694: CI 51/51 green (`homelab-render` job: 143 passed); squash-merged into `main-dev` as
  `baf38f93`. Staging deploy verification is recorded below when the run finishes.
- Side finding (not this feature): every `Deploy dev` run on `main-dev` is marked failed because its
  job "Deploy to dev / deploy" targets the deleted DigitalOcean app; "Deploy to homelab staging /
  deploy" in the same run succeeds. The staging check for this feature reads the homelab job, not the
  run's overall conclusion.
- Owner decisions at the execution gate (`AskUserQuestion`, verbatim labels; debate.md D-60):
  - Run mode: "One approval, unit PRs (Recommended)" — this is the Phase-2 confirmation for all 43
    steps. Each atomic unit: build-container test → PR into `feature/live-paper-any-environment` →
    merged by the agent when CI is green. Stops: blocker, deviation from the spec, defect report texts.
  - OD-1: "Two files (Recommended)" — amends D-12/D-31a/D-53(f); product-spec § Database Changes updated.
  - OD-2: "Keep Step 21 (Recommended)".
- merge-order.md: no row written. The file lists only hard ordering constraints; the overlaps with 330,
  357 and 385 are textual (WARN) and its coverage note says those are intentionally not listed.
- Local branch note: this worktree's branch `claude/live-paper-env-flexibility-393494` is the local
  copy of `feature/live-paper-any-environment` (pushed as `HEAD:feature/live-paper-any-environment`).
- Units (from `**Lands with**`): {1,2,3} {4,5,6,7} {8,9} {10,11} {12,13,14,15} {16,17} {18} {19,20}
  {21} {22,23} {24} {25,26} {27,28} {29} {30,31} {32,33} {34,35} {36,37} {38,39,40} {41,42,43}.
- Precondition P proven on staging: deploy run `51674157701`, job "Deploy to homelab staging / deploy"
  succeeded; release `baf38f93e0a3-5167415770101` is current; on-VM comparison with the previous
  release `8d048926cbcb-…`: 55 keys both, same order, no key added or removed, no value differing outside
  the 13 `IMAGE_*` digests and 24 leaf certificate/key lines; `TRADING_MODE=paper`,
  `APPLICATION_ENV=staging` unchanged; 12 containers healthy. Recorded in the spec's Precondition P.
- Tooling setup (steps 1–3): codegen image `xstockstrat-codegen` ⬇ built in the container from
  `Dockerfile.codegen` (buf lint, `buf breaking` against local `main-dev`, generation) · uv ✓ ·
  agent deps ⬇ `uv sync --extra dev --frozen` · ruff ✓ (the `scripts` venv's 0.17.4; the agent's dev
  extra has no ruff, CI installs it with pip) · go1.27.5 ✓ · golangci-lint 2.14.0 ✓ · pnpm 9.15.9 ✓.
- **Standing authorization (owner, 2026-12-24): "Yes, fix and report (Recommended)"** — when a unit's
  own change breaks a lint or test on a line outside its file list and the smallest fix is on that
  line, fix it, log it in the Deviation Log and report it in the next progress update, without
  stopping. Anything that changes behaviour, widens a unit's purpose, or touches a migration, proto
  field or config key still stops and asks.
- **Carried into unit {4,5,6,7}** (owner: "Mark deprecated in unit 2"): mark
  `GetTradingEnvironmentResponse.trading_mode = 1` `[deprecated = true]` with the comment "always
  TRADING_MODE_UNSPECIFIED; the mode belongs to the account", regenerate the stubs, and add
  `packages/proto/trading/v1/trading.proto` + `packages/proto/gen/**` to that unit's staged files.

### Step 1 — proto: mode, live-switch and block fields; old-rule comments [done]
- Unit {1,2,3}. Added `BrokerAccount.broker_unreachable = 13`, `RegisterBrokerAccountRequest.trading_mode = 5`,
  `GetTradingEnvironmentResponse.live_trading_enabled = 3`, `Portfolio.trading_mode = 18`,
  `GetAttributionRequest.trading_mode = 4`, `QueryPnLPatternsRequest.trading_mode = 6`; rewrote the
  old-rule comments; PROTO-2/PROTO-3 rows corrected. `buf lint` and `buf breaking` (against `main-dev`) pass.
- Files modified: `packages/proto/{trading,portfolio,analysis,common,config}/v1/*.proto`, `packages/proto/docs/context-constitution.md`
- Deviations: field 1 of `GetTradingEnvironmentResponse` is not yet marked deprecated — moved to unit {4,5,6,7} (Deviation Log). TDD: N/A.

### Step 2 — proto-gen: regenerate Go, Python and TypeScript stubs [done]
- Unit {1,2,3}. `./scripts/buf-gen.sh` inside the codegen image; 44 generated files changed; a second
  run reproduces them (`git diff --exit-code packages/proto/gen/` empty). Trading and portfolio build;
  UI typechecks; trading, portfolio and marketdata lint clean.
- Files modified: `packages/proto/gen/**`
- Deviations: none. TDD: N/A.

### Step 3 — service: agent account projection carries `broker_unreachable` [done]
- Unit {1,2,3}. AC-88 (projection half) red: `test_account_to_dict_covers_every_broker_account_field`
  failed on the regenerated descriptor ("Extra items in the left set: 'broker_unreachable'", 1 failed,
  10 passed) → green: 11 passed; whole agent suite 1048 passed, coverage 90.04%.
- Files modified: `services/xstockstrat-agent/app/client.py`, `services/xstockstrat-agent/tests/test_broker_account_client.py`
- Deviations: none.

### Step 4 — migration: config migration, part 1 — retire `trading.broker.paper` [done]
- Unit {4,5,6,7}. Migration `066_trading_account_mode_keys` (highest on every `origin/*` ref was 065)
  deletes the two `trading` / `broker.paper` rows; the down file re-inserts them exactly as 059 seeded
  them. Catalog row removed. Offline check only (no database): up/down pair present, down mirrors up.
  `--declared-from … --declared-migration 066…up.sql` exit 0 (`PENDING: …broker.paper:seeded-unread`,
  from the stale stored set). `scripts/config-wiring-stored.json` follows as the CI-artifact second commit.
- Files modified: `services/xstockstrat-config/migrations/066_trading_account_mode_keys.up.sql`,
  `services/xstockstrat-config/migrations/066_trading_account_mode_keys.down.sql`, `scripts/config-heal/catalog.tsv`
- Deviations: interim wiring-test red before the stored-set commit (Deviation Log). TDD: N/A.

### Step 5 — test: config migration shape test [done]
- Unit {4,5,6,7}. Red without the migration files: "expected exactly one
  *_trading_account_mode_keys.up.sql, got []" (and `.down.sql`). Green: config suite 484 pass / 0 fail,
  coverage 94.37% lines; `pnpm run lint` 0 errors.
- Files modified: `services/xstockstrat-config/src/__tests__/tradingAccountModeKeysMigration.test.ts`
- Deviations: none.

### Step 6 — service: trading takes the mode from the account [done]
- Unit {4,5,6,7}. The pool entry carries `isPaper` + `displayName`; `environmentIsPaper` and
  `resolveTradingMode` are gone; registration requires PAPER or LIVE; the IBKR `DU` check, the
  inactive-account guard on credential update, the order-mode assertion, the no-cross-mode fallbacks
  (place, cancel, replace, fill poller) and the account-mode stamping of flatten and offline records are
  in. `GetTradingEnvironment` returns only `application_env`. Field 1 of its response is now marked
  deprecated and the stubs are regenerated (carried from Step 1).
- Green: `go test ./... -race` all 8 packages ok, total coverage 85.2%; `golangci-lint` 0 issues;
  greps for `environmentIsPaper|resolveTradingMode|broker\.paper` in `trading.go`: no hit.
  UI `tsc --noEmit` and `pnpm run lint` exit 0 with the deprecated marker.
- Files modified: `services/xstockstrat-trading/internal/service/trading.go`,
  `packages/proto/trading/v1/trading.proto`, `packages/proto/gen/**`
- Deviations: proto + stubs staged in this unit; offline recompute reads the stored record for an
  account that has left the pool (both in the Deviation Log).

### Step 7 — test: account-mode tests; every pool fixture states its mode [done]
- Unit {4,5,6,7}. Red on the old `trading.go`: the package does not compile ("unknown field isPaper in
  struct literal of type brokerPoolEntry", "entry.isPaper undefined"). Green: 23 tests in
  `trading_account_mode_test.go` (AC-1, 2, 3, 4, 6, 7, 8, 14, 15, 18, 19, 20, 21, 30, 31, 34, 37, 38,
  39, 40, 41, 42, 112, 113, 120, 121, 122 and the D-14 fallbacks) and the whole package pass. Mutation
  check: with the poller's mode comparison forced true, `TestSoleAccountFallbacksNeverCrossModes_D14`
  fails ("the live account's broker was called 1 time(s) for a paper order").
- 115 pool-entry literals and 30 `fakeReconciliationBroker` literals in 17 files state `isPaper: true`.
  Four existing tests needed more than that because of the new gates:
  `TestPollFills_LegacyAccountAdoptsSoleEntry_AC3` (its order now states PAPER),
  `TestRegisterAndUpdate_IBKRIncompleteBlob_InvalidArgument` and
  `TestUpdateBrokerAccountCredentials_RejectsOffline` (stored records are active and paper),
  `TestSnapshotOfflinePositions_NoBaselineFallback` (its service gets the offline account's pool entry).
  `trading_order_state_audit_test.go` passes the pool entry to `recordOfflineOrder` (new signature).
- Files modified: `trading_account_mode_test.go` (new), `trading_paper_env_test.go` (deleted) and the 19
  test files of the step's list, all under `services/xstockstrat-trading/internal/service/`
- Deviations: none.

### Step 4 — stored wiring set (second commit of the unit)
- `scripts/config-wiring-stored.json` is the artifact `config-wiring-stored` of CI run 51681673075 on
  the unit's first commit, added byte for byte: the two `trading/broker.paper` rows are gone (476 → 474
  rows) and `inputs_sha256` is new. CI's fresh dry run equals the committed
  `scripts/config-heal/dryrun-fresh.tsv`, so that file is unchanged.
- Before this commit that run failed three jobs, all from the stale stored set: "Config stored-set
  freshness", "Config key wiring (whole-tree)" and "Scripts Python lint and test".

### Step 8 — service: trading-scope gate, account labels in alerts, live-registration record [done]
- Unit {8,9}. `RequireTradingScope` (bit 0x08, shares `hasScope` with `RequireAdminScope`) gates the
  four live actions: `PlaceOrder` (pooled account live), `ReplaceOrder` (order stored LIVE or pooled
  account live), `RegisterBrokerAccount` (requested mode LIVE), `UpdateBrokerAccountCredentials` (stored
  mode live). Cancel, confirm, deregister, reads, resume and the internal flatten are not gated.
- Six alert sites name the account as `<display name> (<mode>)` (`accountLabel`; bare id when the
  account is not pooled). A live registration writes `account.live_registered` on `account:{id}` and
  sends the owner one WARNING alert, detached and best-effort; the alert call is bounded by the
  existing 10 s `ledgerEmitTimeout`.
- Files modified: `services/xstockstrat-trading/internal/middleware/authz.go`,
  `services/xstockstrat-trading/internal/service/trading.go`
- Deviations: none.

### Step 9 — test: role gate, alert labels, live-registration record [done]
- Red on the tree without Step 8: `undefined: RequireTradingScope` (middleware) and
  `svc.accountLabel undefined` (service); neither package compiles. Green: `go test ./... -race` all 8
  packages ok, total coverage 85.2%; `golangci-lint` 0 issues; `gofmt -l` empty.
- New tests: `TestRequireTradingScope`; `TestTradingScope_OnTheWire_AC115_AC116`;
  `TestPlaceOrder_LiveAccountNeedsTradingScope_AC115`, `TestReplaceOrder_LiveNeedsTradingScope_AC115`,
  `TestLiveAccountChangesNeedTradingScope_AC115`, `TestPaperAndRiskReducingCallsNeedNoTradingScope_AC116`,
  `TestRegisterLiveAccount_LeavesARecordAndTellsTheOwner_AC134`,
  `TestOtherAccountChangesLeaveNoLiveRecord_AC135`,
  `TestRegisterLiveAccount_SurvivesLedgerAndNotifyOutage_AC136`,
  `TestApprovalAlert_NamesTheAccountAndMode_AC65`, `TestAccountLabel`,
  `TestReconciliationAlerts_NameTheAccountAndMode_AC100`; exact resume and halt strings added to
  `TestResumeAccountSvc_HappyPath` and `TestHaltAccount_DBWriteFailureDoesNotRollBack`.
- Each scope guard removed alone turns a named test red (list in the Deviation Log entry). With the
  `recordLiveRegistration` call removed, the AC-134 test fails.
- Live harnesses of unit {4,5,6,7} now call with scope 8 (`callerCtx`/`acctCtx`); paper calls keep scope
  0. No existing test pinned the old alert titles, so item 4 only adds assertions. The wire fixture of
  `TestBrokerAccountRefusals_OnTheWire` states `IsPaper: true` (it tests ownership, not the scope).
- Files modified: `internal/middleware/authz_test.go` and, under `internal/service/`,
  `trading_owner_scope_test.go`, `trading_account_mode_test.go`, `trading_resume_account_test.go`,
  `trading_bracket_test.go`, `trading_reconciliation_test.go` (all in `services/xstockstrat-trading/`)
- Deviations: `PlaceOrder`, a successful cancel and a paper order are tested in-package through the
  production interceptor function instead of over the gRPC wire (Deviation Log).

### Step 10 — service: live-trading switch [done]
- Unit {10,11}. `LIVE_TRADING_ENABLED` is read once at boot (`config.LoadFromEnv`: on only for the
  exact value `true`) and logged once in `main.go`. `liveTradingEnabled()` reads a missing config as
  off. With the switch off `LoadBrokerPool` pools a live broker account without decrypting its keys
  and without a client (broker type, owner, display name, halt and credential state kept; one INFO
  line per account).
- `brokerPoolEntry.routable()` (not OFFLINE and has a client) replaces the OFFLINE test in the fill
  poller, reconciliation, position sync, credential health and `flattenAndHalt`. The fill poller
  drops the orders of such an account before its account lookups; the bracket watchdog skips such an
  account before it starts a flatten. `resolveAccount` keeps its OFFLINE test (it selects, it does not
  call a client).
- `requireLiveTrading` returns `FailedPrecondition` "live trading is not enabled on this deployment"
  in `RegisterBrokerAccount`, `PlaceOrder`, `ReplaceOrder`, `ConfirmOrder`, `CancelOrder`,
  `SnapshotOfflinePositions`, `UpdateBrokerAccountCredentials` and `ResumeAccountSvc`, each after
  ownership (and after the role gate where one exists). An order is live when its stored mode is LIVE
  or its pooled account is live (`orderIsLive`). Deregister and reads are not gated.
  `GetTradingEnvironment` reports `live_trading_enabled`.
- Pool walk (instruction 3): the eight `range` sites over the pool and every broker-client call were read.
  Every client use sits behind a `routable()` snapshot, an RPC gate, or `flattenAndHalt`'s own guard;
  `LoadInflightOrders` touches no client; the bracket-leg poller takes its entries from the fill
  poller's routable snapshot.
- Files modified: `services/xstockstrat-trading/internal/config/config.go`,
  `services/xstockstrat-trading/cmd/server/main.go`,
  `services/xstockstrat-trading/internal/service/trading.go`
- Deviations: none.

### Step 11 — test: nil-client live accounts, gated RPCs, boot parsing [done]
- Red on the tree without Step 10: `LoadFromEnv().LiveTradingEnabled undefined`, `unknown field
  LiveTradingEnabled`, `e.routable undefined`; `internal/config` and `internal/service` do not
  compile. With Step 10 alone, 49 existing tests failed with the switch refusal. Green: `go test ./...
  -race -count=1` all 8 packages ok, total coverage 85.2%; `golangci-lint` 0 issues; `gofmt -l` empty;
  `go vet` clean; the new tests pass 15 times in a row with the race detector.
- New file `trading_live_switch_test.go` (13 tests): one pool with a live Alpaca, a live IBKR and a
  live offline account (no client) beside a paper account with a counting broker, five ticks of every
  loop plus `LoadInflightOrders`, then place, cancel and replace on the same pool (AC-52, 107, 108);
  per-call refusals with nothing written (AC-24, 25, 43, 45, 48, 53, 54); paper still trades (AC-26);
  reads and deregister (AC-44, 49); role before switch (AC-117); boot with an undecryptable live blob
  (AC-138); the flatten's own guard; the switch-on path. `config_test.go` has the value table.
  Register, credential update, confirm, snapshot and resume act on a stored record, not on the pool,
  so they run in their own tests.
- Guard removed alone → red test. Fill-poller pool guard, reconciliation guard, position-sync guard,
  credential-health guard: `TestLiveTradingOff_BackgroundWorkSkipsLiveAccounts_AC52_AC107_AC108`
  (nil-client panic). Fill-poller order skip and watchdog skip: the same test (lookup count, log
  count). `flattenAndHalt` guard: `TestFlattenAndHalt_LiveAccountWithoutAClient`. Gates: place →
  `…PlaceRefused_AC25_AC45`; cancel → `…CancelRefused_AC43`; confirm, replace →
  `…ReplaceAndConfirmRefused_AC53`; snapshot, resume → `…SnapshotAndResumeRefused_AC54`; register →
  `…RegisterRefused_AC24` and the wire test; credential update → `…CredentialUpdateRefused_AC48` and
  the wire test; boot decrypt condition → `TestLoadBrokerPool_LiveKeysNotDecryptedWhileOff_AC138`;
  either half of `orderIsLive` → `…CancelRefused_AC43`.
- Earlier live tests (instruction 8): `registrationSvc` and `orderSvc` set the switch on, so every
  live test of units {4–7} and {8,9} runs with it on; `haltedRecord` states `IsPaper: true` and the
  resume happy path sets a live record with the switch on. The spec's grep also lists
  `trading_reconciliation_test.go`; its live entries are only walked by loops with a client, so it
  needed no change.
- Files modified (all under `services/xstockstrat-trading/internal/`):
  `service/trading_live_switch_test.go` (new), `config/config_test.go`,
  `service/trading_account_mode_test.go`, `service/trading_owner_scope_test.go`,
  `service/trading_resume_account_test.go`, `service/trading_offline_test.go`
- Deviations: `trading_offline_test.go` is outside the step's list; the wire harness runs with the
  switch off (both in the Deviation Log).

### Step 12 — migration: config migration, part 2 — retire `systemic_threshold_pct`, seed `unreachable_ticks` [done]
- Unit {12,13,14,15}. Number re-derived on every `origin/*` ref: highest is `066`, so the files are
  `067_trading_reconciliation_unreachable_ticks.up.sql` / `.down.sql`. Up: delete
  `trading` / `reconciliation.systemic_threshold_pct` (every environment and user), then insert
  `reconciliation.unreachable_ticks` (`int`, `10`, actor `system:config-migration-feature-390`) for
  staging and production if absent. Down: delete those two rows only while they still carry that actor
  and value `10`, then restore the retired key (`float`, `0.5`, the `041` description) if absent. The
  restored rows carry `updated_by = 'system:config-migration-041'`, the actor that wrote them (my
  choice; the spec names no actor for the restore).
- `scripts/config-heal/catalog.tsv`: the retired key's row is deleted; no row is added for the new key
  yet (Deviation Log). Offline check in place of a live apply: both files read side by side; the down
  removes exactly what the up seeds and restores exactly what the up deletes.
- Files modified: `services/xstockstrat-config/migrations/067_trading_reconciliation_unreachable_ticks.up.sql`,
  `services/xstockstrat-config/migrations/067_trading_reconciliation_unreachable_ticks.down.sql`,
  `scripts/config-heal/catalog.tsv`
- Deviations: catalog row decided at the stored-set commit; three interim wiring lines (Deviation Log).
- TDD: N/A (SQL migration; its shape test is Step 13).

### Step 13 — test: config migration shape test, part 2 [done]
- Red with the two `067` files moved away: both new cases fail with "expected exactly one
  *_trading_reconciliation_unreachable_ticks.up.sql, got []" (and `.down.sql`); the two `broker.paper`
  cases stay green. Green: `pnpm run test:coverage` exit 0, `pnpm run lint` exit 0 (0 errors).
- Two cases in `tradingAccountModeKeysMigration.test.ts`: the up is exactly the scoped delete and one
  insert-if-absent with a staging and a production tuple; the down's delete is compared as a whole
  statement (actor, value `10`, `user_id IS NULL`) and its restore has the two `0.5` tuples with a
  namespace-relative key.
- Files modified: `services/xstockstrat-config/src/__tests__/tradingAccountModeKeysMigration.test.ts`
- Deviations: local `seedTuples` helper in place of `seedRows` (Deviation Log).

### Step 14 — service: broker failure typing, per-account block, escalation removed [done]
- Adapters: Alpaca and IBKR `ListOrders` / `GetPositions` return `ErrInvalidCredentials` for 401/403
  and `ErrRateLimited` for 429 (`readStatusErr`); every other status stays untyped. The IBKR handshake
  types 429 as `ErrRateLimited` and `sessionErr` keeps it, so every IBKR call refused at the handshake
  reads as a rate limit with nothing sent.
- Service: the platform-wide escalation is gone (`escalateSystemic`, `configSetter`,
  `configSetConfigForwarder`, `Watcher.SetConfig`, the `trading.escalation.systemic` counter). A failed
  read that is neither sentinel counts toward the account's own run (`<account>:unreachable` in
  `reconcileCandidates`); the run restarts when both broker reads answer. At
  `max(unreachable_ticks, 1 + grace_ticks)` consecutive failed ticks the account is blocked in memory
  (`brokerUnreachable`, under `haltedMu`): `PlaceOrder` and `ReplaceOrder` return `FailedPrecondition`
  after the halt check and before the `trading_state` gate; cancel and the flatten are not gated. One
  CRITICAL `broker_connectivity` alert on block, one WARNING on lift. Only a tick with every read and
  lookup answered and no mismatch (in grace or not) lifts the block. Halt, resume and deregister drop
  the run and the block. `recordToProtoAccount` takes the flag; `protoAccount` is its only production
  caller.
- Not changed, checked by test: the flatten on a rate-limited IBKR handshake already halts first
  (existing `ErrRateLimited` branch); `ensureSession`'s joiner recall is as before.
- Not covered by a red test: the re-check inside `blockUnreachable` that the account is still pooled
  and not halted (a race guard; the check before the lock is covered).
- Files modified (all under `services/xstockstrat-trading/internal/`): `broker/alpaca.go`,
  `broker/ibkr.go`, `broker/ibkr_session.go`, `config/config.go`, `telemetry/otel.go`,
  `service/trading.go`
- Deviations: the tick counts are read in `reconcileOnce`; `otel.go` re-alignment (Deviation Log).

### Step 15 — test: block boundaries, classification, mapper parity, escalation gone [done]
- Red on the tree without Step 14: `internal/service` does not compile (`too many arguments in call to
  recordToProtoAccount`, `h.svc.isBrokerUnreachable undefined`, `reconcileTick` argument type) and
  `TestEnsureSession_FailureClassification` fails in `internal/broker`. Green: `go test ./... -race
  -count=1` all 8 packages ok, total coverage 86.6%; `golangci-lint` 0 issues; `gofmt -l` empty;
  `go vet` clean; the new tests pass 15 times in a row with the race detector.
- New file `trading_broker_unreachable_test.go` (21 tests, one harness: two paper Alpaca accounts, a
  live one and an offline one of one owner): AC-74 with the five order types and the alert-once check
  through tick 20, D-25, AC-28, 75, 76, 77 (NEW and PARTIALLY_FILLED), 78, 79, 80/81 through the real
  Alpaca and IBKR clients with 503 controls, 82, 83, 84, AC-51 (trading half, with a control read of
  `platform.trading_state`), the seeded-key read through `reconcileOnce` (snapshot 3, no row 10; the
  watcher's `config.read_key` records are the counting probe), the cancelled tick, the descriptor
  parity test with an empty exemption set. AC-101/102 in `trading_flatten_rejection_test.go`, AC-103 in
  `trading_rate_limit_test.go`, adapter typing in `alpaca_test.go`, `ibkr_test.go` and
  `ibkr_session_internal_test.go`. The escalation tests, `fakeConfigSetter`, the two `SetConfig` tests
  and `testdata/caller_ids.go` are deleted.
- Guard removed alone → red test. Place refusal → `…BlocksTheAccountAlone_AC74`; replace refusal →
  `…AccountCanStillBeDeRisked_AC77`; credential case → `…DoNotCount_AC80_AC81` and
  `TestReconcileTick_InvalidCredentialsSkipTheAccount`; rate-limit case → `…DoNotCount_AC80_AC81`;
  halted-not-counted → `…HaltedAccountIsNeverBlocked`; alert once → `…AC74`; lift alert only on the
  transition → `…LiftsOnTheFirstCleanTick_AC76`; lift only when clean and mismatch-in-grace →
  `…MismatchOnRecoveryKeepsItClosed_AC78`; either lookup failure → `…FailedLookupDoesNotLift`; run
  restart → `…NonConsecutiveFailuresDoNotBlock_AC75`; halt drops block and run → `…HaltClearsTheFlag_AC83`;
  resume → `…ResumeDropsTheRunAndTheBlock`; deregister → `…DeregisterDropsTheBlock`; grace floor →
  `…NeverInsideTheGraceWindow_D25`; key and default of the read → `TestReconcileOnce_ReadsUnreachableTicks`;
  response flag → `…EveryAccountResponseReportsIt_AC82`; mapper field → `TestRecordToProtoAccount_SetsEveryField_D30`;
  cancelled tick → `TestReconcileTick_CancelledContextCountsNothing`; credentials hint →
  `…RefusalPointsAtInvalidCredentials`; Alpaca 401/403 and read 429 typing →
  `TestAlpacaReads_TypeCredentialAndRateLimitStatuses_F390`; IBKR handshake 429 → AC-101, AC-103,
  `TestIBKR_RateLimitTyping_F390`, `TestEnsureSession_FailureClassification`.
- Spec greps: no `escalateSystemic|configSetter|configSetConfigForwarder|x-internal-caller|systemicThresholdPct|RecordEscalationSystemic|systemic_threshold_pct`
  in non-test Go; no `fakeConfigSetter|RecordEscalationSystemic|escalation.systemic|ReconciliationPollerCallerID`
  in tests; one reader of `reconciliation.unreachable_ticks`. `systemic_threshold_pct` survives in
  `041` (history), the `067` files and their test, the stored set (until its commit) and the three
  documents of Steps 41–42.
- Files modified (all under `services/xstockstrat-trading/internal/`):
  `service/trading_broker_unreachable_test.go` (new), `service/trading_reconciliation_test.go`,
  `service/trading_telemetry_test.go`, `service/trading_ibkr_auth_test.go`,
  `service/trading_rate_limit_test.go`, `service/trading_flatten_rejection_test.go`,
  `service/telemetry_allowlist_test.go`, `config/config_test.go`, `broker/alpaca_test.go`,
  `broker/ibkr_test.go`, `broker/ibkr_session_internal_test.go`, `testdata/caller_ids.go` (deleted);
  outside the list: `service/trading_live_switch_test.go`, `service/trading_account_mode_test.go`
- Deviations: two test lines outside the step's list (Deviation Log).

### Step 12 — stored wiring set (second commit of the unit)
- `scripts/config-wiring-stored.json` is the artifact `config-wiring-stored` of CI run 51692979531 on
  the unit's first commit, added byte for byte: the two `trading/reconciliation.systemic_threshold_pct`
  rows are gone, the two `trading/reconciliation.unreachable_ticks` rows (from `067`) are new, 474 rows
  as before, and `inputs_sha256` is new. CI's fresh dry run equals the committed
  `scripts/config-heal/dryrun-fresh.tsv`, so that file is unchanged.
- Catalog row (Step 12 instruction 5, Deviation Log): with this stored set
  `node scripts/check-config-wiring.mjs --final` exits 0 and names neither key, so no row is added to
  `scripts/config-heal/catalog.tsv` for `trading.reconciliation.unreachable_ticks`. `--doc-check` exits
  0; `node --test scripts/config-wiring.test.mjs` 75 of 75 pass; `tests/test_config_wiring_stored.py`
  3 passed.
- Before this commit that run failed three jobs, all from the stale stored set: "Config stored-set
  freshness", "Config key wiring (whole-tree)" and "Scripts Python lint and test".

### Step 16 — service: an edited order stays linked to its broker order; stop-order guard [done]
- Adapter: `BrokerOrder` carries `CreatedAt`, `ReplacedBy`, `Qty`, `LimitPrice`, `StopPrice`;
  `AlpacaOrder.normalized()` builds it for replace, single read and list (`SubmitOrder` keeps its own
  mapping; IBKR leaves the new fields zero). `UpsertOrder`'s conflict branch now also writes `qty`,
  `limit_price`, `stop_price`, `time_in_force`; all six callers pass the whole order.
- `ReplaceOrder`: a non-empty id in the broker's answer becomes the order's broker order id; the
  final write, the stored replay response and `order.replaced` (`broker_order_id`,
  `previous_broker_order_id`) carry it. On a non-IBKR account, after the time-in-force check and
  before the intent id: a PARTIALLY_FILLED order, and a MARKET or LIMIT order with a stop price, are
  refused with `FailedPrecondition` "… cancel it and place a new order" (no intent row, no broker call).
- Reconciliation: `ignorableUnmatchedOrder` (status clause only: raw `replaced` / `pending_replace`)
  skips the replaced half of an edit in the unknown-order step and clears its candidate. The
  `registeredAt` argument is passed as the zero time until Step 19.
- `CancelOrder`, not-cancelable path: re-read error and raw `canceled` unchanged; raw `replaced` links
  to the successor (`linkReplacedOrder`: id, non-zero quantity and limit, stop only for STOP and
  STOP_LIMIT, only while the tracked broker id is still the one read; written with reason
  `cancel_link`) and is released; `filled` / `expired` / `rejected` are stored "not canceled" as
  before; every other status is released. Released → the earlier intent state and `Unavailable`
  "…cancel again"; not released → UNKNOWN and "…refused by the broker and its cancel intent could not
  be released…". `releaseMutationIntent` is the shared core; the rate-limit refusal keeps its texts.
- **Owner decision (P-04), 2026-12-24.** The spec's branch order would have released a
  `partially_filled` re-read without recording the fill, which drops durable rule
  `@AC-10 @feature-251` (recon and D-54 had it as PRESERVE). Asked through `AskUserQuestion` how a
  refused cancel of a partly filled order should behave; the owner chose **"Record fill, then retry
  (Recommended)"**: the fill is recorded and `order.partially_filled` is emitted as before, then the
  cancel intent is released and the answer is "cancel again". Deviation Log has the entry.
- Stop-order guard: `maybeSubmitBracket` returns for a STOP, STOP_LIMIT or TRAILING_STOP order whose
  broker order carries no leg id. All three callers pass a non-nil broker order.
- Files modified (all under `services/xstockstrat-trading/internal/`): `broker/broker.go`,
  `broker/alpaca.go`, `repository/trading_repo.go`, `repository/order_intent_repo.go` (interface
  comment), `service/trading.go`
- Deviations: the `partially_filled` branch (owner decision); the verification grep's spacing
  (Deviation Log).

### Step 17 — test: edit link, cancel link, refused edits, stop-order guard [done]
- New `service/trading_replace_id_test.go`: AC-142 (id "b-2" adopted, stored replay and
  `order.replaced` carry "b-2" / "b-1", the fill poll reads "b-2", the cancel is sent for "b-2"),
  AC-148 (same id, empty id, no order: "777" kept on IBKR), AC-146 (four refusal rows, paper and
  live), the edits that stay allowed (Alpaca STOP / STOP_LIMIT / TRAILING_STOP with a stop price,
  Alpaca LIMIT and MARKET without one, IBKR partly filled, IBKR MARKET with a stop price), AC-144 at
  the service layer. New CI-only `repository/trading_repo_edit_dbtest_test.go` (AC-144 reload through
  `ListSubmittedOrders`, the start-up load).
- `trading_cancel_not_cancelable_test.go`: AC-145; the link's value table (D-58.1); AC-159 for
  `accepted`, `pending_replace`, `replaced`, `pending_cancel`, `done_for_day`, `stopped`; the
  owner-decision case for `partially_filled`; both not-released paths (row reclaimed, release
  errored); `filled` / `expired` / `rejected` stored "not canceled" and replayed.
- `trading_reconciliation_test.go`: AC-143, AC-147, AC-157. `trading_bracket_test.go`: AC-160 and
  the guard's boundaries (D-59); `fakeOrderIntentRepo` gains `ReleasePendingIntent`.
  `trading_order_state_audit_test.go`: the partly filled replace test runs on an IBKR entry.
  `trading_rate_limit_test.go`: the AC-30 case asserts the full rate-limit wording.
  `broker/alpaca_test.go`: the PATCH fixture answers with a new id; `TestAlpacaOrder_NormalizedMapping_F390`.
  `repository/trading_repo_test.go`: `fullUpdateSet` has the four columns.
- TDD red (new tests, `service/trading.go` and `repository/trading_repo.go` as before the unit):
  `internal/service` FAIL — AC-142, AC-143, AC-145, AC-148, AC-159, AC-160, the link table, the stop
  guard boundaries, the partly filled case, the reclaimed-intent case and
  `TestFillEmit251_AC10_CarriesSideSourceAndFees` fail, and AC-146 panics in the broker fake (the edit
  reaches the broker), which ends the package run; AC-144 fails when run alone ("written broker id …
  = [b-1 7 99.5 gtc], want [b-2 7 99.5 gtc]"). `internal/repository` FAIL —
  `TestUpsertOrder_RequiresApprovalFromStatus_F321_AC3`. AC-147 and AC-157 pass before and after:
  they pin behaviour the design keeps.
- TDD green: `go test ./... -race -count=1` — 8 packages ok, total 86.8%; `golangci-lint` 0 issues;
  `gofmt -l` empty; `go vet` and `go vet -tags dbtest ./internal/repository/...` clean; the F390
  tests pass 8 runs in a row with the race detector.
- Guard by guard: 58 one-guard mutations over the unit's change (adapter mapping, the four upsert
  columns, id adoption and the event fields, both refusals and their broker and order-type limits,
  the ignorable statuses and the cleared candidate, the finished statuses, the link and each value
  it adopts, the release and both of its answers, the stop guard and its order types and leg ids).
  Each turns a named test red. One had no test at first (a release that returns an error is not a
  release); `TestCancelOrder_RefusedAndReleaseErrored_F390` was added for it.
- Not run here: `trading_repo_edit_dbtest_test.go` needs PostgreSQL; it compiles under the `dbtest`
  tag and runs in CI job `trading-db-test`.
- C-13: no order fixture is built the same way in two files, so nothing moved to `internal/testdata`.
- Files modified (all under `services/xstockstrat-trading/internal/`):
  `service/trading_replace_id_test.go` (new), `repository/trading_repo_edit_dbtest_test.go` (new),
  `service/trading_cancel_not_cancelable_test.go`, `service/trading_reconciliation_test.go`,
  `service/trading_bracket_test.go`, `service/trading_order_state_audit_test.go`,
  `service/trading_rate_limit_test.go`, `broker/alpaca_test.go`, `repository/trading_repo_test.go`;
  outside the list: `service/trading_fill_side_test.go`
- Deviations: one test file outside the step's list; the service-layer half of AC-144 uses a
  recording database (Deviation Log).

### Step 19 — service: history filter, registration sync, position tolerance [done]
- Lands with Step 20 as unit 8, commit "steps 19+20", branch
  `feature-steps/live-paper-any-environment-step-19-20`. Unit 7 (Step 18, the three defect reports)
  is not filed yet: the drafts wait for the owner's answer (P-04), so unit 8 lands before it.
- `brokerPoolEntry.registeredAt` is the account row's `created_at`. It is set on three lines: boot
  (one line builds both the broker entry and the live entry without a client), registration and
  credential update (which re-reads the record, so the original time is kept). Offline entries do
  not carry it; offline accounts are not reconciled.
- `ignorableUnmatchedOrder(bo, registeredAt)`: besides the replaced half of an edit, an unmatched
  order is skipped when both times are set, the order was created strictly before the registration
  and its raw status is `filled`, `canceled`, `expired` or `rejected`. No clock margin.
- Registration sync: after the pool insert and the credential check, a non-IBKR account whose
  credentials are not known invalid gets one `syncAccountPositions` in the background on
  `context.WithoutCancel(ctx)`. A failure is logged by the sync itself
  ("syncPositions: GetPositions failed"). No sync after a credential update.
- Position check: the diverging-symbol test and the accept test both use `qtyApproxEqual`.
- Spec instruction 6 speaks of "the portfolio client path of `syncAccountPositions`": the function
  calls no portfolio client; it writes `account.positions.synced` and `account.balance.synced`, which
  portfolio folds. Nothing new was added.
- Verification greps: `registeredAt` 8 lines (comment, field, three build sites, the predicate's
  signature and body, the call site); `qtyApproxEqual(` 3 lines (definition, the diverging test, and
  the accept line, which holds two calls); `WithoutCancel` includes the new sync line.
- TDD: red-green required — captured with Step 20 (below).
- Files modified: `services/xstockstrat-trading/internal/service/trading.go`
- Deviations: none in this step (Step 20 has two).

### Step 20 — test: history filter, registration sync, tolerance [done]
- `service/trading_reconciliation_test.go`: `historySvc` (acct-1 with an explicit registration time
  and a halt-storing account repo) and AC-149 (five finished statuses), AC-150 (five unfinished
  statuses; then canceled at the broker, resumed, three clean runs), AC-151 (equal and later time),
  AC-152 (through the Alpaca adapter: `""`, `"not-a-date"`, and a dated control row), AC-153 (IBKR),
  AC-156, AC-158 (8-decimal projection: no halt and no order lookup; projection 0: halt), and the
  predicate test for a missing time.
- `service/trading_register_sync_test.go` (new): `syncWire` (a recording fake transport that answers
  by path and honours the request context), AC-154, AC-155, the three "no sync" cases and the pool
  test. These run in `testing/synctest` bubbles (first use in the repo; standard library since Go
  1.25): `synctest.Wait()` returns when the detached sync has finished or is blocked in the fake
  transport, so "synced once", "still waiting after the registration returned" and "no sync at all"
  are asserted without sleeps. AC-155 also ends the request context right after the RPC returns.
- TDD red (new tests; `service/trading.go` as before the unit plus only the new struct field, so the
  tests compile): `internal/service` FAIL — AC-149 (`filled`, `canceled`, `expired`, `rejected`),
  AC-150 (all five rows, at the runs after the resume), AC-152 (the dated row), AC-154, AC-155,
  AC-156, AC-158 (the 8-decimal row), and the three adapted registration tests (they wait for a sync
  that does not exist yet). AC-151, AC-153, AC-149 `replaced`, AC-152's two halting rows, AC-158's
  zero row and the "no sync" cases pass before and after: they pin behaviour the design keeps.
- TDD green: `go test ./... -race -count=1` — 8 packages ok, total 87.1%; `golangci-lint` 0 issues;
  `gofmt -l` empty; `go vet` and `go vet -tags dbtest ./internal/repository/...` clean;
  the unit's tests pass 6 runs in a row with the race detector.
- Guard by guard: 20 one-guard mutations over the unit's change (each half of the "both times set"
  rule, the equal-time boundary, `canceled`, the finished-status test, the call site's time, the
  IBKR and invalid-credentials guards of the sync, a synchronous sync, a sync tied to the request
  context, no sync, two syncs, a sync after a credential update, each of the two tolerance
  comparisons, and `registeredAt` at each of the three build sites). Each turns a named test red.
  One had no working test at first: the IBKR "no sync" case used a blob whose secret does not
  decode, so the credential check read invalid and the invalid-credentials guard hid the IBKR guard;
  the case now uses the vector credentials (status unknown under an outage) and every case asserts
  its credential status.
- C-13: creation and registration times are scenario literals at the call sites (`scenarioTime`
  only parses them); nothing is shared across files beyond the helpers named above.
- Candidate for `docs/roadmap/ledger/insights.md` at feature end: a detached call added to an RPC
  outlives every test that swaps a process-wide value (`http.DefaultTransport`); `testing/synctest`
  gives such tests a deterministic "the background work is done".
- Files modified (all under `services/xstockstrat-trading/internal/service/`):
  `trading_register_sync_test.go` (new), `trading_reconciliation_test.go`; outside the list:
  `trading_account_mode_test.go`
- Deviations: one test file outside the step's list; three tests beyond the step's list
  (Deviation Log).

### Step 21 — service: trading handler returns `Unavailable` and resume codes to the client [done]
- Unit 9, commit "step 21", branch `feature-steps/live-paper-any-environment-step-21`.
- `handler/trading.go`: `toGRPCError` and `connectCodeFromErr` each gain the `Unavailable` case;
  `ResumeAccount` wraps the service error with `connectCodeFromErr` like the other Connect methods
  (it used `toGRPCError`, which only unwraps a Connect error, so every resume refusal read `Internal`).
- Effect for clients: `Unavailable` from the service now reaches them from every RPC of this handler
  — a cancel or edit the broker did not confirm, a rate-limited cancel or edit, `ConfirmOrder`'s
  "positions not published; re-confirm to retry", the trading-state check. The agent already expects
  it (`services/xstockstrat-agent/app/tools.py`); neither the agent nor the UI retries on it
  automatically (checked by grep for retry policies: none). Resume refusals reach the client as
  `PermissionDenied`, `NotFound` or `FailedPrecondition`.
- `handler/trading_test.go` (new, first test of the package): both mapper tables (five codes, and the
  `Internal` default for another code and for a plain error), the two mappers in sequence for the
  cancel message, and a resume refusal through the real handler and gRPC adapter.
- Verification: `grep -c "Unavailable" handler/trading.go` = 4; V-TRADING all 9 packages ok (the
  handler package now has tests), total 87.1%; `golangci-lint` 0 issues; `gofmt -l` empty; `go vet` clean.
- TDD red (test file only, mapping unchanged): `internal/handler` FAIL — `TestConnectCodeFromErr`
  ("Unavailable maps to internal"), `TestToGRPCError`, `TestServiceStatus_KeepsCodeAndMessageThroughBothMappers`
  ("came out as Internal"), `TestResumeAccount_RefusalKeepsItsCode` ("came out as Internal ...
  PermissionDenied desc = admin scope required").
- TDD green: the four tests pass. Guard by guard: 3 one-line mutations (each new case removed, the
  resume mapping put back), each turns a named test red.
- Files modified: `services/xstockstrat-trading/internal/handler/trading.go`,
  `services/xstockstrat-trading/internal/handler/trading_test.go` (new)
- Deviations: the pass-through test's shape (Deviation Log).

### Step 22 — service: bracket watchdog after a restart (stopgap) [done]
- Lands with Step 23 as unit 10, commit "steps 22+23", branch
  `feature-steps/live-paper-any-environment-step-22-23`.
- `haltAccount` returns `haltedNow`: true only for the call that set the halt. The three earlier
  callers ignore it.
- `flattenAndHalt`, branch "entry order not in memory": after the existing WARN and the
  `order_not_found` outcome it calls `haltForLostEntryOrder`. That function halts the account
  (source `HALT_SOURCE_BRACKET_PROTECTION`, owner from the pool entry), writes the bracket row to
  FAILED with its own leg ids and the reason as `fail_reason`, and — only when the write succeeded
  and this call did not set the halt — sends one CRITICAL alert of category `bracket`,
  "Bracket protection expired: <label>". No order, no broker call, no portfolio call.
- One text (`lostEntryOrderReason`) is the halt reason, the fail reason and the bracket alert body
  after the label. The halt reason stored on the account is therefore that whole sentence.
- A failed row write is logged at ERROR and returns; the row stays inside the expired scan and is
  handled again on the next tick (the account is already halted then, so the alert of that later
  tick is the `bracket` one). The write is bounded at 5 s like the halt write: a write that never
  answered would keep the bracket marked in flight and nothing would retry it.
- Verification greps: `haltAccount` returns `(haltedNow bool)`; "No order was sent" 1 line; no
  discarded `UpdateBracketStatus` error.
- TDD: red-green required — captured with Step 23 (below).
- Files modified: `services/xstockstrat-trading/internal/service/trading.go`
- Deviations: none.

### Step 23 — test: watchdog stopgap [done]
- `service/trading_watchdog_restart_test.go` (new): `restartedWatchdog` boots the service from stored
  account rows through `LoadBrokerPool` (a paper and a live Alpaca account with real clients over a
  wire that answers nothing, so "no call reaches the broker" is an empty request list) and leaves no
  order in memory. Tests AC-128 (paper and live), AC-129, AC-130 (the earlier halt is on the stored
  row and read at boot), AC-131, AC-132, AC-133 (boot with live trading off, then a second boot with
  it on, over the same stored rows), and the unsent-alert test. Ticks run in `testing/synctest`
  bubbles: `checkBracketProtection` then `synctest.Wait()` is "this tick finished".
- `service/trading_bracket_test.go`: `fakeBracketRepo.rejectStatusWrites` fails the next N
  `UpdateBracketStatus` calls.
- TDD red (tests only, `service/trading.go` unchanged): `internal/service` FAIL — all seven tests:
  AC-128 both rows ("halted = false ... want halted with source 1"), AC-129 ("the expired bracket
  did not halt the account"), AC-130 ("CRITICAL alerts = []"), AC-131, AC-132 ("not halted at tick
  1"), AC-133 ("live trading on: halted = false"), unsent alert ("alert attempts = 0, bracket status
  = 4").
- TDD green: `go test ./... -race -count=1` — 9 packages ok, total 87.1%; `golangci-lint` 0 issues;
  `gofmt -l` empty; `go vet` and `go vet -tags dbtest ./internal/repository/...` clean; the new
  tests and the flatten tests pass 5 runs in a row with the race detector.
- Guard by guard: 21 one-line mutations of Step 22 (the two return values of `haltAccount`, the halt's
  source and owner, the row's status, each leg id and the fail reason, the write error ignored, the
  bracket alert sent also or only when this call set the halt, its category, title, body, target and
  severity, the unsent-alert log removed or lowered to a warning, the order id in the reason, the
  stopgap not reached, the flatten sent as well). Each turns a named test red. The last one first
  stopped on a missing test double instead of an assertion; the harness now carries the order
  plumbing, so the mistaken order reaches the wire and "no call reaches the broker" reports it.
- The in-memory flatten tests (`@AC-28 @feature-347`, `@AC-2`, `@AC-57 @feature-294`) are unchanged
  and green.
- C-13: account names, order ids and the earlier halt's reason are literals at the call sites; the
  alert body is asserted by fragments.
- Files modified (all under `services/xstockstrat-trading/internal/service/`):
  `trading_watchdog_restart_test.go` (new), `trading_bracket_test.go`
- Deviations: `trading_flatten_rejection_test.go` not changed; one test beyond the list (Deviation Log).

### Step 25 — service: config removes the reconciliation poller's write grant [done]
- Unit 12, commit "steps 25+26", branch `feature-steps/live-paper-any-environment-step-25-26`.
- `services/xstockstrat-config/src/grpc/authz.ts`: `INTERNAL_CALLER_ALLOWLIST` is now empty (the one
  grant, `trading-reconciliation-poller` → `platform.trading_state` `REDUCE_ONLY`/`HALTED`, and its
  comments are gone). `InternalCallerGrant`, `HEADER_INTERNAL_CALLER`, `hasInternalCallerAuthority`
  and the `SetConfig` gate in `configServiceImpl.ts` are unchanged, so every internal-caller write is
  denied (`PERMISSION_DENIED`, "admin scope required", ERROR log with `internalCaller`). An admin
  still writes `trading_state`.
- Verification: `grep -n "trading-reconciliation-poller" src/grpc/authz.ts` — no hit;
  `hasInternalCallerAuthority` still defined in `authz.ts` and called in `configServiceImpl.ts`;
  V-CONFIG `pnpm run test:coverage` exit 0 (487 tests pass, all files 94.17% lines), `pnpm run lint`
  exit 0 (0 errors; the warnings are the existing `no-explicit-any` ones, none on the changed lines).
  Lint does not flag the optional members of `InternalCallerGrant` (instruction 4: nothing to report).
- Files modified: `services/xstockstrat-config/src/grpc/authz.ts`
- Deviations: none

### Step 26 — test: config denies every internal-caller write [done]
- `internalCallerAuthz.test.ts`: the four "authorizes" cases (REDUCE_ONLY, HALTED, the `@AC-25` bare
  key, the comma-separated SAN list) now assert a denial with the same inputs; the eight fail-closed
  cases are unchanged.
- `internalCallerSetConfig.test.ts`: the poller header with no admin scope is `PERMISSION_DENIED` for
  REDUCE_ONLY (`@AC-2 390 @AC-51`) and for HALTED, with no query at all; the `@AC-1 (319)` case now
  shows the denial from the notify leaf and from the trading leaf; new case: an admin write of
  `trading_state` succeeds, attributed to the admin, `caller_identity` unset.
- `setConfigSpelling.test.ts`: the two cases that wrote through the grant (`@AC-3` relative key,
  `@AC-25` canonical key) now assert `PERMISSION_DENIED` and an unchanged stored value.
- TDD red (tests only, allowlist unchanged): 487 tests, 9 fail — exactly the nine rewritten cases
  (four in `hasInternalCallerAuthority`, three in the SetConfig suite, two in the spelling suite).
- TDD green: 487 pass, 0 fail. Guard by guard: 4 mutations of the allowlist (the grant back for
  HALTED only, for REDUCE_ONLY only, a grant for another caller id, a grant for the unlisted id the
  SetConfig suite uses) — each turns named tests red.
- C-13: no shared constant for the caller id exists under `src/__tests__/`; the literals stay as they
  were (existing duplication, none added beyond the lines already carrying it).
- `prettier --check` reports the three test files, as it does for their versions on the feature
  branch before this unit; CI does not run the format check. Not reformatted (outside the unit).
- Files modified (all under `services/xstockstrat-config/src/__tests__/`):
  `internalCallerAuthz.test.ts`, `internalCallerSetConfig.test.ts`, `setConfigSpelling.test.ts`
- Deviations: `setConfigAuthz.test.ts` not changed; one case added (Deviation Log).

### Step 27 — service: portfolio reads never span both modes; alert texts; position mode [done]
- Unit 13, commit "steps 27+28", branch `feature-steps/live-paper-any-environment-step-27-28`.
- `GetPortfolio`: reads positions, the balance listing and the offline-account listing first (a failed
  listing is now an error), keeps only the caller's own rows for the account and the mode asked for,
  and builds the set of stored modes from the rows kept. No mode named and more than one mode in the
  set → `ErrTradingModeRequired` ("trading_mode is required"). A mode that is not the stored mode of
  the caller's own account row → `ErrModeContradictsAccount`. An account the caller has no row for
  still returns an empty success. `Portfolio.trading_mode` is the one mode of the set, else UNSPECIFIED.
- `GetPnL` honours `account_id` for positions and for fills; fills join the mode set through
  `normalisedMode` (an unstamped fill is paper), so paper and live realized P&L are never one figure.
- A row stored with an empty mode is its own mode (UNSPECIFIED): it never joins a paper or live figure.
- `ListPortfolios` sets `trading_mode` per account (balance row, offline row, positions); it stays
  non-fatal on a failed offline listing.
- Repository: `Position.TradingMode`, `AccountBalance.TradingMode`, `PortfolioSnapshot.trading_mode`,
  the offline listing's mode and `AccountDrawdown.TradingMode` are returned.
- `enrichRisk` passes a nil stop store (D-22); `stopKey` is unchanged.
- Alert texts (D-24): `drawdown limit breach: account <id> (<mode>) at …` and
  `concentration limit breach: <symbol> at …% of <mode> holdings (accounts: <ids>)`; concentration
  keeps one denominator per stored mode.
- Handler: both sentinels map to `InvalidArgument` on `GetPortfolio` and `GetPnL` (Connect and gRPC).
- Verification: the three spec greps hit (`portfolio_service.go:883`, 17 `TradingMode` lines in the
  repo, both alert format strings); V-PORTFOLIO `go test ./... -race -count=1` exit 0, total 78.8%;
  `golangci-lint run` 0 issues; `go vet -tags dbtest ./...` exit 0. The real-database tests
  (`portfolio-db-test`) run only in CI.
- Behaviour change for callers: `GetPortfolio`/`GetPnL` with no mode and no account now fail with
  `InvalidArgument` once a user has rows of both modes. The UI, agent and analysis callers are moved
  to an explicit mode in Steps 30–37.
- Files modified (under `services/xstockstrat-portfolio/internal/`): `service/portfolio_service.go`,
  `repository/portfolio_repo.go`, `handler/portfolio_handler.go`
- Deviations: offline listing keeps its name with a new return type; `AccountDrawdown.TradingMode`;
  one more listing query on account-scoped `GetPortfolio` (Deviation Log).

### Step 28 — test: portfolio mode isolation and alert texts [done]
- `service/portfolio_mode_scope_test.go` (new, 16 tests): AC-7/AC-42, AC-59, AC-60, AC-104, AC-105
  (`GetPortfolio` and `GetPnL`), AC-106, AC-114, AC-22, AC-98, AC-99 with the exact alert texts, the
  D-22 `enrichRisk` regression, and four tests beyond the list (Deviation Log).
- Updated pins and mocks: alert strings in `portfolio_position_drain_test.go` and
  `portfolio_quote_deadline_test.go`; balance and offline-listing column lists in
  `offline_account_pnl_test.go`, `portfolio_quote_deadline_test.go`, `portfolio_telemetry_test.go`;
  the extra offline-listing expectation for account-scoped `GetPortfolio` reads.
- `repository/portfolio_repo_test.go`: `TestStoredTradingModeIsReturned` (five reads) and the snapshot
  mode; `handler/portfolio_handler_test.go`: `TestClassifyModeScopeErrors`.
- TDD red (old logic plus declarations only, `u13-skel.py`): `-run "TestModeScope|TestCheckRiskLimits"`
  — 21 tests fail (the 14 mode-scope tests then written and the 7 re-pinned alert tests), 0 pass;
  e.g. "GetPnL: err = <nil>, want one wrapping ErrTradingModeRequired", "day_pnl = 0, want 10",
  "alerts = [concentration limit breach: AAPL at 99.6%]", "StopPrice = 90, want 0". Handler and
  repository packages fail on `TestClassifyModeScopeErrors`, `TestStoredTradingModeIsReturned`,
  `TestGetSnapshot_UsesMockableDB`. In the whole-suite red run the service package stops early on a
  panic in `TestAC29_OfflineReadParity` (its mocks now carry the mode column), so the targeted run
  is the evidence.
- TDD green: all six packages `ok` with `-race`; the 18 new top-level tests pass (16 mode-scope tests,
  `TestClassifyModeScopeErrors`, `TestStoredTradingModeIsReturned`).
- Mutations: 31 of 31 caught by an assertion, none by a panic or a build error (`u13-mut.py`). One
  survivor on the first pass (the single-account `ListPortfolios` mode masked by a position) was
  fixed by making that test's account flat.
- C-13: shared row shapes are in `internal/testdata/balances.go`; the mode strings reuse the existing
  `paper`/`live` test constants.
- Files modified (under `services/xstockstrat-portfolio/internal/`):
  `service/portfolio_mode_scope_test.go`, `service/portfolio_position_drain_test.go`,
  `service/portfolio_quote_deadline_test.go`, `service/offline_account_pnl_test.go`,
  `service/portfolio_telemetry_test.go`, `repository/portfolio_repo_test.go`,
  `handler/portfolio_handler_test.go`, `testdata/balances.go`
- Deviations: `testdata/balances.go` beyond the file list; tests beyond the list (Deviation Log).

### Step 18 — docs: defect reports 5, 6 and 7 [done]
- Filed three reports under `docs/reports/`, each with an `open` sidecar: a repeated order edit is
  answered from the stored result and never reaches the broker (report 5); a replacement Alpaca
  rejects after the original filled loses the fill and halts the account (report 6); a MARKET or
  LIMIT order with a stray stop price opens a bracket when it fills (report 7, latent on IBKR).
  Each names follow-up feature 392 for the fix.
- P-04: the three texts were sent to the owner as drafts; the owner's instruction on 2026-12-24
  was "Open the defects in the repo". Since the owner saw them only the cited line numbers changed
  (11 of 14 citations moved by 2 to 56 lines after Steps 19–23 landed); every quoted line and the
  rest of each text are unchanged.
- Each cited `path:line` was re-read on the feature branch at filing time; all 14 quote the line as
  it is now.
- TDD: N/A (documents).
- Verification: `ls` lists the six files; `head -1` of the rejected-replacement sidecar is `open`;
  `grep -c "^## "` of the stray-stop-price report is 6.
- Files modified (all new, under `docs/reports/`):
  `2026-12-24-trading-repeated-edit-answered-from-stored-result-defect.{md,status}`,
  `2026-12-24-trading-rejected-replacement-loses-original-fill-defect.{md,status}`,
  `2026-12-24-trading-stray-stop-price-opens-bracket-defect.{md,status}`
- Deviations: none

### Step 24 — docs: defect reports 1, 2 and 3 [done]
- Filed three reports under `docs/reports/`, each with an `open` sidecar: the restart flatten of the
  bracket watchdog is replaced by a halt-only stopgap, and the long-term flatten is still to build
  (report 1, with the stopgap's known limits); an IBKR crash between a stored fill and its bracket
  row leaves the position unprotected (report 2, latent); cancelling a filled IBKR order records it
  as canceled and can cancel its protective legs (report 3).
- No eighth report: the owner kept Step 21 (OD-2 option 1), so the handler status mapping is fixed
  in this feature.
- P-04: the three texts were sent to the owner as drafts; the owner's instruction on 2026-12-24
  was "Open the defects in the repo". The texts are filed as sent.
- Each cited `path:line` was re-read on the feature branch at filing time; all 16 quote the line as
  it is now.
- TDD: N/A (documents).
- Verification: `ls` lists the six files; `head -1` of the watchdog sidecar is `open`.
- Files modified (all new, under `docs/reports/`):
  `2026-12-24-trading-watchdog-restart-flatten-defect.{md,status}`,
  `2026-12-24-trading-ibkr-fill-to-bracket-crash-window-defect.{md,status}`,
  `2026-12-24-trading-cancel-of-filled-ibkr-order-defect.{md,status}`
- Deviations: none

### Step 29 — docs: defect report 4 (portfolio stop lookup) [done]
- Filed `docs/reports/2026-12-24-portfolio-stop-lookup-never-matches-defect.md` with an `open`
  sidecar: the stop lookup in portfolio risk enrichment never matched because positions carried no
  mode; Step 27 sets the mode and keeps the lookup off (stop store passed as nil), so the stop-based
  risk fields stay empty until the key also carries the account.
- P-04: the text was sent to the owner as a draft; the owner's instruction on 2026-12-24 was
  "Open the defects in the repo". Filed as sent.
- The five cited lines were re-read on the feature branch (after Step 27) at filing time.
- TDD: N/A (documents).
- Verification: `ls` lists both files; `head -1` of the sidecar is `open`.
- The review item "defect report file names take the filing date" is closed: all seven reports
  carry 2026-12-24, the local date of filing.
- Files modified (new): `docs/reports/2026-12-24-portfolio-stop-lookup-never-matches-defect.md`,
  `docs/reports/2026-12-24-portfolio-stop-lookup-never-matches-defect.status`
- Deviations: none

### Step 30 — service: analysis attribution and P&L patterns require a mode [done]
- Unit 15, commit "steps 30+31", branch `feature-steps/live-paper-any-environment-step-30-31`.
- `GetAttribution` and `QueryPnLPatterns` call `_required_trading_mode` as the first statement of
  the body (after `@owner_scoped`, before the no-database empty answer): anything but PAPER or LIVE
  aborts `INVALID_ARGUMENT` "trading_mode must be TRADING_MODE_PAPER or TRADING_MODE_LIVE".
- The mode goes to the repositories as its enum name, the form `pnl_pattern_consumer` stores.
  `list_closed_for_attribution` adds `trading_mode=$2::text` to its WHERE;
  `PnLPatternSamplesRepository.query` adds `trading_mode = $n::text` inside the `pnl_positions`
  subquery. `trading_mode` is a required keyword on both. No ordering, time or sampling change.
- A position stored with an empty mode is returned for neither mode.
- Behaviour change for callers: both RPCs fail with `INVALID_ARGUMENT` when no mode is sent. The
  UI pages and the agent tools that call them send a mode from Steps 32–37 on.
- Verification: both greps hit; V-ANALYSIS `pytest --cov=app --cov-fail-under=40` exit 0 (2535
  passed, 410 skipped, total 83.54%); `ruff check .` and `ruff format --check .` clean (ruff 0.17.8
  through `uvx`; the service's dev extra does not install ruff).
- Files modified (under `services/xstockstrat-analysis/app/`): `handlers/servicer.py`,
  `repositories/pnl_positions.py`, `repositories/pnl_pattern_samples.py`
- Deviations: none

### Step 31 — test: analysis mode filter [done]
- Every request in the three files carries a mode; both fakes record the mode of each call and
  return only rows of that mode.
- New cases: AC-58 on both RPCs (UNSPECIFIED and the unknown value 99 are `INVALID_ARGUMENT`, the
  message names `trading_mode`, the repository is never called, and the refusal comes before the
  no-database empty answer); AC-56 (100.00 live, 250.00 paper, never one figure; the fake saw the
  two enum names in order); AC-97 (`rsi_14` positive 100.00 for LIVE, negative -300.00 for PAPER,
  one sample each); the typed mode parameter in both repository queries.
- `test_pnl_mode_filter_real_pg.py` (8 cases, CI only): both repository reads for each mode, with
  and without the optional filters, over a live, a paper and a no-mode position.
- TDD red (new tests, old service code): 24 failed, 33 passed, 13 skipped. The four AC-58 cases
  fail on `DID NOT RAISE` or on the wrong abort; the two repository SQL tests on `got an unexpected
  keyword argument 'trading_mode'`; the others because the handlers do not pass the mode
  (`missing 1 required keyword-only argument: 'trading_mode'`).
- TDD green: 57 passed, 13 skipped in the four files; whole suite 2535 passed.
- Mutations: 14 of 14 caught (`u15-mut.py`).
- Files modified (under `services/xstockstrat-analysis/tests/`): `test_get_attribution.py`,
  `test_query_pnl_patterns.py`, `test_owner_header_guard.py`, `test_pnl_mode_filter_real_pg.py`
  (new), `conftest.py`
- Deviations: `conftest.py` beyond the file list; one test beyond the list; the real-database
  test's red was not run (Deviation Log).

### Step 32 — service: agent tools take a mode; the offline tool refuses broker accounts [done]
- Unit 16, commit "steps 32+33", branch `feature-steps/live-paper-any-environment-step-32-33`.
- `manage_account` and `manage_offline_account` gain `mode: str = ""`, last in each signature.
  `register` and `create_account` require `paper` or `live` (trimmed, any case); the check runs
  after the existing broker-type, missing-field and display-name errors, so their text stands.
  The error is "<operation> requires mode: 'paper' or 'live'". Other operations ignore `mode`.
- Client: `register_broker_account` and `register_offline_account` take the mode last and set
  `trading_mode` on the request; the deprecated `is_paper` is never set. An unknown mode is a
  `ClientArgumentError` before any RPC.
- `record_order` first reads the caller's account list (`list_broker_accounts`, which forwards the
  caller headers) and refuses unless the id is one of the caller's OFFLINE accounts. A broker
  account, an id not in the list and a failed lookup are tool errors that end "no order was
  recorded"; `PlaceOrder` is not called. The lookup runs after the argument and nonce checks.
- A server `PERMISSION_DENIED` already reaches the caller with its text (`_PASS_THROUGH_CODES`);
  nothing added.
- Docstrings of the three tools and `docs/runbooks/mcp-tools.md` (three tool sections and the
  `get_config` note) updated together; `scopes.py` docstring corrected. Tool names and count (45)
  unchanged; no dependency change.
- Verification: the four greps hit (2 `mode: str = ""`); V-AGENT `pytest --cov=app
  --cov-fail-under=40` exit 0 (90% total, 1074 passed); `ruff check .` and `ruff format --check .` clean
  (through `uvx`); `tests/test_tools_endpoint.py` 12 passed.
- Behaviour change for agent callers: `register` and `create_account` without `mode` are refused;
  `record_order` on a broker account is refused (it used to place a broker order).
- Files modified: `services/xstockstrat-agent/app/tools.py`, `app/client.py`, `app/scopes.py`,
  `docs/runbooks/mcp-tools.md`
- Deviations: none

### Step 33 — test: agent tools [done]
- `test_account_tools.py`: AC-13 (the mode reaches the client), AC-23 (no or unknown mode → tool
  error, no call; the older errors win), AC-33, other operations ignore the mode; the two
  `record_order` nonce tests now run with the account lookup patched.
- `test_broker_account_client.py`: AC-13 (request carries `TRADING_MODE_PAPER`/`LIVE`, `is_paper`
  never set), unknown mode before any RPC, AC-118 (scope header `1` sent; the tool error is
  "PERMISSION_DENIED: trading scope required for a live account"), AC-88.
- `test_offline_client.py`: AC-33 at the request, AC-110 (broker account refused with no
  `PlaceOrder`; the offline account's order sent once), AC-141 (lookup fails, id absent, empty list).
- `test_tool_errors.py`: the `create_account` probe carries a mode.
- TDD red (new tests, old code; five files): 26 failed, 97 passed — `unexpected keyword argument
  'mode'`, `takes 4 positional arguments but 5 were given`, and `DID NOT RAISE` for AC-110, AC-141
  and the missing-mode cases.
- TDD green: 123 passed in the five files. Mutations: 18 of 18 caught (`u16-mut.py`).
- C-13: no account dictionary is shared between test files; the literals stay inline.
- Files modified (under `services/xstockstrat-agent/tests/`): `test_account_tools.py`,
  `test_offline_client.py`, `test_broker_account_client.py`, `test_tool_errors.py`
- Deviations: `test_position_tools.py` not changed; scenario placement; three guard tests were not
  red (Deviation Log).
- Step 31 follow-up: CI run 51715075319 (PR #1716) ran 2945 analysis tests with none skipped, so
  the eight `real_pg` cases of `test_pnl_mode_filter_real_pg.py` ran and passed there.

### Step 34 — service: UI `/trader` per-account mode [done]
- Unit 17, commit "steps 34+35", branch `feature-steps/live-paper-any-environment-step-34-35`.
- `AccountContext`: accounts list on a react-query key `['broker-accounts']` refetched every 30 s
  (`ACCOUNTS_REFETCH_MS`, shared with `useAccountPortfolios`); the first loaded list auto-selects
  once and a poll never replaces the selection. Exposes `selectedAccount`, `selectedMode`,
  `accountsStatus`, `liveTradingEnabled` (`null` while unknown), `canTrade`, `liveBlockedReason`.
  `environmentMode` stays until Step 36, read only by `PerformanceDashboard`.
- `lib/tradingMode.ts`: `AccountMode`, `accountMode`, `modeFromPb`, `liveBlockedReason` and the two
  reason texts. `lib/portfolioTotals.ts`: `groupPortfoliosByMode` (Paper, Live, "Mode unknown").
  `lib/auth.ts` exports `TRADING_SCOPE` and `hasTradingScope`; `/api/auth/me` returns `canTrade`.
- Mode badge (`data-testid="trading-mode-badge"`) on the selector options, account rows, the
  ticket, the orders table and the edit sheet; the deployment badge left `AppShell`. "Broker
  unreachable" badge on rows and selector options; no Resume for it; the Exposure page hides the
  healthy "last reconciled" line for such an account.
- Registration form: Paper/Live toggle, nothing preselected, sends `tradingMode`; Live is disabled
  with the reason while the switch is off or unknown, or the session lacks the trading scope.
- `LiveConfirmDialog` (shared): "Place live order?" on the ticket for a live broker account and
  "Change live order?" on the edit sheet for a live broker order; the frozen request is sent once.
  Paper orders and offline records send at once. Submit needs a resolved, active account.
- Live rows while the switch is off or unknown: "Edit keys", Resume, "Save changes", "Confirm
  fill" and Cancel of an offline record are disabled; Remove and Cancel of a broker order stay.
  A missing trading role disables the Live option, "Edit keys", the ticket and "Save changes".
- Cross-account views total per mode group, never across groups; mode-taking hooks run only when
  a mode is known. `AccountManagementPanel.tsx` deleted (no importer).
- Verification: the three greps (no `environmentMode` outside the two allowed files; 0
  `AccountManagementPanel`; `canTrade` in the `me` route); `pnpm run lint` 0 errors, `typecheck`
  clean, `test:coverage` 1161 passed, 84.81 % statements over `src/lib/**`.
- Files modified (under `services/xstockstrat-ui/src/`): `context/AccountContext.tsx`,
  `lib/{tradingMode,portfolioTotals,auth,positionLineage}.ts`, `app/api/auth/me/route.ts`,
  `hooks/{useAccountPortfolios,useLiveStrategies,useOrders,usePortfolio,usePositionLineage}.ts`,
  `components/shared/TradingModeBadge.tsx`, `components/trader/{AccountSelector,AccountsModule,
  AppShell,EditOrderDialog,OrderBook,OrderForm,OrdersTable,PortfolioPanel,accountShared}.tsx`,
  `components/trader/{LiveConfirmDialog,BrokerUnreachableBadge}.tsx` (new),
  `components/trader/AccountManagementPanel.tsx` (deleted), `app/trader/page.tsx`,
  `app/trader/{orders,portfolio,positions}/page.tsx`, `app/trader/orders/[id]/page.tsx`,
  `app/trader/positions/[symbol]/page.tsx`
- Deviations: submit stays enabled on the registration form (AC-11 governs); which Cancel is
  disabled; three files beyond the list (Deviation Log).

### Step 35 — test: UI `/trader` unit tests and Playwright specs [done]
- Fixtures (C-12, in `INVENTORY.md`): live Alpaca, live offline, halted live, unreachable and
  inactive accounts, `UNLISTED_ACCOUNT_ID`, the two `GetTradingEnvironment` bodies; every portfolio
  tagged PAPER plus live, large paper, unknown-mode and two offline-realized portfolios; three live
  working orders. `addTraderCookie` / `addViewerCookie` in `e2e/helpers/auth.ts`.
- `e2e/helpers/tradingMock.ts`: `stubLiveSwitch` (on / off / failing), `stubAccounts` (may change
  between polls), `captureRpc` (records request bodies, can answer by request or by count).
- `account-mode.spec.ts` (14 tests): AC-11, 12, 22, 35, 61, 62, 63, 85, 87, 93, 94, 111, 119.
  `live-order-confirm.spec.ts` (15 tests): AC-29, 89, 90, 91, 92, 123–127, 137, 139.
  `positions-reconciliation.spec.ts`: AC-86. Poll cases use `page.clock.fastForward(35_000)`.
- Unit: `tradingMode.test.ts` (11) and `portfolioTotals.test.ts` (+4): AC-12, 22, 35, 62, 63, 93,
  94, 111, 119, 123.
- Older specs: `order-form.spec.ts` (ticket badge; feature-270 `@AC-3`/`@AC-12` now on an
  unreadable accounts list), `account-selector.spec.ts` (two registrations choose Paper),
  `portfolio.spec.ts`, `offline-pnl.spec.ts`, `alert-bell.spec.ts`, `shell.aria.yml`.
- TDD red (new tests, old source): unit 12 failed, 6 passed; browser 33 failed, 51 passed of the
  84 selected (every new scenario except `@AC-91` paper, both `@AC-125` and the rewritten
  feature-270 cases).
- TDD green: unit 1161 passed; full browser suite 797 passed (build container).
- Mutations: 13 of 13 caught by the unit tests (`u17-mut.py`); 10 of 10 caught by the browser
  specs in two builds (`u17-e2emut.py`), each on an assertion. Not mutation-tested: the
  double-send guards (`confirmSent`), because the dialog closes on the first click.
- Files modified (under `services/xstockstrat-ui/`): `src/lib/{tradingMode,portfolioTotals}.test.ts`,
  `e2e/helpers/{auth,tradingMock}.ts`, `e2e/fixtures/{accounts,portfolios,orders}.ts`,
  `e2e/fixtures/INVENTORY.md`, `e2e/trader/{account-mode,live-order-confirm}.spec.ts` (new),
  `e2e/trader/{order-form,account-selector,portfolio,positions-reconciliation,offline-pnl}.spec.ts`,
  `e2e/alert-bell.spec.ts`, `e2e/theme/theme-bundle.spec.ts-snapshots/shell.aria.yml`
- Deviations: `mock-backend.ts` and three listed specs not changed; three files beyond the list;
  nine guard tests were not red (Deviation Log).

### Step 36 — service: UI `/insights` — one Paper/Live control; `environmentMode` removed [done]
- Unit 18, commit "steps 36+37", branch `feature-steps/live-paper-any-environment-step-36-37`.
- `components/insights/TradingModeToggle.tsx` (new): the Paper/Live control (`radiogroup` "Trading
  mode"), `useInsightsMode` (Live when any active account is live, else Paper; `null` until an
  accounts list has loaded or the user chooses; taken once, never re-applied) and
  `TradingModePrompt` ("Choose Paper or Live", or a skeleton while the list loads).
- Performance dashboard: mode from the control; closed positions filtered on the payload's
  `trading_mode` in `closedTradesFromEvents(events, mode)` (an event with no mode belongs to
  neither); every ledger page read through the page token (500 per page, stops with an error
  after 100 pages); no read while no mode is selected. The "Paper Trading" text is replaced by
  the shared mode badge.
- Attribution and P&L patterns: `AccountProvider` mounted on both pages; both hooks take the
  mode, send `tradingMode`, key the cache on it and are disabled while it is `null`.
- Insights home: "All Accounts" is one card per mode group (`groupPortfoliosByMode`), never a
  cross-mode total.
- `AccountContext`: `environmentMode`, its type and the `GetTradingEnvironment` mapping are
  removed; `liveTradingEnabled` stays.
- Verification: `grep -rni environmentMode src` → 0; `TradingModeToggle` defined once and used by
  the three pages; `tradingMode` in both hooks; `pnpm run lint` 0 errors, `typecheck` clean,
  `test:coverage` 1162 passed, 84.85 % over `src/lib/**`.
- Files modified (under `services/xstockstrat-ui/src/`): `context/AccountContext.tsx`,
  `components/insights/{PerformanceDashboard,AccountPortfolioSelector}.tsx`,
  `components/insights/TradingModeToggle.tsx` (new), `lib/performanceMetrics.ts`,
  `hooks/{useSignalAttribution,usePnLPatterns}.ts`,
  `app/insights/{attribution,pnl-patterns}/page.tsx`
- Deviations: the label is the mode badge; the default is taken once; a 100-page cap; the home
  shows one card per mode and none without portfolios; `app/insights/page.tsx` unchanged
  (Deviation Log).

### Step 37 — test: UI `/insights` unit tests and Playwright specs [done]
- Fixtures (C-12, in `INVENTORY.md`): every closed-position payload carries a mode
  (`closedPositionPayload`), one live close of 100.00, 501 paper closes summing 250.00 served as
  two ledger pages (`closedPositionPagesWire`); `NEWSLETTER_A_ATTRIBUTION` and
  `PNL_PATTERNS_RSI_14` keyed by mode; `BROKER_ACCOUNT_LIVE_INACTIVE`. The mock backend answers
  attribution and P&L patterns by the request's mode and rejects a request without one.
- `e2e/helpers/tradingMock.ts`: `stubAccountsOutage` (failed / never answered), `watchRpc`.
- Specs: `performance.spec.ts` — `@AC-47` (two cases), `@AC-96` (Live 100.00 / 1 close, Paper
  250.00 / 501 closes over both pages, never 350.00), `@AC-95` (two cases);
  `attribution.spec.ts` — `@AC-56` (table, request and copied CSV), `@AC-95` (two cases);
  `pnl-patterns.spec.ts` — `@AC-97`, `@AC-95` (two cases); `account-portfolio.spec.ts` — `@AC-46`.
  Unit: `performanceMetrics.test.ts` `@AC-96`.
- TDD red (new tests, old source): unit 1 failed, 19 passed; browser 15 failed, 11 passed of the
  26 selected — all 12 new cases, plus three older ones that fail because the mock backend now
  refuses a request without a mode.
- TDD green: unit 1162 passed; the 26 selected browser tests pass; full browser suite 806
  passed (build container), one of them on its retry (see the side finding).
- Mutations: 3 of 3 caught by the unit test; 10 of 10 caught by the browser specs, each on an
  assertion (`u18-mut.py`; three of them had to be rerun on their own because the "preselect
  before the list loads" mutant hid them in the first build).
- Side finding, not from this unit: `e2e/trader/position-detail.spec.ts:1459` ("AC-10 — the R:R
  block is presentation only") fails about 1 run in 10 on `getByText('Trade CAPR')` matching two
  headings. Repeated 20 times without retries it fails 2 times on this unit's tree and 2 times
  on the feature branch without this unit. On the tree from before unit 17 (`cefac029`) it fails 5 of 40, so it predates both units. Not fixed here (outside this unit).
- Files modified (under `services/xstockstrat-ui/`): `src/lib/performanceMetrics.test.ts`,
  `e2e/fixtures/{ledgerEvents,attribution,pnlPatterns,accounts}.ts`, `e2e/fixtures/INVENTORY.md`,
  `e2e/mock-backend.ts`, `e2e/helpers/tradingMock.ts`,
  `e2e/insights/{performance,attribution,pnl-patterns,account-portfolio}.spec.ts`
- Deviations: `e2e/fixtures/accounts.ts` and `e2e/helpers/tradingMock.ts` beyond the list; the
  two-page and exact-value cases are served per test with `page.route` (Deviation Log).

### Step 38 — service: release builder writes the switch; deploy guard helper [done]
- Unit 19, commit "steps 38+39+40", branch `feature-steps/live-paper-any-environment-step-38-40`.
- `scripts/homelab-release-env.py`: reads `LIVE_TRADING_ENABLED` from the job (unset or empty →
  `false`; exactly `true` / `false` → that value; anything else → exit 1 with
  "LIVE_TRADING_ENABLED must be true, false or unset", before anything is written). Writes it once
  as a pipeline-owned key after `APPLICATION_ENV`; the owned-key filter strips an `APP_ENV` copy
  in every spelling. `TRADING_MODE` is no longer written and is still stripped.
- `scripts/check-live-trading-gate.py <commit>` (new, executable): `git show` of the trading
  `config.go` at that commit; exit 1 unless a line outside a `//` comment reads the variable
  (`Getenv` / `LookupEnv` / the `getEnv` helper). A missing file, an unknown commit and a
  non-hex argument are refusals. It never looks at the job's own `LIVE_TRADING_ENABLED`.
- Verification: both files present; `TRADING_MODE` only in the owned-key filter; the guard on the
  container's `HEAD` → `exit=0`.
- Files modified: `scripts/homelab-release-env.py`, `scripts/check-live-trading-gate.py` (new)
- Deviations: none

### Step 39 — test: release builder, deploy guard, render and workflow order [done]
- `test_homelab_release_env.py`: `@AC-66` (unset, empty), `@AC-67` (`true`, `false`), `@AC-68`
  (`1`, `TRUE`, `yes`, ` true`, a probe value — exact stderr, nothing written), `@AC-69` (three
  spellings), `@AC-70` (staging render with `true`: trading only; no service has `TRADING_MODE`;
  `docker-compose.yml` names neither variable) and five oracle cases (`yes`, deleted, on the UI,
  on the migrator, `TRADING_MODE` on the UI). The moved `TRADING_MODE` assertions are gone.
- `test_check_live_trading_gate.py` (new): `@AC-71` in a throwaway repository with the job
  variable unset, `false` and `true`; `@AC-72` on this repository's commit; a commit without the
  file; non-hex arguments; usage; which source lines count as a read.
- `test_deploy_homelab_workflow.py` (new, text only, no YAML dependency): `@AC-73` order inside
  the tag step and against the checkout step; `@AC-140` — `validate` has no environment, `deploy`
  needs it and passes the variable, and the new step's own script is run with `true`, `false`
  and empty.
- TDD red (new tests, old implementation, guard script absent): 35 failed, 136 passed, 1
  collection error (the guard's test file cannot load a script that does not exist).
- TDD green: the three files 189 passed; whole `scripts/` suite 738 passed, 3 `real_pg` errors
  (no PostgreSQL in the build container — Deviation Log); `ruff check` and `ruff format --check`
  clean.
- Mutations: 21 of 21 caught, each run on its own (`u19-mut.py`): 5 in the builder, 2 in the
  compose file, 3 in the oracle, 1 in `docker-compose.yml`, 4 in the guard, 6 in the workflow.
  One (the guard's missing-file message) survived the first run and got an assertion.
- Files modified: `scripts/tests/test_homelab_release_env.py`,
  `scripts/tests/test_check_live_trading_gate.py` (new),
  `scripts/tests/test_deploy_homelab_workflow.py` (new)
- Deviations: the full scripts run has 3 `real_pg` errors in the build container (Deviation Log).

### Step 40 — config: compose files, render assertions, deploy workflow, CI path filters [done]
- `deploy/homelab/compose.yml`: `TRADING_MODE` leaves the shared anchor; `LIVE_TRADING_ENABLED`
  is required on `xstockstrat-trading` only. `docker-compose.yml`: `TRADING_MODE` removed, the
  new variable not set (local = off). `.do/app*.yaml` untouched.
- `render-assert.jq`: `live-trading:<service>` when trading's value is not exactly `"true"` or
  `"false"` or any other service carries the variable; `legacy-trading-mode:<service>` when a
  service carries `TRADING_MODE`; the `trading-mode:` check and the wanted `mode` are gone.
- `deploy-homelab.yml`: `validate` fails when `vars.LIVE_TRADING_ENABLED` resolves there (a
  repository or organisation variable); `deploy` passes the environment-level value to the
  builder; the tag step calls the guard after the production branch rule and before `SRC_SHA`
  is written. The step name is unchanged.
- `ci.yml`: `homelab` filter gains `config.go` and `docker-compose.yml`; `scripts` filter gains
  `config.go`.
- Verification: the five greps of the step (no env entry left; 1 / 0 `LIVE_TRADING_ENABLED`; one
  tag step; `.do` files unchanged). Other readers of `TRADING_MODE` (instruction 7): only
  `scripts/integration-test.sh` (a request-payload variable, left) and service test set-up lines.
- TDD: N/A (deployment configuration; asserted by Step 39's tests).
- Nothing was set on GitHub. Before the first deploy from this tree: confirm no repository-level
  `LIVE_TRADING_ENABLED` exists (the new `validate` step refuses the deploy if one does).
- Files modified: `deploy/homelab/compose.yml`, `deploy/homelab/render-assert.jq`,
  `docker-compose.yml`, `.github/workflows/deploy-homelab.yml`, `.github/workflows/ci.yml`
- Deviations: the projection keeps a presence flag for `TRADING_MODE`; `config.go` also in the
  `scripts` filter; Step 43's filter line left to Step 43 (Deviation Log).

### Step 41 — docs: FR-9 corrections and the operator note [done]
- Unit 20, commit "steps 41+42+43", branch `feature-steps/live-paper-any-environment-step-41-43`.
- New runbook `docs/runbooks/live-paper-accounts-rollout.md` (index row in `docs/runbooks/CLAUDE.md`):
  the rule, the ten breaking changes of `@AC-17` each with its action, the first rollout with the
  paper-account gate, turning live on and off, registering a live account (also one with history),
  order edits, halts and blocks, deploys and revert, accepted limits. Every row of `@AC-109` is in it
  word for word. The two `gh api` commands that restrict the `staging` environment to `main-dev` are
  not yet run; they are run and, if needed, corrected at rollout step 2.
- Corrected to the new rule (each file listed by the step): root `CLAUDE.md` (one sentence),
  `docs/patterns/config-governance.md`, `docs/patterns/ci-overview.md`, `docs/context-constitution.md`
  (PLAT-8, PLAT-9), `docs/context-constitution-findings.md` (four rows narrowed, dated 2026-12-24),
  `docs/runbooks/reviewer-registry.md`, `docs/runbooks/feature-workflow.md`, `docs/setup/alpaca.md`,
  the four `.claude/skills` reference files, the trading service's `CLAUDE.md`,
  `docs/reconciliation.md`, constitution (TRADING-2, -8, -10) and findings (three entries resolved),
  portfolio `CLAUDE.md` and constitution, analysis `CLAUDE.md`, config `CLAUDE.md` (invariant 7) and
  constitution (CONFIG-3, -8, -9, seed exceptions).
- Facts found while checking the documents against the code: `ALPACA_BASE_URL` is still read, by
  marketdata only (asset list, `services/xstockstrat-marketdata/internal/config/config.go`), so the
  documents keep it and say what it is for; the analysis refusal text is "trading_mode must be
  TRADING_MODE_PAPER or TRADING_MODE_LIVE"; `PlaceOrder` runs the offline branch before the mode
  assertion (the offline path asserts through its own `orderMode` call), and the trading
  `CLAUDE.md` states the gate order as the code runs it.
- Verification: the runbook exists; index row found (1 hit); the ten-phrase sweep of the step prints
  nothing; `node scripts/check-config-wiring.mjs --doc-check` → exit 0.
- TDD: N/A (documents; the wording test is Step 43).
- Reported, not changed (outside the step's files): four code comments still say "paper/live
  derives from environment" (`internal/config/config.go` of trading, marketdata and portfolio;
  `services/xstockstrat-ui/e2e/config-ui/env-mode-switcher.spec.ts`); `.do/app*.yaml` still set
  `TRADING_MODE` (DigitalOcean-era, left by design); stale line hints in TRADING-3/-4/-5/-7/-9 and
  other false statements in `docs/setup/alpaca.md` (credentials shown as env vars, HTTP ports,
  webhook curls) and `docs/runbooks/feature-workflow.md` (DigitalOcean flow, port 3002).
- Files modified: the 23 files of the step's list.
- Deviations: the registered-keys log gains a feature 390 entry and its older entries stay unedited
  (Deviation Log).

### Step 42 — docs: durable business-rule suites (C-16 CHANGE and EXTEND) [done]
- 24 suites, 43 scenarios now carry ` @feature-390` (7 in `docs/sdd/business-rules/platform.feature`,
  36 in 23 service suites): the CHANGE scenarios state the new rule, the EXTEND scenarios add the
  mode. The two "Verbatim" suites (`signal-map-instrumentation.feature` of trading and config) got
  one dated header line each. PRESERVE scenarios are untouched.
- C-16 sign-off (the owner's, 2026-12-24): round-2 gate "34 existing rules change" (this file,
  "C-16 sign-off, 2026-12-24"); round-3 gate `@AC-19 @feature-279` "Accept the change"; round-7 gate
  for the documented unknown-order rule. No scenario outside the signed-off list was rewritten.
- Tag lines edited — platform: `@AC-9 @feature-196`, `@AC-19 @feature-279`, `@AC-22 @feature-279`,
  `@AC-29 @feature-279`, `@AC-14 @feature-304`, `@AC-18 @feature-332`, `@AC-4 @feature-321`.
  Trading: `@AC-1` and `@AC-2 @feature-157`, `@AC-45 @feature-294`, `@AC-1 @feature-315`,
  `@AC-9 @feature-249`, `@AC-1 @feature-304` (EXTEND). Config: `@AC-3 @feature-306`,
  `@AC-2 @feature-241`, `@AC-25 @feature-295`, `@AC-1 @feature-319`, `@AC-54 @feature-294`.
  Portfolio: `@AC-7 @feature-157`, `@AC-6 @feature-242`, `@AC-3` and `@AC-9 @feature-231`.
  UI: `@AC-3` and `@AC-12 @feature-270`, `@AC-10 @feature-095`, `@AC-1`, `@AC-9`, `@AC-10
  @feature-031` (CHANGE) and `@AC-5`, `@AC-6`, `@AC-11`, `@AC-12`, `@AC-13 @feature-031` (EXTEND),
  `@AC-2` and `@AC-8 @feature-029`, `@AC-4 @feature-042`, `@AC-30 @feature-240`.
  Agent: `@AC-1 @feature-164`. Analysis: `@AC-1`, `@AC-7`, `@AC-9 @feature-029`,
  `@AC-3 @feature-042`, `@AC-14 @feature-225`.
- Comment and description lines changed with their scenario because they would otherwise contradict
  it: `fix-alert-event-targeting.feature:3`, `config-keys-alias-removal.feature:3,7`,
  `fix-config-keys-drift.feature:11`, `platform.feature` (the 295 `@AC-25` note; the two
  "Superseded by" / "Supersedes" comment lines above 304 `@AC-14` and 321 `@AC-4`).
- Verification: `@feature-390` count in the platform suite 7 (needs 6 or more); service suites with
  the tag 23 (needs 20 or more); the `TRADING_MODE` grep on the platform suite prints nothing; the
  poller grep prints three lines (Deviation Log).
- TDD: N/A (rule text; the rules are asserted by the tests of Steps 5–40).
- Reported, not changed (not in the signed-off list; none states the mode as a property of the
  environment): config `@AC-5 @feature-296` "the previous-image reconciliation poller can still
  escalate" (its file header already retires it, feature 306); platform `@AC-1 @feature-322`, whose
  title still says "except the recorded trading fallback" (its assertions hold; design: PRESERVE);
  scenarios that name no mode although the call now needs one (analysis `@AC-3 @feature-029`; UI
  `@AC-2`, `@AC-3`, `@AC-4`, `@AC-7`, `@AC-8 @feature-031`); agent `@AC-8 @feature-164` omits
  `resume` from the expected operations (unrelated to this feature).
- Files modified: the 24 suites of the step's list.
- Deviations: one verification grep cannot be empty (Deviation Log).

### Step 43 — test: wording test for the documents and the operator note [done]
- `scripts/tests/test_live_paper_docs_wording.py` (new, 44 cases): `@AC-16` — the ten phrases are
  searched in the roots the scenario names, across line breaks, history excluded; the result must
  equal an explicit allowlist of one entry. `@AC-17` — each of the ten breaking changes is named by
  exactly one row of the note's table, whose action cell is not empty. `@AC-109` — each of the 32
  rows is in the note word for word (case, spacing, code and bold marks ignored). One more case
  pins the search roots and the history exclusion.
- `ci.yml`: the `scripts` filter gains the documents the test reads (`CLAUDE.md`, `docs/**`,
  `services/*/CLAUDE.md`, `services/*/docs/**`, `services/*/acceptance/**`,
  `packages/proto/*/v1/*.proto`). A docs-only pull request now also runs `scripts-python` and
  `shell-lint`.
- TDD red (the final test on the feature tip `842b7eed`, without this unit's documents): 43 failed,
  1 passed (the roots case). Green on the unit's tree: 44 passed.
- Verification, in the build container: `ruff check` "All checks passed!", `ruff format --check`
  "73 files already formatted", full `scripts/` run 782 passed, 3 skipped (`test_manage_users_real_pg.py`,
  no PostgreSQL binaries; CI runs them).
- Mutations: 23 of 23 caught (a phrase put back in the root file, a service document, a durable
  suite and a proto comment; a phrase split over two lines; the allowlisted phrase doubled and
  removed; each of the ten table rows dropped; an action cell emptied; a rule row dropped and one
  reworded; the table's heading renamed; a search root dropped and the history exclusion widened in
  the test itself). The first run let one through — two table rows could stand in for each other —
  so each key now has to match exactly one row.
- Operator note walked to steps and decisions (ledger `fails.md:4658`), section by section of `docs/runbooks/live-paper-accounts-rollout.md`:
  - Breaking changes, row 1 (`trading.broker.paper` retired) → Steps 4, 6. Row 2 (`TRADING_MODE` removed; `legacy-trading-mode:<service>`) → Steps 38, 40. Row 3 (`LIVE_TRADING_ENABLED`) → Steps 10, 38. Row 4 (registration requires a mode) → Steps 1, 6, 32, 34. Row 5 (reconciliation halts one account; block after `unreachable_ticks`) → Steps 12, 14. Row 6 (staging thresholds 500 / 50000) → no step: recorded decision, design Open Risks "Closing orders over 500 shares or $50,000" and the staging rows read on 2026-12-24. Row 7 (`platform.trading_state` left at `REDUCE_ONLY`) → no step: operator action at rollout step 5, design §11. Rows 8–9 (held state, "taken" count) → no step: accepted limits, `@AC-17`. Row 10 ("Smoke test 357" stays paper) → no step: recorded decision, `@AC-17`.
  - First rollout, items 1–6 → design §11 steps 1–7 (performed by this session after the integration PR; the deploy refusal of item 4 is Steps 38–40; the paper-account gate of item 5 is design §11 step 4 and proves Steps 16–17).
  - Turning live trading on → Step 10 (boot log line), Steps 38, 40 (the variable reaches the release); the stale-tab reload is O-11 / Step 34; `platform.trading_state` is the operator action above.
  - Registering a live account → Step 8 (trading scope, owner alert), Step 6 (`DU` check, D-13), Step 34 ("Place live order?"). An account that already has history → Step 19 (D-55) and design Open Risks "Taken-over positions have no stop", "A failed first position sync".
  - Orders and edits on a live account → Step 16 (edit link, refused edits, Cancel links then cancels), Step 14 (unknown order halts), defect reports 5 and 6 (Step 18), design Open Risks "Partly-filled refusal lags", "An auto-sized stop-type entry"; the approval limit is the recorded decision above.
  - Halts and blocks → Step 14 (block, alerts, restart forgets the block: O-33 / D-31), Step 21 (admin resume), Step 22 and defect report 1, filed by Step 24 (expired bracket halts, no order sent).
  - Turning live trading off → Step 10 (what a switched-off live account refuses), design Open Risks "Turning live off needs `REDUCE_ONLY`".
  - Deploys, rollback and revert → Steps 38–40 (guard, `validate`), design §11 step 2 (the environment's branch policy, set with `gh` at rollout), D-33/D-47 (the port).
  - Accepted limits → O-14 (exit cooldown), `@AC-109` (last balance of a deregistered live account).
- Files modified: `scripts/tests/test_live_paper_docs_wording.py` (new), `.github/workflows/ci.yml`
- Deviations: none.

### All 43 steps done — final config-key gate
- `node scripts/check-config-wiring.mjs --final` → exit 0. Output, complete:
  `REPORTED: services/xstockstrat-analysis/app/engine/fundsignal_loop.py:marketdata/fundamentals.provider:readers-disagree`
  and `REPORTED: services/xstockstrat-trading/internal/service/trading.go:platform/trading_state:readers-disagree`
  (both baselined policy entries; no failing line).
- Status: `in-progress` → `code-completed`. Ledger: one insight (`testing/synctest`) and one fail
  (a line-based sweep misses a wrapped phrase).
- Still open before the integration PR merges: re-derive the config migration numbers 066 / 067
  against `main-dev`; the merge-order gate; the C-16 promotion of this feature's own scenarios and
  the closing of resolved defect reports (both wait for the owner's yes); the rollout steps of
  design §11.

## Session 2026-12-24 — sdd-execute (43 of 43 steps merged; main-dev moved under the feature)

**Steps this session**: 38–43 (units 19 and 20; PRs #1723 and #1724, both merged on a green run).
**Progress**: 43 done / 43 total of the spec as approved. The feature is not code-complete against
today's `main-dev`; see below.

### What was found
- Feature 391 (`391-ui-sveltekit-tenant-kit`, PR #1693, commit `12ef0536`) rewrote
  `xstockstrat-ui` on SvelteKit. It merged to `main-dev` after this feature's base (`baf38f93`,
  PR #1694) and is already promoted to `main` (status `launched`).
- Trial merge of `main-dev` into the feature branch: 48 conflicts, 46 of them in
  `services/xstockstrat-ui` (30 are files this feature changed and 391 deleted), 2 in the ledger.
  Backend, proto, agent, deploy and documents merge without a conflict.
- The new UI follows the old rule. `AccountState.environmentMode`
  (`src/lib/client/accountState.svelte.ts`) is read once from `GetTradingEnvironment` and is used
  for every order, portfolio and lineage call; `/trader/accounts/new` registers an account with no
  mode. On this feature's backend `GetTradingEnvironment.trading_mode` is always `UNSPECIFIED`, so
  the UI would treat every account as paper, and a registration from the UI would be refused
  (`trading_mode` is required).

### Owner's decisions (asked 2026-12-24, both answered)
- How the UI part lands: **"Port inside 390 (Recommended)"** — merge `main-dev` into the feature
  branch keeping the new SvelteKit UI, redo Steps 34–37 against it as new steps, then open the
  integration PR. Nothing reaches staging until the UI is complete.
- Design depth before the port: **"Recon + one round (Recommended)"** — full recon of the new UI,
  one proposer-versus-adversary round limited to how the approved UI rules map onto the new pages,
  then the new steps and an implementation-spec review.

### The merge of `main-dev` (branch `feature-steps/live-paper-any-environment-sync-main-dev`)
- Resolution rule, applied by a script and checked afterwards:
  1. `services/xstockstrat-ui` outside `acceptance/` is `main-dev`'s tree, byte for byte (checked:
     no path differs). The Next.js work of Steps 34–37 stays in history (`d64e8f3f` and before).
  2. UI rule suites: every non-conflicting hunk of both sides is kept; the three conflicting hunks
     (`fix-ui-trader-feedback.feature` 270 `@AC-3` and `@AC-12`,
     `opportunity-live-market-enrichment.feature` 095 `@AC-10`) take this feature's owner-signed
     wording. Their wording is revisited by the port (391 moved order entry behind "Place order").
  3. Ledger files: both sides kept, `main-dev`'s entries first; `scripts/ledger-guard.py` prints
     `ledger-guard: clean`.
- Outside those paths the commit equals git's automatic merge (compared path by path).
- Checked on the merged tree in the build container: `scripts/` 782 passed, 3 skipped, ruff clean;
  `check-config-wiring.mjs` `--doc-check` and `--final` exit 0, its 76 node tests pass; the UI
  installs from the lock file, `svelte-check` 0 errors, 1,246 unit tests pass, lint 0 errors.
- Status: `code-completed` → `in-progress`. Steps 34–37 stay `done` as the record of what was
  built; their replacement steps are added by the re-spec (Deviation Log).

**Next**: `/sdd-design` recon of the new UI + one round on the UI surface → new steps → `/sdd-review impl-spec` → execute.

## Session 2026-12-24 — sdd-design (UI port, rounds 10–11)

- **Sync**: PR #1725 (merge of `main-dev` with feature 391's SvelteKit UI) merged on a green run
  (51 jobs); the feature branch is `4b0483ce`, its tree equal to the tested merge `4f2da264`.
- **Phase 0 recon** (tree `4f2da264`): three read-only passes — the `/trader` surface, `/insights`
  with session roles and the test harness, and the UI rule suites after 391. Written as an
  addendum to recon.md. Findings: the new UI reads one deployment mode (always paper on this
  backend), registers with no mode, and adds paper and live together in three totals. No UI
  scenario outside the signed-off list states one mode per deployment (keyword-screened, not every
  scenario read in full). No snapshot action exists in the new UI.
- **Post-recon escalation check** (quick mode): no proto, migration, config key or new service; one
  service; kept quick.
- **Round 10**: proposal → adversary (no Floor breach; one register contradiction: role reason on
  "Confirm fill" and Resume, fixed in D-63). Register: D-61…D-67, R-25…R-27, O-60…O-74, P-5.
  **Owner at the round-10 gate**: Cancel on live rows — "Broker on, offline off (Recommended)"
  (P-5 reopened D-26's word "cancel" → D-68); 270 `@AC-12` — "Headings allowed (Recommended)";
  rewordings of 270 `@AC-3` and 095 `@AC-10` — "Yes, reword both (Recommended)" (D-69, C-16
  sign-off); design — "Run another round".
- **Round 11**: the proposal made the design concrete (state table, control table, `recordForm`
  diff, `AccountState` contract, file lists, fixtures); the adversary, with the kit's and bits-ui's
  sources copied read-only from the build container, proved the dialog-over-sheet behaviour from
  code (O-74 closed, D-70) and found no blocker and no petition. Register: D-70…D-75, R-28,
  O-75…O-86. **Owner at the round-11 gate**: "Approve the design (Recommended)"; double-clicked
  Cancel closing the sheet — "Accept as is (Recommended)" (O-86 waived).
- Constitution rules touched: C-08, C-12, C-13, C-14, C-15, C-16, C-17, C-18, F-08, F-09, P-06.
  Floor breaches: none.
- Chosen approach in one line: query-backed account state with per-account mode and two block
  reasons; no read without a known mode; one `recordForm` confirm step with a kit dialog; totals
  grouped by the portfolio's own mode; one insights toggle. design.md § Addendum.
- Assumptions I made on my own: the totals tile is worded "Equity" and group cards "Live", "Paper",
  "Mode unknown" (D-75; the design names them, the owner saw them only through debate.md); the
  `/api/auth/me` options stay in `useLiveStrategies.ts` rather than a new module (smaller diff).
- Status: `in-progress` (unchanged).

### Open threads from the port's design
- Step 45, first Playwright case: dialog over the ticket sheet (Escape, overlay click, focus). A
  failure stops execution and returns to design.
- With no account selected, `/trader` shows no orders or positions (was: every mode). To state in
  the operator note's UI section in Step 48.
- `INVENTORY.md` rows for orders, attribution and patterns must be read before the spec cites them.

**Next**: `/sdd-spec` — steps 44–48 with the coverage table → `/sdd-review impl-spec` → execute.

## Session 2026-12-24 — sdd-spec and sdd-review impl-spec (UI port, Steps 44–48)

- Wrote Steps 44–48 with a coverage table per test step into implementation-spec.md; Steps 34–37 keep their bodies (F-09). Scenario Coverage rows of Steps 35/37 now point to 45/47. Total steps 48.
- Overlap scan (Mode B): none — no live feature plans edits to these files; no migration, proto field or config key; merge-order.md has no entry for this feature.
- Spec review (advisory): no Floor breach; 6 failures and 9 warnings, all resolved in the step text before execution started:
  - [x] wrong line for `applyAccountUpdate`; header badge ownership; D-70 placement; D-72 offline source, reason lines, "Confirm fill" only on a not-paper order; `SymbolOrders` branch location; unchanged order types and fill states.
  - [x] tests added for AC-22 (panel on `/trader`), AC-29 (confirmation text), AC-56 (values and CSV), AC-63 (`/trader/positions`), AC-85 (selector), every D-62/D-71 surface, D-75 (offline judged at send time); coverage threshold stated.
  - [x] home of `fetchClosedPositionEvents`; the operator note's section; a verification grep that can observe the two rewordings.
- Red capture (unit, before any Step 44 code, on `4b0483ce`): 5 files failed; 20 tests failed, 22 passed; `accountListStatus.test.ts` cannot import its module.
- **Next**: `/sdd-execute` — unit 44+45.

## Session 2026-12-24 — sdd-execute (unit 44+45)

### Steps 44+45 — UI `/trader` on SvelteKit, and its tests [done]
- The account state reads the accounts, the live switch and the session through svelte-query (30 s poll) and gives every trader page the selected account's own mode; no order, position or portfolio read is sent while that mode is unknown (`AccountNotice` stands in its place). `recordForm` gained `confirm`; `LiveConfirm` asks before a live broker order or edit. Totals are grouped by the portfolio's stored mode.
- Red (new specs, old pages, build container): 62 failed, 71 passed of the 8 affected files; unit tests red as recorded above. Green: vitest 127 files, 1,272 passed, 2 skipped, coverage 94 % lines; `chromium` 832 passed; `no-js` 14 passed; typecheck, lint and `lint:dup` clean.
- D-70's first case (dialog over the ticket's sheet) passes: Escape closes only the question, the values stay, the submit button has the focus; a click outside leaves both open.
- Every hit of the old-rule grep over `e2e/` is justified: `isPaper` is the `BrokerAccount` field, "environment" is the config scope, and `GetTradingEnvironment` in `insights/performance.spec.ts` goes with Step 47.
- The dialog's one line of help ("Check it before you confirm: this can move real money.") is my wording; the design names only the title and the facts shown.
- Files modified: the lists of Steps 44 and 45. Deviations: one (Playwright in the build container).
- **Next**: unit 46+47.

## Session 2026-12-25 — sdd-execute (unit 46+47)

### Steps 46+47 — UI `/insights` on SvelteKit, and its tests [done]
- One Paper/Live control (`TradingModeToggle`) on performance, attribution and P&L patterns, backed by `AccountState.resultsMode`: Live when an active account is live, else Paper, and nothing chosen or read while the accounts are loading or failed. Performance reads every ledger page and throws after 100 rather than show a part. The home totals are one block per mode. `environmentMode` is gone.
- Red (new tests, old code, build container): 6 unit tests and 20 of 29 browser tests in the four specs failed. Green: vitest 1,278 passed, 2 skipped; `chromium` 843 passed; `no-js` 14 passed; typecheck, lint, `lint:dup` and the build clean.
- Greps: `getTradingEnvironment({})` is the live-switch read in `accountState`; "All Accounts" is the account choice of the home page, whose totals are split by mode (`@AC-46` names it).
- My own wording: "The results appear here once a mode is chosen." and "The factors appear here once a mode is chosen." beside the designed "Choose Paper or Live".
- Files modified: the lists of Steps 46 and 47. Deviations: one (CSV decimals).
- **Next**: Step 48.

### Step 48 — docs: the UI documents and the two reworded rules [done]
- `ui-ux-governance.md`, the UI `CLAUDE.md` and the operator note say what the new UI does; the two When lines are reworded exactly as D-69.
- A first draft of the operator note said that Cancel on a broker order works while live is off. The trading service refuses it (`trading.go#CancelOrder`, `requireLiveTrading`); the note now says so.
- TDD: N/A (documents). Checks: `test_live_paper_docs_wording.py` 44 passed; `check-config-wiring.mjs --doc-check` exit 0; both greps 1.
- All steps done: `check-config-wiring.mjs --final` exit 0; its two `REPORTED` lines (`fundamentals.provider`, `trading_state`: readers disagree) do not block. Status → code-completed.
- Files modified: the step's list. Deviations: none.
- **Next**: merge `main-dev` (feature 393, the ledger in Go) into the feature branch, then the integration PR.

## Session 2026-12-25 — main-dev merged before the integration PR
- Merged `main-dev` (`1ca69184`): feature 393 (the ledger in Go), docs PR 1729, CI cancels superseded PR runs. Three conflicts, all text: `render-assert.jq` (this feature's `LIVE_TRADING_ENABLED` plus the ledger's `GOMEMLIMIT`), the findings log and `insights.md` (rows of both sides kept). The Go ledger reads neither `TRADING_MODE` nor a mode key.
- `main-dev`'s newest config migration is still `065`, so `066` and `067` keep their numbers.
- Watch: the open config port to Go (PR 1726, feature 396) copies the `trading-reconciliation-poller` write grant that Step 25 removed, with an acceptance scenario for it. It must drop both when it takes this merge.
- Staging, read-only: 2 accounts (both paper), 0 orders, 0 bracket rows, `config` at `65`, `trading` at `13`, none dirty; `platform.trading_state` staging row is `REDUCE_ONLY`. GitHub: `staging` has no deployment branch policy yet, and no `LIVE_TRADING_ENABLED` exists at repository or environment level.

## Session 2026-12-25 — integration gates (owner's answers)
- C-16 promotion → **"Add all 132 (Recommended)"**. Of 160 scenarios: 132 promoted (trading 83, ui 30, portfolio 7, agent 6, platform 5, analysis 1), 14 already stated by a durable scenario, 14 one-off or out of scope. No contradiction found. Text copied by script, unchanged, with `@feature-390` added; no existing scenario edited.
- Resolved defect reports → **"Close both (Recommended)"**: `2026-11-06-trading-broker-paper-env-derived-default-unseedable-defect` (the key is retired) and `2026-10-20-config-setconfig-internal-caller-no-peersan-defect` (no internal caller can write). The seven reports of this feature stay `open`: it ships stopgaps for them.
- Merge-order gate: no entry for this feature.

## Session 2026-12-25 — second main-dev merge
- Integration PR 1737 opened. `main-dev` had gained tenant-kit 1.9.0 (PR 1728) and feature 399 (Go services export no DEBUG logs); merged again. One conflict, `platform.feature`: both features' new scenarios kept.
- Feature 399 and this one: the boot line `live trading switch resolved` is INFO, so it still reaches Grafana.

## Session 2026-12-25 — third main-dev merge
- CI of PR 1737 was green (50 jobs) when feature 394 (identity in Go) landed on `main-dev`; merged again. Four text conflicts (findings log, `fails.md`, `platform.feature`, config constitution): each row was changed by one side only, both kept. The new identity reads no mode.
- The stale comment "paper/live derives from environment" is now in five Go `config.go` files (393 and 394 copied it to ledger and identity). Not changed here; reported to the owner.

## Session 2026-12-26 — merge resumed, fourth main-dev merge
- 2026-12-25: the integration PR was held because the homelab deploy could not join the tailnet (headscale on the edge host answered 502). The `staging` GitHub environment now accepts deployments from `main-dev` only (operator note commands run as written and read back).
- 2026-12-26: the owner said to continue the merge and that the outage is fixed. Features 395 (notify) and 397 (ingest) had landed, both in Go; merged again. Four documents conflicted in table rows; two rows were edited by both sides and were merged word by word.

## Session 2026-12-26 — first rollout (staging)
- Integration PR 1737 squash-merged as `305535e8` after 50 green CI jobs; staging deployed at 08:17 UTC with live trading off.
- Verified: 12 services healthy, no restarts; boot line `live trading switch resolved` with `live_trading_enabled` false; config migration 67, trading 13; no `broker.paper` row; both accounts still paper; login page 200.
- Operator note step 4: a dispatch of `ffb46720` (before the feature) was refused by `check-live-trading-gate`.
- Seen, not caused here: notify has no `IDENTITY_ENDPOINT` on homelab (`docs/reports/2026-12-25-notify-homelab-identity-endpoint-missing-defect.md`).
- Step 5 (paper-account gate): the owner approved `platform.trading_state` = ACTIVE on staging and test orders on the paper account.
- Paper gate, market closed (Saturday 2026-12-26, owner placing the orders): `trading_state` ACTIVE 08:32 UTC; GTC limit buy of 1 AAPL at 100 accepted at Alpaca, recorded as paper. The edit was refused by Alpaca: HTTP 422, code 42210000, "cannot replace order in accepted status". The order kept its values and broker id, and the account did not halt. So an order placed while the market is closed cannot be edited until Alpaca starts working it: the operator note's gate step and its order-edit limits must say so.
- Found, older than this feature (3caae1ac, feature 101): `FinalizeIntent` writes `proto.Marshal` bytes into the JSONB columns `first_response`/`latest_response`, so every finalize of a place, edit or cancel fails with SQLSTATE 22P02. The sweeper then marks the intent UNKNOWN; reconciliation later completes a placement by its client order id, an edit or cancel stays UNKNOWN, and the same edit sent again is refused ("outcome is unknown"). Repairing only the write would expose `docs/reports/2026-12-24-trading-repeated-edit-answered-from-stored-result-defect.md`: a refused edit sent again would answer success without reaching the broker. The two need one fix.
- Fixed by feature 403 (`fix-order-intent-outcomes`), on the owner's decision to fix both together. `@AC-109` loses the row "changing an order back to values it had before may not reach the broker", which is no longer true; the operator note now says that an order placed while the market is closed cannot be edited yet.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26

## Session 2026-12-26 — paper gate, market closed (second pass, features 403-406 on staging)
- Owner's clicks, read back from the staging database (read-only) and the trading log. Order `6710e88c`: canceled 18:58:30 UTC. New order `761c4b27` (GTC limit buy, 1 AAPL at 100, paper): accepted by Alpaca 18:58:46, edit to 101 refused 18:59:02 ("cannot replace order in accepted status"), canceled 18:59:16.
- Every attempt ended at once with its answer saved: placement and cancels COMPLETED, the edit REJECTED. The refused edit left the limit at 100. One `order.canceled` event per order, no trading alert, no WARN or ERROR line, no account halted.
- Not shown by this pass: the same refused edit sent twice on one order (it was sent once per order), and the late-fill read itself, which writes no log line when the broker reports a normal end.
- The owner promoted `main-dev` to `main` (PR 1749) at 18:54 UTC, before the open-market half of the gate. No production host exists: the homelab production job was skipped. `LIVE_TRADING_ENABLED` is set on neither environment, so live trading stays off.
- **Next**: the open-market half of the gate on Monday 2026-12-28, then the owner's explicit yes for live.
