import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
export declare const protobufPackage = "xstockstrat.common.v1";
/**
 * TradingMode distinguishes paper (simulated) from live (real-money) order routing.
 * Used by both xstockstrat-trading and xstockstrat-portfolio.
 */
export declare enum TradingMode {
    TRADING_MODE_UNSPECIFIED = "TRADING_MODE_UNSPECIFIED",
    TRADING_MODE_PAPER = "TRADING_MODE_PAPER",
    TRADING_MODE_LIVE = "TRADING_MODE_LIVE",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function tradingModeFromJSON(object: any): TradingMode;
export declare function tradingModeToJSON(object: TradingMode): string;
export declare function tradingModeToNumber(object: TradingMode): number;
/**
 * Environment distinguishes deployment environments; used by xstockstrat-config to scope config
 * values. The platform's two environments are STAGING and PRODUCTION (feature 147). paper/live
 * trading mode is a property of the broker account (feature 390), not of the environment and not a
 * config dimension. ENVIRONMENT_DEV is deprecated in favor of ENVIRONMENT_STAGING but retained for
 * wire compatibility; the config server treats DEV and STAGING as the same 'staging' scope.
 */
export declare enum Environment {
    ENVIRONMENT_UNSPECIFIED = "ENVIRONMENT_UNSPECIFIED",
    /**
     * ENVIRONMENT_DEV - deprecated: use ENVIRONMENT_STAGING (feature 147)
     *
     * @deprecated
     */
    ENVIRONMENT_DEV = "ENVIRONMENT_DEV",
    ENVIRONMENT_PRODUCTION = "ENVIRONMENT_PRODUCTION",
    ENVIRONMENT_STAGING = "ENVIRONMENT_STAGING",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function environmentFromJSON(object: any): Environment;
export declare function environmentToJSON(object: Environment): string;
export declare function environmentToNumber(object: Environment): number;
/** BrokerType identifies the broker for a registered account. */
export declare enum BrokerType {
    BROKER_TYPE_UNSPECIFIED = "BROKER_TYPE_UNSPECIFIED",
    BROKER_TYPE_ALPACA = "BROKER_TYPE_ALPACA",
    BROKER_TYPE_IBKR = "BROKER_TYPE_IBKR",
    /**
     * BROKER_TYPE_OFFLINE - A manually-tracked account with no broker credentials and no broker client
     * (feature 157). Its fills are hand-confirmed via ConfirmOrder; broker pollers skip it.
     */
    BROKER_TYPE_OFFLINE = "BROKER_TYPE_OFFLINE",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function brokerTypeFromJSON(object: any): BrokerType;
export declare function brokerTypeToJSON(object: BrokerType): string;
export declare function brokerTypeToNumber(object: BrokerType): number;
/**
 * Timeframe is the canonical OHLCV bar interval, shared by marketdata + analysis + ingest.
 * Replaces the free-text "1d"/"1Day"/"1m" strings that previously mismatched across services.
 *
 * Only TIMEFRAME_1DAY is requestable (feature 143) — GetBars/BackfillBars reject anything
 * else. TIMEFRAME_15MIN/TIMEFRAME_1HOUR are deprecated but retained (not deleted, not
 * renumbered) for wire compatibility with historically-stored 15m/1h rows, mirroring how
 * TIMEFRAME_1MIN/TIMEFRAME_5MIN were already handled when sub-15m intervals stopped being
 * selectable.
 */
export declare enum Timeframe {
    TIMEFRAME_UNSPECIFIED = "TIMEFRAME_UNSPECIFIED",
    /**
     * TIMEFRAME_15MIN - deprecated: only 1d is requestable (feature 143)
     *
     * @deprecated
     */
    TIMEFRAME_15MIN = "TIMEFRAME_15MIN",
    /**
     * TIMEFRAME_1HOUR - deprecated: only 1d is requestable (feature 143)
     *
     * @deprecated
     */
    TIMEFRAME_1HOUR = "TIMEFRAME_1HOUR",
    TIMEFRAME_1DAY = "TIMEFRAME_1DAY",
    /**
     * TIMEFRAME_1MIN - deprecated: sub-15m intervals removed from the product
     *
     * @deprecated
     */
    TIMEFRAME_1MIN = "TIMEFRAME_1MIN",
    /**
     * TIMEFRAME_5MIN - deprecated: sub-15m intervals removed from the product
     *
     * @deprecated
     */
    TIMEFRAME_5MIN = "TIMEFRAME_5MIN",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function timeframeFromJSON(object: any): Timeframe;
export declare function timeframeToJSON(object: Timeframe): string;
export declare function timeframeToNumber(object: Timeframe): number;
/**
 * Sector is the closed GICS-flavored sector set (feature 217). The enum-name text minus the
 * SECTOR_ prefix is the stored marketdata.symbol_classification.sector value.
 */
export declare enum Sector {
    SECTOR_UNSPECIFIED = "SECTOR_UNSPECIFIED",
    SECTOR_ENERGY = "SECTOR_ENERGY",
    SECTOR_MATERIALS = "SECTOR_MATERIALS",
    SECTOR_INDUSTRIALS = "SECTOR_INDUSTRIALS",
    SECTOR_CONSUMER_DISCRETIONARY = "SECTOR_CONSUMER_DISCRETIONARY",
    SECTOR_CONSUMER_STAPLES = "SECTOR_CONSUMER_STAPLES",
    SECTOR_HEALTH_CARE = "SECTOR_HEALTH_CARE",
    SECTOR_FINANCIALS = "SECTOR_FINANCIALS",
    SECTOR_TECHNOLOGY = "SECTOR_TECHNOLOGY",
    SECTOR_COMMUNICATION_SERVICES = "SECTOR_COMMUNICATION_SERVICES",
    SECTOR_UTILITIES = "SECTOR_UTILITIES",
    SECTOR_REAL_ESTATE = "SECTOR_REAL_ESTATE",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function sectorFromJSON(object: any): Sector;
export declare function sectorToJSON(object: Sector): string;
export declare function sectorToNumber(object: Sector): number;
/** Template catalog (feature 224): admin-curated templates instantiated into private snapshot copies. */
export declare enum TemplateKind {
    TEMPLATE_KIND_UNSPECIFIED = "TEMPLATE_KIND_UNSPECIFIED",
    TEMPLATE_KIND_STRATEGY = "TEMPLATE_KIND_STRATEGY",
    TEMPLATE_KIND_FORMULA = "TEMPLATE_KIND_FORMULA",
    TEMPLATE_KIND_SIGNAL_SOURCE = "TEMPLATE_KIND_SIGNAL_SOURCE",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function templateKindFromJSON(object: any): TemplateKind;
export declare function templateKindToJSON(object: TemplateKind): string;
export declare function templateKindToNumber(object: TemplateKind): number;
export declare enum TemplateOperation {
    TEMPLATE_OPERATION_UNSPECIFIED = "TEMPLATE_OPERATION_UNSPECIFIED",
    TEMPLATE_OPERATION_CREATE = "TEMPLATE_OPERATION_CREATE",
    /** TEMPLATE_OPERATION_UPDATE - bumps version by 1 */
    TEMPLATE_OPERATION_UPDATE = "TEMPLATE_OPERATION_UPDATE",
    /** TEMPLATE_OPERATION_RETIRE - hides from ListTemplates; existing instances are untouched */
    TEMPLATE_OPERATION_RETIRE = "TEMPLATE_OPERATION_RETIRE",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function templateOperationFromJSON(object: any): TemplateOperation;
export declare function templateOperationToJSON(object: TemplateOperation): string;
export declare function templateOperationToNumber(object: TemplateOperation): number;
/**
 * Why a symbol is unservable (feature 282). Owned by marketdata; callers must never
 * re-derive it from Asset.exchange.
 */
export declare enum UnservableReason {
    UNSERVABLE_REASON_UNSPECIFIED = "UNSERVABLE_REASON_UNSPECIFIED",
    UNSERVABLE_REASON_OTC = "UNSERVABLE_REASON_OTC",
    UNSERVABLE_REASON_NOT_TRADABLE = "UNSERVABLE_REASON_NOT_TRADABLE",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function unservableReasonFromJSON(object: any): UnservableReason;
export declare function unservableReasonToJSON(object: UnservableReason): string;
export declare function unservableReasonToNumber(object: UnservableReason): number;
export declare enum BackfillSymbolOutcome {
    BACKFILL_SYMBOL_OUTCOME_UNSPECIFIED = "BACKFILL_SYMBOL_OUTCOME_UNSPECIFIED",
    BACKFILL_SYMBOL_OUTCOME_EMPTY = "BACKFILL_SYMBOL_OUTCOME_EMPTY",
    BACKFILL_SYMBOL_OUTCOME_SKIPPED = "BACKFILL_SYMBOL_OUTCOME_SKIPPED",
    BACKFILL_SYMBOL_OUTCOME_FAILED = "BACKFILL_SYMBOL_OUTCOME_FAILED",
    BACKFILL_SYMBOL_OUTCOME_INCOMPLETE = "BACKFILL_SYMBOL_OUTCOME_INCOMPLETE",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function backfillSymbolOutcomeFromJSON(object: any): BackfillSymbolOutcome;
export declare function backfillSymbolOutcomeToJSON(object: BackfillSymbolOutcome): string;
export declare function backfillSymbolOutcomeToNumber(object: BackfillSymbolOutcome): number;
/** Pagination */
export interface PageRequest {
    pageSize: number;
    pageToken: string;
}
export interface PageResponse {
    nextPageToken: string;
    totalCount: number;
}
/**
 * Standard error envelope. DEPRECATED: unused — no message or service references it.
 *
 * @deprecated
 */
export interface Error {
    code: string;
    message: string;
    details: {
        [key: string]: string;
    };
}
export interface Error_DetailsEntry {
    key: string;
    value: string;
}
/**
 * Money / decimal representation. DEPRECATED: unused — no message or service references it.
 *
 * @deprecated
 */
export interface Decimal {
    /** integer part */
    units: number;
    /** fractional part (0..999_999_999) */
    nanos: number;
    /** ISO 4217 */
    currency: string;
}
/** Asset identifier */
export interface Asset {
    symbol: string;
    exchange: string;
    /** equity, crypto, option */
    assetClass: string;
}
/** Time range */
export interface TimeRange {
    start?: Date | undefined;
    end?: Date | undefined;
}
export interface TemplateMeta {
    templateId: string;
    kind: TemplateKind;
    name: string;
    description: string;
    version: number;
    retired: boolean;
    createdAt?: Date | undefined;
    updatedAt?: Date | undefined;
    /**
     * Server-set: true for a platform-seeded (created_by = 'system') template, which ManageTemplate
     * refuses to UPDATE or RETIRE.
     */
    readOnly: boolean;
}
/** Provenance of an instance; empty template_id = not instantiated from a template. */
export interface TemplateOrigin {
    templateId: string;
    templateVersion: number;
    /** the template's current version (0 if retired or missing) */
    latestVersion: number;
    /** latest_version > template_version */
    updateAvailable: boolean;
}
/**
 * Lists non-written symbols only; reason is the source's error text (empty for EMPTY),
 * or for INCOMPLETE the still-missing session ranges.
 */
export interface BackfillSymbolResult {
    symbol: string;
    outcome: BackfillSymbolOutcome;
    reason: string;
}
/** first_unservable_date is YYYY-MM-DD (NYSE session date), never a timestamp. */
export interface DelistedState {
    reason: UnservableReason;
    firstUnservableDate: string;
}
export declare const PageRequest: MessageFns<PageRequest>;
export declare const PageResponse: MessageFns<PageResponse>;
export declare const Error: MessageFns<Error>;
export declare const Error_DetailsEntry: MessageFns<Error_DetailsEntry>;
export declare const Decimal: MessageFns<Decimal>;
export declare const Asset: MessageFns<Asset>;
export declare const TimeRange: MessageFns<TimeRange>;
export declare const TemplateMeta: MessageFns<TemplateMeta>;
export declare const TemplateOrigin: MessageFns<TemplateOrigin>;
export declare const BackfillSymbolResult: MessageFns<BackfillSymbolResult>;
export declare const DelistedState: MessageFns<DelistedState>;
type Builtin = Date | Function | Uint8Array | string | number | boolean | undefined;
export type DeepPartial<T> = T extends Builtin ? T : T extends globalThis.Array<infer U> ? globalThis.Array<DeepPartial<U>> : T extends ReadonlyArray<infer U> ? ReadonlyArray<DeepPartial<U>> : T extends {} ? {
    [K in keyof T]?: DeepPartial<T[K]>;
} : Partial<T>;
type KeysOfUnion<T> = T extends T ? keyof T : never;
export type Exact<P, I extends P> = P extends Builtin ? P : P & {
    [K in keyof P]: Exact<P[K], I[K]>;
} & {
    [K in Exclude<keyof I, KeysOfUnion<P>>]: never;
};
export interface MessageFns<T> {
    encode(message: T, writer?: BinaryWriter): BinaryWriter;
    decode(input: BinaryReader | Uint8Array, length?: number): T;
    fromJSON(object: any): T;
    toJSON(message: T): unknown;
    create<I extends Exact<DeepPartial<T>, I>>(base?: I): T;
    fromPartial<I extends Exact<DeepPartial<T>, I>>(object: I): T;
}
export {};
