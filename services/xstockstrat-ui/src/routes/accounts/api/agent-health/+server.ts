import { Reply } from '@/lib/server/http';
import { getSessionFromRequest } from '@/lib/server/auth';
import { withBffMetrics } from '@/lib/server/bffMetrics';
import type { RequestHandler } from './$types';

// GET /accounts/api/agent-health — server-side probe of the MCP agent's OAuth discovery endpoint.
// Returns only reachability/status, never the payload; any fetch failure returns { reachable: false } (HTTP 200).
async function getHandler(req: Request) {
  const claims = await getSessionFromRequest(req);
  if (!claims) return Reply.json({ error: 'Unauthorized' }, { status: 401 });

  const base = process.env.AGENT_PUBLIC_URL;
  if (!base) return Reply.json({ reachable: false });

  try {
    const res = await fetch(`${base}/.well-known/oauth-protected-resource`, { cache: 'no-store' });
    return Reply.json({ reachable: res.ok, status: res.status });
  } catch {
    return Reply.json({ reachable: false });
  }
}

export const _GET = withBffMetrics('accounts', '/accounts/api/agent-health', getHandler);
export const GET: RequestHandler = ({ request }) => _GET(request);
