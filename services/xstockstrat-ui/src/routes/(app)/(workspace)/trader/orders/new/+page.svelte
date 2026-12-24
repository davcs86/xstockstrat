<script lang="ts">
  import { FormFrame, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import OrderTicket from '@/lib/components/trader/OrderTicket.svelte';
  import SignalTicket from '@/lib/components/trader/SignalTicket.svelte';

  let { data } = $props();
  // The symbol page's ticket goes back to it; any other to the orders list.
  const back = $derived(
    data.fromSymbol && data.symbol
      ? `/trader/positions/${encodeURIComponent(data.symbol)}`
      : '/trader/orders',
  );
</script>

<FormFrame documentTitle="Place order · {APP_NAME}">
  {#snippet chrome()}
    <PageHeader
      title="Place order"
      back={{ href: back, label: data.fromSymbol ? data.symbol : 'Orders' }}
    />
  {/snippet}
  {#if data.fromSymbol && data.symbol}
    {#key data.symbol}<SignalTicket symbol={data.symbol} {back} />{/key}
  {:else}
    <!-- From the symbol page without a symbol there is no signal to size by, and still no offline record. -->
    <OrderTicket symbol={data.symbol} allowOfflineRecord={!data.fromSymbol} {back} />
  {/if}
</FormFrame>
