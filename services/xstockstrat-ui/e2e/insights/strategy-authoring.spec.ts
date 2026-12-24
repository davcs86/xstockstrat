import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addAdminCookie } from '../helpers/auth';
import { FORMULAS, STRATEGY_DEFINITIONS, STRATEGY_DEF_LIVE } from '../fixtures';
import {
  expectFocusOnMarkedTrigger,
  expectRowMenuSettled,
  openMarkedRowMenu,
} from '../helpers/rowMenu';

/**
 * E2E coverage for the strategy creation flow (feature 050).
 *
 * Two layers, mirroring the established patterns:
 *  - BFF-level (`page.evaluate(fetch …)` against `/insights/api`, like
 *    `e2e/trader/live-strategies.spec.ts`) — verifies the new insights-BFF proxy
 *    methods and the admin-scope gate added in Step 1.
 *  - UI-level (page rendering, like `e2e/insights/formulas.spec.ts`) — verifies the
 *    list "New Strategy" gating and the wizard's step-gate logic.
 *
 * Strategy RPCs are mocked on port 9092 (mock-backend.ts). ListFormulas (IndicatorsService
 * is not mocked on 9092) is stubbed at the browser level via page.route(), as in
 * formulas.spec.ts. The wizard's closed choices are native selects, and its formula and operand
 * fields are text fields with the browser's own list of suggestions.
 */

async function stubListFormulas(page: Page): Promise<void> {
  await page.route('**/xstockstrat.indicators.v1.IndicatorsService/ListFormulas', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ formulas: FORMULAS, totalCount: FORMULAS.length }),
    });
  });
}

// Capture the exact ManageStrategy payload the wizard submits (browser → BFF), then stub a
// success. Module-scope (feature 116) so both the re-entry-cooldown and exit-cooldown
// test.describe blocks below can share it.
async function captureManageStrategy(page: Page): Promise<() => Record<string, unknown> | null> {
  let captured: Record<string, unknown> | null = null;
  await page.route('**/xstockstrat.analysis.v1.AnalysisService/ManageStrategy', async (route) => {
    captured = JSON.parse(route.request().postData() ?? '{}');
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ strategyId: 'cool_test' }),
    });
  });
  return () => captured;
}

// Module-scope (feature 116) so both test.describe blocks below can share it. `exitCooldown`
// defaults to '' (unfilled) so the pre-existing feature-069 call sites are unaffected.
async function fillToReview(
  page: Page,
  id: string,
  display: string,
  cooldown: string,
  exitCooldown: string = '',
): Promise<void> {
  await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
  const next = page.getByRole('button', { name: 'Next', exact: true });
  // FR-10 (Round 3): Step 1 is 4 native sub-screens, one per field — a Next click between each.
  await page.getByPlaceholder('e.g. sma_crossover').fill(id);
  await next.click(); // sub-screen 2 — display name
  await page.getByPlaceholder('SMA Crossover').fill(display);
  await next.click(); // sub-screen 3 — cooldown
  if (cooldown !== '') await page.getByPlaceholder('31 (default)').fill(cooldown);
  await next.click(); // sub-screen 4 — exit cooldown
  if (exitCooldown !== '') await page.getByPlaceholder('0 (default)').fill(exitCooldown);
  await next.click(); // → Step 2 — Components
  await page.getByRole('button', { name: 'Add component' }).click();
  await next.click();
  const jsonButtons = page.getByRole('tab', { name: 'JSON' });
  await jsonButtons.nth(0).click();
  await page.getByLabel('Entry rule JSON').fill('{"op":"and","conditions":[]}');
  await jsonButtons.nth(1).click();
  await page.getByLabel('Exit rule JSON').fill('{"op":"or","conditions":[]}');
  await next.click();
  // feature 097: the "Signal Params" step is gone — Rules → Review directly.
  await expect(page.getByText('Step 4 — Review')).toBeVisible();
}

test.describe('Strategy authoring — insights BFF', () => {
  // feature 133: the insights BFF no longer admin-gates strategy mutations. A non-admin
  // authenticated user registers their OWN new strategy successfully — ownership, not an admin
  // role, is the boundary (cross-user denial is covered in strategy-ownership.spec.ts).
  test('manageStrategy register succeeds for a non-admin owner (admin gate removed)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/insights/strategies');
    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/insights/api/xstockstrat.analysis.v1.AnalysisService/ManageStrategy',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({
            operation: 'STRATEGY_OPERATION_REGISTER',
            definition: { strategyId: 'demo', displayName: 'Demo' },
          }),
        },
      );
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });
    expect(result.status).toBe(200);
    expect(result.body.strategyId).toBe('demo');
  });

  test('strategies list Actions menu: Edit navigates to the edit page (FR-2)', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto('/insights/strategies');
    await page.getByTestId('actions-strat-live-001').click();
    await page.getByRole('menuitem', { name: 'Edit' }).click();
    await expect(page).toHaveURL(/\/insights\/strategies\/strat-live-001\/edit/);
  });

  test('strategies list Actions menu: Deactivate requires confirmation then calls ManageStrategy (FR-2)', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto('/insights/strategies');
    const reqPromise = page.waitForRequest(
      (r) => r.url().includes('/ManageStrategy') && r.method() === 'POST',
    );
    await page.getByTestId('actions-strat-live-001').click();
    await page.getByRole('menuitem', { name: 'Deactivate' }).click();
    const dialog = page.getByRole('alertdialog');
    await expect(dialog.getByRole('heading', { name: 'Deactivate strategy' })).toBeVisible();
    await dialog.getByRole('button', { name: 'Confirm', exact: true }).click();
    const body = (await reqPromise).postData() ?? '';
    expect(body).toContain('DEACTIVATE');
  });

  test('manageStrategy register succeeds for admin', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto('/insights/strategies');
    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/insights/api/xstockstrat.analysis.v1.AnalysisService/ManageStrategy',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({
            operation: 'STRATEGY_OPERATION_REGISTER',
            definition: { strategyId: 'demo', displayName: 'Demo' },
          }),
        },
      );
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });
    expect(result.status).toBe(200);
    expect(result.body.strategyId).toBe('demo');
  });

  // feature 133: deactivate is no longer admin-gated either — a non-admin owner may deactivate
  // their own strategy. A non-owner is denied by the backend (strategy-ownership.spec.ts).
  test('manageStrategy deactivate succeeds for a non-admin owner (admin gate removed)', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/insights/strategies');
    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/insights/api/xstockstrat.analysis.v1.AnalysisService/ManageStrategy',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({
            operation: 'STRATEGY_OPERATION_DEACTIVATE',
            definition: { strategyId: 'demo' },
          }),
        },
      );
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });
    expect(result.status).toBe(200);
  });

  test('getStrategy is readable (no admin required)', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/insights/strategies');
    const result = await page.evaluate(async () => {
      const res = await fetch('/insights/api/xstockstrat.analysis.v1.AnalysisService/GetStrategy', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ strategyId: 'strat-edit-001' }),
      });
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });
    expect(result.status).toBe(200);
    expect(result.body.strategyId).toBe('strat-edit-001');
  });

  test('listSignalSources is proxied through the insights BFF', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/insights/strategies');
    const result = await page.evaluate(async () => {
      const res = await fetch(
        '/insights/api/xstockstrat.ingest.v1.IngestService/ListSignalSources',
        {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({ includeInactive: false }),
        },
      );
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    });
    expect(result.status).toBe(200);
    expect(Array.isArray(result.body.sources)).toBe(true);
  });
});

test.describe('Strategy authoring — UI', () => {
  test('admin sees the New Strategy button; read-only user does not (AC-5)', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto('/insights/strategies');
    await expect(page.getByRole('link', { name: 'New Strategy' })).toHaveAttribute(
      'href',
      '/insights/strategies/new',
    );

    await addAuthCookie(page);
    await page.goto('/insights/strategies');
    await expect(page.getByRole('heading', { name: 'Strategies' })).toBeVisible({ timeout: 10000 });
    await expect(page.getByRole('link', { name: 'New Strategy' })).toHaveCount(0);
  });

  test('wizard gates Next per step and only submits on the Review step (ACs 1, 11, 12)', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/new');

    // Step 1 — Identity, sub-screen 1 (Strategy ID). Next disabled until a valid id (FR-10, Round 3).
    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    // The step-indicator pill row renders via Badge (FR-7), current step highlighted.
    await expect(page.getByText('1. Identity')).toBeVisible();
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await expect(next).toBeDisabled();
    await page.getByPlaceholder('e.g. sma_crossover').fill('sma_crossover');
    await expect(next).toBeEnabled();
    await next.click();

    // Sub-screen 2 (Display name). Next disabled until non-empty.
    await expect(next).toBeDisabled();
    await page.getByPlaceholder('SMA Crossover').fill('SMA Crossover');
    await expect(next).toBeEnabled();
    await next.click();

    // Sub-screens 3 (cooldown) and 4 (exit cooldown) are both optional — left blank, Next enabled.
    await next.click();
    await next.click();

    // Step 2 — Components. Next disabled until ≥1 component (AC-11).
    await expect(page.getByText('Step 2 — Components')).toBeVisible();
    await expect(next).toBeDisabled();
    await page.getByRole('button', { name: 'Add component' }).click();
    await expect(next).toBeEnabled();
    await next.click();

    // Step 3 — Rules. Next disabled until both rules non-empty (AC-11).
    await expect(page.getByText('Step 3 — Rules')).toBeVisible();
    await expect(next).toBeDisabled();

    // Switch both rule editors to JSON mode and type values (AC-9: JSON toggle).
    const jsonButtons = page.getByRole('tab', { name: 'JSON' });
    await jsonButtons.nth(0).click();
    await page.getByLabel('Entry rule JSON').fill('{"op":"and","conditions":[]}');
    await jsonButtons.nth(1).click();
    await page.getByLabel('Exit rule JSON').fill('{"op":"or","conditions":[]}');
    await expect(next).toBeEnabled();
    await next.click();

    // feature 097: no "Signal Params" step — Rules → Step 4 Review directly. Submit appears now
    // (no submit happened before, AC-1); a strategy's backtest score is technical-only.
    await expect(page.getByText('Step 4 — Review')).toBeVisible();
    await expect(page.getByText('Signal Params')).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Create Strategy' })).toBeVisible();
  });

  test('feature 132: wizard deny-list chips + signal_eligible toggle add/remove and submit', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    await page.goto('/insights/strategies/new');

    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await page.getByPlaceholder('e.g. sma_crossover').fill('deny_test');
    await next.click(); // → display name
    await page.getByPlaceholder('SMA Crossover').fill('Deny Test');
    await next.click(); // → cooldown
    await next.click(); // → exit cooldown (sub-screen 4 — deny-list editor lives here)

    // Add two chips (normalized uppercase), remove one, toggle signal-eligible on.
    await page.getByTestId('denied-input').fill('tsla');
    await page.getByTestId('denied-add').click();
    await page.getByTestId('denied-input').fill('nvda');
    await page.getByTestId('denied-add').click();
    await expect(page.getByTestId('denied-chip-TSLA')).toBeVisible();
    await expect(page.getByTestId('denied-chip-NVDA')).toBeVisible();
    await page.getByTestId('denied-chip-NVDA').getByRole('button', { name: 'Remove NVDA' }).click();
    await expect(page.getByTestId('denied-chip-NVDA')).toHaveCount(0);
    await page.getByTestId('signal-eligible-toggle').check();

    await next.click(); // → Step 2 Components
    await page.getByRole('button', { name: 'Add component' }).click();
    await next.click(); // → Step 3 Rules
    const jsonButtons = page.getByRole('tab', { name: 'JSON' });
    await jsonButtons.nth(0).click();
    await page.getByLabel('Entry rule JSON').fill('{"op":"and","conditions":[]}');
    await jsonButtons.nth(1).click();
    await page.getByLabel('Exit rule JSON').fill('{"op":"or","conditions":[]}');
    await next.click(); // → Step 4 Review
    await page.getByRole('button', { name: 'Create Strategy' }).click();

    await expect.poll(() => getCaptured()).not.toBeNull();
    const body = getCaptured() as {
      definition?: { deniedSymbols?: string[]; signalEligible?: boolean };
      updateMask?: unknown;
    };
    expect(body.definition?.deniedSymbols).toEqual(['TSLA']); // NVDA removed
    expect(body.definition?.signalEligible).toBe(true);
    expect(body.updateMask).toBeUndefined(); // wizard is a full replace, not a masked update
  });

  test('feature 198: wizard builds a fundamental operand (eps) and submits it (AC-8)', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    await page.goto('/insights/strategies/new');

    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await page.getByPlaceholder('e.g. sma_crossover').fill('fund_test');
    await next.click(); // → display name
    await page.getByPlaceholder('SMA Crossover').fill('Fundamental Test');
    await next.click(); // → cooldown
    await next.click(); // → exit cooldown
    await next.click(); // → Step 2 Components

    await page.getByRole('button', { name: 'Add component' }).click();
    await page.getByLabel('ref name').fill('pe');
    // Switch the component kind to Fundamental, then pick the eps metric (feature 198).
    await page
      .getByRole('combobox', { name: 'component kind' })
      .selectOption({ label: 'Fundamental metric' });
    await page
      .getByRole('combobox', { name: 'fundamental metric' })
      .selectOption({ label: 'eps — EPS' });

    await next.click(); // → Step 3 Rules
    const jsonButtons = page.getByRole('tab', { name: 'JSON' });
    await jsonButtons.nth(0).click();
    await page.getByLabel('Entry rule JSON').fill('{"op":"and","conditions":[]}');
    await jsonButtons.nth(1).click();
    await page.getByLabel('Exit rule JSON').fill('{"op":"or","conditions":[]}');
    await next.click(); // → Step 4 Review
    await page.getByRole('button', { name: 'Create Strategy' }).click();

    await expect.poll(() => getCaptured()).not.toBeNull();
    const body = getCaptured() as {
      definition?: {
        components?: Array<{ kind?: string; refName?: string; fundamentalMetric?: string }>;
      };
    };
    const comp = body.definition?.components?.find((c) => c.refName === 'pe');
    expect(comp?.kind).toBe('COMPONENT_KIND_FUNDAMENTAL');
    expect(comp?.fundamentalMetric).toBe('eps');
  });

  test('server validation error shows inline with a Go to Step link (AC-13)', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/new');

    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await page.getByPlaceholder('e.g. sma_crossover').fill('invalid_ref'); // sentinel → mock errors
    await next.click(); // sub-screen 2 — display name
    await page.getByPlaceholder('SMA Crossover').fill('Invalid Ref Strategy');
    await next.click(); // sub-screen 3 — cooldown
    await next.click(); // sub-screen 4 — exit cooldown
    await next.click(); // → Step 2 — Components

    await page.getByRole('button', { name: 'Add component' }).click();
    await next.click();

    const jsonButtons = page.getByRole('tab', { name: 'JSON' });
    await jsonButtons.nth(0).click();
    await page.getByLabel('Entry rule JSON').fill('{"op":"and","conditions":[]}');
    await jsonButtons.nth(1).click();
    await page.getByLabel('Exit rule JSON').fill('{"op":"or","conditions":[]}');
    await next.click();

    await page.getByRole('button', { name: 'Create Strategy' }).click();

    // The mock returns an InvalidArgument with a ref message → inline error + step link.
    await expect(page.getByText(/ref_name/)).toBeVisible({ timeout: 10000 });
    await expect(page.getByRole('button', { name: /Go to Step/ })).toBeVisible();
  });

  test('edit page pre-populates and strategy_id is read-only (ACs 2, 8)', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/strat-edit-001/edit');

    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const idInput = page.getByPlaceholder('e.g. sma_crossover');
    await expect(idInput).toHaveValue('strat-edit-001');
    await expect(idInput).toBeDisabled();
  });

  test('formula picker filters by substring (AC-7)', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/new');

    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await page.getByPlaceholder('e.g. sma_crossover').fill('with_formula');
    await next.click(); // sub-screen 2 — display name
    await page.getByPlaceholder('SMA Crossover').fill('With Formula');
    await next.click(); // sub-screen 3 — cooldown
    await next.click(); // sub-screen 4 — exit cooldown
    await next.click(); // → Step 2 — Components

    await page.getByRole('button', { name: 'Add component' }).click();
    // Switch the component kind to Custom formula to reveal the picker.
    await page.getByLabel('component kind').selectOption({ label: 'Custom formula' });

    // The formula field suggests every formula by name.
    const formula = page.getByRole('combobox', { name: 'Formula', exact: true });
    const suggestions = page.getByTestId('component').locator('datalist option');
    await expect(suggestions).toHaveCount(FORMULAS.length);
    await expect(page.locator('datalist option[value="RSI Divergence"]')).toBeAttached();
    await expect(page.locator('datalist option[value="MACD Cross"]')).toBeAttached();
    // Typing narrows the suggestions to the names that contain it.
    await formula.fill('RSI');
    await expect(suggestions).toHaveCount(1);
    await expect(page.locator('datalist option[value="MACD Cross"]')).toHaveCount(0);
    // A whole name chooses the formula: its id stands under the field.
    await formula.fill('RSI Divergence');
    await expect(page.getByText('Formula ID: f-rsi')).toBeVisible();
  });

  test('fundamentals-input formula shows the read-only hint; an ordinary formula does not (feature 200)', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/new');

    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await page.getByPlaceholder('e.g. sma_crossover').fill('with_fundamentals');
    await next.click(); // → display name
    await page.getByPlaceholder('SMA Crossover').fill('With Fundamentals');
    await next.click(); // → cooldown
    await next.click(); // → exit cooldown
    await next.click(); // → Step 2 Components

    await page.getByRole('button', { name: 'Add component' }).click();
    await page.getByLabel('component kind').selectOption({ label: 'Custom formula' });

    const hint = page.getByText(/Fundamentals input —/);
    const formula = page.getByRole('combobox', { name: 'Formula', exact: true });

    // Pick the fundamentals-declaring formula → the read-only hint appears.
    await formula.fill('Value Quality');
    await expect(hint).toBeVisible();

    // Switch to an ordinary (RSI) formula → no hint (fundamentalInputs empty).
    await formula.fill('RSI Divergence');
    await expect(hint).toHaveCount(0);
  });
});

/**
 * Feature 069 — re-entry cooldown reachability through the wizard (AC-11).
 * Presence-honest semantics: blank → key OMITTED (server default 31 drives the gate);
 * "0" → cooldownDays: 0 (explicit no-cooldown); an unset strategy edited on an unrelated field
 * must NOT gain cooldown_days: 0. No "0 → 31" collapse is asserted anywhere.
 */
test.describe('Strategy authoring — re-entry cooldown (feature 069)', () => {
  test('create with a blank cooldown omits cooldownDays from the payload', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    await page.goto('/insights/strategies/new');
    await fillToReview(page, 'cool_blank', 'Cool Blank', ''); // blank cooldown
    await page.getByRole('button', { name: 'Create Strategy' }).click();
    await expect.poll(getCaptured).not.toBeNull();
    const def = getCaptured()!.definition as Record<string, unknown>;
    expect(def.cooldownDays).toBeUndefined();
  });

  test('create with an explicit 0 sends cooldownDays: 0', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    await page.goto('/insights/strategies/new');
    await fillToReview(page, 'cool_zero', 'Cool Zero', '0'); // explicit no-cooldown
    await page.getByRole('button', { name: 'Create Strategy' }).click();
    await expect.poll(getCaptured).not.toBeNull();
    const def = getCaptured()!.definition as Record<string, unknown>;
    expect(def.cooldownDays).toBe(0);
  });

  test('a negative cooldown blocks advancing past Step 1', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/new');
    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await page.getByPlaceholder('e.g. sma_crossover').fill('cool_neg');
    await next.click(); // sub-screen 2 — display name
    await page.getByPlaceholder('SMA Crossover').fill('Cool Neg');
    await next.click(); // sub-screen 3 — cooldown
    await page.getByPlaceholder('31 (default)').fill('-5');
    await expect(page.getByText('cooldown days must be a non-negative integer')).toBeVisible();
    await expect(next).toBeDisabled();
  });

  test('edit pre-populates a non-default cooldown (AC-11)', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/strat-cooldown-14/edit');
    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await next.click(); // sub-screen 2 — display name (pre-populated)
    await next.click(); // sub-screen 3 — cooldown
    await expect(page.getByPlaceholder('31 (default)')).toHaveValue('14');
  });

  test('editing an unset strategy on an unrelated field does not write cooldownDays', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    await page.goto('/insights/strategies/strat_unset/edit'); // getStrategy leaves cooldown unset
    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await next.click(); // sub-screen 2 — display name
    // Change an unrelated field (display name) and continue.
    await page.getByPlaceholder('SMA Crossover').fill('Renamed Only');
    await next.click(); // sub-screen 3 — cooldown
    await expect(page.getByPlaceholder('31 (default)')).toHaveValue(''); // stays blank
    await next.click(); // sub-screen 4 — exit cooldown
    await next.click(); // → Step 2 (component pre-populated)
    await next.click(); // Step 3 (rules pre-populated)
    await next.click(); // Step 4 (Review — feature 097: no Signal Params step)
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await expect.poll(getCaptured).not.toBeNull();
    const def = getCaptured()!.definition as Record<string, unknown>;
    expect(def.cooldownDays).toBeUndefined();
  });

  // feature 097 — the decisive ANALYSIS-3 regression guard: editing a strategy that has
  // signal_params.symbols and saving preserves those symbols (the wizard no longer rewrites
  // signal_params wholesale, so the live-loop symbol universe is not clobbered).
  test('editing a strategy preserves signal_params.symbols on save', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    // strat_signal_universe/edit → getStrategy returns signal_params: { symbols: ["AAPL","MSFT"] }.
    await page.goto('/insights/strategies/strat_signal_universe/edit');
    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await next.click(); // sub-screen 2 — display name
    // Change only the display name, then walk to Review and save.
    await page.getByPlaceholder('SMA Crossover').fill('Universe Renamed');
    await next.click(); // sub-screen 3 — cooldown
    await next.click(); // sub-screen 4 — exit cooldown
    await next.click(); // → Step 2
    await next.click(); // Step 3
    await next.click(); // Step 4 Review
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await expect.poll(getCaptured).not.toBeNull();
    const def = getCaptured()!.definition as Record<string, unknown>;
    const signalParams = def.signalParams as { symbols?: unknown } | undefined;
    expect(signalParams?.symbols).toEqual(['AAPL', 'MSFT']);
  });
});

test.describe('Strategy authoring — exit cooldown (feature 116)', () => {
  test('create with a blank exit cooldown omits exitCooldownDays from the payload', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    await page.goto('/insights/strategies/new');
    await fillToReview(page, 'exit_blank', 'Exit Blank', '', ''); // blank exit cooldown
    await page.getByRole('button', { name: 'Create Strategy' }).click();
    await expect.poll(getCaptured).not.toBeNull();
    const def = getCaptured()!.definition as Record<string, unknown>;
    expect(def.exitCooldownDays).toBeUndefined();
  });

  test('create with an explicit 0 sends exitCooldownDays: 0', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    await page.goto('/insights/strategies/new');
    await fillToReview(page, 'exit_zero', 'Exit Zero', '', '0'); // explicit no minimum hold
    await page.getByRole('button', { name: 'Create Strategy' }).click();
    await expect.poll(getCaptured).not.toBeNull();
    const def = getCaptured()!.definition as Record<string, unknown>;
    expect(def.exitCooldownDays).toBe(0);
  });

  test('a negative exit cooldown blocks advancing past Step 1', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/new');
    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await page.getByPlaceholder('e.g. sma_crossover').fill('exit_neg');
    await next.click(); // sub-screen 2 — display name
    await page.getByPlaceholder('SMA Crossover').fill('Exit Neg');
    await next.click(); // sub-screen 3 — cooldown
    await next.click(); // sub-screen 4 — exit cooldown
    await page.getByPlaceholder('0 (default)').fill('-5');
    await expect(page.getByText('exit cooldown days must be a non-negative integer')).toBeVisible();
    await expect(next).toBeDisabled();
  });

  test('edit pre-populates a non-default exit cooldown', async ({ page }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    await page.goto('/insights/strategies/strat-exit-cooldown-7/edit');
    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await next.click(); // sub-screen 2 — display name
    await next.click(); // sub-screen 3 — cooldown
    await next.click(); // sub-screen 4 — exit cooldown
    await expect(page.getByPlaceholder('0 (default)')).toHaveValue('7');
  });

  test('editing an unset strategy on an unrelated field does not write exitCooldownDays', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await stubListFormulas(page);
    const getCaptured = await captureManageStrategy(page);
    await page.goto('/insights/strategies/strat_unset/edit'); // getStrategy leaves exit cooldown unset
    await expect(page.getByText('Step 1 — Identity')).toBeVisible({ timeout: 10000 });
    const next = page.getByRole('button', { name: 'Next', exact: true });
    await next.click(); // sub-screen 2 — display name
    // Change an unrelated field (display name) and continue.
    await page.getByPlaceholder('SMA Crossover').fill('Renamed Only');
    await next.click(); // sub-screen 3 — cooldown
    await next.click(); // sub-screen 4 — exit cooldown
    await expect(page.getByPlaceholder('0 (default)')).toHaveValue(''); // stays blank
    await next.click(); // → Step 2 (component pre-populated)
    await next.click(); // Step 3 (rules pre-populated)
    await next.click(); // Step 4 (Review — feature 097: no Signal Params step)
    await page.getByRole('button', { name: 'Save Changes' }).click();
    await expect.poll(getCaptured).not.toBeNull();
    const def = getCaptured()!.definition as Record<string, unknown>;
    expect(def.exitCooldownDays).toBeUndefined();
  });
});

test.describe('Strategies list — handoff fidelity (feature 083)', () => {
  test('renders the aggregate stat row and the Active/Paused/Off state badges', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto('/insights/strategies');
    // Aggregate stat row.
    await expect(page.getByText('Active strategies')).toBeVisible({ timeout: 8000 });
    await expect(page.getByText('Blended score')).toBeVisible();
    // State vocabulary (never Live/Paper) — the mock carries active+liveEnabled and active-only defs.
    await expect(page.getByText('Active', { exact: true }).first()).toBeVisible();
    await expect(page.getByText('Paused', { exact: true }).first()).toBeVisible();
    // Analytics table (GetStrategyAnalytics per row): Signals 30d / Hit rate / Expectancy columns.
    await expect(page.getByRole('columnheader', { name: 'Hit rate' })).toBeVisible();
    await expect(page.getByRole('columnheader', { name: 'Expectancy' })).toBeVisible();
    // Mock analytics: signals30d 42, hit rate 62%, expectancy +0.35.
    const firstRow = page.getByRole('row').filter({ hasText: '62%' }).first();
    await expect(firstRow).toContainText('42');
    await expect(firstRow).toContainText('+0.35');
  });
});

test.describe('Row menu confirm flow (feature 350)', () => {
  const LIST_DEFINITIONS =
    '**/insights/api/xstockstrat.analysis.v1.AnalysisService/ListStrategyDefinitions';

  async function expectOtherRowMenuOpensOnOneClick(page: Page) {
    await page.getByTestId('actions-strat-live-002').click();
    await expect(page.getByRole('menuitem', { name: 'Edit', exact: true })).toBeVisible();
  }

  test('@AC-6 dismissing Deactivate closes the menu and the page answers the first click', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto('/insights/strategies');
    await page.getByTestId('actions-strat-live-001').click();
    await page.getByRole('menuitem', { name: 'Deactivate', exact: true }).click();
    await page
      .getByRole('alertdialog')
      .getByRole('button', { name: 'Cancel', exact: true })
      .click();

    await expectRowMenuSettled(page);
    await expectOtherRowMenuOpensOnOneClick(page);
  });

  test('@AC-6 @AC-9 confirming Deactivate keeps focus on the same row trigger while the list reloads', async ({
    page,
  }) => {
    let deactivated = false;
    await page.route(LIST_DEFINITIONS, (route) => {
      const definitions = STRATEGY_DEFINITIONS.map((d) =>
        deactivated && d === STRATEGY_DEF_LIVE ? { ...d, active: false } : d,
      );
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ definitions, totalCount: definitions.length }),
      });
    });
    await addAdminCookie(page);
    await page.goto('/insights/strategies');
    const trigger = page.getByTestId('actions-strat-live-001');
    await openMarkedRowMenu(trigger);
    await page.getByRole('menuitem', { name: 'Deactivate', exact: true }).click();
    deactivated = true;
    await page
      .getByRole('alertdialog')
      .getByRole('button', { name: 'Confirm', exact: true })
      .click();

    const row = page.getByRole('row', { name: /strat-live-001/ });
    await expect(row.getByText('Off', { exact: true })).toBeVisible();
    await expectRowMenuSettled(page);
    await expectFocusOnMarkedTrigger(page);
    await expect(trigger).toHaveAccessibleName('Actions for strat-live-001');
    await expectOtherRowMenuOpensOnOneClick(page);
  });
});
