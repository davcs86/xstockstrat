import { describe, it, expect, afterEach, vi } from 'vitest';
import { metrics } from '@opentelemetry/api';
import { SignJWT } from 'jose';
import { MeterProvider, MetricReader } from '@opentelemetry/sdk-metrics';
import { signTestJwt, TEST_JWT_SECRET } from '../../../e2e/helpers/auth';
import {
  verifyAccessToken,
  verifyAccessTokenForLogout,
  setSessionCookies,
  clearSessionCookies,
  rememberMeOptsFromRequest,
  REMEMBER_ME_COOKIE,
  REMEMBER_ME_MAX_AGE_SECONDS,
  type CookieSink,
} from './auth';

/** Cookie sink that records cookie writes (feature 153). */
function fakeResponse() {
  const calls: Array<{ name: string; value: string; opts: Record<string, unknown> }> = [];
  const res: CookieSink = {
    set: (name, value, opts) => {
      calls.push({ name, value, opts: { ...opts } });
    },
  };
  return { res, calls };
}

const byName = (calls: ReturnType<typeof fakeResponse>['calls'], name: string) =>
  calls.find((c) => c.name === name);

describe('setSessionCookies — extended session (feature 153)', () => {
  it('writes session cookies (no maxAge) by default and wipes any stale remember-me marker', () => {
    const { res, calls } = fakeResponse();
    setSessionCookies(res, 'access', 'refresh');
    // access + refresh are session cookies (no maxAge); the marker is explicitly cleared.
    expect(calls.map((c) => c.name)).toEqual(['access_token', 'refresh_token', REMEMBER_ME_COOKIE]);
    for (const name of ['access_token', 'refresh_token']) {
      const c = byName(calls, name)!;
      expect(c.opts.maxAge).toBeUndefined();
      expect(c.opts.path).toBe('/');
    }
    // Stale marker from a prior remember-me login on this browser is wiped (Max-Age 0).
    expect(byName(calls, REMEMBER_ME_COOKIE)!.opts.maxAge).toBe(0);
  });

  it('writes persistent cookies with maxAge on both tokens and the marker when opted in', () => {
    const { res, calls } = fakeResponse();
    setSessionCookies(res, 'access', 'refresh', { maxAge: REMEMBER_ME_MAX_AGE_SECONDS });
    for (const name of ['access_token', 'refresh_token', REMEMBER_ME_COOKIE]) {
      expect(byName(calls, name)!.opts.maxAge).toBe(REMEMBER_ME_MAX_AGE_SECONDS);
    }
    // The marker records the intent, not a secret — value is a bare flag.
    expect(byName(calls, REMEMBER_ME_COOKIE)!.value).toBe('1');
  });

  it('documents the coupling: remember-me lifetime stays within the identity refresh TTL default', () => {
    // Operational coupling, not runtime-enforced: identity.jwt.refresh_ttl_seconds default is 30 days.
    const IDENTITY_REFRESH_TTL_DEFAULT_SECONDS = 2_592_000;
    expect(REMEMBER_ME_MAX_AGE_SECONDS).toBeLessThanOrEqual(IDENTITY_REFRESH_TTL_DEFAULT_SECONDS);
  });
});

describe('clearSessionCookies', () => {
  it('clears the remember-me marker alongside both auth cookies', () => {
    const { res, calls } = fakeResponse();
    clearSessionCookies(res);
    expect(calls.map((c) => c.name)).toEqual(['access_token', 'refresh_token', REMEMBER_ME_COOKIE]);
    for (const c of calls) {
      expect(c.opts.maxAge).toBe(0);
      expect(c.opts.path).toBe('/');
    }
  });
});

describe('rememberMeOptsFromRequest — persistence recovered from the marker on refresh', () => {
  const requestWith = (cookie: string) =>
    new Request(new URL('http://localhost/trader'), { headers: { cookie } });

  it('re-applies the extended-session maxAge when the marker is present', () => {
    const opts = rememberMeOptsFromRequest(requestWith(`${REMEMBER_ME_COOKIE}=1`));
    expect(opts).toEqual({ maxAge: REMEMBER_ME_MAX_AGE_SECONDS });
  });

  it('returns undefined (session cookies preserved) when the marker is absent', () => {
    expect(rememberMeOptsFromRequest(requestWith('access_token=x'))).toBeUndefined();
  });

  it('returns undefined for any marker value other than the "1" flag', () => {
    expect(rememberMeOptsFromRequest(requestWith(`${REMEMBER_ME_COOKIE}=0`))).toBeUndefined();
  });
});

class CollectingReader extends MetricReader {
  protected async onShutdown(): Promise<void> {}
  protected async onForceFlush(): Promise<void> {}
}

describe('verifyAccessToken — auth events (feature 294)', () => {
  const savedSecret = process.env.JWT_SECRET;
  afterEach(() => {
    if (savedSecret === undefined) delete process.env.JWT_SECRET;
    else process.env.JWT_SECRET = savedSecret;
  });

  it('@AC-34 counts jwt_rejected{reason=no_secret} when JWT_SECRET is empty and returns null', async () => {
    const reader = new CollectingReader();
    metrics.disable();
    metrics.setGlobalMeterProvider(new MeterProvider({ readers: [reader] }));
    process.env.JWT_SECRET = '';

    await expect(verifyAccessToken('any.jwt.token')).resolves.toBeNull();

    const { resourceMetrics } = await reader.collect();
    const events = resourceMetrics.scopeMetrics
      .flatMap((sm) => sm.metrics)
      .filter((m) => m.descriptor.name === 'ui.auth.events')
      .flatMap((m) => m.dataPoints as { attributes: unknown; value: unknown }[]);
    expect(events.map((p) => [p.attributes, p.value])).toEqual([
      [{ event: 'jwt_rejected', reason: 'no_secret' }, 1],
    ]);
  });
});

describe('verifyAccessToken — a session token carries no audience', () => {
  afterEach(() => vi.unstubAllEnvs());

  const signFor = (audience?: string) => {
    const now = Math.floor(Date.now() / 1000);
    const token = new SignJWT({
      user_id: 'u1',
      email: 'trader@example.com',
      roles: ['trader'],
      issued_at: now,
      expires_at: now + 3600,
    })
      .setProtectedHeader({ alg: 'HS256' })
      .setExpirationTime('1h');
    if (audience !== undefined) token.setAudience(audience);
    return token.sign(new TextEncoder().encode(TEST_JWT_SECRET));
  };

  it('accepts a first-party token, which has no aud claim', async () => {
    vi.stubEnv('JWT_SECRET', TEST_JWT_SECRET);
    await expect(verifyAccessToken(await signFor())).resolves.toMatchObject({ user_id: 'u1' });
  });

  it('refuses a validly signed token that was issued for an audience', async () => {
    vi.stubEnv('JWT_SECRET', TEST_JWT_SECRET);
    await expect(
      verifyAccessToken(await signFor('https://agent.example.test/mcp')),
    ).resolves.toBeNull();
    await expect(verifyAccessToken(await signFor(''))).resolves.toBeNull();
  });
});

describe('verifyAccessTokenForLogout (D-61)', () => {
  const reader = new CollectingReader();
  const DAY_MS = 86_400_000;
  const HOUR_MS = 3_600_000;

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllEnvs();
  });

  async function authEvents() {
    const { resourceMetrics } = await reader.collect();
    return resourceMetrics.scopeMetrics
      .flatMap((sm) => sm.metrics)
      .filter((m) => m.descriptor.name === 'ui.auth.events')
      .flatMap((m) => m.dataPoints.map((p) => p.attributes));
  }

  async function reasonAt(offsetMs: number, secret: string | undefined = TEST_JWT_SECRET) {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.stubEnv('JWT_SECRET', TEST_JWT_SECRET);
    const token = await signTestJwt();
    vi.setSystemTime(Date.now() + offsetMs);
    vi.stubEnv('JWT_SECRET', secret);
    return verifyAccessTokenForLogout(token);
  }

  it('a valid signature → verified', async () => {
    metrics.disable();
    metrics.setGlobalMeterProvider(new MeterProvider({ readers: [reader] }));
    expect(await reasonAt(0)).toBe('verified');
  });

  it('expired 1 day ago, signature valid → verified', async () => {
    expect(await reasonAt(HOUR_MS + DAY_MS)).toBe('verified');
  });

  it('expired 15 days ago → expired_too_old', async () => {
    expect(await reasonAt(HOUR_MS + 15 * DAY_MS)).toBe('expired_too_old');
  });

  it('a token signed with another key → unverified', async () => {
    expect(await reasonAt(0, `${TEST_JWT_SECRET}-other`)).toBe('unverified');
  });

  it('no JWT_SECRET → unverified', async () => {
    expect(await reasonAt(0, '')).toBe('unverified');
  });

  it('jwt_rejected is never recorded on these paths', async () => {
    expect((await authEvents()).filter((a) => a.event === 'jwt_rejected')).toEqual([]);
  });
});

describe('hasTradingScope (@AC-119)', () => {
  it('is true for the roles that carry the trading bit', async () => {
    const { hasTradingScope, rolesToAccessScope, TRADING_SCOPE } = await import('./auth');
    expect(TRADING_SCOPE).toBe(0x08);
    expect(hasTradingScope(['trader'])).toBe(true);
    expect(hasTradingScope(['admin'])).toBe(true);
    expect(rolesToAccessScope(['trader']) & TRADING_SCOPE).toBe(TRADING_SCOPE);
  });

  it('is false for a viewer and for a session without roles', async () => {
    const { hasTradingScope } = await import('./auth');
    expect(hasTradingScope(['viewer'])).toBe(false);
    expect(hasTradingScope([])).toBe(false);
  });
});
