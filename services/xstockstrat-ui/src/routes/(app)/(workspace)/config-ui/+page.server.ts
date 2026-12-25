import { redirect } from '@sveltejs/kit';
import { loadConfigView } from '@/lib/server/configScope';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = async ({ request, url }) => {
  if (!url.searchParams.get('env')) redirect(307, '/config-ui?env=staging');
  return { namespace: 'platform', ...(await loadConfigView(request, url)) };
};
