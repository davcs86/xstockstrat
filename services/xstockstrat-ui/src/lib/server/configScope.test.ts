import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { signTestJwt, TEST_JWT_SECRET } from '../../../e2e/helpers/auth';
import { TEST_USER_ID } from '../../../e2e/fixtures/users';
import { loadConfigView, resolveConfigScope } from './configScope';

const ORIGINAL = { secret: process.env.JWT_SECRET, env: process.env.APPLICATION_ENV };

beforeEach(() => {
  process.env.JWT_SECRET = TEST_JWT_SECRET;
});

afterEach(() => {
  for (const [name, value] of [
    ['JWT_SECRET', ORIGINAL.secret],
    ['APPLICATION_ENV', ORIGINAL.env],
  ] as const) {
    if (value === undefined) delete process.env[name];
    else process.env[name] = value;
  }
});

const PAGE = 'http://localhost/config-ui/platform';

async function signedIn(url: string): Promise<Request> {
  return new Request(url, { headers: { cookie: `access_token=${await signTestJwt()}` } });
}

describe('resolveConfigScope', () => {
  it("keeps the caller's own id", async () => {
    expect(await resolveConfigScope(await signedIn(PAGE), TEST_USER_ID)).toEqual({
      selfUserId: TEST_USER_ID,
      user: TEST_USER_ID,
    });
  });

  it("collapses another user's id to the global scope", async () => {
    expect(await resolveConfigScope(await signedIn(PAGE), 'someone-else')).toEqual({
      selfUserId: TEST_USER_ID,
      user: '',
    });
  });

  it('is global without a session', async () => {
    expect(await resolveConfigScope(new Request(PAGE), TEST_USER_ID)).toEqual({
      selfUserId: '',
      user: '',
    });
  });
});

describe('loadConfigView', () => {
  it('reads the environment and the clamped scope from the address', async () => {
    process.env.APPLICATION_ENV = 'development';
    const url = new URL(`${PAGE}?env=production&user=someone-else`);
    expect(await loadConfigView(await signedIn(url.href), url)).toEqual({
      env: 'production',
      selfUserId: TEST_USER_ID,
      user: '',
      nativeEnv: 'staging',
    });
  });

  it('reads any other environment as staging', async () => {
    const url = new URL(`${PAGE}?env=blue&user=${TEST_USER_ID}`);
    const view = await loadConfigView(await signedIn(url.href), url);
    expect(view.env).toBe('staging');
    expect(view.user).toBe(TEST_USER_ID);
  });
});
