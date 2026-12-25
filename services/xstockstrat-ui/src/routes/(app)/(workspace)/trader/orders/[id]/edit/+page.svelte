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
  import { OrderStatus, TimeInForce } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { APP_NAME } from '@/lib/app';
  import { tradingClient } from '@/lib/browserClients/tradingClient';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useOrder } from '@/lib/client/useOrders';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { TIF_CHOICES, TIF_LABEL, parseDecimal } from '@/lib/orderShared';

  // Replaces a working order's quantity, prices or time in force. A blank field keeps its value.
  let { data } = $props();
  const back = $derived(`/trader/orders/${data.orderId}`);
  const query = useOrder(() => data.orderId);
  const order = $derived(query.data);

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

  const form = recordForm(() => ({
    validate: () => {
      errors = {
        qty: blankOrPositive(qty)
          ? undefined
          : 'Enter a quantity greater than 0, or leave it blank',
        limitPrice: blankOrPositive(limitPrice) ? undefined : 'Enter a price, or leave it blank',
        stopPrice: blankOrPositive(stopPrice) ? undefined : 'Enter a price, or leave it blank',
      };
      return !Object.values(errors).some(Boolean);
    },
    back: '/trader/orders',
    invalidate: [['orders'], ['order', data.orderId]],
    save: () =>
      tradingClient.replaceOrder({
        orderId: data.orderId,
        qty: value(qty),
        limitPrice: value(limitPrice),
        stopPrice: value(stopPrice),
        timeInForce: Number(tif) as TimeInForce,
      }),
    saved: 'Order updated',
  }));
</script>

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
      <FormActions>
        <Button type="submit" size="lg" class="flex-1" disabled={!form.ready} aria-busy={form.busy}>
          Save changes
        </Button>
        <FormCancel href={back} />
      </FormActions>
    </form>
  {/if}
</FormFrame>
