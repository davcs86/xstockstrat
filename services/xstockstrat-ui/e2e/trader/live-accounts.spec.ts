import { expect, type Locator, type Page, type Route } from '@playwright/test';
import { test } from '../helpers/test';
import { addCookieWithRoles } from '../helpers/auth';
import { toast } from '../helpers/toast';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_LIVE,
  BROKER_ACCOUNT_LIVE_HALTED,
  BROKER_ACCOUNT_LIVE_INACTIVE,
  BROKER_ACCOUNT_OFFLINE_LIVE,
  BROKER_ACCOUNT_UNREACHABLE,
  ORDER_LIVE_WORKING,
  ORDER_OFFLINE_LIVE,
  POSITION_AAPL,
  POSITION_MSFT,
} from '../fixtures';

/**
 * Live accounts on the trader pages (feature 390): the question before real money moves, what the live switch
 * and the person's role turn off, and the pages while the selected account's mode is not known.
 *
 * Every answer is stubbed on the BFF's Connect paths; the mock backend keeps live trading off.
 */

const TRADING = '**/xstockstrat.trading.v1.TradingService/';
const PORTFOLIO = '**/xstockstrat.portfolio.v1.PortfolioService/';
const SWITCH_OFF = 'Live trading is not enabled on this deployment';
const CHECKING = 'Checking whether live trading is available…';
const ROLE = 'Your role cannot trade live accounts';
/** One poll of the accounts, and a little more. */
const POLL_MS = 31_000;

const answer = (body: unknown) => (route: Route) =>
  route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
const fail = (route: Route) =>
  route.fulfill({
    status: 500,
    contentType: 'application/json',
    body: JSON.stringify({ code: 'internal', message: 'boom' }),
  });
/** Never answered: the page stays in what it shows while it waits. */
const hold = () => new Promise<void>(() => {});

const routeAccounts = (page: Page, accounts: object[]) =>
  page.route(`${TRADING}ListBrokerAccounts`, answer({ accounts }));

async function setUp(
  page: Page,
  accounts: object[],
  { live = true, roles = ['trader'] }: { live?: boolean; roles?: string[] } = {},
) {
  await addCookieWithRoles(page, roles);
  await routeAccounts(page, accounts);
  await page.route(`${TRADING}GetTradingEnvironment`, answer({ liveTradingEnabled: live }));
}

/** The bodies of every call of one method, sent by any page of this test. */
function sentTo(page: Page, method: string): Record<string, unknown>[] {
  const bodies: Record<string, unknown>[] = [];
  page.on('request', (request) => {
    if (request.url().endsWith(`/${method}`)) bodies.push(request.postDataJSON());
  });
  return bodies;
}

async function openTicket(page: Page): Promise<Locator> {
  await page.goto('/trader');
  await expect(page.getByTestId('order-book-table').getByRole('table')).toBeVisible();
  await page.getByRole('link', { name: 'Place order' }).click();
  const sheet = page.getByRole('dialog', { name: 'Place order' });
  await expect(sheet).toBeVisible();
  return sheet;
}

const buy = (scope: Page | Locator) => scope.getByRole('button', { name: /BUY AAPL$/ });

async function fillTicket(scope: Page | Locator, qty = '3') {
  await scope.getByLabel('Symbol').fill('AAPL');
  await scope.getByLabel('Quantity').fill(qty);
}

const question = (page: Page) => page.getByRole('alertdialog', { name: 'Place live order?' });
const confirm = (page: Page) => question(page).getByRole('button', { name: 'Confirm' });

test.describe('The question before a live order', () => {
  test('it stands over the ticket’s sheet: Escape answers no and closes only the question', async ({
    page,
  }) => {
    await setUp(page, [BROKER_ACCOUNT_LIVE]);
    const sent = sentTo(page, 'PlaceOrder');
    const sheet = await openTicket(page);
    await fillTicket(sheet);
    await buy(sheet).click();
    await expect(question(page)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(question(page)).toBeHidden();
    await expect(sheet).toBeVisible();
    await expect(sheet.getByLabel('Quantity')).toHaveValue('3');
    await expect(buy(sheet)).toBeFocused();

    await buy(sheet).click();
    await expect(question(page)).toBeVisible();
    await page.mouse.click(5, 5);
    await expect(question(page)).toBeVisible();
    await question(page).getByRole('button', { name: 'Cancel' }).click();
    await expect(sheet).toBeVisible();
    await expect(sheet.getByLabel('Quantity')).toHaveValue('3');
    expect(sent).toHaveLength(0);
  });

  test('@AC-89 it shows what will be sent, and a double-clicked Confirm sends it once', async ({
    page,
  }) => {
    await setUp(page, [BROKER_ACCOUNT_LIVE]);
    const sent = sentTo(page, 'PlaceOrder');
    const sheet = await openTicket(page);
    await fillTicket(sheet);
    await buy(sheet).click();
    await expect(question(page).getByText('Live', { exact: true })).toBeVisible();
    for (const text of ['Alpaca live', 'Buy', 'AAPL', '3', 'Market']) {
      await expect(question(page).getByText(text, { exact: true })).toBeVisible();
    }
    expect(sent).toHaveLength(0);
    await confirm(page).dblclick();
    await expect(toast(page, 'Order placed: mock-order-001')).toBeVisible();
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({
      accountId: BROKER_ACCOUNT_LIVE.id,
      tradingMode: 'TRADING_MODE_LIVE',
      qty: 3,
    });
  });

  test('@AC-89 on a signal’s ticket a blank quantity is shown as auto-sized', async ({ page }) => {
    await setUp(page, [BROKER_ACCOUNT_LIVE]);
    await page.route(
      '**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities',
      answer({
        opportunities: [
          { symbol: 'AAPL', action: 'OPPORTUNITY_ACTION_ENTER', signalConfidence: 0.8 },
        ],
      }),
    );
    const sent = sentTo(page, 'PlaceOrder');
    await page.goto('/trader/orders/new?symbol=AAPL&from=symbol');
    await expect(page.getByText(/auto-size at 80%/)).toBeVisible();
    await buy(page).click();
    await expect(question(page).getByText('auto-sized quantity')).toBeVisible();
    await confirm(page).click();
    await expect.poll(() => sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({ tradingMode: 'TRADING_MODE_LIVE' });
    expect(sent[0].qty ?? 0).toBe(0);
  });

  test('@AC-90 Cancel sends nothing and keeps the ticket; so does the browser’s Back', async ({
    page,
  }) => {
    await setUp(page, [BROKER_ACCOUNT_LIVE]);
    const sent = sentTo(page, 'PlaceOrder');
    const sheet = await openTicket(page);
    await fillTicket(sheet);
    await buy(sheet).click();
    await question(page).getByRole('button', { name: 'Cancel' }).click();
    await expect(question(page)).toBeHidden();
    await expect(sheet.getByLabel('Quantity')).toHaveValue('3');

    await buy(sheet).click();
    await expect(question(page)).toBeVisible();
    await page.goBack();
    await expect(page).toHaveURL('/trader');
    await expect(question(page)).toBeHidden();
    await expect(sheet).toBeHidden();
    expect(sent).toHaveLength(0);
  });

  test('@AC-137 a failed live order sent again, after a second question, is the same order', async ({
    page,
  }) => {
    await setUp(page, [BROKER_ACCOUNT_LIVE]);
    const sent = sentTo(page, 'PlaceOrder');
    await page.route(`${TRADING}PlaceOrder`, fail);
    const sheet = await openTicket(page);
    await fillTicket(sheet);
    await buy(sheet).click();
    await confirm(page).click();
    await expect(sheet.getByRole('alert')).toBeVisible();
    await page.unroute(`${TRADING}PlaceOrder`);
    await buy(sheet).click();
    await confirm(page).click();
    await expect(toast(page, 'mock-order-001')).toBeVisible();
    expect(sent).toHaveLength(2);
    expect(sent[0].clientOrderId).toBeTruthy();
    expect(sent[1].clientOrderId).toBe(sent[0].clientOrderId);
  });

  test('a second submit while it is open neither asks again nor sends', async ({ page }) => {
    await setUp(page, [BROKER_ACCOUNT_LIVE]);
    const sent = sentTo(page, 'PlaceOrder');
    await page.goto('/trader/orders/new');
    await fillTicket(page);
    await buy(page).click();
    await expect(question(page)).toBeVisible();
    await page.evaluate(() =>
      document.querySelector<HTMLFormElement>('main form')!.requestSubmit(),
    );
    await expect(page.locator('[role="alertdialog"]')).toHaveCount(1);
    expect(sent).toHaveLength(0);
    await confirm(page).click();
    await expect(toast(page, 'mock-order-001')).toBeVisible();
    expect(sent).toHaveLength(1);
  });

  test('whether it asks is decided when the ticket is submitted, by the account then selected', async ({
    page,
  }) => {
    await setUp(page, [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_OFFLINE_LIVE]);
    const sent = sentTo(page, 'PlaceOrder');
    await page.goto('/trader/orders/new');
    const selector = page.getByRole('combobox', { name: 'Account' });
    await selector.selectOption(BROKER_ACCOUNT_OFFLINE_LIVE.id);
    await selector.selectOption(BROKER_ACCOUNT_LIVE.id);
    await fillTicket(page);
    await buy(page).click();
    await question(page).getByRole('button', { name: 'Cancel' }).click();
    await expect(question(page)).toBeHidden();

    await selector.selectOption(BROKER_ACCOUNT_OFFLINE_LIVE.id);
    await page.getByRole('button', { name: 'Record BUY AAPL' }).click();
    await expect(toast(page, 'Order recorded: mock-order-001')).toBeVisible();
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({
      accountId: BROKER_ACCOUNT_OFFLINE_LIVE.id,
      tradingMode: 'TRADING_MODE_LIVE',
    });
  });
});

test.describe('The ticket of an account that is gone', () => {
  test('@AC-92 it cannot be sent once the selected account has left the list', async ({ page }) => {
    await page.clock.install();
    await setUp(page, [BROKER_ACCOUNT_ALPACA]);
    const sent = sentTo(page, 'PlaceOrder');
    await page.goto('/trader/orders/new');
    await fillTicket(page);
    await expect(buy(page)).toBeEnabled();
    await routeAccounts(page, []);
    await page.clock.fastForward(POLL_MS);
    await expect(page.getByText('Select an account above to place an order.')).toBeVisible();
    await expect(buy(page)).toBeDisabled();
    await page.getByLabel('Quantity').press('Enter');
    expect(sent).toHaveLength(0);
  });

  test('@AC-139 it cannot be sent once the selected account is disabled, and says so', async ({
    page,
  }) => {
    await page.clock.install();
    await setUp(page, [{ ...BROKER_ACCOUNT_LIVE_INACTIVE, isActive: true }]);
    await page.goto('/trader/orders/new');
    await fillTicket(page);
    await expect(buy(page)).toBeEnabled();
    await routeAccounts(page, [BROKER_ACCOUNT_LIVE_INACTIVE]);
    await page.clock.fastForward(POLL_MS);
    await expect(page.getByText('Old live is disabled. Select another account.')).toBeVisible();
    await expect(buy(page)).toBeDisabled();
  });
});

test.describe('Registering an account', () => {
  const radio = (page: Page, name: string) => page.getByRole('radio', { name, exact: true });

  test('@AC-11 paper or live must be chosen, and the choice is sent', async ({ page }) => {
    await setUp(page, [BROKER_ACCOUNT_ALPACA]);
    const sent = sentTo(page, 'RegisterBrokerAccount');
    await page.goto('/trader/accounts/new');
    const group = page.getByRole('group', { name: 'Trading mode' });
    await expect(group.getByRole('radio')).toHaveCount(2);
    await expect(radio(page, 'Paper')).not.toBeChecked();
    await expect(radio(page, 'Live')).not.toBeChecked();
    await expect(radio(page, 'Live')).toBeEnabled();
    await page.getByLabel('Display name').fill('Alpaca live');
    await page.getByLabel('API Key').fill('test-key');
    await page.getByLabel('API Secret').fill('test-secret');
    await page.getByRole('button', { name: 'Add Account' }).click();
    await expect(group.getByText('Choose paper or live')).toBeVisible();
    expect(sent).toHaveLength(0);

    await radio(page, 'Live').check();
    await page.getByRole('button', { name: 'Add Account' }).click();
    await expect(toast(page, 'Account added')).toBeVisible();
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({ tradingMode: 'TRADING_MODE_LIVE' });
  });

  test('@AC-94 while the switch cannot be read Live is off, and a paper order still goes out', async ({
    page,
  }) => {
    await setUp(page, [BROKER_ACCOUNT_ALPACA]);
    await page.route(`${TRADING}GetTradingEnvironment`, hold);
    await page.goto('/trader/accounts/new');
    await expect(page.getByText(CHECKING)).toBeVisible();
    await expect(radio(page, 'Live')).toBeDisabled();
    await expect(radio(page, 'Paper')).toBeEnabled();

    await page.route(`${TRADING}GetTradingEnvironment`, fail);
    await page.goto('/trader/accounts/new');
    await expect(page.getByText(SWITCH_OFF)).toBeVisible();
    await expect(radio(page, 'Live')).toBeDisabled();

    const sent = sentTo(page, 'PlaceOrder');
    await page.goto('/trader/orders/new');
    await fillTicket(page);
    await buy(page).click();
    await expect(toast(page, 'mock-order-001')).toBeVisible();
    expect(sent).toHaveLength(1);
  });
});

/** Opens a row's menu, reads which of its actions are on, and closes it. */
async function rowActions(page: Page, trigger: Locator): Promise<Record<string, boolean>> {
  await trigger.click();
  const items = page.getByRole('menuitem');
  await expect(items.first()).toBeVisible();
  const actions: Record<string, boolean> = {};
  for (const item of await items.all()) {
    actions[(await item.innerText()).trim()] = await item.isEnabled();
  }
  await page.keyboard.press('Escape');
  await expect(page.locator('[role="menu"]')).toHaveCount(0);
  return actions;
}

const accountActions = (page: Page, account: { displayName: string }) =>
  rowActions(page, page.getByRole('button', { name: `Actions for ${account.displayName}` }));
const accountRow = (page: Page, account: { id: string }) =>
  page.getByTestId(`account-row-${account.id}`);

const routeOrders = async (page: Page) => {
  const orders = [ORDER_LIVE_WORKING, ORDER_OFFLINE_LIVE];
  await page.route(`${TRADING}ListOrders`, answer({ orders }));
  await page.route(`${TRADING}GetOrder`, (route) => {
    const { orderId } = route.request().postDataJSON();
    return answer(orders.find((order) => order.orderId === orderId))(route);
  });
};

test.describe('What the live switch and the role turn off', () => {
  const ACCOUNTS = [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_LIVE_HALTED, BROKER_ACCOUNT_OFFLINE_LIVE];

  test('@AC-93 with live trading off a live account can be read, canceled and removed only', async ({
    page,
  }) => {
    await setUp(page, ACCOUNTS, { live: false, roles: ['admin'] });
    await routeOrders(page);
    await page.goto('/trader/accounts');
    await expect(accountRow(page, BROKER_ACCOUNT_LIVE).getByText(SWITCH_OFF)).toBeVisible();
    await expect(accountRow(page, BROKER_ACCOUNT_LIVE_HALTED).getByText(SWITCH_OFF)).toBeVisible();
    // Nothing of an offline account needs the switch.
    await expect(accountRow(page, BROKER_ACCOUNT_OFFLINE_LIVE).getByText(SWITCH_OFF)).toHaveCount(
      0,
    );
    expect(await accountActions(page, BROKER_ACCOUNT_LIVE)).toEqual({
      'Edit keys': false,
      Remove: true,
    });
    expect(await accountActions(page, BROKER_ACCOUNT_LIVE_HALTED)).toEqual({
      'Edit keys': false,
      Resume: false,
      Remove: true,
    });

    await page.goto('/trader/accounts/new');
    await expect(page.getByRole('radio', { name: 'Live' })).toBeDisabled();
    await expect(page.getByText(SWITCH_OFF)).toBeVisible();

    await page.goto(`/trader/accounts/${BROKER_ACCOUNT_LIVE.id}/credentials`);
    await expect(page.getByText(SWITCH_OFF)).toBeVisible();
    await expect(page.getByRole('button', { name: 'Save keys' })).toBeDisabled();

    await page.goto('/trader/orders/new');
    await fillTicket(page);
    await expect(page.getByText(SWITCH_OFF)).toBeVisible();
    await expect(buy(page)).toBeDisabled();
  });

  test('@AC-93 with live trading off a broker order can be canceled, an offline live record cannot be changed', async ({
    page,
  }) => {
    await setUp(page, ACCOUNTS, { live: false });
    await routeOrders(page);
    await page.goto('/trader/orders');
    await expect(page.getByTestId(`order-row-${ORDER_LIVE_WORKING.orderId}`)).toBeVisible();
    await expect(page.getByText(SWITCH_OFF)).toHaveCount(1);
    const orderActions = (orderId: string) =>
      rowActions(page, page.getByTestId(`actions-${orderId}`));
    expect(await orderActions(ORDER_LIVE_WORKING.orderId)).toEqual({ Edit: true, Cancel: true });
    expect(await orderActions(ORDER_OFFLINE_LIVE.orderId)).toEqual({ Edit: true, Cancel: false });

    await page.goto(`/trader/orders/${ORDER_OFFLINE_LIVE.orderId}`);
    await expect(page.getByRole('button', { name: 'Confirm fill' })).toBeDisabled();
    await expect(page.getByText(SWITCH_OFF)).toBeVisible();
    await page.goto(`/trader/orders/${ORDER_OFFLINE_LIVE.orderId}/confirm`);
    await expect(page.getByText(SWITCH_OFF)).toBeVisible();
    await expect(page.locator('main form button[type="submit"]')).toBeDisabled();
  });

  test('with the switch on, what needs no role is on before the session is read', async ({
    page,
  }) => {
    await setUp(page, ACCOUNTS, { roles: ['admin'] });
    await routeOrders(page);
    await page.route('**/api/auth/me', hold);
    await page.goto('/trader/accounts/new');
    await expect(page.getByText(CHECKING)).toBeVisible();
    await page.goto(`/trader/orders/${ORDER_OFFLINE_LIVE.orderId}`);
    await expect(page.getByRole('link', { name: 'Confirm fill' })).toBeVisible();
    await expect(page.getByText(CHECKING)).toHaveCount(0);
  });

  for (const session of ['a viewer', 'a session that cannot be read'] as const) {
    test(`@AC-119 ${session} is told the role cannot trade live, and may still cancel and remove`, async ({
      page,
    }) => {
      await setUp(page, [BROKER_ACCOUNT_LIVE], {
        roles: [session === 'a viewer' ? 'viewer' : 'trader'],
      });
      if (session !== 'a viewer') {
        await page.route('**/api/auth/me', (route) => route.fulfill({ status: 500 }));
      }
      await routeOrders(page);
      const role = page.getByText(ROLE);

      await page.goto('/trader/accounts/new');
      await expect(role).toBeVisible();
      await expect(page.getByRole('radio', { name: 'Live' })).toBeDisabled();

      await page.goto('/trader/accounts');
      await expect(accountRow(page, BROKER_ACCOUNT_LIVE).getByText(ROLE)).toBeVisible();
      expect(await accountActions(page, BROKER_ACCOUNT_LIVE)).toEqual({
        'Edit keys': false,
        Remove: true,
      });

      await page.goto('/trader/orders/new');
      await fillTicket(page);
      await expect(role).toBeVisible();
      await expect(buy(page)).toBeDisabled();

      await page.goto(`/trader/orders/${ORDER_LIVE_WORKING.orderId}/edit`);
      await expect(role).toBeVisible();
      await expect(page.getByRole('button', { name: 'Save changes' })).toBeDisabled();
      await page.goto(`/trader/orders/${ORDER_LIVE_WORKING.orderId}`);
      await expect(page.getByRole('button', { name: 'Cancel order' })).toBeEnabled();
    });
  }
});

test.describe('The rows of the selected account', () => {
  test('@AC-61 a live account’s orders and positions are read in its own mode', async ({
    page,
  }) => {
    await setUp(page, [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_ALPACA]);
    const orderReads = sentTo(page, 'ListOrders');
    const positionReads = sentTo(page, 'ListPositions');
    await routeOrders(page);
    await page.route(`${PORTFOLIO}ListPositions`, (route) => {
      const live = route.request().postDataJSON().tradingMode === 'TRADING_MODE_LIVE';
      return answer({
        positions: live
          ? [{ ...POSITION_AAPL, accountId: BROKER_ACCOUNT_LIVE.id, tradingMode: 2 }]
          : [POSITION_MSFT],
      })(route);
    });
    await page.goto('/trader/orders');
    await expect(
      page.getByTestId(`order-row-${ORDER_LIVE_WORKING.orderId}`).getByText('AAPL'),
    ).toBeVisible();
    await page.goto('/trader/positions');
    const row = page.getByRole('row', { name: /AAPL/ });
    await expect(row.getByRole('cell', { name: '10', exact: true })).toBeVisible();
    await expect(page.getByRole('row', { name: /MSFT/ })).toHaveCount(0);
    for (const reads of [orderReads, positionReads]) {
      expect(reads.length).toBeGreaterThan(0);
      for (const read of reads) {
        expect(read).toMatchObject({
          accountId: BROKER_ACCOUNT_LIVE.id,
          tradingMode: 'TRADING_MODE_LIVE',
        });
      }
    }
  });

  const PAGES = [
    { path: '/trader', what: 'orders' },
    { path: '/trader/orders', what: 'orders' },
    { path: '/trader/positions', what: 'positions' },
    { path: '/trader/portfolio', what: 'positions' },
    { path: '/trader/positions/AAPL', what: 'the position' },
  ];
  /** The reads that would mix paper and live money if they were sent with no mode. */
  const MODE_READS = ['ListOrders', 'ListPositions', 'GetPosition', 'GetPortfolio'];

  for (const { path, what } of PAGES) {
    test(`@AC-63 ${path} reads no rows while no account's mode is known`, async ({ page }) => {
      const reads = MODE_READS.map((method) => sentTo(page, method));
      const main = page.getByRole('main');
      await setUp(page, [{ ...BROKER_ACCOUNT_ALPACA, isActive: false }]);
      await page.goto(path);
      await expect(
        main.getByText(`Select an account in the header to load ${what}.`),
      ).toBeVisible();
      await expect(page.getByText(/^Loading/)).toHaveCount(0);
      if (path === '/trader/portfolio') {
        await expect(page.getByTestId('portfolio-group-paper')).toBeVisible();
      }

      await page.route(`${TRADING}ListBrokerAccounts`, fail);
      await page.goto(path);
      await expect(main.getByText('Failed to load accounts').first()).toBeVisible();
      await expect(page.getByText(/^Loading/)).toHaveCount(0);

      await page.route(`${TRADING}ListBrokerAccounts`, hold);
      await page.goto(path);
      await expect(main.getByText('Loading accounts…').first()).toBeVisible();
      expect(reads.flat()).toEqual([]);
    });
  }

  test('a detail sheet left open while its account goes says so in place of the fills', async ({
    page,
  }) => {
    await page.clock.install();
    await setUp(page, [BROKER_ACCOUNT_ALPACA]);
    await page.goto('/trader/positions');
    await page.getByRole('button', { name: 'Details for AAPL' }).click();
    const sheet = page.getByRole('dialog', { name: 'AAPL' });
    await expect(sheet).toBeVisible();
    await routeAccounts(page, []);
    await page.clock.fastForward(POLL_MS);
    await expect(sheet.getByText('Select an account in the header to load fills.')).toBeVisible();
  });

  test('a signal’s ticket with no account reads no portfolio and cannot be sent', async ({
    page,
  }) => {
    await setUp(page, []);
    const reads = sentTo(page, 'GetPortfolio');
    await page.goto('/trader/orders/new?symbol=AAPL&from=symbol');
    await expect(page.getByText('Select an account above to place an order.')).toBeVisible();
    await expect(buy(page)).toBeDisabled();
    expect(reads).toEqual([]);
  });

  test('the accounts and keys pages say whether the list is loading, failed or empty', async ({
    page,
  }) => {
    const keys = `/trader/accounts/${BROKER_ACCOUNT_ALPACA.id}/credentials`;
    const main = page.getByRole('main');
    await setUp(page, []);
    await page.goto('/trader/accounts');
    await expect(main.getByText('No accounts registered.')).toBeVisible();
    await page.goto(keys);
    await expect(main.getByRole('alert')).toContainText('Account not found');

    await page.route(`${TRADING}ListBrokerAccounts`, fail);
    for (const path of ['/trader/accounts', keys]) {
      await page.goto(path);
      await expect(main.getByRole('alert')).toContainText('Failed to load accounts');
      await expect(main.getByText('No accounts registered.')).toHaveCount(0);
    }

    await page.route(`${TRADING}ListBrokerAccounts`, hold);
    await page.goto('/trader/accounts');
    await expect(main.getByText('Loading accounts…')).toBeVisible();
    await page.goto(keys);
    await expect(main.getByText('Loading account…')).toBeVisible();
  });
});

test.describe('The accounts are read again while a page is open', () => {
  test('@AC-87 a broker that stops answering shows without a reload, and keeps the selection', async ({
    page,
  }) => {
    await page.clock.install();
    await setUp(page, [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_ALPACA]);
    await page.goto('/trader');
    const header = page.locator('[data-slot="app-shell-header"]');
    const selector = header.getByRole('combobox', { name: 'Account' });
    await selector.selectOption(BROKER_ACCOUNT_ALPACA.id);
    await expect(header.getByText('Broker unreachable', { exact: true })).toHaveCount(0);
    await page.evaluate(() => document.documentElement.setAttribute('data-same-page', ''));

    await routeAccounts(page, [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_UNREACHABLE]);
    await page.clock.fastForward(35_000);
    await expect(header.getByText('Broker unreachable', { exact: true })).toBeVisible();
    await expect(selector).toHaveValue(BROKER_ACCOUNT_ALPACA.id);
    await expect(page.locator('html[data-same-page]')).toBeAttached();
  });

  test('a list that failed stays failed while it is asked for again, then loads', async ({
    page,
  }) => {
    await page.clock.install();
    await setUp(page, []);
    await page.route(`${TRADING}ListBrokerAccounts`, fail);
    await page.goto('/trader/accounts');
    const main = page.getByRole('main');
    await expect(main.getByText('Failed to load accounts')).toBeVisible({ timeout: 10_000 });

    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    let asked = 0;
    await page.route(`${TRADING}ListBrokerAccounts`, async (route) => {
      asked += 1;
      await held;
      return answer({ accounts: [BROKER_ACCOUNT_ALPACA] })(route);
    });
    await page.clock.fastForward(POLL_MS);
    await expect.poll(() => asked).toBe(1);
    await expect(main.getByText('Failed to load accounts')).toBeVisible();
    await expect(page.getByText('Loading accounts…')).toHaveCount(0);
    release();
    await expect(accountRow(page, BROKER_ACCOUNT_ALPACA)).toBeVisible();
  });
});
