import { loadConfigView } from '@/lib/server/configScope';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ params, request, url }) => ({
  namespace: params.namespace,
  ...(await loadConfigView(request, url)),
});
