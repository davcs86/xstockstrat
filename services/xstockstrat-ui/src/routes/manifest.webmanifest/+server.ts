import type { RequestHandler } from './$types';

// A route, not a static file: each image serves its own build-time theme colour, revalidated on every load.
export function _GET() {
  const color = __UI_THEME_BACKGROUND_HEX__;
  return Response.json(
    {
      name: 'xstockstrat',
      short_name: 'xstockstrat',
      description: 'Cross Stock Strategies — trading, insights, and configuration',
      display: 'standalone',
      start_url: '/trader',
      scope: '/',
      background_color: color,
      theme_color: color,
      icons: [
        { src: '/icon-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
        { src: '/icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
        { src: '/icon-512-maskable.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
      ],
    },
    { headers: { 'Content-Type': 'application/manifest+json', 'Cache-Control': 'no-cache' } },
  );
}

export const GET: RequestHandler = () => _GET();
