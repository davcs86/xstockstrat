import { expect, type Page, type Route } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';
import {
  BROKER_ACCOUNT_HALTED,
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_UNREACHABLE,
} from '../fixtures/accounts';
import {
  expectFocusOnMarkedTrigger,
  expectRowMenuSettled,
  openMarkedRowMenu,
} from '../helpers/rowMenu';

/**
 * Feature 179: the halt indicator and the admin-gated Resume on `/trader/accounts`.
 *
 * Resume calls the real BFF route (`resumeAccount: forwardAdmin`), then the mock backend, which always
 * succeeds: a PermissionDenied can only come from the BFF's gate (@AC-5). `ListBrokerAccounts` is stubbed per
 * test; `ResumeAccount` is not, so the real gate runs.
 */
const LIST = '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts';

const fulfillAccounts = (accounts: unknown[]) => (route: Route) =>
  route.fulfill({ contentType: 'application/json', body: JSON.stringify({ accounts }) });

const HALTED_ROW = `account-row-${BROKER_ACCOUNT_HALTED.id}`;
const HALTED_TRIGGER = `Actions for ${BROKER_ACCOUNT_HALTED.displayName}`;
const ALPACA_TRIGGER = `Actions for ${BROKER_ACCOUNT_ALPACA.displayName}`;

test.describe('Account halt indicator + admin Resume', () => {
  test('@AC-1 a halted account shows the indicator, the reason and the source', async ({
    page,
  }) => {
    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_HALTED, BROKER_ACCOUNT_ALPACA]));
    await addAdminCookie(page);
    await page.goto('/trader/accounts');

    const row = page.getByTestId(HALTED_ROW);
    await expect(row.getByText('Halted', { exact: true })).toBeVisible();
    await expect(row.getByText('bracket flatten failed')).toBeVisible();
    await expect(row.getByText('Bracket protection')).toBeVisible();
  });

  test('@AC-2 Resume is offered for the halted account only', async ({ page }) => {
    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_HALTED, BROKER_ACCOUNT_ALPACA]));
    await addAdminCookie(page);
    await page.goto('/trader/accounts');

    await page.getByRole('button', { name: HALTED_TRIGGER }).click();
    await expect(page.getByRole('menuitem', { name: 'Resume' })).toBeVisible();
    await page.keyboard.press('Escape');

    await page.getByRole('button', { name: ALPACA_TRIGGER }).click();
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Resume' })).toHaveCount(0);
  });

  test('@AC-3 confirming Resume clears the halt in place, with no reload', async ({ page }) => {
    let resumed = false;
    await page.route(LIST, (route) =>
      fulfillAccounts([
        resumed ? { ...BROKER_ACCOUNT_HALTED, halted: false } : BROKER_ACCOUNT_HALTED,
      ])(route),
    );
    await addAdminCookie(page);
    await page.goto('/trader/accounts');

    const row = page.getByTestId(HALTED_ROW);
    await expect(row.getByText('Halted', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: HALTED_TRIGGER }).click();
    await page.getByRole('menuitem', { name: 'Resume' }).click();
    // The list read after the resume must see the cleared account.
    resumed = true;
    await page.getByRole('alertdialog').getByRole('button', { name: 'Confirm' }).click();

    await expect(row.getByText('Halted', { exact: true })).toHaveCount(0);
    await page.getByRole('button', { name: HALTED_TRIGGER }).click();
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Resume' })).toHaveCount(0);
  });

  test('@AC-4 a resume of an account that is not halted is a harmless 200', async ({ page }) => {
    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_ALPACA]));
    await addAdminCookie(page);
    await page.goto('/trader/accounts');
    await expect(page.getByTestId(`account-row-${BROKER_ACCOUNT_ALPACA.id}`)).toBeVisible();

    const status = await page.evaluate(() =>
      fetch('/trader/api/xstockstrat.trading.v1.TradingService/ResumeAccount', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ accountId: 'alpaca-default' }),
      }).then((r) => r.status),
    );
    expect(status).toBe(200);
  });

  test('@AC-5 a non-admin is offered no Resume, and the route answers 403', async ({ page }) => {
    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_HALTED]));
    await addAuthCookie(page);
    await page.goto('/trader/accounts');

    await expect(page.getByTestId(HALTED_ROW)).toBeVisible();
    await page.getByRole('button', { name: HALTED_TRIGGER }).click();
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Resume' })).toHaveCount(0);
    await page.keyboard.press('Escape');

    // The BFF's gate refuses, though the backend would accept.
    const status = await page.evaluate(() =>
      fetch('/trader/api/xstockstrat.trading.v1.TradingService/ResumeAccount', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ accountId: 'halted-001' }),
      }).then((r) => r.status),
    );
    expect(status).toBe(403);
  });

  test('@AC-6 Resume asks first, with the halt reason, before any request is sent', async ({
    page,
  }) => {
    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_HALTED]));
    let resumeRequests = 0;
    page.on('request', (r) => {
      if (r.url().includes('/TradingService/ResumeAccount')) resumeRequests += 1;
    });
    await addAdminCookie(page);
    await page.goto('/trader/accounts');

    const row = page.getByTestId(HALTED_ROW);
    await expect(row.getByText('Halted', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: HALTED_TRIGGER }).click();
    await page.getByRole('menuitem', { name: 'Resume' }).click();

    const dialog = page.getByRole('alertdialog', { name: 'Resume account' });
    await expect(dialog).toContainText('Halt reason: bracket flatten failed');
    await expect(dialog).toContainText('re-enables order placement');
    expect(resumeRequests).toBe(0);

    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(row.getByText('Halted', { exact: true })).toBeVisible();
    expect(resumeRequests).toBe(0);
  });

  test('a list read that started before a resume does not undo it', async ({ page }) => {
    await page.clock.install();
    let reads = 0;
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    await page.route(LIST, async (route) => {
      const read = ++reads;
      // The first is the page's; the second is the poll's, answered after the resume, still with the old row.
      if (read === 2) await held;
      await fulfillAccounts([
        read > 2 ? { ...BROKER_ACCOUNT_HALTED, halted: false } : BROKER_ACCOUNT_HALTED,
      ])(route).catch(() => {});
    });
    await addAdminCookie(page);
    await page.goto('/trader/accounts');
    const halted = page.getByTestId(HALTED_ROW).getByText('Halted', { exact: true });
    await expect(halted).toBeVisible();
    await page.clock.fastForward(31_000);
    await expect.poll(() => reads).toBe(2);

    await page.getByRole('button', { name: HALTED_TRIGGER }).click();
    await page.getByRole('menuitem', { name: 'Resume' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Confirm' }).click();
    await expect(halted).toHaveCount(0);
    release();
    await expect.poll(() => reads).toBeGreaterThan(2);
    await expect(halted).toHaveCount(0);
  });

  test('@AC-85 an account whose broker cannot be reached says so and offers no Resume', async ({
    page,
  }) => {
    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_UNREACHABLE]));
    await addAdminCookie(page);
    await page.goto('/trader/accounts');
    const row = page.getByTestId(`account-row-${BROKER_ACCOUNT_UNREACHABLE.id}`);
    await expect(row.getByText('Broker unreachable')).toBeVisible();
    const header = page.locator('[data-slot="app-shell-header"]');
    await expect(
      header.getByRole('option', { name: /Alpaca Paper .* · Broker unreachable$/ }),
    ).toBeAttached();
    await expect(header.getByText('Broker unreachable', { exact: true })).toBeVisible();
    await expect(page.getByTestId('account-issue')).toBeVisible();
    await page.getByRole('button', { name: ALPACA_TRIGGER }).click();
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Resume' })).toHaveCount(0);
  });

  test('@AC-86 the Exposure page does not call an unreachable account reconciled', async ({
    page,
  }) => {
    await page.route('**/xstockstrat.ledger.v1.LedgerService/QueryEvents', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          events: [
            {
              eventId: 'evt-tick',
              eventType: 'reconciliation.tick',
              streamKey: `account:${BROKER_ACCOUNT_ALPACA.id}`,
              payload: { tick_at: Date.now() },
              sequence: '1',
            },
          ],
        }),
      }),
    );
    await addAdminCookie(page);
    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_ALPACA]));
    await page.goto('/trader/positions');
    await expect(page.getByText(/last run/)).toBeVisible();

    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_UNREACHABLE]));
    const answered = page.waitForResponse((response) => response.url().endsWith('/QueryEvents'));
    await page.goto('/trader/positions');
    await answered;
    await expect(page.getByRole('row', { name: /AAPL/ })).toBeVisible();
    await expect(page.getByText(/last run/)).toHaveCount(0);
  });

  test('a resume the service fails is told above the list', async ({ page }) => {
    await page.route(LIST, fulfillAccounts([BROKER_ACCOUNT_HALTED]));
    await page.route('**/xstockstrat.trading.v1.TradingService/ResumeAccount', (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'failed_precondition', message: 'bracket still open' }),
      }),
    );
    await addAdminCookie(page);
    await page.goto('/trader/accounts');
    await page.getByRole('button', { name: HALTED_TRIGGER }).click();
    await page.getByRole('menuitem', { name: 'Resume' }).click();
    await page.getByRole('alertdialog').getByRole('button', { name: 'Confirm' }).click();
    await expect(page.getByRole('main').getByRole('alert')).toContainText('bracket still open');
    await expect(page.getByTestId(HALTED_ROW).getByText('Halted', { exact: true })).toBeVisible();
  });
});

test.describe('Row menu confirm flow (feature 350)', () => {
  const dialogButton = (page: Page, name: string) =>
    page.getByRole('alertdialog').getByRole('button', { name, exact: true });

  async function openAccounts(page: Page, accounts: unknown[]) {
    await page.route(LIST, fulfillAccounts(accounts));
    await addAdminCookie(page);
    await page.goto('/trader/accounts');
    await expect(page.getByRole('button', { name: ALPACA_TRIGGER })).toBeVisible();
  }

  async function expectOtherRowMenuOpensOnOneClick(page: Page) {
    await page.getByRole('button', { name: ALPACA_TRIGGER }).click();
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeVisible();
  }

  test('@AC-1 choosing Resume closes the row menu and shows the question', async ({ page }) => {
    await openAccounts(page, [BROKER_ACCOUNT_HALTED, BROKER_ACCOUNT_ALPACA]);
    await page.getByRole('button', { name: HALTED_TRIGGER }).click();
    await page.getByRole('menuitem', { name: 'Resume' }).click();

    await expect(page.getByRole('alertdialog', { name: 'Resume account' })).toBeVisible();
    await expect(page.locator('[role="menu"]')).toHaveCount(0);
  });

  test('@AC-2 @AC-3 dismissing Resume leaves the page usable and focus on the trigger', async ({
    page,
  }) => {
    await openAccounts(page, [BROKER_ACCOUNT_HALTED, BROKER_ACCOUNT_ALPACA]);
    await openMarkedRowMenu(page.getByRole('button', { name: HALTED_TRIGGER }));
    await page.getByRole('menuitem', { name: 'Resume' }).click();
    await dialogButton(page, 'Cancel').click();

    await expectRowMenuSettled(page);
    await expectFocusOnMarkedTrigger(page);
    await expectOtherRowMenuOpensOnOneClick(page);
  });

  test('@AC-2 @AC-3 confirming Resume leaves the page usable and focus on the trigger', async ({
    page,
  }) => {
    let resumed = false;
    await page.route(LIST, (route) =>
      fulfillAccounts([
        resumed ? { ...BROKER_ACCOUNT_HALTED, halted: false } : BROKER_ACCOUNT_HALTED,
        BROKER_ACCOUNT_ALPACA,
      ])(route),
    );
    await addAdminCookie(page);
    await page.goto('/trader/accounts');
    const row = page.getByTestId(HALTED_ROW);
    await expect(row.getByText('Halted', { exact: true })).toBeVisible();

    await openMarkedRowMenu(page.getByRole('button', { name: HALTED_TRIGGER }));
    await page.getByRole('menuitem', { name: 'Resume' }).click();
    resumed = true;
    await dialogButton(page, 'Confirm').click();

    await expect(row.getByText('Halted', { exact: true })).toHaveCount(0);
    await expectRowMenuSettled(page);
    await expectFocusOnMarkedTrigger(page);
    await expectOtherRowMenuOpensOnOneClick(page);
  });

  test('@AC-4 confirming Remove moves focus to the main content when the trigger disappears', async ({
    page,
  }) => {
    let removed = false;
    const bodies: unknown[] = [];
    await page.route(LIST, (route) =>
      fulfillAccounts([
        removed ? { ...BROKER_ACCOUNT_ALPACA, isActive: false } : BROKER_ACCOUNT_ALPACA,
      ])(route),
    );
    page.on('request', (request) => {
      if (request.url().endsWith('/DeregisterBrokerAccount')) bodies.push(request.postDataJSON());
    });
    await addAdminCookie(page);
    await page.goto('/trader/accounts');
    const trigger = page.getByRole('button', { name: ALPACA_TRIGGER });
    await trigger.click();
    await page.getByRole('menuitem', { name: 'Remove' }).click();
    await expect(page.getByRole('alertdialog', { name: 'Deregister account' })).toContainText(
      'In-flight orders will complete but no new orders can be placed.',
    );
    removed = true;
    await dialogButton(page, 'Confirm').click();

    // Its row stays, marked, with no actions; nothing is left over the page.
    await expect(trigger).toHaveCount(0);
    await expect(
      page.getByTestId(`account-row-${BROKER_ACCOUNT_ALPACA.id}`).getByText('Disabled'),
    ).toBeVisible();
    expect(bodies).toEqual([{ accountId: BROKER_ACCOUNT_ALPACA.id }]);
    await expectRowMenuSettled(page);
    // The removed account was the selected one, and no other is active.
    await expect(page.getByRole('combobox', { name: 'Account' })).toHaveValue('');
    await expect(page.getByRole('main')).toBeFocused();
    // Tab then reaches the first control inside main: the shell's header row stands in it.
    await page.keyboard.press('Tab');
    await expect(page.getByRole('combobox', { name: 'Account' })).toBeFocused();
  });

  test('@AC-6 dismissing Remove closes the menu and the page answers the first click', async ({
    page,
  }) => {
    await openAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    await page.getByRole('button', { name: ALPACA_TRIGGER }).click();
    await page.getByRole('menuitem', { name: 'Remove' }).click();
    await dialogButton(page, 'Cancel').click();

    await expectRowMenuSettled(page);
    await page.getByRole('link', { name: 'Add account' }).click();
    await expect(page.getByRole('dialog', { name: 'Add account' })).toBeVisible();
  });

  test('@AC-10 keyboard: the question opens with focus on Cancel and keeps it', async ({
    page,
  }) => {
    await openAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    await page.getByRole('button', { name: ALPACA_TRIGGER }).focus();
    await page.keyboard.press('Enter');
    await expect(page.getByRole('menuitem', { name: 'Edit keys' })).toBeFocused();
    await page.keyboard.press('End');
    await expect(page.getByRole('menuitem', { name: 'Remove' })).toBeFocused();
    await page.keyboard.press('Enter');

    const dialog = page.getByRole('alertdialog', { name: 'Deregister account' });
    const cancel = dialog.getByRole('button', { name: 'Cancel', exact: true });
    await expect(cancel).toBeFocused();
    await expect(page.locator('[role="menu"]')).toHaveCount(0);
    // The closing menu must not take the focus back from the question.
    await page.waitForTimeout(300);
    await expect(cancel).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
    await expect(page.getByRole('button', { name: ALPACA_TRIGGER })).toBeFocused();
  });
});
