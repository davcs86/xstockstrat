import { expect, type Page } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { BROKER_ACCOUNT_ALPACA } from '../fixtures/accounts';
import { LINEAGE_FILL_EVENTS } from '../fixtures/ledgerEvents';
import { ORDER_FILLED } from '../fixtures/orders';

/**
 * Book → Exposure (feature 083, step 25): the positions framed as risk. Data comes from the shared mock: AAPL
 * carries factor 'Tech', stopDistancePct 0.062 and flag 3 (STOP_NEAR); MSFT carries none and shows the
 * fallbacks. A row's symbol links to its page; the button beside it opens the read-only detail sheet.
 */
const LIST_POSITIONS = '**/xstockstrat.portfolio.v1.PortfolioService/ListPositions';

const row = (page: Page, symbol: string) => page.getByRole('row', { name: new RegExp(symbol) });

test.describe('Positions — Exposure risk', () => {
  test.beforeEach(async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await addAuthCookie(page);
    await page.goto('/trader/positions');
  });

  test('shows the Factor, Stop distance and risk Flag of each position', async ({ page }) => {
    const aapl = row(page, 'AAPL');
    await expect(aapl).toContainText('Tech');
    await expect(aapl).toContainText('6.20%');
    await expect(aapl.getByText('Stop near')).toBeVisible();
    await expect(aapl).toContainText('Stop @ $178.00');
    // MSFT has no risk metadata.
    await expect(row(page, 'MSFT')).toContainText('Unclassified');
  });

  test('shows the risk-framed header, the stat row and the Open R and Risk at stop columns', async ({
    page,
  }) => {
    await expect(page.getByRole('heading', { level: 1, name: 'Exposure' })).toBeVisible();
    await expect(page.getByText('your broker has the P&L')).toBeVisible();
    await expect(page.getByText('Total risk at stops')).toBeVisible();
    await expect(page.getByText('if every stop filled')).toBeVisible();
    await expect(page.getByText('Largest factor')).toBeVisible();
    await expect(page.getByText('Unclassified 52%')).toBeVisible();
    await expect(page.getByText('Stops within 2%')).toBeVisible();

    // AAPL: riskAtStop 118; Open R = unrealizedPnl 100 / 118.
    const aapl = row(page, 'AAPL');
    await expect(aapl).toContainText('-$118.00');
    await expect(aapl).toContainText('+0.8R');
    await expect(aapl).toContainText('48.1%');
    // MSFT has no stop: no Open R, no risk at stop.
    await expect(row(page, 'MSFT').getByRole('cell', { name: '—', exact: true })).toHaveCount(5);
    // AAPL is STOP_NEAR: one exit flag, linked to the queue.
    await expect(page.getByRole('link', { name: '1 exit flag in queue →' })).toHaveAttribute(
      'href',
      '/insights/opportunities',
    );
  });

  test('a position’s symbol links to its own page (C-10(a))', async ({ page }) => {
    await expect(
      row(page, 'AAPL').getByRole('link', { name: 'AAPL', exact: true }),
    ).toHaveAttribute('href', '/trader/positions/AAPL');
  });

  test('the row’s Details button opens the risk-framed detail sheet', async ({ page }) => {
    await row(page, 'AAPL').getByRole('button', { name: 'Details for AAPL' }).click();

    const sheet = page.getByRole('dialog', { name: 'AAPL' });
    await expect(sheet).toBeVisible();
    await expect(sheet.getByText('Long · Tech')).toBeVisible();
    await expect(sheet.getByText('Stop near').first()).toBeVisible();
    await expect(sheet.getByText('Open R')).toBeVisible();
    await expect(sheet.getByText('Risk at stop')).toBeVisible();
    await expect(sheet).toContainText('-$118.00');
    await expect(sheet.getByRole('heading', { name: 'Position risk' })).toBeVisible();
    await expect(sheet).toContainText('Stop @ $178.00');
    await expect(sheet.getByRole('heading', { name: 'Reported by broker' })).toBeVisible();
    await expect(sheet).toContainText('+$100.00 (+5.60%)');
    await expect(sheet.getByRole('link', { name: 'Open full view →' })).toHaveAttribute(
      'href',
      '/trader/positions/AAPL',
    );
    // Read-only: nothing in it writes.
    await expect(sheet.locator('form, input, select, textarea')).toHaveCount(0);

    await sheet.getByRole('button', { name: 'Close' }).click();
    await expect(sheet).toBeHidden();
    await expect(row(page, 'AAPL').getByRole('button', { name: 'Details for AAPL' })).toBeFocused();
  });

  test('the detail sheet opens from the keyboard, and lists the position’s fills', async ({
    page,
  }) => {
    await row(page, 'AAPL').getByRole('button', { name: 'Details for AAPL' }).focus();
    await page.keyboard.press('Enter');

    const sheet = page.getByRole('dialog', { name: 'AAPL' });
    await expect(sheet.getByRole('heading', { name: 'Fill lineage' })).toBeVisible();
    const fills = sheet.getByRole('region', { name: 'Fill lineage' });
    await expect(fills.getByRole('columnheader')).toHaveText(['Order', 'Qty', 'Fill price']);
    await expect(fills.getByRole('row').nth(1)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(sheet).toBeHidden();
  });

  test('Enter on the symbol link or on Trade does its own thing and opens no detail sheet', async ({
    page,
  }) => {
    await row(page, 'AAPL').getByRole('link', { name: 'Trade' }).focus();
    await page.keyboard.press('Enter');
    // Trade opens the ticket, prefilled, in a sheet over the list.
    const ticket = page.getByRole('dialog', { name: 'Place order' });
    await expect(ticket.getByLabel('Symbol')).toHaveValue('AAPL');
    await expect(ticket.getByLabel('Symbol')).toBeEditable();
    await expect(page).toHaveURL('/trader/orders/new?symbol=AAPL');
    await expect(page.getByRole('dialog')).toHaveCount(1);
    await ticket.getByRole('button', { name: 'Cancel' }).click();
    await expect(page).toHaveURL('/trader/positions');
  });

  test('the symbol and side filters are sent to the service; winners and losers filter the page', async ({
    page,
  }) => {
    const seen: Record<string, unknown>[] = [];
    page.on('request', (request) => {
      if (request.url().endsWith('/ListPositions')) seen.push(request.postDataJSON());
    });
    await expect(row(page, 'AAPL')).toBeVisible();
    await page.getByLabel('Symbol').fill('aapl');
    await expect.poll(() => seen.some((body) => body.symbol === 'AAPL')).toBe(true);
    await page.getByLabel('Side').selectOption({ label: 'Short' });
    await expect.poll(() => seen.some((body) => body.side === 'POSITION_SIDE_SHORT')).toBe(true);

    // Both fixture positions are winners.
    await page.getByLabel('P&L').selectOption({ label: 'Losers' });
    await expect(page.getByText('No open paper positions')).toBeVisible();
    await expect(
      page.getByText('Positions you hold in this account will show here.'),
    ).toBeVisible();
    await page.getByLabel('P&L').selectOption({ label: 'Winners' });
    await expect(row(page, 'MSFT')).toBeVisible();
  });

  test('Next and Previous page through the service’s tokens', async ({ page }) => {
    const tokens: string[] = [];
    await page.route(LIST_POSITIONS, async (route) => {
      const token = route.request().postDataJSON().page?.pageToken ?? '';
      tokens.push(token);
      const response = await route.fetch();
      const body = await response.json();
      await route.fulfill({
        response,
        body: JSON.stringify({ ...body, page: { nextPageToken: token ? '' : 'page-2' } }),
      });
    });
    await page.goto('/trader/positions');
    await expect(row(page, 'AAPL')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Previous' })).toBeDisabled();
    await page.getByRole('button', { name: 'Next' }).click();
    await expect.poll(() => tokens).toContain('page-2');
    await expect(page.getByRole('button', { name: 'Next' })).toBeDisabled();
    await page.getByRole('button', { name: 'Previous' }).click();
    await expect(page.getByRole('button', { name: 'Previous' })).toBeDisabled();
    await expect(page.getByRole('button', { name: 'Next' })).toBeEnabled();
  });

  test('a failed read says so; with no account selected the page asks for one', async ({
    page,
  }) => {
    await page.route(LIST_POSITIONS, (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/json',
        body: JSON.stringify({ code: 'unavailable', message: 'down' }),
      }),
    );
    await page.goto('/trader/positions');
    await expect(
      page.getByRole('alert').filter({ hasText: 'Failed to load positions' }),
    ).toBeVisible({ timeout: 15000 });

    await page.unroute(LIST_POSITIONS);
    await page.route(LIST_POSITIONS, (route) =>
      route.fulfill({ contentType: 'application/json', body: '{"positions":[]}' }),
    );
    await page.route('**/xstockstrat.trading.v1.TradingService/ListBrokerAccounts', (route) =>
      route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ accounts: [{ ...BROKER_ACCOUNT_ALPACA, isActive: false }] }),
      }),
    );
    await page.goto('/trader/positions');
    await expect(
      page.getByText('Select an account in the header to load positions.'),
    ).toBeVisible();
    await expect(page.getByText('No account selected')).toBeVisible();
  });
});

// The fill-lineage table stands in the detail sheet: a long order id must not make anything scroll sideways.
test.describe('Positions — fill-lineage table at 390 px (FR-4c)', () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test('the fill-lineage table does not overflow the sheet, even with a long order id', async ({
    page,
  }) => {
    const longId = 'mock-order-with-a-very-long-broker-generated-identifier-0000001';
    // Only the order.filled lineage read is stubbed; the reconciliation read goes to the mock.
    await page.route('**/xstockstrat.ledger.v1.LedgerService/QueryEvents', async (route) => {
      const body = route.request().postDataJSON() as { streamKey?: string; eventType?: string };
      if (body.eventType !== 'order.filled') {
        await route.continue();
        return;
      }
      const base = LINEAGE_FILL_EVENTS[0];
      // One fill only, on the first order's stream, so the long id shows exactly once.
      const events =
        body.streamKey && body.streamKey !== ORDER_FILLED.orderId
          ? []
          : [
              {
                eventId: 'evt-lineage-long-001',
                eventType: base.eventType,
                streamKey: longId,
                sourceService: base.sourceService,
                payload: { ...base.payload, order_id: longId, qty: 10, fill_price: 180.0 },
                sequence: '1',
              },
            ];
      await route.fulfill({
        contentType: 'application/json',
        body: JSON.stringify({ events, page: { nextPageToken: '' } }),
      });
    });

    await addAuthCookie(page);
    await page.goto('/trader/positions');
    await row(page, 'AAPL').getByRole('button', { name: 'Details for AAPL' }).click();

    const sheet = page.getByRole('dialog', { name: 'AAPL' });
    await expect(sheet.getByRole('heading', { name: 'Fill lineage' })).toBeVisible();
    await expect(sheet.getByText(longId)).toBeVisible();
    await expect(
      sheet.getByRole('region', { name: 'Fill lineage' }).getByRole('cell', { name: '$180.00' }),
    ).toBeVisible();

    const overflow = await page.evaluate(() => {
      const panel = document.querySelector('[data-slot="sheet-content"]')!;
      return {
        page: document.documentElement.scrollWidth - document.documentElement.clientWidth,
        sheet: panel.scrollWidth - panel.clientWidth,
      };
    });
    expect(overflow).toEqual({ page: 0, sheet: 0 });
  });
});
