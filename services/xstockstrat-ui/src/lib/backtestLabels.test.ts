import { describe, expect, it } from 'vitest';
import {
  FillModel,
  FundamentalsGap,
  NoTradeReason,
  SizingMode,
} from '@xstockstrat/proto/analysis/v1/analysis_pb';
import { FILL_MODEL_LABEL, SIZING_MODE_LABEL, noTradeMessage } from './backtestLabels';

describe('backtestLabels', () => {
  it('reads a run from before the field as Legacy', () => {
    expect(SIZING_MODE_LABEL[SizingMode.UNSPECIFIED]).toBe('Legacy');
    expect(SIZING_MODE_LABEL[SizingMode.PORTFOLIO]).toBe('Portfolio');
    expect(FILL_MODEL_LABEL[FillModel.UNSPECIFIED]).toBe('Legacy');
    expect(FILL_MODEL_LABEL[FillModel.NEXT_BAR_OPEN]).toBe('Next-bar open');
  });

  it('has no message for a symbol that traded', () => {
    expect(noTradeMessage(NoTradeReason.UNSPECIFIED, FundamentalsGap.ETF)).toBe('');
  });

  it('names every reason, and marks an ETF', () => {
    for (const reason of [
      NoTradeReason.ENTIRE_RANGE_WARMUP,
      NoTradeReason.ENTRY_NEVER_TRUE,
      NoTradeReason.INSUFFICIENT_CAPITAL,
      NoTradeReason.FORMULA_ERROR,
      NoTradeReason.FUNDAMENTALS_UNAVAILABLE,
      NoTradeReason.EVALUATION_FAILED,
    ]) {
      expect(noTradeMessage(reason, FundamentalsGap.UNSPECIFIED)).not.toBe('');
    }
    const refused = noTradeMessage(NoTradeReason.FUNDAMENTALS_UNAVAILABLE, FundamentalsGap.ETF);
    expect(refused).toContain('requires fundamentals');
    expect(refused.endsWith('(ETF)')).toBe(true);
  });
});
