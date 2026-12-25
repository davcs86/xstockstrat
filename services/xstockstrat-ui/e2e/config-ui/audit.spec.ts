import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';

const AUDIT_PAGE = '/config-ui/audit';

// Inline rows: this spec is the only consumer of audit-log data (C-12). Distinct namespace, key, old and
// new value, author, environment and reason per row.
const AUDIT_ENTRIES = [
  {
    id: '1',
    namespace: 'platform',
    key: 'trading_state',
    oldValue: 'ACTIVE',
    newValue: 'REDUCE_ONLY',
    changedBy: 'alice@example.com',
    reason: 'Reducing exposure ahead of earnings',
    changedAt: new Date('2026-08-10T12:00:00Z').toISOString(),
    environment: 'staging',
    userId: '',
  },
  {
    id: '2',
    namespace: 'analysis',
    key: 'scoring.signal_decay_half_life_hours',
    oldValue: '24.0',
    newValue: '48.0',
    changedBy: 'bob@example.com',
    reason: 'Slow the signal age-decay',
    changedAt: new Date('2026-08-12T09:30:00Z').toISOString(),
    environment: 'staging',
    userId: 'u-42',
  },
];

test.describe('/config-ui/audit table content and sorting', () => {
  test('renders all 7 headers and every row field (AC-5 field-parity)', async ({ page }) => {
    await addAuthCookie(page);
    await page.route('**/config-ui/api/audit*', (route) =>
      route.fulfill({ json: { entries: AUDIT_ENTRIES } }),
    );
    await page.goto(AUDIT_PAGE);

    await expect(page.getByRole('heading', { level: 1, name: 'Audit log' })).toBeVisible();
    for (const header of [
      'When',
      'Namespace / Key',
      'Old Value',
      'New Value',
      'By',
      'Env / Scope',
      'Reason',
    ]) {
      await expect(page.getByRole('columnheader', { name: header, exact: true })).toBeVisible();
    }

    for (const entry of AUDIT_ENTRIES) {
      const row = page.locator('tr', { hasText: `${entry.namespace}.${entry.key}` });
      await expect(row.getByText(entry.oldValue)).toBeVisible();
      await expect(row.getByText(entry.newValue)).toBeVisible();
      await expect(row.getByText(entry.changedBy)).toBeVisible();
      await expect(row.getByText(entry.environment)).toBeVisible();
      await expect(row.getByText(entry.userId ? `user:${entry.userId}` : 'global')).toBeVisible();
      await expect(row.getByText(entry.reason)).toBeVisible();
      await expect(row.getByText(/ago$/)).toBeVisible();
    }
  });

  test('shows error message when the API returns 500', async ({ page }) => {
    await addAuthCookie(page);
    await page.route('**/config-ui/api/audit*', (route) =>
      route.fulfill({ status: 500, json: { error: 'Database connection failed' } }),
    );
    await page.goto(AUDIT_PAGE);

    await expect(
      page.getByText('Failed to load audit log: Database connection failed'),
    ).toBeVisible();
  });

  test('says so when there is no entry', async ({ page }) => {
    await addAuthCookie(page);
    await page.route('**/config-ui/api/audit*', (route) =>
      route.fulfill({ json: { entries: [] } }),
    );
    await page.goto(AUDIT_PAGE);

    await expect(page.getByText('No audit entries yet')).toBeVisible();
  });

  test('clicking the "By" header re-orders the rendered rows', async ({ page }) => {
    await addAuthCookie(page);
    await page.route('**/config-ui/api/audit*', (route) =>
      route.fulfill({ json: { entries: AUDIT_ENTRIES } }),
    );
    await page.goto(AUDIT_PAGE);

    const rows = page.locator('tbody tr');
    await expect(rows).toHaveCount(2);
    await expect(rows.nth(0)).toContainText('alice@example.com');
    await expect(rows.nth(1)).toContainText('bob@example.com');

    const by = page.getByRole('columnheader', { name: 'By', exact: true });
    await by.getByRole('button').click();
    await expect(by).toHaveAttribute('aria-sort', 'ascending');
    await expect(rows.nth(0)).toContainText('alice@example.com');
    await expect(rows.nth(1)).toContainText('bob@example.com');

    await by.getByRole('button').click();
    await expect(by).toHaveAttribute('aria-sort', 'descending');
    await expect(rows.nth(0)).toContainText('bob@example.com');
    await expect(rows.nth(1)).toContainText('alice@example.com');
  });
});
