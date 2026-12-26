import type { GenEnum, GenFile, GenMessage } from "@bufbuild/protobuf/codegenv2";
import type { Timestamp } from "@bufbuild/protobuf/wkt";
import type { Message } from "@bufbuild/protobuf";
/**
 * Describes the file common/v1/common.proto.
 */
export declare const file_common_v1_common: GenFile;
/**
 * Pagination
 *
 * @generated from message xstockstrat.common.v1.PageRequest
 */
export type PageRequest = Message<"xstockstrat.common.v1.PageRequest"> & {
    /**
     * @generated from field: int32 page_size = 1;
     */
    pageSize: number;
    /**
     * @generated from field: string page_token = 2;
     */
    pageToken: string;
};
/**
 * Describes the message xstockstrat.common.v1.PageRequest.
 * Use `create(PageRequestSchema)` to create a new message.
 */
export declare const PageRequestSchema: GenMessage<PageRequest>;
/**
 * @generated from message xstockstrat.common.v1.PageResponse
 */
export type PageResponse = Message<"xstockstrat.common.v1.PageResponse"> & {
    /**
     * @generated from field: string next_page_token = 1;
     */
    nextPageToken: string;
    /**
     * @generated from field: int32 total_count = 2;
     */
    totalCount: number;
};
/**
 * Describes the message xstockstrat.common.v1.PageResponse.
 * Use `create(PageResponseSchema)` to create a new message.
 */
export declare const PageResponseSchema: GenMessage<PageResponse>;
/**
 * Standard error envelope. DEPRECATED: unused — no message or service references it.
 *
 * @generated from message xstockstrat.common.v1.Error
 * @deprecated
 */
export type Error = Message<"xstockstrat.common.v1.Error"> & {
    /**
     * @generated from field: string code = 1;
     */
    code: string;
    /**
     * @generated from field: string message = 2;
     */
    message: string;
    /**
     * @generated from field: map<string, string> details = 3;
     */
    details: {
        [key: string]: string;
    };
};
/**
 * Describes the message xstockstrat.common.v1.Error.
 * Use `create(ErrorSchema)` to create a new message.
 * @deprecated
 */
export declare const ErrorSchema: GenMessage<Error>;
/**
 * Money / decimal representation. DEPRECATED: unused — no message or service references it.
 *
 * @generated from message xstockstrat.common.v1.Decimal
 * @deprecated
 */
export type Decimal = Message<"xstockstrat.common.v1.Decimal"> & {
    /**
     * integer part
     *
     * @generated from field: int64 units = 1;
     */
    units: bigint;
    /**
     * fractional part (0..999_999_999)
     *
     * @generated from field: int32 nanos = 2;
     */
    nanos: number;
    /**
     * ISO 4217
     *
     * @generated from field: string currency = 3;
     */
    currency: string;
};
/**
 * Describes the message xstockstrat.common.v1.Decimal.
 * Use `create(DecimalSchema)` to create a new message.
 * @deprecated
 */
export declare const DecimalSchema: GenMessage<Decimal>;
/**
 * Asset identifier
 *
 * @generated from message xstockstrat.common.v1.Asset
 */
export type Asset = Message<"xstockstrat.common.v1.Asset"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: string exchange = 2;
     */
    exchange: string;
    /**
     * equity, crypto, option
     *
     * @generated from field: string asset_class = 3;
     */
    assetClass: string;
};
/**
 * Describes the message xstockstrat.common.v1.Asset.
 * Use `create(AssetSchema)` to create a new message.
 */
export declare const AssetSchema: GenMessage<Asset>;
/**
 * Time range
 *
 * @generated from message xstockstrat.common.v1.TimeRange
 */
export type TimeRange = Message<"xstockstrat.common.v1.TimeRange"> & {
    /**
     * @generated from field: google.protobuf.Timestamp start = 1;
     */
    start?: Timestamp | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp end = 2;
     */
    end?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.common.v1.TimeRange.
 * Use `create(TimeRangeSchema)` to create a new message.
 */
export declare const TimeRangeSchema: GenMessage<TimeRange>;
/**
 * @generated from message xstockstrat.common.v1.TemplateMeta
 */
export type TemplateMeta = Message<"xstockstrat.common.v1.TemplateMeta"> & {
    /**
     * @generated from field: string template_id = 1;
     */
    templateId: string;
    /**
     * @generated from field: xstockstrat.common.v1.TemplateKind kind = 2;
     */
    kind: TemplateKind;
    /**
     * @generated from field: string name = 3;
     */
    name: string;
    /**
     * @generated from field: string description = 4;
     */
    description: string;
    /**
     * @generated from field: int32 version = 5;
     */
    version: number;
    /**
     * @generated from field: bool retired = 6;
     */
    retired: boolean;
    /**
     * @generated from field: google.protobuf.Timestamp created_at = 7;
     */
    createdAt?: Timestamp | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp updated_at = 8;
     */
    updatedAt?: Timestamp | undefined;
    /**
     * Server-set: true for a platform-seeded (created_by = 'system') template, which ManageTemplate
     * refuses to UPDATE or RETIRE.
     *
     * @generated from field: bool read_only = 9;
     */
    readOnly: boolean;
};
/**
 * Describes the message xstockstrat.common.v1.TemplateMeta.
 * Use `create(TemplateMetaSchema)` to create a new message.
 */
export declare const TemplateMetaSchema: GenMessage<TemplateMeta>;
/**
 * Provenance of an instance; empty template_id = not instantiated from a template.
 *
 * @generated from message xstockstrat.common.v1.TemplateOrigin
 */
export type TemplateOrigin = Message<"xstockstrat.common.v1.TemplateOrigin"> & {
    /**
     * @generated from field: string template_id = 1;
     */
    templateId: string;
    /**
     * @generated from field: int32 template_version = 2;
     */
    templateVersion: number;
    /**
     * the template's current version (0 if retired or missing)
     *
     * @generated from field: int32 latest_version = 3;
     */
    latestVersion: number;
    /**
     * latest_version > template_version
     *
     * @generated from field: bool update_available = 4;
     */
    updateAvailable: boolean;
};
/**
 * Describes the message xstockstrat.common.v1.TemplateOrigin.
 * Use `create(TemplateOriginSchema)` to create a new message.
 */
export declare const TemplateOriginSchema: GenMessage<TemplateOrigin>;
/**
 * Lists non-written symbols only; reason is the source's error text (empty for EMPTY),
 * or for INCOMPLETE the still-missing session ranges.
 *
 * @generated from message xstockstrat.common.v1.BackfillSymbolResult
 */
export type BackfillSymbolResult = Message<"xstockstrat.common.v1.BackfillSymbolResult"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: xstockstrat.common.v1.BackfillSymbolOutcome outcome = 2;
     */
    outcome: BackfillSymbolOutcome;
    /**
     * @generated from field: string reason = 3;
     */
    reason: string;
};
/**
 * Describes the message xstockstrat.common.v1.BackfillSymbolResult.
 * Use `create(BackfillSymbolResultSchema)` to create a new message.
 */
export declare const BackfillSymbolResultSchema: GenMessage<BackfillSymbolResult>;
/**
 * first_unservable_date is YYYY-MM-DD (NYSE session date), never a timestamp.
 *
 * @generated from message xstockstrat.common.v1.DelistedState
 */
export type DelistedState = Message<"xstockstrat.common.v1.DelistedState"> & {
    /**
     * @generated from field: xstockstrat.common.v1.UnservableReason reason = 1;
     */
    reason: UnservableReason;
    /**
     * @generated from field: string first_unservable_date = 2;
     */
    firstUnservableDate: string;
};
/**
 * Describes the message xstockstrat.common.v1.DelistedState.
 * Use `create(DelistedStateSchema)` to create a new message.
 */
export declare const DelistedStateSchema: GenMessage<DelistedState>;
/**
 * TradingMode distinguishes paper (simulated) from live (real-money) order routing.
 * Used by both xstockstrat-trading and xstockstrat-portfolio.
 *
 * @generated from enum xstockstrat.common.v1.TradingMode
 */
export declare enum TradingMode {
    /**
     * @generated from enum value: TRADING_MODE_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: TRADING_MODE_PAPER = 1;
     */
    PAPER = 1,
    /**
     * @generated from enum value: TRADING_MODE_LIVE = 2;
     */
    LIVE = 2
}
/**
 * Describes the enum xstockstrat.common.v1.TradingMode.
 */
export declare const TradingModeSchema: GenEnum<TradingMode>;
/**
 * Environment distinguishes deployment environments; used by xstockstrat-config to scope config
 * values. The platform's two environments are STAGING and PRODUCTION (feature 147). paper/live
 * trading mode is a property of the broker account (feature 390), not of the environment and not a
 * config dimension. ENVIRONMENT_DEV is deprecated in favor of ENVIRONMENT_STAGING but retained for
 * wire compatibility; the config server treats DEV and STAGING as the same 'staging' scope.
 *
 * @generated from enum xstockstrat.common.v1.Environment
 */
export declare enum Environment {
    /**
     * @generated from enum value: ENVIRONMENT_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * deprecated: use ENVIRONMENT_STAGING (feature 147)
     *
     * @generated from enum value: ENVIRONMENT_DEV = 1 [deprecated = true];
     * @deprecated
     */
    DEV = 1,
    /**
     * @generated from enum value: ENVIRONMENT_PRODUCTION = 2;
     */
    PRODUCTION = 2,
    /**
     * @generated from enum value: ENVIRONMENT_STAGING = 3;
     */
    STAGING = 3
}
/**
 * Describes the enum xstockstrat.common.v1.Environment.
 */
export declare const EnvironmentSchema: GenEnum<Environment>;
/**
 * BrokerType identifies the broker for a registered account.
 *
 * @generated from enum xstockstrat.common.v1.BrokerType
 */
export declare enum BrokerType {
    /**
     * @generated from enum value: BROKER_TYPE_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: BROKER_TYPE_ALPACA = 1;
     */
    ALPACA = 1,
    /**
     * @generated from enum value: BROKER_TYPE_IBKR = 2;
     */
    IBKR = 2,
    /**
     * A manually-tracked account with no broker credentials and no broker client
     * (feature 157). Its fills are hand-confirmed via ConfirmOrder; broker pollers skip it.
     *
     * @generated from enum value: BROKER_TYPE_OFFLINE = 3;
     */
    OFFLINE = 3
}
/**
 * Describes the enum xstockstrat.common.v1.BrokerType.
 */
export declare const BrokerTypeSchema: GenEnum<BrokerType>;
/**
 * Timeframe is the canonical OHLCV bar interval, shared by marketdata + analysis + ingest.
 * Replaces the free-text "1d"/"1Day"/"1m" strings that previously mismatched across services.
 *
 * Only TIMEFRAME_1DAY is requestable (feature 143) — GetBars/BackfillBars reject anything
 * else. TIMEFRAME_15MIN/TIMEFRAME_1HOUR are deprecated but retained (not deleted, not
 * renumbered) for wire compatibility with historically-stored 15m/1h rows, mirroring how
 * TIMEFRAME_1MIN/TIMEFRAME_5MIN were already handled when sub-15m intervals stopped being
 * selectable.
 *
 * @generated from enum xstockstrat.common.v1.Timeframe
 */
export declare enum Timeframe {
    /**
     * @generated from enum value: TIMEFRAME_UNSPECIFIED = 0;
     */
    TIMEFRAME_UNSPECIFIED = 0,
    /**
     * deprecated: only 1d is requestable (feature 143)
     *
     * @generated from enum value: TIMEFRAME_15MIN = 5 [deprecated = true];
     * @deprecated
     */
    TIMEFRAME_15MIN = 5,
    /**
     * deprecated: only 1d is requestable (feature 143)
     *
     * @generated from enum value: TIMEFRAME_1HOUR = 3 [deprecated = true];
     * @deprecated
     */
    TIMEFRAME_1HOUR = 3,
    /**
     * @generated from enum value: TIMEFRAME_1DAY = 4;
     */
    TIMEFRAME_1DAY = 4,
    /**
     * deprecated: sub-15m intervals removed from the product
     *
     * @generated from enum value: TIMEFRAME_1MIN = 1 [deprecated = true];
     * @deprecated
     */
    TIMEFRAME_1MIN = 1,
    /**
     * deprecated: sub-15m intervals removed from the product
     *
     * @generated from enum value: TIMEFRAME_5MIN = 2 [deprecated = true];
     * @deprecated
     */
    TIMEFRAME_5MIN = 2
}
/**
 * Describes the enum xstockstrat.common.v1.Timeframe.
 */
export declare const TimeframeSchema: GenEnum<Timeframe>;
/**
 * Sector is the closed GICS-flavored sector set (feature 217). The enum-name text minus the
 * SECTOR_ prefix is the stored marketdata.symbol_classification.sector value.
 *
 * @generated from enum xstockstrat.common.v1.Sector
 */
export declare enum Sector {
    /**
     * @generated from enum value: SECTOR_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: SECTOR_ENERGY = 1;
     */
    ENERGY = 1,
    /**
     * @generated from enum value: SECTOR_MATERIALS = 2;
     */
    MATERIALS = 2,
    /**
     * @generated from enum value: SECTOR_INDUSTRIALS = 3;
     */
    INDUSTRIALS = 3,
    /**
     * @generated from enum value: SECTOR_CONSUMER_DISCRETIONARY = 4;
     */
    CONSUMER_DISCRETIONARY = 4,
    /**
     * @generated from enum value: SECTOR_CONSUMER_STAPLES = 5;
     */
    CONSUMER_STAPLES = 5,
    /**
     * @generated from enum value: SECTOR_HEALTH_CARE = 6;
     */
    HEALTH_CARE = 6,
    /**
     * @generated from enum value: SECTOR_FINANCIALS = 7;
     */
    FINANCIALS = 7,
    /**
     * @generated from enum value: SECTOR_TECHNOLOGY = 8;
     */
    TECHNOLOGY = 8,
    /**
     * @generated from enum value: SECTOR_COMMUNICATION_SERVICES = 9;
     */
    COMMUNICATION_SERVICES = 9,
    /**
     * @generated from enum value: SECTOR_UTILITIES = 10;
     */
    UTILITIES = 10,
    /**
     * @generated from enum value: SECTOR_REAL_ESTATE = 11;
     */
    REAL_ESTATE = 11
}
/**
 * Describes the enum xstockstrat.common.v1.Sector.
 */
export declare const SectorSchema: GenEnum<Sector>;
/**
 * Template catalog (feature 224): admin-curated templates instantiated into private snapshot copies.
 *
 * @generated from enum xstockstrat.common.v1.TemplateKind
 */
export declare enum TemplateKind {
    /**
     * @generated from enum value: TEMPLATE_KIND_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: TEMPLATE_KIND_STRATEGY = 1;
     */
    STRATEGY = 1,
    /**
     * @generated from enum value: TEMPLATE_KIND_FORMULA = 2;
     */
    FORMULA = 2,
    /**
     * @generated from enum value: TEMPLATE_KIND_SIGNAL_SOURCE = 3;
     */
    SIGNAL_SOURCE = 3
}
/**
 * Describes the enum xstockstrat.common.v1.TemplateKind.
 */
export declare const TemplateKindSchema: GenEnum<TemplateKind>;
/**
 * @generated from enum xstockstrat.common.v1.TemplateOperation
 */
export declare enum TemplateOperation {
    /**
     * @generated from enum value: TEMPLATE_OPERATION_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: TEMPLATE_OPERATION_CREATE = 1;
     */
    CREATE = 1,
    /**
     * bumps version by 1
     *
     * @generated from enum value: TEMPLATE_OPERATION_UPDATE = 2;
     */
    UPDATE = 2,
    /**
     * hides from ListTemplates; existing instances are untouched
     *
     * @generated from enum value: TEMPLATE_OPERATION_RETIRE = 3;
     */
    RETIRE = 3
}
/**
 * Describes the enum xstockstrat.common.v1.TemplateOperation.
 */
export declare const TemplateOperationSchema: GenEnum<TemplateOperation>;
/**
 * Why a symbol is unservable (feature 282). Owned by marketdata; callers must never
 * re-derive it from Asset.exchange.
 *
 * @generated from enum xstockstrat.common.v1.UnservableReason
 */
export declare enum UnservableReason {
    /**
     * @generated from enum value: UNSERVABLE_REASON_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: UNSERVABLE_REASON_OTC = 1;
     */
    OTC = 1,
    /**
     * @generated from enum value: UNSERVABLE_REASON_NOT_TRADABLE = 2;
     */
    NOT_TRADABLE = 2
}
/**
 * Describes the enum xstockstrat.common.v1.UnservableReason.
 */
export declare const UnservableReasonSchema: GenEnum<UnservableReason>;
/**
 * @generated from enum xstockstrat.common.v1.BackfillSymbolOutcome
 */
export declare enum BackfillSymbolOutcome {
    /**
     * @generated from enum value: BACKFILL_SYMBOL_OUTCOME_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: BACKFILL_SYMBOL_OUTCOME_EMPTY = 1;
     */
    EMPTY = 1,
    /**
     * @generated from enum value: BACKFILL_SYMBOL_OUTCOME_SKIPPED = 2;
     */
    SKIPPED = 2,
    /**
     * @generated from enum value: BACKFILL_SYMBOL_OUTCOME_FAILED = 3;
     */
    FAILED = 3,
    /**
     * @generated from enum value: BACKFILL_SYMBOL_OUTCOME_INCOMPLETE = 4;
     */
    INCOMPLETE = 4
}
/**
 * Describes the enum xstockstrat.common.v1.BackfillSymbolOutcome.
 */
export declare const BackfillSymbolOutcomeSchema: GenEnum<BackfillSymbolOutcome>;
