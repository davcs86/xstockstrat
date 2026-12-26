# Infrastructure Footprint & Production Lifecycle

How the DigitalOcean App Platform footprint is sized and operated. Size against
the DO billing invoice and DO Insights metrics — this runbook describes the
configuration, not price figures.

## Instance sizing

Both environments run all 12 components. One shared single-node managed Postgres
cluster (`db-s-1vcpu-1gb`, 10 GiB) hosts both the `xstockstrat-production` and
`xstockstrat-staging` databases.

| Component | Prod (`.do/app.yaml`) | Staging (`.do/app.dev.yaml`) |
|---|---|---|
| `xstockstrat-config` | `basic-xxs` (1 vCPU / 512 MB) | `basic-xxs` |
| Go services (`trading`, `portfolio`, `marketdata`, `ledger`, `identity`, `notify`) | `basic-xs` (1 vCPU / 1 GB) | `basic-xxs` (512 MB) |
| `xstockstrat-ingest` (Go) | `basic-xxs` | `basic-xxs` |
| `xstockstrat-indicators` | `basic-s` (1 vCPU / 2 GB) | `apps-d-4vcpu-8gb` (4 dedicated vCPU / 8 GB) |
| Python services (`analysis`, `agent`) | `basic-xs` | `basic-xs` |
| SvelteKit `ui` | `basic-xs` | `basic-xs` |
| `db-migrator` (PRE_DEPLOY job) | `basic-xs` | `basic-xs` |

Sizing rules to preserve:

- **`config` fits `basic-xxs`.** Profiled 2026-12-25 (Node service, 512 MB cap, one CPU, telemetry on):
  120 MiB peak with today's 14 `WatchConfig` streams under load, 180 MiB with 420. Every stream gets a
  message each 10 s, so a 60 s idle timeout never applies.
- **Staging `indicators` keeps one dedicated vCPU per `sandbox.max_concurrent` slot (4).**
  Each `ExecuteFormula` runs in a fresh child that imports numpy/pandas, so sandbox
  throughput is CPU-bound. On `basic-s` (1 shared vCPU) four concurrent runs took
  ~6 s each and the analysis `legacy_opportunity` parity compute (~800 calls) hit
  its 300 s budget every session; the feature-386 warm pool hides latency only and
  cannot fix this. Before shrinking, re-check `indicators_sandbox_duration_seconds`.
- **Don't shrink Python or `ui` below `basic-xs`** without DO Insights metrics —
  they will OOM under load. The 512 MB `basic-xxs` tier is only safe for the Go
  and Node backends, which idle well under that.
- **Don't split the database.** One shared single-node cluster for both
  environments is the floor; separate clusters add cost for no benefit.

## Production lifecycle (down-by-default)

Production is kept **torn down by default** while the project is pre-maturity,
and brought up on demand. While torn down, the stateless service instances stop
billing; the shared Postgres cluster stays up, so no data is lost.

Two manual GitHub Actions workflows toggle it (shared `prod-lifecycle`
concurrency group so they can't race):

| Workflow | What it does |
|---|---|
| **Prod — bring up** (`prod-up.yml`) | `doctl apps create` from `.do/app.yaml`, injecting all runtime secrets and the `xstockstrat` cluster's VPC (`vpc:`), makes the new app a trusted source of that cluster, waits for the deploy (redeploying once if the first deployment fails, e.g. because the migrator started before the trusted source landed), prints the URL + new app id. Re-running it on an existing app re-ensures the trusted source. Input: `image_tag` (default `latest`). |
| **Prod — tear down** (`prod-down.yml`) | Looks the app up by name, `doctl apps delete`s it, then removes only that app's trusted-source rule from the cluster (best-effort; a failure is named in the run summary and never empties the trusted-source list). Requires typing `destroy-prod` to confirm. |

### Staging lifecycle (manual, pre-Homelab)

Same shape for the DO staging app (`xstockstrat-staging`, `.do/app.dev.yaml`, GitHub environment `staging`,
`DEV_*` secret fallbacks), under the `staging-lifecycle` concurrency group:
**Staging — bring up** (`staging-up.yml`, input `image_tag`, default `latest-dev`) and **Staging — tear down**
(`staging-down.yml`, type `destroy-staging`). They do not replace "Deploy dev": its `deploy.yml` requires
exactly one `xstockstrat-staging` app, so run bring-up before a `main-dev` push if staging is down.

**Retiring DO staging** (homelab staging replaces it): set the repository variable `DO_STAGING_ENABLED`
to `false` first, so "Deploy dev" skips its DO job, then run **Staging — tear down**. The staging
database in the shared cluster is kept. To bring DO staging back: run **Staging — bring up**, then
delete the variable or set it to `true`.

Both bring-up workflows refuse an `xstockstrat-ui` image whose `io.xstockstrat.ui-theme` label differs
from the target environment (feature 307): pass a tag built by "Deploy prod" to prod-up and one built
by "Deploy dev" to staging-up.

**Data safety:** teardown deletes only the App Platform app and its own
trusted-source rule. The managed Postgres cluster `xstockstrat` is a separate
resource: cluster data untouched.

**Required secrets.** Bring-up injects the full deploy key set, because a fresh
`doctl apps create` does *not* inherit dashboard-set SECRET values the way
`doctl apps update` does. The values come from `secrets/production.enc.yaml` (`common.*`,
`digitalocean.PROJECT_ID`), with a per-key fallback to the legacy `PROD_*` / `DO_PROD_PROJECT_ID` repo secrets.
`DIGITALOCEAN_ACCESS_TOKEN` and the `production` environment's `SOPS_AGE_KEY` are also needed (see
`docs/runbooks/sops-secrets.md`). `scripts/do-render-app-spec.py` renders the spec. A required key that is in
neither store fails the run before `doctl apps create`, and the step summary lists each key's source.

**Caveats:**

- **New app id / URL each bring-up.** Recreating assigns a fresh app id and,
  without a custom domain, a new `*.ondigitalocean.app` URL. Deploys resolve the
  app by its spec name (`xstockstrat-production`), so nothing needs updating. Pin a
  custom domain if you need a stable address.
- **The `production` reviewer gate applies.** Bring-up binds the `production`
  environment, so it waits for that environment's required reviewers.
- **First bring-up needs validation.** Confirm `doctl apps create` *attaches*
  the existing `xstockstrat` cluster (via the spec `databases:` block) rather
  than provisioning a new one, that the app joined the cluster's VPC and is in
  its trusted sources (`doctl databases firewalls list <cluster-id>`), that the
  `db-migrator` job connects, and that all secrets landed (check the running
  spec / service logs).
- **An existing prod app picks up `vpc:` only on its next `deploy-prod`.**
  `prod-up` re-renders only when it creates the app; on an existing one it only
  re-ensures the trusted source.
- **The deploy token needs database scope.** Every deploy looks up the cluster's
  VPC (database read), and bring-up/tear-down edit its trusted sources
  (database update).
