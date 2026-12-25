import { Reply } from '@/lib/server/http';
import { ConnectError, Code } from '@connectrpc/connect';
import { identityClient } from '@/lib/server/connectClients';
import { serverLog } from '@/lib/server/serverLog';
import { recordAuthEvent, withBffMetrics } from '@/lib/server/bffMetrics';
import { setSessionCookies, REMEMBER_ME_MAX_AGE_SECONDS } from '@/lib/server/auth';
import type { RequestHandler } from './$types';

async function postHandler(req: Request) {
  const body = await req.json().catch(() => ({}));
  if (!body.email || !body.password) {
    recordAuthEvent('login_invalid_request');
    return Reply.json({ error: 'email and password are required' }, { status: 400 });
  }
  try {
    const data = await identityClient.authenticateUser({
      email: body.email,
      password: body.password,
    });
    const response = Reply.json({ ok: true });
    // Extended session ("Remember me"): persistent cookies when opted in, else session cookies.
    setSessionCookies(
      response.cookies,
      data.accessToken,
      data.refreshToken,
      body.rememberMe ? { maxAge: REMEMBER_ME_MAX_AGE_SECONDS } : undefined,
    );
    recordAuthEvent('login_ok');
    return response;
  } catch (err) {
    // Connect code only — never the email or password.
    const code = ConnectError.from(err).code;
    // Identity refuses password login in auth.mode oidc (D-106).
    if (code === Code.PermissionDenied) {
      recordAuthEvent('login_disabled');
      return Reply.json({ error: 'login_disabled' }, { status: 403 });
    }
    if (code === Code.Unauthenticated) {
      recordAuthEvent('login_failed');
      serverLog.warn('[login] credentials rejected', { code: Code[code] });
      return Reply.json({ error: 'Invalid credentials' }, { status: 401 });
    }
    recordAuthEvent('login_error');
    // Service unavailable — don't leak internal error detail to the browser.
    serverLog.error('[login] identity service error', { code: Code[code] });
    return Reply.json(
      { error: 'Authentication service unavailable. Please try again.' },
      { status: 503 },
    );
  }
}

export const _POST = withBffMetrics('auth', '/api/auth/login', postHandler);
export const POST: RequestHandler = ({ request }) => _POST(request);
