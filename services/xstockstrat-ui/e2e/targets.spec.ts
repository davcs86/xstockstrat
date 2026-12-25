import { expect } from '@playwright/test';
import { test } from './helpers/test';
import { addAdminCookie } from './helpers/auth';
import { EPSILON, MIN_TARGET, MIN_TEXT, TARGETS, measure, overflow } from './helpers/layoutFloor';
import { EXTRA_PAGES, navPages, openPage } from './helpers/pages';

// The design system's floor on every page at a phone's width: each control at least 44 × 44 px, text at least
// 12 px, and no sideways scroll, also with text at 200 %.
test('every page at 390 px: targets 44 × 44 px, text 12 px, no sideways scroll at 100 and 200 % text', async ({
  page,
}) => {
  test.setTimeout(600_000);
  const pages = [...(await navPages(page)), ...EXTRA_PAGES];
  await addAdminCookie(page);
  await page.setViewportSize({ width: 390, height: 844 });
  for (const path of pages) {
    await test.step(path, async () => {
      await openPage(page, path);
      const { small, tiny } = await page.evaluate(measure, {
        root: null,
        selector: TARGETS,
        minTarget: MIN_TARGET,
        minText: MIN_TEXT,
        epsilon: EPSILON,
      });
      expect.soft(small, `${path}: controls under ${MIN_TARGET} × ${MIN_TARGET} px`).toEqual([]);
      expect.soft(tiny, `${path}: text under ${MIN_TEXT} px`).toEqual([]);
      const none = { page: 0, past: [] };
      expect.soft(await page.evaluate(overflow, null), `${path}: sideways scroll`).toEqual(none);
      await page.evaluate(() => (document.documentElement.style.fontSize = '200%'));
      expect
        .soft(await page.evaluate(overflow, null), `${path}: sideways scroll at 200 % text`)
        .toEqual(none);
      await page.evaluate(() => (document.documentElement.style.fontSize = ''));
    });
  }
});
