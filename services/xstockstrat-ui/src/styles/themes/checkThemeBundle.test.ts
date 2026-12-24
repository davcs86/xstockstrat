import { createRequire } from 'node:module';
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { spawnSync } from 'node:child_process';
import { afterEach, describe, expect, it } from 'vitest';

const req = createRequire(import.meta.url);
const bundle = req('./checkThemeBundle.cjs') as {
  checkBundle: (files: { file: string; css: string }[], theme: string) => string[];
  DEFAULT_CSS_DIR: string;
};
const palette = req('./palette.cjs') as {
  renderThemeCss: (theme: string) => string;
  themeTokens: (theme: string, mode: string) => Map<string, string>;
};

// What the kit's own tokens.css puts before a theme: its defaults for the same names, in the same four blocks.
const kitDefaults = (value = 'oklch(0.5 0 0)') =>
  palette
    .renderThemeCss('staging')
    .replace(/(--(?!series|buy|sell|paper|warning|info)[\w-]+): [^;]+;/g, `$1: ${value};`)
    .replace(/\s*--(series-\d+|buy|sell|paper|warning|info): [^;]+;/g, '');
const built = (theme: string, extra = '') => [
  { file: '0.css', css: `${kitDefaults()}\n${palette.renderThemeCss(theme)}\n${extra}` },
];
const stagingPrimaryDark = palette.themeTokens('staging', 'dark').get('--primary')!;
const productionPrimaryLight = palette.themeTokens('production', 'light').get('--primary')!;

describe('a valid bundle', () => {
  it.each(['staging', 'production'])('%s: the kit defaults, then the theme, passes', (theme) => {
    expect(bundle.checkBundle(built(theme), theme)).toEqual([]);
  });

  it('passes minified: merged dark selectors and percent lightness', () => {
    const min = built('production')[0]
      .css.replace(/\/\*[\s\S]*?\*\//g, '')
      .replace(/\s*([{}:;,])\s*/g, '$1')
      .replace(/'/g, '')
      .replace(/oklch\(0\.(\d+)/g, (_, d: string) => `oklch(${Number(`0.${d}`) * 100}%`);
    expect(bundle.checkBundle([{ file: '0.css', css: min }], 'production')).toEqual([]);
  });
});

describe('check (a): the selected theme wins in every block', () => {
  it('fails a production build that carries the staging values', () => {
    const failures = bundle.checkBundle(built('staging'), 'production');
    expect(failures.some((f) => /--primary \(light\).*expected production value/.test(f))).toBe(
      true,
    );
    expect(failures.some((f) => /--primary \(dark-auto\)/.test(f))).toBe(true);
  });

  it('fails when the kit defaults come after the theme, so they would win', () => {
    const css = `${palette.renderThemeCss('staging')}\n${kitDefaults()}`;
    const failures = bundle.checkBundle([{ file: '0.css', css }], 'staging');
    expect(failures.some((f) => /--background \(light\).*expected staging value/.test(f))).toBe(
      true,
    );
  });

  it('fails when one dark block is missing a token', () => {
    const css = built('staging')[0].css.replace(
      /(:root\[data-resolved='dark'\] \{[\s\S]*?)--ring: [^;]+;/g,
      '$1',
    );
    expect(bundle.checkBundle([{ file: '0.css', css }], 'staging')).toContain(
      'theme token --ring is not declared in the dark-resolved block',
    );
  });

  it('fails when both themes are bundled, even with the selected one last', () => {
    const css = `${kitDefaults()}\n${palette.renderThemeCss('staging')}\n${palette.renderThemeCss('production')}`;
    const failures = bundle.checkBundle([{ file: '0.css', css }], 'production');
    expect(failures.some((f) => /declared 3 times.*more than one theme is bundled/.test(f))).toBe(
      true,
    );
  });

  it('fails when the tokens of a block are split over two files', () => {
    const files = [
      { file: 'a.css', css: kitDefaults() },
      { file: 'b.css', css: palette.renderThemeCss('staging') },
    ];
    expect(
      bundle
        .checkBundle(files, 'staging')
        .some((f) => /order between files is not defined/.test(f)),
    ).toBe(true);
  });

  it('fails a token value that is not a colour', () => {
    const css = built('staging')[0].css.replace(
      '--ring: oklch(0.45 0.06 166.913);',
      '--ring: 4px;',
    );
    expect(
      bundle.checkBundle([{ file: '0.css', css }], 'staging').some((f) => /unparseable/.test(f)),
    ).toBe(true);
  });
});

describe('check (b): no hard-coded colour of one theme, in either build', () => {
  it.each(['staging', 'production'])('%s build: a plain declaration fails', (theme) => {
    for (const literal of [stagingPrimaryDark, productionPrimaryLight]) {
      const failures = bundle.checkBundle(built(theme, `.x{color:${literal}}`), theme);
      expect(failures.some((f) => /colour literal .* use the theme token/.test(f))).toBe(true);
    }
  });

  it('fails a var() fallback and a color-mix operand', () => {
    for (const extra of [
      `.x{color:var(--y, ${stagingPrimaryDark})}`,
      `.x{color:color-mix(in oklab, ${stagingPrimaryDark} 50%, transparent)}`,
    ]) {
      expect(bundle.checkBundle(built('staging', extra), 'staging')).not.toEqual([]);
    }
  });

  it('passes a colour both themes share, and one off by two per channel', () => {
    const shared = palette.themeTokens('staging', 'light').get('--card')!;
    expect(bundle.checkBundle(built('staging', `.x{color:${shared}}`), 'staging')).toEqual([]);
    expect(bundle.checkBundle(built('staging', '.x{color:rgb(2 189 126)}'), 'staging')).toEqual([]);
  });
});

describe('the command', () => {
  const dirs: string[] = [];
  const tmp = () => {
    const dir = mkdtempSync(join(tmpdir(), 'theme-bundle-'));
    dirs.push(dir);
    return dir;
  };
  afterEach(() => dirs.splice(0).forEach((d) => rmSync(d, { recursive: true, force: true })));
  const run = (args: string[], env: Record<string, string>, cwd?: string) =>
    spawnSync(process.execPath, [join(__dirname, 'checkThemeBundle.cjs'), ...args], {
      encoding: 'utf8',
      env: { ...process.env, ...env },
      cwd,
    });

  it('reads CSS recursively under --css-dir and reports the theme', () => {
    const dir = tmp();
    mkdirSync(join(dir, 'nested'));
    writeFileSync(join(dir, 'nested', '0.css'), built('production')[0].css);
    const out = run(['--css-dir', dir], { UI_THEME: 'production' });
    expect(out.stdout).toMatch(/production bundle OK \(1 css files\)/);
    expect(out.status).toBe(0);
  });

  it("defaults to Vite's client assets under the cwd, and fails where there is no CSS", () => {
    const dir = tmp();
    const out = run([], { UI_THEME: 'staging' }, dir);
    expect(out.status).toBe(1);
    expect(out.stderr).toContain(join(dir, bundle.DEFAULT_CSS_DIR));
  });

  it('exits 1 and names the token when the bundle is the other theme', () => {
    const dir = tmp();
    writeFileSync(join(dir, '0.css'), built('staging')[0].css);
    const out = run(['--css-dir', dir], { UI_THEME: 'production' });
    expect(out.status).toBe(1);
    expect(out.stderr).toMatch(/theme token --primary/);
  });

  it('refuses an unknown UI_THEME, naming both themes', () => {
    const out = run(['--css-dir', tmp()], { UI_THEME: 'blue' });
    expect(out.status).not.toBe(0);
    expect(out.stderr).toMatch(/"staging".*"production"/);
  });
});
