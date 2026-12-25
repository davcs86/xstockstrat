import { loadConfigView } from '@/lib/server/configScope';
import type { PageServerLoad } from './$types';

// In a sheet `page.params` and `page.url` are the list's, so the key and the scope it writes come from here.
export const load: PageServerLoad = async ({ params, request, url }) => ({
  namespace: params.namespace,
  key: params.key,
  ...(await loadConfigView(request, url)),
});
