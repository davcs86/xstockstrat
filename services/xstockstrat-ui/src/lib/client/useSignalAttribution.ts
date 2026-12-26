import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createQuery } from '@tanstack/svelte-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';
import { toPbTradingMode, type AccountMode } from '@/lib/tradingMode';

type GetAttributionResult = Awaited<ReturnType<typeof analysisClient.getAttribution>>;

/** Signal performance per source in one mode, scoped to the caller on the server; asked once a mode is chosen. */
export function useSignalAttribution(
  params: () => { mode: AccountMode | null; start?: Date; end?: Date; sourceId?: string },
) {
  return createQuery<GetAttributionResult, Error>(() => {
    const { mode, start, end, sourceId = '' } = params();
    return {
      queryKey: [
        'signal-attribution',
        mode,
        start?.toISOString() ?? '',
        end?.toISOString() ?? '',
        sourceId,
      ],
      queryFn: () =>
        analysisClient.getAttribution({
          start: start ? timestampFromDate(start) : undefined,
          end: end ? timestampFromDate(end) : undefined,
          sourceId,
          tradingMode: toPbTradingMode(mode),
        }),
      enabled: mode !== null,
    };
  });
}
