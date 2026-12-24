import { expect, type Locator, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';
import { configRow, configRowMenu, openConfigEdit } from '../helpers/configEdit';
import {
  CONFIG_KEY_STUB_ROWS,
  TEST_USER_ID,
  listKeysStubBody,
  setConfigStubBody,
} from '../fixtures';

/** Feature 325: the namespace page's Edit action is gated on the session's admin bit (AC-1). */
const LIST_KEYS = '**/xstockstrat.config.v1.ConfigService/ListKeys';
const SET_CONFIG = '**/xstockstrat.config.v1.ConfigService/SetConfig';
const AUTH_ME = '**/api/auth/me';
const { tradingState } = CONFIG_KEY_STUB_ROWS;
const FQN = `platform.${tradingState.key}`;
const SELF_SERVICE = /Per-user config is self-service/;
const ANY_ROW_MENU = { name: /^Actions for/ };

async function openPlatformNamespace(
  page: Page,
  { user, env = 'staging' }: { user?: string; env?: 'staging' | 'production' } = {},
) {
  await page.route(LIST_KEYS, (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: listKeysStubBody([tradingState, CONFIG_KEY_STUB_ROWS.example]),
    }),
  );
  await page.goto(`/config-ui/platform?env=${env}${user ? `&user=${user}` : ''}`);
  return configRow(page, FQN);
}

async function failAuthMe(page: Page) {
  await page.route(AUTH_ME, (route) =>
    route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"boom"}' }),
  );
}

/** Holds `/api/auth/me` until the returned function is called. */
async function holdAuthMe(page: Page): Promise<() => void> {
  let release!: () => void;
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(AUTH_ME, async (route) => {
    await held;
    await route.continue();
  });
  return release;
}

async function editAndSave(page: Page): Promise<Locator> {
  const sheet = await openConfigEdit(page, FQN);
  await sheet.getByLabel('Value').fill('HALTED');
  await sheet.getByLabel('Reason for this change').fill('maintenance');
  await sheet.getByRole('button', { name: 'Save' }).click();
  return sheet;
}

test.describe('Config-ui namespace editor admin gate (feature 325)', () => {
  test('@AC-1 a settled non-admin sees no row menu and one read-only notice', async ({ page }) => {
    await addAuthCookie(page);
    const row = await openPlatformNamespace(page);

    await expect(
      row.getByRole('cell', { name: tradingState.currentValue, exact: true }),
    ).toBeVisible();
    await expect(page.getByText('Admin only: read-only view')).toHaveCount(1);
    await expect(page.getByText('Admin only: read-only view')).toBeVisible();
    await expect(page.getByRole('button', ANY_ROW_MENU)).toHaveCount(0);
  });

  test('a settled non-admin who opens the edit address gets the notice, not the form', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.route(LIST_KEYS, (route) =>
      route.fulfill({ contentType: 'application/json', body: listKeysStubBody([tradingState]) }),
    );
    await page.goto(`/config-ui/platform/${tradingState.key}/edit?env=staging`);

    await expect(page.getByRole('heading', { level: 1, name: `Edit ${FQN}` })).toBeVisible();
    await expect(page.getByText('Admin only: read-only view')).toBeVisible();
    await expect(page.getByLabel('Value')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Save' })).toHaveCount(0);
  });

  test('the row menu is disabled until the admin bit settles', async ({ page }) => {
    const release = await holdAuthMe(page);
    await addAdminCookie(page);
    await openPlatformNamespace(page);

    const trigger = configRowMenu(page, FQN);
    await expect(trigger).toBeDisabled();
    release();
    await expect(trigger).toBeEnabled();
    const sheet = await openConfigEdit(page, FQN);
    await expect(sheet.getByLabel('Reason for this change')).toBeVisible();
  });

  test('an admin whose /api/auth/me fails keeps a working Edit (fail-open)', async ({ page }) => {
    await failAuthMe(page);
    await page.route(SET_CONFIG, (route) =>
      route.fulfill({ contentType: 'application/json', body: setConfigStubBody() }),
    );
    await addAdminCookie(page);
    await openPlatformNamespace(page);

    await expect(configRowMenu(page, FQN)).toBeEnabled();
    const sheet = await editAndSave(page);
    await expect(sheet).toBeHidden();
    await expect(page.getByText('Admin only')).toHaveCount(0);
  });

  test('a non-admin whose /api/auth/me fails gets a legible BFF denial on save', async ({
    page,
  }) => {
    await failAuthMe(page);
    await addAuthCookie(page);
    await openPlatformNamespace(page);

    const sheet = await editAndSave(page);
    await expect(sheet.getByRole('alert')).toContainText("Couldn't save. Admin scope required");
    await expect(sheet.getByLabel('Value')).toHaveValue('HALTED');
  });

  test('@AC-1 a non-admin in per-user scope sees only the read-only notice', async ({ page }) => {
    await addAuthCookie(page);
    await openPlatformNamespace(page, { user: TEST_USER_ID });

    await expect(page.getByText(`user:${TEST_USER_ID}`, { exact: true })).toBeVisible();
    await expect(page.getByText('Admin only: read-only view')).toBeVisible();
    await expect(page.getByRole('button', ANY_ROW_MENU)).toHaveCount(0);
    await expect(page.getByText(SELF_SERVICE)).toHaveCount(0);
  });

  test('@AC-2 an admin in per-user scope still sees the self-service paragraph', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await openPlatformNamespace(page, { user: TEST_USER_ID });

    await expect(page.getByText(`user:${TEST_USER_ID}`, { exact: true })).toBeVisible();
    await expect(configRowMenu(page, FQN)).toBeEnabled();
    await expect(page.getByText(SELF_SERVICE)).toBeVisible();
    await expect(page.getByText('Admin only')).toHaveCount(0);
  });

  test('@AC-3 the self-service paragraph is hidden while /api/auth/me is unresolved', async ({
    page,
  }) => {
    const release = await holdAuthMe(page);
    await addAdminCookie(page);
    await openPlatformNamespace(page, { user: TEST_USER_ID });

    await expect(page.getByText(`user:${TEST_USER_ID}`, { exact: true })).toBeVisible();
    await expect(configRowMenu(page, FQN)).toBeDisabled();
    await expect(page.getByText(SELF_SERVICE)).toHaveCount(0);
    release();
  });

  test('@AC-4 an admin on a non-native env does not see the self-service paragraph', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await openPlatformNamespace(page, { user: TEST_USER_ID, env: 'production' });

    await expect(page.getByText(`user:${TEST_USER_ID}`, { exact: true })).toBeVisible();
    await expect(page.getByText(/native environment is/i)).toBeVisible();
    await expect(configRowMenu(page, FQN)).toBeEnabled();
    await expect(page.getByText(SELF_SERVICE)).toHaveCount(0);
  });
});
