import { expect } from '@playwright/test';
import { test } from './helpers/test';
import { addAdminCookie, addAuthCookie } from './helpers/auth';

const GROUPS = ['Decide', 'Discover', 'Engine', 'Book', 'Settings'];

test.describe('shell', () => {
  test('@AC-14 the side nav has five named groups and hides admin entries from a non-admin', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAuthCookie(page);
    await page.goto('/accounts/profile');

    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    await expect(nav.locator('[data-nav-group]')).toHaveText(GROUPS);
    for (const group of GROUPS) await expect(nav.getByRole('group', { name: group })).toBeVisible();
    await expect(nav.getByRole('link', { name: 'Users' })).toHaveCount(0);
    await expect(nav.getByRole('link', { name: 'Backfills' })).toHaveCount(0);
    await expect(nav.getByRole('link', { name: 'Profile' })).toHaveAttribute(
      'aria-current',
      'page',
    );
    await expect(nav.locator('[aria-current="page"]')).toHaveCount(1);
  });

  test('an admin sees the admin entries', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAdminCookie(page);
    await page.goto('/accounts/profile');
    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    await expect(nav.getByRole('link', { name: 'Users' })).toBeVisible();
    await expect(nav.getByRole('link', { name: 'Backfills' })).toBeVisible();
  });

  test('@AC-15 a phone has three tabs and More', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await addAuthCookie(page);
    await page.goto('/accounts/profile');

    const tabs = page.getByRole('navigation', { name: 'Primary' }).last();
    await expect(tabs.getByRole('link')).toHaveText(['Opportunities', 'Exposure', 'Orders']);
    const more = tabs.getByRole('button', { name: 'More' });
    await expect(more).toHaveAttribute('aria-current', 'true');

    await more.click();
    const sheet = page.getByRole('dialog', { name: 'More' });
    await expect(sheet.getByRole('link', { name: 'Profile' })).toHaveAttribute(
      'aria-current',
      'page',
    );
    await expect(sheet.getByRole('button', { name: 'Change theme' })).toBeVisible();
    await expect(sheet.getByRole('button', { name: 'Sign out' })).toBeVisible();
  });

  test('the header row holds the alert bell and the copilot toggle, and fits a phone', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await addAuthCookie(page);
    await page.goto('/accounts/profile');
    await expect(page.getByRole('button', { name: /^Alerts/ })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Toggle copilot' })).toBeVisible();
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBe(0);
  });
});
