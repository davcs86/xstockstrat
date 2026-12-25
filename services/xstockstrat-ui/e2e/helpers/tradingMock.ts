import type { Page, Route } from '@playwright/test';
import { TRADING_ENVIRONMENT_LIVE_OFF, TRADING_ENVIRONMENT_LIVE_ON } from '../fixtures';

/** Glob for one TradingService / PortfolioService RPC on the BFF Connect path. */
export const tradingRpc = (method: string) => `**/xstockstrat.trading.v1.TradingService/${method}`;
export const portfolioRpc = (method: string) =>
  `**/xstockstrat.portfolio.v1.PortfolioService/${method}`;

type Body = Record<string, unknown>;

function fulfillJson(route: Route, body: unknown, status = 200) {
  return route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) });
}

/** The deployment's live switch as one test sees it (feature 390): on, off, or unreadable. */
export type LiveSwitch = 'on' | 'off' | 'failing';

export async function stubLiveSwitch(page: Page, state: LiveSwitch): Promise<void> {
  await page.route(tradingRpc('GetTradingEnvironment'), (route) =>
    state === 'failing'
      ? fulfillJson(route, { code: 'unavailable', message: 'env down' }, 503)
      : fulfillJson(
          route,
          state === 'on' ? TRADING_ENVIRONMENT_LIVE_ON : TRADING_ENVIRONMENT_LIVE_OFF,
        ),
  );
}

/** Answers ListBrokerAccounts; pass a function to change the answer between polls. */
export async function stubAccounts(page: Page, accounts: unknown[] | (() => unknown[])) {
  await page.route(tradingRpc('ListBrokerAccounts'), (route) =>
    fulfillJson(route, { accounts: typeof accounts === 'function' ? accounts() : accounts }),
  );
}

type Answer = { status?: number; body: unknown };
type Responder = (request: Body, seen: number) => Answer;

/**
 * Records every request body of one RPC and answers it. A responder may depend on the request and
 * on how many came before; a `status` >= 400 answers with a Connect error.
 */
export async function captureRpc(
  page: Page,
  glob: string,
  reply: Body | Responder,
): Promise<Body[]> {
  const requests: Body[] = [];
  await page.route(glob, (route) => {
    const request = (route.request().postDataJSON() ?? {}) as Body;
    requests.push(request);
    if (typeof reply !== 'function') return fulfillJson(route, reply);
    const answer = reply(request, requests.length);
    return fulfillJson(route, answer.body, answer.status ?? 200);
  });
  return requests;
}
