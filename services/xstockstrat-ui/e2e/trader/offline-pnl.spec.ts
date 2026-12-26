import { expect, type Locator, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_OFFLINE,
  BROKER_ACCOUNT_OFFLINE_LIVE,
  PORTFOLIO_ALPACA_AC30,
  PORTFOLIO_OFFLINE_DEGRADED,
  PORTFOLIO_OFFLINE_FULL_PNL,
  PORTFOLIO_OFFLINE_LIVE,
  POSITION_MSFT,
  POSITION_OFFLINE_AAPL,
  POSITION_OFFLINE_AAPL_DEGRADED,
  POSITION_OFFLINE_XYZ,
  POSITION_OFFLINE_ZZZZ,
} from '../fixtures';

/**
 * The offline P&L surfaces of feature 240 (AC-14, 15, 16, 20, 30, 32) and the degraded state of feature 256.
 * Each test stubs its own answers on the BFF Connect paths. The symbol page's scenarios (AC-31, and 256's
 * position page) are in the symbol page's spec.
 */

const LIST_ACCOUNTS = '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts';
const LIST_PORTFOLIOS = '**/xstockstrat.portfolio.v1.PortfolioService/ListPortfolios';
const LIST_POSITIONS = '**/xstockstrat.portfolio.v1.PortfolioService/ListPositions';
const UNAVAILABLE = 'P&L unavailable';

const routeJson = (page: Page, path: string, body: unknown) =>
  page.route(path, (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) }),
  );

// By its heading: the positions table's Account column names accounts too, and must not match.
const cardOf = (page: Page, title: string) =>
  page.locator('[data-slot="card"]').filter({ has: page.getByRole('heading', { name: title }) });

async function openOfflinePanel(page: Page, portfolio: object = PORTFOLIO_OFFLINE_FULL_PNL) {
  await routeJson(page, LIST_ACCOUNTS, {
    accounts: [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE],
  });
  await routeJson(page, LIST_PORTFOLIOS, { portfolios: [portfolio] });
  await page.goto('/trader');
  await page.getByRole('combobox', { name: 'Account' }).selectOption(BROKER_ACCOUNT_OFFLINE.id);
  return cardOf(page, 'Offline Book');
}

/** The Exposure table's row of a symbol. */
const positionRow = (page: Page, symbol: string) =>
  page.locator('tbody tr', { has: page.getByRole('link', { name: symbol, exact: true }) });

/** The value beside a label of a card's list of figures. */
const statValue = (card: Locator, label: string) =>
  card
    .locator('div', { has: card.page().getByText(label, { exact: true }) })
    .last()
    .locator('span')
    .last();

test.beforeEach(async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await addAuthCookie(page);
});

test.describe('Offline account full P&L (feature 240)', () => {
  test('@AC-14 @AC-20 the dashboard card shows Day, Total, realized gross and net, and both fee scopes', async ({
    page,
  }) => {
    const card = await openOfflinePanel(page);
    await expect(statValue(card, 'Day P&L')).toContainText('+$300.00');
    await expect(statValue(card, 'Total P&L')).toHaveText('+$1,300.00 (+12.38%)');
    await expect(statValue(card, 'Realized (since snapshot)')).toHaveText(
      '+$600.00 (net +$597.00)',
    );
    await expect(statValue(card, 'Realized (lifetime)')).toHaveText('+$900.00 (net +$895.50)');
    await expect(statValue(card, 'Fees (since snapshot)')).toHaveText('$3.00');
    await expect(statValue(card, 'Fees (lifetime)')).toHaveText('$4.50');
    await expect(card.getByText('Cash')).toHaveCount(0);
    await expect(card.getByText('Buying Power')).toHaveCount(0);
  });

  test('@AC-15 the Portfolio page’s offline card shows Day and Total P&L beside Equity and positions', async ({
    page,
  }) => {
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE],
    });
    await routeJson(page, LIST_PORTFOLIOS, {
      portfolios: [PORTFOLIO_ALPACA_AC30, PORTFOLIO_OFFLINE_FULL_PNL],
    });
    await page.goto('/trader/portfolio');

    const card = cardOf(page, 'Offline Book');
    await expect(card.getByText('Equity')).toBeVisible();
    await expect(card.getByText('+$300.00')).toBeVisible();
    await expect(card.getByText('+$1,300.00 (+12.38%)')).toBeVisible();
    await expect(card.getByText('1 open')).toBeVisible();
  });

  test('@AC-30 with no account selected the dashboard sums the accounts of one mode and labels the offline-only rows', async ({
    page,
  }) => {
    // No account is active, so none is selected.
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [
        { ...BROKER_ACCOUNT_ALPACA, isActive: false },
        { ...BROKER_ACCOUNT_OFFLINE, isActive: false },
      ],
    });
    await routeJson(page, LIST_PORTFOLIOS, {
      portfolios: [PORTFOLIO_OFFLINE_FULL_PNL, PORTFOLIO_ALPACA_AC30],
    });
    await page.goto('/trader');

    const summary = page.getByTestId('portfolio-group-paper');
    await expect(statValue(summary, 'Day P&L')).toHaveText('+$420.00');
    await expect(statValue(summary, 'Total P&L')).toHaveText('+$1,800.00');
    await expect(statValue(summary, 'Realized (since snapshot)')).toHaveText('+$600.00');
    await expect(statValue(summary, 'Realized (lifetime)')).toHaveText('+$900.00');
    await expect(summary.getByText('Offline accounts only')).toBeVisible();
    await expect(cardOf(page, 'Offline Book').getByText('1 position')).toBeVisible();
  });

  test('@AC-22 paper and live realized P&L are never summed', async ({ page }) => {
    const accounts = [BROKER_ACCOUNT_OFFLINE_LIVE, BROKER_ACCOUNT_OFFLINE];
    await routeJson(page, LIST_PORTFOLIOS, {
      portfolios: [
        PORTFOLIO_OFFLINE_LIVE,
        { ...PORTFOLIO_OFFLINE_FULL_PNL, realizedPnl: 250.0, feesSinceSnapshot: 0 },
      ],
    });
    await routeJson(page, LIST_ACCOUNTS, { accounts });
    await page.goto('/trader');
    const card = cardOf(page, 'Schwab manual');
    await expect(statValue(card, 'Realized (since snapshot)')).toContainText('+$100.00');
    await expect(page.getByText(/350\.00/)).toHaveCount(0);

    // None active, so none is selected: one summary per mode.
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: accounts.map((account) => ({ ...account, isActive: false })),
    });
    await page.goto('/trader');
    for (const [mode, realized] of [
      ['live', '+$100.00'],
      ['paper', '+$250.00'],
    ]) {
      await expect(
        statValue(page.getByTestId(`portfolio-group-${mode}`), 'Realized (since snapshot)'),
      ).toContainText(realized);
    }
    await expect(page.getByText(/350\.00/)).toHaveCount(0);
  });

  test.describe('Exposure list', () => {
    test.beforeEach(async ({ page }) => {
      await routeJson(page, LIST_ACCOUNTS, { accounts: [BROKER_ACCOUNT_OFFLINE] });
      await routeJson(page, LIST_POSITIONS, {
        positions: [POSITION_OFFLINE_AAPL, POSITION_OFFLINE_XYZ, POSITION_OFFLINE_ZZZZ],
      });
      await page.goto('/trader/positions');
    });

    test("@AC-16 shows Today's P/L and a last-close stale-price badge", async ({ page }) => {
      await expect(positionRow(page, 'AAPL').getByText('+$300.00')).toBeVisible();
      await expect(positionRow(page, 'XYZ').getByText('Last close 2026-10-16')).toBeVisible();
    });

    test('@AC-32 an unpriced position shows its qty and "No price", with no value or P&L', async ({
      page,
    }) => {
      const zzzz = positionRow(page, 'ZZZZ');
      await expect(zzzz.getByText('No price')).toBeVisible();
      await expect(zzzz.getByRole('cell', { name: '5', exact: true })).toBeVisible();
      // No made-up $0: the market value, both Today's P/L and both Total P/L cells are dashes.
      await expect(zzzz.getByText('$0.00')).toHaveCount(0);
      await expect
        .poll(() => zzzz.getByRole('cell', { name: '—', exact: true }).count())
        .toBeGreaterThanOrEqual(5);
    });
  });
});

test.describe('Offline state unavailable (feature 256)', () => {
  test('@AC-3 the dashboard card shows P&L unavailable, never the zeroed or unrealized-only figure', async ({
    page,
  }) => {
    const card = await openOfflinePanel(page, PORTFOLIO_OFFLINE_DEGRADED);
    await expect(statValue(card, 'Day P&L')).toHaveText(UNAVAILABLE);
    await expect(statValue(card, 'Total P&L')).toHaveText(UNAVAILABLE);
    await expect(card.getByText('Offline P&L temporarily unavailable')).toBeVisible();
    await expect(card.getByText('+$1,300.00')).toHaveCount(0);
    await expect(card.getByText('+$0.00')).toHaveCount(0);
  });

  test('@AC-3 the mode’s summary cards show P&L unavailable; the broker card keeps its Day P&L', async ({
    page,
  }) => {
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [
        { ...BROKER_ACCOUNT_ALPACA, isActive: false },
        { ...BROKER_ACCOUNT_OFFLINE, isActive: false },
      ],
    });
    await routeJson(page, LIST_PORTFOLIOS, {
      portfolios: [PORTFOLIO_ALPACA_AC30, PORTFOLIO_OFFLINE_DEGRADED],
    });
    await page.goto('/trader');

    const summary = page.getByTestId('portfolio-group-paper');
    await expect(statValue(summary, 'Day P&L')).toHaveText(UNAVAILABLE);
    await expect(statValue(summary, 'Total P&L')).toHaveText(UNAVAILABLE);
    await expect(statValue(cardOf(page, 'Alpaca Paper'), 'Day P&L')).toHaveText('+$120.00');
    await expect(statValue(cardOf(page, 'Offline Book'), 'Day P&L')).toHaveText(UNAVAILABLE);
  });

  test('@AC-3 the Portfolio page’s totals, account card and positions table show P&L unavailable', async ({
    page,
  }) => {
    await routeJson(page, LIST_ACCOUNTS, {
      accounts: [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_OFFLINE],
    });
    await routeJson(page, LIST_PORTFOLIOS, {
      portfolios: [PORTFOLIO_ALPACA_AC30, PORTFOLIO_OFFLINE_DEGRADED],
    });
    await routeJson(page, LIST_POSITIONS, {
      positions: [POSITION_OFFLINE_AAPL_DEGRADED, POSITION_MSFT],
    });
    await page.goto('/trader/portfolio');

    await expect(cardOf(page, 'Offline Book').getByText(UNAVAILABLE)).toHaveCount(2);
    await expect(cardOf(page, 'Alpaca Paper').first().getByText('+$120.00 (+0.30%)')).toBeVisible();
    // The Paper totals’ Day and Total, the offline card's Day and Total, and the degraded AAPL row.
    await expect(page.getByText(UNAVAILABLE)).toHaveCount(5);
    await expect(positionRow(page, 'AAPL').getByText(UNAVAILABLE)).toBeVisible();
    await expect(positionRow(page, 'MSFT')).toBeVisible();
  });

  test('@AC-3 the Exposure table and its detail sheet show P&L unavailable; a broker row stays', async ({
    page,
  }) => {
    await routeJson(page, LIST_ACCOUNTS, { accounts: [BROKER_ACCOUNT_OFFLINE] });
    await routeJson(page, LIST_POSITIONS, {
      positions: [POSITION_OFFLINE_AAPL_DEGRADED, POSITION_MSFT],
    });
    await page.goto('/trader/positions');

    const aapl = positionRow(page, 'AAPL');
    await expect(aapl.getByText(UNAVAILABLE)).toHaveCount(2);
    await expect(aapl.getByText('+$0.00')).toHaveCount(0);
    await expect(positionRow(page, 'MSFT')).toBeVisible();

    await aapl.getByRole('button', { name: 'Details for AAPL' }).click();
    await expect(page.getByRole('dialog', { name: 'AAPL' }).getByText(UNAVAILABLE)).toBeVisible();
  });
});
