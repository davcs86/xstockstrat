import AxeBuilder from '@axe-core/playwright';
import { expect, type Page } from '@playwright/test';
import { test } from './helpers/test';
import { addAuthCookie, BASE_URL, signOauthTxn } from './helpers/auth';
import { EPSILON, MIN_TARGET, MIN_TEXT, TARGETS, measure, overflow } from './helpers/layoutFloor';
import { TEST_USER_EMAIL } from './fixtures/users';

/**
 * /auth/oauth-approve: the person allows or denies an application (feature 407). playwright.config.ts sets
 * AGENT_PUBLIC_URL=http://127.0.0.1:9099, a dead port, so the agent's answer to the post is given here.
 */

const APPROVE_URL = 'http://127.0.0.1:9099/oauth/approve';
const pageFor = (txn: string) => `/auth/oauth-approve?txn=${encodeURIComponent(txn)}`;

/** Answers the agent's endpoint and returns the form post the page sent to it. */
async function decide(page: Page, button: 'Allow' | 'Deny'): Promise<URLSearchParams> {
  await page.route(APPROVE_URL, (route) => route.fulfill({ status: 200, body: 'answered' }));
  const sent = page.waitForRequest((request) => request.url() === APPROVE_URL);
  await page.getByRole('button', { name: button, exact: true }).click();
  const request = await sent;
  expect(request.method()).toBe('POST');
  return new URLSearchParams(request.postData() ?? '');
}

test.describe('OAuth approval — the choice', () => {
  test.beforeEach(async ({ page }) => addAuthCookie(page));

  test('@AC-1 shows the host, the name and both choices', async ({ page }) => {
    await page.goto(pageFor(signOauthTxn()));
    await expect(
      page.getByRole('heading', { level: 1, name: 'Authorize application', exact: true }),
    ).toBeVisible();
    await expect(page.getByTestId('redirect-host')).toHaveText('app.example');
    await expect(page.getByTestId('client-name')).toHaveText('Example App');
    await expect(page.getByRole('button', { name: 'Allow', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Deny', exact: true })).toBeVisible();
    const forms = page.locator('form');
    await expect(forms).toHaveCount(2);
    for (const form of await forms.all()) {
      await expect(form).toHaveAttribute('action', APPROVE_URL);
      await expect(form).toHaveAttribute('method', 'POST');
    }
  });

  test('@AC-2 Allow posts the request and the decision to the agent', async ({ page }) => {
    const txn = signOauthTxn();
    await page.goto(pageFor(txn));
    const body = await decide(page, 'Allow');
    expect(body.get('txn')).toBe(txn);
    expect(body.get('decision')).toBe('allow');
  });

  test('@AC-3 Deny posts the same request with the other decision', async ({ page }) => {
    const txn = signOauthTxn();
    await page.goto(pageFor(txn));
    const body = await decide(page, 'Deny');
    expect(body.get('txn')).toBe(txn);
    expect(body.get('decision')).toBe('deny');
  });

  test('@AC-5 an expired request offers no choice', async ({ page }) => {
    await page.goto(pageFor(signOauthTxn({ exp: Math.floor(Date.now() / 1000) - 1 })));
    await expect(page.getByRole('alert')).toHaveText(
      'This authorization request has expired. Start again from the application.',
    );
    await expect(page.locator('form')).toHaveCount(0);
    await expect(page.getByRole('button')).toHaveCount(0);
  });

  for (const [name, path] of [
    [
      'a request signed with another key',
      pageFor(signOauthTxn({}, 'another-secret-for-e2e-tests-min32c')),
    ],
    ['no request', '/auth/oauth-approve'],
  ]) {
    test(`${name} is invalid and offers no choice`, async ({ page }) => {
      await page.goto(path);
      await expect(page.getByRole('alert')).toHaveText('Invalid authorization request.');
      await expect(page.locator('form')).toHaveCount(0);
    });
  }

  test('a name with markup characters is shown as text', async ({ page }) => {
    await page.goto(pageFor(signOauthTxn({ client_name: '<b>x</b>' })));
    await expect(page.getByTestId('client-name')).toHaveText('<b>x</b>');
    await expect(page.locator('main b')).toHaveCount(0);
  });
});

test.describe('OAuth approval — sign-in and headers', () => {
  test('a signed-out person signs in and comes back to the same request', async ({ page }) => {
    const txn = signOauthTxn();
    await page.goto(pageFor(txn));
    await expect(page).toHaveURL(/\/auth\/login\?redirect=/);
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill('correct horse battery staple');
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page.getByTestId('redirect-host')).toHaveText('app.example');
    expect(new URL(page.url()).searchParams.get('txn')).toBe(txn);
  });

  test('pages under /auth/ refuse to be framed and are never cached; others are unchanged', async ({
    page,
  }) => {
    const signIn = await page.request.get('/auth/login');
    await addAuthCookie(page);
    const approval = await page.request.get(pageFor(signOauthTxn()));
    const shell = await page.request.get('/trader');
    for (const response of [signIn, approval]) {
      expect(response.status()).toBe(200);
      expect(response.headers()['content-security-policy']).toBe("frame-ancestors 'none'");
      expect((response.headers()['cache-control'] ?? '').toLowerCase()).toContain('no-store');
    }
    expect(shell.headers()['content-security-policy']).toBeUndefined();
  });
});

// Outside the shell, so the signed-in sweeps (a11y.spec.ts, targets.spec.ts) do not reach it.
test.describe("OAuth approval — the kit's floor", () => {
  const pages = () => [pageFor(signOauthTxn()), '/auth/oauth-approve'];

  test.beforeEach(async ({ page }) => addAuthCookie(page));

  for (const theme of ['light', 'dark'] as const) {
    test(`passes axe in the ${theme} theme at 390 and 1280 px`, async ({ page, context }) => {
      await page.emulateMedia({ colorScheme: theme });
      await context.addCookies([{ name: 'tenantkit_theme', value: theme, url: BASE_URL }]);
      for (const path of pages()) {
        for (const width of [390, 1280]) {
          await page.setViewportSize({ width, height: 900 });
          await page.goto(path);
          const { violations } = await new AxeBuilder({ page }).analyze();
          expect.soft(violations, `${path.slice(0, 30)} at ${width} px`).toEqual([]);
        }
      }
    });
  }

  test('at 390 px: targets 44 × 44 px, text 12 px, no sideways scroll at 100 and 200 % text', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const none = { page: 0, past: [] };
    for (const path of pages()) {
      const label = path.slice(0, 30);
      await page.goto(path);
      await page.evaluate(() => document.fonts.ready);
      const floor = {
        selector: TARGETS,
        minTarget: MIN_TARGET,
        minText: MIN_TEXT,
        epsilon: EPSILON,
      };
      expect.soft(await page.evaluate(measure, { root: null, ...floor }), label).toEqual({
        small: [],
        tiny: [],
      });
      expect.soft(await page.evaluate(overflow, null), label).toEqual(none);
      await page.evaluate(() => (document.documentElement.style.fontSize = '200%'));
      expect.soft(await page.evaluate(overflow, null), `${label} at 200 % text`).toEqual(none);
    }
  });
});
