import type { GenEnum, GenFile, GenMessage, GenService } from "@bufbuild/protobuf/codegenv2";
import type { Timestamp } from "@bufbuild/protobuf/wkt";
import type { Asset, BackfillSymbolResult, DelistedState, PageRequest, PageResponse, Sector, Timeframe, TimeRange, UnservableReason } from "../../common/v1/common_pb";
import type { Message } from "@bufbuild/protobuf";
/**
 * Describes the file marketdata/v1/marketdata.proto.
 */
export declare const file_marketdata_v1_marketdata: GenFile;
/**
 * @generated from message xstockstrat.marketdata.v1.Bar
 */
export type Bar = Message<"xstockstrat.marketdata.v1.Bar"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: google.protobuf.Timestamp time = 2;
     */
    time?: Timestamp | undefined;
    /**
     * @generated from field: double open = 3;
     */
    open: number;
    /**
     * @generated from field: double high = 4;
     */
    high: number;
    /**
     * @generated from field: double low = 5;
     */
    low: number;
    /**
     * @generated from field: double close = 6;
     */
    close: number;
    /**
     * @generated from field: int64 volume = 7;
     */
    volume: bigint;
    /**
     * @generated from field: double vwap = 8;
     */
    vwap: number;
    /**
     * @generated from field: int32 trade_count = 9;
     */
    tradeCount: number;
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * "15m", "1h", "1d"
     *
     * @generated from field: string timeframe = 10 [deprecated = true];
     * @deprecated
     */
    timeframe: string;
    /**
     * always "alpaca" for this service
     *
     * @generated from field: string source = 11;
     */
    source: string;
    /**
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe_enum = 12;
     */
    timeframeEnum: Timeframe;
};
/**
 * Describes the message xstockstrat.marketdata.v1.Bar.
 * Use `create(BarSchema)` to create a new message.
 */
export declare const BarSchema: GenMessage<Bar>;
/**
 * @generated from message xstockstrat.marketdata.v1.Quote
 */
export type Quote = Message<"xstockstrat.marketdata.v1.Quote"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: google.protobuf.Timestamp time = 2;
     */
    time?: Timestamp | undefined;
    /**
     * @generated from field: double ask_price = 3;
     */
    askPrice: number;
    /**
     * @generated from field: int32 ask_size = 4;
     */
    askSize: number;
    /**
     * @generated from field: double bid_price = 5;
     */
    bidPrice: number;
    /**
     * @generated from field: int32 bid_size = 6;
     */
    bidSize: number;
    /**
     * @generated from field: string source = 7;
     */
    source: string;
    /**
     * Valuation mark, set only by GetLatestQuotes: two-sided mid if ask_price>0 && bid_price>0, else the newest
     * stored 1d close within marketdata.quotes.mark_close_max_age_hours. Unset = no usable mark (or not computed).
     *
     * @generated from field: optional double mark_price = 8;
     */
    markPrice?: number | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.Quote.
 * Use `create(QuoteSchema)` to create a new message.
 */
export declare const QuoteSchema: GenMessage<Quote>;
/**
 * Latest-trade price + prior-session daily close (feature 095). last_price/prev_close are explicit
 * presence so absence is distinguishable from a fabricated 0 (AC-11 omit-not-fabricate).
 *
 * @generated from message xstockstrat.marketdata.v1.GetLatestPriceRequest
 */
export type GetLatestPriceRequest = Message<"xstockstrat.marketdata.v1.GetLatestPriceRequest"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetLatestPriceRequest.
 * Use `create(GetLatestPriceRequestSchema)` to create a new message.
 */
export declare const GetLatestPriceRequestSchema: GenMessage<GetLatestPriceRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.LatestPrice
 */
export type LatestPrice = Message<"xstockstrat.marketdata.v1.LatestPrice"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * latest trade
     *
     * @generated from field: optional double last_price = 2;
     */
    lastPrice?: number | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp last_trade_time = 3;
     */
    lastTradeTime?: Timestamp | undefined;
    /**
     * prior session daily close
     *
     * @generated from field: optional double prev_close = 4;
     */
    prevClose?: number | undefined;
    /**
     * "alpaca"
     *
     * @generated from field: string source = 5;
     */
    source: string;
};
/**
 * Describes the message xstockstrat.marketdata.v1.LatestPrice.
 * Use `create(LatestPriceSchema)` to create a new message.
 */
export declare const LatestPriceSchema: GenMessage<LatestPrice>;
/**
 * @generated from message xstockstrat.marketdata.v1.StreamBarsRequest
 */
export type StreamBarsRequest = Message<"xstockstrat.marketdata.v1.StreamBarsRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * "15m", "1h", "1d"
     *
     * @generated from field: string timeframe = 2 [deprecated = true];
     * @deprecated
     */
    timeframe: string;
    /**
     * @generated from field: bool include_premarket = 3;
     */
    includePremarket: boolean;
    /**
     * @generated from field: bool include_afterhours = 4;
     */
    includeAfterhours: boolean;
    /**
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe_enum = 5;
     */
    timeframeEnum: Timeframe;
};
/**
 * Describes the message xstockstrat.marketdata.v1.StreamBarsRequest.
 * Use `create(StreamBarsRequestSchema)` to create a new message.
 */
export declare const StreamBarsRequestSchema: GenMessage<StreamBarsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.StreamQuotesRequest
 */
export type StreamQuotesRequest = Message<"xstockstrat.marketdata.v1.StreamQuotesRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.StreamQuotesRequest.
 * Use `create(StreamQuotesRequestSchema)` to create a new message.
 */
export declare const StreamQuotesRequestSchema: GenMessage<StreamQuotesRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetBarsRequest
 */
export type GetBarsRequest = Message<"xstockstrat.marketdata.v1.GetBarsRequest"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * @generated from field: string timeframe = 2 [deprecated = true];
     * @deprecated
     */
    timeframe: string;
    /**
     * @generated from field: xstockstrat.common.v1.TimeRange range = 3;
     */
    range?: TimeRange | undefined;
    /**
     * @generated from field: xstockstrat.common.v1.PageRequest page = 4;
     */
    page?: PageRequest | undefined;
    /**
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe_enum = 5;
     */
    timeframeEnum: Timeframe;
    /**
     * When set, the read serves stored bars only: it does not mark the symbol warm and makes no vendor request.
     *
     * @generated from field: bool stored_only = 6;
     */
    storedOnly: boolean;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetBarsRequest.
 * Use `create(GetBarsRequestSchema)` to create a new message.
 */
export declare const GetBarsRequestSchema: GenMessage<GetBarsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetBarsResponse
 */
export type GetBarsResponse = Message<"xstockstrat.marketdata.v1.GetBarsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.Bar bars = 1;
     */
    bars: Bar[];
    /**
     * @generated from field: xstockstrat.common.v1.PageResponse page = 2;
     */
    page?: PageResponse | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetBarsResponse.
 * Use `create(GetBarsResponseSchema)` to create a new message.
 */
export declare const GetBarsResponseSchema: GenMessage<GetBarsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetLatestQuoteRequest
 */
export type GetLatestQuoteRequest = Message<"xstockstrat.marketdata.v1.GetLatestQuoteRequest"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetLatestQuoteRequest.
 * Use `create(GetLatestQuoteRequestSchema)` to create a new message.
 */
export declare const GetLatestQuoteRequestSchema: GenMessage<GetLatestQuoteRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.BackfillBarsRequest
 */
export type BackfillBarsRequest = Message<"xstockstrat.marketdata.v1.BackfillBarsRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * @generated from field: string timeframe = 2 [deprecated = true];
     * @deprecated
     */
    timeframe: string;
    /**
     * @generated from field: xstockstrat.common.v1.TimeRange range = 3;
     */
    range?: TimeRange | undefined;
    /**
     * @generated from field: bool overwrite_existing = 4;
     */
    overwriteExisting: boolean;
    /**
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe_enum = 5;
     */
    timeframeEnum: Timeframe;
    /**
     * When set, the response carries the written bars; refused with INVALID_ARGUMENT unless the
     * range is explicit and at most 7 days.
     *
     * @generated from field: bool return_bars = 6;
     */
    returnBars: boolean;
};
/**
 * Describes the message xstockstrat.marketdata.v1.BackfillBarsRequest.
 * Use `create(BackfillBarsRequestSchema)` to create a new message.
 */
export declare const BackfillBarsRequestSchema: GenMessage<BackfillBarsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.BackfillBarsResponse
 */
export type BackfillBarsResponse = Message<"xstockstrat.marketdata.v1.BackfillBarsResponse"> & {
    /**
     * @generated from field: int64 bars_written = 1;
     */
    barsWritten: bigint;
    /**
     * @generated from field: repeated string failed_symbols = 2;
     */
    failedSymbols: string[];
    /**
     * estimated total bars across requested symbols/range (FR-6)
     *
     * @generated from field: int64 expected_bars = 3;
     */
    expectedBars: bigint;
    /**
     * @generated from field: repeated xstockstrat.common.v1.BackfillSymbolResult symbol_results = 4;
     */
    symbolResults: BackfillSymbolResult[];
    /**
     * Set only when the request set return_bars.
     *
     * @generated from field: repeated xstockstrat.marketdata.v1.Bar bars = 5;
     */
    bars: Bar[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.BackfillBarsResponse.
 * Use `create(BackfillBarsResponseSchema)` to create a new message.
 */
export declare const BackfillBarsResponseSchema: GenMessage<BackfillBarsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetDataCoverageRequest
 */
export type GetDataCoverageRequest = Message<"xstockstrat.marketdata.v1.GetDataCoverageRequest"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe = 2;
     */
    timeframe: Timeframe;
    /**
     * Optional: restrict the coverage scan to this window. Empty = full history.
     *
     * @generated from field: xstockstrat.common.v1.TimeRange range = 3;
     */
    range?: TimeRange | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetDataCoverageRequest.
 * Use `create(GetDataCoverageRequestSchema)` to create a new message.
 */
export declare const GetDataCoverageRequestSchema: GenMessage<GetDataCoverageRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.CoverageRange
 */
export type CoverageRange = Message<"xstockstrat.marketdata.v1.CoverageRange"> & {
    /**
     * @generated from field: google.protobuf.Timestamp start = 1;
     */
    start?: Timestamp | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp end = 2;
     */
    end?: Timestamp | undefined;
    /**
     * @generated from field: int64 bar_count = 3;
     */
    barCount: bigint;
};
/**
 * Describes the message xstockstrat.marketdata.v1.CoverageRange.
 * Use `create(CoverageRangeSchema)` to create a new message.
 */
export declare const CoverageRangeSchema: GenMessage<CoverageRange>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetDataCoverageResponse
 */
export type GetDataCoverageResponse = Message<"xstockstrat.marketdata.v1.GetDataCoverageResponse"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe = 2;
     */
    timeframe: Timeframe;
    /**
     * @generated from field: int64 bars_total = 3;
     */
    barsTotal: bigint;
    /**
     * Covered earliest/latest with total bar count; covered_ranges holds contiguous segments,
     * gaps holds the missing segments within the requested range (if range was supplied).
     *
     * @generated from field: google.protobuf.Timestamp earliest = 4;
     */
    earliest?: Timestamp | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp latest = 5;
     */
    latest?: Timestamp | undefined;
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.CoverageRange covered_ranges = 6;
     */
    coveredRanges: CoverageRange[];
    /**
     * @generated from field: repeated xstockstrat.common.v1.TimeRange gaps = 7;
     */
    gaps: TimeRange[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetDataCoverageResponse.
 * Use `create(GetDataCoverageResponseSchema)` to create a new message.
 */
export declare const GetDataCoverageResponseSchema: GenMessage<GetDataCoverageResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetLastClosedSessionRequest
 */
export type GetLastClosedSessionRequest = Message<"xstockstrat.marketdata.v1.GetLastClosedSessionRequest"> & {
    /**
     * @generated from field: google.protobuf.Timestamp as_of = 1;
     */
    asOf?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetLastClosedSessionRequest.
 * Use `create(GetLastClosedSessionRequestSchema)` to create a new message.
 */
export declare const GetLastClosedSessionRequestSchema: GenMessage<GetLastClosedSessionRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetLastClosedSessionResponse
 */
export type GetLastClosedSessionResponse = Message<"xstockstrat.marketdata.v1.GetLastClosedSessionResponse"> & {
    /**
     * YYYY-MM-DD, America/New_York
     *
     * @generated from field: string session_date = 1;
     */
    sessionDate: string;
    /**
     * 16:00 NY of session_date
     *
     * @generated from field: google.protobuf.Timestamp closed_at = 2;
     */
    closedAt?: Timestamp | undefined;
    /**
     * 00:00:00 NY
     *
     * @generated from field: google.protobuf.Timestamp day_start = 3;
     */
    dayStart?: Timestamp | undefined;
    /**
     * 23:59:59 NY
     *
     * @generated from field: google.protobuf.Timestamp day_end = 4;
     */
    dayEnd?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetLastClosedSessionResponse.
 * Use `create(GetLastClosedSessionResponseSchema)` to create a new message.
 */
export declare const GetLastClosedSessionResponseSchema: GenMessage<GetLastClosedSessionResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.ListAssetsRequest
 */
export type ListAssetsRequest = Message<"xstockstrat.marketdata.v1.ListAssetsRequest"> & {
    /**
     * optional: "us_equity", "crypto"
     *
     * @generated from field: string asset_class = 1;
     */
    assetClass: string;
    /**
     * @generated from field: bool tradable_only = 2;
     */
    tradableOnly: boolean;
};
/**
 * Describes the message xstockstrat.marketdata.v1.ListAssetsRequest.
 * Use `create(ListAssetsRequestSchema)` to create a new message.
 */
export declare const ListAssetsRequestSchema: GenMessage<ListAssetsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.ListAssetsResponse
 */
export type ListAssetsResponse = Message<"xstockstrat.marketdata.v1.ListAssetsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.common.v1.Asset assets = 1;
     */
    assets: Asset[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.ListAssetsResponse.
 * Use `create(ListAssetsResponseSchema)` to create a new message.
 */
export declare const ListAssetsResponseSchema: GenMessage<ListAssetsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.DeleteBackfilledDataRequest
 */
export type DeleteBackfilledDataRequest = Message<"xstockstrat.marketdata.v1.DeleteBackfilledDataRequest"> & {
    /**
     * REQUIRED — server rejects empty (FR-5)
     *
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * optional; empty = whole symbol
     *
     * @generated from field: xstockstrat.common.v1.TimeRange range = 2;
     */
    range?: TimeRange | undefined;
    /**
     * optional; UNSPECIFIED = all timeframes
     *
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe = 3;
     */
    timeframe: Timeframe;
};
/**
 * Describes the message xstockstrat.marketdata.v1.DeleteBackfilledDataRequest.
 * Use `create(DeleteBackfilledDataRequestSchema)` to create a new message.
 */
export declare const DeleteBackfilledDataRequestSchema: GenMessage<DeleteBackfilledDataRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.DeleteBackfilledDataResponse
 */
export type DeleteBackfilledDataResponse = Message<"xstockstrat.marketdata.v1.DeleteBackfilledDataResponse"> & {
    /**
     * @generated from field: int64 rows_deleted = 1;
     */
    rowsDeleted: bigint;
};
/**
 * Describes the message xstockstrat.marketdata.v1.DeleteBackfilledDataResponse.
 * Use `create(DeleteBackfilledDataResponseSchema)` to create a new message.
 */
export declare const DeleteBackfilledDataResponseSchema: GenMessage<DeleteBackfilledDataResponse>;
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
 *
 * @generated from message xstockstrat.marketdata.v1.Fundamentals
 */
export type Fundamentals = Message<"xstockstrat.marketdata.v1.Fundamentals"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: double market_cap = 2;
     */
    marketCap: number;
    /**
     * @generated from field: double pe_ratio = 3;
     */
    peRatio: number;
    /**
     * @generated from field: double pb_ratio = 4;
     */
    pbRatio: number;
    /**
     * @generated from field: double dividend_yield = 5;
     */
    dividendYield: number;
    /**
     * @generated from field: double eps = 6;
     */
    eps: number;
    /**
     * @generated from field: double beta = 7;
     */
    beta: number;
    /**
     * a fraction: net income / shareholders' equity (0.25 = 25%), not percentage points
     *
     * @generated from field: double roe = 8;
     */
    roe: number;
    /**
     * @generated from field: double debt_to_equity = 9;
     */
    debtToEquity: number;
    /**
     * @generated from field: double price = 10;
     */
    price: number;
    /**
     * @generated from field: double year_high = 11;
     */
    yearHigh: number;
    /**
     * @generated from field: double year_low = 12;
     */
    yearLow: number;
    /**
     * The active provider's open-ended metric set (keys are provider-specific field names)
     *
     * @generated from field: map<string, double> extra_metrics = 13;
     */
    extraMetrics: {
        [key: string]: number;
    };
    /**
     * @generated from field: google.protobuf.Timestamp as_of = 14;
     */
    asOf?: Timestamp | undefined;
    /**
     * @generated from field: string currency = 15;
     */
    currency: string;
    /**
     * e.g. "fmp" or "finnhub" — the provider that produced this row
     *
     * @generated from field: string source = 16;
     */
    source: string;
    /**
     * true when served past TTL under quota exhaustion (FR-4)
     *
     * @generated from field: bool stale = 17;
     */
    stale: boolean;
    /**
     * Canonical field names (of the 11 above) the provider did not supply for this symbol.
     *
     * @generated from field: repeated string missing_metrics = 18;
     */
    missingMetrics: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.Fundamentals.
 * Use `create(FundamentalsSchema)` to create a new message.
 */
export declare const FundamentalsSchema: GenMessage<Fundamentals>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetFundamentalsRequest
 */
export type GetFundamentalsRequest = Message<"xstockstrat.marketdata.v1.GetFundamentalsRequest"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetFundamentalsRequest.
 * Use `create(GetFundamentalsRequestSchema)` to create a new message.
 */
export declare const GetFundamentalsRequestSchema: GenMessage<GetFundamentalsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetFundamentalsResponse
 */
export type GetFundamentalsResponse = Message<"xstockstrat.marketdata.v1.GetFundamentalsResponse"> & {
    /**
     * @generated from field: xstockstrat.marketdata.v1.Fundamentals fundamentals = 1;
     */
    fundamentals?: Fundamentals | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetFundamentalsResponse.
 * Use `create(GetFundamentalsResponseSchema)` to create a new message.
 */
export declare const GetFundamentalsResponseSchema: GenMessage<GetFundamentalsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetFundamentalsMultiRequest
 */
export type GetFundamentalsMultiRequest = Message<"xstockstrat.marketdata.v1.GetFundamentalsMultiRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetFundamentalsMultiRequest.
 * Use `create(GetFundamentalsMultiRequestSchema)` to create a new message.
 */
export declare const GetFundamentalsMultiRequestSchema: GenMessage<GetFundamentalsMultiRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetFundamentalsMultiResponse
 */
export type GetFundamentalsMultiResponse = Message<"xstockstrat.marketdata.v1.GetFundamentalsMultiResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.Fundamentals fundamentals = 1;
     */
    fundamentals: Fundamentals[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetFundamentalsMultiResponse.
 * Use `create(GetFundamentalsMultiResponseSchema)` to create a new message.
 */
export declare const GetFundamentalsMultiResponseSchema: GenMessage<GetFundamentalsMultiResponse>;
/**
 * One as-reported fiscal period for a symbol, keyed on when it became public (filed_date).
 * Distinct from the latest-snapshot Fundamentals message: this is a repeated time series and
 * carries the filing dates that make look-ahead-safe backtesting possible.
 *
 * @generated from message xstockstrat.marketdata.v1.HistoricalFundamentalsPeriod
 */
export type HistoricalFundamentalsPeriod = Message<"xstockstrat.marketdata.v1.HistoricalFundamentalsPeriod"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * e.g. "Q1-2020", "FY2019"
     *
     * @generated from field: string fiscal_period = 2;
     */
    fiscalPeriod: string;
    /**
     * "quarterly" | "annual"
     *
     * @generated from field: string period_type = 3;
     */
    periodType: string;
    /**
     * @generated from field: google.protobuf.Timestamp period_end = 4;
     */
    periodEnd?: Timestamp | undefined;
    /**
     * SEC filing date — the point-in-time key
     *
     * @generated from field: google.protobuf.Timestamp filed_date = 5;
     */
    filedDate?: Timestamp | undefined;
    /**
     * SEC acceptance timestamp (often post-close)
     *
     * @generated from field: google.protobuf.Timestamp accepted_date = 6;
     */
    acceptedDate?: Timestamp | undefined;
    /**
     * Reused metric vocabulary (names mirror Fundamentals); pe_ratio/market_cap are PIT price-joined.
     *
     * @generated from field: double market_cap = 7;
     */
    marketCap: number;
    /**
     * @generated from field: double pe_ratio = 8;
     */
    peRatio: number;
    /**
     * @generated from field: double pb_ratio = 9;
     */
    pbRatio: number;
    /**
     * @generated from field: double dividend_yield = 10;
     */
    dividendYield: number;
    /**
     * @generated from field: double eps = 11;
     */
    eps: number;
    /**
     * @generated from field: double beta = 12;
     */
    beta: number;
    /**
     * a fraction: net income / shareholders' equity (0.25 = 25%), not percentage points; a quarterly period uses trailing-twelve-month net income
     *
     * @generated from field: double roe = 13;
     */
    roe: number;
    /**
     * @generated from field: double debt_to_equity = 14;
     */
    debtToEquity: number;
    /**
     * @generated from field: double price = 15;
     */
    price: number;
    /**
     * @generated from field: double year_high = 16;
     */
    yearHigh: number;
    /**
     * @generated from field: double year_low = 17;
     */
    yearLow: number;
    /**
     * raw XBRL overflow (keys are EDGAR tag names)
     *
     * @generated from field: map<string, double> extra_metrics = 18;
     */
    extraMetrics: {
        [key: string]: number;
    };
    /**
     * @generated from field: string currency = 19;
     */
    currency: string;
    /**
     * "edgar" (base) or "edgar+fmp" when a ratio was FMP-enriched
     *
     * @generated from field: string source = 20;
     */
    source: string;
    /**
     * canonical names not sourceable for this period
     *
     * @generated from field: repeated string missing_metrics = 21;
     */
    missingMetrics: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.HistoricalFundamentalsPeriod.
 * Use `create(HistoricalFundamentalsPeriodSchema)` to create a new message.
 */
export declare const HistoricalFundamentalsPeriodSchema: GenMessage<HistoricalFundamentalsPeriod>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetHistoricalFundamentalsRequest
 */
export type GetHistoricalFundamentalsRequest = Message<"xstockstrat.marketdata.v1.GetHistoricalFundamentalsRequest"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * Only periods with filed_date STRICTLY BEFORE as_of_date are returned (T+1 availability).
     *
     * @generated from field: google.protobuf.Timestamp as_of_date = 2;
     */
    asOfDate?: Timestamp | undefined;
    /**
     * filter on period_end (inclusive); unset = open
     *
     * @generated from field: google.protobuf.Timestamp range_start = 3;
     */
    rangeStart?: Timestamp | undefined;
    /**
     * filter on period_end (inclusive); unset = open
     *
     * @generated from field: google.protobuf.Timestamp range_end = 4;
     */
    rangeEnd?: Timestamp | undefined;
    /**
     * e.g. ["quarterly","annual"]; empty = both
     *
     * @generated from field: repeated string period_types = 5;
     */
    periodTypes: string[];
    /**
     * feature 204 — composite-cursor pagination
     *
     * @generated from field: xstockstrat.common.v1.PageRequest page = 6;
     */
    page?: PageRequest | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetHistoricalFundamentalsRequest.
 * Use `create(GetHistoricalFundamentalsRequestSchema)` to create a new message.
 */
export declare const GetHistoricalFundamentalsRequestSchema: GenMessage<GetHistoricalFundamentalsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetHistoricalFundamentalsResponse
 */
export type GetHistoricalFundamentalsResponse = Message<"xstockstrat.marketdata.v1.GetHistoricalFundamentalsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.HistoricalFundamentalsPeriod periods = 1;
     */
    periods: HistoricalFundamentalsPeriod[];
    /**
     * feature 204
     *
     * @generated from field: xstockstrat.common.v1.PageResponse pagination = 2;
     */
    pagination?: PageResponse | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetHistoricalFundamentalsResponse.
 * Use `create(GetHistoricalFundamentalsResponseSchema)` to create a new message.
 */
export declare const GetHistoricalFundamentalsResponseSchema: GenMessage<GetHistoricalFundamentalsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.BackfillFundamentalsRequest
 */
export type BackfillFundamentalsRequest = Message<"xstockstrat.marketdata.v1.BackfillFundamentalsRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
    /**
     * period_end window to backfill
     *
     * @generated from field: xstockstrat.common.v1.TimeRange range = 2;
     */
    range?: TimeRange | undefined;
    /**
     * empty = both quarterly + annual
     *
     * @generated from field: repeated string period_types = 3;
     */
    periodTypes: string[];
    /**
     * @generated from field: bool overwrite = 4;
     */
    overwrite: boolean;
};
/**
 * Describes the message xstockstrat.marketdata.v1.BackfillFundamentalsRequest.
 * Use `create(BackfillFundamentalsRequestSchema)` to create a new message.
 */
export declare const BackfillFundamentalsRequestSchema: GenMessage<BackfillFundamentalsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.BackfillFundamentalsResponse
 */
export type BackfillFundamentalsResponse = Message<"xstockstrat.marketdata.v1.BackfillFundamentalsResponse"> & {
    /**
     * @generated from field: int64 periods_written = 1;
     */
    periodsWritten: bigint;
    /**
     * @generated from field: repeated string failed_symbols = 2;
     */
    failedSymbols: string[];
    /**
     * @generated from field: repeated xstockstrat.common.v1.BackfillSymbolResult symbol_results = 3;
     */
    symbolResults: BackfillSymbolResult[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.BackfillFundamentalsResponse.
 * Use `create(BackfillFundamentalsResponseSchema)` to create a new message.
 */
export declare const BackfillFundamentalsResponseSchema: GenMessage<BackfillFundamentalsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetLatestQuotesRequest
 */
export type GetLatestQuotesRequest = Message<"xstockstrat.marketdata.v1.GetLatestQuotesRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetLatestQuotesRequest.
 * Use `create(GetLatestQuotesRequestSchema)` to create a new message.
 */
export declare const GetLatestQuotesRequestSchema: GenMessage<GetLatestQuotesRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetLatestQuotesResponse
 */
export type GetLatestQuotesResponse = Message<"xstockstrat.marketdata.v1.GetLatestQuotesResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.Quote quotes = 1;
     */
    quotes: Quote[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetLatestQuotesResponse.
 * Use `create(GetLatestQuotesResponseSchema)` to create a new message.
 */
export declare const GetLatestQuotesResponseSchema: GenMessage<GetLatestQuotesResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.BatchGetBarsRequest
 */
export type BatchGetBarsRequest = Message<"xstockstrat.marketdata.v1.BatchGetBarsRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
    /**
     * DEPRECATED: use timeframe_enum. Removed in a future release once all callers migrate.
     *
     * @generated from field: string timeframe = 2 [deprecated = true];
     * @deprecated
     */
    timeframe: string;
    /**
     * @generated from field: google.protobuf.Timestamp start = 3;
     */
    start?: Timestamp | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp end = 4;
     */
    end?: Timestamp | undefined;
    /**
     * @generated from field: int32 max_bars_per_symbol = 5;
     */
    maxBarsPerSymbol: number;
    /**
     * opt-in: a failed/over-budget cold fetch returns the stored subset
     *
     * @generated from field: bool allow_partial = 6;
     */
    allowPartial: boolean;
    /**
     * @generated from field: xstockstrat.common.v1.Timeframe timeframe_enum = 7;
     */
    timeframeEnum: Timeframe;
};
/**
 * Describes the message xstockstrat.marketdata.v1.BatchGetBarsRequest.
 * Use `create(BatchGetBarsRequestSchema)` to create a new message.
 */
export declare const BatchGetBarsRequestSchema: GenMessage<BatchGetBarsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.SymbolBars
 */
export type SymbolBars = Message<"xstockstrat.marketdata.v1.SymbolBars"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.Bar bars = 2;
     */
    bars: Bar[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.SymbolBars.
 * Use `create(SymbolBarsSchema)` to create a new message.
 */
export declare const SymbolBarsSchema: GenMessage<SymbolBars>;
/**
 * @generated from message xstockstrat.marketdata.v1.BatchGetBarsResponse
 */
export type BatchGetBarsResponse = Message<"xstockstrat.marketdata.v1.BatchGetBarsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.SymbolBars results = 1;
     */
    results: SymbolBars[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.BatchGetBarsResponse.
 * Use `create(BatchGetBarsResponseSchema)` to create a new message.
 */
export declare const BatchGetBarsResponseSchema: GenMessage<BatchGetBarsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.BatchGetLatestPriceRequest
 */
export type BatchGetLatestPriceRequest = Message<"xstockstrat.marketdata.v1.BatchGetLatestPriceRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.BatchGetLatestPriceRequest.
 * Use `create(BatchGetLatestPriceRequestSchema)` to create a new message.
 */
export declare const BatchGetLatestPriceRequestSchema: GenMessage<BatchGetLatestPriceRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.BatchGetLatestPriceResponse
 */
export type BatchGetLatestPriceResponse = Message<"xstockstrat.marketdata.v1.BatchGetLatestPriceResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.LatestPrice results = 1;
     */
    results: LatestPrice[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.BatchGetLatestPriceResponse.
 * Use `create(BatchGetLatestPriceResponseSchema)` to create a new message.
 */
export declare const BatchGetLatestPriceResponseSchema: GenMessage<BatchGetLatestPriceResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.SymbolSector
 */
export type SymbolSector = Message<"xstockstrat.marketdata.v1.SymbolSector"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: xstockstrat.common.v1.Sector sector = 2;
     */
    sector: Sector;
};
/**
 * Describes the message xstockstrat.marketdata.v1.SymbolSector.
 * Use `create(SymbolSectorSchema)` to create a new message.
 */
export declare const SymbolSectorSchema: GenMessage<SymbolSector>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetCurrentSectorRequest
 */
export type GetCurrentSectorRequest = Message<"xstockstrat.marketdata.v1.GetCurrentSectorRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetCurrentSectorRequest.
 * Use `create(GetCurrentSectorRequestSchema)` to create a new message.
 */
export declare const GetCurrentSectorRequestSchema: GenMessage<GetCurrentSectorRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetCurrentSectorResponse
 */
export type GetCurrentSectorResponse = Message<"xstockstrat.marketdata.v1.GetCurrentSectorResponse"> & {
    /**
     * One entry per requested symbol, in request order; unclassified → SECTOR_UNSPECIFIED.
     *
     * @generated from field: repeated xstockstrat.marketdata.v1.SymbolSector sectors = 1;
     */
    sectors: SymbolSector[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetCurrentSectorResponse.
 * Use `create(GetCurrentSectorResponseSchema)` to create a new message.
 */
export declare const GetCurrentSectorResponseSchema: GenMessage<GetCurrentSectorResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetSectorAsOfRequest
 */
export type GetSectorAsOfRequest = Message<"xstockstrat.marketdata.v1.GetSectorAsOfRequest"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: google.protobuf.Timestamp as_of = 2;
     */
    asOf?: Timestamp | undefined;
    /**
     * When set, the lookup records no classification demand.
     *
     * @generated from field: bool stored_only = 3;
     */
    storedOnly: boolean;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetSectorAsOfRequest.
 * Use `create(GetSectorAsOfRequestSchema)` to create a new message.
 */
export declare const GetSectorAsOfRequestSchema: GenMessage<GetSectorAsOfRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetSectorAsOfResponse
 */
export type GetSectorAsOfResponse = Message<"xstockstrat.marketdata.v1.GetSectorAsOfResponse"> & {
    /**
     * @generated from field: xstockstrat.common.v1.Sector sector = 1;
     */
    sector: Sector;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetSectorAsOfResponse.
 * Use `create(GetSectorAsOfResponseSchema)` to create a new message.
 */
export declare const GetSectorAsOfResponseSchema: GenMessage<GetSectorAsOfResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.SectorHistoryRow
 */
export type SectorHistoryRow = Message<"xstockstrat.marketdata.v1.SectorHistoryRow"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: xstockstrat.common.v1.Sector sector = 2;
     */
    sector: Sector;
    /**
     * inclusive; 1900-01-01T00:00:00Z for epoch-seed rows
     *
     * @generated from field: google.protobuf.Timestamp valid_from = 3;
     */
    validFrom?: Timestamp | undefined;
    /**
     * exclusive; unset = open (current) row
     *
     * @generated from field: google.protobuf.Timestamp valid_to = 4;
     */
    validTo?: Timestamp | undefined;
    /**
     * "fmp" | "seed"
     *
     * @generated from field: string source = 5;
     */
    source: string;
};
/**
 * Describes the message xstockstrat.marketdata.v1.SectorHistoryRow.
 * Use `create(SectorHistoryRowSchema)` to create a new message.
 */
export declare const SectorHistoryRowSchema: GenMessage<SectorHistoryRow>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetSectorHistoryRequest
 */
export type GetSectorHistoryRequest = Message<"xstockstrat.marketdata.v1.GetSectorHistoryRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
    /**
     * rows intersecting [start, end]; unset start/end = unbounded
     *
     * @generated from field: google.protobuf.Timestamp start = 2;
     */
    start?: Timestamp | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp end = 3;
     */
    end?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetSectorHistoryRequest.
 * Use `create(GetSectorHistoryRequestSchema)` to create a new message.
 */
export declare const GetSectorHistoryRequestSchema: GenMessage<GetSectorHistoryRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetSectorHistoryResponse
 */
export type GetSectorHistoryResponse = Message<"xstockstrat.marketdata.v1.GetSectorHistoryResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.SectorHistoryRow rows = 1;
     */
    rows: SectorHistoryRow[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetSectorHistoryResponse.
 * Use `create(GetSectorHistoryResponseSchema)` to create a new message.
 */
export declare const GetSectorHistoryResponseSchema: GenMessage<GetSectorHistoryResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetEtfFlagsRequest
 */
export type GetEtfFlagsRequest = Message<"xstockstrat.marketdata.v1.GetEtfFlagsRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetEtfFlagsRequest.
 * Use `create(GetEtfFlagsRequestSchema)` to create a new message.
 */
export declare const GetEtfFlagsRequestSchema: GenMessage<GetEtfFlagsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.EtfFlag
 */
export type EtfFlag = Message<"xstockstrat.marketdata.v1.EtfFlag"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * unset = unknown (not yet cached)
     *
     * @generated from field: optional bool is_etf = 2;
     */
    isEtf?: boolean | undefined;
};
/**
 * Describes the message xstockstrat.marketdata.v1.EtfFlag.
 * Use `create(EtfFlagSchema)` to create a new message.
 */
export declare const EtfFlagSchema: GenMessage<EtfFlag>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetEtfFlagsResponse
 */
export type GetEtfFlagsResponse = Message<"xstockstrat.marketdata.v1.GetEtfFlagsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.EtfFlag flags = 1;
     */
    flags: EtfFlag[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetEtfFlagsResponse.
 * Use `create(GetEtfFlagsResponseSchema)` to create a new message.
 */
export declare const GetEtfFlagsResponseSchema: GenMessage<GetEtfFlagsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetSymbolServabilityRequest
 */
export type GetSymbolServabilityRequest = Message<"xstockstrat.marketdata.v1.GetSymbolServabilityRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetSymbolServabilityRequest.
 * Use `create(GetSymbolServabilityRequestSchema)` to create a new message.
 */
export declare const GetSymbolServabilityRequestSchema: GenMessage<GetSymbolServabilityRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.SymbolServability
 */
export type SymbolServability = Message<"xstockstrat.marketdata.v1.SymbolServability"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: bool servable = 2;
     */
    servable: boolean;
    /**
     * UNSPECIFIED when servable
     *
     * @generated from field: xstockstrat.common.v1.UnservableReason reason = 3;
     */
    reason: UnservableReason;
};
/**
 * Describes the message xstockstrat.marketdata.v1.SymbolServability.
 * Use `create(SymbolServabilitySchema)` to create a new message.
 */
export declare const SymbolServabilitySchema: GenMessage<SymbolServability>;
/**
 * @generated from message xstockstrat.marketdata.v1.GetSymbolServabilityResponse
 */
export type GetSymbolServabilityResponse = Message<"xstockstrat.marketdata.v1.GetSymbolServabilityResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.SymbolServability symbols = 1;
     */
    symbols: SymbolServability[];
    /**
     * @generated from field: bool asset_set_loaded = 2;
     */
    assetSetLoaded: boolean;
};
/**
 * Describes the message xstockstrat.marketdata.v1.GetSymbolServabilityResponse.
 * Use `create(GetSymbolServabilityResponseSchema)` to create a new message.
 */
export declare const GetSymbolServabilityResponseSchema: GenMessage<GetSymbolServabilityResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.FlaggedSymbol
 */
export type FlaggedSymbol = Message<"xstockstrat.marketdata.v1.FlaggedSymbol"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: xstockstrat.common.v1.DelistedState state = 2;
     */
    state?: DelistedState | undefined;
    /**
     * @generated from field: xstockstrat.marketdata.v1.DelistingAlertState alert_state = 3;
     */
    alertState: DelistingAlertState;
    /**
     * false means "do not remove"
     *
     * @generated from field: bool unservable_in_current_set = 4;
     */
    unservableInCurrentSet: boolean;
};
/**
 * Describes the message xstockstrat.marketdata.v1.FlaggedSymbol.
 * Use `create(FlaggedSymbolSchema)` to create a new message.
 */
export declare const FlaggedSymbolSchema: GenMessage<FlaggedSymbol>;
/**
 * @generated from message xstockstrat.marketdata.v1.SyncWatchlistDelistingsRequest
 */
export type SyncWatchlistDelistingsRequest = Message<"xstockstrat.marketdata.v1.SyncWatchlistDelistingsRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.SyncWatchlistDelistingsRequest.
 * Use `create(SyncWatchlistDelistingsRequestSchema)` to create a new message.
 */
export declare const SyncWatchlistDelistingsRequestSchema: GenMessage<SyncWatchlistDelistingsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.SyncWatchlistDelistingsResponse
 */
export type SyncWatchlistDelistingsResponse = Message<"xstockstrat.marketdata.v1.SyncWatchlistDelistingsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.marketdata.v1.FlaggedSymbol flagged = 1;
     */
    flagged: FlaggedSymbol[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.SyncWatchlistDelistingsResponse.
 * Use `create(SyncWatchlistDelistingsResponseSchema)` to create a new message.
 */
export declare const SyncWatchlistDelistingsResponseSchema: GenMessage<SyncWatchlistDelistingsResponse>;
/**
 * @generated from message xstockstrat.marketdata.v1.AckDelistingAlertsRequest
 */
export type AckDelistingAlertsRequest = Message<"xstockstrat.marketdata.v1.AckDelistingAlertsRequest"> & {
    /**
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.marketdata.v1.AckDelistingAlertsRequest.
 * Use `create(AckDelistingAlertsRequestSchema)` to create a new message.
 */
export declare const AckDelistingAlertsRequestSchema: GenMessage<AckDelistingAlertsRequest>;
/**
 * @generated from message xstockstrat.marketdata.v1.AckDelistingAlertsResponse
 */
export type AckDelistingAlertsResponse = Message<"xstockstrat.marketdata.v1.AckDelistingAlertsResponse"> & {};
/**
 * Describes the message xstockstrat.marketdata.v1.AckDelistingAlertsResponse.
 * Use `create(AckDelistingAlertsResponseSchema)` to create a new message.
 */
export declare const AckDelistingAlertsResponseSchema: GenMessage<AckDelistingAlertsResponse>;
/**
 * @generated from enum xstockstrat.marketdata.v1.DelistingAlertState
 */
export declare enum DelistingAlertState {
    /**
     * @generated from enum value: DELISTING_ALERT_STATE_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: DELISTING_ALERT_STATE_PENDING = 1;
     */
    PENDING = 1,
    /**
     * @generated from enum value: DELISTING_ALERT_STATE_CLAIMED = 2;
     */
    CLAIMED = 2,
    /**
     * @generated from enum value: DELISTING_ALERT_STATE_REDELIVERY = 3;
     */
    REDELIVERY = 3,
    /**
     * @generated from enum value: DELISTING_ALERT_STATE_REPORTED = 4;
     */
    REPORTED = 4
}
/**
 * Describes the enum xstockstrat.marketdata.v1.DelistingAlertState.
 */
export declare const DelistingAlertStateSchema: GenEnum<DelistingAlertState>;
/**
 * MarketDataService — sole Alpaca integration point.
 * Stores OHLCV and quote data in TimescaleDB hypertables.
 *
 * @generated from service xstockstrat.marketdata.v1.MarketDataService
 */
export declare const MarketDataService: GenService<{
    /**
     * Stream live bar data for symbols
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.StreamBars
     */
    streamBars: {
        methodKind: "server_streaming";
        input: typeof StreamBarsRequestSchema;
        output: typeof BarSchema;
    };
    /**
     * Stream live quotes
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.StreamQuotes
     */
    streamQuotes: {
        methodKind: "server_streaming";
        input: typeof StreamQuotesRequestSchema;
        output: typeof QuoteSchema;
    };
    /**
     * Historical OHLCV query
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetBars
     */
    getBars: {
        methodKind: "unary";
        input: typeof GetBarsRequestSchema;
        output: typeof GetBarsResponseSchema;
    };
    /**
     * Latest quote snapshot
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetLatestQuote
     */
    getLatestQuote: {
        methodKind: "unary";
        input: typeof GetLatestQuoteRequestSchema;
        output: typeof QuoteSchema;
    };
    /**
     * Latest trade price + prior-session daily close for the Decide surface (feature 095).
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetLatestPrice
     */
    getLatestPrice: {
        methodKind: "unary";
        input: typeof GetLatestPriceRequestSchema;
        output: typeof LatestPriceSchema;
    };
    /**
     * Trigger historical backfill (used by xstockstrat-ingest)
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.BackfillBars
     */
    backfillBars: {
        methodKind: "unary";
        input: typeof BackfillBarsRequestSchema;
        output: typeof BackfillBarsResponseSchema;
    };
    /**
     * Report stored OHLCV coverage (earliest/latest/count + gaps) for a symbol+timeframe
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetDataCoverage
     */
    getDataCoverage: {
        methodKind: "unary";
        input: typeof GetDataCoverageRequestSchema;
        output: typeof GetDataCoverageResponseSchema;
    };
    /**
     * The last closed NYSE regular session at as_of (feature 368); early closes are not modelled.
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetLastClosedSession
     */
    getLastClosedSession: {
        methodKind: "unary";
        input: typeof GetLastClosedSessionRequestSchema;
        output: typeof GetLastClosedSessionResponseSchema;
    };
    /**
     * Scoped delete of backfilled OHLCV bars (admin-only, symbol-bounded — FR-5)
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.DeleteBackfilledData
     */
    deleteBackfilledData: {
        methodKind: "unary";
        input: typeof DeleteBackfilledDataRequestSchema;
        output: typeof DeleteBackfilledDataResponseSchema;
    };
    /**
     * Get available symbols
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.ListAssets
     */
    listAssets: {
        methodKind: "unary";
        input: typeof ListAssetsRequestSchema;
        output: typeof ListAssetsResponseSchema;
    };
    /**
     * Cached fundamental metrics for one symbol (FMP-backed, read-through DB cache)
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetFundamentals
     */
    getFundamentals: {
        methodKind: "unary";
        input: typeof GetFundamentalsRequestSchema;
        output: typeof GetFundamentalsResponseSchema;
    };
    /**
     * Batched fundamentals for a watchlist scan (core metrics via one FMP quote call)
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetFundamentalsMulti
     */
    getFundamentalsMulti: {
        methodKind: "unary";
        input: typeof GetFundamentalsMultiRequestSchema;
        output: typeof GetFundamentalsMultiResponseSchema;
    };
    /**
     * Batched latest quotes — partial by design: a symbol with no quote is omitted from the
     * response (null-not-zero), never returned as a fabricated zero-price Quote.
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetLatestQuotes
     */
    getLatestQuotes: {
        methodKind: "unary";
        input: typeof GetLatestQuotesRequestSchema;
        output: typeof GetLatestQuotesResponseSchema;
    };
    /**
     * Batched historical bars for multiple symbols in a single round-trip (feature 183).
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.BatchGetBars
     */
    batchGetBars: {
        methodKind: "unary";
        input: typeof BatchGetBarsRequestSchema;
        output: typeof BatchGetBarsResponseSchema;
    };
    /**
     * Batched latest price for multiple symbols in a single round-trip (feature 183).
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.BatchGetLatestPrice
     */
    batchGetLatestPrice: {
        methodKind: "unary";
        input: typeof BatchGetLatestPriceRequestSchema;
        output: typeof BatchGetLatestPriceResponseSchema;
    };
    /**
     * Point-in-time historical fundamentals read (feature 198): returns only periods whose
     * filed_date < as_of_date (T+1 availability), for look-ahead-safe backtesting.
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetHistoricalFundamentals
     */
    getHistoricalFundamentals: {
        methodKind: "unary";
        input: typeof GetHistoricalFundamentalsRequestSchema;
        output: typeof GetHistoricalFundamentalsResponseSchema;
    };
    /**
     * Worker RPC driven by ingest.TriggerBackfill(data_kind=FUNDAMENTALS) (feature 198): fetches
     * as-reported statements from SEC EDGAR + a point-in-time price-join and persists them.
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.BackfillFundamentals
     */
    backfillFundamentals: {
        methodKind: "unary";
        input: typeof BackfillFundamentalsRequestSchema;
        output: typeof BackfillFundamentalsResponseSchema;
    };
    /**
     * Sector classification reads (feature 217). Served only from the local Type-2 SCD store —
     * never call FMP on the read path; an unclassified symbol returns SECTOR_UNSPECIFIED, not an error.
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetCurrentSector
     */
    getCurrentSector: {
        methodKind: "unary";
        input: typeof GetCurrentSectorRequestSchema;
        output: typeof GetCurrentSectorResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetSectorAsOf
     */
    getSectorAsOf: {
        methodKind: "unary";
        input: typeof GetSectorAsOfRequestSchema;
        output: typeof GetSectorAsOfResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetSectorHistory
     */
    getSectorHistory: {
        methodKind: "unary";
        input: typeof GetSectorHistoryRequestSchema;
        output: typeof GetSectorHistoryResponseSchema;
    };
    /**
     * feature 215 — cache-only ETF label read: never calls FMP on the request path; an unknown
     * symbol returns is_etf unset.
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetEtfFlags
     */
    getEtfFlags: {
        methodKind: "unary";
        input: typeof GetEtfFlagsRequestSchema;
        output: typeof GetEtfFlagsResponseSchema;
    };
    /**
     * feature 282 — reads the in-memory asset set only, never calls Alpaca on the request path.
     * >1000 symbols is InvalidArgument; an unloaded set answers asset_set_loaded=false, all servable.
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.GetSymbolServability
     */
    getSymbolServability: {
        methodKind: "unary";
        input: typeof GetSymbolServabilityRequestSchema;
        output: typeof GetSymbolServabilityResponseSchema;
    };
    /**
     * internal: xstockstrat-portfolio only
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.SyncWatchlistDelistings
     */
    syncWatchlistDelistings: {
        methodKind: "unary";
        input: typeof SyncWatchlistDelistingsRequestSchema;
        output: typeof SyncWatchlistDelistingsResponseSchema;
    };
    /**
     * internal: xstockstrat-portfolio only
     *
     * @generated from rpc xstockstrat.marketdata.v1.MarketDataService.AckDelistingAlerts
     */
    ackDelistingAlerts: {
        methodKind: "unary";
        input: typeof AckDelistingAlertsRequestSchema;
        output: typeof AckDelistingAlertsResponseSchema;
    };
}>;
