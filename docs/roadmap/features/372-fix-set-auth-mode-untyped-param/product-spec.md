# Product Spec: fix-set-auth-mode-untyped-param

**Type**: bug
**GitHub Issue**: none (Issues disabled) — defect report `docs/reports/2026-11-29-set-auth-mode-untyped-param-defect.md`
**Severity**: SEV-3
**Created**: 2026-11-29

---

## Problem Statement

The platform operator running `uv run scripts/manage-users.py set-auth-mode <local|both|oidc> --environment <production|staging> --reason "…"`
against a real PostgreSQL gets `psycopg.errors.IndeterminateDatatype: could not determine data type of parameter $4`,
and nothing is written. The documented break-glass and rollback (`set-auth-mode local`,
`docs/runbooks/authelia-sso-cutover.md` § 6) runs the same statement and fails the same way, so the
operator has no supported way to change or restore a deployment's `identity/auth.mode`.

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

## Functional Requirements

- **FR-1**: `set-auth-mode <value> --environment <env>` executed against a real PostgreSQL updates the
  global (`user_id IS NULL`) `identity/auth.mode` row of `<env>` to `<value>` and leaves the other
  environment's row unchanged.
- **FR-2**: the same statement issues one `config_changed` notification whose JSON payload carries
  `namespace` `identity`, `key` `auth.mode` and `environment` `<env>`.
- **FR-3**: when `<env>` has no seeded `identity/auth.mode` row, the statement updates nothing,
  returns `(0, 1)`, and still issues the notification.

## Affected Services

No `xstockstrat-*` service behaviour changes; touches `scripts/manage-users.py` and test/CI
scaffolding (incl. `xstockstrat-analysis` test conftest, no behaviour change; see `context.md`).

## Consumer Surface(s)

None — internal/platform-only: the operator CLI script `scripts/manage-users.py`; no UI segment or
Agent tool is involved (C-14).

## Fix Scope

- [x] No proto changes anticipated
- [x] No database migrations anticipated
- [x] No config key changes anticipated
- The command's interface is unchanged, so `docs/runbooks/authelia-sso-cutover.md` needs no change.

## Acceptance Criteria

See `acceptance.feature` — the regression scenario(s) that must fail on the buggy behavior and pass
after the fix (Constitution **C-15**). Plus: existing tests pass.

## Out of Scope

- The command's exit-1 handling when no row was updated for a non-`local` value.
- Any change to the notify payload's shape or to the `config_changed` channel.
- Other SQL statements in `scripts/manage-users.py`.
- `docs/runbooks/authelia-sso-cutover.md` (interface unchanged).
