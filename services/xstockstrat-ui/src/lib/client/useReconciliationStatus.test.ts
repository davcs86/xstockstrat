import { describe, expect, it, vi } from 'vitest';

type Status = { lastReconciledAt: Date | null; hasUnresolvedMismatch: boolean };
const h = vi.hoisted(() => ({
  queryEvents: vi.fn(),
  options: undefined as (() => unknown) | undefined,
}));

vi.mock('@/lib/browserClients/ledgerClient', () => ({
  ledgerClient: { queryEvents: h.queryEvents },
}));
vi.mock('@tanstack/svelte-query', () => ({
  createQuery: (options: () => unknown) => {
    h.options = options;
    return {};
  },
}));

import { useReconciliationStatus } from './useReconciliationStatus';

async function statusOf(events: { eventType: string; payload?: unknown }[]): Promise<Status> {
  h.queryEvents.mockResolvedValue({ events });
  useReconciliationStatus(() => 'acct-1');
  return (h.options!() as { queryFn: () => Promise<Status> }).queryFn();
}

describe('useReconciliationStatus', () => {
  it('reads the account stream and takes the LAST relevant event as the most recent', async () => {
    const status = await statusOf([
      { eventType: 'reconciliation.tick', payload: { tick_at: 1000 } },
      { eventType: 'order.filled', payload: { tick_at: 9000 } },
      { eventType: 'order_intent.created', payload: { tick_at: 2000 } },
    ]);
    expect(h.queryEvents).toHaveBeenCalledWith(
      expect.objectContaining({ streamKey: 'account:acct-1' }),
    );
    expect(status).toEqual({ lastReconciledAt: new Date(2000), hasUnresolvedMismatch: false });
  });

  it('reports a mismatch found anywhere in the page', async () => {
    const status = await statusOf([
      { eventType: 'reconciliation.mismatch_found', payload: { tick_at: 1000 } },
      { eventType: 'reconciliation.tick', payload: { tick_at: 2000 } },
    ]);
    expect(status.hasUnresolvedMismatch).toBe(true);
  });

  it('has no time when nothing relevant was recorded, and reads nothing without an account', async () => {
    expect((await statusOf([{ eventType: 'order.filled' }])).lastReconciledAt).toBeNull();
    useReconciliationStatus(() => null);
    expect((h.options!() as { enabled: boolean }).enabled).toBe(false);
  });
});
