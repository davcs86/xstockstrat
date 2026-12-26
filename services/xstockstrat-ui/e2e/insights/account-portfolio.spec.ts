import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_LIVE,
  BROKER_ACCOUNTS,
  PORTFOLIO_LIVE,
  PORTFOLIO_PAPER_LARGE,
  PORTFOLIOS,
} from '../fixtures';

async function mockAccountsAndPortfolios(
  page: Page,
  accounts: object[] = BROKER_ACCOUNTS,
  portfolios: object[] = PORTFOLIOS,
): Promise<void> {
  await page.route('**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({ accounts }),
    }),
  );
  await page.route('**/xstockstrat.portfolio.v1.PortfolioService/ListPortfolios', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({ portfolios }),
    }),
  );
}

test.describe('AccountPortfolioSelector (insights)', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
    await mockAccountsAndPortfolios(page);
  });

  test('portfolio selector is visible on the dashboard, on All Accounts', async ({ page }) => {
    await page.goto('/insights');
    const select = page.getByRole('combobox', { name: 'Account' });
    await expect(select).toBeVisible();
    await expect(select.getByRole('option', { name: 'All Accounts' })).toBeAttached();
    await expect(page.getByRole('heading', { name: 'All Accounts' })).toBeVisible();
    // Both accounts are paper: one set of totals, 50,000 + 30,000.
    await expect(page.getByTestId('portfolio-group-paper')).toContainText('$80,000.00');
    await expect(page.getByTestId('portfolio-group-live')).toHaveCount(0);
  });

  test('@AC-46 the totals of all accounts keep paper and live apart', async ({ page }) => {
    await mockAccountsAndPortfolios(
      page,
      [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_ALPACA],
      [PORTFOLIO_PAPER_LARGE, PORTFOLIO_LIVE],
    );
    await page.goto('/insights');
    const live = page.getByTestId('portfolio-group-live');
    const paper = page.getByTestId('portfolio-group-paper');
    await expect(live.getByRole('heading', { name: 'Live' })).toBeVisible();
    await expect(live).toContainText('$1,000.00');
    await expect(live).toContainText('+$10.00');
    await expect(paper.getByRole('heading', { name: 'Paper' })).toBeVisible();
    await expect(paper).toContainText('$100,000.00');
    await expect(paper).toContainText('+$300.00');
    await expect(page.getByText(/101,000\.00|310\.00/)).toHaveCount(0);
    await expect(page.getByRole('combobox', { name: 'Account' }).getByRole('option')).toHaveText([
      'All Accounts',
      'Alpaca live · Alpaca · Live',
      'Alpaca Paper · Alpaca · Paper',
    ]);
  });

  test('selecting an account updates the URL with account_id param', async ({ page }) => {
    await page.goto('/insights');
    const select = page.getByRole('combobox', { name: 'Account' });
    await expect(select.getByRole('option', { name: /Alpaca Paper/ })).toBeAttached();
    await select.selectOption({ label: 'Alpaca Paper · Alpaca · Paper' });
    await expect(page).toHaveURL(/account_id=alpaca-default/);
    await expect(page.getByRole('heading', { name: 'Alpaca Paper' })).toBeVisible();
  });

  test('deep link with account_id pre-selects the account', async ({ page }) => {
    await page.goto('/insights?account_id=ibkr-001');
    await expect(page.getByRole('heading', { name: 'IBKR Paper' })).toBeVisible();
    await expect(page.getByRole('combobox', { name: 'Account' })).toHaveValue('ibkr-001');
  });
});
