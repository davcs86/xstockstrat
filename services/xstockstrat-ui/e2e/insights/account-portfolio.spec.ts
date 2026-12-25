import { test, expect, type Page } from '@playwright/test';
import { addAuthCookie } from '../helpers/auth';
import {
  BROKER_ACCOUNTS,
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_ALPACA_LIVE,
  PORTFOLIOS,
  PORTFOLIO_LIVE,
  PORTFOLIO_PAPER_LARGE,
} from '../fixtures';

async function mockAccountsAndPortfolios(
  page: Page,
  accounts: unknown[] = BROKER_ACCOUNTS,
  portfolios: unknown[] = PORTFOLIOS,
): Promise<void> {
  await page.route('**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ accounts }),
    });
  });
  await page.route('**/xstockstrat.portfolio.v1.PortfolioService/ListPortfolios', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ portfolios }),
    });
  });
}

test.describe('AccountPortfolioSelector (insights)', () => {
  test('portfolio selector is visible on the dashboard', async ({ page }) => {
    await addAuthCookie(page);
    await mockAccountsAndPortfolios(page);
    await page.goto('/insights');
    await expect(page.getByRole('combobox').first()).toBeVisible({ timeout: 5000 });
  });

  test('All Accounts option is available in selector', async ({ page }) => {
    await addAuthCookie(page);
    await mockAccountsAndPortfolios(page);
    await page.goto('/insights');
    await page.getByRole('combobox').first().click();
    await expect(page.getByRole('option', { name: 'All Accounts' })).toBeVisible({ timeout: 3000 });
  });

  test('selecting an account updates the URL with account_id param', async ({ page }) => {
    await addAuthCookie(page);
    await mockAccountsAndPortfolios(page);
    await page.goto('/insights');
    await page.getByRole('combobox').first().click();
    await page.getByRole('option', { name: 'Alpaca Paper' }).click();
    await expect(page).toHaveURL(/account_id=alpaca-default/, { timeout: 3000 });
  });

  test('deep link with account_id pre-selects the account', async ({ page }) => {
    await addAuthCookie(page);
    await mockAccountsAndPortfolios(page);
    await page.goto('/insights?account_id=ibkr-001');
    await expect(page.getByRole('heading', { name: 'IBKR Paper' })).toBeVisible({ timeout: 5000 });
  });

  test('@AC-46: All Accounts keeps the paper and live totals apart', async ({ page }) => {
    await addAuthCookie(page);
    await mockAccountsAndPortfolios(
      page,
      [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_ALPACA_LIVE],
      [PORTFOLIO_PAPER_LARGE, PORTFOLIO_LIVE],
    );
    await page.goto('/insights');

    const live = page.getByTestId('insights-portfolio-group-live');
    await expect(live).toBeVisible({ timeout: 15000 });
    await expect(live).toContainText('Live');
    await expect(live).toContainText('$1,000.00');
    const paper = page.getByTestId('insights-portfolio-group-paper');
    await expect(paper).toContainText('Paper');
    await expect(paper).toContainText('$100,000.00');
    await expect(page.getByText('$101,000.00')).toHaveCount(0);
  });
});
