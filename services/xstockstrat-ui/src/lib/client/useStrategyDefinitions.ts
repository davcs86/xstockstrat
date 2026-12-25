import type { MessageInitShape } from '@bufbuild/protobuf';
import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import {
  StrategyDefinitionSchema,
  StrategyOperation,
} from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { analysisClient } from '@/lib/browserClients/analysisClient';

export type StrategyDefinitionInit = MessageInitShape<typeof StrategyDefinitionSchema>;

/** The full definitions (active, live, components and rules), unlike the score cards of `useStrategies`. */
export function useStrategyDefinitions(includeInactive: () => boolean = () => false) {
  return createQuery(() => {
    const inactive = includeInactive();
    return {
      queryKey: ['analysis-strategy-definitions', inactive],
      queryFn: () => analysisClient.listStrategyDefinitions({ includeInactive: inactive }),
    };
  });
}

export function useGetStrategy(strategyId: () => string | undefined) {
  return createQuery(() => {
    const id = strategyId();
    return {
      queryKey: ['analysis-strategy-def', id],
      queryFn: () => analysisClient.getStrategy({ strategyId: id! }),
      enabled: !!id,
    };
  });
}

/** Register, update or deactivate a strategy; the insights BFF lets only an admin through. */
export function useManageStrategy(options?: { meta?: Record<string, unknown> }) {
  const qc = useQueryClient();
  return createMutation(() => ({
    meta: options?.meta,
    mutationFn: ({
      operation,
      definition,
      updateMask,
    }: {
      operation: StrategyOperation;
      definition: StrategyDefinitionInit;
      /** Left out, the definition is replaced whole; `['denied_symbols']` touches only the deny list. */
      updateMask?: string[];
    }) =>
      analysisClient.manageStrategy({
        operation,
        definition,
        ...(updateMask ? { updateMask: { paths: updateMask } } : {}),
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['analysis-strategy-definitions'] });
      void qc.invalidateQueries({ queryKey: ['analysis-strategies'] });
      void qc.invalidateQueries({ queryKey: ['analysis-strategy-def'] });
    },
  }));
}

/** Live evaluation on or off through `/insights/api`; the trader's `useSetStrategyLive` goes through `/trader/api`. */
export function useSetStrategyLiveInsights() {
  const qc = useQueryClient();
  return createMutation(() => ({
    mutationFn: ({ strategyId, liveEnabled }: { strategyId: string; liveEnabled: boolean }) =>
      analysisClient.setStrategyLive({ strategyId, liveEnabled }),
    onSuccess: (_data, { strategyId }) => {
      void qc.invalidateQueries({ queryKey: ['analysis-strategy-definitions'] });
      void qc.invalidateQueries({ queryKey: ['analysis-strategy-def', strategyId] });
    },
  }));
}
