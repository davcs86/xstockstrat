import { test, expect, type Page } from '@playwright/test';
import { addAuthCookie } from '../helpers/auth';
import {
  CLOSED_POSITION_ROWS,
  CLOSED_POSITION_POLL_ROW,
  CLOSED_POSITION_PAGE_2_TOKEN,
  CLOSED_POSITION_PAPER_MANY,
  closedPositionEventWire,
  closedPositionPagesWire,
  type ClosedPositionRow,
} from '../fixtures/ledgerEvents';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_ALPACA_LIVE,
  BROKER_ACCOUNT_LIVE_INACTIVE,
} from '../fixtures';
import {
  captureRpc,
  ledgerRpc,
  stubAccounts,
  stubAccountsOutage,
  watchRpc,
  type AccountsOutage,
} from '../helpers/tradingMock';

/**
 * feature 031 — /insights/performance strategy-performance dashboard e2e.
 *
 * The default mock backend (e2e/mock-backend.ts) already serves the CLOSED_POSITION_ROWS fixture on
 * LedgerService.QueryEvents(event_type='portfolio.position.closed'), the ui.performance.* config on
 * ConfigService.GetConfig(namespace='ui'), and paper-only accounts on ListBrokerAccounts — so most
 * scenarios just navigate and see the paper closes. AC-6 (60s poll) and the feature-390 mode cases
 * override at the browser boundary via page.route, reusing the SAME centralized fixtures (C-12).
 *
 * Covers: AC-1, AC-4 (placeholder), AC-6, AC-7, AC-8; feature 390 AC-47, AC-95, AC-96 (which
 * replace feature 031's AC-9/AC-10 "Paper Trading" label).
 */

const QUERY_EVENTS = ledgerRpc('QueryEvents');

function eventsBody(rows: ClosedPositionRow[]): string {
  return JSON.stringify({ events: rows.map(closedPositionEventWire), page: { nextPageToken: '' } });
}

/** The summary StatTile grid — scope $-value assertions here so a chart Y-axis tick can't match. */
function summary(page: Page) {
  return page.getByTestId('performance-summary');
}

/** The Paper / Live radio of the page's one mode control. */
function modeOption(page: Page, name: 'Paper' | 'Live') {
  return page.getByRole('radiogroup', { name: 'Trading mode' }).getByRole('radio', { name });
}

async function gotoPerformance(page: Page): Promise<void> {
  await addAuthCookie(page);
  await page.goto('/insights/performance');
  await expect(page.getByTestId('performance-page')).toBeVisible({ timeout: 30000 });
}

test.describe('performance dashboard', () => {
  test('AC-1: renders the cumulative-realized-P&L equity curve summing every closed trade', async ({
    page,
  }) => {
    await gotoPerformance(page);
    // The equity curve renders from the 10 seeded closes.
    await expect(page.getByTestId('equity-curve-chart')).toBeVisible({ timeout: 15000 });
    // Total P&L stat = Σ realizedPnl of the full set ($850) — the equity curve's final value (AC-1).
    await expect(summary(page).getByText('$850', { exact: true })).toBeVisible();
  });

  test('AC-9 @AC-47: opens on Paper for a user with no live account', async ({ page }) => {
    await gotoPerformance(page);
    await expect(modeOption(page, 'Paper')).toBeChecked();
    await expect(modeOption(page, 'Live')).not.toBeChecked();
    await expect(page.getByTestId('trading-mode-badge')).toHaveText('Paper');
    await expect(summary(page).getByText('$850', { exact: true })).toBeVisible();
  });

  test('@AC-47: a live account that is not active does not open the page on Live', async ({
    page,
  }) => {
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_LIVE_INACTIVE]);
    await gotoPerformance(page);
    await expect(modeOption(page, 'Paper')).toBeChecked();
  });

  test('AC-10 @AC-96: opens on Live with an active live account and shows one mode at a time, over every ledger page', async ({
    page,
  }) => {
    await stubAccounts(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_ALPACA_LIVE]);
    const reads = await captureRpc(page, QUERY_EVENTS, (request) => ({
      body: closedPositionPagesWire((request.page as { pageToken?: string }).pageToken ?? ''),
    }));
    await gotoPerformance(page);

    await expect(modeOption(page, 'Live')).toBeChecked();
    await expect(page.getByTestId('trading-mode-badge')).toHaveText('Live');
    await expect(summary(page).getByText('$100', { exact: true })).toBeVisible({ timeout: 15000 });
    await expect(summary(page).getByText('1', { exact: true })).toBeVisible();
    await expect(page.getByText('$350', { exact: true })).toHaveCount(0);
    expect(reads.map((r) => (r.page as { pageToken?: string }).pageToken ?? '')).toEqual([
      '',
      CLOSED_POSITION_PAGE_2_TOKEN,
    ]);

    await modeOption(page, 'Paper').click();
    await expect(summary(page).getByText('$250', { exact: true })).toBeVisible();
    await expect(
      summary(page).getByText(String(CLOSED_POSITION_PAPER_MANY.length), { exact: true }),
    ).toBeVisible();
    await expect(summary(page).getByText('$100', { exact: true })).toHaveCount(0);
    await expect(page.getByText('$350', { exact: true })).toHaveCount(0);
  });

  for (const outage of ['failed', 'loading'] satisfies AccountsOutage[]) {
    test(`@AC-95: accounts list ${outage} — no mode is preselected, nothing is read, Paper works by hand`, async ({
      page,
    }) => {
      await stubAccountsOutage(page, outage);
      const reads = await watchRpc(page, QUERY_EVENTS);
      await gotoPerformance(page);

      if (outage === 'failed') {
        await expect(page.getByText('Choose Paper or Live')).toBeVisible({ timeout: 15000 });
      }
      await expect(modeOption(page, 'Paper')).not.toBeChecked();
      await expect(modeOption(page, 'Live')).not.toBeChecked();
      expect(reads).toHaveLength(0);

      await modeOption(page, 'Paper').click();
      await expect(summary(page).getByText('$850', { exact: true })).toBeVisible({
        timeout: 15000,
      });
      expect(reads).toHaveLength(1);
    });
  }

  test('AC-8: the date-range picker recomputes every metric over the selected window', async ({
    page,
  }) => {
    await gotoPerformance(page);
    await expect(summary(page).getByText('$850', { exact: true })).toBeVisible();
    // Narrow to June: only the three June closes (-120, +300, +90) → $270 total.
    await page.getByTestId('perf-start').fill('2026-06-01');
    await page.getByTestId('perf-end').fill('2026-06-30');
    await expect(summary(page).getByText('$270', { exact: true })).toBeVisible();
    // The full-range total is no longer shown — the metrics genuinely recomputed.
    await expect(summary(page).getByText('$850', { exact: true })).toHaveCount(0);
  });

  test('AC-4: a zero-variance window shows the Sharpe not-available placeholder, never Infinity/NaN', async ({
    page,
  }) => {
    await gotoPerformance(page);
    // A single-trade window (July) yields < 2 returns → Sharpe null → placeholder.
    await page.getByTestId('perf-start').fill('2026-07-01');
    await page.getByTestId('perf-end').fill('2026-07-31');
    await expect(page.getByTestId('sharpe-na')).toBeVisible();
    await expect(page.getByTestId('sharpe-na')).not.toContainText('Infinity');
    await expect(page.getByTestId('sharpe-na')).not.toContainText('NaN');
  });

  test('AC-7: dragging the equity-curve brush zooms without leaving the page', async ({ page }) => {
    await gotoPerformance(page);
    await expect(page.getByTestId('equity-curve-chart')).toBeVisible({ timeout: 15000 });
    const traveller = page.locator('.recharts-brush-traveller').first();
    await expect(traveller).toBeVisible();
    const box = await traveller.boundingBox();
    expect(box).not.toBeNull();
    // Drag the left traveller rightward to narrow the brush window.
    await page.mouse.move(box!.x + box!.width / 2, box!.y + box!.height / 2);
    await page.mouse.down();
    await page.mouse.move(box!.x + 120, box!.y + box!.height / 2, { steps: 8 });
    await page.mouse.up();
    // Still on the dashboard (the brush is in-page zoom, not navigation) and the chart survives.
    await expect(page).toHaveURL(/\/insights\/performance/);
    await expect(page.getByTestId('equity-curve-chart')).toBeVisible();
  });

  test('AC-6: the 60s poll refreshes metrics in place when a new close lands', async ({ page }) => {
    let rows = [...CLOSED_POSITION_ROWS];
    let calls = 0;
    await page.route(QUERY_EVENTS, (route) => {
      calls += 1;
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: eventsBody(rows),
      });
    });
    await page.clock.install();
    await gotoPerformance(page);
    // Initial: 10 closes → $850.
    await expect(summary(page).getByText('$850', { exact: true })).toBeVisible({ timeout: 15000 });
    const initialCalls = calls;

    // A new close lands in the store; the next poll (not a reload) must pick it up.
    rows = [...CLOSED_POSITION_ROWS, CLOSED_POSITION_POLL_ROW];
    await page.clock.runFor(60_000); // POLL_INTERVAL_MS
    await expect.poll(() => calls, { timeout: 10000 }).toBeGreaterThan(initialCalls);

    // 850 + 150 = 1000, updated in place (the page never navigated away).
    await expect(summary(page).getByText('$1,000', { exact: true })).toBeVisible();
    await expect(page).toHaveURL(/\/insights\/performance/);
  });
});
