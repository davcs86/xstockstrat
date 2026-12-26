import { sequence, type Handle, type ServerInit } from '@sveltejs/kit/hooks';
import { readTheme, THEME_RESOLVE_SCRIPT } from '@hom3lab/tenant-kit-ui';
import { isFormPost, isSameOrigin } from '@/lib/server/sameOrigin';
import { sessionHandle } from '@/lib/server/sessionHandle';
import { initTelemetry } from '@/lib/server/telemetry';

// Telemetry starts with the server; a failure in it is logged there and never stops the start.
export const init: ServerInit = () => {
  initTelemetry();
};

// These check their own Origin, by their own rule, and answer in their own words (authelia-sso @AC-58, @AC-59).
const OWN_ORIGIN_RULE = new Set([
  '/api/auth/sso/start',
  '/accounts/api/sso/link',
  '/accounts/api/sso/confirm',
  '/api/auth/logout',
]);

// SvelteKit's own check is off (vite.config.ts): it answers before any handler. A form post from another
// origin is refused here; a missing Origin or an invalid APP_URL lets it through, so neither blocks sign-in.
const formOrigin: Handle = ({ event, resolve }) => {
  const { request, url } = event;
  const refused =
    isFormPost(request) &&
    !OWN_ORIGIN_RULE.has(url.pathname) &&
    !isSameOrigin(request, 'if_present');
  if (refused) return new Response('Cross-site form posts are not accepted', { status: 403 });
  return resolve(event);
};

// The server renders the theme cookie into data-theme; the script first in <head> resolves auto before first
// paint. A page is never cached: it is one person's, and a sign-in page must not be served stale.
const page: Handle = async ({ event, resolve }) => {
  const theme = readTheme(event.request.headers.get('cookie') ?? '');
  const response = await resolve(event, {
    transformPageChunk: ({ html }) =>
      html
        .replace('%theme%', theme)
        .replace('%themeColor%', __UI_THEME_BACKGROUND_HEX__)
        .replace('<head>', `<head><script>${THEME_RESOLVE_SCRIPT}</script>`),
  });
  if (response.headers.get('content-type')?.startsWith('text/html')) {
    response.headers.set('cache-control', 'private, no-store');
    // Sign-in reaches the approval page by client navigation, so every /auth/ document carries this.
    if (event.url.pathname.startsWith('/auth/')) {
      response.headers.set('content-security-policy', "frame-ancestors 'none'");
    }
  }
  return response;
};

export const handle: Handle = sequence(formOrigin, sessionHandle, page);
