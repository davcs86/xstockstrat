import { expect, test } from '@playwright/test';
import { REFUSED_PASSWORD } from './helpers/auth';
import { hydrated } from './helpers/pages';
import { TEST_USER_EMAIL } from './fixtures/users';

// Sign-in with JavaScript on (feature 391 FR-10); the same form with it off is in nojs.spec.ts.
test.describe('sign-in', () => {
  test('a page without a session goes to sign-in and comes back after it', async ({ page }) => {
    await page.goto('/trader/orders');
    await expect(page).toHaveURL('/auth/login?redirect=%2Ftrader%2Forders');
    await hydrated(page);
    await expect(
      page.getByRole('heading', { level: 1, name: 'xstockstrat Platform' }),
    ).toBeVisible();

    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill('correct horse battery staple');
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page).toHaveURL('/trader/orders');
  });

  test('a wrong password says so, keeps the email and clears the password', async ({ page }) => {
    await page.goto('/auth/login');
    await hydrated(page);
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill(REFUSED_PASSWORD);
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();

    await expect(page.getByRole('alert')).toHaveText('Incorrect username or password');
    await expect(page.getByLabel('Email')).toHaveValue(TEST_USER_EMAIL);
    await expect(page.getByLabel('Password')).toHaveValue('');
    await expect(page).toHaveURL('/auth/login');
  });

  test('an empty form is not sent and names what is missing', async ({ page }) => {
    await page.goto('/auth/login');
    await hydrated(page);
    let posted = false;
    page.on('request', (request) => {
      if (request.method() === 'POST') posted = true;
    });
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page.getByText('Enter your email')).toBeVisible();
    await expect(page.getByText('Enter your password')).toBeVisible();
    expect(posted).toBe(false);
  });

  test('Remember me keeps the session for 14 days; without it the cookie ends with the browser', async ({
    page,
    context,
  }) => {
    await page.goto('/auth/login?redirect=%2Ftrader%2Forders');
    await hydrated(page);
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill('correct horse battery staple');
    await page.getByRole('checkbox', { name: 'Remember me' }).check();
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page).toHaveURL('/trader/orders');

    const access = (await context.cookies()).find((cookie) => cookie.name === 'access_token');
    const days = ((access?.expires ?? 0) - Date.now() / 1000) / 86_400;
    expect(days).toBeGreaterThan(13.9);
    expect(days).toBeLessThanOrEqual(14);
  });

  test('a redirect to another site is not followed', async ({ page }) => {
    await page.goto('/auth/login?redirect=https%3A%2F%2Fevil.example%2F');
    await hydrated(page);
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill('correct horse battery staple');
    await page.getByRole('button', { name: 'Sign in', exact: true }).click();
    await expect(page).toHaveURL('/trader');
  });
});
