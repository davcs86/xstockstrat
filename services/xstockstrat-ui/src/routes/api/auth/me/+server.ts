import { Reply } from '@/lib/server/http';
import { getSessionFromRequest } from '@/lib/server/auth';
import type { RequestHandler } from './$types';

// Exposes only a non-sensitive admin flag derived from the httpOnly session cookie,
// so client components (e.g. the Live Strategies toggle) can gate admin-only UI.
export async function _GET(req: Request) {
  const claims = await getSessionFromRequest(req);
  if (!claims) {
    return Reply.json({ isAdmin: false }, { status: 401 });
  }
  return Reply.json({
    userId: claims.user_id,
    isAdmin: claims.roles?.includes('admin') ?? false,
  });
}

export const GET: RequestHandler = ({ request }) => _GET(request);
