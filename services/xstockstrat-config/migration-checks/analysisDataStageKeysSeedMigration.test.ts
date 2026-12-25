import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import { findOne, splitStatements } from './migrationSql.ts';

const SUFFIX = '_analysis_data_stage_keys';
const ACTOR = 'system:config-migration-feature-symbol-data-stage';
const HEAD =
  'INSERT INTO config.config_values (namespace, key, value_type, value_data, description, ' +
  'default_value, consuming_service, updated_by, environment, user_id) VALUES ';
const CONFLICT = " ON CONFLICT (namespace, key, environment, COALESCE(user_id, '')) DO NOTHING";
const AUDIT_COLUMNS =
  'INSERT INTO config.config_audit (namespace, key, old_value, new_value, changed_by, reason, ' +
  'environment, user_id, caller_identity)';

// The stored description of marketdata fundamentals.snapshot_source as seeded by config 030.
const OLD_DESCRIPTION =
  'Live-read serving source for the latest-fundamentals snapshot RPCs (feature 211): "edgar" derives the snapshot from the latest as-reported SEC filing + a live price; "vendor" is the FMP/Finnhub path. Seeded vendor (no serving change at deploy); the live-flip to edgar is the rollout. Unrecognized value → WARN + fail-safe to vendor.';

// Mirrors SCALAR_BOUNDS_REGISTRY: every seed must be writable through SetConfig.
const SEEDED: { key: string; type: 'bool' | 'int'; value: string; bounds?: [number, number] }[] = [
  { key: 'pipeline.data_stage_enabled', type: 'bool', value: 'true' },
  { key: 'pipeline.data_stage_delay_minutes', type: 'int', value: '30', bounds: [5, 360] },
];

// One VALUES tuple in HEAD's column order: key, type, value, description, default, environment.
const ROW = new RegExp(
  `\\('analysis', '([a-z_.]+)', '(bool|int)', '([0-9a-z]+)', '((?:[^']|'')*)', '([0-9a-z]+)', ` +
    `'xstockstrat-analysis', '${ACTOR}', '([a-z]+)', NULL\\)`,
  'g',
);

const sqlLit = (s: string): string => `'${s.replace(/'/g, "''")}'`;

function statements(ext: 'up' | 'down', count: number): string[] {
  const out = splitStatements(findOne(SUFFIX, ext));
  assert.equal(out.length, count, `the ${ext} must be exactly ${count} statements`);
  return out;
}

function setClause(stmt: string): string {
  const m = /\bSET (.*?) WHERE /.exec(stmt);
  assert.ok(m, `no SET … WHERE clause in: ${stmt}`);
  return m[1];
}

function newDescription(): string {
  const set = setClause(statements('up', 2)[1]);
  const m = new RegExp(`THEN '((?:[^']|'')*)' ELSE`).exec(set);
  assert.ok(m, `no CASE … THEN '<new text>' ELSE in: ${set}`);
  return m[1].replace(/''/g, "'");
}

describe('analysis data stage seed migration (feature 368)', () => {
  it('statement 1 is one insert-if-absent INSERT into config.config_values', () => {
    const insert = statements('up', 2)[0];
    assert.ok(insert.startsWith(HEAD), `unexpected INSERT head: ${insert.slice(0, 120)}`);
    assert.ok(insert.endsWith(CONFLICT), 'the seed must end ON CONFLICT ... DO NOTHING');
  });

  it('seeds each of the two keys once per environment with its type and value', () => {
    const insert = statements('up', 2)[0];
    const values = insert.slice(HEAD.length, insert.length - CONFLICT.length);
    const rows = [...values.matchAll(ROW)];
    assert.equal(
      rows.map((m) => m[0]).join(', '),
      values,
      'every tuple must match the seed row shape',
    );
    const seen = rows.map((m) => `${m[1]}/${m[2]}/${m[3]}/${m[5]}/${m[6]}`).sort();
    const want = SEEDED.flatMap((s) =>
      ['production', 'staging'].map((env) => `${s.key}/${s.type}/${s.value}/${s.value}/${env}`),
    ).sort();
    assert.deepEqual(seen, want);
    for (const m of rows) assert.ok(m[4].trim().length > 0, `${m[1]}/${m[6]} has no description`);
  });

  it('the stored keys are namespace-relative', () => {
    assert.ok(
      !statements('up', 2)[0].includes("'analysis.pipeline."),
      'a stored key repeats its namespace',
    );
  });

  it('each seeded int lies inside its SetConfig bounds', () => {
    for (const s of SEEDED) {
      if (!s.bounds) continue;
      const v = Number(s.value);
      assert.ok(v >= s.bounds[0] && v <= s.bounds[1], `${s.key}=${v} outside [${s.bounds}]`);
    }
  });

  it('@AC-21 statement 2 changes only the seeded default and the guarded description, and audits it', () => {
    const stmt = statements('up', 2)[1];
    const set = setClause(stmt);
    assert.equal(
      set,
      `default_value = 'edgar', description = CASE WHEN description = ${sqlLit(OLD_DESCRIPTION)} ` +
        `THEN ${sqlLit(newDescription())} ELSE description END`,
    );
    for (const banned of ['value_data =', 'updated_by', 'update_reason', 'pg_notify']) {
      assert.ok(!stmt.includes(banned), `statement 2 must not contain ${banned}`);
    }
    for (const clause of [
      "namespace = 'marketdata'",
      "key = 'fundamentals.snapshot_source'",
      "default_value = 'vendor'",
    ]) {
      assert.ok(stmt.includes(`${clause}`), `the UPDATE is not restricted by ${clause}`);
    }
    assert.ok(
      stmt.includes(AUDIT_COLUMNS),
      'statement 2 must insert an audit row with the column list',
    );
    assert.match(
      stmt,
      new RegExp(
        `SELECT u\\.namespace, u\\.key, 'vendor', 'edgar', '${ACTOR}', 'metadata: [^']+', u\\.environment, u\\.user_id, NULL FROM u$`,
      ),
      'one audit row per updated row',
    );
  });

  it('the new description states the edgar defaults and the edgar fail-safe', () => {
    const text = newDescription();
    assert.ok(text.includes('fail-safe to edgar'));
    assert.ok(!text.includes('fail-safe to vendor'));
  });

  it('the down restores the default and the description, then deletes exactly the untouched seed rows', () => {
    const [update, del] = statements('down', 2);
    assert.equal(
      setClause(update),
      `default_value = 'vendor', description = CASE WHEN description = ${sqlLit(newDescription())} ` +
        `THEN ${sqlLit(OLD_DESCRIPTION)} ELSE description END`,
    );
    for (const clause of [
      "namespace = 'marketdata'",
      "key = 'fundamentals.snapshot_source'",
      "default_value = 'edgar'",
    ]) {
      assert.ok(update.includes(clause), `the down UPDATE is not restricted by ${clause}`);
    }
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
