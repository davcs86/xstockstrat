import { error } from '@sveltejs/kit';
import { restCall } from '@/lib/server/restCall';
import { _GET } from '../../../accounts/api/mcp-tools/+server';
import type { PageServerLoad } from './$types';

type JsonSchema = {
  properties?: Record<string, { type?: string; description?: string }>;
  required?: string[];
};
type AgentTool = { name: string; description: string; inputSchema?: JsonSchema };

export const load: PageServerLoad = async (event) => {
  const catalog = await restCall<{ tools?: AgentTool[]; reachable?: boolean }>(
    _GET,
    event,
    '/accounts/api/mcp-tools',
  );
  if (!catalog.ok) error(catalog.status, 'Failed to load MCP tools');
  return { tools: catalog.data.tools ?? [], reachable: catalog.data.reachable === true };
};
