<script lang="ts">
  import { page } from '$app/state';
  import { Alert, AlertDialog, Button, Card, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
  import {
    IntentState,
    OrderStatus,
    OrderType,
    type CancelOrderResponse,
  } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { APP_NAME } from '@/lib/app';
  import { tradingClient } from '@/lib/browserClients/tradingClient';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { useInvalidatingMutation } from '@/lib/client/useInvalidatingMutation';
  import { useOrder } from '@/lib/client/useOrders';
  import Breadcrumb from '@/lib/components/Breadcrumb.svelte';
  import OrderSideBadge from '@/lib/components/OrderSideBadge.svelte';
  import OrderStatusBadge from '@/lib/components/OrderStatusBadge.svelte';
  import TradingModeBadge from '@/lib/components/TradingModeBadge.svelte';
  import { errMessage } from '@/lib/errMessage';
  import { fmtUsd } from '@/lib/money';
  import { TIF_LABEL, TYPE_LABEL, formatUsd } from '@/lib/orderShared';
  import { orderIsOffline, orderMode } from '@/lib/tradingMode';

  // One order: its ticket, what is left of it, and what can still be done with it.
  const orderId = $derived(page.params.id ?? '');
  const query = useOrder(() => orderId);
  const order = $derived(query.data);
  const accounts = useAccountState();
  const account = $derived(order && accounts.accountOf(order.accountId));
  const mode = $derived(order ? orderMode(order.tradingMode) : null);

  // Its failure is told on this page, so the shell's fallback toast stays quiet.
  const cancel = useInvalidatingMutation<{ orderId: string }, CancelOrderResponse>(
    (req) => tradingClient.cancelOrder(req),
    (req) => [['orders'], ['order', req.orderId]],
    { meta: { errorHandled: true } },
  );
  let asking = $state(false);

  // A working order can still be replaced or canceled, unless the broker's answer to its command is unknown.
  const working = $derived(
    !!order &&
      (order.status === OrderStatus.NEW || order.status === OrderStatus.PARTIALLY_FILLED) &&
      order.intentState !== IntentState.UNKNOWN,
  );
  // An offline order's fill is set by hand, and may be set again at any time.
  const offline = $derived(!!order && orderIsOffline(order, account));
  const fillBlocked = $derived(offline && mode !== 'paper' ? accounts.switchBlockedReason : null);
  const qty = $derived(Number(order?.qty ?? 0));
  const filled = $derived(Number(order?.filledQty ?? 0));
  const notional = $derived(qty * Number(order?.limitPrice || order?.filledAvgPrice || 0));
  const origin = $derived(order?.strategyId || 'Manual');
</script>

<svelte:head><title>{order ? `Order ${order.symbol}` : 'Order'} · {APP_NAME}</title></svelte:head>

{#snippet field(label: string, value: string, mono = false)}
  <div class="min-w-0">
    <dt class="text-(length:--font-size-meta) text-muted-foreground">{label}</dt>
    <dd class={['wrap-anywhere tabular-nums', mono && 'font-mono']}>{value}</dd>
  </div>
{/snippet}

{#snippet preview(label: string, value: string)}
  <div class="flex items-center justify-between gap-3">
    <dt class="text-muted-foreground">{label}</dt>
    <dd class="font-mono wrap-anywhere tabular-nums">{value}</dd>
  </div>
{/snippet}

<Page.Root>
  <Breadcrumb
    label="Order path"
    items={[{ label: 'Orders', href: '/trader/orders' }, { label: orderId }]}
  />
  <PageHeader title="Order">
    {#snippet actions()}
      {#if order && fillBlocked}
        <Button variant="outline" disabled>Confirm fill</Button>
      {:else if order && offline}
        <Button
          variant="outline"
          href="/trader/orders/{order.orderId}/confirm"
          data-drawer="Confirm fill — {order.symbol}"
        >
          Confirm fill
        </Button>
      {:else if order && working}
        <Button
          variant="outline"
          href="/trader/orders/{order.orderId}/edit"
          data-drawer="Edit order {order.symbol}"
        >
          Edit order
        </Button>
        <Button variant="outline" onclick={() => (asking = true)}>Cancel order</Button>
      {/if}
    {/snippet}
  </PageHeader>

  {#if fillBlocked}<p class="text-(length:--font-size-secondary) text-muted-foreground">
      {fillBlocked}
    </p>{/if}
  {#if query.isLoading}
    <p class="text-muted-foreground">Loading order…</p>
  {:else if query.isError}
    <Alert.Root variant="destructive">
      <Alert.Description>Failed to load order: {errMessage(query.error)}</Alert.Description>
    </Alert.Root>
  {/if}
  {#if cancel.isError}
    <Alert.Root variant="destructive">
      <Alert.Description>{errMessage(cancel.error)}</Alert.Description>
    </Alert.Root>
  {/if}

  {#if order}
    <div class="flex flex-col gap-1">
      <p class="flex flex-wrap items-center gap-2">
        <span class="font-mono text-(length:--font-size-lead) font-semibold">{order.symbol}</span>
        <OrderSideBadge side={order.side} />
        <OrderStatusBadge status={order.status} intentState={order.intentState} />
        <TradingModeBadge {mode} sayUnknown />
      </p>
      <p class="font-mono text-(length:--font-size-meta) wrap-anywhere text-muted-foreground">
        {order.orderId}
      </p>
    </div>
    <Page.Main>
      <Card.Root>
        <Card.Header><Card.Title level={2}>Order ticket</Card.Title></Card.Header>
        <Card.Content>
          <dl class="grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-3">
            {@render field('Order type', TYPE_LABEL[OrderType[order.orderType]] ?? '—')}
            {@render field('Time in force', TIF_LABEL[order.timeInForce] ?? '—')}
            {@render field('Quantity', String(order.qty))}
            {@render field('Filled', String(order.filledQty))}
            {@render field('Avg fill price', formatUsd(order.filledAvgPrice))}
            {@render field('Limit price', formatUsd(order.limitPrice))}
            {@render field('Stop price', formatUsd(order.stopPrice))}
            {@render field('Account', account?.displayName ?? (order.accountId || '—'), !account)}
            {@render field('Strategy', origin, true)}
            {@render field('Broker order id', order.brokerOrderId || '—', true)}
          </dl>
        </Card.Content>
      </Card.Root>
    </Page.Main>
    <Page.Aside>
      <Card.Root>
        <Card.Header><Card.Title level={2}>Order preview</Card.Title></Card.Header>
        <Card.Content>
          <dl class="flex flex-col gap-1.5">
            {@render preview('Notional', notional > 0 ? fmtUsd(notional) : '—')}
            {@render preview('Filled', `${(qty > 0 ? (filled / qty) * 100 : 0).toFixed(0)}%`)}
            {@render preview('Remaining qty', String(qty - filled))}
            {@render preview('Origin', origin)}
          </dl>
        </Card.Content>
      </Card.Root>
      <Card.Root>
        <Card.Content class="flex flex-col items-start gap-2">
          <p class="text-muted-foreground">
            {working
              ? 'This order is still working — edit its qty, price or TIF, or cancel it. The broker holds the order; the queue clears its flag on fill.'
              : 'This order has reached a terminal state and can no longer be modified.'}
          </p>
          <Button
            variant="ghost"
            class="max-w-full whitespace-normal"
            href="/trader/positions/{encodeURIComponent(order.symbol)}"
          >
            View {order.symbol} position →
          </Button>
        </Card.Content>
      </Card.Root>
    </Page.Aside>

    <AlertDialog.Root bind:open={asking}>
      <AlertDialog.Content>
        <AlertDialog.Header>
          <AlertDialog.Title>Cancel order</AlertDialog.Title>
          <AlertDialog.Description>Cancel this {order.symbol} order?</AlertDialog.Description>
        </AlertDialog.Header>
        <AlertDialog.Footer>
          <AlertDialog.Action
            variant="destructive"
            onclick={() => {
              asking = false;
              cancel.mutate({ orderId: order.orderId });
            }}
          >
            Confirm cancel
          </AlertDialog.Action>
          <AlertDialog.Cancel>Dismiss</AlertDialog.Cancel>
        </AlertDialog.Footer>
      </AlertDialog.Content>
    </AlertDialog.Root>
  {/if}
</Page.Root>
