# Debate Register: ingest-go-port

**State**: in-debate
**Mode**: full
**Rounds run**: 1

`I/` = `services/xstockstrat-ingest`, `S` = `I/app/handlers/servicer.py`, `PF/` =
`services/xstockstrat-portfolio`, `LG/` = the ledger port (feature 393, PR #1718).

## Rounds

| Round | Date | Run by | +D | +R | O closed | +O | Petitions | Progress |
|---|---|---|---|---|---|---|---|---|
| 1 | 2026-12-25 | /sdd-design | 21 | 14 | 14 | 19 | 0 | yes |

## Settled Decisions

<!-- Status: settled → superseded by D-m (only after a user-approved REOPEN) -->
| ID | Round | Decision | Evidence | Status |
|---|---|---|---|---|
| D-1 | 1 | Layout under `I/`: counted packages `internal/pycompat`, `backfill`, `signals`, `sources`, `poller`, `handoff`, `authz`, `config`, `mtls`, `middleware`; uncounted `repository` (pgx, proto-free), `service` (12 RPCs, admin audit), `telemetry`, `cmd/server`. Counted packages declare the store/client interfaces they need; `repository` implements them. | `.github/workflows/ci.yml:377-378` (coverage exclude regex); INGEST-1 | settled |
| D-2 | 1 | Chunks run on an ordered worker pool: the runner checks the cancel set for every chunk up front, feeds a channel in plan order, `min(limit, n)` workers drain it; the runner returns on the first chunk error while workers keep draining; one mutex spans the chunk's DB writes and state update. | `S:1105-1126`, `S:1168-1200` | settled |
| D-3 | 1 | A job runs on a goroutine whose context keeps the request's values but not its cancellation and is cancelled by the process lifecycle context; the limiter slot is held inside an inner function and the FAILED write runs after release. | `S:690-728` | settled |
| D-4 | 1 | Limiter = mutex + FIFO waiter list re-reading the limit per admission; `OnChange` → `Wake` (extra firings are harmless). Resume does not take the limiter, as today. | `I/app/config/live_limits.py:27-46`; `S:1039-1085` | settled |
| D-5 | 1 | A panic is converted to an `error` and fed to the same path Python's `except Exception` takes, at item, source, loop-cycle, chunk, job and resume level; mutex, slot and result send are released by `defer`. Each boundary has an injected-panic test. | `S:716-740`, `S:1082-1085`; `I/app/engine/mcp_client_loop.py:160-171,203-217` | settled |
| D-6 | 1 | Shutdown: once the lifecycle context is done the engine, the loops and the poller write nothing and emit nothing (no FAILED write, no event, no alert, no `mark_source_error`, no outcome metric); in-flight jobs stay RUNNING and are reconciled at the next boot, as Python leaves them (its cancelled tasks bypass `except Exception`, and the pool is closing). Peer connections and the pool close only after the engine has stopped. | `I/app/main.py:141-151`; `S:716` | settled |
| D-7 | 1 | Empty and nil arrays are bound as empty arrays through one helper at the repository boundary; dbtests cover empty `tags`, `symbols`, `failed_symbols` in both exec modes. | `S:573,1418`; `I/migrations/001_newsletter_signals.up.sql`, `003_backfill_jobs.up.sql` (NOT NULL) | settled |
| D-8 | 1 | Header handling: a local server interceptor ahead of the copied `propagation.go` collapses `x-user-id`, `x-access-scope`, `x-trace-id` and `x-internal-caller` to their **last** value (the value Python's `dict(metadata)` authorizes on); the copied interceptors then capture and forward it. Loops and resume send only a fresh `x-trace-id`. `GetSecret` sends only `x-internal-caller`. Two lettered differences follow: absent trio members are sent empty when at least one is present (as every Go sibling does; ledger and notify read an empty `x-user-id` as absent), and of duplicate values only the last is forwarded. | `S:431,481-503`; `PF/internal/middleware/propagation.go:27-47`; `services/xstockstrat-ledger/src/grpc/ledgerServiceImpl.ts:78`; `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:232` | settled |
| D-9 | 1 | Config `client_id` is `ingest-<pid>`; FR-10(g) is amended to "the suffix is the process id instead of the object id". | `I/acceptance/fix-config-watcher-client-id.feature:10-14` | settled |
| D-10 | 1 | Typed getters are methods on the config `Watcher`; one `intPositive` forwarder (registered in `scripts/config-wiring.json`) for the eight clamped keys, plain `GetInt` for the two zero-honoured keys; `ResolveSecret(ctx, key, userID, timeout)` maps DEADLINE_EXCEEDED to `GetSecret deadline exceeded after <t>s` with the Python float text. | `I/app/config/watcher.py:71-145` | settled |
| D-11 | 1 | Database: pooled route as `PF/internal/repository/pool.go`; named columns instead of `SELECT *`; JSON bound as text; conviction bound as the float's exact decimal expansion (what asyncpg's binary NUMERIC codec sends: 0.0045 stores 0.004); UUIDs and OFFSET bound so range errors surface from PostgreSQL; timestamps truncated to microseconds; advisory locks unchanged and inside one transaction; the dedup duplicate path rolls back before the lookup. Every statement has a pgxmock unit test and a dbtest run in both exec modes. | verified by probe 2026-12-25 (context.md); `S:1401-1469,608,1895` | settled |
| D-12 | 1 | `symbol_results` is decoded with an order-preserving walk of the top level (jsonb returns keys by length then bytes, and the first entry wins a precedence tie); JSON written by Go uses Python's float text (`1.0`) so stored JSONB text is the same. | `S:323-338`; probe 2026-12-25 | settled |
| D-13 | 1 | Errors: handlers return a local `rpcError{code, message}` with the Python literals; an outer interceptor maps only that type to its status and everything else — including a status returned by a peer stub — to UNKNOWN with the Go error text. Alert bodies use the Python `StatusCode.name` spelling from a table with a vector over all codes. | `S:392-396`; probe (UNKNOWN `Unexpected <class …>`) | settled |
| D-14 | 1 | The `self._db is None` → UNAVAILABLE `database not connected` branches are not ported (boot fails without a database); their tests take the disposition `not-applicable:unreachable`. | `I/app/main.py:36-40,55-63` | settled |
| D-15 | 1 | MCP client: official Go SDK v1.9.1, one session per fetch (connect → call tool → close), a RoundTripper that adds the bearer only to requests for the configured endpoint's origin, the SDK's default redirect policy (same origin, method kept — the Python SDK's rule), a fresh deadline per phase, `DisableStandaloneSSE: true`, the endpoint URL stripped from stored/logged transport errors, non-object `mcp_arguments` failing the source. Tool-output-schema validation is not ported (lettered). | `I/app/mcp_client.py:38-67`; go-sdk `mcp/streamable.go:2163-2166`; `mcp/client/session.py:1101-1154` (Python SDK) | settled |
| D-16 | 1 | `internal/pycompat` ports exactly, with vector files generated by running Python 3.13: `fromisoformat`, `strip`/`isspace`, truthiness, float text, `isoformat`, `repr` for the three messages that print one, status names, CSV/JSON row counts, `int()` for ASCII digits with sign, underscores and whitespace. `str.upper()` uses `golang.org/x/text/cases`, pinned by a vector over the code points assigned in both runtimes. Lettered instead of ported: Unicode digits in `page_token`, UTF-16/32 JSON auto-detection in `NormalizeRawData`, upper-casing of code points the two Unicode tables disagree on. | recon § Risks | settled |
| D-17 | 1 | Owner gate lives in counted `internal/authz`: a method → policy table that fails closed for an unlisted `IngestService` method, with a descriptor-walk test; the config-read classification and telemetry label allow-list guards are ported as Go tests. | `I/tests/test_owner_scoped_completeness.py:28-34` | settled |
| D-18 | 1 | Golden transcripts: one JSON per scenario (provenance, config values, seed SQL, peer scripts, steps `rpc`/`sql`/`boot`/`poll_cycle`/`handoff_cycle`/`wait_job`); the recorder runs the Python service with fake marketdata/ledger/notify/config/MCP peers and is session tooling. Compared: RPC result, every peer call with its headers, normalized dumps of touched tables including `jsonb::text`. `wait_job` waits for engine idle (in-flight job and chunk count zero), then asserts exact call counts — no quiet window. A lettered override is accepted only where the **recorded Python value** is exception text; literals and fixed prefixes are compared exactly. Order is strict at `max_concurrent_chunks=1`. | `LG/internal/service/golden_compare_test.go:361-409` | settled |
| D-19 | 1 | Telemetry: per-service `otel.go` keeps meter `xstockstrat.ingest`, the six instruments, the 23 second-boundaries and the outcome values; `LogTickOK` reused; an INFO-floor handler wraps the bridged handler so DEBUG is not exported (Python's root level is INFO); `deduplicated signal` stays DEBUG. | `I/app/telemetry.py:20-23,401-442`; `I/app/main.py:28` | settled |
| D-20 | 1 | Boot order: telemetry → config snapshot (90 s) → pool → reconcile → peer dials → serve (mTLS, keepalive policy, health, reflection, collapse + propagation + error interceptors) → resume → poller loop → hand-off loop. `_resume_job` logs, counts and returns the same error to its goroutine wrapper. | `I/app/main.py:42-139`; `LG/cmd/server/main.go:31-158` | settled |
| D-21 | 1 | FR-12 worst-case load (native binary, exec mode, OTel on, 5 min): boot-resume storm of 50 resumable jobs × 3 chunks; then 3 running + 20 queued jobs of 500 symbols × 2 years at 3 chunks in parallel with 10 % failing symbols (200-character reasons); 50 `IngestSignal`/s from 20 callers; 4 `QuerySignals` readers at page size 1000; `ListBackfillJobs` (100 rows) every 2 s; 5 MCP sources returning 1 MiB / 1000 items every 10 s. | product-spec FR-12 | settled |

## Rejected Alternatives (locked)

<!-- Status: locked → reopened @ round N (user, context.md <ISO>) -->
| ID | Round | Alternative | Why rejected | Status |
|---|---|---|---|---|
| R-1 | 1 | One goroutine per chunk contending on a semaphore | Go gives no start-order guarantee; Python starts chunks in plan order | locked |
| R-2 | 1 | Explicit outgoing metadata at every call site, no interceptor | call-site lists drift (`fails.md` header-threading entry); departs from the Go sibling pattern | locked |
| R-3 | 1 | A `DropEmptyTrio` client interceptor behind the copied one | appends then deletes; a letter costs no code and matches every Go sibling | locked |
| R-4 | 1 | Putting resumed jobs under the job limiter | changes behavior the port must preserve; measured in FR-12 and filed as a defect instead | locked |
| R-5 | 1 | Rejecting requests with duplicate trio headers | caller-visible change; collapsing to the authorized value is enough | locked |
| R-6 | 1 | Lettering every Python-runtime quirk instead of porting | timestamp, strip and truthiness differences would silently change stored rows | locked |
| R-7 | 1 | Porting the Python MCP SDK's output-schema validation | the schema comes from the same server as the result, the extractor validates each item, and a second JSON-Schema dialect could reject what Python accepts; adds a round trip | locked |
| R-8 | 1 | `go-ingest-<pid>` as config `client_id` | breaks `@AC-2 @feature-174` with no consumer benefit | locked |
| R-9 | 1 | A quiet window to detect job completion in golden replays | retries back off 2/4/8 s; any window is either unsound or slow | locked |
| R-10 | 1 | A log-only `recover` | leaves a job RUNNING, hangs the runner or deadlocks siblings | locked |
| R-11 | 1 | The ledger's `dbtls` for the pooled route | ingest never verified the DB certificate and has no `DATABASE_CA_CERT`; pooled Go siblings use `pgxpool.ParseConfig` | locked |
| R-12 | 1 | A shared Go module for mTLS/watcher/telemetry | out of scope; rejected in feature 347 | locked |
| R-13 | 1 | Keeping the `database not connected` branches | unreachable in a process that cannot boot without a database | locked |
| R-14 | 1 | Full Unicode-digit `int()` and an all-code-point upper vector | ties CI to two Unicode table versions for input ingest itself never produces | locked |

## Objections

<!-- Status: open → closed @ round N (<how>) | waived @ round N (user) | reopened @ round N (user) -->
| ID | Round | Objection | Blocking | Status |
|---|---|---|---|---|
| O-1 | 1 | `recover` has no defined outcome; Python's `except` is a state transition, also per source and per item (`@AC-5 @feature-166`) | yes | closed @ round 1 (D-5) |
| O-2 | 1 | Shutdown unspecified: closing peers under a `WithoutCancel` job would write false FAILED chunks/jobs and alerts on every deploy | yes | open — D-6 states the rule; the mechanism (how every write site observes "stopping") needs a second look |
| O-3 | 1 | Resume bypasses the limiter and FR-12 does not measure it | yes | closed @ round 1 (D-4, D-21, R-4) |
| O-4 | 1 | nil slices bind as NULL into NOT NULL arrays: every untagged `IngestSignal` would fail | yes | closed @ round 1 (D-7) |
| O-5 | 1 | Authorization (last header value) and propagation (first value) can use different identities | yes | open — D-8 chosen; the collapse interceptor's placement relative to otelgrpc/reflection/health and the peer-SAN gate needs review |
| O-6 | 1 | Redirect rule misread ("same-origin only" would turn a 302 POST into a bearer-carrying GET) | yes | closed @ round 1 (D-15: SDK default keeps method and origin; bearer only on the endpoint origin) |
| O-7 | 1 | Quiet window unsound | yes | open — D-18 requires engine idle; how the Python-side recorder observes idle is undecided |
| O-8 | 1 | Letters (b)/(o) bound to fields would bless a wrong literal | yes | closed @ round 1 (D-18) |
| O-9 | 1 | C-16: `@AC-30 @294` re-raise is avoidable; `@AC-2 @323` reverses an operator ruling and needs recorded sign-off + suite amendment | yes | closed @ round 1 (D-20 keeps `@AC-30`; `@AC-2 @323` CHANGE recorded at the gate) |
| O-10 | 1 | Owner gate in an uncounted package with no completeness guard | yes | closed @ round 1 (D-17) |
| O-11 | 1 | "Direct status type" lets a peer's status leak where Python answers UNKNOWN | no | closed @ round 1 (D-13) |
| O-12 | 1 | One deadline across connect, call and list fails servers that work today | no | closed @ round 1 (D-15) |
| O-13 | 1 | Go `*url.Error` embeds the endpoint URL (query included) into `last_error` and logs | no | closed @ round 1 (D-15) |
| O-14 | 1 | MCP value gaps: non-object `mcp_arguments`, NaN inside `structuredContent`, UTF-8 BOM | no | open — arguments closed by D-15; NaN-in-structuredContent and BOM handling to be decided from a probe |
| O-15 | 1 | Message presence: Python always sets `config_json` and sends `range` even when unset | no | closed @ round 1 (golden steps with both unset, D-18) |
| O-16 | 1 | Missing deliverable: list every consumer that parses exception text | no | open |
| O-17 | 1 | Output-schema port is over-engineering (C-18) | no | closed @ round 1 (R-7) |
| O-18 | 1 | `pycompat` scope too wide (C-18) | no | closed @ round 1 (D-16, R-14) |
| O-19 | 1 | `DropEmptyTrio` is indirect (C-18) | no | closed @ round 1 (R-3, D-8) |

## Reopen Petitions

<!-- Verdict: dropped (evidence not new — already on record at <ID>) | pending user | user reopened | user declined -->
| ID | Round | Target | New evidence | Verdict |
|---|---|---|---|---|
