import { beforeEach, describe, expect, it, vi } from 'vitest';

const signOut = vi.fn<(req: Request) => Promise<Response>>();
vi.mock('../api/auth/logout/+server', () => ({ _POST: (req: Request) => signOut(req) }));

import { Reply } from '@/lib/server/http';
import { _POST } from './+server';

const post = () => new Request('http://localhost/logout', { method: 'POST' });
const signedOut = (body: object) => {
  const reply = Reply.json(body);
  reply.cookies.set('access_token', '', { maxAge: 0, path: '/' });
  reply.cookies.set('refresh_token', '', { maxAge: 0, path: '/' });
  return reply;
};

describe('/logout (feature 391 @AC-31)', () => {
  beforeEach(() => signOut.mockReset());

  it('runs the same sign-out and answers 303 to the sign-in page, with the cookies it cleared', async () => {
    signOut.mockResolvedValue(signedOut({ ok: true }));
    const req = post();
    const res = await _POST(req);
    expect(signOut).toHaveBeenCalledExactlyOnceWith(req);
    expect([res.status, res.headers.get('location')]).toEqual([303, '/auth/login']);
    expect(res.headers.getSetCookie()).toEqual([
      'access_token=; Max-Age=0; Path=/',
      'refresh_token=; Max-Age=0; Path=/',
    ]);
    expect(await res.text()).toBe('');
  });

  it("goes to the identity provider's sign-out where the sign-out names one", async () => {
    signOut.mockResolvedValue(
      signedOut({ ok: true, redirect: 'https://auth.example/logout?rd=x' }),
    );
    const res = await _POST(post());
    expect([res.status, res.headers.get('location')]).toEqual([
      303,
      'https://auth.example/logout?rd=x',
    ]);
  });

  it('a refused sign-out (a post from another origin) is passed on as it is: no redirect, no cookie', async () => {
    signOut.mockResolvedValue(Reply.json({ error: 'origin mismatch' }, { status: 403 }));
    const res = await _POST(post());
    expect(res.status).toBe(403);
    expect(res.headers.get('location')).toBeNull();
    expect(res.headers.getSetCookie()).toEqual([]);
  });
});
