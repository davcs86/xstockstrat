# Defect: set-auth-mode untyped param in its notify payload

**Recorded**: 2026-11-29
**Severity**: SEV-3
**Impact type**: operator-cli-failure
**Environment**: dev (main-dev)
**Affected service(s)**: scripts (manage-users.py)
**Config-only fix possible**: no

Found during the homelab SSO P2 staging cutover (homelab staging database, 2026-11-29).

## Observed

`uv run scripts/manage-users.py set-auth-mode <local|both|oidc> --environment <production|staging> --reason "…"`
fails against a real PostgreSQL with
`psycopg.errors.IndeterminateDatatype: could not determine data type of parameter $4`.
Nothing is written: the statement fails before `conn.commit()`. `set-auth-mode local` is the
documented break-glass and rollback path (`docs/runbooks/authelia-sso-cutover.md` § 6), so the
rollback fails the same way.

## Expected

The command updates the target environment's `identity/auth.mode` row, leaves the other
environment's row unchanged, and issues the `config_changed` notify carrying the environment.

## Reproduction

1. Point `DATABASE_URL` at a database with the config migrations applied (including `060`).
2. Run `uv run scripts/manage-users.py set-auth-mode both --environment staging --reason test`.
3. The command exits with `IndeterminateDatatype` on parameter `$4`.

## Evidence

`scripts/manage-users.py:529`
> "'key', 'auth.mode', 'environment', %s, 'user_id', NULL)::text) AS sent) "

`scripts/manage-users.py:590`
> SET_AUTH_MODE_SQL, (value, reason, environment, environment)

## Root cause hypothesis

psycopg 3 binds parameters server-side without a type; `json_build_object` is `VARIADIC "any"`,
so Postgres cannot infer `$4`. `$1`–`$3` are typed by the `UPDATE` columns. Casting `%s::text`
fixed it on the homelab staging database (staging became `both`, production stayed `local`).
The unit tests mock psycopg, so they never reached the server.

## Confidence

high
