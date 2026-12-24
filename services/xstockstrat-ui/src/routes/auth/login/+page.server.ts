import { fail, redirect } from '@sveltejs/kit';
import { SENTENCES } from '@hom3lab/tenant-kit-ui';
import { passCookies } from '@/lib/server/http';
import { loadAuthMode, type AuthMode } from '@/lib/server/oidcConfig';
import { safeRedirect } from '@/lib/server/safeRedirect';
import { SSO_ERROR_CODES, SSO_ERROR_MESSAGES, type SsoErrorCode } from '@/lib/ssoErrorCodes';
import { _POST as signIn } from '../../api/auth/login/+server';
import type { Actions, PageServerLoad } from './$types';

function ssoMessage(code: string | null, mode: AuthMode | 'error'): string | undefined {
  if (!code || !(SSO_ERROR_CODES as readonly string[]).includes(code)) return undefined;
  const message = SSO_ERROR_MESSAGES[code as SsoErrorCode];
  return typeof message === 'string' ? message : message[mode === 'oidc' ? 'oidc' : 'both'];
}

// Reads only auth.mode, never the signed-in person (ledger fails.md): an unreadable mode offers the password.
export const load: PageServerLoad = async ({ url }) => {
  const mode = await loadAuthMode();
  return {
    offer: { password: mode !== 'oidc', sso: mode === 'both' || mode === 'oidc' },
    message: ssoMessage(url.searchParams.get('error'), mode),
    redirect: url.searchParams.get('redirect') ?? '',
  };
};

const SSO_ONLY = 'Sign in with single sign-on';

export const actions: Actions = {
  // The same sign-in as POST /api/auth/login, with its metric, for a form: with JavaScript or without.
  default: async (event) => {
    const form = await event.request.formData();
    const username = form.get('username');
    const password = form.get('password');
    if (typeof username !== 'string' || !username || typeof password !== 'string' || !password) {
      return fail(400, {
        errors: {
          username: username ? undefined : 'Enter your email',
          password: password ? undefined : 'Enter your password',
        },
        username: typeof username === 'string' ? username : '',
      });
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
      redirect(303, safeRedirect(event.url.searchParams.get('redirect')));
    }
    // The password is never sent back; the email is, so the next try starts from it.
    const message =
      reply.status === 401
        ? SENTENCES.wrongCredentials
        : reply.status === 403
          ? SSO_ONLY
          : SENTENCES.serverError;
    return fail(reply.status === 401 || reply.status === 403 ? reply.status : 503, {
      message,
      username,
    });
  },
};
