# Defect: First-time setup script fails on the pinned Node version and on removed services

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: other
**Environment**: local
**Affected service(s)**: none of the twelve; `scripts/bootstrap.py`
**Config-only fix possible**: no

## Observed

`scripts/bootstrap.py`, the documented first-time setup step, cannot finish on a machine that has the
tools the repository asks for:

1. With Node 24 installed it prints "expected 22.x" and returns 1 before installing anything.
2. With Node 22 and pnpm installed it reaches the dependency loop and exits 1 at
   `xstockstrat-trader`, because three of the six directories in `NODE_SERVICES` do not exist.

It gets past both points only when neither Node nor pnpm is installed.

## Expected

The script accepts the Node version in the root `CLAUDE.md` table (24) and installs dependencies for
the Node services that exist, `xstockstrat-ui` included.

## Reproduction

1. Install Node 24 and run `python3 scripts/bootstrap.py`: it returns 1 at the version check.
2. Call the script's own `run()` helper with the directory `services/xstockstrat-trader`: it prints
   `cd: …/services/xstockstrat-trader: No such file or directory` and exits 1 (run on 2026-12-25).

## Evidence

`scripts/bootstrap.py` (`NODE_SERVICES`)
> "xstockstrat-trader",
> "xstockstrat-insights",
> "xstockstrat-config-ui",

`scripts/bootstrap.py` (`main`)
> if re.fullmatch(r"\s*[+-]?[0-9]+\s*", major) and int(major) != 22:

The three directories were merged into `xstockstrat-ui` by feature 045. `scripts/tests/test_bootstrap.py`
pins the list as it is, so its tests pass and do not reveal the failure.
