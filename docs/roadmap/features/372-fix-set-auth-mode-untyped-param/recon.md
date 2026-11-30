# Recon: fix-set-auth-mode-untyped-param

**Created**: 2026-11-29
**From**: product-spec.md
**Tree**: feature/fix-set-auth-mode-untyped-param@4da034a ≡ origin/feature/fix-set-auth-mode-untyped-param; contains origin/main-dev@a030795
**Affected services**: none behaviourally; `scripts/` (manage-users.py + tests + CI `scripts-python`), `xstockstrat-analysis` (test conftest only)

---

## Objective

Make `manage-users.py set-auth-mode` (and so the break-glass `set-auth-mode local`) work against a real
PostgreSQL by typing the one untyped bind parameter in `SET_AUTH_MODE_SQL`, and add a real-PostgreSQL
regression test so this class of driver-level failure cannot ship green behind mocks again. Owner
decisions: the throwaway-Postgres fixture moves to a shared plain module `scripts/local_pg.py`; the test
schema comes from the real config migration up-files.

## Codebase Map

- **`scripts/manage-users.py`** (Python, standalone, PEP 723 deps at `:2-10`, `import psycopg` at `:39`)
  - `AUTH_MODE_ROWS_SQL` — `:516-520` (no params)
  - `SET_AUTH_MODE_SQL` — `:523-531`; 4 positional `%s`: `value_data` (`:523`), `update_reason` (`:524`),
    `environment` predicate (`:526`) — all typed by the `UPDATE`; the 4th is `'environment', %s` inside
    `json_build_object` (`:528-529`) — untyped (the defect). `'user_id', NULL` is a literal and resolves.
    Comment `:522` "Always notifies (D-108)". Final `SELECT` returns `(count(u), count(nt))` (`:530`).
  - `_connect` — `:534-545`; `set_auth_mode` command — `:557-601`, execute at `:590-592` with
    `(value, reason, environment, environment)`, exit-1 on `updated == 0 and value != "local"` `:594-599`.
  - No other `json_build_object`/`pg_notify` with a bind param in `scripts/*.py`.
- **`scripts/tests/`**
  - `conftest.py` (18 lines): `sys.path.insert(0, SCRIPTS_DIR)` `:9`, `load_script()` `:12-18`. No fixtures.
  - `test_manage_users.py`: `load_script("manage-users.py")` `:28,31`; autouse fake `DATABASE_URL` `:41-44`;
    `_mock_conn` `:47`; `TestSetAuthModeCmd` `:369` (SQL-text asserts `:381-399`: params tuple
    `(value, "pilot", "staging", "staging")`, `pg_notify('config_changed'`, `'namespace', 'identity'`,
    `'key', 'auth.mode'`); `test_set_auth_mode_uses_params` `:608-621` (`startswith("WITH u AS")`).
    A `%s::text` cast breaks none of these.
  - No real-DB test exists under `scripts/tests/`.
- **`scripts/pyproject.toml`**: pytest `testpaths = ["tests"]` `:22-23`, no markers, no `--strict-markers`;
  dev extra already has `pytest`, `ruff`, `psycopg[binary]` (`:10-17`, locked in `uv.lock:159,177,535`) —
  no lock change needed. Ruff defaults (line length 88).
- **`services/xstockstrat-analysis/tests/conftest.py`**
  - Movable block `:416-503`: `_PG_HOMEBREW_GLOBS` `:416`, `_pg_version_key` `:419`, `_pg_bin_dir` `:424`
    (`XSTOCKSTRAT_PG_BIN` → `which pg_ctl` → newest `/usr/lib/postgresql/*/bin` / Homebrew), session fixture
    `local_pg` `:439-503` (initdb `-A trust --no-sync`, `pg_ctl` on a Unix socket under `/tmp`,
    `runuser -u postgres` when root, `pytest.fail` under `CI=true` else `pytest.skip`, yields
    `postgresql:///postgres?host=<root>&user=postgres`).
  - Imports used only by the block: `glob` (`:433`), `pwd` (`:457`), `tempfile` (`:453`) — orphaned after
    the move (ruff F401). `os`/`pathlib`/`shutil`/`subprocess` also used elsewhere — grep after move.
  - Stays: `_setup_gen_path` `:26-44`, `snapshot_watcher` `:63-93` (feature 330 imports it),
    `_MIGRATIONS_DIR` `:506`, `pipeline_pool` `:510`, `pipeline_pg(local_pg)` `:515-536`.
  - 12 test files / 348 references consume `local_pg`/`pipeline_pg` by fixture name.
  - `pyproject.toml:31-34` `real_pg` marker text cites `tests/conftest.py local_pg`; ruff `line-length = 100`,
    `select = ["E","F","I","UP"]` `:36-41`.
  - Dockerfile copies the service dir (incl. `tests/`) but never `scripts/local_pg.py`, installs `--no-dev`
    and runs `app.main` — no in-image test run anywhere, so the by-path import is safe.
- **`services/xstockstrat-config/migrations/`** (000–061): `config` schema `000`; `config_values` `001:6-21`
  + audit trigger `001:37-51`; environment columns `002`; insert-audit trigger `010:17-28`; `caller_identity`
  `014`; `user_id`, environment CHECK and `config_values_scope_uniq` `017`; key-form CHECK `045:125-129`;
  `identity/auth.mode` seeded `local` for staging + production, `user_id` NULL, `060:7-12`. No
  `-- requires-env:`, `GRANT`, role, extension or TimescaleDB dependency in any config up-file (grep only,
  not executed).
- **CI `.github/workflows/ci.yml`**
  - paths-filter: `xstockstrat-analysis` `:58` (no `scripts/` path), `scripts` `:68-87` (`'scripts/**'`).
  - analysis job `:455-528`, `working-directory: services/<svc>`, `--cov=app` threshold 40,
    `install postgresql (analysis real_pg tests)` step `:510-514` (comment cites `tests/conftest.py local_pg`).
  - `scripts-python` `:912-945`: checkout, setup-python 3.13, uv, `uv lock --check`, sync, ruff check,
    ruff format --check, pytest. No Postgres install. `CI=true` is implicit on Actions.

## Patterns to REUSE

- Throwaway Postgres → reuse the analysis `local_pg` fixture body as-is (moved, not rewritten), including
  its skip-locally / fail-under-CI contract (`analysis tests/conftest.py:439-503`).
- Postgres binaries in CI → reuse the exact `install postgresql` step `ci.yml:510-514` (append-only to
  `scripts-python`, per the 324 overlap).
- Loading a hyphenated/standalone script in tests → `conftest.load_script` (`scripts/tests/conftest.py:12-18`).
- Loading a module by path from another tree → the same `importlib.util.spec_from_file_location` idiom.
- Schema for a real-PG test without a migration runner → insights.md:4079 (execute owning migration DDL
  directly against `local_pg`); here applied as the ordered config up-files via `psql` (owner decision 3b).
- Real-PG test naming/marking → analysis `*_real_pg.py` + `pytestmark = pytest.mark.real_pg`
  (`test_backtest_run_symbols_real_pg.py:13`).
- Untyped-bind-param fix shape → fails.md:2353 (type-anchor the param in SQL, `$n::type`).

## Existing Business Rules (preserve / extend)

- **PRESERVE** `@AC-71 @FR-17 @feature-345` "The mode command sets the mode without a login" (`docs/sdd/business-rules/platform.feature`) — the `both` row is currently violated on a real PG by this defect; the `oidcc` row (non-zero exit, names allowed values, changes nothing) must hold.
- **EXTEND** (new scenario beside `@AC-71`, `platform.feature`) — `set-auth-mode` succeeds on a real PostgreSQL for `--environment staging|production`, other environment unchanged; promoted at integration (C-16).
- **PRESERVE** `@AC-44 @FR-14 @FR-17 @feature-345` "Setting the mode back to local rolls a deployment back" (`platform.feature`) — depends on this command working and the notify reaching readers.
- **PRESERVE** `@AC-72 @FR-9 @feature-345` "An invalid stored mode reads as local and is logged" (`platform.feature`).
- **PRESERVE** `@AC-50 @FR-12 @FR-16 @feature-345` "unlink-sso refuses the old subject and lets the user link again" (`platform.feature`) — same script.
- **PRESERVE** `@AC-8 @FR-3 @regression @feature-296` (`services/xstockstrat-config/acceptance/fix-config-keys-contract.feature`) — `config_changed` payload `{namespace, key, environment, user_id}` with `environment` a string; changing keys/types would be a CHANGE.
- **PRESERVE** `@AC-1`, `@AC-2`, `@AC-7`, `@AC-8`, `@AC-9` `@feature-258` (`services/xstockstrat-config/acceptance/fix-config-stream-resilience.feature`) and `@AC-21 @feature-295` (`fix-config-keys-drift.feature`) — config `config_changed` readers.
- **PRESERVE** identity `@AC-16`, `@AC-17`, `@AC-31`, `@AC-75`; ui `@AC-41`, `@AC-45`, `@AC-46`, `@AC-47`, `@AC-49`, `@AC-69`; agent `@AC-32`, `@AC-42`, `@AC-43` (all `@feature-345`, `*/acceptance/authelia-sso.feature`) — per-mode behaviour, untouched.
- No analysis acceptance suite (56 suites) mentions `local_pg`, conftest or `real_pg` — the fixture move is harness-only.

## Dependencies

- Proto/RPC: none
- Migration: none (config migrations are read as test input only)
- Config keys: `identity/auth.mode` (existing, seeded by `060`) — unchanged
- Inter-service edges: none (CLI → Postgres `config_changed` NOTIFY → config service LISTEN; payload unchanged)
- New env vars / ports: none (`XSTOCKSTRAT_PG_BIN`, `CI` already honoured by the fixture)

## Risks / Not-found

- **Paths-filter gap** (insights.md:4064 rule): a PR touching only `scripts/local_pg.py` would not run the
  analysis job — `ci.yml:58` must gain `'scripts/local_pg.py'`.
- **CI provisioning** (fails.md:3302): `scripts-python` has no Postgres; under `CI=true` the fixture fails,
  so the job must get the install step in the same PR or CI goes red.
- **Lint profile change**: moving code from analysis ruff (100 cols) to scripts ruff defaults (88) may need
  reformatting; `ruff format` under `scripts/`.
- **Orphaned imports** in analysis conftest after the move (`glob`, `pwd`, `tempfile`; check others) — F401.
- **Fixture registration**: pytest registers a fixture only if the fixture object is in the conftest namespace;
  the re-export needs `# noqa: F401` (ruff F) in both conftests.
- **Stale pointers** to `tests/conftest.py local_pg`: analysis `pyproject.toml:34`, `ci.yml:510-511`,
  analysis `CLAUDE.md:339-343`.
- **Migration apply method unverified**: config up-files 000–061 have no env/role/extension deps by grep,
  but have not been executed on a bare initdb; `scratch_db.ScratchDb` needs `migrate` + a `DATABASE_URL`
  with a database name and its `scratch_urls` was not checked against a Unix-socket DSN.
- **Mocked-test trap** (fails.md:2253, 2353): SQL-text asserts in `test_manage_users.py` stay green whatever
  Postgres does — the new test must drive real psycopg server-side binding, not a mock.
- **Overlaps** (WARN): 324 anchors `test_manage_users.py` lines and `scripts-python` step list — new test in a
  new file, CI step appended; 330 imports `snapshot_watcher` — leave intact.
- Not found: any documented scripts-harness rule about tests needing external binaries; `requirements-manage-users.txt` not read.

## Recommended Scope

1. Move `local_pg` (+ helpers) into `scripts/local_pg.py`; re-export from both conftests; drop orphaned
   imports; repoint stale pointers; add `real_pg` marker to `scripts/pyproject.toml`; append Postgres
   install to `scripts-python`; add `scripts/local_pg.py` to the analysis paths-filter. Analysis suite stays green.
2. Test (RED): new `scripts/tests/test_manage_users_real_pg.py` covering @AC-1/@AC-2 against config
   migrations applied to `local_pg`; fails with `IndeterminateDatatype` on today's SQL.
3. Fix (GREEN): `'environment', %s::text` in `SET_AUTH_MODE_SQL`.
