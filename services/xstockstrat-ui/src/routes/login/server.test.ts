import { describe, expect, it } from 'vitest';
import { isRedirect } from '@sveltejs/kit';
import { GET } from './+server';
import { GET as root } from '../+server';

const thrown = (run: () => unknown) => {
  try {
    run();
  } catch (e) {
    if (isRedirect(e)) return { status: e.status, location: e.location };
    throw e;
  }
  throw new Error('no redirect was thrown');
};
const event = (path: string) => ({ url: new URL('http://localhost' + path) }) as never;

describe('/login (feature 391 @AC-3)', () => {
  it('answers 303 to the sign-in page with its query kept', () => {
    expect(thrown(() => GET(event('/login?redirect=%2Ftrader%2Forders')))).toEqual({
      status: 303,
      location: '/auth/login?redirect=%2Ftrader%2Forders',
    });
  });

  it('answers 303 to the bare sign-in page without one', () => {
    expect(thrown(() => GET(event('/login')))).toEqual({ status: 303, location: '/auth/login' });
  });
});

describe('/', () => {
  it('opens on the trader desk', () => {
    expect(thrown(() => root(event('/')))).toEqual({ status: 307, location: '/trader' });
  });
});
