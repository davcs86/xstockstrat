import { SENTENCES } from '@hom3lab/tenant-kit-ui';
import { passCookies, type CookieSink } from '@/lib/server/http';

const SSO_ONLY = 'Sign in with single sign-on';

export type SignInRefusal = {
  status: number;
  data: {
    message?: string;
    username: string;
    errors?: { username?: string; password?: string };
  };
};

/**
 * A form's password sign-in (`username`, `password`, `remember`) through the handler of POST /api/auth/login,
 * so with its metric. Signed in, the session cookies are set and null returns; else what the form shows.
 */
export async function passwordSignIn(
  signIn: (req: Request) => Promise<Response>,
  event: { url: URL; cookies: CookieSink },
  form: FormData,
): Promise<SignInRefusal | null> {
  const username = form.get('username');
  const password = form.get('password');
  if (typeof username !== 'string' || !username || typeof password !== 'string' || !password) {
    return {
      status: 400,
      data: {
        errors: {
          username: username ? undefined : 'Enter your email',
          password: password ? undefined : 'Enter your password',
        },
        username: typeof username === 'string' ? username : '',
      },
    };
  }
  const reply = await signIn(
    new Request(event.url, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ email: username, password, rememberMe: form.has('remember') }),
    }),
  );
  if (reply.ok) {
    passCookies(reply, event.cookies);
    return null;
  }
  // The password is never sent back; the email is, so the next try starts from it.
  const message =
    reply.status === 401
      ? // Both sign-in pages label the field Email.
        SENTENCES.wrongCredentials.replace('username', 'email')
      : reply.status === 403
        ? SSO_ONLY
        : SENTENCES.serverError;
  return {
    status: reply.status === 401 || reply.status === 403 ? reply.status : 503,
    data: { message, username },
  };
}
