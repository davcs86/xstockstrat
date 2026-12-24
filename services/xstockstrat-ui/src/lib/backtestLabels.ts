import {
  BarAction,
  FillModel,
  FundamentalsGap,
  NoTradeReason,
  SizingMode,
} from '@xstockstrat/proto/analysis/v1/analysis_pb';

// Each map is a whole Record of its enum, so a new enum value fails the type check here.

/** A run row from before the field existed reads as the 0 sentinel, which is "Legacy". */
export const SIZING_MODE_LABEL: Record<SizingMode, string> = {
  [SizingMode.UNSPECIFIED]: 'Legacy',
  [SizingMode.LEGACY]: 'Legacy',
  [SizingMode.PORTFOLIO]: 'Portfolio',
};

export const FILL_MODEL_LABEL: Record<FillModel, string> = {
  [FillModel.UNSPECIFIED]: 'Legacy',
  [FillModel.SAME_BAR_CLOSE]: 'Same-bar close',
  [FillModel.NEXT_BAR_OPEN]: 'Next-bar open',
};

export const BAR_ACTION_LABEL: Record<BarAction, string> = {
  [BarAction.UNSPECIFIED]: '—',
  [BarAction.WARMUP]: 'Warm-up',
  [BarAction.HOLD_FLAT]: 'Flat',
  [BarAction.ENTER_LONG]: 'Buy',
  [BarAction.EXIT_LONG]: 'Sell',
  [BarAction.HOLD_LONG]: 'Hold',
};

const NO_TRADE_MESSAGE: Record<NoTradeReason, string> = {
  [NoTradeReason.UNSPECIFIED]: '',
  [NoTradeReason.ENTIRE_RANGE_WARMUP]:
    'No trades — the entire range was warm-up (not enough bars for the indicators to resolve). Widen the date range or shorten the indicator periods.',
  [NoTradeReason.ENTRY_NEVER_TRUE]:
    'No trades — the entry condition was never satisfied over this range. Check the indicator values below against your entry rule.',
  [NoTradeReason.INSUFFICIENT_CAPITAL]: 'No trades — insufficient capital to open a position.',
  [NoTradeReason.FORMULA_ERROR]:
    'No trades — a custom-formula component failed to execute over this range. Check the formula definition and its inputs.',
  [NoTradeReason.FUNDAMENTALS_UNAVAILABLE]:
    'No trades — this strategy requires fundamentals and this symbol has none usable in the range, so it was refused rather than evaluated.',
  [NoTradeReason.EVALUATION_FAILED]:
    'Not evaluated — an upstream service error or an unexpected error stopped this symbol from being evaluated. See the run warnings for the symbol and the error code.',
};

/** Why a symbol made no trade, or '' when it did; an ETF without fundamentals says so. */
export function noTradeMessage(reason: NoTradeReason, gap: FundamentalsGap): string {
  const message = NO_TRADE_MESSAGE[reason] ?? '';
  return message && gap === FundamentalsGap.ETF ? `${message} (ETF)` : message;
}
