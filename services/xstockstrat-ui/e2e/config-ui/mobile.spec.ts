import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie } from '../helpers/auth';
import { openConfigEdit } from '../helpers/configEdit';

// The config-ui pages on a phone: one markup at every width, a wide table scrolls inside its own region.
test.use({ viewport: { width: 390, height: 844 } });

const sideways = (page: Page) =>
  page.evaluate(() => document.scrollingElement!.scrollWidth - innerWidth);

test.describe('config-ui on a phone', () => {
  test.beforeEach(async ({ page }) => {
    await addAdminCookie(page);
  });

  for (const path of [
    '/config-ui?env=staging',
    '/config-ui/users',
    '/config-ui/templates',
    '/config-ui/sources',
    '/config-ui/audit',
    '/config-ui/fundamentals-scan',
  ]) {
    test(`${path} does not scroll sideways`, async ({ page }) => {
      await page.goto(path);
      await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
      await expect(page.getByRole('main').locator('[data-slot="skeleton"]')).toHaveCount(0);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
    });
  }

  test('the keys table scrolls inside its region, and Edit opens the sheet over it', async ({
    page,
  }) => {
    await page.goto('/config-ui?env=staging');
    const region = page.getByRole('region', { name: 'Config keys' });
    await expect(region).toBeVisible();
    expect(await region.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);

    const trigger = page.getByRole('button', { name: 'Actions for platform.log_level' });
    await trigger.scrollIntoViewIfNeeded();
    const sheet = await openConfigEdit(page, 'platform.log_level');
    const box = await sheet.boundingBox();
    expect(box?.width).toBeLessThanOrEqual(390);
    expect(await sideways(page)).toBeLessThanOrEqual(0);
  });
});
