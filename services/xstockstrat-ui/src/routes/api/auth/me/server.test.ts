// C-12: session JWTs come from e2e/helpers/auth.ts.
import { afterEach, beforeEach, describe, expect, test } from 'vitest';
import { signTestJwt, TEST_JWT_SECRET } from '../../../../../e2e/helpers/auth';
import { _GET as GET } from './+server';

const request = (token?: string) =>
  new Request('http://localhost/api/auth/me', {
    headers: token ? { cookie: `access_token=${token}` } : {},
  });

describe('GET /api/auth/me (@AC-119)', () => {
  const saved = process.env.JWT_SECRET;
  beforeEach(() => {
    process.env.JWT_SECRET = TEST_JWT_SECRET;
  });
  afterEach(() => {
    if (saved === undefined) delete process.env.JWT_SECRET;
    else process.env.JWT_SECRET = saved;
  });

  test('a trader may trade and is not an admin', async () => {
    const body = await (await GET(request(await signTestJwt(['trader'])))).json();
    expect(body).toMatchObject({ isAdmin: false, canTrade: true });
  });

  test('an admin may trade', async () => {
    const body = await (await GET(request(await signTestJwt(['admin'])))).json();
    expect(body).toMatchObject({ isAdmin: true, canTrade: true });
  });

  test('a viewer and a session without roles may not trade', async () => {
    for (const roles of [['viewer'], []]) {
      const body = await (await GET(request(await signTestJwt(roles)))).json();
      expect(body.canTrade).toBe(false);
    }
  });

  test('without a session the answer is 401 and grants nothing', async () => {
    const res = await GET(request());
    expect(res.status).toBe(401);
    expect(await res.json()).toEqual({ isAdmin: false, canTrade: false });
  });
});
