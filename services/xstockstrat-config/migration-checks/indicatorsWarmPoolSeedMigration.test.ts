import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { SEED_INSERT_HEAD, SEED_ON_CONFLICT, onlyStatement, seedRows } from './migrationSql.ts';

const SUFFIX = '_indicators_sandbox_warm_pool_key';
const ACTOR = 'system:config-migration-feature-indicators-warm-sandbox-pool';

// One VALUES tuple in SEED_INSERT_HEAD order: key, type, value, description, default, environment.
const ROW = new RegExp(
  `\\('indicators', '([a-z_.]+)', '(bool)', '([a-z]+)', '((?:[^']|'')*)', '([a-z]+)', ` +
    `'xstockstrat-indicators', '${ACTOR}', '([a-z]+)', NULL\\)`,
  'g',
);

const only = (ext: 'up' | 'down') => onlyStatement(SUFFIX, ext);
const rows = () => seedRows(SUFFIX, ROW);

describe('indicators sandbox warm pool seed migration', () => {
  it('the up is one insert-if-absent INSERT into config.config_values', () => {
    const insert = only('up');
    assert.ok(
      insert.startsWith(SEED_INSERT_HEAD),
      `unexpected INSERT head: ${insert.slice(0, 120)}`,
    );
    assert.ok(insert.endsWith(SEED_ON_CONFLICT), 'the seed must end ON CONFLICT ... DO NOTHING');
  });

  it('seeds the switch off once per environment with a description', () => {
    const matched = rows();
    const seen = matched.map((m) => `${m[1]}/${m[2]}/${m[3]}/${m[5]}/${m[6]}`).sort();
    assert.deepEqual(seen, [
      'sandbox.warm_pool_enabled/bool/false/false/production',
      'sandbox.warm_pool_enabled/bool/false/false/staging',
    ]);
    for (const m of matched)
      assert.ok(m[4].trim().length > 0, `${m[1]}/${m[6]} has no description`);
  });

  it('the stored key is namespace-relative', () => {
    assert.ok(!only('up').includes("'indicators.sandbox."), 'a stored key repeats its namespace');
  });

  it('the down is one DELETE of exactly the untouched seed rows', () => {
    const del = only('down');
    assert.match(del, /^DELETE FROM config\.config_values WHERE /);
    for (const clause of [
      "namespace = 'indicators'",
      "key = 'sandbox.warm_pool_enabled'",
      "environment IN ('staging', 'production')",
      'user_id IS NULL',
      `updated_by = '${ACTOR}'`,
      "value_data = 'false'",
    ]) {
      assert.ok(del.includes(clause), `the DELETE is not restricted by ${clause}`);
    }
  });
});
