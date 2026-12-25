# Database Conventions

**Primary DB**: TimescaleDB (PostgreSQL extension). All services use their own schema.

## Schema & Hypertable Map

| Service | Schema | Hypertable | Partition By |
|---|---|---|---|
| xstockstrat-marketdata | marketdata | ohlcv | time (30 day chunks; pre-feature-153 chunks stay 1 day — see below) |
| xstockstrat-marketdata | marketdata | quotes | time (1 hour chunks) |
| xstockstrat-ledger | ledger | events | time (1 day chunks) |
| xstockstrat-trading | trading | orders | time (1 day chunks) |
| xstockstrat-portfolio | portfolio | snapshots | time (1 day chunks) |
| xstockstrat-ingest | ingest | newsletter_signals | ingested_at (7 day chunks) |

This map is hypertables only; each service's `CLAUDE.md` § Database is authoritative for plain
tables (e.g. `marketdata.ohlcv_remediation_003`, a one-shot audit table added by feature 080's
`003_canonicalize_ohlcv_timeframe` migration — see `services/xstockstrat-marketdata/CLAUDE.md`).
`portfolio.watchlist_signal_expiry` (portfolio migration `018`, feature 281) is likewise a plain table, and
the portfolio `backfill-signal-expiry` subcommand reads `ingest.newsletter_signals` read-only (cross-schema).
The only migration-time cross-schema read is analysis `029_seed_fundamentals_blend_strategy`, which reads
`identity.users` once to find its owner (feature 335, operator-mandated) — it is why identity must migrate before analysis.
New migrations resolve the seed owner by `SEED_USER_ID`, never by `admin@localhost` (IDENTITY-15).
`identity.external_identities` (identity migration `007`, feature 345) is a plain table: the SSO links, PK
`(issuer, subject)` and `UNIQUE (issuer, user_id)`.
`notify.webhook_deliveries` (notify migration `004`, feature 334) is a plain table: the outbound webhook delivery queue.

The `marketdata.ohlcv` chunk interval was widened from 1 day to **30 days** by feature 153's
`004_widen_ohlcv_chunk_interval` migration (`set_chunk_time_interval`, future-only — pre-existing
1-day chunks age out); `services/xstockstrat-marketdata/CLAUDE.md` § Database and
`docs/runbooks/ohlcv-lock-budget-tuning.md` are authoritative for the why (lock-table budget on the
400-day bars scan).

## Migration tooling

Orchestrated by `scripts/db-migrate.sh` using **golang-migrate**. State is tracked in a `schema_migrations` table inside each service's schema so re-runs only apply new files.

**Run order** (dependency-respecting): `config → ledger → identity → marketdata → trading → portfolio → notify → ingest → indicators → analysis`

On DigitalOcean, the `db-migrator` PRE_DEPLOY job runs automatically on every deploy.

## Adding a new migration

1. Create `services/<service>/migrations/NNN_description.up.sql` — NNN is the next integer after `ls services/<service>/migrations/ | sort | tail -1`.
   Migrations are **forward-only**: golang-migrate applies only versions above the stored one, so a
   number at or below the target branch's maximum is skipped on every persistent database. Take the
   next free NNN **at merge**: numbers written in `merge-order.md` are advisory, so renumber before
   merge, never after. CI enforces it (`migration-order-gate`). This narrows the pre-assignment
   pattern in `docs/roadmap/ledger/insights.md:900`: pre-assigned numbers are a plan, re-checked
   against the base maximum at merge.
2. Create matching `NNN_description.down.sql` (rollback SQL, or a stub comment if rollback is not supported).
3. **Never edit an applied `.up.sql`** (committed to `main-dev`) — add a new numbered migration instead.
   `migration-order-gate` also refuses a modified or deleted merged `.up.sql`, comment and typo fixes
   included; the escape is a new numbered file.
4. Test locally: `./scripts/db-migrate.sh`

### Migration header directives (feature 224)

Both are read from the **first 5 lines** of an `.up.sql`:

- **`-- requires-env: VAR[,VAR...]`** — `scripts/render-migrations.sh` (called by `db-migrate.sh up`)
  renders the file with `envsubst` restricted to exactly those variables, so `$$` blocks and `$1`
  placeholders survive; each named variable must be set and non-empty or the run fails naming it.
  Files without the header are copied verbatim. A file that embeds a value (e.g. `SEED_USER_ID`)
  should also guard unconditionally against an unrendered `${…}` (see ingest `013`, analysis `026`).
  Any job that runs migrations (the `db-migrator` PRE_DEPLOY job included) must carry those env vars.
- **`-- contract-of: services/<svc>/migrations/<NNN_expand>.up.sql`** — marks a contract migration.
  `scripts/check-migration-contract.py` refuses it unless the named expand file is already on
  `origin/main` **and** is not added by the same change: ship the expand, deploy, then contract.

**Expand and contract up-files must be idempotent** on both the expanded and the contracted schema
(`IF NOT EXISTS`, `to_regclass` guards, one-shot `DO` blocks, `IS NULL`-guarded backfills), because
the `migration-rerun` job replays them. `db-migrate.sh up` never recovers a dirty service; it prints
the recovery and exits 1 (§ Contract migration recovery).

**CI jobs** (`.github/workflows/ci.yml`, on `migrations`/`ci` path changes):

- `migration-rerun` — runs `scripts/migration-rerun.py` in the `scripts/Dockerfile.migrate` image
  against a fresh TimescaleDB: migrates to the pre-224 versions, loads fixtures, applies the rest, then
  re-applies the feature-224 expand and feature-225 contract up-files (indicators `007`, ingest
  `013`/`014`, analysis `026`/`027`) a second time and asserts the N-1 trigger count is 0. It then
  proves the contract downs are refused and leave the state dirty, that the dirty guard blocks
  `db-migrate.sh up` until the printed `migrate force <prev>`, runs `scripts/migration-assertions/*.sql`, and
  executes the indicators write SQL against a schema without `is_public` (feature 225 AC-11). Pass 4
  (feature 279) runs an older copy of the tree whose marketdata dir lacks its newest file and proves
  the clean-ahead skip and the dirty-ahead refusal (§ Contract migration recovery, *Ahead rule*).
  Older up-files are not replayed — many are not idempotent (defect report
  `docs/reports/2026-10-07-db-migrate-dirty-recovery-replay-unsafe-defect.md`).
- `migration-contract-gate` — PR-only; runs `scripts/check-migration-contract.py` against the base
  branch.
- `migration-order-gate` — PR-only; runs `scripts/check-migration-order.py` against the base branch.
  It refuses a new NNN at or below the base maximum, a duplicate NNN, and a modified or deleted merged
  up-file. Verdicts: a promotion PR (`main-dev` → `main`, same repository) passes by construction;
  every other PR into `main` runs with `--forbid-new`, so a hotfix carries no migration and a schema
  fix ships through `main-dev` and a promotion. The cost: an urgent production schema fix forces
  promotion of all unpromoted `main-dev` work. Two PRs can still each take the same next number
  against a stale base; branch protection "require branches to be up to date" on `main-dev` and
  `main` closes that, and golang-migrate fails loudly on a duplicate version if it slips through.

### Contract migration recovery

- **Guard.** `db-migrate.sh up` calls `scripts/migration-dirty-guard.sh` (shipped in the migrator
  image by `scripts/Dockerfile.migrate`) for a dirty service and then exits 1. There is no automatic
  recovery for any service. Exit 3 prints a recovery; exit 2 means none can be computed (unparsable
  version, no up-file for the dirty version, an unparsable file name).
- **Recovery (a ratchet)** for a service dirty at version `n` (the guard prints the exact command).
  Read the dirty file first — a data (DML) file that already took effect applies twice, without
  error, when replayed. Then run the printed command: `migrate -path
  services/xstockstrat-<svc>/migrations -database
  "$DATABASE_URL&x-migrations-table=<svc>_schema_migrations" force <prev>` (`?` when the URL has no
  query string), where `<prev>` is the highest existing version below `n` (gaps are skipped), or
  `TRUNCATE public.<svc>_schema_migrations` when the dirty file is the service's first; then
  `scripts/db-migrate.sh up`. Only if that `up` fails with "already exists" in version K (the dirty
  version, then the next one) and every effect of K is verified present: `force K` and `up` again.
  Never force forward on doubt — a forced version is skipped for good, which is how seed files get
  lost. For a contract or prune file verify the effect, not that objects exist. Use `migrate force`,
  never `db-migrate.sh force` (it forces every service to its highest version). `db-migrate.sh` has
  no `down`, so a contract down — which always raises (`irreversible contract`) and leaves the state
  dirty — is reachable only via a raw `migrate goto`.

  `force 0` printed for a `000`-based service dirty at version 1 is ordinary previous-version
  recovery, not the removed replay-from-zero path.

  Accepted cost: a dirty row stops every later migrator run — the PRE_DEPLOY job and DigitalOcean's
  automated rollback deploy included — until an operator runs the printed command.
- **Ahead rule (feature 279).** Before the guard, `db-migrate.sh up` runs
  `scripts/migration-ahead-check.sh` (also in the migrator image, so DO's PRE_DEPLOY job and the homelab
  migrator behave the same). A **clean** service whose database version is newer than the image's
  highest up-file is skipped (`[ahead]`) — the rollback case, where an older release's migrator runs
  against a schema a newer release already migrated. A **dirty** one is refused
  (the older image cannot see the newer file's contract header); recover with the newer release's files
  (the printed `force <n-1>` — `n-1` assumes the newer release has no gap below `n`), then fix forward. An unparsable version, an unparsable filename, or a
  numeric version with no up-files fails closed. Migrations must therefore stay backward-compatible with
  the previous release: a rollback restores images, not schema.
- **Adjacency convention.** A contract migration directly follows its expand file (analysis `027`
  contracts `026`, ingest `014` contracts `013`). Otherwise a refused down lands dirty at a
  non-expand version, and `force <n-1>` replays a file nobody has proven replay-safe.

## Connection pooling (PgBouncer)

Staging and production share **one** managed cluster (`xstockstrat`, plan `db-s-1vcpu-1gb`, single
node) — two databases on ~22 usable connections. The per-service pool budget below (§ root
`CLAUDE.md`) sums to 20 *per environment*, sized as if one environment owned the cluster. During a
rolling deploy DigitalOcean runs old + new replicas concurrently, briefly doubling a service's
connections; with both environments deploying at once (the daily promotion) this overruns the shared
limit and Postgres returns `53300 remaining connection slots are reserved…`. A service that connects
without retry (config's `SELECT 1`) then exits non-zero, failing its readiness probe and triggering
an auto-rollback.

To absorb that spike, the six **stateless-query** Go/Python services route through DigitalOcean's
transaction-mode connection pool (PgBouncer) instead of the direct cluster port:

| Route | Port | Services |
|---|---|---|
| **Pooled** (PgBouncer transaction mode) | `:25061`, pool `staging` / `production` (one per database) | trading, portfolio, marketdata (Go) · indicators, ingest, analysis (Python) |
| **Direct** | `:25060` | config, ledger, identity, notify, ui · the `db-migrator` job |

Transaction pooling returns a backend connection to the pool after each transaction, so many idle
client-pool connections multiplex onto a handful of backends — removing the deploy-time spike.

**Why the split (do not pool these):**

- **`LISTEN`/`NOTIFY` is incompatible with transaction pooling.** `config` runs `LISTEN
  config_changed` and `ledger` holds a dedicated listener connection (`internal/notifier`) — both need a
  session-pinned connection, so they stay **direct**.
- **golang-migrate needs session-level advisory locks + DDL**, so the `db-migrator` job stays
  **direct**.

**Driver requirements — gated behind the `DB_PGBOUNCER` env var** (set only on the pooled services;
the direct path is unchanged, so production and the direct services are untouched):

| Driver | Requirement when `DB_PGBOUNCER=true` | Where |
|---|---|---|
| pgx (Go) | `cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec` — unnamed statements, safe per-transaction | `services/xstockstrat-{trading,portfolio,marketdata}/internal/repository/pool.go` |
| asyncpg (Python) | `statement_cache_size=0` | `services/xstockstrat-{indicators,ingest,analysis}/app/main.py` |
| node-postgres (Node) | none (no server-side prepared statements by default) | — |

**`DB_POOL_MAX` is not set on the pooled services.** Behind a transaction pool it bounds only the
client→PgBouncer connection count, not backend slots — so it's left at the code default (2, via
`defaultMaxConns` in pgx / the `"2"` fallback in `asyncpg.create_pool`). The backend cap for the six
pooled services is the pool's own `size`, not `DB_POOL_MAX`; raising `DB_POOL_MAX` there is a safe
concurrency knob that does not consume cluster slots. Only the **direct** services (`config`, `ledger`,
`identity`, `notify`, `ui`) still set `DB_POOL_MAX`, and theirs are the real backend-slot budget.

**Analysis has a second, fixed client pool** (feature 367): the pipeline job graph's control operations
use a pool of size 2, behind the same PgBouncer pool, so it adds no backend slot. Its `SKIP LOCKED` row
locks and `SET LOCAL statement_timeout` are transaction-scoped and so work through transaction pooling;
`LISTEN`/`NOTIFY` and session advisory locks do not, and the job graph uses neither.

**Both environments are pooled.** Each database has its own transaction-mode pool on the cluster —
`staging` (db `xstockstrat-staging`, wired in `.do/app.dev.yaml`) and `production` (db
`xstockstrat-production`, wired in `.do/app.yaml`) — and both use the `:25061/<pool-name>` URL +
`DB_PGBOUNCER=true` for the same six services. Pool size is small (5) because transaction mode needs
only a few backends per pool and the two pools share the cluster with the direct services; raise it
only after re-checking the ~22-slot cluster budget.

## Node DB TLS (fail-closed)

The three direct Node `pg.Pool` callers (identity, notify, and the ui config-ui audit
route) build their pool from `resolveDbConnection(DATABASE_URL, DATABASE_CA_CERT)` in `dbTls.ts`
(`services/xstockstrat-{identity,notify}/src/dbTls.ts`,
`services/xstockstrat-ui/src/lib/server/dbTls.ts`, byte-identical; feature 266). The Go ledger and
config apply the same rules in `services/xstockstrat-{ledger,config}/internal/dbtls` (byte-identical;
`PoolConfig`/`ConnConfig`, the only constructors of their database configs; features 393, 396). Rules, in order:

1. `DATABASE_URL` unset or unparseable → refuse.
2. `sslmode` given more than once → refuse.
3. Any other `ssl*` parameter, or `uselibpqcompat`, → refuse (TLS is configured only by `DATABASE_CA_CERT`).
4. `sslmode=disable` exactly → plaintext (local compose only). This carve-out is DB-only and never
   relaxes gRPC mTLS.
5. Otherwise `DATABASE_CA_CERT` is required (refuse when absent); `sslmode` is stripped from the URL
   and the pool gets `ssl: { rejectUnauthorized: true, ca }` (Go: `sslmode` is forced to
   `verify-full` with the CA as `RootCAs` on the config and every fallback host).

A refusal makes the four backend services exit at boot naming the variable; the ui audit route logs
it and returns a generic 500. The six PgBouncer-pooled Go/Python services and the `db-migrator` job
are out of scope.

## Approval

DB schema migrations require DBA review + service owner approval (see `docs/runbooks/approval-flow.md`).
