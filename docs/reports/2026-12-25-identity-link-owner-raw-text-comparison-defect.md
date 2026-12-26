# Defect: LinkExternalIdentity tells the owner of a link that another account has it when the user id is upper case

**Recorded**: 2026-12-25
**Severity**: SEV-3
**Impact type**: wrong-error-text
**Environment**: dev (branch claude/identity-go-port; the Node.js service at 0db7a791 behaves the same)
**Affected service(s)**: xstockstrat-identity
**Config-only fix possible**: no

## Observed

On a link collision, identity compares the stored owner with the request's `user_id` as text. PostgreSQL
returns UUIDs in lower case, so a caller that sends its own id in upper case is answered
`account already linked` (linked to someone else) instead of `already linked to this issuer`.

No known caller does this: the UI sends the id from the session, which comes from the database.

## Expected

The ids are compared as UUIDs.

## Reproduction

1. Link `(issuer, subject)` to a user.
2. Call `LinkExternalIdentity` again with the same issuer and subject and the user id in upper case.

## Evidence

`services/xstockstrat-identity/internal/repository/links.go` `InsertLink`: `case owner == userID`.

## Root cause hypothesis

The query returns the owner for a string comparison in code instead of comparing in SQL.

## Confidence

High: read from the code. Preserved by the Go port (feature 394).
