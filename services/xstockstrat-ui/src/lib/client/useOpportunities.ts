import { createInfiniteQuery, createQuery } from '@tanstack/svelte-query';
import { OpportunityActionTag, OpportunitySort } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import type { OpportunityAction, ReadinessRule } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { analysisClient } from '@/lib/browserClients/analysisClient';
import { isNotFoundError } from '@/lib/scoreDisplay';
import { useInvalidatingMutation } from './useInvalidatingMutation';

export const QUEUE_DEFAULT_FILTERS = {
  minConviction: 0,
  sources: [],
  actionFilter: OpportunityActionTag.UNSPECIFIED,
  sort: OpportunitySort.CONVICTION,
} as const;

export type QueueFilters = {
  minConviction?: number;
  sources?: string[];
  actionFilter?: OpportunityActionTag;
  sort?: OpportunitySort;
  symbol?: string;
};

/**
 * The ranked queue, paged, read again every 15 s. Every control is in the key, so a change of filter and the
 * interval both fetch. With no filters the key is the one the copilot rail shares; `symbol` filters on the server.
 */
export function useOpportunities(filters: () => QueueFilters = () => ({})) {
  return createInfiniteQuery(() => {
    const {
      minConviction = QUEUE_DEFAULT_FILTERS.minConviction,
      sources = [...QUEUE_DEFAULT_FILTERS.sources],
      actionFilter = QUEUE_DEFAULT_FILTERS.actionFilter,
      sort = QUEUE_DEFAULT_FILTERS.sort,
      symbol = '',
    } = filters();
    return {
      queryKey: ['opportunities', minConviction, [...sources].sort(), actionFilter, sort, symbol],
      queryFn: ({ pageParam }: { pageParam: string }) =>
        analysisClient.listOpportunities({
          minConviction,
          sources,
          actionFilter,
          sort,
          symbol,
          page: { pageSize: 50, pageToken: pageParam ?? '' },
        }),
      initialPageParam: '',
      getNextPageParam: (
        lastPage: Awaited<ReturnType<typeof analysisClient.listOpportunities>>,
      ) => {
        // A queue that is computing, or failed, has no next page.
        if (lastPage.computing || lastPage.computeFailed) return undefined;
        return lastPage.page?.nextPageToken || undefined;
      },
      refetchInterval: 15_000,
    };
  });
}

const MEMBERSHIP_PAGE_SIZE = 1000;
// Past 3,000 queue rows the in-queue badge is absent: it is a cue, not an authority.
const MAX_MEMBERSHIP_PAGES = 3;

/** The symbols of the unfiltered queue, upper-cased and sorted. A page still computing keeps the last answer. */
export function useQueueMembership(enabled: () => boolean) {
  return createQuery<string[], Error>(() => ({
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
    enabled: enabled(),
    retry: false,
    refetchInterval: 15_000,
  }));
}

export interface SetOpportunityActionInput {
  opportunityKey: string;
  action: OpportunityAction;
  /** Left out, the server applies its own default. */
  snoozeUntil?: { seconds: bigint; nanos: number };
}

/** Stores a person's snooze, dismiss or take, then reads the queue again: the server drops the row. */
export function useSetOpportunityAction() {
  return useInvalidatingMutation<SetOpportunityActionInput, unknown>(
    (input) => analysisClient.setOpportunityAction(input),
    [['opportunities']],
    { meta: { errorHandled: true } },
  );
}

type EvaluateReadinessResult = Awaited<ReturnType<typeof analysisClient.evaluateReadiness>>;

/** A strategy's readiness per symbol. A deleted strategy answers NOT_FOUND, which is not retried. */
export function useReadiness(
  args: () => { strategyId: string; symbols: string[]; rule?: ReadinessRule },
) {
  const query = createQuery<EvaluateReadinessResult, Error>(() => {
    const { strategyId, symbols, rule } = args();
    return {
      queryKey: ['readiness', strategyId, [...symbols].sort(), rule ?? 0],
      queryFn: () => analysisClient.evaluateReadiness({ strategyId, symbols, rule }),
      enabled: Boolean(strategyId) && symbols.length > 0,
      retry: (failureCount, err) => !isNotFoundError(err) && failureCount < 1,
    };
  });
  return {
    query,
    get isNotFound() {
      return isNotFoundError(query.error);
    },
  };
}

type StrategyAnalyticsResult = Awaited<ReturnType<typeof analysisClient.getStrategyAnalytics>>;

/** A strategy's expectancy, hit rate, drawdown, signals, taken and queue share. */
export function useStrategyAnalytics(strategyId: () => string | undefined) {
  return createQuery<StrategyAnalyticsResult, Error>(() => ({
    queryKey: ['strategy-analytics', strategyId()],
    queryFn: () => analysisClient.getStrategyAnalytics({ strategyId: strategyId()! }),
    enabled: Boolean(strategyId()),
  }));
}
