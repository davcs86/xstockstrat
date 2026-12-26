<script lang="ts">
  import { timestampFromDate } from '@bufbuild/protobuf/wkt';
  import {
    Alert,
    Button,
    Field,
    FormActions,
    FormCancel,
    FormFrame,
    Input,
    PageHeader,
  } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import { tradingClient } from '@/lib/browserClients/tradingClient';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { useOrder } from '@/lib/client/useOrders';
  import Skeleton from '@/lib/components/Skeleton.svelte';
  import { parseDecimal } from '@/lib/orderShared';
  import { orderMode } from '@/lib/tradingMode';

  // Records, on an offline account's order, the fill a broker would report. The service sets the status
  // from the filled quantity, and refuses a broker account.
  let { data } = $props();
  const back = $derived(`/trader/orders/${data.orderId}`);
  const query = useOrder(() => data.orderId);
  const order = $derived(query.data);
  const accounts = useAccountState();
  const blocked = $derived(
    order && orderMode(order.tradingMode) !== 'paper' ? accounts.switchBlockedReason : null,
  );

  let filledQty = $state('');
  let filledAvgPrice = $state('');
  let filledAt = $state('');
  let errors = $state<Record<string, string | undefined>>({});

  const form = recordForm(() => ({
    validate: () => {
      errors = {
        filledQty: parseDecimal(filledQty) >= 0 ? undefined : 'Enter the filled quantity',
        filledAvgPrice:
          parseDecimal(filledAvgPrice) >= 0 ? undefined : 'Enter the average fill price',
      };
      return !blocked && !Object.values(errors).some(Boolean);
    },
    back: '/trader/orders',
    invalidate: [['orders'], ['order', data.orderId], ['portfolios'], ['positions']],
    save: () =>
      tradingClient.confirmOrder({
        orderId: data.orderId,
        filledQty: parseDecimal(filledQty),
        filledAvgPrice: parseDecimal(filledAvgPrice),
        filledAt: filledAt ? timestampFromDate(new Date(filledAt)) : undefined,
      }),
    saved: 'Fill confirmed',
  }));
</script>

<FormFrame documentTitle="Confirm fill · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader
      title={order ? `Confirm fill — ${order.symbol}` : 'Confirm fill'}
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
        Record the fill for this offline order. Status is set automatically from the filled quantity
        vs the order quantity ({order.qty}). Positions and P&L update on save.
      </p>
      <Field label="Filled quantity" hint="Order qty: {order.qty}" error={errors.filledQty}>
        {#snippet children(control)}
          <Input
            {...control}
            name="filledQty"
            inputmode="decimal"
            autocomplete="off"
            bind:value={filledQty}
          />
        {/snippet}
      </Field>
      <Field label="Average fill price" error={errors.filledAvgPrice}>
        {#snippet children(control)}
          <Input
            {...control}
            name="filledAvgPrice"
            inputmode="decimal"
            autocomplete="off"
            bind:value={filledAvgPrice}
          />
        {/snippet}
      </Field>
      <Field
        label="Fill time (optional)"
        hint="Blank keeps the recorded time, or uses now on a first confirm."
      >
        {#snippet children(control)}
          <Input {...control} name="filledAt" type="datetime-local" bind:value={filledAt} />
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
          Confirm fill
        </Button>
        <FormCancel href={back} />
      </FormActions>
    </form>
  {/if}
</FormFrame>
