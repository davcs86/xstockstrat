# Context: fix-uncertain-cancel-status

## Session 2026-12-26 — sdd-triage, sdd-design (quick)

- Owner: "Yes, fix the uncertain-cancel defect before live trading", asked as: change the rule so that the order keeps its real status and can be cancelled again. This is the sign-off for the `@AC-30 @feature-347` change.
- Found on the way: an account whose keys fail to load at startup is not in the pool; a cancel then showed CANCELED without any broker call (FR-3).
- Design review (one round): 10 findings, outcome in `design.md` § Review round. Three defects filed apart and left open; the first one (shares filled just before a confirmed cancel) concerns live trading, so the owner decides.
- Red (container): AC-1 to AC-6 before the fix; after the review the new tests for AC-5 (repeat), AC-6 (approval), AC-7, AC-8 and AC-10 failed before the corrections. AC-9 and the "older answer" part of AC-7 were checked by removing their guard. Green: all trading packages, race run, lint 0 issues.
- Rule changed: `@AC-30 @feature-347`, last step (owner's sign-off above). 10 scenarios promoted. No implementation spec: one step in one service, written from `design.md`.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26
