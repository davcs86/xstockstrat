import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';
import { configRow, openConfigEdit } from '../helpers/configEdit';
import { Environment } from '@xstockstrat/proto/common/v1/common_pb';
import { CONFIG_KEY_STUB_ROWS, listKeysStubBody, setConfigStubBody } from '../fixtures';

/** Feature 219: the description under the key, the last-updated cell, and the refresh after a save. */
const LIST_KEYS = '**/xstockstrat.config.v1.ConfigService/ListKeys';
const SET_CONFIG = '**/xstockstrat.config.v1.ConfigService/SetConfig';

async function stubListKeys(page: Page, rows: Parameters<typeof listKeysStubBody>[0]) {
  await page.route(LIST_KEYS, (route) =>
    route.fulfill({ contentType: 'application/json', body: listKeysStubBody(rows) }),
  );
}

function updatedSpan(page: Page, fqn: string) {
  return configRow(page, fqn).locator('td span[title]').last();
}

test.describe('Config-ui namespace editor rows (feature 219)', () => {
  test('AC-4: description renders clamped under the key with a full-text title', async ({
    page,
  }) => {
    const { fmpMetrics } = CONFIG_KEY_STUB_ROWS;
    await stubListKeys(page, [fmpMetrics, CONFIG_KEY_STUB_ROWS.fmpEnabled]);
    await page.setViewportSize({ width: 375, height: 800 });
    await addAuthCookie(page);
    await page.goto('/config-ui/marketdata?env=staging');

    const description = configRow(page, `marketdata.${fmpMetrics.key}`).locator('p');
    await expect(description).toHaveText(fmpMetrics.description);
    await expect(description).toHaveAttribute('title', fmpMetrics.description);
    await expect(page.getByRole('columnheader', { name: 'Description' })).toHaveCount(0);
  });

  test('AC-5: an empty description renders no element', async ({ page }) => {
    const { fmpEnabled } = CONFIG_KEY_STUB_ROWS;
    await stubListKeys(page, [fmpEnabled]);
    await addAuthCookie(page);
    await page.goto('/config-ui/marketdata?env=staging');

    const keyCell = configRow(page, `marketdata.${fmpEnabled.key}`).getByRole('cell').first();
    await expect(keyCell).toBeVisible();
    await expect(keyCell.locator('p')).toHaveCount(0);
  });

  test('AC-8: the last-updated cell shows a local time with the ISO instant as title', async ({
    page,
  }) => {
    const { tradingState } = CONFIG_KEY_STUB_ROWS;
    await stubListKeys(page, [tradingState, CONFIG_KEY_STUB_ROWS.example]);
    await addAuthCookie(page);
    await page.goto('/config-ui/platform?env=staging');

    const cell = updatedSpan(page, `platform.${tradingState.key}`);
    await expect(cell).toHaveAttribute('title', '2026-09-15T08:30:00.000Z');
    await expect(cell).toHaveText(/2026/);
  });

  test('AC-9: a row without updatedAt shows a dash', async ({ page }) => {
    const { example } = CONFIG_KEY_STUB_ROWS;
    await stubListKeys(page, [CONFIG_KEY_STUB_ROWS.tradingState, example]);
    await addAuthCookie(page);
    await page.goto('/config-ui/platform?env=staging');

    await expect(configRow(page, `platform.${example.key}`).getByRole('cell').nth(2)).toHaveText(
      '—',
    );
  });

  test('AC-12: saving refreshes the value and last-updated time without a reload', async ({
    page,
  }) => {
    const { tradingState } = CONFIG_KEY_STUB_ROWS;
    const fqn = `platform.${tradingState.key}`;
    let saved = false;
    await page.route(LIST_KEYS, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: listKeysStubBody([
          saved
            ? {
                ...tradingState,
                currentValue: 'halted',
                updatedAt: timestampFromDate(new Date('2026-10-02T09:00:00Z')),
              }
            : { ...tradingState, updatedAt: undefined },
        ]),
      }),
    );
    await page.route(SET_CONFIG, (route) => {
      saved = true;
      return route.fulfill({ contentType: 'application/json', body: setConfigStubBody() });
    });
    await addAdminCookie(page);
    await page.goto('/config-ui/platform?env=staging');
    const url = page.url();
    await page.evaluate(() => ((window as { stayed?: boolean }).stayed = true));

    const sheet = await openConfigEdit(page, fqn);
    await sheet.getByLabel('Value').fill('halted');
    await sheet.getByLabel('Reason for this change').fill('maintenance');
    await sheet.getByRole('button', { name: 'Save' }).click();

    const row = configRow(page, fqn);
    await expect(row.getByRole('cell', { name: 'halted', exact: true })).toBeVisible();
    await expect(updatedSpan(page, fqn)).toHaveAttribute('title', '2026-10-02T09:00:00.000Z');
    await expect(sheet).toBeHidden();
    await expect(page).toHaveURL(url);
    expect(await page.evaluate(() => (window as { stayed?: boolean }).stayed)).toBe(true);
  });

  test('AC-10 (feature 296): the row shows the FQN and a save sends the relative key', async ({
    page,
  }) => {
    await stubListKeys(page, [
      {
        key: 'backfill.batch_size',
        description: '',
        defaultValue: '500',
        currentValue: '500',
        consumingService: 'xstockstrat-marketdata',
        environment: Environment.STAGING,
      },
    ]);
    await page.route(SET_CONFIG, (route) =>
      route.fulfill({ contentType: 'application/json', body: setConfigStubBody() }),
    );
    await addAdminCookie(page);
    await page.goto('/config-ui/marketdata?env=staging');

    await expect(configRow(page, 'marketdata.backfill.batch_size')).toBeVisible();
    const sheet = await openConfigEdit(page, 'marketdata.backfill.batch_size');
    await expect(page).toHaveURL('/config-ui/marketdata/backfill.batch_size/edit?env=staging');
    await sheet.getByLabel('Value').fill('750');
    const reqPromise = page.waitForRequest(
      (r) => r.url().includes('/SetConfig') && r.method() === 'POST',
    );
    await sheet.getByRole('button', { name: 'Save' }).click();
    const body = (await reqPromise).postDataJSON();
    expect(body.key).toBe('backfill.batch_size');
    expect(body.namespace).toBe('marketdata');
    expect(body.environment).toBe('ENVIRONMENT_STAGING');
  });

  test('a key a path segment cannot hold is encoded in the address and read back whole', async ({
    page,
  }) => {
    const key = 'odd/key name';
    await stubListKeys(page, [{ ...CONFIG_KEY_STUB_ROWS.example, key }]);
    await page.route(SET_CONFIG, (route) =>
      route.fulfill({ contentType: 'application/json', body: setConfigStubBody() }),
    );
    await addAdminCookie(page);
    await page.goto('/config-ui/platform?env=staging');

    const sheet = await openConfigEdit(page, `platform.${key}`);
    await expect(page).toHaveURL(`/config-ui/platform/${encodeURIComponent(key)}/edit?env=staging`);
    const reqPromise = page.waitForRequest((r) => r.url().includes('/SetConfig'));
    await sheet.getByRole('button', { name: 'Save' }).click();
    expect((await reqPromise).postDataJSON().key).toBe(key);
  });

  test('a shared-mock row carries its updatedAt end to end through the real BFF', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui/platform?env=staging');

    await expect(updatedSpan(page, 'platform.log_level')).toHaveAttribute(
      'title',
      '2026-09-01T10:00:00.000Z',
    );
  });

  test('C-16 guard (@AC-6 @feature-161): decay half-life row keeps value, description, bounds', async ({
    page,
  }) => {
    const key = 'analysis.scoring.signal_decay_half_life_hours';
    let wrote = false;
    page.on('request', (r) => {
      if (r.url().includes('/SetConfig')) wrote = true;
    });
    await addAdminCookie(page);
    await page.goto('/config-ui/analysis?env=staging');

    const row = configRow(page, key);
    const valueCell = row.getByRole('cell').nth(1);
    await expect(valueCell).not.toHaveText('');
    const shown = (await valueCell.innerText()).trim();
    await expect(row.locator('p[title]')).toHaveAttribute('title', /half-life in hours/);

    const sheet = await openConfigEdit(page, key);
    await expect(sheet.getByLabel('Value')).toHaveValue(shown);
    await expect(sheet.getByText('Must be a number in [0, 8760].')).toBeVisible();

    // Outside the bounds the form refuses, and nothing is sent.
    await sheet.getByLabel('Value').fill('9000');
    await sheet.getByRole('button', { name: 'Save' }).click();
    await expect(sheet.getByText('Value must be a number in [0, 8760]')).toBeVisible();
    expect(wrote).toBe(false);
  });
});
