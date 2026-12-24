import { svelte } from '@sveltejs/vite-plugin-svelte';
import { fileURLToPath } from 'node:url';
import { defineConfig } from 'vitest/config';

const here = (path: string) => fileURLToPath(new URL(path, import.meta.url));

// Node-environment logic tests only: the server modules and the pure ones. Pages are covered by Playwright.
export default defineConfig({
  // Some pure modules name icon components; the plugin compiles them, here and inside @lucide/svelte.
  plugins: [svelte()],
  // What vite.config.ts defines from the build theme; the staging value, as an unset UI_THEME gives.
  define: { __UI_THEME_BACKGROUND_HEX__: JSON.stringify('#0c0a09') },
  resolve: {
    alias: {
      '@': here('./src'),
      // Inert stand-ins: see src/test/app-stubs.ts.
      '$app/state': here('./src/test/app-stubs.ts'),
      '$app/navigation': here('./src/test/app-stubs.ts'),
      '$app/forms': here('./src/test/app-stubs.ts'),
      '$app/environment': here('./src/test/app-stubs.ts'),
      '@xstockstrat/proto': here('../../packages/proto/gen/ts'),
    },
  },
  test: {
    environment: 'node',
    server: {
      deps: { inline: ['@lucide/svelte', '@hom3lab/tenant-kit-ui', 'bits-ui', 'svelte-sonner'] },
    },
    retry: process.env.CI ? 1 : 0,
    reporters: process.env.CI
      ? ['default', ['json', { outputFile: 'flaky-report/vitest.json' }]]
      : ['default'],
    include: ['src/**/*.test.ts'],
    coverage: {
      provider: 'v8',
      reporter: ['lcov', 'text'],
      // The logic layer; components and browser-only glue live in src/lib/{components,client} and are e2e-covered.
      include: ['src/lib/**'],
      // gRPC plumbing is exercised only by Playwright, not unit tests: it would drag the floor down.
      exclude: [
        'src/lib/server/*Bff.ts',
        'src/lib/server/connectClients.ts',
        'src/lib/server/identity.ts',
        'src/lib/components/**',
        'src/lib/client/**',
        'src/lib/browserClients/**',
        'src/test/**',
      ],
      thresholds: { lines: 40, functions: 40, statements: 40 },
    },
  },
});
