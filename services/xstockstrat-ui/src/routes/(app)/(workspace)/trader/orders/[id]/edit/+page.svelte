<script lang="ts">
  import {
    Alert,
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    NativeSelect,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { OrderStatus, TimeInForce, type Order } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { APP_NAME } from '@/lib/app';
  import { tradingClient } from '@/lib/browserClients/tradingClient';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useOrder } from '@/lib/client/useOrders';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import TradingModeBadge from '@/lib/components/TradingModeBadge.svelte';
  import LiveConfirm from '@/lib/components/trader/LiveConfirm.svelte';
  import { TIF_CHOICES, TIF_LABEL, parseDecimal } from '@/lib/orderShared';
  import { orderIsOffline, orderMode } from '@/lib/tradingMode';

  // Replaces a working order's quantity, prices or time in force. A blank field keeps its value.
  let { data } = $props();
  const back = $derived(`/trader/orders/${data.orderId}`);
  const query = useOrder(() => data.orderId);
  const order = $derived(query.data);
  const accounts = useAccountState();
  const account = $derived(order && accounts.accountOf(order.accountId));
  const accountName = $derived(account?.displayName ?? order?.accountId ?? '');
  // An order that states no mode is treated as live: it may be.
  const mode = $derived(order ? orderMode(order.tradingMode) : null);
  const blocked = $derived(order && mode !== 'paper' ? accounts.liveBlockedReason : null);

  let qty = $state('');
  let limitPrice = $state('');
  let stopPrice = $state('');
  // Always a real value: the order's own, or Day for an old order that has none. Set once, when the order
  // arrives, so a later poll of the order never undoes the person's choice.
  let tif = $state(String(TimeInForce.DAY));
  let seeded = false;
  $effect(() => {
    if (!order || seeded) return;
    seeded = true;
    if (order.timeInForce !== TimeInForce.UNSPECIFIED) tif = String(order.timeInForce);
  });
  let errors = $state<Record<string, string | undefined>>({});

  const blankOrPositive = (text: string) => text.trim() === '' || parseDecimal(text) > 0;
  const value = (text: string) => (parseDecimal(text) > 0 ? parseDecimal(text) : 0);

  // What was submitted, with the values it replaces: the question and the request read this one copy, so a
  // poll of the order cannot change what the person agreed to.
  let asked = $state.raw<ReturnType<typeof submitted>>();
  let dialog = $state<ReturnType<typeof LiveConfirm>>();
  const submitted = (current: Order) => ({
    symbol: current.symbol,
    accountName,
    mode,
    asks: mode !== 'paper' && !orderIsOffline(current, account),
    current: {
      qty: current.qty,
      limitPrice: current.limitPrice,
      stopPrice: current.stopPrice,
      timeInForce: current.timeInForce,
    },
    request: {
      orderId: data.orderId,
      qty: value(qty),
      limitPrice: value(limitPrice),
      stopPrice: value(stopPrice),
      timeInForce: Number(tif) as TimeInForce,
    },
  });

  const form = recordForm(() => ({
    validate: () => {
      errors = {
        qty: blankOrPositive(qty)
          ? undefined
          : 'Enter a quantity greater than 0, or leave it blank',
        limitPrice: blankOrPositive(limitPrice) ? undefined : 'Enter a price, or leave it blank',
        stopPrice: blankOrPositive(stopPrice) ? undefined : 'Enter a price, or leave it blank',
      };
      if (!order || blocked || Object.values(errors).some(Boolean)) return false;
      asked = submitted(order);
      return true;
    },
    confirm: async () => !asked!.asks || (await dialog?.ask()) === true,
    back: '/trader/orders',
    invalidate: [['orders'], ['order', data.orderId]],
    save: () => tradingClient.replaceOrder(asked!.request),
    saved: 'Order updated',
  }));
</script>

{#snippet change(label: string, from: string | number | undefined, to: string | number)}
  <div class="flex items-center justify-between gap-3">
    <dt class="text-muted-foreground">{label}</dt>
    <dd class="tabular-nums">{from || '—'} → {to}</dd>
  </div>
{/snippet}

<FormFrame documentTitle="Edit order · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader
      title={order ? `Edit order ${order.symbol}` : 'Edit order'}
      back={{ href: back, label: 'Order' }}
    />
  {/snippet}
  {#if query.isError}
    <Alert.Root variant="destructive">
      <Alert.Description>Failed to load the order</Alert.Description>
    </Alert.Root>
  {:else if !order}
    <Skeleton class="h-64 w-full" />
  {:else}
    <form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
      <p
        class="flex flex-wrap items-center gap-2 text-(length:--font-size-secondary)"
        data-testid="edit-account"
      >
        <span class="font-semibold wrap-anywhere">{accountName}</span>
        <TradingModeBadge {mode} sayUnknown />
      </p>
      <p class="text-(length:--font-size-secondary) text-muted-foreground">
        Leave a field blank to keep its current value.
        {#if order.status === OrderStatus.PARTIALLY_FILLED}
          This order is partially filled — the quantity adjusts the remaining amount.
        {/if}
      </p>
      <Field label="Quantity" hint="Current: {order.qty}" error={errors.qty}>
        {#snippet children(control)}
          <Input {...control} name="qty" inputmode="decimal" autocomplete="off" bind:value={qty} />
        {/snippet}
      </Field>
      <Field
        label="Limit price"
        hint={order.limitPrice ? `Current: ${order.limitPrice}` : undefined}
        error={errors.limitPrice}
      >
        {#snippet children(control)}
          <Input
            {...control}
            name="limitPrice"
            inputmode="decimal"
            autocomplete="off"
            bind:value={limitPrice}
          />
        {/snippet}
      </Field>
      <Field
        label="Stop price"
        hint={order.stopPrice ? `Current: ${order.stopPrice}` : undefined}
        error={errors.stopPrice}
      >
        {#snippet children(control)}
          <Input
            {...control}
            name="stopPrice"
            inputmode="decimal"
            autocomplete="off"
            bind:value={stopPrice}
          />
        {/snippet}
      </Field>
      <Field label="Time in force" hint="Current: {TIF_LABEL[order.timeInForce] ?? '—'}">
        {#snippet children(control)}
          <NativeSelect {...control} name="timeInForce" bind:value={tif}>
            {#each TIF_CHOICES as choice (choice)}
              <option value={String(choice)}>{TIF_LABEL[choice]}</option>
            {/each}
          </NativeSelect>
        {/snippet}
      </Field>
      {#if blocked}<p class="text-(length:--font-size-secondary) text-muted-foreground">
          {blocked}
        </p>{/if}
      <FormActions>
        <Button
          type="submit"
          size="lg"
          class="flex-1"
          disabled={!form.ready || !!blocked}
          aria-busy={form.busy}
        >
          Save changes
        </Button>
        <FormCancel href={back} />
      </FormActions>
    </form>
    <LiveConfirm bind:this={dialog} title="Change live order?" blockedReason={blocked}>
      {#if asked}
        {@const { current, request } = asked}
        <p class="flex flex-wrap items-center gap-2">
          <TradingModeBadge mode={asked.mode} sayUnknown />
          <span class="font-semibold wrap-anywhere">{asked.accountName}</span>
          <span class="font-mono">{asked.symbol}</span>
        </p>
        <dl class="flex flex-col gap-1.5">
          {#if request.qty}{@render change('Quantity', current.qty, request.qty)}{/if}
          {#if request.limitPrice}
            {@render change('Limit price', current.limitPrice, request.limitPrice)}
          {/if}
          {#if request.stopPrice}
            {@render change('Stop price', current.stopPrice, request.stopPrice)}
          {/if}
          {@render change(
            'Time in force',
            TIF_LABEL[current.timeInForce],
            TIF_LABEL[request.timeInForce],
          )}
        </dl>
      {/if}
    </LiveConfirm>
  {/if}
</FormFrame>
