import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { openSymbol, openTicket } from '../helpers/symbolPage';
import { toast } from '../helpers/toast';
import { BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE } from '../fixtures';

// The symbol page's ticket (features 110 and 391) sends the raw signal confidence, never the ordinal conviction,
// and lets the quantity stay blank so the service sizes the order. Any other ticket requires a quantity.

function opp(symbol: string, signalConfidence: number, conviction = 0.7) {
  return {
    symbol,
    action: 1, // ENTER
    conviction,
    passingConditions: 2,
    totalConditions: 3,
    thesis: 'signal',
    strategyId: 'quality-dip-buy',
    source: 'watchlist',
    validUntil: new Date('2030-01-01T14:30:00Z').toISOString(),
    opportunityKey: `u1|${symbol}|quality-dip-buy`,
    provenance: ['watchlist'],
    signalConfidence,
  };
}

const json = (body: unknown) => ({
  status: 200,
  contentType: 'application/json',
  body: JSON.stringify(body),
});

const mockAccounts = (page: Page, accounts: unknown[]) =>
  page.route('**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts', (route) =>
    route.fulfill(json({ accounts })),
  );

const mockOpps = (page: Page, opportunities: unknown[]) =>
  page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) =>
    route.fulfill(json({ opportunities })),
  );

/** Every PlaceOrder body, each answered as an order the service sized itself. */
async function capturePlaceOrder(page: Page): Promise<Record<string, unknown>[]> {
  const sent: Record<string, unknown>[] = [];
  await page.route('**/xstockstrat.trading.v1.TradingService/PlaceOrder', (route) => {
    sent.push(route.request().postDataJSON() as Record<string, unknown>);
    return route.fulfill(json({ orderId: 'mock-order-001', status: 3, qty: 5, stopPrice: 0 }));
  });
  return sent;
}

const HINT = (percent: number) => `Leave quantity blank to auto-size at ${percent}% confidence.`;

test.describe('signal-confidence ticket', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await mockAccounts(page, [BROKER_ACCOUNT_ALPACA]);
  });

  test('@AC-1 @AC-3 a blank quantity in the symbol page ticket is sized by the signal confidence', async ({
    page,
  }) => {
    await mockOpps(page, [opp('CAPR', 0.82)]);
    const orders = await capturePlaceOrder(page);
    await openSymbol(page, '/trader/positions/CAPR');
    const sheet = await openTicket(page);
    // Nothing of the signal is carried in the address.
    await expect(page).toHaveURL('/trader/orders/new?symbol=CAPR&from=symbol');
    await expect(sheet.getByLabel('Symbol')).toHaveValue('CAPR');
    await expect(sheet.getByLabel('Symbol')).not.toBeEditable();
    await expect(sheet.getByText(HINT(82))).toBeVisible();
    await expect(sheet.getByLabel('Quantity')).toHaveValue('');
    await sheet.getByRole('button', { name: 'BUY CAPR', exact: true }).click();

    await expect(sheet).toBeHidden();
    await expect(page).toHaveURL('/trader/positions/CAPR');
    await expect(toast(page, 'Order placed:')).toContainText('qty 5');
    expect(orders).toHaveLength(1);
    // Connect-JSON leaves a 0 out: the quantity is absent, never NaN and never above 0.
    expect(Number(orders[0].qty ?? 0)).toBeLessThanOrEqual(0);
    expect(orders[0].confidence).toBe(0.82);
    expect(orders[0].symbol).toBe('CAPR');
  });

  test('@AC-4 the confidence sent is the raw signal value, not the ordinal conviction', async ({
    page,
  }) => {
    await mockOpps(page, [opp('CAPR', 0.3, 0.95)]);
    const orders = await capturePlaceOrder(page);
    await openSymbol(page, '/trader/positions/CAPR');
    // The ordinal keeps its own rendering on the page.
    await expect(page.getByText('2/3 conditions')).toBeVisible();
    const sheet = await openTicket(page);
    await expect(sheet.getByText(HINT(30))).toBeVisible();
    await sheet.getByRole('button', { name: 'BUY CAPR', exact: true }).click();
    await expect.poll(() => orders.length).toBe(1);
    expect(orders[0].confidence).toBe(0.3);
  });

  test('@AC-7 a typed quantity wins over the sizing', async ({ page }) => {
    await mockOpps(page, [opp('CAPR', 0.82)]);
    const orders = await capturePlaceOrder(page);
    await openSymbol(page, '/trader/positions/CAPR');
    const sheet = await openTicket(page);
    await expect(sheet.getByText(HINT(82))).toBeVisible();
    await sheet.getByLabel('Quantity').fill('50');
    await sheet.getByRole('button', { name: 'BUY CAPR', exact: true }).click();
    await expect.poll(() => orders.length).toBe(1);
    expect(orders[0].qty).toBe(50);
    expect(orders[0].confidence).toBe(0.82);
  });

  test('@AC-2 each symbol is sized by its own confidence', async ({ page }) => {
    test.slow();
    const orders = await capturePlaceOrder(page);
    for (const [symbol, confidence] of [
      ['CAPR', 0.9],
      ['NVDA', 0.3],
    ] as const) {
      await page.unroute('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities');
      await mockOpps(page, [opp(symbol, confidence)]);
      await openSymbol(page, `/trader/positions/${symbol}`);
      const sheet = await openTicket(page);
      await expect(sheet.getByText(HINT(confidence * 100))).toBeVisible();
      await sheet.getByRole('button', { name: `BUY ${symbol}`, exact: true }).click();
      await expect(sheet).toBeHidden();
    }
    expect(orders.map((order) => order.confidence)).toEqual([0.9, 0.3]);
  });

  test('@AC-10 R:R and the suggested size are shown only: neither is put in the order', async ({
    page,
  }) => {
    const orders = await capturePlaceOrder(page);
    await openSymbol(page, '/trader/positions/CAPR');
    const sheet = await openTicket(page);
    await expect(sheet.getByTestId('rr-ratio')).toHaveText('2.0:1');
    await expect(sheet.getByTestId('suggested-shares')).toBeVisible();
    await expect(sheet.getByLabel('Quantity')).toHaveValue('');
    await sheet.getByLabel('Quantity').fill('3');
    await sheet.getByRole('button', { name: 'BUY CAPR', exact: true }).click();
    await expect.poll(() => orders.length).toBe(1);
    expect(Object.keys(orders[0]).sort()).toEqual(
      [
        'accountId',
        'clientOrderId',
        'confidence',
        'orderType',
        'qty',
        'side',
        'symbol',
        'timeInForce',
        'tradingMode',
      ].sort(),
    );
    expect(orders[0].qty).toBe(3);
  });

  test('a symbol with no signal keeps the quantity required in its ticket', async ({ page }) => {
    await mockOpps(page, []);
    const orders = await capturePlaceOrder(page);
    await openSymbol(page, '/trader/positions/CAPR');
    const sheet = await openTicket(page);
    await expect(sheet.getByText(/auto-size/)).toHaveCount(0);
    await sheet.getByRole('button', { name: 'BUY CAPR', exact: true }).click();
    await expect(sheet.getByText('Enter a quantity greater than 0')).toBeVisible();
    expect(orders).toHaveLength(0);
  });

  test('the ticket of the Trade card is the same ticket', async ({ page }) => {
    await mockOpps(page, [opp('CAPR', 0.82)]);
    await openSymbol(page, '/trader/positions/CAPR');
    await page.locator('#trade').getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    await expect(sheet.getByText(HINT(82))).toBeVisible();
    await sheet.getByRole('button', { name: 'Cancel' }).click();
    await expect(sheet).toBeHidden();
    await expect(page).toHaveURL('/trader/positions/CAPR');
  });

  test('its own page sizes the same way, and goes back to the symbol page', async ({ page }) => {
    await mockOpps(page, [opp('CAPR', 0.82)]);
    const orders = await capturePlaceOrder(page);
    await page.goto('/trader/orders/new?symbol=CAPR&from=symbol');
    await expect(page.getByRole('link', { name: 'CAPR', exact: true })).toHaveAttribute(
      'href',
      '/trader/positions/CAPR',
    );
    await expect(page.getByText(HINT(82))).toBeVisible();
    await page.getByRole('button', { name: 'BUY CAPR', exact: true }).click();
    await expect(page).toHaveURL('/trader/positions/CAPR');
    expect(orders[0].confidence).toBe(0.82);
  });

  test('@AC-5 @AC-6 a ticket that is not the symbol page one requires a quantity, signal or not', async ({
    page,
  }) => {
    await mockOpps(page, [opp('CAPR', 0.82)]);
    const orders = await capturePlaceOrder(page);
    // The ticket "Place order" opens over /trader and /trader/orders, prefilled or not.
    for (const address of ['/trader/orders/new?symbol=CAPR', '/trader/orders/new']) {
      await page.goto(address);
      await expect(page.getByRole('heading', { level: 1, name: 'Place order' })).toBeVisible();
      // The button is disabled until the page's scripts run; a value typed before that would be lost.
      await expect(page.getByRole('button', { name: /^BUY/ })).toBeEnabled();
      await expect(page.getByLabel('Symbol')).toBeEditable();
      await page.getByLabel('Symbol').fill('CAPR');
      await expect(page.getByText(/auto-size/)).toHaveCount(0);
      await page.getByRole('button', { name: 'BUY CAPR', exact: true }).click();
      await expect(page.getByText('Enter a quantity greater than 0')).toBeVisible();
    }
    expect(orders).toHaveLength(0);
  });
});

test.describe('the ticket and an offline account', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await mockAccounts(page, [BROKER_ACCOUNT_OFFLINE]);
  });

  test('feature 162 @AC-1 the symbol page ticket stays the broker ticket: it never records', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    const sheet = await openTicket(page);
    await expect(sheet.getByTestId('ticket-account')).toContainText(
      BROKER_ACCOUNT_OFFLINE.displayName,
    );
    await expect(sheet.getByRole('button', { name: 'BUY AAPL', exact: true })).toBeVisible();
    await expect(sheet.getByRole('button', { name: /Record/ })).toHaveCount(0);
    await expect(sheet.getByLabel('Order type')).toBeVisible();
    await expect(sheet.getByLabel('Fill price (optional)')).toHaveCount(0);
  });

  test('feature 159 @AC-1 any other ticket records the order instead of routing it', async ({
    page,
  }) => {
    const orders = await capturePlaceOrder(page);
    await page.goto('/trader/orders/new?symbol=HONA');
    const record = page.getByRole('button', { name: 'Record BUY HONA', exact: true });
    await expect(record).toBeEnabled();
    await expect(page.getByLabel('Order type')).toHaveCount(0);
    await page.getByLabel('Quantity').fill('1');
    await record.click();
    await expect(toast(page, 'Order recorded:')).toBeVisible();
    expect(orders[0]).toMatchObject({ symbol: 'HONA', qty: 1, orderType: 'ORDER_TYPE_MARKET' });
  });
});
