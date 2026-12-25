import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { toast } from '../helpers/toast';
import {
  FORMULA_TEMPLATE_INSTANCE,
  FORMULA_TEMPLATE_ZSCORE,
  SOURCE_TEMPLATE_MCP_CLIENT,
  SOURCE_TEMPLATE_NEWSLETTER,
  STRATEGY_TEMPLATE_MEANREV,
  TEMPLATES,
} from '../fixtures';

/**
 * Feature 224 (AC-24) — the /insights template catalog. ListTemplates / InstantiateTemplate traverse
 * the REAL insights BFF router to the mock backend (indicators + analysis on 9092, ingest on 9093);
 * only the mcp_client template, which the mock does not serve, is stubbed by route.
 */

const TAB_FOR: Record<number, string> = { 1: 'Strategy', 2: 'Formula', 3: 'Signal source' };

async function openTab(page: Page, kind: number) {
  await page.getByRole('tab', { name: TAB_FOR[kind], exact: true }).click();
}

test.describe('Template catalog (/insights/templates)', () => {
  test('the navigation carries a Templates entry that reaches the catalog', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAuthCookie(page);
    await page.goto('/insights/opportunities');
    const nav = page.getByRole('navigation', { name: 'Primary' }).first();
    await nav.getByRole('link', { name: 'Templates', exact: true }).click();
    await expect(page).toHaveURL(/\/insights\/templates(\/|$|\?)/);
    await expect(page.getByRole('heading', { level: 1, name: 'Templates' })).toBeVisible();
    await expect(nav.getByRole('link', { name: 'Templates', exact: true })).toHaveAttribute(
      'aria-current',
      'page',
    );
  });

  test('every catalog tab lists its templates with a "Use template <name>" action', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto('/insights/templates');
    for (const tpl of TEMPLATES) {
      await openTab(page, tpl.meta.kind);
      await expect(page.getByText(tpl.meta.description)).toBeVisible({ timeout: 10000 });
      await expect(
        page.getByRole('button', { name: `Use template ${tpl.meta.name}`, exact: true }),
      ).toBeVisible();
    }
  });

  const INSTANCE_URL: [(typeof TEMPLATES)[number], RegExp][] = [
    [
      FORMULA_TEMPLATE_ZSCORE,
      new RegExp(`/insights/formulas/${FORMULA_TEMPLATE_INSTANCE.formulaId}$`),
    ],
    [
      STRATEGY_TEMPLATE_MEANREV,
      new RegExp(`/insights/strategies/${STRATEGY_TEMPLATE_MEANREV.payload.strategyId}$`),
    ],
    [SOURCE_TEMPLATE_NEWSLETTER, /\/insights\/signal-sources$/],
  ];

  for (const [tpl, url] of INSTANCE_URL) {
    test(`using the ${tpl.meta.name} template opens the created private copy`, async ({ page }) => {
      await addAuthCookie(page);
      await page.goto('/insights/templates');
      await openTab(page, tpl.meta.kind);
      const instantiated = page.waitForResponse((r) => r.url().endsWith('/InstantiateTemplate'));
      await page
        .getByRole('button', { name: `Use template ${tpl.meta.name}`, exact: true })
        .click({ timeout: 10000 });
      expect((await instantiated).status()).toBe(200);
      await expect(page).toHaveURL(url, { timeout: 10000 });
    });
  }

  // An MCP source needs the person's own bearer, so using its template is a form page in a sheet.
  test.describe('an mcp_client source template', () => {
    const BEARER = 'bearer-s3cret-31337';
    const USE = `Use template ${SOURCE_TEMPLATE_MCP_CLIENT.meta.name}`;

    async function routeMcpTemplate(page: Page) {
      const seen = {
        urls: [] as string[],
        secret: undefined as unknown,
        instantiate: undefined as unknown,
      };
      page.on('request', (request) => seen.urls.push(request.url()));
      await page.route('**/xstockstrat.ingest.v1.IngestService/ListTemplates', (route) =>
        route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ templates: [SOURCE_TEMPLATE_MCP_CLIENT] }),
        }),
      );
      await page.route('**/xstockstrat.config.v1.ConfigService/SetConfig', (route) => {
        seen.secret = route.request().postDataJSON();
        return route.fulfill({ status: 200, contentType: 'application/json', body: '{}' });
      });
      await page.route('**/xstockstrat.ingest.v1.IngestService/InstantiateTemplate', (route) => {
        seen.instantiate = route.request().postDataJSON();
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ ...SOURCE_TEMPLATE_MCP_CLIENT.payload, hasCredentials: true }),
        });
      });
      return seen;
    }

    test('opens its form in a sheet, stores the bearer as a secret and goes to the new source', async ({
      page,
    }) => {
      await addAuthCookie(page);
      const seen = await routeMcpTemplate(page);
      await page.goto('/insights/templates');
      await openTab(page, SOURCE_TEMPLATE_MCP_CLIENT.meta.kind);

      await page.getByRole('link', { name: USE, exact: true }).click();
      const sheet = page.getByRole('dialog', { name: USE });
      await expect(sheet).toBeVisible();
      await expect(page).toHaveURL(
        `/insights/templates/${SOURCE_TEMPLATE_MCP_CLIENT.meta.templateId}/use`,
      );
      await expect(sheet.getByLabel('Bearer token')).toHaveAttribute('type', 'password');

      // Without a bearer nothing is sent.
      await sheet.getByRole('button', { name: 'Create source' }).click();
      await expect(sheet.getByText('Enter the bearer token')).toBeVisible();
      expect(seen.secret).toBeUndefined();

      await sheet.getByLabel('Bearer token').fill(BEARER);
      await sheet.getByRole('button', { name: 'Create source' }).click();
      await expect(page).toHaveURL(/\/insights\/signal-sources$/, { timeout: 10000 });
      await expect(toast(page, 'Source created')).toBeVisible();

      expect(seen.secret).toMatchObject({
        namespace: 'ingest',
        createKey: true,
        value: { stringVal: BEARER, isSecret: true },
      });
      const key = (seen.secret as { key: string }).key;
      // The source is given the secret's name, never the bearer.
      expect(seen.instantiate).toEqual({
        templateId: SOURCE_TEMPLATE_MCP_CLIENT.meta.templateId,
        credentialsRef: `ingest.${key}`,
      });
      expect(seen.urls.filter((url) => url.includes(BEARER))).toEqual([]);
    });

    test('the form has its own page, and the bearer is never put in an address', async ({
      page,
    }) => {
      await addAuthCookie(page);
      const seen = await routeMcpTemplate(page);
      await page.goto(`/insights/templates/${SOURCE_TEMPLATE_MCP_CLIENT.meta.templateId}/use`);
      await expect(page.getByRole('heading', { level: 1, name: USE })).toBeVisible();
      await expect(page.locator('form:has(input[name="bearerToken"])')).toHaveAttribute(
        'method',
        'POST',
      );

      await page.getByLabel('Bearer token').fill(BEARER);
      await page.getByLabel('Bearer token').press('Enter');
      await expect(page).toHaveURL(/\/insights\/signal-sources$/, { timeout: 10000 });
      expect(seen.instantiate).toBeDefined();
      expect(seen.urls.filter((url) => url.includes(BEARER))).toEqual([]);
    });

    test('a refused save stays in the sheet with the reason and keeps the bearer field', async ({
      page,
    }) => {
      await addAuthCookie(page);
      const seen = await routeMcpTemplate(page);
      await page.route('**/xstockstrat.ingest.v1.IngestService/InstantiateTemplate', (route) =>
        route.fulfill({
          status: 409,
          contentType: 'application/json',
          body: JSON.stringify({ code: 'already_exists', message: 'slug mcp_research is taken' }),
        }),
      );
      await page.goto('/insights/templates');
      await openTab(page, SOURCE_TEMPLATE_MCP_CLIENT.meta.kind);
      await page.getByRole('link', { name: USE, exact: true }).click();
      const sheet = page.getByRole('dialog', { name: USE });
      await sheet.getByLabel('Bearer token').fill(BEARER);
      await sheet.getByRole('button', { name: 'Create source' }).click();
      await expect(sheet.getByRole('alert')).toContainText('slug mcp_research is taken');
      await expect(
        page.getByRole('region', { name: /^Notifications/ }).getByRole('listitem'),
      ).toHaveCount(0);
      expect(seen.urls.filter((url) => url.includes(BEARER))).toEqual([]);
    });
  });
});
