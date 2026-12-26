import { randomUUID } from 'node:crypto';
import { expect, type Page } from '@playwright/test';
import { test } from './helpers/test';
import {
  addAuthCookie,
  addCookieWithRoles,
  addSessionCookies,
  REFUSED_PASSWORD,
  signOauthTxn,
} from './helpers/auth';
import { TEST_USER_EMAIL } from './fixtures/users';

// A user of the test's own: what it stores on the mock backend is read by no other test, also on a retry.
async function signInAsNewUser(page: Page): Promise<void> {
  const id = `test-user-nojs-${randomUUID()}`;
  await addCookieWithRoles(page, [], { id, email: `${id}@example.com` });
}

const posted = (page: Page) =>
  page.waitForResponse((response) => response.request().method() === 'POST');

// Runs in the no-js project (javaScriptEnabled: false): what must work before, or without, the scripts.
test.describe('without JavaScript', () => {
  test('@AC-21 sign-in sets a 14-day session and returns to the page asked for', async ({
    page,
  }) => {
    await page.goto('/auth/login?redirect=%2Ftrader%2Forders');
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill('correct horse battery staple');
    await page.getByRole('checkbox', { name: 'Remember me' }).check();

    const posted = page.waitForResponse((response) => response.request().method() === 'POST');
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    const response = await posted;

    expect(response.status()).toBe(303);
    expect(response.headers()['location']).toBe('/trader/orders');
    const cookies = await response.headerValues('set-cookie');
    expect(cookies.find((cookie) => cookie.startsWith('access_token='))).toContain(
      'Max-Age=1209600',
    );
    await expect(page).toHaveURL('/trader/orders');
  });

  test('@AC-21 a wrong password is answered on the page', async ({ page }) => {
    await page.goto('/auth/login');
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill(REFUSED_PASSWORD);
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();

    await expect(page.getByRole('alert')).toHaveText('Incorrect email or password');
    await expect(page.getByLabel('Email')).toHaveValue(TEST_USER_EMAIL);
  });

  for (const [where, width, nav] of [
    ['the side nav', 1280, 'Primary'],
    ['the More list of a phone', 390, 'More'],
  ] as const) {
    test(`@AC-31 Sign out in ${where} clears the session and lands on sign-in`, async ({
      page,
      context,
    }) => {
      await page.setViewportSize({ width, height: 844 });
      await addSessionCookies(page);
      await page.goto('/accounts/profile');
      const answer = posted(page);
      await page
        .getByRole('navigation', { name: nav })
        .first()
        .getByRole('button', { name: 'Sign out' })
        .click();
      const response = await answer;

      expect(response.status()).toBe(303);
      expect(response.headers()['location']).toBe('/auth/login');
      await expect(page).toHaveURL('/auth/login');
      // The sign-in page, not a page of JSON.
      await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible();
      const names = (await context.cookies()).map((cookie) => cookie.name);
      expect(names).not.toContain('access_token');
      expect(names).not.toContain('refresh_token');
    });
  }

  test('the profile is saved by its form and shows what was stored', async ({ page }) => {
    await signInAsNewUser(page);
    await page.goto('/accounts/profile');
    await page.getByLabel('Display name').fill('No Script');
    await page.getByLabel('Metadata (JSON)').fill('{"desk":"futures"}');
    const answer = posted(page);
    await page.getByRole('button', { name: 'Save' }).click();
    const response = await answer;

    expect(response.status()).toBe(303);
    expect(response.headers()['location']).toBe('/accounts/profile');
    await expect(page).toHaveURL('/accounts/profile');
    await expect(page.getByLabel('Display name')).toHaveValue('No Script');
    await expect(page.getByLabel('Metadata (JSON)')).toHaveValue(
      JSON.stringify({ desk: 'futures' }, null, 2),
    );
  });

  test('a profile that is refused keeps what was typed and says why', async ({ page }) => {
    await signInAsNewUser(page);
    await page.goto('/accounts/profile');
    await page.getByLabel('Display name').fill('Kept');
    await page.getByLabel('Metadata (JSON)').fill('{not json');
    await page.getByRole('button', { name: 'Save' }).click();

    await expect(page.getByText('Metadata must be valid JSON').first()).toBeVisible();
    await expect(page.getByLabel('Display name')).toHaveValue('Kept');
    await expect(page.getByLabel('Metadata (JSON)')).toHaveValue('{not json');
  });

  test('an authorized app is disconnected after a question on the page', async ({ page }) => {
    await signInAsNewUser(page);
    await page.goto('/accounts/authorized-apps');
    const apps = page.getByRole('list', { name: 'Authorized apps' });
    const title = apps.locator('[data-slot=row-list-text]').getByText('Claude.ai (E2E)');
    await expect(title).toBeVisible();
    await expect(page.getByLabel('MCP connector URL')).toHaveValue('http://127.0.0.1:9099');
    // Copy is the one thing here that needs JavaScript, so it is not offered.
    await expect(page.getByRole('button', { name: 'Copy', exact: true })).toBeHidden();

    await apps.getByRole('button', { name: 'Disconnect Claude.ai (E2E)' }).click();
    const question = page.getByRole('group', { name: 'Disconnect Claude.ai (E2E)?' });
    await expect(question).toContainText('It will lose access until you re-authorize it.');
    // Asking has revoked nothing.
    await expect(title).toBeVisible();

    await question.getByRole('button', { name: 'Disconnect', exact: true }).click();
    await expect(page.getByRole('status')).toHaveText('Claude.ai (E2E) disconnected');
    await expect(page.getByText('haven’t authorized any apps')).toBeVisible();
    await expect(apps).toHaveCount(0);
  });

  test('Cancel on the disconnect question leaves the app connected', async ({ page }) => {
    await signInAsNewUser(page);
    await page.goto('/accounts/authorized-apps');
    await page.getByRole('button', { name: 'Disconnect Claude.ai (E2E)' }).click();
    await page
      .getByRole('group', { name: 'Disconnect Claude.ai (E2E)?' })
      .getByRole('link', { name: 'Cancel' })
      .click();

    await expect(page).toHaveURL('/accounts/authorized-apps');
    await expect(page.getByRole('group', { name: 'Disconnect Claude.ai (E2E)?' })).toHaveCount(0);
    await expect(
      page.getByRole('list', { name: 'Authorized apps' }).getByRole('listitem'),
    ).toHaveCount(1);
  });

  test('the MCP tool catalog opens a tool to its parameters', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/accounts/mcp-tools');
    const tools = page.getByRole('list', { name: 'Available tools' });
    await tools.getByText('ingest_signal', { exact: true }).click();
    await expect(tools.getByText('symbol', { exact: true })).toBeVisible();
  });

  for (const path of [
    '/accounts/notifications',
    '/accounts/notifications/alert-001',
    '/accounts/sso',
  ]) {
    test(`${path} says that it needs JavaScript`, async ({ page }) => {
      await addAuthCookie(page);
      await page.goto(path);
      await expect(page.getByTestId('needs-javascript')).toHaveText('This screen needs JavaScript');
      await expect(page.getByRole('heading', { level: 1 })).toBeHidden();
    });
  }

  for (const [button, decision] of [
    ['Allow', 'allow'],
    ['Deny', 'deny'],
  ]) {
    test(`the approval page posts ${decision} to the agent`, async ({ page }) => {
      const approveUrl = 'http://127.0.0.1:9099/oauth/approve';
      const txn = signOauthTxn();
      await addAuthCookie(page);
      await page.goto(`/auth/oauth-approve?txn=${encodeURIComponent(txn)}`);
      await page.route(approveUrl, (route) => route.fulfill({ status: 200, body: 'answered' }));
      const sent = page.waitForRequest((request) => request.url() === approveUrl);
      await page.getByRole('button', { name: button, exact: true }).click();
      const request = await sent;

      expect(request.method()).toBe('POST');
      const body = new URLSearchParams(request.postData() ?? '');
      expect(body.get('txn')).toBe(txn);
      expect(body.get('decision')).toBe(decision);
    });
  }
});

// Feature 391 @AC-32: a form that holds a secret cannot be sent before, or without, the page's scripts.
test.describe('without JavaScript: a broker key cannot leave in an address', () => {
  test('@AC-32 /trader/accounts/new is drawn with its button disabled and posts, never gets', async ({
    page,
  }) => {
    const urls: string[] = [];
    page.on('request', (request) => urls.push(request.url()));
    await addAuthCookie(page);
    await page.goto('/trader/accounts/new');

    await expect(page.getByTestId('needs-javascript')).toBeVisible();
    const form = page.locator('form:has(input[name="apiKey"])');
    await expect(form).toHaveAttribute('method', 'POST');
    await expect(form.locator('button[type="submit"]')).toBeDisabled();
    // The page is not shown with scripting off, so the key is set and the button pressed from outside it.
    await form.locator('input[name="apiKey"]').evaluate((input: HTMLInputElement) => {
      input.value = 'PK123';
      input.form?.querySelector<HTMLButtonElement>('button[type="submit"]')?.click();
    });
    await expect(page).toHaveURL('/trader/accounts/new');
    expect(urls.filter((url) => url.includes('PK123'))).toEqual([]);
  });
});
