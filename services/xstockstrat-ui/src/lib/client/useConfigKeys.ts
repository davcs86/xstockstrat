import { createQuery } from '@tanstack/svelte-query';
import { Environment } from '@xstockstrat/proto/common/v1/common_pb';
import { configClient } from '@/lib/browserClients/configClient';

export function envToProto(e: string): Environment {
  return e === 'production' ? Environment.PRODUCTION : Environment.STAGING;
}

/** One namespace's keys in one environment; `user` empty reads the global values. */
export function useConfigKeys(args: () => { namespace: string; env: string; user: string }) {
  return createQuery(() => {
    const { namespace, env, user } = args();
    return {
      queryKey: ['config-keys', namespace, env, user],
      queryFn: () =>
        configClient.listKeys({ namespace, environment: envToProto(env), userId: user }),
    };
  });
}
