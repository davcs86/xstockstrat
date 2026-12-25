import { test as base } from '@playwright/test';

// The time a page gets to run its scripts. One that never does (an error page, scripts blocked by a spec)
// costs this once and the spec goes on.
const LIVE_TIMEOUT_MS = 5_000;

/**
 * Every spec's `test`: `page.goto` also waits until the page's scripts run (the root layout marks the document).
 * Before that a typed value or a chosen option can be put back by hydration, and a click on a sheet's link
 * follows the link. With JavaScript off (the no-js project) nothing is waited for.
 */
export const test = base.extend({
  page: async ({ page, javaScriptEnabled }, use) => {
    if (javaScriptEnabled !== false) {
      const goto = page.goto.bind(page);
      page.goto = async (url, options) => {
        const response = await goto(url, options);
        const html = (await response?.headerValue('content-type'))?.startsWith('text/html');
        if (html) {
          await page
            .locator('html[data-hydrated]')
            .waitFor({ state: 'attached', timeout: LIVE_TIMEOUT_MS })
            .catch(() => {});
        }
        return response;
      };
    }
    await use(page);
  },
});
