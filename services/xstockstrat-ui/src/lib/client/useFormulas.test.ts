import { describe, it, expect, vi, beforeEach } from 'vitest';
import { FundamentalMetric } from '@xstockstrat/proto/indicators/v1/indicators_pb';

// svelte-query is mocked so each function's body runs plainly and hands over the mutationFn it builds.
const h = vi.hoisted(() => ({
  registerFormula: vi.fn().mockResolvedValue({ formulaId: 'f1' }),
  updateFormula: vi.fn().mockResolvedValue({}),
  captured: undefined as ((vars: Record<string, unknown>) => unknown) | undefined,
}));

vi.mock('@/lib/browserClients/indicatorsClient', () => ({
  indicatorsClient: { registerFormula: h.registerFormula, updateFormula: h.updateFormula },
}));

vi.mock('@tanstack/svelte-query', () => ({
  createMutation: (opts: () => { mutationFn: (vars: Record<string, unknown>) => unknown }) => {
    h.captured = opts().mutationFn;
    return {};
  },
  createQuery: () => ({}),
  useQueryClient: () => ({ invalidateQueries: vi.fn() }),
}));

import { useRegisterFormula, useUpdateFormula } from './useFormulas';

describe('useFormulas — fundamentalInputs threading (feature 205)', () => {
  beforeEach(() => {
    h.registerFormula.mockClear();
    h.updateFormula.mockClear();
    h.captured = undefined;
  });

  it('useRegisterFormula forwards fundamentalInputs into the RegisterFormula payload', async () => {
    useRegisterFormula();
    await h.captured!({ name: 'v', fundamentalInputs: [FundamentalMetric.PE_RATIO] });
    expect(h.registerFormula).toHaveBeenCalledWith(
      expect.objectContaining({ fundamentalInputs: [FundamentalMetric.PE_RATIO] }),
    );
  });

  it('useRegisterFormula defaults fundamentalInputs to [] when the caller omits it', async () => {
    useRegisterFormula();
    await h.captured!({ name: 'v' });
    expect(h.registerFormula).toHaveBeenCalledWith(
      expect.objectContaining({ fundamentalInputs: [] }),
    );
  });

  it('useUpdateFormula forwards fundamentalInputs into the UpdateFormula payload', async () => {
    useUpdateFormula();
    await h.captured!({ formulaId: 'f1', fundamentalInputs: [FundamentalMetric.ROE] });
    expect(h.updateFormula).toHaveBeenCalledWith(
      expect.objectContaining({ fundamentalInputs: [FundamentalMetric.ROE] }),
    );
  });

  it('useUpdateFormula defaults fundamentalInputs to [] when the caller omits it', async () => {
    useUpdateFormula();
    await h.captured!({ formulaId: 'f1' });
    expect(h.updateFormula).toHaveBeenCalledWith(
      expect.objectContaining({ fundamentalInputs: [] }),
    );
  });
});
