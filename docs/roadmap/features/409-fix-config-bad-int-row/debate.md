# Debate Register: fix-config-bad-int-row

**State**: approved
**Mode**: quick
**Rounds run**: 1

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-27 | /sdd-design | 5 | 3 | 5 | 6 | 0 | yes |

## Settled Decisions

| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | The row is dropped before it enters the entries, so values, `changed_keys` and `version` agree and a user's bad row leaves the global one | `internal/value/namespace.go#assemble` | settled |
| D-2 | 1 | `ErrUnserializable` and the error results of `Message` and `Current` go: no namespace can fail any more | `internal/value/namespace.go` | settled |
| D-3 | 1 | A write fits when the reader's parse and the number the whole text spells are equal; that one rule refuses `abc`, `12abc`, `9.5` for int and `0x2D` for float | `internal/value/write.go#Fits` | settled |
| D-4 | 1 | Without a row at the exact scope, the global row's type decides | `internal/rules/decision.go#Resolve` | settled |
| D-5 | 1 | The recordings stay as recorded; the changed steps carry an override with letter `409`. After a refused step the replay stores the value itself, so the later steps still compare to Node.js | `internal/service/golden_compare_test.go` | settled |

## Rejected Alternatives (locked)

| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | Refuse only an `int` write that would be skipped on read | `12abc` stored as 12, `yes` stored as false and `0x2D` accepted by a bounds check as 45 but read as 0 are the same mistake: the operator's value is replaced without a word. The report asks for "a value that does not fit the stored type" | locked |
| R-2 | 1 | Serve a bad int as 0 | 0 is a real setting for many keys; an absent key makes the reader use its default | locked |
| R-3 | 1 | A CHECK constraint on the table | It would fail on existing bad rows and needs a migration; the read path must cope with old rows anyway | locked |

## Objections

| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | The golden steps and version vectors pin the defect | yes | closed @ round 1 (D-5) |
| O-2 | 1 | A user's bad row must not hide the global value | yes | closed @ round 1 (D-1, AC-2) |
| O-3 | 1 | A log line with the value could expose a secret | yes | closed @ round 1 (never logged; secret rows are redacted before the parse) |
| O-4 | 1 | A user's first write has no exact row to check against | no | closed @ round 1 (D-4) |
| O-5 | 1 | Logging must not happen while `Feed.mu` is held | no | closed @ round 1 (every caller builds outside the lock; stated at `Build`) |
| O-6 | 1 | A running Go client merges a DELTA, so it keeps the last good value of a key that turns bad until it reconnects | no | accepted (the safer of the two values) |

## Reopen Petitions

None.
