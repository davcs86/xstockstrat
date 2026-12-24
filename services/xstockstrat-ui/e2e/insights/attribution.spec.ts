import { test, expect } from '@playwright/test';
import { addAuthCookie, BASE_URL } from '../helpers/auth';
import { SOURCE_ATTRIBUTION } from '../fixtures/attribution';

// Feature 029 — the /insights Signal Attribution table. Signed in as a normal user; the mock
// AnalysisService.getAttribution returns SOURCE_ATTRIBUTION (news win-rate 0.40, form4 0.65).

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

    // The table's sort goes ascending first, then descending: Newsletter (0.40) stays on top at the
    // first tap, and form4 (0.65) rises at the second.
    const winRate = page.getByRole('columnheader', { name: 'Win rate' });
    await page.getByRole('button', { name: 'Win rate' }).click();
    await expect(winRate).toHaveAttribute('aria-sort', 'ascending');
    await expect(firstDataRow()).toContainText('Newsletter');
    await page.getByRole('button', { name: 'Win rate' }).click();
    await expect(winRate).toHaveAttribute('aria-sort', 'descending');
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

  test('AC/C-10(a): Attribution is reachable from the rendered shell nav', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAuthCookie(page);
    // From a sibling page, by the navigation's own link: guards "the link renders but never routes".
    await page.goto(`${BASE_URL}/insights/pnl-patterns`);
    const link = page
      .getByRole('navigation', { name: 'Primary' })
      .first()
      .getByRole('link', { name: 'Attribution', exact: true });
    await expect(link).toBeVisible();
    await link.click();
    await expect(page).toHaveURL(/\/insights\/attribution$/);
    await expect(page.getByRole('heading', { name: 'Signal Attribution' })).toBeVisible();
    await expect(link).toHaveAttribute('aria-current', 'page');
  });

  test('an empty window says so, and offers nothing to copy', async ({ page }) => {
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/GetAttribution', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: '{}' }),
    );
    await addAuthCookie(page);
    await page.goto(ATTRIBUTION_PAGE);
    await expect(page.getByText('No attribution yet.')).toBeVisible();
    await expect(page.getByTestId('attribution-copy')).toBeDisabled();
  });

  test('the date and source filters are sent to the service', async ({ page }) => {
    const seen: Record<string, unknown>[] = [];
    page.on('request', (request) => {
      if (request.url().endsWith('/GetAttribution')) seen.push(request.postDataJSON());
    });
    await addAuthCookie(page);
    await page.goto(ATTRIBUTION_PAGE);
    await expect(page.getByText('Form 4 Insider')).toBeVisible();
    await page.getByLabel('From').fill('2026-01-02');
    await page.getByLabel('Source filter').fill('form4');
    await expect
      .poll(() =>
        seen.some(
          (body) => body.sourceId === 'form4' && String(body.start).startsWith('2026-01-02'),
        ),
      )
      .toBe(true);
  });
});
