import { expect, type Page, type Route } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addAdminCookie } from '../helpers/auth';
import { toast } from '../helpers/toast';
import { backfillJob as runningJob } from '../fixtures/backfillJobs';

/**
 * The Backfills page (feature 057). The insights mock does not implement the Ingest and MarketData
 * backfill RPCs, so the Connect endpoints are stubbed at the browser level via `page.route()`.
 * Admin or not is the JWT `roles` claim, read through `/api/auth/me`.
 */

const IngestPath = (m: string) => `**/xstockstrat.ingest.v1.IngestService/${m}`;
const MarketDataPath = (m: string) => `**/xstockstrat.marketdata.v1.MarketDataService/${m}`;

async function fulfillJson(route: Route, body: unknown) {
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });
}

// ListBackfillJobs answers a fixed list (one RUNNING job unless told otherwise).
async function stubList(page: Page, jobs: unknown[] = [runningJob()]) {
  await page.route(IngestPath('ListBackfillJobs'), (route) =>
    fulfillJson(route, { jobs, page: { nextPageToken: '', totalCount: jobs.length } }),
  );
}

async function captureTrigger(page: Page, jobId: string) {
  const sent: Record<string, unknown>[] = [];
  await page.route(IngestPath('TriggerBackfill'), async (route) => {
    sent.push(route.request().postDataJSON() as Record<string, unknown>);
    await fulfillJson(route, { jobId, status: 'BACKFILL_STATUS_QUEUED' });
  });
  return sent;
}

test.describe('Backfills page — admin visibility (FR-7)', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
  });

  test('admin sees the nav entry and the management surfaces', async ({ page }) => {
    await addAdminCookie(page);
    await stubList(page);

    await page.goto('/insights/strategies');
    const nav = page.getByRole('navigation', { name: 'Primary' });
    await expect(nav.getByRole('link', { name: 'Strategies' })).toBeVisible();
    await expect(nav.getByRole('link', { name: 'Backfills' })).toBeVisible();

    await page.goto('/insights/backfills');
    await expect(page.getByRole('heading', { level: 1, name: 'Backfills' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'New backfill' })).toBeVisible();
    // The job figures and the Admin only badge.
    await expect(page.getByText('Jobs running')).toBeVisible();
    await expect(page.getByText('Needs attention')).toBeVisible();
    await expect(page.getByText('Admin only')).toBeVisible();
    // The destructive delete is in the Delete tab.
    await page.getByRole('tab', { name: 'Delete' }).click();
    await expect(page.getByRole('heading', { name: 'Delete backfilled data' })).toBeVisible();
  });

  test('non-admin sees neither the nav entry nor the admin-only panels', async ({ page }) => {
    await addAuthCookie(page);
    await stubList(page);

    // Strategies is in the navigation; Backfills is left out.
    await page.goto('/insights/strategies');
    const nav = page.getByRole('navigation', { name: 'Primary' });
    await expect(nav.getByRole('link', { name: 'Strategies' })).toBeVisible();
    await expect(nav.getByRole('link', { name: 'Backfills' })).toHaveCount(0);

    await page.goto('/insights/backfills');
    await expect(page.getByRole('heading', { level: 1, name: 'Backfills' })).toBeVisible();
    await expect(page.getByText('bars 100 / 500')).toBeVisible();
    await expect(page.getByText('New backfill')).toHaveCount(0);
    await expect(page.getByRole('tab')).toHaveCount(0);
    await expect(page.getByText('Delete backfilled data')).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^Cancel/ })).toHaveCount(0);
  });
});

test.describe('Backfills page — list, create, cancel (AC-1/2/3)', () => {
  test.beforeEach(async ({ page }) => {
    await addAdminCookie(page);
  });

  test('the job list renders status and truthful bars/chunks progress', async ({ page }) => {
    await stubList(page);
    await page.goto('/insights/backfills');
    const job = page.getByTestId('backfill-job-job-1');
    await expect(job.getByText('running', { exact: true })).toBeVisible();
    await expect(job.getByText('bars 100 / 500')).toBeVisible();
    await expect(job.getByText('chunks 1 / 5')).toBeVisible();
    await expect(job.getByText('range full history')).toBeVisible();
  });

  test('the filters are sent to the service', async ({ page }) => {
    const asked: Record<string, unknown>[] = [];
    await page.route(IngestPath('ListBackfillJobs'), (route) => {
      asked.push(route.request().postDataJSON() as Record<string, unknown>);
      return fulfillJson(route, { jobs: [], page: { nextPageToken: '', totalCount: 0 } });
    });
    await page.goto('/insights/backfills');
    await expect(page.getByText('No backfill jobs match the filter.')).toBeVisible();
    await page.getByLabel('Filter by status').selectOption({ label: 'Failed' });
    await expect
      .poll(() => asked.some((b) => b.statusFilter === 'BACKFILL_STATUS_FAILED'))
      .toBe(true);
    await page.getByLabel('Filter by symbol').fill('TSLA');
    await expect.poll(() => asked.some((b) => b.symbol === 'TSLA')).toBe(true);
  });

  test('New backfill opens its form in a sheet over the list and posts the symbols and timeframe', async ({
    page,
  }) => {
    await stubList(page, []);
    const sent = await captureTrigger(page, 'job-new');

    await page.goto('/insights/backfills');
    await page.getByRole('link', { name: 'New backfill' }).click();
    const sheet = page.getByRole('dialog', { name: 'New backfill' });
    await expect(sheet).toBeVisible();
    await expect(page).toHaveURL('/insights/backfills/new');
    await sheet.getByPlaceholder('Symbols (AAPL, TSLA)').fill('aapl, tsla');
    await sheet.getByRole('button', { name: 'Start backfill' }).click();

    await expect(sheet).toBeHidden();
    await expect(page).toHaveURL('/insights/backfills');
    await expect(toast(page, 'Backfill started')).toBeVisible();
    expect(sent).toHaveLength(1);
    expect(sent[0].symbols).toEqual(['AAPL', 'TSLA']);
    expect(sent[0].timeframeEnum).toBe('TIMEFRAME_1DAY');
    expect(sent[0].dataKind).toBe('BACKFILL_DATA_KIND_BARS');
  });

  test('a backfill without a symbol is not sent and says what is missing', async ({ page }) => {
    await stubList(page, []);
    const sent = await captureTrigger(page, 'job-none');
    await page.goto('/insights/backfills');
    await page.getByRole('link', { name: 'New backfill' }).click();
    const sheet = page.getByRole('dialog', { name: 'New backfill' });
    await sheet.getByRole('button', { name: 'Start backfill' }).click();
    await expect(sheet.getByText('Enter at least one symbol')).toBeVisible();
    expect(sent).toHaveLength(0);

    await sheet.getByRole('button', { name: 'Cancel' }).click();
    await expect(sheet).toBeHidden();
    await expect(page).toHaveURL('/insights/backfills');
  });

  test('a refused backfill is told in the sheet, which keeps what was typed', async ({ page }) => {
    await stubList(page, []);
    await page.route(IngestPath('TriggerBackfill'), (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'invalid_argument', message: 'unknown symbol ZZZZ' }),
      }),
    );
    await page.goto('/insights/backfills');
    await page.getByRole('link', { name: 'New backfill' }).click();
    const sheet = page.getByRole('dialog', { name: 'New backfill' });
    await sheet.getByPlaceholder('Symbols (AAPL, TSLA)').fill('zzzz');
    await sheet.getByRole('button', { name: 'Start backfill' }).click();
    await expect(sheet.getByRole('alert')).toContainText("Couldn't save. unknown symbol ZZZZ");
    await expect(sheet.getByPlaceholder('Symbols (AAPL, TSLA)')).toHaveValue('zzzz');
  });

  test('creating a fundamentals backfill sends data_kind and omits the timeframe (AC-7)', async ({
    page,
  }) => {
    await stubList(page, []);
    const sent = await captureTrigger(page, 'job-fund');

    // The form is a page of its own too.
    await page.goto('/insights/backfills/new');
    await expect(page.getByRole('heading', { level: 1, name: 'New backfill' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Start backfill' })).toBeEnabled();
    await page.getByPlaceholder('Symbols (AAPL, TSLA)').fill('aapl');
    await page
      .getByRole('combobox', { name: 'backfill data kind' })
      .selectOption({ label: 'Fundamentals (point-in-time)' });
    await page.getByRole('button', { name: 'Start backfill' }).click();

    // Fundamentals have no timeframe.
    await expect.poll(() => sent[0]?.symbols).toEqual(['AAPL']);
    expect(sent[0].dataKind).toBe('BACKFILL_DATA_KIND_FUNDAMENTALS');
    expect(sent[0].timeframeEnum).toBeUndefined();
    await expect(page).toHaveURL('/insights/backfills');
  });

  test('cancel asks first, then transitions a running job to CANCELED', async ({ page }) => {
    // RUNNING until CancelBackfill is hit, then CANCELED.
    let canceled = false;
    await page.route(IngestPath('ListBackfillJobs'), (route) =>
      fulfillJson(route, {
        jobs: [canceled ? runningJob({ status: 'BACKFILL_STATUS_CANCELED' }) : runningJob()],
        page: { nextPageToken: '', totalCount: 1 },
      }),
    );
    await page.route(IngestPath('CancelBackfill'), async (route) => {
      canceled = true;
      await fulfillJson(route, runningJob({ status: 'BACKFILL_STATUS_CANCELED' }));
    });

    await page.goto('/insights/backfills');
    await expect(page.getByText('running', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: 'Cancel backfill job-1' }).click();
    const dialog = page.getByRole('alertdialog', { name: 'Cancel backfill' });
    await expect(dialog).toContainText('Cancel backfill job-1? Completed-chunk bars are kept.');
    await dialog.getByRole('button', { name: 'Dismiss' }).click();
    await expect(dialog).toBeHidden();
    expect(canceled).toBe(false);

    await page.getByRole('button', { name: 'Cancel backfill job-1' }).click();
    await dialog.getByRole('button', { name: 'Confirm' }).click();
    await expect(page.getByText('canceled', { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: /^Cancel/ })).toHaveCount(0);
  });
});

test.describe('Backfills page — scoped delete (AC-4 / FR-5)', () => {
  test('delete requires typed symbol + second whole-symbol confirm and shows rowsDeleted', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await stubList(page, []);

    let deleted: { symbol?: string; range?: unknown } | undefined;
    await page.route(MarketDataPath('DeleteBackfilledData'), async (route) => {
      deleted = route.request().postDataJSON() as { symbol?: string };
      await fulfillJson(route, { rowsDeleted: '42' });
    });

    await page.goto('/insights/backfills');
    await page.getByRole('tab', { name: 'Delete' }).click();
    const deleteButton = page.getByRole('button', { name: 'Delete data' });
    // Nothing typed: nothing to delete.
    await expect(deleteButton).toBeDisabled();

    // The symbol and its typed confirmation; with no range this is every bar of the symbol, which
    // stays gated until the second phrase.
    await page.getByPlaceholder('Symbol', { exact: true }).fill('AAPL');
    await page.getByPlaceholder('Type "AAPL" to confirm').fill('AAPL');
    await expect(deleteButton).toBeDisabled();

    await page.getByPlaceholder('Whole-symbol delete — type "DELETE ALL"').fill('DELETE ALL');
    await expect(deleteButton).toBeEnabled();

    await deleteButton.click();
    await expect(page.getByText('Deleted 42 rows.')).toBeVisible();
    expect(deleted?.symbol).toBe('AAPL');
    expect(deleted?.range).toBeUndefined();
  });

  test('a delete with a date range needs the symbol typed twice only', async ({ page }) => {
    await addAdminCookie(page);
    await stubList(page, []);
    await page.goto('/insights/backfills');
    await page.getByRole('tab', { name: 'Delete' }).click();
    await page.getByPlaceholder('Symbol', { exact: true }).fill('aapl');
    await page.getByLabel('From').fill('2024-01-01');
    await expect(page.getByPlaceholder(/DELETE ALL/)).toHaveCount(0);
    const deleteButton = page.getByRole('button', { name: 'Delete data' });
    await expect(deleteButton).toBeDisabled();
    await page.getByPlaceholder('Type "AAPL" to confirm').fill('aapl');
    await expect(deleteButton).toBeEnabled();
  });
});
