import { describe, expect, it } from 'vitest';
import { fmtMetric, fmtNum, fmtRefreshed, needsUsdMark } from './dataExplorerFormat';

describe('dataExplorerFormat', () => {
  it('writes a number with two decimals at most', () => {
    expect(fmtNum(188.129)).toBe('188.13');
    expect(fmtNum(1234.5)).toBe('1,234.5');
  });

  it('writes a missing metric as a dash and a large one compactly', () => {
    expect(fmtMetric(null)).toBe('—');
    expect(fmtMetric(0)).toBe('0');
    expect(fmtMetric(3.02e12)).toBe('3.02T');
    expect(fmtMetric(31.4)).toBe('31.4');
  });

  it('writes a refresh time in UTC to the minute, or a dash', () => {
    expect(fmtRefreshed(undefined)).toBe('—');
    expect(fmtRefreshed(Date.UTC(2024, 4, 1, 13, 5))).toBe('2024-05-01 13:05 UTC');
  });

  it('marks only the USD-based metrics of a row in another currency', () => {
    expect(needsUsdMark('market_cap', 'CNY')).toBe(true);
    expect(needsUsdMark('price', 'CNY')).toBe(true);
    expect(needsUsdMark('pe_ratio', 'CNY')).toBe(false);
    expect(needsUsdMark('market_cap', 'USD')).toBe(false);
    expect(needsUsdMark('market_cap', '')).toBe(false);
  });
});
