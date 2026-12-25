import type { Order, OrderStatus as PbOrderStatus } from '@xstockstrat/proto/trading/v1/trading_pb';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import { reconnectingStream } from './stream.svelte';

/** StreamOrderUpdates merged by order id. The BFF takes the user from the session. */
export function useOrderUpdates(statusFilter: () => PbOrderStatus[] = () => []): {
  readonly updates: Record<string, Order>;
  readonly disconnected: boolean;
  readonly terminal: string | null;
} {
  let updates = $state.raw<Record<string, Order>>({});
  const stream = reconnectingStream<Order>(
    () => JSON.stringify(statusFilter()),
    (signal) => tradingClient.streamOrderUpdates({ statusFilter: statusFilter() }, { signal }),
    (order) => (updates = { ...updates, [order.orderId]: order }),
  );
  return {
    get updates() {
      return updates;
    },
    get disconnected() {
      return stream.disconnected;
    },
    get terminal() {
      return stream.terminal;
    },
  };
}
