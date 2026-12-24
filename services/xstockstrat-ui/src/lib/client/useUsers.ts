import { createQuery } from '@tanstack/svelte-query';
import { configUiIdentityClient } from '@/lib/browserClients/configUiIdentityClient';

export const USERS_KEY = ['config-ui-users'];

/** Every user, for an admin: the BFF refuses anyone else. */
export function useUsers(enabled: () => boolean = () => true) {
  return createQuery(() => ({
    queryKey: USERS_KEY,
    enabled: enabled(),
    queryFn: () => configUiIdentityClient.listUsers({}),
  }));
}
