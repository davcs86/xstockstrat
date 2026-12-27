# Design: fix-push-endpoint-validation

**Created**: 2026-12-27
**Rounds**: 1 (quick; termination: approved)
**Approved by**: the session, under the owner's autonomy grant (context.md)
**Grounded in**: recon.md
**Debate register**: debate.md

---

## Chosen Approach

Two layers. `webpush.CheckEndpoint` decides from the text alone and runs at registration and at every send. `outbound.NewPush` dials
with a `Control` hook that refuses a resolved address outside the public ranges, so a name that points inside the network fails at
the connect. The browser's own endpoints pass unchanged; the UI needs no change.

A name that resolves to a private address is therefore accepted at registration and refused at send. That is intended (R-2).

## Rejected Alternatives

- `R-1` A list of push services — a missing one silently loses notifications.
- `R-2` DNS lookup at registration — the check at the dial is needed anyway.
- `R-3` Deleting stored bad rows — the send refuses them.

## Open Risks

- [ ] A public host that answers without end holds one goroutine per alert — `docs/reports/2026-12-27-notify-push-answer-unbounded-defect.md`.
- [ ] A browser whose push service uses another port or an IPv4-only NAT64 path would be refused. None of the known services does.

## Constitution Rules Touched

- `C-08` — honored by: tests that fail before the change (context.md).
- `C-15` — honored by: `acceptance.feature`.
- `F-07` — honored by: the ranges are IANA constants, not settings.

## Business Rules Touched (C-16)

- PRESERVE `@AC-20 @feature-395` "Deliberate differences behave as enumerated" — stored rows still fail their send and are kept.
- EXTEND the registration scenarios of `pwa-notifications.feature` — new suite `fix-push-endpoint-validation.feature`.
