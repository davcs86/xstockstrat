# Context: fix-inactive-bracket-stop

**Feature**: `docs/roadmap/features/417-fix-inactive-bracket-stop/feature.md`
**Product Spec**: `docs/roadmap/features/417-fix-inactive-bracket-stop/product-spec.md`

---

## Session 2026-12-28 — triage, design and fix

- **Request**: the owner answered "Yes, fix the new sev2 + sev3"; this is the SEV-3. Merged to `main-dev` when its CI is green.
- **Track**: C. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step branches or
  pull requests.
- **Also closes** `docs/reports/2026-12-26-trading-late-cancel-bracket-row-defect.md` for new orders: no row exists that could stay ACTIVE. That
  report asks for a check on the paper account first; the fix does not depend on its result.
- **RED**: the old code recorded an ACTIVE bracket at 4 of 10, and no alert came when the entry ended. The three blocking objections failed as
  tests against the first version.
- **GREEN**: all packages with `-race`; `golangci-lint` 0 issues; mutation check, every change caught by a test.

## Open Threads

- [ ] Check on the paper account what happens to the legs of a partly filled, canceled entry. It places a real paper order, so it needs the owner's
      approval.
