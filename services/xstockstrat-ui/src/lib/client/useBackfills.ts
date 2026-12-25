import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import { BackfillStatus } from '@xstockstrat/proto/ingest/v1/ingest_pb';
import { insightsIngestClient } from '@/lib/browserClients/insightsIngestClient';
import { insightsMarketDataClient } from '@/lib/browserClients/insightsMarketDataClient';

export { useTriggerBackfill } from './useBacktest';

const JOBS_KEY = ['insights-backfill-jobs'] as const;

type ListJobsInput = Parameters<typeof insightsIngestClient.listBackfillJobs>[0];

/** A job in one of these states never changes again, so its status is no longer polled. */
function isTerminal(status: BackfillStatus): boolean {
  return (
    status === BackfillStatus.COMPLETED ||
    status === BackfillStatus.FAILED ||
    status === BackfillStatus.PARTIAL ||
    status === BackfillStatus.CANCELED
  );
}

export function useBackfillJobs(filter: () => Partial<ListJobsInput> = () => ({})) {
  return createQuery(() => {
    const f = filter();
    return {
      queryKey: [...JOBS_KEY, f],
      queryFn: () => insightsIngestClient.listBackfillJobs(f as ListJobsInput),
      refetchInterval: 4000,
    };
  });
}

type BackfillStatusResult = Awaited<ReturnType<typeof insightsIngestClient.getBackfillStatus>>;

export function useBackfillStatus(jobId: () => string | undefined) {
  return createQuery<BackfillStatusResult, Error>(() => {
    const id = jobId();
    return {
      queryKey: ['insights-backfill-status', id],
      queryFn: () => insightsIngestClient.getBackfillStatus({ jobId: id! }),
      enabled: !!id,
      refetchInterval: (query) => {
        const status = query.state.data?.status;
        return status !== undefined && isTerminal(status) ? false : 4000;
      },
    };
  });
}

type CancelInput = Parameters<typeof insightsIngestClient.cancelBackfill>[0];
type CancelResult = Awaited<ReturnType<typeof insightsIngestClient.cancelBackfill>>;

/** Admin only: gated by the BFF and by ingest. */
export function useCancelBackfill() {
  const qc = useQueryClient();
  return createMutation<CancelResult, Error, CancelInput>(() => ({
    mutationFn: (req) => insightsIngestClient.cancelBackfill(req),
    onSuccess: () => qc.invalidateQueries({ queryKey: JOBS_KEY }),
  }));
}

type DeleteInput = Parameters<typeof insightsMarketDataClient.deleteBackfilledData>[0];
type DeleteResult = Awaited<ReturnType<typeof insightsMarketDataClient.deleteBackfilledData>>;

/** Admin only: gated by the BFF and by marketdata. */
export function useDeleteBackfilledData() {
  const qc = useQueryClient();
  return createMutation<DeleteResult, Error, DeleteInput>(() => ({
    mutationFn: (req) => insightsMarketDataClient.deleteBackfilledData(req),
    onSuccess: () => qc.invalidateQueries({ queryKey: JOBS_KEY }),
  }));
}
