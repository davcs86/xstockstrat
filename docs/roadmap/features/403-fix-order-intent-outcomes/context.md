# Context Log: fix-order-intent-outcomes

## Session 2026-12-26 (/sdd-triage)

- Found by feature 390's paper-account gate on staging. The owner decided: fix both reports together, before live trading.
- SEV-2 on staging: Track C, design depth quick. One adversarial round on `design.md`, then red-before-green.
- Design review (one round): eight findings, all accepted except matching Alpaca's duplicate-id text; see `design.md` § Review round. The owner did not see the review; its outcome is in the PR.
- Owner's approval covers "fix both defects together". My additions, each needed because a saved REJECTED is now final: broker errors that do not prove a refusal are uncertain (FR-5).
- Red (container, before the fix): AC-2 to AC-11 failed, and 7 existing tests failed once the in-memory store refused non-JSON as PostgreSQL does. Green after it: all trading packages, race run of the affected tests, lint 0 issues. AC-1 runs only in CI (`trading-db-test`, both driver modes).
- Rule changed: `@AC-3 @feature-349` (C-16). Constitution TRADING-8 extended. 11 scenarios promoted.
- Filed, not fixed: `docs/reports/2026-12-26-trading-recovered-placement-not-linked-defect.md`.
- No implementation spec: one step in one service, written from `design.md`.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
