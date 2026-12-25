import { Reply } from '@/lib/server/http';
import { getSessionFromRequest } from '@/lib/server/auth';
import { withBffMetrics } from '@/lib/server/bffMetrics';
import { agentClient } from '@/lib/server/connectClients';
import { restBackendHeaders } from '@/lib/server/restBackendHeaders';
import type { RequestHandler } from './$types';

// GET /accounts/api/mcp-tools — the catalog comes from the agent's internal RPC (AGENT_ENDPOINT);
// unset or any failure answers { tools: [], reachable: false } (HTTP 200); never AGENT_PUBLIC_URL.
async function getHandler(req: Request) {
  const claims = await getSessionFromRequest(req);
  if (!claims) return Reply.json({ error: 'Unauthorized' }, { status: 401 });

  if (!agentClient) return Reply.json({ tools: [], reachable: false });

  try {
    const data = await agentClient.listTools(
      {},
      { headers: restBackendHeaders(req, claims.user_id, claims.roles) },
    );
    const tools = data.tools.map((t) => ({
      name: t.name,
      description: t.description,
      inputSchema: t.inputSchema ?? {},
    }));
    return Reply.json({ tools, reachable: true });
  } catch {
    return Reply.json({ tools: [], reachable: false });
  }
}

export const _GET = withBffMetrics('accounts', '/accounts/api/mcp-tools', getHandler);
export const GET: RequestHandler = ({ request }) => _GET(request);
