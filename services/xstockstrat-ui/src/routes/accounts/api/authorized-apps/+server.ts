import { Reply } from '@/lib/server/http';
import { withBffMetrics } from '@/lib/server/bffMetrics';
import { ConnectError } from '@connectrpc/connect';
import { identityClient, connectCodeToHttp } from '@/lib/server/connectClients';
import { getSessionFromRequest } from '@/lib/server/auth';
import { restBackendHeaders } from '@/lib/server/restBackendHeaders';
import type { RequestHandler } from './$types';

function tsToISO(ts?: { seconds: bigint; nanos: number }): string | null {
  if (!ts) return null;
  return new Date(Number(ts.seconds) * 1000 + Math.floor(ts.nanos / 1e6)).toISOString();
}

// GET /accounts/api/authorized-apps — the calling user's OAuth-authorized apps.
async function getHandler(req: Request) {
  const claims = await getSessionFromRequest(req);
  if (!claims) return Reply.json({ error: 'Unauthorized' }, { status: 401 });
  try {
    const headers = restBackendHeaders(req, claims.user_id, claims.roles);
    const data = await identityClient.listAuthorizedApps({ userId: claims.user_id }, { headers });
    // Return only the non-sensitive AuthorizedApp metadata — never tokens/secrets.
    return Reply.json({
      apps: data.apps.map((a) => ({
        clientId: a.clientId,
        clientName: a.clientName,
        authorizedAt: tsToISO(a.authorizedAt),
        lastUsedAt: tsToISO(a.lastUsedAt),
        redirectUris: a.redirectUris,
      })),
    });
  } catch (err) {
    const ce = ConnectError.from(err);
    return Reply.json(
      { error: ce.rawMessage || 'Failed to list authorized apps' },
      { status: connectCodeToHttp(ce.code) },
    );
  }
}

// POST /accounts/api/authorized-apps — revoke one app: body { action: 'revoke', clientId }.
async function postHandler(req: Request) {
  const claims = await getSessionFromRequest(req);
  if (!claims) return Reply.json({ error: 'Unauthorized' }, { status: 401 });
  const body = await req.json().catch(() => ({}));
  const clientId: string = body.clientId ?? '';
  if (!clientId) return Reply.json({ error: 'clientId required' }, { status: 400 });
  try {
    const headers = restBackendHeaders(req, claims.user_id, claims.roles);
    const data = await identityClient.revokeAuthorizedApp(
      { userId: claims.user_id, clientId },
      { headers },
    );
    return Reply.json({ success: data.success });
  } catch (err) {
    const ce = ConnectError.from(err);
    return Reply.json(
      { error: ce.rawMessage || 'Failed to revoke authorized app' },
      { status: connectCodeToHttp(ce.code) },
    );
  }
}

export const _GET = withBffMetrics('accounts', '/accounts/api/authorized-apps', getHandler);
export const GET: RequestHandler = ({ request }) => _GET(request);

export const _POST = withBffMetrics('accounts', '/accounts/api/authorized-apps', postHandler);
export const POST: RequestHandler = ({ request }) => _POST(request);
