import { describe, it, expect, vi } from 'vitest';
import { Timeframe } from '@xstockstrat/proto/common/v1/common_pb';

// svelte-query is mocked so the function's body runs plainly and hands over the queryFn it builds.
const h = vi.hoisted(() => ({
  batchGetBars: vi.fn().mockResolvedValue({ results: [] }),
  captured: undefined as (() => Promise<unknown>) | undefined,
}));

vi.mock('@/lib/browserClients/insightsMarketDataClient', () => ({
  insightsMarketDataClient: { batchGetBars: h.batchGetBars },
}));

vi.mock('@tanstack/svelte-query', () => ({
  createQuery: (opts: () => { queryFn: () => Promise<unknown> }) => {
    h.captured = opts().queryFn;
    return {};
  },
}));

import { useOhlcBars } from './useOhlcBars';

describe('useOhlcBars — BatchGetBars request payload (feature 322)', () => {
  it('sends the deprecated string and the Timeframe enum in one sorted batch', async () => {
    useOhlcBars(() => ['MSFT', 'AAPL']);
    await h.captured!();
    expect(h.batchGetBars).toHaveBeenCalledTimes(1);
    expect(h.batchGetBars).toHaveBeenCalledWith(
      expect.objectContaining({
        symbols: ['AAPL', 'MSFT'],
        timeframe: '1d',
        timeframeEnum: Timeframe.TIMEFRAME_1DAY,
      }),
    );
  });
});
