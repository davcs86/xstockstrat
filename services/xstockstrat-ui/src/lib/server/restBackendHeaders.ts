/**
 * Platform-internal propagation headers for plain REST routes (a Request, not a Connect
 * HandlerContext) — the shared home so route handlers don't re-copy backendHeaders (DRY).
 */
import { rolesToAccessScope, generateTraceId } from '@/lib/server/auth';
import { HEADER_USER_ID, HEADER_ACCESS_SCOPE, HEADER_TRACE_ID } from '@/lib/headers';

export function restBackendHeaders(req: Request, userId: string, roles: string[]): Headers {
  return new Headers({
    [HEADER_USER_ID]: userId,
    [HEADER_ACCESS_SCOPE]: String(rolesToAccessScope(roles)),
    [HEADER_TRACE_ID]: req.headers.get(HEADER_TRACE_ID) ?? generateTraceId(),
  });
}
