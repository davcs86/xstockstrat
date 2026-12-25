import { createQuery } from '@tanstack/svelte-query';
import { ReadinessState } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { analysisClient } from '@/lib/browserClients/analysisClient';

type GetWatchlistReadinessResult = Awaited<ReturnType<typeof analysisClient.getWatchlistReadiness>>;
export type WatchlistReadinessRow = GetWatchlistReadinessResult['rows'][number];

// The readiness staleness window.
export const WATCHLIST_READINESS_POLL_MS = 30_000;
// Mirrors the backend's GetWatchlistReadiness default; a constant, not a config key.
export const WATCHLIST_READINESS_PAGE_SIZE = 25;

/**
 * The readiness of one page of a watchlist's bound (symbol, strategy) pairs. `pagePairs` are the rows the
 * page draws: the poll lives while any of them is missing, PENDING or UNKNOWN; `morePages` only enables paging.
 */
export function useWatchlistReadiness(
  args: () => {
    watchlistId: string;
    pageToken: string;
    pagePairs: { symbol: string; strategyId: string }[];
    morePages?: boolean;
  },
) {
  return createQuery<GetWatchlistReadinessResult, Error>(() => {
    const { watchlistId, pageToken, pagePairs, morePages = false } = args();
    // In the key, so binding another strategy (which changes `['watchlists']`, not the token) fetches at once.
    const pairSig = pagePairs.map((p) => readinessRowKey(p.symbol, p.strategyId)).join(',');
    return {
      // Disjoint from `['watchlists']`: that cache is patched row by row and must not be disturbed.
      queryKey: ['watchlistReadiness', watchlistId, pageToken, pairSig],
      queryFn: () =>
        analysisClient.getWatchlistReadiness({
          watchlistId,
          page: { pageSize: WATCHLIST_READINESS_PAGE_SIZE, pageToken },
        }),
      enabled: Boolean(watchlistId) && (pagePairs.length > 0 || morePages),
      staleTime: WATCHLIST_READINESS_POLL_MS,
      refetchInterval: (query) => {
        const map = readinessRowMap(query.state.data?.rows);
        const pending = pagePairs.some((p) => {
          const rr = map.get(readinessRowKey(p.symbol, p.strategyId));
          return !rr || rr.state === ReadinessState.PENDING || rr.state === ReadinessState.UNKNOWN;
        });
        return pending ? WATCHLIST_READINESS_POLL_MS : false;
      },
    };
  });
}

/** `${SYMBOL}|${strategyId}`: the key that joins a readiness row to a binding row. */
export function readinessRowKey(symbol: string, strategyId: string): string {
  return `${symbol.toUpperCase()}|${strategyId}`;
}

/**
 * The server's page token (urlsafe base64 of `symbol\x00strategy_id`) as `[symbol, strategyId]`, so the page
 * slices its own bindings where the server did. Empty or garbage is null (the first page); it never throws.
 */
export function decodePairToken(token: string): [string, string] | null {
  if (!token) return null;
  try {
    const raw = atob(token.replace(/-/g, '+').replace(/_/g, '/'));
    const i = raw.indexOf('\x00');
    return i < 0 ? [raw, ''] : [raw.slice(0, i), raw.slice(i + 1)];
  } catch {
    return null;
  }
}

export function readinessRowMap(
  rows: WatchlistReadinessRow[] | undefined,
): Map<string, WatchlistReadinessRow> {
  const m = new Map<string, WatchlistReadinessRow>();
  for (const r of rows ?? []) m.set(readinessRowKey(r.symbol, r.strategyId), r);
  return m;
}
