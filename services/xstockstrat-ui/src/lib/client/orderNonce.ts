// PlaceOrder's idempotency nonce, kept outside the ticket so a retry after the sheet was closed and opened again
// is still the same order. The service ties a nonce to the order's content, so another order gets another nonce.
let held: { nonce: string; order: string } | undefined;

export const orderNonce = {
  /** The nonce of this order: the one already minted for the same content, else a new one. Browser only. */
  for(order: string): string {
    if (held?.order !== order) held = { nonce: crypto.randomUUID(), order };
    return held.nonce;
  },
  /** Called once an order is placed. A late answer to an earlier order leaves the current nonce alone. */
  placed(nonce: string): void {
    if (held?.nonce === nonce) held = undefined;
  },
};
