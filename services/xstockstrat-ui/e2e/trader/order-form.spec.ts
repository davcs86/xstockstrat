import { expect, type Locator, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addCookieWithRoles } from '../helpers/auth';
import { toast } from '../helpers/toast';
import { BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_OFFLINE } from '../fixtures';

/**
 * The order ticket opened from the dashboard (design 391, owner decision 15): "Place order" on `/trader`
 * opens `/trader/orders/new` in a sheet. The mock backend answers PlaceOrder with
 * { orderId: 'mock-order-001', status: 3 } (FILLED).
 */

const LIST_ACCOUNTS = '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts';
const PLACE_ORDER = '**/xstockstrat.trading.v1.TradingService/PlaceOrder';

async function openTicket(page: Page): Promise<Locator> {
  // The order book is read by the browser: once it shows, the link opens a sheet, not a page.
  await expect(page.getByTestId('order-book-table').getByRole('table')).toBeVisible();
  await page.getByRole('link', { name: 'Place order' }).click();
  const sheet = page.getByRole('dialog', { name: 'Place order' });
  await expect(sheet).toBeVisible();
  return sheet;
}

test.describe('Order ticket from the dashboard', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
    // One account, so it is the selected one and the ticket's button is enabled.
    await page.route(LIST_ACCOUNTS, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ accounts: [BROKER_ACCOUNT_ALPACA] }),
      }),
    );
    await page.goto('/trader');
    await expect(page.getByRole('heading', { level: 1, name: 'Trade' })).toBeVisible();
  });

  test('Place order opens the ticket in a sheet over the dashboard, at its own address', async ({
    page,
  }) => {
    const sheet = await openTicket(page);
    await expect(page).toHaveURL('/trader/orders/new');
    await expect(page.getByRole('heading', { level: 1, name: 'Trade' })).toBeAttached();
    // Not opened from a symbol page: the symbol is a free field.
    await expect(sheet.getByLabel('Symbol')).toBeEditable();
    await expect(sheet.getByRole('radio', { name: 'Buy' })).toBeChecked();
    await expect(sheet.getByRole('radio', { name: 'Sell' })).toBeVisible();
  });

  test('the limit price shows for Limit and Stop Limit only', async ({ page }) => {
    const sheet = await openTicket(page);
    const limit = sheet.getByLabel('Limit price');
    await expect(limit).toHaveCount(0);
    await sheet.getByLabel('Order type').selectOption({ label: 'Limit' });
    await expect(limit).toBeVisible();
    await sheet.getByLabel('Order type').selectOption({ label: 'Stop Limit' });
    await expect(limit).toBeVisible();
    await expect(sheet.getByLabel('Stop price')).toBeVisible();
    await sheet.getByLabel('Order type').selectOption({ label: 'Stop' });
    await expect(limit).toHaveCount(0);
    await sheet.getByLabel('Order type').selectOption({ label: 'Trailing Stop' });
    await expect(sheet.getByLabel('Trail amount')).toBeVisible();
  });

  test('a placed order closes the sheet and says its id, status, quantity and stop', async ({
    page,
  }) => {
    const sheet = await openTicket(page);
    await sheet.getByLabel('Symbol').fill('aapl');
    await sheet.getByLabel('Quantity').fill('5');
    await sheet.getByRole('button', { name: 'BUY AAPL' }).click();

    await expect(sheet).toBeHidden();
    // The computed quantity and stop are shown at submission (C-14, feature 023).
    await expect(toast(page, /Order placed: mock-order-001 \(FILLED\)/)).toContainText(
      'qty 5, stop 148.25',
    );
    await expect(page).toHaveURL('/trader');
  });

  test('time in force offers its six choices and is sent as its Connect-JSON name (AC-5)', async ({
    page,
  }) => {
    let sentTif: unknown;
    await page.route(PLACE_ORDER, async (route) => {
      sentTif = route.request().postDataJSON().timeInForce;
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          orderId: 'mock-order-gtc-001',
          status: 3,
          qty: 5,
          tradingMode: 1,
          timeInForce: 'TIME_IN_FORCE_GTC',
        }),
      });
    });
    const sheet = await openTicket(page);
    const tif = sheet.getByLabel('Time in force');
    await expect(tif.getByRole('option', { selected: true })).toHaveText('Day');
    await expect(tif.getByRole('option')).toHaveText(['Day', 'GTC', 'IOC', 'FOK', 'OPG', 'CLS']);
    await tif.selectOption({ label: 'GTC' });
    await sheet.getByLabel('Symbol').fill('aapl');
    await sheet.getByLabel('Quantity').fill('5');
    await sheet.getByRole('button', { name: 'BUY AAPL' }).click();

    await expect(toast(page, /mock-order-gtc-001/)).toBeVisible();
    expect(sentTif).toBe('TIME_IN_FORCE_GTC');
  });

  test('a refused order keeps the sheet and shows the service’s words', async ({ page }) => {
    await page.route(PLACE_ORDER, (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'invalid_argument', message: 'Insufficient buying power' }),
      }),
    );
    const sheet = await openTicket(page);
    await sheet.getByLabel('Symbol').fill('TSLA');
    await sheet.getByLabel('Quantity').fill('1000');
    await sheet.getByRole('button', { name: 'BUY TSLA' }).click();
    await expect(sheet.getByRole('alert')).toContainText('Insufficient buying power');
    await expect(sheet.getByLabel('Quantity')).toHaveValue('1000');
  });

  test('the order nonce is kept on a failed resubmit and replaced after a success', async ({
    page,
  }) => {
    // Feature 101 (FR-1, FR-2): one idempotency nonce for one order, read here from the wire.
    const nonces: string[] = [];
    let failNext = true;
    await page.route(PLACE_ORDER, async (route) => {
      nonces.push(route.request().postDataJSON().clientOrderId ?? '');
      if (failNext) {
        await route.fulfill({
          status: 400,
          contentType: 'application/json',
          body: JSON.stringify({ code: 'invalid_argument', message: 'Insufficient buying power' }),
        });
        return;
      }
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ orderId: 'mock-order-001', status: 3, tradingMode: 1 }),
      });
    });

    const sheet = await openTicket(page);
    await sheet.getByLabel('Symbol').fill('TSLA');
    await sheet.getByLabel('Quantity').fill('1000');
    await sheet.getByRole('button', { name: 'BUY TSLA' }).click();
    await expect(sheet.getByRole('alert')).toContainText('Insufficient buying power');

    failNext = false;
    await sheet.getByRole('button', { name: 'BUY TSLA' }).click();
    await expect(toast(page, /mock-order-001/)).toBeVisible();
    expect(nonces).toHaveLength(2);
    expect(nonces[1]).toBe(nonces[0]);

    // The next order is a new one.
    await expect(sheet).toBeHidden();
    await openTicket(page);
    await sheet.getByLabel('Symbol').fill('AAPL');
    await sheet.getByLabel('Quantity').fill('1');
    await sheet.getByRole('button', { name: 'BUY AAPL' }).click();
    await expect.poll(() => nonces).toHaveLength(3);
    expect(nonces[2]).not.toBe(nonces[0]);
  });

  test('the header shows the selected account’s mode, and the ticket repeats it', async ({
    page,
  }) => {
    await expect(
      page.locator('[data-slot="app-shell-header"]').getByText(/^(Paper|Live)$/),
    ).toHaveText('Paper');
    const sheet = await openTicket(page);
    await expect(sheet.getByTestId('ticket-account')).toContainText('Paper');
  });

  for (const account of [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE]) {
    test(`@AC-91 an order on ${account.displayName} is sent at once, with no question`, async ({
      page,
    }) => {
      const sent: Record<string, unknown>[] = [];
      page.on('request', (request) => {
        if (request.url().endsWith('/PlaceOrder')) sent.push(request.postDataJSON());
      });
      await page.route(LIST_ACCOUNTS, (route) =>
        route.fulfill({
          contentType: 'application/json',
          body: JSON.stringify({ accounts: [account] }),
        }),
      );
      await page.goto('/trader');
      const sheet = await openTicket(page);
      await sheet.getByLabel('Symbol').fill('AAPL');
      await sheet.getByLabel('Quantity').fill('3');
      await sheet.getByRole('button', { name: /BUY AAPL$/ }).click();
      await expect(toast(page, 'mock-order-001')).toBeVisible();
      expect(sent).toHaveLength(1);
      expect(sent[0]).toMatchObject({ accountId: account.id, tradingMode: 'TRADING_MODE_PAPER' });
    });
  }

  test('@AC-29 the ticket shows the live account it trades, and the question names it', async ({
    page,
  }) => {
    await addCookieWithRoles(page, ['trader']);
    await page.route(LIST_ACCOUNTS, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ accounts: [BROKER_ACCOUNT_LIVE] }),
      }),
    );
    await page.route('**/xstockstrat.trading.v1.TradingService/GetTradingEnvironment', (route) =>
      route.fulfill({ contentType: 'application/json', body: '{"liveTradingEnabled":true}' }),
    );
    await page.goto('/trader');
    const sheet = await openTicket(page);
    await expect(
      sheet.getByTestId('ticket-account').getByText('Live', { exact: true }),
    ).toBeVisible();
    await sheet.getByLabel('Symbol').fill('AAPL');
    await sheet.getByLabel('Quantity').fill('3');
    await sheet.getByRole('button', { name: 'BUY AAPL' }).click();
    const dialog = page.getByRole('alertdialog', { name: 'Place live order?' });
    await expect(dialog.getByText('Live', { exact: true })).toBeVisible();
    await expect(dialog.getByText('Alpaca live')).toBeVisible();
  });
});

test.describe('@AC-3 @AC-12 the selected account’s mode is unknown', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
    await page.route(LIST_ACCOUNTS, (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'unavailable', message: 'down' }),
      }),
    );
  });

  test('@AC-3 no order is sent, and the ticket shows no Paper label', async ({ page }) => {
    let sent = 0;
    await page.route(PLACE_ORDER, (route) => {
      sent += 1;
      return route.abort();
    });
    await page.goto('/trader/orders/new');
    await expect(page.getByTestId('ticket-account').getByRole('alert')).toContainText(
      'Failed to load accounts',
    );
    await page.getByLabel('Symbol').fill('AAPL');
    await page.getByLabel('Quantity').fill('1');
    await page.getByLabel('Quantity').press('Enter');
    await expect(page.getByRole('button', { name: 'BUY AAPL' })).toBeDisabled();
    expect(sent).toBe(0);
    await expect(page.getByText(/^paper$/i)).toHaveCount(0);
  });

  // A group heading of the portfolio is its stored mode, so the check is on the account's own places (390 D-69).
  const traderPages = [
    { path: '/trader', heading: 'Trade' },
    { path: '/trader/orders', heading: 'Orders' },
    { path: '/trader/positions', heading: 'Exposure' },
    { path: '/trader/positions/AAPL', heading: 'AAPL' },
    { path: '/trader/portfolio', heading: 'Portfolio' },
    { path: '/trader/accounts', heading: 'Broker Accounts' },
  ];
  for (const { path, heading } of traderPages) {
    test(`@AC-12 ${path} labels no account as Paper`, async ({ page }) => {
      await page.goto(path);
      await expect(page.getByRole('heading', { level: 1, name: heading })).toBeVisible();
      await expect(
        page.getByRole('main').getByRole('alert').getByText('Failed to load accounts').first(),
      ).toBeVisible();
      await expect(
        page.locator('[data-slot="app-shell-header"]').getByText(/^(paper|live)$/i),
      ).toHaveCount(0);
      await expect(page.getByTestId('ticket-account').getByText(/^paper$/i)).toHaveCount(0);
      await expect(page.locator('[data-testid^="account-row-"]')).toHaveCount(0);
    });
  }
});
