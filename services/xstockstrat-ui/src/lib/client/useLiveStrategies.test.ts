import { describe, expect, it, vi } from 'vitest';

type Options = { queryFn: () => Promise<{ id: number }[]>; enabled: boolean };
const h = vi.hoisted(() => ({
  listAlerts: vi.fn(),
  options: undefined as (() => unknown) | undefined,
}));

vi.mock('@/lib/browserClients/notifyClient', () => ({
  notifyClient: { listAlerts: h.listAlerts },
}));
vi.mock('@/lib/browserClients/traderAnalysisClient', () => ({ traderAnalysisClient: {} }));
vi.mock('@tanstack/svelte-query', () => ({
  createMutation: () => ({}),
  createQuery: (options: () => unknown) => {
    h.options = options;
    return {};
  },
  useQueryClient: () => ({}),
}));

import { useStrategyAlerts } from './useLiveStrategies';

describe('useStrategyAlerts', () => {
  it("keeps the ten newest alerts tagged with the strategy's id, of the strategy category", async () => {
    const mine = Array.from({ length: 12 }, (_, id) => ({ id, tags: ['strategy_id:s1'] }));
    h.listAlerts.mockResolvedValue({
      alerts: [{ id: 99, tags: ['strategy_id:s10'] }, ...mine],
    });
    useStrategyAlerts(() => 's1');
    const alerts = await (h.options!() as Options).queryFn();
    expect(h.listAlerts).toHaveBeenCalledWith({ categories: ['strategy'], limit: 50 });
    expect(alerts.map((a) => a.id)).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8, 9]);
  });

  it('reads nothing without a strategy', () => {
    useStrategyAlerts(() => '');
    expect((h.options!() as Options).enabled).toBe(false);
  });
});
