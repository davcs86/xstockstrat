import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { BROKER_ACCOUNT_ALPACA } from '../fixtures';

/**
 * FR-20 order parity (feature 083, step 26). The Orders table and the order ticket present the same order
 * surfaces as before: all five OrderType values show and can be chosen through the shared `orderShared` maps,
 * and a partial and a full fill both show.
 *
 * Every order type (1 to 5) and both fill states (PARTIALLY_FILLED=2, FILLED=3) come from a stubbed
 * ListOrders, so parity is asserted on fields that differ, not on the shared mock's default orders.
 */

// One order per OrderType, over a partial and a full fill. filledQty < qty on the partial.
const order = (orderId: string, symbol: string, fields: Record<string, number>) => ({
  orderId,
  symbol,
  side: 1,
  status: 1,
  filledQty: 0,
  filledAvgPrice: 0,
  limitPrice: 0,
  stopPrice: 0,
  timeInForce: 1,
  accountId: BROKER_ACCOUNT_ALPACA.id,
  brokerType: 1,
  ...fields,
});
const PARITY_ORDERS = [
  order('op-market', 'AAPL', {
    orderType: 1,
    status: 3,
    qty: 10,
    filledQty: 10,
    filledAvgPrice: 175.5,
  }),
  order('op-limit', 'MSFT', {
    orderType: 2,
    status: 2,
    qty: 20,
    filledQty: 5,
    filledAvgPrice: 299,
    limitPrice: 300,
  }),
  order('op-stop', 'TSLA', { side: 2, orderType: 3, qty: 3, stopPrice: 240 }),
  order('op-stoplimit', 'NVDA', { orderType: 4, qty: 4, limitPrice: 900, stopPrice: 880 }),
  order('op-trailing', 'AMD', { side: 2, orderType: 5, qty: 6, stopPrice: 5 }),
];
const TYPE_LABELS = ['Market', 'Limit', 'Stop', 'Stop Limit', 'Trailing Stop'];

test.describe('FR-20 order parity', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await page.route('**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ accounts: [BROKER_ACCOUNT_ALPACA] }),
      }),
    );
    await page.route('**/xstockstrat.trading.v1.TradingService/ListOrders', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          orders: PARITY_ORDERS,
          page: { totalCount: PARITY_ORDERS.length, nextPageToken: '' },
        }),
      }),
    );
  });

  test('the Orders table shows all 5 order types and both fill states', async ({ page }) => {
    await page.goto('/trader/orders');

    const table = page.getByRole('region', { name: 'Orders' }).getByRole('table');
    for (const label of TYPE_LABELS) {
      await expect(table.getByRole('cell', { name: label, exact: true })).toBeVisible();
    }
    await expect(table.getByText('PARTIALLY_FILLED')).toBeVisible();
    await expect(table.getByText('FILLED', { exact: true })).toBeVisible();
    // The partial fill shows filled < qty (5 of 20).
    const partial = page.getByTestId('order-row-op-limit');
    await expect(partial.getByRole('cell', { name: '5', exact: true })).toBeVisible();
    await expect(partial.getByRole('cell', { name: '20', exact: true })).toBeVisible();
  });

  for (const [name, path] of [
    ['the ticket', '/trader/orders/new'],
    ['the symbol page’s ticket', '/trader/orders/new?symbol=AAPL&from=symbol'],
  ]) {
    test(`${name} offers all 5 order types`, async ({ page }) => {
      await page.goto(path);
      await expect(page.getByLabel('Order type').getByRole('option')).toHaveText(TYPE_LABELS);
      if (path.includes('from=symbol')) {
        // The symbol page is about one symbol: its ticket cannot be turned to another.
        await expect(page.getByLabel('Symbol')).toHaveValue('AAPL');
        await expect(page.getByLabel('Symbol')).not.toBeEditable();
      }
    });
  }
});
