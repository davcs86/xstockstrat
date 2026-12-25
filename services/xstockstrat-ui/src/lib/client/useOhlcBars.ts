import { createQuery } from '@tanstack/svelte-query';
import { Timeframe } from '@xstockstrat/proto/common/v1/common_pb';
import { insightsMarketDataClient } from '@/lib/browserClients/insightsMarketDataClient';
import { selectOhlcBar, type OhlcData } from '@/lib/protoTime';
export type { OhlcData } from '@/lib/protoTime';

// A 14-day window always holds the previous session's bar across long weekends and holidays.
const OHLC_WINDOW_MS = 14 * 24 * 60 * 60 * 1000;
const OHLC_MAX_BARS = 20;
// Matches the server's live_enrich_ttl_seconds.
const OHLC_STALE_MS = 120_000;

const EMPTY: Map<string, OhlcData | undefined> = new Map();

/**
 * The previous trading day's bar of every symbol, in ONE `batchGetBars` call. It must never fan out per
 * symbol: a page of `getBars` queues on marketdata's 2-connection pool and starves the symbol page's chart.
 */
export function useOhlcBars(symbols: () => string[]) {
  const query = createQuery(() => {
    const sorted = [...new Set(symbols())].sort();
    return {
      queryKey: ['ohlcBars', sorted],
      enabled: sorted.length > 0,
      queryFn: async (): Promise<Map<string, OhlcData | undefined>> => {
        const end = new Date();
        const res = await insightsMarketDataClient.batchGetBars({
          symbols: sorted,
          timeframe: '1d',
          timeframeEnum: Timeframe.TIMEFRAME_1DAY,
          start: { seconds: BigInt(Math.floor((end.getTime() - OHLC_WINDOW_MS) / 1000)), nanos: 0 },
          end: { seconds: BigInt(Math.floor(end.getTime() / 1000)), nanos: 0 },
          maxBarsPerSymbol: OHLC_MAX_BARS,
          allowPartial: true,
        });
        const map = new Map<string, OhlcData | undefined>();
        for (const r of res.results) map.set(r.symbol, selectOhlcBar(r.bars));
        return map;
      },
      staleTime: OHLC_STALE_MS,
      // One batch covers every row, so one transient failure would blank them all.
      retry: 1,
      retryDelay: 1_000,
      refetchOnWindowFocus: false,
    };
  });
  return {
    query,
    get bars() {
      return query.data ?? EMPTY;
    },
  };
}
