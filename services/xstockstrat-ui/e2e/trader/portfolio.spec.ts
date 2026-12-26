import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_LIVE,
  PORTFOLIO_LIVE,
  PORTFOLIO_MODE_UNKNOWN,
  PORTFOLIO_PAPER_LARGE,
} from '../fixtures';

/**
 * Book → Portfolio, the read-only broker mirror (feature 083, FR-14 / AC-8): one set of totals per trading
 * mode (feature 390), a card per account, the positions the broker reports, and the ledger disclaimer. Data:
 * ListPortfolios (both accounts) and ListPositions from the mock backend.
 */
test.describe('Portfolio — read-only broker mirror', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await page.goto('/trader/portfolio');
  });

  test('shows the mode’s totals, a card per account and the ledger disclaimer', async ({
    page,
  }) => {
    await expect(page.getByRole('heading', { level: 1, name: 'Portfolio' })).toBeVisible();
    // Alpaca 50k + IBKR 30k.
    const paper = page.getByTestId('portfolio-group-paper');
    await expect(paper.getByRole('heading', { name: 'Paper' })).toBeVisible();
    await expect(paper.getByText('$80,000.00')).toBeVisible();
    await expect(paper.getByText('2 accounts')).toBeVisible();
    await expect(paper.getByText('38% of equity')).toBeVisible();
    // An empty group is not drawn.
    await expect(page.getByTestId('portfolio-group-live')).toHaveCount(0);

    await expect(page.getByRole('heading', { name: 'Alpaca Paper' })).toBeVisible();
    const ibkr = page.locator('[data-slot="card"]', { hasText: 'IBKR Paper' });
    await expect(ibkr.getByText('flat today')).toBeVisible();
    await expect(ibkr.getByText('-$50.00 (-0.17%)')).toBeVisible();

    // AC-8: the read-only, never-writes disclaimer.
    await expect(page.getByTestId('ledger-disclaimer')).toContainText('never writes to the ledger');
    await expect(page.getByRole('link', { name: 'See risk in Exposure →' })).toHaveAttribute(
      'href',
      '/trader/positions',
    );
  });

  test('@AC-35 @AC-111 live, paper and mode-unknown money are never summed together', async ({
    page,
  }) => {
    await page.route('**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ accounts: [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_ALPACA] }),
      }),
    );
    await page.route('**/xstockstrat.portfolio.v1.PortfolioService/ListPortfolios', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          portfolios: [PORTFOLIO_PAPER_LARGE, PORTFOLIO_MODE_UNKNOWN, PORTFOLIO_LIVE],
        }),
      }),
    );
    await page.goto('/trader/portfolio');
    const groups = page.locator('[data-testid^="portfolio-group-"]');
    await expect(groups.getByRole('heading')).toHaveText(['Live', 'Paper', 'Mode unknown']);
    for (const [mode, figures] of [
      ['live', ['$1,000.00', '$400.00', '+$50.00']],
      ['paper', ['$100,000.00', '$60,000.00', '+$2,500.00']],
      ['unknown', ['$7.00']],
    ] as const) {
      for (const figure of figures) {
        await expect(page.getByTestId(`portfolio-group-${mode}`)).toContainText(figure);
      }
    }
    // Every sum of two or more groups: equity, cash, total P&L.
    await expect(
      page.getByText(/101,000\.00|101,007\.00|100,007\.00|1,007\.00|60,400\.00|2,550\.00/),
    ).toHaveCount(0);
  });

  test('lists the positions the broker reports, each symbol a link to its page', async ({
    page,
  }) => {
    await expect(
      page.getByRole('heading', { name: 'Positions · reported by broker' }),
    ).toBeVisible();
    const aapl = page.getByRole('row', { name: /AAPL/ });
    await expect(aapl).toContainText('+$100.00');
    await expect(aapl).toContainText('Alpaca Paper');
    await expect(aapl.getByRole('link', { name: 'AAPL' })).toHaveAttribute(
      'href',
      '/trader/positions/AAPL',
    );
  });

  test('an account with no open position says so', async ({ page }) => {
    await page.route('**/xstockstrat.portfolio.v1.PortfolioService/ListPositions', (route) =>
      route.fulfill({ contentType: 'application/json', body: '{"positions":[]}' }),
    );
    await page.goto('/trader/portfolio');
    await expect(page.getByText('No open positions in the selected account.')).toBeVisible();
  });

  test('a failed read says the portfolio is unavailable', async ({ page }) => {
    await page.route('**/xstockstrat.portfolio.v1.PortfolioService/ListPortfolios', (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'unavailable', message: 'down' }),
      }),
    );
    await page.goto('/trader/portfolio');
    await expect(page.getByRole('alert').filter({ hasText: 'Portfolio unavailable' })).toBeVisible({
      timeout: 15000,
    });
  });
});
