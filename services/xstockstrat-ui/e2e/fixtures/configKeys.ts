import { create, toJson, type MessageInitShape } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import { Environment } from '@xstockstrat/proto/common/v1/common_pb';
import {
  ConfigKeyMetaSchema,
  ListKeysResponseSchema,
  SetConfigResponseSchema,
} from '@xstockstrat/proto/config/v1/config_pb';

/**
 * Canonical SetConfig payload factory for BFF smoke tests (api-smoke.spec.ts). The `key` is
 * namespace-relative (feature 296); config-ui composes the displayed FQN `<namespace>.<key>`.
 *
 * Shape source: `xstockstrat.config.v1.SetConfigRequest`
 * (packages/proto/config/v1/config.proto:88-100).
 *
 * `value` uses the Connect JSON *wire* shape for a oneof — the alternative's own field name
 * as a direct key (`{ stringVal: '...' }`) — not protobuf-es's `{ case, value }` in-memory
 * accessor shape (that shape is only for constructing messages in TS/JS, e.g. `create()` or
 * a `page.route()` mocked handler return value; see `e2e/mock-backend.ts`'s `getConfig()` for
 * that convention). This fixture is POSTed as a raw JSON string (`api-smoke.spec.ts`'s
 * `callBff`), so it goes through `fromJson` wire decoding — `{ case, value }` isn't a
 * recognized `ConfigValue` field name there, decodes as an empty oneof, and the write silently
 * no-ops despite a 200 response — caught by `api-smoke.spec.ts`'s currentValue regression test.
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */
export function setConfigPayload(overrides: Record<string, unknown> = {}) {
  return {
    namespace: 'platform',
    key: 'log_level',
    value: { stringVal: 'debug' },
    reason: 'Updated via config-ui',
    environment: 1,
    tradingMode: 0,
    ...overrides,
  };
}

/**
 * Canonical ListKeys metadata rows the config-ui mock backend serves. Keys are namespace-relative
 * (feature 296): the rows carry no namespace, so a page renders `<open page namespace>.<key>`.
 *
 * Shape source: `xstockstrat.config.v1.ConfigKeyMeta`
 * (packages/proto/config/v1/config.proto:117-127).
 *
 * `defaultValue` is seed metadata only (CONFIG-2: a SetConfig write never touches it).
 * `e2e/mock-backend.ts`'s ConfigService.listKeys() spreads these and computes each row's
 * `currentValue` from its own `configValueOverrides` map (seeded to `defaultValue`, then
 * whatever the mock's SetConfig handler last wrote) — the same defaultValue/value_data split
 * the real xstockstrat-config service's `config.config_values` table has.
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */
export const CONFIG_KEY_FIXTURES = [
  {
    key: 'log_level',
    description: 'Global log level for all services',
    defaultValue: 'info',
    isSecret: false,
    consumingService: 'all',
    environment: 1,
    tradingMode: 0,
    // feature 219: static (never mutated) so the real-BFF last-updated assertion is race-free.
    updatedAt: timestampFromDate(new Date('2026-09-01T10:00:00Z')),
  },
  {
    key: 'maintenance_mode',
    description: 'Halts all trading operations when true',
    defaultValue: 'false',
    isSecret: false,
    consumingService: 'all',
    environment: 1,
    tradingMode: 0,
  },
  {
    key: 'trading_state',
    description: 'Richer halt state: ACTIVE | REDUCE_ONLY | HALTED',
    defaultValue: 'ACTIVE',
    isSecret: false,
    consumingService: 'xstockstrat-trading',
    environment: 1,
    tradingMode: 1,
  },
  {
    // feature 147: the `secret.*` name prefix is retired — secret-ness is the is_secret flag
    // alone. This is a real encrypted vendor-credential row; the value is redacted to '[secret]'
    // at every read edge and only ciphertext is stored.
    key: 'alpaca.api_key',
    description: 'Alpaca API key (encrypted at rest)',
    defaultValue: '[secret]',
    isSecret: true,
    consumingService: 'xstockstrat-marketdata',
    environment: 1,
  },
  {
    // feature 161: the FLOAT_MAP `analysis.signals.source_weights` key was removed; the config-ui
    // validation surface is now the scalar decay key. valueType 2 == VALUE_TYPE_FLOAT_SCALAR.
    key: 'scoring.signal_decay_half_life_hours',
    description: 'Exponential age-decay half-life in hours; 0 disables. Bounds [0, 8760].',
    defaultValue: '24.0',
    isSecret: false,
    consumingService: 'xstockstrat-analysis',
    environment: 1,
    tradingMode: 0,
    validation: { valueType: 2, minValue: 0.0, maxValue: 8760 },
  },
  {
    // feature 184: opportunity-queue keys seeded (migration 028) + write-bounded. A bounded INT key —
    // the ListKeys hint emits VALUE_TYPE_FLOAT_SCALAR (2) for every bounded key regardless of int/float
    // (config internal/rules/keymeta.go), so valueType is 2, same as the float row. 0 (midnight) is a legitimate
    // lower edge (min inclusive).
    key: 'opportunity.refresh_hour_utc',
    description:
      'Hour (UTC) of the daily opportunity refresh pass. 0 = midnight is legitimate. Bounds [0, 23].',
    defaultValue: '0',
    isSecret: false,
    consumingService: 'xstockstrat-analysis',
    environment: 1,
    tradingMode: 0,
    validation: { valueType: 2, minValue: 0, maxValue: 23 },
  },
  {
    // feature 184: a bounded FLOAT key. 0 reads as the 0.3 default (get_float zero-trap) — read-path fix
    // routed to feature 185; the bound still admits 0 as a valid operator write within [0, 1].
    key: 'opportunity.signal_rank_weight',
    description:
      'Weight of the signal axis in the queue ORDER BY. Bounds [0, 1]. 0 reads as the 0.3 default (get_float).',
    defaultValue: '0.3',
    isSecret: false,
    consumingService: 'xstockstrat-analysis',
    environment: 1,
    tradingMode: 0,
    validation: { valueType: 2, minValue: 0, maxValue: 1 },
  },
  {
    // feature 184: a seeded-but-UNBOUNDED opportunity key — proves a registered key with no documented
    // failure mode surfaces in config-ui with no validation hint (no validation field).
    key: 'opportunity.snooze_default_hours',
    description:
      'Default bounded "snooze until" when a SNOOZE carries no explicit timestamp. Seeded unbounded.',
    defaultValue: '24',
    isSecret: false,
    consumingService: 'xstockstrat-analysis',
    environment: 1,
    tradingMode: 0,
  },
  {
    // feature 338: the seeded provider mode. Owned by e2e/config-ui/notify-commsgun-keys.spec.ts,
    // which saves it — no other spec may write or assert this key's value.
    key: 'fanout.email_provider',
    description:
      'Email provider for alert fanout: auto, commsgun or sendgrid; any other value reads as auto.',
    defaultValue: 'auto',
    isSecret: false,
    consumingService: 'xstockstrat-notify',
    environment: 1,
    tradingMode: 0,
  },
  {
    // feature 338: seeded without a value; set per environment through the secret edit path.
    key: 'commsgun.app_key',
    description: "Commsgun app key of this environment's subscriber app (encrypted at rest)",
    defaultValue: '[secret]',
    isSecret: true,
    consumingService: 'xstockstrat-notify',
    environment: 1,
  },
];

type ConfigKeyMetaInit = MessageInitShape<typeof ConfigKeyMetaSchema>;

/**
 * Connect-JSON response bodies for `page.route` stubs of the config-ui BFF (feature 219). Bodies
 * are generated via protobuf-es `toJson(create(...))` — never hand-written — so enums and
 * Timestamps (RFC3339) are wire-correct.
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */
export function listKeysStubBody(keys: ConfigKeyMetaInit[]): string {
  return JSON.stringify(toJson(ListKeysResponseSchema, create(ListKeysResponseSchema, { keys })));
}

export function setConfigStubBody(): string {
  return JSON.stringify(
    toJson(SetConfigResponseSchema, create(SetConfigResponseSchema, { version: '1' })),
  );
}

/**
 * Scenario rows served by `page.route` ListKeys stubs (feature 219), keyed by key name so specs
 * can pick only the rows a scenario needs. Init shape (protobuf-es message-init).
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */
export const CONFIG_KEY_STUB_ROWS = {
  tradingMaxPositionPct: {
    key: 'risk.max_position_pct',
    description: 'Maximum single-position weight as a fraction of account equity',
    defaultValue: '0.10',
    currentValue: '0.10',
    consumingService: 'xstockstrat-trading',
    environment: Environment.STAGING,
  },
  fmpMetrics: {
    key: 'fmp.metrics',
    description: 'Comma-separated metric tiers to fetch (core, extended)',
    defaultValue: 'core,extended',
    currentValue: 'core,extended',
    consumingService: 'xstockstrat-marketdata',
    environment: Environment.STAGING,
  },
  fmpEnabled: {
    key: 'fmp.enabled',
    description: '',
    defaultValue: 'false',
    currentValue: 'false',
    consumingService: 'xstockstrat-marketdata',
    environment: Environment.STAGING,
  },
  tradingState: {
    key: 'trading_state',
    description: 'Platform-wide trading state',
    defaultValue: 'ACTIVE',
    currentValue: 'ACTIVE',
    consumingService: 'xstockstrat-trading',
    environment: Environment.STAGING,
    updatedAt: timestampFromDate(new Date('2026-09-15T08:30:00Z')),
  },
  example: {
    key: 'example',
    description: 'Example key with no recorded update time',
    defaultValue: 'x',
    currentValue: 'x',
    consumingService: 'all',
    environment: Environment.STAGING,
  },
} satisfies Record<string, ConfigKeyMetaInit>;

/**
 * Platform `GetConfig` values for the trader positions banner (feature 102), keyed by the
 * namespace-relative stored key `trading_state` (feature 296). `init` is the protobuf-es
 * `{ case, value }` message-init shape for a mock-backend / mocked-client handler return value;
 * `wire` is the flattened Connect-JSON oneof shape (`{ stringVal }`) for a `page.route()` body.
 *
 * Shape source: `xstockstrat.config.v1.GetConfigResponse`.
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */
export type PlatformTradingState = 'ACTIVE' | 'REDUCE_ONLY' | 'HALTED';

export const PLATFORM_TRADING_STATE_VALUES = {
  init: (state: PlatformTradingState) => ({
    trading_state: { value: { case: 'stringVal' as const, value: state } },
  }),
  wire: (state: PlatformTradingState) => ({ trading_state: { stringVal: state } }),
};

/**
 * `ui` `GetConfig` values for the symbol page's indicator history depth (feature 341), keyed by the
 * namespace-relative stored key `chart.indicator_history_bars`. `int_val` is `int64`: `init` carries
 * a `bigint` (protobuf-es), `wire` a decimal string (Connect-JSON).
 *
 * Shape source: `xstockstrat.config.v1.GetConfigResponse`.
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */
export const UI_CHART_HISTORY_VALUES = {
  init: (bars: number) => ({
    'chart.indicator_history_bars': { value: { case: 'intVal' as const, value: BigInt(bars) } },
  }),
  wire: (bars: number) => ({ 'chart.indicator_history_bars': { intVal: String(bars) } }),
};
