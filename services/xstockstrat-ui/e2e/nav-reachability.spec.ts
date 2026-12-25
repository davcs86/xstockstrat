import { expect } from '@playwright/test';
import { test } from './helpers/test';
import { navPages, openPage } from './helpers/pages';

// Constitution C-10: every screen stays reachable from the one navigation model (src/lib/nav.ts).
test('every navigation entry opens its page, and marks itself as the current one', async ({
  page,
}) => {
  test.setTimeout(180_000);
  const hrefs = await navPages(page);
  expect(new Set(hrefs).size, 'each page is linked once').toBe(hrefs.length);
  for (const href of hrefs) {
    await test.step(href, async () => {
      await openPage(page, href);
      // A page may add its own default query (/config-ui adds ?env=); it must not leave its address.
      expect(new URL(page.url()).pathname, 'the page stayed at its address').toBe(href);
      const current = page
        .getByRole('navigation', { name: 'Primary' })
        .first()
        .locator('a[aria-current="page"]');
      await expect(current).toHaveCount(1);
      await expect(current).toHaveAttribute('href', href);
    });
  }
});
