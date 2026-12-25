'use strict';
// Post-build gate chained into `pnpm build`: fails the build when the emitted CSS is not the selected theme's
// (features 307 and 391). Dependency-free: CI also runs it on a host with no `pnpm install`.

const fs = require('fs');
const path = require('path');
const {
  resolveUiTheme,
  THEME_BLOCKS,
  themeDeclarations,
  cssDeclarations,
  colorLiterals,
  cssColorToSrgb,
  colorsEqual,
} = require('./uiTheme.cjs');
const { TOKENS, themeTokens } = require('./palette.cjs');

const THEMES = ['staging', 'production'];
const NON_LITERAL = /var\(|calc\(/;
const modeOf = (block) => (block === 'light' ? 'light' : 'dark');
// A token is declared by the kit's defaults and then by the theme, so at most twice in one block of one file.
const MAX_DECLARATIONS = 2;

/** N: each colour a token has in one theme and not in the other, in either mode. */
function nonSharedTokens() {
  const N = [];
  for (const mode of ['light', 'dark']) {
    const [staging, production] = THEMES.map((t) => themeTokens(t, mode));
    for (const name of TOKENS) {
      if (colorsEqual(staging.get(name), production.get(name))) continue;
      for (const [theme, tokens] of [
        ['staging', staging],
        ['production', production],
      ]) {
        N.push({ theme, mode, name, color: cssColorToSrgb(tokens.get(name), `${theme} ${name}`) });
      }
    }
  }
  return N;
}

/**
 * Check (a): in each of the four theme blocks, the last declaration of each token is the selected theme's
 * value, the tokens of one block stand in one file, and none is declared a third time (a second theme).
 */
function checkSelected(cssFiles, theme) {
  const failures = [];
  const T = new Set(TOKENS);
  const seen = new Map();
  for (const { file, css } of cssFiles) {
    for (const d of themeDeclarations(css)) {
      if (!T.has(d.name) || NON_LITERAL.test(d.value)) continue;
      const key = `${d.block} ${d.name}`;
      if (!seen.has(key)) seen.set(key, []);
      seen.get(key).push({ ...d, file });
    }
  }
  for (const block of THEME_BLOCKS) {
    const want = themeTokens(theme, modeOf(block));
    for (const name of TOKENS) {
      const found = seen.get(`${block} ${name}`) ?? [];
      if (found.length === 0) {
        failures.push(`theme token ${name} is not declared in the ${block} block`);
        continue;
      }
      const files = new Set(found.map((d) => d.file));
      if (files.size > 1) {
        failures.push(
          `theme token ${name} (${block}) is declared in ${[...files].join(' and ')}; the order between files is not defined`,
        );
        continue;
      }
      if (found.length > MAX_DECLARATIONS) {
        failures.push(
          `theme token ${name} (${block}) is declared ${found.length} times in ${found[0].file}; more than one theme is bundled`,
        );
      }
      const last = found[found.length - 1];
      const where = `${last.file}:${last.valueOffset}`;
      let got;
      try {
        got = cssColorToSrgb(last.value, where);
      } catch {
        failures.push(`unparseable token value ${last.value} at ${where}`);
        continue;
      }
      if (!colorsEqual(got, want.get(name))) {
        failures.push(
          `theme token ${name} (${block}) at ${where} is ${last.value}, expected ${theme} value ${want.get(name)}`,
        );
      }
    }
  }
  return failures;
}

/** Check (b): no colour literal outside a token's own declaration equals a colour only one theme has. */
function checkHardcoded(cssFiles, N) {
  const failures = [];
  const T = new Set(TOKENS);
  for (const { file, css } of cssFiles) {
    for (const d of cssDeclarations(css)) {
      if (T.has(d.name) && !NON_LITERAL.test(d.value)) continue;
      for (const lit of colorLiterals(d.value, d.valueOffset)) {
        const where = `${file}:${lit.offset}`;
        let color;
        try {
          color = cssColorToSrgb(lit.text, where);
        } catch (err) {
          failures.push(err.message);
          continue;
        }
        const hit = N.find((n) => colorsEqual(color, n.color));
        if (hit) {
          failures.push(
            `colour literal ${lit.text} at ${where} equals ${hit.theme} ${hit.mode} ${hit.name}; use the theme token`,
          );
        }
      }
    }
  }
  return failures;
}

/** All failures for the emitted `cssFiles` ({file, css}) built for `theme`. */
function checkBundle(cssFiles, theme) {
  resolveUiTheme(theme);
  return [...checkSelected(cssFiles, theme), ...checkHardcoded(cssFiles, nonSharedTokens())];
}

// Where Vite puts the browser's CSS, from the service directory.
const DEFAULT_CSS_DIR = path.join('.svelte-kit', 'output', 'client', '_app', 'immutable', 'assets');

function main(argv) {
  const at = argv.indexOf('--css-dir');
  const dir = path.resolve(at === -1 ? DEFAULT_CSS_DIR : argv[at + 1]);
  const theme = resolveUiTheme(process.env.UI_THEME);
  const files = fs.existsSync(dir)
    ? fs
        .readdirSync(dir, { recursive: true })
        .map(String)
        .filter((f) => f.endsWith('.css'))
        .sort()
    : [];
  if (files.length === 0) {
    console.error(`checkThemeBundle: no CSS under ${dir}`);
    return 1;
  }
  const cssFiles = files.map((f) => ({ file: f, css: fs.readFileSync(path.join(dir, f), 'utf8') }));
  const failures = checkBundle(cssFiles, theme);
  if (failures.length > 0) {
    for (const f of failures) console.error(`checkThemeBundle: ${f}`);
    return 1;
  }
  console.log(`checkThemeBundle: ${theme} bundle OK (${files.length} css files)`);
  return 0;
}

if (require.main === module) process.exitCode = main(process.argv.slice(2));

module.exports = { checkBundle, main, nonSharedTokens, DEFAULT_CSS_DIR };
