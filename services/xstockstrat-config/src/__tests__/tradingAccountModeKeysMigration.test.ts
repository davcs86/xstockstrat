import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { onlyStatement, SEED_INSERT_HEAD, SEED_ON_CONFLICT } from './migrationSql';

const SUFFIX = '_trading_account_mode_keys';
const ACTOR = 'system:config-migration-feature-321';
const RESTORED: Record<string, string> = { staging: 'true', production: 'false' };

// One VALUES tuple in SEED_INSERT_HEAD's column order; captures value_data, default_value and environment.
const ROW = new RegExp(
  `\\('trading', 'broker\\.paper', 'bool', '(true|false)', '(?:[^']|'')+', '(true|false)', ` +
    `'xstockstrat-trading', '${ACTOR}', '([a-z]+)', NULL\\)`,
  'g',
);

describe('trading account-mode keys migration (@AC-9)', () => {
  it('the up is one DELETE of broker.paper in the trading namespace, every environment and user', () => {
    assert.equal(
      onlyStatement(SUFFIX, 'up'),
      "DELETE FROM config.config_values WHERE namespace = 'trading' AND key = 'broker.paper'",
    );
  });

  it('the down re-inserts the two 059 rows if absent: staging true, production false', () => {
    const insert = onlyStatement(SUFFIX, 'down');
    assert.ok(insert.startsWith(SEED_INSERT_HEAD), `unexpected INSERT head: ${insert.slice(0, 120)}`);
    assert.ok(insert.endsWith(SEED_ON_CONFLICT), 'the restore must end ON CONFLICT ... DO NOTHING');
    const values = insert.slice(SEED_INSERT_HEAD.length, insert.length - SEED_ON_CONFLICT.length);
    const rows = [...values.matchAll(ROW)];
    assert.equal(
      rows.map((m) => m[0]).join(', '),
      values,
      'every tuple must match the 059 seed row shape',
    );
    assert.deepEqual(rows.map((m) => m[3]).sort(), ['production', 'staging']);
    for (const m of rows) {
      assert.equal(m[1], RESTORED[m[3]], `${m[3]} value_data`);
      assert.equal(m[2], RESTORED[m[3]], `${m[3]} default_value`);
    }
  });
});
