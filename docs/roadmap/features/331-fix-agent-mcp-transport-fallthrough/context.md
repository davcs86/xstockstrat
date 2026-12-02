# Context: fix-agent-mcp-transport-fallthrough  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (0), fails.md (2) — see the 2026-12-02 entries keyed `fix-agent-mcp-transport-fallthrough`.
**Scenario promotion (C-16)**: All `@AC-*` were already promoted (services/xstockstrat-agent/acceptance/fix-agent-mcp-transport-fallthrough.feature); the 079 AC-4 reversal had no durable suite to supersede. No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/331-fix-agent-mcp-transport-fallthrough/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-10-19-agent-mcp-transport-stdio-fallthrough-defect` (`git show a47de0e9:docs/reports/2026-10-19-agent-mcp-transport-stdio-fallthrough-defect.md`).
**Open threads**: The agent DO health_check stays out of scope by operator decision (2026-12-01) and is tracked only in prose; the bad-value supervisord behaviour and DO's handling of a never-opened HTTP port were never observed. The AGENT MCP_TRANSPORT fail-closed invariant and the subprocess-harness gen-path trap are routed to /context-constitution.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

**What**: The agent's resolve_transport() no longer falls through to stdio: unset MCP_TRANSPORT → http, only an explicit `stdio` starts stdio, the `sse` alias still maps to http, any other value (incl. "") raises RuntimeError before either runner is built. Shipped #1661 (b758e2e), promoted in #1674 (095a9424). Dev smoke 2026-11-30 confirmed one clean http start on :9000 with no supervisord restart loop. The loud-failure gap is only partly closed: a bad value now fails to start under supervisord inside a container that stays up (restart behaviour asserted in recon, not observed), and there is still no DO health_check (design.md@a47de0e9:122-124).

**Why (irrecoverable)**:
- Track B became Track C by operator decision 2026-11-10: the report said a config-only fix was possible (keep MCP_TRANSPORT=http in every deploy spec — all four already did — and add a health check); the operator ruled an unset or mistyped value must fail closed in code, not rely on the deploy-spec env var (product-spec.md@a47de0e9:46).
- Posture came from the operator, not the debate: unset → http, stdio → stdio, anything else → non-zero exit; DO health_check ruled out of scope. Deliberately reverses feature 079 AC-4 (whose stdio fall-through was itself a deliberate accepted AC).
- The 079 AC-4 reversal is sign-off-only: product-spec OQ1 told /sdd-design to "mark the promoted scenario superseded", but 079 was archived with specs pruned and never had an acceptance.feature, so no durable suite was edited; the only pins of the old rule were the code comment and a test docstring (recon.md@a47de0e9:63; D-4).
- "" fails closed on purpose, breaking with the port vars' "empty means absent" rule — a silent start on a blanked variable is exactly the defect class; no case folding or whitespace stripping, so `HTTP` and `http ` crash-loop (D-3, R-3).
- The raise lives in resolve_transport() as RuntimeError, not in main() and not SystemExit: matches the app/mtls.py fail-closed raise convention, keeps recognized-value knowledge in one function, keeps tests simple (R-1, R-2).
- Test split: primary AC-1 proof is an in-process main() dispatch test (pytest.raises, recorded == []); secondary is a real `python -m app.main` subprocess test kept because it observes a real exit code and would catch a future try/except in main() the in-process test misses.
- Binding operator ruling 2026-11-20 (O-4): the subprocess test's RED rests on text only the fixed code emits — asserts "expected 'http' or 'stdio'" present and "falling back to stdio" absent, never the `MCP_TRANSPORT='htp'` token.
- Operator ruling 2026-11-21 (O-2), verbatim "Confirm reword (Recommended)": AC-1's Given changed from "the agent container starts" to "the agent process starts" — the proof is process-level and supervisord (PID 1, autorestart=true) keeps the container alive; only the Given changed.
- Not a duplicate of demoted 018 agent-mcp-oauth (operator, 2026-11-20).

**Rejected alternatives**: R-1 SystemExit / log.error + sys.exit(2) (departs from the mtls convention; only gain is cleaner logs); R-2 validation in main() (splits value knowledge across two functions); R-3 empty as unset (silent start on a blanked var is the defect); R-4 startsecs/startretries in supervisord (marginal without the out-of-scope health check; widens the diff); R-5 grep gate for stale doc strings (ledger records grep gates as recurring failures, feature 079); R-6 subprocess stderr assertion on `MCP_TRANSPORT='htp'` (old warning prints the same token via logging.basicConfig to stderr); R-7 child entry via `-c "import app.main as m; m.main()"` (no more discriminating; skips the real __main__ path). Unregistered: drop the subprocess test entirely (kept only as a recorded P-03 fallback, O-5 — not needed); three near-identical dispatch tests (C-08/C-18 → parametrize + one class-local recorded fixture); fixing claude_mcp_config.json's MCP_AGENT_SECRET here (owned by peer 328). Recon fork ValueError vs RuntimeError (recon.md@a47de0e9:82) settled implicitly by D-1.

**Scars & gotchas**:
- The design's predicted subprocess RED was wrong: design expected a 20 s timeout (90 s config-snapshot wait); measured, `python -m app.main` with MCP_TRANSPORT=htp exits 1 in ~1 s — the old warning prints, then `ModuleNotFoundError: No module named 'gen'` from app/config/watcher.py (the stdio run path reaches gen; the child lacks the conftest gen path). So returncode != 0 already held on the buggy code; only the operator-mandated unique-token assertion made the test RED. The O-1 closure ("child imports app.main without conftest gen setup; only app/auth.py has a top-level gen import") was true for import time but missed the run path (implementation-spec.md@a47de0e9:138-144,:244-248).
- Ledger lint-matrix entry was stale: design cited fails.md:432 ("agent absent from the CI lint matrix") and planned ruff on touched files only; at spec time the agent was already in python-lint, so whole-service ruff applied.
- Ledger line cites drifted (R-6 entry moved :4236-4239 → :4266-4269 by execute; main-dev merge resolved fails.md by union).
- The operator-approved up-front record said 18 tests; --collect-only showed 15 (peer 360's +3 applied to a count that already included them) — corrected from measurement.
- Fresh .venv lacked dev extras; --cov failed with exit 4 until `uv sync --frozen --extra dev`.
- Three existing tests pinned the old behaviour, so the test step and code step landed as one commit.

**Permanent deviations**:
- Red path: design expected the 20 s timeout → exit 1 in ~1 s from the gen import failure (design allowed "an exit with the old fall-back warning"; no code change).
- Ruff scope: touched files only → whole-service `ruff check . && ruff format --check .` (agent is in the CI matrix).
- acceptance.feature: design §4 said don't touch (O-2 unconfirmed) → AC-1's Given reworded to "process" after the 2026-11-21 ruling.
- Findings row Impact cell set to Resolved (spec didn't mention it) so it wouldn't read "still open" beside its RESOLVED marker.

**Cross-feature signal**: 079 → 331 is an accepted-AC reversal for a feature archived without acceptance.feature — a pre-C-16 business rule survives only as code comments and test docstrings, so reversing it is a sign-off-only CHANGE with nothing to supersede. Second distinct instance of "red that cannot discriminate": the 360 entry and 331's R-6 cover the assertion side; 331 adds that the subprocess exit code also failed to discriminate because of test-env-only import paths. Peers 360 (landed first) and 345 shared app/main.py, tests/test_transport_config.py, tests/conftest.py — rebase only.

**Deferred follow-ons**: DO health_check for the agent — out of scope by operator decision (D-5); not filed as a report/feature (prose pointers only: agent findings row, docs/runbooks/mcp-tools.md, merge-order.md) — operator 2026-12-01 accepted archiving with this open. Accepted residuals: a mistyped value leaves the container up under supervisord with nothing on :9000, failure visible only in DO logs; a bare local `python -m app.main` with no env now takes the http path and fails on missing MTLS_* (runbook mitigates); `HTTP`, `http ` and "" fail to start (only deploy specs as of the smoke test were checked). Unanswered: how DO App Platform treats a component whose HTTP port never opens (smoke showed HEALTHY on the good path only; recon.md@a47de0e9:83). Peer re-run trigger: re-run tests/test_transport_config.py if conftest MCP_TRANSPORT, CONFIG_ENDPOINT or MTLS_* defaults change, or a module-level gen import lands on the app.main import chain. Low-weight doc staleness: services/xstockstrat-agent/acceptance/fix-agent-mcp-transport-fallthrough.feature AC-2's Given still says "the agent container starts" (inconsistent with the AC-1 process reword, not contradictory); no scenario for the sse alias.

#### Ledger candidates
- insights DUP 353-361 (test transport dispatch through main()).
- fails DUP 4266-4269 (subprocess stderr assertion on an echoed input token).
- fails [NEW] assumption: design predicted the subprocess regression test's RED as a 20 s timeout and closed O-1 on "child imports app.main without conftest gen setup"; measured, the buggy child exits 1 in ~1 s on ModuleNotFoundError gen (reached on the stdio run path) because pytest-only import paths (tests/conftest.py) are absent in a subprocess → returncode != 0 passed on buggy code; only the unique-token assertion kept RED. Rule: for a subprocess/entrypoint regression test, measure the RED on today's code with the exact child env before spec approval and never let the exit code be the discriminator. Evidence: implementation-spec.md@a47de0e9:138-144,:244-248; design.md@a47de0e9:61-64; services/xstockstrat-agent/app/config/watcher.py. Family fails.md:4241, :4266.
- fails [NEW] assumption (low-medium): design relied on ledger entry fails.md:432 ("agent absent from the CI lint matrix") as current fact; by spec time the agent was in python-lint. Rule: ledger entries are dated observations — re-verify any ledger claim about CI/config/file layout against the tree before a design depends on it. Evidence: implementation-spec.md@a47de0e9:294-297; .github/workflows/ci.yml (python-lint agent row).

#### Reports: 2026-10-19-agent-mcp-transport-stdio-fallthrough-defect (triaged, prunable) — nothing beyond the above; repro/evidence recoverable from #1661. Agent findings row linking the report is constitution-owned (→ /context-constitution).

#### Runtime invariants (→ /context-constitution)
- AGENT: MCP_TRANSPORT is strict and fail-closed — unset → http, only exact stdio/http/sse accepted, "" and case/whitespace variants raise, no normalization; under supervisord a bad value fails to start and the container stays up with nothing on :9000 (supervisord default startsecs=1 / 3 retries suggests restarts stop rather than loop — asserted in recon, never observed; no DO health check); unset implies the http path, which needs MTLS_*, so local stdio must set MCP_TRANSPORT=stdio.
- AGENT test harness: a `python -m app.main` subprocess child lacks the conftest gen path and dies with ModuleNotFoundError on any run path touching gen — subprocess tests must not treat non-zero exit as proof of behaviour.

#### Verify round 1: complete (MISSED empty). Folds
- Accuracy caveat applied: the bad-value path was never run (smoke exercised http only); with supervisord's default startsecs=1 a process dying in ~1 s never counts as started and is retried (3 tries by default) then stopped — so "crash-loop" is recon's assertion (recon.md@a47de0e9:83), not an observation.
- The startsecs risk (design.md@a47de0e9:125-126: importing app.main might exceed startsecs=1 and restart forever) was closed by measurement — cold import < 1 s (implementation-spec.md@a47de0e9:70) — plus one clean start in the smoke.
- Why stdio was the old default is only a guess in the report/product-spec ("default chosen for local stdio use"); nothing retained records 079's reason.
