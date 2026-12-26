import { createQuery } from '@tanstack/svelte-query';
import type {
  OrderSide as PbOrderSide,
  OrderStatus as PbOrderStatus,
  OrderType as PbOrderType,
} from '@xstockstrat/proto/trading/v1/trading_pb';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import { toPbTradingMode, type AccountMode } from '@/lib/tradingMode';

type ListOrdersInput = Parameters<typeof tradingClient.listOrders>[0];

/** Filters ListOrders applies on the server; an absent one does not filter. */
export interface OrderFilters {
  symbol?: string;
  side?: PbOrderSide;
  orderType?: PbOrderType;
  status?: PbOrderStatus;
  accountId?: string;
  range?: ListOrdersInput['range'];
  pageSize?: number;
  pageToken?: string;
}

export function useOrders(
  args: () => {
    mode: AccountMode | null;
    selectedAccountId: string | null;
    filters?: OrderFilters;
  },
) {
  return createQuery(() => {
    const { mode, selectedAccountId, filters } = args();
    return {
      queryKey: ['orders', mode, selectedAccountId, filters],
      queryFn: () =>
        tradingClient.listOrders({
          tradingMode: toPbTradingMode(mode),
          page: { pageSize: filters?.pageSize ?? 50, pageToken: filters?.pageToken ?? '' },
          ...(filters?.symbol ? { symbol: filters.symbol } : {}),
          ...(filters?.side !== undefined ? { side: filters.side } : {}),
          ...(filters?.orderType !== undefined ? { orderType: filters.orderType } : {}),
          ...(filters?.accountId ? { accountId: filters.accountId } : {}),
          ...(filters?.status !== undefined ? { status: filters.status } : {}),
          ...(filters?.range ? { range: filters.range } : {}),
        }),
      enabled: mode !== null,
      refetchInterval: 5_000,
    };
  });
}

export function useOrder(orderId: () => string | null | undefined) {
  return createQuery(() => ({
    queryKey: ['order', orderId()],
    queryFn: () => tradingClient.getOrder({ orderId: orderId()! }),
    enabled: !!orderId(),
    refetchInterval: 5_000,
  }));
}
