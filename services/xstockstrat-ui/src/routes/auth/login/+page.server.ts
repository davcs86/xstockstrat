import { fail, redirect } from '@sveltejs/kit';
import { loadAuthMode, type AuthMode } from '@/lib/server/oidcConfig';
import { passwordSignIn } from '@/lib/server/passwordSignIn';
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

export const actions: Actions = {
  // The same sign-in as POST /api/auth/login, with its metric, for a form: with JavaScript or without.
  default: async (event) => {
    const refused = await passwordSignIn(signIn, event, await event.request.formData());
    if (refused) return fail(refused.status, refused.data);
    redirect(303, safeRedirect(event.url.searchParams.get('redirect')));
  },
};
