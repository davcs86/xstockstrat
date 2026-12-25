import { useQuery } from '@tanstack/react-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';
import { toPbTradingMode, type AccountMode } from '@/lib/tradingMode';

/**
 * P&L pattern attribution. Read-only QueryPnLPatterns query that resolves the ranked
 * positive/negative factors server-side. Scoped by symbol (and optionally limit) and one mode,
 * which the server requires: nothing is sent until a mode is selected.
 */
type QueryPnLPatternsResult = Awaited<ReturnType<typeof analysisClient.queryPnLPatterns>>;

export function usePnLPatterns(symbol: string, mode: AccountMode | null, limit = 10) {
  return useQuery<QueryPnLPatternsResult, Error>({
    queryKey: ['pnl-patterns', symbol, mode, limit],
    queryFn: () =>
      analysisClient.queryPnLPatterns({ symbol, limit, tradingMode: toPbTradingMode(mode) }),
    enabled: Boolean(symbol) && mode !== null,
  });
}
