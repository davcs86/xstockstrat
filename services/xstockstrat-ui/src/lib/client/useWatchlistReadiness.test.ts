import { describe, expect, it, vi } from 'vitest';
import { ReadinessState } from '@xstockstrat/proto/analysis/v1/analysis_pb';

type Options = { enabled: boolean; refetchInterval: (query: unknown) => number | false };
const h = vi.hoisted(() => ({ options: undefined as (() => unknown) | undefined }));

vi.mock('@/lib/browserClients/analysisClient', () => ({ analysisClient: {} }));
vi.mock('@tanstack/svelte-query', () => ({
  createQuery: (options: () => unknown) => {
    h.options = options;
    return {};
  },
}));

import {
  WATCHLIST_READINESS_POLL_MS,
  decodePairToken,
  readinessRowKey,
  readinessRowMap,
  useWatchlistReadiness,
  type WatchlistReadinessRow,
} from './useWatchlistReadiness';

const row = (symbol: string, strategyId: string, state: ReadinessState) =>
  ({ symbol, strategyId, state }) as WatchlistReadinessRow;
const token = (raw: string) => btoa(raw).replace(/\+/g, '-').replace(/\//g, '_');

describe('decodePairToken', () => {
  it('splits the token at its NUL into symbol and strategy', () => {
    expect(decodePairToken(token('AAPL\x00rsi_dip'))).toEqual(['AAPL', 'rsi_dip']);
    expect(decodePairToken(token('AAPL'))).toEqual(['AAPL', '']);
  });

  it('answers null for no token and for garbage, and never throws', () => {
    expect(decodePairToken('')).toBeNull();
    expect(decodePairToken('%%%')).toBeNull();
  });
});

describe('readinessRowMap', () => {
  it('joins a row to its binding whatever the case of the symbol', () => {
    const map = readinessRowMap([row('aapl', 's1', ReadinessState.RESOLVED)]);
    expect(map.get(readinessRowKey('AAPL', 's1'))?.state).toBe(ReadinessState.RESOLVED);
    expect(readinessRowMap(undefined).size).toBe(0);
  });
});

describe('useWatchlistReadiness', () => {
  const pairs = [
    { symbol: 'AAPL', strategyId: 's1' },
    { symbol: 'MSFT', strategyId: 's1' },
  ];
  function optionsFor(args: Parameters<typeof useWatchlistReadiness>[0]): Options {
    useWatchlistReadiness(args);
    return h.options!() as Options;
  }
  const interval = (rows: WatchlistReadinessRow[] | undefined) =>
    optionsFor(() => ({ watchlistId: 'w1', pageToken: '', pagePairs: pairs })).refetchInterval({
      state: { data: rows && { rows } },
    });

  it('polls while a drawn pair has no row yet, or is pending or unknown', () => {
    expect(interval(undefined)).toBe(WATCHLIST_READINESS_POLL_MS);
    expect(interval([row('AAPL', 's1', ReadinessState.RESOLVED)])).toBe(
      WATCHLIST_READINESS_POLL_MS,
    );
    expect(
      interval([
        row('AAPL', 's1', ReadinessState.RESOLVED),
        row('MSFT', 's1', ReadinessState.PENDING),
      ]),
    ).toBe(WATCHLIST_READINESS_POLL_MS);
  });

  it('stops once every drawn pair is resolved', () => {
    expect(
      interval([
        row('AAPL', 's1', ReadinessState.RESOLVED),
        row('MSFT', 's1', ReadinessState.RESOLVED),
      ]),
    ).toBe(false);
  });

  it('fetches a page with no drawn pair only when more pages remain', () => {
    const none = { watchlistId: 'w1', pageToken: 't', pagePairs: [] };
    expect(optionsFor(() => none).enabled).toBe(false);
    expect(optionsFor(() => ({ ...none, morePages: true })).enabled).toBe(true);
  });
});
