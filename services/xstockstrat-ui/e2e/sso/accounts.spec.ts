import { expect, type APIRequestContext, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addSessionCookies, BASE_URL } from '../helpers/auth';
import { readSsoRecord, resetSsoState, setSsoState, type SsoStubState } from '../helpers/stubIdp';
import {
  SSO_IDENTITY,
  SSO_LINK_CONFIRMATION,
  SSO_LINK_PASSWORD,
  SSO_STAGING_CLIENT_IDS,
  stubIssuer,
} from '../fixtures';
import { LINK_ERROR_MESSAGES } from '../../src/lib/ssoErrorCodes';

/**
 * Feature 345 on the account pages: Link SSO through the stub issuer, and the authorized-apps card of auth.mode
 * oidc. Every case changes the mock's global mode, so this file runs only in the one-worker `chromium-sso` project.
 */
test.describe.configure({ mode: 'serial' });

const AGENT = 'http://127.0.0.1:9099';

async function state(request: APIRequestContext, patch: Partial<SsoStubState>): Promise<void> {
  await resetSsoState(request);
  await setSsoState(request, patch);
}

test.afterAll(async ({ playwright }) => {
  const ctx = await playwright.request.newContext();
  await resetSsoState(ctx);
  await ctx.dispose();
});

/** The authorize request starts its own navigation, so it can be intercepted (D-64). */
async function idpErrorOnAuthorize(page: Page, error: string): Promise<void> {
  await page.route(`${stubIssuer()}/authorize**`, async (route) => {
    const authorize = new URL(route.request().url());
    const back = new URL(authorize.searchParams.get('redirect_uri')!);
    back.searchParams.set('error', error);
    back.searchParams.set('state', authorize.searchParams.get('state')!);
    await route.fulfill({ status: 302, headers: { location: back.href } });
  });
}

test.describe('authorized apps', () => {
  test('@AC-34/@AC-48 oidc → issuer link, connector URL, four client ids, no revoke', async ({
    page,
    request,
  }) => {
    await state(request, { mode: 'oidc' });
    await addAuthCookie(page);
    await page.goto('/accounts/authorized-apps');
    await expect(page.getByRole('link', { name: 'Open your sign-in provider' })).toHaveAttribute(
      'href',
      stubIssuer(),
    );
    await expect(page.getByRole('textbox', { name: 'MCP connector URL' })).toHaveValue(AGENT);
    await expect(page.getByRole('button', { name: 'Copy' })).toBeVisible();
    for (const id of Object.values(SSO_STAGING_CLIENT_IDS)) {
      await expect(page.getByText(id, { exact: true })).toBeVisible();
    }
    for (const label of [
      'Claude.ai (full access)',
      'Claude.ai (read-only)',
      'Claude Code (full access)',
      'Claude Code (read-only)',
    ]) {
      await expect(page.getByText(label, { exact: true })).toBeVisible();
    }
    await expect(page.getByRole('list', { name: 'Authorized apps' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: /Disconnect/ })).toHaveCount(0);
    await expect(page.getByText('Connect a new app')).toHaveCount(0);
  });
});

test.describe('Link SSO', () => {
  const sheet = (page: Page) => page.getByRole('dialog', { name: 'Confirm link' });

  async function startLink(page: Page): Promise<void> {
    await page.goto('/accounts/sso');
    await Promise.all([
      page.waitForURL(/\/accounts\/sso/, { waitUntil: 'load' }),
      page.waitForResponse((r) => r.url().includes('/api/auth/sso/callback')),
      page.getByRole('button', { name: 'Link SSO' }).click(),
    ]);
  }

  test('@AC-65 Link SSO → confirm with the password → linked; then SSO sign-in works', async ({
    page,
    request,
  }) => {
    await state(request, { mode: 'both' });
    await addSessionCookies(page);
    await page.goto('/accounts/sso');
    await expect(page.getByTestId('sso-link-status')).toHaveText(/not linked/);
    await startLink(page);
    const { authorize } = await readSsoRecord(request);
    expect(authorize.at(-1)).toEqual({ prompt: 'login', max_age: '1' });

    await expect(sheet(page).getByText(SSO_LINK_CONFIRMATION)).toBeVisible();
    await sheet(page).getByLabel('Your xstockstrat password').fill(SSO_LINK_PASSWORD);
    await sheet(page).getByRole('button', { name: 'Confirm link' }).click();
    await expect(page.getByTestId('sso-link-status')).toHaveText(/is linked/);
    await expect(sheet(page)).toHaveCount(0);
    expect((await readSsoRecord(request)).links).toEqual([
      { userId: SSO_IDENTITY.userId, issuer: stubIssuer(), subject: SSO_IDENTITY.subject },
    ]);

    await page.context().clearCookies();
    await page.goto('/auth/login');
    await page.getByRole('button', { name: 'Sign in with single sign-on' }).click();
    await expect(page).toHaveURL(/\/trader/);
  });

  test('@AC-66 a wrong password → "Incorrect password."', async ({ page, request }) => {
    await state(request, { mode: 'both' });
    await addSessionCookies(page);
    await startLink(page);
    await sheet(page).getByLabel('Your xstockstrat password').fill('wrong-password');
    await sheet(page).getByRole('button', { name: 'Confirm link' }).click();
    await expect(sheet(page).getByText(LINK_ERROR_MESSAGES.invalid_credentials)).toBeVisible();
  });

  for (const [ac, detail, code] of [
    ['@AC-67', 'already linked to this issuer', 'already_linked_self'],
    ['@AC-4', 'account already linked', 'already_linked_other'],
  ] as const) {
    test(`${ac} ${detail} → the ${code} message`, async ({ page, request }) => {
      await state(request, { mode: 'both', linkRefusal: detail });
      await addSessionCookies(page);
      await startLink(page);
      await sheet(page).getByLabel('Your xstockstrat password').fill(SSO_LINK_PASSWORD);
      await sheet(page).getByRole('button', { name: 'Confirm link' }).click();
      await expect(page.getByText(LINK_ERROR_MESSAGES[code])).toBeVisible();
      await expect(sheet(page)).toHaveCount(0);
    });
  }

  for (const authTime of ['absent', 'stale'] as const) {
    test(`@AC-74 auth_time ${authTime} → failed, no confirmation`, async ({ page, request }) => {
      await state(request, { mode: 'both', authTime });
      await addSessionCookies(page);
      await startLink(page);
      await expect(page).toHaveURL(/\/accounts\/sso\?error=failed/);
      await expect(page.getByText(LINK_ERROR_MESSAGES.failed)).toBeVisible();
      await expect(sheet(page)).toHaveCount(0);
    });
  }

  for (const [error, code] of [
    ['access_denied', 'no_access'],
    ['server_error', 'failed'],
  ] as const) {
    test(`@AC-76 ${error} on the link request → /accounts/sso ${code}`, async ({
      page,
      request,
    }) => {
      await state(request, { mode: 'both' });
      await addSessionCookies(page);
      await idpErrorOnAuthorize(page, error);
      await startLink(page);
      await expect(page).toHaveURL(new RegExp(`/accounts/sso\\?error=${code}`));
      await expect(page.getByText(LINK_ERROR_MESSAGES[code])).toBeVisible();
    });
  }

  for (const mode of ['local', 'oidc'] as const) {
    test(`@AC-69 ${mode} → status shown, no Link SSO, /link → 404`, async ({ page, request }) => {
      await state(request, { mode });
      await addSessionCookies(page);
      await page.goto('/accounts/sso');
      await expect(page.getByTestId('sso-link-status')).toBeVisible();
      await expect(page.getByRole('button', { name: 'Link SSO' })).toHaveCount(0);
      const res = await page.request.post('/accounts/api/sso/link', {
        headers: { origin: BASE_URL },
      });
      expect(res.status()).toBe(404);
    });
  }
});
