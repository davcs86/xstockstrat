# Design: fix-set-auth-mode-untyped-param

**Created**: 2026-11-29
**Rounds**: 3 (full; termination: approved)
**Approved by**: user @ 2026-11-29 (round-3 gate)
**Grounded in**: recon.md
**Debate register**: debate.md (D-1..D-24, R-1..R-7, O-1..O-17 all closed)

---

## Chosen Approach

Internal-only (C-14): the consumer surface is the operator CLI `scripts/manage-users.py set-auth-mode`;
no UI segment or Agent tool changes.

**Fix (D-1).** Cast only the 4th placeholder of `SET_AUTH_MODE_SQL` — `'environment', %s` →
`'environment', %s::text` inside `json_build_object` (recon: `scripts/manage-users.py:523-531`). `$1`–`$3`
are typed by the `UPDATE`; the params tuple at `:591` is unchanged, so the mocked SQL-text asserts
(`scripts/tests/test_manage_users.py:381-399,608-621`) survive. `::text` keeps the payload's
`environment` a JSON string.

**Shared fixture (D-2, D-3).** The analysis `local_pg` block (recon: `services/xstockstrat-analysis/tests/conftest.py:416-503`)
moves unchanged into a new plain module `scripts/local_pg.py` (one-line docstring; `_pg_bin_dir` becomes
public `pg_bin_dir`; reformatted to scripts' ruff profile), keeping the session `@pytest.fixture` and its
skip-locally / fail-under-`CI=true` contract. Registration:
- `scripts/tests/conftest.py`: `local_pg = load_script("local_pg.py").local_pg` (reuses `load_script`, `:12-18`).
- analysis `tests/conftest.py`: `importlib.util.spec_from_file_location("local_pg", parents[3] / "scripts" / "local_pg.py")`,
  `local_pg = _mod.local_pg`; drop the six orphaned imports (`glob`, `os`, `pwd`, `shutil`, `subprocess`, `tempfile`);
  `snapshot_watcher`, `pipeline_pg`, `_MIGRATIONS_DIR` untouched.

**Fixture test (D-9, D-16, D-20, D-23).** New `scripts/tests/test_local_pg.py` (no real Postgres; module bound as `lp`,
never `local_pg`): `XSTOCKSTRAT_PG_BIN` beats a `pg_ctl` on PATH; `pg_ctl` on PATH; numeric newest install with `str`
dirs `9`/`16`/`17` (initdb in 9 and 16) → `…/16/bin` (a string max would pick 9); none → `None`; and a subprocess
pytest over a tmp `pytest.ini` + conftest + test (allowlisted env, `PYTEST_DISABLE_PLUGIN_AUTOLOAD=1`, missing
`XSTOCKSTRAT_PG_BIN`) asserting `CI=true` → exit 1, `1 error`, `Failed: local_pg: `; unset → exit 0, `1 skipped`,
`local_pg: ` skip reason. Six tests.

**Regression test (D-4..D-7, D-11..D-14, D-21, D-22).** New `scripts/tests/test_manage_users_real_pg.py`
(`pytestmark = pytest.mark.real_pg`, `mu = load_script("manage-users.py")`):
- `config_db(local_pg)` (function scope): `CREATE DATABASE cfg_<uuid> TEMPLATE template0 ENCODING 'UTF8'` (the
  shared cluster is SQL_ASCII, which makes psycopg return `bytes`); every
  `services/xstockstrat-config/migrations/*.up.sql` in filename order via
  `psql -X -q -v ON_ERROR_STOP=1 --single-transaction -f` from `pg_bin_dir()` with `PGCLIENTENCODING=UTF8`; a
  failing file is a fixture ERROR (`pytest.fail(..., pytrace=False)`); no teardown `DROP` (the cluster is discarded).
- The test executes the real `mu.SET_AUTH_MODE_SQL` through psycopg's default server-side binding and commits;
  a `LISTEN config_changed` autocommit connection opened first; after the commit the writer commits
  `NOTIFY config_changed, '__sentinel__'` and the listener drains `notifies(timeout=5.0)` to the sentinel.
  All connections are `with` blocks.
- @AC-1 (parametrized `(staging, production)`, `(production, staging)`): Given both rows `local`; tuple `(1, 1)`;
  rows `{env: both, other: local}`; exactly one pre-sentinel payload equal to
  `{"namespace": "identity", "key": "auth.mode", "environment": env, "user_id": None}`.
- @AC-2: delete the staging global row; `"local"` for staging → `(0, 1)` and the staging payload.

**CI and docs (D-8, D-10, D-17, D-24).** Insert `install postgresql (scripts real_pg tests)` (copy of
`ci.yml:512-514`, no `if`) before the `scripts-python` pytest step without editing existing lines; add
`'scripts/local_pg.py'` to the `xstockstrat-analysis` paths-filter (`ci.yml:58`) and
`'services/xstockstrat-config/migrations/*.up.sql'` to the `scripts` filter after `ci.yml:70`; register the
`real_pg` marker in `scripts/pyproject.toml`; update the `scripts/pyproject.toml:9` comment; repoint analysis
`pyproject.toml:34`, `ci.yml:510` and analysis `CLAUDE.md:340` to `scripts/local_pg.py`; add the carve-out
paragraph after `docs/patterns/script-tooling.md:36`; add the Postgres install to the `scripts-python` row of
`docs/patterns/ci-overview.md:22`. `acceptance.feature` @AC-1 becomes a `Scenario Outline` over both
environments (ID unchanged).

**Steps (D-18, D-19).**
1. Fixture move: write `test_local_pg.py` first and record RED (collection error, module absent, before any
   conftest registration line exists); then the module, both registrations, pointers, docs, analysis filter.
   Verify: scripts `6 passed` in `test_local_pg.py`, full scripts suite + ruff green; analysis `-m real_pg`
   pass/skip counts equal before and after; full analysis suite (`--cov=app --cov-fail-under=40`) + ruff green.
2. Regression test landing RED as `xfail(strict=True, raises=psycopg.errors.IndeterminateDatatype)`, CI install
   step, scripts filter, ci-overview row, acceptance Outline. Verify with Postgres and `CI=true`: `3 xfailed`;
   without Postgres and `CI` unset: `3 skipped` (measured pytest 9.2.0 behaviour).
3. The cast; remove the markers. Verify `CI=true` → `3 passed`; full scripts suite + ruff green.

**Deviation (D-15).** Deviation from ledger insights.md:4081 (owner decision 3b, context.md 2026-11-29
triage): the schema is the full ordered replay of `services/xstockstrat-config/migrations/*.up.sql`, not an
owning-migration DDL extract. The statement touches `config.config_values` as shaped by 001, 002, 010, 014,
017 and 045 and seeded by 060, so no single anchored `CREATE TABLE` extract reproduces it. The replay measured
clean on a bare PG16 initdb and costs about 0.7 s per test. Settled; do not re-raise.

## Rejected Alternatives

- `R-1` `initdb -E UTF8` in the shared fixture — rejected because it changes the analysis suite's cluster; fixed per test DB instead.
- `R-2` `from local_pg import local_pg  # noqa` after `sys.path.insert` — rejected because ruff goes red (measured I001) and its fix breaks the import.
- `R-3` Drive the Typer command via `CliRunner` — rejected because it cannot assert the `(1, 1)` / `(0, 1)` tuple.
- `R-4` Append a second `pytest -m real_pg` CI step — rejected because it edits the existing pytest step that feature 324 anchors.
- `R-5` Plain contextmanager wrapped by a fixture in each conftest — rejected because it duplicates the fixture shell and skip/fail contract (C-18).
- `R-6` Module-scoped migrated template DB cloned per test — rejected because it saves ~1.4 s at 3 tests for extra lifecycle and a D-4 variant (C-18 YAGNI).
- `R-7` Drop the subprocess fail-vs-skip case — rejected because it leaves the fail-under-CI contract unpinned (fails.md:3302).

## Open Risks

- [ ] Developer hosts whose initdb locale is neither C nor UTF-8 would reject `ENCODING 'UTF8'` with a visible fixture ERROR (not a silent pass) — note in step 2's verification; no code change.
- [ ] Revisit the per-test full replay (R-6) if the real_pg test count in `scripts/` passes ~10 — no step; recorded for future features.

## Constitution Rules Touched

- `C-08` — honored by: every code-bearing change is paired with tests (`test_local_pg.py`, `test_manage_users_real_pg.py`).
- `C-13` — honored by: the per-test DB fixture and helpers have one consumer (the new test file); no premature fixture home.
- `C-14` — honored by: product spec names the surface as internal (operator CLI).
- `C-15` — honored by: @AC-1/@AC-2 each covered by named tests; @AC-1 stays the same ID as an Outline.
- `C-16` — honored by: no existing guarantee changed; see below.
- `C-18` — honored by: one cast, fixture moved not rewritten, template DB rejected as YAGNI; the insights.md:4081 deviation recorded as an owner decision.
- `P-06` — honored by: step 1 RED (missing module) and step 2 strict xfail on the exact exception, then GREEN.
- `F-01` — honored by: no migration edited; config up-files are read-only test input.
- `F-04` — honored by: every path:line verified by discovery and three adversary passes.
- `F-05` / `F-08` — honored by: per-step verification commands and complete per-step file lists (round-3 adversary).
- `F-06` / `F-07` — not touched (test-only cluster; no config values in source).

## Business Rules Touched (C-16)

- PRESERVE `@AC-71 @FR-17 @feature-345` "The mode command sets the mode without a login" (`docs/sdd/business-rules/platform.feature`) — restored on a real PG by the cast; invalid-value path untouched.
- PRESERVE `@AC-44 @FR-14 @FR-17 @feature-345` "Setting the mode back to local rolls a deployment back" (`platform.feature`) — break-glass now works; notify payload unchanged.
- PRESERVE `@AC-72`, `@AC-50` (`platform.feature`) — CLI validation and other subcommands untouched.
- PRESERVE `@AC-8 @feature-296` (`services/xstockstrat-config/acceptance/fix-config-keys-contract.feature`) and `@AC-1`, `@AC-2`, `@AC-7`, `@AC-8`, `@AC-9` `@feature-258`, `@AC-21 @feature-295` — payload `{namespace, key, environment, user_id}` kept, `environment` a string; asserted by full-dict equality.
- PRESERVE identity / ui / agent `@feature-345` per-mode rules — not touched.
- EXTEND beside `@AC-71` (`platform.feature`) — `set-auth-mode` on a real PostgreSQL for `staging` and `production`, other environment unchanged (this feature's @AC-1 Outline, promoted at integration).
