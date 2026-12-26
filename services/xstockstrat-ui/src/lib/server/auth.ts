import { errors, jwtVerify, type JWTPayload } from 'jose';
import { recordAuthEvent, type JwtRejectReason, type LogoutReason } from '@/lib/server/bffMetrics';
import { requestCookie, type CookieSink } from '@/lib/server/http';

export type { CookieSink };

export interface JwtClaims {
  user_id: string;
  email: string;
  roles: string[];
  issued_at: number;
  expires_at: number;
}

export const ACCESS_TOKEN_REFRESH_THRESHOLD_SECONDS = 60;

// Extended-session ("Remember me") cookie lifetime. MUST stay <= identity's
// identity.jwt.refresh_ttl_seconds (default 30d) or a persisted cookie outlives its refresh token.
export const REMEMBER_ME_MAX_AGE_SECONDS = 1_209_600; // 14 days

// Marker that the session opted into "Remember me" — the browser never echoes a cookie's Max-Age,
// so it's the only persistence signal. Gates persistence only, not authorization — needs no signing.
export const REMEMBER_ME_COOKIE = 'remember_me';

/** Where a helper writes cookies: a `Reply`'s jar, or SvelteKit's `event.cookies`. */

export type SessionJwtResult =
  { ok: true; payload: JwtClaims } | { ok: false; kind: JwtRejectReason; payload?: JWTPayload };

// Records nothing; callers choose which event (if any) a rejection counts as.
export async function verifySessionJwt(token: string): Promise<SessionJwtResult> {
  const secret = process.env.JWT_SECRET;
  if (!secret) return { ok: false, kind: 'no_secret' };
  try {
    const { payload } = await jwtVerify(token, new TextEncoder().encode(secret));
    // Identity writes `aud` only on a token issued for another audience (IDENTITY-4): that is no session.
    if (payload.aud !== undefined) return { ok: false, kind: 'invalid' };
    return { ok: true, payload: payload as unknown as JwtClaims };
  } catch (err) {
    // jose checks the signature before exp, so a JWTExpired payload is signature-valid (D-61).
    if (err instanceof errors.JWTExpired)
      return { ok: false, kind: 'expired', payload: err.payload };
    return { ok: false, kind: 'invalid' };
  }
}

export async function verifyAccessToken(token: string): Promise<JwtClaims | null> {
  const result = await verifySessionJwt(token);
  if (result.ok) return result.payload;
  recordAuthEvent('jwt_rejected', result.kind);
  return null;
}

// Never records jwt_rejected. An expired token still verifies within the remember-me window (D-61).
export async function verifyAccessTokenForLogout(token: string): Promise<LogoutReason> {
  const result = await verifySessionJwt(token);
  if (result.ok) return 'verified';
  if (result.kind !== 'expired' || typeof result.payload?.exp !== 'number') return 'unverified';
  const expiredFor = Math.floor(Date.now() / 1000) - result.payload.exp;
  return expiredFor <= REMEMBER_ME_MAX_AGE_SECONDS ? 'verified' : 'expired_too_old';
}

export async function getSessionFromRequest(req: Request): Promise<JwtClaims | null> {
  const token = requestCookie(req, 'access_token');
  if (!token) return null;
  return verifyAccessToken(token);
}

// refreshSession / revokeToken live in identity.ts (the Connect client), keeping this module light.

export function setSessionCookies(
  cookies: CookieSink,
  accessToken: string,
  refreshToken: string,
  opts?: { maxAge?: number },
): void {
  const isProduction = process.env.NODE_ENV === 'production';
  const base = { httpOnly: true, secure: isProduction, sameSite: 'lax' as const, path: '/' };
  // No maxAge → session cookies (cleared on browser close); maxAge → persistent (extended session).
  const persistence = opts?.maxAge ? { maxAge: opts.maxAge } : {};
  cookies.set('access_token', accessToken, { ...base, ...persistence });
  cookies.set('refresh_token', refreshToken, { ...base, ...persistence });
  // Keep the remember-me marker in lockstep with the auth cookies; on a transient login wipe any
  // stale marker so a fresh session isn't treated as extended.
  if (opts?.maxAge) {
    cookies.set(REMEMBER_ME_COOKIE, '1', { ...base, maxAge: opts.maxAge });
  } else {
    cookies.set(REMEMBER_ME_COOKIE, '', { ...base, maxAge: 0 });
  }
}

// Persistence options for a token refresh, from the request's remember-me marker: present → re-apply
// the extended Max-Age, absent → undefined. Stops a rotation from downgrading a persistent session.
export function rememberMeOptsFromRequest(req: Request): { maxAge: number } | undefined {
  return requestCookie(req, REMEMBER_ME_COOKIE) === '1'
    ? { maxAge: REMEMBER_ME_MAX_AGE_SECONDS }
    : undefined;
}

export function clearSessionCookies(cookies: CookieSink): void {
  cookies.set('access_token', '', { maxAge: 0, path: '/' });
  cookies.set('refresh_token', '', { maxAge: 0, path: '/' });
  cookies.set(REMEMBER_ME_COOKIE, '', { maxAge: 0, path: '/' });
}

// ADMIN_SCOPE is the single source of truth for the admin bit — BFF admin gates reference it, and
// the DRY guard rail bans the raw 0x04 literal everywhere except this file.
export const ADMIN_SCOPE = 0x04;
export const TRADING_SCOPE = 0x08;

export function rolesToAccessScope(roles: string[]): number {
  const READ = 0x01;
  const WRITE = 0x02;
  let scope = 0;
  for (const role of roles) {
    if (role === 'viewer') scope |= READ;
    else if (role === 'trader') scope |= READ | WRITE | TRADING_SCOPE;
    else if (role === 'admin') scope |= READ | WRITE | ADMIN_SCOPE | TRADING_SCOPE;
  }
  return scope;
}

/** True when the given roles grant the admin scope bit. */
export function hasAdminScope(roles: string[]): boolean {
  return (rolesToAccessScope(roles) & ADMIN_SCOPE) !== 0;
}

/** True when the given roles grant the scope that live orders need. */
export function hasTradingScope(roles: string[]): boolean {
  return (rolesToAccessScope(roles) & TRADING_SCOPE) !== 0;
}

export function generateTraceId(): string {
  return crypto.randomUUID();
}
