import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAdminCookie, addAuthCookie } from '../helpers/auth';
import { expectFocusOnMarkedTrigger, openMarkedRowMenu } from '../helpers/rowMenu';
import { toast } from '../helpers/toast';
import { LAST_ADMIN_USER_ID, USER_VIEW_TRADER } from '../fixtures';

// Feature 043: the config-ui admin Users section, against the mock IdentityService admin handlers. The BFF
// admin-gates every call; New user, Reset password and Edit roles are form pages in sheets (feature 391).

const USERS_PAGE = '/config-ui/users';
const IDENTITY = '**/config-ui/api/xstockstrat.identity.v1.IdentityService';

async function openUsers(page: Page) {
  await addAdminCookie(page);
  await page.goto(USERS_PAGE);
  await expect(page.getByRole('heading', { level: 1, name: 'Users' })).toBeVisible();
  await expect(page.getByText('bob@example.com')).toBeVisible();
}

async function chooseRowAction(page: Page, email: string, action: string) {
  await openMarkedRowMenu(page.getByRole('button', { name: `Actions for ${email}` }));
  await page.getByRole('menuitem', { name: action }).click();
}

test.describe('config-ui Users section (feature 043)', () => {
  test('AC-1/AC-10: lists users with roles/status and never shows a password', async ({ page }) => {
    await openUsers(page);
    await expect(page.getByText('root@example.com')).toBeVisible();
    await expect(page.getByText('Admin, Trader')).toBeVisible();
    await expect(page.locator('[data-slot="badge"]', { hasText: 'Inactive' })).toBeVisible();
    for (const header of ['Email', 'Roles', 'Status', 'Created']) {
      await expect(page.getByRole('columnheader', { name: header })).toBeVisible();
    }
    const body = (await page.locator('body').innerText()).toLowerCase();
    expect(body).not.toContain('password_hash');
    expect(body).not.toContain('$2b$');
  });

  test('AC-9: Users is reachable from the shell navigation (admin)', async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await addAdminCookie(page);
    await page.goto('/config-ui/audit');
    const usersLink = page
      .getByRole('navigation', { name: 'Primary' })
      .first()
      .getByRole('link', { name: 'Users' });
    await expect(usersLink).toBeVisible();
    await usersLink.click();
    await expect(page).toHaveURL(/\/config-ui\/users$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Users' })).toBeVisible();
  });

  test('a non-admin who opens the address is told the list is unavailable', async ({ page }) => {
    await addAuthCookie(page);
    await page.goto(USERS_PAGE);
    await expect(page.getByRole('heading', { level: 1, name: 'Users' })).toBeVisible();
    await expect(page.getByText('Users unavailable')).toBeVisible();
  });

  test('AC-11: deactivating the last admin says "cannot remove last admin" and keeps the row', async ({
    page,
  }) => {
    await openUsers(page);
    await chooseRowAction(page, 'root@example.com', 'Deactivate');
    await expect(page.getByRole('main').getByRole('alert')).toHaveText('cannot remove last admin');
    await expect(page.getByText('root@example.com')).toBeVisible();
    await expectFocusOnMarkedTrigger(page);
  });

  test('Deactivate acts at once and sends the new state', async ({ page }) => {
    await openUsers(page);
    const sent = page.waitForRequest((r) => r.url().endsWith('/SetUserActive'));
    await chooseRowAction(page, USER_VIEW_TRADER.email, 'Deactivate');
    expect((await sent).postDataJSON()).toEqual({ userId: USER_VIEW_TRADER.userId });
    await expect(page.locator('[role="alertdialog"]')).toHaveCount(0);
    await expectFocusOnMarkedTrigger(page);

    // An inactive user is offered the way back.
    await page.getByRole('button', { name: 'Actions for carol@example.com' }).click();
    await expect(page.getByRole('menuitem', { name: 'Reactivate' })).toBeVisible();
  });

  test('self-demotion guard: Admin is locked when editing own roles', async ({ page }) => {
    await openUsers(page);
    await chooseRowAction(page, 'test@example.com', 'Edit roles');
    const sheet = page.getByRole('dialog', { name: 'Edit roles — test@example.com' });
    await expect(sheet.getByText('You cannot remove your own admin role')).toBeVisible();
    const adminCheckbox = sheet.getByRole('checkbox', { name: /Admin.*locked/i });
    await expect(adminCheckbox).toBeChecked();
    await expect(adminCheckbox).toBeDisabled();
    await expect(sheet.getByRole('checkbox', { name: 'Trader' })).toBeEnabled();
    await expect(sheet.getByRole('checkbox', { name: 'Trader' })).toBeChecked();
    await expect(sheet.getByRole('checkbox', { name: 'Viewer' })).not.toBeChecked();
  });

  test('Edit roles saves the ticked roles, closes the sheet and returns focus to the row menu', async ({
    page,
  }) => {
    await openUsers(page);
    await chooseRowAction(page, USER_VIEW_TRADER.email, 'Edit roles');
    const sheet = page.getByRole('dialog', { name: `Edit roles — ${USER_VIEW_TRADER.email}` });
    await expect(page).toHaveURL(`/config-ui/users/${USER_VIEW_TRADER.userId}/roles`);
    await sheet.getByRole('checkbox', { name: 'Viewer' }).check();
    const sent = page.waitForRequest((r) => r.url().endsWith('/SetUserRoles'));
    await sheet.getByRole('button', { name: 'Save' }).click();
    expect((await sent).postDataJSON()).toEqual({
      userId: USER_VIEW_TRADER.userId,
      roles: ['ROLE_TRADER', 'ROLE_VIEWER'],
    });
    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Roles updated')).toBeVisible();
    await expectFocusOnMarkedTrigger(page);
  });

  test('the last-admin refusal is shown in the roles form, in the service’s own words', async ({
    page,
  }) => {
    await openUsers(page);
    await chooseRowAction(page, 'root@example.com', 'Edit roles');
    const sheet = page.getByRole('dialog', { name: 'Edit roles — root@example.com' });
    await sheet.getByRole('checkbox', { name: 'Admin' }).uncheck();
    await sheet.getByRole('button', { name: 'Save' }).click();
    await expect(sheet.getByRole('alert')).toContainText("Couldn't save. cannot remove last admin");
    await expect(sheet.getByRole('checkbox', { name: 'Admin' })).not.toBeChecked();
    await expect(page).toHaveURL(`/config-ui/users/${LAST_ADMIN_USER_ID}/roles`);
  });

  test('AC-8: Create user opens in a sheet, sends the user once and says so', async ({ page }) => {
    const urls: string[] = [];
    const sent: Record<string, unknown>[] = [];
    page.on('request', (request) => {
      urls.push(request.url());
      if (request.url().endsWith('/CreateUser')) sent.push(request.postDataJSON());
    });
    await openUsers(page);
    await page.getByRole('link', { name: 'Create user' }).click();
    const sheet = page.getByRole('dialog', { name: 'Create user' });
    await expect(page).toHaveURL('/config-ui/users/new');
    await expect(
      sheet.getByText('The password is set once here and is never displayed again.'),
    ).toBeVisible();
    await expect(sheet.getByRole('checkbox', { name: 'Trader' })).toBeChecked();

    await sheet.getByLabel('Email').fill('new@example.com');
    await sheet.getByLabel('Password').fill('a-strong-password');
    await sheet.getByRole('checkbox', { name: 'Viewer' }).check();
    await sheet.getByRole('button', { name: 'Create', exact: true }).click();

    await expect(sheet).toBeHidden();
    await expect(toast(page, 'User created')).toBeVisible();
    await expect(page).toHaveURL(USERS_PAGE);
    expect(sent).toEqual([
      {
        email: 'new@example.com',
        password: 'a-strong-password',
        roles: ['ROLE_TRADER', 'ROLE_VIEWER'],
      },
    ]);
    expect(urls.filter((url) => url.includes('a-strong-password'))).toEqual([]);
  });

  test('an empty Create user form is not sent and names what is missing', async ({ page }) => {
    let posted = false;
    await page.route(`${IDENTITY}/CreateUser`, (route) => {
      posted = true;
      return route.abort();
    });
    await openUsers(page);
    await page.getByRole('link', { name: 'Create user' }).click();
    const sheet = page.getByRole('dialog', { name: 'Create user' });
    await sheet.getByRole('button', { name: 'Create', exact: true }).click();
    await expect(sheet.getByText('Enter an email')).toBeVisible();
    await expect(sheet.getByText('Enter a password')).toBeVisible();
    expect(posted).toBe(false);
  });

  test('Create user has its own page, and the password never leaves in an address', async ({
    page,
  }) => {
    const urls: string[] = [];
    page.on('request', (request) => urls.push(request.url()));
    await addAdminCookie(page);
    await page.goto('/config-ui/users/new');
    await expect(page.getByRole('heading', { level: 1, name: 'Create user' })).toBeVisible();
    await page.getByLabel('Email').fill('page@example.com');
    await page.getByLabel('Password').fill('typed-pass-31337');
    await page.getByLabel('Password').press('Enter');
    await expect(toast(page, 'User created')).toBeVisible();
    await expect(page).toHaveURL(USERS_PAGE);
    expect(urls.filter((url) => url.includes('typed-pass-31337'))).toEqual([]);
  });

  test('Reset password sends the new password in the body only, and returns focus to the row menu', async ({
    page,
  }) => {
    const typed = 'reset-pass-31337';
    const urls: string[] = [];
    page.on('request', (request) => urls.push(request.url()));
    await openUsers(page);
    await chooseRowAction(page, USER_VIEW_TRADER.email, 'Reset password');
    const sheet = page.getByRole('dialog', { name: `Reset password — ${USER_VIEW_TRADER.email}` });
    await expect(page).toHaveURL(`/config-ui/users/${USER_VIEW_TRADER.userId}/password`);
    await expect(
      sheet.getByText('Sets a new password and signs the user out of existing sessions.'),
    ).toBeVisible();

    await sheet.getByRole('button', { name: 'Reset', exact: true }).click();
    await expect(sheet.getByText('Enter a password')).toBeVisible();

    await sheet.getByLabel('New password').fill(typed);
    const sent = page.waitForRequest((r) => r.url().endsWith('/UpdatePassword'));
    await sheet.getByLabel('New password').press('Enter');
    expect((await sent).postDataJSON()).toEqual({
      userId: USER_VIEW_TRADER.userId,
      newPassword: typed,
    });
    await expect(sheet).toBeHidden();
    await expect(toast(page, 'Password reset')).toBeVisible();
    expect(urls.filter((url) => url.includes(typed))).toEqual([]);
    await expectFocusOnMarkedTrigger(page);
  });

  test('Reset password has its own page, titled with the user', async ({ page }) => {
    await addAdminCookie(page);
    await page.goto(`/config-ui/users/${USER_VIEW_TRADER.userId}/password`);
    await expect(
      page.getByRole('heading', { level: 1, name: `Reset password — ${USER_VIEW_TRADER.email}` }),
    ).toBeVisible();
    await expect(page.getByLabel('New password')).toHaveAttribute('type', 'password');
  });

  test('an empty list invites the first user', async ({ page }) => {
    await page.route(`${IDENTITY}/ListUsers`, (route) => route.fulfill({ json: { users: [] } }));
    await addAdminCookie(page);
    await page.goto(USERS_PAGE);
    await expect(page.getByText('No users')).toBeVisible();
    await expect(page.getByText('Create the first user to get started.')).toBeVisible();
  });
});
