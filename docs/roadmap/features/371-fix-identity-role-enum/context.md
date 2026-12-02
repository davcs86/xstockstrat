# Context: fix-identity-role-enum  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (2), fails.md (1) — see the 2026-12-02 entries keyed `fix-identity-role-enum`.
**Scenario promotion (C-16)**: All 8 `@AC-*` were already promoted verbatim to the identity, agent and UI suites. No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/371-fix-identity-role-enum/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-29-identity-role-enum-stringenums-mismatch-defect` (`git show a47de0e9:docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md`).
**Open threads**: Audit prod and staging identity.users for roles = '{}' or unexpected {trader} written before the 2026-11-30 fix (no repair was planned), and record the owner-run staging acceptance. The three durable suites' line 3, IDENTITY-9's "feature 371 D-14" and ledger fails.md:4287 / insights.md:4904 point at the pruned report or deleted debate.md; widening PLAT-F1 to the wire side is routed to /context-constitution.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

Sources: I read the working-tree copies of all 9 feature files plus the defect report and its `.status` sidecar. I had no Bash, so I could not run `git show origin/main-dev:` to confirm they match main-dev byte for byte. The tree held every expected file, and status.md says `launched`. Doomed files are cited `<file>@a47de0e9:<line>`, as you asked.

**What (in hindsight)**: Identity's hand-written role maps were keyed on numbers, but its grpc-js codec is ts-proto with `stringEnums=true`. So every outbound `Role` was encoded as `-1` and every inbound role was dropped. Three live breaks followed: agent SSO returned 503 (`Role.Name(-1)` → `ValueError`); `SetUserRoles` wiped roles to `'{}'` in **production**; `CreateUser` always stored `['trader']`. The bug also silently broke `/config-ui` (protobuf-es decoded the roles as `[-1,-1]`) and the agent admin tools (empty roles) (context.md 2026-11-29 round 3; Step 8). The shipped fix re-keys identity's maps on the generated ts-proto `Role` members and proves them byte-for-byte against goldens from an independent encoder. The agent now fails closed on unknown role numbers and keeps the SSO traceback.

**Why (irrecoverable rationale incl. operator rulings)**:
- **Severity and track (owner, 2026-11-29):** SEV-3 on Track C, not a hotfix, even though the `SetUserRoles` role wipe was live in prod. The basis: prod runs `auth.mode` `local`, so only the user-management half was live there (context.md 2026-11-29 /sdd-triage; product-spec@a47de0e9:19-21). Design depth was **full** because ≥2 services were affected, and the owner chose it.
- **Owner rulings on scope:** fix both directions in identity in this one feature. The agent drops an unknown role number (fail closed) with one WARNING per distinct value per process. The owner runs the staging verification (context.md "Decisions (owner, 2026-11-29)").
- **Owner ruling on C-14 (round 3, closes O-11):** the `/config-ui` users page and the agent `manage_user`/`list_users`/`get_user` tools get **test-kind contract-pin steps**, not service steps. The owner explicitly refused a sign-off with no step for these surfaces (context.md gate after round 2). The pins pass from the start by construction; the real RED is identity's serializer assertion against the same goldens (debate@a47de0e9:40 D-20).
- **Owner ruling on petition P-1 (round 4):** D-8 (identity AC-2/3/4 over a live insecure `grpc.Server`) was replaced by D-26 (generated service-definition codec only). The reason: D-16 duplicated D-8's assertions, an overlap no round had examined (C-18). It is sound because `responseSerialize`/`requestDeserialize` are the exact pair grpc-js registers (`@grpc/grpc-js/src/server.ts:517-518`), and identity has no interceptors (`src/index.ts:44-48`). Inside this feature, "over the wire" in AC-1/3/4 **means this codec** (debate@a47de0e9:46,92; design@a47de0e9:38-44).
- **Why the codec-only test still meets ledger insights.md:1923 ("needs a live transport"):** that rule targets tests that build the proto message in-process. Here the handler's real callback output goes into the real generated serializer, so the decoder sees real bytes, not hand-built objects (O-16, debate@a47de0e9:83).
- **Why the goldens come from an independent encoder** (Python `identity_pb2`, never identity's own ts-proto): a golden produced by the code under test cannot catch that code's mistakes. O-15 caught the AC-4 bytes coming from identity's own `CreateUserRequest.encode`, so they were re-derived in Python (debate@a47de0e9:82).
- **Why `Map`, not `Object.hasOwn`:** identity's tsconfig has `lib: ES2020`. A plain-object map also returned a prototype member for `'constructor'`, which leaked `-1` (D-9, O-5; debate@a47de0e9:29,72).
- **Zero surviving roles stay a cached OK with scope 0 for 60 s, not a 403** (D-5). Recon flagged this as "fail-closed but undecided UX" (recon@a47de0e9:79). The settled reason is that dropping roles only narrows access (`scopes.py:39-54`). The UX question itself was never decided, only left as it was.
- **The WARN uses the private `sso_mode._log_once`, deliberately** (D-11). A local seen-set would duplicate `_log_once`'s state and need a second autouse reset (R-2). `/sdd-review impl-spec` raised this as a C-18 warning, and it was accepted (context.md impl-spec review).
- **Exception messages are kept in the traceback** at the owner's request. FR-4 was narrowed to a code-path guarantee (no call in the `try` raises with a token or claim value) rather than sanitizing messages (D-12; R-4/R-6).

**Rejected alternatives & why**:
- R-1: change ts-proto codegen (`stringEnums=false`) or move identity to protobuf-es — lost to an owner decision; the blast radius covers every TS enum consumer on the platform (debate@a47de0e9:53).
- R-2: a local seen-set in `client.py` — duplicates `_log_once` plus its reset hook (`tests/conftest.py:171`) (debate@a47de0e9:54).
- R-3: AC-1 over a real mTLS socket — the codec already proves it. A socket would need `mintPki`/`mintLeaf` pulled out of the file-local `mtls.test.ts:38-60`, plus openssl. O-4 corrected the first stated reason ("adds PKI"), which was wrong (debate@a47de0e9:55,71).
- R-4/R-6: a traceback without messages, or sanitized messages / a sentinel-in-`str(e)` test — gives up diagnosability the owner asked for, with no leak path shown; the sentinel variant "can only fail by construction" (debate@a47de0e9:56-57).
- R-5: emit the WARN in `sso_auth._resolve` — changes `resolve_external_identity`'s return shape; the owner chose the minimal diff (debate@a47de0e9:61).
- R-7: surface tests that consume live identity output — couples services or needs TS to run from Python; the shared golden is the contract (debate@a47de0e9:58).
- R-8: a service step on the UI — nothing in the UI changes (protobuf-es `Role` is numeric) (debate@a47de0e9:59).
- R-9: a platform-wide lint for numeric-keyed enum maps — the other `Record<number,` hits are correct numeric maps (e.g. `configServiceImpl.ts:41,82-86`, `alertShared.ts:9,16`). The real blind spot is untyped `call: any` handlers, which no lint sees (debate@a47de0e9:60, D-25).
- D-8 → D-26: the live `grpc.Server` socket for AC-2/3/4 was settled and later superseded (see Why).

**Scars & gotchas (build-time, from execute sessions)**:
- protobuf-es v2 decodes identity's bad bytes as `[-1,-1]` and does not drop them. The orchestrator probe found `/config-ui` broken on the wire as well; nobody had noticed (context.md gate after round 3).
- Re-pointing to the superset `USER_ROW` (`u1`/`u@example.com`) would re-point two unrelated asserts (caught at /sdd-spec and pre-listed in Step 1, so nothing broke at build time):, `identityServiceImpl.test.ts:1210` (email) and `:1412` (target_user_id). Centralizing a fixture silently changes values in old tests (context.md sdd-spec).
- Numeric request fixtures masked the bug: a numeric `roles: [2]` maps to undefined and falls back to `['trader']`, so the tests stayed green (O-13, debate@a47de0e9:80).
- Step 3's spec text ("a numeric map…") failed its own Verification grep (`grep "numeric"` expects no output), so the wording became "number-keyed". Spec verification greps can contradict the spec's prose (implementation-spec@a47de0e9:738-741).
- `identityServiceImpl.ts` was already prettier-nonconformant at the base commit and was left as is. Identity lint has a 319-warning baseline; a typed `implWith` helper replaced six `pool as any` to stay at it (context.md Step 1).
- The local fetch refspec tracks only main-dev, so the feature branch had to be fetched into an explicit remote-tracking ref (context.md sdd-spec 05:40Z).
- Local node was v22.23.5 against the pin 24; CI runs 24 (context.md sdd-execute tooling).

**Permanent deviations (shipped contradicts design)**:
- design.md said EXTEND `@AC-2`/`@AC-4 @feature-043` in identity `acceptance/user-management-ui.feature`, and the spec planned new suites in identity and agent only (design@a47de0e9:103-104; implementation-spec@a47de0e9:92-94). What shipped: `@feature-043` suites untouched, plus three new `fix-identity-role-enum.feature` suites (identity AC-1..4, agent AC-5/6/8, **ui** AC-7), all tagged `@feature-371`. The integration session's reason: "no duplicate behaviour". It does not say why EXTEND was dropped beyond that (context.md 2026-11-29 integration).
- Otherwise none: all 10 steps logged "Deviations: none", apart from the Step 3 wording fix above.

**Cross-feature signal**:
- This is the fifth recurrence of PLAT-F1 (077, 078, notify PR #698, 316, 371). The module constitution itself (IDENTITY-9) stated the false premise "numeric" (already recorded at fails.md:4285).
- Ledger insights.md:1923 ("decode contracts need a live transport") is refined here: a generated service-definition codec with no interceptors is sufficient (O-16/D-26). See the NEW insight below.
- Overlaps resolved by rebase only: 370 (merged, `2d80213`), 324 and 357 (`ci.yml`, different hunks), 322 (agent `client.py`/`test_client.py`), 331 (agent CLAUDE.md) (context.md impl-spec review).

**Deferred follow-ons**:
- The `set-auth-mode` `IndeterminateDatatype` bug was out of scope (product-spec@a47de0e9:71). It appears to have become 372 `fix-set-auth-mode-untyped-param` (insights.md:4907).
- The agent's legacy JWT log at `app/auth.py:101` is a sibling that logs type and message. It was left alone (recon@a47de0e9:81; implementation-spec@a47de0e9:580).
- The stale `~L` refs in IDENTITY-1..4/6 were deliberately left out of scope (D-23, debate@a47de0e9:43).
- Golden brittleness on ts-proto/protobuf upgrades: a byte diff must be re-derived with the recorded `encoder` command before any code change. This lives in the vector file's `_comment` (design@a47de0e9:80).

**Failure post-mortem**: n/a (launched).

#### Unresolved operational follow-ups

Substantive:
1. **Owner-run staging acceptance has no recorded result.** Two checks were planned: the Claude.ai connector `xstockstrat-staging-mcp-claude` connects and `list_strategies` returns, and `/config-ui` shows the correct roles. context.md ends with "Next: … owner-run staging acceptance after deploy" and has no later entry. That also leaves homelab-edge P2 Task 6 (which this bug blocked) unconfirmed (context.md:164; product-spec@a47de0e9:64-66).
2. **No repair of production role data was planned or recorded.** Before 2026-11-30, `SetUserRoles` in prod wrote `'{}'` for any target that was not the last active admin, and `CreateUser` stored `['trader']` whatever was requested. The fix does not repair rows. The audit payload also went through the broken `rolesToStrings`, so the requested roles are probably unrecoverable from the ledger audit (that is my inference; nothing records it). The operator should check prod (and staging) `identity.users` for `roles = '{}'` or unexpected `{trader}`.
3. **Dangling pointers into doomed files and the report:**
   - `docs/roadmap/ledger/fails.md:4287` cites `371-fix-identity-role-enum/debate.md D-1, D-15, D-26` and the defect report.
   - `docs/roadmap/ledger/insights.md:4904` cites `debate.md D-22`.
   - `services/xstockstrat-identity/docs/context-constitution.md:22` (IDENTITY-9) cites "feature 371 D-14". The consequence text is inline, so only the anchor dangles.
   - Line 3 of each durable suite (`services/xstockstrat-{identity,agent,ui}/acceptance/fix-identity-role-enum.feature`) says "Regression guard for docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.md".
   - Fix: re-pin the ledger cites to `@a47de0e9`, and point the `.feature` and IDENTITY-9 references at feature 371's context.md (or `@a47de0e9`).

Low-weight:
- feature.md "Next Action" is stale (still says `/sdd-review … impl-spec`), and the Status History table has a blank line before the `launched` row, which breaks the markdown table (feature.md:23-24, 58-60).
- The defect sidecar is still `triaged` and is meant to be resolved by the archiver (context.md:157).

#### Ledger candidates
### insights.md
- [DUP:insights.md:4902] design — goldens from Python and ts-proto/protobuf-es only match byte for byte with non-empty repeated fields and whole-second Timestamps; record the encoder command.
- [NEW] design
  - Pattern: For a Node grpc-js service with no server interceptors, the generated service definition's `responseSerialize`/`requestDeserialize`, fed the handler's real callback output, is the exact codec grpc-js runs. It gives a decode/encode contract test the same proof as a live transport, without sockets or PKI. This refines insights.md:1923, which says a live transport is needed.
  - Evidence: `371-fix-identity-role-enum/debate.md@a47de0e9:46` (D-26), `:83` (O-16), `:92` (P-1); `@grpc/grpc-js/src/server.ts:517-518`; `services/xstockstrat-identity/src/__tests__/roleWire.test.ts`.
  - Rule it implies: Use a live socket only when interceptors or transport behaviour are in scope; otherwise assert through the generated service-definition codec, and state that equivalence in the design. Note: fails.md:4288's rule already prescribes the mechanism but not this reasoning, so this is borderline; drop it if you see it as covered.
- [NEW] ordering
  - Pattern: When only the producer of a cross-service wire contract changes, each consumer surface gets a test-kind contract pin against one shared golden file (`scripts/testdata/*-vectors.json`). The pin passes from the start (`N/A-escape`), and the producer's serializer step against the same golden carries the RED. That covers C-14 without UI or agent code changes. A mutation run against the old bytes is supplementary evidence only.
  - Evidence: `debate.md@a47de0e9:40` (D-20), `:37-38` (D-17/D-18); context.md Steps 8–9 (owner C-14 decision, gate after round 3).
  - Rule it implies: For consumer surfaces that need no code change, pin each one to the shared golden and name the producer step as the RED. Verification must show the pinned cases executed (P-06).

### fails.md
- [DUP:fails.md:4285] assumption — PLAT-F1's fifth recurrence; numeric-keyed maps; IDENTITY-9 asserted "numeric"; numeric fixtures bypassed the codec.
- (The report's lesson on silently tolerant consumers is listed once, under ## Reports.)

#### Reports
### Report lessons — 2026-11-29-identity-role-enum-stringenums-mismatch-defect.md (triaged, ref: feature:371-fix-identity-role-enum)
- fails.md — [NEW] assumption
  - Mistake: The producer's encoding bug lived on `main` with prod `SetUserRoles` wiping roles. Nobody noticed until a staging SSO cutover used a strict decoder (Python `Role.Name`), because every other consumer tolerated the bad value silently: agent `_project_user` dropped unknown numbers, `/config-ui` protobuf-es decoded `-1` without error, and identity's unit tests called the impl with numbers. The signal missed earlier: a role write that read back empty in `/config-ui`, and no consumer ever logging an unknown enum value.
  - Evidence: defect report § Observed (the "drop them silently" bullet); context.md 2026-11-29 gate after round 3 (protobuf-es `[-1,-1]`); Step 8 mutation (bytes from commit `bec844e` → roles `[]`).
  - Rule it implies: A consumer that drops or tolerates an unknown enum value on a security- or permission-bearing field logs it once per value (as the agent's Resolve now does). A silent drop hides producer encoding bugs. Borderline overlap with fails.md:4285, which covers the bypassing tests but not the silent consumers.
- Excluded: observed behaviour, repro hex, `path:line` evidence and root cause. They are recoverable from the fix (PR #1644 / main `f2ec333`), the durable `@feature-371` suites and fails.md:4285.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- An IDENTITY candidate, or an extension of PLAT-F1: "A constitution claim about an enum's runtime form cites the codegen option (`packages/proto/buf.gen.yaml` `stringEnums`), not the `.proto`." This is currently only a rule in fails.md:4288. PLAT-F1 is about the DB boundary; the wire-side half (ts-proto `roleToNumber` encodes a non-member as `-1`; protobuf-es and Python surface or raise on `-1`) is in IDENTITY-9 only. Consider widening PLAT-F1 to cover the wire too.
- A PLAT candidate: the agent's per-value once-WARN convention (`sso_mode._log_once`) as the platform pattern for unknown enum values from another service. The agent `_project_user` still drops silently (D-13, client.py:1772), a recorded divergence.

#### Scenario promotion plan
Source `acceptance.feature` has **8** `@AC` tag lines (AC-1..AC-8).
- DUP (already promoted verbatim, tagged `@feature-371`):
  - AC-1, AC-2, AC-3, AC-4 → `services/xstockstrat-identity/acceptance/fix-identity-role-enum.feature:5,12,18,24`
  - AC-5, AC-6, AC-8 → `services/xstockstrat-agent/acceptance/fix-identity-role-enum.feature:5,18,25`
  - AC-7 → `services/xstockstrat-ui/acceptance/fix-identity-role-enum.feature:5`
- NEW: none. STALE: none. The scenario text is identical to the source. The only staleness is the dangling report path in line 3 of each suite (see follow-up 3).

#### Excluded (proof the filter was applied)
- FR-1..FR-4 and the AC text → the durable `@feature-371` suites and the code.
- The 10 numbered steps, file lists and verification commands → git history (PR #1644) and the code (`roleWire.test.ts`, `roleLabels.test.ts`, `tests/test_client.py`, `test_sso_auth.py`).
- Golden hex values, the encoder command and the empty-field caveat → `scripts/testdata/identity-role-wire-vectors.json` (`_comment`, `encoder`).
- The Map-keyed helper design and unknown → `ROLE_UNSPECIFIED` → IDENTITY-9 and `identityServiceImpl.ts`.
- The D-14 consequence → IDENTITY-9 text.
- The D-13 divergence → `client.py:1772` comment.
- WARN/ERROR log texts → agent CLAUDE.md § SSO / § Observability.
- The Business Rules PRESERVE list → the durable suites (unchanged).
- Recon codebase map and line numbers → the code.
- Constitution-rules-touched checklist, reviewer snapshot and status timeline → feature.md / status.md.
- Coverage percentages and test counts → CI history.

Files read (absolute):
- /home/user/xstockstrat/docs/roadmap/features/371-fix-identity-role-enum/{context.md,design.md,debate.md,recon.md,product-spec.md,implementation-spec.md,acceptance.feature,feature.md,status.md}
- /home/user/xstockstrat/docs/reports/2026-11-29-identity-role-enum-stringenums-mismatch-defect.{md,status}
- /home/user/xstockstrat/docs/roadmap/ledger/insights.md, /home/user/xstockstrat/docs/roadmap/ledger/fails.md
- /home/user/xstockstrat/services/xstockstrat-{identity,agent,ui}/acceptance/fix-identity-role-enum.feature

#### Verify round 1 folds
- **Why FR-4 covers traceback text, not just messages**: the agent's OTel `LoggingHandler` exports `exc_info` as `exception.stacktrace` to Grafana (`services/xstockstrat-agent/app/telemetry.py:200-208`), and recon flagged chained JWT-decode exceptions as a leak vector (recon.md@a47de0e9:32,78; implementation-spec.md@a47de0e9:567).
- **D-2 × D-4 interplay**: identity encodes an unrecognized stored role string as 0 ("never dropped", design.md@a47de0e9:23-24); the agent drops unknown numbers including 0 (D-4), so such a user produces a "Dropped unknown role number 0" WARN on SSO resolve. Why identity emits 0 rather than dropping was never written (D-2 cites only `roleLabels.ts:7,16-18`).
- C-10 sibling sweep: `Role` is identity's only enum and `TokenClaims.roles` is `repeated string`, so JWT/OAuth token paths were deliberately untouched (recon.md@a47de0e9:25; design.md@a47de0e9:89).
- D-24 doc audit: `mcp-tools.md:1867-1884`, `authelia-sso-cutover.md:145`, agent `docs/oauth.md:42-44` were checked and left as accurate. D-25: feature 075 is recorded as PLAT-F1's sibling casing class, not a recurrence (debate.md@a47de0e9:44-45).
- Ledger entries insights.md:4904 and fails.md:4287 cite 371 debate.md/the defect report by bare path; the ledger is append-only, so they resolve via `git show a47de0e9:<path>` and this Archive Synthesis.
