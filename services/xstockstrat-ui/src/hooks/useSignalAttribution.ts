import { useQuery } from '@tanstack/react-query';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { analysisClient } from '@/lib/browserClients/analysisClient';
import { toPbTradingMode, type AccountMode } from '@/lib/tradingMode';

/**
 * Per-source signal-performance attribution. Read-only GetAttribution query, owner-scoped
 * server-side from the x-user-id header. Optional [start, end] window and a source_id filter.
 * The server requires a mode, so nothing is sent until one is selected.
 */
type GetAttributionResult = Awaited<ReturnType<typeof analysisClient.getAttribution>>;

export function useSignalAttribution(params: {
  mode: AccountMode | null;
  start?: Date;
  end?: Date;
  sourceId?: string;
}) {
  const { mode, start, end, sourceId = '' } = params;
  return useQuery<GetAttributionResult, Error>({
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
  });
}
