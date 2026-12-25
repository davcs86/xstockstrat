# Debate Register: identity-go-port

**State**: in-debate
**Mode**: full
**Rounds run**: 1 (round numbers continue across runs; the mode's 2–5 bounds count this run only)

Abbreviations: `I/` = `services/xstockstrat-identity`, `impl` = `I/src/grpc/identityServiceImpl.ts`,
`L@` = the ledger port on `origin/claude/friendly-newton-lgk1l3`, `P/` = `services/xstockstrat-portfolio`.

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-25 | /sdd-design | 24 | 6 | 14 | 14 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Module `github.com/xstockstrat/identity`; `cmd/server` + `internal/{mtls,dbtls,config,token,credential,caller,wire,audit,repository,service,telemetry,testdata}`. `service` implements `IdentityServiceServer` directly. Pure logic lives in the counted packages (`token`, `credential`, `caller`, `wire`, `config`, `audit`, `mtls`, `dbtls`). | `ci.yml:377`; recon § Patterns to REUSE | settled |
| D-2 | 1 | Byte-identical copies: `mtls.go`, `watchcore.go`, telemetry `shutdown/logbridge/hostlabel/client.go` from `P/`, the ledger's `dbtls` package; `otel.go` core with service name `identity`. Re-synced after PR #1718 merges. | recon § Patterns to REUSE | settled |
| D-3 | 1 | JWT is hand-rolled HS256 (`crypto/hmac`). Mint: one clock read; payload written in the order `user_id,email,roles,issued_at,expires_at[,aud],iat,exp` with a `JSON.stringify`-compatible string quoter; `roles` is always an array (never `null`); `aud` is a `*string` (nil = first-party). Secret read from the env per call. | `impl:348-368`; recon § Observed (JWT mint) | settled |
| D-4 | 1 | Verify reproduces jsonwebtoken's order: (1) three-segment regex; (2) header: lenient base64, JSON object; (3) if `typ == "JWT"` the payload must parse as JSON (else class `SyntaxError`); (4) empty signature, then `alg` exactly `HS256`, then the signature compared as base64url text in constant time; (5) a `null` payload → class `TypeError`; (6) `nbf` then `exp`, each a JSON number when present, `now >= exp` expired (exp skipped for Revoke). Header and payload use the same lenient base64 rule. `Verify` returns raw claims; no claim is read before the MAC passes. | recon § Observed (JWT verify); `impl:265,323` | settled |
| D-5 | 1 | Failure classes map to the metric label as Node: env secret empty → `secret_missing`; `TokenExpiredError` → `expired`; `JsonWebTokenError`/`NotBeforeError` → `invalid`; anything else (`SyntaxError`, `TypeError`) → `other`. The class name is the `errorName` log field on Revoke. Exact class per input is pinned by Node-generated vectors crossing {bad payload, null payload} × {good, bad, empty signature, alg none}. | `impl:35-40,326` | settled |
| D-6 | 1 | `ValidateClaims` (ValidateToken only): a missing or `null` claim takes Node's default; `user_id`/`email`/`aud` must be strings, `roles` an array of strings, `issued_at`/`expires_at` numbers; fractional and negative numbers keep Node's millisecond truncation; a number beyond ±8.64e15 ms → INTERNAL `Error serializing response` (as Node). A claim of another JSON type → 16 `invalid or expired token`, reason `invalid` — new FR-12 letter (p). | recon § Observed (ValidateToken reply); `services/xstockstrat-agent/app/oauth_server.py:49-56` (no in-repo signer mints such claims) | settled |
| D-7 | 1 | RevokeToken reads only `user_id` from the verified raw claims: missing/`null`/`""`/`0`/`false` → `success: true` with no counter and no log; a string → the UPDATE; any other truthy value → INTERNAL `invalid user_id claim` (letter (p); Node answers INTERNAL with the server's uuid error). Verification failure → `success: true`, counter, WARN with `errorName`. | `impl:315-340` | settled |
| D-8 | 1 | `JWT_SECRET` missing, per RPC: Validate → 16, `secret_missing`, ERROR once per process; Revoke → 13 with the getter's message, no counter, no log (an empty token still answers success first); Login and Exchange → 13 before any insert or claim (`internal` counted); Refresh and RefreshOAuth → 13 after the rotation committed; IssueSession → 13 `session issue failed`, no refresh-token row. Boot does not require the secret. | `impl:176-183,243,302,319,596,630,1084` | settled |
| D-9 | 1 | Passwords: `Hash` truncates to 72 bytes, bcrypt cost 10, rewrites the `$2a$` prefix to `$2b$`. `Verify` returns false unless the hash is 60 characters and starts with `$2a$` or `$2b$`; truncates to 72 bytes; every library error is false. Seed-hash refusal: exact string compare and `APPLICATION_ENV == "production"`, after the inactive check and before bcrypt; its WARN is emitted by AuthenticateUser only. | recon § Observed (bcrypt); `impl:64-72,203-209,229-235,1107-1115` | settled |
| D-10 | 1 | Database: pgx default execution mode; every uuid, text, interval and jsonb argument is a Go `string` (TTL through `strconv`), `[]string` (never nil) for `text[]`, `bool` for flags; columns named; uuids selected as text. Pool default 2 by the ledger's `NewPool` rule. | recon § Observed (Database errors); `L@/internal/repository/pool.go` | settled |
| D-11 | 1 | Rotation and redemption: Begin → conditional claim → successor insert → Commit on one acquired connection, ROLLBACK best-effort on error. Mint placement kept: before the insert in login and exchange, after rotation in both refresh RPCs. Last-admin UPDATE verbatim with its follow-up existence query; refresh-token revocations after password reset and deactivation stay separate autocommit statements. `insertLink` maps 23505 by `ConstraintName` with one retry. | `impl:243,302,393-456,596,630,919,944-963,1008,1136-1162` | settled |
| D-12 | 1 | Status mapping is per handler, not shared: 23505→6 and 23514→3 only in CreateUser and the four metadata RPCs; every other handler answers 13. INTERNAL messages and the `error` log field use `PgError.Message` for server errors (never `err.Error()`); Resolve/IssueSession/Link/GetLinks/ListAdminUserIds answer their fixed strings. Logging per handler follows Node exactly (e.g. no log on DB errors in RevokeToken, GetOAuthClient, ListAdminUserIds; CreateUser logs only code 13; RefreshToken's internal path records no metric). | `impl:162-166,306,337,512,870,1065-1068,1090-1093,1127-1131,1174-1177`; `I/src/grpc/adminDirectory.ts:51` | settled |
| D-13 | 1 | Timestamps read from the database go through one helper reproducing node-pg: `ms = trunc(1000 * parseFloat("0.<fraction>"))`; auth-code expiry compares that with `now.UnixMilli()`; `RegisterOAuthClient.created_at` is the server clock truncated to the millisecond. | recon § Observed (Timestamps); `impl:485,581` | settled |
| D-14 | 1 | Metadata in: a nil optional = absent; `""` and `{}` are written; JSON text by a copy of the ledger's `StructJSON`. Metadata out: always a non-nil Struct; `phone`/`display_name`/`metadata_updated_at` unset only when NULL. A stored value that is not a JSON object reads as `{}` — new letter (q). | `impl:129-158`; `L@/internal/event/json.go` | settled |
| D-15 | 1 | One unary server interceptor detaches every handler from request cancellation (`context.WithoutCancel`): pool acquire, SQL and audit run to completion as a Node handler does; values (trace, peer, metadata) are kept. | product-spec § Open Questions (client cancellation) | settled |
| D-16 | 1 | Inbound headers: `caller.First` drops header lines with a leading or trailing space and joins the rest with `", "`. Admin bit: `parseInt` prefix semantics, then int32 wrap, `& 0x04`; a non-finite value denies. Order: admin RPCs gate → validation → database; SAN-gated RPCs SAN → fields → `auth.mode` → database. SANs are the verified leaf's `DNSNames`, exact match. | recon § Observed (Inbound metadata, SAN gates); `impl:835-845,1037-1057` | settled |
| D-17 | 1 | Audit: ledger client with mTLS pinned to `xstockstrat-ledger`, client keepalive 30 s/10 s/PermitWithoutStream, `ClientStatsHandler`; headers set explicitly per call (only the non-empty ones, values from `caller.First`); no deadline on the outgoing context; awaited before the reply for the five mutating admin RPCs, started in a goroutine after the handler's work for LinkExternalIdentity. Payload key sets per event are fixed in design.md (`updated_fields` carries `phone`, `displayName`, `metadata`; lists are `[]any`). Duration recorded on every attempt; a failure increments `identity.audit.failures` with the allow-listed `event_type` and logs ERROR. | `I/src/grpc/ledgerAudit.ts:34-74`; `impl:798-805,862-866,923-927,965-970,1014-1024,1122-1126` | settled |
| D-18 | 1 | Config reads sit in `internal/config/config.go` on receiver `w` (`AccessTTLSeconds`, `RefreshTTLSeconds`, `AuthMode`), each read per use; one `config-wiring.json` receiver entry. `AuthMode` maps unknown values to `local` and logs WARN `auth_mode_invalid` once per value; it runs after the snapshot and from `OnChange`. | `I/src/authMode.ts:15-36`; `P/internal/config/watchcore.go:143,380,393` | settled |
| D-19 | 1 | Server: boot order telemetry → dbtls → watcher + 90 s snapshot → auth-mode hook → pool + `SELECT 1` → audit client → mTLS → bind; keepalive enforcement and parameters as the ledger; health service; no reflection; the gzip codec is imported explicitly (Node accepts gzip requests — probe 2026-12-25); shutdown `StopServer` 2 s + 3 s with a bounded pool close. | `L@/cmd/server/main.go`; `I/src/index.ts:17-71` | settled |
| D-20 | 1 | Logging: same messages and field names through `slog.*Context` with the request context; no `service` field (FR-12(a)). Telemetry: the eight instruments with Node's label keys and values; audit event-type allow-list of seven, else `other`; `identity.audit.append.duration` in seconds. | `I/src/telemetry.ts:405-474`; `impl` (log call sites) | settled |
| D-21 | 1 | Unit vectors are generated by running the Node code and committed as test data in the service (`internal/testdata/vectors/` or inline tables): JWT mint, JWT verify (result, class, clock), bcrypt (Node and Python hashes; 71/72/73/80 bytes; NUL; malformed), access scope, header join, node-pg milliseconds, Struct JSON. The two shared files under `scripts/testdata/` keep being consumed (PLAT-23). | recon § Patterns to REUSE | settled |
| D-22 | 1 | Golden transcripts are recorded from the Node service and replayed on Go in `identity-db-test`, with an identity-specific comparator whose FR-12 letters are bound explicitly to the fields each may change. Per step: peer, request, metadata → status code/message or reply; the normalized log lines `(level, msg, fields)`; ledger AppendEvent requests and headers (fake ledger); a table snapshot where SQL effects matter. Per transcript: counter totals by name and labels. Profiles: `auth.mode` local, both, oidc; `JWT_SECRET` unset; `APPLICATION_ENV=production`; ledger down. | `L@/internal/service/golden_{compare,dbtest}_test.go` (mechanism) | settled |
| D-23 | 1 | Normalization rules: token header segment compared raw and payload key order compared; `iat == issued_at`, `exp == expires_at == iat + ttl`, reply claims equal token claims; stored `token_hash == sha256(returned token)`; every password write is followed by a login step; ids, tokens and codes are format-checked then bound to symbols; timestamps must be millisecond-precise; `ListAuthorizedApps` compared unordered. | `impl:652-663` | settled |
| D-24 | 1 | Memory: pass line as FR-11, applied to the **maximum VmHWM of three runs**. Scenario (native binary, OTel on, pool 2, 1,000 users with 8 KiB metadata): 60 s idle; 64 concurrent Validate/Refresh × 20,000; 16 concurrent logins × 500; 16 concurrent ListUsers × 500; 200 admin mutations with the ledger down; 64 concurrent admin mutations against a ledger that accepts and never answers. The whole scenario is repeated once in a container at the chosen limit: no OOM kill. | L@ context.md (Step 13: 79.66–81.39 MiB across runs) | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | A JWT library (`golang-jwt`) | Its base64 strictness, `nbf`/`exp` typing, check order and error classes would each need overriding to match jsonwebtoken; the observed rules are few enough to state and pin with vectors. | locked |
| R-2 | 1 | Reproducing the ts-proto coercions of non-minted claim types in ValidateToken | Adds JavaScript ToString/ToNumber semantics to an auth path for inputs no signer in the platform produces; refusing is the safer answer (letter (p)). | locked |
| R-3 | 1 | The generic `middleware/propagation.go` interceptor for the audit call | Forwards only the first raw value and sends empty headers; Node forwards the joined value and only non-empty headers (`ledgerAudit.ts:40-45`). | locked |
| R-4 | 1 | `QueryExecModeExec` / simple protocol | Same server error text as the default mode (probe); the default matches the ledger port. Known cost: a cached plan can fail once after a column-type migration. | locked |
| R-5 | 1 | Running handlers under the request context (cancel on client cancel) | Aborts mutations and audit a Node handler completes. | locked |
| R-6 | 1 | Not importing the gzip codec (compressed requests → UNIMPLEMENTED) | Node accepts gzip requests (probe 2026-12-25: a gzip-compressed ValidateToken is processed); one import keeps that. | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | Proposed verify order (alg → signature → payload) differs from jsonwebtoken (payload JSON parse precedes the signature checks when `typ` is `JWT`; `null` payload fails after them) — changes the `reason` label and `errorName` (C-16 `@AC-22..24 @294`) | yes | closed @ round 1 (D-4, D-5) |
| O-2 | 1 | Letter (p) applied inside Revoke would skip a revocation Node performs, and would count falsy `user_id` values as unverifiable | yes | closed @ round 1 (D-7) |
| O-3 | 1 | Behavior with `JWT_SECRET` missing was unspecified per RPC | yes | closed @ round 1 (D-8) |
| O-4 | 1 | Golden transcripts captured no logs or metrics; check order and logging live in the uncounted `service` package | yes | closed @ round 1 (D-22) |
| O-5 | 1 | A nil `[]string` is encoded as SQL NULL: `SetUserRoles` with no valid role would fail where Node stores `{}` | no | closed @ round 1 (D-10, D-3) |
| O-6 | 1 | Audit payload traps: camelCase `updated_fields`, `[]string` rejected by `structpb` | no | closed @ round 1 (D-17) |
| O-7 | 1 | "Shared" SQLSTATE mapping and `err.Error()` text over-generalized | no | closed @ round 1 (D-12) |
| O-8 | 1 | Letter (r) "no gzip" rests on a false premise and is a needless regression | no | closed @ round 1 (D-19, R-6; a narrower letter covers deflate and reply compression) |
| O-9 | 1 | Letter (p) contradicts the product spec's closed decision rule (P-03, P-04) | no | closed @ round 1 (spec amended at approval; sign-off recorded in context.md) |
| O-10 | 1 | No letter for runtime-worded statuses (unknown method, undecodable request) | no | closed @ round 1 (new letter (s)) |
| O-11 | 1 | The ledger comparator hardcodes ledger RPCs and letters; "reuse" would let an override excuse anything | no | closed @ round 1 (D-22) |
| O-12 | 1 | Normalization hid real differences (key order, hash equality, wrongly truncated bcrypt, unordered list) | no | closed @ round 1 (D-23) |
| O-13 | 1 | Three mode transcripts are not enough (secret unset, production, ledger down; gate-before-validation on all eight admin RPCs; malformed UUID in every position; `client_name ""`; `resource` omitted; metadata `{}` vs absent; unknown stored role) | no | closed @ round 1 (D-22; scenario list in design.md) |
| O-14 | 1 | Memory: one run is noise at the threshold; the risky case is a stalled ledger; seed 8 KiB metadata | no | closed @ round 1 (D-24) |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|

## FR-12 letters proposed by the debate (applied to product-spec.md at approval)

- (p) Correctly signed tokens whose claims have a JSON type identity never mints: ValidateToken refuses (16); RevokeToken with a truthy non-string `user_id` answers INTERNAL `invalid user_id claim`.
- (q) A stored `users.metadata` that is not a JSON object (hand-written SQL only) reads as `{}`.
- (r) Compression: deflate-compressed requests are refused (grpc-go has no deflate codec); replies to gzip-compressed requests are gzip-compressed.
- (s) Runtime-worded statuses (unknown method, undecodable request bytes): same codes, Go wording.
- (t) A `$2a$` hash checked against a password of 255 bytes or more: Go truncates at 72 bytes; Node's length wrapped as an 8-bit value.
- (g) widened: the audit client sends keepalive pings, so a vanished ledger peer fails the audit call after ~40 s instead of at the TCP timeout.
