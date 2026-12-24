import AxeBuilder from '@axe-core/playwright';
import { expect, type Page } from '@playwright/test';
import { test } from './helpers/test';
import { BASE_URL, REFUSED_PASSWORD } from './helpers/auth';
import { EPSILON, MIN_TARGET, MIN_TEXT, TARGETS, measure, overflow } from './helpers/layoutFloor';
import { TEST_USER_EMAIL } from './fixtures/users';

/**
 * /auth/oauth-login: the MCP agent's authorization step (feature 391 design §4.2). playwright.config.ts sets
 * AGENT_PUBLIC_URL=http://127.0.0.1:9099, a dead port, so the agent's callback is answered here.
 */

const AGENT_CALLBACK = 'http://127.0.0.1:9099/oauth/callback';
const PASSWORD = 'correct horse battery staple';
const pageFor = (agentCb: string, rest = '&txn=x&state=y') =>
  `/auth/oauth-login?agent_cb=${encodeURIComponent(agentCb)}${rest}`;

/** The answer to the form's post. The browser then follows it to the dead port, which no test waits for. */
const posted = (page: Page) =>
  page.waitForResponse((response) => response.request().method() === 'POST');

test.describe('OAuth login — agent_cb is never followed unless it is the agent callback', () => {
  for (const agentCb of ['javascript:alert(document.domain)//', 'https://attacker.example/cb']) {
    test(`rejects agent_cb=${agentCb}`, async ({ page }) => {
      await page.goto(pageFor(agentCb));
      await expect(
        page.getByRole('heading', { level: 1, name: 'Authorize Agent Access', exact: true }),
      ).toBeVisible();
      await expect(page.getByText('Invalid OAuth authorization request.')).toBeVisible();
      await expect(page.getByRole('button', { name: 'Authorize' })).toHaveCount(0);
      await expect(page.locator('form')).toHaveCount(0);
    });
  }

  for (const [missing, rest] of [
    ['txn', '&state=y'],
    ['state', '&txn=x'],
  ]) {
    test(`shows no form without ${missing}`, async ({ page }) => {
      await page.goto(pageFor(AGENT_CALLBACK, rest));
      await expect(page.getByText('Invalid OAuth authorization request.')).toBeVisible();
      await expect(page.locator('form')).toHaveCount(0);
    });
  }

  test('a post for a callback that is not the agent’s signs nobody in and redirects nowhere', async ({
    page,
  }) => {
    const res = await page.request.post(pageFor('https://attacker.example/cb'), {
      form: { username: TEST_USER_EMAIL, password: PASSWORD },
      maxRedirects: 0,
    });
    expect(res.status()).toBe(400);
    expect(res.headers()['location']).toBeUndefined();
    expect(res.headers()['set-cookie']).toBeUndefined();
  });

  test('renders the form for the server-resolved agent callback', async ({ page }) => {
    await page.goto(pageFor(AGENT_CALLBACK));
    await expect(
      page.getByRole('heading', {
        level: 1,
        name: 'xstockstrat Platform — Authorize Agent Access',
      }),
    ).toBeVisible();
    await expect(page.getByRole('button', { name: 'Authorize' })).toBeVisible();
    // An authorization step, not the operator sign-in: no extended session here.
    await expect(page.getByRole('checkbox', { name: /remember me/i })).toHaveCount(0);
  });

  test('OAuth login page does not show the Remember me checkbox', async ({ page }) => {
    await page.goto('/auth/oauth-login');
    await expect(page.getByRole('checkbox', { name: /remember me/i })).toHaveCount(0);
  });
});

test.describe('OAuth login — Authorize', () => {
  test('signs in and redirects to the agent callback with only txn and state', async ({ page }) => {
    await page.goto(pageFor(AGENT_CALLBACK, '&txn=signed.txn%2Bblob&state=s%20tate'));
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill(PASSWORD);
    const answer = posted(page);
    await page.getByRole('button', { name: 'Authorize' }).click();
    const response = await answer;

    expect(response.status()).toBe(303);
    expect(response.headers()['location']).toBe(
      `${AGENT_CALLBACK}?txn=signed.txn%2Bblob&state=s%20tate`,
    );
    // The agent reads the person from the session cookie: a session cookie, never "remember me".
    const access = (await response.headerValues('set-cookie')).find((cookie) =>
      cookie.startsWith('access_token='),
    );
    expect(access).toContain('HttpOnly');
    expect(access).not.toContain('Max-Age');
  });

  test('a wrong password says so, keeps the email and redirects nowhere', async ({ page }) => {
    await page.goto(pageFor(AGENT_CALLBACK));
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill(REFUSED_PASSWORD);
    const answer = posted(page);
    await page.getByRole('button', { name: 'Authorize' }).click();
    expect((await answer).status()).toBe(401);

    await expect(page.getByRole('alert')).toHaveText('Incorrect username or password');
    await expect(page.getByLabel('Email')).toHaveValue(TEST_USER_EMAIL);
    await expect(page.getByLabel('Password')).toHaveValue('');
    await expect(page.getByRole('button', { name: 'Authorize' })).toBeVisible();
  });

  test('an empty form names what is missing', async ({ page }) => {
    await page.goto(pageFor(AGENT_CALLBACK));
    await page.getByRole('button', { name: 'Authorize' }).click();
    await expect(page.getByText('Enter your email')).toBeVisible();
    await expect(page.getByText('Enter your password')).toBeVisible();
  });

  test('@AC-32 the password is posted and never part of an address', async ({ page }) => {
    const urls: string[] = [];
    page.on('request', (request) => urls.push(request.url()));
    await page.goto(pageFor(AGENT_CALLBACK));
    await expect(page.locator('form')).toHaveAttribute('method', 'POST');
    await page.getByLabel('Email').fill(TEST_USER_EMAIL);
    await page.getByLabel('Password').fill(PASSWORD);
    const answer = posted(page);
    await page.keyboard.press('Enter');
    const response = await answer;

    expect(response.request().postData()).toContain('password=');
    expect(response.headers()['location']).toBe(`${AGENT_CALLBACK}?txn=x&state=y`);
    const typed = [PASSWORD, encodeURIComponent(PASSWORD), PASSWORD.replaceAll(' ', '+')];
    expect(urls.filter((url) => typed.some((value) => url.includes(value)))).toEqual([]);
  });

  test('GET /auth/oauth-login is served no-store', async ({ page }) => {
    const res = await page.request.get('/auth/oauth-login');
    expect(res.status()).toBe(200);
    expect((res.headers()['cache-control'] ?? '').toLowerCase()).toContain('no-store');
  });
});

// Outside the shell, so the signed-in sweeps (a11y.spec.ts, targets.spec.ts) do not reach it.
test.describe("OAuth login — the kit's floor", () => {
  const PAGES = [pageFor(AGENT_CALLBACK), '/auth/oauth-login'];

  for (const theme of ['light', 'dark'] as const) {
    test(`passes axe in the ${theme} theme at 390 and 1280 px`, async ({ page, context }) => {
      await page.emulateMedia({ colorScheme: theme });
      await context.addCookies([{ name: 'tenantkit_theme', value: theme, url: BASE_URL }]);
      for (const path of PAGES) {
        for (const width of [390, 1280]) {
          await page.setViewportSize({ width, height: 900 });
          await page.goto(path);
          const { violations } = await new AxeBuilder({ page }).analyze();
          expect.soft(violations, `${path} at ${width} px`).toEqual([]);
        }
      }
    });
  }

  test('at 390 px: targets 44 × 44 px, text 12 px, no sideways scroll at 100 and 200 % text', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const none = { page: 0, past: [] };
    for (const path of PAGES) {
      await page.goto(path);
      await page.evaluate(() => document.fonts.ready);
      const floor = {
        selector: TARGETS,
        minTarget: MIN_TARGET,
        minText: MIN_TEXT,
        epsilon: EPSILON,
      };
      expect.soft(await page.evaluate(measure, { root: null, ...floor }), path).toEqual({
        small: [],
        tiny: [],
      });
      expect.soft(await page.evaluate(overflow, null), path).toEqual(none);
      await page.evaluate(() => (document.documentElement.style.fontSize = '200%'));
      expect.soft(await page.evaluate(overflow, null), `${path} at 200 % text`).toEqual(none);
    }
  });
});
