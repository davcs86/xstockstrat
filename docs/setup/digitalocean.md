# DigitalOcean Account & App Platform Setup

## Quick start — interactive skill (recommended)

Run the following in a Claude Code session to be guided through every step interactively:

```
/digitalocean-setup
```

The skill detects what is already done via live `doctl` and `gh` queries, skips completed steps,
and uses `gh secret set` to wire GitHub Actions secrets automatically.
Resume from a specific step with `/digitalocean-setup <step-number>` (1–9).

The manual steps below are kept as a reference for edge cases and troubleshooting.

---

This runbook walks through creating and configuring the DigitalOcean infrastructure that hosts all 13 xstockstrat services. Two App Platform deployments exist — one for paper trading (dev, `main-dev` branch) and one for live trading (prod, `main` branch).

---

## Overview

| Resource | Purpose |
|---|---|
| App Platform (staging) | Hosts all 13 services; paper trading; deploys from `main-dev` |
| App Platform (production) | Hosts all 13 services; live trading; deploys from `main` |
| Managed PostgreSQL 18 (×1) | Single TimescaleDB cluster (`xstockstrat`) with two logical databases: `xstockstrat-staging` and `xstockstrat-production` |
| GitHub Actions | CI/CD; auto-deploys on push to `main-dev` or `main` via `doctl` |

Architecture spec files:
- `.do/app.dev.yaml` — staging app definition (paper trading, `basic-xxs`/`basic-xs` instances)
- `.do/app.yaml` — production app definition (live trading, `basic-xs` / `basic-s` instances)

> **Sizing:** Both apps run on the Basic tier. See
> `docs/runbooks/infra-cost-reduction.md` for the per-service slug map and
> sizing constraints.

---

## Key Identifiers

Two separate IDs are needed for each environment. They serve different purposes and come from different places.

| Identifier | What it is | How it's created | Where it's used |
|---|---|---|---|
| **App ID** (`$DO_DEV_APP_ID`, `$DO_PROD_APP_ID` shell variables) | Identifies a specific App Platform application — the deployed unit containing all services, workers, and jobs defined in the app spec | Returned by `doctl apps create` | Manual `doctl apps update` / `list-deployments` / `logs`. The deploy workflows **look the app up by its spec `name:`**, so the app ID is not a GitHub secret (feature 286) |
| **Project ID** (`digitalocean.PROJECT_ID` in `secrets/<env>.enc.yaml`; legacy `DO_DEV_PROJECT_ID` / `DO_PROD_PROJECT_ID`) | Identifies a DO Project — an organizational folder that groups resources across any DO product (apps, databases, droplets, etc.) for billing and console grouping | Returned by `doctl projects create` | `doctl projects resources assign` — to place the app into a project; has no effect on how the app runs |

The relationship looks like this:

```
DO Project (xstockstrat-staging)        ← identified by DO_DEV_PROJECT_ID
  └── App (xstockstrat-staging)         ← identified by DO_DEV_APP_ID
        ├── service: xstockstrat-trading
        ├── service: xstockstrat-config
        ├── ...
        └── database: db
```

**Important:** the DO app spec (`app.yaml`) has no `project_id` field — DO does not support setting project membership in the spec YAML. Project assignment is always a separate CLI call after the app exists:

```bash
doctl projects resources assign "$PROJECT_ID" --resource "do:app:$APP_ID"
```

The deploy workflow (`.github/workflows/deploy.yml`) runs this step automatically on every deploy using the `DO_DEV_PROJECT_ID` / `DO_PROD_PROJECT_ID` GitHub secrets.

---

## Prerequisites

- GitHub repo `<your-org>/xstockstrat` is your source of truth
- You have already cloned the repo locally and have `.env.example` ready to copy
- `doctl` CLI installed (see Step 2)
- `gh` CLI installed and authenticated (`gh auth login`)
- All Alpaca credentials ready (see `docs/setup/alpaca.md`)
- All Grafana Cloud OTLP credentials ready (see `docs/setup/grafana-cloud.md`)

---

## Step 1 — Create a DigitalOcean Account

1. Go to **digitalocean.com** and click **Sign Up**.
2. Complete email verification.
3. Add a payment method (credit card or PayPal). DigitalOcean charges by usage — both apps run Basic-tier instances (`basic-xxs`/`basic-xs`/`basic-s`); see `docs/runbooks/infra-cost-reduction.md` for sizing.
4. Optionally, add a spending limit under **Billing → Spending Limit** to prevent surprise charges.

> **Tip:** Create a team if multiple people will manage the infra: **Settings → Teams → Create Team**.

---

## Step 2 — Install and Authenticate doctl CLI

`doctl` is the DigitalOcean CLI used by both local setup and GitHub Actions.

```bash
# macOS
brew install doctl

# Linux (snap)
sudo snap install doctl

# Linux (manual)
curl -sL https://github.com/digitalocean/doctl/releases/latest/download/doctl-<version>-linux-amd64.tar.gz | tar xz
sudo mv doctl /usr/local/bin
```

Authenticate with a Personal Access Token (PAT):

1. DigitalOcean console → **API → Tokens → Generate New Token**
2. Name: `xstockstrat-operator`; Scopes: **Read + Write**. This is your own `doctl` login for the one-time setup below (it creates the cluster, apps and projects). The CI deploy token is a separate, custom-scoped token — see Step 9.
3. Copy the token immediately — it is only shown once
4. Run:
   ```bash
   doctl auth init
   # Paste the token when prompted
   ```
5. Verify authentication:
   ```bash
   doctl account get
   ```

---

## Step 3 — Create the Managed PostgreSQL Database Cluster

A single PostgreSQL 18 cluster (`xstockstrat`) hosts two logical databases — `xstockstrat-staging` and `xstockstrat-production`. Both environments share CPU, RAM, and IOPS, but data is fully isolated at the database level.

| Environment | Cluster | Database | App spec reference |
|---|---|---|---|
| Staging (dev) | `xstockstrat` | `xstockstrat-staging` | `.do/app.dev.yaml` (`cluster_name: xstockstrat`, `db_name: xstockstrat-staging`) |
| Production | `xstockstrat` | `xstockstrat-production` | `.do/app.yaml` (`cluster_name: xstockstrat`, `db_name: xstockstrat-production`) |

### 3a. Create the cluster

Via console: **Databases → Create Database**

```
Engine:  PostgreSQL 18
Region:  NYC1 (matches app.yaml region: nyc)
Name:    xstockstrat
Plan:    Production (shared by both environments — size up accordingly)
```

Or via doctl:

```bash
doctl databases create xstockstrat \
  --engine pg \
  --version 18 \
  --region nyc1 \
  --size db-s-2vcpu-4gb \
  --num-nodes 2
```

Wait for the cluster to become **online** (3–5 minutes).

### 3b. Create the two databases inside the cluster

```bash
# Retrieve the cluster ID
CLUSTER_ID=$(doctl databases list --no-header --format ID,Name | awk '/xstockstrat/{print $1}')

doctl databases db create $CLUSTER_ID xstockstrat-staging
doctl databases db create $CLUSTER_ID xstockstrat-production
```

Or via console: **Databases → xstockstrat → Users & Databases → Databases tab → Add database** (repeat for each).

### 3c. Enable the TimescaleDB extension on both databases

Connect to each database using its connection string from **Databases → xstockstrat → Connection Details** (select the database from the dropdown):

```bash
psql "postgresql://doadmin:<password>@<host>:25060/xstockstrat-staging?sslmode=require"
```

```sql
CREATE EXTENSION IF NOT EXISTS timescaledb;
-- Verify:
SELECT extname, extversion FROM pg_extension WHERE extname = 'timescaledb';
```

Repeat for `xstockstrat-production`.

> **Important:** The TimescaleDB extension must be enabled on **each database** before running `scripts/db-migrate.sh`. All hypertable creation in the migrations depends on this extension.

### 3d. Note the connection strings

DigitalOcean injects the correct per-database `DATABASE_URL` into each app once the cluster is attached with a `db_name` (Step 8). The URL will point to the specific database, not `defaultdb`.

---

## Step 4 — Connect GitHub to DigitalOcean

App Platform pulls code from GitHub. Authorize once:

1. DigitalOcean console → **Apps → Create App**
2. Source: **GitHub** → **Authorize DigitalOcean** (grants read access to repos)
3. Select repo: `<your-org>/xstockstrat`

You do not need to complete the app creation wizard — cancel after authorization. The actual app creation is done via `doctl` in Step 5.

---

## Step 4.5 — Make GHCR Packages Public

All Docker images are pushed to GitHub Container Registry (GHCR) at `ghcr.io/davcs86/xstockstrat/<service>` by the CI `docker-build` job on every push to `main-dev` or `main`. App Platform pulls them using `registry_type: GHCR` in the app spec — no separate registry credential is needed when packages are public.

After the first CI push runs (Step 9 triggers it), make all 15 packages public so DO App Platform can pull without credentials:

1. Go to **GitHub → davcs86 → Packages**
2. For each `xstockstrat-<service>` package → **Package settings → Change visibility → Public**

> **Tip:** Packages are created automatically on first push. Run the first CI job (push to `main-dev` after Step 9) before attempting to change visibility.

---

## Step 5 — Create the Dev App (Paper Trading)

The dev app deploys from `main-dev`, runs all services in `TRADING_MODE=paper`, and uses cheaper `basic-xs` instances.

> **Prerequisite:** Push to `main-dev` first and wait for the CI `docker-build` job to complete before running `doctl apps create`. The app spec references GHCR images by commit SHA; the first deploy will fail if no images have been pushed yet.

The app spec contains `YOUR_GITHUB_ORG`, `YOUR_IMAGE_TAG` and `YOUR_VPC_ID` as placeholders. In normal CI-driven deploys these are substituted automatically by the deploy workflow. For the initial manual creation, substitute `YOUR_GITHUB_ORG` and `YOUR_VPC_ID` — the CI workflow handles the image tag on subsequent deploys. `YOUR_VPC_ID` is the VPC of the cluster from Step 3, which the app must join to reach the database (requires `brew install yq jq`):

```bash
SPEC=.do/app.dev.yaml bash scripts/do-db-cluster.sh lookup > /tmp/xstockstrat-db.env
CLUSTER_ID=$(sed -n 's/^cluster_id=//p' /tmp/xstockstrat-db.env)
VPC_ID=$(sed -n 's/^vpc_id=//p' /tmp/xstockstrat-db.env)
sed -e "s|YOUR_GITHUB_ORG|<your-github-org>|g" -e "s|YOUR_VPC_ID|$VPC_ID|g" .do/app.dev.yaml > /tmp/app.dev.yaml
export DO_DEV_APP_ID=$(doctl apps create --spec /tmp/app.dev.yaml --format ID --no-header)

# Make the new app a trusted source of the cluster (no-op if it already is):
bash scripts/do-db-cluster.sh trust "$CLUSTER_ID" "$DO_DEV_APP_ID"
```

Keep the **App ID** (`$DO_DEV_APP_ID`) for the manual commands below; retrieve it later with `doctl apps list`.

**What the dev spec configures:**

| Setting | Value |
|---|---|
| Branch | `main-dev` |
| `deploy_on_push` | `false` (GitHub Actions handles deploys) |
| `TRADING_MODE` | `paper` |
| `ALPACA_PAPER` | `true` |
| `ALPACA_BASE_URL` | `https://paper-api.alpaca.markets` |
| Instance size (Go/Node services) | `basic-xxs` (512 MB — `trading`, `portfolio`, `marketdata`, `ledger`, `identity`, `notify`) |
| Instance size (Python/UI services) | `basic-xs` (1 GB — `ingest`, `analysis`, `agent`, `ui`); `basic-s` (2 GB) for `indicators` |
| xstockstrat-config instance size | `basic-s` (WatchConfig streaming needs more headroom) |
| Database | Managed PostgreSQL attached as `xstockstrat` (and its VPC, via `vpc:`) |

Inter-service routing uses DigitalOcean private networking: `${xstockstrat-config.PRIVATE_URL}`, `${xstockstrat-ledger.PRIVATE_URL}`, etc. These resolve automatically within the App Platform private network — no manual configuration needed.

---

## Step 6 — Create the Prod App (Live Trading)

The prod app deploys from `main`, runs all services in `TRADING_MODE=live`, and uses `basic-xs` instances (`basic-s` for `xstockstrat-config`, which needs the raised idle timeout for `WatchConfig` streaming, and for `xstockstrat-indicators`, whose 2 GB bounds the formula sandbox's memory).

> **Prerequisite:** Ensure CI has pushed images to GHCR from the `main` branch before creating the prod app. Check `https://github.com/davcs86?tab=packages` or the `docker-build` workflow run. The first CI push happens automatically when `main-dev` is promoted via the `/promote` workflow.

Production is normally created by the **Prod — bring up** workflow (`prod-up.yml`), which renders the spec, attaches the cluster's VPC and adds the trusted source for you (see `docs/runbooks/infra-cost-reduction.md`). For a manual first creation, substitute `YOUR_GITHUB_ORG` and `YOUR_VPC_ID` the same way as Step 5:

```bash
SPEC=.do/app.yaml bash scripts/do-db-cluster.sh lookup > /tmp/xstockstrat-db.env
CLUSTER_ID=$(sed -n 's/^cluster_id=//p' /tmp/xstockstrat-db.env)
VPC_ID=$(sed -n 's/^vpc_id=//p' /tmp/xstockstrat-db.env)
sed -e "s|YOUR_GITHUB_ORG|<your-github-org>|g" -e "s|YOUR_VPC_ID|$VPC_ID|g" .do/app.yaml > /tmp/app.yaml
export DO_PROD_APP_ID=$(doctl apps create --spec /tmp/app.yaml --format ID --no-header)
bash scripts/do-db-cluster.sh trust "$CLUSTER_ID" "$DO_PROD_APP_ID"
```

**What the prod spec configures:**

| Setting | Value |
|---|---|
| Branch | `main` |
| `deploy_on_push` | `false` |
| `TRADING_MODE` | `live` |
| `ALPACA_PAPER` | `false` |
| `ALPACA_BASE_URL` | `https://api.alpaca.markets` |
| Instance size (most services) | `basic-xs` |
| xstockstrat-config instance size | `basic-s` (WatchConfig streaming above 60s idle timeout requirement) |
| Database | Managed PostgreSQL (production-tier cluster) |

> **Why `basic-s` for xstockstrat-config?** The `WatchConfig` gRPC streaming RPC holds long-lived connections. App Platform's HTTP proxy enforces a 60-second idle timeout on `*-xs` plans; the `*-s` sizes raise this limit, preventing premature stream termination for subscribers.

---

## Step 7 — Set Secret Environment Variables

The app YAML files contain non-secret environment variables only. Secrets must be set separately so they are never committed to git.

Secrets to set on **both** dev and prod apps:

### Alpaca credentials
Set on: `xstockstrat-trading`, `xstockstrat-marketdata`, `xstockstrat-ingest`

Like the broker encryption key below, these are injected at deploy time via GitHub Actions secrets (not via `doctl apps update --set-env`) because `doctl apps update --spec` resets DO UI-set secrets to empty on each deploy. Use **paper** keys for dev and **live** keys for prod.

Add four GitHub Actions secrets (see Step 9):

- `DEV_ALPACA_API_KEY` / `DEV_ALPACA_API_SECRET` — paper trading credentials
- `PROD_ALPACA_API_KEY` / `PROD_ALPACA_API_SECRET` — live trading credentials

The deploy workflows substitute them into the app spec at deploy time via the `YOUR_DEV_ALPACA_API_KEY` / `YOUR_DEV_ALPACA_API_SECRET` (dev) and `YOUR_PROD_ALPACA_API_KEY` / `YOUR_PROD_ALPACA_API_SECRET` (prod) placeholders.

### Fundamentals credentials (FMP, Finnhub)
Set on: `xstockstrat-marketdata`

`xstockstrat-marketdata` supports two switchable fundamentals providers
(`marketdata.fundamentals.provider`, feature 129) — FMP and Finnhub — each with its own optional
credential. Both pipelines are off by default (`marketdata.fmp.enabled` / `marketdata.finnhub.enabled`
default to `false`), so either key can be left unset until you're ready to enable that provider.
Unlike Alpaca, there's no required-guard on either: an empty key deploys fine as long as the
corresponding `.enabled` key stays `false`.

- **FMP** — sign up for FMP's free "Personal Use" Basic plan at financialmodelingprep.com. Add
  `DEV_FMP_API_KEY` and `PROD_FMP_API_KEY` as GitHub Actions secrets (see Step 9) — they
  substitute into the `YOUR_DEV_FMP_API_KEY` / `YOUR_PROD_FMP_API_KEY` placeholders.
- **Finnhub** — sign up for Finnhub's free tier at finnhub.io (no credit card required). Add
  `DEV_FINNHUB_API_KEY` and `PROD_FINNHUB_API_KEY` as GitHub Actions secrets (see Step 9) — they
  substitute into the `YOUR_DEV_FINNHUB_API_KEY` / `YOUR_PROD_FINNHUB_API_KEY` placeholders.

> **Adding a third fundamentals provider (or any new vendor credential) later?** See
> `docs/runbooks/add-data-source.md` § Wiring a New Vendor Credential Through Deploy — the FMP/
> Finnhub pair above is the reference instance of that checklist, and it's easy to wire the `.do/*.yaml`
> placeholder but miss the GitHub Actions layer (the mistake that prompted writing the checklist).

### External alert fanout credentials (Slack, SendGrid)
Set on: `xstockstrat-notify`

`xstockstrat-notify` can fan alerts out to a Slack channel and/or email (feature 020). Both channels
are **optional and off until configured** — an empty key deploys fine and simply disables that
channel (no `.enabled`-style guard, same as the fundamentals credentials above).

- **Slack** — create a Slack incoming webhook (Slack → Apps → Incoming Webhooks) for the target
  channel. Add `DEV_SLACK_WEBHOOK_URL` and `PROD_SLACK_WEBHOOK_URL` as GitHub Actions secrets (see
  Step 9) — they substitute into the `YOUR_DEV_SLACK_WEBHOOK_URL` / `YOUR_PROD_SLACK_WEBHOOK_URL`
  placeholders.
- **SendGrid** — create a SendGrid API key with Mail Send permission. Add `DEV_SENDGRID_API_KEY`
  and `PROD_SENDGRID_API_KEY` as GitHub Actions secrets — they substitute into the
  `YOUR_DEV_SENDGRID_API_KEY` / `YOUR_PROD_SENDGRID_API_KEY` placeholders. Email additionally
  requires the `notify.fanout.sendgrid_from_email` / `sendgrid_to_email` config keys to be set.
- **Web Push / VAPID** (feature 165) — generate a keypair with `npx web-push generate-vapid-keys`.
  Add six GitHub Actions secrets: `DEV_VAPID_PRIVATE_KEY` / `PROD_VAPID_PRIVATE_KEY` (the private key),
  `DEV_VAPID_PUBLIC_KEY` / `PROD_VAPID_PUBLIC_KEY` (the paired public key), and `DEV_VAPID_SUBJECT` /
  `PROD_VAPID_SUBJECT` (a `mailto:` or `https:` contact URL). They substitute into the
  `YOUR_{DEV,PROD}_VAPID_{PRIVATE_KEY,PUBLIC_KEY,SUBJECT}` placeholders in both the notify and UI
  components. Web Push stays disabled until all three are set; the same public key must be set on both
  services (the deploy substitution handles this automatically).

### Inter-service mTLS CA (feature 210)
Set on: **every** component (all 12 services require `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT`, fail-closed)

Backends run **mutual TLS** on every inter-service gRPC hop. The deploy stores **only the CA**
(cert + key) per environment, as `common.MTLS_CA` in `secrets/<env>.enc.yaml`. One CA per environment is shared by DO and homelab.
`scripts/do-render-app-spec.py` mints the 12 per-service leaves off it on every deploy. Generate the CA with the
provisioning script and store it with `sops set` (see [`docs/runbooks/sops-secrets.md`](../runbooks/sops-secrets.md)). This is **required**, or the deploy aborts
fail-closed (a placeholder would crash-loop every service):

```bash
scripts/mtls-provision.sh ca dev    # mints ./certs (dev CA) → print the bundle for common.MTLS_CA (staging)
scripts/mtls-provision.sh ca prod   # mints ./certs-prod (prod CA) → print the bundle for common.MTLS_CA (production)
```

`set-secret dev|prod` still writes the legacy `DEV_MTLS_CA` / `PROD_MTLS_CA` repo secret. The deploy reads it only as a per-key fallback.

The CA (byte-stable across deploys) backs the `YOUR_{DEV,PROD}_MTLS_{CA_CERT,CERT_<SVC>,KEY_<SVC>}`
placeholders in `.do/app*.yaml` (each `MTLS_KEY` stays `type: SECRET`). This keeps the CA **signing
key in CI** in exchange for zero manual steps and auto-rotating leaves — see the trade-off and CA
rotation in `docs/runbooks/inter-service-mtls-rollout.md` § 0.1 / § 2.2.

### JWT secret
Set on: `xstockstrat-identity`

```bash
# Must be at least 32 characters. Generate one (per environment):
openssl rand -base64 48
```

Injected at deploy time from `common.JWT_SECRET` in `secrets/<env>.enc.yaml` (legacy fallback: the `DEV_JWT_SECRET` / `PROD_JWT_SECRET` repo secrets, see Step 9). It substitutes into the `YOUR_DEV_JWT_SECRET` / `YOUR_PROD_JWT_SECRET` placeholders. You may use the same value for both or separate ones per environment.

The same `JWT_SECRET` is also injected into `xstockstrat-agent` (same placeholders), which HMAC-signs its OAuth 2.1 `txn` blob with it (`app/oauth_server.py`). There is no separate agent secret — `MCP_AGENT_SECRET` was retired by feature 147; do not set it.

### Broker accounts encryption key
Set on: `xstockstrat-trading`

AES-256 key for encrypting broker credentials stored in the `broker_accounts` table. Must be a hex-encoded 32-byte value (64 hex characters).

This key is injected at deploy time via GitHub Actions secrets (not via `doctl apps update --set-env`) because `doctl apps update --spec` resets DO UI-set secrets to empty on each deploy. Store separate values for dev and prod.

```bash
# Generate — use different values for dev and prod:
openssl rand -hex 32   # → DEV_BROKER_ACCOUNTS_ENCRYPTION_KEY
openssl rand -hex 32   # → PROD_BROKER_ACCOUNTS_ENCRYPTION_KEY
```

Add both as GitHub Actions secrets (see Step 9). The deploy workflows substitute them into the app spec at deploy time via the `YOUR_DEV_BROKER_ACCOUNTS_ENCRYPTION_KEY` / `YOUR_PROD_BROKER_ACCOUNTS_ENCRYPTION_KEY` placeholders.

Required when the `broker_accounts` table is in use. Rotating this key requires re-encrypting all existing rows — do not change it after accounts have been stored.

### OpenTelemetry (Grafana Cloud)
Declared once as global app-level `envs:` in `.do/app*.yaml` (every component inherits them); the deploy workflow fills the `YOUR_*` placeholders from GitHub Secrets:

```
OTEL_ENABLED=true
OTEL_EXPORTER_OTLP_ENDPOINT=https://otlp-gateway-<region>.grafana.net/otlp
OTEL_EXPORTER_OTLP_HEADERS=Basic <base64(instanceId:apiKey)>
```

Store the header as `Basic <…>`; the deploy workflow prefixes `Authorization=` for the OTel SDKs.

See `docs/setup/grafana-cloud.md` for how to obtain these values.

---

## Step 8 — Attach the Database Cluster to Both Apps

Both apps reference the same cluster (`xstockstrat`) but with different `db_name` values — `xstockstrat-staging` for the dev app and `xstockstrat-production` for the prod app. DigitalOcean injects a database-scoped `DATABASE_URL` into each app automatically.

| App | Cluster | Database |
|---|---|---|
| `xstockstrat-staging` | `xstockstrat` | `xstockstrat-staging` |
| `xstockstrat-production` | `xstockstrat` | `xstockstrat-production` |

The app specs already declare `cluster_name: xstockstrat` and `db_name` for each environment, plus a top-level `vpc: id: YOUR_VPC_ID` that the deploy workflows fill from the cluster's VPC (`scripts/do-db-cluster.sh lookup`). Removing `vpc:` from a spec detaches the app, so the spec always carries it. The cluster's trusted sources must also list each app: `prod-up` adds the new prod app and `prod-down` removes it; the staging app is added once (Step 5). Don't run `scripts/db-connect.py` while `prod-up`/`prod-down` runs — every `doctl databases firewalls append`/`remove` rewrites the whole rule list.

> **Connection pooling (both environments).** Because both environments share one small cluster (~22
> usable connections), the six stateless-query Go/Python services connect through a **PgBouncer
> transaction pool** (`:25061`) instead of the direct port, so a rolling deploy no longer exhausts the
> shared connection limit. The ledger and identity (Go), config and notify (Node), and the `db-migrator` job
> stay on the direct port (`:25060`) — they use `LISTEN`/`NOTIFY` or migration advisory locks, which
> transaction pooling does not support. Each database has its own pool (Databases → cluster → Connection Pools;
> `mode: transaction`): `staging` (wired in `.do/app.dev.yaml`) and `production` (wired in
> `.do/app.yaml`), each referenced as `:25061/<pool-name>`. Full rationale and the `DB_PGBOUNCER`
> driver requirements → `docs/patterns/database.md` § Connection pooling (PgBouncer).

Via the deploy workflows: push to `main-dev` (staging) or run **Prod — bring up** (production). Don't `doctl apps update --spec .do/app*.yaml` directly — the raw spec still holds `YOUR_*` placeholders, which the workflows render and validate (they fail closed on an unfilled `YOUR_VPC_ID`).

Via console (if the spec-based attach fails):

1. **Apps → \<app\> → Settings → Database**
2. Click **Attach Database**
3. Select the cluster `xstockstrat`
4. Set **Database** to `xstockstrat-staging` (dev) or `xstockstrat-production` (prod)
5. Component name must be `xstockstrat` (matches the YAML spec: `databases: - name: xstockstrat`)

---

## Step 9 — Configure GitHub Actions Secrets

Deploy-time secrets live in the SOPS files `secrets/staging.enc.yaml` / `secrets/production.enc.yaml` (feature 286). Setup, the
one-shot bootstrap from the legacy secrets, rotation and adding a key are in [`docs/runbooks/sops-secrets.md`](../runbooks/sops-secrets.md). GitHub only holds the
platform credentials, the decryption keys and (until the follow-up removal) the legacy fallbacks:
**GitHub → repository → Settings → Secrets and variables → Actions** (and **Environments** for the per-environment rows).

| Secret / variable | Where | Value | Used by |
|---|---|---|---|
| `DIGITALOCEAN_ACCESS_TOKEN` | repo secret | A dedicated **custom-scoped** PAT (not the Step 2 operator token) — see [CI token scopes](#ci-token-scopes) | deploy-dev, deploy-prod, prod-up, prod-down (`doctl`) |
| `BUF_TOKEN` | repo secret | Buf Schema Registry token (see below) | deploy-dev, deploy-prod |
| `GH_PAT` | repo secret | PAT with repo write access | sops-bootstrap (opens its PR), promote, sync-main-to-maindev |
| `SOPS_AGE_KEY` | **environment** secret (`staging`, `production`) | That environment's age private key | deploy, prod-up, deploy-homelab, sops-bootstrap |
| `SOPS_OPERATOR_AGE_RECIPIENT` | repo variable | The operator's age public key (second recipient of every file) | sops-bootstrap |
| `DEV_*` / `PROD_*` for `JWT_SECRET`, `BROKER_ACCOUNTS_ENCRYPTION_KEY`, `CONFIG_SECRETS_ENCRYPTION_KEY`, `MTLS_CA`, `SLACK_WEBHOOK_URL`, `SENDGRID_API_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_PUBLIC_KEY`, `VAPID_SUBJECT`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS` | repo secrets | **Legacy fallback only.** Seeds the bootstrap; read per key only when `secrets/<env>.enc.yaml` lacks the key | deploy, prod-up, sops-bootstrap |
| `DO_DEV_PROJECT_ID` / `DO_PROD_PROJECT_ID` | repo secrets | **Legacy fallback only** for `digitalocean.PROJECT_ID` | deploy, prod-up, sops-bootstrap |

The DO app IDs are **not** secrets: the deploy resolves the app by its spec `name:`. The vendor credentials (Alpaca, FMP, Finnhub)
are encrypted config rows, not deploy secrets (feature 147).

### CI token scopes

Create `DIGITALOCEAN_ACCESS_TOKEN` under **API → Tokens → Generate New Token → Custom Scopes**, with an expiry that matches your rotation policy and exactly these scopes (everything the deploy workflows' `doctl` calls need, nothing more):

| Scope | Why |
|---|---|
| `app`: create, read, update, delete | prod-up `apps create`, deploy `apps update`, prod-down `apps delete`, the deployment waits and the one redeploy |
| `database`: read, update | `do-db-cluster.sh lookup` (`databases list`), and `trust`/`untrust` editing the cluster's trusted sources (`firewalls list/append/remove`) |
| `project`: read, assign_resource | `projects resources assign` (put a newly created app in its DO project) |
| `vpc`: read | `apps create` with the spec's `vpc:` block |
| `actions`, `regions`, `sizes`: read | read-only lookups `doctl` makes alongside app operations |

Not needed: `registry` (images come from GHCR, not DOCR), `vpc_peering`, and the create/update/delete verbs of `project`, `vpc` and `database` (and `database: view_credentials`). Each missing scope fails the step that needs it with `403 Forbidden` (e.g. `missing vpc read permission` on `apps create`); a missing `project: assign_resource` only leaves a new prod app in the default project, since prod-up's assign step is best-effort.

`GITHUB_TOKEN` is automatically provided by GitHub Actions for GHCR pushes — no setup needed.

See [Key Identifiers](#key-identifiers) above for the difference between App ID and Project ID.

### Obtaining a BUF_TOKEN

1. Sign in at [buf.build](https://buf.build).
2. Go to **Settings → Tokens → Create token**.
3. Give it a name (e.g., `xstockstrat-ci`) and set expiry as appropriate.
4. Copy the token and add it as the `BUF_TOKEN` GitHub secret above.

The deploy workflows push proto definitions to the Buf Schema Registry on every deploy:
- `deploy-dev.yml` — publishes as a **draft** on push to `main-dev`
- `deploy-prod.yml` — publishes as **production** on push to `main`

**How the deployment secrets are used:**

- `.github/workflows/deploy-dev.yml` (push to `main-dev`) and `deploy-prod.yml` (push to `main`) call the reusable
  `.github/workflows/deploy.yml` with `secrets: inherit`. It resolves the app ID by name (`xstockstrat-staging` /
  `xstockstrat-production`), renders the spec with `scripts/do-render-app-spec.py` (SOPS first, legacy fallback), then:
  ```bash
  doctl apps update "$APP_ID" --spec "$RUNNER_TEMP/app.yaml" --update-sources
  # polls until ACTIVE or ERROR (15-minute timeout)
  ```
  The `production` environment's required reviewers gate every prod deploy.

---

## Step 10 — Database Migrations (Automated)

Migrations are now automated via the `db-migrator` App Platform Job defined in
`.do/app.yaml` / `.do/app.dev.yaml`. On every `doctl apps update` deploy, the
`PRE_DEPLOY` job runs `scripts/db-migrate.sh` (via `scripts/Dockerfile.migrate`)
before any service restarts. Only new migration files are applied — already-run
migrations are skipped because golang-migrate tracks state in a `schema_migrations`
table inside each service's schema.

**No manual action needed** for routine deployments.

### First-time setup on an existing database

If the managed database was already bootstrapped before migration tracking was
introduced (i.e., schemas exist but `schema_migrations` tables do not), seed the
version state once so the job doesn't re-apply old migrations:

```bash
# Use the connection string from DigitalOcean console → Databases → Connection Details
DATABASE_URL="postgresql://doadmin:<password>@<host>:25060/defaultdb?sslmode=require" \
  ./scripts/db-migrate.sh force
```

See `docs/runbooks/db-seed-migration-state.md` for the full one-time runbook.

### Monitoring migration job logs

```bash
doctl apps logs $DO_PROD_APP_ID --component db-migrator --follow
```

---

## Step 11 — Verify the Deployment

```bash
# List all apps
doctl apps list

# Get deployment status
doctl apps get $DO_DEV_APP_ID

# Tail logs for a specific service component
doctl apps logs $DO_DEV_APP_ID --component xstockstrat-config --follow

# Run the integration test suite against the deployed dev environment
# (update base URLs in integration-test.sh to point to DO public URLs first)
./scripts/integration-test.sh
```

**Expected startup sequence:**

1. `xstockstrat-config` starts first and connects to TimescaleDB
2. All other services start and call `WatchConfig` — they block until the handshake completes
3. `xstockstrat-marketdata` connects to Alpaca WebSocket and begins streaming
4. `xstockstrat-ui` (consolidated frontend — trader, insights, config-ui segments) becomes available

Check public URLs for each service in: **DO console → App → service component → URL**.

---

## Troubleshooting

### WatchConfig subscribers disconnect immediately
The xstockstrat-config instance size is too small. It must be a `*-s` size (`basic-s`) so the App Platform proxy's idle timeout is raised above 60s; an `*-xs` size will sever long-lived `WatchConfig` streams. See `.do/app.yaml` for the correct size.

### `${xstockstrat.DATABASE_URL}` not resolving
The managed database is not attached to the app. See Step 8 — attach the DB cluster and redeploy.

### `${xstockstrat-config.PRIVATE_URL}` not resolving
Private networking only works between services **within the same App Platform app**. All 13 services must be in the same app (not separate apps). Confirm all services are listed under the same app ID.

### Deploy triggered by GitHub Actions fails with 403
The `DIGITALOCEAN_ACCESS_TOKEN` secret is missing or expired. Regenerate the PAT at DigitalOcean → API → Tokens and update the GitHub secret.

### Alpaca connection refused
Check that `ALPACA_API_KEY` and `ALPACA_API_SECRET` are set on the correct service components (trading, marketdata, ingest) and that the correct `ALPACA_BASE_URL` is configured for the environment (paper vs live).

### TimescaleDB extension not found
Run `CREATE EXTENSION IF NOT EXISTS timescaledb;` on the managed database before running migrations. See Step 3b.

### Deploy fails with "image not found" or "repository does not exist"
The `docker-build` CI job has not yet pushed images for this commit SHA. Push to `main-dev` (or `main`) and wait for the CI `docker-build` job to complete before retrying the deploy. Confirm images exist by checking `https://github.com/davcs86?tab=packages`.

If the GHCR packages are private, App Platform cannot pull them. Make all 15 packages public — see Step 4.5.

### `docker compose pull` fails with "unauthorized"
The GHCR packages are private. Either make them public (see Step 4.5) or authenticate the local Docker daemon:
```bash
echo $GITHUB_TOKEN | docker login ghcr.io -u davcs86 --password-stdin
```
Re-run `docker compose pull` after authenticating.

---

## Branch → Deployment Reference

| Git Branch | App | Trading Mode | Alpaca Endpoint |
|---|---|---|---|
| `main-dev` | xstockstrat-staging | paper | paper-api.alpaca.markets |
| `main` | xstockstrat-production | live | api.alpaca.markets |
| `feature/*` | none (CI tests only) | — | — |

Never push directly to `main-dev` or `main` — always use PRs. See `docs/runbooks/feature-workflow.md`.
