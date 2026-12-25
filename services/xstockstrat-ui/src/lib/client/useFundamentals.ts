import { createQuery } from '@tanstack/svelte-query';
import { marketDataClient } from '@/lib/browserClients/marketDataClient';

/**
 * A symbol's fundamentals. A symbol with no data does not answer NotFound (the backend wraps the miss), so a
 * caller must read any error as "no data"; none of them is transient, hence no retry.
 */
export function useFundamentals(symbol: () => string) {
  return createQuery(() => {
    const s = symbol();
    return {
      queryKey: ['fundamentals', s],
      queryFn: () => marketDataClient.getFundamentals({ symbol: s }),
      enabled: Boolean(s),
      retry: false,
    };
  });
}
