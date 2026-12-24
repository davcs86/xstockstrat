import { createQuery } from '@tanstack/svelte-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';
import { isNotFoundError } from '@/lib/scoreDisplay';

type GetStrategyReportResult = Awaited<ReturnType<typeof analysisClient.getStrategyReport>>;
type GetBacktestResult = Awaited<ReturnType<typeof analysisClient.getBacktest>>;

export function useStrategies() {
  return createQuery(() => ({
    queryKey: ['analysis-strategies'],
    queryFn: () => analysisClient.listStrategies({ page: { pageSize: 50 } }),
    refetchInterval: 30_000,
  }));
}

/** A strategy's score report. One never scored answers NOT_FOUND, which is final and not retried. */
export function useStrategyReport(strategyId: () => string | undefined) {
  return createQuery<GetStrategyReportResult, Error>(() => {
    const id = strategyId();
    return {
      queryKey: ['analysis-report', id],
      queryFn: () => analysisClient.getStrategyReport({ strategyId: id! }),
      enabled: !!id,
      retry: (failureCount, err) => !isNotFoundError(err) && failureCount < 1,
    };
  });
}

/** A strategy's stored backtest runs, newest first. */
export function useBacktestHistory(strategyId: () => string | undefined) {
  return createQuery(() => {
    const id = strategyId();
    return {
      queryKey: ['analysis-backtests', id],
      queryFn: () => analysisClient.listBacktests({ strategyId: id! }),
      enabled: !!id,
    };
  });
}

/** The stored result of one past run. NOT_FOUND (legacy, evicted, insufficient) is final and not retried. */
export function useBacktestDetail(backtestId: () => string | undefined) {
  const query = createQuery<GetBacktestResult, Error>(() => {
    const id = backtestId();
    return {
      queryKey: ['analysis-backtest-detail', id],
      queryFn: () => analysisClient.getBacktest({ backtestId: id! }),
      enabled: !!id,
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
