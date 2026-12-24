import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie } from '../helpers/auth';
import { configRowMenu } from '../helpers/configEdit';
import { expectFocusOnMarkedTrigger, openMarkedRowMenu } from '../helpers/rowMenu';
import { toast } from '../helpers/toast';
import { CONFIG_KEY_STUB_ROWS, listKeysStubBody, setConfigStubBody } from '../fixtures';

// Feature 219: typing never remounts the form's fields; key by key, since `.fill()` would hide a remount.
// In a sheet (feature 391) focus starts in the value field and returns to the row's menu on close.
const ROW = CONFIG_KEY_STUB_ROWS.tradingState;
const FQN = `platform.${ROW.key}`;

async function openEdit(page: Page) {
  await page.route('**/xstockstrat.config.v1.ConfigService/ListKeys', (route) =>
    route.fulfill({ contentType: 'application/json', body: listKeysStubBody([ROW]) }),
  );
  await addAdminCookie(page);
  await page.goto('/config-ui/platform?env=staging');
  await openMarkedRowMenu(configRowMenu(page, FQN));
  await page.getByRole('menuitem', { name: 'Edit' }).click();
  const sheet = page.getByRole('dialog', { name: `Edit ${FQN}` });
  await expect(sheet.getByLabel('Value')).toBeVisible();
  return sheet;
}

test.describe('Config-ui edit form focus stability (feature 219)', () => {
  test('AC-10: typing a reason keeps focus in the reason field', async ({ page }) => {
    const sheet = await openEdit(page);
    const value = sheet.getByLabel('Value');
    const reason = sheet.getByLabel('Reason for this change');
    await expect(value).toHaveValue(ROW.currentValue);

    await reason.click();
    await reason.pressSequentially('halting for maintenance');

    await expect(reason).toBeFocused();
    await expect(reason).toHaveValue('halting for maintenance');
    await expect(value).toHaveValue(ROW.currentValue);
  });

  test('AC-11: typing a value keeps focus and the same input element', async ({ page }) => {
    const sheet = await openEdit(page);
    const value = sheet.getByLabel('Value');
    await value.fill('');
    await value.evaluate((el) => el.setAttribute('data-probe', '1'));
    const probe = page.locator('[data-probe="1"]');

    for (const char of 'halted') {
      await page.keyboard.press(char);
      await expect(probe).toBeFocused();
    }
    await expect(probe).toHaveValue('halted');
  });

  test('the sheet opens on the value field, and Cancel returns focus to the row menu', async ({
    page,
  }) => {
    const sheet = await openEdit(page);
    await expect(sheet.getByLabel('Value')).toBeFocused();

    await sheet.getByRole('button', { name: 'Cancel' }).click();
    await expect(sheet).toBeHidden();
    await expectFocusOnMarkedTrigger(page);
  });

  test('a save returns focus to the row menu', async ({ page }) => {
    await page.route('**/xstockstrat.config.v1.ConfigService/SetConfig', (route) =>
      route.fulfill({ contentType: 'application/json', body: setConfigStubBody() }),
    );
    const sheet = await openEdit(page);
    await sheet.getByLabel('Value').fill('HALTED');
    await sheet.getByLabel('Reason for this change').fill('maintenance');
    await sheet.getByRole('button', { name: 'Save' }).click();

    await expect(sheet).toBeHidden();
    await expect(toast(page, `${FQN} saved`)).toBeVisible();
    await expectFocusOnMarkedTrigger(page);
  });
});
