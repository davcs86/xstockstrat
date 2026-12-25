<script lang="ts">
  import { Card } from '@hom3lab/tenant-kit-ui';
  import { OrderStatus, OrderType, type Order } from '@xstockstrat/proto/trading/v1/trading_pb';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import OrderSideBadge from '@/lib/components/OrderSideBadge.svelte';
  import OrderStatusBadge from '@/lib/components/OrderStatusBadge.svelte';
  import { TYPE_LABEL, formatUsd } from '@/lib/orderShared';

  // Every order of one symbol, held or not; each row's first cell leads to its order.
  let { symbol, orders }: { symbol: string; orders: Order[] } = $props();

  const working = $derived(
    orders.filter((o) => o.status === OrderStatus.NEW || o.status === OrderStatus.PARTIALLY_FILLED)
      .length,
  );

  const columns: Column<Order>[] = [
    { key: 'order', header: 'Order' },
    { key: 'side', header: 'Side' },
    { key: 'type', header: 'Type', value: (o) => TYPE_LABEL[OrderType[o.orderType]] ?? '—' },
    { key: 'qty', header: 'Qty', numeric: true, value: (o) => String(o.qty) },
    { key: 'filled', header: 'Filled', numeric: true, value: (o) => String(o.filledQty) },
    {
      key: 'avgFill',
      header: 'Avg fill',
      numeric: true,
      value: (o) => formatUsd(o.filledAvgPrice),
    },
    { key: 'status', header: 'Status' },
    { key: 'origin', header: 'Origin', value: (o) => o.strategyId || 'Manual' },
  ];
</script>

<div class="flex flex-col gap-3">
  <div class="flex flex-wrap items-center justify-between gap-2">
    <Card.Title level={3}>Orders &amp; fills · {symbol}</Card.Title>
    <span class="text-(length:--font-size-meta) text-muted-foreground">
      {orders.length} total · {working} working
    </span>
  </div>
  {#if orders.length === 0}
    <p class="font-semibold">No orders for this symbol</p>
    <p class="text-(length:--font-size-secondary) text-muted-foreground">
      Orders you place for this position will appear here, traced to their origin signal.
    </p>
  {:else}
    <DataTable label="Orders & fills · {symbol}" {columns} rows={orders} key={(o) => o.orderId}>
      {#snippet cell(order, column)}
        {#if column.key === 'order'}
          <a
            href="/trader/orders/{encodeURIComponent(order.orderId)}"
            class="inline-flex min-h-11 min-w-11 items-center font-mono font-semibold wrap-anywhere text-primary-ink hover:underline"
          >
            {order.orderId}
          </a>
        {:else if column.key === 'side'}
          <OrderSideBadge side={order.side} />
        {:else if column.key === 'status'}
          <OrderStatusBadge status={order.status} intentState={order.intentState} />
        {:else}
          {column.value?.(order)}
        {/if}
      {/snippet}
    </DataTable>
  {/if}
</div>
