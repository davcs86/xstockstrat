/**
 * Canonical Order fixtures for the mock trading backend. Centralized (feature 096) because a
 * second consumer appeared: the `listOrders` mock (Orders list / per-symbol Orders & fills) and
 * the `getOrder` mock (single-Order ticket page) now share these objects (C-13).
 *
 * Shape source: `xstockstrat.trading.v1.Order` (packages/proto/trading/v1/trading.proto).
 * Enums are numeric: side 1=BUY / 2=SELL; orderType 2=LIMIT; status 1=NEW / 3=FILLED;
 * tradingMode 1=PAPER. Note: specs that need a bespoke order set (orders.spec.ts,
 * order-parity.spec.ts) still `page.route()` their own inline literals — these fixtures back the
 * shared mock-backend handlers, not those scenario overrides.
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */
import {
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_LIVE,
  BROKER_ACCOUNT_OFFLINE,
  BROKER_ACCOUNT_OFFLINE_LIVE,
} from './accounts';

/** A fully-filled AAPL buy — terminal, so the ticket page shows no Edit/Cancel. */
export const ORDER_FILLED = {
  orderId: 'mock-order-001',
  symbol: 'AAPL',
  side: 1, // BUY
  orderType: 2, // LIMIT
  status: 3, // FILLED
  qty: 10,
  filledQty: 10,
  limitPrice: 176.0,
  stopPrice: 0,
  filledAvgPrice: 175.5,
  timeInForce: 1,
  strategyId: 'momentum-breakout-v4',
  accountId: BROKER_ACCOUNT_ALPACA.id,
  brokerOrderId: 'brk-aapl-0001',
  tradingMode: 1, // PAPER
};

/** A working TSLA sell (NEW, unfilled) — the ticket page shows Edit + Cancel. */
export const ORDER_WORKING = {
  orderId: 'mock-order-002',
  symbol: 'TSLA',
  side: 2, // SELL
  orderType: 2, // LIMIT
  status: 1, // NEW
  qty: 5,
  filledQty: 0,
  limitPrice: 250.0,
  stopPrice: 0,
  filledAvgPrice: 0,
  timeInForce: 2,
  strategyId: 'trailing-exit-atr',
  accountId: BROKER_ACCOUNT_ALPACA.id,
  brokerOrderId: '',
  tradingMode: 1, // PAPER
};

/** AC timestamps for `mock-order-002` (feature 270): the stream's PARTIALLY_FILLED, then its FILLED. */
export const ORDER_WORKING_STREAMED_AT = '2026-10-21T10:00:00Z';
export const ORDER_WORKING_FILLED_AT = '2026-10-21T10:00:05Z';

/**
 * A working order whose platform-side command outcome is unknown (feature 101,
 * intentState 4=UNKNOWN per trading.proto's IntentState enum: UNSPECIFIED=0/PENDING=1/
 * COMPLETED=2/REJECTED=3/UNKNOWN=4) — the ticket page must render `IntentStateBadge`'s
 * "Uncertain — verify with broker" text distinctly from OrderStatus.
 */
export const ORDER_UNKNOWN_INTENT = {
  orderId: 'mock-order-003',
  symbol: 'MSFT',
  side: 1, // BUY
  orderType: 1, // MARKET
  status: 1, // NEW
  qty: 3,
  filledQty: 0,
  limitPrice: 0,
  stopPrice: 0,
  filledAvgPrice: 0,
  timeInForce: 1,
  strategyId: 'momentum-breakout-v4',
  accountId: BROKER_ACCOUNT_ALPACA.id,
  brokerOrderId: 'brk-msft-0003',
  tradingMode: 1, // PAPER
  intentState: 4, // UNKNOWN
};

/**
 * Feature 390 (AC-119, AC-123 to AC-127): working orders by mode and account. `page.route` bodies only, so
 * enums are Connect-JSON names; none is in ORDERS.
 */
export const ORDER_LIVE_WORKING = {
  ...ORDER_WORKING,
  orderId: 'live-order-001',
  symbol: 'AAPL',
  side: 'ORDER_SIDE_BUY',
  qty: 10,
  limitPrice: 176.0,
  timeInForce: 'TIME_IN_FORCE_DAY',
  accountId: BROKER_ACCOUNT_LIVE.id,
  brokerType: 'BROKER_TYPE_ALPACA',
  tradingMode: 'TRADING_MODE_LIVE',
};

/** On an account the person no longer has. */
export const ORDER_LIVE_GONE_ACCOUNT = {
  ...ORDER_LIVE_WORKING,
  orderId: 'live-order-gone',
  accountId: 'acct-gone',
};

/** Records of an offline account, by hand: no broker ever sees them. */
export const ORDER_OFFLINE_LIVE = {
  ...ORDER_LIVE_WORKING,
  orderId: 'offline-live-order-001',
  accountId: BROKER_ACCOUNT_OFFLINE_LIVE.id,
  brokerType: 'BROKER_TYPE_OFFLINE',
};

export const ORDER_OFFLINE_PAPER = {
  ...ORDER_OFFLINE_LIVE,
  orderId: 'offline-paper-order-001',
  accountId: BROKER_ACCOUNT_OFFLINE.id,
  tradingMode: 'TRADING_MODE_PAPER',
};

/** States no mode, as an order stored before modes were kept: it may be live. */
export const ORDER_MODE_UNKNOWN = {
  ...ORDER_LIVE_WORKING,
  orderId: 'unknown-order-001',
  tradingMode: 'TRADING_MODE_UNSPECIFIED',
};

/** The orders the mock ListOrders returns (Orders list / per-symbol Orders & fills). */
export const ORDERS = [ORDER_FILLED, ORDER_WORKING, ORDER_UNKNOWN_INTENT];

/**
 * Feature 251 position-lineage orders (AAPL, paper Alpaca account unless noted). The mock ListOrders
 * appends them only to the lineage's page-size-51 read, so `ORDERS` consumers are unaffected.
 * `o-stale` is NEW (AC-22); `o-live` is LIVE, tradingMode 2 (AC-18).
 */
export const LINEAGE_ORDERS = [
  { ...ORDER_FILLED, orderId: 'o-buy', qty: 10, filledQty: 10, filledAvgPrice: 100 },
  { ...ORDER_FILLED, orderId: 'o-live', qty: 7, filledQty: 7, filledAvgPrice: 130, tradingMode: 2 },
  { ...ORDER_FILLED, orderId: 'o-stale', qty: 3, filledQty: 3, filledAvgPrice: 101, status: 1 },
];

/** `LINEAGE_MAX_ORDERS + 1` (src/lib/positionLineage.ts): the ListOrders page size marking a lineage read. */
export const LINEAGE_LIST_PAGE_SIZE = 51;

/** Lookup used by the mock GetOrder handler; defaults to the filled order. */
export function orderForId(orderId: string | undefined) {
  return ORDERS.find((o) => o.orderId === orderId) ?? ORDER_FILLED;
}
