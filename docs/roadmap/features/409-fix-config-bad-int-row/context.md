# Context: fix-config-bad-int-row

**Feature**: `docs/roadmap/features/409-fix-config-bad-int-row/feature.md`
**Product Spec**: `docs/roadmap/features/409-fix-config-bad-int-row/product-spec.md`

---

## Session 2026-12-27 — triage, design and fix

- **Request**: second of the five SEV-2 fixes the owner asked for (features 408–412; see feature 408's context).
- **Track**: C, not a hotfix from `main`: the report names every environment, but no namespace is known to be failing, and the owner asked
  for merges into `main-dev`. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step
  branches or pull requests.
- **RED**: `TestABadIntRowAffectsOnlyItsKey` (no log, INTERNAL) and `TestSetConfigRefusesAValueTheStoredTypeCannotHold` ("abc" stored)
  fail on the old code.
- **GREEN**: all packages with `-race`, `internal/service` and `internal/repository` with `-tags dbtest`, `golangci-lint` clean.
- **Recordings**: 5 writes, 5 reads and 2 stream endings of the Node.js transcripts carry a `409` override; the `node` results are untouched.
  Three rows of `version-vectors.json` now hash as an empty namespace.
- **Tests replaced**: `TestUnserializableInt`, `TestAnUnserializableRowEndsTheWatch` and
  `TestAnUnserializableRowEndsTheStreamAfterWhatWasQueued` pinned the defect.

## Open Threads

- [ ] A stored `float` that is not a number is served as NaN. Not a cause of this defect; not reported separately yet.
