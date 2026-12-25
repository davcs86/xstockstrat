import { Reply } from '@/lib/server/http';
import {
  calculatePKCECodeChallenge,
  randomNonce,
  randomPKCECodeVerifier,
  randomState,
} from 'openid-client';
import { withBffMetrics } from '@/lib/server/bffMetrics';
import { buildSsoAuthorizationUrl, getOidcConfiguration } from '@/lib/server/oidcClient';
import { loadAuthMode, loadOidcClientSecret, loadOidcConfig } from '@/lib/server/oidcConfig';
import { safeRedirect } from '@/lib/server/safeRedirect';
import { appOrigin, isSameOrigin } from '@/lib/server/sameOrigin';
import { ssoErrorRedirect, type SsoErrorCode } from '@/lib/server/ssoErrors';
import { sealSsoTxn, TXN_COOKIE_OPTS, txnCookieName } from '@/lib/server/ssoTxn';
import type { RequestHandler } from './$types';

// POST only: a GET would let a cross-site link start a login (D-46, D-54); SvelteKit answers it 405.
async function postHandler(req: Request) {
  const origin = appOrigin();
  const fail = (code: SsoErrorCode, fault = false) =>
    ssoErrorRedirect({ dest: 'login', code }, origin, { fault });

  const mode = await loadAuthMode();
  if (mode === 'local') return new Reply(null, { status: 404 });
  if (mode === 'error') return fail('failed', true);
  const cfg = await loadOidcConfig();
  if (cfg === 'error') return fail('failed', true);
  if (!cfg.valid || origin === null) return fail('not_configured');
  if (!isSameOrigin(req, 'required', origin)) return fail('failed');
  const secret = await loadOidcClientSecret();
  if (secret === 'error') return fail('failed', true);
  if (!secret.found) return fail('not_configured');

  const form = await req.formData().catch(() => null);
  const remember = form?.get('remember') === '1';
  const redirectField = form?.get('redirect');
  const redirect = safeRedirect(typeof redirectField === 'string' ? redirectField : null);

  const state = randomState();
  const nonce = randomNonce();
  const codeVerifier = randomPKCECodeVerifier();
  let url: URL;
  try {
    const oidc = await getOidcConfiguration(cfg.issuer, cfg.clientId, secret.value);
    url = buildSsoAuthorizationUrl(oidc, {
      redirectUri: new URL('/api/auth/sso/callback', origin).href,
      state,
      nonce,
      codeChallenge: await calculatePKCECodeChallenge(codeVerifier),
    });
  } catch {
    return fail('failed', true);
  }
  const res = new Reply(null, { status: 303, headers: { location: url.href } });
  res.cookies.set(
    txnCookieName(state),
    await sealSsoTxn({
      purpose: 'login',
      state,
      nonce,
      code_verifier: codeVerifier,
      remember,
      redirect,
    }),
    TXN_COOKIE_OPTS,
  );
  return res;
}

export const _POST = withBffMetrics('auth', '/api/auth/sso/start', postHandler);
export const POST: RequestHandler = ({ request }) => _POST(request);
