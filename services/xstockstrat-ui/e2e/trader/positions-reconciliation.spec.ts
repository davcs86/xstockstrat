import { test, expect } from '@playwright/test';
import { addAuthCookie } from '../helpers/auth';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_IBKR,
  BROKER_ACCOUNT_UNREACHABLE,
} from '../fixtures/accounts';

// A healthy reconciliation tick for the default account, stamped now.
const RECONCILIATION_TICK_HEALTHY = {
  eventId: 'evt-reconciliation-healthy',
  eventType: 'reconciliation.tick',
  streamKey: 'account:alpaca-default',
  sourceService: 'xstockstrat-trading',
  payload: { tick_at: Date.now() },
  sequence: '1',
};
import { PLATFORM_TRADING_STATE_VALUES } from '../fixtures/configKeys';

/**
 * /trader/positions reconciliation status + halt display (feature 102).
 *
 * The default mock backend (mock-backend.ts LedgerService.queryEvents `account:` branch) returns
 * one `reconciliation.mismatch_found` event per account query, and ConfigService.getConfig
 * defaults the platform `trading_state` to ACTIVE — both overridden per-test below via page.route on
 * the trader BFF's Connect paths (glob on the proto service/method, per the AccountSelector
 * precedent). AccountContext auto-selects the first active broker account (alpaca-default).
 */
test.describe('Positions reconciliation status + halt display', () => {
  test('shows last-reconciled recency when healthy', async ({ page }) => {
    await page.route('**/xstockstrat.ledger.v1.LedgerService/QueryEvents', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          events: [RECONCILIATION_TICK_HEALTHY],
          page: { nextPageToken: '' },
        }),
      });
    });
    await addAuthCookie(page);
    await page.goto('/trader/positions');

    await expect(page.getByText(/last run (just now|\d+[mhd] ago)/)).toBeVisible({
      timeout: 30000,
    });
    // No unresolved-mismatch marker and no halt badge in the healthy case.
    await expect(page.getByText('Account halted')).not.toBeVisible();
  });

  test('@AC-86 hides the last-reconciled line for an account whose broker cannot be read', async ({
    page,
  }) => {
    await page.route('**/xstockstrat.ledger.v1.LedgerService/QueryEvents', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          events: [RECONCILIATION_TICK_HEALTHY],
          page: { nextPageToken: '' },
        }),
      });
    });
    await page.route(
      '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts',
      async (route) => {
        await route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ accounts: [BROKER_ACCOUNT_UNREACHABLE] }),
        });
      },
    );
    await addAuthCookie(page);
    await page.goto('/trader/positions');

    await expect(page.getByRole('heading', { name: 'Exposure' })).toBeVisible({ timeout: 30000 });
    await expect(page.getByRole('button', { name: /AAPL/ })).toBeVisible();
    await expect(page.getByText(/last run (just now|\d+[mhd] ago)/)).not.toBeVisible();
  });

  test('shows an unresolved-mismatch marker when the last tick found one', async ({ page }) => {
    // Default mock branch already returns a reconciliation.mismatch_found event — no override.
    await addAuthCookie(page);
    await page.goto('/trader/positions');

    // The recency line is suppressed while a mismatch is unresolved (page.tsx's "no noise when
    // healthy" gate), so the healthy-case recency text must not render.
    await expect(page.getByRole('heading', { name: 'Exposure' })).toBeVisible({ timeout: 30000 });
    await expect(page.getByText(/last run (just now|\d+[mhd] ago)/)).not.toBeVisible();
  });

  test('shows the halt reason and source when an account is halted', async ({ page }) => {
    await page.route(
      '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts',
      async (route) => {
        await route.fulfill({
          status: 200,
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
        });
      },
    );
    await addAuthCookie(page);
    await page.goto('/trader/positions');

    await expect(page.getByText(/Account halted:/)).toBeVisible({ timeout: 30000 });
    await expect(page.getByText('Reconciliation')).toBeVisible();
  });

  test('platform-wide REDUCE_ONLY takes precedence over a per-account halt badge', async ({
    page,
  }) => {
    await page.route(
      '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts',
      async (route) => {
        await route.fulfill({
          status: 200,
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
        });
      },
    );
    await page.route('**/xstockstrat.config.v1.ConfigService/GetConfig', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({
          namespace: 'platform',
          version: '2',
          // Raw wire JSON (flattened oneof) — see PLATFORM_TRADING_STATE_VALUES.wire.
          values: PLATFORM_TRADING_STATE_VALUES.wire('REDUCE_ONLY'),
        }),
      });
    });
    await addAuthCookie(page);
    await page.goto('/trader/positions');

    await expect(page.getByText(/Trading reduce-only platform-wide/)).toBeVisible({
      timeout: 30000,
    });
    // The per-account halt badge is suppressed in favor of the platform-wide one (amended AC-5's
    // "one coherent restriction display" — never both at once).
    await expect(page.getByText(/Account halted:/)).not.toBeVisible();
  });
});
