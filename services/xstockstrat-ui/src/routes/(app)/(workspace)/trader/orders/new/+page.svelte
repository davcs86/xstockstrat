<script lang="ts">
  import { FormFrame, PageHeader } from '@hom3lab/tenant-kit-ui';
  import { APP_NAME } from '@/lib/app';
  import OrderTicket from '@/lib/components/trader/OrderTicket.svelte';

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
  <OrderTicket
    symbol={data.symbol}
    locked={data.fromSymbol && data.symbol !== ''}
    allowOfflineRecord={!data.fromSymbol}
    {back}
  />
</FormFrame>
