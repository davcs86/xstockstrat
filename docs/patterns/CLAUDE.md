# docs/patterns/ — Implementation Patterns

Reusable implementation patterns for new services. Each file is a self-contained guide that should be read **only when relevant** — see the Context Guide in the root `CLAUDE.md` for when to read each one.

| File | Read when |
|---|---|
| `frontend-auth.md` | Creating or modifying the SvelteKit frontend's auth — required files (incl. BFF + browser clients), the session handle, sign-in and SSO, session/header forwarding |
| `nextjs-frontends.md` | Anything else SvelteKit in the frontend (the file name predates feature 391) — segment paths, the BFF connect-web call chain (+ the handler-map prefix gotcha that 404s every RPC), browser typed-client data shape, how to verify a BFF route resolves, loading states, the session handle's public-path list, app icons and manifest |
| `ui-ux-governance.md` | Building or changing any UI in `xstockstrat-ui` — design-token/color rules (no hardcoded colors), kit-components-only governance, the shared shell/nav contract, loading/empty/error state primitives, the accessibility baseline, and the durable-acceptance coverage audit + known-deviation backlog |
| `nginx-routing.md` | Adding a new frontend to the nginx reverse proxy |
| `header-propagation.md` | Adding a new backend service (Go, Python, or Node.js) |
| `config-governance.md` | Writing any service that reads runtime config (naming, scoping, startup) |
| `config-startup.md` | Config service startup readiness — 90s timeout, healthcheck, per-language patterns |
| `database.md` | Adding or modifying DB schemas and migrations |
| `observability.md` | Wiring OTel into a service or configuring Grafana Cloud |
| `ci-overview.md` | Debugging CI failures, checking coverage thresholds, understanding deploys |
| `docker-build.md` | Docker build patterns, service healthchecks, `WAIT_FOR` entrypoint, `depends_on` conditions |
| `context-engineering.md` | Adding or refactoring a skill, subagent (`.claude/agents/`), saved workflow (`.claude/workflows/`), or `CLAUDE.md` — subagent delegation, progressive disclosure, the structured `context.md` memory schema, and the `/sdd-batch` / `/sdd-batch-execute` multi-feature contract |
| `script-tooling.md` | Adding, porting (bash → Python) or testing a script under `scripts/` — the Python-first rule, the pytest/ruff harness, and the blast-radius tiers that decide what may be ported |
| `test-data-inventory.md` | Adding or modifying **any** service's tests that use mocked/dummy domain data — canonical fixture homes, the `INVENTORY.md` catalog, the `/sdd-qa` skill, Constitution C-12 (frontend) and C-13 (all languages) |
