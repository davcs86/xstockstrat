import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import { insightsPortfolioClient } from '@/lib/browserClients/insightsPortfolioClient';
import { useInvalidatingMutation } from './useInvalidatingMutation';

type ListWatchlistsResult = Awaited<ReturnType<typeof insightsPortfolioClient.listWatchlists>>;

const WATCHLISTS_KEY = ['watchlists'];
// One key for every per-symbol and rename write, so `useIsMutating` sees a write in flight after the
// component that started it is gone. Not per watchlist: the id is known only when the write starts.
export const WATCHLIST_WRITE_KEY = ['watchlist-write'];

/**
 * A symbol and its strategy; `strategyId: ''` is unbound. Writes carry `bindings` (authoritative), so a
 * write of bare `symbols` never resets a symbol's strategy.
 */
export type WatchlistBindingInput = { symbol: string; strategyId: string };

// The value a select gives the unbound choice; the API's is the empty string.
export const UNBOUND = '__unbound__';
export function toApiStrategyId(v: string): string {
  return v === UNBOUND ? '' : v;
}

/** The caller's own watchlists; the server scopes them. */
export function useWatchlists() {
  return createQuery<ListWatchlistsResult, Error>(() => ({
    queryKey: WATCHLISTS_KEY,
    queryFn: () => insightsPortfolioClient.listWatchlists({ page: { pageSize: 50 } }),
  }));
}

export function useCreateWatchlist() {
  return useInvalidatingMutation(
    (input: {
      name: string;
      description?: string;
      symbols?: string[];
      bindings?: WatchlistBindingInput[];
      /** The strategy given to the initial bare symbols. */
      defaultStrategyId?: string;
    }) =>
      insightsPortfolioClient.createWatchlist({
        name: input.name,
        description: input.description ?? '',
        symbols: input.symbols ?? [],
        bindings: input.bindings ?? [],
        defaultStrategyId: input.defaultStrategyId ?? '',
      }),
    [WATCHLISTS_KEY],
  );
}

/**
 * Without `updateMask` it replaces name, description and bindings whole. With it (proto field paths) only those
 * scalars change; `defaultStrategyId` is stored only that way, so a name or binding edit MUST leave the mask out.
 */
export function useUpdateWatchlist() {
  return useInvalidatingMutation(
    (input: {
      watchlistId: string;
      name?: string;
      description?: string;
      symbols?: string[];
      bindings?: WatchlistBindingInput[];
      defaultStrategyId?: string;
      updateMask?: string[];
    }) =>
      insightsPortfolioClient.updateWatchlist({
        watchlistId: input.watchlistId,
        name: input.name ?? '',
        description: input.description ?? '',
        symbols: input.symbols ?? [],
        bindings: input.bindings ?? [],
        defaultStrategyId: input.defaultStrategyId ?? '',
        updateMask: input.updateMask ? { paths: input.updateMask } : undefined,
      }),
    [WATCHLISTS_KEY],
    { mutationKey: WATCHLIST_WRITE_KEY },
  );
}

export function useDeleteWatchlist() {
  return useInvalidatingMutation(
    (watchlistId: string) => insightsPortfolioClient.deleteWatchlist({ watchlistId }),
    [WATCHLISTS_KEY],
  );
}

export function useAddWatchlistSymbols() {
  return useInvalidatingMutation(
    (input: { watchlistId: string; symbols: string[]; bindings?: WatchlistBindingInput[] }) =>
      insightsPortfolioClient.addWatchlistSymbols({
        watchlistId: input.watchlistId,
        symbols: input.symbols,
        bindings: input.bindings ?? [],
      }),
    [WATCHLISTS_KEY],
    { mutationKey: WATCHLIST_WRITE_KEY },
  );
}

export function useRemoveWatchlistSymbols() {
  return useInvalidatingMutation(
    (input: { watchlistId: string; symbols: string[] }) =>
      insightsPortfolioClient.removeWatchlistSymbols(input),
    [WATCHLISTS_KEY],
    { mutationKey: WATCHLIST_WRITE_KEY },
  );
}

/**
 * Binds one symbol again. It patches that binding in the cached `['watchlists']` list from the answer and
 * must NOT invalidate the list: the page relies on no refetch.
 */
export function useUpdateWatchlistBinding() {
  const queryClient = useQueryClient();
  return createMutation<
    Awaited<ReturnType<typeof insightsPortfolioClient.updateWatchlistBinding>>,
    Error,
    { watchlistId: string; symbol: string; strategyId: string }
  >(() => ({
    mutationKey: WATCHLIST_WRITE_KEY,
    mutationFn: (input) =>
      insightsPortfolioClient.updateWatchlistBinding({
        watchlistId: input.watchlistId,
        symbol: input.symbol,
        strategyId: input.strategyId,
      }),
    onSuccess: (result, input) => {
      const patched = result.binding;
      if (!patched) return;
      queryClient.setQueryData(WATCHLISTS_KEY, (old: ListWatchlistsResult | undefined) => {
        if (!old) return old;
        return {
          ...old,
          watchlists: old.watchlists.map((wl) =>
            wl.watchlistId === input.watchlistId
              ? {
                  ...wl,
                  bindings: wl.bindings.map((b) => (b.symbol === patched.symbol ? patched : b)),
                }
              : wl,
          ),
        };
      });
    },
  }));
}

/**
 * Binds many symbols to one strategy in one transaction. It patches the changed rows in the cached
 * `['watchlists']` list and must NOT invalidate it, as the single-symbol write.
 */
export function useUpdateWatchlistBindings() {
  const queryClient = useQueryClient();
  return createMutation<
    Awaited<ReturnType<typeof insightsPortfolioClient.updateWatchlistBindings>>,
    Error,
    { watchlistId: string; symbols: string[]; strategyId: string }
  >(() => ({
    mutationKey: WATCHLIST_WRITE_KEY,
    mutationFn: (input) =>
      insightsPortfolioClient.updateWatchlistBindings({
        watchlistId: input.watchlistId,
        symbols: input.symbols,
        strategyId: input.strategyId,
      }),
    onSuccess: (result, input) => {
      const changed = new Map(result.bindings.map((b) => [b.symbol, b]));
      if (changed.size === 0) return;
      queryClient.setQueryData(WATCHLISTS_KEY, (old: ListWatchlistsResult | undefined) => {
        if (!old) return old;
        return {
          ...old,
          watchlists: old.watchlists.map((wl) =>
            wl.watchlistId === input.watchlistId
              ? { ...wl, bindings: wl.bindings.map((b) => changed.get(b.symbol) ?? b) }
              : wl,
          ),
        };
      });
    },
  }));
}
