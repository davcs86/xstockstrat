import { useQuery, useInfiniteQuery } from '@tanstack/react-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';
import { useInvalidatingMutation } from '@/hooks/useInvalidatingMutation';
import { isNotFoundError } from '@/lib/scoreDisplay';
import { OpportunityActionTag, OpportunitySort } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import type { OpportunityAction, ReadinessRule } from '@xstockstrat/proto/analysis/v1/analysis_pb';

/**
 * Decide-surface read-only hooks (insights BFF). ListOpportunities takes the user from the
 * x-user-id header; feature 190 threads the min-conviction floor, source multi-select, action
 * filter, and sort into the request so all filtering/sorting is server-side.
 */

type EvaluateReadinessResult = Awaited<ReturnType<typeof analysisClient.evaluateReadiness>>;

export const QUEUE_DEFAULT_FILTERS = {
  minConviction: 0,
  sources: [],
  actionFilter: OpportunityActionTag.UNSPECIFIED,
  sort: OpportunitySort.CONVICTION,
} as const;

/**
 * Ranked opportunity queue with infinite pagination, polled every 15s (feature 187).
 * Returns `useInfiniteQuery` — consumers flatten via `data?.pages.flatMap(p => p.opportunities)`.
 * Response-level signals (`computing`, `computeFailed`) and the `availableSources` facet ride on
 * page 0 (feature 190). All four controls are folded into the query key so an in-place
 * `refetchInterval` refetch AND a filter change both re-fetch (fails.md:1648). `symbol` (feature
 * 215) filters server-side so a per-symbol view sees its rows whatever their queue rank; the empty
 * default keeps the shared page-1 cache key that CopilotRail relies on.
 */
export function useOpportunities(
  minConviction: number = QUEUE_DEFAULT_FILTERS.minConviction,
  sources: string[] = [...QUEUE_DEFAULT_FILTERS.sources],
  actionFilter: OpportunityActionTag = QUEUE_DEFAULT_FILTERS.actionFilter,
  sort: OpportunitySort = QUEUE_DEFAULT_FILTERS.sort,
  symbol = '',
) {
  return useInfiniteQuery({
    queryKey: ['opportunities', minConviction, [...sources].sort(), actionFilter, sort, symbol],
    queryFn: ({ pageParam }) =>
      analysisClient.listOpportunities({
        minConviction,
        sources,
        actionFilter,
        sort,
        symbol,
        page: { pageSize: 50, pageToken: pageParam ?? '' },
      }),
    initialPageParam: '',
    getNextPageParam: (lastPage) => {
      // Stop paging when the queue is still computing or has failed (feature 185 AC-6/AC-7).
      if (lastPage.computing || lastPage.computeFailed) return undefined;
      return lastPage.page?.nextPageToken || undefined;
    },
    refetchInterval: 15_000,
  });
}

const MEMBERSHIP_PAGE_SIZE = 1000;
// Past MEMBERSHIP_PAGE_SIZE × MAX_MEMBERSHIP_PAGES (3,000) queue rows the in-queue badge is silently
// absent: the badge is a cue, not an authority.
const MAX_MEMBERSHIP_PAGES = 3;

/**
 * Upper-cased, unique, sorted symbols of the default (unfiltered) queue, drained page by page. A
 * `computing`/`computeFailed` page throws so the previous membership is kept (`retry: false`).
 */
export function useQueueMembership(enabled: boolean) {
  return useQuery<string[], Error>({
    queryKey: ['opportunities', 'membership'],
    queryFn: async () => {
      const symbols = new Set<string>();
      let pageToken = '';
      for (let n = 0; n < MAX_MEMBERSHIP_PAGES; n++) {
        const res = await analysisClient.listOpportunities({
          ...QUEUE_DEFAULT_FILTERS,
          sources: [...QUEUE_DEFAULT_FILTERS.sources],
          symbol: '',
          page: { pageSize: MEMBERSHIP_PAGE_SIZE, pageToken },
        });
        if (res.computing || res.computeFailed) throw new Error('opportunity queue not ready');
        for (const o of res.opportunities) symbols.add(o.symbol.toUpperCase());
        pageToken = res.page?.nextPageToken ?? '';
        if (!pageToken) break;
      }
      return [...symbols].sort();
    },
    enabled,
    retry: false,
    refetchInterval: 15_000,
  });
}

/**
 * Persist a per-user disposition (SNOOZE / DISMISS / TAKE) against the server-authoritative
 * `opportunityKey`. On success it invalidates `['opportunities']` so the server-filtered read drops
 * the row. `snoozeUntil` is optional — omit it to let the server apply its bounded
 * `analysis.opportunity.snooze_default_hours` default.
 */
export interface SetOpportunityActionInput {
  opportunityKey: string;
  action: OpportunityAction;
  snoozeUntil?: { seconds: bigint; nanos: number };
}

export function useSetOpportunityAction() {
  return useInvalidatingMutation<SetOpportunityActionInput, unknown>(
    (input) => analysisClient.setOpportunityAction(input),
    [['opportunities']],
    { meta: { errorHandled: true } },
  );
}

/**
 * Per-symbol readiness (traced condition leaves) for a strategy. Enabled only with a strategy.
 * `rule` selects the entry (default) or exit rule tree, and is part of the query key so entry/exit
 * results cache separately.
 */
export function useReadiness(strategyId: string, symbols: string[], rule?: ReadinessRule) {
  // A stale/deleted `?strategy=` param makes EvaluateReadiness abort NOT_FOUND — expected, not
  // retriable.
  const query = useQuery<EvaluateReadinessResult, Error>({
    queryKey: ['readiness', strategyId, [...symbols].sort(), rule ?? 0],
    queryFn: () => analysisClient.evaluateReadiness({ strategyId, symbols, rule }),
    enabled: Boolean(strategyId) && symbols.length > 0,
    retry: (failureCount, err) => !isNotFoundError(err) && failureCount < 1,
  });
  return { ...query, isNotFound: isNotFoundError(query.error) };
}

type StrategyAnalyticsResult = Awaited<ReturnType<typeof analysisClient.getStrategyAnalytics>>;

/** Per-strategy analytics (expectancy / hit-rate / max-DD / signals / taken / queue-share). */
export function useStrategyAnalytics(strategyId?: string) {
  return useQuery<StrategyAnalyticsResult, Error>({
    queryKey: ['strategy-analytics', strategyId],
    queryFn: () => analysisClient.getStrategyAnalytics({ strategyId: strategyId! }),
    enabled: Boolean(strategyId),
  });
}
