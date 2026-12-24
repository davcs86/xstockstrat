import { expect } from '@playwright/test';
import { test } from '../helpers/test';
import { addAuthCookie } from '../helpers/auth';

/**
 * PWA installability (feature 165, @AC-1). The web app manifest and the service worker must be
 * served publicly from the domain root — NOT behind the auth gate — or a supporting browser can
 * never register the SW or offer "Install app". These assert the manifest shape and that the
 * middleware matcher exclusion is in place (an unauthenticated request is served, not 307'd to login).
 */

test.describe('PWA manifest + service worker', () => {
  test('@AC-1 serves a standalone manifest with 192/512/maskable icons, unauthenticated', async ({
    request,
  }) => {
    const res = await request.get('/manifest.webmanifest');
    expect(res.status()).toBe(200);
    const manifest = await res.json();
    expect(manifest.display).toBe('standalone');
    expect(manifest.start_url).toBe('/trader');

    const sizes = (manifest.icons ?? []).map((i: { sizes: string }) => i.sizes);
    expect(sizes).toContain('192x192');
    expect(sizes).toContain('512x512');
    const purposes = (manifest.icons ?? []).map((i: { purpose?: string }) => i.purpose);
    expect(purposes).toContain('maskable');
  });

  test('@AC-1 serves sw.js publicly with no-cache (not redirected to login)', async ({
    request,
  }) => {
    const res = await request.get('/sw.js', { maxRedirects: 0 });
    expect(res.status()).toBe(200);
    // The middleware would 307-redirect an auth-gated path to /auth/login; a 200 proves the
    // matcher exclusion is in effect.
    expect(res.headers()['cache-control']).toContain('no-cache');
    const body = await res.text();
    expect(body).toContain('addEventListener');
    expect(body).toContain('notificationclick');
  });

  // The root layout registers the worker, so sign-in does too (feature 391 design §4.2).
  for (const path of ['/auth/login', '/accounts/profile']) {
    test(`@AC-1 ${path} registers the worker at the root scope`, async ({ page, baseURL }) => {
      await addAuthCookie(page);
      await page.goto(path);
      const scope = await page.evaluate(async () => (await navigator.serviceWorker.ready).scope);
      expect(scope).toBe(`${baseURL}/`);
    });
  }
});
