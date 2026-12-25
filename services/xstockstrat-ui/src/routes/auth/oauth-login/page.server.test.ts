// C-12: one-off sign-in answers; no domain object.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { isRedirect, type ActionFailure } from '@sveltejs/kit';

const signIn = vi.fn<(req: Request) => Promise<Response>>();
vi.mock('../../api/auth/login/+server', () => ({ _POST: (req: Request) => signIn(req) }));

import { setSessionCookies } from '@/lib/server/auth';
import { Reply, setCookieHeader, type CookieOptions } from '@/lib/server/http';
import { actions, load } from './+page.server';

const AGENT = 'https://agent.example.test/agent';
const CALLBACK = `${AGENT}/oauth/callback`;
const VALID = { username: 'alice@example.com', password: 'correct horse battery staple' };
const address = (agentCb: string, rest = '&txn=t%2B1&state=s%201') =>
  `http://localhost/auth/oauth-login?agent_cb=${encodeURIComponent(agentCb)}${rest}`;

type Failure = ActionFailure<{ invalid?: true; message?: string; username?: string }>;

async function authorize(url: string, fields: Record<string, string>) {
  const body = new FormData();
  for (const [name, value] of Object.entries(fields)) body.set(name, value);
  const set: string[] = [];
  const event = {
    url: new URL(url),
    request: new Request(url, { method: 'POST', body }),
    cookies: {
      set: (name: string, value: string, opts: CookieOptions) =>
        set.push(setCookieHeader(name, value, opts)),
    },
  } as never;
  try {
    return { result: (await actions.default(event)) as Failure, set };
  } catch (thrown) {
    if (!isRedirect(thrown)) throw thrown;
    return { redirect: { status: thrown.status, location: thrown.location }, set };
  }
}
const signedIn = () => {
  const reply = Reply.json({ ok: true });
  setSessionCookies(reply.cookies, 'access', 'refresh');
  return reply;
};

beforeEach(() => {
  signIn.mockReset();
  vi.stubEnv('AGENT_PUBLIC_URL', AGENT);
});
afterEach(() => vi.unstubAllEnvs());

describe('agent authorization step (feature 391 design §4.2)', () => {
  it('offers the form only for the agent’s own callback with a txn and a state', () => {
    const valid = (url: string) => load({ url: new URL(url) } as never);
    expect(valid(address(CALLBACK))).toEqual({ valid: true });
    expect(valid(address('https://attacker.example/cb'))).toEqual({ valid: false });
    expect(valid(address(CALLBACK, '&state=s'))).toEqual({ valid: false });
    expect(valid(address(CALLBACK, '&txn=t'))).toEqual({ valid: false });
  });

  it('signs in, sets the session cookies and redirects to the agent callback with txn and state only', async () => {
    signIn.mockResolvedValue(signedIn());
    const out = await authorize(address(CALLBACK), VALID);
    expect(out.redirect).toEqual({ status: 303, location: `${CALLBACK}?txn=t%2B1&state=s%201` });
    expect(out.set.some((cookie) => cookie.startsWith('access_token=access'))).toBe(true);
    expect(await signIn.mock.calls[0][0].json()).toEqual({
      email: VALID.username,
      password: VALID.password,
      rememberMe: false,
    });
  });

  it('checks the callback again on the post: another one signs nobody in and redirects nowhere', async () => {
    for (const url of [address('https://attacker.example/cb'), address(CALLBACK, '&txn=t')]) {
      const out = await authorize(url, VALID);
      expect(out.redirect).toBeUndefined();
      expect(out.result?.status).toBe(400);
      expect(out.result?.data).toEqual({ invalid: true });
    }
    expect(signIn).not.toHaveBeenCalled();
  });

  it('follows no callback while AGENT_PUBLIC_URL is unset', async () => {
    vi.stubEnv('AGENT_PUBLIC_URL', '');
    const out = await authorize(address(CALLBACK), VALID);
    expect(out.result?.data).toEqual({ invalid: true });
    expect(signIn).not.toHaveBeenCalled();
  });

  it('a refused sign-in stays on the step with the kit’s words and the email', async () => {
    signIn.mockResolvedValue(Reply.json({ error: 'Invalid credentials' }, { status: 401 }));
    const out = await authorize(address(CALLBACK), VALID);
    expect(out.redirect).toBeUndefined();
    expect(out.result?.status).toBe(401);
    expect(out.result?.data).toEqual({
      message: 'Incorrect username or password',
      username: VALID.username,
    });
    expect(out.set).toEqual([]);
  });
});
