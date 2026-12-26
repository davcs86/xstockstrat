import type { GenEnum, GenFile, GenMessage, GenService } from "@bufbuild/protobuf/codegenv2";
import type { FieldMask, Timestamp } from "@bufbuild/protobuf/wkt";
import type { DelistedState, PageRequest, PageResponse, TimeRange, TradingMode, UnservableReason } from "../../common/v1/common_pb";
import type { Message } from "@bufbuild/protobuf";
/**
 * Describes the file portfolio/v1/portfolio.proto.
 */
export declare const file_portfolio_v1_portfolio: GenFile;
/**
 * @generated from message xstockstrat.portfolio.v1.Portfolio
 */
export type Portfolio = Message<"xstockstrat.portfolio.v1.Portfolio"> & {
    /**
     * @generated from field: string portfolio_id = 1;
     */
    portfolioId: string;
    /**
     * @generated from field: string user_id = 2;
     */
    userId: string;
    /**
     * @generated from field: double equity = 3;
     */
    equity: number;
    /**
     * @generated from field: double cash = 4;
     */
    cash: number;
    /**
     * @generated from field: double buying_power = 5;
     */
    buyingPower: number;
    /**
     * @generated from field: double day_pnl = 6;
     */
    dayPnl: number;
    /**
     * @generated from field: double day_pnl_pct = 7;
     */
    dayPnlPct: number;
    /**
     * @generated from field: double total_pnl = 8;
     */
    totalPnl: number;
    /**
     * @generated from field: google.protobuf.Timestamp updated_at = 9;
     */
    updatedAt?: Timestamp | undefined;
    /**
     * @generated from field: repeated xstockstrat.portfolio.v1.Position positions = 10;
     */
    positions: Position[];
    /**
     * @generated from field: string account_id = 11;
     */
    accountId: string;
    /**
     * realized_pnl is the account-grain cumulative realized P&L. Set only for OFFLINE accounts
     * (feature 157); `optional` for proto3 explicit presence so an offline account's genuine $0
     * is distinguishable from a broker account's unset. Broker cards leave it unset.
     *
     * @generated from field: optional double realized_pnl = 12;
     */
    realizedPnl?: number | undefined;
    /**
     * Offline accounts only; total_pnl_pct is also set on an all-offline aggregate.
     *
     * @generated from field: optional double total_pnl_pct = 13;
     */
    totalPnlPct?: number | undefined;
    /**
     * offline accounts only
     *
     * @generated from field: optional double realized_pnl_lifetime = 14;
     */
    realizedPnlLifetime?: number | undefined;
    /**
     * offline accounts only
     *
     * @generated from field: optional double fees_since_snapshot = 15;
     */
    feesSinceSnapshot?: number | undefined;
    /**
     * offline accounts only
     *
     * @generated from field: optional double fees_lifetime = 16;
     */
    feesLifetime?: number | undefined;
    /**
     * Offline accounts only: true when this account's offline P&L state could not be read. day_pnl,
     * day_pnl_pct and total_pnl are then zero and realized/fee fields unset — not a real $0.
     *
     * @generated from field: bool offline_state_unavailable = 17;
     */
    offlineStateUnavailable: boolean;
    /**
     * trading_mode is the stored mode of the rows this portfolio sums; UNSPECIFIED when the server
     * cannot state one.
     *
     * @generated from field: xstockstrat.common.v1.TradingMode trading_mode = 18;
     */
    tradingMode: TradingMode;
};
/**
 * Describes the message xstockstrat.portfolio.v1.Portfolio.
 * Use `create(PortfolioSchema)` to create a new message.
 */
export declare const PortfolioSchema: GenMessage<Portfolio>;
/**
 * @generated from message xstockstrat.portfolio.v1.Position
 */
export type Position = Message<"xstockstrat.portfolio.v1.Position"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: double qty = 2;
     */
    qty: number;
    /**
     * @generated from field: double avg_entry_price = 3;
     */
    avgEntryPrice: number;
    /**
     * @generated from field: double current_price = 4;
     */
    currentPrice: number;
    /**
     * @generated from field: double market_value = 5;
     */
    marketValue: number;
    /**
     * @generated from field: double unrealized_pnl = 6;
     */
    unrealizedPnl: number;
    /**
     * @generated from field: double unrealized_pnl_pct = 7;
     */
    unrealizedPnlPct: number;
    /**
     * @generated from field: double cost_basis = 8;
     */
    costBasis: number;
    /**
     * @generated from field: google.protobuf.Timestamp opened_at = 9;
     */
    openedAt?: Timestamp | undefined;
    /**
     * @generated from field: xstockstrat.common.v1.TradingMode trading_mode = 10;
     */
    tradingMode: TradingMode;
    /**
     * @generated from field: string account_id = 11;
     */
    accountId: string;
    /**
     * Today's (intraday) P&L — change since the previous trading day's close.
     * Sourced from the broker's per-position intraday valuation (Alpaca
     * unrealized_intraday_pl / unrealized_intraday_plpc) on account.positions.synced.
     * Zero when the broker does not report an intraday figure (e.g. order-fill-only
     * positions enriched from marketdata mid-quotes); distinct from unrealized_pnl,
     * which is total P&L since entry.
     *
     * dollars
     *
     * @generated from field: double day_pnl = 12;
     */
    dayPnl: number;
    /**
     * fraction (e.g. 0.0125 = +1.25%)
     *
     * @generated from field: double day_pnl_pct = 13;
     */
    dayPnlPct: number;
    /**
     * ── Risk / factor fields (feature 083 — Book → Exposure) ─────────────────────
     * Resting-stop price learned from trading's order events via the ledger (no
     * portfolio→trading synchronous edge; held in-memory, rebuilt on boot-replay).
     * risk_at_stop / stop_distance_pct are computed on read off the broker-authoritative
     * current_price: stop_distance_pct = (current_price − stop_price) / current_price.
     *
     * @generated from field: double stop_price = 14;
     */
    stopPrice: number;
    /**
     * @generated from field: double risk_at_stop = 15;
     */
    riskAtStop: number;
    /**
     * @generated from field: double stop_distance_pct = 16;
     */
    stopDistancePct: number;
    /**
     * factor grouping from the portfolio.exposure.factor_map config key (marketdata
     * exposes no sector); "" → UI groups as "Unclassified".
     *
     * @generated from field: string factor = 17;
     */
    factor: string;
    /**
     * @generated from field: xstockstrat.portfolio.v1.PositionRiskFlag flag = 18;
     */
    flag: PositionRiskFlag;
    /**
     * @generated from field: string exit_rule = 19;
     */
    exitRule: string;
    /**
     * Broker order IDs for the resting protective bracket legs (feature 030 —
     * stop-loss-bracket-orders), sourced from trading's order.bracket_updated ledger
     * events. "" when the position has no active bracket (manual entry, bracket
     * disabled, or bracket not yet confirmed ACTIVE).
     *
     * @generated from field: string stop_order_id = 20;
     */
    stopOrderId: string;
    /**
     * @generated from field: string take_profit_order_id = 21;
     */
    takeProfitOrderId: string;
    /**
     * ── Provenance (feature 163 — snapshot-offline-positions) ──────────────────
     * as_of is the effective date of the baseline snapshot that seeded this position
     * (T0); unset for pure-order positions.
     *
     * @generated from field: google.protobuf.Timestamp as_of = 22;
     */
    asOf?: Timestamp | undefined;
    /**
     * source indicates how the position was constructed: ORDERS (fill-only),
     * BASELINE (snapshot-only), or MIXED (baseline + post-T0 fills).
     *
     * @generated from field: xstockstrat.portfolio.v1.PositionSource source = 23;
     */
    source: PositionSource;
    /**
     * @generated from field: xstockstrat.portfolio.v1.MarkSource mark_source = 24;
     */
    markSource: MarkSource;
    /**
     * LAST_CLOSE: 00:00 America/New_York of the bar's session; QUOTE: the quote time; unset for BROKER/NONE.
     *
     * @generated from field: google.protobuf.Timestamp mark_as_of = 25;
     */
    markAsOf?: Timestamp | undefined;
    /**
     * Offline accounts only: true when this account's offline P&L state could not be read. day_pnl and
     * day_pnl_pct are then zero — not a real $0.
     *
     * @generated from field: bool offline_state_unavailable = 26;
     */
    offlineStateUnavailable: boolean;
};
/**
 * Describes the message xstockstrat.portfolio.v1.Position.
 * Use `create(PositionSchema)` to create a new message.
 */
export declare const PositionSchema: GenMessage<Position>;
/**
 * @generated from message xstockstrat.portfolio.v1.PortfolioSnapshot
 */
export type PortfolioSnapshot = Message<"xstockstrat.portfolio.v1.PortfolioSnapshot"> & {
    /**
     * @generated from field: string portfolio_id = 1;
     */
    portfolioId: string;
    /**
     * @generated from field: google.protobuf.Timestamp snapshot_time = 2;
     */
    snapshotTime?: Timestamp | undefined;
    /**
     * @generated from field: double equity = 3;
     */
    equity: number;
    /**
     * @generated from field: double cash = 4;
     */
    cash: number;
    /**
     * @generated from field: double day_pnl = 5;
     */
    dayPnl: number;
    /**
     * @generated from field: int32 open_positions = 6;
     */
    openPositions: number;
    /**
     * @generated from field: xstockstrat.common.v1.TradingMode trading_mode = 7;
     */
    tradingMode: TradingMode;
    /**
     * @generated from field: string account_id = 8;
     */
    accountId: string;
};
/**
 * Describes the message xstockstrat.portfolio.v1.PortfolioSnapshot.
 * Use `create(PortfolioSnapshotSchema)` to create a new message.
 */
export declare const PortfolioSnapshotSchema: GenMessage<PortfolioSnapshot>;
/**
 * @generated from message xstockstrat.portfolio.v1.PnLResponse
 */
export type PnLResponse = Message<"xstockstrat.portfolio.v1.PnLResponse"> & {
    /**
     * @generated from field: double realized_pnl = 1;
     */
    realizedPnl: number;
    /**
     * @generated from field: double unrealized_pnl = 2;
     */
    unrealizedPnl: number;
    /**
     * @generated from field: double total_pnl = 3;
     */
    totalPnl: number;
    /**
     * @generated from field: double day_pnl = 4;
     */
    dayPnl: number;
    /**
     * @generated from field: xstockstrat.common.v1.TimeRange range = 5;
     */
    range?: TimeRange | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.PnLResponse.
 * Use `create(PnLResponseSchema)` to create a new message.
 */
export declare const PnLResponseSchema: GenMessage<PnLResponse>;
/**
 * A read with trading_mode UNSPECIFIED is answered only when the rows it sums have one mode;
 * otherwise it is rejected with InvalidArgument. Paper and live are never summed.
 *
 * @generated from message xstockstrat.portfolio.v1.GetPortfolioRequest
 */
export type GetPortfolioRequest = Message<"xstockstrat.portfolio.v1.GetPortfolioRequest"> & {
    /**
     * DEPRECATED: caller identity resolved from the x-user-id header; body value ignored.
     *
     * @generated from field: string user_id = 1 [deprecated = true];
     * @deprecated
     */
    userId: string;
    /**
     * @generated from field: xstockstrat.common.v1.TradingMode trading_mode = 2;
     */
    tradingMode: TradingMode;
    /**
     * @generated from field: optional string account_id = 3;
     */
    accountId?: string | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.GetPortfolioRequest.
 * Use `create(GetPortfolioRequestSchema)` to create a new message.
 */
export declare const GetPortfolioRequestSchema: GenMessage<GetPortfolioRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.GetPositionRequest
 */
export type GetPositionRequest = Message<"xstockstrat.portfolio.v1.GetPositionRequest"> & {
    /**
     * DEPRECATED: caller identity resolved from the x-user-id header; body value ignored.
     *
     * @generated from field: string user_id = 1 [deprecated = true];
     * @deprecated
     */
    userId: string;
    /**
     * @generated from field: string symbol = 2;
     */
    symbol: string;
    /**
     * @generated from field: xstockstrat.common.v1.TradingMode trading_mode = 3;
     */
    tradingMode: TradingMode;
    /**
     * @generated from field: optional string account_id = 4;
     */
    accountId?: string | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.GetPositionRequest.
 * Use `create(GetPositionRequestSchema)` to create a new message.
 */
export declare const GetPositionRequestSchema: GenMessage<GetPositionRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.ListPositionsRequest
 */
export type ListPositionsRequest = Message<"xstockstrat.portfolio.v1.ListPositionsRequest"> & {
    /**
     * DEPRECATED: caller identity resolved from the x-user-id header; body value ignored.
     *
     * @generated from field: string user_id = 1 [deprecated = true];
     * @deprecated
     */
    userId: string;
    /**
     * @generated from field: xstockstrat.common.v1.PageRequest page = 2;
     */
    page?: PageRequest | undefined;
    /**
     * Filter by trading mode; UNSPECIFIED returns all positions.
     *
     * @generated from field: xstockstrat.common.v1.TradingMode trading_mode = 3;
     */
    tradingMode: TradingMode;
    /**
     * @generated from field: optional string account_id = 4;
     */
    accountId?: string | undefined;
    /**
     * Additive filters (feature 056). Empty symbol / UNSPECIFIED side = no narrowing.
     *
     * exact-match symbol filter; "" = all symbols
     *
     * @generated from field: string symbol = 5;
     */
    symbol: string;
    /**
     * long/short filter derived from qty sign
     *
     * @generated from field: xstockstrat.portfolio.v1.PositionSide side = 6;
     */
    side: PositionSide;
};
/**
 * Describes the message xstockstrat.portfolio.v1.ListPositionsRequest.
 * Use `create(ListPositionsRequestSchema)` to create a new message.
 */
export declare const ListPositionsRequestSchema: GenMessage<ListPositionsRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.ListPositionsResponse
 */
export type ListPositionsResponse = Message<"xstockstrat.portfolio.v1.ListPositionsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.portfolio.v1.Position positions = 1;
     */
    positions: Position[];
    /**
     * @generated from field: xstockstrat.common.v1.PageResponse page = 2;
     */
    page?: PageResponse | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.ListPositionsResponse.
 * Use `create(ListPositionsResponseSchema)` to create a new message.
 */
export declare const ListPositionsResponseSchema: GenMessage<ListPositionsResponse>;
/**
 * @generated from message xstockstrat.portfolio.v1.GetPnLRequest
 */
export type GetPnLRequest = Message<"xstockstrat.portfolio.v1.GetPnLRequest"> & {
    /**
     * DEPRECATED: caller identity resolved from the x-user-id header; body value ignored.
     *
     * @generated from field: string user_id = 1 [deprecated = true];
     * @deprecated
     */
    userId: string;
    /**
     * @generated from field: xstockstrat.common.v1.TimeRange range = 2;
     */
    range?: TimeRange | undefined;
    /**
     * Filter by trading mode. UNSPECIFIED is answered only when the rows it sums have one mode;
     * otherwise InvalidArgument. Paper and live are never summed.
     *
     * @generated from field: xstockstrat.common.v1.TradingMode trading_mode = 3;
     */
    tradingMode: TradingMode;
    /**
     * @generated from field: optional string account_id = 4;
     */
    accountId?: string | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.GetPnLRequest.
 * Use `create(GetPnLRequestSchema)` to create a new message.
 */
export declare const GetPnLRequestSchema: GenMessage<GetPnLRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.GetSnapshotRequest
 */
export type GetSnapshotRequest = Message<"xstockstrat.portfolio.v1.GetSnapshotRequest"> & {
    /**
     * @generated from field: string portfolio_id = 1;
     */
    portfolioId: string;
    /**
     * @generated from field: google.protobuf.Timestamp at_time = 2;
     */
    atTime?: Timestamp | undefined;
    /**
     * @generated from field: optional string account_id = 3;
     */
    accountId?: string | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.GetSnapshotRequest.
 * Use `create(GetSnapshotRequestSchema)` to create a new message.
 */
export declare const GetSnapshotRequestSchema: GenMessage<GetSnapshotRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.StreamPortfolioUpdatesRequest
 */
export type StreamPortfolioUpdatesRequest = Message<"xstockstrat.portfolio.v1.StreamPortfolioUpdatesRequest"> & {
    /**
     * DEPRECATED: caller identity resolved from the x-user-id header; body value ignored.
     *
     * @generated from field: string user_id = 1 [deprecated = true];
     * @deprecated
     */
    userId: string;
    /**
     * Filter by trading mode; UNSPECIFIED streams all modes.
     *
     * @generated from field: xstockstrat.common.v1.TradingMode trading_mode = 2;
     */
    tradingMode: TradingMode;
    /**
     * @generated from field: optional string account_id = 3;
     */
    accountId?: string | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.StreamPortfolioUpdatesRequest.
 * Use `create(StreamPortfolioUpdatesRequestSchema)` to create a new message.
 */
export declare const StreamPortfolioUpdatesRequestSchema: GenMessage<StreamPortfolioUpdatesRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.ListPortfoliosRequest
 */
export type ListPortfoliosRequest = Message<"xstockstrat.portfolio.v1.ListPortfoliosRequest"> & {
    /**
     * @generated from field: optional string account_id = 1;
     */
    accountId?: string | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.ListPortfoliosRequest.
 * Use `create(ListPortfoliosRequestSchema)` to create a new message.
 */
export declare const ListPortfoliosRequestSchema: GenMessage<ListPortfoliosRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.ListPortfoliosResponse
 */
export type ListPortfoliosResponse = Message<"xstockstrat.portfolio.v1.ListPortfoliosResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.portfolio.v1.Portfolio portfolios = 1;
     */
    portfolios: Portfolio[];
};
/**
 * Describes the message xstockstrat.portfolio.v1.ListPortfoliosResponse.
 * Use `create(ListPortfoliosResponseSchema)` to create a new message.
 */
export declare const ListPortfoliosResponseSchema: GenMessage<ListPortfoliosResponse>;
/**
 * A (symbol, strategy) binding — a ready-made Universe candidate (feature 097).
 *
 * @generated from message xstockstrat.portfolio.v1.WatchlistBinding
 */
export type WatchlistBinding = Message<"xstockstrat.portfolio.v1.WatchlistBinding"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * "" = unbound (kept as a bare watched symbol)
     *
     * @generated from field: string strategy_id = 2;
     */
    strategyId: string;
    /**
     * Entry provenance (feature 127); first-writer-wins under ON CONFLICT DO NOTHING.
     * Unspecified on read → treat as MANUAL.
     *
     * @generated from field: xstockstrat.portfolio.v1.WatchlistEntrySource source = 3;
     */
    source: WatchlistEntrySource;
    /**
     * Server-set, output only; presence means flagged delisted.
     *
     * @generated from field: xstockstrat.common.v1.DelistedState delisted = 4;
     */
    delisted?: DelistedState | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.WatchlistBinding.
 * Use `create(WatchlistBindingSchema)` to create a new message.
 */
export declare const WatchlistBindingSchema: GenMessage<WatchlistBinding>;
/**
 * A symbol refused by a watchlist write because marketdata reports it unservable (feature 282).
 *
 * @generated from message xstockstrat.portfolio.v1.RefusedSymbol
 */
export type RefusedSymbol = Message<"xstockstrat.portfolio.v1.RefusedSymbol"> & {
    /**
     * @generated from field: string symbol = 1;
     */
    symbol: string;
    /**
     * @generated from field: xstockstrat.common.v1.UnservableReason reason = 2;
     */
    reason: UnservableReason;
};
/**
 * Describes the message xstockstrat.portfolio.v1.RefusedSymbol.
 * Use `create(RefusedSymbolSchema)` to create a new message.
 */
export declare const RefusedSymbolSchema: GenMessage<RefusedSymbol>;
/**
 * Watchlist (feature 058) — a mode-agnostic, user-owned named set of symbols.
 *
 * @generated from message xstockstrat.portfolio.v1.Watchlist
 */
export type Watchlist = Message<"xstockstrat.portfolio.v1.Watchlist"> & {
    /**
     * @generated from field: string watchlist_id = 1;
     */
    watchlistId: string;
    /**
     * @generated from field: string user_id = 2;
     */
    userId: string;
    /**
     * @generated from field: string name = 3;
     */
    name: string;
    /**
     * @generated from field: string description = 4;
     */
    description: string;
    /**
     * DEPRECATED (feature 097): the flat mirror of `bindings`, kept readable for old clients (FR-6).
     *
     * @generated from field: repeated string symbols = 5 [deprecated = true];
     * @deprecated
     */
    symbols: string[];
    /**
     * @generated from field: google.protobuf.Timestamp created_at = 6;
     */
    createdAt?: Timestamp | undefined;
    /**
     * @generated from field: google.protobuf.Timestamp updated_at = 7;
     */
    updatedAt?: Timestamp | undefined;
    /**
     * Authoritative (symbol, strategy) shape (feature 097); when present it supersedes `symbols`.
     *
     * @generated from field: repeated xstockstrat.portfolio.v1.WatchlistBinding bindings = 8;
     */
    bindings: WatchlistBinding[];
    /**
     * System-managed signals watchlist (feature 127), identified by this flag (not by name).
     * Delete-protected (FR-7/FR-8); one per user.
     *
     * @generated from field: bool system_managed = 9;
     */
    systemManaged: boolean;
    /**
     * Watchlist-level default strategy (feature 170): stamped onto newly-added, otherwise-unbound
     * MANUAL symbols at add time only — no retroactive rebind, no read-time fallback. "" = none.
     *
     * @generated from field: string default_strategy_id = 10;
     */
    defaultStrategyId: string;
};
/**
 * Describes the message xstockstrat.portfolio.v1.Watchlist.
 * Use `create(WatchlistSchema)` to create a new message.
 */
export declare const WatchlistSchema: GenMessage<Watchlist>;
/**
 * user_id is intentionally absent from all request messages — ownership is taken
 * from the propagated x-user-id header server-side (FR-2), never from the wire.
 *
 * @generated from message xstockstrat.portfolio.v1.CreateWatchlistRequest
 */
export type CreateWatchlistRequest = Message<"xstockstrat.portfolio.v1.CreateWatchlistRequest"> & {
    /**
     * @generated from field: string name = 1;
     */
    name: string;
    /**
     * @generated from field: string description = 2;
     */
    description: string;
    /**
     * @generated from field: repeated string symbols = 3;
     */
    symbols: string[];
    /**
     * When present, authoritative (feature 097); legacy `symbols` remains accepted (unbound).
     *
     * @generated from field: repeated xstockstrat.portfolio.v1.WatchlistBinding bindings = 4;
     */
    bindings: WatchlistBinding[];
    /**
     * Watchlist-level default strategy (feature 170) applied to initial bare/MANUAL symbols at
     * creation. "" = none.
     *
     * @generated from field: string default_strategy_id = 5;
     */
    defaultStrategyId: string;
};
/**
 * Describes the message xstockstrat.portfolio.v1.CreateWatchlistRequest.
 * Use `create(CreateWatchlistRequestSchema)` to create a new message.
 */
export declare const CreateWatchlistRequestSchema: GenMessage<CreateWatchlistRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.CreateWatchlistResponse
 */
export type CreateWatchlistResponse = Message<"xstockstrat.portfolio.v1.CreateWatchlistResponse"> & {
    /**
     * @generated from field: xstockstrat.portfolio.v1.Watchlist watchlist = 1;
     */
    watchlist?: Watchlist | undefined;
    /**
     * Symbols not newly added because unservable (feature 282); the rest were stored.
     *
     * @generated from field: repeated xstockstrat.portfolio.v1.RefusedSymbol refused_symbols = 2;
     */
    refusedSymbols: RefusedSymbol[];
};
/**
 * Describes the message xstockstrat.portfolio.v1.CreateWatchlistResponse.
 * Use `create(CreateWatchlistResponseSchema)` to create a new message.
 */
export declare const CreateWatchlistResponseSchema: GenMessage<CreateWatchlistResponse>;
/**
 * @generated from message xstockstrat.portfolio.v1.GetWatchlistRequest
 */
export type GetWatchlistRequest = Message<"xstockstrat.portfolio.v1.GetWatchlistRequest"> & {
    /**
     * @generated from field: string watchlist_id = 1;
     */
    watchlistId: string;
};
/**
 * Describes the message xstockstrat.portfolio.v1.GetWatchlistRequest.
 * Use `create(GetWatchlistRequestSchema)` to create a new message.
 */
export declare const GetWatchlistRequestSchema: GenMessage<GetWatchlistRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.GetWatchlistResponse
 */
export type GetWatchlistResponse = Message<"xstockstrat.portfolio.v1.GetWatchlistResponse"> & {
    /**
     * @generated from field: xstockstrat.portfolio.v1.Watchlist watchlist = 1;
     */
    watchlist?: Watchlist | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.GetWatchlistResponse.
 * Use `create(GetWatchlistResponseSchema)` to create a new message.
 */
export declare const GetWatchlistResponseSchema: GenMessage<GetWatchlistResponse>;
/**
 * @generated from message xstockstrat.portfolio.v1.ListWatchlistsRequest
 */
export type ListWatchlistsRequest = Message<"xstockstrat.portfolio.v1.ListWatchlistsRequest"> & {
    /**
     * @generated from field: xstockstrat.common.v1.PageRequest page = 1;
     */
    page?: PageRequest | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.ListWatchlistsRequest.
 * Use `create(ListWatchlistsRequestSchema)` to create a new message.
 */
export declare const ListWatchlistsRequestSchema: GenMessage<ListWatchlistsRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.ListWatchlistsResponse
 */
export type ListWatchlistsResponse = Message<"xstockstrat.portfolio.v1.ListWatchlistsResponse"> & {
    /**
     * @generated from field: repeated xstockstrat.portfolio.v1.Watchlist watchlists = 1;
     */
    watchlists: Watchlist[];
    /**
     * @generated from field: xstockstrat.common.v1.PageResponse page = 2;
     */
    page?: PageResponse | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.ListWatchlistsResponse.
 * Use `create(ListWatchlistsResponseSchema)` to create a new message.
 */
export declare const ListWatchlistsResponseSchema: GenMessage<ListWatchlistsResponse>;
/**
 * Replace semantics for name/description/symbols per FR-1 when `update_mask` is UNSET. When
 * `update_mask` IS set (feature 170), this is a PARTIAL update: only masked paths of
 * {name, description, default_strategy_id} are written; bindings are left untouched.
 *
 * @generated from message xstockstrat.portfolio.v1.UpdateWatchlistRequest
 */
export type UpdateWatchlistRequest = Message<"xstockstrat.portfolio.v1.UpdateWatchlistRequest"> & {
    /**
     * @generated from field: string watchlist_id = 1;
     */
    watchlistId: string;
    /**
     * @generated from field: string name = 2;
     */
    name: string;
    /**
     * @generated from field: string description = 3;
     */
    description: string;
    /**
     * @generated from field: repeated string symbols = 4;
     */
    symbols: string[];
    /**
     * When present, authoritative (feature 097); legacy `symbols` remains accepted (unbound).
     *
     * @generated from field: repeated xstockstrat.portfolio.v1.WatchlistBinding bindings = 5;
     */
    bindings: WatchlistBinding[];
    /**
     * Watchlist-level default strategy (feature 170). Only written on the masked path (requires
     * `update_mask` to name "default_strategy_id"); a no-mask request carrying this → InvalidArgument.
     *
     * @generated from field: string default_strategy_id = 6;
     */
    defaultStrategyId: string;
    /**
     * Partial-update mask (feature 170). Unset/absent = legacy replace-all of name/description/bindings.
     * Present = write only the masked paths; allowed paths: {name, description, default_strategy_id}.
     *
     * @generated from field: google.protobuf.FieldMask update_mask = 7;
     */
    updateMask?: FieldMask | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.UpdateWatchlistRequest.
 * Use `create(UpdateWatchlistRequestSchema)` to create a new message.
 */
export declare const UpdateWatchlistRequestSchema: GenMessage<UpdateWatchlistRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.UpdateWatchlistResponse
 */
export type UpdateWatchlistResponse = Message<"xstockstrat.portfolio.v1.UpdateWatchlistResponse"> & {
    /**
     * @generated from field: xstockstrat.portfolio.v1.Watchlist watchlist = 1;
     */
    watchlist?: Watchlist | undefined;
    /**
     * Symbols not newly added because unservable (feature 282); the rest were stored.
     *
     * @generated from field: repeated xstockstrat.portfolio.v1.RefusedSymbol refused_symbols = 2;
     */
    refusedSymbols: RefusedSymbol[];
};
/**
 * Describes the message xstockstrat.portfolio.v1.UpdateWatchlistResponse.
 * Use `create(UpdateWatchlistResponseSchema)` to create a new message.
 */
export declare const UpdateWatchlistResponseSchema: GenMessage<UpdateWatchlistResponse>;
/**
 * @generated from message xstockstrat.portfolio.v1.DeleteWatchlistRequest
 */
export type DeleteWatchlistRequest = Message<"xstockstrat.portfolio.v1.DeleteWatchlistRequest"> & {
    /**
     * @generated from field: string watchlist_id = 1;
     */
    watchlistId: string;
};
/**
 * Describes the message xstockstrat.portfolio.v1.DeleteWatchlistRequest.
 * Use `create(DeleteWatchlistRequestSchema)` to create a new message.
 */
export declare const DeleteWatchlistRequestSchema: GenMessage<DeleteWatchlistRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.DeleteWatchlistResponse
 */
export type DeleteWatchlistResponse = Message<"xstockstrat.portfolio.v1.DeleteWatchlistResponse"> & {};
/**
 * Describes the message xstockstrat.portfolio.v1.DeleteWatchlistResponse.
 * Use `create(DeleteWatchlistResponseSchema)` to create a new message.
 */
export declare const DeleteWatchlistResponseSchema: GenMessage<DeleteWatchlistResponse>;
/**
 * Dated signal backing a SIGNAL add (feature 281). Accepted only with valid_until set (seconds > 0)
 * and signal_id > 0; open-ended signals send no provenance (the entry is then never pruned).
 *
 * @generated from message xstockstrat.portfolio.v1.WatchlistSignalProvenance
 */
export type WatchlistSignalProvenance = Message<"xstockstrat.portfolio.v1.WatchlistSignalProvenance"> & {
    /**
     * @generated from field: int64 signal_id = 1;
     */
    signalId: bigint;
    /**
     * @generated from field: google.protobuf.Timestamp valid_until = 2;
     */
    validUntil?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.WatchlistSignalProvenance.
 * Use `create(WatchlistSignalProvenanceSchema)` to create a new message.
 */
export declare const WatchlistSignalProvenanceSchema: GenMessage<WatchlistSignalProvenance>;
/**
 * @generated from message xstockstrat.portfolio.v1.AddWatchlistSymbolsRequest
 */
export type AddWatchlistSymbolsRequest = Message<"xstockstrat.portfolio.v1.AddWatchlistSymbolsRequest"> & {
    /**
     * @generated from field: string watchlist_id = 1;
     */
    watchlistId: string;
    /**
     * @generated from field: repeated string symbols = 2;
     */
    symbols: string[];
    /**
     * When present, authoritative (feature 097); legacy `symbols` remains accepted (unbound).
     *
     * @generated from field: repeated xstockstrat.portfolio.v1.WatchlistBinding bindings = 3;
     */
    bindings: WatchlistBinding[];
    /**
     * System-managed list + exactly one SIGNAL binding only; otherwise InvalidArgument.
     *
     * @generated from field: xstockstrat.portfolio.v1.WatchlistSignalProvenance signal_provenance = 4;
     */
    signalProvenance?: WatchlistSignalProvenance | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.AddWatchlistSymbolsRequest.
 * Use `create(AddWatchlistSymbolsRequestSchema)` to create a new message.
 */
export declare const AddWatchlistSymbolsRequestSchema: GenMessage<AddWatchlistSymbolsRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.AddWatchlistSymbolsResponse
 */
export type AddWatchlistSymbolsResponse = Message<"xstockstrat.portfolio.v1.AddWatchlistSymbolsResponse"> & {
    /**
     * @generated from field: xstockstrat.portfolio.v1.Watchlist watchlist = 1;
     */
    watchlist?: Watchlist | undefined;
    /**
     * Symbols not newly added because unservable (feature 282); the rest were stored.
     *
     * @generated from field: repeated xstockstrat.portfolio.v1.RefusedSymbol refused_symbols = 2;
     */
    refusedSymbols: RefusedSymbol[];
};
/**
 * Describes the message xstockstrat.portfolio.v1.AddWatchlistSymbolsResponse.
 * Use `create(AddWatchlistSymbolsResponseSchema)` to create a new message.
 */
export declare const AddWatchlistSymbolsResponseSchema: GenMessage<AddWatchlistSymbolsResponse>;
/**
 * @generated from message xstockstrat.portfolio.v1.RemoveWatchlistSymbolsRequest
 */
export type RemoveWatchlistSymbolsRequest = Message<"xstockstrat.portfolio.v1.RemoveWatchlistSymbolsRequest"> & {
    /**
     * @generated from field: string watchlist_id = 1;
     */
    watchlistId: string;
    /**
     * @generated from field: repeated string symbols = 2;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.portfolio.v1.RemoveWatchlistSymbolsRequest.
 * Use `create(RemoveWatchlistSymbolsRequestSchema)` to create a new message.
 */
export declare const RemoveWatchlistSymbolsRequestSchema: GenMessage<RemoveWatchlistSymbolsRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.RemoveWatchlistSymbolsResponse
 */
export type RemoveWatchlistSymbolsResponse = Message<"xstockstrat.portfolio.v1.RemoveWatchlistSymbolsResponse"> & {
    /**
     * @generated from field: xstockstrat.portfolio.v1.Watchlist watchlist = 1;
     */
    watchlist?: Watchlist | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.RemoveWatchlistSymbolsResponse.
 * Use `create(RemoveWatchlistSymbolsResponseSchema)` to create a new message.
 */
export declare const RemoveWatchlistSymbolsResponseSchema: GenMessage<RemoveWatchlistSymbolsResponse>;
/**
 * user_id intentionally absent — ownership from the x-user-id header (feature 127, FR-2).
 *
 * @generated from message xstockstrat.portfolio.v1.EnsureSignalWatchlistRequest
 */
export type EnsureSignalWatchlistRequest = Message<"xstockstrat.portfolio.v1.EnsureSignalWatchlistRequest"> & {};
/**
 * Describes the message xstockstrat.portfolio.v1.EnsureSignalWatchlistRequest.
 * Use `create(EnsureSignalWatchlistRequestSchema)` to create a new message.
 */
export declare const EnsureSignalWatchlistRequestSchema: GenMessage<EnsureSignalWatchlistRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.EnsureSignalWatchlistResponse
 */
export type EnsureSignalWatchlistResponse = Message<"xstockstrat.portfolio.v1.EnsureSignalWatchlistResponse"> & {
    /**
     * @generated from field: xstockstrat.portfolio.v1.Watchlist watchlist = 1;
     */
    watchlist?: Watchlist | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.EnsureSignalWatchlistResponse.
 * Use `create(EnsureSignalWatchlistResponseSchema)` to create a new message.
 */
export declare const EnsureSignalWatchlistResponseSchema: GenMessage<EnsureSignalWatchlistResponse>;
/**
 * Empty — the enumeration spans all users; ownership/scoping does not apply (feature 154).
 *
 * @generated from message xstockstrat.portfolio.v1.ListAllWatchlistSymbolsRequest
 */
export type ListAllWatchlistSymbolsRequest = Message<"xstockstrat.portfolio.v1.ListAllWatchlistSymbolsRequest"> & {};
/**
 * Describes the message xstockstrat.portfolio.v1.ListAllWatchlistSymbolsRequest.
 * Use `create(ListAllWatchlistSymbolsRequestSchema)` to create a new message.
 */
export declare const ListAllWatchlistSymbolsRequestSchema: GenMessage<ListAllWatchlistSymbolsRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.ListAllWatchlistSymbolsResponse
 */
export type ListAllWatchlistSymbolsResponse = Message<"xstockstrat.portfolio.v1.ListAllWatchlistSymbolsResponse"> & {
    /**
     * Distinct, sorted bare symbols across all users' watchlists (bindings collapsed).
     *
     * @generated from field: repeated string symbols = 1;
     */
    symbols: string[];
};
/**
 * Describes the message xstockstrat.portfolio.v1.ListAllWatchlistSymbolsResponse.
 * Use `create(ListAllWatchlistSymbolsResponseSchema)` to create a new message.
 */
export declare const ListAllWatchlistSymbolsResponseSchema: GenMessage<ListAllWatchlistSymbolsResponse>;
/**
 * user_id intentionally absent — ownership from the x-user-id header (feature 167).
 *
 * @generated from message xstockstrat.portfolio.v1.UpdateWatchlistBindingRequest
 */
export type UpdateWatchlistBindingRequest = Message<"xstockstrat.portfolio.v1.UpdateWatchlistBindingRequest"> & {
    /**
     * @generated from field: string watchlist_id = 1;
     */
    watchlistId: string;
    /**
     * @generated from field: string symbol = 2;
     */
    symbol: string;
    /**
     * "" = unbind this one row (matches WatchlistBinding.strategy_id)
     *
     * @generated from field: string strategy_id = 3;
     */
    strategyId: string;
};
/**
 * Describes the message xstockstrat.portfolio.v1.UpdateWatchlistBindingRequest.
 * Use `create(UpdateWatchlistBindingRequestSchema)` to create a new message.
 */
export declare const UpdateWatchlistBindingRequestSchema: GenMessage<UpdateWatchlistBindingRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.UpdateWatchlistBindingResponse
 */
export type UpdateWatchlistBindingResponse = Message<"xstockstrat.portfolio.v1.UpdateWatchlistBindingResponse"> & {
    /**
     * the updated binding (symbol/strategy_id/source)
     *
     * @generated from field: xstockstrat.portfolio.v1.WatchlistBinding binding = 1;
     */
    binding?: WatchlistBinding | undefined;
    /**
     * list-level watchlists.updated_at, bumped in-tx
     *
     * @generated from field: google.protobuf.Timestamp updated_at = 2;
     */
    updatedAt?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.UpdateWatchlistBindingResponse.
 * Use `create(UpdateWatchlistBindingResponseSchema)` to create a new message.
 */
export declare const UpdateWatchlistBindingResponseSchema: GenMessage<UpdateWatchlistBindingResponse>;
/**
 * user_id intentionally absent — ownership from the x-user-id header (feature 170).
 *
 * @generated from message xstockstrat.portfolio.v1.UpdateWatchlistBindingsRequest
 */
export type UpdateWatchlistBindingsRequest = Message<"xstockstrat.portfolio.v1.UpdateWatchlistBindingsRequest"> & {
    /**
     * @generated from field: string watchlist_id = 1;
     */
    watchlistId: string;
    /**
     * deduped/normalized server-side; empty → InvalidArgument
     *
     * @generated from field: repeated string symbols = 2;
     */
    symbols: string[];
    /**
     * "" = unbind the whole set (matches WatchlistBinding.strategy_id)
     *
     * @generated from field: string strategy_id = 3;
     */
    strategyId: string;
};
/**
 * Describes the message xstockstrat.portfolio.v1.UpdateWatchlistBindingsRequest.
 * Use `create(UpdateWatchlistBindingsRequestSchema)` to create a new message.
 */
export declare const UpdateWatchlistBindingsRequestSchema: GenMessage<UpdateWatchlistBindingsRequest>;
/**
 * @generated from message xstockstrat.portfolio.v1.UpdateWatchlistBindingsResponse
 */
export type UpdateWatchlistBindingsResponse = Message<"xstockstrat.portfolio.v1.UpdateWatchlistBindingsResponse"> & {
    /**
     * changed rows only (symbol/strategy_id/source)
     *
     * @generated from field: repeated xstockstrat.portfolio.v1.WatchlistBinding bindings = 1;
     */
    bindings: WatchlistBinding[];
    /**
     * list-level watchlists.updated_at, bumped in-tx
     *
     * @generated from field: google.protobuf.Timestamp updated_at = 2;
     */
    updatedAt?: Timestamp | undefined;
};
/**
 * Describes the message xstockstrat.portfolio.v1.UpdateWatchlistBindingsResponse.
 * Use `create(UpdateWatchlistBindingsResponseSchema)` to create a new message.
 */
export declare const UpdateWatchlistBindingsResponseSchema: GenMessage<UpdateWatchlistBindingsResponse>;
/**
 * A risk cue surfaced on the Exposure surface (feature 083). Closed set → enum (C-04).
 *
 * @generated from enum xstockstrat.portfolio.v1.PositionRiskFlag
 */
export declare enum PositionRiskFlag {
    /**
     * @generated from enum value: POSITION_RISK_FLAG_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * a buy signal is live for this held symbol
     *
     * @generated from enum value: POSITION_RISK_FLAG_ADD_SIGNAL = 1;
     */
    ADD_SIGNAL = 1,
    /**
     * a sell signal is live for this held symbol
     *
     * @generated from enum value: POSITION_RISK_FLAG_REDUCE_SIGNAL = 2;
     */
    REDUCE_SIGNAL = 2,
    /**
     * stop-distance within the near threshold
     *
     * @generated from enum value: POSITION_RISK_FLAG_STOP_NEAR = 3;
     */
    STOP_NEAR = 3
}
/**
 * Describes the enum xstockstrat.portfolio.v1.PositionRiskFlag.
 */
export declare const PositionRiskFlagSchema: GenEnum<PositionRiskFlag>;
/**
 * PositionSource indicates how a position was seeded (feature 163 — snapshot-offline-positions).
 * Per-symbol: ORDERS = built purely from confirmed fills; BASELINE = snapshot-seeded with no
 * post-T0 fills; MIXED = baseline-seeded with ≥1 post-T0 fill folded in.
 *
 * @generated from enum xstockstrat.portfolio.v1.PositionSource
 */
export declare enum PositionSource {
    /**
     * @generated from enum value: POSITION_SOURCE_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: POSITION_SOURCE_ORDERS = 1;
     */
    ORDERS = 1,
    /**
     * @generated from enum value: POSITION_SOURCE_BASELINE = 2;
     */
    BASELINE = 2,
    /**
     * @generated from enum value: POSITION_SOURCE_MIXED = 3;
     */
    MIXED = 3
}
/**
 * Describes the enum xstockstrat.portfolio.v1.PositionSource.
 */
export declare const PositionSourceSchema: GenEnum<PositionSource>;
/**
 * MarkSource is the provenance of a position's current_price (feature 240).
 *
 * @generated from enum xstockstrat.portfolio.v1.MarkSource
 */
export declare enum MarkSource {
    /**
     * @generated from enum value: MARK_SOURCE_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: MARK_SOURCE_QUOTE = 1;
     */
    QUOTE = 1,
    /**
     * @generated from enum value: MARK_SOURCE_LAST_CLOSE = 2;
     */
    LAST_CLOSE = 2,
    /**
     * @generated from enum value: MARK_SOURCE_BROKER = 3;
     */
    BROKER = 3,
    /**
     * @generated from enum value: MARK_SOURCE_NONE = 4;
     */
    NONE = 4
}
/**
 * Describes the enum xstockstrat.portfolio.v1.MarkSource.
 */
export declare const MarkSourceSchema: GenEnum<MarkSource>;
/**
 * PositionSide distinguishes a long (qty > 0) from a short (qty < 0) position.
 * Used only as an additive filter on ListPositionsRequest; the Position message itself
 * continues to carry signed qty.
 *
 * @generated from enum xstockstrat.portfolio.v1.PositionSide
 */
export declare enum PositionSide {
    /**
     * no side filter — return both long and short
     *
     * @generated from enum value: POSITION_SIDE_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * qty > 0
     *
     * @generated from enum value: POSITION_SIDE_LONG = 1;
     */
    LONG = 1,
    /**
     * qty < 0
     *
     * @generated from enum value: POSITION_SIDE_SHORT = 2;
     */
    SHORT = 2
}
/**
 * Describes the enum xstockstrat.portfolio.v1.PositionSide.
 */
export declare const PositionSideSchema: GenEnum<PositionSide>;
/**
 * Provenance of a watchlist entry (feature 127). Consumers default UNSPECIFIED→MANUAL.
 *
 * @generated from enum xstockstrat.portfolio.v1.WatchlistEntrySource
 */
export declare enum WatchlistEntrySource {
    /**
     * @generated from enum value: WATCHLIST_ENTRY_SOURCE_UNSPECIFIED = 0;
     */
    UNSPECIFIED = 0,
    /**
     * @generated from enum value: WATCHLIST_ENTRY_SOURCE_MANUAL = 1;
     */
    MANUAL = 1,
    /**
     * @generated from enum value: WATCHLIST_ENTRY_SOURCE_SIGNAL = 2;
     */
    SIGNAL = 2
}
/**
 * Describes the enum xstockstrat.portfolio.v1.WatchlistEntrySource.
 */
export declare const WatchlistEntrySourceSchema: GenEnum<WatchlistEntrySource>;
/**
 * @generated from service xstockstrat.portfolio.v1.PortfolioService
 */
export declare const PortfolioService: GenService<{
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.GetPortfolio
     */
    getPortfolio: {
        methodKind: "unary";
        input: typeof GetPortfolioRequestSchema;
        output: typeof PortfolioSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.GetPosition
     */
    getPosition: {
        methodKind: "unary";
        input: typeof GetPositionRequestSchema;
        output: typeof PositionSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.ListPositions
     */
    listPositions: {
        methodKind: "unary";
        input: typeof ListPositionsRequestSchema;
        output: typeof ListPositionsResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.GetPnL
     */
    getPnL: {
        methodKind: "unary";
        input: typeof GetPnLRequestSchema;
        output: typeof PnLResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.GetSnapshot
     */
    getSnapshot: {
        methodKind: "unary";
        input: typeof GetSnapshotRequestSchema;
        output: typeof PortfolioSnapshotSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.StreamPortfolioUpdates
     */
    streamPortfolioUpdates: {
        methodKind: "server_streaming";
        input: typeof StreamPortfolioUpdatesRequestSchema;
        output: typeof PortfolioSnapshotSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.ListPortfolios
     */
    listPortfolios: {
        methodKind: "unary";
        input: typeof ListPortfoliosRequestSchema;
        output: typeof ListPortfoliosResponseSchema;
    };
    /**
     * Watchlist management (feature 058). Additive — ownership is taken from the
     * propagated x-user-id header server-side, never from request fields.
     *
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.CreateWatchlist
     */
    createWatchlist: {
        methodKind: "unary";
        input: typeof CreateWatchlistRequestSchema;
        output: typeof CreateWatchlistResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.GetWatchlist
     */
    getWatchlist: {
        methodKind: "unary";
        input: typeof GetWatchlistRequestSchema;
        output: typeof GetWatchlistResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.ListWatchlists
     */
    listWatchlists: {
        methodKind: "unary";
        input: typeof ListWatchlistsRequestSchema;
        output: typeof ListWatchlistsResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.UpdateWatchlist
     */
    updateWatchlist: {
        methodKind: "unary";
        input: typeof UpdateWatchlistRequestSchema;
        output: typeof UpdateWatchlistResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.DeleteWatchlist
     */
    deleteWatchlist: {
        methodKind: "unary";
        input: typeof DeleteWatchlistRequestSchema;
        output: typeof DeleteWatchlistResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.AddWatchlistSymbols
     */
    addWatchlistSymbols: {
        methodKind: "unary";
        input: typeof AddWatchlistSymbolsRequestSchema;
        output: typeof AddWatchlistSymbolsResponseSchema;
    };
    /**
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.RemoveWatchlistSymbols
     */
    removeWatchlistSymbols: {
        methodKind: "unary";
        input: typeof RemoveWatchlistSymbolsRequestSchema;
        output: typeof RemoveWatchlistSymbolsResponseSchema;
    };
    /**
     * Find-or-create the caller's system_managed=true watchlist (feature 127).
     * Ownership is taken from the propagated x-user-id header; the request has no body (FR-2).
     *
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.EnsureSignalWatchlist
     */
    ensureSignalWatchlist: {
        methodKind: "unary";
        input: typeof EnsureSignalWatchlistRequestSchema;
        output: typeof EnsureSignalWatchlistResponseSchema;
    };
    /**
     * Cross-user enumeration (feature 154): the distinct union of watchlist symbols across
     * ALL users' watchlists — NOT scoped to the caller's x-user-id. Privileged: gated by the
     * x-internal-caller allow-list (grant `analysis-fundsignal`), not the admin x-access-scope
     * bit (PR #994) — a non-allow-listed caller gets PERMISSION_DENIED. Read-only; intended for
     * the fundamentals-signal producer's universe resolution.
     *
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.ListAllWatchlistSymbols
     */
    listAllWatchlistSymbols: {
        methodKind: "unary";
        input: typeof ListAllWatchlistSymbolsRequestSchema;
        output: typeof ListAllWatchlistSymbolsResponseSchema;
    };
    /**
     * Targeted single-symbol rebind (feature 167): change one binding's strategy_id via a single-row
     * UPDATE — no replace-all. Ownership from the propagated x-user-id header (server-side), never
     * from the request body. NOT_FOUND if the symbol is not in the watchlist.
     *
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.UpdateWatchlistBinding
     */
    updateWatchlistBinding: {
        methodKind: "unary";
        input: typeof UpdateWatchlistBindingRequestSchema;
        output: typeof UpdateWatchlistBindingResponseSchema;
    };
    /**
     * Atomic set-based rebind (feature 170): assign ONE strategy_id across a symbol set in a single
     * UPDATE ... WHERE symbol = ANY(...). All-or-nothing — an absent symbol → NOT_FOUND with zero
     * partial writes. Ownership from the x-user-id header; empty strategy_id unbinds the whole set.
     *
     * @generated from rpc xstockstrat.portfolio.v1.PortfolioService.UpdateWatchlistBindings
     */
    updateWatchlistBindings: {
        methodKind: "unary";
        input: typeof UpdateWatchlistBindingsRequestSchema;
        output: typeof UpdateWatchlistBindingsResponseSchema;
    };
}>;
