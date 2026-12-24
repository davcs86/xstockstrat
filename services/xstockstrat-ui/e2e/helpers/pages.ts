import { expect, type Page } from '@playwright/test';
import { ALERT_DETAIL_ID } from '../fixtures/alerts';
import { BROKER_ACCOUNT_ALPACA } from '../fixtures/accounts';
import { ORDER_WORKING } from '../fixtures/orders';
import { SOURCE_TEMPLATE_MCP_CLIENT } from '../fixtures/templates';
import { addAdminCookie } from './auth';

/** Pages no navigation entry leads to directly: detail pages and form pages, each with a fixture's id. */
export const EXTRA_PAGES: string[] = [
  '/trader/orders/new',
  `/trader/orders/${ORDER_WORKING.orderId}/edit`,
  `/trader/orders/${ORDER_WORKING.orderId}/confirm`,
  `/accounts/notifications/${ALERT_DETAIL_ID}`,
  '/trader/positions/AAPL',
  '/insights/strategies/strat-high-001',
  '/insights/strategies/new',
  '/insights/strategies/strat-edit-001/edit',
  '/insights/formulas/new',
  '/insights/backfills/new',
  '/insights/watchlists/new',
  '/insights/signal-sources/new',
  '/insights/signal-sources/example_simple_email/edit',
  `/insights/templates/${SOURCE_TEMPLATE_MCP_CLIENT.meta.templateId}/use`,
  '/config-ui/platform',
  '/config-ui/platform/log_level/edit?env=staging',
  '/config-ui/users/new',
  '/config-ui/users/test-user-100/password',
  '/config-ui/users/test-user-100/roles',
  '/config-ui/templates/formula/new',
  '/config-ui/templates/formula/tpl-formula-zscore/edit',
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

/**
 * Waits until the page's scripts run (the root layout marks it). Before that a typed value can be put back by
 * hydration and a click on a sheet's link follows the link.
 */
export async function hydrated(page: Page): Promise<void> {
  await page.locator('html[data-hydrated]').waitFor({ state: 'attached' });
}

/** Opens a signed-in page and waits until it has drawn: its h1, and nothing still loading. */
export async function openPage(page: Page, path: string): Promise<void> {
  await page.goto(path);
  await hydrated(page);
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible();
  await expect(page.locator('[data-slot=skeleton]')).toHaveCount(0);
  await page.evaluate(() => document.fonts.ready);
}
