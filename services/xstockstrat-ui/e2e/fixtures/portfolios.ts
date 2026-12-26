/**
 * Canonical Portfolio fixtures, keyed to the broker-account fixtures.
 *
 * Shape source: `xstockstrat.portfolio.v1.Portfolio`
 * (packages/proto/portfolio/v1/portfolio.proto). Money fields are proto
 * `double`, so the canonical JSON form is a number (not a string) — use these
 * objects verbatim in page.route() bodies and mock-backend handler returns.
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_IBKR,
  BROKER_ACCOUNT_LIVE,
  BROKER_ACCOUNT_OFFLINE,
  BROKER_ACCOUNT_OFFLINE_LIVE,
} from './accounts';

export const PORTFOLIO_ALPACA = {
  portfolioId: 'port-001',
  accountId: BROKER_ACCOUNT_ALPACA.id,
  tradingMode: 1, // PAPER
  equity: 50000.0,
  cash: 20000.0,
  buyingPower: 40000.0,
  dayPnl: 150.0,
  dayPnlPct: 0.003,
  totalPnl: 1500.0,
  positions: [{ symbol: 'AAPL', unrealizedPnl: 100.0 }],
};

export const PORTFOLIO_IBKR = {
  portfolioId: 'port-002',
  accountId: BROKER_ACCOUNT_IBKR.id,
  tradingMode: 1, // PAPER
  equity: 30000.0,
  cash: 10000.0,
  dayPnl: -50.0,
  dayPnlPct: -0.0017,
  totalPnl: 800.0,
  positions: [],
};

/**
 * Offline account portfolio (feature 157): equity derived from positions (no broker balance),
 * with account-grain realized P&L. `realizedPnl` is the proto3 `optional double` — present here
 * (offline), absent on broker portfolios, so the card's Realized P&L Stat renders only for offline.
 */
export const PORTFOLIO_OFFLINE = {
  portfolioId: 'port-offline-001',
  accountId: BROKER_ACCOUNT_OFFLINE.id,
  tradingMode: 1, // PAPER
  equity: 0.0,
  cash: 0.0,
  dayPnl: 0.0,
  dayPnlPct: 0.0,
  totalPnl: 0.0,
  realizedPnl: 97.5,
  positions: [],
};

/**
 * Offline account with the full feature-240 P&L (AC-14/AC-20/AC-30): Day / Total P&L with return %,
 * since-snapshot and lifetime realized (gross; net = gross − fees) and both fee scopes. The
 * realized/fee fields are proto3 `optional double` — set on offline portfolios only. Not in
 * PORTFOLIOS (shared defaults stay unchanged); specs inject it via page.route().
 */
export const PORTFOLIO_OFFLINE_FULL_PNL = {
  portfolioId: 'port-offline-002',
  accountId: BROKER_ACCOUNT_OFFLINE.id,
  tradingMode: 1, // PAPER
  equity: 16300.0,
  cash: 0.0,
  dayPnl: 300.0,
  dayPnlPct: 0.0188,
  totalPnl: 1300.0,
  totalPnlPct: 0.1238,
  realizedPnl: 600.0,
  feesSinceSnapshot: 3.0,
  realizedPnlLifetime: 900.0,
  feesLifetime: 4.5,
  positions: [{ symbol: 'AAPL', unrealizedPnl: 1300.0 }],
};

/**
 * Feature 256 AC-3: the offline book's state was unreadable, so the backend sets the marker, zeroes
 * Day/Total and omits realized/fees/totalPnlPct; equity and positions stay. Specs inject it via page.route().
 */
export const PORTFOLIO_OFFLINE_DEGRADED = {
  portfolioId: PORTFOLIO_OFFLINE_FULL_PNL.portfolioId,
  accountId: PORTFOLIO_OFFLINE_FULL_PNL.accountId,
  tradingMode: PORTFOLIO_OFFLINE_FULL_PNL.tradingMode,
  equity: PORTFOLIO_OFFLINE_FULL_PNL.equity,
  cash: 0.0,
  dayPnl: 0.0,
  dayPnlPct: 0.0,
  totalPnl: 0.0,
  offlineStateUnavailable: true,
  positions: PORTFOLIO_OFFLINE_FULL_PNL.positions,
};

/** Broker leg of the AC-30 combined view: Day P&L 120, Total P&L 500, no realized/fee fields. */
export const PORTFOLIO_ALPACA_AC30 = {
  ...PORTFOLIO_ALPACA,
  dayPnl: 120.0,
  totalPnl: 500.0,
};

/**
 * Feature 390 (AC-22, AC-35, AC-111): one portfolio per mode, with figures no sum of two could show.
 * `page.route` bodies only, so enums are Connect-JSON names; none is in PORTFOLIOS.
 */
export const PORTFOLIO_LIVE = {
  portfolioId: 'port-live-001',
  accountId: BROKER_ACCOUNT_LIVE.id,
  tradingMode: 'TRADING_MODE_LIVE',
  equity: 1000.0,
  cash: 400.0,
  dayPnl: 10.0,
  totalPnl: 50.0,
  positions: [],
};

export const PORTFOLIO_PAPER_LARGE = {
  ...PORTFOLIO_LIVE,
  portfolioId: 'port-paper-large',
  accountId: BROKER_ACCOUNT_ALPACA.id,
  tradingMode: 'TRADING_MODE_PAPER',
  equity: 100000.0,
  cash: 60000.0,
  dayPnl: 300.0,
  totalPnl: 2500.0,
};

/** States no mode, as an answer of an older service would. */
export const PORTFOLIO_MODE_UNKNOWN = {
  portfolioId: 'port-unknown',
  accountId: 'acct-unknown',
  equity: 7.0,
  cash: 0.0,
  dayPnl: 0.0,
  totalPnl: 0.0,
  positions: [],
};

export const PORTFOLIO_OFFLINE_LIVE = {
  ...PORTFOLIO_OFFLINE,
  portfolioId: 'port-offline-live',
  accountId: BROKER_ACCOUNT_OFFLINE_LIVE.id,
  tradingMode: 'TRADING_MODE_LIVE',
  realizedPnl: 100.0,
};

/** One portfolio per broker account in BROKER_ACCOUNTS. */
export const PORTFOLIOS = [PORTFOLIO_ALPACA, PORTFOLIO_IBKR];
