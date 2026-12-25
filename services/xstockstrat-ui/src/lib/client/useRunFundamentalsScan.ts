import { createMutation } from '@tanstack/svelte-query';
import type { FundamentalsScanSummary } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { configUiAnalysisClient } from '@/lib/browserClients/configUiAnalysisClient';

type RunFundamentalsScanInput = Parameters<typeof configUiAnalysisClient.runFundamentalsScan>[0];

/** Admin only: the BFF refuses anyone else with PermissionDenied. The page shows the failure itself. */
export function useRunFundamentalsScan() {
  return createMutation<FundamentalsScanSummary, Error, RunFundamentalsScanInput>(() => ({
    mutationFn: (req) => configUiAnalysisClient.runFundamentalsScan(req),
    meta: { errorHandled: true },
  }));
}
