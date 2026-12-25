import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { toast } from '../helpers/toast';
import { ORDER_FILLED, ORDER_UNKNOWN_INTENT, ORDER_WORKING } from '../fixtures/orders';

/**
 * The order's own page, `/trader/orders/[id]` (feature 096): its ticket, the preview beside it, and Edit and
 * Cancel for a working order only. Data from the shared mock backend (e2e/fixtures/orders.ts).
 */
const CANCEL = '**/xstockstrat.trading.v1.TradingService/CancelOrder';

test.describe('Single order page', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  test('a working order shows the ticket, the preview and its path back to Orders', async ({
    page,
  }) => {
    await page.goto(`/trader/orders/${ORDER_WORKING.orderId}`);
    await expect(page.getByRole('heading', { level: 1, name: 'Order' })).toBeVisible();
    await expect(page.getByText('TSLA', { exact: true })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Order ticket' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Order preview' })).toBeVisible();
    // The origin strategy is the order's own strategyId.
    await expect(page.getByText(ORDER_WORKING.strategyId).first()).toBeVisible();
    await expect(page.getByText('$1,250.00')).toBeVisible();

    const path = page.getByRole('navigation', { name: 'Order path' });
    await expect(path.getByRole('link', { name: 'Orders' })).toHaveAttribute(
      'href',
      '/trader/orders',
    );
    await expect(path.getByText(ORDER_WORKING.orderId)).toHaveAttribute('aria-current', 'page');
    await expect(page.getByRole('link', { name: 'View TSLA position →' })).toHaveAttribute(
      'href',
      '/trader/positions/TSLA',
    );
  });

  test('Edit order opens the edit form in a sheet over the order', async ({ page }) => {
    await page.goto(`/trader/orders/${ORDER_WORKING.orderId}`);
    await page.getByRole('link', { name: 'Edit order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Edit order TSLA' });
    await expect(sheet).toBeVisible();
    await expect(page).toHaveURL(`/trader/orders/${ORDER_WORKING.orderId}/edit`);
    await sheet.getByLabel('Quantity').fill('7');
    await sheet.getByRole('button', { name: 'Save changes' }).click();
    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Order updated')).toBeVisible();
    await expect(page).toHaveURL(`/trader/orders/${ORDER_WORKING.orderId}`);
  });

  test('Cancel order asks first, and cancels only on Confirm cancel', async ({ page }) => {
    let canceled = 0;
    await page.route(CANCEL, (route) => {
      canceled++;
      return route.fulfill({ contentType: 'application/json', body: '{"success":true}' });
    });
    await page.goto(`/trader/orders/${ORDER_WORKING.orderId}`);
    await page.getByRole('button', { name: 'Cancel order' }).click();
    const dialog = page.getByRole('alertdialog', { name: 'Cancel order' });
    await expect(dialog).toContainText('Cancel this TSLA order?');
    await dialog.getByRole('button', { name: 'Dismiss' }).click();
    await expect(dialog).toBeHidden();
    expect(canceled).toBe(0);

    await page.getByRole('button', { name: 'Cancel order' }).click();
    await dialog.getByRole('button', { name: 'Confirm cancel' }).click();
    await expect(dialog).toBeHidden();
    await expect.poll(() => canceled).toBe(1);
  });

  test('a cancel the service refuses is told on the page, once', async ({ page }) => {
    await page.route(CANCEL, (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'failed_precondition', message: 'order already filled' }),
      }),
    );
    await page.goto(`/trader/orders/${ORDER_WORKING.orderId}`);
    await page.getByRole('button', { name: 'Cancel order' }).click();
    await page.getByRole('button', { name: 'Confirm cancel' }).click();
    await expect(page.getByRole('main').getByRole('alert')).toContainText('order already filled');
    await expect(toast(page, 'order already filled')).toHaveCount(0);
  });

  test('a filled order offers no Edit or Cancel', async ({ page }) => {
    await page.goto(`/trader/orders/${ORDER_FILLED.orderId}`);
    await expect(page.getByText('AAPL', { exact: true })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Order ticket' })).toBeVisible();
    await expect(page.getByText('reached a terminal state')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Edit order' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Cancel order' })).toHaveCount(0);
  });

  test('an order whose command outcome is unknown offers no Edit or Cancel', async ({ page }) => {
    await page.goto(`/trader/orders/${ORDER_UNKNOWN_INTENT.orderId}`);
    await expect(page.getByText('Uncertain — verify with broker')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Edit order' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Cancel order' })).toHaveCount(0);
  });
});
