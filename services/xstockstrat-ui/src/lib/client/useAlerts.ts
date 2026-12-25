import { createMutation, createQuery, useQueryClient } from '@tanstack/svelte-query';
import { notifyClient } from '@/lib/browserClients/notifyClient';
import { ALERTS_QUERY_KEY, invalidateAlertReadModels } from '@/lib/alertShared';

/** The inbox: the person's stored alerts with their read state and the server's unread count. */
export function useAlertList() {
  return createQuery(() => ({
    queryKey: [...ALERTS_QUERY_KEY, 'list'],
    queryFn: () => notifyClient.listAlerts({}),
  }));
}

/** Marks alerts read, then reads every alert read model again, so the shell's bell is right. */
export function useMarkAlertRead() {
  const queryClient = useQueryClient();
  return createMutation(() => ({
    mutationFn: (alertIds: string[]) => notifyClient.markAlertRead({ alertIds }),
    // The caller tells its own failure, or keeps it silent on purpose (opening an alert).
    meta: { errorHandled: true },
    onSuccess: () => void invalidateAlertReadModels(queryClient),
  }));
}
