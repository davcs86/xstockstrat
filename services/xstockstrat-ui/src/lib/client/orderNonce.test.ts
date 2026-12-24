import { describe, expect, it } from 'vitest';
import { orderNonce } from './orderNonce';

describe('orderNonce', () => {
  it('stays the same for the same order until it is placed, then changes', () => {
    const first = orderNonce.for('AAPL buy 10');
    expect(orderNonce.for('AAPL buy 10')).toBe(first);
    orderNonce.placed(first);
    expect(orderNonce.for('AAPL buy 10')).not.toBe(first);
  });

  it('gives another order another nonce, so a refused order never blocks the next one', () => {
    const refused = orderNonce.for('AAPL buy 100');
    const corrected = orderNonce.for('AAPL buy 10');
    expect(corrected).not.toBe(refused);
    expect(orderNonce.for('AAPL buy 10')).toBe(corrected);
  });

  it('ignores a late answer to an earlier order', () => {
    const earlier = orderNonce.for('MSFT buy 1');
    const current = orderNonce.for('MSFT buy 2');
    orderNonce.placed(earlier);
    expect(orderNonce.for('MSFT buy 2')).toBe(current);
  });
});
