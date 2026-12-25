import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_LIVE,
  BROKER_ACCOUNT_LIVE_INACTIVE,
} from '../fixtures';
import {
  CLOSED_POSITION_LIVE_ROW,
  CLOSED_POSITION_PAPER_MANY,
  CLOSED_POSITION_ROWS,
  CLOSED_POSITION_POLL_ROW,
  closedPositionEventWire,
  closedPositionPage,
  type ClosedPositionRow,
} from '../fixtures/ledgerEvents';

/**
 * feature 031 — /insights/performance strategy-performance dashboard e2e.
 *
 * The default mock backend (e2e/mock-backend.ts) already serves the CLOSED_POSITION_ROWS fixture on
 * LedgerService.QueryEvents(event_type='portfolio.position.closed') and the ui.performance.* config on
 * ConfigService.GetConfig(namespace='ui'), and its accounts are all paper — so most scenarios just
 * navigate. AC-6 (60s poll) and the one-mode-at-a-time cases (feature 390) override at the browser
 * boundary via page.route, reusing the SAME centralized fixture (C-12) — no inline domain literals here.
 *
 * Covers: AC-1, AC-4 (placeholder), AC-6, AC-7 (the kit chart's zoom), AC-8; feature 390 @AC-47, 95, 96.
 */

const QUERY_EVENTS = '**/xstockstrat.ledger.v1.LedgerService/QueryEvents';
const ACCOUNTS = '**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts';
const routeAccounts = (page: Page, accounts: object[]) =>
  page.route(ACCOUNTS, (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify({ accounts }) }),
  );

/** One choice of the page's Paper / Live control. */
const mode = (page: Page, name: 'Paper' | 'Live') =>
  page.getByRole('group', { name: 'Trading mode' }).getByRole('radio', { name, exact: true });

function eventsBody(rows: ClosedPositionRow[]): string {
  return JSON.stringify({ events: rows.map(closedPositionEventWire), page: { nextPageToken: '' } });
}

/** The summary StatTile grid — scope $-value assertions here so a chart Y-axis tick can't match. */
function summary(page: Page) {
  return page.getByTestId('performance-summary');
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

  test('@AC-47 opens on Paper for a person with no active live account', async ({ page }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_LIVE_INACTIVE]);
    await gotoPerformance(page);
    await expect(mode(page, 'Paper')).toBeChecked();
    await expect(mode(page, 'Live')).not.toBeChecked();
    await expect(summary(page).getByText('$850', { exact: true })).toBeVisible();
    // A second press never leaves the page with no mode.
    await mode(page, 'Paper').click();
    await expect(mode(page, 'Paper')).toBeChecked();
  });

  test('@AC-47 the first live account, registered in this visit, opens it on Live; a choice made by hand is kept', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAuthCookie(page);
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA]);
    await page.goto('/trader/accounts/new');
    await expect(page.getByRole('combobox', { name: 'Account' })).toHaveValue(
      BROKER_ACCOUNT_ALPACA.id,
    );
    await page.getByLabel('Display name').fill('Second');
    await page.getByRole('radio', { name: 'Paper', exact: true }).check();
    await page.getByLabel('API Key').fill('test-key');
    await page.getByLabel('API Secret').fill('test-secret');
    // The list read after the save has the live account.
    await routeAccounts(page, [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_LIVE]);
    await page.getByRole('button', { name: 'Add Account' }).click();
    await expect(page).toHaveURL('/trader/accounts');
    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    await nav.getByRole('link', { name: 'Performance', exact: true }).click();
    await expect(mode(page, 'Live')).toBeChecked();

    await mode(page, 'Paper').click();
    await nav.getByRole('link', { name: 'Attribution', exact: true }).click();
    await expect(page.getByTestId('attribution-page')).toBeVisible();
    await expect(mode(page, 'Paper')).toBeChecked();
  });

  test('@AC-96 shows one mode at a time, over every page of the ledger', async ({ page }) => {
    await routeAccounts(page, [BROKER_ACCOUNT_LIVE, BROKER_ACCOUNT_ALPACA]);
    const tokens: string[] = [];
    await page.route(QUERY_EVENTS, (route) => {
      const request = route.request().postDataJSON();
      tokens.push(request.page.pageToken ?? '');
      const { rows, nextPageToken } = closedPositionPage(
        [CLOSED_POSITION_LIVE_ROW, ...CLOSED_POSITION_PAPER_MANY],
        request.page,
      );
      return route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          events: rows.map(closedPositionEventWire),
          page: { nextPageToken },
        }),
      });
    });
    await gotoPerformance(page);
    const figure = (label: string) => summary(page).locator('> *').filter({ hasText: label });
    await expect(mode(page, 'Live')).toBeChecked();
    await expect(figure('Total P&L')).toContainText('$100');
    await expect(figure('Total trades')).toHaveText(/^\s*Total trades\s*1\s*$/);
    expect(tokens.length).toBeGreaterThan(1);

    await mode(page, 'Paper').click();
    await expect(figure('Total P&L')).toContainText('$250');
    await expect(figure('Total trades')).toContainText('501');
    await expect(page.getByText('$350')).toHaveCount(0);
  });

  test('@AC-96 shows no figure when the pages of the ledger never end', async ({ page }) => {
    await page.route(QUERY_EVENTS, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          events: [closedPositionEventWire(CLOSED_POSITION_ROWS[0])],
          page: { nextPageToken: 'again' },
        }),
      }),
    );
    await gotoPerformance(page);
    await expect(page.getByText('Performance data is unavailable right now.')).toBeVisible({
      timeout: 20_000,
    });
    await expect(summary(page)).toHaveCount(0);
  });

  for (const list of ['loading', 'failed'] as const) {
    test(`@AC-95 with the accounts ${list} no mode is chosen and nothing is read until one is`, async ({
      page,
    }) => {
      const reads: unknown[] = [];
      page.on('request', (request) => {
        if (request.url().endsWith('/QueryEvents')) reads.push(request.postDataJSON());
      });
      await page.route(ACCOUNTS, (route) =>
        list === 'failed' ? route.fulfill({ status: 500 }) : new Promise<void>(() => {}),
      );
      await addAuthCookie(page);
      const asked = page.waitForRequest(ACCOUNTS);
      await page.goto('/insights/performance');
      await asked;
      await expect(page.getByText('Choose Paper or Live')).toBeVisible();
      await expect(mode(page, 'Paper')).not.toBeChecked();
      await expect(mode(page, 'Live')).not.toBeChecked();
      expect(reads).toEqual([]);
      await mode(page, 'Paper').click();
      await expect(summary(page).getByText('$850', { exact: true })).toBeVisible();
      await expect(page.getByText('Choose Paper or Live')).toHaveCount(0);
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

  test('AC-7: the equity curve zooms in place, and its data stands in a table', async ({
    page,
  }) => {
    await gotoPerformance(page);
    const chart = page.getByTestId('equity-curve-chart');
    await expect(chart.getByRole('img', { name: 'Cumulative realized P&L' })).toBeVisible();
    await expect(chart.locator('canvas').first()).toBeVisible({ timeout: 15000 });
    await chart.getByRole('button', { name: 'Zoom in' }).click();
    await chart.getByRole('button', { name: 'Show all' }).click();
    // Still on the dashboard (zoom is in the page, not a navigation) and the chart survives.
    await expect(page).toHaveURL(/\/insights\/performance/);
    await expect(chart.locator('canvas').first()).toBeVisible();
    // Every point of the curve is in the Chart data table; the last is the total.
    await chart.getByText('Chart data', { exact: true }).click();
    const data = chart.getByRole('region', { name: 'Chart data: Cumulative realized P&L' });
    await expect(data.getByRole('row').last()).toContainText('$850');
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
