import { verifyAccessToken } from '@/lib/server/auth';
import { getNativeConfigEnv } from '@/lib/server/deploymentEnv';
import { requestCookie } from '@/lib/server/http';

export type ConfigEnv = ReturnType<typeof getNativeConfigEnv>;

/**
 * Resolve the config-ui per-user scope for a server-rendered config page. Per-user config is
 * owner-only self-service: the effective scope is clamped to the authenticated session user, and a
 * requested `user` other than the caller's own id collapses to global (never renders someone else's).
 *
 * Returns `selfUserId` (the caller's own id, `''` with no session) and `user` (the clamped scope).
 */
export async function resolveConfigScope(
  req: Request,
  requestedUser: string,
): Promise<{ selfUserId: string; user: string }> {
  const token = requestCookie(req, 'access_token');
  const claims = token ? await verifyAccessToken(token) : null;
  const selfUserId = claims?.user_id ?? '';
  const user = selfUserId && requestedUser === selfUserId ? selfUserId : '';
  return { selfUserId, user };
}

/**
 * What a config page and the config-value form load from their address: the viewed environment, the clamped
 * scope and this deployment's own environment.
 */
export async function loadConfigView(req: Request, url: URL) {
  const env: ConfigEnv = url.searchParams.get('env') === 'production' ? 'production' : 'staging';
  const scope = await resolveConfigScope(req, url.searchParams.get('user') ?? '');
  return { env, ...scope, nativeEnv: getNativeConfigEnv() };
}
