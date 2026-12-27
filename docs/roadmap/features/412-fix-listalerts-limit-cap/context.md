# Context: fix-listalerts-limit-cap

**Feature**: `docs/roadmap/features/412-fix-listalerts-limit-cap/feature.md`
**Product Spec**: `docs/roadmap/features/412-fix-listalerts-limit-cap/product-spec.md`

---

## Session 2026-12-27 — triage, design and fix

- **Request**: last of the five SEV-2 fixes the owner asked for (features 408–412; see feature 408's context).
- **Track**: C. The report's environment is dev. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step
  branches or pull requests.
- **RED**: `TestListAlertsRequest` got limits 201 and 2147483647 on the old code.
- **GREEN**: all packages with `-race`, the `dbtest` suites, `golangci-lint` clean.

## Open Threads

- [ ] `docs/reports/2026-12-25-notify-listalerts-ignores-filter-and-paging-defect.md` (SEV-3) matters more now: it is the only way to older alerts.
