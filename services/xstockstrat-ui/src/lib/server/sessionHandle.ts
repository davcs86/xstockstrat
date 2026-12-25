import { redirect, type RequestEvent } from '@sveltejs/kit';
import type { Handle } from '@sveltejs/kit/hooks';
import {
  ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS,
  clearSessionCookies,
  generateTraceId,
  getSessionFromRequest,
  rememberMeOptsFromRequest,
  setSessionCookies,
  verifyAccessToken,
  type JwtClaims,
} from '@/lib/server/auth';
import { refreshSession } from '@/lib/server/identity';
import { cookieHeader, requestCookies } from '@/lib/server/http';
import { HEADER_ACCESS_SCOPE, HEADER_TRACE_ID, HEADER_USER_ID } from '@/lib/headers';

// Reached without a session: each entry is a whole path, or a folder (its own path and everything under it).
// Never a bare string prefix: `login` must not open `/login-history`.
// api/auth/refresh must stay here: authRedirect.ts POSTs an expired token to it and must not be redirected.
// `login` only redirects to auth/login: the kit's patterns link to it (feature 391).
const PUBLIC_PREFIXES = [
  '_app/',
  'favicon.ico',
  'icon.svg',
  'apple-icon.png',
  'sw.js',
  'manifest.webmanifest',
  'icon-192.png',
  'icon-512.png',
  'icon-512-maskable.png',
  'api/auth/login',
  'api/auth/refresh',
  'auth/login',
  'auth/oauth-login',
  'login',
  '.well-known',
  'api/oauth',
];

/** Whether the session gate leaves this path alone. `/` itself is gated. */
export function isPublicPath(pathname: string): boolean {
  const path = pathname.slice(1);
  return (
    path !== '' &&
    PUBLIC_PREFIXES.some(
      (entry) => path === entry || path.startsWith(entry.endsWith('/') ? entry : `${entry}/`),
    )
  );
}

// Exact paths only (feature 271 FR-3): a prefix match would exempt lookalikes. agent-health checks its own session.
export const PUBLIC_HEALTH_PATHS = new Set([
  '/trader/health',
  '/trader/api/health',
  '/insights/health',
  '/insights/api/health',
  '/config-ui/health',
  '/config-ui/api/health',
  '/accounts/api/health',
  '/accounts/api/agent-health',
]);

// The SSO routes run their own checks and must not be redirected mid-flow (D-40); /accounts/api/sso* is not exempt.
export const SSO_PUBLIC_PATHS = new Set(['/api/auth/sso/start', '/api/auth/sso/callback']);
// Sign-out clears a dead session itself; without either cookie there is nothing to clear (D-62).
export const COOKIE_GATED_PATHS = new Set(['/api/auth/logout', '/logout']);

export type SessionDecision =
  | {
      kind: 'pass';
      claims: JwtClaims | null;
      traceId?: string;
      rotated?: { accessToken: string; refreshToken: string };
      rememberMe?: { maxAge: number };
    }
  | { kind: 'signin'; clearCookies: boolean };

/** What the gate does with a request: let it through (perhaps with a rotated session), or send it to sign-in. */
export async function decideSession(req: Request): Promise<SessionDecision> {
  const { pathname } = new URL(req.url);
  const cookies = requestCookies(req);
  if (isPublicPath(pathname) || SSO_PUBLIC_PATHS.has(pathname)) {
    return { kind: 'pass', claims: null };
  }
  if (
    COOKIE_GATED_PATHS.has(pathname) &&
    (cookies.has('access_token') || cookies.has('refresh_token'))
  ) {
    return { kind: 'pass', claims: null };
  }
  if (PUBLIC_HEALTH_PATHS.has(pathname)) return { kind: 'pass', claims: null };

  const claims = await getSessionFromRequest(req);
  const traceId = req.headers.get(HEADER_TRACE_ID) ?? generateTraceId();
  const fresh =
    claims !== null &&
    claims.expires_at - Math.floor(Date.now() / 1000) >= ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS;
  if (fresh) return { kind: 'pass', claims, traceId };

  // Missing, expired or near expiry: refresh in-process. The refresh token outlives the access token.
  const refreshToken = cookies.get('refresh_token');
  const rotated = refreshToken ? await refreshSession(refreshToken) : null;
  // A rotated token this server cannot verify is no session: nothing behind the gate may see a null one.
  const rotatedClaims = rotated ? await verifyAccessToken(rotated.accessToken) : null;
  if (!rotated || !rotatedClaims)
    return { kind: 'signin', clearCookies: refreshToken !== undefined || claims !== null };
  return {
    kind: 'pass',
    claims: rotatedClaims,
    traceId,
    rotated,
    // "Remember me" keeps its rolling Max-Age across a rotation (UI-8).
    rememberMe: rememberMeOptsFromRequest(req),
  };
}

/**
 * The request handlers receive: inbound identity headers are never trusted (UI-13), and after a rotation the
 * `cookie` header carries the new tokens, because requireSession reads that header.
 */
export function forwardedRequest(
  req: Request,
  decision: SessionDecision & { kind: 'pass' },
): Request {
  const headers = new Headers(req.headers);
  headers.delete(HEADER_USER_ID);
  headers.delete(HEADER_ACCESS_SCOPE);
  if (decision.traceId) headers.set(HEADER_TRACE_ID, decision.traceId);
  if (decision.rotated) {
    const cookies = requestCookies(req);
    cookies.set('access_token', decision.rotated.accessToken);
    cookies.set('refresh_token', decision.rotated.refreshToken);
    headers.set('cookie', cookieHeader(cookies));
  }
  return new Request(req, { headers });
}

// The kit reads a signed-out save only from a redirect to literally /login (save-failure.ts), so a form action
// or a data request goes there; a document or an API request goes to the sign-in page itself.
const KIT_SIGN_IN = '/login';
const SIGN_IN = '/auth/login';
const ACTION_HEADER = 'x-sveltekit-action';

/** Where a signed-out request is sent, with the page it came from, without SvelteKit's own `?/action`. */
export function signInTarget(
  event: Pick<RequestEvent, 'url' | 'request' | 'isDataRequest'>,
): string {
  const params = new URLSearchParams(event.url.search);
  for (const key of [...params.keys()]) if (key.startsWith('/')) params.delete(key);
  const query = params.toString();
  const from = event.url.pathname + (query ? `?${query}` : '');
  const enhanced = event.isDataRequest || event.request.headers.get(ACTION_HEADER) === 'true';
  return `${enhanced ? KIT_SIGN_IN : SIGN_IN}?redirect=${encodeURIComponent(from)}`;
}

/** The session gate. Every redirect is thrown, so the cookie changes made here travel with it. */
export const sessionHandle: Handle = async ({ event, resolve }) => {
  const decision = await decideSession(event.request);
  if (decision.kind === 'signin') {
    if (decision.clearCookies) clearSessionCookies(event.cookies);
    redirect(303, signInTarget(event));
  }
  if (decision.rotated) {
    setSessionCookies(
      event.cookies,
      decision.rotated.accessToken,
      decision.rotated.refreshToken,
      decision.rememberMe,
    );
  }
  event.locals.session = decision.claims;
  event.locals.traceId = decision.traceId ?? '';
  // The event's request is read-only: what follows is given an event that carries the rewritten one.
  return resolve({ ...event, request: forwardedRequest(event.request, decision) });
};
