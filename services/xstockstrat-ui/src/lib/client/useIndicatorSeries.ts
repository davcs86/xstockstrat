import { createQuery } from '@tanstack/svelte-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';

export type IndicatorSeriesInput = Parameters<typeof analysisClient.getIndicatorSeries>[0];

// The page sends the drawn window and its history prefix, so the server fetches no bars; the last bar's
// time keys the cache.
export function useIndicatorSeries(
  req: () => {
    strategyId: string;
    symbol: string;
    closes: number[];
    times: IndicatorSeriesInput['times'];
  },
) {
  return createQuery(() => {
    const { strategyId, symbol, closes, times } = req();
    return {
      queryKey: [
        'indicator-series',
        strategyId,
        symbol,
        closes.length,
        String(times?.at(-1)?.seconds ?? ''),
      ],
      queryFn: () => analysisClient.getIndicatorSeries({ strategyId, symbol, closes, times }),
      enabled: Boolean(strategyId) && closes.length > 0 && (times?.length ?? 0) > 0,
    };
  });
}
