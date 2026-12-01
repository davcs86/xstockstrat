/**
 * Server-side scalar-bounds enforcement for analysis.scoring.signal_decay_half_life_hours
 * (feature 161). Same in-process loopback gRPC harness as tradingStateValidation.test.ts — a real
 * grpc.Server + real service definition + real impl, dialled by the generated client with real
 * Metadata, so the guard is proven end-to-end over the wire (the fails.md 2026-07-27 rationale).
 *
 * The decay value is written as `floatVal` — the shape the agent's set_config actually sends. This
 * is the round-3 fail-open regression guard: a string-only bounds read would coerce a float_val to
 * '' → Number('') === 0 → pass unchecked, so an out-of-range floatVal that is REJECTED proves the
 * guard parses the float_val (via extractValueData), not string_val only.
 *
 * The recording pool returns a row for the existence SELECT so every case reaches the bounds guard
 * in front of an already-registered key, not confounded by the existence gate (feature 091).
 */
import { describe, it, before, after, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import * as grpc from '@grpc/grpc-js';

import { HEADER_ACCESS_SCOPE, HEADER_USER_ID } from '../grpc/authz';
import { ConfigServiceImpl } from '../grpc/configServiceImpl';
import { createConfigServiceDefinition } from '../grpc/serviceDefinition';

function md(pairs: Record<string, string>): grpc.Metadata {
  const m = new grpc.Metadata();
  for (const [k, v] of Object.entries(pairs)) m.set(k, v);
  return m;
}

const NS = 'analysis';
const KEY = 'scoring.signal_decay_half_life_hours';

describe('signal_decay_half_life_hours write-time scalar bounds', () => {
  let server: grpc.Server;
  let client: any;
  let queries: { sql: string; params?: unknown[] }[] = [];
  // Stored global rows the cross-key sibling read sees; empty by default so other cases are untouched.
  let siblingRows: { namespace: string; key: string; value_data: string }[] = [];
  let siblingReadFails = false;
  const SIBLING_READ = 'SELECT namespace, key, value_data';

  function insertQuery() {
    return queries.find((q) => q.sql.includes('INSERT INTO config.config_values'));
  }

  function siblingQueries() {
    return queries.filter((q) => q.sql.includes(SIBLING_READ));
  }

  beforeEach(() => {
    siblingRows = [];
    siblingReadFails = false;
  });

  before(async () => {
    const recordingPool: any = {
      query: async (sql: string, params?: unknown[]) => {
        queries.push({ sql, params });
        if (sql.includes('SELECT key, is_secret FROM config.config_values')) {
          return { rows: [{ key: params?.[1], is_secret: false }] }; // registered, non-secret
        }
        if (sql.includes(SIBLING_READ)) {
          if (siblingReadFails) throw new Error('sibling read failed');
          const wanted = (params?.[1] ?? []) as string[];
          return { rows: siblingRows.filter((r) => wanted.includes(`${r.namespace}.${r.key}`)) };
        }
        return { rows: [] };
      },
      connect: async () => ({ query: async () => {}, on: () => {} }),
    };

    server = new grpc.Server();
    server.addService(
      createConfigServiceDefinition(),
      new ConfigServiceImpl(recordingPool) as unknown as grpc.UntypedServiceImplementation,
    );
    const port: number = await new Promise((resolve, reject) => {
      server.bindAsync('127.0.0.1:0', grpc.ServerCredentials.createInsecure(), (err, p) =>
        err ? reject(err) : resolve(p),
      );
    });
    const { ConfigServiceClient } = await import('@xstockstrat/proto/config/v1/config');
    client = new ConfigServiceClient(`127.0.0.1:${port}`, grpc.credentials.createInsecure());
  });

  after(() => {
    client?.close();
    server?.forceShutdown();
  });

  function setConfig(
    value: Record<string, unknown>,
    key = KEY,
    namespace = NS,
    opts: { userId?: string; admin?: boolean } = {},
  ) {
    const request = { namespace, key, value, author: 'tester', reason: 'bounds test', userId: opts.userId ?? '' };
    const metadata = md(
      opts.admin === false
        ? { [HEADER_USER_ID]: 'tester' }
        : { [HEADER_ACCESS_SCOPE]: '7', [HEADER_USER_ID]: 'tester' }, // admin scope for a global write
    );
    return new Promise<{ err: any; res: any }>((resolve) => {
      client.setConfig(request, metadata, (err: any, res: any) => resolve({ err, res }));
    });
  }

  it('accepts the min boundary 0 (disable decay) without create_key — AC-7', async () => {
    queries = [];
    const { err } = await setConfig({ floatVal: 0 });
    assert.equal(err, null, '0 is valid (min inclusive) — never a falsy-zero trap');
    assert.ok(insertQuery(), 'the INSERT must run for a valid value');
  });

  it('accepts a valid mid-range value 720', async () => {
    queries = [];
    const { err } = await setConfig({ floatVal: 720 });
    assert.equal(err, null);
    assert.ok(insertQuery());
  });

  it('rejects an above-max value 9000 with INVALID_ARGUMENT and writes nothing — AC-11', async () => {
    // Round-3 fail-open guard: a string-only read would coerce this float_val to 0 and pass.
    queries = [];
    const { err } = await setConfig({ floatVal: 9000 });
    assert.ok(err, 'expected a gRPC error for an out-of-range value');
    assert.equal(err.code, grpc.status.INVALID_ARGUMENT);
    assert.match(err.details ?? err.message, /\[0, 8760\]/);
    assert.equal(insertQuery(), undefined, 'no INSERT may run for an out-of-range value');
  });

  it('rejects a negative value -1 and writes nothing — AC-12', async () => {
    queries = [];
    const { err } = await setConfig({ floatVal: -1 });
    assert.ok(err);
    assert.equal(err.code, grpc.status.INVALID_ARGUMENT);
    assert.match(err.details ?? err.message, /\[0, 8760\]/);
    assert.equal(insertQuery(), undefined);
  });

  it('rejects a non-numeric value and writes nothing — AC-12', async () => {
    queries = [];
    const { err } = await setConfig({ stringVal: 'abc' });
    assert.ok(err, 'a non-numeric write to a scalar-bounded key must be rejected (NaN)');
    assert.equal(err.code, grpc.status.INVALID_ARGUMENT);
    assert.match(err.details ?? err.message, /\[0, 8760\]/);
    assert.equal(insertQuery(), undefined);
  });

  it('does not affect writes to a different, unbounded key', async () => {
    queries = [];
    const { err } = await setConfig({ floatVal: 99999 }, 'scoring.some_other_key');
    assert.equal(err, null, 'an unbounded key must be unaffected by the scalar-bounds guard');
    assert.ok(insertQuery());
  });

  // feature 177 FR-1: analysis.readiness.stale_after_seconds bounded [0, 86399] so a served-stale
  // readiness verdict never crosses a daily-bar boundary.
  const READINESS_KEY = 'readiness.stale_after_seconds';

  it('accepts readiness.stale_after_seconds = 0 (always stale) and = 86399 (max)', async () => {
    queries = [];
    assert.equal((await setConfig({ intVal: 0 }, READINESS_KEY)).err, null, '0 is valid (min inclusive)');
    assert.ok(insertQuery());
    queries = [];
    assert.equal((await setConfig({ intVal: 86399 }, READINESS_KEY)).err, null, '86399 is the inclusive max');
    assert.ok(insertQuery());
  });

  it('rejects readiness.stale_after_seconds = 86400 (crosses the daily-bar boundary)', async () => {
    queries = [];
    const { err } = await setConfig({ intVal: 86400 }, READINESS_KEY);
    assert.ok(err, 'expected a gRPC error for an out-of-range value');
    assert.equal(err.code, grpc.status.INVALID_ARGUMENT);
    assert.match(err.details ?? err.message, /\[0, 86399\]/);
    assert.equal(insertQuery(), undefined, 'no INSERT may run for an out-of-range value');
  });

  // feature 182: the analysis.readiness_materializer.* write-bounds. Since feature 296 the stored `key`
  // column is namespace-relative and a prefixed request key is refused before the bounds lookup, so the
  // requests are sent relative, exactly as config-ui echoes the DB `key` column.
  const RM_REFRESH = 'readiness_materializer.refresh_hour_utc'; // [0,23]
  const RM_WINDOW = 'readiness_materializer.valid_window_hours'; // [1,168]
  const RM_CONC = 'readiness_materializer.max_concurrent_bars_fetches'; // [1,5]
  const RM_ENABLED = 'readiness_materializer.enabled'; // bool, unbounded

  it('accepts in-bounds readiness_materializer tuning writes without create_key — AC-7, AC-5', async () => {
    // AC-5: the request carries no create_key; reaching the INSERT proves the registered (seeded) row
    // satisfies the existence gate — the recording pool's {is_secret:false} row models the seed.
    queries = [];
    assert.equal((await setConfig({ intVal: 6 }, RM_REFRESH)).err, null, 'refresh_hour_utc=6 in [0,23]');
    assert.ok(insertQuery(), 'a valid in-bounds write must reach the INSERT (registered, no create_key)');
    queries = [];
    assert.equal((await setConfig({ intVal: 5 }, RM_CONC)).err, null, 'max_concurrent_bars_fetches=5 (inclusive max)');
    assert.ok(insertQuery());
    queries = [];
    assert.equal((await setConfig({ intVal: 168 }, RM_WINDOW)).err, null, 'valid_window_hours=168 (inclusive max)');
    assert.ok(insertQuery());
  });

  it('rejects out-of-bounds readiness_materializer writes with INVALID_ARGUMENT, nothing written — AC-8', async () => {
    // The feature-141 SEV-2 guard: an operator cannot set concurrency above marketdata's pool ceiling.
    queries = [];
    let r = await setConfig({ intVal: 10000 }, RM_CONC);
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT, 'concurrency 10000 must be rejected');
    assert.match(r.err.details ?? r.err.message, /\[1, 5\]/);
    assert.equal(insertQuery(), undefined, 'no INSERT for an out-of-range value');
    queries = [];
    r = await setConfig({ intVal: 0 }, RM_CONC); // below-min: 0 is not "unlimited", it is out of [1,5]
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT, 'concurrency 0 is below min');
    assert.match(r.err.details ?? r.err.message, /\[1, 5\]/);
    assert.equal(insertQuery(), undefined);
    queries = [];
    r = await setConfig({ intVal: 99 }, RM_REFRESH);
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT, 'refresh_hour_utc 99 is out of [0,23]');
    assert.match(r.err.details ?? r.err.message, /\[0, 23\]/);
    assert.equal(insertQuery(), undefined);
    queries = [];
    r = await setConfig({ intVal: 0 }, RM_WINDOW); // below-min: reader clamps 1h, the write edge rejects 0
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT, 'valid_window_hours 0 is below min');
    assert.match(r.err.details ?? r.err.message, /\[1, 168\]/);
    assert.equal(insertQuery(), undefined);
  });

  it('leaves the unbounded enabled key unaffected — bounds are write-edge only — AC-9', async () => {
    // Bounds are a write-edge guard on the three numeric keys only; they touch no WatchConfig/GetConfig
    // read path and no other key. enabled has no numeric bound, so a boolVal write is always accepted.
    queries = [];
    const { err } = await setConfig({ boolVal: true }, RM_ENABLED);
    assert.equal(err, null, 'enabled is a bool with no numeric bound — accepted');
    assert.ok(insertQuery(), 'the enabled write must reach the INSERT');
  });

  // feature 184: the analysis.opportunity.* keys gain write-side SCALAR_BOUNDS_REGISTRY bounds on the
  // justified footgun set, sent relative (feature 296) the way config-ui echoes the DB `key` column.
  const OPP_REFRESH = 'opportunity.refresh_hour_utc'; // [0,23], lower-0 legitimate (midnight)
  const OPP_CONC = 'opportunity.max_concurrent_bars_fetches'; // [1,5], feature-141 SEV-2 guard
  const OPP_WEIGHT = 'opportunity.signal_rank_weight'; // [0,1] float, lower-0 legitimate
  const OPP_UNIVERSE = 'opportunity.max_universe_size'; // [1,1000]

  it('rejects out-of-bounds opportunity tuning writes with INVALID_ARGUMENT, nothing written — AC-4', async () => {
    queries = [];
    let r = await setConfig({ intVal: 10000 }, OPP_CONC);
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT, 'max_concurrent_bars_fetches 10000 must be rejected');
    assert.match(r.err.details ?? r.err.message, /\[1, 5\]/);
    assert.equal(insertQuery(), undefined, 'no INSERT for an out-of-range value');
    queries = [];
    r = await setConfig({ intVal: 0 }, OPP_CONC); // feature 244 @AC-8: the reader honours 0, so the write edge must reject it
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT, 'max_concurrent_bars_fetches 0 is below min');
    assert.match(r.err.details ?? r.err.message, /\[1, 5\]/);
    assert.equal(insertQuery(), undefined);
    queries = [];
    r = await setConfig({ intVal: 99 }, OPP_REFRESH);
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT, 'refresh_hour_utc 99 is out of [0,23]');
    assert.match(r.err.details ?? r.err.message, /\[0, 23\]/);
    assert.equal(insertQuery(), undefined);
    queries = [];
    // floatVal is the wire shape the agent sends for a float key — the round-3 fail-open guard.
    r = await setConfig({ floatVal: 1.5 }, OPP_WEIGHT);
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT, 'signal_rank_weight 1.5 is out of [0,1]');
    assert.match(r.err.details ?? r.err.message, /\[0, 1\]/);
    assert.equal(insertQuery(), undefined);
  });

  it('accepts an in-bounds opportunity write without create_key — AC-5', async () => {
    // AC-5: the request carries no create_key; reaching the INSERT proves the seeded row satisfies the
    // existence gate (the recording pool's {is_secret:false} row models the migration-028 seed).
    queries = [];
    const { err } = await setConfig({ intVal: 50 }, OPP_UNIVERSE);
    assert.equal(err, null, 'max_universe_size=50 in [1,1000]');
    assert.ok(insertQuery(), 'a valid in-bounds write must reach the INSERT (registered, no create_key)');
    queries = [];
    assert.equal((await setConfig({ intVal: 5 }, OPP_CONC)).err, null, 'max_concurrent_bars_fetches=5 (inclusive max)');
    assert.ok(insertQuery());
  });

  it('a retired opportunity key has no bounds entry: an out-of-range write is not rejected (feature 305) — AC-10', async () => {
    queries = [];
    const { err } = await setConfig({ intVal: 10000 }, 'opportunity.sparkline_bars');
    assert.equal(err, null, 'sparkline_bars has no registry entry, so 10000 is not range-checked');
    assert.ok(insertQuery(), 'the write reaches the INSERT');
  });

  it('accepts a bounded key whose lower edge is a legitimate 0 — AC-8', async () => {
    // The C-16 guard the whole lower-bound split rests on: a min>=1 on these two keys would silently
    // make a currently-settable, documented value unsettable. refresh_hour_utc=0 is midnight;
    // signal_rank_weight=0 is a valid weight within [0,1].
    queries = [];
    assert.equal((await setConfig({ intVal: 0 }, OPP_REFRESH)).err, null, 'refresh_hour_utc=0 (midnight) is accepted');
    assert.ok(insertQuery(), 'the lower-edge-0 write must reach the INSERT');
    queries = [];
    assert.equal((await setConfig({ floatVal: 0 }, OPP_WEIGHT)).err, null, 'signal_rank_weight=0 is accepted (min inclusive)');
    assert.ok(insertQuery());
  });

  // features 227/229/231/282/291/293/383: read-path timeout, quote-window/retention, mark, asset-refresh, servability,
  // symbols-per-list, bar-ingest back-off, warm-set TTL and live-loop keys must be bounded on the relative key (G8).
  const TIMEOUT_KEY_FORMS: { ns: string; key: string; field: 'intVal' | 'floatVal'; min: number; max: number }[] = [
    { ns: 'analysis', key: 'opportunity.read_db_budget_ms', field: 'intVal', min: 1000, max: 20000 },
    { ns: 'analysis', key: 'opportunity.live_enrich_timeout_ms', field: 'intVal', min: 500, max: 4000 },
    { ns: 'analysis', key: 'engine.max_strategies_per_cycle', field: 'intVal', min: 1, max: 1000 },
    { ns: 'analysis', key: 'engine.eval_interval_seconds', field: 'intVal', min: 30, max: 600 },
    { ns: 'marketdata', key: 'price.batch_timeout_ms', field: 'intVal', min: 500, max: 2500 },
    { ns: 'agent', key: 'opportunities.read_timeout_seconds', field: 'floatVal', min: 30, max: 44 },
    { ns: 'agent', key: 'extract.call_budget_seconds', field: 'floatVal', min: 5, max: 35 },
    { ns: 'portfolio', key: 'marketdata.quote_timeout_ms', field: 'intVal', min: 500, max: 8000 },
    { ns: 'marketdata', key: 'quotes.latest_lookback_hours', field: 'intVal', min: 24, max: 720 },
    { ns: 'marketdata', key: 'quotes.batch_timeout_ms', field: 'intVal', min: 500, max: 5000 },
    { ns: 'marketdata', key: 'retention.quotes_days', field: 'intVal', min: 31, max: 3650 },
    { ns: 'marketdata', key: 'quotes.mark_timeout_ms', field: 'intVal', min: 100, max: 2500 },
    { ns: 'marketdata', key: 'quotes.mark_close_max_age_hours', field: 'intVal', min: 120, max: 720 },
    { ns: 'marketdata', key: 'stream.bar_ingest_backoff_ms', field: 'intVal', min: 0, max: 86400000 },
    { ns: 'marketdata', key: 'stream.warm_ttl_ms', field: 'intVal', min: 0, max: 604800000 },
    { ns: 'marketdata', key: 'bars.miss_backoff_ms', field: 'intVal', min: 0, max: 21600000 },
    { ns: 'portfolio', key: 'marketdata.last_close_lookback_days', field: 'intVal', min: 5, max: 60 },
    { ns: 'portfolio', key: 'watchlist.signal_prune_interval_seconds', field: 'intVal', min: 60, max: 86400 },
    { ns: 'marketdata', key: 'assets.refresh_interval_hours', field: 'intVal', min: 1, max: 24 },
    { ns: 'marketdata', key: 'assets.delisting_confirmation_trading_days', field: 'intVal', min: 1, max: 30 },
    { ns: 'portfolio', key: 'marketdata.servability_timeout_ms', field: 'intVal', min: 500, max: 4000 },
    { ns: 'portfolio', key: 'watchlist.max_symbols_per_list', field: 'intVal', min: 1, max: 1000 },
    { ns: 'analysis', key: 'pipeline.worker_concurrency', field: 'intVal', min: 1, max: 16 },
    { ns: 'analysis', key: 'pipeline.poll_interval_ms', field: 'intVal', min: 200, max: 5000 },
    { ns: 'analysis', key: 'pipeline.lease_seconds', field: 'intVal', min: 45, max: 600 },
    { ns: 'analysis', key: 'pipeline.max_attempts', field: 'intVal', min: 2, max: 20 },
    { ns: 'analysis', key: 'pipeline.retention_days', field: 'intVal', min: 1, max: 90 },
    { ns: 'analysis', key: 'pipeline.data_stage_delay_minutes', field: 'intVal', min: 5, max: 360 },
  ];

  for (const { ns, key, field, min, max } of TIMEOUT_KEY_FORMS) {
    it(`accepts ${ns}/${key} at its bounds [${min}, ${max}]`, async () => {
      for (const v of [min, max]) {
        queries = [];
        assert.equal((await setConfig({ [field]: v }, key, ns)).err, null, `${v} is inside [${min}, ${max}]`);
        assert.ok(insertQuery(), `an in-bounds write of ${v} must reach the INSERT`);
      }
    });

    it(`rejects ${ns}/${key} just outside [${min}, ${max}] and writes nothing`, async () => {
      for (const v of [min - 1, max + 1]) {
        queries = [];
        const { err } = await setConfig({ [field]: v }, key, ns);
        assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, `${v} must be rejected`);
        assert.match(err.details ?? err.message, new RegExp(`\\[${min}, ${max}\\]`));
        assert.equal(insertQuery(), undefined, `no INSERT for out-of-range ${v}`);
      }
    });
  }

  it('accepts a warm TTL shorter than the poll interval (1000 ms)', async () => {
    queries = [];
    assert.equal((await setConfig({ intVal: 1000 }, 'stream.warm_ttl_ms', 'marketdata')).err, null);
    assert.ok(insertQuery(), 'a 1000 ms warm TTL must reach the INSERT');
  });

  it('refuses every former prefixed form of a bounded key before the bounds lookup (feature 296)', async () => {
    for (const { ns, key, field, min } of TIMEOUT_KEY_FORMS) {
      queries = [];
      const { err } = await setConfig({ [field]: min - 1 }, `${ns}.${key}`, ns);
      assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, `${ns}.${key} must be refused`);
      assert.match(err.details ?? err.message, /must be namespace-relative/);
      assert.doesNotMatch(err.details ?? err.message, /\[\d+, \d+\]/, 'the pre-check fires before bounds');
      assert.equal(queries.length, 0, `${ns}.${key}: no DB call`);
    }
  });

  it('rejects portfolio.watchlist.signal_prune_interval_seconds = 0 with INVALID_ARGUMENT and writes nothing', async () => {
    queries = [];
    const { err } = await setConfig({ intVal: 0 }, 'watchlist.signal_prune_interval_seconds', 'portfolio');
    assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, '0 is below the 60s floor');
    assert.match(err.details ?? err.message, /\[60, 86400\]/);
    assert.equal(insertQuery(), undefined);
  });

  const ENGINE_BUDGET = 'engine.max_strategies_per_cycle'; // [1,1000]
  const ENGINE_INTERVAL = 'engine.eval_interval_seconds'; // [30,600]

  it('rejects out-of-range live-loop budget writes with INVALID_ARGUMENT, nothing written — AC-6', async () => {
    for (const v of [0, -5, 1001]) {
      queries = [];
      const { err } = await setConfig({ intVal: v }, ENGINE_BUDGET);
      assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, `budget ${v} must be rejected`);
      assert.match(err.details ?? err.message, /\[1, 1000\]/);
      assert.equal(insertQuery(), undefined, `no INSERT for budget ${v}`);
    }
  });

  it('accepts in-range live-loop budget writes without create_key — AC-5', async () => {
    for (const v of [1, 200, 1000, 150]) {
      queries = [];
      assert.equal((await setConfig({ intVal: v }, ENGINE_BUDGET)).err, null, `budget ${v} is inside [1, 1000]`);
      assert.ok(insertQuery(), `budget ${v} must reach the INSERT (registered, no create_key)`);
    }
  });

  it('rejects out-of-range live-loop interval writes with INVALID_ARGUMENT, nothing written — AC-11', async () => {
    for (const v of [0, -5, 29, 601]) {
      queries = [];
      const { err } = await setConfig({ intVal: v }, ENGINE_INTERVAL);
      assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, `interval ${v} must be rejected`);
      assert.match(err.details ?? err.message, /\[30, 600\]/);
      assert.equal(insertQuery(), undefined, `no INSERT for interval ${v}`);
    }
  });

  it('accepts in-range live-loop interval writes without create_key — AC-11', async () => {
    for (const v of [30, 60, 600]) {
      queries = [];
      assert.equal((await setConfig({ intVal: v }, ENGINE_INTERVAL)).err, null, `interval ${v} is inside [30, 600]`);
      assert.ok(insertQuery(), `interval ${v} must reach the INSERT (registered, no create_key)`);
    }
  });

  it('bounds the float agent timeout key when written as an intVal too', async () => {
    queries = [];
    assert.equal((await setConfig({ intVal: 30 }, 'opportunities.read_timeout_seconds', 'agent')).err, null);
    assert.ok(insertQuery());
    queries = [];
    const { err } = await setConfig({ intVal: 45 }, 'opportunities.read_timeout_seconds', 'agent');
    assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, 'intVal 45 is above the 44s ceiling');
    assert.match(err.details ?? err.message, /\[30, 44\]/);
    assert.equal(insertQuery(), undefined);
  });

  function agentConstant(file: string, name: string): number {
    const src = readFileSync(path.resolve(__dirname, '../../../../services/xstockstrat-agent/app', file), 'utf8');
    const m = src.match(new RegExp(`^${name}\\s*=\\s*([0-9.]+)\\s*$`, 'm'));
    assert.ok(m, `${name} assignment not found in services/xstockstrat-agent/app/${file}`);
    return Number(m[1]);
  }

  it('@AC-2: auth + policy read + the largest accepted read timeout stays <= 57s', async () => {
    const auth = agentConstant('client.py', '_RPC_TIMEOUT_S');
    const policyRead = agentConstant('tools.py', '_POLICY_READ_TIMEOUT_S');
    const KEY_RT = 'opportunities.read_timeout_seconds';
    queries = [];
    assert.equal((await setConfig({ floatVal: 44 }, KEY_RT, 'agent')).err, null, '44 must be accepted');
    queries = [];
    const { err } = await setConfig({ floatVal: 45 }, KEY_RT, 'agent');
    assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, '45 must be rejected, so 44 is the largest accepted');
    assert.equal(insertQuery(), undefined);
    assert.ok(auth + policyRead + 44 <= 57, `${auth} + ${policyRead} + 44 exceeds the 57s bar`);
  });

  // feature 314: cross-key deadline ordering on global writes (strict >, prevents inversion only).
  const QUOTE = { ns: 'portfolio', key: 'marketdata.quote_timeout_ms' };
  const BATCH = { ns: 'marketdata', key: 'quotes.batch_timeout_ms' };
  const MARK = { ns: 'marketdata', key: 'quotes.mark_timeout_ms' };
  const ENRICH = { ns: 'analysis', key: 'opportunity.live_enrich_timeout_ms' };
  const PRICE = { ns: 'marketdata', key: 'price.batch_timeout_ms' };

  function stored(k: { ns: string; key: string }, v: string) {
    return { namespace: k.ns, key: k.key, value_data: v };
  }

  async function expectOrderingRejection(k: { ns: string; key: string }, v: number) {
    queries = [];
    const { err } = await setConfig({ intVal: v }, k.key, k.ns);
    assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, `${k.ns}.${k.key} = ${v} must be rejected`);
    assert.equal(insertQuery(), undefined, 'no INSERT for an ordering violation');
    assert.equal(siblingQueries().length, 1, 'exactly one sibling read');
    return (err.details ?? err.message) as string;
  }

  async function expectAccepted(k: { ns: string; key: string }, v: number) {
    queries = [];
    const { err } = await setConfig({ intVal: v }, k.key, k.ns);
    assert.equal(err, null, `${k.ns}.${k.key} = ${v} must be accepted`);
    assert.ok(insertQuery(), 'an accepted write reaches the INSERT');
  }

  it('@AC-3: rejects a batch timeout that inverts the stored portfolio quote deadline', async () => {
    siblingRows = [stored(QUOTE, '1000')];
    const msg = await expectOrderingRejection(BATCH, 5000);
    assert.match(msg, /raise portfolio\.marketdata\.quote_timeout_ms/);
    assert.match(msg, /marketdata\.quotes\.batch_timeout_ms/);
    assert.match(msg, /stored: 1000/);
  });

  it('rejects a quote deadline below the stored batch timeout (reverse direction)', async () => {
    siblingRows = [stored(BATCH, '5000'), stored(MARK, '500')];
    const msg = await expectOrderingRejection(QUOTE, 1000);
    assert.match(msg, /raise portfolio\.marketdata\.quote_timeout_ms/);
  });

  it('compares the quote deadline against max(batch, mark): mark is the violating sibling', async () => {
    siblingRows = [stored(BATCH, '600'), stored(MARK, '2500')];
    const msg = await expectOrderingRejection(QUOTE, 2000);
    assert.match(msg, /marketdata\.quotes\.mark_timeout_ms \(stored: 2500\)/);
    assert.doesNotMatch(msg, /quotes\.batch_timeout_ms \(stored/);
  });

  it('enforces enrich > price batch in both directions', async () => {
    siblingRows = [stored(PRICE, '2500')];
    await expectOrderingRejection(ENRICH, 2000);
    siblingRows = [stored(ENRICH, '1000')];
    const msg = await expectOrderingRejection(PRICE, 2000);
    assert.match(msg, /raise analysis\.opportunity\.live_enrich_timeout_ms/);
  });

  it('strict >: quote = 2500 over stored batch 2500 is rejected, remedy leads with raise and offers lowering batch', async () => {
    siblingRows = [stored(BATCH, '2500'), stored(MARK, '500')];
    const msg = await expectOrderingRejection(QUOTE, 2500);
    const raise = msg.indexOf('raise portfolio.marketdata.quote_timeout_ms');
    const lower = msg.indexOf('lower marketdata.quotes.batch_timeout_ms');
    assert.ok(raise >= 0, `remedy must offer raising the quote deadline: ${msg}`);
    assert.ok(lower > raise, `lowering the one violating sibling is offered after the raise remedy: ${msg}`);
  });

  it('offers no lower-first remedy when both lesser siblings violate', async () => {
    siblingRows = [stored(BATCH, '3000'), stored(MARK, '2500')];
    const msg = await expectOrderingRejection(QUOTE, 1000);
    assert.doesNotMatch(msg, /lower /);
  });

  it('accepts ordered writes in both directions (@AC-8 @feature-229 stays valid)', async () => {
    siblingRows = [stored(BATCH, '2500'), stored(MARK, '500')];
    await expectAccepted(QUOTE, 4000);
    siblingRows = [stored(QUOTE, '4000')];
    await expectAccepted(BATCH, 500);
  });

  it('skips the ordering gate for a per-user write: no sibling read, not rejected', async () => {
    siblingRows = [stored(QUOTE, '1000')];
    queries = [];
    const { err } = await setConfig({ intVal: 5000 }, BATCH.key, BATCH.ns, { userId: 'tester' });
    assert.equal(err, null, 'a per-user write is not gated by the cross-key rule');
    assert.equal(siblingQueries().length, 0, 'no sibling query for a per-user write');
    assert.ok(insertQuery());
  });

  it('accepts the write when the sibling is absent or unparseable', async () => {
    await expectAccepted(BATCH, 5000);
    siblingRows = [stored(QUOTE, 'abc')];
    await expectAccepted(BATCH, 5000);
  });

  it('returns INTERNAL and writes nothing when the sibling read fails', async () => {
    siblingReadFails = true;
    queries = [];
    const { err } = await setConfig({ intVal: 2000 }, BATCH.key, BATCH.ns);
    assert.equal(err?.code, grpc.status.INTERNAL);
    assert.equal(insertQuery(), undefined);
  });

  it('issues zero queries for an out-of-bounds or non-admin global write to a member key', async () => {
    queries = [];
    let r = await setConfig({ intVal: 5001 }, BATCH.key, BATCH.ns);
    assert.equal(r.err?.code, grpc.status.INVALID_ARGUMENT);
    assert.equal(queries.length, 0, 'the per-key gate fires before any query');
    queries = [];
    r = await setConfig({ intVal: 2000 }, BATCH.key, BATCH.ns, { admin: false });
    assert.equal(r.err?.code, grpc.status.PERMISSION_DENIED);
    assert.equal(queries.length, 0, 'the admin gate fires before any query');
  });

  it('bounds the indicator history depth to [200, 1000] — AC-1, AC-3', async () => {
    const HISTORY_KEY = 'chart.indicator_history_bars';
    for (const v of [199, 1001]) {
      queries = [];
      const { err } = await setConfig({ intVal: v }, HISTORY_KEY, 'ui');
      assert.equal(err?.code, grpc.status.INVALID_ARGUMENT, `history depth ${v} is out of [200, 1000]`);
      assert.match(err.details ?? err.message, /\[200, 1000\]/);
      assert.equal(insertQuery(), undefined, `no INSERT for out-of-range ${v}`);
    }
    for (const v of [200, 1000]) {
      queries = [];
      assert.equal((await setConfig({ intVal: v }, HISTORY_KEY, 'ui')).err, null, `${v} is inside [200, 1000]`);
      assert.ok(insertQuery(), `history depth ${v} must reach the INSERT (registered, no create_key)`);
    }
  });
});
