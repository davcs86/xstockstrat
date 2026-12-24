import { Reply, requestCookie } from '@/lib/server/http';
import {
  clearSessionCookies,
  setSessionCookies,
  rememberMeOptsFromRequest,
} from '@/lib/server/auth';
import { refreshSession } from '@/lib/server/identity';
import { recordAuthEvent, withBffMetrics } from '@/lib/server/bffMetrics';
import type { RequestHandler } from './$types';

async function postHandler(req: Request) {
  const refreshToken = requestCookie(req, 'refresh_token');
  if (!refreshToken) {
    recordAuthEvent('refresh_missing');
    return Reply.json({ error: 'Unauthorized' }, { status: 401 });
  }
  const result = await refreshSession(refreshToken);
  if (!result) {
    const response = Reply.json({ error: 'Unauthorized' }, { status: 401 });
    clearSessionCookies(response.cookies);
    return response;
  }
  const response = Reply.json({ ok: true });
  // Preserve extended-session persistence across the rotation (see auth.ts).
  setSessionCookies(
    response.cookies,
    result.accessToken,
    result.refreshToken,
    rememberMeOptsFromRequest(req),
  );
  return response;
}

export const _POST = withBffMetrics('auth', '/api/auth/refresh', postHandler);
export const POST: RequestHandler = ({ request }) => _POST(request);
