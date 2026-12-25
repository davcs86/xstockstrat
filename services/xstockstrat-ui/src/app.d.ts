import type { JwtClaims } from '@/lib/server/auth';

declare global {
  /** The build theme's dark page colour, `#rrggbb`: the installed app's chrome (feature 307 @AC-13). */
  const __UI_THEME_BACKGROUND_HEX__: string;

  namespace App {
    interface Locals {
      /** The verified session of this request, or null on a public path. Handlers still call requireSession. */
      session: JwtClaims | null;
      traceId: string;
    }
  }
}

export {};
