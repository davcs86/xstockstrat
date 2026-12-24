import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie } from '../helpers/auth';
import { configRow, openConfigEdit } from '../helpers/configEdit';
import { toast } from '../helpers/toast';
import { TEST_USER_ID, setConfigStubBody } from '../fixtures';

// Fixture rows carry relative keys (feature 296); the page composes the FQN from the open namespace.
const MARKETDATA_NAMESPACE_PAGE = '/config-ui/marketdata?env=staging';
const SECRET = 'marketdata.alpaca.api_key';
const SECRET_EDIT = '/config-ui/marketdata/alpaca.api_key/edit';
const SET_CONFIG = '**/xstockstrat.config.v1.ConfigService/SetConfig';

/**
 * Feature 147: an admin writes a fresh value into an encrypted secret row, and nothing ever shows or
 * prefills the stored one: the value column masks it, and the form opens blank and masked.
 */
test.describe('config-ui — admin can edit an encrypted secret row (value never disclosed)', () => {
  test('secret row masks its value but still offers Edit, and the form opens blank + masked', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto(MARKETDATA_NAMESPACE_PAGE);

    const row = configRow(page, SECRET);
    await expect(row).toBeVisible();
    await expect(row.getByText('[secret]', { exact: true })).toBeVisible();

    const sheet = await openConfigEdit(page, SECRET);
    const input = sheet.getByLabel('Value');
    await expect(input).toHaveValue('');
    await expect(input).toHaveAttribute('type', 'password');
    await expect(sheet.getByText(/the current value is never shown/)).toBeVisible();
  });

  // SetConfig is stubbed: a stored plaintext would change what the shared mock lists for every other spec.
  test('a typed secret leaves in the request body only, never in an address', async ({ page }) => {
    const typed = 'PK-s3cret-31337';
    const urls: string[] = [];
    page.on('request', (request) => urls.push(request.url()));
    let body: Record<string, unknown> | undefined;
    await page.route(SET_CONFIG, (route) => {
      body = route.request().postDataJSON();
      return route.fulfill({ contentType: 'application/json', body: setConfigStubBody() });
    });
    await addAdminCookie(page);
    await page.goto(`${SECRET_EDIT}?env=staging`);

    await expect(page.getByRole('heading', { level: 1, name: `Edit ${SECRET}` })).toBeVisible();
    await page.getByLabel('Value').fill(typed);
    await page.getByLabel('Value').press('Enter');

    await expect(toast(page, `${SECRET} saved`)).toBeVisible();
    await expect(page).toHaveURL(MARKETDATA_NAMESPACE_PAGE);
    expect(body).toMatchObject({ key: 'alpaca.api_key', value: { stringVal: typed } });
    expect(urls.filter((url) => url.includes(typed))).toEqual([]);
    expect(await page.textContent('body')).not.toContain(typed);
  });

  test('a secret is global only: the per-user form refuses it and sends nothing', async ({
    page,
  }) => {
    let wrote = false;
    await page.route(SET_CONFIG, (route) => {
      wrote = true;
      return route.abort();
    });
    await addAdminCookie(page);
    await page.goto(`${SECRET_EDIT}?env=staging&user=${TEST_USER_ID}`);

    await expect(page.getByTestId('config-scope')).toHaveText(`Staging · user ${TEST_USER_ID}`);
    await page.getByLabel('Value').fill('anything');
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(
      page.getByText('Secret keys are global-scope only; switch to the global scope to edit.'),
    ).toBeVisible();
    expect(wrote).toBe(false);
  });
});
