import type { RefusedSymbol } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';

// Set only in the browser, by a person's own write: the "Add symbols" form closes on a save, and the
// watchlist under it says what the save refused.
let last = $state.raw<{ watchlistId: string; refused: RefusedSymbol[] } | null>(null);

/** What the last add to a watchlist refused, kept until the next add or until another watchlist is opened. */
export const watchlistRefusals = {
  of(watchlistId: string): RefusedSymbol[] {
    return last?.watchlistId === watchlistId ? last.refused : [];
  },
  set(watchlistId: string, refused: RefusedSymbol[]) {
    last = { watchlistId, refused };
  },
  clear() {
    last = null;
  },
};
