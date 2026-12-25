import { test, expect, type Page } from '@playwright/test';
import { addAdminCookie, addAuthCookie, addTraderCookie, addViewerCookie } from '../helpers/auth';
import {
  captureRpc,
  portfolioRpc,
  stubAccounts,
  stubLiveSwitch,
  tradingRpc,
} from '../helpers/tradingMock';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_ALPACA_LIVE,
  BROKER_ACCOUNT_HALTED_LIVE,
  BROKER_ACCOUNT_IBKR,
  BROKER_ACCOUNT_NEW,
  BROKER_ACCOUNT_OFFLINE,
  BROKER_ACCOUNT_OFFLINE_LIVE,
  BROKER_ACCOUNT_UNREACHABLE,
  ORDER_WORKING_LIVE,
  ORDER_WORKING_LIVE_OFFLINE,
  PORTFOLIO_LIVE,
  PORTFOLIO_OFFLINE_LIVE,
  PORTFOLIO_OFFLINE_PAPER_REALIZED,
  PORTFOLIO_PAPER_LARGE,
  PORTFOLIO_UNKNOWN_MODE,
  POSITION_AAPL,
  POSITION_MSFT,
} from '../fixtures';

/**
 * Feature 390 — paper or live is a property of each broker account. The accounts list, the live
 * switch and the role are set per test; every other call reaches the shared mock backend.
 */
const LIVE_OFF = 'Live trading is not enabled on this deployment';
const NO_ROLE = 'Your role cannot trade live accounts';
const WAIT = { timeout: 30000 };

const row = (page: Page, account: { id: string }) => page.getByTestId(`account-row-${account.id}`);

async function openRowMenu(page: Page, account: { displayName: string }) {
  await page.getByRole('button', { name: `Actions for ${account.displayName}` }).click();
}

async function openAddAccount(page: Page) {
  await page.goto('/trader/accounts');
  await page.getByRole('button', { name: 'Add account' }).click(WAIT);
  const dialog = page.getByRole('alertdialog', { name: 'Add account' });
  await expect(dialog).toBeVisible();
  return dialog;
}

const ticketSubmit = (page: Page, symbol: string) =>
  page.getByRole('button', { name: `BUY ${symbol}`, exact: true });

test.describe('registration form (feature 390)', () => {
  test('@AC-11 offers Paper and Live with nothing preselected and sends the chosen mode', async ({
    page,
  }) => {
    await addTraderCookie(page);
    await stubLiveSwitch(page, 'on');
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    const registered = await captureRpc(page, tradingRpc('RegisterBrokerAccount'), {
      account: BROKER_ACCOUNT_NEW,
    });
    const dialog = await openAddAccount(page);

    const paper = dialog.getByRole('radio', { name: 'Paper' });
    const live = dialog.getByRole('radio', { name: 'Live' });
    await expect(paper).toHaveAttribute('aria-checked', 'false');
    await expect(live).toHaveAttribute('aria-checked', 'false');

    await dialog.getByPlaceholder('Display name').fill('Second account');
    await dialog.getByPlaceholder('API Key').fill('key');
    await dialog.getByPlaceholder('API Secret').fill('secret');
    await dialog.getByRole('button', { name: 'Add Account' }).click();
    await expect(dialog.getByText('Choose paper or live')).toBeVisible();
    expect(registered).toHaveLength(0);

    await live.click();
    await dialog.getByRole('button', { name: 'Add Account' }).click();
    await expect.poll(() => registered.length).toBe(1);
    expect(registered[0].tradingMode).toBe('TRADING_MODE_LIVE');
    expect(registered[0]).not.toHaveProperty('isPaper');
  });

  test('@AC-11 Paper is sent as PAPER', async ({ page }) => {
    await addAuthCookie(page);
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    const registered = await captureRpc(page, tradingRpc('RegisterBrokerAccount'), {
      account: BROKER_ACCOUNT_NEW,
    });
    const dialog = await openAddAccount(page);

    await dialog.getByPlaceholder('Display name').fill('Second account');
    await dialog.getByPlaceholder('API Key').fill('key');
    await dialog.getByPlaceholder('API Secret').fill('secret');
    await dialog.getByRole('radio', { name: 'Paper' }).click();
    await dialog.getByRole('button', { name: 'Add Account' }).click();
    await expect.poll(() => registered.length).toBe(1);
    expect(registered[0].tradingMode).toBe('TRADING_MODE_PAPER');
  });
});

test.describe('each account shows its own mode (feature 390)', () => {
  test.beforeEach(async ({ page }) => {
    await addTraderCookie(page);
    await stubLiveSwitch(page, 'on');
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA_LIVE, BROKER_ACCOUNT_ALPACA]);
  });

  test('@AC-12 the accounts list shows Live and Paper per row', async ({ page }) => {
    await page.goto('/trader/accounts');
    await expect(
      row(page, BROKER_ACCOUNT_ALPACA_LIVE).getByTestId('trading-mode-badge'),
    ).toHaveText('Live', WAIT);
    await expect(row(page, BROKER_ACCOUNT_ALPACA).getByTestId('trading-mode-badge')).toHaveText(
      'Paper',
    );
  });

  test('@AC-62 the account selector shows each option with its mode', async ({ page }) => {
    await page.goto('/trader');
    const selector = page.getByRole('banner').getByRole('combobox').first();
    await expect(selector).toContainText(BROKER_ACCOUNT_ALPACA_LIVE.displayName, WAIT);
    await selector.click();
    const live = page.getByRole('option', { name: /Alpaca live/ });
    const paper = page.getByRole('option', { name: /Alpaca Paper/ });
    await expect(live.getByTestId('trading-mode-badge')).toHaveText('Live');
    await expect(paper.getByTestId('trading-mode-badge')).toHaveText('Paper');
  });

  test('@AC-61 the orders and positions pages list the live account rows', async ({ page }) => {
    const orderReads = await captureRpc(page, tradingRpc('ListOrders'), (request) => ({
      body: {
        orders: request.accountId === BROKER_ACCOUNT_ALPACA_LIVE.id ? [ORDER_WORKING_LIVE] : [],
      },
    }));
    const positionReads = await captureRpc(page, portfolioRpc('ListPositions'), (request) => ({
      body: {
        positions:
          request.accountId === BROKER_ACCOUNT_ALPACA_LIVE.id &&
          request.tradingMode === 'TRADING_MODE_LIVE'
            ? [{ ...POSITION_AAPL, accountId: BROKER_ACCOUNT_ALPACA_LIVE.id, tradingMode: 2 }]
            : [POSITION_MSFT],
      },
    }));

    await page.goto('/trader/orders');
    await expect(page.getByTestId(`order-row-${ORDER_WORKING_LIVE.orderId}`)).toContainText(
      'AAPL',
      WAIT,
    );
    expect(orderReads.every((r) => r.tradingMode === 'TRADING_MODE_LIVE')).toBe(true);

    await page.goto('/trader/positions');
    const aapl = page.getByRole('button', { name: /AAPL/ });
    await expect(aapl).toBeVisible(WAIT);
    await expect(aapl.locator('td', { hasText: /^10$/ })).toBeVisible();
    await expect(page.getByRole('button', { name: /MSFT/ })).toHaveCount(0);
    expect(positionReads.every((r) => r.tradingMode === 'TRADING_MODE_LIVE')).toBe(true);
  });
});

test.describe('paper and live money are never added (feature 390)', () => {
  test('@AC-35 @AC-111 the portfolio page totals Paper, Live and Mode unknown apart', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA_LIVE, BROKER_ACCOUNT_ALPACA]);
    await page.route(portfolioRpc('ListPortfolios'), (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          portfolios: [PORTFOLIO_LIVE, PORTFOLIO_PAPER_LARGE, PORTFOLIO_UNKNOWN_MODE],
        }),
      }),
    );
    await page.goto('/trader/portfolio');

    const live = page.getByTestId('portfolio-group-live');
    await expect(live.getByText('Live', { exact: true })).toBeVisible(WAIT);
    await expect(live.getByText('$1,000.00', { exact: true })).toBeVisible();
    await expect(live.getByText('$400.00', { exact: true })).toBeVisible();
    await expect(live.getByText('+$50.00', { exact: true })).toBeVisible();

    const paper = page.getByTestId('portfolio-group-paper');
    await expect(paper.getByText('Paper', { exact: true })).toBeVisible();
    await expect(paper.getByText('$100,000.00', { exact: true })).toBeVisible();
    await expect(paper.getByText('$60,000.00', { exact: true })).toBeVisible();
    await expect(paper.getByText('+$2,500.00', { exact: true })).toBeVisible();

    const unknown = page.getByTestId('portfolio-group-unknown');
    await expect(unknown.getByText('Mode unknown', { exact: true })).toBeVisible();
    await expect(unknown.getByText('$7.00', { exact: true }).first()).toBeVisible();

    for (const sum of ['$101,000.00', '$101,007.00', '$60,400.00', '$2,550.00']) {
      await expect(page.getByText(sum)).toHaveCount(0);
    }
  });

  test('@AC-22 the panel of a live offline account shows its own realized P&L only', async ({
    page,
  }) => {
    await addTraderCookie(page);
    await stubLiveSwitch(page, 'on');
    await stubAccounts(page, [BROKER_ACCOUNT_OFFLINE_LIVE, BROKER_ACCOUNT_OFFLINE]);
    await captureRpc(page, portfolioRpc('ListPortfolios'), (request) => ({
      body: {
        portfolios:
          request.accountId === BROKER_ACCOUNT_OFFLINE_LIVE.id
            ? [PORTFOLIO_OFFLINE_LIVE]
            : request.accountId === BROKER_ACCOUNT_OFFLINE.id
              ? [PORTFOLIO_OFFLINE_PAPER_REALIZED]
              : [PORTFOLIO_OFFLINE_LIVE, PORTFOLIO_OFFLINE_PAPER_REALIZED],
      },
    }));
    await page.goto('/trader');

    const panel = page.locator('[data-slot="card"]', {
      hasText: BROKER_ACCOUNT_OFFLINE_LIVE.displayName,
    });
    await expect(panel.getByText('+$100.00').first()).toBeVisible(WAIT);
    await expect(panel.getByTestId('trading-mode-badge')).toHaveText('Live');
    await expect(page.getByText('$350.00')).toHaveCount(0);
  });

  test('@AC-63 with no accounts list no page reads positions for both modes', async ({ page }) => {
    await addAuthCookie(page);
    await page.route(tradingRpc('ListBrokerAccounts'), (route) =>
      route.fulfill({
        status: 500,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'internal', message: 'accounts down' }),
      }),
    );
    const positionReads = await captureRpc(page, portfolioRpc('ListPositions'), {
      positions: [POSITION_AAPL, POSITION_MSFT],
    });
    await page.goto('/trader/positions');

    await expect(page.getByText('Failed to load accounts')).toBeVisible(WAIT);
    await expect(page.getByRole('button', { name: /AAPL/ })).toHaveCount(0);
    expect(positionReads).toHaveLength(0);
  });
});

test.describe('live trading off or unknown (feature 390)', () => {
  test('@AC-93 with the switch off live accounts are read-only on screen', async ({ page }) => {
    await addAdminCookie(page);
    await stubLiveSwitch(page, 'off');
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA_LIVE, BROKER_ACCOUNT_HALTED_LIVE]);
    await captureRpc(page, tradingRpc('ListOrders'), {
      orders: [ORDER_WORKING_LIVE, ORDER_WORKING_LIVE_OFFLINE],
    });

    const dialog = await openAddAccount(page);
    const live = dialog.getByRole('radio', { name: 'Live' });
    await expect(live).toBeVisible();
    await expect(live).toBeDisabled();
    await expect(dialog.getByText(LIVE_OFF)).toBeVisible();
    await page.keyboard.press('Escape');

    for (const account of [BROKER_ACCOUNT_ALPACA_LIVE, BROKER_ACCOUNT_HALTED_LIVE]) {
      await expect(row(page, account).getByText(LIVE_OFF)).toBeVisible();
      await openRowMenu(page, account);
      await expect(page.getByRole('menuitem', { name: 'Edit keys' })).toHaveAttribute(
        'aria-disabled',
        'true',
      );
      await expect(page.getByRole('menuitem', { name: 'Remove' })).not.toHaveAttribute(
        'aria-disabled',
        'true',
      );
      const resume = page.getByRole('menuitem', { name: 'Resume' });
      if (account === BROKER_ACCOUNT_HALTED_LIVE) {
        await expect(resume).toHaveAttribute('aria-disabled', 'true');
      } else {
        await expect(resume).toHaveCount(0);
      }
      await page.keyboard.press('Escape');
    }

    await page.goto('/trader/orders');
    await expect(page.getByTestId(`order-row-${ORDER_WORKING_LIVE.orderId}`)).toBeVisible(WAIT);
    await page.getByPlaceholder('Symbol (e.g. AAPL)').fill('AAPL');
    await page.getByPlaceholder('Quantity').fill('3');
    await expect(ticketSubmit(page, 'AAPL')).toBeDisabled();
    await expect(page.getByTestId('ticket-blocked-reason')).toHaveText(LIVE_OFF);

    // A live offline record cannot be canceled while the switch is off; a live broker order can.
    const cancel = page.getByRole('menuitem', { name: 'Cancel', exact: true });
    await page.getByTestId(`actions-${ORDER_WORKING_LIVE_OFFLINE.orderId}`).click();
    await expect(cancel).toHaveAttribute('aria-disabled', 'true');
    await page.keyboard.press('Escape');
    await page.getByTestId(`actions-${ORDER_WORKING_LIVE.orderId}`).click();
    await expect(cancel).not.toHaveAttribute('aria-disabled', 'true');
  });

  test('@AC-94 an unreadable switch is treated as off, and paper still trades', async ({
    page,
  }) => {
    await addTraderCookie(page);
    await stubLiveSwitch(page, 'failing');
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    const placed = await captureRpc(page, tradingRpc('PlaceOrder'), {
      orderId: 'mock-order-env-001',
      status: 3,
      qty: 3,
    });

    const dialog = await openAddAccount(page);
    await expect(dialog.getByRole('radio', { name: 'Live' })).toBeDisabled();
    await expect(dialog.getByText(LIVE_OFF)).toBeVisible();
    await page.keyboard.press('Escape');

    await page.goto('/trader');
    await page.getByPlaceholder('Symbol (e.g. AAPL)').fill('AAPL');
    await page.getByPlaceholder('Quantity').fill('3');
    await expect(ticketSubmit(page, 'AAPL')).toBeEnabled(WAIT);
    await ticketSubmit(page, 'AAPL').click();
    await expect.poll(() => placed.length).toBe(1);
    expect(placed[0].tradingMode).toBe('TRADING_MODE_PAPER');
  });
});

const NO_TRADING_ROLE = [
  { name: 'a viewer', session: addViewerCookie, meFails: false },
  { name: '/api/auth/me answering HTTP 500', session: addTraderCookie, meFails: true },
];

for (const { name, session, meFails } of NO_TRADING_ROLE) {
  test(`@AC-119 live controls are disabled for ${name}`, async ({ page }) => {
    await session(page);
    if (meFails) {
      await page.route('**/api/auth/me', (route) => route.fulfill({ status: 500, body: 'boom' }));
    }
    await stubLiveSwitch(page, 'on');
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA_LIVE]);
    await captureRpc(page, tradingRpc('ListOrders'), { orders: [ORDER_WORKING_LIVE] });

    const dialog = await openAddAccount(page);
    await expect(dialog.getByRole('radio', { name: 'Live' })).toBeDisabled();
    await expect(dialog.getByText(NO_ROLE)).toBeVisible();
    await page.keyboard.press('Escape');

    await expect(row(page, BROKER_ACCOUNT_ALPACA_LIVE).getByText(NO_ROLE)).toBeVisible();
    await openRowMenu(page, BROKER_ACCOUNT_ALPACA_LIVE);
    await expect(page.getByRole('menuitem', { name: 'Edit keys' })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    await expect(page.getByRole('menuitem', { name: 'Remove' })).not.toHaveAttribute(
      'aria-disabled',
      'true',
    );
    await page.keyboard.press('Escape');

    await page.goto('/trader/orders');
    await expect(page.getByTestId(`order-row-${ORDER_WORKING_LIVE.orderId}`)).toBeVisible(WAIT);
    await page.getByPlaceholder('Symbol (e.g. AAPL)').fill('AAPL');
    await page.getByPlaceholder('Quantity').fill('3');
    await expect(ticketSubmit(page, 'AAPL')).toBeDisabled();
    await expect(page.getByTestId('ticket-blocked-reason')).toHaveText(NO_ROLE);

    await page.getByTestId(`actions-${ORDER_WORKING_LIVE.orderId}`).click();
    await expect(page.getByRole('menuitem', { name: 'Cancel', exact: true })).not.toHaveAttribute(
      'aria-disabled',
      'true',
    );
    await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
    const sheet = page.getByRole('dialog', { name: 'Edit order AAPL' });
    await expect(sheet.getByRole('button', { name: 'Save changes' })).toBeDisabled();
    await expect(sheet.getByTestId('edit-blocked-reason')).toHaveText(NO_ROLE);
  });
}

test.describe('an account whose broker cannot be read (feature 390)', () => {
  test('@AC-85 the list and the selector mark it and offer no Resume', async ({ page }) => {
    await addAdminCookie(page);
    await stubAccounts(page, [BROKER_ACCOUNT_UNREACHABLE, BROKER_ACCOUNT_IBKR]);
    await page.goto('/trader/accounts');

    await expect(
      row(page, BROKER_ACCOUNT_UNREACHABLE).getByText('Broker unreachable', { exact: true }),
    ).toBeVisible(WAIT);
    await expect(row(page, BROKER_ACCOUNT_IBKR).getByTestId('broker-unreachable')).toHaveCount(0);
    await openRowMenu(page, BROKER_ACCOUNT_UNREACHABLE);
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Resume' })).toHaveCount(0);
    await page.keyboard.press('Escape');

    await page.getByRole('banner').getByRole('combobox').first().click();
    await expect(
      page.getByRole('option', { name: /Alpaca Paper/ }).getByTestId('broker-unreachable'),
    ).toBeVisible();
    await expect(
      page.getByRole('option', { name: /IBKR Paper/ }).getByTestId('broker-unreachable'),
    ).toHaveCount(0);
  });

  test('@AC-87 the block appears after a poll, without a reload or a changed selection', async ({
    page,
  }) => {
    let blocked = false;
    await addAuthCookie(page);
    await stubAccounts(page, () => [
      BROKER_ACCOUNT_IBKR,
      blocked ? BROKER_ACCOUNT_UNREACHABLE : BROKER_ACCOUNT_ALPACA,
    ]);
    await page.clock.install();
    await page.goto('/trader/accounts');

    const selector = page.getByRole('banner').getByRole('combobox').first();
    await expect(selector).toContainText(BROKER_ACCOUNT_IBKR.displayName, WAIT);
    await selector.click();
    await page.getByRole('option', { name: /Alpaca Paper/ }).click();
    await expect(selector).toContainText(BROKER_ACCOUNT_ALPACA.displayName);
    await expect(row(page, BROKER_ACCOUNT_ALPACA).getByTestId('broker-unreachable')).toHaveCount(0);
    await page.evaluate(() => {
      (window as unknown as { loadedOnce: boolean }).loadedOnce = true;
    });

    blocked = true;
    await page.clock.fastForward(35_000);

    await expect(row(page, BROKER_ACCOUNT_ALPACA).getByTestId('broker-unreachable')).toBeVisible();
    await expect(selector).toContainText(BROKER_ACCOUNT_ALPACA.displayName);
    expect(
      await page.evaluate(() => (window as unknown as { loadedOnce?: boolean }).loadedOnce),
    ).toBe(true);
  });
});
