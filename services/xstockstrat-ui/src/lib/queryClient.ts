import { MutationCache, QueryClient } from '@tanstack/query-core';
import { errMessage } from '@/lib/errMessage';
import { reportMutationError, shouldReportMutationError } from '@/lib/mutationErrorStore';

/** One per browser session, made inside the app layout: a module singleton would share a cache between requests. */
export function createQueryClient(): QueryClient {
  return new QueryClient({
    mutationCache: new MutationCache({
      onError: (error, _vars, _ctx, mutation) => {
        if (shouldReportMutationError(mutation.options.meta))
          reportMutationError(errMessage(error));
      },
    }),
    defaultOptions: {
      queries: { staleTime: 5_000, retry: 1 },
    },
  });
}
