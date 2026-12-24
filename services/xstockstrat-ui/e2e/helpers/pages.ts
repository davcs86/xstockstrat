import { expect, type Page } from '@playwright/test';
import { BROKER_ACCOUNT_ALPACA } from '../fixtures/accounts';
import { ORDER_WORKING } from '../fixtures/orders';
import { addAdminCookie } from './auth';

/** Pages no navigation entry leads to directly: detail pages and form pages, each with a fixture's id. */
export const EXTRA_PAGES: string[] = [
  '/trader/orders/new',
  `/trader/orders/${ORDER_WORKING.orderId}/edit`,
  `/trader/orders/${ORDER_WORKING.orderId}/confirm`,
  `/trader/orders/${ORDER_WORKING.orderId}`,
  '/trader/accounts/new',
  `/trader/accounts/${BROKER_ACCOUNT_ALPACA.id}/credentials`,
];

/** Every address the side navigation offers an admin, in its order. */
export async function navPages(page: Page): Promise<string[]> {
  await page.setViewportSize({ width: 1280, height: 900 });
  await addAdminCookie(page);
  await page.goto('/accounts/profile');
  const hrefs = await page
    .getByRole('navigation', { name: 'Primary' })
    .first()
    .locator('a[data-entry]')
    .evaluateAll((links) => links.map((a) => a.getAttribute('href') ?? ''));
  expect(hrefs.length).toBeGreaterThan(20);
  return hrefs;
}

/** Opens a signed-in page and waits until it has drawn: its h1, and nothing still loading. */
export async function openPage(page: Page, path: string): Promise<void> {
  await page.goto(path);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expect(page.locator('[data-slot=skeleton]')).toHaveCount(0);
  await page.evaluate(() => document.fonts.ready);
}
