import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';
import { bellOf } from '../helpers/alertReadState';
import { fulfillStream, gate } from '../helpers/connectStream';
import { ORDER_WORKING, ORDER_WORKING_FILLED_AT, ORDER_WORKING_STREAMED_AT } from '../fixtures';
import { ALERT_STREAM_001, ALERT_STREAM_002 } from '../fixtures/alerts';

/**
 * Feature 270 (D-11): a dropped live stream shows that it is disconnected, reconnects with backoff and
 * recovers with no reload. Attempt 1 is a stream that fails `unavailable`; attempt 2 waits on a gate the test
 * holds. A stubbed answer cannot stay open, so the orders' attempt 2 ends cleanly and later ones go to the
 * mock, which holds the stream.
 */

const DROPPED = { code: 'unavailable', message: 'stream dropped in test' };

test('@AC-2 @AC-1 the orders stream reconnects and the newer streamed status wins without a reload', async ({
  page,
}) => {
  await addAuthCookie(page);
  await page.route('**/xstockstrat.trading.v1.TradingService/ListOrders', (route) =>
    route.fulfill({
      contentType: 'application/json',
      body: JSON.stringify({
        orders: [{ ...ORDER_WORKING, updatedAt: ORDER_WORKING_STREAMED_AT }],
        page: { totalCount: 1, nextPageToken: '' },
      }),
    }),
  );

  const reconnect = gate();
  let attempts = 0;
  await page.route('**/xstockstrat.trading.v1.TradingService/StreamOrderUpdates', async (route) => {
    attempts += 1;
    if (attempts === 1) {
      await fulfillStream(
        route,
        [
          {
            ...ORDER_WORKING,
            status: 'ORDER_STATUS_PARTIALLY_FILLED',
            updatedAt: ORDER_WORKING_STREAMED_AT,
          },
        ],
        DROPPED,
      );
      return;
    }
    if (attempts === 2) {
      await reconnect.wait;
      await fulfillStream(route, [
        { ...ORDER_WORKING, status: 'ORDER_STATUS_FILLED', updatedAt: ORDER_WORKING_FILLED_AT },
      ]);
      return;
    }
    await route.continue();
  });

  await page.goto('/trader/orders');
  const row = page.getByTestId(`order-row-${ORDER_WORKING.orderId}`);
  await expect(row).toBeVisible({ timeout: 10000 });
  await expect(page.getByTestId('order-stream-disconnected')).toBeVisible();

  reconnect.release();
  await expect(row).toContainText('FILLED');
  await expect(row).not.toContainText('PARTIALLY_FILLED');
  await expect(page.getByTestId('order-stream-disconnected')).toBeHidden({ timeout: 10000 });
  // The older polled NEW record must not hide the newer streamed FILLED one.
  await expect(row).not.toContainText('NEW');
  expect(attempts).toBeGreaterThanOrEqual(2);
});

test('@AC-9 the alert stream reconnects, clears its notice and lists a re-delivered alert once', async ({
  page,
}) => {
  await addAuthCookie(page);
  const reconnect = gate();
  let attempts = 0;
  await page.route('**/xstockstrat.notify.v1.NotifyService/StreamAlerts', async (route) => {
    attempts += 1;
    if (attempts === 1) {
      await fulfillStream(route, [ALERT_STREAM_001], DROPPED);
      return;
    }
    await reconnect.wait;
    await route.continue();
  });

  await page.goto('/trader');
  await expect(page.getByTestId('alert-stream-disconnected')).toBeAttached({ timeout: 10000 });
  await expect(bellOf(page)).toHaveAccessibleName(/disconnected/);

  reconnect.release();
  await expect(bellOf(page)).toHaveAccessibleName(/^Alerts(, \S+ unread)?$/, { timeout: 10000 });
  await expect(page.getByTestId('alert-stream-disconnected')).toHaveCount(0);

  await bellOf(page).click();
  await expect(page.getByText(ALERT_STREAM_002.title)).toBeVisible();
  await expect(page.getByText(ALERT_STREAM_001.title, { exact: true })).toHaveCount(1);
});
