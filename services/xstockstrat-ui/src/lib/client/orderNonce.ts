// PlaceOrder's idempotency nonce, kept outside the ticket: a retry after the sheet was closed and opened
// again is still the same order, and only a placed order rotates it. Read in the browser only.
let nonce: string | undefined;

export const orderNonce = {
  current: (): string => (nonce ??= crypto.randomUUID()),
  rotate: (): void => {
    nonce = undefined;
  },
};
