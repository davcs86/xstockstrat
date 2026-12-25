import { expect, type Locator, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { toast } from '../helpers/toast';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_IBKR,
  BROKER_ACCOUNT_LIVE,
  BROKER_ACCOUNT_NEW,
  IBKR_TEST_CREDENTIALS_INPUT,
} from '../fixtures';

/**
 * The header's account selector and the broker-account forms. Registering an account and replacing its keys
 * are form pages opened in sheets (`/trader/accounts/new`, `/trader/accounts/[id]/credentials`); both hold
 * secrets, so neither may ever put a typed value in an address (feature 391 @AC-32).
 */

const TRADING = '**/xstockstrat.trading.v1.TradingService/';

async function routeAccounts(page: Page, accounts: object[]) {
  await page.route(`${TRADING}ListBrokerAccounts`, (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify({ accounts }) }),
  );
}

/** Captures each request body of `method` and answers with `response`. */
async function captureRpc(page: Page, method: string, response: object) {
  const bodies: { credentialsJson?: string; displayName?: string; brokerType?: string }[] = [];
  await page.route(TRADING + method, async (route) => {
    bodies.push(route.request().postDataJSON());
    await route.fulfill({ contentType: 'application/json', body: JSON.stringify(response) });
  });
  return bodies;
}

async function openAddAccount(page: Page): Promise<Locator> {
  await page.goto('/trader/accounts');
  // The list is read by the browser: once it shows, the link opens a sheet, not a page.
  await expect(page.getByRole('list', { name: 'Registered accounts' })).toBeVisible();
  await page.getByRole('link', { name: 'Add account' }).click();
  const sheet = page.getByRole('dialog', { name: 'Add account' });
  await expect(sheet).toBeVisible();
  await expect(page).toHaveURL('/trader/accounts/new');
  return sheet;
}

async function openEditKeys(page: Page, account: { id: string; displayName: string }) {
  await page.goto('/trader/accounts');
  await page
    .getByTestId(`account-row-${account.id}`)
    .getByRole('button', { name: `Actions for ${account.displayName}` })
    .click();
  await page.getByRole('menuitem', { name: 'Edit keys' }).click();
  const sheet = page.getByRole('dialog', { name: `Edit ${account.displayName} keys` });
  await expect(sheet).toBeVisible();
  return sheet;
}

test.describe('Account selector', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  test('the selector is in the header and holds the first active account', async ({ page }) => {
    await page.goto('/trader');
    await expect(
      page.locator('[data-slot="app-shell-header"]').getByRole('combobox', { name: 'Account' }),
    ).toHaveValue(BROKER_ACCOUNT_ALPACA.id);
  });

  test('@AC-12 @AC-62 each account carries its own mode, in the selector and in the list', async ({
    page,
  }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_LIVE]);
    await page.goto('/trader/accounts');
    const header = page.locator('[data-slot="app-shell-header"]');
    const selector = header.getByRole('combobox', { name: 'Account' });
    await expect(selector.getByRole('option')).toHaveText([
      'Select account',
      /Alpaca Paper · Alpaca · Paper$/,
      /Alpaca live · Alpaca · Live$/,
    ]);
    const badge = header.getByText(/^(Paper|Live)$/);
    await expect(badge).toHaveText('Paper');
    await selector.selectOption(BROKER_ACCOUNT_LIVE.id);
    await expect(badge).toHaveText('Live');

    const row = (id: string) => page.getByTestId(`account-row-${id}`);
    await expect(row(BROKER_ACCOUNT_ALPACA.id).getByText('Paper', { exact: true })).toBeVisible();
    await expect(row(BROKER_ACCOUNT_LIVE.id).getByText('Live', { exact: true })).toBeVisible();
    await expect(page.getByText(/Environment mode/)).toHaveCount(0);
  });

  test('at 390 px the header still shows the selected account’s mode', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await routeAccounts(page, [BROKER_ACCOUNT_LIVE]);
    await page.goto('/trader');
    await expect(
      page.locator('[data-slot="app-shell-header"]').getByText('Live', { exact: true }),
    ).toBeInViewport({ ratio: 1 });
  });

  test('the ticket’s button is disabled while no account is selected', async ({ page }) => {
    await routeAccounts(page, []);
    await page.goto('/trader');
    await expect(page.getByText('Select an account in the header to load orders.')).toBeVisible();
    await page.getByRole('link', { name: 'Place order' }).click();
    const sheet = page.getByRole('dialog', { name: 'Place order' });
    await expect(sheet.getByText('Select an account above to place an order.')).toBeVisible();
    await expect(sheet.getByRole('button', { name: /^BUY/ })).toBeDisabled();
  });

  test('the ticket’s button is enabled once an account is selected', async ({ page }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    await page.goto('/trader');
    await expect(page.getByTestId('order-book-table').getByRole('table')).toBeVisible();
    await page.getByRole('link', { name: 'Place order' }).click();
    await expect(
      page.getByRole('dialog', { name: 'Place order' }).getByRole('button', { name: /^BUY/ }),
    ).toBeEnabled();
  });

  test('the gear leads to the broker accounts page', async ({ page }) => {
    await page.goto('/trader');
    await page.getByRole('link', { name: 'Manage accounts' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Broker Accounts' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Add account' })).toBeVisible();
  });
});

test.describe('Broker accounts', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  test('the list filters by name, broker, state and credential status', async ({ page }) => {
    await routeAccounts(page, [
      BROKER_ACCOUNT_ALPACA,
      { ...BROKER_ACCOUNT_IBKR, isActive: false, credentialStatus: 2 }, // INVALID
    ]);
    await page.goto('/trader/accounts');
    const alpaca = page.getByTestId(`account-row-${BROKER_ACCOUNT_ALPACA.id}`);
    const ibkr = page.getByTestId(`account-row-${BROKER_ACCOUNT_IBKR.id}`);
    await expect(alpaca).toContainText(BROKER_ACCOUNT_ALPACA.id);
    // A deregistered account says so in words, and has no actions.
    await expect(ibkr.getByText('Disabled')).toBeVisible();
    await expect(ibkr.getByRole('button')).toHaveCount(0);

    await page.getByLabel('Broker').selectOption({ label: 'IBKR' });
    await expect(alpaca).toHaveCount(0);
    await expect(page.getByText('(1 of 2)')).toBeVisible();
    await page.getByLabel('State').selectOption({ label: 'Active' });
    await expect(page.getByText('No accounts match the current filters.')).toBeVisible();
    await page.getByRole('button', { name: 'Clear filters' }).click();
    await expect(alpaca).toBeVisible();

    await page.getByLabel('Status').selectOption({ label: 'Invalid' });
    await expect(alpaca).toHaveCount(0);
    await expect(ibkr.getByText('Keys invalid')).toBeVisible();
    await page.getByRole('button', { name: 'Clear filters' }).click();
    await page.getByLabel('Search by name…').fill('alp');
    await expect(ibkr).toHaveCount(0);
    await expect(alpaca).toBeVisible();
  });

  test('with no account the page says so', async ({ page }) => {
    await routeAccounts(page, []);
    await page.goto('/trader/accounts');
    await expect(page.getByText('No accounts registered.')).toBeVisible();
  });

  test('Add account registers it, closes the sheet and selects the new account', async ({
    page,
  }) => {
    let registered = false;
    await page.route(`${TRADING}ListBrokerAccounts`, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          accounts: registered
            ? [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_NEW]
            : [BROKER_ACCOUNT_ALPACA],
        }),
      }),
    );
    const bodies: Record<string, unknown>[] = [];
    await page.route(`${TRADING}RegisterBrokerAccount`, async (route) => {
      bodies.push(route.request().postDataJSON());
      registered = true;
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ account: BROKER_ACCOUNT_NEW }),
      });
    });
    const sheet = await openAddAccount(page);
    await expect(
      sheet.getByText('Credentials are validated against the broker on save.'),
    ).toBeVisible();
    await sheet.getByLabel('Display name').fill('Test Account');
    await sheet.getByRole('radio', { name: 'Paper' }).check();
    await sheet.getByLabel('API Key').fill('test-key-123');
    await sheet.getByLabel('API Secret').fill('test-secret-456');
    await sheet.getByRole('button', { name: 'Add Account' }).click();

    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Account added')).toBeVisible();
    await expect(page).toHaveURL('/trader/accounts');
    expect(bodies).toHaveLength(1);
    expect(bodies[0]).toMatchObject({
      displayName: 'Test Account',
      brokerType: 'BROKER_TYPE_ALPACA',
      tradingMode: 'TRADING_MODE_PAPER',
    });
    expect(JSON.parse(String(bodies[0].credentialsJson))).toEqual({
      api_key: 'test-key-123',
      api_secret: 'test-secret-456',
    });
    // The deprecated flag is never sent: the mode says it.
    expect(bodies[0]).not.toHaveProperty('isPaper');
    await expect(page.getByTestId(`account-row-${BROKER_ACCOUNT_NEW.id}`)).toBeVisible();
    await expect(page.getByRole('combobox', { name: 'Account' })).toHaveValue(
      BROKER_ACCOUNT_NEW.id,
    );
  });

  test('an empty Add account form is not sent and names what is missing', async ({ page }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    const bodies = await captureRpc(page, 'RegisterBrokerAccount', { account: BROKER_ACCOUNT_NEW });
    const sheet = await openAddAccount(page);
    await sheet.getByRole('button', { name: 'Add Account' }).click();
    await expect(sheet.getByText('Display name is required')).toBeVisible();
    await expect(sheet.getByText('Choose paper or live')).toBeVisible();
    await expect(sheet.getByText('This field is required')).toHaveCount(2);
    expect(bodies).toHaveLength(0);
  });

  test('a registration the broker refuses keeps the sheet and what was typed', async ({ page }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    await page.route(`${TRADING}RegisterBrokerAccount`, (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'invalid_argument', message: 'broker rejected the keys' }),
      }),
    );
    const sheet = await openAddAccount(page);
    await sheet.getByLabel('Display name').fill('Test Account');
    await sheet.getByRole('radio', { name: 'Paper' }).check();
    await sheet.getByLabel('API Key').fill('test-key-123');
    await sheet.getByLabel('API Secret').fill('test-secret-456');
    await sheet.getByRole('button', { name: 'Add Account' }).click();
    await expect(sheet.getByRole('alert')).toContainText("Couldn't save. broker rejected the keys");
    await expect(sheet.getByLabel('Display name')).toHaveValue('Test Account');
  });

  test('Edit keys opens the keys form in a sheet with nothing filled in; Cancel closes it (feature 121, FR-3)', async ({
    page,
  }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    await page.goto('/trader/accounts');
    await expect(page.getByLabel('API Key')).toHaveCount(0);
    const sheet = await openEditKeys(page, BROKER_ACCOUNT_ALPACA);
    await expect(page).toHaveURL(`/trader/accounts/${BROKER_ACCOUNT_ALPACA.id}/credentials`);
    await expect(sheet.getByLabel('API Key')).toHaveValue('');
    await expect(
      sheet.getByText('Enter new Alpaca secrets to replace the stored ones.'),
    ).toBeVisible();

    await sheet.getByRole('button', { name: 'Cancel' }).click();
    await expect(sheet).toBeHidden();
    await expect(page).toHaveURL('/trader/accounts');
  });

  test('Save keys sends the new keys and closes the sheet (feature 122, FR-3)', async ({
    page,
  }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    const bodies = await captureRpc(page, 'UpdateBrokerAccountCredentials', {
      account: BROKER_ACCOUNT_ALPACA,
    });
    const sheet = await openEditKeys(page, BROKER_ACCOUNT_ALPACA);
    await sheet.getByLabel('API Key').fill('test-key-123');
    await sheet.getByLabel('API Secret').fill('test-secret-456');
    await sheet.getByRole('button', { name: 'Save keys' }).click();

    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Keys saved')).toBeVisible();
    expect(bodies).toHaveLength(1);
    expect(bodies[0]).toMatchObject({ accountId: BROKER_ACCOUNT_ALPACA.id });
    expect(JSON.parse(bodies[0].credentialsJson ?? '')).toEqual({
      api_key: 'test-key-123',
      api_secret: 'test-secret-456',
    });
  });

  test('the keys form of an account that is not the person’s says so', async ({ page }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    await page.goto('/trader/accounts/no-such-account/credentials');
    await expect(page.getByRole('alert').filter({ hasText: 'Account not found' })).toBeVisible();
    await expect(page.locator('input[type="password"]')).toHaveCount(0);
  });

  // Feature 249 (AC-7, the UI half): the IBKR form collects all seven OAuth credential values.
  const IBKR_INPUTS: [label: string, field: keyof typeof IBKR_TEST_CREDENTIALS_INPUT][] = [
    ['Consumer Key', 'consumerKey'],
    ['Access Token', 'accessToken'],
    ['Access Token Secret', 'accessTokenSecret'],
    ['IBKR Account ID', 'ibkrAccountId'],
    ['Signature key (PEM)', 'signatureKey'],
    ['Encryption key (PEM)', 'encryptionKey'],
    ['DH prime (PEM)', 'dhPrime'],
  ];
  const IBKR_CREDENTIALS_JSON = {
    consumer_key: IBKR_TEST_CREDENTIALS_INPUT.consumerKey,
    access_token: IBKR_TEST_CREDENTIALS_INPUT.accessToken,
    access_token_secret: IBKR_TEST_CREDENTIALS_INPUT.accessTokenSecret,
    ibkr_account_id: IBKR_TEST_CREDENTIALS_INPUT.ibkrAccountId,
    signature_key: IBKR_TEST_CREDENTIALS_INPUT.signatureKey,
    encryption_key: IBKR_TEST_CREDENTIALS_INPUT.encryptionKey,
    dh_prime: IBKR_TEST_CREDENTIALS_INPUT.dhPrime,
  };

  async function openIbkrAddForm(page: Page) {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    const bodies = await captureRpc(page, 'RegisterBrokerAccount', { account: BROKER_ACCOUNT_NEW });
    const sheet = await openAddAccount(page);
    await sheet.getByLabel('Display name').fill('IBKR Test');
    await sheet.getByLabel('Broker').selectOption({ label: 'IBKR' });
    await sheet.getByRole('radio', { name: 'Paper' }).check();
    return { sheet, bodies };
  }

  async function fillIbkrInputs(sheet: Locator, skip?: string) {
    for (const [label, field] of IBKR_INPUTS) {
      if (label !== skip) {
        await sheet.getByLabel(label, { exact: true }).fill(IBKR_TEST_CREDENTIALS_INPUT[field]);
      }
    }
  }

  test('@AC-7 IBKR register posts all seven credential fields', async ({ page }) => {
    const { sheet, bodies } = await openIbkrAddForm(page);
    await fillIbkrInputs(sheet);
    await sheet.getByRole('button', { name: 'Add Account' }).click();

    await expect(sheet).toBeHidden();
    expect(bodies).toHaveLength(1);
    // Exact equality pins the seven-key shape and the PEM newlines.
    expect(JSON.parse(bodies[0].credentialsJson ?? '')).toEqual(IBKR_CREDENTIALS_JSON);
  });

  test('@AC-7 IBKR register is not sent while a key field is empty, and the field says so', async ({
    page,
  }) => {
    const { sheet, bodies } = await openIbkrAddForm(page);
    await fillIbkrInputs(sheet, 'Encryption key (PEM)');
    await sheet.getByRole('button', { name: 'Add Account' }).click();

    const encryptionKey = sheet.getByLabel('Encryption key (PEM)', { exact: true });
    await expect(encryptionKey).toHaveAttribute('aria-invalid', 'true');
    await expect(encryptionKey).toHaveAccessibleDescription('This field is required');
    await expect(sheet.getByText('This field is required')).toHaveCount(1);
    await expect(sheet).toBeVisible();
    expect(bodies).toHaveLength(0);
  });

  test('IBKR Edit keys never shows stored values', async ({ page }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_IBKR]);
    const bodies = await captureRpc(page, 'UpdateBrokerAccountCredentials', {
      account: BROKER_ACCOUNT_IBKR,
    });
    const sheet = await openEditKeys(page, BROKER_ACCOUNT_IBKR);
    await expect(sheet.getByText('Rotating requires all seven values')).toBeVisible();
    for (const [label] of IBKR_INPUTS) {
      await expect(sheet.getByLabel(label, { exact: true })).toHaveValue('');
    }

    await fillIbkrInputs(sheet);
    await sheet.getByRole('button', { name: 'Save keys' }).click();
    await expect(sheet).toBeHidden();
    expect(bodies).toHaveLength(1);
    expect(JSON.parse(bodies[0].credentialsJson ?? '')).toEqual(IBKR_CREDENTIALS_JSON);
  });

  test('choosing Offline shows no credential input, and another broker’s keys are not carried over', async ({
    page,
  }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    const bodies = await captureRpc(page, 'RegisterBrokerAccount', { account: BROKER_ACCOUNT_NEW });
    const sheet = await openAddAccount(page);
    await sheet.getByLabel('API Key').fill('left-behind');
    await sheet.getByLabel('Broker').selectOption({ label: 'Offline' });

    await expect(sheet.getByLabel('Display name')).toBeVisible();
    await expect(sheet.locator('input[type="password"], textarea')).toHaveCount(0);
    await sheet.getByLabel('Display name').fill('Paper notebook');
    await sheet.getByRole('radio', { name: 'Paper' }).check();
    await sheet.getByRole('button', { name: 'Add Account' }).click();
    await expect(sheet).toBeHidden();
    expect(bodies[0]).toMatchObject({ brokerType: 'BROKER_TYPE_OFFLINE' });
    expect(bodies[0].credentialsJson ?? '').toBe('');

    await page.getByRole('link', { name: 'Add account' }).click();
    await expect(sheet.getByLabel('API Key')).toHaveValue('');
  });
});

test.describe('@AC-32 a broker key is never put in an address', () => {
  const SECRET = 'PK123';

  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
  });

  test('/trader/accounts/new, as its own page: Enter sends the key in a request body only', async ({
    page,
  }) => {
    const urls: string[] = [];
    page.on('request', (request) => urls.push(request.url()));
    const bodies = await captureRpc(page, 'RegisterBrokerAccount', { account: BROKER_ACCOUNT_NEW });
    await page.goto('/trader/accounts/new');
    await expect(page.getByRole('heading', { level: 1, name: 'Add account' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Add Account' })).toBeEnabled();
    await page.getByLabel('Display name').fill('Test Account');
    await page.getByRole('radio', { name: 'Paper' }).check();
    await page.getByLabel('API Secret').fill('test-secret-456');
    await page.getByLabel('API Key').fill(SECRET);
    await page.getByLabel('API Key').press('Enter');

    await expect(toast(page, 'Account added')).toBeVisible();
    await expect(page).toHaveURL('/trader/accounts');
    expect(JSON.parse(bodies[0].credentialsJson ?? '').api_key).toBe(SECRET);
    expect(urls.filter((url) => url.includes(SECRET))).toEqual([]);
  });

  for (const path of [
    '/trader/accounts/new',
    `/trader/accounts/${BROKER_ACCOUNT_ALPACA.id}/credentials`,
  ]) {
    test(`${path} before the page’s scripts have run: Enter sends nothing`, async ({ page }) => {
      // The scripts never arrive, so the page stays as the server drew it.
      await page.route('**/_app/**/*.js', (route) => route.abort());
      const urls: string[] = [];
      page.on('request', (request) => urls.push(request.url()));
      await page.goto(path);

      const form = page.locator('form[method="POST"]');
      if (path.endsWith('/new')) {
        await expect(form.getByRole('button', { name: 'Add Account' })).toBeDisabled();
        await form.getByLabel('API Key').fill(SECRET);
        await form.getByLabel('API Key').press('Enter');
      } else {
        // The keys form needs the account, which only the browser reads: no field is drawn yet.
        await expect(page.getByText('Loading account…')).toBeVisible();
        await expect(page.locator('input[type="password"]')).toHaveCount(0);
      }
      await expect(page).toHaveURL(path);
      expect(urls.filter((url) => url.includes(SECRET))).toEqual([]);
      expect(urls.filter((url) => url.includes('TradingService'))).toEqual([]);
    });
  }
});
