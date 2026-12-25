import { describe, expect, it, vi } from 'vitest';

vi.mock('@/lib/browserClients/insightsMarketDataClient', () => ({ insightsMarketDataClient: {} }));

import {
  FUNDAMENTAL_METRICS,
  barsToCsv,
  historicalToCsv,
  latestBarMillis,
  latestFiledMillis,
  metricValue,
  snapshotToCsv,
  type Bar,
  type Fundamentals,
  type Period,
} from './useDataExplorer';

const ts = (iso: string) => ({ seconds: BigInt(Date.parse(iso) / 1000), nanos: 0 });
const metrics = {
  marketCap: 1,
  peRatio: 0,
  pbRatio: 3,
  dividendYield: 4,
  eps: 5,
  beta: 6,
  roe: 7,
  debtToEquity: 8,
  price: 9,
  yearHigh: 10,
  yearLow: 11,
};
const PE = FUNDAMENTAL_METRICS.find((m) => m.key === 'peRatio')!;

describe('metricValue', () => {
  it('keeps a real zero and blanks only what missing_metrics names (MARKETDATA-11)', () => {
    expect(metricValue({ ...metrics, missingMetrics: [] }, PE)).toBe(0);
    expect(metricValue({ ...metrics, missingMetrics: ['pe_ratio'] }, PE)).toBeNull();
  });
});

describe('CSV export', () => {
  it('writes one bar per line under the header', () => {
    const bars = [
      { time: ts('2026-01-02T00:00:00Z'), open: 1, high: 2, low: 0.5, close: 1.5, volume: 100n },
    ] as unknown as Bar[];
    expect(barsToCsv(bars)).toBe(
      'time,open,high,low,close,volume\n2026-01-02T00:00:00.000Z,1,2,0.5,1.5,100',
    );
  });

  it('leaves a missing metric blank in the snapshot row and carries currency and source', () => {
    const f = {
      ...metrics,
      symbol: 'AAPL',
      asOf: ts('2026-01-02T00:00:00Z'),
      currency: 'USD',
      source: 'edgar',
      missingMetrics: ['beta'],
    } as unknown as Fundamentals;
    const [header, row] = snapshotToCsv(f).split('\n');
    expect(header).toBe(
      'symbol,as_of,currency,source,market_cap,pe_ratio,pb_ratio,dividend_yield,eps,beta,roe,debt_to_equity,price,year_high,year_low',
    );
    expect(row).toBe('AAPL,2026-01-02T00:00:00.000Z,USD,edgar,1,0,3,4,5,,7,8,9,10,11');
  });

  it('writes one period per line with its period columns', () => {
    const p = {
      ...metrics,
      symbol: 'AAPL',
      fiscalPeriod: 'Q1 2026',
      periodType: 'quarterly',
      periodEnd: ts('2025-12-31T00:00:00Z'),
      filedDate: ts('2026-01-30T00:00:00Z'),
      currency: 'USD',
      source: 'edgar',
      missingMetrics: ['market_cap'],
    } as unknown as Period;
    const lines = historicalToCsv([p]).split('\n');
    expect(lines[0].startsWith('symbol,fiscal_period,period_type,period_end,filed_date,')).toBe(
      true,
    );
    expect(lines[1]).toBe(
      'AAPL,Q1 2026,quarterly,2025-12-31T00:00:00.000Z,2026-01-30T00:00:00.000Z,USD,edgar,,0,3,4,5,6,7,8,9,10,11',
    );
  });
});

describe('latest times', () => {
  it('answers the newest bar and the newest filing, and undefined for none', () => {
    const bars = [
      { time: ts('2026-01-02T00:00:00Z') },
      { time: ts('2026-01-05T00:00:00Z') },
      { time: undefined },
    ] as unknown as Bar[];
    expect(latestBarMillis(bars)).toBe(Date.parse('2026-01-05T00:00:00Z'));
    expect(latestBarMillis([])).toBeUndefined();
    const periods = [{ filedDate: ts('2026-01-30T00:00:00Z') }] as unknown as Period[];
    expect(latestFiledMillis(periods)).toBe(Date.parse('2026-01-30T00:00:00Z'));
    expect(latestFiledMillis([])).toBeUndefined();
  });
});
