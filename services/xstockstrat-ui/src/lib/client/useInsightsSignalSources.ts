import { createQuery } from '@tanstack/svelte-query';
import { insightsIngestClient } from '@/lib/browserClients/insightsIngestClient';

/** The active signal sources, for the strategy wizard's signal step. */
export function useInsightsSignalSources() {
  const query = createQuery(() => ({
    queryKey: ['insights-signal-sources'],
    queryFn: () => insightsIngestClient.listSignalSources({ includeInactive: false }),
  }));
  return {
    query,
    get sources() {
      return query.data?.sources ?? [];
    },
  };
}
