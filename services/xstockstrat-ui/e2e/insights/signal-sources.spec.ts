import { expect, type Locator, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { toast } from '../helpers/toast';
import {
  SIGNAL_SOURCE_MEDIATED_LEGACY,
  SIGNAL_SOURCE_SYSTEM,
  SIGNAL_SOURCE_WEIGHTED,
  SIGNAL_SOURCES,
  TEST_USER_ID,
} from '../fixtures';

/**
 * Feature 224 — Engine → Signal sources (/insights/signal-sources): each user manages their OWN
 * sources; system sources are listed read-only. Every call below traverses the real insights BFF
 * router to the mock backend (9093), whose ManageSignalSource enforces owner semantics and whose
 * SetConfig echoes the scope/secrecy flags it received.
 *
 * The @feature-161 @AC-4/@AC-5 guidance assertions were re-homed here from /config-ui/sources
 * (C-16 CHANGE, signed off 2026-10-06): same selectors and text, new route.
 */

const PAGE = '/insights/signal-sources';
const SET_CONFIG_BFF = '/insights/api/xstockstrat.config.v1.ConfigService/SetConfig';
const MANAGE_SOURCE_BFF = '/insights/api/xstockstrat.ingest.v1.IngestService/ManageSignalSource';
const isManage = (url: string) => url.includes('/ManageSignalSource');

async function callBff(
  page: Page,
  url: string,
  body: Record<string, unknown>,
): Promise<{ status: number; body: Record<string, unknown> }> {
  return page.evaluate(
    async ({ url, body }) => {
      const res = await fetch(url, {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify(body),
      });
      return { status: res.status, body: (await res.json()) as Record<string, unknown> };
    },
    { url, body },
  );
}

async function openPage(page: Page) {
  await addAuthCookie(page);
  await page.goto(PAGE);
  await expect(page.getByRole('heading', { name: 'Signal Sources' })).toBeVisible({
    timeout: 15000,
  });
}

/** Opens the register form in its sheet over the list. */
async function openRegister(page: Page) {
  await page.getByRole('link', { name: 'Register New Source' }).click();
  const sheet = page.getByRole('dialog', { name: 'Register New Source' });
  await expect(sheet).toBeVisible();
  return sheet;
}

/** Opens a source's edit form from its row menu, in its sheet over the list. */
async function openEdit(page: Page, slug: string) {
  await page.getByRole('button', { name: `Actions for ${slug}` }).click();
  await page.getByRole('menuitem', { name: 'Edit' }).click();
  const sheet = page.getByRole('dialog', { name: `Edit: ${slug}` });
  await expect(sheet).toBeVisible();
  return sheet;
}

test.describe('Own signal sources — list', () => {
  test('lists the caller’s sources and the system source with health + fed counts', async ({
    page,
  }) => {
    await openPage(page);
    for (const src of SIGNAL_SOURCES) {
      await expect(page.getByRole('cell', { name: src.slug, exact: true })).toBeVisible();
    }
    await expect(page.getByRole('cell', { name: '128', exact: true })).toBeVisible();
    await expect(page.getByText('Sources live')).toBeVisible();
  });

  test('the system source row is read-only (no actions, no inline weight editor)', async ({
    page,
  }) => {
    await openPage(page);
    const slug = SIGNAL_SOURCE_SYSTEM.slug;
    const row = page.getByRole('row', { name: new RegExp(slug) });
    await expect(row.getByText('System', { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: `Actions for ${slug}` })).toHaveCount(0);
    await page.getByTestId(`weight-${slug}`).click();
    await expect(page.getByLabel(`Weight for ${slug}`)).toHaveCount(0);
    // An owned row keeps its actions menu.
    await expect(
      page.getByRole('button', { name: `Actions for ${SIGNAL_SOURCE_WEIGHTED.slug}` }),
    ).toBeVisible();
  });

  test('a write to the system source is refused by the backend (owner semantics)', async ({
    page,
  }) => {
    await openPage(page);
    const { status, body } = await callBff(page, MANAGE_SOURCE_BFF, {
      source: { slug: SIGNAL_SOURCE_SYSTEM.slug, reliabilityWeight: 0.1 },
      operation: 'update',
      updateMask: 'reliabilityWeight',
    });
    expect(status).not.toBe(200);
    expect(JSON.stringify(body).toLowerCase()).toContain('read-only');
  });
});

test.describe('Own signal sources — edits through the real BFF', () => {
  test('editing a source without a new secret sends a mask that omits credentials_ref', async ({
    page,
  }) => {
    await openPage(page);
    const sheet = await openEdit(page, SIGNAL_SOURCE_WEIGHTED.slug);
    await expect(page).toHaveURL(`${PAGE}/${SIGNAL_SOURCE_WEIGHTED.slug}/edit`);
    await expect(sheet.getByLabel('Display Name')).toHaveValue(SIGNAL_SOURCE_WEIGHTED.displayName);
    await sheet.getByLabel('Display Name').fill('Renamed Source');
    const req = page.waitForRequest((r) => isManage(r.url()) && r.method() === 'POST');
    const res = page.waitForResponse((r) => isManage(r.url()));
    await sheet.getByRole('button', { name: 'Save' }).click();
    const body = ((await req).postData() ?? '').toLowerCase();
    expect(body).toContain('update');
    expect(body).toContain('displayname');
    expect(body).not.toContain('credentialsref');
    expect((await res).status()).toBe(200);
    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Source saved')).toBeVisible();
  });

  test('@AC-6 a failed deactivate shows an error', async ({ page }) => {
    await page.route(`**${MANAGE_SOURCE_BFF}`, (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'unavailable', message: 'deactivate unavailable' }),
      }),
    );
    await openPage(page);
    await page.getByRole('button', { name: `Actions for ${SIGNAL_SOURCE_WEIGHTED.slug}` }).click();
    await page.getByRole('menuitem', { name: 'Disable' }).click();
    await expect(
      page.getByRole('alert').filter({ hasText: 'deactivate unavailable' }),
    ).toBeVisible();
    await expect(page.getByPlaceholder('Display name')).toHaveCount(0);
  });

  test('the inline weight edit persists a masked reliability_weight update', async ({ page }) => {
    await openPage(page);
    const slug = SIGNAL_SOURCE_WEIGHTED.slug;
    const weightCell = page.getByTestId(`weight-${slug}`);
    await expect(weightCell).toHaveText(String(SIGNAL_SOURCE_WEIGHTED.reliabilityWeight));
    await weightCell.click();
    await page.getByLabel(`Weight for ${slug}`).fill('0.8');
    const req = page.waitForRequest((r) => isManage(r.url()) && r.method() === 'POST');
    const res = page.waitForResponse((r) => isManage(r.url()));
    await page.getByRole('button', { name: 'Save' }).click();
    const body = (await req).postData() ?? '';
    expect(body).toContain('updateMask');
    expect(body).toContain('reliabilityWeight');
    expect(body).toContain('0.8');
    const saved = (await (await res).json()) as { source: { reliabilityWeight: number } };
    expect(saved.source.reliabilityWeight).toBe(0.8);
    // The editor closes on success (the read-only cell button returns).
    await expect(page.getByLabel(`Weight for ${slug}`)).toHaveCount(0);
    await expect(page.getByTestId(`weight-${slug}`)).toBeVisible();
  });

  test('a weight outside [0,1] is rejected client-side (no ManageSignalSource call)', async ({
    page,
  }) => {
    await openPage(page);
    const slug = SIGNAL_SOURCE_WEIGHTED.slug;
    await page.getByTestId(`weight-${slug}`).click();
    await page.getByLabel(`Weight for ${slug}`).fill('1.5');
    let sawManage = false;
    page.on('request', (r) => {
      if (isManage(r.url()) && r.method() === 'POST') sawManage = true;
    });
    await page.getByRole('button', { name: 'Save' }).click();
    await expect(page.getByText('Weight must be a number in [0, 1]')).toBeVisible();
    expect(sawManage).toBe(false);
  });
});

test.describe('Feature 161 — reliability_weight guidance (re-homed by feature 224)', () => {
  test('@feature-161 @AC-4 the create form sets reliability_weight and shows guidance', async ({
    page,
  }) => {
    await openPage(page);
    const sheet = await openRegister(page);
    await expect(page).toHaveURL(`${PAGE}/new`);
    await expect(sheet.getByText(/Higher weights rank this source/)).toBeVisible();

    await sheet.getByPlaceholder('e.g. unusual_whales').fill('insider-buys');
    await sheet.getByPlaceholder('Display name').fill('Insider Buys');
    await sheet.getByLabel('Reliability weight').fill('0.6');

    const req = page.waitForRequest((r) => isManage(r.url()) && r.method() === 'POST');
    const res = page.waitForResponse((r) => isManage(r.url()));
    await sheet.getByRole('button', { name: 'Register', exact: true }).click();
    const body = (await req).postData() ?? '';
    expect(body).toContain('register');
    expect(body).toContain('reliabilityWeight');
    expect(body).toContain('0.6');
    // The register is owned by the caller.
    const created = (await (await res).json()) as {
      source: { userId: string; reliabilityWeight: number };
    };
    expect(created.source.userId).toBe(TEST_USER_ID);
    expect(created.source.reliabilityWeight).toBe(0.6);
    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Source registered')).toBeVisible();
  });

  test('a reliability weight outside [0,1] blocks the form and is said at its field', async ({
    page,
  }) => {
    await openPage(page);
    const sheet = await openRegister(page);
    await sheet.getByLabel('Reliability weight').fill('1.5');
    let sawManage = false;
    page.on('request', (r) => {
      if (isManage(r.url()) && r.method() === 'POST') sawManage = true;
    });
    await sheet.getByRole('button', { name: 'Register', exact: true }).click();
    await expect(sheet.getByText('Reliability weight must be a number in [0, 1]')).toBeVisible();
    expect(sawManage).toBe(false);
  });

  test('@feature-161 @AC-5 the inline weight editor shows guidance text', async ({ page }) => {
    await openPage(page);
    await page.getByTestId(`weight-${SIGNAL_SOURCE_WEIGHTED.slug}`).click();
    await expect(page.getByText(/Higher = this source/)).toBeVisible();
  });
});

test.describe('mcp_client bearer — per-user secret (feature 224)', () => {
  const TOKEN = 'sk-live-abc123';

  // `scope` is the sheet, or the page when the form is opened at its own address.
  async function fillMcpSource(scope: Page | Locator, slug: string) {
    await scope.getByPlaceholder('e.g. unusual_whales').fill(slug);
    await scope.getByPlaceholder('Display name').fill('Acme MCP');
    await scope.getByLabel('Source Type').selectOption('mcp_client');
    await scope.getByLabel('MCP endpoint').fill('https://mcp.acme.example/mcp');
    await scope.getByLabel('MCP tool name').fill('get_signals');
    await scope.getByLabel('Bearer token').fill(TOKEN);
  }

  test('registering writes the bearer to mcp_credential.<uuid> as a secret, then credentials_ref', async ({
    page,
  }) => {
    const urls: string[] = [];
    page.on('request', (r) => urls.push(r.url()));
    await openPage(page);
    const sheet = await openRegister(page);
    await fillMcpSource(sheet, 'acme-mcp');

    const setConfigReq = page.waitForRequest((r) => r.url().endsWith('/SetConfig'));
    const setConfigRes = page.waitForResponse((r) => r.url().endsWith('/SetConfig'));
    const manageReq = page.waitForRequest((r) => isManage(r.url()) && r.method() === 'POST');
    await sheet.getByRole('button', { name: 'Register', exact: true }).click();

    const sc = (await setConfigReq).postDataJSON() as {
      namespace: string;
      key: string;
      value: { stringVal: string; isSecret: boolean };
    };
    expect(sc.namespace).toBe('ingest');
    expect(sc.key).toMatch(/^mcp_credential\.[0-9a-f-]{36}$/);
    expect(sc.value.isSecret).toBe(true);
    expect(sc.value.stringVal).toBe(TOKEN);
    // What reached the config backend: forced per-user scope + secret + create.
    const scBody = (await (await setConfigRes).json()) as { version: string };
    expect(JSON.parse(scBody.version)).toEqual({
      userId: TEST_USER_ID,
      createKey: true,
      isSecret: true,
    });

    const mg = (await manageReq).postDataJSON() as {
      operation: string;
      credentialsRef: string;
      source: { sourceType: string };
    };
    expect(mg.operation).toBe('register');
    expect(mg.credentialsRef).toBe(`ingest.${sc.key}`);
    expect(mg.source.sourceType).toBe('mcp_client');

    await expect(page.getByLabel('Bearer token')).toHaveCount(0);
    expect(await page.textContent('body')).not.toContain(TOKEN);
    // The bearer travels in a request body only, never in an address.
    expect(urls.filter((url) => url.includes(TOKEN))).toEqual([]);
  });

  test('the register form has its own page, and a typed bearer is never put in an address', async ({
    page,
  }) => {
    const urls: string[] = [];
    page.on('request', (r) => urls.push(r.url()));
    await addAuthCookie(page);
    await page.goto(`${PAGE}/new`);
    await expect(
      page.getByRole('heading', { level: 1, name: 'Register New Source' }),
    ).toBeVisible();
    const form = page.locator('form:has(input[name="slug"])');
    await expect(form).toHaveAttribute('method', 'POST');
    await fillMcpSource(page, 'page-mcp');
    const manageReq = page.waitForRequest((r) => isManage(r.url()) && r.method() === 'POST');
    await page.getByLabel('Bearer token').press('Enter');
    await manageReq;
    await expect(page).toHaveURL(PAGE);
    expect(urls.filter((url) => url.includes(TOKEN))).toEqual([]);
  });

  test('registering an MCP client without a bearer is blocked and says so at the field', async ({
    page,
  }) => {
    let setConfigCalls = 0;
    page.on('request', (r) => {
      if (r.url().endsWith('/SetConfig')) setConfigCalls += 1;
    });
    await openPage(page);
    const sheet = await openRegister(page);
    await fillMcpSource(sheet, 'no-bearer');
    await sheet.getByLabel('Bearer token').fill('');
    await sheet.getByRole('button', { name: 'Register', exact: true }).click();
    await expect(
      sheet.getByText('A bearer token is required to register an MCP client source'),
    ).toBeVisible();
    expect(setConfigCalls).toBe(0);
  });

  test('@feature-328 @AC-3 a failed mcp_client register shows the error and writes exactly one secret', async ({
    page,
  }) => {
    let setConfigCalls = 0;
    page.on('request', (r) => {
      if (r.url().endsWith('/SetConfig')) setConfigCalls += 1;
    });
    await page.route(`**${MANAGE_SOURCE_BFF}`, (route) =>
      route.fulfill({
        status: 409,
        contentType: 'application/json',
        body: JSON.stringify({
          code: 'already_exists',
          message: 'signal source dup-src already exists',
        }),
      }),
    );
    await openPage(page);
    const sheet = await openRegister(page);
    await fillMcpSource(sheet, 'dup-src');
    await sheet.getByRole('button', { name: 'Register', exact: true }).click();

    // The failure is told in the form, which stays open with what was typed.
    await expect(sheet.getByRole('alert')).toContainText('signal source dup-src already exists', {
      timeout: 30000,
    });
    await expect(sheet.getByLabel('Bearer token')).toHaveCount(1);
    await expect(sheet.getByPlaceholder('e.g. unusual_whales')).toHaveValue('dup-src');
    expect(setConfigCalls).toBe(1);
    expect(await page.textContent('body')).not.toContain(TOKEN);
  });

  test('the insights BFF forces isSecret, createKey and the session user on SetConfig', async ({
    page,
  }) => {
    await openPage(page);
    const { status, body } = await callBff(page, SET_CONFIG_BFF, {
      namespace: 'ingest',
      key: 'mcp_credential.0b4f7c3e-5d2a-4c1b-9e8f-1a2b3c4d5e6f',
      value: { stringVal: 'sk-plain', isSecret: false },
      createKey: false,
      userId: 'someone-else',
    });
    expect(status).toBe(200);
    expect(JSON.parse(body.version as string)).toEqual({
      userId: TEST_USER_ID,
      createKey: true,
      isSecret: true,
    });
  });

  for (const [why, namespace, key] of [
    ['a non-ingest namespace', 'platform', 'mcp_credential.0b4f7c3e'],
    ['a key outside mcp_credential.', 'ingest', 'poll_interval_seconds'],
  ]) {
    test(`the insights BFF rejects SetConfig for ${why}`, async ({ page }) => {
      await openPage(page);
      const { status, body } = await callBff(page, SET_CONFIG_BFF, {
        namespace,
        key,
        value: { stringVal: 'x' },
      });
      expect(status).not.toBe(200);
      expect(JSON.stringify(body)).toContain('mcp_credential');
    });
  }
});

test.describe('Extraction instructions (feature 355)', () => {
  const LIST_SOURCES_BFF = '/insights/api/xstockstrat.ingest.v1.IngestService/ListSignalSources';
  const PROSE = 'Each bolded ticker with a call sweep over $1M is a buy signal.';
  const REQUIRED = 'Extraction instructions are required';
  type ManageBody = { source: Record<string, unknown>; updateMask?: string };

  async function openNewForm(page: Page, sourceType: string) {
    await openPage(page);
    const sheet = await openRegister(page);
    await sheet.getByLabel('Source Type').selectOption(sourceType);
  }

  async function fillEmailSource(page: Page, slug: string) {
    await page.getByPlaceholder('e.g. unusual_whales').fill(slug);
    await page.getByPlaceholder('Display name').fill('Whale Alerts');
    await page.getByPlaceholder('*@unusualwhales.com, noreply@*').fill('alerts@example.com');
    await page.getByPlaceholder('Daily Flow, *Alert*').fill('*');
  }

  async function submit(page: Page, button: string): Promise<ManageBody> {
    const req = page.waitForRequest((r) => isManage(r.url()) && r.method() === 'POST');
    await page.getByRole('button', { name: button, exact: true }).click();
    return (await req).postDataJSON() as ManageBody;
  }

  // The legacy source is served by route stubs: the shared mock holds no mediated source.
  async function openLegacyEdit(page: Page) {
    await page.route(`**${LIST_SOURCES_BFF}`, (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ sources: [SIGNAL_SOURCE_MEDIATED_LEGACY] }),
      }),
    );
    await page.route(`**${MANAGE_SOURCE_BFF}`, (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ source: SIGNAL_SOURCE_MEDIATED_LEGACY }),
      }),
    );
    await openPage(page);
    await openEdit(page, SIGNAL_SOURCE_MEDIATED_LEGACY.slug);
  }

  test('@AC-11 a mediated type shows Extraction instructions and no Extractor Module', async ({
    page,
  }) => {
    await openNewForm(page, 'mediated_simple_email');
    await expect(page.getByLabel('Extraction instructions')).toBeVisible();
    await expect(page.getByText('Extractor Module', { exact: true })).toHaveCount(0);
  });

  test('@AC-12 a non-mediated type keeps Extractor Module and has no instructions input', async ({
    page,
  }) => {
    await openNewForm(page, 'simple_email');
    await expect(page.getByText('Extractor Module', { exact: true })).toBeVisible();
    await expect(page.getByLabel('Extraction instructions')).toHaveCount(0);
  });

  test('@AC-13 a mediated source with no instructions is blocked client-side', async ({ page }) => {
    await openNewForm(page, 'mediated_simple_email');
    await fillEmailSource(page, 'no-prose');
    let sawManage = false;
    page.on('request', (r) => {
      if (isManage(r.url()) && r.method() === 'POST') sawManage = true;
    });
    await page.getByRole('button', { name: 'Register', exact: true }).click();
    await expect(page.getByText(REQUIRED)).toBeVisible();

    await page.getByLabel('Extraction instructions').fill('   ');
    await page.getByRole('button', { name: 'Register', exact: true }).click();
    await expect(page.getByText(REQUIRED)).toBeVisible();
    expect(sawManage).toBe(false);
  });

  test('registering a mediated source sends the instructions as typed', async ({ page }) => {
    await openNewForm(page, 'mediated_simple_email');
    await fillEmailSource(page, 'whale-alerts');
    await page.getByLabel('Extraction instructions').fill(PROSE);
    const body = await submit(page, 'Register');
    expect(body.source.extractionInstructions).toBe(PROSE);
  });

  test('instructions over 16,000 characters are blocked client-side', async ({ page }) => {
    await openNewForm(page, 'mediated_simple_email');
    await fillEmailSource(page, 'long-prose');
    await page.getByLabel('Extraction instructions').fill('x'.repeat(16001));
    let sawManage = false;
    page.on('request', (r) => {
      if (isManage(r.url()) && r.method() === 'POST') sawManage = true;
    });
    await page.getByRole('button', { name: 'Register', exact: true }).click();
    await expect(
      page.getByText('Extraction instructions must be at most 16,000 characters'),
    ).toBeVisible();
    expect(sawManage).toBe(false);
  });

  test('editing a legacy mediated source saves other fields and leaves the instructions alone', async ({
    page,
  }) => {
    await openLegacyEdit(page);
    await expect(page.getByLabel('Extraction instructions')).toHaveValue('');
    await page.getByPlaceholder('Display name').fill('Snacks');
    const body = await submit(page, 'Save');
    expect(body.source).not.toHaveProperty('extractionInstructions');
    expect(body.updateMask).toContain('displayName');
    expect(body.updateMask).not.toContain('extractionInstructions');
  });

  test('typing whitespace on a legacy mediated source is blocked client-side', async ({ page }) => {
    await openLegacyEdit(page);
    await page.getByLabel('Extraction instructions').fill('   ');
    let sawManage = false;
    page.on('request', (r) => {
      if (isManage(r.url()) && r.method() === 'POST') sawManage = true;
    });
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(page.getByText(REQUIRED)).toBeVisible();
    expect(sawManage).toBe(false);
  });

  test('adding instructions on edit names the field in the update mask', async ({ page }) => {
    await openLegacyEdit(page);
    await page.getByLabel('Extraction instructions').fill(PROSE);
    const body = await submit(page, 'Save');
    expect(body.source.extractionInstructions).toBe(PROSE);
    expect(body.updateMask).toContain('extractionInstructions');
  });

  test('a non-mediated register sends no instructions', async ({ page }) => {
    await openNewForm(page, 'simple_email');
    await fillEmailSource(page, 'plain-mail');
    const body = await submit(page, 'Register');
    expect(body.source).not.toHaveProperty('extractionInstructions');
  });
});
