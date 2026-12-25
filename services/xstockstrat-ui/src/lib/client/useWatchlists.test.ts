import { describe, expect, it, vi } from 'vitest';

type Mutation = { onSuccess: (result: unknown, input: unknown) => void };
const h = vi.hoisted(() => ({
  setQueryData: vi.fn(),
  invalidateQueries: vi.fn(),
  options: undefined as (() => unknown) | undefined,
}));

vi.mock('@/lib/browserClients/insightsPortfolioClient', () => ({ insightsPortfolioClient: {} }));
vi.mock('@tanstack/svelte-query', () => ({
  createQuery: () => ({}),
  createMutation: (options: () => unknown) => {
    h.options = options;
    return {};
  },
  useQueryClient: () => ({
    setQueryData: h.setQueryData,
    invalidateQueries: h.invalidateQueries,
  }),
}));

import {
  UNBOUND,
  toApiStrategyId,
  useUpdateWatchlistBinding,
  useUpdateWatchlistBindings,
} from './useWatchlists';

const cached = () => ({
  watchlists: [
    {
      watchlistId: 'w1',
      bindings: [
        { symbol: 'AAPL', strategyId: '' },
        { symbol: 'MSFT', strategyId: '' },
      ],
    },
    { watchlistId: 'w2', bindings: [{ symbol: 'AAPL', strategyId: '' }] },
  ],
});

/** Runs the write's `onSuccess` and applies the patch it hands to the query cache. */
function patched(use: () => unknown, result: unknown, input: unknown) {
  h.setQueryData.mockClear();
  use();
  (h.options!() as Mutation).onSuccess(result, input);
  const [key, update] = h.setQueryData.mock.calls[0];
  expect(key).toEqual(['watchlists']);
  return update(cached());
}

describe('watchlist binding writes', () => {
  it('patch the one binding of the one watchlist, and never read the list again', () => {
    const next = patched(
      useUpdateWatchlistBinding,
      { binding: { symbol: 'AAPL', strategyId: 's1' } },
      { watchlistId: 'w1', symbol: 'AAPL', strategyId: 's1' },
    );
    expect(next.watchlists[0].bindings).toEqual([
      { symbol: 'AAPL', strategyId: 's1' },
      { symbol: 'MSFT', strategyId: '' },
    ]);
    expect(next.watchlists[1]).toEqual(cached().watchlists[1]);
    expect(h.invalidateQueries).not.toHaveBeenCalled();
  });

  it('patch every changed row of a bulk write', () => {
    const bindings = [
      { symbol: 'AAPL', strategyId: 's2' },
      { symbol: 'MSFT', strategyId: 's2' },
    ];
    const next = patched(
      useUpdateWatchlistBindings,
      { bindings },
      { watchlistId: 'w1', symbols: ['AAPL', 'MSFT'], strategyId: 's2' },
    );
    expect(next.watchlists[0].bindings).toEqual(bindings);
    expect(next.watchlists[1]).toEqual(cached().watchlists[1]);
    expect(h.invalidateQueries).not.toHaveBeenCalled();
  });

  it('leave the cache alone when the answer carries no binding', () => {
    h.setQueryData.mockClear();
    useUpdateWatchlistBinding();
    (h.options!() as Mutation).onSuccess({}, { watchlistId: 'w1' });
    expect(h.setQueryData).not.toHaveBeenCalled();
  });
});

describe('toApiStrategyId', () => {
  it('sends the unbound choice as the empty string', () => {
    expect(toApiStrategyId(UNBOUND)).toBe('');
    expect(toApiStrategyId('s1')).toBe('s1');
  });
});
