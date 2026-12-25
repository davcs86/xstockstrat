'use strict';
// The UI's palette: the tenant kit's 22 palette tokens and the UI's own hue tokens, per build theme and mode.
// The two CSS files are written from this by writeThemes.cjs; edit here, never there. Dependency-free (fs/path).

const KIT_TOKENS = [
  '--background',
  '--foreground',
  '--card',
  '--card-foreground',
  '--popover',
  '--popover-foreground',
  '--primary',
  '--primary-foreground',
  '--secondary',
  '--secondary-foreground',
  '--muted',
  '--muted-foreground',
  '--accent',
  '--accent-foreground',
  '--destructive',
  '--destructive-foreground',
  '--border',
  '--input',
  '--ring',
  '--overlay',
  '--primary-ink',
  '--toast-link',
];
const HUE_TOKENS = ['--buy', '--sell', '--paper', '--warning', '--info'];
const SERIES_TOKENS = Array.from({ length: 12 }, (_, i) => `--series-${i + 1}`);
const TOKENS = [...KIT_TOKENS, ...HUE_TOKENS, ...SERIES_TOKENS];
const MODES = ['light', 'dark'];

// The same in both build themes: what a colour means does not change with the brand.
const HUES = {
  light: {
    '--buy': 'oklch(0.47 0.11 160)',
    '--sell': 'oklch(0.52 0.19 22)',
    '--paper': 'oklch(0.48 0.09 75)',
    '--warning': 'oklch(0.48 0.09 75)',
    '--info': 'oklch(0.48 0.12 245)',
  },
  dark: {
    '--buy': 'hsl(159 52% 54%)',
    '--sell': 'hsl(359 63% 67%)',
    '--paper': 'hsl(43 41% 64%)',
    '--warning': 'hsl(43 41% 64%)',
    '--info': 'oklch(0.78 0.1 235)',
  },
};

// Feature 342's floors hold for each set: 3:1 on card and page, and the colour-vision distances.
const SERIES = {
  light: [
    'rgb(105 15 240)',
    'rgb(255 45 60)',
    'rgb(0 75 150)',
    'rgb(75 90 75)',
    'rgb(75 150 90)',
    'rgb(135 120 225)',
    'rgb(135 105 105)',
    'rgb(135 120 0)',
    'rgb(240 60 135)',
    'rgb(135 30 45)',
    'rgb(45 150 165)',
    'rgb(135 75 15)',
  ],
  dark: [
    'rgb(135 240 30)',
    'rgb(165 0 255)',
    'rgb(255 150 165)',
    'rgb(165 90 0)',
    'rgb(60 210 255)',
    'rgb(0 135 105)',
    'rgb(105 240 210)',
    'rgb(165 150 0)',
    'rgb(15 120 150)',
    'rgb(240 225 165)',
    'rgb(210 45 90)',
    'rgb(120 150 255)',
  ],
};

const KIT = {
  staging: {
    light: {
      '--background': 'oklch(0.985 0.002 75)',
      '--foreground': 'oklch(0.147 0.004 49.25)',
      '--card': 'oklch(1 0 0)',
      '--card-foreground': 'oklch(0.147 0.004 49.25)',
      '--popover': 'oklch(1 0 0)',
      '--popover-foreground': 'oklch(0.147 0.004 49.25)',
      '--primary': 'oklch(0.432 0.095 166.913)',
      '--primary-foreground': 'oklch(0.979 0.021 166.113)',
      '--secondary': 'oklch(0.96 0.004 75)',
      '--secondary-foreground': 'oklch(0.216 0.006 56.043)',
      '--muted': 'oklch(0.96 0.004 75)',
      '--muted-foreground': 'oklch(0.5 0.012 56.259)',
      '--accent': 'oklch(0.95 0.03 166.113)',
      '--accent-foreground': 'oklch(0.262 0.051 172.552)',
      '--destructive': 'oklch(0.53 0.2 27)',
      '--destructive-foreground': 'oklch(0.985 0 0)',
      '--border': 'oklch(0.9 0.005 56.259)',
      '--input': 'oklch(0.62 0.012 56.259)',
      '--ring': 'oklch(0.45 0.06 166.913)',
      '--overlay': 'oklch(0 0 0 / 50%)',
      '--primary-ink': 'oklch(0.378 0.077 168.94)',
      '--toast-link': 'oklch(0.845 0.143 164.978)',
    },
    dark: {
      '--background': 'oklch(0.147 0.004 49.25)',
      '--foreground': 'oklch(0.985 0.001 106.423)',
      '--card': 'oklch(0.216 0.006 56.043)',
      '--card-foreground': 'oklch(0.985 0.001 106.423)',
      '--popover': 'oklch(0.216 0.006 56.043)',
      '--popover-foreground': 'oklch(0.985 0.001 106.423)',
      '--primary': 'oklch(0.696 0.17 162.48)',
      '--primary-foreground': 'oklch(0.262 0.051 172.552)',
      '--secondary': 'oklch(0.274 0.006 286.033)',
      '--secondary-foreground': 'oklch(0.985 0 0)',
      '--muted': 'oklch(0.268 0.007 34.298)',
      '--muted-foreground': 'oklch(0.709 0.01 56.259)',
      '--accent': 'oklch(0.268 0.007 34.298)',
      '--accent-foreground': 'oklch(0.985 0.001 106.423)',
      '--destructive': 'oklch(0.704 0.191 22.216)',
      '--destructive-foreground': 'oklch(0.147 0.004 49.25)',
      '--border': 'oklch(0.3 0.006 56.043)',
      '--input': 'oklch(0.5 0.01 56.259)',
      '--ring': 'oklch(0.553 0.013 58.071)',
      '--overlay': 'oklch(0 0 0 / 70%)',
      '--primary-ink': 'oklch(0.845 0.143 164.978)',
      '--toast-link': 'oklch(0.432 0.095 166.913)',
    },
  },
  production: {
    light: {
      '--background': 'oklch(0.985 0.004 255)',
      '--foreground': 'oklch(0.16 0.022 262)',
      '--card': 'oklch(1 0 0)',
      '--card-foreground': 'oklch(0.16 0.022 262)',
      '--popover': 'oklch(1 0 0)',
      '--popover-foreground': 'oklch(0.16 0.022 262)',
      '--primary': 'oklch(0.45 0.17 262)',
      '--primary-foreground': 'oklch(0.985 0.01 262)',
      '--secondary': 'oklch(0.955 0.008 258)',
      '--secondary-foreground': 'oklch(0.22 0.026 262)',
      '--muted': 'oklch(0.955 0.008 258)',
      '--muted-foreground': 'oklch(0.5 0.03 258)',
      '--accent': 'oklch(0.94 0.025 262)',
      '--accent-foreground': 'oklch(0.22 0.06 264)',
      '--destructive': 'oklch(0.53 0.2 27)',
      '--destructive-foreground': 'oklch(0.985 0 0)',
      '--border': 'oklch(0.9 0.012 260)',
      '--input': 'oklch(0.62 0.03 260)',
      '--ring': 'oklch(0.45 0.12 262)',
      '--overlay': 'oklch(0 0 0 / 50%)',
      '--primary-ink': 'oklch(0.4 0.16 262)',
      '--toast-link': 'oklch(0.8 0.1 262)',
    },
    dark: {
      '--background': 'oklch(0.16 0.022 262)',
      '--foreground': 'oklch(0.975 0.006 250)',
      '--card': 'oklch(0.22 0.026 262)',
      '--card-foreground': 'oklch(0.975 0.006 250)',
      '--popover': 'oklch(0.22 0.026 262)',
      '--popover-foreground': 'oklch(0.975 0.006 250)',
      '--primary': 'oklch(0.63 0.16 262)',
      '--primary-foreground': 'oklch(0.16 0.04 264)',
      '--secondary': 'oklch(0.27 0.02 260)',
      '--secondary-foreground': 'oklch(0.985 0 0)',
      '--muted': 'oklch(0.265 0.02 258)',
      '--muted-foreground': 'oklch(0.72 0.02 255)',
      '--accent': 'oklch(0.285 0.03 262)',
      '--accent-foreground': 'oklch(0.975 0.006 250)',
      '--destructive': 'oklch(0.704 0.191 22.216)',
      '--destructive-foreground': 'oklch(0.16 0.022 262)',
      '--border': 'oklch(0.33 0.03 260)',
      '--input': 'oklch(0.52 0.04 260)',
      '--ring': 'oklch(0.62 0.12 262)',
      '--overlay': 'oklch(0 0 0 / 70%)',
      '--primary-ink': 'oklch(0.8 0.1 262)',
      '--toast-link': 'oklch(0.45 0.17 262)',
    },
  },
};

/** Every token of a theme in a mode, as a Map in declaration order. */
function themeTokens(theme, mode) {
  const kit = KIT[theme]?.[mode];
  if (!kit) throw new Error(`no palette for ${theme} ${mode}`);
  const map = new Map(KIT_TOKENS.map((t) => [t, kit[t]]));
  for (const t of HUE_TOKENS) map.set(t, HUES[mode][t]);
  SERIES_TOKENS.forEach((t, i) => map.set(t, SERIES[mode][i]));
  return map;
}

const block = (tokens, indent) => [...tokens].map(([t, v]) => `${indent}${t}: ${v};`).join('\n');

/** The theme's CSS: light on :root, and dark three times, as the kit's own tokens.css is (PALETTE.md §1). */
function renderThemeCss(theme) {
  const light = themeTokens(theme, 'light');
  const dark = themeTokens(theme, 'dark');
  return `/* Written by writeThemes.cjs from palette.cjs: edit that file, then run \`pnpm themes\`. */
:root {
${block(light, '  ')}
}
:root[data-theme='dark'] {
${block(dark, '  ')}
}
:root[data-resolved='dark'] {
${block(dark, '  ')}
}
@media (prefers-color-scheme: dark) {
  :root:not([data-theme='light']) {
${block(dark, '    ')}
  }
}
`;
}

module.exports = {
  KIT_TOKENS,
  HUE_TOKENS,
  SERIES_TOKENS,
  TOKENS,
  MODES,
  themeTokens,
  renderThemeCss,
};
