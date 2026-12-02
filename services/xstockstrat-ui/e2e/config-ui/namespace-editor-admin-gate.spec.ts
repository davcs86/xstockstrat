import { test, expect, type Page } from '@playwright/test';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';
import {
  CONFIG_KEY_STUB_ROWS,
  TEST_USER_ID,
  listKeysStubBody,
  setConfigStubBody,
} from '../fixtures';

/** Feature 325 — the namespace editor's Edit action is gated on the session's admin bit (AC-1). */
const LIST_KEYS = '**/xstockstrat.config.v1.ConfigService/ListKeys';
const SET_CONFIG = '**/xstockstrat.config.v1.ConfigService/SetConfig';
const AUTH_ME = '**/api/auth/me';
const { tradingState } = CONFIG_KEY_STUB_ROWS;
const SELF_SERVICE = /Per-user config is self-service/;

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
  return page.locator('tr', { hasText: tradingState.key });
}

async function failAuthMe(page: Page) {
  await page.route(AUTH_ME, (route) =>
    route.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"boom"}' }),
  );
}

async function editAndSave(page: Page, row: ReturnType<Page['locator']>) {
  await row.getByRole('button', { name: 'Actions' }).click();
  await page.getByRole('menuitem', { name: 'Edit' }).click();
  await row.locator('input').first().fill('HALTED');
  await row.getByPlaceholder('Reason for this change').fill('maintenance');
  await row.getByRole('button', { name: 'Save' }).click();
}

test.describe('Config-ui namespace editor admin gate (feature 325)', () => {
  test('@AC-1 a settled non-admin sees no Actions menu and one read-only notice', async ({
    page,
  }) => {
    await addAuthCookie(page);
    const row = await openPlatformNamespace(page);

    await expect(
      row.getByRole('cell', { name: tradingState.currentValue, exact: true }),
    ).toBeVisible();
    await expect(page.getByText('Admin only: read-only view')).toHaveCount(1);
    await expect(page.getByText('Admin only: read-only view')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Actions' })).toHaveCount(0);
    await expect(page.getByText('Save error')).toHaveCount(0);
  });

  test('the Actions trigger is disabled until the admin bit settles', async ({ page }) => {
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route(AUTH_ME, async (route) => {
      await held;
      await route.continue();
    });
    await addAdminCookie(page);
    const row = await openPlatformNamespace(page);

    const trigger = row.getByRole('button', { name: 'Actions' });
    await expect(trigger).toBeDisabled();
    release();
    await expect(trigger).toBeEnabled();
    await trigger.click();
    await page.getByRole('menuitem', { name: 'Edit' }).click();
    await expect(row.getByPlaceholder('Reason for this change')).toBeVisible();
  });

  test('an admin whose /api/auth/me fails keeps a working Edit (fail-open)', async ({ page }) => {
    await failAuthMe(page);
    await page.route(SET_CONFIG, (route) =>
      route.fulfill({ contentType: 'application/json', body: setConfigStubBody() }),
    );
    await addAdminCookie(page);
    const row = await openPlatformNamespace(page);

    await expect(row.getByRole('button', { name: 'Actions' })).toBeEnabled();
    await editAndSave(page, row);
    await expect(row.getByPlaceholder('Reason for this change')).toHaveCount(0);
    await expect(page.getByText('Admin only')).toHaveCount(0);
  });

  test('a non-admin whose /api/auth/me fails gets a legible BFF denial on save', async ({
    page,
  }) => {
    await failAuthMe(page);
    await addAuthCookie(page);
    const row = await openPlatformNamespace(page);

    await editAndSave(page, row);
    await expect(page.getByText('Save error: Admin scope required')).toBeVisible();
  });

  test('@AC-1 a non-admin in per-user scope sees only the read-only notice', async ({ page }) => {
    await addAuthCookie(page);
    await openPlatformNamespace(page, { user: TEST_USER_ID });

    await expect(page.getByText(`user:${TEST_USER_ID}`, { exact: true })).toBeVisible();
    await expect(page.getByText('Admin only: read-only view')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Actions' })).toHaveCount(0);
    await expect(page.getByText(SELF_SERVICE)).toHaveCount(0);
  });

  test('@AC-2 an admin in per-user scope still sees the self-service paragraph', async ({
    page,
  }) => {
    await addAdminCookie(page);
    const row = await openPlatformNamespace(page, { user: TEST_USER_ID });

    await expect(page.getByText(`user:${TEST_USER_ID}`, { exact: true })).toBeVisible();
    await expect(row.getByRole('button', { name: 'Actions' })).toBeEnabled();
    await expect(page.getByText(SELF_SERVICE)).toBeVisible();
    await expect(page.getByText('Admin only')).toHaveCount(0);
  });

  test('@AC-3 the self-service paragraph is hidden while /api/auth/me is unresolved', async ({
    page,
  }) => {
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route(AUTH_ME, async (route) => {
      await held;
      await route.continue();
    });
    await addAdminCookie(page);
    const row = await openPlatformNamespace(page, { user: TEST_USER_ID });

    await expect(page.getByText(`user:${TEST_USER_ID}`, { exact: true })).toBeVisible();
    await expect(row.getByRole('button', { name: 'Actions' })).toBeDisabled();
    await expect(page.getByText(SELF_SERVICE)).toHaveCount(0);
    release();
  });

  test('@AC-4 an admin on a non-native env does not see the self-service paragraph', async ({
    page,
  }) => {
    await addAdminCookie(page);
    const row = await openPlatformNamespace(page, { user: TEST_USER_ID, env: 'production' });

    await expect(page.getByText(`user:${TEST_USER_ID}`, { exact: true })).toBeVisible();
    await expect(page.getByText(/native environment is/i)).toBeVisible();
    await expect(row.getByRole('button', { name: 'Actions' })).toBeEnabled();
    await expect(page.getByText(SELF_SERVICE)).toHaveCount(0);
  });
});
