import { createQuery } from '@tanstack/svelte-query';
import { insightsIngestClient } from '@/lib/browserClients/insightsIngestClient';

/** Owner id of platform-held sources — read-only to every user. */
export const SYSTEM_SOURCE_OWNER = 'system';

/** The caller's own sources and the system's, inactive ones included, through the insights BFF. */
export function useOwnSignalSources() {
  const query = createQuery(() => ({
    queryKey: ['signal-sources', 'own'],
    queryFn: () => insightsIngestClient.listSignalSources({ includeInactive: true }),
  }));
  return {
    query,
    get sources() {
      return query.data?.sources ?? [];
    },
  };
}
