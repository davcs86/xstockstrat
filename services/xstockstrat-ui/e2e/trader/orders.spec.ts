import { expect, test } from '@playwright/test';
import { addAuthCookie } from '../helpers/auth';
import {
  expectFocusOnMarkedTrigger,
  expectRowMenuSettled,
  openMarkedRowMenu,
} from '../helpers/rowMenu';
import { toast } from '../helpers/toast';
import { ORDER_FILLED, ORDER_WORKING } from '../fixtures/orders';

const PLACE = '**/trader/api/xstockstrat.trading.v1.TradingService/PlaceOrder';
const REPLACE = '**/trader/api/xstockstrat.trading.v1.TradingService/ReplaceOrder';
const CANCEL = '**/trader/api/xstockstrat.trading.v1.TradingService/CancelOrder';

test.describe('Trader — Orders', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await page.goto('/trader/orders');
    await expect(page.getByRole('heading', { level: 1, name: 'Orders' })).toBeVisible();
  });

  test('lists the orders, each symbol a link to its order', async ({ page }) => {
    const row = page.getByTestId(`order-row-${ORDER_WORKING.orderId}`);
    await expect(row.getByRole('link', { name: 'TSLA' })).toHaveAttribute(
      'href',
      `/trader/orders/${ORDER_WORKING.orderId}`,
    );
    await expect(row.getByText('SELL')).toBeVisible();
    await expect(row.getByText('NEW')).toBeVisible();
    await expect(page.getByTestId(`order-origin-${ORDER_FILLED.orderId}`)).toHaveText(
      ORDER_FILLED.strategyId,
    );
    await expect(page.getByRole('link', { name: 'Orders', exact: true }).first()).toHaveAttribute(
      'aria-current',
      'page',
    );
  });

  test('a terminal order cannot be edited or canceled', async ({ page }) => {
    await page.getByRole('button', { name: `Actions for order ${ORDER_FILLED.orderId}` }).click();
    await expect(page.getByRole('menuitem', { name: 'Edit' })).toBeDisabled();
    await expect(page.getByRole('menuitem', { name: 'Cancel' })).toBeDisabled();
  });

  test('@AC-18 Place order opens the ticket in a sheet over the list, at its own address', async ({
    page,
  }) => {
    await page.getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    await expect(sheet).toBeVisible();
    await expect(page).toHaveURL('/trader/orders/new');
    await expect(page.getByTestId(`order-row-${ORDER_WORKING.orderId}`)).toBeAttached();
    // The sheet covers the header, so the ticket names its account and mode.
    await expect(sheet.getByTestId('ticket-account')).toContainText('Paper');

    await sheet.getByRole('button', { name: 'Cancel' }).click();
    await expect(sheet).toBeHidden();
    await expect(page).toHaveURL('/trader/orders');
  });

  test('placing an order sends it once, closes the sheet and says what was placed', async ({
    page,
  }) => {
    const sent: Record<string, unknown>[] = [];
    page.on('request', (request) => {
      if (request.url().endsWith('/PlaceOrder')) sent.push(request.postDataJSON());
    });
    await page.getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    await sheet.getByLabel('Symbol').fill('nvda');
    await sheet.getByLabel('Quantity').fill('5');
    await sheet.getByRole('button', { name: 'BUY NVDA' }).click();

    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Order placed:')).toContainText('qty 5, stop 148.25');
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({ symbol: 'NVDA', qty: 5, side: 'ORDER_SIDE_BUY' });
    expect(String(sent[0].clientOrderId)).toMatch(/^[0-9a-f-]{36}$/);
  });

  test('an empty ticket is not sent and names what is missing', async ({ page }) => {
    let posted = false;
    await page.route(PLACE, (route) => {
      posted = true;
      return route.abort();
    });
    await page.getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    await sheet.getByRole('button', { name: /^BUY/ }).click();
    await expect(sheet.getByText('Enter a symbol')).toBeVisible();
    await expect(sheet.getByText('Enter a quantity greater than 0')).toBeVisible();
    expect(posted).toBe(false);
  });

  test('a lost connection while placing is "No answer", never a plain retry, and keeps the nonce', async ({
    page,
  }) => {
    const nonces: string[] = [];
    await page.route(PLACE, (route) => {
      nonces.push(route.request().postDataJSON().clientOrderId);
      return route.abort('connectionreset');
    });
    await page.getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    await sheet.getByLabel('Symbol').fill('NVDA');
    await sheet.getByLabel('Quantity').fill('5');
    await sheet.getByRole('button', { name: 'BUY NVDA' }).click();

    await expect(sheet.getByRole('alert')).toContainText('Check before you try again');
    await expect(sheet.getByLabel('Quantity')).toHaveValue('5');

    // Closed and opened again, a second try is still the same order to the service.
    await sheet.getByRole('button', { name: 'Cancel' }).click();
    await page.getByRole('link', { name: 'Place order' }).click();
    await sheet.getByLabel('Symbol').fill('NVDA');
    await sheet.getByLabel('Quantity').fill('5');
    await sheet.getByRole('button', { name: 'BUY NVDA' }).click();
    await expect(sheet.getByRole('alert')).toBeVisible();
    expect(nonces).toHaveLength(2);
    expect(nonces[1]).toBe(nonces[0]);
  });

  test('a refusal of the service is shown in the ticket in its own words', async ({ page }) => {
    await page.route(PLACE, (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'failed_precondition', message: 'account is halted' }),
      }),
    );
    await page.getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    await sheet.getByLabel('Symbol').fill('NVDA');
    await sheet.getByLabel('Quantity').fill('5');
    await sheet.getByRole('button', { name: 'BUY NVDA' }).click();
    await expect(sheet.getByRole('alert')).toContainText("Couldn't save. account is halted");
  });

  test('Edit opens the order form in a sheet from the row menu and returns focus to it', async ({
    page,
  }) => {
    let replaced: Record<string, unknown> | undefined;
    page.on('request', (request) => {
      if (request.url().endsWith('/ReplaceOrder')) replaced = request.postDataJSON();
    });
    const trigger = page.getByRole('button', {
      name: `Actions for order ${ORDER_WORKING.orderId}`,
    });
    await openMarkedRowMenu(trigger);
    await page.getByRole('menuitem', { name: 'Edit' }).click();

    const sheet = page.getByRole('dialog', { name: 'Edit order TSLA' });
    await expect(sheet).toBeVisible();
    await expect(page).toHaveURL(`/trader/orders/${ORDER_WORKING.orderId}/edit`);
    await expect(sheet.getByText('Current: 5')).toBeVisible();
    await expect(sheet.getByLabel('Time in force')).toHaveValue('2');

    await sheet.getByLabel('Quantity').fill('7');
    await sheet.getByRole('button', { name: 'Save changes' }).click();
    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Order updated')).toBeVisible();
    expect(replaced).toMatchObject({ orderId: ORDER_WORKING.orderId, qty: 7 });
    await expectFocusOnMarkedTrigger(page);
  });

  test('Cancel asks first, with the menu closed, and cancels on Confirm', async ({ page }) => {
    let canceled = 0;
    await page.route(CANCEL, (route) => {
      canceled++;
      return route.fulfill({ contentType: 'application/json', body: '{"success":true}' });
    });
    const trigger = page.getByRole('button', {
      name: `Actions for order ${ORDER_WORKING.orderId}`,
    });
    await openMarkedRowMenu(trigger);
    await page.getByRole('menuitem', { name: 'Cancel' }).click();

    const dialog = page.getByRole('alertdialog', { name: 'Cancel order' });
    await expect(dialog).toContainText('Cancel this TSLA order?');
    await expect(page.locator('[role="menu"]')).toHaveCount(0);
    await dialog.getByRole('button', { name: 'Dismiss' }).click();
    await expectRowMenuSettled(page);
    expect(canceled).toBe(0);

    await openMarkedRowMenu(trigger);
    await page.getByRole('menuitem', { name: 'Cancel' }).click();
    await dialog.getByRole('button', { name: 'Confirm' }).click();
    await expectRowMenuSettled(page);
    await expect.poll(() => canceled).toBe(1);
    await expectFocusOnMarkedTrigger(page);
  });

  test('the ticket has its own page, and no typed value is ever put in the address', async ({
    page,
  }) => {
    const urls: string[] = [];
    page.on('request', (request) => urls.push(request.url()));
    await page.goto('/trader/orders/new?symbol=capr');
    await expect(page.getByRole('heading', { level: 1, name: 'Place order' })).toBeVisible();
    await expect(page.getByLabel('Symbol')).toHaveValue('CAPR');
    await page.getByLabel('Quantity').fill('31337');
    await page.getByLabel('Quantity').press('Enter');
    await expect(toast(page, 'Order placed:')).toBeVisible();
    await expect(page).toHaveURL('/trader/orders');
    expect(urls.filter((url) => url.includes('31337'))).toEqual([]);
  });

  test('the symbol page ticket locks the symbol', async ({ page }) => {
    await page.goto('/trader/orders/new?symbol=CAPR&from=symbol');
    await expect(page.getByLabel('Symbol')).toHaveValue('CAPR');
    await expect(page.getByLabel('Symbol')).not.toBeEditable();
  });

  test('filters are sent to the service', async ({ page }) => {
    const seen: Record<string, unknown>[] = [];
    page.on('request', (request) => {
      if (request.url().endsWith('/ListOrders')) seen.push(request.postDataJSON());
    });
    await page.getByLabel('Filter by side').selectOption({ label: 'Sell' });
    await expect.poll(() => seen.some((body) => body.side === 'ORDER_SIDE_SELL')).toBe(true);
    await page.getByLabel('Filter by symbol').fill('tsla');
    await page.getByLabel('Filter by symbol').press('Enter');
    await expect.poll(() => seen.some((body) => body.symbol === 'TSLA')).toBe(true);
    await page.getByRole('button', { name: 'Clear filters' }).click();
    await expect(page.getByLabel('Filter by symbol')).toHaveValue('');
  });
});
