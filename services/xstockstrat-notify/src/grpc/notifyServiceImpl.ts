import { Pool } from 'pg';
import { v4 as uuidv4 } from 'uuid';
import { alertSeverityToNumber, alertSeverityFromJSON, AlertSeverity } from '@xstockstrat/proto/notify/v1/notify';
import { ConfigWatcher } from '../services/configWatcher';
import { FanoutDispatcher } from '../fanout/fanout';
import { WebPushDispatcher } from '../fanout/webPush';
import { checkCallbackUrlAgainstConfig } from '../fanout/webhookUrlRule';
import { getLogger } from '../services/logger';
import { observeStreamSubscribers, recordStreamEviction } from '../telemetry';

const log = getLogger('notify:impl');

// FanoutWebhook is authorized by the mTLS peer DNS SAN only — never by a request header.
const FANOUT_WEBHOOK_PEER_SANS: readonly string[] = ['xstockstrat-ingest'];
const WEBHOOK_NAME_MAX_CHARS = 256;
const WEBHOOK_PAYLOAD_MAX_BYTES = 64 * 1024;
const ALERT_ID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
// Memory-safety bound in messages (call.writableLength), not a config key.
const MAX_QUEUED_ALERTS = 1024;

function peerDnsSans(call: any): string[] {
  const raw: string = call.getAuthContext?.()?.sslPeerCertificate?.subjectaltname ?? '';
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter((s) => s.startsWith('DNS:'))
    .map((s) => s.slice('DNS:'.length));
}

interface StreamSubscriber {
  userId: string;
  categories: string[];
  severities: AlertSeverity[];
  includeAcknowledged: boolean;
  call: any;
}

export class NotifyServiceImpl {
  /** Active server-streaming subscribers, keyed by subscriptionId */
  private subscribers: Map<string, StreamSubscriber> = new Map();

  constructor(
    private readonly pool: Pool,
    private readonly config: ConfigWatcher,
    private readonly fanout: FanoutDispatcher,
    private readonly webPush: WebPushDispatcher,
  ) {
    observeStreamSubscribers(() => this.subscribers.size);
  }

  /** EmitAlert — persist the alert, then fan out to matching StreamAlerts subscribers. */
  async emitAlert(call: any, callback: any) {
    const req = call.request;
    // F-10: reject empty/whitespace title/body — proto3 strings default to "" (never null), so the
    // NOT NULL columns never fire and a blank alert would be stored and delivered. code 3 = INVALID_ARGUMENT.
    if (!req.title?.trim() || !req.body?.trim()) {
      return callback({ code: 3, message: 'title and body are required' });
    }
    try {
      const alert = await this.persistAndBroadcast(req);

      callback(null, {
        alertId: alert.alertId,
        createdAt: alert.createdAt,
      });

      this.dispatchSideChannels(alert, call.metadata);
    } catch (err: any) {
      log.error('emitAlert failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /** Raise an alert from inside notify (no RPC, no caller metadata). Rejects if the insert fails. */
  async emitInternalAlert(req: any) {
    const alert = await this.persistAndBroadcast(req);
    this.dispatchSideChannels(alert);
    return alert;
  }

  private async persistAndBroadcast(req: any) {
    const alertId = uuidv4();
    const now = new Date();

    await this.pool.query(
      `INSERT INTO notify.alerts
         (alert_id, severity, category, title, body, source_service, target_user_id,
          context, tags, correlation_id, created_at)
       VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
      [
        alertId,
        // severity is a ts-proto string enum (e.g. "ALERT_SEVERITY_WARNING") but the column is
        // INTEGER — convert to the numeric enum value before inserting.
        alertSeverityToNumber(req.severity),
        req.category,
        req.title,
        req.body,
        req.sourceService,
        req.targetUserId || null,
        JSON.stringify(req.context ?? {}),
        req.tags ?? [],
        req.correlationId || null,
        now,
      ]
    );

    // Fan-out to active StreamAlerts subscribers
    const alert = {
      alertId,
      severity: req.severity,
      category: req.category,
      title: req.title,
      body: req.body,
      sourceService: req.sourceService,
      targetUserId: req.targetUserId ?? '',
      context: req.context,
      tags: req.tags ?? [],
      correlationId: req.correlationId ?? '',
      createdAt: now,
      acknowledged: false,
    };

    let deliveredCount = 0;
    for (const [subId, sub] of this.subscribers) {
      if (this.matchesSubscriber(alert, sub)) {
        if (sub.call.writableLength >= MAX_QUEUED_ALERTS) {
          // The delete must precede the emit: any later write ends the stream with no status.
          this.subscribers.delete(subId);
          recordStreamEviction('backpressure');
          log.warn('StreamAlerts subscriber evicted', { reason: 'backpressure' });
          try {
            sub.call.emit('error', { code: 8, details: 'slow consumer evicted' });
          } catch (e: any) {
            log.warn('StreamAlerts eviction teardown failed', { error: e?.message ?? String(e) });
          }
          continue;
        }
        try {
          sub.call.write(alert);
          deliveredCount++;
        } catch {
          this.subscribers.delete(subId);
          recordStreamEviction('write_error');
          log.warn('StreamAlerts subscriber evicted', { reason: 'write_error' });
        }
      }
    }
    log.info('Alert emitted', { alertId, category: req.category, severity: req.severity, delivered: deliveredCount });
    return alert;
  }

  // Callers invoke this only AFTER answering the RPC: both dispatches are deferred and best-effort,
  // so a slow or failed side channel can never turn a succeeded emit into an RPC error.
  private dispatchSideChannels(alert: any, md?: any) {
    const alertId = alert.alertId;
    queueMicrotask(() =>
      void this.fanout.dispatch(alert).catch((e: any) =>
        log.warn('fanout dispatch rejected', { alertId, error: e?.message ?? String(e) }),
      ),
    );
    queueMicrotask(() =>
      void this.webPush.dispatch(alert, md).catch((e: any) =>
        log.warn('push dispatch rejected', { alertId, error: e?.message ?? String(e) }),
      ),
    );
  }

  /** StreamAlerts — long-lived server stream; pushes matching alerts as they are emitted. */
  streamAlerts(call: any) {
    const userId = (call.metadata?.get?.('x-user-id')?.[0] ?? '').toString();
    // Reject before subscribers.set: no subscriber, no gauge change.
    if (!userId) {
      call.emit('error', { code: 3, details: 'x-user-id header required' });
      return;
    }
    const req = call.request;
    const subId = uuidv4();

    const subscriber: StreamSubscriber = {
      userId,
      categories: req.categories ?? [],
      severities: req.severities ?? [],
      includeAcknowledged: req.includeAcknowledged ?? false,
      call,
    };
    this.subscribers.set(subId, subscriber);

    log.info('New StreamAlerts subscriber', {
      subId,
      userId: subscriber.userId,
      categories: subscriber.categories,
    });

    call.on('cancelled', () => {
      if (this.subscribers.delete(subId)) log.info('StreamAlerts subscriber disconnected', { subId });
    });
    call.on('error', () => {
      if (this.subscribers.delete(subId)) recordStreamEviction('stream_error');
    });
  }

  async acknowledgeAlert(call: any, callback: any) {
    const userId = (call.metadata?.get?.('x-user-id')?.[0] ?? '').toString();
    if (!userId) {
      return callback({ code: 3, message: 'x-user-id header required' });
    }
    const alertId = call.request.alertId;
    if (!ALERT_ID_RE.test(alertId ?? '')) {
      return callback({ code: 5, message: 'alert not found' });
    }
    try {
      const result = await this.pool.query(
        'UPDATE notify.alerts SET acknowledged = true, acknowledged_by = $1, acknowledged_at = NOW() WHERE alert_id = $2 AND (target_user_id = $1 OR target_user_id IS NULL)',
        [userId, alertId]
      );
      if ((result.rowCount ?? 0) === 0) {
        return callback({ code: 5, message: 'alert not found' });
      }
      callback(null, { success: true });
    } catch (err: any) {
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * MarkAlertRead — record that the calling user has read the given alerts (feature 203). Owner is
   * the propagated x-user-id header (C-03), with a body-userId fallback for direct gRPC test callers.
   * The JOIN notify.alerts suppresses phantom alert_ids per-row; ON CONFLICT DO NOTHING keeps the
   * original read_at (AC-3 idempotency).
   */
  async markAlertRead(call: any, callback: any) {
    const userId = call.metadata?.get?.('x-user-id')?.[0]?.toString() || call.request.userId || null;
    if (!userId) {
      return callback({ code: 3, message: 'x-user-id header required' });
    }
    const alertIds = call.request.alertIds;
    if (!alertIds || alertIds.length === 0) {
      return callback(null, {});
    }
    try {
      await this.pool.query(
        `INSERT INTO notify.alert_reads (alert_id, user_id, read_at)
         SELECT u.alert_id, $2, NOW()
         FROM unnest($1::uuid[]) AS u(alert_id)
         JOIN notify.alerts a ON a.alert_id = u.alert_id
         ON CONFLICT DO NOTHING`,
        [alertIds, userId]
      );
      callback(null, {});
    } catch (err: any) {
      callback({ code: 13, message: err.message });
    }
  }

  async listAlerts(call: any, callback: any) {
    const req = call.request;
    // The owner is the x-user-id header only; the body userId is ignored.
    const userId = (call.metadata?.get?.('x-user-id')?.[0] ?? '').toString();
    if (!userId) {
      return callback({ code: 3, message: 'x-user-id header required' });
    }
    // proto3 zero-default trap: `req.limit || 50` would also replace a real 0, `?? 50` would keep 0.
    const limit = req.limit > 0 ? req.limit : 50;
    try {
      // Promise.all serializes at pool-max-1; auto-parallels if the pool grows.
      const [result, countResult] = await Promise.all([
        this.pool.query(
          `SELECT a.*, ar.read_at
           FROM notify.alerts a
           LEFT JOIN notify.alert_reads ar ON ar.alert_id = a.alert_id AND ar.user_id = $1
           WHERE (a.target_user_id = $1 OR a.target_user_id IS NULL)
             ${req.unreadOnly ? 'AND ar.alert_id IS NULL' : ''}
           ORDER BY a.created_at DESC LIMIT $2`,
          [userId, limit]
        ),
        this.pool.query(
          `SELECT COUNT(*) AS count
           FROM notify.alerts a
           WHERE (a.target_user_id = $1 OR a.target_user_id IS NULL)
             AND NOT EXISTS (
               SELECT 1 FROM notify.alert_reads ar
               WHERE ar.alert_id = a.alert_id AND ar.user_id = $1
             )`,
          [userId]
        ),
      ]);
      callback(null, {
        alerts: result.rows.map(rowToAlert),
        unreadCount: parseInt(countResult.rows[0]?.count ?? '0', 10),
      });
    } catch (err: any) {
      callback({ code: 13, message: err.message });
    }
  }

  // Identity is the x-user-id header only; a missing, not-visible and malformed id all answer the
  // same code 5 so they are indistinguishable.
  async getAlert(call: any, callback: any) {
    const userId = (call.metadata?.get?.('x-user-id')?.[0] ?? '').toString();
    if (!userId) {
      return callback({ code: 3, message: 'x-user-id header required' });
    }
    const alertId = call.request.alertId;
    if (!ALERT_ID_RE.test(alertId ?? '')) {
      return callback({ code: 5, message: 'alert not found' });
    }
    try {
      const result = await this.pool.query(
        `SELECT a.*, ar.read_at
         FROM notify.alerts a
         LEFT JOIN notify.alert_reads ar ON ar.alert_id = a.alert_id AND ar.user_id = $1
         WHERE (a.target_user_id = $1 OR a.target_user_id IS NULL)
           AND a.alert_id = $2`,
        [userId, alertId]
      );
      const row = result.rows[0];
      if (!row) {
        return callback({ code: 5, message: 'alert not found' });
      }
      callback(null, { ...rowToAlert(row), context: row.context ?? {} });
    } catch (err: any) {
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * RegisterPushSubscription — upsert (by globally-unique `endpoint`) for the calling user (feature 165).
   * Owner comes from the trusted propagated `x-user-id` header (C-03), never the request body.
   */
  async registerPushSubscription(call: any, callback: any) {
    const userId = (call.metadata?.get?.('x-user-id')?.[0] ?? '').toString();
    if (!userId) {
      return callback({ code: 3, message: 'x-user-id header required' });
    }
    const { endpoint, p256dh, auth, userAgent } = call.request;
    if (!endpoint || !p256dh || !auth) {
      return callback({ code: 3, message: 'endpoint, p256dh and auth are required' });
    }
    try {
      const result = await this.pool.query(
        `INSERT INTO notify.push_subscriptions (user_id, endpoint, p256dh, auth, user_agent)
         VALUES ($1,$2,$3,$4,$5)
         ON CONFLICT (endpoint) DO UPDATE
           SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh,
               auth = EXCLUDED.auth, user_agent = EXCLUDED.user_agent, created_at = NOW()
         RETURNING subscription_id`,
        [userId, endpoint, p256dh, auth, userAgent || null],
      );
      callback(null, { subscriptionId: result.rows[0].subscription_id });
    } catch (err: any) {
      log.error('registerPushSubscription failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * UnregisterPushSubscription — delete by `endpoint` only, NOT user-scoped: an endpoint is a
   * possession-proven capability and the register upsert can reassign it, so user scoping strands rows (AC-3).
   */
  async unregisterPushSubscription(call: any, callback: any) {
    try {
      const result = await this.pool.query(
        'DELETE FROM notify.push_subscriptions WHERE endpoint = $1',
        [call.request.endpoint],
      );
      callback(null, { deleted: (result.rowCount ?? 0) > 0 });
    } catch (err: any) {
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * FanoutWebhook — accept one outbound webhook delivery. Every check precedes the insert; a
   * callback URL is a capability and is never echoed in an error or a log line.
   */
  async fanoutWebhook(call: any, callback: any) {
    const sourceService = peerDnsSans(call).find((s) => FANOUT_WEBHOOK_PEER_SANS.includes(s));
    if (!sourceService) {
      return callback({ code: 7, message: 'peer not authorized for FanoutWebhook' });
    }
    const req = call.request;
    const verdict = checkCallbackUrlAgainstConfig(this.config, req.callbackUrl ?? '');
    if (verdict.ok === false) {
      return callback({ code: 3, message: `callback_url rejected: ${verdict.reason}` });
    }
    if (req.validateOnly) {
      return callback(null, {});
    }
    const validName = (v: any) =>
      typeof v === 'string' && v.length > 0 && v.length <= WEBHOOK_NAME_MAX_CHARS;
    if (!validName(req.eventName) || !validName(req.idempotencyKey)) {
      return callback({
        code: 3,
        message: `event_name and idempotency_key are required (max ${WEBHOOK_NAME_MAX_CHARS} characters)`,
      });
    }
    const payload = JSON.stringify(req.payload ?? {});
    if (Buffer.byteLength(payload) > WEBHOOK_PAYLOAD_MAX_BYTES) {
      return callback({ code: 3, message: `payload exceeds ${WEBHOOK_PAYLOAD_MAX_BYTES} bytes` });
    }
    try {
      await this.pool.query(
        `INSERT INTO notify.webhook_deliveries
           (idempotency_key, callback_url, event_name, payload, source_service)
         VALUES ($1,$2,$3,$4,$5)
         ON CONFLICT (idempotency_key) DO NOTHING`,
        [req.idempotencyKey, req.callbackUrl, req.eventName, payload, sourceService],
      );
    } catch (err: any) {
      log.error('fanoutWebhook failed', { error: err.message, origin: verdict.origin });
      return callback({ code: 13, message: 'webhook delivery could not be stored' });
    }
    callback(null, {});
  }

  private matchesSubscriber(alert: any, sub: StreamSubscriber): boolean {
    if (alert.targetUserId && alert.targetUserId !== sub.userId) {
      return false;
    }
    if (sub.categories.length > 0 && !sub.categories.includes(alert.category)) {
      return false;
    }
    if (sub.severities.length > 0 && !sub.severities.includes(alert.severity)) {
      return false;
    }
    if (!sub.includeAcknowledged && alert.acknowledged) {
      return false;
    }
    return true;
  }
}

export function rowToAlert(row: any) {
  return {
    alertId: row.alert_id,
    // DB stores severity as the numeric enum value but ts-proto's encoder expects the string enum
    // (else UNRECOGNIZED) — convert the integer back here.
    severity: alertSeverityFromJSON(row.severity),
    category: row.category,
    title: row.title,
    body: row.body,
    sourceService: row.source_service,
    targetUserId: row.target_user_id ?? '',
    createdAt: new Date(row.created_at),
    acknowledged: row.acknowledged,
    correlationId: row.correlation_id ?? '',
    tags: row.tags ?? [],
    // Per-user read state (feature 203) — populated by the ListAlerts LEFT JOIN on notify.alert_reads;
    // absent (unread) when no join row exists. StreamAlerts rows carry no read_at, so read=false there.
    read: row.read_at != null,
    readAt: row.read_at ? new Date(row.read_at) : undefined,
  };
}
