# Context: fix-config-boot-listener-reconnect

**Feature**: `docs/roadmap/features/410-fix-config-boot-listener-reconnect/feature.md`
**Product Spec**: `docs/roadmap/features/410-fix-config-boot-listener-reconnect/product-spec.md`

---

## Session 2026-12-27 — triage, design and fix

- **Request**: third of the five SEV-2 fixes the owner asked for (features 408–412; see feature 408's context).
- **Track**: C, not a hotfix from `main`: the owner asked for merges into `main-dev`. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step
  branches or pull requests.
- **RED**: the cases of `TestAListenerLostDuringTheBootLoadIsReplaced` that expect a replacement fail on the old code. The test replaces
  `TestAListenerLostDuringTheBootLoadIsNeverReplaced`, which pinned the defect (feature 396, D-18).
- **GREEN**: all packages with `-race`, the `dbtest` suites, `golangci-lint` clean.

## Open Threads

None.
