import adapter from '@sveltejs/adapter-node';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vite';
import uiTheme from './src/styles/themes/uiTheme.cjs';

const here = (path: string) => fileURLToPath(new URL(path, import.meta.url));
// Unset means staging; any other value than the two themes fails the build here (feature 307 @AC-3).
const theme = uiTheme.resolveUiTheme(process.env.UI_THEME);

export default defineConfig({
  plugins: [
    tailwindcss(),
    sveltekit({
      compilerOptions: {
        runes: ({ filename }) =>
          filename.split(/[/\\]/).includes('node_modules') ? undefined : true,
      },
      adapter: adapter(),
      // Each handler applies its own origin rule (sameOrigin.ts); the built-in check answers before any of them.
      csrf: { trustedOrigins: ['*'] },
    }),
  ],
  define: { __UI_THEME_BACKGROUND_HEX__: JSON.stringify(uiTheme.themeBackgroundHex(theme)) },
  resolve: {
    alias: {
      '@': here('./src'),
      '@theme-tokens': here(`./src/styles/themes/${theme}.css`),
      // The proto package ships CommonJS in dist/; its TypeScript sources bundle for the server and the browser.
      '@xstockstrat/proto': here('../../packages/proto/gen/ts'),
    },
  },
  // The server kit imports $app/server, which resolves only inside the bundle.
  ssr: { noExternal: ['@hom3lab/tenant-kit-server'] },
});
