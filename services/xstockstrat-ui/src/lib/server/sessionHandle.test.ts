import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { SignJWT } from 'jose';
import { isRedirect, type RequestEvent } from '@sveltejs/kit';
import { existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

// The identity client is Node-only gRPC; the gate's in-process refresh is driven through this stub.
const refreshSession = vi.fn();
vi.mock('@/lib/server/identity', () => ({
  refreshSession: (...args: unknown[]) => refreshSession(...args),
  revokeToken: vi.fn(),
}));

import {
  COOKIE_GATED_PATHS,
  PUBLIC_HEALTH_PATHS,
  SSO_PUBLIC_PATHS,
  isPublicPath,
  sessionHandle,
  signInTarget,
} from './sessionHandle';
import { setCookieHeader, type CookieOptions } from './http';
import { HEADER_ACCESS_SCOPE, HEADER_TRACE_ID, HEADER_USER_ID } from '@/lib/headers';

const TEST_SECRET = 'test-jwt-secret-value-at-least-32-bytes-long';
const ORIGINAL_SECRET = process.env.JWT_SECRET;

async function signToken(ttlS: number): Promise<string> {
  const nowSec = Math.floor(Date.now() / 1000);
  return new SignJWT({
    user_id: 'u1',
    email: 'trader@example.com',
    roles: ['trader'],
    issued_at: nowSec,
    expires_at: nowSec + ttlS,
  })
    .setProtectedHeader({ alg: 'HS256' })
    .sign(new TextEncoder().encode(TEST_SECRET));
}
/** Inside ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS (60). */
const signNearExpiryToken = () => signToken(30);

type Outcome = {
  /** What the handlers got, when the gate let the request through. */
  forwarded?: Request;
  locals: Partial<App.Locals>;
  /** The Set-Cookie lines the gate's cookie changes amount to. */
  setCookies: string[];
  redirect?: { status: number; location: string };
};

/** Runs the gate as SvelteKit would: a thrown redirect is caught, cookie changes are collected. */
async function run(
  path: string,
  init: { cookie?: string; method?: string; headers?: Record<string, string>; data?: boolean } = {},
): Promise<Outcome> {
  const url = new URL('http://localhost' + path);
  const outcome: Outcome = { locals: {}, setCookies: [] };
  const event = {
    url,
    request: new Request(url, {
      method: init.method ?? 'GET',
      headers: { ...init.headers, ...(init.cookie ? { cookie: init.cookie } : {}) },
    }),
    isDataRequest: init.data ?? false,
    locals: outcome.locals,
    cookies: {
      set: (name: string, value: string, opts: CookieOptions) =>
        outcome.setCookies.push(setCookieHeader(name, value, opts)),
    },
  } as unknown as RequestEvent;
  try {
    await sessionHandle({
      event,
      resolve: async (resolved) => {
        outcome.forwarded = resolved.request;
        return new Response('ok');
      },
    });
  } catch (thrown) {
    if (!isRedirect(thrown)) throw thrown;
    outcome.redirect = { status: thrown.status, location: thrown.location };
  }
  return outcome;
}

// A real token: the gate verifies what a rotation hands it before it lets the request through.
let ROTATED: { accessToken: string; refreshToken: string; claims: { user_id: string } };
beforeAll(async () => {
  ROTATED = {
    accessToken: await signToken(3600),
    refreshToken: 'newRefresh',
    claims: { user_id: 'u1' },
  };
});
const cookieNamed = (outcome: Outcome, name: string) =>
  outcome.setCookies.find((c) => c.startsWith(`${name}=`));

beforeEach(() => {
  process.env.JWT_SECRET = TEST_SECRET;
  refreshSession.mockReset();
});
afterEach(() => {
  if (ORIGINAL_SECRET === undefined) delete process.env.JWT_SECRET;
  else process.env.JWT_SECRET = ORIGINAL_SECRET;
});

describe('public paths', () => {
  // The exclusion protects the route's live browser caller (authRedirect.ts attemptRefresh): gating it would
  // redirect that expired-token refresh POST to sign-in (durable ui-auth-improvements @AC-5/@AC-6).
  it('leaves api/auth/refresh alone', () => {
    expect(isPublicPath('/api/auth/refresh')).toBe(true);
  });

  it('leaves the sign-in page, its API and the kit sign-in address alone', () => {
    for (const path of ['/api/auth/login', '/auth/login', '/login']) {
      expect(isPublicPath(path), path).toBe(true);
    }
  });

  it('gates the OAuth approval page and the removed authorization page', () => {
    for (const path of ['/auth/oauth-login', '/auth/oauth-approve']) {
      expect(isPublicPath(path), path).toBe(false);
    }
  });

  it('leaves built assets, the PWA files and the OAuth metadata alone', () => {
    for (const path of [
      '/_app/immutable/assets/0.css',
      '/sw.js',
      '/manifest.webmanifest',
      '/icon-192.png',
      '/.well-known/oauth-authorization-server/agent',
      '/api/oauth/protected-resource',
    ]) {
      expect(isPublicPath(path), path).toBe(true);
    }
  });

  it('opens an entry and what is under it, never a path that only starts like it', () => {
    for (const path of ['/login/__data.json', '/auth/login/__data.json', '/api/oauth/token']) {
      expect(isPublicPath(path), path).toBe(true);
    }
    for (const path of [
      '/login-history',
      '/auth/login-as',
      '/api/oauth-clients',
      '/api/auth/login-admin',
      '/sw.js.map',
      '/.well-knownish',
    ]) {
      expect(isPublicPath(path), path).toBe(false);
    }
  });

  it('does not prefix-exempt root health lookalikes (feature 271 FR-3), nor the root page', () => {
    for (const path of [
      '/api/health',
      '/health/anything',
      '/healthcheck-x',
      '/',
      '/trader/positions',
    ]) {
      expect(isPublicPath(path), path).toBe(false);
    }
  });
});

describe('near-expiry refresh (ui-middleware-nodejs-runtime @AC-2/@AC-3/@AC-4)', () => {
  let fetchSpy: ReturnType<typeof vi.spyOn>;
  beforeEach(() => {
    fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(null, { status: 200 }));
  });
  afterEach(() => fetchSpy.mockRestore());
  const nearExpiry = async (rememberMe = false) =>
    `access_token=${await signNearExpiryToken()}; refresh_token=rt${rememberMe ? '; remember_me=1' : ''}`;

  it('refreshes in-process with the refresh_token cookie, with no self-fetch', async () => {
    refreshSession.mockResolvedValue(ROTATED);
    const out = await run('/trader', { cookie: await nearExpiry() });
    expect(refreshSession).toHaveBeenCalledWith('rt');
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(cookieNamed(out, 'access_token')).toContain(`access_token=${ROTATED.accessToken}`);
    expect(out.redirect).toBeUndefined();
  });

  it('sets each rotated cookie once, as a session cookie with unchanged attributes', async () => {
    refreshSession.mockResolvedValue(ROTATED);
    const out = await run('/trader', { cookie: await nearExpiry() });
    for (const name of ['access_token', 'refresh_token']) {
      const lines = out.setCookies.filter((c) => c.startsWith(`${name}=`));
      expect(lines, name).toHaveLength(1);
      expect(lines[0]).toContain('HttpOnly');
      expect(lines[0]).toContain('Path=/');
      expect(lines[0].toLowerCase()).toContain('samesite=lax');
      expect(lines[0].toLowerCase()).not.toContain('max-age');
    }
    expect(cookieNamed(out, 'refresh_token')).toContain('refresh_token=newRefresh');
  });

  it('keeps the 14-day Max-Age on rotation when the remember_me marker is present (UI-8)', async () => {
    refreshSession.mockResolvedValue(ROTATED);
    const out = await run('/trader', { cookie: await nearExpiry(true) });
    for (const name of ['access_token', 'refresh_token', 'remember_me']) {
      expect(cookieNamed(out, name)?.toLowerCase(), name).toContain('max-age=1209600');
    }
    expect(cookieNamed(out, 'remember_me')).toContain('remember_me=1');
  });

  it('treats a rotated token it cannot verify as no session', async () => {
    refreshSession.mockResolvedValue({ ...ROTATED, accessToken: 'not-a-token' });
    const out = await run('/trader', { cookie: await nearExpiry() });
    expect(out.redirect).toEqual({ status: 303, location: '/auth/login?redirect=%2Ftrader' });
    expect(out.forwarded).toBeUndefined();
    expect(cookieNamed(out, 'access_token')).toContain('Max-Age=0');
  });

  it('sends the person to sign-in with a 303 and clears the cookies when the refresh is refused', async () => {
    refreshSession.mockResolvedValue(null);
    const out = await run('/trader', { cookie: await nearExpiry() });
    expect(out.redirect).toEqual({ status: 303, location: '/auth/login?redirect=%2Ftrader' });
    expect(out.forwarded).toBeUndefined();
    expect(cookieNamed(out, 'access_token')).toContain('Max-Age=0');
    expect(cookieNamed(out, 'refresh_token')).toContain('Max-Age=0');
  });
});

describe('expired-token refresh (ui-auth-improvements @AC-5/@AC-6)', () => {
  it('refreshes in-process when the access token is gone but a refresh_token exists', async () => {
    refreshSession.mockResolvedValue(ROTATED);
    const out = await run('/trader/orders', { cookie: 'refresh_token=rt' });
    expect(refreshSession).toHaveBeenCalledWith('rt');
    expect(out.redirect).toBeUndefined();
    expect(cookieNamed(out, 'access_token')).toContain(`access_token=${ROTATED.accessToken}`);
  });

  it('keeps the remember-me Max-Age when refreshing a fully expired token', async () => {
    refreshSession.mockResolvedValue(ROTATED);
    const out = await run('/trader', {
      cookie: `access_token=${await signToken(-10)}; refresh_token=rt; remember_me=1`,
    });
    expect(cookieNamed(out, 'access_token')?.toLowerCase()).toContain('max-age=1209600');
  });

  it('redirects and clears the cookies when both tokens are dead', async () => {
    refreshSession.mockResolvedValue(null);
    const out = await run('/trader', {
      cookie: `access_token=${await signToken(-10)}; refresh_token=rt`,
    });
    expect(out.redirect?.status).toBe(303);
    expect(cookieNamed(out, 'refresh_token')).toContain('Max-Age=0');
  });

  it('redirects without a refresh call, and sets no cookie, when there is no cookie at all', async () => {
    const out = await run('/insights/strategies/abc?tab=runs');
    expect(refreshSession).not.toHaveBeenCalled();
    expect(out.redirect).toEqual({
      status: 303,
      location: '/auth/login?redirect=%2Finsights%2Fstrategies%2Fabc%3Ftab%3Druns',
    });
    expect(out.setCookies).toEqual([]);
  });
});

describe('where a signed-out request is sent (feature 391 @AC-6, @AC-30)', () => {
  const event = (path: string, init: { data?: boolean; action?: boolean } = {}) => ({
    url: new URL('http://localhost' + path),
    isDataRequest: init.data ?? false,
    request: new Request('http://localhost' + path, {
      headers: init.action ? { 'x-sveltekit-action': 'true' } : {},
    }),
  });

  it('a document and an API request go to the sign-in page itself', () => {
    expect(signInTarget(event('/accounts/api/sso'))).toBe(
      '/auth/login?redirect=%2Faccounts%2Fapi%2Fsso',
    );
  });

  it('a form action and a data request go to /login, which the kit reads as signed out', () => {
    expect(signInTarget(event('/accounts/profile?/save', { action: true }))).toBe(
      '/login?redirect=%2Faccounts%2Fprofile',
    );
    expect(signInTarget(event('/accounts/profile', { data: true }))).toBe(
      '/login?redirect=%2Faccounts%2Fprofile',
    );
  });

  it("keeps the page's own query and drops SvelteKit's action parameter", () => {
    expect(signInTarget(event('/config-ui/ui?env=staging&/save', { action: true }))).toBe(
      '/login?redirect=%2Fconfig-ui%2Fui%3Fenv%3Dstaging',
    );
  });
});

describe('segment health exemption (feature 271 @AC-3/@AC-4)', () => {
  it.each([...PUBLIC_HEALTH_PATHS])('passes %s through without a session', async (path) => {
    const out = await run(path);
    expect(out.redirect).toBeUndefined();
    expect(out.forwarded).toBeDefined();
    expect(refreshSession).not.toHaveBeenCalled();
  });

  it.each([
    '/trader/orders',
    '/trader/healthcheck-x',
    '/trader/health/x',
    '/insights/api/health-extra',
    '/config-ui',
    '/accounts',
  ])('sends %s to sign-in without a session', async (path) => {
    const out = await run(path);
    expect(out.redirect?.status).toBe(303);
    expect(out.redirect?.location).toContain('/auth/login');
  });
});

describe('SSO and cookie-gated exemptions (D-40/D-59/D-62)', () => {
  const routes = fileURLToPath(new URL('../../routes', import.meta.url));

  it('every exempt path has a route', () => {
    for (const path of [...SSO_PUBLIC_PATHS, ...COOKIE_GATED_PATHS, ...PUBLIC_HEALTH_PATHS]) {
      expect(existsSync(`${routes}${path}/+server.ts`), path).toBe(true);
    }
  });

  it.each([...SSO_PUBLIC_PATHS])(
    '%s passes through without a session or a refresh',
    async (path) => {
      const out = await run(path, {
        cookie: `access_token=${await signNearExpiryToken()}; refresh_token=rt`,
      });
      expect(out.redirect).toBeUndefined();
      expect(refreshSession).not.toHaveBeenCalled();
    },
  );

  it.each(['/api/auth/logout', '/logout'])(
    '%s without a cookie keeps the redirect',
    async (path) => {
      const out = await run(path, { method: 'POST' });
      expect(out.redirect?.location).toContain('/auth/login');
    },
  );

  it.each(
    ['/api/auth/logout', '/logout'].flatMap((path) =>
      ['access_token=expired', 'refresh_token=rt'].map((cookie) => [path, cookie] as const),
    ),
  )(
    '%s with a %s cookie passes through, so its handler revokes the session',
    async (path, cookie) => {
      const out = await run(path, { method: 'POST', cookie });
      expect(out.redirect).toBeUndefined();
      expect(refreshSession).not.toHaveBeenCalled();
    },
  );

  // authelia-sso @AC-77 row 1: the handler never runs without a session.
  it('GET /accounts/api/sso without a session cookie is sent to /auth/login', async () => {
    const out = await run('/accounts/api/sso');
    expect(out.redirect).toEqual({
      status: 303,
      location: '/auth/login?redirect=%2Faccounts%2Fapi%2Fsso',
    });
  });
});

describe('what the handlers receive (fix-sso-review-hardening @AC-1/@AC-2/@AC-3)', () => {
  const FORGED = { [HEADER_USER_ID]: 'forged', [HEADER_ACCESS_SCOPE]: '15' };
  beforeEach(() => refreshSession.mockResolvedValue(ROTATED));

  function expectIdentityHeadersStripped(out: Outcome) {
    expect(out.forwarded).toBeDefined();
    expect(out.forwarded!.headers.get(HEADER_USER_ID)).toBeNull();
    expect(out.forwarded!.headers.get(HEADER_ACCESS_SCOPE)).toBeNull();
  }

  it('forged identity headers are gone on the plain session path, and a trace id is set', async () => {
    const out = await run('/trader', {
      headers: FORGED,
      cookie: `access_token=${await signToken(900)}`,
    });
    expectIdentityHeadersStripped(out);
    expect(out.forwarded!.headers.get(HEADER_TRACE_ID)).toBeTruthy();
    expect(out.locals.traceId).toBe(out.forwarded!.headers.get(HEADER_TRACE_ID));
    expect(out.locals.session).toMatchObject({ user_id: 'u1', roles: ['trader'] });
  });

  it('an inbound trace id is kept', async () => {
    const out = await run('/trader', {
      headers: { [HEADER_TRACE_ID]: 'edge-trace' },
      cookie: `access_token=${await signToken(900)}`,
    });
    expect(out.forwarded!.headers.get(HEADER_TRACE_ID)).toBe('edge-trace');
  });

  it.each([
    ['near-expiry', async () => `access_token=${await signNearExpiryToken()}; refresh_token=rt`],
    ['expired-access', async () => 'refresh_token=rt'],
  ])('they are gone on the %s refresh path', async (_label, cookie) => {
    const out = await run('/trader', { headers: FORGED, cookie: await cookie() });
    expectIdentityHeadersStripped(out);
    expect(out.forwarded!.headers.get(HEADER_TRACE_ID)).toBeTruthy();
  });

  it.each([
    ['/api/auth/sso/callback', undefined],
    ['/api/auth/sso/start', undefined],
    ['/api/auth/logout', 'refresh_token=rt'],
    ['/trader/health', undefined],
    ['/auth/login', undefined],
  ])('they are gone on the public path %s', async (path, cookie) => {
    expectIdentityHeadersStripped(await run(path, { headers: FORGED, cookie }));
  });

  it.each([
    ['near-expiry', async () => `access_token=${await signNearExpiryToken()}; refresh_token=rt`],
    ['expired-access', async () => 'refresh_token=rt'],
  ])(
    'after a rotation on the %s path the cookie header carries the new tokens (a Connect call reads it)',
    async (_label, cookie) => {
      const out = await run('/trader/api/xstockstrat.trading.v1.TradingService/ListOrders', {
        method: 'POST',
        cookie: `${await cookie()}; theme=dark`,
      });
      const forwarded = out.forwarded!.headers.get('cookie') ?? '';
      expect(forwarded).toContain(`access_token=${ROTATED.accessToken}`);
      expect(forwarded).toContain('refresh_token=newRefresh');
      expect(forwarded).not.toContain('refresh_token=rt;');
      expect(forwarded).toContain('theme=dark');
      expect(out.forwarded!.method).toBe('POST');
    },
  );

  it('a request body survives the rewrite', async () => {
    const url = new URL('http://localhost/trader/api/x');
    let forwarded: Request | undefined;
    await sessionHandle({
      event: {
        url,
        request: new Request(url, {
          method: 'POST',
          body: '{"a":1}',
          headers: {
            cookie: `access_token=${await signToken(900)}`,
            'content-type': 'application/json',
          },
        }),
        isDataRequest: false,
        locals: {},
        cookies: { set: () => {} },
      } as unknown as RequestEvent,
      resolve: async (resolved) => {
        forwarded = resolved.request;
        return new Response('ok');
      },
    });
    expect(await forwarded!.text()).toBe('{"a":1}');
  });
});
