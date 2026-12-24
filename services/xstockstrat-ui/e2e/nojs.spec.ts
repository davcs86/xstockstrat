import { expect, test } from '@playwright/test';
import { REFUSED_PASSWORD } from './helpers/auth';
import { TEST_USER_EMAIL } from './fixtures/users';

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

    await expect(page.getByRole('alert')).toHaveText('Incorrect username or password');
    await expect(page.getByLabel('Email')).toHaveValue(TEST_USER_EMAIL);
  });
});
