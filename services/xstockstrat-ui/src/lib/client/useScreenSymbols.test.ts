import { describe, expect, it, vi } from 'vitest';
import { ScreenResultStatus } from '@xstockstrat/proto/analysis/v1/analysis_pb';

type Options = { enabled: boolean; refetchInterval: (query: unknown) => number | false };
const h = vi.hoisted(() => ({ options: undefined as (() => unknown) | undefined }));

vi.mock('@/lib/browserClients/analysisClient', () => ({ analysisClient: {} }));
vi.mock('@tanstack/svelte-query', () => ({
  createMutation: () => ({}),
  createQuery: (options: () => unknown) => {
    h.options = options;
    return {};
  },
}));

import { MAX_POLL_ATTEMPTS, POLL_INTERVAL_MS, useScreenSymbolsPoll } from './useScreenSymbols';

function options(args: Parameters<typeof useScreenSymbolsPoll>[0]): Options {
  useScreenSymbolsPoll(args);
  return h.options!() as Options;
}
const state = (statuses: ScreenResultStatus[] | undefined, attempts: number) => ({
  state: {
    data: statuses && { results: statuses.map((status) => ({ status })) },
    dataUpdateCount: attempts,
    errorUpdateCount: 0,
  },
});

describe('useScreenSymbolsPoll', () => {
  const poll = options(() => ({ req: { symbols: ['AAPL'] }, generation: 1, enabled: true }));

  it('asks again while a row still lacks data', () => {
    expect(poll.refetchInterval(state([ScreenResultStatus.INSUFFICIENT_DATA], 1))).toBe(
      POLL_INTERVAL_MS,
    );
  });

  it('stops when no row lacks data', () => {
    expect(poll.refetchInterval(state([ScreenResultStatus.OK], 1))).toBe(false);
  });

  it('stops at the attempt cap, failures counted', () => {
    const capped = state([ScreenResultStatus.INSUFFICIENT_DATA], MAX_POLL_ATTEMPTS - 1);
    capped.state.errorUpdateCount = 1;
    expect(poll.refetchInterval(capped)).toBe(false);
  });

  it('is off without a request, whatever `enabled` says', () => {
    expect(options(() => ({ req: null, generation: 1, enabled: true })).enabled).toBe(false);
  });
});
