import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';
import { configRow, openConfigEdit } from '../helpers/configEdit';
import { CONFIG_KEY_STUB_ROWS, listKeysStubBody, TEST_USER_ID } from '../fixtures';
import { KNOWN_NAMESPACES } from '../../src/lib/configNamespaces';

/**
 * Feature 219: the namespace is chosen in a select above the keys table. Located by role and exact name:
 * "Namespace" is also a substring of the "Namespace path" breadcrumb's label.
 */
function namespaceSelect(page: Page) {
  return page.getByRole('combobox', { name: 'Namespace', exact: true });
}

test.describe('Config-ui namespace selection (feature 219)', () => {
  test('AC-1: landing shows the platform keys table under a Namespace select, no grid', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui?env=staging');

    await expect(page.getByRole('heading', { level: 1, name: 'Configuration' })).toBeVisible();
    await expect(namespaceSelect(page)).toHaveValue('platform');
    await expect(configRow(page, 'platform.log_level')).toBeVisible();
    await expect(page.getByText('Configuration Namespaces')).toHaveCount(0);
  });

  test('AC-1: the select offers every known namespace', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui?env=staging');

    await expect(namespaceSelect(page).getByRole('option')).toHaveText(KNOWN_NAMESPACES);
  });

  test('AC-2: selecting a namespace navigates and preserves env and the caller user scope', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto(`/config-ui/platform?env=staging&user=${TEST_USER_ID}`);

    await namespaceSelect(page).selectOption('marketdata');

    await expect(page).toHaveURL(
      new RegExp(`/config-ui/marketdata\\?env=staging&user=${TEST_USER_ID}$`),
    );
    await expect(namespaceSelect(page)).toHaveValue('marketdata');
  });

  test('AC-3: a deep link pre-selects its namespace and lists that namespace keys', async ({
    page,
  }) => {
    await page.route('**/xstockstrat.config.v1.ConfigService/ListKeys', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: listKeysStubBody([CONFIG_KEY_STUB_ROWS.tradingMaxPositionPct]),
      }),
    );
    await addAuthCookie(page);
    await page.goto('/config-ui/trading?env=staging');

    await expect(namespaceSelect(page)).toHaveValue('trading');
    await expect(
      configRow(page, `trading.${CONFIG_KEY_STUB_ROWS.tradingMaxPositionPct.key}`),
    ).toBeVisible();
  });

  test('a namespace that is not a known one is still offered and selected', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui/ui?env=staging');

    await expect(namespaceSelect(page)).toHaveValue('ui');
  });

  test('selecting from the landing page keeps the env query', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui?env=production');

    await namespaceSelect(page).selectOption('trading');

    await expect(page).toHaveURL(/\/config-ui\/trading\?env=production/);
  });

  test('the edit form writes the scope its address names, never the one switched to later', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto('/config-ui/platform?env=staging');

    const global = await openConfigEdit(page, 'platform.log_level');
    await expect(page).toHaveURL('/config-ui/platform/log_level/edit?env=staging');
    await expect(global.getByTestId('config-scope')).toHaveText('Staging · global');
    await global.getByRole('button', { name: 'Cancel' }).click();
    await expect(global).toBeHidden();

    await page.getByRole('button', { name: 'my overrides' }).click();
    await expect(page).toHaveURL(new RegExp(`user=${TEST_USER_ID}`));

    const own = await openConfigEdit(page, 'platform.log_level');
    await expect(page).toHaveURL(
      `/config-ui/platform/log_level/edit?env=staging&user=${TEST_USER_ID}`,
    );
    await expect(own.getByTestId('config-scope')).toHaveText(`Staging · user ${TEST_USER_ID}`);
  });

  test('AC-14: a namespace page keeps the env/scope header and a non-link Config crumb', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui/marketdata?env=staging');

    await expect(page.getByText('ENV:')).toBeVisible();
    await expect(page.getByText('SCOPE:')).toBeVisible();
    await expect(namespaceSelect(page)).toBeVisible();
    await expect(page.locator('table')).toBeVisible();

    const crumbs = page.getByLabel('Namespace path', { exact: true });
    await expect(crumbs.locator('li').last()).toHaveText('marketdata');
    await expect(crumbs.getByRole('link', { name: '← namespaces' })).toHaveCount(0);
    await expect(crumbs.getByText('Config', { exact: true })).toBeVisible();
    await expect(crumbs.getByRole('link', { name: 'Config', exact: true })).toHaveCount(0);
  });

  test('Settings › Config is the current nav entry on a namespace page', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAuthCookie(page);
    await page.goto('/config-ui/trading?env=staging');

    await expect(
      page
        .getByRole('navigation', { name: 'Primary' })
        .first()
        .getByRole('link', { name: 'Config', exact: true }),
    ).toHaveAttribute('aria-current', 'page');
  });
});
