# Context: fix-ledger-first-connect-resync

**Feature**: `docs/roadmap/features/411-fix-ledger-first-connect-resync/feature.md`
**Product Spec**: `docs/roadmap/features/411-fix-ledger-first-connect-resync/product-spec.md`

---

## Session 2026-12-27 — triage, design and fix

- **Request**: fourth of the five SEV-2 fixes the owner asked for (features 408–412; see feature 408's context).
- **Track**: C. The report's environment is dev. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step
  branches or pull requests.
- **RED**: `TestNotifier_StartDoesNotFailWhenFirstDialFails`, which pinned the defect, now expects the ending and fails on the old code.
- **GREEN**: all packages with `-race`, `golangci-lint` clean. The `dbtest` suites need TimescaleDB, which the session did not have;
  CI ran them.

## Open Threads

None.
