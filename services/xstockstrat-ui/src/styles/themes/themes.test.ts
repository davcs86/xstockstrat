import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { CONTRAST_PAIRS, FIXED_TOKENS, PALETTE_TOKENS } from '@hom3lab/tenant-kit-ui/palette';

const req = createRequire(import.meta.url);
const ui = req('./uiTheme.cjs') as {
  THEME_BLOCKS: string[];
  parseThemeTokens: (css: string) => Map<string, Map<string, string>>;
  cssColorToSrgb: (text: string) => { r: number; g: number; b: number; a: number };
  contrastRatio: (x: string, y: string) => number;
  colorsEqual: (x: string, y: string) => boolean;
  themeCssPath: (theme: string) => string;
};
const palette = req('./palette.cjs') as {
  KIT_TOKENS: string[];
  HUE_TOKENS: string[];
  SERIES_TOKENS: string[];
  TOKENS: string[];
  themeTokens: (theme: string, mode: string) => Map<string, string>;
  renderThemeCss: (theme: string) => string;
};
const cv = req('./colorVision.cjs') as {
  pairDistances: (
    colors: string[],
    sim: 'normal' | 'deuteranopia' | 'protanopia',
  ) => { i: number; j: number; adjacent: boolean; dE: number }[];
};
const bundle = req('./checkThemeBundle.cjs') as {
  nonSharedTokens: () => { theme: string; mode: string; name: string; color: object }[];
};

const THEMES = ['staging', 'production'] as const;
const MODES = ['light', 'dark'] as const;
const CASES = THEMES.flatMap((theme) => MODES.map((mode) => [theme, mode] as const));
const read = (theme: string) => readFileSync(ui.themeCssPath(theme), 'utf8');

describe('the theme files are what palette.cjs writes', () => {
  it.each(THEMES)('%s.css is up to date (run `pnpm themes` after editing palette.cjs)', (theme) => {
    expect(read(theme)).toBe(palette.renderThemeCss(theme));
  });

  it.each(THEMES)('%s: the three dark blocks are identical, as the kit requires', (theme) => {
    const blocks = ui.parseThemeTokens(read(theme));
    const dark = [...blocks.get('dark-choice')!.entries()];
    expect(dark).toHaveLength(palette.TOKENS.length);
    expect([...blocks.get('dark-resolved')!.entries()]).toEqual(dark);
    expect([...blocks.get('dark-auto')!.entries()]).toEqual(dark);
    expect([...blocks.get('light')!.keys()]).toEqual(dark.map(([name]) => name));
  });

  it('declares the kit palette tokens, in the kit order, and no fixed kit token', () => {
    expect(palette.KIT_TOKENS).toEqual([...PALETTE_TOKENS]);
    for (const fixed of FIXED_TOKENS) expect(palette.TOKENS, fixed).not.toContain(fixed);
  });
});

describe("the kit's contrast pairs (feature 391 @AC-9)", () => {
  it.each(CASES)('%s %s passes every pair', (theme, mode) => {
    const tokens = palette.themeTokens(theme, mode);
    const failed = CONTRAST_PAIRS.map(([text, surface, min]) => ({
      pair: `${text} on ${surface}`,
      min,
      // The kit's ratio ignores alpha, so a token with alpha would pass on paper and fail on screen.
      ratio: ui.contrastRatio(tokens.get(text)!, tokens.get(surface)!),
    })).filter((p) => p.ratio < p.min);
    expect(failed).toEqual([]);
  });

  it.each(CASES)('%s %s: only --overlay has alpha', (theme, mode) => {
    const translucent = [...palette.themeTokens(theme, mode)]
      .filter(([, value]) => ui.cssColorToSrgb(value).a < 1)
      .map(([name]) => name);
    expect(translucent).toEqual(['--overlay']);
  });
});

describe("the UI's own hue tokens (feature 391 @AC-10)", () => {
  it.each(CASES)('%s %s: each reads as text on the page and on a card (4.5:1)', (theme, mode) => {
    const tokens = palette.themeTokens(theme, mode);
    for (const hue of palette.HUE_TOKENS) {
      for (const surface of ['--background', '--card']) {
        expect(
          ui.contrastRatio(tokens.get(hue)!, tokens.get(surface)!),
          `${hue} on ${surface}`,
        ).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  it.each(MODES)('%s: hue and series tokens are the same in both build themes', (mode) => {
    const [staging, production] = THEMES.map((t) => palette.themeTokens(t, mode));
    for (const name of [...palette.HUE_TOKENS, ...palette.SERIES_TOKENS]) {
      expect(ui.colorsEqual(staging.get(name)!, production.get(name)!), name).toBe(true);
    }
  });
});

describe('series palette (feature 342, now per mode)', () => {
  it.each(CASES)('%s %s: 12 series colours at 3:1 on card and page', (theme, mode) => {
    const tokens = palette.themeTokens(theme, mode);
    expect(palette.SERIES_TOKENS).toHaveLength(12);
    for (const t of palette.SERIES_TOKENS) {
      for (const surface of ['--card', '--background']) {
        expect(
          ui.contrastRatio(tokens.get(t)!, tokens.get(surface)!),
          `${t} on ${surface}`,
        ).toBeGreaterThanOrEqual(3);
      }
    }
  });

  describe.each(MODES)('%s set', (mode) => {
    const values = palette.SERIES_TOKENS.map((t) => palette.themeTokens('staging', mode).get(t)!);

    it.each([
      ['deuteranopia', true, 10],
      ['protanopia', true, 10],
      ['deuteranopia', false, 5],
      ['protanopia', false, 5],
      ['normal', null, 10],
    ] as const)('%s pairs (adjacent: %s) differ by at least %s', (sim, adjacent, floor) => {
      const rows = cv
        .pairDistances(values, sim)
        .filter((r) => adjacent === null || r.adjacent === adjacent);
      const worst = rows.reduce((a, b) => (b.dE < a.dE ? b : a));
      expect(
        worst.dE,
        `worst pair ${worst.i}-${worst.j}: dE ${worst.dE.toFixed(2)} under ${sim}`,
      ).toBeGreaterThanOrEqual(floor);
    });

    it('no series colour equals a colour only one build theme has', () => {
      for (const v of values) {
        for (const n of bundle.nonSharedTokens()) {
          expect(
            ui.colorsEqual(v, n.color as unknown as string),
            `${v} vs ${n.theme} ${n.mode} ${n.name}`,
          ).toBe(false);
        }
      }
    });
  });
});

describe('each build theme keeps its identity', () => {
  it('staging is the warm neutral with an emerald accent; production is blue', () => {
    const hueOf = (value: string) => Number(/oklch\([\d.]+ [\d.]+ ([\d.]+)/.exec(value)![1]);
    for (const mode of MODES) {
      const emerald = hueOf(palette.themeTokens('staging', mode).get('--primary')!);
      const blue = hueOf(palette.themeTokens('production', mode).get('--primary')!);
      expect(emerald, `staging ${mode}`).toBeGreaterThan(150);
      expect(emerald, `staging ${mode}`).toBeLessThan(180);
      expect(blue, `production ${mode}`).toBeGreaterThan(250);
      expect(blue, `production ${mode}`).toBeLessThan(275);
    }
  });

  it("the dark page and card are today's (feature 307), so the installed app's chrome colour holds", () => {
    expect(palette.themeTokens('staging', 'dark').get('--background')).toBe(
      'oklch(0.147 0.004 49.25)',
    );
    expect(palette.themeTokens('production', 'dark').get('--background')).toBe(
      'oklch(0.16 0.022 262)',
    );
  });
});
