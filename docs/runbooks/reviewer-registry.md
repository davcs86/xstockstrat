# Reviewer Registry

Maps services and roles to review focus criteria. Consumed by `/sdd-review` to determine
which criteria apply during product-spec and impl-spec review. Not a GitHub PR assignment
list — this drives AI review focus, not notifications.

---

## Service Owners

| Service | Review Focus |
|---|---|
| `xstockstrat-trading` | Order execution correctness, broker API safety, fill detection, paper/live mode from the broker account, live gated by `LIVE_TRADING_ENABLED` and the trading scope, position limit enforcement |
| `xstockstrat-portfolio` | P&L calculation accuracy, position snapshot consistency, concurrent write safety |
| `xstockstrat-marketdata` | OHLCV ingestion integrity, TimescaleDB hypertable partitioning, Alpaca feed idempotency |
| `xstockstrat-indicators` | Formula sandboxing, numeric precision, timeout enforcement (`indicators.sandbox.timeout_ms`), no side-effects from formula execution |
| `xstockstrat-ingest` | Signal normalization correctness, idempotent ingestion, newsletter source schema stability |
| `xstockstrat-analysis` | Backtest reproducibility, strategy scoring determinism, no look-ahead bias |
| `xstockstrat-ledger` | Append-only invariant (no deletes or updates), event ordering, hypertable partition safety |
| `xstockstrat-identity` | JWT expiry and rotation, API key scoping, secret store integration (never plaintext secrets in config) |
| `xstockstrat-notify` | Stream delivery guarantees, backpressure handling, alert deduplication |
| `xstockstrat-config` | Config key naming (`<service>.<category>.<key>`), environment (`production`/`staging`) / global-per-user scoping, secret encryption + redaction, WatchConfig stream stability |
| `xstockstrat-ui` | Trading UI correctness, analytics display accuracy, config mutation safety, Connect-RPC call safety, environment (`production`/`staging`) scope correctness, no secret values rendered in UI, no direct DB access (except audit log) |
| `xstockstrat-agent` | MCP tool contract stability (name, parameters, return shape) and `docs/runbooks/mcp-tools.md` parity; tool-count statements kept in sync across all six inventory surfaces; OAuth 2.1 edge-auth correctness and statelessness (no in-memory store — `instance_count > 1` must stay safe); admin `x-access-scope` forwarded only by the management tools; no secret values in tool output or the internal tool catalog |
| `packages/proto` | Field number uniqueness, backward compatibility (no field removal or type change without deprecation), naming conventions |

---

## Role Reviewers

| Role | Scope | Review Criteria |
|---|---|---|
| Platform Lead | Cross-service architecture, new service additions, port assignments | Port uniqueness, service registry consistency, inter-service dependency graph correctness |
| DBA | All database schema changes | Migration NNN numbering (no gaps, no conflicts), up+down pair present, hypertable partitioning strategy, index correctness, run-order compliance with `scripts/db-migrate.sh` |
| Proto Reviewer | All `.proto` file changes | Field number uniqueness per message, no breaking changes without deprecation comment, `buf lint` passes, `buf breaking` passes against dev trunk, BSR publication readiness |
| Security | Identity, API keys, secrets, auth scope | Secrets in config MUST be encrypted at rest (`value_encrypted`, AES-256-GCM under `CONFIG_SECRETS_ENCRYPTION_KEY`), redacted at every read edge (`WatchConfig`/`GetConfig`/`ListKeys`, config-ui/agent), decryptable only via the `GetSecret` RPC gated by the `x-internal-caller` allow-list, and `is_secret` must be row-authoritative on write (feature 147 — the `secret.*` prefix is retired); `CONFIG_SECRETS_ENCRYPTION_KEY` remains a bootstrap env var. JWT claims minimal, API key scoping correct, new credential wiring follows `docs/runbooks/add-data-source.md` § "Wiring a New Vendor Credential Through Deploy" and `docs/patterns/config-governance.md` Rule 6 |

---

## Step Category → Reviewer Roles

Machine-readable governance matrix used by `/sdd-review` to assign reviewers per step.

| Step Category | Reviewer Roles |
|---|---|
| `proto` | Proto Reviewer + service owner(s) of all affected services |
| `proto-gen` | Inherited from the immediately preceding `proto` step (same reviewers) |
| `migration` | DBA + service owner of the service owning the migration |
| `service` | Service owner of the service being modified |
| `config` | Service owner of the service adding/changing the config key |
| `test` | Service owner of the service being tested |
| `docs` | None |

---

## Notes

- This file is a **snapshot source** for `/sdd-spec`. When `/sdd-spec` runs, it reads this
  file and writes a stable `## Reviewers` table into `feature.md`. That snapshot is what
  governs the feature's review criteria, even if this registry later changes.
- To pick up registry changes for an in-flight feature, re-run `/sdd-spec <slug>`, which
  overwrites the snapshot.
- GitHub handles are intentionally omitted. This registry drives AI review criteria, not
  PR assignments. Team handles belong in an external roster tool.
