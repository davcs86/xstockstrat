import { test, expect, type Page } from '@playwright/test';
import { addAuthCookie, addTraderCookie } from '../helpers/auth';
import { captureRpc, stubAccounts, stubLiveSwitch, tradingRpc } from '../helpers/tradingMock';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_ALPACA_LIVE,
  BROKER_ACCOUNT_INACTIVE,
  BROKER_ACCOUNT_OFFLINE_LIVE,
  ORDER_WORKING,
  ORDER_WORKING_LIVE,
  ORDER_WORKING_LIVE_OFFLINE,
  ORDER_WORKING_LIVE_UNLISTED,
  UNLISTED_ACCOUNT_ID,
} from '../fixtures';

/**
 * Feature 390 — a request that can spend real money (a live broker order, or a change to one) is
 * sent once, after one confirmation. Paper orders and offline records keep their one click.
 * Every dialog assertion is scoped to the alertdialog: the same words are on the ticket.
 */
const WAIT = { timeout: 30000 };
const PLACED = { orderId: 'mock-order-live-new', status: 1, qty: 3 };

const placeDialog = (page: Page) => page.getByRole('alertdialog', { name: 'Place live order?' });
const changeDialog = (page: Page) => page.getByRole('alertdialog', { name: 'Change live order?' });
const buy = (page: Page, symbol: string) =>
  page.getByRole('button', { name: `BUY ${symbol}`, exact: true });

async function liveSession(page: Page, accounts: unknown[] | (() => unknown[])) {
  await addTraderCookie(page);
  await stubLiveSwitch(page, 'on');
  await stubAccounts(page, accounts);
}

async function fillTicket(page: Page, qty: string) {
  await page.getByPlaceholder('Symbol (e.g. AAPL)').fill('AAPL');
  await page.getByPlaceholder('Quantity').fill(qty);
  await expect(buy(page, 'AAPL')).toBeEnabled(WAIT);
}

// A signal row gives the symbol-page ticket a confidence, so a blank quantity is auto-sized.
async function stubSignal(page: Page, symbol: string, signalConfidence: number) {
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        opportunities: [
          {
            symbol,
            action: 1,
            conviction: 0.7,
            passingConditions: 2,
            totalConditions: 3,
            thesis: 'signal',
            strategyId: 'quality-dip-buy',
            source: 'watchlist',
            validUntil: '2030-01-01T14:30:00.000Z',
            opportunityKey: `u1|${symbol}|quality-dip-buy`,
            provenance: ['watchlist'],
            signalConfidence,
          },
        ],
      }),
    }),
  );
}

const TICKETS = [
  { name: '/trader', path: '/trader', typed: '3', shown: 'Buy 3 AAPL' },
  { name: '/trader/orders', path: '/trader/orders', typed: '3', shown: 'Buy 3 AAPL' },
  {
    name: 'a signal ticket with confidence 0.80',
    path: '/trader/positions/AAPL',
    typed: '',
    shown: 'Buy auto-sized quantity AAPL',
  },
];

test.describe('live broker order (feature 390)', () => {
  for (const ticket of TICKETS) {
    test(`@AC-89 @AC-29 sent once, after Confirm — ${ticket.name}`, async ({ page }) => {
      await liveSession(page, [BROKER_ACCOUNT_ALPACA_LIVE, BROKER_ACCOUNT_ALPACA]);
      const placed = await captureRpc(page, tradingRpc('PlaceOrder'), PLACED);
      if (!ticket.typed) await stubSignal(page, 'AAPL', 0.8);
      await page.goto(ticket.path);

      if (ticket.typed) {
        await fillTicket(page, ticket.typed);
      } else {
        await expect(page.getByTestId('signal-confidence-hint')).toBeVisible(WAIT);
      }
      const form = page.locator('form', { has: buy(page, 'AAPL') });
      const card = page.locator('[data-slot="card"]', { has: form }).last();
      await expect(card.getByTestId('trading-mode-badge')).toHaveText('Live');
      await buy(page, 'AAPL').click();

      const dialog = placeDialog(page);
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId('trading-mode-badge')).toHaveText('Live');
      await expect(dialog.getByText(BROKER_ACCOUNT_ALPACA_LIVE.displayName)).toBeVisible();
      await expect(dialog.getByTestId('live-order-summary')).toContainText(ticket.shown);
      await expect(dialog.getByTestId('live-order-summary')).toContainText('Market');
      expect(placed).toHaveLength(0);

      await dialog.getByRole('button', { name: 'Confirm' }).dblclick();
      await expect(dialog).toHaveCount(0);
      await expect(page.getByText(/Order placed: mock-order-live-new/)).toBeVisible();
      expect(placed).toHaveLength(1);
      expect(placed[0].tradingMode).toBe('TRADING_MODE_LIVE');
      expect(placed[0].accountId).toBe(BROKER_ACCOUNT_ALPACA_LIVE.id);
    });
  }

  test('@AC-90 Cancel sends nothing and keeps the ticket', async ({ page }) => {
    await liveSession(page, [BROKER_ACCOUNT_ALPACA_LIVE]);
    const placed = await captureRpc(page, tradingRpc('PlaceOrder'), PLACED);
    await page.goto('/trader');
    await fillTicket(page, '3');
    await buy(page, 'AAPL').click();

    const dialog = placeDialog(page);
    await expect(dialog).toBeVisible();
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByPlaceholder('Quantity')).toHaveValue('3');
    expect(placed).toHaveLength(0);
  });

  test('@AC-137 a failed live order retried keeps its client order id', async ({ page }) => {
    await liveSession(page, [BROKER_ACCOUNT_ALPACA_LIVE]);
    const placed = await captureRpc(page, tradingRpc('PlaceOrder'), (_request, seen) =>
      seen === 1
        ? { status: 503, body: { code: 'unavailable', message: 'broker unavailable' } }
        : { body: PLACED },
    );
    await page.goto('/trader');
    await fillTicket(page, '3');

    await buy(page, 'AAPL').click();
    await placeDialog(page).getByRole('button', { name: 'Confirm' }).click();
    await expect(page.getByText('broker unavailable')).toBeVisible();
    await expect(page.getByPlaceholder('Quantity')).toHaveValue('3');

    await buy(page, 'AAPL').click();
    await placeDialog(page).getByRole('button', { name: 'Confirm' }).click();
    await expect(page.getByText(/Order placed: mock-order-live-new/)).toBeVisible();

    expect(placed).toHaveLength(2);
    expect(placed[0].clientOrderId).toBeTruthy();
    expect(placed[1].clientOrderId).toBe(placed[0].clientOrderId);
  });
});

const NO_DIALOG = [
  {
    name: 'a paper Alpaca account',
    account: BROKER_ACCOUNT_ALPACA,
    mode: 'TRADING_MODE_PAPER',
    submit: 'BUY AAPL',
  },
  {
    name: 'a live offline account',
    account: BROKER_ACCOUNT_OFFLINE_LIVE,
    mode: 'TRADING_MODE_LIVE',
    submit: 'Record BUY AAPL',
  },
];

for (const { name, account, mode, submit } of NO_DIALOG) {
  test(`@AC-91 an order on ${name} is sent at once, with no dialog`, async ({ page }) => {
    await liveSession(page, [account]);
    const placed = await captureRpc(page, tradingRpc('PlaceOrder'), PLACED);
    await page.goto('/trader');
    await page.getByPlaceholder('Symbol (e.g. AAPL)').fill('AAPL');
    await page.getByPlaceholder('Quantity').fill('3');
    const button = page.getByRole('button', { name: submit, exact: true });
    await expect(button).toBeEnabled(WAIT);
    await button.click();

    await expect.poll(() => placed.length).toBe(1);
    await expect(page.locator('[role="alertdialog"]')).toHaveCount(0);
    expect(placed[0].tradingMode).toBe(mode);
    expect(placed).toHaveLength(1);
  });
}

test.describe('the ticket needs a known, active account (feature 390)', () => {
  // The selected account leaves the list, or stops being active, on a later poll.
  const LATER = [
    { tag: '@AC-92', name: 'no longer in the accounts list', later: [BROKER_ACCOUNT_ALPACA] },
    {
      tag: '@AC-139',
      name: 'listed but not active',
      later: [{ ...BROKER_ACCOUNT_INACTIVE }, BROKER_ACCOUNT_ALPACA],
    },
  ];

  for (const { tag, name, later } of LATER) {
    test(`${tag} submit is disabled when the selected account is ${name}`, async ({ page }) => {
      let changed = false;
      await liveSession(page, () =>
        changed ? later : [{ ...BROKER_ACCOUNT_INACTIVE, isActive: true }, BROKER_ACCOUNT_ALPACA],
      );
      const placed = await captureRpc(page, tradingRpc('PlaceOrder'), PLACED);
      await page.clock.install();
      await page.goto('/trader');
      await fillTicket(page, '3');

      changed = true;
      await page.clock.fastForward(35_000);

      await expect(buy(page, 'AAPL')).toBeDisabled();
      await buy(page, 'AAPL').click({ force: true });
      expect(placed).toHaveLength(0);
    });
  }
});

test.describe('edit sheet (feature 390)', () => {
  const ORDERS = [ORDER_WORKING, ORDER_WORKING_LIVE, ORDER_WORKING_LIVE_UNLISTED];

  async function openEdit(page: Page, order: { orderId: string; symbol: string }) {
    await page.getByTestId(`actions-${order.orderId}`).click(WAIT);
    await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
    const sheet = page.getByRole('dialog', { name: `Edit order ${order.symbol}` });
    await expect(sheet).toBeVisible();
    return sheet;
  }

  async function ordersPage(page: Page, orders: unknown[] = ORDERS) {
    await captureRpc(page, tradingRpc('ListOrders'), { orders });
    await page.goto('/trader/orders');
  }

  test('@AC-123 names the account and its mode for every order', async ({ page }) => {
    await liveSession(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_ALPACA_LIVE]);
    await ordersPage(page);
    const expected = [
      { order: ORDER_WORKING, account: BROKER_ACCOUNT_ALPACA.displayName, mode: 'Paper' },
      { order: ORDER_WORKING_LIVE, account: BROKER_ACCOUNT_ALPACA_LIVE.displayName, mode: 'Live' },
      { order: ORDER_WORKING_LIVE_UNLISTED, account: UNLISTED_ACCOUNT_ID, mode: 'Live' },
    ];
    for (const { order, account, mode } of expected) {
      const sheet = await openEdit(page, order);
      const line = sheet.getByTestId('edit-order-account');
      await expect(line).toContainText(account);
      await expect(line.getByTestId('trading-mode-badge')).toHaveText(mode);
      await page.keyboard.press('Escape');
      await expect(sheet).toHaveCount(0);
    }
  });

  test('@AC-124 a live edit is sent once, after Confirm, with current and new shown', async ({
    page,
  }) => {
    await liveSession(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_ALPACA_LIVE]);
    const replaced = await captureRpc(page, tradingRpc('ReplaceOrder'), {
      ...ORDER_WORKING_LIVE,
      qty: 100,
    });
    await ordersPage(page);
    const sheet = await openEdit(page, ORDER_WORKING_LIVE);
    await sheet.getByPlaceholder('New quantity').fill('100');
    await sheet.getByRole('button', { name: 'Save changes' }).click();

    const dialog = changeDialog(page);
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId('trading-mode-badge')).toHaveText('Live');
    await expect(dialog.getByText(BROKER_ACCOUNT_ALPACA_LIVE.displayName)).toBeVisible();
    await expect(dialog.getByText('AAPL', { exact: true })).toBeVisible();
    await expect(dialog.getByTestId('live-edit-changes')).toContainText('Quantity: 10 → 100');
    expect(replaced).toHaveLength(0);

    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(sheet.getByPlaceholder('New quantity')).toHaveValue('100');
    expect(replaced).toHaveLength(0);

    await sheet.getByRole('button', { name: 'Save changes' }).click();
    await changeDialog(page).getByRole('button', { name: 'Confirm' }).dblclick();
    await expect(sheet).toHaveCount(0);
    expect(replaced).toHaveLength(1);
    expect(replaced[0].qty).toBe(100);
    expect(replaced[0].orderId).toBe(ORDER_WORKING_LIVE.orderId);
  });

  const ONE_CLICK = [
    { name: 'a paper Alpaca account', order: ORDER_WORKING },
    { name: 'a live offline account', order: ORDER_WORKING_LIVE_OFFLINE },
  ];
  for (const { name, order } of ONE_CLICK) {
    test(`@AC-125 an edit on ${name} needs no dialog`, async ({ page }) => {
      await liveSession(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE_LIVE]);
      const replaced = await captureRpc(page, tradingRpc('ReplaceOrder'), { ...order, qty: 12 });
      await ordersPage(page, [order]);
      const sheet = await openEdit(page, order);
      await sheet.getByPlaceholder('New quantity').fill('12');
      await sheet.getByRole('button', { name: 'Save changes' }).click();

      await expect.poll(() => replaced.length).toBe(1);
      await expect(page.locator('[role="alertdialog"]')).toHaveCount(0);
      await expect(sheet).toHaveCount(0);
      expect(replaced).toHaveLength(1);
      expect(replaced[0].qty).toBe(12);
    });
  }

  test('@AC-126 a value typed for one order never reaches another', async ({ page }) => {
    await liveSession(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_ALPACA_LIVE]);
    await ordersPage(page);
    const paperSheet = await openEdit(page, ORDER_WORKING);
    await paperSheet.getByPlaceholder('New quantity').fill('100');
    await paperSheet.getByRole('button', { name: 'Cancel' }).click();
    await expect(paperSheet).toHaveCount(0);

    const liveSheet = await openEdit(page, ORDER_WORKING_LIVE);
    await expect(liveSheet.getByTestId('edit-order-account')).toContainText(
      BROKER_ACCOUNT_ALPACA_LIVE.displayName,
    );
    await expect(liveSheet.getByPlaceholder('New quantity')).toHaveValue('');
  });

  test('@AC-127 a live order cannot be edited while live trading is off', async ({ page }) => {
    await addAuthCookie(page);
    await stubLiveSwitch(page, 'off');
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_ALPACA_LIVE]);
    const replaced = await captureRpc(page, tradingRpc('ReplaceOrder'), ORDER_WORKING_LIVE);
    await ordersPage(page);
    const sheet = await openEdit(page, ORDER_WORKING_LIVE);

    await expect(sheet.getByRole('button', { name: 'Save changes' })).toBeDisabled();
    await expect(sheet.getByTestId('edit-blocked-reason')).toHaveText(
      'Live trading is not enabled on this deployment',
    );
    expect(replaced).toHaveLength(0);
  });
});
