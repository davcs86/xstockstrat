# Product Spec: fix-set-auth-mode-untyped-param

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-29

---

## Problem Statement

Observed: `uv run scripts/manage-users.py set-auth-mode <local|both|oidc> --environment <production|staging> --reason "…"`
raises `psycopg.errors.IndeterminateDatatype: could not determine data type of parameter $4` against a
real PostgreSQL and writes nothing. The documented break-glass/rollback (`set-auth-mode local`,
`docs/runbooks/authelia-sso-cutover.md` § 6) runs the same statement and fails too.

Expected: the target environment's `identity/auth.mode` row is updated, the other environment's row
is unchanged, and a `config_changed` notify carrying the environment is issued. Found during the
homelab SSO P2 staging cutover.

## Reproduction Steps

1. Point `DATABASE_URL` at a database with the config migrations applied (including `060`).
2. Run `uv run scripts/manage-users.py set-auth-mode both --environment staging --reason test`.
3. The command exits with `IndeterminateDatatype` on parameter `$4`.

## Root Cause Hypothesis

psycopg 3 binds parameters server-side without a type; `json_build_object` is `VARIADIC "any"`, so
`$4` (the `environment` value in the notify payload, `SET_AUTH_MODE_SQL`) has no inferable type.
`$1`–`$3` are typed by the `UPDATE`. Verified fix on the homelab staging database: `%s::text`.

## Affected Services

scripts (`scripts/manage-users.py`, `scripts/tests/`), CI `scripts-python` job.

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated
- The command's interface is unchanged, so `docs/runbooks/authelia-sso-cutover.md` needs no change.

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). The regression test runs `SET_AUTH_MODE_SQL` against a real
PostgreSQL (a `local_pg` fixture, owner decision 2b) whose schema comes from the real config migration
up-files applied with `psql` (owner decision 3b). Plus: existing tests pass.

## Out of Scope

- Refactoring unrelated to the bug
- Performance improvements unrelated to the fix
