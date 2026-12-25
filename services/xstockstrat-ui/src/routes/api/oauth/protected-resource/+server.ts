import { Reply } from '@/lib/server/http';
import { MCP_SCOPES_SUPPORTED } from '@/lib/mcpScopes';
import { loadAgentIssuer, loadAuthMode } from '@/lib/server/oidcConfig';
import type { RequestHandler } from './$types';

// AGENT_PUBLIC_URL is a runtime env, read per request — never prerender this route.

// RFC 9728 Protected Resource Metadata: the well-known path-insertion form hits this UI's `/`
// catch-all — keep in sync with the agent's app/oauth_metadata.py.
// An unreadable mode keeps today's document (D-133); in oidc a bad agent issuer is retryable (D-136).
export async function _GET() {
  const agent = process.env.AGENT_PUBLIC_URL ?? '';
  if ((await loadAuthMode()) === 'oidc') {
    const agentIssuer = await loadAgentIssuer();
    if (agentIssuer === 'error' || !agentIssuer.valid) {
      return new Reply(null, { status: 503, headers: { 'Cache-Control': 'no-store' } });
    }
    return Reply.json({
      resource: agent,
      authorization_servers: [agentIssuer.issuer],
      scopes_supported: [...MCP_SCOPES_SUPPORTED],
    });
  }
  return Reply.json({
    resource: agent,
    authorization_servers: [agent],
  });
}

export const GET: RequestHandler = () => _GET();
