/**
 * Unit tests for NotifyServiceImpl — no real DB required.
 *
 * Tests cover matchesSubscriber logic (via `as any` access), rowToAlert shape,
 * streamAlerts subscriber registration/deregistration, and the EmitAlert
 * internal-service-caller contract (feature 092).
 *
 * Feature 092: this suite now runs against COMPILED output (`tsc && node --test
 * dist/__tests__/*.test.js`) with a STATIC import, not `--experimental-strip-types`
 * against source. The impl uses TS parameter properties that strip-only mode cannot
 * compile, so the previous lazy `try/catch` import silently skipped every case (0
 * assertions — fails.md 2026-07-29 / feature 074). A static import fails HARD on any
 * import error, and the harness test below asserts the import succeeded.
 *
 * Run: pnpm run test  (tsc && node --test dist/__tests__/*.test.js)
 */
import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import * as http2 from 'node:http2';
import * as grpc from '@grpc/grpc-js';

import { NotifyServiceImpl, rowToAlert } from '../grpc/notifyServiceImpl.js';
import { createNotifyServiceDefinition } from '../grpc/serviceDefinition.js';
import { FanoutDispatcher } from '../fanout/fanout.js';
import { SendgridSender } from '../fanout/sendgridSender.js';
import { fakeCommsgun } from './fixtures/fakeCommsgun.js';
import { fakeConfig } from './fixtures/fakeConfig.js';
import { Alert } from '@xstockstrat/proto/notify/v1/notify';
import { trace } from '@opentelemetry/api';
import { node as sdkNode } from '@opentelemetry/sdk-node';
import { counterValue, install, values } from './fixtures/collectingReader.js';
import { stubFetch } from './fixtures/stubFetch.js';
import { withLogs } from './fixtures/withLogs.js';

// ---------------------------------------------------------------------------
// Harness — the import must succeed, never silently skip (074 guard)
// ---------------------------------------------------------------------------

describe('test harness', () => {
  it('imports the implementation under test', () => {
    assert.ok(NotifyServiceImpl, 'NotifyServiceImpl import must succeed — never skip silently');
    assert.ok(rowToAlert, 'rowToAlert import must succeed');
  });
});

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

function makePool(rows: any[] = [], throws?: Error) {
  return {
    async query(_sql: string, _params?: any[]) {
      if (throws) throw throws;
      return { rows };
    },
  };
}

function makeImpl(rows: any[] = [], throws?: Error) {
  const pool = makePool(rows, throws);
  return new NotifyServiceImpl(pool as any, {} as any, noopFanout(), noopWebPush());
}

// A no-op fanout for the existing (non-fanout) cases — dispatch resolves and records nothing.
function noopFanout(): any {
  return { dispatch: async () => {} };
}

// A no-op Web Push dispatcher (feature 165) — for the cases that don't exercise the push channel.
function noopWebPush(): any {
  return { dispatch: async () => {} };
}

// A recording Web Push dispatcher: captures the alerts EmitAlert hands it; can be made to hang.
function recordingWebPush(opts: { hang?: boolean } = {}): { dispatched: any[]; mds: any[]; obj: any } {
  const dispatched: any[] = [];
  const mds: any[] = [];
  return {
    dispatched,
    mds,
    obj: {
      dispatch: (alert: any, md?: any) => {
        dispatched.push(alert);
        mds.push(md);
        return opts.hang ? new Promise<void>(() => {}) : Promise.resolve();
      },
    },
  };
}

// A recording fanout: captures the alerts EmitAlert hands it; can be made to hang (AC-4).
function recordingFanout(opts: { hang?: boolean } = {}): { dispatched: any[]; obj: any } {
  const dispatched: any[] = [];
  return {
    dispatched,
    obj: {
      dispatch: (alert: any) => {
        dispatched.push(alert);
        return opts.hang ? new Promise<void>(() => {}) : Promise.resolve();
      },
    },
  };
}

// A config fake for the real FanoutDispatcher (gate/dedup/email knobs).
function fanoutCfg(over: { minSev?: number; minConf?: number; dedup?: number; from?: string; to?: string } = {}): any {
  return {
    getInt: (k: string, d: number) =>
      k === 'fanout.min_severity' ? (over.minSev ?? 2)
      : k === 'fanout.dedup_window_seconds' ? (over.dedup ?? 300)
      : d,
    getFloat: (k: string, d: number) => (k === 'fanout.min_confidence_threshold' ? (over.minConf ?? 0.7) : d),
    getString: (k: string, d = '') =>
      k === 'fanout.sendgrid_from_email' ? (over.from ?? '')
      : k === 'fanout.sendgrid_to_email' ? (over.to ?? '')
      : d,
  };
}

// makeAlert produces fan-out alert objects (camelCase — proto field names)
function makeAlert(overrides: any = {}) {
  return {
    alertId: 'a1',
    severity: 'ALERT_SEVERITY_WARNING',
    category: 'trading',
    targetUserId: '',
    acknowledged: false,
    ...overrides,
  };
}

// ---------------------------------------------------------------------------
// rowToAlert — pure helper
// ---------------------------------------------------------------------------

describe('rowToAlert', () => {
  it('maps row to alert proto shape', () => {
    const now = new Date('2024-01-01T00:00:00Z');
    // DB rows use snake_case column names
    const row = {
      alert_id: 'a1',
      severity: 2,
      category: 'trading',
      title: 'Test Alert',
      body: 'Alert body',
      source_service: 'xstockstrat-trading',
      target_user_id: 'user-1',
      created_at: now,
      acknowledged: false,
      correlation_id: 'corr-1',
      tags: ['risk'],
    };
    const alert = rowToAlert(row);
    assert.strictEqual(alert.alertId, 'a1');
    // DB integer severity is mapped back to the ts-proto string enum.
    assert.strictEqual(alert.severity, 'ALERT_SEVERITY_WARNING');
    assert.ok(alert.createdAt instanceof Date);
    assert.deepStrictEqual(alert.tags, ['risk']);
  });

  it('uses empty string for null correlation_id and target_user_id', () => {
    const row = {
      alert_id: 'a2',
      severity: 1,
      category: 'system',
      title: 'T',
      body: 'B',
      source_service: 'svc',
      target_user_id: null,
      created_at: new Date(),
      acknowledged: false,
      correlation_id: null,
      tags: null,
    };
    const alert = rowToAlert(row);
    assert.strictEqual(alert.targetUserId, '');
    assert.strictEqual(alert.correlationId, '');
    assert.deepStrictEqual(alert.tags, []);
  });
});

// ---------------------------------------------------------------------------
// emitAlert — write path
// ---------------------------------------------------------------------------

describe('emitAlert', () => {
  // Regression: severity arrives as a ts-proto string enum (stringEnums codegen),
  // but notify.alerts.severity is INTEGER. Binding the raw string raised
  // `invalid input syntax for type integer: "ALERT_SEVERITY_WARNING"`.
  it('binds severity as the numeric enum value, not the string enum', async () => {
    let capturedParams: any[] = [];
    const pool = {
      async query(_sql: string, params?: any[]) {
        capturedParams = params ?? [];
        return { rows: [] };
      },
    };
    const impl = new NotifyServiceImpl(pool as any, {} as any, noopFanout(), noopWebPush());
    const call = {
      request: {
        severity: 'ALERT_SEVERITY_WARNING',
        category: 'portfolio',
        title: 'Drawdown',
        body: 'limit breached',
        sourceService: 'portfolio',
      },
    };

    await new Promise<void>((resolve, reject) => {
      impl.emitAlert(call, (err: any) => (err ? reject(err) : resolve()));
    });

    // severity is the 2nd bound param (index 1).
    assert.strictEqual(capturedParams[1], 2);
    assert.strictEqual(typeof capturedParams[1], 'number');
  });

  it('calls back with error code 13 on DB failure', async () => {
    const impl = makeImpl([], new Error('insert failed'));
    const call = {
      request: { severity: 'ALERT_SEVERITY_INFO', category: 'c', title: 't', body: 'b', sourceService: 's' },
    };

    await new Promise<void>((resolve) => {
      impl.emitAlert(call, (err: any) => {
        assert.ok(err);
        assert.strictEqual(err.code, 13);
        resolve();
      });
    });
  });

  // Feature 092 (F-11): EmitAlert is an INTERNAL-SERVICE-CALLER contract, not a role-gated RPC.
  // Its trust boundary is the private gRPC network plus the agent's OAuth 2.1 edge — every caller
  // is internal/unauthenticated (analysis loops send no metadata; the agent itself sends no
  // distinguishing header since feature 097 removed its shared-secret header). This test PINS
  // that contract: a call carrying NO scope/secret metadata must succeed and persist the alert.
  // An admin gate here would break every current caller.
  // (Design decision recorded in the feature 092 design.md; adversary-ruled.)
  it('accepts an unauthenticated internal caller (no scope/secret metadata) and persists the alert', async () => {
    let capturedSql = '';
    let capturedParams: any[] = [];
    const pool = {
      async query(sql: string, params?: any[]) {
        capturedSql = sql;
        capturedParams = params ?? [];
        return { rows: [] };
      },
    };
    const impl = new NotifyServiceImpl(pool as any, {} as any, noopFanout(), noopWebPush());
    // No `metadata` on the call object at all — the internal-caller shape.
    const call = {
      request: {
        severity: 'ALERT_SEVERITY_INFO',
        category: 'system',
        title: 'internal',
        body: 'from a service loop',
        sourceService: 'analysis',
      },
    };

    await new Promise<void>((resolve, reject) => {
      impl.emitAlert(call, (err: any) => (err ? reject(err) : resolve()));
    });

    // The INSERT ran (the alert was persisted) — the RPC did not reject an unauthenticated caller.
    assert.match(capturedSql, /insert into/i);
    assert.strictEqual(capturedParams[1], 1); // ALERT_SEVERITY_INFO → 1, bound numerically
  });

  // Feature 094 (F-10): empty/whitespace-only title or body is rejected INVALID_ARGUMENT
  // (code 3) before the INSERT. The pool below would otherwise succeed, so a code-3 callback
  // proves the guard fired — not a DB error.
  const invalidFieldCases: Array<[string, string, string]> = [
    ['empty title', '', 'b'],
    ['empty body', 't', ''],
    ['whitespace-only title', '   ', 'b'],
    ['whitespace-only body', 't', '\t\n'],
  ];
  for (const [name, title, body] of invalidFieldCases) {
    it(`rejects ${name} with INVALID_ARGUMENT (code 3)`, async () => {
      let queried = false;
      const pool = {
        async query(_sql: string, _params?: any[]) {
          queried = true;
          return { rows: [] };
        },
      };
      const impl = new NotifyServiceImpl(pool as any, {} as any, noopFanout(), noopWebPush());
      const call = { request: { severity: 'ALERT_SEVERITY_INFO', category: 'c', title, body, sourceService: 's' } };

      await new Promise<void>((resolve) => {
        impl.emitAlert(call, (err: any) => {
          assert.ok(err, 'expected an error callback');
          assert.strictEqual(err.code, 3);
          resolve();
        });
      });
      assert.strictEqual(queried, false, 'guard must reject before touching the DB');
    });
  }

  it('accepts a non-empty title and body (reaches the DB)', async () => {
    let queried = false;
    const pool = {
      async query(_sql: string, _params?: any[]) {
        queried = true;
        return { rows: [] };
      },
    };
    const impl = new NotifyServiceImpl(pool as any, {} as any, noopFanout(), noopWebPush());
    const call = {
      request: { severity: 'ALERT_SEVERITY_INFO', category: 'c', title: 't', body: 'b', sourceService: 's' },
    };

    await new Promise<void>((resolve, reject) => {
      impl.emitAlert(call, (err: any) => (err ? reject(err) : resolve()));
    });
    assert.strictEqual(queried, true, 'a valid alert must reach the DB');
  });
});

// ---------------------------------------------------------------------------
// emitAlert fanout wiring (feature 020)
// ---------------------------------------------------------------------------

// Register a broadcast subscriber that records what it is written.
function registerSubscriber(impl: any, userId = 'u-sub'): { received: any[] } {
  const received: any[] = [];
  impl.streamAlerts({
    ...metaCall(userId, { userId, categories: [], severities: [], includeAcknowledged: false }),
    on() {},
    write(alert: any) { received.push(alert); },
  });
  return { received };
}

// Emit an alert and flush the queueMicrotask-deferred fanout + its async fetch.
async function emitAndFlush(impl: any, request: any): Promise<void> {
  await new Promise<void>((resolve, reject) =>
    impl.emitAlert({ request }, (err: any) => (err ? reject(err) : resolve())),
  );
  // Let the deferred dispatch microtask and any awaited fetch settle.
  await new Promise((r) => setTimeout(r, 0));
  await new Promise((r) => setTimeout(r, 0));
}

/** Build a real FanoutDispatcher with SLACK env set (constructor reads it once), then clear. */
function realSlackFanout(cfg: any): FanoutDispatcher {
  const prev = process.env.SLACK_WEBHOOK_URL;
  process.env.SLACK_WEBHOOK_URL = 'https://hooks.slack.test/x';
  const f = new FanoutDispatcher(cfg, new SendgridSender(cfg), fakeCommsgun());
  if (prev === undefined) delete process.env.SLACK_WEBHOOK_URL; else process.env.SLACK_WEBHOOK_URL = prev;
  return f;
}

const REQ = (over: any = {}) => ({
  severity: 'ALERT_SEVERITY_WARNING',
  category: 'signal',
  title: 'BUY AAPL',
  body: 'fired',
  sourceService: 'analysis',
  context: { symbol: 'AAPL', conviction: 0.82 },
  ...over,
});

describe('emitAlert fanout wiring', () => {
  it('AC-1: dispatches the alert to fanout AND still delivers to the in-process subscriber', async () => {
    const rec = recordingFanout();
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, rec.obj, noopWebPush());
    const sub = registerSubscriber(impl);
    await emitAndFlush(impl, REQ());
    assert.equal(rec.dispatched.length, 1, 'fanout received the alert');
    assert.equal(rec.dispatched[0].title, 'BUY AAPL');
    assert.equal(sub.received.length, 1, 'primary stream still delivered');
  });

  it('AC-4: a hanging fanout never delays the callback or drops the primary delivery', async () => {
    const rec = recordingFanout({ hang: true });
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, rec.obj, noopWebPush());
    const sub = registerSubscriber(impl);
    let ok = false;
    await new Promise<void>((resolve, reject) =>
      impl.emitAlert({ request: REQ() }, (err: any) => {
        if (err) return reject(err);
        ok = true;
        resolve();
      }),
    );
    // Callback fired with success (synchronously, before the deferred dispatch) and the subscriber
    // got its write — neither waited on the hanging fanout.
    assert.equal(ok, true);
    assert.equal(sub.received.length, 1);
    // Flush the microtask to confirm dispatch was actually scheduled (it just never resolves).
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(rec.dispatched.length, 1);
  });

  it('AC-3: no credentials → success + subscriber delivery + no outbound fetch; gate read live', async () => {
    const f = stubFetch();
    // Mutable config to prove the gate is read live (no restart): flip min_severity between emits.
    const cfg = { minSev: 2 };
    const liveCfg = fanoutCfg(cfg);
    const dispatcher = new FanoutDispatcher(liveCfg, new SendgridSender(liveCfg), fakeCommsgun()); // no SLACK/SENDGRID env → disabled
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, dispatcher, noopWebPush());
    const sub = registerSubscriber(impl);
    await emitAndFlush(impl, REQ({ severity: 'ALERT_SEVERITY_INFO', context: {} }));
    assert.equal(f.calls.length, 0, 'no credentials → nothing fans out');
    assert.equal(sub.received.length, 1, 'primary delivery unaffected');
    f.restore();
  });

  it('AC-5: two byte-identical alerts → exactly one outbound Slack POST (end-to-end dedup)', async () => {
    const f = stubFetch();
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, realSlackFanout(fanoutCfg()), noopWebPush());
    await emitAndFlush(impl, REQ());
    await emitAndFlush(impl, REQ());
    assert.equal(f.calls.length, 1);
    f.restore();
  });

  it('AC-6: a channel HTTP 500 does not turn EmitAlert into an RPC error', async () => {
    const f = stubFetch(500);
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, realSlackFanout(fanoutCfg()), noopWebPush());
    let err: any = 'unset';
    await new Promise<void>((resolve) =>
      impl.emitAlert({ request: REQ({ title: 'x', body: 'y', context: {} }) }, (e: any) => {
        err = e;
        resolve();
      }),
    );
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(err, null, 'EmitAlert returned success despite the 500 fanout');
    assert.equal(f.calls.length, 1, 'the failing POST was attempted');
    f.restore();
  });

  it('flat-Struct conviction: context.conviction gates (0.82 fans out, 0.55 does not)', async () => {
    const f = stubFetch();
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, realSlackFanout(fanoutCfg({ minConf: 0.7 })), noopWebPush());
    await emitAndFlush(impl, REQ({ context: { symbol: 'AAPL', conviction: 0.82 } }));
    await emitAndFlush(impl, REQ({ title: 'other', body: 'z', context: { symbol: 'MSFT', conviction: 0.55 } }));
    assert.equal(f.calls.length, 1, 'only the >= threshold conviction fanned out');
    f.restore();
  });
});

// ---------------------------------------------------------------------------
// commsgun email provider through EmitAlert (feature 338)
// ---------------------------------------------------------------------------

/** A real dispatcher in auto mode with commsgun ready and SendGrid enabled. */
function commsgunReadyFanout(commsgun: ReturnType<typeof fakeCommsgun>): FanoutDispatcher {
  const cfg = fakeConfig({
    int: { 'fanout.min_severity': 2 },
    str: {
      'fanout.email_provider': 'auto',
      'fanout.sendgrid_from_email': 'alerts@example.com',
      'fanout.sendgrid_to_email': 'ops@example.com',
      'commsgun.enqueue_url': 'https://comms.ts.example.net/v1/messages',
      'commsgun.app_id': 'xstockstrat-staging',
      'commsgun.to_email': 'ops@example.com',
    },
  });
  const prev = process.env.SENDGRID_API_KEY;
  process.env.SENDGRID_API_KEY = 'SG.key';
  const dispatcher = new FanoutDispatcher(cfg, new SendgridSender(cfg), commsgun);
  if (prev === undefined) delete process.env.SENDGRID_API_KEY; else process.env.SENDGRID_API_KEY = prev;
  return dispatcher;
}

describe('emitAlert with the commsgun email provider (feature 338)', () => {
  it('@AC-5: an enqueue that never settles neither delays the callback nor the subscriber', async () => {
    const f = stubFetch();
    const commsgun = fakeCommsgun({ enqueue: 'hang' });
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, commsgunReadyFanout(commsgun), noopWebPush());
    const sub = registerSubscriber(impl);
    let ok = false;
    await new Promise<void>((resolve, reject) =>
      impl.emitAlert({ request: REQ() }, (err: any) => {
        if (err) return reject(err);
        ok = true;
        resolve();
      }),
    );
    assert.equal(ok, true);
    assert.equal(sub.received.length, 1, 'the subscriber has the alert before the enqueue settles');
    assert.equal(commsgun.enqueued.length, 0, 'the enqueue is deferred past the callback');
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(commsgun.enqueued.length, 1, 'the enqueue was started and is still pending');
    assert.equal(f.calls.length, 0);
    f.restore();
  });

  it('@AC-13: an in-process commsgun-category alert is persisted and streamed, and never emailed', async () => {
    const f = stubFetch();
    const commsgun = fakeCommsgun();
    const pool = makePool();
    const impl = new NotifyServiceImpl(pool as any, {} as any, commsgunReadyFanout(commsgun), noopWebPush());
    const sub = registerSubscriber(impl);
    await impl.emitInternalAlert({
      severity: 'ALERT_SEVERITY_WARNING',
      category: 'commsgun',
      title: 'Email undelivered via commsgun: alert a-1',
      body: 'The email for alert a-1 was given up after 1 attempt (last error: 5xx).',
      sourceService: 'xstockstrat-notify',
    });
    await new Promise((r) => setTimeout(r, 0));
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(sub.received.length, 1);
    assert.equal(sub.received[0].category, 'commsgun');
    assert.equal(commsgun.enqueued.length, 0, 'no outbox row for the escalation alert');
    assert.equal(f.calls.length, 0, 'no SendGrid email for the escalation alert');
    f.restore();
  });
});

// ---------------------------------------------------------------------------
// Web Push subscription handlers + emit isolation (feature 165)
// ---------------------------------------------------------------------------

// A pool fake that records every query(sql, params) so we can assert on the emitted SQL shape.
// (The makePool fake ignores SQL and cannot prove row-level behavior — design Decision 6.)
function capturingPool(rows: any[] = []): { calls: { sql: string; params: any[] }[]; obj: any } {
  const calls: { sql: string; params: any[] }[] = [];
  return {
    calls,
    obj: {
      async query(sql: string, params: any[] = []) {
        calls.push({ sql, params });
        return { rows, rowCount: rows.length };
      },
    },
  };
}

// A gRPC call whose metadata carries the propagated x-user-id header (mirrors the identity pattern).
function metaCall(userId: string | null, request: any): any {
  return {
    request,
    metadata: { get: (k: string) => (k === 'x-user-id' && userId ? [userId] : []) },
  };
}

describe('registerPushSubscription (AC-2)', () => {
  it('upserts by endpoint using the x-user-id header as owner, with the full ON CONFLICT SET list', async () => {
    const pool = capturingPool([{ subscription_id: 'sub-1' }]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    // No user_id in the body — the owner comes from the x-user-id header.
    const req = { endpoint: 'https://push.example/abc', p256dh: 'k', auth: 'a', userAgent: 'ua' };

    const res = await new Promise<any>((resolve, reject) =>
      impl.registerPushSubscription(metaCall('user-42', req), (err: any, r: any) => (err ? reject(err) : resolve(r))),
    );

    assert.equal(pool.calls.length, 1);
    const sql = pool.calls[0].sql.replace(/\s+/g, ' ');
    assert.match(sql, /INSERT INTO notify\.push_subscriptions/);
    assert.match(sql, /ON CONFLICT \(endpoint\) DO UPDATE/);
    // Every mutable column is refreshed (rotated keys), not just user_id — design Decision 2.
    for (const col of ['user_id', 'p256dh', 'auth', 'user_agent', 'created_at']) {
      assert.match(sql, new RegExp(col + ' ='), `upsert must refresh ${col}`);
    }
    // The owner bound as user_id is the header value, not anything from the body.
    assert.deepEqual(pool.calls[0].params, ['user-42', 'https://push.example/abc', 'k', 'a', 'ua']);
    assert.equal(res.subscriptionId, 'sub-1');
  });

  it('rejects with code 3 when the x-user-id header is absent (no DB write)', async () => {
    const pool = capturingPool();
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    const req = { endpoint: 'https://push.example/abc', p256dh: 'k', auth: 'a' };
    const err = await new Promise<any>((resolve) =>
      impl.registerPushSubscription(metaCall(null, req), (e: any) => resolve(e)),
    );
    assert.equal(err.code, 3);
    assert.equal(pool.calls.length, 0, 'no DB write without a caller identity');
  });

  it('rejects with code 3 when endpoint/keys are missing', async () => {
    const pool = capturingPool();
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    const err = await new Promise<any>((resolve) =>
      impl.registerPushSubscription(metaCall('user-42', { endpoint: '', p256dh: '', auth: '' }), (e: any) => resolve(e)),
    );
    assert.equal(err.code, 3);
    assert.equal(pool.calls.length, 0, 'no DB write on invalid input');
  });
});

describe('unregisterPushSubscription (AC-3)', () => {
  it('deletes by endpoint only — no user_id bind param', async () => {
    const pool = capturingPool([{}]); // rowCount 1
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());

    const res = await new Promise<any>((resolve, reject) =>
      impl.unregisterPushSubscription(
        { request: { endpoint: 'https://push.example/abc' } },
        (err: any, r: any) => (err ? reject(err) : resolve(r)),
      ),
    );

    assert.equal(pool.calls.length, 1);
    const sql = pool.calls[0].sql.replace(/\s+/g, ' ');
    assert.match(sql, /DELETE FROM notify\.push_subscriptions WHERE endpoint = \$1/);
    assert.doesNotMatch(sql, /user_id/, 'delete must not be scoped by user_id (design Decision 1)');
    assert.deepEqual(pool.calls[0].params, ['https://push.example/abc'], 'a single positional param');
    assert.equal(res.deleted, true);
  });

  it('reports deleted=false when no row matched', async () => {
    const pool = capturingPool([]); // rowCount 0
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    const res = await new Promise<any>((resolve, reject) =>
      impl.unregisterPushSubscription({ request: { endpoint: 'gone' } }, (err: any, r: any) => (err ? reject(err) : resolve(r))),
    );
    assert.equal(res.deleted, false);
  });
});

describe('emitAlert push isolation (AC-5)', () => {
  it('a hanging Web Push never delays the callback or drops the primary delivery', async () => {
    const push = recordingWebPush({ hang: true });
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, noopFanout(), push.obj);
    const sub = registerSubscriber(impl);
    let ok = false;
    await new Promise<void>((resolve, reject) =>
      impl.emitAlert({ request: REQ() }, (err: any) => {
        if (err) return reject(err);
        ok = true;
        resolve();
      }),
    );
    // Success callback fired and the subscriber got its write — neither waited on the hanging push.
    assert.equal(ok, true);
    assert.equal(sub.received.length, 1);
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(push.dispatched.length, 1, 'push dispatch was scheduled (it just never resolves)');
  });

  it('@AC-1: an untargeted EmitAlert returns an alert_id, streams, and hands push the inbound metadata', async () => {
    const push = recordingWebPush();
    const impl = new NotifyServiceImpl(makePool() as any, {} as any, noopFanout(), push.obj);
    const sub = registerSubscriber(impl);
    const md = { get: (k: string) => (k === 'x-trace-id' ? ['t-1'] : []) };
    const res = await new Promise<any>((resolve, reject) =>
      impl.emitAlert({ request: REQ({ targetUserId: '' }), metadata: md }, (err: any, r: any) =>
        err ? reject(err) : resolve(r),
      ),
    );
    assert.ok(res.alertId, 'EmitAlert returns an alert_id');
    assert.equal(sub.received.length, 1, 'in-process StreamAlerts subscriber still receives it');
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(push.dispatched.length, 1);
    assert.equal(push.dispatched[0].alertId, res.alertId);
    assert.strictEqual(push.mds[0], md, 'push dispatch receives the call metadata');
  });
});

// ---------------------------------------------------------------------------
// matchesSubscriber (private, accessed via `as any`)
// ---------------------------------------------------------------------------

describe('matchesSubscriber', () => {
  it('allows broadcast alert (no targetUserId)', () => {
    const impl = makeImpl();
    const alert = makeAlert({ targetUserId: '' });
    const sub = { userId: 'user-1', categories: [], severities: [], includeAcknowledged: false, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), true);
  });

  it('allows alert targeting specific user when sub matches', () => {
    const impl = makeImpl();
    const alert = makeAlert({ targetUserId: 'user-1' });
    const sub = { userId: 'user-1', categories: [], severities: [], includeAcknowledged: false, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), true);
  });

  it('blocks alert targeting different user', () => {
    const impl = makeImpl();
    const alert = makeAlert({ targetUserId: 'user-2' });
    const sub = { userId: 'user-1', categories: [], severities: [], includeAcknowledged: false, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), false);
  });

  it('filters by category when categories array is set', () => {
    const impl = makeImpl();
    const alert = makeAlert({ category: 'system' });
    const sub = { userId: '', categories: ['trading'], severities: [], includeAcknowledged: false, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), false);
  });

  it('allows matching category', () => {
    const impl = makeImpl();
    const alert = makeAlert({ category: 'trading' });
    const sub = { userId: '', categories: ['trading'], severities: [], includeAcknowledged: false, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), true);
  });

  it('filters by severity when severities array is set', () => {
    const impl = makeImpl();
    const alert = makeAlert({ severity: 'ALERT_SEVERITY_ERROR' });
    const sub = { userId: '', categories: [], severities: ['ALERT_SEVERITY_INFO', 'ALERT_SEVERITY_WARNING'], includeAcknowledged: false, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), false);
  });

  it('filters acknowledged when includeAcknowledged=false', () => {
    const impl = makeImpl();
    const alert = makeAlert({ acknowledged: true });
    const sub = { userId: '', categories: [], severities: [], includeAcknowledged: false, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), false);
  });

  it('allows acknowledged when includeAcknowledged=true', () => {
    const impl = makeImpl();
    const alert = makeAlert({ acknowledged: true });
    const sub = { userId: '', categories: [], severities: [], includeAcknowledged: true, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), true);
  });

  it('@AC-1 a subscriber with an empty userId never matches a targeted alert (fail closed)', () => {
    const impl = makeImpl();
    const alert = makeAlert({ targetUserId: 'user-2' });
    const sub = { userId: '', categories: [], severities: [], includeAcknowledged: false, call: {} };
    assert.strictEqual((impl as any).matchesSubscriber(alert, sub), false);
  });
});

// ---------------------------------------------------------------------------
// streamAlerts — subscriber registration and deregistration
// ---------------------------------------------------------------------------

describe('streamAlerts', () => {
  it('@AC-1: a subscriber filtered to WARNING and CRITICAL receives a CRITICAL alert and not an INFO alert', async () => {
    const impl = makeImpl();
    const received: any[] = [];
    impl.streamAlerts({
      ...metaCall('u-sub', {
        userId: '',
        categories: [],
        severities: ['ALERT_SEVERITY_WARNING', 'ALERT_SEVERITY_CRITICAL'],
        includeAcknowledged: false,
      }),
      on() {},
      write(alert: any) { received.push(alert); },
    });

    await emitAndFlush(impl, REQ({ severity: 'ALERT_SEVERITY_CRITICAL' }));
    assert.strictEqual(received.length, 1);
    assert.strictEqual(received[0].severity, 'ALERT_SEVERITY_CRITICAL');

    await emitAndFlush(impl, REQ({ severity: 'ALERT_SEVERITY_INFO' }));
    assert.strictEqual(received.length, 1);
  });

  it('registers subscriber and deregisters on cancelled', () => {
    const impl = makeImpl();

    const cancelHandlers: Array<() => void> = [];
    const mockCall = {
      ...metaCall('user-1', { userId: 'user-1', categories: [], severities: [], includeAcknowledged: false }),
      on(event: string, handler: () => void) {
        if (event === 'cancelled') cancelHandlers.push(handler);
      },
    };

    // Before subscription: no subscribers
    assert.strictEqual((impl as any).subscribers.size, 0);

    impl.streamAlerts(mockCall);

    // After subscription: 1 subscriber
    assert.strictEqual((impl as any).subscribers.size, 1);

    // Simulate cancel
    cancelHandlers[0]();
    assert.strictEqual((impl as any).subscribers.size, 0);
  });

  it("@AC-1 delivers only the header caller's targeted alerts plus untargeted ones, whatever the body userId", async () => {
    const impl = makeImpl();
    const received: Record<string, any[]> = { empty: [], foreign: [] };
    for (const [key, bodyUserId] of [['empty', ''], ['foreign', 'user-b']] as const) {
      impl.streamAlerts({
        ...metaCall('user-a', { userId: bodyUserId, categories: [], severities: [], includeAcknowledged: false }),
        on() {},
        write(alert: any) { received[key].push(alert); },
      });
    }

    await emitAndFlush(impl, REQ({ targetUserId: 'user-b' }));
    await emitAndFlush(impl, REQ({ targetUserId: 'user-a' }));
    await emitAndFlush(impl, REQ({ targetUserId: '' }));

    for (const key of ['empty', 'foreign']) {
      assert.deepEqual(received[key].map((a) => a.targetUserId), ['user-a', ''], `${key}-body stream`);
    }
  });

  it('@AC-2 a stream without an x-user-id header is rejected with code 3 and never registered', async () => {
    const impl = makeImpl();
    const listeners: Record<string, Array<(arg?: any) => void>> = {};
    const emitted: Array<[string, any]> = [];
    const writes: any[] = [];
    impl.streamAlerts({
      request: { userId: 'user-a', categories: [], severities: [], includeAcknowledged: false },
      on(event: string, handler: (arg?: any) => void) {
        (listeners[event] = listeners[event] ?? []).push(handler);
      },
      write(alert: any) { writes.push(alert); },
      emit(event: string, arg: any) {
        emitted.push([event, arg]);
        for (const handler of listeners[event] ?? []) handler(arg);
      },
    });

    assert.deepEqual(emitted, [['error', { code: 3, details: 'x-user-id header required' }]]);
    assert.equal((impl as any).subscribers.size, 0);
    await emitAndFlush(impl, REQ({ targetUserId: 'user-a' }));
    assert.equal(writes.length, 0);
  });
});

// ---------------------------------------------------------------------------
// StreamAlerts eviction telemetry and fanout span propagation (feature 294)
// ---------------------------------------------------------------------------

describe('StreamAlerts eviction telemetry (feature 294)', () => {
  it('AC-32: a throwing write evicts that subscriber, counts write_error, gauge reads 2, others still receive', async () => {
    const reader = install();
    const impl = makeImpl();
    const received: Record<string, unknown[]> = { 'sub-1': [], 'sub-2': [], 'sub-3': [] };
    for (const name of Object.keys(received)) {
      impl.streamAlerts({
        ...metaCall(name, { userId: name, categories: [], severities: [], includeAcknowledged: false }),
        on() {},
        write(alert: unknown) {
          if (name === 'sub-2') throw new Error('stream closed');
          received[name].push(alert);
        },
      });
    }
    await emitAndFlush(impl, REQ());
    assert.equal(await counterValue(reader, 'notify.stream.evictions', 'reason', 'write_error'), 1);
    assert.deepEqual(await values(reader, 'notify.stream.subscribers'), [2]);
    assert.equal(received['sub-1'].length, 1);
    assert.equal(received['sub-3'].length, 1);
    assert.equal((impl as any).subscribers.size, 2);
  });
});

// ---------------------------------------------------------------------------
// StreamAlerts backpressure eviction (feature 316)
// ---------------------------------------------------------------------------

function emitOnce(impl: any, request: any): Promise<any> {
  return new Promise((resolve, reject) =>
    impl.emitAlert({ request }, (err: any, res: any) => (err ? reject(err) : resolve(res))),
  );
}

// A StreamAlerts call whose client never drains: write() returns false; emit() dispatches synchronously.
function stalledCall(impl: any, opts: { grow?: boolean; writableLength?: number; emitThrows?: boolean } = {}) {
  const listeners: Record<string, Array<(arg?: any) => void>> = {};
  const emitted: Array<[string, any]> = [];
  const sizeAtEmit: number[] = [];
  const call = {
    ...metaCall('u-slow', { userId: 'u-slow', categories: [], severities: [], includeAcknowledged: false }),
    writableLength: opts.writableLength ?? 0,
    writes: 0,
    on(event: string, handler: (arg?: any) => void) {
      (listeners[event] = listeners[event] ?? []).push(handler);
    },
    write() {
      call.writes++;
      if (opts.grow !== false) call.writableLength++;
      return false;
    },
    emit(event: string, arg: any) {
      emitted.push([event, arg]);
      sizeAtEmit.push(impl.subscribers.size);
      if (opts.emitThrows) throw new Error('teardown failed');
      for (const handler of listeners[event] ?? []) handler(arg);
    },
  };
  impl.streamAlerts(call);
  return { call, listeners, emitted, sizeAtEmit };
}

const isLevel = (level: string) => (r: Record<string | symbol, unknown>) => r[Symbol.for('level')] === level;

describe('StreamAlerts backpressure eviction (feature 316)', () => {
  it('@AC-2: a subscriber with 1024 queued alerts is evicted on the next matching alert', async () => {
    const reader = install();
    const impl = makeImpl();
    const { call, listeners, emitted, sizeAtEmit } = stalledCall(impl);
    const evictions = (reason: string) => counterValue(reader, 'notify.stream.evictions', 'reason', reason);

    await withLogs(async () => {
      for (let i = 0; i < 1024; i++) await emitOnce(impl, REQ());
    });
    assert.equal(call.writes, 1024);
    assert.equal((impl as any).subscribers.size, 1);
    assert.equal(emitted.length, 0);

    const logs = await withLogs(async () => {
      await emitOnce(impl, REQ());
    });
    assert.equal(call.writes, 1024, 'the evicting alert is not written');
    assert.equal((impl as any).subscribers.size, 0);
    assert.equal(await evictions('backpressure'), 1);
    assert.equal(await evictions('stream_error'), 0);
    assert.deepEqual(emitted, [['error', { code: 8, details: 'slow consumer evicted' }]]);
    assert.ok(Number.isInteger(emitted[0][1].code));
    assert.equal(typeof emitted[0][1].details, 'string');
    assert.deepEqual(sizeAtEmit, [0], 'the map delete precedes the emit');
    const warns = logs.filter(isLevel('warn'));
    assert.equal(warns.length, 1);
    assert.equal(warns[0].message, 'StreamAlerts subscriber evicted');
    assert.equal(warns[0].reason, 'backpressure');
    const emittedRecords = logs.filter((r) => r.message === 'Alert emitted');
    assert.equal(emittedRecords.length, 1);
    assert.equal(emittedRecords[0].delivered, 0);

    await withLogs(async () => {
      await emitOnce(impl, REQ());
    });
    assert.equal(call.writes, 1024);

    const cancelLogs = await withLogs(async () => {
      for (const handler of listeners['cancelled'] ?? []) handler();
    });
    assert.equal((impl as any).subscribers.size, 0);
    assert.equal(await evictions('backpressure'), 1);
    assert.equal(await evictions('stream_error'), 0);
    assert.equal(cancelLogs.filter((r) => r.message === 'StreamAlerts subscriber disconnected').length, 0);
  });

  it('a subscriber whose write returns false but whose queue stays empty is never evicted', async () => {
    const reader = install();
    const impl = makeImpl();
    const { call } = stalledCall(impl, { grow: false });
    await withLogs(async () => {
      for (let i = 0; i < 1026; i++) await emitOnce(impl, REQ());
    });
    assert.equal(call.writes, 1026);
    assert.equal((impl as any).subscribers.size, 1);
    assert.equal(await counterValue(reader, 'notify.stream.evictions', 'reason', 'backpressure'), 0);
  });

  it('@AC-5: a throwing teardown never fails EmitAlert', async () => {
    const reader = install();
    const impl = makeImpl();
    stalledCall(impl, { writableLength: 1024, emitThrows: true });
    let res: any;
    const logs = await withLogs(async () => {
      res = await emitOnce(impl, REQ());
    });
    assert.ok(res.alertId, 'EmitAlert answered with an alertId');
    assert.equal((impl as any).subscribers.size, 0);
    assert.equal(await counterValue(reader, 'notify.stream.evictions', 'reason', 'backpressure'), 1);
    const teardownWarns = logs.filter(isLevel('warn')).filter((r) => r.message === 'StreamAlerts eviction teardown failed');
    assert.equal(teardownWarns.length, 1);
  });

  it('a repeated stream error on one subscriber counts stream_error once', async () => {
    const reader = install();
    const impl = makeImpl();
    const { listeners } = stalledCall(impl);
    for (let i = 0; i < 2; i++) for (const handler of listeners['error'] ?? []) handler(new Error('boom'));
    assert.equal(await counterValue(reader, 'notify.stream.evictions', 'reason', 'stream_error'), 1);
    assert.equal((impl as any).subscribers.size, 0);
  });
});

async function until(cond: () => boolean, ms: number, what: string): Promise<void> {
  const deadline = Date.now() + ms;
  while (!cond()) {
    if (Date.now() > deadline) throw new Error(`timed out waiting for ${what}`);
    await new Promise((r) => setTimeout(r, 10));
  }
}

describe('StreamAlerts backpressure over real grpc-js (feature 316)', () => {
  it(
    '@AC-2: a paused http2 client is evicted at 1024 queued alerts and gets grpc-status 8 after it resumes',
    { timeout: 20000 },
    async () => {
      const reader = install();
      const impl = makeImpl();
      const def = createNotifyServiceDefinition();
      const server = new grpc.Server();
      server.addService(def, impl as unknown as grpc.UntypedServiceImplementation);
      let session: http2.ClientHttp2Session | undefined;
      try {
        const port = await new Promise<number>((resolve, reject) =>
          server.bindAsync('127.0.0.1:0', grpc.ServerCredentials.createInsecure(), (err, p) =>
            err ? reject(err) : resolve(p),
          ),
        );
        session = http2.connect('http://127.0.0.1:' + port);
        const stream = session.request({
          ':method': 'POST',
          ':path': def.streamAlerts.path,
          'content-type': 'application/grpc',
          te: 'trailers',
          'x-user-id': 'u-wire',
        });
        let trailers: http2.IncomingHttpHeaders | undefined;
        stream.on('trailers', (t) => {
          trailers = t;
        });
        const body: Buffer = def.streamAlerts.requestSerialize({
          userId: '',
          categories: [],
          severities: [],
          includeAcknowledged: false,
        });
        const frame = Buffer.alloc(5 + body.length);
        frame.writeUInt8(0, 0);
        frame.writeUInt32BE(body.length, 1);
        body.copy(frame, 5);
        // No 'data' listener yet: the client is paused and the h2 window fills.
        stream.end(frame);

        await until(() => (impl as any).subscribers.size === 1, 5000, 'the subscriber');
        const [sub] = (impl as any).subscribers.values();
        const call = sub.call;
        let writes = 0;
        let maxQueued = 0;
        const realWrite = call.write.bind(call);
        call.write = (msg: any) => {
          writes++;
          const ok = realWrite(msg);
          maxQueued = Math.max(maxQueued, call.writableLength);
          return ok;
        };

        await withLogs(async () => {
          for (let i = 0; i < 3000 && (impl as any).subscribers.size > 0; i++) {
            await emitOnce(impl, REQ({ body: 'x'.repeat(1024) }));
            await new Promise((r) => setImmediate(r));
          }
        });
        assert.equal((impl as any).subscribers.size, 0, 'the stalled subscriber was evicted');
        const writesAtEviction = writes;

        // (f) the queue stays capped while the client is paused
        assert.ok(maxQueued <= 1024, `highest writableLength ${maxQueued} <= 1024`);
        assert.ok(call.writableLength <= 1024, `writableLength ${call.writableLength} <= 1024`);
        await withLogs(async () => {
          for (let i = 0; i < 10; i++) await emitOnce(impl, REQ());
        });
        assert.equal(writes, writesAtEviction, 'no write after eviction');
        await new Promise((r) => setTimeout(r, 100));
        assert.equal(trailers, undefined, 'the status is queued behind the window');

        // (g) after resume: every queued alert, then grpc-status 8
        let frames = 0;
        let pending = Buffer.alloc(0);
        stream.on('data', (chunk: Buffer) => {
          pending = Buffer.concat([pending, chunk]);
          while (pending.length >= 5 && pending.length >= 5 + pending.readUInt32BE(1)) {
            pending = pending.subarray(5 + pending.readUInt32BE(1));
            frames++;
          }
        });
        await new Promise<void>((resolve, reject) => {
          const timer = setTimeout(() => reject(new Error('no end within 5 s')), 5000);
          stream.on('end', () => {
            clearTimeout(timer);
            resolve();
          });
        });
        assert.equal(frames, writesAtEviction);
        assert.equal(trailers?.['grpc-status'], '8');
        assert.equal(trailers?.['grpc-message'], 'slow%20consumer%20evicted');
        assert.equal(await counterValue(reader, 'notify.stream.evictions', 'reason', 'backpressure'), 1);
        assert.equal(await counterValue(reader, 'notify.stream.evictions', 'reason', 'stream_error'), 0);
      } finally {
        session?.destroy();
        server.forceShutdown();
      }
    },
  );

  it('@AC-2 a stream without an x-user-id header gets grpc-status 3 on the wire', { timeout: 20000 }, async () => {
    const reader = install();
    const impl = makeImpl();
    const def = createNotifyServiceDefinition();
    const server = new grpc.Server();
    server.addService(def, impl as unknown as grpc.UntypedServiceImplementation);
    let session: http2.ClientHttp2Session | undefined;
    try {
      const port = await new Promise<number>((resolve, reject) =>
        server.bindAsync('127.0.0.1:0', grpc.ServerCredentials.createInsecure(), (err, p) =>
          err ? reject(err) : resolve(p),
        ),
      );
      session = http2.connect('http://127.0.0.1:' + port);
      const stream = session.request({
        ':method': 'POST',
        ':path': def.streamAlerts.path,
        'content-type': 'application/grpc',
        te: 'trailers',
      });
      let headers: http2.IncomingHttpHeaders | undefined;
      let trailers: http2.IncomingHttpHeaders | undefined;
      stream.on('response', (h) => {
        headers = h;
      });
      stream.on('trailers', (t) => {
        trailers = t;
      });
      stream.on('data', () => {});
      const body: Buffer = def.streamAlerts.requestSerialize({
        userId: 'user-a',
        categories: [],
        severities: [],
        includeAcknowledged: false,
      });
      const frame = Buffer.alloc(5 + body.length);
      frame.writeUInt8(0, 0);
      frame.writeUInt32BE(body.length, 1);
      body.copy(frame, 5);
      stream.end(frame);

      await new Promise<void>((resolve, reject) => {
        const timer = setTimeout(() => reject(new Error('no end within 5 s')), 5000);
        stream.on('end', () => {
          clearTimeout(timer);
          resolve();
        });
      });
      const src: any = headers?.['grpc-status'] !== undefined ? headers : trailers;
      assert.equal(src?.['grpc-status'], '3');
      assert.equal(decodeURIComponent(String(src?.['grpc-message'])), 'x-user-id header required');
      assert.equal((impl as any).subscribers.size, 0);
      assert.equal(await counterValue(reader, 'notify.stream.evictions', 'reason', 'stream_error'), 0);
      assert.deepEqual(await values(reader, 'notify.stream.subscribers'), [0]);
    } finally {
      session?.destroy();
      server.forceShutdown();
    }
  });
});

describe('fanout span propagation (feature 294, design.md Open Risk)', () => {
  /**
   * Result (Node v24.22.1): a fanout dispatch queued by emitAlert inside an active span runs with
   * that span still active, as Step 6 found for queueMicrotask.
   */
  it('the queueMicrotask-deferred fanout dispatch keeps the emitting span active', async () => {
    const provider = new sdkNode.NodeTracerProvider();
    provider.register();
    try {
      const seen: unknown[] = [];
      const fanout = { dispatch: async () => { seen.push(trace.getActiveSpan()); } };
      const impl = new NotifyServiceImpl(makePool() as any, {} as any, fanout as any, noopWebPush());
      await trace.getTracer('test').startActiveSpan('emit', async (span) => {
        await emitAndFlush(impl, REQ());
        assert.equal(seen.length, 1);
        assert.equal(seen[0], span);
        span.end();
      });
    } finally {
      await provider.shutdown();
    }
  });
});

// ---------------------------------------------------------------------------
// Regression: alerts must carry a `Date` createdAt so ts-proto's grpc-js
// serializer can encode them. Before the fix, `{ seconds }` plain objects threw
// `getTime is not a function` during responseSerialize / stream write, which
// grpc-js surfaced to callers (e.g. the trader alert stream) as an INTERNAL
// error after the handler had already returned.
// ---------------------------------------------------------------------------

describe('rowToAlert serialization (regression)', () => {
  it('produces a Date createdAt that ts-proto encodes without throwing', () => {
    const alert = rowToAlert({
      alert_id: 'a1',
      severity: 2,
      category: 'risk',
      title: 't',
      body: 'b',
      source_service: 'trading',
      target_user_id: 'u1',
      created_at: new Date(),
      acknowledged: false,
      correlation_id: 'c1',
      tags: [],
    });

    assert.ok(alert.createdAt instanceof Date, 'createdAt must be a Date');
    assert.doesNotThrow(() => Alert.encode(alert).finish());
  });
});

// A pool that returns a different row-set for each successive query call (feature 203 —
// listAlerts fires the main query and the count query via Promise.all).
function seqPool(responses: any[][]): { calls: { sql: string; params: any[] }[]; obj: any } {
  const calls: { sql: string; params: any[] }[] = [];
  let i = 0;
  return {
    calls,
    obj: {
      async query(sql: string, params: any[] = []) {
        calls.push({ sql, params });
        const rows = responses[Math.min(i, responses.length - 1)];
        i += 1;
        return { rows, rowCount: rows.length };
      },
    },
  };
}

describe('markAlertRead (feature 203)', () => {
  it('AC-1 inserts a read mark for the x-user-id caller (targeted alert)', async () => {
    const pool = capturingPool([]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    await new Promise<any>((resolve, reject) =>
      impl.markAlertRead(metaCall('u1', { alertIds: ['a1'] }), (e: any, r: any) => (e ? reject(e) : resolve(r))),
    );
    assert.equal(pool.calls.length, 1);
    const sql = pool.calls[0].sql.replace(/\s+/g, ' ');
    assert.match(sql, /INSERT INTO notify\.alert_reads/);
    // per-row phantom suppression: JOIN notify.alerts (not a non-correlated WHERE EXISTS)
    assert.match(sql, /JOIN notify\.alerts/);
    assert.deepEqual(pool.calls[0].params, [['a1'], 'u1']);
  });

  it('AC-3 is idempotent — ON CONFLICT DO NOTHING preserves the original read_at', async () => {
    const pool = capturingPool([]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    const run = () =>
      new Promise<any>((resolve, reject) =>
        impl.markAlertRead(metaCall('u1', { alertIds: ['a1'] }), (e: any, r: any) => (e ? reject(e) : resolve(r))),
      );
    await run();
    await run();
    assert.equal(pool.calls.length, 2);
    assert.match(pool.calls[0].sql.replace(/\s+/g, ' '), /ON CONFLICT DO NOTHING/);
  });

  it('rejects with code 3 when the x-user-id header is missing (no DB write)', async () => {
    const pool = capturingPool([]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    const err = await new Promise<any>((resolve) =>
      impl.markAlertRead(metaCall(null, { alertIds: ['a1'] }), (e: any) => resolve(e)),
    );
    assert.equal(err.code, 3);
    assert.equal(pool.calls.length, 0);
  });

  it('returns an empty response for an empty alertIds array (no SQL)', async () => {
    const pool = capturingPool([]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    const res = await new Promise<any>((resolve, reject) =>
      impl.markAlertRead(metaCall('u1', { alertIds: [] }), (e: any, r: any) => (e ? reject(e) : resolve(r))),
    );
    assert.deepEqual(res, {});
    assert.equal(pool.calls.length, 0);
  });
});

describe('listAlerts — read state (feature 203)', () => {
  it('AC-1 rowToAlert returns read=true and readAt for a read alert', () => {
    const when = new Date('2026-09-24T12:00:00Z');
    const a = rowToAlert({ alert_id: 'a1', severity: 1, created_at: new Date(), read_at: when });
    assert.equal(a.read, true);
    assert.ok(a.readAt instanceof Date);
  });

  it('AC-2 rowToAlert returns read=false and readAt undefined for an unread alert', () => {
    const a = rowToAlert({ alert_id: 'a1', severity: 1, created_at: new Date(), read_at: null });
    assert.equal(a.read, false);
    assert.equal(a.readAt, undefined);
  });

  it('AC-5 read and acknowledged are independent', () => {
    const a = rowToAlert({ alert_id: 'a1', severity: 1, created_at: new Date(), acknowledged: true, read_at: null });
    assert.equal(a.acknowledged, true);
    assert.equal(a.read, false);
  });

  it('AC-4 passes the unread_only filter to the SQL WHERE clause', async () => {
    const pool = seqPool([[], [{ count: '0' }]]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    await new Promise<any>((resolve, reject) =>
      impl.listAlerts(metaCall('u1', { unreadOnly: true }), (e: any, r: any) => (e ? reject(e) : resolve(r))),
    );
    const mainSql = pool.calls[0].sql.replace(/\s+/g, ' ');
    assert.match(mainSql, /ar\.alert_id IS NULL/);
  });

  it('returns unread_count from the count query', async () => {
    const pool = seqPool([[{ alert_id: 'a1', severity: 1, created_at: new Date(), read_at: null }], [{ count: '3' }]]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    const res = await new Promise<any>((resolve, reject) =>
      impl.listAlerts(metaCall('u1', {}), (e: any, r: any) => (e ? reject(e) : resolve(r))),
    );
    assert.equal(res.unreadCount, 3);
  });

  it('defaults limit to 50 when 0 (proto3 zero-default)', async () => {
    const pool = seqPool([[], [{ count: '0' }]]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    await new Promise<any>((resolve, reject) =>
      impl.listAlerts(metaCall('u1', { limit: 0 }), (e: any, r: any) => (e ? reject(e) : resolve(r))),
    );
    // The main query's params include the limit; assert 50 is present (not 0).
    assert.ok(pool.calls[0].params.includes(50), 'limit must default to 50 when req.limit is 0');
  });
});

describe('listAlerts — owner scope (feature 312)', () => {
  it('AC-3 rejects with code 3 when the x-user-id header is missing (no query)', async () => {
    const pool = seqPool([[], [{ count: '0' }]]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    const err = await new Promise<any>((resolve) => impl.listAlerts(metaCall(null, {}), (e: any) => resolve(e)));
    assert.equal(err?.code, 3);
    assert.equal(pool.calls.length, 0);
  });

  it('AC-3 ignores the body userId: both queries bind the header owner (fake pool, proven at parameter level)', async () => {
    const pool = seqPool([[], [{ count: '0' }]]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    await new Promise<any>((resolve, reject) =>
      impl.listAlerts(metaCall('user-a', { userId: 'user-b' }), (e: any, r: any) => (e ? reject(e) : resolve(r))),
    );
    assert.equal(pool.calls.length, 2);
    for (const call of pool.calls) {
      assert.equal(call.params[0], 'user-a');
      assert.ok(!call.params.includes('user-b'), 'the body userId must not reach any query');
    }
  });

  it('AC-3 has no unscoped branch: both predicates scope to the owner and keep untargeted alerts (fake pool, proven at predicate level)', async () => {
    const pool = seqPool([[], [{ count: '0' }]]);
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    await new Promise<any>((resolve, reject) =>
      impl.listAlerts(metaCall('user-a', {}), (e: any, r: any) => (e ? reject(e) : resolve(r))),
    );
    assert.equal(pool.calls.length, 2);
    for (const call of pool.calls) {
      const sql = call.sql.replace(/\s+/g, ' ');
      assert.doesNotMatch(sql, /\$1::text IS NULL/);
      assert.match(sql, /a\.target_user_id = \$1 OR a\.target_user_id IS NULL/);
    }
  });
});

describe('getAlert (feature 344)', () => {
  const ALERT_ID = 'a1f3c0de-0000-4000-8000-000000000001';

  function alertRow(over: any = {}): any {
    return {
      alert_id: ALERT_ID,
      severity: 3,
      category: 'backfill',
      title: 'Backfill failed',
      body: 'Backfill job 67276d1f failed',
      source_service: 'xstockstrat-ingest',
      target_user_id: 'u1',
      created_at: new Date('2026-11-15T10:00:00Z'),
      acknowledged: false,
      correlation_id: 'c-77',
      tags: [],
      context: { job_id: '67276d1f' },
      read_at: null,
      ...over,
    };
  }

  function callGetAlert(pool: any, call: any): Promise<{ err: any; res: any }> {
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    return new Promise((resolve) => impl.getAlert(call, (err: any, res: any) => resolve({ err, res })));
  }

  it('@AC-9 returns a targeted alert with source, correlation id, context and read state', async () => {
    const pool = capturingPool([alertRow()]);
    const { err, res } = await callGetAlert(pool, metaCall('u1', { alertId: ALERT_ID }));
    assert.equal(err, null);
    assert.equal(res.alertId, ALERT_ID);
    assert.equal(res.sourceService, 'xstockstrat-ingest');
    assert.equal(res.correlationId, 'c-77');
    assert.equal(res.context.job_id, '67276d1f');
    assert.equal(res.read, false);
  });

  it('@AC-3 returns a broadcast alert with an empty targetUserId', async () => {
    const pool = capturingPool([alertRow({ target_user_id: null })]);
    const { err, res } = await callGetAlert(pool, metaCall('u1', { alertId: ALERT_ID }));
    assert.equal(err, null);
    assert.equal(res.targetUserId, '');
  });

  it("@AC-2 another user's alert is code 5, through the caller-scoped predicate", async () => {
    const pool = capturingPool([]);
    const { err } = await callGetAlert(pool, metaCall('u1', { alertId: ALERT_ID }));
    assert.equal(err?.code, 5);
    assert.equal(pool.calls.length, 1);
    const sql = pool.calls[0].sql.replace(/\s+/g, ' ');
    assert.match(sql, /a\.target_user_id = \$1 OR a\.target_user_id IS NULL/);
    assert.match(sql, /a\.alert_id = \$2/);
    assert.doesNotMatch(sql, /\$1::text IS NULL/);
    assert.deepEqual(pool.calls[0].params, ['u1', ALERT_ID]);
  });

  it('a malformed id is the same code 5 and message as a missing alert, with no query', async () => {
    const missing = await callGetAlert(capturingPool([]), metaCall('u1', { alertId: ALERT_ID }));
    const pool = capturingPool([alertRow()]);
    const { err } = await callGetAlert(pool, metaCall('u1', { alertId: 'a1f3' }));
    assert.equal(err?.code, 5);
    assert.equal(err.message, missing.err?.message);
    assert.equal(pool.calls.length, 0);
  });

  it('a missing x-user-id header is code 3 with no query; the body userId is ignored', async () => {
    const pool = capturingPool([alertRow()]);
    const { err } = await callGetAlert(pool, metaCall(null, { alertId: ALERT_ID, userId: 'u1' }));
    assert.equal(err?.code, 3);
    assert.equal(pool.calls.length, 0);
  });

  it("@AC-1 returns the caller's read state from the per-user join", async () => {
    const pool = capturingPool([alertRow({ read_at: new Date('2026-11-15T11:00:00Z') })]);
    const { err, res } = await callGetAlert(pool, metaCall('u1', { alertId: ALERT_ID }));
    assert.equal(err, null);
    assert.equal(res.read, true);
    assert.ok(res.readAt instanceof Date);
    assert.match(
      pool.calls[0].sql.replace(/\s+/g, ' '),
      /LEFT JOIN notify\.alert_reads ar ON ar\.alert_id = a\.alert_id AND ar\.user_id = \$1/,
    );
  });

  it('@AC-1 context survives an Alert encode/decode round-trip', async () => {
    for (const context of [{ job_id: '67276d1f', failed_symbols: ['AAPL', 'TSLA'], attempts: 3, extra: {} }, {}]) {
      const { err, res } = await callGetAlert(capturingPool([alertRow({ context })]), metaCall('u1', { alertId: ALERT_ID }));
      assert.equal(err, null);
      const decoded = Alert.decode(Alert.encode(res).finish());
      assert.deepEqual(decoded.context, context);
    }
  });

  it('ListAlerts is unchanged: rowToAlert does not map context', () => {
    const a = rowToAlert(alertRow({ context: { a: 1 } }));
    assert.equal('context' in a, false);
  });
});

describe('acknowledgeAlert (feature 378)', () => {
  const ALERT_ID = 'a1f3c0de-0000-4000-8000-000000000001';

  function callAck(pool: any, call: any): Promise<{ err: any; res: any }> {
    const impl = new NotifyServiceImpl(pool.obj as any, {} as any, noopFanout(), noopWebPush());
    return new Promise((resolve) => impl.acknowledgeAlert(call, (err: any, res: any) => resolve({ err, res })));
  }

  it('@AC-3 an alert not visible to the caller is code 5 through the caller-scoped predicate', async () => {
    const pool = capturingPool([]);
    const { err, res } = await callAck(pool, metaCall('user-a', { alertId: ALERT_ID, userId: 'user-b' }));
    assert.equal(err?.code, 5);
    assert.equal(res, undefined);
    assert.equal(pool.calls.length, 1);
    const sql = pool.calls[0].sql.replace(/\s+/g, ' ');
    assert.match(sql, /alert_id = \$2 AND \(target_user_id = \$1 OR target_user_id IS NULL\)/);
    assert.deepEqual(pool.calls[0].params, ['user-a', ALERT_ID]);
  });

  it('@AC-4 records the header caller, not the body userId, for a targeted and a broadcast alert', async () => {
    for (const row of [{ target_user_id: 'user-a' }, { target_user_id: null }]) {
      const pool = capturingPool([row]);
      const { err, res } = await callAck(pool, metaCall('user-a', { alertId: ALERT_ID, userId: 'anyone' }));
      assert.equal(err, null);
      assert.deepEqual(res, { success: true });
      assert.equal(pool.calls[0].params[0], 'user-a');
      assert.match(pool.calls[0].sql, /acknowledged_by = \$1/);
    }
  });

  it('@AC-5 a missing x-user-id header is code 3 with no query', async () => {
    const pool = capturingPool([{}]);
    const { err } = await callAck(pool, metaCall(null, { alertId: ALERT_ID, userId: 'user-a' }));
    assert.equal(err?.code, 3);
    assert.equal(err.message, 'x-user-id header required');
    assert.equal(pool.calls.length, 0);
  });

  it('@AC-6 a nonexistent alert_id is code 5 after an UPDATE that changed no row', async () => {
    const pool = capturingPool([]);
    const { err } = await callAck(
      pool,
      metaCall('user-a', { alertId: '00000000-0000-0000-0000-000000000000', userId: 'user-a' }),
    );
    assert.equal(err?.code, 5);
    assert.equal(pool.calls.length, 1);
    assert.match(pool.calls[0].sql, /^UPDATE notify\.alerts/);
  });

  it('@AC-6 a malformed alert_id is code 5 with no query', async () => {
    const pool = capturingPool([{}]);
    const { err } = await callAck(pool, metaCall('user-a', { alertId: 'not-a-uuid', userId: 'user-a' }));
    assert.equal(err?.code, 5);
    assert.equal(err.message, 'alert not found');
    assert.equal(pool.calls.length, 0);
  });

  it('a result with no rowCount fails closed as code 5', async () => {
    const pool = { obj: { async query() { return { rows: [{}] }; } } };
    const { err } = await callAck(pool, metaCall('user-a', { alertId: ALERT_ID }));
    assert.equal(err?.code, 5);
  });

  it('a DB error is code 13', async () => {
    const pool = { obj: { async query() { throw new Error('db down'); } } };
    const { err } = await callAck(pool, metaCall('user-a', { alertId: ALERT_ID }));
    assert.equal(err?.code, 13);
  });
});

// ---------------------------------------------------------------------------
// FanoutWebhook accept handler (feature 334)
// ---------------------------------------------------------------------------

const WEBHOOK_URL = 'https://webhooks.ts.example.net:8443/hooks';
const WEBHOOK_ALLOWLIST = 'webhooks.ts.example.net:8443';

function webhookImpl(pool: any, allowlist = WEBHOOK_ALLOWLIST): any {
  return new NotifyServiceImpl(pool, { getString: () => allowlist } as any, noopFanout(), noopWebPush());
}

function sanCall(san: string | null, request: any, headers: Record<string, string> = {}): any {
  const call: any = { request, metadata: { get: (k: string) => (headers[k] ? [headers[k]] : []) } };
  if (san !== null) {
    call.getAuthContext = () => ({ sslPeerCertificate: { subjectaltname: `DNS:${san}` } });
  }
  return call;
}

function webhookRequest(over: any = {}): any {
  return {
    callbackUrl: WEBHOOK_URL,
    eventName: 'ingest.backfill.completed',
    payload: { job_id: 'job-1', status: 'PARTIAL' },
    idempotencyKey: 'backfill:job-1:PARTIAL',
    validateOnly: false,
    ...over,
  };
}

// Resolves with every callback invocation seen after the handler settles.
async function callFanoutWebhook(impl: any, call: any): Promise<{ err: any; res: any }[]> {
  const seen: { err: any; res: any }[] = [];
  await impl.fanoutWebhook(call, (err: any, res: any) => seen.push({ err, res }));
  return seen;
}

describe('fanoutWebhook (feature 334)', () => {
  it('exists on NotifyServiceImpl.prototype (the server binds handlers by name through an untyped cast)', () => {
    assert.equal(typeof (NotifyServiceImpl.prototype as any).fanoutWebhook, 'function');
  });

  it('@AC-27: a caller with no auth context is refused with code 7 and nothing is queried', async () => {
    const pool = capturingPool();
    const seen = await callFanoutWebhook(webhookImpl(pool.obj), sanCall(null, webhookRequest()));
    assert.equal(seen.length, 1);
    assert.equal(seen[0].err?.code, 7);
    assert.equal(pool.calls.length, 0);
  });

  it('@AC-27: a peer whose SAN is xstockstrat-agent is refused with code 7 and nothing is queried', async () => {
    const pool = capturingPool();
    const seen = await callFanoutWebhook(
      webhookImpl(pool.obj),
      sanCall('xstockstrat-agent', webhookRequest({ idempotencyKey: 'backfill:job-7:COMPLETED' })),
    );
    assert.equal(seen.length, 1);
    assert.equal(seen[0].err?.code, 7);
    assert.equal(pool.calls.length, 0);
  });

  it('@AC-27: an x-internal-caller header does not stand in for the peer SAN', async () => {
    const pool = capturingPool();
    const seen = await callFanoutWebhook(
      webhookImpl(pool.obj),
      sanCall('xstockstrat-agent', webhookRequest(), { 'x-internal-caller': 'ingest' }),
    );
    assert.equal(seen[0].err?.code, 7);
    assert.equal(pool.calls.length, 0);
  });

  it('@AC-27: a SAN that merely contains the allow-listed name is refused', async () => {
    const pool = capturingPool();
    for (const san of ['xstockstrat-ingest.evil.example', 'not-xstockstrat-ingest', 'XSTOCKSTRAT-INGEST']) {
      const seen = await callFanoutWebhook(webhookImpl(pool.obj), sanCall(san, webhookRequest()));
      assert.equal(seen[0].err?.code, 7, san);
    }
    assert.equal(pool.calls.length, 0);
  });

  it('@AC-5: a disallowed URL is rejected with code 3 before any query, and the URL is not echoed', async () => {
    const pool = capturingPool();
    const url = 'https://webhooks.ts.example.net.evil.org:8443/hooks?token=s3cret';
    const seen = await callFanoutWebhook(
      webhookImpl(pool.obj),
      sanCall('xstockstrat-ingest', webhookRequest({ callbackUrl: url })),
    );
    assert.equal(seen.length, 1);
    assert.equal(seen[0].err?.code, 3);
    assert.match(seen[0].err.message, /origin_not_allowed/);
    assert.ok(!seen[0].err.message.includes('evil.org'));
    assert.ok(!seen[0].err.message.includes('s3cret'));
    assert.equal(pool.calls.length, 0);
  });

  it('@AC-3 @AC-4: with an empty allowlist every URL is rejected with code 3 and nothing is queried', async () => {
    const pool = capturingPool();
    const seen = await callFanoutWebhook(webhookImpl(pool.obj, ''), sanCall('xstockstrat-ingest', webhookRequest()));
    assert.equal(seen[0].err?.code, 3);
    assert.ok(!seen[0].err.message.includes('webhooks.ts.example.net'));
    assert.equal(pool.calls.length, 0);
  });

  it('@AC-6: a valid request stores one pending row with a conflict-safe insert and succeeds', async () => {
    const pool = capturingPool();
    const seen = await callFanoutWebhook(webhookImpl(pool.obj), sanCall('xstockstrat-ingest', webhookRequest()));
    assert.equal(seen.length, 1);
    assert.equal(seen[0].err, null);
    assert.deepEqual(seen[0].res, {});
    assert.equal(pool.calls.length, 1);
    const sql = pool.calls[0].sql.replace(/\s+/g, ' ');
    assert.match(sql, /INSERT INTO notify\.webhook_deliveries/);
    assert.match(sql, /ON CONFLICT \(idempotency_key\) DO NOTHING/);
    assert.deepEqual(pool.calls[0].params, [
      'backfill:job-1:PARTIAL',
      WEBHOOK_URL,
      'ingest.backfill.completed',
      JSON.stringify({ job_id: 'job-1', status: 'PARTIAL' }),
      'xstockstrat-ingest',
    ]);
  });

  it('@AC-7: the same request twice succeeds twice, both through the conflict-safe insert', async () => {
    const pool = capturingPool();
    const impl = webhookImpl(pool.obj);
    const first = await callFanoutWebhook(impl, sanCall('xstockstrat-ingest', webhookRequest()));
    const second = await callFanoutWebhook(impl, sanCall('xstockstrat-ingest', webhookRequest()));
    assert.equal(first[0].err, null);
    assert.equal(second[0].err, null);
    assert.equal(pool.calls.length, 2);
    for (const c of pool.calls) {
      assert.match(c.sql.replace(/\s+/g, ' '), /ON CONFLICT \(idempotency_key\) DO NOTHING/);
      assert.equal(c.params[0], 'backfill:job-1:PARTIAL');
    }
  });

  it('@AC-23: an upper-case scheme and host match the allowlist', async () => {
    const pool = capturingPool();
    const seen = await callFanoutWebhook(
      webhookImpl(pool.obj),
      sanCall(
        'xstockstrat-ingest',
        webhookRequest({
          callbackUrl: 'HTTPS://WEBHOOKS.TS.EXAMPLE.NET:8443/hooks',
          idempotencyKey: 'backfill:job-9:COMPLETED',
        }),
      ),
    );
    assert.equal(seen[0].err, null);
    assert.equal(pool.calls.length, 1);
    assert.equal(pool.calls[0].params[0], 'backfill:job-9:COMPLETED');
  });

  it('@AC-24: a failing insert answers code 13 exactly once and acknowledges nothing', async () => {
    const impl = webhookImpl(makePool([], new Error('db down')));
    const seen = await callFanoutWebhook(
      impl,
      sanCall('xstockstrat-ingest', webhookRequest({ idempotencyKey: 'backfill:job-8:COMPLETED' })),
    );
    assert.equal(seen.length, 1);
    assert.equal(seen[0].err?.code, 13);
    assert.equal(seen[0].res, undefined);
    assert.ok(!String(seen[0].err.message).includes('webhooks.ts.example.net'));
  });

  it('@AC-28: validate_only with no event_name or idempotency_key succeeds and queries nothing', async () => {
    const pool = capturingPool();
    const seen = await callFanoutWebhook(
      webhookImpl(pool.obj),
      sanCall('xstockstrat-ingest', {
        callbackUrl: WEBHOOK_URL,
        eventName: '',
        payload: undefined,
        idempotencyKey: '',
        validateOnly: true,
      }),
    );
    assert.equal(seen.length, 1);
    assert.equal(seen[0].err, null);
    assert.deepEqual(seen[0].res, {});
    assert.equal(pool.calls.length, 0);
  });

  it('@AC-28: validate_only still applies the URL rule and the caller gate', async () => {
    const pool = capturingPool();
    const impl = webhookImpl(pool.obj);
    const badUrl = await callFanoutWebhook(
      impl,
      sanCall('xstockstrat-ingest', { callbackUrl: 'http://webhooks.ts.example.net:8443/hooks', validateOnly: true }),
    );
    assert.equal(badUrl[0].err?.code, 3);
    assert.match(badUrl[0].err.message, /scheme/);
    const badPeer = await callFanoutWebhook(
      impl,
      sanCall('xstockstrat-agent', { callbackUrl: WEBHOOK_URL, validateOnly: true }),
    );
    assert.equal(badPeer[0].err?.code, 7);
    assert.equal(pool.calls.length, 0);
  });

  it('field validation: empty or over-long event_name / idempotency_key and an oversized payload → code 3, no query', async () => {
    const pool = capturingPool();
    const impl = webhookImpl(pool.obj);
    const bad = [
      { eventName: '' },
      { eventName: 'e'.repeat(257) },
      { idempotencyKey: '' },
      { idempotencyKey: 'k'.repeat(257) },
      { payload: { blob: 'x'.repeat(65536) } },
      // 65536 bytes exactly fits; multi-byte characters must count as bytes, not characters.
      { payload: { blob: 'é'.repeat(32764) } },
    ];
    for (const over of bad) {
      const seen = await callFanoutWebhook(impl, sanCall('xstockstrat-ingest', webhookRequest(over)));
      assert.equal(seen.length, 1);
      assert.equal(seen[0].err?.code, 3, JSON.stringify(Object.keys(over)));
    }
    assert.equal(pool.calls.length, 0);
  });

  it('field validation: 256-character names and a payload of exactly 64 KiB are accepted', async () => {
    const pool = capturingPool();
    // {"blob":"…"} is 11 bytes of framing around the string.
    const payload = { blob: 'x'.repeat(65536 - 11) };
    assert.equal(Buffer.byteLength(JSON.stringify(payload)), 65536);
    const seen = await callFanoutWebhook(
      webhookImpl(pool.obj),
      sanCall(
        'xstockstrat-ingest',
        webhookRequest({ eventName: 'e'.repeat(256), idempotencyKey: 'k'.repeat(256), payload }),
      ),
    );
    assert.equal(seen[0].err, null);
    assert.equal(pool.calls.length, 1);
  });
});
