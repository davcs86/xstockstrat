# Context: fix-watchdog-restart-flatten

**Feature**: `docs/roadmap/features/415-fix-watchdog-restart-flatten/feature.md`
**Product Spec**: `docs/roadmap/features/415-fix-watchdog-restart-flatten/product-spec.md`

---

## Session 2026-12-27 — triage, design and fix

- **Request**: the owner answered "Yes, go ahead" to fixing the three trading SEV-2 reports through this pipeline, each merged to `main-dev` when
  its CI is green. This is the last of the three, because it needs the leg states of feature 414.
- **Track**: C. The report's environment is dev. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked the first version and the rewrite. There is one
  step, so no per-step branches or pull requests.
- **Behaviour to know**: like the path for an entry in memory, it also acts on an account that is already halted, and on the first tick after live
  trading is turned back on. An entry that was canceled after a partial fill is closed too.
- **RED**: the tests of the first version failed on the old code; the account halted and no order was sent. The two-bracket restart case failed
  before its fix with "another order to close AAPL works at the broker".
- **GREEN**: all packages with `-race`; `golangci-lint` 0 issues. Mutation check: 21 changes to the new code, each caught by a test.

## Open Threads

- [ ] Check on the paper account. It places a real paper order, so it needs the owner's approval.
