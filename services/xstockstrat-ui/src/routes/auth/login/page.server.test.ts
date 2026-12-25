import { beforeEach, describe, expect, it, vi } from 'vitest';
import { isRedirect, type ActionFailure } from '@sveltejs/kit';

const signIn = vi.fn<(req: Request) => Promise<Response>>();
vi.mock('../../api/auth/login/+server', () => ({ _POST: (req: Request) => signIn(req) }));
const loadAuthMode = vi.fn();
vi.mock('@/lib/server/oidcConfig', () => ({ loadAuthMode: () => loadAuthMode() }));

import { Reply, setCookieHeader, type CookieOptions } from '@/lib/server/http';
import { REMEMBER_ME_MAX_AGE_SECONDS, setSessionCookies } from '@/lib/server/auth';
import { actions, load } from './+page.server';

type Failure = ActionFailure<{ message?: string; username?: string; errors?: object }>;

function event(path: string, fields: Record<string, string>) {
  const url = new URL('http://localhost' + path);
  const body = new FormData();
  for (const [k, v] of Object.entries(fields)) body.set(k, v);
  const set: string[] = [];
  return {
    set,
    event: {
      url,
      request: new Request(url, { method: 'POST', body }),
      cookies: {
        set: (name: string, value: string, opts: CookieOptions) =>
          set.push(setCookieHeader(name, value, opts)),
      },
    } as never,
  };
}
async function run(path: string, fields: Record<string, string>) {
  const { event: e, set } = event(path, fields);
  try {
    return { result: (await actions.default(e)) as Failure, set };
  } catch (thrown) {
    if (!isRedirect(thrown)) throw thrown;
    return { redirect: { status: thrown.status, location: thrown.location }, set };
  }
}
const signedIn = (maxAge?: number) => {
  const reply = Reply.json({ ok: true });
  setSessionCookies(reply.cookies, 'access', 'refresh', maxAge ? { maxAge } : undefined);
  return reply;
};
const VALID = { username: 'alice@example.com', password: 'correct horse battery staple' };

beforeEach(() => {
  signIn.mockReset();
  loadAuthMode.mockReset();
});

describe('sign-in action (feature 391 @AC-21)', () => {
  it('signs in with the email and password, sets the session cookies and goes to the page asked for', async () => {
    signIn.mockResolvedValue(signedIn());
    const out = await run('/auth/login?redirect=%2Ftrader%2Forders', VALID);
    const sent = (await signIn.mock.calls[0][0].json()) as object;
    expect(sent).toEqual({ email: VALID.username, password: VALID.password, rememberMe: false });
    expect(out.redirect).toEqual({ status: 303, location: '/trader/orders' });
    expect(out.set.some((c) => c.startsWith('access_token=access') && c.includes('HttpOnly'))).toBe(
      true,
    );
    expect(out.set.find((c) => c.startsWith('access_token='))?.toLowerCase()).not.toContain(
      'max-age',
    );
  });

  it('"Remember me" asks for the extended session and keeps the 14-day Max-Age on the cookies', async () => {
    signIn.mockResolvedValue(signedIn(REMEMBER_ME_MAX_AGE_SECONDS));
    const out = await run('/auth/login', { ...VALID, remember: 'on' });
    expect(((await signIn.mock.calls[0][0].json()) as { rememberMe: boolean }).rememberMe).toBe(
      true,
    );
    expect(out.set.find((c) => c.startsWith('access_token='))).toContain('Max-Age=1209600');
    expect(out.redirect?.location).toBe('/trader');
  });

  it('never follows a return path outside the app', async () => {
    signIn.mockResolvedValue(signedIn());
    const out = await run('/auth/login?redirect=https%3A%2F%2Fevil.example', VALID);
    expect(out.redirect?.location).toBe('/trader');
  });

  it('a wrong password says so in the kit sentence, keeps the email and sets no cookie', async () => {
    signIn.mockResolvedValue(Reply.json({ error: 'Invalid credentials' }, { status: 401 }));
    const out = await run('/auth/login', VALID);
    expect(out.result?.status).toBe(401);
    expect(out.result?.data).toEqual({
      message: 'Incorrect username or password',
      username: VALID.username,
    });
    expect(out.set).toEqual([]);
  });

  it('password sign-in switched off points at single sign-on', async () => {
    signIn.mockResolvedValue(Reply.json({ error: 'login_disabled' }, { status: 403 }));
    const out = await run('/auth/login', VALID);
    expect([out.result?.status, out.result?.data.message]).toEqual([
      403,
      'Sign in with single sign-on',
    ]);
  });

  it('an identity outage is a 503 with the kit sentence, never a 401 (UI-12)', async () => {
    signIn.mockResolvedValue(Reply.json({ error: 'unavailable' }, { status: 503 }));
    const out = await run('/auth/login', VALID);
    expect([out.result?.status, out.result?.data.message]).toEqual([
      503,
      'Something went wrong on our side. Try again in a moment.',
    ]);
  });

  it('an empty field is refused here, by name, without calling identity', async () => {
    const out = await run('/auth/login', { username: 'alice@example.com', password: '' });
    expect(out.result?.status).toBe(400);
    expect(out.result?.data).toEqual({
      errors: { username: undefined, password: 'Enter your password' },
      username: 'alice@example.com',
    });
    expect(signIn).not.toHaveBeenCalled();
  });
});

describe('sign-in page load', () => {
  const at = (path: string) => load({ url: new URL('http://localhost' + path) } as never);

  it.each([
    ['local', { password: true, sso: false }],
    ['both', { password: true, sso: true }],
    ['oidc', { password: false, sso: true }],
    ['error', { password: true, sso: false }],
  ])('auth.mode %s offers %o', async (mode, offer) => {
    loadAuthMode.mockResolvedValue(mode);
    expect(await at('/auth/login')).toMatchObject({ offer });
  });

  it('words a known error code for the mode, and ignores an unknown one', async () => {
    loadAuthMode.mockResolvedValue('oidc');
    expect(await at('/auth/login?error=not_linked')).toMatchObject({
      message: "Your single sign-on account isn't linked to an xstockstrat account. Ask an admin.",
    });
    expect(((await at('/auth/login?error=nope')) as { message?: string }).message).toBeUndefined();
  });

  it('passes the return path on to the single sign-on form', async () => {
    loadAuthMode.mockResolvedValue('both');
    expect(await at('/auth/login?redirect=%2Finsights')).toMatchObject({ redirect: '/insights' });
  });
});
