# Frontend Authentication Pattern

The `xstockstrat-ui` consolidated SvelteKit service implements this auth pattern. Reference implementation: `services/xstockstrat-ui/src/`.

This doc covers the **auth-specific** rules. For general SvelteKit patterns (segment paths, the BFF call chain, the session handle's public-path list, loading states, app icons), read `docs/patterns/nextjs-frontends.md`.

---

## Required files

All of these are server-only unless marked **Browser**. Server-only modules live under `src/lib/server/`, which SvelteKit refuses to bundle for the browser.

| File | Runs in | Purpose |
|---|---|---|
| `src/hooks.server.ts` | Server | `init` starts telemetry; `handle` = form-origin check → session handle → theme and `no-store` on every page, and `Content-Security-Policy: frame-ancestors 'none'` on HTML under `/auth/` |
| `src/lib/server/sessionHandle.ts` | Server | Auth gate: public-path list, redirect to sign-in, near-expiry refresh **in-process** (`identity.ts` `refreshSession()`), strips inbound identity headers, sets `x-trace-id` |
| `src/lib/server/auth.ts` | Server | JWT verification (`jose`), cookie helpers, role bitmap, trace IDs |
| `src/lib/server/identity.ts` | Server | `refreshSession`, `revokeToken` — calls `identityClient` |
| `src/lib/server/http.ts` | Server | `Reply` (a `Response` with a cookie jar), `passCookies`, request-cookie parsing |
| `src/lib/server/connectClients.ts` | Server | Typed gRPC clients (`createGrpcTransport`, mutual TLS) + `connectCodeToHttp` |
| `src/lib/server/bffShared.ts` | Server | Shared BFF plumbing: `requireSession`, `backendHeaders`, `forward`/`forwardAdmin`, `createBffRouter`, `createDispatch` |
| `src/lib/server/{traderBff,insightsBff,configUiBff}.ts` | Server | Per-segment Connect routers; each exports `dispatchConnect = createDispatch(router, '/<segment>/api')` (see `nextjs-frontends.md §10`) |
| `src/routes/<segment>/api/[...connect]/+server.ts` | Server | BFF catch-all — `GET`/`POST` call the segment's `dispatchConnect` |
| `src/lib/browserClients/transport.ts` | **Browser** | `makeBrowserTransport(baseUrl)` — connect-web to the BFF, with the refresh-then-redirect guard |
| `src/lib/browserClients/*.ts` | **Browser** | One typed connect-web client per (service × segment) on `makeBrowserTransport` |
| `src/lib/authRedirect.ts` | **Browser** | `handleUnauthorized` (refresh first, then redirect to sign-in) and `apiFetch` for the REST routes |
| `src/routes/auth/login/+page.svelte` + `+page.server.ts` | Page + server | **Unified** sign-in page on the kit's `LoginScreen`. Its form action calls the same function as `POST /api/auth/login`, so it works with JavaScript off |
| `src/lib/server/oauthApproval.ts` + `src/routes/auth/oauth-approve/` | Server + page | OAuth approval step for the MCP agent (feature 407). The session-gated page verifies the agent's signed `txn` (`JWT_SECRET`, expiry), shows the redirect host and the application's name, and posts Allow or Deny to `${AGENT_PUBLIC_URL}/oauth/approve`, where the agent issues the code. A signed-out person signs in at `/auth/login` first: `safeRedirect` also accepts the exact prefix `/auth/oauth-approve?`, so both password and SSO sign-in return to the approval page |
| `src/routes/api/auth/login/+server.ts` | Server | **Single consolidated** `AuthenticateUser` → sets cookies (one set of `/api/auth/{login,logout,refresh}` for all segments) |
| `src/routes/api/auth/refresh/+server.ts` | Server | `RefreshToken` (calls `identity.ts`) |
| `src/routes/api/auth/logout/+server.ts` | Server | `RevokeToken` + clears cookies (calls `identity.ts`); `src/routes/logout/+server.ts` is the same sign-out for a plain form post |

> Browser data calls go through the BFF via `src/lib/browserClients/` (connect-web), **not** bespoke JSON `/api/*` routes. The hand-written routes are `api/auth/**`, the `/accounts/api/**` REST handlers, the ledger export, the config-ui audit route and `health`; everything else is the `[...connect]` catch-all. See `nextjs-frontends.md §10` for the call chain, the handler-map prefix gotcha, the typed-message data shape, and how to verify a BFF route resolves.

A route handler exports its logic as `_GET`/`_POST` (taking a `Request`, returning a `Response`) with the SvelteKit verb beside it, so a page's `load` or a form action calls the same function the endpoint runs (`src/routes/auth/login/+page.server.ts` imports `_POST` from `src/routes/api/auth/login/+server.ts`).

---

## The Edge-runtime trap (superseded by feature 391)

There is no Edge runtime: every server module runs in Node under `@sveltejs/adapter-node`, and the server-only boundary is the `src/lib/server/` directory.

---

## `lib/server/auth.ts` — required exports

Uses `jose` for JWT. It stays free of the Connect client so it is cheap to import everywhere; `refreshSession` / `revokeToken` live in `identity.ts`.

```ts
import { jwtVerify } from 'jose';
import { requestCookie, type CookieSink } from '@/lib/server/http';

export interface JwtClaims {
  user_id: string;
  email: string;
  roles: string[];
  issued_at: number;
  expires_at: number;
}

export const ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS = 60;

export async function verifyAccessToken(token: string): Promise<JwtClaims | null> { /* jose */ }
export async function getSessionFromRequest(req: Request): Promise<JwtClaims | null>;
export function setSessionCookies(cookies: CookieSink, accessToken: string, refreshToken: string, opts?: { maxAge?: number }): void;
export function rememberMeOptsFromRequest(req: Request): { maxAge: number } | undefined;
export function clearSessionCookies(cookies: CookieSink): void;
export function rolesToAccessScope(roles: string[]): number;  // bitmap: READ=1, WRITE=2, ADMIN=4, TRADING=8
export function generateTraceId(): string;                    // crypto.randomUUID()
```

A `CookieSink` is anything with `set(name, value, opts)`: a `Reply`'s own jar (`response.cookies`) in a route handler, or SvelteKit's `event.cookies` in the session handle and in form actions.

## `lib/server/identity.ts` — identity helpers

```ts
// Wraps the Connect client. Imported by the session handle (refreshSession) and the auth route handlers.
import { identityClient } from '@/lib/server/connectClients';
import type { JwtClaims } from '@/lib/server/auth';

export async function refreshSession(refreshToken: string): Promise<{ accessToken: string; refreshToken: string; claims: JwtClaims } | null>;
export async function revokeToken(token: string): Promise<void>;
```

---

## The session handle — required behaviour

`src/lib/server/sessionHandle.ts`, sequenced in `src/hooks.server.ts` after the form-origin check.

- Protect all routes **except** the public-path list (`PUBLIC_PREFIXES`: built assets under `_app/`, the icons, `sw.js`, the manifest, `auth/login`, `login`, `api/auth/login`, `api/auth/refresh`, `.well-known`, `api/oauth`), the exact health paths (`PUBLIC_HEALTH_PATHS`) and the SSO start/callback (`SSO_PUBLIC_PATHS`). `/` itself is gated. See `docs/patterns/nextjs-frontends.md §2` for the list's rules.
- Every pass-through (public paths included) **deletes inbound `x-user-id` / `x-access-scope`** from the request the handlers receive (feature 370, `forwardedRequest`): UI handlers never see a client-sent identity header. Identity comes from the session cookie.
- If `getSessionFromRequest` returns claims → allow the request, set `x-trace-id` on it, and put the claims on `event.locals.session`. Handlers still re-verify through `requireSession` / `getSessionFromRequest`; they never trust a header or a body for identity.
- If the access token is missing, expired or within `ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS` of expiry → read the `refresh_token` cookie and call `refreshSession()` from `@/lib/server/identity` **in-process**, then set the rotated cookies through `event.cookies` via `setSessionCookies` (passing `rememberMeOptsFromRequest`) **and** rewrite the forwarded request's `cookie` header to the rotated tokens, so the handler never sees the refresh token identity just revoked (feature 370); on a null result, clear the cookies and redirect to sign-in. Do **not** self-`fetch` `/api/auth/refresh`.
- Otherwise → redirect to sign-in with the return path (`signInTarget`: the page's path and query, without SvelteKit's own `?/action` parameter). A page or API request goes to `/auth/login?redirect=<encoded path>`; a form action or a data request goes to `/login?redirect=…`, because the kit reads a signed-out save only from a redirect to literally `/login` (`src/routes/login/+server.ts` then answers 303 to `/auth/login`).
- **Every redirect is thrown** (`redirect(303, …)`), never a returned `Response`: SvelteKit attaches `event.cookies` changes only to what `resolve` returns or to a thrown redirect, so a returned one would leave a dead session's cookies in place.

SvelteKit's built-in origin check is off (`csrf.trustedOrigins: ['*']` in `vite.config.ts`) because it answers before any handler. `src/hooks.server.ts` `formOrigin` refuses a cross-origin form post instead (`isSameOrigin(request, 'if_present')`, so a missing `Origin` or an invalid `APP_URL` cannot block sign-in); the paths in `OWN_ORIGIN_RULE` apply their own rule.

---

## SSO (feature 345)

One global key, `identity` / `auth.mode` (`local` | `both` | `oidc`), drives the login surfaces; the UI reads it per
request with `GetConfig` (`src/lib/server/oidcConfig.ts` `loadAuthMode`; unreadable → the `local` login). The web client
comes from `ui/oidc.issuer`, `ui/oidc.client_id` and the secret `ui/oidc.client_secret` (`GetSecret` with
`x-internal-caller: ui`); `ui/oidc.mcp_client_id*` feed `/accounts/authorized-apps`; `agent/oidc.issuer` feeds the
UI's protected-resource document in `oidc`. `APP_URL` is the exact browser origin. Lifecycle →
`docs/runbooks/authelia-sso-cutover.md`.

- **Login page** (`src/routes/auth/login/+page.server.ts` `load`): `local` → password form; `both` → "Sign in with
  single sign-on" (a native POST to the start route) plus the password form; `oidc` → single sign-on only.
- **Start / callback.** `POST /api/auth/sso/start` (POST-only, `Origin` must equal `APP_URL`) seals a transaction
  (PKCE verifier, state, nonce, redirect) into an `sso_txn_<sha256(state)>` cookie (JWE keyed from `JWT_SECRET`,
  path `/api/auth/sso/callback`, 600 s) and 303s to the issuer. `GET /api/auth/sso/callback` exchanges the code
  (`src/lib/server/oidcClient.ts`), then calls `ResolveExternalIdentity` and `IssueSessionForUser` with one `x-trace-id`
  and sets the normal session cookies. Sign-in failures redirect to `/auth/login?error=<code>` (`src/lib/server/ssoErrors.ts`);
  every failure after the transaction cookie is opened expires it (feature 370). Identity refuses both RPCs in `local`
  (FAILED_PRECONDITION `sso disabled`).
- **Link SSO** (`both` only): `/accounts/sso` calls `GET /accounts/api/sso`, `POST /accounts/api/sso/link` and
  `POST /accounts/api/sso/confirm` through `apiFetch` (`src/lib/authRedirect.ts`), never bare `fetch`
  (ledger `fails.md:4251`). Link start binds the transaction to SHA-256 of the session's `refresh_token` (identity's
  `token_hash`), rotating the session first when its access token has under 600 + 60 s left; an access-token TTL
  below 660 s refuses the link start (503 `failed`, WARN `sso_link_refused` `access_ttl_too_short`). The link
  callback requires a fresh `auth_time` (`prompt=login`, `max_age=1`) and seals the issuer identity and that hash into
  the `sso_link` cookie (path `/accounts/api/sso`, the transaction's absolute expiry); confirm compares the hash with
  the live `refresh_token` in constant time and sends the user's password to `LinkExternalIdentity` (feature 370).
- **Logout** (`/api/auth/logout`): step 0 refuses a present `Origin` that is not `APP_URL` with 403 (no cookie
  change); then `verifyAccessTokenForLogout`, `RevokeToken` only for a verified token, and in `both`/`oidc` the
  issuer logout URL (`src/lib/server/ssoLogout.ts`); it clears the session and `sso_link` cookies and answers
  `{ok: true[, redirect]}`. The shell's Sign out posts a form to `/logout` (`src/routes/logout/+server.ts`), which runs
  the same sign-out and answers 303 to `redirect` or to `/auth/login`.
- **Session-handle sets** (`src/lib/server/sessionHandle.ts`): `SSO_PUBLIC_PATHS` (start, callback) skip the session
  check; `COOKIE_GATED_PATHS` (`/api/auth/logout`, `/logout`) pass when either session cookie is present.

## Session + header forwarding (where it lives now)

**Backend data calls are not made from per-route handlers — they go through the BFF.** The segment routers do this once for every RPC: each method is a `forward(...)` (or an explicit body) that calls `requireSession(ctx)` (reads the `access_token` cookie, verifies it) and passes `backendHeaders(claims, ctx)` — `x-user-id` / `x-access-scope` / `x-trace-id` plus the W3C `traceparent` — to the gRPC client. Browser code calls those RPCs through `src/lib/browserClients/`; there are no bespoke `/api/orders`, `/api/portfolio`, … routes to gate individually.

The pattern below is the **reference for the hand-written REST routes** (`/accounts/api/**`, the ledger export). Any outbound call to a backend service must:
1. Use the typed client from `connectClients.ts` (never raw `fetch`).
2. Forward the three propagation headers as a `Headers` object on the call options — `restBackendHeaders(req, userId, roles)` (`src/lib/server/restBackendHeaders.ts`) builds them; never inline the header names (DRY guard rail).
3. Catch `ConnectError` and map to HTTP status via `connectCodeToHttp`.
4. Be wrapped in `withBffMetrics(segment, path, handler)` (`src/lib/server/bffMetrics.ts`).

> Do **not** add new `/api/<resource>` JSON routes for backend data. Register the RPC on the segment's BFF router and call it from a browser client. See `nextjs-frontends.md §10`.

```ts
// src/routes/accounts/api/profile/+server.ts (GET)
import { ConnectError } from '@connectrpc/connect';
import { getSessionFromRequest } from '@/lib/server/auth';
import { withBffMetrics } from '@/lib/server/bffMetrics';
import { identityClient, connectCodeToHttp } from '@/lib/server/connectClients';
import { Reply } from '@/lib/server/http';
import { restBackendHeaders } from '@/lib/server/restBackendHeaders';
import type { RequestHandler } from './$types';

async function getHandler(req: Request) {
  const claims = await getSessionFromRequest(req);
  if (!claims) return Reply.json({ error: 'Unauthorized' }, { status: 401 });
  try {
    const headers = restBackendHeaders(req, claims.user_id, claims.roles);
    const data = await identityClient.getUserMetadata({}, { headers });
    return Reply.json(toProfileJson(data.userMetadata));
  } catch (err) {
    const ce = ConnectError.from(err);
    return Reply.json(
      { error: ce.rawMessage || 'Failed to fetch profile' },
      { status: connectCodeToHttp(ce.code) },
    );
  }
}

export const _GET = withBffMetrics('accounts', '/accounts/api/profile', getHandler);
export const GET: RequestHandler = ({ request }) => _GET(request);
```

A business refusal from a REST route is never 401: `apiFetch` treats any 401 as "session dead → refresh → retry once" (UI constitution UI-12).

### `connectClients.ts` conventions

- Import service descriptors from `@xstockstrat/proto/<service>/v1/<service>_pb` — the `GenService` runtime values produced by protobuf-es v2. **Never use hand-rolled descriptor objects** (`typeName: '...'`, `I: {} as any`).
- Use `createGrpcTransport` from `@connectrpc/connect-node` through the module's `makeTransport(endpoint, targetService)`: mutual TLS from `MTLS_CERT`/`MTLS_KEY`/`MTLS_CA_CERT`, the server identity pinned to the target **service name**, and the transport built lazily on the first RPC so `pnpm build` works without the certificates (`docs/patterns/inter-service-mtls.md`). **Never use `createConnectTransport`** server-side — it is for browser code only.
- Read endpoints from `process.env.*_ENDPOINT` in `host:port` format (no protocol). Never read `*_HTTP_ENDPOINT`.
- Export one typed `Client<ServiceDescriptor>` per service. No `UntypedClient` cast: connect v2 + protobuf-es v2 `GenService` descriptors give fully-typed clients whose methods accept `MessageInitShape<I>` (a partial plain object), so plain object inputs pass the type-checker without any cast.
- Export the shared `connectCodeToHttp` helper.

```ts
import { createClient } from '@connectrpc/connect';
import { TradingService } from '@xstockstrat/proto/trading/v1/trading_pb';

const TRADING_ENDPOINT = process.env.TRADING_ENDPOINT ?? 'xstockstrat-trading:50051';

export const tradingClient = createClient(
  TradingService,
  makeTransport(TRADING_ENDPOINT, 'xstockstrat-trading'),
);
```

### The `connectCodeToHttp` helper

```ts
export function connectCodeToHttp(code: Code): number {
  switch (code) {
    case Code.InvalidArgument:
    case Code.FailedPrecondition:
    case Code.OutOfRange:      return 400;
    case Code.Unauthenticated: return 401;
    case Code.PermissionDenied: return 403;
    case Code.NotFound:        return 404;
    case Code.AlreadyExists:
    case Code.Aborted:         return 409;
    case Code.ResourceExhausted: return 429;
    case Code.Unimplemented:   return 501;
    case Code.Unavailable:     return 503;
    case Code.DeadlineExceeded: return 504;
    default:                   return 500;
  }
}
```

### `/api/auth/login` is the exception

It runs **before** the user has a session, so it does not propagate `x-user-id` / `x-access-scope` / `x-trace-id`. It uses the typed `identityClient.authenticateUser(...)` and **must distinguish credential failures from service failures**:

```ts
import { ConnectError, Code } from '@connectrpc/connect';

try {
  const data = await identityClient.authenticateUser({ email: body.email, password: body.password });
  const response = Reply.json({ ok: true });
  setSessionCookies(response.cookies, data.accessToken, data.refreshToken,
    body.rememberMe ? { maxAge: REMEMBER_ME_MAX_AGE_SECONDS } : undefined);
  return response;
} catch (err) {
  const code = ConnectError.from(err).code;
  if (code === Code.PermissionDenied) {   // identity refuses password login in auth.mode oidc
    return Reply.json({ error: 'login_disabled' }, { status: 403 });
  }
  if (code === Code.Unauthenticated) {
    return Reply.json({ error: 'Invalid credentials' }, { status: 401 });
  }
  // Service failure — log the Connect code only, return generic 503 (not 401)
  serverLog.error('[login] identity service error', { code: Code[code] });
  return Reply.json(
    { error: 'Authentication service unavailable. Please try again.' },
    { status: 503 },
  );
}
```

**Why not a catch-all 401?** Mapping every error to 401 "Invalid credentials" masks service-level failures (identity down, JWT_SECRET not set, network error). On DigitalOcean, the first symptom of a missing `JWT_SECRET` was users being shown "Invalid credentials" even with correct passwords — the real cause was a 503 from the identity service that got swallowed. `Code.Unauthenticated` is the only code the identity service returns for a bad password; anything else is a service-level problem that should surface as 503.

The sign-in page's form action maps the same statuses to the kit's fixed sentences (`SENTENCES.wrongCredentials`, `SENTENCES.serverError`) and never sends the password back.

### Auth gate on every authenticated API route

Every hand-written route that is not on the session handle's public list **must** start with:

```ts
const claims = await getSessionFromRequest(req);
if (!claims) {
  return Reply.json({ error: 'Unauthorized' }, { status: 401 });
}
```

The session handle redirects a request without a session, but a handler must not depend on it: it re-verifies the cookie itself, as every BFF method does through `requireSession`. The `/api/portfolio/accounts`, `/api/accounts`, and `/api/accounts/[id]` routes once shipped without this check and leaked broker accounts to any unauthenticated caller — fixed in PR #411. Don't add a route without the gate.

---

## Required environment variables

| Variable | Where set | Notes |
|---|---|---|
| `JWT_SECRET` | `docker-compose.yml`, `.do/app.dev.yaml`, `.do/app.yaml` | ≥32 chars; same value in the UI and the identity service |
| `IDENTITY_ENDPOINT` | Same | `host:port` format (no protocol). DO: `${xstockstrat-identity.PRIVATE_DOMAIN}:50058`; local: `xstockstrat-identity:50058` |

`auth.ts` does **not** read `IDENTITY_ENDPOINT` directly — it's consumed by `connectClients.ts` for the `identityClient` gRPC transport.

## Required `package.json` additions

```json
"jose": "^5.x.x",
"@connectrpc/connect": "x.x.x",
"@connectrpc/connect-node": "x.x.x",
"@connectrpc/connect-web": "x.x.x",
"@bufbuild/protobuf": "x.x.x"
```

---

## Adding a new segment to `xstockstrat-ui` — checklist

1. Reference `services/xstockstrat-ui/src/` — `auth.ts`, `identity.ts`, `connectClients.ts`, and `sessionHandle.ts` (all under `src/lib/server/`) are shared across all segments; do not duplicate them.
2. Add the segment's router as `src/lib/server/<segment>Bff.ts` (built on `bffShared.ts`), its catch-all at `src/routes/<segment>/api/[...connect]/+server.ts`, and its browser clients as `src/lib/browserClients/<service>Client.ts` on `makeBrowserTransport('/<segment>/api')`. See `docs/patterns/nextjs-frontends.md` §10 for the hard transport rule.
3. New env vars go into `docker-compose.yml`, `.do/app.dev.yaml`, `.do/app.yaml` under the `xstockstrat-ui` block. Add `http2_ports: [<port>]` to the identity/backend service block in both DO app specs.
4. Every new hand-written route calls `getSessionFromRequest` + 401-on-null before touching a backend; every BFF method goes through `forward`/`requireSession`.
5. Every outbound call uses the typed gRPC client with `Headers` propagation and `connectCodeToHttp` on `ConnectError`.
6. DO App Platform ingress routes are configured in `.do/app.yaml` and `.do/app.dev.yaml` — no nginx involved.
7. Login is **unified** (feature 019): there is a single sign-in page at `/auth/login` and a single consolidated `src/routes/api/auth/{login,logout,refresh}/+server.ts`. Do **not** create per-segment login pages or `/<segment>/api/auth/*` routes.
8. Register the segment's pages in `src/lib/nav.ts` (Constitution C-10).
