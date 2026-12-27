# Context: fix-bracket-legs-unknown

**Feature**: `docs/roadmap/features/414-fix-bracket-legs-unknown/feature.md`
**Product Spec**: `docs/roadmap/features/414-fix-bracket-legs-unknown/product-spec.md`

---

## Session 2026-12-27 — triage, design and fix

- **Request**: the owner answered "Yes, go ahead" to fixing the three trading SEV-2 reports through this pipeline, each merged to `main-dev` when
  its CI is green. This is the second of the three; feature 415 needs the leg ids and states that it makes readable.
- **Track**: C. The report's environment is dev. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step
  branches or pull requests.
- **RED**: `@AC-1`, `@AC-2` and `@AC-4` failed before the fix; the account halted with `unknown_broker_order: leg-stop`. `@AC-3` holds the
  halts that must stay.
- **GREEN**: all packages with `-race`; `golangci-lint` 0 issues.

## Open Threads

- [ ] Check on the paper account: place an auto-sized limit order that does not fill and wait two minutes. It needs the owner's approval.
