import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addCookieWithRoles } from '../helpers/auth';
import {
  expectFocusOnMarkedTrigger,
  expectRowMenuSettled,
  openMarkedRowMenu,
} from '../helpers/rowMenu';
import { toast } from '../helpers/toast';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_LIVE,
  BROKER_ACCOUNT_OFFLINE,
  BROKER_ACCOUNT_OFFLINE_LIVE,
} from '../fixtures/accounts';
import {
  ORDER_FILLED,
  ORDER_LIVE_GONE_ACCOUNT,
  ORDER_LIVE_WORKING,
  ORDER_MODE_UNKNOWN,
  ORDER_OFFLINE_LIVE,
  ORDER_OFFLINE_PAPER,
  ORDER_WORKING,
} from '../fixtures/orders';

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
    await expect(sheet.getByRole('alert')).toContainText('Couldn’t save. account is halted');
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
    // A listed row shows that the page's scripts run: a choice made before that would be lost.
    await expect(page.getByTestId(`order-row-${ORDER_WORKING.orderId}`)).toBeVisible();
    await page.getByLabel('Filter by side').selectOption({ label: 'Sell' });
    await expect.poll(() => seen.some((body) => body.side === 'ORDER_SIDE_SELL')).toBe(true);
    await page.getByLabel('Filter by symbol').fill('tsla');
    await page.getByLabel('Filter by symbol').press('Enter');
    await expect.poll(() => seen.some((body) => body.symbol === 'TSLA')).toBe(true);
    await page.getByRole('button', { name: 'Clear filters' }).click();
    await expect(page.getByLabel('Filter by symbol')).toHaveValue('');
  });
});

// A set of orders of its own, in every state the list tells apart: working (NEW, PARTIALLY_FILLED), terminal
// (FILLED) and PENDING_APPROVAL. Every trading call is stubbed, so nothing reaches a broker.
const STATE_ORDERS = [
  { orderId: 'ord-new', symbol: 'AAPL', orderType: 2, status: 1, qty: 10, limitPrice: 150 },
  {
    orderId: 'ord-partial',
    symbol: 'MSFT',
    orderType: 2,
    status: 2,
    qty: 20,
    filledQty: 5,
    limitPrice: 300,
    filledAvgPrice: 299,
  },
  {
    orderId: 'ord-filled',
    symbol: 'TSLA',
    side: 2,
    orderType: 1,
    status: 3,
    qty: 3,
    filledQty: 3,
    filledAvgPrice: 250,
  },
  { orderId: 'ord-pending', symbol: 'NVDA', orderType: 1, status: 7, qty: 1000 },
].map((order) => ({
  side: 1,
  filledQty: 0,
  limitPrice: 0,
  stopPrice: 0,
  filledAvgPrice: 0,
  timeInForce: 1,
  accountId: 'alpaca-default',
  brokerType: 1,
  tradingMode: 1, // PAPER
  ...order,
}));

test.describe('Trader — Orders, by state', () => {
  let lists = 0;
  let scoped = 0;
  let cancels = 0;

  test.beforeEach(async ({ page }) => {
    lists = 0;
    scoped = 0;
    cancels = 0;
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await page.route('**/trader/api/xstockstrat.trading.v1.TradingService/ListOrders', (route) => {
      lists += 1;
      if (route.request().postDataJSON().accountId) scoped += 1;
      return route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          orders: STATE_ORDERS,
          page: { totalCount: STATE_ORDERS.length, nextPageToken: '' },
        }),
      });
    });
    await page.route(CANCEL, (route) => {
      cancels += 1;
      return route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ success: true, order: { ...STATE_ORDERS[0], status: 4 } }),
      });
    });
    await page.goto('/trader/orders');
    // The list is read again once the selected account is known: a menu opened before that would be closed.
    await expect.poll(() => scoped).toBeGreaterThan(0);
    await expect(page.getByTestId('order-row-ord-new')).toBeVisible();
  });

  const dialogButton = (page: Page, name: string) =>
    page.getByRole('alertdialog').getByRole('button', { name, exact: true });

  test('Edit and Cancel are enabled for NEW and PARTIALLY_FILLED and disabled for FILLED; PENDING_APPROVAL is shown', async ({
    page,
  }) => {
    const edit = page.getByRole('menuitem', { name: 'Edit', exact: true });
    const cancel = page.getByRole('menuitem', { name: 'Cancel', exact: true });
    await page.getByTestId('actions-ord-new').click();
    await expect(edit).toBeEnabled();
    await expect(cancel).toBeEnabled();
    await page.keyboard.press('Escape');

    await page.getByTestId('actions-ord-partial').click();
    await expect(edit).toBeEnabled();
    await page.keyboard.press('Escape');

    await page.getByTestId('actions-ord-filled').click();
    await expect(edit).toBeDisabled();
    await expect(cancel).toBeDisabled();
    await page.keyboard.press('Escape');

    await expect(page.getByTestId('order-row-ord-pending')).toContainText('PENDING_APPROVAL');
  });

  test('the ticket offers all 5 order types, each with its price fields', async ({ page }) => {
    await page.getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    const type = sheet.getByLabel('Order type');
    await expect(type.getByRole('option')).toHaveText([
      'Market',
      'Limit',
      'Stop',
      'Stop Limit',
      'Trailing Stop',
    ]);
    await type.selectOption({ label: 'Stop Limit' });
    await expect(sheet.getByLabel('Limit price')).toBeVisible();
    await expect(sheet.getByLabel('Stop price')).toBeVisible();
    await type.selectOption({ label: 'Trailing Stop' });
    await expect(sheet.getByLabel('Trail amount')).toBeVisible();
    await expect(sheet.getByLabel('Limit price')).toHaveCount(0);
  });

  test('@AC-10 a cancel that fails, with no handler of its own, is told by the shell', async ({
    page,
  }) => {
    const pageErrors: Error[] = [];
    page.on('pageerror', (err) => pageErrors.push(err));
    await page.unroute(CANCEL);
    await page.route(CANCEL, (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'unavailable', message: 'cancel unavailable' }),
      }),
    );
    await page.getByTestId('actions-ord-new').click();
    await page.getByRole('menuitem', { name: 'Cancel', exact: true }).click();
    await dialogButton(page, 'Confirm').click();

    await expect(toast(page, 'cancel unavailable')).toBeVisible();
    await expect(page.locator('[role="menu"]')).toHaveCount(0);
    expect(pageErrors).toEqual([]);
  });

  test.describe('Row menu confirm flow (feature 350)', () => {
    async function expectOtherRowMenuOpensOnOneClick(page: Page) {
      await page.getByTestId('actions-ord-partial').click();
      await expect(page.getByRole('menuitem', { name: 'Edit', exact: true })).toBeVisible();
    }

    test('@AC-2 @AC-3 dismissing Cancel leaves the page usable: another row’s menu opens on one click', async ({
      page,
    }) => {
      await openMarkedRowMenu(page.getByTestId('actions-ord-new'));
      await page.getByRole('menuitem', { name: 'Cancel', exact: true }).click();
      await dialogButton(page, 'Dismiss').click();

      await expectRowMenuSettled(page);
      await expectFocusOnMarkedTrigger(page);
      await expectOtherRowMenuOpensOnOneClick(page);
    });

    test('@AC-2 @AC-3 @AC-8 confirming Cancel reads the list again and needs no further input', async ({
      page,
    }) => {
      await openMarkedRowMenu(page.getByTestId('actions-ord-new'));
      await page.getByRole('menuitem', { name: 'Cancel', exact: true }).click();
      const before = lists;
      await dialogButton(page, 'Confirm').click();
      await expect.poll(() => cancels).toBe(1);
      await expect.poll(() => lists).toBeGreaterThan(before);

      await expectRowMenuSettled(page);
      await expectFocusOnMarkedTrigger(page);
      await expectOtherRowMenuOpensOnOneClick(page);
    });

    test('@AC-5 the confirmation works from the keyboard alone', async ({ page }) => {
      const trigger = page.getByTestId('actions-ord-new');
      await trigger.focus();
      await page.keyboard.press('Enter');
      await expect(page.getByRole('menuitem', { name: 'Edit', exact: true })).toBeFocused();
      await page.keyboard.press('ArrowDown');
      await expect(page.getByRole('menuitem', { name: 'Cancel', exact: true })).toBeFocused();
      await page.keyboard.press('Enter');

      await expect(page.getByRole('alertdialog', { name: 'Cancel order' })).toBeVisible();
      await expect(dialogButton(page, 'Dismiss')).toBeFocused();
      await page.keyboard.press('Escape');
      await expect(page.locator('[role="alertdialog"]')).toHaveCount(0);
      await expect(trigger).toBeFocused();
    });

    test('@AC-7 Edit opens at once and closes the row menu', async ({ page }) => {
      await page.getByTestId('actions-ord-new').click();
      await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
      await expect(page.locator('[role="menu"]')).toHaveCount(0);
      await expect(page.getByRole('dialog', { name: 'Edit order AAPL' })).toBeVisible();
    });
  });
});

test.describe('Edit order, by mode (feature 390)', () => {
  const TRADING = '**/trader/api/xstockstrat.trading.v1.TradingService/';
  const ORDERS = [
    ORDER_WORKING,
    ORDER_LIVE_WORKING,
    ORDER_LIVE_GONE_ACCOUNT,
    ORDER_OFFLINE_LIVE,
    ORDER_OFFLINE_PAPER,
    ORDER_MODE_UNKNOWN,
  ];
  let replaced: Record<string, unknown>[];

  const setUp = async (page: Page, liveTradingEnabled: boolean) => {
    const json = (body: unknown) => ({
      contentType: 'application/json',
      body: JSON.stringify(body),
    });
    await addCookieWithRoles(page, ['trader']);
    await page.route(`${TRADING}ListBrokerAccounts`, (route) =>
      route.fulfill(
        json({
          accounts: [
            BROKER_ACCOUNT_ALPACA,
            BROKER_ACCOUNT_LIVE,
            BROKER_ACCOUNT_OFFLINE,
            BROKER_ACCOUNT_OFFLINE_LIVE,
          ],
        }),
      ),
    );
    await page.route(`${TRADING}GetTradingEnvironment`, (route) =>
      route.fulfill(json({ liveTradingEnabled })),
    );
    await page.route(`${TRADING}ListOrders`, (route) => route.fulfill(json({ orders: ORDERS })));
    await page.route(`${TRADING}GetOrder`, (route) => {
      const { orderId } = route.request().postDataJSON();
      return route.fulfill(json(ORDERS.find((order) => order.orderId === orderId)));
    });
    await page.route(REPLACE, (route) => {
      replaced.push(route.request().postDataJSON());
      return route.fulfill(json({ ...ORDER_LIVE_WORKING, qty: 100 }));
    });
  };

  const save = (page: Page) => page.getByRole('button', { name: 'Save changes' });
  const question = (page: Page) => page.getByRole('alertdialog', { name: 'Change live order?' });

  async function openEdit(page: Page, orderId: string) {
    await page.goto(`/trader/orders/${orderId}/edit`);
    await expect(save(page)).toBeVisible();
  }

  test.beforeEach(() => {
    replaced = [];
  });

  test('@AC-123 the form names the account and the order’s own mode', async ({ page }) => {
    await setUp(page, true);
    for (const [order, account, mode] of [
      [ORDER_WORKING, 'Alpaca Paper', 'Paper'],
      [ORDER_LIVE_WORKING, 'Alpaca live', 'Live'],
      [ORDER_LIVE_GONE_ACCOUNT, 'acct-gone', 'Live'],
      [ORDER_MODE_UNKNOWN, 'Alpaca live', 'Mode unknown'],
    ] as const) {
      await openEdit(page, order.orderId);
      await expect(page.getByTestId('edit-account').locator('> *')).toHaveText([account, mode]);
    }
  });

  test('@AC-124 a live edit asks, from the old value to the new, and is sent once', async ({
    page,
  }) => {
    await setUp(page, true);
    await openEdit(page, ORDER_LIVE_WORKING.orderId);
    await page.getByLabel('Quantity').fill('100');
    await save(page).click();
    await expect(question(page)).toContainText('Alpaca live');
    await expect(question(page).getByText('Live', { exact: true })).toBeVisible();
    await expect(question(page)).toContainText('AAPL');
    await expect(question(page)).toContainText('10 → 100');
    expect(replaced).toHaveLength(0);

    await question(page).getByRole('button', { name: 'Cancel' }).click();
    await expect(question(page)).toBeHidden();
    await expect(page.getByLabel('Quantity')).toHaveValue('100');
    expect(replaced).toHaveLength(0);

    await save(page).click();
    await question(page).getByRole('button', { name: 'Confirm' }).dblclick();
    await expect(toast(page, 'Order updated')).toBeVisible();
    expect(replaced).toEqual([
      expect.objectContaining({ orderId: ORDER_LIVE_WORKING.orderId, qty: 100 }),
    ]);
  });

  test('an order that states no mode asks too: it may be live', async ({ page }) => {
    await setUp(page, true);
    await openEdit(page, ORDER_MODE_UNKNOWN.orderId);
    await page.getByLabel('Quantity').fill('12');
    await save(page).click();
    await expect(question(page).getByText('Mode unknown')).toBeVisible();
    expect(replaced).toHaveLength(0);
  });

  for (const order of [ORDER_WORKING, ORDER_OFFLINE_PAPER, ORDER_OFFLINE_LIVE]) {
    test(`@AC-125 an edit of ${order.orderId} is sent at once`, async ({ page }) => {
      await setUp(page, true);
      await openEdit(page, order.orderId);
      await page.getByLabel('Quantity').fill('12');
      await save(page).click();
      await expect(toast(page, 'Order updated')).toBeVisible();
      expect(replaced).toEqual([expect.objectContaining({ orderId: order.orderId, qty: 12 })]);
    });
  }

  test('@AC-126 a value typed for one order never reaches another', async ({ page }) => {
    await setUp(page, true);
    await page.goto('/trader/orders');
    const edit = async (orderId: string) => {
      await page.getByTestId(`actions-${orderId}`).click();
      await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
      const sheet = page.getByRole('dialog', { name: /^Edit order/ });
      await expect(sheet.getByLabel('Quantity')).toBeVisible();
      return sheet;
    };
    const first = await edit(ORDER_WORKING.orderId);
    await first.getByLabel('Quantity').fill('100');
    await first.getByRole('button', { name: 'Cancel' }).click();
    await expect(first).toBeHidden();
    const second = await edit(ORDER_LIVE_WORKING.orderId);
    await expect(second.getByTestId('edit-account')).toContainText('Alpaca live');
    await expect(second.getByLabel('Quantity')).toHaveValue('');
  });

  test('@AC-127 with live trading off a live order cannot be edited, and the form says why', async ({
    page,
  }) => {
    await setUp(page, false);
    await openEdit(page, ORDER_LIVE_WORKING.orderId);
    await expect(save(page)).toBeDisabled();
    await expect(page.getByText('Live trading is not enabled on this deployment')).toBeVisible();
    await openEdit(page, ORDER_WORKING.orderId);
    await expect(save(page)).toBeEnabled();
  });

  test('going offline while the question is open says the edit was not saved', async ({
    page,
    context,
  }) => {
    await setUp(page, true);
    await page.unroute(REPLACE);
    await openEdit(page, ORDER_LIVE_WORKING.orderId);
    await page.getByLabel('Quantity').fill('100');
    await save(page).click();
    await expect(question(page)).toBeVisible();
    await context.setOffline(true);
    await question(page).getByRole('button', { name: 'Confirm' }).click();
    await expect(page.getByRole('main').getByRole('alert')).toContainText('No connection');
    await expect(page.getByLabel('Quantity')).toHaveValue('100');
    await context.setOffline(false);
  });
});
