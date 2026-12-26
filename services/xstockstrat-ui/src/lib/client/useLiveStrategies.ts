import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import { notifyClient } from '@/lib/browserClients/notifyClient';
import { traderAnalysisClient } from '@/lib/browserClients/traderAnalysisClient';

export function useLiveStrategyDefinitions() {
  return createQuery(() => ({
    queryKey: ['trader-strategy-definitions'],
    queryFn: () => traderAnalysisClient.listStrategyDefinitions({ includeInactive: false }),
    refetchInterval: 30_000,
  }));
}

export function useSetStrategyLive() {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ strategyId, liveEnabled }: { strategyId: string; liveEnabled: boolean }) =>
      traderAnalysisClient.setStrategyLive({ strategyId, liveEnabled }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['trader-strategy-definitions'] }),
    meta: { errorHandled: true },
  }));
}

export function useStrategyAlerts(strategyId: () => string) {
  return createQuery(() => {
    const id = strategyId();
    return {
      queryKey: ['strategy-alerts', id],
      queryFn: async () => {
        const resp = await notifyClient.listAlerts({ categories: ['strategy'], limit: 50 });
        // The live loop tags each alert with `strategy_id:<id>`.
        const tag = `strategy_id:${id}`;
        return resp.alerts.filter((a) => a.tags.includes(tag)).slice(0, 10);
      },
      enabled: !!id,
      refetchInterval: 60_000,
    };
  });
}

export interface MeResponse {
  userId?: string;
  isAdmin?: boolean;
  /** Whether the session holds the trading scope. */
  canTrade?: boolean;
}

export const meQueryOptions = {
  queryKey: ['auth-me'],
  queryFn: async (): Promise<MeResponse> => {
    const res = await fetch('/api/auth/me', { credentials: 'include' });
    if (!res.ok) return {};
    return (await res.json()) as MeResponse;
  },
  staleTime: 5 * 60_000,
};

function useMeQuery() {
  return createQuery(() => meQueryOptions);
}

/**
 * Whether the session is an admin's, as `/api/auth/me` derives it from the httpOnly cookie; false until
 * read. A cue for the page only: the BFF gates every admin call itself.
 */
export function useIsAdmin() {
  const query = useMeQuery();
  return {
    query,
    get data() {
      return query.data?.isAdmin ?? false;
    },
  };
}

/** The session's user id, as `/api/auth/me` derives it; null until read. */
export function useCurrentUserId() {
  const query = useMeQuery();
  return {
    query,
    get data() {
      return query.data?.userId ?? null;
    },
  };
}
