import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, BASE_URL } from '../helpers/auth';
import { BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_LIVE } from '../fixtures';
import { NEWSLETTER_A_ATTRIBUTION, SOURCE_ATTRIBUTION } from '../fixtures/attribution';

// Feature 029 — the /insights Signal Attribution table. Signed in as a normal user; the mock
// AnalysisService.getAttribution returns SOURCE_ATTRIBUTION (news win-rate 0.40, form4 0.65) for paper,
// the mode its paper-only accounts open the page on (feature 390).

const ATTRIBUTION_PAGE = `${BASE_URL}/insights/attribution`;
const ACCOUNTS = '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts';
const routeAccounts = (page: Page, accounts: object[]) =>
  page.route(ACCOUNTS, (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify({ accounts }) }),
  );

/** One choice of the page's Paper / Live control. */
const mode = (page: Page, name: 'Paper' | 'Live') =>
  page.getByRole('group', { name: 'Trading mode' }).getByRole('radio', { name, exact: true });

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

    // A numeric column sorts largest first on the first tap: form4 (0.65) rises to the top.
    const winRate = page.getByRole('columnheader', { name: 'Win rate' });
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

  test('@AC-56 never mixes paper and live: the request, the row and the copied CSV follow the control', async ({
    page,
    context,
  }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    await addAuthCookie(page);
    await routeAccounts(page, [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_ALPACA]);
    const modes: string[] = [];
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/GetAttribution', (route) => {
      const { tradingMode } = route.request().postDataJSON();
      modes.push(tradingMode);
      const body = NEWSLETTER_A_ATTRIBUTION[tradingMode === 'TRADING_MODE_LIVE' ? 'live' : 'paper'];
      return route.fulfill({ contentType: 'application/json', body: JSON.stringify(body) });
    });
    await page.goto(ATTRIBUTION_PAGE);
    await expect(mode(page, 'Live')).toBeChecked();
    const cells = page.getByTestId('attribution-table').getByRole('row').nth(1).getByRole('cell');
    await expect(cells).toHaveText(['Newsletter A', '1', '100.0%', '5.00%', '100.00']);

    await mode(page, 'Paper').click();
    await expect(cells).toHaveText(['Newsletter A', '1', '100.0%', '12.50%', '250.00']);
    expect(new Set(modes)).toEqual(new Set(['TRADING_MODE_LIVE', 'TRADING_MODE_PAPER']));

    await page.getByTestId('attribution-copy').click();
    const clipboard = await page.evaluate(() => navigator.clipboard.readText());
    expect(clipboard).toContain('250.00');
    expect(clipboard).not.toContain('350.00');
  });

  for (const list of ['loading', 'failed'] as const) {
    test(`@AC-95 with the accounts ${list} no mode is chosen and nothing is read until one is`, async ({
      page,
    }) => {
      const reads: unknown[] = [];
      page.on('request', (request) => {
        if (request.url().endsWith('/GetAttribution')) reads.push(request.postDataJSON());
      });
      await page.route(ACCOUNTS, (route) =>
        list === 'failed' ? route.fulfill({ status: 500 }) : new Promise<void>(() => {}),
      );
      await addAuthCookie(page);
      const asked = page.waitForRequest(ACCOUNTS);
      await page.goto(ATTRIBUTION_PAGE);
      await asked;
      await expect(page.getByText('Choose Paper or Live')).toBeVisible();
      await expect(mode(page, 'Paper')).not.toBeChecked();
      await expect(mode(page, 'Live')).not.toBeChecked();
      expect(reads).toEqual([]);
      await mode(page, 'Paper').click();
      await expect(page.getByText('Form 4 Insider')).toBeVisible();
      await expect(page.getByText('Choose Paper or Live')).toHaveCount(0);
    });
  }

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
