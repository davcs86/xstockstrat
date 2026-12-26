import { error } from '@sveltejs/kit';
import { agentApproveUrl, readOauthTxn } from '@/lib/server/oauthApproval';
import { loadAuthMode } from '@/lib/server/oidcConfig';
import type { PageServerLoad } from './$types';

// Session-gated (not in PUBLIC_PREFIXES). The agent decides who approves from the cookie on the POST.
export const load: PageServerLoad = async ({ url }) => {
  if ((await loadAuthMode()) === 'oidc') error(404, 'Not found');
  const txn = url.searchParams.get('txn');
  const read = readOauthTxn(txn, Math.floor(Date.now() / 1000));
  if (read.status !== 'ok' || !txn)
    return { status: read.status === 'ok' ? 'invalid' : read.status };
  const approveUrl = agentApproveUrl(process.env.AGENT_PUBLIC_URL);
  if (!approveUrl) return { status: 'unavailable' as const };
  return {
    status: 'ok' as const,
    clientName: read.clientName,
    redirectHost: read.redirectHost,
    txn,
    approveUrl,
  };
};
