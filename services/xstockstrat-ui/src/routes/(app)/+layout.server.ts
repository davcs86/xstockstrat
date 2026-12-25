import { readTheme } from '@hom3lab/tenant-kit-ui';
import { hasAdminScope } from '@/lib/server/auth';
import type { LayoutServerLoad } from './$types';

// The session handle has already turned away a request without a session.
export const load: LayoutServerLoad = ({ locals, request }) => ({
  // Presentation only: the BFF checks the admin scope on every call.
  isAdmin: hasAdminScope(locals.session?.roles ?? []),
  theme: readTheme(request.headers.get('cookie') ?? ''),
});
