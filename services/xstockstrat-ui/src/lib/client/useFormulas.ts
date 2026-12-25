import type { MessageInitShape } from '@bufbuild/protobuf';
import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import type {
  FormulaOutputSchema,
  FormulaParameterSchema,
  FundamentalMetric,
  ListFormulasRequest,
} from '@xstockstrat/proto/indicators/v1/indicators_pb';
import { indicatorsClient } from '@/lib/browserClients/indicatorsClient';

export type FormulaParameterInit = MessageInitShape<typeof FormulaParameterSchema>;
export type FormulaOutputInit = MessageInitShape<typeof FormulaOutputSchema>;

/** The fundamental-metric catalog of the formula editor. It is fixed per deployment, so it is never stale. */
export function useFundamentalMetrics() {
  return createQuery(() => ({
    queryKey: ['fundamental-metrics-catalog'],
    queryFn: () => indicatorsClient.listFundamentalMetrics({}),
    staleTime: Infinity,
  }));
}

export function useFormulas(params: () => Partial<ListFormulasRequest> = () => ({})) {
  return createQuery(() => {
    const p = params();
    return {
      queryKey: ['indicators-formulas', p],
      queryFn: () =>
        indicatorsClient.listFormulas({
          authorFilter: p.authorFilter ?? '',
          pageSize: p.pageSize ?? 50,
          pageOffset: p.pageOffset ?? 0,
        }),
    };
  });
}

export function useFormula(formulaId: () => string | undefined) {
  return createQuery(() => {
    const id = formulaId();
    return {
      queryKey: ['indicators-formula', id],
      queryFn: () => indicatorsClient.getFormula({ formulaId: id! }),
      enabled: !!id,
    };
  });
}

export function useRegisterFormula() {
  const queryClient = useQueryClient();
  return createMutation(() => ({
    mutationFn: (req: {
      name?: string;
      description?: string;
      source?: string;
      inputSchema?: Record<string, string>;
      parameters?: FormulaParameterInit[];
      outputs?: FormulaOutputInit[];
      warmupPeriod?: number;
      fundamentalInputs?: FundamentalMetric[];
    }) =>
      indicatorsClient.registerFormula({
        name: req.name ?? '',
        description: req.description ?? '',
        source: req.source ?? '',
        inputSchema: req.inputSchema ?? {},
        parameters: req.parameters ?? [],
        outputs: req.outputs ?? [],
        warmupPeriod: req.warmupPeriod ?? 0,
        fundamentalInputs: req.fundamentalInputs ?? [],
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['indicators-formulas'] }),
  }));
}

export function useUpdateFormula() {
  const queryClient = useQueryClient();
  return createMutation(() => ({
    mutationFn: (req: {
      formulaId: string;
      userId?: string;
      name?: string;
      description?: string;
      source?: string;
      parameters?: FormulaParameterInit[];
      outputs?: FormulaOutputInit[];
      warmupPeriod?: number;
      fundamentalInputs?: FundamentalMetric[];
    }) =>
      indicatorsClient.updateFormula({
        formulaId: req.formulaId,
        userId: req.userId ?? '',
        name: req.name ?? '',
        description: req.description ?? '',
        source: req.source ?? '',
        parameters: req.parameters ?? [],
        outputs: req.outputs ?? [],
        warmupPeriod: req.warmupPeriod ?? 0,
        fundamentalInputs: req.fundamentalInputs ?? [],
      }),
    onSuccess: (_, vars) => {
      void queryClient.invalidateQueries({ queryKey: ['indicators-formulas'] });
      void queryClient.invalidateQueries({ queryKey: ['indicators-formula', vars.formulaId] });
    },
  }));
}

export function useDeleteFormula() {
  const queryClient = useQueryClient();
  return createMutation(() => ({
    mutationFn: (req: { formulaId: string; userId: string }) => indicatorsClient.deleteFormula(req),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['indicators-formulas'] }),
  }));
}

/**
 * Runs a saved formula (`formulaId`) or the editor's unsaved text (`formulaSource`); only the unsaved run
 * reads `parameters`.
 */
export function useExecuteFormula() {
  return createMutation(() => ({
    mutationFn: (req: {
      formulaId?: string;
      formulaSource?: string;
      inputData: Record<string, unknown>;
      inputParams?: Record<string, unknown>;
      parameters?: FormulaParameterInit[];
    }) =>
      indicatorsClient.executeFormula({
        formulaId: req.formulaId ?? '',
        formulaSource: req.formulaSource ?? '',
        inputData: req.inputData as Record<string, never>,
        inputParams: (req.inputParams ?? {}) as Record<string, never>,
        parameters: req.parameters ?? [],
      }),
  }));
}
