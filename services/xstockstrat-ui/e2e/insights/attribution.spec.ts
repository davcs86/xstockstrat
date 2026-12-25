import { test, expect, type Page } from '@playwright/test';
import { addAuthCookie, BASE_URL } from '../helpers/auth';
import { NEWSLETTER_A_ATTRIBUTION, SOURCE_ATTRIBUTION } from '../fixtures/attribution';
import { BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_ALPACA_LIVE } from '../fixtures';
import {
  analysisRpc,
  captureRpc,
  stubAccounts,
  stubAccountsOutage,
  watchRpc,
  type AccountsOutage,
} from '../helpers/tradingMock';

// Feature 029 — the /insights Signal Attribution table. Signed in as a normal user with paper
// accounts only, so the page opens on Paper and the mock AnalysisService.getAttribution answers
// SOURCE_ATTRIBUTION (news win-rate 0.40, form4 0.65). Feature 390: one mode at a time.

const GET_ATTRIBUTION = analysisRpc('GetAttribution');

function modeOption(page: Page, name: 'Paper' | 'Live') {
  return page.getByRole('radiogroup', { name: 'Trading mode' }).getByRole('radio', { name });
}

const ATTRIBUTION_PAGE = `${BASE_URL}/insights/attribution`;

test.describe('insights Signal Attribution (feature 029)', () => {
  test('AC-2: renders the per-source table and sorts by win rate', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(ATTRIBUTION_PAGE);
    await expect(page.getByRole('heading', { name: 'Signal Attribution' })).toBeVisible();

    // Columns (FR-6). Generous timeout on the first: the route cold-compiles on first hit (dev).
    await expect(page.getByRole('columnheader', { name: 'Source' })).toBeVisible({
      timeout: 30000,
    });
    for (const col of ['Trades', 'Win rate', 'Avg return %', 'Total P&L']) {
      await expect(page.getByRole('columnheader', { name: col })).toBeVisible();
    }
    // Both fixture rows render with their distinct source names.
    await expect(page.getByText('Form 4 Insider')).toBeVisible();
    await expect(page.getByText('Newsletter')).toBeVisible();

    const table = page.getByTestId('attribution-table');
    const firstDataRow = () => table.getByRole('row').nth(1); // row 0 is the header
    // Initial order mirrors the response: Newsletter (win rate 0.40) first.
    await expect(firstDataRow()).toContainText('Newsletter');

    // Sort by win rate (numeric → descending on the first click): form4 (0.65) rises to the top.
    await page.getByRole('button', { name: 'Win rate' }).click();
    await expect(firstDataRow()).toContainText('Form 4 Insider');
  });

  test('AC-8: exports the displayed rows to the clipboard as CSV', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    await addAuthCookie(page);
    await page.goto(ATTRIBUTION_PAGE);
    await expect(page.getByText('Form 4 Insider')).toBeVisible({ timeout: 30000 });

    await page.getByTestId('attribution-copy').click();
    const clipboard = await page.evaluate(() => navigator.clipboard.readText());
    const lines = clipboard.split('\n');
    // Header is exact (FR-7); one data line per displayed source (2 fixture rows).
    expect(lines[0]).toBe('source name,trades,win rate,avg return %,total P&L');
    expect(lines).toHaveLength(1 + SOURCE_ATTRIBUTION.attributions.length);
    expect(clipboard).toContain('Form 4 Insider');
    expect(clipboard).toContain('Newsletter');
  });

  test('@AC-56: never mixes paper and live — table, request and copied CSV follow the control', async ({
    page,
    context,
  }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    await addAuthCookie(page);
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_ALPACA_LIVE]);
    const requests = await captureRpc(page, GET_ATTRIBUTION, (request) => ({
      body:
        request.tradingMode === 'TRADING_MODE_LIVE'
          ? NEWSLETTER_A_ATTRIBUTION.live
          : NEWSLETTER_A_ATTRIBUTION.paper,
    }));
    await page.goto(ATTRIBUTION_PAGE);

    await expect(modeOption(page, 'Live')).toBeChecked({ timeout: 30000 });
    const row = page.getByTestId('attribution-table').getByRole('row').nth(1);
    await expect(row).toContainText('Newsletter A');
    await expect(row.getByRole('cell').nth(1)).toHaveText('1');
    await expect(row.getByRole('cell').nth(4)).toHaveText('100.00');

    await modeOption(page, 'Paper').click();
    await expect(row.getByRole('cell').nth(4)).toHaveText('250.00');
    await expect(row.getByRole('cell').nth(1)).toHaveText('1');
    expect(requests.map((r) => r.tradingMode)).toEqual(['TRADING_MODE_LIVE', 'TRADING_MODE_PAPER']);

    await page.getByTestId('attribution-copy').click();
    const clipboard = await page.evaluate(() => navigator.clipboard.readText());
    expect(clipboard).toContain('250');
    expect(clipboard).not.toContain('350');
    expect(clipboard).not.toContain('100');
  });

  for (const outage of ['failed', 'loading'] satisfies AccountsOutage[]) {
    test(`@AC-95: accounts list ${outage} — no mode is preselected, nothing is requested, Paper works by hand`, async ({
      page,
    }) => {
      await addAuthCookie(page);
      await stubAccountsOutage(page, outage);
      const requests = await watchRpc(page, GET_ATTRIBUTION);
      await page.goto(ATTRIBUTION_PAGE);

      if (outage === 'failed') {
        await expect(page.getByText('Choose Paper or Live')).toBeVisible({ timeout: 30000 });
      }
      await expect(modeOption(page, 'Paper')).not.toBeChecked({ timeout: 30000 });
      await expect(modeOption(page, 'Live')).not.toBeChecked();
      expect(requests).toHaveLength(0);

      await modeOption(page, 'Paper').click();
      await expect(page.getByText('Form 4 Insider')).toBeVisible({ timeout: 15000 });
      expect(requests.map((r) => r.tradingMode)).toEqual(['TRADING_MODE_PAPER']);
    });
  }

  test('AC/C-10(a): Attribution is reachable from the rendered shell nav', async ({ page }) => {
    await addAuthCookie(page);
    // Start on a sibling Engine-group page so the desktop Row-2 "Section" nav lists Engine's items
    // (including Attribution) — guards the "link renders but never routes" failure (060/058).
    await page.goto(`${BASE_URL}/insights/pnl-patterns`);
    const link = page
      .getByRole('navigation', { name: 'Section' })
      .getByRole('link', { name: 'Attribution' });
    await expect(link).toBeVisible();
    await link.click();
    await expect(page).toHaveURL(/\/insights\/attribution$/);
    await expect(page.getByRole('heading', { name: 'Signal Attribution' })).toBeVisible();
  });
});
