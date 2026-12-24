import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { ORDER_FILLED, ORDER_UNKNOWN_INTENT } from '../fixtures/orders';

/**
 * The order-intent uncertainty badge (feature 101, exactly-once order intent): the order page shows it beside
 * the status only for `IntentState.UNKNOWN`, a broker call whose outcome the platform never confirmed.
 */
test.describe('Order intent-state badge', () => {
  test('an order with an unknown broker-call outcome shows the uncertainty badge', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto(`/trader/orders/${ORDER_UNKNOWN_INTENT.orderId}`);
    await expect(page.getByText('MSFT', { exact: true })).toBeVisible();
    await expect(page.getByText('Uncertain — verify with broker')).toBeVisible();
  });

  test('a normally-resolved order shows no uncertainty badge', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(`/trader/orders/${ORDER_FILLED.orderId}`);
    await expect(page.getByText('AAPL', { exact: true })).toBeVisible();
    await expect(page.getByText('Uncertain — verify with broker')).toHaveCount(0);
  });
});
