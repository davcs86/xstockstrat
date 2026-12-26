// C-12: the signed request comes from e2e/helpers/auth.ts (signOauthTxn); its overrides are scenario one-offs.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { isHttpError } from '@sveltejs/kit';

const loadAuthMode = vi.fn();
vi.mock('@/lib/server/oidcConfig', () => ({ loadAuthMode: () => loadAuthMode() }));

import { signOauthTxn, TEST_JWT_SECRET } from '../../../../e2e/helpers/auth';
import { load } from './+page.server';

const AGENT = 'https://xstockstrat.example.test/agent';

const run = async (txn: string | null) => {
  const url = new URL('http://localhost/auth/oauth-approve');
  if (txn !== null) url.searchParams.set('txn', txn);
  return await load({ url } as never);
};

beforeEach(() => {
  vi.stubEnv('JWT_SECRET', TEST_JWT_SECRET);
  vi.stubEnv('AGENT_PUBLIC_URL', AGENT);
  loadAuthMode.mockResolvedValue('local');
});
afterEach(() => vi.unstubAllEnvs());

describe('/auth/oauth-approve load', () => {
  it.each(['local', 'both', 'error'])('names the application in mode %s', async (mode) => {
    loadAuthMode.mockResolvedValue(mode);
    const txn = signOauthTxn();
    expect(await run(txn)).toEqual({
      status: 'ok',
      clientName: 'Example App',
      redirectHost: 'app.example',
      txn,
      approveUrl: `${AGENT}/oauth/approve`,
    });
  });

  it('answers 404 in oidc', async () => {
    loadAuthMode.mockResolvedValue('oidc');
    const thrown = await run(signOauthTxn()).then(
      () => null,
      (e: unknown) => e,
    );
    expect(isHttpError(thrown, 404)).toBe(true);
  });

  it('@AC-5 an expired request carries nothing to post', async () => {
    const now = Math.floor(Date.now() / 1000);
    expect(await run(signOauthTxn({ exp: now - 1 }))).toEqual({ status: 'expired' });
  });

  it.each([null, '', `${signOauthTxn().slice(0, -1)}x`, signOauthTxn({}, 'another-secret')])(
    'reads %s as invalid',
    async (txn) => {
      expect(await run(txn)).toEqual({ status: 'invalid' });
    },
  );

  it('is unavailable when the agent address is unset, for a readable request only', async () => {
    vi.stubEnv('AGENT_PUBLIC_URL', '');
    expect(await run(signOauthTxn())).toEqual({ status: 'unavailable' });
    expect(await run('nodot')).toEqual({ status: 'invalid' });
  });
});
