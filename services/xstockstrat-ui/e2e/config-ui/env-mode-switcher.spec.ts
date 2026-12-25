import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { TEST_USER_ID } from '../fixtures/users';

// The native environment is a link and the other one a fixed badge (the BFF refuses a write scoped to it;
// 'staging' is native in e2e). SCOPE is global or the caller's own id; the server clamps any other `?user=`.
test.describe('Config UI ENV + SCOPE switcher', () => {
  test('ENV defaults to "staging" (this deployment\'s native scope)', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui');
    await expect(page.getByRole('link', { name: 'staging', exact: true })).toHaveAttribute(
      'aria-current',
      'true',
    );
    await expect(page).toHaveURL(/env=staging/);
  });

  test('ENV "production" renders as a fixed badge, not a link, on this staging-native deployment', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui?env=staging');

    await expect(page.getByRole('link', { name: 'production' })).toHaveCount(0);
    const badge = page.getByText('production', { exact: true });
    await expect(badge).toBeVisible();
    await expect(badge).toHaveAttribute('title', /native environment is staging/);
  });

  test('the SCOPE control offers global + "my overrides" toggles and NO free-form user input', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui?env=staging');

    await expect(page.getByText('ENV:')).toBeVisible();
    await expect(page.getByText('SCOPE:')).toBeVisible();
    await expect(page.getByRole('button', { name: 'global' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'my overrides' })).toBeVisible();
    await expect(page.getByLabel('Per-user scope user id')).toHaveCount(0);
  });

  test('"my overrides" navigates with the caller\'s OWN ?user=', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui?env=staging');

    await page.getByRole('button', { name: 'my overrides' }).click();

    await expect(page).toHaveURL(new RegExp(`user=${TEST_USER_ID}`));
    await expect(page).toHaveURL(/env=staging/);
    await expect(page.getByRole('button', { name: 'my overrides' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
  });

  test('a hand-edited ?user=<another-user> collapses to the global scope', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui?env=staging&user=someone-else');

    await expect(page.getByRole('button', { name: 'global' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    await expect(page.getByRole('button', { name: 'my overrides' })).toHaveAttribute(
      'aria-pressed',
      'false',
    );
    await expect(page.getByText('user:someone-else')).toHaveCount(0);
  });

  test('clicking "global" clears the per-user scope', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(`/config-ui?env=staging&user=${TEST_USER_ID}`);

    await page.getByRole('button', { name: 'global' }).click();

    await expect(page).not.toHaveURL(/user=/);
    await expect(page).toHaveURL(/env=staging/);
  });
});
