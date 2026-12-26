import { createHmac } from 'node:crypto';
import { type Page } from '@playwright/test';
import { SignJWT } from 'jose';
import { TEST_USER_ID, TEST_USER_EMAIL } from '../fixtures/users';

/**
 * Shared E2E auth helpers for the consolidated xstockstrat-ui Playwright suite.
 *
 * Before the UI consolidation (feature 045) each of the three frontend suites
 * (trader, insights, config-ui) carried its own byte-identical copy of this
 * helper. The merge into a single `e2e/` tree left 13 duplicated copies behind;
 * they are centralised here so the JWT secret and cookie shape live in one place
 * (matching how `mock-backend.ts` / `global-setup.ts` are already shared).
 *
 * This is the canonical home for test JWT signing (test-data inventory,
 * e2e/fixtures/INVENTORY.md): specs must not re-implement SignJWT or
 * re-declare TEST_JWT_SECRET — import signTestJwt / addAuthCookie /
 * addAdminCookie / addCookieWithRoles instead.
 */

export const TEST_JWT_SECRET = 'test-jwt-secret-for-e2e-tests-min32c';
export const BASE_URL = 'http://localhost:3000';

/**
 * Signs a short-lived JWT with the given roles. Defaults to the canonical test user, so existing
 * single-arg callers are unchanged; pass an explicit `user` (feature 133) to mint a token for a
 * second identity in cross-user ownership tests.
 * Used by the cookie helpers below and by mock-backend.ts identity responses.
 */
export async function signTestJwt(
  roles: string[] = [],
  user: { id: string; email: string } = { id: TEST_USER_ID, email: TEST_USER_EMAIL },
): Promise<string> {
  const now = Math.floor(Date.now() / 1000);
  return new SignJWT({
    user_id: user.id,
    email: user.email,
    roles,
    issued_at: now,
    expires_at: now + 3600,
  })
    .setProtectedHeader({ alg: 'HS256' })
    .setExpirationTime('1h')
    .sign(new TextEncoder().encode(TEST_JWT_SECRET));
}

/** Refresh token the identity mock never answers until the caller's deadline aborts (feature 271). */
export const REFRESH_STALL_TOKEN = 'refresh-stall-token';

/** Password the identity mock refuses as a wrong one. */
export const REFUSED_PASSWORD = 'refused-password';

/** Refresh token the identity mock refuses as a revoked one. */
export const REFRESH_REVOKED_TOKEN = 'refresh-revoked-token';

/** Signs an already-expired test JWT, so middleware takes the refresh-before-redirect path. */
export async function signExpiredTestJwt(): Promise<string> {
  const now = Math.floor(Date.now() / 1000);
  return new SignJWT({
    user_id: TEST_USER_ID,
    email: TEST_USER_EMAIL,
    roles: [],
    issued_at: now - 1800,
    expires_at: now - 900,
  })
    .setProtectedHeader({ alg: 'HS256' })
    .setExpirationTime(now - 900)
    .sign(new TextEncoder().encode(TEST_JWT_SECRET));
}

/**
 * Signs a test JWT carrying the given roles and injects it as the
 * `access_token` cookie so the session handle treats the page as
 * authenticated (no redirect to `/auth/login`).
 */
export async function addCookieWithRoles(
  page: Page,
  roles: string[],
  user?: { id: string; email: string },
): Promise<void> {
  const token = await signTestJwt(roles, user);
  await page
    .context()
    .addCookies([
      { name: 'access_token', value: token, url: BASE_URL, httpOnly: true, sameSite: 'Lax' },
    ]);
}

/** The refresh token every identity mock login/refresh hands out (`e2e/mock-backend.ts`). */
export const TEST_REFRESH_TOKEN = 'test-refresh-token';

/** A full session (access + refresh cookie): Link SSO binds to the refresh token (feature 370). */
export async function addSessionCookies(page: Page): Promise<void> {
  await addAuthCookie(page);
  await page.context().addCookies([
    {
      name: 'refresh_token',
      value: TEST_REFRESH_TOKEN,
      url: BASE_URL,
      httpOnly: true,
      sameSite: 'Lax',
    },
  ]);
}

/** Authenticated, no roles — the default for most specs. */
export async function addAuthCookie(page: Page): Promise<void> {
  await addCookieWithRoles(page, []);
}

/** Authenticated with the `admin` role (admin-scope gates). */
export async function addAdminCookie(page: Page): Promise<void> {
  await addCookieWithRoles(page, ['admin']);
}

export type OauthTxnFields = {
  client_id: string;
  redirect_uri: string;
  code_challenge: string;
  resource: string;
  state: string;
  client_name: string;
  exp: number;
  bind: string;
};

/**
 * An authorization request as the agent signs it, for the approval page's tests (feature 407). The wire
 * format is pinned by scripts/testdata/oauth-txn-vectors.json; this helper only makes page inputs.
 */
export function signOauthTxn(
  overrides: Partial<OauthTxnFields> = {},
  secret: string = TEST_JWT_SECRET,
): string {
  const data: OauthTxnFields = {
    client_id: 'oauthc_example',
    redirect_uri: 'https://app.example/cb',
    code_challenge: 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM',
    resource: 'https://xstockstrat.example.test/agent',
    state: 's-1',
    client_name: 'Example App',
    exp: Math.floor(Date.now() / 1000) + 600,
    bind: 'b'.repeat(64),
    ...overrides,
  };
  const payload = Buffer.from(JSON.stringify(data))
    .toString('base64')
    .replaceAll('+', '-')
    .replaceAll('/', '_');
  return `${payload}.${createHmac('sha256', secret).update(payload).digest('hex')}`;
}
