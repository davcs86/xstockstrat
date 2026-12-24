import { error, fail } from '@sveltejs/kit';
import { SENTENCES } from '@hom3lab/tenant-kit-ui';
import { AGENT_PROBE_TIMEOUT_MS, raceDeadline } from '@/lib/deadlines';
import { loadAuthMode, loadOidcConfig } from '@/lib/server/oidcConfig';
import { isValidIssuer } from '@/lib/server/oidcIssuer';
import { restCall } from '@/lib/server/restCall';
import { _GET as agentHealth } from '../../../accounts/api/agent-health/+server';
import { _GET, _POST } from '../../../accounts/api/authorized-apps/+server';
import type { Actions, PageServerLoad } from './$types';

type AuthorizedApp = {
  clientId: string;
  clientName: string;
  authorizedAt: string | null;
  lastUsedAt: string | null;
};

const API = '/accounts/api/authorized-apps';
const NO_CLIENT_IDS = { claude: '', claudeReadonly: '', claudeCode: '', claudeCodeReadonly: '' };

export const load: PageServerLoad = async (event) => {
  // In oidc the issuer owns the connected-app grants, so there is no list to show (authelia-sso @AC-34, @AC-48).
  if ((await loadAuthMode()) === 'oidc') {
    const cfg = await loadOidcConfig();
    const sso =
      cfg === 'error'
        ? { issuerUrl: null, clientIds: NO_CLIENT_IDS }
        : { issuerUrl: isValidIssuer(cfg.issuer) ? cfg.issuer : null, clientIds: cfg.mcpClientIds };
    return { sso, apps: [] as AuthorizedApp[], reachable: false };
  }
  const [apps, health] = await Promise.all([
    restCall<{ apps?: AuthorizedApp[] }>(_GET, event, API),
    raceDeadline(
      restCall<{ reachable?: boolean }>(agentHealth, event, '/accounts/api/agent-health'),
      AGENT_PROBE_TIMEOUT_MS,
    ).catch(() => null),
  ]);
  if (!apps.ok) error(apps.status, 'Failed to load authorized apps');
  return { sso: null, apps: apps.data.apps ?? [], reachable: health?.data.reachable === true };
};

const text = (form: FormData, name: string) => {
  const value = form.get(name);
  return typeof value === 'string' ? value : '';
};

export const actions: Actions = {
  // Disconnecting cannot be undone, so it is confirmed first: with JavaScript in a dialog, which posts
  // confirmed=yes; without it, a post without confirmed comes back asking, naming the app.
  revoke: async (event) => {
    const form = await event.request.formData();
    const clientId = text(form, 'clientId');
    if (!clientId) return fail(400, { message: 'No app was chosen', confirm: undefined });
    const confirm = { clientId, clientName: text(form, 'clientName') || clientId };
    if (form.get('confirmed') !== 'yes') return { confirm };
    const revoked = await restCall<{ error?: string }>(_POST, event, API, {
      method: 'POST',
      json: { action: 'revoke', clientId },
    });
    if (!revoked.ok) {
      // A refusal has the service's own words; anything else is told by the kit's fixed ones.
      const message =
        revoked.status < 500
          ? (revoked.data.error ?? 'Failed to disconnect')
          : SENTENCES.serverError;
      return fail(revoked.status, { message, confirm });
    }
    return { revoked: confirm.clientName };
  },
};
