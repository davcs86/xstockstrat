# Context: fix-set-auth-mode-untyped-param  (archived 2026-12-02)

**Feature**: ./feature.md
**Status**: launched — archived by /sdd-archiver; verbose specs pruned (recoverable via git history).

## Archive Synthesis — 2026-12-02 — /sdd-archiver

**Ledger entries written**: insights.md (2), fails.md (2) — see the 2026-12-02 entries keyed `fix-set-auth-mode-untyped-param`.
**Scenario promotion (C-16)**: Both `@AC-*` are DUP in docs/sdd/business-rules/platform.feature (`@feature-372`). No writes.
**Pruned artifacts**: product-spec.md, recon.md, debate.md, design.md, implementation-spec.md — last present at `a47de0e9` (`git show a47de0e9:docs/roadmap/features/372-fix-set-auth-mode-untyped-param/<file>`). Prior `## Session` logs of this context.md are recoverable the same way.
**Pruned defect reports**: `2026-11-29-set-auth-mode-untyped-param-defect` (`git show a47de0e9:docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md`).
**Open threads**: The first production run of set-auth-mode is its first live check there (prod still local). The reviewer registry has no scripts/ owner row, insights.md:4909 cites deleted design/debate files, and the explicit-cast raw-SQL invariant (second recurrence) is a Constitution/PLAT candidate.

The verified synthesis follows: the feature-synthesizer digest plus every completeness-verify fold. Each verify round ended `complete` with an empty `MISSED`. `[NEW]` ledger candidates were written to the Ledger; `[DUP]` and `[MERGED]` candidates point at existing entries. Runtime-invariant candidates are recommendations for `/context-constitution` only.

Note: I read the working-tree copies under /home/user/xstockstrat/docs/roadmap/features/372-fix-set-auth-mode-untyped-param/ because I have no Bash, so I could not run `git show origin/main-dev:…`. Citations use `<file>@a47de0e9:<line>` as you asked. Please check that the working tree matches origin/main-dev before deleting anything.

**What (in hindsight)**: Feature 345 wrote `manage-users.py set-auth-mode`, and it never worked against a real PostgreSQL. This includes the break-glass `set-auth-mode local`. The 4th bound parameter went into `json_build_object`, which takes `VARIADIC "any"`, so it had no type. psycopg's server-side binding then raised `IndeterminateDatatype $4`. The only tests mocked psycopg. The fault was found during feature 345's homelab staging SSO cutover. The fix itself is one `::text` cast. Most of the effort went into the test harness: the analysis-only `local_pg` real-Postgres fixture became a shared plain module that both pytest trees load by file path. The scripts suite now has its first `real_pg` regression test and CI installs Postgres for it.

**Why (irrecoverable rationale incl. operator rulings)**:
- Only `$4` is cast. `$1`–`$3` are typed by the `UPDATE`, and keeping the params tuple unchanged means the mocked SQL-text asserts in `test_manage_users.py` survive (design.md@a47de0e9:16-20; debate.md@a47de0e9:20 D-1). `::text`, not some other type, keeps the payload's `environment` a JSON string, which the config readers' `@AC-8 @feature-296` relies on.
- Operator rulings (context.md 2026-11-29 sessions):
  - Track C (SDD path), not a hotfix. Slug overridden to `fix-set-auth-mode-untyped-param` (context.md:17).
  - The real-DB fixture is `local_pg` moved into a plain module, `scripts/local_pg.py`, and loaded by both suites by file path. No packaging and no lock changes (ruling "2b", context.md:17,22).
  - The schema is the full ordered replay of the config `*.up.sql` files fed to `psql` (ruling "3b", context.md:17). This knowingly deviates from insights.md:4081 ("derive the schema from the owning migration"). The statement touches `config.config_values` as shaped by migrations 001/002/010/014/017/045 and seeded by 060, so no single `CREATE TABLE` extract reproduces it (design.md@a47de0e9:74-78, D-15). Settled; do not re-raise.
  - The owner chose a full design over the recommended quick/skip (context.md:48) and ran the product-spec review loop until no warnings remained (context.md:22).
  - Round-1 gate: add a carve-out in `script-tooling.md`, because `local_pg.py` breaks rules 1 and 2 there, plus a dedicated `test_local_pg.py` so rule 2 holds literally (D-9). Add the config up-files to the `scripts` paths-filter (D-10) (context.md:56).
  - The Step 1 file count (8, above the C-18 guideline of 5) was waived. Splitting the fixture move from its pointer updates would leave stale pointers between commits (context.md:101).
  - Execute sequentially, one commit per step, with a single integration PR (context.md:106).
  - D-25 accepted: the fixture-contract test asserts via `pytest.ExitCode` and the `--junitxml` counts, not printed summary strings (context.md:138; debate.md@a47de0e9:44).
  - The sdd-execute rail "never start a database" was read as allowing the tests' own ephemeral `local_pg` cluster (initdb/pg_ctl on a /tmp Unix socket, no container, no migrate apply) (context.md:157; impl-spec@a47de0e9:497-500). Feature 260 had set the same precedent.
- The fail-under-`CI=true` contract is pinned by a subprocess test. Otherwise a future "skip in CI" edit would silently turn every `real_pg` test into a SKIP (R-7; fails.md:3302).

**Rejected alternatives & why** (debate.md@a47de0e9:51-57; design.md@a47de0e9:82-88):
- `initdb -E UTF8` or a locale change in the shared fixture — lost because it changes the cluster the analysis suite runs on, and the owner said to move the block as-is. Fixed with a per-test UTF8 database instead (R-1).
- `from local_pg import local_pg  # noqa` after `sys.path.insert` — lost because scripts ruff raises I001, and its auto-fix moves the import above `sys.path.insert`, which breaks it (measured) (R-2).
- Driving the Typer command through `CliRunner` — lost because it cannot assert the `(1, 1)` / `(0, 1)` tuple that the acceptance outcome binds to (R-3).
- A second `pytest -m real_pg` CI step — lost because it needs `-m "not real_pg"` on the existing step, a line that feature 324 anchors (R-4).
- A contextmanager in `local_pg.py` wrapped by a fixture in each conftest — lost because it duplicates the fixture shell and the skip/fail contract (C-18) (R-5).
- A module-scoped migrated template DB cloned per test — lost because it saves about 1.4 s across 3 tests at the cost of a second fixture lifecycle (YAGNI) (R-6).
- Dropping the subprocess fail-vs-skip case — lost because it leaves the CI contract unpinned (R-7).
- Implicit (recon only, never debated): the existing `scratch_db.ScratchDb` helper. It needs `migrate` and a `DATABASE_URL` with a database name, and it was not checked against a Unix-socket DSN (recon.md@a47de0e9:115-117). No recorded reason beyond that.

**Scars & gotchas (build-time)**:
- The shared `local_pg` cluster is `SQL_ASCII` (initdb runs under the C locale), so psycopg returns `bytes`. asyncpg negotiates UTF-8, which is why the analysis suite never noticed (context.md:54). Already in the ledger as DUP insights.md:4907.
- The scripts ruff profile enables PLW1510; the analysis profile does not. The moved `pg_ctl … stop` call needed `check=False` (impl-spec@a47de0e9:502-505).
- With `XSTOCKSTRAT_PG_BIN=/nonexistent` the skip reason is "PostgreSQL did not start", not "no binaries". `pg_bin_dir` returns an override as-is, so the failure happens at `initdb`. Root without a `postgres` user gives a different reason, so tests assert only the `local_pg: ` prefix (context.md:128,136).
- Test-design traps found by the adversary:
  - Version dirs `14/16/17` pass under a lexical max, so the numeric-sort test needs `9/16/17` (O-9).
  - The fake `glob` must return `str`, not `Path` (O-13).
  - `notifies(stop_after=1)` cannot prove "exactly one", hence the sentinel NOTIFY (O-5). The sentinel is DUP insights.md:4907.
- Measured on pytest 9.2.0: a fixture skip under `xfail(strict=True)` reports SKIPPED, while a fixture `pytest.fail` reports ERROR (context.md:66). DUP insights.md:4907.
- The spec's verification greps were wrong three times before measurement caught them (context.md:119,142,149):
  - `%s::text` also matched two existing `%s::text[]` lines.
  - The stale-pointer grep missed a backticked pointer in analysis `CLAUDE.md`.
  - The Gherkin grep matched only one Examples row.
- Extra RED proof: reverting the cast with the markers removed gives `3 failed` with the exact `IndeterminateDatatype $4` (context.md:171).

**Permanent deviations (shipped contradicts design)**:
- Design said the fixture test asserts "exit 1, `1 error`, `Failed: local_pg: `" and "exit 0, `1 skipped`" from pytest's output (design.md@a47de0e9:31-36; D-16). Shipped: it asserts `pytest.ExitCode.TESTS_FAILED`/`OK` plus `--junitxml` `errors`/`skipped` counts and the fixture's own `local_pg: ` prefix. Reason: the summary strings are tied to the pytest version (impl-spec re-review warning (b)); owner-approved as D-25 (context.md:129,138).
- Design said the block is moved "unchanged" apart from reflow and rename (design.md@a47de0e9:22-24). Shipped: `check=False` was added to two `subprocess.run` calls because of PLW1510. Behaviour is identical (impl-spec@a47de0e9:502-505).
- Recon said the fixture re-export needs `# noqa: F401` in both conftests (recon.md@a47de0e9:111-112). Shipped: plain assignment (`local_pg = _local_pg_mod.local_pg`), so no noqa is needed (context.md:91).
- Product spec said `authelia-sso-cutover.md` needs no change because the interface is unchanged (product-spec.md@a47de0e9:59,71). In practice the runbook now requires `manage-users.py` "at or after #1646" (`docs/runbooks/authelia-sso-cutover.md:84`). Feature 345's session added this (345 context.md:1217-1218), not this feature.

**Cross-feature signal**:
- This is the second shipped `IndeterminateDatatype` from an untyped bind param. The first was feature 190 (asyncpg, a branch-conditional `$3`, fails.md:2353). Both shipped green behind fake or mocked DB tests. Recon for 372 cited fails.md:2353 as the fix shape (recon.md@a47de0e9:80,118-119). Feature 345 authored the statement without applying it: its design claimed mocked-SP coverage of the "CTE + always notify" (345 design.md:427).
- `scripts/local_pg.py` is the first realisation of fails.md:2253 rule (3) ("a shared real-DB fixture, not a per-feature rig"). Features 269 and 276 had rejected copying `local_pg` into indicators and ingest (269 context.md:23; 276 context.md:30). A path-loadable shared module now exists for that durable follow-up. fails.md:2253 is now further stale; 269 context.md:54 already notes it.
- Found during 345's staging cutover together with feature 371 (Role enum decode). Both bugs only showed up against live infrastructure (345 context.md:1213-1216).

**Deferred follow-ons**:
- Revisit the per-test full config replay (about 0.7 s each) if `scripts/` passes about 10 `real_pg` tests (design.md@a47de0e9:93; D-13).
- Developer hosts whose initdb locale is neither C nor UTF-8 will see a visible fixture ERROR on `ENCODING 'UTF8'`. No code change was made (design.md@a47de0e9:92).
- `docs/repo-surveyor/debt-radar-findings.md:417` still cites analysis `tests/conftest.py` `local_pg`; deliberately left unchanged (context.md:95).
- Indicators and ingest real-PG tests can now load `scripts/local_pg.py` by path instead of copying it (269 follow-up). Not started.

**Failure post-mortem**: n/a (launched).

#### Unresolved operational follow-ups

**Substantive**
- Live behaviour in production is unverified. Production `auth.mode` is still `local` and the production bring-up is deferred (345 context.md:1219, "no prod bring-up planned"). The command has run live only on homelab staging (`local` → back to `oidc`, 345 context.md:1211-1213). The first production run of `set-auth-mode` is the first live check there.
- Operators holding a `manage-users.py` older than #1646 still hit the bug. This is covered only by the runbook note at `authelia-sso-cutover.md:84`.
- Pointers that will dangle: `docs/roadmap/ledger/insights.md:4909` cites `design.md § Chosen Approach` and `debate.md D-4, D-11, D-7` with no `@sha`. Those files are about to be deleted. The ledger is append-only, so the archive synthesis (this digest, cited @a47de0e9) must carry that content. It does: see the Why and Scars sections.
- Defect report sidecar `docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.status` still says `triaged`. The archiver should resolve and prune it, as context.md:176 expects.

**Low-weight**
- Stale pointer at `debt-radar-findings.md:417` (above).
- The only other repo references are `CHANGELOG.md:66` (self-contained) and the `ref:` line in the sidecar. I found no other retained file pointing at the doomed specs or the report.

#### Ledger candidates

### insights.md
- [DUP:docs/roadmap/ledger/insights.md:4907] reuse — UTF8 test DB on the SQL_ASCII cluster, sentinel NOTIFY, strict xfail with fixture skip.
- [NEW] reuse
  - Pattern: Share a pytest fixture across two independent test trees as a plain module loaded by file path: `importlib.util.spec_from_file_location` in one conftest and the existing `load_script` in the other. Register it with a plain assignment (`local_pg = _mod.local_pg`). This avoids packaging, lock changes and per-service copies. `from x import y` after `sys.path.insert` fails ruff I001, and the auto-fix breaks the import.
  - Evidence: `scripts/local_pg.py`; `scripts/tests/conftest.py`; `services/xstockstrat-analysis/tests/conftest.py`; `docs/patterns/script-tooling.md:38-41`; debate.md@a47de0e9 D-3, R-2, R-5.
  - Rule it implies: To reuse a test fixture across services or trees, move it once into a path-loaded shared module with its own test, and give it a carve-out line in `script-tooling.md`. Never copy it per service (fails.md:2253 (3)).
- [NEW] design
  - Pattern: Pin a fixture's "fail under CI, skip locally" contract with a subprocess pytest over a temporary project. Use an allowlisted environment and `PYTEST_DISABLE_PLUGIN_AUTOLOAD=1`, and assert `pytest.ExitCode` plus the `--junitxml` errors/skipped counts and the fixture's own message prefix. Do not assert printed summary strings, which change between pytest versions.
  - Evidence: `scripts/tests/test_local_pg.py`; debate.md@a47de0e9 D-16, D-25; context.md:129,132,138.
  - Rule it implies: Assert test-framework outcomes through structured exit codes and reports, never terminal text.

### fails.md
- [NEW] assumption (recurrence; extends fails.md:2353)
  - Mistake: A second shipped `IndeterminateDatatype`. A bind param whose only use is an argument to a polymorphic or `VARIADIC "any"` function (here `json_build_object` building a `pg_notify` payload) has no type the server can infer. psycopg 3 and asyncpg both bind server-side and both reject it. The statement shipped green because every test mocked psycopg. The fix-shape rule already existed (fails.md:2353, feature 190), but feature 345 did not apply it to new raw SQL, and its design counted mocked tests as coverage of the CTE and notify. The fault broke the documented break-glass path and surfaced only at a live staging cutover.
  - Evidence: `docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md` (pruned; see 372 context.md Archive Synthesis); `scripts/manage-users.py` (`'environment', %s::text`); 345 design.md:427; 345 context.md:1213-1214; `scripts/tests/test_manage_users_real_pg.py`.
  - Rule it implies: Every bound param in new raw SQL that flows only into a polymorphic, `VARIADIC "any"`, `COALESCE` or conditional-branch position carries an explicit `::type`. New raw SQL gets at least one real-PG execution (the shared `local_pg`) before it ships, and SQL-text asserts never count as its coverage. Proposed Constitution ID: promote, since this is the second recurrence (e.g. C-19 "raw SQL is executed on real Postgres at least once").
- [NEW] assumption (extends fails.md:2164)
  - Mistake: Impl-spec verification greps with expected counts were written without measuring them, and were wrong three times. `%s::text` over-matched `%s::text[]`. A stale-pointer grep missed a backticked pointer, so it passed vacuously. A Gherkin grep matched one row of three. Each needed a re-spec or review round.
  - Evidence: context.md:119, 142, 149.
  - Rule it implies: Every count-asserting verification grep in an impl-spec is measured on the current tree and on a scratch copy with the change applied, and its measured count is written next to it.

#### Reports
- `2026-11-29-set-auth-mode-untyped-param-defect.md` (sidecar `triaged`, ref `feature:372-fix-set-auth-mode-untyped-param`).
  - The lesson is recorded once, as the fails.md [NEW] "assumption (recurrence; extends fails.md:2353)" candidate above. Do not append it again from the report.
  - Excluded: the observed error, the repro, the `:529`/`:590` evidence and the root cause. These live in the fix commit (#1646), `CHANGELOG.md:66`, 345 context.md:1213, and the synthesis above.

#### Runtime-invariant discoveries (route OUT → /context-constitution)
- Candidate PLAT-* / SCRIPTS-*: "Raw SQL run through psycopg 3 or asyncpg binds server-side. A param used only inside `json_build_object`, `pg_notify` payload builders or other `VARIADIC "any"`/polymorphic positions must be cast explicitly." Check whether an existing PLAT entry covers fails.md:2353 first.
- Candidate: "The `local_pg` cluster is SQL_ASCII (C-locale initdb). psycopg consumers need a per-test `ENCODING 'UTF8'` database; asyncpg is unaffected." Belongs with whoever owns `scripts/local_pg.py`.

#### Excluded
- FR-1..FR-3, reproduction steps, Out of Scope list → `acceptance.feature` / `platform.feature`, the report and git history.
- The 3 implementation steps, per-step file lists, baselines (543/549/552 passed, 2162 passed, 92.28% coverage), reviewer assignments → git history of #1646.
- CI step text, paths-filter lines, marker text, ci-overview row → `.github/workflows/ci.yml`, `scripts/pyproject.toml`, `docs/patterns/ci-overview.md`.
- Fixture mechanics and test shape (D-2..D-6, D-11, D-12, D-17..D-24 as described) → `scripts/local_pg.py`, `scripts/tests/test_local_pg.py`, `scripts/tests/test_manage_users_real_pg.py`.
- Business-rule PRESERVE list (recon/design) → durable suites; nothing changed.
- Review round transcripts and the status timeline → `feature.md` Status History.

#### Scenario promotion plan
- Source `acceptance.feature` has 2 @AC tag lines: `@AC-1 @FR-1 @FR-2 @regression` (line 4, Scenario Outline) and `@AC-2 @FR-3 @regression` (line 17).
- Durable suite `docs/sdd/business-rules/platform.feature:2909` (`@AC-1 … @feature-372`) and `:2922` (`@AC-2 … @feature-372`) match the source, including the Examples table.
- Result: **DUP 2, NEW 0, STALE 0.** Nothing to promote.
#### Verify round 1 folds
- **Why loading `scripts/local_pg.py` by file path is safe in the analysis image**: the analysis Dockerfile copies the service dir (including `tests/`) but never `scripts/local_pg.py`, installs `--no-dev` and only runs `app.main`, so no test runs inside the image (recon.md@a47de0e9:53-54). If an in-image test run is ever added, the analysis conftest's `parents[3]/scripts/local_pg.py` load breaks.
- **Why there is no per-test `DROP DATABASE`** (D-14, debate.md@a47de0e9:33; O-11 :74): the `local_pg` cluster is discarded at session end anyway, and a teardown DROP hitting a lingering connection would mask the real failure. Not an oversight — do not "fix" it.
- Blast radius (O-12 :75; D-18): `scripts/tests/conftest.py` calls `load_script("local_pg.py")` at import time, so a missing or broken module errors the whole scripts suite; that is why Step 1's RED was recorded before the registration line existed.
- Why the subprocess fixture test asserts exact exit codes with an allowlisted env and plugin autoload off (O-10 :73, citing insights.md:4076): a non-zero-exit + substring check also passes on a usage or import error — a vacuous pass.
- Process gap (deferred): the reviewer registry has no `scripts/` owner row; the spec borrowed the analysis owner, config owner and Platform Lead (context.md:94). The next scripts feature will hit it again.
- Citation corrections: the "ephemeral local_pg under the never-start-a-database rail" precedent is feature 260 (`docs/roadmap/features/260-fix-fundsignal-emit-accounting/context.md:43`); the deviation from insights.md:4081 is recorded in design.md@a47de0e9:74-78 / D-15, while context.md:17 holds only ruling "3b" itself.
