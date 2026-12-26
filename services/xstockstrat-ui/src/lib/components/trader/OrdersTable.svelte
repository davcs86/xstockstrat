<script lang="ts">
  import { Alert, openDrawer } from '@hom3lab/tenant-kit-ui';
  import { OrderType, type Order } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { BASE_PATH_INSIGHTS } from '@/lib/basepath';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useCancelOrder } from '@/lib/client/useCancelOrder';
  import { useOrderUpdates } from '@/lib/client/useOrderUpdates.svelte';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import OrderSideBadge from '@/lib/components/OrderSideBadge.svelte';
  import OrderStatusBadge from '@/lib/components/OrderStatusBadge.svelte';
  import RowMenu from '@/lib/components/RowMenu.svelte';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { pickFresherOrder } from '@/lib/orderFreshness';
  import { TERMINAL_STATUSES, TYPE_LABEL, formatUsd, placedLabel } from '@/lib/orderShared';
  import { orderIsOffline, orderMode } from '@/lib/tradingMode';

  let {
    orders,
    isLoading = false,
    error = null,
    emptyLabel = 'No orders',
  }: { orders: Order[]; isLoading?: boolean; error?: Error | null; emptyLabel?: string } = $props();

  // A streamed record replaces the listed one unless the listed one is strictly newer.
  const live = useOrderUpdates();
  const cancel = useCancelOrder();
  const merged = $derived(orders.map((o) => pickFresherOrder(live.updates[o.orderId], o)));

  // The broker refuses or accepts a cancel itself; an offline record has no broker, so the switch decides here.
  const accounts = useAccountState();
  const cancelBlocked = (o: Order) =>
    !!accounts.switchBlockedReason &&
    !TERMINAL_STATUSES.has(o.status) &&
    orderMode(o.tradingMode) !== 'paper' &&
    orderIsOffline(o, accounts.accountOf(o.accountId));

  const typeLabel = (o: Order) => {
    const name = OrderType[o.orderType] ?? 'UNKNOWN';
    return TYPE_LABEL[name] ?? name;
  };

  const columns: Column<Order>[] = [
    { key: 'symbol', header: 'Symbol', sort: (a, b) => a.symbol.localeCompare(b.symbol) },
    { key: 'side', header: 'Side' },
    { key: 'type', header: 'Type', value: typeLabel },
    {
      key: 'qty',
      header: 'Qty',
      numeric: true,
      value: (o) => String(o.qty),
      sort: (a, b) => a.qty - b.qty,
    },
    { key: 'filled', header: 'Filled', numeric: true, value: (o) => String(o.filledQty ?? 0) },
    {
      key: 'avgPrice',
      header: 'Avg Price',
      numeric: true,
      value: (o) => formatUsd(o.filledAvgPrice),
    },
    { key: 'status', header: 'Status' },
    { key: 'fromSignal', header: 'From signal' },
    {
      key: 'placed',
      header: 'Placed',
      numeric: true,
      value: (o) => placedLabel(o.createdAt),
      sort: (a, b) => Number((a.createdAt?.seconds ?? 0n) - (b.createdAt?.seconds ?? 0n)),
    },
    { key: 'actions', header: 'Actions' },
  ];
</script>

{#if live.disconnected}
  <Alert.Root variant="destructive" data-testid="order-stream-disconnected">
    <Alert.Description>
      {live.terminal
        ? `Live order updates stopped: ${live.terminal}`
        : 'Live order updates disconnected — reconnecting…'}
    </Alert.Description>
  </Alert.Root>
{/if}
{#if error}
  <Alert.Root variant="destructive">
    <Alert.Description>Failed to load orders</Alert.Description>
  </Alert.Root>
{:else if isLoading}
  <Skeleton class="h-40 w-full" />
{:else}
  {#if merged.some(cancelBlocked)}
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      {accounts.switchBlockedReason}
    </p>
  {/if}
  <DataTable
    label="Orders"
    {columns}
    rows={merged}
    key={(o) => o.orderId}
    empty={emptyLabel}
    rowAttrs={(o) => ({ 'data-testid': `order-row-${o.orderId}` })}
  >
    {#snippet cell(order, column)}
      {#if column.key === 'symbol'}
        <a
          href="/trader/orders/{order.orderId}"
          class="inline-flex min-h-11 min-w-11 items-center font-mono font-semibold text-primary-ink hover:underline"
        >
          {order.symbol}
        </a>
      {:else if column.key === 'side'}
        <OrderSideBadge side={order.side} />
      {:else if column.key === 'status'}
        <OrderStatusBadge status={order.status} intentState={order.intentState} />
      {:else if column.key === 'fromSignal'}
        {#if order.strategyId}
          <a
            href="{BASE_PATH_INSIGHTS}/strategies/{encodeURIComponent(order.strategyId)}"
            class="inline-flex min-h-11 min-w-11 items-center text-primary-ink hover:underline"
            title="Why? — the strategy that originated this order"
            data-testid="order-origin-{order.orderId}"
          >
            {order.strategyId}
          </a>
        {:else}
          <span class="text-muted-foreground" data-testid="order-origin-{order.orderId}">
            Manual
          </span>
        {/if}
      {:else if column.key === 'actions'}
        {@const terminal = TERMINAL_STATUSES.has(order.status)}
        <RowMenu
          label="Actions for order {order.orderId}"
          testId="actions-{order.orderId}"
          actions={[
            {
              label: 'Edit',
              disabled: terminal,
              onSelect: (from) =>
                void openDrawer(
                  `/trader/orders/${order.orderId}/edit`,
                  `Edit order ${order.symbol}`,
                  { from },
                ),
            },
            {
              label: 'Cancel',
              destructive: true,
              disabled: terminal || cancelBlocked(order),
              onSelect: () => cancel.mutate({ orderId: order.orderId }),
              confirm: {
                title: 'Cancel order',
                description: `Cancel this ${order.symbol} order?`,
                cancelLabel: 'Dismiss',
                confirmLabel: 'Confirm',
              },
            },
          ]}
        />
      {:else}
        {column.value?.(order)}
      {/if}
    {/snippet}
  </DataTable>
{/if}
