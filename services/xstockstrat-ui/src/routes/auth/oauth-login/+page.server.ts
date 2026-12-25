import { fail, redirect } from '@sveltejs/kit';
import { passwordSignIn } from '@/lib/server/passwordSignIn';
import { resolveAgentCallback } from '@/lib/server/oauthCallback';
import { _POST as signIn } from '../../api/auth/login/+server';
import type { Actions, PageServerLoad } from './$types';

// The agent's own callback, derived on the server from AGENT_PUBLIC_URL: agent_cb is compared, never followed.
function authorization(url: URL) {
  const agentCallback = resolveAgentCallback(
    url.searchParams.get('agent_cb'),
    process.env.AGENT_PUBLIC_URL,
  );
  const txn = url.searchParams.get('txn');
  const state = url.searchParams.get('state');
  return agentCallback && txn && state ? { agentCallback, txn, state } : null;
}

export const load: PageServerLoad = ({ url }) => ({ valid: authorization(url) !== null });

export const actions: Actions = {
  default: async (event) => {
    const asked = authorization(event.url);
    if (!asked) return fail(400, { invalid: true as const });
    const refused = await passwordSignIn(signIn, event, await event.request.formData());
    if (refused) return fail(refused.status, refused.data);
    // Only the signed txn and the state travel: the agent reads the person from the session cookie.
    const { agentCallback, txn, state } = asked;
    redirect(
      303,
      `${agentCallback}?txn=${encodeURIComponent(txn)}&state=${encodeURIComponent(state)}`,
      { external: [new URL(agentCallback).origin] },
    );
  },
};
