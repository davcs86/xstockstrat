# Context: fix-link-recovered-order

## Session 2026-12-26 — sdd-triage, sdd-design (quick)

- Owner: "Yes, fix the unlinked-order defect first" (before live trading). Track C, SEV-2, on `main-dev`.
- No order was linked wrongly on staging: its only placement answers arrived.
- Design review (one round): 8 findings; outcome in `design.md` § Review round. Two defects filed apart and left open: an uncertain cancel shown as canceled (changes a deliberate fail-open rule, so the owner decides), and bracket legs unknown before the fill (needs a check on the paper account).
- Alpaca's docs confirm `GET /v2/orders:by_client_order_id?client_order_id=`; they do not state the code for an unknown id. Only 404 counts as absent.
- Paper account, market closed, with feature 403 on staging: the placement intent is COMPLETED and the refused edit REJECTED, both with a saved response; no 22P02.
- Red (container, before the fix): AC-1, 2, 3, 5, 6, 7, 8 failed; AC-4 is a guard and passed. AC-9 first crashed in its own setup, so AC-9, AC-10 and AC-8 were checked by removing each guard after the fix. Green: all trading packages, race run, lint 0 issues.
- One existing test now holds the order it resolves: the resolver no longer completes an intent whose order it cannot load.
- No implementation spec: one step in one service, written from `design.md`. 10 scenarios promoted; no existing rule changed.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
