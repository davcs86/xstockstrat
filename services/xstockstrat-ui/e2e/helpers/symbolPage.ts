import { expect, type Locator, type Page } from '@playwright/test';

/** Answers ListWatchlists with one list that holds `symbol`, bound to `strategyId` ('' = unbound). */
export async function watchlist(
  page: Page,
  symbol: string,
  strategyId = 'strat-live-001',
): Promise<void> {
  await page.route('**/xstockstrat.portfolio.v1.PortfolioService/ListWatchlists', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        watchlists: [
          {
            watchlistId: 'wl-1',
            name: 'My list',
            symbols: [symbol],
            bindings: [{ symbol, strategyId }],
          },
        ],
      }),
    }),
  );
}

/**
 * Opens a symbol page and waits until it is live: the server sends its loading state, and a control tapped
 * before the page's scripts run does nothing.
 */
export async function openSymbol(page: Page, address: string): Promise<void> {
  await page.goto(address);
  await expect(page.getByTestId('position-loading')).toHaveCount(0, { timeout: 15_000 });
}

/** The symbol page's plot, once the kit's Chart has drawn it. */
export async function chartReady(page: Page): Promise<Locator> {
  const plot = page.locator('[data-slot="chart-plot"]');
  await expect(plot).toHaveAttribute('data-state', 'ready', { timeout: 30_000 });
  return plot;
}

/** A tab of one of the symbol page's panel groups ("Trade panels", "Opportunities", "Analysis panels"). */
export function panelTab(page: Page, group: string, name: string): Locator {
  return page.getByRole('tablist', { name: group }).getByRole('tab', { name, exact: true });
}

/** The symbol page's ticket: the "Place order" of the title line opens it in a sheet. */
export async function openTicket(page: Page): Promise<Locator> {
  await page.getByRole('link', { name: 'Place order' }).first().click();
  const sheet = page.getByRole('dialog', { name: 'Place order' });
  await expect(sheet).toBeVisible();
  return sheet;
}

/**
 * How many pixels of the plot's canvases have exactly each token's colour, as the canvas reads it.
 * Runs in the page; a line or a candle drawn in a token leaves pixels of it.
 */
export function inkOf(tokens: string[]): number[] {
  const plot = document.querySelector('[data-slot="chart-plot"]')!;
  const probe = Object.assign(document.createElement('canvas'), { width: 1, height: 1 }).getContext(
    '2d',
    { willReadFrequently: true },
  )!;
  const wanted = tokens.map((token) => {
    probe.clearRect(0, 0, 1, 1);
    probe.fillStyle = getComputedStyle(plot).getPropertyValue(token).trim();
    probe.fillRect(0, 0, 1, 1);
    const [r, g, b] = probe.getImageData(0, 0, 1, 1).data;
    return (r << 16) | (g << 8) | b;
  });
  const counts = tokens.map(() => 0);
  for (const canvas of plot.querySelectorAll('canvas')) {
    if (canvas.width === 0 || canvas.height === 0) continue;
    const { data } = canvas.getContext('2d')!.getImageData(0, 0, canvas.width, canvas.height);
    for (let i = 0; i < data.length; i += 4) {
      if (data[i + 3] !== 255) continue;
      const at = wanted.indexOf((data[i] << 16) | (data[i + 1] << 8) | data[i + 2]);
      if (at >= 0) counts[at]++;
    }
  }
  return counts;
}
