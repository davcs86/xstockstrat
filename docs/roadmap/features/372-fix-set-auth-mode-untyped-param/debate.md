# Debate Register: fix-set-auth-mode-untyped-param

**State**: approved
**Mode**: full
**Rounds run**: 3 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-29 | /sdd-design | 10 | 5 | 4 | 8 | 0 | yes |
| 2 | 2026-11-29 | /sdd-design | 8 | 2 | 4 | 4 | 0 | yes |
| 3 | 2026-11-29 | /sdd-design | 6 | 0 | 5 | 5 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Fix = cast only the 4th placeholder: `'environment', %s::text` in `SET_AUTH_MODE_SQL`; params tuple unchanged; `::text` keeps the payload's `environment` a JSON string (`@AC-8 @feature-296`). | `scripts/manage-users.py:523-531,591`; orchestrator measurement (buggy → IndeterminateDatatype $4; cast → (1, 1), payload `{namespace, key, environment, user_id}`) | settled |
| D-2 | 1 | `scripts/local_pg.py` holds the session `@pytest.fixture` `local_pg` itself plus public `pg_bin_dir()` (today's `_pg_bin_dir`); body moved unchanged, only reflowed to scripts' ruff profile; skip-locally / fail-under-`CI=true` contract kept. | `services/xstockstrat-analysis/tests/conftest.py:416-503` | settled |
| D-3 | 1 | Registration: scripts conftest `local_pg = load_script("local_pg.py").local_pg`; analysis conftest loads `parents[3]/scripts/local_pg.py` with `importlib.util.spec_from_file_location` and assigns `local_pg = _mod.local_pg`; the six orphaned analysis imports (`glob`, `os`, `pwd`, `shutil`, `subprocess`, `tempfile`) are removed; `snapshot_watcher` untouched. | `scripts/tests/conftest.py:9,12-18`; analysis `conftest.py:6-23,63-93` | settled |
| D-4 | 1 | Each test gets its own database, `CREATE DATABASE <cfg_uuid> TEMPLATE template0 ENCODING 'UTF8'` (matches UTF8 production; shared cluster stays SQL_ASCII); `psql` runs with `PGCLIENTENCODING=UTF8`. | orchestrator measurement: cluster `SQL_ASCII` → psycopg returns `bytes`; UTF8 db → `('UTF8',) ('x',)` | settled |
| D-5 | 1 | Schema = every `services/xstockstrat-config/migrations/*.up.sql` in filename order, one `psql -X -q -v ON_ERROR_STOP=1 --single-transaction -f` per file from `pg_bin_dir()`; a failing file is a fixture ERROR. | orchestrator measurement: 000–061 apply cleanly on bare PG16 initdb; owner decision 3b (`context.md`) | settled |
| D-6 | 1 | The test executes `mu.SET_AUTH_MODE_SQL` (via `load_script("manage-users.py")`) through psycopg default server-side binding and commits, mirroring `set_auth_mode`; a second autocommit connection `LISTEN config_changed` before execution and reads `notifies(timeout=…)`; AC-2 deletes the staging row first. | `scripts/manage-users.py:516-520,590-593`; psycopg 3.3.8 locked (`scripts/uv.lock:159-160`) | settled |
| D-7 | 1 | RED proof: step 2 lands the test as `xfail(strict=True, raises=psycopg.errors.IndeterminateDatatype)`; step 3 lands the cast and removes the marker; a fixture ERROR / other exception / pass fails the run. | P-06, C-15 | settled |
| D-8 | 1 | CI/docs: insert `install postgresql (scripts real_pg tests)` (copy of `ci.yml:512-514`, no `if`) before the `scripts-python` pytest step without editing existing step lines; add `'scripts/local_pg.py'` to the `xstockstrat-analysis` paths-filter; register `real_pg` marker in `scripts/pyproject.toml`; repoint analysis `pyproject.toml:34`, `ci.yml:510-511`, analysis `CLAUDE.md:339-340` to `scripts/local_pg.py`. | `ci.yml:58,510-514,912-945`; insights.md:4064; fails.md:3302 | settled |
| D-9 | 1 | Owner (gate, round 1): add a carve-out line to `docs/patterns/script-tooling.md` naming `local_pg.py` a shared pytest fixture module (not a tool), fix the `scripts/pyproject.toml:9` comment, AND add a dedicated `scripts/tests/test_local_pg.py` so rule 2 holds literally. | owner answer, context.md 2026-11-29 | settled |
| D-10 | 1 | Owner (gate, round 1): add `'services/xstockstrat-config/migrations/*.up.sql'` to the `scripts` paths-filter. | owner answer; insights.md:4066 | settled |
| D-11 | 2 | O-5: after the statement commits, the same connection commits `NOTIFY config_changed, '<sentinel>'`; the listener iterates `notifies(timeout=5.0)` until the sentinel and asserts the sentinel arrived, exactly one notification preceded it, and its `json.loads` equals the full `{namespace, key, environment, user_id}` dict. | orchestrator measurement (r2 item 4: one payload before sentinel, 0.0 s wait); all config `pg_notify` sit in one-shot `DO` blocks (041/044/045) or plain SELECTs (046/047/055/057), no trigger | settled |
| D-12 | 2 | O-6: AC-1 is parametrized over `(env, other)` = `(staging, production)`, `(production, staging)`; before the run it asserts both global rows read `local` (Given), after it `{env: both, other: local}` and `(1, 1)`; AC-2 stays staging-only. `acceptance.feature` `@AC-1` becomes a `Scenario Outline` with those Examples (ID unchanged, C-15). | FR-1 `product-spec.md`; recon EXTEND; orchestrator measurement (r2 item 4: production case) | settled |
| D-13 | 2 | O-7: no template DB — one function-scoped fixture replays all config up-files into a fresh `TEMPLATE template0 ENCODING 'UTF8'` database per test (D-4 verbatim). Measured 0.7 s per replay; revisit past ~10 tests. | orchestrator measurement (r2 items 2-3) | settled |
| D-14 | 2 | No per-test or per-module `DROP DATABASE`: the `local_pg` cluster is discarded at session end, and a teardown DROP on a lingering connection would mask the real failure. | analysis `conftest.py:497-503` | settled |
| D-15 | 2 | O-8: design.md records the deviation from insights.md:4081 — owner decision 3b; the statement touches `config.config_values` as shaped by 001, 002, 010, 014, 017 and 045 and seeded by 060, so no single anchored `CREATE TABLE` extract reproduces it; the replay measured clean on bare PG16 initdb and costs ~0.7 s per test. | migrations 001/002/010/014/017/045/060 | settled |
| D-16 | 2 | `test_local_pg.py` (D-9), no real Postgres, module via `load_script("local_pg.py")`: (1) `XSTOCKSTRAT_PG_BIN` beats a `pg_ctl` on PATH; (2) `pg_ctl` on PATH; (3) PATH = empty dir, `mod.glob.glob` patched to dirs `9`, `16`, `17` with `initdb` in 9 and 16 only → expects `…/16/bin` (a string max would pick 9), plus all-empty → `None`; (4) subprocess pytest over a tmp conftest/test using the fixture, env built from an allowlist (`PATH`, `HOME`, `XSTOCKSTRAT_PG_BIN=<missing dir>`, `PYTEST_DISABLE_PLUGIN_AUTOLOAD=1`, `CI=true` only in the fail case), `-p no:cacheprovider -rs`: CI → `returncode == 1`, `1 error`, `Failed: local_pg: `; else → `returncode == 0`, `1 skipped`, `local_pg: ` in the skip reason. | analysis `conftest.py:424-436,444-447,455-460,491-494`; fails.md:3302; insights.md:4076 | superseded by D-25 (assertion mechanism of case 4 only) |
| D-17 | 2 | D-9 text: carve-out under `## Harness` after `docs/patterns/script-tooling.md:36` (rules keep their numbers) stating `local_pg.py` is a shared pytest fixture module, not a tool, loaded by both conftests by path, rule 1 does not apply and rule 2 holds via `test_local_pg.py`; `scripts/pyproject.toml:9` comment → "…for the test_manage_users*.py tests"; marker `real_pg: needs the throwaway PostgreSQL from the local_pg fixture (scripts/local_pg.py)`; D-10 line inserted after `ci.yml:70`. | `docs/patterns/script-tooling.md:12-16,36`; `scripts/pyproject.toml:9,22-23`; `ci.yml:68-70` | settled |
| D-18 | 2 | Step plan: (1) fixture move — write `test_local_pg.py` first and record its RED (collection error for the missing module, before the conftest line exists), then `local_pg.py` + both conftest registrations + pointers/docs/filter; analysis `-m real_pg` pass/skip counts recorded before and after must match; (2) `test_manage_users_real_pg.py` landing as strict xfail (`3 xfailed`) + CI install step + D-10 filter; (3) cast + remove markers (`3 passed`), full scripts suite + ruff green. | D-7; P-06 | settled |
| D-19 | 3 | The round-3 consolidated plan (three steps with exact files, code shape, text and expected outputs) is the implementation baseline for `/sdd-spec`; gap-fills A1 (tmp `pytest.ini` in case 4) and A2 (patch the `lp.glob` binding, not stdlib) adopted. | round-3 proposal; adversary verdict SOUND | settled |
| D-20 | 3 | Case 3's fake glob returns `str` paths (`[str(tmp_path / v / "bin") for v in ("9", "16", "17")]`), matching real `glob.glob`. | analysis `conftest.py:433-435` | settled |
| D-21 | 3 | `test_manage_users_real_pg.py` imports: `json`, `os`, `subprocess`, `uuid`, `psycopg`, `from psycopg import sql`, `from psycopg.conninfo import make_conninfo`, `pytest`, `from conftest import SCRIPTS_DIR, load_script` (`import psycopg` precedes the xfail decorators). | `scripts/tests/conftest.py` | settled |
| D-22 | 3 | Every psycopg connection in the test (listener, writer, `_modes`) is opened as `with psycopg.connect(...) as conn:` so the xfail path leaves no unclosed connection. | psycopg 3.3.8 | settled |
| D-23 | 3 | `test_local_pg.py` imports only what it uses (`os.environ` and `sys.executable` are the case-4 env/interpreter sources); ruff F401 clean. | scripts ruff defaults | settled |
| D-24 | 3 | `docs/patterns/ci-overview.md` `scripts-python` row gains "installs postgresql for the `real_pg` tests" in step 2 (root CLAUDE.md Teardown: update a doc that describes changed behaviour). | `docs/patterns/ci-overview.md:22` | settled |
| D-25 | post-approval | Owner-approved (impl-spec gate, 2026-11-29): D-16 case 4 asserts via `pytest.ExitCode` (`TESTS_FAILED` under `CI=true`, `OK` otherwise), the `--junitxml` report's `errors=1` / `skipped=1` counts, and the fixture's own `local_pg: ` message prefix — not pytest's printed summary strings; cases 1–3 and what case 4 proves (fail under CI, skip otherwise) are unchanged. | sdd-spec re-spec 2 measurement on pytest 9.2.0 (exit 1 / errors=1; exit 0 / skipped=1); context.md | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | `initdb -E UTF8` (or locale change) in the shared fixture to fix the bytes issue | Changes the cluster the analysis suite runs on; owner said move the block as-is; D-4 fixes it per test DB | locked |
| R-2 | 1 | `from local_pg import local_pg  # noqa: F401` after `sys.path.insert` in scripts conftest | Lint red (measured: ruff I001 under scripts config; its auto-fix would move the import above `sys.path.insert` and break it); `load_script` reuses the existing idiom | locked |
| R-3 | 1 | Drive the Typer command through `CliRunner` with `DATABASE_URL` | Cannot assert the `(1, 1)` / `(0, 1)` tuple the acceptance outcome binds to; `_connect`/Typer wiring stays covered by the mocked tests | locked |
| R-4 | 1 | Append the install step plus a second `pytest -m real_pg` step after the existing pytest | Needs `-m "not real_pg"` on the existing step, editing a line feature 324 anchors | locked |
| R-5 | 1 | Plain contextmanager in `scripts/local_pg.py` wrapped by a fixture in each conftest | Duplicates the session-fixture shell and skip/fail contract in two places (C-18 DRY) | locked |
| R-6 | 2 | Module-scoped migrated template DB cloned per test | Saves ~1.4 s at 3 tests (measured) for a second fixture lifecycle, a no-client-connections rule and a D-4 variant (C-18 YAGNI) | locked |
| R-7 | 2 | Drop the subprocess case and keep only the three `pg_bin_dir` cases | Leaves the fail-under-CI contract unpinned, so a future skip-in-CI edit turns every `real_pg` test into a silent SKIP (fails.md:3302) | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | SQL_ASCII cluster: str asserts fail on bytes, so AC-1 fails for the wrong reason and step 2's xfail check can't be met (P-06/C-15) | yes | closed @ round 1 (D-4) |
| O-2 | 1 | `from local_pg import …` after `sys.path.insert` turns `ruff check` red (F-05 precondition, fails.md:3433) | yes | closed @ round 1 (D-3, R-2) |
| O-3 | 1 | `scripts/local_pg.py` conflicts with `docs/patterns/script-tooling.md:12-16` rules 1 (stdlib-only standalone tool) and 2 (own `tests/test_<name>.py`); needs a carve-out line in that doc and the `scripts/pyproject.toml:9` comment updated (P-03) | no | closed @ round 1 (owner gate: D-9) |
| O-4 | 1 | `scripts` paths-filter (`ci.yml:68-87`) does not cover `services/xstockstrat-config/migrations/*.up.sql`, which the test reads; insights.md:4066 says the same PR extends it | no | closed @ round 1 (owner gate: D-10) |
| O-5 | 1 | "Exactly one notification" is not proven by `notifies(stop_after=1)`; drain without `stop_after` and assert `len == 1`, or drop the claim | no | closed @ round 2 (D-11) |
| O-6 | 1 | The EXTEND rule names `staging|production` but AC-1 tests only staging; parametrize over both environments (C-16) | no | closed @ round 2 (D-12) |
| O-7 | 1 | Function-scoped DB re-applies ~62 migrations per test; migrate once into a template DB and `CREATE DATABASE … TEMPLATE` per test (C-18 performance) | no | closed @ round 2 (D-13, R-6) |
| O-8 | 1 | Owner decision 3b (replay all config migrations) deviates from insights.md:4081 (derive schema from the owning migration); record it in design.md so it is not re-raised | no | closed @ round 2 (D-15) |
| O-9 | 2 | D-9 case 3 with 14/16/17 passes under a lexical max, so it does not prove `_pg_version_key` (P-06/C-08) | yes | closed @ round 2 (D-16: 9/16/17) |
| O-10 | 2 | D-9 case 4 asserted only non-zero exit + substring; usage/import errors would pass (insights.md:4076) | no | closed @ round 2 (D-16: exact codes, allowlisted env, autoload off) |
| O-11 | 2 | Teardown `DROP DATABASE` can mask the real failure on a lingering connection | no | closed @ round 2 (D-14) |
| O-12 | 2 | Step 1 RED must be recorded before the conftest registration line exists, else every scripts test errors; `acceptance.feature` @AC-1 must match the parametrized test; AC-1 Given must be asserted | no | closed @ round 2 (D-18, D-12) |
| O-13 | 3 | Case 3 with `Path` dirs fails for the wrong reason (`PosixPath` ≠ `str`) | no | closed @ round 3 (D-20) |
| O-14 | 3 | `test_manage_users_real_pg.py` import list unstated | no | closed @ round 3 (D-21) |
| O-15 | 3 | Connection lifetime unspecified; ResourceWarning on the xfail path | no | closed @ round 3 (D-22) |
| O-16 | 3 | Possible unused imports in `test_local_pg.py` (F401) | no | closed @ round 3 (D-23) |
| O-17 | 3 | `docs/patterns/ci-overview.md:22` would not mention the new Postgres install | no | closed @ round 3 (D-24) |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
