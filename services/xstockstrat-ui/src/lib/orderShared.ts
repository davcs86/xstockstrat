// What the order tables, the order page and the ticket share: labels, tones and price formatting.
import { IntentState, OrderStatus, TimeInForce } from '@xstockstrat/proto/trading/v1/trading_pb';

/** The badge tone class of an order status, by its enum name; a status without one has no tone. */
export const STATUS_TONE: Record<string, string> = {
  NEW: 'tone-info',
  PARTIALLY_FILLED: 'tone-warning',
  FILLED: 'tone-buy',
  REJECTED: 'tone-destructive',
  PENDING_APPROVAL: 'tone-warning',
};

export const TYPE_LABEL: Record<string, string> = {
  MARKET: 'Market',
  LIMIT: 'Limit',
  STOP: 'Stop',
  STOP_LIMIT: 'Stop Limit',
  TRAILING_STOP: 'Trailing Stop',
};

// Exhaustive: a new TimeInForce without a label fails the type check (C-10).
export const TIF_LABEL: Record<TimeInForce, string> = {
  [TimeInForce.UNSPECIFIED]: '—',
  [TimeInForce.DAY]: 'Day',
  [TimeInForce.GTC]: 'GTC',
  [TimeInForce.IOC]: 'IOC',
  [TimeInForce.FOK]: 'FOK',
  [TimeInForce.OPG]: 'OPG',
  [TimeInForce.CLS]: 'CLS',
};

/** The time-in-force values a person may choose; UNSPECIFIED is never offered. */
export const TIF_CHOICES: TimeInForce[] = [
  TimeInForce.DAY,
  TimeInForce.GTC,
  TimeInForce.IOC,
  TimeInForce.FOK,
  TimeInForce.OPG,
  TimeInForce.CLS,
];

/** Terminal orders cannot be edited or canceled. */
export const TERMINAL_STATUSES: ReadonlySet<OrderStatus> = new Set([
  OrderStatus.FILLED,
  OrderStatus.CANCELED,
  OrderStatus.EXPIRED,
  OrderStatus.REJECTED,
]);

/** `$1234.56`, or `—` for empty or zero. */
export function formatUsd(v: number | string | undefined | null): string {
  if (v === undefined || v === null || Number(v) === 0) return '—';
  return `$${Number(v).toFixed(2)}`;
}

// Whether a command reached the broker is apart from the order's status (feature 101). Only UNKNOWN is
// shown; exhaustive, so a new state must decide.
export const INTENT_STATE_LABEL: Record<IntentState, string | null> = {
  [IntentState.UNSPECIFIED]: null,
  [IntentState.PENDING]: null,
  [IntentState.COMPLETED]: null,
  [IntentState.REJECTED]: null,
  [IntentState.UNKNOWN]: 'Uncertain — verify with broker',
};

/**
 * A decimal a person typed: digits and at most one point. NaN for anything else, a comma included: "1,000"
 * must never be read as 1.
 */
export function parseDecimal(text: string): number {
  const cleaned = text.trim();
  return /^(\d+\.?\d*|\.\d+)$/.test(cleaned) ? Number(cleaned) : NaN;
}

/** `HH:MM`, local, of a protobuf-es timestamp. */
export function placedLabel(createdAt: { seconds: bigint } | undefined): string {
  if (!createdAt || !createdAt.seconds) return '—';
  return new Date(Number(createdAt.seconds) * 1000).toTimeString().slice(0, 5);
}
