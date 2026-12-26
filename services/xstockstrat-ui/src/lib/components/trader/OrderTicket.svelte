<script lang="ts">
  import {
    Button,
    Field,
    FormActions,
    FormCancel,
    Input,
    NativeSelect,
    RadioGroup,
  } from '@hom3lab/tenant-kit-ui';
  import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
  import {
    OrderSide as PbOrderSide,
    OrderStatus,
    OrderType as PbOrderType,
    TimeInForce,
    type BrokerAccount,
    type Order,
  } from '@xstockstrat/proto/trading/v1/trading_pb';
  import { brokerLabel } from '@/lib/brokers';
  import { useAccountState } from '@/lib/client/accountState.svelte';
  import { orderNonce } from '@/lib/client/orderNonce';
  import { recordForm } from '@/lib/client/recordForm.svelte';
  import { tradingClient } from '@/lib/browserClients/tradingClient';
  import TradingModeBadge from '@/lib/components/TradingModeBadge.svelte';
  import { TIF_CHOICES, TIF_LABEL, TYPE_LABEL, parseDecimal } from '@/lib/orderShared';
  import { accountMode, toPbTradingMode } from '@/lib/tradingMode';
  import AccountNotice from './AccountNotice.svelte';
  import LiveConfirm from './LiveConfirm.svelte';

  // The order ticket (design 391 §4). Opened from the symbol page it is that signal's ticket: the symbol is
  // locked, an offline account cannot record, and a confidence sizes a blank quantity.
  let {
    symbol: initialSymbol = '',
    locked = false,
    allowOfflineRecord = true,
    signalConfidence,
    back,
  }: {
    symbol?: string;
    locked?: boolean;
    allowOfflineRecord?: boolean;
    /** In [0, 1]: quantity may be left blank and the order is sized by it. Anything else is ignored. */
    signalConfidence?: number;
    /** Where the ticket's own page goes back to. */
    back: string;
  } = $props();

  const TYPES = ['MARKET', 'LIMIT', 'STOP', 'STOP_LIMIT', 'TRAILING_STOP'] as const;

  const accounts = useAccountState();
  const account = $derived(accounts.selectedAccount);
  const blocked = $derived(
    account && !account.isActive
      ? `${account.displayName} is disabled. Select another account.`
      : accountMode(account) === 'live'
        ? accounts.liveBlockedReason
        : null,
  );
  // The portfolio contract has no offline marker: an offline account is known by its broker type.
  const recording = $derived(allowOfflineRecord && account?.brokerType === BrokerType.OFFLINE);
  const sized = $derived(
    typeof signalConfidence === 'number' &&
      Number.isFinite(signalConfidence) &&
      signalConfidence >= 0 &&
      signalConfidence <= 1,
  );

  // svelte-ignore state_referenced_locally
  let symbol = $state(initialSymbol.toUpperCase());
  let side = $state<'buy' | 'sell'>('buy');
  let orderType = $state<(typeof TYPES)[number]>('MARKET');
  let tif = $state(String(TimeInForce.DAY));
  let qty = $state('');
  let limitPrice = $state('');
  let stopPrice = $state('');
  let fillPrice = $state('');
  let errors = $state<Record<string, string | undefined>>({});

  const needsLimit = $derived(!recording && (orderType === 'LIMIT' || orderType === 'STOP_LIMIT'));
  const needsStop = $derived(
    !recording &&
      (orderType === 'STOP' || orderType === 'STOP_LIMIT' || orderType === 'TRAILING_STOP'),
  );
  const stopLabel = $derived(orderType === 'TRAILING_STOP' ? 'Trail amount' : 'Stop price');
  const positive = (text: string) => parseDecimal(text) > 0;

  function validate(): boolean {
    errors = {
      symbol: symbol.trim() ? undefined : 'Enter a symbol',
      qty:
        positive(qty) || (sized && qty.trim() === '')
          ? undefined
          : 'Enter a quantity greater than 0',
      limitPrice: !needsLimit || positive(limitPrice) ? undefined : 'Enter a limit price',
      stopPrice:
        !needsStop || positive(stopPrice) ? undefined : `Enter a ${stopLabel.toLowerCase()}`,
      fillPrice:
        !recording || fillPrice.trim() === '' || parseDecimal(fillPrice) >= 0
          ? undefined
          : 'Enter a fill price, or leave it blank',
    };
    if (!account || blocked || Object.values(errors).some(Boolean)) return false;
    asked = submitted(account);
    return true;
  }

  const price = (text: string) => (positive(text) ? parseDecimal(text) : 0);

  // What was submitted, and for which account: the question, the request and the toast read this one copy, so
  // an account changed meanwhile cannot redirect the order.
  let asked = $state.raw<ReturnType<typeof submitted>>();
  let dialog = $state<ReturnType<typeof LiveConfirm>>();
  const submitted = (from: BrokerAccount) => ({
    accountName: from.displayName,
    recording,
    asks: accountMode(from) === 'live' && from.brokerType !== BrokerType.OFFLINE,
    order: {
      symbol: symbol.trim().toUpperCase(),
      side: side === 'buy' ? PbOrderSide.BUY : PbOrderSide.SELL,
      // An offline account's order is recorded as a market order: no broker type may be sent to it.
      orderType: recording ? PbOrderType.MARKET : PbOrderType[orderType],
      // A blank quantity is a real 0, never NaN: the service sizes on qty <= 0, and NaN is not <= 0.
      qty: positive(qty) ? parseDecimal(qty) : 0,
      confidence: sized ? signalConfidence : undefined,
      limitPrice: recording ? price(fillPrice) : needsLimit ? price(limitPrice) : 0,
      stopPrice: needsStop ? price(stopPrice) : 0,
      timeInForce: Number(tif) as TimeInForce,
      tradingMode: toPbTradingMode(accountMode(from)),
      accountId: from.id,
    },
  });

  const form = recordForm<Order>(() => ({
    validate,
    confirm: async () => !asked!.asks || (await dialog?.ask()) === true,
    // A lost connection must never read as "try again": the order may be at the broker.
    once: true,
    back,
    invalidate: [['orders']],
    save: async () => {
      const { order } = asked!;
      // The same order again is the same nonce (a retry); a changed one is a new order to the service.
      const clientOrderId = orderNonce.for(JSON.stringify(order));
      const placed = await tradingClient.placeOrder({ ...order, clientOrderId });
      orderNonce.placed(clientOrderId);
      return placed;
    },
    saved: (order) => {
      const status = OrderStatus[order.status] ?? 'UNKNOWN';
      const stop = !asked!.recording && order.stopPrice > 0 ? `, stop ${order.stopPrice}` : '';
      return `Order ${asked!.recording ? 'recorded' : 'placed'}: ${order.orderId} (${status}) — qty ${order.qty}${stop}`;
    },
  }));
</script>

{#snippet line(label: string, value: string)}
  <div class="flex items-center justify-between gap-3">
    <dt class="text-muted-foreground">{label}</dt>
    <dd class="wrap-anywhere tabular-nums">{value}</dd>
  </div>
{/snippet}

<form method="POST" novalidate class="flex flex-col gap-3.5" onsubmit={form.submit}>
  <!-- A sheet covers the header, so the ticket says itself which account and mode it trades. -->
  <div
    class="flex flex-wrap items-center gap-2 text-(length:--font-size-secondary)"
    data-testid="ticket-account"
  >
    {#if account}
      <span class="font-semibold wrap-anywhere">{account.displayName}</span>
      <span class="text-muted-foreground">{brokerLabel(account.brokerType)}</span>
      <TradingModeBadge mode={accountMode(account)} />
    {:else if accounts.status === 'ready'}
      <span class="text-muted-foreground">Select an account above to place an order.</span>
    {:else}
      <AccountNotice what="orders" />
    {/if}
  </div>
  <Field label="Symbol" error={errors.symbol}>
    {#snippet children(control)}
      <Input
        {...control}
        name="symbol"
        class="uppercase placeholder:normal-case"
        placeholder="e.g. AAPL"
        autocapitalize="characters"
        spellcheck={false}
        readonly={locked}
        title={locked ? 'Symbol is locked to this signal' : undefined}
        bind:value={symbol}
      />
    {/snippet}
  </Field>
  <RadioGroup.Root legend="Side" name="side" bind:value={side}>
    <RadioGroup.Item value="buy">Buy</RadioGroup.Item>
    <RadioGroup.Item value="sell">Sell</RadioGroup.Item>
  </RadioGroup.Root>
  {#if !recording}
    <Field label="Order type">
      {#snippet children(control)}
        <NativeSelect {...control} name="orderType" bind:value={orderType}>
          {#each TYPES as type (type)}<option value={type}>{TYPE_LABEL[type]}</option>{/each}
        </NativeSelect>
      {/snippet}
    </Field>
    <Field label="Time in force">
      {#snippet children(control)}
        <NativeSelect {...control} name="timeInForce" bind:value={tif}>
          {#each TIF_CHOICES as choice (choice)}
            <option value={String(choice)}>{TIF_LABEL[choice]}</option>
          {/each}
        </NativeSelect>
      {/snippet}
    </Field>
  {/if}
  <Field
    label="Quantity"
    error={errors.qty}
    hint={sized
      ? `Leave quantity blank to auto-size at ${Math.round((signalConfidence ?? 0) * 100)}% confidence.`
      : undefined}
  >
    {#snippet children(control)}
      <Input {...control} name="qty" inputmode="decimal" autocomplete="off" bind:value={qty} />
    {/snippet}
  </Field>
  {#if recording}
    <Field label="Fill price (optional)" error={errors.fillPrice}>
      {#snippet children(control)}
        <Input
          {...control}
          name="fillPrice"
          inputmode="decimal"
          autocomplete="off"
          bind:value={fillPrice}
        />
      {/snippet}
    </Field>
  {/if}
  {#if needsLimit}
    <Field label="Limit price" error={errors.limitPrice}>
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
  {/if}
  {#if needsStop}
    <Field label={stopLabel} error={errors.stopPrice}>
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
  {/if}
  {#if blocked}<p class="text-(length:--font-size-secondary) text-muted-foreground">
      {blocked}
    </p>{/if}
  <FormActions>
    <Button
      type="submit"
      size="lg"
      class="flex-1"
      disabled={!form.ready || !account || !!blocked}
      aria-busy={form.busy}
    >
      {recording ? 'Record ' : ''}{side.toUpperCase()}
      {symbol.trim().toUpperCase() || '—'}
    </Button>
    <FormCancel href={back} />
  </FormActions>
</form>
<LiveConfirm
  bind:this={dialog}
  title="Place live order?"
  blockedReason={accounts.liveBlockedReason}
>
  {#if asked}
    {@const { order } = asked}
    <p class="flex flex-wrap items-center gap-2">
      <TradingModeBadge mode="live" />
      <span class="font-semibold wrap-anywhere">{asked.accountName}</span>
    </p>
    <dl class="flex flex-col gap-1.5">
      {@render line('Side', order.side === PbOrderSide.BUY ? 'Buy' : 'Sell')}
      {@render line('Symbol', order.symbol)}
      {@render line('Quantity', order.qty > 0 ? String(order.qty) : 'auto-sized quantity')}
      {@render line('Order type', TYPE_LABEL[PbOrderType[order.orderType]] ?? '—')}
      {#if order.limitPrice}{@render line('Limit price', String(order.limitPrice))}{/if}
      {#if order.stopPrice}
        {@render line(
          order.orderType === PbOrderType.TRAILING_STOP ? 'Trail amount' : 'Stop price',
          String(order.stopPrice),
        )}
      {/if}
      {@render line('Time in force', TIF_LABEL[order.timeInForce] ?? '—')}
    </dl>
  {/if}
</LiveConfirm>
