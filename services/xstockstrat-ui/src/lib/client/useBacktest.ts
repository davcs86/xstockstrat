import { createMutation } from '@tanstack/svelte-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';
import { insightsIngestClient } from '@/lib/browserClients/insightsIngestClient';

type RunBacktestInput = Parameters<typeof analysisClient.runBacktest>[0];
type BacktestResult = Awaited<ReturnType<typeof analysisClient.runBacktest>>;

export function useRunBacktest() {
  return createMutation<BacktestResult, Error, RunBacktestInput>(() => ({
    mutationFn: (req) => analysisClient.runBacktest(req),
    meta: { errorHandled: true },
  }));
}

type TriggerBackfillInput = Parameters<typeof insightsIngestClient.triggerBackfill>[0];
type TriggerBackfillResult = Awaited<ReturnType<typeof insightsIngestClient.triggerBackfill>>;

/** Starts a market-data backfill over the range a backtest found missing. */
export function useTriggerBackfill() {
  return createMutation<TriggerBackfillResult, Error, TriggerBackfillInput>(() => ({
    mutationFn: (req) => insightsIngestClient.triggerBackfill(req),
  }));
}
