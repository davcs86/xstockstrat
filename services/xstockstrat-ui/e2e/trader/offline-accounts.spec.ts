import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { toast } from '../helpers/toast';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_OFFLINE,
  PORTFOLIO_ALPACA,
  PORTFOLIO_OFFLINE,
} from '../fixtures';

/**
 * Offline-account portfolios (features 157 and 159). Offline-specific answers are stubbed on the BFF Connect
 * paths, so the shared mock's defaults stay as they are for other specs.
 */

const CONFIRM_ORDER = '**/xstockstrat.trading.v1.TradingService/ConfirmOrder';
const LIST_ACCOUNTS = '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts';
const GET_ORDER = '**/xstockstrat.trading.v1.TradingService/GetOrder';
const LIST_PORTFOLIOS = '**/xstockstrat.portfolio.v1.PortfolioService/ListPortfolios';

// The offline order under confirmation: a NEW buy with no fill yet.
const OFFLINE_ORDER_NEW = {
  orderId: 'offline-order-001',
  symbol: 'AAPL',
  side: 1, // BUY
  orderType: 1, // MARKET
  status: 1, // NEW
  qty: 10,
  filledQty: 0,
  filledAvgPrice: 0,
  timeInForce: 1,
  accountId: BROKER_ACCOUNT_OFFLINE.id,
  brokerOrderId: '',
  brokerType: 3, // BROKER_TYPE_OFFLINE
  tradingMode: 1, // PAPER
};

const routeJson = (page: Page, url: string, body: unknown) =>
  page.route(url, (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) }),
  );

async function selectOffline(page: Page) {
  const selector = page.getByRole('combobox', { name: 'Account' });
  await expect(selector.getByRole('option', { name: /Alpaca Paper/ })).toBeAttached();
  await expect(selector.getByRole('option', { name: /Offline Book/ })).toBeAttached();
  await selector.selectOption(BROKER_ACCOUNT_OFFLINE.id);
}

test.describe('Offline account portfolios (feature 157)', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  test('@AC-3 @AC-13 the selector lists both accounts; the offline card shows its realized P&L with no open position', async ({
    page,
  }) => {
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE],
    });
    await routeJson(page, LIST_PORTFOLIOS, { portfolios: [PORTFOLIO_OFFLINE] });
    await page.goto('/trader');
    await selectOffline(page);

    const card = page.locator('[data-slot="card"]', { hasText: 'Offline Book' });
    await expect(card.getByText('Realized (since snapshot)')).toBeVisible();
    await expect(card.getByText('$97.50')).toBeVisible();
  });

  test('an offline account’s row has no "Edit keys": it has no credentials', async ({ page }) => {
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE],
    });
    await page.goto('/trader/accounts');

    await page.getByRole('button', { name: 'Actions for Offline Book' }).click();
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Edit keys' })).toHaveCount(0);
    await page.keyboard.press('Escape');
    await page.getByRole('button', { name: 'Actions for Alpaca Paper' }).click();
    await expect(page.getByRole('menuitem', { name: 'Edit keys' })).toBeVisible();
  });

  test('the keys form of an offline account, opened by its address, offers no field', async ({
    page,
  }) => {
    await routeJson(page, LIST_ACCOUNTS, { accounts: [BROKER_ACCOUNT_OFFLINE] });
    await page.goto(`/trader/accounts/${BROKER_ACCOUNT_OFFLINE.id}/credentials`);
    await expect(page.getByText('This account has no keys to update.')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Save keys' })).toHaveCount(0);
    await expect(page.locator('input[type="password"]')).toHaveCount(0);
  });

  async function openConfirmFill(page: Page) {
    await page.goto(`/trader/orders/${OFFLINE_ORDER_NEW.orderId}`);
    // An offline order offers Confirm fill, not the broker's Edit and Cancel.
    await expect(page.getByRole('link', { name: 'Edit order' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Cancel order' })).toHaveCount(0);
    await page.getByRole('link', { name: 'Confirm fill' }).click();
    const sheet = page.getByRole('dialog', { name: 'Confirm fill — AAPL' });
    await sheet.getByLabel('Filled quantity').fill('10');
    await sheet.getByLabel('Average fill price').fill('190.25');
    await sheet.getByRole('button', { name: 'Confirm fill' }).click();
    return sheet;
  }

  test('@AC-5 confirming an offline order shows it FILLED, by the status the server derived', async ({
    page,
  }) => {
    // GetOrder answers NEW before the confirm and FILLED after it: the status is never the request's echo.
    let confirmed = false;
    const filled = { ...OFFLINE_ORDER_NEW, status: 3, filledQty: 10, filledAvgPrice: 190.25 };
    await page.route(GET_ORDER, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify(confirmed ? filled : OFFLINE_ORDER_NEW),
      }),
    );
    await page.route(CONFIRM_ORDER, (route) => {
      confirmed = true;
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify(filled) });
    });

    const sheet = await openConfirmFill(page);
    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Fill confirmed')).toBeVisible();
    await expect(page.getByText('FILLED', { exact: true })).toBeVisible();
    await expect(page.getByText('$190.25').first()).toBeVisible();
  });

  // Feature 256 FR-5 and FR-6: a refused or unpublished confirm keeps the form open with the server's words.
  async function confirmError(page: Page, status: number, code: string, message: string) {
    await routeJson(page, GET_ORDER, OFFLINE_ORDER_NEW);
    await page.route(CONFIRM_ORDER, (route) =>
      route.fulfill({
        status,
        contentType: 'application/json',
        body: JSON.stringify({ code, message }),
      }),
    );
    return openConfirmFill(page);
  }

  test('@AC-4 a refused fill price keeps the form open with the server’s message', async ({
    page,
  }) => {
    const message = 'filled_avg_price must be a finite number >= 0 when filling';
    const sheet = await confirmError(page, 400, 'invalid_argument', message);
    await expect(sheet.getByRole('alert')).toContainText(message);
    await expect(sheet.getByLabel('Filled quantity')).toHaveValue('10');
  });

  test('@AC-5 an unpublished recompute keeps the form open and the order is not shown as FILLED', async ({
    page,
  }) => {
    const sheet = await confirmError(
      page,
      503,
      'unavailable',
      'positions not published; re-confirm to retry',
    );
    await expect(sheet.getByRole('alert')).toContainText("Couldn't save.");
    await expect(sheet.getByLabel('Filled quantity')).toHaveValue('10');
    await expect(page.getByText('FILLED', { exact: true })).toHaveCount(0);
  });
});

test.describe('Offline account UI gaps (feature 159)', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  test('@AC-1 on /trader the ticket of an offline account records an order, with no broker fields', async ({
    page,
  }) => {
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE],
    });
    await routeJson(page, LIST_PORTFOLIOS, { portfolios: [PORTFOLIO_OFFLINE] });
    await page.goto('/trader');
    await selectOffline(page);

    await page.getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    await expect(sheet.getByTestId('ticket-account')).toContainText('Offline Book');
    await expect(sheet.getByRole('button', { name: /^Record BUY/ })).toBeVisible();
    await expect(sheet.getByLabel('Fill price (optional)')).toBeVisible();
    await expect(sheet.getByLabel('Order type')).toHaveCount(0);
    await expect(sheet.getByLabel('Time in force')).toHaveCount(0);
  });

  test('@AC-1 the symbol page’s ticket keeps the broker ticket for an offline account', async ({
    page,
  }) => {
    // Only an offline account, so it is the selected one. The symbol page opens the ticket at this address.
    await routeJson(page, LIST_ACCOUNTS, { accounts: [BROKER_ACCOUNT_OFFLINE] });
    await page.goto('/trader/orders/new?symbol=AAPL&from=symbol');
    await expect(page.getByTestId('ticket-account')).toContainText('Offline Book');
    await expect(page.getByLabel('Order type')).toBeVisible();
    await expect(page.getByRole('button', { name: 'BUY AAPL', exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: /^Record/ })).toHaveCount(0);
  });

  test('@AC-2 the offline card hides Cash and Buying Power and shows Day P&L', async ({ page }) => {
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE],
    });
    await routeJson(page, LIST_PORTFOLIOS, { portfolios: [PORTFOLIO_OFFLINE] });
    await page.goto('/trader');
    await selectOffline(page);

    const card = page.locator('[data-slot="card"]', { hasText: 'Offline Book' });
    await expect(card.getByText('Realized (since snapshot)')).toBeVisible();
    await expect(card.getByText('Equity')).toBeVisible();
    await expect(card.getByText('Cash')).toHaveCount(0);
    await expect(card.getByText('Buying Power')).toHaveCount(0);
    await expect(card.getByText('Day P&L')).toBeVisible();
  });

  test('@AC-3 @AC-4 the Portfolio page shows the offline card with its meaningful fields only', async ({
    page,
  }) => {
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE],
    });
    // The page always asks for every account.
    await routeJson(page, LIST_PORTFOLIOS, { portfolios: [PORTFOLIO_ALPACA, PORTFOLIO_OFFLINE] });
    await page.goto('/trader/portfolio');

    const offlineCard = page.locator('[data-slot="card"]', { hasText: 'Offline Book' });
    const brokerCard = page.locator('[data-slot="card"]', { hasText: 'Alpaca Paper' }).first();
    await expect(offlineCard.getByText('Equity')).toBeVisible();
    await expect(offlineCard.getByText('Cash')).toHaveCount(0);
    await expect(offlineCard.getByText('Buying power')).toHaveCount(0);
    await expect(offlineCard.getByText('Day P&L')).toBeVisible();
    // The gate is per account: the broker card keeps its figures.
    await expect(brokerCard.getByText('Buying power')).toBeVisible();
    await expect(brokerCard.getByText('Day P&L')).toBeVisible();
  });
});
