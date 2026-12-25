import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';

// Feature 124 (AC-9): a breadcrumb's label names no other region of its page, and its last crumb is no
// link. Every match is exact: the default one is a case-insensitive substring.
const SITES = [
  { path: '/config-ui/platform', label: 'Namespace path', last: 'platform' },
  { path: '/config-ui/audit', label: 'Audit log path', last: 'Audit Log' },
];

test.describe('config-ui breadcrumbs', () => {
  for (const site of SITES) {
    test(`${site.path}: its label names one region and its last crumb is no link`, async ({
      page,
    }) => {
      await addAuthCookie(page);
      await page.goto(site.path);

      const crumbs = page.getByLabel(site.label, { exact: true });
      await expect(crumbs).toHaveCount(1);
      await expect(crumbs.locator('[aria-current="page"]')).toHaveText(site.last);
      await expect(page.getByRole('link', { name: site.last, exact: true })).toHaveCount(0);
    });
  }

  test('the audit page crumb reads Config and links to /config-ui', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui/audit');

    await expect(
      page
        .getByLabel('Audit log path', { exact: true })
        .getByRole('link', { name: 'Config', exact: true }),
    ).toHaveAttribute('href', '/config-ui');
  });

  test('Audit log: the "Audit Log" crumb and the "Audit log" navigation entry do not collide', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAuthCookie(page);
    await page.goto('/config-ui/audit');

    await expect(page.getByText('Audit Log', { exact: true })).toHaveCount(1);
    await expect(
      page
        .getByRole('navigation', { name: 'Primary' })
        .first()
        .getByRole('link', { name: 'Audit log', exact: true }),
    ).toHaveAttribute('aria-current', 'page');
  });
});
