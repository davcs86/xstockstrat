import { createQuery } from '@tanstack/svelte-query';
import { portfolioClient } from '@/lib/browserClients/portfolioClient';
import { tradingClient } from '@/lib/browserClients/tradingClient';

type BrokerAccount = Awaited<
  ReturnType<typeof tradingClient.listBrokerAccounts>
>['accounts'][number];
type Portfolio = Awaited<ReturnType<typeof portfolioClient.listPortfolios>>['portfolios'][number];

/** Every broker account, and the portfolios of `accountId` (of all accounts when it is empty). */
export function useAccountPortfolios(accountId: () => string) {
  return createQuery<{ accounts: BrokerAccount[]; portfolios: Portfolio[] }>(() => {
    const id = accountId();
    return {
      queryKey: ['acct-portfolios', id],
      queryFn: async () => {
        const [a, p] = await Promise.all([
          tradingClient.listBrokerAccounts({}),
          portfolioClient.listPortfolios(id ? { accountId: id } : {}),
        ]);
        return { accounts: a.accounts, portfolios: p.portfolios };
      },
      refetchInterval: 30_000,
    };
  });
}
