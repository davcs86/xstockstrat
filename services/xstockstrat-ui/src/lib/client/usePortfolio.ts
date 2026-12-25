import { createQuery } from '@tanstack/svelte-query';
import { PositionSide } from '@xstockstrat/proto/portfolio/v1/portfolio_pb';
import { portfolioClient } from '@/lib/browserClients/portfolioClient';
import { isNotFoundError } from '@/lib/scoreDisplay';
import { toPbTradingMode, type AccountMode } from '@/lib/tradingMode';

/** Nothing is asked while the mode is unknown: an answer could mix paper and live money. */
type AccountScope = { mode: AccountMode | null; selectedAccountId: string | null };

export function usePortfolio(args: () => AccountScope) {
  return createQuery(() => {
    const { mode, selectedAccountId } = args();
    return {
      queryKey: ['portfolio', mode, selectedAccountId],
      queryFn: () =>
        portfolioClient.getPortfolio({
          tradingMode: toPbTradingMode(mode),
          ...(selectedAccountId ? { accountId: selectedAccountId } : {}),
        }),
      enabled: mode !== null,
      refetchInterval: 10_000,
    };
  });
}

export function usePortfolios(selectedAccountId: () => string | null) {
  return createQuery(() => {
    const accountId = selectedAccountId();
    return {
      queryKey: ['portfolios', accountId],
      queryFn: () => portfolioClient.listPortfolios(accountId ? { accountId } : {}),
      refetchInterval: 10_000,
    };
  });
}

export interface PositionFilters {
  symbol?: string;
  side?: PositionSide;
  pageToken?: string;
  pageSize?: number;
}

/** Open positions, paged and filtered on the server. A winners/losers filter is the page's, over `unrealizedPnl`. */
export function usePositions(args: () => AccountScope & { filters?: PositionFilters }) {
  return createQuery(() => {
    const { mode, selectedAccountId, filters = {} } = args();
    const { symbol = '', side = PositionSide.UNSPECIFIED, pageToken = '', pageSize = 25 } = filters;
    return {
      queryKey: ['positions', mode, selectedAccountId, symbol, side, pageToken, pageSize],
      queryFn: () =>
        portfolioClient.listPositions({
          tradingMode: toPbTradingMode(mode),
          ...(selectedAccountId ? { accountId: selectedAccountId } : {}),
          ...(symbol ? { symbol } : {}),
          side,
          page: { pageSize, pageToken },
        }),
      enabled: mode !== null,
      refetchInterval: 10_000,
    };
  });
}

type GetPositionResult = Awaited<ReturnType<typeof portfolioClient.getPosition>>;

/**
 * One broker-authoritative position (GetPosition), never a filter over the list, so its unrealized P&L ties
 * to the exposure list and the portfolio. A symbol not held answers NOT_FOUND: not retried, not polled.
 */
export function usePosition(args: () => AccountScope & { symbol: string }) {
  return createQuery<GetPositionResult, Error>(() => {
    const { symbol, mode, selectedAccountId } = args();
    return {
      queryKey: ['position', mode, selectedAccountId, symbol],
      enabled: !!symbol && mode !== null,
      queryFn: () =>
        portfolioClient.getPosition({
          tradingMode: toPbTradingMode(mode),
          symbol,
          ...(selectedAccountId ? { accountId: selectedAccountId } : {}),
        }),
      retry: (failureCount, err) => !isNotFoundError(err) && failureCount < 1,
      refetchInterval: (query) => (isNotFoundError(query.state.error) ? false : 10_000),
    };
  });
}
