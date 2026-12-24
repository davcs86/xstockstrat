import { editGate, type EditGate } from '@/lib/configEdit';
import { useCurrentUserId, useIsAdmin } from './useLiveStrategies';

/** The config editor's gate, from the session `/api/auth/me` reports. */
export function useConfigEditGate() {
  const admin = useIsAdmin();
  const me = useCurrentUserId();
  return {
    get gate(): EditGate {
      return editGate({ pending: admin.query.isPending, userId: me.data, isAdmin: admin.data });
    },
  };
}
