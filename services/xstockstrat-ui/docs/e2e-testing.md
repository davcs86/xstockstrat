# UI End-to-End (Playwright) Harness Internals

> On-demand detail relocated from `CLAUDE.md` (context-forge just-in-time move). Load when working in `e2e/` or `playwright.config.ts`.

**The server under test is the built one.** `playwright.config.ts`'s `webServer` runs `pnpm build && pnpm start`
(`start` = `node build`); with `E2E_PREBUILT=1` — set in `Dockerfile.e2e`, where the image is built once — it runs
`pnpm start` only. Readiness is `/insights/api/health`. Its `env` block carries what the server
needs for the run: the mock `*_ENDPOINT`s, `JWT_SECRET`, `APP_URL`, `PORT`/`ORIGIN`, and the `MTLS_*` certificates that
`e2e/helpers/devCerts.ts` mints when the config loads. Wiring a new mock means adding its endpoint there too.

**Global setup.** `e2e/global-setup.ts` checks that Chromium launches, then starts the mock gRPC backends
(`e2e/mock-backend.ts`, ports 9091/9092/9093, mutual TLS) and the stub identity provider
(`e2e/helpers/stubIdp.ts`) in the Playwright process; `e2e/global-teardown.ts` stops both. There is no warm-up
project (superseded by feature 391): the built server has nothing to compile on a first request.

**Projects.**

| Project | Runs | Notes |
|---|---|---|
| `chromium` | every spec but `e2e/sso/` and `e2e/nojs.spec.ts` | the main run; a `firefox` project with the same scope is added outside CI when a Firefox build is present |
| `no-js` | `e2e/nojs.spec.ts` | `javaScriptEnabled: false`: sign-in, the account pages and the workspace notice |
| `chromium-sso` | `e2e/sso/**` | one worker, after `chromium`; the only project that changes the stub identity provider's state |

A page loaded on the server (sign-in, `/accounts/**`) reads the mock backend, not a `page.route` stub, so a
spec that writes signs in as its own user (`addCookieWithRoles(page, roles, user)` from `e2e/helpers/auth.ts`).

**Browser resolution.** `@playwright/test` is pinned to an **exact** version (no `^`) so the
managed browser build never drifts out from under a pre-baked sandbox. `playwright.config.ts`
adapts to environments that pre-install browsers and block downloads (`PLAYWRIGHT_BROWSERS_PATH`
with `PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1`): it points chromium's `launchOptions.executablePath`
(NOT a top-level `use.executablePath`, which Playwright silently ignores) at the pre-installed
Chromium and drops the Firefox project when no Firefox build is present, so the suite runs on
whatever is actually installed instead of failing at launch. `global-setup.ts` runs a browser
preflight check that fails fast with a clear message if Chromium is not launchable.
When bumping the pinned version, run `pnpm exec playwright install chromium` (`Dockerfile.e2e`
does this when the image is built) so the matching build is fetched.

