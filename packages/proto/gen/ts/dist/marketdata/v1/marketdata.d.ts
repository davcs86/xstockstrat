import { BinaryReader, BinaryWriter } from "@bufbuild/protobuf/wire";
import { type CallOptions, type ChannelCredentials, Client, type ClientOptions, type ClientReadableStream, type ClientUnaryCall, type handleServerStreamingCall, type handleUnaryCall, type Metadata, type ServiceError, type UntypedServiceImplementation } from "@grpc/grpc-js";
import { Asset, BackfillSymbolResult, DelistedState, PageRequest, PageResponse, Sector, Timeframe, TimeRange, UnservableReason } from "../../common/v1/common";
export declare const protobufPackage = "xstockstrat.marketdata.v1";
export declare enum DelistingAlertState {
    DELISTING_ALERT_STATE_UNSPECIFIED = "DELISTING_ALERT_STATE_UNSPECIFIED",
    DELISTING_ALERT_STATE_PENDING = "DELISTING_ALERT_STATE_PENDING",
    DELISTING_ALERT_STATE_CLAIMED = "DELISTING_ALERT_STATE_CLAIMED",
    DELISTING_ALERT_STATE_REDELIVERY = "DELISTING_ALERT_STATE_REDELIVERY",
    DELISTING_ALERT_STATE_REPORTED = "DELISTING_ALERT_STATE_REPORTED",
    UNRECOGNIZED = "UNRECOGNIZED"
}
export declare function delistingAlertStateFromJSON(object: any): DelistingAlertState;
export declare function delistingAlertStateToJSON(object: DelistingAlertState): string;
export declare function delistingAlertStateToNumber(object: DelistingAlertState): number;
export interface Bar {
    symbol: string;
    time?: Date | undefined;
    open: number;
    high: number;
    low: number;
    close: number;
    volume: number;
    vwap: number;
    tradeCount: number;
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * @deprecated
     */
    timeframe: string;
    /** always "alpaca" for this service */
    source: string;
    timeframeEnum: Timeframe;
}
export interface Quote {
    symbol: string;
    time?: Date | undefined;
    askPrice: number;
    askSize: number;
    bidPrice: number;
    bidSize: number;
    source: string;
    /**
     * Valuation mark, set only by GetLatestQuotes: two-sided mid if ask_price>0 && bid_price>0, else the newest
     * stored 1d close within marketdata.quotes.mark_close_max_age_hours. Unset = no usable mark (or not computed).
     */
    markPrice?: number | undefined;
}
/**
 * Latest-trade price + prior-session daily close (feature 095). last_price/prev_close are explicit
 * presence so absence is distinguishable from a fabricated 0 (AC-11 omit-not-fabricate).
 */
export interface GetLatestPriceRequest {
    symbol: string;
}
export interface LatestPrice {
    symbol: string;
    /** latest trade */
    lastPrice?: number | undefined;
    lastTradeTime?: Date | undefined;
    /** prior session daily close */
    prevClose?: number | undefined;
    /** "alpaca" */
    source: string;
}
export interface StreamBarsRequest {
    symbols: string[];
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * @deprecated
     */
    timeframe: string;
    includePremarket: boolean;
    includeAfterhours: boolean;
    timeframeEnum: Timeframe;
}
export interface StreamQuotesRequest {
    symbols: string[];
}
export interface GetBarsRequest {
    symbol: string;
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * @deprecated
     */
    timeframe: string;
    range?: TimeRange | undefined;
    page?: PageRequest | undefined;
    timeframeEnum: Timeframe;
    /** When set, the read serves stored bars only: it does not mark the symbol warm and makes no vendor request. */
    storedOnly: boolean;
}
export interface GetBarsResponse {
    bars: Bar[];
    page?: PageResponse | undefined;
}
export interface GetLatestQuoteRequest {
    symbol: string;
}
export interface BackfillBarsRequest {
    symbols: string[];
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * @deprecated
     */
    timeframe: string;
    range?: TimeRange | undefined;
    overwriteExisting: boolean;
    timeframeEnum: Timeframe;
    /**
     * When set, the response carries the written bars; refused with INVALID_ARGUMENT unless the
     * range is explicit and at most 7 days.
     */
    returnBars: boolean;
}
export interface BackfillBarsResponse {
    barsWritten: number;
    failedSymbols: string[];
    /** estimated total bars across requested symbols/range (FR-6) */
    expectedBars: number;
    symbolResults: BackfillSymbolResult[];
    /** Set only when the request set return_bars. */
    bars: Bar[];
}
export interface GetDataCoverageRequest {
    symbol: string;
    timeframe: Timeframe;
    /** Optional: restrict the coverage scan to this window. Empty = full history. */
    range?: TimeRange | undefined;
}
export interface CoverageRange {
    start?: Date | undefined;
    end?: Date | undefined;
    barCount: number;
}
export interface GetDataCoverageResponse {
    symbol: string;
    timeframe: Timeframe;
    barsTotal: number;
    /**
     * Covered earliest/latest with total bar count; covered_ranges holds contiguous segments,
     * gaps holds the missing segments within the requested range (if range was supplied).
     */
    earliest?: Date | undefined;
    latest?: Date | undefined;
    coveredRanges: CoverageRange[];
    gaps: TimeRange[];
}
export interface GetLastClosedSessionRequest {
    asOf?: Date | undefined;
}
export interface GetLastClosedSessionResponse {
    /** YYYY-MM-DD, America/New_York */
    sessionDate: string;
    /** 16:00 NY of session_date */
    closedAt?: Date | undefined;
    /** 00:00:00 NY */
    dayStart?: Date | undefined;
    /** 23:59:59 NY */
    dayEnd?: Date | undefined;
}
export interface ListAssetsRequest {
    /** optional: "us_equity", "crypto" */
    assetClass: string;
    tradableOnly: boolean;
}
export interface ListAssetsResponse {
    assets: Asset[];
}
export interface DeleteBackfilledDataRequest {
    /** REQUIRED — server rejects empty (FR-5) */
    symbol: string;
    /** optional; empty = whole symbol */
    range?: TimeRange | undefined;
    /** optional; UNSPECIFIED = all timeframes */
    timeframe: Timeframe;
}
export interface DeleteBackfilledDataResponse {
    rowsDeleted: number;
}
/**
 * Fundamentals (feature 059; provider made switchable by feature 129) — cached fundamental
 * metrics for a symbol, sourced from the active marketdata.fundamentals.provider.
 *
 * The 11 metric fields below have no wire presence (proto3 implicit presence, unchanged —
 * switching them to `optional` was tried and reverted: it changes field cardinality, which
 * `buf breaking` flags and which needs proto-approval-matrix sign-off this fix does not
 * have). Instead, `missing_metrics` (field 18) is a fully-additive list of the canonical
 * snake_case field names (matching `market_cap`, `pe_ratio`, … verbatim) that the active
 * provider did NOT supply for this symbol — a genuinely-missing value is distinguishable
 * from a real `0.0` (e.g. a zero-debt company's `debt_to_equity`, or a non-dividend-payer's
 * `dividend_yield`) by checking membership in this list, not by reading the numeric field.
 * A consumer MUST check `missing_metrics` before treating a `0.0` reading as data; comparing
 * an absent value against a threshold (e.g. a screener `lte` hard filter) must fail closed,
 * not silently pass on the wire-default zero (bug fix).
 */
export interface Fundamentals {
    symbol: string;
    marketCap: number;
    peRatio: number;
    pbRatio: number;
    dividendYield: number;
    eps: number;
    beta: number;
    /** a fraction: net income / shareholders' equity (0.25 = 25%), not percentage points */
    roe: number;
    debtToEquity: number;
    price: number;
    yearHigh: number;
    yearLow: number;
    /** The active provider's open-ended metric set (keys are provider-specific field names) */
    extraMetrics: {
        [key: string]: number;
    };
    asOf?: Date | undefined;
    currency: string;
    /** e.g. "fmp" or "finnhub" — the provider that produced this row */
    source: string;
    /** true when served past TTL under quota exhaustion (FR-4) */
    stale: boolean;
    /** Canonical field names (of the 11 above) the provider did not supply for this symbol. */
    missingMetrics: string[];
}
export interface Fundamentals_ExtraMetricsEntry {
    key: string;
    value: number;
}
export interface GetFundamentalsRequest {
    symbol: string;
}
export interface GetFundamentalsResponse {
    fundamentals?: Fundamentals | undefined;
}
export interface GetFundamentalsMultiRequest {
    symbols: string[];
}
export interface GetFundamentalsMultiResponse {
    fundamentals: Fundamentals[];
}
/**
 * One as-reported fiscal period for a symbol, keyed on when it became public (filed_date).
 * Distinct from the latest-snapshot Fundamentals message: this is a repeated time series and
 * carries the filing dates that make look-ahead-safe backtesting possible.
 */
export interface HistoricalFundamentalsPeriod {
    symbol: string;
    /** e.g. "Q1-2020", "FY2019" */
    fiscalPeriod: string;
    /** "quarterly" | "annual" */
    periodType: string;
    periodEnd?: Date | undefined;
    /** SEC filing date — the point-in-time key */
    filedDate?: Date | undefined;
    /** SEC acceptance timestamp (often post-close) */
    acceptedDate?: Date | undefined;
    /** Reused metric vocabulary (names mirror Fundamentals); pe_ratio/market_cap are PIT price-joined. */
    marketCap: number;
    peRatio: number;
    pbRatio: number;
    dividendYield: number;
    eps: number;
    beta: number;
    /** a fraction: net income / shareholders' equity (0.25 = 25%), not percentage points; a quarterly period uses trailing-twelve-month net income */
    roe: number;
    debtToEquity: number;
    price: number;
    yearHigh: number;
    yearLow: number;
    /** raw XBRL overflow (keys are EDGAR tag names) */
    extraMetrics: {
        [key: string]: number;
    };
    currency: string;
    /** "edgar" (base) or "edgar+fmp" when a ratio was FMP-enriched */
    source: string;
    /** canonical names not sourceable for this period */
    missingMetrics: string[];
}
export interface HistoricalFundamentalsPeriod_ExtraMetricsEntry {
    key: string;
    value: number;
}
export interface GetHistoricalFundamentalsRequest {
    symbol: string;
    /** Only periods with filed_date STRICTLY BEFORE as_of_date are returned (T+1 availability). */
    asOfDate?: Date | undefined;
    /** filter on period_end (inclusive); unset = open */
    rangeStart?: Date | undefined;
    /** filter on period_end (inclusive); unset = open */
    rangeEnd?: Date | undefined;
    /** e.g. ["quarterly","annual"]; empty = both */
    periodTypes: string[];
    /** feature 204 — composite-cursor pagination */
    page?: PageRequest | undefined;
}
export interface GetHistoricalFundamentalsResponse {
    periods: HistoricalFundamentalsPeriod[];
    /** feature 204 */
    pagination?: PageResponse | undefined;
}
export interface BackfillFundamentalsRequest {
    symbols: string[];
    /** period_end window to backfill */
    range?: TimeRange | undefined;
    /** empty = both quarterly + annual */
    periodTypes: string[];
    overwrite: boolean;
}
export interface BackfillFundamentalsResponse {
    periodsWritten: number;
    failedSymbols: string[];
    symbolResults: BackfillSymbolResult[];
}
export interface GetLatestQuotesRequest {
    symbols: string[];
}
export interface GetLatestQuotesResponse {
    quotes: Quote[];
}
export interface BatchGetBarsRequest {
    symbols: string[];
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * @deprecated
     */
    timeframe: string;
    start?: Date | undefined;
    end?: Date | undefined;
    maxBarsPerSymbol: number;
    /** opt-in: a failed/over-budget cold fetch returns the stored subset */
    allowPartial: boolean;
    timeframeEnum: Timeframe;
}
export interface SymbolBars {
    symbol: string;
    bars: Bar[];
}
export interface BatchGetBarsResponse {
    results: SymbolBars[];
}
export interface BatchGetLatestPriceRequest {
    symbols: string[];
}
export interface BatchGetLatestPriceResponse {
    results: LatestPrice[];
}
export interface SymbolSector {
    symbol: string;
    sector: Sector;
}
export interface GetCurrentSectorRequest {
    symbols: string[];
}
export interface GetCurrentSectorResponse {
    /** One entry per requested symbol, in request order; unclassified → SECTOR_UNSPECIFIED. */
    sectors: SymbolSector[];
}
export interface GetSectorAsOfRequest {
    symbol: string;
    asOf?: Date | undefined;
    /** When set, the lookup records no classification demand. */
    storedOnly: boolean;
}
export interface GetSectorAsOfResponse {
    sector: Sector;
}
export interface SectorHistoryRow {
    symbol: string;
    sector: Sector;
    /** inclusive; 1900-01-01T00:00:00Z for epoch-seed rows */
    validFrom?: Date | undefined;
    /** exclusive; unset = open (current) row */
    validTo?: Date | undefined;
    /** "fmp" | "seed" */
    source: string;
}
export interface GetSectorHistoryRequest {
    symbols: string[];
    /** rows intersecting [start, end]; unset start/end = unbounded */
    start?: Date | undefined;
    end?: Date | undefined;
}
export interface GetSectorHistoryResponse {
    rows: SectorHistoryRow[];
}
export interface GetEtfFlagsRequest {
    symbols: string[];
}
export interface EtfFlag {
    symbol: string;
    /** unset = unknown (not yet cached) */
    isEtf?: boolean | undefined;
}
export interface GetEtfFlagsResponse {
    flags: EtfFlag[];
}
export interface GetSymbolServabilityRequest {
    symbols: string[];
}
export interface SymbolServability {
    symbol: string;
    servable: boolean;
    /** UNSPECIFIED when servable */
    reason: UnservableReason;
}
export interface GetSymbolServabilityResponse {
    symbols: SymbolServability[];
    assetSetLoaded: boolean;
}
export interface FlaggedSymbol {
    symbol: string;
    state?: DelistedState | undefined;
    alertState: DelistingAlertState;
    /** false means "do not remove" */
    unservableInCurrentSet: boolean;
}
export interface SyncWatchlistDelistingsRequest {
    symbols: string[];
}
export interface SyncWatchlistDelistingsResponse {
    flagged: FlaggedSymbol[];
}
export interface AckDelistingAlertsRequest {
    symbols: string[];
}
export interface AckDelistingAlertsResponse {
}
export declare const Bar: MessageFns<Bar>;
export declare const Quote: MessageFns<Quote>;
export declare const GetLatestPriceRequest: MessageFns<GetLatestPriceRequest>;
export declare const LatestPrice: MessageFns<LatestPrice>;
export declare const StreamBarsRequest: MessageFns<StreamBarsRequest>;
export declare const StreamQuotesRequest: MessageFns<StreamQuotesRequest>;
export declare const GetBarsRequest: MessageFns<GetBarsRequest>;
export declare const GetBarsResponse: MessageFns<GetBarsResponse>;
export declare const GetLatestQuoteRequest: MessageFns<GetLatestQuoteRequest>;
export declare const BackfillBarsRequest: MessageFns<BackfillBarsRequest>;
export declare const BackfillBarsResponse: MessageFns<BackfillBarsResponse>;
export declare const GetDataCoverageRequest: MessageFns<GetDataCoverageRequest>;
export declare const CoverageRange: MessageFns<CoverageRange>;
export declare const GetDataCoverageResponse: MessageFns<GetDataCoverageResponse>;
export declare const GetLastClosedSessionRequest: MessageFns<GetLastClosedSessionRequest>;
export declare const GetLastClosedSessionResponse: MessageFns<GetLastClosedSessionResponse>;
export declare const ListAssetsRequest: MessageFns<ListAssetsRequest>;
export declare const ListAssetsResponse: MessageFns<ListAssetsResponse>;
export declare const DeleteBackfilledDataRequest: MessageFns<DeleteBackfilledDataRequest>;
export declare const DeleteBackfilledDataResponse: MessageFns<DeleteBackfilledDataResponse>;
export declare const Fundamentals: MessageFns<Fundamentals>;
export declare const Fundamentals_ExtraMetricsEntry: MessageFns<Fundamentals_ExtraMetricsEntry>;
export declare const GetFundamentalsRequest: MessageFns<GetFundamentalsRequest>;
export declare const GetFundamentalsResponse: MessageFns<GetFundamentalsResponse>;
export declare const GetFundamentalsMultiRequest: MessageFns<GetFundamentalsMultiRequest>;
export declare const GetFundamentalsMultiResponse: MessageFns<GetFundamentalsMultiResponse>;
export declare const HistoricalFundamentalsPeriod: MessageFns<HistoricalFundamentalsPeriod>;
export declare const HistoricalFundamentalsPeriod_ExtraMetricsEntry: MessageFns<HistoricalFundamentalsPeriod_ExtraMetricsEntry>;
export declare const GetHistoricalFundamentalsRequest: MessageFns<GetHistoricalFundamentalsRequest>;
export declare const GetHistoricalFundamentalsResponse: MessageFns<GetHistoricalFundamentalsResponse>;
export declare const BackfillFundamentalsRequest: MessageFns<BackfillFundamentalsRequest>;
export declare const BackfillFundamentalsResponse: MessageFns<BackfillFundamentalsResponse>;
export declare const GetLatestQuotesRequest: MessageFns<GetLatestQuotesRequest>;
export declare const GetLatestQuotesResponse: MessageFns<GetLatestQuotesResponse>;
export declare const BatchGetBarsRequest: MessageFns<BatchGetBarsRequest>;
export declare const SymbolBars: MessageFns<SymbolBars>;
export declare const BatchGetBarsResponse: MessageFns<BatchGetBarsResponse>;
export declare const BatchGetLatestPriceRequest: MessageFns<BatchGetLatestPriceRequest>;
export declare const BatchGetLatestPriceResponse: MessageFns<BatchGetLatestPriceResponse>;
export declare const SymbolSector: MessageFns<SymbolSector>;
export declare const GetCurrentSectorRequest: MessageFns<GetCurrentSectorRequest>;
export declare const GetCurrentSectorResponse: MessageFns<GetCurrentSectorResponse>;
export declare const GetSectorAsOfRequest: MessageFns<GetSectorAsOfRequest>;
export declare const GetSectorAsOfResponse: MessageFns<GetSectorAsOfResponse>;
export declare const SectorHistoryRow: MessageFns<SectorHistoryRow>;
export declare const GetSectorHistoryRequest: MessageFns<GetSectorHistoryRequest>;
export declare const GetSectorHistoryResponse: MessageFns<GetSectorHistoryResponse>;
export declare const GetEtfFlagsRequest: MessageFns<GetEtfFlagsRequest>;
export declare const EtfFlag: MessageFns<EtfFlag>;
export declare const GetEtfFlagsResponse: MessageFns<GetEtfFlagsResponse>;
export declare const GetSymbolServabilityRequest: MessageFns<GetSymbolServabilityRequest>;
export declare const SymbolServability: MessageFns<SymbolServability>;
export declare const GetSymbolServabilityResponse: MessageFns<GetSymbolServabilityResponse>;
export declare const FlaggedSymbol: MessageFns<FlaggedSymbol>;
export declare const SyncWatchlistDelistingsRequest: MessageFns<SyncWatchlistDelistingsRequest>;
export declare const SyncWatchlistDelistingsResponse: MessageFns<SyncWatchlistDelistingsResponse>;
export declare const AckDelistingAlertsRequest: MessageFns<AckDelistingAlertsRequest>;
export declare const AckDelistingAlertsResponse: MessageFns<AckDelistingAlertsResponse>;
/**
 * MarketDataService — sole Alpaca integration point.
 * Stores OHLCV and quote data in TimescaleDB hypertables.
 */
export type MarketDataServiceService = typeof MarketDataServiceService;
export declare const MarketDataServiceService: {
    /** Stream live bar data for symbols */
    readonly streamBars: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/StreamBars";
        readonly requestStream: false;
        readonly responseStream: true;
        readonly requestSerialize: (value: StreamBarsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => StreamBarsRequest;
        readonly responseSerialize: (value: Bar) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Bar;
    };
    /** Stream live quotes */
    readonly streamQuotes: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/StreamQuotes";
        readonly requestStream: false;
        readonly responseStream: true;
        readonly requestSerialize: (value: StreamQuotesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => StreamQuotesRequest;
        readonly responseSerialize: (value: Quote) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Quote;
    };
    /** Historical OHLCV query */
    readonly getBars: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetBars";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetBarsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetBarsRequest;
        readonly responseSerialize: (value: GetBarsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetBarsResponse;
    };
    /** Latest quote snapshot */
    readonly getLatestQuote: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetLatestQuote";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetLatestQuoteRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetLatestQuoteRequest;
        readonly responseSerialize: (value: Quote) => Buffer;
        readonly responseDeserialize: (value: Buffer) => Quote;
    };
    /** Latest trade price + prior-session daily close for the Decide surface (feature 095). */
    readonly getLatestPrice: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetLatestPrice";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetLatestPriceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetLatestPriceRequest;
        readonly responseSerialize: (value: LatestPrice) => Buffer;
        readonly responseDeserialize: (value: Buffer) => LatestPrice;
    };
    /** Trigger historical backfill (used by xstockstrat-ingest) */
    readonly backfillBars: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/BackfillBars";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: BackfillBarsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => BackfillBarsRequest;
        readonly responseSerialize: (value: BackfillBarsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => BackfillBarsResponse;
    };
    /** Report stored OHLCV coverage (earliest/latest/count + gaps) for a symbol+timeframe */
    readonly getDataCoverage: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetDataCoverage";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetDataCoverageRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetDataCoverageRequest;
        readonly responseSerialize: (value: GetDataCoverageResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetDataCoverageResponse;
    };
    /** The last closed NYSE regular session at as_of (feature 368); early closes are not modelled. */
    readonly getLastClosedSession: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetLastClosedSession";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetLastClosedSessionRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetLastClosedSessionRequest;
        readonly responseSerialize: (value: GetLastClosedSessionResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetLastClosedSessionResponse;
    };
    /** Scoped delete of backfilled OHLCV bars (admin-only, symbol-bounded — FR-5) */
    readonly deleteBackfilledData: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/DeleteBackfilledData";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: DeleteBackfilledDataRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => DeleteBackfilledDataRequest;
        readonly responseSerialize: (value: DeleteBackfilledDataResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => DeleteBackfilledDataResponse;
    };
    /** Get available symbols */
    readonly listAssets: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/ListAssets";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: ListAssetsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => ListAssetsRequest;
        readonly responseSerialize: (value: ListAssetsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => ListAssetsResponse;
    };
    /** Cached fundamental metrics for one symbol (FMP-backed, read-through DB cache) */
    readonly getFundamentals: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetFundamentals";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetFundamentalsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetFundamentalsRequest;
        readonly responseSerialize: (value: GetFundamentalsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetFundamentalsResponse;
    };
    /** Batched fundamentals for a watchlist scan (core metrics via one FMP quote call) */
    readonly getFundamentalsMulti: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetFundamentalsMulti";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetFundamentalsMultiRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetFundamentalsMultiRequest;
        readonly responseSerialize: (value: GetFundamentalsMultiResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetFundamentalsMultiResponse;
    };
    /**
     * Batched latest quotes — partial by design: a symbol with no quote is omitted from the
     * response (null-not-zero), never returned as a fabricated zero-price Quote.
     */
    readonly getLatestQuotes: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetLatestQuotes";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetLatestQuotesRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetLatestQuotesRequest;
        readonly responseSerialize: (value: GetLatestQuotesResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetLatestQuotesResponse;
    };
    /** Batched historical bars for multiple symbols in a single round-trip (feature 183). */
    readonly batchGetBars: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/BatchGetBars";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: BatchGetBarsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => BatchGetBarsRequest;
        readonly responseSerialize: (value: BatchGetBarsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => BatchGetBarsResponse;
    };
    /** Batched latest price for multiple symbols in a single round-trip (feature 183). */
    readonly batchGetLatestPrice: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/BatchGetLatestPrice";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: BatchGetLatestPriceRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => BatchGetLatestPriceRequest;
        readonly responseSerialize: (value: BatchGetLatestPriceResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => BatchGetLatestPriceResponse;
    };
    /**
     * Point-in-time historical fundamentals read (feature 198): returns only periods whose
     * filed_date < as_of_date (T+1 availability), for look-ahead-safe backtesting.
     */
    readonly getHistoricalFundamentals: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetHistoricalFundamentals";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetHistoricalFundamentalsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetHistoricalFundamentalsRequest;
        readonly responseSerialize: (value: GetHistoricalFundamentalsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetHistoricalFundamentalsResponse;
    };
    /**
     * Worker RPC driven by ingest.TriggerBackfill(data_kind=FUNDAMENTALS) (feature 198): fetches
     * as-reported statements from SEC EDGAR + a point-in-time price-join and persists them.
     */
    readonly backfillFundamentals: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/BackfillFundamentals";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: BackfillFundamentalsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => BackfillFundamentalsRequest;
        readonly responseSerialize: (value: BackfillFundamentalsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => BackfillFundamentalsResponse;
    };
    /**
     * Sector classification reads (feature 217). Served only from the local Type-2 SCD store —
     * never call FMP on the read path; an unclassified symbol returns SECTOR_UNSPECIFIED, not an error.
     */
    readonly getCurrentSector: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetCurrentSector";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetCurrentSectorRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetCurrentSectorRequest;
        readonly responseSerialize: (value: GetCurrentSectorResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetCurrentSectorResponse;
    };
    readonly getSectorAsOf: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetSectorAsOf";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetSectorAsOfRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetSectorAsOfRequest;
        readonly responseSerialize: (value: GetSectorAsOfResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetSectorAsOfResponse;
    };
    readonly getSectorHistory: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetSectorHistory";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetSectorHistoryRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetSectorHistoryRequest;
        readonly responseSerialize: (value: GetSectorHistoryResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetSectorHistoryResponse;
    };
    /**
     * feature 215 — cache-only ETF label read: never calls FMP on the request path; an unknown
     * symbol returns is_etf unset.
     */
    readonly getEtfFlags: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetEtfFlags";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetEtfFlagsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetEtfFlagsRequest;
        readonly responseSerialize: (value: GetEtfFlagsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetEtfFlagsResponse;
    };
    /**
     * feature 282 — reads the in-memory asset set only, never calls Alpaca on the request path.
     * >1000 symbols is InvalidArgument; an unloaded set answers asset_set_loaded=false, all servable.
     */
    readonly getSymbolServability: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/GetSymbolServability";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: GetSymbolServabilityRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => GetSymbolServabilityRequest;
        readonly responseSerialize: (value: GetSymbolServabilityResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => GetSymbolServabilityResponse;
    };
    /** internal: xstockstrat-portfolio only */
    readonly syncWatchlistDelistings: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/SyncWatchlistDelistings";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: SyncWatchlistDelistingsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => SyncWatchlistDelistingsRequest;
        readonly responseSerialize: (value: SyncWatchlistDelistingsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => SyncWatchlistDelistingsResponse;
    };
    /** internal: xstockstrat-portfolio only */
    readonly ackDelistingAlerts: {
        readonly path: "/xstockstrat.marketdata.v1.MarketDataService/AckDelistingAlerts";
        readonly requestStream: false;
        readonly responseStream: false;
        readonly requestSerialize: (value: AckDelistingAlertsRequest) => Buffer;
        readonly requestDeserialize: (value: Buffer) => AckDelistingAlertsRequest;
        readonly responseSerialize: (value: AckDelistingAlertsResponse) => Buffer;
        readonly responseDeserialize: (value: Buffer) => AckDelistingAlertsResponse;
    };
};
export interface MarketDataServiceServer extends UntypedServiceImplementation {
    /** Stream live bar data for symbols */
    streamBars: handleServerStreamingCall<StreamBarsRequest, Bar>;
    /** Stream live quotes */
    streamQuotes: handleServerStreamingCall<StreamQuotesRequest, Quote>;
    /** Historical OHLCV query */
    getBars: handleUnaryCall<GetBarsRequest, GetBarsResponse>;
    /** Latest quote snapshot */
    getLatestQuote: handleUnaryCall<GetLatestQuoteRequest, Quote>;
    /** Latest trade price + prior-session daily close for the Decide surface (feature 095). */
    getLatestPrice: handleUnaryCall<GetLatestPriceRequest, LatestPrice>;
    /** Trigger historical backfill (used by xstockstrat-ingest) */
    backfillBars: handleUnaryCall<BackfillBarsRequest, BackfillBarsResponse>;
    /** Report stored OHLCV coverage (earliest/latest/count + gaps) for a symbol+timeframe */
    getDataCoverage: handleUnaryCall<GetDataCoverageRequest, GetDataCoverageResponse>;
    /** The last closed NYSE regular session at as_of (feature 368); early closes are not modelled. */
    getLastClosedSession: handleUnaryCall<GetLastClosedSessionRequest, GetLastClosedSessionResponse>;
    /** Scoped delete of backfilled OHLCV bars (admin-only, symbol-bounded — FR-5) */
    deleteBackfilledData: handleUnaryCall<DeleteBackfilledDataRequest, DeleteBackfilledDataResponse>;
    /** Get available symbols */
    listAssets: handleUnaryCall<ListAssetsRequest, ListAssetsResponse>;
    /** Cached fundamental metrics for one symbol (FMP-backed, read-through DB cache) */
    getFundamentals: handleUnaryCall<GetFundamentalsRequest, GetFundamentalsResponse>;
    /** Batched fundamentals for a watchlist scan (core metrics via one FMP quote call) */
    getFundamentalsMulti: handleUnaryCall<GetFundamentalsMultiRequest, GetFundamentalsMultiResponse>;
    /**
     * Batched latest quotes — partial by design: a symbol with no quote is omitted from the
     * response (null-not-zero), never returned as a fabricated zero-price Quote.
     */
    getLatestQuotes: handleUnaryCall<GetLatestQuotesRequest, GetLatestQuotesResponse>;
    /** Batched historical bars for multiple symbols in a single round-trip (feature 183). */
    batchGetBars: handleUnaryCall<BatchGetBarsRequest, BatchGetBarsResponse>;
    /** Batched latest price for multiple symbols in a single round-trip (feature 183). */
    batchGetLatestPrice: handleUnaryCall<BatchGetLatestPriceRequest, BatchGetLatestPriceResponse>;
    /**
     * Point-in-time historical fundamentals read (feature 198): returns only periods whose
     * filed_date < as_of_date (T+1 availability), for look-ahead-safe backtesting.
     */
    getHistoricalFundamentals: handleUnaryCall<GetHistoricalFundamentalsRequest, GetHistoricalFundamentalsResponse>;
    /**
     * Worker RPC driven by ingest.TriggerBackfill(data_kind=FUNDAMENTALS) (feature 198): fetches
     * as-reported statements from SEC EDGAR + a point-in-time price-join and persists them.
     */
    backfillFundamentals: handleUnaryCall<BackfillFundamentalsRequest, BackfillFundamentalsResponse>;
    /**
     * Sector classification reads (feature 217). Served only from the local Type-2 SCD store —
     * never call FMP on the read path; an unclassified symbol returns SECTOR_UNSPECIFIED, not an error.
     */
    getCurrentSector: handleUnaryCall<GetCurrentSectorRequest, GetCurrentSectorResponse>;
    getSectorAsOf: handleUnaryCall<GetSectorAsOfRequest, GetSectorAsOfResponse>;
    getSectorHistory: handleUnaryCall<GetSectorHistoryRequest, GetSectorHistoryResponse>;
    /**
     * feature 215 — cache-only ETF label read: never calls FMP on the request path; an unknown
     * symbol returns is_etf unset.
     */
    getEtfFlags: handleUnaryCall<GetEtfFlagsRequest, GetEtfFlagsResponse>;
    /**
     * feature 282 — reads the in-memory asset set only, never calls Alpaca on the request path.
     * >1000 symbols is InvalidArgument; an unloaded set answers asset_set_loaded=false, all servable.
     */
    getSymbolServability: handleUnaryCall<GetSymbolServabilityRequest, GetSymbolServabilityResponse>;
    /** internal: xstockstrat-portfolio only */
    syncWatchlistDelistings: handleUnaryCall<SyncWatchlistDelistingsRequest, SyncWatchlistDelistingsResponse>;
    /** internal: xstockstrat-portfolio only */
    ackDelistingAlerts: handleUnaryCall<AckDelistingAlertsRequest, AckDelistingAlertsResponse>;
}
export interface MarketDataServiceClient extends Client {
    /** Stream live bar data for symbols */
    streamBars(request: StreamBarsRequest, options?: Partial<CallOptions>): ClientReadableStream<Bar>;
    streamBars(request: StreamBarsRequest, metadata?: Metadata, options?: Partial<CallOptions>): ClientReadableStream<Bar>;
    /** Stream live quotes */
    streamQuotes(request: StreamQuotesRequest, options?: Partial<CallOptions>): ClientReadableStream<Quote>;
    streamQuotes(request: StreamQuotesRequest, metadata?: Metadata, options?: Partial<CallOptions>): ClientReadableStream<Quote>;
    /** Historical OHLCV query */
    getBars(request: GetBarsRequest, callback: (error: ServiceError | null, response: GetBarsResponse) => void): ClientUnaryCall;
    getBars(request: GetBarsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetBarsResponse) => void): ClientUnaryCall;
    getBars(request: GetBarsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetBarsResponse) => void): ClientUnaryCall;
    /** Latest quote snapshot */
    getLatestQuote(request: GetLatestQuoteRequest, callback: (error: ServiceError | null, response: Quote) => void): ClientUnaryCall;
    getLatestQuote(request: GetLatestQuoteRequest, metadata: Metadata, callback: (error: ServiceError | null, response: Quote) => void): ClientUnaryCall;
    getLatestQuote(request: GetLatestQuoteRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: Quote) => void): ClientUnaryCall;
    /** Latest trade price + prior-session daily close for the Decide surface (feature 095). */
    getLatestPrice(request: GetLatestPriceRequest, callback: (error: ServiceError | null, response: LatestPrice) => void): ClientUnaryCall;
    getLatestPrice(request: GetLatestPriceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: LatestPrice) => void): ClientUnaryCall;
    getLatestPrice(request: GetLatestPriceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: LatestPrice) => void): ClientUnaryCall;
    /** Trigger historical backfill (used by xstockstrat-ingest) */
    backfillBars(request: BackfillBarsRequest, callback: (error: ServiceError | null, response: BackfillBarsResponse) => void): ClientUnaryCall;
    backfillBars(request: BackfillBarsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: BackfillBarsResponse) => void): ClientUnaryCall;
    backfillBars(request: BackfillBarsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: BackfillBarsResponse) => void): ClientUnaryCall;
    /** Report stored OHLCV coverage (earliest/latest/count + gaps) for a symbol+timeframe */
    getDataCoverage(request: GetDataCoverageRequest, callback: (error: ServiceError | null, response: GetDataCoverageResponse) => void): ClientUnaryCall;
    getDataCoverage(request: GetDataCoverageRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetDataCoverageResponse) => void): ClientUnaryCall;
    getDataCoverage(request: GetDataCoverageRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetDataCoverageResponse) => void): ClientUnaryCall;
    /** The last closed NYSE regular session at as_of (feature 368); early closes are not modelled. */
    getLastClosedSession(request: GetLastClosedSessionRequest, callback: (error: ServiceError | null, response: GetLastClosedSessionResponse) => void): ClientUnaryCall;
    getLastClosedSession(request: GetLastClosedSessionRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetLastClosedSessionResponse) => void): ClientUnaryCall;
    getLastClosedSession(request: GetLastClosedSessionRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetLastClosedSessionResponse) => void): ClientUnaryCall;
    /** Scoped delete of backfilled OHLCV bars (admin-only, symbol-bounded — FR-5) */
    deleteBackfilledData(request: DeleteBackfilledDataRequest, callback: (error: ServiceError | null, response: DeleteBackfilledDataResponse) => void): ClientUnaryCall;
    deleteBackfilledData(request: DeleteBackfilledDataRequest, metadata: Metadata, callback: (error: ServiceError | null, response: DeleteBackfilledDataResponse) => void): ClientUnaryCall;
    deleteBackfilledData(request: DeleteBackfilledDataRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: DeleteBackfilledDataResponse) => void): ClientUnaryCall;
    /** Get available symbols */
    listAssets(request: ListAssetsRequest, callback: (error: ServiceError | null, response: ListAssetsResponse) => void): ClientUnaryCall;
    listAssets(request: ListAssetsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: ListAssetsResponse) => void): ClientUnaryCall;
    listAssets(request: ListAssetsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: ListAssetsResponse) => void): ClientUnaryCall;
    /** Cached fundamental metrics for one symbol (FMP-backed, read-through DB cache) */
    getFundamentals(request: GetFundamentalsRequest, callback: (error: ServiceError | null, response: GetFundamentalsResponse) => void): ClientUnaryCall;
    getFundamentals(request: GetFundamentalsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetFundamentalsResponse) => void): ClientUnaryCall;
    getFundamentals(request: GetFundamentalsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetFundamentalsResponse) => void): ClientUnaryCall;
    /** Batched fundamentals for a watchlist scan (core metrics via one FMP quote call) */
    getFundamentalsMulti(request: GetFundamentalsMultiRequest, callback: (error: ServiceError | null, response: GetFundamentalsMultiResponse) => void): ClientUnaryCall;
    getFundamentalsMulti(request: GetFundamentalsMultiRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetFundamentalsMultiResponse) => void): ClientUnaryCall;
    getFundamentalsMulti(request: GetFundamentalsMultiRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetFundamentalsMultiResponse) => void): ClientUnaryCall;
    /**
     * Batched latest quotes — partial by design: a symbol with no quote is omitted from the
     * response (null-not-zero), never returned as a fabricated zero-price Quote.
     */
    getLatestQuotes(request: GetLatestQuotesRequest, callback: (error: ServiceError | null, response: GetLatestQuotesResponse) => void): ClientUnaryCall;
    getLatestQuotes(request: GetLatestQuotesRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetLatestQuotesResponse) => void): ClientUnaryCall;
    getLatestQuotes(request: GetLatestQuotesRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetLatestQuotesResponse) => void): ClientUnaryCall;
    /** Batched historical bars for multiple symbols in a single round-trip (feature 183). */
    batchGetBars(request: BatchGetBarsRequest, callback: (error: ServiceError | null, response: BatchGetBarsResponse) => void): ClientUnaryCall;
    batchGetBars(request: BatchGetBarsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: BatchGetBarsResponse) => void): ClientUnaryCall;
    batchGetBars(request: BatchGetBarsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: BatchGetBarsResponse) => void): ClientUnaryCall;
    /** Batched latest price for multiple symbols in a single round-trip (feature 183). */
    batchGetLatestPrice(request: BatchGetLatestPriceRequest, callback: (error: ServiceError | null, response: BatchGetLatestPriceResponse) => void): ClientUnaryCall;
    batchGetLatestPrice(request: BatchGetLatestPriceRequest, metadata: Metadata, callback: (error: ServiceError | null, response: BatchGetLatestPriceResponse) => void): ClientUnaryCall;
    batchGetLatestPrice(request: BatchGetLatestPriceRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: BatchGetLatestPriceResponse) => void): ClientUnaryCall;
    /**
     * Point-in-time historical fundamentals read (feature 198): returns only periods whose
     * filed_date < as_of_date (T+1 availability), for look-ahead-safe backtesting.
     */
    getHistoricalFundamentals(request: GetHistoricalFundamentalsRequest, callback: (error: ServiceError | null, response: GetHistoricalFundamentalsResponse) => void): ClientUnaryCall;
    getHistoricalFundamentals(request: GetHistoricalFundamentalsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetHistoricalFundamentalsResponse) => void): ClientUnaryCall;
    getHistoricalFundamentals(request: GetHistoricalFundamentalsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetHistoricalFundamentalsResponse) => void): ClientUnaryCall;
    /**
     * Worker RPC driven by ingest.TriggerBackfill(data_kind=FUNDAMENTALS) (feature 198): fetches
     * as-reported statements from SEC EDGAR + a point-in-time price-join and persists them.
     */
    backfillFundamentals(request: BackfillFundamentalsRequest, callback: (error: ServiceError | null, response: BackfillFundamentalsResponse) => void): ClientUnaryCall;
    backfillFundamentals(request: BackfillFundamentalsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: BackfillFundamentalsResponse) => void): ClientUnaryCall;
    backfillFundamentals(request: BackfillFundamentalsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: BackfillFundamentalsResponse) => void): ClientUnaryCall;
    /**
     * Sector classification reads (feature 217). Served only from the local Type-2 SCD store —
     * never call FMP on the read path; an unclassified symbol returns SECTOR_UNSPECIFIED, not an error.
     */
    getCurrentSector(request: GetCurrentSectorRequest, callback: (error: ServiceError | null, response: GetCurrentSectorResponse) => void): ClientUnaryCall;
    getCurrentSector(request: GetCurrentSectorRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetCurrentSectorResponse) => void): ClientUnaryCall;
    getCurrentSector(request: GetCurrentSectorRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetCurrentSectorResponse) => void): ClientUnaryCall;
    getSectorAsOf(request: GetSectorAsOfRequest, callback: (error: ServiceError | null, response: GetSectorAsOfResponse) => void): ClientUnaryCall;
    getSectorAsOf(request: GetSectorAsOfRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetSectorAsOfResponse) => void): ClientUnaryCall;
    getSectorAsOf(request: GetSectorAsOfRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetSectorAsOfResponse) => void): ClientUnaryCall;
    getSectorHistory(request: GetSectorHistoryRequest, callback: (error: ServiceError | null, response: GetSectorHistoryResponse) => void): ClientUnaryCall;
    getSectorHistory(request: GetSectorHistoryRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetSectorHistoryResponse) => void): ClientUnaryCall;
    getSectorHistory(request: GetSectorHistoryRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetSectorHistoryResponse) => void): ClientUnaryCall;
    /**
     * feature 215 — cache-only ETF label read: never calls FMP on the request path; an unknown
     * symbol returns is_etf unset.
     */
    getEtfFlags(request: GetEtfFlagsRequest, callback: (error: ServiceError | null, response: GetEtfFlagsResponse) => void): ClientUnaryCall;
    getEtfFlags(request: GetEtfFlagsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetEtfFlagsResponse) => void): ClientUnaryCall;
    getEtfFlags(request: GetEtfFlagsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetEtfFlagsResponse) => void): ClientUnaryCall;
    /**
     * feature 282 — reads the in-memory asset set only, never calls Alpaca on the request path.
     * >1000 symbols is InvalidArgument; an unloaded set answers asset_set_loaded=false, all servable.
     */
    getSymbolServability(request: GetSymbolServabilityRequest, callback: (error: ServiceError | null, response: GetSymbolServabilityResponse) => void): ClientUnaryCall;
    getSymbolServability(request: GetSymbolServabilityRequest, metadata: Metadata, callback: (error: ServiceError | null, response: GetSymbolServabilityResponse) => void): ClientUnaryCall;
    getSymbolServability(request: GetSymbolServabilityRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: GetSymbolServabilityResponse) => void): ClientUnaryCall;
    /** internal: xstockstrat-portfolio only */
    syncWatchlistDelistings(request: SyncWatchlistDelistingsRequest, callback: (error: ServiceError | null, response: SyncWatchlistDelistingsResponse) => void): ClientUnaryCall;
    syncWatchlistDelistings(request: SyncWatchlistDelistingsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: SyncWatchlistDelistingsResponse) => void): ClientUnaryCall;
    syncWatchlistDelistings(request: SyncWatchlistDelistingsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: SyncWatchlistDelistingsResponse) => void): ClientUnaryCall;
    /** internal: xstockstrat-portfolio only */
    ackDelistingAlerts(request: AckDelistingAlertsRequest, callback: (error: ServiceError | null, response: AckDelistingAlertsResponse) => void): ClientUnaryCall;
    ackDelistingAlerts(request: AckDelistingAlertsRequest, metadata: Metadata, callback: (error: ServiceError | null, response: AckDelistingAlertsResponse) => void): ClientUnaryCall;
    ackDelistingAlerts(request: AckDelistingAlertsRequest, metadata: Metadata, options: Partial<CallOptions>, callback: (error: ServiceError | null, response: AckDelistingAlertsResponse) => void): ClientUnaryCall;
}
export declare const MarketDataServiceClient: {
    new (address: string, credentials: ChannelCredentials, options?: Partial<ClientOptions>): MarketDataServiceClient;
    service: typeof MarketDataServiceService;
    serviceName: string;
};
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
