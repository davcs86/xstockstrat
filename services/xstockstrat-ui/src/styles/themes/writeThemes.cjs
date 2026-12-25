'use strict';
// Writes staging.css and production.css from palette.cjs. Run with `pnpm themes`; a test fails when a file drifts.
const fs = require('fs');
const path = require('path');
const { renderThemeCss } = require('./palette.cjs');

for (const theme of ['staging', 'production']) {
  fs.writeFileSync(path.join(__dirname, `${theme}.css`), renderThemeCss(theme));
}
