import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie } from '../helpers/auth';
import { configRow, openConfigEdit } from '../helpers/configEdit';
import { CONFIG_KEY_FIXTURES } from '../fixtures';

// Fixture rows carry relative keys (feature 296); the page composes the FQN from the open namespace.
const NOTIFY_NAMESPACE_PAGE = '/config-ui/notify?env=staging';
const PROVIDER = 'notify.fanout.email_provider';
const APP_KEY = 'notify.commsgun.app_key';

function seeded(key: string) {
  const row = CONFIG_KEY_FIXTURES.find((r) => r.key === key);
  if (!row) throw new Error(`CONFIG_KEY_FIXTURES has no ${key} row`);
  return row;
}

/**
 * Feature 338 (AC-16): the commsgun email provider is operated from config-ui's generic key editor.
 * The editor lists stored rows only, so these rows stand for what the seed migration writes.
 */
test.describe('config-ui — notify commsgun email provider keys', () => {
  test('lists the provider mode with its seeded value and masks the app key', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto(NOTIFY_NAMESPACE_PAGE);

    const provider = configRow(page, PROVIDER);
    await expect(provider).toBeVisible();
    await expect(
      provider.getByRole('cell', {
        name: seeded('fanout.email_provider').defaultValue,
        exact: true,
      }),
    ).toBeVisible();

    const secret = configRow(page, APP_KEY);
    await expect(secret).toBeVisible();
    await expect(secret.getByText('[secret]', { exact: true })).toBeVisible();

    // The form opens blank and masked: nothing on screen ever shows the stored key.
    const sheet = await openConfigEdit(page, APP_KEY);
    await expect(sheet.getByLabel('Value')).toHaveValue('');
    await expect(sheet.getByLabel('Value')).toHaveAttribute('type', 'password');
  });

  // This spec owns notify.fanout.email_provider on the shared mock backend: no other spec writes it.
  test('saving the provider mode as sendgrid shows it, and it survives a reload', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto(NOTIFY_NAMESPACE_PAGE);

    const sheet = await openConfigEdit(page, PROVIDER);
    await sheet.getByLabel('Value').fill('sendgrid');
    const saved = page.waitForResponse((r) => r.url().includes('/SetConfig') && r.status() === 200);
    await sheet.getByRole('button', { name: 'Save' }).click();
    await saved;
    await expect(sheet).toBeHidden();

    await expect(
      configRow(page, PROVIDER).getByRole('cell', { name: 'sendgrid', exact: true }),
    ).toBeVisible();

    await page.reload();
    await expect(
      configRow(page, PROVIDER).getByRole('cell', { name: 'sendgrid', exact: true }),
    ).toBeVisible();
  });
});
