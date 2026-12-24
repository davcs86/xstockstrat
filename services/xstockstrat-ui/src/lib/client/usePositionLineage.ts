import { createQuery } from '@tanstack/svelte-query';
import { ledgerClient } from '@/lib/browserClients/ledgerClient';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import { fetchPositionLineage } from '@/lib/positionLineage';
import type { EnvironmentMode } from '@/lib/tradingMode';

// Lineage is read per order from the caller's own ListOrders set; never a platform-wide ledger page.
export function usePositionLineage(
  args: () => { symbol: string | null; accountId: string | null; mode: EnvironmentMode | null },
) {
  return createQuery(() => {
    const { symbol, accountId, mode } = args();
    return {
      queryKey: ['position-lineage', symbol, accountId, mode],
      enabled: !!symbol,
      staleTime: 60_000,
      queryFn: () =>
        fetchPositionLineage(
          {
            listOrders: tradingClient.listOrders.bind(tradingClient),
            queryEvents: ledgerClient.queryEvents.bind(ledgerClient),
          },
          { symbol: symbol as string, accountId, mode },
        ),
    };
  });
}
