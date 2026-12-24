import { expect, type Locator, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { openSymbol, panelTab } from '../helpers/symbolPage';
import {
  FUNDAMENTALS_LYFT,
  LYFT_SOURCE_LABEL_OPPORTUNITIES,
  POSITION_LYFT_WIDE,
} from '../fixtures';

// The symbol page's stat tiles at a 384 px phone (feature 339): every long value stays inside its own tile,
// however it is formatted.
test.use({ viewport: { width: 384, height: 844 } });

const GET_FUNDAMENTALS = '**/xstockstrat.marketdata.v1.MarketDataService/GetFundamentals';
const GET_POSITION = '**/xstockstrat.portfolio.v1.PortfolioService/GetPosition';
const LIST_OPPORTUNITIES = '**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities';

const routeJson = (page: Page, path: string, body: unknown) =>
  page.route(path, (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) }),
  );

type Box = { x: number; y: number; width: number; height: number };

const intersects = (a: Box, b: Box) =>
  a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

const tiles = (scope: Locator) => scope.locator('[data-slot="stat-tile"]');
const tileByLabel = (scope: Locator, label: string) =>
  tiles(scope).filter({ has: scope.page().getByText(label, { exact: true }) });
const tileLabel = (tile: Locator) => tile.locator(':scope > div').first();
const tileValue = (tile: Locator) => tile.locator(':scope > .tabular-nums');

async function box(locator: Locator): Promise<Box> {
  const b = await locator.boundingBox();
  expect(b, 'element has a layout box').not.toBeNull();
  return b as Box;
}

async function expectTileFits(scope: Locator, label: string) {
  const tile = tileByLabel(scope, label);
  const value = tileValue(tile);
  await expect(value).toBeVisible();

  const { scrollWidth, clientWidth } = await value.evaluate((el) => ({
    scrollWidth: el.scrollWidth,
    clientWidth: el.clientWidth,
  }));
  expect(scrollWidth, `${label} value overflows its box`).toBeLessThanOrEqual(clientWidth);

  const tileBox = await box(tile);
  const valueBox = await box(value);
  expect(valueBox.x).toBeGreaterThanOrEqual(tileBox.x);
  expect(valueBox.y).toBeGreaterThanOrEqual(tileBox.y);
  expect(valueBox.x + valueBox.width).toBeLessThanOrEqual(tileBox.x + tileBox.width);
  expect(valueBox.y + valueBox.height).toBeLessThanOrEqual(tileBox.y + tileBox.height);

  const siblings = tile.locator('xpath=../div[@data-slot="stat-tile"]');
  const count = await siblings.count();
  expect(count, 'tile has neighbours in its grid').toBeGreaterThan(1);
  let others = 0;
  for (let i = 0; i < count; i++) {
    const other = siblings.nth(i);
    if ((await tileLabel(other).innerText()) === label) continue;
    others++;
    expect(
      intersects(valueBox, await box(tileValue(other))),
      `${label} value overlaps a neighbour`,
    ).toBe(false);
  }
  expect(others).toBe(count - 1);
}

const fundamentalsCard = (page: Page) =>
  page.locator('[data-slot="card"]', {
    has: page.getByRole('heading', { name: 'Fundamentals', exact: true }),
  });

for (const [marketCap, compact] of [
  [FUNDAMENTALS_LYFT.marketCap, '$6.73B'],
  [3.45e12, '$3.45T'],
] as const) {
  test(`@AC-1 a market cap of ${marketCap} fits its Fundamentals tile at 384 px`, async ({
    page,
  }) => {
    await routeJson(page, GET_FUNDAMENTALS, { fundamentals: { ...FUNDAMENTALS_LYFT, marketCap } });
    await addAuthCookie(page);
    await openSymbol(page, '/trader/positions/LYFT');

    const card = fundamentalsCard(page);
    await expect(card.getByText('Valuation', { exact: true })).toBeVisible();
    await expect(card.getByText('Quality & risk', { exact: true })).toBeVisible();
    await expect(tileValue(tileByLabel(card, 'Market cap'))).toHaveText(compact);
    await expect(tileValue(tileByLabel(card, 'P/E'))).toHaveText('41.20');
    await expect(card.getByText('as of 2026-11-13 · fmp', { exact: true })).toBeVisible();
    await expectTileFits(card, 'Market cap');

    // Each tile shows its label above its value.
    await expect(tiles(card)).toHaveCount(8);
    for (const tile of await tiles(card).all()) {
      const label = await box(tileLabel(tile));
      expect(label.y + label.height).toBeLessThanOrEqual((await box(tileValue(tile))).y);
    }
  });
}

test('@AC-8 a wide cost basis fits its position tile at 384 px', async ({ page }) => {
  await routeJson(page, GET_POSITION, POSITION_LYFT_WIDE);
  await addAuthCookie(page);
  await openSymbol(page, '/trader/positions/LYFT');

  await panelTab(page, 'Trade panels', 'Position').click();
  const trade = page.locator('#trade');
  await expect(trade.getByText('Cost basis', { exact: true })).toBeVisible();
  await expectTileFits(trade, 'Cost basis');
});

test('@AC-2 an opportunity with no strategy is named by its source, never by the ticker', async ({
  page,
}) => {
  await routeJson(page, LIST_OPPORTUNITIES, { opportunities: LYFT_SOURCE_LABEL_OPPORTUNITIES });
  await addAuthCookie(page);
  await openSymbol(page, '/trader/positions/LYFT');

  await expect(page.getByRole('tablist', { name: 'Opportunities' }).getByRole('tab')).toHaveText([
    'dip_buyer_vol_stop',
    'Fundamentals',
  ]);
});
