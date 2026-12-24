import { parseCookie, parseSetCookie, stringifyCookie, stringifySetCookie } from 'cookie';

/** What a cookie is set with. `maxAge` is in seconds; 0 removes the cookie. */
export interface CookieOptions {
  httpOnly?: boolean;
  secure?: boolean;
  sameSite?: 'lax' | 'strict' | 'none';
  path?: string;
  maxAge?: number;
}

/** The cookies a request carries, by name. */
export function requestCookies(req: Request): Map<string, string> {
  const jar = new Map<string, string>();
  for (const [name, value] of Object.entries(parseCookie(req.headers.get('cookie') ?? ''))) {
    if (value !== undefined) jar.set(name, value);
  }
  return jar;
}

/** One cookie of a request, or undefined. */
export function requestCookie(req: Request, name: string): string | undefined {
  return requestCookies(req).get(name);
}

/** The `cookie` request header for these cookies, as a browser would send them. */
export function cookieHeader(cookies: Map<string, string>): string {
  return stringifyCookie(Object.fromEntries(cookies));
}

export function setCookieHeader(name: string, value: string, opts: CookieOptions = {}): string {
  return stringifySetCookie({ name, value, ...opts });
}

/**
 * A response whose cookies a handler sets after building it, and a test reads back. Handlers return it as the
 * plain `Response` it is.
 */
export class Reply extends Response {
  readonly cookies = {
    set: (name: string, value: string, opts: CookieOptions = {}): void => {
      this.headers.append('set-cookie', setCookieHeader(name, value, opts));
    },
    /** The last cookie of that name this response sets. */
    get: (name: string) =>
      this.headers
        .getSetCookie()
        .map((line) => parseSetCookie(line))
        .findLast((cookie) => cookie.name === name),
    getAll: () => this.headers.getSetCookie().map((line) => parseSetCookie(line)),
  };

  static override json(body: unknown, init?: ResponseInit): Reply {
    const headers = new Headers(init?.headers);
    if (!headers.has('content-type')) headers.set('content-type', 'application/json');
    return new Reply(JSON.stringify(body), { ...init, headers });
  }

  /** A redirect that a handler may still set cookies on. 307 unless told, as before. */
  static override redirect(url: string | URL, status = 307): Reply {
    return new Reply(null, { status, headers: { location: String(url) } });
  }
}

/** Where cookies are written: a `Reply`'s own jar, or SvelteKit's `event.cookies`. */
export type CookieSink = {
  set(name: string, value: string, opts: CookieOptions & { path: string }): void;
};

/** Sets, on `sink`, each cookie a handler's reply set: how a form action passes on what an API handler did. */
export function passCookies(reply: Response, sink: CookieSink): void {
  for (const line of reply.headers.getSetCookie()) {
    const { name, value, path, httpOnly, secure, sameSite, maxAge } = parseSetCookie(line);
    const kind = typeof sameSite === 'string' ? sameSite.toLowerCase() : undefined;
    sink.set(name, value ?? '', {
      path: path ?? '/',
      httpOnly,
      secure,
      sameSite: kind === 'lax' || kind === 'strict' || kind === 'none' ? kind : undefined,
      maxAge,
    });
  }
}
