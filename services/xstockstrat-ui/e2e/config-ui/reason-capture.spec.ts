import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie } from '../helpers/auth';
import { openConfigEdit } from '../helpers/configEdit';

const PLATFORM_NAMESPACE_PAGE = '/config-ui/platform?env=staging';

test.describe('Feature 100 — config-ui reason capture', () => {
  test('a typed reason for platform.log_level is forwarded instead of the default one', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto(PLATFORM_NAMESPACE_PAGE);

    const sheet = await openConfigEdit(page, 'platform.log_level');
    await sheet.getByLabel('Reason for this change').fill('routine debug toggle — TICKET-999');

    const reqPromise = page.waitForRequest(
      (r) => r.url().includes('/SetConfig') && r.method() === 'POST',
    );
    await sheet.getByRole('button', { name: 'Save' }).click();
    const body = (await reqPromise).postData() ?? '';
    expect(body).toContain('routine debug toggle');
    expect(body).not.toContain('Updated via config-ui');
  });

  test('an empty reason falls back to the default literal for a non-required key', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto(PLATFORM_NAMESPACE_PAGE);

    const sheet = await openConfigEdit(page, 'platform.log_level');
    const reqPromise = page.waitForRequest(
      (r) => r.url().includes('/SetConfig') && r.method() === 'POST',
    );
    await sheet.getByRole('button', { name: 'Save' }).click();
    const body = (await reqPromise).postData() ?? '';
    expect(body).toContain('Updated via config-ui');
  });

  test('platform.trading_state requires a non-empty reason before Save calls SetConfig', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto(PLATFORM_NAMESPACE_PAGE);

    const sheet = await openConfigEdit(page, 'platform.trading_state');
    let sawSetConfig = false;
    page.on('request', (r) => {
      if (r.url().includes('/SetConfig')) sawSetConfig = true;
    });
    await sheet.getByRole('button', { name: 'Save' }).click();
    await expect(
      sheet.getByText('A reason is required when changing platform.trading_state'),
    ).toBeVisible();
    await expect(sheet.getByLabel('Reason for this change')).toHaveAttribute(
      'aria-invalid',
      'true',
    );
    expect(sawSetConfig).toBe(false);
  });
});
