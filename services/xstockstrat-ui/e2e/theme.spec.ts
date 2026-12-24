import { expect, type Page } from '@playwright/test';
import { test } from './helpers/test';
import { addAuthCookie, BASE_URL as origin } from './helpers/auth';

// The theme is right before first paint (feature 391, @AC-12): hooks.server.ts puts the kit's resolution script
// first in <head>, and without JavaScript the tokens' prefers-color-scheme block serves auto.

const themeCookie = (value: string) => [{ name: 'tenantkit_theme', value, url: origin }];

const background = (page: Page) =>
  page
    .locator('html')
    .evaluate((el) => getComputedStyle(el).getPropertyValue('--background').trim());

test('the first response carries the theme script before any stylesheet', async ({ request }) => {
  const html = await (await request.get('/auth/login')).text();
  const head = html.slice(0, html.indexOf('</head>'));
  const script = head.indexOf('<script');
  const stylesheet = head.search(/<link[^>]*rel="stylesheet"|<style/);
  expect(script, 'a script in <head>').toBeGreaterThan(-1);
  expect(head.slice(script, head.indexOf('</script>', script)), 'the first script').toContain(
    'data-resolved',
  );
  expect(stylesheet, 'a stylesheet in <head>').toBeGreaterThan(-1);
  expect(script).toBeLessThan(stylesheet);
});

for (const [theme, device, resolved] of [
  ['light', 'dark', 'light'],
  ['dark', 'light', 'dark'],
  ['auto', 'light', 'light'],
  ['auto', 'dark', 'dark'],
] as const) {
  test.describe(`${theme} on a ${device} device`, () => {
    test.use({ colorScheme: device });

    test(`with JavaScript, the page is ${resolved} before DOMContentLoaded`, async ({
      context,
      page,
    }) => {
      await context.addCookies(themeCookie(theme));
      await page.addInitScript(() => {
        document.addEventListener('DOMContentLoaded', () => {
          document.documentElement.dataset.resolvedAtLoad =
            document.documentElement.dataset.resolved ?? 'unset';
        });
      });
      await page.goto('/auth/login');
      await expect(page.locator('html')).toHaveAttribute('data-resolved-at-load', resolved);
    });
  });
}

test.describe('without JavaScript on a dark device', () => {
  test.use({ javaScriptEnabled: false, colorScheme: 'dark' });

  test('auto shows the dark tokens, served by the media block', async ({ context, page }) => {
    const backgroundOf = async (theme: string) => {
      await context.addCookies(themeCookie(theme));
      await page.goto('/auth/login');
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
      expect(await page.locator('html').getAttribute('data-resolved'), 'no script ran').toBeNull();
      return background(page);
    };
    const auto = await backgroundOf('auto');
    expect(auto).toBe(await backgroundOf('dark'));
    expect(auto).not.toBe(await backgroundOf('light'));
  });
});

test.describe('@AC-12 a choice in Change theme', () => {
  test.use({ colorScheme: 'dark' });

  test('is applied at once and remembered after a reload', async ({ context, page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAuthCookie(page);
    await page.goto('/accounts/profile');
    await expect(page.locator('html')).toHaveAttribute('data-resolved', 'dark');

    await page.getByRole('button', { name: 'Change theme' }).click();
    await page
      .getByRole('dialog', { name: 'Change theme' })
      .getByRole('radio', { name: 'Light' })
      .check();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');

    await page.reload();
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
    const cookie = (await context.cookies()).find((c) => c.name === 'tenantkit_theme');
    expect(cookie?.value).toBe('light');
  });
});
