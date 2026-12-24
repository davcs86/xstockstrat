import { Reply } from '@/lib/server/http';
import { loadAuthMode } from '@/lib/server/oidcConfig';
import type { RequestHandler } from './$types';

// AGENT_PUBLIC_URL is a runtime env, read per request — never prerender this route.

// RFC 8414 Authorization Server Metadata: the well-known path-insertion form hits this UI's `/`
// catch-all, not the agent — keep in sync with the agent's app/oauth_metadata.py.
// In oidc the issuer is the authorization server, so this document must not exist.
export async function _GET() {
  if ((await loadAuthMode()) === 'oidc') return new Reply(null, { status: 404 });
  const agent = process.env.AGENT_PUBLIC_URL ?? '';
  return Reply.json({
    issuer: agent,
    authorization_endpoint: `${agent}/oauth/authorize`,
    token_endpoint: `${agent}/oauth/token`,
    registration_endpoint: `${agent}/oauth/register`,
    code_challenge_methods_supported: ['S256'],
    response_types_supported: ['code'],
    grant_types_supported: ['authorization_code', 'refresh_token'],
  });
}

export const GET: RequestHandler = () => _GET();
