// Ledger event fixtures for the /trader ledger-export e2e (feature 021).
// Shape source: xstockstrat.ledger.v1.LedgerEvent (Connect-JSON camelCase). One row per
// event_type across the five exportable classes, with distinct ascending `sequence` and the
// canonical TEST_USER_ID owner, so a spec can assert global-sequence ordering, type filtering,
// and the per-event wire shape (incl. user_id + payload). See INVENTORY.md.
import type { JsonObject } from '@bufbuild/protobuf';
import { TEST_USER_ID, TEST_USER_B_ID } from './users';
import { BROKER_ACCOUNT_ALPACA } from './accounts';

export interface LedgerExportFixtureRow {
  eventId: string;
  eventType: string;
  sourceService: string;
  correlationId: string;
  streamKey: string;
  sequence: bigint;
  userId: string;
  occurredAtIso: string;
  payload: JsonObject;
}

// Deliberately NOT in sequence order in the array, so a test proves the export sorts by `sequence`.
export const LEDGER_EXPORT_EVENTS: LedgerExportFixtureRow[] = [
  {
    eventId: 'evt-fill-1',
    eventType: 'fill',
    sourceService: 'xstockstrat-trading',
    correlationId: 'corr-1',
    streamKey: 'order:o1',
    sequence: BigInt(1),
    userId: TEST_USER_ID,
    occurredAtIso: '2026-01-01T10:00:00.000Z',
    payload: { order_id: 'o1', symbol: 'AAPL', qty: 10, fill_price: 180.5 },
  },
  {
    eventType: 'signal',
    eventId: 'evt-signal-1',
    sourceService: 'xstockstrat-analysis',
    correlationId: 'corr-2',
    streamKey: 'signal:s1',
    sequence: BigInt(2),
    userId: TEST_USER_ID,
    occurredAtIso: '2026-01-01T11:00:00.000Z',
    payload: { symbol: 'MSFT', confidence: 0.8 },
  },
  {
    eventId: 'evt-pnl-1',
    eventType: 'pnl_snapshot',
    sourceService: 'xstockstrat-portfolio',
    correlationId: 'corr-3',
    streamKey: 'account:a1',
    sequence: BigInt(3),
    userId: TEST_USER_ID,
    occurredAtIso: '2026-01-01T12:00:00.000Z',
    payload: { equity: 100000, day_pnl: 250 },
  },
  {
    eventId: 'evt-config-1',
    eventType: 'config_change',
    sourceService: 'xstockstrat-config',
    correlationId: 'corr-4',
    streamKey: 'config:trading',
    sequence: BigInt(4),
    userId: TEST_USER_ID,
    occurredAtIso: '2026-01-01T13:00:00.000Z',
    payload: { key: 'trading.risk.atr_multiplier', new_value: '1.5' },
  },
  {
    eventId: 'evt-alert-1',
    eventType: 'alert',
    sourceService: 'xstockstrat-notify',
    correlationId: 'corr-5',
    streamKey: 'alert:al1',
    sequence: BigInt(5),
    userId: TEST_USER_ID,
    occurredAtIso: '2026-01-01T14:00:00.000Z',
    payload: { severity: 'WARNING', title: 'Order requires approval' },
  },
];

// Sentinel event_type a test passes to make the mock throw FAILED_PRECONDITION, simulating
// ledger.export.enabled=false (there is no config service in the e2e mock backend).
export const EXPORT_DISABLED_SENTINEL = '__export_disabled__';

// ── Feature 031: portfolio.position.closed events for the /insights performance dashboard ──
// The dashboard derives every metric (equity curve, drawdown, rolling Sharpe, per-trade averages)
// from these realized-close events. Stored NEUTRALLY (plain dates/numbers) so both consumers can
// encode them their own way: the mock backend builds a message-init LedgerEvent (occurredAt via
// timestampFromDate), while a spec's page.route fulfills the Connect-JSON WIRE shape
// (occurredAt = RFC3339 string, payload Struct = plain object with the producer's snake_case keys)
// via `closedPositionEventWire`. The last row is a LEGACY event lacking cost_basis/opened_at
// (feature-031 additive keys) — excluded from the two per-trade averages but still counted in
// totals and the equity curve (AC-13).
export interface ClosedPositionRow {
  sequence: number;
  occurredAtIso: string;
  realizedPnl: number;
  costBasis?: number;
  openedAtIso?: string;
  /** Payload `trading_mode` (feature 390); a row without one is a paper close. */
  tradingMode?: ClosedPositionMode;
}

/** The payload's `trading_mode` values, as the portfolio service writes them (enum names). */
export const CLOSED_POSITION_MODE_PAPER = 'TRADING_MODE_PAPER';
export const CLOSED_POSITION_MODE_LIVE = 'TRADING_MODE_LIVE';
export type ClosedPositionMode =
  | typeof CLOSED_POSITION_MODE_PAPER
  | typeof CLOSED_POSITION_MODE_LIVE;

/** The producer's snake_case payload of one row; shared by the mock backend and the wire shape. */
export function closedPositionPayload(row: ClosedPositionRow): JsonObject {
  const payload: JsonObject = {
    realized_pnl: row.realizedPnl,
    trading_mode: row.tradingMode ?? CLOSED_POSITION_MODE_PAPER,
  };
  if (row.costBasis !== undefined) payload.cost_basis = row.costBasis;
  if (row.openedAtIso !== undefined) payload.opened_at = row.openedAtIso;
  return payload;
}

export const CLOSED_POSITION_ROWS: ClosedPositionRow[] = [
  {
    sequence: 1,
    occurredAtIso: '2026-01-10T15:00:00.000Z',
    realizedPnl: 100,
    costBasis: 2000,
    openedAtIso: '2026-01-05T15:00:00.000Z',
  },
  {
    sequence: 2,
    occurredAtIso: '2026-02-10T15:00:00.000Z',
    realizedPnl: 200,
    costBasis: 4000,
    openedAtIso: '2026-02-05T15:00:00.000Z',
  },
  {
    sequence: 3,
    occurredAtIso: '2026-03-10T15:00:00.000Z',
    realizedPnl: -50,
    costBasis: 1000,
    openedAtIso: '2026-03-05T15:00:00.000Z',
  },
  {
    sequence: 4,
    occurredAtIso: '2026-04-10T15:00:00.000Z',
    realizedPnl: 150,
    costBasis: 3000,
    openedAtIso: '2026-04-05T15:00:00.000Z',
  },
  {
    sequence: 5,
    occurredAtIso: '2026-05-10T15:00:00.000Z',
    realizedPnl: 80,
    costBasis: 1600,
    openedAtIso: '2026-05-05T15:00:00.000Z',
  },
  {
    sequence: 6,
    occurredAtIso: '2026-06-05T15:00:00.000Z',
    realizedPnl: -120,
    costBasis: 2400,
    openedAtIso: '2026-06-01T15:00:00.000Z',
  },
  {
    sequence: 7,
    occurredAtIso: '2026-06-15T15:00:00.000Z',
    realizedPnl: 300,
    costBasis: 6000,
    openedAtIso: '2026-06-10T15:00:00.000Z',
  },
  {
    sequence: 8,
    occurredAtIso: '2026-06-25T15:00:00.000Z',
    realizedPnl: 90,
    costBasis: 1800,
    openedAtIso: '2026-06-20T15:00:00.000Z',
  },
  {
    sequence: 9,
    occurredAtIso: '2026-07-10T15:00:00.000Z',
    realizedPnl: 60,
    costBasis: 1200,
    openedAtIso: '2026-07-05T15:00:00.000Z',
  },
  // Legacy event (pre-feature-031): no cost_basis / opened_at (AC-13).
  { sequence: 10, occurredAtIso: '2026-08-10T15:00:00.000Z', realizedPnl: 40 },
];

/** Total realized P&L across CLOSED_POSITION_ROWS — the equity curve's final value (AC-1). */
export const CLOSED_POSITION_TOTAL_PNL = CLOSED_POSITION_ROWS.reduce(
  (a, r) => a + r.realizedPnl,
  0,
);

/** One extra realized close a poll test appends to prove the 60s refetch (AC-6). */
export const CLOSED_POSITION_POLL_ROW: ClosedPositionRow = {
  sequence: 11,
  occurredAtIso: '2026-08-20T15:00:00.000Z',
  realizedPnl: 150,
  costBasis: 3000,
  openedAtIso: '2026-08-15T15:00:00.000Z',
};

/** Connect-JSON WIRE-shape LedgerEvent for a spec's page.route().fulfill (feature 031). */
export function closedPositionEventWire(row: ClosedPositionRow): JsonObject {
  return {
    eventId: `evt-closed-${row.sequence}`,
    eventType: 'portfolio.position.closed',
    sourceService: 'xstockstrat-portfolio',
    streamKey: `portfolio:${TEST_USER_ID}`,
    sequence: String(row.sequence),
    userId: TEST_USER_ID,
    occurredAt: row.occurredAtIso,
    payload: closedPositionPayload(row),
  };
}

// ── Feature 390: one mode at a time, over every ledger page (AC-96) ──
/** The one live close: realized 100.00. */
export const CLOSED_POSITION_LIVE_ROW: ClosedPositionRow = {
  sequence: 1000,
  occurredAtIso: '2026-09-01T15:00:00.000Z',
  realizedPnl: 100,
  costBasis: 2000,
  openedAtIso: '2026-08-25T15:00:00.000Z',
  tradingMode: CLOSED_POSITION_MODE_LIVE,
};

/** Rows one QueryEvents page holds in the dashboard's read. */
export const CLOSED_POSITION_PAGE_SIZE = 500;
/** 501 paper closes whose realized P&L sums to exactly 250.00 (499 × 0.50 + 2 × 0.25). */
export const CLOSED_POSITION_PAPER_MANY: ClosedPositionRow[] = Array.from(
  { length: CLOSED_POSITION_PAGE_SIZE + 1 },
  (_, i) => ({
    sequence: 2000 + i,
    occurredAtIso: new Date(Date.UTC(2026, 8, 2, 15, 0, i)).toISOString(),
    realizedPnl: i < CLOSED_POSITION_PAGE_SIZE - 1 ? 0.5 : 0.25,
    tradingMode: CLOSED_POSITION_MODE_PAPER,
  }),
);

/** Token the first page of {@link closedPositionPagesWire} hands out for its second page. */
export const CLOSED_POSITION_PAGE_2_TOKEN = 'closed-page-2';

/**
 * The live close plus the 501 paper closes as two QueryEvents answers (wire shape), keyed by the
 * request's page token: 500 events with a next token, then the last 2.
 */
export function closedPositionPagesWire(pageToken: string): JsonObject {
  const all = [CLOSED_POSITION_LIVE_ROW, ...CLOSED_POSITION_PAPER_MANY].map(
    closedPositionEventWire,
  );
  return pageToken === CLOSED_POSITION_PAGE_2_TOKEN
    ? { events: all.slice(CLOSED_POSITION_PAGE_SIZE), page: { nextPageToken: '' } }
    : {
        events: all.slice(0, CLOSED_POSITION_PAGE_SIZE),
        page: { nextPageToken: CLOSED_POSITION_PAGE_2_TOKEN },
      };
}

// ── Feature 263: owner scoping of trader QueryEvents (AC-1/2/3/7) ──
// The mock's default `order.filled` branch returns these rows — only the TEST_USER_ID row when the
// BFF sets ownerOnly (mirrors the ledger owner predicate). The foreign-user row and the NULL-owned
// legacy row (empty userId) must never reach a caller through the trader BFF.
export const OWNER_SCOPE_FOREIGN_USER_ID = TEST_USER_B_ID;
/** An `account:` id that is not in BROKER_ACCOUNTS, so the BFF ownership check refuses it (AC-1). */
export const OWNER_SCOPE_FOREIGN_ACCOUNT_ID = 'acct-b';
export const OWNER_SCOPE_OWN_SYMBOL = 'MSFT';
export const OWNER_SCOPE_LEGACY_SYMBOL = 'TSLA';

export const OWNER_SCOPE_ORDER_FILLED_EVENTS: LedgerExportFixtureRow[] = [
  {
    eventId: 'evt-owner-own-1',
    eventType: 'order.filled',
    sourceService: 'xstockstrat-trading',
    correlationId: 'corr-owner-1',
    streamKey: 'order:own-order-1',
    sequence: BigInt(1),
    userId: TEST_USER_ID,
    occurredAtIso: '2026-02-01T15:00:00.000Z',
    payload: { order_id: 'own-order-1', symbol: OWNER_SCOPE_OWN_SYMBOL, qty: 5, fill_price: 410.0 },
  },
  {
    eventId: 'evt-owner-foreign-1',
    eventType: 'order.filled',
    sourceService: 'xstockstrat-trading',
    correlationId: 'corr-owner-2',
    streamKey: 'order:foreign-order-1',
    sequence: BigInt(2),
    userId: OWNER_SCOPE_FOREIGN_USER_ID,
    occurredAtIso: '2026-02-01T15:01:00.000Z',
    payload: { order_id: 'foreign-order-1', symbol: 'AAPL', qty: 10, fill_price: 180.0 },
  },
  {
    eventId: 'evt-owner-legacy-1',
    eventType: 'order.filled',
    sourceService: 'xstockstrat-trading',
    correlationId: 'corr-owner-3',
    streamKey: 'account:acct-legacy',
    sequence: BigInt(3),
    userId: '',
    occurredAtIso: '2026-02-01T15:02:00.000Z',
    payload: {
      order_id: 'legacy-order-1',
      symbol: OWNER_SCOPE_LEGACY_SYMBOL,
      qty: 2,
      fill_price: 250.0,
    },
  },
];

/** AC-3 copilot isolation: the caller appends the own note; the mock seeds the foreign one. */
export const OWNER_SCOPE_COPILOT_NOTE_TEXT = 'Owner-scope check: own copilot note.';
export const OWNER_SCOPE_FOREIGN_COPILOT_NOTE_TEXT = 'Owner-scope check: foreign copilot note.';

// ── Feature 251: position fill lineage (AC-3/18/19/20/21/22) ──
// Bare-id streamKeys and the canonical ledger source_service; the mock's `order.filled` branch
// returns these only for a matching `streamKey`, honouring `ownerOnly` like the 263 default.
const lineageFill = (
  orderId: string,
  userId: string,
  qty: number,
  fillPrice: number,
  tradingMode: 'TRADING_MODE_PAPER' | 'TRADING_MODE_LIVE',
  sequence: number,
): LedgerExportFixtureRow => ({
  eventId: `evt-lineage-${orderId}`,
  eventType: 'order.filled',
  sourceService: 'xstockstrat-trading',
  correlationId: `corr-lineage-${orderId}`,
  streamKey: orderId,
  sequence: BigInt(sequence),
  userId,
  occurredAtIso: '2026-02-02T15:00:00.000Z',
  payload: {
    order_id: orderId,
    symbol: 'AAPL',
    qty,
    fill_price: fillPrice,
    account_id: BROKER_ACCOUNT_ALPACA.id,
    trading_mode: tradingMode,
    user_id: userId,
  },
});

export const LINEAGE_FILL_EVENTS: LedgerExportFixtureRow[] = [
  lineageFill('o-buy', TEST_USER_ID, 10, 100, 'TRADING_MODE_PAPER', 1),
  lineageFill('o-other', TEST_USER_B_ID, 5, 120, 'TRADING_MODE_PAPER', 2),
  lineageFill('o-live', TEST_USER_ID, 7, 130, 'TRADING_MODE_LIVE', 3),
  lineageFill('o-stale', TEST_USER_ID, 3, 101, 'TRADING_MODE_PAPER', 4),
];

/** AC-19: a platform-wide `order.filled` page holding only other users' fills (none is u-1's). */
export const lineageOtherUserFills = (n: number): LedgerExportFixtureRow[] =>
  Array.from({ length: n }, (_, i) =>
    lineageFill(`o-foreign-${i}`, TEST_USER_B_ID, 1, 50, 'TRADING_MODE_PAPER', 100 + i),
  );
