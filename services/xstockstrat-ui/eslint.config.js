import js from '@eslint/js';
import prettier from 'eslint-config-prettier';
import svelte from 'eslint-plugin-svelte';
import globals from 'globals';
import ts from 'typescript-eslint';

// DRY guard rail: the propagation header names and the admin bit have one home each.
const literalBan = (selector, name, home) => ({
  selector,
  message: `DRY guard rail: import ${name} from '${home}' instead of inlining it.`,
});
const restricted = [
  'error',
  literalBan("Literal[value='x-user-id']", 'HEADER_USER_ID', '@/lib/headers'),
  literalBan("Literal[value='x-access-scope']", 'HEADER_ACCESS_SCOPE', '@/lib/headers'),
  literalBan("Literal[value='x-trace-id']", 'HEADER_TRACE_ID', '@/lib/headers'),
  literalBan("Literal[raw='0x04']", 'ADMIN_SCOPE', '@/lib/server/auth'),
];

export default ts.config(
  {
    // e2e/ is type-checked and formatted, and was never linted: its specs are rewritten page by page (feature 391).
    ignores: [
      '.svelte-kit/',
      'build/',
      'coverage/',
      'playwright-report/',
      'test-results/',
      'static/',
      'e2e/',
    ],
  },
  js.configs.recommended,
  ...ts.configs.recommended,
  ...svelte.configs.recommended,
  prettier,
  ...svelte.configs.prettier,
  {
    languageOptions: { globals: { ...globals.browser, ...globals.node } },
    rules: {
      // typescript-eslint recommends against no-undef on TypeScript projects.
      'no-undef': 'off',
      '@typescript-eslint/no-explicit-any': 'warn',
      '@typescript-eslint/no-unused-vars': 'error',
      'no-restricted-syntax': restricted,
      // Internal links are plain hrefs: the app has no base path.
      'svelte/no-navigation-without-resolve': 'off',
    },
  },
  {
    files: ['**/*.svelte', '**/*.svelte.ts'],
    languageOptions: { parserOptions: { parser: ts.parser } },
  },
  {
    files: ['src/lib/headers.ts', 'src/lib/server/auth.ts'],
    rules: { 'no-restricted-syntax': 'off' },
  },
  {
    files: ['**/*.cjs'],
    languageOptions: { sourceType: 'commonjs' },
    rules: {
      '@typescript-eslint/no-require-imports': 'off',
      // The plugin's copy of this rule throws on a CommonJS scope (eslint-plugin-svelte 3.24.1).
      'svelte/no-inner-declarations': 'off',
    },
  },
);
