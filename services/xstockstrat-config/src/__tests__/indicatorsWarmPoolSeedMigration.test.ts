import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { findOne, splitStatements } from './migrationSql';

const SUFFIX = '_indicators_sandbox_warm_pool_key';
const ACTOR = 'system:config-migration-feature-indicators-warm-sandbox-pool';
const HEAD =
  'INSERT INTO config.config_values (namespace, key, value_type, value_data, description, ' +
  'default_value, consuming_service, updated_by, environment, user_id) VALUES ';
const CONFLICT = " ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING";

// One VALUES tuple in HEAD's column order: key, type, value, description, default, environment.
const ROW = new RegExp(
  `\\('indicators', '([a-z_.]+)', '(bool)', '([a-z]+)', '((?:[^']|'')*)', '([a-z]+)', ` +
    `'xstockstrat-indicators', '${ACTOR}', '([a-z]+)', NULL\\)`,
  'g',
);

function only(ext: 'up' | 'down'): string {
  const statements = splitStatements(findOne(SUFFIX, ext));
  assert.equal(statements.length, 1, `the ${ext} must be exactly one statement`);
  return statements[0];
}

function rows() {
  const insert = only('up');
  const values = insert.slice(HEAD.length, insert.length - CONFLICT.length);
  const matched = [...values.matchAll(ROW)];
  assert.equal(
    matched.map((m) => m[0]).join(', '),
    values,
    'every tuple must match the seed row shape',
  );
  return matched;
}

describe('indicators sandbox warm pool seed migration', () => {
  it('the up is one insert-if-absent INSERT into config.config_values', () => {
    const insert = only('up');
    assert.ok(insert.startsWith(HEAD), `unexpected INSERT head: ${insert.slice(0, 120)}`);
    assert.ok(insert.endsWith(CONFLICT), 'the seed must end ON CONFLICT ... DO NOTHING');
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
