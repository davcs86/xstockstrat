import { describe, expect, it } from 'vitest';
import { HEADER_TRACE_ID } from '@/lib/headers';
import { restCall } from './restCall';

const event = {
  url: new URL('http://localhost:3000/accounts/profile?x=1'),
  request: new Request('http://localhost:3000/accounts/profile', {
    method: 'POST',
    headers: {
      cookie: 'access_token=abc',
      [HEADER_TRACE_ID]: 't-1',
      'content-type': 'application/x-www-form-urlencoded',
    },
    body: 'a=b',
  }),
};

describe('restCall', () => {
  it("passes the page request's cookie and trace id to the handler", async () => {
    let seen: Request | undefined;
    const result = await restCall<{ ok: boolean }>(
      async (req) => {
        seen = req;
        return Response.json({ ok: true });
      },
      event,
      '/accounts/api/profile',
    );
    expect(result).toEqual({ ok: true, status: 200, data: { ok: true } });
    expect(seen?.method).toBe('GET');
    expect(new URL(seen!.url).pathname).toBe('/accounts/api/profile');
    expect(seen?.headers.get('cookie')).toBe('access_token=abc');
    expect(seen?.headers.get(HEADER_TRACE_ID)).toBe('t-1');
    expect(seen?.headers.get('content-type')).toBeNull();
  });

  it('sends a JSON body with its own content type', async () => {
    let body: unknown;
    let type: string | null = null;
    await restCall(
      async (req) => {
        type = req.headers.get('content-type');
        body = await req.json();
        return Response.json({});
      },
      event,
      '/accounts/api/profile',
      { method: 'PUT', json: { displayName: 'Dana' } },
    );
    expect(type).toBe('application/json');
    expect(body).toEqual({ displayName: 'Dana' });
  });

  it('reports a refusal with its status and an answer that is not JSON as empty', async () => {
    const result = await restCall(async () => new Response('nope', { status: 502 }), event, '/x');
    expect(result).toEqual({ ok: false, status: 502, data: {} });
  });
});
