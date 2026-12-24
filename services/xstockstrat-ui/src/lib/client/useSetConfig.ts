import { createMutation, useQueryClient } from '@tanstack/svelte-query';
import type { SetConfigResponse } from '@xstockstrat/proto/config/v1/config_pb';
import { configClient } from '@/lib/browserClients/configClient';

type SetConfigInput = Parameters<typeof configClient.setConfig>[0];

/** Writes one key, then reads again the list `useConfigKeys` holds for the same namespace, environment and user. */
export function useSetConfig(args: () => { namespace: string; env: string; user: string }) {
  const queryClient = useQueryClient();
  return createMutation<SetConfigResponse, Error, SetConfigInput>(() => ({
    mutationFn: (req) => configClient.setConfig(req),
    onSuccess: () => {
      const { namespace, env, user } = args();
      void queryClient.invalidateQueries({ queryKey: ['config-keys', namespace, env, user] });
    },
    meta: { errorHandled: true },
  }));
}
