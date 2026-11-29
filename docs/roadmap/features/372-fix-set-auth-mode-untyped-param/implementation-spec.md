# Implementation Spec: fix-set-auth-mode-untyped-param

**Status**: `pending`
**Created**: 2026-11-29
**Feature**: `docs/roadmap/features/372-fix-set-auth-mode-untyped-param/feature.md`
**Total Steps**: 3
**Feature Branch**: `feature/fix-set-auth-mode-untyped-param`

---

## Execution Summary

This spec follows design.md § Steps (D-18, D-19). Decisions are cited as `D-n` and rejected
alternatives as `R-n` (debate.md). Where a step says "as D-n", that decision governs the behaviour
and this spec adds only the files, symbols, exact text and verification.

1. **Fixture move (Step 1).** The analysis `local_pg` block moves into a plain module,
   `scripts/local_pg.py`. Both conftests register it by path. Its contract is pinned by
   `scripts/tests/test_local_pg.py`, and the pointers, the carve-out doc and the analysis
   paths-filter change with it. This step comes first because Step 2 needs the fixture in the
   scripts suite.
2. **Regression test, RED (Step 2).** `scripts/tests/test_manage_users_real_pg.py` runs the real
   `SET_AUTH_MODE_SQL` against the config migrations replayed into a per-test UTF8 database. It
   lands as `xfail(strict=True, raises=psycopg.errors.IndeterminateDatatype)`. The same step adds
   the CI Postgres install, the `scripts` paths-filter entry, the `real_pg` marker, the ci-overview
   row and the `acceptance.feature` Outline.
3. **Fix, GREEN (Step 3).** `'environment', %s::text` in `SET_AUTH_MODE_SQL`, and the xfail markers
   are removed.

Each step passes its own **Verification** on a tree that holds only the steps before it, so no
`**Lands with**` unit is declared (step-constraints §C: no trigger applies).

**Consumer surfaces (C-14).** None. The product spec marks the feature internal and platform-only:
the operator CLI `scripts/manage-users.py set-auth-mode`. No UI segment or Agent tool changes, so
there is no UI or agent step. That is a decision, not an omission.

**Proto / migration / config key.** None. No `proto`, `proto-gen`, `migration` or `config` step
exists. Config up-files are read-only test input (F-01).

**Baselines measured this session** on `feature/fix-set-auth-mode-untyped-param@9aabebb` (root, PG16
at `/usr/lib/postgresql/16/bin`, `postgres` user present):
- scripts: `543 passed`; `ruff check .` clean; `ruff format --check .` → `64 files already formatted`.
- analysis `-m real_pg` (with and without `CI=true`): `91 passed, 2071 deselected`.
- analysis full suite `CI=true pytest --cov=app --cov-fail-under=40`: `2162 passed`, total coverage
  92.28%; `ruff check .` clean; `ruff format --check .` → `168 files already formatted`.

## Scenario Coverage (C-15)

| Scenario | Covered by | Test |
|---|---|---|
| `@AC-1` (Outline: staging / production) | Step 2 (RED), Step 3 (GREEN) | `test_set_auth_mode_changes_only_target_environment_and_notifies[staging-production]`, `[production-staging]` |
| `@AC-2` | Step 2 (RED), Step 3 (GREEN) | `test_set_auth_mode_without_seeded_row_updates_nothing_and_notifies` |

Each FR is covered: FR-1 and FR-2 by `@AC-1`, FR-3 by `@AC-2`. The acceptance outcome "reports N rows
updated and 1 notification sent" is the statement's `(1, 1)` / `(0, 1)` tuple, not CLI stdout
(context.md, sdd-review round 4; R-3).

## Step Dependencies

- Step 2 requires Step 1: the test requests the `local_pg` fixture, which Step 1 registers in
  `scripts/tests/conftest.py`, and it calls `pg_bin_dir()`, which Step 1 creates in `scripts/local_pg.py`.
- Step 3 requires Step 2: Step 2's strict-xfail runs are the RED evidence for the Step 3 fix (P-06).
- Step 2 [test] covers Step 3 [service]. The test lands before the fix by design (D-7). There is no
  `**Lands with**`, because Step 2 passes its own Verification (`3 xfailed`) without Step 3.
- C-16 EXTEND: at the integration PR (`/sdd-execute`), the `@AC-1` Outline is promoted into
  `docs/sdd/business-rules/platform.feature` beside `@AC-71` (`platform.feature:2897`). No step does
  this here.
- Overlaps (sdd-review, WARN only): feature 324 anchors `scripts/tests/test_manage_users.py` line
  numbers and the `scripts-python` step list. So that file stays untouched, the new tests are new files,
  and the CI step is inserted without editing existing step lines (R-4). Feature 330 imports
  `snapshot_watcher` from the analysis conftest; it stays untouched.

---

### Step 1 — test: move `local_pg` into the shared module `scripts/local_pg.py`

**Status**: `pending`
**Service**: `scripts/` (test harness) and `xstockstrat-analysis` (test conftest only, no behaviour change)
**Files**:
- `scripts/tests/test_local_pg.py` — create
- `scripts/local_pg.py` — create
- `scripts/tests/conftest.py` — modify
- `services/xstockstrat-analysis/tests/conftest.py` — modify
- `services/xstockstrat-analysis/pyproject.toml` — modify
- `services/xstockstrat-analysis/CLAUDE.md` — modify
- `docs/patterns/script-tooling.md` — modify
- `.github/workflows/ci.yml` — modify

**Reviewers**: `xstockstrat-analysis` owner — backtest reproducibility (the real_pg harness its suite runs on); Platform Lead — CI gate parity (paths-filter, shared fixture across two suites)

**Codebase Evidence**:
- Movable block: `services/xstockstrat-analysis/tests/conftest.py:416-503`. It holds `_PG_HOMEBREW_GLOBS`
  `:416`, `_pg_version_key` `:419-421`, `_pg_bin_dir` `:424-436` (`XSTOCKSTRAT_PG_BIN` → `shutil.which("pg_ctl")`
  → `max(found, key=_pg_version_key)` over `/usr/lib/postgresql/*/bin` and Homebrew), and
  `@pytest.fixture(scope="session") def local_pg()` `:439-503`. In `local_pg`, `_unavailable` `:444-447`
  calls `pytest.fail(f"local_pg: {reason}")` under `CI == "true"` and `pytest.skip` otherwise; the
  missing-binaries call is at `:451`, the root/`runuser` path at `:455-462`, the start-failure path at
  `:491-494`, and the yielded DSN `postgresql:///postgres?host={root}&user=postgres` is at `:496`.
- Imports at analysis `conftest.py:6-23`. Grep this session (all lines outside `:416-503`) found 0 uses
  of `glob.`, `os.`, `pwd.`, `shutil.`, `subprocess.` and `tempfile.`, so those six imports are dropped
  (D-3). `pathlib` is still used at `:28` and `:506`. `importlib` is not imported today.
- Kept in the analysis conftest: `_setup_gen_path` `:26-44`, `snapshot_watcher` (feature 330),
  `_MIGRATIONS_DIR` `:506`, `pipeline_pool` `:510`, and `pipeline_pg(local_pg)` `:515-536`, which
  consumes the fixture by name.
- No caller outside the block references `_pg_bin_dir`, `_pg_version_key` or `_PG_HOMEBREW_GLOBS`
  (grep over `services/` and `scripts/` `*.py`, this session).
- `scripts/tests/conftest.py:8-9` (`SCRIPTS_DIR`, `sys.path.insert`) and `:12-18` (`load_script`, which
  uses `spec_from_file_location(path.stem.replace("-", "_"), path)`). `scripts/local_pg.py` is absent
  (`ls`, this session).
- Stale pointers: analysis `pyproject.toml:34` `markers = ["real_pg: needs a local PostgreSQL binary (tests/conftest.py local_pg)"]`;
  `ci.yml:510-511` comment `(tests/conftest.py` / `# local_pg)`; analysis `CLAUDE.md:339-340` "`local_pg` fixture
  (`tests/conftest.py`)".
- `ci.yml:58` analysis paths-filter is `['services/xstockstrat-analysis/**', 'services/xstockstrat-indicators/migrations/*_seed_formula_templates.up.sql']`.
  It has no `scripts/` entry (recon risk; insights.md:4064 rule).
- `docs/patterns/script-tooling.md:12-16` has rule 1 (stdlib-only standalone tool) and rule 2
  (`scripts/tests/test_<name>.py`), `## Harness` is at `:27`, and the last harness line is `:36`.
- Scripts ruff uses defaults (`scripts/pyproject.toml:25-27`: no `line-length`, no `select`). Analysis
  ruff is `line-length = 100`, `select = ["E","F","I","UP"]` (`pyproject.toml:37-41`).

**TDD**: `red-green required` — RED is a collection error (`FileNotFoundError` for the absent
`scripts/local_pg.py`), recorded **before** `scripts/local_pg.py` and the conftest registration line
exist (D-18; O-12). GREEN is `6 passed`.

**Covers**: — (harness; no `@AC-*`; the fixture contract is pinned by `test_local_pg.py`)

**Instructions**:
1. **RED first.** Create `scripts/tests/test_local_pg.py`. It has a one-line module docstring,
   `lp = load_script("local_pg.py")` (`from conftest import load_script`), and only the imports it uses
   (D-23). Never bind the module as `local_pg`, because that would shadow the fixture. Write exactly
   six tests (D-16, D-19, D-20):
   1. `XSTOCKSTRAT_PG_BIN` wins over a `pg_ctl` on PATH. Make `tmp_path/"path"/"pg_ctl"` executable,
      `monkeypatch.setenv("PATH", <that dir>)` and `setenv("XSTOCKSTRAT_PG_BIN", "/override/bin")`.
      Expect `lp.pg_bin_dir() == "/override/bin"`.
   2. `pg_ctl` on PATH. Use the same PATH dir and `delenv("XSTOCKSTRAT_PG_BIN", raising=False)`.
      Expect `== str(<that dir>)`.
   3. Newest install by number. Set PATH to an empty `tmp_path` dir and delenv the override. Create
      `tmp_path/"9"/"bin"/"initdb"` and `tmp_path/"16"/"bin"/"initdb"`, and `tmp_path/"17"/"bin"` with no
      `initdb`. Replace the module's `glob` binding, not stdlib (D-19 A2):
      `monkeypatch.setattr(lp, "glob", SimpleNamespace(glob=fake))`. `fake(pattern)` returns
      `[str(tmp_path / v / "bin") for v in ("9", "16", "17")]` for `"/usr/lib/postgresql/*/bin"` and
      `[]` otherwise, as `str` paths (D-20). Expect `== str(tmp_path / "16" / "bin")`. A string max
      would pick 9.
   4. No install anywhere. Use the same env, with `fake` always returning `[]`. Expect `lp.pg_bin_dir() is None`.
   5. Fail under CI. Write a tmp project: `pytest.ini` (`[pytest]`, D-19 A1), a `conftest.py` that loads
      `<SCRIPTS_DIR>/local_pg.py` with `importlib.util.spec_from_file_location` and assigns
      `local_pg = _mod.local_pg`, and `test_x.py` with `def test_needs_pg(local_pg): pass`. Run
      `subprocess.run([sys.executable, "-m", "pytest", "-p", "no:cacheprovider", "-rs", str(proj)], cwd=proj, capture_output=True, text=True, env=env, timeout=120)`.
      `env` is built from an allowlist only: `PATH` and `HOME` from `os.environ`,
      `XSTOCKSTRAT_PG_BIN=str(tmp_path / "missing")`, `PYTEST_DISABLE_PLUGIN_AUTOLOAD="1"`, plus
      `CI="true"`. Assert `returncode == 1`, `"1 error" in stdout` and `"Failed: local_pg: " in stdout`.
   6. Skip locally. Use the same project and env without `CI`. Assert `returncode == 0`,
      `"1 skipped" in stdout` and `"local_pg: " in stdout` (the `-rs` skip reason).

   Run it and record the RED (Verification 1).
2. Create `scripts/local_pg.py`. Move `services/xstockstrat-analysis/tests/conftest.py:416-503` into it
   **unchanged** (D-2), except for these edits:
   - Add a one-line module docstring, e.g.
     `"""Shared pytest fixture: a throwaway PostgreSQL for real_pg tests (scripts and analysis suites)."""`.
   - Add the imports `glob`, `os`, `pathlib`, `pwd`, `shutil`, `subprocess`, `tempfile` and `pytest`.
   - Rename `_pg_bin_dir` to public `pg_bin_dir`, including its call site in `local_pg` (`:449`).
   - Reflow with `ruff format` to scripts' profile.

   Keep `_PG_HOMEBREW_GLOBS`, `_pg_version_key`, the session scope, the `_unavailable` skip/fail
   contract, the `runuser` path and the yielded DSN as they are. Do not add `initdb -E UTF8` (R-1).
3. `scripts/tests/conftest.py`: after `load_script` (`:12-18`), append
   `local_pg = load_script("local_pg.py").local_pg` (D-3). Use this idiom, not a `from local_pg import`
   after `sys.path.insert` (R-2: ruff I001).
4. `services/xstockstrat-analysis/tests/conftest.py`:
   - Delete `:416-503`.
   - Remove the imports `glob`, `os`, `pwd`, `shutil`, `subprocess` and `tempfile` (`:9,10,12,13,14,16`).
   - Add `import importlib.util` in sorted position.
   - At the deleted block's position, add:
     ```python
     _LOCAL_PG = pathlib.Path(__file__).resolve().parents[3] / "scripts" / "local_pg.py"
     _local_pg_spec = importlib.util.spec_from_file_location("local_pg", _LOCAL_PG)
     _local_pg_mod = importlib.util.module_from_spec(_local_pg_spec)
     _local_pg_spec.loader.exec_module(_local_pg_mod)
     local_pg = _local_pg_mod.local_pg
     ```
     `parents[3]` is the repo root. It is an assignment, not an import, so no `noqa` is needed.

   Leave `snapshot_watcher`, `_MIGRATIONS_DIR`, `pipeline_pool` and `pipeline_pg` untouched.
5. Repoint the pointers:
   - Analysis `pyproject.toml:34` →
     `markers = ["real_pg: needs a local PostgreSQL binary (scripts/local_pg.py local_pg)"]`.
   - `ci.yml:510`: replace `(tests/conftest.py` with `(scripts/local_pg.py`. Line 511 is unchanged.
   - Analysis `CLAUDE.md:340`: replace `` (`tests/conftest.py`) `` with
     `` (`scripts/local_pg.py`, registered by `tests/conftest.py`) ``. Reflow the paragraph only as
     needed.
6. `ci.yml:58`: append `'scripts/local_pg.py'` to the `xstockstrat-analysis` list.
7. `docs/patterns/script-tooling.md`: after `:36`, inside `## Harness`, add one paragraph (D-9, D-17).
   Rules 0–5 keep their numbers. Text:
   "`scripts/local_pg.py` is a shared pytest fixture module, not a tool. `scripts/tests/conftest.py` and
   `services/xstockstrat-analysis/tests/conftest.py` both load it by path to register the session
   `local_pg` fixture. Rule 1 does not apply to it, and rule 2 holds through
   `scripts/tests/test_local_pg.py`."

**Verification**:
1. RED, after Instruction 1 only:
   `cd scripts && uv run --extra dev pytest tests/test_local_pg.py -p no:cacheprovider`. Expect a
   collection `ERROR` naming `FileNotFoundError` and `local_pg.py`, and exit code ≠ 0.
2. GREEN: `cd scripts && uv run --extra dev pytest tests/test_local_pg.py -p no:cacheprovider` → `6 passed`.
3. Full scripts suite and lint:
   `cd scripts && uv run --extra dev pytest -q -p no:cacheprovider && uv run --extra dev ruff check . && uv run --extra dev ruff format --check .`.
   Expect `549 passed` (543 baseline + 6), ruff clean and the format check clean.
4. Analysis real-PG parity: `cd services/xstockstrat-analysis && CI=true uv run --no-sync pytest -m real_pg -q -p no:cacheprovider`.
   Expect `91 passed, 2071 deselected`, the same as the baseline.
5. Analysis full suite, coverage and lint:
   `cd services/xstockstrat-analysis && CI=true uv run --no-sync pytest --cov=app --cov-fail-under=40 -q -p no:cacheprovider && uv run --no-sync ruff check . && uv run --no-sync ruff format --check .`.
   Expect `2162 passed`, coverage ≥ 40% and ruff clean.
6. No stale pointer is left:
   `grep -rn "tests/conftest.py local_pg\|(tests/conftest.py$" services/xstockstrat-analysis/pyproject.toml .github/workflows/ci.yml services/xstockstrat-analysis/CLAUDE.md`
   should return nothing. `grep -n "_pg_bin_dir\|^import \(glob\|os\|pwd\|shutil\|subprocess\|tempfile\)$" services/xstockstrat-analysis/tests/conftest.py`
   should also return nothing.
7. Workflow still parses: `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/ci.yml'))"`
   exits 0, and `grep -n "'scripts/local_pg.py'" .github/workflows/ci.yml` matches line 58.
8. C-13: `test_local_pg.py` declares no domain data. Its tmp-project strings have one consumer and stay
   inline (compliant).

---

### Step 2 — test: real-PostgreSQL regression test for `SET_AUTH_MODE_SQL` (RED as strict xfail)

**Status**: `pending`
**Service**: `scripts/` (`manage-users.py` tests); statement under test writes `config.config_values` and notifies `config_changed` (`xstockstrat-config` readers)
**Files**:
- `scripts/tests/test_manage_users_real_pg.py` — create
- `scripts/pyproject.toml` — modify
- `.github/workflows/ci.yml` — modify
- `docs/patterns/ci-overview.md` — modify
- `docs/roadmap/features/372-fix-set-auth-mode-untyped-param/acceptance.feature` — modify

**Reviewers**: `xstockstrat-config` owner — environment (`production`/`staging`) / global-per-user scoping, WatchConfig stream stability (`config_changed` payload shape); Platform Lead — CI gate parity (Postgres in `scripts-python`, paths-filter)

**Codebase Evidence**:
- `scripts/manage-users.py:516-520` has `AUTH_MODE_ROWS_SQL`, which selects `environment, value_data, updated_by`
  for `namespace = 'identity' AND key = 'auth.mode' AND user_id IS NULL ORDER BY environment`.
- `scripts/manage-users.py:523-531` has `SET_AUTH_MODE_SQL` with four `%s`. The fourth is
  `'environment', %s, 'user_id', NULL)::text` inside `json_build_object` (`:528-529`), and the final
  `SELECT (SELECT count(*) FROM u), (SELECT count(*) FROM nt)` is at `:530`.
- `set_auth_mode` executes `(value, reason, environment, environment)` and then `conn.commit()`
  (`:590-593`). The test mirrors this (D-6).
- `scripts/tests/conftest.py:8,12-18` provides `SCRIPTS_DIR` and `load_script`.
- `services/xstockstrat-config/migrations/` holds 58 files matching `*.up.sql` (`000_schema.up.sql` … `061_analysis_pipeline_keys.up.sql`).
  `060_authelia_sso_keys.up.sql:4-12` seeds `('identity','auth.mode',…,'local',…,'staging',NULL)` and the
  same row for `'production'`. In the design rounds the orchestrator measured a full replay at 0.69 s
  that applies cleanly on bare PG16 (D-5, D-13).
- Pinned versions: `scripts/uv.lock:159-160` psycopg `3.3.8`, `:361-362` pytest `9.2.0`. The fixture
  skip under strict xfail was measured as SKIPPED, and a fixture `pytest.fail` as ERROR (context.md,
  round 3).
- Real-PG test pattern: `services/xstockstrat-analysis/tests/test_backtest_run_symbols_real_pg.py:13`
  `pytestmark = pytest.mark.real_pg`.
- `scripts/pyproject.toml:9` comment ends with "for test_manage_users.py only.". `:22-23` has
  `[tool.pytest.ini_options]` with `testpaths = ["tests"]`, no `markers` and no `--strict-markers`.
- `ci.yml:912-945` is the `scripts-python` job (`working-directory: scripts`). Its `- name: pytest`
  is at `:944-945`, and it has no Postgres install. The analysis install step to copy is at `:512-514`:
  `ls /usr/lib/postgresql/*/bin/initdb || (sudo apt-get update && sudo apt-get install -y --no-install-recommends postgresql)`.
- `ci.yml:68-70` is the `scripts` filter: `'scripts/**'`, then `'services/*/migrations/*_seed_*'` at `:70`.
  `060_authelia_sso_keys` does not match `*_seed_*`, so the config up-files are not covered (D-10).
- `docs/patterns/ci-overview.md:22` is the `scripts-python` row: "`uv lock --check`, `ruff check` +
  `ruff format --check` over every Python script, and `pytest scripts/tests`".
- `acceptance.feature` `@AC-1` is a plain `Scenario:` over staging only. D-12 makes it a
  `Scenario Outline` with the same ID (C-15 append-only IDs).

**TDD**: `red-green required` — this step is the RED for Step 3. Strict xfail on the exact
exception: a pass, a fixture ERROR or any other exception fails the run (D-7).

**Covers**: `AC-1, AC-2`

**Instructions**:
1. Create `scripts/tests/test_manage_users_real_pg.py` (D-4..D-7, D-11..D-14, D-21, D-22):
   - Module docstring: one line naming feature 372 `@AC-1`/`@AC-2`.
   - Imports, exactly as D-21: `json`, `os`, `subprocess`, `uuid`, `psycopg`, `pytest`,
     `from conftest import SCRIPTS_DIR, load_script`, `from psycopg import sql` and
     `from psycopg.conninfo import make_conninfo`, ordered by ruff. `import psycopg` precedes the xfail
     decorator.
   - `pytestmark = pytest.mark.real_pg`, `mu = load_script("manage-users.py")` and
     `pg_bin_dir = load_script("local_pg.py").pg_bin_dir`. Never bind the name `local_pg` here.
   - `_CONFIG_MIGRATIONS = SCRIPTS_DIR.parent / "services" / "xstockstrat-config" / "migrations"`.
   - `@pytest.fixture def config_db(local_pg)` (function scope, D-13). It:
     - opens `with psycopg.connect(local_pg, autocommit=True) as admin:` and runs
       `sql.SQL("CREATE DATABASE {} TEMPLATE template0 ENCODING 'UTF8'").format(sql.Identifier(f"cfg_{uuid.uuid4().hex}"))`;
     - sets `dsn = make_conninfo(local_pg, dbname=<name>)`;
     - for each `sorted(_CONFIG_MIGRATIONS.glob("*.up.sql"))`, runs
       `subprocess.run([os.path.join(pg_bin_dir(), "psql"), "-X", "-q", "-v", "ON_ERROR_STOP=1", "--single-transaction", "-d", dsn, "-f", str(path)], capture_output=True, text=True, env={**os.environ, "PGCLIENTENCODING": "UTF8"}, timeout=60)`,
       and on a non-zero return calls `pytest.fail(f"{path.name}: {stderr[-500:]}", pytrace=False)`;
     - returns `dsn`.

     There is no teardown `DROP` (D-14) and no template DB (R-6).
   - `_modes(dsn)`: `with psycopg.connect(dsn) as conn:` and return
     `{env: value for env, value, _ in conn.execute(mu.AUTH_MODE_ROWS_SQL).fetchall()}`. This reuses the
     script's own read SQL.
   - `_set_auth_mode(dsn, value, environment)` (D-6, D-11, D-22):
     - Open the listener first: `with psycopg.connect(dsn, autocommit=True) as listener:`,
       `listener.execute("LISTEN config_changed")`.
     - Then `with psycopg.connect(dsn) as writer:`. Set
       `result = writer.execute(mu.SET_AUTH_MODE_SQL, (value, "feature-372 test", environment, environment)).fetchone()`
       and call `writer.commit()`. Then run `writer.execute("NOTIFY config_changed, '__sentinel__'")`
       and call `writer.commit()`.
     - Iterate `listener.notifies(timeout=5.0)`. On payload `__sentinel__`, `break`. Otherwise append
       `json.loads(payload)`. In the loop's `else:` branch, call
       `pytest.fail("sentinel NOTIFY not received", pytrace=False)`.
     - Return `(result, payloads)`.
   - `_XFAIL = pytest.mark.xfail(strict=True, raises=psycopg.errors.IndeterminateDatatype, reason="feature 372: untyped environment param in SET_AUTH_MODE_SQL")`.
   - `@AC-1`: `@_XFAIL`, `@pytest.mark.parametrize(("env", "other"), [("staging", "production"), ("production", "staging")])`,
     `def test_set_auth_mode_changes_only_target_environment_and_notifies(config_db, env, other)`.
     1. Given: `_modes(config_db) == {"production": "local", "staging": "local"}`.
     2. Run `_set_auth_mode(config_db, "both", env)`.
     3. Assert the tuple is `(1, 1)`.
     4. Assert `_modes(...) == {env: "both", other: "local"}`.
     5. Assert `payloads == [{"namespace": "identity", "key": "auth.mode", "environment": env, "user_id": None}]`
        (full-dict equality preserves `@AC-8 @feature-296`).
   - `@AC-2`: `@_XFAIL`, `def test_set_auth_mode_without_seeded_row_updates_nothing_and_notifies(config_db)`.
     1. `with psycopg.connect(config_db) as conn:`, then
        `DELETE FROM config.config_values WHERE namespace = 'identity' AND key = 'auth.mode' AND environment = 'staging' AND user_id IS NULL`.
     2. Run `_set_auth_mode(config_db, "local", "staging")`.
     3. Assert the tuple is `(0, 1)`.
     4. Assert `_modes(...) == {"production": "local"}`.
     5. Assert `payloads == [{"namespace": "identity", "key": "auth.mode", "environment": "staging", "user_id": None}]`.
2. `scripts/pyproject.toml` (D-17):
   - Change the `:9` comment to
     `# typer/bcrypt/psycopg/questionary mirror requirements-manage-users.txt, for the test_manage_users*.py tests.`
   - Under `[tool.pytest.ini_options]` (`:22`), add
     `markers = ["real_pg: needs the throwaway PostgreSQL from the local_pg fixture (scripts/local_pg.py)"]`.
   - Dependencies do not change, so no `uv lock` change is needed (psycopg, pytest and ruff are
     already in `dev`, `:10-17`).
3. `.github/workflows/ci.yml`. Make only additions and edit no existing line (R-4; feature 324
   anchors):
   - After `:70`, add `              - 'services/xstockstrat-config/migrations/*.up.sql'` (D-10).
   - Before `      - name: pytest` (`:944`) in `scripts-python`, insert:
     ```yaml
           # The scripts real_pg tests start a throwaway PostgreSQL from local binaries
           # (scripts/local_pg.py) and fail rather than skip under CI, so the binaries must be present.
           - name: install postgresql (scripts real_pg tests)
             run: ls /usr/lib/postgresql/*/bin/initdb || (sudo apt-get update && sudo apt-get install -y --no-install-recommends postgresql)
     ```
     This is a copy of `:512-514` without the `if` (D-8).
4. `docs/patterns/ci-overview.md:22` (D-24): in the `scripts-python` row, insert
   "installs postgresql for the `real_pg` tests, " before "and `pytest scripts/tests`".
5. `acceptance.feature` (D-12). Turn `@AC-1` (tags unchanged: `@AC-1 @FR-1 @FR-2 @regression`) into a
   `Scenario Outline:` with `"<env>"` / `"<other>"` in the When, the second Then line and the payload
   line, and add:
   ```gherkin
       Examples:
         | env        | other      |
         | staging    | production |
         | production | staging    |
   ```
   `@AC-2` is unchanged.

**Verification**:
1. RED with Postgres and CI:
   `cd scripts && CI=true uv run --extra dev pytest tests/test_manage_users_real_pg.py -rxX -p no:cacheprovider`.
   Expect `3 xfailed` and the xfail reason. A strict xfail on `raises=` means any other exception
   or a pass fails the run.
2. Skips cleanly without Postgres:
   `cd scripts && env -u CI XSTOCKSTRAT_PG_BIN=/nonexistent uv run --extra dev pytest tests/test_manage_users_real_pg.py -rs -p no:cacheprovider`.
   Expect `3 skipped` with reason `local_pg: …`. Open risk: on a developer host whose initdb locale
   is neither C nor UTF-8, `ENCODING 'UTF8'` is rejected and shows as a fixture ERROR, never a
   silent pass. That is acceptable, and no code change is made for it.
3. Full scripts suite and lint, with no coverage threshold for `scripts/` (ci-overview `scripts-python`
   row: —; this step leaves that column unchanged):
   `cd scripts && CI=true uv run --extra dev pytest -q -p no:cacheprovider && uv run --extra dev ruff check . && uv run --extra dev ruff format --check .`.
   Expect `549 passed, 3 xfailed`, ruff clean and the format check clean. `uv lock --check` exits 0.
4. CI file is additive only: before committing, `git diff --numstat HEAD -- .github/workflows/ci.yml`
   (HEAD = the Step 1 commit) shows `<N>	0`, meaning lines were added and none deleted, and
   `python3 -c "import yaml; yaml.safe_load(open('.github/workflows/ci.yml'))"` exits 0.
   `grep -n "install postgresql (scripts real_pg tests)\|services/xstockstrat-config/migrations/\*.up.sql" .github/workflows/ci.yml`
   should return two lines.
5. Acceptance: `grep -n "Scenario Outline\|Examples:\|production | staging" docs/roadmap/features/372-fix-set-auth-mode-untyped-param/acceptance.feature`
   should show the Outline, the Examples and both rows, and `grep -c "@AC-1 " …` → 1.
6. C-13: the expected payload dicts and the DELETE predicate have one consumer, this file, so they
   stay inline (compliant). `grep -rn "auth.mode" scripts/tests/*.py` shows no second declaration
   site for a shared fixture.

---

### Step 3 — service: type the `environment` parameter in `SET_AUTH_MODE_SQL` (GREEN)

**Status**: `pending`
**Service**: `scripts/` (`manage-users.py`, operator CLI)
**Files**:
- `scripts/manage-users.py` — modify
- `scripts/tests/test_manage_users_real_pg.py` — modify

**Reviewers**: `xstockstrat-config` owner — environment (`production`/`staging`) / global-per-user scoping, WatchConfig stream stability (`config_changed` payload `environment` stays a JSON string)

**Codebase Evidence**:
- `scripts/manage-users.py:528-529`:
  `"nt AS (SELECT pg_notify('config_changed', json_build_object('namespace', 'identity', "` /
  `"'key', 'auth.mode', 'environment', %s, 'user_id', NULL)::text) AS sent) "`.
  `json_build_object` is `VARIADIC "any"`, so the fourth `%s` has no inferable type. `$1`–`$3` are
  typed by the `UPDATE` at `:524-527` (D-1).
- The params tuple at `:591` `(value, reason, environment, environment)` does not change.
- The mocked SQL-text assertions are unaffected by the cast:
  - `scripts/tests/test_manage_users.py:392-398`: `startswith("WITH u AS")`, params
    `(value, "pilot", "staging", "staging")`, `"pg_notify('config_changed'"`, `"'namespace', 'identity'"`
    and `"'key', 'auth.mode'"`.
  - `:617-621`.
- Ledger fix shape: fails.md 2026-09-16 (opportunities-server-side-filters). Type-anchor the bound
  param in SQL as `$n::type`.

**TDD**: `red-green required` — the RED is Step 2's `3 xfailed` (strict, `IndeterminateDatatype`);
the GREEN is `3 passed` after the cast and the marker removal.

**Covers**: — (GREEN for `AC-1`, `AC-2`, which Step 2 covers)

**Instructions**:
1. `scripts/manage-users.py:529`: change `'environment', %s, 'user_id', NULL` to
   `'environment', %s::text, 'user_id', NULL`. Change no other placeholder, the params tuple, the
   comment at `:522` or the exit-1 handling (out of scope).
2. `scripts/tests/test_manage_users_real_pg.py`: delete the `_XFAIL` definition and both `@_XFAIL`
   decorators. Change nothing else.

**Verification**:
1. GREEN: `cd scripts && CI=true uv run --extra dev pytest tests/test_manage_users_real_pg.py -v -p no:cacheprovider` → `3 passed`
   (`[staging-production]`, `[production-staging]`, and `…without_seeded_row…`).
2. `grep -n "%s::text" scripts/manage-users.py` should return exactly one line (`'environment', %s::text`),
   and `grep -c "xfail" scripts/tests/test_manage_users_real_pg.py` → `0`.
3. Full scripts suite and lint, with no coverage threshold for `scripts/` (ci-overview `scripts-python`
   row: —):
   `cd scripts && CI=true uv run --extra dev pytest -q -p no:cacheprovider && uv run --extra dev ruff check . && uv run --extra dev ruff format --check .`.
   Expect `552 passed`, ruff clean and the format check clean. The mocked `TestSetAuthModeCmd` and
   `test_set_auth_mode_uses_params` stay green.

---

## Deviation Log

_Populated by /sdd-execute as implementation proceeds._
