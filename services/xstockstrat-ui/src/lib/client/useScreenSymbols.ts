import { createMutation, createQuery } from '@tanstack/svelte-query';
import { ScreenResultStatus } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { analysisClient } from '@/lib/browserClients/analysisClient';

export type ScreenSymbolsInput = Parameters<typeof analysisClient.screenSymbols>[0];
export type ScreenSymbolsResult = Awaited<ReturnType<typeof analysisClient.screenSymbols>>;

/** A scan on demand: a mutation, not a polled query. */
export function useScreenSymbols() {
  return createMutation<ScreenSymbolsResult, Error, ScreenSymbolsInput>(() => ({
    mutationFn: (req) => analysisClient.screenSymbols(req),
    meta: { errorHandled: true },
  }));
}

function hasPendingRows(results: ScreenSymbolsResult['results'] | undefined): boolean {
  return (results ?? []).some((r) => r.status === ScreenResultStatus.INSUFFICIENT_DATA);
}

// Plain constants, deliberately not config keys: this cadence protects nothing shared.
export const POLL_INTERVAL_MS = 60_000;
export const MAX_POLL_ATTEMPTS = 5;

/**
 * Asks the same scan again while any row is INSUFFICIENT_DATA, up to the attempt cap. `generation` must
 * grow with every new scan, so a superseded poll in flight lands in its own cache entry.
 */
export function useScreenSymbolsPoll(
  args: () => { req: ScreenSymbolsInput | null; generation: number; enabled: boolean },
) {
  return createQuery<ScreenSymbolsResult, Error>(() => {
    const { req, generation, enabled } = args();
    return {
      queryKey: ['screen-symbols-poll', generation],
      queryFn: () => analysisClient.screenSymbols(req!),
      enabled: enabled && req !== null,
      retry: false,
      refetchOnWindowFocus: false,
      refetchOnReconnect: false,
      refetchOnMount: false,
      refetchIntervalInBackground: false,
      refetchInterval: (query) => {
        const data = query.state.data;
        if (data && !hasPendingRows(data.results)) return false;
        const attempts = query.state.dataUpdateCount + query.state.errorUpdateCount;
        if (attempts >= MAX_POLL_ATTEMPTS) return false;
        return POLL_INTERVAL_MS;
      },
    };
  });
}
