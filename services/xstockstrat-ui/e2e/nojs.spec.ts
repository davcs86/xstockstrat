import { expect, test } from '@playwright/test';
import { REFUSED_PASSWORD, addAuthCookie } from './helpers/auth';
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
