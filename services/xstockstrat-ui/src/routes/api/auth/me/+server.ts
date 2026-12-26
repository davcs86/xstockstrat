import { Reply } from '@/lib/server/http';
import { getSessionFromRequest, hasTradingScope } from '@/lib/server/auth';
import type { RequestHandler } from './$types';

// Exposes only non-sensitive flags derived from the httpOnly session cookie, so pages can gate
// admin-only and live-trading controls. Cues only: the services check the scope themselves.
export async function _GET(req: Request) {
  const claims = await getSessionFromRequest(req);
  if (!claims) {
    return Reply.json({ isAdmin: false, canTrade: false }, { status: 401 });
  }
  return Reply.json({
    userId: claims.user_id,
    isAdmin: claims.roles?.includes('admin') ?? false,
    canTrade: hasTradingScope(claims.roles ?? []),
  });
}

export const GET: RequestHandler = ({ request }) => _GET(request);
