import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';
import { configRow } from '../helpers/configEdit';
import { CONFIG_KEY_STUB_ROWS, listKeysStubBody } from '../fixtures';

// What a config-ui page shows while its data loads, when there is none, and when the read fails.
const LIST_KEYS = '**/xstockstrat.config.v1.ConfigService/ListKeys';

test.describe('Non-happy states — config-ui', () => {
  test('the keys table shows a still block until the keys arrive', async ({ page }) => {
    await page.route(LIST_KEYS, async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 800));
      await route.fulfill({
        contentType: 'application/json',
        body: listKeysStubBody([CONFIG_KEY_STUB_ROWS.example]),
      });
    });
    await addAuthCookie(page);
    await page.goto('/config-ui/platform?env=staging');

    const loading = page.getByRole('main').locator('[data-slot="skeleton"]');
    await expect(loading).toBeVisible();
    await expect(configRow(page, 'platform.example')).toBeVisible();
    await expect(loading).toHaveCount(0);
  });

  test('a namespace without keys says so', async ({ page }) => {
    await page.route(LIST_KEYS, (route) =>
      route.fulfill({ contentType: 'application/json', body: listKeysStubBody([]) }),
    );
    await addAuthCookie(page);
    await page.goto('/config-ui/ledger?env=staging');

    await expect(page.getByText('No config keys found for this namespace')).toBeVisible();
  });

  test('a failed read of the keys is told in the card, in the service’s words', async ({
    page,
  }) => {
    await page.route(LIST_KEYS, (route) =>
      route.fulfill({
        status: 500,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'internal', message: 'boom' }),
      }),
    );
    await addAuthCookie(page);
    await page.goto('/config-ui/platform?env=staging');

    await expect(page.getByRole('main').getByRole('alert')).toHaveText('Error: boom');
    await expect(page.locator('table')).toHaveCount(0);
  });

  test('the edit form of a key that is not in the scope says so', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto('/config-ui/platform/no_such_key/edit?env=staging');

    await expect(page.getByRole('alert')).toHaveText(
      'No config key platform.no_such_key in this scope',
    );
    await expect(page.getByLabel('Value')).toHaveCount(0);
  });
});
