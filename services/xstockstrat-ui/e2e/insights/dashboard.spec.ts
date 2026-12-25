import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { STRATEGY_SCORES } from '../fixtures';

/**
 * The insights home. Its Strategy Scores card lists the registered definitions
 * (`ListStrategyDefinitions`) with their scores (`ListStrategies`) merged in by id, so a strategy
 * shows as soon as it is registered. A derived definition has no display name, so its id is its label.
 */

interface MockStrategy {
  strategyId: string;
  name?: string;
  rating?: string;
  overallScore?: number;
  evidenceSymbols?: number;
  evidenceDays?: number;
  provisional?: boolean;
}

async function mockAnalysis(
  page: Page,
  strategies: MockStrategy[],
  definitions?: { strategyId: string; displayName?: string; active?: boolean }[],
): Promise<void> {
  const defs =
    definitions ??
    strategies.map((s) => ({ strategyId: s.strategyId, displayName: '', active: true }));
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListStrategies', (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify({ strategies }) }),
  );
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/ListStrategyDefinitions', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({
        definitions: defs.map((d) => ({ liveEnabled: false, active: true, ...d })),
      }),
    }),
  );
}

test.describe('InsightsDashboard', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
  });

  test('Strategy Scores card is visible under the page title', async ({ page }) => {
    await mockAnalysis(page, STRATEGY_SCORES);
    await page.goto('/insights');
    await expect(page.getByRole('heading', { level: 1, name: 'Insights' })).toBeVisible();
    await expect(page.getByRole('heading', { name: 'Strategy Scores' })).toBeVisible();
  });

  test('renders a row for each returned strategy', async ({ page }) => {
    await mockAnalysis(page, STRATEGY_SCORES);
    await page.goto('/insights');
    for (const s of STRATEGY_SCORES) {
      await expect(page.getByRole('link', { name: new RegExp(s.strategyId) })).toBeVisible();
    }
  });

  test('high-score strategy (≥80%) shows score in green', async ({ page }) => {
    await mockAnalysis(page, [{ strategyId: 'strat-high-001', rating: 'A', overallScore: 0.87 }]);
    await page.goto('/insights');
    await expect(page.locator('span.text-buy').filter({ hasText: '87%' })).toBeVisible();
  });

  test('mid-score strategy (60–79%) shows score in yellow', async ({ page }) => {
    await mockAnalysis(page, [{ strategyId: 'strat-mid-002', rating: 'B', overallScore: 0.68 }]);
    await page.goto('/insights');
    await expect(page.locator('span.text-paper').filter({ hasText: '68%' })).toBeVisible();
  });

  test('low-score strategy (<60%) shows score in red', async ({ page }) => {
    await mockAnalysis(page, [{ strategyId: 'strat-low-003', rating: 'D', overallScore: 0.42 }]);
    await page.goto('/insights');
    await expect(page.locator('span.text-destructive').filter({ hasText: '42%' })).toBeVisible();
  });

  test('rating badge is shown for strategies with a rating field', async ({ page }) => {
    await mockAnalysis(page, [{ strategyId: 'strat-001', rating: 'A', overallScore: 0.87 }]);
    await page.goto('/insights');
    await expect(page.getByText('A', { exact: true }).first()).toBeVisible();
  });

  test('provisional grade shows a Provisional badge; well-evidenced grade does not', async ({
    page,
  }) => {
    await mockAnalysis(page, [
      { strategyId: 'strat-prov-001', rating: 'B', overallScore: 0.68, provisional: true },
      { strategyId: 'strat-solid-002', rating: 'A', overallScore: 0.87, provisional: false },
    ]);
    await page.goto('/insights');
    await expect(page.getByRole('link', { name: /strat-solid-002/ })).toBeVisible();
    await expect(page.getByText('Provisional', { exact: true })).toHaveCount(1);
  });

  test('registered-but-unscored strategy shows "Not scored"', async ({ page }) => {
    await mockAnalysis(page, [], [{ strategyId: 'strat-unscored-001', displayName: '' }]);
    await page.goto('/insights');
    await expect(page.getByRole('link', { name: /strat-unscored-001/ })).toBeVisible();
    await expect(page.getByText('Not scored', { exact: true })).toBeVisible();
  });

  test('empty-state link "Run a backtest" shown when no strategies are registered', async ({
    page,
  }) => {
    await mockAnalysis(page, [], []);
    await page.goto('/insights');
    await expect(page.getByRole('link', { name: 'Run a backtest' })).toBeVisible();
    await expect(
      page.getByText('Strategy scores will appear here once backtests are run'),
    ).toBeVisible();
  });

  test('clicking a strategy navigates to /strategies/[id]', async ({ page }) => {
    await mockAnalysis(page, [{ strategyId: 'strat-nav-001', rating: 'B', overallScore: 0.72 }]);
    await page.goto('/insights');
    await page.getByRole('link', { name: /strat-nav-001/ }).click();
    await expect(page).toHaveURL(/\/strategies\/strat-nav-001/);
  });

  test('the score chart is an image with a name, and its data is a table', async ({ page }) => {
    await mockAnalysis(page, STRATEGY_SCORES);
    await page.goto('/insights');
    await expect(page.getByRole('img', { name: 'Strategy scores' })).toBeVisible();
    await page.getByText('Chart data', { exact: true }).click();
    const data = page.getByRole('region', { name: 'Chart data: Strategy scores' });
    await expect(data.getByRole('row', { name: /strat-high-001/ })).toContainText('87%');
    await expect(data.getByRole('row', { name: /strat-low-003/ })).toContainText('42%');
  });
});
