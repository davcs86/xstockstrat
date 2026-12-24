import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addAdminCookie } from '../helpers/auth';
import {
  SIGNAL_SOURCE_WEIGHTED,
  TEST_USER_ID,
  USER_VIEW_PRIMARY,
  USER_VIEW_TRADER,
} from '../fixtures';

// Feature 224 (FR-13): /config-ui/sources is an admin's read-only view of one chosen owner's sources;
// people manage their own under /insights/signal-sources. Also the BFF's data contract for both RPCs.
const LIST_SOURCES_BFF = '/config-ui/api/xstockstrat.ingest.v1.IngestService/ListSignalSources';
const MANAGE_SOURCE_BFF = '/config-ui/api/xstockstrat.ingest.v1.IngestService/ManageSignalSource';
const SOURCES_PAGE = '/config-ui/sources';

async function callBff(
  page: Page,
  url: string,
  body: Record<string, unknown> = {},
): Promise<{ status: number; body: Record<string, unknown> }> {
  return page.evaluate(
    async ({ url, body }) => {
      const res = await fetch(url, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(body),
      });
      const responseBody = (await res.json()) as Record<string, unknown>;
      return { status: res.status, body: responseBody };
    },
    { url, body },
  );
}

test.describe('GET /api/sources — ListSignalSources data contract', () => {
  test('returns 200 with a sources array wrapper', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');
    const { status, body } = await callBff(page, LIST_SOURCES_BFF, { includeInactive: true });
    expect(status).toBe(200);
    expect(body).toHaveProperty('sources');
    expect(Array.isArray(body.sources)).toBe(true);
  });

  test('each source has required SignalSource fields', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');
    const { body } = await callBff(page, LIST_SOURCES_BFF, { includeInactive: true });
    const sources = body.sources as Array<Record<string, unknown>>;
    expect(sources.length).toBeGreaterThan(0);
    for (const src of sources) {
      expect(src).toHaveProperty('slug');
      expect(src).toHaveProperty('displayName');
      expect(src).toHaveProperty('sourceType');
      expect(src).toHaveProperty('active');
      expect(src).toHaveProperty('hasCredentials'); // the mock uses true, so proto3 includes it
      expect(typeof src.active).toBe('boolean');
      expect(typeof src.hasCredentials).toBe('boolean');
    }
  });

  test('response never includes credentialsRef field', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');
    const { body } = await callBff(page, LIST_SOURCES_BFF, { includeInactive: true });
    const sources = body.sources as Array<Record<string, unknown>>;
    for (const src of sources) {
      expect(src).not.toHaveProperty('credentialsRef');
    }
  });
});

test.describe('POST /api/sources — ManageSignalSource data contract', () => {
  test('accepts a valid update payload and returns 200', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');
    const { status } = await callBff(page, MANAGE_SOURCE_BFF, {
      source: {
        slug: 'example_simple_email',
        displayName: 'Example Simple Email',
        sourceType: 'simple_email',
        extractorModule: 'app.extractors.example_simple_email',
        active: true,
        configJson: {
          sender_patterns: ['noreply@example.com'],
          subject_patterns: ['Signal:'],
        },
      },
      operation: 'update',
    });
    expect(status).toBe(200);
  });

  test('successful ManageSignalSource response does not have an error field', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto('/auth/login');
    const { status, body } = await callBff(page, MANAGE_SOURCE_BFF, {
      source: {
        slug: 'example_simple_email',
        displayName: 'Test',
        sourceType: 'simple_email',
        extractorModule: 'app.extractors.noop',
        active: false,
        configJson: {},
      },
      operation: 'deactivate',
    });
    expect(status).toBe(200);
    expect(body).not.toHaveProperty('error');
  });
});

test.describe('/config-ui/sources — admin read-only view (feature 224)', () => {
  test('a non-admin sees the admin-only notice, not the table', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(SOURCES_PAGE);
    await expect(page.getByText('Admin only')).toBeVisible();
    await expect(page.getByRole('combobox', { name: 'Owner' })).toHaveCount(0);
  });

  test('the owner selector drives ownerUserId and lists that owner’s sources read-only', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto(SOURCES_PAGE);
    await expect(
      page.getByRole('heading', { level: 1, name: 'Signal Sources (admin)' }),
    ).toBeVisible();

    const owner = page.getByRole('combobox', { name: 'Owner' });
    await expect(owner.getByRole('option', { name: USER_VIEW_PRIMARY.email })).toBeAttached();
    const listReq = page.waitForRequest(
      (r) => r.url().endsWith(LIST_SOURCES_BFF) && r.method() === 'POST',
    );
    await owner.selectOption({ label: USER_VIEW_PRIMARY.email });
    expect((await listReq).postDataJSON()).toMatchObject({ ownerUserId: TEST_USER_ID });
    await expect(page.getByRole('cell', { name: SIGNAL_SOURCE_WEIGHTED.slug })).toBeVisible();
    for (const header of ['Slug', 'Display Name', 'Source Type', 'Status', 'Health', 'Weight']) {
      await expect(page.getByRole('columnheader', { name: header })).toBeVisible();
    }
    const row = page.locator('tr', { hasText: SIGNAL_SOURCE_WEIGHTED.slug });
    await expect(row.getByText('Live', { exact: true })).toBeVisible();
    await expect(row.getByText('Active', { exact: true })).toBeVisible();

    // FR-13: no create, edit, deactivate or weight control.
    await expect(page.getByRole('button', { name: 'Register New Source' })).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^Actions/ })).toHaveCount(0);
    await expect(page.locator('[data-testid^="weight-"]')).toHaveCount(0);
    await expect(page.getByRole('menuitem')).toHaveCount(0);
  });

  test('selecting an owner without sources shows the empty state', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto(SOURCES_PAGE);
    const owner = page.getByRole('combobox', { name: 'Owner' });
    await expect(owner.getByRole('option', { name: USER_VIEW_TRADER.email })).toBeAttached();
    const listReq = page.waitForRequest(
      (r) => r.url().endsWith(LIST_SOURCES_BFF) && r.method() === 'POST',
    );
    await owner.selectOption({ label: USER_VIEW_TRADER.email });
    expect((await listReq).postDataJSON()).toMatchObject({ ownerUserId: USER_VIEW_TRADER.userId });
    await expect(page.getByText('This user has no signal sources')).toBeVisible();
  });

  test('page does not render credentials_ref as a visible text value, and has no credential field', async ({
    page,
  }) => {
    await addAdminCookie(page);
    await page.goto(SOURCES_PAGE);
    const owner = page.getByRole('combobox', { name: 'Owner' });
    await expect(owner.getByRole('option', { name: USER_VIEW_PRIMARY.email })).toBeAttached();
    await owner.selectOption({ label: USER_VIEW_PRIMARY.email });
    await expect(page.getByRole('cell', { name: SIGNAL_SOURCE_WEIGHTED.slug })).toBeVisible();
    expect(await page.textContent('body')).not.toMatch(/credentials_ref/);
    await expect(page.getByRole('main').locator('input')).toHaveCount(0);
  });
});
