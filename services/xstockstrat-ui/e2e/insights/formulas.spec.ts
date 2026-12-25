import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { FORMULAS, FORMULA_FUNDAMENTALS, FUNDAMENTALS_AAPL } from '../fixtures';

/**
 * The formula list and the formula workspace (`/insights/formulas`).
 *
 * The mock backend (globalSetup, port 9092) does not mock IndicatorsService, so its calls are stubbed
 * at the browser level with page.route().
 */

const INDICATORS = '**/xstockstrat.indicators.v1.IndicatorsService';

async function stubListFormulas(page: Page) {
  await page.route(`${INDICATORS}/ListFormulas`, (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({ formulas: FORMULAS, totalCount: FORMULAS.length }),
    }),
  );
}

/** Captures what a run sends, and answers it as passed. */
async function captureExecute(page: Page) {
  const sent: { formulaSource?: string; inputData?: Record<string, number> }[] = [];
  await page.route(`${INDICATORS}/ExecuteFormula`, async (route) => {
    sent.push(JSON.parse(route.request().postData() ?? '{}'));
    await route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({ success: true, parameterErrors: [] }),
    });
  });
  return sent;
}

const codeEditor = (page: Page) => page.locator('[data-slot="formula-editor"]');
const run = (page: Page) => page.getByRole('button', { name: 'Run', exact: true });

test.describe('Formula management UI', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
  });

  test('formulas list page renders returned formulas', async ({ page }) => {
    await stubListFormulas(page);
    await page.goto('/insights/formulas');
    await expect(page.getByRole('heading', { level: 1, name: 'Formulas' })).toBeVisible();
    await expect(page.getByText('RSI Divergence')).toBeVisible();
    await expect(page.getByRole('link', { name: 'New Formula' })).toHaveAttribute(
      'href',
      '/insights/formulas/new',
    );
  });

  test('a row leads to the formula page by its link, with Enter (FR-5 keyboard activation)', async ({
    page,
  }) => {
    await stubListFormulas(page);
    await page.goto('/insights/formulas');
    const link = page.getByRole('link', { name: 'RSI Divergence' });
    await expect(link).toBeVisible();
    await link.focus();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/\/insights\/formulas\/f-rsi/);
  });

  test('the search narrows the list and says when nothing matches', async ({ page }) => {
    await stubListFormulas(page);
    await page.goto('/insights/formulas');
    await page.getByLabel('Search formulas').fill('macd');
    await expect(page.getByRole('link', { name: 'MACD Cross' })).toBeVisible();
    await expect(page.getByRole('link', { name: 'RSI Divergence' })).toHaveCount(0);
    await page.getByLabel('Search formulas').fill('no such formula');
    await expect(page.getByText('No formulas match your search.')).toBeVisible();
  });

  test('AC-24: the formulas list renders no Public visibility column, badge or filter', async ({
    page,
  }) => {
    await stubListFormulas(page);
    await page.goto('/insights/formulas');
    await expect(page.getByText('RSI Divergence')).toBeVisible();
    await expect(page.getByRole('columnheader', { name: 'Visibility' })).toHaveCount(0);
    await expect(page.getByText('Public', { exact: true })).toHaveCount(0);
    await expect(page.getByText('Private', { exact: true })).toHaveCount(0);
    await expect(page.getByText('Public only')).toHaveCount(0);
  });

  test('AC-24: the formula editor renders no Public checkbox or visibility badge', async ({
    page,
  }) => {
    await page.goto('/insights/formulas/new');
    await expect(page.getByRole('button', { name: 'Create formula' })).toBeVisible();
    await expect(page.getByRole('checkbox', { name: /public/i })).toHaveCount(0);
    await expect(page.getByText(/visible to all users/i)).toHaveCount(0);
    await expect(page.getByText('Public', { exact: true })).toHaveCount(0);
    await expect(page.getByText('Private', { exact: true })).toHaveCount(0);
  });

  test('new formula page renders the create form', async ({ page }) => {
    await page.goto('/insights/formulas/new');
    await expect(page.getByRole('heading', { level: 1, name: 'New formula' })).toBeVisible();
    await expect(page.getByLabel('Name', { exact: true })).toBeVisible();
    // Nothing to save until the formula has a name.
    await expect(page.getByRole('button', { name: 'Create formula' })).toBeDisabled();
    await page.getByLabel('Name', { exact: true }).fill('Mine');
    await expect(page.getByRole('button', { name: 'Create formula' })).toBeEnabled();
  });

  test('system formula detail page is read-only (no Save/Delete)', async ({ page }) => {
    // GetFormula answers the FormulaDefinition itself, not a wrapper.
    await page.route(`${INDICATORS}/GetFormula`, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          formulaId: 'sys-001',
          name: 'Fundamentals Value+Quality Composite (v1)',
          description: 'Built-in scoring formula',
          source: 'result = {"value": 1.0}',
          author: 'system',
          parameters: [],
          outputs: [],
        }),
      }),
    );
    await page.goto('/insights/formulas/sys-001');
    await expect(page.getByText('Read-only · system formula')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Save' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: 'Delete' })).toHaveCount(0);
    await expect(page.getByLabel('Name', { exact: true })).toBeDisabled();
    await expect(page.getByRole('link', { name: 'Back' })).toHaveAttribute(
      'href',
      '/insights/formulas',
    );
  });

  test('Delete asks first and deletes on Confirm', async ({ page }) => {
    await page.route(`${INDICATORS}/GetFormula`, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ ...FORMULAS[0], source: 'result = {"value": 1.0}' }),
      }),
    );
    await stubListFormulas(page);
    let deleted: { formulaId?: string } | undefined;
    await page.route(`${INDICATORS}/DeleteFormula`, async (route) => {
      deleted = JSON.parse(route.request().postData() ?? '{}');
      await route.fulfill({ contentType: 'application/json', body: '{}' });
    });
    await page.goto(`/insights/formulas/${FORMULAS[0].formulaId}`);
    await page.getByRole('button', { name: 'Delete', exact: true }).click();
    const dialog = page.getByRole('alertdialog', { name: 'Delete formula' });
    await expect(dialog).toContainText('Delete this formula? This cannot be undone.');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await expect(dialog).toBeHidden();
    expect(deleted).toBeUndefined();

    await page.getByRole('button', { name: 'Delete', exact: true }).click();
    await dialog.getByRole('button', { name: 'Confirm' }).click();
    await expect(page).toHaveURL('/insights/formulas');
    expect(deleted?.formulaId).toBe(FORMULAS[0].formulaId);
  });
});

test.describe('Formula code editor', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
  });

  test('the code editor loads over the textarea, and what is typed in it is what runs', async ({
    page,
  }) => {
    const sent = await captureExecute(page);
    await page.goto('/insights/formulas/new');
    await expect(codeEditor(page)).toHaveAttribute('data-state', 'ready', { timeout: 20000 });
    await expect(page.locator('.monaco-editor').first()).toBeVisible();
    await expect(page.getByRole('textbox', { name: 'Formula (Python)' })).toHaveCount(1);

    await page.locator('.monaco-editor .view-lines').click();
    await page.keyboard.press('ControlOrMeta+a');
    await page.keyboard.type('x = 41 + 1');
    await run(page).click();
    await expect.poll(() => sent[0]?.formulaSource).toBe('x = 41 + 1');
  });

  test('the editor follows the page between light and dark', async ({ page }) => {
    await page.emulateMedia({ colorScheme: 'dark' });
    await page.goto('/insights/formulas/new');
    await expect(codeEditor(page)).toHaveAttribute('data-state', 'ready', { timeout: 20000 });
    const editor = page.locator('.monaco-editor').first();
    await expect(editor).toHaveClass(/vs-dark/);
    await page.emulateMedia({ colorScheme: 'light' });
    await expect(editor).not.toHaveClass(/vs-dark/);
  });

  test('a starter template replaces the code in the loaded editor', async ({ page }) => {
    const sent = await captureExecute(page);
    await page.goto('/insights/formulas/new');
    await expect(codeEditor(page)).toHaveAttribute('data-state', 'ready', { timeout: 20000 });
    await page.getByRole('tab', { name: 'Templates' }).click();
    await page
      .getByRole('button', { name: /^Load / })
      .nth(1)
      .click();
    await run(page).click();
    await expect.poll(() => sent.length).toBe(1);
    await expect(page.locator('.monaco-editor .view-lines')).toContainText(
      (sent[0].formulaSource ?? '').split('\n')[0].trim(),
    );
  });

  test('with the editor blocked, the textarea alone edits and runs the formula', async ({
    page,
  }) => {
    // The editor's chunks are the only scripts that carry its class name.
    await page.route('**/_app/immutable/**/*.js', async (route) => {
      const response = await route.fetch();
      if ((await response.text()).includes('monaco-editor')) return route.abort();
      return route.fulfill({ response });
    });
    const sent = await captureExecute(page);
    await page.goto('/insights/formulas/new');
    const textarea = page.getByRole('textbox', { name: 'Formula (Python)' });
    await expect(textarea).toBeVisible();
    await expect(textarea).toHaveValue(/result/);
    await page.getByLabel('Name', { exact: true }).fill('Plain');
    await textarea.fill('result = {"value": 7}');
    await run(page).click();
    await expect.poll(() => sent[0]?.formulaSource).toBe('result = {"value": 7}');
    // It never becomes the code editor.
    await expect(codeEditor(page)).toHaveAttribute('data-state', 'plain');
    await expect(page.locator('.monaco-editor')).toHaveCount(0);
    await expect(textarea).toHaveValue('result = {"value": 7}');
  });
});

/**
 * The 11-entry FundamentalMetric catalog the ListFundamentalMetrics RPC returns (feature 205). enum
 * NAME-strings match Connect-JSON's repeated-enum wire encoding; meanings mirror the indicators
 * handler's _FUNDAMENTAL_METRIC_MEANING. Single consumer (this spec) — inline per C-13.
 */
const FUNDAMENTAL_METRICS_CATALOG = {
  metrics: [
    { metric: 'FUNDAMENTAL_METRIC_MARKET_CAP', dataKey: 'market_cap', meaning: 'Market cap' },
    { metric: 'FUNDAMENTAL_METRIC_PE_RATIO', dataKey: 'pe_ratio', meaning: 'P/E ratio' },
    { metric: 'FUNDAMENTAL_METRIC_PB_RATIO', dataKey: 'pb_ratio', meaning: 'P/B ratio' },
    {
      metric: 'FUNDAMENTAL_METRIC_DIVIDEND_YIELD',
      dataKey: 'dividend_yield',
      meaning: 'Dividend yield',
    },
    { metric: 'FUNDAMENTAL_METRIC_EPS', dataKey: 'eps', meaning: 'EPS' },
    { metric: 'FUNDAMENTAL_METRIC_BETA', dataKey: 'beta', meaning: 'Beta' },
    { metric: 'FUNDAMENTAL_METRIC_ROE', dataKey: 'roe', meaning: 'ROE' },
    {
      metric: 'FUNDAMENTAL_METRIC_DEBT_TO_EQUITY',
      dataKey: 'debt_to_equity',
      meaning: 'Debt/equity',
    },
    { metric: 'FUNDAMENTAL_METRIC_PRICE', dataKey: 'price', meaning: 'Price' },
    { metric: 'FUNDAMENTAL_METRIC_YEAR_HIGH', dataKey: 'year_high', meaning: '52-week high' },
    { metric: 'FUNDAMENTAL_METRIC_YEAR_LOW', dataKey: 'year_low', meaning: '52-week low' },
  ],
};

async function stubCatalog(page: Page) {
  await page.route(`${INDICATORS}/ListFundamentalMetrics`, (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify(FUNDAMENTAL_METRICS_CATALOG),
    }),
  );
}

async function stubGetFundamentalsFormula(page: Page) {
  await page.route(`${INDICATORS}/GetFormula`, (route) =>
    route.fulfill({ contentType: 'application/json', body: JSON.stringify(FORMULA_FUNDAMENTALS) }),
  );
}

test.describe('Formula fundamental inputs (feature 205)', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
    await stubCatalog(page);
  });

  test('AC-4: the fundamental-input picker lists all 11 metrics', async ({ page }) => {
    await page.goto('/insights/formulas/new');
    await page.getByRole('button', { name: 'Add fundamental input' }).click();
    const picker = page.getByLabel('fundamental input 0', { exact: true });
    await expect(picker.locator('option:not([disabled])')).toHaveCount(11);
  });

  test('AC-2: saving a formula sends the selected metric as a NAME-string', async ({ page }) => {
    let registerBody: { fundamentalInputs?: string[] } | null = null;
    await page.route(`${INDICATORS}/RegisterFormula`, async (route) => {
      registerBody = JSON.parse(route.request().postData() ?? '{}');
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ formulaId: 'f-new' }),
      });
    });
    await page.goto('/insights/formulas/new');
    await page.getByLabel('Name', { exact: true }).fill('Value screen');
    await page.getByRole('button', { name: 'Add fundamental input' }).click();
    const picker = page.getByLabel('fundamental input 0', { exact: true });
    await expect(picker.locator('option:not([disabled])')).toHaveCount(11);
    await picker.selectOption({ label: 'P/E ratio' });
    await page.getByRole('button', { name: 'Create formula' }).click();
    await expect
      .poll(() => registerBody?.fundamentalInputs)
      .toEqual(['FUNDAMENTAL_METRIC_PE_RATIO']);
    await expect(page).toHaveURL('/insights/formulas/f-new');
  });

  test('AC-3: opening a fundamentals formula shows its metrics selected', async ({ page }) => {
    await stubGetFundamentalsFormula(page);
    await page.goto(`/insights/formulas/${FORMULA_FUNDAMENTALS.formulaId}`);
    // fundamentalInputs = [PE_RATIO, ROE] → the two pickers show those meanings chosen.
    await expect(
      page.getByLabel('fundamental input 0', { exact: true }).locator('option:checked'),
    ).toHaveText('P/E ratio');
    await expect(
      page.getByLabel('fundamental input 1', { exact: true }).locator('option:checked'),
    ).toHaveText('ROE');
  });

  test('AC-5: running a fundamentals formula sends snake_case data-keys in input_data', async ({
    page,
  }) => {
    await stubGetFundamentalsFormula(page);
    const sent = await captureExecute(page);
    await page.goto(`/insights/formulas/${FORMULA_FUNDAMENTALS.formulaId}`);
    await page.getByLabel('P/E ratio (pe_ratio)').fill('12.5');
    await page.getByLabel('ROE (roe)').fill('0.3');
    await run(page).click();
    await expect.poll(() => sent[0]?.inputData).toEqual({ pe_ratio: 12.5, roe: 0.3 });
  });

  test('310 AC-3: a run that never assigns result shows the failure and its error', async ({
    page,
  }) => {
    await stubGetFundamentalsFormula(page);
    await page.route(`${INDICATORS}/ExecuteFormula`, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          success: false,
          error: 'formula did not assign result',
          exitReason: 'SANDBOX_EXIT_REASON_RUNTIME_ERROR',
          parameterErrors: [],
        }),
      }),
    );
    await page.goto(`/insights/formulas/${FORMULA_FUNDAMENTALS.formulaId}`);
    await expect(page.getByTestId('fundamentals-grid')).toBeVisible();
    await run(page).click();
    await expect(page.getByText('Failed', { exact: true })).toBeVisible();
    await expect(page.getByText('Runtime error', { exact: true })).toBeVisible();
    await expect(page.getByText('formula did not assign result', { exact: true })).toBeVisible();
  });

  test('AC-6: symbol-prefill fills the grid from GetFundamentalsMulti, never NaN', async ({
    page,
  }) => {
    await stubGetFundamentalsFormula(page);
    await page.goto(`/insights/formulas/${FORMULA_FUNDAMENTALS.formulaId}`);
    await page.getByLabel('Prefill symbol').fill('AAPL');
    await page.getByRole('button', { name: 'Load fundamentals' }).click();
    await expect(page.getByLabel('P/E ratio (pe_ratio)')).toHaveValue(
      String(FUNDAMENTALS_AAPL.peRatio),
    );
    // A metric the provider lacks is blank, never NaN (fails.md:86).
    for (const label of ['P/E ratio (pe_ratio)', 'ROE (roe)']) {
      await expect(page.getByLabel(label)).not.toHaveValue('NaN');
    }
  });
});

test.describe('Formula run result', () => {
  test('a numeric series is a named image with its values in a table; another value is JSON', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.route(`${INDICATORS}/ExecuteFormula`, (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({
          success: true,
          exitReason: 'SANDBOX_EXIT_REASON_SUCCESS',
          executionMs: '12',
          output: { value: [1, 2.5, 4], label: 'ok' },
          stdout: 'printed',
          parameterErrors: [],
        }),
      }),
    );
    await page.goto('/insights/formulas/new');
    await run(page).click();
    const result = page.getByTestId('formula-run-result');
    await expect(result.getByText('Passed', { exact: true })).toBeVisible();
    await expect(result.getByText('Success', { exact: true })).toBeVisible();
    await expect(result.getByText('12 ms')).toBeVisible();
    await expect(result.getByRole('img', { name: 'Output value' })).toBeVisible();
    await expect(result.getByText('3 pts · last 4')).toBeVisible();
    await result.getByText('Chart data', { exact: true }).click();
    const data = result.getByRole('region', { name: 'Chart data: Output value' });
    await expect(data.getByRole('row')).toHaveCount(4);
    await expect(data.getByRole('row').nth(2)).toContainText('2.5');
    await expect(page.getByTestId('formula-output-label')).toContainText('"ok"');
    await expect(result.getByText('printed')).toBeVisible();
  });
});
