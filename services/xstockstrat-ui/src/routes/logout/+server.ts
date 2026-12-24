import { Reply } from '@/lib/server/http';
import { _POST as signOut } from '../api/auth/logout/+server';
import type { RequestHandler } from './$types';

const SIGN_IN = '/auth/login';

/**
 * Sign out for a plain form post (the shell's Sign out, with or without JavaScript): the same sign-out as
 * /api/auth/logout, answered with a redirect in place of its JSON. To the identity provider's sign-out where
 * there is one, else to the sign-in page.
 */
export async function _POST(req: Request): Promise<Response> {
  const done = await signOut(req);
  if (!done.ok) return done;
  const { redirect } = (await done.json()) as { redirect?: string };
  const reply = Reply.redirect(redirect ?? SIGN_IN, 303);
  for (const cookie of done.headers.getSetCookie()) reply.headers.append('set-cookie', cookie);
  return reply;
}

export const POST: RequestHandler = ({ request }) => _POST(request);
