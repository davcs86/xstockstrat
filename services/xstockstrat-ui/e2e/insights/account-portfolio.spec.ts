import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { BROKER_ACCOUNTS, PORTFOLIOS } from '../fixtures';

async function mockAccountsAndPortfolios(page: Page): Promise<void> {
  await page.route('**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({ accounts: BROKER_ACCOUNTS }),
    }),
  );
  await page.route('**/xstockstrat.portfolio.v1.PortfolioService/ListPortfolios', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({ portfolios: PORTFOLIOS }),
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
    await expect(page.getByText('Total Equity')).toBeVisible();
  });

  test('selecting an account updates the URL with account_id param', async ({ page }) => {
    await page.goto('/insights');
    const select = page.getByRole('combobox', { name: 'Account' });
    await expect(select.getByRole('option', { name: /Alpaca Paper/ })).toBeAttached();
    await select.selectOption({ label: 'Alpaca Paper · Alpaca' });
    await expect(page).toHaveURL(/account_id=alpaca-default/);
    await expect(page.getByRole('heading', { name: 'Alpaca Paper' })).toBeVisible();
  });

  test('deep link with account_id pre-selects the account', async ({ page }) => {
    await page.goto('/insights?account_id=ibkr-001');
    await expect(page.getByRole('heading', { name: 'IBKR Paper' })).toBeVisible();
    await expect(page.getByRole('combobox', { name: 'Account' })).toHaveValue('ibkr-001');
  });
});
