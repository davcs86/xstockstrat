# Implementation Spec: fix-marketdata-doc-drift

**Status**: `pending`
**Created**: 2026-11-30
**Feature**: `docs/roadmap/features/376-fix-marketdata-doc-drift/feature.md`
**Total Steps**: 1
**Feature Branch**: `feature/fix-marketdata-doc-drift`

---

## Execution Summary

This is a docs-only fix in one step on one service (`xstockstrat-marketdata`), as `design.md`
§ Chosen Approach requires. Step 1 does four things:

- It appends a "superseded" note to the § Timeframe vocabulary paragraph of the service `CLAUDE.md`.
- It deletes the migration 001 row from § Documentation that lies in the findings file.
- It appends one § Resolved bullet, dated the day the edit lands (D-13).
- It re-runs the three report-item checks as the verification-only close-out (D-9).

Nothing under `services/xstockstrat-marketdata/migrations/` changes (F-01). No Go code, proto,
config key or migration is touched, so there is no `service` step and no C-08 test pairing.

The step's RED-before-GREEN evidence is the check block in its **Verification**. The starred
checks fail on the pre-step tree (captured 2026-11-30 on `origin/feature/fix-marketdata-doc-drift@037783d`)
and pass after the edit. This is the C-15 RED assertion for `@AC-1`. `@AC-2` and `@AC-3` are
guards that HEAD already meets, so they pass before and after (product-spec § Acceptance Criteria).

Evidence was read on `origin/feature/fix-marketdata-doc-drift@037783d`, which is
`origin/main-dev@c1d66ca` plus SDD docs. `origin/main-dev` is now at `7233c52`. Between the two, the
marketdata findings file gained one § Latent bugs row (the feature-325 warm-set row) and nothing
else in the files this step edits. All checks are anchored on text and on prefix-matched section
headings, so that drift does not move them. Line numbers below are hints only.

**Consumer surface (C-14).** None. The product spec marks this change internal/platform-only. It
changes only what agents and developers read, and reaches no UI segment and no Agent tool. This is a
decision, not an omission.

## Scenario Coverage (C-15)

| Scenario | Covered by |
|---|---|
| `@AC-1` stale migration 001 comment recorded as superseded, migration untouched | Step 1. The starred checks are RED before the edit and GREEN after; the FR-1 `migrations/` check is GREEN both times |
| `@AC-2` `MarketDataHandler` comment names only native gRPC | Step 1, close-out check 3(ii). It is a guard and passes before and after |
| `@AC-3` `fmp.enabled` row cites `fundamentalsEnabled` with no line number | Step 1, close-out check 3(iii). It is a guard and passes before and after |

## Step Dependencies

- Step 1 has no dependency and stands alone. It is not an atomic unit (no `step-constraints.md`
  §C trigger applies), so it carries no **Lands with**.
- Durable business rules this step must not regress (C-16, `design.md` § Business Rules Touched):
  - `docs/sdd/business-rules/platform.feature` @AC-3 "deprecated enum values stay defined" (`:338-339`).
  - `services/xstockstrat-marketdata/acceptance/proto-deprecated-field-removal-program.feature` @AC-8 (`:10-11`).
  - `services/xstockstrat-marketdata/acceptance/fix-config-keys-drift.feature` @AC-7 (`:8-9`).
  - All three are enforced by the wording checks and by leaving the config rows untouched.
- Open Risks from `design.md`, and where this spec handles them:
  - Line-hint drift is handled by Instruction 1: re-anchor by text, and block on **Not found**.
  - A UTC-midnight straddle is handled by Instruction 7: re-run the block in the same step. The
    `>= 2026-11-30` floor still holds.
  - A close-out regression is handled by Instruction 7: stop, and record an Open Thread.
  - If `/context-constitution` refreshes the findings file on `main-dev` before execute, the
    `Last refreshed` literal and the `origin/main-dev` comparisons change. In that case
    re-baseline those three unstarred checks from the new `origin/main-dev` text and log a Deviation.
    Do not edit the refreshed lines.
- Out of scope and carried, not specced:
  - The context-forge CAGG/compression pointer at `CLAUDE.md:4` (D-8) is left for `/context-constitution`.
  - The derived resolution of the report sidecar and the findings report row happens at launch, then
    `/sdd-archiver` prunes them (D-9, D-12).

---

### Step 1 — docs: Record the migration 001 timeframe comment as superseded and resolve the findings row

**Status**: `pending`
**Service**: `xstockstrat-marketdata`
**Files**:
- `services/xstockstrat-marketdata/CLAUDE.md` — modify (append to the § Timeframe vocabulary paragraph only)
- `services/xstockstrat-marketdata/docs/context-constitution-findings.md` — modify (delete one § Documentation that lies row; append one § Resolved bullet)

**Reviewers**: none (`docs` category, `docs/runbooks/reviewer-registry.md` § Step Category → Reviewer Roles)

**Codebase Evidence**:
- Stale comment, which must stay untouched (F-01). Confirmed via `sed -n 9,13p services/xstockstrat-marketdata/migrations/001_marketdata_hypertables.up.sql`:
  - Line 11 reads `timeframe       TEXT            NOT NULL,  -- '1m','5m','1h','1d'`.
- Canonical set. Confirmed via `grep -n 'func ToCanonical' services/xstockstrat-marketdata/internal/timeframe/timeframe.go`:
  - `ToCanonical` is at line 16. It returns `"15m"`, `"1h"` and `"1d"`.
  - Its `default` branch says `TIMEFRAME_1MIN/5MIN` "are unresolvable".
- Legacy rows. Confirmed via `services/xstockstrat-marketdata/migrations/003_canonicalize_ohlcv_timeframe.up.sql`:
  - The header comment says `timeframe=''` and `timeframe='1m'` rows are "counted below, never rewritten".
- FR-2 target. Confirmed via `grep -n 'Timeframe vocabulary' services/xstockstrat-marketdata/CLAUDE.md`:
  - It is line 17, one paragraph of 1406 bytes (excluding the newline).
  - The paragraph ends with `` — they are just no longer requestable/fetchable. ``
  - It has 0 hits for `superseded`, `001_marketdata_hypertables` and, case-insensitively, `removed|not stored`.
- FR-3 row. Confirmed via `grep -n '^## \|^Last refreshed' services/xstockstrat-marketdata/docs/context-constitution-findings.md`:
  - The headings are `:8` `## Documentation that lies (docs claim behavior the code lacks)`, `:20` `## Latent bugs (looks broken, not merely non-obvious)`, `:48` `## Resolved` and `:61` `## Filed as defect reports (2026-10-19)` (after merging `origin/main-dev@7233c52`).
  - The row to delete is `:12`, which begins `| Migration 001 column comment `timeframe TEXT -- '1m','5m','1h','1d'` |`. Its suggested action is `Fix the comment`.
  - `:6` is `Last refreshed 2026-11-15 (`main-dev` @ `d5de836`).`
- § Resolved convention (findings `:50-58`):
  - The bullet form is `- **RESOLVED <YYYY-MM-DD> — <what the doc said>**: <current state> (<evidence>)`. An example is `:53`, `- **RESOLVED 2026-11-10 — `handler.go` doc comment claimed …**`.
  - The last bullet is `:58` (feature 323).
  - `:50` is the 2026-08-27 re-check note, which says the migration-001 sibling row "remain[s] valid".
- Report row and sidecar, both left untouched (D-9):
  - Findings `:69` is the `[`2026-10-19-marketdata-claude-md-drift-defect`]` row.
  - `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status` reads `triaged` / `ref: feature:376-fix-marketdata-doc-drift`.
- FR-4 guard, met at HEAD. In `services/xstockstrat-marketdata/internal/handler/marketdata_handler.go:20-21`:
  - The comment is `// MarketDataHandler keeps the Connect handler signatures but is served only over native gRPC,` / `// through the GRPCHandler adapter (the HTTP Connect server was removed).`
  - `:18` is the compile-time assertion `var _ marketdatav1connect.MarketDataServiceHandler = (*MarketDataHandler)(nil)`, which is outside the doc-comment block.
- FR-5 guard, met at HEAD. In `services/xstockstrat-marketdata/CLAUDE.md:66`:
  - The `fmp.enabled` row reads `(`fundamentalsEnabled()`, `internal/service/marketdata_service.go`)` with no line number.
  - The symbol is `func (s *MarketDataService) fundamentalsEnabled(provider string) error` at `internal/service/marketdata_service.go:2041`.
- Reuse targets (recon.md § Patterns to REUSE):
  - Append to the existing paragraph, and cite by symbol, never by line.
  - Use the findings file's own delete-on-resolve + § Resolved bullet convention.

**Lands with**: —

**TDD**: `N/A (docs, no code)`. RED-before-GREEN still applies to the check block in
**Verification**: run it before editing and record the starred FAILs, then edit, then run it again
and get all PASS.

**Covers**: `AC-1, AC-2, AC-3`

**Instructions**:

1. **Discovery (re-anchor).** Re-run the **Codebase Evidence** greps and find each anchor by its
   text, not by line number.
   - If the feature branch has merged a newer `main-dev`, the line numbers may have moved.
   - If the `| Migration 001 column comment` row, the § Timeframe vocabulary paragraph or a section
     heading is **Not found**, stop and block the step (F-04).
2. **Capture RED.** Save the **Verification** block to a scratch file and run it from the repo root
   with `bash`. Record the output in the step evidence. Expected result:
   - Every starred (`*`) check FAILs.
   - Every unstarred check PASSes.
3. **CLAUDE.md note (D-1, D-2).** In `services/xstockstrat-marketdata/CLAUDE.md`, append the text
   below to the **end** of the `**Timeframe vocabulary** (feature 053): …` line.
   - Put one space before it, and keep it on the same line.
   - Do not rewrite or reflow any existing text on that line (recon.md risk "Long-line edit risk").
   - Use the Edit tool, anchored on the paragraph's last sentence
     `` — they are just no longer requestable/fetchable. ``

   ```text
   The inline comment `'1m','5m','1h','1d'` on the `timeframe` column in migration `001_marketdata_hypertables` is historical and superseded; it is kept because an applied migration is never edited (F-01). `1m`/`5m` are not part of the stored set above and no current write path produces them, but `003_canonicalize_ohlcv_timeframe` deliberately leaves legacy `1m` and empty rows in place (feature 376).
   ```

   - The text refers back to the stored set rather than restating it.
   - It cites by symbol only, with no line numbers.
   - It never says "removed" or "not stored" in any letter case (R-4).
4. **Findings row (D-3).** In `services/xstockstrat-marketdata/docs/context-constitution-findings.md`,
   delete the single table row that begins `| Migration 001 column comment ` under
   `## Documentation that lies`. Delete no other row. The `NewWatcher` row stays, and so does the
   vendor-secrets row and every other row.
5. **Resolved bullet (D-7, D-12, D-13, D-14).**
   - Run `date -u +%Y-%m-%d` and use the result as `<DATE>`. Put the command and its output in the
     step evidence, for audit only.
   - Insert the bullet below as a new line directly after the last existing `- **RESOLVED` /
     `- **RESOLVED (feature 323)**` bullet under `## Resolved`. That bullet currently begins
     `- **RESOLVED (feature 323)** 2026-11-27`.
   - The bullet must stay above the blank lines that precede `## Filed as defect reports`.

   ```text
   - **RESOLVED <DATE> — the `timeframe` comment in applied migration `001_marketdata_hypertables` listed `'1m','5m','1h','1d'` instead of the canonical `15m`/`1h`/`1d`** (feature 376): leave-and-record (F-01) — the applied migration keeps its comment, and the `CLAUDE.md` § Timeframe vocabulary paragraph now records it as historical and superseded (`internal/timeframe#ToCanonical`). This supersedes the 2026-08-27 re-check note above. Report `2026-10-19-marketdata-claude-md-drift-defect` closes by derivation when feature 376 launches.
   ```

   - The title does not contain `Migration 001 column comment` (D-7). It does not reuse the deleted
     row's "Lists removed 1m/5m…" text (D-14).
6. **Do NOT touch** any of the following:
   - The `Last refreshed` line `:6` (R-5).
   - The refresh-history sentence `:4`.
   - The 2026-08-27 § Resolved note `:50`.
   - The `## Filed as defect reports` table, including the report row (D-9, R-6).
   - `docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status` (D-9).
   - Anything under `services/xstockstrat-marketdata/migrations/` (F-01, R-1, R-2).
   - The `MarketDataHandler` comment and the `fmp.enabled` row (guards only).
7. **GREEN and close-out (D-9).** Re-run the **Verification** block in the same shell session as the
   edit. Every check must PASS.
   - If check 3(ii) or 3(iii) FAILs, a report item has regressed. Stop and do not commit (F-05).
     Record the narrowed-report action as an Open Thread in `context.md`, following the feature-174
     trap in `fails.md`.
   - Write no sidecar and delete no report row. Those are derived at launch.

**Verification**:

Save the block below to a scratch file, for example `$SCRATCH/376-checks.sh`. Run it from the repo
root with `bash $SCRATCH/376-checks.sh` after `git fetch origin`. It uses only POSIX `awk`, `grep -E`/`-F`
and `sed -nE`, so it works with both BSD and GNU tools. It exits 0 only when every check passes.

```bash
M=services/xstockstrat-marketdata; C=$M/CLAUDE.md; F=$M/docs/context-constitution-findings.md; H=$M/internal/handler/marketdata_handler.go
B=$(git merge-base HEAD origin/main-dev)
sec() { awk -v s="$2" -v e="$3" 'index($0,s)==1{f=1;next} index($0,e)==1{f=0} f' "$1"; }
hdoc() { awk '/^\/\/ MarketDataHandler /{f=1} f&&!/^\/\//{exit} f' "$H"; }
TV=$(grep -E '^\*\*Timeframe vocabulary\*\*' "$C")
BUL=$(sec "$F" '## Resolved' '## Filed as defect reports' | grep -E '^- \*\*RESOLVED [0-9]{4}-[0-9]{2}-[0-9]{2} — ' | grep -F 'leave-and-record' | grep -F '(feature 376)')
D=$(printf '%s\n' "$BUL" | sed -nE 's/^- \*\*RESOLVED ([0-9]{4}-[0-9]{2}-[0-9]{2}) — .*/\1/p')
ROW=$(grep -E '^\| `fmp\.enabled` ' "$C")
REP=$(git show origin/main-dev:$M/docs/context-constitution-findings.md | grep -F '[`2026-10-19-marketdata-claude-md-drift-defect`]')
r=0; ok() { if eval "$2"; then echo "PASS $1"; else echo "FAIL $1"; r=1; fi; }
ok 'FR-1 migrations unchanged vs fork point'  '[ -n "$B" ] && git diff --quiet "$B" -- $M/migrations/ && [ -z "$(git status --porcelain -- $M/migrations/)" ]'
ok '*3(i) Timeframe vocabulary: superseded + 001_marketdata_hypertables' 'printf "%s" "$TV" | grep -qF superseded && printf "%s" "$TV" | grep -qF 001_marketdata_hypertables'
ok '*row gone from Documentation that lies' '[ "$(sec "$F" "## Documentation that lies" "## Latent bugs" | grep -cF "Migration 001 column comment")" = 0 ]'
ok '*exactly 1 feature-376 RESOLVED bullet'  '[ "$(printf "%s" "$BUL" | grep -c .)" = 1 ]'
ok '*bullet date >= 2026-11-30'  '[ -n "$D" ] && [ "$(printf "%s\n%s\n" 2026-11-30 "$D" | sort | head -1)" = 2026-11-30 ]'
ok '*bullet date = today (UTC)'  '[ "$D" = "$(date -u +%Y-%m-%d)" ]'
ok '*bullet wording (no removed|not stored)' '[ -n "$BUL" ] && [ "$(printf "%s" "$BUL" | grep -ciE "removed|not stored")" = 0 ]'
ok '*bullet body (pointer, 08-27 note, derivation clause)' 'printf "%s" "$BUL" | grep -qF "Timeframe vocabulary" && printf "%s" "$BUL" | grep -qF "supersedes the 2026-08-27 re-check note" && printf "%s" "$BUL" | grep -qF "closes by derivation when feature 376 launches"'
ok '*bullet title (no reused row text)' '[ -n "$BUL" ] && ! printf "%s" "$BUL" | grep -qF "Migration 001 column comment" && ! printf "%s" "$BUL" | grep -qF "Lists removed 1m/5m"'
ok 'Timeframe vocabulary wording (no removed|not stored)' '[ "$(printf "%s" "$TV" | grep -ciE "removed|not stored")" = 0 ]'
ok '3(ii) handler comment: native gRPC, no implements+Connect' 'hdoc | grep -qF "native gRPC" && [ "$(hdoc | grep -F implements | grep -cF Connect)" = 0 ]'
ok '3(iii) fmp.enabled row: symbol + file, no line number' 'printf "%s" "$ROW" | grep -qF fundamentalsEnabled && printf "%s" "$ROW" | grep -qF internal/service/marketdata_service.go && ! printf "%s" "$ROW" | grep -qE "marketdata_service\.go(:|#L| L)[0-9]"'
ok 'Last refreshed line unchanged'  'grep -qxF "Last refreshed 2026-11-15 (\`main-dev\` @ \`d5de836\`)." "$F"'
ok '2026-08-27 Resolved note unchanged vs main-dev' 'N=$(git show origin/main-dev:$M/docs/context-constitution-findings.md | grep -F -- "- **CLAUDE.md claimed a continuous aggregate"); [ -n "$N" ] && grep -qxF -- "$N" "$F"'
ok 'report row text unchanged vs main-dev'  '[ -n "$REP" ] && grep -qxF "$REP" "$F"'
ok 'report sidecar unchanged vs fork point'  '[ -n "$B" ] && git diff --quiet "$B" -- docs/reports/2026-10-19-marketdata-claude-md-drift-defect.status'
exit $r
```

Results recorded by `/sdd-spec` on 2026-11-30:

- **Pre-step tree (RED).** On `origin/feature/fix-marketdata-doc-drift@037783d`:
  - All 9 starred checks FAIL (exit 1).
  - All 7 unstarred checks PASS.
- **Simulated post-step tree (GREEN).** Scratch copies of the two files, with the Step 1 text applied,
  were checked and all 16 checks PASS.
- **Re-runs outside the execute step.** `*bullet date = today (UTC)` reads the wall clock (D-13).
  A later re-run (for example by the execute reviewer, or on another UTC day) FAILs that one check
  with no regression. Treat that single FAIL as expected; `*bullet date >= 2026-11-30` is the
  durable date check.
- **Moving `origin/main-dev`.** The FR-1 and sidecar checks diff against the fork point
  `git merge-base HEAD origin/main-dev`, not `origin/main-dev` itself. A marketdata migration or
  sidecar change landing on `main-dev` before execute therefore does not fail them spuriously.
  Verified 2026-11-30: the fork point is `c1d66ca`, and both diffs are empty.
- **Pass condition.** The block exits 0 after the edit.
  - The diff is limited to the two **Files** above. Confirm with
    `git diff --name-only HEAD -- services/ docs/reports/`, which must list only those two paths.
  - Running `git diff -U0 HEAD -- services/xstockstrat-marketdata/docs/context-constitution-findings.md`
    must show exactly one `-` row and one `+` bullet.

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._
