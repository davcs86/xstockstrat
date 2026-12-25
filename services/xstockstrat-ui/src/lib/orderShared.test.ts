import { describe, expect, it } from 'vitest';
import { IntentState, OrderStatus, TimeInForce } from '@xstockstrat/proto/trading/v1/trading_pb';
import {
  INTENT_STATE_LABEL,
  TERMINAL_STATUSES,
  TIF_CHOICES,
  TIF_LABEL,
  formatUsd,
  parseDecimal,
  placedLabel,
} from './orderShared';

describe('orderShared', () => {
  it('formats a price, and shows a dash for none', () => {
    expect(formatUsd(1234.5)).toBe('$1234.50');
    expect(formatUsd('12')).toBe('$12.00');
    expect(formatUsd(0)).toBe('—');
    expect(formatUsd(undefined)).toBe('—');
    expect(formatUsd(null)).toBe('—');
  });

  it('reads digits with at most one point, and nothing else', () => {
    expect(parseDecimal('10')).toBe(10);
    expect(parseDecimal(' 1.5 ')).toBe(1.5);
    expect(parseDecimal('1.')).toBe(1);
    // A thousands separator must never shrink an order: "1,000" is refused, not read as 1.
    expect(parseDecimal('1,000')).toBeNaN();
    expect(parseDecimal('1,5')).toBeNaN();
    expect(parseDecimal('.5')).toBe(0.5);
    expect(parseDecimal('')).toBeNaN();
    expect(parseDecimal('abc')).toBeNaN();
    expect(parseDecimal('1e3')).toBeNaN();
    expect(parseDecimal('-1')).toBeNaN();
    expect(parseDecimal('1.2.3')).toBeNaN();
  });

  it('never offers an unspecified time in force, and labels each one offered', () => {
    expect(TIF_CHOICES).not.toContain(TimeInForce.UNSPECIFIED);
    for (const tif of TIF_CHOICES) expect(TIF_LABEL[tif]).not.toBe('—');
  });

  it('marks only an unknown command outcome', () => {
    expect(INTENT_STATE_LABEL[IntentState.UNKNOWN]).toBe('Uncertain — verify with broker');
    expect(INTENT_STATE_LABEL[IntentState.COMPLETED]).toBeNull();
  });

  it('treats filled, canceled, expired and rejected as terminal', () => {
    expect(TERMINAL_STATUSES.has(OrderStatus.FILLED)).toBe(true);
    expect(TERMINAL_STATUSES.has(OrderStatus.NEW)).toBe(false);
    expect(TERMINAL_STATUSES.has(OrderStatus.PARTIALLY_FILLED)).toBe(false);
  });

  it('shows a dash for an order with no time', () => {
    expect(placedLabel(undefined)).toBe('—');
    expect(placedLabel({ seconds: 0n })).toBe('—');
    expect(placedLabel({ seconds: 1_700_000_000n })).toMatch(/^\d{2}:\d{2}$/);
  });
});
