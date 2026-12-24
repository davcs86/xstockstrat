import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { SSO_IDENTITY, SSO_LINK_CONFIRMATION, SSO_LINK_PASSWORD } from '../fixtures/sso';
import { LINK_ERROR_MESSAGES } from '../../src/lib/ssoErrorCodes';

/**
 * /accounts/sso, Link single sign-on (features 345, 370, 391). The page calls /accounts/api/sso, …/link and
 * …/confirm from the browser, so these stub them; the flow through the stub issuer is in e2e/sso/accounts.spec.ts.
 */

const PAGE = '/accounts/sso';
const STATUS = '**/accounts/api/sso';
const LINK = '**/accounts/api/sso/link';
const CONFIRM = '**/accounts/api/sso/confirm';

const PENDING = {
  linkId: 'link-e2e-1',
  label: SSO_IDENTITY.email,
  accountEmail: SSO_IDENTITY.accountEmail,
};
type Status = { mode: string; linked: boolean; canLink: boolean; pending: typeof PENDING | null };
const NOT_LINKED: Status = { mode: 'both', linked: false, canLink: true, pending: null };

const json = (body: unknown, status = 200) => ({
  status,
  contentType: 'application/json',
  body: JSON.stringify(body),
});

/** The status the page reads; `state.status` can change between two reads. */
async function stubStatus(page: Page, first: Status) {
  const state = { status: first };
  await page.route(STATUS, (route) => route.fulfill(json(state.status)));
  return state;
}

const status = (page: Page) => page.getByTestId('sso-link-status');
const sheet = (page: Page) => page.getByRole('dialog', { name: 'Confirm link' });

test.describe('Accounts — Single sign-on', () => {
  test('an account that is not linked says so and offers Link SSO', async ({ page }) => {
    await stubStatus(page, NOT_LINKED);
    await addAuthCookie(page);
    await page.goto(PAGE);

    await expect(page.getByRole('heading', { level: 1, name: 'Single sign-on' })).toBeVisible();
    await expect(status(page)).toHaveText(
      'Your account is not linked to a single sign-on account.',
    );
    await expect(page.getByRole('button', { name: 'Link SSO' })).toBeVisible();
    await expect(sheet(page)).toHaveCount(0);
  });

  for (const mode of ['local', 'oidc']) {
    test(`in ${mode} the status is shown and there is no Link SSO`, async ({ page }) => {
      await stubStatus(page, { mode, linked: true, canLink: false, pending: null });
      await addAuthCookie(page);
      await page.goto(PAGE);
      await expect(status(page)).toHaveText('Your account is linked to a single sign-on account.');
      await expect(page.getByRole('button', { name: 'Link SSO' })).toHaveCount(0);
    });
  }

  test('a status that cannot be read says so', async ({ page }) => {
    await page.route(STATUS, (route) => route.fulfill(json({ error: 'failed' }, 503)));
    await addAuthCookie(page);
    await page.goto(PAGE);
    await expect(
      page.getByText('Single sign-on status is unavailable. Try again later.'),
    ).toBeVisible();
    await expect(status(page)).toHaveCount(0);
  });

  test('Link SSO posts the link start and goes where it answers', async ({ page }) => {
    await stubStatus(page, NOT_LINKED);
    let posts = 0;
    await page.route(LINK, (route) => {
      posts += route.request().method() === 'POST' ? 1 : 0;
      // The issuer's address in the real flow; here the page's own return address with a refusal.
      return route.fulfill(json({ url: `${PAGE}?error=no_access` }));
    });
    await addAuthCookie(page);
    await page.goto(PAGE);
    await page.getByRole('button', { name: 'Link SSO' }).click();

    await expect(page).toHaveURL(`${PAGE}?error=no_access`);
    await expect(page.getByRole('alert')).toHaveText(LINK_ERROR_MESSAGES.no_access);
    expect(posts).toBe(1);
  });

  test('a refused link start is told on the page', async ({ page }) => {
    await stubStatus(page, NOT_LINKED);
    await page.route(LINK, (route) => route.fulfill(json({ error: 'not_configured' }, 400)));
    await addAuthCookie(page);
    await page.goto(PAGE);
    await page.getByRole('button', { name: 'Link SSO' }).click();

    await expect(page.getByRole('alert')).toHaveText(LINK_ERROR_MESSAGES.not_configured);
    await expect(page).toHaveURL(PAGE);
  });

  test('a pending link asks for the password in a sheet, and the right one links the account', async ({
    page,
  }) => {
    const state = await stubStatus(page, { ...NOT_LINKED, pending: PENDING });
    let sent: unknown;
    await page.route(CONFIRM, (route) => {
      sent = route.request().postDataJSON();
      state.status = { ...NOT_LINKED, linked: true };
      return route.fulfill(json({ ok: true }));
    });
    await addAuthCookie(page);
    await page.goto(PAGE);

    await expect(sheet(page).getByText(SSO_LINK_CONFIRMATION)).toBeVisible();
    await sheet(page).getByLabel('Your xstockstrat password').fill(SSO_LINK_PASSWORD);
    await sheet(page).getByRole('button', { name: 'Confirm link' }).click();

    await expect(status(page)).toHaveText(/is linked/);
    await expect(sheet(page)).toHaveCount(0);
    expect(sent).toEqual({ linkId: PENDING.linkId, password: SSO_LINK_PASSWORD });
  });

  test('a wrong password is told under the field and the sheet stays', async ({ page }) => {
    await stubStatus(page, { ...NOT_LINKED, pending: PENDING });
    await page.route(CONFIRM, (route) =>
      route.fulfill(json({ error: 'invalid_credentials' }, 400)),
    );
    await addAuthCookie(page);
    await page.goto(PAGE);
    await sheet(page).getByLabel('Your xstockstrat password').fill('wrong-password');
    await sheet(page).getByRole('button', { name: 'Confirm link' }).click();

    await expect(sheet(page).getByText(LINK_ERROR_MESSAGES.invalid_credentials)).toBeVisible();
    await expect(sheet(page).getByLabel('Your xstockstrat password')).toHaveValue('wrong-password');
  });

  test('any other refusal is told on the page and the question is over', async ({ page }) => {
    const state = await stubStatus(page, { ...NOT_LINKED, pending: PENDING });
    await page.route(CONFIRM, (route) => {
      state.status = NOT_LINKED;
      return route.fulfill(json({ error: 'already_linked_other' }, 400));
    });
    await addAuthCookie(page);
    await page.goto(PAGE);
    await sheet(page).getByLabel('Your xstockstrat password').fill(SSO_LINK_PASSWORD);
    await sheet(page).getByRole('button', { name: 'Confirm link' }).click();

    await expect(page.getByText(LINK_ERROR_MESSAGES.already_linked_other)).toBeVisible();
    await expect(sheet(page)).toHaveCount(0);
  });

  test('Cancel closes the sheet and confirms nothing', async ({ page }) => {
    await stubStatus(page, { ...NOT_LINKED, pending: PENDING });
    let confirms = 0;
    await page.route(CONFIRM, (route) => {
      confirms += 1;
      return route.fulfill(json({ ok: true }));
    });
    await addAuthCookie(page);
    await page.goto(PAGE);
    await sheet(page).getByRole('button', { name: 'Cancel' }).click();

    await expect(sheet(page)).toHaveCount(0);
    await expect(status(page)).toHaveText(/not linked/);
    expect(confirms).toBe(0);
  });

  test('@AC-32 the password is sent in the body of one POST and never in an address', async ({
    page,
  }) => {
    await stubStatus(page, { ...NOT_LINKED, pending: PENDING });
    await page.route(CONFIRM, (route) =>
      route.fulfill(json({ error: 'invalid_credentials' }, 400)),
    );
    const urls: string[] = [];
    const bodies: string[] = [];
    page.on('request', (request) => {
      urls.push(request.url());
      if (request.method() === 'POST') bodies.push(request.postData() ?? '');
    });
    await addAuthCookie(page);
    await page.goto(PAGE);

    const form = sheet(page).locator('form');
    await expect(form).toHaveAttribute('method', 'POST');
    await sheet(page).getByLabel('Your xstockstrat password').fill(SSO_LINK_PASSWORD);
    await page.keyboard.press('Enter');
    await expect(sheet(page).getByText(LINK_ERROR_MESSAGES.invalid_credentials)).toBeVisible();

    expect(urls.filter((url) => url.includes(SSO_LINK_PASSWORD))).toEqual([]);
    expect(bodies.filter((body) => body.includes(SSO_LINK_PASSWORD))).toHaveLength(1);
    await expect(page).toHaveURL(PAGE);
  });
});
