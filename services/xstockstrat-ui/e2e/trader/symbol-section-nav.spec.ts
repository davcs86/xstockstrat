import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { chartReady, openSymbol, watchlist } from '../helpers/symbolPage';

// The symbol page's section nav: four links to the page's sections, which all stay mounted; the one in view is
// marked, by its link (aria-current) and its check.
const nav = (page: Page) => page.getByRole('navigation', { name: 'Symbol navigation' });
const section = (page: Page, name: string) => nav(page).getByRole('link', { name, exact: true });

test.describe('Symbol section nav', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
  });

  for (const symbol of ['AAPL', 'ZZZZ']) {
    test(`${symbol}: the same four sections, held or not, each a link to its anchor`, async ({
      page,
    }) => {
      await openSymbol(page, `/trader/positions/${symbol}`);
      await expect(nav(page).getByRole('link')).toHaveText([
        'Overview',
        'Trade',
        'Research',
        'Analysis',
      ]);
      for (const id of ['overview', 'trade', 'research', 'analysis']) {
        await expect(nav(page).locator(`a[href="#${id}"]`)).toHaveCount(1);
        await expect(page.locator(`#${id}`)).toHaveCount(1);
      }
      await expect(section(page, 'Overview')).toHaveAttribute('aria-current', 'location');
      await expect(nav(page).locator('[aria-current]')).toHaveCount(1);
    });
  }

  test('a link jumps to its section and is marked; what the section holds stays mounted', async ({
    page,
  }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    await section(page, 'Analysis').click();
    await expect(section(page, 'Analysis')).toHaveAttribute('aria-current', 'location');
    await expect(section(page, 'Overview')).not.toHaveAttribute('aria-current');
    await expect(page).toHaveURL('/trader/positions/AAPL#analysis');
    await expect(page.getByRole('heading', { name: 'Analysis' })).toBeInViewport();
    // The bar stays in reach while the page scrolls under it.
    await expect(nav(page)).toBeInViewport();
  });

  test('an address that names a section opens on it, and stays on it while the page loads', async ({
    page,
  }) => {
    // The chart's bars come late: everything above the section grows after the page has opened on it.
    await page.route('**/xstockstrat.marketdata.v1.MarketDataService/GetBars', async (route) => {
      await new Promise((done) => setTimeout(done, 1500));
      await route.fallback();
    });
    await openSymbol(page, '/trader/positions/AAPL#analysis');
    await chartReady(page);
    await expect(section(page, 'Analysis')).toHaveAttribute('aria-current', 'location');
    await expect(page.getByRole('heading', { name: 'Analysis' })).toBeInViewport();

    // Once the person moves the page it is theirs: content that changes size brings nothing back.
    const opened = await page.evaluate(() => scrollY);
    await page.mouse.move(700, 400);
    await page.mouse.wheel(0, -600);
    await expect.poll(() => page.evaluate(() => scrollY)).toBeLessThan(opened - 300);
    const moved = await page.evaluate(() => scrollY);
    await page.evaluate(async () => {
      document.body.append(document.createElement('hr'));
      await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
    });
    expect(await page.evaluate(() => scrollY)).toBe(moved);
  });

  test('@AC-4 a section link keeps the ?strategy= of the address', async ({ page }) => {
    await watchlist(page, 'AAPL');
    await openSymbol(page, '/trader/positions/AAPL?strategy=strat-live-001#overview');
    const readiness = page.getByTestId('signal-readiness');
    await expect(readiness.getByText('2/3 conditions')).toBeVisible();

    await section(page, 'Analysis').click();
    await expect(page).toHaveURL('/trader/positions/AAPL?strategy=strat-live-001#analysis');
    await expect(readiness.getByText('2/3 conditions')).toBeVisible();
  });

  test('scrolling a lower section into view marks it, without a click', async ({ page }) => {
    await openSymbol(page, '/trader/positions/AAPL');
    await expect(section(page, 'Overview')).toHaveAttribute('aria-current', 'location');
    // The section's top goes clearly above the bar's lower edge.
    await page.evaluate(() => {
      const trade = document.getElementById('trade')!;
      scrollTo(0, scrollY + trade.getBoundingClientRect().top - 60);
    });
    await expect(section(page, 'Trade')).toHaveAttribute('aria-current', 'location');
    await expect(nav(page).locator('[aria-current]')).toHaveCount(1);
  });

  test('at a phone width the Trade panels are tabs, and a hidden one stays mounted', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await openSymbol(page, '/trader/positions/AAPL');
    const tabs = page.getByRole('tablist', { name: 'Trade panels' });
    await expect(tabs.getByRole('tab')).toHaveText([
      'Position',
      'Risk & exit',
      "Why it's held",
      'Orders & fills',
    ]);
    await expect(tabs.getByRole('tab', { name: 'Position' })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    await tabs.getByRole('tab', { name: 'Orders & fills' }).click();
    await expect(page.getByRole('heading', { name: 'Orders & fills · AAPL' })).toBeVisible();
    await expect(page.locator('h3', { hasText: /^Position$/ })).toBeAttached();
    await expect(page.locator('h3', { hasText: /^Position$/ })).toBeHidden();
    // The way to trade is the card's own action, at every width.
    await expect(page.locator('#trade').getByRole('link', { name: 'Place order' })).toBeVisible();
  });
});
