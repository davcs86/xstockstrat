# Product Spec: fix-config-bad-int-row

**Type**: bug
**Severity**: SEV-2
**Created**: 2026-12-27

---

## Problem Statement

`docs/reports/2026-12-25-config-unparseable-int-row-fails-namespace-defect.md`. One `int` row whose text has no int64 form makes
`GetConfig` and `WatchConfig` answer INTERNAL for its whole namespace, so the services that read the namespace do not boot.
`SetConfig`, a migration or a manual `UPDATE` can store such a row.

## Functional Requirements

- FR-1. An `int` row whose text has no int64 form is absent from the snapshot: from `values`, `changed_keys` and the `version` hash.
  The other keys of the namespace are served. Each build of a snapshot logs one ERROR per skipped row with the namespace, key,
  environment and, for a user's row, the user ID. The text is not logged.
- FR-2. A user's skipped row leaves the global value in force for that user.
- FR-3. `SetConfig` answers INVALID_ARGUMENT and stores nothing when the text of the value does not spell a value of the stored type:
  `int` a whole number in the int64 range, `float` a finite number, `bool` exactly `true` or `false`. `string` and `json` rows and
  secrets take any text. A user's first row for a key is held to the type of the global row.

## Affected Services

`xstockstrat-config`. Consumer surface: the config UI and the agent's `set_config` show the refusal text; neither needs a change.

## Fix Scope

- [x] No proto changes
- [x] No database migrations
- [x] No config key changes

## Out of Scope

- A stored `float` that is not a number is still served as NaN; it does not fail the namespace.
- The `value_type` that a user's first row gets still follows the request, not the global row (CONFIG-10).
