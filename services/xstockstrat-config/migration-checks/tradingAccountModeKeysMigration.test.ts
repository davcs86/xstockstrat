import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  findOne,
  onlyStatement,
  SEED_INSERT_HEAD,
  SEED_ON_CONFLICT,
  splitStatements,
} from './migrationSql.ts';

const SUFFIX = '_trading_account_mode_keys';
const ACTOR = 'system:config-migration-feature-321';
const RESTORED: Record<string, string> = { staging: 'true', production: 'false' };

// One VALUES tuple in SEED_INSERT_HEAD's column order; captures value_data, default_value and environment.
const ROW = new RegExp(
  `\\('trading', 'broker\\.paper', 'bool', '(true|false)', '(?:[^']|'')+', '(true|false)', ` +
    `'xstockstrat-trading', '${ACTOR}', '([a-z]+)', NULL\\)`,
  'g',
);

// The tuples of one insert-if-absent statement; fails unless every tuple matches row.
function seedTuples(insert: string, row: RegExp): RegExpMatchArray[] {
  assert.ok(insert.startsWith(SEED_INSERT_HEAD), `unexpected INSERT head: ${insert.slice(0, 120)}`);
  assert.ok(insert.endsWith(SEED_ON_CONFLICT), 'the insert must end ON CONFLICT ... DO NOTHING');
  const values = insert.slice(SEED_INSERT_HEAD.length, insert.length - SEED_ON_CONFLICT.length);
  const rows = [...values.matchAll(row)];
  assert.equal(rows.map((m) => m[0]).join(', '), values, 'every tuple must match the seed row shape');
  return rows;
}

describe('trading account-mode keys migration (@AC-9)', () => {
  it('the up is one DELETE of broker.paper in the trading namespace, every environment and user', () => {
    assert.equal(
      onlyStatement(SUFFIX, 'up'),
      "DELETE FROM config.config_values WHERE namespace = 'trading' AND key = 'broker.paper'",
    );
  });

  it('the down re-inserts the two 059 rows if absent: staging true, production false', () => {
    const rows = seedTuples(onlyStatement(SUFFIX, 'down'), ROW);
    assert.deepEqual(rows.map((m) => m[3]).sort(), ['production', 'staging']);
    for (const m of rows) {
      assert.equal(m[1], RESTORED[m[3]], `${m[3]} value_data`);
      assert.equal(m[2], RESTORED[m[3]], `${m[3]} default_value`);
    }
  });
});

const TICKS_SUFFIX = '_trading_reconciliation_unreachable_ticks';
const BOTH_ENVIRONMENTS = ['production', 'staging'];

// Captures the environment of one global row of `key` with value and default `value`, written by `actor`.
function tradingRow(key: string, type: string, value: string, actor: string): RegExp {
  const lit = (t: string) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return new RegExp(
    `\\('trading', '${lit(key)}', '${type}', '${lit(value)}', '(?:[^']|'')+', '${lit(value)}', ` +
      `'xstockstrat-trading', '${actor}', '([a-z]+)', NULL\\)`,
    'g',
  );
}

describe('trading reconciliation keys migration (@AC-9)', () => {
  it('the up retires systemic_threshold_pct everywhere and seeds unreachable_ticks = 10 if absent', () => {
    const [retire, seed, ...rest] = splitStatements(findOne(TICKS_SUFFIX, 'up'));
    assert.deepEqual(rest, [], 'the up must be exactly two statements');
    assert.equal(
      retire,
      "DELETE FROM config.config_values WHERE namespace = 'trading' AND key = 'reconciliation.systemic_threshold_pct'",
    );
    const rows = seedTuples(
      seed,
      tradingRow('reconciliation.unreachable_ticks', 'int', '10', 'system:config-migration-feature-390'),
    );
    assert.deepEqual(rows.map((m) => m[1]).sort(), BOTH_ENVIRONMENTS);
  });

  it('the down deletes only the untouched seed rows and restores the retired key at 0.5', () => {
    const [unseed, restore, ...rest] = splitStatements(findOne(TICKS_SUFFIX, 'down'));
    assert.deepEqual(rest, [], 'the down must be exactly two statements');
    assert.equal(
      unseed,
      "DELETE FROM config.config_values WHERE namespace = 'trading' AND key = 'reconciliation.unreachable_ticks' " +
        "AND environment IN ('staging', 'production') AND user_id IS NULL " +
        "AND updated_by = 'system:config-migration-feature-390' AND value_data = '10'",
    );
    const rows = seedTuples(
      restore,
      tradingRow('reconciliation.systemic_threshold_pct', 'float', '0.5', 'system:config-migration-041'),
    );
    assert.deepEqual(rows.map((m) => m[1]).sort(), BOTH_ENVIRONMENTS);
  });
});
