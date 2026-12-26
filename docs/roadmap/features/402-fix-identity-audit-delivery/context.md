# Context: fix-identity-audit-delivery

**Feature**: `docs/roadmap/features/402-fix-identity-audit-delivery/feature.md`
**Product Spec**: `docs/roadmap/features/402-fix-identity-audit-delivery/product-spec.md`

---

## Session 2026-12-26 — triage and fix

- **Order**: each fix has its own pull request into `main-dev`. The owner first wanted them after the config port, then
  on 2026-12-26: "merge them when green".
- **Track**: C. The report is SEV-2, but production is not covered: merging to `main` stays the owner's decision.
- **Owner's decisions**, verbatim: "yes, fix those three bugs after config is verified" (delivery on, user id only, no
  e-mail) and "yes, add the time limit to the audit calls, add a log as well in case that ledger is stuck".
- **C-16 CHANGE sign-off**: the second one approves the change of `@AC-24 @feature-294`, which said the call has no deadline.
- **Phases skipped**: no recon or implementation spec, although the rubric says `quick` for SEV-2. The client is the one
  feature 394 built and tested; it comes back by reverting `996a7412` in the service's code, without the e-mail address.
- **Choice**: 3 seconds, a constant. The owner said "a few seconds"; trading's 10 seconds is for work no person waits for.
- **A timed-out event may still be stored**: the ledger can finish the write after identity stopped waiting. The log line says
  "did not answer", not "failed".
- **RED**: with delivery restored and no limit, `TestAppend_GivesUpOnALedgerThatNeverAnswers` still waited after 5 seconds.
  **GREEN**: every package with `-tags dbtest -race` on PostgreSQL.
- **Golden transcripts**: the recordings are unchanged. The `go` overrides of feature 394's withdrawn letter (u) return under
  the letter `402`, without `target_email`.
- **Independent review** found the idempotency key defect (FR-4); fixed before the first merge. No other defect in the goal.
- **Accepted limits**, recorded in the service's findings: an append in flight at a shutdown can be lost without a log line, and
  an event is filed under the user id as the caller wrote it.

## Session 2026-12-26 — staging verification

- Merged as `0409e37f` (#1742); homelab staging deploy finished 08:39Z. Identity starts and answers without errors.
- **Proven**: with the owner's approval, an admin saved their own display name again, unchanged, at 08:54:21Z. Trace
  `52847d3903bc87d403e7c959c03abc27` shows identity calling the ledger's `AppendEvent` (6 ms), and the ledger's count of
  successful appends rose by one. The stored payload was not read back. The time limit was not exercised on staging.

## Session 2026-12-26 (CI: feature status automation)

- Promotion PR #1749 merged to main
- Feature promoted and committed: f2021d3f2f2c17f9f60966067d5adf9bc11ff652
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-26

## Session 2026-12-26 — timed-out appends could log the wrong message

- `TestAppend_GivesUpOnALedgerThatNeverAnswers` failed 20 of 800 runs. gRPC can return DEADLINE_EXCEEDED before `callCtx.Err()`
  is set, so a timeout was logged as "ledger audit append failed". The failure was still logged and counted.
- **Fix**: `Append` compares the clock with the call's deadline. **GREEN**: 0 failures in 1,600 runs of the same binary setup.
