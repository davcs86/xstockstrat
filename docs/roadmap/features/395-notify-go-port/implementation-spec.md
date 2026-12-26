# Implementation Spec: notify-go-port

**Status**: `pending`
**Created**: 2026-12-25
**Feature**: `docs/roadmap/features/395-notify-go-port/feature.md`
**Total Steps**: 29
**Feature Branch**: `claude/notify-go-port-n7k2`

Line numbers were read on `Tree: claude/notify-go-port-n7k2@9433bfb` (`origin/main-dev@0db7a79` is an
ancestor). `BASE` = `0db7a79`: the commit whose Node sources are the reference implementation.
Files cited under `services/xstockstrat-ledger/internal` or `/cmd` arrive with `main-dev@a2fca28`, which
also moves `ci.yml` by a few lines: anchor edits there by job name.

---

## Execution Summary

The Go service is built beside the Node sources, one package per service/test pair, bottom-up. The Node
service stays deployed and CI-covered until Steps 26+27, which switch over in one commit. Parity
evidence (Step 23), the ported-case ledger (Step 24) and the memory limit (Step 25) come
before the Node sources go. Every decision is in `debate.md` (`D-n`); the steps cite it instead of
repeating it.

**Consumer surface (C-14): None — internal/platform-only.** The one `xstockstrat-ui` file touched is a
platform guard test. No proto, migration or config-key change.

### Scenario Coverage (C-15)

| Scenario | Covered by step |
|---|---|
| AC-1 | 4, 22 |
| AC-2 | 4, 22 |
| AC-3 | 14, 22 |
| AC-4 | 14, 22 |
| AC-5 | 14, 22 |
| AC-6 | 22 |
| AC-7 | 12, 22 |
| AC-8 | 10, 20 |
| AC-9 | 10, 20, 22 |
| AC-10 | 6 |
| AC-11 | 12, 22 |
| AC-12 | 4, 8, 18, 23 |
| AC-13 | 16, 23 |
| AC-14 | 6, 8, 16, 18, 23 |
| AC-15 | 16, 18 |
| AC-16 | 2, 22, 29 |
| AC-17 | 25, 27 |
| AC-18 | 23 |
| AC-19 | 24 |
| AC-20 | 8, 10, 12, 20, 22 |
| AC-21 | 18, 22, 29 |

## Common commands

Run from the repo root. `DBPKGS` is the package list of the `notify-db-test` job at that step.

```bash
# BUILD
(cd services/xstockstrat-notify && GOWORK=off go build ./... && GOWORK=off go vet ./... && GOWORK=off go vet -tags dbtest ./...)

# LINT
(cd services/xstockstrat-notify && GOWORK=off golangci-lint run --modules-download-mode=mod)

# COVERAGE — the go-lint job's command; total must be >= 40.0%
(cd services/xstockstrat-notify \
  && COVERPKGS=$(GOWORK=off go list ./... | grep -Ev '/(cmd|handler|repository|telemetry|service)(/|$)' | tr '\n' ',' | sed 's/,$//') \
  && GOWORK=off go test ./... -race -count=1 -coverprofile=coverage.out -covermode=atomic -coverpkg="${COVERPKGS}" \
  && GOWORK=off go tool cover -func=coverage.out | grep "^total:")

# DBTEST — needs a migrated TimescaleDB
test -n "$NOTIFY_DB_TEST_URL"
(cd services/xstockstrat-notify && CI=true GOWORK=off go test -tags dbtest -race -count=1 -p 1 $DBPKGS)

# NODE — must stay green until the cutover
(cd services/xstockstrat-notify && pnpm run lint && pnpm run test:coverage)

# GATES
python3 scripts/check-watcher-copies.py && node scripts/check-config-wiring.mjs --final && python3 scripts/check-otel-produced-signals.py
```

## Step Dependencies

- Each `test` step covers the `service` step before it. A `service` step passes BUILD and LINT alone:
  every symbol a later step calls is exported.
- Precondition of Step 1: `origin/main-dev@a2fca28` (PR #1718, the Go ledger) is merged into this branch.
  Step 1 copies its `internal/dbtls`; Step 21 follows its `cmd/server`.
- Order: 3 → 5 → 7 → 9 (each uses the packages before it); 11 before 15; 13, 15, 17 and 19 before 21.
- A step that adds a config reader registers its receiver in the same step; the Node receivers stay
  until Step 26.
- Step 23 needs the Node sources unchanged since `BASE`.
- **Steps 26+27 land together**: Step 26 deletes `src/`, which the UI guard test walks, and
  changes `NODE_SERVICES` and `render-assert.jq`, which the script tests pin (§C "deletes a referenced
  resource"). The unit touches `xstockstrat-ui` for one guard test only; it is not a consumer-surface change.
- After every merge of `main-dev`: byte-identity of the copied files, watcher groups, `ci-gate` needs,
  `render-assert.jq` sums, `go.work`, `pnpm-lock.yaml`, DBTEST (D-49).
- The steps with many files (1, 26, 28) are deletions, registry rows or one-line doc edits; splitting
  them would leave a red commit or stale docs.
- Rebase-only overlaps: features 297 and 298 (`ci.yml`, root `CLAUDE.md`, `produced-signals.tsv`) and the
  sibling Go ports.

---

### Step 1 — service: Go module, byte-identical shared copies, config watcher and telemetry core

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/go.mod` — create
- `services/xstockstrat-notify/go.sum` — create
- `services/xstockstrat-notify/.golangci.yml` — create
- `services/xstockstrat-notify/internal/mtls/mtls.go` — create
- `services/xstockstrat-notify/internal/dbtls/dbtls.go` — create
- `services/xstockstrat-notify/internal/config/watchcore.go` — create
- `services/xstockstrat-notify/internal/config/config.go` — create
- `services/xstockstrat-notify/internal/telemetry/shutdown.go` — create
- `services/xstockstrat-notify/internal/telemetry/logbridge.go` — create
- `services/xstockstrat-notify/internal/telemetry/hostlabel.go` — create
- `services/xstockstrat-notify/internal/telemetry/client.go` — create
- `services/xstockstrat-notify/internal/telemetry/otel.go` — create
- `go.work` — modify
- `scripts/check-watcher-copies.py` — modify
- `.jscpd.json` — modify
- `.github/workflows/ci.yml` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication; Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- `services/xstockstrat-portfolio/internal/{mtls/mtls.go,config/watchcore.go,telemetry/{shutdown,logbridge,hostlabel,client}.go}` and `services/xstockstrat-ledger/internal/dbtls/dbtls.go` (feature 393) are the copy sources (recon § Patterns to REUSE).
- `services/xstockstrat-portfolio/internal/config/config.go:44-78` — `Watcher`, `NewWatcher`, `newWatcher`; `:90` `MustSnapshotWatcher`; `watchcore.go:84` `openStream`, `:143` `OnChange`, `:168-194` DELTA merge and hook order.
- `services/xstockstrat-marketdata/internal/config/config.go:104` — `ResolveSecret` with `x-internal-caller`.
- `services/xstockstrat-portfolio/internal/telemetry/otel.go:37,115,190,241` — `Init`, `serviceName`, `NewCounter`, `NewGauge`; Node instruments `services/xstockstrat-notify/src/telemetry.ts:354-406`.
- `.github/workflows/ci.yml:197-199` (watchcore filter), `:322-338` (go-lint `if:` and matrix); `scripts/check-watcher-copies.py:14-18`; `.jscpd.json:39-41`; `go.work:5-7`.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- Copy the seven shared files with `cp`; change nothing in them.
- `config.go`: `Config`/`LoadFromEnv` (`GRPC_PORT` 50059, `CONFIG_ENDPOINT`, `IDENTITY_ENDPOINT` without a default, `DATABASE_URL`, `DATABASE_CA_CERT`, `APPLICATION_ENV`), `Watcher` for one namespace, client id `go-notify-<pid>`. The `open` function returns a stream wrapper whose `Recv` stores the version, then rewrites `DELTA` to `SNAPSHOT` (D-21). `Watcher.Version()`, `Environment()` (one mapping, D-23), `EnvironmentName()` (`production`/`staging`), `ResolveSecret(ctx, key)` with `x-internal-caller: notify` only (D-22).
- `otel.go`: portfolio's core with `return "notify"`, `RecordDelivery(ctx, channel, outcome)`, `RecordStreamEviction(ctx, reason)`, `ObserveStreamSubscribers(read)`; typed constants for every channel, outcome and reason in `src/telemetry.ts:325-351`.
- Register the new `watchcore.go` in the `go` group, `.jscpd.json` and the ci.yml filter; add notify to the go-lint `if:` and matrix (threshold 40) and to `go.work`. The Node entries stay until the cutover.

**Verification**: BUILD; LINT; then
```bash
python3 scripts/check-watcher-copies.py && node scripts/check-config-wiring.mjs --final
for f in mtls/mtls.go telemetry/shutdown.go telemetry/logbridge.go telemetry/hostlabel.go telemetry/client.go; do cmp services/xstockstrat-{portfolio,notify}/internal/$f || exit 1; done
cmp services/xstockstrat-{ledger,notify}/internal/dbtls/dbtls.go   # PR #1718 is on main-dev (a2fca28)
```

---

### Step 2 — test: Config, mTLS, DB TLS and telemetry suites; shared test doubles

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/testutil/testutil.go` — create
- `services/xstockstrat-notify/internal/config/config_test.go` — create
- `services/xstockstrat-notify/internal/mtls/mtls_test.go` — create
- `services/xstockstrat-notify/internal/dbtls/dbtls_test.go` — create
- `services/xstockstrat-notify/internal/dbtls/guard_test.go` — create
- `services/xstockstrat-notify/internal/telemetry/otel_test.go` — create
- `services/xstockstrat-notify/internal/telemetry/instruments_test.go` — create
- `services/xstockstrat-notify/internal/telemetry/hostlabel_test.go` — create
- `services/xstockstrat-notify/internal/telemetry/shutdown_test.go` — create
- `services/xstockstrat-notify/go.mod` — modify
- `services/xstockstrat-notify/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Copied suites: `services/xstockstrat-ledger/internal/{mtls,dbtls,telemetry,config}/*_test.go` (feature 393).
- Node cases: `services/xstockstrat-notify/src/__tests__/{configWatcher,mtls,dbTls,telemetry,telemetry.export,telemetry.hostProvider,telemetryAllowlist,telemetryInstruments}.test.ts`.

**TDD**: red-green required

**Covers**: AC-16

**Instructions**:
- `testutil`: `Config` (maps behind the getter interface; panics on a namespace-prefixed key, `@AC-17 @304`), `Logs` (slog recorder), `Metrics` (SDK `ManualReader`).
- Config: the version is readable before the update is applied; a key missing from a later DELTA falls back to its default; `ResolveSecret` sends exactly one metadata header and a 2 s deadline; the 90 s snapshot wait in a `synctest` bubble (AC-16).
- The subscription loop never binds a port: the 90 s wait returns an error (AC-16).
- Telemetry: each instrument with its attribute keys; the gauge follows its callback; no identifier labels; `Init` never fails boot.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped.

---

### Step 3 — service: `jscompat`: JavaScript text, number, coercion and header semantics

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/jscompat/text.go` — create
- `services/xstockstrat-notify/internal/jscompat/number.go` — create
- `services/xstockstrat-notify/internal/jscompat/json.go` — create
- `services/xstockstrat-notify/internal/jscompat/coerce.go` — create
- `services/xstockstrat-notify/internal/jscompat/header.go` — create
- `services/xstockstrat-notify/internal/jscompat/status.go` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-ledger/internal/event/json.go` — `appendString`, `appendNumber`, `appendValue` (the writer to start from).
- Consumers: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:56,388-398` (trim, UTF-16 length, payload bytes), `src/fanout/fanout.ts:68-79,104-106,148` (coercion), `src/fanout/webhookWorker.ts:167-175` (webhook body).

**TDD**: red-green required

**Covers**: —

**Instructions**:
- `TrimSpace` (ECMAScript set), `UTF16Len`, `FormatNumber`, `AppendString`, `AppendStruct` (D-11), `AppendJSONB` (D-12), `CleanStruct` (D-29), `ToNumber`/`ToString` returning an error where JavaScript throws (D-32), `ISOMillis`, `TruncateMillis`, `HeaderValues` (D-42), `HTTPHeaderValue` (trim, latin-1 bytes, error classes; D-14), `GRPCStatusName` (D-43).

**Verification**: BUILD and LINT (§ Common commands).

---

### Step 4 — test: `jscompat` against Node 24 vectors

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/jscompat/jscompat_test.go` — create
- `services/xstockstrat-notify/internal/jscompat/testdata/trim.json` — create
- `services/xstockstrat-notify/internal/jscompat/testdata/coerce.json` — create
- `services/xstockstrat-notify/internal/jscompat/testdata/number.json` — create
- `services/xstockstrat-notify/internal/jscompat/testdata/string.json` — create
- `services/xstockstrat-notify/internal/jscompat/testdata/reserialize.json` — create
- `services/xstockstrat-notify/internal/jscompat/testdata/headers.json` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Vectors generated by the session with `node:24-alpine` from the runtime and notify's compiled modules (D-26b); each file carries `generated_with`.

**TDD**: red-green required

**Covers**: AC-1, AC-2, AC-12

**Instructions**:
- Table tests over every vector file; the whitespace set is swept over the BMP. `CleanStruct`: `__proto__` at every depth, kind-less in objects dropped, kind-less in lists kept.
- All 17 status names; `UNKNOWN` for a non-status error.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped.

---

### Step 5 — service: `urlrule` and `email`

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/urlrule/rule.go` — create
- `services/xstockstrat-notify/internal/urlrule/config.go` — create
- `services/xstockstrat-notify/internal/email/render.go` — create
- `services/xstockstrat-notify/internal/email/provider.go` — create
- `services/xstockstrat-notify/go.mod` — modify
- `services/xstockstrat-notify/go.sum` — modify
- `scripts/config-wiring.json` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-notify/src/fanout/webhookUrlRule.ts:9-108`, `src/fanout/emailRender.ts:17-60`, `src/fanout/emailProvider.ts:21-54`.
- Library `github.com/nationallibraryofnorway/whatwg-url` v0.9.2: 0 differences from Node 24 on 19,877 inputs (recon).
- `scripts/config-wiring.json:125,127` — Go receiver entry shape; `scripts/check-config-wiring.mjs:267,425`.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- `urlrule`: `CheckHTTPS`, `ParseAllowedOrigins`, `Check` (returns `URL{Scheme, Host, Port, Origin, Target, Href}` built from parsed components, D-13), `DisplayOrigin`, `Checker.CheckConfigured(ctx, cfg, raw)` with the 60 s limiter (D-37). Reasons are the seven fixed strings. A parse error is never wrapped or logged (D-16).
- `email`: `Render`, `ReadMode(cfg)`, `ReadSettings(cfg)`, `DispatchAction`, `WorkerRoute`.
- Register receivers `internal/urlrule/config.go:cfg` and `internal/email/provider.go:cfg` → `notify`.

**Verification**: BUILD; LINT; `node scripts/check-config-wiring.mjs --final` exits 0.

---

### Step 6 — test: `urlrule` and `email` against Node 24 vectors

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/urlrule/rule_test.go` — create
- `services/xstockstrat-notify/internal/urlrule/testdata/callback.json` — create
- `services/xstockstrat-notify/internal/urlrule/testdata/origins.json` — create
- `services/xstockstrat-notify/internal/urlrule/testdata/target.json` — create
- `services/xstockstrat-notify/internal/urlrule/testdata/display.json` — create
- `services/xstockstrat-notify/internal/email/email_test.go` — create
- `services/xstockstrat-notify/internal/email/testdata/render.json` — create
- `services/xstockstrat-notify/internal/email/testdata/tables.json` — create
- `services/xstockstrat-notify/internal/email/testdata/settings.json` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Node cases: `services/xstockstrat-notify/src/__tests__/{webhookUrlRule,emailProvider}.test.ts` and the render cases of `sendgridSender.test.ts`.

**TDD**: red-green required

**Covers**: AC-10, AC-14

**Instructions**:
- Every vector: same verdict, reason, origin, `href`. The AC-10 examples by name. No log line or error holds the URL. The malformed WARN: first read warns, silent for 60 s, warns again (`synctest`).
- Render: the budget at −1/0/+1 for each escape cost; subjects of 997–999 code points; astral cuts.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped.

---

### Step 7 — service: `outbound`: fetch-like and push transports

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/outbound/fetch.go` — create
- `services/xstockstrat-notify/internal/outbound/push.go` — create
- `services/xstockstrat-notify/internal/outbound/errors.go` — create
- `services/xstockstrat-notify/internal/outbound/badports.go` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-notify/src/fanout/webhookWorker.ts:40-57,176-214`, `src/fanout/commsgunClient.ts:54-90`, `src/fanout/sendgridSender.ts:31-66`, `src/fanout/fanout.ts:153-181`.
- `web-push@3.6.7` `src/web-push-lib.js:346-406` — request options, `end`-only settlement, timeout.
- Session probes (context.md § sdd-design): 10 s connect limit, 82 refused ports, header rules, `URL.Opaque`, deadline wrapper.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- `Fetch`: `Post(ctx, urlrule.URL, header, body)` one round trip; `PostFollow` for Slack and SendGrid (D-15). D-14, D-28 and D-40 as written: `RoundTrip` called directly, HTTP/1.1, `Proxy: nil`, 10 s over TCP and TLS, `MaxResponseHeaderBytes` 16 KiB, body closed unread.
- `Push`: 10 s dial limit, raw connection wrapped before TLS, deadline refreshed both ways, body drained, no `User-Agent` or `Accept-Encoding` (D-19); a truncated body is an error (FR-10(v)).
- `ErrorClass(err)` maps to FR-10(p)'s closed list. `Backoff(n, base, max)` in float64 (D-10).

**Verification**: BUILD and LINT (§ Common commands).

---

### Step 8 — test: `outbound` on real sockets

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/outbound/fetch_test.go` — create
- `services/xstockstrat-notify/internal/outbound/push_test.go` — create
- `services/xstockstrat-notify/internal/outbound/errors_test.go` — create
- `services/xstockstrat-notify/internal/outbound/testdata/backoff.json` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Node cases: the network cases of `services/xstockstrat-notify/src/__tests__/{commsgunClient,webhookWorker,sendgridSender,webPush}.test.ts`.

**TDD**: red-green required

**Covers**: AC-12, AC-14, AC-20

**Instructions**:
- Raw TLS listeners record request bytes: target (`?` kept, `//` absolute form), header set, body. The dial address and SNI equal the validated origin (D-13).
- Error classes from real failures: refused, reset, closed before a response, unknown host, expired and wrong-name certificates, connect timeout, 101, 20 KiB of headers. 10 s request limit against the 10 s connect limit → `timeout`.
- Redirects: 301/302/303/307/308, cross-origin `Authorization`, bad port, 21 hops, no `Referer`. `HTTPS_PROXY` set → ignored.
- Push: a slow upload longer than the limit that keeps moving passes; a stalled handshake, a stalled response and a truncated body fail.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped.

---

### Step 9 — service: `webpush`: RFC 8291 encryption and VAPID

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/webpush/encrypt.go` — create
- `services/xstockstrat-notify/internal/webpush/vapid.go` — create
- `services/xstockstrat-notify/internal/webpush/endpoint.go` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `http_ece@1.2.0/ece.js` `encrypt`, `encryptRecord`, `webpushSecret`, `deriveKeyAndNonce`, `writeHeader`; `web-push@3.6.7/src/{vapid-helper,encryption-helper,web-push-lib}.js:255-300`.
- `services/xstockstrat-notify/src/fanout/webPush.ts:63-82` — boot rules.
- `.gitleaks.toml:48-71` — allowlist scoped to key literals.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- `Encrypt(plaintext, p256dh, auth, salt, senderKey)` (D-17); random salt and key supplied by the caller's constructor. `NewVAPID(subject, pub, priv)` returning *disabled*, *error* or a signer (D-20). `CheckEndpoint(raw)` (D-18). `Authorization(endpoint, now)`; empty for the GCM prefix.

**Verification**: BUILD and LINT (§ Common commands).

---

### Step 10 — test: `webpush` against Node vectors and a receiver

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/webpush/webpush_test.go` — create
- `services/xstockstrat-notify/internal/webpush/testdata/encrypt.json` — create
- `services/xstockstrat-notify/internal/webpush/testdata/base64.json` — create
- `services/xstockstrat-notify/internal/webpush/testdata/vapid.json` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-notify/src/__tests__/webPush.test.ts` (`deliver` and VAPID cases).

**TDD**: red-green required

**Covers**: AC-8, AC-9, AC-20

**Instructions**:
- Test keys are derived in the generator from fixed words and stored as hex or base64url in `testdata`; if the CI secret scan flags one, its literal is allowlisted in this step, never the path.
- Fixed salt and sender key: ciphertext equals Node's byte for byte at 0, 1, 4078–4081 and 8200 plaintext bytes. Decrypt with the receiver key in the test. JWT header and claims text equal Node's; the signature verifies; `exp` is 12 h ahead. Every boot-rule variant. Endpoint rule table.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped.

---

### Step 11 — service: `repository`: all SQL

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/repository/pool.go` — create
- `services/xstockstrat-notify/internal/repository/alerts.go` — create
- `services/xstockstrat-notify/internal/repository/push.go` — create
- `services/xstockstrat-notify/internal/repository/webhooks.go` — create
- `services/xstockstrat-notify/internal/repository/outbox.go` — create
- `services/xstockstrat-notify/internal/repository/errors.go` — create
- `services/xstockstrat-notify/go.mod` — modify
- `services/xstockstrat-notify/go.sum` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- SQL sources: `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:84-104,212-215,241-248,266-286,307-315,340-348,363-366,402-408`; `src/fanout/webhookWorker.ts:94-103,204-209,233-239,248-253`; `src/fanout/commsgunWorker.ts:110-115,184-192,214-218,226-237,277-285,342-348,373-379,403-409,420-426,459-463`; `src/fanout/webPush.ts:113-138,197`.
- `services/xstockstrat-ledger/internal/repository/pool.go` — `NewPool`.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- Copy each statement; select explicit columns; types per D-7. Methods return slices or values only (D-6). `ListAlerts` runs both queries on one acquired connection (D-8). Every statement runs under `context.WithoutCancel`.
- `NewPool`: `DB_POOL_MAX` only when it is a plain positive integer, else 1 (D-6, FR-10(h); Node reads it at `src/index.ts:40`).
- `Message(err)` and `Code(err)` (D-39).

**Verification**: BUILD and LINT (§ Common commands).

---

### Step 12 — test: `repository` unit and real-PostgreSQL suites; `notify-db-test` job

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/repository/repository_test.go` — create
- `services/xstockstrat-notify/internal/repository/dbtest_helpers_test.go` — create
- `services/xstockstrat-notify/internal/repository/repository_dbtest_test.go` — create
- `services/xstockstrat-notify/internal/testdata/alerts.go` — create
- `services/xstockstrat-notify/go.mod` — modify
- `services/xstockstrat-notify/go.sum` — modify
- `.github/workflows/ci.yml` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication; Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- .github/workflows/ci.yml:1105-1154 — `portfolio-db-test`, the shape to copy; `:1533-1563` — `ci-gate` needs; summary near `:1584`.
- `services/xstockstrat-portfolio/internal/repository/dbtest_helpers_test.go:22` — `testPool`.

**TDD**: red-green required

**Covers**: AC-7, AC-11, AC-20

**Instructions**:
- `NOTIFY_DB_TEST_URL`: Fatal when `CI=true` and unset. Each test at `MaxConns=1` under a timeout.
- `DB_POOL_MAX` unset, `""`, `"0"`, `"3abc"` → 1 connection; `"3"` → 3.
- Cover: malformed id text; first `read_at` kept; millisecond truncation; `ON CONFLICT` no-ops; the `state = 'pending'` guards and row counts; every CHECK of migration 005 satisfied by each terminal write; empty exclusion list; `ListAlerts` pair; upsert reassigning an endpoint.
- Job `notify-db-test`: TimescaleDB, migrations, `GOWORK=off`, `CI=true`, `-tags dbtest -race -count=1 -p 1`; packages `./internal/repository/...` now, extended by the step that adds a dbtest elsewhere. Add it to `ci-gate` needs and summary.

**Verification**: LINT; DBTEST (§ Common commands) with 0 skipped; `actionlint .github/workflows/ci.yml`. `repository` is outside the coverage gate; COVERAGE total stays ≥ 40%.

---

### Step 13 — service: `hub`: stream subscribers

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/hub/hub.go` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:119-147,169-200,416-430`.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- `Hub`, `Sub`, `Filter`; `Add`, `Broadcast`, `Sent`, `Remove`, `Len` (D-2, D-3). `Serve(ctx, sub, send)` holds the drain loop so it sits in a counted package. Filter severities normalised (D-4).

**Verification**: BUILD and LINT (§ Common commands).

---

### Step 14 — test: `hub`: matching, eviction, interleaving

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/hub/hub_test.go` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Node cases: the matching, eviction and gauge cases of `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts` (`:986`, `:1058`).

**TDD**: red-green required

**Covers**: AC-3, AC-4, AC-5

**Instructions**:
- The 1,025th matching alert evicts; the backlog arrives before RESOURCE_EXHAUSTED; another subscriber gets everything; `[77]` matches 99. `Send` error with and without an ended context. Concurrent broadcast, eviction and removal with forced interleavings under `-race`.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped.

---

### Step 15 — service: `delivery`: fanout dispatcher, senders, commsgun secret

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/delivery/fanout.go` — create
- `services/xstockstrat-notify/internal/delivery/slack.go` — create
- `services/xstockstrat-notify/internal/delivery/sendgrid.go` — create
- `services/xstockstrat-notify/internal/delivery/commsgun_client.go` — create
- `services/xstockstrat-notify/internal/delivery/secret.go` — create
- `services/xstockstrat-notify/internal/delivery/channels.go` — create
- `scripts/config-wiring.json` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-notify/src/fanout/{fanout,sendgridSender,commsgunClient,deliveryChannels}.ts`, `src/services/commsgunSecret.ts:36-126`.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- `fanout.go` declares the `CommsgunQueue` interface (`Enqueue`, `KeyKind`, `Route`; Node's `CommsgunQueue`, `fanout.ts:15`) that the worker of the next service step implements: no second outbox insert here.
- `Fanout.Admit(ctx, alert) func(context.Context)` (D-5, D-33) and the send half: Slack, then email routing. `SendGrid` (`from`/`to` untrimmed, 3 s). `Commsgun.Send` with `classifyStatus` and `Retry-After` (D-40). `Secret` (D-22). `DescribeChannels`.
- Each reader keeps literal key and default (D-23); register `fanout.go:f.cfg`, `sendgrid.go:s.cfg`, `commsgun_client.go:c.cfg`.

**Verification**: BUILD; LINT; `node scripts/check-config-wiring.mjs --final` exits 0.

---

### Step 16 — test: Fanout, senders and secret suites

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/delivery/fanout_test.go` — create
- `services/xstockstrat-notify/internal/delivery/senders_test.go` — create
- `services/xstockstrat-notify/internal/delivery/secret_test.go` — create
- `services/xstockstrat-notify/internal/delivery/channels_test.go` — create
- `services/xstockstrat-notify/internal/delivery/testdata/commsgun_status.json` — create
- `services/xstockstrat-notify/internal/delivery/testdata/retry_after.json` — create
- `services/xstockstrat-notify/internal/delivery/testdata/commsgun_body.json` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Node cases: `services/xstockstrat-notify/src/__tests__/{fanout,sendgridSender,commsgunClient,commsgunSecret,deliveryChannelsLog}.test.ts`.

**TDD**: red-green required

**Covers**: AC-13, AC-14, AC-15

**Instructions**:
- The gates, dedup and Slack text of AC-13; routing table with metrics; config changed between two dispatches takes effect; a `toString` context key → `dispatch_error`; a panic in the send half is contained.
- Secret: failure keeps the state; same version re-resolves only after a failure; an update during a resolve runs one more, including one landing at the exit check.
- Captured logs hold no URL, recipient, subject or key.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped.

---

### Step 17 — service: `delivery`: runner, webhook worker, commsgun worker

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/delivery/runner.go` — create
- `services/xstockstrat-notify/internal/delivery/webhook.go` — create
- `services/xstockstrat-notify/internal/delivery/commsgun_worker.go` — create
- `services/xstockstrat-notify/internal/delivery/commsgun_alerts.go` — create
- `scripts/config-wiring.json` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-notify/src/fanout/webhookWorker.ts:59-283`, `src/fanout/commsgunWorker.ts:76-560`.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- `runner` per D-9 and D-44; it never logs. Webhook worker: D-34, D-35, body per D-12. Commsgun worker: tick order sweep → route → latches → incidents → hold → select → claim, D-34 to D-36, D-45. Alert texts copied verbatim.
- Register `webhook.go:w.cfg`, `commsgun_worker.go:w.cfg`.

**Verification**: BUILD; LINT; `node scripts/check-config-wiring.mjs --final` exits 0.

---

### Step 18 — test: Worker suites

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/delivery/webhook_test.go` — create
- `services/xstockstrat-notify/internal/delivery/commsgun_worker_test.go` — create
- `services/xstockstrat-notify/internal/delivery/worker_dbtest_test.go` — create
- `services/xstockstrat-notify/internal/delivery/testdata/alerts.json` — create
- `services/xstockstrat-notify/internal/testdata/deliveries.go` — create
- `.github/workflows/ci.yml` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Node cases: `services/xstockstrat-notify/src/__tests__/{webhookWorker,commsgunWorker}.test.ts` (831 and 999 lines; loops at `commsgunWorker.test.ts:300,354`).

**TDD**: red-green required

**Covers**: AC-12, AC-14, AC-15, AC-21

**Instructions**:
- Each case of both files against a scripted repository with per-statement failures; `synctest` for the 5 s tick, backoff and the 24 h repeat.
- Named cases: stop between the terminal UPDATE and the alert, and between the alert and SendGrid; both reroute failure paths (D-35); stop after a webhook response arrived; a panicking attempt frees its claim; overrun tick; every alert text and plural against `alerts.json`.
- Real database: sweep, reroute and terminal writes at `MaxConns=1`. Add `./internal/delivery/...` to `notify-db-test`.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped. DBTEST with 0 skipped.

---

### Step 19 — service: `push`: dispatcher and admin directory

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/push/dispatcher.go` — create
- `services/xstockstrat-notify/internal/push/admins.go` — create
- `scripts/config-wiring.json` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-notify/src/fanout/webPush.ts:54-209`, `src/services/adminDirectory.ts:20-60`.
- Header propagation (C-03): the Node call forwards `x-user-id`, `x-access-scope`, `x-trace-id` (`adminDirectory.ts:11,42-46`).
- `services/xstockstrat-portfolio/internal/service/portfolio_service.go:123-158` — credentials, keepalive and stats handler of the dial; its `middleware.UnaryClientInterceptor` is not copied (R-5).

**TDD**: red-green required

**Covers**: —

**Instructions**:
- `Dispatcher.Dispatch`: gate, audience, payload, sequential sends, prune on 404/410, the 60 s ERROR limiter. `Admins.List`: single-flight, no cache, 2 s deadline, the trio through `jscompat.HeaderValues` (D-42); no endpoint → constant error. Register `dispatcher.go:p.cfg`.

**Verification**: BUILD; LINT; `node scripts/check-config-wiring.mjs --final` exits 0; `grep -n 'x-user-id\|x-access-scope\|x-trace-id' services/xstockstrat-notify/internal/push/admins.go` shows the three headers.

---

### Step 20 — test: Push and admin directory suites

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/push/dispatcher_test.go` — create
- `services/xstockstrat-notify/internal/push/admins_test.go` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Node cases: `services/xstockstrat-notify/src/__tests__/{webPush,adminDirectory}.test.ts`.

**TDD**: red-green required

**Covers**: AC-8, AC-9, AC-20

**Instructions**:
- AC-8 from an emitted alert: method, TTL, Urgency, Content-Encoding, Content-Type, `Authorization` and the decrypted payload JSON at a TLS receiver. AC-20: an invalid endpoint opens no connection and keeps its row.
- Audience and outcomes of AC-9; a lookup failure never widens; one ERROR per 60 s; prune by endpoint only; a failed first send does not stop the second; a truncated response (AC-20). Joiners share one call; the trio reaches identity over mTLS (`bufconn`); an internal alert forwards none (D-38).

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped.

---

### Step 21 — service: `service` and `cmd/server`

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/service/notify.go` — create
- `services/xstockstrat-notify/internal/service/streams.go` — create
- `services/xstockstrat-notify/internal/service/webhook.go` — create
- `services/xstockstrat-notify/internal/service/convert.go` — create
- `services/xstockstrat-notify/cmd/server/main.go` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts:52-415`, `src/index.ts:24-91`.
- `services/xstockstrat-ledger/cmd/server/main.go` — `run`, `newServer`, `healthcheck`; `services/xstockstrat-marketdata/internal/service/authz.go:33-43` — peer SANs.

**TDD**: red-green required

**Covers**: —

**Instructions**:
- Nine RPCs with the check order and texts of FR-1 to FR-5; D-29 to D-31, D-38, D-42, D-44. `EmitAlert` starts the side channels as its last act (D-5).
- `main.go`: D-24, D-25, D-41; `healthcheck` subcommand; log lines per design.md § Log contract.

**Verification**: BUILD and LINT (§ Common commands).

---

### Step 22 — test: RPC, boot-order and shutdown suites

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/service/notify_test.go` — create
- `services/xstockstrat-notify/internal/service/streams_test.go` — create
- `services/xstockstrat-notify/internal/service/webhook_test.go` — create
- `services/xstockstrat-notify/internal/service/harness_test.go` — create
- `services/xstockstrat-notify/internal/service/service_dbtest_test.go` — create
- `services/xstockstrat-notify/cmd/server/main_test.go` — create
- `services/xstockstrat-notify/cmd/server/shutdown_dbtest_test.go` — create
- `.github/workflows/ci.yml` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- Node cases: `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts` (1,760 lines), `dbTlsBoot.test.ts`, and `src/index.ts wiring` in `webhookWorker.test.ts`.
- `services/xstockstrat-ledger/{cmd/server/main_test.go,internal/service/harness_test.go}`.

**TDD**: red-green required

**Covers**: AC-1, AC-2, AC-3, AC-4, AC-5, AC-6, AC-7, AC-9, AC-11, AC-16, AC-20, AC-21

**Instructions**:
- Named cases: AC-1 and AC-2 examples (blank set, `U+0085`, severity 99, `__proto__`, NULL columns); AC-4 `StreamAlerts` without a header answers within 1 s and the gauge stays 0; AC-6 and AC-7 examples; AC-11 examples in order.
- Config wiring (C-05): one table test applies a `ConfigSnapshot` holding the 19 seeded values (config migrations `018`, `021`, `048`, `049`; product-spec key table) to a real `config.Watcher` and asserts each reader returns the seeded value, not its default; `commsgun.app_key` through a fake `GetSecret`.
- Over `bufconn` with real mTLS leaves. `service` is outside the coverage gate, so each guard has a named test: owner checks for the five header-only RPCs, `FanoutWebhook` authorization by peer SAN, its validation order (D-47).
- `EmitAlert` answers while its side channels block; the alert is queued before the answer; a stalled client is evicted over real flow control.
- Subprocess: DB TLS error before any mTLS error; malformed VAPID key exits before the bind; `delivery channels` line; `healthcheck` 0 and 1; an unreachable OTLP endpoint does not stop it; exactly one database connection; the first worker tick comes after the bind; the server's keepalive policy admits a ping every 30 s without a stream; SIGTERM with stalled receivers leaves rows pending with unchanged attempts and exits within 6 s. Add `./internal/service/... ./cmd/server/...` to `notify-db-test`.

**Verification**: LINT, then COVERAGE (§ Common commands): total ≥ 40%. The named tests run (`-v`), none skipped. DBTEST with 0 skipped.

---

### Step 23 — test: Golden transcripts and wire captures from the Node service

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/internal/service/golden_compare_test.go` — create
- `services/xstockstrat-notify/internal/service/golden_dbtest_test.go` — create
- `services/xstockstrat-notify/internal/testdata/golden/main.json` — create
- `services/xstockstrat-notify/internal/testdata/golden/wire.json` — create
- `services/xstockstrat-notify/internal/outbound/wire_test.go` — create

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- `services/xstockstrat-ledger/internal/service/golden_{compare,dbtest}_test.go` — symbols and comparator (feature 393).
- The Node sources must equal the base commit: `git diff --quiet 0db7a79 -- services/xstockstrat-notify/src services/xstockstrat-notify/package.json`.

**TDD**: red-green required for the comparator; the replay is a characterization

**Covers**: AC-12, AC-13, AC-14, AC-18

**Instructions**:
- Record per D-46 against a scratch database with a session recorder (not committed), Node 24 image, twice, byte-identical. Sequence: emit errors; four streams synchronised by sentinels; emits; `GetAlert`; `ListAlerts`; `MarkAlertRead`; `AcknowledgeAlert`; push subscriptions; `FanoutWebhook` with both certificates; dump of the five tables.
- Replay on Go. An override names an FR-10 letter and the fields it may change; any other difference fails.
- `wire.json`: request bytes per channel from Node (webhook, commsgun with a retry, Slack, SendGrid, push headers), compared with Go's; only FR-10(n) headers may differ.

**Verification**: LINT; COVERAGE (total ≥ 40%); DBTEST with 0 skipped, then again with `-count=2`; the transcript files name the base commit and the Node image digest.

---

### Step 24 — docs: Ported-case ledger

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `docs/roadmap/features/395-notify-go-port/ported-cases.tsv` — create
- the `_test.go` file of the package that owns a missing case — modify (named in the commit)

**Reviewers**: none

**Codebase Evidence**:
- 21 Node test files, 377 `it(`/`test(` call sites (recon); several expand in loops.

**TDD**: N/A (docs)

**Covers**: AC-19

**Instructions**:
- One row per executed case, listed by running the Node suite with the TAP reporter: `file`, `case`, `disposition`, `go_test`. Dispositions `ported`, `changed:<letter>`, `not-applicable:<reason>`. A case with no Go test gets one now, in the package that owns it.

**Verification**: ```bash
python3 - <<'EOF'
import csv,subprocess,re
rows=list(csv.DictReader(open('docs/roadmap/features/395-notify-go-port/ported-cases.tsv'),delimiter='\t'))
src=subprocess.run(['grep','-rhoE','func Test[A-Za-z0-9_]+','services/xstockstrat-notify','--include=*_test.go'],capture_output=True,text=True).stdout
names={x.split()[1] for x in src.splitlines()}
node={tuple(l.rstrip('\n').split('\t')) for l in open('/tmp/node-cases.tsv')}  # file<TAB>case, from the TAP run
assert {(r['file'],r['case']) for r in rows}==node, 'ledger and Node suite differ'
assert len({(r['file'],r['case']) for r in rows})==len(rows)
for r in rows:
    assert re.fullmatch(r'ported|changed:[a-v]|not-applicable:.+',r['disposition']),r
    if not r['disposition'].startswith('not-applicable'): assert r['go_test'].split('/')[0] in names,r
print(len(rows),'rows')
EOF
```
LINT and COVERAGE (total ≥ 40%), because missing cases add Go tests here.

---

### Step 25 — docs: Memory measurement and limit selection

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `docs/roadmap/features/395-notify-go-port/product-spec.md` — modify
- `docs/roadmap/features/395-notify-go-port/acceptance.feature` — modify
- `docs/roadmap/features/395-notify-go-port/context.md` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- design.md § Memory measurement — scenario, validity and decision rules, fixed before measuring.

**TDD**: N/A (measurement)

**Covers**: AC-17

**Instructions**:
- Run the scenario as written. Record every run in context.md. Write the selected literals into FR-9 and AC-17. The container run uses a local image holding the binary and the CA roots, because the Go Dockerfile lands in the next step.
- The harness is session tooling (D-26, R-8 of feature 393): context.md records its command line, the seed row counts, each run's `grep -E 'VmHWM|VmRSS' /proc/<pid>/status` output and the validity checks, so a later session can repeat it.

**Verification**: `grep -nE 'Selected: .mem_limit: (96|128|160)m' docs/roadmap/features/395-notify-go-port/product-spec.md` prints one line, and context.md holds a table row per run.

---

### Step 26 — service: Atomic cutover: Node out, Go deployed

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `services/xstockstrat-notify/src/dbTls.ts` — delete
- `services/xstockstrat-notify/src/index.ts` — delete
- `services/xstockstrat-notify/src/mtls.ts` — delete
- `services/xstockstrat-notify/src/telemetry.ts` — delete
- `services/xstockstrat-notify/src/fanout/commsgunClient.ts` — delete
- `services/xstockstrat-notify/src/fanout/commsgunWorker.ts` — delete
- `services/xstockstrat-notify/src/fanout/deliveryChannels.ts` — delete
- `services/xstockstrat-notify/src/fanout/emailProvider.ts` — delete
- `services/xstockstrat-notify/src/fanout/emailRender.ts` — delete
- `services/xstockstrat-notify/src/fanout/fanout.ts` — delete
- `services/xstockstrat-notify/src/fanout/sendgridSender.ts` — delete
- `services/xstockstrat-notify/src/fanout/webPush.ts` — delete
- `services/xstockstrat-notify/src/fanout/webhookUrlRule.ts` — delete
- `services/xstockstrat-notify/src/fanout/webhookWorker.ts` — delete
- `services/xstockstrat-notify/src/grpc/notifyServiceImpl.ts` — delete
- `services/xstockstrat-notify/src/grpc/serviceDefinition.ts` — delete
- `services/xstockstrat-notify/src/services/adminDirectory.ts` — delete
- `services/xstockstrat-notify/src/services/commsgunSecret.ts` — delete
- `services/xstockstrat-notify/src/services/configWatcher.ts` — delete
- `services/xstockstrat-notify/src/services/logger.ts` — delete
- `services/xstockstrat-notify/src/__tests__/adminDirectory.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/commsgunClient.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/commsgunSecret.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/commsgunWorker.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/configWatcher.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/dbTls.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/dbTlsBoot.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/deliveryChannelsLog.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/emailProvider.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/fanout.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/mtls.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/notifyServiceImpl.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/sendgridSender.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/telemetry.export.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/telemetry.hostProvider.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/telemetry.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/telemetryAllowlist.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/telemetryInstruments.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/webPush.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/webhookUrlRule.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/webhookWorker.test.ts` — delete
- `services/xstockstrat-notify/src/__tests__/fixtures/collectingReader.ts` — delete
- `services/xstockstrat-notify/src/__tests__/fixtures/fakeCommsgun.ts` — delete
- `services/xstockstrat-notify/src/__tests__/fixtures/fakeConfig.ts` — delete
- `services/xstockstrat-notify/src/__tests__/fixtures/scriptedPool.ts` — delete
- `services/xstockstrat-notify/src/__tests__/fixtures/stubFetch.ts` — delete
- `services/xstockstrat-notify/src/__tests__/fixtures/withLogs.ts` — delete
- `services/xstockstrat-notify/package.json` — delete
- `services/xstockstrat-notify/tsconfig.json` — delete
- `services/xstockstrat-notify/pnpm-lock.yaml` — delete
- `services/xstockstrat-notify/.eslintrc.json` — delete
- `services/xstockstrat-notify/.prettierrc` — delete
- `services/xstockstrat-notify/Dockerfile` — modify
- `services/xstockstrat-notify/.pre-commit-config.yaml` — modify
- `pnpm-lock.yaml` — modify
- `docker-compose.yml` — modify
- `deploy/homelab/compose.yml` — modify
- `deploy/homelab/render-assert.jq` — modify
- `.do/app.yaml` — modify
- `.do/app.dev.yaml` — modify
- `.github/workflows/ci.yml` — modify
- `scripts/check-watcher-copies.py` — modify
- `.jscpd.json` — modify
- `scripts/config-wiring.json` — modify
- `packages/otel/produced-signals.tsv` — modify
- `scripts/bootstrap.py` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication; Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- recon § Dependencies, "Language-coupled surfaces": every path and line.
- Feature 393's cutover diff is the shape for each shared file (`Dockerfile`, compose healthcheck, `render-assert.jq` clause, node matrices, registries).

**Lands with**: `Step 27`

**TDD**: red-green required

**Covers**: —

**Instructions**:
- Dockerfile: the ledger's, with notify's paths and `EXPOSE 50059`. Compose files: exec healthcheck; drop `WAIT_FOR` and `NODE_OPTIONS`; homelab gets the selected `mem_limit` and `GOMEMLIMIT`; `depends_on` unchanged. `render-assert.jq`: a `mem-limit:xstockstrat-notify` clause on both values (its `env` projection already carries `GOMEMLIMIT` since feature 393). `GOMEMLIMIT` is homelab-only, like the other Go services': `docker-compose.yml` and `.do/*` set no container limit to match.
- `.do/*`: drop notify's `WAIT_FOR`. ci.yml: remove notify from node-lint and node-test (`if:` and matrix). Registries: remove the nine Node wiring entries, the node watcher entry, the `.jscpd.json` TypeScript entry; repoint `produced-signals.tsv` rows 20, 24 and 25. `NODE_SERVICES` loses notify.
- `pnpm-lock.yaml`: only the notify importer and packages nothing else uses.

**Verification**: BUILD; LINT; COVERAGE; DBTEST; GATES (§ Common commands); `pnpm install --frozen-lockfile`; `actionlint`; `git grep -n 'xstockstrat-notify/src' -- ':!docs' ':!scripts/config-heal' ':!services/xstockstrat-config/migrations' ':!*.md' ':!.gitleaks.toml' ':!scripts/migration-assertions'` prints nothing. Image: the sandbox cannot build the unmodified file, so build an equivalent image (`docker build --network none` on a copy of the Dockerfile whose `go mod download` is replaced by a `COPY` of the module cache with `GOPROXY=off`), start it with the repo's healthcheck stanza: `docker inspect -f '{{.State.Health.Status}}'` prints `healthy`; `docker exec <c> /app/service healthcheck` exits 0, and 1 with `GRPC_PORT` pointed at a closed port.

---

### Step 27 — test: Guards that key on the language

**Status**: `done`
**Service**: `xstockstrat-ui`, `scripts`
**Files**:
- `services/xstockstrat-ui/src/lib/server/dbTlsPlatformGuard.test.ts` — modify
- `scripts/tests/test_bootstrap.py` — modify
- `scripts/tests/test_homelab_release_env.py` — modify

**Reviewers**: Service owner — `xstockstrat-ui` — No direct DB access (except audit log); Platform Lead — service registry consistency, inter-service dependency graph correctness

**Codebase Evidence**:
- `dbTlsPlatformGuard.test.ts:11-34,100,106`; `scripts/tests/test_bootstrap.py:66,163,181`; `scripts/tests/test_homelab_release_env.py:632` (`NTF`), `MUTATIONS`.

**Lands with**: `Step 26`

**TDD**: red-green required

**Covers**: AC-17

**Instructions**:
- Guard: notify stays in `DB_SERVICES` for the DO-spec check and leaves the Node source lists. Bootstrap counts follow `NODE_SERVICES`. Three mutations for `mem-limit:xstockstrat-notify`: `mem_limit`, `GOMEMLIMIT` changed, `GOMEMLIMIT` deleted.

**Verification**: `(cd services/xstockstrat-ui && pnpm run lint && pnpm run test:coverage)` (thresholds in `vitest.config.ts`); `python3 -m pytest scripts/tests -q`. RED first: the guard fails with `ENOENT` on the removed `src/`; the mutations fail against the old oracle.

---

### Step 28 — docs: Docs, durable rules, behavior note, defect reports

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `CLAUDE.md` — modify
- `services/xstockstrat-notify/CLAUDE.md` — modify
- `services/xstockstrat-notify/docs/context-constitution.md` — modify
- `services/xstockstrat-notify/docs/context-constitution-findings.md` — modify
- `services/xstockstrat-notify/docs/operations.md` — modify
- `services/xstockstrat-notify/docs/email-providers.md` — modify
- `docs/context-constitution.md` — modify
- `docs/context-constitution-findings.md` — modify
- `docs/patterns/ci-overview.md` — modify
- `docs/patterns/config-governance.md` — modify
- `docs/patterns/config-startup.md` — modify
- `docs/patterns/database.md` — modify
- `docs/patterns/docker-build.md` — modify
- `docs/patterns/header-propagation.md` — modify
- `docs/patterns/inter-service-mtls.md` — modify
- `docs/runbooks/infra-cost-reduction.md` — modify
- `docs/runbooks/ohlcv-lock-budget-tuning.md` — modify
- `docs/setup/getting-started.md` — modify
- `docs/sdd/business-rules/platform.feature` — modify
- `docs/roadmap/ledger/insights.md` — modify
- `services/xstockstrat-ingest/docs/context-constitution.md` — modify
- `services/xstockstrat-trading/docs/context-constitution.md` — modify
- `packages/proto/docs/context-constitution-findings.md` — modify
- `.claude/agents/qa-tester.md` — modify
- `.claude/skills/onboard/SKILL.md` — modify
- `.claude/skills/sdd-qa/reference/lang-node.md` — modify
- `.claude/skills/sdd-spec/reference/spec-template.md` — modify
- `.claude/skills/sdd-spec/reference/step-constraints.md` — modify
- `.claude/skills/sdd-execute/reference/tooling-setup.md` — modify
- `.claude/skills/sdd-qa/SKILL.md` — modify
- `.claude/agents/codebase-discovery.md` — modify
- `docs/patterns/dry-guard-rail.md` — modify
- `services/xstockstrat-config/docs/context-constitution.md` — modify
- `scripts/migration-assertions/webhook-fanout-callback.sql` — modify
- `scripts/migration-assertions/notify-commsgun-channel.sql` — modify
- `xstockstrat.code-workspace` — modify
- `.gitleaks.toml` — modify
- `docs/reports/2026-12-25-notify-go-port-behavior-differences.md` — create
- `docs/reports/2026-12-25-notify-listalerts-ignores-filter-and-paging-defect.md` — create
- `docs/reports/2026-12-25-notify-listalerts-ignores-filter-and-paging-defect.status` — create
- `docs/reports/2026-12-25-notify-listalerts-limit-uncapped-defect.md` — create
- `docs/reports/2026-12-25-notify-listalerts-limit-uncapped-defect.status` — create
- `docs/reports/2026-12-25-notify-push-endpoint-unvalidated-defect.md` — create
- `docs/reports/2026-12-25-notify-push-endpoint-unvalidated-defect.status` — create
- `docs/reports/2026-12-25-notify-homelab-identity-endpoint-missing-defect.md` — create
- `docs/reports/2026-12-25-notify-homelab-identity-endpoint-missing-defect.status` — create
- `docs/reports/2026-12-25-notify-webhook-dead-letter-alert-lost-defect.md` — create
- `docs/reports/2026-12-25-notify-webhook-dead-letter-alert-lost-defect.status` — create
- `docs/reports/2026-12-25-notify-fanout-dedup-before-send-defect.md` — create
- `docs/reports/2026-12-25-notify-fanout-dedup-before-send-defect.status` — create
- `docs/reports/2026-12-25-notify-conviction-coercion-gates-non-numeric-defect.md` — create
- `docs/reports/2026-12-25-notify-conviction-coercion-gates-non-numeric-defect.status` — create
- `docs/reports/2026-12-25-notify-channels-line-reports-unconfigured-commsgun-defect.md` — create
- `docs/reports/2026-12-25-notify-channels-line-reports-unconfigured-commsgun-defect.status` — create

**Reviewers**: none

**Codebase Evidence**:
- recon § Dependencies, "Docs naming notify as Node"; `.claude/skills/sdd-qa/reference/defect-filing.md` — report format.
- `services/xstockstrat-notify/docs/operations.md:21-23` tells the operator to check from inside the container; the distroless image has no shell.
- Defects verified in the Node source: `notifyServiceImpl.ts:255-291`, `:330-336`; `deploy/homelab/compose.yml:116-130`; `webhookWorker.ts:248-281`; `fanout.ts:68-76,92`; `emailProvider.ts:49`.

**TDD**: N/A (docs)

**Covers**: —

**Instructions**:
- NOTIFY-1, 3–17 re-cited to Go paths; NOTIFY-7's body fallback removed; NOTIFY-14/15's duplication notes dropped; NOTIFY-18 rewritten for the hub.
- `platform.feature`: the CHANGE and EXTEND rows of design.md § Business Rules Touched, with their provenance tags.
- One behavior note covering FR-10 (a)–(v); one report per defect with status `open`. The truncated-push hang and the `MarkAlertRead` visibility gap are noted there: the first is changed by FR-10(v), the second is already in the findings file.

**Verification**: `git grep -nE 'services/xstockstrat-notify/src' -- docs/patterns docs/runbooks docs/setup docs/context-constitution.md CLAUDE.md services packages .claude scripts/migration-assertions .gitleaks.toml ':!services/xstockstrat-config/migrations'` prints nothing, nor does `git grep -nE '[{][^}]*notify[^}]*[}]/src' -- docs/patterns .claude services ':!services/xstockstrat-config/migrations'`; every new `-defect.md` has a sibling `.status` holding `open`.

---

### Step 29 — test: Pre-merge live verification

**Status**: `done`
**Service**: `xstockstrat-notify`
**Files**:
- `docs/roadmap/features/395-notify-go-port/context.md` — modify

**Reviewers**: Service owner — `xstockstrat-notify` — Stream delivery guarantees, backpressure handling, alert deduplication

**Codebase Evidence**:
- design.md § Open Risks.

**TDD**: N/A (live checks)

**Covers**: AC-16, AC-21

**Instructions**:
- Before the merge, against the built binary: 90 s exit with no config service; a client pinging every 30 s for 3 minutes without GOAWAY; one database connection; shutdown with work in flight.
- The post-merge checks are not part of this step: they are the open threads in context.md (first build of the Dockerfile by `Deploy dev`, the homelab rollout, idle memory, one real push, commsgun over the tailnet).

**Verification**: COVERAGE (total ≥ 40%) and DBTEST on the final tree; context.md holds the command and the output of each live check.

---

## Deviation Log

### DEV-1 — Steps 11, 12: database tests are isolated per test

- Each `dbtest` creates its own database from `services/xstockstrat-notify/migrations` and drops it (`testutil/db.go`),
  instead of sharing one migrated database. So the job applies no migrations with the migrator image, runs `./...`
  without `-p 1`, and no later step has to extend its package list. D-46's truncation is not needed either.
- `pgxmock` is not used: real SQL runs in the `dbtest` suite and a two-line fake covers cancellation.
- `internal/testdata/alerts.go` is not created: no domain literal has a second consumer yet (C-13).
- `ListAlerts` sends its two queries as one `pgx.Batch` (D-8 said one acquired connection): same connection, same
  adjacency, one round trip, and no way to check a connection out.
- **Disposition**: accepted by the session; the behavior the decisions protect is unchanged.

### DEV-2 — Steps 18, 20: where the shared test code sits

- `internal/testdata/deliveries.go` and the `ci.yml` edit of Step 18 are not made: the fixtures have one consumer, and
  DEV-1 already runs `./...`. The doubles both worker suites use are in `internal/delivery/queue_helpers_test.go`.
- The Web Push receiver of the `webpush` suite moved to `internal/testutil/push.go`: the push suite decrypts with it too.
- The lookup suite uses a loopback listener instead of `bufconn`, so `NewAdmins` is tested with its real dial options.
- **Disposition**: accepted by the session; no assertion is dropped.

### DEV-3 — Step 23: where the wire comparison sits

- `wire_test.go` is in `internal/delivery`, not `internal/outbound`: it drives the real senders through the real transports, and
  `outbound` cannot import them. It covers the push channel too.
- `internal/delivery/{slack,sendgrid}.go` also change: the capture review showed that Node trims `SLACK_WEBHOOK_URL` and
  `SENDGRID_API_KEY` and Go did not. Go now trims them with the ECMAScript rule.
- **Disposition**: accepted by the session; no assertion is dropped.

### DEV-4 — Step 25 / Step 21: one production fix landed with the measurement

- `cmd/server/main.go`, `cmd/server/main_test.go`, `internal/testutil/tlsdb.go` and `internal/dbtls/handshake_test.go` changed: the boot
  log now names an untrusted database certificate, as the durable rule `@AC-2 @feature-266` requires. FR-10(b) states it.
- One measurement run per tier instead of three where the first was already above the line (the rule takes the highest).
- **Disposition**: accepted by the session; the tier decision cannot differ.

### DEV-5 — Step 28: files that differ from the list

- `docs/runbooks/ohlcv-lock-budget-tuning.md` is not changed: its sentence on notify is true for the Go service.
- `docs/sdd/business-rules/platform.feature`, `@AC-1 @feature-324`: the example service became identity, then config when identity's Go port (394) merged first.
- **Disposition**: accepted by the session.

### DEV-6 — FR-5 / FR-10: letter (w) added, and (l) extended, after an independent review

- The product spec had ruled out any lettered difference in the URL rule. This one is listed all the same, and the rule is bent knowingly:
  an exhaustive run (every code point in three positions, raw and as `xn--`; 6,671,883 hosts, Node 24.24.0) gave 379 hosts that only Go
  accepts and 413 that only Node accepts, all non-ASCII spellings; no accepted host was normalized differently.
- No bypass: the rule compares and dials the same normalized host, and Node accepts the `xn--` form of any host unchecked, so Go reaches no
  host that Node would not. Decoding and re-checking was tried and refused 3 million hosts that Node accepts.
- (l): the bounded wait at shutdown is D-25 and AC-21; it was missing from the list.
- Also from the review: `JoinMetadata` now validates the joined `x-user-id` text, as grpc-js does; before, `alice` + `bé` read as `alice`.
- **Disposition**: accepted by the session.

### DEV-7 — FR-10: letter (x) added after the staging rollout

- On Go a `StreamAlerts` stream closed by its client is counted in `rpc_server_duration_milliseconds` with code 1; Node recorded no such
  series. ledger `StreamEvents` and trading `StreamOrderUpdates` behave the same, and `packages/otel/alerts/alert-rules.yaml` excludes them.
- **Disposition**: accepted by the session. The list has 23 differences.
