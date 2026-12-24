import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';
import {
  expectFocusOnMarkedTrigger,
  expectRowMenuSettled,
  openMarkedRowMenu,
} from '../helpers/rowMenu';
import { toast } from '../helpers/toast';
import {
  SOURCE_TEMPLATE_MEDIATED_WEBSITE,
  STRATEGY_TEMPLATE_MEANREV,
  STRATEGY_TEMPLATE_SYSTEM,
} from '../fixtures';

const ANALYSIS_BFF = '**/config-ui/api/xstockstrat.analysis.v1.AnalysisService';
const INDICATORS_BFF = '**/config-ui/api/xstockstrat.indicators.v1.IndicatorsService';

/**
 * Feature 335 (AC-29): the admin template catalog shows a platform-seeded template as read-only. The shared
 * mock serves one template per kind, so this spec overrides the strategy list itself.
 */
const ADMIN_TEMPLATE = {
  ...STRATEGY_TEMPLATE_MEANREV,
  meta: { ...STRATEGY_TEMPLATE_MEANREV.meta, templateId: 'tpl-admin-custom' },
};

test.describe('Template authoring (/config-ui/templates)', () => {
  test('a system template shows a System badge and no Edit / Retire', async ({ page }) => {
    await addAdminCookie(page);
    await page.route(`${ANALYSIS_BFF}/ListTemplates`, (route) =>
      route.fulfill({ json: { templates: [STRATEGY_TEMPLATE_SYSTEM, ADMIN_TEMPLATE] } }),
    );
    await page.goto('/config-ui/templates');
    await expect(page.getByRole('heading', { level: 1, name: 'Templates' })).toBeVisible();
    await page.getByRole('tab', { name: 'Strategy', exact: true }).click();

    // @AC-12: the selected tab carries a background the unselected one does not.
    const unselectedFill = await page
      .getByRole('tab', { name: 'Formula', exact: true })
      .evaluate((el) => getComputedStyle(el).backgroundColor);
    const strategyTab = page.getByRole('tab', { name: 'Strategy', exact: true });
    await expect(strategyTab).toHaveAttribute('aria-selected', 'true');
    await expect(strategyTab).not.toHaveCSS('background-color', unselectedFill);

    const systemRow = page.getByRole('row', { name: /tpl-quality_dip_buyer/ });
    await expect(systemRow.getByText('System', { exact: true })).toBeVisible();
    await expect(systemRow.getByRole('button', { name: /Actions for template/ })).toHaveCount(0);

    const adminRow = page.getByRole('row', { name: /tpl-admin-custom/ });
    await adminRow.getByRole('button', { name: /Actions for template/ }).click();
    await expect(page.getByRole('menuitem', { name: 'Edit', exact: true })).toBeVisible();
    await expect(page.getByRole('menuitem', { name: 'Retire', exact: true })).toBeVisible();
  });

  test('a non-admin who opens the address sees the admin-only notice', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/config-ui/templates');
    await expect(page.getByText('Admin only')).toBeVisible();
    await expect(page.getByRole('tab')).toHaveCount(0);
  });

  test('New opens the form in a sheet, refuses a blank ID in its field, and creates the template', async ({
    page,
  }) => {
    await addAdminCookie(page);
    const sent: Record<string, unknown>[] = [];
    await page.route(`${INDICATORS_BFF}/ManageTemplate`, (route) => {
      sent.push(route.request().postDataJSON());
      return route.fulfill({ json: {} });
    });
    await page.goto('/config-ui/templates');
    await page.getByRole('link', { name: 'New formula template' }).click();
    const sheet = page.getByRole('dialog', { name: 'New formula template' });
    await expect(page).toHaveURL('/config-ui/templates/formula/new');
    await expect(sheet.getByLabel('Template ID', { exact: true })).toBeEditable();

    await sheet.getByLabel('Warm-up period (bars)').fill('1.5');
    await sheet.getByRole('button', { name: 'Save template' }).click();
    await expect(sheet.getByText('Enter a template ID')).toBeVisible();

    await sheet.getByLabel('Template ID', { exact: true }).fill('tpl-new');
    await sheet.getByRole('button', { name: 'Save template' }).click();
    await expect(sheet.getByText('Warm-up period must be a non-negative integer')).toBeVisible();
    expect(sent).toEqual([]);

    await sheet.getByLabel('Name', { exact: true }).fill('New formula');
    await sheet.getByLabel('Formula source').fill('result = {"value": 1.0}');
    await sheet.getByLabel('Warm-up period (bars)').fill('5');
    await sheet.getByRole('button', { name: 'Save template' }).click();
    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Template saved')).toBeVisible();
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatchObject({
      operation: 'TEMPLATE_OPERATION_CREATE',
      template: {
        meta: { templateId: 'tpl-new', kind: 'TEMPLATE_KIND_FORMULA', name: 'New formula' },
        payload: { source: 'result = {"value": 1.0}', warmupPeriod: 5 },
      },
    });
  });

  test('the New and Edit forms have their own pages; an unknown kind is not found', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto('/config-ui/templates/strategy/new');
    await expect(
      page.getByRole('heading', { level: 1, name: 'New strategy template' }),
    ).toBeVisible();
    await expect(page.getByLabel('Entry rule')).toBeVisible();

    await page.goto(
      `/config-ui/templates/strategy/${STRATEGY_TEMPLATE_MEANREV.meta.templateId}/edit`,
    );
    await expect(
      page.getByRole('heading', { level: 1, name: 'Edit strategy template' }),
    ).toBeVisible();
    const templateId = page.getByLabel('Template ID', { exact: true });
    await expect(templateId).toBeDisabled();
    await expect(templateId).toHaveValue(STRATEGY_TEMPLATE_MEANREV.meta.templateId);

    const missing = await page.goto('/config-ui/templates/nope/new');
    expect(missing?.status()).toBe(404);
  });

  test('a refused save stays in the sheet with the service’s words and every value', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.route(`${ANALYSIS_BFF}/ManageTemplate`, (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'invalid_argument', message: 'unknown formula template' }),
      }),
    );
    await page.goto('/config-ui/templates');
    await page.getByRole('tab', { name: 'Strategy', exact: true }).click();
    await page
      .getByRole('button', { name: `Actions for template ${STRATEGY_TEMPLATE_MEANREV.meta.name}` })
      .click();
    await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
    const sheet = page.getByRole('dialog', { name: 'Edit strategy template' });
    await sheet.getByLabel('Entry rule').fill('z < -2');
    await sheet.getByRole('button', { name: 'Save template' }).click();
    await expect(sheet.getByRole('alert')).toContainText("Couldn't save. unknown formula template");
    await expect(sheet.getByLabel('Entry rule')).toHaveValue('z < -2');
    await expect(toast(page, /unknown formula template/)).toHaveCount(0);
  });
});

test.describe('Row menu confirm flow (feature 350)', () => {
  test('@AC-6 dismissing Retire closes the menu and the page answers the first click', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto('/config-ui/templates');
    await page.getByRole('tab', { name: 'Strategy', exact: true }).click();
    await page
      .getByRole('button', { name: `Actions for template ${STRATEGY_TEMPLATE_MEANREV.meta.name}` })
      .click();
    await page.getByRole('menuitem', { name: 'Retire', exact: true }).click();
    const question = page.getByRole('alertdialog', {
      name: `Retire template ${STRATEGY_TEMPLATE_MEANREV.meta.name}?`,
    });
    await expect(question).toContainText('Copies users already made are untouched.');
    await question.getByRole('button', { name: 'Cancel', exact: true }).click();

    await expectRowMenuSettled(page);
    await page.getByRole('link', { name: 'New strategy template' }).click();
    await expect(page.getByRole('dialog', { name: 'New strategy template' })).toBeVisible();
  });

  test('@AC-9 a refused Retire keeps focus on the same row trigger', async ({ page }) => {
    await addAdminCookie(page);
    await page.route(`${ANALYSIS_BFF}/ManageTemplate`, (route) =>
      route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'failed_precondition', message: 'template is in use' }),
      }),
    );
    await page.goto('/config-ui/templates');
    await page.getByRole('tab', { name: 'Strategy', exact: true }).click();
    const trigger = page.getByRole('button', {
      name: `Actions for template ${STRATEGY_TEMPLATE_MEANREV.meta.name}`,
    });
    await openMarkedRowMenu(trigger);
    await page.getByRole('menuitem', { name: 'Retire', exact: true }).click();
    await page
      .getByRole('alertdialog')
      .getByRole('button', { name: 'Retire', exact: true })
      .click();

    await expect(page.getByRole('main').getByText('template is in use')).toBeVisible();
    await expectRowMenuSettled(page);
    await expectFocusOnMarkedTrigger(page);
    await expect(toast(page, /template is in use/)).toHaveCount(0);
  });

  test('a confirmed Retire sends the template’s id and kind', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto('/config-ui/templates');
    await page.getByRole('tab', { name: 'Strategy', exact: true }).click();
    await page
      .getByRole('button', { name: `Actions for template ${STRATEGY_TEMPLATE_MEANREV.meta.name}` })
      .click();
    await page.getByRole('menuitem', { name: 'Retire', exact: true }).click();
    const sent = page.waitForRequest((r) => r.url().includes('AnalysisService/ManageTemplate'));
    await page
      .getByRole('alertdialog')
      .getByRole('button', { name: 'Retire', exact: true })
      .click();
    expect((await sent).postDataJSON()).toEqual({
      operation: 'TEMPLATE_OPERATION_RETIRE',
      template: {
        meta: {
          templateId: STRATEGY_TEMPLATE_MEANREV.meta.templateId,
          kind: 'TEMPLATE_KIND_STRATEGY',
        },
      },
    });
  });
});

test.describe('Signal-source template instructions (feature 355)', () => {
  const INGEST_BFF = '**/config-ui/api/xstockstrat.ingest.v1.IngestService';
  const PROSE = 'Each 8-K item 2.02 entry is an earnings signal.';
  type SourceTemplate = {
    meta: Record<string, unknown>;
    payload: Record<string, unknown>;
  };

  test('@AC-14 the template form saves and reloads extraction instructions', async ({ page }) => {
    await addAdminCookie(page);
    // The shared mock lists one static source template and does not store a ManageTemplate write,
    // so this pair of stubs holds the template for the test.
    let stored: SourceTemplate = SOURCE_TEMPLATE_MEDIATED_WEBSITE;
    await page.route(`${INGEST_BFF}/ListTemplates`, (route) =>
      route.fulfill({ json: { templates: [stored] } }),
    );
    await page.route(`${INGEST_BFF}/ManageTemplate`, async (route) => {
      const posted = (route.request().postDataJSON() as { template: SourceTemplate }).template;
      stored = { meta: { ...stored.meta, ...posted.meta }, payload: posted.payload };
      await route.fulfill({ json: stored });
    });
    const name = SOURCE_TEMPLATE_MEDIATED_WEBSITE.meta.name;
    const sheet = page.getByRole('dialog', { name: 'Edit signal source template' });
    const openEdit = async () => {
      await page.getByRole('button', { name: `Actions for template ${name}` }).click();
      await page.getByRole('menuitem', { name: 'Edit', exact: true }).click();
    };

    await page.goto('/config-ui/templates');
    await page.getByRole('tab', { name: 'Signal source', exact: true }).click();
    await openEdit();
    await expect(page).toHaveURL(
      `/config-ui/templates/signal-source/${SOURCE_TEMPLATE_MEDIATED_WEBSITE.meta.templateId}/edit`,
    );
    const field = sheet.getByLabel('Extraction instructions');
    await expect(field).toHaveValue('');
    await field.fill(PROSE);
    const req = page.waitForRequest((r) => r.url().includes('/ManageTemplate'));
    await sheet.getByRole('button', { name: 'Save template' }).click();
    const body = (await req).postDataJSON() as { template: SourceTemplate };
    expect(body.template.payload.extractionInstructions).toBe(PROSE);
    // A field the form does not show is kept.
    expect(body.template.payload.active).toBe(true);
    await expect(sheet).toBeHidden();

    await openEdit();
    await expect(sheet.getByLabel('Extraction instructions')).toHaveValue(PROSE);
  });
});
