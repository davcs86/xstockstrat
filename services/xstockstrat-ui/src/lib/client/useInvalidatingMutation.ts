import { createMutation, useQueryClient, type QueryKey } from '@tanstack/svelte-query';

/**
 * The one shape of "call a BFF RPC, then read some query keys again" (DRY guard rail). `meta.errorHandled`
 * says the caller tells its own failure, so the shell's fallback toast stays quiet; `mutationKey` lets another
 * component see the write in flight.
 */
export function useInvalidatingMutation<TInput, TResult>(
  mutationFn: (input: TInput) => Promise<TResult>,
  invalidateKeys: QueryKey[] | ((input: TInput, result: TResult) => QueryKey[]),
  options?: { mutationKey?: QueryKey; meta?: Record<string, unknown> },
) {
  const queryClient = useQueryClient();
  return createMutation<TResult, Error, TInput>(() => ({
    mutationFn,
    mutationKey: options?.mutationKey,
    meta: options?.meta,
    onSuccess: (result, input) => {
      const keys =
        typeof invalidateKeys === 'function' ? invalidateKeys(input, result) : invalidateKeys;
      for (const queryKey of keys) void queryClient.invalidateQueries({ queryKey });
    },
  }));
}
