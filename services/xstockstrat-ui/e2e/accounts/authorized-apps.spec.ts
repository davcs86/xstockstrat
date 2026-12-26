import { randomUUID } from 'node:crypto';
import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie, addCookieWithRoles, TEST_REFRESH_TOKEN } from '../helpers/auth';
import {
  expectFocusOnMarkedTrigger,
  expectRowMenuSettled,
  openMarkedRowMenu,
} from '../helpers/rowMenu';
import { toast } from '../helpers/toast';
import { APPS_REVOKE_FAILS } from '../fixtures/users';

/**
 * /accounts/authorized-apps (features 051 and 391). The page is loaded on the server, so it reads the mock
 * backend: IdentityService.listAuthorizedApps answers one app until the calling user revokes it. A test that
 * revokes signs in as a user of its own, so it changes nothing another test reads, also on a retry.
 */

const PAGE = '/accounts/authorized-apps';
const APP = 'Claude.ai (E2E)';
const DISCONNECT = `Disconnect ${APP}`;
const ACTIONS = `Actions for ${APP}`;
// The kit's SENTENCES.serverError: its package cannot be imported outside the app's bundle.
const SERVER_ERROR = 'Something went wrong on our side. Try again in a moment.';

async function signInAsNewUser(page: Page): Promise<void> {
  const id = `test-user-apps-${randomUUID()}`;
  await addCookieWithRoles(page, [], { id, email: `${id}@example.com` });
}

const apps = (page: Page) => page.getByRole('list', { name: 'Authorized apps' });
const title = (page: Page) =>
  apps(page).locator('[data-slot=row-list-text]').getByText(APP, { exact: true });
const question = (page: Page) => page.getByRole('alertdialog', { name: `${DISCONNECT}?` });
const actions = (page: Page) => apps(page).getByRole('button', { name: ACTIONS });

/** Chooses Disconnect from the row's actions menu, through a marked trigger. */
async function chooseDisconnect(page: Page): Promise<void> {
  await openMarkedRowMenu(actions(page));
  await page.getByRole('menuitem', { name: 'Disconnect' }).click();
}

test.describe('Accounts — My Authorized Apps', () => {
  test('unauthenticated visit redirects to /auth/login', async ({ page }) => {
    const res = await page.request.get(PAGE, { maxRedirects: 0 });
    expect(res.status()).toBe(303);
    expect(res.headers()['location']).toBe('/auth/login?redirect=%2Faccounts%2Fauthorized-apps');
  });

  test('authenticated session lists the authorized apps via the real BFF', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);

    await expect(page.getByRole('heading', { level: 1, name: 'My Authorized Apps' })).toBeVisible();
    const row = apps(page).getByRole('listitem');
    await expect(row).toHaveCount(1);
    await expect(title(page)).toBeVisible();
    await expect(row.getByText('oauthc_e2e')).toBeVisible();
    // "Last refreshed", not "Last used" (feature 051); the mock app was never refreshed.
    await expect(row.getByText('Last refreshed —')).toBeVisible();
    await expect(row.locator('time')).toHaveText(/\d/);
    await expect(row.getByRole('button', { name: ACTIONS })).toBeVisible();
  });

  test('Disconnect → confirm → row disappears after revoke', async ({ page }) => {
    await signInAsNewUser(page);
    await page.goto(PAGE);
    await chooseDisconnect(page);

    await expect(question(page)).toContainText('It will lose access until you re-authorize it.');
    await question(page).getByRole('button', { name: 'Disconnect', exact: true }).click();

    await expect(page.getByText('haven’t authorized any apps')).toBeVisible();
    await expect(apps(page)).toHaveCount(0);
    await expect(toast(page, `${APP} disconnected`)).toBeVisible();

    // The revoke is stored: a new load shows no app.
    await page.reload();
    await expect(page.getByText('haven’t authorized any apps')).toBeVisible();
  });

  test('Connect section shows the agent URL, a copy control and the agent status', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);

    // AGENT_PUBLIC_URL is a dead port in e2e (playwright.config.ts), so the server's probe is refused.
    await expect(page.getByText('Agent status:')).toBeVisible();
    await expect(page.getByText('Unreachable', { exact: true })).toBeVisible();
    await expect(page.getByLabel('MCP connector URL')).toHaveValue('http://127.0.0.1:9099');
    await expect(page.getByRole('button', { name: 'Copy', exact: true })).toBeVisible();
  });

  test('Copy puts the connector URL on the clipboard and says so', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write']);
    await addAuthCookie(page);
    await page.goto(PAGE);
    await page.getByRole('button', { name: 'Copy', exact: true }).click();
    await expect(page.getByText('Copied', { exact: true })).toBeVisible();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('http://127.0.0.1:9099');
  });

  test('no token/secret strings appear in the rendered page', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);
    await expect(title(page)).toBeVisible();

    const html = await page.content();
    expect(html).not.toContain(TEST_REFRESH_TOKEN);
    expect(html.toLowerCase()).not.toContain('token_hash');
  });
});

// Feature 350's scenarios for this page.
test.describe('Disconnect confirm flow (feature 350)', () => {
  test('@AC-6 dismissing Disconnect leaves nothing over the page, which answers the first click', async ({
    page,
  }) => {
    await addAuthCookie(page);
    await page.goto(PAGE);
    await chooseDisconnect(page);
    await question(page).getByRole('button', { name: 'Cancel', exact: true }).click();

    await expectRowMenuSettled(page);
    await expectFocusOnMarkedTrigger(page);
    await actions(page).click();
    await expect(page.getByRole('menuitem', { name: 'Disconnect' })).toBeVisible();
  });

  test('@AC-4 confirming Disconnect moves focus into the main content when the row disappears', async ({
    page,
  }) => {
    await signInAsNewUser(page);
    await page.goto(PAGE);
    await chooseDisconnect(page);
    await question(page).getByRole('button', { name: 'Disconnect', exact: true }).click();

    await expect(page.getByText('haven’t authorized any apps')).toBeVisible();
    await expectRowMenuSettled(page);
    const main = page.getByRole('main');
    await expect(main).toBeFocused();
    await page.keyboard.press('Tab');
    // The first control of the main region: the shell's own row comes before the page's.
    await expect(main.locator(':focus')).toHaveCount(1);
  });

  test('@AC-9 a failed Disconnect is told in the question, and focus returns to the same row', async ({
    page,
  }) => {
    await addCookieWithRoles(page, [], APPS_REVOKE_FAILS);
    await page.goto(PAGE);
    await chooseDisconnect(page);
    const confirm = question(page).getByRole('button', { name: 'Disconnect', exact: true });
    await confirm.click();

    await expect(question(page).getByRole('alert')).toHaveText(SERVER_ERROR);
    await expect(confirm).toBeFocused();
    await expect(apps(page).getByRole('listitem')).toHaveCount(1);

    await question(page).getByRole('button', { name: 'Cancel', exact: true }).click();
    await expectRowMenuSettled(page);
    await expectFocusOnMarkedTrigger(page);
  });
});
