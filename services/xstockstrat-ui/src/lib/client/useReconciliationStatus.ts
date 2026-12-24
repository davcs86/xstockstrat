import type { JsonObject } from '@bufbuild/protobuf';
import { createQuery } from '@tanstack/svelte-query';
import { ledgerClient } from '@/lib/browserClients/ledgerClient';

// `event_type` filters by exact match, so the stream is read whole and filtered here. The ledger answers
// oldest first: the most recent event is the LAST one.
export function useReconciliationStatus(accountId: () => string | null) {
  return createQuery(() => {
    const id = accountId();
    return {
      queryKey: ['reconciliation-status', id],
      enabled: !!id,
      queryFn: async () => {
        const resp = await ledgerClient.queryEvents({
          streamKey: `account:${id}`,
          page: { pageSize: 50, pageToken: '' },
        });
        const relevant = resp.events.filter(
          (e) =>
            e.eventType.startsWith('reconciliation.') || e.eventType.startsWith('order_intent.'),
        );
        const mostRecentMismatch = [...relevant]
          .reverse()
          .find((e) => e.eventType === 'reconciliation.mismatch_found');
        const lastTick = relevant[relevant.length - 1];
        return {
          lastReconciledAt: lastTick
            ? new Date(Number((lastTick.payload as JsonObject)?.tick_at ?? 0))
            : null,
          hasUnresolvedMismatch: !!mostRecentMismatch,
        };
      },
      refetchInterval: 10_000,
    };
  });
}
