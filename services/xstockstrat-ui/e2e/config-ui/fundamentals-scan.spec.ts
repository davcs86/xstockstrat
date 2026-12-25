import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';

// Feature 156 (AC-9): the admin-gated "Run fundamentals scan" page. The config-ui BFF's analysisClient
// dials ANALYSIS_ENDPOINT, so the mock handler is the insights-port one.
const RUN_SCAN_BFF = '/config-ui/api/xstockstrat.analysis.v1.AnalysisService/RunFundamentalsScan';
const PAGE = '/config-ui/fundamentals-scan';

async function postBff(page: Page, url: string): Promise<{ status: number }> {
  return page.evaluate(
    async ({ url }) => {
      const res = await fetch(url, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ force: false, dryRun: false, symbols: [] }),
      });
      return { status: res.status };
    },
    { url },
  );
}

test.describe('config-ui fundamentals scan', () => {
  test('nav: the Fundamentals Scan entry is reachable', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAdminCookie(page);
    await page.goto('/config-ui');
    const link = page
      .getByRole('navigation', { name: 'Primary' })
      .first()
      .getByRole('link', { name: 'Fundamentals Scan', exact: true });
    await expect(link).toHaveAttribute('href', PAGE);
    await link.click();
    await expect(page).toHaveURL(PAGE);
    await expect(
      page.getByRole('heading', { level: 1, name: 'Run Fundamentals Scan' }),
    ).toBeVisible();
  });

  test('admin: running a scan renders the summary', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto(PAGE);
    await page.getByTestId('run-scan-button').click();
    const summary = page.getByTestId('scan-summary');
    await expect(summary).toBeVisible();
    await expect(summary).toContainText('completed');
    await expect(summary).toContainText('Symbols processed: 3');
  });

  test('the switches and the symbols are sent with the run', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto(PAGE);
    await page.getByRole('switch', { name: 'Force re-emit' }).click();
    await page.getByRole('switch', { name: 'Dry run' }).click();
    await page.getByLabel('Symbols (optional, comma-separated)').fill('aapl, msft,');
    const sent = page.waitForRequest((r) => r.url().endsWith(RUN_SCAN_BFF));
    await page.getByRole('button', { name: 'Run scan' }).click();
    expect((await sent).postDataJSON()).toEqual({
      force: true,
      dryRun: true,
      symbols: ['AAPL', 'MSFT'],
    });
  });

  test('a non-admin who runs it is told the refusal on the page', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);
    await page.getByTestId('run-scan-button').click();
    await expect(page.getByTestId('scan-error')).toHaveText('Admin scope required');
    await expect(page.getByTestId('scan-summary')).toHaveCount(0);
  });

  test('admin-gate: a non-admin session is rejected at the BFF route', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);
    const { status } = await postBff(page, RUN_SCAN_BFF);
    expect(status).not.toBe(200);
  });

  test('admin-gate: an admin session is accepted at the BFF route', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto(PAGE);
    const { status } = await postBff(page, RUN_SCAN_BFF);
    expect(status).toBe(200);
  });
});
