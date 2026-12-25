import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { createQuery } from '@tanstack/svelte-query';
import { analysisClient } from '@/lib/browserClients/analysisClient';

type GetAttributionResult = Awaited<ReturnType<typeof analysisClient.getAttribution>>;

/** Signal performance per source, scoped to the caller on the server; the window and the source are optional. */
export function useSignalAttribution(
  params: () => { start?: Date; end?: Date; sourceId?: string },
) {
  return createQuery<GetAttributionResult, Error>(() => {
    const { start, end, sourceId = '' } = params();
    return {
      queryKey: [
        'signal-attribution',
        start?.toISOString() ?? '',
        end?.toISOString() ?? '',
        sourceId,
      ],
      queryFn: () =>
        analysisClient.getAttribution({
          start: start ? timestampFromDate(start) : undefined,
          end: end ? timestampFromDate(end) : undefined,
          sourceId,
        }),
    };
  });
}
