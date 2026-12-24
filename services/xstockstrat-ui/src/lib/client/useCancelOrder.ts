import type { CancelOrderResponse } from '@xstockstrat/proto/trading/v1/trading_pb';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import { useInvalidatingMutation } from './useInvalidatingMutation';

type CancelOrderInput = Parameters<typeof tradingClient.cancelOrder>[0];

// The live CANCELED also arrives on the order stream, so the row changes without a reload.
export function useCancelOrder() {
  return useInvalidatingMutation<CancelOrderInput, CancelOrderResponse>(
    (req) => tradingClient.cancelOrder(req),
    (req) => (req.orderId ? [['orders'], ['order', req.orderId]] : [['orders']]),
  );
}
