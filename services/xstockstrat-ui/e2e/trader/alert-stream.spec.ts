import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { bellOf, badgeOf, stubNotify } from '../helpers/alertReadState';
import {
  ALERT_STREAM_HELD,
  ALERT_STREAM_HOLD_MS,
  ALERT_STREAM_HOLD_TRACE_ID,
  DRAWER_ALERT_CLEAR_A,
  DRAWER_ALERT_CLEAR_B,
  DRAWER_ALERT_STORED_READ,
  DRAWER_ALERT_STORED_UNREAD,
  DRAWER_ALERT_STREAMED,
} from '../fixtures/alerts';
import { DEFAULT_UNARY_TIMEOUT_MS } from '../../src/lib/deadlines';

/**
 * The shell's alert bell and its sheet, on a trader page. The first tests use the shared mock (ListAlerts with
 * unreadOnly answers its 2 stored unread rows and the 3 streamed ones); the feature-339 scenarios stub
 * ListAlerts, MarkAlertRead and StreamAlerts per test. That a mark persists is asserted on what was sent; the
 * inbox's own view of it is in the notifications spec.
 */

const sheetOf = (page: import('@playwright/test').Page) =>
  page.getByRole('dialog', { name: 'Alerts' });

test.describe('AlertStream', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
  });

  test('the bell is in the header of the page', async ({ page }) => {
    await page.goto('/trader');
    await expect(
      page.locator('[data-slot="app-shell-header"]').getByRole('button', { name: /^Alerts/ }),
    ).toBeVisible();
  });

  test('the bell counts the merged unread list before and after the sheet opens', async ({
    page,
  }) => {
    await page.goto('/trader');
    // 2 stored unread and 3 streamed (feature 339).
    await expect(badgeOf(page)).toHaveText('5');
    await expect(bellOf(page)).toHaveAccessibleName('Alerts, 5 unread');
    await bellOf(page).click();
    await expect(sheetOf(page)).toBeVisible();
    await expect(badgeOf(page)).toHaveText('5');
  });

  test('the sheet lists the alerts by title, each with its severity in words', async ({ page }) => {
    await page.goto('/trader');
    await expect(badgeOf(page)).toBeVisible();
    await bellOf(page).click();
    // alert-stream-002 is 'Order rejected', severity CRITICAL.
    const rejected = sheetOf(page).getByRole('listitem').filter({ hasText: 'Order rejected' });
    await expect(rejected).toBeVisible();
    await expect(rejected.locator('[data-slot="badge"]')).toHaveText(/critical/i);
  });

  test('a high-severity alert turns the count to the destructive colour', async ({ page }) => {
    await page.goto('/trader');
    await expect(badgeOf(page)).toHaveClass(/bg-destructive/);
  });

  test('the alert stream outlives the unary default deadline (feature 271 @AC-5)', async ({
    page,
  }) => {
    test.setTimeout(ALERT_STREAM_HOLD_MS + 45_000);
    await page.setExtraHTTPHeaders({ 'x-trace-id': ALERT_STREAM_HOLD_TRACE_ID });
    await page.goto('/trader');
    const t0 = Date.now();
    await expect(badgeOf(page)).toBeVisible({ timeout: 10000 });
    await bellOf(page).click();
    await expect(page.getByText(ALERT_STREAM_HELD.title)).toBeVisible({
      timeout: ALERT_STREAM_HOLD_MS + 15_000,
    });
    expect(Date.now() - t0).toBeGreaterThanOrEqual(DEFAULT_UNARY_TIMEOUT_MS);
  });
});

test.describe('The alerts sheet lists unread alerts (feature 339)', () => {
  test.beforeEach(async ({ page }) => {
    await addAuthCookie(page);
  });

  test('@AC-3 the sheet lists stored unread alerts and not read ones', async ({ page }) => {
    await stubNotify(page, [DRAWER_ALERT_STORED_UNREAD, DRAWER_ALERT_STORED_READ], 'held');
    await page.goto('/trader');
    await expect(badgeOf(page)).toHaveText('1');
    await bellOf(page).click();
    await expect(sheetOf(page).getByText(DRAWER_ALERT_STORED_UNREAD.title)).toBeVisible();
    await expect(sheetOf(page).getByText(DRAWER_ALERT_STORED_READ.title)).toHaveCount(0);
  });

  test('@AC-4 marking an alert read takes it off the list and is sent to the service', async ({
    page,
  }) => {
    const notify = await stubNotify(page, [DRAWER_ALERT_STORED_UNREAD], 'held');
    await page.goto('/trader');
    await expect(badgeOf(page)).toHaveText('1');
    await bellOf(page).click();
    await sheetOf(page)
      .getByRole('button', { name: `Mark read: ${DRAWER_ALERT_STORED_UNREAD.title}` })
      .click();
    await expect(sheetOf(page).getByText('No alerts')).toBeVisible();
    await expect(badgeOf(page)).toHaveCount(0);
    await expect(bellOf(page)).toHaveAccessibleName('Alerts');
    expect(notify.markedIds).toEqual([DRAWER_ALERT_STORED_UNREAD.alertId]);
  });

  test('@AC-5 a streamed alert raises the count and is listed first', async ({ page }) => {
    const notify = await stubNotify(page, [DRAWER_ALERT_STORED_UNREAD], 'gated');
    await page.goto('/trader');
    await expect(badgeOf(page)).toHaveText('1');
    await expect.poll(() => notify.streamAttempts).toBeGreaterThan(0);

    notify.streamed.push(DRAWER_ALERT_STREAMED);
    notify.release();
    await expect(badgeOf(page)).toHaveText('2', { timeout: 10000 });

    await bellOf(page).click();
    const rows = sheetOf(page).getByRole('listitem');
    await expect(rows).toHaveCount(2);
    await expect(rows.nth(0)).toContainText(DRAWER_ALERT_STREAMED.title);
    await expect(rows.nth(1)).toContainText(DRAWER_ALERT_STORED_UNREAD.title);
  });

  test('@AC-9 an alert both streamed and stored is listed once', async ({ page }) => {
    const notify = await stubNotify(page, [], 'gated');
    await page.goto('/trader');
    await expect.poll(() => notify.listCalls, { timeout: 10000 }).toBeGreaterThan(0);
    await expect.poll(() => notify.streamAttempts, { timeout: 10000 }).toBeGreaterThan(0);

    notify.streamed.push(DRAWER_ALERT_STREAMED);
    notify.release();
    notify.stored.push({ ...DRAWER_ALERT_STREAMED, read: false });
    await expect(badgeOf(page)).toHaveText('1', { timeout: 10000 });

    await bellOf(page).click();
    await expect(sheetOf(page).getByText(DRAWER_ALERT_STREAMED.title, { exact: true })).toHaveCount(
      1,
    );
    await expect(badgeOf(page)).toHaveText('1');
  });

  test('@AC-10 Clear all marks every unread alert read', async ({ page }) => {
    const notify = await stubNotify(page, [DRAWER_ALERT_CLEAR_A, DRAWER_ALERT_CLEAR_B], 'held');
    await page.goto('/trader');
    await expect(badgeOf(page)).toHaveText('2');
    await bellOf(page).click();
    await sheetOf(page).getByRole('button', { name: 'Clear all', exact: true }).click();
    await expect(sheetOf(page).getByText('No alerts')).toBeVisible();
    await expect(badgeOf(page)).toHaveCount(0);
    expect([...notify.markedIds].sort()).toEqual(
      [DRAWER_ALERT_CLEAR_A.alertId, DRAWER_ALERT_CLEAR_B.alertId].sort(),
    );
  });
});
