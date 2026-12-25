import type { Order } from '@xstockstrat/proto/trading/v1/trading_pb';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import { useInvalidatingMutation } from './useInvalidatingMutation';

type ConfirmOrderInput = Parameters<typeof tradingClient.confirmOrder>[0];

// Offline accounts only. A confirmed fill changes orders, portfolios and positions.
export function useConfirmOrder() {
  return useInvalidatingMutation<ConfirmOrderInput, Order>(
    (req) => tradingClient.confirmOrder(req),
    (req) =>
      req.orderId
        ? [['orders'], ['order', req.orderId], ['portfolios'], ['positions']]
        : [['orders'], ['portfolios'], ['positions']],
    { meta: { errorHandled: true } },
  );
}
