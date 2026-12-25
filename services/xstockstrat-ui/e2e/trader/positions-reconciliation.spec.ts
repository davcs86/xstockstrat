import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_IBKR } from '../fixtures/accounts';
import { PLATFORM_TRADING_STATE_VALUES } from '../fixtures/configKeys';

/**
 * `/trader/positions`: the reconciliation status and the halt display (feature 102).
 *
 * By default the mock's ledger answers one `reconciliation.mismatch_found` event for an account, and its
 * config answers platform `trading_state` ACTIVE; each test stubs what it needs on the trader BFF's Connect
 * paths. The first active account (alpaca-default) is the selected one.
 */
const RECENCY = /last run (just now|\d+[mhd] ago)/;

const haltedAccounts = (page: Page) =>
  page.route('**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({
        accounts: [
          {
            ...BROKER_ACCOUNT_ALPACA,
            halted: true,
            haltReason: 'quantity discrepancy exceeded grace window',
            haltSource: 2, // HALT_SOURCE_RECONCILIATION
          },
          BROKER_ACCOUNT_IBKR,
        ],
      }),
    }),
  );

const platformState = (page: Page, state: 'REDUCE_ONLY' | 'HALTED') =>
  page.route('**/xstockstrat.config.v1.ConfigService/GetConfig', (route) =>
    route.fulfill({
      contentType: 'application/json',
      // Raw wire JSON, the oneof flattened: see PLATFORM_TRADING_STATE_VALUES.wire.
      body: JSON.stringify({
        namespace: 'platform',
        version: '2',
        values: PLATFORM_TRADING_STATE_VALUES.wire(state),
      }),
    }),
  );

test.describe('Positions reconciliation status + halt display', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
  });

  test('shows when reconciliation last ran while all is well', async ({ page }) => {
    await page.route('**/xstockstrat.ledger.v1.LedgerService/QueryEvents', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          events: [
            {
              eventId: 'evt-reconciliation-healthy',
              eventType: 'reconciliation.tick',
              streamKey: 'account:alpaca-default',
              sourceService: 'xstockstrat-trading',
              payload: { tick_at: Date.now() },
              sequence: '1',
            },
          ],
          page: { nextPageToken: '' },
        }),
      }),
    );
    await page.goto('/trader/positions');

    await expect(page.getByText(RECENCY)).toBeVisible();
    await expect(page.getByText(/Account halted/)).toHaveCount(0);
    await expect(page.getByText(/platform-wide/)).toHaveCount(0);
  });

  test('says nothing of the last run while a mismatch is unresolved', async ({ page }) => {
    // The mock's default answer is a reconciliation.mismatch_found event.
    const answered = page.waitForResponse((response) => response.url().endsWith('/QueryEvents'));
    await page.goto('/trader/positions');
    await expect(page.getByRole('heading', { level: 1, name: 'Exposure' })).toBeVisible();
    await answered;
    await expect(page.getByRole('row', { name: /AAPL/ })).toBeVisible();
    await expect(page.getByText(RECENCY)).toHaveCount(0);
  });

  test('shows the halt reason and its source when the account is halted', async ({ page }) => {
    await haltedAccounts(page);
    await page.goto('/trader/positions');

    await expect(
      page.getByText('Account halted: quantity discrepancy exceeded grace window'),
    ).toBeVisible();
    await expect(page.getByText('Reconciliation', { exact: true })).toBeVisible();
  });

  test('a platform-wide REDUCE_ONLY is shown in place of an account’s halt', async ({ page }) => {
    await haltedAccounts(page);
    await platformState(page, 'REDUCE_ONLY');
    await page.goto('/trader/positions');

    await expect(page.getByText('Trading reduce-only platform-wide')).toBeVisible();
    // One restriction is shown, never both.
    await expect(page.getByText(/Account halted:/)).toHaveCount(0);
  });

  test('a platform-wide HALTED says trading is halted', async ({ page }) => {
    await platformState(page, 'HALTED');
    await page.goto('/trader/positions');
    await expect(page.getByText('Trading halted platform-wide')).toBeVisible();
  });
});
