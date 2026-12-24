import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';

/**
 * Book → Portfolio, the read-only broker mirror (feature 083, FR-14 / AC-8): the combined figures summed over
 * the accounts, a card per account, the positions the broker reports, and the ledger disclaimer. Data:
 * ListPortfolios (both accounts) and ListPositions from the mock backend.
 */
test.describe('Portfolio — read-only broker mirror', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await page.goto('/trader/portfolio');
  });

  test('shows the combined figures, a card per account and the ledger disclaimer', async ({
    page,
  }) => {
    await expect(page.getByRole('heading', { level: 1, name: 'Portfolio' })).toBeVisible();
    // Alpaca 50k + IBKR 30k.
    await expect(page.getByText('Combined equity')).toBeVisible();
    await expect(page.getByText('$80,000.00')).toBeVisible();
    await expect(page.getByText('2 accounts')).toBeVisible();
    await expect(page.getByText('38% of equity')).toBeVisible();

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
