# Context: fix-rejected-replacement-fill

**Feature**: `docs/roadmap/features/413-fix-rejected-replacement-fill/feature.md`
**Product Spec**: `docs/roadmap/features/413-fix-rejected-replacement-fill/product-spec.md`

---

## Session 2026-12-27 — triage, design and fix

- **Request**: the owner answered "Yes, go ahead" to fixing the three trading SEV-2 reports through this pipeline, each merged to `main-dev` when
  its CI is green. Features 413, 414 (bracket legs) and 415 (watchdog after a restart), in that order.
- **Track**: C. The report's environment is dev. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step
  branches or pull requests.
- **Reopened**: feature 390 kept the halt "for the follow-up feature and a paper-account observation" (R-23). The owner's request is that
  follow-up. **The observation has not been made**: it needs orders on the paper account, which the owner has not approved here.
- **RED**: with only the struct field added, `@AC-1`, `@AC-2`, `@AC-4`, `@AC-5` and `@AC-6` failed. The adversary's race (`@AC-8`) failed in both
  orders on the first version of the fix: 7 shares recorded for a fill of 10. `@AC-3` (shares) and `@AC-7` failed too. `@AC-9` fails when the
  followed-cancel path reads the order directly.
- **GREEN**: all packages with `-race`; `golangci-lint` 0 issues.

## Open Threads

- [ ] Observe a rejected replacement on the paper account.
- [ ] Feature 392 lists the rejected replacement among its requirements; that part is done here.
