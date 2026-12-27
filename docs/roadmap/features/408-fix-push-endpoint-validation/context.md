# Context: fix-push-endpoint-validation

**Feature**: `docs/roadmap/features/408-fix-push-endpoint-validation/feature.md`
**Product Spec**: `docs/roadmap/features/408-fix-push-endpoint-validation/product-spec.md`

---

## Session 2026-12-27 — triage, design and fix

- **Request**: the owner asked for the five SEV-2 defects left by the Go ports to be fixed through the SDD pipeline, one pull request
  each into `main-dev`, merged when green (features 408–412).
- **Track**: C. The report's environment is dev. Promotion to `main` stays the owner's decision.
- **Gates**: spec, design and execution gates approved by the session under the owner's autonomy grant.
- **Process deviation**: the session wrote the proposal itself; an independent adversary attacked it. There is one step, so no per-step
  branches or pull requests.
- **RED**: `TestCheckEndpoint` (10 endpoints accepted), `TestRegisterRefusesAnEndpointNoPushServiceIssues` (all 6 stored) and
  `TestPushRefusesANonPublicAddress` (the request arrived at the loopback server) fail on the old code.
- **GREEN**: all packages with `-race`, `internal/service` and `internal/repository` with `-tags dbtest`, `golangci-lint` clean.
- **Wire recording**: an endpoint can no longer carry a port, so the push request of `wire_test.go` expects `Host: localhost` instead of
  the recorded `localhost:{{port}}`. The rest of the recorded request is unchanged.

## Open Threads

- [ ] `docs/reports/2026-12-27-notify-push-answer-unbounded-defect.md` (SEV-3), found by the adversary, not fixed here.
