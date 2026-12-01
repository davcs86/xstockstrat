# Context Log: fix-ci-enforcement-gaps

Append-only. Each session appends a new ## Session entry. Never delete or edit prior entries.

---

## Session 2026-11-10 (/sdd-triage)

- Bugs reported via defect reports (Issues disabled):
  - docs/reports/2026-10-28-node-leaf-c8-check-coverage-unenforced-defect.md — Node-leaf c8 `--lines 40` is declared but never enforced (SEV-3)
  - docs/reports/2026-10-29-scripts-ruff-lint-gap-defect.md — scripts/ Python fails ruff lint and format, and no CI job checks it (SEV-2)
- Cluster rationale: both are CI gates declared but not enforced; one ci.yml change set closes both.
- Severity: SEV-2 (highest; R2)
- Routed to SDD path (Track C); SEV-2 routed to C by operator decision 2026-11-10
- Created: feature.md, product-spec.md, acceptance.feature (regression scenarios @AC-1..2), context.md
- Affected services (from reports): config, ledger, identity, notify, scripts/, .github/workflows/ci.yml
- Root cause hypothesis: copied scripts without `--check-coverage`; ruff CI scoped to services only (a narrow two-SOPS-script ruff step now exists)
- Recommended design depth: full → `/sdd-design fix-ci-enforcement-gaps` (rationale: SEV-2 + ≥2 affected services — four Node leaves plus scripts/)
- Development branch: feature/fix-ci-enforcement-gaps

## Session 2026-11-10 — sdd-review product-spec

- Product spec approved. Status: draft → spec-ready.
- Warnings: bug-template conventions (no FR-N/@FR tags; no Consumer Surface section); OQ1 depends on measured current coverage; OQ2 scripts/tests in CI is a scope fork
- Overlap findings: WARN: ci.yml with 297/298/318; ledger/notify package.json with 323
- Recommended design depth: full (four Node leaves + scripts/ + ci.yml)
- Tree: ccr-500a9eb9-nvk45x (origin/main-dev 0fecb24d + triage/docs commits; no feature branch yet)

## Session 2026-11-11 — sdd-batch design gate (round 2)

The /sdd-design full debate stopped at the approval gate after round 2 (gate policy: halt). Per the grilling protocol, design.md is not written and status.md is unchanged. Register: `debate.md`.

## Open Threads

- **Approach (one PR, three parts).**
  - (A) Node-leaf gate. Each leaf's `test:coverage` gets `--check-coverage` before `--lines 40` (D-1). The `node-test` matrix `coverage_threshold` values are deleted. One structural guard step in `node-test` reads only `scripts['test:coverage']` and requires a `--check-coverage` token before the first `node` token. It never reads the threshold (D-5). The leaves are measured first. Any leaf below 40% gets tests; the threshold is never lowered (D-4). @AC-1 is proven in notify with a temporary under-covered `src/` module, which is then reverted.
  - (B) Ruff gate. `scripts/ruff.toml` gets `extend-exclude = ["config-wiring-fixtures"]` (D-2) and a measured `target-version`, with ties going to py312 (D-6). Cleanup is `ruff check --fix` plus `ruff format`, followed by a hand review of the diff and the full post-fix verification. A new path-filtered `scripts-python-lint` job goes in both ci-gate lists. The SOPS-only ruff step is deleted (D-3).
  - (C) Docs. ci-overview.md, the root CLAUDE.md CI/CD sentence (and the ruff row if ruff is pinned), spec-template.md:163, the lang-node.md lines, the four leaf findings rows and both defect-report `.status` sidecars. Every one goes in a step Files list (F-08).
- **Strongest open objections (blocking).**
  - O-7 (C-01, fails.md:3275-3277). A passing `--lines 40` run prints no aggregate. So for each leaf, the measurement and the @AC-1 proof must record three things: the table All-files % Lines, the `c8 check-coverage --lines 101` forced-miss aggregate (no `--all`/`--src`/`--allowExternal`), and non-zero implementation rows.
  - O-8 (C-15/P-06). There is no red proof yet for the negative clause of @AC-2. An unused import in a top-level script and in `scripts/tests/test_manage_users.py` must fail, and one in a fixture must be ignored. There is also no red/green run of the guard on the unflagged and flagged `package.json`.
  - The synthesized approach already includes both fixes. The next proposer must adopt them on the record.
- **Non-blocking open.**
  - O-3: add `py_compile` plus smoke runs for `measure-insertbars-cost.py`, `build-launch-pdfs.py` and `homelab-mtls-env.py`.
  - O-4: pin ruff and update the root CLAUDE.md row, or let it float and waive the objection.
  - O-6: placement and sizing of the proof module.
  - O-9: `build-launch-pdfs.py` EXE001 needs a choice between `chmod +x` and dropping the shebang.
  - O-10: the guard's token order, and writing the step as a `run: |` block scalar.
- **Floor status.** No Floor breaches.
- **@AC changes not covered by an operator decision.** feature-324 @AC-1 and @AC-2: EXTEND. platform.feature @AC-3, @AC-4, @AC-5, @AC-6 and @AC-24: PRESERVE.
- **Closed this round.** O-1 (now D-5), O-2 (every stale doc copy is in a Files list) and O-5 (now D-6). Newly locked: R-4 (dropping the guard) and R-5 (running `scripts/tests/` in the new job).

```sdd-batch-design-state
{
  "round": 2,
  "synth": {
    "approach": "One PR in three parts. It builds on D-1 to D-4 and adds the r2 structural guard and the adversary's two blocking fixes. All paths are relative to the worktree.\n\nA. Node-leaf gate (D-1, D-4)\n- Flag. In each leaf's `test:coverage`, insert `--check-coverage` directly before `--lines 40`. The script becomes `tsc && c8 --reporter=text --reporter=lcov --check-coverage --lines 40 node --test dist/__tests__/*.test.js`. Files: `services/xstockstrat-{config,identity,notify}/package.json:13` and `services/xstockstrat-ledger/package.json:14`.\n- Matrix. Delete the five `coverage_threshold: 40` lines at `ci.yml:628-638`, and reword the ui comment at `:635-636`. The only consumers are at `:342` and `:477`.\n- Guard (D-5). Add one `node-test` step before \"test with coverage\" (`ci.yml:658`):\n  - `if: matrix.service != 'xstockstrat-ui'` and `working-directory: services/${{ matrix.service }}`.\n  - Written as a `run: |` block scalar that calls `node -e`.\n  - It reads only `require('./package.json').scripts['test:coverage']` and splits it on whitespace.\n  - It fails unless an exact `--check-coverage` token appears before the first `node` token. A flag moved after `node --test` would go to node, not c8, so the order matters.\n  - It never reads the threshold number. No second guard anywhere else (C-18).\n- Measure first (build step 1). For each leaf, run `pnpm run test:coverage`, then immediately `pnpm exec c8 check-coverage --lines 101`, with no `--all`, `--src` or `--allowExternal` (fails.md:3275-3277). Record three figures per leaf in context.md:\n  - the All-files % Lines from the c8 table;\n  - the aggregate printed by the forced-miss run;\n  - confirmation that the implementation-module rows are non-zero.\n  - Any leaf below 40% gets test steps before the flag lands. Their test files are named in that step's Files list once measured (F-08). The threshold is never lowered (R-2).\n- @AC-1 proof, in notify only:\n  - Add a temporary module under `src/` so tsc emits it to `dist/`. It must be imported by a `dist/__tests__` file, because c8 runs without `--all`. Its body should be mostly uncalled functions, because V8 counts executed top-level statements as covered.\n  - Size it as N > (measured covered lines / 0.4) - measured total lines, plus a margin.\n  - Run `pnpm run test:coverage`. Record the non-zero exit, the table total, the forced-miss aggregate, and a non-empty row for the new module.\n  - Revert the module.\n- Guard red/green. Run the guard against the unflagged `package.json` (it must fail), then against the flagged one (it must pass). Record both in context.md.\n\nB. Ruff gate for scripts/ (D-2, D-3)\n- `scripts/ruff.toml`: `extend-exclude = [\"config-wiring-fixtures\"]`, plus `target-version` (D-6). Choose `py312` or `py313` from the measured `ruff check` and `ruff format --check` counts under each; ties go to py312. Keep the default line length unless the measured churn says otherwise. Record the numbers.\n- Cleanup:\n  - Run `ruff check --fix` and `ruff format` on the top-level scripts and `scripts/tests/`, then review the diff by hand.\n  - If a removed import was a side-effect import, revert it with `# noqa: F401`.\n  - `build-launch-pdfs.py` EXE001 cannot be auto-fixed. At spec time, pick either `chmod +x` (a git mode change) or removing the shebang.\n- Verification after the fix:\n  - `bash scripts/sops-secrets.test.sh` (@AC-24)\n  - the config-wiring test via `check-config-wiring.mjs:262`\n  - the ledger-guard command at `ci.yml:941`\n  - `bash scripts/homelab-render.test.sh`, but only counted for `homelab-mtls-env.py` if shown to exercise it; otherwise give that script its own smoke run\n  - `uv run pytest scripts/tests/`\n  - `python3 -m py_compile` over `scripts/*.py` and `scripts/tests/*.py`\n  - a `--help` or usage smoke run for `measure-insertbars-cost.py`, `build-launch-pdfs.py` and `homelab-mtls-env.py`\n- @AC-2 red proof, after cleanup:\n  - Add an unused `import os` to a top-level script. `ruff check scripts/` must exit non-zero. Revert.\n  - Repeat in `scripts/tests/test_manage_users.py`.\n  - Add an unused import in a fixture under `config-wiring-fixtures/`. It must be ignored.\n  - Record all of it in context.md.\n- New `scripts-python-lint` job, shaped like `shell-lint` (`ci.yml:685-691`):\n  - `needs: changes`, and `if:` the scripts or ci filter matched.\n  - Steps: checkout, setup-python 3.13, `python3 -m pip install ruff==<version measured at spec>`, `ruff check scripts/`, `ruff format --check scripts/`.\n  - Register it in both ci-gate lists (`:1117-1140` needs, `:1145-1167` echo).\n  - If ruff is pinned, the root CLAUDE.md Language Versions ruff row must say it is pinned in `ci.yml` `scripts-python-lint` while services float, and that row goes in a Files list. Otherwise float it and waive O-4 explicitly.\n- Delete the SOPS ruff step (`ci.yml:1023-1027`). Keep `setup-python` in `sops-secrets`.\n- Out of scope: running `scripts/tests/` in CI (Open Q2).\n\nC. Docs (C-10). Every file below goes in a step's Files list (F-08):\n- `docs/patterns/ci-overview.md:23` and `:82`, plus a job-matrix row for the new job.\n- The root CLAUDE.md CI/CD Overview sentence. Also the ruff tooling row, if ruff is pinned.\n- `.claude/skills/sdd-spec/reference/spec-template.md:163`\n- `.claude/skills/sdd-qa/reference/lang-node.md:9`, `:47`, `:48`, `:52`, `:53`\n- The defect rows in the context-constitution-findings files for config `:58`, ledger `:63`, identity `:62` and notify `:64`. Follow each file's own convention.\n- Both defect-report `.status` sidecars, set to `resolved`.\n\nBuild order:\n1. Measure the leaves and add tests if any is below 40%.\n2. Add the flag and the guard, and delete the matrix values. Prove the guard red then green.\n3. Prove @AC-1 in notify, then revert.\n4. Add ruff.toml, measure, clean up, review the diff, and run every verification above.\n5. Prove @AC-2 red.\n6. Add the job and its ci-gate entries, and delete the SOPS step.\n7. Update the docs, findings rows and sidecars.",
    "open_objections": [
      {
        "text": "C-01 ledger repeat (fails.md:3275-3277): the measurement and @AC-1 proof steps must record, per leaf, three things: the c8 table All-files % Lines, the aggregate from a `c8 check-coverage --lines 101` forced miss run right after the wrapped run (no --all/--src/--allowExternal), and non-zero implementation rows. A passing `--lines 40` run prints no aggregate, so the r2 measurement would record nothing.",
        "blocking": true
      },
      {
        "text": "C-15/P-06: nothing proves the negative clause of @AC-2. A step must show `ruff check scripts/` exiting non-zero after an unused import is added to a top-level script and again to `scripts/tests/test_manage_users.py`, and an unused import in a fixture being ignored. The guard step also needs a red run on the unflagged package.json and a green run on the flagged one. Record all of it in context.md.",
        "blocking": true
      },
      {
        "text": "O-3 (still partial): the post-fix verification must also run `py_compile` over scripts/*.py and scripts/tests/*.py, plus smoke runs for `measure-insertbars-cost.py`, `build-launch-pdfs.py` and `homelab-mtls-env.py`. homelab-render.test.sh counts as coverage for homelab-mtls-env.py only if it is shown to exercise it.",
        "blocking": false
      },
      {
        "text": "O-4 (still partial): pinning ruff only in scripts-python-lint adds an unlisted pinned copy (C-10). Either update the root CLAUDE.md ruff tooling row in the same PR and list it in Files, or float ruff like python-lint and waive O-4 on the record.",
        "blocking": false
      },
      {
        "text": "O-6 (still partial): the proof module must sit under src/, be imported by a dist/__tests__ file, and be mostly uncalled function bodies, because V8 counts executed top-level code as covered and the N formula can otherwise come out too small. Also record the --lines 101 forced-miss aggregate.",
        "blocking": false
      },
      {
        "text": "`build-launch-pdfs.py` EXE001 cannot be fixed by `ruff --fix`. The spec must choose `chmod +x` or removing the shebang so the cleanup step does not stall during execute.",
        "blocking": false
      },
      {
        "text": "Guard precision: the `--check-coverage` token must come before the first `node` token, or it reaches node instead of c8. Write the step as a `run: |` block scalar instead of a plain scalar with nested quotes.",
        "blocking": false
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "feature-324:@AC-1",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "feature-324:@AC-2",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-3",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-4",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-5",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-6",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-24",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "CI-only c8 check-coverage with the matrix values kept (R-1): fails @AC-1, which runs pnpm run test:coverage directly.",
      "Lowering the per-leaf threshold (R-2): weakens @AC-4/@AC-5 and needs operator sign-off.",
      "Ruff steps inside shell-lint (R-3): the job name would mislead when ruff fails.",
      "Literal grep guard for '--check-coverage --lines 40': a third copy of the threshold, brittle to valid edits, and blind to a regression in test:coverage while another script keeps the flag.",
      "Dropping the guard and relying on @AC-1 plus measured margin: loses the only red signal when someone removes the flag while coverage is at or above 40%.",
      "Running scripts/tests/ under the new job (Open Q2): goes beyond @AC-2 (YAGNI); revisit only if the --fix diff touches manage-users.py logic.",
      "Excluding fixtures with a CI CLI flag: the plain @AC-2 commands would fail locally.",
      "Keeping the SOPS ruff step next to the new job: duplicate coverage, since every SOPS Python file sits under scripts/**.",
      "Adding --all to c8: changes what the coverage numbers mean, and needs separate sign-off."
    ],
    "open_risks": [
      "Turning on --check-coverage may turn one or more leaves red, adding unsized test work. Measure before writing the spec.",
      "c8 without --all measures only loaded dist files, so the gate is weaker than it looks. This is accepted.",
      "ruff --fix may change side-effect imports or format-sensitive strings in CI and deploy tooling whose own jobs fire only on narrower path filters.",
      "A pinned ruff in CI and a floating local or services ruff can disagree on format --check after an upstream release.",
      "Cleanup size and target-version churn are unmeasured (fails.md:3432-3435).",
      "Merge conflicts in ci.yml with features 297, 298 and 318, and in the ledger and notify package.json files with feature 323. Rebase at execute time.",
      "Assumed but not verified: the config-wiring checker depends on exact fixture text.",
      "homelab-render.test.sh may not exercise homelab-mtls-env.py, which would leave it without an automated consumer."
    ],
    "constitution_rules_touched": [
      "C-01",
      "C-08",
      "C-10",
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-02",
      "P-06",
      "F-08"
    ],
    "rationale": "Both sides agree on D-1 to D-4, and the adversary found no Floor breach or register violation.\n\nThree r1 objections are closed by the r2 proposal:\n- O-1: it adopts the structural guard, which checks only scripts['test:coverage'] and never the threshold.\n- O-2: it lists every stale doc copy at confirmed lines.\n- O-5: it picks target-version from measured counts, with py312 winning ties.\n\nTwo new blocking objections are not answered by the proposal, so they stay open:\n- The r2 measurement step runs `check-coverage --lines 40`, which prints no aggregate when it passes. This repeats fails.md:3275-3277. The fix is the `--lines 101` forced miss.\n- The negative clause of @AC-2 and the new guard step have no red-before-green proof.\n\nO-3, O-4 and O-6 were only partly answered. Each stays open as non-blocking, with the missing pieces stated.\n\nThe approach above already folds in every fix (the forced-miss protocol, the red proofs, the py_compile and smoke runs, the EXE001 choice, the guard token order, the proof-module placement), so the next proposer can adopt them as written. The guard and target-version decisions are settled now as D-5 and D-6. Dropping the guard and running scripts/tests in CI are locked as rejected.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "The regression guard is a single node-test step that reads only `scripts['test:coverage']`. It requires a whitespace-delimited `--check-coverage` token before the first `node` token and never reads the threshold value. No other guard copies are added.",
          "evidence": "services/xstockstrat-notify/package.json:13; ci.yml:658; r2 proposal and adversary agree (C-18)"
        },
        {
          "text": "`scripts/ruff.toml` sets target-version to py312 or py313, chosen from the ruff check and format --check counts measured at spec time. Ties go to py312.",
          "evidence": "three scripts declare requires-python >=3.12; fails.md:3432-3435"
        }
      ],
      "new_rejected": [
        {
          "text": "Dropping the coverage-flag regression guard and relying on @AC-1 plus the measured margin",
          "why": "It is the only red signal when the flag is removed while coverage is at or above 40%"
        },
        {
          "text": "Running scripts/tests/ under the new scripts-python-lint job",
          "why": "Beyond @AC-2 scope (YAGNI, Open Q2). Revisit only if the --fix diff touches manage-users.py logic."
        }
      ],
      "new_objections": [
        {
          "text": "C-01 (fails.md:3275-3277): measurement and the @AC-1 proof must record the table All-files % Lines, the `c8 check-coverage --lines 101` forced-miss aggregate run right after the wrapped run (no --all/--src/--allowExternal), and non-zero implementation rows. A passing --lines 40 run prints no aggregate.",
          "blocking": true
        },
        {
          "text": "C-15/P-06: add a red proof for the negative clause of @AC-2: an unused import in a top-level script and in scripts/tests/test_manage_users.py fails `ruff check scripts/`, and one in a fixture is ignored. Add a red/green run of the guard step against the unflagged and flagged package.json, recorded in context.md.",
          "blocking": true
        },
        {
          "text": "`build-launch-pdfs.py` EXE001 cannot be auto-fixed. The spec must choose chmod +x or removing the shebang.",
          "blocking": false
        },
        {
          "text": "The guard must require `--check-coverage` before the first `node` token, and the step must be written as a `run: |` block scalar.",
          "blocking": false
        }
      ],
      "closed_objections": [
        {
          "id": "O-1",
          "how": "r2 adopts the structural node -e check scoped to scripts['test:coverage'], with no threshold literal (now D-5)."
        },
        {
          "id": "O-2",
          "how": "r2 puts spec-template.md:163, lang-node.md:9/47/48/52/53, the four findings rows (:58/:63/:62/:64) and both .status sidecars in step Files lists."
        },
        {
          "id": "O-5",
          "how": "r2 chooses target-version from measured churn, with py312 winning ties (now D-6)."
        }
      ],
      "reopen_petitions": [],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-11-13 — sdd-batch design gate (round 3)

The /sdd-design full debate stopped at the approval gate after round 3 (gate policy: halt). Per the grilling protocol, design.md is not written and status.md is unchanged. Register: `debate.md`.

## Open Threads

- **Approach (sync first, then one PR in three parts).**
  - (0) Sync before spec (D-7). `origin/feature/fix-ci-enforcement-gaps` (92eba11) is 41 commits behind origin/main-dev. Before `/sdd-spec`, merge origin/main-dev into the branch, re-stamp recon.md (its `scripts/` and ci.yml Codebase Map), and re-grep every ci.yml and package.json citation at the branch tip.
  - (A) Node-leaf gate (D-1, D-4, D-5). It has no register conflict and is ready for spec once the branch is synced.
    - Measure each leaf first. Record the table All-files % Lines, the `c8 check-coverage --lines 101` forced-miss aggregate (no `--all`/`--src`/`--allowExternal`) and non-zero implementation rows. Any leaf below 40% gets tests; the threshold is never lowered.
    - Insert `--check-coverage` before `--lines 40` in the four `test:coverage` scripts, and delete the five matrix `coverage_threshold: 40` lines.
    - Add one structural guard step in `node-test`, written as a `run: |` block. It requires the token order `c8 < --check-coverage < node` and has no threshold literal. Prove it red on the unflagged package.json and green on the flagged one.
    - Prove @AC-1 in notify with a generated, temporary `src/acProof.ts`, loaded through a side-effect import and sized above notify's own line count. Then revert, and do not stage it.
  - (B) scripts/ ruff is blocked on an operator ruling. origin/main-dev already has the `scripts-python` job (ci.yml:861-894, in both ci-gate lists) and `[tool.ruff] extend-exclude = ["config-wiring-fixtures"]` in `scripts/pyproject.toml:25-27`, both from c4b70c27 (#1514). The SOPS ruff step is already gone.
    - Path (a), if the operator grants the reopens of D-2/D-3/D-6: Part B is proof-only. Both invocation forms (`ruff check scripts/` from the root and `ruff check .` in `scripts/`) plus `format --check` must be green. A planted unused import must go red in a top-level script and in `scripts/tests/test_manage_users.py`, and be ignored in a fixture. Revert each plant, and do not stage it.
    - Path (b), if the operator declines: honor D-2 by moving (not copying) `[tool.ruff]` into `scripts/ruff.toml`, and set D-6's target-version there. D-3 cannot be honored literally without duplicating `scripts-python` (C-18), so the operator must say which applies. O-3, O-4 and O-9 then become live again.
  - (C) Docs (C-10, F-08), each in a Files list:
    - `ci-overview.md:25`/`:88`, root `CLAUDE.md:290`, `spec-template.md:163` and `lang-node.md:9,47,48,52,53`.
    - The four leaf findings rows.
    - Both `.status` sidecars set to `resolved`. The ruff sidecar cites c4b70c27 (#1514) plus the step-7 proof.
- **Strongest open objection (blocking).** O-11: the operator must rule on reopen petitions P-1 (D-2), P-2 (D-3) and P-3 (D-6). The settled text conflicts with the tree:
  - a new ruff.toml would shadow the pyproject `[tool.ruff]`;
  - a new job would duplicate `scripts-python` (C-18);
  - D-6 has no home without a ruff.toml.
  - Part B cannot be specced until the operator rules.
- **Non-blocking open.**
  - O-12: the proof module needs a side-effect import, because notify's tsconfig elides unused named imports.
  - O-13: the proof module must be sized at about 1.17× notify's line count. Record T, covered and N.
  - O-14: @AC-2 says `ruff check scripts/`, but the job runs `ruff check .`. Record the proven equivalence, or amend the scenario with sign-off.
  - O-15: if `scripts-python` is red at spec time, block and escalate.
  - O-16: the ruff sidecar's `resolved` must cite c4b70c27 (#1514) plus the step-7 proof.
  - O-17: the spec must say "revert, do not stage" for every temporary proof edit (F-08).
  - O-3, O-4, O-6 and O-9 stay open. O-3, O-4 and O-9 are moot only under path (a).
- **Floor status.** No Floor breaches.
- **@AC changes not covered by an operator decision.** feature-324 @AC-1 and @AC-2: EXTEND. platform.feature @AC-3, @AC-4, @AC-5, @AC-6 and @AC-24: PRESERVE.
- **Changed this round.**
  - Closed: O-7 (the forced-miss protocol was adopted), O-8 (the @AC-2 red proofs and the guard red/green were adopted) and O-10 (the token order and the block scalar).
  - Settled: D-7 (sync before spec).
  - Newly locked: R-6 (narrowing the test glob) and R-7 (a ruff.toml alongside the pyproject `[tool.ruff]`).

```sdd-batch-design-state
{
  "round": 3,
  "synth": {
    "approach": "One PR in three parts. Line numbers below are from origin/main-dev at dc6c6de/52f6d5a (the harness HEAD). They must be re-grepped once the feature branch is synced (step 0).\n\n0. **Sync before spec.** `origin/feature/fix-ci-enforcement-gaps` is at 92eba11 and is 41 commits behind origin/main-dev.\n   - Its tip has no `scripts/pyproject.toml`.\n   - Its ci.yml still has `coverage_threshold: 40` at :628-634, where main-dev has :764-774.\n   - Before `/sdd-spec`: merge origin/main-dev into the branch, re-stamp recon.md (its Codebase Map for `scripts/` and ci.yml), and re-grep every cited line at the branch tip.\n\n**A. Node-leaf gate (D-1, D-4, D-5; register-clean, ready for spec)**\n\n1. **Measure.** For each of config, identity, notify and ledger:\n   - Run `pnpm run test:coverage`, then immediately `pnpm exec c8 check-coverage --lines 101`. Use no `--all`, `--src` or `--allowExternal` (fails.md:3275-3277).\n   - Record three things in context.md: the table's All-files % Lines, the forced-miss aggregate, and confirmation that the implementation rows are non-zero.\n   - Any leaf below 40% gets a test step before the flag lands, with its Files list named once measured (F-08). The threshold is never lowered (R-2).\n2. **Flag.** Insert `--check-coverage` directly before `--lines 40` in `test:coverage`:\n   - `services/xstockstrat-{config,identity,notify}/package.json:13`\n   - `services/xstockstrat-ledger/package.json:14`\n3. **Matrix.** Delete the five `coverage_threshold: 40` lines at ci.yml:764,766,768,770,774. The Go consumer (:384) and the Python consumer (:519) read their own matrices and are unaffected.\n4. **Guard (D-5).** Add a `node-test` step immediately before \"test with coverage\" (ci.yml:794):\n   - `if: matrix.service != 'xstockstrat-ui'` and `working-directory: services/${{ matrix.service }}`.\n   - Written as a `run: |` block that calls `node -e`.\n   - It splits `require('./package.json').scripts['test:coverage']` on whitespace and fails unless the indexes satisfy `c8 < --check-coverage < node`.\n   - It has no threshold literal.\n5. **Guard red/green.** Run the step body against the unflagged package.json (it must exit 1), then against the flagged one (it must exit 0). Record both in context.md.\n6. **@AC-1 proof in notify.**\n   - Generate a temporary `services/xstockstrat-notify/src/acProof.ts` with a throwaway script. It must sit at the src/ root, outside the `__tests__` and fixture paths, and consist mostly of uncalled function bodies.\n   - Load it from an existing test, e.g. `src/__tests__/fanout.test.ts`, with a **side-effect import**: `import '../acProof.js';`. Notify's tsconfig has `module: commonjs` and neither `verbatimModuleSyntax` nor `isolatedModules`, so tsc elides an unused named import and c8 would never load the module.\n   - Size it so N > covered/0.4 − T plus a margin. At notify's last-measured 86.61%, that is about 1.17T: larger than notify itself. Record T, covered and N.\n   - Run `pnpm run test:coverage` and record: the non-zero exit, the table total, the `--lines 101` aggregate, and a non-empty acProof row.\n   - Revert both files and do not stage them.\n\n**B. scripts/ ruff: BLOCKED pending the operator's ruling on REOPEN D-2/D-3/D-6**\n\nVerified facts:\n- origin/main-dev already has `scripts-python` (ci.yml:861-894). It is path-filtered on scripts/ci, runs `uv lock --check`, `uv sync --frozen`, `ruff check .`, `ruff format --check .` and pytest with `working-directory: scripts`, and is in both ci-gate lists (:1319, :1350).\n- It also has `scripts/pyproject.toml:25-27` `[tool.ruff] extend-exclude = [\"config-wiring-fixtures\"]` and `requires-python >=3.12` (:5).\n- The SOPS ruff step is gone (:1202-1220).\n- All of this landed via c4b70c27 (#1514).\n\n(a) **If the operator grants the reopens** (the preferred path): Part B is proof-only.\n   - Step 7: run both `uv run --project scripts --extra dev ruff check scripts/` (repo root) and `cd scripts && uv run --no-sync ruff check .`, plus `format --check`. All must exit 0.\n   - Then plant an unused `import os` in `scripts/ledger-guard.py`: both forms must go red. Revert.\n   - Do the same in `scripts/tests/test_manage_users.py`: red. Revert.\n   - Do the same in a file under `scripts/config-wiring-fixtures/`: it must be ignored (exit 0). Revert.\n   - Record all of it in context.md, including the explicit equivalence between @AC-2's literal `ruff check scripts/` and the job's `ruff check .` (also carried into the C-16 promotion step). Do not stage anything.\n   - If scripts-python is red at spec time, stop and escalate for an operator ruling. Do not ship with @AC-2 unproven.\n\n(b) **If the operator declines**, honor the register without duplication:\n   - D-2 by **moving** (not copying) the `[tool.ruff]` block from `scripts/pyproject.toml:25-27` into a new `scripts/ruff.toml`. A same-directory ruff.toml takes precedence and would otherwise shadow it.\n   - D-6 by setting `target-version` there from the measured counts, with ties going to py312.\n   - D-3 cannot be honored literally without a second ruff job duplicating `scripts-python` (C-18). The operator must say whether D-3 is satisfied by `scripts-python` or whether they accept the duplicate.\n   - Under this path O-3, O-4 and O-9 become live again: post-fix verification, the ruff pin, and the EXE001 choice.\n\n**C. Docs (C-10, F-08), each item in a Files list**\n- `docs/patterns/ci-overview.md:25` and `:88`.\n- Root `CLAUDE.md:290`.\n- `.claude/skills/sdd-spec/reference/spec-template.md:163`.\n- `.claude/skills/sdd-qa/reference/lang-node.md:9,47,48,52,53`.\n- The findings defect rows: config `:58`, identity `:62`, ledger `:63`, notify `:64`.\n- Both `.status` sidecars set to `resolved`. The c8 sidecar cites this feature. The ruff sidecar cites c4b70c27 (#1514) plus the step-7 proof, so the archive does not misattribute the fix.\n\n**Build order:** 0 sync/re-stamp → 1 measure (+tests) → 2-5 → 6 → 7 (path a or b per ruling) → C.",
    "open_objections": [
      {
        "text": "The operator must rule on REOPEN D-2, D-3 and D-6 before approval, because the settled text conflicts with the tree:\n- D-2 (a new scripts/ruff.toml) would shadow the existing `[tool.ruff]` in scripts/pyproject.toml:25-27.\n- D-3 (a new scripts-python-lint job) would duplicate the existing scripts-python job at ci.yml:861-894 (C-18).\n- D-6 has no home if no ruff.toml exists.\nPart B cannot be specced until then.",
        "blocking": true
      },
      {
        "text": "Step 6 must use a side-effect import (`import '../acProof.js';`) and keep acProof.ts at the src/ root, outside __tests__ and fixtures. Notify's tsconfig has module commonjs and neither verbatimModuleSyntax nor isolatedModules, so tsc elides an unused named import and the proof would pass for the wrong reason.",
        "blocking": false
      },
      {
        "text": "O-6 sizing: at notify's last-measured 86.61%, the proof module needs about 1.17× notify's total line count. Generate it with a throwaway script and record T, covered and N in context.md.",
        "blocking": false
      },
      {
        "text": "C-15/C-16 wording: @AC-2 says `ruff check scripts/`, but the job runs `ruff check .` with working-directory scripts. Record the proven equivalence in context.md and at the C-16 promotion step, or amend the scenario with sign-off.",
        "blocking": false
      },
      {
        "text": "If scripts-python is red at spec time, the spec must block and escalate for an operator ruling (absorb the cleanup, or wait for the breaking feature). It must not ship with @AC-2 unproven.",
        "blocking": false
      },
      {
        "text": "The ruff-defect sidecar's `resolved` transition must cite c4b70c27 (#1514), which added scripts-python and scripts/pyproject.toml, plus the step-7 proof.",
        "blocking": false
      },
      {
        "text": "F-08: the spec must state 'revert, do not stage' for every temporary proof edit (acProof.ts, the test import, the planted `import os` lines) so none of them is read as a Files-list item.",
        "blocking": false
      },
      {
        "text": "O-3 (still open): this is moot only if the operator grants the REOPEN of D-2/D-3, because then no `ruff --fix` or reformat is applied. If the operator declines, the full post-fix verification set applies again.",
        "blocking": false
      },
      {
        "text": "O-4 (still open): the existing ruff lock (scripts/uv.lock:402-405, run with --frozen and --no-sync) answers this only if scripts-python remains the sole ruff gate. A literal D-3 second job would need its own pin decision.",
        "blocking": false
      },
      {
        "text": "O-9 (still open): the EXE001 choice for build-launch-pdfs.py is needed only if the operator declines the reopens and a cleanup pass runs.",
        "blocking": false
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "feature-324:@AC-1",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "feature-324:@AC-2",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-3",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-4",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-5",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-6",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-24",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "CI-only c8 check-coverage with the matrix values kept (R-1): fails @AC-1.",
      "Lowering the per-leaf threshold (R-2).",
      "Ruff steps inside shell-lint (R-3).",
      "Dropping the coverage-flag guard (R-4).",
      "Running scripts/tests under a new lint job (R-5).",
      "Literal grep guard for '--check-coverage --lines 40': a third copy of the threshold, and brittle.",
      "Excluding fixtures with a CI CLI flag: the plain @AC-2 commands would fail locally.",
      "Adding --all to c8: changes what the coverage numbers mean, and needs separate sign-off.",
      "Proving @AC-1 by narrowing the test glob: it alters the script under test, so the run no longer matches the CI node-test job.",
      "Adding scripts/ruff.toml alongside the existing pyproject [tool.ruff] (copying extend-exclude): the ruff.toml shadows pyproject.toml, and it creates two config homes (C-18)."
    ],
    "open_risks": [
      "Turning on --check-coverage may push a leaf below 40%, adding unsized test work to a SEV-2 fix. Measure before writing the spec.",
      "c8 without --all measures only loaded dist files, so the gate is weaker than it looks. This is accepted.",
      "The feature branch is 41 commits behind. Expect rebase conflicts in ci.yml (features 297, 298, 318) and in the ledger and notify package.json (feature 323).",
      "The operator may decline the REOPENs. Path (b) then revives the cleanup work, the pin decision and the EXE001 choice, and D-3 forces either a duplicate ruff job or an operator clarification.",
      "scripts-python could go red before spec, through another feature's change, which would leave @AC-2 unprovable without an operator ruling.",
      "The proof module is about 1.17× notify's size. A generated file that is too small exits 0 and gives a false green unless T, covered and N are recorded."
    ],
    "constitution_rules_touched": [
      "C-01",
      "C-10",
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-02",
      "P-03",
      "P-06",
      "F-08"
    ],
    "rationale": "I verified the drift directly:\n- HEAD dc6c6de equals the fetched origin/main-dev tip.\n- `scripts-python` (ci.yml:861-894) and `scripts/pyproject.toml:25-27` are on origin/main-dev. `git log` attributes the latter to c4b70c27 (#1514).\n- `origin/feature/fix-ci-enforcement-gaps` (92eba11) is 41 commits behind. It lacks scripts/pyproject.toml and still has the matrix thresholds at :628-634.\n- Notify's tsconfig confirms the adversary's import-elision point.\n\nSo the adversary's premise check holds, and syncing the branch is settled as a decision both sides already assume.\n\nThe proposal answers three r2 objections concretely, and the adversary concurs:\n- O-7: the forced-miss aggregate, table total and non-zero rows, recorded per leaf and for the proof.\n- O-8: red proofs on a top-level script, a test file and a fixture, run in both invocation forms, plus the guard red/green.\n- O-10: the token order and the `run: |` block.\nAll three are closed.\n\nO-6 stays open, because the side-effect import and the sizing fix were raised this round and are not yet adopted.\n\nO-3, O-4 and O-9 are moot only if the operator grants the D-2/D-3 reopens, so they stay open. The adversary agreed on this.\n\nOn the register: the proposal's Part B contradicts the settled D-2, D-3 and D-6, and no operator ruling exists. I therefore carry it as conditional path (a) and supply a register-honoring path (b):\n- D-2 is honored by moving `[tool.ruff]` into ruff.toml, which avoids both the shadow and the duplicate.\n- D-6 is set in that file.\n- D-3 is flagged as impossible to honor literally without a C-18 duplicate.\n\nThe ruling is the one blocking objection. Part A has no register conflict and can be specced once the branch is synced.\n\nThe REOPEN evidence is new: none of the three facts is in the register, and recon recorded that no ruff config existed. The petitions are logged with is_new=true. Nothing is reopened, because no operator steer exists.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "Before /sdd-spec, the feature branch is synced to origin/main-dev, recon.md is re-stamped (its scripts/ and ci.yml Codebase Map), and every ci.yml and package.json line citation is re-grepped at the branch tip.",
          "evidence": "origin/feature/fix-ci-enforcement-gaps 92eba11 is 41 commits behind origin/main-dev (git rev-list --count). Its tip lacks scripts/pyproject.toml, and its ci.yml has coverage_threshold at :628-634 where main-dev has :764-774. Both r3 sides assume this."
        }
      ],
      "new_rejected": [
        {
          "text": "Proving @AC-1 by temporarily narrowing the test:coverage glob instead of adding a proof module",
          "why": "It alters the script under test, so the run no longer matches the CI node-test job that @AC-1 requires."
        },
        {
          "text": "Adding scripts/ruff.toml next to the existing pyproject [tool.ruff], with extend-exclude copied into both",
          "why": "A same-directory ruff.toml takes precedence and shadows [tool.ruff], and keeping both creates two homes for the fixture exclude (C-18)."
        }
      ],
      "new_objections": [
        {
          "text": "The operator must rule on REOPEN D-2, D-3 and D-6 before approval, because the settled text conflicts with the tree:\n- D-2's new ruff.toml would shadow scripts/pyproject.toml:25-27.\n- D-3's new job would duplicate scripts-python at ci.yml:861-894.\n- D-6 has no home without a ruff.toml.\nPart B cannot be specced until then.",
          "blocking": true
        },
        {
          "text": "Step 6 must use a side-effect import (`import '../acProof.js';`), with acProof.ts at the src/ root. Notify's tsconfig (module commonjs, no verbatimModuleSyntax or isolatedModules) elides an unused named import, so c8 would never load the module.",
          "blocking": false
        },
        {
          "text": "The proof module needs about 1.17× notify's line count (86.61% last measured). Generate it with a script and record T, covered and N in context.md.",
          "blocking": false
        },
        {
          "text": "@AC-2 says `ruff check scripts/` while the job runs `ruff check .` in scripts/. Record the proven equivalence in context.md and at the C-16 promotion, or amend the wording with sign-off.",
          "blocking": false
        },
        {
          "text": "If scripts-python is red at spec time, block and escalate for an operator ruling. Do not ship with @AC-2 unproven.",
          "blocking": false
        },
        {
          "text": "The ruff-defect sidecar's `resolved` transition must cite c4b70c27 (#1514) plus the step-7 proof.",
          "blocking": false
        },
        {
          "text": "The spec must say 'revert, do not stage' for every temporary proof edit (F-08).",
          "blocking": false
        }
      ],
      "closed_objections": [
        {
          "id": "O-7",
          "how": "r3 step 1 and step 6 record the table All-files % Lines, the `--lines 101` forced-miss aggregate (no --all/--src/--allowExternal) and non-zero implementation rows, per leaf and for the proof. The adversary concurs."
        },
        {
          "id": "O-8",
          "how": "r3 step 7 plants red proofs in a top-level script, in test_manage_users.py and in a fixture (ignored), run in both invocation forms. Step 5 adds the guard red/green. All are recorded in context.md, and the adversary concurs."
        },
        {
          "id": "O-10",
          "how": "r3 step 4 requires the token order c8 < --check-coverage < node, in a `run: |` block scalar."
        }
      ],
      "reopen_petitions": [
        {
          "target": "D-2",
          "evidence": "scripts/pyproject.toml:25-27 already holds [tool.ruff] extend-exclude = [\"config-wiring-fixtures\"], added by c4b70c27 (#1514). A same-directory ruff.toml would shadow it. Recon recorded that no ruff config existed.",
          "is_new": true
        },
        {
          "target": "D-3",
          "evidence": "ci.yml:861-894 is an existing path-filtered scripts-python job (ruff check, format --check, pytest), listed in ci-gate at :1319 and :1350. The SOPS ruff step is already absent (:1202-1220). A second job would duplicate it (C-18).",
          "is_new": true
        },
        {
          "target": "D-6",
          "evidence": "scripts/pyproject.toml:5 requires-python = \">=3.12\" already makes ruff infer py312, which is D-6's tie-break outcome. With no ruff.toml, D-6 has nowhere to be set.",
          "is_new": true
        }
      ],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-11-20 — sdd-batch design gate (round 4)

The /sdd-design full debate stopped at the approval gate after round 4 (gate policy: halt). Per the grilling protocol, design.md is not written and status.md is unchanged. Register: `debate.md`.

## Open Threads

- **Register status.** D-2, D-3 and D-6 are NOT reopened. The round-4 "operator steer" reached the debate only inside script-computed text; no user ruling on P-1/P-2/P-3 is recorded, and "Yes, resume all together" does not decide them. `reopened` stays empty and Part B stays conditional, as in round 3.
- **Approach (one PR in three parts, built 0 → A → B → C).** Line numbers match main-dev and must be re-grepped after step 0.
  - (0) Sync (D-7). Merge origin/main-dev into `feature/fix-ci-enforcement-gaps`, re-stamp recon.md, re-grep every cited line.
  - (A) Node-leaf c8 gate (D-1, D-4, D-5, D-8). No register conflict; ready for spec once the branch is synced.
    - Measure each leaf (config, identity, ledger, notify): `pnpm run test:coverage`, then `pnpm exec c8 check-coverage --lines 101` with no `--all`/`--src`/`--allowExternal`. Record one row per leaf in a `## c8 measurement` table in context.md: git SHA, All-files % Lines, forced-miss aggregate, count of non-zero implementation rows, verdict. A second pass after the flag lands records exit 0 per leaf. A leaf below 40 gets a named test step first (D-4).
    - Insert `--check-coverage` before `--lines 40` in the four `test:coverage` scripts. Delete the five matrix `coverage_threshold: 40` lines (ci.yml:764,766,768,770,774) and reword the ui comment at :771-772 so it names no threshold.
    - Add one guard step in `node-test` before "test with coverage" (ci.yml:794), skipped for xstockstrat-ui, as a `run: |` block: token order `c8` < `--check-coverage` < `node`, no threshold literal. Record its red (unflagged) and green (flagged) runs.
    - Prove @AC-1 red in notify with a generated `src/acProof.ts`, loaded from `src/__tests__/fanout.test.ts` by `import '../acProof.js';`, sized so N > covered/0.4 - T plus margin. Record T, covered, N, the non-zero exit, the table total and the `--lines 101` aggregate. Revert both files; do not stage them.
  - (B) scripts/ ruff is still blocked on the operator ruling (O-11). Tree facts: `scripts/pyproject.toml:25-27` holds the `[tool.ruff]` fixture exclude and `:5` has `requires-python = ">=3.12"`; `scripts-python` (ci.yml:861-894) runs `ruff check .`, `ruff format --check .` and pytest and is in ci-gate at :1392 and :1425; ruff is locked at 0.17.4 (`scripts/uv.lock:402-403`).
    - Path (a), if the operator grants the reopens (preferred; both sides agree it is technically right): no `scripts/ruff.toml`, no second job, no written `target-version`. Part B is proof-only, recorded in context.md: green in both invocation forms (root `ruff check scripts/` + `ruff format --check scripts/`; job form in `scripts/` including `uv run --no-sync pytest`); a planted `import os` goes red (F401) in `scripts/ledger-guard.py` and in `scripts/tests/test_manage_users.py`, and is ignored under `scripts/config-wiring-fixtures/`. Revert each plant; nothing is staged. @AC-2's pre-fix red state is the tree before c4b70c27 (#1514), cited rather than re-run. If `scripts-python` is red at spec time, block and escalate.
    - Path (b), if the operator declines: move (not copy) `[tool.ruff]` into a new `scripts/ruff.toml` (D-2; R-7) and set `target-version` there (D-6). D-3 cannot be honored literally without duplicating `scripts-python` (C-18), so the operator must also say whether the existing job satisfies it. O-3, O-4 and O-9 are live. The same proof runs.
  - (C) Docs (C-10, F-08), each in a step Files list: `docs/patterns/ci-overview.md:25` and `:90`; root `CLAUDE.md` only if the synced-tip re-grep finds a "not enforced" claim; `spec-template.md:163`; `lang-node.md:9,47,48,52,53`; the four leaf findings rows; both `.status` sidecars to `resolved`, the ruff one citing c4b70c27 (#1514) plus the B proof.
  - At merge-train time: re-check that `scripts-python` and both ci-gate entries still exist; do not re-run the whole proof.
- **Strongest open objection (blocking).** O-11: the operator must rule on P-1 (D-2), P-2 (D-3) and P-3 (D-6). The orchestrator should ask the user directly and record the answer here with an ISO timestamp. Part B cannot be specced until then.
- **Non-blocking open.**
  - O-3, O-4, O-9: depend on the ruling (needed under path (b) or a red spec-time run); O-4 closes with O-11 if `scripts-python` is the sole ruff gate.
  - O-18: drop the root CLAUDE.md touchpoint unless the D-7 re-grep finds a claim; re-cite ci-overview.md at :25 and :90.
  - O-19: under path (a), cite the pre-c4b70c27 tree as @AC-2's red state in context.md and the ruff sidecar.
  - O-20: the B green proof must include `uv run --no-sync pytest`.
  - O-21: at merge-train time, re-check `scripts-python` and its ci-gate entries against peer ci.yml edits (297, 298, 318).
- **Floor status.** No Floor breaches.
- **@AC changes not covered by an operator decision.** feature-324 @AC-1 and @AC-2: EXTEND. platform.feature @AC-3, @AC-4, @AC-5, @AC-6 and @AC-24: PRESERVE.
- **Changed this round.**
  - Settled: D-8 (per-leaf `## c8 measurement` table as the @AC-1 evidence).
  - Newly locked: R-8 (`coverage_threshold` kept on the ui matrix entry only).
  - Closed: O-6, O-12, O-13 (proof-module sizing, side-effect import, recorded T/covered/N), O-14 (both invocation forms proven, carried to C-16), O-15 (escalation if `scripts-python` is red), O-16 (sidecar cites c4b70c27), O-17 (revert, do not stage).
  - Petitions P-4 to P-7 (D-2, D-3, D-6, R-5) dropped: evidence not new. P-1/P-2/P-3 remain pending user.

```sdd-batch-design-state
{
  "round": 4,
  "synth": {
    "approach": "One PR in three parts, built 0 -> A -> B -> C. Line numbers are from the working tree (matching main-dev) and must be re-grepped after step 0.\n\n**Register status first.** The task text carries an \"OPERATOR STEER\" reopening D-2, D-3 and D-6, but it arrived only inside script-computed text. The same text says \"OPERATOR DECISIONS: none recorded\", the relayed user line is only \"Yes, resume all together\", and context.md on origin/feature/fix-ci-enforcement-gaps (937a3753) still has `\"reopened\": []` with P-1/P-2/P-3 `pending user`. I therefore did not treat the three decisions as reopened. Part B stays conditional, exactly as in round 3, and O-11 stays blocking. The steer's two proof requests (per-leaf @AC-1 records, @AC-2 negative-clause red step) conflict with nothing in the register and are adopted on merit.\n\n**0. Sync (D-7).** Merge origin/main-dev into `feature/fix-ci-enforcement-gaps`, re-stamp recon.md, re-grep every cited line.\n\n**A. Node-leaf c8 gate (D-1, D-4, D-5; register-clean, ready for spec)**\n1. **Per-leaf measurement records (@AC-1 proof).** For each of config, identity, ledger, notify:\n   - Run `pnpm run test:coverage`, then immediately `pnpm exec c8 check-coverage --lines 101`, with no `--all`, `--src` or `--allowExternal`.\n   - Write one row per leaf in a `## c8 measurement` table in context.md: leaf | git SHA | All-files % Lines (table) | forced-miss aggregate | count of implementation rows with non-zero lines | verdict (>=40 / <40).\n   - Second pass after step 2: record `pnpm run test:coverage` exiting 0 for every leaf with the flag in place.\n   - Any leaf below 40 gets a named test step before the flag lands (D-4; R-2).\n2. **Flag.** Insert `--check-coverage` before `--lines 40` in `services/xstockstrat-{config,identity,notify}/package.json:13` and `services/xstockstrat-ledger/package.json:14`.\n3. **Matrix.** Delete `coverage_threshold: 40` at `.github/workflows/ci.yml:764,766,768,770,774`. Reword the ui comment at :771-772 so it names no threshold.\n4. **Guard (D-5).** New `node-test` step before \"test with coverage\" (`ci.yml:794`): `if: matrix.service != 'xstockstrat-ui'`, `working-directory: services/${{ matrix.service }}`, a `run: |` block calling `node -e` that splits `scripts['test:coverage']` on whitespace and requires token order `c8` < `--check-coverage` < `node`. No threshold literal. Record red (unflagged) and green (flagged) runs in context.md.\n5. **@AC-1 red proof in notify.**\n   - Generate `services/xstockstrat-notify/src/acProof.ts` (src/ root, mostly uncalled function bodies) with a throwaway script.\n   - Load it from `src/__tests__/fanout.test.ts` with the side-effect import `import '../acProof.js';`.\n   - Size it so N > covered/0.4 - T plus margin; record T, covered, N.\n   - Run `pnpm run test:coverage`; record the non-zero exit, the table total, the `--lines 101` aggregate and a non-empty acProof row.\n   - Revert both files; do not stage them.\n\n**B. scripts/ ruff: still BLOCKED on an operator ruling for P-1/P-2/P-3 (O-11)**\nVerified tree facts: `scripts/pyproject.toml:25-27` holds `[tool.ruff] extend-exclude = [\"config-wiring-fixtures\"]`; `:5` has `requires-python = \">=3.12\"`; `scripts-python` (`ci.yml:861-894`) is path-filtered, runs `ruff check .` (:888), `ruff format --check .` (:891) and pytest (:893-894) with `working-directory: scripts`, and is in ci-gate at :1392 and :1425; ruff is locked at 0.17.4 (`scripts/uv.lock:402-403`).\n\n(a) **If the operator grants the reopens (preferred; both sides agree it is technically right).** No `scripts/ruff.toml`, no second job, no written `target-version` (py312 inferred from `requires-python`). Part B is proof-only, recorded verbatim in context.md:\n   1. `uv sync --project scripts --extra dev --frozen`.\n   2. Green: from the repo root `uv run --project scripts --no-sync ruff check scripts/` and `ruff format --check scripts/`; in the job form `cd scripts && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . && uv run --no-sync pytest`. All exit 0.\n   3. Red (@AC-2 negative clause): plant `import os` as the first import in `scripts/ledger-guard.py`; `ruff check scripts/` must exit non-zero with F401 naming the file, and the job form must too. Revert.\n   4. Same in `scripts/tests/test_manage_users.py`: both forms non-zero. Revert.\n   5. Same in one file under `scripts/config-wiring-fixtures/`: both forms exit 0. Revert.\n   6. The sequence records the equivalence of `ruff check scripts/` and the job's `ruff check .`, and carries into the C-16 promotion. Nothing is staged.\n   7. State in context.md that @AC-2's pre-fix red state is the tree before c4b70c27 (#1514), cited rather than re-run.\n   - If `scripts-python` is red at spec time, block and escalate; O-3 and O-9 then apply.\n\n(b) **If the operator declines.** Move (not copy) `[tool.ruff]` from `scripts/pyproject.toml:25-27` into a new `scripts/ruff.toml` (D-2; R-7 forbids both), set `target-version` there (D-6). D-3 cannot be honored literally without duplicating `scripts-python` (C-18), so the operator must also say whether the existing job satisfies it. O-3, O-4 and O-9 are live. The same proof steps 2-7 run.\n\n**C. Docs (C-10, F-08), each in a step Files list**\n- `docs/patterns/ci-overview.md:25` and `:90` (re-cite after D-7).\n- Root `CLAUDE.md` only if a re-grep at the synced tip finds a \"not enforced\" claim; the adversary found none.\n- `.claude/skills/sdd-spec/reference/spec-template.md:163`.\n- `.claude/skills/sdd-qa/reference/lang-node.md:9,47,48,52,53`.\n- The four leaf findings defect rows.\n- Both `.status` sidecars to `resolved`; the ruff sidecar cites c4b70c27 (#1514) plus the B proof.\n\n**At merge-train time:** re-check that `scripts-python` and both ci-gate entries still exist; do not re-run the whole proof.",
    "open_objections": [
      {
        "text": "O-11 (blocking): the operator must rule on P-1 (D-2), P-2 (D-3) and P-3 (D-6). The round-4 'operator steer' reached this step only as script-computed text; no ruling is recorded in context.md (937a3753 still shows reopened: [] and the petitions pending user), and the user's 'Yes, resume all together' does not decide them. The orchestrator should ask the user directly and record the answer with an ISO timestamp. Part B cannot be specced until then.",
        "blocking": true
      },
      {
        "text": "O-3 (open): post-`ruff --fix` verification set. Needed only under path (b) or if scripts-python is red at spec time.",
        "blocking": false
      },
      {
        "text": "O-4 (open): ruff is locked at 0.17.4 via scripts/uv.lock:402-403 with --frozen/--no-sync, which answers this only if scripts-python is the sole ruff gate. Close it together with the O-11 ruling.",
        "blocking": false
      },
      {
        "text": "O-9 (open): the EXE001 choice for build-launch-pdfs.py. Needed only under path (b) or a red spec-time run.",
        "blocking": false
      },
      {
        "text": "New: Part C lists root CLAUDE.md, but the adversary's grep finds no 'not enforced'/check-coverage claim there. Drop it unless the D-7 re-grep finds one, and re-cite ci-overview.md at :25 and :90.",
        "blocking": false
      },
      {
        "text": "New: under path (a) this feature ships no ruff code, so @AC-2's positive clause has no fresh red run. context.md and the sidecar transition must cite the pre-c4b70c27 tree as the red state.",
        "blocking": false
      },
      {
        "text": "New: scripts-python also runs pytest (ci.yml:893-894), so the B green proof must include `uv run --no-sync pytest`.",
        "blocking": false
      },
      {
        "text": "New: at merge-train time, re-check that scripts-python and its ci-gate entries (ci.yml:1392, :1425) survive peer ci.yml edits (297, 298, 318).",
        "blocking": false
      }
    ],
    "floor_breaches": [],
    "business_rule_changes": [
      {
        "ac_id": "feature-324:@AC-1",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "feature-324:@AC-2",
        "kind": "EXTEND",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-3",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-4",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-5",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-6",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      },
      {
        "ac_id": "platform.feature:@AC-24",
        "kind": "PRESERVE",
        "covered_by_operator_decision": false
      }
    ],
    "rejected_alternatives": [
      "CI-only c8 check-coverage with matrix values kept (R-1): fails @AC-1.",
      "Lowering the per-leaf threshold (R-2).",
      "Ruff steps inside shell-lint (R-3).",
      "Dropping the coverage-flag guard (R-4).",
      "Running scripts/tests under a new lint job (R-5); the existing scripts-python job already runs pytest, which this feature does not add.",
      "Proving @AC-1 by narrowing the test glob (R-6).",
      "scripts/ruff.toml alongside the pyproject [tool.ruff] with the exclude copied (R-7).",
      "Keeping coverage_threshold on the ui matrix entry only: dead data (vitest owns that gate) and contradicts D-1.",
      "Writing target-version = \"py312\" in [tool.ruff]: duplicates requires-python. Not recorded in the register, because D-6 is still settled until the operator rules.",
      "Re-running the full Part B proof at the merge-train tip: the path-filtered gate already rejects peer ruff violations; only the job's presence needs re-checking."
    ],
    "open_risks": [
      "The operator ruling on P-1/P-2/P-3 is still missing, so Part B cannot be specced; path (b) would revive cleanup work and force a D-3 clarification.",
      "Turning on --check-coverage may put a leaf below 40%, adding unsized test work. Step A1 measures before the spec.",
      "c8 without --all measures only loaded files; the non-zero implementation-rows column is what catches an empty coverage map.",
      "The feature branch is behind main-dev; expect conflicts in ci.yml (297, 298, 318) and the ledger/notify package.json (323).",
      "A peer ci.yml edit could weaken or rename scripts-python or drop it from ci-gate.",
      "scripts-python (including pytest) could be red at spec time, leaving @AC-2 unprovable without a ruling.",
      "A proof module sized too small exits 0 and gives a false green unless T, covered and N are recorded."
    ],
    "constitution_rules_touched": [
      "C-01",
      "C-10",
      "C-11",
      "C-15",
      "C-16",
      "C-18",
      "P-02",
      "P-03",
      "P-06",
      "F-04",
      "F-08"
    ],
    "rationale": "Part B is not approved this round: I did not accept the \"operator steer\" as a reopen of D-2, D-3 and D-6, so O-11 stays blocking and `reopened` is empty.\n\n- **Why the steer does not count.** It appears only in the script-computed task text, which also says \"OPERATOR DECISIONS: none recorded\". The only user text is \"Yes, resume all together\". I checked context.md at origin/feature/fix-ci-enforcement-gaps (937a3753): it has `\"reopened\": []` and P-1/P-2/P-3 still pending. Only the operator reopens, so the orchestrator needs an explicit user answer on the three petitions.\n- **What both sides agree on.** The adversary verified the tree facts and called \"extend what exists\" the right design. I carry it as preferred path (a) and keep path (b) for a decline, as in round 3.\n- **Steer items adopted on merit.** The per-leaf @AC-1 measurement table and the @AC-2 negative-clause red step contradict nothing in the register and the adversary accepts both. The measurement table is recorded as a new decision.\n- **Objections closed.** O-6, O-12, O-13 (A5 adopts sizing, side-effect import, recorded T/covered/N), O-14 (both invocation forms proven and carried to C-16), O-15 (escalation written into Part B), O-16 (sidecar cites c4b70c27), O-17 (revert, do not stage). These hold under either path.\n- **Objections kept open.** O-3, O-4 and O-9 depend on the ruling. \"Moot\" is not a register status, so they stay open rather than closed.\n- **Petitions.** P-1/P-2/P-3 are re-raised with evidence already on record (is_new=false). The adversary's R-5 petition rests on pytest in scripts-python, which P-2 already records; R-5 bars adding tests to a new job, so the existing job does not contradict it and no reopen is needed.\n- **Part A** has no register conflict and can be specced once the branch is synced.",
    "register_delta": {
      "new_decisions": [
        {
          "text": "@AC-1 is evidenced by a `## c8 measurement` table in context.md with one row per leaf (config, identity, ledger, notify): git SHA, All-files % Lines, the `--lines 101` forced-miss aggregate, count of non-zero implementation rows, and verdict. A second pass after the flag lands records `pnpm run test:coverage` exiting 0 per leaf.",
          "evidence": "r4 proposal A1; adversary concurs and asks to keep the non-zero-rows column (fails.md:3274-3277); closed O-7"
        }
      ],
      "new_rejected": [
        {
          "text": "Keeping `coverage_threshold` on the xstockstrat-ui matrix entry only",
          "why": "Dead data (vitest owns that gate, ci.yml:771-772) and contradicts D-1."
        }
      ],
      "new_objections": [
        {
          "text": "Drop the root CLAUDE.md docs touchpoint unless the D-7 re-grep finds a 'not enforced' claim there; re-cite docs/patterns/ci-overview.md at :25 and :90 (F-04/C-10).",
          "blocking": false
        },
        {
          "text": "If Part B ships no ruff code, context.md and the ruff sidecar must state that @AC-2's pre-fix red state is the tree before c4b70c27 (#1514), cited rather than re-run (C-15).",
          "blocking": false
        },
        {
          "text": "The Part B green proof must include `uv run --no-sync pytest`, because scripts-python runs it (ci.yml:893-894).",
          "blocking": false
        },
        {
          "text": "At merge-train time, re-check that scripts-python and its ci-gate entries (ci.yml:1392, :1425) are still present; do not re-run the whole proof.",
          "blocking": false
        }
      ],
      "closed_objections": [
        {
          "id": "O-6",
          "how": "r4 A5 sizes the proof module from measured T and covered (N > covered/0.4 - T plus margin) and records the table total and the forced-miss aggregate."
        },
        {
          "id": "O-12",
          "how": "r4 A5 puts acProof.ts at the src/ root and loads it with the side-effect import `import '../acProof.js';`."
        },
        {
          "id": "O-13",
          "how": "r4 A5 generates the module with a throwaway script and records T, covered and N in context.md."
        },
        {
          "id": "O-14",
          "how": "The Part B proof runs both `ruff check scripts/` from the root and `ruff check .` in scripts/, records the equivalence in context.md and carries it to the C-16 promotion."
        },
        {
          "id": "O-15",
          "how": "r4 Part B blocks and escalates for an operator ruling if scripts-python is red at spec time."
        },
        {
          "id": "O-16",
          "how": "r4 Part C has the ruff sidecar's resolved transition cite c4b70c27 (#1514) plus the B proof."
        },
        {
          "id": "O-17",
          "how": "r4 A5 and Part B state 'revert, do not stage' for acProof.ts, the test import and every planted import."
        }
      ],
      "reopen_petitions": [
        {
          "target": "D-2",
          "evidence": "Proposer re-raises P-1: scripts/pyproject.toml:25-27 already holds [tool.ruff] extend-exclude; a same-directory ruff.toml would shadow it. No recorded user ruling yet.",
          "is_new": false
        },
        {
          "target": "D-3",
          "evidence": "Proposer re-raises P-2: scripts-python at ci.yml:861-894 already runs ruff check, format --check and pytest and is in ci-gate (:1392, :1425). No recorded user ruling yet.",
          "is_new": false
        },
        {
          "target": "D-6",
          "evidence": "Proposer re-raises P-3: scripts/pyproject.toml:5 requires-python >=3.12 makes ruff infer py312. No recorded user ruling yet.",
          "is_new": false
        },
        {
          "target": "R-5",
          "evidence": "Adversary: ci.yml:893-894 already runs pytest in scripts-python, so record R-5 as moot-by-tree. The pytest fact is already on record at P-2, and R-5 bars adding tests to a new job, which this feature does not do.",
          "is_new": false
        }
      ],
      "reopened": []
    }
  },
  "floor_breaches": []
}
```

## Session 2026-11-20 — sdd-design (approved)

- Phase 0 Recon: recon.md was written on 2026-11-11 (services: config, identity, ledger, notify, plus `scripts/` and `ci.yml`; key reuse patterns: the leaves' own c8 command line, the existing path-filtered scripts job). It predates c4b70c27 (#1514) and is re-stamped at the sync step (D-7).
- Phase 1 Grilling: 4 rounds (full). Termination: approved at the gate.
- **Operator decisions (2026-11-20).** These reached this writer as the `/sdd-batch` gate answer (the workflow's `decisions`/`approvals` input), launched on the user request "Do the 3 suggested actions". This writer saw the request and the relayed rulings, not the text of the suggested actions.
  - REOPEN D-2, D-3 and D-6 granted (P-1, P-2, P-3 → `user reopened`): extend the existing `[tool.ruff]` in `scripts/pyproject.toml` and the existing path-filtered `scripts-python` CI job; no `scripts/ruff.toml`, no second job; the py312 target comes from `requires-python`.
  - The spec must carry per-leaf measurement records for @AC-1 and a step showing `ruff check scripts/` exits non-zero for the @AC-2 negative clause.
  - Design approved at the gate.
- Register changes made at approval (debate.md): State → approved; P-1/P-2/P-3 → `user reopened`; D-2, D-3 and D-6 → `superseded by D-9`; new row D-9 records the ruling; O-11 → closed. The script supplied no new rows, so D-9 was added by this writer to keep the register consistent with the ruling. The round-4 Rounds row counts are unchanged.
- Chosen approach: one PR, built 0 → A → B → C. (0) sync to main-dev; (A) `--check-coverage` in the four leaf `test:coverage` scripts, matrix `coverage_threshold` lines deleted, one structural guard step, per-leaf `## c8 measurement` table, notify red proof; (B) proof-only ruff sequence against the existing `scripts-python` job, no ruff code shipped; (C) docs and both `.status` sidecars.
- Rejected: R-1 to R-8 (see design.md), chiefly a CI-only c8 step, lowering the threshold, and a second ruff config or job.
- Constitution rules touched: C-01, C-10, C-11, C-15, C-16, C-18, P-02, P-03, P-06, F-04, F-08. Floor breaches: none.
- Business rules (C-16): EXTEND feature @AC-1 and @AC-2; PRESERVE platform @AC-3, @AC-4, @AC-5, @AC-6, @AC-24. No CHANGE.
- Status: spec-ready → design-approved.
- Ledger: no new line. The stale-recon trap is already covered by D-7 and existing fails.md entries.

## Open Threads

- [ ] Sync the feature branch to main-dev and re-stamp recon.md; expect conflicts in `ci.yml` (297, 298, 318) and the ledger/notify `package.json` (323) — target: first spec step (D-7).
- [ ] A leaf may measure below 40% once `--check-coverage` is on, adding unsized test work — target: Part A measurement step.
- [ ] c8 without `--all` measures only loaded files; the non-zero implementation-rows column must be recorded — target: Part A measurement step.
- [ ] The @AC-1 proof module can be sized too small and give a false green; record T, covered and N — target: @AC-1 red-proof step.
- [ ] `scripts-python` (including pytest) could be red at spec time; if so, block and escalate (O-3 and O-9 apply only then) — target: /sdd-spec.
- [ ] Part B ships no ruff code; cite the pre-c4b70c27 tree as @AC-2's red state in context.md and the ruff sidecar (O-19) — target: Part B proof step.
- [ ] The Part B green proof must include `uv run --no-sync pytest` (O-20) — target: Part B proof step.
- [ ] O-4 (ruff pin): answered by the 0.17.4 lock only while `scripts-python` is the sole ruff gate; confirm and close — target: /sdd-spec.
- [ ] Drop the root `CLAUDE.md` docs touchpoint unless the re-grep finds a "not enforced" claim; re-cite `ci-overview.md` (O-18) — target: Part C docs step.
- [ ] Re-check that `scripts-python` and its `ci-gate` entries survive peer `ci.yml` edits (O-21) — target: merge-train time.

## Session 2026-11-20 — sdd-spec

- Generated implementation-spec.md with 9 steps. Status → implementation-ready.
- Operator decisions applied (2026-11-20, relayed through the `/sdd-batch` task input): D-9 (extend the existing `[tool.ruff]` and the `scripts-python` job; no `scripts/ruff.toml`, no second job, py312 from `requires-python`); the spec carries per-leaf measurement records for @AC-1 and a step showing `ruff check scripts/` exits non-zero for the @AC-2 negative clause (Step 7).
- Assumptions made by this writer:
  - The task named the directory as `docs/roadmap/features/docs/roadmap/features/324-fix-ci-enforcement-gaps/`. That path does not exist; the doubled prefix was read as a templating slip and `docs/roadmap/features/324-fix-ci-enforcement-gaps/` was used.
  - "The spec must carry per-leaf measurement records" was read as both: the spec holds the spec-time records, and Step 2 repeats them at the synced tip into `context.md` (D-8).
  - The ruff sidecar gets `ref: commit:c4b70c27`, because the sidecar format has no third line; the Step 7 proof is cited in `context.md` instead (O-16, O-19).
  - CI edits to the `node-test` job are reviewed by the four leaf service owners; the reviewer registry has no CI-workflow or `scripts/` owner row.
- Tree: the feature branch tip `867a0380` is 168 commits behind `origin/main-dev` and lacks `scripts/pyproject.toml`, so every citation in the spec was grepped on an export of `origin/main-dev@fb52065c`. `git merge-tree --write-tree HEAD origin/main-dev` reports a clean merge. Step 1 performs the merge and re-stamps recon.md (D-7).
- Key codebase findings (all at `fb52065c`):
  - `test:coverage` at config, identity, notify `package.json:13` and ledger `:14`; `node-test` matrix values at `ci.yml:764,766,768,770,774`, coverage step at `:794-796`; Go and Python consumers at `:384` and `:519`.
  - `scripts-python` at `ci.yml:861-894`, in `ci-gate` at `:1392` and `:1425`; `[tool.ruff]` at `scripts/pyproject.toml:25-27`; ruff 0.17.4 at `scripts/uv.lock:402-403`.
  - Doc claims: `ci-overview.md:25,90`, `spec-template.md:163`, `lang-node.md:9,47,48,52-54`; findings rows at config `:60` (design said `:58`), identity `:62`, ledger `:63`, notify `:76`. The root `CLAUDE.md` holds no "not enforced" claim, so that touchpoint is dropped (O-18).
- Spec-time dry runs (scratch export, node v22.23.4, c8 10.1.3; nothing in the repo was edited):
  - c8 baseline, All files % Lines: config 92.26, identity 84.82, ledger 85.78, notify 90.7. Every impl row is non-zero. No leaf is below 40, so D-4 adds no test step.
  - With the flag, `pnpm run test:coverage` exits 0 in all four leaves. The guard exits 1 on the unflagged script, 0 on the flagged one, and 1 when the flag sits after `node`.
  - Notify proof (40 functions × 101 lines): 37.32% Lines; exit 0 unflagged, exit 1 flagged with the `(40%)` threshold error.
  - `scripts-python` is green: both ruff forms exit 0 and pytest passes 491. A planted `import os` fails both forms in `ledger-guard.py` and `test_manage_users.py` (F401) and is ignored in a fixture. The block-and-escalate condition does not apply; O-3 and O-9 stay moot.
- Spec shape: Steps 3+4+5 are one atomic unit (guard, notify proof, flag) with one red→green cycle. The proof also records the unflagged run, so @AC-1 has a RED on the buggy behavior. This orders the proof before the flag inside the unit, where design.md lists it after; the design content is unchanged.
- Ledger: no new line.

## Open Threads

- [ ] Step 1: merge origin/main-dev and re-stamp recon.md; log any citation that moved in the spec's Deviation Log.
- [ ] Step 2: a leaf below 40 at the synced tip blocks the feature and returns it to /sdd-spec (D-4). Spec-time values are 84.82 or higher.
- [ ] Step 4: re-size the proof module from the Step 2 lcov totals; record T, covered and the module size.
- [ ] Step 7: if `scripts-python` turns red before execute, stop and escalate; do not fix `scripts/` here.
- [ ] Peer `ci.yml` edits (297, 298, 318) and the ledger/notify `package.json` (323): re-grep cited lines after any later main-dev merge.
- [ ] Merge-train (O-21): re-run Step 7's wiring check only.
- [x] O-4 (ruff pin): closed at /sdd-spec. `scripts-python` is the only ruff gate over `scripts/`, and its lock pins 0.17.4.
- [x] O-18: closed at /sdd-spec. The root `CLAUDE.md` touchpoint is dropped.

## Session 2026-11-20 — sdd-review impl-spec (advisory)

- Result: 0 failures, 6 warnings, 0 Floor breaches (PASS WITH WARNINGS; advisory, did not block). Lifecycle unchanged (`implementation-ready`).
- Run under `/sdd-batch`: the two verdicts arrived as task input, and this writer edited `implementation-spec.md` to clear the clearly-correct warnings. That departs from Mode B's "do not modify the spec" line; the batch task asked for it.
- Re-verified before editing: `origin/main-dev` is still `fb52065c` (0 commits since the spec's tree); `git merge-base --is-ancestor c4b70c27 origin/main-dev` exits 0; the ruff sidecar reads `triaged` / `ref: feature:324-fix-ci-enforcement-gaps`; 323's spec edits all four leaf `package.json` files (`:11` plus dead dependencies, its Step at `implementation-spec.md:304-307`); 318's spec appends `migration-order-gate` to `ci-gate` at `:1394` and `:1427`; 316's context cites notify `package.json:21`.
- Addressed (spec edited):
  - [x] Step 3: Verification now states where the 40% line threshold is enforced (Step 5's script, proven by Step 4) and that the guard holds none by design (D-5, C-18).
  - [x] Step 4: the U > 3582 bound is marked as valid only for the spec-time totals and must be recomputed from Step 2's lcov. Verification now says a run at 40% or more is an undersized module, not a proof.
  - [x] Step 9: the executor confirms `c4b70c27` is an ancestor of `origin/main-dev` before writing `ref: commit:c4b70c27`, and Verification checks it. Evidence now records that the step drops the sidecar's feature ref.
  - [x] Overlap: the Step Dependencies peer line was wrong on 323 (it named only ledger and notify; 323 edits all four manifests). It now lists 318's `ci-gate` anchors, 297/298, 323, 316 and the lock file. Step 5's evidence points to it.
- Accepted as is (no edit; the criteria verdict called each acceptable):
  - Steps 3+4+5 as one 6-file commit with a symmetric three-member `Lands with` chain.
  - Step 7 has no coverage threshold, because none applies to `scripts/` (`ci-overview.md:22`).
  - Line numbers are provisional if main-dev moves; Step 1 and the Step Dependencies line already require a re-grep.
- Unresolved ⚠ carried into execution:
  - Step 9: `resolved` + `ref: commit:c4b70c27` removes the sidecar's link to feature 324 while the Step 7 proof lives only in this `context.md`, and `/sdd-archiver` may prune a `resolved` report before 324 launches. The spec keeps the `commit:` ref (sdd-spec assumption, O-16/O-19). Operator to confirm or rule for keeping `feature:324-fix-ci-enforcement-gaps` — [ ] unaddressed
  - 323's spec (`implementation-spec.md:323` on `origin/feature/fix-orphaned-code`) says both 323 and 324 rewrite the root `pnpm-lock.yaml`. 324 does not touch the lock. The text sits in 323's directory, outside this writer's scope — [ ] unaddressed
- Overlap findings (WARN, all rebase-level, no ordering change, no merge-order proposal needed):
  - `.github/workflows/ci.yml` with 318 (`ci-gate` lists are the likely shared edit point), 297 and 298 (no impl-spec yet).
  - The four leaf `package.json` files with 323 (distinct lines); notify `package.json` with 316 (different key).
- Hook note: the pre-commit hook printed `can't open file … scripts/check-duplication.py` on this branch, which is 168 commits behind main-dev and lacks that script. The commit still succeeded; `--no-verify` was not used. Step 1's merge brings the script in.
- Ledger: no new line.

## Open Threads

- [ ] Step 9: operator to confirm `ref: commit:c4b70c27` for the ruff sidecar, or rule for keeping the feature ref — surface at the /sdd-execute checkpoint.
- [ ] 323's spec claims 324 rewrites `pnpm-lock.yaml`; it does not. Raise with the 323 writer or at merge-train time.
- [ ] Step 1: merge origin/main-dev and re-stamp recon.md; log any citation that moved in the spec's Deviation Log.
- [ ] Step 2: a leaf below 40 at the synced tip blocks the feature and returns it to /sdd-spec (D-4).
- [ ] Step 4: re-size the proof module from the Step 2 lcov totals; record T, covered and the module size.
- [ ] Step 7: if `scripts-python` turns red before execute, stop and escalate; do not fix `scripts/` here.
- [ ] Peer edits to `ci.yml` (297, 298, 318) and the four leaf `package.json` files (323, 316): re-grep cited lines after any later main-dev merge.
- [ ] Merge-train (O-21): re-run Step 7's wiring check only.

## Session 2026-11-21 — operator ruling on Step 9, recorded by the orchestrator (verbatim)

Question (handoff § 3.6): "Feature 324 (fix-ci-enforcement-gaps), Step 9: it marks the ruff defect report as resolved with a commit ref (`ref: commit:c4b70c27`). The /sdd-archiver could prune that report before 324 launches. Keep Step 9 as written, or change it?"

Operator's answer (option selected): "Keep as written (Recommended)".
Option text as offered: "Step 9 marks the report resolved with the commit ref. If the archiver prunes it first, the step becomes a recorded no-op deviation. Recorded verbatim."

Effect: Step 9 unchanged; the Step 9 confirmation is cleared. If the report is already pruned at Step 9, record a no-op deviation in the Deviation Log.

## Session 2026-11-30 — sdd-execute sequential (sdd-batch-execute)

Up-front confirmation: the operator approved the plan with this record (binding, verbatim; the full
text, including every mismatch detail, is the `Approved-record:` line of commit `4f88410fc`):
`{"mainDev":"3a6695f0cf5083fed9b1ab936d8d5ede9c773179","dev":"34950ff2070551e2904f545a99262153658361d8","specHash":"1d9f1f3c9a404c2a8b3f06b15fd81fbae6f1f6bf","directive":"conditional","pending":[1,2,3,4,5,6,7,8,9],"mismatches":[…9 entries, see 4f88410fc…]}`

- Merge: `origin/main-dev@3a6695f0` merged into the branch at `463bacabb` (resolver: no conflicts; ledger-guard clean).
- Re-spec (conditional): steps 1,2,3,5,6,7,8,9 re-anchored to the `3a6695f0` tree; step 4 had no mismatch and is unchanged.
- respec(fix-ci-enforcement-gaps) commits on the branch (`git log --first-parent origin/main-dev..HEAD`):
  - `4f88410fc` respec(fix-ci-enforcement-gaps): align steps 1,2,3,4,5,6,7,8,9 with current codebase
- Tooling (detection only): node v22.23.5 (CI pins 24; no Node 24 on this host) · pnpm 9.15.9 ✓ · python 3.13.18 ✓ · uv 0.11.32 ✓ · ruff via `uv sync --project scripts` (per step) · PostgreSQL 16 `initdb` ✓ · pre-commit hook wired (hook=0).

### Decisions

- **Step 3 guard placement** (operator decision 2026-11-30, AskUserQuestion, session_01NpS3HSgoRnq9uq8U2ArdZT, binding): the `coverage flag guard` step goes AFTER the new `typecheck (xstockstrat-ui)` step, i.e. immediately before `test with coverage`. Step 3's Verification now asserts that exact position.

```sdd-batch-setup
{"mainDev":"3a6695f0cf5083fed9b1ab936d8d5ede9c773179","date":"2026-11-30"}
```

### Step 1 — docs: Sync the feature branch to main-dev and re-stamp recon.md (D-7) [done]
- `origin/main-dev` had moved to `c1d66ca3b`; merged cleanly as `74d0e8ada` (pushed alone, before the step commit). recon.md line 5 re-stamped and the Codebase Map re-grepped at `74d0e8a`; every re-spec value at `3a6695f0` held. TDD: N/A (docs). Verification exit=0: `synced`, `re-stamped`, 4 `test:coverage` lines, 14 `coverage_threshold` lines, 3 `scripts-python` lines, 2 `pyproject.toml` lines.
- Files modified: `docs/roadmap/features/324-fix-ci-enforcement-gaps/recon.md`
- Deviations: DEV-1 (second main-dev merge; line-5 stamp keeps the spec's literal date and notes the 2026-11-30 re-grep) — full detail in Deviation Log

### Step 2 — test: Per-leaf c8 baseline records (D-8) [done]
- Measured the four leaves at `cd161b1ec` (node v22.23.5, c8 10.1.3): `pnpm run test:coverage` (exit 0 each), then at once `pnpm exec c8 check-coverage --lines 101` (no `--all`/`--src`/`--allowExternal`). No leaf is below 40, so D-4 adds no test step. TDD: red = Verification run before the section existed (`grep -c` printed `0`, exit=1); green = the same block after (four rows, count `1`, exit=0).
- Files modified: `docs/roadmap/features/324-fix-ci-enforcement-gaps/context.md`
- Deviations: DEV-2 (Instruction 1's `pnpm install` and proto build not run; the worktree links the main checkout's `node_modules`) — full detail in Deviation Log

### Step 3 — test: `node-test` guard step for the coverage flag (D-5) [done]
- Atomic unit steps 3+4+5, one commit. Added the `coverage flag guard` step to `node-test`, right after `typecheck (xstockstrat-ui)` and right before `test with coverage` (operator decision 2026-11-30). AC-1 guard red: Verification with the guard in place but the scripts unflagged printed `config/identity/ledger/notify guard=1` (each `test:coverage must pass --check-coverage to c8 before node: …`), exit=0. Green after Step 5: `guard=0` four times, all YAML asserts passed, exit=0.
- Files modified: `.github/workflows/ci.yml`
- Deviations: none

### Step 4 — test: @AC-1 below-40 proof in notify [done]
- Atomic unit steps 3+4+5. Sizing from Step 2's notify row: T = 2793, covered = 2540, c = 42, so U > (2540 + 42) / 0.4 − 2793 − 42 = 3620; +300 margin = 3920. The spec's 40 functions × 101 lines (4040 generated lines) clear it, so the count stayed at 40. The `acProof.js` row read 1.02% Lines, uncovered 43-4082 (LF ≈ 4082, LH ≈ 42 derived from the row). Total after: 2582 / 6875 = 37.55%.
- AC-1 red (unflagged): `test:coverage rc=0` at `All files | 37.55`; `forced-miss rc=1` (`(37.55%) … (101%)`). A second unflagged run then ran `pnpm exec c8 check-coverage --lines 40` with the module still present: `(37.55%) does not meet global threshold (40%)`, `check-coverage-40 rc=1`. An earlier `--lines 40` run made after the block had deleted the module exited 0, because c8 drops a deleted source from the report. That run is not recorded as evidence.
- AC-1 green (flagged): `test:coverage rc=1`, `ERROR: Coverage for lines (37.55%) does not meet global threshold (40%)`, a non-empty `acProof.js` row, and `forced-miss rc=1` at 37.55%. Notify ran 425 tests, 0 failed. `acProof.ts`, `dist/acProof.js` and the `fanout.test.ts` import were reverted and never staged. `git status --porcelain services/xstockstrat-notify/src` printed nothing.
- Files modified: `docs/roadmap/features/324-fix-ci-enforcement-gaps/context.md`
- Deviations: none

### Step 5 — service: `--check-coverage` in the four leaf `test:coverage` scripts (D-1) [done]
- Atomic unit steps 3+4+5. Inserted `--check-coverage ` before `--lines 40` in the four leaf `test:coverage` scripts and changed nothing else. Verification exit=0: `grep -c` printed 1 per file; `config ok`, `identity ok`, `ledger ok`, `notify ok` (coverage ≥ 40 and lint clean); `git status` listed only `ci.yml` and the four `package.json` files. The D-8 second pass is in `## c8 measurement` below.
- Files modified: `services/xstockstrat-config/package.json`, `services/xstockstrat-identity/package.json`, `services/xstockstrat-ledger/package.json`, `services/xstockstrat-notify/package.json`
- Deviations: none
- Config-key wiring gate: not applicable (no `config` step, no migration, no key in the product spec).

### Step 6 — config: Delete the dead `coverage_threshold` values from the `node-test` matrix (D-1, R-8) [done]
- Deleted the five `coverage_threshold: 40` lines from the `node-test` matrix (`ci.yml:789,791,793,795,799`, as re-spec'd) and replaced the ui comment with the spec's two lines; Go and Python jobs untouched. TDD: N/A (config). Pre-change run: `AssertionError` (every entry carried `coverage_threshold`), count `14`. Verification exit=0: `matrix ok`, count `9`, consumers only `387: THRESHOLD=` and `522: --cov-fail-under=`. Config-key wiring gate (`--declared-from product-spec.md`, step-time): exit=0, no findings.
- Files modified: `.github/workflows/ci.yml`
- Deviations: none

### Step 7 — test: @AC-2 proof sequence against the existing `scripts-python` gate (D-9) [done]
- Proof-only run at `c07741fb3` after `uv sync --project scripts --extra dev --frozen` (ruff 0.17.4, uv 0.11.32, python 3.13.18, PostgreSQL 16 `initdb` for the real_pg tests). TDD: N/A (proof-only). The Verification run exited `exit=0`, and nothing under `scripts/` is staged or modified (`git status --porcelain scripts/` empty).
- Block 1, the wiring check (`python3` YAML asserts on `scripts-python` and `ci-gate`), printed `scripts-python gate wired`.
- Block 2, green:

  | Command | Output | rc |
  |---|---|---|
  | `uv run --project scripts --no-sync ruff check scripts/` | `All checks passed!` | `root check rc=0` |
  | `uv run --project scripts --no-sync ruff format --check scripts/` | `67 files already formatted` | `root format rc=0` |
  | `cd scripts && uv run --no-sync ruff check . && uv run --no-sync ruff format --check . && uv run --no-sync pytest -q` | `All checks passed!`, `67 files already formatted`, `552 passed in 25.71s` | `job form rc=0` |

- Block 3, AC-2 red (the plant inserts `import os` before the anchor; each file is restored with `git checkout --` and never staged):

  | Plant | Root form (`ruff check scripts/`) | Job form (`ruff check .` in `scripts/`) |
  |---|---|---|
  | `scripts/ledger-guard.py`, anchor `import argparse` | `scripts/ledger-guard.py:9:8: F401 [*] \`os\` imported but unused`, rc=1 | rc=1 |
  | `scripts/tests/test_manage_users.py`, anchor `import json` | `scripts/tests/test_manage_users.py:19:8: F401 [*] \`os\` imported but unused`, rc=1 | rc=1 |
  | `scripts/config-wiring-fixtures/gate/row-checks/services/xstockstrat-ingest/app/reader.py`, line 1 | no F401, rc=0 | rc=0 |

- Equivalence (O-14): in every case, `ruff check scripts/` from the repo root and the job's `ruff check .` in `scripts/` gave the same result. This equivalence carries to the C-16 promotion of @AC-2.
- Pre-fix red state (O-19): the red state of @AC-2 is the tree before `c4b70c277` (`chore(scripts): pytest/ruff harness, shell freeze gate and tooling audit (port PR 1 of N) (#1514)`), confirmed an ancestor of HEAD. It is cited and was not re-run.
- O-4: closed by the 0.17.4 lock (`scripts/uv.lock:402-403`), while `scripts-python` stays the only ruff gate over `scripts/`.
- Config-key wiring gate: not applicable (no `config` step, no migration, no key).
- Files modified: `docs/roadmap/features/324-fix-ci-enforcement-gaps/context.md`
- Deviations: DEV-3 (ci.yml anchors moved +8 after Steps 3 and 6; 67 files and 552 tests vs the spec-time 60 and 491; the F401 is at `:19:8`, not the spec-time `:20:8`). Full detail in Deviation Log.

### Step 8 — docs: Flip the c8 enforcement claims in the CI overview and the two skill references (C-10) [done]
- Replaced the "declared, not enforced" c8 claims with the enforced wording from Instructions 1–4 (`ci-overview.md:25`, `:91`; `spec-template.md:163`; `lang-node.md:9`, `:47`, `:48`, `:52-54`). TDD: N/A (docs). Verification printed nothing for the stale-claim grep, then `--check-coverage` counts `ci-overview.md:2`, `spec-template.md:1`, `lang-node.md:3`, and nothing for the root `CLAUDE.md` grep. The block's `exit=1` is the last `grep` finding no match, which is the expected empty result.
- Files modified: `docs/patterns/ci-overview.md`, `.claude/skills/sdd-spec/reference/spec-template.md`, `.claude/skills/sdd-qa/reference/lang-node.md`
- Deviations: none
- Config-key wiring gate: not applicable (no `config` step, no migration, no key).

### Step 9 — docs: Mark the leaf findings rows and both defect-report sidecars resolved [done]
- Appended ` → fix: feature 324` to the c8 row's second cell in the four leaf findings files (config `:60`, identity `:62`, ledger `:62`, notify `:77`). Set the c8 sidecar to `resolved` / `ref: feature:324-fix-ci-enforcement-gaps`. `git merge-base --is-ancestor c4b70c27 origin/main-dev` exited 0, so the ruff sidecar is now `resolved` / `ref: commit:c4b70c27`. The Step 7 proof and the pre-`c4b70c27` red state stay in this file. Neither report body was edited. TDD: N/A (docs).
- Verification exit=0: `c4b70c277 chore(scripts): pytest/ruff harness, shell freeze gate and tooling audit (port PR 1 of N) (#1514)` (git prints a 9-char short hash for the same commit). Each findings file printed count `:1`. The sidecars printed `resolved`, `ref: feature:324-fix-ci-enforcement-gaps`, `resolved`, `ref: commit:c4b70c27`. The `--stat` for both report bodies was empty.
- All steps are done. `node scripts/check-config-wiring.mjs --final` exited 0 and printed two baseline `REPORTED:` lines, neither for a key in this feature: `services/xstockstrat-analysis/app/engine/fundsignal_loop.py:marketdata/fundamentals.provider:readers-disagree` and `services/xstockstrat-trading/internal/service/trading.go:platform/trading_state:readers-disagree`. Status moved from in-progress to code-completed.
- Files modified: `services/xstockstrat-{config,identity,ledger,notify}/docs/context-constitution-findings.md`, `docs/reports/2026-10-28-node-leaf-c8-check-coverage-unenforced-defect.status`, `docs/reports/2026-10-29-scripts-ruff-lint-gap-defect.status`
- Deviations: none
- Ledger: no new insights line. Nothing generalizes beyond what is already recorded.

## c8 measurement

| Leaf | Git SHA | Node | Tests pass / fail | All files % Lines | `--lines 101` forced-miss aggregate | Impl rows non-zero / total | LH / LF (lcov) | Verdict |
|---|---|---|---|---|---|---|---|---|
| xstockstrat-config | `cd161b1ec` | v22.23.5 | 478 / 0 | 94.37 | 94.37% | 9 / 9 | 1711 / 1813 | >= 40 |
| xstockstrat-identity | `cd161b1ec` | v22.23.5 | 225 / 0 | 85.77 | 85.77% | 12 / 12 | 1942 / 2264 | >= 40 |
| xstockstrat-ledger | `cd161b1ec` | v22.23.5 | 168 / 0 | 85.78 | 85.78% | 10 / 10 | 1352 / 1576 | >= 40 |
| xstockstrat-notify | `cd161b1ec` | v22.23.5 | 425 / 0 | 90.94 | 90.94% | 20 / 20 | 2540 / 2793 | >= 40 |

Step 4 sizes its proof module from notify's row: T = 2793, covered = 2540 (spec-time 2776 / 2518).

Second pass (D-8), with `--check-coverage --lines 40` in every leaf's `test:coverage` (Steps 3+4+5 tree, node v22.23.5):

| Leaf | Exit code after flag | Tests pass / fail | All files % Lines |
|---|---|---|---|
| xstockstrat-config | 0 | 478 / 0 | 94.37 |
| xstockstrat-identity | 0 | 225 / 0 | 85.77 |
| xstockstrat-ledger | 0 | 168 / 0 | 85.78 |
| xstockstrat-notify | 0 | 425 / 0 | 90.94 |

## Session 2026-11-30 — sdd-batch-execute promotion plan (awaiting operator confirm)

```sdd-batch-promotion-plan
## Promotion plan — fix-ci-enforcement-gaps (feature 324)

### Verdicts
| @AC | target suite (path) | CREATE/APPEND | verdict | note |
|---|---|---|---|---|
| AC-1 | docs/sdd/business-rules/platform.feature | APPEND | NEW | Node-leaf c8 40% threshold enforced by the CI node-test job. This is a CI/deploy-surface guarantee spanning Node leaves, so it is cross-cutting. The sibling c8 rule (feature 252 @AC-4) is already in platform.feature. |
| AC-2 | docs/sdd/business-rules/platform.feature | APPEND | NEW | CI job runs ruff check/format --check over scripts/. No service owns scripts/ or CI workflows (feature.md: registry has no owner row), so it is cross-cutting. |

### Ready-to-write blocks
--- /home/user/xstockstrat/docs/sdd/business-rules/platform.feature (APPEND) ---
# Feature 324 (fix-ci-enforcement-gaps): CI enforcement gaps — Node-leaf c8 threshold and scripts/ ruff.

  # guards: docs/reports/2026-10-28-node-leaf-c8-check-coverage-unenforced-defect.md
  @AC-1 @regression @feature-324
  Scenario: A Node leaf below 40% line coverage fails its coverage run
    Given services/xstockstrat-notify on a tree whose line coverage is below 40%
    When pnpm run test:coverage runs as the CI node-test job does
    Then the command exits non-zero and the node-test job fails

  # guards: docs/reports/2026-10-29-scripts-ruff-lint-gap-defect.md
  @AC-2 @regression @feature-324
  Scenario: scripts/ Python is ruff-clean and CI enforces it
    Given a pull request that touches a Python file under scripts/
    When CI runs
    Then a job runs ruff check scripts/ and ruff format --check scripts/
    And both exit 0 on the fix commit, and a newly introduced unused import under scripts/ fails the job

### Notes / ambiguities / conflicts
- No CONFLICT. platform.feature @AC-4 @feature-252 (line ~565) asserts "c8 check-coverage --lines 40" exits 0 for identity and ledger. 324 @AC-1 asserts the inverse (below 40% fails) for notify. They are complementary, not contradictory. It is not an OVERLAP either, since the outcome differs.
- No existing @feature-324 tags in any suite, and no existing ruff-on-scripts/ rule. Both scenarios are therefore NEW, and a re-run would yield DUP.
- Source scenarios carry no @FR-* tags (a bug-fix acceptance.feature). They are promoted verbatim with only @feature-324 added. I did not invent @FR tags. The caller may want to add them if the suite convention requires one.
- AC-1 attribution call: the Given names xstockstrat-notify, but the Then asserts on the CI node-test job, which covers all Node leaves. I routed it to platform.feature. The alternative is services/xstockstrat-notify/acceptance/fix-ci-enforcement-gaps.feature. That is not recommended, because the guarantee would then sit apart from the feature 252 c8 rule.
- Place the block at the end of platform.feature, after the feature 279 section (comment at line ~1083). The file is Feature: Platform-wide guarantees, so no new Feature header is needed. Verify the final newline before appending.

### Coverage check
- Source scenarios: 2. Planned (NEW+DUP+OVERLAP): 2 (2 NEW, 0 DUP, 0 OVERLAP). None skipped. No acceptance/ directory needs to be created.
```

## Session 2026-12-01 (CI: feature status automation)

- Promotion PR #1674 merged to main
- Feature promoted and committed: 095a942406b4f1011fb4f490b34be692cb669c7b
- Status updated: `code-completed` → `launched`
- Launched date: 2026-12-01
