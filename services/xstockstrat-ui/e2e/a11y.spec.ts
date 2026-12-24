import AxeBuilder from '@axe-core/playwright';
import { expect } from '@playwright/test';
import { test } from './helpers/test';
import { addAdminCookie, BASE_URL } from './helpers/auth';
import { EXTRA_PAGES, navPages, openPage } from './helpers/pages';

// Every page passes axe in both themes at a phone's width and at a wide one (feature 391).
const WIDTHS = [390, 1280];

for (const theme of ['light', 'dark'] as const) {
  test.describe(`${theme} theme`, () => {
    test.use({ colorScheme: theme });
    test.beforeEach(async ({ context }) => {
      await context.addCookies([{ name: 'tenantkit_theme', value: theme, url: BASE_URL }]);
    });

    test('sign-in passes axe', async ({ page }) => {
      for (const width of WIDTHS) {
        await page.setViewportSize({ width, height: 900 });
        await page.goto('/auth/login');
        const { violations } = await new AxeBuilder({ page }).analyze();
        expect.soft(violations, `axe at ${width} px`).toEqual([]);
      }
    });

    test('every signed-in page passes axe', async ({ page }) => {
      test.setTimeout(600_000);
      const pages = [...(await navPages(page)), ...EXTRA_PAGES];
      await addAdminCookie(page);
      for (const path of pages) {
        for (const width of WIDTHS) {
          await test.step(`${path} at ${width} px`, async () => {
            await page.setViewportSize({ width, height: 900 });
            await openPage(page, path);
            await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
            const { violations } = await new AxeBuilder({ page }).analyze();
            expect
              .soft(
                violations.map(
                  (v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join(' | ')}`,
                ),
                `${path} at ${width} px`,
              )
              .toEqual([]);
          });
        }
      }
    });
  });
}
