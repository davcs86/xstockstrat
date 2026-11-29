# Debate Register: fix-set-auth-mode-untyped-param

**State**: in-debate
**Mode**: full
**Rounds run**: 1 (round numbers continue across runs; the mode's 2–5 / 1 bounds count this run only)

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-11-29 | /sdd-design | 10 | 5 | 4 | 8 | 0 | yes |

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

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | `initdb -E UTF8` (or locale change) in the shared fixture to fix the bytes issue | Changes the cluster the analysis suite runs on; owner said move the block as-is; D-4 fixes it per test DB | locked |
| R-2 | 1 | `from local_pg import local_pg  # noqa: F401` after `sys.path.insert` in scripts conftest | Lint red (measured: ruff I001 under scripts config; its auto-fix would move the import above `sys.path.insert` and break it); `load_script` reuses the existing idiom | locked |
| R-3 | 1 | Drive the Typer command through `CliRunner` with `DATABASE_URL` | Cannot assert the `(1, 1)` / `(0, 1)` tuple the acceptance outcome binds to; `_connect`/Typer wiring stays covered by the mocked tests | locked |
| R-4 | 1 | Append the install step plus a second `pytest -m real_pg` step after the existing pytest | Needs `-m "not real_pg"` on the existing step, editing a line feature 324 anchors | locked |
| R-5 | 1 | Plain contextmanager in `scripts/local_pg.py` wrapped by a fixture in each conftest | Duplicates the session-fixture shell and skip/fail contract in two places (C-18 DRY) | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | SQL_ASCII cluster: str asserts fail on bytes, so AC-1 fails for the wrong reason and step 2's xfail check can't be met (P-06/C-15) | yes | closed @ round 1 (D-4) |
| O-2 | 1 | `from local_pg import …` after `sys.path.insert` turns `ruff check` red (F-05 precondition, fails.md:3433) | yes | closed @ round 1 (D-3, R-2) |
| O-3 | 1 | `scripts/local_pg.py` conflicts with `docs/patterns/script-tooling.md:12-16` rules 1 (stdlib-only standalone tool) and 2 (own `tests/test_<name>.py`); needs a carve-out line in that doc and the `scripts/pyproject.toml:9` comment updated (P-03) | no | closed @ round 1 (owner gate: D-9) |
| O-4 | 1 | `scripts` paths-filter (`ci.yml:68-87`) does not cover `services/xstockstrat-config/migrations/*.up.sql`, which the test reads; insights.md:4066 says the same PR extends it | no | closed @ round 1 (owner gate: D-10) |
| O-5 | 1 | "Exactly one notification" is not proven by `notifies(stop_after=1)`; drain without `stop_after` and assert `len == 1`, or drop the claim | no | open |
| O-6 | 1 | The EXTEND rule names `staging|production` but AC-1 tests only staging; parametrize over both environments (C-16) | no | open |
| O-7 | 1 | Function-scoped DB re-applies ~62 migrations per test; migrate once into a template DB and `CREATE DATABASE … TEMPLATE` per test (C-18 performance) | no | open |
| O-8 | 1 | Owner decision 3b (replay all config migrations) deviates from insights.md:4081 (derive schema from the owning migration); record it in design.md so it is not re-raised | no | open |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
