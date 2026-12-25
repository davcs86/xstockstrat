import { randomUUID } from 'node:crypto';
import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import {
  addAuthCookie,
  addCookieWithRoles,
  BASE_URL,
  REFRESH_REVOKED_TOKEN,
  signExpiredTestJwt,
} from '../helpers/auth';
import { toast } from '../helpers/toast';
import { PROFILE_EDITOR, TEST_USER_EMAIL, TEST_USER_ID, USER_PROFILE } from '../fixtures/users';

/**
 * /accounts/profile (feature 391): loaded on the server from the mock backend's per-user profile, saved by a
 * form action. A test that saves signs in as PROFILE_EDITOR, so it changes nothing another test reads.
 */

const PAGE = '/accounts/profile';

test.describe('Accounts — Profile', () => {
  test('unauthenticated visit redirects to /auth/login', async ({ page }) => {
    const res = await page.request.get(PAGE, { maxRedirects: 0 });
    expect(res.status()).toBe(303);
    expect(res.headers()['location']).toBe('/auth/login?redirect=%2Faccounts%2Fprofile');
  });

  test('authenticated session renders profile with user_id and email read-only', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);

    await expect(page.getByRole('heading', { level: 1, name: 'My Profile' })).toBeVisible();
    const userId = page.getByRole('textbox', { name: 'User ID' });
    const email = page.getByRole('textbox', { name: 'Email' });
    await expect(userId).toHaveValue(TEST_USER_ID);
    await expect(email).toHaveValue(TEST_USER_EMAIL);
    // Read-only, and not posted: neither has a name.
    await expect(userId).not.toBeEditable();
    await expect(email).not.toBeEditable();
    await expect(userId).not.toHaveAttribute('name');
    await expect(email).not.toHaveAttribute('name');
    await expect(page.getByLabel('Display name')).toHaveValue(USER_PROFILE.displayName);
    await expect(page.getByLabel('Phone')).toHaveValue(USER_PROFILE.phone);
    await expect(page.getByLabel('Metadata (JSON)')).toHaveValue(
      JSON.stringify(USER_PROFILE.metadata, null, 2),
    );
  });

  test('a page opened after its link was only touched shows what is stored then, not at the touch', async ({
    page,
  }) => {
    const id = `test-user-profile-${randomUUID()}`;
    await addCookieWithRoles(page, [], { id, email: `${id}@example.com` });
    await page.goto('/accounts/mcp-tools');
    const link = page.getByRole('navigation').getByRole('link', { name: 'Profile' });
    await link.hover();
    // Long enough for a load that a touch would start.
    await page.waitForTimeout(600);
    const name = `Changed ${id}`;
    const saved = await page.request.put('/accounts/api/profile', { data: { displayName: name } });
    expect(saved.ok()).toBe(true);

    await link.click();
    await expect(page.getByRole('heading', { level: 1, name: 'My Profile' })).toBeVisible();
    await expect(page.getByLabel('Display name')).toHaveValue(name);
  });

  test('Save stores the display name, the phone and the metadata, and says so', async ({
    page,
  }) => {
    await addCookieWithRoles(page, [], PROFILE_EDITOR);
    await page.goto(PAGE);
    const name = `Editor ${Date.now()}`;
    await page.getByLabel('Display name').fill(name);
    await page.getByLabel('Phone').fill('+15550100');
    await page.getByLabel('Metadata (JSON)').fill('{"desk":"options"}');
    await page.getByRole('button', { name: 'Save' }).click();

    await expect(toast(page, 'Profile updated')).toBeVisible();
    await page.reload();
    await expect(page.getByLabel('Display name')).toHaveValue(name);
    await expect(page.getByLabel('Phone')).toHaveValue('+15550100');
    await expect(page.getByLabel('Metadata (JSON)')).toHaveValue(
      JSON.stringify({ desk: 'options' }, null, 2),
    );
  });

  test('metadata that is not JSON is refused under its field and nothing is saved', async ({
    page,
  }) => {
    await addCookieWithRoles(page, [], PROFILE_EDITOR);
    await page.goto(PAGE);
    await page.getByLabel('Display name').fill('Never saved');
    await page.getByLabel('Metadata (JSON)').fill('{not json');
    await page.getByRole('button', { name: 'Save' }).click();

    await expect(page.getByText('Metadata must be valid JSON').first()).toBeVisible();
    await expect(page.getByLabel('Metadata (JSON)')).toHaveValue('{not json');
    await expect(page.getByText('Profile updated')).toHaveCount(0);
    await page.reload();
    await expect(page.getByLabel('Display name')).not.toHaveValue('Never saved');
  });

  test('@AC-17 at a 980 px wide window the profile form is 448 px wide', async ({ page }) => {
    await page.setViewportSize({ width: 980, height: 900 });
    await addAuthCookie(page);
    await page.goto(PAGE);
    const form = await page.locator('main form').filter({ hasText: 'Display name' }).boundingBox();
    expect(form?.width).toBe(448);
  });

  test('@AC-30 a save after the session ended is not reported as saved', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);
    await page.context().addCookies([
      { name: 'access_token', value: await signExpiredTestJwt(), url: BASE_URL },
      { name: 'refresh_token', value: REFRESH_REVOKED_TOKEN, url: BASE_URL },
    ]);

    await page.getByLabel('Display name').fill('Dana');
    const posted = page.waitForResponse(
      (r) => r.request().method() === 'POST' && new URL(r.url()).pathname === PAGE,
    );
    await page.getByRole('button', { name: 'Save' }).click();

    // The session handle answers the action itself: a 303 to the address the kit reads as "signed out".
    expect(await (await posted).json()).toEqual({
      type: 'redirect',
      status: 303,
      location: '/login?redirect=%2Faccounts%2Fprofile',
    });
    await expect(page.getByRole('link', { name: 'Sign in' })).toBeVisible();
    await expect(page.getByLabel('Display name')).toHaveValue('Dana');
    await expect(page.getByText('Profile updated')).toHaveCount(0);
    await expect(page).toHaveURL(PAGE);
  });
});
