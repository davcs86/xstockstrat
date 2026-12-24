import { describe, expect, it, vi } from 'vitest';
import { BackfillStatus } from '@xstockstrat/proto/ingest/v1/ingest_pb';

type Options = { enabled: boolean; refetchInterval: (query: unknown) => number | false };
const h = vi.hoisted(() => ({ options: undefined as (() => unknown) | undefined }));

vi.mock('@/lib/browserClients/insightsIngestClient', () => ({ insightsIngestClient: {} }));
vi.mock('@/lib/browserClients/insightsMarketDataClient', () => ({ insightsMarketDataClient: {} }));
vi.mock('@/lib/browserClients/analysisClient', () => ({ analysisClient: {} }));
vi.mock('@tanstack/svelte-query', () => ({
  createMutation: () => ({}),
  createQuery: (options: () => unknown) => {
    h.options = options;
    return {};
  },
  useQueryClient: () => ({}),
}));

import { useBackfillStatus } from './useBackfills';

function options(jobId: string | undefined): Options {
  useBackfillStatus(() => jobId);
  return h.options!() as Options;
}
const interval = (status: BackfillStatus | undefined) =>
  options('job-1').refetchInterval({
    state: { data: status === undefined ? undefined : { status } },
  });

describe('useBackfillStatus', () => {
  it('polls a job that can still change, and one not read yet', () => {
    expect(interval(undefined)).toBe(4000);
    expect(interval(BackfillStatus.RUNNING)).toBe(4000);
  });

  it.each([
    BackfillStatus.COMPLETED,
    BackfillStatus.FAILED,
    BackfillStatus.PARTIAL,
    BackfillStatus.CANCELED,
  ])('stops at the final state %s', (status) => {
    expect(interval(status)).toBe(false);
  });

  it('reads nothing without a job', () => {
    expect(options(undefined).enabled).toBe(false);
  });
});
