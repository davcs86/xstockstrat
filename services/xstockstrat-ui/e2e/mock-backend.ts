/**
 * Merged gRPC mock server for xstockstrat-ui E2E tests.
 *
 * Starts three separate http2 servers:
 *   Port 9091 — trader segment: TradingService, PortfolioService, NotifyService,
 *               MarketDataService, IdentityService
 *   Port 9092 — insights segment: AnalysisService, IdentityService, TradingService,
 *               PortfolioService, IndicatorsService (template RPCs only, feature 224)
 *   Port 9093 — config-ui segment: ConfigService, IdentityService, IngestService
 *
 * IDENTITY_ENDPOINT in playwright.config.ts points all segments at 9091 since the
 * IdentityService mock is identical across all three source services.
 */
import * as http2 from 'node:http2';
import { devCerts } from './helpers/devCerts';
import { ConnectError, Code } from '@connectrpc/connect';
import { connectNodeAdapter } from '@connectrpc/connect-node';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { AnalysisService, ReadinessRule } from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { ConfigService } from '@xstockstrat/proto/config/v1/config_pb';
import { IdentityService } from '@xstockstrat/proto/identity/v1/identity_pb';
import { IngestService, SignalSourceOperation } from '@xstockstrat/proto/ingest/v1/ingest_pb';
import { IndicatorsService } from '@xstockstrat/proto/indicators/v1/indicators_pb';
import { LedgerService } from '@xstockstrat/proto/ledger/v1/ledger_pb';
import { MarketDataService } from '@xstockstrat/proto/marketdata/v1/marketdata_pb';
import { Environment, Timeframe, TradingMode } from '@xstockstrat/proto/common/v1/common_pb';
import { NotifyService, type Alert } from '@xstockstrat/proto/notify/v1/notify_pb';
import {
  ALERT_STREAM_ALL,
  ALERT_STREAM_HELD,
  ALERT_STREAM_HOLD_MS,
  ALERT_STREAM_HOLD_TRACE_ID,
  ALERT_LIST_WITH_READ_STATE,
  MOCK_UNREAD_COUNT,
  ALERT_DETAILS,
} from './fixtures/alerts';
import { PortfolioService } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
import { TradingService } from '@xstockstrat/proto/trading/v1/trading_pb';
import type { JsonObject } from '@bufbuild/protobuf';
import {
  REFRESH_REVOKED_TOKEN,
  REFRESH_STALL_TOKEN,
  REFUSED_PASSWORD,
  signTestJwt,
  TEST_REFRESH_TOKEN,
} from './helpers/auth';
import {
  HEADER_ACCESS_SCOPE,
  HEADER_INTERNAL_CALLER,
  HEADER_TRACE_ID,
  HEADER_USER_ID,
} from '../src/lib/headers';
import { ssoStubRecord, ssoStubState } from './helpers/stubIdp';
import { ADMIN_SCOPE } from '../src/lib/server/auth';
import {
  TEST_USER_ID,
  TEST_USER_EMAIL,
  BROKER_ACCOUNT_ALPACA,
  BROKER_ACCOUNT_HALTED,
  BROKER_ACCOUNT_NEW,
  BROKER_ACCOUNTS,
  PORTFOLIO_ALPACA,
  PORTFOLIOS,
  STRATEGY_SCORES,
  STRATEGY_DEF_LIVE,
  STRATEGY_DEFINITIONS,
  insufficientDataResult,
  prefixGapRange,
  PORTFOLIO_EQUITY_CURVE,
  SIZING_MODE_LEGACY,
  SIZING_MODE_PORTFOLIO,
  FILL_MODEL_SAME_BAR_CLOSE,
  FILL_MODEL_NEXT_BAR_OPEN,
  OPPORTUNITIES,
  SCHD_FUNDAMENTALS_UNAVAILABLE_OPPORTUNITY,
  MYSZ_FORMULA_UNREADABLE_OPPORTUNITY,
  CAPR_LATEST_PRICE,
  symbolReadiness,
  READINESS_BUCKET_OVERRIDE,
  exitReadiness,
  POSITIONS,
  positionForSymbol,
  ORDERS,
  orderForId,
  CONFIG_KEY_FIXTURES,
  SIGNAL_SOURCES,
  SYSTEM_SOURCE_OWNER_ID,
  FORMULA_TEMPLATE_ZSCORE,
  FORMULA_TEMPLATE_INSTANCE,
  STRATEGY_TEMPLATE_MEANREV,
  SOURCE_TEMPLATE_NEWSLETTER,
  FUNDAMENTALS_AAPL,
  FUNDAMENTALS_STALL_SYMBOL,
  BACKTEST_EVAL_FAILED_WARNING,
  SSO_LINK_PASSWORD,
  SSO_WEB_CLIENT_SECRET,
} from './fixtures';
import { USER_VIEWS, LAST_ADMIN_USER_ID, USER_PROFILE } from './fixtures/users';
import { PLATFORM_TRADING_STATE_VALUES } from './fixtures/configKeys';
import { APPS_REVOKE_FAILS } from './fixtures/users';
import { Role } from '@xstockstrat/proto/identity/v1/identity_pb';
import {
  LEDGER_EXPORT_EVENTS,
  EXPORT_DISABLED_SENTINEL,
  CLOSED_POSITION_ROWS,
  closedPositionPage,
  closedPositionPayload,
  OWNER_SCOPE_ORDER_FILLED_EVENTS,
  LINEAGE_FILL_EVENTS,
  lineageOtherUserFills,
  type LedgerExportFixtureRow,
  OWNER_SCOPE_FOREIGN_USER_ID,
  OWNER_SCOPE_FOREIGN_COPILOT_NOTE_TEXT,
} from './fixtures/ledgerEvents';
import { LINEAGE_ORDERS, LINEAGE_LIST_PAGE_SIZE } from './fixtures/orders';
import { copilotStreamKey } from '../src/lib/copilot';
import { criterionDetailRow } from './fixtures/screenResults';
import { backfillJob } from './fixtures/backfillJobs';
import {
  INDICATOR_COMPONENTS_DIP_BUYER_VOL_STOP,
  INDICATOR_COMPONENTS_PALETTE_13,
  INDICATOR_SERIES_AAPL,
} from './fixtures/indicatorSeries';
import { PNL_PATTERNS_AAPL, PNL_PATTERNS_RSI_14 } from './fixtures/pnlPatterns';
import { NEWSLETTER_A_ATTRIBUTION, SOURCE_ATTRIBUTION } from './fixtures/attribution';
import { BackfillStatus } from '@xstockstrat/proto/ingest/v1/ingest_pb';

function ledgerEventMsg(r: LedgerExportFixtureRow) {
  return {
    eventId: r.eventId,
    eventType: r.eventType,
    sourceService: r.sourceService,
    correlationId: r.correlationId,
    streamKey: r.streamKey,
    sequence: r.sequence,
    userId: r.userId,
    occurredAt: timestampFromDate(new Date(r.occurredAtIso)),
    payload: r.payload,
  };
}

export const TRADER_MOCK_PORT = 9091;
export const INSIGHTS_MOCK_PORT = 9092;
export const CONFIG_UI_MOCK_PORT = 9093;

// feature 098 — per-symbol readiness bucket overrides for the watchlists rollup e2e. Keyed by
// dedicated symbols the rollup test creates (never AAPL/MSFT/… asserted by other specs), so the
// default `symbolReadiness` (2/3 → "watching") is untouched for every other consumer. Fields spread
// over the fixture in the `evaluateReadiness` handler.
// feature 133 — strategy ownership. Every pre-seeded fixture strategy is owned by user A
// (`TEST_USER_ID`); the composite `(user_id, strategy_id)` PK means a second user (`TEST_USER_B_ID`)
// may hold the same id without collision. The handlers below resolve the caller from the propagated
// `x-user-id` header (never the request body) and mirror the analysis backend's uniform
// PERMISSION_DENIED for a non-owner, so the cross-user isolation e2e proves the BFF forwards
// identity and the backend gates on it.
const A_OWNED_STRATEGY_IDS = new Set<string>([
  ...STRATEGY_DEFINITIONS.map((d) => d.strategyId),
  'strat-owned-by-a', // dedicated ownership-spec fixture
]);

function mockDailyBars(symbol: string | undefined) {
  const sym = (symbol ?? '').toUpperCase();
  // CAPR: 2 daily bars with distinct OHLC for meaningful assertions (feature 188).
  if (sym === 'CAPR') {
    return {
      bars: [
        {
          symbol: 'CAPR',
          time: { seconds: BigInt(1705536000), nanos: 0 }, // 2024-01-18
          open: 11.8,
          high: 12.1,
          low: 11.65,
          close: 11.92,
          volume: BigInt(1000000),
          vwap: 11.88,
          tradeCount: 5000,
          timeframe: '1d',
          timeframeEnum: Timeframe.TIMEFRAME_1DAY,
          source: 'alpaca',
        },
        {
          symbol: 'CAPR',
          time: { seconds: BigInt(1705622400), nanos: 0 }, // 2024-01-19
          open: 11.92,
          high: 12.25,
          low: 11.78,
          close: 12.15,
          volume: BigInt(1200000),
          vwap: 12.02,
          tradeCount: 6000,
          timeframe: '1d',
          timeframeEnum: Timeframe.TIMEFRAME_1DAY,
          source: 'alpaca',
        },
      ],
    };
  }
  return {
    bars: [
      {
        symbol: 'AAPL',
        // Bar.time (feature 125 FR-6): the Symbol page reads these to build the
        // GetIndicatorSeries request's parity-aligned x-axis.
        time: { seconds: BigInt(1704067200), nanos: 0 }, // 2024-01-01
        open: 188.0,
        high: 190.5,
        low: 187.2,
        close: 189.8,
        volume: BigInt(45000000),
        vwap: 189.1,
        tradeCount: 120000,
        timeframe: '1d',
        timeframeEnum: Timeframe.TIMEFRAME_1DAY,
        source: 'alpaca',
      },
      {
        symbol: 'AAPL',
        time: { seconds: BigInt(1704153600), nanos: 0 }, // 2024-01-02
        open: 189.8,
        high: 192.0,
        low: 188.5,
        close: 191.5,
        volume: BigInt(38000000),
        vwap: 190.5,
        tradeCount: 98000,
        timeframe: '1d',
        timeframeEnum: Timeframe.TIMEFRAME_1DAY,
        source: 'alpaca',
      },
    ],
  };
}

function callerUserId(ctx: { requestHeader: Headers }): string {
  return ctx.requestHeader.get(HEADER_USER_ID) ?? '';
}

type MockProfile = {
  userId: string;
  email: string;
  phone: string;
  displayName: string;
  metadata: JsonObject;
};
const profiles = new Map<string, MockProfile>();

function profileOf(ctx: { requestHeader: Headers }): MockProfile {
  const userId = callerUserId(ctx);
  let profile = profiles.get(userId);
  if (!profile) {
    const email = userId === TEST_USER_ID ? TEST_USER_EMAIL : `${userId}@example.com`;
    profile = { userId, email, ...structuredClone(USER_PROFILE) };
    profiles.set(userId, profile);
  }
  return profile;
}

// Feature 391 — the users whose one authorized app was revoked.
const revokedApps = new Set<string>();

function callerIsAdmin(ctx: { requestHeader: Headers }): boolean {
  return (Number(ctx.requestHeader.get(HEADER_ACCESS_SCOPE) ?? '0') & ADMIN_SCOPE) !== 0;
}

/** Whether a mode-scoped analysis read asks for LIVE; a request with no mode is refused, as the server does. */
function requireLive(mode: TradingMode): boolean {
  if (mode !== TradingMode.PAPER && mode !== TradingMode.LIVE) {
    throw new ConnectError('trading_mode is required', Code.InvalidArgument);
  }
  return mode === TradingMode.LIVE;
}

// Template RPCs (feature 224), shared shape across indicators/analysis/ingest: an unknown template id
// is NOT_FOUND, and ManageTemplate echoes the template it was sent (the BFF admin gate runs first).
function findTemplate<T extends { meta: { templateId: string } }>(
  templates: T[],
  templateId: string,
): T {
  const found = templates.find((t) => t.meta.templateId === templateId);
  if (!found) throw new ConnectError(`template ${templateId} not found`, Code.NotFound);
  return found;
}

function assertStrategyOwner(
  ctx: { requestHeader: Headers },
  strategyId: string | undefined,
): void {
  // A caller who is not the owner of a pre-seeded (user-A) strategy is denied uniformly — no
  // NOT_FOUND vs PERMISSION_DENIED distinction (anti-IDOR, design decision 3). A brand-new id the
  // caller is registering is not in the owned set, so it passes (the caller owns what they create).
  if (strategyId && A_OWNED_STRATEGY_IDS.has(strategyId) && callerUserId(ctx) !== TEST_USER_ID) {
    throw new ConnectError('strategy not found or not owned by caller', Code.PermissionDenied);
  }
}

// The BFF dials these mocks over mutual TLS (connectClients.ts), so each mock is a secure h2 server
// presenting the multi-SAN mock leaf and REQUIRING a CA-signed client cert — exercising the real
// handshake + authority-pin path end to end, and refusing any plaintext client (@AC-4).
type MockServer = http2.Http2Server | http2.Http2SecureServer;

export function tlsOptions(): http2.SecureServerOptions {
  const { ca, mockCert, mockKey } = devCerts();
  return { ca, cert: mockCert, key: mockKey, requestCert: true, rejectUnauthorized: true };
}

let traderServer: MockServer | null = null;
let insightsServer: MockServer | null = null;
let configUiServer: MockServer | null = null;

const activeSessions = new Set<http2.Http2Session>();

function trackSessions(srv: MockServer): void {
  srv.on('session', (session) => {
    activeSessions.add(session);
    session.on('close', () => activeSessions.delete(session));
  });
}

function stopServer(srv: MockServer | null): Promise<void> {
  return new Promise((resolve, reject) => {
    if (!srv) return resolve();
    // Destroy persistent h2 sessions (Next.js BFF keeps them alive)
    // so close() resolves immediately instead of waiting for drain.
    for (const session of activeSessions) {
      if (session.socket && !session.socket.destroyed) {
        session.destroy();
      }
    }
    srv.close((err) => (err ? reject(err) : resolve()));
  });
}

export async function startMockBackend(): Promise<void> {
  const testAccessToken = await signTestJwt();

  // Feature 345 — SSO identity RPCs answer from the stub-IdP state (e2e/helpers/stubIdp.ts).
  const ssoRefusal = (detail: string | null) => {
    if (detail) throw new ConnectError(detail, Code.FailedPrecondition);
  };
  const identityHandlers = {
    async authenticateUser(req: { password: string }) {
      if (ssoStubState.mode === 'oidc') {
        throw new ConnectError('password login disabled', Code.PermissionDenied);
      }
      if (req.password === REFUSED_PASSWORD) {
        throw new ConnectError('invalid credentials', Code.Unauthenticated);
      }
      return {
        accessToken: testAccessToken,
        refreshToken: TEST_REFRESH_TOKEN,
        claims: { userId: TEST_USER_ID, email: TEST_USER_EMAIL, roles: [] },
      };
    },
    async refreshToken(req: { refreshToken: string }, ctx: { signal: AbortSignal }) {
      // feature 271: a stalled identity — never answers until the caller's deadline aborts it.
      if (req.refreshToken === REFRESH_STALL_TOKEN) {
        await new Promise<void>((resolve) => ctx.signal.addEventListener('abort', () => resolve()));
        throw new ConnectError('aborted by caller', Code.Canceled);
      }
      if (req.refreshToken === REFRESH_REVOKED_TOKEN) {
        throw new ConnectError('refresh token revoked', Code.Unauthenticated);
      }
      return {
        accessToken: testAccessToken,
        refreshToken: TEST_REFRESH_TOKEN,
        claims: { userId: TEST_USER_ID, email: TEST_USER_EMAIL, roles: [] },
      };
    },
    async revokeToken() {
      return { success: true };
    },
    async resolveExternalIdentity() {
      ssoRefusal(ssoStubState.resolveRefusal);
      return { userId: TEST_USER_ID, roles: [], isActive: true };
    },
    async issueSessionForUser(req: { userId: string }) {
      ssoRefusal(ssoStubState.issueRefusal);
      return {
        accessToken: await signTestJwt([], { id: req.userId, email: TEST_USER_EMAIL }),
        refreshToken: TEST_REFRESH_TOKEN,
        claims: { userId: req.userId, email: TEST_USER_EMAIL, roles: [] },
      };
    },
    async linkExternalIdentity(req: {
      userId: string;
      issuer: string;
      subject: string;
      password: string;
    }) {
      if (ssoStubState.mode !== 'both') ssoRefusal('link disabled');
      if (req.password !== SSO_LINK_PASSWORD) ssoRefusal('invalid credentials');
      ssoRefusal(ssoStubState.linkRefusal);
      ssoStubRecord.links.push({ userId: req.userId, issuer: req.issuer, subject: req.subject });
      return {};
    },
    async getExternalIdentityLinks(req: { userId: string }) {
      return {
        issuers: ssoStubRecord.links.filter((l) => l.userId === req.userId).map((l) => l.issuer),
      };
    },
    // Feature 391 — the caller's own profile, kept per calling user.
    async getUserMetadata(_req: unknown, ctx: { requestHeader: Headers }) {
      return { userMetadata: profileOf(ctx) };
    },
    async updateUserMetadata(
      req: { phone?: string; displayName?: string; metadata?: JsonObject },
      ctx: { requestHeader: Headers },
    ) {
      const profile = profileOf(ctx);
      if (req.phone !== undefined) profile.phone = req.phone;
      if (req.displayName !== undefined) profile.displayName = req.displayName;
      if (req.metadata !== undefined) profile.metadata = req.metadata;
      return { userMetadata: profile };
    },
    // Feature 051 — authorized-apps management. Returns one app (no token/secret fields)
    // so the /accounts page renders a deterministic row through the real BFF→gRPC path.
    async listAuthorizedApps(_req: unknown, ctx: { requestHeader: Headers }) {
      // Feature 391 — the page is loaded on the server, so a revoke is remembered, per calling user.
      if (revokedApps.has(callerUserId(ctx))) return { apps: [] };
      return {
        apps: [
          {
            clientId: 'oauthc_e2e',
            clientName: 'Claude.ai (E2E)',
            authorizedAt: { seconds: BigInt(Math.floor(Date.now() / 1000)), nanos: 0 },
            redirectUris: ['https://claude.ai/cb'],
          },
        ],
      };
    },
    async revokeAuthorizedApp(_req: unknown, ctx: { requestHeader: Headers }) {
      if (callerUserId(ctx) === APPS_REVOKE_FAILS.id) {
        throw new ConnectError('revoke failed', Code.Internal);
      }
      revokedApps.add(callerUserId(ctx));
      return { success: true };
    },
    // ── User management (admin-gated, feature 043) ──────────────────────────
    // The config-ui BFF (forwardAdmin) admin-gates before these are reached, so non-admin denial
    // (AC-7) is a BFF concern; these return password-free User views and simulate the last-admin
    // guard for the AC-11 target.
    async listUsers() {
      return { users: USER_VIEWS };
    },
    async getUser(req: { userId: string }) {
      const user = USER_VIEWS.find((u) => u.userId === req.userId);
      if (!user) throw new ConnectError('user not found', Code.NotFound);
      return { user };
    },
    async createUser(req: { email: string; roles?: Role[] }) {
      return {
        user: {
          userId: 'new-user-001',
          email: req.email,
          roles: req.roles && req.roles.length > 0 ? req.roles : [Role.TRADER],
          isActive: true,
          createdAt: timestampFromDate(new Date()),
        },
      };
    },
    async updatePassword() {
      return {}; // empty — no password echoed (AC-10)
    },
    async setUserRoles(req: { userId: string; roles?: Role[] }) {
      if (req.userId === LAST_ADMIN_USER_ID && !(req.roles ?? []).includes(Role.ADMIN)) {
        throw new ConnectError('cannot remove last admin', Code.FailedPrecondition);
      }
      const base = USER_VIEWS.find((u) => u.userId === req.userId) ?? USER_VIEWS[0];
      return { user: { ...base, roles: req.roles ?? base.roles } };
    },
    async setUserActive(req: { userId: string; active: boolean }) {
      if (req.userId === LAST_ADMIN_USER_ID && req.active === false) {
        throw new ConnectError('cannot remove last admin', Code.FailedPrecondition);
      }
      const base = USER_VIEWS.find((u) => u.userId === req.userId) ?? USER_VIEWS[0];
      return { user: { ...base, isActive: req.active } };
    },
  };

  // ── Port 9091 — Trader segment ──────────────────────────────────────────
  // placeOrderIntents: an in-memory map keyed by clientOrderId, genuinely exercising
  // dedup (feature 101) rather than just echoing the field back — a repeat call with a
  // clientOrderId already seen in this test run returns the SAME stored response, not a
  // freshly-built one (see docs/roadmap/ledger/insights.md 2026-07-27: "a mock that echoes
  // a request field back as its response cannot distinguish a correct consumer from an
  // incorrect one"). The orderId itself stays the fixed 'mock-order-001' literal that
  // order-form.spec.ts hard-asserts — startMockBackend() runs once for the whole Playwright
  // run (global-setup.ts), so this map is shared/persistent across every spec file and
  // worker; a counter-based id would make that assertion depend on cross-file run order.
  const placeOrderIntents = new Map<
    string,
    { orderId: string; status: number; tradingMode: number; qty: number; stopPrice: number }
  >();
  const traderHandler = connectNodeAdapter({
    routes(router) {
      router.service(TradingService, {
        async placeOrder(req) {
          const clientOrderId = req.clientOrderId;
          const stored = clientOrderId ? placeOrderIntents.get(clientOrderId) : undefined;
          if (stored) {
            return stored;
          }
          // qty/stopPrice (feature 023): a plausible auto-sized order response, so
          // OrderForm's post-submit "qty N, stop N" display (C-14) has something to
          // render — the mock ignores req's own qty/side, per the existing note below.
          const resp = {
            orderId: 'mock-order-001',
            status: 3,
            tradingMode: req.tradingMode,
            qty: 5,
            stopPrice: 148.25,
            // Concrete TIF (DAY) — after the TimeInForce enum change an omitted field defaults to
            // 0/UNSPECIFIED, which breaks TIF-specific assertions.
            timeInForce: 1,
          };
          if (clientOrderId) placeOrderIntents.set(clientOrderId, resp);
          return resp;
        },
        async cancelOrder() {
          // Order-ticket page Cancel action (feature 096). Specs that need a specific
          // CancelOrder response still page.route() their own (orders.spec.ts).
          return { success: true };
        },
        async replaceOrder(req) {
          // Order-ticket page Edit → ReplaceOrder (feature 096); echoes the working order back
          // as still NEW so the UI reflects the amendment.
          return { ...orderForId(req.orderId), status: 1 };
        },
        async confirmOrder(req) {
          // Offline order fill confirmation (feature 157). Status is genuinely DERIVED from
          // filled_qty vs qty (NEW=1 / PARTIALLY_FILLED=2 / FILLED=3), never echoed from the request.
          const order = orderForId(req.orderId);
          const qty = Number(order.qty ?? 0);
          const filled = Number(req.filledQty ?? 0);
          const status = filled <= 0 ? 1 : filled < qty ? 2 : 3;
          return { ...order, filledQty: req.filledQty, filledAvgPrice: req.filledAvgPrice, status };
        },
        async listOrders(req) {
          // Server-side symbol filter (feature 096): the per-symbol Orders & fills table on the
          // Position page issues ListOrders with a symbol; the unfiltered Orders list omits it.
          const orders = req.symbol ? ORDERS.filter((o) => o.symbol === req.symbol) : ORDERS;
          // feature 251 — the position-lineage read (page size 51) also sees LINEAGE_ORDERS.
          const lineage =
            req.page?.pageSize === LINEAGE_LIST_PAGE_SIZE
              ? LINEAGE_ORDERS.filter(
                  (o) =>
                    (!req.symbol || o.symbol === req.symbol) &&
                    (!req.accountId || o.accountId === req.accountId) &&
                    (!req.tradingMode || o.tradingMode === req.tradingMode),
                )
              : [];
          return { orders: [...orders, ...lineage] };
        },
        async getOrder(req) {
          // Single-order read for the order-ticket page (feature 096).
          return orderForId(req.orderId);
        },
        async *streamOrderUpdates(_req, ctx) {
          // Held open until the client aborts: a clean end would make the page reconnect.
          await new Promise<void>((r) =>
            ctx.signal.addEventListener('abort', () => r(), { once: true }),
          );
        },
        async listBrokerAccounts() {
          return { accounts: BROKER_ACCOUNTS };
        },
        async registerBrokerAccount() {
          return { account: BROKER_ACCOUNT_NEW };
        },
        async deregisterBrokerAccount() {
          return {};
        },
        async updateBrokerAccountCredentials() {
          return { account: BROKER_ACCOUNT_ALPACA };
        },
        async getTradingEnvironment() {
          return { applicationEnv: 'development', liveTradingEnabled: false };
        },
        // Feature 179 — succeed UNCONDITIONALLY: a PermissionDenied must originate ONLY from the
        // BFF forwardAdmin gate (Step 3), never the backend, so the non-admin e2e isolates that gate.
        // Echo the resumed id back cleared so applyAccountUpdate targets the real row (in-place clear).
        async resumeAccount(req: { accountId: string }) {
          return { account: { ...BROKER_ACCOUNT_HALTED, id: req.accountId, halted: false } };
        },
      });

      router.service(PortfolioService, {
        async getPortfolio() {
          return {
            equity: 52341.89,
            cash: 18200.0,
            buyingPower: 36400.0,
            dayPnl: 341.89,
            dayPnlPct: 0.0066,
            totalPnl: 2341.89,
            positions: [
              { symbol: 'AAPL', unrealizedPnl: 215.3 },
              { symbol: 'MSFT', unrealizedPnl: -87.4 },
            ],
          };
        },
        async listPortfolios() {
          // Both accounts so the Book → Portfolio combined view + account cards render (083).
          return { portfolios: PORTFOLIOS };
        },
        async listPositions() {
          // POSITIONS carries the AAPL (factor Tech, stop, flag STOP_NEAR) + MSFT (no risk meta)
          // fixtures. AAPL unrealizedPnl (100.0) matches PORTFOLIO_ALPACA for C-10(b) parity.
          return { positions: POSITIONS, page: { nextPageToken: '' } };
        },
        async getPosition(req) {
          // Single-position read for the dedicated Position page (feature 096); same authoritative
          // fixture as listPositions so the page's unrealized P&L ties to the Exposure list.
          // A symbol not in the fixture set is genuinely unheld → NotFound, mirroring the real
          // PortfolioService.GetPosition (feature 125: the unified page renders its research
          // sections for such symbols instead of a position).
          const held = POSITIONS.find((p) => p.symbol === (req.symbol ?? '').toUpperCase());
          if (!held) {
            throw new ConnectError(`no position for ${req.symbol}`, Code.NotFound);
          }
          return held;
        },
        async listWatchlists() {
          // Default: no watchlists (feature 125 — the unified page's FR-11 gate then renders the
          // Screening branch). Specs needing a watchlisted symbol override this per-test via
          // page.route (see position-detail.spec.ts).
          return { watchlists: [] };
        },
      });

      // In-memory Copilot thread store (feature 083, Step 27) — the BFF rewrites the client
      // key to copilot:<user>:default and forces event_type copilot.message before it reaches
      // this mock, so we key by the resolved stream_key.
      const copilotThreads = new Map<string, { role: string; text: string; sequence: bigint }[]>();
      // Foreign user's thread (feature 263 AC-3): the trader BFF must never resolve a caller to it.
      copilotThreads.set(copilotStreamKey(OWNER_SCOPE_FOREIGN_USER_ID), [
        { role: 'user', text: OWNER_SCOPE_FOREIGN_COPILOT_NOTE_TEXT, sequence: BigInt(1) },
      ]);

      router.service(LedgerService, {
        async queryEvents(req) {
          // feature 031 — the /insights performance dashboard reads realized closes. The BFF has
          // already forced streamKey to portfolio:<user_id>; we key off event_type. occurredAt is a
          // real Timestamp (message-init) and payload is a plain Struct object (the producer's
          // snake_case keys), so closedTradesFromEvents can map realized_pnl/cost_basis/opened_at.
          if (req.eventType === 'portfolio.position.closed') {
            const { rows, nextPageToken } = closedPositionPage(CLOSED_POSITION_ROWS, req.page);
            return {
              events: rows.map((r) => ({
                eventId: `evt-closed-${r.sequence}`,
                eventType: 'portfolio.position.closed',
                sourceService: 'xstockstrat-portfolio',
                streamKey: req.streamKey,
                sequence: BigInt(r.sequence),
                userId: 'test-user-001',
                occurredAt: timestampFromDate(new Date(r.occurredAtIso)),
                payload: closedPositionPayload(r),
              })),
              page: { nextPageToken },
            };
          }
          if (req.eventType === 'copilot.message' || req.streamKey?.startsWith('copilot:')) {
            const msgs = copilotThreads.get(req.streamKey) ?? [];
            return {
              events: msgs.map((m, i) => ({
                eventId: `copilot-${i}`,
                eventType: 'copilot.message',
                streamKey: req.streamKey,
                sourceService: 'xstockstrat-ui',
                payload: { role: m.role, text: m.text },
                sequence: m.sequence,
              })),
              page: { nextPageToken: '' },
            };
          }
          // feature 102 — reconciliation status for /trader/positions (useReconciliationStatus).
          // Default branch: one healthy tick, no mismatch. Overridden per-test via page.route()
          // for the mismatch/halt scenarios (positions-reconciliation.spec.ts).
          if (req.streamKey?.startsWith('account:')) {
            return {
              events: [
                {
                  eventId: 'evt-reconciliation-001',
                  eventType: 'reconciliation.mismatch_found',
                  streamKey: req.streamKey,
                  sourceService: 'xstockstrat-trading',
                  payload: { mismatch_class: 'quantity_discrepancy', tick_at: Date.now() },
                  sequence: BigInt(1),
                },
              ],
              page: { nextPageToken: '' },
            };
          }
          // feature 251 — position-lineage reads. A streamKey returns that order's fills; a
          // sourceService-scoped read without one is a platform-wide page of other users' fills.
          if (req.eventType === 'order.filled' && (req.streamKey || req.sourceService)) {
            if (!req.streamKey) {
              return {
                events: lineageOtherUserFills(100).map(ledgerEventMsg),
                page: { nextPageToken: 'p2' },
              };
            }
            return {
              events: LINEAGE_FILL_EVENTS.filter(
                (r) =>
                  r.streamKey === req.streamKey && (!req.ownerOnly || r.userId === TEST_USER_ID),
              ).map(ledgerEventMsg),
              page: { nextPageToken: '' },
            };
          }
          // feature 263 — mirrors the ledger owner predicate: ownerOnly keeps only the caller's rows,
          // so a BFF that does not force it leaks the foreign and NULL-owned fixture rows.
          return {
            events: OWNER_SCOPE_ORDER_FILLED_EVENTS.filter(
              (r) => !req.ownerOnly || r.userId === TEST_USER_ID,
            ).map(ledgerEventMsg),
            page: { nextPageToken: '' },
          };
        },
        async appendEvent(req) {
          const existing = copilotThreads.get(req.streamKey) ?? [];
          const payload = (req.payload ?? {}) as Record<string, unknown>;
          const sequence = BigInt(existing.length + 1);
          existing.push({
            role: String(payload.role ?? 'user'),
            text: String(payload.text ?? ''),
            sequence,
          });
          copilotThreads.set(req.streamKey, existing);
          return { eventId: `copilot-${existing.length}`, sequence };
        },
        // Feature 021 — ExportEvents server stream. Honors event_type subset + window bound,
        // simulates the disabled gate via the EXPORT_DISABLED_SENTINEL event_type (no config
        // service in the mock). Streams the fixture rows batched, ordered by sequence.
        async *exportEvents(req) {
          const et = String(req.eventType ?? '');
          if (et === EXPORT_DISABLED_SENTINEL) {
            throw new ConnectError('ledger export is disabled', Code.FailedPrecondition);
          }
          if (req.start && req.end) {
            const spanDays = (Number(req.end.seconds) - Number(req.start.seconds)) / 86_400;
            if (spanDays > 365) {
              throw new ConnectError(
                'window exceeds ledger.export.max_window_days',
                Code.InvalidArgument,
              );
            }
          }
          const types = et
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean);
          const rows = [...LEDGER_EXPORT_EVENTS]
            .filter((r) => types.length === 0 || types.includes(r.eventType))
            .sort((a, b) => Number(a.sequence - b.sequence));
          // Batch per row to prove the client streams (no full-set buffering, AC-7).
          for (const r of rows) {
            yield {
              events: [
                {
                  eventId: r.eventId,
                  eventType: r.eventType,
                  sourceService: r.sourceService,
                  correlationId: r.correlationId,
                  streamKey: r.streamKey,
                  sequence: r.sequence,
                  userId: r.userId,
                  occurredAt: timestampFromDate(new Date(r.occurredAtIso)),
                  payload: r.payload,
                },
              ],
            };
          }
        },
      });

      router.service(NotifyService, {
        async *streamAlerts(_req, ctx): AsyncGenerator<Alert> {
          // feature 271 @AC-5: hold the stream open past the unary default, abort-aware.
          if (ctx.requestHeader.get(HEADER_TRACE_ID) === ALERT_STREAM_HOLD_TRACE_ID) {
            const held = await new Promise<boolean>((resolve) => {
              const timer = setTimeout(() => resolve(true), ALERT_STREAM_HOLD_MS);
              ctx.signal.addEventListener('abort', () => {
                clearTimeout(timer);
                resolve(false);
              });
            });
            if (held) yield ALERT_STREAM_HELD as Alert;
            return;
          }
          for (const alert of ALERT_STREAM_ALL) {
            yield alert as Alert;
          }
          // Stays open until the client aborts: a clean end would make AlertStream reconnect.
          await new Promise<void>((r) =>
            ctx.signal.addEventListener('abort', () => r(), { once: true }),
          );
        },
        async listAlerts(req) {
          // feature 339 — unreadOnly must include ALERT_STREAM_ALL, or the drawer prunes streamed rows.
          if (req.unreadOnly) {
            const unread = [
              ...ALERT_LIST_WITH_READ_STATE.filter((a) => !a.read),
              ...ALERT_STREAM_ALL,
            ];
            return { alerts: unread, unreadCount: unread.length };
          }
          // feature 203 — per-user read state + server-side unread count.
          return { alerts: ALERT_LIST_WITH_READ_STATE, unreadCount: MOCK_UNREAD_COUNT };
        },
        // feature 203 — accept the mark-read call; the mock does not persist state (the E2E specs use
        // page.route() for stateful assertions).
        async markAlertRead() {
          return {};
        },
        // feature 344 — the list fixtures resolve too, so inbox rows can link to their alert page.
        async getAlert(req: { alertId?: string }) {
          const found = [...ALERT_DETAILS, ...ALERT_LIST_WITH_READ_STATE].find(
            (a) => a.alertId === req.alertId,
          );
          if (!found) throw new ConnectError('alert not found', Code.NotFound);
          return found;
        },
        // Feature 165: echo the caller resolved from the propagated x-user-id header back as the
        // subscription id, so the e2e can assert the notify service derives the owner from the
        // session-forwarded header (not the request body) — the IDOR guard.
        async registerPushSubscription(
          _req: { endpoint?: string },
          ctx: { requestHeader: Headers },
        ) {
          return { subscriptionId: callerUserId(ctx) };
        },
        // deleted=true iff an endpoint was provided; the endpoint is echoed via the (absent) body,
        // so the e2e asserts the call reached here with the right endpoint through the response shape.
        async unregisterPushSubscription(req: { endpoint?: string }) {
          return { deleted: !!req.endpoint };
        },
      });

      router.service(MarketDataService, {
        async getBars(req) {
          return mockDailyBars(req.symbol);
        },
        // One response entry per requested symbol, reusing the single-symbol fixtures.
        async batchGetBars(req) {
          return {
            results: req.symbols.map((symbol) => ({ symbol, bars: mockDailyBars(symbol).bars })),
          };
        },
        async listAssets() {
          return {
            assets: [
              { symbol: 'AAPL', exchange: 'NASDAQ', assetClass: 'us_equity' },
              { symbol: 'MSFT', exchange: 'NASDAQ', assetClass: 'us_equity' },
              { symbol: 'TSLA', exchange: 'NASDAQ', assetClass: 'us_equity' },
            ],
          };
        },
        async getFundamentals(req, ctx) {
          // feature 220: a stalled upstream — never answers until the caller's deadline aborts it.
          if ((req.symbol ?? '').toUpperCase() === FUNDAMENTALS_STALL_SYMBOL) {
            await new Promise<void>((resolve) =>
              ctx.signal.addEventListener('abort', () => resolve()),
            );
            throw new ConnectError('aborted by caller', Code.Canceled);
          }
          // feature 125 (FR-7): AAPL has data; any other symbol has none — the real backend
          // surfaces a no-data miss as UNAVAILABLE (not NotFound), which the UI treats as the
          // explicit no-data state.
          if ((req.symbol ?? '').toUpperCase() === 'AAPL') {
            return { fundamentals: FUNDAMENTALS_AAPL };
          }
          throw new ConnectError(`fmp: no fundamentals for ${req.symbol}`, Code.Unavailable);
        },
        async getFundamentalsMulti(req) {
          // feature 205: snapshot fundamentals for the formula fundamentals grid symbol-prefill.
          // AAPL has data; any other requested symbol is simply absent from the response.
          const wanted = (req.symbols ?? []).map((s: string) => s.toUpperCase());
          return { fundamentals: wanted.includes('AAPL') ? [FUNDAMENTALS_AAPL] : [] };
        },
        async getHistoricalFundamentals(req) {
          // feature 204 baseline handler (the data-explorer spec drives precise scenarios via
          // page.route; this serves non-intercepted navigation). AAPL only; single page.
          if ((req.symbol ?? '').toUpperCase() !== 'AAPL') {
            return { periods: [], pagination: { nextPageToken: '' } };
          }
          return {
            periods: [
              {
                symbol: 'AAPL',
                fiscalPeriod: 'Q1-2024',
                periodType: 'quarterly',
                periodEnd: { seconds: BigInt(1711843200), nanos: 0 }, // 2024-03-31
                filedDate: { seconds: BigInt(1714521600), nanos: 0 }, // 2024-05-01
                marketCap: 2.9e12,
                pbRatio: 45.0,
                eps: 1.52,
                currency: 'USD',
                source: 'edgar',
                missingMetrics: ['pe_ratio'],
              },
            ],
            pagination: { nextPageToken: '' },
          };
        },
        async getLatestPrice(req) {
          // feature 095: CAPR (in-queue) has a live trade + prior close; ZZZZ is an OFF-queue symbol
          // that still has a live price (drives the Signal-detail off-queue fallback, AC-13); any
          // other symbol is unavailable — last_price/prev_close unset (the AC-11 omit-not-fabricate
          // path), never a fabricated 0.
          const sym = (req.symbol ?? '').toUpperCase();
          if (sym === 'CAPR') return CAPR_LATEST_PRICE;
          if (sym === 'ZZZZ') {
            return { symbol: 'ZZZZ', lastPrice: 9.87, prevClose: 9.5, source: 'alpaca' };
          }
          return { symbol: req.symbol ?? '', source: 'alpaca' };
        },
      });

      router.service(IdentityService, identityHandlers);
    },
  });

  await new Promise<void>((resolve, reject) => {
    traderServer = http2.createSecureServer(tlsOptions(), traderHandler);
    trackSessions(traderServer);
    traderServer.on('error', reject);
    traderServer.listen(TRADER_MOCK_PORT, '127.0.0.1', () => resolve());
  });

  // ── Port 9092 — Insights segment ────────────────────────────────────────

  // feature 068: ONE fixture object feeds both listBacktests (summary rows) and
  // getBacktest (full detail) so the two read paths cannot drift (structural C-10(b)
  // parity — the e2e asserts the opened run's metrics equal the row's).
  const HIST_RUN_METRICS = {
    strategyId: 'strat-history-001',
    // bt-hist-2 — the run with persisted detail.
    detailed: {
      backtestId: 'bt-hist-2',
      status: 1, // BACKTEST_STATUS_OK
      totalReturn: 0.15,
      annualizedReturn: 0.12,
      sharpeRatio: 1.6,
      maxDrawdown: 0.08,
      winRate: 0.62,
      totalTrades: 5,
      profitFactor: 1.4,
      symbols: ['AAPL'],
      overallScore: 0.72,
      rating: 'B',
      completedAt: { seconds: BigInt(1717286400), nanos: 0 }, // 2024-06-02
      rangeStart: { seconds: BigInt(1704067200), nanos: 0 }, // 2024-01-01
      rangeEnd: { seconds: BigInt(1717200000), nanos: 0 }, // 2024-06-01
      // feature 150: this run used the portfolio sizing model → the Past Runs "Mode" column and,
      // once opened, the results-surface badge + portfolio equity curve.
      sizingMode: SIZING_MODE_PORTFOLIO,
      // feature 151: this run used next-bar-open fills → the Past Runs "Fill model" column.
      fillModel: FILL_MODEL_NEXT_BAR_OPEN,
    },
    // bt-hist-1 — legacy run, no persisted detail (getBacktest answers NOT_FOUND).
    legacy: {
      backtestId: 'bt-hist-1',
      status: 1,
      totalReturn: -0.03,
      annualizedReturn: -0.02,
      sharpeRatio: 0.4,
      maxDrawdown: 0.2,
      winRate: 0.45,
      totalTrades: 3,
      profitFactor: 0.9,
      symbols: ['MSFT'],
      overallScore: 0.41,
      rating: 'D',
      completedAt: { seconds: BigInt(1717200000), nanos: 0 }, // 2024-06-01
      sizingMode: SIZING_MODE_LEGACY, // feature 150: legacy-mode row → "Legacy" in the Mode column
      fillModel: FILL_MODEL_SAME_BAR_CLOSE, // feature 151: → "Same-bar close" in the Fill model column
    },
  };
  const histDay = (i: number) => ({ seconds: BigInt(1704067200 + i * 86400), nanos: 0 });
  // Full persisted detail for bt-hist-2: same seven metrics as its summary row, plus
  // trades with entry/exit timestamps and per-bar diagnostics carrying equity.
  const HIST_RUN_DETAIL = {
    backtestId: HIST_RUN_METRICS.detailed.backtestId,
    strategyId: HIST_RUN_METRICS.strategyId,
    totalReturn: HIST_RUN_METRICS.detailed.totalReturn,
    annualizedReturn: HIST_RUN_METRICS.detailed.annualizedReturn,
    sharpeRatio: HIST_RUN_METRICS.detailed.sharpeRatio,
    maxDrawdown: HIST_RUN_METRICS.detailed.maxDrawdown,
    winRate: HIST_RUN_METRICS.detailed.winRate,
    totalTrades: HIST_RUN_METRICS.detailed.totalTrades,
    profitFactor: HIST_RUN_METRICS.detailed.profitFactor,
    completedAt: HIST_RUN_METRICS.detailed.completedAt,
    status: 1,
    initialCapital: 100000,
    trades: [
      {
        symbol: 'AAPL',
        side: 'long',
        qty: 100,
        entryPrice: 185.5,
        exitPrice: 192.3,
        pnl: 680,
        entryTime: histDay(1),
        exitTime: histDay(3),
      },
      {
        symbol: 'AAPL',
        side: 'long',
        qty: 100,
        entryPrice: 190.1,
        exitPrice: 188.2,
        pnl: -190,
        entryTime: histDay(4),
        exitTime: histDay(5),
      },
    ],
    diagnostics: [
      {
        symbol: 'AAPL',
        noTradeReason: 0,
        barsTotal: 6,
        warmupBars: 1,
        bars: Array.from({ length: 6 }, (_, i) => ({
          symbol: 'AAPL',
          barIndex: i,
          timestamp: histDay(i),
          open: 185 + i,
          high: 186 + i,
          low: 184 + i,
          close: 185.5 + i,
          volume: BigInt(1000 + i),
          vwap: 185.4 + i,
          warmup: i < 1,
          signalScore: 0.1 * i,
          conviction: 0.2 + 0.1 * i,
          action: i === 1 ? 3 : i === 3 ? 4 : 2, // ENTER_LONG / EXIT_LONG / HOLD_FLAT
          equity: 100000 + i * 150,
        })),
      },
    ],
    // feature 150: portfolio-mode detail — the badge + the separate portfolio equity curve chart.
    sizingMode: SIZING_MODE_PORTFOLIO,
    portfolioEquityCurve: PORTFOLIO_EQUITY_CURVE,
    // feature 151: next-bar-open fill model → the results-surface "Next-bar open" badge.
    fillModel: FILL_MODEL_NEXT_BAR_OPEN,
  };

  const insightsHandler = connectNodeAdapter({
    routes(router) {
      router.service(AnalysisService, {
        async listStrategies(_req, ctx) {
          // feature 133: only the owner (user A) sees the seeded strategies; a different caller
          // gets an empty list (cross-user isolation, AC-3).
          if (callerUserId(ctx) !== TEST_USER_ID) return { strategies: [] };
          return { strategies: STRATEGY_SCORES };
        },
        // feature 156 — the config-ui admin "Run fundamentals scan" card dials this via the
        // config-ui BFF, whose analysisClient targets ANALYSIS_ENDPOINT (=9092 in e2e). Distinct,
        // non-echoed fields so the spec's summary assertions have teeth.
        async runFundamentalsScan() {
          return {
            runId: 'run-fs-e2e',
            symbolsProcessed: 3,
            signalsEmitted: 1,
            callsSpent: 2,
            deferredCount: 0,
            status: 'completed',
          };
        },
        // feature 083 — ranked opportunity queue; feature 190 — server-side filters/sort + facet.
        async listOpportunities(req) {
          const min = req.minConviction ?? 0;
          const reqSources: string[] = req.sources ?? [];
          const actionFilter = req.actionFilter ?? 0;
          const sort = req.sort ?? 0;
          const MARKERS = [
            'watchlist',
            'position',
            'denied',
            'fundamentals_unavailable',
            'formula_unreadable',
          ];
          type Opp = (typeof OPPORTUNITIES)[number];
          const expirySec = (o: Opp) =>
            o.validUntil?.seconds ? Number(o.validUntil.seconds) : Infinity;
          // SCHD's skip row and MYSZ's unreadable row are reachable only through the symbol filter.
          const symbol = (req.symbol ?? '').trim().toUpperCase();
          const pool: Opp[] =
            symbol === 'SCHD'
              ? [SCHD_FUNDAMENTALS_UNAVAILABLE_OPPORTUNITY as unknown as Opp]
              : symbol === 'MYSZ'
                ? [MYSZ_FORMULA_UNREADABLE_OPPORTUNITY as unknown as Opp]
                : OPPORTUNITIES.filter((o) => !symbol || o.symbol === symbol);
          const rows = pool.filter(
            (o) =>
              // feature 132/185/215/289: muted, data-unavailable, fundamentals-skip and formula-
              // unreadable rows are exempt from the CONVICTION floor only — mirrors the backend.
              (o.muted ||
                o.dataUnavailable ||
                (o as { fundamentalsUnavailable?: boolean }).fundamentalsUnavailable ||
                (o as { formulaUnreadable?: boolean }).formulaUnreadable ||
                o.conviction >= min) &&
              // feature 190: source/action filters apply to ALL rows (muted/unavailable NOT exempt).
              (reqSources.length === 0 || reqSources.includes(o.source)) &&
              (actionFilter === 0 || o.action === actionFilter),
          );
          // feature 190: symbol-grouped sort mirroring the server ORDER BY — group positioned by its
          // best member (conviction desc, or soonest expiry for EXPIRY), rows contiguous per symbol.
          // feature 200: MAX(symbol_score) OVER PARTITION BY symbol, DESC NULLS LAST — a symbol
          // with no score-eligible row sinks last (Infinity group key).
          const symScore = (sym: string): number | null => {
            const vals = rows
              .filter((o) => o.symbol === sym)
              .map((o) => (o as { symbolScore?: number }).symbolScore)
              .filter((v): v is number => v != null);
            return vals.length ? Math.max(...vals) : null;
          };
          const groupKey = (sym: string) =>
            sort === 3 // OPPORTUNITY_SORT_SYMBOL_SCORE
              ? symScore(sym) == null
                ? Infinity
                : -(symScore(sym) as number)
              : sort === 2 // OPPORTUNITY_SORT_EXPIRY
                ? Math.min(...rows.filter((o) => o.symbol === sym).map(expirySec))
                : -Math.max(...rows.filter((o) => o.symbol === sym).map((o) => o.conviction));
          const sorted = [...rows].sort(
            (a, b) =>
              groupKey(a.symbol) - groupKey(b.symbol) ||
              a.symbol.localeCompare(b.symbol) ||
              (sort === 2 ? expirySec(a) - expirySec(b) : b.conviction - a.conviction),
          );
          // feature 190: the source facet — distinct real sources over the FULL queue, independent of
          // the request filters (O3), so a selected source can never vanish from the chip menu.
          const availableSources = [
            ...new Set(OPPORTUNITIES.map((o) => o.source).filter((s) => s && !MARKERS.includes(s))),
          ].sort();
          return {
            opportunities: sorted,
            availableSources,
            // feature 185 FR-4 — the cold/failed pending signals default false here; a per-test
            // page.route mock overrides them to exercise the computing / compute-failed UI states.
            computing: false,
            computeFailed: false,
          };
        },
        // feature 097 — the persisted-disposition RPC exists on the server so a call resolves.
        // Stateful snooze/dismiss *persistence* is proven per-test via page.route isolation
        // (opportunities.spec.ts) — the shared server can't hold per-test state under
        // Playwright fullyParallel without cross-worker pollution (mirrors watchlistMock.ts).
        async setOpportunityAction() {
          return {};
        },
        // feature 083 — traced condition readiness for the Signal-detail panel.
        // feature 098 — per-symbol bucket overrides let the watchlists rollup e2e exercise all four
        // ready/watching/quiet/no-data states. `symbolReadiness` stays single-arg (the `.map` below
        // is an arrow, not point-free, so the array index is never passed as a second argument);
        // overrides are spread at this call site so the shared AAPL default is unchanged.
        async evaluateReadiness(req) {
          // feature 125 — a stale/deleted `?strategy=` param threads a strategyId the analysis
          // service no longer knows; the real EvaluateReadiness aborts NOT_FOUND, and
          // SignalReadiness renders a distinct "no longer exists" message (not the generic error).
          if (req.strategyId === 'strat-notfound-readiness-01') {
            throw new ConnectError(`strategy '${req.strategyId}' not found`, Code.NotFound);
          }
          const syms = req.symbols.length ? req.symbols : ['AAPL'];
          // feature 138 — a held (REDUCE/ADD) opportunity's panel requests the EXIT rule; return
          // the distinct exit trace so the e2e can prove the exit rule was traced (not entry).
          if (req.rule === ReadinessRule.EXIT) {
            return { readiness: syms.map((s) => exitReadiness(s)) };
          }
          return {
            readiness: syms.map((s) => ({
              ...symbolReadiness(s),
              ...(READINESS_BUCKET_OVERRIDE[s] ?? {}),
            })),
          };
        },
        // feature 181 — cache-first watchlist readiness decoration. Default empty (the in-process
        // listWatchlists default is [] too); the watchlists specs drive the decorated rows via the
        // per-test page.route in e2e/helpers/watchlistMock.ts.
        async getWatchlistReadiness() {
          return { rows: [], page: {} };
        },
        // feature 083 — per-strategy analytics for the Engine → Strategies detail.
        async getStrategyAnalytics(req) {
          return {
            strategyId: req.strategyId,
            expectancy: 0.35,
            blendedHitRate: 0.62,
            maxDrawdown: 0.14,
            signals30d: 42,
            taken: 9,
            queueShare: 0.2,
          };
        },
        async scoreStrategy() {
          return { overallScore: 0.5, rating: 'C' };
        },
        // Feature 053: return a structured INSUFFICIENT_DATA result with a coverage gap so
        // the backtest view renders the gap panel + "backfill this range" action (AC-4).
        async runBacktest(req) {
          if (req.strategyId === 'strat-insufficient-001') {
            // A short-history symbol: a *successful* INSUFFICIENT_DATA result whose gap is the
            // pre-window prefix, distinct from the requested window (never an error).
            return {
              backtestId: 'bt-insufficient-1',
              strategyId: req.strategyId,
              status: 2, // BACKTEST_STATUS_INSUFFICIENT_DATA
              totalReturn: 0,
              totalTrades: 0,
              trades: [],
              coverageGaps: [
                {
                  symbol: req.symbols[0] ?? 'ZZZZ',
                  timeframe: 4, // TIMEFRAME_1DAY
                  requestedRange: req.range,
                  barsHave: BigInt(53),
                  barsNeed: BigInt(200),
                  gap: prefixGapRange(req.range),
                },
              ],
              diagnostics: [],
            };
          }
          if (req.strategyId === 'strat-diag-001') {
            // feature 064: an OK result carrying per-bar diagnostics + a no-trade reason.
            const sym = req.symbols[0] ?? 'AAPL';
            const bar = (
              i: number,
              close: number,
              indicators: Record<string, number>,
              warmup: boolean,
              action: number,
            ) => ({
              symbol: sym,
              barIndex: i,
              timestamp: { seconds: BigInt(1704067200 + i * 86400), nanos: 0 },
              open: close,
              high: close + 1,
              low: close - 1,
              close,
              volume: BigInt(100 + i),
              vwap: close,
              indicators,
              warmup,
              signalScore: 0,
              conviction: warmup ? 0 : 0.5,
              action,
            });
            return {
              backtestId: 'bt-diag-1',
              strategyId: req.strategyId,
              status: 1, // BACKTEST_STATUS_OK
              totalTrades: 0,
              trades: [],
              coverageGaps: [],
              diagnostics: [
                {
                  symbol: sym,
                  barsTotal: 3,
                  warmupBars: 1,
                  noTradeReason: 2, // NO_TRADE_REASON_ENTRY_NEVER_TRUE
                  bars: [
                    bar(0, 10, {}, true, 1), // WARMUP
                    bar(1, 11, { sma_fast: 10.5 }, false, 2), // HOLD_FLAT
                    bar(2, 12, { sma_fast: 11.5, sma_slow: 11 }, false, 2),
                  ],
                },
              ],
            };
          }
          if (req.strategyId === 'strat-fundamentals-etf-001') {
            // feature 215: a fundamentals strategy refused on the ETF SCHD — reason 5 + ETF label.
            return {
              backtestId: 'bt-fundamentals-etf-1',
              strategyId: req.strategyId,
              status: 2, // BACKTEST_STATUS_INSUFFICIENT_DATA
              totalTrades: 0,
              trades: [],
              coverageGaps: [],
              diagnostics: [
                {
                  symbol: 'SCHD',
                  barsTotal: 0,
                  warmupBars: 0,
                  noTradeReason: 5, // NO_TRADE_REASON_FUNDAMENTALS_UNAVAILABLE
                  fundamentalsGap: 1, // FUNDAMENTALS_GAP_ETF
                  bars: [],
                },
              ],
            };
          }
          if (req.strategyId === 'strat-eval-failed-001') {
            // feature 275: AAPL's evaluation failed upstream — reason 6 + its per-symbol warning.
            return {
              backtestId: 'bt-eval-failed-1',
              strategyId: req.strategyId,
              status: 2, // BACKTEST_STATUS_INSUFFICIENT_DATA
              totalTrades: 0,
              trades: [],
              coverageGaps: [],
              warnings: [BACKTEST_EVAL_FAILED_WARNING],
              diagnostics: [
                {
                  symbol: 'AAPL',
                  barsTotal: 0,
                  warmupBars: 0,
                  noTradeReason: 6, // NO_TRADE_REASON_EVALUATION_FAILED
                  bars: [],
                },
              ],
            };
          }
          if (req.strategyId === 'strat-formula-error-001') {
            // feature 067: a custom-formula component failed to execute — the symbol carries
            // a distinct FORMULA_ERROR reason with no bars, and the banner still renders.
            return {
              backtestId: 'bt-formula-error-1',
              strategyId: req.strategyId,
              status: 1, // BACKTEST_STATUS_OK (a partial run; the banner is bars-independent)
              totalTrades: 0,
              trades: [],
              coverageGaps: [],
              diagnostics: [
                {
                  symbol: req.symbols[0] ?? 'AAPL',
                  barsTotal: 0,
                  warmupBars: 0,
                  noTradeReason: 4, // NO_TRADE_REASON_FORMULA_ERROR
                  bars: [],
                },
              ],
            };
          }
          // feature 150: a portfolio-mode fresh run returns an OK result carrying the mode + a
          // distinct portfolio equity curve; legacy (default) returns the pre-existing
          // INSUFFICIENT_DATA gap fixture. The two branches differ in sizingMode so the assertion
          // has teeth (insights.md 2026-07-27 — an all-equal fixture tests nothing).
          if (req.sizingMode === SIZING_MODE_PORTFOLIO) {
            return {
              backtestId: 'bt-portfolio-1',
              strategyId: req.strategyId,
              status: 1, // BACKTEST_STATUS_OK
              totalReturn: 0.016,
              annualizedReturn: 0.05,
              sharpeRatio: 1.1,
              maxDrawdown: 0.04,
              winRate: 0.6,
              totalTrades: 2,
              profitFactor: 1.5,
              symbols: req.symbols,
              initialCapital: 100000,
              trades: [],
              coverageGaps: [],
              diagnostics: [],
              sizingMode: SIZING_MODE_PORTFOLIO,
              portfolioEquityCurve: PORTFOLIO_EQUITY_CURVE,
              capitalSkips: [],
              // feature 151: echo the requested fill model (else legacy same-bar-close).
              fillModel: req.fillModel || FILL_MODEL_SAME_BAR_CLOSE,
            };
          }
          // feature 071: the gap a windowed run reports is the PRE-window warm-up span, not
          // the requested window — so this honors req.range rather than echoing it back.
          return insufficientDataResult(req.strategyId, req.symbols, req.range);
        },
        async getStrategyReport(req) {
          // feature 065: a strategy whose grade was cleared (never earned / definition changed)
          // answers NOT_FOUND — the detail page renders the cleared-grade empty state.
          if (req.strategyId === 'strat-notfound-001') {
            throw new ConnectError('no eligible evidence', Code.NotFound);
          }
          if (req.strategyId === 'strat-history-001') {
            // A strategy with a persisted, derived score (run-history rows come from ListBacktests).
            return {
              strategyId: req.strategyId,
              score: {
                strategyId: req.strategyId,
                overallScore: 0.72,
                rating: 'B',
                componentScores: { sharpe: 0.75, drawdown: 0.7, win_rate: 0.6 },
                // feature 065: evidence provenance behind the derived headline grade.
                evidenceSymbols: 8,
                evidenceDays: 2100,
                provisional: false,
              },
            };
          }
          // No prior backtest — the page falls back to the run-backtest flow above.
          return { strategyId: req.strategyId };
        },
        async listBacktests(req) {
          if (req.strategyId === 'strat-history-001') {
            // Newest first; rows come from the shared 068 fixture (see HIST_RUN_METRICS).
            return {
              runs: [
                { ...HIST_RUN_METRICS.detailed, strategyId: req.strategyId },
                { ...HIST_RUN_METRICS.legacy, strategyId: req.strategyId },
              ],
            };
          }
          return { runs: [] };
        },
        // feature 068: persisted full detail keyed by backtest_id. bt-hist-2 → full result
        // (same metrics as its summary row); bt-hist-1 → NOT_FOUND (legacy/evicted state);
        // anything else → NOT_FOUND.
        async getBacktest(req) {
          if (req.backtestId === HIST_RUN_DETAIL.backtestId) {
            return HIST_RUN_DETAIL;
          }
          throw new ConnectError('no detailed data for this run', Code.NotFound);
        },
        // Feature 060: deterministic ranked screen result — 3 results, score-ordered,
        // one with INSUFFICIENT_DATA + a coverage gap.
        async screenSymbols(req) {
          // feature 125: a single-symbol scan (the Symbol page's Screening section) returns the
          // per-criterion criterionRawValues/criterionPassed maps, never the universe-collapsed
          // composite score. ref_name 'c1' matches SymbolScreening's default first criterion.
          if (req.symbols.length === 1) {
            return {
              results: [criterionDetailRow(req.symbols[0], 42.5, true)],
              coverageGaps: [],
            };
          }
          const symbols = req.symbols.length ? req.symbols : ['AAA', 'BBB', 'CCC'];
          return {
            results: [
              {
                symbol: symbols[0],
                score: 0.91,
                passed: true,
                status: 1,
                criterionScores: { c1: 0.9 },
                // feature 083 raw columns (FR-8).
                pe: 22.5,
                rsi: 58,
                atr: 3.2,
                revGrowth: 0.12,
                held: true,
              },
              {
                symbol: symbols[1] ?? 'BBB',
                score: 0.55,
                passed: true,
                status: 1,
                criterionScores: { c1: 0.5 },
                pe: 15,
                rsi: 45,
                atr: 2.1,
                revGrowth: 0.05,
                held: false,
              },
              {
                symbol: symbols[2] ?? 'CCC',
                score: 0,
                passed: false,
                status: 2, // SCREEN_RESULT_STATUS_INSUFFICIENT_DATA
                gap: {
                  symbol: symbols[2] ?? 'CCC',
                  timeframe: 4,
                  barsHave: BigInt(0),
                  barsNeed: BigInt(2),
                },
              },
            ],
            coverageGaps: [],
          };
        },
        // Feature 048: trader BFF analysisClient dials ANALYSIS_ENDPOINT (9092 in e2e),
        // so the live-strategy methods are mocked here.
        async listStrategyDefinitions(_req, ctx) {
          // feature 133: definitions are owner-scoped — a non-owner sees none (AC-3).
          if (callerUserId(ctx) !== TEST_USER_ID) {
            return { definitions: [], totalCount: 0 };
          }
          return {
            definitions: STRATEGY_DEFINITIONS,
            totalCount: STRATEGY_DEFINITIONS.length,
          };
        },
        async setStrategyLive(req, ctx) {
          assertStrategyOwner(ctx, req.strategyId); // feature 133 — owner-gated (AC-2)
          return {
            definition: {
              ...STRATEGY_DEF_LIVE,
              strategyId: req.strategyId,
              liveEnabled: req.liveEnabled,
            },
          };
        },
        // Feature 050: strategy-authoring RPCs proxied by the insights BFF.
        async manageStrategy(req, ctx) {
          // feature 133 — a mutation on another user's strategy is denied (AC-2); a brand-new id is
          // owned by the caller and passes.
          assertStrategyOwner(ctx, req.definition?.strategyId);
          // Sentinel id used by the wizard server-error test (AC-13).
          if (req.definition?.strategyId === 'invalid_ref') {
            throw new ConnectError(
              'component ref_name "missing" used in rule but not declared',
              Code.InvalidArgument,
            );
          }
          return req.definition ?? {};
        },
        async getStrategy(req, ctx) {
          assertStrategyOwner(ctx, req.strategyId); // feature 133 — owner-gated read (AC-2)
          return {
            strategyId: req.strategyId,
            displayName: 'Editable Strategy',
            components: [
              {
                refName: 'sma_fast',
                kind: 1,
                indicator: 'SMA',
                formulaId: '',
                params: { period: 10 },
              },
            ],
            entryRule: '{"op":"and","conditions":[]}',
            exitRule: '{"op":"or","conditions":[]}',
            active: true,
            liveEnabled: false,
            // Feature 069: only this id carries a non-default cooldown (edit-prepopulation e2e);
            // every other id leaves cooldownDays unset so the "edit unset strategy" case stays honest.
            ...(req.strategyId === 'strat-cooldown-14' ? { cooldownDays: 14 } : {}),
            // feature 132: this id carries a deny list + signal_eligible (deny-list edit round-trip).
            ...(req.strategyId === 'strat-001'
              ? { deniedSymbols: ['TSLA'], signalEligible: true }
              : {}),
            // Feature 116: only this id carries a non-default exit cooldown (edit-prepopulation e2e);
            // every other id leaves exitCooldownDays unset so the "edit unset strategy" case stays honest.
            ...(req.strategyId === 'strat-exit-cooldown-7' ? { exitCooldownDays: 7 } : {}),
            // Feature 097: this id carries a signal_params symbol universe so the wizard's
            // preserve-on-save regression guard (ANALYSIS-3) has real symbols to protect. The id
            // is underscore-only so it passes the wizard's id validation and Next can advance.
            ...(req.strategyId === 'strat_signal_universe'
              ? { signalParams: { symbols: ['AAPL', 'MSFT'] } }
              : {}),
          };
        },
        // feature 125 (FR-6): per-component indicator series for the Symbol page's overlay panels.
        // AAPL → the canonical fixture (a multi-series MACD component with a warm-up gap + a failed
        // component); any other symbol → no components.
        async getIndicatorSeries(req) {
          if (req.symbol === 'AAPL') {
            return INDICATOR_SERIES_AAPL;
          }
          // feature 342 — whole-chart series palette: 5 series (@AC-2/@AC-3) or 13 (@AC-6).
          if (req.symbol === 'LYFT') {
            const components =
              req.strategyId === 'series_palette_13'
                ? INDICATOR_COMPONENTS_PALETTE_13
                : INDICATOR_COMPONENTS_DIP_BUYER_VOL_STOP;
            return { times: req.times, components };
          }
          return { times: req.times, components: [] };
        },
        // feature 042 — ranked P&L-attribution factors for the P&L Patterns view.
        async queryPnLPatterns(req) {
          return requireLive(req.tradingMode) ? PNL_PATTERNS_RSI_14.live : PNL_PATTERNS_AAPL;
        },
        // feature 029 — per-source signal attribution for the Attribution view.
        async getAttribution(req) {
          return requireLive(req.tradingMode) ? NEWSLETTER_A_ATTRIBUTION.live : SOURCE_ATTRIBUTION;
        },
        async listTemplates() {
          return { templates: [STRATEGY_TEMPLATE_MEANREV] };
        },
        async instantiateTemplate(req, ctx) {
          const tpl = findTemplate([STRATEGY_TEMPLATE_MEANREV], req.templateId);
          return {
            ...tpl.payload,
            strategyId: req.strategyId || tpl.payload.strategyId,
            userId: callerUserId(ctx),
            origin: {
              templateId: tpl.meta.templateId,
              templateVersion: tpl.meta.version,
              latestVersion: tpl.meta.version,
            },
          };
        },
        async manageTemplate(req) {
          return req.template ?? {};
        },
      });

      // feature 224 — template RPCs only; every other IndicatorsService method stays unimplemented
      // (formula specs keep stubbing those via page.route).
      router.service(IndicatorsService, {
        async listTemplates() {
          return { templates: [FORMULA_TEMPLATE_ZSCORE] };
        },
        async instantiateTemplate(req, ctx) {
          findTemplate([FORMULA_TEMPLATE_ZSCORE], req.templateId);
          return { formula: { ...FORMULA_TEMPLATE_INSTANCE, author: callerUserId(ctx) } };
        },
        async manageTemplate(req) {
          return req.template ?? {};
        },
      });

      router.service(IdentityService, identityHandlers);

      router.service(TradingService, {
        async listBrokerAccounts() {
          return { accounts: BROKER_ACCOUNTS };
        },
      });

      router.service(PortfolioService, {
        async listPortfolios() {
          return { portfolios: PORTFOLIOS };
        },
      });
    },
  });

  await new Promise<void>((resolve, reject) => {
    insightsServer = http2.createSecureServer(tlsOptions(), insightsHandler);
    trackSessions(insightsServer);
    insightsServer.on('error', reject);
    insightsServer.listen(INSIGHTS_MOCK_PORT, '127.0.0.1', () => resolve());
  });

  // ── Port 9093 — Config-UI segment ───────────────────────────────────────
  // configValueOverrides holds any SetConfig writes made during a test, keyed by bare key
  // (CONFIG_KEY_FIXTURES keys are unique across this mock's namespaces), seeded lazily from
  // each row's defaultValue — mirroring value_data vs. default_value on the real service's
  // config.config_values table, so listKeys() reflects a save the same way the real service
  // does (the display-never-updates regression this mock exists to catch).
  const configValueOverrides = new Map<string, string>();

  const configUiHandler = connectNodeAdapter({
    routes(router) {
      router.service(ConfigService, {
        async listKeys() {
          return {
            keys: CONFIG_KEY_FIXTURES.map((k) => ({
              ...k,
              currentValue: configValueOverrides.get(k.key) ?? k.defaultValue,
            })),
          };
        },
        async setConfig(req) {
          const written = req.value?.value?.case === 'stringVal' ? req.value.value.value : '';
          configValueOverrides.set(req.key, written);
          // feature 224 — a per-user mcp_client bearer write echoes the scope/secrecy flags that
          // reached the backend in `version`, so a spec can prove what the insights BFF forced.
          if (req.namespace === 'ingest' && req.key.startsWith('mcp_credential.')) {
            const captured = {
              userId: req.userId,
              createKey: req.createKey,
              isSecret: req.value?.isSecret ?? false,
            };
            return {
              version: JSON.stringify(captured),
              updatedAt: { seconds: BigInt(0), nanos: 0 },
            };
          }
          return { version: '1', updatedAt: { seconds: BigInt(0), nanos: 0 } };
        },
        // feature 102 — trader/positions reads platform `trading_state` via traderConfigClient
        // (unified across the CONFIG_ENDPOINT port; see playwright.config.ts). Default: ACTIVE
        // (no platform-wide restriction) so the existing suite's happy-path assertions are
        // unaffected. Overridden per-test via page.route() for the REDUCE_ONLY/HALTED cases
        // (positions-reconciliation.spec.ts).
        // Feature 345 — only ui/oidc.client_secret, and only for the `x-internal-caller: ui` header.
        async getSecret(req, ctx) {
          if (ssoStubState.getConfigFails) {
            throw new ConnectError('config unreachable', Code.Unavailable);
          }
          if (req.namespace !== 'ui' || req.key !== 'oidc.client_secret') {
            return { found: false, value: '' };
          }
          if (ctx.requestHeader.get(HEADER_INTERNAL_CALLER) !== 'ui') {
            throw new ConnectError('caller not allowed', Code.PermissionDenied);
          }
          return ssoStubState.secretFound
            ? { found: true, value: SSO_WEB_CLIENT_SECRET }
            : { found: false, value: '' };
        },
        async getConfig(req) {
          // Every UI GetConfig must carry the deployment's environment (feature 295, AC-9).
          if (req.environment === Environment.UNSPECIFIED) {
            throw new ConnectError('getConfig: environment is required', Code.InvalidArgument);
          }
          // Feature 345 — the SSO namespaces; by default the identity `auth.mode` row is absent.
          if (ssoStubState.getConfigFails) {
            throw new ConnectError('config unreachable', Code.Unavailable);
          }
          const str = (value: string) => ({ value: { case: 'stringVal' as const, value } });
          if (req.namespace === 'identity') {
            const mode = ssoStubState.mode;
            return {
              namespace: 'identity',
              version: '1',
              values: mode === null ? {} : { 'auth.mode': str(mode) },
            };
          }
          if (req.namespace === 'agent') {
            return {
              namespace: 'agent',
              version: '1',
              values: { 'oidc.issuer': str(ssoStubState.agentIssuer) },
            };
          }
          // feature 031 — the /insights performance dashboard reads ui.performance.* one-shot via
          // GetConfig(namespace:'ui'). The map is keyed by the bare sub-key (namespace filtered),
          // matching the real service. Values use the oneof message-init shape (connectNodeAdapter
          // serializes it to Connect-JSON wire).
          if (req.namespace === 'ui') {
            const uiValues: Record<
              string,
              { value: { case: 'floatVal'; value: number } | { case: 'stringVal'; value: string } }
            > = {
              'performance.risk_free_rate_annual': { value: { case: 'floatVal', value: 0.045 } },
              'performance.equity_curve_start_date': {
                value: { case: 'stringVal', value: '2026-01-01' },
              },
              'oidc.issuer': str(ssoStubState.uiIssuer),
              'oidc.client_id': str(ssoStubState.uiClientId),
              'oidc.mcp_client_id': str(ssoStubState.mcpClientIds.claude),
              'oidc.mcp_client_id_readonly': str(ssoStubState.mcpClientIds.claudeReadonly),
              'oidc.mcp_client_id_claude_code': str(ssoStubState.mcpClientIds.claudeCode),
              'oidc.mcp_client_id_claude_code_readonly': str(
                ssoStubState.mcpClientIds.claudeCodeReadonly,
              ),
            };
            return { namespace: 'ui', version: '1', values: uiValues };
          }
          return {
            namespace: 'platform',
            version: '1',
            values: PLATFORM_TRADING_STATE_VALUES.init('ACTIVE'),
          };
        },
      });

      router.service(IdentityService, identityHandlers);

      router.service(IngestService, {
        async listSignalSources(req, ctx) {
          // feature 134 (C-12): fixtures centralized in e2e/fixtures/signalSources.ts.
          // feature 224: the caller's own sources plus system sources; `ownerUserId` selects another
          // owner's sources for an admin only (ignored otherwise, like the real servicer).
          if (req.ownerUserId && callerIsAdmin(ctx)) {
            return { sources: SIGNAL_SOURCES.filter((s) => s.userId === req.ownerUserId) };
          }
          const caller = callerUserId(ctx);
          return {
            sources: SIGNAL_SOURCES.filter(
              (s) => s.userId === caller || s.userId === SYSTEM_SOURCE_OWNER_ID,
            ),
          };
        },
        // Feature 053: the insights backtest "backfill this range" action dials the insights
        // BFF ingestClient, which (in e2e) points at INGEST_ENDPOINT=9093. Return a deterministic
        // job id so the confirmation can be asserted (AC-4).
        async triggerBackfill() {
          return { jobId: 'job-e2e-1', status: 1 /* BACKFILL_STATUS_QUEUED */ };
        },
        // The symbol-page Backtests card polls the job its trigger returned; a successful real job
        // ends COMPLETED. Non-default states are page.route overrides in position-detail.spec.ts.
        async getBackfillStatus(req) {
          return {
            ...backfillJob({ jobId: req.jobId, status: BackfillStatus.COMPLETED }),
            barsProcessed: BigInt(200),
            barsTotal: BigInt(200),
          };
        },
        // feature 125: the Symbol-page Backfill coverage section lists jobs for one symbol. AAPL has
        // one COMPLETED job carrying a covered range (2024-01-01 → 2024-06-01); any other symbol has
        // no ingested coverage.
        async listBackfillJobs(req) {
          if (req.symbol === 'AAPL') {
            return {
              jobs: [
                {
                  // Spread the shared fixture, then override the two int64 fields to bigint (the
                  // Connect-server message-init shape) and add the covered range — the fixture's
                  // string int64s are the page.route/Connect-JSON shape backfills.spec.ts needs.
                  ...backfillJob({
                    jobId: 'job-aapl-1',
                    symbols: ['AAPL'],
                    status: BackfillStatus.COMPLETED,
                  }),
                  barsProcessed: BigInt(500),
                  barsTotal: BigInt(500),
                  range: {
                    start: { seconds: BigInt(1704067200), nanos: 0 }, // 2024-01-01
                    end: { seconds: BigInt(1717200000), nanos: 0 }, // 2024-06-01
                  },
                },
              ],
              page: { nextPageToken: '', totalCount: 1 },
            };
          }
          return { jobs: [], page: { nextPageToken: '', totalCount: 0 } };
        },
        async manageSignalSource(req, ctx) {
          // feature 224 owner semantics: a system source is read-only to everyone; a register is
          // owned by the caller; any other verb needs a source the caller owns (else NOT_FOUND).
          const caller = callerUserId(ctx);
          const slug = req.source?.slug ?? '';
          if (SIGNAL_SOURCES.some((s) => s.slug === slug && s.userId === SYSTEM_SOURCE_OWNER_ID)) {
            throw new ConnectError('system sources are read-only', Code.PermissionDenied);
          }
          const isRegister =
            req.operationEnum === SignalSourceOperation.REGISTER ||
            (req.operationEnum === SignalSourceOperation.UNSPECIFIED &&
              req.operation === 'register');
          if (isRegister) {
            if (!req.source) throw new ConnectError('source is required', Code.InvalidArgument);
            req.source.userId = caller;
            return { source: req.source };
          }
          const owned = SIGNAL_SOURCES.find((s) => s.slug === slug && s.userId === caller);
          if (!owned) throw new ConnectError('signal source not found', Code.NotFound);
          // feature 134: echo the saved reliabilityWeight back so the inline-edit round-trip is
          // observable (the cell re-reads the mutated value after invalidation).
          return {
            source: {
              ...owned,
              reliabilityWeight: req.source?.reliabilityWeight ?? owned.reliabilityWeight,
            },
          };
        },
        async listTemplates() {
          return { templates: [SOURCE_TEMPLATE_NEWSLETTER] };
        },
        async instantiateTemplate(req, ctx) {
          const tpl = findTemplate([SOURCE_TEMPLATE_NEWSLETTER], req.templateId);
          return {
            ...tpl.payload,
            slug: req.slug || tpl.payload.slug,
            userId: callerUserId(ctx),
            hasCredentials: req.credentialsRef !== '',
          };
        },
        async manageTemplate(req) {
          return req.template ?? {};
        },
      });
    },
  });

  await new Promise<void>((resolve, reject) => {
    configUiServer = http2.createSecureServer(tlsOptions(), configUiHandler);
    trackSessions(configUiServer);
    configUiServer.on('error', reject);
    configUiServer.listen(CONFIG_UI_MOCK_PORT, '127.0.0.1', () => resolve());
  });
}

export async function stopMockBackend(): Promise<void> {
  await Promise.all([
    stopServer(traderServer).finally(() => {
      traderServer = null;
    }),
    stopServer(insightsServer).finally(() => {
      insightsServer = null;
    }),
    stopServer(configUiServer).finally(() => {
      configUiServer = null;
    }),
  ]);
  activeSessions.clear();
}
