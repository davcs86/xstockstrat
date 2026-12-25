import { describe, expect, it } from 'vitest';
import { TradingMode as PbTradingMode } from '@xstockstrat/proto/common/v1/common_pb';
import { groupPortfoliosByMode, sumPortfolioTotals } from './portfolioTotals';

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

describe('groupPortfoliosByMode (feature 390)', () => {
  const figures = (accountId: string, equity: number, cash: number, totalPnl: number) => ({
    accountId,
    equity,
    cash,
    buyingPower: 0,
    dayPnl: 0,
    totalPnl,
  });
  const live = { ...figures('live-1', 1000, 400, 50), tradingMode: PbTradingMode.LIVE };
  const paper = { ...figures('paper-1', 100000, 60000, 2500), tradingMode: PbTradingMode.PAPER };
  const unknown = { ...figures('old-1', 7, 0, 0), tradingMode: PbTradingMode.UNSPECIFIED };
  const noOffline = () => false;

  it('totals paper and live apart and never together (@AC-35)', () => {
    const groups = groupPortfoliosByMode([live, paper]);
    expect(groups.map((g) => g.label)).toEqual(['Paper', 'Live']);
    const totals = Object.fromEntries(
      groups.map((g) => [g.key, sumPortfolioTotals(g.portfolios, noOffline)]),
    );
    expect(totals.live).toMatchObject({ equity: 1000, cash: 400, totalPnl: 50 });
    expect(totals.paper).toMatchObject({ equity: 100000, cash: 60000, totalPnl: 2500 });
    for (const t of Object.values(totals)) {
      expect([t.equity, t.cash, t.totalPnl]).not.toEqual([101000, 60400, 2550]);
    }
  });

  it('puts a portfolio of unknown mode in its own group (@AC-111)', () => {
    const groups = groupPortfoliosByMode([
      live,
      paper,
      unknown,
      { ...figures('old-2', 3, 0, 0), tradingMode: undefined },
    ]);
    expect(
      groups.map((g) => [g.label, sumPortfolioTotals(g.portfolios, noOffline).equity]),
    ).toEqual([
      ['Paper', 100000],
      ['Live', 1000],
      ['Mode unknown', 10],
    ]);
  });

  it('keeps realized P&L of a live and a paper offline account apart (@AC-22)', () => {
    const offline = (accountId: string, realizedPnl: number, tradingMode: PbTradingMode) => ({
      ...figures(accountId, 0, 0, 0),
      realizedPnl,
      tradingMode,
    });
    const groups = groupPortfoliosByMode([
      offline('schwab-manual', 100, PbTradingMode.LIVE),
      offline('paper-book', 250, PbTradingMode.PAPER),
    ]);
    const realized = groups.map((g) => sumPortfolioTotals(g.portfolios, () => true).realizedSince);
    expect(realized).toEqual([250, 100]);
    expect(realized).not.toContain(350);
  });

  it('returns no empty group', () => {
    expect(groupPortfoliosByMode([paper]).map((g) => g.key)).toEqual(['paper']);
    expect(groupPortfoliosByMode([])).toEqual([]);
  });
});
