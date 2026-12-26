# Context: fix-fill-during-cancel

## Session 2026-12-26 — sdd-triage, sdd-design (quick)

- Owner: "Yes, do the fix" to: fix the fill that is missed just before a confirmed cancel, before live trading.
- Portfolio does not read `order.canceled`, so a fill after a cancel is folded like any other.
- Design review (one round): 8 findings, all accepted, outcome in `design.md` § Review round.
- Red (container): all scenarios AC-1 to AC-10 failed before the fix. Green: all trading packages, race run, lint 0 issues. Five guards were removed once to prove their tests.
- No existing rule changed. 10 scenarios promoted. No implementation spec: one step in one service, written from `design.md`.
- Mocks of `ListSubmittedOrders` in four older tests take the new time argument.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
