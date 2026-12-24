import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie } from '../helpers/auth';
import { openConfigEdit } from '../helpers/configEdit';

/**
 * The non-native-environment gate of the namespace page and its edit form (feature 115). The e2e server
 * runs with APPLICATION_ENV=development, so this deployment's native Config UI scope is 'staging'.
 */
test.describe('Config-ui non-native environment gate', () => {
  test("shows a note and keeps Save disabled when env is not this deployment's native scope", async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto('/config-ui/platform?env=production');

    await expect(page.getByText(/native environment is/i)).toBeVisible();

    const sheet = await openConfigEdit(page, 'platform.log_level');
    await expect(sheet.getByTestId('config-scope')).toHaveText('Production · global');
    await expect(sheet.getByText(/native environment is/i)).toBeVisible();
    await expect(sheet.getByLabel('Value')).toBeEditable();
    await expect(sheet.getByRole('button', { name: 'Save' })).toBeDisabled();
  });

  test('the native environment (staging) shows no note and Save is enabled', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto('/config-ui/platform?env=staging');

    await expect(page.getByText(/native environment is/i)).toHaveCount(0);

    const sheet = await openConfigEdit(page, 'platform.log_level');
    await expect(sheet.getByRole('button', { name: 'Save' })).toBeEnabled();
  });
});
