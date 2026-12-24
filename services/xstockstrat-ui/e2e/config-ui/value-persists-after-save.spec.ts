import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie } from '../helpers/auth';
import { configRow, configRowMenu, openConfigEdit } from '../helpers/configEdit';
import { toast } from '../helpers/toast';
import { setConfigStubBody } from '../fixtures';

const PLATFORM_NAMESPACE_PAGE = '/config-ui/platform?env=staging';

// The Value column and the form's prefill read the row's live `currentValue` (what SetConfig writes),
// never the seed `defaultValue` (CONFIG-2), so a save is shown.
test.describe('config-ui — a saved value replaces the displayed value (not the seed default)', () => {
  // platform.trading_state, not platform.log_level: other specs write log_level on the shared mock.
  test('editing platform.trading_state shows the new value after Save, not the old one', async ({
    page,
  }) => {
    const fqn = 'platform.trading_state';
    await addAdminCookie(page);
    await page.goto(PLATFORM_NAMESPACE_PAGE);

    const row = configRow(page, fqn);
    await expect(row.getByRole('cell', { name: 'ACTIVE', exact: true })).toBeVisible();

    const sheet = await openConfigEdit(page, fqn);
    await sheet.getByLabel('Value').fill('REDUCE_ONLY');
    await sheet.getByLabel('Reason for this change').fill('e2e: verify save reflects');
    const respPromise = page.waitForResponse(
      (r) => r.url().includes('/SetConfig') && r.status() === 200,
    );
    await sheet.getByRole('button', { name: 'Save' }).click();
    await respPromise;

    await expect(sheet).toBeHidden();
    await expect(toast(page, `${fqn} saved`)).toBeVisible();
    await expect(configRowMenu(page, fqn)).toBeVisible();
    await expect(row.getByRole('cell', { name: 'REDUCE_ONLY', exact: true })).toBeVisible();
    await expect(row.getByRole('cell', { name: 'ACTIVE', exact: true })).toHaveCount(0);

    // Editing again starts from the saved value, not from the default.
    const again = await openConfigEdit(page, fqn);
    await expect(again.getByLabel('Value')).toHaveValue('REDUCE_ONLY');
  });

  test('a saved value survives a full page reload (the backend is the source of truth)', async ({
    page,
  }) => {
    const fqn = 'platform.maintenance_mode';
    await addAdminCookie(page);
    await page.goto(PLATFORM_NAMESPACE_PAGE);

    await expect(
      configRow(page, fqn).getByRole('cell', { name: 'false', exact: true }),
    ).toBeVisible();

    const sheet = await openConfigEdit(page, fqn);
    await sheet.getByLabel('Value').fill('true');
    const respPromise = page.waitForResponse(
      (r) => r.url().includes('/SetConfig') && r.status() === 200,
    );
    await sheet.getByRole('button', { name: 'Save' }).click();
    await respPromise;
    await expect(sheet).toBeHidden();

    await page.reload();
    await expect(
      configRow(page, fqn).getByRole('cell', { name: 'true', exact: true }),
    ).toBeVisible();
  });

  test('a form reopened while the list is still being read again starts from what was saved', async ({
    page,
  }) => {
    const fqn = 'platform.example';
    const row = (currentValue: string) => ({
      keys: [{ key: 'example', currentValue, environment: 'ENVIRONMENT_STAGING' }],
    });
    let stored = 'before';
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    let lists = 0;
    await page.route('**/xstockstrat.config.v1.ConfigService/ListKeys', async (route) => {
      // The read after the save is slow.
      if (++lists > 1 && stored === 'after') await held;
      await route.fulfill({ json: row(stored) });
    });
    await page.route('**/xstockstrat.config.v1.ConfigService/SetConfig', (route) => {
      stored = 'after';
      return route.fulfill({ contentType: 'application/json', body: setConfigStubBody() });
    });
    await addAdminCookie(page);
    await page.goto(PLATFORM_NAMESPACE_PAGE);

    const sheet = await openConfigEdit(page, fqn);
    await sheet.getByLabel('Value').fill('after');
    await sheet.getByRole('button', { name: 'Save' }).click();
    await expect(sheet).toBeHidden();

    // The list still shows the old value; the form waits for the new one rather than offer the old.
    await configRowMenu(page, fqn).click();
    await page.getByRole('menuitem', { name: 'Edit' }).click();
    await expect(sheet).toBeVisible();
    await expect(sheet.getByLabel('Value')).toHaveCount(0);
    release();
    await expect(sheet.getByLabel('Value')).toHaveValue('after');
    await expect(sheet.getByLabel('Value')).toBeFocused();
  });
});
