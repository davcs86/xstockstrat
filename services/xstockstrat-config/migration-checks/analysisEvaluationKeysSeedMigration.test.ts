import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { findOne, splitStatements } from './migrationSql.ts';

const SUFFIX = '_analysis_evaluation_keys';
const ACTOR = 'system:config-migration-feature-strategy-eval-projection';
const HEAD =
  'INSERT INTO config.config_values (namespace, key, value_type, value_data, description, ' +
  'default_value, consuming_service, updated_by, environment, user_id) VALUES ';
const CONFLICT = " ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING";

const SEEDED: { key: string; type: 'bool' | 'string'; value: string }[] = [
  { key: 'pipeline.evaluation_enabled', type: 'bool', value: 'true' },
  { key: 'projection.read_source', type: 'string', value: 'legacy' },
];

// One VALUES tuple in HEAD's column order: key, type, value, description, default, environment.
const ROW = new RegExp(
  `\\('analysis', '([a-z_.]+)', '(bool|string)', '([0-9a-z]+)', '((?:[^']|'')*)', '([0-9a-z]+)', ` +
    `'xstockstrat-analysis', '${ACTOR}', '([a-z]+)', NULL\\)`,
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

describe('analysis strategy evaluation seed migration', () => {
  it('the up is one insert-if-absent INSERT into config.config_values', () => {
    const insert = only('up');
    assert.ok(insert.startsWith(HEAD), `unexpected INSERT head: ${insert.slice(0, 120)}`);
    assert.ok(insert.endsWith(CONFLICT), 'the seed must end ON CONFLICT ... DO NOTHING');
  });

  it('seeds each of the two keys once per environment with its type and value', () => {
    const matched = rows();
    const seen = matched.map((m) => `${m[1]}/${m[2]}/${m[3]}/${m[5]}/${m[6]}`).sort();
    const want = SEEDED.flatMap((s) =>
      ['production', 'staging'].map((env) => `${s.key}/${s.type}/${s.value}/${s.value}/${env}`),
    ).sort();
    assert.deepEqual(seen, want);
    for (const m of matched)
      assert.ok(m[4].trim().length > 0, `${m[1]}/${m[6]} has no description`);
  });

  it('the stored keys are namespace-relative', () => {
    assert.ok(!only('up').includes("'analysis."), 'a stored key repeats its namespace');
  });

  it('the read-source description names both values and ListOpportunities', () => {
    for (const m of rows().filter((r) => r[1] === 'projection.read_source')) {
      for (const word of ['legacy', 'projection', 'ListOpportunities']) {
        assert.ok(m[4].includes(word), `${m[6]} description lacks ${word}`);
      }
    }
  });

  it('the down is one DELETE of exactly the untouched seed rows', () => {
    const del = only('down');
    assert.match(del, /^DELETE FROM config\.config_values WHERE /);
    for (const clause of [
      "namespace = 'analysis'",
      "environment IN ('staging', 'production')",
      'user_id IS NULL',
      `updated_by = '${ACTOR}'`,
      ...SEEDED.map((s) => `(key = '${s.key}' AND value_data = '${s.value}')`),
    ]) {
      assert.ok(del.includes(clause), `the DELETE is not restricted by ${clause}`);
    }
    assert.match(del, /AND \(\(key = .* OR \(key = .*\)\)$/, 'the OR must be parenthesized');
  });
});
