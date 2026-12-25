import { expect, type Page, type Request } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { mockWatchlists } from '../helpers/watchlistMock';
import { TEST_USER_ID, membershipQueueRows } from '../fixtures';

/**
 * Feature 325 @AC-2 — the watchlist "in queue" badge reflects the whole default queue, not only the
 * first opportunity page. A per-test ListOpportunities route pages like the server (integer-offset
 * `page.pageToken`, `page.pageSize` default 50); the shared mock-backend handler stays single-page.
 */
const LIST_OPPORTUNITIES = '**/xstockstrat.analysis.v1.AnalysisService/ListOpportunities';
const MEMBERSHIP_PAGE_SIZE = 1000;

type ListBody = { page?: { pageSize?: number; pageToken?: string } };
type QueueRoute = { requests: ListBody[]; computing: boolean };

async function routeQueue(page: Page, rows: ReturnType<typeof membershipQueueRows>) {
  const ctl: QueueRoute = { requests: [], computing: false };
  await page.route(LIST_OPPORTUNITIES, (route) => {
    const req: ListBody = route.request().postDataJSON() ?? {};
    ctl.requests.push(req);
    if (ctl.computing) {
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ opportunities: [], computing: true }),
      });
    }
    const size = Number(req.page?.pageSize || 50);
    const offset = Number(req.page?.pageToken || 0);
    const next = offset + size;
    return route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        opportunities: rows.slice(offset, next),
        page: { nextPageToken: next < rows.length ? String(next) : '' },
      }),
    });
  });
  return ctl;
}

const membershipRequests = (ctl: QueueRoute) =>
  ctl.requests.filter((r) => r.page?.pageSize === MEMBERSHIP_PAGE_SIZE);

const isMembershipRequest = (r: Request) =>
  r.url().includes('/ListOpportunities') &&
  (r.postDataJSON() as ListBody | null)?.page?.pageSize === MEMBERSHIP_PAGE_SIZE;

async function openWatchlist(page: Page, symbols: string[]) {
  await addAuthCookie(page);
  await mockWatchlists(page, [
    {
      watchlistId: 'wl-queue',
      userId: TEST_USER_ID,
      name: 'Queue Membership',
      description: '',
      symbols,
      bindings: symbols.map((symbol) => ({ symbol, strategyId: 'strat-live-001' })),
    },
  ]);
  await page.goto('/insights/watchlists');
  await expect(page.getByTestId('watchlist-readiness')).toBeVisible({ timeout: 8000 });
}

const badgeOf = (page: Page, symbol: string) =>
  page.getByTestId(`readiness-row-${symbol}`).getByTestId('in-queue');

test.describe('Watchlist queue membership (feature 325)', () => {
  test('@AC-2 a watchlisted symbol ranked below the first opportunity page shows as in queue', async ({
    page,
  }) => {
    await page.clock.install();
    const ctl = await routeQueue(page, membershipQueueRows(70, { 60: 'RANKX' }));
    await openWatchlist(page, ['RANKX']);

    await expect(badgeOf(page, 'RANKX')).toBeVisible();
    await expect(badgeOf(page, 'RANKX')).toContainText('in queue');
    expect(membershipRequests(ctl)).toHaveLength(1);

    await page.clock.fastForward(15_000);
    await expect.poll(() => membershipRequests(ctl).length).toBe(2);
  });

  test('the drain follows the page token and stops at the page cap', async ({ page }) => {
    const ctl = await routeQueue(page, membershipQueueRows(3500, { 2400: 'TAILA', 3200: 'TAILB' }));
    await openWatchlist(page, ['TAILA', 'TAILB']);

    await expect(badgeOf(page, 'TAILA')).toBeVisible();
    await expect(page.getByTestId('readiness-row-TAILB')).toBeVisible();
    await expect(badgeOf(page, 'TAILB')).toHaveCount(0);
    const drained = membershipRequests(ctl);
    expect(drained).toHaveLength(3);
    expect(drained.map((r) => r.page?.pageToken ?? '')).toEqual(['', '1000', '2000']);
  });

  test('a computing queue keeps the previous membership', async ({ page }) => {
    await page.clock.install();
    const ctl = await routeQueue(page, membershipQueueRows(70, { 60: 'RANKX' }));
    await openWatchlist(page, ['RANKX']);
    await expect(badgeOf(page, 'RANKX')).toBeVisible();

    ctl.computing = true;
    const refetch = page.waitForResponse((res) => isMembershipRequest(res.request()));
    await page.clock.fastForward(15_000);
    await refetch;
    await page.waitForTimeout(300); // let the failed refetch settle before asserting

    await expect(page.getByTestId('readiness-row-RANKX')).toBeVisible();
    await expect(badgeOf(page, 'RANKX')).toBeVisible();
  });
});
