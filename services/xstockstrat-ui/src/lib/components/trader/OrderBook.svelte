<script lang="ts">
  import { Alert, Card } from '@hom3lab/tenant-kit-ui';
  import type { Order } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useOrders } from '@/lib/client/useOrders';
  import DataTable, { type Column } from '@/lib/components/DataTable.svelte';
  import OrderSideBadge from '@/lib/components/OrderSideBadge.svelte';
  import OrderStatusBadge from '@/lib/components/OrderStatusBadge.svelte';
  import AccountNotice from './AccountNotice.svelte';
  import { formatUsd } from '@/lib/orderShared';

  // The dashboard's short list of the selected account's orders; each symbol leads to its order.
  const state = useAccountState();
  const orders = useOrders(() => ({
    mode: state.selectedMode,
    selectedAccountId: state.selectedAccountId,
  }));

  const columns: Column<Order>[] = [
    { key: 'symbol', header: 'Symbol' },
    { key: 'side', header: 'Side' },
    { key: 'qty', header: 'Qty', numeric: true, value: (o) => String(o.qty) },
    { key: 'filled', header: 'Filled', numeric: true, value: (o) => String(o.filledQty ?? 0) },
    {
      key: 'avgPrice',
      header: 'Avg Price',
      numeric: true,
      value: (o) => formatUsd(o.filledAvgPrice),
    },
    { key: 'status', header: 'Status' },
  ];
</script>

<Card.Root class="col-span-full">
  <Card.Header><Card.Title level={2}>Orders</Card.Title></Card.Header>
  <Card.Content data-testid="order-book-table">
    {#if !state.selectedMode}
      <AccountNotice what="orders" />
    {:else if orders.isError}
      <Alert.Root variant="destructive">
        <Alert.Description>Failed to load orders</Alert.Description>
      </Alert.Root>
    {:else if !orders.data}
      <p class="text-muted-foreground">Loading…</p>
    {:else}
      <DataTable
        label="Orders"
        {columns}
        rows={orders.data.orders}
        key={(o) => o.orderId}
        empty="No {state.selectedMode} orders"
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
          {:else}
            {column.value?.(order)}
          {/if}
        {/snippet}
      </DataTable>
    {/if}
  </Card.Content>
</Card.Root>
