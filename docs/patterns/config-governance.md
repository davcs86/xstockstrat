# Config Governance Rules

All runtime configuration is served by **xstockstrat-config** via `WatchConfig` streaming RPC (gRPC port 50060). config is gRPC-only.

## Rules (apply to every service)

1. **No hardcoded config values** in service source code. All env-specific values must be registered in the config service.
2. **Config key naming**: `<service-short-name>.<category>.<key>` — e.g., `indicators.sandbox.timeout_ms`
3. **All services subscribe to xstockstrat-config at startup** before accepting traffic, passing `environment` (and, where a per-user value is needed, an optional `user_id`) in the WatchConfig request. The `trading_mode` field is deprecated (feature 147) and ignored by the server.
4. **Config values are scoped** by two dimensions (feature 147): `environment` (`production`/`staging`) × `global`/per-user (`user_id`, NULL = global). A per-user value overrides the global value on both `GetConfig` and `WatchConfig`. Paper/live is **not** a config scope — the former `trading_mode` (`paper`/`live`/`all`) axis was removed, and the mode is a property of each broker account (chosen at registration, never changed); a deployment trades live only when the boot variable `LIVE_TRADING_ENABLED` is exactly `true`. The deprecated `ENVIRONMENT_DEV` maps to the `staging` scope. **Write authorization is scope-aware (PR #994):** a **global** write requires the ADMIN bit (or an authorized internal caller); a **per-user** write is **self-service** — only the owner (propagated `x-user-id` == target `user_id`) may write their own row, and an admin earns **no** override for another user's per-user row (admins reach globals + their own rows only). Secrets may be **per-user** too (feature 224 — an operator override of feature 147, which allowed global secrets only): an owner writes their own `is_secret` row under the same self-service gate.
5. **Config changes flow**: agent or webhook caller → config webhook handler → config service → WatchConfig stream → all subscribers.
6. **Secrets ARE stored in config now, encrypted at rest (feature 147 — reversing feature 076's
   ban, with explicit operator sign-off recorded in the feature's `context.md`).** Feature 076
   removed the earlier `secret.*` mechanism because it built no encryption, redaction, or resolver —
   values were plaintext, streamed to every `WatchConfig` subscriber, so a config-stored "secret"
   was never actually secret. Feature 147 built exactly those three guards and re-permitted secrets:
   a secret row (`is_secret=true`) stores AES-256-GCM ciphertext in a `value_encrypted BYTEA` column
   (master key: the `CONFIG_SECRETS_ENCRYPTION_KEY` env var, hex 32 bytes, same custody as
   `BROKER_ACCOUNTS_ENCRYPTION_KEY`; the config service fails to boot without it), `value_data`
   holds the literal `[redacted]` sentinel, and plaintext is **redacted at every read/broadcast
   edge** — `WatchConfig`/`GetConfig`/`ListKeys` and the config-ui/agent tools never expose it.
   Plaintext is returned only by the authenticated **`GetSecret`** RPC, which decrypts server-side
   and hands the value to an **allow-listed internal service caller** (the `x-internal-caller`
   metadata channel, mirroring feature 102). A grant may additionally require the caller's mTLS peer
   certificate to carry an exact DNS SAN (`peerSan`; the `ingest` grant requires
   `xstockstrat-ingest`, feature 224, the `marketdata` grant `xstockstrat-marketdata`, feature 254, and the
   `notify` grant — the exact key `commsgun.app_key` — `xstockstrat-notify`, feature 338). `GetSecret` resolves the **exact** scope named by
   `GetSecretRequest.user_id` (empty = the global row only; a `user_id` = only that user's row — never
   a cross-scope fallback, feature 224). `is_secret` is **row-authoritative on write** (read
   from the stored row, never trusted from the request), so an admin update can never land
   plaintext. The `secret.*` **name prefix is retired** — secret-ness is the `is_secret` flag alone,
   not a name convention. The non-secret *knobs* around a credential (`<source>.enabled`,
   `.base_url`, cache/quota settings) remain ordinary config keys.
7. **Default values** must be declared in each service's `CLAUDE.md` under "Config Keys".
8. **Config UI** at `http://localhost:3002` — manage config values by environment (`production`/`staging`) and global/per-user scope.

## Global Config Keys

| Key | Type | Default | Description |
|---|---|---|---|
| `platform.maintenance_mode` | bool | false | Halts all trading operations |
| `platform.trading_state` | string | ACTIVE | Richer halt state (`ACTIVE`/`REDUCE_ONLY`/`HALTED`), independent of `platform.maintenance_mode`; seeded per environment (one global row per environment since feature 147 collapsed the `trading_mode` axis) |

> **Not real config keys (2026-08-07 audit):** this table previously also listed
> `platform.ledger_endpoint`, `platform.config_endpoint`, `platform.otel.enabled`,
> `platform.otel.endpoint`, and `platform.otel.sample_rate`. None of the five is seeded in any
> `xstockstrat-config` DB migration, and no service reads any of them via `WatchConfig` — a repo-wide
> grep found zero call sites. Inter-service gRPC addresses use the `<SERVICE>_ENDPOINT` env var
> convention instead (`LEDGER_ENDPOINT`, `CONFIG_ENDPOINT` — see root CLAUDE.md § Environment
> Variable Naming Convention); a service also cannot fetch its own `config_endpoint` from the config
> service before it has connected to the config service, so that key was never buildable as
> described. OTel toggling is env-var-driven (`OTEL_ENABLED`, `OTEL_EXPORTER_OTLP_ENDPOINT`) per
> `docs/patterns/observability.md`. Rows removed rather than left aspirational; reintroduce only
> alongside the DB seed migration and the code that actually reads them.

## Registering a new config key

1. Add the key to the config service's seed data.
2. Declare it in the consuming service's `CLAUDE.md` under "Config Keys Consumed".
3. Approval: service owner + config team (see `docs/runbooks/approval-flow.md`).
4. Add a row to the "Per-Feature Registered Keys" log below.
5. Prove the key is read under its stored key — see "Wiring check" below.

## Wiring check (config key must be read under its stored key)

**The rule (features 295 and 296; C-05, CONFIG-9):** the stored key is namespace-relative; the FQN is display-only; every read key is seeded by a config migration. There is no unseeded "consumed-with-default" exception. A key is `<category>.<key>` under namespace `<service>`; write the reader's key relative to the namespace its watcher subscribes to; the gate reports a prefixed read of a seeded relative key as a blocking `prefixed-read` finding that cannot be baselined. `node scripts/check-config-wiring.mjs --doc-check` (CI `config-wiring`) fails if C-05, CONFIG-9 or this file loses the rule or regains the retired wording.

The consumer `CLAUDE.md` banners state the same rule and `scripts/config-wiring.json` is the machine-readable truth; `--doc-check` also scans the root `CLAUDE.md`, the config-rollout runbook and every `services/*/CLAUDE.md` for the retired wording. The baseline holds no `prefixed-read` entry: the kind is not baselinable, so a leftover entry is a schema error (exit 2).

The stored key (the `key` column a config migration inserts, which a reader sees as
`values[row.key]`) must equal the reader's string **verbatim** — the check never normalizes bare
vs dotted forms. `node scripts/check-config-wiring.mjs` (feature 278) joins the migration-derived
stored set against the Go/Python/TypeScript reader literals and prints `file:key:kind[:env]` lines:

| Kind | Meaning |
|---|---|
| `seeded-unread` | Seeded, but no reader reads it under any form (dead seed) |
| `prefixed-read` | A reader spells the `<namespace>.` prefixed form of a seeded relative key; blocking and not baselinable (one finding per namespace/key) |
| `read-unseeded` | Read, but never seeded; `:env` lists the environments that lack it when it is seeded in only some |
| `dynamic-read` | The reader builds the key at runtime, so it cannot be joined; enumerate its keys in `registry.dynamic` |

A config migration statement the parser cannot model also fails closed as `unmodelled-rewrite`
(allow-listed only by file + statement hash in `registry.rewriteAllow`).

- **Step time vs `--final`.** `/sdd-execute` runs the step-time mode after each step's Verification
  (`--declared-from <product-spec.md>`, `--declared-migration`, or `--keys`): only findings for the
  feature's declared keys block, and a missing leg (seed or reader not written yet) is `PENDING`.
  `--final` runs once before `code-completed` / the integration PR and in the CI `config-wiring`
  job, and fails on every finding not in the baseline.
- **Baseline.** Known findings live in `findings` of `scripts/config-wiring.json`. Every entry needs
  an `owner`, and entries may only **shrink**: an entry the check no longer produces must be removed
  (`STALE`), and a new finding cannot be baselined. `policy.envReadUnseeded` (`reported`) keeps
  env-scoped `read-unseeded` non-blocking until a production environment exists.
- **Runtime-created keys** (`SetConfig create_key=true`, config-ui) are invisible to the migration
  set and show as `read-unseeded` by design; the remedy is to seed them in a config migration.
- **Secrets** (`is_secret=true`) are excluded from the join, and the check never prints a value.

## Registering a new vendor credential (an encrypted secret config row)

Since feature 147 a vendor API key/secret **is** a config key — a secret row (`is_secret=true`)
whose value is AES-256-GCM ciphertext in `value_encrypted`, redacted at every read edge and
resolvable only via the `GetSecret` RPC (Rule 6 above). The wiring path is now:

1. **Seed the secret row** in `xstockstrat-config` with **NULL ciphertext** (`is_secret=true`,
   scope: global, per environment). The row exists but carries no value until an operator sets it.
2. **Set the real value post-deploy** through the normal config **write path** (config-ui / the
   admin-gated `SetConfig`), which encrypts it under `CONFIG_SECRETS_ENCRYPTION_KEY`. Never commit
   the plaintext.
3. **Grant the consuming service read access** by adding an `x-internal-caller` allow-list entry to
   `SECRET_CALLER_ALLOWLIST` in `services/xstockstrat-config/src/grpc/authz.ts` (caller → the
   specific secret keys it may decrypt).
4. **Resolve it in the consuming service** at startup via `GetSecret` (sending
   `x-internal-caller: <service>`), not from an env var.

The one bootstrap env var this depends on is **`CONFIG_SECRETS_ENCRYPTION_KEY`** (hex 32 bytes) on
the config service — without it the config service will not boot. Approval: service owner + Security
(per `docs/runbooks/reviewer-registry.md`'s Security role — encryption at rest, redaction at every
edge, `GetSecret` allow-list, `is_secret` row-authoritative on write).

> **Historical:** before feature 147, a vendor credential was a DO App Platform `type: SECRET` env
> var wired through the deploy pipeline (an 8-file checklist in
> `docs/runbooks/add-data-source.md`). Feature 076 had banned config-stored secrets entirely because
> no encryption/redaction/resolver existed. That is no longer the current path — the four vendor
> credentials (`marketdata.alpaca.api_key`, `marketdata.alpaca.api_secret`, `marketdata.fmp.api_key`,
> `marketdata.finnhub.api_key`) moved into encrypted config in feature 147 and their env vars were
> removed.

## Author-sentinel conventions

`SetConfigRequest.author` is deprecated and ignored (feature 241). `xstockstrat-config` sets an audit
row's `changed_by` from the request's propagated identity: a human write is credited to its
`x-user-id`; an automated write is credited to the `callerID` of the `INTERNAL_CALLER_ALLOWLIST`
grant that authorized it (`services/xstockstrat-config/src/grpc/authz.ts`; the list is empty, so no
automated write is authorized today) and also carries `caller_identity IS NOT NULL` — the column
that tells "an operator clicked Save" apart from "an automated process wrote this" (fails.md
2026-07-01). A write with neither is rejected `INVALID_ARGUMENT`.

| `changed_by` / sentinel | Service | Writer |
|---|---|---|
| `trading-reconciliation-poller` | none (audit history only) | No writer: the poller's escalation of `platform.trading_state` and its grant are removed (feature 390), and `INTERNAL_CALLER_ALLOWLIST` is empty. Existing audit rows keep this `changed_by` (`caller_identity` set); rows from before feature 241 keep the free-text `system:reconciliation-poller`, so the `/config-ui` audit "By" column shows both spellings |
| `system` | `xstockstrat-indicators` | Not a config write: the `Formula.author` ownership sentinel on the seeded fundamentals-scoring formula, set from the module's `AUTHOR` constant (`app/formulas/fundamentals_value_quality.py`), never from a request body |
| `system:config-migration-<NNN>` | `xstockstrat-config` (SQL migration) | A config migration's raw-SQL data write sets `updated_by` to this sentinel and `caller_identity` to NULL (not a SetConfig write); first used by 031 (feature 243) |
| `system:config-migration-feature-<slug>` | `xstockstrat-config` (SQL migration) | A number-free actor sentinel for a config migration whose content must not carry its number, so a merge-time renumber renames files only; first used by feature 305 |
| `system:config-migration-feature-330` | `xstockstrat-config` (SQL migration) | Feature 330's guarded reseed of `analysis` / `opportunity.live_enrich_ttl_seconds` (`*_analysis_live_enrich_ttl_reseed`): set only on the global rows whose value it moved `10 → 20`, with `caller_identity` NULL. Its down reverts only rows still carrying it, so an operator `SetConfig` (which rewrites `updated_by`) is never reverted |
| `system:config-heal-mcp-credential-sweep` | operator SQL (`scripts/config-heal/mcp-credential-orphan-sweep.sql`) | Not a SetConfig write: the operator orphan sweep's `config_audit.changed_by` for each deleted per-user `ingest` / `mcp_credential.*` secret (`new_value` NULL, `old_value` the `[redacted]` sentinel, `caller_identity` NULL); feature 328 |
| `operator:manage-users` | operator CLI (`scripts/manage-users.py set-auth-mode`) | Not a SetConfig write: the raw-SQL update of the global `identity` / `auth.mode` row for one environment sets `updated_by` to this sentinel, `update_reason` to `--reason` and `caller_identity` to NULL, then always sends `pg_notify('config_changed', …)`; feature 345 |
| `system:config-migration-feature-fix-mcp-deadline-budget` | `xstockstrat-config` (SQL migration) | Feature 314's `*_mcp_deadline_budget`: the seed rows of `agent` / `extract.call_budget_seconds`, and the global `agent` / `opportunities.read_timeout_seconds` rows it clamped to `44`, with `caller_identity` NULL. Its down deletes only seed rows still carrying it and still holding `35`; the clamp is forward-only |

## Per-Feature Registered Keys

Append-only log — one entry per feature that registered new keys. Newest first. Don't edit past entries; superseding a key's behavior gets a new entry, not a rewrite of the old one.

Stored keys are namespace-relative from migration `044` (feature 296): the key names in the entries below are the stored (relative) key under the entry's namespace unless an entry says otherwise; older entries that print the prefixed spelling describe the reader's string at the time.

### feature 390 — live-paper-any-environment (`xstockstrat-config` / `xstockstrat-trading`)

Two `trading` keys are **retired** and one is **seeded**. Paper or live is a property of each broker
account, so `broker.paper` has no reader: config migration `066_trading_account_mode_keys` deletes its
rows (every environment and `user_id`). A failed broker read blocks only its own account, so
`reconciliation.systemic_threshold_pct` has no reader: `067_trading_reconciliation_unreachable_ticks`
deletes its rows and seeds `reconciliation.unreachable_ticks` at its code default (staging +
production, global, int `10`, relative key), with the number-free actor sentinel
`system:config-migration-feature-390`. This entry supersedes the `broker.paper` part of the
feature-321 entry, the `systemic_threshold_pct` row and the platform-wide escalation of the
feature-102 entry, and the feature-147 entry's statement that the environment decides paper or live;
those entries stay unedited. The live-trading switch `LIVE_TRADING_ENABLED` is a boot environment
variable, never a config key. Approval: owner + config team.

| Namespace | Key | Type | Default | Reader | Notes |
|---|---|---|---|---|---|
| `trading` | `reconciliation.unreachable_ticks` | int | `10` | `internal/service/trading.go:reconcileOnce` | Consecutive reconciliation ticks with a failed broker read before new and replaced orders on that account are refused. Read live; the effective value is at least `1 + reconciliation.grace_ticks`. |
| `trading` | `broker.paper` | — | retired | none | Deleted by `066`. |
| `trading` | `reconciliation.systemic_threshold_pct` | — | retired | none | Deleted by `067`. |

### feature 386 — indicators-warm-sandbox-pool (`xstockstrat-config` / `xstockstrat-indicators`)

The opt-in switch of the warm sandbox pool. The key is **seeded** at its code default (staging +
production, global, bool `false`, relative key, insert-if-absent) by config migration
`065_indicators_sandbox_warm_pool_key`, with the number-free actor sentinel
`system:config-migration-feature-indicators-warm-sandbox-pool`; the down deletes only a global row that
still carries that sentinel and still holds `false`. It is a bool, so there is no
`SCALAR_BOUNDS_REGISTRY` entry, and no `scripts/config-wiring.json` edit (`watcher.py:self` is already
mapped). Rollout gate: enable on staging first, then compare the 24 h before/after p50 of
`queue_wait + duration`; the operator reviews before production if p50 does not halve at a warm share of
at least 50 %. Approval: owner + config team.

| Namespace | Key | Type | Default | Reader | Bounds | Notes |
|---|---|---|---|---|---|---|
| `indicators` | `sandbox.warm_pool_enabled` | bool | `false` | `app/config/watcher.py:ConfigWatcher.sandbox_warm_pool_enabled` | — | Read with `is True`; anything else (missing row, a non-bool) keeps every call cold. |

### feature 369 — strategy-eval-projection (`xstockstrat-config` / `xstockstrat-analysis`)

The kill switch of strategy evaluation on the analysis job graph and the source of the two readiness
RPCs. Both keys are **seeded** at their code default (staging + production, global, insert-if-absent) by
config migration `analysis_evaluation_keys`, with the number-free actor sentinel
`system:config-migration-feature-strategy-eval-projection`; the down deletes only a global row that still
carries that sentinel and still holds its seeded value, so a value an operator has changed survives a
rollback. Neither key is numeric, so there is no `SCALAR_BOUNDS_REGISTRY` entry. The existing
`registry.receivers` entries for `job_graph.py` and `servicer.py` attribute the reads; no `findings` entry.
Approval: owner + config team.

| Namespace | Key | Type | Default | Reader | Bounds | Notes |
|---|---|---|---|---|---|---|
| `analysis` | `pipeline.evaluation_enabled` | bool | `true` | `app/engine/job_graph.py:JobGraphSettings.evaluation_enabled` | — | Kill switch: when `false` no evaluation run, job, result, outbox, closing row or parity report is created; a missing row reads `true`. |
| `analysis` | `projection.read_source` | string | `legacy` | `app/handlers/servicer.py:AnalysisServicer._read_source` | — | `legacy` or `projection`; any other value reads `legacy`. Read by `EvaluateReadiness` and `GetWatchlistReadiness` only, never `ListOpportunities`. |

### feature 368 — symbol-data-stage (`xstockstrat-config` / `xstockstrat-analysis` / `xstockstrat-marketdata`)

The two tunables of the daily data stage on the analysis job graph. Both keys are **seeded** at their code
default (staging + production, global, insert-if-absent) by config migration `analysis_data_stage_keys`,
with the number-free actor sentinel `system:config-migration-feature-symbol-data-stage`; the down deletes
only a global row that still carries that sentinel and still holds its seeded value, so a value an operator
has changed survives a rollback. The int key has a full-dotted `SCALAR_BOUNDS_REGISTRY` entry in
`xstockstrat-config` (`configServiceImpl.ts`), is read via `int_positive` and is then clamped to the same
bounds on read, with one WARN per distinct clamped value. The existing `registry.receivers` entries for
`job_graph.py` attribute the reads; no `findings` entry.

The same migration changes the seeded default of `marketdata.fundamentals.snapshot_source` from `vendor` to
`edgar` (FR-7): it updates `default_value` and rewrites the description (guarded on the exact old text, so
an operator-edited description survives) and writes one `config.config_audit` row per updated row. No
stored `value_data` changes and no notify fires, so an environment storing `vendor` keeps serving vendor
until an operator sets `edgar`. The down restores `vendor` and the old description.
Approval: owner + config team.

| Namespace | Key | Type | Default | Reader | Bounds | Notes |
|---|---|---|---|---|---|---|
| `analysis` | `pipeline.data_stage_enabled` | bool | `true` | `app/engine/job_graph.py:JobGraphSettings.data_stage_enabled` | — | Kill switch: when `false` no run, pass or job is created; jobs already created run to completion. |
| `analysis` | `pipeline.data_stage_delay_minutes` | int | `30` | `app/engine/job_graph.py:JobGraphSettings.data_stage_delay_minutes` | `[5,360]` | Minutes after the 16:00 New York close before the run of a session starts; read only by the data-stage ensure and frozen on the run row. |
| `marketdata` | `fundamentals.snapshot_source` | string | `edgar` (was `vendor`) | `internal/service/marketdata_service.go:snapshotSource` | — | Seeded default and description changed; stored values untouched. |

### feature 367 — pipeline-job-graph (`xstockstrat-config` / `xstockstrat-analysis`)

The tunables of the pipeline job graph in analysis (a Postgres-backed job table with fenced leases,
classified retries, park-and-wake dependencies and a daily retention prune). Six keys, each **seeded** at
its code default (staging + production, global, insert-if-absent) by config migration
`analysis_pipeline_keys`, with the number-free actor sentinel
`system:config-migration-feature-pipeline-job-graph`; the down deletes only a global row that still carries
that sentinel and still holds its seeded value, so a value an operator has changed survives a rollback. The
five int keys have full-dotted `SCALAR_BOUNDS_REGISTRY` entries in `xstockstrat-config`
(`configServiceImpl.ts`), are read via `int_positive` and are then clamped to the same bounds on read, with
one WARN per distinct clamped value. Every key is read fresh at each use. Two `registry.receivers` entries
(`job_graph.py:int_positive`, `job_graph.py:self._cfg`) attribute the reads; no `findings` entry.
Approval: owner + config team.

| Namespace | Key | Type | Default | Reader | Bounds | Notes |
|---|---|---|---|---|---|---|
| `analysis` | `pipeline.worker_enabled` | bool | `true` | `app/engine/job_graph.py:JobGraphSettings.worker_enabled` | — | Kill switch: when `false` no job is claimed, the daily prune job is not enqueued and expired leases are not reaped; running jobs finish. |
| `analysis` | `pipeline.worker_concurrency` | int | `4` | `app/engine/job_graph.py:JobGraphSettings.worker_concurrency` | `[1,16]` | Jobs one instance runs at once. |
| `analysis` | `pipeline.poll_interval_ms` | int | `1000` | `app/engine/job_graph.py:JobGraphSettings.poll_interval_ms` | `[200,5000]` | Delay between claim polls while work flows; idle polling backs off to `max(poll_interval_ms, 5000)` ms. |
| `analysis` | `pipeline.lease_seconds` | int | `60` | `app/engine/job_graph.py:JobGraphSettings.lease_seconds` | `[45,600]` | Lease length without a heartbeat (heartbeat period fixed at 7.5 s). |
| `analysis` | `pipeline.max_attempts` | int | `5` | `app/engine/job_graph.py:JobGraphSettings.max_attempts` | `[2,20]` | Attempts before a job ends `dead`. |
| `analysis` | `pipeline.retention_days` | int | `7` | `app/engine/job_graph.py:JobGraphSettings.retention_days` | `[1,90]` | Age at which `succeeded` jobs are pruned; `failed`, `dead` and `blocked` jobs are kept `max(30, retention_days)` days. |

### feature 345 — authelia-sso (`xstockstrat-config` / `xstockstrat-identity` / `xstockstrat-ui` / `xstockstrat-agent`)

OIDC single sign-on for the web UI and the MCP agent, switched per deployment by `identity` / `auth.mode`. Config
migration `*_authelia_sso_keys` seeds 18 global rows (staging + production; insert-if-absent, no notify because each
seed equals the code default), actor sentinel `system:config-migration-feature-authelia-sso`; the down deletes only
rows still carrying it and the seed value (the secret row only while its ciphertext is NULL). `auth.mode` is written by
`manage-users.py set-auth-mode` (sentinel `operator:manage-users`, above). New `SECRET_CALLER_ALLOWLIST` grant: `ui` →
`ui` / `oidc.client_secret`, peer SAN `xstockstrat-ui`. Every read is global (no `user_id`). Lifecycle →
`docs/runbooks/authelia-sso-cutover.md`. Approval: owner + config team; DBA + config owner for the migration.

| Namespace | Key | Type | Default | Reader | Live mechanism |
|---|---|---|---|---|---|
| `identity` | `auth.mode` | string | `local` | identity `internal/config/config.go` `AuthMode`; UI `src/lib/oidcConfig.ts` `loadAuthMode`; agent `app/sso_mode.py` `current_auth_mode` | identity and agent: `WatchConfig` (identity re-parses on every update); UI: `GetConfig` per request. Not `local`/`both`/`oidc` → `local` + WARN `auth_mode_invalid` once per value |
| `ui` | `oidc.issuer` | string | `""` | UI `loadOidcConfig` | `GetConfig` per request |
| `ui` | `oidc.client_id` | string | `""` | UI `loadOidcConfig` | `GetConfig` per request |
| `ui` | `oidc.client_secret` | secret (`is_secret`, NULL ciphertext) | unset (`found=false`) | UI `loadOidcClientSecret` (`GetSecret`, `x-internal-caller: ui`) | `GetSecret` per request |
| `ui` | `oidc.mcp_client_id`, `oidc.mcp_client_id_readonly`, `oidc.mcp_client_id_claude_code`, `oidc.mcp_client_id_claude_code_readonly` | string | `""` | UI `loadOidcConfig` (`/accounts/authorized-apps` in `oidc`; empty hides the line) | `GetConfig` per request |
| `agent` | `oidc.issuer` | string | `""` | agent `app/sso_mode.py` `agent_issuer`; UI `loadAgentIssuer` | agent: `WatchConfig`; UI: `GetConfig` per request |

### feature 314 — fix-mcp-deadline-budget (`xstockstrat-config` / `xstockstrat-agent`)

Keeps every agent tool call under the MCP client's 60 s timeout and enforces the PLAT-13 cross-hop deadline
ordering at the write edge. Approval: owner + config team; DBA + config owner for the migration.

- **New key** `agent` / `extract.call_budget_seconds` (table below): the whole-call budget for the URL fetches of
  one `extract_email_content` / `extract_website_content` call, entered after `_get_source` and the
  attachments. auth 10 + source lookup 10 + budget ≤ 55 s. Read live from the config snapshot on every call, so
  a change applies without a restart. Seeded `35` (staging + production, global, `float`,
  `ON CONFLICT DO NOTHING`) by the config migration `*_mcp_deadline_budget`.
- **Ceiling change**: `agent` / `opportunities.read_timeout_seconds` is SetConfig-bounded `[30,44]` (ceiling
  lowered from 55), so auth 10 + policy read 3 + value ≤ 57 s. The feature-227 row below carries the new bounds.
- **`CROSS_KEY_ORDERING`** (`configServiceImpl.ts`) — two rows, strict `>` (prevents inversion only, no margin):
  - `portfolio.marketdata.quote_timeout_ms` > max(`marketdata.quotes.batch_timeout_ms`, `marketdata.quotes.mark_timeout_ms`);
  - `analysis.opportunity.live_enrich_timeout_ms` > `marketdata.price.batch_timeout_ms`.

  Global writes only, compared with the global siblings in the same environment; per-user writes skip it
  (every reader watches global config). It runs after authz and the per-key bounds, before the existence gate.
  An absent or non-numeric sibling skips that comparison with a key-only WARN. A violation is code 3 with no
  write; the message names both keys and the stored value, and its remedy leads with "raise the greater key"
  (it offers "lower the lesser key" only when exactly one lesser key violates). The rule is not visible in
  `ListKeys` / config-ui. Write order → `docs/runbooks/config-rollout.md` § Step 3.
- **Migration `*_mcp_deadline_budget`**: one statement — the seed above; a clamp of global, non-secret
  `opportunities.read_timeout_seconds` rows whose value is a plain decimal above `44` down to `44`
  (`CASE`-guarded cast; non-matching spellings and per-user rows are left as stored); and a `pg_notify`
  over the distinct touched (namespace, environment) pairs. Actor sentinel
  `system:config-migration-feature-fix-mcp-deadline-budget`, `caller_identity` NULL. The down deletes only the
  sentinel seed rows still holding `35` and notifies; it never reverses the clamp.

| Namespace | Key | Type | Default | Reader | Bounds | Notes |
|---|---|---|---|---|---|---|
| `agent` | `extract.call_budget_seconds` | float | `35` | `app/tools.py:_extract_call_budget_s` (via `_agent_policy`) | `[5,35]` | Non-finite or `≤ 0` → `35`. On expiry `extract_email_content` returns a `PARTIAL` result and `extract_website_content` raises `DEADLINE_EXCEEDED` (`docs/runbooks/mcp-tools.md`). |

### feature 317 — fix-marketdata-miss-path-noise (`xstockstrat-marketdata` / `xstockstrat-config`)

The window of marketdata's `GetBars` miss back-off: after an implicit first-page miss whose live fetch came
back empty (no error, ctx live), that `(symbol,timeframe)` is not live-fetched again for this many ms, and
later empty refetches log at Debug instead of WARN. The key has a full-dotted `SCALAR_BOUNDS_REGISTRY` entry
in `xstockstrat-config` (`configServiceImpl.ts`) and is **seeded** `1800000` (staging + production, global,
stored as `int`, insert-if-absent) by config migration `marketdata_bars_miss_backoff`, with the number-free
actor sentinel `system:config-migration-feature-fix-marketdata-miss-path-noise`; the down deletes only a
global row that still carries that sentinel and still holds `1800000`, so a value an operator has changed
survives a rollback. No `scripts/config-wiring.json` baseline entry; one `registry.receivers` entry
`bars_miss.go:cfg` attributes the reader. Approval: owner + config team.

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `marketdata.bars.miss_backoff_ms` | int | `1800000` | `[0,21600000]`; never clamped on read | Reader `resolveBarsMissBackoff` (`bars_miss.go`), read live on each implicit first-page miss; `<= 0` disables the back-off and clears its state. |

### feature 321 — fix-trading-config-plumbing (`xstockstrat-trading` / `xstockstrat-config`)

No new key name; two existing `trading` keys change meaning. `broker.timeout_ms` now also bounds every
signed IBKR request, read live (the IBKR handshake keeps its own `ibkr.handshake_timeout_ms` bound). The
order-intent stale-threshold floor is the 10 s `IBKRDefaultHandshakeTimeout`; this supersedes the
`IBKRRequestTimeout` wording of the feature-249 and feature-101 entries, which stay unedited.
`broker.paper` is **seeded** per environment (staging `true`, production `false`, global, stored as
`bool`, insert-if-absent) by config migration `trading_broker_paper_per_environment`, with the
number-free actor sentinel `system:config-migration-feature-321`; its sole reader is
`environmentIsPaper`, which falls back to `APPLICATION_ENV` (paper unless `production`) when no row
exists, so `TRADING_MODE` no longer decides trading's paper/live. The `scripts/config-wiring.json`
baseline is empty. Approval: DBA + config owner + trading owner.

| Namespace | Key | Type | Default | Reader | Notes |
|---|---|---|---|---|---|
| `trading` | `broker.timeout_ms` | int | `5000` | `internal/service/trading.go:brokerCallTimeout` | Seeded by `041` (unchanged). Deadline of each Alpaca request and each signed IBKR request; re-read before every request. |
| `trading` | `broker.paper` | bool | staging `true`, production `false` (no row: paper unless `APPLICATION_ENV=production`) | `internal/service/trading.go:environmentIsPaper` | Seeded per environment. Changing it does not re-route already-registered broker accounts. |

### feature 366 — opportunity-live-only-rotation (`xstockstrat-config` / `xstockstrat-analysis`)

The cycle bound of the live-only opportunity rotation: each compute evaluates the next
`opportunity.max_live_only_symbols_per_compute` symbols of the non-held live-only pool after a persisted
cursor, and a full rotation should finish within this many days. When it cannot at the configured chunk
limit, the chunk limit wins and the shortfall is logged. Fresh live-only rows are stamped
`valid_until = computed_at + this many days` (no 168h cap), and a carried live-only row aged `>=` this many
days is dropped. The key has a full-dotted `SCALAR_BOUNDS_REGISTRY` entry in `xstockstrat-config`
(`configServiceImpl.ts`) and is **seeded** `3` (staging + production, global, stored as `int`,
insert-if-absent) by config migration `analysis_live_only_cycle_max_days`, with the number-free actor
sentinel `system:config-migration-feature-opportunity-live-only-rotation`; the down deletes only a global
row that still carries that sentinel and still holds `3`, so a value an operator has changed survives a
rollback. This entry also supersedes the meaning of `opportunity.max_live_only_symbols_per_compute` in the
feature-131 and feature-184 entries: it is now the per-compute chunk limit of the rotation, not a
conviction-ranked truncation (C-16 CHANGE of 131 @AC-8, operator-signed 2026-11-26). Approval: owner +
config team.

| Namespace | Key | Type | Default | Reader | Bounds | Notes |
|---|---|---|---|---|---|---|
| `analysis` | `opportunity.live_only_cycle_max_days` | int | `3` | `app/handlers/servicer.py:_live_only_cycle_days` | `[1,30]` | Seeded `056`. Read via `int_positive`, so a stored `≤ 0` reads as `3`. Re-read at each compute and heal, so a change applies on the next compute without a restart. |

### feature 330 — fix-live-enrich-ttl-seed (`xstockstrat-config` / `xstockstrat-analysis`)

No key is added. Config migration `*_analysis_live_enrich_ttl_reseed` moves the stored value of the global
staging/production rows from the 028 seed `10` to `20`, and only where the row still holds `10`: operator
values are kept, and per-user rows are untouched. It rewrites the stale "live-quote/sparkline memo"
description and writes no `default_value` (already `20` via `041`). It notifies `config_changed`, so
analysis picks the value up without a restart. This entry supersedes the feature-184 row (default `10`), the
feature-177 row ("seeded `10`") and the feature-227 note ("migration `028` seeds `10`"). Approval: DBA +
config owner.

| Namespace | Key | Type | Default | Reader | Notes |
|---|---|---|---|---|---|
| `analysis` | `opportunity.live_enrich_ttl_seconds` | int | `20` | `app/handlers/servicer.py:_enrich_opportunities_live` | Seeded `20` (was `10`). Keep above the 15s `ListOpportunities` UI poll. `0` disables the memo. Unbounded. |

### feature 352 — delisted-symbol-handling (`xstockstrat-marketdata` / `xstockstrat-config`)

The confirmation window of marketdata's delisted-symbol detection: the number of trading days a watchlist
symbol must stay unservable in every successful asset-set load before it is flagged delisted (the first
unservable day counts as day 1). The key has a full-dotted `SCALAR_BOUNDS_REGISTRY` entry in
`xstockstrat-config` (`configServiceImpl.ts`) and is **seeded** `5` (staging + production, global, stored as
`int`, insert-if-absent) by config migration `marketdata_delisting_confirmation_days`, with the number-free
actor sentinel `system:config-migration-feature-delisted-symbol-handling`; the down deletes only a global row
that still carries that sentinel and still holds `5`, so a value an operator has changed survives a rollback.
No `scripts/config-wiring.json` baseline entry. Approval: owner + config team.

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `marketdata.assets.delisting_confirmation_trading_days` | int | `5` | `[1,30]`; read clamp unset or `≤ 0` → `5`, `> 30` → `30` | Reader `resolveDelistingConfirmationDays` (`asset_servability.go`); re-read at each successful asset-set load, so a change applies on the next load without a restart. |

### feature 347 — alpaca-adaptive-rate-limit (`xstockstrat-marketdata` / `xstockstrat-trading` / `xstockstrat-config`)

Two kill switches for adaptive Alpaca pacing: each service's Alpaca REST client paces itself from the
`X-RateLimit-Limit` / `Remaining` / `Reset` response headers and retries an HTTP 429; `false` restores the
pre-feature single attempt. Both keys are **seeded** `true` (staging + production, global, non-secret,
insert-if-absent) by config migration `052_alpaca_adaptive_rate_limit_keys`, with the number-free actor
sentinel `system:config-migration-feature-alpaca-adaptive-rate-limit`; the down deletes only a global row
that still carries that sentinel and still holds `true`, so a switch an operator has turned off survives a
rollback. The same migration rewords the description of `marketdata` / `backfill.rate_limit_rps` (now a
ceiling over the adaptive rate), guarded on the exact old text so an operator-edited description is left
alone; the down swaps it back under the mirror guard. No `SCALAR_BOUNDS_REGISTRY` entry (both are bool). No
`scripts/config-wiring.json` baseline entry remains (the two temporary `read-unseeded` entries were removed
with the seed). The pacing constants are fixed invariants in code, not keys (each service's `CLAUDE.md`).
Approval: owner + config team.

| Namespace | Key | Type | Default | Reader | Notes |
|---|---|---|---|---|---|
| `marketdata` | `alpaca.adaptive_rate_limit_enabled` | bool | `true` | `cmd/server/main.go:alpacaAdaptiveRateLimit` | Explicit-true code default. Read live on every Alpaca request. Off = static `backfill.rate_limit_rps` limiter only; a 429 goes to the caller. |
| `trading` | `broker.adaptive_rate_limit_enabled` | bool | `true` | `internal/service/trading.go:(*TradingService).alpacaRateLimitBudget` | Explicit-true code default. Read live on every Alpaca request. Off = one unpaced attempt per broker call. Alpaca only; the loop bounds and the cancel reorder do not depend on it. |

### feature 343 — backtest-inline-backfill (`xstockstrat-ingest`)

Caps the range a non-admin may request through ingest's self-serve `TriggerBackfill` envelope. The key is
**seeded** (staging + production, global, non-secret, insert-if-absent) by config migration
`051_ingest_backfill_self_serve_keys`; its down deletes only the global rows the migration wrote that still
hold the seeded value. No `SCALAR_BOUNDS_REGISTRY` entries were added — the bound below is reader-side only.
No `scripts/config-wiring.json` baseline entry. `backfill.max_concurrent_jobs` keeps its default and seed of
3; the homelab alone sets 8 through `SetConfig` (see `docs/runbooks/config-rollout.md`). Approval: owner +
config team.

| Namespace | Key | Type | Default | Reader | Notes |
|---|---|---|---|---|---|
| `ingest` | `backfill.self_serve_max_range_days` | int | `730` | `app/config/watcher.py:backfill_self_serve_max_range_days` | `≤ 0` → `730`. Read on every non-admin `TriggerBackfill`. |

### feature 341 — fix-indicator-pane-warmup (`xstockstrat-ui` / `xstockstrat-config`)

Sets how many bars of history the `/trader` symbol page fetches for its indicator panes (it draws the
latest 200). The key is **seeded** (staging + production, global, non-secret, insert-if-absent) at `200`
by config migration `050_ui_chart_history_bars`, with the number-free actor sentinel
`system:config-migration-feature-fix-indicator-pane-warmup`; the down deletes only a global row that still
carries that sentinel and still holds `200`, so a row an admin has set survives a rollback. Write bound
`SCALAR_BOUNDS_REGISTRY['ui.chart.indicator_history_bars']` = [200, 1000]. Read one-shot (no
`WatchConfig`) through `/trader/api` (`traderConfigClient.getConfig({ namespace: 'ui' })`, `traderBff.ts`
forward). Per deployment: `200` on DigitalOcean (staging and production share one database); `1000` on the
homelab `staging` row only, set by `set_config` after the gate in `docs/runbooks/ohlcv-lock-budget-tuning.md`
§ Homelab deep indicator history passes. No `scripts/config-wiring.json` baseline entry remains. Approval:
owner + config team.

| Namespace | Key | Type | Default | Reader | Notes |
|---|---|---|---|---|---|
| `ui` | `chart.indicator_history_bars` | int | `200` | `src/lib/indicatorChart.ts:readHistoryBars` | `intVal` only, clamped to [200, 1000]; absent, wrong type, error or timeout → `200`. Read once per page load (`staleTime: Infinity`), so an open tab keeps the depth it read. |

### feature 338 — notify-commsgun-channel (`xstockstrat-notify` / `xstockstrat-config`)

Selects the provider of notify's alert email (SendGrid or the homelab commsgun hub) and bounds commsgun
delivery. The eight plain keys are **seeded** (staging + production, global, insert-if-absent) by config
migration `049_notify_commsgun_channel_keys`; the ninth, `commsgun.app_key`, is seeded by the same migration
as a **value-less secret row** (`is_secret`, NULL ciphertext) so config-ui lists it and an admin can set it
per environment. The down deletes only global rows the migration wrote that still hold the seeded value, and
the secret row only while its ciphertext is still NULL — a key that has been set is never deleted.
`commsgun.app_id` is seeded per environment, not at its code default (one subscriber app per environment).
`GetSecret` grant: caller `notify`, exact key, peer SAN `xstockstrat-notify`. No `SCALAR_BOUNDS_REGISTRY`
entries were added — the bounds below are reader-side only. No `scripts/config-wiring.json` baseline entry
remains. Approval: owner + config team; Security for the secret row and the grant.

| Namespace | Key | Type | Default | Reader | Notes |
|---|---|---|---|---|---|
| `notify` | `fanout.email_provider` | string | `auto` | `src/fanout/emailProvider.ts:emailMode` | `auto` \| `commsgun` \| `sendgrid`; any other value reads as `auto`. Read at dispatch and on every worker tick. |
| `notify` | `commsgun.enqueue_url` | string | `''` | `src/fanout/emailProvider.ts:commsgunSettings` | Full HTTPS URL. Empty = commsgun not addressable. |
| `notify` | `commsgun.app_id` | string | `''` | `src/fanout/emailProvider.ts:commsgunSettings` | Seeded `xstockstrat` (production) / `xstockstrat-staging` (staging). Read per attempt. |
| `notify` | `commsgun.to_email` | string | `''` | `src/fanout/emailProvider.ts:commsgunSettings` | Recipient; a queued row keeps the one it was queued with. |
| `notify` | `commsgun.app_key` | string (secret) | — | `src/services/commsgunSecret.ts:resolveCommsgunAppKey` | Resolved through `GetSecret` at boot and when the snapshot `version` changes; never read from the snapshot. Unset = not ready. |
| `notify` | `commsgun.max_attempts` | int | `8` | `src/fanout/commsgunWorker.ts:CommsgunWorker` | `≤ 0` → `8`. Read per attempt. |
| `notify` | `commsgun.backoff_base_seconds` | int | `30` | `src/fanout/commsgunWorker.ts:CommsgunWorker` | `≤ 0` → `30`. Wait after failed attempt *n* is `min(max(base·2^(n−1), Retry-After), max)`. |
| `notify` | `commsgun.backoff_max_seconds` | int | `3600` | `src/fanout/commsgunWorker.ts:CommsgunWorker` | `≤ 0` → `3600`. Also caps `Retry-After`. |
| `notify` | `commsgun.request_timeout_seconds` | int | `10` | `src/fanout/commsgunClient.ts:CommsgunClient` | `≤ 0` → `10`; clamped to `[1,60]`. |

### feature 334 — webhook-fanout-callback (`xstockstrat-notify` / `xstockstrat-ingest` / `xstockstrat-config`)

Bounds notify's outbound webhook delivery (allowed origins, attempts, backoff, request timeout) and paces
ingest's hand-off of finished backfill jobs. All six keys are **seeded** (staging + production, global,
non-secret, insert-if-absent) by config migration `048_webhook_fanout_callback_keys`; its down deletes only the
global rows the migration wrote that still hold the seeded value. No `SCALAR_BOUNDS_REGISTRY` entries were added — the bounds below
are reader-side only. No `scripts/config-wiring.json` baseline entry. Approval: owner + config team.

| Namespace | Key | Type | Default | Reader | Notes |
|---|---|---|---|---|---|
| `notify` | `webhook.allowed_origins` | string | `''` | `src/fanout/webhookUrlRule.ts:checkCallbackUrlAgainstConfig` | Comma-separated `host[:port]`, optional `https://` prefix, missing port = 443, exact match only; empty rejects every callback URL. Read on every `FanoutWebhook` and before every delivery attempt. |
| `notify` | `webhook.max_attempts` | int | `8` | `src/fanout/webhookWorker.ts:WebhookWorker` | `≤ 0` → `8`. Read per attempt. |
| `notify` | `webhook.backoff_base_seconds` | int | `30` | `src/fanout/webhookWorker.ts:WebhookWorker` | `≤ 0` → `30`. Wait after failed attempt *n* is `min(base·2^(n−1), max)`. |
| `notify` | `webhook.backoff_max_seconds` | int | `3600` | `src/fanout/webhookWorker.ts:WebhookWorker` | `≤ 0` → `3600`. |
| `notify` | `webhook.request_timeout_seconds` | int | `10` | `src/fanout/webhookWorker.ts:WebhookWorker` | `≤ 0` → `10`; clamped to `[1,60]`. |
| `ingest` | `backfill.webhook_sweep_interval_seconds` | int | `60` | `app/config/watcher.py:backfill_webhook_sweep_interval_seconds` | `≤ 0` → `60`. Re-read every cycle of the hand-off loop. |

### feature 305 — config-dead-rows-prune (`xstockstrat-config`)

Registers no keys. Deletes two keys that no service reads, each in the staging and production environment rows
(global, non-secret): `analysis` / `opportunity.sparkline_bars` (`int`, default `20`, seeded by migration `028`) and
`marketdata` / `alpaca.paper` (`bool`, seeded by migrations `001` and `002`). The `config_dead_rows_prune` migration
(named here by slug; its number is assigned at merge) deletes a row only when its sha256 matches an operator-signed
allowlist, snapshots the row, writes one audit row per deletion, notifies each touched namespace and
environment, and has a reversible down. The runtime evidence is committed as `scripts/config-heal/dead-row-evidence.tsv`
and the sign-off as `scripts/config-heal/signoff.md`. The `scripts/config-wiring.json` `seeded-unread` entries for both
keys are closed. `ledger` / `stream.notify_enabled` was kept by this feature and is deleted by feature 306 (below).
Approval: owner + config team.

### feature 306 — config-keys-alias-removal (`xstockstrat-config`)

Registers no keys. Removes the transitional spelling alias, the write-time spelling tolerance and the poller
canonicalisation exception, and deletes three documented-but-unread keys in every environment (global, non-secret):
`platform` / `log_level`, `trading` / `risk.daily_loss_limit` and `ledger` / `stream.notify_enabled`. The
`config_alias_removal_rows` migration (named here by slug; its number is assigned at merge) deletes by key, snapshots each
row, writes one audit row per deletion, reports per-user or secret rows of the same keys without deleting them, and has a
reversible down; the rehearsal is recorded in `scripts/config-heal/signoff.md`. Their `seeded-unread` baseline entries are
closed and the gate has no `form-mismatch` kind. Approval: owner + config team.

### feature 282 — filter-otc-symbols (`xstockstrat-marketdata` / `xstockstrat-portfolio` / `xstockstrat-config`)

Paces marketdata's Alpaca `us_equity` asset-set refresh and bounds portfolio's `GetSymbolServability`
check on the three watchlist insert paths. Both keys have full-dotted `SCALAR_BOUNDS_REGISTRY` entries in
`xstockstrat-config` (`configServiceImpl.ts`) and are **seeded** (staging + production, global, stored as `int`,
insert-if-absent) by config migrations `038_marketdata_asset_refresh_interval` (`6`) and
`039_portfolio_servability_timeout` (`2000`); each down deletes only the global rows (per-user overrides survive
rollback). No `scripts/config-wiring.json` baseline entry. Approval: owner + config team.

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `marketdata.assets.refresh_interval_hours` | int | `6` | `[1,24]`; read clamp `> 24` → `24`, `≤ 0` pauses refreshes (reader-only defence — SetConfig rejects `< 1`) | Re-read every minute by the asset-set refresher. The 24h ceiling keeps a refresh inside the 48h `minIngestLookback`. |
| `portfolio.marketdata.servability_timeout_ms` | int | `2000` | `[500,4000]`; read clamp `≤ 0` → `2000`, `< 500` → `500`, `> 4000` → `4000` | Read live per watchlist write; on timeout or error the write fails open with a WARN. |

**Existing key gains a write-edge bound:** `portfolio.watchlist.max_symbols_per_list` (default `500`) is now
SetConfig-bounded `[1,1000]`, so a within-cap request never exceeds marketdata's 1000-symbol
`GetSymbolServability` bound. Change both together.

### feature 291 — fix-marketdata-dead-symbol-ingest (`xstockstrat-marketdata` / `xstockstrat-config`)

Bounds the bar ingester's dead-symbol hold (a warm symbol with no bars across informative cycles is left out of
the vendor request except one probe per period). Full-dotted `SCALAR_BOUNDS_REGISTRY` entry in `xstockstrat-config`
(`configServiceImpl.ts`). **Seeded** (staging + production, global, stored as `int` `21600000`) by config migration
`042_marketdata_bar_ingest_backoff`, `ON CONFLICT … DO NOTHING`; its down deletes the key in every environment and
`user_id` scope. No `scripts/config-wiring.json` entry: the seed and the reader use the identical full-dotted key, so
`check-config-wiring.mjs` reports no finding (a baseline entry would itself fail as `STALE`).

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `marketdata.stream.bar_ingest_backoff_ms` | int | `21600000` | `[0,86400000]`; never clamped on read | Read live each ingest cycle. `<= 0` **disables** the hold and clears its state (not "use the default", unlike `resolvePositiveInt` readers). A false-positive hold lags that symbol's stored daily bar by up to this value. |

### feature 293 — fix-analysis-live-loop-budget-seed (`xstockstrat-config` / `xstockstrat-analysis`)

Registers the two live-loop keys the analysis `LiveEvaluationLoop` already read unseeded. Full-dotted
`SCALAR_BOUNDS_REGISTRY` entries in `xstockstrat-config` (`configServiceImpl.ts`). **Seeded** (staging + production,
global, stored as `int`) by feature 295's heal migration `041`; config migration `043_analysis_live_loop_keys` is an
idempotent guard seed (`ON CONFLICT … DO NOTHING`) that also backfills blank metadata. Its down deletes only global rows
`043` itself inserted that still hold the seeded value, so `041`'s rows survive. The code defaults `50`/`60` stay in the readers.

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `analysis.engine.max_strategies_per_cycle` | int | `50` | `[1,1000]` | Re-read every cycle; the cycle duration scales with it. |
| `analysis.engine.eval_interval_seconds` | int | `60` | `[30,600]` | The ceiling keeps interval + cycle duration under the `xstk-analysis-no-scoring` heartbeat window (1800 s). |

### feature 281 — signal-watchlist-expiry-pruning (`xstockstrat-portfolio` / `xstockstrat-config`)

Paces the portfolio signal-entry expiry prune loop. Full-dotted `SCALAR_BOUNDS_REGISTRY` entry in
`xstockstrat-config` (`configServiceImpl.ts`). **Seeded** (staging + production, global, stored as `int` `300`) by
config migration `037_portfolio_signal_prune_interval`; its down deletes only the global rows (per-user overrides
survive rollback).

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `portfolio.watchlist.signal_prune_interval_seconds` | int | `300` | `[60,86400]`; read clamp `≤ 0` → `300`, `1..59` → `60`, `> 86400` → `86400` | Read live each prune iteration; no pause switch. **feature 278 interaction:** the key is seeded, not baselined (operator decision 2026-11-02), and is wired with zero `check-config-wiring.mjs --final` findings. |

### feature 249 — fix-ibkr-request-signing (`xstockstrat-trading`)

Bounds the IBKR live-session-token (LST) lifecycle that now signs every IBKR call. All three keys follow feature
102's "no config-service seed migration" pattern: **unseeded** (consumed-with-default), read live per handshake via
`s.cfgW.GetInt` with the default supplied in Go code (`ibkrTiming`); `≤ 0` reads as the default. No
`SCALAR_BOUNDS_REGISTRY` entry. Not tied to the broker's `IBKRRequestTimeout` (the per-request HTTP timeout).

| Key | Type | Default | Description |
|---|---|---|---|
| `trading.ibkr.lst_refresh_margin_ms` | int | `60000` | Refresh the cached LST this long before `live_session_token_expiration`. |
| `trading.ibkr.handshake_timeout_ms` | int | `10000` | Detached bound on one LST + `ssodh/init` handshake. |
| `trading.ibkr.reauth_min_interval_ms` | int | `30000` | Negative-cache and 401-invalidation throttle (one LST request per interval per bad account). |

### feature 264 — fix-portfolio-snapshot-surface (`xstockstrat-config` / `xstockstrat-portfolio`)

**Removes** `portfolio.snapshot.interval_minutes` (migration 034) — its only reader, `StartSnapshotWriter`,
had zero callers and was deleted; snapshots are written per fill only. The up deletes every environment and
`user_id` row in both stored key forms; the down restores only the two seeded global rows.

### feature 248 — fix-ledger-trimmed-notify-payload (xstockstrat-ledger / xstockstrat-config)

Bounds the `EventNotifier` LISTEN-connection read that resolves a NOTIFY row trimmed over ~7000 chars before live
fan-out. **Seeded** (staging + production) by config migration `033_ledger_stream_resolve_timeout`, stored as `int`.

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `ledger.stream.resolve_timeout_ms` | int | `2000` | clamp: `≤ 0`/non-finite → `2000` | Applied as the listener session's `statement_timeout` (SET-on-change); the client `query_timeout` backstop is 2×. |

### feature 240 — offline-account-full-pnl (xstockstrat-portfolio / xstockstrat-config)

Bounds the last-close search window behind offline marks and Day P&L. Full-dotted `SCALAR_BOUNDS_REGISTRY` entry in
`xstockstrat-config` (`configServiceImpl.ts`). **Seeded** by `041_heal_config_keys_to_reader_catalog` (feature 295, which retired the 227 waiver); `≤ 0` reads as the default and the key must be
stored as `int`.

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `portfolio.marketdata.last_close_lookback_days` | int | `21` | `[5,60]` | Calendar days the offline valuation's `BatchGetBars` (`allow_partial`) searches for a daily close; no bar in the window → `MARK_SOURCE_NONE`. |

### feature 231 — fix-after-hours-positions-priced (xstockstrat-marketdata / xstockstrat-config)

Bounds the stored-close lookup that backs the new `Quote.mark_price` (one-sided after-hours quotes are marked at the
newest stored `1d` close, never averaged with 0). Both keys are full-dotted `SCALAR_BOUNDS_REGISTRY` entries in
`xstockstrat-config` (`configServiceImpl.ts`). **Seeded** by `041_heal_config_keys_to_reader_catalog` (feature 295, which retired the 227 waiver); `≤ 0` reads as the default and the keys must be
stored as `int`. Timeout relationship:
`portfolio.marketdata.quote_timeout_ms` (4000) > max(`marketdata.quotes.batch_timeout_ms`, `mark_timeout_ms`) + the warm read.

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `marketdata.quotes.mark_timeout_ms` | int | `500` | `[100,2500]` | Per-caller budget of the stored-close lookup in `GetLatestQuotes`; on expiry those symbols return without `mark_price`. |
| `marketdata.quotes.mark_close_max_age_hours` | int | `168` | `[120,720]` | Max age of a stored `1d` close usable as a mark; older/absent → `mark_price` unset. |

### feature 229 — fix-book-portfolio-page (xstockstrat-portfolio / xstockstrat-marketdata / xstockstrat-config)

Bounds the Book → Portfolio read path: a portfolio deadline on the marketdata quote fetch, a recency window on the
cached quote reads, a detached cold-fetch budget, and an app-level quote retention loop. Each key is a full-dotted
`SCALAR_BOUNDS_REGISTRY` entry in `xstockstrat-config` (`configServiceImpl.ts`), enforced at `SetConfig` even on
`create_key=true`. **Seeded** by `041_heal_config_keys_to_reader_catalog` (feature 295, which retired the 227 waiver); `≤ 0`
reads as the default and the keys must be stored as `int`. `marketdata.retention.quotes_days` was previously
documented-only (no reader) and is now implemented. Timeout relationship: `portfolio.marketdata.quote_timeout_ms`
(4000) > `marketdata.quotes.batch_timeout_ms` (2500) + the warm read.

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `portfolio.marketdata.quote_timeout_ms` | int | `4000` | `[500,8000]` | Deadline on portfolio → marketdata `GetLatestQuotes`; on expiry positions stay unenriched. |
| `marketdata.quotes.latest_lookback_hours` | int | `168` | `[24,720]` | Recency window of both cached quote readers and the cache-age guard. |
| `marketdata.quotes.batch_timeout_ms` | int | `2500` | `[500,5000]` | Budget of the detached `GetLatestQuotes` cold-fetch closure; failure returns the warm subset. |
| `marketdata.retention.quotes_days` | int | `90` | `[31,3650]` | Quote retention via `StartQuoteRetention`; the 31d floor stays above the 720h lookback ceiling. |

### feature 227 — fix-opportunities-read-hangs (xstockstrat-analysis / xstockstrat-marketdata / xstockstrat-agent / xstockstrat-config)

Adds **4** non-secret timeout keys that nest the `ListOpportunities` read path's deadlines (each hop's
bound fits inside its caller's). Each is a full-dotted `SCALAR_BOUNDS_REGISTRY` entry in
`xstockstrat-config` (`configServiceImpl.ts`), enforced at `SetConfig` even on `create_key=true`.
Shipped unseeded under a design waiver that feature 295 retired: all four are **seeded** by
`041_heal_config_keys_to_reader_catalog`. A `≤ 0` (or non-finite) value reads
as the default; the three `int` keys must be stored as `int` (another `value_type` reads as the default).

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `analysis.opportunity.read_db_budget_ms` | int | `20000` | `[1000,20000]` | Request-scoped budget for the read DB phase (acquire timeout + per-statement `SET LOCAL statement_timeout`). |
| `analysis.opportunity.live_enrich_timeout_ms` | int | `3000` | `[500,4000]` | Deadline on the read-time `BatchGetLatestPrice` enrichment; on expiry rows are served unenriched. |
| `marketdata.price.batch_timeout_ms` | int | `2500` | `[500,2500]` | Budget for the detached `BatchGetLatestPrice` singleflight closure. |
| `agent.opportunities.read_timeout_seconds` (stored ns `agent`, key `opportunities.read_timeout_seconds`) | float (int accepted) | `40` | `[30,44]` (feature 314) | `list_opportunities` tool deadline on analysis `ListOpportunities`; its policy read is capped by the fixed 3s `_POLICY_READ_TIMEOUT_S`. |

Supersedes two feature-184 rows below: `analysis.opportunity.sparkline_bars` is **inert** (no reader —
the server-side enrichment fetches no bars); its rows are deleted by config migration `046` (feature 305),
and `analysis.opportunity.live_enrich_ttl_seconds`' code default is `20` (migration `028` seeds `10`).

### feature 224 — private-by-default-templates (`xstockstrat-config` / `xstockstrat-ingest`)

**Registers no new keys.** Changes the feature-166 secret key family: an `mcp_client` source's bearer
is now a **per-user** secret row at an opaque key `ingest.mcp_credential.<uuid>` (`is_secret=true`,
`user_id` = the source owner; never the slug, so it cannot collide across owners or leak the source
name), written secret-first by the owner via `SetConfig(is_secret=true, create_key=true,
user_id=<owner>)`. Ingest resolves it with `GetSecret(user_id=<source owner>)` — exact scope — under
the `ingest` grant, now also bound to the mTLS peer SAN `xstockstrat-ingest`. A secret left
unreferenced by a failed register is reclaimed by the operator orphan sweep (runbook
`docs/runbooks/config-rollout.md`).

### feature 217 — sector-classification-strategy-params (`xstockstrat-marketdata`)

Adds **3** non-secret keys, consumed-with-default via the `WatchConfig` typed getters (no seed
migration). Defaults declared in `services/xstockstrat-marketdata/CLAUDE.md` § Config Keys Consumed.
The FMP gateway has **one** throttle authority: `rate_limit_rps` (burst = 1) shapes per-second load and
the pre-existing `marketdata.fmp.daily_request_cap` is the single shared UTC-day budget across every FMP
path (fundamentals snapshot, ratio enrichment, classification refresh) — no second cap; a cap `<= 0` is a
zero budget that disables every FMP path.

- `marketdata.fmp.rate_limit_rps` (int, `5`) — FMP token-bucket ceiling (5 rps = FMP Starter's
  300/min); `0` = unthrottled. Read live per call.
- `marketdata.classification.enabled` (bool, `false`) — gate for the sector-classification refresh job.
- `marketdata.classification.refresh_interval_hours` (int, `24`) — refresh cadence; `<= 0` pauses.

### feature 207 — extract-tool-ssrf-hardening (`xstockstrat-agent`)

Adds **4** non-secret `agent.extract.*` keys, **consumed-with-default** (no seed migration — read
best-effort via `client.get_config_value` with a code fallback, mirroring the feature-049 `agent.oauth.*`
and feature-093 `agent.signal.*` pattern). They parameterize the SSRF-hardened `extract_*` fetch path
(`app/tools.py` `_fetch_url`); the deny-by-range IP policy itself is **stdlib-derived, not a config key**
(design decision — no CIDR key). Defaults declared in `services/xstockstrat-agent/CLAUDE.md` § Config
Keys Consumed (C-05); the authoritative value comes from config when present (F-07 / @AC-8):

- `agent.extract.max_redirects` (int, `5`) — max redirect hops the fetch follows; each hop's scheme +
  resolved address is re-validated.
- `agent.extract.max_bytes` (int, `5000000`) — max response body bytes read before the fetch aborts.
- `agent.extract.connect_timeout_seconds` (float, `10.0`) — connect timeout.
- `agent.extract.read_timeout_seconds` (float, `30.0`) — read timeout.

### feature 211 — edgar-fundamentals-enrichment (`xstockstrat-marketdata` / `xstockstrat-config`)

Registers **5** non-secret `marketdata.*` keys via **seed migration `030_marketdata_edgar_snapshot_keys`**
(global rows, both environments, `ON CONFLICT … DO NOTHING`), each seeded at its **current code
default** so applying 030 is a **no-runtime-behavior change**:

- `marketdata.fundamentals.snapshot_source` (string, `edgar`) — default changed from `vendor` by feature 368, stored values unchanged; **live-read** serving-source axis for
  the latest-snapshot RPCs: `edgar` derives the snapshot from the newest as-reported SEC filing + a
  live price-join; `vendor` is the unchanged FMP/Finnhub path. Unrecognized ⇒ WARN + fail-safe to
  `edgar`. Distinct from the boot-frozen `marketdata.fundamentals.provider` (which selects only the
  vendor client). Live-flip to `edgar` is a rollout step, not the migration.
- `marketdata.edgar.enabled` (bool, `true`) — EDGAR snapshot kill switch, read under
  `snapshot_source=edgar`. **Explicit `true` default** (feature-100 `GetBool` zero-value trap).
- `marketdata.edgar.cache_ttl_hours` (int, `24`) — EDGAR snapshot cache freshness; source-aware
  invalidation self-heals a stale vendor row on the first edgar read.
- `marketdata.dividends.enabled` (bool, `false`) — Alpaca cash-dividend feed gate for the PIT T12M
  yield. Off/unentitled ⇒ `dividend_yield` missing (never a fabricated 0), WARN-logged for audit.
  Seeded off; flipped on at rollout once the Alpaca entitlement is confirmed.
- `marketdata.dividends.backfill_lookback_years` (int, `2`) — dividend fetch-range bound; the T12M
  window itself is fixed at 365 days in code.

Defaults are declared in `services/xstockstrat-marketdata/CLAUDE.md` § Config Keys Consumed (C-05).
The pre-existing `marketdata.edgar.{base_url,user_agent,rate_limit_rps}` (feature 198) are unrelated
EDGAR client knobs, not seeded here.

### feature 201 — fundamentals-formula-inputs (`xstockstrat-analysis`)

**No new key.** A `COMPONENT_KIND_CUSTOM_FORMULA` component whose formula declares
`fundamental_inputs` becomes a fundamentals-scoring operand. It reuses the feature-198 gate
`analysis.backtest.fundamentals.enabled` (default OFF) — the key now has a **second read site**: the
analysis snapshot loader (`_load_fundamentals_snapshot`) alongside the existing PIT loader
(`_load_fundamentals`). One key, two enforcement sites; OFF disables both the 198 single-metric
operand and the 200 formula operand on every surface.

### feature 184 — opportunity-config-operability (`xstockstrat-config` / `xstockstrat-analysis`)

**Supersedes the `analysis.opportunity.*` no-seed pattern** (features 095/097/131/141/158/176/177 minted
no DB row for these keys). Registers all **15** `analysis.opportunity.*` keys via **seed migration
`028_analysis_opportunity_keys`** (global rows, both environments) so config-ui shows them and an admin
can tune them without a raw `SetConfig(create_key)`. Every key is seeded at its **current code default**,
so applying 028 is a **no-runtime-behavior change**. **10** numeric footgun keys additionally gain
write-side `SCALAR_BOUNDS_REGISTRY` bounds (`configServiceImpl.ts`, feature 184), resolved via the
feature-182 two-operand lookup (the seeded `key` column is full-dotted). **5** cadence/TTL/snooze keys
are seeded **unbounded** (no documented failure mode; under-bounding is the cheap-to-reverse direction).
Bounds reject only out-of-range future `SetConfig` writes — no read path is affected. Per-key lower bound
follows the reader: a key where `0` is a legitimate value keeps lower `0` (`refresh_hour_utc`,
`signal_rank_weight`); a key whose Python reader clamps a stored ≤ 0 to the default (`int_positive`,
feature 244) uses lower `1`. **Visibility caveat:** a raw migration `INSERT` fires no `pg_notify`, so the keys appear in
config-ui only after a config-service reload (restart/deploy, or the next analysis-namespace `SetConfig`).
**Restart caveat:** `max_concurrent_bars_fetches` and `max_concurrent_candidates` are read once in
`AnalysisServicer.__init__`, so a config-ui edit takes effect only at service restart (noted in each
seed `description`).

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `analysis.opportunity.refresh_hour_utc` | int | `0` | `[0,23]` | Daily wall-clock UTC anchor. `get_int_present` (`0` = midnight legitimate). |
| `analysis.opportunity.max_concurrent_bars_fetches` | int | `2` | `[1,5]` | Compute bars-fetch semaphore; ceiling = marketdata PgBouncer pool (feature-141 SEV-2). `get_int`, `__init__` — restart to apply. |
| `analysis.opportunity.signal_rank_weight` | float | `0.3` | `[0,1]` | Signal-axis weight in the queue ORDER BY. `0` is honoured (feature 244). |
| `analysis.opportunity.max_universe_size` | int | `100` | `[1,1000]` | Max candidates traced per compute. `get_int`. |
| `analysis.opportunity.max_live_strategies_per_symbol` | int | `5` | `[1,50]` | Per-symbol live-attribution cap. `get_int`. |
| `analysis.opportunity.max_live_only_symbols_per_compute` | int | `20` | `[1,500]` | Per-compute chunk limit of the live-only rotation (feature 366). `int_positive`. |
| `analysis.opportunity.max_live_held_symbols_per_compute` | int | `20` | `[1,500]` | Held-symbol live-attribution cap per compute. `get_int`. |
| `analysis.opportunity.max_concurrent_candidates` | int | `4` | `[1,50]` | Per-candidate evaluate fan-out (priority-inversion guard). `get_int`, `__init__` — restart to apply. |
| `analysis.opportunity.sparkline_bars` | int | `20` | — | **Retired** — no reader; rows deleted by config migration `046` (feature 305). |
| `analysis.opportunity.valid_window_hours` | int | `24` | `[1,168]` | `valid_until` window from the compute session date. `get_int`. |
| `analysis.opportunity.live_only_cycle_max_days` | int | `3` | `[1,30]` | Live-only rotation cycle bound in days; live-only rows are stamped `computed_at` + this many days (feature 366, seeded by config `056`, not `028`). `int_positive`. |
| `analysis.opportunity.snooze_default_hours` | int | `24` | — | Default snooze when a SNOOZE carries no timestamp. `get_int`. |
| `analysis.opportunity.startup_jitter_seconds` | int | `30` | — | One-shot loop-entry jitter; `get_int_present` (`0` disables). |
| `analysis.opportunity.retry_seconds` | int | `300` | — | Retry cadence on enumeration error; `get_int_present`. Shared with the feature-180 materializer loop. |
| `analysis.opportunity.empty_recompute_ttl_seconds` | int | `30` | — | Empty-universe recompute suppression; `get_int_present`. |
| `analysis.opportunity.live_enrich_ttl_seconds` | int | `10` | — | Live-quote/sparkline memo TTL; `get_int_present` (`0` = always fetch). |

### feature 182 — readiness-materializer-config-keys (`xstockstrat-config` / `xstockstrat-analysis`)

**Supersedes feature 180's no-seed/no-bounds registration** of the same four
`analysis.readiness_materializer.*` keys. Registers them via **seed migration
`027_analysis_readiness_materializer_keys`** (global rows, both environments) so config-ui shows them
and an admin can enable the materializer without a raw `SetConfig(create_key)`. All four are seeded at
their **current code default** (`enabled=false`), so applying 027 is a **no-runtime-behavior change** —
enabling stays a later operator config-ui toggle. The three int tuning keys additionally gain
**write-side `SCALAR_BOUNDS_REGISTRY` bounds** (`configServiceImpl.ts`, feature 182) resolved via a
two-operand lookup (the seeded `key` column is full-dotted). Bounds reject only out-of-range future
`SetConfig` writes — no read path is affected. **Visibility caveat:** a raw migration `INSERT` fires no
`pg_notify`, so the keys appear in config-ui only after a config-service reload (restart/deploy, or the
next analysis-namespace `SetConfig`).

| Key | Type | Default | Bounds | Notes |
|---|---|---|---|---|
| `analysis.readiness_materializer.enabled` | bool | `false` | — | Master kill-switch. Seeded `false` (no behavior change). `get_bool`. |
| `analysis.readiness_materializer.refresh_hour_utc` | int | `0` | `[0,23]` | Daily wall-clock UTC anchor. `get_int_present` (`0` = midnight legitimate). |
| `analysis.readiness_materializer.valid_window_hours` | int | `24` | `[1,168]` | Backstop TTL; authoritative bust is the `bar_epoch` FAST gate. `get_int_present`; 1h floor. |
| `analysis.readiness_materializer.max_concurrent_bars_fetches` | int | `2` | `[1,5]` | Materializer bars-fetch semaphore; ceiling = marketdata PgBouncer pool size (feature-141 SEV-2 guard). `int_positive` — a stored ≤ 0 reads as the default. |

### feature 180 — watchlist-readiness-precompute (`xstockstrat-analysis`)

Registers four `analysis.readiness_materializer.*` keys for the background readiness materializer
loop — all **no-seed** (the `analysis.*` no-seed pattern) and **no `SCALAR_BOUNDS_REGISTRY` entry**
(unlike feature 177's `stale_after_seconds`). The daily cadence anchor is the **dedicated**
`refresh_hour_utc`, decoupled from `analysis.opportunity.refresh_hour_utc` (operator decision D-2) so
the two daily loops tune independently. Jitter/retry reuse the existing `analysis.opportunity.*`
operational knobs (bounded, non-cadence — not the daily anchor). No config migration.

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.readiness_materializer.enabled` | bool | `false` | Master kill-switch for the loop. `get_bool` (HasField). Default OFF. No-seed. |
| `analysis.readiness_materializer.refresh_hour_utc` | int | `0` | Dedicated wall-clock UTC anchor for the daily re-warm (decoupled from the opportunity loop, D-2). `get_int_present` (`0` = midnight legitimate). No-seed. |
| `analysis.readiness_materializer.valid_window_hours` | int | `24` | Backstop TTL for a materialized row's `valid_until`; the authoritative bust is the `bar_epoch`-aware FAST gate. `get_int_present`; 1h floor. No-seed. |
| `analysis.readiness_materializer.max_concurrent_bars_fetches` | int | `2` | The loop's own bars-fetch semaphore, separate from `analysis.opportunity.max_concurrent_bars_fetches` (feature-176 priority-inversion guard). `int_positive` (a stored ≤ 0 reads as the default). No-seed. |

### feature 177 — readiness-caching-poll-discipline (`xstockstrat-analysis` / `xstockstrat-config`)

Registers three `analysis` keys, all read once/per-pass with a legitimate `0` honoured. Two are **no-seed** (the `analysis.opportunity.*`
pattern); the readiness key adds a **`SCALAR_BOUNDS_REGISTRY` code entry** in `xstockstrat-config`
(`configServiceImpl.ts`, the feature-161 precedent) enforcing `[0, 86399]` at `SetConfig` — no seed
migration (the bound is enforced regardless of a seed row; a config-ui-discoverability seed migration
is a noted follow-up, next free config NNN `027`).

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.readiness.stale_after_seconds` | int | `30` | FR-1 readiness cache staleness window. Server-bounded `[0, 86399]` (`< 86400` so a served-stale verdict never crosses a daily-bar boundary). `0` = always stale. |
| `analysis.opportunity.empty_recompute_ttl_seconds` | int | `30` | FR-3 empty-universe recompute suppression window. No-seed. |
| `analysis.opportunity.live_enrich_ttl_seconds` | int | `20` | FR-4 TTL for the success-only per-symbol live-quote/sparkline memo. `0` disables the memo. Code default `20`; seeded `10` by config migration `028` (feature 184). |

### feature 176 — analysis-concurrency-offload (`xstockstrat-analysis`)

Adds two process-lifetime concurrency-bound keys read once at `AnalysisServicer.__init__`, both
**no-seed** (read at `__init__` via WatchConfig, resolving to the code defaults below until an
operator `SetConfig`s them — the `analysis.opportunity.*` no-seed pattern, features 131/141). They
bound the parallelized opportunity fan-out and the CPU-offload executor added when the serial
cross-service fan-out was parallelized and the simulator cores moved off the event loop. Separately,
`xstockstrat-indicators`' pre-existing `indicators.sandbox.max_concurrent` key (declared inert since
feature 060) is now enforced by a real `asyncio.Semaphore` in `ExecuteFormula` — no new key, so it is
not a row here (see `services/xstockstrat-indicators/CLAUDE.md`).

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.opportunity.max_concurrent_candidates` | int | `4` | Bounds the per-candidate `evaluate_conditions_traced` fan-out in `_compute_opportunities` Phase 2 — **separate** from `analysis.opportunity.max_concurrent_bars_fetches` so a large opportunity compute cannot starve interactive readiness (priority-inversion guard). `int_positive` (a stored ≤ 0 reads as the default). No-seed (read at `__init__` via WatchConfig). |
| `analysis.compute.max_worker_threads` | int | `4` | Size of the dedicated `ThreadPoolExecutor` running the pure-CPU backtest simulator cores + screener sync tail off the event loop (FR-4). Executor threads hold **no** asyncpg connection (F-06: direct pool stays 2). New `analysis.compute.*` category. `int_positive` (a stored ≤ 0 reads as the default). No-seed (read at `__init__` via WatchConfig). |

### feature 168 — fundamentals-blend-universe (`xstockstrat-analysis` / `xstockstrat-config`)

**Registers** two `analysis.engine.*` keys, seeded by migration **`026_analysis_engine_blend_keys`**
for `staging` + `production` (global, `user_id` NULL), `consuming_service` `xstockstrat-analysis`.
Both use the **full-dotted-key form** in the `key` column (per migration `021`) — the live loop reads
them via the existing `analysis`-namespace `WatchConfig` stream (`get_str`/`get_bool`), which keys the
snapshot by the `key` column with no namespace prefix added, so the seeded key must equal the read
string; **no new cross-namespace subscription** (unlike feature 154's `marketdata` read):

- `analysis.engine.fundamentals_blend_strategy_id` (string, default `fundamentals_macd_blend`) — the
  strategy id the fundamentals-universe force-run rule governs. When that strategy is live, the live
  loop evaluates it over the fundamentals universe (signals from the fundamentals source ∩ symbols
  with fundamentals data), minus its deny list, instead of its ordinary owner-scoped universe.
- `analysis.engine.fundamentals_blend_enabled` (bool, default `true`) — the kill-switch. Read via
  `get_bool` (HasField-based), so an explicit operator `false` is honored and disables the override
  entirely (the governed strategy then resolves its own universe like any other), independent of
  whether that strategy is live.

**Migration renumbered `024` → `026`:** `merge-order.md` pre-assigned `024`, but feature 166's
`025_ingest_mcp_client_keys` merged into `main-dev` first (PR #1063), so a `024` arriving afterward
would sit **below** the already-applied `025` and golang-migrate (`migrate up` applies only versions
> current) would never run it on the persistent dev/prod DBs. Bumping to `026` (next free after
`025`) restores forward-only ordering; the skipped `024` is a permanent, harmless gap. Declared in
`services/xstockstrat-analysis/CLAUDE.md` § Config Keys Consumed. No other new keys.

### feature 166 — mcp-client-signal-source (`xstockstrat-config` / `xstockstrat-ingest`)

**Registers** two non-secret loop keys (seed migration `025_ingest_mcp_client_keys`, namespace-relative
`key` column): `ingest.mcp_client.poll_interval_seconds` (int, default `300`) and
`ingest.mcp_client.request_timeout_seconds` (int, default `30`) — the server-side MCP query loop's
cadence and per-call timeout, both clamped to ≥1 at read (a loop-side clamp cannot busy-loop on a
settable 0; the `SCALAR_BOUNDS_REGISTRY` hardening was declined in favor of the clamp). Declared in
`services/xstockstrat-ingest/CLAUDE.md` § Config Keys Consumed. **NNN pre-assigned `025`** per
`merge-order.md`; must merge **after** `022`/`023`/`024` (golang-migrate numeric-order apply).
**Also introduces a dynamic secret key family** `ingest.mcp_credential.<slug>` (`is_secret=true`, one
per registered `mcp_client` source) — **not seeded**; written at registration via
`SetConfig(is_secret=true, create_key=true)` and resolvable only by ingest via `GetSecret` under the
new `SECRET_CALLER_ALLOWLIST` `keyPrefixes: ['mcp_credential.']` grant (`authz.ts`) + reclaimed by
the orphan sweep (runbook). Superseded by
feature 224 (below): the key is now an opaque per-user `ingest.mcp_credential.<uuid>`.

### feature 031 — strategy-performance-dashboard (`xstockstrat-ui`)

**Registers** two `ui.performance.*` keys, seeded by migration **`023_ui_performance_keys`** for
`staging` + `production` (global, `user_id` NULL), `consuming_service` `xstockstrat-ui`:

- `ui.performance.risk_free_rate_annual` (float, default `0.045`) — the annualized risk-free rate for
  the `/insights/performance` rolling-30d Sharpe (FR-3).
- `ui.performance.equity_curve_start_date` (string, default `''` = auto) — the ISO start date of the
  cumulative-P&L equity curve (FR-1); empty ⇒ the UI defaults to the earliest closed-position date.

Both are read **one-shot via `GetConfig(namespace='ui')`** in `insightsBff.ts` (the UI is a stateless
BFF — no `WatchConfig`), with an oneof-presence check so a stored `0` / empty string is honored (never
`value || default`). The `key` column stores the sub-key (`performance.…`) so the returned values map
is keyed as `values['performance.risk_free_rate_annual']` (the `platform`/`trading_state` GetConfig
precedent). Declared in `services/xstockstrat-ui/CLAUDE.md` § Config Keys Consumed.

### feature 095 — opportunity-live-market-enrichment (`xstockstrat-analysis`)

**Retired** (no reader since feature 227; rows deleted by config migration `046`, feature 305):
**Registers** `analysis.opportunity.sparkline_bars` (int, default `20`) — the number of most-recent
daily bar closes fetched per opportunity for the Decide-surface sparkline (AC-3). It was read **live**
at read-time enrichment via `get_int` with a `max(1, …)` clamp. **No config-service seed migration** —
this follows the `analysis.opportunity.*` no-seed pattern (features 131/141): the key resolves to the
code default until an operator `SetConfig`s it, and is env-overridable per F-07. Declared in
`services/xstockstrat-analysis/CLAUDE.md` § Config Keys Consumed. No other new keys.

### feature 161 — surface-signal-weight-decay-config (`xstockstrat-config` / `xstockstrat-analysis`)

**Registers** `analysis.scoring.signal_decay_half_life_hours` (float, default `24.0`, migration 019)
— the decay half-life feature 022 read with a hardcoded default but never registered. It carries
**server-enforced scalar bounds `[0, 8760]`** (0 disables decay): the config service's
`SCALAR_BOUNDS_REGISTRY` (`configServiceImpl.ts`) rejects an out-of-range/NaN `SetConfig` write
`INVALID_ARGUMENT` (parsed via the all-oneof-shape `extractValueData`, so the agent's `float_val`
write is guarded — not a config-ui-only check), and `ListKeys` emits a `ValidationRule` of the new
`config.v1.ValueType.VALUE_TYPE_FLOAT_SCALAR` (proto enum value 2, additive/non-breaking) so config-ui
renders the bound.

**Removes** `analysis.signals.source_weights` (migration 020) — the FLOAT_MAP key superseded by
feature 134, read by no service. Its removal also retired the config-service FLOAT_MAP validation
machinery (`WEIGHT_KEY_REGISTRY` + the `ListKeys` FLOAT_MAP emit branch + config-ui `validateFloatMap`),
of which it was the sole consumer; `VALUE_TYPE_FLOAT_MAP` (enum value 1) is retained `[deprecated]` for
enum stability.

Also surfaces the per-source `reliability_weight` (feature 134) to the MCP agent
(`list_signal_sources` / `manage_signal_source`) and the config-ui source create/edit form — not a
config-key change, recorded here for cross-reference.

### feature 154 — fundsignal-watchlist-universe (`xstockstrat-analysis` reads `marketdata` namespace)

**No new keys.** Recorded here for a first-of-its-kind coupling: `xstockstrat-analysis` now holds a
**second, boot-frozen `WatchConfig` subscription to the `marketdata` namespace** — the platform's
**first cross-namespace stream subscription** (trading holds a second, separate single-namespace
`platform` watcher, feature 304; the agent reads foreign namespaces via one-shot `GetConfig`, not a live stream). The
fundamentals-signal producer branches its FMP-budget `max_symbols` cap on
`marketdata.fundamentals.provider`, which marketdata itself reads **once at boot** (never re-read
live). Analysis mirrors that freeze: it constructs a `ConfigWatcher(namespace="marketdata")` in
`app/main.py`, awaits its snapshot, reads the provider once, and passes the frozen result into
`FundamentalsSignalLoop`. Reading it **live** would re-introduce the exact producer/consumer
divergence marketdata froze against; a **mirror key** in the `analysis` namespace would duplicate
provider state and drift (see `docs/roadmap/ledger/insights.md`, 2026-08-24). A consumer that must
branch on a producer-owned, boot-frozen config value in another namespace should consume it with
matching freeze semantics, via its own namespace subscription — not a live read and not a duplicated
key.

### feature 150 — backtest-portfolio-sizing (`xstockstrat-analysis`)

Adds an opt-in portfolio sizing model to the backtest engine. Two new **code-default** keys in the
`analysis` namespace (no config seed migration — analysis keys fall through to their in-code defaults
until an operator `SetConfig`s them):

| Key | Type | Default | Notes |
|---|---|---|---|
| `analysis.backtest.portfolio_position_weight` | float | `0.10` | Fraction of **initial** capital per concurrent position in portfolio mode. `float_positive` — a stored ≤ 0 reads as the default. |
| `analysis.backtest.portfolio_max_concurrent` | int | `9` | Max concurrent positions in portfolio mode. `int_positive` — a stored ≤ 0 reads as the default. |

A configured `0` for either reads as the default, matching the
`analysis.scoring.shrinkage_days` precedent.

### feature 147 — config-secrets-and-scoping (`xstockstrat-config`, `xstockstrat-marketdata`)

Re-permits secrets in config, encrypted at rest, and re-models the config scope axes. The four
vendor credentials below move from `type: SECRET` env vars (feature 076) into **encrypted secret
config rows** (`is_secret=true`, global scope, per environment): the row stores AES-256-GCM
ciphertext in `value_encrypted` under `CONFIG_SECRETS_ENCRYPTION_KEY`, `value_data` holds the
`[redacted]` sentinel, and each is seeded with **NULL ciphertext until an operator sets the real
value post-deploy** via the config write path. `xstockstrat-marketdata` resolves them at startup via
the new `GetSecret` RPC (metadata `x-internal-caller: marketdata`, seeded allow-list grant:
`marketdata` → these four keys). The `secret.*` name prefix is retired — secret-ness is `is_secret`
alone. **Scope re-model:** the `trading_mode` axis is removed (paper/live now derived from
environment); config is scoped by `environment` (`production`/`staging`) × global/per-user
(`user_id`, NULL = global), with per-user overriding global.

| Key | Type | Default | Description |
|---|---|---|---|
| `marketdata.alpaca.api_key` | secret | _(NULL until set)_ | Alpaca API key. `is_secret`, encrypted at rest; resolved by marketdata via `GetSecret`. |
| `marketdata.alpaca.api_secret` | secret | _(NULL until set)_ | Alpaca API secret. `is_secret`, encrypted at rest; resolved via `GetSecret`. |
| `marketdata.fmp.api_key` | secret | _(NULL until set)_ | FMP fundamentals API key. `is_secret`, encrypted at rest; resolved via `GetSecret`. |
| `marketdata.finnhub.api_key` | secret | _(NULL until set)_ | Finnhub fundamentals API key. `is_secret`, encrypted at rest; resolved via `GetSecret`. |

### feature 042 — order-snapshots-pnl-patterns (`xstockstrat-analysis`)

The snapshot-compose timeouts and the query-time bucketing knobs for the ledger-driven P&L pattern
attribution. These **replace** the product spec's original `trading.snapshot.*` and
`analysis.patterns.pnl_bucket_size` keys (the design moved capture into analysis and switched to
query-time quantile bucketing). No credential keys.

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.snapshot.indicator_timeout_ms` | int | `500` | Max ms to wait for indicator values composing a snapshot; timeout → empty indicators map (FR-6) |
| `analysis.snapshot.signal_timeout_ms` | int | `500` | Max ms to wait for active signals; timeout → empty signals list (FR-6) |
| `analysis.patterns.min_sample_count` | int | `5` | Minimum samples in a bucket before a factor appears in `QueryPnLPatterns` |
| `analysis.patterns.indicator_bucket_count` | int | `5` | Quantile-bucket count for indicator-value factor grouping at query time |

### feature 020 — notify-external-fanout (`xstockstrat-notify`)

Adds a best-effort external alert fanout (Slack incoming webhook + SendGrid v3) as a side-channel on
`EmitAlert`. The five keys below are the gate/dedup/email knobs, seeded by config migration `018` for
`staging`+`production` (global scope — the `trading_mode` axis was removed by feature 147). The two
credentials (`SLACK_WEBHOOK_URL`, `SENDGRID_API_KEY`) are **not** config keys — they are app-level
`type: SECRET` deploy-pipeline env vars (like `JWT_SECRET`), distinct from the data-source vendor
credentials feature 147 moved into encrypted config. `min_severity`'s default `2` (WARNING)
deliberately excludes INFO fill confirmations; an operator lowers it to `1` to fan those out.

| Key | Type | Default | Description |
|---|---|---|---|
| `notify.fanout.min_severity` | int | `2` | Minimum `AlertSeverity` ordinal (0–4, clamped) to fan out; default 2 (WARNING) excludes INFO fills |
| `notify.fanout.min_confidence_threshold` | float | `0.7` | Minimum `context.conviction` to fan out, applied only when conviction is present (else severity-only) |
| `notify.fanout.dedup_window_seconds` | int | `300` | Suppress a byte-identical alert within this content-hash window |
| `notify.fanout.sendgrid_from_email` | string | `''` | Fanout email sender; email disabled until from/to set and `SENDGRID_API_KEY` present |
| `notify.fanout.sendgrid_to_email` | string | `''` | Fanout email recipient; same enable condition |

### feature 165 — pwa-notifications (`xstockstrat-notify`)

Adds a best-effort **Web Push** channel (a third fanout channel) delivering OS notifications to
installed-PWA devices. The one key below is seeded by config migration `021` for `staging`+`production`
(global scope). The VAPID credentials (`VAPID_PRIVATE_KEY`, `VAPID_PUBLIC_KEY`, `VAPID_SUBJECT`) are
**not** config keys — they are deploy-pipeline env vars (private key `type: SECRET`), like the
feature-020 fanout credentials. Gating mirrors `notify.fanout.min_severity` but is applied
independently to the push channel.

| Key | Type | Default | Description |
|---|---|---|---|
| `notify.push.min_severity` | int | `2` | Minimum `AlertSeverity` ordinal (0–4, clamped) to send a Web Push; default 2 (WARNING) excludes INFO fills |

### feature 141 — fix-opportunities-bars-fetch-oom (`xstockstrat-analysis`)

Adds one process-lifetime singleton semaphore key bounding cross-request concurrency of
`_compute_opportunities`' bars-fetch calls — a SEV-2 fix for TimescaleDB "out of shared memory"
(SQLSTATE 53200) failures under multi-user load. Paired with a per-pass, symbol-keyed bars dedup
cache (no config key — a plain function-local dict) that collapses feature 131's live-strategy
fan-out and the uncapped watchlist-binding multiplier down to one bars-fetch per unique symbol
per compute pass. Read live via `self._cfg.get_int(...)` (F-07), no config-service seed
migration — mirrors `analysis.series.max_concurrent_components`'s no-seed pattern.

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.opportunity.max_concurrent_bars_fetches` | int | `2` | Bounds concurrent bars-fetch attempts across simultaneous `_compute_opportunities` passes (different users), so Postgres never sees more concurrent multi-chunk `GetBars` queries than this. `int_positive` (a stored ≤ 0 reads as the default). Default `2` (not the sibling semaphore precedents' `4`) to match `xstockstrat-marketdata`'s own `DB_POOL_MAX` default. |

### feature 125 — unified-symbol-page (`xstockstrat-analysis`)

Adds one process-lifetime singleton semaphore key for the FR-6 indicator-overlay-panel RPC
`GetIndicatorSeries`. New `analysis.series.*` category (distinct from `analysis.readiness.*` — this
is not readiness — and from the `xstockstrat-indicators` service's own `indicators.sandbox.*`
namespace). Read once at servicer construction, not live.

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.series.max_concurrent_components` | int | `4` | Bounds concurrent per-component `ComputeIndicator`/`ExecuteFormula` execution across simultaneous `GetIndicatorSeries` calls, so a routinely-visited Symbol page can't starve the analysis live loop. `int_positive` (a stored ≤ 0 reads as the default). |

### feature 198 — historical-fundamentals-backtest (`xstockstrat-marketdata`, `xstockstrat-analysis`)

Point-in-time historical fundamentals (SEC EDGAR primary + FMP-Free ratio enrichment) for
look-ahead-safe backtesting. **No new secret/credential row** and **no second FMP cap**: ratio
enrichment reuses the existing `marketdata.fmp.daily_request_cap` (=250) and the feature-147
`marketdata.fmp.api_key` secret. EDGAR is keyless — `marketdata.edgar.user_agent` is **non-secret**
ordinary config (read via `GetString`, never `GetSecret`).

| Key | Type | Default | Description |
|---|---|---|---|
| `marketdata.fundamentals.history.enabled` | bool | `false` | Gate for the fundamentals backfill worker. |
| `marketdata.edgar.base_url` | string | `https://data.sec.gov` | SEC EDGAR XBRL base URL. |
| `marketdata.edgar.user_agent` | string | `xstockstrat/1.0 (ops@xstockstrat.local)` | SEC fair-use UA (non-secret). |
| `marketdata.edgar.rate_limit_rps` | int | `10` | SEC request rate ceiling. |
| `marketdata.fundamentals.history.backfill.max_lookback_years` | int | `10` | Default lookback when a request omits range start. |
| `marketdata.fundamentals.history.backfill.period_types` | string | `both` | Default period types (`quarterly`\|`annual`\|`both`). |
| `marketdata.fundamentals.history.backfill.batch_size` | int | `50` | Symbols per backfill batch. |
| `marketdata.fundamentals.history.ratio_enrichment.enabled` | bool | `false` | Optional FMP ratio-fill gate; reuses `marketdata.fmp.daily_request_cap` (no second cap). |
| `analysis.backtest.fundamentals.enabled` | bool | `false` | Gate for the fundamental backtest operand (`xstockstrat-analysis`, step 12). |

### feature 131 — live-strategy-opportunity-attribution (`xstockstrat-analysis`)

Adds live-strategy symbol-coverage attribution to the Opportunities compute (`_compute_opportunities`):
a held/signal symbol inside a `live_enabled=TRUE AND active=TRUE` strategy's universe now surfaces
that strategy's readiness trace instead of falling through to unattributed. Three compute-fan-out caps
bound the new attribution. All three are read **live** via `self._cfg.get_int(...)` (F-07), with **no
config-service seed migration** — mirroring the existing `analysis.opportunity.*` no-seed pattern (the
keys resolve to the code defaults below until an operator sets them).

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.opportunity.max_live_strategies_per_symbol` | int | `5` | Per-symbol cap: how many live-enabled strategies may **newly** attribute to one symbol via live-coverage (candidate-creation sites only; tagging an existing curated row is uncapped). Tiebreak `created_at` ascending. AC-7. |
| `analysis.opportunity.max_live_only_symbols_per_compute` | int | `20` | Cap on distinct **non-held** signal+live-covered symbols that get a new candidate row per compute pass. Composes multiplicatively with the per-symbol cap. AC-8. |
| `analysis.opportunity.max_live_held_symbols_per_compute` | int | `20` | Cap on distinct **held** symbols that may receive a new live-only strategy attribution per compute pass (does not bound the held-row count itself). AC-9. |

Compound worst case at defaults: `5 × (20 + 20) = 200` newly-attributed live rows across the two
disjoint pools — no single key is *the* row ceiling.

### feature 129 — fundamentals-provider-alternative (`xstockstrat-marketdata`)

Adds Finnhub as a second `source.FundamentalsSource`, switchable-not-replacing FMP via
`marketdata.fundamentals.provider` (read once at boot). FMP's `marketdata.fmp.*` keys (feature
059, below) are unchanged and still fully functional; Finnhub's quota shape is a rolling
window (`symbols_per_minute` / `rate_window_seconds`) rather than FMP's fixed UTC-day cap,
since Finnhub's real limit is per-minute, not per-day.

| Key | Type | Default | Description |
|---|---|---|---|
| `marketdata.finnhub.enabled` | bool | `false` | Master gate for the Finnhub fundamentals source; off by default |
| `marketdata.finnhub.base_url` | string | `https://api.finnhub.io/api/v1` | Finnhub API base URL |
| `marketdata.finnhub.cache_ttl_hours` | int | `24` | Hours a cached fundamentals row stays fresh before a re-fetch is attempted |
| `marketdata.finnhub.symbols_per_minute` | int | `20` | Max distinct symbols fetched per rolling `rate_window_seconds` window (derived from Finnhub's ~60 calls/min free tier ÷ 3 calls/symbol) |
| `marketdata.finnhub.rate_window_seconds` | int | `60` | Rolling window (seconds) `symbols_per_minute` applies over |
| `marketdata.fundamentals.provider` | string | `finnhub` | Selects the active fundamentals source (`finnhub` \| `fmp`); read once at boot, not live |

### feature 102 — broker-state-reconciliation (`xstockstrat-trading`)

A lightweight periodic ticker (`StartReconciliationPoller`/`reconcileTick`) compares open orders/
positions against broker truth, self-heals benign propagation-delay drift, and halts on a genuine
mismatch (reusing feature 030's per-account halt mechanism, `HaltSource_HALT_SOURCE_RECONCILIATION`)
or escalates to feature 100's platform-wide `platform.trading_state=REDUCE_ONLY` on a rare systemic
finding. Both keys follow 101's own established "no config-service seed migration" pattern — read
live via `s.cfgW.GetFloat`/`GetInt` with the default supplied in Go code.

| Key | Type | Default | Description |
|---|---|---|---|
| `trading.reconciliation.interval_ms` | float | `60000` | Interval for the reconciliation poller (`reconcileTick`). Read live on every cycle. |
| `trading.reconciliation.grace_ticks` | int | `1` | Consecutive ticks a mismatch must persist before it's a real finding (not a benign propagation delay). |
| `trading.reconciliation.systemic_threshold_pct` | float | `0.5` | Share of accounts erroring/unprotected in one tick that escalates to `platform.trading_state=REDUCE_ONLY`. |

### feature 030 — stop-loss-bracket-orders (`xstockstrat-trading`, `xstockstrat-config`)

Automatic stop-loss/take-profit bracket orders on auto-sized entries (feature 023's `ComputePositionSize`
stop price becomes the bracket stop leg). `bracket_orders_enabled` was seeded `false` in production
(migration `013`), but config migration `029` (feature 189) set it to `true` to keep the bracket protection
that production was already running under the pre-heal key resolution. **Brackets are ON in production.** A protection-window watchdog (`StartBracketProtectionWatchdog`) flattens the position and
halts the account (persisted `broker_accounts.halted`) if a bracket is not confirmed `ACTIVE` within
`max_unprotected_seconds` of entry fill.

| Key | Type | Default (dev) | Default (production) | Description |
|---|---|---|---|---|
| `trading.risk.bracket_orders_enabled` | bool | `true` | `true` (migration `029`) | Master gate for automatic stop-loss/take-profit bracket orders on auto-sized entries |
| `trading.risk.take_profit_rr_multiple` | float | `2.0` | `2.0` | Reward-to-risk multiple for the take-profit leg; `0` disables the take-profit leg |
| `trading.risk.max_unprotected_seconds` | int | `30` | `30` | Provisional default — max seconds an auto-sized position may remain without a confirmed bracket before automatic flatten+halt |

### feature 023 — position-sizing-engine (`xstockstrat-trading`)

`ComputePositionSize` computes order quantity from account equity, ATR(14)-based stop distance,
signal confidence, and a portfolio concentration cap, activated whenever `PlaceOrder` receives
`qty <= 0`. The pre-existing warn-only `trading.risk.max_position_pct` (5%, `checkPortfolioRisk`)
is unchanged and coexists — it covers override-mode (explicit-qty) orders, which never reach the new
enforcing cap below.

| Key | Type | Default | Description |
|---|---|---|---|
| `trading.risk.max_risk_per_trade_pct` | float | `0.02` | Fraction of equity to risk per trade (auto-sized orders only) |
| `trading.risk.atr_multiplier` | float | `1.5` | Stop distance as a multiple of ATR(14) |
| `trading.risk.max_concentration_pct` | float | `0.10` | Max fraction of equity in any single auto-sized position (enforcing) |
| `trading.risk.sizing_enabled` | bool | `true` | Master gate; `false` rejects orders submitted without an explicit `qty` |

### feature 101 — exactly-once-order-intent (`xstockstrat-trading`)

Durable order-intent dedup + `UNKNOWN` uncertainty tracking for `PlaceOrder`/`ReplaceOrder`/
`CancelOrder`. Both keys follow the established local precedent of every other `trading.*` key
today: read live via `s.cfgW.GetFloat`/`GetInt` with the default supplied in Go code, no
config-service seed migration.

| Key | Type | Default | Description |
|---|---|---|---|
| `trading.order_intent.stale_multiplier` | float | `3.0` | Multiplier applied to `max(live trading.broker.timeout_ms, IBKRRequestTimeout)` to derive the PENDING-intent staleness threshold; floor-clamped in code to ≥1.5. |
| `trading.order_intent.sweep_interval_ms` | int | `5000` | Interval for `StartOrderIntentSweeper`'s proactive orphaned-`PENDING`-intent reclaim loop. |

### feature 100 — account-trading-halt-and-kill-switch (`xstockstrat-trading`, `xstockstrat-config`)

A new parallel config key, independent of the existing `platform.maintenance_mode` boolean
(which stays untouched — widening it in place was rejected as a confirmed fail-open bug on a
proto oneof type mismatch). Seeded per `trading_mode` (paper/live independently), not `all`, so
an operator can halt live trading during an incident while paper testing continues unaffected.

| Key | Type | Default | Description |
|---|---|---|---|
| `platform.trading_state` | string | `ACTIVE` | `ACTIVE` \| `REDUCE_ONLY` \| `HALTED`. Enforced in `xstockstrat-trading`'s `PlaceOrder`/`ReplaceOrder`; `CancelOrder` deliberately ungated. Write-time validated to the three literals in `xstockstrat-config`'s `SetConfig`. |

### feature 097 — opportunity-universe-unification (`xstockstrat-analysis`)

Config surface for the materialized opportunity queue (lazy compute-on-read + stale-while-revalidate + a daily refresh). The queue's independent signal ranking axis is the new scalar `analysis.opportunity.signal_rank_weight`. (Feature 134 note: `analysis.signals.source_weights` was **superseded** — per-source reliability weight lives on `ingest.SignalSource.reliability_weight` and both analysis read paths, the queue and the screener, read it via `ListSignalSources`. The key was then **removed entirely by feature 161** (migration 020), along with the config-service FLOAT_MAP validation machinery it was the sole consumer of.)

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.opportunity.max_universe_size` | int | `100` | Max candidates traced per compute; watchlist/held rank **above the cut** so a curated symbol is never truncated (FR-1). |
| `analysis.opportunity.valid_window_hours` | int | `24` | `valid_until` = the compute's session date + this window. |
| `analysis.opportunity.snooze_default_hours` | int | `24` | Default bounded "snooze until" when a SNOOZE carries no explicit timestamp. |
| `analysis.opportunity.signal_rank_weight` | float | `0.3` | Weight `w ∈ [0,1]` of the signal axis in the queue ORDER BY (OR-G); `rank = (1−w)·conviction + w·signal_axis`. |
| `analysis.opportunity.refresh_hour_utc` | int | `0` | Hour (UTC) of the configured **daily refresh** pass — a wall-clock refresh, **not** market close (holiday/DST/early-close drift expected). `0` = midnight is legitimate and is honoured. |

### feature 083 — opportunities-first UI revamp (`xstockstrat-portfolio`)

The Exposure surface groups positions by factor. marketdata exposes no `sector`, so factor is
sourced from an operator-defined symbol→factor map read via `WatchConfig` (`Watcher.FactorMap()`).

| Key | Type | Default | Description |
|---|---|---|---|
| `portfolio.exposure.factor_map` | string (JSON) | `"{}"` | JSON object mapping symbol → factor name for the Exposure screen's factor grouping. Unmapped symbols group as "Unclassified"; invalid JSON reads as an empty map. |

### feature 069 — strategy re-entry cooldown (`xstockstrat-analysis`)

Per-strategy re-entry cooldown so a rule-based strategy's `entry_rule` can't immediately refire on a symbol right after an exit. The per-strategy duration travels via the proto field `StrategyDefinition.cooldown_days` (explicit presence: unset → this default, explicit `0` → no cooldown, negative → rejected); this config key is only the platform-wide default applied when the field is unset.

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.strategy.default_cooldown_days` | int | `31` | Per-strategy default re-entry cooldown in calendar days when `StrategyDefinition.cooldown_days` is unset; `31` sits outside the IRS 30-day-each-side wash-sale window. `int_positive`: a platform-wide stored ≤ 0 reads as the default `31` — a per-strategy explicit-`0` (no cooldown) is unaffected because it travels via proto explicit presence, not this config read. |

### feature 068 — backtest results visualization (`xstockstrat-analysis`)

Every OK `RunBacktest` persists its full serialized result (`analysis.backtest_details`, migration `008`) so past runs stay visualizable via the `GetBacktest` RPC; eviction keeps the newest N detailed runs per strategy (summary rows in `backtest_runs` are never trimmed).

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.backtest.detail_retention_per_strategy` | int | `20` | Max persisted detailed runs per strategy; count-based eviction at insert, `int_positive`: a stored ≤ 0 reads as the default. |

### feature 065 — cross-stock score derivation (`xstockstrat-analysis`)

The headline strategy grade is derived from per-symbol (symbol × window) evidence cells (`analysis.backtest_run_symbols`, migration `007`) via trading-day evidence weighting + empirical-Bayes shrinkage toward a neutral 0.5 prior — so high grades are earnable only through breadth + duration across stocks, and a throwaway single-symbol run can never overwrite a well-evidenced grade. (Design-level narrative: `services/xstockstrat-analysis/docs/scoring.md`; binding invariants ANALYSIS-2/3.)

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.scoring.shrinkage_days` | int | `250` | Empirical-Bayes shrinkage pseudo-count `k` (trading days) toward the 0.5 prior; perfect evidence earns an A once total evidence `W ≥ 1.5·k`. `int_positive`: a stored ≤ 0 reads as the default. |
| `analysis.scoring.min_evidence_symbols` | int | `3` | Below this many distinct evidence symbols the grade is flagged `provisional`. |
| `analysis.scoring.min_evidence_days` | int | `500` | Below this many total evidence trading-days the grade is flagged `provisional`. |

### feature 064 — backtest debug diagnostics (`xstockstrat-analysis`)

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.backtest.max_range_days` | int | `730` | Max backtest range span in days (≈2 years). A `RunBacktest` whose `range` exceeds it is rejected with `INVALID_ARGUMENT`; an unset bound is defaulted to the last `max_range_days`. Applies to all callers. Bounds the always-included per-bar diagnostics to ~504 rows/symbol. |

### Alpaca API compliance audit — PR #699 (`xstockstrat-marketdata`)

| Key | Type | Default | Description |
|---|---|---|---|
| `marketdata.alpaca.adjustment` | string | `all` | Corporate-action adjustment for historical bars (`raw`/`split`/`dividend`/`all`); sent as `adjustment=` on every Alpaca bars request so splits/dividends do not distort backtest OHLCV. |

### feature 057 — backfill management UI (`xstockstrat-marketdata`)

| Key | Type | Default | Description |
|---|---|---|---|
| `marketdata.backfill.max_delete_days` | int | `0` | Max date-range span (days) a single scoped `DeleteBackfilledData` may cover; `0` = no window cap (current behavior). Whole-symbol deletes (no range) are exempt and double-confirmed in the UI (FR-5). |

### feature 062 — fundamentals signal producer (`xstockstrat-analysis`)

A daily background loop reads cached fundamentals via marketdata `GetFundamentalsMulti` (never FMP), scores, and emits `buy`/`sell`/`hold` `ExternalSignal`s through ingest. Analysis also gains a `PORTFOLIO_ENDPOINT` (gRPC `xstockstrat-portfolio:50052`) for the watchlist universe, and ingest migration `006_signal_source_type_derived` adds the `derived` source type.

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.fundsignal.enabled` | bool | `false` | Master gate for the producer loop; off by default |
| `analysis.fundsignal.run_interval_hours` | int | `24` | Hours between scheduled cycles |
| `analysis.fundsignal.universe_source` | string | `watchlists` | `watchlists` \| `explicit` \| `both` (watchlists union pends a global portfolio RPC; falls back to `explicit`) |
| `analysis.fundsignal.explicit_symbols` | string | `""` | Comma-separated symbols for the explicit universe |
| `analysis.fundsignal.max_symbols_per_run` | int | `200` | Cap on symbols scanned per cycle |
| `analysis.fundsignal.daily_call_budget` | int | `200` | Max cached `GetFundamentalsMulti` calls per cycle; ≤ `marketdata.fmp.daily_request_cap` (250) |
| `analysis.fundsignal.source_slug` | string | `fundamentals` | Slug of the registered `derived` signal source |
| `analysis.fundsignal.scoring_formula_id` | string | `""` | Optional 063 scoring formula id; empty → built-in default score |
| `analysis.fundsignal.buy_quantile` | float | `0.80` | Cross-sectional quantile ≥ → `buy` |
| `analysis.fundsignal.sell_quantile` | float | `0.20` | Cross-sectional quantile ≤ → `sell` |
| `analysis.fundsignal.min_conviction_to_emit` | float | `0.0` | Drop symbols below this score before emitting |
| `analysis.fundsignal.valid_days` | int | `90` | Emitted signal validity window in days |
| `analysis.fundsignal.startup_jitter_seconds` | int | `30` | One-shot `[0, N]`s jitter at producer loop entry to stagger concurrent redeploys (feature 156); presence-aware (`0` disables) |
| `analysis.fundsignal.retry_seconds` | int | `300` | Caught-cycle-error retry backoff for the durable schedule's `blocked_until_ms` (feature 156); presence-aware |

### feature 059 — fundamentals data source (`xstockstrat-marketdata`)

Establishes the `marketdata.<source>.enabled` convention (a source is off until its `enabled` key is flipped).

| Key | Type | Default | Description |
|---|---|---|---|
| `marketdata.fmp.enabled` | bool | `false` | Master gate for the FMP fundamentals source; off by default |
| ~~`secret.marketdata.fmp.api_key`~~ | — | — | **Removed by feature 076** (migration `009`). The FMP credential is now the `FMP_API_KEY` secret env var, matching Alpaca/JWT/MCP-agent. Credentials do not belong in config: values are plaintext and stream to every `WatchConfig` subscriber. No `secret://` resolver was ever built |
| `marketdata.fmp.cache_ttl_hours` | int | `24` | Hours a cached fundamentals row stays fresh before re-fetch |
| `marketdata.fmp.daily_request_cap` | int | `250` | Max FMP requests per UTC day (free Basic budget); <= 0 = zero budget (FMP disabled), large = effectively uncapped |
| `marketdata.fmp.base_url` | string | `https://financialmodelingprep.com` | FMP API base URL |
| `marketdata.fmp.metrics` | string | `core,extended` | Metric tiers to fetch (`core`, `extended`) |

### feature 060 — screener engine (`xstockstrat-analysis`)

| Key | Type | Default | Description |
|---|---|---|---|
| `analysis.screener.max_universe_size` | int | `100` | Max symbols a single `ScreenSymbols` scan may cover |
| `analysis.screener.max_duration_seconds` | int | `120` | Overall deadline for one screener scan |
| `analysis.screener.default_rank_limit` | int | `50` | Default ranked results returned when `rank_limit` is omitted |
| `analysis.screener.max_concurrent_formula_evals` | int | `4` | Max concurrent `ExecuteFormula` evals during a scan |

### feature 058 — watchlist management (`xstockstrat-portfolio`)

| Key | Type | Default | Description |
|---|---|---|---|
| `portfolio.watchlist.max_per_user` | int | `50` | Max watchlists a single user may own |
| `portfolio.watchlist.max_symbols_per_list` | int | `500` | Max symbols allowed in one watchlist |

### feature 049 Part B — MCP OAuth 2.1 edge auth (`xstockstrat-agent`)

| Key | Type | Default | Description |
|---|---|---|---|
| `agent.oauth.registration_enabled` | bool | `true` | Allow RFC 7591 Dynamic Client Registration at `/oauth/register` |
| `agent.oauth.allowed_redirect_uris` | string | `""` | Comma-separated exact redirect URIs; empty = require `https://` at registration only (no allow-any) |
