import { describe, expect, it } from 'vitest';
import { TradingMode } from '@xstockstrat/proto/common/v1/common_pb';
import { groupByMode, sumPortfolioTotals } from './portfolioTotals';

describe('sumPortfolioTotals', () => {
  it('sums day/total over every account and realized/fees over offline accounts only (AC-30)', () => {
    const totals = sumPortfolioTotals(
      [
        {
          accountId: 'acc-1',
          equity: 16300,
          cash: 0,
          buyingPower: 0,
          dayPnl: 300,
          totalPnl: 1300,
          realizedPnl: 600,
          realizedPnlLifetime: 900,
          feesSinceSnapshot: 3,
          feesLifetime: 4.5,
        },
        {
          accountId: 'alp-1',
          equity: 10120,
          cash: 5000,
          buyingPower: 10000,
          dayPnl: 120,
          totalPnl: 500,
          realizedPnl: 50,
        },
      ],
      (id) => id === 'acc-1',
    );
    expect(totals).toEqual({
      equity: 26420,
      cash: 5000,
      buyingPower: 10000,
      dayPnl: 420,
      totalPnl: 1800,
      realizedSince: 600,
      realizedLifetime: 900,
      feesSince: 3,
      feesLifetime: 4.5,
      incomplete: false,
    });
  });

  it("excludes a degraded account's Day/Total/realized/fees but keeps its equity (AC-3)", () => {
    const totals = sumPortfolioTotals(
      [
        {
          accountId: 'acc-1',
          equity: 16300,
          cash: 0,
          buyingPower: 0,
          dayPnl: 0,
          totalPnl: 0,
          realizedPnl: 600,
          feesLifetime: 4.5,
          offlineStateUnavailable: true,
        },
        {
          accountId: 'alp-1',
          equity: 10120,
          cash: 5000,
          buyingPower: 10000,
          dayPnl: 120,
          totalPnl: 500,
        },
      ],
      (id) => id === 'acc-1',
    );
    expect(totals).toEqual({
      equity: 26420,
      cash: 5000,
      buyingPower: 10000,
      dayPnl: 120,
      totalPnl: 500,
      realizedSince: 0,
      realizedLifetime: 0,
      feesSince: 0,
      feesLifetime: 0,
      incomplete: true,
    });
  });

  it('treats unset optionals as 0', () => {
    const totals = sumPortfolioTotals(
      [{ accountId: 'acc-2', equity: 0, cash: 0, buyingPower: 0, dayPnl: 0, totalPnl: 0 }],
      () => true,
    );
    expect(totals.realizedSince).toBe(0);
    expect(totals.feesLifetime).toBe(0);
  });
});

describe('groupByMode (@AC-22, @AC-35, @AC-111)', () => {
  const figures = (accountId: string, equity: number, tradingMode?: TradingMode) => ({
    accountId,
    equity,
    cash: 0,
    buyingPower: 0,
    dayPnl: 0,
    totalPnl: 0,
    tradingMode,
  });

  it('keeps live, paper and unknown portfolios in separate groups, live first', () => {
    const groups = groupByMode([
      figures('paper-1', 100000, TradingMode.PAPER),
      figures('live-1', 1000, TradingMode.LIVE),
      figures('gone-1', 7, TradingMode.UNSPECIFIED),
      figures('paper-2', 5, TradingMode.PAPER),
      figures('gone-2', 1),
    ]);
    expect(groups.map((g) => [g.mode, g.label, g.portfolios.map((p) => p.accountId)])).toEqual([
      ['live', 'Live', ['live-1']],
      ['paper', 'Paper', ['paper-1', 'paper-2']],
      ['unknown', 'Mode unknown', ['gone-1', 'gone-2']],
    ]);
  });

  it('never yields one total across modes', () => {
    const groups = groupByMode([
      figures('paper-1', 100000, TradingMode.PAPER),
      figures('live-1', 1000, TradingMode.LIVE),
    ]);
    const equities = groups.map((g) => sumPortfolioTotals(g.portfolios, () => false).equity);
    expect(equities).toEqual([1000, 100000]);
  });

  it('leaves out a group with no portfolio', () => {
    expect(groupByMode([figures('paper-1', 1, TradingMode.PAPER)]).map((g) => g.mode)).toEqual([
      'paper',
    ]);
    expect(groupByMode([])).toEqual([]);
  });
});
