import { createQuery } from '@tanstack/svelte-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';

type QueryPnLPatternsResult = Awaited<ReturnType<typeof analysisClient.queryPnLPatterns>>;

/** A symbol's ranked positive and negative P&L factors, resolved on the server. */
export function usePnLPatterns(symbol: () => string, limit = 10) {
  return createQuery<QueryPnLPatternsResult, Error>(() => {
    const s = symbol();
    return {
      queryKey: ['pnl-patterns', s, limit],
      queryFn: () => analysisClient.queryPnLPatterns({ symbol: s, limit }),
      enabled: Boolean(s),
    };
  });
}
