import { describe, expect, it } from 'vitest';
import { UnservableReason } from '@xstockstrat/proto/common/v1/common_pb';
import type { RefusedSymbol } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
import { watchlistRefusals } from './watchlistRefusals.svelte';

const CRTD = { symbol: 'CRTD', reason: UnservableReason.OTC } as RefusedSymbol;

describe('watchlistRefusals', () => {
  it('answers only for the watchlist the last add was made to', () => {
    watchlistRefusals.set('wl-1', [CRTD]);
    expect(watchlistRefusals.of('wl-1')).toEqual([CRTD]);
    expect(watchlistRefusals.of('wl-2')).toEqual([]);
  });

  it('is replaced by the next add and emptied by clear', () => {
    watchlistRefusals.set('wl-1', [CRTD]);
    watchlistRefusals.set('wl-1', []);
    expect(watchlistRefusals.of('wl-1')).toEqual([]);
    watchlistRefusals.set('wl-1', [CRTD]);
    watchlistRefusals.clear();
    expect(watchlistRefusals.of('wl-1')).toEqual([]);
  });
});
