import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { expect, type Page } from '@playwright/test';
import { test } from './helpers/test';
import {
  CONTRAST_PAIRS,
  contrastRatio,
  FIXED_TOKENS,
  PALETTE_TOKENS,
} from '@hom3lab/tenant-kit-ui/palette';
import { BASE_URL as origin } from './helpers/auth';

// Carried over from the kit's generated tenant (feature 391, @AC-9). The palette is the only input a tenant has:
// src/styles/themes may override PALETTE_TOKENS, light and dark, and nothing else. This reads the tokens as the
// built app resolves them (so it runs per build theme), holds every fixed token to the kit's own value and every
// contrast pair of the kit's to WCAG AA, naming the token that breaks either.

type Theme = 'light' | 'dark';

/** The kit's default tokens, as the installed @hom3lab/tenant-kit-ui ships them. */
const KIT_TOKENS = readFileSync(
  createRequire(import.meta.url).resolve('@hom3lab/tenant-kit-ui/tokens.css'),
  'utf8',
);

/**
 * Each token on :root as the browser computes it, so a minified stylesheet and the kit's source compare equal: a
 * fixed token through a property of its kind (a number, a length, a shadow, else a font list), a palette token as a
 * colour, with its sRGB channels for the contrast pairs (null if it is no colour). Runs in the page.
 */
function read({ fixed, palette }: { fixed: readonly string[]; palette: readonly string[] }) {
  const root = getComputedStyle(document.documentElement);
  const probe = document.createElement('div');
  probe.style.position = 'absolute';
  document.documentElement.append(probe);
  const computed = (property: string, value: string) => {
    probe.style.setProperty(property, value);
    const out = getComputedStyle(probe).getPropertyValue(property);
    probe.style.removeProperty(property);
    return out;
  };
  const KINDS = ['flex-grow', 'outline-offset', 'box-shadow', 'font-family'];
  const fixedValues: Record<string, string> = {};
  for (const name of fixed) {
    const value = root.getPropertyValue(name).trim();
    const kind = KINDS.find((property) => CSS.supports(property, value));
    fixedValues[name] = kind ? computed(kind, value) : value;
  }
  const colours: Record<string, { value: string; srgb: [number, number, number] | null }> = {};
  for (const name of palette) {
    const raw = root.getPropertyValue(name).trim();
    let srgb: [number, number, number] | null = null;
    if (raw && CSS.supports('color', raw)) {
      const srgbText = computed('color', `color(from ${raw} srgb r g b)`);
      // The channels, then any alpha, which the pairs do not weigh.
      const m = /^color\(srgb ([^\s)]+) ([^\s)]+) ([^\s)]+)(?: \/ [^\s)]+)?\)$/.exec(srgbText);
      const channels = m ? [Number(m[1]), Number(m[2]), Number(m[3])] : [];
      if (channels.length === 3 && channels.every(Number.isFinite)) {
        srgb = channels as [number, number, number];
      }
    }
    colours[name] = {
      value: raw && CSS.supports('color', raw) ? computed('color', raw) : raw,
      srgb,
    };
  }
  probe.remove();
  return { fixed: fixedValues, colours };
}

const lists = { fixed: [...FIXED_TOKENS], palette: [...PALETTE_TOKENS] };

async function themed(page: Page, theme: Theme) {
  await page.context().addCookies([{ name: 'tenantkit_theme', value: theme, url: origin }]);
  await page.emulateMedia({ colorScheme: theme });
  await page.goto('/auth/login');
  await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
  return page.evaluate(read, lists);
}

/** The kit's values: its tokens.css alone, in the same browser and theme. */
async function kitDefaults(page: Page, theme: Theme) {
  const blank = await page.context().newPage();
  try {
    await blank.emulateMedia({ colorScheme: theme });
    await blank.setContent(
      `<!doctype html><html data-theme="${theme}"><head><style>${KIT_TOKENS}</style></head><body></body></html>`,
    );
    return await blank.evaluate(read, lists);
  } finally {
    await blank.close();
  }
}

/** Each fixed token whose value differs from the kit's. */
function overridden(app: Record<string, string>, kit: Record<string, string>): string[] {
  return FIXED_TOKENS.filter((name) => app[name] !== kit[name]).map(
    (name) => `${name} is "${app[name]}", the kit's is "${kit[name]}"`,
  );
}

/** Each palette token that is not a colour, and each pair under its minimum. */
function belowContrast(colours: Awaited<ReturnType<typeof themed>>['colours']): string[] {
  const problems = PALETTE_TOKENS.filter((name) => colours[name].srgb === null).map(
    (name) => `${name} is "${colours[name].value}", not a colour`,
  );
  for (const [fg, bg, min] of CONTRAST_PAIRS) {
    const [a, b] = [colours[fg].srgb, colours[bg].srgb];
    if (!a || !b) continue;
    const ratio = contrastRatio(a, b);
    if (ratio < min) problems.push(`${fg} on ${bg} is ${ratio.toFixed(2)}:1, under ${min}:1`);
  }
  return problems;
}

// The theme this build was made with, and its own file's values (features 307 and 391).
const themes = createRequire(import.meta.url)('../src/styles/themes/uiTheme.cjs');
const BUILD_THEME: string = themes.resolveUiTheme(process.env.UI_THEME);
const declared = (theme: Theme): Record<string, string> =>
  Object.fromEntries(
    themes
      .parseThemeTokens(readFileSync(themes.themeCssPath(BUILD_THEME), 'utf8'))
      .get(theme === 'light' ? 'light' : 'dark-choice'),
  );

/** The tokens whose value on the page is not the one given, compared as computed colours. Runs in the page. */
function differing(values: Record<string, string>): string[] {
  const root = getComputedStyle(document.documentElement);
  const probe = document.createElement('div');
  document.documentElement.append(probe);
  const colour = (value: string) => {
    probe.style.color = '';
    probe.style.color = value;
    return getComputedStyle(probe).color;
  };
  const out = Object.entries(values)
    .filter(([name, value]) => colour(root.getPropertyValue(name).trim()) !== colour(value))
    .map(([name]) => name);
  probe.remove();
  return out;
}

for (const theme of ['light', 'dark'] as const) {
  test(`${theme}: every fixed token keeps the kit's value`, async ({ page }) => {
    const app = await themed(page, theme);
    const kit = await kitDefaults(page, theme);
    expect(
      overridden(app.fixed, kit.fixed),
      'override only PALETTE_TOKENS in src/styles/themes',
    ).toEqual([]);
  });

  test(`${theme}: the page serves the ${BUILD_THEME} build theme's own values`, async ({
    page,
  }) => {
    await themed(page, theme);
    const values = declared(theme);
    expect(Object.keys(values).length).toBeGreaterThan(PALETTE_TOKENS.length);
    expect(await page.evaluate(differing, values)).toEqual([]);
  });

  test(`${theme}: every palette token is a colour, and every contrast pair is at WCAG AA`, async ({
    page,
  }) => {
    const { colours } = await themed(page, theme);
    expect(belowContrast(colours)).toEqual([]);
  });
}

test('auto on a dark device shows the dark palette, with and without JavaScript', async ({
  browser,
}) => {
  const palette = async (theme: 'auto' | 'dark', javaScriptEnabled: boolean) => {
    const context = await browser.newContext({
      baseURL: origin,
      colorScheme: 'dark',
      javaScriptEnabled,
    });
    try {
      await context.addCookies([{ name: 'tenantkit_theme', value: theme, url: origin }]);
      const page = await context.newPage();
      await page.goto('/auth/login');
      const { colours } = await page.evaluate(read, lists);
      return Object.fromEntries(PALETTE_TOKENS.map((name) => [name, colours[name].value]));
    } finally {
      await context.close();
    }
  };
  const dark = await palette('dark', true);
  // A dark override belongs in all three dark blocks of a theme file: auto resolved by the script, and auto without it.
  expect(await palette('auto', true), 'auto, resolved by the theme script').toEqual(dark);
  expect(await palette('auto', false), 'auto without JavaScript').toEqual(dark);
});

test('an overridden fixed token and a pair under AA are named', async ({ page }) => {
  await themed(page, 'light');
  await page.addStyleTag({
    content: ':root { --radius: 0px; --muted-foreground: var(--background); }',
  });
  const app = await page.evaluate(read, lists);
  const kit = await kitDefaults(page, 'light');
  expect(overridden(app.fixed, kit.fixed)).toEqual([
    expect.stringMatching(/^--radius is "0px", the kit's is /),
  ]);
  expect(belowContrast(app.colours)).toEqual(
    expect.arrayContaining([
      expect.stringMatching(/^--muted-foreground on --background is 1\.00:1, under 4\.5:1$/),
    ]),
  );
});
