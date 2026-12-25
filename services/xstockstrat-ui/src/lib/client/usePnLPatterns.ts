import { createQuery } from '@tanstack/svelte-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';
import { toPbTradingMode, type AccountMode } from '@/lib/tradingMode';

type QueryPnLPatternsResult = Awaited<ReturnType<typeof analysisClient.queryPnLPatterns>>;

/** A symbol's ranked positive and negative P&L factors in one mode, resolved on the server. */
export function usePnLPatterns(symbol: () => string, mode: () => AccountMode | null, limit = 10) {
  return createQuery<QueryPnLPatternsResult, Error>(() => {
    const s = symbol();
    const m = mode();
    return {
      queryKey: ['pnl-patterns', s, m, limit],
      queryFn: () =>
        analysisClient.queryPnLPatterns({ symbol: s, limit, tradingMode: toPbTradingMode(m) }),
      enabled: Boolean(s) && m !== null,
    };
  });
}
