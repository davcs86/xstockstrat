# Context: fix-watchdog-whole-position

**Feature**: `docs/roadmap/features/416-fix-watchdog-whole-position/feature.md`
**Product Spec**: `docs/roadmap/features/416-fix-watchdog-whole-position/product-spec.md`

---

## Session 2026-12-28 — triage, design and fix

- **Request**: the owner answered "Yes, fix the new sev2 + sev3" to fixing this report and the one about inactive stops through this pipeline, each
  merged to `main-dev` when its CI is green.
- **Track**: C. The report's environment is dev. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step branches or
  pull requests.
- **Changed rule to know**: on IBKR an expired bracket without shares on record now halts the account. Feature 294 only counted it.
- **The first IBKR version was wrong**: it waited for the closing order to read FILLED. The test set that state by hand, and the fill check never
  sets it for IBKR. Lesson: let a test reach a state through the code that sets it in production.
- **RED**: on the old code, 110 held shares led to an order for 110, a working stop was ignored, two brackets sent two orders at once, and an
  unanswered IBKR order was sent again on every tick.
- **GREEN**: all packages with `-race`; `golangci-lint` 0 issues. Mutation check: 18 changes to the new code, each caught by a test. One survived at
  first; its test was corrected.

## Open Threads

- [ ] Check on the paper account. It places a real paper order, so it needs the owner's approval.
- [ ] IBKR fills are not recognised by the fill check, so automatic brackets do not open there. See the trading service's findings file.
