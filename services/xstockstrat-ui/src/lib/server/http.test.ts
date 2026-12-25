import { describe, expect, it } from 'vitest';
import { Reply, cookieHeader, requestCookie, requestCookies } from './http';

const request = (cookie?: string) =>
  new Request('http://ui.test/x', { headers: cookie ? { cookie } : {} });

describe('request cookies', () => {
  it('reads each cookie, decoding its value', () => {
    const req = request('access_token=a.b.c; remember_me=1; note=a%20b');
    expect([...requestCookies(req)]).toEqual([
      ['access_token', 'a.b.c'],
      ['remember_me', '1'],
      ['note', 'a b'],
    ]);
    expect(requestCookie(req, 'remember_me')).toBe('1');
    expect(requestCookie(req, 'absent')).toBeUndefined();
  });

  it('a request without the header has none', () => {
    expect(requestCookies(request()).size).toBe(0);
  });

  it('cookieHeader writes what requestCookies reads back', () => {
    const jar = new Map([
      ['access_token', 'new.token'],
      ['note', 'a b'],
    ]);
    expect([...requestCookies(request(cookieHeader(jar)))]).toEqual([...jar]);
  });
});

describe('Reply', () => {
  it('json sets the content type and keeps the status', async () => {
    const res = Reply.json({ ok: true }, { status: 201 });
    expect(res.status).toBe(201);
    expect(res.headers.get('content-type')).toBe('application/json');
    expect(await res.json()).toEqual({ ok: true });
  });

  it('redirect is 307 unless told, to the address given', () => {
    expect(Reply.redirect('http://ui.test/auth/login').status).toBe(307);
    const see = Reply.redirect(new URL('http://ui.test/a?b=1'), 303);
    expect([see.status, see.headers.get('location')]).toEqual([303, 'http://ui.test/a?b=1']);
  });

  it('sets a cookie per call as its own Set-Cookie header, with its options', () => {
    const res = Reply.json({});
    res.cookies.set('access_token', 'tok', {
      httpOnly: true,
      secure: true,
      sameSite: 'lax',
      path: '/',
      maxAge: 60,
    });
    res.cookies.set('remember_me', '', { path: '/', maxAge: 0 });
    const lines = res.headers.getSetCookie();
    expect(lines).toHaveLength(2);
    expect(lines[0]).toBe('access_token=tok; Max-Age=60; Path=/; HttpOnly; Secure; SameSite=Lax');
    expect(lines[1]).toBe('remember_me=; Max-Age=0; Path=/');
  });

  it('reads back the last cookie of a name it set', () => {
    const res = new Reply(null, { status: 204 });
    res.cookies.set('a', '1');
    res.cookies.set('a', '2', { maxAge: 5 });
    expect(res.cookies.get('a')).toMatchObject({ name: 'a', value: '2', maxAge: 5 });
    expect(res.cookies.get('b')).toBeUndefined();
    expect(res.cookies.getAll()).toHaveLength(2);
  });
});
