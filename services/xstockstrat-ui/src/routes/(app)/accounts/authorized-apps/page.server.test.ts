// C-12: one-off handler answers; the pages' fixtures are the e2e mock backend's.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { isHttpError, type ActionFailure } from '@sveltejs/kit';

const listApps = vi.fn<(req: Request) => Promise<Response>>();
const revokeApp = vi.fn<(req: Request) => Promise<Response>>();
vi.mock('../../../accounts/api/authorized-apps/+server', () => ({
  _GET: (req: Request) => listApps(req),
  _POST: (req: Request) => revokeApp(req),
}));
const agentHealth = vi.fn<(req: Request) => Promise<Response>>();
vi.mock('../../../accounts/api/agent-health/+server', () => ({
  _GET: (req: Request) => agentHealth(req),
}));
const loadAuthMode = vi.fn();
const loadOidcConfig = vi.fn();
vi.mock('@/lib/server/oidcConfig', () => ({
  loadAuthMode: () => loadAuthMode(),
  loadOidcConfig: () => loadOidcConfig(),
}));

import { AGENT_PROBE_TIMEOUT_MS } from '@/lib/deadlines';
import { actions, load } from './+page.server';

const URL_ = 'http://localhost/accounts/authorized-apps';
const APP = { clientId: 'c-1', clientName: 'Claude.ai', authorizedAt: null, lastUsedAt: null };
const CLIENT_IDS = { claude: 'a', claudeReadonly: '', claudeCode: 'b', claudeCodeReadonly: '' };

const loadEvent = () => ({ url: new URL(URL_), request: new Request(URL_) }) as never;
function post(fields: Record<string, string>) {
  const body = new FormData();
  for (const [name, value] of Object.entries(fields)) body.set(name, value);
  return { url: new URL(URL_), request: new Request(URL_, { method: 'POST', body }) } as never;
}
type Failure = ActionFailure<{ message: string; confirm?: object }>;

beforeEach(() => {
  vi.resetAllMocks();
  loadAuthMode.mockResolvedValue('local');
  // A fresh answer each time: a Response is read once.
  listApps.mockImplementation(async () => Response.json({ apps: [APP] }));
  agentHealth.mockImplementation(async () => Response.json({ reachable: true, status: 200 }));
});
afterEach(() => vi.useRealTimers());

describe('authorized-apps load', () => {
  it('gives the apps and a reachable agent', async () => {
    expect(await load(loadEvent())).toEqual({ sso: null, apps: [APP], reachable: true });
  });

  it('reads an agent that answers "not reachable", or fails, as unreachable', async () => {
    agentHealth.mockResolvedValueOnce(Response.json({ reachable: false }));
    expect(await load(loadEvent())).toMatchObject({ reachable: false });
    agentHealth.mockRejectedValueOnce(new Error('boom'));
    expect(await load(loadEvent())).toMatchObject({ apps: [APP], reachable: false });
  });

  it('does not wait for a silent agent longer than the probe deadline', async () => {
    vi.useFakeTimers();
    agentHealth.mockReturnValue(new Promise<Response>(() => {}));
    const loading = load(loadEvent());
    await vi.advanceTimersByTimeAsync(AGENT_PROBE_TIMEOUT_MS);
    expect(await loading).toEqual({ sso: null, apps: [APP], reachable: false });
  });

  it('answers the list’s own failure status', async () => {
    listApps.mockResolvedValue(Response.json({ error: 'down' }, { status: 503 }));
    const thrown = await Promise.resolve(load(loadEvent())).catch((e: unknown) => e);
    expect(isHttpError(thrown, 503)).toBe(true);
  });

  it('in oidc reads no app and no agent, and gives the issuer and the client ids', async () => {
    loadAuthMode.mockResolvedValue('oidc');
    loadOidcConfig.mockResolvedValue({
      issuer: 'https://auth.example.test',
      mcpClientIds: CLIENT_IDS,
    });
    expect(await load(loadEvent())).toMatchObject({
      sso: { issuerUrl: 'https://auth.example.test', clientIds: CLIENT_IDS },
    });
    expect(listApps).not.toHaveBeenCalled();
    expect(agentHealth).not.toHaveBeenCalled();
  });

  it('in oidc gives no issuer link for an invalid issuer or an unreadable config', async () => {
    loadAuthMode.mockResolvedValue('oidc');
    loadOidcConfig.mockResolvedValueOnce({
      issuer: 'http://auth.example.test',
      mcpClientIds: CLIENT_IDS,
    });
    expect(await load(loadEvent())).toMatchObject({
      sso: { issuerUrl: null, clientIds: CLIENT_IDS },
    });
    loadOidcConfig.mockResolvedValueOnce('error');
    expect(await load(loadEvent())).toMatchObject({
      sso: {
        issuerUrl: null,
        clientIds: { claude: '', claudeReadonly: '', claudeCode: '', claudeCodeReadonly: '' },
      },
    });
  });
});

describe('revoke action', () => {
  const FIELDS = { clientId: 'c-1', clientName: 'Claude.ai' };

  it('asks first: a post without confirmed revokes nothing and names the app', async () => {
    expect(await actions.revoke(post(FIELDS))).toEqual({ confirm: FIELDS });
    expect(revokeApp).not.toHaveBeenCalled();
  });

  it('confirmed, revokes that client through the REST handler and names what was disconnected', async () => {
    revokeApp.mockResolvedValue(Response.json({ success: true }));
    expect(await actions.revoke(post({ ...FIELDS, confirmed: 'yes' }))).toEqual({
      revoked: 'Claude.ai',
    });
    const sent = revokeApp.mock.calls[0][0];
    expect(sent.method).toBe('POST');
    expect(await sent.json()).toEqual({ action: 'revoke', clientId: 'c-1' });
  });

  it('refuses a post that names no app', async () => {
    const result = (await actions.revoke(post({ confirmed: 'yes' }))) as Failure;
    expect(result.status).toBe(400);
    expect(revokeApp).not.toHaveBeenCalled();
  });

  it('tells a refusal in the service’s words and a server failure in the kit’s, and keeps the question', async () => {
    revokeApp.mockResolvedValueOnce(Response.json({ error: 'app not found' }, { status: 404 }));
    const refused = (await actions.revoke(post({ ...FIELDS, confirmed: 'yes' }))) as Failure;
    expect(refused.status).toBe(404);
    expect(refused.data).toEqual({ message: 'app not found', confirm: FIELDS });

    revokeApp.mockResolvedValueOnce(Response.json({ error: 'pg: down' }, { status: 500 }));
    const failed = (await actions.revoke(post({ ...FIELDS, confirmed: 'yes' }))) as Failure;
    expect(failed.status).toBe(500);
    expect(failed.data.message).toBe('Something went wrong on our side. Try again in a moment.');
  });
});
