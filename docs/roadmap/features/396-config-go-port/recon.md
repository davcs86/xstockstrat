# Recon: config-go-port

**Created**: 2026-12-25
**From**: product-spec.md
**Tree**: claude/config-go-port-k7m2q9@797001c (`origin/main-dev` 0db7a79 merged)
**Affected services**: `xstockstrat-config` (rewritten), `xstockstrat-ui` (test-only), `xstockstrat-agent` (test-only)
**Reference port**: feature 393 `ledger-go-port`, branch `claude/friendly-newton-lgk1l3` (PR #1718, open at recon time); cited as `ledger-ref:`

`S/` = `services/xstockstrat-config`. `L/` = `ledger-ref:services/xstockstrat-ledger`.

---

## Objective

Reimplement `xstockstrat-config` in Go, in place, behaviorally identical to the Node service apart
from the closed list in product-spec FR-13, so that its resident memory and homelab limit drop while
every dependent service keeps booting and receiving configuration unchanged.

## Codebase Map

- **`xstockstrat-config`** (Node.js, ≈1.9k lines of source, 55 test files / 407 cases, 31 acceptance files / 128 scenarios, 61 migration pairs)
  - Entry point: `S/src/index.ts:15-78` — boot order: telemetry init → `resolveDbConnection` → `loadMasterKey()` (fail fast) → `pg.Pool` (`max = parseInt(DB_POOL_MAX ?? '2')`, `query_timeout`/`statement_timeout` 15000, TCP keepalive 10 s) → `SELECT 1` → `ConfigServiceImpl.initialize()` (listener + boot reload) → bind `0.0.0.0:${GRPC_PORT ?? 50060}` with mTLS → shutdown: flush telemetry, force stop after 5 s.
  - Servicer: `S/src/grpc/configServiceImpl.ts` — `watchConfig:617`, `getConfig:662`, `getSecret:689`, `setConfig:740`, `listKeys:976`; `SCALAR_BOUNDS_REGISTRY:115-199` (60 keys); `CROSS_KEY_ORDERING:209-215`; constants `:269-274` (backoff 1000→30000, tick 10000, heartbeat deadline 30000, chain stall 30000, backstop 300000); `contentVersion:279`; `serial:323`; `livenessTick:338`; `resendLastPayloads:363`; `backstop:377`; `writeTo:397`; `connectListener:409`; `dropListener:442`; `scheduleReconnect:456`; `resyncAll:468`; `onNotification:479`; `reloadAll:501`; `reloadNamespace:521`; `resolveOverlayValues:536`; `broadcastToSubscribers:575`; `endSubscriber:596`; `buildGlobalSnapshot:1025`; `buildConfigValue:1044`; `inferValueType:1064`; `extractValueData:1078`.
  - Authz: `S/src/grpc/authz.ts` — `hasAdminAccessScope:20`, `boundReadUserId:33`, `INTERNAL_CALLER_ALLOWLIST:86`, `canonical:100`, `hasInternalCallerAuthority:110`, `SECRET_CALLER_ALLOWLIST:143` (marketdata, ingest `mcp_credential.` prefix, notify, ui), `peerDnsSans:179`, `hasSecretCallerAuthority:193`, `secretDenialReason:226`.
  - Crypto: `S/src/crypto.ts:13-53` — `loadMasterKey` (`Buffer.from(hex,'hex')`, 32 bytes), `encryptSecret`, `decryptSecret` (`nonce(12) || ct || tag(16)`, no AAD).
  - Telemetry: `S/src/telemetry.ts` — meter `xstockstrat.config`: gauges `config.listener_up` (0/1), `config.last_reload_timestamp` (unit `s`), counters `config.listener_reconnects`, `config.watch.terminated{reason}` (`:359-383`); `rpc.server.duration` ms histogram, buckets `:86`; resource `service.name = SERVICE_NAME ?? 'config'` (`:40-45`).
  - Logger: `S/src/services/logger.ts:32-40` (winston; JSON with `level,message,service,timestamp` when `NODE_ENV=production`).
  - Last migration: `059` (61 pairs); the directory is read by `scripts/db-migrate.sh:150`, `scripts/scratch_db.py:17`, `scripts/migration-rerun.py:40`, `scripts/check-config-wiring.mjs:16`, analysis/UI/script tests — it must not move.
  - Config-read pattern: none — the service reads no config key (`S/src/index.ts:27-28`).
  - Tests (`S/src/__tests__/`): 18 files / 94 cases are migration-SQL text checks; 7 files / 75 cases read files outside the service (`scripts/config-heal/*`, `scripts/migration-assertions/*`, agent `app/{client,tools}.py`, `scripts/testdata/rpc-status-vectors.json`); 22 files / 194 cases service logic; 8 files / 44 cases telemetry/mtls/dbTls. Helpers: `migrationSql.ts` (quote-aware statement splitter, seed-row parser), `globalIntSeedCases.ts`, `mtlsTestPki.ts`, `fixtures/collectingReader.ts`.
- **`xstockstrat-ui`** (test-only): `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts:11-44` — `DB_SERVICES`, `DBTLS_COPIES` (byte-identical `dbTls.ts` hash), `ENTRY_FILES` all list config; `:100` reads each DB service's `src/`. The ledger port already filters the ledger out (`ledger-ref:` same file `:18`).
- **`xstockstrat-agent`** (test-only): `services/xstockstrat-agent/tests/test_list_opportunities_deadline.py:79-89` and `tests/test_tool_deadlines.py:298-307` regex-parse `S/src/grpc/configServiceImpl.ts` for two registry rows (`'agent.opportunities.read_timeout_seconds': { minValue: …, maxValue: … }`, `'agent.extract.call_budget_seconds'`).

## Node runtime facts (measured 2026-12-25 against the running Node service, base 797001c)

These were produced by running the old implementation; they bind the Go design.

1. **Unserializable `int` row breaks the whole response.** `parseInt` → NaN (`abc`, empty), ±Infinity or a value ≥ 2^63: `GetConfig` → INTERNAL `Error serializing response`; `WatchConfig` → the stream ends with a *delivered* INTERNAL `Error serializing response` (3 ms) and the server logs `Subscriber disconnected` (no `server_error` metric). Values in (2^53, 2^63) and down to −2^63 serialize (as the double's integer value).
2. **`int`/`float` parsing** is prefix parsing: `5.9`→5, `1e3`→1, `  42abc`→42, `0x10`→0, `+7`→7, `-5.9`→−5, `-0`→0; float ` 3.5x`→3.5, `.5`, `5.`, `1_000`→1, `0x10`→0, `abc`/empty → NaN on the wire, `Infinity`/`1e400` → ±Inf on the wire. `bool` is true only for `true`.
3. **Wire shape.** Snapshots carry `trading_mode = -1` (ts-proto encodes the absent deprecated enum as −1), `ConfigKeyMeta` likewise; `updated_at` absent on snapshots; `description`/`default_value` zero-length; `GetConfig` answers `update_type = SNAPSHOT`, `changed_keys = []`. `ListKeys.updated_at` is the row's time floored to the millisecond (also before 1970).
4. **Version vectors**: e.g. one global row `k` → `int 5` `63916fb3cd5d4c91`, `float 0.1` `ba33d3b262020f90`, `float 1e21` `37f5795942bb1f64`, NaN/Inf floats `c202668835e23c33` (JSON `null`), empty string `f71ef202ea2c7a77`, non-ASCII string not escaped. An unknown namespace hashes the empty input.
5. **Write coercions.** Stored text is `String(x)`: `5.0`→`5`, `1e21`→`1e+21`, `1e-7`→`1e-7`, NaN→`NaN`; `json_val` → `JSON.stringify` with JavaScript key order (integer-like keys first, ascending, then wire order); empty/absent value → type `string`, text ``; absent `reason` stored as the empty string; `value_type` never changes on update; `namespace=""`/`key=""` with `create_key` is accepted. Bounds use `Number()`: ` 45 `, `0x2D`, `0b101101`, `1e2`, `45.`, `+45`, NBSP/BOM-padded accepted; ``, `true`, `45abc`, `4_5`, `Infinity`, bool and JSON rejected with the raw text in the message. A request `int_val` beyond ±(2^53−1) → INTERNAL `Error deserializing request` (before the handler); malformed request bytes → the same; invalid UTF-8 is replaced with U+FFFD and accepted; two oneof members on the wire → string wins over int regardless of order.
6. **`x-access-scope`**: `4abc`, `4.9`, `+4`, `-4`, `12`, `4e0`, `4294967300` grant admin; ` 4` (leading space — the Node runtime drops such a header, cf. feature 393 FR-10(v)), `0x4`, `8`, `1e1`, `9999999999999999999999`, empty do not. I.e. `parseInt` then JavaScript `ToInt32 & 4`.
7. **Failed subscriber**: a snapshot read that throws (`user_id` containing NUL → SQLSTATE 22021) → the client receives nothing and sees only its own deadline (`call.destroy`); the subscriber id logged is `probet:staging:a\0b:undefined:<ms>` (`client_id` never read). The unary RPCs answer INTERNAL with the server's primary message.
8. `trading_state` message uses `JSON.stringify(raw)` (U+2028 not escaped, control characters as `\u0001`). NOT_FOUND text confirmed.
9. Timestamps from `pg` are floored to the millisecond; `SetConfigResponse.version` is 13 digits.
10. `GetSecret`: unset row → `found=false`; allow-list denial logs `reason` (`peer_san_mismatch`, …).

11. **Metadata as the handler sees it** (Go client → Node): a header field whose value starts or
    ends with a space is dropped before the handler (` 4`, `4 ` → no admin; ` u-1` → missing author);
    duplicate fields of one key arrive joined by `, ` after that drop (`0`+`4` → `0, 4` → no admin;
    `4`+`0` → admin; `` + `4` → `, 4` → no admin; `x-user-id` `` + `u-2` → author `, u-2`); inner
    spaces are kept (`a  b`). The wire `trading_mode` is −1 for a Go client too. `int_val` = ±2^53 is
    refused (`Error deserializing request`), 2^53−1 accepted.

Not yet measured: behavior when a row turns unserializable under an open subscriber (transcript step).

## Patterns to REUSE

- Service skeleton, boot/shutdown, health service, `healthcheck` subcommand, keepalive options → `L/cmd/server/main.go:34-36,42-54,58-168` (enforcement `MinTime 10s, PermitWithoutStream`; params `Time 30s, Timeout 10s`; `mtls.Probe`; `telemetry.StopServer`).
- mTLS → byte-identical `services/xstockstrat-portfolio/internal/mtls/mtls.go` (`ServerConfig`, `Probe`).
- Telemetry → byte-identical `internal/telemetry/{shutdown,logbridge,hostlabel}.go`; `otel.go` core from `L/internal/telemetry/otel.go` with `serviceName()` default (`:113-119`) and instruments (`:279-299`) replaced by the four `config.*` instruments.
- DB TLS → `L/internal/dbtls/{dbtls.go,dbtls_test.go,guard_test.go}` (`PoolConfig`, `ConnConfig`; the guard test forbids any other DB config constructor).
- Listener behind an interface with a hand-written fake, ordered fan-out with per-subscriber FIFO (`wake chan`, mutex, slice) → `L/internal/notifier/notifier.go:44-101`, `L/internal/repository/listenconn.go:28-48`.
- mTLS peer DNS SAN + `x-internal-caller` grant check in Go → `services/xstockstrat-marketdata/internal/service/authz.go:34,48` (`verifiedPeerDNSNames` from `credentials.TLSInfo.State.VerifiedChains[0][0].DNSNames`).
- AES-256-GCM blob layout in Go → `services/xstockstrat-trading/internal/repository/account_repo.go:212,234` (`gcm.Seal(nonce, nonce, pt, nil)`; same layout as `S/src/crypto.ts:30-53`).
- Golden transcripts (schema, `{{run}}` token, symbols, per-letter override binding, provenance header) → `L/internal/service/golden_compare_test.go:46-57,361-409`, `golden_dbtest_test.go`, `service_dbtest_test.go:37` (env URL, Fatal when `CI=true`).
- Go DB test job → `ledger-ref:.github/workflows/ci.yml:1045-1094` (`ledger-db-test`, `-tags dbtest -race -count=1 -p 1`); Go lint/test matrix + coverage command `ci.yml:333-338,377-378` (excludes `cmd|handler|repository|telemetry|service`, threshold 40).
- Go compose/homelab stanzas → `ledger-ref:docker-compose.yml:147-177`, `ledger-ref:deploy/homelab/compose.yml:68-86`, `render-assert.jq:52-53`.
- Go Dockerfile → `L/Dockerfile` (distroless static, `ENTRYPOINT ["/app/service"]`).
- Ported-case ledger and memory-measurement rule → feature 393 D-18, D-22.
- Ledger insights 2026-12-25 `ledger-go-port` (design, reuse, ordering, perf) — all four apply.

## Existing Business Rules (preserve / extend)

(From `scenario-recon`; C = `S/acceptance/`, P = `docs/sdd/business-rules/platform.feature`.)

- **CHANGE** `@AC-2 @175` (P) — names config's tsc build / Node `src/` tree.
- **CHANGE** `@AC-3 @175` (P) — "four Node leaf services" loses config.
- **CHANGE** `@AC-2 @323` (P) — inspects config's `package.json` / pnpm importer.
- **CHANGE** `@AC-5 @274` (C `otel-metrics-logs-export`) — "stdout logging exactly as before": slog JSON (FR-13(b)); the no-export-when-disabled half is preserved.
- **CHANGE** `@AC-5 @337`, `@AC-13 @337` (P) — config moves from the Node telemetry seam to the Go one.
- **EXTEND** `@AC-6`, `@AC-7`, `@AC-21 @279` (P) — Go healthcheck outlines gain config :50060.
- **EXTEND** `@AC-15 @337` (P) — Go label wrapper gains a config row.
- **PRESERVE (wording names Node mechanisms, behavior unchanged)** `@AC-1,2 @266` (P), `@AC-1 @329` (P), `@AC-3 @337` (P), `@AC-2,4 @258` (C: "no unhandled rejection" = no crash), `@AC-6,8 @258` (C: stream ends with a gRPC error status — INTERNAL satisfies it and is now delivered), `@AC-48 @294` (C).
- **PRESERVE** — C: `fix-config-stream-resilience` @258 AC-1,3,7,9,11; `fix-config-keys-drift` @295 AC-1..5,14,21,22,24..26,28..31,33,35,36; `fix-config-keys-contract` @296 AC-1,8,9,15..21; `config-keys-alias-removal` @306 AC-1..3; `config-secrets-and-scoping` @147 AC-1,1b,2..5,10..14,16; `fix-marketdata-secret-exposure` @254 AC-3,4,6; `authelia-sso` @345 AC-35; `notify-commsgun-channel` @338 AC-14; `fix-auth-trust-hardening` @319 AC-1; `fix-config-audit-author-spoof` @241 AC-1..3; `signal-map-instrumentation` @294 AC-25,26,54; `fix-edge-owner-scope` @263 AC-4,5,6,8; `config-ui-usability` @219 AC-6,7,13; bounds suites @161, @184, @182, @314, @244; every migration/seed suite (@293, @243, @305, @282, @281, @264, @330, @347, @368, @367/369); `fix-db-tls-fail-closed` @266 AC-3; `otel-metrics-logs-export` @274 AC-7; `fix-agent-bearer-secret-orphan` @328 AC-4. UI and agent suites (code unchanged; agent `fix-agent-mcp-tools` @303 quotes the NOT_FOUND hint text). P: @224 AC-35; @196 AC-3,9; @210; telemetry @171/@226/@274/@380/@294/@332/@337; homelab @279 AC-1,3,4,13,16,35,36,43; @295 AC-10,11,19,20; @296 AC-6; @304 AC-7; @306 AC-5; @318 AC-2; @345 AC-44,71; @372 AC-1,2.
- Do not reintroduce superseded behavior: alias spellings (296 AC-3..5), `FAILED_PRECONDITION` ambiguity (295 AC-34).

## Dependencies

- Proto/RPC: `packages/proto/config/v1/config.proto` unchanged (5 RPCs; `ConfigValue` oneof 1–5, `is_secret` 6; `ValidationRule` float32 bounds).
- Migration: none; `S/migrations/` stays (last `059`).
- Config keys: none read. `scripts/config-wiring.json:44` holds a `dynamic` entry anchored at `…/configServiceImpl.ts:contentVersion`; `scripts/check-config-wiring.mjs:463-464,267-268` scans every non-test `.go` under a service for `.Get(String|Int|Float|Bool)(` / `values[` — the Go config code must not be read as a reader.
- Inter-service edges: none outbound. Inbound: every service (WatchConfig; Go clients merge DELTAs, Node/Python replace; all redial after 30 s of silence, boot gate 90 s, keepalive 30 s/10 s with permit-without-stream; stream end OK or error both back off 1 s→30 s); GetSecret from marketdata/ingest/notify/ui; internal SetConfig from trading; UI BFF and agent pass INVALID_ARGUMENT/NOT_FOUND/PERMISSION_DENIED *message text* through to users.
- New env vars: `GOMEMLIMIT` (homelab compose only). Removed: `NODE_OPTIONS` (`deploy/homelab/compose.yml:58`).
- Language-coupled surfaces to update (C-10): `.github/workflows/ci.yml` (filter `:60`, node-lint `:535,548`, node-test `:775,788`, coverage guard `:819-830`, go-lint `:321-338`, ci-gate `:1532-1563`, config-wiring filters `:168-201`); `go.work:3-8`; `pnpm-lock.yaml:49`; `scripts/bootstrap.py:21-29,116-121` (+ `scripts/tests/test_bootstrap.py`); `docker-compose.yml:114-146` (healthcheck `nc` `:137`); `deploy/homelab/compose.yml:48-66` (`mem_limit: 160m`, `NODE_OPTIONS`, `nc`); `deploy/homelab/render-assert.jq:7-8,45-54`; `.do/app.yaml:567-608`, `.do/app.dev.yaml:565-606`; `packages/otel/produced-signals.tsv:21`; `scripts/config-wiring.json:44`; the UI guard test; the two agent tests; `.gitleaks.toml:17`; docs: root `CLAUDE.md:108,128,210,225`, `docs/patterns/{docker-build.md:11,ci-overview.md:91,database.md:199-201,dry-guard-rail.md:81-83,config-governance.md:110,133,194+,inter-service-mtls.md:59}`, `docs/setup/getting-started.md:166,260`, `docs/context-constitution.md:92`, `docs/runbooks/add-data-source.md:59,129`, `.claude/{agents/codebase-discovery.md:31,agents/qa-tester.md:44,skills/sdd-qa/SKILL.md:32,skills/sdd-execute/reference/tooling-setup.md:30}`. `.github/workflows/docker-build.yml:79-80` already builds by Dockerfile path.

## Risks / Not-found

- **Hub blast radius**: a config outage stalls every boot (90 s gate) and every watcher redials after 30 s of silence; rollback is reverting the PR (image + compose together).
- **Go clients merge DELTAs** (`services/xstockstrat-portfolio/internal/config/watchcore.go:169-175`): the Go server must keep sending the first message as SNAPSHOT and never rely on DELTA to remove keys (it does not today).
- **Version equality at cutover**: Python watchers fire `on_change` and notify re-resolves its secret only when `version` changes; byte-equal hashing avoids a platform-wide spurious change.
- **JavaScript semantics** (number formatting, `parseInt`/`parseFloat`/`Number`, `ToInt32`, `JSON.stringify`, UTF-16 ordering, property order) are the main silent-drift surface — vectors must come from Node.
- **pgx listener + heartbeat on one connection**: a beat must be sent on the listening connection (F-06: never a pool slot), which is blocked in `WaitForNotification`; interrupting the wait by context is believed safe (pgx closes only on non-timeout errors) but is **not verified** — needs a real-Postgres test.
- **Pool accounting**: Node takes the listener out of the pool (`pool.connect()`), so total connections = `DB_POOL_MAX` (2); `DB_POOL_MAX=1` deadlocks Node (listener holds the only slot).
- **Stale snapshot of an emptied namespace** after `reloadAll` (known finding `S/docs/context-constitution-findings.md:22`) — preserve.
- **Migration-SQL checks** (25 files, ≈169 cases incl. those reading `scripts/`) need a runner once the Node harness leaves; feature 330 will add a migration to the same directory.
- **Agent tests** need a parseable bounds source; `setConfigScalarBounds.test.ts:418-436` reads agent Python constants.
- Not found: any alert/dashboard query matching a config log line or winston field (generic `detected_level` filters only); server-side keepalive enforcement in the Node service; a shared Go AES-GCM package.
- fails.md 074-fix-config-write-authz: tests that silently never execute → RED-before-GREEN evidence per ported case.
- Overlaps (merge-only): `ci.yml` (297, 298), `produced-signals.tsv` (333), config migrations dir (330); the three parallel Go ports (identity, notify, ingest) touch the same shared files; this PR merges last.

## Recommended Scope

1. Skeleton + copied packages (`mtls`, `telemetry`, `dbtls`) + `go.work`/CI-neutral registration.
2. `jsvalue` (JavaScript number/string/JSON semantics) with Node-generated vectors.
3. `snapshot` (row → value, version hash, overlay, payload, serializability), `bounds`, `authz`, `secret`.
4. `repository` (queries, pool-held listener connection) + dbtests.
5. `feed` (ordered queue, subscribers, liveness, reconnect, backstop) with fakes.
6. `service` (5 RPCs) + `cmd/server`.
7. Golden transcripts recorded from Node; replay on Go.
8. Migration-SQL checks' new runner; ported-case ledger; memory measurement.
9. Atomic cutover; docs, constitution entries, defect reports; rollout verification.
