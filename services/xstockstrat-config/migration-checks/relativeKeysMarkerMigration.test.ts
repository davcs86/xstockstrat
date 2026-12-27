// Feature 295: the relative_keys_v1 marker row has one writer.
import { it } from 'node:test';
import assert from 'node:assert/strict';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { MIGRATIONS_DIR } from './migrationSql.ts';

it('exactly one migration writes the relative_keys_v1 marker row, and it is the contract of 040', () => {
  // Other migrations may keep their own latch rows in config_markers; only the alias-activation marker is unique.
  const ups = fs.readdirSync(MIGRATIONS_DIR).filter((f) => /^\d{3}_.*\.up\.sql$/.test(f));
  const writers = ups.filter((f) =>
    /INSERT\s+INTO\s+config\.config_markers\s*\([^)]*\)\s*VALUES\s*\(\s*'relative_keys_v1'/i.test(
      fs.readFileSync(path.join(MIGRATIONS_DIR, f), 'utf8'),
    ),
  );
  assert.strictEqual(writers.length, 1, `marker writers: ${writers.join(', ')}`);
  const head = fs
    .readFileSync(path.join(MIGRATIONS_DIR, writers[0]), 'utf8')
    .split('\n')
    .slice(0, 5)
    .join('\n');
  assert.match(
    head,
    /^-- contract-of: services\/xstockstrat-config\/migrations\/040_config_markers\.up\.sql$/m,
  );
});
