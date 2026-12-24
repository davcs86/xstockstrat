import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';

/**
 * AC-8 valuation parity (feature 083, step 26). A symbol's valuation comes from the same broker-authoritative
 * source wherever it shows: the UI never derives P&L again. AAPL's unrealized P&L is the same on Portfolio
 * (ListPortfolios, ListPositions) and on Exposure (ListPositions); the mock reports +$100.00 for both. The
 * third read path, the symbol page (GetPosition), is asserted in the symbol page's spec.
 */
test.describe('AC-8 valuation parity', () => {
  test('AAPL unrealized P&L is identical on the dashboard, Portfolio and Exposure', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);

    await page.goto('/trader');
    const card = page.locator('[data-slot="card"]', { hasText: 'Alpaca Paper' });
    await expect(card.locator('div', { hasText: /^AAPL/ }).last()).toContainText('+$100.00');

    await page.goto('/trader/portfolio');
    await expect(page.getByTestId('ledger-disclaimer')).toBeVisible();
    await expect(page.getByRole('row', { name: /AAPL/ })).toContainText('+$100.00');

    await page.goto('/trader/positions');
    await expect(page.getByRole('row', { name: /AAPL/ })).toContainText('+$100.00');
  });
});
