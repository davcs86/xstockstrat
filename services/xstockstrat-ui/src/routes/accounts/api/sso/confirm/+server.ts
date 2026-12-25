import { Reply, requestCookie } from '@/lib/server/http';
import { Code, ConnectError } from '@connectrpc/connect';
import { getSessionFromRequest } from '@/lib/server/auth';
import { recordAuthEvent, withBffMetrics } from '@/lib/server/bffMetrics';
import { identityClient } from '@/lib/server/connectClients';
import { AUTH_CONFIG_TIMEOUT_MS } from '@/lib/deadlines';
import { loadAuthMode } from '@/lib/server/oidcConfig';
import { restBackendHeaders } from '@/lib/server/restBackendHeaders';
import { isSameOrigin } from '@/lib/server/sameOrigin';
import { linkRefusalCode, type LinkErrorCode } from '@/lib/server/ssoErrors';
import {
  clearSsoLink,
  openSsoLink,
  sessionHashMatches,
  SSO_LINK_COOKIE,
} from '@/lib/server/ssoTxn';
import type { RequestHandler } from './$types';

// A refusal is never 401: apiFetch would retry it after a refresh (authRedirect.ts).
function refuse(code: LinkErrorCode, status: number, clearLink: boolean): Reply {
  recordAuthEvent('sso_link_failed', code);
  const res = Reply.json({ error: code }, { status });
  if (clearLink) clearSsoLink(res.cookies);
  return res;
}

// POST /accounts/api/sso/confirm {linkId, password}. Never log the password.
async function postHandler(req: Request) {
  const claims = await getSessionFromRequest(req);
  if (!claims) return Reply.json({ error: 'unauthorized' }, { status: 401 });
  const mode = await loadAuthMode();
  if (mode === 'error') return refuse('failed', 503, false);
  if (mode !== 'both') return Reply.json({ error: 'not_found' }, { status: 404 });
  if (!isSameOrigin(req, 'required')) return refuse('failed', 403, false);

  const body = await req.json().catch(() => ({}));
  const sealed = requestCookie(req, SSO_LINK_COOKIE);
  const link = sealed ? await openSsoLink(sealed) : null;
  if (
    !link ||
    link.user_id !== claims.user_id ||
    link.link_id !== body?.linkId ||
    !sessionHashMatches(link.session_hash, requestCookie(req, 'refresh_token'))
  ) {
    return refuse('failed', 400, true);
  }
  const password = typeof body.password === 'string' ? body.password : '';
  if (password === '') return refuse('invalid_credentials', 400, false);

  try {
    await identityClient.linkExternalIdentity(
      { userId: claims.user_id, issuer: link.iss, subject: link.sub, password },
      {
        headers: restBackendHeaders(req, claims.user_id, claims.roles),
        timeoutMs: AUTH_CONFIG_TIMEOUT_MS,
      },
    );
  } catch (err) {
    const ce = ConnectError.from(err);
    const code = ce.code === Code.FailedPrecondition ? linkRefusalCode(ce.rawMessage) : null;
    if (code === null) return refuse('failed', 503, false);
    // invalid_credentials keeps the link for a retry; the edge zone bounds guesses (P-5).
    return refuse(code, 400, code !== 'invalid_credentials');
  }
  const res = Reply.json({ ok: true });
  clearSsoLink(res.cookies);
  return res;
}

export const _POST = withBffMetrics('accounts', '/accounts/api/sso/confirm', postHandler);
export const POST: RequestHandler = ({ request }) => _POST(request);
