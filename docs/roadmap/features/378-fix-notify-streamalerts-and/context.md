# Context: fix-notify-streamalerts-and  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (2), fails.md (2) — see the 2026-12-02 entries keyed `fix-notify-streamalerts-and`.
**Scenario promotion (C-16)**: All 6 `@AC-*` are DUP in services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature (`@feature-378`); its description's report citation (:7) is repointed automatically. No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/378-fix-notify-streamalerts-and/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect` (`git show a47de0e9:docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`).
**Open threads**: No dev smoke test, live `/trader` stream check or live `AcknowledgeAlert` against a real DB is recorded, and O-3 (running the acknowledge predicate UPDATE against Postgres) stays open. The open-time `StreamAlerts` reject depends on grpc-js 1.14.7's synchronous-emit handling, which NOTIFY-18's "a bump re-runs the spike" does not name; that and a fail-closed `matchesSubscriber` invariant are routed to /context-constitution.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What (in hindsight)**: The fix closed the last notify body-`user_id` trust holes that feature 312 had deliberately left out (312 D-11). `StreamAlerts` and `AcknowledgeAlert` now take the owner only from the `x-user-id` header, and a missing header returns code 3. On `StreamAlerts` that reject is a synchronous `call.emit('error')` that runs before any subscriber is registered. `AcknowledgeAlert` is a single UPDATE limited to alerts the caller can see, and it returns code 5 for an id that is missing, not visible or malformed. The proto change only adds annotations, and no UI source changed. Before the fix, any caller could read other users' targeted alerts live, and could acknowledge (hide) any alert under any name, so `acknowledged_by` could not be trusted for audit (product-spec.md@a47de0e9:12-18). Launched 2026-12-01 via PR #1674 (context.md@a47de0e9:271-276).

**Why (irrecoverable rationale)**:
- **Not-visible and nonexistent ids both return NOT_FOUND (code 5).** This keeps `AcknowledgeAlert` from becoming "an existence oracle for other users' alerts" (product-spec.md@a47de0e9:62-66, FR-3).
- **The `ALERT_ID_RE` guard runs before SQL.** `alert_id` is a `UUID` column, so a malformed id would otherwise raise 22P02 and come back as code 13 instead of 5 (recon.md@a47de0e9:52,109).
- **The visibility check is a single UPDATE with an inline predicate, not SELECT-then-UPDATE.** A SELECT would add a second round-trip on notify's 1-connection direct pool and open a race window (debate.md@a47de0e9:36, R-3).
- **`(rowCount ?? 0) === 0` rather than `=== 0`.** The strict form fails open (`success:true`) when a driver or stub omits `rowCount`. The `?? 0` form copies the `unregisterPushSubscription` precedent and fails closed. For the same reason, acknowledge tests must use `capturingPool`, never `makePool`: `makePool` returns no `rowCount`, so it would hide the fail-open path (debate.md@a47de0e9:25,39 D-7/R-6; design.md@a47de0e9:108-109).
- **`matchesSubscriber` drops its `sub.userId &&` short-circuit even though the header reject makes an empty subscriber unreachable.** This is deliberate defense in depth: the predicate fails closed by itself (debate.md@a47de0e9:20 D-2; recon.md@a47de0e9:107). The existing empty-`userId` fixtures (`notifyServiceImpl.test.ts` ~:689-717) stay valid only because their alerts are untargeted, so they were left untouched (design.md@a47de0e9:81-82).
- **The reject emit has no try/catch.** grpc-js always provides `emit`. The only possible TypeError comes from legacy test mocks (debate.md@a47de0e9:27 D-9; design.md@a47de0e9:109).
- **The dead BFF body spread at `traderBff.ts:100` (`{...req, userId: claims.user_id}`) is intentional.** Root CLAUDE.md rule 3 says touch only what is required. Spec ruled that removing it is a reversal of D-5 and needs operator sign-off (design.md@a47de0e9:47; context.md@a47de0e9:82; implementation-spec.md@a47de0e9:167).
- **The e2e mock-backend `streamAlerts` was not changed.** It ignores the request and does no user filtering, so there is nothing to mirror. This settled the open question from product-spec review warning 3 (recon.md@a47de0e9:113; design.md@a47de0e9:48-49).
- **Accepted residual (D-4):** on a broadcast alert, a re-acknowledge overwrites `acknowledged_by` and `acknowledged_at` (last writer wins). The defect still counts as closed because the stored value is now always an authenticated caller who can see the alert. A COALESCE "first acknowledger wins" design was not adopted because `acknowledged` is one flag per alert, which `@AC-5 @feature-203` preserves (design.md@a47de0e9:90-96). The `notify/docs/context-constitution.md` NOTIFY-5 row cites "feature 378 D-4". This paragraph is the only surviving text of D-4.
- **Operator rulings:**
  - Standing design-gate authorization (session_01NpS3HUK8kHaucYF2BrRoae, 2026-11-30): "Auto approve, but it should address all warnings in the impl-spec review loop". Auto-approval applies when rounds ≥ 2, there is no Floor breach and no blocking objection. Every impl-spec review warning must be addressed, or recorded as an Open Thread with the reason (context.md@a47de0e9:30-33,42).
  - The execute plan was confirmed with directive `conditional` (context.md@a47de0e9:103).
  - The corrected C-16 promotion plan was operator-approved (context.md@a47de0e9:183-191).
  - No `@AC` was CHANGEd, so no C-16 CHANGE sign-off was needed (design.md@a47de0e9:141).

**Rejected alternatives & why**:
- `call.destroy(err)` or `call.end()` for the stream reject — lost because on grpc-js 1.14.7 `destroy()` sends no status and `end()` sends OK (debate.md@a47de0e9:34 R-1).
- A grpc-js server interceptor that enforces `x-user-id` — lost because it would also gate the intentionally ungated `EmitAlert` and the `MarkAlertRead` body fallback (NOTIFY-7). It would need an allowlist and has a larger blast radius (R-2, :35).
- SELECT-then-UPDATE acknowledge — lost because of two round-trips on the 1-connection pool plus a race window (R-3, :36).
- An `AND acknowledged = false` guard that returns code 5 — lost because it changes behavior beyond the spec and confuses "not visible" with "already acknowledged" (R-4, :37).
- Pre-emptively deferring the reject with `setImmediate`/`queueMicrotask` — lost as speculative under C-18. It was allowed only if the RED wire test failed, and that fallback was never needed (R-5, :38).
- A strict `rowCount === 0` check — fails open (R-6, :39).
- A third stream-call test helper — it would duplicate `metaCall`/`registerSubscriber` (R-7, :40).
- Adding a `metadata` option to `stalledCall` for the `@AC-2` unit test — lost because its hardcoded request and backpressure options do not fit, so the option would be speculative. An inline one-off call object was used instead (implementation-spec.md@a47de0e9:351-352).
- Removing or renumbering the proto fields — lost because it would be breaking and trigger the 2-owner + platform-lead gate. The change is annotation-only (product-spec.md@a47de0e9:95-101; debate.md@a47de0e9:23 D-5).

**Scars & gotchas (build-time)**:
- **A synchronous `call.emit('error', {code:3, details})` at stream open works on grpc-js 1.14.7.** The status arrives trailers-only, as `grpc-status: 3` and a percent-encoded `grpc-message` in the **response headers**, not in trailers. Wire tests must read headers first and fall back to trailers (context.md@a47de0e9:139; design.md@a47de0e9:69-70).
- **A missed stream fixture fails confusingly.** Once the handler changes, an un-migrated `streamAlerts` mock (no `metadata`, no `emit`) fails with `TypeError: call.emit is not a function`, not code 3. The raw-http2 backpressure test without the header fails differently: it hangs until a 5 s `until(subscribers.size===1)` timeout. Both are signs of a missed call site, not handler bugs (implementation-spec.md@a47de0e9:313-314; debate.md@a47de0e9:53-54 O-7/O-8).
- **`metaCall` is a hoisted function declaration,** so `registerSubscriber` (~:328) can spread it before its declaration (~:538). It is file-local, so `webhookWorker.test.ts` repeats the metadata shape inline. That is justified under C-13 as a single-consumer transport stub (implementation-spec.md@a47de0e9:319,330-332).
- **Codegen in a detached batch worktree hit three problems:**
  - `buf breaking --against …#branch=` fails with "couldn't find remote ref"; `#ref=refs/remotes/origin/feature/<slug>` works.
  - `buf-gen.sh`'s final `tsc` stage exits 2 (11× TS2307, 913× TS2580) because there is no `gen/ts/node_modules`, but it still emits `dist/`.
  - The UI and notify consumer checks resolved the **main checkout's** stubs through the linked `node_modules`, so they never typechecked the regenerated stubs. This was accepted because `tsc` never errors on `@deprecated` and neither eslintrc enables a deprecation rule. CI `proto-freshness` was the real gate.

  The Docker daemon was not running, so codegen was done host-native. A baseline regen before the edit was byte-identical to the committed stubs, which proved the toolchain (implementation-spec.md@a47de0e9:511-525; context.md@a47de0e9:108,117).
- **The scenario-promoter read the stale triage-era `acceptance.feature` on main-dev.** The plan had to be rebuilt by hand from the feature branch and operator-approved (context.md@a47de0e9:185-191).
- **Step 6 Verification reported `exit=1` even though it passed,** because the last line was a `grep -c` with an expected count of 0 (context.md@a47de0e9:178).

**Permanent deviations (shipped contradicts design)**:
- design said reuse `registerSubscriber` at `:730`/`:784` → shipped those sites (plus `:753` and `stalledCall`) spread `...metaCall(...)` → because they need a custom request, a throwing `write`, a cancel-capturing `on` or a dispatching `emit`, so they cannot call the helper as is (design.md@a47de0e9:64-66; context.md@a47de0e9:70).
- design §4 said "no UI change" and planned no UI test → shipped a characterization vitest in `traderBff.test.ts` pinning that the BFF forwards `x-user-id` → because after the fix that header is the stream's only identity and no test pinned it (C-14). UI source is still unchanged (context.md@a47de0e9:71).
- design §5 doc list left out root PLAT-11 → shipped removes "notify `StreamAlerts/Acknowledge`" from the PLAT-11 list of live body-`user_id` readers → because the fix made that claim stale (context.md@a47de0e9:73).
- design's Constitution list cited `F-01`/`F-06`/`F-07` with meanings that do not exist (in `docs/sdd/constitution.md`, F-01 is the migration rule, F-06 the DB budget, F-07 hardcoded config) → the spec cites F-04, F-05 and C-08/P-06 instead (design.md@a47de0e9:130-133; context.md@a47de0e9:76).
- design said run `pnpm lint`/`tsc` against the regenerated stubs → shipped checks ran against the main-checkout stubs (see Scars) → CI was the authoritative check.

**Cross-feature signal (visible only post-launch)**:
- This finishes the PLAT-11 notify cleanup that 312 split off (312 D-11). Defect report 2026-11-20 → launched 2026-12-01. `MarkAlertRead` (NOTIFY-7) is now the **only** body-`userId` fallback left in notify, and neither 312 nor 378 filed it (312 context.md:43,50).
- 312's ordering rule (insights.md:4990: put the proto deprecation after the reader removals) is specific to Go and staticcheck SA1019. Here the proto went first with no issue, because no TS eslint config enables a deprecation rule.
- The scenario-promoter stale-main-dev failure recurred (the third bug feature after 252/359).

**Deferred follow-ons**:
- `MarkAlertRead` body `userId` fallback — unfiled (product-spec.md@a47de0e9:115 out of scope).
- Removing the deprecated `StreamAlertsRequest.user_id`/`AcknowledgeAlertRequest.user_id` fields (breaking-proto gate) and the dead `traderBff.ts:100` spread. Removing the spread needs operator sign-off (D-5).
- notify has no live-DB test harness. The visibility predicate and the "changes nothing" guarantee are proven only by SQL text and `rowCount` against stub pools (O-3; context.md@a47de0e9:98). This was out of scope under C-18.

#### Unresolved operational follow-ups

**Substantive**
- **Unverified live behaviour.** product-spec acceptance includes "affected service(s) smoke-tested on dev" (product-spec.md@a47de0e9:110-111). No session records a dev smoke test, a live `/trader` stream check, or a live `AcknowledgeAlert` against a real DB. The evidence is unit tests, raw-http2 tests and CI only.
- **O-3 stays open.** No test has run the acknowledge predicate UPDATE against Postgres.
- **grpc-js version dependency.** The open-time reject depends on grpc-js 1.14.7's synchronous-emit handling. NOTIFY-18's "a grpc-js bump re-runs the spike" covers only eviction. The raw-http2 test would catch a regression in CI, but no invariant names this path (see Runtime-invariant discoveries).
- **Pointers into the report that will dangle after pruning:**
  - `services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature:7`
  - `docs/roadmap/features/378-fix-notify-streamalerts-and/acceptance.feature:2`
  - `feature.md:5,18`

  All four cite `docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md`. The pruning note must give the `git show a47de0e9:` path.

**Low-weight**
- `feature.md:30-35` links the pruned product-spec, recon, debate, design and implementation-spec. `feature.md:56` "Next Action" is stale (still says to run the impl-spec review).
- NOTIFY-5 cites "feature 378 D-4", which lives in the pruned debate.md. Its content is preserved above.
- `check-config-wiring --final` printed two pre-existing `REPORTED:` readers-disagree lines in analysis/trading. They are unfiled and are the same ones 312 recorded (context.md@a47de0e9:179).
- Recon scenario coverage gaps: `platform.feature` lines 796-2951 were only keyword-scanned, and `webhook-fanout-callback.feature`/`notify-external-fanout.feature` were never opened (recon.md@a47de0e9:84-86).

#### Ledger candidates
### insights.md
- [NEW] design
  - Pattern: An owner-scoped mutation is one UPDATE carrying the read path's visibility predicate (`… AND (target_user_id = $1 OR target_user_id IS NULL)`). It runs after a regex guard on a UUID id and treats `(rowCount ?? 0) === 0` as NOT_FOUND. This gives existence-hiding with no SELECT race, and fails closed if a driver or stub omits `rowCount`. Prove it with a capturing pool (SQL text plus params[0] = header), plus a stub with no `rowCount` that must return code 5. Never use a mock pool that lacks `rowCount`.
  - Evidence: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts#acknowledgeAlert`; `notifyServiceImpl.test.ts` `describe('acknowledgeAlert (feature 378)')`; `docs/roadmap/features/378-fix-notify-streamalerts-and/debate.md@a47de0e9:21,25,36,39` (D-3, D-7, R-3, R-6).
  - Rule it implies: An owner-scoped write tests `(rowCount ?? 0)`, and its tests include a pool stub without `rowCount`. Complements insights.md:1868 (uniform-deny).
- [NEW] ordering
  - Pattern: Put the proto `[deprecated = true]` step first when consumers are TS packages with no deprecation lint rule. The consumer lint and typecheck then run before any behavior change. insights.md:4990's "deprecate after reader removal" applies when staticcheck SA1019 (Go) is in play.
  - Evidence: `docs/roadmap/features/378-fix-notify-streamalerts-and/implementation-spec.md@a47de0e9:18-21,525`; context.md@a47de0e9:125.
  - Rule it implies: Choose proto-deprecation order from the consumer linters' config (SA1019 yes or no), not by habit.
- [DUP:insights.md:5024] design — pinning grpc-js wire behaviour with a real-library raw-http2 test, which arbitrates the RED before the handler is written.
- [DUP:insights.md:1876] reuse — `buf breaking` uses `#ref=` when `#branch=` cannot resolve (here a detached worktree).

### fails.md
- [NEW] header
  - Mistake: The stream owner predicate was `if (sub.userId && alert.targetUserId && alert.targetUserId !== sub.userId) return false`. The truthiness short-circuit treats an empty subscriber id as match-all, so an empty body `user_id` subscribed to every user's targeted alerts. The `!= caller` grep from fails.md:4351 does not find this form.
  - Evidence: `git show a47de0e9:docs/reports/2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect.md` § Evidence; `docs/roadmap/features/378-fix-notify-streamalerts-and/debate.md@a47de0e9:20` (D-2).
  - Rule it implies: Audit owner predicates for `x && …` guards on the identity operand as well as `!=` comparisons. An empty identity must fail closed inside the predicate itself. Extends fails.md:4351 and :2781.
- [NEW] assumption (low weight, first recorded instance)
  - Mistake: design.md's "Constitution Rules Touched" cited F-01/F-06/F-07 with meanings that do not match `docs/sdd/constitution.md`. Only the spec writer caught it.
  - Evidence: `design.md@a47de0e9:130-133`; `context.md@a47de0e9:76`.
  - Rule it implies: The design gate checks each cited Constitution ID's text against the constitution file before approval.
- [DUP:fails.md:4237] assumption — the scenario-promoter read the stale main-dev `acceptance.feature`, and a corrected plan was needed (third recurrence).
- [DUP:fails.md:4161] assumption — in a batch worktree, linked `node_modules` resolves `@xstockstrat/proto` to the main checkout's stubs, so consumer checks never saw the regenerated stubs.
- [DUP:fails.md:4166] assumption — a Verification block's last-line `grep -c` with an expected 0 makes a passing block exit 1.
- [DUP:fails.md:3217] assumption — the handler change and the test call-site migration were correctly landed as one unit (Steps 3+4), which follows that rule.
- [DUP:fails.md:3979] assumption — the grpc-js teardown call was chosen from source plus a wire test, not from its name.

#### Reports
- `2026-11-20-notify-streamalerts-acknowledgealert-body-user-id-defect` (triaged, `ref: feature:378-fix-notify-streamalerts-and`).
  - Generalizable lesson: the truthiness-short-circuit owner predicate, recorded once as the fails.md [NEW] header candidate above.
  - Everything else is DUP: header-only must reject missing identity (fails.md:2781); empty-equals-empty owner check (fails.md:4351); the PLAT-11 class.
  - The 312 D-11 split itself is already recorded in 312's archive (312 context.md:27,50).

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- NOTIFY-18 (extend) or a new NOTIFY-*: the open-time `StreamAlerts` reject also depends on grpc-js 1.14.7. A synchronous `emit('error')` before `subscribers.set` produces a trailers-only status, with grpc-status in the response headers. "A bump re-runs the spike" should name this path too. It is pinned by the raw-http2 no-header test.
- NOTIFY-* (or a NOTIFY-5 Evidence note): `matchesSubscriber` must stay fail-closed for an empty `sub.userId`. The existing empty-`userId` predicate fixtures pass only because their alerts are untargeted, so restoring a `sub.userId &&` guard would not turn them red. Only the feature-378 invariant test would.
- UI-* finding (low): `traderBff.ts:100` still spreads the deprecated body `userId`. It is dead but intentionally kept (378 D-5), and removing it needs operator sign-off.

#### Excluded
- FR-1..FR-6, problem statement, repro, Out of Scope → product-spec / durable suite / git history.
- The six numbered steps, Files lists, Verification blocks, line anchors (`:169`, `:174`, `:180`, `:196`, `:399`, …) and the line-offset re-spec (`:16`→`:17`, etc.) → git history and the shipped code.
- Proto field numbers and the deprecation comment text → `packages/proto/notify/v1/notify.proto`.
- Handler mechanics (header read form, error codes and messages, SQL text), and the NOTIFY-5/NOTIFY-7 wording, CLAUDE.md:32-33 and the PLAT-11 edit → shipped code and docs.
- Test inventory (`metaCall` count 22→35, 436 tests, 91.28% coverage, RED failure list) → test files and CI.
- The PRESERVE/EXTEND business-rule list → durable suites.
- Status timeline and overlap findings → feature.md.
- Tooling versions (buf 1.72.0, plugin pins) → `Dockerfile.codegen` and the root CLAUDE.md table.

#### Scenario promotion plan
Source: `docs/roadmap/features/378-fix-notify-streamalerts-and/acceptance.feature` has 6 `@AC` tag lines (:4, :14, :20, :27, :35, :42).
- AC-1 — DUP @feature-378 (`services/xstockstrat-notify/acceptance/fix-notify-streamalerts-and.feature:9`)
- AC-2 — DUP @feature-378 (same file:19)
- AC-3 — DUP @feature-378 (:25)
- AC-4 — DUP @feature-378 (:32)
- AC-5 — DUP @feature-378 (:40)
- AC-6 — DUP @feature-378 (:47)

The scenario text matches the source exactly apart from the appended tag. NEW: 0. STALE: 0. Header note: the durable suite's line 1 correctly cites the feature dir, but its Feature description (:7) cites the defect report, which will dangle once the report is pruned. Fixing it is a C-16 suite edit and is left for a human.

#### Self-verify
I re-read product-spec, recon, debate, design and implementation-spec (all @a47de0e9) against this synthesis. Verdict: **complete**. All D-1..D-9, R-1..R-7, the non-R rejections (design.md:108-110) and O-1..O-9 are captured or recoverable from tests and docs. Borderline items:
- **Captured:** recon's scenario-coverage gaps (recon.md:84-86) are now under Low-weight follow-ups.
- **Borderline, not added:**
  - The proto unit is independent of the handler because the handler reads `call.request` through the runtime object, not the deprecated field's type (implementation-spec.md:90). This follows from the code.
  - The C-13 "inline literals, no fixture module" verdict (implementation-spec.md:392-393) can be read in the test file.
  - The xstockstrat-ui lint warning count matched between the RED and GREEN runs (context.md:157). No reasoning attached.
  - Existing Playwright coverage goes through `mock-backend.ts:714`, which ignores the request (implementation-spec.md:442-444). This is the D-5 rationale above.
- **Nothing irrecoverable remains only in the doomed files.**
#### Verify round 1 folds
- Precision on D-4: the record says only that COALESCE was not adopted; the per-alert single `acknowledged` flag (`@AC-5 @feature-203`, PRESERVE) is the cited context, not a stated cause (design.md@a47de0e9:92-96; debate.md@a47de0e9:22).
- Caveat on the proto-first ordering insight: the local consumer lint and typecheck resolved the main checkout's stubs, not the regenerated ones (implementation-spec.md@a47de0e9:525; context.md@a47de0e9:130; fails.md:4161), so proto-first was never really exercised locally. It was safe because no TS consumer enables a deprecation lint rule and `tsc` does not error on `@deprecated`; CI `proto-freshness` was the real gate. Proto-first was also chosen partly because the handler reads `call.request` through the runtime object (implementation-spec.md@a47de0e9:90). Read the "proto went first with no issue" cross-feature line with this caveat.
