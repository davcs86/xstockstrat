import { createQuery } from '@tanstack/svelte-query';
import { ingestClient } from '@/lib/browserClients/ingestClient';

/**
 * An admin's read-only view of one owner's sources. The backend honours `ownerUserId` only for an admin and
 * audits every foreign read, so nothing is fetched until an owner is chosen.
 */
export function useSignalSources(ownerUserId: () => string) {
  const query = createQuery(() => {
    const owner = ownerUserId();
    return {
      queryKey: ['signal-sources', 'admin', owner],
      enabled: owner !== '',
      queryFn: () => ingestClient.listSignalSources({ includeInactive: true, ownerUserId: owner }),
    };
  });
  return {
    query,
    get sources() {
      return query.data?.sources ?? [];
    },
  };
}
