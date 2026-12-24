import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addAdminCookie } from '../helpers/auth';

/**
 * BFF tests for the Live Strategies feature (feature 048).
 *
 * Exercises the trader BFF routes added in Step 9 against the trader mock
 * (port 9091, Step 11): AnalysisService.ListStrategyDefinitions / SetStrategyLive
 * and NotifyService.ListAlerts. Auth cookie is injected directly; admin vs non-admin
 * JWTs verify the server-side admin-scope gate.
 */

test.describe('Live Strategies BFF', () => {
  test('listStrategyDefinitions returns definitions with liveEnabled', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');

    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/trader/api/xstockstrat.analysis.v1.AnalysisService/ListStrategyDefinitions',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({ includeInactive: false }),
        },
      );
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });

    expect(result.status).toBe(200);
    expect(Array.isArray(result.body.definitions)).toBe(true);
    const defs = result.body.definitions as Record<string, unknown>[];
    expect(defs.length).toBeGreaterThan(0);
    expect(defs[0].liveEnabled).toBe(true);
  });

  test('setStrategyLive succeeds for admin', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto('/auth/login');

    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/trader/api/xstockstrat.analysis.v1.AnalysisService/SetStrategyLive',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          // Use liveEnabled:true — proto3 Connect-JSON omits false/default bool fields.
          body: JSON.stringify({ strategyId: 'strat-live-001', liveEnabled: true }),
        },
      );
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });

    expect(result.status).toBe(200);
    const definition = result.body.definition as Record<string, unknown>;
    expect(definition.strategyId).toBe('strat-live-001');
    expect(definition.liveEnabled).toBe(true);
  });

  // feature 133: the trader BFF no longer admin-gates setStrategyLive. A non-admin OWNER may
  // toggle their own strategy (strat-live-001 is owned by the default user); a non-owner is denied
  // by the backend (covered in insights/strategy-ownership.spec.ts).
  test('setStrategyLive succeeds for a non-admin owner (admin gate removed)', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');

    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/trader/api/xstockstrat.analysis.v1.AnalysisService/SetStrategyLive',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({ strategyId: 'strat-live-001', liveEnabled: true }),
        },
      );
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });

    expect(result.status).toBe(200);
    const definition = result.body.definition as Record<string, unknown>;
    expect(definition.strategyId).toBe('strat-live-001');
  });

  test('listAlerts returns strategy-category alerts with strategy_id tag', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');

    const result = await page.evaluate(async () => {
      const res = await fetch('/trader/api/xstockstrat.notify.v1.NotifyService/ListAlerts', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ categories: ['strategy'], limit: 50 }),
      });
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });

    expect(result.status).toBe(200);
    const alerts = (result.body.alerts as Record<string, unknown>[]) ?? [];
    const strategyAlert = alerts.find((a) => a.category === 'strategy');
    expect(strategyAlert).toBeTruthy();
    expect((strategyAlert!.tags as string[]) ?? []).toContain('strategy_id:strat-live-001');
  });
});

test.describe('Order book on the dashboard', () => {
  test('renders its column headers and the mock AAPL order row', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/trader');

    const orderBook = page.getByTestId('order-book-table');
    for (const header of ['Symbol', 'Side', 'Qty', 'Filled', 'Status']) {
      await expect(
        orderBook.getByRole('columnheader', { name: header, exact: true }),
      ).toBeVisible();
    }
    const aaplRow = orderBook.getByRole('row').filter({ hasText: 'AAPL' });
    await expect(aaplRow.getByRole('link', { name: 'AAPL' })).toHaveAttribute(
      'href',
      '/trader/orders/mock-order-001',
    );
    await expect(aaplRow.getByText('BUY')).toBeVisible();
    await expect(aaplRow.getByText('FILLED')).toBeVisible();
  });
});

test.describe('Live strategies panel', () => {
  test('a strategy’s name opens its alert feed, by the keyboard too (FR-5)', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/trader');

    const name = page.getByRole('button', { name: 'Live Test Strategy' });
    await name.focus();
    await page.keyboard.press('Enter');
    await expect(name).toHaveAttribute('aria-expanded', 'true');
    await expect(page.getByText('Recent strategy alerts — strat-live-001')).toBeVisible();
  });

  test('a non-admin sees no live switch', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/trader');
    await expect(page.getByRole('button', { name: 'Live Test Strategy' })).toBeVisible();
    await expect(page.getByRole('columnheader', { name: 'Action' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^(Enable|Disable)$/ })).toHaveCount(0);
  });

  test('Enter on Enable or Disable sends only its own action, and opens no feed (regression guard)', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto('/trader');

    const row = page.getByRole('row').filter({ hasText: 'Live Test Strategy' });
    const button = row.getByRole('button', { name: /^(Enable|Disable)$/ });
    await expect(button).toHaveText('Disable');
    const sent = page.waitForRequest((request) => request.url().endsWith('/SetStrategyLive'));
    await button.focus();
    await page.keyboard.press('Enter');
    expect((await sent).postDataJSON()).toMatchObject({ strategyId: 'strat-live-001' });
    await expect(page.getByText(/^Recent strategy alerts/)).toHaveCount(0);
  });

  test('a refused switch is told above the table', async ({ page }) => {
    await page.route('**/xstockstrat.analysis.v1.AnalysisService/SetStrategyLive', (route) =>
      route.fulfill({
        status: 403,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'permission_denied', message: 'admin scope required' }),
      }),
    );
    await addAdminCookie(page);
    await page.goto('/trader');
    await page
      .getByRole('row')
      .filter({ hasText: 'Live Test Strategy' })
      .getByRole('button', { name: /^(Enable|Disable)$/ })
      .click();
    await expect(
      page.getByRole('alert').filter({ hasText: 'Could not update live status' }),
    ).toBeVisible();
  });
});
