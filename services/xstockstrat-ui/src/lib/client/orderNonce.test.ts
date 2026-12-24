import { describe, expect, it } from 'vitest';
import { orderNonce } from './orderNonce';

describe('orderNonce', () => {
  it('stays the same until an order is placed, then changes', () => {
    const first = orderNonce.current();
    expect(orderNonce.current()).toBe(first);
    orderNonce.rotate();
    expect(orderNonce.current()).not.toBe(first);
  });
});
